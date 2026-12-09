---
title: "L'application de bureau montre l'état de chaque jeu en pilotant le Démon"
type: feature
ticket: '4'
created: '2026-12-08'
status: in-review
baseline_revision: 'ec8d3db0c1603182b29ac35ddd9954d31d7c0aad'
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
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-l-application-de-bureau-montre-l-etat-de-chaque-jeu-en-pilot.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/localapi/localapi-v1.yaml
  - .github/workflows/ci.yml
  - i18n/i18n.go
  - i18n/i18n_test.go
warnings: [oversized]
deferred:
  - summary: >-
      Le Cargo.lock de la coque n'est pas commité : les crates Rust se résolvent à neuf à chaque CI.
    evidence: |-
      Il ne peut pas naître sur ce poste (ni Rust ni cargo). Le job desktop le publie en artefact cargo-lock dès que cargo a résolu les crates ; le fondateur doit le commiter sous apps/desktop/src-tauri/Cargo.lock.
    location: >-
      apps/desktop/src-tauri/Cargo.lock
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E04-REQ-01, E04-REQ-02, E04-REQ-03, E04-REQ-04, E04-REQ-05, E04-REQ-06, E04-REQ-07, E04-REQ-08, E04-REQ-09, E04-REQ-10, E04-REQ-11, E04-REQ-12, E04-REQ-13, E04-REQ-14, E04-REQ-15, E04-REQ-16, E04-REQ-17, E04-REQ-18, E04-REQ-19, E04-REQ-20, E04-REQ-21, E04-REQ-22 ; INV-9, INV-13, INV-16 ; OKR-3

**Problem:** Le Démon (stories 2.1 à 2.3) n'a pas d'interface : aucun outil TypeScript dans le dépôt, aucune coque de bureau, rien qui montre les sept états, les échecs ou « Synchroniser maintenant » au joueur.

**Approach:** Poser `apps/desktop` : coque Tauri v2 (Rust minimal : zone de notification, fenêtre, lancement du Démon, relais des seules routes du contrat, jeton gardé côté natif), interface React + TypeScript aux versions épinglées, client typé généré de `localapi-v1.yaml`, textes dans `i18n/{en,fr,es}/desktop.json`, mode navigateur avec un proxy de développement, job de CI `desktop` à part ; deux ajouts au Démon (nom de l'émulateur et indicateur hors ligne dans `GET /v1/status`).

## Boundaries & Constraints

**Always:** INV-9 : chaque Liaison `failed` reste listée dans Problèmes (cause, conséquence, action) tant que `GET /v1/status` la rapporte ; un échec n'est jamais porté par un toast seul. INV-13 : chaque texte affiché vient du catalogue, présent en `en`, `fr`, `es` (les tests `TestEmbeddedCatalog*` restent verts : aucun mot interdit, vouvoiement, tutoiement). INV-16 : aucun tri ni aucune mesure par une date d'Appareil ; durées affichées mesurées en horloge monotone (`performance.now()`). AD-03 : l'application lit et change l'état seulement par l'API locale ; le jeton n'atteint jamais la vue web ni un journal. Le nom « SyncSave » n'apparaît que dans `product.name` du catalogue (titre de fenêtre et infobulle posés à l'exécution). Code, identifiants et commentaires en anglais ; données de test synthétiques. Versions épinglées (exactes), `package-lock.json` commité, `node_modules` ignoré. Ajouts au Démon et au contrat local seulement par ajout (champs facultatifs), jobs `go`, `windows`, `docker` de `ci.yml` inchangés.

**Never:** conflits, historique, restauration (4.2) ; installateurs, `externalBin`, mise à jour signée, compilation Windows de la coque (4.1) ; mise en route, compte, onglet Appareils (4.5) ; réglages, changement de langue, licence, notifications système (4.6) ; accroche au lancement (4.3). Aucun fichier `.go` sous `apps/desktop`. Aucune route ni URL relayée hors de la liste générée du contrat. Aucune chaîne Rust installée ni `cargo` lancé sur ce poste, aucun `go test`, `go run` ni binaire construit lancé ici, aucun contournement de Defender (pas de WASM de substitution, pas de copie de binaire). Ne rien pousser.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-01 | appels de l'interface | chaque opération du client, transport navigateur et Tauri | requêtes vers `/localapi/v1/...` (navigateur) ou commande `local_api` (Tauri) sur une route du contrat ; aucun `fetch` hors du transport, aucun greffon fs/http/shell | route hors liste : refus `route_not_allowed`, aucun appel |
| E04-REQ-02, E04-REQ-03 | démarrage de la coque | état local sans Démon ; puis Démon déjà actif | Démon lancé (`syncsave daemon`), `launched_by_app: true` ; second superviseur : connecté, aucun processus lancé, verrou intact | Démon qui ne répond pas en 10 s : `unreachable` |
| E04-REQ-04 | jeton | relais d'un appel vers un faux Démon qui renvoie le jeton dans son corps | ni la réponse remise à la vue web ni les journaux ne contiennent le jeton | — |
| E04-REQ-05 | Démon injoignable | Démon arrêté pendant que la fenêtre est ouverte | écran « La synchro est arrêtée » + « Relancer la synchro » ; après relance, la liste revient | relance échouée : message, bouton toujours là |
| E04-REQ-06, E04-REQ-07 | menu et icône | état global ok, synchro en cours, attention, échec, hors ligne | menu : ligne d'état (inactive), Synchroniser maintenant, Ouvrir, À trancher ({n}) si n > 0, Quitter ; une icône propre à chacun des cinq états | identifiant d'entrée inconnu refusé par la coque |
| E04-REQ-08 | sans zone de notification | création de l'icône en échec, `XDG_CURRENT_DESKTOP=GNOME` ou `SYNCSAVE_NO_TRAY=1` | la fermeture réduit la fenêtre au lieu de la cacher ; le Démon continue | — |
| E04-REQ-09, E04-REQ-10 | fenêtre Jeux | `GET /v1/status` couvrant les sept codes, Eden et Lichii sur un même titre | une ligne par jeu (Eden et Lichii sur une ligne), émulateurs par `display_name`, pastille icône + mot, dernière activité | Liaison sans clé (adaptateur retiré) : ligne à part, `failed` |
| E04-REQ-11 | Synchroniser maintenant | clic (fenêtre ou menu), Sauvegarde « À envoyer » | `POST /v1/sync` ; état global « Synchro en cours… » pendant l'appel ; la ligne passe à « À jour » | erreur de requête : toast + entrée dans Problèmes |
| E04-REQ-12, E04-REQ-13, E04-REQ-14 | Problèmes | Liaison `failed`/`storage_error` (Service arrêté derrière sa passerelle, 502) puis rattrapage | entrée avec cause, conséquence, action « Réessayer » ; retirée quand le Démon ne la rapporte plus ; tout toast d'échec a son entrée | `shrink_unconfirmed` : action « Envoyer quand même » (`POST /v1/confirmations`) |
| E04-REQ-15 | aucune sauvegarde | `saves: []` | message `desktop.games.empty` | — |
| E04-REQ-16 | hors ligne | `offline: true`, ou une Liaison `upload_pending`, ou `unverified`/`offline` | pastille globale « Hors ligne », jeux listés, aucune modale | — |
| E04-REQ-17, INV-16 | tri | deux jeux dont des champs de date (Appareil ou autres) sont inversés | ordre par nom affiché puis identifiant de titre, inchangé par les dates | — |
| E04-REQ-18, E04-REQ-19, INV-13 | langues | système `es-ES`, puis `ja-JP` ; langue déjà enregistrée `fr` | espagnol, puis anglais ; `fr` gardé ; toute clé `desktop.json` en en, fr, es | — |
| E04-REQ-20 | clavier | Tab et Entrée seuls | chaque action atteinte et activée, anneau de focus visible | — |
| E04-REQ-21 | client typé | contrat changé sans régénération | étape « generated client is up to date » du job `desktop` en échec | — |
| E04-REQ-22 | CI | push | job `desktop` vert (install, génération, types, lint, tests, build web, tests et build de la coque, e2e) ; jobs Go inchangés | — |
| INV-9, OKR-3 | e2e | Démon réel, Service réel derrière une passerelle de test, interface dans Chromium | « À envoyer » → « À jour » après « Synchroniser maintenant » ; Service arrêté → échec dans Problèmes → relancé + « Réessayer » → retiré ; Démon arrêté → relance | — |

