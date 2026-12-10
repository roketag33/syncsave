---
title: "La sauvegarde est récupérée avant le jeu et envoyée après, quel que soit le lanceur"
type: feature
ticket: '3'
created: '2026-12-10'
status: in-review
baseline_revision: 'df9ca00b8437978b57a1dbe13612eb4a8f3ccc16'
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
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-la-sauvegarde-est-recuperee-avant-le-jeu-et-envoyee-apres-qu.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/localapi/localapi-v1.yaml
  - internal/client/procs/procs.go
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-le-joueur-tranche-ses-conflits-et-restaure-une-version-au-bu-plan.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E04-REQ-96, E04-REQ-97, E04-REQ-98, E04-REQ-99, E04-REQ-100, E04-REQ-101, E04-REQ-102, E04-REQ-103, E04-REQ-104, E04-REQ-105, E04-REQ-106, E04-REQ-107 ; INV-3, INV-9, INV-16, INV-18 ; OKR-3, OKR-4

**Problem:** Le Démon sait déjà `prepare` et `finish`, et sa boucle voit un émulateur se fermer ; mais rien ne récupère les Têtes au démarrage d'un émulateur, aucune porte ne bloque un lanceur quelconque avant le jeu, et un Conflit ouvert n'est jamais présenté avant le jeu.

**Approach:** (1) La boucle du Démon voit aussi un émulateur du catalogue démarrer et récupère ses Têtes sans rien écrire tant qu'il tourne. (2) Nouvelle sous-commande `syncsave run [--emulator ID] -- <commande> [args…]` : un « lancement » (prepare sous la porte de 10 s, puis attente éventuelle du choix du joueur dans l'application), la commande lancée telle quelle, son code de sortie rendu, `finish` à sa fin. (3) Le lancement passe par quatre opérations ajoutées à l'API locale ; l'application lit les lancements en attente, se met au premier plan et ouvre la modale de Conflit existante.

## Boundaries & Constraints

