---
title: "La licence se vérifie hors ligne et ne prend jamais les sauvegardes en otage"
type: feature
ticket: '2'
created: '2026-12-09'
status: in-review
baseline_revision: '6502309695c286cac60c7b5910cbdf55e2ffaa05'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E07-REQ-20, E07-REQ-21, E07-REQ-22, E07-REQ-23, E07-REQ-24, E07-REQ-25, E07-REQ-26, E07-REQ-27, E07-REQ-28, E07-REQ-29, E07-REQ-30, E07-REQ-31, E07-REQ-32, E07-REQ-33, E07-REQ-34, E07-REQ-35, E07-REQ-36, E07-REQ-37, E07-REQ-38, E07-REQ-39, E07-REQ-40, E07-REQ-41, E07-REQ-42, E07-REQ-43 ; INV-3, INV-15, INV-16

**Problem:** Le Service ne tient aucune licence : un Joueur synchronise sans limite de temps ni d'Appareils, aucun jeton signé ne permet au Démon de savoir hors ligne s'il peut envoyer, et le joueur n'a aucun moyen d'exporter les Têtes de son compte.

**Approach:** Service : cinq états de licence sur le Joueur (migration `0007`), fin d'essai paresseuse à l'horloge du Service, siège parmi les trois premiers Appareils actifs, jeton Ed25519 de 30 jours émis par `GET /v1/licence`, refus des nouvelles Versions sans droit d'envoi (archive et validation), commandes d'administration `licence set` et `licence keygen`, refus de démarrer sans clé. Démon : renouvellement du jeton à chaque synchro en ligne, vérification hors ligne avec l'heure bornée, suspension du seul envoi avec une cause exposée, export des Têtes.

## Boundaries & Constraints

