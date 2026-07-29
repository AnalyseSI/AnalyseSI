package sqlparser

import (
	"testing"
)

func TestDetectImplicitFKs(t *testing.T) {
	sql := `CREATE TABLE type_transfert (id INTEGER PRIMARY KEY, libelle TEXT);
CREATE TABLE transfert_pos (
  id INTEGER PRIMARY KEY,
  montant INTEGER,
  transfer_id_type_transfert INTEGER
);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}

	// Check declared FKs (none in this case)
	if len(tables[1].FKs) != 0 {
		t.Log("declared FKs found (unexpected)")
	}

	// Check heuristic detection
	implicit := detectImplicitFKs(tables[1], tables)
	if len(implicit) == 0 {
		t.Fatal("expected at least 1 implicit FK for transfert_pos -> type_transfert")
	}
	found := false
	for _, fk := range implicit {
		if fk.RefTable == "type_transfert" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected implicit FK to type_transfert, got %v", implicit)
	}
}

// Les colonnes déjà déclarées FK (inline ou ALTER TABLE) ne doivent pas être
// ré-analysées par les heuristiques ; une table sans clé primaire est ignorée.
func TestDetectImplicitFKsSkipsDeclaredFKAndTableWithoutPK(t *testing.T) {
	tables := []ParsedTable{
		{Name: "client", Columns: []parsedColumn{{Name: "id_client", PrimaryKey: true}}},
		{Name: "autre", Columns: []parsedColumn{{Name: "id_autre", PrimaryKey: true}}},
		{Name: "sans_pk", Columns: []parsedColumn{{Name: "x", Type: "INT"}}},
		{Name: "commande", Columns: []parsedColumn{
			{Name: "id_commande", PrimaryKey: true},
			{Name: "client_id", Type: "INT"},
			{Name: "libelle", Type: "TEXT"},
		}, FKs: []parsedFK{{Column: "client_id", RefTable: "autre", RefColumn: "id_autre"}}},
	}
	implicit := detectImplicitFKs(tables[3], tables)
	if len(implicit) != 0 {
		t.Errorf("declared FK column client_id must not be re-detected, got %+v", implicit)
	}
}

func TestTablesToMCDWithImplicitFKs(t *testing.T) {
	sql := `CREATE TABLE client (id INTEGER PRIMARY KEY, nom TEXT);
CREATE TABLE commande (id INTEGER PRIMARY KEY, date TEXT, client_id INTEGER);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}

	mcd := TablesToMCDWithHeuristics(tables)
	if len(mcd.Associations) == 0 {
		t.Error("expected at least 1 association (implicit FK)")
	}
}
