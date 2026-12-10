---
title: "Story 5.1 — Un jeu lancé en mode Jeu démarre sur la dernière version et l'envoie après la sortie"
type: feature
ticket: '1'
created: '2026-12-10'
status: built
baseline_revision: '66fa74f830e0f93c22a8e4b1757d91ec0235e1e4'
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
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
  - _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/tickets/story-un-jeu-lance-en-mode-jeu-demarre-sur-la-derniere-version-et-l-envoie-apres-la-sortie.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E05-REQ-01, E05-REQ-02, E05-REQ-03, E05-REQ-04, E05-REQ-05, E05-REQ-06, E05-REQ-07, E05-REQ-08, E05-REQ-09, E05-REQ-10, E05-REQ-11, E05-REQ-12, E05-REQ-13, E05-REQ-14, E05-REQ-15, E05-REQ-16, E05-REQ-17, E05-REQ-18, E05-REQ-19, E05-REQ-20, E05-REQ-21, E05-REQ-22, E05-REQ-23, E05-REQ-24, E05-REQ-25, E05-REQ-26, E05-REQ-27, E05-REQ-28, E05-REQ-29, E05-REQ-30, E05-REQ-31, E05-REQ-32 ; INV-3, INV-9, INV-13, INV-16, INV-18 ; OKR-3, OKR-4

**Problem:** En mode Jeu du Steam Deck, rien ne relie un raccourci non-Steam à son émulateur ni n'appelle `prepare`/`finish` : le joueur part sur une sauvegarde périmée et sa partie ne part qu'au prochain passage du Démon ; aucun paquet SteamOS ni plugin Decky n'existe.

**Approach:** Ajouter au Démon la liaison d'un raccourci (lecture seule de `shortcuts.vdf`, comparaison de la commande au catalogue) exposée par l'API locale et la ligne de commande, une détection de veille pour la mesure OKR-4 et le rattrapage, l'unité systemd utilisateur `packaging/steamos`, et `apps/decky` : interface TypeScript (porte bornée à 10 s, sortie, réveil, toasts) et backend Python (installation du Démon, client de l'API locale), avec un Steam simulé dans les tests.

## Boundaries & Constraints

