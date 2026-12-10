---
title: "Les portages sont trouvés, et toute la liste de départ l'est sur un appareil neuf"
type: feature
ticket: '4'
created: '2026-12-10'
status: in-review
baseline_revision: '36e6b8ed663ec4950a2654faf4f9d1aff55f5b14'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/catalog/adapter.schema.json
  - AGENTS.md
warnings: [oversized]
deferred:
  - summary: >-
      Le catalogue embarqué garde catalog_version 1 alors que son contenu change (portages, racines Linux d'Eden et Lichii).
    evidence: |-
      DetectionCatalogs ne distingue plus le catalogue d'avant la 3.4 ; un catalogue v2 signé depuis l'ancien contenu serait accepté et retirerait les portages (KeepsKeysOf permet de retirer un Adaptateur). Se règle par une politique de version du catalogue embarqué, à décider par l'utilisateur.
    location: >-
      catalog/v0/catalog.json:3
    severity: medium (unverified)
---

<intent-contract>

## Intent

**Traces:** E03-REQ-53, E03-REQ-54, E03-REQ-55, E03-REQ-56, E03-REQ-57 ; INV-1, INV-2, INV-14 ; OKR-5, OKR-6

**Problem:** Le catalogue ne connaît ni Ship of Harkinian, ni 2 Ship 2 Harkinian, ni Zelda64Recomp ; leurs archives d'assets `.otr`/`.o2r` (tirées de la ROM) ne sont pas sur la liste de refus ; Eden et Lichii n'ont aucun emplacement Linux ; aucune recette ne prouve qu'un appareil neuf trouve toute la liste de départ sans chemin saisi.

**Approach:** Une stratégie `port_folder` et une famille de clé `port` : le dossier de sauvegardes d'un portage est une seule Sauvegarde (Version de dossier filtrée par ses motifs), reliée au Jeu fixe que l'Adaptateur déclare (`game_id`, `game_name`), profil `device`, jamais « à confirmer ». Trois Adaptateurs embarqués en fin de liste, emplacements Linux ajoutés à Eden et Lichii, refus de `.otr`/`.o2r` et des exécutables, test de catalogue « Windows et Linux pour chaque Adaptateur », recette de bout en bout sur appareil neuf Windows et Linux.

## Boundaries & Constraints

**Always:** INV-1 : seules les sauvegardes d'un portage entrent dans une Version ; ses réglages (`*.json`, `imgui.ini`, `logs/`, `mods/`) et sa ROM copiée restent hors Version par les motifs de l'Adaptateur. INV-2 : `.otr`, `.o2r` (assets tirés de la ROM), `.exe`, `.dll`, `.appimage` rejoignent la liste de refus du Cœur, donc hors de toute Version, et un Adaptateur dont un motif les vise est refusé par `adapters.Parse`. INV-14 : les trois portages et chaque émulateur de la liste sont trouvés à leurs emplacements par défaut (Windows, Linux natif, Flatpak ; EmuDeck par ses liens), méthode `auto`, et la détection enregistre la version du catalogue (E03-REQ-18). INV-3, INV-4, INV-6 : mécanique existante inchangée (aucune écriture sur une version locale non envoyée, conflit = deux versions, décision sur l'empreinte). Données synthétiques seulement. `CGO_ENABLED=0`, aucune dépendance nouvelle, aucune migration ; code en anglais, documents en français.

**Never:** modifier les Adaptateurs ou le code des stories 3.1, 3.2, 3.3, 3.5, 3.6 au-delà de l'ajout d'emplacements Linux à `eden` et `lichii` (correction d'emplacement par défaut, autorisée) et d'un `case` ou d'une ligne localisés ; réécrire ou réordonner un bloc existant de `catalog.json` ou du schéma (une fusion de la story 6.1, champs `firmwares`/`firmware_roots`, arrive en parallèle : ajouter en fin de liste) ; Switch 2 (OQ-19) ; écran de liaison (E04) ; macOS, Android (E10) ; mesure de durée OKR-5 (E04) ; conversion entre formats (AD-10) ; création d'un dossier de sauvegarde absent (AD-08) ; refus global de `.pak` ou `.json` (des sauvegardes Switch ou Wii peuvent en porter : les motifs des portages suffisent) ; lancer `go test`, `go run` ou un binaire construit ; commiter, pousser, changer de branche.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E03-REQ-53 | portages trouvés | `windows` et `linux` simulés, chaque portage à son emplacement par défaut (Flatpak compris ; EmuDeck : dossier de sauvegardes en lien) | `ship-of-harkinian`, `2-ship-2-harkinian`, `zelda64recomp` trouvés, méthode `auto`, profil `device` | racine absente : rien de trouvé, pas d'erreur ; racine sans dossier de sauvegardes : émulateur trouvé, aucune Sauvegarde |
| E03-REQ-54 | jeu fixe | `Save/file1.sav` (SoH), `saves/file1.sav` (2S2H), `saves/mm.n64.us.1.0.bin` (Zelda64Recomp) | une Sauvegarde par portage, clé `{n64, <game_id>, <famille>, save}`, niveau `internal_id`, nom de l'Adaptateur, statut identifié, jamais retenue | — |
| E03-REQ-55, INV-2 | assets voisins | `oot.otr`, `soh.otr`, `mm.o2r`, `2ship.o2r`, un `.otr` glissé dans `Save/`, `shipofharkinian.json`, `soh.exe`, ROM `mm.n64.us.1.0.z64` à la racine | aucun dans une Version ; un Adaptateur dont un motif vise `*.otr`/`*.o2r` est refusé par `adapters.Parse` | — |
| E03-REQ-56, OKR-6 | appareil neuf | `windows` puis `linux` simulés portant Eden, Lichii, Ryujinx, RetroArch (ROM présente), Dolphin, PCSX2, PPSSPP et les trois portages, sans état local | chaque Adaptateur attendu trouvé `auto` ; `Detections[id] == "auto"` et `DetectionCatalogs[id] == catalog_version` ; chaque Sauvegarde liée et envoyée à la première synchro | aucun choix de profil demandé (`ProfileChoices` vide) |
| E03-REQ-57 | emplacements par système | catalogue embarqué ; puis un Adaptateur sans `linux` (ou sans `windows`) | chaque Adaptateur déclare `windows` et `linux` ; l'aide du test signale l'Adaptateur fautif | — |
| contrôle | catalogue erroné | `port_folder` sans `game_id`, famille `port` hors `port_folder`, `game_id` refusé par `title_pattern`, `game_name` invalide, motif `**` ou sans extension, `{title_id}` dans la disposition, `game_id` changé par un catalogue reçu (`KeepsKeysOf`), `min_daemon_version` trop ancienne | `Parse` refuse ; `KeepsKeysOf` refuse ; `catalog-tool` refuse `feature_needs_newer_daemon` | — |

</intent-contract>

## Code Map

- `internal/core/scope/scope.go` -- `deniedExtensions` : ajouter `.otr`, `.o2r`, `.exe`, `.dll`, `.appimage` (bloc commenté « story 3.4 » en fin de map). `.sav`, `.bin` restent permis.
- `internal/core/adapters/port.go` (nouveau) -- constantes `KeyFamilyPort = "port"`, `StrategyPortFolder = "port_folder"`, `portGameIDPattern`, `(*Adapter).validatePortFields()`, aide de nom pour `Catalog.Name`.
- `internal/core/adapters/adapters.go` -- ajouts localisés seulement : `knownKeyFamilies`/`knownStrategies` (une ligne chacun), champs `GameID`/`GameName` de `Adapter` placés juste après `AltSaveLayout` (pas en fin de struct : la 6.1 y ajoute ses champs), `case StrategyPortFolder: err = validateFolder(a.SaveLayout)` dans le switch de `validate`, appel de `validatePortFields` après `validateDiscFields`, `CanonicalTitle` (`port` en majuscules), `KeepsKeysOf` (refus d'un `game_id` changé), commentaire d'en-tête.
- `internal/core/adapters/disc.go` -- `validateDiscFields` reste ; vérifier qu'il laisse passer `port`. `VersionFile()` rend `""` pour `port_folder` (défaut), rien à changer.
- `internal/core/adapters/names.go` -- `gameIDPatterns[KeyFamilyPort]` ; `Catalog.Name` : `game_names` d'abord, sinon pour `port` le `GameName` du premier Adaptateur `port_folder` de ce `GameID`.
- `internal/core/adapters/features.go` -- deux lignes : stratégie `port_folder`, famille `port`, `0.1.0`.
- `contracts/catalog/adapter.schema.json` -- enums (`port`, `port_folder`), propriétés `game_id`, `game_name`, bloc `if/then` de `port_folder` ajouté après celui de `dolphin_gci`, `game_names.port`. Contrat changé : le signaler.
- `catalog/v0/catalog.json` -- trois Adaptateurs après `ppsspp` ; une clé `linux` (et ses `processes`) ajoutée dans `eden` et `lichii` ; `catalog_version` reste 1.
- `internal/core/detect/detect.go` -- un `case adapters.StrategyPortFolder:` dans `Detect`.
- `internal/core/detect/port.go` (nouveau) -- `scanPortFolder` : réutilise `scanEmulator(a, a.SaveLayout, sameProfile, …)` (sans placeholder, la marche produit une Sauvegarde de titre vide et un Parent `Name` = dernier segment), puis pose `TitleID = Key.TitleID = a.CanonicalTitle(a.GameID)`, `ProfileID = DeviceProfile` sur Sauvegardes et Parents, `Profiles = [device]`, écarte une clé invalide.
- `internal/client/daemon/games.go` -- `evidence` : `port` → `InternalID = s.TitleID` (ajout au `case` de `disc-serial`).
- `cmd/catalog-tool/main.go` -- rien si `CheckFeaturesDaemon` couvre la table ; texte d'usage seulement si nécessaire.
- Modèles de tests : `internal/core/adapters/disc_test.go` (`adapterOf`, `mutate`, `compileSchema`, `TestParseRejectsDiscMistakes`), `internal/core/detect/disc_test.go` (`writeAll`, `envOf`, `detectWith`, cas lien EmuDeck sauté si `os.Symlink` échoue), `internal/client/daemon/disc_test.go`, `internal/e2e/disc_test.go` (`discTree`, `discVersion`, `discDaemon`, `discSync`), `internal/e2e/retroarch_test.go` (`e2eROM`, playlist), `internal/synthtest` (`SwitchSave`, `ProfileA`, `TitleA`, `TitleB`, `AccountEntry`, `Imkvdb`, `RyujinxIndex`, `RyujinxSave`, `RyujinxProfile`), `internal/client/state.Load` (lecture de `Detections`, `DetectionCatalogs`), `cmd/catalog-tool/main_test.go` (`TestFeaturesNeedANewerDaemon`).
- Tests qui figent l'embarqué, à adapter : `retroarch_test.go` `TestEmbeddedRetroArch` (`wantIDs` : ajouter les trois portages en fin), tout test qui compte les Adaptateurs, ou qui suppose qu'Eden ou Lichii n'a pas de racine Linux.

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/scope/scope.go` (+ `scope_test.go`) -- refus `.otr`, `.o2r`, exécutables ; `.sav`, `.bin`, `global.sav` permis -- E03-REQ-55, INV-2.
- [x] `internal/core/adapters/{port.go,adapters.go,names.go,features.go}`, `contracts/catalog/adapter.schema.json`, `catalog/v0/catalog.json` (+ `port_test.go`, tests adaptés) -- stratégie, famille, validations, noms, Adaptateurs embarqués, Linux d'Eden et Lichii, test « Windows et Linux » -- E03-REQ-53, E03-REQ-54, E03-REQ-57.
- [x] `internal/core/detect/{detect.go,port.go}` (+ `port_test.go`) -- balayage, chaque système et lien EmuDeck, assets jamais candidats -- E03-REQ-53, E03-REQ-55.
- [x] `internal/client/daemon/games.go` (+ `port_test.go`) -- identité fixe, Version sans assets, deux Démons -- E03-REQ-54, E03-REQ-55.
- [x] `internal/e2e/newdevice_test.go` -- recette appareil neuf Windows et Linux avec le vrai Service -- E03-REQ-56, OKR-5, OKR-6.
- [x] `cmd/catalog-tool/main_test.go` -- `port_folder` avec `min_daemon_version` trop ancienne refusé.

**Acceptance Criteria:**
- E03-REQ-53: WHEN `syncsave scan` tourne sur un appareil Windows ou Linux où un portage est à un emplacement par défaut, the Daemon shall lister son Adaptateur avec la méthode `auto` et le profil `device`, sans chemin saisi.
- E03-REQ-54: WHEN `syncsave games` liste la Sauvegarde d'un portage, the CLI shall montrer le Jeu de l'Adaptateur au niveau `internal_id`, nommé, statut `identified`, non retenu.
- E03-REQ-55, INV-2: WHEN la Sauvegarde d'un portage est envoyée, the Version shall ne contenir que ses fichiers de sauvegarde : aucune archive `.otr`/`.o2r`, aucun réglage, exécutable ni ROM.
- E03-REQ-56, OKR-6: WHEN le Démon démarre sur un appareil neuf simulé, sous Windows puis sous Linux, qui porte toute la liste de départ, the Daemon shall trouver chaque émulateur `auto`, enregistrer la version du catalogue pour chacun et lier chaque Sauvegarde.
- OKR-5: WHEN la même recette fait sa première synchro, the Daemon shall n'avoir demandé ni chemin ni choix de profil ; seules restent les Sauvegardes « à confirmer » non retenues (noms Switch, serials absents du catalogue de noms), envoyées quand même.
- E03-REQ-57: WHEN le test du catalogue embarqué tourne, the test shall échouer pour tout Adaptateur sans emplacement `windows` ou `linux`.

## Implementation Notes

- Dossier de sauvegardes en lien (EmuDeck) : `filepath.WalkDir` ne descend pas dans une racine qui est un lien, donc `version.Build` sur le lien `Save` donnait une Version vide, et `fsx.Apply` aurait remplacé le lien par un vrai dossier. `scanPortFolder` résout donc le lien (`linkTarget`) : la Sauvegarde et son Parent sont le dossier cible et son dossier parent ; un lien cassé (cible écartée par une écriture interrompue) donne le chemin qu'il nomme ; une cible dont le nom est sur la liste de refus ne donne aucune Sauvegarde. Changement limité au nouveau fichier `internal/core/detect/port.go`.
- Disposition de `port_folder` : le `case` du switch de `validate` appelle `validatePortLayout` (contrôle des `{}` avec un message qui nomme `port_folder`, puis `validateFolder`) plutôt que `validateFolder` directement.
- Schéma : un seul bloc `if/then/else` pour `port_folder` (le `else` interdit `game_id`, `game_name` et la famille `port` aux autres stratégies), pour ne toucher aucun bloc existant.
- Rien n'a été exécuté (règle ASR) : `gofmt -l .` vide, `go vet ./...` et `GOOS=windows go vet ./...` propres (tests compris), `go mod verify`, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...` et les trois compilations croisées réussis ; les tests tournent pour la première fois dans la CI.

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 6 findings — high 0, medium 2, low 2, false 1, maybe-false 1
- findings:
  - `[medium]` `[patch]` Aucun test n'écrit une Version reçue à travers un dossier de sauvegardes en lien (EmuDeck), cas pour lequel `linkTarget` existe ; l'assertion e2e « toujours un lien » suit un envoi seulement — test du Démon ajouté : écriture sur le second Appareil derrière le lien, lien gardé, cible à jour, `oot.otr` et réglages intacts (sauté sans `os.Symlink`).
  - `[medium]` `[patch]` INV-2 jugé sur le seul dernier segment de la cible d'un lien (`Save` → `…/bios/soh` accepté) — `scope.Denied` porte désormais sur tout le chemin de la cible ; test de détection d'une cible qui traverse `bios`.
  - `[low]` `[patch]` Processus Linux `soh.appimage` et `2ship.appimage` jamais reconnus (`/proc/<pid>/exe` pointe dans le squashfs monté) — entrées supprimées, `soh` et `2ship` gardés.
  - `[low]` `[reject]` E03-REQ-57 « Flatpak compris » non testé, Lichii sans Flatpak — la table de vérification de la story ne demande que Windows et Linux ; l'absence de Flatpak connu pour Lichii est une hypothèse soumise à l'utilisateur, pas un défaut du code.
  - `[maybe-false]` `[defer]` `catalog_version` embarqué reste 1 malgré un contenu changé (mesure OKR-6 indistincte, un v2 signé depuis l'ancien contenu retirerait les portages) — décision du plan, comme la 3.6 ; se règle par la politique de version du catalogue embarqué, à décider par l'utilisateur.
  - `[false]` `[reject]` Contrat `adapter.schema.json` changé, à signaler — signalement de compte rendu, aucun défaut ; aucun client de bureau ne le référence par `$ref`, pas de régénération.

## Auto Run Result

Status: in-review

- Statut laissé à `in-review` à la demande de l'orchestrateur (la story n'est pas marquée `built`).
- Livré : stratégie `port_folder` et famille `port` (jeu fixe déclaré par l'Adaptateur : `game_id`, `game_name`), trois Adaptateurs embarqués (`ship-of-harkinian`, `2-ship-2-harkinian`, `zelda64recomp`) en fin de liste, emplacements et processus Linux d'Eden et Lichii, refus de `.otr`, `.o2r`, `.exe`, `.dll`, `.appimage`, schéma du catalogue étendu (contrat changé, aucun client à régénérer), `catalog-tool` refuse un portage sous `min_daemon_version` 0.1.0, détection (lien EmuDeck résolu vers sa cible, chemin entier de la cible jugé par la liste de refus), identité `internal_id` nommée, recette e2e appareil neuf Windows et Linux.
- Fichiers : `catalog/v0/catalog.json` (Adaptateurs, Linux d'Eden et Lichii) ; `contracts/catalog/adapter.schema.json` (port) ; `internal/core/scope/scope.go` (refus) ; `internal/core/adapters/{port.go,adapters.go,names.go,features.go}` (validation, noms, version minimale) ; `internal/core/detect/{port.go,detect.go}` (balayage) ; `internal/client/daemon/games.go` (identité) ; tests : `scope_test.go`, `adapters/port_test.go`, `features_test.go`, `retroarch_test.go`, `detect/port_test.go`, `daemon/port_test.go`, `e2e/newdevice_test.go`, `cmd/catalog-tool/main_test.go`.
- Revue quick : 3 correctifs (2 medium, 1 low), 1 différé (`catalog_version` embarqué, medium non vérifié), 2 rejets (Flatpak de Lichii : hypothèse, pas un défaut ; signalement du contrat : pas un défaut).
- Revue de suivi recommandée : oui selon la règle (deux medium corrigés) ; risque nommé : la résolution des liens EmuDeck et l'écriture à travers eux ne sont prouvées par aucun test exécuté.
- Vérification locale verte : `gofmt -l .` vide, `go vet ./...` (hôte et `GOOS=windows`), `go mod verify`, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...`, compilations croisées de `syncsave-server` et `syncsave`. Tests non lancés (règle Defender) : première exécution dans la CI, audit de matrice fait par lecture seulement.
- Risques : premier passage des tests en CI (surtout la recette e2e) ; liste de refus plus stricte côté Service ; hypothèses à confirmer (emplacements, Flatpak, processus, dossiers et motifs des portages, un Jeu par portage, dossier entier = une Sauvegarde, Lichii sans Flatpak, EmuDeck par liens, `catalog_version` à 1).

## Design Notes

**Contraintes d'exécution (impératives).** Racine : le worktree `C:\Users\AlexandreSarrazin\Documents\syncsave\.claude\worktrees\agent-a48000868f45856c3` ; chemins absolus ; ne pas commiter. Une règle ASR bloque tout exécutable fraîchement compilé : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit, ne jamais contourner. Les tests tournent pour la première fois dans la CI (Linux et Windows) : les écrire complets, horloge simulée, sans attente réelle, et les relire avec soin. Toute édition contenant des `\` passe par Edit ou Write, jamais par un heredoc. Dans un test qui simule un autre `GOOS`, ne pas juger un chemin avec `filepath.IsAbs`. Regex des schémas en RE2. Ordre, arbre compilable à chaque étape : scope → adapters, schéma, catalogue → detect → Démon → e2e.

**Validation de `port_folder`** (`validatePortFields`, après compilation des motifs). Famille `port` ⇔ stratégie `port_folder`. Disposition : règles de `validateFolder` (chemin relatif sans placeholder, hors refus ; son message nomme `retroarch_rom` : pour `port_folder`, contrôler d'abord l'absence de `{}` avec un message qui nomme `port_folder`). `game_id` : `^[0-9A-Z][0-9A-Z._-]{0,63}$`, accepté par `title_pattern` et valide comme `TitleID` du protocole ; `game_name` : `ValidGameName`. `game_id`/`game_name` interdits hors `port_folder`. `profile_pattern` accepte `device`. Chaque motif : extension finale littérale `^\.[a-z0-9]{1,8}$` sans joker (pas `**`, pas `*`), non refusée (`scope.Denied("save"+ext)`). `validateReach` existant juge racine + disposition. Pas de consolidation avec `validateDiscFields` : règles différentes, un fichier par famille de stratégies comme la 3.6.

**Catalogue embarqué** (après `ppsspp`, ordre gardé ; système `n64`, slot `save`, profil `^device$`, `stability_seconds` 5) :
- `ship-of-harkinian`, « Ship of Harkinian », `n64-soh-save`, `game_id` `SOH`, `game_name` « The Legend of Zelda: Ocarina of Time (Ship of Harkinian) », `title_pattern` `^SOH$`, disposition `Save`, motifs `["*.sav"]` ; racines `windows` `{USERPROFILE}/Documents/Ship of Harkinian`, `{LOCALAPPDATA}/soh` ; `linux` `{XDG_DATA_HOME}/soh`, `{HOME}/.local/share/soh`, `{HOME}/.var/app/com.shipofharkinian.ShipOfHarkinian/data/soh` ; processus `soh.exe` / `soh.appimage`, `soh`.
- `2-ship-2-harkinian`, « 2 Ship 2 Harkinian », `n64-2s2h-save`, `2S2H`, « The Legend of Zelda: Majora's Mask (2 Ship 2 Harkinian) », `^2S2H$`, `saves`, `["*.sav"]` ; `windows` `{USERPROFILE}/Documents/2 Ship 2 Harkinian`, `{LOCALAPPDATA}/2s2h` ; `linux` `{XDG_DATA_HOME}/2s2h`, `{HOME}/.local/share/2s2h`, `{HOME}/.var/app/io.github.harbourmasters.2s2h/data/2s2h` ; `2ship.exe` / `2ship.appimage`, `2ship`.
- `zelda64recomp`, « Zelda64Recomp », `n64-zelda64recomp-save`, `ZELDA64RECOMP`, « The Legend of Zelda: Majora's Mask (Zelda64Recomp) », `^ZELDA64RECOMP$`, `saves`, `["*.bin"]` ; `windows` `{LOCALAPPDATA}/Zelda64Recompiled` ; `linux` `{XDG_CONFIG_HOME}/Zelda64Recompiled`, `{HOME}/.config/Zelda64Recompiled`, `{HOME}/.var/app/io.github.zelda64recomp.zelda64recomp/config/Zelda64Recompiled` ; `Zelda64Recompiled.exe` / `Zelda64Recompiled`.
- `eden` : `linux` `{XDG_DATA_HOME}/eden`, `{HOME}/.local/share/eden`, `{HOME}/.var/app/dev.eden_emu.eden/data/eden` ; processus `linux` `eden`. `lichii` : `linux` `{XDG_DATA_HOME}/lichii`, `{HOME}/.local/share/lichii` ; processus `lichii`.
`[HYPOTHÈSE : emplacements, identifiants Flatpak, noms de processus, dossiers et motifs de sauvegarde des portages proposés, à confirmer par l'utilisateur ; SoH et 2S2H sont portables sous Windows, l'emplacement Windows proposé est un dossier conseillé]`. `[HYPOTHÈSE : un Jeu par portage, d'identifiant propre (SOH, 2S2H, ZELDA64RECOMP) : deux portages du même jeu d'origine ne partagent ni Jeu ni Sauvegarde, leurs formats diffèrent (AD-10)]`. `[HYPOTHÈSE : tout le dossier de sauvegardes d'un portage est une seule Sauvegarde (les trois emplacements de partie et global.sav ensemble)]`. `[HYPOTHÈSE : Lichii n'a pas d'emplacement Flatpak connu ; Eden et Lichii suivent la disposition XDG de yuzu]`. `[HYPOTHÈSE : EmuDeck est couvert par les emplacements Linux natifs et Flatpak, ses dossiers de sauvegarde en liens étant suivis]`.

**Balayage et identité.** `scanPortFolder` ne crée rien ; un dossier de sauvegardes absent laisse l'émulateur trouvé sans Sauvegarde, avec son Parent (la reprise après écriture interrompue le connaît par `Parent.TitleID`/`Name`). Démon : `InternalID = s.TitleID` ; `Catalog.Name("port", id)` rend `game_name` : statut identifié, non retenu. La Version d'un dossier passe par `version.Build(dir, a.SavePatterns)` existant (motifs puis refus).

**Recette appareil neuf** (`internal/e2e/newdevice_test.go`, sous-tests `windows` et `linux`, vrai Service, horloge simulée, aucun processus lancé). Windows : `APPDATA` (Eden et Lichii `TitleA` identiques par `synthtest.SwitchSave`, Ryujinx `TitleB` par `AccountEntry`/`Imkvdb`/`RyujinxIndex`/`RyujinxSave`, RetroArch `retroarch.cfg` + ROM `e2eROM` + `.srm`, Dolphin GCI), `USERPROFILE` (PCSX2, PPSSPP, SoH, 2S2H), `LOCALAPPDATA` (Zelda64Recomp). Linux : `HOME` seul (Eden et Lichii sous `.local/share`, Ryujinx sous `.config`, RetroArch Flatpak, Dolphin Flatpak, PCSX2, PPSSPP, SoH Flatpak avec `Save` en lien EmuDeck vers `Emulation/saves` (lien sauté si `os.Symlink` échoue), 2S2H, Zelda64Recomp). Assertions : liste exacte des Adaptateurs trouvés (dont `retroarch-snes9x`), tous `auto` ; `ProfileChoices` vide ; `state.Load` : `Detections[id] == "auto"` et `DetectionCatalogs[id] == 1` ; `Games` : aucune Sauvegarde retenue, portages identifiés ; première `Sync` : chaque Sauvegarde envoyée ; aucune archive de Version ne contient `.otr`, `.o2r`, `.z64`, `.exe`, réglage, save state ni BIOS (comparer les ids de Version attendus par `discVersion`). Si une seule fonction de test devient trop longue, une table de cas par système.

**Tests à écrire** (noms indicatifs). `scope` : `TestDeniedPortAssets`. `adapters` : `TestEmbeddedPorts` (clés, `game_id`, nom, `VersionFile() == ""`), `TestEmbeddedAdaptersDeclareWindowsAndLinux` + `TestMissingSystemsFlagsAnAdapter` (aide `missingSystems(c) []string`), `TestParseRejectsPortMistakes`, schéma (embarqué conforme, mutations refusées), `game_names.port` accepté, `Name` d'un portage, `KeepsKeysOf` d'un `game_id` changé, `TestCheckFeaturesDaemon` étendu. `detect` : `TestPortsFoundOnEachSystem`, `TestPortAssetsNeverSaves`, `TestPortWithoutSaveFolder`. Démon (`servicetest`) : portage sur deux Démons, Version `file1.sav`+`global.sav` seule, écriture sur le second sans toucher `oot.otr` ni `shipofharkinian.json`, statut identifié. e2e : recette ci-dessus et `TestE2EPortsAcrossWindowsAndLinux` si le temps le permet (sinon couvert par la recette et le test du Démon).

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` puis sur les nouveaux fichiers -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (tests compris)
- `go mod tidy -diff` -- expected: aucun écart
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- CI GitHub après la fusion (`go test` interdit sur ce PC) : jobs verts, dont les tests nommés ci-dessus -- expected: aucun `FAIL`

## Revue de suivi (2026-12-10)

Revue critique après la fusion (57862e1), centrée sur INV-3 et les liens, INV-1/2, l'interaction avec la 6.1, les tests qui comptent les Adaptateurs et l'identité des portages. Rien n'a été exécuté (règle Defender) : `gofmt -l` vide, `go vet ./...` (hôte et `GOOS=windows`), `go mod tidy -diff` et `CGO_ENABLED=0 go build ./...` propres ; les tests tournent pour la première fois dans la CI.

### Constats et corrections

- **[haute] Jonction Windows remplacée par un vrai dossier (INV-3).** Depuis Go 1.23, une jonction est `ModeIrregular` : `linkTarget` ne la voyait pas, `filepath.EvalSymlinks` ne la suit pas. Un dossier `Save` en jonction (EmuDeck sous Windows) donnait une Version vide (la marche ne descend pas dans la racine), puis une écriture renommait la jonction et posait un vrai dossier à sa place : la sauvegarde locale, jamais envoyée, restait dans la cible, que le portage ne lisait plus. Corrigé : `detect/port.go` reconnaît une jonction (`os.Readlink` la lit) et suit toute la chaîne. Filet général dans `fsx.Apply` : un dossier de sauvegarde qui est un lien ou une jonction est refusé (`fsx.ErrLinked`, rien d'écrit ni de mis au coffre), pour toutes les stratégies ; le Démon le rapporte en `write_error` avec un message dédié. Tests : `TestApplyRefusesALinkedSaveFolder` (lien et jonction), `TestPortLinkFollowedToItsTarget` (jonction), `TestPortSaveWrittenThroughEachKindOfLink` (jonction).
- **[haute] Cible de lien non bornée (INV-1, INV-2, INV-3).** Un lien vers `/`, vers le dossier personnel, vers la racine du portage (boucle), vers un dossier de ROM, ou vers un dossier qui contient les dossiers d'un autre émulateur (`~/Emulation/saves` entier, deux portages liés à la même cible) devenait la Sauvegarde : une écriture aurait renommé ce dossier, tout son contenu recopié, et les écritures concurrentes d'un autre émulateur dedans auraient pu se perdre. Corrigé : `unsafeLinkTarget` refuse une racine de volume, un dossier qui contient le lien, un chemin sur la liste de refus, un chemin qui traverse un dossier `roms` ; `isolatePortSaves` (dans `Detect`) écarte une cible qui contient la racine, une Sauvegarde, un dossier parent ou un dossier de sauvegardes d'un autre émulateur, ou qui se trouve dans un dossier de sauvegarde d'un autre ; le Parent redevient alors le lien, rien n'y est jamais écrit. `[HYPOTHÈSE : un dossier nommé roms, quelle que soit la casse, est un dossier de ROM, jamais un dossier de sauvegarde (EmuDeck : Emulation/roms)]`. Tests : `TestPortLinkToAnUnsafeTargetGivesNoSave` (racine de volume, racine du portage absolue et relative, dossier personnel, ROM, boucle de deux liens, lien sur lui-même), `TestPortLinkOverlapsAnotherEmulator`, `TestPortUnsafeLinkIsNeverWritten`.
- **[moyenne] Chaîne de liens cassée mal reprise.** Pour un lien cassé, seul le premier maillon était lu : un lien vers un lien dont la cible avait été écartée par une écriture interrompue donnait un Parent qui est lui-même un lien, et la reprise gardait le dossier écarté en orphelin au lieu de le remettre. Corrigé : `followLink` suit chaque maillon (40 au plus, comme `ELOOP`), relatifs compris, et rend le chemin manquant au bout de la chaîne ; une boucle ne donne aucune Sauvegarde. Tests : `TestPortBrokenLink`, `TestPortLinkFollowedToItsTarget` (lien relatif, chaîne), `TestPortSaveWrittenThroughEachKindOfLink` (lien relatif, chaîne).
- **[moyenne] Motif de portage avec un dossier (INV-1).** `backup/*.sav` ou `*/*.sav` étaient acceptés : un motif pouvait atteindre `logs/`, `mods/` ou une copie de réglages sous le dossier de sauvegardes. Corrigé : `validatePortFields` et le schéma refusent tout séparateur dans un motif de `port_folder`. `[HYPOTHÈSE : les fichiers de sauvegarde d'un portage ne sont pas dans des sous-dossiers de son dossier de sauvegardes]`. Tests : cas « pattern in a folder », « in any folder », « parent », « backslash » de `TestParseRejectsPortMistakes` (Core et schéma).
- **[moyenne] Collision de `game_id`.** Deux Adaptateurs de portage pouvaient déclarer le même `game_id` avec deux familles ou deux systèmes (deux Jeux sous une référence et un nom), et un portage pouvait prendre un identifiant qu'un autre Adaptateur de son système donne (un serial de Dolphin, un dossier de PPSSPP), ce qui fondait la sauvegarde du portage et celle de l'émulateur en un Jeu. Corrigé : `validatePortGames` (dans `Parse`). Une référence RetroArch, en minuscules, ne rencontre jamais un `game_id`. `[HYPOTHÈSE : un portage est son propre Jeu, jamais celui d'un disque ou d'une ROM de son système ; deux Adaptateurs d'un même portage partagent son game_id et ses sauvegardes]`. Test : `TestParseRejectsPortGameCollisions`.
- **[moyenne] `game_id` changé par un remplacement d'Adaptateur.** `KeepsKeysOf` gardait le `game_id` d'un Adaptateur conservé, mais un catalogue reçu pouvait retirer `ship-of-harkinian` et ajouter un autre Adaptateur de la famille `n64-soh-save` avec un autre `game_id` : les Sauvegardes changeaient de clé. Corrigé : `keepsPortGamesOf`. Test : `TestKeepsPortGamesOfAFamily`.
- **[moyenne] Tests qui codent un nombre.** `TestEmbeddedCatalogDeclaresMuOS` attendait 8 Adaptateurs RetroArch : il compare désormais le groupe aux Adaptateurs `retroarch_rom` du catalogue, générique compris. La recette e2e attendait 9 Jeux : elle dérive le nombre des références des Sauvegardes attendues et vérifie chacune. La liste des Adaptateurs trouvés y était déjà tirée du catalogue embarqué ; `catalog-tool` compte déjà par `len(embedded.Adapters)`.
- **[basse] Pas de test d'écriture à travers un lien posé dans le dossier de sauvegardes.** `version.Build` saute déjà les liens ; ajouté : `TestPortLinkInsideTheSaveFolder` (détection) et `TestApplyNeverWritesThroughALinkInside` (écriture : le lien reste un lien vers la même cible, jamais écrite ; une Version qui porte un fichier de son nom est refusée).
- **Vérifié sans défaut.** `firmware_roots` sur `port_folder` est refusé par `Parse` et par le schéma (cas ajouté à `TestParseRejectsPortMistakes`) ; les tests 6.1 qui parcourent tous les Adaptateurs restent justes avec 20 Adaptateurs (seuls les `retroarch_rom` ont des racines muOS) ; `CheckFeaturesDaemon` couvre `port_folder` et `port` à 0.1.0 (`features_test.go`, `catalog-tool`) ; une écriture à travers un lien suivi se fait dans le dossier de la cible, donc sur un seul volume : une cible qui est elle-même un point de montage fait échouer le premier renommage, rien n'est changé.

### Contrat touché

`contracts/catalog/adapter.schema.json` : motifs de `port_folder` sans séparateur ; description de `game_id` (règles du Cœur ajoutées). Aucun client de bureau ne le référence par `$ref` : pas de régénération.

### Restes

- `catalog_version` du catalogue embarqué reste 1 malgré un contenu changé (différé de la revue rapide, medium non vérifié) : politique de version à décider par l'utilisateur.
- Les autres stratégies ne suivent pas un dossier de sauvegarde final en lien : leur Version reste vide et, désormais, une écriture y est refusée (`ErrLinked`) au lieu de remplacer le lien. Suivre ces liens comme pour les portages relève d'une story à part (E04/E05).
- Sous Windows, un dossier OneDrive en fichiers à la demande est un point d'analyse `ModeIrregular` que `version.Build` saute : une sauvegarde sous `Documents` synchronisé par OneDrive peut paraître vide (préexistant, toutes stratégies) ; à vérifier sur un vrai poste.
- La preuve sur un vrai Steam Deck, un vrai EmuDeck et une vraie jonction Windows reste à faire (E04, E05) ; les tests de jonction sautent proprement si `mklink /J` échoue.
