---
title: "Le Démon trouve les sauvegardes d'Eden et de Lichii et en envoie une Version au Service"
type: feature
ticket: '1'
created: '2026-12-07'
status: built
baseline_revision: 'fa7b54fc2c47af2a0c2ba1d71b1dd5313e90f73e'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - AGENTS.md
warnings: [oversized]
deferred:
  - summary: >-
      The Service stores the TitleID as sent, so a client that sends it in lower case creates a second Save beside the canonical upper-case one.
    evidence: |-
      Quick lens, 2026-12-07. protocol.SaveKey.Validate and the CHECK of 0002_sync.sql accept [0-9A-Za-z._-]; only adapters.CanonicalTitle (Core, Go Daemon) upper-cases a switch-title-id. The Go Daemon is the only client today, so nothing breaks yet; a non-Go client (E06 firmware, E10 Android) would split a Save under UNIQUE (player_id, system, title_id, format_family, slot), which AD-08 forbids. Fix: normalise or reject the case per key family in the Service (policy choice for 2.3 or E03).
    location: >-
      internal/protocol/protocol.go (titlePattern), internal/server/api/handlers.go (handleCommit)
    severity: medium
  - summary: >-
      The contract test of the local API compares the OpenAPI file to a hand-kept route list, not to the routes the mux registers.
    evidence: |-
      Quick lens, 2026-12-07. localapi.Handler registers its routes with separate mux.HandleFunc calls while Routes() returns a hand-kept slice; a route added to the mux only would escape TestOpenAPIDescribesRoutes. The Service builds its mux from its route table, so only the local API is exposed. Fix: build the local mux from the same table (E04 extends this API).
    location: >-
      internal/client/localapi/localapi.go (Handler, Routes)
    severity: low
---

<intent-contract>

## Intent

**Traces:** E02-REQ-01, E02-REQ-02, E02-REQ-03, E02-REQ-04, E02-REQ-05, E02-REQ-06, E02-REQ-07, E02-REQ-08, E02-REQ-09, E02-REQ-10, E02-REQ-11, E02-REQ-12, E02-REQ-13, E02-REQ-14, E02-REQ-15, E02-REQ-16, E02-REQ-17, E02-REQ-18, E02-REQ-19, E02-REQ-20, E02-REQ-21, E02-REQ-22 ; INV-1, INV-2, INV-4, INV-6, INV-11, INV-12, INV-14, INV-16 ; OKR-6

**Problem:** Le dépôt n'a que la page (story 1.1). Aucun code ne trouve les sauvegardes d'Eden et de Lichii, ne forme une Version adressée par empreinte, ni ne la valide auprès du Service sous concurrence optimiste.

**Approach:** Squelette de bout en bout : Cœur Go (catalogue v0 embarqué, détection par racine `APPDATA` injectée, périmètre des fichiers, manifeste canonique et archive tar+zstd), Démon `cmd/syncsave` (état local JSON, verrou d'instance, API locale `127.0.0.1` à jeton, sous-commandes), Service étendu (`/v1` RFC 9457, jetons d'Appareil, validation conditionnelle de la Tête, Conflit à deux Versions, `BlobStore` avec pilote fichiers et suite de conformité, migration `0002`, commande `admin enroll`), contrats, Compose et CI. [DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29] : aucun MinIO.

## Boundaries & Constraints

**Always:** INV-1, INV-2 : une Version ne contient que des fichiers qui passent les motifs de l'Adaptateur ET la liste de refus du Cœur ; le Service revérifie la liste de refus dans l'archive reçue. INV-4 : base périmée → Version gardée + Conflit ouvert + 409 ; aucune Version d'un Conflit ouvert n'est supprimée. INV-6, INV-16 : aucune date (fichier, Appareil) dans le manifeste ni dans une décision ; heures de réception posées par le Service ; tar sans mtime (époque 0). INV-11 : blobs seulement par l'interface `BlobStore`. INV-12 : chaque conteneur limité, somme CPU ≤ 1, aucun MinIO. INV-14 : Eden et Lichii trouvés sans chemin saisi. Toute écriture de Tête passe par une seule requête conditionnelle (`WHERE head IS NOT DISTINCT FROM base`). La détection ne crée jamais de dossier. Jeton d'Appareil : seule son empreinte SHA-256 est gardée ; jamais de jeton ni de chemin complet dans les journaux. `CGO_ENABLED=0`, dépendances pur Go.

