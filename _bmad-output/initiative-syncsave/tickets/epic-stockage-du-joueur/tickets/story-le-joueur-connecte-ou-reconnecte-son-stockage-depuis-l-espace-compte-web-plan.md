---
title: "8.4 — Le joueur connecte ou reconnecte son stockage depuis l'espace compte web"
type: feature
ticket: '4'
created: '2026-12-10'
status: built
baseline_revision: 'e9eda18bbd1cb2ce9cf593485593cc8f0eb1f77a'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/tickets/story-le-joueur-connecte-ou-reconnecte-son-stockage-depuis-l-espace-compte-web.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/openapi/syncsave-v1.yaml
  - i18n/i18n.go
  - internal/server/web/account.go
  - internal/server/api/storage.go
  - internal/client/blobtargets/webdav/guard.go
  - internal/client/blobtargets/webdav/loginflow.go
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E08-REQ-36, E08-REQ-37, E08-REQ-38, E08-REQ-39, E08-REQ-40, E08-REQ-41, E08-REQ-42 ; INV-9, INV-13, INV-20

**Problem:** Le stockage du joueur ne se connecte que depuis un Démon (8.1). Une console sans PC ne peut ni le connecter ni le reconnecter, et l'espace compte web (7.3) ne montre pas son état.

**Approach:** L'espace compte reçoit un panneau Stockage, rendu par le Service, sans script. Il montre l'état (connecté, en erreur, déconnecté), l'adresse et l'identifiant. Le joueur y connecte un WebDAV générique, ou un Nextcloud par le Login Flow v2 que mène le Service. Le Service teste le stockage par le client WebDAV gardé de la 8.3, puis scelle et enregistre l'identifiant comme en 8.1. L'état « en erreur » vient des refus que signalent les Démons et l'élagage du Service. Une validation qui nomme un ancien stockage est refusée, pour que chaque Démon reprenne l'identifiant neuf.

## Boundaries & Constraints

**Always:**
- INV-9 : chaque échec du test donne une cause claire, traduite, et n'enregistre rien.
- INV-13 : textes en/fr/es dans `i18n/*/account.json`, vouvoiement en français, tutoiement en espagnol ; la cause « identifiants refusés » est `failure.storage`, avec le texte d'EXPERIENCE.md.
- INV-20 : le mot de passe d'application ne sert qu'au stockage ; l'entrée dans l'espace compte reste celle de la 7.3.
- Le mot de passe saisi ou reçu du Login Flow ne paraît dans aucun journal, aucune URL, aucune page rendue (pas même après un échec : champ toujours vide), aucun message d'erreur ni export. Il n'est gardé que scellé (AES-256-GCM, AAD `player_id|kind|url|username`, comme en 8.1).
- Un test de connexion réel passe avant tout enregistrement, par `webdav.NewGuardedHTTPClient` : aucune adresse interne, privée, CGNAT ou IPv4 cachée dans IPv6, et aucune redirection suivie. Le Service n'accepte que `https:`.
- INV-3, INV-8 : aucune Version n'est déplacée ni supprimée par une connexion ou une reconnexion. La règle de la 8.1 tient : une autre adresse ou un autre identifiant est refusé tant que des archives du Joueur sont gardées dans le stockage connecté (`storage_change_unsupported`).
- Formulaires : jeton anti-falsification de la session (`withSession`), CSP sans script de la 7.3, `Cache-Control: no-store`.
- Une session web n'agit jamais sur `/v1`. INV-10 : aucun tiers, seulement roketlab et le stockage du joueur.
- Tests avec données synthétiques (`webdavtest`, faux Login Flow) ; horloges simulées, aucune attente réelle.

