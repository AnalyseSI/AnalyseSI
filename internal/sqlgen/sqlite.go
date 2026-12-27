package sqlgen

import (
	"fmt"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
)

// SQLite generator
type SQLiteGen struct{}

func (SQLiteGen) Name() string { return SyntaxSQLite }

func (SQLiteGen) DropTable(tbl *model.Table) string {
	return fmt.Sprintf("DROP TABLE IF EXISTS %s ;", tbl.Name)
}

func (SQLiteGen) CreateTable(tbl *model.Table, mpd *model.MPDModel) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("CREATE TABLE %s (", tbl.Name))

	first := true
	firstCol := true
	pkHandled := false

	for _, col := range tbl.Columns {
		if !first {
			sb.WriteString(",")
		}
		first = false

		colType := col.Type

		// Type mappings for SQLite
		if colType == "INT" {
			colType = "INTEGER"
		} else if colType == "BIGINT" {
			colType = "INTEGER"
		} else if colType == "VARCHAR" {
			colType = "TEXT"
		} else if colType == "DATETIME" {
			colType = "TEXT"
		}

		colDef := fmt.Sprintf("\n%s %s", col.Name, colType)

		if col.NotNull {
			colDef += " NOT NULL"
		}
		if col.Unique {
			colDef += " UNIQUE"
		}
		// Single PK → inline PRIMARY KEY (auto-increment)
		if firstCol && col.PrimaryKey && len(tbl.PrimaryKeys) == 1 {
			colDef += " PRIMARY KEY"
			pkHandled = true
		}
		firstCol = false
		sb.WriteString(colDef)
	}

	// Composite PK clause
	if len(tbl.PrimaryKeys) > 0 && !(pkHandled && len(tbl.PrimaryKeys) == 1) {
		sb.WriteString(fmt.Sprintf(",\nPRIMARY KEY (%s)", strings.Join(tbl.PrimaryKeys, ", ")))
	}

	// Inline foreign keys (SQLite doesn't support ALTER TABLE ADD FK).
	// Same naming rule as the ALTER TABLE variants: CONSTRAINT FK_T_X
	// FOREIGN KEY (X) REFERENCES Y (X).
	for _, colName := range sortedForeignKeyColumns(tbl) {
		refTable := tbl.ForeignKeys[colName]
		refPKCol := refPK(mpd, refTable, colName)
		sb.WriteString(fmt.Sprintf(",\nCONSTRAINT FK_%s_%s FOREIGN KEY (%s) REFERENCES %s (%s)",
			tbl.Name, colName, colName, refTable, refPKCol))
	}

	sb.WriteString(" );\n")
	return sb.String()
}

func (SQLiteGen) ForeignKeys(tbl *model.Table, mpd *model.MPDModel) string {
	return "" // inline dans CREATE TABLE
}

func (SQLiteGen) TypesWithoutSize() map[string]bool {
	// SQLite ignore toutes les tailles, mais l'interface force l'implémentation
	return map[string]bool{}
}
