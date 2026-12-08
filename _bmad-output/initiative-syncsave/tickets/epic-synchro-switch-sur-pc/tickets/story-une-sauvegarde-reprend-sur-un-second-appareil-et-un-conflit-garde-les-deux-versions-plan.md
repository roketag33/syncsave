---
title: "Une sauvegarde reprend sur un second appareil, et un conflit garde les deux versions"
type: feature
ticket: '3'
created: '2026-12-08'
status: built
baseline_revision: 'a5cbb72c29171bf73e5cfa32b4ecd302b4ac6aa3'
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
  - _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/tickets/story-la-sauvegarde-passe-d-eden-a-lichii-meme-hors-reseau-plan.md
  - AGENTS.md
warnings: [oversized]
deferred:
  - summary: >-
      Resolve can move the Head back to a side of the Conflict when another Version, in neither side, became the Head while the Conflict stayed open.
    evidence: |-
      Quick lens, 2026-12-08. Store.Commit advances the Head while a Conflict is open (an offline queue entry without conflict_id whose base is the Head); Store.Resolve only checks base == current Head, and the Daemon passes the Head it just re-read and retries once on head_changed, so the INV-3 guard never covers what the player saw. syncsave conflicts shows only the two sides: keeping one moves the Head back; the passed Version stays in the history and the vault (no loss). Fix needs a Service rule (a commit continuing one side moves that side, INV-18) or showing the current Head: decision for the founder.
      Follow-up review, 2026-12-08: this is also a gap against INV-5. A Version X2 sent after the Conflict opened is passed without ever being offered to the choice of the player; it stays in the vault and the history.
    location: >-
      internal/server/store/history.go (Resolve), internal/server/store/sync.go (Commit), internal/client/daemon/conflicts.go (Resolve)
    severity: medium
  - summary: >-
      A sweep of an orphan blob can race with a new upload of the same archive and leave a committed Version without its file.
    evidence: |-
      Quick lens, 2026-12-08. SweepBlobs deletes the blobs row and commits, then Prune deletes the file; a PUT in between sees no row, fsblob.Put finds the file still there and succeeds without writing (os.Link ErrExist), RecordBlob recreates the row, then Prune deletes the file; Commit only checks the row. Needs a Version pruned more than 24 h ago to be uploaded again: narrow window.
    location: >-
      internal/server/api/prune.go (Prune), internal/server/api/handlers.go (PUT blob), internal/server/store/history.go (SweepBlobs)
    severity: low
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
- [x] `internal/protocol/protocol.go` -- types et codes -- socle partagé.
- [x] `internal/server/store/migrations/0004_history.sql`, `internal/server/store/sync.go`, `internal/server/store/history.go` (+ `history_test.go`) -- `advanceHead`, curseur, `Resolve`, `Changes`, `History`, `PruneHistory`, `SweepBlobs` ; tests `TestResolveClosesConflictKeepsBothVersions`, `TestResolveRefusals` (fermé, choix invalide, base périmée, autre Joueur), `TestChangesCursor`, `TestHistoryListsVersionsWithDeviceNames`, `TestCommitRestoresAnOlderVersion`, `TestPruneKeepsTenLastHeadAndOpenConflict`, `TestPruneKeepsVersionsYoungerThan30Days`, `TestSweepBlobsWaitsOneDay` -- E02-REQ-50, 53, 54, 55.
- [x] `internal/server/api/{api.go,handlers.go,prune.go}` (+ tests) -- routes `GET /v1/blobs/{version_id}`, `GET /v1/changes`, `POST /v1/conflicts/{conflict_id}/resolution`, `GET /v1/saves/{save_id}/versions` ; `Prune` ; tests `TestAPIGetBlob` (200 octets identiques, autre Joueur 404, inconnu 404), `TestAPIResolveConflict`, `TestAPIChanges` (since invalide 400), `TestAPIHistory`, `TestAPIConcurrentCreation` (E02-REQ-48), `TestPruneDeletesSweptBlobFiles` -- E02-REQ-48, 50, 53, 55.
- [x] `cmd/syncsave-server/main.go` -- élagueur lancé avec `serve`.
- [x] `contracts/openapi/syncsave-v1.yaml` -- nouvelles routes, schémas, codes.
- [x] `internal/client/service/service.go` (+ test) -- `Changes`, `GetBlob` (flux borné à la taille maximale, erreur problem+json lue comme ailleurs), `Resolve`, `History`.
- [x] `internal/client/servicetest/servicetest.go` -- Design Notes.
- [x] `internal/client/state/state.go` (+ test) -- champs nouveaux facultatifs ; test de relecture d'un état de 2.2.
- [x] `internal/client/daemon/*` (+ `prepare_test.go`, `conflicts_test.go`) -- Design Notes ; tests `TestPrepareFetchesTheHeadOfAnotherDevice`, `TestPrepareOfflineIsUnverified`, `TestPrepareGateGivesUp`, `TestPrepareIdenticalContentNeedsNoConflict`, `TestPrepareDifferentContentOpensConflict`, `TestFetchedArchiveIsVerified`, `TestConflictsListsBothVersions`, `TestResolveTakesTheOtherDevice`, `TestResolveTakesThisDevice`, `TestLaterKeepsLocalVersion`, `TestRestoreOlderVersion`, `TestSessionIsRecorded`, `TestSessionDurationGoesWithTheCommit`, `TestTickPollsTheChangesFeed`, `TestUnverifiedIsRetried`, et au moins deux tests `TestNoOverwrite…` nouveaux : `TestNoOverwriteUnsentChangeOnPrepare`, `TestNoOverwriteResolveWhileEmulatorRuns` (contrôle en plus du ticket) -- E02-REQ-43 à 56.
- [x] `internal/client/localapi/*`, `contracts/localapi/localapi-v1.yaml` (+ tests) -- routes de Design Notes.
- [x] `cmd/syncsave/main.go` (+ `main_test.go`) -- `prepare`, `conflicts`, `resolve`, `history`, `restore` ; tests d'analyse des arguments et d'affichage (aucun « recommended »).
- [x] `internal/e2e/twodevices_test.go` -- `TestE2ESecondDeviceFetchesUnderItsProfile`, `TestE2EOfflineEditsMakeAConflictWithTwoVersions` (puis `Conflicts` et `Resolve`), `TestE2EFirstReconciliation`, `TestE2ELaterKeepsLocalAndConflictOpen`, `TestE2ERestoreEighthVersion`, `TestE2ESessionMeasured`, `TestE2EChangesFeedNoSavesListing` -- OQ-7.
- [x] `.github/workflows/ci.yml` -- vérifier que les jobs couvrent tout nouveau paquet (`./internal/core/...`, `./internal/client/...`, `./cmd/syncsave/...` déjà dans le job Windows) ; ne rien changer sinon.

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
- [HYPOTHÈSE : quand la boucle voit un émulateur se fermer, elle n'enregistre une session que si un `prepare` l'a ouverte, et laisse une marque (`closed_sessions`) ; le `finish` explicite qui suit consomme la marque sans rien enregistrer ; sans marque, un `finish` explicite enregistre une session (`fetch: none` sans `prepare`). Une fermeture vue par la boucle sans session ouverte est une autre partie : elle efface la marque, et le `prepare` suivant aussi.]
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

