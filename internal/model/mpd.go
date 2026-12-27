package model

import (
	"fmt"
)

// Column represents a column in a physical table.
type Column struct {
	Name       string
	Type       string
	Size       int
	PrimaryKey bool
	NotNull    bool
	Unique     bool // Unique constraint (required for FK referenced columns)
}

// SQLType returns the SQL type string for this column (including size if applicable).
func (c *Column) SQLType() string {
	if c.Size > 0 {
		return fmt.Sprintf("%s(%d)", c.Type, c.Size)
	}
	return c.Type
}

// Table represents a physical table (MPD).
type Table struct {
	Name        string
	Columns     []Column
	PrimaryKeys []string
	ForeignKeys map[string]string // column name -> referenced table name
	X, Y        int               // Position (for GUI layout, preserved from MCD)
}

// NewTable creates a new table with the given name.
func NewTable(name string) *Table {
	return &Table{
		Name:        name,
		ForeignKeys: make(map[string]string),
	}
}

// AddColumn adds a column to the table. If the column is a primary key, it is also added to PrimaryKeys.
func (t *Table) AddColumn(col Column) {
	t.Columns = append(t.Columns, col)
	if col.PrimaryKey {
		t.PrimaryKeys = append(t.PrimaryKeys, col.Name)
	}
}

// AddForeignKey adds a foreign key constraint.
func (t *Table) AddForeignKey(columnName, refTable string) {
	t.ForeignKeys[columnName] = refTable
}

// MPDModel represents the full Physical Data Model (MPD).
type MPDModel struct {
	Tables []*Table
}

// NewMPDModel creates a new empty MPDModel.
func NewMPDModel() *MPDModel {
	return &MPDModel{}
}

// AddTable adds a table to the model.
func (m *MPDModel) AddTable(t *Table) error {
	if m.GetTable(t.Name) != nil {
		return fmt.Errorf("table '%s' already exists", t.Name)
	}
	m.Tables = append(m.Tables, t)
	return nil
}

// GetTable returns the table with the given name, or nil if not found.
func (m *MPDModel) GetTable(name string) *Table {
	for _, t := range m.Tables {
		if t.Name == name {
			return t
		}
	}
	return nil
}
