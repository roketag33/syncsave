---
title: "Chaque sauvegarde est reliée au bon jeu, ou présentée à confirmer"
type: feature
ticket: '3'
created: '2026-12-09'
status: built
baseline_revision: '6502309695c286cac60c7b5910cbdf55e2ffaa05'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - contracts/catalog/adapter.schema.json
  - AGENTS.md
warnings: [oversized]
deferred:
  - "Revue de suivi, L2 : après deux renommages (X→Y puis X→Z), la Liaison sous Y reste signalée absente ; seule la Liaison sous la référence propre X est retirée. Inoffensif (la Version en file sous Y reste retenue, INV-3), atteignable seulement avec la 3.5."
  - "Revue de suivi, constat 6 : la règle game_names / min_daemon_version est vérifiée par catalog-tool sign et verify, pas par syncsave-server admin publish-catalog."
---

<intent-contract>

## Intent

**Traces:** E03-REQ-28, E03-REQ-29, E03-REQ-30, E03-REQ-31, E03-REQ-32, E03-REQ-33, E03-REQ-34, E03-REQ-35, E03-REQ-36 ; INV-1, INV-6 ; OKR-6

**Problem:** Le Démon relie une Sauvegarde Switch à son TitleID sans jamais savoir de quel Jeu il s'agit : aucun nom n'est porté par le catalogue, aucun modèle d'identité à trois niveaux n'existe, le joueur ne peut ni confirmer, ni nommer, ni ignorer une Sauvegarde, et le Service ne garde aucune liaison confirmée à partager entre ses Appareils.

**Approach:** Cœur : paquet `internal/core/identity` (niveaux, résolution), catalogue de noms `game_names` dans le format d'Adaptateur (embarqué et signé). Démon : chaque Sauvegarde détectée passe par la résolution d'identité avant la liaison ; une identité seulement proposée ou une Sauvegarde ignorée ne devient pas une Liaison ; opérations `Games`, `ConfirmGame`, `IgnoreGame`, `UnignoreGame`, `GamesTick` ; API locale, commande `syncsave games`. Service : migration `0009`, routes `GET`/`PUT /v1/game-bindings` filtrées sur le Joueur du jeton.

## Boundaries & Constraints

**Always:** INV-1 : une Sauvegarde ignorée ou à l'identité seulement proposée ne fait partir aucun fichier et n'en reçoit aucun (pas de Liaison, entrée de file non envoyée) ; INV-6 : l'identité vient du chemin (TitleID), du contenu (empreinte de ROM, 3.5) ou du choix du joueur, jamais d'une date ; l'ordre des liaisons fusionnées ne lit aucune horloge d'Appareil (`updated_at` vient du Service, informatif). La clé canonique d'une Sauvegarde Switch ne change pas : le TitleID reste le niveau 1 ; un nom manquant ne retient pas l'envoi. Les textes du joueur passent par `i18n` (`catalog.unknown_title`, AD-22) ; l'API locale expose la clé et ses arguments. Données synthétiques seulement (TitleID de `synthtest`, noms inventés). `CGO_ENABLED=0`, aucune nouvelle dépendance. Code, identifiants et commentaires en anglais ; documents en français.

**Never:** empreinte de ROM réelle ni adaptateur RetroArch (3.5), serials de Dolphin, PCSX2, PPSSPP (3.6), portages (3.4) ; écran ECR-13, ECR-16, ECR-25 (E04) ; changer la clé d'une Sauvegarde existante ou le comportement des Sauvegardes Switch de E02 ; envoyer une Sauvegarde ignorée au Service ; envoyer l'action « ignorer » au Service ; modifier `catalog/v0/catalog.json` ; reformater, déplacer ou renommer quoi que ce soit dans les fichiers partagés (`cmd/syncsave/main.go`, `cmd/syncsave-server/main.go`, `internal/server/api/api.go`, `internal/protocol/protocol.go`, `internal/client/daemon/daemon.go`, `internal/client/localapi/*.go`, `internal/client/servicetest/servicetest.go`, `internal/client/state/state.go`, les deux contrats YAML, `.github/workflows/ci.yml`) : ajouts localisés en fin de bloc seulement ; une migration autre que `0009_game_bindings.sql` ; lancer `go test`, `go run` ou un binaire construit sur ce PC, ou contourner la règle Defender ; commiter, pousser, changer de branche.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E03-REQ-28 | trois niveaux | `identity.Resolve` : identifiant interne ; sans lui mais empreinte simulée ; sans les deux mais liaison confirmée ; rien que la proposition | niveau `internal_id`, puis `rom_hash`, puis `confirmed`, puis `proposed` (retenue) ; une liaison confirmée ne remplace jamais un niveau plus fort | — |
| E03-REQ-29 | nom connu | catalogue en usage avec `game_names` qui nomme `synthtest.TitleA` ; Sauvegarde Eden de TitleA | `GET /v1/games` : `status: identified`, `name`, `name_source: catalog` ; `syncsave games` et `syncsave saves` affichent le nom | — |
| E03-REQ-30 | TitleID inconnu | Sauvegarde Eden de `synthtest.TitleB`, absent des noms | `status: to_confirm`, `game_id` = TitleB, `message: {key: catalog.unknown_title, args: {titleid: TitleB}}`, `held: false` ; Liaison créée et Version envoyée au `sync` | — |
| E03-REQ-31 | noms à distance | Démon ouvert ; catalogue signé v2 publié au vrai Service avec un nom pour TitleB | après acceptation, TitleB `identified` avec ce nom, sans redémarrage ni nouvelle version | catalogue refusé : noms inchangés |
| E03-REQ-32 | identité proposée | Sauvegarde dont la preuve n'a que `Proposed` (crochet de test) | aucune Liaison, aucun `PUT /v1/blobs` ni commit pour elle ; `status: to_confirm`, `held: true`, `level: proposed` ; après `ConfirmGame`, liée et envoyée au `sync` suivant | — |
| E03-REQ-33 | confirmer puis nommer | `POST /v1/games/confirm` sans nom, puis avec `name` | `PUT /v1/game-bindings` envoyé chaque fois ; la seconde remplace la première au Service ; `status: identified`, `name_source: player` | Service injoignable : voir ligne hors réseau |
| E03-REQ-34 | liaisons gardées | deux Joueurs sur le vrai Service | `GET /v1/game-bindings` ne rend que les liaisons du Joueur du jeton | corps invalide : 400 `invalid_request` ; plus de 5000 liaisons : 409 `too_many_game_bindings` |
| E03-REQ-35 | liaison partagée | second Démon du même Joueur, même TitleB | après `GamesTick`, TitleB `identified` avec le nom donné, jamais `to_confirm` ; une Sauvegarde retenue chez lui devient liée sans question | — |
| E03-REQ-36 | ignorer | `POST /v1/games/ignore` sur TitleB à confirmer | Liaisons de TitleB retirées (bases gardées dans `kept_bases`), aucune Version envoyée, aucune écriture quand la Tête de l'autre Appareil change ; listée `status: ignored` ; `unignore` la relie avec sa base | ignorer un Jeu `identified` : 409 `game_not_to_confirm` |
| hors réseau | confirmation hors réseau | Service arrêté, `ConfirmGame` | liaison appliquée tout de suite (`confirmation_pending: true`), envoyée au premier `GamesTick` après le retour du réseau, puis `confirmation_pending: false` | — |
| validation | requêtes fausses | nom vide après espaces avec `name` fourni, > 128 caractères ou caractère de contrôle ; `game_id` différent du TitleID d'une Sauvegarde Switch ; référence inconnue ; référence présente sous deux systèmes sans `system` | 400 `invalid_request` ; 409 `game_identity_fixed` ; 404 `game_not_found` ; 409 `ambiguous_game` | rien n'est écrit |
| INV-2, AD-09 | noms invalides au catalogue | `game_names` avec une famille de clé inconnue, un identifiant mal formé ou un nom vide | `adapters.Parse` refuse (`invalid_catalog` au Démon, à `catalog-tool verify` et à la publication) | catalogue courant gardé |

