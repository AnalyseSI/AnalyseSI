package transformer

import (
	"fmt"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
)

// Association kinds used by the MCD → MPD transformation.
const (
	assocPorteuse  = "PORTEUSE" // association table (N:N, n-ary, or malformed)
	assocOneToMany = "1:N"      // FK goes into the entity whose max cardinality is 1
	assocOneToOne  = "1:1"      // both sides max 1 → FK on one side, UNIQUE
)

// normalizeType maps legacy/special types to standard SQL types.
func normalizeType(t string) string {
	switch strings.ToUpper(t) {
	case "AUTO_INCREMENT", "INT_AUTO_INCREMENT":
		return "INT"
	case "BIGINT_AUTO_INCREMENT":
		return "BIGINT"
	default:
		return strings.ToUpper(t)
	}
}

// associationType classifies an association for the MCD → MPD transformation.
//
// Merise convention used by AnalyseSI: the
// cardinality stored on a link (cardmin, cardmax) is the number of occurrences
// of the OTHER entity associated with one occurrence of the entity on that link.
// Consequently:
//
//   - max "N" on both links → N:N → association table;
//   - max "N" on one link and "1" on the other → 1:N → the FK belongs to the
//     entity whose own link has max "1" (it references the entity on the N side);
//   - max "1" on both links → 1:1 → FK on one of the two sides, UNIQUE;
//   - more than two links (n-ary) or a single link → association table.
func associationType(links []*model.Link) string {
	if len(links) != 2 {
		return assocPorteuse
	}

	nCount := 0
	for _, l := range links {
		if l.CardMax == "N" {
			nCount++
		}
	}
	switch nCount {
	case 2:
		return assocPorteuse
	case 1:
		return assocOneToMany
	default:
		return assocOneToOne
	}
}

// columnExists checks if a table already has a column with the given name.
func columnExists(tbl *model.Table, name string) bool {
	for _, c := range tbl.Columns {
		if c.Name == name {
			return true
		}
	}
	return false
}

// uniqueColumnName returns base if it is free in the table, otherwise
// base_suffix, base_suffix_2, … until a free name is found.
func uniqueColumnName(tbl *model.Table, base, suffix string) string {
	name := base
	if !columnExists(tbl, name) {
		return name
	}
	name = base + "_" + suffix
	for i := 2; columnExists(tbl, name); i++ {
		name = fmt.Sprintf("%s_%s_%d", base, suffix, i)
	}
	return name
}

// entityPrimaryKey returns the identifier attribute used when another table
// references the entity. It uses Entity.Identifiers (and the IsIdentifier flag)
// before falling back to the first attribute for models without an identifier.
func entityPrimaryKey(entity *model.Entity) (model.Attribute, bool) {
	if entity == nil || len(entity.Attributes) == 0 {
		return model.Attribute{}, false
	}
	for _, code := range entity.Identifiers {
		for _, a := range entity.Attributes {
			if a.Code == code {
				return a, true
			}
		}
	}
	for _, a := range entity.Attributes {
		if a.IsIdentifier {
			return a, true
		}
	}
	return entity.Attributes[0], true
}

// hasForeignKeyConstraint reports whether a column already carries a foreign
// key constraint in the table being built.
func hasForeignKeyConstraint(tbl *model.Table, colName string) bool {
	if tbl == nil {
		return false
	}
	_, ok := tbl.ForeignKeys[colName]
	return ok
}

// addAssociationAttributes copies the attributes carried by an association
// into the table that already represents the association (folding for 1:N and
// 1:1, or the association table for N:N / n-ary).
func addAssociationAttributes(tbl *model.Table, assoc *model.Association) {
	for _, attr := range assoc.Attributes {
		if columnExists(tbl, attr.Code) {
			continue
		}
		tbl.AddColumn(model.Column{
			Name: attr.Code,
			Type: normalizeType(attr.Type),
			Size: attr.Size,
		})
	}
}

// chooseOneToOneHost picks the side that carries the FK in a 1:1 association.
// The mandatory side (cardmin "1") is preferred so that the FK can be NOT NULL;
// when both sides (or neither) are mandatory, the second link is used to keep
// the result deterministic.
func chooseOneToOneHost(links []*model.Link) *model.Link {
	mandatory := 0
	var preferred *model.Link
	for _, l := range links {
		if l.CardMin == "1" {
			mandatory++
			preferred = l
		}
	}
	if mandatory == 1 {
		return preferred
	}
	return links[1]
}

