---
title: 'Les sauvegardes des forks de Ryujinx suivent le joueur malgré l''index imkvdb'
type: feature
ticket: '2'
created: '2026-12-10'
status: in-review
baseline_revision: '366595a3dee49f07ac51d3695d0a6c51e22b0616'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/tickets/story-les-sauvegardes-des-forks-de-ryujinx-suivent-le-joueur-malgre-l-index-imkvdb.md
  - contracts/catalog/adapter.schema.json
  - AGENTS.md
warnings: [oversized]
deferred:
  - summary: >-
      Un fork installé mais inutilisé met chaque jeu Switch du compte en failed/game_not_launched, même joué dans Eden sur l'appareil.
    evidence: |-
      launchNeeded ajoute une Liaison failed pour toute clé de AccountSaves sans Liaison du fork, y compris quand l'index est absent ou vide ; porté par l'hypothèse de l'état failed, à trancher par l'utilisateur.
    location: >-
      internal/client/daemon/ryujinx.go (launchNeeded)
    severity: medium
  - summary: >-
      Un échec d'index sans Liaison du fork ni Sauvegarde du compte n'est visible nulle part.
    evidence: |-
      Emulator.IndexFailure ne remonte que par absentFailure et launchNeeded ; EmulatorResult (scan) ne le porte pas : l'exposer demande un champ de contrat.
    location: >-
      internal/core/detect/ryujinx.go, internal/client/daemon/daemon.go (EmulatorResult)
    severity: low
  - summary: >-
      catalog-tool ne garde pas min_daemon_version pour ryujinx_imkvdb et alt_save_layout, comme il le fait pour game_names.
    evidence: |-
      Un Démon d'avant la 3.2 refuse un tel catalogue comme invalide (stratégie inconnue, champ inconnu) et non comme trop ancien ; la version minimale dépend de la version publiée qui porte la 3.2.
    location: >-
      cmd/catalog-tool/main.go
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E03-REQ-19, E03-REQ-20, E03-REQ-21, E03-REQ-22, E03-REQ-23, E03-REQ-24, E03-REQ-25, E03-REQ-26, E03-REQ-27 ; INV-3, INV-9, INV-14 ; OKR-6

**Problem:** Les forks de Ryujinx rangent chaque sauvegarde dans `bis/user/save/<SaveDataId>/0`, un identifiant propre à l'appareil que seul l'index imkvdb relie au TitleID et au profil ; le Cœur ne sait ni lire cet index ni la seconde disposition d'Eden.

**Approach:** Une stratégie compilée `ryujinx_imkvdb` lit l'index en lecture seule (paquet `internal/core/imkvdb`) et produit des Sauvegardes de la famille `switch-save-fs` ; un champ de catalogue `alt_save_layout` donne à Eden sa seconde disposition, lue par existence. Le Démon signale par l'API locale les jeux du compte sans entrée imkvdb et l'index illisible, sans jamais écrire.

## Boundaries & Constraints

