package asioutil

import (
	"errors"
	"testing"

	"github.com/brunodabo/analysesi/internal/model"
)

func TestExportASIToFileError(t *testing.T) {
	err := ExportASIToFile(model.NewMCDModel(), "/nonexistent-dir-xyz/test.asi")
	if err == nil {
		t.Fatal("expected error for invalid destination path")
	}
}

func TestImportASIFromFileMissing(t *testing.T) {
	if _, err := ImportASIFromFile("/nonexistent-file-xyz.asi"); err == nil {
		t.Fatal("expected error for missing file")
	}
}

type failingWriter struct{}

func (failingWriter) Write(p []byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestExportASIWriterError(t *testing.T) {
	if err := ExportASI(model.NewMCDModel(), failingWriter{}); err == nil {
		t.Fatal("expected error when the writer fails")
	}
}
