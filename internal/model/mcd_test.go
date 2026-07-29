package model_test

import (
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
)

func TestNewEntity(t *testing.T) {
	e := model.NewEntity("Client", 100, 200)
	if e.Name != "Client" {
		t.Errorf("expected name 'Client', got '%s'", e.Name)
	}
	if e.X != 100 || e.Y != 200 {
		t.Errorf("expected position (100,200), got (%d,%d)", e.X, e.Y)
	}
	if len(e.Attributes) != 0 {
		t.Errorf("expected 0 attributes, got %d", len(e.Attributes))
	}
}

func TestNewAssociation(t *testing.T) {
	a := model.NewAssociation("Commander", 150, 250)
	if a.Name != "Commander" {
		t.Errorf("expected name 'Commander', got '%s'", a.Name)
	}
	if a.X != 150 || a.Y != 250 {
		t.Errorf("expected position (150,250), got (%d,%d)", a.X, a.Y)
	}
}

func TestEntityAddAttribute(t *testing.T) {
	e := model.NewEntity("Client", 0, 0)
	attr := model.Attribute{Code: "id_client", Name: "id_client", Type: "INT", Size: 0}
	e.AddAttribute(attr)
	if len(e.Attributes) != 1 {
		t.Fatalf("expected 1 attribute, got %d", len(e.Attributes))
	}
	if e.Attributes[0].Code != "id_client" {
		t.Errorf("expected code 'id_client', got '%s'", e.Attributes[0].Code)
	}
}

func TestEntityAddAttributeWithIdentifier(t *testing.T) {
	e := model.NewEntity("Client", 0, 0)
	attr := model.Attribute{Code: "id_client", Name: "id_client", Type: "INT", Size: 0, IsIdentifier: true}
	e.AddAttribute(attr)
	if len(e.Identifiers) != 1 {
		t.Fatalf("expected 1 identifier, got %d", len(e.Identifiers))
	}
	if e.Identifiers[0] != "id_client" {
		t.Errorf("expected identifier 'id_client', got '%s'", e.Identifiers[0])
	}
}

func TestAssociationAddAttribute(t *testing.T) {
	a := model.NewAssociation("Commander", 0, 0)
	attr := model.Attribute{Code: "date_commande", Name: "date_commande", Type: "DATE", Size: 0}
	a.AddAttribute(attr)
	if len(a.Attributes) != 1 {
		t.Fatalf("expected 1 attribute, got %d", len(a.Attributes))
	}
}

func TestLinkCardinality(t *testing.T) {
	l := model.NewLink("Client", "Commander", "0", "N")
	if l.EntityName != "Client" {
		t.Errorf("expected entity 'Client', got '%s'", l.EntityName)
	}
	if l.AssociationName != "Commander" {
		t.Errorf("expected association 'Commander', got '%s'", l.AssociationName)
	}
	if l.CardMin != "0" {
		t.Errorf("expected cardMin '0', got '%s'", l.CardMin)
	}
	if l.CardMax != "N" {
		t.Errorf("expected cardMax 'N', got '%s'", l.CardMax)
	}
}
