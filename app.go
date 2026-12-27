package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/brunodabo/analysesi/internal/asioutil"
	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/sqlgen"
	"github.com/brunodabo/analysesi/internal/sqlitedb"
	"github.com/brunodabo/analysesi/internal/sqlparser"
	"github.com/brunodabo/analysesi/internal/transformer"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App struct
type App struct {
	ctx   context.Context
	model *GuiModel
	dirty bool
}

// Dialog functions are package-level variables so tests can replace them
// without a Wails runtime.
var (
	openFileDialog = runtime.OpenFileDialog
	saveFileDialog = runtime.SaveFileDialog
)

// GuiModel holds the current state in the GUI
type GuiModel struct {
	MCD         *model.MCDModel
	MPD         *model.MPDModel
	SelectedTab string
}

// EntityDTO is the data transfer object for the frontend
type EntityDTO struct {
	Name       string         `json:"name"`
	X          int            `json:"x"`
	Y          int            `json:"y"`
	Attributes []AttributeDTO `json:"attributes"`
}

type AttributeDTO struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Size         int    `json:"size"`
	IsIdentifier bool   `json:"isIdentifier"`
}

type AssociationDTO struct {
	Name       string         `json:"name"`
	X          int            `json:"x"`
	Y          int            `json:"y"`
	Attributes []AttributeDTO `json:"attributes"`
}

type LinkDTO struct {
	EntityName      string `json:"entityName"`
	AssociationName string `json:"associationName"`
	CardMin         string `json:"cardMin"`
	CardMax         string `json:"cardMax"`
}

