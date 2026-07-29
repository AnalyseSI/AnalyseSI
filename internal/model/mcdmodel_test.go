package model_test

import (
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
)

func TestNewMCDModel(t *testing.T) {
	mcd := model.NewMCDModel()
	if mcd == nil {
		t.Fatal("expected non-nil MCDModel")
	}
	if len(mcd.Entities) != 0 {
		t.Errorf("expected 0 entities, got %d", len(mcd.Entities))
	}
	if len(mcd.Associations) != 0 {
		t.Errorf("expected 0 associations, got %d", len(mcd.Associations))
	}
	if len(mcd.Links) != 0 {
		t.Errorf("expected 0 links, got %d", len(mcd.Links))
	}
	if len(mcd.Dictionary) != 0 {
		t.Errorf("expected 0 dictionary entries, got %d", len(mcd.Dictionary))
	}
}

func TestMCDModelAddEntity(t *testing.T) {
	mcd := model.NewMCDModel()
	e := model.NewEntity("Client", 100, 200)
	err := mcd.AddEntity(e)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mcd.Entities) != 1 {
		t.Errorf("expected 1 entity, got %d", len(mcd.Entities))
	}
	// Adding duplicate should fail
	err = mcd.AddEntity(model.NewEntity("Client", 0, 0))
	if err == nil {
		t.Error("expected error when adding duplicate entity")
	}
}

func TestMCDModelAddAssociation(t *testing.T) {
	mcd := model.NewMCDModel()
	a := model.NewAssociation("Commander", 150, 250)
	err := mcd.AddAssociation(a)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Adding duplicate should fail
	err = mcd.AddAssociation(model.NewAssociation("Commander", 0, 0))
	if err == nil {
		t.Error("expected error when adding duplicate association")
	}
}

func TestMCDModelAddLink(t *testing.T) {
	mcd := model.NewMCDModel()
	_ = mcd.AddEntity(model.NewEntity("Client", 0, 0))
	_ = mcd.AddAssociation(model.NewAssociation("Commander", 0, 0))

	l := model.NewLink("Client", "Commander", "0", "N")
	err := mcd.AddLink(l)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mcd.Links) != 1 {
		t.Errorf("expected 1 link, got %d", len(mcd.Links))
	}

	// Link to non-existent entity should fail
	err = mcd.AddLink(model.NewLink("Ghost", "Commander", "0", "N"))
	if err == nil {
		t.Error("expected error for non-existent entity")
	}

	// Link to non-existent association should fail
	err = mcd.AddLink(model.NewLink("Client", "Ghost", "0", "N"))
	if err == nil {
		t.Error("expected error for non-existent association")
	}
}

func TestMCDModelGetEntity(t *testing.T) {
	mcd := model.NewMCDModel()
	e := model.NewEntity("Client", 0, 0)
	_ = mcd.AddEntity(e)

	got := mcd.GetEntity("Client")
	if got == nil {
		t.Fatal("expected to find entity 'Client'")
	}
	if got.Name != "Client" {
		t.Errorf("expected name 'Client', got '%s'", got.Name)
	}

	got = mcd.GetEntity("Ghost")
	if got != nil {
		t.Errorf("expected nil for non-existent entity")
	}
}

func TestMCDModelAddToDictionary(t *testing.T) {
	mcd := model.NewMCDModel()
	attr := model.Attribute{
		Code: "id_client",
		Name: "id_client",
		Type: "INT",
		Size: 0,
	}
	err := mcd.AddToDictionary(attr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mcd.Dictionary) != 1 {
		t.Errorf("expected 1 dictionary entry, got %d", len(mcd.Dictionary))
	}
	// Duplicate code should fail
	err = mcd.AddToDictionary(model.Attribute{Code: "id_client"})
	if err == nil {
		t.Error("expected error for duplicate dictionary entry")
	}
}

