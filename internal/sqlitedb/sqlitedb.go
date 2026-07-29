package sqlitedb

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/sqlparser"
	_ "modernc.org/sqlite"
)

// ImportDB connects to a SQLite database file and returns an MCD model
// built from its schema (tables, columns, primary keys, foreign keys).
func ImportDB(dbPath string) (*model.MCDModel, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening sqlite database: %w", err)
	}
	defer db.Close()

	// Enable foreign key detection
	db.Exec("PRAGMA foreign_keys = ON;")

	rows, err := db.Query("SELECT name, sql FROM sqlite_master WHERE type = 'table' AND sql IS NOT NULL ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("querying sqlite_master: %w", err)
	}
	defer rows.Close()

	var stmts []string
	for rows.Next() {
		var name, sqlDef string
		if err := rows.Scan(&name, &sqlDef); err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}
		if strings.HasPrefix(name, "sqlite_") {
			continue
		}
		stmts = append(stmts, sqlDef)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows: %w", err)
	}

	if len(stmts) == 0 {
		return nil, fmt.Errorf("no tables found in database")
	}

	fullSQL := strings.Join(stmts, ";\n") + ";"
	tables, err := sqlparser.ParseSQL(fullSQL)
	if err != nil {
		return nil, fmt.Errorf("parsing SQL: %w", err)
	}

	return sqlparser.TablesToMCDWithHeuristics(tables), nil
}
