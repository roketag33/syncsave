---
title: "La sauvegarde passe d'Eden à Lichii sur le même PC, même hors réseau"
type: feature
ticket: '2'
created: '2026-12-07'
status: built
baseline_revision: 'e11fd0c7139928850638d5661fb78d048de0f9ef'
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
  - _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/tickets/story-le-demon-trouve-eden-et-lichii-et-envoie-une-version-plan.md
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E02-REQ-23, E02-REQ-24, E02-REQ-25, E02-REQ-26, E02-REQ-27, E02-REQ-28, E02-REQ-29, E02-REQ-30, E02-REQ-31, E02-REQ-32, E02-REQ-33, E02-REQ-34, E02-REQ-35, E02-REQ-36, E02-REQ-37, E02-REQ-38, E02-REQ-39, E02-REQ-40, E02-REQ-41, E02-REQ-42 ; INV-3, INV-6, INV-7, INV-9, INV-16 ; OKR-4

**Problem:** Le Démon de la story 2.1 envoie une Version mais n'écrit jamais une Version reçue : rien ne recopie la progression d'Eden dans Lichii, rien ne garde un envoi hors réseau, `push` dit « à jour » sur la seule base locale, et aucun des sept états n'est exposé.

**Approach:** Cœur : décision à trois points pure (`internal/core/engine`) et écriture sûre (coffre, extraction vérifiée dans un dossier temporaire voisin, échange par renommage). Démon : opérations `sync`, `finish`, `status`, `confirm`, file d'envoi persistée avec ses archives, propagation locale entre Liaisons d'une même Sauvegarde, report tant que l'émulateur tourne, boucle du démon (fin de processus, rattrapage), délai d'envoi en horloge monotone. D'abord les trois suites de la revue 2.1 : règle de portabilité des chemins (contrat + Service), ACL réservée au propriétaire pour un dossier d'état hors profil Windows, envoi rattaché à un Conflit ouvert.

## Boundaries & Constraints

**Always:** INV-3 : aucune écriture dans une Liaison dont le contenu frais diffère de sa base, ni pendant qu'un Conflit de sa Sauvegarde est ouvert. INV-6, INV-16 : aucune date de fichier ni horloge murale dans une décision ou une mesure ; stabilité et délai d'envoi mesurés par une horloge monotone injectable. INV-7 : la version locale non vide est archivée dans `<état>/vault/` (temporaire puis renommage) avant toute écriture. INV-9 : chaque Liaison porte un des sept états (`up_to_date`, `local_changes`, `behind`, `conflict`, `unverified`, `upload_pending`, `failed`) et `failed` porte toujours une cause en `snake_case`. Toute écriture de Tête passe par `Store.Commit` conditionnel, inchangé pour un envoi sans `conflict_id`. Écriture d'une Version reçue : archive vérifiée (mêmes règles que `VerifyArchive`), empreinte locale recalculée juste avant, émulateur fermé, échange de dossier par renommage, fichiers hors périmètre conservés. Une suppression locale n'est jamais propagée. Aucun dossier de profil ni de titre créé. Aucune ROM, BIOS, clé ni firmware dans une Version (liste de refus inchangée). `CGO_ENABLED=0`, aucune nouvelle dépendance de module. Données de test synthétiques (`internal/synthtest`), jamais les vrais dossiers `%APPDATA%`. Code, identifiants, commentaires en anglais.

**Never:** second appareil, récupération d'une Tête depuis le Service (pas de route de téléchargement de blob), `prepare` et l'état `unverified` produit, choix ou fermeture d'un Conflit, traduction du profil, historique et élagage (story 2.3) ; pile roketlab, GlitchTip, télémétrie (2.4) ; SQLite (l'état reste en JSON, voir Design Notes) ; changer le format de Version hors règle de portabilité, ou la validation conditionnelle d'un envoi sans `conflict_id` ; toucher à la page, à la liste d'attente ou aux migrations existantes ; lancer `go test` ou un binaire construit sur ce PC (règle Defender, ne jamais contourner) ; commiter ou pousser (le parent commite).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E02-REQ-23, INV-6 | décision | (base, local, Tête connue) : tous égaux ; local seul changé ; Tête seule ; les deux, différents ; les deux, égaux ; dates de fichiers changées entre deux appels | rien ; envoi ; récupération ; conflit ; rien (la base avance) ; la date ne change aucune décision | local nul (aucun fichier) : jamais d'envoi |
| E02-REQ-24, E02-REQ-25, E02-REQ-27, INV-7 | écriture dans Lichii | Lichii fermé, contenu = base, Version d'Eden prête | archive de l'ancienne version dans `vault/` avant ; dossier temporaire voisin puis renommage ; Lichii = Version d'Eden ; fichier hors périmètre de Lichii gardé | contenu de Lichii changé entre décision et écriture : aucune écriture, état recalculé |
| E02-REQ-26 | Lichii ouvert | processus `lichii.exe` présent (liste injectée) | aucune écriture, état `behind` cause `emulator_running` ; au tick suivant processus absent : écriture faite, `up_to_date` ou `upload_pending` | liste des processus illisible : écriture reportée |
| E02-REQ-28, INV-3 | non-écrasement | Lichii porte une modification non envoyée | aucun octet de Lichii modifié ; Conflit (si la Tête a changé) ou envoi (sinon) | — |
| E02-REQ-29, E02-REQ-30, E02-REQ-36, E02-REQ-37 | hors réseau | Service injoignable, sauvegarde d'Eden modifiée, `syncsave finish` | Lichii contient la nouvelle Version ; Eden et Lichii `upload_pending` ; Version et archive en file | — |
| E02-REQ-38 | rattrapage | puis Service joignable ; `sync`, tick du démon ou démarrage | Version acceptée, Tête = Version, toutes les Liaisons `up_to_date`, file vide | — |
| E02-REQ-31, INV-4 | conflit local | Eden et Lichii modifiés tous deux depuis la base commune | Liaisons `conflict` ; Conflit avec origines `eden` et `lichii` ; rien d'écrasé ; la version de Lichii part en file avec sa base, le Service ouvre le Conflit au retour du réseau | — |
| E02-REQ-32 | famille | Liaison d'une famille ni égale ni déclarée compatible, même jeu | aucune synchro avec elle : `failed`, cause `format_family_incompatible` ; familles déclarées compatibles : même Sauvegarde | — |
| E02-REQ-33 | disparition | dossier de sauvegarde supprimé | `failed`, cause `save_absent` ; aucun envoi, aucune écriture dans l'autre Liaison, aucune suppression au Service | — |
| E02-REQ-34 | stabilité | fichier modifié pendant la fenêtre de stabilité (horloge simulée) | aucun envoi ; `local_changes`, cause `unstable` | — |
| E02-REQ-35 | rétrécissement | Version vide, ou taille < moitié de la base | aucun envoi ni propagation ; `failed`, cause `shrink_unconfirmed` ; après `syncsave confirm` : envoyée | — |
| E02-REQ-39 | synchroniser maintenant | `syncsave sync` (et `push`, alias) | toutes les Liaisons décidées et synchronisées | — |
| E02-REQ-40, E02-REQ-41, INV-9 | états | tous les cas ci-dessus ; commit refusé 422 ; Service 500 | chaque Liaison a un des sept états ; `failed` porte la cause (code du Service, `storage_error`) | — |
| E02-REQ-42, OKR-4 | délai | `finish` puis Version acceptée, horloge simulée | délai en millisecondes monotones enregistré dans l'état local | acceptée par un autre processus : mesure `interrupted` |
| INV-3 | pipeline | un test de non-écrasement échoue | le pas « non-écrasement (CM-1) » de la CI échoue ; il échoue aussi si moins de 4 de ces tests ont tourné | — |

