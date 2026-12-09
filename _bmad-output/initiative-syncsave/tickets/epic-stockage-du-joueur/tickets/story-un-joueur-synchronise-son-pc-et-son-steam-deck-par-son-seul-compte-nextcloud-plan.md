---
title: 'Un joueur synchronise son PC et son Steam Deck par son seul compte Nextcloud'
type: feature
ticket: '1'
created: '2026-12-09'
status: in-review
baseline_revision: '6502309695c286cac60c7b5910cbdf55e2ffaa05'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/tickets/story-un-joueur-synchronise-son-pc-et-son-steam-deck-par-son-seul-compte-nextcloud.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - internal/server/blob/blob.go
  - internal/server/blob/blobtest/blobtest.go
  - internal/server/api/handlers.go
  - internal/client/daemon/sync.go
  - internal/client/daemon/prepare.go
warnings: [oversized]
deferred:
  - summary: >-
      À la fusion dans main, régénérer le client de bureau après le changement des deux contrats et résoudre le conflit de ci.yml avec le job desktop.
    evidence: |-
      La base 6502309 de ce worktree n'a ni apps/desktop ni la règle de régénération dans son AGENTS.md ; d'après la revue, main a le job CI desktop (git diff --exit-code sur src/api/generated et src-tauri/local-api-routes.json), qui échouera si `npm run generate` n'est pas relancé après la fusion des contrats localapi-v1.yaml et syncsave-v1.yaml. Le job nextcloud est ajouté en fin de ci.yml, là où main a ajouté desktop.
    location: >-
      contracts/localapi/localapi-v1.yaml ; contracts/openapi/syncsave-v1.yaml ; .github/workflows/ci.yml
    severity: medium
  - summary: >-
      Le Démon ouvre un nouveau webdav.Store à chaque envoi et chaque lecture, ce qui vide le cache des MKCOL.
    evidence: |-
      daemon/storage.go storageStore appelle webdav.New à chaque appel ; chaque envoi refait les MKCOL des dossiers parents (environ 5 requêtes de trop par Version). Le coût est faible, avec des sauvegardes de quelques Mo et une file courte ; le corriger demande un cache invalidé au changement d'identifiant.
    location: >-
      internal/client/daemon/storage.go (storageStore)
    severity: low
---

<intent-contract>

## Intent

**Traces:** E08-REQ-01, E08-REQ-02, E08-REQ-03, E08-REQ-04, E08-REQ-05, E08-REQ-06, E08-REQ-07, E08-REQ-08, E08-REQ-09, E08-REQ-10, E08-REQ-11, E08-REQ-12, E08-REQ-13, E08-REQ-14, E08-REQ-15, E08-REQ-16, E08-REQ-17, E08-REQ-18, E08-REQ-19, E08-REQ-20, E08-REQ-21, E08-REQ-22, E08-REQ-23, E08-REQ-24, E08-REQ-25, E08-REQ-26 ; INV-3, INV-4, INV-9, INV-11, INV-20 ; OKR-3, OKR-5

**Problem:** Aujourd'hui chaque blob passe par le volume du Service (`PUT /v1/blobs`, `blob_missing` sinon). Le joueur ne peut pas garder ses sauvegardes dans son propre Nextcloud, ni le connecter une fois pour tous ses Appareils.

**Approach:** Client WebDAV Go conforme à `blob.Store` (PUT temporaire puis MOVE `Overwrite: F`). Le Démon teste et connecte le stockage, puis remet l'identifiant au Service, qui le scelle en AES-256-GCM et le rend aux Appareils du Joueur. Le Démon écrit chaque blob chez le joueur avant une validation sans blob (AD-06, AD-13). Le Service enregistre l'emplacement de chaque Version. Une panne ou un refus du stockage garde la Version en file, l'expose par un code stable, et l'envoi repart au tick suivant.

## Boundaries & Constraints

**Always:**
- INV-3 : une Version locale reste dans la file et sur disque tant que le stockage refuse ou ne répond pas.
- INV-4 : deux validations sur la même base donnent deux Versions et un Conflit, par `Store.Commit` inchangé (AD-06, seule voie d'écriture d'une Tête).
- INV-9 : panne ou refus d'identifiant visibles : cause de la Liaison et état du stockage par l'API locale.
- INV-11 : le client WebDAV passe `blobtest.Run`.
- INV-20 : le mot de passe d'application ne sert qu'au stockage, jamais au Service.
- Le mot de passe d'application ne figure dans aucun journal, aucune réponse d'erreur, aucun message d'erreur Go, aucune URL ni aucun argument de commande.
- Clé de blob : `version.BlobKey` (`syncsave/<uuid>/v/<2 hex>/<64 hex>.tar.zst`), la même chez le joueur.
- Décisions sur empreintes seulement (INV-6, INV-16).
- Les sept états de Sauvegarde restent les seuls. La cause de stockage passe par `Cause` et par l'état du stockage.
- Le mode hébergé reste inchangé pour un compte sans stockage.
- Migration additive `0008`.

