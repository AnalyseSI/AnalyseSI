// Package integration contains end-to-end tests that exercise the real CLI
// binary and cross-package pipelines (ASI → MCD → MPD → SQL, SQL reverse
// engineering, SQLite import). They are slower than the unit tests; run them
// with `make test-integration` or `go test ./internal/integration/ -v`.
package integration

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/brunodabo/analysesi/internal/asioutil"
	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/parser"
	"github.com/brunodabo/analysesi/internal/sqlgen"
	"github.com/brunodabo/analysesi/internal/sqlitedb"
	"github.com/brunodabo/analysesi/internal/sqlparser"
	"github.com/brunodabo/analysesi/internal/transformer"
)

var cliBin string

// root returns the module root directory (the package dir is internal/integration).
func root() string {
	r, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		panic(err)
	}
	return r
}

// TestMain builds the CLI binary once for all integration tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "analysesi-cli")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cliBin = filepath.Join(dir, "analysesi-cli")
	build := exec.Command("go", "build", "-o", cliBin, "./cmd/analysesi")
	build.Dir = root()
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building CLI: %v\n%s", err, out)
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func requireIntegration(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test skipped in -short mode")
	}
}

// TestIntegrationCLIAllFixturesAllSyntaxes runs the real CLI binary on every
// .asi fixture for every supported syntax and compares stdout, byte for byte,
// with the corresponding golden reference.
func TestIntegrationCLIAllFixturesAllSyntaxes(t *testing.T) {
	requireIntegration(t)

	fixtures, err := filepath.Glob(filepath.Join(root(), "testdata", "*.asi"))
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}
	syntaxes := []string{"MySQL", "PostgreSQL", "OracleDB", "SQLite"}

	for _, asi := range fixtures {
		name := strings.TrimSuffix(filepath.Base(asi), ".asi")
		for _, syn := range syntaxes {
			t.Run(name+"/"+syn, func(t *testing.T) {
				cmd := exec.Command(cliBin, "-input", asi, "-syntax", syn)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("CLI failed: %v\n%s", err, out)
				}
				golden := filepath.Join(root(), "internal", "golden", "testdata", "golden",
					name+"."+strings.ToLower(syn)+".sql")
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("read golden: %v", err)
				}
				if string(out) != string(want) {
					t.Errorf("CLI output differs from golden %s", golden)
				}
			})
		}
	}
}

// TestIntegrationASIRoundTrip exercises parser → asioutil → transformer → sqlgen
// end to end: parse .asi, export it, re-import it and check the generated SQL
// is identical.
func TestIntegrationASIRoundTrip(t *testing.T) {
	requireIntegration(t)

	// Known round-trip issues with multi-FK ordering (same list as asioutil).
	skip := map[string]bool{"test-003": true, "test-004": true, "test-008": true}

	fixtures, err := filepath.Glob(filepath.Join(root(), "testdata", "*.asi"))
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}
	for _, asi := range fixtures {
		name := strings.TrimSuffix(filepath.Base(asi), ".asi")
		if skip[name] {
			continue
		}
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(asi)
			if err != nil {
				t.Fatal(err)
			}
			mcd1, err := parser.ParseASI(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}

			tmp := filepath.Join(t.TempDir(), "roundtrip.asi")
			if err := asioutil.ExportASIToFile(mcd1, tmp); err != nil {
				t.Fatalf("export: %v", err)
			}
			mcd2, err := asioutil.ImportASIFromFile(tmp)
			if err != nil {
				t.Fatalf("import: %v", err)
			}

			mpd1, err := transformer.TransformMCDToMPD(mcd1)
			if err != nil {
				t.Fatalf("transform: %v", err)
			}
			mpd2, err := transformer.TransformMCDToMPD(mcd2)
			if err != nil {
				t.Fatalf("transform: %v", err)
			}
			if sql1, sql2 := sqlgen.GenerateSQL(mpd1, sqlgen.SyntaxMySQL), sqlgen.GenerateSQL(mpd2, sqlgen.SyntaxMySQL); sql1 != sql2 {
				t.Errorf("SQL differs after .asi round-trip")
			}
		})
	}
}

