package sqlparser

import (
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/transformer"
)

const testSQL = `
-- MySQL dump
DROP TABLE IF EXISTS client;
CREATE TABLE client (
  id_client INT NOT NULL AUTO_INCREMENT,
  nom VARCHAR(50),
  email VARCHAR(100),
  PRIMARY KEY (id_client)
);

CREATE TABLE commande (
  id_commande INT NOT NULL AUTO_INCREMENT,
  date_commande DATETIME,
  id_client INT NOT NULL,
  PRIMARY KEY (id_commande),
  FOREIGN KEY (id_client) REFERENCES client(id_client)
);

CREATE TABLE produit (
  id_produit INT NOT NULL AUTO_INCREMENT,
  libelle VARCHAR(100),
  prix DECIMAL(10,2),
  PRIMARY KEY (id_produit)
) ENGINE=InnoDB;

CREATE TABLE compose (
  id_commande INT NOT NULL,
  id_produit INT NOT NULL,
  quantite INT,
  PRIMARY KEY (id_commande, id_produit),
  FOREIGN KEY (id_commande) REFERENCES commande(id_commande),
  FOREIGN KEY (id_produit) REFERENCES produit(id_produit)
);
`

func TestParseSQL(t *testing.T) {
	tables, err := ParseSQL(testSQL)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}

	if len(tables) != 4 {
		t.Fatalf("expected 4 tables, got %d", len(tables))
	}

	// Check client table
	client := tables[0]
	if client.Name != "client" {
		t.Errorf("expected 'client', got '%s'", client.Name)
	}
	if len(client.Columns) != 3 {
		t.Fatalf("expected 3 columns in client, got %d", len(client.Columns))
	}
	if client.Columns[0].Name != "id_client" {
		t.Errorf("expected 'id_client', got '%s'", client.Columns[0].Name)
	}
	if !client.Columns[0].PrimaryKey {
		t.Error("expected id_client to be primary key")
	}
	if !client.Columns[0].AutoInc {
		t.Error("expected id_client to be auto-increment")
	}

	// Check commande table has FK
	commande := tables[1]
	if len(commande.FKs) != 1 {
		t.Fatalf("expected 1 FK in commande, got %d", len(commande.FKs))
	}
	if commande.FKs[0].Column != "id_client" {
		t.Errorf("expected FK column 'id_client', got '%s'", commande.FKs[0].Column)
	}
	if commande.FKs[0].RefTable != "client" {
		t.Errorf("expected FK ref 'client', got '%s'", commande.FKs[0].RefTable)
	}

	// Check compose table (composite PK)
	compose := tables[3]
	if !compose.Columns[0].PrimaryKey {
		t.Error("expected id_commande to be PK in compose")
	}
	if len(compose.FKs) != 2 {
		t.Fatalf("expected 2 FKs in compose, got %d", len(compose.FKs))
	}

	// Test TablesToMCD
	mcd := TablesToMCD(tables)
	if len(mcd.Entities) != 4 {
		t.Fatalf("expected 4 entities, got %d", len(mcd.Entities))
	}
	clientEntity := mcd.GetEntity("CLIENT")
	if clientEntity == nil {
		t.Fatal("expected entity 'CLIENT'")
	}
	if len(clientEntity.Attributes) != 3 {
		t.Fatalf("expected 3 attributes on CLIENT, got %d", len(clientEntity.Attributes))
	}
}

func TestParseSQLEmpty(t *testing.T) {
	_, err := ParseSQL("-- just a comment")
	if err == nil {
		t.Error("expected error for empty SQL")
	}
}

func TestParseSQLPostgreSQL(t *testing.T) {
	sql := `
CREATE TABLE client (
  id_client SERIAL,
  nom VARCHAR(50),
  PRIMARY KEY (id_client)
);

CREATE TABLE commande (
  id_commande SERIAL,
  date_commande TIMESTAMP,
  id_client INT NOT NULL,
  PRIMARY KEY (id_commande),
  FOREIGN KEY (id_client) REFERENCES client(id_client)
);
`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(tables))
	}
	if !tables[0].Columns[0].AutoInc {
		t.Error("expected SERIAL to be auto-increment")
	}
}