**Always:** INV-3 : une Version locale dont l'envoi est suspendu reste dans le dossier de l'émulateur et dans la file ; aucune suppression ni aucun écrasement pour une raison de licence (E07-REQ-32, E07-REQ-33). INV-15 : sans licence valable, seuls `PUT /v1/blobs` et la validation d'une Version nouvelle sont refusés ; récupération (`GET` des archives, des Sauvegardes, des changements, de l'historique), choix d'un Conflit, restauration d'une Version gardée, `prepare` et export restent permis. INV-16 : toute heure de licence (début et fin d'essai, émission, fin de validité, fin de l'option) vient de l'horloge du Service ; l'heure bornée (max de l'heure système, de la date de construction, de la dernière heure du Service vue) ne sert qu'à juger la fin de validité et la fin du droit d'envoi du jeton, dans `internal/core/licence` et la porte d'envoi du Démon, jamais dans `internal/core/engine`, un tri, une décision ou une mesure d'une Sauvegarde. Une Sauvegarde suspendue reste `local_changes` ; la cause de licence s'expose à part (aucun huitième état). Refus en RFC 9457 avec `code` stable. Jamais de jeton de licence, de clé privée ni de jeton d'Appareil dans un journal, un chemin d'URL ou une chaîne de requête. Clé privée lue d'un fichier (secret Docker ou fichier monté), jamais dans l'image, dans Git ni dans une variable en clair ; clés de test générées en mémoire. Migration `0007` additive. Ajouts localisés en fin de bloc dans les fichiers partagés (`cmd/syncsave/main.go`, `cmd/syncsave-server/main.go`, `internal/server/api/api.go`, `internal/protocol/protocol.go`, `internal/client/daemon/daemon.go`, `internal/client/localapi/*.go`, `internal/client/servicetest/servicetest.go`, `internal/client/state/state.go`, les deux contrats YAML, `.github/workflows/ci.yml`), sans reformater ni déplacer l'existant. `CGO_ENABLED=0`, aucune nouvelle dépendance de module. Code, identifiants et commentaires en anglais ; documents en français.

**Never:** paiement, webhooks, fournisseur, compteurs de vente (7.4) ; clé de licence saisie, espace compte web, conversion de précommande (7.3) ; écrans ECR-27 (E04 à E06) ; plafond de 1 Gio et suppression à 90 jours de l'option hébergée (E09) ; rotation de clé ; paire de production et clé publique des binaires distribués (E04, AD-24) ; une vraie clé dans le dépôt ; modifier `0001` à `0006` ; lancer `go test`, `go run` ou un binaire construit sur ce PC, ou contourner la règle Defender ; écrire par un heredoc du shell un texte qui contient des `\`.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E07-REQ-20, E07-REQ-21 | fin d'essai | compte créé, horloge du store avancée de 14 jours (13 j 23 h 59 : encore `trial`) | `Entitlement` rend `trial_ended`, écrit en base | — |
| E07-REQ-22, E07-REQ-23, E07-REQ-24, E07-REQ-25 | jeton | `GET /v1/licence` d'un Appareil en essai, puis d'un compte `active` | jeton `sslt1.…` vérifiable par la clé publique ; `player_id`, `device_id`, `issued_at` = heure du Service, `expires_at` = +30 j ; essai : `upload_until` = fin d'essai ; actif : `upload_until` = `expires_at` | clé absente des `Options` : 503 `licence_unavailable` |
| E07-REQ-26 | vérif. hors ligne | Démon avec clé de test, jeton valide stocké, Service injoignable ; puis jeton à signature altérée | porte ouverte, puis cause `licence_invalid` ; aucun appel réseau par la vérification | — |
| E07-REQ-27, E07-REQ-28 | heure bornée | heure système 1970, jeton émis la veille selon le Service | heure retenue = dernière heure du Service vue ; envoi permis ; décisions et ordre des Sauvegardes identiques | test de source : `internal/core/engine` n'appelle ni `time.Now`, ni `time.Since`, ni `time.Until`, ni le paquet `licence` |
| E07-REQ-29 | renouvellement | deux synchros en ligne à un jour d'intervalle (horloge du Service) | le jeton gardé est le second (`issued_at` plus récent) ; `last_service_time` ne recule jamais | renouvellement en échec : l'ancien jeton reste |
| E07-REQ-30, E07-REQ-31, E07-REQ-32, E07-REQ-33, E07-REQ-34, INV-3, INV-15 | suspension | jeton expiré depuis 31 jours (heure bornée), sauvegarde modifiée, `sync` | aucune archive envoyée ; fichiers locaux intacts ; entrée gardée en file ; état `local_changes`, cause `licence_expired` ; `status` (API locale) : `licence.upload_suspended` = true, `licence.cause` = `licence_expired` ; `prepare`, `restore`, `export` réussissent | — |
| E07-REQ-35, E07-REQ-36 | refus au Service | licence passée à `refunded` par `SetLicence` | `PUT /v1/blobs` et validation d'une Version nouvelle : 403 `licence_refunded` ; validation d'une Version déjà gardée (restauration), résolution d'un Conflit, `GET` : acceptés | Démon : entrée gardée, `local_changes`, cause `licence_refunded`, envoi arrêté pour ce tour |
| E07-REQ-37, E07-REQ-38 | trois Appareils | quatre Appareils actifs (et un `web` inséré en SQL, non compté) | les trois plus anciens : `device_seat` true ; le quatrième : `device_seat` false, `upload_until` null, envoi refusé 403 `licence_device_limit`, récupération permise ; après retrait d'un des trois, son jeton suivant porte `device_seat` true | — |
| E07-REQ-39 | export | `syncsave export --out <dossier vide ou absent>` | la Tête de chaque Sauvegarde du compte extraite dans `<out>/<system>/<format_family>/<title_id>` (suffixe `--<slot>` si slot) ; résultat : liste des Sauvegardes écrites | dossier non vide : `export_target_not_empty` ; chemin relatif : `invalid_path` ; non relié : `not_enrolled` |
| E07-REQ-40 | option | `SetLicence` avec `HostingDays` = 365 | `rights.hosting_until` = horloge du Service + 365 j dans le jeton suivant | `HostingDays` = 0 : `hosting_until` null |
| E07-REQ-41 | administration | `syncsave-server admin licence set --player <uuid> --state active` | licence `active` affichée ; jeton suivant : `upload_until` = `expires_at` | Joueur inconnu : sortie 1 ; état inconnu, UUID invalide, aucun réglage : sortie 2 |
| E07-REQ-42 | migration | Joueurs créés en `0006` (dont `trial_started_at` nul), puis `0007` | chaque Joueur `trial` ; `trial_started_at` nul daté de la migration ; un début déjà posé reste | — |
| E07-REQ-43 | démarrage | `serve` sans `SYNCSAVE_LICENCE_KEY_FILE`, ou fichier illisible ou invalide | sortie 1, journal JSON `ERROR` qui nomme `SYNCSAVE_LICENCE_KEY_FILE`, avant toute connexion à Postgres | — |
| contrôle en plus | clé de génération | `admin licence keygen --out F` | `F` créé en 0600 (PEM PKCS#8 Ed25519), refus s'il existe ; stdout : `key_id` et clé publique base64 | `--out` absent : sortie 2 |

</intent-contract>

## Code Map

- `internal/core/catalogsign/catalogsign.go` -- modèle à suivre (préfixe de domaine, `KeyID` = 16 hex du SHA-256 de la clé, `KeySet`, `ParseKeys` strict, `EmbeddedKeys`) ; ne pas l'importer depuis `licence` (racines de confiance distinctes) : recopier les ~40 lignes du `KeySet`.
- `internal/core/licence/` (nouveau) -- format du jeton, `Sign`, `Verify`, `BoundedNow`, `KeySet`, `keys.json` embarqué (liste vide), `LoadPrivateKey`, `MarshalPrivateKey`.
- `internal/protocol/licence.go` (nouveau) -- états, codes, `LicenceClaims`, `LicenceRights`, `LicenceResponse` ; `protocol.go` intouché.
- `internal/buildinfo/buildinfo.go` -- ajouter `BuildDate` (ldflags) et `BuildTime()`.
- `internal/server/store/migrations/0007_licences.sql` (nouveau) ; `internal/server/store/licence.go` (nouveau) -- `Entitlement`, `SetLicence`. `export_test.go` a `SetClock`.
- `internal/server/store/sync.go` -- `CommitInput` : ajouter `DenyNew string` ; dans `Commit`, après le verrou de la Sauvegarde, refus d'une Version absente de `versions` (`save_id`, `version_id`) par `*UploadDeniedError{Code}` quand `DenyNew` est posé. Store appelé directement par les tests existants avec `DenyNew` vide : comportement inchangé.
- `internal/server/api/api.go` -- `Store` (+ `Entitlement`), `Options.LicenceKey ed25519.PrivateKey` (nil : `GET /v1/licence` 503 `licence_unavailable`, refus d'envoi toujours appliqués), route `GET /v1/licence` en fin de `routes` et de `handlers`. `limit_test.go` `memoryStore` : stub `Entitlement` (droit d'envoi accordé).
- `internal/server/api/handlers.go` -- `handlePutBlob` (refus avant lecture du corps), `handleCommit` (`DenyNew`), mappage de `*store.UploadDeniedError` en 403. `internal/server/api/licence.go` (nouveau) -- `handleLicence`, `uploadDenial`.
- `internal/server/config/config.go` -- `EnvLicenceKeyFile = "SYNCSAVE_LICENCE_KEY_FILE"`, `Config.LicenceKeyFile` (facultatif dans `Load` : `admin migrate`, `enroll`, `publish-catalog` n'en ont pas besoin).
- `cmd/syncsave-server/main.go` -- `serve` : charger la clé juste après `config.Load` (refus de démarrer), la passer à `api.Options.LicenceKey` ; `admin licence set|keygen` (`case "licence"` et lignes d'usage ajoutés en fin de bloc) ; code dans un nouveau `cmd/syncsave-server/licence.go`.
- `contracts/licence/licence-token.md` (nouveau) ; `contracts/openapi/syncsave-v1.yaml` (route, schémas, codes 403) ; `contracts/localapi/localapi-v1.yaml` (`licence` de `status`, `POST /v1/exports`).
- `internal/client/service/` -- nouveau `licence.go` : `(*Client).Licence(ctx)`.
- `internal/client/servicetest/` -- nouveau `licence.go` + route ajoutée au routeur (fin de bloc dans `servicetest.go`) : `SetLicenceKey`, `SetLicence(state, seated, uploadDenied)`, `LicenceCalls()`.
- `internal/client/state/state.go` -- champs facultatifs `LicenceToken`, `LastServiceTime`, `LicenceRefusal` (fin de struct).
- `internal/client/daemon/daemon.go` -- `Config.LicenceKeys *licence.KeySet`, `Config.WallClock func() time.Time`, `Config.BuildTime time.Time` (défauts dans `New`), `adopt` vide `LicenceToken` et `LicenceRefusal` au changement d'Appareil ou de Joueur ; `Executor` : `Export` ; codes `export_target_not_empty`.
- `internal/client/daemon/sync.go` -- `run` étape 7 (porte d'envoi), `flush` (refus de licence du Service), `settle` et `statusOf` (`queued` + cause de licence → `local_changes`), `StatusResult.Licence`. `classify` intouché pour les autres codes.
- `internal/client/daemon/licence.go`, `export.go` (nouveaux).
- `internal/client/localapi/{localapi.go,client.go}` -- `POST /v1/exports` aux deux endroits, en fin de bloc.
- `cmd/syncsave/main.go` -- `case "export"` et ligne d'usage ; `status` affiche la cause ; `opsConfig` inchangé (clés embarquées) ; code dans `cmd/syncsave/export.go`.
- `internal/core/engine/engine.go` -- lecture seule ; nouveau test de source à côté.
- `internal/e2e/` -- `startService` (`e2e_test.go`) : y passer une clé de test (`LicenceKey`) ; nouveau `licence_test.go`.
- `deploy/roketlab/compose.dev.yaml`, `.env.example`, `.gitignore` -- secret de dev.
- `.github/workflows/ci.yml` -- rien : `./...` (Linux) et `./internal/core/...`, `./internal/client/...`, `./cmd/syncsave/...` (Windows) couvrent les nouveaux paquets.

## Tasks & Acceptance

**Execution:**
- [x] `internal/protocol/licence.go` (+ test) -- états, codes, types, `IsLicenceRefusal`, `ValidLicenceState` -- socle partagé.
- [x] `internal/core/licence/{licence.go,keys.go,keys.json}` (+ `licence_test.go`) -- Design Notes ; tests `TestSignVerifyRoundTrip`, `TestVerifyRefusesTamperedPayload`, `TestVerifyRefusesTamperedSignature`, `TestVerifyRefusesUnknownKey`, `TestVerifyRefusesOtherFormat`, `TestVerifyRefusesOversized`, `TestBoundedNowTakesTheLatest` (1970 / build / Service), `TestDecisionCauses` (chaque cause), `TestPrivateKeyRoundTrip`, `TestEmbeddedKeysParse`, `TestContractVectors` (lit `contracts/licence/licence-token.md`) -- E07-REQ-23 à 27, 30.
- [x] `internal/core/engine/clock_test.go` -- test de source `go/parser` -- E07-REQ-28.
- [x] `internal/buildinfo/buildinfo.go` (+ test) -- `BuildTime()`.
- [x] `contracts/licence/licence-token.md` -- format, signature, champs, règles du Démon, vecteurs.
- [x] `internal/server/store/migrations/0007_licences.sql`, `licence.go`, `sync.go` (+ `licence_test.go`) -- tests `TestTrialEndsAfterFourteenDays`, `TestTrialStartFilledWhenNull`, `TestSetLicenceStatesAndHosting`, `TestSetLicenceUnknownPlayer`, `TestThreeSeatsWebNotCounted`, `TestRemovedDeviceFreesSeat`, `TestCommitDenyNewRefusesNewKeepsKept`, `TestMigrationPlacesExistingPlayersInTrial` -- E07-REQ-20, 21, 35, 37, 38, 40, 42.
- [x] `internal/server/api/{api.go,licence.go,handlers.go}`, `limit_test.go` (+ `licence_test.go`) -- tests `TestAPILicenceTokenTrialAndActive`, `TestAPILicenceRenewedLater`, `TestAPILicenceUnavailableWithoutKey`, `TestAPIRefundedRefusesNewVersionsKeepsRecovery` (PUT 403, commit nouveau 403, restauration 200, résolution 200, `GET /v1/saves` 200, `GET /v1/blobs` 200), `TestAPIFourthDeviceHasNoSeat` (et siège gagné après retrait), `TestAPIHostingInToken`, `TestAPITrialEndedRefusesUpload` -- E07-REQ-22 à 25, 29, 35 à 38, 40.
- [x] `internal/server/config/config.go` (+ test), `cmd/syncsave-server/{main.go,licence.go}` (+ `licence_test.go`) -- tests `TestServeRefusesWithoutLicenceKey` (variable absente, fichier absent, fichier invalide), `TestAdminLicenceSet` (Postgres embarqué), `TestAdminLicenceSetRefusals`, `TestAdminLicenceKeygen` -- E07-REQ-41, 43.
- [x] `contracts/openapi/syncsave-v1.yaml` -- `GET /v1/licence`, `LicenceResponse`, 403 de `PUT /v1/blobs` et `POST /v1/commits` (test de contrat existant).
- [x] `internal/client/service/licence.go` (+ test), `internal/client/servicetest/{servicetest.go,licence.go}`, `internal/client/state/state.go` (+ test de relecture d'un état de 7.1).
- [x] `internal/client/daemon/{daemon.go,licence.go,export.go,sync.go}` (+ `licence_test.go`, `export_test.go` existant à ne pas confondre : nommer le nouveau fichier `exportsaves_test.go`) -- tests `TestUncheckedWithoutKeysNoLicenceCall`, `TestLicenceRenewedOnOnlineSync`, `TestOfflineValidTokenAllowsUpload` (puis signature altérée : `licence_invalid`, aucun appel), `TestBoundedNowUsesLastServiceTime` (1970), `TestExpiredTokenSuspendsUploadKeepsLocal` (31 j : file gardée, fichiers intacts, `local_changes`, cause, `Status`), `TestSuspendedPrepareRestoreStillWork`, `TestServiceLicenceRefusalKeepsEntry`, `TestAdoptClearsLicenceToken`, `TestExportWritesEveryHead`, `TestExportRefusesNonEmptyTarget` -- E07-REQ-26, 27, 29 à 34, 39.
- [x] `internal/client/localapi/{localapi.go,client.go}`, `contracts/localapi/localapi-v1.yaml` (+ test) -- `POST /v1/exports`, `licence` dans `status`.
- [x] `cmd/syncsave/{main.go,export.go}` (+ `export_test.go`) -- `syncsave export --out DIR`, ligne de licence dans `status`.
- [x] `internal/e2e/{e2e_test.go,licence_test.go}` -- `TestE2ETrialEndedSuspendsUploadKeepsRecovery`, `TestE2EOfflineThirtyOneDaysSuspends`, `TestE2EFourthDeviceWithoutSeat` -- Verify du ticket.
- [x] `deploy/roketlab/{compose.dev.yaml,.env.example}`, `.gitignore` -- secret `licence_signing_key`.

**Acceptance Criteria:**
- E07-REQ-28: WHEN le Démon décide, trie ou mesure une Sauvegarde ou une Version, the Daemon shall n'utiliser ni l'heure bornée ni l'heure système.
- INV-15: WHILE l'envoi est suspendu pour la licence, the Daemon shall réussir `prepare`, `restore`, `resolve` et `export` comme sans suspension.
- Must not change: WHEN aucune clé de licence n'est connue du Démon, the Daemon shall synchroniser comme avant cette story, sans appeler `GET /v1/licence` (tests existants verts sans affaiblir leurs assertions).
- Must not change: WHEN un test existant du store appelle `Commit` sans `DenyNew`, the store shall valider comme avant.
- Contrats: WHEN les tests tournent, each route du Service et de l'API locale shall figurer dans son fichier OpenAPI.
- Journaux: WHEN le Service ou le Démon journalise une opération de licence, the log line shall ne contenir aucun jeton de licence ni clé.

## Implementation Notes

Construit le 2026-12-09, toutes les tâches livrées, l'arbre compile. Aucun test n'a tourné sur ce poste (règle Defender) : les tests nommés dans Tasks, et les tests existants, seront tranchés par la CI.

**Hypothèses du plan, reprises telles quelles :**
- [HYPOTHÈSE : un Démon sans clé publique de licence embarquée ne vérifie pas la licence. C'est le cas aujourd'hui : `keys.json` est vide. Ce Démon n'appelle pas `GET /v1/licence` et laisse la décision au Service. Les binaires distribués de E04 embarqueront la clé.]
- [HYPOTHÈSE : tant qu'il n'a reçu aucun jeton, le Démon ne suspend pas l'envoi ; le Service décide.]
- [HYPOTHÈSE : les vecteurs du contrat n'ont pas de jeton figé, faute de pouvoir exécuter Go sur ce poste. `TestContractVectors` journalise le jeton calculé ; il faut le recopier dans `contracts/licence/licence-token.md` après la première CI.]
- [HYPOTHÈSE : `preordered` donne le droit d'envoi, comme `active`.]
- [HYPOTHÈSE : le refus du Service vise `PUT /v1/blobs` et la validation d'une Version absente de la Sauvegarde. Restaurer une Version gardée, résoudre un Conflit et les `GET` restent permis.]
- [HYPOTHÈSE : la migration `0007` ne date que les débuts d'essai nuls ; un début déjà posé reste.]
- [HYPOTHÈSE : `admin licence set --state trial` garde le début d'essai ; l'option explicite `--restart-trial`, permise seulement avec `--state trial`, le remet à l'heure du Service pour 14 jours de plus (revue de suivi).]
- [HYPOTHÈSE : hors ligne, le Démon ne juge à l'heure bornée que `expires_at` ; il lit dans le jeton l'état, le siège et la présence d'un `upload_until`, sans comparer d'heure à `upload_until`, dont la fin est laissée au Service (revue de suivi).]
- [HYPOTHÈSE : les sièges vont aux trois plus anciens Appareils actifs non `web`, triés par `created_at` puis `id`.]
- [HYPOTHÈSE : dans le code de refus, l'état prime sur le siège : une licence `refunded` répond `licence_refunded` même sur un Appareil sans siège.]
- [HYPOTHÈSE : la clé privée n'est lue que d'un fichier (`SYNCSAVE_LICENCE_KEY_FILE`, secret Docker), jamais d'une variable en clair.]
- [HYPOTHÈSE : `serve` exige la clé même sans `SYNCSAVE_BLOB_DIR`. Le refus a lieu juste après `config.Load`, avant Postgres.]
- [HYPOTHÈSE : l'export écrit dans un dossier vide ou absent, et en extrait les Têtes : des fichiers de sauvegarde, pas des archives.]
- [HYPOTHÈSE : la dernière heure du Service vue vient seulement de l'`issued_at` d'un jeton vérifié, jamais d'un en-tête HTTP `Date`.]

**Hypothèses et écarts de la construction :**
- [HYPOTHÈSE : `TestServiceReadsNoPrivateKey` (AD-09, `cmd/syncsave-server/catalog_test.go`) est assoupli, ce qui change l'assertion d'un test existant. Avant, `ed25519.PrivateKey` était interdit dans tout le code du Service. Il est désormais admis seulement dans `cmd/syncsave-server/licence.go` (`serve`, `keygen`) et `internal/server/api/api.go` (`Options.LicenceKey`), et le test échoue si l'un de ces deux fichiers n'est plus parcouru. `ParsePKCS8PrivateKey` et `"PRIVATE KEY"` restent interdits : le PEM est lu et écrit par `internal/core/licence`. `catalogsign.Sign` est ajouté aux interdits : le Service ne signe jamais de catalogue.]
- [HYPOTHÈSE : `syncsave export --out` accepte un chemin relatif, résolu par `filepath.Abs` depuis le dossier courant, au lieu de le refuser. `invalid_path` pour un chemin relatif ne vient donc que de l'API locale ; il est testé au niveau du Démon et de l'API locale.]
- [HYPOTHÈSE : codes d'erreur de l'export. Une Tête non portable ou une archive qui ne s'extrait pas → `service_error`. Une écriture impossible dans le dossier cible → `invalid_path`. Une cible qui est un fichier → `export_target_not_empty`.]
- [HYPOTHÈSE : chaque renouvellement remplace le jeton tenu, s'il est vérifié et émis pour cet Appareil et ce Joueur, même quand il donne moins de droits (essai terminé, siège perdu). C'est l'état présent du Service. Seule la dernière heure du Service vue est monotone.]
- `.dockerignore` reçoit `deploy/roketlab/secrets`, ce que le plan ne prévoyait pas : la clé de développement ne doit jamais entrer dans le contexte de construction de l'image.
- `admin licence` sans sous-commande affiche son usage et sort en 0, comme `admin` seul.
- `admin licence keygen` crée en 0700 le dossier parent s'il manque, car `deploy/roketlab/secrets/` n'existe pas dans un clone neuf. Le fichier reste créé en `O_EXCL`, mode 0600.
- Faux Service (`servicetest`) : la fin d'essai est paresseuse, à son horloge (`receivedBase` + 14 jours), comme dans le store. Ainsi les tests du Démon qui avancent cette horloge voient `trial_ended`.
- Les messages d'erreur de l'export ne contiennent aucun chemin, selon le contrat de l'API locale : le `detail` ne porte ni jeton ni chemin.
- `Status` réapplique la cause de licence à la lecture. L'état stocké d'une Liaison peut en effet dater d'avant un renouvellement ; une Version en file passe ainsi de `upload_pending` à `local_changes` et inversement, sans huitième état.
- e2e : le Service tourne à l'horloge réelle. La fin d'essai est simulée par un `UPDATE players SET trial_started_at`, l'absence de 31 jours par l'heure système simulée du Démon (`Config.WallClock`).

**Risques à surveiller :**
- Image `nonroot` : un fichier de secret Compose en 0600, possédé par l'utilisateur de l'hôte, peut être illisible par l'UID du conteneur. `serve` refuse alors de démarrer, et son journal nomme `SYNCSAVE_LICENCE_KEY_FILE`. À vérifier au premier `up` sur roketlab.
- Chaque `PUT /v1/blobs`, `POST /v1/commits` et `GET /v1/licence` ouvre une transaction `SELECT … FOR UPDATE` sur la ligne du Joueur. Les envois d'un même Joueur sont donc sérialisés ; c'est acceptable à l'échelle visée.
- Le Démon appelle `GET /v1/licence` à chaque tour en ligne, sans seuil de renouvellement.
- Démon sans clé, refusé par le Service : `LicenceRefusal` est posé et le tour s'arrête. Tant que la file attend, le `Tick` suivant (30 s) retente. Chaque essai coûte un `PUT` refusé avant la lecture du corps.
- `docker compose … config -q` n'a pas tourné : Docker est absent de ce poste. Le job `docker` de la CI le lancera. Si Compose exigeait l'existence du fichier de secret à cette étape, le job échouerait faute de `deploy/roketlab/secrets/licence-signing-key` dans le dépôt.

**Vérifié sur ce poste :**
- `gofmt -l .` : aucune sortie.
- `go vet ./...`, `GOOS=linux go vet ./...`, `GOOS=windows go vet ./...` : aucun diagnostic.
- `go mod verify` : « all modules verified » ; `go mod tidy -diff` : aucun écart.
- `CGO_ENABLED=0 go build ./...` et les trois compilations croisées (`syncsave-server` linux/amd64, `syncsave` linux/amd64 et windows/amd64) : succès.

**Correctifs de la revue (appliqués par l'orchestrateur de la construction, le sous-agent d'implémentation ne pouvant être repris de façon synchrone) :**
- `internal/core/licence/licence.go` `Decide` : l'état (`trial_ended`, `refunded`) prime désormais sur le siège, comme `store.Entitlement.Denial` ; deux cas ajoutés à `TestDecisionCauses` ; tableau des causes du contrat réordonné.
- `internal/client/daemon/sync.go` : le renouvellement du jeton passe après la propagation des Têtes (une porte d'avant-jeu n'attend plus `GET /v1/licence`) ; `flush` efface `LicenceRefusal` quand la file a été parcourue sans refus de licence.
- `internal/client/daemon/licence.go` `withLicence` : une cause de licence stockée sur une Liaison est remplacée par la cause courante quand elle a changé.
- `internal/client/daemon/export.go` : un export interrompu dit combien de sauvegardes sont déjà écrites et qu'il faut un dossier vide ou neuf pour recommencer.
- `internal/client/servicetest/servicetest.go` : le faux Service refuse pour la licence après `blob_missing`, dans l'ordre du store.
- `internal/client/localapi/localapi.go` : le cas `export_target_not_empty` est déplacé en fin de `switch` (ajout localisé).
- `deploy/roketlab/compose.dev.yaml` : l'en-tête nomme l'étape `chown 65532:65532` du secret sous Linux.

## Plan Change Log

- 2026-12-09, fusion dans `main` par l'orchestrateur :
  - la migration `0007_licences.sql` devient `0008_licences.sql`, puisque `0007_game_bindings.sql` (story 3.3) est déjà sur `main` ; `TestMigrationPlacesExistingPlayersInTrial` applique désormais les migrations 0001 à 0007 avant la 0008 ;
  - le harnais e2e de l'application de bureau (`apps/desktop/e2e/harness.ts`) crée une clé de licence synthétique par `admin licence keygen` et pose `SYNCSAVE_LICENCE_KEY_FILE`, car `serve` l'exige désormais ;
  - le client de bureau est régénéré avec `POST /v1/exports` et le bloc `licence` du statut.

## Review Triage Log

### 2026-12-09 — Review pass
- verdicts: 12 findings — high 0, medium 5, low 6, false 1, maybe-false 0
- findings:
  - `[medium]` `[patch]` La cause d'un même refus diffère entre le Service (`Denial` : l'état prime sur le siège) et le Démon (`Decide` : le siège d'abord) ; le contrat se contredisait. — Vérifié : un compte remboursé sur un 4ᵉ Appareil donnait `licence_refunded` au Service et `licence_device_limit` au Démon. Correctif : `Decide` teste `trial_ended` et `refunded` avant le siège ; cas `refunded without seat` et `trial_ended without seat` ajoutés à `TestDecisionCauses` ; tableau du contrat réordonné.
  - `[medium]` `[patch]` Un export interrompu laisse des Têtes dans le dossier, et la relance est refusée en `export_target_not_empty` sans explication. — Vérifié dans `export.go` (retour au premier échec, contrôle de dossier vide en tête). Correctif minimal : le message d'erreur dit combien de sauvegardes sont déjà écrites et qu'il faut un dossier vide ou neuf ; rien n'est supprimé.
  - `[medium]` `[patch]` `LicenceRefusal` restait posé quand la file se vidait sans envoi accepté (conflit, refus d'un autre ordre, restauration) : `status` disait l'envoi suspendu à tort. — Vérifié : seul `sentOK` l'effaçait. Correctif : `flush` l'efface quand la file a été parcourue sans refus de licence.
  - `[low]` `[patch]` `withLicence` gardait sur une Liaison une cause de licence périmée quand la cause courante en était une autre. — Vérifié (aucun cas ne couvrait `licence_X` → `licence_Y`). Correctif direct : un cas qui remplace la cause stockée par la cause courante.
  - `[low]` `[patch]` Le faux Service refusait pour la licence avant `blob_missing`, à l'inverse du store et du contrat. — Vérifié dans `servicetest.go`. Correctif : `deniesNew` déplacé après la recherche de l'archive.
  - `[medium]` `[patch]` Le renouvellement du jeton tournait dans la porte d'avant-jeu, avant le téléchargement des Têtes. — Vérifié (`renewLicence(sctx, …)` juste après `refresh`). Correctif : l'appel passe après `propagate`, avant l'étape 7 qui en a besoin.
  - `[low]` `[patch]` Le cas `export_target_not_empty` était inséré au milieu du `switch` de `statusOf` dans l'API locale, contre la règle des ajouts localisés. — Correctif : déplacé en fin de `switch`.
  - `[medium]` `[patch]` Le démarrage rapide de `compose.dev.yaml` échoue sous Linux : le secret en 0600 de l'hôte est illisible par l'utilisateur nonroot 65532. — Vérifié (Dockerfile nonroot, `keygen` en 0600, étape `chown` seulement dans `.env.example`). Correctif : l'en-tête de `compose.dev.yaml` nomme l'étape `chown`.
  - `[false]` `[reject]` `TestServiceReadsNoPrivateKey` serait affaibli. — Réfuté : le test garde l'interdit général de `ed25519.PrivateKey` hors de deux fichiers nommés (dont il exige le parcours), garde `ParsePKCS8PrivateKey` et `PRIVATE KEY`, et ajoute `catalogsign.Sign` : c'est l'exception nommée que demande le constat. AD-15 donne au Service la clé de signature des jetons.
  - `[low]` `[reject]` Une coupure réseau pendant l'extraction d'une Tête donne le message « archive invalide » au lieu d'une erreur de transport. — Réel, mais l'export se relance (avec le message du correctif ci-dessus) et distinguer les erreurs de transport de `version.Extract` ajoute une branche de classification : rejeté.
  - `[low]` `[reject]` Deux Têtes peuvent viser le même dossier (`title--slot` ambigu, casse sur un système insensible, noms réservés Windows). — Réel en théorie ; les TitleID sont des identifiants hexadécimaux de console, le slot est rare, et le correctif ajoute un schéma de nommage : rejeté.
  - `[low]` `[reject]` La vérification hors ligne est inactive dans les binaires actuels (`keys.json` vide). — Réel et voulu : la paire de production et la clé publique des clients distribués relèvent de E04 (AD-24) d'après le ticket lui-même. Le choix est soumis à l'utilisateur en `[HYPOTHÈSE]` ; le Service refuse les nouvelles Versions en attendant.

### Revue de suivi indépendante (Opus, xhigh)

- verdicts : 6 constats — medium 2, low 3, couverture 1 ; tous traités, aucun rejeté.
- constats :
  - `[medium]` `[patch]` Sous suspension, le Démon relançait une synchro toutes les 30 s : une file non vide restait « à envoyer », et `Tick` relançait `run` au rythme de `retryEvery` au lieu de `PollEvery`. Chaque tour coûtait un `GET /v1/changes`, un `GET /v1/licence` et un `PUT` refusé, ou un envoi au stockage du joueur (8.1) suivi d'un refus au commit.
    - Correctif : `sendableQueue` (`games.go`) répond faux dès que `uploadCause(st)` n'est pas vide, qu'il s'agisse d'une cause du jeton ou d'un refus du Service gardé. Le poll de 15 min renouvelle le jeton et réessaie la file.
    - Tests : `TestSuspendedTickWaitsForPoll` (jeton expiré) et `TestServiceRefusalTickWaitsForPoll` (Démon sans clé, refus 403). Aucun appel pendant 14 min de ticks de 30 s, un poll à `PollEvery`, puis l'envoi une fois la licence revenue.
    - Stockage du joueur, vérifié à la lecture : avec une cause du jeton, `run` ne lance pas `flush` (`o.licenceCause(st) == ""`). Aucune archive ne part donc vers le stockage avant le commit.
    - Reste connu : un Démon sans clé, qui ne connaît que le refus du Service, n'a pas d'autre moyen de savoir que la suspension est levée. Son poll de 15 min envoie donc encore une fois l'archive au stockage du joueur avant le refus au commit, toutes les 15 min au lieu de toutes les 30 s. Les binaires de E04 embarqueront la clé.
  - `[medium]` `[patch]` (correctif minimal) Un 4ᵉ Appareil sans siège, avec des sauvegardes à lui, ne pouvait jamais récupérer la Tête du compte. Sa première synchro donne un Conflit local, et la Version locale part en file sans pouvoir être envoyée. `restore` répondait `conflict_open`, `resolve` `unknown_version`, et `unsent_version` disait « run syncsave sync », qui ne peut plus aboutir.
    - Correctif : sous suspension, `unsent_version` (`unsentVersion`, `Resolve` sur une Version de ce seul Appareil) et `conflict_open` (`Restore`, quand une Version de l'Appareil attend en file) nomment la cause de licence et renvoient vers `syncsave export --out DIR`.
    - La ligne de `status` n'affirme plus que les conflits « still work » : elle dit qu'un Conflit avec une Version en attente ne se décide qu'une fois l'envoi permis, et renvoie vers l'export.
    - Tests : e2e `TestE2EFourthDeviceWithOwnSaveGetsTheHeadsByExport`, où le 4ᵉ Appareil a une sauvegarde divergente face à une Tête existante. Le dossier reste intact, la Version reste en file, `restore` et `resolve` nomment la cause et l'export, et l'export écrit la Tête. Aussi `TestSuspendedResolveNamesLicenceAndExport` (Conflit du Service reporté) et `TestStatusShowsTheLicence` adapté.
    - Correctif complet, non implémenté : voir l'hypothèse ci-dessous.
  - `[low]` `[patch]` `admin licence set --state trial` ne prolongeait pas un essai expiré : le début d'essai restait, et la lecture suivante repassait en `trial_ended`.
    - Correctif : option explicite `--restart-trial` (champ `store.LicenceChange.RestartTrial`), permise seulement avec `--state trial`. Elle remet `trial_started_at` à l'heure du Service, et le comportement par défaut ne change pas. `[HYPOTHÈSE]` ci-dessus.
    - Tests : `TestSetLicenceStatesAndHosting` (redémarrage, fin à 14 jours, refus sans `trial`) ; `TestAdminLicenceSet` et `TestAdminLicenceSetRefusals`.
  - `[low]` `[patch]` L'heure bornée jugeait aussi `upload_until`, alors que le ticket ne nomme comme exception à INV-16 que la fin de validité du jeton.
    - Correctif : `Decide` ne compare plus aucune heure à `upload_until`. Un `upload_until` présent laisse partir l'envoi jusqu'à `expires_at` ; un `upload_until` nul reste « sans droit d'envoi », c'est une donnée du jeton et non une lecture d'horloge. Passé `upload_until`, le 403 du Service suspend l'envoi.
    - Contrat mis à jour : paragraphe « Heure bornée », tableau des causes, vecteur de décision du 2026-12-15 (cause vide). Cas ajoutés dans `TestDecisionCauses`. `[HYPOTHÈSE]` ci-dessus.
  - `[low]` `[patch]` Une Version déjà gardée par la Sauvegarde restait bloquée en file quand le `PUT` était refusé pour la licence.
    - Correctif : `send` tente quand même le commit (`commitRefusedBlob`). Le Service le valide si la Version est gardée (`DenyNew`). Sinon il répond 403, ou `blob_missing` quand l'archive n'est jamais arrivée, et l'entrée reste en file sous la cause du refus, sans échec ni retrait (INV-3).
    - Après une validation de ce genre, `LicenceRefusal` garde la cause pour les entrées suivantes. La branche du stockage du joueur (8.1) et `io.NopCloser(f)` sont intactes.
    - Test : `TestKeptVersionCommittedDespiteRefusedArchive`.
  - `[couverture]` `[patch]` Test du Démon pour un 403 de licence au commit après un `PUT` accepté : `TestLicenceRefusalAtCommitAfterAcceptedPut`. Les vecteurs du contrat restent sans jeton figé (hypothèse inchangée).
- [HYPOTHÈSE : opération « récupérer » sous suspension, non implémentée, à soumettre au fondateur. Le joueur demande explicitement, pour une Sauvegarde, d'écrire la Tête du compte dans les dossiers de cet Appareil. La Version locale est d'abord copiée au coffre (INV-7) et reste en file, dans le Conflit local, jusqu'à ce que la licence permette l'envoi. C'est ce qu'attend PARC-10 (« les dernières versions sont écrites sur cet appareil, copie avant écriture »). Risques :
  - INV-3 : l'écriture remplace dans le dossier une Version non envoyée. Seuls le coffre et la file la gardent, et un coffre purgé (`vaultKeep`) ou une file perdue la feraient disparaître. Il faudrait épingler cette Version au coffre tant qu'elle attend.
  - INV-5 : écrire la Tête revient à choisir pour le joueur un côté du Conflit local. Le choix doit rester explicite et réversible, sans préférence affichée, et le Conflit doit rester ouvert jusqu'à l'envoi.
  - INV-7 : la copie avant écriture doit réussir avant toute écriture, et l'ordre coffre, puis file, puis écriture doit survivre à un arrêt brutal.
  - Une fois la licence revenue, la Version en file part sur une base qui n'est plus celle du dossier. Le Service ouvre alors un Conflit (INV-4), ce qui est juste, mais le joueur doit le comprendre.
  - En attendant, `syncsave export` donne les Têtes hors des dossiers d'émulateur, sans rien remplacer.]

## Design Notes

**Contraintes d'exécution (impératives).** Une règle Defender ASR bloque tout exécutable fraîchement compilé sur ce PC : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner (pas de WASM, pas de copie de binaires, pas de réglage Defender, pas d'autre interpréteur). Seules les commandes de Verification tournent ici ; les tests tournent dans la CI GitHub : les écrire complets, sans attente réelle (horloges simulées), et les relire. Toute édition contenant des `\` passe par l'outil Edit ou Write. Ne pas commiter. Ordre, l'arbre restant compilable : protocole et `core/licence` → store, API, config, CLI du Service, contrat OpenAPI → client du Service, faux Service, état → Démon → API locale, CLI, contrat local → e2e → déploiement. Une fois le protocole et `core/licence` écrits, Service et client peuvent aller à deux sous-tâches bornées en parallèle, intégrées et vérifiées ensuite. Budget serré : si le temps manque, livrer dans cet ordre, compilable et vérifié, et dire ce qui manque.

**Jeton** (`internal/core/licence`, contrat `contracts/licence/licence-token.md`). Forme : `sslt1.` + base64url sans remplissage de la charge JSON + `.` + base64url sans remplissage des 64 octets de signature ; 4 096 octets au plus. Message signé : `"syncsave-licence-token-v1\n"` suivi des octets exacts de la charge. Charge (`protocol.LicenceClaims`) : `format` = `syncsave-licence-token-v1`, `key_id` (16 hex, même règle que `catalogsign.KeyID`), `player_id`, `device_id`, `licence_state`, `issued_at`, `expires_at` (RFC 3339 UTC, secondes), `rights` = `{upload_until: string|null, device_seat: bool, hosting_until: string|null}`. `Verify(token, keys)` : forme, taille, base64 strict, clé connue, signature, puis JSON strict (`DisallowUnknownFields`), format, dates lisibles, `expires_at` après `issued_at` ; erreur `*Error{Code}` avec `licence_invalid`. `Sign(claims, priv)` pose `key_id`. Clés de confiance : `keys.json` embarqué (`{"format":"syncsave-licence-keys-v1","keys":[]}`, entrées `key_id` + `public_key` base64), `EmbeddedKeys()`, `NewKeySet(pubs...)`. Clé privée : PEM PKCS#8 (`x509.MarshalPKCS8PrivateKey`) ; `LoadPrivateKey(pem)` refuse tout autre type.
- `BoundedNow(system, build, lastService time.Time) time.Time` = la plus grande des trois.
- `Decide(claims, deviceID, playerID, now) string` : `""` si envoi permis, sinon la cause : autre Appareil ou Joueur → `licence_invalid` ; `now` ≥ `expires_at` → `licence_expired` ; `device_seat` faux → `licence_device_limit` ; `upload_until` nul ou dépassé → selon l'état : `trial`/`trial_ended` → `licence_trial_ended`, `refunded` → `licence_refunded`, sinon `licence_no_upload`.
- Vecteurs : seed Ed25519 fixe (`000102…1f`), deux charges (essai, actif) et leurs altérations, avec le résultat attendu (valide ou code). `TestContractVectors` lit le bloc ` ```json vectors ` du contrat, signe avec la seed, vérifie les résultats, que deux signatures sont identiques, et journalise le jeton calculé ; le jeton exact sera recopié dans le contrat après la première CI. `[HYPOTHÈSE : vecteurs sans jeton figé, faute de pouvoir exécuter Go sur ce poste]`.

**Service.** Migration `0007_licences.sql` : `players.licence_state text NOT NULL DEFAULT 'trial' CHECK (IN ('trial','trial_ended','preordered','active','refunded'))`, `players.licence_changed_at timestamptz NULL`, `players.hosting_ends_at timestamptz NULL`, puis `UPDATE players SET trial_started_at = now() WHERE trial_started_at IS NULL` (E07-REQ-42). Store (`licence.go`, une transaction, `s.now()` UTC) :
- `Entitlement(ctx, playerID, deviceID) (Entitlement, error)` : `SELECT … FOR UPDATE` du Joueur ; `trial` avec début nul → début = maintenant ; `trial` et maintenant ≥ début + `TrialDays` → `trial_ended`, `licence_changed_at` ; sièges = trois premiers Appareils `removed_at IS NULL AND type <> 'web'` par `created_at, id`. Rend `{State, TrialEndsAt, HostingEndsAt, Seated, Now}` ; méthode `UploadUntil(expires)` (actif ou précommandé : `expires` ; essai : min(fin d'essai, `expires`) ; sinon nil ; non assis : nil) et `Denial()` (`""`, `licence_trial_ended`, `licence_refunded`, `licence_device_limit` : l'état prime sur le siège).
- `SetLicence(ctx, playerID, LicenceChange{State *string, HostingDays *int})` : état validé ; `HostingDays` > 0 → `hosting_ends_at` = maintenant + N jours, 0 → nul ; Joueur absent → `ErrPlayerNotFound`. Rend la licence.
- `Commit` : `DenyNew` posé et Version absente de la Sauvegarde → `*UploadDeniedError{Code: DenyNew}`, transaction annulée.
API : `GET /v1/licence` (authentifiée) → 200 `LicenceResponse{token, licence: LicenceClaims}`, `expires_at` = maintenant + 30 j ; `PUT /v1/blobs` et `POST /v1/commits` appellent `Entitlement` ; `PUT` refusé (403, code de `Denial`) avant la lecture du corps ; `POST /v1/commits` passe `DenyNew` = `Denial()`. Résolution, `GET` : aucun contrôle. Jamais le jeton dans le journal d'accès (il est dans le corps).
`serve` : `SYNCSAVE_LICENCE_KEY_FILE` absent → `ERROR` « SYNCSAVE_LICENCE_KEY_FILE is required: the path of the licence signing key (Docker secret) » et sortie 1, avant Postgres ; fichier illisible ou clé invalide : même variable nommée. `admin licence set --player UUID [--state S] [--hosting-days N]` (au moins un réglage) ; `admin licence keygen --out FILE` (sans base, `O_EXCL`, 0600, stdout `key_id: …` et `public_key: …`).

**Démon.** Vérification active seulement si `Config.LicenceKeys` contient au moins une clé (`nil` → `licence.EmbeddedKeys()`, vide aujourd'hui) `[HYPOTHÈSE : un Démon sans clé publique embarquée ne vérifie pas la licence et laisse la décision au Service ; les binaires distribués de E04 embarqueront la clé]`. Active : dans `run`, après `refresh`, si `o.fresh`, `GET /v1/licence` ; jeton vérifié et du bon Appareil → `st.LicenceToken`, `st.LastServiceTime` = max(ancien, `issued_at`), `st.LicenceRefusal` vidé ; échec → ancien jeton gardé, journal sans jeton. Cause locale (`o.licenceCause(st)`, sans réseau) : vérification inactive → `""` ; aucun jeton → `""` `[HYPOTHÈSE : sans jeton reçu, le Démon ne suspend pas ; le Service décide]` ; sinon `Verify` puis `Decide` à `BoundedNow(WallClock(), BuildTime, LastServiceTime)`. Étape 7 : `flush` seulement si `o.fresh` et cause locale vide. Dans `flush`, une `ProblemError` 403 dont `protocol.IsLicenceRefusal(code)` → `st.LicenceRefusal` = code, entrée gardée, aucun échec, arrêt du tour ; un envoi accepté vide `LicenceRefusal`. `settle`, `statusOf` : cause effective = cause locale, sinon `LicenceRefusal` ; une Version en file avec cause effective → `local_changes` et `Cause` = ce code (au lieu de `upload_pending`). `StatusResult.Licence` = `{checked, upload_suspended, cause, licence_state, expires_at, upload_until, hosting_until}`. `adopt` vide `LicenceToken` et `LicenceRefusal` si l'Appareil ou le Joueur change ; `LastServiceTime` reste.
Export : `Export(ctx, out)` : relié requis, `out` absolu (sinon `invalid_path`), absent ou vide (sinon `export_target_not_empty`), `GET /v1/saves`, puis pour chaque Tête téléchargement (`GetBlob`, limite `MaxVersionBytes` du client existant) et `version.Extract` dans `<out>/<system>/<format_family>/<title_id>` (`--<slot>` si slot non vide) ; rend `ExportResult{out, saves: [{key, version_id, folder}]}`. Aucun contrôle de licence. API locale `POST /v1/exports {"out"}` ; CLI `syncsave export --out DIR`.

**Déploiement.** `compose.dev.yaml` : `SYNCSAVE_LICENCE_KEY_FILE: /run/secrets/licence_signing_key`, `secrets: [licence_signing_key]`, et au niveau racine `secrets.licence_signing_key.file: ${SYNCSAVE_LICENCE_KEY_PATH:-./secrets/licence-signing-key}` ; `.env.example` documente la génération (`syncsave-server admin licence keygen --out deploy/roketlab/secrets/licence-signing-key`) sans valeur ; `.gitignore` : `deploy/roketlab/secrets/`.

**Hypothèses du plan** (à recopier dans Implementation Notes, chacune en `[HYPOTHÈSE : …]`) : Démon sans clé embarquée = licence non vérifiée, le Service décide ; sans jeton reçu, pas de suspension ; vecteurs du contrat sans jeton figé ; `preordered` donne le droit d'envoi comme `active` ; le refus au Service vise `PUT /v1/blobs` et la validation d'une Version absente de la Sauvegarde ; la migration ne date que les débuts d'essai nuls ; `--state trial` garde le début d'essai ; siège = trois plus anciens Appareils actifs non `web` ; l'état prime sur le siège dans le code de refus ; clé lue d'un fichier seulement (pas de variable en clair) ; `serve` exige la clé même sans `SYNCSAVE_BLOB_DIR` ; export dans un dossier vide ou absent, Têtes extraites ; la dernière heure du Service vue vient de l'`issued_at` d'un jeton vérifié.

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (types des tests compris)
- `go mod tidy -diff` et `go mod verify` -- expected: aucun écart ; all modules verified
- `CGO_ENABLED=0 go build ./...`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave`, `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/syncsave` -- expected: succès
- CI GitHub après fusion et push par le parent (`go test` interdit sur ce PC) : jobs `go`, `windows`, `docker` verts -- expected: tests nommés dans Tasks verts, tests existants verts.

**Manual checks (if no CLI):**
- Relire chaque test nouveau : horloges simulées, aucune attente réelle, codes stables ; aucun jeton de licence ni clé dans les journaux capturés.

## Auto Run Result

Status: in-review

Le statut reste `in-review` et non `built`, sur consigne de l'orchestrateur : aucun test n'a pu tourner sur ce PC (règle Defender). Le passage à `built` se fera après une CI verte.

**Changement livré.**
- Le Service tient les cinq états de licence sur le Joueur. L'essai de 14 jours se termine de façon paresseuse, à l'horloge du Service.
- Le droit d'envoi va aux trois plus anciens Appareils actifs, sessions `web` non comptées. Un quatrième Appareil s'appaire sans droit d'envoi et récupère ses sauvegardes.
- `GET /v1/licence` émet un jeton Ed25519 de 30 jours. Il porte le Joueur, l'Appareil, l'état, la fin du droit d'envoi (bornée à la fin de l'essai) et la fin de l'option hébergée.
- Sans droit d'envoi, le Service refuse `PUT /v1/blobs` et la validation d'une Version nouvelle (403, code stable). La restauration, le choix d'un Conflit et toutes les lectures restent permis.
- Commandes `admin licence set` et `admin licence keygen`. `serve` refuse de démarrer sans `SYNCSAVE_LICENCE_KEY_FILE`.
- Le Démon renouvelle le jeton à chaque synchro en ligne et le vérifie hors ligne à l'heure bornée.
- Sans droit d'envoi, seul l'envoi s'arrête. La Version locale reste dans le dossier et dans la file, la Sauvegarde reste `local_changes`, et `status` expose la cause.
- Export des Têtes : `syncsave export --out DIR` et `POST /v1/exports`.
- Contrat `contracts/licence/licence-token.md` ; migration `0007_licences.sql`.

**Fichiers.**
- Socle :
  - `internal/protocol/licence.go` : états, codes, types ;
  - `internal/core/licence/` : jeton, clés, heure bornée, décision ;
  - `internal/buildinfo/buildinfo.go` : `BuildTime()` ;
  - `internal/core/engine/clock_test.go` : test de source.
- Service :
  - `internal/server/store/{licence.go,sync.go,migrations/0007_licences.sql}` ;
  - `internal/server/api/{api.go,handlers.go,licence.go}` ;
  - `internal/server/config/config.go` ;
  - `cmd/syncsave-server/{main.go,licence.go}`.
- Clients :
  - `internal/client/service/licence.go` ;
  - `internal/client/servicetest/{servicetest.go,licence.go}` ;
  - `internal/client/state/state.go` ;
  - `internal/client/daemon/{daemon.go,sync.go,licence.go,export.go}` ;
  - `internal/client/localapi/{localapi.go,client.go}` ;
  - `cmd/syncsave/{main.go,export.go}`.
- Contrats et déploiement :
  - `contracts/licence/licence-token.md`, `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml` ;
  - `deploy/roketlab/{compose.dev.yaml,.env.example}`, `.gitignore`, `.dockerignore`.
- Tests : les fichiers `*_test.go` nommés dans Tasks, dont `internal/e2e/licence_test.go`, plus `cmd/syncsave-server/catalog_test.go` adapté.

**Revue** (lentille `quick`, 12 constats) :
- 8 correctifs appliqués :
  - 5 de gravité moyenne : cause différente entre le Service et le Démon, export non relançable sans explication, `LicenceRefusal` périmé, renouvellement dans la porte d'avant-jeu, démarrage Compose sous Linux ;
  - 3 de gravité faible : cause périmée sur une Liaison, ordre des refus du faux Service, ajout localisé dans l'API locale.
- Aucun constat reporté.
- 4 rejetés :
  - test AD-09 affaibli : faux, le test garde l'interdit général avec deux exceptions nommées ;
  - message d'une coupure réseau pendant l'export : faible, et le correctif ajoute une classification ;
  - collisions de dossiers d'export : faible et rare ;
  - vérification inactive faute de clé embarquée : voulu, la clé de production relève de E04 ; soumis en `[HYPOTHÈSE]`.

**Revue de suivi recommandée : true.** Cinq correctifs de gravité moyenne ont été appliqués, aucun de gravité haute. Le risque non vérifié tient à la porte d'envoi du Démon : renouvellement déplacé après `propagate`, effacement de `LicenceRefusal` en fin de `flush`, `withLicence`. Les tests écrits la couvrent, mais aucun n'a tourné.

**Vérification locale** (après les correctifs) : toutes les commandes passent.
- `gofmt -l .` ne sort rien.
- `GOOS=linux go vet ./...` et `GOOS=windows go vet ./...` ne donnent aucun diagnostic.
- `go mod tidy -diff` ne montre aucun écart ; `go mod verify` répond « all modules verified ».
- `CGO_ENABLED=0 go build ./...` passe, ainsi que les compilations de `./cmd/syncsave-server` (linux/amd64) et de `./cmd/syncsave` (linux/amd64 et windows/amd64).
- Non lancés : `go test` (Defender) et `docker compose … config -q` (Docker absent du poste).
- Audit de la matrice : chaque ligne a au moins un test nommé dans Tasks. Aucun n'a tourné ici ; la CI tranche.

**Risques résiduels.**
- Aucun test n'a tourné : la CI les exécutera pour la première fois, y compris les tests existants touchés par les nouvelles règles.
- Compose : si `config -q` exigeait que le fichier de secret existe, le job `docker` échouerait.
- Le jeton figé des vecteurs du contrat reste à recopier après la première CI.
- Les envois d'un même Joueur sont sérialisés par le verrou de la ligne du Joueur.
- Les hypothèses `[HYPOTHÈSE]` restent à valider par l'utilisateur.
