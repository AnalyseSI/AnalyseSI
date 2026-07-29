package sqlitedb

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// createTestDB creates a temporary SQLite database with two related tables
// (CLIENT and COMMANDE) and returns its path.
func createTestDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test_reverse.db")

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	defer db.Close()

	_, err = db.Exec(`
CREATE TABLE CLIENT (
  id_client INTEGER PRIMARY KEY,
  nom_client TEXT
);
CREATE TABLE COMMANDE (
  id_commande INTEGER PRIMARY KEY,
  date_commande TEXT,
  id_client INTEGER,
  FOREIGN KEY (id_client) REFERENCES CLIENT (id_client)
);
`)
	if err != nil {
		t.Fatalf("creating test tables: %v", err)
	}
	return dbPath
}

func TestImportSQLiteDB(t *testing.T) {
	dbPath := createTestDB(t)

	mcd, err := ImportDB(dbPath)
	if err != nil {
		t.Fatalf("ImportDB failed: %v", err)
	}
	if mcd == nil {
		t.Fatal("expected non-nil MCDModel")
	}
	if len(mcd.Entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(mcd.Entities))
	}
	client := mcd.GetEntity("CLIENT")
	if client == nil {
		t.Fatal("expected entity CLIENT")
	}
	if len(client.Attributes) == 0 {
		t.Error("expected attributes on CLIENT")
	}
}

func TestImportSQLiteDBInvalidPath(t *testing.T) {
	_, err := ImportDB("/nonexistent.db")
	if err == nil {
		t.Error("expected error for invalid path")
	}
}
