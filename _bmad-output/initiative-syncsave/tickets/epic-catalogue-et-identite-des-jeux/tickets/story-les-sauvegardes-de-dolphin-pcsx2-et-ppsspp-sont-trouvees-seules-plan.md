---
title: "Les sauvegardes de Dolphin, PCSX2 et PPSSPP sont trouvées seules"
type: feature
ticket: '6'
created: '2026-12-10'
status: in-review
baseline_revision: 'f56d1e4bb3cdbdfcc982204debad420148bbc71a'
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
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - contracts/catalog/adapter.schema.json
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E03-REQ-48, E03-REQ-49, E03-REQ-50, E03-REQ-51, E03-REQ-52 ; INV-1, INV-2, INV-14 ; OKR-6

**Problem:** Le catalogue ne connaît ni Dolphin, ni PCSX2, ni PPSSPP : leurs sauvegardes ne sont ni trouvées, ni reliées à un Jeu, et la liste de refus du Cœur ignore leurs save states, BIOS, NAND système et clés.

**Approach:** Trois stratégies nouvelles sans profil (pseudo-profil `device`) : `title_folder` (un dossier par identifiant sous un chemin fixe : PPSSPP, Wii, carte PCSX2 en dossier), `memory_card_file` (un fichier de carte : carte PCSX2 `.ps2`, carte GameCube `.raw`), `dolphin_gci` (un fichier GCI par jeu) ; deux familles de clé, `disc-serial` (identifiant interne lu dans le chemin) et `memory-card` (conteneur multi-jeux, jamais « à confirmer ») ; six Adaptateurs embarqués ; liste de refus étendue ; `catalog-tool` vérifie `min_daemon_version` pour chaque stratégie, famille ou champ récent.

## Boundaries & Constraints

**Always:** INV-1, INV-2 : seules les sauvegardes entrent dans une Version ; save states (`StateSaves/`, `sstates/`, `PPSSPP_STATE/`, `.s01`…, `.p2s`, `.ppst`), BIOS (`bios/`, `.rom0`…), NAND système et fichiers de clés Wii (`Wii/sys`, `Wii/title/00000001`, `keys.bin`, `otp.bin`…), `flash0` sont sur la liste de refus du Cœur, donc hors de toute Version et refusés par la validation du catalogue s'ils sont atteints par une racine ou une disposition. INV-14 : les trois émulateurs sont trouvés à leurs emplacements par défaut (Windows, Linux natif, Flatpak, EmuDeck), méthode `auto`. AD-10 : aucune conversion ni extraction ; carte en fichier et carte en dossier, GCI et `.raw` sont des familles distinctes ; une carte partagée est une seule Sauvegarde, écrite entière par `fsx.ApplyFile`/`fsx.Apply` (coffre, renommage, jamais pendant que l'émulateur tourne : AD-07). INV-3 : aucune écriture ne remplace une version locale non envoyée (mécanique existante). INV-6 : identité lue dans le chemin, jamais une date. Données synthétiques seulement. `CGO_ENABLED=0`, aucune dépendance nouvelle ; code en anglais, documents en français.