**Never:**
- Lancer `go test`, `go run` ou un binaire construit sur ce poste (règle Defender) ; contourner la règle.
- Déconnexion sans remplaçant ; déplacer des blobs ; Google Drive et Dropbox, qui restent visibles et non sélectionnables (8.2).
- Écrans ECR-11 du bureau, de Decky et des consoles (E04 à E06).
- Toucher à l'entrée de l'espace compte (7.3), au chiffrement et à la remise de l'identifiant (8.1), ou à l'élagage (8.3), au-delà des ajouts listés.
- Garder le mot de passe ou le jeton de sondage ailleurs qu'en mémoire avant le scellement.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E08-REQ-36 | trois états | session web ; compte connecté, puis marqué en erreur, puis sans stockage | « connecté », « en erreur » (`failure.storage` et formulaire de reconnexion), « déconnecté » (formulaires de connexion) ; adresse et identifiant affichés ; le mot de passe absent du HTML | — |
| E08-REQ-37, E08-REQ-39 | WebDAV | formulaire avec un faux mot de passe, puis le bon, face à `webdavtest` | 422, cause traduite, aucune ligne `storage_connections`, champ du mot de passe vide ; puis 303 `done=storage_connected`, ligne scellée, état « connecté » | — |
| E08-REQ-39 | causes | `http://`, adresse qui se résout en `10.0.0.5` ou en `100.64.0.1`, stockage coupé, écriture refusée, redirection | `storage_url_insecure`, `storage_address_forbidden`, `storage_unavailable`, `storage_refused`, `storage_test_failed` ; chacune traduite, rien d'enregistré, aucune connexion vers l'adresse interne | 10 tests échoués par heure et par adresse, puis 429 |
| E08-REQ-38 | Nextcloud | adresse du serveur, faux Login Flow ; « Continuer » avant puis après l'approbation | lien de connexion affiché ; avant : « pas encore autorisé » ; après : identifiant testé, scellé, « connecté » ; après 20 min : `storage_login_expired` | jeton de sondage et mot de passe jamais dans la page |
| E08-REQ-40 | reconnexion | Démon appairé en `storage_auth_failed` ; nouveau mot de passe saisi sur le web ; `Sync` du Démon | ligne remplacée, erreur effacée ; le Démon relit l'identifiant au Service et envoie sa Version en attente | — |
| E08-REQ-40 | ancien stockage | Démon qui garde l'ancienne adresse après un changement fait sur le web | validation refusée 409 `storage_changed` ; le Démon relit l'identifiant, renvoie l'archive au nouveau stockage et valide | entrée gardée si la relecture échoue |
| E08-REQ-41 | autre adresse | stockage connecté sans archive chez le joueur ; autre adresse sans puis avec la case de confirmation | sans : 409 et texte « les Versions déjà envoyées restent dans l'ancien stockage », rien d'enregistré ; avec : test, puis remplacé | avec archives : 409 `storage_change_unsupported` traduit, avant tout test |
| E08-REQ-36 | état en erreur | Démon qui reçoit 401 ; élagage qui reçoit 401 | `POST /v1/storage/refusal` marque l'erreur si l'empreinte nomme l'identifiant gardé, sinon rien ; l'élagage marque aussi | empreinte d'un ancien identifiant : rien ne change |
| E08-REQ-42 | langues | panneau et causes en `/en`, `/fr`, `/es` | chaque texte présent ; contrôle du catalogue vert | — |
| INV-20 | secret | journaux JSON du Service, pages, erreurs, après échecs et succès | aucune occurrence du mot de passe ni du jeton de sondage | — |

</intent-contract>

## Code Map

