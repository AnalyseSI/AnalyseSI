package sqlparser

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
)

// parsedColumn holds a column extracted from a CREATE TABLE statement.
type parsedColumn struct {
	Name       string
	Type       string
	Size       int
	NotNull    bool
	PrimaryKey bool
	AutoInc    bool
}

// parsedFK holds a foreign key extracted from a CREATE TABLE.
type parsedFK struct {
	Column    string
	RefTable  string
	RefColumn string
	NotNull   bool
}

// ParsedTable holds one table extracted from SQL DDL.
type ParsedTable struct {
	Name    string
	Columns []parsedColumn
	PKs     []string // composite PK columns
	FKs     []parsedFK
}

// regex patterns for SQL DDL parsing
var (
	reCreateTable = regexp.MustCompile(`(?is)\s*CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(?:` + "`" + `)?(\w+)(?:` + "`" + `)?\s*\(`)

	reTableEnd = regexp.MustCompile(`\)\s*[^;]*;`)

	reColumnDef = regexp.MustCompile(`(?is)^\s*(?:` + "`" + `)?(\w+)(?:` + "`" + `)?\s+(VARCHAR2|VARCHAR|NVARCHAR2|NVARCHAR|BINARY_DOUBLE|BINARY_FLOAT|MEDIUMTEXT|LONGTEXT|MEDIUMINT|DATETIME|TIMESTAMP|BIGSERIAL|BIGINT|SMALLINT|TINYINT|INTEGER|INT|CLOB|NCLOB|BFILE|NUMBER|NUMERIC|DECIMAL|FLOAT|DOUBLE|REAL|BOOLEAN|BOOL|BLOB|SERIAL|CHAR|TEXT|DATE|ENUM|SET|XMLTYPE|LONG)(?:\((\d+)(?:\s*,\s*\d+)?\))?\s*(.*)$`)

	rePrimaryKey = regexp.MustCompile(`(?i)PRIMARY\s+KEY\s*\(([^)]+)\)`)

	reForeignKey = regexp.MustCompile(`(?i)FOREIGN\s+KEY\s*\(([^)]+)\)\s*REFERENCES\s+(?:` + "`" + `)?(\w+)(?:` + "`" + `)?\s*\(([^)]+)\)`)

	// reAlterForeignKey matches foreign keys declared separately from the
	// CREATE TABLE body, as emitted by sqlgen for MySQL/PostgreSQL/OracleDB:
	// ALTER TABLE t ADD [CONSTRAINT name] FOREIGN KEY (col) REFERENCES ref (pk);
	reAlterForeignKey = regexp.MustCompile(`(?i)ALTER\s+TABLE\s+(?:` + "`" + `)?(\w+)(?:` + "`" + `)?\s+ADD\s+(?:CONSTRAINT\s+(?:` + "`" + `)?\w+(?:` + "`" + `)?\s+)?FOREIGN\s+KEY\s*\(([^)]+)\)\s*REFERENCES\s+(?:` + "`" + `)?(\w+)(?:` + "`" + `)?\s*\(([^)]+)\)`)

	reSkipLine  = regexp.MustCompile(`(?i)^\s*(?:PRIMARY\s+KEY|FOREIGN\s+KEY|CONSTRAINT|INDEX|UNIQUE|KEY|CHECK|UNIQUE\s+KEY|USING)`)
	reNotNull   = regexp.MustCompile(`(?i)NOT\s+NULL`)
	reAutoInc   = regexp.MustCompile(`(?i)AUTO_INCREMENT|AUTOINCREMENT|GENERATED\s+BY\s+DEFAULT`)
	reInlinePK  = regexp.MustCompile(`(?i)PRIMARY\s+KEY`)
	reSerial    = regexp.MustCompile(`(?i)^(SERIAL|BIGSERIAL)$`)
	reDropTable = regexp.MustCompile(`(?i)^\s*DROP\s+TABLE`)
)

