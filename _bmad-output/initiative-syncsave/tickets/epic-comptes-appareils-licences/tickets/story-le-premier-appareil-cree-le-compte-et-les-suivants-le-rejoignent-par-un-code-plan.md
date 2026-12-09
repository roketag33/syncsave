---
title: "Le premier appareil crée le compte et les suivants le rejoignent par un code"
type: feature
ticket: '1'
created: '2026-12-08'
status: built
baseline_revision: '03409172314776395f370d0d623e5f80cddee862'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E07-REQ-01, E07-REQ-02, E07-REQ-03, E07-REQ-04, E07-REQ-05, E07-REQ-06, E07-REQ-07, E07-REQ-08, E07-REQ-09, E07-REQ-10, E07-REQ-11, E07-REQ-12, E07-REQ-13, E07-REQ-14, E07-REQ-15, E07-REQ-16, E07-REQ-17, E07-REQ-18, E07-REQ-19, E07-REQ-80 ; INV-16, INV-20 ; OKR-5

**Problem:** Un joueur n'a aucune voie pour créer son compte ni ajouter un Appareil : seul l'enrôlement provisoire du fondateur (`syncsave-server admin enroll`, `syncsave enroll`) émet des jetons d'Appareil, et le Service n'offre ni liste, ni nom, ni retrait d'Appareil.

