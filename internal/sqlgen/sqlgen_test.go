package sqlgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/parser"
	"github.com/brunodabo/analysesi/internal/sqlgen"
	"github.com/brunodabo/analysesi/internal/transformer"
)

func parseAndGenerate(t *testing.T, name string, syntax string) string {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", name)
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open %s: %v", name, err)
	}
	defer f.Close()

	mcd, err := parser.ParseASI(f)
	if err != nil {
		t.Fatalf("ParseASI(%s) failed: %v", name, err)
	}

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD(%s) failed: %v", name, err)
	}

	return sqlgen.GenerateSQL(mpd, syntax)
}

func TestGenerateSQLCase001(t *testing.T) {
	sql := parseAndGenerate(t, "test-001.asi", sqlgen.SyntaxMySQL)
	t.Logf("Generated SQL:\n%s", sql)

	checks := []struct {
		name string
		fn   func(string) bool
	}{
		{"has CREATE TABLE societe", func(s string) bool { return strings.Contains(s, "CREATE TABLE societe") }},
		{"has CREATE TABLE employe", func(s string) bool { return strings.Contains(s, "CREATE TABLE employe") }},
		{"has PRIMARY KEY", func(s string) bool { return strings.Contains(s, "PRIMARY KEY") }},
		{"has FOREIGN KEY", func(s string) bool { return strings.Contains(s, "FOREIGN KEY") }},
		{"has REFERENCES", func(s string) bool { return strings.Contains(s, "REFERENCES") }},
		{"has ENGINE=InnoDB", func(s string) bool { return strings.Contains(s, "ENGINE=InnoDB") }},
		{"has DROP TABLE IF EXISTS", func(s string) bool { return strings.Contains(s, "DROP TABLE IF EXISTS") }},
		{"has id_societe column", func(s string) bool { return strings.Contains(s, "id_societe") }},
		{"has VARCHAR(30)", func(s string) bool { return strings.Contains(s, "VARCHAR(30)") }},
	}

	for _, c := range checks {
		if !c.fn(sql) {
			t.Errorf("FAIL: %s", c.name)
		}
	}
}

func TestGenerateSQLMySQLSyntax(t *testing.T) {
	sql := parseAndGenerate(t, "test-001.asi", sqlgen.SyntaxMySQL)
	if !strings.Contains(sql, "ENGINE=InnoDB") {
		t.Error("expected MySQL ENGINE=InnoDB")
	}
	if !strings.Contains(sql, "DROP TABLE IF EXISTS") {
		t.Error("expected DROP TABLE IF EXISTS")
	}
	if strings.Contains(sql, "DECLARE") {
		t.Error("MySQL should not contain Oracle DECLARE")
	}
}

func TestGenerateSQLPostgreSQLSyntax(t *testing.T) {
	sql := parseAndGenerate(t, "test-001.asi", sqlgen.SyntaxPostgreSQL)
	if strings.Contains(sql, "ENGINE=InnoDB") {
		t.Error("PostgreSQL should not contain ENGINE=InnoDB")
	}
	if !strings.Contains(sql, "DROP TABLE IF EXISTS") {
		t.Error("expected DROP TABLE IF EXISTS")
	}
	if strings.Contains(sql, "AUTO_INCREMENT") {
		t.Error("PostgreSQL should not have AUTO_INCREMENT")
	}
}

func TestGenerateSQLOracleSyntax(t *testing.T) {
	sql := parseAndGenerate(t, "test-001.asi", sqlgen.SyntaxOracle)
	if !strings.Contains(sql, "DECLARE") {
		t.Error("Oracle SQL should contain DECLARE")
	}
	if !strings.Contains(sql, "EXECUTE IMMEDIATE") {
		t.Error("Oracle SQL should use EXECUTE IMMEDIATE")
	}
	if !strings.Contains(sql, "CASCADE CONSTRAINTS") {
		t.Error("Oracle SQL should use CASCADE CONSTRAINTS")
	}
	if strings.Contains(sql, "DROP TABLE IF EXISTS") {
		t.Error("Oracle should not have DROP TABLE IF EXISTS")
	}
}

func TestGenerateSQLSQLiteSyntax(t *testing.T) {
	sql := parseAndGenerate(t, "test-001.asi", sqlgen.SyntaxSQLite)
	if strings.Contains(sql, "ENGINE=InnoDB") {
		t.Error("SQLite should not contain ENGINE=InnoDB")
	}
	if strings.Contains(sql, "AUTO_INCREMENT") {
		t.Error("SQLite should not have AUTO_INCREMENT")
	}
	if !strings.Contains(sql, "INTEGER") {
		t.Error("SQLite should use INTEGER type")
	}
	if !strings.Contains(sql, "FOREIGN KEY") {
		t.Error("SQLite should have inline FOREIGN KEY")
	}
	if !strings.Contains(sql, "DROP TABLE IF EXISTS") {
		t.Error("expected DROP TABLE IF EXISTS")
	}
}

