package sqlparser

import "testing"

func TestParseSQLMalformedUnbalancedParen(t *testing.T) {
	if _, err := ParseSQL("CREATE TABLE t (id INT, nom VARCHAR(30)"); err == nil {
		t.Fatal("expected error for malformed SQL (unbalanced parenthesis)")
	}
}

func TestParseSQLWithoutTrailingSemicolon(t *testing.T) {
	tables, err := ParseSQL("CREATE TABLE t (id INT PRIMARY KEY)")
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
}

func TestParseSQLUnknownColumnTypeSkipped(t *testing.T) {
	sql := "CREATE TABLE t (\n  id INT PRIMARY KEY,\n  weird GEOMETRY\n);"
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if len(tables[0].Columns) != 1 {
		t.Fatalf("expected unknown type column to be skipped, got %d columns", len(tables[0].Columns))
	}
}

func TestTablesToMCDForeignKeyToMissingTableSkipped(t *testing.T) {
	sql := "CREATE TABLE t (\n  id INT PRIMARY KEY,\n  x INT,\n  FOREIGN KEY (x) REFERENCES ghost(id)\n);"
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	mcd := TablesToMCD(tables)
	if len(mcd.Associations) != 0 {
		t.Errorf("expected no association for missing referenced table, got %d", len(mcd.Associations))
	}
}

func TestTablesToMCDDuplicateTableNameSkipsExistingAssociation(t *testing.T) {
	sql := "CREATE TABLE a (id INT PRIMARY KEY);\n" +
		"CREATE TABLE b (id INT PRIMARY KEY, a_id INT, FOREIGN KEY (a_id) REFERENCES a(id));\n" +
		"CREATE TABLE b (id INT PRIMARY KEY, a_id INT, FOREIGN KEY (a_id) REFERENCES a(id));"
	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	mcd := TablesToMCD(tables)
	if mcd.GetAssociation("fk_b_a") == nil {
		t.Fatalf("expected association fk_b_a, got %d associations", len(mcd.Associations))
	}
	if len(mcd.Associations) != 1 {
		t.Errorf("expected a single fk_b_a association, got %d", len(mcd.Associations))
	}
}

func TestTablesToMCDDuplicateFKAndThirdFKToSameTable(t *testing.T) {
	tables := []ParsedTable{
		{Name: "e1", Columns: []parsedColumn{
			{Name: "id_e1", Type: "INT", PrimaryKey: true},
		}},
		{Name: "e2", Columns: []parsedColumn{
			{Name: "id_e2", Type: "INT", PrimaryKey: true},
			{Name: "id_e1", Type: "INT", NotNull: true},
			{Name: "id_e1_b", Type: "INT", NotNull: true},
			{Name: "id_e1_c", Type: "INT", NotNull: true},
		}, FKs: []parsedFK{
			{Column: "id_e1", RefTable: "e1", RefColumn: "id_e1", NotNull: true},
			{Column: "id_e1", RefTable: "e1", RefColumn: "id_e1", NotNull: true}, // duplicate
			{Column: "id_e1_b", RefTable: "e1", RefColumn: "id_e1", NotNull: true},
			{Column: "id_e1_c", RefTable: "e1", RefColumn: "id_e1", NotNull: true},
		}},
	}
	mcd := TablesToMCD(tables)
	// The duplicate FK is processed only once; the 2nd and 3rd distinct FK columns
	// to the same table get suffixed association names.
	want := []string{"fk_e2_e1", "fk_e2_e1_id_e1_b", "fk_e2_e1_id_e1_c"}
	if len(mcd.Associations) != len(want) {
		t.Fatalf("expected %d associations, got %d", len(want), len(mcd.Associations))
	}
	for _, name := range want {
		if mcd.GetAssociation(name) == nil {
			t.Errorf("expected association %q, got %d associations", name, len(mcd.Associations))
		}
	}
	// A 4th distinct FK column to the same table gets its own association too.
	tables[1].Columns = append(tables[1].Columns, parsedColumn{Name: "id_e1_d", Type: "INT", NotNull: true})
	tables[1].FKs = append(tables[1].FKs, parsedFK{Column: "id_e1_d", RefTable: "e1", RefColumn: "id_e1", NotNull: true})
	tables[1].FKs = append(tables[1].FKs, parsedFK{Column: "id_e1_b", RefTable: "e1", RefColumn: "id_e1", NotNull: true})
	mcd = TablesToMCD(tables)
	if len(mcd.Associations) != 4 {
		t.Errorf("expected 4 associations, got %d", len(mcd.Associations))
	}
}

func TestTablesToMCDWithHeuristicsPrefixTablePK(t *testing.T) {
	tables := []ParsedTable{
		{Name: "client", Columns: []parsedColumn{
			{Name: "id_client", Type: "INT", PrimaryKey: true},
		}},
		{Name: "commande", Columns: []parsedColumn{
			{Name: "id_commande", Type: "INT", PrimaryKey: true},
			{Name: "client_id_client", Type: "INT"},
		}},
	}
	mcd := TablesToMCDWithHeuristics(tables)
	if mcd.GetAssociation("fk_commande_client") == nil {
		t.Errorf("expected heuristic association fk_commande_client, got %d associations", len(mcd.Associations))
	}
}
