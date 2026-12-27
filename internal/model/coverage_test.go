package model_test

import (
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
)

func TestVersionLabel(t *testing.T) {
	if model.ProjectCode != "Liliane" {
		t.Errorf("ProjectCode = %q, want Liliane", model.ProjectCode)
	}
	want := model.Version + " (" + model.ProjectCode + ")"
	if got := model.VersionLabel(); got != want {
		t.Errorf("VersionLabel = %q, want %q", got, want)
	}
}

func TestAttributeInUseAndDictionaryEntry(t *testing.T) {
	mcd := model.NewMCDModel()
	e := model.NewEntity("CLIENT", 0, 0)
	e.AddAttribute(model.Attribute{Code: "id_client", Type: "INT", IsIdentifier: true})
	_ = mcd.AddEntity(e)
	a := model.NewAssociation("livrer", 0, 0)
	a.AddAttribute(model.Attribute{Code: "date_livraison", Type: "DATE"})
	_ = mcd.AddAssociation(a)
	_ = mcd.AddToDictionary(model.Attribute{Code: "id_client", Type: "INT"})
	_ = mcd.AddToDictionary(model.Attribute{Code: "libre", Type: "VARCHAR"})

	if !mcd.AttributeInUse("id_client") {
		t.Error("id_client should be in use by an entity")
	}
	if !mcd.AttributeInUse("date_livraison") {
		t.Error("date_livraison should be in use by an association")
	}
	if mcd.AttributeInUse("libre") {
		t.Error("libre should not be in use")
	}
	if !mcd.HasDictionaryEntry("id_client") || !mcd.HasDictionaryEntry("libre") {
		t.Error("expected dictionary entries to exist")
	}
	if mcd.HasDictionaryEntry("inconnu") {
		t.Error("unexpected dictionary entry inconnu")
	}
}

func TestUniqueAttributeCode(t *testing.T) {
	used := map[string]bool{"nom": true}
	if got := model.UniqueAttributeCode(used, "prenom", "CLIENT"); got != "prenom" {
		t.Errorf("free code should be kept, got %q", got)
	}
	if got := model.UniqueAttributeCode(used, "NOM", "CLIENT"); got != "NOM_client" {
		t.Errorf("duplicate code should be suffixed with owner, got %q", got)
	}
	used["nom_client"] = true
	if got := model.UniqueAttributeCode(used, "nom", "client"); got != "nom_client_2" {
		t.Errorf("owner-suffixed code already taken should get numeric suffix, got %q", got)
	}
	used["nom_client_2"] = true
	if got := model.UniqueAttributeCode(used, "nom", "client"); got != "nom_client_3" {
		t.Errorf("expected nom_client_3, got %q", got)
	}
}

// TestRemoveDictionaryEntryRebuildsIdentifiers vérifie que la suppression d'une
// entrée du dictionnaire reconstruit correctement la liste des identifiants de
// l'entité (les attributs identifiants restants y figurent toujours).
func TestRemoveDictionaryEntryRebuildsIdentifiers(t *testing.T) {
	mcd := model.NewMCDModel()
	e := model.NewEntity("CLIENT", 0, 0)
	e.AddAttribute(model.Attribute{Code: "id_client", Name: "id_client", Type: "INT", IsIdentifier: true})
	e.AddAttribute(model.Attribute{Code: "nom", Name: "nom", Type: "VARCHAR", Size: 30})
	_ = mcd.AddEntity(e)
	_ = mcd.AddToDictionary(model.Attribute{Code: "id_client", Type: "INT"})
	_ = mcd.AddToDictionary(model.Attribute{Code: "nom", Type: "VARCHAR", Size: 30})

	mcd.RemoveDictionaryEntry("nom")

	if len(e.Identifiers) != 1 || e.Identifiers[0] != "id_client" {
		t.Errorf("expected identifiers rebuilt to [id_client], got %v", e.Identifiers)
	}
}
