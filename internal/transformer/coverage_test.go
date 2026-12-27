package transformer_test

import (
	"fmt"
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/transformer"
)

func TestNormalizeTypeBigIntAutoIncrement(t *testing.T) {
	mcd := model.NewMCDModel()
	e := model.NewEntity("T", 0, 0)
	e.Attributes = append(e.Attributes, model.Attribute{
		Code: "id_t", Name: "id_t", Type: "BIGINT_AUTO_INCREMENT", IsIdentifier: true,
	})
	if err := mcd.AddEntity(e); err != nil {
		t.Fatal(err)
	}

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	tbl := mpd.GetTable("t")
	if tbl == nil || len(tbl.Columns) == 0 {
		t.Fatal("expected table t with a column")
	}
	if tbl.Columns[0].Type != "BIGINT" {
		t.Errorf("expected BIGINT, got %q", tbl.Columns[0].Type)
	}
}

// TestUniqueColumnNameSuffixLoop covers the i>=2 suffix branch of
// uniqueColumnName: the simple and first suffixed names are already taken.
func TestUniqueColumnNameSuffixLoop(t *testing.T) {
	mcd := model.NewMCDModel()
	newTestEntity(t, mcd, "A", "id_a")

	b := model.NewEntity("B", 0, 0)
	b.AddAttribute(model.Attribute{Code: "id_b", Name: "id_b", Type: "INT", IsIdentifier: true})
	b.AddAttribute(model.Attribute{Code: "id_a_r", Name: "id_a_r", Type: "VARCHAR", Size: 10})
	if err := mcd.AddEntity(b); err != nil {
		t.Fatal(err)
	}

	for _, an := range []string{"x", "r"} {
		_ = mcd.AddAssociation(model.NewAssociation(an, 0, 0))
		_ = mcd.AddLink(model.NewLink("A", an, "0", "N"))
		_ = mcd.AddLink(model.NewLink("B", an, "1", "1"))
	}

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	bt := mpd.GetTable("b")
	if bt == nil {
		t.Fatal("expected table b")
	}
	if findColumn(bt, "id_a_r_2") == nil {
		t.Errorf("expected column id_a_r_2, got %+v", bt.Columns)
	}
}

func TestTransformDuplicateTableNameReturnsError(t *testing.T) {
	mcd := model.NewMCDModel()
	e1 := model.NewEntity("Dup", 0, 0)
	e1.AddAttribute(model.Attribute{Code: "id1", Name: "id1", Type: "INT", IsIdentifier: true})
	e2 := model.NewEntity("dup", 0, 0)
	e2.AddAttribute(model.Attribute{Code: "id2", Name: "id2", Type: "INT", IsIdentifier: true})
	_ = mcd.AddEntity(e1)
	_ = mcd.AddEntity(e2)

	if _, err := transformer.TransformMCDToMPD(mcd); err == nil {
		t.Fatal("expected error for duplicate table name (case-insensitive)")
	}
}