// splitTopLevel splits by comma but only at the top level (not inside parentheses).
func splitTopLevel(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

// parseAlterForeignKeys collects foreign keys declared with
// ALTER TABLE <table> ADD [CONSTRAINT ...] FOREIGN KEY (...) REFERENCES ...
// statements, keyed by the (lowercased) source table name.
func parseAlterForeignKeys(input string) map[string][]parsedFK {
	result := make(map[string][]parsedFK)
	for _, m := range reAlterForeignKey.FindAllStringSubmatch(input, -1) {
		table := strings.ToLower(strings.TrimSpace(m[1]))
		col := strings.TrimSpace(m[2])
		refTable := strings.ToLower(strings.TrimSpace(m[3]))
		refCol := strings.TrimSpace(m[4])
		result[table] = append(result[table], parsedFK{
			Column:    col,
			RefTable:  refTable,
			RefColumn: refCol,
		})
	}
	return result
}

// appendUniqueFK appends fk to fks unless an equivalent FK is already present.
func appendUniqueFK(fks []parsedFK, fk parsedFK) []parsedFK {
	for _, existing := range fks {
		if strings.EqualFold(existing.Column, fk.Column) && existing.RefTable == fk.RefTable {
			return fks
		}
	}
	return append(fks, fk)
}

// ParseSQL parses a SQL DDL script and returns the parsed tables.
func ParseSQL(input string) ([]ParsedTable, error) {
	alterFKs := parseAlterForeignKeys(input)

	// Remove comment lines and DROP TABLE statements
	lines := strings.Split(input, "\n")
	var cleanLines []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if reDropTable.MatchString(trimmed) {
			continue
		}
		cleanLines = append(cleanLines, line)
	}
	cleanInput := strings.Join(cleanLines, "\n")

	// Find all CREATE TABLE blocks
	var tables []ParsedTable

	// Manual parsing: find CREATE TABLE, then count parens to get the body
	for {
		loc := reCreateTable.FindStringSubmatchIndex(cleanInput)
		if loc == nil {
			break
		}
		tableName := strings.ToLower(cleanInput[loc[2]:loc[3]])

		// The body starts after the first '('
		bodyStart := loc[1] - 1 // position of the '(' after CREATE TABLE name
		if bodyStart < 0 || bodyStart >= len(cleanInput) || cleanInput[bodyStart] != '(' {
			break
		}

		// Count parentheses to find the matching ')'
		depth := 1
		i := bodyStart + 1
		for i < len(cleanInput) && depth > 0 {
			switch cleanInput[i] {
			case '(':
				depth++
			case ')':
				depth--
			}
			i++
		}
		if depth != 0 {
			break // malformed
		}
		body := cleanInput[bodyStart+1 : i-1]

		// Move past this table definition
		endLoc := reTableEnd.FindStringIndex(cleanInput[i-1:])
		if endLoc != nil {
			cleanInput = cleanInput[i-1+endLoc[1]:]
		} else {
			cleanInput = cleanInput[i:]
		}

		tbl := ParsedTable{Name: tableName}

		// Extract inline PRIMARY KEY clause
		pkMatch := rePrimaryKey.FindStringSubmatch(body)
		if pkMatch != nil {
			pkCols := strings.Split(pkMatch[1], ",")
			for _, c := range pkCols {
				tbl.PKs = append(tbl.PKs, strings.TrimSpace(c))
			}
		}

		// Extract FOREIGN KEY constraints
		fkMatches := reForeignKey.FindAllStringSubmatch(body, -1)
		for _, fk := range fkMatches {
			fkCol := strings.TrimSpace(fk[1])
			refTable := strings.ToLower(strings.TrimSpace(fk[2]))
			refCol := strings.TrimSpace(fk[3])
			tbl.FKs = appendUniqueFK(tbl.FKs, parsedFK{
				Column:    fkCol,
				RefTable:  refTable,
				RefColumn: refCol,
			})
		}
		// Foreign keys declared via separate ALTER TABLE statements
		for _, fk := range alterFKs[tableName] {
			tbl.FKs = appendUniqueFK(tbl.FKs, fk)
		}

		// Extract columns using top-level split + regex
		parts := splitTopLevel(body)
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" || reSkipLine.MatchString(part) {
				continue
			}

			cm := reColumnDef.FindStringSubmatch(part)
			if cm == nil {
				continue
			}

			colName := strings.TrimSpace(cm[1])
			colType := strings.ToUpper(strings.TrimSpace(cm[2]))
			colSize := 0
			if cm[3] != "" {
				fmt.Sscanf(cm[3], "%d", &colSize)
			}
			constraints := strings.ToUpper(cm[4])

			col := parsedColumn{
				Name: colName,
				Type: colType,
				Size: colSize,
			}

			// Normalize type
			if reSerial.MatchString(colType) {
				col.AutoInc = true
			}

			// Check constraints
			if reNotNull.MatchString(constraints) {
				col.NotNull = true
			}
			if reAutoInc.MatchString(constraints) {
				col.AutoInc = true
			}
			if reInlinePK.MatchString(constraints) {
				col.PrimaryKey = true
			}

			// Check if this column is in the primary key list
			for _, pk := range tbl.PKs {
				if pk == colName {
					col.PrimaryKey = true
					col.NotNull = true
					break
				}
			}

			tbl.Columns = append(tbl.Columns, col)
		}

		// Link each declared FK to the nullability of its column.
		for i := range tbl.FKs {
			for _, c := range tbl.Columns {
				if strings.EqualFold(c.Name, tbl.FKs[i].Column) {
					tbl.FKs[i].NotNull = c.NotNull
					break
				}
			}
		}

		tables = append(tables, tbl)
	}

	if len(tables) == 0 {
		return nil, fmt.Errorf("no CREATE TABLE statements found")
	}

	return tables, nil
}