// fkTargets counts, per (source table → referenced table) pair, the number of
// foreign keys declared in a model.
func fkTargets(mpd *model.MPDModel) map[string]int {
	out := make(map[string]int)
	for _, tbl := range mpd.Tables {
		for _, ref := range tbl.ForeignKeys {
			out[tbl.Name+"->"+ref]++
		}
	}
	return out
}

// TestIntegrationSQLRoundTrip exercises the reverse-engineering path end to end:
// generate SQL, parse it back into an MCD, transform it again and generate SQL.
// It also checks that the foreign-key targets are preserved across the round-trip.
func TestIntegrationSQLRoundTrip(t *testing.T) {
	requireIntegration(t)

	fixtures, err := filepath.Glob(filepath.Join(root(), "testdata", "*.asi"))
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}
	for _, asi := range fixtures {
		name := strings.TrimSuffix(filepath.Base(asi), ".asi")
		for _, syntax := range []string{"MySQL", "PostgreSQL", "OracleDB", "SQLite"} {
			t.Run(name+"/"+syntax, func(t *testing.T) {
				f, err := os.Open(asi)
				if err != nil {
					t.Fatal(err)
				}
				mcd, err := parser.ParseASI(f)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
				mpd, err := transformer.TransformMCDToMPD(mcd)
				if err != nil {
					t.Fatal(err)
				}

				sqlText := sqlgen.GenerateSQL(mpd, syntax)
				tables, err := sqlparser.ParseSQL(sqlText)
				if err != nil {
					t.Fatalf("ParseSQL: %v", err)
				}
				if len(tables) != len(mpd.Tables) {
					t.Fatalf("parsed %d tables, model has %d", len(tables), len(mpd.Tables))
				}

				mcd2 := sqlparser.TablesToMCDWithHeuristics(tables)
				mpd2, err := transformer.TransformMCDToMPD(mcd2)
				if err != nil {
					t.Fatalf("transform after reverse: %v", err)
				}
				if out := sqlgen.GenerateSQL(mpd2, sqlgen.SyntaxMySQL); !strings.Contains(out, "CREATE TABLE") {
					t.Errorf("reverse round-trip produced no CREATE TABLE:\n%s", out)
				}

				// FK targets (source table -> referenced table) must survive the round-trip.
				before, after := fkTargets(mpd), fkTargets(mpd2)
				if fmt.Sprint(before) != fmt.Sprint(after) {
					t.Errorf("FK targets not preserved across SQL round-trip: before=%v after=%v", before, after)
				}

				// Existing FK columns must be reused, never duplicated: every table
				// keeps the same column count after the round-trip.
				for _, tbl := range mpd.Tables {
					tbl2 := mpd2.GetTable(tbl.Name)
					if tbl2 == nil {
						t.Errorf("table %s missing after round-trip", tbl.Name)
						continue
					}
					if len(tbl2.Columns) != len(tbl.Columns) {
						t.Errorf("table %s: %d columns before round-trip, %d after (columns=%+v)",
							tbl.Name, len(tbl.Columns), len(tbl2.Columns), tbl2.Columns)
					}
				}
			})
		}
	}
}

// TestIntegrationSQLiteImportToSQL crée une vraie base SQLite, l'importe,
// transforme le MCD obtenu et génère le SQL.
func TestIntegrationSQLiteImportToSQL(t *testing.T) {
	requireIntegration(t)

	dbPath := filepath.Join(t.TempDir(), "shop.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_, err = db.Exec(`
CREATE TABLE client (id_client INTEGER PRIMARY KEY, nom TEXT);
CREATE TABLE commande (
  id_commande INTEGER PRIMARY KEY,
  id_client INTEGER,
  FOREIGN KEY (id_client) REFERENCES client(id_client)
);`)
	db.Close()
	if err != nil {
		t.Fatalf("create schema: %v", err)
	}

	mcd, err := sqlitedb.ImportDB(dbPath)
	if err != nil {
		t.Fatalf("ImportDB: %v", err)
	}
	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	out := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxMySQL)
	for _, want := range []string{"CREATE TABLE client", "CREATE TABLE commande", "FOREIGN KEY"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in generated SQL:\n%s", want, out)
		}
	}
}