**Never:**
- Écriture conditionnelle ni verrou demandés au fournisseur.
- rclone, `os/exec` ou tout programme externe dans le client WebDAV (la CLI peut seulement ouvrir le navigateur au mieux, par une variable de paquet remplaçable).
- Déplacer des blobs entre stockages.
- Élagage et export chez le joueur : story 8.3. Ne pas toucher à la suppression des blobs du joueur ; seulement exclure leurs lignes du balayage hébergé.
- Panneau Stockage du web : 8.4.
- Écran ECR-11 : E04.
- Google Drive et Dropbox : 8.2.
- `go test`, `go run` ou un binaire construit sur ce PC (règle Defender) ; aucune attente réelle dans les tests (horloges simulées).
- Reformater ou déplacer l'existant des fichiers partagés : seulement des ajouts en fin de bloc.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E08-REQ-24, E08-REQ-14, E08-REQ-26 | conformité | `blobtest.Run` contre `webdavtest` (TLS) | suite verte ; aucun import `os/exec` dans le paquet | — |
| E08-REQ-14 | écriture coupée | lecteur qui échoue au milieu | aucune ressource sous la clé ; dossier `tmp/` vide | l'erreur du lecteur est rendue |
| E08-REQ-15 | clé existante | second `Put` de la même clé | 412 au MOVE vaut succès ; contenu et taille d'origine gardés ; temporaire supprimé | — |
| E08-REQ-01, E08-REQ-02 | connexion | URL https, bon mot de passe | dossier du Joueur créé, essai écrit, relu, supprimé ; `PUT /v1/storage` ; `state.json` garde l'identifiant ; état `connected` | — |
| E08-REQ-03 | mauvais mot de passe | 401 du stockage | refus `storage_auth_failed` ; rien au Service ni dans `state.json` | code stable |
| E08-REQ-05 | adresse http publique | `http://cloud.example` | Démon et Service refusent `storage_url_insecure` ; `http://127.0.0.1` accepté | code stable |
| E08-REQ-04 | Login Flow v2 | `--nextcloud <adresse>` face au faux serveur | adresse de connexion affichée, sondage 404 puis 200, identifiant testé puis connecté | expiré : `storage_login_expired` |
| E08-REQ-06, E08-REQ-07 | scellé ; sans clé | base lue ; Service sans clé | mot de passe absent en clair de `storage_connections` ; `PUT/GET /v1/storage` → 503 `storage_encryption_unavailable`, `/v1/saves` répond 200 | code stable |
| E08-REQ-08, E08-REQ-09, E08-REQ-11 | second Appareil | B appairé par la 7.1 | `storage status` sur B → `connected` sans saisie ; identifiant dans `state.json` de B ; un Appareil d'un autre compte → 404 `storage_not_connected` | — |
| E08-REQ-10 | secret | journaux JSON du Service et du Démon, erreurs de l'API locale, erreurs Go, avec panne et refus | aucune occurrence du mot de passe | — |
| E08-REQ-13, E08-REQ-16, E08-REQ-17, E08-REQ-18 | envoi chez le joueur | sauvegarde modifiée, `Sync` | blob sous sa clé dans le WebDAV ; Stat relu avant `Commit` ; Version `blob_location: "player"` ; aucun fichier du Joueur sous la racine `fsblob` ; `PUT /v1/blobs` → 409 `player_storage_connected` | — |
| E08-REQ-20 | récupération | B `Prepare` ; puis blob altéré | blob lu au WebDAV après 409 `blob_in_player_storage`, vérifié, écrit ; altéré → `fetch_invalid`, dossier inchangé | — |
| E08-REQ-19 | concurrence | A et B, même base | deux blobs chez le joueur, deux Versions, un Conflit ouvert | — |
| E08-REQ-21, E08-REQ-22 | panne puis retour | WebDAV coupé pendant `Sync`, puis relancé, horloge +30 s, `Tick` | Liaison `failed`/`storage_unavailable`, entrée gardée, fichiers intacts ; au retour, Version validée sans commande | — |
| E08-REQ-23 | identifiant refusé | 401 pendant `Sync`, puis `ReconnectStorage` avec le nouveau mot de passe | état stockage `error`/`storage_auth_failed`, aucun appel au stockage tant qu'il dure ; puis `connected` et file envoyée | — |
| E08-REQ-25 | Versions hébergées | Version hébergée, puis connexion | l'ancienne reste servie par `GET /v1/blobs` ; la nouvelle va chez le joueur | — |
| E08-REQ-12 | commandes | API locale et `syncsave storage connect/status/reconnect` | mot de passe lu sur l'entrée standard, jamais en argument (aucun drapeau `--password`) | — |

</intent-contract>

## Code Map

