package sqlparser

import (
	"testing"

	"github.com/brunodabo/analysesi/internal/transformer"
)

func TestParseSQLAlterTableForeignKey(t *testing.T) {
	sql := `CREATE TABLE client (id_client INT PRIMARY KEY);
CREATE TABLE commande (id_commande INT PRIMARY KEY, id_client INT NOT NULL);
ALTER TABLE commande ADD CONSTRAINT FK_commande_id_client FOREIGN KEY (id_client) REFERENCES client (id_client);`

	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(tables))
	}
	commande := tables[1]
	if len(commande.FKs) != 1 {
		t.Fatalf("expected 1 FK from ALTER TABLE, got %d", len(commande.FKs))
	}
	fk := commande.FKs[0]
	if fk.Column != "id_client" || fk.RefTable != "client" || fk.RefColumn != "id_client" {
		t.Errorf("unexpected FK: %+v", fk)
	}
	if !fk.NotNull {
		t.Error("expected FK NotNull (column is NOT NULL)")
	}
}

func TestParseSQLAlterTableForeignKeyWithoutConstraintKeyword(t *testing.T) {
	sql := `CREATE TABLE t1 (id INT PRIMARY KEY);
CREATE TABLE t2 (id INT PRIMARY KEY, ref_id INT);
ALTER TABLE t2 ADD FOREIGN KEY (ref_id) REFERENCES t1 (id);`

	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	if len(tables) != 2 || len(tables[1].FKs) != 1 {
		t.Fatalf("expected 1 FK from ALTER TABLE without CONSTRAINT, got %+v", tables)
	}
	if tables[1].FKs[0].RefTable != "t1" {
		t.Errorf("unexpected FK ref: %+v", tables[1].FKs[0])
	}
}

func TestParseSQLDeduplicatesInlineAndAlterFK(t *testing.T) {
	sql := `CREATE TABLE t1 (id INT PRIMARY KEY);
CREATE TABLE t2 (id INT PRIMARY KEY, ref_id INT,
  FOREIGN KEY (ref_id) REFERENCES t1 (id));
ALTER TABLE t2 ADD CONSTRAINT fk FOREIGN KEY (ref_id) REFERENCES t1 (id);`

	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	if got := len(tables[1].FKs); got != 1 {
		t.Errorf("expected 1 deduplicated FK, got %d", got)
	}
}

// Two distinct FK columns pointing to the same table must yield two
// associations (and two FK constraints after transform), not one merged one.
func TestTablesToMCDMultipleFKsToSameTable(t *testing.T) {
	sql := `CREATE TABLE e1 (id_e1 BIGINT PRIMARY KEY);
CREATE TABLE e2 (id_e2 BIGINT PRIMARY KEY, id_e1 BIGINT NOT NULL, id_e1_a2 BIGINT NOT NULL);
ALTER TABLE e2 ADD CONSTRAINT fk1 FOREIGN KEY (id_e1) REFERENCES e1 (id_e1);
ALTER TABLE e2 ADD CONSTRAINT fk2 FOREIGN KEY (id_e1_a2) REFERENCES e1 (id_e1);`

	tables, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("ParseSQL: %v", err)
	}
	if got := len(tables[1].FKs); got != 2 {
		t.Fatalf("expected 2 FKs on e2, got %d", got)
	}

	mcd := TablesToMCD(tables)
	if got := len(mcd.Associations); got != 2 {
		t.Fatalf("expected 2 associations (one per FK), got %d", got)
	}
	if mcd.GetAssociation("fk_e2_e1") == nil {
		t.Error("expected first association named fk_e2_e1")
	}
	if mcd.GetAssociation("fk_e2_e1_id_e1_a2") == nil {
		t.Error("expected second association named fk_e2_e1_id_e1_a2")
	}

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		t.Fatalf("TransformMCDToMPD: %v", err)
	}
	e2 := mpd.GetTable("e2")
	if e2 == nil {
		t.Fatal("expected table e2")
	}
	count := 0
	for _, ref := range e2.ForeignKeys {
		if ref == "e1" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("expected 2 FKs from e2 to e1 after reverse+transform, got %d (%v)", count, e2.ForeignKeys)
	}
}
