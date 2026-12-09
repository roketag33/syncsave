---
title: "Le catalogue signé arrive sur un Démon installé sans nouvelle version"
type: feature
ticket: '1'
created: '2026-12-08'
status: built
baseline_revision: '03409172314776395f370d0d623e5f80cddee862'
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
  - contracts/catalog/adapter.schema.json
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E03-REQ-01, E03-REQ-02, E03-REQ-03, E03-REQ-04, E03-REQ-05, E03-REQ-06, E03-REQ-07, E03-REQ-08, E03-REQ-09, E03-REQ-10, E03-REQ-11, E03-REQ-12, E03-REQ-13, E03-REQ-14, E03-REQ-15, E03-REQ-16, E03-REQ-17, E03-REQ-18 ; INV-2, INV-14, INV-16 ; OKR-6

**Problem:** Le catalogue d'Adaptateurs n'existe qu'embarqué (v0, story 2.1) : aucun outil ne le signe, le Service n'en garde ni n'en sert aucun, et le Démon ne sait ni recevoir, ni vérifier, ni garder un catalogue plus récent. Un nouvel émulateur demande donc une nouvelle version de l'application, ce qu'AD-09 interdit.

**Approach:** Cœur : enveloppe signée Ed25519 et contrôles communs (`internal/core/catalogsign`), règles INV-2 étendues dans `adapters`. Outil `cmd/catalog-tool` (`keygen`, `sign`, `verify`). Service : migration `0006`, commande `admin publish-catalog` qui vérifie avant de garder, route `GET /v1/catalog`. Démon : catalogue en usage (le plus haut valide entre embarqué et gardé), récupération au démarrage puis toutes les 24 h monotones, application sans redémarrage par une nouvelle détection, version, origine et émulateurs nouveaux exposés par l'API locale et `syncsave status`, version du catalogue enregistrée avec chaque émulateur détecté.

## Boundaries & Constraints