**Never:** écrire une Version reçue dans un dossier d'émulateur ni coffre local (story 2.2) ; décision à trois points du Cœur, propagation Eden→Lichii, file d'envoi, états d'affichage (2.2) ; second appareil, choix d'un Conflit, historique et élagage (2.3) ; pile roketlab, copie restic, GlitchTip, sondes, télémétrie (2.4) ; pilote S3 ou conteneur MinIO ; changer le comportement de la page ou de la liste d'attente (E01) ; modifier `0001_waitlist.sql` ; lire ou copier les vrais dossiers `%APPDATA%\eden` ou `%APPDATA%\lichii` (données de test synthétiques seulement) ; lancer `go test` ou un binaire sur ce PC (Defender).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E02-REQ-01, E02-REQ-02, E02-REQ-05, INV-14 | détection | `APPDATA` injecté → arbre synthétique `eden/` et `lichii/` avec `nand/user/save/0000000000000000/<UUID>/<TitleID>/`, même UUID, 2 TitleID communs | `scan` : Eden et Lichii trouvés, 2 Sauvegardes, chacune avec 2 Liaisons ; arbre identique avant/après | émulateur absent : non listé, pas d'erreur |
| E02-REQ-03 | plusieurs profils | 2 dossiers UUID sous `0000000000000000/` | `scan` demande le profil une fois (entrée injectée), le garde ; second `scan` sans question | sans choix : Sauvegardes de cet émulateur non reliées, message qui nomme `syncsave profile` |
| E02-REQ-04, E02-REQ-08 | catalogue | catalogue embarqué v0 | Adaptateurs `eden`, `lichii` valides contre `contracts/catalog/adapter.schema.json` ; clé (`switch`, TitleID en majuscules, `switch-save-fs`, `account`) | catalogue invalide : erreur au chargement |
| E02-REQ-06, E02-REQ-07, INV-1, INV-2 | fichiers interdits | dossier de sauvegarde avec `prod.keys`, `jeu.nsp`, `save.bin` | manifeste = `save.bin` seulement | archive reçue avec un chemin refusé : 422 `forbidden_file` |
| E02-REQ-09, INV-6 | manifeste | même contenu, ordre de parcours différent | même `sha256:<64 hex>` ; JSON sans champ date | — |
| E02-REQ-10, E02-REQ-14 | push, bonne base | blob envoyé, `base` = Tête (ou nulle si Sauvegarde neuve) | 200, nouvelle Tête ; Appareil d'origine, `session_duration_ms` nul (« inconnue ») et `received_at` du Service enregistrés | même Version déjà Tête : 200 sans Conflit |
| E02-REQ-11, E02-REQ-12, INV-4 | base périmée | Tête ≠ base attendue | 409 `head_changed` avec `head`, `save_id`, `conflict_id` ; Conflit ouvert ; les deux Versions et leurs blobs présents | même push répété : même Conflit, pas de doublon |
| E02-REQ-13, INV-11 | blob | `PUT /v1/blobs/{id}` | fichier `<racine>/syncsave/<joueur>/v/<2 hex>/<64 hex>.tar.zst`, écrit en temporaire puis renommé | archive ≠ id : 422 `version_mismatch`, rien d'écrit |
| E02-REQ-15 | plafond | archive ou somme des tailles > plafond | 413 `version_too_large`, rien d'écrit | — |
| E02-REQ-16, E02-REQ-17 | jetons | jeton absent ou inconnu ; jeton du Joueur B | 401 `invalid_device_token` ; B ne voit aucune Sauvegarde de A et ne peut valider un blob de A (422 `blob_missing`) | — |
| E02-REQ-18 | enrôlement | `syncsave-server admin enroll --device-name PC` | Joueur créé (ou `--player <uuid>` existant), jeton affiché une fois, seule l'empreinte en base | `--player` inconnu : sortie 1 |
| E02-REQ-19 | erreurs | toute erreur sous `/v1` (404, 405, 400, 401, 413, 422, 500) | `application/problem+json`, `code` en `snake_case` | — |
| E02-REQ-20 | API locale | appel sans jeton ; avec jeton | 401 problem ; avec jeton : même résultat que la sous-commande | adresse non loopback refusée au démarrage |
| E02-REQ-21 | instance unique | second `syncsave daemon` sur le même dossier d'état | refus, message qui nomme le dossier, sortie 1 | — |
| E02-REQ-22, OKR-6 | mesure | Eden trouvé par défaut, Lichii par `syncsave link` | état local : `eden` = `auto`, `lichii` = `manual` | — |

</intent-contract>

## Code Map

- `go.mod` -- ajouter `github.com/klauspost/compress` (zstd), `golang.org/x/sys` (verrou), `golang.org/x/text` en direct (NFC), `github.com/santhosh-tekuri/jsonschema/v6` (test du schéma). Rien d'autre.
- `cmd/syncsave-server/main.go` -- garder `run`/`serve`/`healthcheck` ; ajouter `admin enroll` ; dans `serve`, mux racine : `/v1/` → `api.New(...)`, `/` → `web.New(...)` inchangé (la limite de 16 Kio et la protection CSRF de `web` ne touchent pas `/v1`).
- `internal/server/config/config.go` -- ajouter `SYNCSAVE_BLOB_DIR` (facultatif ; vide → `/v1` répond 503 `sync_disabled`) et `SYNCSAVE_MAX_VERSION_BYTES` (défaut 512 Mio).
- `internal/server/store/` -- réutiliser `Store` (pool, `now`), `Migrate` et l'embed `migrations/*.sql` ; ajouter `migrations/0002_sync.sql` et `sync.go`. Ne pas toucher `0001` ni `store.go` hors besoin.
- `internal/server/pgtest/pgtest.go` -- réutiliser tel quel (`pgtest.Main`, `NewDatabase`) dans les tests avec Postgres.
- `internal/server/web/logging.go` -- réutiliser `NewLogger` et `RequestID` pour les journaux de l'API.
- `deploy/roketlab/compose.dev.yaml`, `Dockerfile`, `compose_test.go` -- ajouter le volume des blobs au conteneur `server` ; dossier `/var/lib/syncsave/blobs` possédé par `nonroot` dans l'image ; test « aucun MinIO ».
- `.github/workflows/ci.yml` -- jobs `go` et `docker` à garder verts.

## Tasks & Acceptance