**Approach:** Service : création de compte sans saisie (Joueur en essai daté par le Service, premier jeton), appairage du type RFC 8628 (code de 8 caractères affiché par l'Appareil qui rejoint, approuvé par un Appareil relié, jeton remis une fois au relevé suivant), liste, nom et retrait des Appareils, limites anti-abus par adresse IP en mémoire, migration `0005`. Démon : opérations, API locale et sous-commandes `account start`, `account join`, `pair`, `devices`, avec renouvellement du code expiré et durée d'appairage en horloge monotone.

## Boundaries & Constraints

**Always:** INV-16 : toute heure de décision (expiration du code, début d'essai, dernière activité, fenêtres anti-abus) vient de l'horloge du Service ; le Démon mesure la durée d'appairage et le compte à rebours en horloge monotone, jamais avec l'heure murale. INV-20 : aucun mot de passe ni adresse e-mail dans une route, une requête, une réponse ou une table du compte. Le Service garde seulement l'empreinte SHA-256 de chaque jeton d'Appareil, de chaque Code d'appairage et de chaque jeton d'attente (E07-REQ-13). Chaque requête authentifiée filtre sur le Joueur du jeton (E02-REQ-17), nouvelles routes comprises. Refus en RFC 9457 avec `code` stable en `snake_case` (AD-23). Aucun jeton, Code d'appairage ni jeton d'attente dans un journal (Service ou Démon), dans un chemin d'URL ou une chaîne de requête. Aucune adresse IP écrite en base ni dans un journal. `syncsave-server admin enroll` et `syncsave enroll` gardent leur comportement. La synchro de E02 (validation conditionnelle, Conflits, historique) reste identique. Migration `0005` additive. `CGO_ENABLED=0`, aucune nouvelle dépendance de module. Données de test synthétiques. Code, identifiants, commentaires en anglais.

**Never:** licence, droit d'envoi, plafond de trois Appareils, jeton de licence (7.2) ; espace compte web, session web, saisie du code sur le web, clé de licence (7.3) ; paiement (7.4) ; écrans (E04 à E06) ; télémétrie ou envoi de la durée d'appairage (INV-19) ; QR code ; changer `0001` à `0004` ; réorganiser ou renommer quoi que ce soit dans les fichiers partagés avec la story 3.1 (`cmd/syncsave/main.go`, `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml`, `internal/protocol/`, `.github/workflows/ci.yml`) : seulement des ajouts localisés ; lancer `go test`, `go run` ou un binaire construit sur ce PC, ou contourner la règle Defender ; écrire par un heredoc du shell un texte qui contient des `\`.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E07-REQ-01, E07-REQ-02, E07-REQ-03, E07-REQ-14 | création | Démon sans compte : `syncsave account start --server <URL>` | 201 : un Joueur avec `trial_started_at` = heure du Service, un Appareil, un jeton `ssd_…` gardé dans `state.json` ; fin d'essai = début + 14 jours ; aucune question | Démon déjà relié avec un jeton valide : `already_linked`, rien d'envoyé |
| E07-REQ-04, E07-REQ-05 | code | `syncsave account join --server <URL>` | code affiché `XXXX-XXXX` ; 1 000 tirages sans 0, O, 1, I, L | — |
| E07-REQ-06, E07-REQ-07 | approbation | `syncsave pair <code>` sur l'Appareil relié, puis relevé du second | le second reçoit son jeton une fois, est relié au Joueur du premier ; `syncsave saves` y montre les Sauvegardes du compte | second relevé du même jeton d'attente : 409 `pairing_code_used` |
| E07-REQ-08 | réemploi | même code saisi une seconde fois | 409 `pairing_code_used` | compte comme saisie fausse |
| E07-REQ-09, E07-REQ-10, INV-16 | expiration | code saisi 10 min 1 s après l'émission (horloge du Service simulée) ; 9 min 59 s : accepté | 410 `pairing_code_expired` ; le Démon qui attend demande et affiche un nouveau code | relevé d'un code expiré approuvé : 410, aucun Appareil créé |
| E07-REQ-11 | saisies fausses | 10 codes faux depuis une adresse en une heure, puis un 11e (même valide) | 10 refus `pairing_code_invalid`, 11e : 429 `too_many_code_attempts` avec `Retry-After` ; accepté une heure plus tard | autre adresse non touchée |
| E07-REQ-12 | créations | 6 créations depuis une adresse en une heure | 5 acceptées, 6e : 429 `too_many_accounts` ; acceptée une heure plus tard | — |
| E07-REQ-13 | empreintes | lecture des tables après un appairage | `devices.token_sha256`, `pairing_codes.code_sha256`, `pairing_codes.wait_sha256` = SHA-256 ; aucun jeton, code ni jeton d'attente en clair dans aucune colonne | — |
| E07-REQ-14, INV-20 | contrat | routes du compte dans `syncsave-v1.yaml` | aucune propriété dont le nom contient `password`, `passwd`, `email` ou `mail` | — |
| E07-REQ-15, INV-16 | liste | `syncsave devices` | par Appareil : nom, type, dernière activité (heure du Service, ou jamais), état `active`/`removed`, Appareil courant marqué | — |
| E07-REQ-16 | renommer | `syncsave devices rename <id> "Portable"` puis `syncsave conflicts` | la Version de cet Appareil dit `from Portable` ; historique et liste des Sauvegardes portent `device_name` « Portable » | nom vide, > 64 caractères ou caractère de contrôle : 400 `invalid_request` ; Appareil d'un autre Joueur : 404 `device_not_found` |
| E07-REQ-17, E07-REQ-18 | retirer | `syncsave devices remove <id>` puis requête avec le jeton retiré | 401 `invalid_device_token` ; Sauvegardes et Versions de cet Appareil toujours listées avec leur origine | retirer l'Appareil courant : 409 `current_device` ; autre Joueur : 404 |
| E07-REQ-19 | API locale | mêmes opérations par l'API locale | mêmes résultats que la sous-commande | — |
| E07-REQ-80, OKR-5 | durée | code affiché, approbation 40 s plus tard (horloge monotone simulée), relevé | `pairing_duration_ms` = 40 000 dans `state.json` ; aucun appel au Service hors routes d'appairage (INV-19) | — |
| contrôle en plus | abandon | code approuvé, Démon qui affichait arrêté ; code expiré | aucun Appareil actif créé ; relevé tardif : 410 | — |

</intent-contract>

## Code Map

- `internal/server/store/sync.go` -- `EnrollDevice` (garder ; colonne `type` par défaut `pc`), `DeviceByToken` (filtrer `removed_at IS NULL`, puis poser `last_seen_at` si nul ou plus vieux d'une minute, une seule écriture), `Device` (ajouter `Type`). `history.go` et `sync.go` joignent déjà `devices` pour `device_name` : un renommage s'y voit sans autre changement.
- `internal/server/store/migrations/0005_accounts.sql` -- nouvelle migration (Design Notes) ; `0001` à `0004` intouchés.
- `internal/server/store/accounts.go` (nouveau) -- `CreateAccount`, `CreatePairing`, `ApprovePairing`, `CollectPairing`, `Devices`, `RenameDevice`, `RemoveDevice`. `export_test.go` a déjà `SetClock`.
- `internal/server/api/api.go` -- table `routes` et carte des gestionnaires : ajouter les routes publiques (sans jeton) et authentifiées ; `dispatch` saute `authenticate` pour une route publique et garde le 503 `sync_disabled` ; interface `Store` étendue ; `Options.TrustedProxies`, `Options.Now`. Ne pas toucher aux routes existantes.
- `internal/server/api/accounts.go` (nouveau) -- gestionnaires du compte, de l'appairage et des Appareils ; `ratelimit.go` (nouveau) -- limiteur en mémoire ; `token.go` -- ajouter jeton d'attente et code (ou `pairing.go` nouveau).
- `internal/server/api/limit_test.go` (`memoryStore`) -- y ajouter les nouvelles méthodes de `Store` (stubs) pour qu'il compile ; `api_test.go` `failingStore` embarque `*store.Store` : rien à faire.
- `internal/server/web/ratelimit.go` -- `clientIP`, `clientKey` (règle des proxies de confiance de E01) : les réutiliser par des enveloppes exportées dans un nouveau `internal/server/web/clientip.go`, sans changer le reste du paquet.
- `cmd/syncsave-server/main.go` -- `serve` : passer `TrustedProxies: cfg.TrustedProxies` à `api.Options` ; `admin enroll` inchangé.
- `internal/protocol/account.go` (nouveau) -- types et codes du compte ; `protocol.go` intouché.
- `internal/client/service/service.go` -- `send` : n'envoyer `Authorization` que si le jeton n'est pas vide ; nouveau `account.go` : `NewAnonymous` et les appels des nouvelles routes.
- `internal/client/servicetest/servicetest.go` -- faux Service : registre dynamique des Appareils sous son propre verrou (remplace la carte globale `devices` et `nameOf`), horloge du faux Service réglable, nouvelles routes.
- `internal/client/state/state.go` -- champ facultatif `pairing_duration_ms` ; un `state.json` de 2.3 se relit.
- `internal/client/daemon/daemon.go` -- `Executor` (ajouter les méthodes), `Enroll` (extraire l'adoption d'un jeton dans une fonction partagée, comportement inchangé), codes. Nouveau `account.go` pour les opérations du compte.
- `internal/client/localapi/{localapi.go,client.go}` -- routes ajoutées aux deux endroits ; aide pour plusieurs méthodes sur `/v1/join`.
- `cmd/syncsave/main.go` -- ajouter `"account", "pair", "devices"` au `switch` de `run` vers une fonction d'un nouveau `cmd/syncsave/account.go`, et les lignes d'usage ; rien d'autre.
- `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml` -- décrire chaque nouvelle route (tests `TestOpenAPIDescribesRoutes` existants).
- `internal/e2e/` -- nouveau `accounts_test.go` ; réutiliser `startService`, `newDaemonClock`, `synthtest`.
- `deploy/roketlab/.env.example` -- commentaire de `SYNCSAVE_TRUSTED_PROXIES` : il vaut aussi pour les limites de `/v1`.
- `.github/workflows/ci.yml` -- rien : `./internal/client/...` et `./cmd/syncsave/...` sont déjà dans le job Windows, `./...` dans le job Linux.

## Tasks & Acceptance

**Execution:**
- [x] `internal/protocol/account.go` -- types, codes, `NormalizePairingCode`, `FormatPairingCode`, `CleanDeviceName`, `ValidDeviceType` (+ `account_test.go`) -- socle partagé.
- [x] `internal/server/store/migrations/0005_accounts.sql`, `internal/server/store/accounts.go`, `sync.go` (+ `accounts_test.go`) -- Design Notes ; tests `TestCreateAccountStartsTrialAtServiceTime`, `TestPairingApproveCollectOnce`, `TestPairingCodeUsedTwice`, `TestPairingExpiresAfterTenMinutes` (9 min 59 s accepté, 10 min 1 s refusé à l'approbation et au relevé), `TestPairingApprovedThenAbandonedCreatesNoDevice`, `TestOnlyDigestsAreStored`, `TestRenameDeviceShowsInHistoryAndSaves`, `TestRemoveDeviceRevokesTokenKeepsVersions`, `TestDevicesAreFilteredByPlayer`, `TestLastSeenIsServiceTime`, `TestEnrollDeviceStillWorks` -- E07-REQ-01 à 03, 06 à 09, 13, 15 à 18.
- [x] `internal/server/web/clientip.go` -- `ClientIP`, `ClientKey` exportés -- règle des proxies.
- [x] `internal/server/api/{api.go,accounts.go,ratelimit.go,token.go}`, `limit_test.go` (+ `accounts_test.go`, `ratelimit_test.go`) -- routes et limites ; tests `TestAPICreateAccount`, `TestAPIPairingFlow` (création, code au format, approbation, relevé unique, `GET /v1/saves` du second voit les Sauvegardes du premier), `TestAPIPairingRefusals` (réemploi, expiré par vieillissement SQL de `expires_at`, inconnu, relevé inconnu), `TestAPIWrongCodesAreLimited` (11e refusée puis acceptée à +1 h, autre adresse libre), `TestAPIAccountCreationsAreLimited` (6e refusée puis acceptée à +1 h), `TestAPIClientAddressBehindTrustedProxy` (`X-Forwarded-For` lu seulement depuis un proxy de confiance), `TestAPIDevicesListRenameRemove` (dont 401 après retrait, 404 autre Joueur, 409 Appareil courant), `TestAPIAccountRoutesHaveNoPasswordNorEmail` (contrat YAML), `TestPairingCodeAlphabet` (1 000 tirages) -- E07-REQ-04, 05, 11, 12, 14.
- [x] `cmd/syncsave-server/main.go` -- `TrustedProxies` vers l'API.
- [x] `contracts/openapi/syncsave-v1.yaml` -- routes, schémas, codes ; `security: []` sur les routes publiques.
- [x] `internal/client/service/{service.go,account.go}` (+ test) -- client anonyme et appels.
- [x] `internal/client/servicetest/servicetest.go` -- Design Notes.
- [x] `internal/client/state/state.go` (+ test de relecture d'un état de 2.3) -- `pairing_duration_ms`.
- [x] `internal/client/daemon/{daemon.go,account.go}` (+ `account_test.go`) -- tests `TestCreateAccountStoresToken`, `TestCreateAccountRefusedWhenLinked`, `TestCreateAccountAfterRemovalIsAllowed`, `TestJoinShowsCodeAndLinks`, `TestJoinRenewsExpiredCode`, `TestJoinRecordsPairingDuration` (40 000 ms, seuls les appels d'appairage reçus), `TestPairApprovesCode`, `TestDevicesRenameRemoveByPrefix`, `TestNoTokenNorCodeInLogs` -- E07-REQ-04, 10, 19, 80.
- [x] `internal/client/localapi/{localapi.go,client.go}`, `contracts/localapi/localapi-v1.yaml` (+ tests) -- routes ; test qui passe chaque opération par l'API locale et compare au résultat des `Ops` -- E07-REQ-19.
- [x] `cmd/syncsave/{main.go,account.go}` (+ `account_test.go`) -- sous-commandes ; tests d'analyse des arguments, d'affichage (code `XXXX-XXXX`, nouveau code, liaison, durée) par un faux `Executor`, et un test de bout en bout de la CLI contre le faux Service (`account start`, `account join` dans une goroutine, `pair`, `devices`, `devices rename`, `devices remove`) -- E07-REQ-19.
- [x] `internal/e2e/accounts_test.go` -- `TestE2EAccountStartJoinPairAndPrepare` (Verify du ticket : A crée le compte, B rejoint par un code que A approuve, A synchronise une sauvegarde modifiée, B la récupère par `Prepare`), `TestE2ERenamedDeviceIsTheOriginInConflicts`, `TestE2ERemovedDeviceIsRefusedVersionsKept`.
- [x] `deploy/roketlab/.env.example` -- commentaire.

**Acceptance Criteria:**
- E07-REQ-19: WHEN une opération du compte (création, appairage, approbation, liste, nom, retrait) passe par l'API locale, the Daemon shall rendre le même résultat que la sous-commande en processus.
- E07-REQ-10: WHEN le relevé du Démon reçoit 410 `pairing_code_expired`, the Daemon shall demander un nouveau code et le rendre au prochain affichage, sans perdre l'heure monotone du premier affichage.
- INV-20: WHEN un Appareil crée un compte, rejoint un compte ou s'authentifie, the Service shall ne demander que des jetons, des codes et un nom d'Appareil.
- Must not change: WHEN `syncsave-server admin enroll` puis `syncsave enroll` s'exécutent, the Service and the Daemon shall relier l'Appareil comme avant cette story (tests existants verts sans affaiblir leurs assertions).
- Contrats: WHEN les tests tournent, each route du Service et de l'API locale shall figurer dans son fichier OpenAPI.
- Journaux: WHEN le Démon ou le Service journalise une opération du compte, the log line shall ne contenir aucun jeton, Code d'appairage ni jeton d'attente.

## Implementation Notes

Construit le 2026-12-08. Aucun test n'a été lancé sur ce PC, à cause de la règle Defender. Les commandes de Verification passent : `gofmt -l .` ne sort rien ; `go vet ./...` et `GOOS=windows go vet ./...` passent ; `go mod tidy -diff` et `go mod verify` aussi ; `CGO_ENABLED=0 go build ./...` et les trois compilations croisées réussissent. Compose n'a pas été contrôlé, Docker n'étant pas installé sur ce poste. Les tests tourneront dans la CI après le push.

- Protocole : `internal/protocol/account.go` porte les types, les codes, l'alphabet, `NormalizePairingCode`, `FormatPairingCode`, `CleanDeviceName` et `ValidDeviceType`.
- Service :
  - la migration `0005_accounts.sql` ;
  - `store/accounts.go`, et dans `sync.go` le champ `Device.Type`, le filtre `removed_at` et le tampon `last_seen_at` posé au plus une fois par minute ;
  - `web/clientip.go` ;
  - `api/accounts.go` pour les routes, `api/pairing.go` pour le code et le jeton d'attente (au lieu de `token.go`) et `api/ratelimit.go` ;
  - `dispatch`, qui saute `authenticate` pour les trois routes publiques ;
  - le contrat OpenAPI.
- Client du Service : `NewAnonymous` n'envoie pas d'en-tête `Authorization`. Le faux Service (`servicetest/accounts.go`) tient un registre d'Appareils sous `devMu` et a sa propre horloge (`Now`, `Advance`) ; il expose `PairingCodes`, `Devices` et `AllCalls`.
- Démon :
  - `daemon/account.go` porte les huit opérations ;
  - `adopt` est extrait d'`Enroll` et partagé avec la création de compte et l'appairage ;
  - `Config.Hostname` fournit le nom par défaut ;
  - l'appairage en cours vit dans la mémoire des `Ops` ;
  - la durée d'appairage va dans `state.json` (`pairing_duration_ms`).
- API locale et CLI :
  - huit routes (`/v1/account`, `/v1/join` en POST, GET et DELETE, `/v1/approvals`, `/v1/devices`, `/v1/devices/rename`, `/v1/devices/remove`), avec un helper `methods` ;
  - les statuts HTTP des nouveaux codes ;
  - `cmd/syncsave/account.go` ; dans `main.go`, seulement le `case` et les lignes d'usage ;
  - le contrat local.
- Tests : tous ceux que nomme Tasks, plus `TestDefaultDeviceName` et `TestJoinKeepsWaitingWhenUnreachable` pour le Démon, et trois tests d'API locale avec un faux `Executor` (aller-retour, refus, codes d'erreur).

Écarts au texte du plan :
- Le store détecte un code déjà pris par `ON CONFLICT (code_sha256) DO NOTHING RETURNING` plutôt qu'en attrapant l'erreur 23505. L'effet est le même : `ErrPairingCodeTaken`, puis au plus 5 tirages.
- Avant de créer ou de rejoindre un compte, un Démon relié appelle `GET /v1/device`. Si le Service répond par une erreur 5xx (proxy, Service indisponible), le Démon renvoie `service_unreachable` et non `already_linked` : la réponse ne permet pas de savoir si l'Appareil est encore relié.
- Si le joueur arrête `account join` (Ctrl+C), la CLI appelle `CancelJoin`. Sans cela, un Démon garderait en mémoire l'attente d'une session abandonnée.

Hypothèses déjà prises par le plan (recopiées) :
- [HYPOTHÈSE : l'adresse du client se lit par la règle et la variable `SYNCSAVE_TRUSTED_PROXIES` de la liste d'attente ; en IPv6, on compte par réseau /64.]
- [HYPOTHÈSE : les seuils se comptent sur une heure glissante ; le blocage dure une heure à partir de l'événement qui atteint le seuil.]
- [HYPOTHÈSE : une approbation refusée parce que le code est inconnu, expiré ou déjà servi compte comme une saisie fausse.]
- [HYPOTHÈSE : au plus 30 codes émis par heure et par adresse. Le ticket ne demande pas cette limite ; elle protège la table.]
- [HYPOTHÈSE : un code inconnu, un code expiré et un code déjà servi ont chacun leur code d'erreur.]
- [HYPOTHÈSE : l'empreinte du code est un SHA-256 sans sel, comme le demande le ticket, malgré ses ~40 bits ; le code ne vit que 10 minutes et ne sert qu'une fois.]
- [HYPOTHÈSE : l'Appareil n'est créé qu'au relevé du jeton, jamais à l'approbation.]
- [HYPOTHÈSE : si la réponse qui portait un jeton se perd, l'Appareil reste actif ; le joueur le retire de la liste.]
- [HYPOTHÈSE : le jeton d'attente reste dans la mémoire du Démon ; un redémarrage relance l'appairage.]
- [HYPOTHÈSE : la durée d'appairage se compte depuis le premier code affiché dans la session.]
- [HYPOTHÈSE : le nom par défaut est le nom d'hôte et le type par défaut `pc` ; `--device-type` servira pour E05 et E06.]
- [HYPOTHÈSE : `trial_started_at` reste nul pour un Joueur créé par `admin enroll` ; la story 7.2 placera les Joueurs existants en essai.]
- [HYPOTHÈSE : la liste montre aussi les Appareils retirés, à l'état `removed`.]
- [HYPOTHÈSE : un Appareil ne peut pas se retirer lui-même.]
- [HYPOTHÈSE : un Démon relié ne crée ni ne rejoint un compte tant que le Service accepte son jeton.]
- [HYPOTHÈSE : on désigne un Appareil par un préfixe d'au moins 8 caractères de son identifiant.]
- [HYPOTHÈSE : sans dossier de blobs, `/v1` répond 503 aussi pour les routes du compte.]

Hypothèses prises pendant la construction (à valider par l'utilisateur) :
- [HYPOTHÈSE : `account join` ne dit qu'une fois que le Service est injoignable tant que la panne dure. Après un relevé réussi, une nouvelle panne est de nouveau signalée une fois.]
- [HYPOTHÈSE : les identifiants UUIDv7 commencent par l'horodatage. Deux Appareils créés à moins d'une minute environ d'intervalle partagent donc leurs 8 premiers caractères, et ce préfixe répond `ambiguous_device`. La CLI affiche l'identifiant complet ; le joueur ajoute des caractères.]
- [HYPOTHÈSE : `account start` affiche les dates d'essai que donne le Service (début et fin, en UTC). Aucune règle de licence n'en découle ici : ce sera la story 7.2.]
- [HYPOTHÈSE : `pairing_duration_ms` garde la dernière durée mesurée. Une création de compte ou un `enroll` ultérieurs ne l'effacent pas.]
- [HYPOTHÈSE : le Démon refuse localement, en `pairing_code_invalid`, un code mal formé (`pair`), sans appeler le Service. Un tel refus ne compte donc pas dans la limite de saisies fausses du Service.]
- [HYPOTHÈSE : le faux Service vérifie l'existence de l'Appareil avant le nom lors d'un renommage, alors que l'API réelle vérifie le nom d'abord. Le Démon valide le nom avant tout appel, donc ce cas n'apparaît pas.]

Hypothèses prises pendant la revue (à valider par l'utilisateur) :
- [HYPOTHÈSE : une requête admise réserve sa place dans la limite jusqu'à sa fin. Si les événements comptés et les requêtes en cours atteignent déjà le seuil, la requête suivante reçoit 429 avec `Retry-After: 1`. Une rafale parallèle ne passe donc plus le seuil.]
- [HYPOTHÈSE : un 5xx du Service ou du proxy pendant une opération du compte se traduit par `service_unreachable`. Cela vaut aussi pendant l'attente d'approbation, qui continue.]
- [HYPOTHÈSE : `StartJoin` ne reprend une attente en mémoire que si son code est encore valide. Sinon il repart d'un nouveau code, et la durée d'appairage se compte depuis ce code. Un `enroll` met fin à l'attente en cours.]
- [HYPOTHÈSE : un Appareil dont l'approbateur a été retiré entre l'approbation et le relevé est quand même créé ; le joueur le voit dans la liste et peut le retirer. À trancher : invalider ces approbations au retrait.]
- [HYPOTHÈSE : l'échec de l'écriture de `last_seen_at` n'empêche pas l'authentification ; cette date n'est qu'une donnée de suivi.]

## Plan Change Log

## Review Triage Log

### 2026-12-09 — Review pass
- verdicts: 6 findings — high 0, medium 3, low 3, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` Les limites anti-abus (E07-REQ-11, E07-REQ-12) se contournent par des requêtes concurrentes : `admit` ne réservait rien avant `record`, donc une rafale parallèle passait le seuil. — Vérifié dans `ratelimit.go` et les trois gestionnaires de `accounts.go`. Correctif : `admit` réserve une place (`pending`) et refuse avec `Retry-After: 1` quand événements et requêtes en cours atteignent le seuil ; `done(key, now, counted)`, différé, solde chaque requête admise ; `sweep` épargne une entrée qui a une requête en cours. Tests ajoutés : `TestLimiterCountsRequestsInFlight` et `TestLimiterKeepsEntriesInFlight` ; les tests existants sont adaptés.
  - `[medium]` `[patch]` `account join` s'arrêtait sur une réponse 5xx (proxy 502, 503) : `accountError` la rendait en `service_error` et la boucle de la CLI sortait sans `CancelJoin`, alors que `checkUnlinked` traitait déjà ce statut comme injoignable. — Correctif : dans `accountError`, une `ProblemError` de statut ≥ 500 donne `service_unreachable`. Test : `TestJoinKeepsWaitingOnProxyError`.
  - `[medium]` `[patch]` Une attente restée en mémoire était reprise sans contrôle. `StartJoin` rendait un code expiré et comptait la durée depuis la session abandonnée (E07-REQ-80). `Enroll` gardait l'attente, qui pouvait plus tard adopter un jeton par-dessus l'enrôlement. — Correctif : la reprise exige un code encore valide, sinon un nouveau code est demandé après `checkUnlinked` ; `Enroll` remet `o.join` à nil. Tests : `TestStartJoinDropsAnExpiredWait`, `TestEnrollEndsTheWait`.
  - `[low]` `[reject]` `CollectPairing` crée l'Appareil même si l'Appareil approbateur a été retiré entre-temps. — Réel, mais il faut qu'un jeton ait été volé, puis retiré dans les 10 minutes de vie du code. Le nouvel Appareil apparaît alors dans la liste et se retire. Le correctif ajoute une garde et une sémantique que le plan ne fixe pas : rejeté, et noté en `[HYPOTHÈSE]` dans Implementation Notes pour décision.
  - `[low]` `[patch]` Un échec de l'écriture de `last_seen_at` faisait échouer `DeviceByToken`, donc l'authentification de toute requête, y compris les lectures de E02. — Correctif direct : le tampon est posé au mieux et son erreur ignorée, commentaire à l'appui.
  - `[low]` `[patch]` Le message `not_enrolled` n'indiquait que `syncsave enroll --token-file`, qu'un joueur du parcours 7.1 ne connaît pas. — Correctif direct du texte : il propose `syncsave account start` et `syncsave account join`, puis `enroll` avec un jeton d'administrateur. Aucun test ne lit ce texte.

### 2026-12-09 — Revue de suivi indépendante (Opus, xhigh)
- verdicts : 9 constats — medium 1, medium-low 1, low 6, décision de l'utilisateur 1 ; 8 corrigés, 1 laissé à l'utilisateur. Aucun test lancé sur ce PC (règle Defender) : ils tournent dans la CI.
- constats :
  - `[low]` `[patch]` Une approbation acceptée dans les dernières secondes du code n'était jamais remise : `ApprovePairing` l'acceptait jusqu'à l'expiration, alors que `CollectPairing` refuse après, et le Démon relève toutes les 2 s. — Correctif : `store.ApprovePairing` prend `minLeft` et répond `ErrPairingExpired` quand `expires_at − maintenant < minLeft` ; l'API passe `api.MinApprovalLeft` = `PairingInterval` + 10 s = 12 s. Le 410 dit d'approuver le nouveau code, et le message du Démon (`describeRefusal`) dit d'attendre le nouveau code de l'autre Appareil, ou d'y relancer `syncsave account join`. Le faux Service applique la même règle ; le contrat OpenAPI décrit le 410. Tests : `TestPairingApprovalNeedsTimeToCollect` (12 s pile acceptées, 1 µs de moins refusée, rien d'écrit, relevé possible jusqu'à l'expiration), `TestPairingExpiresAfterTenMinutes` adapté, bloc « closing » de `TestAPIPairingRefusals`, `TestPairRefusesACodeAboutToExpire`.
  - `[low]` `[patch]` `account join` quittait sans annuler l'attente sur toute erreur autre que `service_unreachable`. — Correctif : `forgetJoin`, extrait de `stopJoin`, appelle `CancelJoin` (5 s au plus) avant `fail`. Test : `TestAccountJoinStops` attend `cancel` après trois erreurs différentes.
  - `[low]` `[patch]` Le Démon ignorait `Retry-After` : le message disait toujours « try again in an hour ». — Correctif : `ProblemError.RetryAfter` lit l'en-tête en secondes entières (plafond 7 jours) ; `describeRefusal` écrit la durée (secondes, minutes arrondies au-dessus, heures et minutes), sinon « try again later ». Une date HTTP n'est pas lue, pour ne pas dépendre de l'horloge de l'appareil (INV-16). Tests : `TestProblemRetryAfter`, `TestRefusalTellsTheWaitOfRetryAfter`.
  - `[low]` `[patch]` `StartJoin` reprenait une attente sans regarder le nom ni le type demandés. — Correctif : la reprise exige la même adresse, le même nom et le même type ; sinon l'attente est oubliée et un nouveau code demandé. Test : `TestStartJoinRestartsForAnotherNameOrType`.
  - `[medium]` `[patch]` La table pleine du limiteur se refermait pour tout le monde : au-delà de 100 000 clés, toute nouvelle adresse était refusée, et une attaque IPv6 tournant sur des /64 bloquait tout nouvel Appareil. — Correctif : une liste `container/list` range les entrées par dernier usage ; une nouvelle clé sur une table pleine évince l'entrée utilisée le moins récemment qui n'a aucune requête en cours. La mémoire reste bornée à 100 000 clés. La réservation `admit`/`done` est intacte : une entrée en cours n'est jamais évincée ; si toutes le sont, refus pour 1 s. `fullUntil` et `firstExpiry` disparaissent ; le contrat OpenAPI ne parle plus de refus sur table pleine. Cela remplace « table pleine → refus (comme E01) » des Design Notes ; le limiteur de la liste d'attente (E01) n'est pas touché. [HYPOTHÈSE : « les plus anciennes » se lit « utilisées le moins récemment » ; une entrée évincée perd son compte et son blocage, ce qui n'aide qu'un attaquant qui dispose déjà de plus de 100 000 réseaux.] Tests : `TestLimiterFullTableEvictsLeastRecentlyUsed`, `TestLimiterEvictionSparesRequestsInFlight`, `TestLimiterFloodStaysBoundedAndOpen` (100 500 réseaux /64 avec la vraie borne) ; `TestLimiterTableIsBounded` est retiré.
  - `[medium-low]` `[patch]` Sans `SYNCSAVE_TRUSTED_PROXIES`, les limites deviennent globales derrière Traefik, sans que rien ne le signale. — Correctif : `web.ForwardWarning` journalise un avertissement, sans aucune adresse et au plus une fois par processus (instance partagée `web.UntrustedForwardWarning()`), quand un `X-Forwarded-For` arrive d'un pair non déclaré. La page (inscription) et `/v1` (`clientKey`) l'appellent. Note ajoutée au ticket de la story 1.3 : le Compose de production devra poser la variable sur le réseau de Traefik, et `compose_test` le contrôler. Tests : `TestForwardWarningLogsOnceWithoutAddress`, `TestForwardWarningWithoutTrustedProxies`, `TestSignupWarnsOfUntrustedForward`, `TestUntrustedForwardWarningIsSharedByTheProcess`, `TestClientKeyWarnsOfUntrustedForward`.
  - `[low]` `[patch]` `CleanDeviceName` acceptait des noms visuellement vides ou trompeurs : il n'excluait que les caractères Cc. — Correctif : refus aussi de `unicode.Cf` (U+200B, U+202E, U+FEFF, U+00AD…), et exigence d'au moins un caractère visible (lettre, chiffre, ponctuation ou symbole). Le nom par défaut tiré du nom d'hôte retire aussi ces caractères et retombe sur « SyncSave device » s'il ne reste rien de visible. [HYPOTHÈSE : sont refusés en plus les séparateurs de ligne et de paragraphe (U+2028, U+2029), qui coupent une ligne de la CLI, et ne comptent pas comme visibles les remplisseurs hangûl (U+115F, U+1160, U+3164, U+FFA0), ni le motif braille vide (U+2800).] Messages et contrat OpenAPI mis à jour. Tests : `TestCleanDeviceName` (le cas U+200B passe de accepté à refusé), cas « format » et « invisible » de `TestAPICreateAccount` et de `TestAPIDevicesListRenameRemove`, `TestDefaultDeviceName`.
  - `[low]` `[patch]` Les redirections renvoyaient des corps secrets : le client de l'API n'avait pas de `CheckRedirect`, et un 307 ou 308 renvoie le corps (jeton d'attente, code d'appairage) à la nouvelle adresse. — Correctif : `NewHTTPClient` pose `CheckRedirect` → `http.ErrUseLastResponse`, et `New` comme `NewAnonymous` travaillent sur une copie du client donné, avec la même règle. Un 3xx devient une `ProblemError` `http_3xx`, que `accountError` traduit par un message clair. Rien n'en dépendait : le Service ne redirige aucune route `/v1/…`, et le client appelle des chemins complets. Tests : `TestClientFollowsNoRedirect` (client par défaut, client de test, client qui suit les redirections ; cinq appels ; le client donné n'est pas modifié), `TestJoinFollowsNoRedirect`.
  - `[decision]` `[defer]` « Retirer un Appareil volé ne suffit pas. » — Non traité ici : la réponse est une décision de produit qui revient à l'utilisateur, et l'orchestrateur la porte au registre. [HYPOTHÈSE : en attendant sa décision, le comportement livré reste tel quel : retirer un Appareil refuse son jeton dès la requête suivante, sans rien révoquer de plus.]

