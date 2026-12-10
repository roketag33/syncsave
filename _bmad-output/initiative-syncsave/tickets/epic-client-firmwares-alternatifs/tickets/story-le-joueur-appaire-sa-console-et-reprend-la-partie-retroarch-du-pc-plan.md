---
title: 'Story 6.1 — Le joueur appaire sa console et reprend la partie RetroArch du PC'
type: feature
ticket: '1'
created: '2026-12-10'
status: built
baseline_revision: '477b196484a55d52343525d08bf4048cd938f203'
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
  - _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/tickets/story-le-joueur-appaire-sa-console-et-reprend-la-partie-retroarch-du-pc.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/catalog/adapter.schema.json
  - contracts/localapi/localapi-v1.yaml
  - cmd/syncsave/main.go
  - internal/client/daemon/prepare.go
  - .github/workflows/ci.yml
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E06-REQ-01, E06-REQ-02, E06-REQ-03, E06-REQ-04, E06-REQ-05, E06-REQ-06, E06-REQ-07, E06-REQ-08, E06-REQ-09, E06-REQ-10, E06-REQ-11, E06-REQ-12, E06-REQ-13, E06-REQ-14, E06-REQ-15, E06-REQ-16, E06-REQ-17, E06-REQ-18, E06-REQ-19, E06-REQ-20, E06-REQ-21, E06-REQ-22, E06-REQ-23, E06-REQ-24, E06-REQ-25, E06-REQ-26, E06-REQ-27, E06-REQ-28, E06-REQ-29, E06-REQ-30, E06-REQ-31 ; INV-13, INV-14, INV-16, INV-20 ; OKR-5

**Problem:** Le Démon ne tourne ni ne se reconnaît sur une console muOS : pas de cible ARM en CI, pas de paquet, pas de racines RetroArch propres au firmware, pas d'écrans console (appairage, accueil, porte) et TLS échoue sur une console qui démarre en 1970.

**Approach:** Étendre de façon additive le catalogue (firmwares reconnus par marqueurs, racines par firmware), faire suivre ces racines par la détection ; ajouter au Démon l'alias `retroarch` de prepare/finish, l'heure du Service gardée, TLS à l'heure bornée et la mesure OKR-5 ; écrire en Go pur une interface console 640 × 480 (rendu en mémoire, framebuffer, evdev) cliente de l'API locale ; produire le paquet muOS depuis `packaging/cfw/muos/` et compiler linux/arm64 et linux/arm v7 en CI.

## Boundaries & Constraints

**Always:** INV-13 (chaque texte console en en/fr/es dans `i18n/`) ; INV-14 (RetroArch de muOS trouvé sans chemin saisi) ; INV-16 (aucune horloge d'appareil pour décider, trier ou mesurer ; seule exception : `tls.Config.Time` à l'heure bornée = max(heure système, date de construction, dernière heure du Service), via `licence.BoundedNow`) ; INV-20 (appairage par code, aucun mot de passe). Aussi INV-1, INV-2 : aucun save state ni ROM dans une Version ; les ROM sont lues seulement pour l'empreinte. INV-3 : aucune écriture partielle dans les dossiers de RetroArch (fsx, AD-07). Code et commentaires en anglais ; aucun jeton, Code d'appairage ni chemin personnel dans les journaux. `CGO_ENABLED=0` partout ; aucun moteur web.