**Execution:**
- [x] `catalog/catalog.go`, `catalog/v0/catalog.json` -- embarquer le catalogue v0 (Adaptateurs `eden`, `lichii`) -- AD-09, E02-REQ-08.
- [x] `contracts/catalog/adapter.schema.json` -- schéma JSON 2020-12 du catalogue v0 -- index des contrats.
- [x] `internal/core/adapters/` -- types, `Parse`, `Embedded`, validation ; test contre le schéma -- E02-REQ-04, E02-REQ-08.
- [x] `internal/core/scope/` -- glob `**`, liste de refus globale, `Included` -- E02-REQ-06, E02-REQ-07.
- [x] `internal/core/detect/` -- `Detect(catalog, Env)` : racines, profils, titres, racines manuelles -- E02-REQ-01, 02, 05.
- [x] `internal/core/version/` -- manifeste canonique, identifiant, archive, `VerifyArchive`, `BlobKey` -- E02-REQ-09.
- [x] `contracts/archive/version-format.md` -- format de Version (français) -- AD-04.
- [x] `internal/protocol/` -- types JSON partagés `/v1` et codes d'erreur -- AD-23.
- [x] `internal/server/blob/` (+ `fsblob/`, `blobtest/`) -- interface, pilote fichiers, suite de conformité -- E02-REQ-13.
- [x] `internal/server/store/migrations/0002_sync.sql`, `internal/server/store/sync.go` -- Joueurs, Appareils, blobs, Sauvegardes, Versions, Conflits ; `Commit` conditionnel -- E02-REQ-10, 11, 14, 16, 17, 18.
- [x] `internal/server/api/` -- handler `/v1`, authentification, problem+json, envoi vérifié du blob -- E02-REQ-12, 15, 19.
- [x] `contracts/openapi/syncsave-v1.yaml` -- OpenAPI 3.1 des routes `/v1` ; test qui compare aux routes enregistrées.
- [x] `internal/client/lock/`, `internal/client/state/`, `internal/client/service/`, `internal/client/daemon/`, `internal/client/localapi/` -- verrou, état JSON, client `/v1`, opérations, API locale -- E02-REQ-03, 20, 21, 22.
- [x] `contracts/localapi/localapi-v1.yaml` -- OpenAPI 3.1 de l'API locale ; test de correspondance.
- [x] `cmd/syncsave/main.go` -- sous-commandes `daemon`, `scan`, `profile`, `link`, `enroll`, `push`, `saves` -- E02-REQ-20.
- [x] `cmd/syncsave-server/main.go`, `internal/server/config/` -- `admin enroll`, blob dir, plafond, mux racine -- E02-REQ-18.
- [x] `internal/e2e/` -- test de bout en bout : Démon (opérations) → API réelle → Postgres + pilote fichiers -- Verify du ticket.
- [x] `deploy/roketlab/*`, `.github/workflows/ci.yml`, `.gitignore` -- volume des blobs, test sans MinIO, job `windows-latest`, compilation de `cmd/syncsave` linux/amd64 et windows/amd64 ; ignorer `/syncsave`.
- [x] Tests unitaires et d'intégration de chaque ligne de la matrice (noms dans Verification).

**Acceptance Criteria:**
- E02-REQ-20: WHEN une sous-commande s'exécute alors qu'un démon tient le verrou, the CLI shall passer par l'API locale avec le jeton du fichier d'état ; sinon elle prend le verrou et exécute l'opération dans le processus.
- E02-REQ-19: WHEN une route `/v1` inconnue est demandée au Service, the Service shall répondre 404 en `application/problem+json` avec `code` `not_found`, sans changer la réponse HTML des routes de la page.
- INV-12: WHEN `compose_test.go` lit `compose.dev.yaml`, the test shall exiger des limites sur chaque conteneur, une somme CPU ≤ 1, un volume monté sur le blob dir du `server` et aucune image MinIO.
- E02-REQ-18: WHEN `admin enroll` réussit, the Service shall stocker l'empreinte SHA-256 du jeton et jamais le jeton.
- Contrats : WHEN les tests tournent, each route enregistrée (Service et API locale) shall figurer dans son fichier OpenAPI.

## Implementation Notes

Vérifié sur ce PC : `gofmt -l .`, `go vet ./...`, `GOOS=windows go vet ./...`, les trois `go build`, `go mod tidy -diff`, `go mod verify`. Aucun test n'a tourné ici (Defender) : ils restent à confirmer dans la CI.

Décisions prises en cours de route, à valider :

