---
title: "Story 6.2 — La console joue hors réseau, envoie à l'extinction et rattrape au retour du Wi-Fi"
type: feature
ticket: '2'
created: '2026-12-10'
status: built
baseline_revision: '6b0074a1ae8c712184ecf43d50068041ac268c2c'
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
  - _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/tickets/story-la-console-joue-hors-reseau-envoie-a-l-extinction-et-rattrape-au-retour-du-wi-fi.md
  - _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/tickets/story-le-joueur-appaire-sa-console-et-reprend-la-partie-retroarch-du-pc-plan.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
  - internal/client/daemon/sync.go
  - internal/client/daemon/conflicts.go
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E06-REQ-32, E06-REQ-33, E06-REQ-34, E06-REQ-35, E06-REQ-36, E06-REQ-37, E06-REQ-38, E06-REQ-39, E06-REQ-40, E06-REQ-41, E06-REQ-42, E06-REQ-43, E06-REQ-44, E06-REQ-45, E06-REQ-46, E06-REQ-47, E06-REQ-48, E06-REQ-49, E06-REQ-50, E06-REQ-51, E06-REQ-52, E06-REQ-53 ; INV-3, INV-5, INV-7, INV-9, INV-16, INV-18 ; OKR-3, OKR-4

**Problem:** Sur muOS, rien ne tourne entre deux ouvertures de l'application : la file d'envoi persistée n'est reprise ni au démarrage, ni au retour du Wi-Fi, ni à l'extinction ; la porte ignore le résultat du prepare (ni `gate.offline`, ni annulation par B, ni ECR-43) ; l'accueil n'a ni « À trancher ({n}) » ni « Échec » avec sa cause ; un `finish` lancé dans son propre processus tient le verrou et le jeu relancé aussitôt démarre sans prepare (reste de la revue de la 6.1).

**Approach:** Réutiliser le moteur existant (file `State.Queue`, état `upload_pending`, `retryEvery` 30 s, `Conflicts`/`Resolve`/`Later`, mesures OKR-3/OKR-4) et ajouter : un Démon lancé au démarrage par le script d'init, un déclencheur de rattrapage sur le front montant du Wi-Fi (état local, jamais le stockage), une commande `syncsave shutdown` bornée à 20 s accrochée à l'arrêt de muOS, une porte qui lit le `SyncResult` (hors ligne 3 s avec B, ECR-43 avec maintien de A 800 ms et B = Plus tard), une porte qui attend brièvement un verrou tenu, l'accueil « À trancher » et « Échec », et la marque « action manuelle » des sessions.

## Boundaries & Constraints

**Always:** INV-3 (jamais d'écrasement d'une Version locale non envoyée ; aucune écriture tant que RetroArch tourne : `fsx` + `isRunning` existants), INV-5 (le joueur choisit ; aucune présélection, aucun badge, aucun tri par date, taille ni « plus récente »), INV-7 (copie au coffre avant écriture : `Resolve` + `fsx` existants), INV-9 (échec visible jusqu'à la synchro réussie suivante), INV-16 (aucune décision, aucun tri, aucune mesure sur l'horloge murale ; délais sur horloge monotone injectée ; la console démarre souvent en 1970), INV-18 (B reporte, le Conflit reste ouvert côté Service). Aussi INV-1/INV-2 (aucun save state, ROM, BIOS ni firmware envoyé), AD-07 (temporaire voisin + fsync + renommage), AD-17 (ne jamais sonder le stockage pour détecter le réseau), INV-19 (mesures jamais envoyées). Un seul appui sur A ne tranche jamais (CONF-6). L'extinction n'est jamais retardée plus de 20 s, ne corrompt rien (état écrit par `state.WriteFileAtomic`), et une coupure pendant l'envoi laisse la Version en file ou acceptée, jamais à moitié. Code et commentaires en anglais ; i18n alignée en en/fr/es ; texte avec `\` par Edit/Write, jamais par heredoc ; données de test synthétiques.

