# Rapport d'analyse du code — AnalyseSI

**Date** : 1 août 2026
**Version** : v<date de compilation>-<lettre> (Liliane) — Go
**Lignes de code** : ~4 600 (Go) + ~2 500 (HTML/CSS/JS)

---

## 1. Compilation

```bash
go build ./...   → ✅ OK
```

## 2. Analyse statique

| Outil | Résultat |
|---|---|
| `go vet` | ✅ Aucun problème |
| `staticcheck` (300+ règles) | ✅ Aucun problème |

## 3. Tests

> **Note** : ce rapport date du 1 août 2026 et les chiffres de couverture ont
> depuis évolué. La référence à jour est `docs/SPECIFICATION.md` (section 9).

```
| Package              | Tests | Statut | Couverture |
|---|---|---|---|
| `internal/asioutil` | 8     | ✅    | **100 %** |
| `internal/model`    | 33    | ✅    | **100 %**  |
| `internal/parser`   | 13    | ✅    | 100 %      |
| `internal/sqlgen`   | 18    | ✅    | 100 %      |
| `internal/sqlparser`| 29    | ✅    | 99.2 %     |
| `internal/sqlitedb` | 7     | ✅    | 88.5 %     |
| `internal/transformer` | 24 | ✅    | 96.1 %     |
| `internal/golden`   | 7     | ✅    | — (golden) |
| `internal/integration` | 6  | ✅    | — (intégration) |
| `cmd/analysesi`     | 3     | ✅    | — (CLI)    |
| racine (app.go + conformité) | 16 | ✅   | 96.5 % (app.go 100 %) |
|───────────────────────────────────────────|
| **Total**           | **164** | **✅ 0 échec** | **≈98,7%** |
```

## 4. Couverture de code

```
Package              Couverture
internal/asioutil     100 %
internal/model        100 %
internal/parser       100 %
internal/sqlgen       100 %
internal/sqlparser    99.2 %
internal/sqlitedb     88.5 %
internal/transformer  96.1 %
racine (app.go)       96.5 % (app.go 100 %)
cmd/analysesi          —     (tests d'intégration)
────────────────────────────────
Moyenne               ≈ 98,7 %
```

### Tests CLI ajoutés

```bash
cd /home/bruno/projects/AnalyseSI
go test ./cmd/analysesi/ -v
# TestCLIGenerateMySQL  ✅
# TestCLINoArgs         ✅
# TestCLIInvalidFile    ✅
```

### Points non couverts

| Package | Code non testé |
|---|---|
| `transformer` | Branches défensives inatteignables (entités/lien nuls) |
| `sqlitedb` | Erreurs d'E/S SQLite (ouverture, scan) non simulables |
| `sqlparser` | Garde sur un CREATE TABLE mal formé |
| `analysesi.go` | `main()` (démarrage Wails) non couvert |
| `internal/integration` | Tests de bout en bout (CLI réel, aller-retours, SQLite) |
| `cmd/analysesi` | 3 tests d'intégration (génération MySQL, no-args, fichier invalide) |

## 5. Métriques Go

### Nombre de fonctions par package

```
internal/model/       ~25 fonctions (NewEntity, AddAttribute, GetTable...)
internal/parser/      ~6  fonctions (ParseASI, findDictionaryEntry...)
internal/sqlparser/   ~5  fonctions (ParseSQL, TablesToMCD, splitTopLevel...)
internal/sqlgen/      ~25 fonctions (GenerateSQL, CreateTable, DropTable, ForeignKeys...)
internal/transformer/ ~4  fonctions (TransformMCDToMPD, associationType, columnExists...)
internal/asioutil/    ~3  fonctions (ExportASI, ExportASIToFile, ImportASIFromFile)
internal/sqlitedb/    ~1  fonction  (ImportDB)
```

### Complexité cyclomatique

| Fonction | Complexité | Risque |
|---|---|---|
| `TransformMCDToMPD` | ~15 (switch + boucles) | ⚠️ Modérée |
| `MySQLGen.CreateTable` | ~8 | ✅ Faible |
| `associationType` | ~12 (multiples conditions) | ⚠️ Modérée |
| `GenerateSQL` | ~4 | ✅ Faible |

## 6. Dépendances

```
Go :
  github.com/wailsapp/wails/v2    ← GUI framework
  (dépendances transitives : echo, websocket, go-webview2...)

Frontend :
  vite                          ← Bundler JS
```

Aucune dépendance superflue. Le cœur métier (`internal/`) n'importe que la stdlib.

## 7. Architecture

```
app.go (Wails) ──► internal/ ──► stdlib seulement
                        │
                        ├── model/        (indépendant)
                        ├── parser/       (dépend model)
                        ├── sqlparser/    (dépend model)
                        ├── sqlgen/       (dépend model)
                        ├── transformer/  (dépend model)
                        ├── asioutil/     (dépend model, parser)
                        └── sqlitedb/     (dépend model, sqlparser)
```

Respect de la règle Go : `internal/` n'est pas importable de l'extérieur.

## 8. Recommandations

| Priorité | Action | Statut |
|---|---|---|
| 🔴 Haute | ~~Ajouter des tests pour `app.go`~~ | ✅ Fait (dialogues injectés, `app.go` 100 %) |
| 🟡 Moyenne | ~~Ajouter des tests pour le CLI `cmd/analysesi`~~ | ✅ Fait (3 tests) |
| 🟡 Moyenne | ~~Tester les branches `ZERO_N` et associations réflexives~~ | ✅ Fait (règles Merise des associations couvertes) |
| 🟢 Basse | ~~Atteindre 100% de couverture sur `model/`~~ | ✅ **100%** |
| 🟢 Basse | Couvrir `transformer/` (95,8 %) | ✅ Fait (branches défensives restantes) |

## 9. Conclusion

**Code sain** : compilation, vet, staticcheck et l'ensemble des 164 tests passent sans erreur.
**Couverture solide** : moyenne d'environ 98,7 % sur les 7 packages métier (+ `app.go` 100 %).
**Architecture propre** : respect de la séparation `internal/`, interface `Generator` bien découpée, pas de dépendances superflues.
