---
title: "Une sauvegarde reprend sur un second appareil, et un conflit garde les deux versions"
type: feature
ticket: '3'
created: '2026-12-08'
status: in-progress
baseline_revision: 'a5cbb72c29171bf73e5cfa32b4ecd302b4ac6aa3'
route: full
route_source: auto
risk: high
review: ''
review_source: ''
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/tickets/story-la-sauvegarde-passe-d-eden-a-lichii-meme-hors-reseau-plan.md
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E02-REQ-43, E02-REQ-44, E02-REQ-45, E02-REQ-46, E02-REQ-47, E02-REQ-48, E02-REQ-49, E02-REQ-50, E02-REQ-51, E02-REQ-52, E02-REQ-53, E02-REQ-54, E02-REQ-55, E02-REQ-56 ; INV-3, INV-4, INV-5, INV-8, INV-9, INV-14, INV-17, INV-18 ; OKR-3

**Problem:** Le Démon de la story 2.2 ne sait ni télécharger une Version d'un autre Appareil (`fetch_unavailable`), ni préparer un jeu sous une porte bornée, ni présenter, trancher ou reporter un Conflit ; le Service ne ferme aucun Conflit (`Commit` ne résout rien), ne garde aucun historique borné, n'offre ni flux de changements ni restauration, et aucune session n'est mesurée.

**Approach:** Service : téléchargement d'archive, route de résolution qui ferme le Conflit en gardant les deux Versions, flux de changements à curseur par Joueur, historique listé et élagué (10 dernières, moins de 30 jours, Tête, Conflits ouverts), migration `0004`. Démon : `prepare` (porte de 10 s, `unverified`), récupération vérifiée sous le profil local, `conflicts`, `resolve --take`/`--later`, `history`, `restore`, sessions OKR-3 et durée de session envoyée avec la Version ; deux Démons simulés face à un seul Service dans la CI.

## Boundaries & Constraints

**Always:** INV-3 : aucune écriture dans une Liaison dont le contenu frais diffère de sa base, ni tant qu'un Conflit de sa Sauvegarde est ouvert, ni pendant que l'émulateur tourne ; toute écriture passe par `fsx.Apply` (coffre puis échange par renommage, INV-7). INV-4, INV-8 : le Service ne supprime jamais la Tête ni une Version d'un Conflit ouvert ; résoudre un Conflit garde ses deux Versions dans l'historique. INV-5 : seul un choix explicite du joueur (`resolve --take`) ferme un Conflit ; aucune Version n'est présélectionnée, marquée « recommandée » ni départagée par une date (CONF-2, CONF-3) ; l'ordre de présentation est l'heure de réception du Service. INV-9 : chaque Liaison garde un des sept états, `failed` avec une cause ; `unverified` porte la cause `offline`. INV-14 : rien à saisir pour trouver Eden ou Lichii. INV-17 : premier rapprochement à contenu identique → base prise sans Conflit ; contenu différent sans base commune → Conflit ouvert par le Service. INV-18 : reporter laisse la version de l'Appareil en place et le Conflit ouvert. Toute écriture de Tête passe par une mise à jour conditionnelle (`head IS NOT DISTINCT FROM base`) d'une seule fonction du store. Aucune horloge d'Appareil dans une décision, un tri ou une mesure (INV-6, INV-16) : porte, durée de session et sondage en horloge monotone injectable ; heures de réception et élagage à l'heure du Service. Aucun dossier de profil ni de titre créé. Migration `0004` additive. `CGO_ENABLED=0`, aucune nouvelle dépendance de module. Données de test synthétiques (`internal/synthtest`). Code, identifiants, commentaires en anglais.

