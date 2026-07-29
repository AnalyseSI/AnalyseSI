package sqlgen_test

import (
	"strings"
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/sqlgen"
)

func TestGetGeneratorUnknownSyntax(t *testing.T) {
	if _, err := sqlgen.GetGenerator("MariaDB"); err == nil {
		t.Fatal("expected error for unknown syntax")
	}
	mpd := model.NewMPDModel()
	got := sqlgen.GenerateSQL(mpd, "MariaDB")
	if !strings.HasPrefix(got, "-- Error:") {
		t.Errorf("expected error SQL, got %q", got)
	}
}

func TestRefPKFallbacks(t *testing.T) {
	// Unknown referenced table: fall back to the FK column name.
	mpd := model.NewMPDModel()
	tbl := model.NewTable("t")
	tbl.AddColumn(model.Column{Name: "id", Type: "INT", PrimaryKey: true, NotNull: true})
	tbl.AddColumn(model.Column{Name: "ref_id", Type: "INT"})
	tbl.AddForeignKey("ref_id", "missing")
	_ = mpd.AddTable(tbl)

	got := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxMySQL)
	if !strings.Contains(got, "REFERENCES missing (ref_id)") {
		t.Errorf("expected fallback reference column, got:\n%s", got)
	}

	// Referenced table without a primary key: fallback too.
	mpd2 := model.NewMPDModel()
	ref := model.NewTable("ref")
	ref.AddColumn(model.Column{Name: "x", Type: "INT"})
	_ = mpd2.AddTable(ref)
	tbl2 := model.NewTable("t")
	tbl2.AddColumn(model.Column{Name: "ref_id", Type: "INT"})
	tbl2.AddForeignKey("ref_id", "ref")
	_ = mpd2.AddTable(tbl2)

	got2 := sqlgen.GenerateSQL(mpd2, sqlgen.SyntaxMySQL)
	if !strings.Contains(got2, "REFERENCES ref (ref_id)") {
		t.Errorf("expected fallback when referenced table has no PK, got:\n%s", got2)
	}
}

// La FK suit le pattern FOREIGN KEY (X) REFERENCES Y (X) lorsque la colonne X
// existe dans Y ; sinon exception : référence de la clé primaire de Y.
func TestForeignKeyReferencesSameNameColumnWhenPresent(t *testing.T) {
	mpd := model.NewMPDModel()
	ref := model.NewTable("ref")
	ref.AddColumn(model.Column{Name: "id", Type: "INT", PrimaryKey: true, NotNull: true})
	ref.AddColumn(model.Column{Name: "fk_ref", Type: "INT", Unique: true})
	_ = mpd.AddTable(ref)

	tbl := model.NewTable("t")
	tbl.AddColumn(model.Column{Name: "id", Type: "INT", PrimaryKey: true, NotNull: true})
	tbl.AddColumn(model.Column{Name: "fk_ref", Type: "INT"})
	tbl.AddForeignKey("fk_ref", "ref")
	_ = mpd.AddTable(tbl)

	for _, syn := range []string{sqlgen.SyntaxMySQL, sqlgen.SyntaxPostgreSQL, sqlgen.SyntaxOracle} {
		got := sqlgen.GenerateSQL(mpd, syn)
		want := "ALTER TABLE t ADD CONSTRAINT FK_t_fk_ref FOREIGN KEY (fk_ref) REFERENCES ref (fk_ref);"
		if !strings.Contains(got, want) {
			t.Errorf("%s: expected %q, got:\n%s", syn, want, got)
		}
	}
	// SQLite n'accepte pas ALTER TABLE ADD CONSTRAINT : forme inline nommée.
	gotSQLite := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxSQLite)
	wantSQLite := "CONSTRAINT FK_t_fk_ref FOREIGN KEY (fk_ref) REFERENCES ref (fk_ref)"
	if !strings.Contains(gotSQLite, wantSQLite) {
		t.Errorf("SQLite: expected %q, got:\n%s", wantSQLite, gotSQLite)
	}

	// Exception : X absente de Y → référence de la clé primaire de Y.
	mpd2 := model.NewMPDModel()
	ref2 := model.NewTable("ref")
	ref2.AddColumn(model.Column{Name: "id", Type: "INT", PrimaryKey: true, NotNull: true})
	_ = mpd2.AddTable(ref2)
	tbl2 := model.NewTable("t")
	tbl2.AddColumn(model.Column{Name: "id", Type: "INT", PrimaryKey: true, NotNull: true})
	tbl2.AddColumn(model.Column{Name: "ref_id", Type: "INT"})
	tbl2.AddForeignKey("ref_id", "ref")
	_ = mpd2.AddTable(tbl2)
	got := sqlgen.GenerateSQL(mpd2, sqlgen.SyntaxMySQL)
	if !strings.Contains(got, "FOREIGN KEY (ref_id) REFERENCES ref (id)") {
		t.Errorf("expected exception fallback to PK ref(id), got:\n%s", got)
	}
}