// TransformMCDToMPD converts a conceptual data model (MCD) to a physical data model (MPD).
func TransformMCDToMPD(mcd *model.MCDModel) (*model.MPDModel, error) {
	mpd := model.NewMPDModel()

	// Index entities, links and tables once to avoid repeated linear scans.
	entities := make(map[string]*model.Entity, len(mcd.Entities))
	for _, entity := range mcd.Entities {
		entities[entity.Name] = entity
	}
	linksByAssoc := make(map[string][]*model.Link, len(mcd.Associations))
	for _, l := range mcd.Links {
		linksByAssoc[l.AssociationName] = append(linksByAssoc[l.AssociationName], l)
	}
	tables := make(map[string]*model.Table, len(mcd.Entities))

	// Phase 1: Create tables from entities
	for _, entity := range mcd.Entities {
		tbl := model.NewTable(strings.ToLower(entity.Name))
		tbl.X = entity.X
		tbl.Y = entity.Y

		for _, attr := range entity.Attributes {
			col := model.Column{
				Name:       attr.Code,
				Type:       normalizeType(attr.Type),
				Size:       attr.Size,
				PrimaryKey: attr.IsIdentifier,
				NotNull:    attr.IsIdentifier,
			}
			tbl.AddColumn(col)
		}

		if err := mpd.AddTable(tbl); err != nil {
			return nil, fmt.Errorf("adding table %s: %w", tbl.Name, err)
		}
		tables[tbl.Name] = tbl
	}

	// Phase 2: Process associations
	for _, assoc := range mcd.Associations {
		links := linksByAssoc[assoc.Name]
		assocType := associationType(links)

		switch assocType {

		case assocPorteuse:
			tableName := strings.ToLower(assoc.Name)
			tbl, exists := tables[tableName]
			isNew := !exists
			if isNew {
				tbl = model.NewTable(tableName)
				tbl.X = assoc.X
				tbl.Y = assoc.Y
			}

			for _, l := range links {
				entity := entities[l.EntityName]
				if entity == nil {
					continue
				}
				pkAttr, ok := entityPrimaryKey(entity)
				if !ok {
					continue
				}

				colName := pkAttr.Code
				if isNew || !columnExists(tbl, colName) {
					colName = uniqueColumnName(tbl, colName, strings.ToLower(assoc.Name))
				}

				if !columnExists(tbl, colName) {
					tbl.AddColumn(model.Column{
						Name:       colName,
						Type:       normalizeType(pkAttr.Type),
						Size:       pkAttr.Size,
						PrimaryKey: true,
						NotNull:    true,
					})
				}
				tbl.AddForeignKey(colName, strings.ToLower(entity.Name))
			}

			addAssociationAttributes(tbl, assoc)

			if isNew {
				if err := mpd.AddTable(tbl); err != nil {
					return nil, fmt.Errorf("adding porteuse table %s: %w", tbl.Name, err)
				}
				tables[tableName] = tbl
			}

		case assocOneToMany:
			var nLink, oneLink *model.Link
			for _, l := range links {
				if l.CardMax == "N" {
					nLink = l
				} else {
					oneLink = l
				}
			}
			if nLink == nil || oneLink == nil {
				continue
			}
			nEntity := entities[nLink.EntityName]
			oneEntity := entities[oneLink.EntityName]
			if nEntity == nil || oneEntity == nil {
				continue
			}
			pkAttr, ok := entityPrimaryKey(nEntity)
			if !ok {
				continue
			}
			tbl := tables[strings.ToLower(oneEntity.Name)]
			if tbl == nil {
				continue
			}

			// The FK lives in the entity whose own link has max "1" and
			// references the identifier of the entity on the N side. It is
			// NOT NULL when that side's cardmin is "1" (test-002, test-009).
			notNull := oneLink.CardMin == "1"
			fkColName := pkAttr.Code
			reuse := false
			if assoc.FKColumn != "" && columnExists(tbl, assoc.FKColumn) {
				// Reverse engineering: the SQL import produced an existing FK
				// attribute (possibly renamed for uniqueness). Reuse it instead
				// of adding a duplicate column.
				fkColName = assoc.FKColumn
				reuse = true
			} else {
				reuse = columnExists(tbl, fkColName) && !hasForeignKeyConstraint(tbl, fkColName)
				if columnExists(tbl, fkColName) && !reuse {
					fkColName = uniqueColumnName(tbl, fkColName, strings.ToLower(assoc.Name))
				}
			}
			if reuse {
				// SQL reverse engineering keeps the FK column as an entity
				// attribute: reuse it instead of adding a duplicate column.
				for i := range tbl.Columns {
					if tbl.Columns[i].Name == fkColName && notNull {
						tbl.Columns[i].NotNull = true
					}
				}
			} else {
				tbl.AddColumn(model.Column{
					Name:    fkColName,
					Type:    normalizeType(pkAttr.Type),
					Size:    pkAttr.Size,
					NotNull: notNull,
				})
			}
			tbl.AddForeignKey(fkColName, strings.ToLower(nEntity.Name))

			// In Merise, a 1:N association with attributes is folded into the
			// entity on the "1" side (each of its occurrences is linked to a
			// single association occurrence): the attributes join the FK.
			addAssociationAttributes(tbl, assoc)

		case assocOneToOne:
			if len(links) != 2 {
				continue
			}
			hostLink := chooseOneToOneHost(links)
			otherLink := links[0]
			if hostLink == links[0] {
				otherLink = links[1]
			}
			hostEntity := entities[hostLink.EntityName]
			otherEntity := entities[otherLink.EntityName]
			if hostEntity == nil || otherEntity == nil {
				continue
			}
			pkAttr, ok := entityPrimaryKey(otherEntity)
			if !ok {
				continue
			}
			tbl := tables[strings.ToLower(hostEntity.Name)]
			if tbl == nil {
				continue
			}

			// A single FK is added to one side (not both). UNIQUE enforces the
			// 1:1 constraint; NOT NULL follows the host side's cardmin.
			// The FK column takes the referenced PK name (FOREIGN KEY (X)
			// REFERENCES Y (X)); a collision adds the association name suffix.
			fkColName := uniqueColumnName(tbl, pkAttr.Code, strings.ToLower(assoc.Name))
			tbl.AddColumn(model.Column{
				Name:    fkColName,
				Type:    normalizeType(pkAttr.Type),
				Size:    pkAttr.Size,
				NotNull: hostLink.CardMin == "1",
				Unique:  true,
			})
			tbl.AddForeignKey(fkColName, strings.ToLower(otherEntity.Name))

			addAssociationAttributes(tbl, assoc)
		}
	}

	return mpd, nil
}