**Never:** interface graphique, écran de conflit, toasts (E04 à E06) ; appairage par code (E07, l'enrôlement par `admin enroll` reste) ; pile roketlab, copie restic, GlitchTip, sondes, télémétrie (story 2.4) ; pierres tombales ; normalisation de la casse du TitleID au Service et table de routes de l'API locale (reportés de 2.1, hors de cette story) ; création du dossier d'un jeu jamais lancé sur l'Appareil ; lister le stockage des blobs côté client ; lancer `go test`, `go run` ou un binaire construit sur ce PC, ou contourner la règle Defender ; commiter ou pousser (le parent commite).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E02-REQ-43, E02-REQ-45, INV-14 | second appareil | A (profil `ProfileA`) a envoyé la Tête H de TitleA ; B (Eden, profil `ProfileB`, dossier TitleA vide) enrôlé sur le même Joueur, `syncsave prepare` | B télécharge H (archive vérifiée), l'écrit sous `ProfileB/TitleA` ; Liaison `up_to_date` ; aucun dossier `ProfileA` sous l'arbre de B | archive reçue invalide : rien d'écrit, `behind`/`fetch_invalid` |
| E02-REQ-44 | porte | Service fermé (connexion refusée) ; puis Service qui accepte sans répondre, porte réglée à 50 ms | Liaisons préparées `unverified`/`offline`, aucune écriture ; `prepare` rend la main dans le délai de la porte | — |
| E02-REQ-46, INV-17 | rapprochement identique | B porte le même contenu que la Tête, sans base | base := Tête, `up_to_date`, aucun Conflit au Service | — |
| E02-REQ-47, INV-17 | rapprochement différent | B porte un autre contenu, sans base | Version de B envoyée avec base nulle ; le Service ouvre un Conflit (base nulle, deux Versions) ; Liaison `conflict` ; rien d'écrasé | — |
| E02-REQ-48 | création concurrente | deux Appareils valident en même temps deux contenus différents d'une Sauvegarde neuve, par l'API | une seule Sauvegarde ; un 200 et un 409 ; un Conflit ouvert | — |
| E02-REQ-49, INV-5 | conflit présenté | Conflit ouvert entre une Version de A (session 2 h) et une de B (née hors accroche) ; `syncsave conflicts` | deux Versions avec origine (« from PC » / « Eden on this PC »), durée de session (`7200000` ms / inconnue), heure de réception du Service, taille ; aucun champ ni libellé « recommandée » | Service injoignable : Conflits connus localement, `offline: true` |
| E02-REQ-50, INV-4, INV-7 | choix | `syncsave resolve --take <Version de A>` sur B | Tête = Version de A, Conflit `resolved`, les deux Versions dans l'historique ; dossier de B = Version de A ; version de B dans `vault/` | Tête déplacée entre-temps : relecture puis un seul nouvel essai ; Conflit déjà fermé : erreur `conflict_closed` |
| E02-REQ-51, E02-REQ-52, INV-18 | report | `syncsave resolve --later` puis `syncsave prepare` sur B | dossier de B inchangé à l'octet ; Conflit toujours ouvert au Service ; Liaison `conflict` ; puis `finish` après une partie : nouvelle Version rattachée au Conflit | — |
| E02-REQ-53, INV-8 | historique, vieilles Versions | 13 Versions d'une Sauvegarde reçues, dont 2 dans un Conflit ouvert, puis horloge du Service + 31 jours, élagage | gardées : 10 dernières, Tête, Versions du Conflit ouvert ; ligne de la 13e retirée ; son blob supprimé seulement 24 h plus tard | blob encore référencé par une autre ligne : gardé |
| E02-REQ-53 | historique, Versions récentes | 12 Versions reçues sur 12 jours, élagage | les 12 gardées | — |
| E02-REQ-54 | restauration | 10 Versions successives de TitleA ; `syncsave restore eden <TitleA> <8e Version>` | la 8e redevient Tête ; écrite dans le dossier, la version locale archivée dans `vault/` | Conflit ouvert : `conflict_open` ; Version élaguée : `version_gone` |
| E02-REQ-55 | flux de changements | A valide une nouvelle Tête ; B `sync`, ou boucle du démon après 15 min monotones | B l'apprend par `GET /v1/changes?since=<curseur>` (curseur mémorisé, avancé) et l'écrit ; aucun appel à `GET /v1/saves` pendant la synchro | curseur du Service plus petit que celui du Démon : réponse complète (`full`) |
| E02-REQ-56, OKR-3 | session mesurée | même processus : `prepare eden` (Tête écrite), horloge + 2 h, partie, `finish eden` (Version acceptée) | session `{fetch: ok, upload: sent, duration_ms: 7200000, unattended: true}` dans l'état ; `session_duration_ms` = 7200000 au Service | `finish` sans `prepare` : `fetch: none`, `unattended: false` ; envoi en file : `upload: pending` |
| INV-3 | non-écrasement | Liaison avec une modification non envoyée, Tête distante plus récente ; ou choix d'une Version pendant que l'émulateur tourne | aucun octet du dossier modifié ; Conflit (premier cas) ; `behind`/`emulator_running` puis écriture à la fermeture (second cas) | — |

</intent-contract>

## Code Map

- `internal/protocol/protocol.go` -- ajouter les types et codes de Design Notes (« Protocole ») ; `VersionInfo.DeviceName`.
- `internal/server/store/sync.go` -- `Commit` (garder la règle ; extraire la mise à jour conditionnelle de Tête dans `advanceHead`, seule instruction qui écrit une Tête ; incrément du curseur ; `unreferenced_since` remis à NULL), `attachToConflict`, `openConflict`, `Saves` (joindre `devices` pour `device_name` ; factoriser la lecture des Conflits ouverts pour `Changes`). Nouveau `history.go` : `Resolve`, `Changes`, `History`, `PruneHistory`, `SweepBlobs`. `export_test.go` : `SetClock` existe.
- `internal/server/store/migrations/0004_history.sql` -- nouvelle migration (Design Notes) ; ne pas toucher `0001` à `0003`.
- `internal/server/api/{api.go,handlers.go}` -- table `routes` (plusieurs méthodes par chemin déjà gérées par `dispatch`), interface `Store` ; nouveau `prune.go` (`Prune`, `RunPruner`). Réutiliser `writeProblem`, `internalError`, `version.BlobKey`, `blob.Store.Get/Delete`.
- `cmd/syncsave-server/main.go` -- `serve` : lancer `api.RunPruner` quand les blobs sont configurés, arrêté avec le serveur.
- `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml` -- décrire chaque nouvelle route (tests de contrat existants : `TestOpenAPIDescribesRoutes`, `internal/contracttest`).
- `internal/client/service/service.go` -- `Changes`, `GetBlob`, `Resolve`, `History` ; `do` reste pour le JSON, un chemin à part lit le flux binaire.
- `internal/client/servicetest/servicetest.go` -- faux Service : second Appareil, octets des blobs, nouvelles routes (Design Notes).
- `internal/client/state/state.go` -- champs facultatifs de Design Notes ; un `state.json` de 2.1 ou 2.2 se relit (`DisallowUnknownFields` reste).
- `internal/client/daemon/sync.go` -- `run(ctx, only, finish bool, mark)` devient `run(ctx, only, mode, mark)` ; `refresh` lit le flux de changements ; `stabilize`, `propagate` (téléchargement), `settle` (`unverified`), `enqueue`/`send` (durée de session), `Tick` (sondage), `retryable`. Nouveau `conflicts.go` (ou `prepare.go`) pour `Prepare`, `Conflicts`, `Resolve`, `Later`, `History`, `Restore`, sessions.
- `internal/client/daemon/daemon.go` -- `Executor`, `Config` (`GateTimeout`, `FetchTimeout`, `PollEvery`), `Ops` (débuts de session), codes d'erreur.
- `internal/client/localapi/{localapi.go,client.go}` -- nouvelles routes aux deux endroits (`routes`, `Handler`, `Client`) ; `statusOf` pour les nouveaux codes.
- `cmd/syncsave/main.go` -- sous-commandes et affichage (anglais, sans chemin ni jeton) ; `usage`.
- `internal/e2e/e2e_test.go` (+ nouveau `twodevices_test.go`) -- deux Démons face au vrai Service ; enregistreur des chemins de requêtes autour du handler.
- Tests existants à garder verts sans affaiblir leurs assertions : `internal/client/daemon/{daemon_test.go,sync_test.go}`, `cmd/syncsave/main_test.go`, `internal/server/{store,api}/*_test.go`, `internal/e2e`.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/protocol/protocol.go` -- types et codes -- socle partagé.
- [ ] `internal/server/store/migrations/0004_history.sql`, `internal/server/store/sync.go`, `internal/server/store/history.go` (+ `history_test.go`) -- `advanceHead`, curseur, `Resolve`, `Changes`, `History`, `PruneHistory`, `SweepBlobs` ; tests `TestResolveClosesConflictKeepsBothVersions`, `TestResolveRefusals` (fermé, choix invalide, base périmée, autre Joueur), `TestChangesCursor`, `TestHistoryListsVersionsWithDeviceNames`, `TestCommitRestoresAnOlderVersion`, `TestPruneKeepsTenLastHeadAndOpenConflict`, `TestPruneKeepsVersionsYoungerThan30Days`, `TestSweepBlobsWaitsOneDay` -- E02-REQ-50, 53, 54, 55.
- [ ] `internal/server/api/{api.go,handlers.go,prune.go}` (+ tests) -- routes `GET /v1/blobs/{version_id}`, `GET /v1/changes`, `POST /v1/conflicts/{conflict_id}/resolution`, `GET /v1/saves/{save_id}/versions` ; `Prune` ; tests `TestAPIGetBlob` (200 octets identiques, autre Joueur 404, inconnu 404), `TestAPIResolveConflict`, `TestAPIChanges` (since invalide 400), `TestAPIHistory`, `TestAPIConcurrentCreation` (E02-REQ-48), `TestPruneDeletesSweptBlobFiles` -- E02-REQ-48, 50, 53, 55.
- [ ] `cmd/syncsave-server/main.go` -- élagueur lancé avec `serve`.
- [ ] `contracts/openapi/syncsave-v1.yaml` -- nouvelles routes, schémas, codes.
- [ ] `internal/client/service/service.go` (+ test) -- `Changes`, `GetBlob` (flux borné à la taille maximale, erreur problem+json lue comme ailleurs), `Resolve`, `History`.
- [ ] `internal/client/servicetest/servicetest.go` -- Design Notes.
- [ ] `internal/client/state/state.go` (+ test) -- champs nouveaux facultatifs ; test de relecture d'un état de 2.2.
- [ ] `internal/client/daemon/*` (+ `prepare_test.go`, `conflicts_test.go`) -- Design Notes ; tests `TestPrepareFetchesTheHeadOfAnotherDevice`, `TestPrepareOfflineIsUnverified`, `TestPrepareGateGivesUp`, `TestPrepareIdenticalContentNeedsNoConflict`, `TestPrepareDifferentContentOpensConflict`, `TestFetchedArchiveIsVerified`, `TestConflictsListsBothVersions`, `TestResolveTakesTheOtherDevice`, `TestResolveTakesThisDevice`, `TestLaterKeepsLocalVersion`, `TestRestoreOlderVersion`, `TestSessionIsRecorded`, `TestSessionDurationGoesWithTheCommit`, `TestTickPollsTheChangesFeed`, `TestUnverifiedIsRetried`, et au moins deux tests `TestNoOverwrite…` nouveaux : `TestNoOverwriteUnsentChangeOnPrepare`, `TestNoOverwriteResolveWhileEmulatorRuns` (contrôle en plus du ticket) -- E02-REQ-43 à 56.
- [ ] `internal/client/localapi/*`, `contracts/localapi/localapi-v1.yaml` (+ tests) -- routes de Design Notes.
- [ ] `cmd/syncsave/main.go` (+ `main_test.go`) -- `prepare`, `conflicts`, `resolve`, `history`, `restore` ; tests d'analyse des arguments et d'affichage (aucun « recommended »).
- [ ] `internal/e2e/twodevices_test.go` -- `TestE2ESecondDeviceFetchesUnderItsProfile`, `TestE2EOfflineEditsMakeAConflictWithTwoVersions` (puis `Conflicts` et `Resolve`), `TestE2EFirstReconciliation`, `TestE2ELaterKeepsLocalAndConflictOpen`, `TestE2ERestoreEighthVersion`, `TestE2ESessionMeasured`, `TestE2EChangesFeedNoSavesListing` -- OQ-7.
- [ ] `.github/workflows/ci.yml` -- vérifier que les jobs couvrent tout nouveau paquet (`./internal/core/...`, `./internal/client/...`, `./cmd/syncsave/...` déjà dans le job Windows) ; ne rien changer sinon.

**Acceptance Criteria:**
- E02-REQ-43: WHEN `syncsave prepare` s'exécute avec le Service joignable, the Daemon shall écrire la Tête dans le dossier local avant de rendre la main, et ne bloquer jamais plus que le délai de la porte (10 s par défaut) pour ses appels au Service.
- E02-REQ-55: WHEN `sync`, `prepare` ou un tour de la boucle s'exécute, the Daemon shall interroger le Service par `GET /v1/changes` avec le curseur mémorisé, et jamais par une liste du stockage.
- Suite de revue 2.1: WHEN le joueur choisit la Tête ou la Version entrante d'un Conflit ouvert, the Service shall fermer ce Conflit et garder ses deux Versions.
- INV-5: WHEN les Versions d'un Conflit sont présentées (API locale, CLI), the Daemon shall ne marquer aucune d'elles et les ordonner par heure de réception du Service seulement.
- OKR-3: WHEN `syncsave status` s'exécute, the CLI shall afficher le compte des sessions enregistrées et de celles réussies sans intervention.
- Contrats: WHEN les tests tournent, each route du Service et de l'API locale shall figurer dans son fichier OpenAPI.

## Implementation Notes

Construit le 2026-12-08 ; aucun test lancé sur ce PC (règle Defender) : les commandes de Verification passent (gofmt, vet ×3, builds, `go mod tidy -diff`, `go mod verify` ; Docker absent, Compose non contrôlé), les tests tournent dans la CI après le push.

- Service : migration `0004_history.sql`, `store/history.go` (`Resolve`, `Changes`, `History`, `PruneHistory`, `SweepBlobs`), `advanceHead` seule écriture de Tête, curseur `players.change_seq` ; `api/prune.go` (`Prune`, `RunPruner`, lancé par `serve`) ; quatre routes au contrat OpenAPI.
- Démon : `run(ctx, only, mode, mark)` avec `modeSync`, `modeFinish`, `modeClosed` (fermeture vue par la boucle), `modePrepare` ; `refresh` par `GET /v1/changes` ; téléchargement vérifié dans `prepare.go` ; `conflicts.go` pour `Conflicts`, `Resolve`, `Later`, `History`, `Restore` ; sessions OKR-3 ; sondage du flux par `Tick`.
- API locale, contrat local et CLI : six routes, cinq sous-commandes, ligne de sessions de `status`.
- e2e : `internal/e2e/twodevices_test.go`, enregistreur des requêtes autour du handler dans `e2e_test.go`.

Hypothèses déjà prises par le plan (recopiées) :
- [HYPOTHÈSE : `prepare` n'écrit que dans un dossier de titre qui existe déjà sous le profil local (vide compris) ; un jeu jamais lancé sur l'Appareil y arrive au premier lancement, par rapprochement.]
- [HYPOTHÈSE : l'élagage tourne une fois au démarrage du Service puis toutes les heures (`api.DefaultPruneEvery`).]
- [HYPOTHÈSE : une Version restaurée garde son heure de réception, son parent, son Appareil et sa durée de session d'origine.]
- [HYPOTHÈSE : pas de fenêtre de stabilité dans la porte : avant le jeu la Sauvegarde est stable.]
- [HYPOTHÈSE : `prepare` sort en code 0 avec des Liaisons `unverified` ou `conflict`, en code 1 seulement si une Liaison est `failed`.]
- [HYPOTHÈSE : une session est comptée à la fin de `finish` ; un envoi parti plus tard en rattrapage ne la rend pas réussie a posteriori.]
- [HYPOTHÈSE : `conflicts` liste tous les Conflits ouverts du compte, y compris ceux d'un jeu absent de cet Appareil.]
- [HYPOTHÈSE : reporter (`resolve --later`) n'appelle pas le Service.]

Hypothèses prises pendant la construction (à valider par l'utilisateur) :
- [HYPOTHÈSE : le fichier d'une archive est supprimé au plus tôt 24 h (`api.BlobGrace`) après le dernier élagage qui l'a laissée sans ligne de Version ; une nouvelle validation de la Version efface cette marque.]
- [HYPOTHÈSE : l'élagage supprime les Conflits résolus qui nomment une Version élaguée (les clés étrangères l'exigent) ; la trace de ces résolutions est alors perdue.]
- [HYPOTHÈSE : le curseur n'avance ni pour un dépôt répété qui retombe sur un Conflit déjà ouvert, ni pour la validation de la Tête elle-même, ni pour un élagage.]
- [HYPOTHÈSE : une seule clé de verrou consultatif couvre tout l'élagage ; une seconde instance saute les Sauvegardes pendant ce temps.]
- [HYPOTHÈSE : un fichier d'archive dont la suppression échoue reste orphelin (sa fiche est déjà supprimée) ; il est journalisé avec son `version_id`, sans chemin, pour un nettoyage manuel.]
- [HYPOTHÈSE : sans réponse du Service dans le run, une Tête sans archive locale donne `behind`/`fetch_failed` (réessayée par la boucle toutes les 30 s) ; `fetch_unavailable` est réservé au 404 du Service.]
- [HYPOTHÈSE : à la fin d'un `finish`, une Liaison `local_changes` (contenu encore instable) compte comme envoi `pending` dans la session.]
- [HYPOTHÈSE : quand la boucle voit un émulateur se fermer, elle n'enregistre une session que si un `prepare` l'a ouverte ; un `finish` explicite en enregistre toujours une (`fetch: none` sans `prepare`), pour ne pas compter deux fois la même partie.]
- [HYPOTHÈSE : la durée de session d'une Version en file survit à un redémarrage (portée par l'entrée de file) ; une session ouverte par le `prepare` d'un processus précédent n'a pas de durée.]
- [HYPOTHÈSE : `conflicts`, `resolve`, `history` et `restore` lisent `GET /v1/saves` ; E02-REQ-55 (jamais de liste pendant la synchro) vise `sync`, `prepare` et la boucle.]
- [HYPOTHÈSE : une Version choisie qui figure dans deux Conflits ouverts ferme le premier listé ; l'autre reste ouvert.]
- [HYPOTHÈSE : `later` avec un identifiant de Conflit ou une Version que cet Appareil ne connaît pas rend `unknown_version`.]
- [HYPOTHÈSE : `restore` rend aussi `conflict_open` quand l'historique du Service montre une Version dans un Conflit ouvert que cet Appareil ne connaît pas encore.]
- [HYPOTHÈSE : une archive téléchargée est bornée à 512 Mio + 64 Mio d'en-têtes compressés.]
- [HYPOTHÈSE : après un 409, l'élément de la Liaison envoyée porte l'action `conflict`, et un `fetch` décidé avant le 409 qui n'a rien écrit devient `none`.]
- [HYPOTHÈSE : le décompte des Liaisons `unverified` est une ligne à part après la ligne de résumé de la CLI, qui reste inchangée.]
- [HYPOTHÈSE : hors ligne, `syncsave conflicts` affiche une seule fois en tête que la liste vient de cet appareil.]
- [HYPOTHÈSE : une Version de cet appareil sans émulateur qui la détient s'affiche « from <nom de l'appareil> », ou « from this device » sans nom ; « from another device » pour un autre appareil sans nom.]
- [HYPOTHÈSE : pour un Conflit pas encore envoyé (sans identifiant), la CLI propose `syncsave resolve --later` sans argument, pour ne désigner aucune Version.]
- [HYPOTHÈSE : l'API locale refuse en 400 `invalid_request`, avant tout appel au Démon, une `version`, un `adapter` ou un `title_id` vide, et un historique sans ses deux paramètres.]
- [HYPOTHÈSE : `resolve --take` et `restore` n'affichent la synchro qui suit que si elle a des éléments ; la ligne de sessions de `status` s'affiche toujours, même à zéro.]
- [HYPOTHÈSE : `deps.Executor` est ajouté à la CLI pour que les tests injectent un faux Démon ; nil en production.]
- [HYPOTHÈSE : dans les e2e, le second Appareil est enrôlé sur le Joueur existant par `store.EnrollDevice`, comme `admin enroll` ; l'horloge du Service y est réelle (`store.SetClock` n'est pas exporté), l'ordre de réception repose sur des validations successives.]

## Plan Change Log

## Review Triage Log

## Design Notes

**Contraintes d'exécution (impératives).** Une règle ASR de l'informatique bloque tout exécutable fraîchement compilé sur ce PC : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner (pas de WASM, pas de copie de binaires, pas de réglage Defender, pas d'autre interpréteur). Seules les commandes de Verification tournent ici ; les tests tournent dans la CI GitHub : les écrire complets, sans attente réelle (horloge simulée ; seule la porte du test `TestPrepareGateGivesUp` attend 50 ms réelles). Toute édition contenant des barres obliques inverses (chemins Windows, JSON, regex) se fait par l'outil Edit ou Write, jamais par un heredoc du shell. Ne pas commiter. Ordre de travail, l'arbre restant compilable : protocole → Service (migration, store, api, élagueur, contrat) → client du Service et faux Service → état → Démon → API locale, CLI, contrat → e2e. Une fois le protocole écrit, le Service et le client peuvent être confiés en parallèle à deux sous-tâches bornées. Budget de temps : environ 70 minutes en tout ; ne jamais attendre une commande sans progrès. Si le temps manque, livrer dans cet ordre, l'arbre toujours compilable et vérifié par les commandes de Verification : Service et Démon avec leurs tests, puis API locale et CLI, puis e2e ; signaler dans le rapport ce qui manque.

**Protocole** (noms JSON fixés) : codes `conflict_not_found`, `conflict_closed`, `invalid_choice` ; `VersionInfo.DeviceName` (`device_name`) ; `ChangesResponse{cursor string, full bool, saves []SaveInfo}` ; `ResolveRequest{version_id, base_version_id *string}` ; `ResolveResponse{save_id, conflict_id, head}` ; `HistoryVersion{VersionInfo (embarqué), head bool, in_open_conflict bool}` ; `HistoryResponse{save_id, key, head *string, versions []HistoryVersion}` (Versions par `received_at` décroissant, puis `version_id`).

**Migration `0004_history.sql`** : `players.change_seq bigint NOT NULL DEFAULT 0` ; `saves.change_seq bigint NOT NULL DEFAULT 0` + index `(player_id, change_seq)` ; `conflicts.resolved_at timestamptz NULL`, `resolved_by_device_id uuid NULL REFERENCES devices (id)`, `resolved_version_id text NULL` ; `blobs.unreferenced_since timestamptz NULL` ; index `versions (save_id, received_at DESC)`.

**Curseur** : dans toute transaction qui écrit une Tête, ouvre un Conflit, y rattache une Version ou le résout : `UPDATE players SET change_seq = change_seq + 1 WHERE id = $joueur RETURNING change_seq`, puis `saves.change_seq` = cette valeur. Le verrou de ligne du Joueur ordonne les écrivains d'un même Joueur jusqu'au COMMIT : aucun trou visible. Ordre des verrous partout : ligne `saves` (FOR UPDATE), puis `conflicts`, puis `players`. `Changes(player, since)` : transaction REPEATABLE READ READ ONLY ; curseur = `players.change_seq` ; Sauvegardes `change_seq > since` (toutes si `since = 0` ou `since >` curseur, alors `full = true`) avec leurs Conflits ouverts et `device_name`. `GET /v1/changes?since=<entier ≥ 0>` (absent = 0, autre chose → 400 `invalid_request`).

**Résolution** (`POST /v1/conflicts/{conflict_id}/resolution`, `Store.Resolve`) : lire `save_id` du Conflit (Joueur filtré ; absent → 404 `conflict_not_found`) ; verrouiller la Sauvegarde, puis le Conflit ; fermé → 409 `conflict_closed` ; `version_id` ∉ {Tête du Conflit, Version entrante} → 422 `invalid_choice` ; Tête de la Sauvegarde ≠ `base_version_id` → 409 `head_changed` (problem avec `head`, `save_id`, `conflict_id`), rien ne change ; sinon `advanceHead` si la Version choisie n'est pas déjà la Tête, Conflit `resolved` (date, Appareil, Version choisie), curseur ; 200 `ResolveResponse`. Aucune Version supprimée. Les autres Conflits ouverts de la Sauvegarde restent ouverts.

**Historique et élagage** (AD-04, AD-20) : `History(player, save_id)` → toutes les lignes `versions` de la Sauvegarde (404 `not_found` pour un autre Joueur). `PruneHistory(ctx)` : pour chaque Sauvegarde de plus de 10 Versions, une transaction : `pg_try_advisory_xact_lock` (constante ; non obtenu → Sauvegarde sautée), verrou de la ligne `saves`, victimes = rang > 10 par `received_at DESC, version_id DESC` ET `received_at <` maintenant − 30 jours ET ≠ Tête ET hors de tout Conflit ouvert ; suppression des Conflits fermés qui les nomment (clé étrangère), puis des lignes `versions` ; `blobs.unreferenced_since = now` pour celles qu'aucune autre ligne ne nomme. `SweepBlobs(ctx, grace=24h)` : `DELETE FROM blobs WHERE unreferenced_since < now − grace AND` aucune ligne `versions` `RETURNING player_id, version_id` ; l'appelant (`api.Prune`) supprime ensuite chaque fichier par `blob.Store.Delete` (absent toléré, journalisé sans chemin). `Commit` remet `unreferenced_since` à NULL pour la Version validée. `RunPruner` : un passage au démarrage puis toutes les heures `[HYPOTHÈSE]`. Une Version restaurée garde son heure de réception d'origine `[HYPOTHÈSE]`.

**Téléchargement** (`GET /v1/blobs/{version_id}`) : fiche `blobs` du Joueur requise (sinon 404 `not_found`) ; flux `blob.Store.Get`, `Content-Type: application/octet-stream`, `Content-Length` = `compressed_bytes`. Côté Démon : fichier temporaire dans `<état>/versions/`, `version.VerifyArchive` sur le flux recopié (`io.TeeReader`), `Sync`, renommage en `<64 hex>.tar.zst` ; échec → fichier supprimé.

**Faux Service** (`servicetest`) : `Token2`/`DeviceID2`, noms d'Appareils « PC » et « VM » ; garde les octets de chaque archive ; Versions par Sauvegarde (parent, Appareil, durée, heure de réception = base fixe + n secondes, taille) ; `GET /v1/blobs/{id}`, `GET /v1/changes` (curseur entier, `change` incrémenté à chaque mutation), résolution, historique, mêmes règles que le store ; `CorruptNextBlob()` ; `Calls(method, path)` compte les requêtes reçues.

**État local ajouté** : `State.ChangesCursor` (`changes_cursor`), `State.OpenSessions map[adapter]fetch` (`open_sessions`), `State.Sessions []Session` (`sessions`, 100 dernières) avec `Session{adapter, fetch ("ok"|"unverified"|"conflict"|"failed"|"none"), upload ("sent"|"nothing"|"pending"|"conflict"|"failed"), duration_ms *int64, unattended bool}` ; `SaveState.SaveID` (`save_id`), `SaveState.Postponed` (`postponed`) ; `QueueEntry.SessionDurationMS` (`session_duration_ms`). `Ops.sessionStarts map[adapter]time.Duration` (mémoire du processus). `Config.GateTimeout` (0 → 10 s), `Config.FetchTimeout` (0 → 5 min), `Config.PollEvery` (0 → 15 min).

**`run` et ses trois modes** (`modeSync`, `modeFinish`, `modePrepare`) :
1. `refresh` : `Changes(ChangesCursor)`, ou `Changes("")` si une `SaveState` vient d'être créée dans ce run (Sauvegarde jamais suivie ici). `full` → règle de 2.2 (Sauvegarde absente : `ServiceHead` nil, Conflit oublié) ; sinon seules les Sauvegardes listées changent. `SaveID` noté ; curseur enregistré.
2. `modePrepare` : un seul `context.WithTimeout(GateTimeout)` borne tous les appels au Service du run (changements, téléchargements, file) ; aucune fenêtre de stabilité : un candidat dont l'émulateur tourne n'est pas envoyé (`local_changes`, cause `emulator_running`), les autres partent tout de suite `[HYPOTHÈSE : avant le jeu la Sauvegarde est stable]`. Hors porte, un téléchargement est borné par `FetchTimeout`.
3. `propagate` : Tête sans archive locale et Service joignable dans ce run → téléchargement puis `fsx.Apply` (inchangé) ; 404 → `behind`/`fetch_unavailable` ; archive invalide → `behind`/`fetch_invalid` ; transport ou 5xx → `behind`/`fetch_failed` (passagère, réessayée), ou `unverified`/`offline` en `modePrepare`. Le dossier de destination est celui de la Liaison locale : la Version arrive sous l'UUID de profil de cet Appareil (E02-REQ-45), rien d'autre à traduire pour `eden_profile_uuid`.
4. `settle` : en `modePrepare`, si le Service n'a pas répondu (ou porte écoulée), une Liaison source qui serait `up_to_date` ou `behind` devient `unverified`/`offline` ; `retryable` y ajoute `unverified` (boucle : nouvel essai toutes les 30 s).
5. Sessions : `Prepare(adapter)` note `sessionStarts[a] = now` et `OpenSessions[a]` = issue du fetch pour chaque Adaptateur préparé (`conflict` si une Liaison est `conflict`, sinon `unverified`, sinon `failed` si une est `failed` ou `behind`, sinon `ok`). `Finish(adapter)` : avant la file, `QueueEntry.SessionDurationMS = mark − sessionStarts[a]` pour les entrées de ce finish quand le début est en mémoire ; après la file, une `Session` par Adaptateur (celui nommé, ou chacun de `OpenSessions` pour `finish` sans argument) : upload = `failed` > `conflict` > `pending` > `sent` (une Version de l'Adaptateur acceptée dans ce run) > `nothing` ; `fetch` = `OpenSessions[a]` ou `none` ; `unattended = fetch == ok && upload ∈ {sent, nothing}` `[HYPOTHÈSE : un envoi parti plus tard en rattrapage ne rend pas la session réussie a posteriori]` ; entrées de session effacées. `send` met `SessionDurationMS` dans le commit.
6. `Tick` : en plus de 2.2, un `run` de synchro si `PollEvery` s'est écoulé depuis le dernier run (sondage du flux, AD-17).

**Opérations nouvelles** (`Executor`, API locale, CLI ; une référence de Version = identifiant complet ou préfixe hexadécimal d'au moins 8 caractères, avec ou sans `sha256:` ; aucun → `unknown_version`, plusieurs → `ambiguous_version`) :
- `Prepare(ctx, adapter)` → `SyncResult` ; local `POST /v1/prepare` `{"adapter"?}` ; CLI `syncsave prepare [<emulator>]` (code 1 si une Liaison est `failed` ; `conflict` et `unverified` affichés, code 0 `[HYPOTHÈSE]`).
- `Conflicts(ctx)` → `ConflictsResult{conflicts:[{key, conflict_id, postponed, versions:[{version_id, this_device, adapter, device_name, session_duration_ms|null, received_at|null, size_bytes|null}]}], offline}` : en ligne, tous les Conflits ouverts du compte (`GET /v1/saves`, lecture seule, sans écrire l'état) `[HYPOTHÈSE : y compris ceux d'un jeu absent de cet Appareil]`, plus les Conflits locaux pas encore envoyés (taille tirée de la file, réception nulle, en fin de liste) ; `adapter` = Liaison de cet Appareil qui détient la Version (`ConflictVersionID`, puis contenu, puis base) ; hors ligne, les Conflits connus de l'état, `offline: true`. Local `GET /v1/conflicts` ; CLI `syncsave conflicts` : par Version une ligne de même forme (`<8 hex>  Eden on this PC | from <appareil>  session 2h00m | unknown  received <RFC 3339 UTC> | not sent yet  <n> bytes`) et la commande à taper.
- `Resolve(ctx, ref)` → `ResolveResult{key, conflict_id, chosen, head, sync SyncResult}` : Service requis (`service_unreachable` sinon) ; `GET /v1/saves`, Conflit ouvert qui contient la Version, `POST …/resolution` avec base = Tête du Service ; 409 `head_changed` → relecture et un seul nouvel essai ; `conflict_closed`/`conflict_not_found` → erreur `conflict_closed`. Succès : `ServiceHead` = Tête ; chaque Liaison de la Sauvegarde qui détient une `ConflictVersionID` prend cette Version pour base (taille tirée de l'historique ou de la file), puis `ConflictID`, `ConflictVersionID`, `ServiceConflictID`, `LocalConflict`, `Postponed` effacés ; puis `run(modeSync)`, qui télécharge et écrit la Version choisie avec le coffre, ou rouvre un Conflit si une modification non envoyée existe (INV-3). Local `POST /v1/resolutions` `{"version"}` ; CLI `syncsave resolve --take <version>`.
- `Later(ctx, ref)` → `LaterResult{conflicts:[{key, conflict_id}]}` : `Postponed = true` sur la Sauvegarde du Conflit désigné (Version ou identifiant de Conflit), ou sur toutes celles en conflit si `ref` est vide ; aucun appel au Service, aucune écriture de dossier. Local `POST /v1/postponements` `{"ref"?}` ; CLI `syncsave resolve --later [<version|conflict>]`.
- `History(ctx, adapter, title)` → `HistoryResult{key, save_id, versions:[{… mêmes champs que conflicts …, head, in_open_conflict}]}` par `GET /v1/saves/{save_id}/versions` (Sauvegarde inconnue du Service → `unknown_save`). Local `GET /v1/history?adapter=&title_id=` ; CLI `syncsave history <emulator> <title-id>`.
- `Restore(ctx, adapter, title, ref)` → `RestoreResult{key, version_id, head, sync}` : Conflit ouvert → `conflict_open` ; Version cherchée dans l'historique ; `Commit{key, version_id, base = Tête du Service}` sans envoi de blob ; 422 `blob_missing` → `version_gone` ; 409 → Conflit noté, résultat `conflict` ; 200 → `run(modeSync)`. Local `POST /v1/restorations` `{"adapter","title_id","version"}` ; CLI `syncsave restore <emulator> <title-id> <version>`.
- `Status` : `StatusResult.sessions` (dernières sessions) ; la CLI affiche « N sessions, M without intervention ».

**Hypothèses déjà prises par ce plan** (à recopier dans Implementation Notes) : `prepare` n'écrit que dans un dossier de titre qui existe déjà sous le profil local (vide compris) — un jeu jamais lancé sur l'Appareil y arrive au premier lancement, par rapprochement ; élagage horaire ; Version restaurée avec son heure de réception d'origine ; pas de fenêtre de stabilité dans la porte ; `unverified` en code 0 ; sessions comptées à la fin de `finish` ; `conflicts` liste tous les Conflits du compte ; reporter n'appelle pas le Service.

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...`, puis `GOOS=windows go vet ./...`, puis `GOOS=linux go vet ./...` -- expected: aucun diagnostic (types des tests compris)
- `CGO_ENABLED=0 go build ./...`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave`, `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/syncsave` -- expected: succès
- `go mod tidy -diff`, `go mod verify` -- expected: aucun écart ; all modules verified
- `docker compose --env-file deploy/roketlab/.env.example -f deploy/roketlab/compose.dev.yaml config -q` si Docker est présent -- expected: succès (pile inchangée)
- CI GitHub après le push de l'utilisateur (`go test` interdit sur ce PC) : jobs `go`, `windows`, `docker` verts -- expected: tous les tests nommés dans Tasks verts, tests existants verts, pas CM-1 avec au moins 4 lignes `--- PASS: TestNoOverwrite` (9 attendues).

**Manual checks (if no CLI):**
- Verify manuel du fondateur (`hitl: true`), sur la VM Windows de roketlab comme second appareil (OQ-7), une fois la CI verte : enrôler la VM sur le même Joueur ; avec une sauvegarde Eden plus ancienne du même jeu, `syncsave scan` trouve Eden sans chemin saisi (INV-14) ; `syncsave prepare` ouvre un Conflit à deux Versions ; `syncsave conflicts` les montre sans en recommander une ; `syncsave resolve --take <Version du PC>` place la sauvegarde du PC sous le profil local de la VM ; `syncsave history eden <TitleID>` montre la vieille sauvegarde, que `syncsave restore` peut reprendre. Contrôle en plus : provoquer le Conflit avec Eden ouvert sur la VM et vérifier qu'aucun fichier n'est écrit avant sa fermeture.