// DictEntryDTO represents a dictionary entry for the frontend
type DictEntryDTO struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int    `json:"size"`
	InUse  bool   `json:"inUse"`
	UsedBy string `json:"usedBy"` // entity or association name using this attribute
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{
		model: &GuiModel{
			MCD: model.NewMCDModel(),
		},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// IsDirty returns whether the model has unsaved changes
func (a *App) IsDirty() bool {
	return a.dirty
}

// SetDirty marks the model as having unsaved changes
func (a *App) SetDirty(dirty bool) string {
	a.dirty = dirty
	return `{"dirty":` + fmt.Sprintf("%t", dirty) + `}`
}

// MarkClean resets the dirty flag (called after save)
func (a *App) MarkClean() string {
	a.dirty = false
	return `{"dirty":false}`
}

// --- Backend methods exposed to frontend ---

// GetEntities returns all entities as DTOs
func (a *App) GetEntities() string {
	entities := a.model.MCD.Entities
	dtos := make([]EntityDTO, len(entities))
	for i, e := range entities {
		attrs := make([]AttributeDTO, len(e.Attributes))
		for j, attr := range e.Attributes {
			attrs[j] = AttributeDTO{
				Code:         attr.Code,
				Name:         attr.Name,
				Type:         attr.Type,
				Size:         attr.Size,
				IsIdentifier: attr.IsIdentifier,
			}
		}
		dtos[i] = EntityDTO{
			Name:       e.Name,
			X:          e.X,
			Y:          e.Y,
			Attributes: attrs,
		}
	}
	data, _ := json.Marshal(dtos)
	return string(data)
}

// GetAssociations returns all associations as DTOs
func (a *App) GetAssociations() string {
	assocs := a.model.MCD.Associations
	dtos := make([]AssociationDTO, len(assocs))
	for i, as := range assocs {
		attrs := make([]AttributeDTO, len(as.Attributes))
		for j, attr := range as.Attributes {
			attrs[j] = AttributeDTO{
				Code:         attr.Code,
				Name:         attr.Name,
				Type:         attr.Type,
				Size:         attr.Size,
				IsIdentifier: attr.IsIdentifier,
			}
		}
		dtos[i] = AssociationDTO{
			Name:       as.Name,
			X:          as.X,
			Y:          as.Y,
			Attributes: attrs,
		}
	}
	data, _ := json.Marshal(dtos)
	return string(data)
}

// GetLinks returns all links as DTOs
func (a *App) GetLinks() string {
	links := a.model.MCD.Links
	dtos := make([]LinkDTO, len(links))
	for i, l := range links {
		dtos[i] = LinkDTO{
			EntityName:      l.EntityName,
			AssociationName: l.AssociationName,
			CardMin:         l.CardMin,
			CardMax:         l.CardMax,
		}
	}
	data, _ := json.Marshal(dtos)
	return string(data)
}

// GetDictionary returns all dictionary entries with usage info
func (a *App) GetDictionary() string {
	usedBy := make(map[string]string)
	for _, e := range a.model.MCD.Entities {
		for _, attr := range e.Attributes {
			usedBy[attr.Code] = e.Name
		}
	}
	for _, a := range a.model.MCD.Associations {
		for _, attr := range a.Attributes {
			usedBy[attr.Code] = a.Name
		}
	}

	dtos := make([]DictEntryDTO, len(a.model.MCD.Dictionary))
	for i, attr := range a.model.MCD.Dictionary {
		entity := usedBy[attr.Code]
		dtos[i] = DictEntryDTO{
			Code:   attr.Code,
			Name:   attr.Name,
			Type:   attr.Type,
			Size:   attr.Size,
			InUse:  entity != "",
			UsedBy: entity,
		}
	}
	data, _ := json.Marshal(dtos)
	return string(data)
}

// AddDictionaryEntry adds a new entry to the dictionary
func (a *App) AddDictionaryEntry(code, attrType, sizeStr string) string {
	code = strings.ToLower(code)
	if code == "" {
		return `{"error":"code cannot be empty"}`
	}
	if a.model.MCD.HasDictionaryEntry(code) {
		return `{"error":"dictionary entry '` + code + `' already exists"}`
	}
	size := 0
	if s, err := strconv.Atoi(sizeStr); err == nil {
		size = s
	}
	attr := model.Attribute{
		Code: code,
		Name: code,
		Type: attrType,
		Size: size,
	}
	_ = a.model.MCD.AddToDictionary(attr)
	a.dirty = true
	return a.GetDictionary()
}

// DeleteDictionaryEntry removes an entry from the dictionary and removes the
// attribute from every entity and association that uses it.
func (a *App) DeleteDictionaryEntry(code string) string {
	a.model.MCD.RemoveDictionaryEntry(code)
	a.dirty = true
	return a.GetDictionary()
}
func (a *App) AddEntity(name string) string {
	e := model.NewEntity(name, 0, 0)
	if err := a.model.MCD.AddEntity(e); err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	a.dirty = true
	return a.GetEntities()
}

// DeleteEntity deletes an entity by name
func (a *App) DeleteEntity(name string) string {
	// Remember the entity's attributes to clean up the dictionary afterwards
	var removedCodes []string
	var remaining []*model.Entity
	for _, e := range a.model.MCD.Entities {
		if e.Name != name {
			remaining = append(remaining, e)
		} else {
			for _, attr := range e.Attributes {
				removedCodes = append(removedCodes, attr.Code)
			}
		}
	}
	a.model.MCD.Entities = remaining

	// Remove all links referencing this entity
	var linksRemaining []*model.Link
	for _, l := range a.model.MCD.Links {
		if l.EntityName != name {
			linksRemaining = append(linksRemaining, l)
		}
	}
	a.model.MCD.Links = linksRemaining

	// Remove orphaned associations (no remaining links)
	assocHasLinks := make(map[string]bool)
	for _, l := range a.model.MCD.Links {
		assocHasLinks[l.AssociationName] = true
	}
	var assocsRemaining []*model.Association
	for _, a := range a.model.MCD.Associations {
		if assocHasLinks[a.Name] {
			assocsRemaining = append(assocsRemaining, a)
		}
	}
	a.model.MCD.Associations = assocsRemaining

	// Remove the entity's attributes from the dictionary if no longer used anywhere
	for _, code := range removedCodes {
		a.model.MCD.RemoveFromDictionaryIfUnused(code)
	}
	a.dirty = true
	return a.GetEntities()
}

// RenameEntity renames an entity
func (a *App) RenameEntity(oldName, newName string) string {
	if newName == "" {
		return `{"error":"name cannot be empty"}`
	}
	ent := a.model.MCD.GetEntity(oldName)
	if ent == nil {
		return `{"error":"entity not found"}`
	}
	if a.model.MCD.GetEntity(newName) != nil {
		return `{"error":"entity '" + newName + "' already exists"}`
	}
	ent.Name = newName
	// Update links that reference this entity
	for _, l := range a.model.MCD.Links {
		if l.EntityName == oldName {
			l.EntityName = newName
		}
	}
	a.dirty = true
	return a.GetEntities()
}

// SetEntityPosition updates the canvas position of an entity
func (a *App) SetEntityPosition(name string, x, y int) string {
	ent := a.model.MCD.GetEntity(name)
	if ent == nil {
		return `{"error":"entity not found"}`
	}
	ent.X = x
	ent.Y = y
	a.dirty = true
	return `{"ok":true}`
}

// SetAssociationPosition updates the canvas position of an association
func (a *App) SetAssociationPosition(name string, x, y int) string {
	assoc := a.model.MCD.GetAssociation(name)
	if assoc == nil {
		return `{"error":"association not found"}`
	}
	assoc.X = x
	assoc.Y = y
	a.dirty = true
	return `{"ok":true}`
}

// RenameAssociation renames an association
func (a *App) RenameAssociation(oldName, newName string) string {
	if newName == "" {
		return `{"error":"name cannot be empty"}`
	}
	assoc := a.model.MCD.GetAssociation(oldName)
	if assoc == nil {
		return `{"error":"association not found"}`
	}
	assoc.Name = newName
	// Update links that reference this association
	for _, l := range a.model.MCD.Links {
		if l.AssociationName == oldName {
			l.AssociationName = newName
		}
	}
	a.dirty = true
	return a.GetAssociations()
}

// RenameAttribute renames an attribute on an entity
func (a *App) RenameAttribute(entityName, oldCode, newCode string) string {
	if newCode == "" {
		return `{"error":"code cannot be empty"}`
	}
	newCode = strings.ToLower(newCode)
	if newCode != oldCode && (a.model.MCD.AttributeInUse(newCode) || a.model.MCD.HasDictionaryEntry(newCode)) {
		return `{"error":"attribute '` + newCode + `' already exists"}`
	}
	ent := a.model.MCD.GetEntity(entityName)
	if ent == nil {
		return `{"error":"entity not found"}`
	}
	for i, attr := range ent.Attributes {
		if attr.Code == oldCode {
			ent.Attributes[i].Code = newCode
			ent.Attributes[i].Name = newCode
			// Update identifier list if needed
			for j, id := range ent.Identifiers {
				if id == oldCode {
					ent.Identifiers[j] = newCode
				}
			}
			// Update dictionary
			for j, d := range a.model.MCD.Dictionary {
				if d.Code == oldCode {
					a.model.MCD.Dictionary[j].Code = newCode
					a.model.MCD.Dictionary[j].Name = newCode
				}
			}
			break
		}
	}
	return a.GetEntities()
}

// UpdateAttribute updates an attribute's code, type, size and identifier (PK) flag on an entity
func (a *App) UpdateAttribute(entityName, oldCode, newCode, newType, newSize string, isID bool) string {
	if newCode == "" {
		return `{"error":"code cannot be empty"}`
	}
	newCode = strings.ToLower(newCode)
	if newCode != oldCode && (a.model.MCD.AttributeInUse(newCode) || a.model.MCD.HasDictionaryEntry(newCode)) {
		return `{"error":"attribute '` + newCode + `' already exists"}`
	}
	ent := a.model.MCD.GetEntity(entityName)
	if ent == nil {
		return `{"error":"entity not found"}`
	}
	size := 0
	if s, err := strconv.Atoi(newSize); err == nil {
		size = s
	}
	for i, attr := range ent.Attributes {
		if attr.Code == oldCode {
			ent.Attributes[i].Code = newCode
			ent.Attributes[i].Name = newCode
			ent.Attributes[i].Type = newType
			ent.Attributes[i].Size = size
			ent.Attributes[i].IsIdentifier = isID
			// Rebuild the identifier list (handles code rename and PK toggle).
			ent.Identifiers = nil
			for _, a := range ent.Attributes {
				if a.IsIdentifier {
					ent.Identifiers = append(ent.Identifiers, a.Code)
				}
			}
			// Update dictionary
			for j, d := range a.model.MCD.Dictionary {
				if d.Code == oldCode {
					a.model.MCD.Dictionary[j].Code = newCode
					a.model.MCD.Dictionary[j].Name = newCode
					a.model.MCD.Dictionary[j].Type = newType
					a.model.MCD.Dictionary[j].Size = size
				}
			}
			break
		}
	}
	a.dirty = true
	return a.GetEntities()
}

// RenameAssociationAttribute renames an attribute on an association
func (a *App) RenameAssociationAttribute(assocName, oldCode, newCode string) string {
	if newCode == "" {
		return `{"error":"code cannot be empty"}`
	}
	newCode = strings.ToLower(newCode)
	if newCode != oldCode && (a.model.MCD.AttributeInUse(newCode) || a.model.MCD.HasDictionaryEntry(newCode)) {
		return `{"error":"attribute '` + newCode + `' already exists"}`
	}
	assoc := a.model.MCD.GetAssociation(assocName)
	if assoc == nil {
		return `{"error":"association not found"}`
	}
	for i, attr := range assoc.Attributes {
		if attr.Code == oldCode {
			assoc.Attributes[i].Code = newCode
			assoc.Attributes[i].Name = newCode
			break
		}
	}
	return a.GetAssociations()
}

// AddAttribute adds an attribute to an entity
func (a *App) AddAttribute(entityName, code, attrType, sizeStr string, isID bool) string {
	entity := a.model.MCD.GetEntity(entityName)
	if entity == nil {
		return `{"error":"entity not found"}`
	}
	code = strings.ToLower(code)
	if code == "" {
		return `{"error":"code cannot be empty"}`
	}
	if a.model.MCD.AttributeInUse(code) {
		return `{"error":"attribute '` + code + `' already exists"}`
	}
	size := 0
	if s, err := strconv.Atoi(sizeStr); err == nil {
		size = s
	}
	attr := model.Attribute{
		Code:         code,
		Name:         code,
		Type:         attrType,
		Size:         size,
		IsIdentifier: isID,
	}
	entity.AddAttribute(attr)
	_ = a.model.MCD.AddToDictionary(attr)
	a.dirty = true
	return a.GetEntities()
}

// AddAssociationAttribute adds an attribute to an association
func (a *App) AddAssociationAttribute(assocName, code, attrType, sizeStr string) string {
	assoc := a.model.MCD.GetAssociation(assocName)
	if assoc == nil {
		return `{"error":"association not found"}`
	}
	code = strings.ToLower(code)
	if code == "" {
		return `{"error":"code cannot be empty"}`
	}
	if a.model.MCD.AttributeInUse(code) {
		return `{"error":"attribute '` + code + `' already exists"}`
	}
	size := 0
	if s, err := strconv.Atoi(sizeStr); err == nil {
		size = s
	}
	attr := model.Attribute{
		Code: code,
		Name: code,
		Type: attrType,
		Size: size,
	}
	assoc.AddAttribute(attr)
	_ = a.model.MCD.AddToDictionary(attr)
	return a.GetAssociations()
}

// DeleteAssociationAttribute removes an attribute from an association
func (a *App) DeleteAssociationAttribute(assocName, code string) string {
	assoc := a.model.MCD.GetAssociation(assocName)
	if assoc == nil {
		return `{"error":"association not found"}`
	}
	var remaining []model.Attribute
	for _, attr := range assoc.Attributes {
		if attr.Code != code {
			remaining = append(remaining, attr)
		}
	}
	assoc.Attributes = remaining
	// Remove the attribute from the dictionary if it is no longer used anywhere
	a.model.MCD.RemoveFromDictionaryIfUnused(code)
	return a.GetAssociations()
}

// DeleteAttribute removes an attribute from an entity
func (a *App) DeleteAttribute(entityName, code string) string {
	entity := a.model.MCD.GetEntity(entityName)
	if entity == nil {
		return `{"error":"entity not found"}`
	}
	var remaining []model.Attribute
	for _, attr := range entity.Attributes {
		if attr.Code != code {
			remaining = append(remaining, attr)
		}
	}
	entity.Attributes = remaining
	// Rebuild identifiers
	entity.Identifiers = nil
	for _, attr := range entity.Attributes {
		if attr.IsIdentifier {
			entity.Identifiers = append(entity.Identifiers, attr.Code)
		}
	}
	// Remove the attribute from the dictionary if it is no longer used anywhere
	a.model.MCD.RemoveFromDictionaryIfUnused(code)
	a.dirty = true
	return a.GetEntities()
}

// AddAssociation adds a new association
func (a *App) AddAssociation(name string) string {
	assoc := model.NewAssociation(name, 0, 0)
	if err := a.model.MCD.AddAssociation(assoc); err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	return a.GetAssociations()
}

// DeleteAssociation deletes an association
func (a *App) DeleteAssociation(name string) string {
	// Remember the association's attributes to clean up the dictionary afterwards
	var removedCodes []string
	var remaining []*model.Association
	for _, as := range a.model.MCD.Associations {
		if as.Name != name {
			remaining = append(remaining, as)
		} else {
			for _, attr := range as.Attributes {
				removedCodes = append(removedCodes, attr.Code)
			}
		}
	}
	a.model.MCD.Associations = remaining
	// Also remove links
	var linksRemaining []*model.Link
	for _, l := range a.model.MCD.Links {
		if l.AssociationName != name {
			linksRemaining = append(linksRemaining, l)
		}
	}
	a.model.MCD.Links = linksRemaining

	// Remove the association's attributes from the dictionary if no longer used anywhere
	for _, code := range removedCodes {
		a.model.MCD.RemoveFromDictionaryIfUnused(code)
	}
	return a.GetAssociations()
}

// AddLink creates a link between entity and association
func (a *App) AddLink(entityName, assocName, cardMin, cardMax string) string {
	l := model.NewLink(entityName, assocName, cardMin, cardMax)
	if err := a.model.MCD.AddLink(l); err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	return a.GetLinks()
}

// DeleteLink removes a link
func (a *App) DeleteLink(entityName, assocName string) string {
	var remaining []*model.Link
	for _, l := range a.model.MCD.Links {
		if l.EntityName != entityName || l.AssociationName != assocName {
			remaining = append(remaining, l)
		}
	}
	a.model.MCD.Links = remaining
	return a.GetLinks()
}

// GenerateSQL generates SQL from the current model
func (a *App) GenerateSQL(syntax string) string {
	mpd, err := transformer.TransformMCDToMPD(a.model.MCD)
	if err != nil {
		return "-- Error: " + err.Error()
	}
	a.model.MPD = mpd
	return sqlgen.GenerateSQL(mpd, syntax)
}

// GetSchemaData returns all data needed for the schema visualization
func (a *App) GetSchemaData() string {
	type SchemaData struct {
		Entities     []EntityDTO      `json:"entities"`
		Associations []AssociationDTO `json:"associations"`
		Links        []LinkDTO        `json:"links"`
	}

	data := SchemaData{}

	// Parse entities JSON
	var entities []EntityDTO
	json.Unmarshal([]byte(a.GetEntities()), &entities)
	data.Entities = entities

	var assocs []AssociationDTO
	json.Unmarshal([]byte(a.GetAssociations()), &assocs)
	data.Associations = assocs

	var links []LinkDTO
	json.Unmarshal([]byte(a.GetLinks()), &links)
	data.Links = links

	result, _ := json.Marshal(data)
	return string(result)
}

// ClearModel resets the entire model
func (a *App) ClearModel() string {
	a.model.MCD = model.NewMCDModel()
	a.model.MPD = nil
	return `{"status":"cleared"}`
}

// ImportASIFile opens a file dialog and imports a .asi file
func (a *App) ImportASIFile() string {
	file, err := openFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Importer un fichier .asi",
		Filters: []runtime.FileFilter{
			{DisplayName: "Fichiers AnalyseSI (*.asi)", Pattern: "*.asi"},
			{DisplayName: "Tous les fichiers", Pattern: "*"},
		},
	})
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	if file == "" {
		return `{"cancelled":true}`
	}

	mcd, err := asioutil.ImportASIFromFile(file)
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}

	a.model.MCD = mcd
	a.model.MPD = nil
	return `{"status":"imported","path":"` + file + `"}`
}