**Never:** hors réseau à la porte (`gate.offline`), envoi à l'extinction, rattrapage, conflit à la porte (6.2) ; historique, réglages, licence sur console (6.3) ; mise à jour signée (6.4) ; KNULLI. Ne pas modifier un fichier du firmware ni un réglage de RetroArch ; les accroches agissent seulement depuis le dossier de l'application et son script d'init. Ne pas toucher au moteur, aux Conflits ni à l'historique de E02. `syncsave enroll` reste tel quel. Aucun chemin muOS codé en dur dans le Démon (ils vivent dans le catalogue ; seul le paquet porte les siens). Ne jamais lancer `go test`, `go run` ni un binaire construit sur ce poste (règle Defender) : les tests s'écrivent et tournent en CI.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E06-REQ-07, E06-REQ-09 | muOS, une carte SD | arborescence simulée : `{ROOTFS}/opt/muos`, `mnt/mmc/MUOS/save/file/Snes9x/Jeu.srm`, ROM `mnt/mmc/ROMS/SFC/Jeu.sfc` ; Getenv `SYNCSAVE_ROOTFS`=tmp | firmware `muos` ; Sauvegarde sous la clé `rom-hash` de la ROM, méthode `auto`, sans `link` | marqueur absent : aucun firmware, racines Linux génériques seules |
| E06-REQ-10 | deux cartes SD | sauvegardes sous `run/muos/storage/save/file` (stockage déclaré), puis variante sans `run/` avec `mnt/sdcard/MUOS/save/file` | trouvées à chaque emplacement, `run/muos/storage` essayé d'abord | — |
| E06-REQ-08 | catalogue sans `firmwares` ni `firmware_roots` | catalogue v0 actuel | lu comme avant ; valide contre le schéma | catalogue avec un firmware inconnu dans `firmware_roots`, ou un modèle qui atteint la liste de refus : refusé |
| E06-REQ-11 | save states et ROM à côté | `save/state/Jeu.state0`, `Jeu.state.auto`, ROM dans `save/file` | aucune Version ne contient de save state ni de ROM | — |
| E06-REQ-04, E06-REQ-05 | Démon dans le dossier d'application | `SYNCSAVE_APP_DIR`=`…/MUOS/application/SyncSave`, `syncsave.conf` avec `server=` | `state.json` sous `<app>/state` ; `account join` sans `--server` prend l'adresse du fichier | chmod refusé (exFAT) : ignoré, journalisé sans chemin |
| E06-REQ-12, E06-REQ-18 | premier lancement | Status `enrolled=false` | ECR-40 : `account.join` (focus) puis `account.start`, rien d'autre | — |
| E06-REQ-13, E06-REQ-14 | code affiché | StartJoin → `K7QD-4MXP`, 600 000 ms | code en grand, compte à rebours `9:59`, QR = `pair_url` sans le code | — |
| E06-REQ-15 | X ou expiration | X pressé ; ou compte à rebours à 0 | CancelJoin + StartJoin (X) ; JoinStatus immédiat (expiration) ; nouveau code affiché | — |
| E06-REQ-16 | Wi-Fi coupé | StartJoin ou JoinStatus → `service_unreachable` | message Wi-Fi d'ECR-40 ; A réessaie | — |
| E06-REQ-17 | appairage abouti | JoinStatus `linked` | « Console reliée à votre compte. » puis accueil | — |
| E06-REQ-19 | accueil, 9 jeux | Games + Status | 6 lignes visibles, état global, Wi-Fi, « Synchroniser maintenant » | — |
| E06-REQ-20, E06-REQ-23 | accroche autour d'un faux RetroArch | script d'enveloppe | `prepare retroarch` avant, RetroArch lancé, `finish retroarch` en arrière-plan après | prepare en échec : le jeu démarre quand même |
| E06-REQ-21 | Service lent 2 s | prepare bloqué 2 s, horloge simulée | rien à 0,9 s ; `gate.fetching` dessiné dès 1 s | — |
| E06-REQ-22 | Service lent 12 s | prepare bloqué | à 10 s la porte rend la main, issue `unverified` ; Démon : Binding `unverified` | — |
| E06-REQ-24 | TLS, horloge à 1970 | WallClock 1970, BuildTime 2020-01-01, LastServiceTime 2021-06-01, certificat valide 2021-01-01 → 2022-01-01 | la requête TLS réussit | sans LastServiceTime : échec TLS (preuve que l'heure bornée sert) |
| E06-REQ-25, E06-REQ-26 | heure du Service | réponse avec `Date` | `last_service_time` avance (jamais en arrière) ; aucune Version triée ni décidée sur elle | `Date` illisible : ignorée |
| E06-REQ-27, E06-REQ-28, E06-REQ-30 | chaque écran en en/fr/es, deux dispositions | rendu en mémoire | aucune clé manquante ; aucun texte < 20 px ; barre d'aide : X (nintendo) / Y (xbox) pour « nouveau code » | — |
| E06-REQ-31 | OKR-5 | premier lancement à 10 s de boot, première synchro réussie à 105 s, même boot_id | `first_sync_duration_ms` = 95000 dans `state.json`, rien envoyé | boot_id différent : `first_sync_interrupted`, jamais complété |
| INV-3 | Wi-Fi coupé pendant une récupération | Service qui coupe le flux au milieu de l'archive | aucun fichier partiel dans les dossiers de RetroArch ; le `.srm` reste intact | — |

</intent-contract>

## Code Map

- `catalog/v0/catalog.json` -- ajouter `firmwares` (muos, os linux, marqueur `{SYNCSAVE_ROOTFS}/opt/muos`) et, sur chaque Adaptateur `retroarch_rom`, `firmware_roots.muos` : `{SYNCSAVE_ROOTFS}/run/muos/storage`, `{SYNCSAVE_ROOTFS}/mnt/sdcard/MUOS`, `{SYNCSAVE_ROOTFS}/mnt/mmc/MUOS`, chacun `save_layout: "save/file"`, `content: ["{SYNCSAVE_ROOTFS}/mnt/mmc/ROMS", "{SYNCSAVE_ROOTFS}/mnt/sdcard/ROMS"]`. Garder `catalog_version` (le catalogue embarqué n'est pas signé ; vérifier `catalog/catalog.go` et `cmd/catalog-tool`).
- `internal/core/adapters/adapters.go` -- `Catalog.Firmwares []Firmware` (`id`, `os`, `markers`), `Adapter.FirmwareRoots map[string][]FirmwareRoot` (`root`, `save_layout`, `content`), tous `omitempty` ; valider : id de firmware connu, `root` par `rootPattern` + liste de refus, `save_layout` par `validateFolder`/règles retroarch, `content` par `rootPattern` sans liste de refus (ce sont des dossiers de ROM, lus pour l'empreinte seulement). `Parse` refuse déjà les champs inconnus : un vieux Démon refusera un catalogue reçu porteur des champs neufs ; c'est attendu (`min_daemon_version`).
- `contracts/catalog/adapter.schema.json` -- décrire les deux champs, facultatifs ; le test de contrat existant (`internal/contracttest`, chercher `adapter.schema`) doit valider l'ancien et le nouveau catalogue.
- `internal/core/detect/detect.go`, `retroarch.go` -- `Env.Firmware string` ; `Firmware(c, env) string` (premier firmware dont un marqueur existe, `os` = `env.OS`) ; `findRoot` essaie `FirmwareRoots[env.Firmware]` avant `RootTemplates`, et rend la mise en page et les dossiers de contenu ; `scanRetroArch`/`readRetroRoot` prennent la mise en page de la racine retenue (clé du cache `roots` inchangée : elle contient déjà la mise en page) et une liste de dossiers de contenu (`rgui_browser_directory` d'abord, puis ceux du firmware), indexés avec les bornes actuelles.
- `internal/client/daemon/daemon.go` -- `Config.Getenv` enveloppé : sous `GOOS=linux`, `SYNCSAVE_ROOTFS` vide vaut `/` ; le firmware est calculé à chaque détection (`detectRaw`) et journalisé (`firmware`, jamais un chemin) ; `ScanResult.Firmware string \`json:"firmware,omitempty"\`` ; `StatusResult.Enrolled bool \`json:"enrolled"\`` (`sync.go:170`). Client HTTP : si `cfg.HTTPClient` est nil, `service.NewHTTPClient()` ; puis, si son Transport est un `*http.Transport`, le cloner et poser `TLSClientConfig.Time = o.boundedNow` (sinon laisser tel quel). `o.boundedNow` = `licence.BoundedNow(cfg.WallClock(), cfg.BuildTime, dernière heure du Service connue en mémoire)`.
- `internal/client/service/service.go` -- `Client.OnServiceTime func(time.Time)` appelé pour chaque réponse dont l'en-tête `Date` se lit (`http.ParseTime`) ; `NewHTTPClient` inchangé.
- `internal/client/daemon/` (`newClient`, `anonymous`, `save` à `daemon.go:585`) -- `newClient` et `anonymous` posent `OnServiceTime` vers un maximum gardé sous mutex ; `o.save` fusionne ce maximum dans `st.LastServiceTime` s'il est plus grand (format `licence.FormatTime`) ; il nourrit aussi `o.boundedNow`. Lire `licence_test.go` et les tests qui fixent `LastServiceTime`/`WallClock` : le serveur de test pose un `Date` réel ; ajuster sans affaiblir une assertion si un test en dépend.
- `internal/client/daemon/prepare.go`, `sync.go` (`Prepare`, `Finish`, `run`, `collect` l. 427, `openSessions`, `closeSessions`) -- alias `retroarch` (constante dans `adapters`, ex. `RetroArchGroup = "retroarch"`) : tous les Adaptateurs `retroarch_rom` ; source = membre du groupe ; sessions ouvertes et fermées par Adaptateur membre. Un id exact garde la priorité ; nom inconnu : `unknown_adapter` comme avant.
- `internal/client/daemon/` (nouveau `firstsync.go`) + `internal/client/state/state.go` -- `Config.BootTime func() (time.Duration, error)` et `Config.BootID func() string` (Linux : `readBootTime` de `catalogclock_linux.go` et `/proc/sys/kernel/random/boot_id` ; ailleurs : horloge du processus et un id tiré au démarrage du processus). `Ops.MarkFirstLaunch(ctx)` : si pas de compte et pas de `first_launch`, enregistre `{boot_id, since_boot_ms}`. Dans `run`, après `settle`, si `o.fresh` et compte présent et mesure absente : même boot → `first_sync_duration_ms` ; autre boot → `first_sync_interrupted: true`. Champs neufs de `State`, `omitempty`.
- `cmd/syncsave/main.go` -- `runDaemon` appelle `ops.MarkFirstLaunch` ; `stateDir` : sans drapeau ni `SYNCSAVE_STATE_DIR`, si `SYNCSAVE_APP_DIR` est posé → `<app>/state`, protection au mieux (erreur journalisée sans chemin) ; `printScan` affiche le firmware reconnu ; aide `usage` et commentaire d'en-tête mis à jour (console, alias retroarch).
- `cmd/syncsave/account.go` -- `account join`/`start` : `--server` vide → `server` de `<SYNCSAVE_APP_DIR>/syncsave.conf` ; sinon l'erreur actuelle.
- `cmd/syncsave/console.go` (nouveau) -- `syncsave console` (l'application : `localapi.Dial` sur le dossier d'état, attend jusqu'à 10 s `localapi.addr` d'un Démon lancé par le script) et `syncsave console gate <emulator>` (porte : exécuteur de `executor()`, Prepare sous la porte de la console, toujours code 0 pour que le jeu démarre). Hors Linux : erreur claire, code 1.
- `internal/client/console/` (nouveau paquet) -- `config.go` (lecture de `syncsave.conf` : `server`, `pair_url` défaut `<server>/pair`, `button_layout` nintendo|xbox défaut nintendo, `lang` défaut en ; clés `key_*` facultatives pour l'evdev) ; `render.go` (canevas `image.RGBA` 640 × 480, police Go Regular embarquée via `golang.org/x/image/font/gofont/goregular` + `opentype`, corps 24 px, titres plus grands, code en grand ; journal des textes dessinés `{key, text, px}` pour les tests) ; `qr.go` (`rsc.io/qr`, modules dessinés en carrés pleins) ; `screens.go` (ECR-40 accueil sans compte, code, Wi-Fi, reliée ; ECR-41 accueil ; ECR-42 `gate.fetching`) ; `app.go` (machine d'état pilotée par événements de boutons et une horloge injectée, interface étroite `API` satisfaite par `*localapi.Client` : `Status`, `Games`, `Sync`, `StartJoin`, `JoinStatus`, `CancelJoin`, `CreateAccount`) ; `gate.go` (`RunGate(ctx, clock, prepare, show)` : rien avant 1 s, `gate.fetching` ensuite, fin à 10 s avec issue `unverified`) ; `buttons.go` (positions est/sud/nord/ouest → libellés selon la disposition) ; `fb_linux.go` (`/dev/fb0`, géométrie lue dans `/sys/class/graphics/fb0/{bits_per_pixel,stride,virtual_size}`, 16 ou 32 bpp) ; `input_linux.go` (`/dev/input/event*`, taille de `input_event` selon `unix.Timeval`, `BTN_SOUTH/EAST/NORTH/WEST`, croix par `ABS_HAT0X/Y` ou `BTN_DPAD_*`) ; `wifi_linux.go` (`/sys/class/net/*/operstate` des interfaces `wl*`) ; stubs `_other.go`.
- `i18n/{en,fr,es}/console.json` (nouveaux) -- clés de l'UX : `account.join`, `account.start`, `pairing.show`, `gate.fetching`, `state.*` existent déjà dans `desktop.json` (ne pas les redéfinir : une clé dans deux fichiers d'une langue fait échouer le contrôle) ; préfixe `console.` pour le reste (titre « Relier cette console », « Expire dans {time} », message Wi-Fi d'ECR-40, « Console reliée à votre compte. », « Synchroniser maintenant », Wi-Fi activé/coupé, « Chargement… », libellés de la barre d'aide). Variables identiques dans les trois langues (`{product}`, `{url}`, `{time}`, `{n}`). Vérifier avant d'ajouter qu'aucune clé n'existe déjà.
- `packaging/cfw/muos/` (nouveau) -- `mux_launch.sh` (en-têtes `# HELP:`/`# ICON:` de muOS ; exporte `SYNCSAVE_APP_DIR`, lance `syncsave daemon` s'il ne tourne pas, puis `syncsave console`) ; `init/syncsave-init.sh` (au démarrage : lie par `mount --bind` le vrai RetroArch vers `<app>/run/retroarch.real` puis l'enveloppe par-dessus le chemin déclaré dans `syncsave.conf`, rien d'écrit hors du dossier de l'application) ; `hooks/retroarch-wrapper.sh` (`syncsave console gate retroarch || true`, exécute le vrai RetroArch avec ses arguments, puis `syncsave finish retroarch` en arrière-plan) ; `syncsave.conf.tmpl` ; `muos.go` (paquet Go : `Build(w, Options{Binary, Version, ServerURL, PairURL})` écrit un zip dont les chemins sont `mnt/mmc/MUOS/application/SyncSave/...` et `mnt/mmc/MUOS/init/syncsave-init.sh`, fichiers embarqués par `//go:embed`, modes 0755 pour les scripts et le binaire) ; `build/main.go` (`go run ./packaging/cfw/muos/build -bin … -server … -out SyncSave-<v>-arm64.muxzip`) ; `muos_test.go`.
- `.github/workflows/ci.yml` -- dans l'étape build : `GOOS=linux GOARCH=arm64` et `GOOS=linux GOARCH=arm GOARM=7` de `./cmd/syncsave` ; étape neuve : binaire arm64 dans un fichier, paquet muOS construit avec l'adresse de test `https://syncsave.test`, `sudo apt-get install -y qemu-user-static`, `qemu-aarch64-static ./syncsave-arm64 version`, puis `GOARCH=arm64 go test -exec qemu-aarch64-static ./internal/client/console/... ./internal/core/detect/... ./packaging/cfw/muos/...`.
- `internal/e2e/` (nouveau `muos_test.go`) -- modèle : `retroarch_test.go` (`TestE2ERetroArchAcrossWindowsAndEmuDeck`) et `accounts_test.go` (`newAccount`).
- Réutiliser sans réécrire : `daemon.Ops.StartJoin/JoinStatus/CancelJoin/CreateAccount/Pair` (7.1) ; `GateTimeout` 10 s et l'état `unverified` de `run` ; `licence.BoundedNow` ; `fsx` pour l'écriture ; `localapi.Dial`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/adapters/adapters.go`, `contracts/catalog/adapter.schema.json`, `catalog/v0/catalog.json` -- firmwares et racines par firmware, validation, schéma -- E06-REQ-07, E06-REQ-08 ; chemins muOS dans le catalogue (AD-09)
- [x] `internal/core/detect/detect.go`, `retroarch.go` + tests sous `testdata/muos-*` ou construits en `t.TempDir()` -- reconnaissance du firmware, racines et contenu par firmware -- E06-REQ-07, E06-REQ-09, E06-REQ-10, E06-REQ-11
- [x] `go.mod`, `go.sum` -- `golang.org/x/image` et `rsc.io/qr` (pur Go), puis `go mod tidy` -- police et QR sans cgo
- [x] `internal/client/service/service.go` + test -- `OnServiceTime` sur l'en-tête `Date` -- E06-REQ-26
- [x] `internal/client/daemon/*`, `internal/client/state/state.go` + tests -- Getenv `SYNCSAVE_ROOTFS`, firmware, `Enrolled`, `Firmware`, TLS à l'heure bornée, heure du Service, alias `retroarch`, mesure OKR-5, coupure au milieu d'un téléchargement -- E06-REQ-07, E06-REQ-20, E06-REQ-22 à E06-REQ-26, E06-REQ-31, INV-3
- [x] `contracts/localapi/localapi-v1.yaml` -- `enrolled` (requis) dans `StatusResult`, `firmware` (facultatif) dans `ScanResult` ; description du prepare et du finish : l'alias `retroarch` -- contrat additif ; le client de bureau est régénéré après coup par l'orchestrateur (ne pas lancer npm)
- [x] `internal/client/console/*` + tests de rendu en mémoire et de machine d'état -- E06-REQ-12 à E06-REQ-19, E06-REQ-21, E06-REQ-22, E06-REQ-27 à E06-REQ-30
- [x] `i18n/{en,fr,es}/console.json` -- textes des écrans -- E06-REQ-27, INV-13
- [x] `cmd/syncsave/main.go`, `account.go`, `console.go` + tests (`main_test.go` style, `deps`) -- dossier d'application, adresse lue, commandes console, MarkFirstLaunch, aide -- E06-REQ-04, E06-REQ-05, E06-REQ-20, E06-REQ-23
- [x] `packaging/cfw/muos/*` + `muos_test.go` -- paquet, accroches, liste de fichiers bornée ; test de l'enveloppe avec un faux `syncsave` et un faux RetroArch en `sh` (sauter le test si `sh` manque, Windows) -- E06-REQ-03, E06-REQ-06, E06-REQ-20, E06-REQ-23
- [x] `internal/e2e/muos_test.go` -- console muOS simulée `account join`, PC `pair`, `Prepare("retroarch")` écrit la sauvegarde du PC, WallClock 1970 -- Verify de la story
- [x] `.github/workflows/ci.yml` -- compilations ARM, paquet, qemu -- E06-REQ-01, E06-REQ-02

**Acceptance Criteria:**
- E06-REQ-01: WHEN `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/syncsave` and `GOARCH=arm GOARM=7` run, the build shall produce both binaries without error.
- E06-REQ-29: WHEN the imports of `internal/client/console` are listed, the list shall contain no cgo package and no web engine.
- E06-REQ-06: WHEN the muOS package is built, every file of the archive shall lie under `mnt/mmc/MUOS/application/SyncSave/` or be `mnt/mmc/MUOS/init/syncsave-init.sh`.
- E06-REQ-25: WHEN the Daemon sorts or decides on Versions, it shall not read the bounded time ; only `tls.Config.Time` and the licence read it.
- OKR-5: WHEN the first sync succeeds 95 s of boot time after the first launch, `state.json` shall hold `first_sync_duration_ms: 95000` and no request shall carry it.
- AD-03: WHEN `syncsave console` runs, it shall reach the Daemon only through the local API.

## Implementation Notes

- Détection : `detect.Firmware` reconnaît le firmware par le premier marqueur existant ; `findRoot` essaie les `firmware_roots` du firmware (dans l'ordre du catalogue, première racine existante) avant les racines de l'OS ; la disposition et les dossiers de ROM de la racine firmware passent à la lecture de RetroArch (dossier de `retroarch.cfg` d'abord, puis ceux du firmware, index borné comme avant). `[HYPOTHÈSE : une racine firmware est retenue dès que son dossier existe, même sans save/file ; sur muOS, run/muos/storage pointe vers le stockage choisi.]`
- Démon : `SYNCSAVE_ROOTFS` vaut `/` sous Linux s'il n'est pas posé ; firmware journalisé par son id seul ; `ScanResult.Firmware`, `StatusResult.Enrolled`. Le client du Service vérifie TLS à l'heure bornée (`tls.Config.Time`), y compris pour les clients anonymes (compte, mises à jour). L'heure du Service vient de l'en-tête `Date` (`service.Client.OnServiceTime`), gardée en mémoire au maximum puis fusionnée dans `last_service_time` à chaque écriture de l'état, jamais en arrière. Le stockage WebDAV/Nextcloud garde son client (hors périmètre).
- Faux Service (`servicetest`) : chaque réponse porte `Date` = son horloge ; `CutNextBlob` coupe le flux au milieu de l'archive. Un test de licence attend désormais `last_service_time` = heure du faux Service (assertion renforcée).
- OKR-5 : `MarkFirstLaunch` (appelé par `syncsave daemon`) note boot_id et temps depuis le boot sur un appareil sans compte ; la première synchronisation qui atteint le Service complète `first_sync_duration_ms`, ou `first_sync_interrupted` si le boot a changé. Hors Linux : horloge du processus.
- CLI : `syncsave console` attend 10 s `localapi.addr` puis ne parle qu'à l'API locale ; `syncsave console gate <émulateur>` passe par `executor()` (Démon en cours ou verrou pris) et sort toujours en 0 ; hors Linux, erreur claire et code 1. `SYNCSAVE_APP_DIR` place l'état sous `<app>/state` (protection au mieux, journalisée sans chemin) et `account start/join` lit `server=` de `syncsave.conf`.
- Vérifié sur ce poste : gofmt, `go vet` (linux, windows, linux/arm64, linux/arm), `go mod tidy -diff`, `go mod verify`, compilations `CGO_ENABLED=0` (amd64, arm64, armv7, windows, serveur). Aucun test lancé ici (règle Defender) : la CI les exécute.

## Plan Change Log

- Alias `retroarch` : le catalogue avait déjà un Adapter d'id `retroarch` (cœur inconnu). `Catalog.Group("retroarch")` rend tous les Adapters `retroarch_rom`, dont celui-là : le groupe est un sur-ensemble, donc le nom désigne le groupe pour prepare et finish. Un prepare de groupe n'ouvre aucune session (comme un prepare de tous les émulateurs) ; un finish de groupe ne ferme ou n'enregistre que les membres à session ouverte, marqués par la boucle, ou qui ont envoyé quelque chose (OKR-3 : une partie, une session).
- Revue : l'enveloppe muOS lie le vrai RetroArch sur `run/real/retroarch` (nom de processus `retroarch` vu par le Démon, INV-3) ; le script d'init ne lie l'enveloppe que si elle et le binaire sont exécutables, et ne lance plus de Démon au démarrage (6.2) pour que `MarkFirstLaunch` note la première ouverture de l'application ; la porte donne à `Prepare` une échéance de 9 s ; l'écran Wi-Fi ne s'affiche que pour `service_unreachable` ; la clé du cache de RetroArch inclut les dossiers de ROM.
- Disposition Xbox : le bouton du haut (« nouveau code ») est le bouton nord dans les deux dispositions (X Nintendo, Y Xbox) ; les tests de la console ont été corrigés en ce sens.
- Test INV-3 de coupure nommé `TestNoOverwriteMuOSCutDownload` pour compter dans le contrôle CM-1 de la CI.

## Review Triage Log

Revue rapide, constats corrigés (orchestrateur, fin de construction le 2026-12-10) :
- haut, INV-3 : le vrai RetroArch était lié sur `run/retroarch.real`, invisible pour la liste des processus ; il est lié sur `run/real/retroarch` ;
- moyen : l'enveloppe n'est liée que si elle et le binaire sont exécutables (carte exFAT ou `noexec`) ;
- moyen, OKR-5 : le script d'init ne lance plus de Démon (Démon de fond : story 6.2) ;
- moyen, E06-REQ-22 : `Prepare` borné à 9 s sous la porte de 10 s ;
- moyen, OKR-3 : un prepare de l'alias `retroarch` n'ouvre pas de session ; un finish ne compte que les Adaptateurs actifs ;
- bas : clé du cache de détection avec les dossiers de ROM ; message Wi-Fi réservé à `service_unreachable` ; commentaires en anglais ; identifiants de traçabilité ; valeurs du test OKR-5.
Différé : le test e2e appelle les opérations du Démon plutôt que les commandes de la ligne Verify ; aucune vérification qu'aucun corps de requête ne porte `first_sync` (servicetest n'enregistre pas les corps).

## Design Notes

- **Variable `SYNCSAVE_ROOTFS`** : les modèles de racine exigent `{VAR}/…` ; un firmware déclare donc ses chemins absolus sous `{SYNCSAVE_ROOTFS}`, que le Démon fait valoir `/` sur Linux quand l'environnement ne le pose pas. Les tests le pointent sur `t.TempDir()`. `filepath.Clean` ramène `//run` à `/run`.
- **Racine de firmware** : objet plutôt que chaîne, car muOS range ses `.srm` sous `save/file/<cœur>` (pas `saves`) et ses ROM sous `ROMS/` sans `retroarch.cfg` utile ; sans `content`, la console nommerait le jeu par son nom de fichier et ne rejoindrait jamais la clé `rom-hash` du PC.
  ```json
  "firmware_roots": { "muos": [
    { "root": "{SYNCSAVE_ROOTFS}/run/muos/storage", "save_layout": "save/file",
      "content": ["{SYNCSAVE_ROOTFS}/mnt/mmc/ROMS", "{SYNCSAVE_ROOTFS}/mnt/sdcard/ROMS"] } ] }
  ```
- **Disposition des boutons** : les actions se lient aux positions physiques (est, sud, nord, ouest) ; la disposition donne le libellé. Nintendo : est=A, sud=B, nord=X, ouest=Y ; Xbox : sud=A, est=B, ouest=X, nord=Y. Valider = libellé A, retour = B, nouveau code = bouton du haut (X ou Y).
- **Porte** : l'issue est rendue par `RunGate` ; la porte n'empêche jamais le lancement (code 0). Le Démon borne déjà ses appels à 10 s (`GateTimeout`) ; la porte de la console borne aussi son attente à 10 s sur son horloge injectée et annule le contexte.
- **Rendu testable** : chaque écran est une fonction pure `(Model, lang, layout) → *image.RGBA + []DrawnText`. Les tests vérifient les clés, la taille en pixels de chaque texte (≥ 20), le focus, les libellés de la barre d'aide, et que les modules du QR dessinés égalent `qr.Encode(pair_url)` (pas de décodeur pur Go dans les dépendances : écart assumé, `[HYPOTHÈSE]`).
- Hypothèses à garder dans le code et à reporter : chemins et marqueur muOS, format `.muxzip` (zip à chemins depuis `/`), mécanisme d'accroche par `mount --bind` depuis `MUOS/init`, URL `<server>/pair` de la saisie web (l'espace compte, 7.3, n'existe pas encore), disposition par défaut Nintendo ; tout est `[HYPOTHÈSE]`, à vérifier sur une vraie console.

## Verification

Ne lancer aucun test ni binaire sur ce poste (règle Defender) ; la CI exécute les tests.

**Commands:**
- `gofmt -l $(git ls-files '*.go') ; gofmt -l internal/client/console packaging/cfw/muos` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: succès (compile aussi les tests)
- `go mod tidy -diff` -- expected: aucune sortie
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o NUL ./cmd/syncsave` et `CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -o NUL ./cmd/syncsave` -- expected: succès
- `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o NUL ./cmd/syncsave` et `GOOS=linux GOARCH=amd64 go build -o NUL ./cmd/syncsave-server` -- expected: succès
- `GOOS=linux GOARCH=arm64 go vet ./internal/client/console/... ./packaging/cfw/muos/...` -- expected: succès (fichiers `_linux.go`)

**Manual checks (if no CLI):**
- Relire que chaque ligne de la matrice a un test nommé qui la couvre (la CI le lancera).
- Contrôle manuel différé, par le fondateur, sur une vraie console muOS : installer le paquet, appairer par le PC, lancer un jeu RetroArch et retrouver la partie.

## Auto Run Result

Status: built (en attente de la CI ; aucun test lancé sur ce poste, règle Defender).
Contrôles locaux : gofmt vide, go vet (linux, windows, linux/arm64 pour console et detect), go mod tidy -diff, go mod verify, CGO_ENABLED=0 go build ./... et ./cmd/syncsave pour linux/arm64.
Contrats changés : contracts/catalog/adapter.schema.json, contracts/localapi/localapi-v1.yaml ; i18n : console.json (en, fr, es) ; CI : compilations ARM, paquet muOS, tests arm64 sous qemu.
À vérifier sur une vraie console muOS : installation, affichage, manette, accroche devant RetroArch, reprise de la partie du PC, carte exFAT et deux cartes.
followup_review_recommended: true

## Revue de suivi (2026-12-10)

Revue critique après la fusion sur `main` (f6bc6d6), centrée sur la sécurité TLS, INV-3 sur la console, les scripts du paquet, la porte de 10 s, la voie unique de l'API locale, l'alias `retroarch` et la fragilité des tests en CI. Aucun test ni binaire lancé sur ce poste (règle Defender) : les tests écrits tournent en CI.

### Constats corrigés

- **Haut — script d'init, INV-3 et intégrité du firmware.** L'idempotence reposait sur `grep " $REAL " /proc/mounts`. Ce fichier échappe les espaces (`\040`) et montre les chemins résolus : si le témoin manquait, une seconde exécution faisait `: >"$REAL"` alors que `run/real/retroarch` était déjà lié, ce qui tronquait le vrai binaire de RetroArch à travers le montage (sur une racine inscriptible), puis liait l'enveloppe sur elle-même. L'enveloppe se relançait alors sans fin. Correction : le témoin est maintenant le contenu. Le crochet est en place si `run/real/retroarch` n'est pas vide (seul un montage le remplit) ou si le RetroArch déclaré est déjà l'enveloppe (`cmp`). Le fichier n'est créé que s'il manque, n'est jamais tronqué, et la liaison n'a lieu que s'il est vide. L'enveloppe refuse en outre de se lancer elle-même. Le script retire aussi les CR de `retroarch_bin`, car un `syncsave.conf` édité sous Windows rendait le crochet muet. `[HYPOTHÈSE : la busybox de muOS fournit cmp ; sans lui, le premier témoin protège seul.]` Tests : `TestInitScriptBindsOnceAndNeverWritesThroughTheHook` (faux `mount` et `umount`, chemin avec espace, CRLF, crochet déjà en place, seconde liaison en échec) et `TestRetroArchWrapperRefusesItself`.
- **Moyen — TLS, heure du Service sans plafond.** Tout en-tête `Date` d'une réponse TLS faisait avancer `last_service_time` pour toujours. Il suffisait d'un Service dont l'horloge saute, ou de quiconque détient une clé que l'heure bornée accepte encore, pour pousser l'heure bornée au-delà de tout certificat : la console ne joignait plus jamais le Service et sa licence paraissait expirée, sans retour possible. Le test existant `TestTLSAtTheBoundedTime` le montrait déjà sans le voir : son serveur répond `Date: 2026` avec un certificat qui expire en 2022. Correction (`service.plausibleServiceTime`) : sur TLS, une `Date` postérieure au `NotAfter` du certificat feuille vérifié est ignorée. HTTP en clair reste limité au loopback (`ValidateServerURL`). Seule une réponse dont la poignée de main a abouti fournit l'heure : aucune réponse non authentifiée, et rien avant la poignée de main. L'heure ne recule jamais (inchangé). Tests : `TestOnServiceTimeRefusesADatePastTheCertificate` (paquet `service`) et `TestServiceDatePastTheCertificateIsNotKept` (Démon : deux enrôlements de suite réussissent malgré une `Date` en 2030 ; une `Date` dans la validité est gardée).
- **Moyen — `syncsave console` et fichiers périmés de l'API locale.** Une console s'éteint en coupant le courant, si bien que `localapi.addr` et `localapi.token` du Démon précédent restent sur la carte. L'application les lisait aussitôt, avant que le Démon lancé par `mux_launch.sh` les réécrive, et gardait toute la session un port sans écoute ou un jeton refusé. Correction (`dialDaemon`) : les fichiers sont relus jusqu'à ce que le Démon réponde à `GET /v1/status`, dans la limite de 10 s. Une sonde qui a joint un Démon occupé et expire compte comme une réponse. Test : `TestConsoleIgnoresTheFilesOfAStoppedDaemon` (port fermé, jeton refusé, Démon qui répond, commande complète). L'API locale reste la seule voie de la console (AD-03).
- **Moyen — `mux_launch.sh` et fichier pid.** Le fichier `run/daemon.pid` survivait au redémarrage sur la carte. Après un reboot, son numéro désignait souvent un autre processus vivant : le Démon n'était plus lancé et l'application échouait au bout de 10 s. Correction : le Démon est lancé à chaque ouverture, et un second Démon sort aussitôt s'il trouve le verrou du dossier d'état pris. Test : `TestMuxLaunchStartsTheDaemonAndTheScreens` (pid périmé d'un processus vivant, chemin avec espace).
- **Moyen — alias `retroarch` dans `Launch` (`syncsave run --emulator retroarch`).** `Launch` résolvait le nom par `Lookup` vers l'Adaptateur générique d'id `retroarch`. Il ouvrait une session pour cet Adaptateur (OKR-3 faussé) et écartait les Conflits du vrai cœur de l'attente du choix (E04-REQ-103, E04-REQ-105). Décision : `Launch` résout le nom comme `Prepare` et `Finish` (`resolveAdapters`). L'alias couvre tous les Adaptateurs de RetroArch, n'ouvre aucune session, et filtre les Conflits sur ce groupe ; `adapter` reste `retroarch` dans la réponse. Test : `TestLaunchRetroArchAliasOnMuOS`. Contrat : description de `LaunchRequest` dans `contracts/localapi/localapi-v1.yaml`, reportée à la main dans `apps/desktop/src/api/generated/schema.ts`, faute de `node_modules` pour `npm run generate` : à confirmer par une régénération.

### Vérifié sans défaut

- INV-3 pendant le jeu : `procs` lit `/proc/<pid>/exe`. Le vrai RetroArch, lancé depuis `run/real/retroarch`, garde le nom de base `retroarch`, et l'enveloppe (`sh`) ne bloque pas la porte. `fsx` vérifie le processus avant de renommer. Un prepare passé son échéance n'écrit rien (`propagate`, `ctx.Err()`), y compris par l'API locale (`r.Context()`).
- La porte ne bloque jamais le jeu : avant `RunGate`, seulement des E/S locales (`lock.Acquire` non bloquant, `localapi.Dial` sans connexion). `Prepare` est borné à 9 s, la porte à 10 s, et la sortie vaut toujours 0. Avec un Démon figé (mutex tenu), le client abandonne à 9 s et le Démon n'écrit plus rien ensuite.
- Coupure au milieu d'un téléchargement : le `.fetch-*` temporaire est supprimé et aucun fichier partiel ne reste dans RetroArch.
- INV-16 : la mesure OKR-5 utilise `CLOCK_BOOTTIME` et l'identifiant de boot, l'application une horloge monotone. L'heure bornée ne sert qu'à TLS et à la licence.
- Constructeur `.muxzip` : entrées fixes et relatives, sans `..` ; modes 0755 et 0644 ; URL refusée si elle contient un caractère de contrôle (aucune injection de ligne dans `syncsave.conf`).
- Tests jugés fragiles par le constructeur : ils sont déterministes. La coupure de téléchargement ne dépend d'aucun délai (flux tronqué puis connexion fermée, sans nouvel essai dans la même passe). La durée d'appairage du test e2e suit l'horloge simulée, et le Service n'impose aucun intervalle de relève. Les seuils de 10 s de la porte suivent une horloge simulée (`gateClock`, `instantClock`) ; les gardes en temps réel ne servent que de filet.

### Restes (non corrigés)

- **Haut, décision de l'utilisateur — certificat renouvelé après la dernière heure vue.** Cas : une console sans horloge (1970) reste hors ligne plus longtemps que l'intervalle de renouvellement du certificat (60 jours avec Let's Encrypt), et son binaire est plus ancien que le renouvellement. L'heure bornée tombe alors avant le `NotBefore` du nouveau certificat : TLS échoue (« pas encore valide ») et aucune `Date` ne peut plus arriver. La console ne se synchronise plus, ni ne se met à jour (6.4). C'est la règle même d'E06-REQ-24. `[HYPOTHÈSE : vérifier la chaîne à max(heure bornée, NotBefore de la feuille), par VerifyConnection, ou choisir un certificat de longue durée sur roketlab ; à trancher par l'utilisateur.]`
- **Bas, inhérent — certificat expiré ou révoqué.** Une heure bornée figée accepte un certificat expiré depuis la dernière heure vue. Go ne vérifie ni OCSP ni CRL. Le plafond par `NotAfter` empêche seulement l'heure de dépasser un certificat accepté.
- **Bas — `Date` d'un client anonyme.** Pendant `account start` ou `join` vers une adresse saisie, la `Date` d'un serveur qui n'est pas encore le Service est retenue même si l'appairage échoue, désormais plafonnée par son certificat. `[HYPOTHÈSE : acceptable ; ne retenir que la Date du Service enrôlé si l'utilisateur le souhaite.]`
- **Bas — affichage de la porte.** `RunGate` appelle `show()` (ouverture du framebuffer et rendu) dans sa boucle : un framebuffer qui bloquerait retarderait la limite de 10 s. Ce n'est pas observé ; le passer dans une goroutine demande de revoir `TestGateShowsAfterOneSecond`.
- **Bas — prepare sauté.** Un `finish` en arrière-plan, exécuté dans son propre processus faute de Démon, tient le verrou : un jeu relancé aussitôt démarre sans prepare (la porte rend la main). Démon de fond : story 6.2.
- **Bas — journal du Démon.** `state/daemon.log` grossit sans rotation sur la carte SD.

### Journal

- 2026-12-10 : `config.user.toml` recréé ; lecture d'AGENTS.md, de la story, du plan et du code de la 6.1.
- Corrections : `internal/client/service/service.go`, `internal/client/daemon/launch.go`, `cmd/syncsave/console.go`, `packaging/cfw/muos/{mux_launch.sh,init/syncsave-init.sh,hooks/retroarch-wrapper.sh}`. Contrat : `contracts/localapi/localapi-v1.yaml` (description) et client de bureau reporté à la main. i18n inchangée.
- Tests ajoutés : `TestOnServiceTimeRefusesADatePastTheCertificate`, `TestServiceDatePastTheCertificateIsNotKept`, `TestLaunchRetroArchAliasOnMuOS`, `TestConsoleIgnoresTheFilesOfAStoppedDaemon`, `TestInitScriptBindsOnceAndNeverWritesThroughTheHook`, `TestRetroArchWrapperRefusesItself`, `TestMuxLaunchStartsTheDaemonAndTheScreens`.
- Contrôles locaux : `gofmt -l` vide ; `go vet ./...` (windows et linux) ; `GOOS=linux GOARCH=arm64 go vet` de console, detect, muos et cmd/syncsave ; `go mod tidy -diff` vide ; `CGO_ENABLED=0 go build ./...` ; compilations croisées linux/arm64, linux/arm v7 et serveur ; `sh -n` des trois scripts.
