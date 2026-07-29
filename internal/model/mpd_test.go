package model_test

import (
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
)

func TestNewTable(t *testing.T) {
	tbl := model.NewTable("client")
	if tbl.Name != "client" {
		t.Errorf("expected name 'client', got '%s'", tbl.Name)
	}
	if len(tbl.Columns) != 0 {
		t.Errorf("expected 0 columns, got %d", len(tbl.Columns))
	}
	if len(tbl.PrimaryKeys) != 0 {
		t.Errorf("expected 0 primary keys, got %d", len(tbl.PrimaryKeys))
	}
}

func TestTableAddColumn(t *testing.T) {
	tbl := model.NewTable("client")
	col := model.Column{
		Name:       "id_client",
		Type:       "INT",
		Size:       0,
		PrimaryKey: true,
		NotNull:    true,
	}
	tbl.AddColumn(col)
	if len(tbl.Columns) != 1 {
		t.Fatalf("expected 1 column, got %d", len(tbl.Columns))
	}
	if tbl.PrimaryKeys[0] != "id_client" {
		t.Errorf("expected PK 'id_client', got '%s'", tbl.PrimaryKeys[0])
	}
}

func TestTableAddForeignKey(t *testing.T) {
	tbl := model.NewTable("employe")
	tbl.AddForeignKey("id_societe", "societe")
	if len(tbl.ForeignKeys) != 1 {
		t.Fatalf("expected 1 FK, got %d", len(tbl.ForeignKeys))
	}
	if tbl.ForeignKeys["id_societe"] != "societe" {
		t.Errorf("expected FK ref 'societe', got '%s'", tbl.ForeignKeys["id_societe"])
	}
}

func TestTableColumnSQLType(t *testing.T) {
	tests := []struct {
		col  model.Column
		want string
	}{
		{model.Column{Name: "id", Type: "INT", Size: 0}, "INT"},
		{model.Column{Name: "nom", Type: "VARCHAR", Size: 30}, "VARCHAR(30)"},
		{model.Column{Name: "description", Type: "TEXT", Size: 0}, "TEXT"},
		{model.Column{Name: "prix", Type: "DECIMAL", Size: 10}, "DECIMAL(10)"},
		{model.Column{Name: "date", Type: "DATE", Size: 0}, "DATE"},
	}

	for _, tt := range tests {
		got := tt.col.SQLType()
		if got != tt.want {
			t.Errorf("Column{Name=%q, Type=%q, Size=%d}.SQLType() = %q, want %q",
				tt.col.Name, tt.col.Type, tt.col.Size, got, tt.want)
		}
	}
}

func TestNewMPDModel(t *testing.T) {
	mpd := model.NewMPDModel()
	if mpd == nil {
		t.Fatal("expected non-nil MPDModel")
	}
	if len(mpd.Tables) != 0 {
		t.Errorf("expected 0 tables, got %d", len(mpd.Tables))
	}
}

func TestMPDModelGetTable(t *testing.T) {
	mpd := model.NewMPDModel()
	_ = mpd.AddTable(model.NewTable("client"))

	tbl := mpd.GetTable("client")
	if tbl == nil {
		t.Fatal("expected to find table 'client'")
	}
	if tbl.Name != "client" {
		t.Errorf("expected name 'client', got '%s'", tbl.Name)
	}

	tbl = mpd.GetTable("ghost")
	if tbl != nil {
		t.Errorf("expected nil for non-existent table")
	}
}