// TablesToMCD converts parsed SQL tables into an MCD model.
// Each table becomes an entity, columns become attributes.
// Foreign keys become associations (declared FKs only).
func TablesToMCD(tables []ParsedTable) *model.MCDModel {
	return tablesToMCD(tables, false)
}

// TablesToMCDWithHeuristics is like TablesToMCD but also detects
// implicit foreign keys by naming convention ({table}_id, {table}_{pk}).
func TablesToMCDWithHeuristics(tables []ParsedTable) *model.MCDModel {
	return tablesToMCD(tables, true)
}

func tablesToMCD(tables []ParsedTable, withHeuristics bool) *model.MCDModel {
	mcd := model.NewMCDModel()

	// Ignore duplicate table definitions (same name, case-insensitive).
	unique := make([]ParsedTable, 0, len(tables))
	seenTables := make(map[string]bool)
	for _, t := range tables {
		key := strings.ToLower(t.Name)
		if seenTables[key] {
			continue
		}
		seenTables[key] = true
		unique = append(unique, t)
	}

	usedCodes := make(map[string]bool)
	renames := make(map[string]map[string]string) // table -> old lower code -> new code

	// Phase 1: Create entities
	for _, t := range unique {
		ent := model.NewEntity(strings.ToUpper(t.Name), 0, 0)
		tableRenames := make(map[string]string)

		for _, c := range t.Columns {
			sqlType := strings.ToUpper(c.Type)
			if c.AutoInc {
				switch sqlType {
				case "BIGINT", "BIGSERIAL":
					sqlType = "BIGINT"
				default:
					sqlType = "INT"
				}
			}
			// Attribute codes must be unique across the model: when a column
			// code is already used, suffix it with the table (entity) name.
			code := model.UniqueAttributeCode(usedCodes, c.Name, t.Name)
			if code != c.Name {
				tableRenames[strings.ToLower(c.Name)] = code
			}
			usedCodes[strings.ToLower(code)] = true
			attr := model.Attribute{
				Code:         code,
				Name:         code,
				Type:         sqlType,
				Size:         c.Size,
				IsIdentifier: c.PrimaryKey,
			}
			ent.AddAttribute(attr)
			_ = mcd.AddToDictionary(attr)
		}
		if len(tableRenames) > 0 {
			renames[strings.ToLower(t.Name)] = tableRenames
		}
		_ = mcd.AddEntity(ent)
	}

	// Phase 2: Create associations from declared FKs
	for _, t := range unique {
		createAssociationsForFKs(mcd, t.Name, remapFks(t.FKs, renames[strings.ToLower(t.Name)]))
	}

	// Phase 3: Optional heuristic detection (schema index built once).
	if withHeuristics {
		idx := newSchemaIndex(unique)
		for _, t := range unique {
			implicitFKs := idx.detect(t)
			if len(implicitFKs) > 0 {
				createAssociationsForFKs(mcd, t.Name, remapFks(implicitFKs, renames[strings.ToLower(t.Name)]))
			}
		}
	}

	return mcd
}

