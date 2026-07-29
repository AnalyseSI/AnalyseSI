# AnalyseSI

Générateur de schéma SQL à partir d'une modélisation **Merise** (MCD → MPD → SQL).

> **Version** : format `v<AAAAMMJJ>-<lettre>` où `AAAAMMJJ` est la **date de compilation**, figée par le `Makefile` via `-ldflags` (`model.buildDate`) — surchargeable avec `make build VERSION_DATE=20261226` — et la lettre identifie l'itération du jour (`model.VersionRevision`, à incrémenter `b`, `c`… si plusieurs versions le même jour) ; ex. `v20261226-a`, avec le code projet **Liliane** (`model.ProjectCode`). Sans `-ldflags` (`go build`, `go test`), la date du jour au démarrage sert de repli.

---

## Fonctionnalités

- **Édition visuelle** d'entités, associations et attributs (Merise)
- **Génération SQL** multi-syntaxe : MySQL, PostgreSQL, OracleDB, SQLite
- **Reverse engineering** depuis un script SQL existant
- **Import/Export** au format `.asi` (compatible historique Java)
- **Import SQLite** direct depuis un fichier `.db` / `.sqlite`
- **Dictionnaire de données** intégré (avec autocomplétion des attributs libres à la saisie, unicité des codes d'attributs dans tout le modèle et suppression en cascade depuis le dictionnaire)
- **Canvas interactif** : drag & drop, zoom, pan
- **Détection heuristique** des clés étrangères implicites
- **Guide utilisateur** intégré

## Stack

| Technologie | Version |
|---|---|
| Go | 1.26+ (validé avec 1.27.5) |
| GUI | Wails v2.17.3 (WebView) |
| Frontend | HTML5, CSS3, JavaScript (vanilla) |
| Bundler | Vite 6 |
| Node.js | 20+ (validé avec 26.13) |
| SQLite | modernc.org/sqlite (pure Go) |

---

## Installation

```bash
git clone https://github.com/brunodabo/analysesi.git
cd analysesi
```

### Dépendances système

#### Arch Linux / Omarchy (poste de développement actuel)

```bash
omarchy pkg add go nodejs npm gtk3 webkit2gtk-4.1 pkgconf base-devel
```

> `base-devel` fournit `gcc` et `make`, requis pour la compilation cgo de Wails.
> `pkgconf` fournit `pkg-config`, utilisé par cgo pour localiser GTK et WebKitGTK.

Si vous préférez gérer Go avec [mise](https://mise.jdx.dev/) (déjà présent sur Omarchy) :

```bash
mise use -g go@1.27
go version   # doit afficher go1.27.x
```

> **Attention avec mise** : mise positionne `GOBIN` sur son propre répertoire
> `~/.local/share/mise/installs/go/<version>/bin`, qui **n'est pas dans le `PATH`**.
> Pour que `go install` dépose ses binaires dans `~/.local/bin` (déjà présent dans
> le `PATH` sur Omarchy), définissez `GOBIN` une fois pour toutes via
> `~/.config/environment.d/gobin.conf` :
> ```bash
> mkdir -p ~/.config/environment.d
> printf 'GOBIN=%s/.local/bin\n' "$HOME" > ~/.config/environment.d/gobin.conf
> ```
> Ce fichier est lu par `systemd`/`pam_env` au démarrage de session (login shell,
> Hyprland/uwsm, SSH). Après son ajout, ouvrez un **nouveau terminal** et vérifiez :
> ```bash
> go env GOBIN   # doit afficher /home/<user>/.local/bin
> ```

#### Ubuntu / Debian (24.04+)

```bash
sudo apt-get install -y build-essential libgtk-3-dev libwebkit2gtk-4.1-dev
```

> **Plus besoin du lien symbolique `webkit2gtk-4.0` → `webkit2gtk-4.1`.**
> Wails v2 active `webkit2gtk-4.1` via le tag de compilation `webkit2_41`,
> déclaré dans `wails.json` :
> ```json
> "build:tags": "webkit2_41"
> ```
> C'est la clé `build:tags` qui compte (et **non** `buildTags`) : avec l'ancienne
> clé, le tag est silencieusement ignoré et la compilation cgo échoue avec
> `Package webkit2gtk-4.0 was not found`.

### Installer la CLI Wails

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3
wails version   # doit afficher v2.17.3
```

### Frontend

```bash
cd frontend && npm install && cd ..
```

> Les commandes `wails dev` et `wails build` exécutent `npm install` et
> `npm run build` automatiquement (voir `wails.json`), cette étape est donc
> surtout utile pour un IDE ou un `npm run dev` autonome.

---

## Utilisation

### Mode graphique

```bash
wails dev     # Mode développement (hot reload)
make build    # Production → build/bin/analysesi (date de compilation figée dans la version)
# ou directement :
wails build -ldflags "-X github.com/brunodabo/analysesi/internal/model.buildDate=$(date +%Y%m%d)"
./build/bin/analysesi
```

Sur Hyprland/Wayland, le binaire utilise GTK + WebKitGTK, donc nativement Wayland.

### CLI (sans interface)

```bash
go run ./cmd/analysesi -input mon_modele.asi -syntax MySQL

# ou binaire compilé
make build-cli        # → build/bin/analysesi-cli
./build/bin/analysesi-cli -input testdata/test-001.asi -syntax MySQL
```

| Option | Description | Valeurs |
|---|---|---|
| `-input` | Fichier `.asi` d'entrée | chemin |
| `-syntax` | Syntaxe SQL de sortie | `MySQL` (défaut), `PostgreSQL`, `OracleDB`, `SQLite` |

Exemple avec un modèle de test :

```bash
go run ./cmd/analysesi -input testdata/test-001.asi -syntax PostgreSQL
```

### Livrables (2 binaires séparés : GUI et CLI)

```bash
make release        # Linux + Windows : GUI et CLI
```

| Binaire | Linux | Windows |
|---|---|---|
| Application graphique | `build/bin/analysesi` | `build/bin/analysesi.exe` |
| CLI | `build/bin/analysesi-cli` | `build/bin/analysesi-cli.exe` |

Cibles individuelles : `make build` (GUI Linux), `make build-cli` (CLI Linux),
`make build-windows` (GUI + CLI Windows).

---

## Structure du projet

```
AnalyseSI/
├── analysesi.go              ← Point d'entrée Wails (GUI)
├── app.go                    ← Backend exposé au frontend
├── sqlgen_reference_test.go  ← Test de conformité SQL (package racine)
├── wails.json                ← Configuration Wails (build:tags webkit2_41)
├── mon_modele.asi            ← Modèle d'exemple
│
├── cmd/analysesi/
│   ├── main.go               ← CLI (génération SQL)
│   └── main_test.go
│
├── internal/
│   ├── model/                ← Modèle de données Merise (MCD, MPD)
│   ├── parser/               ← Parseur fichiers .asi
│   ├── sqlparser/            ← Reverse engineering SQL
│   ├── sqlgen/               ← Génération SQL multi-syntaxe
│   │   ├── sqlgen.go         ← Interface Generator + factory
│   │   ├── mysql.go
│   │   ├── postgresql.go
│   │   ├── oracle.go
│   │   └── sqlite.go
│   ├── transformer/          ← Transformation MCD → MPD
│   ├── asioutil/             ← Export/import .asi
│   ├── sqlitedb/             ← Import base SQLite
│   ├── golden/               ← Tests de non-régression (golden files)
│   │   └── testdata/golden/  ← Références SQL (9 cas × 4 syntaxes)
│   └── integration/          ← Tests d'intégration de bout en bout
│
├── frontend/                 ← Interface utilisateur (HTML/CSS/JS)
│   ├── index.html
│   ├── vite.config.js
│   ├── package.json
│   ├── src/
│   │   ├── main.js           ← Logique frontend + canvas
│   │   ├── style.css         ← Thème vert
│   │   ├── guide.html        ← Guide utilisateur
│   │   └── assets/logo.webp
│   ├── wailsjs/              ← Bindings Go → JS générés par Wails
│   └── dist/                 ← Build frontend
│
├── testdata/                 ← Fixtures .asi + sorties SQL de référence (MySQL)
├── Makefile                  ← Chaîne d'exécution (test, build, release, ci…)
├── docs/
│   ├── SPECIFICATION.md      ← Spécification technique détaillée
│   ├── ANALYSE.md            ← Analyse du code
│   └── GPL.txt               ← Licence
└── build/bin/                ← Binaires compilés (GUI + CLI, Linux + Windows)
```

---

## Modélisation Merise

Le moteur supporte le cycle complet :

```
MCD (Modèle Conceptuel)
    ↓  transformation
MPD (Modèle Physique)
    ↓  génération
SQL DDL (MySQL, PostgreSQL, OracleDB, SQLite)
```

### Concepts

- **Entité** : table (ex: `CLIENT`, `COMMANDE`)
- **Attribut** : colonne avec type SQL (ex: `id_client INT PK`)
- **Association** : relation entre entités avec cardinalités `(0,N)`, `(1,1)`, etc.
- **Lien** : relie une entité à une association avec des cardinalités
- **Dictionnaire** : catalogue central des attributs du modèle (les entrées deviennent orphelines et sont retirées automatiquement lorsqu'un attribut n'est plus utilisé par aucune entité ni association). Un code d'attribut est **unique** dans tout le modèle ; à l'import (`.asi`, `.sql`, SQLite), un code déjà présent est renommé en le suffixant par le nom de l'entité ou de l'association (ex. `id_client` → `id_client_commande`), avec un suffixe numérique si nécessaire.
- **Table porteuse** : association N:N (ou n-aire), avec ou sans attributs → génère une table d'association
- **Association 1:N avec attributs** : les attributs sont repliés dans la table de l'entité côté « 1 » (celle qui porte la FK)

## Génération SQL

| Base | Types | AUTO_INCREMENT | FK |
|---|---|---|---|
| **MySQL** | INT, VARCHAR(n) | `AUTO_INCREMENT` (PK entière simple) | `ALTER TABLE ... ADD CONSTRAINT` |
| **PostgreSQL** | SERIAL, VARCHAR(n) | `SERIAL` (PK entière simple) | `ALTER TABLE ... ADD CONSTRAINT` |
| **OracleDB** | VARCHAR2(n), NUMBER | `GENERATED BY DEFAULT AS IDENTITY` (PK entière simple) | `ALTER TABLE ... ADD CONSTRAINT` |
| **SQLite** | INTEGER, TEXT | `PRIMARY KEY` inline | `CONSTRAINT FK_T_X FOREIGN KEY` inline (SQLite n'accepte pas `ALTER TABLE ... ADD CONSTRAINT`) |

> Oracle n'a pas de `DROP TABLE IF EXISTS` : le `DROP` est un bloc PL/SQL terminé par `/` (SQL*Plus/SQLcl).

### Placement des clés étrangères (règles Merise)

La cardinalité portée par un lien `(min,max)` est le nombre d'occurrences de
**l'autre entité** associées à une occurrence de l'entité de ce lien. Exemple :
`CLIENT (0,N) — passer — (1,1) COMMANDE` se lit « un client passe 0 à N
commandes ; une commande est passée par exactement 1 client ».

| Cardinalités (côté A / côté B) | Transformation |
|---|---|
| `(x,N)` / `(y,N)` | table d'association N:N |
| `(x,N)` / `(y,1)` (et réciproque) | FK dans l'entité dont le lien a **max = 1**, référençant la PK de l'entité côté N ; `NOT NULL` si `y = 1`, nullable si `y = 0` |
| `(1,1)` / `(1,1)` | FK sur une seule des deux entités, `NOT NULL UNIQUE` |
| `(0,1)` / `(1,1)` (et réciproque) | FK dans l'entité `(1,1)`, `NOT NULL UNIQUE` |
| `(0,1)` / `(0,1)` | FK sur une des deux entités, nullable, `UNIQUE` |
| plus de 2 liens (n-aire) | table d'association avec une FK par entité |
| association avec attributs | 1:N ou 1:1 : attributs repliés dans la table qui porte la FK ; N:N ou n-aire : table d'association avec les attributs |

> Le placement ne dépend pas de l'ordre d'ajout des liens (ancien défaut : les
> associations 1:N dont le côté « 1 » était en `(0,1)` étaient classées à tort
> en 1:1 et la FK pouvait atterrir du côté N).

**Nommage des clés étrangères** :

- 1:N → `{PK_entite_N}` dans la table de l'entité côté « 1 » (ex. `id_client` dans `commande`)
- 1:1 → `{PK}` (ex. `id_animateur`) : la colonne FK porte le nom de la PK référencée, ce qui respecte le pattern `FOREIGN KEY (X) REFERENCES Y (X)` ; en cas de collision, suffixe `_{association}`
- Plusieurs associations entre les mêmes entités : la première FK garde le nom simple, les suivantes portent le suffixe `_{association}` (ex. `id_e1`, `id_e1_a2`, `id_e1_a3`)
- Règle de référence : la FK suit le pattern `FOREIGN KEY (X) REFERENCES Y (X)` lorsque la colonne `X` existe dans la table cible `Y` ; sinon **exception** : elle référence la clé primaire de `Y` (`FOREIGN KEY (id_e1_a2) REFERENCES e1 (id_e1)`), y compris lorsque le nom de la colonne FK a été dédupliqué. Aucune colonne miroir n'est ajoutée à la table référencée.

**Tables à clé primaire composite** : une table d'association n'a pas
d'`AUTO_INCREMENT`/`SERIAL` (clé composée). L'auto-incrément n'est émis que
pour une clé primaire simple de type entier.

> **Limite connue** : si une entité possède plusieurs attributs identifiants
> (clé primaire composite), seule la première colonne identifiante est
> reprise dans les clés étrangères.

## Reverse engineering

AnalyseSI peut reconstruire un MCD à partir de :

- **Fichier `.asi`** : format natif (XML gzip)
- **Script `.sql`** : parse les `CREATE TABLE`, les PK, les FK déclarées (inline ou `ALTER TABLE … ADD CONSTRAINT … FOREIGN KEY`) et les FK implicites par conventions de nommage (`{table}_id`, `id_{table}`, `{table}_{pk}`). Les colonnes FK existantes (même renommées pour l'unicité) sont réutilisées lors de la transformation MCD → MPD : aucune colonne ni contrainte FK en double.
- **Base SQLite** (`.db` / `.sqlite` / `.sqlite3`) : connexion directe, extraction du schéma

---

## Tests

La chaîne de tests se décompose en plusieurs niveaux, pilotés par le `Makefile` :

### 1. Tous les tests

```bash
make test            # tous les tests (unitaires + golden + intégration)
make test-fast       # tests rapides (-short, sans intégration)
```

Couvre les 164 tests (hors sous-tests) des packages métier (`internal/`), du CLI (`cmd/analysesi`) et de la racine (dont les méthodes du backend Wails `app.go`, testées via `app_test.go` avec dialogues injectés).

### 2. Tests de non-régression (golden files)

```bash
go test ./internal/golden/ -count=1   # compare la sortie SQL générée aux références versionnées
```

Le principe : pour **chaque** cas de test (`testdata/*.asi`) et **chaque**
base de données supportée (MySQL, PostgreSQL, OracleDB, SQLite), la chaîne
complète `parse .asi → transformation MCD/MPD → génération SQL` est exécutée et
sa sortie est comparée **octet pour octet** à un fichier de référence versionné
dans `internal/golden/testdata/golden/` (matrice de **36 golden files**).
Les fichiers `testdata/test-XXX.sql` (sortie MySQL de référence, lisible
humainement) sont eux aussi vérifiés en permanence par le test
`TestGoldenReferenceFiles`.

Un point d'entrée direct existe à la racine du projet : `go test .` exécute
`TestSQLGenerationConformance`, qui vérifie que la génération SQL de chaque
fixture `testdata/*.asi` (MySQL) est conforme à `testdata/*.sql`.

### Auto-validation Go (sans dépendance externe)

La suite inclut deux contrôles entièrement en Go, sans base externe ni
référence héritée :

- `TestGeneratedSQLiteIsExecutable` : exécute le DDL SQLite généré sur un vrai
  moteur SQLite (driver pur-Go `modernc.org/sqlite`) et vérifie que les tables et
  les clés étrangères créées correspondent au modèle.
- `TestGeneratedSQLRoundTrips` : re-parse le SQL généré pour chaque syntaxe avec
  le parseur du projet et vérifie que les tables et le nombre de colonnes
  correspondent au modèle.

Toute dérive du générateur — même un simple espace — fait échouer le test avec
un diff lisible. C'est ce qui garantit qu'une version ultérieure produit
*toujours le même résultat* pour un même modèle.

> **Important** : la suite vérifie aussi que la sortie est **déterministe**
> (aucune dépendance à l'ordre d'itération des maps Go), pré-requis pour que
> les golden files aient un sens.

Lorsqu'une modification du générateur est **volontaire**, régénérez les
références puis relisez le diff avant de committer :

```bash
make golden-update   # équivaut à : go test ./internal/golden/ -run TestGolden -update
git diff internal/golden/testdata/golden/
```

### Auto-validation par rapport à la spécification Merise

`internal/transformer/spec_merise_test.go` encode directement la table des
règles de transformation (`docs/SPECIFICATION.md` §4.1) :

- `TestMeriseSpecExhaustive` : les **16 combinaisons de pattes** d'une
  association binaire (4 pattes × 4 pattes : `(0,1)`, `(1,1)`, `(0,N)`, `(1,N)`)
  → vérifie la table d'association N:N, le placement de la FK en 1:N, le
  `NOT NULL`/`UNIQUE` en 1:1, etc.
- `TestMeriseSpecNAry` : association n-aire (> 2 liens) → table d'association
  avec une FK par entité.
- `TestMeriseSpecInvariantsOnFixtures` : sur tous les `testdata/*.asi`, chaque
  FK pointe vers une table existante dotée d'une clé primaire, et sa colonne
  existe dans sa table.

### Tests d'intégration

```bash
go test ./internal/integration/ -count=1 -v
```

Le package `internal/integration` exerce la chaîne complète sur les vrais
artefacts :

- `TestIntegrationCLIAllFixturesAllSyntaxes` : compile le binaire CLI réel puis
  l'exécute sur les 9 fixtures × 4 syntaxes et compare sa sortie aux golden files ;
- `TestIntegrationASIRoundTrip` : parse → export → re-import `.asi` → génération SQL ;
- `TestIntegrationSQLRoundTrip` : génération SQL → reverse engineering → re-génération ;
- `TestIntegrationSQLiteImportToSQL` : création d'une vraie base SQLite → import → SQL.

Ils sont sautés avec `go test -short ./...` (`make test-fast`).

### Validation contre de vrais SGBD (optionnelle)

SQLite est toujours validé contre un vrai moteur (`modernc.org/sqlite`). Pour
MySQL, PostgreSQL et OracleDB, un test opt-in exécute le DDL généré sur un
SGBD réel lorsque vous fournissez la commande client correspondante :

```bash
ANALYSESI_TEST_MYSQL_CMD="mysql -h127.0.0.1 -uroot -ppass testdb" \
  go test ./internal/integration/ -run TestExternalDatabaseDDL -v
ANALYSESI_TEST_POSTGRESQL_CMD="psql -v ON_ERROR_STOP=1 -h localhost -U postgres -d postgres" \
  go test ./internal/integration/ -run TestExternalDatabaseDDL -v
ANALYSESI_TEST_ORACLE_CMD="sqlplus -S user/pass@//localhost:1521/FREEPDB1" \
  go test ./internal/integration/ -run TestExternalDatabaseDDL -v
```

Sans ces variables, le test est simplement sauté (`SKIP`).

### Commandes Makefile

```bash
make test            # tous les tests (unitaires + golden + intégration)
make test-fast       # tests rapides (-short, sans intégration)
make golden-update   # régénère les golden files
make check           # test + vet + build (GUI Linux) — avant commit
make ci              # test + vet — variante CI sans build GUI
make vet             # analyse statique seule
make build           # GUI Linux       → build/bin/analysesi
make build-cli       # CLI Linux       → build/bin/analysesi-cli
make build-windows   # GUI + CLI Windows → build/bin/analysesi.exe + analysesi-cli.exe
make release         # tous les binaires (GUI + CLI, Linux + Windows)
make clean           # supprime build/
make help            # aide
```

---

## Dépannage

### `Package webkit2gtk-4.0 was not found` / `pkg-config --cflags ... webkit2gtk-4.0`

Le tag `webkit2_41` n'est pas appliqué. Vérifiez que `wails.json` contient bien
`"build:tags": "webkit2_41"` (et non `buildTags`), puis relancez la compilation.
L'en-tête de `wails build` doit afficher `Tags | [webkit2_41]`.

### `internal error: package "fmt" without types was imported from ...`

Incompatibilité entre une **vieille** CLI Wails (≤ v2.13.0) et Go 1.27 : ces
versions embarquaient `golang.org/x/tools` v0.44.0, trop ancien pour lire les
données d'export de Go 1.27. Cette erreur vient de l'analyse statique
(`go/packages`) exécutée par `wails build`, y compris avec `-skipbindings`.

**Corrigé en amont par Wails v2.14.0** (`x/tools` v0.47.0). Installez une CLI
récente — le projet épingle v2.17.3 (`x/tools` v0.49.0) — et le problème
disparaît sans manipulation :

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3
```

Vérifiez que la CLI et la bibliothèque (`go.mod`) sont bien alignées sur la
même version.

### `wails: command not found`

`go install` place le binaire dans `$(go env GOBIN)` (par défaut le `bin` du Go
de mise, absent du `PATH`). Définissez `GOBIN` sur `~/.local/bin` une fois pour
toutes via `~/.config/environment.d/gobin.conf` (voir la section « Dépendances
système » ci-dessus), puis réinstallez :

```bash
export GOBIN=$HOME/.local/bin
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3
```

---

## Licence

GNU General Public License v2.0 — Voir `docs/GPL.txt`.

---

*Version v20261226-a (Liliane) — README mis à jour le 2026-12-26 (poste Arch Linux / Omarchy).*

<!-- Environnement de validation : Omarchy 4.6.1 (Arch), Go 1.27.5 (mise),
     Wails CLI v2.17.3, Node.js 26.13.1 / npm 12.2.3, webkit2gtk 2.54.3, GTK 3.24.52.
     `go test ./... -count=1` : OK — `make release` (Linux + Windows, GUI + CLI) : OK. -->