func TestMCDModelRemoveFromDictionaryIfUnused(t *testing.T) {
	mcd := model.NewMCDModel()

	// Attribute used by an entity must stay in the dictionary
	e := model.NewEntity("CLIENT", 0, 0)
	e.AddAttribute(model.Attribute{Code: "id_client", Type: "INT", IsIdentifier: true})
	_ = mcd.AddEntity(e)
	_ = mcd.AddToDictionary(model.Attribute{Code: "id_client", Type: "INT"})

	mcd.RemoveFromDictionaryIfUnused("id_client")
	if len(mcd.Dictionary) != 1 {
		t.Errorf("expected dictionary entry to be kept while attribute is used, got %d entries", len(mcd.Dictionary))
	}

	// Attribute used by an association must stay in the dictionary
	_ = mcd.AddToDictionary(model.Attribute{Code: "date_commande", Type: "DATE"})
	a := model.NewAssociation("PASSER", 0, 0)
	a.AddAttribute(model.Attribute{Code: "date_commande", Type: "DATE"})
	_ = mcd.AddAssociation(a)

	mcd.RemoveFromDictionaryIfUnused("date_commande")
	if len(mcd.Dictionary) != 2 {
		t.Errorf("expected dictionary entry to be kept while attribute is used by association, got %d entries", len(mcd.Dictionary))
	}

	// An unused attribute is removed from the dictionary
	_ = mcd.AddToDictionary(model.Attribute{Code: "orphelin", Type: "INT"})
	mcd.RemoveFromDictionaryIfUnused("orphelin")
	if len(mcd.Dictionary) != 2 {
		t.Errorf("expected unused attribute to be removed, got %d entries", len(mcd.Dictionary))
	}

	// Removing an entity attribute that becomes unused cleans the dictionary
	e.Attributes = nil
	mcd.RemoveFromDictionaryIfUnused("id_client")
	if len(mcd.Dictionary) != 1 {
		t.Errorf("expected attribute to be removed after entity stopped using it, got %d entries", len(mcd.Dictionary))
	}
}

func TestMCDModelRemoveDictionaryEntry(t *testing.T) {
	mcd := model.NewMCDModel()

	// Entity using id_client (identifier) and nom
	e := model.NewEntity("CLIENT", 0, 0)
	e.AddAttribute(model.Attribute{Code: "id_client", Type: "INT", IsIdentifier: true})
	e.AddAttribute(model.Attribute{Code: "nom", Type: "VARCHAR", Size: 50})
	e.Identifiers = []string{"id_client"}
	_ = mcd.AddEntity(e)

	// Association using date
	a := model.NewAssociation("PASSER", 0, 0)
	a.AddAttribute(model.Attribute{Code: "date", Type: "DATE"})
	_ = mcd.AddAssociation(a)

	// Dictionary entries
	_ = mcd.AddToDictionary(model.Attribute{Code: "id_client", Type: "INT"})
	_ = mcd.AddToDictionary(model.Attribute{Code: "nom", Type: "VARCHAR", Size: 50})
	_ = mcd.AddToDictionary(model.Attribute{Code: "date", Type: "DATE"})

	// Remove id_client: gone from entity, identifiers, and dictionary
	mcd.RemoveDictionaryEntry("id_client")
	if len(mcd.Dictionary) != 2 {
		t.Fatalf("expected 2 dictionary entries after removal, got %d", len(mcd.Dictionary))
	}
	if len(e.Attributes) != 1 || e.Attributes[0].Code != "nom" {
		t.Errorf("expected only 'nom' left on entity, got %+v", e.Attributes)
	}
	if len(e.Identifiers) != 0 {
		t.Errorf("expected empty identifiers after removing the PK, got %+v", e.Identifiers)
	}

	// Remove date: gone from association and dictionary
	mcd.RemoveDictionaryEntry("date")
	if len(mcd.Dictionary) != 1 {
		t.Errorf("expected 1 dictionary entry after removal, got %d", len(mcd.Dictionary))
	}
	if len(a.Attributes) != 0 {
		t.Errorf("expected no attributes left on association, got %+v", a.Attributes)
	}

	// Removing a non-existent code is a no-op
	mcd.RemoveDictionaryEntry("inconnu")
	if len(mcd.Dictionary) != 1 {
		t.Errorf("expected dictionary unchanged, got %d entries", len(mcd.Dictionary))
	}
}