**Never:** portages et recette de l'appareil neuf (3.4) ; écran de liaison (E04) ; save states synchronisés ; extraction par jeu d'une carte ; création d'un dossier ou d'un fichier de sauvegarde absent (AD-08) ; base de serials ou de noms embarquée ; migration Postgres ; changement des clés Switch ou RetroArch ; réécriture des fichiers partagés (`daemon.go`, `sync.go`, `state.go`, `protocol.go`, contrats YAML, `ci.yml`) au-delà d'un ajout ou d'une ligne localisés ; lancer `go test`, `go run` ou un binaire construit sur ce PC ; commiter, pousser, changer de branche.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E03-REQ-48 | trouvés seuls | `windows` : `{APPDATA}/Dolphin Emulator`, `{USERPROFILE}/Documents/PCSX2`, `{USERPROFILE}/Documents/PPSSPP` ; `linux` natif, Flatpak, EmuDeck (dossiers de sauvegarde en liens) | les six Adaptateurs trouvés, méthode `auto`, profil `device` | aucun dossier : rien de trouvé, pas d'erreur |
| E03-REQ-49 | identité par chemin | `PSP/SAVEDATA/ULUS10041DATA00/`, `GC/USA/Card A/01-GALE-pokemon.gci`, `Wii/title/00010000/524d4745/data/` | `title_id` `ULUS10041DATA00`, `GALE01`, `524D4745` ; niveau `internal_id` | nom GCI illisible : ignoré |
| E03-REQ-50 | carte partagée | `memcards/Mcd001.ps2` (fichier) et `GC/MemoryCardA.USA.raw`, chacune portant deux jeux ; un second Démon a la même carte | une Sauvegarde par carte, statut identifié (jamais « à confirmer »), Version `card.ps2` / `card.raw` ; la carte entière est écrite sur le second Démon | émulateur lancé : aucune écriture (`emulator_running`) |
| E03-REQ-50 | carte en dossier | `memcards/Mcd002.ps2/` (dossier) | une Sauvegarde dossier, famille `ps2-memcard-folder`, distincte de la carte fichier | — |
| E03-REQ-51 | save states voisins | `StateSaves/GALE01.s01`, `sstates/X.p2s`, `PSP/PPSSPP_STATE/X.ppst`, `.p2s` glissé dans un dossier de carte | aucun dans une Version | — |
| E03-REQ-52, INV-2 | système voisin | `bios/scph.bin`, `Wii/sys/`, `Wii/title/00000001/`, `Wii/keys.bin`, `PSP/flash0/` ; un Adaptateur dont la racine ou la disposition les atteint | aucun dans une Version ; catalogue refusé par `adapters.Parse` | — |
| INV-3 | non-écrasement | carte modifiée localement, non envoyée ; Tête d'un autre Appareil | aucune écriture ; la modification part ou ouvre un Conflit | — |
| contrôle | même jeu, deux GCI | deux fichiers `…-GALE-….gci` dans une carte | les deux retenus (doublon), rien d'envoyé ni d'écrit | — |
| catalog-tool | version minimale | catalogue avec une stratégie de cette story et `min_daemon_version` plus ancienne que celle qui la lit | `sign` et `verify` refusent (`feature_needs_newer_daemon`) | — |

</intent-contract>

## Code Map