## Design Notes

**Contraintes d'exécution (impératives).** Une règle Defender ASR bloque tout exécutable fraîchement compilé sur ce PC : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner (pas de WASM, pas de copie de binaires, pas de réglage Defender, pas d'autre interpréteur). Seules les commandes de Verification tournent ici ; les tests tournent dans la CI GitHub : les écrire complets, sans attente réelle (horloges simulées), et les relire. Toute édition contenant des `\` passe par l'outil Edit ou Write. Ne pas commiter. Ordre de travail, l'arbre restant compilable : protocole → store et migration → API, contrat OpenAPI → client du Service, faux Service, état → Démon → API locale, CLI, contrat local → e2e. Une fois le protocole écrit, le Service et le client peuvent être confiés à deux sous-tâches bornées en parallèle. Budget : environ 75 minutes ; si le temps manque, livrer dans cet ordre, toujours compilable et vérifié, et dire ce qui manque.

**Protocole** (`internal/protocol/account.go`, noms JSON fixés) :
- Codes : `pairing_code_invalid` (404), `pairing_code_expired` (410), `pairing_code_used` (409), `pairing_not_found` (404), `too_many_code_attempts` (429), `too_many_accounts` (429), `too_many_pairings` (429), `device_not_found` (404), `current_device` (409). Erreurs de validation : `invalid_request` existant.
- `AccountRequest{device_name, device_type}` ; `AccountResponse{player_id, device_id, device_name, device_type, device_token, trial_started_at, trial_ends_at}` (RFC 3339 UTC, Service).
- `PairingRequest{device_name, device_type}` ; `PairingResponse{pairing_code, wait_token, expires_at, expires_in_ms, interval_ms}` ; `PairingTokenRequest{wait_token}` ; `PairingTokenResponse{status ("pending"|"approved"), player_id, device_id, device_name, device_type, device_token}` (champs du jeton absents tant que `pending`) ; `ApprovalRequest{pairing_code}` ; `ApprovalResponse{device_name, device_type}`.
- `DeviceRecord{device_id, name, type, state ("active"|"removed"), last_seen_at *string, created_at, current bool}` ; `DevicesResponse{devices []DeviceRecord}` (ordre `created_at`, puis `device_id`) ; `RenameDeviceRequest{name}`.
- Alphabet du code : `23456789ABCDEFGHJKMNPQRSTUVWXYZ` (31 signes). `FormatPairingCode` rend `XXXX-XXXX` ; `NormalizePairingCode` retire espaces et tirets, passe en majuscules et rend `(8 signes, true)` seulement si chacun est dans l'alphabet. Tirage : `crypto/rand` par rejet (aucun biais de modulo).
- `CleanDeviceName` : espaces de bord retirés, UTF-8 valide, 1 à 64 runes, aucun `unicode.IsControl`. `ValidDeviceType` : `pc`, `steam_deck`, `handheld`, `android` ; vide vaut `pc`. La contrainte SQL admet aussi `web`, réservé à la session web de 7.3, que l'API refuse ici.

**Migration `0005_accounts.sql`** : `players.trial_started_at timestamptz NULL` (posé par `CreateAccount` seulement ; nul pour un Joueur de `admin enroll`) ; `devices.type text NOT NULL DEFAULT 'pc' CHECK (type IN ('pc','steam_deck','handheld','android','web'))`, `devices.last_seen_at timestamptz NULL`, `devices.removed_at timestamptz NULL` ; table `pairing_codes(id uuid PK, code_sha256 bytea NOT NULL UNIQUE (32 octets), wait_sha256 bytea NOT NULL UNIQUE (32 octets), device_name text NOT NULL (1 à 64), device_type text NOT NULL (même CHECK), created_at, expires_at timestamptz NOT NULL, player_id uuid NULL REFERENCES players, approved_by_device_id uuid NULL REFERENCES devices, approved_at timestamptz NULL, device_id uuid NULL REFERENCES devices, delivered_at timestamptz NULL)` + index sur `expires_at`. Commentaires SQL en anglais, comme `0004`.

**Store** (`accounts.go`, une transaction par opération, heures de `s.now()` en UTC, `pgx.BeginFunc` comme `EnrollDevice`) :
- `CreateAccount(ctx, NewAccount{Name, Type, TokenSHA256})` → `Account{Device, TrialStartedAt}` : insère le Joueur (`trial_started_at` = maintenant) et l'Appareil (`last_seen_at` = maintenant). `TrialDays = 14` exporté ; la fin d'essai = début + 14 jours, calculée par l'API, pas stockée.
- `CreatePairing(ctx, NewPairing{CodeSHA256, WaitSHA256, Name, Type, TTL})` → `Pairing{ID, CreatedAt, ExpiresAt}` : supprime d'abord les lignes dont `expires_at` < maintenant − 24 h (nettoyage, AD-18) ; insère avec `expires_at` = maintenant + TTL ; violation d'unicité de `code_sha256` (23505) → `ErrPairingCodeTaken` (l'API retire au plus 5 codes).
- `ApprovePairing(ctx, codeSHA256, approver Device)` → `PairingInfo{DeviceName, DeviceType}` : `SELECT … FOR UPDATE` par `code_sha256` ; absente → `ErrPairingNotFound` ; `approved_at` non nul → `ErrPairingUsed` ; maintenant > `expires_at` → `ErrPairingExpired` ; sinon `player_id`, `approved_by_device_id`, `approved_at` posés.
- `CollectPairing(ctx, waitSHA256, tokenSHA256)` → `Collected{Approved bool, Device Device}` : `FOR UPDATE` par `wait_sha256` ; absente → `ErrPairingNotFound` ; `delivered_at` non nul → `ErrPairingUsed` ; maintenant > `expires_at` → `ErrPairingExpired` (même approuvé : aucun Appareil, le jeton non remis expire avec le code) ; non approuvée → `Approved: false` ; sinon insère l'Appareil (Joueur de l'approbation, nom, type, empreinte, `created_at` = `last_seen_at` = maintenant), pose `device_id` et `delivered_at`. Le jeton est tiré par l'API avant l'appel ; son empreinte est jetée si `pending`.
- `Devices(ctx, playerID)`, `RenameDevice(ctx, playerID, deviceID, name)`, `RemoveDevice(ctx, playerID, deviceID, currentDeviceID)` : `WHERE player_id = $joueur` toujours ; absent → `ErrDeviceNotFound` ; retirer l'Appareil courant → `ErrCurrentDevice` ; retrait = `removed_at` posé s'il est nul (idempotent), ligne et empreinte gardées (les Versions la nomment par clé étrangère) ; renommer un Appareil retiré est permis (son nom reste l'origine de ses Versions).
- `DeviceByToken` : `… AND removed_at IS NULL` ; puis, si `last_seen_at` est nul ou plus vieux d'une minute (heure du Service), `UPDATE devices SET last_seen_at = $now WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at < $now - interval '1 minute')`. `Device.Type` rempli.

**API.** Routes ajoutées à `routes` (ordre : après les existantes) :
- publiques (aucun jeton ; `dispatch` saute `authenticate`, garde 405 et 503 `sync_disabled`) : `POST /v1/accounts` (201 `AccountResponse`), `POST /v1/pairings` (201 `PairingResponse`, TTL 10 min, `interval_ms` 2 000), `POST /v1/pairings/token` (200 `PairingTokenResponse` ; 404 `pairing_not_found` pour un jeton d'attente mal formé ou inconnu ; 410 ; 409) ;
- authentifiées : `POST /v1/pairings/approval` (200 `ApprovalResponse` ; 404 `pairing_code_invalid` pour un code mal formé ou inconnu ; 410 ; 409), `GET /v1/devices`, `PATCH /v1/devices/{device_id}` (200 `DeviceRecord`), `DELETE /v1/devices/{device_id}` (200 `DeviceRecord` à l'état `removed`). `device_id` non UUID → 404 `device_not_found`.
- Corps JSON par `decodeJSON` existant (64 Kio). Jeton d'attente : `ssw_` + base64url de 32 octets, même forme que `NewDeviceToken`. Aucun secret dans le chemin, la requête ni le journal d'accès (qui journalise `r.URL.Path` : garder les secrets dans le corps).
- Limites (`ratelimit.go`, en mémoire, aucune adresse écrite nulle part) : clé = `web.ClientKey(web.ClientIP(r, opts.TrustedProxies))` (adresse IPv4, réseau /64 en IPv6 ; pair TCP sauf si ce pair est un proxy de confiance, alors `X-Forwarded-For` lu de droite à gauche en sautant les proxies de confiance — règle de la liste d'attente de E01). Par clé : instants des événements comptés dans l'heure glissante et `blockedUntil`. Avant de traiter : clé bloquée → 429 avec `Retry-After` (secondes arrondies au-dessus, au moins 1). Après : événement compté ; s'il atteint le seuil, `blockedUntil` = maintenant + 1 h et compteur vidé. Seuils : 10 saisies fausses (toute approbation refusée en 404, 409 ou 410), 5 créations de compte réussies, 30 codes émis. Horloge `Options.Now` (défaut `time.Now`), injectée par les tests. Au plus 100 000 clés suivies ; table pleine → refus (comme E01). Approbation : `authenticate` d'abord, puis la limite.

**Démon** (`internal/client/daemon/account.go`). Codes : `already_linked`, `unknown_device`, `ambiguous_device`, plus les codes du Service passés tels quels (`pairing_code_invalid`, `pairing_code_expired`, `pairing_code_used`, `too_many_*`, `current_device`). Types : `AccountRequest{server_url, device_name, device_type}` ; `AccountResult{server_url, player_id, device_id, device_name, device_type, trial_started_at, trial_ends_at}` ; `JoinStatus{state ("none"|"waiting"|"linked"), pairing_code, expires_in_ms, server_url, player_id, device_id, device_name, pairing_duration_ms *int64}` ; `PairResult{device_name, device_type}` ; `DeviceItem{device_id, name, type, state, last_seen_at *string, current}` ; `DevicesResult{devices}` ; `DeviceResult{device}`. `Executor` gagne : `CreateAccount(ctx, AccountRequest)`, `StartJoin(ctx, AccountRequest)`, `JoinStatus(ctx)`, `CancelJoin(ctx)`, `Pair(ctx, code)`, `Devices(ctx)`, `RenameDevice(ctx, ref, name)`, `RemoveDevice(ctx, ref)`.
- Nom par défaut : `Config.Hostname` (défaut `os.Hostname`), nettoyé (caractères de contrôle retirés, 64 runes au plus), « SyncSave device » si vide. Type par défaut `pc`.
- Démon déjà relié (`st.Enrolled()`) : `GET /v1/device` ; 401 `invalid_device_token` (Appareil retiré) → la création ou l'appairage continue ; sinon `already_linked` (Service injoignable : `service_unreachable`).
- Adoption d'un jeton : même règle qu'`Enroll` (Joueur différent → bases, file, Sauvegardes et curseur effacés), extraite dans une fonction partagée qu'`Enroll` appelle.
- Appairage sans goroutine : `StartJoin` demande un code (`POST /v1/pairings`), garde en mémoire de `Ops` (jamais sur disque) le jeton d'attente, le code, `expires_in_ms`, l'instant monotone de réception et celui du premier affichage, et rend `waiting`. Un `StartJoin` vers la même adresse pendant une attente rend l'attente en cours. `JoinStatus` relève une fois (`POST /v1/pairings/token`) : `pending` → `waiting` (compte à rebours = `expires_in_ms` − temps monotone écoulé, plancher 0) ; `approved` → adoption, `pairing_duration_ms` = maintenant − premier affichage, enregistré dans `state.json`, `linked` (gardé jusqu'au prochain `StartJoin` ou `CancelJoin`) ; 410, 409 ou 404 → nouveau code demandé, premier affichage gardé, `waiting` ; erreur de transport → `service_unreachable`, attente gardée. Sans attente : `none`. `CancelJoin` oublie l'attente.
- `Pair`, `Devices`, `RenameDevice`, `RemoveDevice` : Démon relié requis (`not_enrolled`). Une référence d'Appareil = identifiant complet ou préfixe d'au moins 8 caractères, casse ignorée, résolu sur `GET /v1/devices` (`unknown_device`, `ambiguous_device`).
- Journaux : jamais `wait_token`, `device_token` ni `pairing_code` ; un test capture les journaux du Démon pendant un appairage et y cherche ces trois valeurs.

**Faux Service** (`servicetest`) : registre des Appareils sous un verrou à part (`devMu`, pris après `s.mu` si les deux le sont) avec Joueur, nom, type, retrait ; `Token`/`Token2` gardés ; `nameOf` devient une méthode qui lit ce registre ; horloge du faux Service (`Now`, `Advance(d)`) pour l'expiration des codes ; routes du compte, de l'appairage et des Appareils avec les règles du store (10 min, usage unique, relevé unique, `current_device`, `device_not_found`) ; `PairingCodes()` rend les codes émis, pour les tests ; pas de limites anti-abus (couvertes par l'API réelle). Les Sauvegardes restent communes à tous les Joueurs du faux Service : documenté.

**API locale** : `POST /v1/account` (`AccountRequest`), `POST /v1/join` (`AccountRequest`) / `GET /v1/join` / `DELETE /v1/join` (`JoinStatus`), `POST /v1/approvals` (`{"pairing_code"}`), `GET /v1/devices`, `POST /v1/devices/rename` (`{"device","name"}`), `POST /v1/devices/remove` (`{"device"}`). Une aide `methods` sert plusieurs méthodes sur `/v1/join` (405 avec `Allow` sinon). Codes d'erreur mappés sur un statut HTTP comme les codes existants (`statusOf`).

**CLI** (`cmd/syncsave/account.go`) : `syncsave account start --server URL [--name N] [--device-type T]`, `syncsave account join --server URL [--name N] [--device-type T]`, `syncsave pair <code>`, `syncsave devices`, `syncsave devices rename <device> <name>`, `syncsave devices remove <device>` ; `--state-dir` partout, même `executor` que les autres commandes. `account join` affiche `Pairing code: XXXX-XXXX`, la commande `syncsave pair XXXX-XXXX` à taper sur un Appareil relié et la durée de validité, puis relève par `JoinStatus` toutes les 2 s (`deps.Clock.Sleep`, horloge du processus par défaut) ; un nouveau code s'affiche avec `The code expired; new pairing code: …` ; une erreur `service_unreachable` est dite une fois et le relevé continue ; à la liaison : joueur, nom de l'Appareil et durée. `devices` : une ligne par Appareil (identifiant complet, nom, type, `last active <RFC 3339 UTC>` ou `never active`, état, `(this device)`). Anglais, aucun jeton ni chemin. Dans `main.go`, seulement le `case` et les lignes d'usage.

**Hypothèses du plan** (à recopier dans Implementation Notes, chacune en `[HYPOTHÈSE : …]`) : adresse du client lue par la règle et la variable `SYNCSAVE_TRUSTED_PROXIES` de la liste d'attente, IPv6 compté par /64 ; seuils comptés sur une heure glissante, blocage d'une heure à partir de l'événement qui atteint le seuil ; une approbation refusée pour code inconnu, expiré ou déjà servi compte comme saisie fausse ; limite de 30 codes émis par heure et par adresse (non demandée par le ticket, protège la table) ; codes distincts pour inconnu, expiré et déjà servi ; empreinte SHA-256 sans sel du code, comme le ticket le demande, malgré ses ~40 bits (10 min de vie, usage unique) ; l'Appareil n'est créé qu'au relevé du jeton, jamais à l'approbation ; un jeton remis dont la réponse s'est perdue laisse un Appareil actif que le joueur retire de la liste ; le jeton d'attente reste en mémoire du Démon, un redémarrage relance l'appairage ; durée d'appairage comptée depuis le premier code affiché de la session ; nom par défaut = nom d'hôte, type par défaut `pc` (`--device-type` pour E05 et E06) ; `trial_started_at` nul pour un Joueur de `admin enroll` (7.2 placera les Joueurs existants en essai) ; la liste montre aussi les Appareils retirés, à l'état `removed` ; retirer l'Appareil courant est refusé ; un Démon relié ne crée ni ne rejoint un compte tant que son jeton est accepté ; référence d'Appareil par préfixe de 8 caractères ; `/v1` sans dossier de blobs répond 503 aussi pour les routes du compte.

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (types des tests compris)
- `go mod tidy -diff` et `go mod verify` -- expected: aucun écart ; all modules verified
- `CGO_ENABLED=0 go build ./...`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave`, `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/syncsave` -- expected: succès
- CI GitHub après la fusion et le push par le parent (`go test` interdit sur ce PC) : jobs `go`, `windows`, `docker` verts, pas CM-1 inchangé -- expected: tests nommés dans Tasks verts, tests existants verts.