</intent-contract>

## Code Map

- `contracts/localapi/localapi-v1.yaml` -- source du client. Ajouter seulement : `StatusBinding.display_name` (string, facultatif) et `StatusResult.offline` (boolean, facultatif), avec leur description. Ne rien renommer : deux autres constructions (3.1, 7.1) touchent aussi ce fichier.
- `internal/client/daemon/sync.go` -- `StatusResult` (l. ~169), `StatusBinding` (l. ~190), `Ops.Status` (l. ~1388 : `o.cfg.Catalog.Lookup(b.Adapter)` donne `a.DisplayName`), `run` (l. ~339 : `online, serviceCause := o.refresh(...)`). Ajouter `DisplayName string json:"display_name,omitempty"`, `Offline bool json:"offline"`, et un champ `offline bool` d'`Ops` (déclaré dans `daemon.go`) posé à `!online` après chaque `refresh`, lu par `Status` (déjà sous `o.mu`).
- `internal/client/daemon/sync_test.go`, `daemon_test.go`, `internal/client/localapi/localapi_test.go`, `cmd/syncsave/main_test.go` -- chercher les comparaisons de `StatusBinding{`/`StatusResult{` entières et les mettre à jour sans affaiblir ; ajouter les tests des deux champs. `internal/contracttest` vérifie les routes du contrat : le relire.
- `internal/client/localapi/localapi.go` -- garde (`guard`, l. ~214) : Host loopback puis jeton, avant le routage ; `method()` répond 405 `method_not_allowed` sans lancer l'opération : la sonde `OPTIONS /v1/status` → 405 prouve « Démon vivant, jeton bon » sans attendre `o.mu`. `Serve` écrit `localapi.token` (64 hex + `\n`) puis `localapi.addr` (`127.0.0.1:port\n`) et les retire à l'arrêt. Ne pas modifier.
- `cmd/syncsave/main.go` -- `runDaemon` (verrou `syncsave.lock`, refus d'une seconde instance, code 1), `stateDir`, sous-commandes `link <emulator> <path>`, `enroll --server URL --token-file -`. Ne pas modifier.
- `internal/client/state/state.go` -- `DefaultDir` (Windows `%LOCALAPPDATA%\SyncSave`, sinon `$XDG_STATE_HOME/syncsave` si absolu, sinon `$HOME/.local/state/syncsave`), `EnvStateDir` = `SYNCSAVE_STATE_DIR` : la coque reprend la même règle.
- `cmd/syncsave-server/main.go` -- `serve` (migrations d'abord ; `SYNCSAVE_DATABASE_URL`, `SYNCSAVE_HTTP_ADDR`, `SYNCSAVE_BLOB_DIR` requis pour `/v1`), `admin enroll --device-name N` (affiche `device_token: ssd_...`), `/healthz`.
- `catalog/v0/catalog.json` -- Eden : racine Windows seulement, `save_layout` `nand/user/save/0000000000000000/{profile}/{title_id}`, profil 32 hex, titre 16 hex, `stability_seconds` 10 : sous Linux, l'e2e lie Eden à la main (`syncsave link eden <dir>`).
- `i18n/` -- `en|fr|es/common.json` porte `product.name` ; nouveau `desktop.json` par langue (clés globales : aucune ne doit exister déjà dans `common.json`/`landing.json`). `i18n_test.go` interdit « switch », « nintendo »… partout, « tu/toi/ton/ta/tes » en français, « usted/vosotros… » en espagnol ; la liste `pageMessageFiles` ne change pas.
- `.github/workflows/ci.yml` -- ajouter le job `desktop` à la fin ; ne rien changer aux jobs `go`, `windows`, `docker`.
- `.gitignore` -- ajouter `node_modules/`, `apps/desktop/dist/`, `apps/desktop/src-tauri/target/`, `apps/desktop/test-results/`, `apps/desktop/playwright-report/`.

## Tasks & Acceptance

**Execution:**
- [x] `contracts/localapi/localapi-v1.yaml`, `internal/client/daemon/{daemon.go,sync.go}` (+ tests `TestStatusNamesTheEmulator`, `TestStatusReportsOffline` dans `sync_test.go`, assertion `display_name`/`offline` dans un test `localapi`) -- les deux champs -- REQ-09, REQ-16.
- [x] `i18n/{en,fr,es}/desktop.json` -- clés de Design Notes, trois langues, mêmes arguments -- REQ-18, INV-13.
- [x] `apps/desktop/{package.json,package-lock.json,.node-version,tsconfig.json,vite.config.ts,eslint.config.js,index.html,playwright.config.ts}` -- outillage épinglé (Design Notes « Pile »), scripts `generate`, `typecheck`, `lint`, `test`, `build`, `dev`, `e2e`, `tauri` -- REQ-22.
- [x] `apps/desktop/scripts/generate-localapi.mjs` -- génère `src/api/generated/schema.ts` (openapi-typescript), `src/api/generated/operations.ts` (une fonction typée par `operationId`, table `routes`) et `src-tauri/local-api-routes.json` ; sortie déterministe, en-tête « DO NOT EDIT » -- REQ-21.
- [x] `apps/desktop/src/api/{transport.ts,client.ts}` (+ `client.test.ts`, `boundary.test.ts`) -- transports Tauri et navigateur, erreur `DaemonUnreachableError`, test qui balaie `src/` (aucun `fetch`/`XMLHttpRequest`/`WebSocket` hors `transport.ts`, aucun import `@tauri-apps/plugin-*`) -- REQ-01.
- [x] `apps/desktop/src/i18n/index.ts` (+ test) -- chargement de `common.json` + `desktop.json` des trois langues, `t(key, args)`, `{product}`, pluriels `_one`/`_other` par `Intl.PluralRules`, choix de langue -- REQ-18, REQ-19.
- [x] `apps/desktop/src/model/{games.ts,global.ts,problems.ts,tray.ts}` (+ tests) -- regroupement par jeu, tri, état de chaque ligne, état global, Problèmes, modèle du menu -- REQ-06, 07, 09, 10, 12, 13, 16, 17.
- [x] `apps/desktop/src/{main.tsx,App.tsx,styles.css}`, `src/components/{StatusPill,GameList,ProblemsView,DaemonStopped,Banners,Toast,Header}.tsx`, `src/hooks/useDaemon.ts` (+ tests de composants dont un parcours au clavier) -- REQ-05, 09 à 16, 20.
- [x] `apps/desktop/dev/localapi-proxy.ts` (+ `localapi-proxy.test.ts` avec un faux Démon HTTP) -- greffon Vite du mode navigateur -- REQ-01, REQ-04, REQ-05.
- [x] `apps/desktop/src-tauri/{Cargo.toml,build.rs,rust-toolchain.toml,tauri.conf.json,capabilities/default.json,icons/*,src/{main.rs,lib.rs,routes.rs,http.rs,daemon.rs,redact.rs,tray.rs},tests/daemon_supervisor.rs}` -- coque (Design Notes « Coque ») ; tests unitaires Rust de `routes`, `http`, `redact`, `tray`, et test d'intégration avec le Démon réel (`SYNCSAVE_DAEMON_BIN`) -- REQ-02 à 08.
- [x] `apps/desktop/scripts/make-icons.mjs` -- PNG RGBA et ICO déterministes (icône d'application, cinq icônes de notification), fichiers produits commités.
- [x] `apps/desktop/e2e/{harness.ts,desktop.spec.ts}` -- e2e de Design Notes -- REQ-05, 11, 12, 13, 14.
- [x] `.github/workflows/ci.yml`, `.gitignore` -- job `desktop`, entrées ignorées -- REQ-21, REQ-22.

**Acceptance Criteria:**
- E04-REQ-11: WHEN the player activates « Synchroniser maintenant » in the window or in the notification menu, the application shall send exactly one `POST /v1/sync` through the local API and show the global state « Synchro en cours… » until it answers.
- E04-REQ-14: WHEN the application shows a toast for a failure, the application shall also list that failure in Problèmes.
- E04-REQ-04: WHILE the application runs, the shell shall keep the local API token out of every message sent to the web view and out of every log line.
- E04-REQ-21: WHEN `npm run generate` runs on an unchanged contract, the generated files shall be byte-identical to the committed ones.
- E04-REQ-22: WHEN the `desktop` job runs, the CI shall check the generated client, the types, the lint, the unit and component tests, the web build, the shell tests and build, and the end-to-end tests, while the `go`, `windows` and `docker` jobs keep their steps.
- Story: WHEN the repository is checked, no `.go` file shall exist under `apps/desktop`, and `gofmt -l .` and `go vet ./...` shall report nothing.

## Implementation Notes

- Démon : `StatusBinding.display_name` (omitempty, vide si l'adaptateur a quitté le catalogue) et `StatusResult.offline` (`!online` du dernier passage de ce processus, `false` avant le premier) ; contrat local enrichi par ajout seulement ; client TypeScript régénéré, sortie identique octet pour octet après `npm ci`.
- Mode navigateur : `dev/localapi-proxy.ts` (classe `LocalApiProxy` testable seule + greffon Vite `apply: 'serve'`). En plus du plan : corps de requête limité à 1 Mio (413 `request_too_large`), `Cache-Control: no-store`, adresse IPv6 `[::1]` acceptée, démarrages concurrents fusionnés en un seul, enfant tué par `server.close()` et à la sortie du processus.
- `vite.config.ts` importe `./dev/localapi-proxy.ts` (extension explicite, `allowImportingTsExtensions`) et le proxy importe la liste des routes avec `with { type: 'json' }` : sans cela Vite 8 avertit que le chargeur natif de configuration ne les prendra plus.
- `src/test/setup.ts` ne vide `localStorage` que s'il existe une fenêtre : les tests du proxy tournent en environnement `node`.
- Entrées de Problèmes marquées `data-problem-id` : l'e2e vérifie que chaque toast visible a son entrée (REQ-14).
- Toasts : seulement pour l'échec d'une requête (`POST /v1/sync` rejeté) ; une Liaison `failed` rapportée par le statut passe par le bandeau et la vue Problèmes, sans toast.
- [HYPOTHÈSE : le fondateur commite `apps/desktop/src-tauri/Cargo.lock` depuis l'artefact `cargo-lock` de la première CI verte ; il ne peut pas naître sur ce poste (pas de cargo)]
- [HYPOTHÈSE : identifiant Tauri `app.syncsave.desktop` provisoire, en attendant le nom définitif (OQ-2, OQ-31)]
- [HYPOTHÈSE : la coque cherche le Démon par `SYNCSAVE_DAEMON_BIN`, sinon `syncsave`/`syncsave.exe` à côté de son exécutable, jusqu'au `externalBin` de la story 4.1]
- [HYPOTHÈSE : sans zone de notification fiable (GNOME exact, échec de création de l'icône, `SYNCSAVE_NO_TRAY=1`), fermer réduit la fenêtre au lieu de la cacher ; l'erreur bénigne est une fenêtre réduite de trop]
- [HYPOTHÈSE : sondage de `GET /v1/status` toutes les 2 s fenêtre visible, 10 s cachée, jamais deux requêtes en vol, 10 s de grâce au démarrage avant l'écran « arrêtée »]
- [HYPOTHÈSE : un jeu s'affiche « Jeu {title_id} » tant que E03 ne fournit pas les noms]
- [HYPOTHÈSE : « Dernière activité » = temps monotone depuis le dernier changement vu par cette fenêtre ; « Aucune depuis l'ouverture » avant, car `status` n'expose aucune heure du Service]
- [HYPOTHÈSE : « Quitter » n'arrête le Démon que si l'application l'a lancé ; un Démon lancé à part continue]
- [HYPOTHÈSE : la langue du système n'est enregistrée que si elle est prise en charge (es-ES → es enregistré ; ja-JP → en, non enregistré)]
- Revue : l'état global montre « Synchro en cours… » au-dessus des problèmes (E04-REQ-11, y compris « Réessayer ») ; une erreur de `GET /v1/status` autre que « injoignable » devient une entrée de Problèmes jusqu'à la réponse suivante ; le sondage garde son rythme (horloge monotone définie une fois) ; le proxy refuse en 403 `forbidden_origin` une requête d'un autre site (`Origin`, `Sec-Fetch-Site`) ; `go.mod` ignore `./apps/desktop/node_modules` (un paquet npm y livre un fichier `.go`).
- [HYPOTHÈSE : sans zone de notification fiable (mode « réduire »), la fenêtre offre elle-même « Quitter » (en-tête et écran « arrêtée ») par les commandes `quit_in_window` et `quit` de la coque ; sinon le joueur ne pourrait jamais quitter sur un GNOME sans extension d'icônes. Question ouverte au fondateur : ce bouton lui convient-il, ou préfère-t-il un autre emplacement ?]
- [HYPOTHÈSE : l'e2e simule « Service arrêté » par une passerelle Node qui répond 502 en texte, comme Traefik sur roketlab ; le Démon le rapporte en `failed`/`storage_error`]
- Vérifications locales : `gofmt`, `go vet` (linux, windows), `go mod tidy -diff`, `go build` (CGO_ENABLED=0, trois cibles) ; `npm ci`, génération identique, `tsc`, ESLint, Vitest (9 fichiers, 131 tests après la revue), `vite build`, YAML de `ci.yml`, démarrage du serveur Vite avec le proxy (sondes 503/404 attendues), `playwright test` (3 tests sautés faute de binaires, chargement du harnais vérifié), icônes régénérées identiques. Defender n'a bloqué aucun de ces outils. Non lancés ici (CI seulement) : `go test`, `cargo test`, `tauri build`, e2e avec Chromium.

## Plan Change Log

### 2026-12-09 — Revue (passe 1)
- Déclencheurs : constats de la revue Quick sur la priorité de l'état global (E04-REQ-11) et sur l'absence de « Quitter » sans zone de notification (E04-REQ-08).
- Amendé (Design Notes, hors `<intent-contract>`) : « synchro en vol » passe au-dessus des problèmes dans l'état global ; en mode `Minimize`, la fenêtre offre « Quitter » (`quit_in_window`, `quit`).
- État connu mauvais évité : « {n} problèmes » figé pendant un « Réessayer » ; fenêtre impossible à quitter sur GNOME sans icônes.
- KEEP : tout le reste du code, des tests et de la CI de la première passe ; correctifs appliqués en delta, sans réécriture.

## Review Triage Log

### 2026-12-09 — Review pass
- verdicts: 16 findings — high 1, medium 8, low 6, false 1, maybe-false 0
- findings:
  - `[high]` `[patch]` `useDaemon` : l'horloge par défaut recréée à chaque rendu relançait le sondage après chaque réponse (boucle continue sur `GET /v1/status`, qui prend le verrou du Démon) — horloge monotone définie une fois au niveau du module ; test « polls the status at its pace » qui échoue sur l'ancien code.
  - `[medium]` `[patch]` `globalState` : les problèmes passaient avant la synchro en vol, « Synchro en cours… » n'apparaissait jamais pendant « Réessayer » (E04-REQ-11) — ordre inversé, tests de `global.test.ts` corrigés, Design Notes amendées.
  - `[medium]` `[patch]` `useDaemon` : une erreur de statut autre que « injoignable » disparaissait sans trace (E04-REQ-12, INV-9) — `statusError` listé dans Problèmes jusqu'à la réponse suivante ; test ajouté.
  - `[medium]` `[patch]` proxy de développement : une page d'un autre site pouvait poster sur `/localapi/*` et recevoir le jeton ajouté (CSRF, AD-03) — garde `fromOwnPage` (`Origin`, `Sec-Fetch-Site`) en 403 `forbidden_origin` ; test ajouté.
  - `[medium]` `[patch]` coque en mode `Minimize` : aucun moyen de quitter (E04-REQ-06, E04-REQ-08) — commandes `quit_in_window` et `quit`, bouton « Quitter » dans l'en-tête et l'écran « arrêtée » quand la fermeture ne fait que réduire ; `[HYPOTHÈSE]` soumise au fondateur ; test de composant ajouté (Rust relu, compilé en CI seulement).
  - `[low]` `[patch]` `flatted` (dépendance npm) livre un `.go` sous `apps/desktop/node_modules`, pris par `./...` en local — directive `ignore ./apps/desktop/node_modules` dans `go.mod` ; `go list ./...` ne le voit plus.
  - `[medium]` `[patch]` CI : `cargo test --manifest-path` lancé depuis `apps/desktop` ignore `rust-toolchain.toml` — étape lancée depuis `apps/desktop/src-tauri`.
  - `[medium]` `[defer]` `Cargo.lock` non commité — impossible ici sans cargo ; artefact `cargo-lock` à commiter par le fondateur (liste `deferred`).
  - `[low]` `[reject]` `kill_if_launched` arrête le Démon par SIGKILL — les écritures du Démon sont atomiques (`internal/core/fsx`) et les fichiers d'adresse et de jeton périmés sont remplacés au démarrage suivant ; un arrêt par signal demanderait un chemin propre à chaque système, absent des dépendances.
  - `[low]` `[reject]` course de lecture `localapi.addr`/`localapi.token` pendant un redémarrage — passagère, corrigée au sondage suivant ; la fermer demanderait une relecture vérifiée.
  - `[low]` `[reject]` « Chargement… » en texte au lieu d'un squelette de liste — cosmétique, visible moins d'un sondage.
  - `[medium]` `[patch]` (même cause que la ligne CI ci-dessus) pin de la chaîne Rust ignoré par `cargo test` — même correctif.
  - `[false]` `[reject]` versions épinglées peut-être inexistantes — vérifié : `channel-rust-1.100.1.toml` répond 200, `tauri 2.13.0` exige `tauri-build ^2.8.0` et `2.8.0` existe sur crates.io, l'image `postgres:19.0-alpine3.24` est celle de `deploy/roketlab/compose.dev.yaml`.
  - `[low]` `[patch]` le serveur Vite de l'e2e surveille et balaie `src-tauri/target` — `server.watch.ignored` sur `src-tauri` et `optimizeDeps.entries: ['index.html']`.
  - `[low]` `[patch]` démontage de l'e2e : `rmSync` peut échouer si le Démon écrit encore — `maxRetries: 10`, `retryDelay: 200`.
  - `[medium]` `[patch]` `Cargo.lock` publié seulement si `tauri build` réussit — envoi déplacé juste après `cargo test`, `if: !cancelled()`.

## Design Notes

**Contraintes d'exécution (impératives).** Defender (règle ASR) bloque tout exécutable fraîchement compilé ou téléchargé : ne lancer ni `go test`, ni `go run`, ni binaire construit ici ; Rust et cargo absents : n'en installer aucun, ne lancer aucun `cargo`. Permis ici : `npm install`/`npm ci`, `tsc`, ESLint, Vitest (Vite 8 et ses greffons natifs `.node` tournent sur ce poste), le générateur, `gofmt`, `go vet`, `go build`, `go mod tidy -diff`. Si un outil est bloqué : noter, ne pas contourner, laisser à la CI. Le Rust et l'e2e ne tournent qu'en CI : les écrire complets et les relire ligne à ligne (API Tauri 2.13). Toute écriture contenant des `\` passe par Edit/Write, jamais par un heredoc. Sous-tâches parallèles possibles, interfaces fixées ci-dessous : (1) Démon + contrat + i18n, (2) coque Rust + icônes, (3) application TypeScript + proxy + e2e + CI. Ne pas commiter (le parent commite). Budget : environ 60 minutes ; si le temps manque, livrer dans l'ordre Go → TS (client, modèle, composants, tests) → Rust → e2e → CI, l'arbre toujours vérifiable, et dire ce qui manque.

**Pile (versions exactes, `package.json` sans `^`).** Node 26.14.0 (`.node-version`), `packageManager: npm@11.21.3`, `type: module`, `private: true`. Dépendances : `react`/`react-dom` 19.3.1, `@tauri-apps/api` 2.13.0. Dev : `typescript` 6.0.3 (pas la 7 : native, et `typescript-eslint` exige < 6.1), `vite` 8.4.2, `@vitejs/plugin-react` 6.3.1, `vitest` 5.1.2, `jsdom` 31.0.1, `@testing-library/react` 16.3.3, `@testing-library/user-event` 14.6.14, `@testing-library/jest-dom` 8.0.0, `@playwright/test` 1.65.2, `eslint` 10.16.0, `@eslint/js` 10.0.1, `typescript-eslint` 8.75.0, `eslint-plugin-react-hooks` 7.1.1, `globals` 17.15.0, `openapi-typescript` 7.13.0, `yaml` 2.9.1, `@types/react` 19.3.3, `@types/react-dom` 19.3.0, `@types/node` 26.6.11, `@tauri-apps/cli` 2.13.0. Rust : `rust-toolchain.toml` `channel = "1.100.1"` ; `tauri = { version = "=2.13.0", features = ["tray-icon", "image-png"] }`, `tauri-build = "=2.8.0"`, `serde` (derive) et `serde_json` 1 ; `rust-version = "1.92"`, `edition = "2021"`, `resolver = "3"` ; lib `syncsave_desktop_lib` (`staticlib`, `cdylib`, `rlib`). `Cargo.lock` ne peut pas naître ici : le job le génère et le publie en artefact `cargo-lock` `[HYPOTHÈSE : le fondateur commite ce Cargo.lock après la première CI verte]`. ESLint ignore `src/api/generated`, `dist`, `src-tauri/target`. `vite.config.ts` : `server.fs.allow` sur la racine du dépôt (le catalogue `i18n/` est importé par chemin relatif), `test: { environment: 'jsdom', setupFiles }`, greffon du proxy seulement en `serve`.

**Client généré.** `generate-localapi.mjs` lit le contrat (`yaml`), appelle `openapiTS(new URL(fichier))` + `astToString` pour `schema.ts`, puis écrit `operations.ts` : `export const routes = [{ operationId, method, path }, …] as const` et `export function createLocalApi(t: Transport)` avec, par opération, `name(args?) => t.call<Réponse200>(method, path, { query?, body? })` (requête typée par le schéma du corps, query pour `history`). Même liste dans `src-tauri/local-api-routes.json` (`[{ "method", "path", "operationId" }]`, ordre du contrat, JSON indenté de 2 espaces, `\n` final). CI : `npm run generate` puis `git diff --exit-code` et `git status --porcelain` vides sur ces trois chemins.

**Transports (aucun jeton côté vue web).** Tauri (si `window.__TAURI_INTERNALS__`) : `invoke('local_api', { method, path, body })` → `{ status, body }` ; rejet `{ code: 'daemon_unreachable' }` → `DaemonUnreachableError` ; autres commandes : `daemon_state`, `restart_daemon` → `{ state: 'connected' | 'unreachable', launched_by_app }`, `update_tray({ model })` ; évènement `tray-action` (`sync_now` | `open` | `conflicts`). Navigateur : `fetch('/localapi' + path)` ; `GET /native/daemon`, `POST /native/daemon/restart` ; 503 `{ code: 'daemon_unreachable' }` ; menu inexistant (no-op). Réponse 4xx/5xx `application/problem+json` → `LocalApiError { status, code, detail }`.

**Proxy de développement** (`dev/localapi-proxy.ts`, greffon Vite `configureServer`) : options lues de `SYNCSAVE_STATE_DIR` (sinon règle de `DefaultDir`) et `SYNCSAVE_DAEMON_BIN`. `/localapi/*` : méthode + chemin (sans query) dans `local-api-routes.json`, sinon 404 `route_not_allowed` ; lit `localapi.addr` (adresse loopback validée) et `localapi.token` (64 hex) à chaque requête, transmet par `node:http` avec `Authorization: Bearer` et `Host` = adresse, recopie statut, `content-type`, corps ; fichier absent ou connexion refusée → 503 `daemon_unreachable`. `/native/daemon` : sonde `OPTIONS /v1/status` (405 = vivant). `/native/daemon/restart` : sans Démon vivant, lance `SYNCSAVE_DAEMON_BIN daemon` (env `SYNCSAVE_STATE_DIR`), attend la sonde 10 s ; enfant tué à la fermeture du serveur HTTP de Vite. Jamais de lancement automatique (sinon l'écran « arrêtée » ne s'afficherait pas). Jamais le jeton dans un journal, une erreur ou une réponse ; un corps de réponse qui contiendrait le jeton est nettoyé (`[redacted]`).

**Coque Rust (`src-tauri`).** `routes.rs` : liste `include_str!("../local-api-routes.json")` ; `is_allowed(method, path)` : chemin commençant par `/v1/`, sans `..`, `//`, `\`, schéma ni hôte, partie avant `?` égale à une route de même méthode, query limitée à `[A-Za-z0-9._~%&=-]`. `http.rs` : client HTTP/1.0 sur `std::net::TcpStream` (connexion 2 s, lecture 10 min, `Connection: close`, lecture jusqu'à EOF, `Content-Length` respecté) — HTTP/1.0 évite le découpage `chunked` de Go ; erreurs sans jeton. `redact.rs` : `redact(text, token)` et `log_line` qui l'applique (sortie `eprintln!`). `daemon.rs` : `state_dir()` (même règle que `DefaultDir`, `SYNCSAVE_STATE_DIR` d'abord), lecture/validation de `localapi.addr` et `localapi.token`, `probe()` (`OPTIONS /v1/status` → 405), `Supervisor::ensure()` : sonde ; sinon lance le Démon (`SYNCSAVE_DAEMON_BIN`, sinon `syncsave`/`syncsave.exe` à côté de l'exécutable de la coque `[HYPOTHÈSE : 4.1 le livrera en externalBin]`), argument `daemon`, env `SYNCSAVE_STATE_DIR`, stdin nul, sortie et erreurs dans `<état>/daemon.log` tronqué au lancement, `CREATE_NO_WINDOW` sous Windows ; attend la sonde 10 s (un enfant sorti tôt : un autre Démon prend peut-être le verrou, on continue de sonder). `kill_if_launched()`. `relay(method, path, body)` : `is_allowed` → requête avec le jeton → corps nettoyé du jeton → `{status, body}` ; échec de connexion ou fichiers absents → `daemon_unreachable`. `tray.rs` : `TrayModel { icon: "ok"|"syncing"|"attention"|"error"|"offline", tooltip, items: [{ id: "status"|"sync_now"|"open"|"conflicts"|"quit", label, enabled }] }` validé ; `window_mode(tray_built, xdg_current_desktop, no_tray_env)` → `Hide` ou `Minimize` (GNOME exact, échec de création ou `SYNCSAVE_NO_TRAY=1` → `Minimize`) `[HYPOTHÈSE : heuristique ; l'erreur bénigne est une fenêtre réduite de trop]` ; en mode `Minimize`, la commande `quit_in_window` répond `true` et la vue web affiche « Quitter » (commande `quit`, même effet que l'entrée du menu). `lib.rs` : commandes `local_api` (async + `tauri::async_runtime::spawn_blocking`), `daemon_state`, `restart_daemon`, `update_tray` (reconstruit menu et icône seulement si le modèle change ; icônes `include_bytes!` + `Image::from_bytes`) ; `setup` : `ensure()` dans un fil, `TrayIconBuilder::with_id("main")` avec `on_menu_event` (`sync_now`/`conflicts` → `emit("tray-action", id)` + fenêtre montrée pour `conflicts` ; `open` → `show`, `unminimize`, `set_focus` ; `quit` → `kill_if_launched` puis `app.exit(0)`) et `on_tray_icon_event` (`DoubleClick` → ouvrir) ; `on_window_event` `CloseRequested` → `prevent_close` puis cacher ou réduire selon `window_mode`. `tauri.conf.json` : `identifier` `app.syncsave.desktop` `[HYPOTHÈSE : provisoire, OQ-2, OQ-31]`, pas de `productName`, fenêtre `main` 900 × 600, min 640 × 480, `title` vide (posé par la vue web), `bundle.active: false`, icônes générées, `build.frontendDist: "../dist"`, `devUrl: "http://localhost:5173"`, `beforeBuildCommand: "npm run build"`. `capabilities/default.json` : fenêtre `main`, `core:default`, `core:window:allow-set-title`. Tests Rust : `routes` (route du contrat oui ; mauvaise méthode, URL absolue, `..`, query hors alphabet non), `http` (faux serveur `TcpListener`), `redact` + relais vers un faux Démon qui renvoie le jeton (REQ-04), `tray` (`window_mode`, ids refusés) ; `tests/daemon_supervisor.rs` (REQ-02/03, Démon réel si `SYNCSAVE_DAEMON_BIN`, sinon message « skipped » ; échec si `SYNCSAVE_E2E_REQUIRED=1` sans binaire).

**Interface.** Sondage `GET /v1/status` toutes les 2 s fenêtre visible, 10 s cachée, jamais deux requêtes en vol `[HYPOTHÈSE : status prend le verrou du Démon et attend la fin d'une synchro]`. Ligne = (`system`, `title_id`) ; nom `desktop.games.unnamed` « Jeu {title_id} » `[HYPOTHÈSE : nom des jeux par E03]` ; émulateurs = `display_name` (sinon identifiant), sans doublon, ordre du statut ; tri par nom affiché puis `title_id`, jamais par une date ; Liaisons sans clé : une ligne `desktop.games.unknown_emulator`. État de ligne, par priorité : `failed` > `conflict` > `local_changes` > `behind` > `upload_pending` > `unverified` > `up_to_date`. Pastilles (EXPERIENCE, vocabulaire) : `up_to_date` coche `state.ok` ; `local_changes` flèche haut `state.to_upload` ; `behind` flèche bas `state.to_download` ; `conflict` deux pages `state.conflict` (fond ambre) ; `unverified` nuage barré `state.unverified` ; `upload_pending` horloge `state.pending_offline` ; `failed` triangle `state.failed` ; synchro en cours `state.syncing`, seule animée, coupée par `prefers-reduced-motion`. `behind`/`emulator_running` : ligne secondaire `desktop.games.emulator_running`. Dernière activité : `performance.now()` du dernier changement vu (état, base, écriture en attente) après le premier sondage ; avant : `desktop.activity.none` `[HYPOTHÈSE : aucune heure du Service n'est encore exposée par status]`. État global par priorité : Démon injoignable → écran arrêté (icône `error`) ; synchro demandée en vol → `syncing` (au-dessus des problèmes : E04-REQ-11 vaut aussi pour « Réessayer ») ; une Liaison `failed` ou un problème de requête (synchro ou statut) → `error` ; un conflit → `attention` ; `offline` ou `upload_pending` ou `unverified`/`offline` → `offline` ; `local_changes`/`behind` → `syncing` (texte `desktop.status.pending_*`, sans animation) ; sinon `ok` (`desktop.status.empty` sans sauvegarde). Problèmes : une entrée par (jeu, cause) des Liaisons `failed` ; cause `desktop.cause.<code>` (sinon `desktop.cause.generic`), conséquence `desktop.problems.consequence_kept` (`desktop.problems.consequence_not_sent` pour `shrink_unconfirmed`), action « Réessayer » (`POST /v1/sync`) ou « Envoyer quand même » (`POST /v1/confirmations` avec l'adaptateur et le titre). Erreur d'une requête de synchro : entrée `desktop.cause.<code>` ou `desktop.cause.daemon_error`, gardée jusqu'à la prochaine synchro réussie, et toast `desktop.toast.sync_failed`. Langue : `localStorage['syncsave.lang']`, sinon première de `navigator.languages` dont la langue de base est en/fr/es (enregistrée), sinon `en`. Titre de fenêtre = `product.name` (Tauri `getCurrentWindow().setTitle`, `document.title` partout). Modèle du menu calculé en TypeScript (libellés traduits) puis `update_tray`. Clavier : uniquement des `<button>` natifs, ordre de lecture, `:focus-visible` 2 px `--focus-ring` décalé de 2 px. Jetons CSS = `DESIGN.md` (sombre, variantes `-light` par `prefers-color-scheme: light`), police système, corps 14 px, méta 12 px.

**Clés du catalogue** (fichiers `desktop.json`, textes de EXPERIENCE quand ils existent ; FR vouvoiement, ES tutoiement neutre) : `state.ok|to_upload|to_download|conflict|failed|unverified|pending_offline|syncing` (table de EXPERIENCE) ; `desktop.status.ok|empty|offline|stopped`, `desktop.status.pending_one|_other` ({n}), `desktop.conflicts_one|_other` ({n}), `desktop.problems_count_one|_other` ({n}) ; `desktop.action.sync_now|open|quit|restart_daemon|retry|send_anyway|back|view|dismiss`, `desktop.action.conflicts` ({n}) ; `desktop.stopped.title|body|restarting|failed` ; `desktop.tab.games`, `desktop.games.empty|loading|unknown_emulator|col_game|col_emulators|col_state|col_activity`, `desktop.games.unnamed` ({title_id}), `desktop.games.emulator_running` ({emulator}) ; `desktop.activity.none|now`, `desktop.activity.minutes` ({minutes}), `desktop.activity.hours` ({hours}) ; `desktop.problems.title|empty|consequence_kept|consequence_not_sent` ; `desktop.cause.save_absent|format_family_incompatible|shrink_unconfirmed|storage_error|non_portable_path|unknown_adapter|invalid_path|read_error|write_error|invalid_device_token|sync_disabled|not_enrolled|daemon_error|generic` ; `desktop.toast.sync_failed` ; `desktop.offline.hint`. Aucun mot « switch », aucun nom de console.

**E2E** (`e2e/desktop.spec.ts`, `test.describe.serial`, `workers: 1`, délai 180 s ; prérequis `SYNCSAVE_DAEMON_BIN`, `SYNCSAVE_SERVER_BIN`, `SYNCSAVE_E2E_DATABASE_URL`, sinon `test.skip`, ou échec si `SYNCSAVE_E2E_REQUIRED=1`). `beforeAll` (`harness.ts`) : dossier temporaire ; ports libres ; `syncsave-server serve` (`SYNCSAVE_HTTP_ADDR=127.0.0.1:<p>`, `SYNCSAVE_BLOB_DIR`), attente de `/healthz` ; passerelle Node (rôle de Traefik) qui relaie vers le Service et répond `502 Bad Gateway` en texte quand il refuse la connexion ; `admin enroll --device-name "E2E PC"` → jeton ; sauvegarde synthétique `<tmp>/eden/nand/user/save/0000000000000000/0123456789ABCDEF0123456789ABCDEF/0100000000010000/main.sav` (octets fixes) ; `SYNCSAVE_STATE_DIR=<tmp>/state` ; `syncsave link eden <tmp>/eden` ; `syncsave enroll --server http://127.0.0.1:<passerelle> --token-file -` ; Démon lancé par le harnais ; Vite par `createServer` (config de l'app, `127.0.0.1`, port libre, env posés avant). Page en `locale: 'fr-FR'` ; textes attendus lus du catalogue `fr`. Test 1 (REQ-11) : attendre « À jour » (rattrapage, fenêtre de stabilité 10 s) ; modifier `main.sav` ; attendre « À envoyer » ; cliquer « Synchroniser maintenant » ; attendre « À jour ». Test 2 (REQ-12/13/14) : arrêter le Service (SIGTERM) ; modifier ; synchroniser ; bandeau Problèmes → vue Problèmes : cause `storage_error`, conséquence, « Réessayer » ; tout toast visible a son entrée ; relancer le Service (mêmes env), attendre `/healthz`, cliquer « Réessayer » ; l'entrée disparaît, la ligne revient « À jour ». Test 3 (REQ-05) : arrêter le Démon du harnais ; écran « La synchro est arrêtée » ; « Relancer la synchro » ; la liste revient « À jour ». `afterAll` : `vite.close()` (tue le Démon relancé), Démon, Service, passerelle, dossier temporaire.

**Job `desktop`** (`ubuntu-24.04`, `defaults.run.working-directory: apps/desktop`, service `postgres:19.0-alpine3.24` avec `POSTGRES_DB/USER/PASSWORD=syncsave/syncsave/syncsave-ci-only`, port 5432, healthcheck `pg_isready`) : `actions/checkout@v7` ; `actions/setup-node@v7` (`node-version-file: apps/desktop/.node-version`, cache npm sur `apps/desktop/package-lock.json`) ; `npm install -g npm@11.21.3` ; `npm ci` ; « generated client is up to date » ; `npm run typecheck` ; `npm run lint` ; `npm test` ; `npm run build` ; `actions/setup-go@v7` (`go-version-file: go.mod`) ; `CGO_ENABLED=0 go build` de `./cmd/syncsave` et `./cmd/syncsave-server` dans `$RUNNER_TEMP/bin` (depuis la racine) ; paquets apt de Tauri (`libwebkit2gtk-4.1-dev libayatana-appindicator3-dev librsvg2-dev libxdo-dev libssl-dev build-essential`) ; `actions/cache@v6` sur `~/.cargo/registry`, `~/.cargo/git`, `apps/desktop/src-tauri/target` ; `cargo test --manifest-path src-tauri/Cargo.toml` (env `SYNCSAVE_DAEMON_BIN`, `SYNCSAVE_E2E_REQUIRED=1`) ; `npx tauri build --debug` ; `actions/upload-artifact@v7` du `src-tauri/Cargo.lock` ; `npx playwright install --with-deps chromium` ; `npm run e2e` (env des trois binaires/URL et `SYNCSAVE_E2E_REQUIRED=1`).

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic
- `go mod tidy -diff` -- expected: aucun écart
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `cd apps/desktop && npm ci` -- expected: installation sans erreur, `package-lock.json` inchangé
- `cd apps/desktop && npm run generate && git status --porcelain -- src/api/generated src-tauri/local-api-routes.json` -- expected: aucune sortie (après commit), fichiers identiques
- `cd apps/desktop && npm run typecheck && npm run lint && npm test` -- expected: aucun diagnostic, tous les tests Vitest verts
- `cd apps/desktop && npm run build` -- expected: `dist/` produit (si Vite tourne ici)
- `cd apps/desktop && node --input-type=module -e "import {parse} from 'yaml'; import {readFileSync} from 'node:fs'; console.log(Object.keys(parse(readFileSync('../../.github/workflows/ci.yml','utf8')).jobs))"` -- expected: YAML valide, `[ 'go', 'windows', 'docker', 'desktop' ]`
- recherche de fichiers `*.go` sous `apps/desktop` -- expected: aucun

**Manual checks (if no CLI):**
- Relecture ligne à ligne de `src-tauri/**` (API Tauri 2.13, emprunts, `Send` des fermetures, `#[cfg(windows)]`) et de `e2e/**` : ne tournent qu'en CI.
- Contrôle manuel différé (fondateur) : icône et menu dans la zone de notification sur un Windows et un Linux réels.

## Auto Run Result

Status: in-review

- Résumé : `apps/desktop` (coque Tauri v2, interface React/TypeScript, client généré du contrat local, proxy du mode navigateur, e2e Playwright), catalogue `i18n/*/desktop.json` en trois langues, job de CI `desktop` ; le Démon expose `display_name` et `offline` dans `GET /v1/status`. Statut laissé `in-review` à la demande du coordinateur, qui posera `built` après une CI verte.
- Fichiers : `apps/desktop/**` (application, coque, scripts, tests, e2e) ; `contracts/localapi/localapi-v1.yaml` (deux champs ajoutés) ; `internal/client/daemon/{daemon.go,sync.go,sync_test.go}` et `internal/client/localapi/localapi_test.go` (champs et tests) ; `i18n/{en,fr,es}/desktop.json` (textes) ; `.github/workflows/ci.yml` (job `desktop` ajouté, autres jobs intacts) ; `.gitignore` (sorties npm, Vite, cargo, Playwright) ; `go.mod` (directive `ignore` de `node_modules`).
- Revue : 16 constats ; 11 corrigés en 10 correctifs (1 high, 6 medium, 3 low ; deux constats partagent une même cause), 1 reporté (`Cargo.lock`), 4 rejetés (SIGKILL, course addr/token, squelette de liste : low non rentables ; versions inexistantes : faux, vérifié).
- Revue de suivi recommandée : oui. Correctifs appliqués, par entrée : 1 high, 6 medium, 3 low. Risque non vérifié : la coque Rust, y compris les commandes `quit_in_window` et `quit` ajoutées à la revue, et l'e2e n'ont jamais été compilés ni lancés ; la première CI `desktop` est leur vraie vérification.
- Vérifications : `gofmt -l .` vide ; `go vet ./...` et `GOOS=windows go vet ./...` sans diagnostic ; `go mod tidy -diff` vide ; `CGO_ENABLED=0 go build ./...` et les trois compilations croisées réussies ; `npm ci` sans changement du lock ; génération identique octet pour octet ; `tsc`, ESLint sans diagnostic ; Vitest 131 tests verts ; `vite build` ; YAML de `ci.yml` valide (`go`, `windows`, `docker`, `desktop`) ; serveur Vite avec le proxy (503, 404, 403 attendus) ; `playwright test` : 3 tests sautés sans binaires ; aucun `.go` suivi sous `apps/desktop`. Non lancés ici (Defender, absence de Rust) : `go test`, `cargo test`, `tauri build`, e2e Chromium.
- Risques résiduels : `Cargo.lock` à commiter depuis l'artefact ; client à régénérer (`npm run generate`) si les stories 3.1 ou 7.1 changent le contrat local ; contrôle manuel de l'icône et du menu sur un Windows et un Linux réels ; `go.mod` touché par une ligne `ignore` (conflit possible avec une autre construction qui ajoute des dépendances).