- `internal/core/adapters/adapters.go` -- `knownKeyFamilies`, `knownStrategies` (ajouter les nouvelles), `Adapter.validate` (switch par stratégie : brancher `validateDiscFields`), `validateROMFields` (refuse déjà `rom-hash` hors RetroArch), `validateGroupStrategies` (à généraliser par le nom de fichier de Version), `denyProbes`, `CanonicalTitle` (ajouter les deux familles). Modifications localisées seulement.
- `internal/core/adapters/disc.go` (nouveau) -- constantes, `DeviceProfile`, validations des trois stratégies, `(*Adapter).VersionFile()`, `(*Adapter).SavesInFiles()`.
- `internal/core/adapters/names.go` -- `gameIDPatterns` : `disc-serial` `^[0-9A-Z._-]{1,64}$` ; `memory-card` sans motif (aucun nom). `CheckGameNamesDaemon` reste.
- `internal/core/adapters/features.go` (nouveau) -- `CheckFeaturesDaemon` (voir Design Notes).
- `cmd/catalog-tool/main.go` -- `validateCatalog` et `verify` : après `CheckGameNamesDaemon`, `CheckFeaturesDaemon` avec le code `feature_needs_newer_daemon` ; texte d'usage et commentaire d'en-tête.
- `catalog/v0/catalog.json` -- six Adaptateurs après `ryujinx` ; `catalog_version` reste 1.
- `contracts/catalog/adapter.schema.json` -- enums, descriptions, blocs `if/then` des trois stratégies, `game_names.disc-serial`.
- `internal/core/scope/scope.go` -- `deniedNames`, `deniedSegments`, paires de segments (généraliser la règle `nand|bis` + `system`), `deniedExtensions`, `saveStatePattern`.
- `internal/core/detect/detect.go` -- `Detect` (switch par stratégie), `Emulator` (champ `FileDirs`), `scanEmulator` (réutilisé tel quel pour `title_folder`).
- `internal/core/detect/disc.go` (nouveau) -- `scanTitleFolder`, `scanCardFiles`, `scanGCI`, `gciTitle`.
- `internal/core/identity/identity.go` -- `Evidence.Container` ; `Resolve` : `ToConfirm` faux pour un conteneur.
- `internal/client/daemon/games.go` -- `evidence` : `disc-serial` → `InternalID` ; `memory-card` → `InternalID` et `Container`.
- `internal/client/daemon/retroarch.go` -- `manifestOf` (nom de fichier par `a.VersionFile()`), `recoverFiles` (dossiers `emu.FileDirs` des autres stratégies de fichier, nom `a.VersionFile()`), `fileHead` (générique, inchangé).
- `internal/client/daemon/sync.go` l.1045 -- `Name: version.FileName` → `Name: w.a.VersionFile()` (une ligne).
- Modèles de tests : `internal/core/adapters/{retroarch_test.go,ryujinx_test.go,adapters_test.go}` (`adapterOf`, `mutate`, `compileSchema`), `internal/core/detect/{retroarch_test.go,ryujinx_test.go}` (`writeAll`, `envOf`, `emulator`, `detectWith`), `internal/client/daemon/retroarch_test.go` (`retroPair`, `fileVersion`, `noFileLeftovers`, `newFixtureWith`), `internal/e2e/retroarch_test.go`, `cmd/catalog-tool/main_test.go` (`withGameNames`, `TestGameNamesNeedANewerDaemon`), `internal/catalogtest`.
- Tests qui figent l'embarqué, à adapter : `adapters_test.go` `TestEmbeddedCatalog` (« unexpected adapter dolphin »), `retroarch_test.go` `TestEmbeddedRetroArch` (`wantIDs` : ajouter les six à la fin), tout test qui compte les émulateurs ou Adaptateurs embarqués.

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/scope/scope.go` (+ `scope_test.go`) -- refus étendu -- E03-REQ-51, E03-REQ-52, INV-2.
- [x] `internal/core/adapters/{adapters.go,disc.go,names.go,features.go}`, `contracts/catalog/adapter.schema.json`, `catalog/v0/catalog.json` (+ `disc_test.go`, `features_test.go`, tests adaptés) -- stratégies, familles, validations, Adaptateurs embarqués, contrôle de version minimale (y compris `retroarch_rom`, `ryujinx_imkvdb`, `alt_save_layout`) -- E03-REQ-48, E03-REQ-52.
- [x] `cmd/catalog-tool/main.go` (+ test) -- refus `feature_needs_newer_daemon`.
- [x] `internal/core/detect/{detect.go,disc.go}` (+ `disc_test.go`) -- balayages -- E03-REQ-48, E03-REQ-49, E03-REQ-50, E03-REQ-51.
- [x] `internal/core/identity/identity.go` (+ test) -- conteneur jamais à confirmer -- E03-REQ-50.
- [x] `internal/client/daemon/{games.go,retroarch.go,sync.go,disc.go}` (+ `disc_test.go`) -- identité, Version d'un fichier de carte, écriture, reprise -- E03-REQ-49, E03-REQ-50, INV-3.
- [x] `internal/e2e/disc_test.go` -- Verify du ticket sur le vrai Service.

**Acceptance Criteria:**
- E03-REQ-48: WHEN `syncsave scan` tourne sur un appareil où Dolphin, PCSX2 et PPSSPP sont à un emplacement par défaut, the Daemon shall lister leurs Adaptateurs avec la méthode `auto`, sans chemin saisi.
- E03-REQ-49: WHEN `syncsave games` liste une sauvegarde PPSSPP, GCI ou Wii, the CLI shall montrer l'identifiant lu dans son chemin au niveau `internal_id`.
- E03-REQ-50: WHEN deux Démons d'un même Joueur portent la même carte PCSX2 ou GameCube, the Daemons shall exposer une seule Sauvegarde, identifiée, et the second Daemon shall recevoir la carte entière octet pour octet.
- E03-REQ-51, E03-REQ-52: WHEN une Sauvegarde de ces émulateurs est envoyée, the Version shall ne contenir aucun save state, BIOS, fichier de NAND système, clé ni `flash0`.
- catalog-tool: WHEN `catalog-tool sign` reçoit un catalogue qui utilise une stratégie, une famille de clé ou `alt_save_layout` avec une `min_daemon_version` plus ancienne que celle qui les lit, the tool shall refuser avec `feature_needs_newer_daemon`.
- Verify du ticket: WHEN le test e2e tourne dans la CI, the test shall montrer un Démon `windows` (Dolphin du fondateur : `GC/`, `Wii/`, `StateSaves/`, plus PCSX2) et un Démon `linux` (PCSX2, PPSSPP) : émulateurs trouvés, identifiants portés, carte partagée en une Sauvegarde reprise entière, aucun save state ni BIOS dans aucune Version.

## Implementation Notes

- Pas de `internal/client/daemon/disc.go` : `VersionFile()`/`SavesInFiles()` (adapters) suffisent ; les changements du Démon tiennent dans `games.go` (`evidence`), `retroarch.go` (`manifestOf`, `recoverFiles` : dossiers `emu.FileDirs`, nom en Version de l'Adaptateur propriétaire du fichier) et une ligne de `sync.go`.
- `scanTitleFolder` écarte aussi un dossier dont l'identifiant ne passe pas `protocol.SaveKey.Validate` (motif de catalogue plus large que le protocole) ; `scanGCI` suit aussi les liens vers un dossier de région.
- La paire de refus `nand`/`bis` → `system` passe par une table `deniedPairs` (avec `title` et `wii`).
- Fixture du Démon : champ `vars` (variables en plus d'`APPDATA`, ici `USERPROFILE`) ajouté à `daemon_test.go`.
- L'ancienne assertion de `TestGameNamesNeedANewerDaemon` (« sans game_names, 0.0.9 reste permis ») est remplacée par `TestFeaturesNeedANewerDaemon` : l'embarqué porte `retroarch_rom`.
- Rien n'a été lancé (`go test` interdit sur ce poste) : `gofmt`, `go vet` (linux et windows), `go mod verify`, `go mod tidy -diff` et les compilations de la CI passent ; les tests tournent pour la première fois dans la CI.

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 4 findings — high 0, medium 2, low 1, false 1, maybe-false 0
- findings:
  - `[medium]` `[patch]` `contracts/archive/version-format.md` ne décrit que `save.srm` pour une Sauvegarde d'un fichier — paragraphe réécrit : nom fixé par la stratégie (`save.srm`, `card.<ext>`, `save.gci`), Version d'exactement ce fichier.
  - `[medium]` `[patch]` `denyProbes` ignore `00010008` et les dossiers système Wii (`ticket`, `shared1`, `shared2`, `import`, `meta`) : un `{title_id}` qui les accepte passe `adapters.Parse` (E03-REQ-52) — sondes ajoutées ; cas « title pattern takes ticket » et « title pattern takes hidden titles » ajoutés à `TestParseRejectsDiscMistakes`.
  - `[low]` `[patch]` `validateDiscLayout` renvoie un message qui nomme `retroarch_rom` pour une disposition à paramètre de `memory_card_file`/`dolphin_gci` — contrôle du paramètre avant `validateFolder`, message nommant la stratégie de l'Adaptateur ; assertion ajoutée au test.
  - `[false]` `[reject]` la liste des tâches cite `daemon/disc.go` que le diff ne crée pas — porte sur le plan seul, sans défaut du code ; l'écart est consigné dans les Implementation Notes.

## Auto Run Result

Status: in-review

- Statut laissé à `in-review` à la demande de l'orchestrateur (la story n'est pas marquée `built`).
- Livré : liste de refus étendue (save states, BIOS, NAND et clés Wii, `flash0`) ; stratégies `title_folder`, `memory_card_file`, `dolphin_gci`, familles `disc-serial` et `memory-card`, profil `device` ; six Adaptateurs embarqués (`dolphin-gc`, `dolphin-gc-card`, `dolphin-wii`, `pcsx2`, `pcsx2-folder`, `ppsspp`) ; schéma du catalogue et contrat d'archive mis à jour ; `catalog-tool` refuse `feature_needs_newer_daemon` (stratégies, familles, `alt_save_layout`, dont `retroarch_rom` et `ryujinx_imkvdb`) ; détection, identité (carte jamais « à confirmer »), Démon (nom en Version par Adaptateur, reprise des cartes et GCI) ; tests unitaires, Démon à deux appareils et e2e.
- Revue quick : 3 correctifs (2 medium, 1 low), 1 rejet (constat sur le plan seul), rien de différé. Revue de suivi recommandée : non selon la règle (aucun high, deux medium corrigés par des changements triviaux) ; mais aucun test n'a tourné ici.
- Vérification locale verte : `gofmt -l .` vide, `go vet ./...` (hôte et `GOOS=windows`), `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...`, compilations croisées de `syncsave-server` (linux/amd64) et `syncsave` (linux/amd64, windows/amd64). Tests non lancés (règle Defender) : première exécution dans la CI.
- Risques : premier passage des tests en CI ; liste de refus plus stricte côté Service (`bios/`, `.sNN`) ; hypothèses à confirmer (emplacements et découpage, `0.1.0` partout, identifiant Wii, un dossier PPSSPP = une Sauvegarde, carte jamais à confirmer, GCI multiples retenus).

## Design Notes

**Contraintes d'exécution (impératives).** Racine : le worktree `C:\Users\AlexandreSarrazin\Documents\syncsave\.claude\worktrees\agent-a64d276a9924d8abc` ; chemins absolus ; ne pas commiter. Une règle ASR bloque tout exécutable fraîchement compilé : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit, ne jamais contourner. Les tests tournent pour la première fois dans la CI (Linux et Windows) : les écrire complets, horloge simulée, sans attente réelle, et les relire avec soin. Toute édition contenant des `\` passe par Edit ou Write, jamais par un heredoc. Jamais d'échappement Unicode d'un caractère invisible dans du Go. Dans un test qui simule un autre `GOOS`, ne pas juger un chemin avec `filepath.IsAbs`. Regex des schémas en RE2. Ordre, arbre compilable à chaque étape : scope → adapters, schéma, catalogue → catalog-tool → identity → detect → Démon → e2e. Budget : environ 60 minutes ; si le temps manque, livrer dans cet ordre en gardant l'arbre vérifié et dire ce qui manque.

**Stratégies et familles** (`adapters/disc.go`). `KeyFamilyDiscSerial = "disc-serial"`, `KeyFamilyMemoryCard = "memory-card"` ; `StrategyTitleFolder = "title_folder"`, `StrategyMemoryCardFile = "memory_card_file"`, `StrategyDolphinGCI = "dolphin_gci"` ; `DeviceProfile = "device"`, seul profil de ces trois stratégies (`profile_pattern` doit l'accepter). Règles : une famille nouvelle exige une des trois stratégies, et inversement : `title_folder` → `disc-serial` ou `memory-card` ; `memory_card_file` → `memory-card` ; `dolphin_gci` → `disc-serial`. `title_folder` : disposition relative `/`, `{title_id}` une fois en segment entier, aucun autre paramètre, pas de `keys`, hors refus une fois `{title_id}` remplacé ; motifs ordinaires. `memory_card_file` : disposition = dossier (règles de `validateFolder`), un seul motif d'un seul segment (pas de `/`, pas `**`) dont l'extension suit `^\.[a-z0-9]{1,8}$` et n'est pas refusée ; `title_pattern` libre (le balayage écarte aussi un nom hors `^[0-9A-Za-z._-]{1,64}$`). `dolphin_gci` : disposition = dossier, `save_patterns` exactement `["*.gci"]`, `title_pattern` exactement `^[0-9A-Z]{6}$`. `VersionFile()` : `version.FileName` (`save.srm`) pour `retroarch_rom`, `"card"+ext` du motif pour `memory_card_file` (`card.ps2`, `card.raw`), `save.gci` pour `dolphin_gci`, `""` pour une Sauvegarde dossier. `validateGroupStrategies` : un groupe de familles compatibles dont les Adaptateurs n'ont pas tous le même `VersionFile()` est refusé (message contenant « mixes » pour garder les tests existants). `CanonicalTitle` : `disc-serial` en majuscules, `memory-card` tel quel. `denyProbes` reçoit `bios`, `flash0`, `statesaves`, `sstates`, `ppsspp_state`, `sys`, `00000001`, `00010002`.

**Catalogue embarqué** (après `ryujinx`, ordre gardé). Racines Dolphin : `windows` `{APPDATA}/Dolphin Emulator`, `{USERPROFILE}/Documents/Dolphin Emulator` ; `linux` `{XDG_DATA_HOME}/dolphin-emu`, `{HOME}/.local/share/dolphin-emu`, `{HOME}/.var/app/org.DolphinEmu.dolphin-emu/data/dolphin-emu`, `{HOME}/.dolphin-emu`. PCSX2 : `windows` `{USERPROFILE}/Documents/PCSX2` ; `linux` `{XDG_CONFIG_HOME}/PCSX2`, `{HOME}/.config/PCSX2`, `{HOME}/.var/app/net.pcsx2.PCSX2/config/PCSX2`. PPSSPP : `windows` `{USERPROFILE}/Documents/PPSSPP` ; `linux` `{XDG_CONFIG_HOME}/ppsspp`, `{HOME}/.config/ppsspp`, `{HOME}/.var/app/org.ppsspp.PPSSPP/config/ppsspp`. Processus : `Dolphin.exe`/`dolphin-emu` ; `pcsx2-qt.exe`, `pcsx2.exe`/`pcsx2-qt`, `pcsx2` ; `PPSSPPWindows64.exe`, `PPSSPPWindows.exe`/`PPSSPPSDL`, `PPSSPPQt`. Adaptateurs (id, système, famille, clé, stratégie, emplacement, disposition, titre, motifs, stabilité) :
- `dolphin-gc`, `gc`, `gc-gci`, `disc-serial`, `dolphin_gci`, `save`, `GC`, `^[0-9A-Z]{6}$`, `["*.gci"]`, 5 ;
- `dolphin-gc-card`, `gc`, `gc-raw-card`, `memory-card`, `memory_card_file`, `card`, `GC`, `^MemoryCard[AB]\.(USA|EUR|JAP)\.raw$`, `["*.raw"]`, 10 ;
- `dolphin-wii`, `wii`, `wii-save-data`, `disc-serial`, `title_folder`, `save`, `Wii/title/00010000/{title_id}/data`, `^[0-9a-f]{8}$`, `["**"]`, 5 ;
- `pcsx2`, `ps2`, `ps2-memcard-file`, `memory-card`, `memory_card_file`, `card`, `memcards`, `^[0-9A-Za-z._-]{1,60}\.ps2$`, `["*.ps2"]`, 10 ;
- `pcsx2-folder`, `ps2`, `ps2-memcard-folder`, `memory-card`, `title_folder`, `card`, `memcards/{title_id}`, même titre, `["**"]`, 10 ;
- `ppsspp`, `psp`, `psp-savedata`, `disc-serial`, `title_folder`, `save`, `PSP/SAVEDATA/{title_id}`, `^[A-Z]{4}[0-9]{5}[0-9A-Za-z._-]{0,55}$`, `["**"]`, 5.
Profil `^device$` partout. `[HYPOTHÈSE : emplacements, processus, motifs et découpage en six Adaptateurs proposés, à confirmer par l'utilisateur]`.

**Liste de refus** (`scope`). Segments : `bios`, `flash0`, `statesaves`, `sstates`, `ppsspp_state`. Paires (segment suivi de) : `nand`/`bis` → `system` (existant) ; `title` → `00000001`, `00010002`, `00010008` ; `wii` → `sys`, `ticket`, `shared1`, `shared2`, `import`, `meta`. Noms : `keys.bin`, `otp.bin`, `seeprom.bin`, `clientca.pem`, `clientcakey.pem`, `rootca.pem`, `dsp_rom.bin`, `dsp_coef.bin`, `font_western.bin`, `font_japanese.bin`. Extensions : `.p2s`, `.ppst`, `.rom0`, `.rom1`, `.rom2`, `.erom`, `.nvm`, `.mec`, `.pbp`, `.dol`. Save states : `\.s[0-9]{2}$` ajouté au motif. Le Service relit cette liste : elle ne fait que se durcir. Vérifier que `.ps2`, `.raw`, `.gci`, `PARAM.SFO`, `DATA.BIN`, `banner.bin`, `_pcsx2_superblock` restent permis (test).

**Balayages** (`detect/disc.go`). `title_folder` : `scanEmulator(a, a.SaveLayout, sameProfile, …)` tel quel (sans `{profile}`, le profil reste vide), puis `ProfileID = DeviceProfile` sur chaque Sauvegarde et chaque Parent, `Profiles = [DeviceProfile]`. `memory_card_file` : dossier `racine/disposition` suivi s'il est un lien (`os.Stat`), jugé par `scope.Denied(path.Join(rootEnd, disposition))` ; chaque entrée non cachée, fichier régulier (`Lstat`), qui suit le motif (`path.Match`), le `title_pattern`, le motif du protocole et n'est pas refusée (`path.Join(rootEnd, disposition, nom)`) : `Save{ProfileID: device, TitleID: CanonicalTitle(nom), Dir, File: nom, Key}` ; `FileDirs = [dossier]`. `dolphin_gci` : sous `racine/disposition`, chaque sous-dossier non caché et non refusé (région), puis `Card A` et `Card B` s'ils existent (liens suivis) ; chaque fichier régulier non caché `*.gci` dont le nom suit `^([0-9A-Za-z]{2})-([0-9A-Za-z]{4})-.+\.gci$` (sans casse sur l'extension) donne `TitleID = MAJ(gamecode+maker)` (`01-GALE-x.gci` → `GALE01`) s'il suit `title_pattern` ; chaque dossier de carte lu va dans `FileDirs`. Deux fichiers du même jeu sont tous deux gardés (le Démon les retient : `duplicate`). `Profiles = [device]` dès que l'émulateur est trouvé. Journal Warn sans chemin pour les refus, comme les balayages existants. Rien n'est créé.

