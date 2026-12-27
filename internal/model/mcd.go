package model

import (
	"fmt"
	"strings"
	"time"
)

// VersionRevision is the letter identifying the iteration of the day.
// Increment it ("a", "b", "c"…) when shipping several versions the same day.
const VersionRevision = "a"

// buildDate is the compilation date (YYYYMMDD), injected at build time by the
// Makefile via -ldflags "-X ...model.buildDate=$(date +%Y%m%d)". When empty
// (go test, or a build without ldflags), today's date is used.
var buildDate = ""

// Version is the application version: "v<YYYYMMDD>-<revision letter>", where
// YYYYMMDD is the compilation date (e.g. "v20261226-a").
var Version = computeVersion(buildDate)

// ProjectCode identifies the project iteration, displayed next to the version.
const ProjectCode = "Liliane"

func computeVersion(date string) string {
	if date == "" {
		date = time.Now().Format("20060102")
	}
	return "v" + date + "-" + VersionRevision
}

// VersionLabel returns the version followed by the project code.
func VersionLabel() string {
	return Version + " (" + ProjectCode + ")"
}

// Attribute represents a property/column in the Merise data dictionary.
type Attribute struct {
	Code         string // Unique identifier (e.g., "id_client")
	Name         string // Display name
	Type         string // SQL type (e.g., "INT", "VARCHAR")
	Size         int    // Size/precision (0 if not applicable)
	IsIdentifier bool   // True if this attribute is part of the primary key
	IsForeignKey bool   // True if this is a foreign key
	InUse        bool   // Whether this attribute is used in the MCD
}

// MCDObject is the base type for MCD entities and associations.
type MCDObject struct {
	Name       string
	X, Y       int
	Attributes []Attribute
}

// Entity represents a Merise entity.
type Entity struct {
	MCDObject
	Identifiers []string // Codes of identifier attributes
}

// NewEntity creates a new entity with the given name and position.
func NewEntity(name string, x, y int) *Entity {
	return &Entity{
		MCDObject: MCDObject{
			Name: name,
			X:    x,
			Y:    y,
		},
	}
}

// AddAttribute adds an attribute to the entity.
// If the attribute is marked as identifier, it is also added to Identifiers.
func (e *Entity) AddAttribute(a Attribute) {
	e.Attributes = append(e.Attributes, a)
	if a.IsIdentifier {
		e.Identifiers = append(e.Identifiers, a.Code)
	}
}

// Association represents a Merise association.
type Association struct {
	MCDObject
	// FKColumn is the existing foreign-key column code carried by this
	// association when it was reverse-engineered from SQL. Empty for
	// associations created in the MCD.
	FKColumn string
}

// NewAssociation creates a new association with the given name and position.
func NewAssociation(name string, x, y int) *Association {
	return &Association{
		MCDObject: MCDObject{
			Name: name,
			X:    x,
			Y:    y,
		},
	}
}

// AddAttribute adds an attribute to the association.
func (a *Association) AddAttribute(attr Attribute) {
	a.Attributes = append(a.Attributes, attr)
}

// Link represents a relationship between an entity and an association.
type Link struct {
	EntityName      string
	AssociationName string
	CardMin         string // "0" or "1"
	CardMax         string // "1" or "N"
}

// NewLink creates a new link with the given cardinalities.
func NewLink(entityName, assocName, cardMin, cardMax string) *Link {
	return &Link{
		EntityName:      entityName,
		AssociationName: assocName,
		CardMin:         cardMin,
		CardMax:         cardMax,
	}
}

// MCDModel represents the full Conceptual Data Model (MCD).
type MCDModel struct {
	Entities     []*Entity
	Associations []*Association
	Links        []*Link
	Dictionary   []Attribute
}

// NewMCDModel creates a new empty MCDModel.
func NewMCDModel() *MCDModel {
	return &MCDModel{}
}

// AddEntity adds an entity to the model. Returns an error if a duplicate name exists.
func (m *MCDModel) AddEntity(e *Entity) error {
	if m.GetEntity(e.Name) != nil {
		return fmt.Errorf("entity '%s' already exists", e.Name)
	}
	m.Entities = append(m.Entities, e)
	return nil
}

// GetEntity returns the entity with the given name, or nil if not found.
func (m *MCDModel) GetEntity(name string) *Entity {
	for _, e := range m.Entities {
		if e.Name == name {
			return e
		}
	}
	return nil
}

// AddAssociation adds an association to the model. Returns an error if a duplicate name exists.
func (m *MCDModel) AddAssociation(a *Association) error {
	for _, existing := range m.Associations {
		if existing.Name == a.Name {
			return fmt.Errorf("association '%s' already exists", a.Name)
		}
	}
	m.Associations = append(m.Associations, a)
	return nil
}