func TestParseSQLWithBacktickQuotes(t *testing.T) {
	sql := "CREATE TABLE `client` (\n  `id` INT NOT NULL AUTO_INCREMENT,\n  `nom` VARCHAR(50),\n  PRIMARY KEY (`id`)\n);"
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Name != "client" {
		t.Errorf("expected 'client', got '%s'", tables[0].Name)
	}
	if len(tables[0].Columns) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(tables[0].Columns))
	}
}

func TestParseSQLWithoutPK(t *testing.T) {
	sql := `CREATE TABLE log (
  message TEXT,
  date TIMESTAMP
);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if len(tables[0].PKs) != 0 {
		t.Errorf("expected no PKs, got %v", tables[0].PKs)
	}
}

func TestParseSQLite(t *testing.T) {
	sql := `CREATE TABLE client (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  nom TEXT NOT NULL
);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if len(tables[0].Columns) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(tables[0].Columns))
	}
}

func TestParseSQLMultipleFK(t *testing.T) {
	sql := `CREATE TABLE facture (
  id INT NOT NULL AUTO_INCREMENT,
  client_id INT NOT NULL,
  employe_id INT NOT NULL,
  PRIMARY KEY (id),
  FOREIGN KEY (client_id) REFERENCES client(id),
  FOREIGN KEY (employe_id) REFERENCES employe(id)
);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	if len(tables[0].FKs) != 2 {
		t.Fatalf("expected 2 FKs, got %d", len(tables[0].FKs))
	}
}

func TestTablesToMCD(t *testing.T) {
	tables, _ := ParseSQL(testSQL)
	mcd := TablesToMCD(tables)
	if mcd == nil {
		t.Fatal("TablesToMCD returned nil")
	}
	if len(mcd.Entities) != 4 {
		t.Fatalf("expected 4 entities, got %d", len(mcd.Entities))
	}
	// Should have associations for FKs
	if len(mcd.Associations) == 0 {
		t.Error("expected at least 1 association from FK")
	}
	// Should have links for each FK
	if len(mcd.Links) == 0 {
		t.Error("expected at least 1 link from FK")
	}
	// Verify entity attributes are set
	client := mcd.GetEntity("CLIENT")
	if client == nil {
		t.Fatal("expected CLIENT")
	}
	if len(client.Attributes) != 3 {
		t.Fatalf("expected 3 attributes, got %d", len(client.Attributes))
	}
}

func TestTablesToMCDImplicitFKTableIDConvention(t *testing.T) {
	// Convention {table}_id: commande.client_id references CLIENT(id)
	sql := `
CREATE TABLE CLIENT (id INTEGER PRIMARY KEY, nom TEXT);
CREATE TABLE COMMANDE (id_commande INTEGER PRIMARY KEY, client_id INTEGER);
`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	mcd := TablesToMCDWithHeuristics(tables)
	if len(mcd.Associations) == 0 {
		t.Error("expected an association for {table}_id convention")
	}
}

func TestTablesToMCDImplicitFKIdTableConvention(t *testing.T) {
	// Convention id_{table}: commande.id_client references CLIENT(id_client)
	sql := `
CREATE TABLE CLIENT (id_client INTEGER PRIMARY KEY, nom TEXT);
CREATE TABLE COMMANDE (id_commande INTEGER PRIMARY KEY, id_client INTEGER);
`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	mcd := TablesToMCDWithHeuristics(tables)
	if len(mcd.Associations) == 0 {
		t.Error("expected an association for id_{table} convention")
	}
}

func TestTablesToMCDImplicitFKNoSelfReference(t *testing.T) {
	// A primary-key-like id_{table} column in its own table must not create a self-FK
	sql := `
CREATE TABLE CLIENT (id_client INTEGER PRIMARY KEY, nom TEXT);
CREATE TABLE COMMANDE (id_commande INTEGER PRIMARY KEY, id_client INTEGER, id_commande_bis INTEGER);
`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	mcd := TablesToMCDWithHeuristics(tables)
	// id_commande_bis is a non-PK column of COMMANDE that starts with id_commande
	// (its own table) → must not be treated as a FK to COMMANDE itself
	for _, as := range mcd.Associations {
		if as.Name == "fk_commande_commande" {
			t.Error("unexpected self-referencing association")
		}
	}
}

// A declared FK must produce Merise cardinalities on the right sides:
// the referencing table (which holds the FK) is the "1" side, the referenced
// table is the "N" side.
func TestTablesToMCDForeignKeyCardinalities(t *testing.T) {
	sql := `CREATE TABLE CLIENT (
  id_client INT NOT NULL PRIMARY KEY,
  nom VARCHAR(30)
);
CREATE TABLE COMMANDE (
  id_commande INT NOT NULL PRIMARY KEY,
  date DATE,
  id_client INT NOT NULL,
  FOREIGN KEY (id_client) REFERENCES CLIENT (id_client)
);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	mcd := TablesToMCD(tables)

	linkByEntity := map[string]*model.Link{}
	for _, l := range mcd.Links {
		linkByEntity[l.EntityName] = l
	}
	commande := linkByEntity["COMMANDE"]
	client := linkByEntity["CLIENT"]
	if commande == nil || client == nil {
		t.Fatalf("expected links for COMMANDE and CLIENT, got %v", linkByEntity)
	}
	if commande.CardMin != "1" || commande.CardMax != "1" {
		t.Errorf("COMMANDE (FK holder) must be (1,1), got (%s,%s)", commande.CardMin, commande.CardMax)
	}
	if client.CardMin != "0" || client.CardMax != "N" {
		t.Errorf("CLIENT (referenced) must be (0,N), got (%s,%s)", client.CardMin, client.CardMax)
	}

	// The round trip must place the FK back in COMMANDE. On import the
	// duplicate column code is renamed (id_client → id_client_commande) and the
	// FK constraint must stay on that existing column.
	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD failed: %v", err)
	}
	commandeTbl := mpd.GetTable("commande")
	if commandeTbl == nil {
		t.Fatal("expected table commande")
	}
	ref, ok := commandeTbl.ForeignKeys["id_client_commande"]
	if !ok {
		t.Fatalf("expected FK id_client_commande in commande, got %v", commandeTbl.ForeignKeys)
	}
	if ref != "client" {
		t.Errorf("expected FK to client, got %s", ref)
	}
}