// ExportASIFile opens a file dialog and exports the current model as .asi
func (a *App) ExportASIFile() string {
	file, err := saveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Exporter le modèle",
		DefaultFilename: "mon_modele.asi",
		Filters: []runtime.FileFilter{
			{DisplayName: "Fichiers AnalyseSI (*.asi)", Pattern: "*.asi"},
		},
	})
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	if file == "" {
		return `{"cancelled":true}`
	}

	if err := asioutil.ExportASIToFile(a.model.MCD, file); err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	a.dirty = false
	return `{"status":"exported","path":"` + file + `"}`
}

// ImportFile detects the file format and imports it (.asi / .sql / .db)
func (a *App) ImportFile() string {
	file, err := openFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Importer un fichier",
		Filters: []runtime.FileFilter{
			{DisplayName: "Tous les formats supportés", Pattern: "*.asi;*.sql;*.db;*.sqlite;*.sqlite3"},
			{DisplayName: "Fichiers AnalyseSI (*.asi)", Pattern: "*.asi"},
			{DisplayName: "Scripts SQL (*.sql)", Pattern: "*.sql"},
			{DisplayName: "Bases SQLite (*.db;*.sqlite;*.sqlite3)", Pattern: "*.db;*.sqlite;*.sqlite3"},
			{DisplayName: "Tous les fichiers", Pattern: "*"},
		},
	})
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	if file == "" {
		return `{"cancelled":true}`
	}

	// Detect file type by extension
	lower := strings.ToLower(file)
	switch {
	case strings.HasSuffix(lower, ".asi"):
		mcd, err := asioutil.ImportASIFromFile(file)
		if err != nil {
			return `{"error":"` + err.Error() + `"}`
		}
		a.model.MCD = mcd
		a.model.MPD = nil
		a.dirty = false
		return fmt.Sprintf(`{"status":"imported","format":"asi","entities":%d}`, len(mcd.Entities))

	case strings.HasSuffix(lower, ".sql"):
		content, err := os.ReadFile(file)
		if err != nil {
			return `{"error":"` + err.Error() + `"}`
		}
		tables, err := sqlparser.ParseSQL(string(content))
		if err != nil {
			return `{"error":"` + err.Error() + `"}`
		}
		mcd := sqlparser.TablesToMCDWithHeuristics(tables)
		a.model.MCD = mcd
		a.model.MPD = nil
		a.dirty = false
		return fmt.Sprintf(`{"status":"imported","format":"sql","tables":%d}`, len(tables))

	case strings.HasSuffix(lower, ".db"), strings.HasSuffix(lower, ".sqlite"), strings.HasSuffix(lower, ".sqlite3"):
		mcd, err := sqlitedb.ImportDB(file)
		if err != nil {
			return `{"error":"` + err.Error() + `"}`
		}
		a.model.MCD = mcd
		a.model.MPD = nil
		a.dirty = false
		return fmt.Sprintf(`{"status":"imported","format":"sqlite","tables":%d}`, len(mcd.Entities))

	default:
		return `{"error":"format non supporté. Utilisez .asi, .sql, .db, .sqlite ou .sqlite3"}`
	}
}

