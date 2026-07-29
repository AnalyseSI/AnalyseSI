package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func newTestApp() *App {
	a := NewApp()
	a.startup(context.Background())
	return a
}

// withDialogs remplace les dialogues de fichiers (open/save) pour la durée du test.
func withDialogs(
	t *testing.T,
	open func(context.Context, runtime.OpenDialogOptions) (string, error),
	save func(context.Context, runtime.SaveDialogOptions) (string, error),
) {
	t.Helper()
	origOpen, origSave := openFileDialog, saveFileDialog
	if open != nil {
		openFileDialog = open
	}
	if save != nil {
		saveFileDialog = save
	}
	t.Cleanup(func() {
		openFileDialog = origOpen
		saveFileDialog = origSave
	})
}

func hasDictionaryEntry(a *App, code string) bool {
	for _, d := range a.model.MCD.Dictionary {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestAppStartupDirtyVersion(t *testing.T) {
	a := NewApp()
	if a.ctx != nil {
		t.Error("new app should have no ctx")
	}
	ctx := context.Background()
	a.startup(ctx)
	if a.ctx != ctx {
		t.Error("startup did not store ctx")
	}

	if a.IsDirty() {
		t.Error("new app should not be dirty")
	}
	if got := a.SetDirty(true); got != `{"dirty":true}` {
		t.Errorf("SetDirty(true) = %s", got)
	}
	if !a.IsDirty() {
		t.Error("expected dirty after SetDirty(true)")
	}
	if got := a.MarkClean(); got != `{"dirty":false}` {
		t.Errorf("MarkClean() = %s", got)
	}
	if a.IsDirty() {
		t.Error("expected clean after MarkClean")
	}
	if got := a.GetVersion(); got != model.VersionLabel() {
		t.Errorf("GetVersion = %q, want %q", got, model.VersionLabel())
	}
	if !strings.Contains(a.GetVersion(), model.ProjectCode) {
		t.Errorf("GetVersion should include project code %q, got %q", model.ProjectCode, a.GetVersion())
	}
}

func TestAppEntitiesAndAttributes(t *testing.T) {
	a := newTestApp()

	got := a.AddEntity("CLIENT")
	var ents []EntityDTO
	if err := json.Unmarshal([]byte(got), &ents); err != nil {
		t.Fatalf("AddEntity JSON: %v", err)
	}
	if len(ents) != 1 || ents[0].Name != "CLIENT" {
		t.Fatalf("unexpected entities: %s", got)
	}
	if !a.IsDirty() {
		t.Error("AddEntity should mark dirty")
	}
	if dup := a.AddEntity("CLIENT"); !strings.Contains(dup, "error") {
		t.Errorf("duplicate entity should error, got %s", dup)
	}

	// AddAttribute: unknown entity
	if r := a.AddAttribute("NOPE", "x", "INT", "0", false); !strings.Contains(r, "error") {
		t.Errorf("unknown entity should error, got %s", r)
	}
	// AddAttribute: success (code lowercased, PK, dictionary updated)
	if r := a.AddAttribute("CLIENT", "ID_CLIENT", "INT", "0", true); strings.Contains(r, "error") {
		t.Fatalf("AddAttribute failed: %s", r)
	}
	ent := a.model.MCD.GetEntity("CLIENT")
	if len(ent.Attributes) != 1 || ent.Attributes[0].Code != "id_client" || !ent.Attributes[0].IsIdentifier {
		t.Fatalf("unexpected entity attributes: %+v", ent.Attributes)
	}
	if !hasDictionaryEntry(a, "id_client") {
		t.Error("expected dictionary entry for id_client")
	}
	// AddAttribute: invalid size falls back to 0
	_ = a.AddAttribute("CLIENT", "nom", "VARCHAR", "abc", false)
	nom := ent.Attributes[1]
	if nom.Size != 0 || nom.Type != "VARCHAR" {
		t.Errorf("expected size 0 for invalid size, got %+v", nom)
	}

	// RenameAttribute errors + success
	if r := a.RenameAttribute("CLIENT", "nom", ""); !strings.Contains(r, "error") {
		t.Errorf("empty new code should error: %s", r)
	}
	if r := a.RenameAttribute("NOPE", "nom", "x"); !strings.Contains(r, "error") {
		t.Errorf("unknown entity should error: %s", r)
	}
	if r := a.RenameAttribute("CLIENT", "nom", "NOM_CLIENT"); strings.Contains(r, "error") {
		t.Errorf("RenameAttribute failed: %s", r)
	}
	if ent.Attributes[1].Code != "nom_client" {
		t.Errorf("attribute not renamed: %+v", ent.Attributes[1])
	}
	if hasDictionaryEntry(a, "nom") || !hasDictionaryEntry(a, "nom_client") {
		t.Error("dictionary not updated by RenameAttribute")
	}

	// UpdateAttribute errors + success (valid and invalid size)
	if r := a.UpdateAttribute("CLIENT", "id_client", "", "INT", "0", true); !strings.Contains(r, "error") {
		t.Errorf("empty code should error: %s", r)
	}
	if r := a.UpdateAttribute("NOPE", "id_client", "id_client", "INT", "0", true); !strings.Contains(r, "error") {
		t.Errorf("unknown entity should error: %s", r)
	}
	if r := a.UpdateAttribute("CLIENT", "id_client", "ID_CLIENT", "BIGINT", "20", true); strings.Contains(r, "error") {
		t.Fatalf("UpdateAttribute failed: %s", r)
	}
	if ent.Attributes[0].Type != "BIGINT" || ent.Attributes[0].Size != 20 {
		t.Errorf("attribute not updated: %+v", ent.Attributes[0])
	}
	for _, id := range ent.Identifiers {
		if id != "id_client" {
			t.Errorf("identifier not kept in sync: %v", ent.Identifiers)
		}
	}
	// invalid size → 0
	if r := a.UpdateAttribute("CLIENT", "id_client", "id_client", "BIGINT", "oops", true); strings.Contains(r, "error") {
		t.Fatalf("UpdateAttribute (bad size) failed: %s", r)
	}
	if ent.Attributes[0].Size != 0 {
		t.Errorf("expected size 0, got %d", ent.Attributes[0].Size)
	}
	if !hasDictionaryEntry(a, "id_client") {
		t.Error("dictionary entry lost after UpdateAttribute")
	}

	// DeleteAttribute
	if r := a.DeleteAttribute("NOPE", "x"); !strings.Contains(r, "error") {
		t.Errorf("unknown entity should error: %s", r)
	}
	if r := a.DeleteAttribute("CLIENT", "nom_client"); strings.Contains(r, "error") {
		t.Errorf("DeleteAttribute failed: %s", r)
	}
	if hasDictionaryEntry(a, "nom_client") {
		t.Error("dictionary entry should be removed when attribute no longer used")
	}

	// RenameAttribute on an identifier keeps the Identifiers list in sync
	if r := a.RenameAttribute("CLIENT", "id_client", "ID_PK"); strings.Contains(r, "error") {
		t.Fatalf("RenameAttribute(identifier) failed: %s", r)
	}
	if len(ent.Identifiers) != 1 || ent.Identifiers[0] != "id_pk" {
		t.Errorf("identifiers not updated on rename: %v", ent.Identifiers)
	}

	// SetEntityPosition
	if r := a.SetEntityPosition("NOPE", 1, 2); !strings.Contains(r, "error") {
		t.Errorf("unknown entity position should error: %s", r)
	}
	if r := a.SetEntityPosition("CLIENT", 10, 20); r != `{"ok":true}` {
		t.Errorf("SetEntityPosition = %s", r)
	}
	if ent.X != 10 || ent.Y != 20 {
		t.Errorf("position not updated: %d,%d", ent.X, ent.Y)
	}

	// RenameEntity errors + success (links updated)
	if r := a.RenameEntity("CLIENT", ""); !strings.Contains(r, "error") {
		t.Errorf("empty name should error: %s", r)
	}
	if r := a.RenameEntity("NOPE", "X"); !strings.Contains(r, "error") {
		t.Errorf("unknown entity should error: %s", r)
	}
	_ = a.AddEntity("OTHER")
	if r := a.RenameEntity("CLIENT", "OTHER"); !strings.Contains(r, "error") {
		t.Errorf("existing target should error: %s", r)
	}
	_ = a.AddAssociation("lien")
	_ = a.AddLink("CLIENT", "lien", "0", "N")
	if r := a.RenameEntity("CLIENT", "TIERS"); strings.Contains(r, "error") {
		t.Fatalf("RenameEntity failed: %s", r)
	}
	if a.model.MCD.GetEntity("TIERS") == nil || a.model.MCD.GetEntity("CLIENT") != nil {
		t.Error("entity not renamed")
	}
	if len(a.model.MCD.Links) != 1 || a.model.MCD.Links[0].EntityName != "TIERS" {
		t.Errorf("link not updated on rename: %+v", a.model.MCD.Links)
	}
}

func TestAppRejectsDuplicateAttributes(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("CLIENT")
	_ = a.AddEntity("COMMANDE")
	_ = a.AddAssociation("passer")

	if r := a.AddAttribute("CLIENT", "", "INT", "0", false); !strings.Contains(r, "error") {
		t.Errorf("empty code should error: %s", r)
	}
	if r := a.AddAttribute("CLIENT", "id_client", "INT", "0", true); strings.Contains(r, "error") {
		t.Fatalf("AddAttribute failed: %s", r)
	}
	// Même entité, même code (casse différente)
	if r := a.AddAttribute("CLIENT", "ID_CLIENT", "INT", "0", false); !strings.Contains(r, "already exists") {
		t.Errorf("duplicate attribute on same entity should error: %s", r)
	}
	// Autre entité, attribut déjà utilisé dans le modèle
	if r := a.AddAttribute("COMMANDE", "id_client", "INT", "0", true); !strings.Contains(r, "already exists") {
		t.Errorf("duplicate attribute across entities should error: %s", r)
	}
	// Association : code déjà utilisé par une entité
	if r := a.AddAssociationAttribute("passer", "id_client", "INT", "0"); !strings.Contains(r, "already exists") {
		t.Errorf("duplicate association attribute should error: %s", r)
	}
	if r := a.AddAssociationAttribute("passer", "", "INT", "0"); !strings.Contains(r, "error") {
		t.Errorf("empty association attribute code should error: %s", r)
	}

	// Réutiliser une entrée libre du dictionnaire reste autorisé.
	if r := a.AddDictionaryEntry("libre", "VARCHAR", "20"); strings.Contains(r, "error") {
		t.Fatalf("AddDictionaryEntry failed: %s", r)
	}
	if r := a.AddAttribute("COMMANDE", "libre", "VARCHAR", "20", false); strings.Contains(r, "error") {
		t.Errorf("free dictionary entry should be reusable: %s", r)
	}
	if r := a.AddAttribute("CLIENT", "libre", "VARCHAR", "20", false); !strings.Contains(r, "already exists") {
		t.Errorf("reusing an attribute already in use should error: %s", r)
	}
}

func TestAppRejectsDuplicateRenames(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("CLIENT")
	_ = a.AddEntity("COMMANDE")
	_ = a.AddAttribute("CLIENT", "id_client", "INT", "0", true)
	_ = a.AddAttribute("COMMANDE", "id_commande", "INT", "0", true)
	_ = a.AddAssociation("passer")
	_ = a.AddAssociationAttribute("passer", "date_passage", "DATE", "0")
	_ = a.AddDictionaryEntry("libre", "INT", "0")

	if r := a.RenameAttribute("COMMANDE", "id_commande", "ID_CLIENT"); !strings.Contains(r, "already exists") {
		t.Errorf("RenameAttribute to used code should error: %s", r)
	}
	if r := a.RenameAttribute("COMMANDE", "id_commande", "libre"); !strings.Contains(r, "already exists") {
		t.Errorf("RenameAttribute to dictionary entry should error: %s", r)
	}
	if r := a.RenameAttribute("COMMANDE", "id_commande", "id_commande"); strings.Contains(r, "error") {
		t.Errorf("RenameAttribute to same code should pass: %s", r)
	}
	if r := a.UpdateAttribute("COMMANDE", "id_commande", "id_client", "INT", "0", true); !strings.Contains(r, "already exists") {
		t.Errorf("UpdateAttribute to used code should error: %s", r)
	}
	if r := a.UpdateAttribute("COMMANDE", "id_commande", "id_commande", "BIGINT", "0", true); strings.Contains(r, "error") {
		t.Errorf("UpdateAttribute on same code should pass: %s", r)
	}
	if r := a.RenameAssociationAttribute("passer", "date_passage", "id_client"); !strings.Contains(r, "already exists") {
		t.Errorf("RenameAssociationAttribute to used code should error: %s", r)
	}
	if r := a.RenameAssociationAttribute("passer", "date_passage", "date_passage"); strings.Contains(r, "error") {
		t.Errorf("RenameAssociationAttribute to same code should pass: %s", r)
	}
	if r := a.AddDictionaryEntry("LIBRE", "INT", "0"); !strings.Contains(r, "already exists") {
		t.Errorf("duplicate dictionary entry should error: %s", r)
	}
	if r := a.AddDictionaryEntry("", "INT", "0"); !strings.Contains(r, "error") {
		t.Errorf("empty dictionary entry should error: %s", r)
	}
}

func TestAppUpdateAttributeTogglePK(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("CLIENT")
	_ = a.AddAttribute("CLIENT", "id_client", "INT", "0", true)
	_ = a.AddAttribute("CLIENT", "nom", "VARCHAR", "30", false)

	ent := a.model.MCD.GetEntity("CLIENT")
	if len(ent.Identifiers) != 1 || ent.Identifiers[0] != "id_client" {
		t.Fatalf("unexpected initial identifiers: %v", ent.Identifiers)
	}

	// Déselectionner la PK sur id_client → plus aucun identifiant
	if r := a.UpdateAttribute("CLIENT", "id_client", "id_client", "INT", "0", false); strings.Contains(r, "error") {
		t.Fatalf("toggle PK off failed: %s", r)
	}
	if ent.Attributes[0].IsIdentifier {
		t.Error("id_client should no longer be an identifier")
	}
	if len(ent.Identifiers) != 0 {
		t.Errorf("expected no identifiers, got %v", ent.Identifiers)
	}

	// Sélectionner nom comme PK → identifiant unique [nom]
	if r := a.UpdateAttribute("CLIENT", "nom", "nom", "VARCHAR", "30", true); strings.Contains(r, "error") {
		t.Fatalf("toggle PK on failed: %s", r)
	}
	if !ent.Attributes[1].IsIdentifier {
		t.Error("nom should be an identifier")
	}
	if len(ent.Identifiers) != 1 || ent.Identifiers[0] != "nom" {
		t.Errorf("expected identifiers [nom], got %v", ent.Identifiers)
	}

	// Ré-sélectionner id_client → clé composite [id_client, nom] (ordre des attributs)
	if r := a.UpdateAttribute("CLIENT", "id_client", "id_client", "INT", "0", true); strings.Contains(r, "error") {
		t.Fatalf("composite PK failed: %s", r)
	}
	if len(ent.Identifiers) != 2 || ent.Identifiers[0] != "id_client" || ent.Identifiers[1] != "nom" {
		t.Errorf("expected identifiers [id_client nom], got %v", ent.Identifiers)
	}
}

func TestAppDeleteEntityCascade(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("CLIENT")
	_ = a.AddEntity("COMMANDE")
	_ = a.AddAttribute("CLIENT", "id_client", "INT", "0", true)
	_ = a.AddAttribute("CLIENT", "adresse", "VARCHAR", "50", false)
	_ = a.AddAttribute("COMMANDE", "id_commande", "INT", "0", true)
	_ = a.AddAssociation("passer")
	_ = a.AddLink("CLIENT", "passer", "0", "N")
	_ = a.AddLink("COMMANDE", "passer", "1", "1")
	// Association liée uniquement à CLIENT : elle doit devenir orpheline.
	_ = a.AddAssociation("isole")
	_ = a.AddLink("CLIENT", "isole", "0", "1")

	_ = a.DeleteEntity("CLIENT")

	if a.model.MCD.GetEntity("CLIENT") != nil {
		t.Error("entity should be deleted")
	}
	// Seul le lien COMMANDE -> passer subsiste.
	if len(a.model.MCD.Links) != 1 || a.model.MCD.Links[0].EntityName != "COMMANDE" {
		t.Errorf("unexpected remaining links: %+v", a.model.MCD.Links)
	}
	// L'association orpheline « isole » est supprimée, « passer » reste.
	if a.model.MCD.GetAssociation("isole") != nil {
		t.Error("orphaned association should be removed")
	}
	if a.model.MCD.GetAssociation("passer") == nil {
		t.Error("association still linked to COMMANDE should remain")
	}
	if hasDictionaryEntry(a, "adresse") {
		t.Error("unused dictionary entry should be removed")
	}
	if hasDictionaryEntry(a, "id_client") {
		t.Error("dictionary entry of deleted entity should be removed")
	}
}

func TestAppAssociationsLinksDictionary(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("A")
	_ = a.AddEntity("B")
	_ = a.AddAttribute("A", "id_a", "INT", "0", true)
	_ = a.AddAttribute("B", "id_b", "INT", "0", true)

	if r := a.AddAssociation("r"); strings.Contains(r, "error") {
		t.Fatalf("AddAssociation failed: %s", r)
	}
	if r := a.AddAssociation("r"); !strings.Contains(r, "error") {
		t.Errorf("duplicate association should error: %s", r)
	}

	// AddAssociationAttribute
	if r := a.AddAssociationAttribute("nope", "x", "INT", "0"); !strings.Contains(r, "error") {
		t.Errorf("unknown association should error: %s", r)
	}
	if r := a.AddAssociationAttribute("r", "DATTE", "DATE", "10"); strings.Contains(r, "error") {
		t.Fatalf("AddAssociationAttribute failed: %s", r)
	}
	assoc := a.model.MCD.GetAssociation("r")
	if len(assoc.Attributes) != 1 || assoc.Attributes[0].Code != "datte" || assoc.Attributes[0].Size != 10 {
		t.Fatalf("unexpected association attributes: %+v", assoc.Attributes)
	}
	// invalid size → 0
	_ = a.AddAssociationAttribute("r", "other", "INT", "bad")
	if assoc.Attributes[1].Size != 0 {
		t.Errorf("expected size 0, got %d", assoc.Attributes[1].Size)
	}

	// RenameAssociationAttribute
	if r := a.RenameAssociationAttribute("r", "datte", ""); !strings.Contains(r, "error") {
		t.Errorf("empty code should error: %s", r)
	}
	if r := a.RenameAssociationAttribute("nope", "datte", "x"); !strings.Contains(r, "error") {
		t.Errorf("unknown association should error: %s", r)
	}
	if r := a.RenameAssociationAttribute("r", "datte", "DATTE2"); strings.Contains(r, "error") {
		t.Errorf("RenameAssociationAttribute failed: %s", r)
	}
	if assoc.Attributes[0].Code != "datte2" {
		t.Errorf("association attribute not renamed: %+v", assoc.Attributes[0])
	}

	// DeleteAssociationAttribute
	if r := a.DeleteAssociationAttribute("nope", "datte2"); !strings.Contains(r, "error") {
		t.Errorf("unknown association should error: %s", r)
	}
	if r := a.DeleteAssociationAttribute("r", "datte2"); strings.Contains(r, "error") {
		t.Errorf("DeleteAssociationAttribute failed: %s", r)
	}
	if hasDictionaryEntry(a, "datte2") {
		t.Error("dictionary entry should be removed after deleting association attribute")
	}
	_ = a.DeleteAssociationAttribute("r", "other")

	// SetAssociationPosition
	if r := a.SetAssociationPosition("nope", 1, 1); !strings.Contains(r, "error") {
		t.Errorf("unknown association position should error: %s", r)
	}
	if r := a.SetAssociationPosition("r", 5, 6); r != `{"ok":true}` {
		t.Errorf("SetAssociationPosition = %s", r)
	}
	if assoc.X != 5 || assoc.Y != 6 {
		t.Errorf("association position not updated: %d,%d", assoc.X, assoc.Y)
	}

	// RenameAssociation
	if r := a.RenameAssociation("r", ""); !strings.Contains(r, "error") {
		t.Errorf("empty name should error: %s", r)
	}
	if r := a.RenameAssociation("nope", "x"); !strings.Contains(r, "error") {
		t.Errorf("unknown association should error: %s", r)
	}
	_ = a.AddLink("A", "r", "0", "N")
	if r := a.RenameAssociation("r", "r2"); strings.Contains(r, "error") {
		t.Fatalf("RenameAssociation failed: %s", r)
	}
	if len(a.model.MCD.Links) != 1 || a.model.MCD.Links[0].AssociationName != "r2" {
		t.Errorf("link not updated on rename: %+v", a.model.MCD.Links)
	}

	// AddLink errors + success
	if r := a.AddLink("nope", "r2", "0", "N"); !strings.Contains(r, "error") {
		t.Errorf("unknown entity link should error: %s", r)
	}
	if r := a.AddLink("A", "nope", "0", "N"); !strings.Contains(r, "error") {
		t.Errorf("unknown association link should error: %s", r)
	}
	if r := a.AddLink("B", "r2", "1", "1"); strings.Contains(r, "error") {
		t.Errorf("AddLink failed: %s", r)
	}
	if len(a.model.MCD.Links) != 2 {
		t.Fatalf("expected 2 links, got %d", len(a.model.MCD.Links))
	}

	// DeleteLink
	if r := a.DeleteLink("A", "r2"); strings.Contains(r, "error") {
		t.Errorf("DeleteLink failed: %s", r)
	}
	if len(a.model.MCD.Links) != 1 {
		t.Errorf("expected 1 link after DeleteLink, got %d", len(a.model.MCD.Links))
	}

	// DeleteAssociation removes remaining links and its attributes from dictionary
	_ = a.AddAssociation("autre")
	_ = a.AddLink("B", "autre", "0", "N")
	_ = a.AddAssociationAttribute("r2", "attr_r", "INT", "0")
	if r := a.DeleteAssociation("r2"); strings.Contains(r, "error") {
		t.Errorf("DeleteAssociation failed: %s", r)
	}
	if a.model.MCD.GetAssociation("r2") != nil {
		t.Error("association should be deleted")
	}
	if a.model.MCD.GetAssociation("autre") == nil {
		t.Error("other association should remain")
	}
	if len(a.model.MCD.Links) != 1 || a.model.MCD.Links[0].AssociationName != "autre" {
		t.Errorf("unexpected remaining links: %+v", a.model.MCD.Links)
	}
	if hasDictionaryEntry(a, "attr_r") {
		t.Error("dictionary entry should be removed with association")
	}
}

func TestAppDictionary(t *testing.T) {
	a := newTestApp()

	if r := a.AddDictionaryEntry("CODE", "INT", "10"); strings.Contains(r, "error") {
		t.Fatalf("AddDictionaryEntry failed: %s", r)
	}
	if r := a.AddDictionaryEntry("BAD", "VARCHAR", "bad"); strings.Contains(r, "error") {
		t.Fatalf("AddDictionaryEntry failed: %s", r)
	}
	if r := a.AddDictionaryEntry("code", "INT", "10"); !strings.Contains(r, "already exists") {
		t.Errorf("duplicate dictionary entry should error: %s", r)
	}

	var dict []DictEntryDTO
	if err := json.Unmarshal([]byte(a.GetDictionary()), &dict); err != nil {
		t.Fatalf("GetDictionary JSON: %v", err)
	}
	// entries: code (size 10), bad (size 0)
	if len(dict) != 2 {
		t.Fatalf("expected 2 dictionary entries, got %d: %+v", len(dict), dict)
	}
	if dict[0].Code != "code" || dict[0].Size != 10 {
		t.Errorf("unexpected dictionary entry: %+v", dict[0])
	}

	// UsedBy via entity and association
	_ = a.AddEntity("E")
	_ = a.AddAttribute("E", "code", "INT", "10", false)
	_ = a.AddAssociation("r")
	_ = a.AddAssociationAttribute("r", "bad", "VARCHAR", "20")

	if err := json.Unmarshal([]byte(a.GetDictionary()), &dict); err != nil {
		t.Fatal(err)
	}
	byCode := map[string]DictEntryDTO{}
	for _, d := range dict {
		byCode[d.Code] = d
	}
	if d := byCode["code"]; !d.InUse || d.UsedBy != "E" {
		t.Errorf("dictionary usage for code: %+v", d)
	}
	if d := byCode["bad"]; !d.InUse || d.UsedBy != "r" {
		t.Errorf("dictionary usage for bad: %+v", d)
	}

	// DeleteDictionaryEntry removes from entity and dictionary
	if r := a.DeleteDictionaryEntry("code"); strings.Contains(r, "error") {
		t.Errorf("DeleteDictionaryEntry failed: %s", r)
	}
	if hasDictionaryEntry(a, "code") {
		t.Error("dictionary entry should be removed")
	}
	ent := a.model.MCD.GetEntity("E")
	if len(ent.Attributes) != 0 {
		t.Errorf("attribute should be removed from entity: %+v", ent.Attributes)
	}
}

func TestAppGenerateSQLSchemaClear(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("CLIENT")
	_ = a.AddAttribute("CLIENT", "id_client", "INT", "0", true)
	out := a.GenerateSQL("MySQL")
	if !strings.Contains(out, "CREATE TABLE") {
		t.Errorf("expected CREATE TABLE, got:\n%s", out)
	}
	if a.model.MPD == nil {
		t.Error("GenerateSQL should store the MPD")
	}

	var schema struct {
		Entities     []EntityDTO      `json:"entities"`
		Associations []AssociationDTO `json:"associations"`
		Links        []LinkDTO        `json:"links"`
	}
	if err := json.Unmarshal([]byte(a.GetSchemaData()), &schema); err != nil {
		t.Fatalf("GetSchemaData JSON: %v", err)
	}
	if len(schema.Entities) != 1 || schema.Entities[0].Name != "CLIENT" {
		t.Errorf("unexpected schema entities: %+v", schema.Entities)
	}

	if r := a.ClearModel(); r != `{"status":"cleared"}` {
		t.Errorf("ClearModel = %s", r)
	}
	if len(a.model.MCD.Entities) != 0 || a.model.MPD != nil {
		t.Error("ClearModel should reset the model and MPD")
	}
}

func TestAppGenerateSQLTransformError(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("Dup")
	_ = a.AddEntity("dup") // same table name once lowercased → transformer error
	out := a.GenerateSQL("MySQL")
	if !strings.HasPrefix(out, "-- Error:") {
		t.Errorf("expected error SQL, got: %s", out)
	}
}

func TestAppExportASIFile(t *testing.T) {
	a := newTestApp()
	_ = a.AddEntity("E")
	_ = a.AddAttribute("E", "id", "INT", "0", true)

	tmp := filepath.Join(t.TempDir(), "out.asi")
	withDialogs(t, nil, func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return tmp, nil
	})
	if r := a.ExportASIFile(); !strings.Contains(r, `"status":"exported"`) {
		t.Fatalf("ExportASIFile failed: %s", r)
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatalf("exported file missing: %v", err)
	}
	if a.IsDirty() {
		t.Error("export should clear the dirty flag")
	}

	withDialogs(t, nil, func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return "", nil
	})
	if r := a.ExportASIFile(); r != `{"cancelled":true}` {
		t.Errorf("expected cancelled, got %s", r)
	}

	withDialogs(t, nil, func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return "", errors.New("dialog boom")
	})
	if r := a.ExportASIFile(); !strings.Contains(r, "error") {
		t.Errorf("expected dialog error, got %s", r)
	}

	withDialogs(t, nil, func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return "/nonexistent-dir-xyz/out.asi", nil
	})
	if r := a.ExportASIFile(); !strings.Contains(r, "error") {
		t.Errorf("expected export error, got %s", r)
	}
}