func TestGenerateSQLFromAllCases(t *testing.T) {
	cases := []struct {
		name     string
		syntaxes []string
	}{
		{"test-001.asi", []string{sqlgen.SyntaxMySQL, sqlgen.SyntaxPostgreSQL, sqlgen.SyntaxOracle, sqlgen.SyntaxSQLite}},
		{"test-002.asi", []string{sqlgen.SyntaxMySQL}},
		{"test-003.asi", []string{sqlgen.SyntaxMySQL}},
		{"test-004.asi", []string{sqlgen.SyntaxMySQL}},
		{"test-005.asi", []string{sqlgen.SyntaxMySQL}},
		{"test-006.asi", []string{sqlgen.SyntaxMySQL}},
		{"test-007.asi", []string{sqlgen.SyntaxMySQL}},
		{"test-008.asi", []string{sqlgen.SyntaxMySQL}},
		{"test-009.asi", []string{sqlgen.SyntaxMySQL}},
	}

	for _, tc := range cases {
		for _, syntax := range tc.syntaxes {
			t.Run(tc.name+":"+syntax, func(t *testing.T) {
				sql := parseAndGenerate(t, tc.name, syntax)
				if len(sql) == 0 {
					t.Fatal("generated SQL is empty")
				}
				if !strings.Contains(sql, "CREATE TABLE") {
					t.Error("no CREATE TABLE statement found")
				}
				if !strings.Contains(sql, "PRIMARY KEY") {
					t.Error("no PRIMARY KEY found")
				}
			})
		}
	}
}

func TestGenerateSQLManyToMany(t *testing.T) {
	mcd := model.NewMCDModel()

	student := model.NewEntity("STUDENT", 0, 0)
	student.AddAttribute(model.Attribute{Code: "id_student", Name: "id_student", Type: "INT", IsIdentifier: true})
	student.AddAttribute(model.Attribute{Code: "name", Name: "name", Type: "VARCHAR", Size: 50})
	_ = mcd.AddToDictionary(model.Attribute{Code: "id_student", Name: "id_student", Type: "INT"})
	_ = mcd.AddToDictionary(model.Attribute{Code: "name", Name: "name", Type: "VARCHAR", Size: 50})
	_ = mcd.AddEntity(student)

	course := model.NewEntity("COURSE", 0, 0)
	course.AddAttribute(model.Attribute{Code: "id_course", Name: "id_course", Type: "INT", IsIdentifier: true})
	course.AddAttribute(model.Attribute{Code: "title", Name: "title", Type: "VARCHAR", Size: 100})
	_ = mcd.AddToDictionary(model.Attribute{Code: "id_course", Name: "id_course", Type: "INT"})
	_ = mcd.AddToDictionary(model.Attribute{Code: "title", Name: "title", Type: "VARCHAR", Size: 100})
	_ = mcd.AddEntity(course)

	assoc := model.NewAssociation("student_course", 0, 0)
	_ = mcd.AddAssociation(assoc)
	_ = mcd.AddLink(model.NewLink("STUDENT", "student_course", "0", "N"))
	_ = mcd.AddLink(model.NewLink("COURSE", "student_course", "0", "N"))

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("Transform failed: %v", err)
	}

	sql := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxMySQL)
	t.Logf("Many-to-many SQL:\n%s", sql)

	if !strings.Contains(sql, "CREATE TABLE student_course") {
		t.Error("expected junction table 'student_course'")
	}
	if !strings.Contains(sql, "REFERENCES student") {
		t.Error("expected FK reference to student")
	}
	if !strings.Contains(sql, "REFERENCES course") {
		t.Error("expected FK reference to course")
	}

	// The junction table has a composite primary key made of two FK columns:
	// AUTO_INCREMENT must not be emitted on its first column.
	idx := strings.Index(sql, "CREATE TABLE student_course")
	if idx < 0 {
		t.Fatal("junction table not found")
	}
	junction := sql[idx:]
	if end := strings.Index(junction, "ENGINE=InnoDB"); end >= 0 {
		junction = junction[:end]
	}
	if strings.Contains(junction, "AUTO_INCREMENT") {
		t.Errorf("junction table must not use AUTO_INCREMENT:\n%s", junction)
	}
}

func TestAllGeneratorsImplementInterface(t *testing.T) {
	for _, name := range []string{sqlgen.SyntaxMySQL, sqlgen.SyntaxPostgreSQL, sqlgen.SyntaxOracle, sqlgen.SyntaxSQLite} {
		g, err := sqlgen.GetGenerator(name)
		if err != nil {
			t.Fatalf("GetGenerator(%q) failed: %v", name, err)
		}
		// Verify TypesWithoutSize returns non-nil
		ns := g.TypesWithoutSize()
		if ns == nil {
			t.Errorf("%s: TypesWithoutSize() returns nil", name)
		}
		if len(ns) == 0 && name != sqlgen.SyntaxSQLite {
			t.Errorf("%s: TypesWithoutSize() is empty, expected non-empty", name)
		}
		// Verify Name
		if g.Name() != name {
			t.Errorf("expected Name()=%q, got %q", name, g.Name())
		}
	}
}