**Always:** INV-3 (une sortie hors réseau laisse la Version en `upload_pending`, jamais remplacée ni perdue) ; INV-9 (chaque échec à la sortie ou au rattrapage donne un toast) ; INV-13 (chaque texte du plugin a sa clé en en, fr, es dans `i18n/`) ; INV-16 (durées en horloge monotone ; une veille rend la mesure « interrompue », jamais complétée par l'heure système) ; INV-18 (sans choix, le jeu part sur la version du Deck et le Conflit reste ouvert). Le jeu démarre toujours au plus 10 s après le signal de lancement, même Démon arrêté, absent ou figé. Le Démon ne fait que lire les fichiers Steam. Le plugin ne lit ni n'écrit aucune sauvegarde ni dossier d'émulateur ; ses journaux ne portent ni le jeton de l'API locale ni un chemin personnel complet. Code et commentaires en anglais.

**Never:** modifier le moteur E02 (décision, Conflits, historique, file, nouvelle tentative 30 s), les codes d'erreur existants de l'API locale ou le sens actuel de `Catalog.Group` pour un id existant ; écrire dans `shortcuts.vdf` ou toute config Steam ; un script enveloppe autour de la commande du jeu ; toucher à la vraie arborescence Steam de l'utilisateur dans un test (données synthétiques dans `t.TempDir()` ou un dossier temporaire) ; le panneau, l'appairage, la modale de conflit et l'historique (5.2) ; l'écran de licence et l'espace compte (5.3) ; la publication dans la boutique Decky ; lancer localement `go test`, `go run` ou un binaire compilé.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E05-REQ-01, E05-REQ-02, E05-REQ-03 | unité SteamOS | `packaging/steamos/syncsave.service` | `systemd-analyze verify` passe ; `WantedBy=default.target`, `Restart=on-failure`, `ExecStart=%h/.local/bin/syncsave daemon` | CI échoue sinon |
| E05-REQ-04 | plugin sans Démon | HOME temporaire, faux `systemctl` qui enregistre ses arguments | binaire et unité copiés, `daemon-reload` puis `enable --now syncsave.service` | échec d'installation journalisé sans chemin complet |
| E05-REQ-05 | Démon déjà là | faux Démon HTTP qui répond à `/v1/status` avec `localapi.addr`/`localapi.token`, ou verrou `syncsave.lock` tenu | aucune copie, aucun `enable`, aucun second Démon | — |
| E05-REQ-06, E05-REQ-07 | API locale coupée | backend rend `unreachable` | toast `decky.toast.daemon_unreachable` ; le faux Steam relance le jeu | jamais d'exception qui bloque la porte |
| E05-REQ-08 | archive | construction CI | zip avec `plugin.json`, `package.json`, `main.py`, `py_modules/`, `dist/index.js`, `bin/syncsave` (linux/amd64), `bin/syncsave.service` | CI échoue si un élément manque |
| E05-REQ-09 | langue | faux Steam `spanish`, puis `german` | textes es, puis en | anglais à défaut |
| E05-REQ-10, E05-REQ-12 | liaison | faux `userdata/<id>/config/shortcuts.vdf` : Dolphin Flatpak, RetroArch EmuDeck, navigateur | `dolphin-emu` (3 Adaptateurs Dolphin), `retroarch` ; navigateur `linked: false` et aucune porte | VDF illisible → `linked: false`, journal sans chemin |
| E05-REQ-11 | identité | lancement `unAppID` 0, gameID 64 bits | session suivie par le gameID jusqu'au `finish` | — |
| E05-REQ-13, E05-REQ-15 | porte rapide | `prepare` en 300 ms | `prepare(adapter)` appelé ; ni modale ni toast ; jeu lancé | — |
| E05-REQ-14, E05-REQ-16 | porte lente | `prepare` sans réponse | modale `gate.fetching` à 1 s ; jeu lancé à 10 s au plus | `prepare` abandonné côté plugin |
| E05-REQ-17 | hors ligne | `prepare` rend `unverified`, cause `offline` | toast `gate.offline` ; jeu lancé | — |
| E05-REQ-18, E05-REQ-19, INV-18 | conflit sans choix | `prepare` rend `conflict` | jeu lancé sur la version du Deck ; après `finish`, `Conflicts` liste toujours le Conflit | — |
| E05-REQ-20 | mode de repli | faux Steam sans `CancelGameAction`/`RunGame` | `prepare` appelé sans retenir le jeu ; toast de conflit à la sortie | — |
| E05-REQ-21, E05-REQ-22 | sortie | fin de l'application, puis sortie par `TerminateApp` | `finish(adapter)` une seule fois par session | doublon de signaux ignoré |
| E05-REQ-23 | sortie en double | fin du processus détectée par `Tick`, puis `finish` | une seule nouvelle Version dans l'historique | — |
| E05-REQ-24 | aucune enveloppe | `shortcuts.vdf` synthétique avant/après installation | octets identiques | — |
| E05-REQ-25, E05-REQ-26, E05-REQ-29, INV-3 | rattrapage | sortie Service coupé (`upload_pending`), faux réveil, Service rétabli | `sync` demandé au réveil ; Version acceptée sans action ; toast `decky.toast.catchup_one` (« 1 sauvegarde envoyée ») | Version jamais perdue |
| E05-REQ-27, OKR-3 | session comptée | `prepare` puis `finish` sur le nom lié `dolphin-emu` | une session dans `StatusResult.Sessions` | — |
| E05-REQ-28, OKR-4, INV-16 | veille pendant la mesure | horloge de veille qui avance de 60 s de plus que la monotone entre la sortie et l'acceptation | `UploadDelay.Interrupted = true` | jamais l'heure système |
| E05-REQ-30, E05-REQ-31, INV-9 | échecs | `finish` rend `failed`, puis `conflict` | toast `decky.toast.upload_failed`, puis `decky.toast.conflict_next_launch` | — |
| E05-REQ-32 | succès | envoi réussi en 5 s, puis en 40 s | aucun toast, puis `decky.toast.uploaded` | — |

</intent-contract>

## Code Map

- `internal/client/daemon/launch.go:162` `adapterOfExecutable`, `:184` `executableName` -- appariement nom d'exécutable → Adaptateur par `Processes[GOOS]` ; à réutiliser ou étendre pour la liaison (ne retourne rien quand plusieurs Adaptateurs partagent un processus : `dolphin-emu` en a 3, `retroarch` 8).
- `internal/client/daemon/prepare.go:32` `Prepare`, `:47` `resolveAdapters`, `:240` `openSessions` (n'ouvre de session que si `len(only)==1`), `:339` `closeSessions` -- porte, sessions OKR-3.
- `internal/core/adapters/adapters.go:150-176` `RetroArchGroup`, `Catalog.Group` -- alias existant ; ne pas changer pour un id existant.
- `internal/client/daemon/sync.go:249` `Finish`, `:320` `run`, `:943` `enqueue` + `:991` `o.marks[id] = mark`, `:1398-1423` `accepted` (calcul d'`UploadDelay`), `:1795` `Tick`, `:1885` relance toutes les `retryEvery` (30 s) -- mesure OKR-4 et rattrapage.
- `internal/client/daemon/daemon.go:246-330` `Config` (`GOOS`, `Getenv`, `Clock`, `CatalogClock`, `BootTime`, `Processes`), `:486-560` valeurs par défaut, `:364` `marks` -- ajouter l'horloge de veille ici.
- `internal/client/daemon/catalogclock_linux.go` `readBootTime` (CLOCK_BOOTTIME, compte la veille), `newBootClock` ; `processClock` (`time.Since`, monotone, sans la veille).
- `internal/client/state/state.go:129` `UploadDelay{VersionID, DelayMS, Interrupted}`, `:162` `Session` -- état JSON (`DisallowUnknownFields`), pas de migration ; aucune migration SQL n'est nécessaire.
- `internal/client/localapi/localapi.go:63-105` `Routes()`, `:229+` handlers, `:467-512` prepare/finish/sync/status ; `launch_client.go` modèle de client ; `localapi_test.go:634` contrôle des routes contre le contrat.
- `contracts/localapi/localapi-v1.yaml` -- `PrepareRequest` l.2208, `SyncItem` l.2305, `StatusResult` l.2354, `UploadDelay` l.2494 ; codes d'erreur l.27-53.
- `cmd/syncsave/main.go:198` dispatch, `:459` `executor` (in-process `Ops` ou `localapi.Client`) ; `console.go:102` `runGate` et `internal/client/console/gate.go` `RunGate` (1 s / 10 s, n'attend jamais un Démon figé) -- modèle de la porte à imiter en TypeScript.
- `internal/e2e/e2e_test.go` `startService`, `svc.stop()/restart`, `newDaemonClock`, `fakeClock` ; `TestE2EOfflineFinishThenCatchUp` (l.392) ; `daemon/launch_test.go` (`TestE04REQ106…`, `TestE04REQ107…`) -- modèles de test.
- `internal/catalogtest`, `internal/synthtest` -- catalogue et fixtures synthétiques ; HOME et GOOS injectés par `Getenv`/`GOOS`, jamais `os.UserHomeDir`.
- `packaging/linux/syncsave.service` (`Restart=always`), `install-daemon.sh` (copie atomique, `systemctl --user daemon-reload/enable/restart`), `test-install.sh:143-171` (`systemd-analyze --user verify` avec repli) -- à imiter, pas à modifier.
- `i18n/i18n.go` (glob `<lang>/*.json`, `Check()` : une clé par langue dans un seul fichier, mêmes variables), `i18n/i18n_test.go` (vous en fr, tú en es, mots de marque interdits) ; `gate.fetching` vit dans `i18n/*/console.json`. Pluriels `_one`/`_other` avec `{n}`.
- `apps/desktop/src/i18n/index.ts` (traducteur maison, `Intl.PluralRules`), `vite.config.ts` (`fs.allow` vers la racine), `.node-version` 26.14.0, `eslint.config.js` -- modèles pour `apps/decky`. `npm run generate` régénère le client du bureau depuis le contrat.
- `.github/workflows/ci.yml` -- jobs `go`, `windows`, `desktop`, `package-linux` ; ajouter un job `decky`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/client/steam/` (nouveau paquet : `vdf.go`, `shortcuts.go`, tests) -- analyseur du `shortcuts.vdf` binaire (types 0x00 map, 0x01 chaîne, 0x02 int32, 0x08 fin ; clés insensibles à la casse : `appid`, `AppName`, `Exe`, `LaunchOptions`) ; `GameID(appid uint32) uint64 = uint64(appid)<<32 | 0x02000000` ; appid absent → `crc32(exe+appname) | 0x80000000` ; recherche en lecture seule dans `{HOME}/.steam/steam/userdata/*/config/` et `{HOME}/.local/share/Steam/userdata/*/config/` ; `Tokens(exe, options)` découpe façon shell (guillemets) -- base de la liaison.
- [x] `internal/client/daemon/shortcut.go` (+ test) -- `Ops.ResolveShortcut(ctx, gameID string) (ShortcutResult, error)` ; `ShortcutResult{GameID, Linked bool, Adapter string, Adapters []string, Name string}` ; pour chaque jeton dans l'ordre : nom de base en minuscules sans `.exe/.sh/.appimage` comparé à `Processes[linux]`, ou identifiant Flatpak comparé au segment `.var/app/<id>/` des racines linux ; nom rendu : l'id seul s'il y en a un, `retroarch` si tous sont `retroarch_rom`, sinon le nom de processus commun ; aucun → `Linked:false` ; GOOS autre que linux → `Linked:false` ; gameID non décimal → `invalid_request`.
- [x] `internal/client/daemon/prepare.go` -- `resolveAdapters` : si `Group(name)` est vide, accepter un nom de processus déclaré pour `cfg.GOOS` (tous les Adaptateurs qui le déclarent) ; une porte ou une sortie nommée par un alias qui couvre plusieurs Adaptateurs (`retroarch`, `dolphin-emu`) ouvre et ferme une seule session, clé = le nom demandé ; la fermeture par `Tick` (modeClosed par id) et le `finish` explicite ne comptent toujours qu'une session -- E05-REQ-27.
- [x] `internal/client/daemon/daemon.go`, `sync.go` -- `Config.SleepClock Clock` (compte la veille) : par défaut l'horloge de démarrage quand `Config.Clock` est l'horloge du processus, nil (détection coupée) quand un test injecte `Clock` sans `SleepClock` ; `marks` garde aussi l'instant sur `SleepClock` ; `accepted` marque `Interrupted` si l'écart (veille − monotone) dépasse 2 s ; `Tick` qui voit un tel écart depuis le tick précédent relance tout de suite le rattrapage, sans attendre 30 s -- E05-REQ-26, E05-REQ-28.
- [x] `internal/client/localapi/` (`localapi.go`, nouveau `shortcut.go`, client, tests) et `contracts/localapi/localapi-v1.yaml` -- `POST /v1/shortcuts/resolve`, operationId `resolveShortcut`, corps `{game_id: string}` (décimal 64 bits), réponse `ShortcutResult` (`game_id`, `linked`, `adapter`, `adapters`, `name`) ; pas d'inscription requise ; puis `npm run generate` dans `apps/desktop` et commit du client régénéré.
- [x] `cmd/syncsave/` (`shortcut.go`, `main.go`, test) -- sous-commande `syncsave shortcut <game-id>` par `executor` (AD-03) ; aide mise à jour.
- [x] `internal/e2e/decky_test.go` -- tests E05 : conflit à la porte puis `finish` → Conflit toujours ouvert (REQ-18/19) ; sortie Service coupé → `upload_pending`, Service rétabli, `Sync` → une Version envoyée comptée (REQ-25/26/29) ; tests `daemon` : `Tick` puis `finish` → une seule Version (REQ-23), session comptée sur `dolphin-emu` (REQ-27), veille simulée (REQ-28), liaison sur fausse arborescence (REQ-10/12).
- [x] `packaging/steamos/syncsave.service`, `packaging/steamos/build-plugin.sh`, `packaging/steamos/test-unit.sh` -- unité utilisateur (`Type=simple`, `ExecStart=%h/.local/bin/syncsave daemon`, `Restart=on-failure`, `RestartSec=5`, `WantedBy=default.target`) ; si le Démon sort sur un code dédié après une mise à jour, l'ajouter par `RestartForceExitStatus=` ; script qui assemble `SyncSave/` en zip ; script de vérification `systemd-analyze` repris de `packaging/linux/test-install.sh`.
- [x] `apps/decky/` -- `plugin.json` (sans drapeau `root`), `package.json` (Node 26.14.0, `@decky/ui`, `@decky/api`, `@decky/rollup`, React, TypeScript, Vitest, ESLint épinglés), `.node-version`, `rollup.config.js`, `tsconfig.json`, `eslint.config.js`, `vitest.config.ts`, `.gitignore` (`node_modules`, `dist`, `bin`), `main.py` (classe `Plugin` : `_main` → `ensure_daemon`, appelables `link_shortcut`, `prepare`, `finish`, `sync`), `py_modules/syncsave_decky/{localapi.py,setup.py}` (stdlib seule) -- plugin installable.
- [x] `apps/decky/src/` -- `steam.ts` (port `SteamPort` : `onLaunch`, `canDelay`, `cancel`, `run`, `onExit`, `onTerminate`, `onResume`, `language` ; implémentation réelle sur `SteamClient`), `backend.ts` (port `Backend` + implémentation `callable`), `gate.ts`/`controller.ts` (porte, sessions par gameID, sortie, réveil, toasts ; horloge injectée), `i18n.ts`, `index.tsx` (`definePlugin`, modale `gate.fetching`, `toaster`) -- logique testable sans Decky.
- [x] `apps/decky/src/*.test.ts`, `apps/decky/tests/test_*.py` -- un test par ligne de la matrice côté plugin (faux `SteamClient`, faux backend, horloge simulée ; faux `systemctl`, faux Démon HTTP, HOME temporaire) ; contrôle qu'aucun chemin d'émulateur (`.var/app`, `Emulation/saves`, `dolphin-emu/`) n'apparaît dans le code du plugin.
- [x] `i18n/{en,fr,es}/console.json`, `i18n/{en,fr,es}/decky.json` -- `gate.offline` (texte d'EXPERIENCE.md l.112-114) dans `console.json` ; `decky.json` : `decky.toast.daemon_unreachable`, `decky.toast.upload_failed`, `decky.toast.upload_pending`, `decky.toast.conflict_next_launch`, `decky.toast.uploaded`, `decky.toast.catchup_one`/`_other` (`{n}`), `decky.toast.catchup_failed` ; vous en fr, tú en es.
- [x] `.github/workflows/ci.yml` -- job `decky` (ubuntu-24.04) : Go, Node (`apps/decky/.node-version`), Python 3.11 ; `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o apps/decky/bin/syncsave ./cmd/syncsave` ; `npm ci`, `typecheck`, `lint`, `test`, `build` ; `python3 -m unittest discover -s apps/decky/tests -t apps/decky` ; `sh packaging/steamos/test-unit.sh` ; `sh packaging/steamos/build-plugin.sh` puis contrôle du contenu du zip ; artefact.

**Acceptance Criteria:**
- E05-REQ-08: WHEN la CI construit le plugin, the system shall produire un zip installable par l'installation manuelle de Decky.
- E05-REQ-10: WHEN `syncsave shortcut <game-id>` vise un raccourci Dolphin Flatpak synthétique, the system shall afficher l'Adaptateur lié, et `linked: false` pour un navigateur.
- OKR-3: WHEN `prepare` puis `finish` nomment `dolphin-emu`, `syncsave status` shall compter une session de jeu.
- Story: The plugin shall n'écrire dans ses journaux ni le jeton de l'API locale ni un chemin personnel complet.

## Implementation Notes

- Sessions de groupe : un nom qui couvre plusieurs Adaptateurs (`retroarch`, `dolphin-emu`) ouvre une session sous ce nom (`Ops.sessionName`) ; `Tick` regroupe les fermetures d'émulateur par session de groupe ouverte et ne compte qu'une session. Conséquence assumée : sur muOS, la porte de l'alias `retroarch` ouvre désormais une session `retroarch` (tests `muos_test.go` mis à jour) au lieu d'aucune.
- `ResolveShortcut` lit le catalogue par un instantané atomique (`catView`) sans prendre le verrou des opérations : la liaison répond pendant une synchronisation longue (délai `link` 3 s).
- Une porte abandonnée par le plugin n'écrit rien : `run` vérifie le contexte avant chaque écriture (4.3, E04-REQ-100) et répond `unverified` (`offline`), sans erreur (le retour anticipé ajouté par la 5.1 a été retiré par la revue de suivi).
- Veille : `SleepClock` (horloge de démarrage) comparée à l'horloge du processus ; écart ≥ 2 s → délai OKR-4 `interrupted`, et rattrapage immédiat au tick suivant.
- `[HYPOTHÈSE : le Démon sort en code 0 après une mise à jour (AD-24), sans code dédié ; l'unité SteamOS ajoute `RestartForceExitStatus=0` pour relancer le nouveau binaire avec `Restart=on-failure` ; un `systemctl stop` n'est jamais relancé.]`
- `[HYPOTHÈSE : le nom de plusieurs Adaptateurs est leur nom de processus commun (`dolphin-emu`) ou l'alias `retroarch` ; aucun champ ni alias n'est ajouté au catalogue.]`
- Tests Go écrits mais non exécutés sur ce poste (règle Defender) : ils tournent dans la CI.

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 9 findings — high 1, medium 4, low 4, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` Session `retroarch` : la clé de groupe égale l'id du générique ; `closedGroups` le ferme seul, perd la durée, et un `finish("retroarch")` peut compter une seconde session — vérifié dans `prepare.go` (`coversAdapter` exclut `key == id`) ; correctif envoyé à l'implémenteur, non encore intégré.
  - `[high]` `[patch]` La porte s'applique à tout lancement Steam (jeux natifs annulés puis relancés) — vérifié, `onLaunch` ne filtre pas le gameID ; correctif demandé : ignorer tout gameID dont les 32 bits bas ne valent pas `0x02000000`.
  - `[medium]` `[patch]` `PREPARE_TIMEOUT` fixe de 9,5 s après `link` : requête ouverte jusqu'à ~12,5 s, après le démarrage du jeu — correctif demandé : délai restant passé par le contrôleur.
  - `[medium]` `[patch]` Compte du rattrapage par `queue_length` lu avec 2 s de délai : toast rarement affiché — correctif demandé : compter aussi les éléments envoyés du résultat de sync, statut « avant » à 10 s.
  - `[medium]` `[patch]` `onResume` muet sur un échec autre que `unreachable` (INV-9) — correctif demandé : toast `decky.toast.catchup_failed`.
  - `[low]` `[patch]` `stop()` efface le plafond de 10 s : un jeu retenu peut ne jamais repartir si le plugin est déchargé — correctif direct demandé.
  - `[low]` `[patch]` Repli « seule session ouverte » sur tout `unAppID` inconnu — correctif demandé : repli seulement pour `unAppID` 0, plus le test E05-REQ-11.
  - `[low]` `[patch]` Texte de `decky.toast.conflict_next_launch` sans `{game}`, écart à EXPERIENCE.md l.195 — correctif demandé.
  - `[low]` `[patch]` Job CI `decky` sous Python 3.12 au lieu de 3.11 — correctif demandé : `actions/setup-python` 3.11.

## Design Notes

- **Liaison par le gameID.** Le plugin envoie le gameID 64 bits (chaîne décimale) ; le Démon retrouve l'`appid` 32 bits (`gameID >> 32`) dans `shortcuts.vdf`. `[HYPOTHÈSE : le nom lié d'un Adaptateur multiple est le nom de processus du catalogue, `dolphin-emu`, et non `dolphin` ; aucun champ ni alias n'est ajouté au catalogue, pour ne pas forcer un `min_daemon_version`.]`
- **Porte bloquante.** `[HYPOTHÈSE : retarder le lancement = `SteamClient.Apps.CancelGameAction(actionID)` au signal, puis `SteamClient.Apps.RunGame(gameID, "", -1, 100)` après la porte, avec un ensemble « relance » qui laisse passer le second signal ; sans ces fonctions, mode de repli. Sortie : `RegisterForAppLifetimeNotifications` (`bRunning` faux ; `unAppID` comparé à `gameID >> 32`, sinon la seule session ouverte) et enveloppe de `SteamClient.Apps.TerminateApp` pour le bouton Steam ; réveil : `SteamClient.System.RegisterForOnResumeFromSuspend` ; langue : `SteamClient.Settings.GetCurrentLanguage()` (`french` → fr, `spanish`/`latam` → es, sinon en).]` Contrôle sur un vrai Deck différé au fondateur.
- **Course lancement/sortie.** La sortie attend que la promesse de `prepare` soit réglée (ou abandonnée à 10 s) avant `finish` ; `finish` n'est jamais perdu, et jamais appelé deux fois pour une session. Le plugin appelle `/v1/prepare`, pas `/v1/launches` (attente du choix réservée à 5.2).
- **Backend.** Le backend Python sert de mandataire (le CEF de Steam ne peut pas appeler `127.0.0.1` avec un en-tête `Authorization` sans CORS). Délais : `link` 3 s, `prepare` 9,5 s, `finish` et `sync` 300 s. Renvoi `{ok: true, result}` ou `{ok: false, code}` (`unreachable` ou code du problème). `[HYPOTHÈSE : installation dans `~/.local/bin/syncsave` et `~/.config/systemd/user/syncsave.service`, seulement si ni unité ni Démon joignable ni verrou tenu ; si une unité existe déjà (paquet Linux), `systemctl --user start` sans rien écraser ; la mise à jour du Démon installé reste celle d'AD-24.]`
- **Toasts.** Sortie `upload_pending` → `decky.toast.upload_pending` `[HYPOTHÈSE : INV-9, l'attente se voit]` ; succès lent (> 30 s mesurés par `performance.now()`) → `decky.toast.uploaded` ; conflit trouvé à la porte (y compris en mode de repli) → `decky.toast.conflict_next_launch` à la sortie.
- **Vérification de bout en bout.** `[HYPOTHÈSE : la ligne « Verify » de la story se répartit en trois couches : tests Go e2e (Démon et Service de test), tests TypeScript (faux `SteamClient`, faux backend), tests Python (faux Démon HTTP) ; aucun harnais qui pilote le plugin face à un vrai Démon compilé n'est ajouté.]`

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` -- expected: vide
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun message
- `go mod tidy -diff` -- expected: aucun diff
- `CGO_ENABLED=0 go build ./...` et `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o NUL ./cmd/syncsave` -- expected: succès
- `cd apps/decky && npm ci && npm run typecheck && npm run lint && npm test` -- expected: succès (Node permis)
- `cd apps/desktop && npm run generate && git diff --stat -- src/api/generated src-tauri/local-api-routes.json` -- expected: client régénéré commité
- `python -m unittest discover -s apps/decky/tests -t apps/decky` -- expected: succès

**Manual checks (if no CLI):**
- Les tests Go (`go test -count=1 ./...`, i18n `TestEmbeddedCatalog`) ne tournent qu'en CI (règle Defender) : les relire pour qu'ils couvrent chaque ligne de la matrice côté Démon.

## Auto Run Result

Status: built

- Implémentation commitée en `1934f30` (Démon : liaison des raccourcis, alias de processus, sessions de groupe, détection de veille ; API locale `POST /v1/shortcuts/resolve` et `syncsave shortcut` ; `packaging/steamos` ; `apps/decky` ; i18n `decky.json` et `gate.offline` ; job CI `decky`).
- Revue rapide : 9 constats, tous `patch` (1 high, 4 medium, 4 low), envoyés à l'agent implémenteur ; leur intégration, la vérification qui suit et le passage à `built` restent à faire.
- Vérifications faites avant la revue (par l'implémenteur) : gofmt, go vet (linux et windows), go mod verify/tidy -diff, compilations CGO_ENABLED=0 ; vitest 28 tests, unittest 25 tests. Tests Go non exécutés (règle Defender) : CI.
- Correctifs de la revue intégrés (2026-12-10) : jeux Steam natifs ignorés par la porte (`isShortcut`) ; délai restant passé au backend pour `prepare` (0,2 à 9,5 s) ; session de groupe `retroarch` comptée une fois quand la boucle ferme RetroArch avant `finish` ; compte et échec du rattrapage au réveil ; jeux retenus relancés si le plugin s'arrête ; sortie à `unAppID` inconnu ignorée ; toast de conflit avec le nom du jeu ; job `decky` sous Python 3.11.
- Vérifications après correctifs : gofmt vide, go vet (linux et windows), go mod tidy -diff, compilations CGO_ENABLED=0 dont linux/amd64 de `./cmd/syncsave` ; vitest 36 tests et unittest 19 tests dans `apps/decky`. Tests Go en CI seulement. `[HYPOTHÈSE : appStore.GetAppOverviewByAppID prend la moitié haute du gameID d'un raccourci ; à vérifier sur un vrai Steam Deck.]`
- followup_review_recommended: true (comportements du client Steam lus dans le code, jamais observés ; tests Go du Démon jamais exécutés).

## Revue de suivi (2026-12-10)

Revue critique après fusion (6b0074a), centrée sur INV-3, le plafond de 10 s, la sécurité du plugin, le parseur de `shortcuts.vdf` et les tests Go jamais exécutés. Les deux tests rouges de la CI de main (3bddc12) sont compris dans les corrections.

### Constats corrigés

- `[high]` INV-3 : un `link` lent (backend occupé, Démon chargé) qui répond après le plafond de 10 s déclenchait quand même `prepare` (délai plancher de 0,2 s), donc une écriture possible sous le jeu lancé. Le contrôleur n'envoie plus aucun `prepare` une fois le jeu lancé par le plafond, ni quand il reste moins de 0,2 s ; la sortie appelle toujours `finish` avec le nom lié.
- `[high]` INV-3 : un second appui sur Jouer pendant la porte était laissé passer (« doublon ») : Steam lançait le jeu pendant que `prepare` pouvait encore écrire, puis la porte le relançait. Toute nouvelle action d'un jeu retenu est désormais annulée ; seule la relance de la porte passe.
- `[medium]` INV-3 : un appel `prepare` resté en file dans Decky avant d'atteindre Python ouvrait sa requête avec le délai complet, donc après le démarrage du jeu. Le frontend envoie aussi l'échéance sur l'horloge système ; le backend raccourcit le délai et répond `gate_expired` sans requête quand il reste moins de 0,2 s. `[HYPOTHÈSE : l'horloge système, partagée par le CEF et Python sur le Deck, ne sert qu'à raccourcir le délai ; un saut en avant fait sauter la porte, ce qui est sûr.]`
- `[medium]` Sécurité : le backend envoyait le jeton à toute adresse lue dans `localapi.addr` et suivait les redirections, que urllib refait avec l'en-tête `Authorization`. L'adresse doit maintenant être `127.0.0.1`, `[::1]` ou `localhost` avec un port valide, et aucune redirection n'est suivie.
- `[medium]` Installation : un binaire déjà présent dans `~/.local/bin/syncsave` sans unité (paquet Linux, installation à la main, mise à jour AD-24) était écrasé par celui du plugin, possiblement plus ancien. Il est gardé, seule l'unité est ajoutée ; une unité installée comme lien, même cassé, est respectée (`lexists`). `[HYPOTHÈSE : un binaire sans unité est un Démon à démarrer, pas un reste à remplacer.]`
- `[medium]` `shortcuts.vdf` : lecture sans borne (un fichier énorme, une FIFO ou `/dev/zero` derrière un lien bloquaient ou épuisaient le Démon). Le fichier n'est lu que s'il est régulier et fait au plus 16 Mio (`steam.MaxFileBytes`), avec une lecture elle-même bornée.
- `[medium]` CI rouge : `TestE04REQ100PrepareAfterItsCallerLeftWritesNothing`. Le retour anticipé `ctx.Err()` ajouté à `Prepare` par la 5.1 cassait le contrat de la 4.3 : sans appelant, la porte rend `unverified` (`offline`) sans rien écrire et sans erreur. Il est retiré ; la protection reste la vérification du contexte avant chaque écriture dans `run`.
- `[medium]` CI rouge : `TestE05RetroArchAliasClosedByTheLoopCountsOnce`. Le test était faux, pas le code : la boucle marque la fermeture au dernier tick qui a vu RetroArch tourner, si bien que la session durait 0 ms. La valeur affichée était l'adresse du pointeur `DurationMS`. Le test fait maintenant tourner un tick une minute plus tard pendant que RetroArch tourne encore.

### Tests ajoutés

- TypeScript : lien après le plafond sans `prepare` ; second appui retenu ; plancher de 0,2 s, avec le cas d'un `prepare` sauté ; `backend.test.ts` pour l'échéance et les réponses mal formées.
- Python : échéance qui raccourcit le délai, puis expire sans requête ; jeton jamais envoyé hors loopback ; redirection non suivie, avec un témoin qui montre qu'un opener ordinaire la suit avec le jeton ; binaire existant gardé ; lien d'unité cassé respecté.
- Go : toutes les troncatures d'un document et une imbrication hostile, refusées sans panique ; fichier trop gros et dossier à la place du fichier, illisibles sans masquer les autres utilisateurs.
- Relecture des autres tests Go de la 5.1 (`decky_test.go`, `internal/e2e/decky_test.go`, `muos_test.go`, `steam_test.go`, `localapi/shortcut_test.go`, `cmd/syncsave/shortcut_test.go`) contre le code : aucune autre attente fausse, aucune dépendance au temps réel ni à l'ordre des goroutines.

### Restes

- `[medium]` Mode de repli (E05-REQ-20) : sans `CancelGameAction` ni `RunGame`, `prepare` part pendant que le jeu démarre. Seul le contrôle du processus (`IsRunning`) protège l'écriture, et l'émulateur peut ne pas être encore visible. Gardé tel que la story le demande ; question ouverte pour l'utilisateur : en mode de repli, faut-il renoncer à `prepare`, puis laisser `finish` produire un Conflit si le Service a bougé ?
- `[low]` Une écriture déjà commencée au moment où la requête se ferme va au bout : écriture atomique, marge de 0,5 s avant le plafond. Une très grosse sauvegarde pourrait finir après le démarrage du jeu.
- `[low]` Un `finish` sans Adaptateur (tous les émulateurs) ferme une session de groupe (`dolphin-emu`) sans relier ses Liaisons : envoi compté « rien ».
- Les comportements du client Steam restent à confirmer sur un vrai Deck (contrôle différé du fondateur). Les tests Go ne tournent qu'en CI (règle Defender).
- `actions/setup-python@v6` gardé : aucune raison de changer.

Vérifications locales : `gofmt -l` vide, `go vet` (linux et windows), `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...` et linux/amd64 de `./cmd/syncsave` ; `apps/decky` : typecheck, lint, vitest (40 tests), unittest (35 tests, 3 sautés hors Linux). Aucun contrat ni texte i18n modifié.