func TestAppImportASIFile(t *testing.T) {
	a := newTestApp()
	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "testdata/test-001.asi", nil
	}, nil)
	if r := a.ImportASIFile(); !strings.Contains(r, `"status":"imported"`) {
		t.Fatalf("ImportASIFile failed: %s", r)
	}
	if a.model.MCD.GetEntity("SOCIETE") == nil {
		t.Error("expected SOCIETE entity after import")
	}

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", nil
	}, nil)
	if r := a.ImportASIFile(); r != `{"cancelled":true}` {
		t.Errorf("expected cancelled, got %s", r)
	}

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", errors.New("dialog boom")
	}, nil)
	if r := a.ImportASIFile(); !strings.Contains(r, "error") {
		t.Errorf("expected dialog error, got %s", r)
	}

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "testdata/nonexistent.asi", nil
	}, nil)
	if r := a.ImportASIFile(); !strings.Contains(r, "error") {
		t.Errorf("expected import error, got %s", r)
	}
}

func TestAppImportFile(t *testing.T) {
	a := newTestApp()
	tmpDir := t.TempDir()

	sqlFile := filepath.Join(tmpDir, "schema.sql")
	if err := os.WriteFile(sqlFile, []byte("CREATE TABLE client (id INTEGER PRIMARY KEY, nom TEXT);"), 0o644); err != nil {
		t.Fatal(err)
	}
	badSQL := filepath.Join(tmpDir, "bad.sql")
	if err := os.WriteFile(badSQL, []byte("not sql at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	txtFile := filepath.Join(tmpDir, "notes.txt")
	if err := os.WriteFile(txtFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbFile := filepath.Join(tmpDir, "shop.sqlite3")
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE client (id INTEGER PRIMARY KEY, nom TEXT);"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	emptyDB := filepath.Join(tmpDir, "empty.db")
	db, err = sql.Open("sqlite", emptyDB)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	cases := []struct {
		name    string
		file    string
		wantSub string
		wantErr bool
	}{
		{"asi", "testdata/test-001.asi", `"format":"asi"`, false},
		{"missing asi", filepath.Join(tmpDir, "missing.asi"), "error", true},
		{"sql", sqlFile, `"format":"sql"`, false},
		{"sqlite", dbFile, `"format":"sqlite"`, false},
		{"unsupported extension", txtFile, "error", true},
		{"missing sql file", filepath.Join(tmpDir, "missing.sql"), "error", true},
		{"invalid sql", badSQL, "error", true},
		{"empty sqlite", emptyDB, "error", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
				return tc.file, nil
			}, nil)
			r := a.ImportFile()
			if tc.wantErr {
				if !strings.Contains(r, "error") {
					t.Errorf("expected error, got %s", r)
				}
				return
			}
			if !strings.Contains(r, tc.wantSub) {
				t.Errorf("expected %q in %s", tc.wantSub, r)
			}
		})
	}

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", nil
	}, nil)
	if r := a.ImportFile(); r != `{"cancelled":true}` {
		t.Errorf("expected cancelled, got %s", r)
	}
	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", errors.New("dialog boom")
	}, nil)
	if r := a.ImportFile(); !strings.Contains(r, "error") {
		t.Errorf("expected dialog error, got %s", r)
	}
}

