package sqlgen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
)

// Syntax constants for SQL generation.
const (
	SyntaxMySQL      = "MySQL"
	SyntaxPostgreSQL = "PostgreSQL"
	SyntaxOracle     = "OracleDB"
	SyntaxSQLite     = "SQLite"
)

// Generator generates SQL DDL for a specific database syntax.
type Generator interface {
	// Name returns the syntax name.
	Name() string
	// DropTable returns the DROP TABLE statement.
	DropTable(tbl *model.Table) string
	// CreateTable returns the CREATE TABLE statement with inline FK.
	CreateTable(tbl *model.Table, mpd *model.MPDModel) string
	// ForeignKeys returns ALTER TABLE statements for FK constraints (empty if inline).
	ForeignKeys(tbl *model.Table, mpd *model.MPDModel) string
	// TypesWithoutSize returns the set of SQL types that should not have a size suffix.
	TypesWithoutSize() map[string]bool
}

// generators maps syntax names to their implementation.
var generators = map[string]Generator{}

func init() {
	register(MySQLGen{})
	register(PostgreSQLGen{})
	register(OracleGen{})
	register(SQLiteGen{})
}

func register(g Generator) {
	generators[g.Name()] = g
}

// GetGenerator returns the generator for the given syntax name.
func GetGenerator(syntax string) (Generator, error) {
	g, ok := generators[syntax]
	if !ok {
		available := make([]string, 0, len(generators))
		for name := range generators {
			available = append(available, name)
		}
		return nil, fmt.Errorf("unknown syntax %q (available: %s)", syntax, strings.Join(available, ", "))
	}
	return g, nil
}

// GenerateSQL generates SQL DDL statements from the physical data model.
func GenerateSQL(mpd *model.MPDModel, syntax string) string {
	gen, err := GetGenerator(syntax)
	if err != nil {
		return "-- Error: " + err.Error()
	}

	var sb strings.Builder
	for _, tbl := range mpd.Tables {
		sb.WriteString(gen.DropTable(tbl))
		sb.WriteString("\n")
		sb.WriteString(gen.CreateTable(tbl, mpd))
		sb.WriteString("\n")
	}

	for _, tbl := range mpd.Tables {
		fk := gen.ForeignKeys(tbl, mpd)
		if fk != "" {
			sb.WriteString(fk)
		}
	}

	return sb.String()
}

// sortedForeignKeyColumns returns the foreign-key column names of a table in a
// stable, deterministic order. Iterating a Go map directly yields a random
// order, which would make generated SQL (and therefore golden-file tests)
// non-reproducible from one run to the next.
func sortedForeignKeyColumns(tbl *model.Table) []string {
	cols := make([]string, 0, len(tbl.ForeignKeys))
	for col := range tbl.ForeignKeys {
		cols = append(cols, col)
	}
	sort.Strings(cols)
	return cols
}

// alterForeignKeys returns the ALTER TABLE ... ADD CONSTRAINT FK_T_X
// statements for all foreign keys of tbl, using the formal pattern
// ALTER TABLE T ADD CONSTRAINT FK_T_X FOREIGN KEY (X) REFERENCES Y (X);
// (see refPK for the referenced column / exception rules).
func alterForeignKeys(tbl *model.Table, mpd *model.MPDModel) string {
	if len(tbl.ForeignKeys) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, colName := range sortedForeignKeyColumns(tbl) {
		refTable := tbl.ForeignKeys[colName]
		rpk := refPK(mpd, refTable, colName)
		sb.WriteString(fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT FK_%s_%s FOREIGN KEY (%s) REFERENCES %s (%s);\n",
			tbl.Name, tbl.Name, colName, colName, refTable, rpk))
	}
	return sb.String()
}

// refPK returns the column referenced by a foreign key pointing to refTable.
// Rule: the FK follows the pattern FOREIGN KEY (X) REFERENCES Y (X) — when the
// referenced table has a column named like the FK column (X), that column is
// referenced. Exception: when X does not exist in Y (e.g. multiple FKs to the
// same primary key with deduplicated FK column names), the primary key of the
// referenced table is used. fallback is the FK column name.
func refPK(mpd *model.MPDModel, refTable, fallback string) string {
	refTbl := mpd.GetTable(refTable)
	if refTbl == nil {
		return fallback
	}
	for _, c := range refTbl.Columns {
		if c.Name == fallback {
			return fallback
		}
	}
	if len(refTbl.PrimaryKeys) > 0 {
		return refTbl.PrimaryKeys[0]
	}
	return fallback
}

// isIntegerType reports whether t is an integer SQL type eligible for
// auto-increment / sequence generation.
func isIntegerType(t string) bool {
	switch strings.ToUpper(t) {
	case "INT", "INTEGER", "BIGINT", "SMALLINT", "TINYINT", "MEDIUMINT":
		return true
	}
	return false
}