// remapFks replaces FK column names that were renamed during import.
func remapFks(fks []parsedFK, renames map[string]string) []parsedFK {
	if len(renames) == 0 {
		return fks
	}
	out := make([]parsedFK, len(fks))
	for i, fk := range fks {
		if newCode, ok := renames[strings.ToLower(fk.Column)]; ok {
			fk.Column = newCode
		}
		out[i] = fk
	}
	return out
}

func createAssociationsForFKs(mcd *model.MCDModel, srcTable string, fks []parsedFK) {
	for _, fk := range fks {
		srcEntity := mcd.GetEntity(strings.ToUpper(srcTable))
		if srcEntity == nil || mcd.GetEntity(strings.ToUpper(fk.RefTable)) == nil {
			continue
		}
		// Mark the FK column kept in the entity attributes by the reverse
		// engineering, so the transformer can reuse it instead of adding a
		// duplicate column when generating the MPD again. An already marked
		// column means this FK was processed before (duplicate definition).
		alreadyProcessed := false
		for i := range srcEntity.Attributes {
			if strings.EqualFold(srcEntity.Attributes[i].Code, fk.Column) {
				if srcEntity.Attributes[i].IsForeignKey {
					alreadyProcessed = true
				}
				srcEntity.Attributes[i].IsForeignKey = true
			}
		}
		if alreadyProcessed {
			continue
		}

		// One association per FK column. The first FK to a given referenced
		// table keeps the historical name fk_<src>_<ref>; additional FKs to the
		// same table get the column name as suffix to stay unique.
		assocName := fmt.Sprintf("fk_%s_%s", srcTable, fk.RefTable)
		if mcd.GetAssociation(assocName) != nil {
			base := fmt.Sprintf("fk_%s_%s_%s", srcTable, fk.RefTable, strings.ToLower(fk.Column))
			assocName = base
			for i := 2; mcd.GetAssociation(assocName) != nil; i++ {
				assocName = fmt.Sprintf("%s_%d", base, i)
			}
		}

		// Merise: the table that holds the foreign key is the "1" side
		// (COMMANDE (1,1) — passer — CLIENT (0,N)); the referenced table is the
		// "N" side. The min cardinality of the FK side follows the FK column's
		// NOT NULL constraint.
		srcMin := "0"
		if fk.NotNull {
			srcMin = "1"
		}

		assoc := model.NewAssociation(assocName, 0, 0)
		assoc.FKColumn = fk.Column
		_ = mcd.AddAssociation(assoc)
		_ = mcd.AddLink(model.NewLink(strings.ToUpper(srcTable), assocName, srcMin, "1"))
		_ = mcd.AddLink(model.NewLink(strings.ToUpper(fk.RefTable), assocName, "0", "N"))
	}
}

// schemaIndex holds table names and primary keys precomputed once so that
// heuristic FK detection does not rebuild them for every table.
type schemaIndex struct {
	tableNames map[string]bool
	tablePKs   map[string][]string
	tableOrder []string // lowercased table names, in declaration order
}

func newSchemaIndex(tables []ParsedTable) *schemaIndex {
	idx := &schemaIndex{
		tableNames: make(map[string]bool, len(tables)),
		tablePKs:   make(map[string][]string, len(tables)),
		tableOrder: make([]string, 0, len(tables)),
	}
	for _, tbl := range tables {
		name := strings.ToLower(tbl.Name)
		idx.tableNames[name] = true
		idx.tableOrder = append(idx.tableOrder, name)
		var pks []string
		for _, c := range tbl.Columns {
			if c.PrimaryKey {
				pks = append(pks, strings.ToLower(c.Name))
			}
		}
		idx.tablePKs[name] = pks
	}
	return idx
}

