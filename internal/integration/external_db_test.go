package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brunodabo/analysesi/internal/parser"
	"github.com/brunodabo/analysesi/internal/sqlgen"
	"github.com/brunodabo/analysesi/internal/transformer"
)

func generateSQLFor(t *testing.T, asi, syntax string) string {
	t.Helper()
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
	return sqlgen.GenerateSQL(mpd, syntax)
}

// TestExternalDatabaseDDL exécute le DDL généré contre un vrai SGBD, en
// utilisant la commande client fournie par variable d'environnement. Le test
// est sauté (skip) si la variable n'est pas définie.
//
// Exemples :
//
//	ANALYSESI_TEST_MYSQL_CMD="mysql -h127.0.0.1 -uroot -ppass testdb" \
//	  go test ./internal/integration/ -run TestExternalDatabaseDDL -v
//	ANALYSESI_TEST_POSTGRESQL_CMD="psql -v ON_ERROR_STOP=1 -h localhost -U postgres -d postgres" \
//	  go test ./internal/integration/ -run TestExternalDatabaseDDL -v
//	ANALYSESI_TEST_ORACLE_CMD="sqlplus -S user/pass@//localhost:1521/FREEPDB1" \
//	  go test ./internal/integration/ -run TestExternalDatabaseDDL -v
func TestExternalDatabaseDDL(t *testing.T) {
	requireIntegration(t)

	cases := []struct {
		name   string
		syntax string
		envVar string
		prefix string
		suffix string
	}{
		{
			name:   "MySQL",
			syntax: sqlgen.SyntaxMySQL,
			envVar: "ANALYSESI_TEST_MYSQL_CMD",
		},
		{
			name:   "PostgreSQL",
			syntax: sqlgen.SyntaxPostgreSQL,
			envVar: "ANALYSESI_TEST_POSTGRESQL_CMD",
		},
		{
			name:   "OracleDB",
			syntax: sqlgen.SyntaxOracle,
			envVar: "ANALYSESI_TEST_ORACLE_CMD",
			prefix: "WHENEVER SQLERROR EXIT FAILURE\n",
			suffix: "\nEXIT\n",
		},
	}

	fixtures, err := filepath.Glob(filepath.Join(root(), "testdata", "*.asi"))
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmdStr := strings.TrimSpace(os.Getenv(tc.envVar))
			if cmdStr == "" {
				t.Skipf("%s non défini : validation réelle %s ignorée", tc.envVar, tc.name)
			}

			for _, asi := range fixtures {
				name := strings.TrimSuffix(filepath.Base(asi), ".asi")
				ddl := tc.prefix + generateSQLFor(t, asi, tc.syntax) + tc.suffix
				cmd := exec.Command("sh", "-c", cmdStr)
				cmd.Stdin = strings.NewReader(ddl)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Errorf("fixture %s a échoué sur %s: %v\n%s\n--- DDL ---\n%s",
						name, tc.name, err, out, ddl)
				}
			}
		})
	}
}