Correctifs de la passe de revue (voir Review Triage Log) et hypothèses qu'ils ajoutent :
- [HYPOTHÈSE : `resolve --take` est refusé avec un nouveau code local `unsent_version` (409) tant qu'une Version de cet Appareil pour la Sauvegarde attend en file ; le message demande `syncsave sync`, puis `syncsave conflicts`.]
- [HYPOTHÈSE : quand le Service n'a plus le Conflit ouvert (tranché ailleurs) et que rien n'attend en file, seule une Liaison dont le côté a été confirmé par le Service (un `conflict_id` reçu d'un 409) prend ce côté pour base, sans taille connue ; une Liaison d'un Conflit trouvé ici et jamais envoyé garde sa base. Une Version refusée pour de bon (4xx) qui devait rejoindre un Conflit rend à la Liaison le côté que le Service détient, pour ne jamais adopter une Version inconnue du Service.]
- [HYPOTHÈSE : une Sauvegarde que le Service ne connaît pas encore fait redemander le flux complet à chaque run, coût accepté]
- [HYPOTHÈSE : le sondage automatique n'envoie rien d'un émulateur en cours de partie ; seule la fermeture ou le finish l'envoie]
- [HYPOTHÈSE : les runs que la boucle lance d'elle-même (sondage, nouvel essai, écriture en attente après une fermeture) suivent cette règle ; une liste des processus illisible n'y bloque pas l'envoi, alors qu'elle bloque l'envoi d'un `prepare`.]
- [HYPOTHÈSE : la réponse de `conflicts` porte un champ `known_here` (l'Appareil connaît le Conflit : son jeu est ici et une synchro l'a vu) ; la CLI ne propose `resolve --later <conflict_id>` que dans ce cas. Pour un Conflit pas encore envoyé, elle n'affiche aucun `--take`, une ligne disant qu'il partira à la prochaine synchronisation, et `syncsave resolve --later` sans argument.]

Correctifs de la revue de suivi (voir Review Triage Log, 2026-12-08) et hypothèses qu'ils ajoutent :
- [HYPOTHÈSE : un `prepare` sans argument n'ouvre aucune session OKR-3 : il ne dit pas quel jeu sera joué ; le `finish` qui suit compte comme un `finish` sans `prepare` (`fetch: none`).]
- [HYPOTHÈSE : une session ouverte depuis plus de 6 h de temps monotone du processus, sans fermeture, est abandonnée sans être comptée et ne donne aucune `session_duration_ms` ; 6 h tout juste comptent encore. Une partie réelle de plus de 6 h après son `prepare` est donc comptée comme une partie sans `prepare`. C'est une mesure, pas une décision de synchronisation : l'horloge monotone du processus est permise (AD-16).]
- [HYPOTHÈSE : au démarrage du Démon (`syncsave daemon`), les sessions ouvertes dont le début n'est pas en mémoire, venues du `prepare` d'un processus précédent, sont abandonnées sans être comptées ; les marques `closed_sessions` sont gardées, pour que le `finish` explicite d'une partie déjà comptée par la boucle ne la compte pas deux fois. Une commande lancée sans Démon (processus de la CLI) n'abandonne rien.]
- [HYPOTHÈSE : un `finish` sans argument consomme toutes les marques `closed_sessions` restantes, sans rien enregistrer pour elles.]
- [HYPOTHÈSE : la réponse 409 `head_changed` du Service porte une extension `conflict_versions` (côté Tête, puis côté entrant du Conflit nommé) ; une Liaison ne tient un côté que si cette liste nomme sa Version. Sinon elle reste `conflict` sans côté : elle n'envoie plus rien tant que ce Conflit reste ouvert, et n'adopte aucune base quand il est tranché ailleurs ; un Service qui ne porte pas l'extension laisse toujours la Liaison sans côté.]
- [HYPOTHÈSE : après une résolution, l'état de la Sauvegarde (`service_conflict_id`, Conflit local, report) n'est effacé que s'il suivait le Conflit résolu ; un autre Conflit ouvert qu'il suivait reste jusqu'à la synchronisation qui suit.]
- [HYPOTHÈSE : une erreur d'écriture locale d'une archive téléchargée (dossier `versions`, fichier temporaire, `Sync`, renommage) donne `behind`/`fetch_failed`, réessayée par la boucle, avec un journal qui dit que l'erreur est locale, sans le texte de l'erreur (il nomme un chemin).]
- [HYPOTHÈSE : `conflicts` ne se replie sur la liste de cet appareil que si le Service est injoignable (transport) ; une réponse d'erreur du Service (5xx, 503 `sync_disabled` ou `too_many_uploads`, proxy en 502) rend `service_error`, comme `resolve` et `history`.]
- [HYPOTHÈSE : hors ligne, `syncsave conflicts` n'affiche aucune commande `resolve --take` ; une ligne dit que garder une Version demande le Service, et `resolve --later` reste proposé.]
- [HYPOTHÈSE : l'élagage garde une Version devenue Tête dans les 30 derniers jours, par la colonne `versions.last_head_at` ajoutée à la migration `0004` (jamais déployée), posée par `advanceHead` à l'heure du Service quand la Version devient Tête (validation, restauration, résolution) ; une Version n'est victime que si sa réception et sa dernière date de Tête ont toutes deux plus de 30 jours. Une Version validée comme Tête reçoit sa date de réception, rien ne change pour elle. Reste non couvert : une Version restée Tête longtemps, puis dépassée, n'est protégée que par sa date d'accession. L'historique reste trié par `received_at`.]
- [HYPOTHÈSE : `SweepBlobs` supprime archive par archive (une instruction, une transaction courte) ; une violation de clé étrangère (23503) due à une validation concurrente garde cette archive, sans journal (le store n'a pas de journal), et la passe continue ; une autre erreur est rendue avec les archives déjà balayées, dont l'appelant supprime quand même les fichiers.]
- [HYPOTHÈSE : un Conflit disparu entre la lecture sans verrou et le `FOR UPDATE` de `Resolve` (supprimé par l'élagage, qui ne supprime que des Conflits résolus) rend `conflict_closed`.]
- Le `save_id` est déjà dans la réponse du commit accepté (`CommitResponse.save_id`) et dans le 409 (`Problem.save_id`) : `accepted()` et `conflicted()` l'enregistrent, rien n'est ajouté au protocole pour lui.

## Plan Change Log

## Review Triage Log

### 2026-12-08 — Review pass

- verdicts: 10 findings — high 2, medium 4, low 4, false 0, maybe-false 0
- `[high]` `[patch]` INV-3 : `resolve --take` prend pour base une Version de Conflit encore en file, jamais envoyée ; la synchro qui suit écrit la Tête par-dessus — `conflicts.go` Resolve pose base := `ConflictVersionID`, que `decide` avance dès `enqueue` ; `heads()` ignore l'entrée (`conflictEntry`) ; Decide(vB2, vB2, vA) = Fetch. Correctif : refus tant qu'une entrée de la Sauvegarde attend en file, test `TestNoOverwriteResolveWithQueuedVersion`.
- `[high]` `[patch]` INV-4/5, critère « Suite de revue 2.1 » : un Conflit tranché sur un autre appareil est rouvert par l'appareil perdant — `noServiceConflict` efface `ConflictID`/`ConflictVersionID` sans adopter de base ; Decide(H0, vB, vA) = Conflict, `Store.Commit` rouvre (vA, vB). Correctif : la Version de Conflit déjà envoyée devient la base, comme dans Resolve ; test e2e `TestConflictDecidedOnOtherDeviceIsFollowed`.
- `[medium]` `[defer]` `resolve` peut faire reculer une Tête qui n'est dans aucun des deux côtés (un envoi hors ligne sans `conflict_id` avance la Tête pendant que le Conflit reste ouvert) — `store/history.go` Resolve n'exige que base == Tête ; le Démon relit la Tête et réessaie seul. La Version dépassée reste dans l'historique et le coffre (aucune perte), mais la Tête recule sans que le joueur l'ait vue. Le corriger demande une règle du Service (un envoi qui continue un côté le fait avancer, INV-18), hors du budget de cette passe : question ouverte au fondateur.
- `[medium]` `[patch]` E02-REQ-43 : une Sauvegarde liée pendant un run hors ligne n'apprend jamais sa Tête — le flux complet n'est demandé que si une `SaveState` naît dans le run ; `since=<curseur>` ne liste plus une Sauvegarde inchangée. Correctif : flux complet tant qu'une `SaveState` n'a pas de `SaveID`.
- `[medium]` `[patch]` OKR-3 : une partie compte deux sessions quand la boucle voit l'émulateur se fermer avant le `finish` explicite — `run(modeClosed)` ferme la session de `prepare`, puis le `finish` sans session ouverte en enregistre une seconde ; c'est le parcours du Verify manuel. Correctif : marque par émulateur consommée par le `finish`.
- `[medium]` `[patch]` E02-REQ-49/56 : le sondage de 15 min et les nouveaux essais envoient une sauvegarde automatique en pleine partie, sans `session_duration_ms` — `stabilize` ne regarde le processus qu'en `modePrepare`. Correctif : mode interne du sondage qui laisse un émulateur en cours en `emulator_running`.
- `[low]` `[defer]` Course entre `SweepBlobs`/`Prune` et un nouvel envoi de la même archive — fenêtre étroite (renvoyer une Version élaguée depuis plus de 24 h) ; risque résiduel noté.
- `[low]` `[patch]` La CLI propose `resolve --take` pour un Conflit pas encore envoyé et `resolve --later <conflict_id>` pour un jeu absent de l'appareil, qui échouent — `cmd/syncsave/main.go`. Correctif : ne plus afficher ces commandes.
- `[low]` `[patch]` Le cas « Version élaguée : `version_gone` » ne vient pas de l'élagage réel, qui retire la ligne avant l'archive (on obtient `unknown_version`) ; `version_gone` reste atteint par une archive perdue du volume — commentaire de `servicetest.DropBlob` corrigé, matrice inchangée.
- `[low]` `[patch]` CM-1 : 8 tests `TestNoOverwrite` au lieu des 9 attendus — le nouveau `TestNoOverwriteResolveWithQueuedVersion` fait le neuvième.

### 2026-12-08 — Revue de suivi (indépendante)

- verdicts: 12 constats — bloquant 0, important 1, mineur 11, faux 0, peut-être faux 0
- `[important]` `[patch]` I-1, OKR-3 : un `prepare` sans argument ouvre une session par adaptateur lié, que rien ne ferme ni ne périme ; une session jamais jouée est comptée trois jours plus tard avec un fetch périmé et environ 72 h de durée — `prepare.go` (`openSessions`, `closeSessions`), `sync.go` (`enqueue`). Correctif : un `prepare` sans argument n'ouvre aucune session ; une session de plus de 6 h monotones est abandonnée sans être comptée ni donner de `session_duration_ms` (`maxSessionAge`, `expireSessions` au début de chaque run) ; `Ops.AbandonOrphanSessions`, appelé par `syncsave daemon` au démarrage, abandonne les sessions sans début en mémoire. Tests `TestPrepareOfEveryEmulatorOpensNoSession`, `TestSessionOpenTooLongIsDropped`, `TestDaemonStartDropsOrphanSessions`.
- `[mineur]` `[defer]` M-1 (reste du différé) : la Tête qui recule est aussi un écart à INV-5 : une Version X2 envoyée après l'ouverture du Conflit est dépassée sans avoir été proposée au choix ; elle reste dans le coffre et l'historique. Constat différé complété, pas de code.
- `[mineur]` `[patch]` M-2 : après une résolution, `Resolve` nettoyait tous les Bindings de la Sauvegarde qui avaient un `ConflictVersionID` — `conflicts.go`. Correctif : seuls les Bindings du Conflit résolu (`ConflictID`) sont nettoyés, l'état de la Sauvegarde seulement s'il suivait ce Conflit ; test `TestResolveKeepsTheSideOfAnotherConflict`.
- `[mineur]` `[patch]` M-3 : un rattachement refusé (`moved=false`, base différente de la Version entrante) posait sur `ConflictVersionID` une Version qui n'est pas un côté — `sync.go` `conflicted()`. Correctif : extension `conflict_versions` du 409 (store, API, faux Service, contrat OpenAPI) ; `conflicted()` ne pose le côté que si la réponse le nomme, sinon la Liaison reste `conflict` sans côté ; tests `TestNoOverwriteAttachToAMovedConflict` (Démon) et `TestHeadChangedNamesTheSidesOfTheConflict` (store).
- `[mineur]` `[patch]` M-4 : une erreur d'écriture du fichier temporaire (disque plein) était classée `fetch_invalid` — `prepare.go`. Correctif : `writeRecorder` et `localWriteError` ; erreur locale = `fetch_failed`, journal « local error » sans chemin ; test `TestFetchWriteErrorIsLocal`.
- `[mineur]` `[patch]` M-5 : `Conflicts` rabattait toute erreur du Service sur le mode hors ligne — `conflicts.go`. Correctif : repli seulement sur une erreur de transport, sinon `serviceError` (`service_error`) ; contrat local mis à jour ; test `TestConflictsServiceErrorIsNotOffline`.
- `[mineur]` `[patch]` M-6 : hors ligne, `conflicts` affichait des `resolve --take` que `Resolve` refuse — `cmd/syncsave/main.go` `printConflicts`. Correctif : hors ligne, aucune indication `--take`, une ligne dit que le choix demande le Service, `--later` reste ; `TestConflictsKeepsTheOrderOfTheDaemon` mis à jour (hors ligne puis en ligne).
- `[mineur]` `[patch]` M-7 : `closeSessions` ne parcourait que `OpenSessions`, une marque `closed_sessions` survivait à un `finish` sans argument et faisait ignorer la partie suivante — `prepare.go`. Correctif : un `finish` sans argument consomme aussi toutes les marques ; test `TestFinishOfEveryEmulatorConsumesLoopMarks`.
- `[mineur]` `[patch]` M-8 : un Conflit supprimé par l'élagage entre la lecture sans verrou et le `FOR UPDATE` donnait une 500 — `store/history.go` `Resolve`. Correctif : `pgx.ErrNoRows` rend `conflict_closed` (pas de test : course entre deux transactions).
- `[mineur]` `[patch]` M-9 : une Version restaurée garde sa date de réception et pouvait être élaguée dès la passe suivante une fois dépassée — `store/history.go` `pruneSave`. Correctif : colonne `versions.last_head_at` (migration `0004`), posée par `advanceHead`, victime seulement si réception et dernière date de Tête ont plus de 30 jours ; test `TestPruneKeepsAVersionRecentlyMadeHead`.
- `[mineur]` `[patch]` M-10 : une violation de clé étrangère (23503) d'une validation concurrente annulait toute la passe de `SweepBlobs` — `store/history.go`. Correctif : suppression archive par archive, 23503 ignoré pour cette archive, la passe continue (pas de test : course entre deux transactions).
- `[mineur]` `[patch]` M-11 : une SaveState sans `SaveID` forçait un flux complet à chaque run — `sync.go`. Correctif : `accepted()` (réponse du commit) et `conflicted()` (409) enregistrent le `save_id`, déjà présent dans le protocole ; test `TestCommitRecordsTheSaveID`.
- `[hors verdict]` `[patch]` CI : l'étape CM-1 exigeait au moins 4 lignes `--- PASS: TestNoOverwrite` — `.github/workflows/ci.yml`. Correctif : seuil relevé à 9 dans les jobs `go` et `windows`, même forme de vérification ; `TestNoOverwriteAttachToAMovedConflict` fait un dixième test.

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
- CI GitHub après le push de l'utilisateur (`go test` interdit sur ce PC) : jobs `go`, `windows`, `docker` verts -- expected: tous les tests nommés dans Tasks verts, tests existants verts, pas CM-1 avec au moins 9 lignes `--- PASS: TestNoOverwrite` (10 fonctions depuis la revue de suivi).

**Manual checks (if no CLI):**
- Verify manuel du fondateur (`hitl: true`), sur la VM Windows de roketlab comme second appareil (OQ-7), une fois la CI verte : enrôler la VM sur le même Joueur ; avec une sauvegarde Eden plus ancienne du même jeu, `syncsave scan` trouve Eden sans chemin saisi (INV-14) ; `syncsave prepare` ouvre un Conflit à deux Versions ; `syncsave conflicts` les montre sans en recommander une ; `syncsave resolve --take <Version du PC>` place la sauvegarde du PC sous le profil local de la VM ; `syncsave history eden <TitleID>` montre la vieille sauvegarde, que `syncsave restore` peut reprendre. Contrôle en plus : provoquer le Conflit avec Eden ouvert sur la VM et vérifier qu'aucun fichier n'est écrit avant sa fermeture.

## Auto Run Result

Status: built

**Suite, après le constructeur (2026-12-08).**
- Les commits `6588e1f`, `f168343` et `eb76ac5` ont été poussés. Le workflow `ci` est vert sur `eb76ac5` (run 19), avec ses trois jobs ; l'étape CM-1 compte 9 tests `TestNoOverwrite*` réussis sous Linux.
- Une revue de suivi indépendante (Opus, effort xhigh, lecture seule) a relevé 0 bloquant, 1 important et 11 mineurs.
  - Tous sont corrigés au commit `5df2cdb`. Le seuil CM-1 de la CI passe de 4 à 9.
  - M-1 reste différé, complété de l'angle INV-5 (Review Triage Log).
- La CI de `5df2cdb` (run 20) a échoué sur un seul test, `TestPruneDeletesSweptBlobFiles` (API). Le test vieillissait `received_at` sans `last_head_at`, la nouvelle colonne posée à chaque Version devenue Tête. Le test est corrigé au commit `5216f33`.

**Preuve CI.** Le workflow `ci` est vert sur `5216f333bb3e1d4ba704f9b0b100b1727c25f875` (run 21), avec ses trois jobs :
- « Go checks, tests and build » : `go test -count=1 ./...` avec Postgres embarqué, aucun `FAIL` ; l'étape CM-1 affiche « no-overwrite tests passed: 10 » pour un seuil de 9 ;
- « Windows tests (Core, Daemon, CLI) » : aucun `FAIL`, CM-1 affiche aussi « no-overwrite tests passed: 10 » ;
- « Compose config and image build ».

Le statut passe de `in-review` à `built` avec `tickets.py mark`. L'essai à la main du fondateur sur la VM Windows de roketlab (`hitl`, section Verification) n'a pas tourné.

Le compte rendu du constructeur suit, inchangé.

**Déroulement.**
- Le plan a été tenu par délégation, sans approbation.
- L'implémentation est au commit `6588e1f`.
- La revue Quick (Opus, effort xhigh) a relevé 10 constats : 2 élevés, 4 moyens, 4 faibles.
- 8 constats sont corrigés au commit `f168343` ; les deux autres sont reportés (frontmatter `deferred`, Review Triage Log).
- Les correctifs de revue n'ont pas été relus par une seconde passe, d'où `followup_review_recommended: true` à ce stade.
- Une revue de suivi indépendante a relevé 12 constats (1 important, 11 mineurs) ; 11 sont corrigés par le commit qui suit `eb76ac5`, le reste différé (M-1) est complété ; `followup_review_recommended` passe à `false`.

**Vérification locale.** Elle est faite sans `go test`, interdit sur ce poste par la règle Defender ASR. Ces commandes passent après les correctifs :
- `gofmt -l .` ne liste rien ;
- `go vet ./...` passe, de même avec `GOOS=windows` et avec `GOOS=linux` ;
- `go mod tidy -diff` ne montre aucun écart et `go mod verify` répond « all modules verified » ;
- `CGO_ENABLED=0 go build ./...` passe, ainsi que les compilations croisées de `./cmd/syncsave-server` (linux/amd64) et de `./cmd/syncsave` (linux/amd64 et windows/amd64) ;
- Compose n'est pas contrôlé : Docker est absent du poste, et la pile n'a pas changé.

Il y a 9 fonctions `TestNoOverwrite*`.

**Pourquoi `in-review` et pas `built`.** Aucun test n'a encore tourné. La CI GitHub doit passer au vert après le push de l'utilisateur ; c'est lui qui passe ensuite le plan à `built`.

**Risques résiduels.**
- Aucun des tests nouveaux ou modifiés n'a tourné, donc les tests existants qui passent par `Tick` peuvent bouger avec `modePoll`.
- Les e2e utilisent l'horloge réelle du Service : l'ordre de réception repose sur des validations successives.
- `TestPrepareGateGivesUp` attend 50 ms de temps réel.
- Deux constats sont reportés :
  - `resolve` peut faire reculer une Tête qui n'est dans aucun des deux côtés du Conflit ; la règle est à décider par le fondateur ;
  - une course étroite entre le balayage d'une archive et un nouvel envoi de la même archive.

**Reste à faire, hors de ce poste.**
- Pousser, puis obtenir la CI verte (jobs `go`, `windows`, `docker`, contrôle CM-1).
- Faire le Verify manuel du fondateur sur la VM Windows de roketlab (section Verification).
- Faire relire par l'utilisateur les hypothèses des Implementation Notes.