// AddLink adds a link after validating the entity and association exist.
func (m *MCDModel) AddLink(l *Link) error {
	if m.GetEntity(l.EntityName) == nil {
		return fmt.Errorf("entity '%s' not found", l.EntityName)
	}
	found := false
	for _, a := range m.Associations {
		if a.Name == l.AssociationName {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("association '%s' not found", l.AssociationName)
	}
	m.Links = append(m.Links, l)
	return nil
}

// AddToDictionary adds an attribute to the data dictionary. Returns an error if the code already exists.
func (m *MCDModel) AddToDictionary(a Attribute) error {
	for _, existing := range m.Dictionary {
		if existing.Code == a.Code {
			return fmt.Errorf("dictionary entry '%s' already exists", a.Code)
		}
	}
	m.Dictionary = append(m.Dictionary, a)
	return nil
}

// RemoveFromDictionaryIfUnused removes an attribute from the data dictionary if it is no
// longer referenced by any entity or association. Entries that are still used elsewhere
// are kept, since the dictionary is a shared catalogue of attribute codes.
func (m *MCDModel) RemoveFromDictionaryIfUnused(code string) {
	if m.attributeInUse(code) {
		return
	}
	for i, d := range m.Dictionary {
		if d.Code == code {
			m.Dictionary = append(m.Dictionary[:i], m.Dictionary[i+1:]...)
			return
		}
	}
}

// RemoveDictionaryEntry removes an attribute from the dictionary and from every
// entity and association that uses it. Identifier lists are rebuilt accordingly.
func (m *MCDModel) RemoveDictionaryEntry(code string) {
	// Remove the attribute from all entities
	for _, e := range m.Entities {
		var remaining []Attribute
		for _, attr := range e.Attributes {
			if attr.Code != code {
				remaining = append(remaining, attr)
			}
		}
		e.Attributes = remaining
		// Rebuild identifiers
		e.Identifiers = nil
		for _, attr := range e.Attributes {
			if attr.IsIdentifier {
				e.Identifiers = append(e.Identifiers, attr.Code)
			}
		}
	}

	// Remove the attribute from all associations
	for _, a := range m.Associations {
		var remaining []Attribute
		for _, attr := range a.Attributes {
			if attr.Code != code {
				remaining = append(remaining, attr)
			}
		}
		a.Attributes = remaining
	}

	// Remove the entry from the dictionary
	for i, d := range m.Dictionary {
		if d.Code == code {
			m.Dictionary = append(m.Dictionary[:i], m.Dictionary[i+1:]...)
			return
		}
	}
}

// attributeInUse reports whether the attribute code is referenced by an entity or association.
func (m *MCDModel) attributeInUse(code string) bool {
	for _, e := range m.Entities {
		for _, a := range e.Attributes {
			if a.Code == code {
				return true
			}
		}
	}
	for _, a := range m.Associations {
		for _, attr := range a.Attributes {
			if attr.Code == code {
				return true
			}
		}
	}
	return false
}

// AttributeInUse reports whether the given attribute code is used by any
// entity or association of the model.
func (m *MCDModel) AttributeInUse(code string) bool {
	return m.attributeInUse(code)
}

// HasDictionaryEntry reports whether the dictionary contains an entry with the
// given code.
func (m *MCDModel) HasDictionaryEntry(code string) bool {
	for _, d := range m.Dictionary {
		if d.Code == code {
			return true
		}
	}
	return false
}

// UniqueAttributeCode returns a code that is not used yet. If code is already
// used (used is keyed by lowercased code), it appends "_" + the owner name
// (lowercased) and, when that is also taken, a numeric suffix.
func UniqueAttributeCode(used map[string]bool, code, owner string) string {
	if !used[strings.ToLower(code)] {
		return code
	}
	base := code + "_" + strings.ToLower(owner)
	candidate := base
	for i := 2; used[strings.ToLower(candidate)]; i++ {
		candidate = fmt.Sprintf("%s_%d", base, i)
	}
	return candidate
}

// GetAssociation returns the association with the given name, or nil if not found.
func (m *MCDModel) GetAssociation(name string) *Association {
	for _, a := range m.Associations {
		if a.Name == name {
			return a
		}
	}
	return nil
}

// GetLinksForEntity returns all links involving the given entity.
func (m *MCDModel) GetLinksForEntity(entityName string) []*Link {
	var result []*Link
	for _, l := range m.Links {
		if l.EntityName == entityName {
			result = append(result, l)
		}
	}
	return result
}

// GetLinksForAssociation returns all links involving the given association.
func (m *MCDModel) GetLinksForAssociation(assocName string) []*Link {
	var result []*Link
	for _, l := range m.Links {
		if l.AssociationName == assocName {
			result = append(result, l)
		}
	}
	return result
}