**Always:** INV-2 : un Adaptateur reçu passe par `adapters.Parse`, la validation de l'embarqué, étendue ici : aucune racine, aucun `save_layout`, aucun motif de sauvegarde ne vise un dossier ou un fichier de la liste de refus (`keys`, `firmware`, `registered`, `nand/system`, clés, ROM) ; un tel catalogue est refusé par `catalog-tool verify`, par le Service et par le Démon. INV-14 : rien à saisir ; un catalogue reçu n'ajoute que des emplacements par défaut. INV-16 : le rythme de récupération ne lit que l'horloge monotone injectée (`daemon.Config.Clock`), l'ordre des catalogues ne lit que `catalog_version` ; aucune date d'Appareil dans l'état ni dans une décision. La signature Ed25519 est vérifiée avant toute lecture du contenu (E03-REQ-08). Aucune clé privée, de test ou réelle, dans le dépôt ni dans un binaire : les tests génèrent leur paire en mémoire (`crypto/rand`) ; le Service ne lit jamais de clé privée. Sans clé publique de confiance embarquée (`catalog/keys.json`, vide aujourd'hui), tout catalogue distant est refusé et l'embarqué reste en usage. Un catalogue distant ne livre que des données : famille de clé ou stratégie inconnue → refus (AD-09). Les Liaisons existantes, leurs bases et leurs Sauvegardes restent intactes qu'un catalogue soit accepté ou refusé. `CGO_ENABLED=0`, aucune nouvelle dépendance de module. Code, identifiants, commentaires en anglais. Données synthétiques seulement.

**Never:** Adaptateurs de la liste de départ (forks de Ryujinx : 3.2 ; identité et noms par TitleID : 3.3 ; RetroArch : 3.5 ; Dolphin, PCSX2, PPSSPP : 3.6 ; portages et appareil neuf : 3.4) ; toast, écran ou réglage (E04 à E06) ; distribution signée des binaires (AD-24, autre clé) ; route HTTP de publication (AD-19 : administration par la ligne de commande seulement) ; clé de production ou première publication réelle (gestes du fondateur) ; renommer ou réorganiser quoi que ce soit dans les fichiers partagés avec la story 7.1 (`cmd/syncsave/main.go`, `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml`, `internal/protocol/`, `.github/workflows/ci.yml`) : ajouts localisés seulement ; une migration autre que `0006_catalog.sql` ; lancer `go test`, `go run` ou un binaire construit sur ce PC, ou contourner la règle Defender ; commiter ou pousser.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E03-REQ-01, E03-REQ-02 | clé | `catalog-tool keygen --out <dossier temporaire>/k.pem` ; puis `--out` sous un dossier qui contient `.git` | clé privée PKCS#8 PEM écrite (0600), clé publique et `key_id` affichés ; puis refus (code 1), aucun fichier écrit | fichier déjà présent : refus, rien d'écrasé |
| E03-REQ-03, E03-REQ-04 | signature et contrôle | catalogue valide signé par une clé de test ; même enveloppe modifiée d'un octet après signature ; catalogue hors schéma signé | `verify` accepte le premier (code 0) ; refuse les deux autres (code 1) avec `invalid_signature`, puis `schema_violation` | `sign` refuse un catalogue invalide, rien d'écrit |
| E03-REQ-05, E03-REQ-06 | publication | `syncsave-server admin publish-catalog --file` d'un catalogue bien signé, puis d'un mal signé | le premier gardé et servi par `GET /v1/catalog` aux Appareils enrôlés ; le second refusé : problème RFC 9457 `invalid_signature` (422) sur la sortie d'erreur, code 1, rien de gardé | version ≤ la plus haute publiée : 409 `catalog_not_newer` ; même enveloppe republiée : succès sans changement |
| E03-REQ-07, INV-16 | rythme | `CatalogTick` à 0, horloge monotone simulée à 23 h 59 min puis à 24 h | une requête au démarrage, aucune avant 24 h, une seconde à 24 h ; le Démon ne lit aucune horloge murale, donc une horloge murale reculée d'un an ne change rien (garde : `TestCatalogReadsNoWallClock`, qui échoue si `catalog.go` contient `time.Now` ou `time.Since`) ; sous Linux, l'horloge du catalogue est `CLOCK_BOOTTIME`, qui compte la veille `[DÉCISION DÉLÉGUÉE]` | Service injoignable : nouvel essai 1 h monotone plus tard ; non enrôlé : aucune requête |
| E03-REQ-08, E03-REQ-09 | signature fausse | Service qui sert une enveloppe à la signature altérée | refus `invalid_signature`, catalogue courant gardé, refus journalisé (code, sans chemin) et visible dans `GET /v1/catalog` (`last_check`) | — |
| E03-REQ-10, E03-REQ-11 | version, format | catalogue signé avec `min_daemon_version` 99.0.0 ; puis `format_version` 1 | refus `daemon_too_old`, puis `unsupported_catalog_format` ; catalogue courant gardé | — |
| E03-REQ-12 | retour en arrière | catalogue bien signé de version égale, puis inférieure au courant ; rejeu d'un ancien catalogue capturé avant une publication plus récente | ignorés (`catalog_not_newer`), rien d'écrit | — |
| E03-REQ-13, E03-REQ-17 | application | Démon déjà ouvert, fixture avec un émulateur `sample-fork` inconnu de l'embarqué ; catalogue v2 qui ajoute son Adaptateur | `sample-fork` détecté et lié sans redémarrage ni nouvelle version ; `new_emulators` le nomme, pas Eden déjà trouvé | — |
| E03-REQ-14, E03-REQ-15 | gardé | Démon rouvert hors réseau après acceptation ; puis fichier gardé altéré | v2 reçu en usage, `sample-fork` trouvé ; altéré : écarté (journal), embarqué en usage | gardé de version ≤ embarqué : embarqué en usage |
| E03-REQ-16 | version exposée | `GET /v1/catalog`, `GET /v1/status`, `syncsave status` | version en usage et origine (`embedded` ou `received`) | — |
| E03-REQ-18, OKR-6 | mesure | détection après un nouveau catalogue ; liaison à la main | chaque émulateur détecté porte sa méthode (`auto`, `manual`) et la version du catalogue en usage | — |
| INV-2 | contenu protégé | catalogue bien signé dont un Adaptateur a `save_layout` sous `nand/system`, ou une racine qui finit par `keys` | refusé par `verify`, par la publication et par le Démon (`invalid_catalog`) | — |
| AD-09 | sans clé de production | Démon avec un jeu de clés vide, puis avec les clés embarquées par défaut, face à un catalogue signé par une clé de test | refusé (`no_trusted_key` ou `untrusted_key`), embarqué en usage | — |
| AD-09 | clés stables | catalogue reçu qui change `system`, `format_family`, `key_family`, `slot` ou la stratégie d'un Adaptateur déjà au catalogue en usage | refusé `catalog_changes_keys`, Liaisons intactes | — |

</intent-contract>

## Code Map

- `catalog/catalog.go`, `catalog/v0/catalog.json` -- `V0()` embarque le catalogue v0 (`catalog_version` 1, Adaptateurs `eden`, `lichii`). Ajouter `catalog/keys.json` et `TrustedKeys() []byte` ; ne pas changer `v0/catalog.json`.
- `internal/core/adapters/adapters.go` -- `Parse` (DisallowUnknownFields, `validate`), `validateRoots`, `validateLayout`, `SaveFamily`, `Lookup`, `FormatVersion`. Étendre la validation (INV-2) ; ajouter `ReadHeader`, `SupportsDaemon`, `KeepsKeysOf`. `adapters_test.go` : helpers `mutate`, `first`, `compileSchema` à réutiliser.
- `internal/core/scope/scope.go` -- `Denied(rel)` : réutiliser tel quel pour les règles INV-2 du catalogue.
- `internal/client/daemon/daemon.go` -- `Config`, `New`, `Ops` (verrou `mu`), `detect`, `detectRecovered`, `bind` (écrit `st.Detections`), `Link`, `unknownAdapter`, `Executor`. `o.cfg.Catalog` est lu à une quinzaine d'endroits dans `daemon.go`, `sync.go`, `prepare.go`, `conflicts.go` : tous passent au catalogue en usage (`o.cat`), lu sous `o.mu`.
- `internal/client/daemon/sync.go` -- `Clock`, `Status`/`StatusResult`, `Tick` (garder tel quel : la récupération du catalogue est une opération à part).
- `internal/client/state/state.go` -- `State`, `Load` (DisallowUnknownFields), `Save`, `WriteFileAtomic` ; champs nouveaux facultatifs, un `state.json` de 2.3 se relit.
- `internal/client/service/service.go` -- `send`, `problemOf`, `metadata` : ajouter `Catalog`.
- `internal/client/servicetest/servicetest.go` -- faux Service : ajouter `SetCatalog` et `GET /v1/catalog` ; `Calls` compte déjà les requêtes.
- `internal/client/localapi/{localapi.go,client.go}` -- table `routes`, `Handler`, `Client` : ajouter `GET /v1/catalog` aux trois endroits.
- `cmd/syncsave/main.go` -- `runDaemon`, `runLoop`, `printStatus` : ajouts localisés.
- `internal/server/api/api.go` -- `Options`, `routes`, table `handlers`, `dispatch` (authentification), `writeProblem`. Ne pas changer l'interface `Store` (le faux `memoryStore` de `limit_test.go` resterait à compléter) : le catalogue passe par un champ facultatif `Options.Catalogs`.
- `internal/server/store/` -- `Store` (`pool`, `now`), migrations `0001` à `0004` à ne pas toucher ; `export_test.go` a `SetClock`.
- `cmd/syncsave-server/main.go` -- `admin`, `adminEnroll` (modèle de la nouvelle commande), `serve` (passer `Catalogs: st`), `usage`, `adminUsage`.
- `internal/e2e/e2e_test.go` -- `startService` (ajouter `Catalogs: st`), `newDaemonClock`, `fakeClock` ; `internal/synthtest` -- `SwitchSave`, `Env`.
- `internal/contracttest` -- `CheckOpenAPI` compare déjà routes et contrats.
- `.github/workflows/ci.yml` -- ligne `go test` du job `windows` : y ajouter `./cmd/catalog-tool/...`.

## Tasks & Acceptance

**Execution:**
- [ ] `catalog/keys.json`, `catalog/catalog.go` -- fichier des clés publiques de confiance (liste vide) et `TrustedKeys()` -- AD-09, sans clé de production.
- [ ] `internal/core/adapters/adapters.go` (+ tests) -- règles INV-2 étendues, `ReadHeader`, `SupportsDaemon`, `KeepsKeysOf` -- INV-2, E03-REQ-10, E03-REQ-11.
- [ ] `internal/core/catalogsign/catalogsign.go` (+ tests) -- enveloppe, `KeyID`, `KeySet`, `ParseKeys`, `EmbeddedKeys`, `Sign`, `Open`, `Check`, codes -- E03-REQ-03, E03-REQ-08.
- [ ] `internal/catalogtest/catalogtest.go` -- aides de test : paire en mémoire, catalogue v2 avec `sample-fork`, signature, altération -- tests seulement.
- [ ] `contracts/contracts.go` -- paquet `contracts` qui embarque `catalog/adapter.schema.json` pour `catalog-tool` -- E03-REQ-04.
- [ ] `cmd/catalog-tool/main.go` (+ `main_test.go`) -- `keygen`, `sign`, `verify` -- E03-REQ-01 à E03-REQ-04.
- [ ] `internal/server/store/migrations/0006_catalog.sql`, `internal/server/store/catalog.go` (+ `catalog_test.go`) -- `PublishCatalog`, `LatestCatalog` -- E03-REQ-05.
- [ ] `internal/server/catalog/catalog.go` (+ test avec faux store) -- `Publish` : `catalogsign.Check` puis store, refus RFC 9457 -- E03-REQ-05, E03-REQ-06, INV-2.
- [ ] `internal/protocol/protocol.go` -- codes `catalog_not_found`, `catalog_not_newer` (ajout en fin de bloc).
- [ ] `internal/server/api/{api.go,catalog.go}` (+ `catalog_test.go`) -- `Options.Catalogs`, route `GET /v1/catalog` (ETag, 304, 404) -- E03-REQ-05.
- [ ] `cmd/syncsave-server/main.go` (+ tests) -- `admin publish-catalog --file <chemin|->`, `Catalogs: st` dans `serve`, test qu'aucun code du Service ne lit de clé privée -- E03-REQ-05, E03-REQ-06.
- [ ] `contracts/openapi/syncsave-v1.yaml` -- `GET /v1/catalog`, schéma `SignedCatalog`, codes.
- [ ] `contracts/catalog/signed-catalog.md` -- enveloppe, message signé, `key_id`, emplacement des clés, rotation, codes, publication, règles du Démon (français).
- [ ] `internal/client/state/state.go` (+ test) -- `DetectionCatalogs`, `Catalog *CatalogState`.
- [ ] `internal/client/service/service.go` (+ test) -- `Catalog(ctx, ifNoneMatch)`.
- [ ] `internal/client/servicetest/servicetest.go` -- `SetCatalog`, `GET /v1/catalog`.
- [ ] `internal/client/daemon/{daemon.go,catalog.go}` (+ `catalog_test.go`) -- catalogue en usage, `CheckCatalog`, `CatalogTick`, `Catalog`, `StatusResult.Catalog`, `DetectionCatalogs` -- E03-REQ-07 à E03-REQ-18.
- [ ] `internal/client/localapi/*`, `contracts/localapi/localapi-v1.yaml` (+ test) -- `GET /v1/catalog`, `catalog` dans `StatusResult` -- E03-REQ-16, E03-REQ-17.
- [ ] `cmd/syncsave/main.go` (+ test) -- `runLoop` appelle `CatalogTick` au démarrage puis à chaque tour ; `printStatus` affiche version, origine et émulateurs nouveaux -- E03-REQ-07, E03-REQ-16.
- [ ] `internal/e2e/catalog_test.go` -- Verify du ticket avec le vrai Service -- E03-REQ-05 à E03-REQ-17.
- [ ] `.github/workflows/ci.yml` -- `./cmd/catalog-tool/...` dans la ligne `go test` du job `windows`.

**Acceptance Criteria:**
- E03-REQ-05: WHEN un Appareil enrôlé appelle `GET /v1/catalog` après une publication acceptée, the Service shall répondre 200 avec les octets exacts de l'enveloppe publiée et l'en-tête `ETag` de sa version, et 304 quand `If-None-Match` porte cette version.
- E03-REQ-06: WHEN `admin publish-catalog` refuse une enveloppe, the Service shall écrire un problème RFC 9457 avec un `code` stable, sortir en code 1 et ne rien garder.
- E03-REQ-13: WHEN le Démon accepte un catalogue, the Daemon shall relancer la détection et la liaison dans le même processus, sans redémarrer ni changer de binaire.
- E03-REQ-16: WHEN `syncsave status` s'exécute, the CLI shall afficher la version du catalogue en usage et son origine.
- E03-REQ-17: WHEN un catalogue accepté fait trouver un émulateur que la détection faite avec le catalogue précédent ne trouvait pas, the Daemon shall le nommer dans `new_emulators` de `GET /v1/catalog` jusqu'au catalogue accepté suivant.
- Verify du ticket: WHEN le test e2e tourne dans la CI, the test shall générer sa paire, publier un catalogue qui ajoute `sample-fork` au vrai Service, voir un Démon déjà ouvert le trouver sans redémarrer, puis refuser une enveloppe à la signature fausse servie par ce Service.
- Contrats: WHEN les tests tournent, each route du Service et de l'API locale shall figurer dans son fichier OpenAPI.

## Implementation Notes

- Construit le 2026-12-08 dans l'ordre du plan, sans commit. Vérifié ici : `gofmt -l .` vide, `go vet ./...` et `GOOS=windows go vet ./...` propres, `go mod tidy -diff` et `go mod verify` sans écart, `CGO_ENABLED=0 go build ./...` et les quatre compilations croisées réussies. `docker compose config` n'a pas tourné : Docker est absent de ce poste. Aucun test n'a tourné ici (règle ASR) : ils tournent dans la CI.
- Migration : seule `0006_catalog.sql` est ajoutée. `TestEmbeddedMigrations` exige des versions contiguës depuis 0001 : sans la `0005` de la story 7.1, ce test échoue dans la CI jusqu'à la fusion de 7.1. Le migrateur applique chaque version absente, quel que soit l'ordre : une base qui a reçu 0006 recevra 0005 plus tard.
- Codes d'issue de `last_check` (`accepted`, `refused`, `ignored`, `none_published`, `unreachable`, `service_error`) rangés dans le paquet `state`, réutilisés par le Démon et l'API locale.
- Un Service injoignable ou en erreur est une issue enregistrée dans `last_check`, pas une erreur rendue : la boucle ne journalise pas chaque heure. Seules les erreurs locales (écriture du fichier gardé, état) remontent `[HYPOTHÈSE]`.
- Un 404 sans corps de problème (Service plus ancien que la story) vaut `none_published` `[HYPOTHÈSE]`.
- Le Démon contrôle `KeepsKeysOf` contre le catalogue en usage et aussi contre l'embarqué, pour qu'une suite de catalogues ne dérive pas des clés de l'embarqué `[HYPOTHÈSE]`.
- `catalog_version` au-delà de 2^31−1 est refusé par la publication (`invalid_catalog`), la colonne étant `integer` `[HYPOTHÈSE]`.
- `catalog-tool` reçoit un ajout à la ligne `go test` du job Windows de la CI.
- Vérification de l'orchestrateur (step-03) : diff relu en entier, commandes de Verification relancées et toutes vertes. Audit de la matrice : chaque ligne a au moins un test qui vérifie son résultat attendu (keygen : `TestKeygen*` ; signature et contrôle : `TestSignThenVerify`, `TestVerifyRefuses*`, `TestOpenRefusals` ; publication : `TestAdminPublishCatalog`, `TestPublish`, `TestPublishCatalog`, `TestAPICatalog` ; rythme : `TestCatalogFetchedAtStartThenEvery24Hours`, `TestCatalogRetriedAfterAFailure`, `TestCatalogNotFetchedBeforeEnrolment` ; signature fausse, version, format, retour en arrière, application, gardé, mesure : les tests du Démon de `catalog_test.go` ; INV-2 : `TestParseRejectsDeniedTargets` et les refus de l'outil, du Service et du Démon ; sans clé de production : `TestNoProductionKeyRefusesRemoteCatalogues` ; clés stables : `TestCatalogChangingKeysIsRefused`, `TestKeepsKeysOf`). Ils n'ont pas pu tourner ici (règle ASR, consigne de l'orchestrateur) : leur passage se juge dans la CI après la fusion.