func TestPostgreSQLTypeMappingsAndConstraints(t *testing.T) {
	mpd := model.NewMPDModel()
	tbl := model.NewTable("t")
	tbl.AddColumn(model.Column{Name: "id", Type: "BIGINT", PrimaryKey: true, NotNull: true})
	tbl.AddColumn(model.Column{Name: "dt", Type: "DATETIME"})
	tbl.AddColumn(model.Column{Name: "code", Type: "VARCHAR", Size: 10, Unique: true})
	_ = mpd.AddTable(tbl)

	got := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxPostgreSQL)
	for _, w := range []string{"id BIGSERIAL NOT NULL", "dt TIMESTAMP", "code VARCHAR(10) UNIQUE"} {
		if !strings.Contains(got, w) {
			t.Errorf("PostgreSQL: expected %q in:\n%s", w, got)
		}
	}

	// Composite PK must not use SERIAL.
	mpd2 := model.NewMPDModel()
	t2 := model.NewTable("c")
	t2.AddColumn(model.Column{Name: "a", Type: "INT", PrimaryKey: true, NotNull: true})
	t2.AddColumn(model.Column{Name: "b", Type: "INT", PrimaryKey: true, NotNull: true})
	_ = mpd2.AddTable(t2)
	if got2 := sqlgen.GenerateSQL(mpd2, sqlgen.SyntaxPostgreSQL); strings.Contains(got2, "SERIAL") {
		t.Errorf("composite PK must not use SERIAL:\n%s", got2)
	}
}

func TestSQLiteTypeMappingsAndConstraints(t *testing.T) {
	mpd := model.NewMPDModel()
	tbl := model.NewTable("t")
	tbl.AddColumn(model.Column{Name: "id", Type: "INT", PrimaryKey: true, NotNull: true})
	tbl.AddColumn(model.Column{Name: "big", Type: "BIGINT"})
	tbl.AddColumn(model.Column{Name: "dt", Type: "DATETIME"})
	tbl.AddColumn(model.Column{Name: "code", Type: "VARCHAR", Size: 10, Unique: true})
	_ = mpd.AddTable(tbl)

	got := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxSQLite)
	for _, w := range []string{"id INTEGER NOT NULL PRIMARY KEY", "big INTEGER", "dt TEXT", "code TEXT UNIQUE"} {
		if !strings.Contains(got, w) {
			t.Errorf("SQLite: expected %q in:\n%s", w, got)
		}
	}

	// Composite PK uses the table-level PRIMARY KEY clause.
	mpd2 := model.NewMPDModel()
	t2 := model.NewTable("c")
	t2.AddColumn(model.Column{Name: "a", Type: "INT", PrimaryKey: true, NotNull: true})
	t2.AddColumn(model.Column{Name: "b", Type: "INT", PrimaryKey: true, NotNull: true})
	_ = mpd2.AddTable(t2)
	if got2 := sqlgen.GenerateSQL(mpd2, sqlgen.SyntaxSQLite); !strings.Contains(got2, "PRIMARY KEY (a, b)") {
		t.Errorf("expected composite PRIMARY KEY clause:\n%s", got2)
	}
}

func TestOracleColumnTypeEdgeCases(t *testing.T) {
	mpd := model.NewMPDModel()
	tbl := model.NewTable("t")
	tbl.AddColumn(model.Column{Name: "v0", Type: "VARCHAR", Size: 0})
	tbl.AddColumn(model.Column{Name: "nv0", Type: "NVARCHAR", Size: 0})
	tbl.AddColumn(model.Column{Name: "dec", Type: "DECIMAL", Size: 12})
	tbl.AddColumn(model.Column{Name: "num", Type: "NUMERIC"})
	tbl.AddColumn(model.Column{Name: "geom", Type: "GEOMETRY", Size: 10})
	tbl.AddColumn(model.Column{Name: "money", Type: "MONEY"})
	_ = mpd.AddTable(tbl)

	got := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxOracle)
	for _, w := range []string{
		"v0 VARCHAR2(4000)",
		"nv0 NVARCHAR2(4000)",
		"dec NUMBER(12)",
		"num NUMBER",
		"geom GEOMETRY(10)",
		"money MONEY",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("Oracle: expected %q in:\n%s", w, got)
		}
	}
}
