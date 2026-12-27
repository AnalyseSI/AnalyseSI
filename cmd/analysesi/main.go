package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/brunodabo/analysesi/internal/parser"
	"github.com/brunodabo/analysesi/internal/sqlgen"
	"github.com/brunodabo/analysesi/internal/transformer"
)

func main() {
	inputFile := flag.String("input", "", "Fichier .asi d'entrée")
	syntax := flag.String("syntax", "MySQL", "Syntaxe SQL: MySQL, PostgreSQL, OracleDB, SQLite")
	flag.Parse()

	if *inputFile == "" {
		fmt.Println("Usage: analysesi-cli -input modele.asi -syntax MySQL")
		fmt.Println("\nSyntaxes disponibles: MySQL, PostgreSQL, OracleDB, SQLite")
		os.Exit(1)
	}

	f, err := os.Open(*inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erreur: impossible d'ouvrir %s: %v\n", *inputFile, err)
		os.Exit(1)
	}
	defer f.Close()

	mcd, err := parser.ParseASI(f)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erreur de parsing: %v\n", err)
		os.Exit(1)
	}

	mpd, err := transformer.TransformMCDToMPD(mcd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erreur de transformation: %v\n", err)
		os.Exit(1)
	}

	sql := sqlgen.GenerateSQL(mpd, *syntax)
	fmt.Print(sql)
}