func TestMCDModelGetAssociation(t *testing.T) {
	mcd := model.NewMCDModel()
	_ = mcd.AddAssociation(model.NewAssociation("Test", 0, 0))

	a := mcd.GetAssociation("Test")
	if a == nil {
		t.Fatal("expected to find association 'Test'")
	}
	if a.Name != "Test" {
		t.Errorf("expected name 'Test', got '%s'", a.Name)
	}

	a = mcd.GetAssociation("Ghost")
	if a != nil {
		t.Errorf("expected nil for non-existent association")
	}
}

func TestMCDModelGetLinksForEntity(t *testing.T) {
	mcd := model.NewMCDModel()
	_ = mcd.AddEntity(model.NewEntity("A", 0, 0))
	_ = mcd.AddEntity(model.NewEntity("B", 0, 0))
	_ = mcd.AddAssociation(model.NewAssociation("R", 0, 0))
	_ = mcd.AddLink(model.NewLink("A", "R", "0", "N"))
	_ = mcd.AddLink(model.NewLink("B", "R", "1", "1"))

	links := mcd.GetLinksForEntity("A")
	if len(links) != 1 {
		t.Fatalf("expected 1 link for A, got %d", len(links))
	}
	if links[0].AssociationName != "R" {
		t.Errorf("expected association 'R', got '%s'", links[0].AssociationName)
	}

	links = mcd.GetLinksForEntity("Ghost")
	if len(links) != 0 {
		t.Errorf("expected 0 links for Ghost, got %d", len(links))
	}
}

func TestMCDModelGetLinksForAssociation(t *testing.T) {
	mcd := model.NewMCDModel()
	_ = mcd.AddEntity(model.NewEntity("A", 0, 0))
	_ = mcd.AddEntity(model.NewEntity("B", 0, 0))
	_ = mcd.AddAssociation(model.NewAssociation("R", 0, 0))
	_ = mcd.AddLink(model.NewLink("A", "R", "0", "N"))
	_ = mcd.AddLink(model.NewLink("B", "R", "1", "1"))

	links := mcd.GetLinksForAssociation("R")
	if len(links) != 2 {
		t.Fatalf("expected 2 links for R, got %d", len(links))
	}
}

func TestMPDModelAddTableDuplicate(t *testing.T) {
	mpd := model.NewMPDModel()
	_ = mpd.AddTable(model.NewTable("a"))
	err := mpd.AddTable(model.NewTable("a"))
	if err == nil {
		t.Error("expected error for duplicate table")
	}
}

func TestMPDModelGetTableMissing(t *testing.T) {
	mpd := model.NewMPDModel()
	_ = mpd.AddTable(model.NewTable("a"))
	if mpd.GetTable("b") != nil {
		t.Error("expected nil for non-existent table")
	}
}

func TestColumnSQLTypeZeroSize(t *testing.T) {
	c := model.Column{Name: "x", Type: "INT", Size: 0}
	if c.SQLType() != "INT" {
		t.Errorf("expected 'INT', got '%s'", c.SQLType())
	}
}

func TestTablePrimaryKeyColumn(t *testing.T) {
	tbl := model.NewTable("t")
	tbl.AddColumn(model.Column{Name: "a", Type: "INT", PrimaryKey: true})
	tbl.AddColumn(model.Column{Name: "b", Type: "VARCHAR", Size: 50})
	if len(tbl.PrimaryKeys) != 1 || tbl.PrimaryKeys[0] != "a" {
		t.Errorf("expected PK 'a', got %v", tbl.PrimaryKeys)
	}
}

func TestEntityAttributeAccess(t *testing.T) {
	e := model.NewEntity("E", 0, 0)
	e.AddAttribute(model.Attribute{Code: "id", IsIdentifier: true})
	e.AddAttribute(model.Attribute{Code: "name"})
	if len(e.Attributes) != 2 {
		t.Fatalf("expected 2 attributes, got %d", len(e.Attributes))
	}
	if e.Attributes[0].Code != "id" {
		t.Errorf("expected 'id', got '%s'", e.Attributes[0].Code)
	}
	if e.Attributes[1].Code != "name" {
		t.Errorf("expected 'name', got '%s'", e.Attributes[1].Code)
	}
	if len(e.Identifiers) != 1 || e.Identifiers[0] != "id" {
		t.Errorf("expected PK 'id', got %v", e.Identifiers)
	}
}
