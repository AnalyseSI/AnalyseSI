# AnalyseSI — chaîne d'exécution de développement

# Toutes les commandes s'exécutent depuis la racine du projet.
# Go ≥ 1.26 requis (commande `go` dans le PATH). `make build` requiert Wails.

.PHONY: test test-fast golden-update vet build build-cli build-windows release check ci clean help

# Date de compilation figée dans la version de l'application (v<AAAAMMJJ>-<lettre>).
# Surchargeable : make build VERSION_DATE=20261226
VERSION_DATE ?= $(shell date +%Y%m%d)
LDFLAGS := -X github.com/brunodabo/analysesi/internal/model.buildDate=$(VERSION_DATE)

## test           : tous les tests (unitaires + golden + intégration)
test:
	go test ./... -count=1

## test-fast      : tests rapides, sans les tests d'intégration (-short)
test-fast:
	go test ./... -short -count=1

## golden-update  : régénère les golden files (modification volontaire uniquement)
golden-update:
	go test ./internal/golden/ -run TestGolden -update

## vet            : analyse statique
vet:
	go vet ./...

## build          : compile l'application GUI (Linux) → build/bin/analysesi
build:
	wails build -ldflags "$(LDFLAGS)"

## build-cli      : compile le CLI (Linux) → build/bin/analysesi-cli
build-cli:
	go build -ldflags "$(LDFLAGS)" -o build/bin/analysesi-cli ./cmd/analysesi

## build-windows  : compile GUI + CLI pour Windows → build/bin/analysesi.exe et analysesi-cli.exe
build-windows:
	wails build -platform windows/amd64 -ldflags "$(LDFLAGS)"
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o build/bin/analysesi-cli.exe ./cmd/analysesi

## release        : tous les binaires (GUI + CLI, Linux et Windows)
release: build build-cli build-windows

## check          : vérification complète avant commit (test + vet + build GUI)
check: test vet build

## ci             : variante IC, sans build GUI (test + vet)
ci: test vet

## clean          : supprime les artefacts de build
clean:
	rm -rf build

## help           : affiche cette aide
help:
	@echo "Cibles disponibles :"
	@echo "  make test          - tous les tests (unitaires + golden + intégration)"
	@echo "  make test-fast     - tests rapides (-short, sans intégration)"
	@echo "  make golden-update - régénère les golden files"
	@echo "  make vet           - analyse statique"
	@echo "  make build         - compile la GUI Linux (build/bin/analysesi)"
	@echo "  make build-cli     - compile le CLI Linux (build/bin/analysesi-cli)"
	@echo "  make build-windows - compile GUI + CLI Windows (.exe)"
	@echo "  make release       - tous les binaires (GUI + CLI, Linux + Windows)"
	@echo "  make check         - test + vet + build (avant commit)"
	@echo "  make ci            - test + vet (IC, sans build GUI)"
	@echo "  make clean         - supprime build/"
	@echo ""
	@echo "Tests ciblés (go test direct) :"
	@echo "  go test ./internal/golden/ -count=1       (golden)"
	@echo "  go test ./internal/integration/ -v        (intégration)"
	@echo "  go test ./internal/sqlgen/ -v             (un package)"
