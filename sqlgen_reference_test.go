package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brunodabo/analysesi/internal/parser"
	"github.com/brunodabo/analysesi/internal/sqlgen"
	"github.com/brunodabo/analysesi/internal/transformer"
)

// TestSQLGenerationConformance vérifie que la génération SQL produite à partir
// de chaque fixture testdata/*.asi est conforme à la sortie de référence
// attendue (testdata/*.sql, syntaxe MySQL).
//
// Ce test se lance à tout moment avec `go test .` ou `make test` et couvre
// automatiquement toute fixture .asi présente dans testdata/.
func TestSQLGenerationConformance(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.asi"))
	if err != nil {
		t.Fatalf("glob testdata/*.asi: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("aucune fixture testdata/*.asi trouvée")
	}

	for _, asi := range files {
		name := strings.TrimSuffix(filepath.Base(asi), ".asi")
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(asi)
			if err != nil {
				t.Fatalf("open %s: %v", asi, err)
			}
			defer f.Close()

			mcd, err := parser.ParseASI(f)
			if err != nil {
				t.Fatalf("ParseASI(%s): %v", asi, err)
			}
			mpd, err := transformer.TransformMCDToMPD(mcd)
			if err != nil {
				t.Fatalf("TransformMCDToMPD(%s): %v", asi, err)
			}
			got := sqlgen.GenerateSQL(mpd, sqlgen.SyntaxMySQL)

			refPath := filepath.Join("testdata", name+".sql")
			want, err := os.ReadFile(refPath)
			if err != nil {
				t.Fatalf("read reference %s: %v", refPath, err)
			}
			if got != string(want) {
				t.Errorf("sortie SQL non conforme pour %s\n--- attendu ---\n%s\n--- obtenu ---\n%s", name, want, got)
			}
		})
	}
}