**Always:** INV-3 (jamais d'écrasement d'une version locale non envoyée : la logique existante de `decide`/`propagate` s'applique telle quelle) ; INV-9 (échec visible : cause dans `GET /v1/status`) ; INV-14 (aucun chemin saisi) ; INV-2 (`bis/system`, `system`, `keys` jamais dans une Version : ajouter `bis` + `system` à la liste de refus comme `nand/system`) ; l'index imkvdb n'est ouvert qu'en lecture (`os.ReadFile`), jamais créé, modifié ni supprimé (E03-REQ-21, OQ-18) ; aucun dossier de SaveDataId, de profil ni de disposition n'est créé (AD-08) ; une écriture ne va que dans un `Save.Dir` détecté ; copie avant écriture, écriture atomique et report pendant que l'émulateur tourne inchangés (AD-07) ; données de test synthétiques uniquement (jamais un vrai dossier d'émulateur).

**Never:** réécrire largement `daemon.go`, `sync.go` ou `state.go` (constructions parallèles 7.4 et 4.3) : ajouter des fichiers et des appels d'une ligne ; changer la stratégie `eden_profile_uuid` pour la disposition principale, ni la famille `switch-save-fs` ; créer une entrée imkvdb ; lancer `go test`, `go run` ou un binaire construit (règle Defender du poste, voir AGENTS.md) ; ajouter une migration ; toucher `apps/desktop` ou les fichiers `i18n/` (le bureau garde son texte générique pour une cause inconnue) ; l'identité des jeux (3.3), RetroArch (3.5), les portages (3.4).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E03-REQ-19 | fork à son emplacement par défaut | appareil simulé Windows `{APPDATA}/Ryujinx`, puis Linux `{HOME}/.config/Ryujinx` | émulateur `ryujinx` trouvé, méthode `auto` | — |
| E03-REQ-20 | index à deux jeux | index : (TitleA, profil P) → id 1, (TitleB, P) → id 2 ; dossiers `.../0000000000000001/0`, `.../0000000000000002/0` | deux `Save` de profil P, `Dir` = dossier `0` de leur SaveDataId, clé `switch`/TitleID majuscule/`switch-save-fs`/`account` | entrée d'un autre type, rang, espace ou index ignorée |
| E03-REQ-21, E03-REQ-22 | deux Démons, Version reçue d'Eden | Démon 2 : fork lié avec sauvegarde du jeu, base = Tête ; Démon 1 joue dans Eden | Version écrite dans `<id>/0` ; octets de l'index identiques avant/après ; aucun autre dossier créé | émulateur en marche : écriture reportée, index et `<id>/0` intacts jusqu'à sa fermeture |
| E03-REQ-23 | jeu jamais lancé | Démon 3 : fork détecté, index sans entrée pour un jeu du compte | aucune écriture ; `GET /v1/status` porte pour ce jeu une liaison `ryujinx` état `failed`, cause `game_not_launched` | — |
| E03-REQ-24 | le jeu crée sa sauvegarde | même cas, puis index + dossier ajoutés (fixture) au contenu différent de la Tête ; puis variante au contenu identique | Conflit à deux Versions ; contenu identique : base posée, aucun Conflit | — |
| E03-REQ-25 | index illisible | index tronqué ; puis magie inconnue / taille de clé ≠ 0x40 | liaisons et jeux du compte du fork en `failed`, cause `save_index_unreadable` puis `save_index_unknown_format` ; aucun fichier écrit | index absent = aucune sauvegarde, pas d'échec |
| E03-REQ-26 | Eden et fork, même TitleID | même appareil simulé | une Sauvegarde, deux Liaisons (`eden`, `ryujinx`) | — |
| E03-REQ-27 | seconde disposition d'Eden | dossier `nand/user/save/account/<uuid brut>/<TitleID>/0` seul ; puis disposition principale seule | chaque disposition lue et écrite à sa place ; aucun dossier de l'autre créé ; même profil dans les deux formes = un profil | les deux pour un même jeu : la seconde l'emporte (comme Eden) |
| INV-3 | modification non envoyée | fork modifié depuis sa base ; Tête plus récente reçue | aucune écriture dans `<id>/0` ; la modification part d'abord (Conflit si la Tête a bougé) | — |

</intent-contract>

## Code Map

- `internal/core/adapters/adapters.go` -- `knownStrategies`, `Adapter` (ajouter `AltSaveLayout string \`json:"alt_save_layout,omitempty"\``), `validate`, `validateLayout`, `validateReach`, `validateROMFields`. `KeepsKeysOf` compare déjà la stratégie : rien à y changer.
- `internal/core/scope/scope.go` -- `Denied` : ajouter la paire `bis`/`system` à côté de `nand`/`system`.
- `internal/core/detect/detect.go` -- `Detect` choisit le scan par stratégie ; `scanEmulator` lit `a.SaveLayout` en dur : lui passer la disposition et une fonction de forme canonique du profil ; `Emulator`, `Parent` (TitleID+Name quand le TitleID n'est pas le dernier segment : déjà géré pour `.../{title_id}/0`), `isZeroProfile`, `subdirs`, `isDir`.
- `internal/core/detect/retroarch.go` -- modèle d'un scan par stratégie dans un fichier à part.
- `internal/client/daemon/sync.go` -- `refresh` (l. ~508 : `out.Full`, `out.Saves` = Saves du Joueur), `collect` (l. ~455 : `CauseSaveAbsent` quand `spotOf` échoue), `Status` (l. ~1576), `statusOf` (l. ~1641), constantes `Cause*` (l. ~44).
- `internal/client/daemon/daemon.go` -- `chooseProfile`, `bind` (une Liaison n'existe que pour une Sauvegarde détectée : l'écriture dans un SaveDataId présent en découle), `recoverLeftovers` (utilise `Parents`).
- `internal/client/daemon/retroarch.go` -- `spotOf`, `manifestOf` ; modèle d'un fichier de stratégie côté Démon.
- `internal/client/state/state.go` -- `State` : ajouter un champ en fin de struct.
- `internal/protocol/protocol.go` -- `ChangesResponse{Cursor, Full, Saves []SaveInfo}`.
- `catalog/v0/catalog.json` -- catalogue embarqué ; l'Adaptateur nouveau va en dernier (ordre gardé par `KeepsKeysOf`).
- `contracts/catalog/adapter.schema.json` -- schéma validé contre `catalog.json` par `internal/core/adapters/adapters_test.go`.
- `contracts/localapi/localapi-v1.yaml` -- description du schéma `Cause` (l. ~1892).
- `internal/synthtest/synthtest.go` -- fixtures synthétiques ; tests : `internal/core/detect/detect_test.go`, `internal/client/daemon/{daemon,sync,prepare}_test.go` (`newFixture`, `device2`, `synced`, `snapshot`, `sameTree`, `servicetest.Token2`).

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/imkvdb/imkvdb.go` (nouveau) -- `Parse(data []byte) ([]SaveEntry, error)` en lecture seule, erreurs `ErrTruncated` et `ErrUnknownFormat` (voir Design Notes) ; `IndexPath` constant ; `Profile(high, low)` et `SaveDataDir(id)` -- format tiré du spike.
- [x] `internal/core/imkvdb/imkvdb_test.go` -- deux entrées, filtrage des types, tronqué, magie fausse, tailles ≠ 0x40, octets en trop, nombre d'entrées incohérent, fichier vide.
- [x] `internal/core/scope/scope.go` + test -- refuser `bis/system/...` (casse ignorée).
- [x] `internal/core/adapters/adapters.go` + tests -- stratégie `ryujinx_imkvdb` (`StrategyRyujinxIMKVDB`, placeholder `{save_data_id}`), champ `alt_save_layout` (eden_profile_uuid seulement, mêmes règles que `save_layout`, jugé aussi par `validateReach`), refus croisés (voir Design Notes).
- [x] `contracts/catalog/adapter.schema.json` -- enum, `alt_save_layout`, conditions par stratégie en `allOf` de `if/then` ; garder valides les règles actuelles d'Eden et de RetroArch.
- [x] `catalog/v0/catalog.json` -- `alt_save_layout` d'Eden ; Adaptateur `ryujinx` en dernier.
- [x] `internal/core/detect/detect.go`, `internal/core/detect/ryujinx.go` (nouveau) -- `Emulator.IndexFailure string` ; scan de la seconde disposition d'Eden et fusion ; scan par index.
- [x] `internal/core/detect/ryujinx_test.go` (nouveau) -- REQ-19 (Windows, Linux, flatpak), REQ-20, REQ-25 (absent, tronqué, inconnu), REQ-27 (seconde seule, principale seule, les deux, forme du profil), entrée sans dossier, profil nul ignoré.
- [x] `internal/synthtest/synthtest.go` -- `Imkvdb(entries ...IndexEntry) []byte` (encodeur de test seulement) et `RyujinxSave(t, root, entry, files)` ; `EdenAltSave(...)`.
- [x] `internal/client/state/state.go` -- champ `AccountSaves []protocol.SaveKey \`json:"account_saves,omitempty"\`` en fin de `State`, sans autre changement.
- [x] `internal/client/daemon/ryujinx.go` (nouveau) -- causes, `noteAccountSaves`, `indexFailure`, `launchNeeded` ; appels d'une ligne dans `refresh`, `collect`, `statusOf`, `Status`.
- [x] `internal/client/daemon/ryujinx_test.go` (nouveau) -- REQ-21/22 bout en bout à deux Démons (avec le contrôle « émulateur en marche »), REQ-23, REQ-24 (Conflit et rapprochement), REQ-25, REQ-26, INV-3.
- [x] `contracts/localapi/localapi-v1.yaml` -- ajouter les trois causes à la description de `Cause` (le client de bureau sera régénéré par l'orchestrateur).

**Acceptance Criteria:**
- E03-REQ-21: WHILE le Démon détecte, scanne, synchronise ou écrit, the system shall laisser l'index imkvdb identique octet pour octet.
- E03-REQ-22: WHEN une Version est écrite pour un fork, the system shall l'écrire dans le dossier `0` du SaveDataId lu dans l'index, et nulle part ailleurs.
- E03-REQ-25: IF l'index est illisible, THEN the system shall ne lister aucune Sauvegarde ni aucun dossier parent de ce fork.
- INV-2: WHEN un chemin passe par `bis/system`, the system shall le refuser dans toute Version.
- OKR-6: WHEN le fork est trouvé à un emplacement du catalogue, the system shall l'enregistrer avec la méthode `auto`.

## Implementation Notes

- `internal/core/imkvdb` ne fait que décoder (`Parse`, `SaveEntry.AccountSave`, `Profile`, `Title`, `SaveDataDir`) ; l'encodeur de test est `synthtest.Imkvdb`, avec `AccountEntry`, `RyujinxIndex`, `RyujinxSave`, `EdenAltSave`, `EdenRawProfile` et le profil inventé `RyujinxProfile`.
- Détection : `scanLayouts` (disposition principale puis `alt_save_layout`, fusion), `scanIndex` dans `detect/ryujinx.go` ; les échecs d'index sont les constantes `detect.IndexUnreadable` / `IndexUnknownFormat`, reprises par les causes du Démon. Un index qui n'est pas un fichier régulier est `save_index_unreadable`.
- Démon : appels d'une ligne dans `collect` (`w.fail(absentFailure(...))`), `statusOf` (`absentCause`), `refresh` (`noteAccountSaves`) et `Status` (`launchNeeded`) ; `forkProfile` reprend la règle de `chooseProfile` sans modifier l'état.
- `min_daemon_version` et `catalog_version` du catalogue embarqué ne sont pas changés (le plan n'en dit rien) ; `catalog-tool` ne contrôle pas encore qu'un catalogue portant `ryujinx_imkvdb` ou `alt_save_layout` demande un Démon assez récent, comme il le fait pour `game_names`.
- Vérifié sur le poste : `gofmt`, `go vet` (hôte, windows, linux), `go mod verify`, `go mod tidy -diff`, `go build` et les compilations croisées ; les tests n'ont pas été lancés (règle Defender), ils tournent dans la CI.

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 8 findings — high 0, medium 5, low 3, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` Un Démon mis à jour garde un curseur valide et ne reçoit que des flux partiels : `AccountSaves` ne contient jamais les jeux immobiles du compte (E03-REQ-23) — vérifié dans `run` (`unlisted`) ; correctif : drapeau `AccountSavesListed`, liste complète demandée une fois tant qu'il est faux.
  - `[medium]` `[patch]` `adopt` ne vide pas `AccountSaves` au changement de Joueur — vérifié dans `daemon.go` (`adopt`) ; correctif : remise à zéro de `AccountSaves` et du drapeau.
  - `[medium]` `[patch]` `launchNeeded` ne regarde que `st.Bindings` : après le premier lancement, `Status` dit encore `game_not_launched` jusqu'à la prochaine synchro — vérifié (`Status` ne lie pas) ; correctif : ignorer aussi une clé dont `found` porte une Sauvegarde du fork.
  - `[medium]` `[defer]` Un fork installé mais inutilisé met chaque jeu Switch du compte en `failed`/`game_not_launched`, même joué dans Eden sur l'appareil — réel, mais porté par l'`[HYPOTHÈSE]` de l'état `failed` ; question à l'utilisateur (état non bloquant, ou seulement pour un fork qui a au moins une entrée).
  - `[low]` `[defer]` Un échec d'index sans Liaison du fork ni Sauvegarde du compte n'apparaît nulle part — l'exposer demande un champ de contrat (`EmulatorResult`) ; reporté.
  - `[medium]` `[defer]` Aucune garde de `min_daemon_version` dans `catalog-tool` pour `ryujinx_imkvdb` et `alt_save_layout` (comme `game_names`) : un Démon ancien refuse le catalogue comme invalide, pas comme trop vieux — la version minimale à exiger dépend de la version publiée qui porte la 3.2.
  - `[low]` `[reject]` Client de bureau non régénéré après le changement de `localapi-v1.yaml` — régénération laissée à l'orchestrateur par la consigne de construction, signalée dans le rapport.
  - `[low]` `[patch]` Le Cœur accepte un Adaptateur `ryujinx_imkvdb` dont les motifs refusent les formes produites par `scanIndex` — correctif : sonder `MatchProfile`/`MatchTitle` comme pour RetroArch.

## Design Notes

**Spike OQ-18 (sources lues le 2026-12-10).** Le dépôt de LibHac est hors ligne (404/451) ; le format vient de Switchbrew (IMKV, Filesystem services), d'Atmosphère (`fs_save_data_types.hpp`, `fssystem_directory_savedata_filesystem.cpp`), du code de Ryubing (miroir lavaforge `preserve-emulation/Ryubing` : `UserId.cs`, `AccountManager.cs`, `ApplicationHelper.cs`, `AppDataManager.cs`) et du code d'Eden (`src/common/fs/ryujinx_compat.cpp`, `src/core/file_sys/savedata_factory.cpp`, `src/common/uuid.cpp`). Le code de Lichii n'est pas public `[HYPOTHÈSE : Lichii, dérivé d'Eden, garde la disposition principale ; sa seconde disposition s'ajoutera par le catalogue seul si elle existe]`.
- Index : `<racine>/bis/system/save/8000000000000000/0/imkvdb.arc`, petit-boutiste. En-tête 0xC : `IMKV`, u32 réservé, u32 nombre d'entrées. Entrée : `IMEN`, u32 taille de clé, u32 taille de valeur, clé, valeur ; aucune bourre ; fichier de taille exacte `12 + n×(12+0x40+0x40)` (Eden l'exige aussi).
- Clé `SaveDataAttribute` (0x40) : 0x00 u64 ProgramId ; 0x08 u64 High puis 0x10 u64 Low de l'UserId ; 0x18 u64 StaticSaveDataId ; 0x20 u8 Type (Account = 1) ; 0x21 u8 Rank (Primary = 0) ; 0x22 u16 Index. Valeur (0x40) : 0x00 u64 SaveDataId ; 0x18 u8 SpaceId (User = 1). `State` (0x19) n'est pas filtré : ses valeurs ne sont pas vérifiées.
- Profil Ryujinx : `%016x%016x` de High puis Low, minuscules (profil par défaut `00000000000000010000000000000000`). Dossier : `bis/user/save/%016x/0` (`0` = validé ; à l'ouverture, Ryujinx recopie `0` dans `1`, donc écrire `0`, émulateur fermé, suffit).
- Fork retenu `[HYPOTHÈSE : Ryubing, fork maintenu le plus répandu (ryujinx.app, sources src.ryujinx.app), dossier `Ryujinx` ; un autre fork de même disposition s'ajoute par le catalogue seul]` : racines Windows `{APPDATA}/Ryujinx` ; Linux `{XDG_CONFIG_HOME}/Ryujinx`, `{HOME}/.config/Ryujinx`, `{HOME}/.var/app/io.github.ryubing.Ryujinx/config/Ryujinx` ; processus `Ryujinx.exe`, `Ryujinx`. Le mode portable n'est pas une racine par défaut (lien manuel).
- Seconde disposition d'Eden (« future impl », préférée quand elle existe) : `nand/user/save/account/<uuid.RawString()>/<TitleID & ~0xFF en %016X>/0`. RawString = 16 octets en minuscules dans l'ordre mémoire ; la disposition principale écrit `{U1:016X}{U0:016X}` : c'est le même UUID, octets inversés `[HYPOTHÈSE : déduit de la copie mémoire d'un u128 petit-boutiste]`.

**Adapters.** `ryujinx_imkvdb` : `key_family` = `switch-title-id` ; `save_layout` contient `{save_data_id}` une fois en segment entier, ni `{profile}` ni `{title_id}` ; aucun champ RetroArch ; pas d'`alt_save_layout`. `validateReach` remplace `{save_data_id}` par `0000000000000001`. `alt_save_layout` est refusé hors `eden_profile_uuid`. Catalogue :

```json
{ "id": "ryujinx", "display_name": "Ryujinx (Ryubing)", "system": "switch",
  "format_family": "switch-save-fs", "key_family": "switch-title-id",
  "translation_strategy": "ryujinx_imkvdb", "slot": "account",
  "save_layout": "bis/user/save/{save_data_id}/0",
  "profile_pattern": "^[0-9a-f]{32}$", "title_pattern": "^[0-9A-F]{16}$",
  "save_patterns": ["**"], "stability_seconds": 10, ... }
```
Eden : `"alt_save_layout": "nand/user/save/account/{profile}/{title_id}/0"`.

**Detect.** `scanEmulator(a, layout, canon, ...)` : `canon` donne la forme du profil (identité pour la disposition principale, inversion des 16 octets + majuscules pour `alt_save_layout`). Fusion : profils unis ; pour un même (profil, jeu), la Sauvegarde de la seconde disposition l'emporte ; parents unis. Scan par index : racine refusée → vide ; index absent (`fs.ErrNotExist`) → aucun profil, aucune Sauvegarde ; erreur de lecture ou `ErrTruncated` → `IndexFailure = "save_index_unreadable"` ; `ErrUnknownFormat` → `"save_index_unknown_format"` ; dans les deux cas ni Sauvegarde ni parent. Entrée retenue : Type 1, Rank 0, Index 0, SpaceId 1, StaticSaveDataId 0, profil accepté et non nul, TitleID accepté ; clé (profil, jeu) en double → `save_index_unknown_format`. Profils = profils des entrées retenues ; Sauvegarde seulement si `<id>/0` est un dossier, chemin jugé par `scope.Denied` ; `Parent{ProfileID, TitleID, Name: "0", Dir: <id>}`. L'index est lu, jamais listé ni ouvert en écriture ; taille lue bornée (16 Mio, au-delà `save_index_unreadable`).

**Daemon** (`ryujinx.go`, appels d'une ligne ailleurs) :
- `refresh` : après une réponse reçue, `noteAccountSaves(st, out)` : `out.Full` remplace la liste, sinon union ; clés triées, sans doublon.
- `collect` et `statusOf` : quand `spotOf` échoue, la cause est `indexFailure(found, b.Adapter)` si elle n'est pas vide, sinon `CauseSaveAbsent`.
- `Status` : `launchNeeded(st, found)` ajoute, pour chaque fork détecté (stratégie `ryujinx_imkvdb`) dont le profil est choisi ou qui n'a aucun profil, et pour chaque clé de `AccountSaves` de même système, slot et famille de Sauvegarde (`SaveFamily`), sans Liaison de ce fork pour ce TitleID : une `StatusBinding{Adapter, DisplayName, ProfileID, State: failed, Cause: game_not_launched ou IndexFailure}` dans la Sauvegarde de la clé (créée si absente). Fork aux profils multiples sans choix : rien (le choix de profil est déjà demandé).
- Causes : `CauseGameNotLaunched = "game_not_launched"`, `CauseSaveIndexUnreadable`, `CauseSaveIndexUnknownFormat` `[HYPOTHÈSE : noms des causes et état `failed` pour « lancer le jeu une fois » ; le bureau affiche son texte générique tant qu'il ne les connaît pas]`.
- E03-REQ-24 et INV-3 découlent de `bind`/`decide` existants (Liaison sans base : `engine.Decide` donne Conflit ou rapprochement) : seulement des tests.

**Tests.** Fixtures sous `t.TempDir()` uniquement. Les Démons simulés suivent `prepare_test.go` (`device2`, `servicetest.Token2`) ; le troisième appareil peut utiliser un troisième jeton si `servicetest` en a un, sinon `Token2` sur un état neuf. Octets de l'index comparés par `bytes.Equal` avant/après chaque opération. Le contrôle « émulateur en marche » met `ryujinx.exe` dans `fakeProcs` pendant la synchro : rien n'est écrit, puis l'écriture se fait après la fermeture.

## Verification

Ne jamais lancer `go test`, `go run` ni un binaire construit sur ce poste (règle Defender) : la CI lance les tests après un push.

**Commands:**
- `gofmt -l $(git ls-files '*.go') internal/core/imkvdb internal/core/detect internal/client/daemon` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucune erreur (compile aussi les tests)
- `go mod tidy -diff` -- expected: aucune sortie
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `docker`/client de bureau : non concernés ici ; signaler le changement de `localapi-v1.yaml` (régénération par l'orchestrateur).

## Auto Run Result

Status: in-review

- Résumé : nouvelle stratégie `ryujinx_imkvdb` (lecture seule de l'index imkvdb, paquet `internal/core/imkvdb`), Adaptateur `ryujinx` (Ryubing) en fin de catalogue, seconde disposition d'Eden (`alt_save_layout`, lue par existence, profil brut ramené à la forme principale), `bis/system` sur la liste de refus, causes `game_not_launched`, `save_index_unreadable`, `save_index_unknown_format` portées par `GET /v1/status`, liste des Saves du compte (`AccountSaves`) tenue depuis le flux des changements.
- Fichiers : `internal/core/imkvdb/*` (décodeur), `internal/core/adapters/adapters.go` (stratégie, `alt_save_layout`, sondes de motifs), `internal/core/scope/scope.go` (`bis/system`), `internal/core/detect/{detect,ryujinx}.go` (scans), `internal/client/daemon/ryujinx.go` (+ appels d'une ligne dans `sync.go`, `daemon.go`), `internal/client/state/state.go` (deux champs), `internal/synthtest/*` (fixtures synthétiques, encodeur de test), `catalog/v0/catalog.json`, `contracts/catalog/adapter.schema.json`, `contracts/localapi/localapi-v1.yaml` (description de `Cause`), tests associés.
- Revue (quick) : 8 constats ; 4 corrigés (liste complète une fois après mise à jour, `adopt`, `launchNeeded` après lancement, sondes de motifs), 3 reportés (`deferred`), 1 rejeté (régénération du client de bureau laissée à l'orchestrateur).
- Revue de suivi recommandée : non (aucun `high` corrigé ; 3 `medium` corrigés mais simples et couverts par des tests) — `followup_review_recommended: false`.
- Vérification : `gofmt -l .` vide, `go vet ./...` et `GOOS=windows go vet ./...` OK (compilent les tests), `go mod tidy -diff` vide, `CGO_ENABLED=0 go build ./...` OK. Aucun test lancé sur ce poste (règle Defender) : la CI doit les lancer avant le passage à `built`.
- Risques : tests jamais exécutés (attentes de bout en bout les plus fragiles : `emulator_running` pendant une sync, Conflit de première liaison par `sync`) ; format imkvdb tiré de sources secondaires (LibHac hors ligne) ; client de bureau à régénérer (`npm run generate`).