</intent-contract>

## Code Map

- `catalog/v0/catalog.json`, `catalog/catalog.go` -- catalogue embarqué v1 ; ne pas toucher (aucun nom embarqué, voir Design Notes).
- `internal/core/adapters/adapters.go` -- `Catalog`, `Parse` (DisallowUnknownFields), `validate`, `KnownKeyFamilies` (`knownKeyFamilies`), `Adapter.MatchTitle`, `CanonicalTitle`. Ajouter `GameNames` et `Name`. Tests : `adapters_test.go` (`mutate`, `compileSchema`).
- `contracts/catalog/adapter.schema.json` -- ajouter `game_names` ; `contracts/catalog/signed-catalog.md` ne change pas.
- `internal/core/detect/detect.go` -- `Result`, `Emulator.Saves` (`Save{ProfileID, TitleID, Dir, Key}`), `Parents` ; ne pas changer.
- `internal/client/daemon/daemon.go` -- `Executor` (ajouter 4 méthodes en fin d'interface), `Ops` (ajouter des champs en fin de struct), `New`, `detect` (seul point d'entrée de la détection pour tout le moteur : `detectRecovered`, `SetProfile`, `ConfirmShrink`, conflicts.go, prepare.go), `bind` (Liaisons, `KeptBases`), `findSave`, `saveDir`, `chooseProfile`, `client`, `newClient`, `OpError`, `opErr`.
- `internal/client/daemon/sync.go` -- `run` (détecte puis `bind`), `collect`, `flush` (envoie toute `st.Queue`), `Status`, `Tick`, `retryEvery` (30 s), `Config.PollEvery`.
- `internal/client/daemon/catalog.go` -- modèle de `CatalogTick` (rythme monotone, `catChecked`, `catLast`) ; `receiveCatalog` relance détection et liaison : les noms suivent `o.cat` sans autre travail.
- `internal/client/daemon/export_test.go` -- y ajouter le crochet de test de l'identité proposée.
- `internal/client/daemon/{daemon_test.go,catalog_test.go}` -- `fixture`, `newFixtureWith(t, cat)`, `reopen`, `enroll`, `enrollToken`, `sync`, `state`, `fakeClock`, `newCatalogFixture`, `catalogtest.Catalog`/`Edit`/`Sign`.
- `internal/client/state/state.go` -- `State` (ajouter 2 champs en fin de struct) ; `Load` refuse un champ inconnu, donc nouveaux champs `omitempty`.
- `internal/client/service/{service.go,account.go}` -- `Client.do`, `metadata`, `postJSON`, `ProblemError`, `IsCode`.
- `internal/client/servicetest/servicetest.go` -- `Service` (champs en fin de struct), `New` (enregistrer 2 routes après `GET /v1/catalog`), `auth` (donne le `device` et son `player`), `Calls`, `Down`, `Up`.
- `internal/client/localapi/{localapi.go,client.go}` -- table `routes`, `Handler` (mux), `decode`, `s.answer`, `writeProblem`, `Client` (`var _ daemon.Executor`).
- `internal/protocol/account.go` -- `CleanDeviceName` : modèle de validation d'un nom (UTF-8, sans contrôle).
- `internal/server/api/api.go` -- `Options` (ajouter `GameBindings` en fin), `routes`, table `handlers`, `server` ; ne pas changer l'interface `Store` (le faux store de `limit_test.go`).
- `internal/server/api/catalog.go` -- modèle d'un magasin optionnel dans `Options`.
- `internal/server/store/{catalog.go,store.go,migrate.go}` -- `Store{pool, now}`, `pgx.BeginFunc`, migrations embarquées numérotées.
- `cmd/syncsave-server/main.go` -- `serve` : `api.Options{..., Catalogs: st}` → ajouter `GameBindings: st`.
- `cmd/syncsave/main.go` -- `usage`, `run` (switch des commandes), `runLoop` (`catalogTick` au démarrage et à chaque tour), cas `saves` de `runCommand`, `printSaves`, `describeKey`, `fail`, `executor`, `stateDir`, `parse`.
- `internal/e2e/{e2e_test.go,catalog_test.go,twodevices_test.go}` -- `startService` (ajouter `GameBindings: st`), `enroll`, `fakeClock`, `newDaemonClock` ; `servercatalog.Publish`.
- `internal/contracttest` -- `CheckOpenAPI` compare routes et contrats (les deux fichiers YAML).
- `i18n/` -- un fichier par langue ; `i18n_test.go` exige les mêmes clés et arguments dans `en`, `fr`, `es` et interdit les mots de marque (`switch`, `nintendo`…).

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/identity/identity.go` (+ `identity_test.go`) -- niveaux, `Ref`, `Evidence`, `Binding`, `Identity`, `Resolve` -- E03-REQ-28.
- [x] `internal/core/adapters/adapters.go`, `contracts/catalog/adapter.schema.json` (+ tests) -- `game_names`, validation, `Name` -- E03-REQ-29, E03-REQ-31, INV-2.
- [x] `i18n/en/catalog.json`, `i18n/fr/catalog.json`, `i18n/es/catalog.json` -- `catalog.unknown_title` (textes d'EXPERIENCE.md, argument `{titleid}`) -- AD-22.
- [x] `internal/protocol/games.go` -- types et validation d'une liaison, code `too_many_game_bindings` (nouveau fichier ; `protocol.go` inchangé) -- E03-REQ-33, E03-REQ-34.
- [x] `internal/server/store/migrations/0009_game_bindings.sql`, `internal/server/store/games.go` (+ `games_test.go`) -- `PutGameBinding`, `GameBindings`, plafond -- E03-REQ-34.
- [x] `internal/server/api/games.go` (+ `games_test.go`), `internal/server/api/api.go` (ajouts) -- `Options.GameBindings`, `GET`/`PUT /v1/game-bindings` -- E03-REQ-33, E03-REQ-34.
- [x] `cmd/syncsave-server/main.go` -- `GameBindings: st` dans `serve` (une ligne).
- [x] `contracts/openapi/syncsave-v1.yaml` -- route `/v1/game-bindings`, schémas `GameBinding`, `GameBindingRecord`, `GameBindingsResponse`, codes.
- [x] `internal/client/state/state.go` (champs), `internal/client/state/games.go` (types) (+ test de relecture d'un `state.json` sans eux).
- [x] `internal/client/service/games.go` (+ test) -- `GameBindings`, `PutGameBinding`.
- [x] `internal/client/servicetest/games.go`, `servicetest.go` (ajouts) -- liaisons par Joueur, `GameBindings(player)`.
- [x] `internal/client/daemon/games.go` (+ `games_test.go`), `daemon.go` (ajouts), `export_test.go` -- filtre d'identité dans `detect`, opérations, `GamesTick`, saut des entrées ignorées dans `flush` -- E03-REQ-28 à E03-REQ-36.
- [x] `internal/client/localapi/games.go` (+ test), `localapi.go` (ajouts), `contracts/localapi/localapi-v1.yaml` -- 4 routes.
- [x] `cmd/syncsave/games.go` (+ `games_test.go`), `main.go` (ajouts) -- `syncsave games …`, noms dans `syncsave saves`, `gamesTick` dans la boucle.
- [x] `internal/e2e/games_test.go`, `internal/e2e/e2e_test.go` (une ligne) -- Verify du ticket à deux Démons sur le vrai Service, et E03-REQ-31.

**Acceptance Criteria:**
- E03-REQ-29: WHEN `syncsave saves` liste une Sauvegarde d'un TitleID nommé par le catalogue en usage, the CLI shall afficher ce nom à côté du TitleID.
- E03-REQ-30: WHEN `syncsave games` liste un TitleID absent du catalogue de noms, the CLI shall afficher le message `catalog.unknown_title` (anglais) avec ce TitleID et l'état « to confirm ».
- E03-REQ-33: WHEN le joueur lance `syncsave games confirm <TitleID> --name <nom>`, the Daemon shall garder la liaison et l'envoyer au Service par `PUT /v1/game-bindings`.
- E03-REQ-35: WHEN le Démon de la boucle démarre puis toutes les 15 min monotones, the Daemon shall demander au Service les liaisons confirmées du Joueur et les appliquer sans question.
- Verify du ticket: WHEN le test e2e tourne dans la CI, the test shall montrer sur deux Démons du même Joueur, avec le vrai Service, TitleA nommé par le catalogue, TitleB « à confirmer », puis TitleB nommé par le joueur sur le premier et affiché nommé sur le second sans question.
- Contrats: WHEN les tests tournent, each route du Service et de l'API locale shall figurer dans son fichier OpenAPI.

## Implementation Notes

- `bind` ne range pas la base d'une Sauvegarde retenue dans `KeptBases` : il garde une Liaison dont le dossier a disparu (`save_absent`). `identify` (daemon/games.go) déplace donc lui-même vers `KeptBases`, par `keepBase`, les Liaisons d'une Sauvegarde retenue ou ignorée qui ont une base ; `bind` n'est pas modifié.
- Nom : vide permis (aucun nom), fait seulement d'espaces refusé (`invalid_request`), sinon débarrassé de ses espaces aux bouts (`protocol.CleanGameName`).
- `UnignoreGame` rend la liste des Jeux (`GamesResult`), car la Sauvegarde a pu disparaître ; `Tick` ne relance plus une file qui ne contient que des entrées ignorées (`sendableQueue`).
- CLI : les drapeaux de `syncsave games confirm|ignore|unignore` peuvent suivre la référence (`parseInterleaved`) ; `printSavesNamed` réutilise `printSaves` ligne par ligne et insère le nom entre guillemets après le TitleID.
- Contrats : `too_many_game_bindings` ajouté à la liste des codes de `Problem` ; codes du Démon de la story 3.3 ajoutés à la description des erreurs de l'API locale.
- Aucun test lancé sur ce poste (règle ASR) : seules les commandes de Verification ont tourné, toutes vertes.
- Correctifs de revue appliqués par la session parente (budget dépassé, sous-agent non réengagé) :
  - `identify` remplit `o.held`, l'ensemble des clés de Liaison dont les Versions en file ne partent pas : Sauvegarde retenue, ignorée, ou liée depuis à un autre Jeu, moins les clés qu'une Sauvegarde liée utilise. `flush` et `sendableQueue` (devenue méthode) consultent `queueHeld`.
  - `sendBinding` traite aussi 408 et 429 comme réessayables.
  - `mergeBindings` garde les liaisons locales non en attente que le Service n'a pas : une confirmation refusée reste sur l'Appareil, puisque le Service n'a pas de route de suppression.
  - `adopt` vide `GameBindings` quand l'Appareil passe à un autre Joueur ; `IgnoredGames` reste, car il est propre à l'Appareil.
  - Dans `games()`, un Jeu retenu par l'un de ses émulateurs devient `to_confirm`, avec la question si le nom manque.
  - La CLI affiche l'identifiant d'un Jeu identifié sans nom, et non la question.
  - Le paragraphe d'erreurs du contrat local est restauré, et les codes de la 3.3 sont ajoutés dans une phrase en fin de paragraphe.
  - Tests ajoutés : `TestQueuedVersionOfAHeldSaveWaits` (daemon), `games_internal_test.go` (`mergeBindings`, `adopt`), `TestAPIGameBindingsLimit` (api), et un cas dans `TestGamesCommand` (CLI).

## Plan Change Log

- 2026-12-09, à la fusion dans main : la migration `0009_game_bindings.sql` est renumérotée `0007_game_bindings.sql`, première version libre après `0006`, pour que les versions restent contiguës. Les mentions de `0009` plus bas désignent ce fichier.

## Review Triage Log

### 2026-12-09 — Review pass
- verdicts: 10 findings — high 0, medium 3, low 7, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` Les Versions en file d'une Sauvegarde retenue (proposée, en collision) ou dont le TitleID a été remappé partent quand même : `flush` ne sautait que les ignorées. — Correctif : `o.held` est rempli par `identify` (clés Ref et GameID retenues, Ref remappée, moins les clés actives), puis consulté par `flush` et `sendableQueue` via `queueHeld`. Test `TestQueuedVersionOfAHeldSaveWaits`.
  - `[medium]` `[patch]` Une confirmation refusée par le Service (4xx) se perd en silence : `Pending=false`, puis `mergeBindings` abandonnait la liaison locale absente du Service. — Correctif : 408 et 429 restent en attente ; `mergeBindings` garde les liaisons locales non en attente absentes du Service. Test `TestMergeBindingsKeepsARefusedConfirmation`.
  - `[medium]` `[patch]` `adopt` ne vidait pas `GameBindings` au changement de Joueur : les confirmations du Joueur A partaient sur le compte de B. — Correctif : `st.GameBindings = nil` dans la branche « autre Joueur » d'`adopt`. Test `TestAdoptAnotherPlayerDropsTheGameBindings`.
  - `[low]` `[reject]` `syncsave saves` n'affiche le nom que pour les Sauvegardes présentes sur cet Appareil. — Le correctif demande une nouvelle surface d'API (noms des Jeux du Joueur côté Service) ; le cas que le ticket vérifie, une Sauvegarde présente sur l'Appareil, est couvert. Noté en risque résiduel.
  - `[low]` `[patch]` La CLI affichait « Which game is this? » pour un Jeu `identified` sans nom. — Correctif : un Jeu identifié sans nom montre son identifiant ; cas ajouté dans `TestGamesCommand`.
  - `[low]` `[patch]` Dans `games()`, un Jeu à plusieurs émulateurs pouvait porter `held: true` avec `status: identified`. — Correctif : la branche fusionnée pose `to_confirm`, et `Message` si le nom manque.
  - `[low]` `[reject]` La migration `0009` fait échouer `TestEmbeddedMigrations`, puisque les versions ne se suivent pas après `0006`. — Voulu : le numéro est imposé par l'orchestrateur et sera renuméroté à la fusion. Noté en risque résiduel.
  - `[low]` `[patch]` Le paragraphe `info.description` du contrat local partagé était réécrit sur place. — Correctif : texte d'origine restauré, codes de la 3.3 ajoutés dans une phrase en fin de paragraphe. Dans l'OpenAPI, l'ajout de `too_many_game_bindings` en fin de l'énumération en prose de `Problem` est gardé : c'est un ajout d'un mot en fin de liste, inévitable.
  - `[low]` `[patch]` Aucun test API ne couvrait le 409 `too_many_game_bindings`. — Correctif : `TestAPIGameBindingsLimit`, avec un faux `GameBindingStore` qui rend `ErrTooManyGameBindings`.
  - `[low]` `[reject]` `queue_length` compte les entrées ignorées ou retenues. — Ces entrées attendent réellement dans la file (INV-3) : les compter dit la vérité au joueur.