**Always:** INV-3 : aucune écriture d'un dossier pendant que son émulateur tourne (règle E02-REQ-26 inchangée : `fsx` refuse, la Liaison reste `behind` avec `emulator_running` et `pending_write`) ; aucune Version locale non envoyée remplacée. INV-9 : un dépassement de la porte rend les Liaisons `unverified` (cause `offline`) et `syncsave run` le dit sur stderr. INV-16 : toute durée (porte, présence de l'application, attente du choix, délai d'envoi, session) sur l'horloge monotone (`Config.Clock`, `deps.Clock`) ; jamais l'heure murale. INV-18 : « Plus tard » (et Échap) lance la commande avec la version de cet Appareil et laisse le Conflit ouvert ; sans application, même chose. La commande n'est jamais bloquée par une erreur de SyncSave : toute erreur (non inscrit, Démon injoignable, porte dépassée) donne un avertissement sur stderr puis le lancement. Les noms d'exécutables viennent de `adapters.Adapter.Processes[GOOS]` du catalogue en usage (`o.cat`), jamais d'une liste du Démon. Arguments passés à `exec.Command` sans shell ni réinterprétation. Mesures gardées dans `state.json` seulement : aucun envoi (le relais `/v1/telemetry` de la story 2.4 n'existe pas ; INV-19). Code, identifiants, commentaires en anglais ; aucune donnée personnelle dans les journaux (codes et compteurs seulement).

**Never:** ne pas changer la sémantique de `prepare`, `finish`, `Resolve`, `Later` (seulement l'effet de bord qui libère un lancement), ni la porte de 10 s (`DefaultGateTimeout`) ; aucune migration ; aucune route hors contrat ; aucune clé i18n nouvelle (la modale de Conflit 4.2 sert telle quelle) ; aucun raccourci du bureau créé par l'application (question ouverte de Sally) ; ni Steam mode Jeu ni Decky (E05), ni ES-DE/EmuDeck/RetroDECK ; notification système (4.6) ; ne pas écrire dans le fichier de ticket ; ne lancer ni `go test`, ni `go run`, ni `cargo`, ni `tauri`, ni Playwright, ni `npm` (Defender ; pas de `node_modules`) ; ne rien pousser.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-96, E04-REQ-97 | émulateur démarré hors `syncsave run` | Tick : `eden.exe` absent puis présent ; Tête plus récente sur le Service | une synchro de l'adaptateur part (mode `started`) ; archive de la Tête téléchargée ; Liaison `behind`, cause `emulator_running`, `pending_write` = Tête ; dossier intact tant que le processus tourne | premier Tick après le démarrage du Démon : aucun « démarrage » ; session déjà ouverte par un prepare : rien |
| E04-REQ-98 | émulateur fermé après une écriture | Tick : présent puis absent, dossier modifié | run `modeClosed` : Version envoyée, Liaison `up_to_date` | existant ; test à ajouter s'il manque |
| E04-REQ-99, E04-REQ-102 | `syncsave run -- <émulateur simulé>` | Tête plus récente ; commande = binaire de test (aide) dans un dossier dont le chemin contient des espaces | dossier écrit avant le lancement (l'aide lit le fichier au démarrage) ; arguments reçus identiques (espaces, guillemets) ; code rendu 0, puis 3 | Linux et Windows (job `windows` de la CI lance `./cmd/syncsave/...`) |
| E04-REQ-100 | Service muet | porte (`deps.RunGate` / `GateTimeout`) raccourcie, horloge simulée | commande lancée sans attendre plus que la porte ; items `unverified` / `offline` ; message stderr « not verified » | lancement aussi quand l'appel au Démon échoue ou dépasse la porte |
| E04-REQ-101 | commande qui écrit puis se termine | aide qui modifie la sauvegarde | `Finish(adapter)` appelé après la sortie ; Version envoyée | erreur de finish : avertissement, code de la commande rendu quand même |
| E04-REQ-103, E04-REQ-104 | Conflit ouvert, application ouverte, « Plus tard » | `GET /v1/launches` lu dans les 65 s ; `Launch` trouve `conflict` | `waiting: true` avec la clé ; l'application se montre et ouvre la modale ; `Later` libère la clé ; `LaunchState` → `waiting: false` ; commande lancée, dossier = version locale ; Conflit toujours ouvert | `Resolve` libère aussi ; clé introuvable dans `GET /v1/conflicts` chargé sans erreur → `POST /v1/launches/release` |
| E04-REQ-105 | Conflit ouvert, aucune application | aucun `GET /v1/launches` depuis 65 s (ou jamais, ou CLI sans Démon) | `waiting: false` ; commande lancée avec la version locale ; Conflit ouvert | application partie pendant l'attente : libéré 65 s après sa dernière lecture ; attente plafonnée à 10 min |
| E04-REQ-106 (OKR-4) | Version acceptée 3 s après la sortie | horloge simulée | `UploadDelay.DelayMS == 3000` | redémarrage entre les deux : `Interrupted` (existant) |
| E04-REQ-107 (OKR-3) | session sans action, puis session avec Conflit tranché | prepare/finish ; puis prepare en conflit, Resolve, finish | 1re `Unattended: true`, 2e `false` | session ouverte par un processus précédent : enregistrée `interrupted: true`, hors du compte (AD-16) |

</intent-contract>

## Code Map

- `internal/client/daemon/sync.go` -- `Tick` (l. ~1739) : calcule déjà `running` depuis `o.cfg.Processes()` et `a.Processes[o.cfg.GOOS]`, traite `closed` par `o.run(ctx, id, modeClosed, mark)` puis `return`. Ajouter `started` (présent maintenant, absent de `o.running`, seulement si `o.running != nil` avant mise à jour) ; traiter fermés puis démarrés dans le même tour, erreurs jointes. Un démarré dont `st.OpenSessions[id]` existe (prepare, `syncsave run`) n'a rien. `mode` (l. ~258) : ajouter `modeStarted` (« the loop saw the emulator start: fetch its Heads, write nothing while it runs, send nothing of it ») ; `stabilize` (l. ~739) le traite comme `modePoll` ; `run` (l. ~398) : `case modeStarted:` ouvre la session si aucune n'est ouverte (`openSessions`). `propagate` refuse déjà l'écriture via `IsRunning` (`fsx.ErrEmulatorRunning` → `PendingWrite`, l. ~1047) : ne pas le changer. `accepted` (l. ~1346) mesure déjà OKR-4 par `o.marks`.
- `internal/client/daemon/prepare.go` -- `Prepare`, `openSessions`, `closeSessions` (Unattended = fetch ok && upload sent|nothing), `AbandonOrphanSessions` : au lieu de supprimer sans trace, ajouter à `st.Sessions` une `state.Session{Adapter, Fetch, Upload: state.UploadNothing, Interrupted: true}` (Unattended false) ; mettre à jour le test existant `prepare_test.go` l. ~622 (il attend `len(st.Sessions) == 0`). `expireSessions` (6 h) inchangé.
- `internal/client/state/state.go` -- `Session` (l. ~158) : ajouter `Interrupted bool \`json:"interrupted,omitempty"\`` documenté (AD-16 : hors du compte).
- `internal/client/daemon/launch.go` (nouveau) -- types, `LaunchExecutor`, `Ops.Launch|LaunchState|Launches|ReleaseLaunch`, `releaseKeys` (voir Design Notes). Champs d'`Ops` ajoutés dans `daemon.go` (struct l. ~392, init dans `New` l. ~486) : `launchMu sync.Mutex`, `launches map[string]*launch`, `appSeen time.Duration`, `appSeenOK bool`.
- `internal/client/daemon/conflicts.go` -- `Resolve` (fin, après `o.save`) : `o.releaseKeys(si.Key)` ; `Later` : après l'enregistrement, `o.releaseKeys` des clés des cibles. Ordre des verrous : `o.mu` puis `launchMu`, jamais l'inverse.
- `internal/client/daemon/daemon.go` -- `Executor` inchangé (les faux exécuteurs de `cmd/syncsave/*_test.go` l'embarquent) ; `LaunchExecutor` est une interface à part, comme `StorageExecutor` (`internal/client/localapi/storage.go` : type-assertion, 404 `not_found` sinon).
- `internal/client/localapi/localapi.go` -- `routes` (l. ~63) et `Handler` (l. ~222) : `/v1/launches` par `s.methods` (POST `startLaunch`, GET `launches`), GET `/v1/launches/state` (query `launch_id`, requis), POST `/v1/launches/release` (corps `{launch_id}`). Nouveau `launch.go` (serveur) et méthodes du `Client` (`client.go` / `launch_client.go`, `var _ daemon.LaunchExecutor = (*Client)(nil)`). `TestOpenAPIDescribesRoutes` compare routes et contrat. Modèle : `games.go`, `storage.go`, `storage_client.go`.
- `contracts/localapi/localapi-v1.yaml` -- ajouter les 4 opérations (operationIds `startLaunch`, `launches`, `launchState`, `releaseLaunch`) avec leurs réponses (401, 403, 400/404/409, 413, 500 comme `prepare`) et les schémas `LaunchRequest`, `LaunchResult`, `LaunchState`, `LaunchesResult`, `LaunchRef` ; `Session.interrupted` (facultatif, hors `required`). Ajout seulement.
- `cmd/syncsave/run.go` (nouveau), `main.go` -- `case "run"` dans `run`, ligne d'usage et commentaire d'en-tête ; `deps` gagne `RunGate time.Duration` (0 → `daemon.DefaultGateTimeout`) et `RunPoll time.Duration` (0 → 500 ms). Réutiliser `stateDir`, `executor`, `opsConfig`, `lock.Acquire`, `localapi.Dial`, `printSync` (sur stderr).
- `apps/desktop/src/api/transport.ts` -- `Transport.showWindow(): Promise<void>` : Tauri `invoke('show_window')` (échec ignoré), navigateur no-op ; `src/test/fixtures.ts` (`FakeTransport`) : `showWindow` compté, routes `GET /v1/launches` (champ `launches`) et `POST /v1/launches/release` (`onReleaseLaunch`).
- `apps/desktop/src/api/client.ts` -- exporter `LaunchState`, `LaunchesResult`.
- `apps/desktop/src/hooks/useDaemon.ts` -- chaîne de sondage existante (statut → jeux → Conflits, une requête à la fois) : y ajouter `GET /v1/launches` à chaque sondage (lecture en mémoire du Démon, sert aussi de signal de présence) ; erreur (dont 404 d'un Démon ancien) = aucune attente, sans toast ni problème. Nouveau lancement (id jamais vu) : `transport.showWindow()` une fois, et chargement des Conflits si une clé attendue manque. Relire les lancements juste après `resolve`/`later`. Exposer `launches` et une action `releaseLaunch`.
- `apps/desktop/src/App.tsx` -- état `modal` unique existant : si aucun modal ouvert et qu'un lancement attend une clé dont l'entrée est dans les Conflits chargés, ouvrir `ConflictDialog` sur cette entrée (même chemin que « Trancher ») ; Conflits chargés sans erreur et clé absente → `releaseLaunch`. `ConflictDialog`, `Modal`, cartes : inchangés.
- `apps/desktop/src-tauri/src/lib.rs` -- commande `show_window(app: AppHandle)` qui appelle `show_main(&app)`, ajoutée à `generate_handler!` ; les commandes propres au shell ne demandent aucune permission (`capabilities/default.json`).
- `apps/desktop/e2e/harness.ts`, `apps/desktop/e2e/conflicts.spec.ts` -- `addDevice`, `editDeviceSave`, `syncDevice` existent (4.2) ; ajouter un spawn de `syncsave run --state-dir <A> -- <node> -e <script qui écrit un fichier témoin>` (`process.execPath`).
- Lecture seule : `internal/client/procs/*` (déjà la source de `Config.Processes`), `internal/core/fsx`, `internal/client/daemon/catalog.go` (`o.cat`).

## Tasks & Acceptance

**Execution:**
- [x] `internal/client/state/state.go` -- `Session.Interrupted` -- AD-16.
- [x] `internal/client/daemon/sync.go`, `prepare.go` -- `modeStarted`, démarrages dans `Tick`, session ouverte au démarrage, sessions orphelines enregistrées interrompues -- REQ-96, REQ-97, REQ-107.
- [x] `internal/client/daemon/launch.go`, `daemon.go`, `conflicts.go` -- lancements, présence de l'application, libération par `Later`/`Resolve`/`ReleaseLaunch` -- REQ-99, REQ-100, REQ-103 à REQ-105.
- [x] `internal/client/daemon/launch_test.go`, `prepare_test.go`, `sync_test.go` -- une fonction par ligne de la matrice côté Démon (noms `TestE04REQ096…` ou équivalents lisibles) avec `fakeClock`, `f.procs.set`, `f.tick` (`daemon_test.go` l. ~64, ~244) ; REQ-106 : délai de 3 000 ms (adaptateur de test sans fenêtre de stabilité, ou transport qui avance l'horloge de 3 s au commit) ; REQ-107 ; session interrompue ; attente plafonnée ; application partie ; `Resolve` libère.
- [x] `contracts/localapi/localapi-v1.yaml` -- 4 opérations, 5 schémas, `Session.interrupted`.
- [x] `internal/client/localapi/launch.go`, client, `launch_test.go` -- routes, corps, 400 sans `launch_id`, 404 si l'exécuteur n'a pas l'interface, client aller-retour.
- [x] `cmd/syncsave/run.go`, `main.go`, `run_test.go` -- sous-commande, porte, attente, lancement, finish, code de sortie ; `TestMain` d'aide (variable d'environnement : l'aide lit le fichier de sauvegarde, écrit ses `os.Args[1:]` et ce contenu dans un fichier, modifie la sauvegarde si demandé, sort avec le code demandé) ; copie du binaire de test sous un chemin avec espaces ; Ops en processus, Service de test (`internal/client/servicetest` ou le Service de test déjà employé par `main_test.go`), `deps.Processes` simulé ; faux `LaunchExecutor` pour l'attente (`waiting` puis libéré) et pour un appel qui échoue ; `syncsave status` affiche les sessions interrompues à part.
- [x] `apps/desktop/src/api/{transport,client}.ts`, `src/test/fixtures.ts`, `src/hooks/useDaemon.ts`, `src/App.tsx`, `src/launch.test.tsx` -- lancements en attente : fenêtre montrée, modale ouverte, Plus tard, Échap, choix, clé introuvable → release, 404 silencieux, une requête à la fois. Ne pas lancer `npm` ; le client généré sera régénéré par l'orchestrateur (`npm run generate`) : écrire le code contre les noms générés `startLaunch`, `launches`, `launchState`, `releaseLaunch`.
- [x] `apps/desktop/src-tauri/src/lib.rs` -- `show_window`, au format rustfmt (largeur 100), sans avertissement clippy.
- [x] `apps/desktop/e2e/harness.ts`, `e2e/conflicts.spec.ts` -- parcours REQ-103/104 : Conflit ouvert, application servie au navigateur, `syncsave run` lancé, modale visible avant le fichier témoin, « Plus tard », fichier témoin écrit, Conflit toujours listé. Écrit et relu, jamais lancé ici.

**Acceptance Criteria:**
- E04-REQ-102: WHEN the command launched by `syncsave run` exits with code N, `syncsave run` shall exit with code N, whether or not the synchronisation succeeded.
- Story: WHEN `syncsave run -- <cmd> <args>` runs, the command shall receive exactly `<args>`, without shell interpretation, including a Windows path with spaces as `<cmd>`.
- Story: WHILE a Daemon holds the state folder, `syncsave run` shall reach it through the local API only (`POST /v1/launches`, `GET /v1/launches/state`, `POST /v1/finish`), and these routes shall be in `localapi-v1.yaml`.
- INV-3: WHILE an emulator of the catalogue runs, no Tick, launch nor finish shall write its save folders.
- INV-16: the gate, the presence of the application, the wait for a choice and every measure shall be read on the monotonic clock only.
- Story: WHEN the Daemon restarts with a session left open, the session shall be recorded `interrupted` and `syncsave status` shall leave it out of the count of sessions without intervention.

## Implementation Notes

- **Démon.** `modeStarted` et démarrages vus par `Tick` (premier tour exclu, session déjà ouverte ignorée, fermés puis démarrés dans le même tour) ; `launch.go` (lancements en mémoire sous `launchMu`, présence de l'application par `GET /v1/launches`, 65 s, plafond 10 min) ; `Resolve` et `Later` libèrent les clés ; sessions orphelines enregistrées `interrupted` (`state.Session.Interrupted`), hors du compte de `syncsave status`.
- **API locale et contrat.** 4 opérations (`startLaunch`, `launches`, `launchState`, `releaseLaunch`), 5 schémas, `Session.interrupted` ; `LaunchExecutor` à part d'`Executor` (404 `not_found` sinon).
- **CLI.** `cmd/syncsave/run.go` : porte = limite de l'appel (10 s), attente du choix, verrou rendu pendant le jeu et même `Ops` repris pour le finish, `exec.Command` sans shell, finish sous 5 min même après Ctrl+C, code de la commande rendu (127 si elle ne démarre pas, 130 sur Ctrl+C avant le jeu, repli `Prepare` face à un Démon antérieur).
- **Bureau.** `GET /v1/launches` dans la chaîne de sondage (erreurs silencieuses), `showWindow` une fois par lancement, modale ouverte sur le Conflit attendu, `releaseLaunch` si le Conflit est introuvable ou si la modale se ferme sans choix ; commande Rust `show_window`. Client généré **non régénéré** (pas de `node_modules`) : `npm run generate` à faire par l'orchestrateur.
- **Tests écrits, jamais lancés ici (Defender).** `internal/client/daemon/launch_test.go`, `internal/client/localapi/launch_test.go`, `cmd/syncsave/run_test.go` (binaire de test copié en `eden.exe` sous un chemin avec espaces), `apps/desktop/src/launch.test.tsx`, cas de `client.test.ts`, scénario e2e dans `conflicts.spec.ts`.
- **Spike Eden réel** : contrôle manuel différé, non fait ; rien n'est consigné dans la story (fichier de ticket non modifié).
- [HYPOTHÈSE : application présente si elle a lu les lancements depuis moins de 65 s ; attente du choix plafonnée à 10 min.]
- [HYPOTHÈSE : un exécutable qui correspond à zéro ou plusieurs émulateurs prépare tous les émulateurs, sans session.]
- [HYPOTHÈSE : une commande qui ne peut démarrer rend 127 et n'envoie rien.]
- [HYPOTHÈSE : fermer la modale sans choisir libère le lancement (le jeu démarre avec la version de cet appareil).]
- [HYPOTHÈSE : une session ouverte au démarrage vu par la boucle compte la récupération « failed » quand la Tête n'a pu être écrite parce que l'émulateur tournait.]
- [HYPOTHÈSE : fenêtre cachée, le lancement n'est vu qu'au sondage suivant (30 s au plus), avant la notification système de la 4.6.]

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 4 findings — high 0, medium 3, low 0, false 0, maybe-false 0 ; 1 rejet
  - `[medium]` `[patch]` Un lancement qui attend plusieurs Sauvegardes ne rouvrait pas de modale après le premier choix (l'id déjà vu), d'où jusqu'à 10 min d'attente — `App.tsx` : le jeton vu devient « id + clés en attente », la modale de la clé suivante s'ouvre quand l'ensemble change.
  - `[medium]` `[patch]` `Launch` enregistrait un lancement après que `syncsave run` avait abandonné (porte dépassée), ouvrant une modale pour un jeu déjà lancé — `launch.go` : rien n'est enregistré si `ctx.Err() != nil`.
  - `[medium]` `[patch]` Une commande nommée depuis le dossier courant échouait (`exec.ErrDot`) — `run.go` : `cmd.Err` remis à nil pour `ErrDot`, comme le lanceur sans `syncsave run`.
  - `[medium]` `[reject]` Client de bureau non régénéré après le changement de contrat — prévu par le plan et la consigne : l'orchestrateur lance `npm run generate` (aucun `node_modules` ici).

## Design Notes

**Lancement (Démon, `launch.go`).**

```go
type LaunchRequest struct{ Adapter, Executable string } // json: adapter, executable (base name)
type LaunchResult struct {
    LaunchID  string             `json:"launch_id"` // "" when nothing waits
    Adapter   string             `json:"adapter"`   // resolved; "" = every emulator
    Waiting   bool               `json:"waiting"`
    Conflicts []protocol.SaveKey `json:"conflicts"` // keys waiting for a choice
    Sync      SyncResult         `json:"sync"`
}
type LaunchState struct{ LaunchID string; Waiting bool; Conflicts []protocol.SaveKey }
type LaunchesResult struct{ Launches []LaunchState } // waiting launches only
```

- `Launch` : adaptateur = `req.Adapter` (inconnu → `unknownAdapter`) sinon le seul adaptateur dont un nom de `Processes[GOOS]` égale `Executable` (minuscules, `.exe` final ignoré des deux côtés) ; zéro ou plusieurs → `""` `[HYPOTHÈSE : ambigu = tous les émulateurs, sans session]`. Puis le prepare (`o.run(ctx, adapter, modePrepare, now)` sous `o.mu`). Clés en attente = items `conflict` de l'adaptateur (tous si `""`), clé non nulle, sans doublon, y compris un Conflit déjà reporté (EXPERIENCE : un Conflit ouvert revient « au prochain lancement »). Enregistré (id = 16 octets aléatoires en hex) seulement si des clés attendent ET l'application est présente.
- Présence : `Launches()` pose `appSeen = Clock.Now()`. Attente vraie tant que des clés restent, `now-appSeen <= appPresence` (65 s, au-dessus de `pollMaxMs` 60 s de l'application) et `now-created <= launchDecisionTimeout` (10 min). Un lancement qui n'attend plus est retiré. `[HYPOTHÈSE : 65 s et 10 min]`.
- `LaunchState(id)` / `ReleaseLaunch(id)` : id inconnu (Démon redémarré, déjà libéré) = `waiting: false`, sans erreur. `releaseKeys(keys...)` retire ces clés de tous les lancements.
- `launchMu` seul pour `LaunchState`, `Launches`, `ReleaseLaunch` : l'application ne doit pas attendre `o.mu` pendant une synchro.

**`syncsave run` (`cmd/syncsave/run.go`).** Drapeaux avant `--` (`--state-dir`, `--emulator`) ; au moins un argument après, sinon usage et 2. Nom de base : dernier `/`, ou `/` et `\` si `d.GOOS == "windows"` (pas `filepath.Base` de l'hôte : piège d'AGENTS.md). Déroulé :
1. exécuteur (`executor`) ; s'il n'a pas `LaunchExecutor`, `Prepare` sans attente ;
2. `Launch` sous `context.WithTimeout(d.Context, RunGate)` : réponse au-delà, ou erreur → avertissement stderr (« saves not verified; the game starts with the save of this device ») et on continue ; items `unverified` → même avertissement (INV-9) ;
3. `Waiting` : message stderr (choisir dans la fenêtre SyncSave ; Plus tard joue la version de cet appareil), sondage `LaunchState` toutes les `RunPoll` jusqu'à `waiting: false` ; contexte annulé (Ctrl+C) → rien n'est lancé, code 130 ;
4. en processus : libérer le verrou avant la commande (un Démon peut démarrer pendant le jeu) ; après, reprendre le verrou et réutiliser **le même** `*daemon.Ops` (sessions et `marks` d'OKR-4 en mémoire) ; verrou pris → `localapi.Dial` ;
5. `exec.Command(args[0], args[1:]...)`, `Stdin/Stdout/Stderr` de `deps`, pas de `CommandContext` ; démarrage impossible → message, code 127, pas de finish `[HYPOTHÈSE]` ;
6. `Finish(adapter)` sous `context.WithTimeout(context.WithoutCancel(d.Context), 5*time.Minute)` (un Ctrl+C transmis au jeu ne doit pas empêcher l'envoi) ; résumé sur stderr ; code = `ExitCode()` de la commande (−1, tuée par un signal → 1).

**Application.** Aucun texte nouveau : la modale ECR-18 suffit (« Plus tard : jouer avec celle de cet appareil »). Fenêtre cachée : le lancement est vu au sondage suivant (30 s au plus) `[HYPOTHÈSE : acceptable avant la notification système de la 4.6]`.

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go') cmd/syncsave/run.go cmd/syncsave/run_test.go internal/client/daemon/launch.go internal/client/daemon/launch_test.go internal/client/localapi/launch*.go` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: succès
- `go mod tidy -diff` -- expected: aucune sortie
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `docker compose --env-file deploy/roketlab/.env.example -f deploy/roketlab/compose.dev.yaml config -q` -- expected: succès si Docker est présent (sinon ignoré)

**Manual checks (if no CLI):**
- Tests Go, vitest, tsc, eslint, `cargo fmt --check`, clippy et Playwright : CI seulement (Defender) ; relire chaque test ligne à ligne contre la matrice.
- Signaler au rapport : contrat changé (régénérer `apps/desktop` par `npm run generate`), front et Rust changés.

## Auto Run Result

Status: in-review

- Résumé : récupération au démarrage d'un émulateur (sans écriture pendant qu'il tourne), sous-commande `syncsave run` (porte de 10 s, attente du choix dans l'application, code de sortie rendu, envoi à la fin), 4 opérations de lancement dans l'API locale, modale de Conflit avant le jeu au bureau, sessions interrompues enregistrées à part.
- Statut laissé à `in-review` sur consigne de l'orchestrateur : il marque la story construite après la CI.
- Revue : 3 correctifs (medium) appliqués, 1 rejet (régénération du client confiée à l'orchestrateur), rien de différé.
- Revue de suivi recommandée : oui (3 medium corrigés) ; risque non vérifié : aucun test Go, TypeScript, Rust ni e2e n'a tourné (Defender) ; la modale multi-clés et les durées exactes des tests du Démon restent à confirmer en CI.
- Vérification : `gofmt -l .` vide, `go vet ./...`, `GOOS=windows go vet ./...`, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...` réussis.
- Risques : client de bureau à régénérer (`npm run generate`) avant tsc/vitest/eslint ; `cargo fmt`/clippy non lancés sur `show_window`.