**Never:** Ne jamais lancer `go test`, `go run`, qemu ni un binaire construit sur ce poste (règle Defender) : les tests s'écrivent et tournent en CI. Hors périmètre : historique, restauration, réglages, appui simple, aide sur le save state automatique, licence sur console (6.3) ; mise à jour signée (6.4) ; KNULLI. Ne modifier ni la décision à trois points, ni les Conflits, ni l'historique de E02, ni l'appairage de la 6.1. Ne modifier aucun fichier du firmware ni réglage de RetroArch : seulement le dossier de l'application et des liaisons `mount --bind` en mémoire. Aucune modale quand un Conflit naît à l'envoi. Pas de migration SQL ni de changement de contrat attendu (si un changement de `contracts/` devient inévitable : `npm run generate` dans `apps/desktop` et test `client.test.ts` ; migration éventuelle numérotée 0015).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E06-REQ-32 | porte, Service coupé | prepare rend `service_unreachable` ou des items `unverified`/`offline` en moins de 10 s | `gate.offline` + « B : annuler le lancement » dessinés 3 s (horloge simulée), puis code 0 : le jeu démarre, Sauvegarde `unverified` | prepare qui pend : `GateUnverified` à 10 s, jeu lancé sans écran hors ligne (jamais plus de 10 s) |
| E06-REQ-33 | B pendant `gate.offline` | appui B à 1,5 s | code de sortie d'annulation ; l'enveloppe ne lance ni RetroArch ni `finish` | — |
| E06-REQ-34, E06-REQ-40 | sortie hors réseau puis Tête plus récente au Service | `servicetest.Down`, `Finish("retroarch")` ; PC envoie une autre Version ; `Up` | Binding `upload_pending`, `.srm` local intact ; au rattrapage un Conflit s'ouvre, aucune écriture reçue | — |
| E06-REQ-35 | extinction avec réseau | file de 2 entrées, Wi-Fi up, Service joignable | message d'envoi `{n}`=2 dessiné, Sync lancé, file vidée, code 0 | — |
| E06-REQ-36 | extinction, Service qui ne répond pas | `servicetest.Hang` | contexte annulé à 20 s (horloge simulée), code 0, entrées toujours en file, `state.json` lisible | Sync qui ignore l'annulation : sortie forcée par le chien de garde |
| E06-REQ-37 | extinction sans réseau | Wi-Fi down, file non vide | message hors réseau 1 s, aucun appel au Service, code 0 | file vide : rien affiché, code 0 immédiat |
| E06-REQ-38 | retour du Wi-Fi | file non vide, `NetworkUp` passe de false à true | `Tick` suivant lance le rattrapage sans attendre `retryEvery` ; envoi accepté en moins de 60 s ; le Démon PC récupère la Version | Wi-Fi qui reste up : pas de rattrapage supplémentaire hors `retryEvery` |
| E06-REQ-39 | démarrage | Démon neuf sur un état avec file | le rattrapage initial de `runLoop` envoie la file | `syncsave daemon --if-enrolled` sans compte : sortie 0 sans rien lancer |
| E06-REQ-41 | SRAM réécrite | `.srm` modifié pendant la fenêtre de stabilité | aucun envoi tant que la taille/empreinte change ; envoi après une fenêtre stable | — |
| E06-REQ-42 | RetroArch ouvert | faux processus `retroarch` actif, Tête nouvelle | aucune écriture dans `save/file` ; `PendingWrite`, cause `emulator_running` ; écriture après fermeture | liste des processus illisible : traité comme ouvert |
| E06-REQ-43, E06-REQ-44, E06-REQ-47, E06-REQ-48 | Conflit au lancement | prepare avec item `conflict` | ECR-43 avant le jeu : deux options empilées, même taille et couleur, aucune focalisée d'office par un badge, origine, durée de session, « envoyée »/« pas envoyée » (`received_at` nul), `conflict.reassure` ; `conflict.clock_warning` à côté de la date si `clock_doubtful` | Conflicts hors ligne : choix impossible annoncé, B reste possible |
| E06-REQ-45 | maintien de A | A tenu 799 ms puis relâché ; puis tenu 800 ms | 799 ms : rien ; 800 ms : `Resolve(version focalisée)`, la locale part au coffre, la choisie est écrite, puis le jeu démarre | `unsent_version`/`service_unreachable` : message, écran gardé |
| E06-REQ-46 | B dans ECR-43 | B | `Later(conflict)` puis code 0 : jeu sur la version de la console, Conflit ouvert | — |
| E06-REQ-49, E06-REQ-50 | trois Conflits nés au rattrapage | Status/Conflicts à 3 | accueil : « À trancher (3) » en tête, aucun changement d'écran spontané ; A ouvre les Conflits un par un | — |
| E06-REQ-51 | stockage en erreur | Binding `failed` cause `storage_error` | accueil global « Échec » + texte de la cause ; disparaît quand la synchro suivante réussit | — |
| E06-REQ-52 (OKR-4) | délai d'envoi | `Finish` puis envoi accepté 12 s plus tard (même processus) ; puis redémarrage avant l'envoi | `UploadDelay.DelayMS` = 12000 ; après redémarrage `Interrupted`, jamais complété par l'heure système | — |
| E06-REQ-53 (OKR-3) | sessions | une session sans incident, une avec Conflit, une avec `Sync` (« Synchroniser maintenant ») pendant la session | une seule `Unattended` ; rien envoyé au Service | — |
| INV-3 (lock) | `finish` d'un autre processus tient le verrou | verrou pris, pas de Démon, libéré à 2 s | la porte attend, prend le verrou et fait son prepare | verrou jamais libéré : la porte rend la main dans sa borne de 10 s |
| INV-3 (coupure) | extinction coupée pendant l'envoi | commit en cours, contexte annulé | au redémarrage : entrée en file ou acceptée ; renvoi accepté une seule fois ; Tête jamais à moitié | — |

