package transformer_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/parser"
	"github.com/brunodabo/analysesi/internal/transformer"
)

// patte is a Merise link cardinality: min ∈ {0,1}, max ∈ {1,N}.
type patte struct{ min, max string }

// allPattes lists the four pattes allowed by the Merise specification
// (docs/SPECIFICATION.md §4.1): (0,1), (1,1), (0,N), (1,N).
var allPattes = []patte{
	{"0", "1"},
	{"1", "1"},
	{"0", "N"},
	{"1", "N"},
}

// TestMeriseSpecExhaustive checks every combination of pattes on a binary
// association (4 × 4 = 16 cases) against the transformation rules of the
// Merise specification:
//
//	(x,N)/(y,N) → association table (N:N)
//	(x,N)/(y,1) → FK in the max=1 side, referencing the N-side PK, NOT NULL iff y=1
//	(1,1)/(1,1) → 1:1, single FK, UNIQUE, NOT NULL
//	(0,1)/(1,1) → 1:1, FK in the (1,1) side, NOT NULL UNIQUE
//	(0,1)/(0,1) → 1:1, FK on one side, nullable, UNIQUE
func TestMeriseSpecExhaustive(t *testing.T) {
	for _, a := range allPattes {
		for _, b := range allPattes {
			name := fmt.Sprintf("A(%s,%s)-B(%s,%s)", a.min, a.max, b.min, b.max)
			t.Run(name, func(t *testing.T) {
				mcd := model.NewMCDModel()
				newTestEntity(t, mcd, "A", "id_a")
				newTestEntity(t, mcd, "B", "id_b")
				if err := mcd.AddAssociation(model.NewAssociation("r", 0, 0)); err != nil {
					t.Fatal(err)
				}
				_ = mcd.AddLink(model.NewLink("A", "r", a.min, a.max))
				_ = mcd.AddLink(model.NewLink("B", "r", b.min, b.max))

				mpd, err := transformer.TransformMCDToMPD(mcd)
				if err != nil {
					t.Fatalf("TransformMCDToMPD: %v", err)
				}

				switch {
				case a.max == "N" && b.max == "N":
					// N:N → table d'association (composite PK, une FK par entité)
					if len(mpd.Tables) != 3 {
						t.Fatalf("N:N: expected 3 tables (2 entities + association), got %d", len(mpd.Tables))
					}
					r := mpd.GetTable("r")
					if r == nil {
						t.Fatal("N:N: expected association table 'r'")
					}
					if len(r.PrimaryKeys) != 2 {
						t.Errorf("N:N: expected composite PK of 2 columns, got %v", r.PrimaryKeys)
					}
					if len(r.ForeignKeys) != 2 {
						t.Errorf("N:N: expected 2 FKs, got %d", len(r.ForeignKeys))
					}
					for _, n := range []string{"a", "b"} {
						if tbl := mpd.GetTable(n); tbl != nil && len(tbl.ForeignKeys) != 0 {
							t.Errorf("N:N: entity table %q must not carry a FK", n)
						}
					}

				case a.max == "N" && b.max == "1":
					// 1:N → FK dans B (côté max=1), référençant A (côté N)
					assertMeriseOneToMany(t, mpd, "b", "id_a", "a", b.min == "1")

				case a.max == "1" && b.max == "N":
					// 1:N symétrique → FK dans A (côté max=1), référençant B
					assertMeriseOneToMany(t, mpd, "a", "id_b", "b", a.min == "1")

				default:
					// 1:1 → une seule FK, UNIQUE ; hôte = côté obligatoire s'il est
					// unique, sinon le second lien (B, ordre d'ajout).
					host, other, otherPK := "b", "a", "id_a"
					hostMin := b.min
					if a.min == "1" && b.min != "1" {
						host, other, otherPK, hostMin = "a", "b", "id_b", a.min
					}
					assertMeriseOneToOne(t, mpd, host, otherPK, other, hostMin == "1")
				}
			})
		}
	}
}

func assertMeriseOneToMany(t *testing.T, mpd *model.MPDModel, host, fkCol, ref string, notNull bool) {
	t.Helper()
	if len(mpd.Tables) != 2 {
		t.Fatalf("1:N: must not create an association table (expected 2 tables), got %d", len(mpd.Tables))
	}
	tbl := mpd.GetTable(host)
	if tbl == nil {
		t.Fatalf("1:N: expected table %q", host)
	}
	if len(tbl.ForeignKeys) != 1 {
		t.Fatalf("1:N: expected exactly 1 FK in %q, got %v", host, tbl.ForeignKeys)
	}
	if got := tbl.ForeignKeys[fkCol]; got != ref {
		t.Errorf("1:N: FK %q must reference %q, got %q", fkCol, ref, got)
	}
	col := findColumn(tbl, fkCol)
	if col == nil {
		t.Fatalf("1:N: FK column %q missing in %q", fkCol, host)
	}
	if col.NotNull != notNull {
		t.Errorf("1:N: NotNull for %q = %v, want %v", fkCol, col.NotNull, notNull)
	}
	if col.Unique {
		t.Errorf("1:N: FK %q must not be UNIQUE", fkCol)
	}
}