**Manual checks (if no CLI):**
- Relire chaque test nouveau : horloges simulées, aucune attente réelle, assertions sur les codes stables ; aucun jeton, code ni jeton d'attente dans les journaux capturés.

## Auto Run Result

Status: built

Passée à `built` le 2026-12-09, après sa revue de suivi et la CI verte sur `main` (0d74c1a : jobs Go, Windows, Compose et Desktop).

Le statut reste `in-review` et non `built`, sur consigne de l'orchestrateur : aucun test n'a pu tourner sur ce PC (règle Defender). Le passage à `built` se fera après une CI verte.

**Changement livré.** Le premier Appareil crée le compte sans aucune saisie, avec un essai daté par l'horloge du Service. Les Appareils suivants rejoignent le compte par un code de 8 signes, valable 10 minutes et à usage unique, qu'un Appareil relié approuve. La CLI liste les Appareils, les renomme et les retire. Le Service applique des limites par adresse :
- 10 saisies fausses par heure ;
- 5 créations de compte par heure ;
- 30 codes émis par heure.

Le Démon enregistre la durée d'appairage (OKR-5). `admin enroll` et `syncsave enroll` restent inchangés.

**Fichiers.**
- Service :
  - `internal/server/store/migrations/0005_accounts.sql` : colonnes de type, d'activité et de retrait, et table `pairing_codes` ;
  - `internal/server/store/accounts.go` : compte, appairage et Appareils, toujours filtrés par Joueur ;
  - `internal/server/store/sync.go` : `Device.Type`, filtre des Appareils retirés, tampon `last_seen_at` posé au mieux ;
  - `internal/server/api/accounts.go` : les sept routes ;
  - `internal/server/api/pairing.go` : tirage du code et du jeton d'attente ;
  - `internal/server/api/ratelimit.go` : limiteur en mémoire avec réservation des requêtes en cours ;
  - `internal/server/api/api.go` : routes publiques et options ;
  - `internal/server/web/clientip.go` : adresse du client derrière un proxy de confiance ;
  - `cmd/syncsave-server/main.go` : liste des proxies de confiance.
