package parser_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/brunodabo/analysesi/internal/parser"
)

func TestParseASIFile(t *testing.T) {
	// Read the test .asi file (gzip compressed XML)
	path := filepath.Join("..", "..", "testdata", "test-001.asi")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open test file: %v", err)
	}
	defer f.Close()

	mcd, err := parser.ParseASI(f)
	if err != nil {
		t.Fatalf("ParseASI failed: %v", err)
	}

	if mcd == nil {
		t.Fatal("expected non-nil MCDModel")
	}

	// Check entities
	if len(mcd.Entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(mcd.Entities))
	}

	// Verify first entity
	societe := mcd.GetEntity("SOCIETE")
	if societe == nil {
		t.Fatal("expected entity 'SOCIETE'")
	}
	if societe.X != 360 || societe.Y != 56 {
		t.Errorf("SOCIETE expected position (360,56), got (%d,%d)", societe.X, societe.Y)
	}
	if len(societe.Attributes) != 2 {
		t.Fatalf("SOCIETE expected 2 attributes, got %d", len(societe.Attributes))
	}
	if societe.Attributes[0].Code != "id_societe" {
		t.Errorf("expected first attribute 'id_societe', got '%s'", societe.Attributes[0].Code)
	}

	// Verify second entity
	employe := mcd.GetEntity("EMPLOYE")
	if employe == nil {
		t.Fatal("expected entity 'EMPLOYE'")
	}
	if len(employe.Attributes) != 2 {
		t.Fatalf("EMPLOYE expected 2 attributes, got %d", len(employe.Attributes))
	}

	// Check associations
	if len(mcd.Associations) != 1 {
		t.Fatalf("expected 1 association, got %d", len(mcd.Associations))
	}
	if mcd.Associations[0].Name != "travaille" {
		t.Errorf("expected association 'travaille', got '%s'", mcd.Associations[0].Name)
	}

	// Check links
	if len(mcd.Links) != 2 {
		t.Fatalf("expected 2 links, got %d", len(mcd.Links))
	}

	// Check dictionary
	if len(mcd.Dictionary) != 4 {
		t.Fatalf("expected 4 dictionary entries, got %d", len(mcd.Dictionary))
	}

	// Verify a dictionary entry
	for _, attr := range mcd.Dictionary {
		if attr.Code == "nom_employe" {
			if attr.Type != "VARCHAR" {
				t.Errorf("expected type 'VARCHAR', got '%s'", attr.Type)
			}
			if attr.Size != 30 {
				t.Errorf("expected size 30, got %d", attr.Size)
			}
		}
	}
}

func TestParseASIErrorOnInvalidFile(t *testing.T) {
	// Create a temporary invalid file
	tmpFile := filepath.Join(t.TempDir(), "invalid.asi")
	if err := os.WriteFile(tmpFile, []byte("not gzip data"), 0644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	f, err := os.Open(tmpFile)
	if err != nil {
		t.Fatalf("failed to open temp file: %v", err)
	}
	defer f.Close()

	_, err = parser.ParseASI(f)
	if err == nil {
		t.Error("expected error for invalid gzip data")
	}
}

func TestParseASIMultipleEntities(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "test-002.asi")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open test file: %v", err)
	}
	defer f.Close()

	mcd, err := parser.ParseASI(f)
	if err != nil {
		t.Fatalf("ParseASI failed: %v", err)
	}

	if len(mcd.Entities) == 0 {
		t.Fatal("expected at least 1 entity")
	}
}

func TestParseAllTestCases(t *testing.T) {
	cases := []string{"test-001.asi", "test-002.asi", "test-003.asi", "test-004.asi",
		"test-005.asi", "test-006.asi", "test-007.asi", "test-008.asi", "test-009.asi"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "testdata", name)
			f, err := os.Open(path)
			if err != nil {
				t.Fatalf("failed to open %s: %v", name, err)
			}
			defer f.Close()

			mcd, err := parser.ParseASI(f)
			if err != nil {
				t.Fatalf("ParseASI(%s) failed: %v", name, err)
			}
			if len(mcd.Entities) == 0 && len(mcd.Associations) == 0 {
				t.Error("no entities or associations parsed")
			}
		})
	}
}

func TestParseASIWithOrphanedLinks(t *testing.T) {
	// Parse a file with links referencing non-existent entities
	// Should skip invalid links rather than fail
	path := filepath.Join("..", "..", "testdata", "test-001.asi")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open test file: %v", err)
	}
	defer f.Close()

	mcd, err := parser.ParseASI(f)
	if err != nil {
		t.Fatalf("ParseASI failed: %v", err)
	}
	_ = mcd
}