func TestEntityPrimaryKeyFallbacks(t *testing.T) {
	t.Run("IsIdentifier flag without Identifiers list", func(t *testing.T) {
		mcd := model.NewMCDModel()
		a := model.NewEntity("A", 0, 0)
		a.Attributes = append(a.Attributes, model.Attribute{
			Code: "id_a", Name: "id_a", Type: "INT", IsIdentifier: true,
		})
		_ = mcd.AddEntity(a)
		newTestEntity(t, mcd, "B", "id_b")
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("A", "r", "0", "N"))
		_ = mcd.AddLink(model.NewLink("B", "r", "1", "1"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		b := mpd.GetTable("b")
		if _, ok := b.ForeignKeys["id_a"]; !ok {
			t.Errorf("expected FK on id_a, got %v", b.ForeignKeys)
		}
	})

	t.Run("fallback to first attribute", func(t *testing.T) {
		mcd := model.NewMCDModel()
		a := model.NewEntity("A", 0, 0)
		a.Attributes = append(a.Attributes, model.Attribute{
			Code: "code_a", Name: "code_a", Type: "INT",
		})
		_ = mcd.AddEntity(a)
		newTestEntity(t, mcd, "B", "id_b")
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("A", "r", "0", "N"))
		_ = mcd.AddLink(model.NewLink("B", "r", "1", "1"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		b := mpd.GetTable("b")
		if _, ok := b.ForeignKeys["code_a"]; !ok {
			t.Errorf("expected FK on first attribute code_a, got %v", b.ForeignKeys)
		}
	})
}

func TestAssociationAttributeCollidingWithColumnIsSkipped(t *testing.T) {
	mcd := model.NewMCDModel()
	newTestEntity(t, mcd, "A", "id_a")
	newTestEntity(t, mcd, "B", "id_b")

	assoc := model.NewAssociation("r", 0, 0)
	assoc.AddAttribute(model.Attribute{Code: "id_b", Name: "id_b", Type: "INT"})
	_ = mcd.AddAssociation(assoc)
	_ = mcd.AddLink(model.NewLink("A", "r", "0", "N"))
	_ = mcd.AddLink(model.NewLink("B", "r", "1", "1"))

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	b := mpd.GetTable("b")
	count := 0
	for _, c := range b.Columns {
		if c.Name == "id_b" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected a single id_b column, got %d", count)
	}
}

func TestForeignKeyColumnReuse(t *testing.T) {
	mcd := model.NewMCDModel()
	newTestEntity(t, mcd, "A", "id_a")

	b := model.NewEntity("B", 0, 0)
	b.AddAttribute(model.Attribute{Code: "id_b", Name: "id_b", Type: "INT", IsIdentifier: true})
	b.AddAttribute(model.Attribute{Code: "id_a", Name: "id_a", Type: "INT"})
	_ = mcd.AddEntity(b)

	_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
	_ = mcd.AddLink(model.NewLink("A", "r", "0", "N"))
	_ = mcd.AddLink(model.NewLink("B", "r", "1", "1"))

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	bt := mpd.GetTable("b")
	if got := bt.ForeignKeys["id_a"]; got != "a" {
		t.Errorf("expected FK id_a -> a, got %q", got)
	}
	col := findColumn(bt, "id_a")
	if col == nil {
		t.Fatal("expected id_a column")
	}
	if !col.NotNull {
		t.Error("expected reused FK column to be set NOT NULL (B is compulsory)")
	}
	count := 0
	for _, c := range bt.Columns {
		if c.Name == "id_a" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected reused column, no duplicate, got %d", count)
	}
}

// La colonne FK issue du reverse engineering (Association.FKColumn), éventuellement
// renommée pour l'unicité, doit être réutilisée au lieu d'ajouter un doublon.
func TestForeignKeyColumnFromReverseEngineeringReuse(t *testing.T) {
	mcd := model.NewMCDModel()
	a := model.NewEntity("A", 0, 0)
	a.AddAttribute(model.Attribute{Code: "id_a", Name: "id_a", Type: "INT", IsIdentifier: true})
	_ = mcd.AddEntity(a)

	b := model.NewEntity("B", 0, 0)
	b.AddAttribute(model.Attribute{Code: "id_b", Name: "id_b", Type: "INT", IsIdentifier: true})
	b.AddAttribute(model.Attribute{Code: "id_a_b", Name: "id_a_b", Type: "INT", IsForeignKey: true})
	b.AddAttribute(model.Attribute{Code: "id_a_2", Name: "id_a_2", Type: "INT", IsForeignKey: true})
	_ = mcd.AddEntity(b)

	for i, col := range []string{"id_a_b", "id_a_2"} {
		an := fmt.Sprintf("fk_%d", i+1)
		assoc := model.NewAssociation(an, 0, 0)
		assoc.FKColumn = col
		_ = mcd.AddAssociation(assoc)
		_ = mcd.AddLink(model.NewLink("A", an, "0", "N"))
		_ = mcd.AddLink(model.NewLink("B", an, "1", "1"))
	}

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	bt := mpd.GetTable("b")
	if len(bt.Columns) != 3 {
		t.Errorf("expected 3 columns (no duplicates), got %+v", bt.Columns)
	}
	for _, col := range []string{"id_a_b", "id_a_2"} {
		if got := bt.ForeignKeys[col]; got != "a" {
			t.Errorf("expected FK %q -> a, got %v", col, bt.ForeignKeys)
		}
	}
	if len(bt.ForeignKeys) != 2 {
		t.Errorf("expected 2 FKs, got %v", bt.ForeignKeys)
	}
}

func TestOrphanLinksAreSkipped(t *testing.T) {
	t.Run("porteuse orphan entity", func(t *testing.T) {
		mcd := model.NewMCDModel()
		newTestEntity(t, mcd, "A", "id_a")
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("A", "r", "0", "N"))
		mcd.Links = append(mcd.Links, model.NewLink("X", "r", "0", "N"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		r := mpd.GetTable("r")
		if r == nil {
			t.Fatal("expected association table r")
		}
		if len(r.ForeignKeys) != 1 {
			t.Errorf("orphan link must be skipped, got FKs %v", r.ForeignKeys)
		}
	})

	t.Run("porteuse entity without attributes", func(t *testing.T) {
		mcd := model.NewMCDModel()
		newTestEntity(t, mcd, "A", "id_a")
		_ = mcd.AddEntity(model.NewEntity("VIDE", 0, 0))
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("A", "r", "0", "N"))
		_ = mcd.AddLink(model.NewLink("VIDE", "r", "0", "N"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		r := mpd.GetTable("r")
		if r == nil {
			t.Fatal("expected association table r")
		}
		if len(r.ForeignKeys) != 1 {
			t.Errorf("attribute-less entity must be skipped, got FKs %v", r.ForeignKeys)
		}
	})

	t.Run("1:N orphan N-side entity", func(t *testing.T) {
		mcd := model.NewMCDModel()
		newTestEntity(t, mcd, "B", "id_b")
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("B", "r", "1", "1"))
		mcd.Links = append(mcd.Links, model.NewLink("X", "r", "0", "N"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		if b := mpd.GetTable("b"); b == nil || len(b.ForeignKeys) != 0 {
			t.Errorf("expected no FK when N-side entity is missing")
		}
	})

	t.Run("1:N N-side entity without attributes", func(t *testing.T) {
		mcd := model.NewMCDModel()
		_ = mcd.AddEntity(model.NewEntity("VIDE", 0, 0))
		newTestEntity(t, mcd, "B", "id_b")
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("VIDE", "r", "0", "N"))
		_ = mcd.AddLink(model.NewLink("B", "r", "1", "1"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		if b := mpd.GetTable("b"); b == nil || len(b.ForeignKeys) != 0 {
			t.Errorf("expected no FK when N-side entity has no attributes")
		}
	})

	t.Run("1:1 orphan host entity", func(t *testing.T) {
		mcd := model.NewMCDModel()
		newTestEntity(t, mcd, "A", "id_a")
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("A", "r", "1", "1"))
		mcd.Links = append(mcd.Links, model.NewLink("X", "r", "1", "1"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		if a := mpd.GetTable("a"); a == nil || len(a.ForeignKeys) != 0 {
			t.Errorf("expected no FK when the 1:1 host entity is missing")
		}
	})

	t.Run("1:1 orphan other entity", func(t *testing.T) {
		mcd := model.NewMCDModel()
		newTestEntity(t, mcd, "A", "id_a")
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("A", "r", "1", "1"))
		mcd.Links = append(mcd.Links, model.NewLink("X", "r", "0", "1"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		if a := mpd.GetTable("a"); a == nil || len(a.ForeignKeys) != 0 {
			t.Errorf("expected no FK when the 1:1 other entity is missing")
		}
	})

	t.Run("1:1 other entity without attributes", func(t *testing.T) {
		mcd := model.NewMCDModel()
		newTestEntity(t, mcd, "A", "id_a")
		_ = mcd.AddEntity(model.NewEntity("VIDE", 0, 0))
		_ = mcd.AddAssociation(model.NewAssociation("r", 0, 0))
		_ = mcd.AddLink(model.NewLink("A", "r", "1", "1"))
		_ = mcd.AddLink(model.NewLink("VIDE", "r", "0", "1"))

		mpd, err := transformer.TransformMCDToMPD(mcd)
		if err != nil {
			t.Fatalf("TransformMCDToMPD: %v", err)
		}
		if a := mpd.GetTable("a"); a == nil || len(a.ForeignKeys) != 0 {
			t.Errorf("expected no FK when the 1:1 other entity has no attributes")
		}
	})
}
