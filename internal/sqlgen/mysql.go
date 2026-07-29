package sqlgen

import (
	"fmt"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
)

type MySQLGen struct{}

func (MySQLGen) Name() string { return SyntaxMySQL }

func (MySQLGen) TypesWithoutSize() map[string]bool {
	return map[string]bool{
		"BIT": true, "BOOL": true, "BOOLEAN": true, "BLOB": true,
		"DATE": true, "DATETIME": true, "ENUM": true,
		"LONGBLOB": true, "LONGTEXT": true,
		"MEDIUMBLOB": true, "MEDIUMTEXT": true,
		"SET": true, "TEXT": true, "TIME": true, "TINYTEXT": true, "YEAR": true,
	}
}

func (MySQLGen) DropTable(tbl *model.Table) string {
	return fmt.Sprintf("DROP TABLE IF EXISTS %s ;", tbl.Name)
}

func (MySQLGen) CreateTable(tbl *model.Table, mpd *model.MPDModel) string {
	// Les types sans taille sont définis dans TypesWithoutSize() via l'interface.
	// On appelle la méthode pour garantir la cohérence.
	noSize := MySQLGen{}.TypesWithoutSize()

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("CREATE TABLE %s (", tbl.Name))
	first := true

	for _, col := range tbl.Columns {
		if !first {
			sb.WriteString(",")
		}
		first = false

		colDef := fmt.Sprintf("\n%s %s", col.Name, col.Type)
		if col.Size > 0 && !noSize[col.Type] {
			colDef = fmt.Sprintf("\n%s %s(%d)", col.Name, col.Type, col.Size)
		}
		if col.NotNull {
			colDef += " NOT NULL"
		}
		if col.Unique {
			colDef += " UNIQUE"
		}
		// AUTO_INCREMENT only on a single integer primary key. In particular it
		// must not be applied to composite keys (N:N association tables), where
		// the first column is a foreign key.
		if col.PrimaryKey && len(tbl.PrimaryKeys) == 1 && isIntegerType(col.Type) {
			colDef += " AUTO_INCREMENT"
		}
		sb.WriteString(colDef)
	}

	if len(tbl.PrimaryKeys) > 0 {
		sb.WriteString(fmt.Sprintf(",\nPRIMARY KEY (%s)", strings.Join(tbl.PrimaryKeys, ", ")))
	}
	sb.WriteString(" ) ENGINE=InnoDB;\n")
	return sb.String()
}

func (MySQLGen) ForeignKeys(tbl *model.Table, mpd *model.MPDModel) string {
	return alterForeignKeys(tbl, mpd)
}
