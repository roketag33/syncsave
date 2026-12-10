---
title: "4.5 — Un joueur installe l'application et réussit sa première synchro en moins de 10 minutes"
type: feature
ticket: '5'
created: '2026-12-10'
status: built
baseline_revision: '6321b9f5b7ece62739a9dad2c39ac921268f161f'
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
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-un-joueur-installe-l-application-et-reussit-sa-premiere-sync.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E04-REQ-54, E04-REQ-55, E04-REQ-56, E04-REQ-57, E04-REQ-58, E04-REQ-59, E04-REQ-60, E04-REQ-61, E04-REQ-62, E04-REQ-63, E04-REQ-64, E04-REQ-65, E04-REQ-66, E04-REQ-67, E04-REQ-68, E04-REQ-69, E04-REQ-70, E04-REQ-71, E04-REQ-72, E04-REQ-73, E04-REQ-74, E04-REQ-75, E04-REQ-76, E04-REQ-77, E04-REQ-78, E04-REQ-79, E04-REQ-80, E04-REQ-81, E04-REQ-82, E04-REQ-83 ; OKR-5 ; INV-13, INV-14, INV-16, INV-17, INV-19, INV-20

**Problem:** L'application de bureau n'a aucune mise en route : un Démon sans compte montre directement la fenêtre des jeux, rien ne crée le compte, ne choisit le stockage, ne lance la détection ni le premier envoi, et il n'y a pas d'onglet Appareils. Le Démon mesure déjà la première synchro (6.1) mais n'a ni accord de rapports ni envoi de la mesure.

**Approach:** Ajouter au Démon un petit état de mise en route (`/v1/setup*` : accord des rapports, stockage choisi et testé, premier lancement signalé, fin de mise en route ; adresse du Service par défaut), l'envoi anonyme de l'événement `first_sync` au relais `/v1/telemetry` après accord seulement, puis dans l'application un parcours en 4 étapes (Compte, Stockage, Détection, Premier envoi) qui réutilise les opérations 7.1, 3.3/3.4, 4.2 existantes, un sélecteur de dossier natif, et un onglet Appareils.

## Boundaries & Constraints

**Always:**
- INV-13 : tout texte de l'interface passe par `i18n/` en en/fr/es (un fichier par clé dans tout le catalogue ; contrôle `go test ./i18n/` en CI).
- INV-14 : aucun `input` où taper un chemin dans tout l'arbre de l'interface ; le dossier vient du sélecteur natif, la disposition est vérifiée par le Démon (`POST /v1/links`).
- INV-16 : la durée de la première synchro est en millisecondes entières sur l'horloge monotone du Démon (mécanisme 6.1 existant, `measureFirstSync`) ; la dernière activité d'un Appareil est `last_seen_at` du Service ; aucune heure murale dans l'événement.
- INV-17 : le premier rapprochement ne remplace jamais : un contenu différent sans base commune devient un Conflit (moteur existant) présenté par les cartes de 4.2 avant `first_sync.done`.
- INV-19 : case des rapports non cochée par défaut ; sans accord enregistré dans `state.json`, le Démon n'émet aucune requête vers `/v1/telemetry`. L'événement est anonyme : sans jeton d'Appareil, sans chemin, sans nom de jeu, sans date.
- INV-20 : ni mot de passe ni e-mail pour le compte ; aucun champ `type=password` ni `type=email` sur le chemin du Service.
- INV-3/4/5 : la mise en route n'écrit aucune Sauvegarde elle-même ; elle n'appelle que `POST /v1/sync` et les choix explicites de 4.2.
- AD-03 : chaque nouvelle opération de l'API locale figure dans `contracts/localapi/localapi-v1.yaml` et existe en sous-commande `syncsave setup …`.

