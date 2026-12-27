package sqlitedb

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestImportDBUnparsableSchema covers the ParseSQL error path: a table defined
// with a quoted name cannot be parsed by the project's SQL parser.
func TestImportDBUnparsableSchema(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "quoted.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE "x" ("a" INTEGER)`); err != nil {
		db.Close()
		t.Fatalf("create table: %v", err)
	}
	db.Close()

	if _, err := ImportDB(dbPath); err == nil {
		t.Fatal("expected error for unparsable schema")
	}
}