// A column code reused by another table must be renamed with the table name
// suffix, and the FK association must follow the renamed column.
func TestTablesToMCDRenamesDuplicateAttributeCodes(t *testing.T) {
	sql := `CREATE TABLE client (
  id_client INT NOT NULL PRIMARY KEY,
  nom VARCHAR(30)
);
CREATE TABLE commande (
  id_commande INT NOT NULL PRIMARY KEY,
  id_client INT NOT NULL,
  nom VARCHAR(30),
  FOREIGN KEY (id_client) REFERENCES client (id_client)
);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	mcd := TablesToMCD(tables)

	client := mcd.GetEntity("CLIENT")
	if client == nil || len(client.Attributes) != 2 {
		t.Fatalf("unexpected CLIENT: %+v", client)
	}
	if client.Attributes[0].Code != "id_client" || client.Attributes[1].Code != "nom" {
		t.Errorf("first table should keep codes, got %+v", client.Attributes)
	}

	commande := mcd.GetEntity("COMMANDE")
	if commande == nil || len(commande.Attributes) != 3 {
		t.Fatalf("unexpected COMMANDE: %+v", commande)
	}
	want := map[string]bool{"id_commande": false, "id_client_commande": false, "nom_commande": false}
	for _, attr := range commande.Attributes {
		want[attr.Code] = true
		if attr.Code == "id_client_commande" && !attr.IsForeignKey {
			t.Error("renamed FK column should be flagged as foreign key")
		}
	}
	for code, found := range want {
		if !found {
			t.Errorf("expected renamed attribute %q on COMMANDE, got %+v", code, commande.Attributes)
		}
	}

	if mcd.GetAssociation("fk_commande_client") == nil {
		t.Error("expected association fk_commande_client")
	}
	if !mcd.HasDictionaryEntry("id_client_commande") {
		t.Error("expected dictionary entry for renamed attribute")
	}
}

// Reverse engineering a table with several foreign keys to the same table must
// reuse the imported FK columns (including deduplicated ones) instead of
// creating duplicate columns and foreign keys.
func TestReverseEngineeringReusesMultipleFKColumns(t *testing.T) {
	sql := `CREATE TABLE e1 (
  id_e1 BIGINT NOT NULL AUTO_INCREMENT,
  PRIMARY KEY (id_e1)
);
CREATE TABLE e2 (
  id_e2 BIGINT NOT NULL AUTO_INCREMENT,
  zxc INT,
  montant FLOAT,
  city INT,
  id_e1 BIGINT NOT NULL,
  id_e1_a2 BIGINT NOT NULL,
  id_e1_a3 BIGINT NOT NULL,
  PRIMARY KEY (id_e2)
);
ALTER TABLE e2 ADD CONSTRAINT FK_e2_id_e1 FOREIGN KEY (id_e1) REFERENCES e1 (id_e1);
ALTER TABLE e2 ADD CONSTRAINT FK_e2_id_e1_a2 FOREIGN KEY (id_e1_a2) REFERENCES e1 (id_e1);
ALTER TABLE e2 ADD CONSTRAINT FK_e2_id_e1_a3 FOREIGN KEY (id_e1_a3) REFERENCES e1 (id_e1);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	mcd := TablesToMCD(tables)
	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	e2 := mpd.GetTable("e2")
	if e2 == nil {
		t.Fatal("expected table e2")
	}
	if len(e2.Columns) != 7 {
		t.Errorf("expected 7 columns in e2 (no duplicate FK columns), got %d: %+v", len(e2.Columns), e2.Columns)
	}
	// BIGINT AUTO_INCREMENT must be preserved through reverse engineering.
	if e1 := mpd.GetTable("e1"); e1 == nil || len(e1.Columns) == 0 || e1.Columns[0].Type != "BIGINT" {
		t.Errorf("expected e1.id_e1 to keep BIGINT type, got %+v", e1)
	}
	if e2.Columns[0].Type != "BIGINT" {
		t.Errorf("expected e2.id_e2 to keep BIGINT type, got %q", e2.Columns[0].Type)
	}
	wantFK := map[string]string{
		"id_e1_e2": "e1",
		"id_e1_a2": "e1",
		"id_e1_a3": "e1",
	}
	if len(e2.ForeignKeys) != len(wantFK) {
		t.Fatalf("expected %d FKs in e2, got %v", len(wantFK), e2.ForeignKeys)
	}
	for col, ref := range wantFK {
		if got := e2.ForeignKeys[col]; got != ref {
			t.Errorf("expected FK %q -> %q, got %v", col, ref, e2.ForeignKeys)
		}
	}
}

// A nullable FK column must yield a (0,1) cardinality on the referencing side.
func TestTablesToMCDForeignKeyNullable(t *testing.T) {
	sql := `CREATE TABLE CLIENT (
  id_client INT NOT NULL PRIMARY KEY
);
CREATE TABLE COMMANDE (
  id_commande INT NOT NULL PRIMARY KEY,
  id_client INT,
  FOREIGN KEY (id_client) REFERENCES CLIENT (id_client)
);`
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	mcd := TablesToMCD(tables)
	for _, l := range mcd.Links {
		if l.EntityName == "COMMANDE" {
			if l.CardMin != "0" || l.CardMax != "1" {
				t.Errorf("nullable FK side must be (0,1), got (%s,%s)", l.CardMin, l.CardMax)
			}
			return
		}
	}
	t.Fatal("expected a link for COMMANDE")
}
