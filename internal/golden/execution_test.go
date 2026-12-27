package golden

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/parser"
	"github.com/brunodabo/analysesi/internal/sqlgen"
	"github.com/brunodabo/analysesi/internal/sqlparser"
	"github.com/brunodabo/analysesi/internal/transformer"
)

// generateMPD runs the ASI → MPD part of the pipeline and returns the model.
func generateMPD(t *testing.T, name string) *model.MPDModel {
	t.Helper()

	f, err := os.Open(filepath.Join("..", "..", "testdata", name+".asi"))
	if err != nil {
		t.Fatalf("open fixture %s: %v", name, err)
	}
	defer f.Close()

	mcd, err := parser.ParseASI(f)
	if err != nil {
		t.Fatalf("ParseASI(%s): %v", name, err)
	}
	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD(%s): %v", name, err)
	}
	return mpd
}

// TestGeneratedSQLiteIsExecutable proves the generated SQL is valid DDL by
// executing it on a real SQLite engine (pure-Go driver, no external binary).
// It then checks the created schema matches the model: same tables and same
// number of foreign keys per table.
func TestGeneratedSQLiteIsExecutable(t *testing.T) {
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			mpd := generateMPD(t, name)
			ddl := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxSQLite)

			db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "schema.db"))
			if err != nil {
				t.Fatalf("open sqlite: %v", err)
			}
			defer db.Close()

			if _, err := db.Exec(ddl); err != nil {
				t.Fatalf("generated SQLite DDL failed to execute: %v\n--- DDL ---\n%s", err, ddl)
			}

			// Tables created by the DDL must match the model tables.
			rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")
			if err != nil {
				t.Fatalf("query sqlite_master: %v", err)
			}
			var got []string
			for rows.Next() {
				var n string
				if err := rows.Scan(&n); err != nil {
					t.Fatalf("scan table name: %v", err)
				}
				got = append(got, n)
			}
			rows.Close()

			var want []string
			for _, tbl := range mpd.Tables {
				want = append(want, tbl.Name)
			}
			sort.Strings(got)
			sort.Strings(want)
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("tables created = %v, model expects %v", got, want)
			}

			// Foreign keys declared in SQLite must match the model.
			for _, tbl := range mpd.Tables {
				var fkCount int
				q := fmt.Sprintf("SELECT COUNT(*) FROM pragma_foreign_key_list('%s')", tbl.Name)
				if err := db.QueryRow(q).Scan(&fkCount); err != nil {
					t.Fatalf("pragma_foreign_key_list(%s): %v", tbl.Name, err)
				}
				if fkCount != len(tbl.ForeignKeys) {
					t.Errorf("table %s: %d FK(s) in SQLite, model expects %d", tbl.Name, fkCount, len(tbl.ForeignKeys))
				}
			}
		})
	}
}

// TestGeneratedSQLRoundTrips verifies that the SQL generated for every syntax
// can be parsed back by the project's own SQL parser and yields the same
// tables and column counts as the model. This is a Go-only self-check: no
// external database and no legacy reference is involved.
func TestGeneratedSQLRoundTrips(t *testing.T) {
	for _, name := range cases {
		for _, syntax := range syntaxes {
			t.Run(name+"/"+syntax, func(t *testing.T) {
				mpd := generateMPD(t, name)
				ddl := sqlgen.GenerateSQL(mpd, syntax)

				parsed, err := sqlparser.ParseSQL(ddl)
				if err != nil {
					t.Fatalf("ParseSQL on generated %s SQL: %v\n%s", syntax, err, ddl)
				}

				if len(parsed) != len(mpd.Tables) {
					t.Fatalf("parsed %d table(s), model has %d\n%s", len(parsed), len(mpd.Tables), ddl)
				}

				byName := make(map[string]sqlparser.ParsedTable, len(parsed))
				for _, p := range parsed {
					byName[p.Name] = p
				}
				for _, tbl := range mpd.Tables {
					p, ok := byName[tbl.Name]
					if !ok {
						t.Errorf("table %q missing from parsed SQL", tbl.Name)
						continue
					}
					if len(p.Columns) != len(tbl.Columns) {
						t.Errorf("table %q: parsed %d column(s), model has %d", tbl.Name, len(p.Columns), len(tbl.Columns))
					}
				}
			})
		}
	}
}