**Never:**
- Clé de licence à l'accueil ou dans les réglages (4.6) ; formulaire de connexion WebDAV/Nextcloud (E08, 4.6) ; option hébergée (E09) ; relais `/v1/telemetry` côté Service (2.4) — aucune route Service ajoutée.
- Changer la création de compte et l'appairage du Service (7.1), la détection et « jeu à confirmer » (3.3, 3.4), les cartes de conflit (4.2) ; retirer `syncsave enroll`.
- Joindre GlitchTip, envoyer le jeton d'Appareil avec un rapport, journaliser un chemin ou un jeton.
- Ajouter une migration SQL (aucune n'est nécessaire ; si elle l'était : 0014).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-54, E04-REQ-55, E04-REQ-59 | premier lancement | `GET /v1/setup` → `enrolled:false` | accueil seul : `account.start`, `account.join`, langue, Quitter si offert ; ni onglets ni « Synchroniser » ; aucun champ mot de passe/e-mail | Démon injoignable → écran arrêté existant |
| E04-REQ-56 | `account.start` | clic | `POST /v1/account` avec corps `{}` ; le Démon prend son adresse de Service par défaut ; étape 2 affichée | `invalid_server_url` (aucune adresse par défaut), `service_unreachable` → message, accueil gardé |
| E04-REQ-57, E04-REQ-58 | `account.join` | `POST /v1/join {}` puis `GET /v1/join` chaque seconde | code `XXXX-XXXX` + compte à rebours (décompté localement depuis `expires_in_ms`) ; nouveau code affiché seul quand il change ; `linked` → étape Détection (Stockage sauté) | « Annuler » → `DELETE /v1/join`, accueil reproposé, aucun compte local |
| E04-REQ-60, E04-REQ-61, E04-REQ-62, INV-19 | case des rapports | case décochée par défaut, puis cochée | cochée → `POST /v1/setup/consent {consent:true}` ; relu par `GET /v1/setup` | sans accord : zéro requête `/v1/telemetry` |
| E04-REQ-63 | chaque étape | — | « Étape n sur 4 » : 1 Compte, 2 Stockage, 3 Détection, 4 Premier envoi (3 reste 3 si Stockage sauté) | — |
| E04-REQ-64, E04-REQ-65 | Démon qui déclare `["service"]` | `GET /v1/setup` | carte du Service sélectionnable ; Google Drive et Dropbox visibles, `disabled`, `storage.later` ; « Votre stockage » (WebDAV) inactive tant que non déclarée | — |
| E04-REQ-66 | Appareil qui a rejoint | `storage_needed:false` | étape Stockage sautée | — |
| E04-REQ-67 | test du stockage en échec | `POST /v1/setup/storage {kind:"service"}` → 503/502 | cause traduite affichée ; étape Stockage gardée | `storage_not_offered` (400) si le type n'est pas déclaré |
| E04-REQ-68, E04-REQ-69, E04-REQ-70 | dossiers simulés Eden/Lichii | `POST /v1/scan`, `GET /v1/games` | émulateurs listés un à un ; `detection.never` ; `detection.found` + nombre de jeux à confirmer | erreur de scan → message, « Réessayer » |
| E04-REQ-71, E04-REQ-72, E04-REQ-73, INV-14 | aucun émulateur | scan vide → choix de l'émulateur (liste `GET /v1/catalog`) puis sélecteur natif | `POST /v1/links {adapter,path}` avec le dossier du sélecteur ; résultat du scan affiché | sélecteur annulé → rien ; `invalid_path` → message |
| E04-REQ-74, OKR-5, INV-16 | première synchro 4 min après le premier lancement (horloge simulée) | `POST /v1/setup/launch` puis sync qui atteint le Service | `first_sync_duration_ms = 240000` dans `state.json` et `GET /v1/setup` | horloge illisible → non mesuré |
| E04-REQ-75 | redémarrage pendant la mesure | boot id changé | `first_sync_interrupted:true`, jamais complété | — |
| E04-REQ-76, INV-19 | accord donné, relais simulé | sync après mesure | un `POST /v1/telemetry` anonyme conforme à `events.schema.json`, puis plus jamais (marqué envoyé) ; relais 404 → mesure gardée, non marquée, aucun état d'échec ni Problème, nouvel essai au prochain processus | erreur réseau → idem 404 |
| E04-REQ-77 | Sauvegarde à confirmer | jeu `to_confirm` | « Oui » (`POST /v1/games/confirm {system,ref}`), « Choisir un autre jeu » (nom saisi → `confirmGame` avec `name`), « Ignorer » (`POST /v1/games/ignore`) ; TitleID inconnu → `catalog.unknown_title` avec le TitleID, sans « Oui » | erreur → message sur la ligne |
| E04-REQ-78, INV-17 | Version du compte différente, sans base | après `POST /v1/sync`, `GET /v1/conflicts` non vide | cartes de conflit (ConflictList/ConflictDialog de 4.2) avant `first_sync.done` ; aucun remplacement | « Plus tard » laisse le Conflit ouvert et permet de finir |
| E04-REQ-79, E04-REQ-80 | « Continuer » après la détection | `POST /v1/sync` | progression par jeu puis `first_sync.done` avec le nombre ; « Ajouter un autre appareil » + `account.trial_hint` si `licence.licence_state == "trial"` | échec de sync → cause, « Réessayer » |
| E04-REQ-81, E04-REQ-82, E04-REQ-83 | onglet Appareils | `GET /v1/devices` | nom, type traduit, dernière activité (heure du Service), état ; renommer ; retirer avec « aucune sauvegarde supprimée » (+ `storage_notice` s'il existe) ; code saisi → `POST /v1/approvals` | codes `pairing_code_*`, `current_device` traduits |

</intent-contract>

## Code Map

- `internal/client/state/state.go` -- `State` : ajouter `ReportsConsent bool`, `SetupPending bool`, `StorageChosen bool`, `FirstSyncReported bool` (json omitempty) ; garder `FirstLaunch`/`FirstSyncDurationMS`/`FirstSyncInterrupted` (corriger leur commentaire « never sent » : envoyé seulement avec accord).
- `internal/client/daemon/firstsync.go` -- `MarkFirstLaunch` (réutiliser tel quel), `measureFirstSync` (appelé `sync.go:~403` quand `o.fresh`) ; y brancher l'envoi de télémétrie après la mesure.
- `internal/client/daemon/account.go` -- `CreateAccount` (`:316`), `StartJoin` (`:394`), linked (`:477`) : adresse vide → `Config.DefaultServerURL` ; poser `SetupPending=true` à la création (et `StorageChosen=false`) et au lien par code (`StorageChosen=true` : stockage du compte repris).
- `internal/client/daemon/daemon.go` -- `Config` (`:243`) : ajouter `DefaultServerURL string` ; `opErr`/codes : ajouter `CodeStorageNotOffered = "storage_not_offered"`.
- `cmd/syncsave/main.go` -- `opsConfig` (`:383`) : `DefaultServerURL` = `Getenv("SYNCSAVE_SERVER_URL")` sinon `buildinfo.ServiceURL` ; dispatch (`:199+`) : ajouter `case "setup"`.
- `internal/buildinfo/` -- ajouter `var ServiceURL = ""` (posée par `-ldflags -X` à l'empaquetage).
- `internal/client/service/` -- client du Service : ajouter l'envoi anonyme `POST /v1/telemetry` (sans en-tête Authorization).
- `internal/client/localapi/localapi.go` -- routes (`:235-278`) : ajouter `/v1/setup` (GET), `/v1/setup/consent`, `/v1/setup/storage`, `/v1/setup/launch`, `/v1/setup/done` (POST) ; suivre le patron de `storage.go`/`games.go` et leurs tests.
- `contracts/localapi/localapi-v1.yaml` -- nouvelles opérations `setup`, `setReportsConsent`, `chooseStorage`, `markFirstLaunch`, `finishSetup` + schémas `SetupState`, `ConsentRequest`, `ChooseStorageRequest` ; `AccountRequest.server_url` devient facultatif (vide = adresse par défaut du Démon) ; nouveau code `storage_not_offered` dans la description.
- `contracts/telemetry/events.schema.json` -- à créer (JSON Schema, regex RE2) : événement `first_sync`.
- `apps/desktop/src/App.tsx` -- point de bascule : mise en route tant que `!enrolled || setup_pending` ; onglet Appareils à côté de Jeux ; langue en état local (sélecteur sur l'accueil, stockée par `storageKey`).
- `apps/desktop/src/api/transport.ts` -- `Transport.pickFolder(): Promise<string | null>` ; Tauri : `invoke('pick_folder')` ; navigateur : `POST /native/pick-folder`.
- `apps/desktop/dev/localapi-proxy.ts` -- route `/native/pick-folder` qui répond `{path}` depuis `SYNCSAVE_E2E_PICK_FOLDER` (sélecteur simulé), `{path:null}` sinon.
- `apps/desktop/src-tauri/src/lib.rs`, `Cargo.toml` -- commande `pick_folder` (sélecteur natif `rfd`, `AsyncFileDialog::pick_folder`), sans permission ajoutée ; aucune autre capacité.
- `apps/desktop/src/i18n/index.ts` -- partager aussi `account.start`/`account.join` (console.json), `catalog.*` (catalog.json), `account.no_password` (account.json), comme `conflict.*` de landing.json.
- `apps/desktop/src/test/fixtures.ts` -- `FakeTransport` : réponses des nouvelles routes ; par défaut `setup` = relié, rien en attente, pour ne pas changer les tests existants.
- `apps/desktop/src/components/ConflictList.tsx`, `ConflictDialog.tsx` -- à réutiliser tels quels pour l'étape de rapprochement.
- `apps/desktop/e2e/harness.ts`, `desktop.spec.ts` -- patron du test de bout en bout (Service réel, Démon réel, Vite + proxy).

## Tasks & Acceptance

**Execution:**
- [x] `internal/buildinfo/buildinfo.go`, `internal/client/daemon/daemon.go`, `cmd/syncsave/main.go` -- adresse du Service par défaut (`SYNCSAVE_SERVER_URL`, puis `buildinfo.ServiceURL`) -- REQ-56 sans saisie.
- [x] `internal/client/state/state.go` -- champs de mise en route et d'envoi -- état durable du parcours.
- [x] `internal/client/daemon/setup.go` (+ `setup_test.go`) -- `SetupState`, `Setup`, `SetReportsConsent`, `ChooseStorage` (seul `service` déclaré ; test = un appel authentifié au Service, ex. `GET /v1/device` ; échec → erreur du Service telle quelle, rien d'enregistré), `MarkFirstLaunch` exposé, `FinishSetup` ; `first_sync_done` = mesure présente, interrompue, ou une synchro a atteint le Service -- REQ-61/64/66/67/74.
- [x] `internal/client/daemon/account.go` -- adresse par défaut et `SetupPending`/`StorageChosen` -- REQ-56/66.
- [x] `internal/client/daemon/telemetry.go` (+ test avec `httptest` qui compte les requêtes) et `internal/client/service/` -- envoi `first_sync` après mesure, seulement avec accord, une fois ; 404/erreur réseau → gardé, retenté au prochain processus, jamais d'état `failed` -- REQ-62/76.
- [x] `internal/client/daemon/muos_test.go` ou `firstsync_test.go` -- cas 240 000 ms et interrompu via `/v1/setup/launch` -- REQ-74/75.
- [x] `internal/client/localapi/setup.go` (+ test), `localapi.go` -- cinq routes -- AD-03.
- [x] `cmd/syncsave/setup.go` (+ test), `main.go` (usage) -- `syncsave setup [status|consent on|off|storage <kind>|launch|done]`, sortie sans jeton ni chemin -- AD-03.
- [x] `contracts/localapi/localapi-v1.yaml`, `contracts/telemetry/events.schema.json` -- opérations, schémas, événement ; un test Go qui valide un événement produit par le Démon contre le schéma (via `santhosh-tekuri/jsonschema` comme les autres contrats).
- [x] `apps/desktop` : `npm run generate` -- client et `src-tauri/local-api-routes.json` régénérés et commités.
- [x] `apps/desktop/src-tauri/Cargo.toml`, `src/lib.rs` -- commande `pick_folder` -- REQ-72.
- [x] `apps/desktop/src/api/transport.ts`, `dev/localapi-proxy.ts` (+ tests) -- `pickFolder` et `/native/pick-folder` -- REQ-72.
- [x] `apps/desktop/src/components/Onboarding.tsx` (et sous-composants : `WelcomeStep`, `StorageStep`, `DetectionStep`, `FirstSyncStep`) -- le parcours en 4 étapes -- REQ-54 à 80.
- [x] `apps/desktop/src/components/DevicesView.tsx` -- onglet Appareils -- REQ-81/82/83.
- [x] `apps/desktop/src/App.tsx`, `src/i18n/index.ts`, `src/test/fixtures.ts` -- bascule, onglet, langue, partage des clés, faux transport.
- [x] `i18n/{en,fr,es}/desktop.json` -- nouvelles clés (`account.trial_hint`, `storage.later`, `detection.never`, `detection.found`, `first_sync.done`, `desktop.setup.*`, `desktop.devices.*`) ; aucune clé redéfinie ailleurs -- INV-13.
- [x] `apps/desktop/src/onboarding.test.tsx`, `src/devices.test.tsx` -- tests de composant de chaque ligne de la matrice côté interface, dont la recherche de tout `input` de chemin/mot de passe/e-mail dans l'arbre.
- [x] `apps/desktop/e2e/onboarding.spec.ts` (+ `harness.ts`) -- Démon neuf (`SYNCSAVE_SERVER_URL` vers le Service de test, `HOME`/`APPDATA` vers des dossiers Eden synthétiques), accueil → `first_sync.done` sans champ de chemin ni mot de passe ; second Démon qui rejoint par un code saisi dans l'onglet Appareils.

**Acceptance Criteria:**
- OKR-5: WHEN la première synchro atteint le Service après `POST /v1/setup/launch`, the Daemon shall exposer `first_sync_duration_ms` dans `GET /v1/setup`, mesurée en horloge monotone.
- INV-19: WHILE `reports_consent` est faux, the Daemon shall n'émettre aucune requête vers `/v1/telemetry`, quel que soit l'état de la mesure.
- E04-REQ-55: WHILE l'Appareil n'est pas relié ou que `setup_pending` est vrai, the application shall n'afficher que la mise en route, la langue et Quitter.
- AD-03: WHEN une opération `/v1/setup*` est appelée en sous-commande sans Démon, the CLI shall produire le même effet sur `state.json` que l'API locale.
- E04-REQ-80: WHEN le joueur choisit « Ajouter un autre appareil » ou « Voir mes jeux » sur `first_sync.done`, the application shall appeler `POST /v1/setup/done` puis ouvrir l'onglet Appareils ou Jeux.

## Implementation Notes

- Démon : `setup.go` (`SetupExecutor`, `SetupState`), `telemetry.go` (événement `first_sync`, envoyé après `measureFirstSync` dans `sync.go`), `service.SendTelemetry` (client anonyme), relais simulé dans `servicetest/telemetry.go` (404 par défaut, `AcceptTelemetry`). `ChooseStorage` teste par `GET /v1/device`.
- API locale : cinq routes `/v1/setup*` ; un exécuteur sans elles répond 404 `not_found`. CLI : `syncsave setup [status|consent on|off|storage <kind>|launch|done]`.
- Interface : `App` devient la bascule (lecture de `GET /v1/setup`, puis `Onboarding` ou la fenêtre principale) ; `Onboarding.tsx` porte les quatre étapes, `DevicesView.tsx` l'onglet Appareils. Les deux tests d'ordre des appels (conflits, lancement) ignorent désormais `/v1/setup`.
- `[HYPOTHÈSE : la liste « Quel émulateur ? » du lien manuel vient du catalogue embarqué (catalog/v0/catalog.json, importé à la construction) complété par les new_emulators de GET /v1/catalog, ce dernier ne listant pas tous les Adaptateurs]`.
- `[HYPOTHÈSE : le texte storage_notice renvoyé par le Démon (anglais) n'est pas affiché tel quel ; l'onglet Appareils affiche à sa place la clé traduite desktop.devices.storage_notice]`.
- `[HYPOTHÈSE : l'envoi de l'événement est borné à 5 s ; un Démon arrêté pendant la mise en route affiche aussitôt l'écran « synchro arrêtée », puis reprend la mise en route une fois relancé ; un Démon qui ne répond pas au premier affichage ouvre la fenêtre principale et la mise en route s'ouvre dès qu'il répond]`.
- `[HYPOTHÈSE : l'utilisateur doit poser dans le dépôt GitHub la variable SYNCSAVE_SERVICE_URL (adresse publique du Service sur roketlab) ; la CI l'injecte par ldflag dans buildinfo.ServiceURL des Démons de bureau Linux et Windows ; sans elle, une version installée répond invalid_server_url à la création du compte]`.
- Revue de suivi : le succès du premier envoi n'est affiché que si GET /v1/setup dit `first_sync_done` (Service joint) ; sinon « service pas encore joint » avec Réessayer. Seules les sauvegardes `up_to_date` sont comptées. Le rapport anonyme n'est pas envoyé sur les chemins d'avant-jeu (prepare, started). Une lecture de la mise en route refusée autrement que par 404 `not_found` (Démon ancien) affiche une erreur avec Réessayer, sans onglets.
- Non exécuté sur ce poste (règle Defender) : `go test`, `cargo fmt/clippy/test`, `vite build`, Playwright ; à vérifier en CI.

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 9 findings — high 1, medium 4, low 3, false 0, maybe-false 0 (+1 low rejected)
- findings:
  - `[medium]` `[patch]` `entryId` utilise `??` : un Conflit local non envoyé (`conflict_id` vide) masqué par « Plus tard » sur un autre — correctif demandé : `||` comme ConflictList, plus un test.
  - `[medium]` `[patch]` `first_sync.done` affiché sans vérifier que la synchro a atteint le Service ; le compte inclut des états non envoyés — correctif demandé : lire `first_sync_done` de `GET /v1/setup`, ne compter que les états synchronisés.
  - `[high]` `[patch]` aucun empaquetage ne pose `buildinfo.ServiceURL` : `account.start`/`join` répondent `invalid_server_url` dans toute version installée — correctif demandé : ldflag depuis la variable de dépôt `SYNCSAVE_SERVICE_URL` (à poser par l'utilisateur, `[HYPOTHÈSE]`).
  - `[low]` `[patch]` bouton « Retour » mort de ConflictList dans l'étape 4 (la partie « vol du focus » est fausse : ConflictList ne prend le focus que si rien ne l'a) — correctif demandé : `onBack` facultatif.
  - `[low]` `[patch]` échec de `api.status()` affiché comme échec du premier envoi — correctif demandé : sortir la lecture du `try`.
  - `[medium]` `[patch]` texte de la case des rapports sans « ce qui part » (E04-REQ-60) — correctif demandé dans les trois langues.
  - `[medium]` `[patch]` toute erreur de `GET /v1/setup` hors Démon injoignable ouvre la fenêtre principale (E04-REQ-55) — correctif demandé : repli seulement sur 404 `not_found`, sinon erreur et « Réessayer ».
  - `[low]` `[patch]` l'envoi de télémétrie (5 s sous verrou) peut retarder un `prepare` — correctif demandé : ne pas l'appeler en mode prepare.
  - `[low]` `[reject]` `rfd = "0.15"` non épinglé exactement — sans `Cargo.lock` commité, toutes les dépendances transitives flottent déjà ; un pin exact non vérifiable ici risquerait de casser la résolution.

## Auto Run Result

Status: built

- Résumé : mise en route du bureau en 4 étapes (Compte, Stockage, Détection, Premier envoi), onglet Appareils, état `/v1/setup*` du Démon et sous-commande `syncsave setup`, adresse du Service par défaut, accord des rapports et envoi anonyme unique de l'événement `first_sync` (contrat `contracts/telemetry/events.schema.json`), sélecteur de dossier natif (`rfd`).
- Commit : l'état vérifié et relu avant les correctifs de revue. Les huit correctifs ci-dessus ont été envoyés à l'agent d'implémentation, qui les appliquait quand le run a dû rendre la main : ils ne sont pas dans ce commit, ni vérifiés.
- Vérification : `gofmt -l .` vide ; `go vet ./...` et `GOOS=windows go vet ./...` sans message ; `go mod tidy -diff` vide ; `CGO_ENABLED=0 go build ./...` ; `npm run generate` sans écart ; `tsc`, `eslint` propres ; `vitest` 309/309 sur trois passes, après correction d'un test instable (attente des options d'émulateur). Les tests Go, Rust et Playwright n'ont pas tourné (règle Defender) : ils tourneront en CI.
- Risques : e2e Playwright jamais lancé ; `rfd` jamais compilé ; tests Go jamais lancés.
- Correctifs de revue intégrés le 2026-12-10 (les huit) : adresse du Service posée à la construction par la variable de dépôt `SYNCSAVE_SERVICE_URL` (à créer par l'utilisateur) ; « Plus tard » sur un Conflit local ne cache plus les autres ; succès du premier envoi seulement si `first_sync_done` ; texte de l'accord des rapports ; erreur de `GET /v1/setup` autre que 404 ou Démon injoignable affichée avec Réessayer ; bouton Retour mort retiré ; lecture d'état en échec distinguée ; événement `first_sync` jamais envoyé avant un jeu. Vérifications après correctifs : gofmt, go vet (linux et windows), go mod tidy -diff, go build ; tsc, eslint, vitest 312/312.
- Revue de suivi recommandée : true (Go, Rust et Playwright jamais exécutés).

## Design Notes

- **Adresse du Service.** `[HYPOTHÈSE : l'application ne demande jamais l'adresse ; le Démon la tient de SYNCSAVE_SERVER_URL (tests, développement) ou de buildinfo.ServiceURL posé à l'empaquetage ; sans les deux, account.start répond invalid_server_url et l'accueil l'affiche]`. La CLI garde son `--server` obligatoire.
- **Stockages déclarés.** `[HYPOTHÈSE : tant que l'écran de connexion WebDAV/Nextcloud n'existe pas (E08/4.6), le Démon ne déclare que "service" ; la carte « Votre stockage » s'affiche inactive, Google Drive et Dropbox inactifs avec storage.later]`. Choisir le Service teste un appel authentifié ; succès → `StorageChosen=true`.
- **Stockage repris.** `[HYPOTHÈSE : un Appareil relié par code saute toujours l'étape Stockage, le premier Appareil du compte l'ayant déjà choisie]`.
- **Fin de mise en route.** `SetupPending` n'est posé que par `createAccount`/le lien par code via ce Démon ; un Appareil enrôlé par `syncsave enroll` (fondateur, tests existants) va droit aux jeux. Le Démon continue sa boucle de synchro pendant la mise en route ; l'étape 4 appelle quand même `POST /v1/sync` et lit les Conflits.
- **Télémétrie.** `[HYPOTHÈSE : événement anonyme, sans jeton d'Appareil ; schéma { "schema": 1, "event": "first_sync", "outcome": "measured"|"interrupted", "duration_ms"?: entier ≥ 0, "client": "desktop"|"console"|… } ; envoyé une fois ; le relais naît en 2.4, d'ici là 404 silencieux]`. Exemple :
  ```json
  {"schema":1,"event":"first_sync","outcome":"measured","duration_ms":240000,"client":"desktop"}
  ```
- **« Choisir un autre jeu ».** `[HYPOTHÈSE : saisie d'un nom de jeu (pas un chemin), envoyée par confirmGame avec name ; la liste de jeux du catalogue viendra avec ECR-25 complet]`. Le choix du profil d'un émulateur à plusieurs profils reste hors parcours `[HYPOTHÈSE]`.
- **Progression par jeu.** `POST /v1/sync` est un seul appel : chaque jeu montre « en cours » puis son état d'après `SyncResult` ; pas de flux temps réel.
- **Sélecteur natif.** `rfd = "0.15"` (Cargo.lock non commité) : commande Rust minimale, sans `set_parent` ; le web n'obtient que la chaîne du dossier choisi, qu'il passe telle quelle à `POST /v1/links`.

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` -- expected: vide
- `go vet ./...` et `GOOS=windows go vet ./...` -- expected: aucun message
- `go mod tidy -diff` -- expected: vide
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `cd apps/desktop && npm run generate && git diff --exit-code -- src/api/generated src-tauri/local-api-routes.json` (après commit) -- expected: aucun écart
- `cd apps/desktop && npx tsc --noEmit -p . && npx eslint . && npx vitest run` -- expected: tout passe
- Tests Go (`go test ./...`), Rust (`cargo clippy`, `cargo test`) et Playwright : en CI seulement (règle Defender du poste, AGENTS.md) -- expected: verts en CI

**Manual checks (if no CLI):**
- Relire le diff : aucun `input` de chemin, aucun `type=password`/`email` sur le chemin du Service ; aucune requête `/v1/telemetry` sans `ReportsConsent`.

## Revue de suivi (2026-12-10)

Relecture critique après fusion (884deeb) : tests Go (`daemon` setup/telemetry, `localapi`, `cmd/syncsave`), commande Rust `pick_folder`, test Playwright `onboarding.spec.ts` et mode « Démon neuf » du harnais relus contre le code, aucun n'ayant jamais tourné ; vie privée (INV-19), INV-3, adresse du Service posée à la construction, client généré.

**Constats corrigés**

- `[moyen]` INV-19 : l'événement anonyme partait avec l'en-tête `SyncSave-Client` complet (version et système de l'appareil), au-delà des deux informations promises par le texte de l'accord ; et `SendTelemetry` aurait joint le jeton si on l'appelait sur un client authentifié. Correction : `service.SendTelemetry` envoie toujours sans jeton, avec l'en-tête nu `syncsave` (`TelemetryClientHeader`), quel que soit le client. Tests : `internal/client/service/telemetry_test.go` (client authentifié et anonyme, refus 404) ; `servicetest` relève l'en-tête et `TestFirstSyncReportedOnceWithTheAgreement` le vérifie.
- `[moyen]` Construction : `-X …buildinfo.ServiceURL=${{ vars.SYNCSAVE_SERVICE_URL }}` collait la variable telle quelle dans la ligne de commande (une espace ou un guillemet cassait ou étendait les `-ldflags`) sans vérifier le https. Correction : la variable passe par l'environnement (`SERVICE_URL`) et `packaging/service-url.sh` l'accepte vide (avertissement, construction poursuivie, la mise en route répond `invalid_server_url`) ou comme une seule adresse `https://` sans espace ni guillemet, sinon échec ; auto-test `--test` lancé dans `package-linux`. Le Démon la revalide avant usage (`ValidateServerURL`) ; test Go `TestDefaultServerURLMustBeHTTPS`.
- `[moyen]` OKR-5 : l'accueil envoyait `POST /v1/setup/launch` sans l'attendre ; un « Commencer » rapide créait le compte avant l'enregistrement du premier lancement, que le Démon refuse alors (appareil relié) : première synchro jamais mesurée, et test e2e non déterministe sur ce point. Correction : la création et le rattachement attendent l'enregistrement (`beforeAccount`). Test : `onboarding.test.tsx` (lancement lent, compte créé après) ; le faux transport n'enregistre plus le lancement d'un appareil relié, comme le Démon.
- `[moyen]` Rust, `rfd = "0.15"` sans fonctionnalités : sur Linux, le dorsal GTK aurait appelé GTK depuis le fil asynchrone de la commande alors que la fenêtre Tauri le tient sur le fil principal (risque de plantage). Correction : `default-features = false, features = ["xdg-portal", "tokio"]` (portail XDG par D-Bus, pur Rust : rien à installer dans le job CI, aucun appel GTK hors du fil principal) ; Windows inchangé (dialogue système). `[HYPOTHÈSE : le portail XDG (xdg-desktop-portal) est présent sur les bureaux Linux visés, mode bureau du Steam Deck compris ; sinon le sélecteur ne s'ouvre pas et le joueur ne peut pas montrer un dossier à la main]`.
- `[moyen]` Playwright : les onglets étaient cherchés par nom partiel (« Jeux » trouve aussi « Voir mes jeux », la casse étant ignorée) et le contrôle INV-19 écoutait les requêtes de la page, qui ne joint jamais le relais (assertion toujours vraie). Correction : noms exacts ; la passerelle de test compte les requêtes vers `/v1/telemetry` (attendu 0) et `state.json` est relu (pas d'accord, rien de marqué envoyé, première synchro constatée).
- Tests ajoutés pour les priorités de la revue : `TestNoReportBeforeAGame` (première synchro atteinte pendant un `prepare` : mesurée, rien envoyé ; envoi unique après le jeu) ; `TestSetupJoinKeepsBothVersions` (INV-3/4/17 : un appareil relié par code dont la sauvegarde diffère garde la sienne intacte, le Service ouvre un Conflit avec les deux Versions, la tête du compte ne bouge pas).

Aucun contrat d'API ni fichier i18n touché ; `npm run generate` sans écart.

**Relus sans défaut trouvé** : tests `localapi` (cinq routes, 405, 404 `not_found`, codes `storage_not_offered` 400 et `not_enrolled` 409) et `cmd/syncsave` (sous-commandes, erreurs d'usage, Démon ancien) ; schéma `events.schema.json` et sa compilation (même patron que `adapter.schema.json`) ; envoi unique et retenté au processus suivant ; aucun envoi sans accord ; `client.test.ts` liste chaque opération (vérifié par vitest) ; mode « Démon neuf » (dossier Eden sous `XDG_DATA_HOME`, `SYNCSAVE_SERVER_URL` vers la passerelle en boucle locale).

**Restes (gravité basse)**

- L'envoi du rapport (borné à 5 s) se fait sous le verrou des opérations à la fin d'une synchro ; un `prepare` arrivé pendant ce temps attend jusqu'à 5 s. Sortir l'envoi du verrou demanderait un envoi asynchrone et un crochet d'attente dans les tests.
- Le relais voit l'adresse IP de l'appareil (inhérent à toute requête) ; à mentionner dans la politique de confidentialité.
- `rfd` sans fenêtre parente : le sélecteur peut s'ouvrir derrière la fenêtre ; `Cargo.lock` toujours non commité.
- Un Démon relancé par le proxy de développement (`/native/daemon/restart`) ne reçoit pas l'environnement « Démon neuf » du harnais ; sans effet sur le test actuel.
- Tests Go, Rust et Playwright toujours non exécutés sur ce poste (règle Defender) : à vérifier en CI. Vérifié ici : `gofmt`, `go vet` (linux, windows), `go mod tidy -diff`, `go build`, `npm run generate` sans écart, `tsc`, `eslint`, `vitest` 314/314, `sh packaging/service-url.sh --test`.