**Identité.** `identity.Evidence.Container bool` : `Resolve` garde le niveau, mais `ToConfirm = !e.Container && (Held || (Name == "" && confirmed == nil))`. Démon `evidence` : `disc-serial` → `InternalID = s.TitleID` ; `memory-card` → `InternalID = s.TitleID`, `Container = true`. Une Sauvegarde `disc-serial` sans nom au catalogue reste « à confirmer » mais non retenue, comme une Sauvegarde Switch. `[HYPOTHÈSE du ticket : une carte partagée est une seule Sauvegarde nommée par la carte ; jamais « à confirmer »]`. `[HYPOTHÈSE : un dossier PPSSPP est une Sauvegarde entière, nommée par tout son nom (serial et suffixe) ; un jeu à deux dossiers a deux Sauvegardes]`. `[HYPOTHÈSE : identifiant Wii = les 8 chiffres hexadécimaux du dossier de titre, en majuscules ; seuls les titres `00010000` (jeux sur disque) sont couverts]`. `[HYPOTHÈSE : un jeu GameCube à plusieurs fichiers GCI dans une carte reste retenu (doublon)]`.

**Démon.** `manifestOf(sp, a)` : `version.BuildFile(sp.dir, sp.file, a.VersionFile())` quand `sp.file != ""`. `sync.go` : `Name: w.a.VersionFile()`. `recoverFiles` : pour `retroarch_rom`, comportement actuel ; pour une autre stratégie dont `VersionFile() != ""`, les dossiers `emu.FileDirs` ; `fsx.RecoverFile(dir, name, a.VersionFile(), target)`. `recordFiles` reste RetroArch seul. L'écriture d'une carte passe par `fsx.ApplyFile` (contrôle du processus, coffre, renommage) sans autre changement.