- `internal/server/blob/blob.go`, `blobtest/blobtest.go` : interface `Store` et suite. À respecter, sans modifier. La suite partage un `Store` entre goroutines (`ConcurrentPutsOnTheSameKey`) et attend qu'un `Put` sur une clé existante lise son lecteur jusqu'au bout.
- `internal/core/version` : `BlobKey(playerID, versionID)`, `VerifyArchive(r, id, max) (Info{SizeBytes, FileCount}, error)`.
- `internal/protocol/protocol.go` (partagé) : `Problem`, codes, `CommitRequest`, `VersionInfo`. Ajouter seulement des champs en fin de struct.
- `internal/server/api/api.go` (partagé) : `Options`, `server`, `routes`, `handlers`, `New`. Ajouts en fin de bloc.
- `internal/server/api/handlers.go` : `handleCommit` (l. ~40), `handleGetBlob`, `handlePutBlob`. `s.problem`/`s.writeProblem` ; le journal d'accès ne journalise que `r.URL.Path`.
- `internal/server/store/sync.go` : `BlobRecord`, `RecordBlob`, `Blob`, `Commit` (exige une ligne `blobs`), `readSaves` (versions des Conflits).
- `internal/server/store/history.go` : `History`, `SweepBlobs` (doit ignorer `location = 'player'`). `migrations/` : prochaine `0008`.
- `internal/server/config/config.go`, `cmd/syncsave-server/main.go` (partagé) : variables `SYNCSAVE_*`, construction d'`api.Options`.
- `internal/client/service/service.go`, `account.go` : `Client.do`, `postJSON`, `ProblemError`, `IsCode`, `ValidateServerURL`/`isLoopbackHost` (modèle de la règle https-ou-bouclage).
- `internal/client/daemon/sync.go` : `flush` → `send(ctx, c, e)` (`PutBlob` puis `Commit`), `classify`, `failHolders`, `transientCauses`, `retryable`, `Tick` (relance toutes les 30 s si la file n'est pas vide), `retryEvery`.
- `internal/client/daemon/prepare.go` : `fetch` → `download(ctx, c, id)` (`GetBlob`, `VerifyArchive` en flux, fichier temporaire, rename ; `invalidArchive`, `localWriteError`, `readRecorder`).
- `internal/client/daemon/daemon.go` (partagé) : `Config` (ajouter `StorageHTTPClient *http.Client` en fin), `Ops` (mémoire `join *joining` : modèle d'une attente en mémoire), `Executor`, `OpError`, codes.
- `internal/client/daemon/account.go` : `StartJoin`/`JoinStatus`, modèle d'une attente sans goroutine.
- `internal/client/state/state.go` (partagé) : `State` ; `Load` refuse les champs inconnus. Le dossier est protégé par `Protect` (0700, DACL) et le fichier est en 0600 : c'est le coffre du jeton d'Appareil.
- `internal/client/localapi/localapi.go`, `client.go` (partagés) : `routes`, `Handler` (`mux.HandleFunc`), `decode`, `answer`, `statusOf`. Le client HTTP de l'API locale implémente `daemon.Executor`.
- `cmd/syncsave/main.go` (partagé) : `run` (`case "account", "pair", "devices":` → `runAccount`), `usage`, `deps{Stdin, Stdout, Stderr, Executor, Clock, Context}`. `cmd/syncsave/account.go` : modèle d'un fichier de sous-commandes (`parse`, `stateDir`, `executor`, `fail`, boucle `join` avec `d.Clock`).
- `internal/e2e/e2e_test.go`, `accounts_test.go`, `twodevices_test.go` : `startService`, `newAccount` (compte, appairage par code), `newDevice`, `fakeClock`, `tree`, `bindingOf`. Le Service réel tourne sur Postgres embarqué.
- `internal/server/api/contract_test.go`, `internal/client/localapi/*_test.go` : les routes doivent figurer dans les contrats YAML.
- `deploy/roketlab/compose.dev.yaml`, `.env.example`, `compose_test.go` ; `.github/workflows/ci.yml` (partagé).

## Tasks & Acceptance

**Contraintes d'exécution (impératives).** La règle Defender interdit `go test`, `go run` et tout binaire construit ici, sans contournement. Seules les commandes de Verification tournent ici. Écrire des tests complets, sans attente réelle, et les relire. Toute édition contenant `\` passe par l'outil Edit ou Write. Ne pas commiter.

Ordre de travail, l'arbre restant compilable à chaque étape : 1 protocole → 2 paquet WebDAV et son serveur de test → 3 Service → 4 Démon, API locale, CLI → 5 contrats, déploiement, CI → 6 e2e. Après l'étape 1, les étapes 2 et 3 peuvent partir en deux sous-tâches bornées parallèles. Budget : environ 35 minutes ; si le temps manque, livrer dans cet ordre, compilable et vérifié, et dire ce qui manque.

**Execution:**
- [x] `internal/protocol/storage.go` (nouveau) -- codes `storage_not_connected`, `storage_url_insecure`, `storage_url_invalid`, `storage_encryption_unavailable`, `player_storage_connected`, `blob_in_player_storage` ; `StorageKindWebDAV = "webdav"` ; `BlobLocationService = "service"`, `BlobLocationPlayer = "player"` ; `StorageConnectRequest{kind, url, username, password}` ; `StorageInfo{kind, url, username, connected_at}` ; `StorageCredential{kind, url, username, password}` ; `CommitBlob{compressed_bytes, size_bytes, file_count}` ; `ValidateStorageURL(raw) (string, error)` -- règle partagée Démon et Service (E08-REQ-05).
- [x] `internal/protocol/protocol.go` -- en fin de struct : `CommitRequest.Blob *CommitBlob json:"blob,omitempty"` ; `VersionInfo.BlobLocation string json:"blob_location,omitempty"` -- validation sans blob, emplacement rendu (E08-REQ-17, E08-REQ-18).
- [x] `internal/client/blobtargets/webdav/webdav.go` (nouveau) -- `Config{URL, Username, Password, HTTPClient}`, `New`, `Store` (`Put/Get/Stat/Delete`), `Test(ctx, playerID)`, erreurs `ErrUnauthorized`, `ErrUnavailable`, `ErrTestFailed`, `Code(err) string` ; voir Design Notes -- E08-REQ-02, E08-REQ-14, E08-REQ-15, E08-REQ-24, E08-REQ-26.
- [x] `internal/client/blobtargets/webdav/loginflow.go` (nouveau) -- `StartLogin(ctx, hc, serverURL) (*Login, error)` (`POST <serveur>/index.php/login/v2`, `User-Agent: SyncSave`) ; `Login.URL` ; `Login.Poll(ctx, hc) (cred Credentials, done bool, err error)` (`POST` du point de sondage, corps `token=…` ; 404 → en attente ; 200 → `{server, loginName, appPassword}`) ; URL WebDAV = `<server>/remote.php/dav/files/<loginName échappé>/` ; toutes les URL reçues passent `ValidateStorageURL` -- E08-REQ-04.
- [x] `internal/client/blobtargets/webdav/webdavtest/webdavtest.go` (nouveau) -- serveur de test `golang.org/x/net/webdav` (MemFS, MemLS) derrière `httptest.NewTLSServer` et une authentification Basic, identifiants tirés par `crypto/rand` : `New(t)`, `URL`, `User`, `Password`, `Client()`, `Down()` (connexion fermée par hijack), `Up()`, `SetPassword(p)`, `Files() map[string][]byte`, `Tamper(path, data)`, `Requests(method) int`. Aussi un faux Login Flow v2 : `LoginFlow(user, pass)`, `ApproveLogin()` -- serveur de tous les tests.
- [x] `internal/client/blobtargets/webdav/webdav_test.go`, `loginflow_test.go` (nouveaux) -- conformité, écriture coupée (tmp vide), 412, `Test` (succès ; 401 → `storage_auth_failed` ; panne → `storage_unavailable`), aucun mot de passe dans `err.Error()`, aucun import `os/exec` (lecture des fichiers du paquet par `go/parser`), Login Flow (attente, succès, http public refusé) -- matrice.
- [x] `internal/client/blobtargets/webdav/nextcloud_test.go` (nouveau, `//go:build nextcloud`) -- conformité contre `SYNCSAVE_NEXTCLOUD_URL`/`_USER`/`_PASSWORD` ; Login Flow démarré et sondé jusqu'à « en attente » -- job CI.
- [x] `internal/server/credentials/credentials.go` + test (nouveaux) -- `LoadKeyFile(path) ([]byte, error)` (base64 standard de 32 octets, espaces retirés) ; `NewSealer(key)` ; `Seal(plain, aad)` / `Open(sealed, aad)` en AES-256-GCM, nonce aléatoire de 12 octets en tête, AAD = uuid du Joueur -- E08-REQ-06.
- [x] `internal/server/store/migrations/0008_player_storage.sql` -- table `storage_connections(player_id uuid PK REFERENCES players, kind text CHECK (kind IN ('webdav')), url text (1..2048), username text (1..256), password_sealed bytea NOT NULL, connected_at, updated_at timestamptz NOT NULL)` ; `ALTER TABLE blobs ADD COLUMN location text NOT NULL DEFAULT 'service' CHECK (location IN ('service','player'))` ; commentaires SQL en anglais -- E08-REQ-06, E08-REQ-18.
- [x] `internal/server/store/storage.go` + test (nouveaux), `sync.go`, `history.go` -- `PutStorageConnection` (upsert, `connected_at` gardé à la mise à jour), `StorageConnection(playerID)` → `ErrStorageNotConnected`. `BlobRecord.Location` est écrit par `RecordBlob` ("" vaut `service`) et lu par `Blob`. Les versions des Conflits et `History` portent `blob_location` (jointure gauche sur `blobs`). `SweepBlobs` ignore `location = 'player'` -- E08-REQ-18, E08-REQ-25.
- [x] `internal/server/api/storage.go` (nouveau), `api.go`, `handlers.go` -- `Options.Storage StorageStore` et `Options.Sealer *credentials.Sealer` en fin ; routes `GET` et `PUT /v1/storage` en fin. `PUT` valide, scelle, enregistre et répond 200 `StorageInfo`. `GET` répond 200 `StorageCredential` avec `Cache-Control: no-store`, ou 404 `storage_not_connected`. Sans clé, les deux répondent 503 `storage_encryption_unavailable`. `handlePutBlob` répond 409 `player_storage_connected` si le Joueur a un stockage. `handleGetBlob` répond 409 `blob_in_player_storage` pour un blob `player`. `handleCommit` : `Blob` non nul, stockage connecté et blob absent → `RecordBlob` avec `location = player` après contrôle des tailles (0 < compressed ≤ max, 0 ≤ size ≤ max, file_count > 0), puis `Commit` -- E08-REQ-05 à E08-REQ-08, E08-REQ-17, E08-REQ-18.
- [x] `internal/server/api/storage_test.go` (nouveau) -- matrice côté Service, y compris un journal JSON capturé sans le mot de passe, et une base lue directement : `password_sealed` ne contient pas le mot de passe -- E08-REQ-06, E08-REQ-07, E08-REQ-10.
- [x] `internal/server/config/config.go` (+ test), `cmd/syncsave-server/main.go` -- `SYNCSAVE_STORAGE_KEY_FILE`. Absente : avertissement, Service sans clé. Illisible ou invalide : erreur journalisée sans contenu, Service sans clé. Passer `Storage: st, Sealer: sealer` -- E08-REQ-07.
- [x] `internal/client/state/state.go` -- `State.Storage *StorageState json:"storage,omitempty"` en fin : `{kind, url, username, password, error}` -- E08-REQ-11.
- [x] `internal/client/service/storage.go` (nouveau) -- `PutStorage`, `GetStorage` (codes du Service passés tels quels) -- E08-REQ-06, E08-REQ-08.
- [x] `internal/client/daemon/storage.go` (nouveau), `daemon.go`, `sync.go`, `prepare.go` -- interface `StorageExecutor` et opérations d'`Ops` ; branchement dans `send` et `download` ; voir Design Notes -- E08-REQ-01 à E08-REQ-04, E08-REQ-09, E08-REQ-11 à E08-REQ-13, E08-REQ-16, E08-REQ-20 à E08-REQ-23.
- [x] `internal/client/localapi/storage.go`, `storage_client.go` (nouveaux), `localapi.go` -- routes `POST /v1/storage/connect`, `GET /v1/storage`, `POST /v1/storage/reconnect` (ajoutées en fin de `routes` et du mux). Le handler fait l'assertion `exec.(daemon.StorageExecutor)` (sinon 404 `not_found`). Le client de l'API locale l'implémente. Cases de `statusOf` ajoutées avant `default` : `storage_not_connected` → 404, `storage_auth_failed` et `storage_test_failed` → 422, `storage_unavailable` et `storage_encryption_unavailable` → 503, `storage_login_expired` → 410 -- E08-REQ-12.
- [x] `cmd/syncsave/storage.go` (nouveau), `main.go` -- `syncsave storage connect --url U --user N` (mot de passe lu sur l'entrée standard : une ligne sans fin de ligne ; sur un terminal, invite sur stderr et saisie masquée par `golang.org/x/term`) ; `storage connect --nextcloud ADRESSE` (affiche l'adresse de connexion, l'ouvre au mieux par `var openBrowser`, sonde toutes les 2 s avec `d.Clock`, au plus 20 min) ; `storage status` ; `storage reconnect [--url U --user N]`. Dans `main.go`, seulement le `case "storage"` et les lignes d'usage -- E08-REQ-04, E08-REQ-12.
- [x] `cmd/syncsave/storage_test.go`, `internal/client/localapi/storage_test.go` (nouveaux) -- entrée standard lue, aucun drapeau `--password`, mot de passe absent des sorties, Login Flow à horloge simulée, statuts HTTP, assertion d'interface -- E08-REQ-12.
- [x] `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml` -- ajouts : routes, schémas, `blob`, `blob_location`, codes -- AD-23.
- [x] `deploy/roketlab/compose.dev.yaml`, `.env.example`, `deploy/roketlab/storage-key.dev.txt` (clé de test, base64 de 32 octets, marquée « développement seulement ») -- secret Docker `syncsave_storage_key` monté dans `syncsave-server`, `SYNCSAVE_STORAGE_KEY_FILE=/run/secrets/syncsave_storage_key` ; source nommée par `SYNCSAVE_STORAGE_KEY_SOURCE` -- secrets hors image.
- [x] `.github/workflows/ci.yml` -- nouveau job `nextcloud` en fin : `docker run` de `nextcloud:34-apache@sha256:143c5910670b7364debbbbe99a82924d96dfe0a5fcc00c2c8639b366ffc4916c` (SQLite, administrateur dont le mot de passe est tiré dans le job, port 8081). Attente de `status.php` `installed:true` (au plus 5 min), puis `go test -count=1 -tags nextcloud -run Nextcloud ./internal/client/blobtargets/webdav/` -- E08-REQ-24 (Nextcloud).
- [x] `internal/e2e/storage_test.go` (nouveau) -- avec son propre `startStorageService` (Service réel + `Sealer` de test) et `webdavtest` : un test par ligne e2e de la matrice (connexion, second Appareil, envoi, récupération et blob altéré, Conflit, panne puis reprise par `Tick`, identifiant refusé puis reconnexion, Versions hébergées gardées, secret absent des journaux) -- Verify de la story.

**Acceptance Criteria:**
- E08-REQ-09, OKR-5: WHEN un Appareil appairé par code demande l'état du stockage d'un compte connecté, the system shall le rendre `connected` sans aucune saisie sur cet Appareil.
- E08-REQ-22, OKR-3: WHEN le stockage répond de nouveau, the system shall valider les Versions en attente au tick suivant, sans commande du joueur.
- E08-REQ-17: WHILE le Joueur a un stockage connecté, the system shall n'écrire aucun fichier sous `syncsave/<uuid du Joueur>/` dans la racine `fsblob` pour ses nouvelles Versions.
- E08-REQ-10, INV-20: The system shall ne faire paraître le mot de passe d'application dans aucune sortie capturée des tests e2e, de l'API et de la CLI.
- E08-REQ-24: WHEN le job `nextcloud` tourne, the system shall passer `blobtest.Run` contre le conteneur Nextcloud épinglé.

## Implementation Notes

- Construit le 2026-12-09 par un sous-agent d'implémentation, qui a confié deux sous-tâches bornées : le client WebDAV avec `webdavtest`, et le Service. Le Démon, l'API locale, la CLI, le déploiement, la CI et les tests e2e sont de lui. Aucun test n'a tourné sur ce PC (règle Defender).
- `webdavtest` traite les requêtes une à une et corrige deux écarts de `x/net/webdav` avec Nextcloud : un MOVE dont la source manque répond 404, un MOVE dont le dossier de destination manque répond 409 (`x/net/webdav` répond 403 aux deux). Un PUT interrompu ne laisse rien.
- Écarts au texte du plan, gardés :
  - `--nextcloud` est aussi accepté par `reconnect` ;
  - une reconnexion avec le seul mot de passe reprend l'adresse et l'identifiant de l'état ;
  - l'état du stockage est effacé quand l'Appareil adopte un autre Joueur ;
  - un `blob` envoyé à la validation sans stockage connecté est ignoré par le Service ;
  - `StorageRequest` masque le mot de passe à l'affichage (`String`/`GoString`).
- Correctifs de revue appliqués par l'orchestrateur de la construction, pas par le sous-agent : le budget de temps était dépassé, et le sous-agent avait mis 79 minutes. Voir le Review Triage Log.
- Migration `0008` prise sur consigne, la `0007` (story 7.2) n'étant pas fusionnée : sur cette branche seule, les tests qui comparent la liste des migrations embarquées (`TestEmbeddedMigrations`, `TestMigrateConcurrentlyFromScratch`) peuvent échouer jusqu'à la renumérotation à la fusion.

## Plan Change Log

### 2026-12-09 — Fusion dans `main` (orchestrateur)
- La migration `0008_player_storage.sql` devient `0009_player_storage.sql`, après `0007_game_bindings.sql` (story 3.3) et `0008_licences.sql` (story 7.2).
- Envoi du Démon : la porte de licence de la 7.2 passe d'abord (un refus 403 de licence garde l'entrée en file), puis le refus `player_storage_connected` et l'envoi chez le joueur de la 8.1. Côté Service, `PUT /v1/blobs` juge la licence avant le stockage du joueur.
- Compose : un seul bloc `secrets` de premier niveau porte `syncsave_storage_key` et `licence_signing_key`, et le service `server` reçoit les deux.
- Le client de bureau est régénéré avec `connectStorage`, `storageStatus` et `reconnectStorage`, avec un cas de test pour chacune.

### 2026-12-09 — Revue : 403 du stockage
- Constat déclencheur : 401 et 403 regroupés en `ErrUnauthorized` bloquaient le stockage jusqu'à une reconnexion manuelle, alors qu'un 403 de WebDAV ou de Nextcloud refuse en général une écriture (dossier en lecture seule, politique de fichiers). Cela contredisait E08-REQ-21 (« réessayer seul »).
- Amendement, hors `<intent-contract>` : dans les Design Notes, seul 401 vaut `ErrUnauthorized`. Un 403 sur le stockage vaut `ErrUnavailable` et il est réessayé seul. Le Login Flow garde le 403 comme refus définitif (`loginStatusError`).
- État évité : un joueur bloqué dans une boucle de reconnexions manuelles, dont chacune réussit le test et échoue à l'envoi suivant.
- KEEP : un 401 reste collant jusqu'à une reconnexion, sans recontacter le stockage (anti-force-brute de Nextcloud) ; seule la relecture de l'identifiant au Service est ajoutée.

## Review Triage Log

### 2026-12-09 — Review pass
- verdicts: 13 findings — high 1, medium 6, low 6, false 0, maybe-false 0
- findings:
  - `[high]` `[patch]` Le nom temporaire en `.part` est refusé par Nextcloud (extension interdite d'office depuis NC 30) : le test de connexion passe, puis chaque envoi échoue en 400 et part en boucle. — Corrigé : le temporaire s'appelle `tmp/upload-<hex>`, sans extension (`webdav.go`). Le job `nextcloud` le confirmera.
  - `[medium]` `[defer]` Contrats changés sans régénérer le client de bureau, et conflit de `ci.yml` avec le job `desktop` de main. — Hors de portée de ce worktree : sa base n'a ni `apps/desktop` ni la règle. C'est une action de fusion, inscrite dans `deferred`.
  - `[medium]` `[patch]` Après un 412, la taille relue d'un blob déjà présent et compressé autrement bloquait l'entrée pour toujours (contre E08-REQ-15). — Corrigé : la relecture est comparée à la taille rendue par `Put`, et la validation déclare la taille rangée (`daemon/storage.go`).
  - `[medium]` `[patch]` Un 403 du stockage bloquait jusqu'à une reconnexion manuelle (E08-REQ-21). — Corrigé : seul 401 vaut `ErrUnauthorized`, le 403 est réessayé seul ; le Login Flow garde le 403 comme refus. Le plan est amendé (Plan Change Log).
  - `[medium]` `[patch]` Après une reconnexion avec un nouveau mot de passe sur A, B restait en `storage_auth_failed` jusqu'à une reconnexion manuelle (E08-REQ-09). — Corrigé : en `storage_auth_failed`, chaque envoi relit d'abord `GET /v1/storage` au Service (jamais le stockage) et adopte un identifiant différent (`refreshRefusedStorage`).
  - `[low]` `[defer]` Un nouveau `webdav.Store` par appel refait les MKCOL à chaque envoi. — Coût faible ; un cache invalidé au changement d'identifiant ajouterait de la logique. Inscrit dans `deferred`.
  - `[medium]` `[patch]` Avec un stockage injoignable, `flush` retentait chaque entrée et attendait autant de délais, en tenant `o.mu`. — Corrigé : au premier `storage_unavailable`, les entrées restantes sont marquées avec la même cause, gardées en file, et la boucle s'arrête jusqu'au tick suivant.
  - `[low]` `[reject]` Une ligne `blobs` du joueur reste orpheline si `Commit` échoue après `recordPlayerBlob`. — Rare : il faut un 4xx de validation après un blob déclaré valide. Le corriger demande de déplacer l'insertion dans la transaction de `Commit`. Les tailles d'une même Version adressée par son contenu restent celles déclarées la première fois.
  - `[low]` `[reject]` Le Démon croit le stockage connecté alors que le Service n'a plus la ligne : l'archive est réécrite à chaque tour, avec `blob_missing`. — Ne se produit qu'après une base restaurée ou effacée à la main ; le corriger ajoute une branche de repli vers le mode hébergé.
  - `[medium]` `[patch]` Le mot de passe délivré une seule fois par le Login Flow était perdu sur un échec passager du test ou du Service. — Corrigé : l'identifiant reçu reste en mémoire (`storageLogin.cred`) tant que la connexion échoue par `storage_unavailable` ou `service_unreachable`, et le sondage suivant le réessaie.
  - `[low]` `[patch]` Le message par défaut de `storageError` parlait d'un fichier d'essai pour toute erreur non classée. — Corrigé : le message dit que le stockage a répondu de façon inattendue et invite à vérifier l'adresse.
  - `[low]` `[patch]` Les droits du fichier de clé ne sont pas documentés, alors qu'une clé en 0600 est illisible par l'uid 65532 du conteneur distroless. — Corrigé : une note dans `.env.example` donne les droits attendus.
  - `[low]` `[patch]` La clé de dev entre dans le contexte de build Docker. — Corrigé : `deploy/**/storage-key*` est ajouté à `.dockerignore`.

### Revue de suivi indépendante (Opus, high)
- verdicts: 16 findings — high 2, medium 5, low 9 ; 14 corrigés en code, 2 inscrits sans code (L8, L9).
- Aucun test n'a pu tourner sur le poste (règle Defender) : `gofmt`, `go vet` (Linux et Windows), `go mod tidy -diff` et les compilations croisées passent ; les tests ajoutés tourneront dans la CI.
- findings:
  - `[high]` `[patch]` H1 — L'export d'une Version rangée chez le joueur échouait (`blob_in_player_storage`). — Corrigé : `exportHead` lit l'archive chez le joueur par `playerBlob` (avec relecture de l'identifiant au Service), erreurs traduites par `playerBlobError` ; l'export ne sauvegarde pas l'état (`daemon/export.go`). Test : `TestE2EStorageExport`.
  - `[high]` `[patch]` H2 — Reconnecter à une autre adresse ou un autre compte rendait illisibles les Versions déjà rangées. — Corrigé : `PutStorageConnection` verrouille la ligne (`FOR UPDATE`) et refuse un changement de type, d'URL ou d'utilisateur tant qu'un blob `location='player'` existe : `409 storage_change_unsupported` (Service, Démon, API locale, CLI). Tests : `TestStorageConnectionChangeWithPlayerArchives`, `TestAPIStorageChangeUnsupported`, `TestE2EStorageChangeOfAddress`. `[HYPOTHÈSE : changer d'adresse de stockage est interdit tant que des Versions y sont rangées ; la migration entre stockages attend la 8.3.]`
  - `[medium]` `[patch]` M1 — Un appareil lecteur gardait l'ancien identifiant après une reconnexion faite ailleurs et échouait en boucle. — Corrigé : sur `ErrUnauthorized` ou blob absent, `playerBlob` relit `GET /v1/storage` et réessaie une fois si l'identifiant a changé ; en `storage_auth_failed`, il relit d'abord. Test : `TestE2EStorageReaderAfterReconnectElsewhere`.
  - `[medium]` `[patch]` M2 — Nextcloud : le nom de connexion (courriel, LDAP) diffère de l'identifiant utilisateur qui forme l'URL WebDAV. — Corrigé : après le Login Flow, le Démon lit `ocs/v2.php/cloud/user` (en-tête `OCS-APIRequest`), valide `ocs.data.id` et bâtit l'URL `remote.php/dav/files/<id>/` ; le nom de connexion reste l'utilisateur Basic. Un échec passager de l'OCS garde la réponse délivrée pour le sondage suivant. Tests : `TestLoginFlowLoginNameDiffersFromUserID`, `TestLoginFlowUserIDTriedAgain`, cas `LoginNameIsNotTheUserID` et `InvalidUserID`, `TestE2EStorageNextcloudLoginName`.
  - `[medium]` `[patch]` M3 — Retirer un appareil laissait son mot de passe d'application valide sans le dire. — Corrigé : `DeviceResult.storage_notice` invite à révoquer le mot de passe dans Nextcloud puis à lancer `syncsave storage reconnect` ; la CLI l'affiche. Tests : `account_test.go`, `TestE2EStorageRemoveDeviceNotice`. `[HYPOTHÈSE : pas de révocation automatique par l'OCS au MVP.]`
  - `[medium]` `[patch]` M4 — Après un 409 suivi de l'adoption du stockage, le fichier d'archive déjà lu était renvoyé vide. — Corrigé : `send` referme puis rouvre l'archive avant l'envoi chez le joueur (`daemon/sync.go`). Test : `TestE2EStorageLoginSupersededByAdoption`.
  - `[medium]` `[patch]` M5 — Un blob déjà présent (412) était accepté sans vérification. — Corrigé : `Upload` dit si la clé existait ; le Démon relit alors le blob et le passe à `VerifyArchive` ; un blob invalide donne la cause `storage_blob_invalid` (gardée en file), une lecture cassée vaut `storage_unavailable`. Tests : `TestUploadReportsExistingKey`, `TestE2EStorageExistingInvalidBlob`.
  - `[low]` `[patch]` L1 — Le test de connexion écrivait la sonde directement, sans passer par le chemin réel (`tmp/` puis MOVE) ni par le dossier du joueur. — Corrigé : la sonde `syncsave/<player>/connection-test-<hex>` passe par `Upload`, est relue, comparée puis effacée. Test : `TestConnectionTest` (1 MOVE, 2 DELETE).
  - `[low]` `[patch]` L2 — 507 et les autres 4xx d'écriture partaient en réessai infini sans le dire. — Corrigé : nouveau `ErrRefused` (`storage_refused`) ; le Démon attend 15 minutes sans recontacter le stockage, arrête la file au premier refus et l'affiche. 408, 423, 425, 429 et 5xx restent `storage_unavailable`. Tests : `TestRefusedWrites`, `TestCode`, `TestE2EStorageRefusesWrites`. `[HYPOTHÈSE : l'attente de 15 minutes après un refus est gardée en mémoire, pas dans l'état ; un redémarrage du Démon réessaie aussitôt.]`
  - `[low]` `[patch]` L3 — Le Service acceptait une URL de stockage en http vers le bouclage. — Corrigé : le Service refuse tout `http:` (`422 storage_url_insecure`) ; le Démon garde le bouclage http pour ses tests locaux. Test : `URLRules` dans `api/storage_test.go`.
  - `[low]` `[patch]` L4 — Sous refus de licence, `PUT /v1/blobs` enregistrait quand même la ligne `blobs` du joueur. — Corrigé : `handleCommit` juge la licence avant `recordPlayerBlob`. Test : `TestAPIPlayerStorageLicenceRefusedRecordsNothing`.
  - `[low]` `[patch]` L5 — Le mot de passe scellé n'était lié qu'au joueur : une ligne copiée entre stockages restait lisible. — Corrigé : AAD `player_id|kind|url|username`. Test : `TestAPIStorageSealBoundToRow`. Les lignes scellées avant ce changement ne s'ouvrent plus : sans incidence, la story n'est pas fusionnée.
  - `[low]` `[patch]` L6 — Sous refus de licence, le Démon envoyait l'archive chez le joueur avant d'apprendre le refus. — Corrigé : il commite d'abord sans blob ; le Service répond 403 au lieu de `blob_missing` tant que la licence refuse de nouvelles Versions, et `blob_missing` signifie que la licence permet l'envoi. Test : `TestE2EStorageLicenceRefusal`. `[HYPOTHÈSE : le Service répond 403 plutôt que blob_missing quand l'archive manque et que la licence refuse de nouvelles Versions.]`
  - `[low]` `[patch]` L7 — Un Login Flow en cours survivait à l'adoption d'un stockage connecté ailleurs, puis remplaçait la connexion. — Corrigé : `StorageStatus` abandonne un login lancé sans stockage (`replaces=false`) dès qu'un stockage est adopté ; enrôlement, création de compte et adhésion oublient tout login en cours. Test : `TestE2EStorageLoginSupersededByAdoption`.
  - `[low]` `[note]` L8 — Les mots de passe d'application ne sont jamais révoqués (reconnexion, retrait d'appareil). — Sans code : `[HYPOTHÈSE : pas de révocation automatique par l'OCS au MVP ; le joueur révoque à la main, guidé par storage_notice.]`
  - `[low]` `[note]` L9 — Un Démon antérieur à la 8.1 reçoit `409 player_storage_connected` en boucle quand le joueur a connecté son stockage. — Sans code : la version minimale du Démon est celle qui porte la 8.1 avec ces corrections ; `[HYPOTHÈSE : la documenter dans les notes de version plutôt que de bloquer les anciens Démons côté Service.]`
- limites connues :
  - Course résiduelle de H2 : un commit qui enregistre un blob chez le joueur au même instant qu'un changement de stockage peut passer ; le verrou de ligne ne couvre pas l'insertion de `blobs`. Rare, à reprendre avec la migration de la 8.3.
  - L'export ne sauvegarde pas l'état : un identifiant relu pendant l'export sera relu de nouveau au prochain envoi.
- Contrats changés : `contracts/openapi/syncsave-v1.yaml` et `contracts/localapi/localapi-v1.yaml` ; le client de bureau n'est pas régénéré dans ce worktree (`npm run generate` dans `apps/desktop` à la fusion).

## Design Notes

**Client WebDAV.** L'URL de base (dossier qui contiendra `syncsave/`) passe `ValidateStorageURL` : https, ou http vers une adresse de bouclage ; ni identifiants dans l'URL, ni requête, ni fragment ; normalisée avec un `/` final. L'authentification est Basic, en en-tête. Client HTTP par défaut : TLS du système, délais de connexion et d'en-têtes ; tests : `webdavtest.Client()`.
- `Put(key, r)` :
  1. `ValidateKey`, puis MKCOL des dossiers parents (201 ou 405 acceptés), mis en cache dans le `Store`.
  2. PUT de `syncsave/<uuid>/tmp/<hex aléatoire>.part` (deux premiers segments de la clé). Le `ContentLength` est posé si `r` a `Len()` ou est un `*os.File`. Le lecteur est enveloppé pour garder sa première erreur, rendue avec `%w`.
  3. MOVE avec `Destination` absolue, `Overwrite: F` et un verrou par clé dans le `Store` : 201/204 → taille envoyée ; 412 → `Stat(key)` ; 409 → MKCOL sans cache puis un seul nouvel essai ; 423 → `Stat` (présent : succès ; absent : `ErrUnavailable`).
  4. DELETE du temporaire dans tous les cas, par `context.WithoutCancel` borné à 10 s.

  Une clé existante est détectée par le 412 ; le lecteur a alors déjà été lu jusqu'au bout par le PUT.
- `Stat` : PROPFIND `Depth: 0` sur `getcontentlength` ; réponse 207 lue par `encoding/xml` avec l'espace de noms `DAV:` ; 404 → `blob.ErrNotFound`.
- `Get` : GET ; 404 → `ErrNotFound`.
- `Delete` : 404 vaut succès.
- Statuts : 401 → `ErrUnauthorized` ; 403 (écriture refusée), erreur réseau, délai dépassé, 5xx et 507 → `ErrUnavailable` ; autre statut → erreur avec le code HTTP. Dans le Login Flow seulement, un 403 reste un refus définitif (amendement de revue, voir Plan Change Log).
- Les messages d'erreur ne portent ni l'URL ni l'identifiant (`op` + statut + sentinelle).
- `Code` : `storage_auth_failed`, `storage_unavailable`, `storage_test_failed`, `storage_url_insecure`, `storage_url_invalid`.
- `Test(playerID)` : MKCOL `syncsave/` puis `syncsave/<uuid>/` ; PUT de `syncsave/<uuid>/tmp/connection-test-<hex>`, GET et comparaison (différence → `ErrTestFailed`), puis DELETE.

**Démon.** `StorageExecutor` : `ConnectStorage(ctx, StorageRequest) (StorageStatus, error)`, `StorageStatus(ctx)`, `ReconnectStorage(ctx, StorageRequest)`.
- `StorageRequest{url, username, password, nextcloud}`.
- `StorageStatus{state, code, kind, url, username, login_url}`, avec `state` parmi `not_connected`, `waiting_login`, `connected`, `error`. Le mot de passe n'y figure jamais.

Opérations :
- `Connect` : exige un Appareil relié (`not_enrolled`). Il valide l'URL, puis lance `Test`. Il appelle ensuite `PutStorage`, dont les codes du Service passent tels quels (injoignable → `service_unreachable`), puis enregistre `State.Storage` et rend `connected`. Tout échec n'enregistre rien.
- `nextcloud` non vide : `StartLogin`, attente gardée en mémoire d'`Ops` (jamais sur disque), réponse `waiting_login` avec `login_url`. `StorageStatus` sonde alors une fois ; un identifiant reçu suit le même chemin que `Connect`. Au-delà de 20 min sur `cfg.Clock`, l'opération rend `storage_login_expired`.
- `Status` sans `State.Storage` : `GetStorage`. 200 → enregistré, `connected` (E08-REQ-09). 404 → `not_connected`. Injoignable → `not_connected` avec le code `service_unreachable`.
- `Reconnect` sans identifiant : `GetStorage`, `Test`, enregistrement, effacement de `error`. Avec un identifiant : comme `Connect`.

Envoi (`send` reçoit `st`) :
1. Sans `State.Storage`, `PutBlob`. Sur 409 `player_storage_connected`, `GetStorage`, enregistrement, puis le chemin joueur.
2. Chemin joueur avec `error = storage_auth_failed` : `sendKeepError` avec cette cause, sans appel au stockage.
3. Sinon : `VerifyArchive` du fichier local (taille et nombre de fichiers), retour au début, `Put(BlobKey)`, puis `Stat` comparé à la taille du fichier (E08-REQ-16). Puis `Commit` avec `Blob`.
4. Échecs du stockage : `ErrUnauthorized` → `error` posé, `sendKeepError`/`storage_auth_failed`. `ErrUnavailable` → `sendKeepError`/`storage_unavailable`. Une écriture réussie efface `storage_unavailable`.
5. Ajouter `storage_unavailable` et `storage_auth_failed` à `transientCauses`.

Récupération : `download` reçoit l'accès à l'état. Sur `blob_in_player_storage`, il lit `Get(BlobKey)` chez le joueur, borné à `maxArchiveBytes` (`service.ErrBlobTooLarge`), par le même `VerifyArchive` en flux. Correspondances : `ErrNotFound` → `fetch_unavailable` ; `ErrUnauthorized` → `error` posé, `fetch_failed` ; autres erreurs → `fetch_failed`. `Config.StorageHTTPClient` est injecté par les tests.

**Service.** Le mot de passe est scellé avec l'AAD = uuid du Joueur. L'URL et l'identifiant restent en clair pour l'affichage de la 8.4. `PUT` valide : `kind = webdav` ; URL `ValidateStorageURL` (422 `storage_url_insecure` ou `storage_url_invalid`) ; identifiant de 1 à 256 caractères, mot de passe de 1 à 1024 (400 `invalid_request`). Les corps restent dans `decodeJSON` (64 Kio), jamais dans le chemin.

**Dépendances.**
- `golang.org/x/net` : sous-dépôt officiel de Go ; `webdav` est importé seulement par `webdavtest`, serveur des tests.
- `golang.org/x/term` : saisie masquée du mot de passe sur un terminal.

`go mod tidy -diff` doit rester vide.

**Hypothèses.**
- [HYPOTHÈSE : chiffrement AES-256-GCM, clé base64 de 32 octets dans un secret Docker, aucune rotation au MVP.]
- [HYPOTHÈSE : URL et identifiant WebDAV gardés en clair au Service, mot de passe seul scellé.]
- [HYPOTHÈSE : une clé configurée mais illisible laisse le Service tourner sans stockage du joueur, erreur journalisée.]
- [HYPOTHÈSE : le Service fait confiance aux tailles déclarées après relecture par le Démon (story).]
- [HYPOTHÈSE : tant que le stockage refuse l'identifiant, le Démon ne le recontacte plus jusqu'à une reconnexion, pour ne pas déclencher la protection anti-force-brute de Nextcloud.]
- [HYPOTHÈSE : une URL renvoyée par le Login Flow est acceptée si elle est en https, ou en http vers une adresse de bouclage, même sur un autre hôte.]
- [HYPOTHÈSE : le job `nextcloud` authentifie par le mot de passe de l'administrateur de test. Le Login Flow n'y est rejoué que jusqu'au sondage en attente ; l'approbation demande un navigateur, et elle est simulée dans `go test`.]
- [HYPOTHÈSE : la CLI ouvre le navigateur au mieux et affiche toujours l'adresse.]

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (tests compris)
- `go vet -tags nextcloud ./internal/client/blobtargets/webdav/` -- expected: aucun diagnostic
- `go mod tidy -diff` et `go mod verify` -- expected: aucun écart ; all modules verified
- `CGO_ENABLED=0 go build ./...`, puis `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave`, `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/syncsave` -- expected: succès
- CI GitHub après fusion et push par le parent (`go test` interdit sur ce PC) -- expected: jobs `go`, `windows`, `docker`, `nextcloud` verts.

**Manual checks (if no CLI):**
- Relire chaque test : horloges simulées, aucune attente réelle, codes stables vérifiés, mot de passe cherché dans les sorties capturées.
- Différé, à l'utilisateur : avec un vrai compte Nextcloud, synchroniser son PC et son Steam Deck.

## Auto Run Result

Status: in-review

Le statut reste `in-review` et non `built`, sur consigne de l'orchestrateur : aucun test n'a pu tourner sur ce PC (règle Defender). Le passage à `built` se fera après une CI verte.

**Changement livré.** Le joueur connecte une fois son WebDAV ou son Nextcloud, par l'API locale ou par `syncsave storage connect`. Il donne une adresse, un identifiant et un mot de passe lu sur l'entrée standard, ou passe par le Login Flow v2. Le Démon teste le stockage, puis remet l'identifiant au Service, qui scelle le mot de passe en AES-256-GCM. Un Appareil appairé reprend cet identifiant sans saisie. Chaque nouvelle Version est écrite chez le joueur de façon atomique (PUT temporaire, puis MOVE `Overwrite: F`), sa taille est relue, puis elle est validée sans blob. Le Service enregistre l'emplacement de chaque Version, refuse `PUT /v1/blobs` aux comptes connectés et renvoie au stockage du joueur pour la lecture. Une panne garde la Version en file, l'expose (`storage_unavailable`) et l'envoi repart au tick. Un identifiant refusé met le stockage en erreur (`storage_auth_failed`) jusqu'à une reconnexion, ou jusqu'à la réception d'un nouvel identifiant au Service. Les Versions hébergées restent servies par le Service.

**Fichiers.**
- Protocole : `internal/protocol/storage.go` (codes, types, `ValidateStorageURL`) ; `protocol.go` (`CommitRequest.Blob`, `VersionInfo.BlobLocation`).
- Client WebDAV :
  - `internal/client/blobtargets/webdav/webdav.go` : `blob.Store`, test de connexion, codes ;
  - `loginflow.go` : Login Flow v2 ;
  - `webdavtest/` : faux serveur WebDAV et faux Login Flow en TLS ;
  - tests, dont `nextcloud_test.go` derrière l'étiquette `nextcloud`.
- Service :
  - `internal/server/credentials/` : clé et scellement ;
  - `store/migrations/0008_player_storage.sql`, `store/storage.go` ;
  - `store/sync.go` et `store/history.go` : emplacement des blobs, balayage limité au volume ;
  - `api/storage.go` (routes `/v1/storage`), `api/api.go`, `api/handlers.go` : refus, renvoi, validation sans blob ;
  - `config/config.go` (`SYNCSAVE_STORAGE_KEY_FILE`), `cmd/syncsave-server/main.go`.
- Démon et CLI :
  - `internal/client/daemon/storage.go` : connexion, état, reconnexion, Login Flow, envoi et lecture chez le joueur ;
  - `daemon.go` (`Config.StorageHTTPClient`), `sync.go`, `prepare.go` ;
  - `internal/client/state/state.go` (`State.Storage`), `internal/client/service/storage.go` ;
  - `internal/client/localapi/storage.go`, `storage_client.go` et `localapi.go` (statuts) ;
  - `cmd/syncsave/storage.go`, `main.go` (`case "storage"`, usage).
- Contrats, déploiement, CI :
  - `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml` ;
  - `deploy/roketlab/compose.dev.yaml` (secret), `.env.example`, `storage-key.dev.txt` (clé de dev) ;
  - `.dockerignore` ;
  - `.github/workflows/ci.yml` (job `nextcloud`).
- Tests : `internal/e2e/storage_test.go` (six scénarios à deux Démons) ; `internal/server/api/storage_test.go`, `store/storage_test.go`, `credentials_test.go`, `config_test.go` ; `cmd/syncsave/storage_test.go`, `localapi/storage_test.go`.
- Dépendances : `golang.org/x/net` v0.64.0 (seulement `webdavtest`), `golang.org/x/term` v0.48.0 (saisie masquée).

**Revue (rapide, un passage).** 13 constats :
- 9 corrigés : 1 élevé (nom `.part` refusé par Nextcloud), 5 moyens, 3 faibles ;
- 2 reportés dans `deferred` : la régénération du client de bureau et `ci.yml` à la fusion, puis le cache du `webdav.Store` ;
- 2 faibles écartés : la ligne de blob orpheline après un échec de validation, et le désaccord entre Démon et Service après une base restaurée.

Le détail est dans le Review Triage Log.

**Revue de suivi recommandée : oui.** Le correctif élevé (nom du fichier temporaire) et les cinq correctifs moyens n'ont jamais tourné. Le job `nextcloud` et les tests e2e de la CI doivent les confirmer, en particulier la conformité contre Nextcloud 34 et la reprise après panne. Correctifs par gravité : 1 élevé, 5 moyens, 3 faibles.

**Vérification faite sur ce PC.** Relancées après les correctifs de revue, toutes sans erreur :
- `gofmt -l .` ne liste rien ;
- `go vet ./...`, `GOOS=windows go vet ./...` et `go vet -tags nextcloud ./internal/client/blobtargets/webdav/` passent ;
- `go mod tidy -diff` est vide, `go mod verify` répond « all modules verified » ;
- `CGO_ENABLED=0 go build ./...` passe, ainsi que les compilations de `./cmd/syncsave-server` (linux/amd64) et de `./cmd/syncsave` (linux/amd64, windows/amd64).

Audit de la matrice : chaque ligne a au moins un test nommé, mais aucun n'a tourné. `docker compose … config -q` n'a pas été lancé, Docker est absent de ce poste. Les YAML n'ont été relus qu'à la main.

**Risques résiduels.**
- Tous les tests restent à confirmer en CI.
- Le cas concurrent de la suite de conformité contre Nextcloud sur SQLite pourrait renvoyer des erreurs 5xx.
- Un 429 du fournisseur est rangé en `storage_test_failed`.
- La migration `0008` attend la renumérotation à la fusion.
- Le client de bureau de main est à régénérer.
- Le contrôle humain avec un vrai Nextcloud et un vrai Steam Deck reste à faire par l'utilisateur.