</intent-contract>

## Code Map

- `internal/core/version/version.go` -- `VerifyArchive` : factoriser en `verify(r, id, max, sink)` partagé par `VerifyArchive` (puits qui hache) et un nouveau `Extract(r, id, max, dst)` (puits qui écrit, sous `dst` neuf). Ajouter la règle de portabilité (`ErrNotPortable`) appliquée par `verify` après `decodeManifest`. `Build`, `WriteArchive`, `ValidPath`, le manifeste canonique et l'identifiant ne changent pas.
- `internal/core/version/guard.go`, `version_test.go` -- garde zstd et assistants de test d'archives faites à la main : réutiliser ; sous Windows, aucun test ne crée sur disque un nom non portable (archive construite en mémoire).
- `internal/core/scope/scope.go` -- `Included`, `Denied` : réutiliser pour séparer fichiers du périmètre et fichiers à garder lors d'un échange.
- `internal/core/adapters/adapters.go`, `catalog/v0/catalog.json`, `contracts/catalog/adapter.schema.json` -- ajouter le champ facultatif de premier niveau `compatible_format_families` (groupes de familles) et `Catalog.SaveFamily(f)` (première famille de son groupe, `f` sinon ; on n'ajoute une famille qu'en fin de groupe, pour ne jamais renommer une Sauvegarde existante — règle d'origine « plus petite famille » changée en revue, constat 11). Le catalogue embarqué n'en déclare aucun.
- `internal/core/detect/detect.go` -- inchangé ; `Save.Key` reste la clé brute, le Démon la recalcule avec `SaveFamily`.
- `internal/client/daemon/daemon.go` -- `Ops`, `Executor`, `scan` (Liaisons, `KeptBases`) : garder ; remplacer le corps de `Push` par `Sync` ; `upload` réutilisé pour écrire l'archive en file.
- `internal/client/state/state.go` -- `Load`, `Save`, `WriteFileAtomic`, `Dir` : garder ; étendre `Binding` et `State` (compatibles avec les fichiers de 2.1 : champs neufs facultatifs, `DisallowUnknownFields` reste).
- `internal/client/service/service.go` -- `Commit`, `PutBlob`, `Saves`, `ProblemError` : réutiliser ; une erreur de transport (pas un `*ProblemError`) veut dire « injoignable ».
- `internal/client/servicetest/servicetest.go` -- faux Service : ajouter `Down()`/`Up()` (connexion fermée sans réponse), échec injecté du prochain commit (statut, code), `conflict_id` rattaché.
- `internal/client/localapi/{localapi.go,client.go}`, `contracts/localapi/localapi-v1.yaml` -- table de routes : ajouter les nouvelles routes aux deux endroits et au contrat.
- `cmd/syncsave/main.go`, `main_test.go` -- `run(args, deps)`, `executor`, `runDaemon` : ajouter les sous-commandes, l'horloge et la liste de processus dans `deps`, la boucle du démon.
- `internal/protocol/protocol.go` -- `CommitRequest` : `ConflictID *string json:"conflict_id,omitempty"` ; code `non_portable_path`.
- `internal/server/store/sync.go` (`Commit`, `openConflict`), `internal/server/api/handlers.go` (`handleCommit`, `uploadError`), `contracts/openapi/syncsave-v1.yaml` -- rattachement au Conflit et 422 `non_portable_path`. Aucune migration nécessaire (prochaine libre : `0004`, à ne créer que si besoin).
- `internal/e2e/e2e_test.go` -- adapter à `Sync` (horloge simulée) et ajouter le cas hors réseau puis rattrapage avec le vrai Service.
- `.github/workflows/ci.yml` -- jobs `go` et `windows` ; les nouveaux paquets vivent sous `internal/core/` et `internal/client/`, déjà couverts par le job Windows.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/core/version/portable.go` (+ test) -- `CheckPortable(paths []string) error` : segments sans nom réservé Windows (`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`, avec ou sans extension, casse ignorée), sans `:` ni `<>"|?*` ni caractère de contrôle, sans point ni espace final ; deux chemins égaux à la casse près refusés ; appelée par `verify` (`ErrNotPortable`) -- suite 2.1 (1).
- [ ] `contracts/archive/version-format.md` -- section « Portabilité des chemins » (règle ci-dessus, appliquée par le Service et par le Démon avant écriture) -- suite 2.1 (1).
- [ ] `internal/protocol/protocol.go`, `internal/server/api/handlers.go`, `contracts/openapi/syncsave-v1.yaml` (+ test API) -- `ErrNotPortable` → 422 `non_portable_path`, rien d'engagé -- suite 2.1 (1).
- [ ] `internal/server/store/sync.go`, `internal/server/api/handlers.go`, `contracts/openapi/syncsave-v1.yaml` (+ tests store et API) -- `conflict_id` : Conflit ouvert de cette Sauvegarde et de ce Joueur dont la Version entrante égale `base_version_id` → la Version est gardée (parent = base), devient la Version entrante du Conflit, la Tête ne bouge pas, réponse 409 `head_changed` avec ce Conflit ; Conflit ouvert mais base différente → Version gardée, 409 sans changement ; Conflit fermé ou inconnu → chemin conditionnel habituel -- suite 2.1 (3), INV-18.
- [ ] `internal/client/state/protect_windows.go`, `protect_other.go` (+ test Windows) -- `Protect(dir, profileDir string) error` : sous Windows, si `dir` n'est pas sous `profileDir` (casse ignorée), DACL protégée à une seule entrée, accès complet hérité pour l'utilisateur courant ; ailleurs, `chmod 0700` ; appelée par `cmd/syncsave` quand le dossier vient de `--state-dir` ou `SYNCSAVE_STATE_DIR` (profil = `USERPROFILE`) -- suite 2.1 (2), AD-03.
- [ ] `internal/core/engine/engine.go` (+ tests à cas fixes, dont `TestNoOverwrite…`) -- `Decide(base, local, head *string) Action` (`Nothing`, `Upload`, `Fetch`, `Conflict`) selon Design Notes -- E02-REQ-23.
- [ ] `internal/core/fsx/fsx.go` (+ tests) -- `Apply` : coffre, extraction vérifiée, report des fichiers hors périmètre, échange par renommage avec retour arrière, `Recover` des restes d'un arrêt brutal -- E02-REQ-24, 25, 27, 28.
- [ ] `internal/core/adapters`, `catalog`, `contracts/catalog/adapter.schema.json` (+ tests) -- `compatible_format_families`, `SaveFamily` -- E02-REQ-32.
- [ ] `internal/client/procs/` (`procs_windows.go` par `CreateToolhelp32Snapshot` de `x/sys/windows`, `procs_linux.go` par `/proc/*/exe` puis `cmdline`, `procs_other.go` → `errors.ErrUnsupported`) -- noms d'exécutables en minuscules -- E02-REQ-26.
- [ ] `internal/client/state/state.go` (+ test de compatibilité avec un `state.json` de 2.1) -- champs de Design Notes.
- [ ] `internal/client/daemon/sync.go` (+ `daemon_test.go`) -- `Sync`, `Finish`, `Status`, `ConfirmShrink`, `Tick`, file d'envoi, propagation, états, délais ; `Push` = `Sync` ; adapter les tests de 2.1 aux nouveaux champs sans affaiblir leurs assertions -- E02-REQ-26 à 42.
- [ ] `internal/client/servicetest/servicetest.go` -- `Down`, `Up`, échec injecté, `conflict_id`.
- [ ] `internal/client/localapi/*`, `contracts/localapi/localapi-v1.yaml` (+ tests) -- `POST /v1/sync`, `POST /v1/finish` (`{"adapter": "eden"}` facultatif), `GET /v1/status`, `POST /v1/confirmations` (`{"adapter","title_id"}`) ; `/v1/push` reste (alias de sync).
- [ ] `cmd/syncsave/main.go` (+ `main_test.go`) -- `syncsave sync`, `finish [<emulator>]`, `status`, `confirm <emulator> <title-id>`, `push` alias ; code 1 si une Liaison est `failed` ; `deps.Clock`, `deps.Processes` ; boucle du démon (Design Notes) ; `Protect` du dossier d'état.
- [ ] `internal/e2e/e2e_test.go` -- `TestE2EOfflineFinishThenCatchUp` : vrai Service arrêté (adresse fermée) puis relancé.
- [ ] `.github/workflows/ci.yml` -- pas « non-écrasement (CM-1) » dans les jobs `go` et `windows` : `go test -count=1 -v -run 'NoOverwrite' ./internal/core/... ./internal/client/...`, échec si moins de 4 lignes `--- PASS: TestNoOverwrite` -- INV-3, CM-1.

**Acceptance Criteria:**
- E02-REQ-40: WHEN `syncsave status` s'exécute, the CLI shall afficher pour chaque Liaison un des sept états et, pour `failed`, sa cause.
- E02-REQ-38: WHEN `syncsave daemon` démarre avec une file non vide et un Service joignable, the Daemon shall envoyer la file sans commande du joueur.
- E02-REQ-36: WHEN le processus d'un émulateur déclaré par l'Adaptateur disparaît pendant que le démon tourne, the Daemon shall exécuter `finish` pour cet Adaptateur.
- Suite 2.1 (3): WHEN `sync` trouve une Liaison dont le contenu égale la base mais dont la Tête connue du Service diffère, the Daemon shall ne pas la dire `up_to_date`.
- Suite 2.1 (1): WHEN une archive dont un chemin est `CON.txt`, `a:b`, `x.` ou un doublon de casse arrive au Service, the Service shall répondre 422 `non_portable_path` et ne rien stocker.
- Contrats: WHEN les tests tournent, each route de l'API locale et du Service shall figurer dans son fichier OpenAPI.

## Implementation Notes

Construit le 2026-12-07 sans aucun `go test` local (règle ASR) : seules les commandes de Verification ont tourné ici, toutes vertes. Les tests sont écrits et attendent la CI ; les contrats YAML n'ont pas été validés par un outil ici (relus à la main).

Écarts et précisions par rapport au plan :

- Nouveaux tests du Démon dans `internal/client/daemon/sync_test.go` (même paquet que `daemon_test.go`, pour la lisibilité). Tests `TestNoOverwrite*` : `TestNoOverwriteDecide` (engine), `TestNoOverwriteLocalChange`, `TestNoOverwriteChangeDuringApply` (fsx), `TestNoOverwriteWhileConflictOpen`, `TestNoOverwriteUnsentLichiiChange` (daemon), soit 5 pour le seuil de 4 du pas CM-1.
- L'archive en file est écrite par `fsx.WriteArchiveFile` (temporaire + `Sync` + renommage), partagée avec le coffre, au lieu de l'ancien `upload` du Démon, supprimé.
- `SyncItem.action` vaut aussi `upload` pour une Liaison dont l'entrée, mise en file par un `sync` précédent, part dans ce `sync` : la CLI compte ainsi les Versions réellement envoyées.
- Le moteur, la file et la propagation vivent dans `internal/client/daemon/sync.go` ; `daemon.go` garde `scan` et la liaison, qui recalculent maintenant la clé avec `SaveFamily`.
- Les requêtes SQL de `attachToConflict`, abîmées en cours de travail par un script d'édition (paramètres `$1`… effacés), ont été repérées et réécrites avant la fin ; à relire en revue.

Décisions prises à la place de l'utilisateur, à valider :

- `[HYPOTHÈSE : la base de décision d'une Liaison avance dès la mise en file d'un envoi, alors que l'entrée de file garde la base que le Service connaît ; un 409 ou un refus définitif rend aux Liaisons concernées la base de l'entrée.]`
- `[HYPOTHÈSE : au plus une entrée de file par Liaison ; une nouvelle Version de la même Liaison remplace en place l'entrée non envoyée et garde sa base et son Conflit.]`
- `[HYPOTHÈSE : seule la Liaison qui détient la Version entrante d'un Conflit ouvert peut continuer (commit avec conflict_id, base = sa Version précédente dans le Conflit) ; le côté Tête ne s'envoie plus tant que le Conflit est ouvert, et rien n'est écrit dans aucun dossier de la Sauvegarde.]`
- `[HYPOTHÈSE : une réponse d'erreur du Service à GET /v1/saves (401, 5xx…) met toutes les Liaisons en failed avec cette cause et n'envoie pas la file ; 503 too_many_uploads y vaut « hors réseau ».]`
- `[HYPOTHÈSE : un 5xx du Service donne la cause storage_error, sauf les 503 sync_disabled (cause sync_disabled, entrée gardée) et too_many_uploads (upload_pending) ; un 4xx autre que 401, 409 et sync_disabled retire l'entrée (cause = code), un 401 la garde.]`
- `[HYPOTHÈSE : un dossier vidé (aucun fichier du périmètre) dont la base existe est failed/shrink_unconfirmed et ne peut pas être confirmé (empty_version) ; la Tête connue peut y être écrite, puisque rien de local n'est perdu.]`
- `[HYPOTHÈSE : syncsave status ne contacte pas le Service ; il reprend les états du dernier sync et ne les recalcule que pour un dossier changé depuis ou jamais synchronisé.]`
- `[HYPOTHÈSE : status, sync, push, finish et confirm sortent avec 1 dès qu'une Liaison est failed.]`
- `[HYPOTHÈSE : les noms réservés COM¹²³ et LPT¹²³ (exposants) sont refusés aussi, comme le fait Windows.]`
- `[HYPOTHÈSE : au Service, un conflict_id dont la base est la Version entrante mais dont la paire (Tête, nouvelle Version) est déjà ouverte dans un autre Conflit répond avec cet autre Conflit, sans rien modifier.]`
- `[HYPOTHÈSE : les dossiers temporaires d'échange s'appellent .syncsave-new-<titre>-<16 hex> et .syncsave-old-<titre>-<16 hex>, à côté du dossier ; fsx reporte aussi les dossiers vides et échoue (aucune écriture) si un fichier hors périmètre a le chemin d'un fichier de la Version.]`
- `[HYPOTHÈSE : un dossier d'état donné par --state-dir ou SYNCSAVE_STATE_DIR que Protect ne peut pas restreindre fait échouer la commande (refus plutôt qu'un jeton lisible par d'autres).]`
- `[HYPOTHÈSE : la CLI nomme les origines « Eden on this PC » / « Lichii on this PC » sur tous les systèmes, et « another device » pour un autre Appareil.]`
- Déjà marquées dans le plan et appliquées telles quelles : JSON au lieu de SQLite, famille incompatible en échec, coffre de 10 archives par Liaison tenu dans l'état, nouvel essai de la file toutes les 30 s monotones.

Constats de revue appliqués le 2026-12-08 (voir Review Triage Log), toujours sans `go test` local : les commandes de Verification ont tourné ici, toutes vertes, et les nouveaux tests attendent la CI. Le pas CM-1 compte désormais 6 tests `TestNoOverwrite*` (ajout de `TestNoOverwriteChangeBeforeMoveAside`, fsx).

Décisions prises à la place de l'utilisateur pendant la correction, à valider :

- `[HYPOTHÈSE : après un arrêt brutal, un ancien dossier .syncsave-old- dont le dossier en place n'a pas l'empreinte de la Version écrite (la Tête connue de la Sauvegarde, lue dans l'état sans réseau ; Tête inconnue comprise) est renommé en .syncsave-orphan-<titre>-<16 hex> et jamais supprimé par SyncSave ; il n'est signalé que dans le journal du Démon (avertissement sans chemin), pas dans syncsave status. Le joueur le retire lui-même.]`
- `[HYPOTHÈSE : si plusieurs anciens dossiers restent sans dossier en place (deux arrêts de suite), le premier par nom est remis en place et les autres deviennent orphelins.]`
- `[HYPOTHÈSE : en plus des limites demandées (connexion 5 s, TLS 10 s, en-têtes de réponse 30 s, appels de métadonnées 30 s), une écriture réseau bloquée plus de 30 s interrompt la requête, envoi d'archive compris, pour qu'un envoi figé ne tienne pas Ops.mu sans fin ; un envoi qui progresse n'a pas de limite totale.]`
- `[HYPOTHÈSE : les échecs réessayés seuls toutes les 30 s monotones, sans recul progressif, sont read_error, write_error, storage_error (5xx du Service, à la lecture des Têtes ou à l'envoi) et sync_disabled, avec local_changes/unstable ; un 401 ou un autre 4xx attend une commande du joueur. Les erreurs de transport restent upload_pending, déjà réessayées par la file.]`
- `[HYPOTHÈSE : quand les Têtes du Service ont été lues dans le sync en cours, une entrée de file dont la base n'est pas la Tête du Service (faite hors réseau sur une Tête plus ancienne) ne compte pas comme Tête connue ; elle n'est écrite dans aucune Liaison, et une Liaison qui la détient n'est pas écrasée par la propagation : le 409 qui vient ouvrira un Conflit qui gardera les deux.]`
- `[HYPOTHÈSE : dans syncsave status, les Liaisons dont l'Adaptateur n'est plus au catalogue sont regroupées dans une seule entrée sans clé ; la CLI les nomme « save of an emulator no longer in the catalogue ».]`
- `[HYPOTHÈSE : les commandes de la CLI (status, sync, finish…) écrivent elles aussi leurs journaux JSON sur la sortie d'erreur (component cli), par exemple l'avertissement d'un dossier orphelin trouvé pendant status.]`
- `[HYPOTHÈSE : pour la fermeture d'un émulateur vue par la boucle, le délai OKR-4 part du dernier tick qui a vu le processus tourner : il est surestimé d'une période de tick (5 s) au plus, jamais sous-estimé.]`
- `[HYPOTHÈSE : la détection expose les dossiers de profil qui contiennent les dossiers de sauvegarde (vides compris), pour que la reprise y cherche les restes d'écriture même quand le dossier du titre a disparu.]`

## Plan Change Log

- 2026-12-08, revue (constat 11) : `SaveFamily` rend la première famille du groupe, et non plus la plus petite ; une famille ne s'ajoute qu'en fin de groupe. Ligne de la Code Map et description de `compatible_format_families` (schéma du catalogue) mises à jour ; le PRD et l'arch-spine n'énoncent pas la règle, le catalogue embarqué ne déclare aucun groupe.

## Review Triage Log

Revue `quick` du 2026-12-08, 11 constats, tous corrigés, aucun écarté ; aucun ne s'est révélé faux à la relecture du code.

- **1** (important) — corrigé : reprise après un arrêt brutal. `fsx.Recover(dir, patterns, target)` remet en place un `.syncsave-old-` sans dossier, supprime les `.syncsave-new-` (extraction inachevée), ne supprime un ancien dossier que si le dossier en place a l'empreinte de la Version cible, sinon le renomme en `.syncsave-orphan-` (ignoré par la détection) et le Démon le journalise ; la reprise tourne au début de `run`, `Status` et des scans (`detectRecovered`, `recoverLeftovers`, `fsx.Leftovers`, `detect.Emulator.Parents`) ; `PendingWrite` reste, l'écriture interrompue est refaite. Tests : `TestRecoverAfterCrashBetweenRenames` (status, sync, scan), `TestInterruptedWriteIsDoneAgain`, `TestRecoverKeepsAChangedFolderAsOrphan`, `TestRecoverKeepsAnOldFolderAsOrphan`, `TestRecoverTwoOldFolders`, `TestApplyRecover`, `TestDetectParents`. Fichiers : `internal/core/fsx/fsx.go`, `internal/core/detect/detect.go`, `internal/client/daemon/daemon.go`, `internal/client/daemon/sync.go`, `cmd/syncsave/main.go` (journal passé aux Ops), tests associés.
- **2** (important) — corrigé : limites de temps vers le Service. `service.NewHTTPClient()` (connexion 5 s, TLS 10 s, en-têtes 30 s, écriture bloquée 30 s), client par défaut partagé ; `context.WithTimeout` de 30 s (`Client.CallTimeout`, `daemon.Config.ServiceTimeout`) autour de `Saves`, `Commit` et `Device` ; `PutBlob` garde seulement la limite d'en-têtes. Tests : `TestDefaultClientHasTimeLimits`, `TestMetadataCallsGiveUp`, `TestStallConnSetsADeadlinePerWrite`, `TestFinishPropagatesWhenServiceHangs` (faux Service qui accepte et ne répond jamais, `servicetest.Hang`). Fichiers : `internal/client/service/service.go`, `internal/client/daemon/daemon.go`, `internal/client/servicetest/servicetest.go`, tests associés.
- **3** (important) — corrigé : `Tick` relance `Sync` après `retryEvery` pour une Liaison `local_changes`/`unstable` ou `failed` pour une cause passagère (`retryable`, `transientCauses`). Tests : `TestTickRetriesAnUnstableSave`, `TestTickRetriesATransientFailure` (502 sur `GET /v1/saves`, `servicetest.FailNextList`). Fichiers : `internal/client/daemon/sync.go`, `internal/client/servicetest/servicetest.go`, `internal/client/daemon/sync_test.go`.
- **4** (mineur) — corrigé : quand les Têtes du Service ont été lues dans ce run (`Ops.fresh`), `knownHead` ignore une entrée de file dont la base diffère de la Tête du Service (chaîne `heads`), et `propagate` n'écrase pas une Liaison qui détient une telle entrée ; la propagation locale passe toujours avant l'envoi. Test : `TestStaleQueueEntryIsNotPropagated`. Fichiers : `internal/client/daemon/sync.go`, `internal/client/daemon/daemon.go`, `internal/client/daemon/sync_test.go`.
- **5** (mineur) — corrigé : `queued` ne vaut que si une entrée de la Sauvegarde porte exactement la Version que détient la Liaison ; `statusOf` en tient compte comme `settle`. Test : `TestUploadPendingFollowsTheContent`. Fichiers : `internal/client/daemon/sync.go`, `internal/client/daemon/sync_test.go`.
- **6** (mineur) — corrigé : après le premier renommage, `fsx.Apply` recalcule l'empreinte de l'ancien dossier ; si elle diffère, il le remet en place et rend `ErrLocalChanged`. Test : `TestNoOverwriteChangeBeforeMoveAside` (crochet `testHookBeforeMoveAside`). Fichiers : `internal/core/fsx/fsx.go`, `internal/core/fsx/fsx_test.go`.
- **7** (mineur) — corrigé : `AND player_id = …` ajouté au second `SELECT` et à l'`UPDATE` de `attachToConflict` ; les autres requêtes ajoutées par la story filtraient déjà sur le Joueur. Pas de test nouveau (filtre défensif, `TestCommitAttachesToOpenConflict` couvre le chemin). Fichier : `internal/server/store/sync.go`.
- **8** (mineur) — corrigé : `key` facultatif dans `SyncItem` et `StatusSave` du contrat localapi (« absente quand l'Adaptateur n'est plus au catalogue »), omis du JSON (`omitzero`) ; la CLI affiche une phrase à la place. Tests : `TestUnknownAdapterHasNoKey`, `TestPrintWithoutAKey`. Fichiers : `contracts/localapi/localapi-v1.yaml`, `internal/client/daemon/sync.go`, `cmd/syncsave/main.go`, tests associés.
- **9** (mineur) — corrigé : la marque OKR-4 d'une fermeture vue par `Tick` est l'instant monotone du dernier tick qui a vu le processus tourner (`Ops.seen`, borne haute, commentée). Test : `TestTickDelayCountsFromTheLastTickThatSawTheEmulator`. Fichiers : `internal/client/daemon/sync.go`, `internal/client/daemon/daemon.go`, `internal/client/daemon/sync_test.go`.
- **10** (mineur) — corrigé : `QueueEntry.BaseSizeBytes` (champ JSON facultatif `base_size_bytes`) garde la taille de la base et la rend avec elle après un 409 ou un refus. Tests : `TestQueueEntryBaseSizeIsOptional`, `TestBaseSizeIsRestoredWithTheBase` ; `TestLoadReadsAStateOfStory21` inchangé. Fichiers : `internal/client/state/state.go`, `internal/client/daemon/sync.go`, tests associés.
- **11** (mineur) — corrigé : la première famille d'un groupe nomme la Sauvegarde, une famille ne s'ajoute qu'en fin de groupe. Code, description du schéma, tests (`TestSaveFamily`, `TestIncompatibleFamilyFails`) et Code Map du plan mis à jour ; le catalogue embarqué n'a aucun groupe, le ticket, le PRD et l'arch-spine n'énoncent pas la règle (rien à signaler). Fichiers : `internal/core/adapters/adapters.go`, `contracts/catalog/adapter.schema.json`, `internal/core/adapters/adapters_test.go`, `internal/client/daemon/sync_test.go`, ce plan.

## Design Notes

**Contraintes d'exécution (impératives).** Une règle ASR de l'informatique bloque tout exécutable fraîchement compilé sur ce PC : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner (pas de WASM, pas de copie de binaires, pas de réglage Defender, pas d'autre interpréteur). Seules les commandes de Verification tournent ici ; les tests tournent dans la CI GitHub : les écrire complets, sans attente réelle (horloge simulée). Ne pas commiter. Ordre de travail, l'arbre restant compilable à chaque étape : suites 2.1 (Core + Service + ACL) → `engine`, `fsx`, `adapters` → `procs`, `state` → `daemon` → `localapi`, `cmd/syncsave`, contrats → `e2e`, CI.

**Pourquoi JSON et pas SQLite** `[HYPOTHÈSE : à valider]`. L'état reste petit (quelques Liaisons, au plus une entrée de file par Liaison, archives à part dans `<état>/versions/`) ; `state.json` réécrit par temporaire + renommage donne déjà une mise à jour atomique de tout l'état ; `modernc.org/sqlite` ajouterait une grosse dépendance transitive et son spike linux/arm v7 (AD-02) n'est pas fait. SQLite reviendra si l'état grossit (historique, E04).

**Décision** (`engine.Decide`, aucune date en entrée) : `local == nil` → `Fetch` si `head != nil && head != base`, sinon `Nothing` (jamais d'envoi d'une absence). Sinon : `local == head` → `Nothing` (l'appelant fait avancer la base) ; `local == base` → `Fetch` ; `head == base` → `Upload` ; sinon `Conflict`. Tête inconnue : l'appelant passe `head = base`.

**Tête connue d'une Sauvegarde** (AD-08) : la Version locale prête la plus récente de cette Sauvegarde (en file, ou retenue pour propagation), sinon la dernière Tête vue au Service (réponse de commit, 409, ou `GET /v1/saves` au début de chaque `sync` joignable, qui rafraîchit aussi les Conflits ouverts). Quand les Têtes ont été lues dans ce `sync` (revue, constat 4), seules comptent les entrées qui prolongent la Tête du Service (base = cette Tête, ou la Version d'une entrée précédente qui compte ; toute base si le Service n'a pas de Tête) ; une entrée faite hors réseau sur une Tête plus ancienne n'est écrite nulle part et protège la Liaison qui la détient `[HYPOTHÈSE]`.

**Clé de Sauvegarde et familles** : clé = (`system`, TitleID, `SaveFamily(format_family)`, `slot`). Dans un même jeu (`system`, TitleID, `slot`), une Liaison dont `SaveFamily` diffère de celle de la première Liaison dans l'ordre du catalogue est `failed`/`format_family_incompatible`, ni envoyée ni écrite `[HYPOTHÈSE]`.

**`Sync(ctx)` / `Finish(ctx, adapter)`** (même moteur ; `Finish` prend une marque monotone de sortie et limite les sources à l'Adaptateur, vide = tous) :
1. Charger l'état, reprendre les restes d'une écriture interrompue (`fsx.Recover` sur chaque dossier de profil détecté, revue, constat 1), détecter, recalculer les Liaisons (même logique que `scan`, sans question).
2. Joignable ? `GET /v1/saves` : met à jour Tête et Conflits connus ; erreur de transport ou délai dépassé → hors réseau, on continue. Chaque appel de métadonnées (`GET /v1/saves`, commit, appareil) est borné à 30 s ; le client HTTP borne la connexion (5 s), TLS (10 s), l'attente des en-têtes (30 s) et une écriture bloquée (30 s) (revue, constat 2).
3. Pour chaque Liaison : dossier absent → `failed`/`save_absent` ; famille → ci-dessus ; manifeste local (`version.Build`).
4. Candidats à l'envoi (local non nul, ≠ base, Sauvegarde sans Conflit ouvert, ou Conflit ouvert dont la Version entrante est celle de cette Liaison) : une seule fenêtre de stabilité pour tous (`Clock.Sleep(max stability_seconds)`), puis manifeste refait ; identifiant changé → `local_changes`/`unstable`. Rétrécissement (vide, ou taille < moitié de `BaseSizeBytes` connue) sans `ShrinkConfirmed == id` → `failed`/`shrink_unconfirmed`.
5. Décider par Liaison avec la Tête connue. `Upload` : archive écrite dans `<état>/versions/<64 hex>.tar.zst` (temporaire + renommage, `WriteArchive`), entrée ajoutée en file (base = base de la Liaison ; `conflict_id` si Conflit ouvert), la Version devient la Tête connue de la Sauvegarde. `Conflict` : Sauvegarde marquée en conflit local (Versions et Adaptateurs d'origine), Version de cette Liaison mise en file avec sa base (le Service gardera les deux). `Fetch` : propagation (étape 6). `Nothing` : base := Tête connue si local == Tête.
6. Propagation : pour chaque Liaison de la Sauvegarde dont local == base ≠ Tête connue, Sauvegarde sans Conflit, archive locale de la Tête présente : processus de l'émulateur présent (ou liste illisible) → `PendingWrite` = Tête, `behind`/`emulator_running` ; sinon `fsx.Apply`. Tête venue d'un autre Appareil sans archive locale → `behind`/`fetch_unavailable` (téléchargement : 2.3).
7. File, dans l'ordre : `PutBlob` puis `Commit`. 200 → entrée retirée, Tête du Service = Version ; délai OKR-4 si la marque monotone est en mémoire de ce processus, sinon `interrupted` si l'entrée venait d'un `finish`. 409 `head_changed` → entrée retirée, Conflit du Service noté (identifiant, Version de cette Liaison), Liaisons de la Sauvegarde `conflict`. Erreur de transport ou 503 `too_many_uploads` → entrée gardée, `upload_pending`. 5xx autre, 401, 503 `sync_disabled` → entrée gardée, `failed`/cause (`storage_error` pour un 5xx sans code connu, sinon le code du Service). Autre 4xx → entrée retirée, `failed`/code (nouvel essai au prochain `sync`).
8. États (E02-REQ-40), dans cet ordre : `failed` (cause) ; `conflict` (Conflit local ou du Service ouvert sur la Sauvegarde) ; `upload_pending` (une entrée en file de cette Sauvegarde porte exactement la Version que détient la Liaison, quelle que soit la Liaison qui l'a mise en file ; `status` applique la même règle, revue, constat 5) ; `local_changes` (local ≠ base et non envoyé : `unstable`, ou en file avant tentative) ; `behind` (local == base ≠ Tête connue) ; `up_to_date` (local == base == Tête du Service). `unverified` existe dans l'énumération, produit par 2.3. Enregistrer l'état, sauver `state.json` après chaque changement de base ou de file.
9. Ramasse-miettes de `<état>/versions/` : garder les archives de la file et des Têtes connues.

**`fsx.Apply(Params)`** (`dir`, `archivePath`, `targetID`, `expectID` = base de la Liaison, `patterns`, `vaultDir`, `isRunning func() (bool, error)`) : `Recover(dir)` ; émulateur présent → `ErrEmulatorRunning` ; manifeste frais, identifiant ≠ `expectID` et non vide → `ErrLocalChanged` (aucune écriture) ; version locale non vide → `vault/<adapter>/<profile>/<title>/<64 hex>.tar.zst` (temporaire + renommage) ; `Extract` dans `<parent>/.syncsave-new-<aléa>` ; copie des fichiers non inclus (`!Included || Denied`) ; deuxième vérification émulateur + empreinte ; `rename(dir, .syncsave-old-<aléa>)`, empreinte de l'ancien recalculée (différente → `rename` inverse et `ErrLocalChanged`, revue, constat 6), `rename(new, dir)` (échec → `rename` inverse), suppression de l'ancien. `Recover(dir, patterns, target)` : `.syncsave-new-*` supprimés (extraction inachevée) ; dossier absent et un `.syncsave-old-*` présent → renommé en place ; dossier présent → un ancien n'est supprimé que si le dossier a l'empreinte de `target` (la Tête connue), sinon il devient `.syncsave-orphan-<titre>-<16 hex>`, journalisé par le Démon et jamais supprimé `[HYPOTHÈSE]` (revue, constat 1). Les noms en `.syncsave-` ne suivent pas `title_pattern` : la détection les ignore. Coffre : 10 dernières archives par Liaison, liste tenue dans l'état `[HYPOTHÈSE]`.

**État local ajouté** : `Binding` + `state`, `cause`, `local_version_id`, `base_size_bytes`, `pending_write`, `shrink_confirmed`, `conflict_id`, `conflict_version_id`, `vault []string` ; `State` + `saves [{key, service_head, service_conflict_id, local_conflict {versions:[{version_id, adapter}]}}]`, `queue [{key, adapter, profile_id, title_id, version_id, base_version_id, base_size_bytes, conflict_id, size_bytes, from_finish}]` (`base_size_bytes` facultatif, rendu aux Liaisons avec la base après un 409 ou un refus, revue, constat 10), `upload_delays [{version_id, delay_ms, interrupted}]` (100 derniers). Un `state.json` de 2.1 se relit sans erreur.

**Horloge et processus** : `daemon.Config.Clock` (`Now() time.Duration` monotone depuis le départ, `Sleep(ctx, d) error`) ; défaut : `time.Since(start)` et un timer ; les tests passent une horloge simulée dont `Sleep` avance le temps et peut appeler un crochet (modifier un fichier pendant la fenêtre). `daemon.Config.Processes func() (map[string]bool, error)` ; défaut `procs.Running`. Aucun processus déclaré pour ce GOOS → pas de contrôle.

**Boucle du démon** (`Ops.Tick(ctx)`, appelée par `runDaemon` toutes les 5 s après un premier `Sync` de rattrapage, lancé en arrière-plan après l'ouverture de l'API locale) : processus présents au tick précédent et absents maintenant → `Finish(adapter)`, dont la marque OKR-4 est l'instant du dernier tick qui a vu le processus (borne haute, revue, constat 9) ; sinon, Liaison avec `PendingWrite` dont l'émulateur est fermé → `Sync` ; sinon, 30 s monotones depuis le dernier essai et file non vide, ou Liaison `local_changes`/`unstable`, ou `failed` pour une cause passagère (`read_error`, `write_error`, `storage_error`, `sync_disabled`) → `Sync` (couvre le réveil et le retour du réseau `[HYPOTHÈSE]` ; revue, constat 3). `Ops.mu` sérialise tout.

**Sorties** : `SyncResult{Items []SyncItem}`, `SyncItem{key, adapter, profile_id, state, cause, action ("nothing"|"upload"|"fetch"|"conflict"|"none"), version_id, head, conflict_id, written bool, excluded_files, error}` ; `PushResult`/`PushItem` deviennent ces types. `key` est absente (de `SyncItem` comme de `StatusSave`) quand l'Adaptateur n'est plus au catalogue (revue, constat 8). `StatusResult{saves:[{key, bindings:[{adapter, profile_id, state, cause, base_version_id, pending_write}], conflict:{conflict_id, versions:[{version_id, adapter}]}}], queue_length, upload_delays}`. La CLI écrit en anglais, sans chemin ni jeton : `Eden on this PC` / `Lichii on this PC` pour les origines d'un Conflit.

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` puis `GOOS=linux go vet ./...` -- expected: aucun diagnostic (types des tests compris)
- `CGO_ENABLED=0 go build ./...`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave`, `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/syncsave` -- expected: succès
- `go mod tidy -diff`, `go mod verify` -- expected: aucun écart ; all modules verified
- CI GitHub après le push de l'utilisateur (`go test` interdit sur ce PC) : jobs `go`, `windows`, `docker` verts, pas CM-1 compris, sous ~10 minutes -- expected: tests de la matrice verts, dont `TestDecide*`, `TestNoOverwrite*`, `TestApply*`, `TestCheckPortable`, `TestCommitAttachesToOpenConflict`, `TestProtectSetsOwnerOnlyACL` (Windows), `TestFinishOfflinePropagatesToLichii`, `TestCatchUpAfterOffline`, `TestEmulatorRunningDefersWrite`, `TestLocalConflictKeepsBoth`, `TestIncompatibleFamilyFails`, `TestAbsentSaveIsNotPropagated`, `TestUnstableSaveIsNotSent`, `TestShrinkNeedsConfirmation`, `TestFailedCarriesCause`, `TestUploadDelayIsMonotonic`, `TestE2EOfflineFinishThenCatchUp`, et les tests ajoutés en revue (Review Triage Log) ; au moins 4 lignes `--- PASS: TestNoOverwrite` (6 attendues).

**Manual checks (if no CLI):**
- Verify du ticket par le fondateur, sur une copie de sa sauvegarde : Service arrêté, modifier la copie dans Eden, `syncsave finish`, ouvrir Lichii et retrouver la progression ; relancer le Service, `syncsave status` montre « up_to_date » et `upload_delays` un délai. Spike OQ-23 (même famille pour Eden et Lichii) et rejeu des cas fixes sur les 25 fichiers réels : à faire par lui, ce poste n'utilise que des données synthétiques.

## Auto Run Result

Status: built

**Déroulement.** Le constructeur (`bmad-build-auto`) a commité la story au commit `07aca33` puis s'est arrêté sans rapport pendant sa revue (aucun progrès pendant 600 s). Il restait un correctif non commité : `state.Save` réordonnait les tranches de l'appelant. Ce correctif a été repris au commit `8bc6512`, avec la fixture JSON de `TestLoadReadsAStateOfStory21`, dont les barres obliques inverses avaient été avalées par un heredoc du shell, et un test de non-régression. Une revue de suivi indépendante (Opus, effort xhigh) a ensuite relevé 0 bloquant, 3 importants et 8 mineurs ; tous sont corrigés au commit `8bac214` (Review Triage Log).

**Preuve CI (2026-12-08).** Le workflow `ci` est vert sur `8bc6512` puis sur `8bac21462c5b695e8cd2bfa388bc5f5dfcd6eb9e`, avec ses trois jobs :
- « Go checks, tests and build » : `go test -count=1 ./...` avec Postgres embarqué, aucun `FAIL`, et l'étape CM-1 avec 7 lignes `--- PASS: TestNoOverwrite` ;
- « Windows tests (Core, Daemon, CLI) » : aucun `FAIL`, CM-1 avec les mêmes 7 tests ;
- « Compose config and image build ».

Le statut passe de `in-review` à `built` avec `tickets.py mark`.

**Reste à faire, hors de ce poste.** Le Verify du fondateur sur une copie de sa sauvegarde, et le spike OQ-23 sur les 25 fichiers réels (section Verification). Les hypothèses des Implementation Notes restent à relire par l'utilisateur.