// detectImplicitFKs finds potential foreign keys by naming convention.
// Patterns: column "{table}_id" or "{table}_{pk}" where {table} exists.
func detectImplicitFKs(t ParsedTable, allTables []ParsedTable) []parsedFK {
	return newSchemaIndex(allTables).detect(t)
}

func (idx *schemaIndex) detect(t ParsedTable) []parsedFK {
	var detected []parsedFK
	seen := make(map[string]bool) // avoid duplicates

	// Columns already declared as FK (inline or ALTER TABLE) are not re-analyzed.
	declaredFK := make(map[string]bool, len(t.FKs))
	for _, fk := range t.FKs {
		declaredFK[strings.ToLower(fk.Column)] = true
	}

	selfLower := strings.ToLower(t.Name)

	for _, col := range t.Columns {
		colLower := strings.ToLower(col.Name)

		// Skip primary key columns and already declared FKs.
		if col.PrimaryKey || declaredFK[colLower] {
			continue
		}

		// Pattern: {table}_id → references {table}.id
		// e.g., client_id → CLIENT(id)
		if strings.HasSuffix(colLower, "_id") {
			potentialTable := strings.TrimSuffix(colLower, "_id")
			if idx.tableNames[potentialTable] && !seen[colLower] {
				refPK := "id"
				if pks, ok := idx.tablePKs[potentialTable]; ok && len(pks) > 0 {
					refPK = pks[0]
				}
				detected = append(detected, parsedFK{Column: col.Name, RefTable: potentialTable, RefColumn: refPK, NotNull: col.NotNull})
				seen[colLower] = true
				continue
			}
		}

		// Pattern: id_{table} → references {table}(id_{table})
		// e.g., id_client → CLIENT(id_client)
		if strings.HasPrefix(colLower, "id_") && !seen[colLower] {
			potentialTable := strings.TrimPrefix(colLower, "id_")
			if potentialTable != selfLower && idx.tableNames[potentialTable] {
				refCol := colLower
				if pks, ok := idx.tablePKs[potentialTable]; ok && len(pks) > 0 {
					refCol = pks[0]
					for _, pk := range pks {
						if pk == colLower {
							refCol = pk
							break
						}
					}
				}
				detected = append(detected, parsedFK{Column: col.Name, RefTable: potentialTable, RefColumn: refCol, NotNull: col.NotNull})
				seen[colLower] = true
				continue
			}
		}

		// Pattern: {table}_{pk} → references {table}({pk})
		// e.g., transfer_id_type_transfert → TYPE_TRANSFERT(id)
		for _, tblLower := range idx.tableOrder {
			if tblLower == selfLower {
				continue // skip self-reference for heuristic
			}
			pks, ok := idx.tablePKs[tblLower]
			if !ok || len(pks) == 0 {
				continue
			}
			for _, pk := range pks {
				// Check if column starts with {table}_{pk}
				prefix := tblLower + "_" + pk
				if strings.HasPrefix(colLower, prefix) && !seen[colLower] {
					detected = append(detected, parsedFK{Column: col.Name, RefTable: tblLower, RefColumn: pk, NotNull: col.NotNull})
					seen[colLower] = true
					break
				}
				// Also check if column ends with _{table} (less common)
				suffix := "_" + tblLower
				if strings.HasSuffix(colLower, suffix) && !seen[colLower] {
					// Check if the prefix part looks like another table or is generic
					// Only apply if the column also contains an _id pattern
					if strings.Contains(colLower, "_id_") || strings.Count(colLower, "_") >= 2 {
						detected = append(detected, parsedFK{Column: col.Name, RefTable: tblLower, RefColumn: pk, NotNull: col.NotNull})
						seen[colLower] = true
						break
					}
				}
			}
		}
	}

	return detected
}