// ImportSQLScript opens a file dialog and imports a SQL DDL script
func (a *App) ImportSQLScript() string {
	file, err := openFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Importer un script SQL",
		Filters: []runtime.FileFilter{
			{DisplayName: "Scripts SQL (*.sql)", Pattern: "*.sql"},
			{DisplayName: "Tous les fichiers", Pattern: "*"},
		},
	})
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	if file == "" {
		return `{"cancelled":true}`
	}

	content, err := os.ReadFile(file)
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}

	tables, err := sqlparser.ParseSQL(string(content))
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}

	mcd := sqlparser.TablesToMCDWithHeuristics(tables)
	a.model.MCD = mcd
	a.model.MPD = nil
	a.dirty = false
	return fmt.Sprintf(`{"status":"imported","tables":%d}`, len(tables))
}

// ImportSQLiteDB opens a file dialog and imports a SQLite database file
func (a *App) ImportSQLiteDB() string {
	file, err := openFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Importer une base SQLite",
		Filters: []runtime.FileFilter{
			{DisplayName: "Bases SQLite (*.db *.sqlite *.sqlite3)", Pattern: "*.db;*.sqlite;*.sqlite3"},
			{DisplayName: "Tous les fichiers", Pattern: "*"},
		},
	})
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	if file == "" {
		return `{"cancelled":true}`
	}

	mcd, err := sqlitedb.ImportDB(file)
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}

	a.model.MCD = mcd
	a.model.MPD = nil
	a.dirty = false
	return fmt.Sprintf(`{"status":"imported","tables":%d}`, len(mcd.Entities))
}

// GetVersion returns the current application version label (version + project code)
func (a *App) GetVersion() string {
	return model.VersionLabel()
}
