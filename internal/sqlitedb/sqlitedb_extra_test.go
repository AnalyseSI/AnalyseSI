package sqlitedb

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestImportSQLiteDBEmptyDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "empty.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("opening empty test database: %v", err)
	}
	db.Close()

	_, err = ImportDB(dbPath)
	if err == nil {
		t.Error("expected error for database without tables")
	}
}

func TestImportSQLiteDBAutoIncrement(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "autoinc.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	_, err = db.Exec(`CREATE TABLE PRODUIT (id_produit INTEGER PRIMARY KEY AUTOINCREMENT, libelle TEXT);`)
	if err != nil {
		db.Close()
		t.Fatalf("creating test table: %v", err)
	}
	db.Close()

	mcd, err := ImportDB(dbPath)
	if err != nil {
		t.Fatalf("ImportDB failed: %v", err)
	}
	// The internal sqlite_sequence table (created by AUTOINCREMENT) must be skipped
	if len(mcd.Entities) != 1 {
		t.Fatalf("expected 1 entity (sqlite_sequence skipped), got %d", len(mcd.Entities))
	}
	if mcd.GetEntity("PRODUIT") == nil {
		t.Fatal("expected entity PRODUIT")
	}
}

func TestImportSQLiteDBImplicitFK(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "implicit.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	// No REFERENCES clause: the {table}_id naming convention must be detected
	_, err = db.Exec(`
CREATE TABLE CLIENT (id INTEGER PRIMARY KEY, nom TEXT);
CREATE TABLE COMMANDE (id_commande INTEGER PRIMARY KEY, client_id INTEGER);
`)
	if err != nil {
		db.Close()
		t.Fatalf("creating test tables: %v", err)
	}
	db.Close()

	mcd, err := ImportDB(dbPath)
	if err != nil {
		t.Fatalf("ImportDB failed: %v", err)
	}
	if len(mcd.Entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(mcd.Entities))
	}
	// The implicit foreign key should produce an association
	if len(mcd.Associations) == 0 {
		t.Error("expected an association from implicit foreign key detection")
	}
}

func TestImportSQLiteDBIdTableConvention(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "idtable.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	// Convention id_{table}: COMMANDE.id_client references CLIENT(id_client)
	_, err = db.Exec(`
CREATE TABLE CLIENT (id_client INTEGER PRIMARY KEY, nom TEXT);
CREATE TABLE COMMANDE (id_commande INTEGER PRIMARY KEY, id_client INTEGER);
`)
	if err != nil {
		db.Close()
		t.Fatalf("creating test tables: %v", err)
	}
	db.Close()

	mcd, err := ImportDB(dbPath)
	if err != nil {
		t.Fatalf("ImportDB failed: %v", err)
	}
	if len(mcd.Entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(mcd.Entities))
	}
	if len(mcd.Associations) == 0 {
		t.Error("expected an association from id_{table} convention detection")
	}
}