## Plan Change Log

- 2026-12-09, revue de suivi indépendante : `KeepsKeysOf` garde aussi l'ordre relatif des Adaptateurs (les nouveaux après) et leur `profile_pattern`, sous le code `catalog_changes_keys` ; `Adapter.validate` juge le chemin racine + `save_layout` avec les jokers sondés, et `detect` rejuge les noms réels ; le Démon mesure le rythme du catalogue sur `Config.CatalogClock` (`CLOCK_BOOTTIME` sous Linux `[DÉCISION DÉLÉGUÉE]`) et interroge le Service hors de `o.mu` ; `GET /v1/catalog` lit la seule version pour un 304 (`LatestCatalogVersion`) ; republier une enveloppe dépassée répond `catalog_not_newer` ; `catalog-tool keygen` pose sous Windows une DACL protégée pour l'utilisateur courant.

## Review Triage Log

Revue `quick` sur 7709073, 8 constats :

1. `medium`, hors story : `TestEmbeddedMigrations` et `TestMigrateConcurrentlyFromScratch` exigent des versions contiguës ; la `0005` appartient à la 7.1. Traitement : fusionner la 7.1 avant la 3.1.
2. `low`, corrigé : `keygen` juge aussi le dossier résolu par `filepath.EvalSymlinks` (liens et jonctions) ; sous-test « symbolic link » ajouté.
3. `low`, rejeté, risque résiduel : la garde des clés stables se contourne si un Adaptateur est retiré puis remis avec d'autres clés, ou après une rotation ; le fermer demande un nouvel état.
4. `low`, rejeté, risque résiduel : `catalog-tool` et `publish-catalog` ne contrôlent pas `KeepsKeysOf` contre l'embarqué ; un catalogue refusé par tous les Démons se rattrape par une version plus haute.
5. `low`, corrigé : `TestCommandsGoThroughTheRunningDaemon` attend un `GET /v1/catalog` de la boucle du démon.
6. `low`, corrigé : le commentaire de `bind` et le contrat disent que `detection_catalogs` porte la version en usage à la dernière détection.
7. `low`, rejeté : un corps de plus de 8 Mio classé `unreachable` ne peut pas venir du Service, qui refuse une telle enveloppe à la publication.
8. `low`, corrigé : « stored catalogue not newer » passe de Info à Debug.