</intent-contract>

## Code Map

- `internal/client/daemon/sync.go` -- `Ops.Sync` (l. 239) : marquer les sessions ouvertes « manuelles » ; nouveau `Ops.CatchUp(ctx)` = même passe sans marque, appelé par `runLoop` au démarrage. `Tick` (l. 1807, `woke` l. 1817, file `sendableQueue`/`retryable`, `retryEvery` 30 s l. 95) : ajouter le front montant de `Config.NetworkUp` comme second déclencheur immédiat, à côté de `woke`. `stabilize` (l. 769), `propagate` (l. 1031), `flush`/`send`/`classify` (l. 1170-1400), `accepted` (l. 1405, OKR-4) : réutiliser sans changer. Vérifier que `stabilize` ne dort pas quand rien n'a changé (sinon l'extinction perdrait jusqu'à 10 s) ; si elle dort, ne pas changer E02 : le noter.
- `internal/client/daemon/prepare.go` -- `openSession`/`closeSession` (l. 375, l. 513) : `Unattended` faux si la session est marquée manuelle ; marque effacée à l'ouverture et à la fermeture. Le prepare de l'alias `retroarch` ouvre déjà une session de groupe (5.1).
- `internal/client/daemon/daemon.go` -- `Config.NetworkUp func() bool` (nil : aucun déclencheur) ; état mémoire du dernier relevé.
- `internal/client/daemon/conflicts.go` -- `ConflictVersions` : ajouter `DeviceSavedAt *time.Time \`json:"device_saved_at,omitempty"\`` et `ClockDoubtful bool \`json:"clock_doubtful,omitempty"\`` déjà décrits (facultatifs) au contrat ; rien ne les remplit encore. `Conflicts`, `Resolve` (refus `unsent_version`), `Later` : réutiliser.
- `internal/client/state/state.go` -- `ManualSessions map[string]bool \`json:"manual_sessions,omitempty"\``. `Save` passe déjà par `WriteFileAtomic` (fsync du fichier) ; ajouter le fsync du dossier après le renommage (Linux ; ignorer l'erreur sous Windows).
- `internal/client/netstate/` (nouveau) -- `WifiUp()` : interfaces `wl*` dont `operstate` vaut `up` sous `/sys/class/net` (racine injectable pour les tests) ; reprendre `internal/client/console/wifi.go` et faire déléguer la console. Hors Linux : false.
- `cmd/syncsave/main.go` -- `runDaemon` (l. 240) : drapeau `--if-enrolled` (état sans compte : sortie 0 sans verrou ni boucle) ; `cfg.NetworkUp = netstate.WifiUp` sous Linux ; `runLoop` (l. 342) appelle `CatchUp`. `deps` (l. 147) : ajouter ce qu'il faut pour injecter Wi-Fi, affichage et entrée dans les tests. `executor` (l. 465) inchangé.
- `cmd/syncsave/console.go` -- `runGate` (l. 102) : (1) obtenir l'exécuteur en attendant au plus quelques secondes un verrou tenu sans Démon joignable (sonde `Status` comme `dialDaemon`), sur l'horloge injectée, dans la borne globale de 10 s ; (2) passer le `SyncResult` à la porte ; (3) issue hors ligne : écran `gate.offline` 3 s avec entrée ouverte, B → code d'annulation ; (4) issue Conflit : écran ECR-43 piloté par la manette (`Conflicts`, `Resolve`, `Later` de l'exécuteur), puis code 0. Le code 0 reste la règle par défaut ; seul B pendant `gate.offline` annule.
- `cmd/syncsave/shutdown.go` (nouveau) -- `syncsave shutdown` : borne totale 20 s (horloge injectée) ; `Status.QueueLength` = 0 → code 0 sans écran ; Wi-Fi down → message hors réseau 1 s puis 0 ; sinon message d'envoi `{n}` puis `Sync` avec contexte borné ; toujours 0 ; chien de garde qui sort si `Sync` ignore l'annulation. Hors Linux : pas d'écran, même logique.
- `internal/client/console/gate.go` -- `RunGate` rend le `SyncResult` ou une issue enrichie (`GateOffline`, `GateConflict` en plus de `GateDone`/`GateUnverified`/`GateFailed`) ; écran hors ligne (3 s, B) et boucle ECR-43 testables avec horloge et entrée simulées.
- `internal/client/console/` (`events.go`, `input_linux.go`, `run.go`, `app.go`, `render.go`, `api.go`) -- événements d'appui ET de relâche (la répétition evdev `value 2` = toujours tenu) ; maintien mesuré sur l'horloge monotone, jauge `hold-to-confirm` (DESIGN.md : remplissage accent, piste border-subtle, 800 ms), tick plus fin pendant un maintien ; `API` : ajouter `Conflicts`, `Resolve`, `Later` (satisfaits par `*localapi.Client`) ; écran `ScreenConflict` (ECR-43) ajouté à `allScreens`/`sampleModel` ; accueil : entrée « À trancher ({n}) » en tête quand n > 0, ouverture des Conflits un par un, retour à l'accueil ; état global « Échec » + cause (clés `desktop.cause.*` existantes) tant qu'un Binding est `failed`.
- `i18n/{en,fr,es}/console.json` -- nouvelles clés seulement (vérifier qu'aucune n'existe dans un autre fichier de la langue) : accueil « À trancher ({n}) », « Échec », aides « annuler le lancement », « Maintenir … : reprendre », « plus tard », « envoyée »/« pas envoyée », « Les deux sont à l'abri. », choix impossible hors ligne, messages d'ECR-45 (envoi de {n} sauvegardes, pluriel par `_one`/`_other` comme `desktop.conflicts_*`, et hors réseau). Réutiliser `gate.offline`, `conflict.title`, `conflict.reassure`, `conflict.clock_warning`, `conflict.this_device`, `conflict.from_device`, `conflict.session`, `conflict.done`, `desktop.conflict.error.*`.
- `packaging/cfw/muos/init/syncsave-init.sh` -- lancer `syncsave daemon --if-enrolled` en arrière-plan (journal `state/daemon.log`) ; lier `hooks/halt-wrapper.sh` sur le script d'arrêt déclaré `halt_script=` (vide : pas de crochet), avec les mêmes témoins de contenu que pour RetroArch (fichier réel non vide, `cmp`) et sans jamais écrire à travers une liaison. `[HYPOTHÈSE : chemin du script d'arrêt de muOS, appelé avant l'envoi de SIGTERM à tous les processus]`.
- `packaging/cfw/muos/hooks/halt-wrapper.sh` (nouveau) -- `syncsave shutdown` (sous `timeout 25` si présent), puis exécute le vrai script d'arrêt lié sous `run/real/` avec ses arguments ; refuse de se lancer lui-même.
- `packaging/cfw/muos/hooks/retroarch-wrapper.sh` -- code d'annulation de la porte : sortie 0 sans RetroArch ni `finish` ; tout autre code : lancement comme avant.
- `packaging/cfw/muos/syncsave.conf.tmpl`, `muos.go`, `muos_test.go` -- `halt_script=` ; nouveau fichier dans `Files` et dans la liste exacte de `TestBuildArchiveContent`/`TestEmbeddedScripts` ; tests `sh` (faux `syncsave`, faux `mount`) adaptés sans affaiblir les assertions existantes.
- `internal/client/daemon/muos_test.go` -- scénarios Démon console + Démon PC face à `servicetest` (`Down`, `Hang`, `Up`, `Commits`) : modèle de `TestNoOverwriteMuOSCutDownload`. CM-1 de la CI compte les tests `TestNoOverwrite*` (au moins 9) : nommer ainsi les nouveaux tests INV-3.
- Réutiliser : `servicetest` (`Down`/`Hang`/`Up`), `fakeClock`/`gateClock`/`fakeAPI` des tests console, `newDevice`/`fakeExec` de `cmd/syncsave/main_test.go`, `posixShell`/`writeFile` de `muos_test.go`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/client/netstate/*` + test, `internal/client/console/wifi*.go` -- état Wi-Fi partagé -- E06-REQ-37, E06-REQ-38, AD-17
- [x] `internal/client/daemon/{daemon.go,sync.go,prepare.go,conflicts.go}`, `internal/client/state/state.go` + tests -- `NetworkUp`, `CatchUp`, sessions manuelles, champs de Conflit, fsync du dossier -- E06-REQ-38, E06-REQ-39, E06-REQ-48, E06-REQ-53
- [x] `internal/client/daemon/muos_test.go` -- scénarios hors réseau, rattrapage, Conflit au rattrapage, stabilité, RetroArch ouvert, OKR-4, coupure pendant l'envoi, deux Démons -- E06-REQ-34, E06-REQ-38 à E06-REQ-42, E06-REQ-52, INV-3
- [x] `internal/client/console/*` + tests de rendu et de machine d'état -- relâche et maintien, ECR-43, hors ligne 3 s, accueil À trancher et Échec -- E06-REQ-32, E06-REQ-33, E06-REQ-43 à E06-REQ-51
- [x] `i18n/{en,fr,es}/console.json` -- nouvelles clés, variables identiques -- INV-13
- [x] `cmd/syncsave/{main.go,console.go,shutdown.go}` + tests -- `--if-enrolled`, porte avec attente du verrou et issues, `shutdown` borné -- E06-REQ-32 à E06-REQ-37, E06-REQ-39, reste de la 6.1
- [x] `packaging/cfw/muos/*` + `muos_test.go` -- Démon au démarrage, crochet d'arrêt, annulation dans l'enveloppe -- E06-REQ-33, E06-REQ-35 à E06-REQ-39, E06-REQ-06

**Acceptance Criteria:**
- E06-REQ-36: WHEN `syncsave shutdown` runs against a Service that never answers, it shall exit 0 no later than 20 s on its clock, with every queued Version still in `state.json`.
- E06-REQ-38: WHEN the Wi-Fi goes from down to up with a non-empty queue, the background Daemon shall have the Version accepted by the Service within 60 s, without reading the player's storage to detect the network.
- E06-REQ-45: WHEN A is held for 799 ms, the conflict shall stay open ; WHEN held for 800 ms, the local Version shall be in the vault before the chosen one is written.
- E06-REQ-44: WHEN ECR-43 is rendered, both options shall have the same text sizes and colours, and no text shall rank or recommend a version.
- E06-REQ-06: WHEN the muOS package is built, every file shall lie under the application folder or be the init script.
- OKR-3/OKR-4: WHEN measurements are recorded, they shall stay in `state.json` and no request to the Service shall carry them (INV-19).

## Implementation Notes

- Vérifié sur ce poste : `gofmt`, `go vet` (hôte, windows, linux/arm64), `go mod tidy -diff`, `go mod verify`, `CGO_ENABLED=0 go build ./...` et les compilations croisées, `sh -n` script par script. Aucun test lancé (règle Defender) : la CI les exécute.
- `netstate.WifiUpIn` lit `class/net/wl*/operstate` ; partagé par la console (`wifi.go`) et le Démon (`Config.NetworkUp`, front montant dans `Tick`, faux à la première lecture).
- `Sync` marque les sessions ouvertes dans `state.ManualSessions` ; `CatchUp` (boucle du Démon au démarrage) ne marque rien ; `closeSession` : `Unattended = fetch ok && (envoyé || rien) && !manuel`.
- `WriteFileAtomic` fait un `fsync` du dossier après le renommage, au mieux (erreur ignorée : certaines cartes exFAT le refusent).
- `ConflictVersions` porte `device_saved_at` et `clock_doubtful` (déjà au contrat `localapi-v1.yaml`) ; rien ne les remplit encore côté Démon.
- Porte : `RunGateSync` classe Conflit, puis hors ligne (`service_unreachable` ou `unverified`/`offline`), une erreur de contexte = `unverified` sans écran ; l'enveloppe de préparation rend `ctx.Err()` quand son échéance (limite − 1 s) est passée. Attente du verrou tenu sans API locale : 5 s au plus, décomptées des 10 s. Code d'annulation `GateCancelled = 3`.
- `syncsave shutdown` : 20 s sur l'horloge injectée (`deps.ShutdownLimit`), `Sync` prévenu 2 s avant, chien de garde qui rend la main à 20 s même si `Sync` ignore l'annulation ; file vide : rien ; Wi-Fi coupé : message 1 s sans appel au Service.
- ECR-43 : même style pour les deux versions, focus par barre et fond seulement ; cette console d'abord puis l'ordre du Service `[HYPOTHÈSE]` ; date affichée seulement si connue.
- Enveloppe d'arrêt muOS : un script réel non vide mais non exécutable est lancé par `sh` (écart au brief, pour ne jamais bloquer l'extinction) ; `timeout` de busybox supposé présent `[HYPOTHÈSE]`.
- Scénarios hors réseau dans `internal/client/daemon/offline_test.go` (4 nouveaux `TestNoOverwrite*`, total 13 ≥ 9 pour CM-1). Non ajoutés : un test dédié « deux Démons » (couvert par le verrou existant et `--if-enrolled`) et un test dédié de la fenêtre de stabilité (couverte par les tests existants de `sync_test.go`).

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 14 findings — high 0, medium 7, low 5, false 0, maybe-false 0 (+ 2 moyens différés/rejetés ci-dessous comptés dans medium/low)
- findings:
  - `[medium]` `[patch]` E06-REQ-36/35 testés seulement avec un faux exécuteur — confié à l'implémenteur : test avec vrai `state.json` + servicetest `Hang`/`Up`.
  - `[medium]` `[patch]` ligne INV-3 (verrou) à moitié couverte (verrou jamais relâché) — confié : test où le verrou est relâché à 2 s puis prepare exécuté.
  - `[medium]` `[patch]` ligne INV-3 (coupure) couverte par un 503 propre, pas par une réponse perdue après commit — confié : bascule servicetest + `TestNoOverwrite…` renvoi accepté une seule fois.
  - `[medium]` `[patch]` E06-REQ-41/42 sans test muOS de stabilité, ni écriture après fermeture, ni liste de processus illisible — confié.
  - `[medium]` `[defer]` E06-REQ-48 inatteignable : `device_saved_at`/`clock_doubtful` jamais remplis (le Service ne les porte pas) — différé, hypothèse soumise à l'utilisateur.
  - `[medium]` `[patch]` ECR-43 dans la porte : `Conflicts`/`Games`/`Resolve`/`Later` sans échéance, B inerte jusqu'à 30 s si le Service pend — confié : échéance de 5 s par appel, jeu lancé si le chargement expire.
  - `[low]` `[reject]` lancement annulé par B : la session ouverte par le prepare reste ouverte puis est close « interrompue » — rare, une session interrompue n'est jamais comptée sans intervention ; la corriger demande une nouvelle opération du Démon.
  - `[low]` `[patch]` identifiants d'exigence faux dans trois commentaires de tests — confié.
  - `[low]` `[reject]` E06-REQ-32 : le test de la porte ne vérifie pas l'état `unverified` ; E06-REQ-51 testé avec un faux Status — l'état `unverified` hors ligne et l'effacement de `failed` sont des comportements E02 inchangés, déjà testés côté Démon.
  - `[low]` `[reject]` E06-REQ-45 : ordre coffre puis écriture non testé sur le chemin muOS — chemin `Resolve` + `fsx` inchangé, couvert par les tests de E02.
  - `[medium]` `[patch]` `halt-wrapper.sh` : un `timeout` busybox à syntaxe `-t` fait échouer en silence `syncsave shutdown` — confié : détection de la syntaxe, repli sans `timeout`.
  - `[low]` `[patch]` « Échec » sans cause quand `Cause` est vide — confié : repli `desktop.cause.generic`.
  - `[medium]` `[patch]` ECR-41 : moins de 6 jeux visibles avec « À trancher » ou une cause — confié : 6 jeux visibles dans tous les cas.
  - `[low]` `[patch]` le focus de l'accueil saute quand « À trancher » apparaît — confié : décaler l'index.

## Design Notes

- **Démon de fond** : lancé au boot seulement si la console a un compte (`--if-enrolled`) : avant l'appairage il n'y a rien à envoyer, et la mesure OKR-5 (`MarkFirstLaunch`) reste notée par le Démon que lance l'application. Un second Démon sort aussitôt (verrou).
- **Rattrapage** : la file est déjà reprise toutes les 30 s par `Tick` ; le front montant du Wi-Fi rend le rattrapage immédiat (même chemin que `woke`). Lire `/sys/class/net` n'est pas sonder le stockage (AD-17).
- **Porte** : hors ligne = erreur `service_unreachable` ou item `unverified` de cause `offline` arrivés avant 10 s ; un Service qui pend finit en `GateUnverified` sans écran de 3 s (jamais plus de 10 s de blocage). Conflit : aucune limite de temps sur ECR-43 (le joueur est devant la console, B est toujours offert) `[HYPOTHÈSE]`.
- **Code d'annulation** : une valeur unique (par exemple 3) que seule l'annulation par B produit ; toute autre sortie, erreur comprise, lance le jeu.
- **Extinction** : passe par `Sync` de l'exécuteur (API locale si le Démon tourne) ; marquer « manuelle » n'affecte que les sessions ouvertes, et aucune ne l'est à l'arrêt. `[HYPOTHÈSE : délais UX 3 s, 20 s, 1 s, 800 ms ; script d'arrêt de muOS et son ordre avant SIGTERM, à vérifier sur une vraie console]`.
- **OKR-3** : la règle E02 reste (`Unattended` = fetch ok et upload envoyé ou rien) ; on ajoute seulement l'action manuelle. `[HYPOTHÈSE : une session hors réseau (fetch non vérifié ou envoi en attente) n'est pas comptée sans intervention, comme sur PC]`.
- **Date de l'appareil** : le Démon ne reçoit pas encore de date d'appareil du Service ; l'écran affiche `conflict.clock_warning` dès que `clock_doubtful` est vrai et la date seulement si elle est connue. `[HYPOTHÈSE]`.

## Verification

Ne lancer aucun test ni binaire sur ce poste (règle Defender) ; la CI exécute les tests.

**Commands:**
- `gofmt -l $(git ls-files '*.go') internal/client/netstate cmd/syncsave` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: succès
- `GOOS=linux GOARCH=arm64 go vet ./internal/client/console/... ./internal/client/netstate/... ./cmd/syncsave/... ./packaging/cfw/muos/...` -- expected: succès
- `go mod tidy -diff` -- expected: aucune sortie
- `CGO_ENABLED=0 go build ./...` et `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o NUL ./cmd/syncsave` -- expected: succès
- `sh -n packaging/cfw/muos/mux_launch.sh packaging/cfw/muos/init/syncsave-init.sh packaging/cfw/muos/hooks/*.sh` -- expected: succès

**Manual checks (if no CLI):**
- Chaque ligne de la matrice a un test nommé qui la couvre (la CI le lancera).
- Contrôle manuel différé, par le fondateur, sur une vraie console muOS : jouer Wi-Fi coupé, éteindre, rallumer avec le Wi-Fi et retrouver la partie sur le PC.

## Auto Run Result

Status: built
- Construction livrée dans le commit 1f5826d (Démon au démarrage `--if-enrolled`, rattrapage au retour du Wi-Fi par `netstate`, `CatchUp`, sessions manuelles OKR-3, `syncsave shutdown` borné à 20 s, crochet d'arrêt muOS, porte hors ligne 3 s avec B = code 3, ECR-43 avec maintien de A 800 ms et B = Plus tard, accueil « À trancher (n) » et « Échec », attente du verrou dans la porte, i18n en/fr/es).
- Vérifications locales sur 1f5826d : gofmt vide, go vet (hôte, windows, linux/arm64), go mod tidy -diff vide, CGO_ENABLED=0 go build ./..., compilations linux/arm64 et linux/arm v7, sh -n des scripts. Aucun test lancé (règle Defender) : la CI les exécute.
- Revue rapide : 14 constats ; 10 correctifs confiés à l'agent d'implémentation (a5141d148532157ce), encore en cours au moment de rendre la main : NON vérifiés par l'orchestrateur ; 1 différé (E06-REQ-48), 3 rejetés (raisons au journal).
- Contrats, migrations : aucun. i18n : 12 clés neuves dans console.json (en, fr, es).
- followup_review_recommended: à décider après intégration des correctifs.

- Correctifs de revue intégrés le 2026-12-10 (`ad231cc`, les dix) : appels de la porte bornés à 5 s, repli de la syntaxe `timeout` de busybox, six jeux à l'accueil, focus stable, cause générique d'un échec, tests ajoutés (extinction sur vrai état, verrou relâché, réponse de commit perdue, sauvegarde instable, RetroArch ouvert), identifiants corrigés. Vérifications : gofmt, go vet (hôte, windows, linux/arm64), go mod tidy -diff, go build. Tests en CI seulement.
- followup_review_recommended: true

## Revue de suivi (2026-12-10)

Relecture critique des tests contre le code (aucun test lancé sur ce poste, règle Defender) et des garde-fous INV-3, extinction bornée, porte, INV-6/16.

**Constats corrigés**

- `[moyen]` CI rouge, `TestHoldConfirm799And800` : la confirmation `conflict.done` est un paragraphe qui passe sur deux lignes ; le test attendait un seul texte. Le test lit désormais les lignes ensemble (le rendu est juste).
- `[moyen]` CI rouge, `TestManualSyncMakesTheSessionAttended` : la donnée `progress` (8 octets) rétrécissait la sauvegarde de 18 octets du PC de plus de moitié : garde E02-REQ-35, `shrink_unconfirmed`. Données de test allongées (`progress of the console`, puis `more progress of the console`) ; les autres scénarios de `offline_test.go` restent au-dessus de la moitié.
- `[moyen]` ECR-43 débordait : avec un titre sur deux lignes et un refus de trois lignes (`desktop.conflict.error.service_unreachable` en fr/es, `generic` partout), `conflict.reassure` tombait sur la barre d'aide (calculé avec les vraies métriques de Go Regular/Bold : interligne 33 px à 24 px, 40 px à 30 px, 30 px à 22 px). Le titre tient sur une ligne (nom de jeu abrégé par une ellipse), l'avis du moment (refus ou hors ligne) remplace « Les deux sont à l'abri. » qu'il répète, plus d'espace après la dernière version. Test `TestConflictScreenFitsAboveTheGauge` (trois langues, quatre refus, hors ligne, version avec date et avertissement d'horloge).
- `[moyen]` `TestShutdownWithAHangingServiceKeepsTheQueue` non déterministe : l'horloge, poussée jusqu'à une minute toutes les 2 ms, pouvait dépasser 20 s entre la fin de la commande et la vérification, et le chien de garde dur pouvait rendre la main avec un `Sync` encore actif dans le dossier temporaire. L'horloge s'arrête à 18 s : la commande doit finir sans plus de temps, sans travail laissé derrière.
- `[bas]` Test ajouté : `halt-wrapper.sh` sans binaire `syncsave` (paquet à moitié copié) lance quand même le vrai script d'arrêt, chemin avec espace.

**Vérifié sans défaut**

- `TestHomeKeepsSixGames` : titre 24→64 (+12), état, cause, « À trancher », « Synchroniser », six jeux ; le dernier jeu finit à 402 px, filet de l'aide à 418 px, textes d'aide à 430 px : le test passe dans les trois langues.
- `TestGateCallsAreBounded`, tests de `conflict_test.go` et `home_test.go` : horloges simulées, pas d'ordre de goroutines (le seul délai réel est l'échéance de 10 ms d'un appel bloqué, borné).
- `TestGateTakesTheLockOnceReleased` : `flock` lie le verrou au descripteur, deux prises dans le même processus se refusent (Linux comme `LockFileEx` sous Windows) ; console sans compte : le prepare échoue aussitôt (`failed`), jamais l'écran hors ligne qui attendrait une horloge arrêtée.
- `muos_test.go` : les tests `sh` sautent sous Windows (`posixShell`) et le job « Windows tests » ne lance pas `./packaging/...` ; faux `timeout`, faux `mount` par le PATH sous Linux seulement.
- INV-3 : `fsx.checkRunning` refuse toute écriture si la liste des processus est illisible ; un commit dont la réponse est perdue est idempotent (Tête déjà égale à la Version : servicetest comme le magasin) ; `state.json` écrit par temporaire, fsync, renommage, fsync du dossier.
- Extinction : chien de garde sur l'horloge monotone, 18 s puis 20 s ; Démon figé (sonde de 1 s puis `Status` annulé à 18 s), Service qui pend, carte en lecture seule (le verrou ne se prend pas : sortie 0 immédiate) ; `halt-wrapper.sh` : `set -u`, guillemets, `|| true`, `exec` du vrai script, `timeout 25` en seconde borne.
- Porte : attente du verrou décomptée des 10 s ; B toujours actif sur ECR-43, appels bornés à 5 s ; une manette ou un écran en panne lancent le jeu.
- INV-6/16 : aucun `time.Now` ni date de modification dans le code de la story ; l'ordre d'ECR-43 est « cet appareil, puis l'ordre du Service ».

**Restes**

- `[bas]` ECR-43 avec une version de quatre lignes (date de l'appareil et avertissement d'horloge) ET un refus de trois lignes déborderait encore ; inatteignable tant que le Service ne fournit pas `device_saved_at` (E06-REQ-48 différé).
- `[bas]` `halt-wrapper.sh` qui se trouve lié sur lui-même sort en 1 sans lancer de script d'arrêt ; impossible avec les témoins du script d'init (fichier réel non vide, `cmp`), gardé tel quel.
- `[bas]` Sur une carte FAT/exFAT, une coupure pendant le renommage de `state.json` peut ramener l'état précédent : la Version reste protégée (détection par l'empreinte au démarrage suivant, INV-3/INV-6), mais la mesure OKR-4 en cours peut se perdre. `[HYPOTHÈSE : acceptable, à confirmer sur une vraie console]`
- Contrats, i18n, migrations : aucun changement.