**Version minimale** (`adapters/features.go`). Table `feature → min_daemon_version` ; chaque entrée vaut `0.1.0` `[HYPOTHÈSE : aucun Démon publié avant 0.1.0, comme GameNamesMinDaemon]` : stratégies `retroarch_rom`, `ryujinx_imkvdb`, `title_folder`, `memory_card_file`, `dolphin_gci` ; familles `rom-hash`, `disc-serial`, `memory-card` ; champ `alt_save_layout`. `(*Catalog).CheckFeaturesDaemon() error` nomme la première fonction non couverte par `min_daemon_version` (ordre stable) et la version qu'elle exige. `catalog-tool` l'appelle après `CheckGameNamesDaemon`, code `feature_needs_newer_daemon` ; le test des `game_names` garde son code. Test : catalogue `catalogtest` avec `min_daemon_version` `0.0.9` sans `game_names` → `feature_needs_newer_daemon` (l'embarqué porte déjà `retroarch_rom`).

**Tests à écrire** (noms indicatifs). `scope` : `TestDeniedDiscEmulators` (refusés et permis ci-dessus). `adapters` : `TestEmbeddedDiscEmulators` (six Adaptateurs, clés, `VersionFile`), `TestParseRejectsDiscMistakes` (famille sans stratégie et inversement, `{profile}` dans `title_folder`, deux `{title_id}`, disposition `bios`, `Wii/sys/{title_id}`, `Wii/title/00000001/{title_id}`, `PSP/flash0/{title_id}`, `StateSaves/{title_id}`, motif `**` ou `a/*.ps2` en `memory_card_file`, motif GCI autre, groupe compatible mêlant `card.ps2` et dossier, racine `{APPDATA}/PCSX2/bios`), schéma (embarqué conforme, mutations refusées), `game_names.disc-serial` accepté et `memory-card` refusé, `TestCheckFeaturesDaemon`. `detect` : `TestDiscEmulatorsFoundOnEachSystem` (Windows, Linux natif, Flatpak, EmuDeck avec `memcards`, `PSP/SAVEDATA`, `GC`, `Wii` en liens, test du lien sauté si `os.Symlink` échoue), `TestDiscIdentities`, `TestDiscStatesAndSystemNeverSaves` (voisins interdits jamais candidats). `identity` : conteneur non à confirmer. Démon (`servicetest`, horloge simulée) : carte PCSX2 et carte `.raw` partagées sur deux Démons → une Sauvegarde, écriture octet pour octet, Version `card.ps2` seule ; Version d'un dossier PPSSPP et Wii sans save state ; deux GCI d'un jeu retenus ; non-écrasement INV-3 d'une carte ; reprise d'une carte mise de côté. e2e : `TestE2EDiscEmulatorsAcrossWindowsAndLinux`.

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` puis sur les nouveaux fichiers -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (tests compris)
- `go mod tidy -diff` -- expected: aucun écart
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, puis `./cmd/syncsave` en linux/amd64 et windows/amd64 -- expected: succès
- CI GitHub après la fusion (`go test` interdit sur ce PC) : jobs verts, dont les tests nommés ci-dessus -- expected: aucun `FAIL`