- `internal/server/web/account.go` : `Account`, `accountServer`, `registerAccount`, `withSession(h)`, `done(w, lang, action)`, `accountDone` (liste fermée), `accountPage`, `renderDashboard`, `admitKey` (modèle d'un limiteur par adresse cliente : `clientKey(clientIP(r, s.trustedProxies))`), `logError`. `account_test.go`, `helpers_test.go` et `integration_test.go` : harnais (Postgres embarqué, sessions, jeton anti-falsification).
- `web/landing/templates/account.html`, `web/landing/static/styles.css` : gabarit du tableau de bord ; garder les classes existantes (`card`, `notice notice-error`, `button button-primary|secondary`) et DESIGN.md (un seul bouton principal par panneau).
- `internal/server/web/attempts.go` : `AttemptLimiter` (Admit et Done, horloge injectable).
- `internal/server/api/storage.go` : `handlePutStorage` (validation, scellement, `ErrStorageChangeUnsupported` vaut 409), `storageAAD` (à déplacer), `validStorageUsername`, limites 2048/256/1024 ; `recordPlayerBlob` (validation qui déclare un blob). `api.go` : tables `routes` et `handlers`. `contract_test.go` : chaque route figure au contrat.
- `internal/server/api/prune.go` : `PlayerPruneStore`, `PrunePlayerStorage`, `pruneCode` (401 vaut `storage_auth_failed`).
- `internal/server/store/storage.go` : `StorageConnection`, `PutStorageConnection` (verrou, garde du changement d'adresse) ; `migrations/` : la prochaine est `0013`.
- `internal/server/credentials` : `Sealer.Seal` et `Open`.
- `internal/client/blobtargets/webdav` : `New(Config{URL, Username, Password, HTTPClient})`, `Store.Test(ctx, playerID)`, `Code(err)`, `StartLogin(ctx, hc, server)`, `Login.URL`, `Login.Poll` (une fois ; `got` garde le mot de passe pour réessayer ; non sûr entre goroutines), `NewGuardedHTTPClient(GuardOptions{Resolver, AllowLoopback, TLSConfig})`. `webdavtest` : `New(t)`, `SetPassword`, `Down` et `Up`, `LoginFlow(user, pass)`, `ApproveLogin`, `Client()` (sa configuration TLS).
- `internal/client/daemon/sync.go` `send` (l. ~1241) : `putPlayerBlob`, puis `Commit` avec `Blob`. `storage.go` : `storageFailed` (passage à `storage_auth_failed`), `refreshStorage`, `adoptStorage`, `credentialState`. `internal/client/service/storage.go` : `PutStorage` et `GetStorage` (modèle).
- `cmd/syncsave-server/main.go` : `web.New` (l. ~233) est construit avant `sealer` (l. ~244) ; réordonner.
- `internal/e2e/accountweb_test.go`, `storage_test.go`, `storage_review_test.go` : Service réel, Démons simulés, ouverture d'une session web par lien.
- `contracts/openapi/syncsave-v1.yaml` ; `apps/desktop` (`npm run generate`).

## Tasks & Acceptance

**Execution:**
- [x] `internal/server/credentials/storage.go` (nouveau) -- `StorageAAD(player, kind, url, username)` (déplacé de `api`) et `CheckStorageCredential(rawURL, username, password) (url string, err error)` : erreurs sentinelles pour une adresse non https (http compris), une adresse invalide ou trop longue, des champs hors limites ; `api.handlePutStorage` s'en sert, avec des réponses inchangées -- règle unique du Service.
- [x] `internal/protocol/storage.go` -- code `storage_changed` ; `CommitBlob.StorageURL` et `StorageUsername` (`omitempty`, en fin) ; `StorageRefusalRequest{credential_digest}` ; `StorageCredentialDigest(kind, url, username, password) string` (SHA-256 hexadécimal de `kind|url|username|password`) -- protocole partagé.
- [x] `internal/server/store/migrations/0013_storage_error.sql` -- `storage_connections.error_code text NULL CHECK (error_code IN ('storage_auth_failed'))`, `error_at timestamptz NULL` ; migration additive -- E08-REQ-36.
- [x] `internal/server/store/storage.go` (+ test) -- `StorageConnection` lit `ErrorCode` et `ErrorAt` ; `PutStorageConnection` les efface ; `MarkStorageError(ctx, player, code string, sealed []byte) (bool, error)` met à jour `WHERE player_id = $1 AND password_sealed = $2` (le marquage ne vise que l'identifiant observé) ; `StorageArchivesKept(ctx, player) (bool, error)` -- E08-REQ-36, E08-REQ-41.
- [x] `internal/server/api/storage.go`, `api.go`, `handlers.go` (+ `storage_test.go`) -- `POST /v1/storage/refusal` (jeton d'Appareil) : ouvre l'identifiant gardé, compare l'empreinte en temps constant, marque si elle correspond, et répond 204 dans les deux cas ; 404 `storage_not_connected`, 503 sans clé. `recordPlayerBlob` et `handleCommit` : un `Blob` qui porte `storage_url` ou `storage_username` différents de la ligne gardée donne 409 `storage_changed`, sans rien enregistrer ; un `Blob` sans ces champs (ancien Démon) est accepté comme avant -- E08-REQ-36, E08-REQ-40.
- [x] `internal/server/api/prune.go` (+ test) -- `PlayerPruneStore` gagne `MarkStorageError` ; un passage qui reçoit `storage_auth_failed` pour un Joueur marque son erreur, une fois par passage -- E08-REQ-36.
- [x] `internal/server/web/storage.go` (nouveau), `account.go`, `server.go` (+ `storage_test.go`) -- `Account.Storage *AccountStorage{Store, Sealer, HTTPClient, Attempts}`, routes et flux des Design Notes, attente du Login Flow en mémoire, notices `done=storage_connected` -- E08-REQ-36 à E08-REQ-39, E08-REQ-41.
- [x] `web/landing/templates/account.html`, `styles.css` -- panneau Stockage : état, adresse, identifiant ; formulaires Nextcloud et WebDAV (le champ du mot de passe est toujours vide, `autocomplete="off"`) ; case de confirmation quand un stockage est connecté ; cartes Google Drive et Dropbox non sélectionnables avec `storage.later` ; lien du Login Flow (`rel="noopener noreferrer"`) et bouton « Continuer » -- E08-REQ-36.
- [x] `i18n/{en,fr,es}/account.json` -- `failure.storage` (texte d'EXPERIENCE.md) et les clés `account.storage_*` du panneau et des causes ; `storage.later` est repris de `desktop.json`, sans doublon -- E08-REQ-42.
- [x] `cmd/syncsave-server/main.go` -- `sealer` construit avant `web.New` ; `Storage: &web.AccountStorage{Store: st, Sealer: sealer}` quand `st` existe -- câblage.
- [x] `internal/client/service/storage.go`, `internal/client/daemon/sync.go`, `storage.go` (+ tests) -- `ReportStorageRefusal(ctx, digest)`. La validation déclare `storage_url` et `storage_username`. Sur 409 `storage_changed`, le Démon fait `adoptStorage`, rouvre l'archive, l'écrit au nouveau stockage et valide une seule fois de plus ; si cela échoue, l'entrée reste en file. Au passage à `storage_auth_failed` dans `send`, il signale le refus au mieux, sans bloquer, une fois par passage -- E08-REQ-36, E08-REQ-40.
- [x] `contracts/openapi/syncsave-v1.yaml` ; `apps/desktop` (`npm ci` si besoin, puis `npm run generate`) -- route `POST /v1/storage/refusal`, champs de `CommitBlob`, code `storage_changed` -- AD-23.
- [x] `internal/e2e/storage_web_test.go` (nouveau) -- avec le Service réel, `webdavtest` et une session web ouverte par lien : connexion WebDAV ratée puis réussie, reprise par un Démon appairé ; Démon en `storage_auth_failed`, reconnexion sur le web, `Sync` qui envoie la Version en attente ; changement d'adresse sans archive, puis Démon qui garde l'ancienne adresse et reçoit `storage_changed` ; Nextcloud ; mot de passe absent des pages et des journaux -- Verify de la story.

**Acceptance Criteria:**
- E08-REQ-39, INV-9: IF le test du stockage échoue, THEN the account space shall show the translated cause and leave `storage_connections` unchanged.
- E08-REQ-40: WHEN a paired Daemon in `storage_auth_failed` runs `Sync` after a web reconnection, the system shall commit its pending Version with the new credential, without any input on the Device.
- E08-REQ-41: IF the reconnection names another address without the confirmation box, THEN the system shall refuse it and say that the Versions already sent stay in the former storage.
- INV-20: The system shall not show the application password or the poll token in any rendered page, log or error captured by the tests.

## Implementation Notes

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Revue rapide (6 constats, tous patch, tous intégrés)

1. `storage_changed` absent de `transientCauses` et du contrat local : ajouté (nouvelle tentative, message de la Binding, contrat local documenté, client de bureau régénéré).
2. Identifiant Nextcloud approuvé perdu quand la connexion qui suit est refusée (429, confirmation, panne passagère) : gardé en mémoire avec la demande en attente (20 min au plus).
3. Retour de `putLogin` ignoré : 503 `account.storage_login_busy` quand la table est pleine.
4. Test des adresses internes sans preuve d'aucune connexion : compteurs ajoutés.
5. `failure.storage` affiché deux fois : alerte en double retirée.
6. Contrôle `storage_changed` avant le refus de licence : il passe après, comme l'enregistrement de l'archive.

## Design Notes

**Routes web** (`withSession`, POST seulement) :
- `/{lang}/account/storage/webdav` : champs `url`, `username`, `password`, `confirm_other`.
- `/{lang}/account/storage/nextcloud` : champs `server_url`, `confirm_other`.
- `/{lang}/account/storage/nextcloud/continue` et `/{lang}/account/storage/nextcloud/cancel`.

Une réussite répond 303 `done=storage_connected`. Un refus rend le tableau de bord avec `StorageErrorKey`, l'adresse et l'identifiant saisis, jamais le mot de passe.

**Flux de connexion commun** (`connect(ctx, sess, url, user, pass, confirm)`) :
1. `Sealer` nil, ou pas de magasin : 503 `account.storage_unavailable_here`.
2. Limiteur `Attempts` par adresse cliente : une adresse bloquée est refusée avant toute requête (429).
3. `CheckStorageCredential`.
4. Lecture de la ligne gardée. Une autre adresse ou un autre identifiant : `StorageArchivesKept` vrai donne 409 `account.storage_change_unsupported` ; sans `confirm_other`, 409 `account.storage_confirm_required`.
5. `webdav.New(...).Test(ctx, player)` sous `context.WithTimeout` de 60 s. Un échec compte au limiteur ; la cause vient de `webdav.Code`.
6. `Seal(pass, StorageAAD)`, puis `PutStorageConnection`. `ErrStorageChangeUnsupported` donne de nouveau 409.

**Causes et statuts** (code, clé, statut) :
- `storage_auth_failed` → `failure.storage`, 422 ;
- `storage_unavailable` → `account.storage_unreachable`, 422 ;
- `storage_refused` → `account.storage_write_refused`, 422 ;
- `storage_test_failed` → `account.storage_test_failed`, 422 ;
- `storage_url_insecure` → `account.storage_not_https`, 422 ;
- `storage_url_invalid` → `account.storage_url_invalid`, 422 ;
- `storage_address_forbidden` → `account.storage_address_forbidden`, 422 ;
- champs hors limites → `account.storage_fields_invalid`, 400 ;
- `storage_login_expired` → `account.storage_login_expired`, 410 ;
- aucun Login Flow en cours → `account.storage_login_none`, 409 ;
- trop de tests échoués → `account.storage_limit`, 429.

**Login Flow v2.**
- `StartLogin` passe par le client gardé. L'attente est gardée dans `accountServer.logins`, une table à verrou indexée par l'id de la session web : `{login, started, confirm}`. Elle compte 1000 entrées au plus ; au-delà, les entrées expirées sont purgées, et s'il n'y a pas de place la réponse est 503.
- « Continuer » retire l'entrée de la table avant `Poll` : deux clics ne sondent pas en même temps. L'entrée est remise si l'approbation n'est pas venue, ou si l'erreur enveloppe `ErrUnavailable`.
- Une approbation reçue suit le flux commun, avec `confirm` gardé au départ.
- 20 minutes après `started`, l'entrée vaut `storage_login_expired`. L'horloge est `now func() time.Time` du Service, injectable dans les tests.
- La page montre `Login.URL`, jamais le jeton de sondage.

**Tableau de bord.** `StorageConnection` donne l'état : `ErrStorageNotConnected` vaut « déconnecté », `ErrorCode` non vide vaut « en erreur », sinon « connecté ». Le formulaire de reconnexion est prérempli avec l'adresse et l'identifiant.

**État en erreur.**
- `[HYPOTHÈSE : le Service ne connaît une erreur du stockage que si un Démon la lui signale (401 reçu à l'envoi) ou si son élagage reçoit un 401 ; une panne passagère n'est pas affichée ; une reconnexion réussie efface l'erreur.]`
- L'empreinte de `POST /v1/storage/refusal` nomme l'identifiant refusé : un signalement en retard sur une reconnexion ne marque pas l'identifiant neuf.

**Ancien stockage.** `storage_changed` empêche qu'un Démon qui garde l'ancienne adresse range une archive là où les autres ne la trouveraient pas. `[HYPOTHÈSE : seules la validation et ses champs sont contrôlés ; une course entre une validation et un changement d'adresse reste possible, comme en 8.1.]`

**Hypothèses à soumettre.**
- `[HYPOTHÈSE : changer d'adresse est permis sur le web avec la case de confirmation seulement si aucune archive n'est gardée dans le stockage connecté ; sinon refusé, comme le décide la revue de suivi de la 8.1. L'hypothèse de la story, « permise après confirmation », est restreinte d'autant.]`
- `[HYPOTHÈSE : 10 tests de connexion échoués par heure et par adresse cliente, puis 1 h de blocage, contre l'usage du Service pour sonder des adresses ou deviner des mots de passe.]`
- `[HYPOTHÈSE : le Login Flow sur le web n'a pas de sondage automatique, faute de script : le joueur clique sur « Continuer » après l'approbation.]`
- `[HYPOTHÈSE : textes du panneau écrits par le builder, dans le registre de l'UX, en attendant Sally.]`

**Duplication.** La validation de l'identifiant est rassemblée dans `credentials` et sert à `/v1` et au web. Le scellement reste appelé à deux endroits, trois lignes chacun.

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` plus les nouveaux fichiers -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic
- `go mod tidy -diff` -- expected: aucun écart
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `npm run generate` puis `git status apps/desktop` dans `apps/desktop` -- expected: client régénéré et commité
- CI GitHub (`go test -count=1 ./...`, job `desktop`, contrôle i18n) -- expected: vert ; jamais sur ce poste

**Manual checks (if no CLI):**
- Relire chaque test : horloge simulée, aucun `time.Sleep`, mot de passe cherché dans les pages et journaux capturés, chaque ligne de la matrice couverte.
- Relire le gabarit : aucun `<script>`, aucun texte hors catalogue, aucun `value=` sur le champ du mot de passe.

## Auto Run Result

Status: built

- Livré : panneau Stockage de l'espace compte web (WebDAV, Nextcloud par Login Flow v2 mené par le Service, test réel avant enregistrement, identifiant chiffré, état en erreur), migration 0013 `storage_error.sql`, `POST /v1/storage/refusal`, `storage_changed` à la validation d'une archive écrite dans un stockage qui n'est plus le bon.
- Vérifications après correctifs : gofmt vide, go vet (linux et windows), go mod tidy -diff, CGO_ENABLED=0 go build, `npm run generate`. Tests en CI seulement (règle Defender).
- followup_review_recommended: true

## Revue de suivi (2026-12-11)

Revue critique, sécurité d'abord, du code fusionné (`4f0abdf`). Aucun test n'a pu tourner sur ce poste (règle Defender) : `gofmt`, `go vet` (Linux et Windows), `go mod tidy -diff` et `CGO_ENABLED=0 go build ./...` passent ; les tests ajoutés tourneront dans la CI.

**Points vérifiés sans défaut.**
- SSRF : chaque requête du Service vers l'adresse saisie passe par `webdav.NewGuardedHTTPClient` (test WebDAV, `StartLogin`, URL de sondage, lecture OCS sur le `server` renvoyé par Nextcloud). La résolution se fait à la connexion, qui vise l'adresse résolue sans seconde résolution (DNS rebinding), sans proxy ni redirection suivie. Le `server` renvoyé par Nextcloud repasse par `CheckStorageCredential` (https seulement) avant le test.
- CSRF : les quatre routes POST du panneau passent par `withSession` (jeton de la session 7.3). `confirm_other` ne contourne pas la règle des archives : `connectStorage` la vérifie avant la case, et `PutStorageConnection` la revérifie sous verrou.
- `POST /v1/storage/refusal` : limité au Joueur de l'Appareil, comparaison en temps constant, 204 dans les deux cas, marquage du seul identifiant scellé observé (un signalement en retard ne marque pas l'identifiant neuf).
- `storage_changed` : refus de licence avant ; un seul nouvel essai côté Démon, puis entrée gardée en file (INV-3).
- Le champ du mot de passe est toujours rendu vide ; les journaux ne portent que le code de la cause.

**Constats corrigés.**
1. Moyen (INV-20). Un Login Flow expiré, et le mot de passe d'application qu'un Login approuvé garde, restaient en mémoire sans limite tant que la table n'était pas pleine ; le lien expiré restait affiché. Correction dans `internal/server/web/storage.go` : purge des entrées expirées à chaque usage de la table ; minuteur qui oublie chaque Login 20 min après son départ, même si personne ne revient (un numéro par Login : le minuteur d'un ancien Login ne touche pas le suivant de la même session) ; entrée expirée jamais remise ; lien masqué une fois expiré ; identifiant retiré de l'entrée à l'annulation, à l'expiration et à la purge. Test : `TestStorageLoginsDoNotOutliveTheirTTL`.
2. Moyen (INV-20). La déconnexion de la session web laissait son Login Flow en mémoire. Correction : `handleAccountLogout` l'oublie (`internal/server/web/account.go`). Test : `TestStorageLogoutForgetsLogin`.
3. Moyen (INV-8). Course entre le contrôle `storage_changed` et l'enregistrement de l'archive : un changement d'adresse fait sur le web entre les deux (permis, aucune archive n'étant encore gardée) laissait déclarer l'archive dans l'ancien stockage, où les autres Appareils ne la trouvent plus. Correction : `RecordBlob` reçoit l'adresse et l'identifiant déclarés et les compare à la ligne du stockage verrouillée `FOR SHARE`, dans la transaction de l'insertion. Un changement passe soit avant (409 `storage_changed`, rien d'enregistré), soit après (il voit l'archive et répond `storage_change_unsupported`) (`internal/server/store/sync.go`, `internal/server/api/storage.go`). Tests : `TestRecordBlobChecksStorage`, `TestRecordBlobWaitsForAChangeOfStorage`, `TestAPICommitStorageChangedWhileRecording`. L'hypothèse de la story sur cette course est levée pour les Démons qui nomment leur stockage.

**Restes (gravité faible, non corrigés).**
- Le sondage de « Continuer » ne passe pas par le limiteur : un serveur Nextcloud choisi par le joueur peut faire envoyer au Service un POST vers une adresse publique à chaque clic (les adresses internes restent refusées par la garde).
- `protocol.ValidateStorageURL` accepte `http://` vers le bouclage pour le lien, l'URL de sondage et le `server` du Login Flow. La garde refuse le bouclage en production ; exiger https explicitement serait une défense de plus.
- Une annulation pendant un « Continuer » en cours est perdue : le « Continuer » remet le Login, oublié au plus tard à 20 min.
- Les chaînes Go ne s'effacent pas : le mot de passe n'est plus référencé, sans garantie d'écrasement en mémoire.
- Un ancien Démon qui ne nomme pas son stockage garde la course de la 8.1.
- L'empreinte du signalement est un SHA-256 sans sel : sans enjeu, tout Appareil du Joueur lit déjà l'identifiant en clair par `GET /v1/storage`.

**Hypothèses.**
- `[HYPOTHÈSE : le minuteur qui oublie un Login Flow suit l'horloge réelle du Service, l'expiration vue par le joueur suit l'horloge injectable ; les deux valent 20 min en production.]`
- `[HYPOTHÈSE : la fermeture de la session web oublie son Login Flow, approuvé ou non ; le joueur le relance depuis une nouvelle session.]`

Contrats et i18n inchangés (aucun nouveau code, aucun nouveau texte) ; client de bureau non régénéré.