### Revue de suivi indépendante (Opus, xhigh)

Revue sur f9bab81, 8 constats, 8 corrigés :

1. `medium`, corrigé : INV-2 se contournait par la jonction racine / `save_layout` (racine `{APPDATA}/eden/nand` et `save_layout` `system/save/…`) et par les jokers (`profile_pattern` qui accepte `system` sous `nand/`). `Adapter.validate` refuse désormais tout chemin « fin de racine + `save_layout` » refusé par `scope.Denied`, `{profile}` et `{title_id}` remplacés par des noms neutres puis par chaque nom de dossier refusé que leur motif accepte, casse ignorée (`validateReach`). Filet à l'exécution dans `detect.scanEmulator` : tout dossier de profil, de jeu, de sauvegarde ou parent dont « fin de racine (ou nom du dossier lié à la main) + chemin réel » est refusé est écarté, avec un journal qui nomme l'Adaptateur et le nombre de dossiers, jamais un chemin. Tests : cas ajoutés à `TestParseRejectsDeniedTargets` et à `TestDeniedTargetIsRefusedByTheDaemon` ; `TestDetectSkipsFoldersOfTheDenyList`.
2. `low`, corrigé : republier une enveloppe plus ancienne répondait « already published » avec le code 0. `PublishCatalog` ne répond « déjà publiée » que pour la plus haute, sinon `*CatalogNotNewerError` (`ErrCatalogNotNewer`) ; le détail du problème `catalog_not_newer` dit de signer le contenu de nouveau au-dessus de la plus haute version. Tests : `TestRepublishOlderCatalogIsRefused` (store), cas ajoutés à `TestPublish` et à `TestAdminPublishCatalog`.
3. `low`, corrigé : le mode 0600 de la clé privée n'avait pas d'effet sous Windows. `keyfile_windows.go` crée le fichier avec une DACL protégée, une seule entrée pour l'utilisateur courant, propriétaire ; en cas d'échec rien n'est créé, et une écriture ratée supprime le fichier. Tests Windows : `TestKeygenRestrictsTheKeyToTheCurrentUserOnWindows` (relit la DACL), `TestKeygenWritesNothingWithoutTheAccessList`. Aide et contrat mis à jour.
4. `low`, corrigé : garde de la matrice E03-REQ-07 (« horloge murale reculée d'un an »). `TestCatalogReadsNoWallClock` échoue si `internal/client/daemon/catalog.go` contient `time.Now` ou `time.Since`, ou appelle `time.Now`, `time.Since` ou `time.Until` sous un autre nom de paquet.
5. `low`, corrigé : un 304 lisait l'enveloppe entière en base. `GET /v1/catalog` lit d'abord la seule version (`LatestCatalogVersion`), et l'enveloppe seulement pour un 200, sous son propre `ETag`. Tests : `TestAPICatalog` compte les lectures d'enveloppe pendant les 304 ; `TestPublishCatalog` vérifie `LatestCatalogVersion`.
6. `medium`, plausible, corrigé : un catalogue reçu pouvait couper la synchro de Liaisons existantes, en changeant l'ordre des Adaptateurs (famille de référence, E02-REQ-32) ou un `profile_pattern` (choix du profil). `KeepsKeysOf` exige l'ordre relatif des Adaptateurs de `prev`, les nouveaux après eux, et un `profile_pattern` inchangé ; le refus garde le code `catalog_changes_keys`, documenté dans le contrat (pas de code nouveau, donc rien à ajouter à l'OpenAPI). Tests : cas ajoutés à `TestKeepsKeysOf` et à `TestCatalogChangingKeysIsRefused`.
7. `low`, corrigé : `o.mu` restait tenu pendant la requête du catalogue, jusqu'à 30 s qui retardaient un `prepare` du lanceur. `beginCatalogCheck` relève le client (adresse, jeton) et la version sous verrou, la requête part sans verrou, puis `endCatalogCheck` reprend le verrou, relit l'état, juge contre le catalogue en usage à ce moment et applique. Test : `TestSlowCatalogueDoesNotDelayOperations`, avec `servicetest.HoldNextCatalog` (faux Service qui bloque sur un canal, sans attente réelle) et `daemon.Unlocked`.
8. `low`, corrigé `[DÉCISION DÉLÉGUÉE]` : le rythme sous veille Linux. Sous Linux, les 24 h et le nouvel essai d'1 h se mesurent sur `CLOCK_BOOTTIME` (`catalogclock_linux.go`), monotone, qui compte la veille et respecte INV-16 ; repli sur l'horloge monotone du processus si `ClockGettime` échoue, et lecture qui ne recule jamais ; ailleurs, l'horloge monotone du processus (`catalogclock_other.go`). L'horloge est propre au catalogue (`Config.CatalogClock`), injectable ; `processClock` reste celle des autres délais. Tests : `TestCatalogRhythmUsesTheCatalogClock` (l'horloge injectée gouverne le rythme, `Config.Clock` non), `TestBootClockCountsTheTimeAsleep`, `TestBootClockFallsBackWhenUnavailable`, `TestCatalogClockReadsBootTimeOnLinux`.

## Design Notes

**Contraintes d'exécution (impératives).** La racine du projet est le worktree `C:\Users\AlexandreSarrazin\Documents\syncsave\.claude\worktrees\agent-ae9121d29f8e70623` (branche `worktree-agent-ae9121d29f8e70623`) : y écrire chaque fichier par un chemin absolu, ne jamais rien écrire dans `C:\Users\AlexandreSarrazin\Documents\syncsave` hors de ce worktree, ne pas changer de branche. Une règle ASR de l'informatique bloque tout exécutable fraîchement compilé sur ce PC : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner (pas de WASM, pas de copie de binaires, pas de réglage Defender, pas d'autre interpréteur). Seules les commandes de Verification tournent ici ; les tests tournent dans la CI GitHub : les écrire complets et les relire avec soin, sans attente réelle (horloge simulée). Toute édition contenant des `\` (chemins Windows, JSON, regex) passe par l'outil Edit ou Write, jamais par un heredoc du shell. Ne pas commiter. Ordre de travail, l'arbre restant compilable : Cœur (`catalog`, `adapters`, `catalogsign`, `catalogtest`, `contracts`) → `catalog-tool` → Service (migration, store, `server/catalog`, api, `syncsave-server`, OpenAPI) → client (`state`, `service`, `servicetest`) → Démon → API locale, CLI, contrat local → e2e, CI, `contracts/catalog/signed-catalog.md`. Budget : environ 70 minutes. Si le temps manque, livrer dans cet ordre en gardant l'arbre vérifié, et dire ce qui manque.

**Clés de confiance** (`catalog/keys.json`, embarqué par `//go:embed keys.json`) : `{"format": "syncsave-catalog-keys-v1", "keys": [{"key_id": "<16 hex>", "public_key": "<base64 std, 32 octets>", "note": "<texte libre>"}]}`, liste vide aujourd'hui. `key_id` = 16 premiers caractères hex minuscules du SHA-256 de la clé publique brute. `ParseKeys` refuse un champ inconnu, un `key_id` qui ne correspond pas à sa clé, une clé de mauvaise taille, un doublon. Plusieurs clés coexistent (rotation) ; retirer une clé révoque ses catalogues. Service et Démon lisent les mêmes clés `[HYPOTHÈSE du ticket]`.

**Enveloppe** (`internal/core/catalogsign`, `EnvelopeFormat = "syncsave-signed-catalog-v1"`, `MaxEnvelopeBytes = 8 << 20`) : `{"format", "key_id", "catalog": "<base64 std des octets JSON du catalogue>", "signature": "<base64 std, 64 octets>"}`. Message signé = `"syncsave-signed-catalog-v1\n"` suivi des octets du catalogue (séparation de domaine avec la clé des binaires, AD-24). Le base64 garde les octets exacts : aucune forme canonique à recalculer. `Sign(catalogJSON, priv) ([]byte, error)` → JSON indenté + `\n`. `Open(env, keys) (Opened{KeyID, Catalog []byte}, error)` : taille, JSON strict (un seul objet, aucun champ inconnu), `format`, base64 strict, clé connue, `ed25519.Verify` ; rien du catalogue n'est lu avant. `Check(env, keys, daemonVersion) (*Checked{KeyID, Raw, Catalog *adapters.Catalog}, error)` : `Open`, puis `adapters.ReadHeader` (`format_version` ≠ `adapters.FormatVersion` → refus), puis `SupportsDaemon` si `daemonVersion != ""`, puis `adapters.Parse`. Erreur `*catalogsign.Error{Code, Detail}` et `CodeOf(err)`. Codes : `invalid_envelope`, `no_trusted_key` (jeu vide), `untrusted_key`, `invalid_signature`, `unsupported_catalog_format`, `daemon_too_old`, `invalid_catalog`. `KeySet` : `NewKeySet(pubs ...ed25519.PublicKey)`, `Len()`, `EmbeddedKeys()`.

**Règles du catalogue** (`adapters`) : `validateRoots` refuse un gabarit dont la partie après `{VAR}` est refusée par `scope.Denied` ; `validateLayout` refuse un `save_layout` qui, `{profile}` et `{title_id}` remplacés par `p` et `t`, est refusé par `scope.Denied` (couvre `nand/system` partout, plus seulement en tête) ; chaque motif de `save_patterns` refusé par `scope.Denied` est refusé. `ReadHeader(data) (Header{FormatVersion, CatalogVersion int; MinDaemonVersion string}, error)` lit ces trois champs sans juger le reste. `SupportsDaemon(min, daemon string) bool` compare MAJOR.MINOR.PATCH, suffixe `-…`/`+…` du Démon ignoré (`0.1.0-dev` lit un catalogue qui exige `0.1.0`) ; version illisible → false `[HYPOTHÈSE]`. `(c *Catalog) KeepsKeysOf(prev *Catalog) error` : pour chaque Adaptateur de `prev` encore présent, `system`, `format_family`, `key_family`, `slot`, `translation_strategy` égaux, et `SaveFamily` inchangée pour chaque famille de `prev` ; un Adaptateur retiré est permis `[HYPOTHÈSE]`.

**`catalog-tool`** (`run(args, stdin, stdout, stderr) int`, testable, anglais, sans chemin dans les messages d'erreur autre que celui donné) :
- `keygen --out FILE` : chemin rendu absolu ; refus (code 1) si `FILE` existe, si son dossier n'existe pas, ou si ce dossier ou un parent contient une entrée `.git` (dossier ou fichier, donc tout dépôt ou worktree Git) `[HYPOTHÈSE : tout dépôt Git, pas seulement SyncSave]`. Écrit la clé privée en PKCS#8 PEM (`O_CREATE|O_EXCL`, 0600), puis affiche la clé publique, le `key_id` et l'entrée JSON à ajouter à `catalog/keys.json`.
- `sign --key FILE --in CATALOG --out OUT|-` : valide le catalogue (schéma embarqué puis `adapters.Parse`), refuse un catalogue invalide sans rien écrire, écrit l'enveloppe (temporaire + renommage).
- `verify --in FILE [--public-key BASE64]` : clés embarquées par défaut, `--public-key` les remplace (contrôle avant l'ajout de la clé au dépôt, et tests) ; `catalogsign.Open`, puis schéma (`schema_violation`), puis `catalogsign.Check(env, keys, "")`. Succès : version, format, `key_id`, nombre d'Adaptateurs, code 0 ; refus : `catalog-tool verify: <code>: <détail>`, code 1.
- Publication : par `syncsave-server admin publish-catalog`, pas par l'outil `[HYPOTHÈSE du ticket ; AD-19]`.

**Service.** `0006_catalog.sql` : `catalogs(catalog_version integer PRIMARY KEY CHECK (catalog_version >= 1), key_id text NOT NULL, envelope bytea NOT NULL, published_at timestamptz NOT NULL)`. `Store.PublishCatalog(ctx, CatalogRecord{Version, KeyID, Envelope}) (stored bool, err)` : une transaction sous `pg_advisory_xact_lock` (constante dédiée) ; même version et mêmes octets → `false, nil` ; version ≤ la plus haute → `ErrCatalogNotNewer` ; sinon insertion, `published_at` = `s.now()` en UTC. `LatestCatalog(ctx)` → la plus haute, `ErrNoCatalog` sinon. `internal/server/catalog.Publish(ctx, st, keys, env) (Published{Version, KeyID, Stored}, error)` : `catalogsign.Check(env, keys, "")` puis `PublishCatalog` ; refus = `*catalog.Refusal{Status, Code, Detail}` avec `Problem() protocol.Problem` : 400 `invalid_envelope`, 422 pour `no_trusted_key`, `untrusted_key`, `invalid_signature`, `unsupported_catalog_format`, `invalid_catalog`, 409 `catalog_not_newer`. `admin publish-catalog --file F|-` : lit au plus `MaxEnvelopeBytes`, migre, publie avec les clés d'une variable de paquet `catalogKeys = catalogsign.EmbeddedKeys` (remplacée par les tests) ; succès : `catalog_version`, `key_id` et « published » ou « already published » sur la sortie standard ; refus : le problème en JSON sur une ligne de la sortie d'erreur, code 1. `GET /v1/catalog` (Appareil authentifié par `dispatch`, donc 503 `sync_disabled` sans blobs comme les autres routes) : `Options.Catalogs` nil ou `ErrNoCatalog` → 404 `catalog_not_found` ; sinon `ETag: "<version>"`, `If-None-Match` égal (liste séparée par des virgules, ou `*`) → 304 ; sinon 200 `application/json`, `Cache-Control: no-store`, corps = octets publiés.

**Démon.** `Config` + `TrustedKeys *catalogsign.KeySet` (nil → clés embarquées ; vide → tout refusé), `DaemonVersion string` (vide → `buildinfo.Version`), `CatalogEvery time.Duration` (0 → 24 h). `Ops` + `cat`, `embedded *adapters.Catalog`, `origin` (`embedded`|`received`), `catChecked bool`, `catLast time.Duration`, `catFailed bool`. `New` : `embedded` = `cfg.Catalog` ou `adapters.Embedded()` ; lit `<état>/catalog.signed.json` s'il existe, `catalogsign.Check` ; valide et de version > embarqué → en usage, `received` ; invalide → `Logger.Warn("stored catalogue discarded", "code", …)`, embarqué. Fichier gardé à part de `state.json` et revérifié à chaque ouverture `[HYPOTHÈSE]`.
- `CheckCatalog(ctx) (CatalogResult, error)` sous `o.mu` : non enrôlé → aucune requête, `catChecked` reste faux. Sinon `catChecked, catLast = true, now`, `service.Client.Catalog(ctx, "\"<version en usage>\"")` : transport, 5xx ou autre erreur du Service → `last_check{outcome: unreachable|service_error, code}`, `catFailed = true` ; 404 → `none_published` ; 304 → `ignored`/`catalog_not_newer`. Corps : `Check(raw, keys, version)` → refus (`refused`, code, journal Warn avec code et version lue si possible) ; version ≤ en usage → `ignored`/`catalog_not_newer` ; `KeepsKeysOf(en usage)` échoue → `refused`/`catalog_changes_keys`. Accepté : `state.WriteFileAtomic` du fichier gardé (échec → erreur rendue, catalogue courant gardé) ; détection avec l'ancien catalogue (ensemble A), bascule `o.cat`, `detectRecovered` + `bind` (détection et Liaisons, sans question), ensemble B ; `st.Catalog.NewEmulators` = B \ A avec la version, remplacés à chaque acceptation `[HYPOTHÈSE]` ; `last_check{accepted, catalog_version}` ; journal Info par émulateur nouveau (identifiant, jamais de chemin). Toute issue est enregistrée dans `state.json`, sans date.
- `CatalogTick(ctx) error` : requête si jamais faite dans ce processus, ou si `now − catLast ≥ CatalogEvery` (1 h après un échec `[HYPOTHÈSE]`) ; sinon rien. Aucune autre horloge que `cfg.CatalogClock` (revue de suivi : `CLOCK_BOOTTIME` sous Linux `[DÉCISION DÉLÉGUÉE]`, horloge monotone du processus ailleurs ; requête au Service hors de `o.mu`).
- `Catalog(ctx) (CatalogResult, error)` (dans `Executor`) : `CatalogResult{version, origin, embedded_version, new_emulators: [{adapter, display_name, catalog_version}], last_check: {outcome, code?, catalog_version?}|absent}` ; `StatusResult.Catalog` porte le même objet.
- `bind` : `st.DetectionCatalogs[id] = o.cat.CatalogVersion` à côté de `st.Detections[id]` (OKR-6, E03-REQ-18).
- État : `State.DetectionCatalogs map[string]int` (`detection_catalogs`), `State.Catalog *CatalogState` (`catalog`) avec `LastCheck *CatalogCheck` (`last_check` : `outcome`, `code`, `catalog_version`) et `NewEmulators []NewEmulator` (`new_emulators` : `adapter`, `catalog_version`), tous `omitempty`.
- API locale : `GET /v1/catalog` → `CatalogResult` ; contrat local : route, schémas `CatalogResult`, `NewEmulator`, `CatalogCheck`, propriété `catalog` de `StatusResult`.
- CLI : `runLoop` appelle `ops.CatalogTick` après le rattrapage, puis après chaque `ops.Tick` (journal sans chemin si erreur) ; `printStatus` ajoute « Catalogue version N (embedded|received). » et, s'il y en a, « New: <nom> is now supported. ».

**Aides de test** (`internal/catalogtest`, paquet non test comme `synthtest`) : `NewKey(t) (ed25519.PublicKey, ed25519.PrivateKey)` en mémoire ; `Catalog(t, version int, edits ...func(map[string]any)) []byte` (embarqué décodé, `catalog_version` posé) ; `AddSampleFork(m)` (copie d'`eden` : id `sample-fork`, nom `Sample Fork`, racine Windows `{APPDATA}/sample-fork`, processus `sample-fork.exe`) ; `Sign(t, catalog, priv) []byte` ; `Tamper(env) []byte` (un bit de la signature changé, enveloppe toujours bien formée) ; `SampleFork = "sample-fork"`. Fixture : `synthtest.SwitchSave(t, appdata, "sample-fork", synthtest.ProfileA, synthtest.TitleA, …)`.

**Tests à écrire** (noms indicatifs) : `adapters` — `TestParseRejectsDeniedTargets` (racine `…/keys`, `save_layout` `x/nand/system/{profile}/{title_id}`, motif `keys/**`, `**/*.nsp`), `TestReadHeader`, `TestSupportsDaemon`, `TestKeepsKeysOf`, l'embarqué valide toujours. `catalogsign` — aller-retour, octet modifié, clé inconnue, jeu vide, format d'enveloppe, base64 non strict, champ inconnu, `format_version` 1, `daemon_too_old`, INV-2, `TestEmbeddedKeysParse`, `ParseKeys` refuse `key_id` faux. `catalog-tool` — `TestKeygenWritesKeyAndPrintsPublicKey`, `TestKeygenRefusesARepositoryPath`, `TestKeygenRefusesAnExistingFile`, `TestSignThenVerify`, `TestVerifyRefusesAModifiedByte`, `TestVerifyRefusesOutOfSchema`, `TestVerifyRefusesDeniedTargets`, `TestSignRefusesAnInvalidCatalogue`. Store — `TestPublishCatalog` (stocké, rejoué identique, non plus récent, plus haut servi). `server/catalog` — refus et codes avec faux store. API — `TestAPICatalog` (404 avant, 200 octets exacts, ETag, 304, 401 sans jeton). `syncsave-server` — `TestAdminPublishCatalog` (bon → servi ; mal signé → problème `invalid_signature`, code 1), `TestServiceReadsNoPrivateKey` (aucun fichier Go non test de `internal/server/` et `cmd/syncsave-server/` ne contient `ed25519.PrivateKey`, `ParsePKCS8PrivateKey` ni `PRIVATE KEY`). Démon (`servicetest`, horloge simulée) — `TestCatalogFetchedAtStartThenEvery24Hours`, `TestCatalogRetriedAfterAFailure`, `TestCatalogNotFetchedBeforeEnrolment`, `TestBadSignatureKeepsTheCatalogue`, `TestCatalogNeedingANewerDaemonIsRefused`, `TestUnknownCatalogFormatIsRefused`, `TestOlderOrEqualCatalogIsIgnored` (dont rejeu), `TestAcceptedCatalogFindsANewEmulator`, `TestStoredCatalogIsUsedOffline`, `TestTamperedStoredCatalogFallsBackToEmbedded`, `TestDetectionRecordsTheCatalogVersion`, `TestNoProductionKeyRefusesRemoteCatalogues`, `TestCatalogChangingKeysIsRefused`, `TestDeniedTargetIsRefusedByTheDaemon`, `TestBindingsSurviveACatalogue` (bases intactes après acceptation et refus). `state` — relecture d'un `state.json` sans les champs nouveaux. `service` — `TestCatalogNotModified`. API locale — route, aller-retour avec faux Démon. CLI — `TestStatusShowsTheCatalogue`. e2e — `TestE2ESignedCatalogueReachesARunningDaemon`.

## Verification

**Commands:**
- `gofmt -l .` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (types des tests compris)
- `go mod tidy -diff` puis `go mod verify` -- expected: aucun écart ; all modules verified
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave`, `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/syncsave`, `CGO_ENABLED=0 go build -o /dev/null ./cmd/catalog-tool` -- expected: succès
- CI GitHub après la fusion et le push par l'utilisateur (`go test` interdit sur ce PC) : jobs `go`, `windows`, `docker` verts, dont les tests nommés ci-dessus -- expected: aucun `FAIL`.

**Manual checks (if no CLI):**
- Verify manuel du fondateur, hors construction : `catalog-tool keygen --out <hors dépôt>` sur son poste ; ajout de l'entrée affichée à `catalog/keys.json`, commit, nouvelle version des binaires ; `catalog-tool sign` puis `catalog-tool verify` du premier catalogue réel ; `docker exec -i syncsave-server syncsave-server admin publish-catalog --file - < signed.json` ; `syncsave status` montre sa version, origine `received`.

## Auto Run Result

Status: built

Passée à `built` le 2026-12-09, après sa revue de suivi et la CI verte sur `main` (0d74c1a : jobs Go, Windows, Compose et Desktop).

Le statut reste `in-review` jusqu'à une CI verte sur `main` : aucun test n'a pu tourner sur ce PC (règle Defender). Il passe à `built` par `tickets.py mark` après cette CI.

**Changement livré.** Un Démon installé reçoit un catalogue d'Adaptateurs signé (Ed25519) sans nouvelle version du binaire. Il le demande au Service au démarrage, puis toutes les 24 h, sur une horloge qui compte la veille sous Linux et jamais sur l'horloge murale (INV-16). Il refuse :
- une signature fausse ou une clé inconnue ;
- un format inconnu ou un catalogue qui exige un Démon plus récent ;
- une version qui n'est pas plus haute que celle en usage ;
- un catalogue qui change les clés de Liaisons existantes ;
- toute cible refusée par INV-2 (clés, firmware, ROM).

Le catalogue accepté est rangé dans l'état et sert hors ligne ; s'il a été altéré, le Démon revient au catalogue embarqué. Le Service publie le catalogue par `admin publish-catalog` sans détenir de clé privée. `catalog-tool` crée la clé (hors dépôt, droits restreints sous Windows comme sous POSIX), signe et vérifie.

**Revue.**
- Revue `quick` : 8 constats, 4 corrigés, 3 rejetés avec risque résiduel noté, 1 traité par l'ordre de fusion (7.1 avant 3.1).
- Revue de suivi indépendante (Opus, xhigh) : 8 constats, 8 corrigés, dont deux de gravité moyenne (contournement d'INV-2 par la jonction racine / `save_layout`, ordre des Adaptateurs).

**Reste à l'utilisateur.** Créer la vraie clé de signature (`catalog-tool keygen` hors dépôt), ajouter sa clé publique à `catalog/keys.json`, signer et publier le premier catalogue réel (section Verification). D'ici là, le Démon refuse tout catalogue distant (`TestNoProductionKeyRefusesRemoteCatalogues`).