- Protocole et clients :
  - `internal/protocol/account.go` : types et codes d'erreur ;
  - `internal/client/service/account.go` : client anonyme ;
  - `internal/client/servicetest/accounts.go` : faux Service ;
  - `internal/client/state/state.go` : `pairing_duration_ms`.
- Démon et CLI :
  - `internal/client/daemon/account.go` : les huit opérations ;
  - `internal/client/daemon/daemon.go` : `adopt`, l'attente close par `Enroll`, nouveau message `not_enrolled` ;
  - `internal/client/localapi/` : routes locales ;
  - `cmd/syncsave/account.go` et `main.go` : sous-commandes.
- Contrats et déploiement : `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml`, `deploy/roketlab/.env.example`.
- Tests : les fichiers `*_test.go` cités dans Tasks, plus les tests de revue (`TestLimiterCountsRequestsInFlight`, `TestLimiterKeepsEntriesInFlight`, `TestJoinKeepsWaitingOnProxyError`, `TestStartJoinDropsAnExpiredWait`, `TestEnrollEndsTheWait`).

**Revue** (lentille `quick`, 6 constats) :
- 5 correctifs appliqués : 3 de gravité moyenne (limites contournables en parallèle, arrêt de `account join` sur un 5xx, attente périmée reprise), 2 de gravité faible (tampon `last_seen_at` bloquant, message `not_enrolled`) ;
- aucun constat reporté ;
- 1 rejeté, de gravité faible : un approbateur retiré avant le relevé n'annule pas l'appairage. Il faut un jeton volé et une fenêtre de 10 minutes, et le nouvel Appareil reste visible et se retire. Le point est noté en `[HYPOTHÈSE]` pour décision.