- [HYPOTHÈSE : catalogue v0 avec des racines Windows seulement (`{APPDATA}/eden`, `{APPDATA}/lichii`), processus `eden.exe` et `lichii.exe`, `stability_seconds` à 10.]
- [HYPOTHÈSE : liste de refus élargie aux save states `.state1`…`.state9` et `.state.auto`, en plus des `.state`, `.ss0`–`.ss9`, `.st0`–`.st9` du plan.]
- [HYPOTHÈSE : `Store.Commit` accepte une Version quand la Tête est encore nulle, quelle que soit la base envoyée. Une Sauvegarde sans Tête n'existe qu'après une transaction interrompue : branche défensive.]
- [HYPOTHÈSE : `admin enroll` écrit ses journaux sur la sortie d'erreur, et non sur la sortie standard comme les autres commandes (AD-21), pour que la sortie standard ne porte que les identifiants et le jeton.]
- [HYPOTHÈSE : `PUT /v1/blobs/{id}` d'une archive déjà stockée pour ce Joueur lit le corps jusqu'au plafond sans le vérifier, puis répond 200. Le client reçoit ainsi une réponse propre ; un corps au-delà du plafond reçoit 413.]
- [HYPOTHÈSE : un corps JSON de plus de 64 Kio sur `POST /v1/commits` reçoit 413 `request_too_large` ; un envoi de blob a 10 minutes de délai de lecture et d'écriture.]
- [HYPOTHÈSE : `web.WithRequestID` est exporté pour que l'API réutilise l'identifiant de requête de la page ; le comportement de la page ne change pas.]
- [HYPOTHÈSE : quand plusieurs émulateurs ont exactement les mêmes profils (Eden et Lichii partagent leurs UUID), `scan` ne pose qu'une question pour eux tous.]
- [HYPOTHÈSE : une Liaison dont le dossier disparaît garde sa base et `push` la dit « absente » ; changer de profil supprime les Liaisons de l'ancien profil.]
- [HYPOTHÈSE : `push` sort en code 1 si une Liaison a échoué ; un Conflit n'est pas un échec (code 0, signalé dans la sortie).]
- [HYPOTHÈSE : l'API locale refuse un en-tête `Host` qui n'est pas loopback (403 `forbidden_host`, contre le DNS rebinding) ; ses codes propres sont `invalid_local_token`, `forbidden_host`, `not_found`, `method_not_allowed`, `request_too_large`, `internal_error`.]
- [HYPOTHÈSE : `internal/client/servicetest` est un faux Service en mémoire : les tests du Démon tournent ainsi sans Postgres dans le job `windows`, et `internal/e2e` couvre le vrai Service.]
- `lock` utilise `flock` sur Unix sauf AIX (pas de `Flock` dans `x/sys`) ; ailleurs, `errors.ErrUnsupported`.

## Plan Change Log

## Review Triage Log

### 2026-12-07 — Review pass
- verdicts: 15 findings — high 0, medium 8, low 7, false 0, maybe-false 0
- note: les correctifs ont été appliqués par la session parente, pas par le sous-agent de l'étape 3 : le relancer aurait rendu la main de façon asynchrone, ce que ce déroulé sans humain interdit, et le budget de temps était épuisé. Aucun test n'a tourné localement (Defender) ; les commandes de Verification autorisées passent après correctifs.
- findings:
  - `[medium]` `[patch]` Le contrat de l'API locale réutilise le schéma `Problem` du Service, dont `code` était un `enum` fermé sans les codes locaux (`invalid_local_token`, `forbidden_host`, `not_enrolled`…) — `code` passe à `pattern: '^[a-z][a-z0-9_]*$'` dans `contracts/openapi/syncsave-v1.yaml`, la liste des codes `/v1` va dans la description.
  - `[medium]` `[patch]` Une racine liée à la main qui n'existe plus cachait l'emplacement par défaut (INV-14) — `detect.findRoot` retombe sur les gabarits quand la racine manuelle a disparu.
  - `[medium]` `[patch]` `syncsave daemon` ne détectait rien au démarrage (E02-REQ-01, E02-REQ-22) — `runDaemon` lance `Ops.Scan` avant de servir l'API locale et journalise un résumé sans chemin.
  - `[medium]` `[defer]` Le Service garde le TitleID tel qu'envoyé ; un client non Go en minuscules dédoublerait la Sauvegarde (AD-08) — reporté dans `deferred` : choix de normalisation par famille de clé, aucun client non Go aujourd'hui.
  - `[medium]` `[patch]` `contracts/archive/version-format.md` ne fixait pas l'échappement des chaînes JSON dont dépend l'identifiant (AD-04) — la forme canonique décrit maintenant l'échappement exact de `encoding/json` (contrôles en `\u00XX` minuscule, U+2028/U+2029, sans échappement HTML).
  - `[low]` `[patch]` Le Démon journalisait en texte sans `component` (Conventions, « Journaux ») — `slog.NewJSONHandler(...).With("component", "daemon")`.
  - `[low]` `[reject]` L'erreur de `localapi.Serve` peut porter le chemin du dossier d'état dans le journal — ne survient que si l'écriture du fichier de jeton échoue au démarrage ; le corriger demande un filtrage des chemins dans les erreurs, plus qu'une correction directe.
  - `[medium]` `[reject]` `push` n'applique ni le refus d'un rétrécissement ni la durée de stabilité (AD-07), et la suite de cas fixes du moteur manque — hors de l'intention : E02-REQ-34, E02-REQ-35 et le moteur à trois points appartiennent à la story 2.2 (matrice de couverture de l'epic, S2).
  - `[low]` `[reject]` La branche `head == nil` de `Store.Commit` accepte n'importe quelle base — inatteignable : une Sauvegarde n'est créée que dans `Commit`, qui lui donne sa Tête dans la même transaction, et la voie du Conflit exige une Tête ; corriger ajouterait une branche pour un état impossible.
  - `[low]` `[patch]` Des noms de BIOS courants passaient la liste de refus (`gba_bios.bin`, `IPL.bin`, `dc_boot.bin`, `PSXONPSP660.BIN`) — `scope.Denied` refuse tout nom contenant `bios` en `.bin`/`.rom`, plus `ipl.bin`, `dc_boot.bin`, `dc_flash.bin`, `psxonpsp660.bin`.
  - `[medium]` `[patch]` Un profil unique était enregistré comme choix du joueur, donc un second profil apparu plus tard n'était jamais demandé (E02-REQ-03) — `chooseProfile` utilise le profil unique sans l'enregistrer.
  - `[low]` `[defer]` Le test de contrat de l'API locale compare à une liste de routes tenue à la main — reporté dans `deferred` (E04 étend cette API).
  - `[medium]` `[patch]` La vérification acceptait une fenêtre zstd de 64 Mio par envoi, contre 256 Mo de mémoire pour le conteneur (INV-12) — fenêtre plafonnée à 8 Mio au décodage, et l'encodeur du Démon la fixe à 8 Mio.
  - `[low]` `[patch]` Le faux Service `servicetest` déréférençait une Tête nulle quand la base n'était pas nulle — il applique la même règle que `Store.Commit`.
  - `[low]` `[patch]` Commentaires Go en français (`[HYPOTHÈSE …]`, `[DÉCISION DÉLÉGUÉE …]`) contre la règle « code en anglais » — traduits en anglais dans `localapi.go`, `service.go`, `state.go`, `detect.go`, `blob.go`, `sync.go`.

## Design Notes

**Contraintes d'exécution (impératives).** Une règle ASR de l'informatique bloque tout exécutable fraîchement compilé sur ce PC : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner (pas de WASM sous Node, pas de copie de binaires, pas de réglage Defender, pas d'exécution par un autre interpréteur). Seules les commandes de Verification tournent ici ; les tests tournent dans la CI GitHub. Ne pas commiter et ne jamais pousser : le parent commite. Données de test synthétiques seulement (TitleID et contenus inventés, arbres créés sous `t.TempDir()`). Ordre de travail, chaque étape laissant l'arbre compilable : Cœur (`catalog`, `internal/core/*`, `internal/protocol`) → Service (`blob`, `store`, `api`, `cmd/syncsave-server`) → Démon (`internal/client/*`, `cmd/syncsave`) → `internal/e2e`, contrats, Compose, CI. Les interfaces ci-dessous sont fixées : Service et Démon peuvent être confiés en parallèle à des sous-tâches bornées une fois le Cœur et `internal/protocol` écrits.

**Catalogue v0** (`format_version: 0`) : `{format_version, catalog_version, min_daemon_version, adapters[]}` ; Adaptateur : `id`, `display_name`, `system`, `format_family`, `key_family` (`switch-title-id`), `translation_strategy` (`eden_profile_uuid`), `slot` (`account`), `roots` (clé GOOS → gabarits `{APPDATA}/eden`, `{APPDATA}/lichii`), `save_layout` (`nand/user/save/0000000000000000/{profile}/{title_id}`), `profile_pattern` (`^[0-9A-Fa-f]{32}$`), `title_pattern` (`^[0-9A-Fa-f]{16}$`), `save_patterns` (`["**"]`), `processes` (`windows: ["eden.exe"]`…), `stability_seconds`. Validation Go : `save_layout` ne commence pas par `nand/system` et ne contient aucun segment `keys`.

**Détection** : `detect.Env{OS string; Getenv func(string) string; ManualRoots map[string]string}`. Racine = gabarit développé par `Getenv` (variable vide → racine ignorée), `filepath.FromSlash`. Lecture seule (`os.Stat`, `os.ReadDir`), jamais `MkdirAll`. Profils : dossiers qui suivent `profile_pattern`, sauf l'UUID tout à zéro (espace appareil) [HYPOTHÈSE : sauvegardes « appareil » hors MVP]. Méthode `auto` si trouvé par gabarit, `manual` si par `ManualRoots`.

**Périmètre** : `scope.Denied(rel)` (insensible à la casse) : noms `prod.keys`, `title.keys`, `dev.keys`, extension `.keys` ; segments `keys`, `firmware`, `registered`, `nand/system` ; extensions de ROM et d'images (`.nsp .nsz .xci .xcz .nca .ncz .nro .nso .kip .iso .cso .chd .cue .gdi .rvz .gcm .gcz .wbfs .wia .wad .3ds .cia .nds .gba .gbc .gb .sfc .smc .nes .n64 .z64 .v64`), BIOS (`bios*.bin`, `scph*`), save states (`.state`, `.ss0`–`.ss9`, `.st0`–`.st9`). `.bin` et `.dat` restent permis : beaucoup de sauvegardes Switch en portent [HYPOTHÈSE]. Liens symboliques et fichiers non réguliers ignorés.

**Manifeste et archive** (`contracts/archive/version-format.md`) : chemins relatifs en `/`, NFC (`golang.org/x/text/unicode/norm`), triés par octets ; JSON canonique `{"format":"syncsave-manifest-v1","files":[{"path":…,"size":…,"sha256":…}]}` (encodage Go, `SetEscapeHTML(false)`, sans espace, sans date). Identifiant = `sha256:` + hex de ces octets. Archive = zstd(tar) : `manifest.json` (octets canoniques) puis `files/<path>` dans l'ordre du manifeste, mode 0644, mtime 0, uid/gid 0 ; `WriteArchive` rehache chaque fichier en copiant et échoue si le contenu a changé. `VerifyArchive(r, id, max)` : premier membre `manifest.json` ≤ 4 Mio, empreinte = id, réencodage canonique identique, chemins valides (ni `..`, ni absolu, ni `\`, NFC) et non refusés, au moins un fichier, somme des tailles ≤ max, chaque membre conforme (nom, taille, empreinte), aucun membre en trop, flux zstd lu jusqu'au bout. `BlobKey(player, id)` = `syncsave/<player>/v/<hex[0:2]>/<hex>.tar.zst`.

**BlobStore** : `Put(ctx, key, r) (int64, error)` atomique (temporaire voisin + `fsync` + renommage ; une erreur de `r` n'en laisse aucune trace), `Get` (→ `ErrNotFound`), `Stat`, `Delete` ; clé validée (segments `[a-z0-9._-]`, ni `..` ni vide). `blobtest.Run(t, func(t) blob.Store)` : aller-retour, réécriture idempotente, échec du lecteur sans trace, clé manquante, clés invalides, `Put` concurrents sur la même clé. Le pilote fichiers la passe ; tout pilote futur devra la passer.

**Envoi vérifié** (API) : `http.MaxBytesReader(max)` ; `Content-Length` > max → 413 tout de suite ; le corps passe à `Put` par un lecteur qui l'écrit aussi dans un `io.Pipe` lu par `VerifyArchive` dans une goroutine ; à l'EOF du corps, le lecteur attend le verdict et renvoie son erreur au lieu d'`io.EOF`, donc `Put` n'engage rien ; la goroutine vide le pipe en cas d'échec, `CloseWithError` sur toute sortie anticipée. Délai de lecture prolongé par `http.ResponseController` (10 min) pour cette route.

**Routes `/v1` du Service** : `GET /v1/device` ; `PUT /v1/blobs/{version_id}` → `{version_id, compressed_bytes, size_bytes, file_count}` (201, ou 200 si déjà là) ; `POST /v1/commits` `{key:{system,title_id,format_family,slot}, version_id, base_version_id|null, session_duration_ms|null}` → 200 `{save_id, head}` ou 409 problem avec `head`, `save_id`, `conflict_id` ; `GET /v1/saves` → `{saves:[{save_id,key,head,open_conflicts:[{conflict_id,base_version_id,opened_at,versions:[…]}]}]}`. `VersionInfo` = `{version_id, parent_version_id, device_id, session_duration_ms, received_at, size_bytes}`. Problem : `{type:"about:blank", title, status, code, detail}` + extensions. Codes : `invalid_device_token`, `not_found`, `method_not_allowed`, `invalid_request`, `invalid_version_id`, `version_mismatch`, `forbidden_file`, `empty_version`, `version_too_large`, `request_too_large`, `blob_missing`, `head_changed`, `sync_disabled`, `internal_error`.

**Schéma `0002_sync.sql`** : `players(id, created_at)` ; `devices(id, player_id, name, token_sha256 bytea UNIQUE, created_at)` ; `blobs(player_id, version_id, compressed_bytes, size_bytes, file_count, created_at, PK(player_id, version_id))` ; `saves(id, player_id, system, title_id, format_family, slot, head_version_id NULL, created_at, updated_at, UNIQUE(player_id, system, title_id, format_family, slot))` ; `versions(save_id, version_id, player_id, parent_version_id NULL, device_id, session_duration_ms NULL, size_bytes, received_at, PK(save_id, version_id))` ; `conflicts(id, player_id, save_id, base_version_id NULL, head_version_id, incoming_version_id, status CHECK ('open','resolved'), opened_by_device_id, opened_at)` + index unique partiel `(save_id, head_version_id, incoming_version_id) WHERE status='open'`. UUIDv7 en `uuid`, dates posées par `Store.now`.

**`Store.Commit`** (une transaction) : blob du Joueur requis (sinon `ErrBlobMissing`) ; `INSERT saves … ON CONFLICT DO NOTHING` puis `SELECT … FOR UPDATE` ; `INSERT versions … ON CONFLICT DO NOTHING` (immuable) ; si Tête = version → succès sans changement ; si Tête `IS NOT DISTINCT FROM` base → `UPDATE saves SET head_version_id … WHERE id=$ AND head_version_id IS NOT DISTINCT FROM $base` (seul endroit qui écrit une Tête, 1 ligne exigée) ; sinon Conflit (réutilisé s'il existe) et `ErrHeadChanged{Head, ConflictID}` après `COMMIT`. Chaque requête filtre sur `player_id`. La création concurrente aboutit à une seule Sauvegarde et un Conflit.

**Démon** : dossier d'état `--state-dir`, sinon `SYNCSAVE_STATE_DIR`, sinon `%LOCALAPPDATA%\SyncSave` (Windows) ou `$XDG_STATE_HOME/syncsave`, `~/.local/state/syncsave`. `state.json` écrit en temporaire + renommage, 0600 : `server_url`, `device_token`, `device_id`, `player_id`, `profiles{adapter:uuid}`, `manual_roots{adapter:path}`, `bindings[{adapter, profile_id, title_id, base_version_id}]`, `detections{adapter:"auto"|"manual"}` [HYPOTHÈSE : JSON au lieu de SQLite (AD-02) tant que l'état reste petit ; SQLite arrive avec la file d'envoi de 2.2]. Verrou `syncsave.lock` : `LockFileEx` (Windows), `flock` (Unix), non bloquant → `lock.ErrLocked`. `syncsave daemon --listen 127.0.0.1:47820` [HYPOTHÈSE : port par défaut] : refuse une adresse non loopback, écrit `localapi.addr` et `localapi.token` (32 octets aléatoires, 0600), les supprime à l'arrêt. API locale (Bearer) : `POST /v1/scan`, `POST /v1/profiles`, `POST /v1/links`, `POST /v1/enroll`, `POST /v1/push`, `GET /v1/saves`, mêmes problem+json. `daemon.Ops` porte chaque opération ; l'API locale et la CLI l'appellent. `enroll --server URL --token-file F|-` vérifie par `GET /v1/device` ; HTTP seulement vers une adresse loopback [HYPOTHÈSE]. `push` : pour chaque Liaison reliée, manifeste (vide → ignorée), identifiant = base → « à jour », sinon archive dans `<état>/tmp`, `PUT` blob, commit avec la base de la Liaison ; 200 → base mise à jour ; 409 → résultat « conflit » sans toucher la base ; erreur → « échec » avec sa cause. `session_duration_ms` nul hors session. `cmd/syncsave` : `run(args, deps{Stdin, Stdout, Stderr, Getenv, GOOS})` pour les tests (GOOS `windows` + `APPDATA` temporaire sous Linux). Client : en-tête `SyncSave-Client: syncsave/<version> (<goos>/<goarch>)`.

**Enrôlement** : `admin enroll --device-name N [--player UUID]` ; sans `--player`, crée un Joueur [HYPOTHÈSE : explicite plutôt que « le seul Joueur existant »] ; jeton `ssd_` + base64url(32 octets), affiché une fois sur la sortie standard avec les identifiants.

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic
- `go build ./...`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...`, `CGO_ENABLED=0 GOOS=windows go build ./...` -- expected: succès
- `go mod tidy -diff`, `go mod verify` -- expected: aucun écart, modules vérifiés
- CI GitHub (après le push de l'utilisateur ; `go test` interdit sur ce PC) : job `go` (`go test -count=1 ./...` dont `TestEmbeddedCatalogMatchesSchema`, `TestDetectEdenAndLichii`, `TestDetectCreatesNothing`, `TestManifestExcludesKeysAndROMs`, `TestManifestIDIgnoresOrder`, `TestFSBlobConformance`, `TestCommitStaleBaseOpensConflict`, `TestAPIUnknownTokenIs401`, `TestOpenAPIDescribesRoutes`, `TestE2EScanPushConflict`, `TestComposeFilesDeclareLimits`, `TestDevStackHasBlobVolumeAndNoMinIO`) ; job `windows` (tests du Cœur, du Démon et de `cmd/syncsave`) ; job `docker` -- expected: tout vert, sous ~10 minutes.

**Manual checks (if no CLI):**
- Verify du ticket, par le fondateur sur son PC une fois la CI verte : pile de dev lancée, `syncsave-server admin enroll` dans le conteneur, `syncsave enroll`, `syncsave scan` (Eden, Lichii, 2 jeux), `syncsave push`, `syncsave saves` (Tête lisible), push à base périmée → 409 et Conflit à deux Versions.

## Auto Run Result

Status: built

**Résumé.** Squelette de bout en bout de E02 : Cœur Go (catalogue v0 embarqué avec `eden` et `lichii`, détection en lecture seule par racine `APPDATA` injectée, liste de refus et motifs, manifeste canonique, identifiant `sha256:`, archive tar+zstd vérifiable), Démon `syncsave` (état local JSON atomique, verrou d'instance, API locale `127.0.0.1` à jeton, sous-commandes `daemon`, `scan`, `profile`, `link`, `enroll`, `push`, `saves`), Service étendu (`/v1` en RFC 9457, jetons d'Appareil hachés, `PUT /v1/blobs` vérifié en flux, `POST /v1/commits` à validation conditionnelle, Conflit à deux Versions, `GET /v1/saves`, `admin enroll`, migration `0002`), `BlobStore` avec pilote fichiers et suite de conformité, contrats, volume des blobs sans MinIO, job CI Windows.

**Fichiers.**
- `catalog/` : catalogue v0 embarqué.
- `internal/core/{adapters,scope,detect,version}` : Cœur.
- `internal/protocol`, `internal/buildinfo`, `internal/synthtest` : types partagés, version, arbres synthétiques de test.
- `internal/server/blob/{,fsblob,blobtest}` : interface, pilote fichiers, suite de conformité.
- `internal/server/store/{sync.go,migrations/0002_sync.sql}` : Joueurs, Appareils, blobs, Sauvegardes, Versions, Conflits.
- `internal/server/api` : handler `/v1`.
- `internal/server/config`, `cmd/syncsave-server` : blob dir, plafond, `admin enroll`, mux racine.
- `internal/client/{lock,state,service,servicetest,daemon,localapi}`, `cmd/syncsave` : Démon.
- `internal/e2e`, `internal/contracttest` : bout en bout, correspondance des contrats.
- `contracts/{openapi,localapi,catalog,archive}` : contrats.
- `deploy/roketlab/{compose.dev.yaml,Dockerfile,compose_test.go}`, `.github/workflows/ci.yml`, `.gitignore`.

**Revue.** Une passe Quick, 15 constats : 10 correctifs (6 medium, 4 low), 2 reportés (TitleID côté Service, medium ; liste de routes de l'API locale, low), 3 rejetés (chemin dans un journal d'échec rare ; rétrécissement et stabilité, story 2.2 ; branche `head == nil` inatteignable). Détail dans le Review Triage Log.

**Revue de suivi recommandée : oui.** Six correctifs medium ont été appliqués après la revue, sans qu'aucun test ne tourne : en particulier la détection lancée au démarrage de `syncsave daemon` (effet sur `TestCommandsGoThroughTheRunningDaemon` et `TestSecondDaemonIsRefused`), le profil unique non enregistré (effet sur les tests de `scan`), et la fenêtre zstd à 8 Mio (effet sur `TestArchiveRoundTrip` et `TestVerifyArchiveRejects`). Une passe après le premier run vert de la CI les confirmerait.

**Vérification faite sur ce PC** (après correctifs) : `gofmt -l .` sans sortie ; `go vet ./...` et `GOOS=windows go vet ./...` sans diagnostic (types des tests compris) ; `go build ./...`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...`, `CGO_ENABLED=0 GOOS=windows go build ./...` réussis ; `go mod tidy -diff` sans écart ; `go mod verify` : all modules verified. Aucun test exécuté ici (règle Defender) : la matrice est couverte par des tests écrits, dont l'exécution revient à la CI (jobs `go`, `windows`, `docker`).

**Risques résiduels.**
- Tous les tests restent à exécuter par la CI ; des échecs sont possibles, surtout sous Windows (verrou, renommage, fichiers temporaires) et dans les tests avec Postgres embarqué.
- Les deux fichiers OpenAPI n'ont été validés que par relecture ; `TestOpenAPIDescribesRoutes` les analysera dans la CI.
- La pile Compose n'a jamais été lancée (volume des blobs possédé par `nonroot` à confirmer par `docker compose up`).
- Le Verify manuel du ticket (pile de dev, `admin enroll`, `scan`, `push`, 409) reste à faire par le fondateur.

## Revue de suivi (2026-12-07)

Sept constats d'une revue de suivi, tous corrigés, chacun avec un test qui échouerait sans le correctif. Aucun test n'a tourné sur ce PC (règle Defender) : la CI les exécutera.

1. **(Important) Un second profil effaçait la base des Liaisons et ouvrait un faux Conflit** (`internal/client/daemon/daemon.go`, commit `b3d5234`). Le scan ne retire plus une Liaison que si un *autre* profil est choisi ; tant que le choix est en attente, la Liaison est gardée et la Sauvegarde reste listée et envoyée. Les bases des Liaisons écartées sont gardées par (Adaptateur, profil, titre) dans un nouveau champ d'état `kept_bases`, compatible avec les états existants : P → Q → P retrouve la base de P. Test : `TestSecondProfileKeepsTheBases` (push, second profil, choix, base H envoyée sans Conflit, puis aller-retour P → Q → P).
2. **(Important) `VerifyArchive` acceptait du contenu hors manifeste sans borne** (`internal/core/version/{version.go,guard.go}`, commit `f5243e0`). Refus de tout en-tête tar non canonique : type autre que fichier régulier, liens, sparse, mode autre que 0644, mtime autre que 0, uid/gid, uname/gname, en-têtes GNU, enregistrements PAX autres qu'un unique `path`. Travail borné : 6 143 octets lus au plus par en-tête, données exactes de chaque membre, remplissage final ≤ 64 Kio de zéros, octets compressés ≤ 1 Mio + 9/8 des octets produits. Les trames zstd sautables sont refusées par un balayage structurel avant que le décodeur ne les voie (klauspost/compress v1.20.5, dernière version publiée, imprime encore sans condition sur ces trames). Tests : `TestVerifyArchiveRejectsNonCanonical` (trame sautable en tête et en fin, déluge de trames vides, en-tête PAX, nom long GNU, liens symbolique et physique, sparse, mode, mtime, uid, gid, uname, gname, données après la fin) et cas positifs (préfixe USTAR, nom non ASCII, chemins longs en PAX). Contrat `contracts/archive/version-format.md` mis à jour.
3. **(Mineur) Clés de blob immuables (AD-12)** (`internal/server/blob/fsblob`, commit `8dbc96a`). Le pilote fichiers ne renomme plus par-dessus une clé existante : fichier temporaire, puis `os.Link`, puis suppression du temporaire ; une clé déjà présente rend la taille stockée sans erreur. La suite `blobtest` l'exige désormais : `KeysAreImmutable` (seconde écriture d'un autre contenu sans effet, premier contenu intact) et `ConcurrentPutsOnTheSameKey` renforcé (un seul contenu intact, tailles cohérentes).
4. **(Mineur) Au plus 3 archives vérifiées et stockées en même temps** (`internal/server/api`, commit `35d50a4`). Constante `maxConcurrentUploads = 3` dans le paquet `api`, sans nouvelle variable de configuration ; au-delà, attente dans le contexte de la requête, puis 503 RFC 9457 au code stable `too_many_uploads` avec `Retry-After`. Test : `TestConcurrentUploadsAreBounded` (trois envois bloqués, le quatrième reçoit 503, puis un envoi valide passe en 201). Contrat OpenAPI mis à jour.
5. **(Mineur) Liste de refus durcie et fichiers exclus comptés** (`internal/core/scope`, `internal/core/version`, `internal/client/daemon`, `cmd/syncsave`, commit `9b86506`). Ajout de `.tik` ; `.bin`/`.rom` refusés comme BIOS seulement si le nom commence par `bios` ou si un dossier s'appelle `bios` (`symbiosis.bin` passe) ; points et espaces finaux retirés avant le test d'extension (`prod.keys.`, `prod.keys ` refusés). Le résultat de push donne le nombre de fichiers exclus par Sauvegarde (`excluded_files` dans l'API locale, ligne de la sous-commande), sans aucun chemin. Tests : cas refusés et admis ajoutés à `TestDenied`, `TestManifestExcludesKeysAndROMs` (8 exclus), `TestPushScopeEmptyAndAbsent`, `TestPushReportsExcludedFiles`.
6. **(Mineur) API locale sur un port libre** (`internal/client/localapi`, `cmd/syncsave`, commit `3160beb`). Adresse par défaut `127.0.0.1:0` au lieu de 47820 ; la CLI lit déjà `localapi.addr`. Tests adaptés (`TestListenRefusesNonLoopback`, `TestCommandsGoThroughTheRunningDaemon` sans `--listen`) ; `contracts/localapi/localapi-v1.yaml` mis à jour.
7. **(Mineur) Journaux du Démon datés en `ts`** (`cmd/syncsave/main.go`, commit `3160beb`). Même `ReplaceAttr` que le Service (clé `ts`, RFC 3339 en UTC), fonction recopiée sans toucher au paquet `web`. Test : `TestCommandsGoThroughTheRunningDaemon` vérifie chaque ligne de journal.

**Décisions à valider par l'utilisateur.**
- [HYPOTHÈSE : une archive dont le chemin ne tient pas en USTAR (non ASCII ou trop long) garde un en-tête PAX à unique enregistrement `path`, au lieu d'un refus de tout PAX : le format d'écriture l'émet déjà pour ces chemins, que le manifeste autorise. Faut-il plutôt interdire ces chemins dans le manifeste ?]
- [HYPOTHÈSE : réécrire une clé de blob déjà présente ne fait rien et répond sans erreur, pour que deux envois identiques simultanés ne finissent pas en 500. Un refus explicite serait-il préférable ?]
- [HYPOTHÈSE : l'attente d'une place d'envoi est plafonnée à 30 secondes en plus du contexte de la requête, parce qu'en HTTP/1.1 ce contexte n'est pas annulé tant que le corps n'est pas lu. Ce délai convient-il ?]
- [HYPOTHÈSE : seul un dossier nommé exactement `bios` (casse ignorée) marque un BIOS ; `mybios.bin` passe désormais. Faut-il élargir ?]
- [HYPOTHÈSE : tant que le joueur n'a pas choisi entre deux profils, les Liaisons existantes restent envoyées sous l'ancien profil. Faut-il plutôt suspendre leur envoi jusqu'au choix ?]
- [HYPOTHÈSE : le nombre de fichiers exclus compte tous les fichiers réguliers refusés par la liste dans le dossier de la Sauvegarde, qu'ils correspondent ou non aux motifs de l'Adaptateur ; les dossiers refusés sont parcourus pour compter, sans lire leur contenu.]

**Hors de cette passe.** Règle de portabilité des chemins Windows (avant la story 2.2) ; ACL réservée au propriétaire pour un `--state-dir` personnalisé sous Windows.

**Vérification faite sur ce PC.** `gofmt -l .` sans sortie ; `go vet ./...`, `GOOS=linux go vet ./...` et `GOOS=windows go vet ./...` sans diagnostic ; `go build ./...`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...`, `CGO_ENABLED=0 GOOS=windows go build ./...` réussis ; `go mod tidy -diff` sans écart ; `go mod verify` : all modules verified. Tests à exécuter par la CI (jobs `go`, `windows`, `docker`).

**Risques résiduels.** L'assistant de test qui fabrique des en-têtes tar à la main et la garde zstd face au décodeur klauspost n'ont jamais tourné ; `os.Link` doit être confirmé sur le runner Windows et sur le volume Docker des blobs.