func assertMeriseOneToOne(t *testing.T, mpd *model.MPDModel, host, fkCol, ref string, notNull bool) {
	t.Helper()
	if len(mpd.Tables) != 2 {
		t.Fatalf("1:1: must not create an association table (expected 2 tables), got %d", len(mpd.Tables))
	}
	total := 0
	for _, tbl := range mpd.Tables {
		total += len(tbl.ForeignKeys)
	}
	if total != 1 {
		t.Fatalf("1:1: expected exactly 1 FK in total, got %d", total)
	}
	tbl := mpd.GetTable(host)
	if tbl == nil {
		t.Fatalf("1:1: expected table %q", host)
	}
	if got := tbl.ForeignKeys[fkCol]; got != ref {
		t.Errorf("1:1: FK %q must reference %q, got %q", fkCol, ref, got)
	}
	col := findColumn(tbl, fkCol)
	if col == nil {
		t.Fatalf("1:1: FK column %q missing in %q", fkCol, host)
	}
	if col.NotNull != notNull {
		t.Errorf("1:1: NotNull for %q = %v, want %v", fkCol, col.NotNull, notNull)
	}
	if !col.Unique {
		t.Errorf("1:1: FK %q must be UNIQUE", fkCol)
	}
}

func findColumn(tbl *model.Table, name string) *model.Column {
	for i := range tbl.Columns {
		if tbl.Columns[i].Name == name {
			return &tbl.Columns[i]
		}
	}
	return nil
}

// TestMeriseSpecNAry vérifie la ligne « plus de 2 liens (n-aire) » de la spec :
// une table d'association avec une FK par entité.
func TestMeriseSpecNAry(t *testing.T) {
	mcd := model.NewMCDModel()
	newTestEntity(t, mcd, "A", "id_a")
	newTestEntity(t, mcd, "B", "id_b")
	newTestEntity(t, mcd, "C", "id_c")
	if err := mcd.AddAssociation(model.NewAssociation("r", 0, 0)); err != nil {
		t.Fatal(err)
	}
	_ = mcd.AddLink(model.NewLink("A", "r", "0", "N"))
	_ = mcd.AddLink(model.NewLink("B", "r", "0", "N"))
	_ = mcd.AddLink(model.NewLink("C", "r", "0", "N"))

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	if len(mpd.Tables) != 4 {
		t.Fatalf("n-aire: expected 4 tables (3 entities + association), got %d", len(mpd.Tables))
	}
	r := mpd.GetTable("r")
	if r == nil {
		t.Fatal("n-aire: expected association table 'r'")
	}
	if len(r.PrimaryKeys) != 3 {
		t.Errorf("n-aire: expected composite PK of 3 columns, got %v", r.PrimaryKeys)
	}
	if len(r.ForeignKeys) != 3 {
		t.Fatalf("n-aire: expected 3 FKs, got %d", len(r.ForeignKeys))
	}
	for _, ref := range []string{"a", "b", "c"} {
		found := false
		for _, rt := range r.ForeignKeys {
			if rt == ref {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("n-aire: missing FK referencing %q in %v", ref, r.ForeignKeys)
		}
	}
}

// TestMeriseSpecInvariantsOnFixtures vérifie sur tous les modèles
// testdata/*.asi les invariants Merise du MPD produit : chaque FK pointe vers
// une table existante, sa colonne existe dans sa table, et la table référencée
// possède une clé primaire (une FK Merise référence toujours un identifiant).
func TestMeriseSpecInvariantsOnFixtures(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "*.asi"))
	if err != nil {
		t.Fatalf("glob testdata: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no .asi fixtures found")
	}

	for _, path := range files {
		name := strings.TrimSuffix(filepath.Base(path), ".asi")
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(path)
			if err != nil {
				t.Fatalf("open %s: %v", path, err)
			}
			defer f.Close()

			mcd, err := parser.ParseASI(f)
			if err != nil {
				t.Fatalf("ParseASI: %v", err)
			}
			mpd, err := transformer.TransformMCDToMPD(mcd)
			if err != nil {
				t.Fatalf("TransformMCDToMPD: %v", err)
			}

			for _, tbl := range mpd.Tables {
				for colName, refTable := range tbl.ForeignKeys {
					if findColumn(tbl, colName) == nil {
						t.Errorf("FK %q of table %q has no matching column", colName, tbl.Name)
					}
					ref := mpd.GetTable(refTable)
					if ref == nil {
						t.Errorf("FK %q of %q references unknown table %q", colName, tbl.Name, refTable)
						continue
					}
					if len(ref.PrimaryKeys) == 0 {
						t.Errorf("FK %q of %q references table %q which has no primary key", colName, tbl.Name, refTable)
					}
					if refTable == tbl.Name {
						t.Errorf("FK %q of %q references its own table", colName, tbl.Name)
					}
				}
			}
		})
	}
}