**Revue de suivi recommandée : true.** Trois correctifs de gravité moyenne ont été appliqués ; aucun de gravité haute. Le risque non vérifié : la réservation du limiteur, que soldent des `defer` dans les gestionnaires. Seuls des tests unitaires la couvrent, aucun test d'API concurrent, et rien n'a tourné localement.

**Vérification locale** (après les correctifs) : toutes les commandes passent.
- `gofmt -l .` ne sort rien.
- `GOOS=linux go vet ./...` et `GOOS=windows go vet ./...` ne donnent aucun diagnostic.
- `go mod tidy -diff` ne montre aucun écart ; `go mod verify` répond « all modules verified ».
- `CGO_ENABLED=0 go build ./...` passe, ainsi que les compilations de `./cmd/syncsave-server` (linux/amd64) et de `./cmd/syncsave` (linux/amd64 et windows/amd64).
- Non lancés : `go test` (Defender) et Compose (Docker absent du poste).

**Risques résiduels.**
- Aucun test n'a tourné : la CI les exécutera pour la première fois.
- Les tests de la CLI et du Démon dépendent de sorties exactes et des identifiants du faux Service.
- Le préfixe de 8 caractères est souvent ambigu avec UUIDv7.
- Les hypothèses `[HYPOTHÈSE]` restent à valider par l'utilisateur.