func TestAppImportSQLScript(t *testing.T) {
	a := newTestApp()
	sqlFile := filepath.Join(t.TempDir(), "schema.sql")
	if err := os.WriteFile(sqlFile, []byte("CREATE TABLE client (id INTEGER PRIMARY KEY, nom TEXT);"), 0o644); err != nil {
		t.Fatal(err)
	}

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return sqlFile, nil
	}, nil)
	if r := a.ImportSQLScript(); !strings.Contains(r, `"status":"imported"`) {
		t.Fatalf("ImportSQLScript failed: %s", r)
	}
	if a.model.MCD.GetEntity("CLIENT") == nil {
		t.Error("expected CLIENT entity")
	}

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", nil
	}, nil)
	if r := a.ImportSQLScript(); r != `{"cancelled":true}` {
		t.Errorf("expected cancelled, got %s", r)
	}
	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", errors.New("dialog boom")
	}, nil)
	if r := a.ImportSQLScript(); !strings.Contains(r, "error") {
		t.Errorf("expected dialog error, got %s", r)
	}
	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return filepath.Join(t.TempDir(), "missing.sql"), nil
	}, nil)
	if r := a.ImportSQLScript(); !strings.Contains(r, "error") {
		t.Errorf("expected read error, got %s", r)
	}
	bad := filepath.Join(t.TempDir(), "bad.sql")
	_ = os.WriteFile(bad, []byte("nope"), 0o644)
	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return bad, nil
	}, nil)
	if r := a.ImportSQLScript(); !strings.Contains(r, "error") {
		t.Errorf("expected parse error, got %s", r)
	}
}

func TestAppImportSQLiteDB(t *testing.T) {
	a := newTestApp()
	dbFile := filepath.Join(t.TempDir(), "shop.db")
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE client (id INTEGER PRIMARY KEY, nom TEXT);"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return dbFile, nil
	}, nil)
	if r := a.ImportSQLiteDB(); !strings.Contains(r, `"status":"imported"`) {
		t.Fatalf("ImportSQLiteDB failed: %s", r)
	}
	if a.model.MCD.GetEntity("CLIENT") == nil {
		t.Error("expected CLIENT entity")
	}

	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", nil
	}, nil)
	if r := a.ImportSQLiteDB(); r != `{"cancelled":true}` {
		t.Errorf("expected cancelled, got %s", r)
	}
	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", errors.New("dialog boom")
	}, nil)
	if r := a.ImportSQLiteDB(); !strings.Contains(r, "error") {
		t.Errorf("expected dialog error, got %s", r)
	}
	withDialogs(t, func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return filepath.Join(t.TempDir(), "missing.db"), nil
	}, nil)
	if r := a.ImportSQLiteDB(); !strings.Contains(r, "error") {
		t.Errorf("expected import error, got %s", r)
	}
}