### Revue de suivi indépendante (Opus, xhigh)

- verdicts : 7 constats et 3 latents — medium 1, low 6 (dont `prepare` en medium), latents 3 ; tous corrigés, deux restes notés sous `deferred`.
- base : `main` au commit `0d74c1a`, migration `0007_game_bindings.sql` inchangée.
- constats :
  - `[medium]` `[patch]` 1. Une confirmation refusée en 404, 405 ou 501 n'était jamais partagée, et la CLI affichait « Game confirmed » sans réserve.
    - Correctif : `sentOf` classe la réponse du `PUT`.
      - 400, 409 `too_many_game_bindings`, 413 et 422 sont des refus définitifs : `Pending` passe à false et le code du refus va dans `state.GameBinding.Refused` (`omitempty`).
      - 404, 405 et 501 viennent d'un Service plus ancien : la confirmation reste en attente. `o.gamesOld` fait alors repartir l'envoi au rythme de `PollEvery`, et non toutes les 30 s.
      - Tout autre statut (5xx, 401, 403, 408, 429, autre 409) reste en attente.
    - `GameResult.ConfirmationRefused` (`confirmation_refused`, un `Message`) porte la clé `catalog.confirmation_refused_limit`, ou `catalog.confirmation_refused` avec l'argument `code`. Les clés existent en en, fr et es.
    - La CLI affiche « Game confirmed on this device only », puis la raison. `syncsave games` montre l'état et la raison.
    - Une nouvelle confirmation efface le refus.
    - Contrat local mis à jour, client de bureau régénéré.
    - Tests : `TestRefusedConfirmationStaysOnThisDevice`, `TestOldServiceKeepsTheConfirmationPending`, `TestSentOfClassifiesTheAnswers`, `TestMergeBindingsKeepsTheRefusal`, `TestGamesCommandShowsARefusedConfirmation`.
  - `[low]` `[patch]` 2. `GamesTick` gardait `o.mu` pendant le `PUT` et le `GET`.
    - Correctif : motif du catalogue.
      - `beginGamesCheck`, sous verrou : rythme, client, Joueur, jeton, liaisons de départ et confirmations en attente.
      - `exchange`, sans verrou : les `PUT`, puis le `GET`.
      - `endGamesCheck`, sous verrou : relit l'état ; si le Joueur ou le jeton a changé, rien n'est appliqué. Sinon, applique chaque résultat, puis fusionne la liste.
    - Si une confirmation a changé les liaisons pendant l'appel, la liste n'est pas fusionnée : elle peut être plus ancienne. Le `GamesTick` suivant la relit aussitôt.
    - Une confirmation de `ConfirmGame` a pu arriver au Service avant l'ancienne envoyée par `GamesTick`. Elle repasse alors en attente : le dernier choix du joueur gagne.
    - `gamesLast` reste posé au début de l'essai, comme `catLast`, pour qu'un second essai ne parte pas pendant le premier.
    - Le faux Service offre trois crochets de test : `HoldNextGameBindings`, `FailNextGameBinding` et `RefuseGameBindings`.
    - Tests : `TestSlowGameBindingsDoNotDelayOperations` (un `prepare` et `Games` passent pendant l'appel) et `TestConfirmationDuringASlowTickWins`.
  - `[low]` `[patch]` 3. Après un changement de Joueur, les liaisons arrivaient jusqu'à 15 min trop tard.
    - Correctif : le rythme de `GamesTick` est tenu par Joueur. `o.gamesPlayer` note le Joueur du dernier essai ; un autre Joueur rend l'essai dû aussitôt.
    - Cela couvre les trois appels d'`adopt` (enrôlement, création de compte, appairage) sans changer sa signature dans `daemon.go`, fichier partagé.
    - Test : `TestAnotherPlayerReadsItsGameBindingsAtOnce`.
  - `[low]` `[patch]` 4. `Resolve` renvoyait vers `syncsave sync` pour une Version que la file retient.
    - Correctif : `unsentVersion` relance la détection. Si chaque Version en file de la Sauvegarde est retenue, le message renvoie vers `syncsave games unignore <ref>` pour une Sauvegarde ignorée, ou vers `syncsave games confirm <ref>` pour une Sauvegarde à l'identité retenue.
    - Le code reste `unsent_version`.
    - Test : `TestResolveWithAnIgnoredQueuedVersionNamesUnignore`.
  - `[low]` `[patch]` 5. Les noms laissaient passer des caractères invisibles.
    - Correctif : `protocol.validateGameName` (Service et Démon) et `adapters.ValidGameName` (catalogue) refusent aussi les catégories Cf, Zl et Zp, et exigent un caractère graphique qui n'est pas une espace.
    - La migration 0007 n'est pas modifiée : la validation Go suffit.
    - Contrats et schéma de catalogue décrits.
    - Tests avec `string(rune(0x200B))`, `0x202E`, `0xFEFF`, `0x2028` et `0x2029` : `TestGameNameRefusesInvisibleCharacters` (protocole), `TestAPIGameBindingsInvisibleName` (Service), `TestConfirmRefusesAnInvisibleName` (Démon) et `TestGameNamesRefuseInvisibleCharacters` (catalogue).
  - `[low]` `[patch]` 6. Un catalogue avec `game_names` est refusé par les Démons d'avant la 3.3 comme `invalid_catalog`, et non `daemon_too_old`.
    - Correctif : `adapters.GameNamesMinDaemon` et `Catalog.CheckGameNamesDaemon`. `catalog-tool sign` et `verify` refusent, avec `game_names_need_newer_daemon`, un catalogue qui porte `game_names` sous cette version.
    - Documenté dans l'aide de `catalog-tool` et dans la description de `game_names` du schéma.
    - Test : `TestGameNamesNeedANewerDaemon`.
  - `[low]` `[patch]` 7. Deux écarts de contrat.
    - `client.test.ts` envoie `{system, ref, name}` à `confirmGame`, et `{system, ref}` à `ignoreGame` et `unignoreGame`, sans `as never`.
    - L'OpenAPI ne rend plus `name` requis dans `GameBinding` (absent vaut vide). `GameBindingRecord` le garde requis, puisque le Service le rend toujours.
    - Test Service : un corps sans `name` est gardé.
- latents (atteignables avec la 3.5) :
  - `[medium]` `[patch]` L1. La file sous une Liaison dépendait seulement de la clé.
    - Correctif : `QueueEntry.Ref` (`omitempty`, un ancien `state.json` se relit) note la référence du dossier à la mise en file (`refOf`). `o.idents` garde, par (Adaptateur, profil, référence), le Jeu résolu et la retenue.
    - `queueHeld` retient une entrée dont la Sauvegarde se résout aujourd'hui vers un autre Jeu, ou est retenue. Une entrée sans `Ref`, ou dont la Sauvegarde n'est plus détectée, est jugée par sa clé, comme avant.
    - `enqueue` ne remplace plus l'entrée d'un autre dossier sous la même clé : elle attend à part (INV-3).
    - Tests : `TestRenamedSaveLeavesNoGhostAndItsQueueFollowsIt` et `TestQueueHeldFollowsTheReference`.
  - `[low]` `[patch]` L2. Une Liaison fantôme restait après un renommage.
    - Correctif : après la boucle d'`identify`, la Liaison sous la référence propre d'une Sauvegarde renommée part dans `KeptBases` (`retire`), sauf si une autre Sauvegarde utilise cette clé.
    - Une Liaison sans base qui tient un coffre, une écriture en attente ou un Conflit reste en place (INV-3, INV-7).
    - Reste : la Liaison sous un Jeu confirmé plus tôt (X→Y→Z) reste signalée absente, voir `deferred`.
  - `[low]` `[patch]` L3. La collision ne protégeait que si la vraie Sauvegarde était active.
    - Correctif : une Sauvegarde dont le Jeu est sa propre référence prend sa clé même retenue ou ignorée.
    - Test : `TestConfirmedGameDoesNotTakeTheKeyOfAHeldSave`.
- hypothèses à soumettre :
  - `[HYPOTHÈSE : aucune version du Démon n'a été publiée avant la 3.3 ; la première publiée, 0.1.0, lit game_names (GameNamesMinDaemon)]`.
  - `[HYPOTHÈSE : refuser toute la catégorie Cf écarte aussi ZWJ et ZWNJ, utiles à certaines écritures et aux suites d'emoji ; à rouvrir si un nom réel en a besoin]`.
  - `[HYPOTHÈSE : un Service plus ancien est relancé au rythme de PollEvery (15 min), et un refus non explicite (401, 403, autre 409) reste réessayé toutes les 30 s]`.
- vérification locale : `gofmt`, `go vet` (linux, windows), `go mod tidy -diff`, `go mod verify`, `go build` et les trois compilations croisées passent. Dans `apps/desktop`, `npm ci`, `npm run generate`, `typecheck`, `lint` et `vitest` (144 tests) passent. Les tests Go tournent dans la CI (règle ASR).

## Design Notes

**Contraintes d'exécution (impératives).** Racine : le worktree `C:\Users\AlexandreSarrazin\Documents\syncsave\.claude\worktrees\agent-a58eb87926515af1d` (branche `worktree-agent-a58eb87926515af1d`) ; y écrire chaque fichier par un chemin absolu, ne rien écrire ailleurs, ne pas changer de branche, ne pas commiter. Une règle ASR bloque tout exécutable fraîchement compilé : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner (pas de WASM, pas de copie de binaires, pas de réglage Defender, pas d'autre interpréteur). Seules les commandes de Verification tournent ici ; les tests tournent pour la première fois dans la CI : les écrire complets, horloge simulée, sans attente réelle, et les relire avec soin. Toute édition contenant des `\` passe par Edit ou Write, jamais par un heredoc. Ordre, arbre compilable à chaque étape : Cœur → i18n → protocol → Service (migration, store, api, main, OpenAPI) → client (state, service, servicetest) → Démon → API locale, contrat local → CLI → e2e. Budget : environ 40 minutes ; si le temps manque, livrer dans cet ordre en gardant l'arbre vérifié et dire ce qui manque.

**Identité** (`internal/core/identity`). Constantes `LevelInternalID = "internal_id"`, `LevelROMHash = "rom_hash"`, `LevelConfirmed = "confirmed"`, `LevelProposed = "proposed"`. `type Ref struct{ System, Ref string }` (json `system`, `ref`) : nomme une Sauvegarde de la même façon sur tous les Appareils (pour Switch : le TitleID canonique). `type Evidence struct{ Ref Ref; KeyFamily, InternalID, ROMHash, Proposed string }`. `type Binding struct{ Ref Ref; GameID, Name string }`. `type Names interface{ Name(keyFamily, gameID string) (string, bool) }`. `type Identity struct{ GameID, Level, Name, NameSource string; ToConfirm, Held bool }` avec `NameSource` ∈ `catalog`, `player`, `""`. `Resolve(e Evidence, names Names, confirmed *Binding) Identity` : `GameID`/`Level` = `InternalID`, sinon `ROMHash`, sinon `confirmed.GameID` (non vide), sinon `Proposed` avec `Held = true` (`GameID` peut être vide). Nom : `confirmed.Name` s'il est non vide (`player`), sinon `names.Name(KeyFamily, GameID)` (`catalog`), sinon vide. `ToConfirm` = `Held` ou (`Name == ""` et `confirmed == nil`). `names` peut être nil.

**Catalogue de noms.** `Catalog.GameNames map[string]map[string]string` json `game_names,omitempty` : famille de clé → identifiant canonique → nom. Validation dans `Catalog.validate` : famille connue (`knownKeyFamilies`) ; pour `switch-title-id`, identifiant `^[0-9A-F]{16}$` ; nom = `strings.TrimSpace(nom)`, 1 à 128 runes, UTF-8 valide, sans `unicode.IsControl`. `func (c *Catalog) Name(keyFamily, gameID string) (string, bool)`. Schéma : propriété `game_names`, `additionalProperties: false`, `properties.switch-title-id` objet à `propertyNames` `^[0-9A-F]{16}$` et valeurs chaînes 1 à 128. Aucun nom embarqué : `catalog/v0/catalog.json` reste tel quel ; `[HYPOTHÈSE : la liste réelle viendra d'une base publique de TitleID dont la licence permet la redistribution (par exemple une base communautaire du type « titledb », licence non vérifiée), sinon des jeux du fondateur ; elle arrive par le catalogue signé ; l'utilisateur choisit la source]`.

**Démon : filtre d'identité.** `o.detect(st)` garde sa signature et applique `o.identify(st, found)` au résultat de `detect.Detect` ; `o.detectRaw` garde l'ancien corps pour `Games`. `identify` : pour chaque Sauvegarde `s` d'un émulateur d'Adaptateur `a`, `ev := o.evidence(a, s)` (`Ref{a.System, s.TitleID}` ; `InternalID = s.TitleID` pour `switch-title-id`, sinon `Proposed = s.TitleID` ; si `o.proposeOnly != nil && o.proposeOnly(a.ID, s.TitleID)`, `InternalID` vide et `Proposed = s.TitleID`) ; `id := identity.Resolve(ev, o.cat, binding)` où `binding` vient de `st.GameBindings` par `Ref` ; une Sauvegarde ignorée (`st.IgnoredGames`) ou `id.Held` est retirée de `emu.Saves` (ni liée ni trouvée : `bind` met la base de son ancienne Liaison dans `KeptBases`, `collect` et `propagate` ne la voient pas) ; si `id.GameID != s.TitleID`, `s.TitleID` et `s.Key.TitleID` prennent `id.GameID` (`s.Dir` inchangé) ; un `GameID` qui collisionne avec une autre Sauvegarde du même émulateur et du même profil garde la Sauvegarde retenue (journal Warn sans chemin). `emu.Parents` et `emu.Profiles` ne changent pas. `flush` saute une entrée de file dont `(système de l'Adaptateur, TitleID)` est ignorée (elle reste en file, INV-3). `o.proposeOnly func(adapter, ref string) bool` : champ non exporté, posé par `export_test.go` (`SetProposeOnly(o *Ops, f func(adapter, ref string) bool)`), seule source d'une identité proposée avant la 3.5.

**Démon : opérations** (`games.go`, sous `o.mu`, état sauvé par `o.save`). `GamesResult{Games []GameResult}` (jamais nil). `GameResult{System, Ref, GameID (omitempty), Level, Name (omitempty), NameSource (omitempty), Status, Held, Key *protocol.SaveKey (omitempty), Adapters []string, Message *Message (omitempty), ConfirmationPending}` ; `Message{Key string; Args map[string]string}` ; statuts `identified`, `to_confirm`, `ignored` (l'ignoré prime). Un Jeu par `Ref`, pour les Sauvegardes des profils choisis (`chooseProfile`) ; `Key` (système, `GameID`, `o.cat.SaveFamily`, slot) quand ni retenu ni ignoré ; `Message = {catalog.unknown_title, {titleid: GameID ou Ref}}` quand le nom manque et le statut est `to_confirm`. Tri par système puis `Ref`. `Games(ctx)` : aucun appel au Service. `ConfirmGame(ctx, GameRequest{System, Ref, GameID, Name})` : Jeu trouvé (`Ref` comparé sans casse ; `game_not_found`, `ambiguous_game`) ; `Name` nettoyé (vide permis, sinon 1 à 128 runes sans contrôle : `invalid_request`) ; `GameID` canonisé par `a.CanonicalTitle` après `a.MatchTitle` (`invalid_request`) ; si la preuve a `InternalID` ou `ROMHash` et `GameID` en diffère : `game_identity_fixed` ; `GameID` vide → celui de la résolution (vide et retenu : `invalid_request`). Range `state.GameBinding{…, Pending: true}` (remplace la même `Ref`), retire la `Ref` de `IgnoredGames`, détecte et lie à nouveau, sauve, puis, si enrôlé, tente `PUT` (délai `ServiceTimeout`) : succès → `Pending = false` ; transport ou 5xx ou 401 → reste en attente ; autre 4xx → `Pending = false`, journal Warn avec le code. `IgnoreGame(ctx, GameRef)` : seulement un Jeu `to_confirm` (`game_not_to_confirm` sinon ; idempotent s'il est déjà ignoré), ajoute à `IgnoredGames`, détecte et lie, jamais envoyé. `UnignoreGame` : retire (idempotent, même si la Sauvegarde n'est plus là), détecte et lie. `GamesTick(ctx)` (hors `Executor`) : rien avant l'enrôlement ; dû au premier appel du processus, puis `PollEvery` après la dernière tentative, ou `retryEvery` s'il reste une liaison en attente ; envoie les liaisons en attente dans l'ordre (arrêt au premier échec réseau), puis `GET` et fusion : la liste du Service remplace les liaisons non en attente, une liaison en attente locale garde la place de sa `Ref` ; si l'ensemble change, détecte et lie à nouveau ; un Service injoignable n'est pas une erreur rendue. Codes nouveaux : `CodeGameNotFound = "game_not_found"` (404), `CodeAmbiguousGame = "ambiguous_game"` (409), `CodeGameIdentityFixed = "game_identity_fixed"` (409), `CodeGameNotToConfirm = "game_not_to_confirm"` (409) ; leur statut HTTP est posé par les gestionnaires de `localapi/games.go`, sans toucher `statusOf`.

**État.** `State.GameBindings []GameBinding` json `game_bindings,omitempty` et `State.IgnoredGames []GameRef` json `ignored_games,omitempty`, ajoutés en fin de struct avec un commentaire « come with story 3.3 » ; types dans `state/games.go` : `GameRef{System, Ref}`, `GameBinding{System, Ref, GameID, Name (omitempty), Pending (omitempty)}`. `[HYPOTHÈSE du ticket : « Ignorer » vaut pour cet Appareil, se défait par l'API locale et n'est pas envoyé]`.

**Service.** `0009_game_bindings.sql` : `game_bindings(player_id uuid REFERENCES players(id), system text CHECK (system ~ '^[a-z0-9]{1,32}$'), ref text CHECK 1..64, game_id text CHECK 1..64, name text NOT NULL DEFAULT '' CHECK (char_length(name) <= 128), device_id uuid NOT NULL REFERENCES devices(id), updated_at timestamptz NOT NULL, PRIMARY KEY (player_id, system, ref))`, commentaire en tête comme `0006`. `store.GameBindingInput{PlayerID, DeviceID, System, Ref, GameID, Name}`, `store.GameBindingRecord{…, UpdatedAt}` ; `PutGameBinding` dans une transaction qui verrouille la ligne du Joueur (`SELECT … FROM players WHERE id = $1 FOR UPDATE`), refuse une nouvelle `Ref` au-delà de `MaxGameBindings = 5000` (`ErrTooManyGameBindings`), sinon `INSERT … ON CONFLICT (player_id, system, ref) DO UPDATE`, `updated_at = s.now().UTC()` (le dernier écrit l'emporte, ordre du Service) ; `GameBindings(ctx, playerID)` triées par système puis `ref`. `protocol/games.go` : `GameBinding{System, Ref, GameID, Name}` (json `system`, `ref`, `game_id`, `name`), `Validate()` (système `^[a-z0-9]{1,32}$`, `ref` et `game_id` `^[0-9A-Za-z._-]{1,64}$`, nom déjà nettoyé : 0 à 128 runes, UTF-8, sans contrôle, sans espace aux bouts), `GameBindingRecord{GameBinding; UpdatedAt time.Time}` (json `updated_at`), `GameBindingsResponse{Bindings []GameBindingRecord}`, `CodeTooManyGameBindings`, `MaxGameNameRunes = 128`. API : `Options.GameBindings GameBindingStore` (interface `PutGameBinding`, `GameBindings`) ; nil → 503 `sync_disabled` ; `PUT` : JSON strict (`DisallowUnknownFields`, `maxJSONBytes`), `Validate` → 400 `invalid_request`, plafond → 409 `too_many_game_bindings`, succès 200 `GameBindingRecord` ; `GET` → 200 `GameBindingsResponse` (jamais nil). `[HYPOTHÈSE : plafond de 5000 liaisons par Joueur, contre un Appareil abusif]`.

**Rythme.** `[HYPOTHÈSE : les liaisons confirmées sont lues au démarrage de la boucle puis toutes les 15 min monotones (PollEvery, rythme du flux des changements), et une liaison en attente est renvoyée toutes les 30 s (retryEvery)]`. `cmd/syncsave` : `gamesTick(ctx, ops, logger)` dans `games.go`, appelé dans `runLoop` juste après chaque `catalogTick` (deux lignes ajoutées).

**API locale.** Routes en fin de table et de mux : `GET /v1/games`, `POST /v1/games/confirm` (`GameRequest`), `POST /v1/games/ignore` et `POST /v1/games/unignore` (`GameRefRequest{system?, ref}`, `ref` requis : 400 sinon). Gestionnaires, types de requête et méthodes du `Client` dans `localapi/games.go`. Les quatre méthodes s'ajoutent en fin d'interface `Executor` (les faux exécuteurs des tests embarquent l'interface et compilent tels quels).

**CLI.** `syncsave games` (liste), `syncsave games confirm <ref> [--name N] [--game-id G] [--system S]`, `syncsave games ignore <ref> [--system S]`, `syncsave games unignore <ref> [--system S]` ; jamais `syncsave confirm` (pris par E02). Ligne par Jeu : nom ou, s'il manque, `i18n` anglais de `catalog.unknown_title` ; puis l'état (`identified`, `to confirm`, `ignored`, `held: not synchronised until you confirm`, `confirmation waiting to be sent`). Dans le cas `saves` de `runCommand`, remplacer seulement l'appel `printSaves(d.Stdout, res)` par `printSavesNamed(d.Stdout, res, names)` (défini dans `games.go`, noms tirés de `exec.Games`, ignorés en cas d'erreur) qui garde chaque ligne `…: Head sha256:…` et insère le nom après le TitleID. Lignes d'aide ajoutées juste avant `syncsave help`.

**Tests à écrire** (noms indicatifs). `identity` : `TestResolveLevelsInOrder` (table), `TestResolveNames`, `TestResolveToConfirm`. `adapters` : `TestGameNames` (valide, famille inconnue, identifiant faux, nom vide ou trop long), l'embarqué valide toujours et contre le schéma. `store` : `TestGameBindings` (insertion, remplacement, isolement de deux Joueurs, plafond avec `MaxGameBindings` atteint par insertion SQL directe). `api` : `TestAPIGameBindings` (401 sans jeton, 503 sans magasin, 400 champ inconnu ou nom à contrôle, PUT puis GET, autre Joueur vide). `service` : aller-retour avec `httptest`. `state` : relecture d'un `state.json` sans les champs nouveaux. Démon (`servicetest`, horloge simulée) : `TestGamesNamesFromTheCatalogue`, `TestUnknownTitleIsToConfirmAndStillSynced`, `TestProposedIdentityIsHeld` (aucun `PUT /v1/blobs` pour elle), `TestConfirmThenRenameSendsBinding`, `TestConfirmOfflineIsSentLater`, `TestSecondDeviceAppliesBinding` (deux fixtures, `servicetest.Token` et `Token2`), `TestIgnoredGameIsNeitherSentNorWritten`, `TestUnignoreRestoresTheBase`, `TestConfirmValidation`, `TestGamesTickRhythm`, `TestReceivedCatalogueNamesAGame`. API locale : routes et aller-retour avec faux exécuteur, statuts des codes. CLI : `TestGamesCommand`, `TestSavesShowsGameName`. e2e : `TestE2EGameConfirmedOnOneDeviceIsNamedOnTheOther` (Verify du ticket) et `TestE2ESignedCatalogueNamesAGame` (E03-REQ-31, clé de test générée).

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (tests compris)
- `go mod tidy -diff` puis `go mod verify` -- expected: aucun écart ; all modules verified
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, puis `./cmd/syncsave` en linux/amd64 et en windows/amd64 -- expected: succès
- CI GitHub après la fusion (`go test` interdit sur ce PC) : jobs verts, dont les tests nommés ci-dessus -- expected: aucun `FAIL` ; `TestEmbeddedMigrations` attend des versions contiguës et échoue tant que `0009` n'est pas renumérotée à la fusion.

## Auto Run Result

Status: built

Passée à `built` le 2026-12-09, après sa revue de suivi et la CI verte sur `main` (70ba71d : jobs Go, Windows, Compose, Desktop et Nextcloud).

**Ce qui est construit.** L'identité des Jeux à trois niveaux (AD-08) est en place.
- Le Cœur `identity.Resolve` classe chaque Sauvegarde : identifiant interne (TitleID Switch), empreinte de ROM (prête pour la 3.5), liaison confirmée, ou identité seulement proposée, retenue jusqu'à confirmation.
- Le catalogue signé porte des noms de Jeux (`game_names`, validés et décrits dans le schéma). Un Jeu sans nom est « à confirmer » et porte la question `catalog.unknown_title` en en, fr et es.
- Une Sauvegarde retenue ou ignorée n'est ni liée, ni envoyée, ni écrite (INV-1). Sa base est gardée (`KeptBases`) et sa file attend (INV-3).
- La confirmation passe par l'API locale (`/v1/games…`) et la CLI `syncsave games [confirm|ignore|unignore]`. Elle s'applique tout de suite sur l'Appareil, puis part au Service (`PUT /v1/game-bindings`, table `game_bindings`, migration `0009`, plafond de 5000).
- Les autres Appareils l'appliquent sans question à leur `GamesTick` : au démarrage, puis toutes les 15 min monotones, ou toutes les 30 s s'il reste un envoi en attente.
- `syncsave saves` affiche le nom après le TitleID.

**Fichiers.** 41 fichiers par rapport à `6502309`, plus `games_internal_test.go` :
- Cœur : `internal/core/identity/*`, `internal/core/adapters/names*.go`, `adapters.go`, `contracts/catalog/adapter.schema.json`, `i18n/*/catalog.json` ;
- protocole : `internal/protocol/games*.go` ;
- Service : `internal/server/store/games*.go` et la migration `0009`, `internal/server/api/games*.go` et `api.go`, `cmd/syncsave-server/main.go`, `contracts/openapi/syncsave-v1.yaml` ;
- client : `internal/client/{state,service,servicetest}/games*.go` et leurs fichiers de base ;
- Démon : `internal/client/daemon/games*.go`, `daemon.go`, `sync.go`, `export_test.go` ;
- API locale : `internal/client/localapi/games*.go`, `localapi.go`, `contracts/localapi/localapi-v1.yaml` ;
- CLI : `cmd/syncsave/games*.go`, `main.go` ;
- e2e : `internal/e2e/games_test.go`, `e2e_test.go`.

**Revue (quick, 10 constats).**
- 7 corrigés : 3 medium (file d'une Sauvegarde retenue, confirmation refusée perdue, liaisons gardées au changement de Joueur) et 4 low (libellé CLI, statut d'un Jeu à plusieurs émulateurs, contrat local réécrit sur place, test du 409).
- 3 rejetés : nom absent de `syncsave saves` pour une Sauvegarde d'un autre Appareil (demande une nouvelle API), `0009` non contiguë (voulu, renumérotée à la fusion), `queue_length` qui compte les entrées en attente (vrai au sens d'INV-3).
- 0 différé.

**Nouvelle revue recommandée : oui** (3 medium corrigés, 4 low). Risque nommé : les correctifs de la file retenue (`o.held`, `queueHeld` dans `flush` et `Tick`) et de la fusion des liaisons (`mergeBindings`, 408 et 429) ont été écrits après la revue dans la session parente, sans être exécutés. Leur interaction avec `flush`, `bind` et `KeptBases` n'a jamais tourné.

**Vérification** (poste local ; `go test` est interdit par la règle ASR). Toutes les commandes passent, en dernier après les correctifs :
- `gofmt -l .` ne sort rien ;
- `go vet ./...` et `GOOS=windows go vet ./...` passent ; vet compile aussi les tests ;
- `go mod tidy -diff` passe, et `go mod verify` répond « all modules verified » ;
- `CGO_ENABLED=0 go build ./...` passe ;
- avec `CGO_ENABLED=0`, les compilations de `./cmd/syncsave-server` en linux/amd64 et de `./cmd/syncsave` en linux/amd64 et en windows/amd64 passent.

Docker n'est pas installé ici, et Compose n'a pas été modifié.

**Risques résiduels.**
- Aucun test n'a jamais tourné : la CI les exécute pour la première fois. L'audit des tests de la matrice est donc fait par lecture seulement.
- `0009` doit être renumérotée à la fusion, sinon `TestEmbeddedMigrations` échoue.
- `syncsave saves` ne nomme pas les Sauvegardes absentes de cet Appareil.
- La fusion des liaisons compare les références en `ToUpper`.
- Il n'existe pas de route pour retirer une liaison au Service.
- `render_skill.py` signale des scripts du module BMad `method` manquants ou périmés.
