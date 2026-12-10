---
title: "Les sauvegardes RetroArch sont trouvées et reliées au bon jeu par leur ROM"
type: feature
ticket: '5'
created: '2026-12-09'
status: in-review
baseline_revision: '2077e3d7d16c0422d71a80c079d363ce6a0dd6bd'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 1
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/catalog/adapter.schema.json
  - contracts/archive/version-format.md
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E03-REQ-37, E03-REQ-38, E03-REQ-39, E03-REQ-40, E03-REQ-41, E03-REQ-42, E03-REQ-43, E03-REQ-44, E03-REQ-45, E03-REQ-46, E03-REQ-47 ; INV-1, INV-2, INV-3, INV-6, INV-14 ; OKR-6

**Problem:** Le Démon ne connaît que des sauvegardes Switch rangées en dossiers par TitleID : RetroArch, qui range un fichier `.srm` par ROM dans un dossier partagé, n'est ni trouvé, ni relié à son Jeu, ni écrit sans risque ; le second niveau d'identité (empreinte de ROM, story 3.3) n'a aucune source.

**Approach:** Cœur : stratégie `retroarch_rom`, famille de clé `rom-hash`, un Adaptateur par cœur dans le catalogue (sa famille de format est celle du cœur), empreinte rcheevos réimplémentée en Go (`internal/core/romhash`), Version d'un seul fichier sous un nom canonique (`version.BuildFile`), écriture d'un fichier par renommage dans la cible réelle d'un lien (`fsx.ApplyFile`), balayage RetroArch dans `detect`. Démon : la Sauvegarde d'un fichier passe par ces fonctions ; l'empreinte devient l'identité (`identity.LevelROMHash`) ; ROM ou cœur inconnus → « à confirmer », retenue.

## Boundaries & Constraints

**Always:** INV-1 et INV-2 : seule la sauvegarde `.srm` de la ROM entre dans une Version, sous le nom `save.srm` ; une ROM est lue pour son empreinte, jamais copiée ni envoyée ; save states (`.state*`), BIOS, dossier `system`, listes de lecture et `retroarch.cfg` restent hors de toute Version (liste de refus du Cœur, AD-11) ; chaque extension de ROM déclarée par un Adaptateur doit être refusée par `scope.Denied`. INV-3 : une écriture ne remplace jamais un `.srm` qui ne tient plus sa base ; l'ancien contenu passe au coffre avant ; un plantage au milieu laisse l'ancien ou le nouveau fichier, jamais aucun. INV-6 : l'identité vient de l'empreinte du contenu de la ROM, jamais d'une date. INV-14 : RetroArch est trouvé à ses emplacements par défaut, sans chemin saisi. AD-10 : aucune conversion ; un `.srm` compressé (deflate ou Zstandard) passe octet pour octet ; deux familles ni égales ni déclarées compatibles ne se synchronisent jamais (E02-REQ-32). Données synthétiques seulement (ROM de quelques octets, faux `.srm`). `CGO_ENABLED=0`, aucune nouvelle dépendance. Code, identifiants et commentaires en anglais ; documents en français.

**Never:** Dolphin, PCSX2, PPSSPP (3.6) ; portages et recette sur appareil neuf (3.4) ; écran de liaison (E04) ; hachage d'une ROM dans une archive `.7z` (une archive `.zip` à une seule ROM est hachée depuis la revue de suivi), de N64 ou de systèmes à disque ; parcours du disque entier ; changement de la clé ou du comportement des Sauvegardes Switch ; base d'empreintes (No-Intro, Redump) embarquée ; migration Postgres ; modification des fichiers partagés autrement que par ajout localisé en fin de bloc (`cmd/syncsave/main.go`, `cmd/syncsave-server/main.go`, `internal/server/api/api.go`, `internal/protocol/protocol.go`, `internal/client/daemon/daemon.go`, `internal/client/localapi/*.go`, `internal/client/servicetest/servicetest.go`, `internal/client/state/state.go`, les deux contrats YAML, `.github/workflows/ci.yml`) ; lancer `go test`, `go run` ou un binaire construit sur ce PC, ou contourner la règle Defender ; commiter, pousser, changer de branche.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E03-REQ-37 | RetroArch trouvé | appareil simulé `windows` (`{SYSTEMDRIVE}/RetroArch-Win64`), puis `linux` natif (`{XDG_CONFIG_HOME}/retroarch`), Flatpak, EmuDeck (Flatpak, `saves` en lien) | chaque Adaptateur RetroArch trouvé, méthode `auto` | aucun dossier : rien de trouvé, pas d'erreur |
| E03-REQ-38, E03-REQ-39 | même ROM, deux noms | Démon A `Jeu (USA).sfc` + `Jeu (USA).srm`, Démon B `jeu.sfc` + `jeu.srm`, même contenu de ROM | même clé (`snes`, empreinte, `retroarch-snes9x`, `battery`) ; la Version de A s'écrit dans `jeu.srm` de B | — |
| E03-REQ-39 | règles rcheevos | NES `NES\x1a`+12 octets+`abc` ; SNES 512 octets d'en-tête + 8192 octets ; GB `abc` | `900150983cd24fb0d6963f7d28e17f72` (NES, GB) ; MD5 du corps sans en-tête (SNES) ; sans en-tête : MD5 du fichier entier | ROM illisible : traitée comme introuvable |
| E03-REQ-40, INV-2 | voisins interdits | ROM, `system/bios.bin`, `X.state`, `X.state.auto`, liste de lecture près des `.srm` | la Version envoyée ne liste que `save.srm` | — |
| E03-REQ-41 | ROM introuvable | `.srm` sans ROM ni entrée de liste de lecture | Jeu `to_confirm`, `held: true`, `level: proposed` ; aucun `PUT /v1/blobs` pour lui | — |
| E03-REQ-42 | régions | `Jeu (USA).sfc` et `Jeu (Europe).sfc` de contenus différents, deux `.srm` | deux Jeux, deux Sauvegardes | — |
| E03-REQ-43 | `.srm` compressé | `.srm` brut, en-tête RZIP (`#RZIPv\x01#`, deflate), trame Zstandard (`28 B5 2F FD`) | les trois liés et envoyés ; octets écrits sur l'autre Démon identiques | — |
| E03-REQ-44 | famille par cœur | même ROM sous Snes9x (A) et bsnes (B), cœurs déclarés compatibles, puis catalogue sans ce groupe | une seule Sauvegarde ; puis deux clés distinctes, jamais synchronisées ensemble ; sur un seul Appareil, la Liaison du second cœur échoue `family_incompatible` | — |
| E03-REQ-45 | cœur inconnu | `saves/X.srm` à plat, ROM présente, aucune entrée de liste de lecture | Sauvegarde `to_confirm`, `held: true`, message `catalog.unknown_core` ; rien n'est envoyé ni écrit | — |
| E03-REQ-46, E03-REQ-47 | lien d'EmuDeck | `saves` → `Emulation/saves/retroarch/saves` (lien), Version reçue | sauvegarde trouvée dans la cible ; écrite dans la cible ; `saves` reste un lien vers la même cible | système sans liens symboliques : test sauté |
| INV-3 | non-écrasement | `.srm` modifié et non envoyé ; Tête d'un autre Appareil | aucune écriture ; la modification part ou ouvre un Conflit | — |
| contrôle | même nom, empreintes différentes | `jeu.sfc` de contenus différents sur A et B | deux Sauvegardes, aucune écriture croisée | — |

</intent-contract>

## Code Map

- `internal/core/adapters/adapters.go` -- `knownKeyFamilies`, `knownStrategies`, `Adapter.validate`, `validateLayout` (exige `{profile}`/`{title_id}` : contourner pour la nouvelle stratégie), `validateReach`, `validateGameNames` (dans `names.go`), `KeepsKeysOf`, `CanonicalTitle`. Tests : `adapters_test.go`, `names_test.go` (`mutate`, `compileSchema`).
- `catalog/v0/catalog.json` -- ajouter les Adaptateurs RetroArch après `lichii` (ordre gardé, `KeepsKeysOf`) ; garder `catalog_version` à 1 : de nombreux tests signent une version 2 « plus récente » que l'embarqué (`internal/catalogtest`, `catalog_test.go`, `TestReadHeader`). Chercher et adapter les tests qui figent la liste des Adaptateurs embarqués (messages « known: eden, lichii », nombre d'émulateurs, `Getenv` réel avec `HOME`).
- `contracts/catalog/adapter.schema.json` -- enums `key_family`, `translation_strategy`, champs `core_names`, `rom_extensions`, `rom_hash`, `game_names.rom-hash`.
- `internal/core/scope/scope.go` -- `deniedExtensions` : ajouter les extensions de ROM manquantes (voir Design Notes).
- `internal/core/version/version.go` -- `File.src` (chemin disque ≠ chemin du manifeste) déjà lu par `archiveFile` ; `Build`, `hashFile`, `ValidPath`. `WriteArchive`/`fsx.WriteArchiveFile` marchent tels quels avec un manifeste de `BuildFile`.
- `internal/core/fsx/fsx.go` -- modèle d'`Apply` (coffre, extraction voisine, second contrôle, mise de côté, renommage), `Recover`, `siblingName`, `vault`, préfixes. Ne pas changer `Apply`.
- `internal/core/detect/detect.go` -- `Detect`, `findRoot`, `Save`, `Emulator` ; brancher le balayage RetroArch par stratégie (nouveau fichier `retroarch.go`) ; l'émulateur RetroArch n'a pas de `Parents`.
- `internal/core/identity/identity.go` -- `Resolve` gère déjà `ROMHash` ; rien à changer.
- `internal/client/daemon/games.go` -- `evidence` (brancher `ROMHash`), `identities`/`identified.withheld` (cœur inconnu), `games()` (message), `ConfirmGame` (`MatchTitle` sur `title_pattern`).
- `internal/client/daemon/sync.go` -- `work.dir`, `collect` (≈l.434), `measure` (l.448), file d'envoi (`fsx.WriteArchiveFile`, l.894), `propagate` (`fsx.Apply`, l.1000), `statusOf` (l.1467), `ConfirmShrink` (l.1531) : chaque `saveDir` + `version.Build(dir, a.SavePatterns)` passe par un assistant qui choisit `BuildFile` pour une Sauvegarde d'un fichier.
- `internal/client/daemon/daemon.go` -- `detectRaw` (Env de `detect`), `saveDir`, `bind`, `chooseProfile` : ne pas modifier (fichier partagé) ; mettre les assistants dans `internal/client/daemon/retroarch.go`.
- `internal/client/daemon/{daemon_test.go,games_test.go,catalog_test.go}` -- `newFixtureWith(t, cat)`, `enroll`, `enrollToken`, `sync`, `state`, `fakeClock`, `servicetest.Token`/`Token2`.
- `internal/client/servicetest/servicetest.go` -- `Puts`, `Calls`, `Head`, `Version` ; lire une archive envoyée pour le test négatif (ajout localisé si un accès manque).
- `internal/e2e/{e2e_test.go,twodevices_test.go,games_test.go}` -- `startService`, `enroll`, `fakeClock`, `newDaemonClock` : modèle du test de bout en bout.
- `i18n/{en,fr,es}/catalog.json` -- ajouter `catalog.unknown_core` (argument `{ref}`, sans mot de marque).

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/romhash/romhash.go` (+ `romhash_test.go`) -- règles `plain`, `nes`, `snes`, plafond 64 Mio, MD5 hexadécimal minuscule -- E03-REQ-39.
- [x] `internal/core/scope/scope.go` (+ test) -- extensions de ROM ajoutées au refus -- INV-2.
- [x] `internal/core/adapters/adapters.go`, `names.go`, `contracts/catalog/adapter.schema.json`, `catalog/v0/catalog.json` (+ tests) -- stratégie, famille de clé, champs et validations, Adaptateurs RetroArch embarqués -- E03-REQ-37, E03-REQ-44, INV-2.
- [x] `internal/core/version/file.go` (+ test) -- `BuildFile` -- E03-REQ-40, E03-REQ-43.
- [x] `internal/core/fsx/file.go` (+ test) -- `ApplyFile`, `RecoverFile` -- E03-REQ-47, INV-3.
- [x] `internal/core/detect/retroarch.go`, `detect.go` (+ `retroarch_test.go`) -- balayage, listes de lecture, recherche et empreinte de ROM, liens -- E03-REQ-37, 38, 41, 42, 45, 46.
- [x] `i18n/{en,fr,es}/catalog.json` -- `catalog.unknown_core`.
- [x] `internal/client/daemon/retroarch.go`, `games.go`, `sync.go` (+ `retroarch_test.go`) -- Sauvegarde d'un fichier de bout en bout, identité par empreinte, cœur inconnu retenu, cache d'empreinte -- E03-REQ-38 à 47, INV-3.
- [x] `internal/e2e/retroarch_test.go` -- Verify du ticket sur le vrai Service.

**Acceptance Criteria:**
- E03-REQ-37: WHEN `syncsave scan` tourne sur un appareil où RetroArch est installé à un emplacement par défaut, the Daemon shall lister ses Adaptateurs avec la méthode `auto`, sans chemin saisi.
- E03-REQ-38, E03-REQ-39: WHEN deux Démons d'un même Joueur portent la même ROM sous deux noms, the Daemons shall exposer une seule Sauvegarde dont le `title_id` est l'empreinte rcheevos de la ROM.
- E03-REQ-40: WHEN une Sauvegarde RetroArch est envoyée, the Version shall ne contenir que `save.srm`.
- E03-REQ-41, E03-REQ-45: WHEN `syncsave games` liste une Sauvegarde RetroArch sans ROM ou sans cœur connu, the CLI shall l'afficher « to confirm » et retenue, et the Daemon shall ne rien envoyer pour elle.
- E03-REQ-47: WHEN une Version reçue s'écrit derrière le lien `saves`, the Daemon shall écrire dans la cible et laisser le lien en place, vers la même cible.
- Verify du ticket: WHEN le test e2e tourne dans la CI, the test shall montrer, avec le vrai Service, un Démon `windows` et un Démon `linux` EmuDeck dont les ROM portent deux noms : une seule Sauvegarde, la partie de l'un écrite chez l'autre derrière le lien, aucune ROM dans aucune Version.

## Implementation Notes

- **Aucun test n'a tourné sur ce poste** (règle Defender ASR). Vérifié ici : `gofmt -l`, `go vet ./...` pour `windows` et `linux`, `go mod tidy -diff`, `go mod verify`, `CGO_ENABLED=0 go build ./...` et les compilations croisées. Les tests nouveaux et adaptés tournent pour la première fois dans la CI.
- **Fichier partagé `daemon.go`** : une seule ligne modifiée, le littéral `detect.Env` de `detectRaw`, qui reçoit `HashROM: hashROM`. Le cache d'empreinte vit dans `internal/client/daemon/retroarch.go` : une variable de paquet protégée par son propre verrou, clé chemin, règle, taille et date de modification, vidée au-delà de 4096 entrées. Il est partagé par tous les `Ops` du processus, ce qui reste juste puisqu'un même fichier donne la même empreinte. Il n'utilise pas `o.mu`, que les appelants de la détection tiennent déjà. `saveDir` reste dans `daemon.go`, sans appelant : `spotOf` le remplace.
- **Reprise après plantage** : RetroArch n'a pas de `Parents`. `recoverFiles` (`daemon/retroarch.go`), appelée dans `run()` de `sync.go` juste après `detectRecovered`, fait tourner `fsx.RecoverFile` sur le dossier `saves` et ses dossiers par cœur. Un `.srm` mis de côté sans fichier à sa place est remis en place, puis la détection reprend. La cible vaut la Tête connue quand la Sauvegarde est détectée, sinon `""` (l'ancien fichier est gardé en orphelin). `Scan` et les commandes `games` ne font pas cette reprise : une sauvegarde dont le `.srm` est resté de côté n'y réapparaît qu'après la synchronisation suivante.
- **Règles ajoutées au Cœur, au-delà du plan** :
  - `retroarch_rom` ⇔ `rom-hash` dans les deux sens ;
  - `rom_hash` est obligatoire, même pour l'Adaptateur générique (`plain`) ;
  - un nom de cœur appartient à un seul Adaptateur, et il y a au plus un Adaptateur générique ;
  - un nom de cœur est un nom de dossier (1 à 64 caractères, sans espace aux bouts, sans `/ \ { }` ni caractère de contrôle) et ne doit pas atteindre la liste de refus (`validateReach` juge `saves/<cœur>`) ;
  - `KeepsKeysOf` refuse un changement de `rom_hash` ;
  - `CanonicalTitle` passe en minuscules pour `rom-hash`.
- **Balayage** :
  - les entrées cachées (commençant par `.`) du dossier `saves` sont ignorées, ce qui écarte les voisins `.syncsave-*` d'une écriture ;
  - un dossier de la liste de refus (`keys`…) n'est jamais lu ;
  - le dossier de contenu n'entre ni dans les liens ni dans les dossiers refusés ;
  - un fichier rangé par cœur l'emporte sur le fichier à plat du même jeu.
- **`refOf`** suit la règle du plan à la lettre : un `-` du nom est gardé tel quel, donc `Pokémon - X` donne `pok-mon---x`.
- **Démon** :
  - `ApplyFile` reçoit le même coffre `vault/<adaptateur>/<profil>/<jeu>` que `Apply` ;
  - `fsx.ErrNotFileVersion` est un échec d'écriture (`write_error`) ;
  - le message de `game_identity_fixed` dit désormais « read from its folder or its ROM ».
- **Tests adaptés au nouveau catalogue embarqué** :
  - `adapters_test.go` : `TestSaveFamily` attend les deux groupes RetroArch, et le cas « ajouté » de `TestKeepsKeysOf` ajoute son groupe au lieu de remplacer ceux qui existent ;
  - `cmd/catalog-tool/main_test.go` compte les Adaptateurs de l'embarqué plus un ;
  - `daemon/catalog_test.go` : la variante acceptée garde les groupes RetroArch.
- **Contrats YAML inchangés** : la description de `Message` dans `localapi-v1.yaml` ne cite que `catalog.unknown_title`, et la mettre à jour imposerait de régénérer le client de bureau. La clé `catalog.unknown_core` passe par le même champ `message`.
- `[HYPOTHÈSE : liste de cœurs, emplacements et groupes de compatibilité proposés, à confirmer par l'utilisateur]`.
- `[HYPOTHÈSE : le dossier de contenu n'est cherché que s'il est nommé, en chemin absolu existant (ou abrégé par RetroArch en `~/` ou `:/`), par `rgui_browser_directory` de `retroarch.cfg` ; profondeur 3, au plus 20000 entrées]`.
- `[HYPOTHÈSE : une Sauvegarde au cœur inconnu reste retenue même confirmée ; une sauvegarde à plat sans entrée de liste de lecture a un cœur inconnu, même si sa ROM est dans le dossier de contenu]`.
- `[HYPOTHÈSE : confirmer une Sauvegarde sans ROM la relie à son `ref` ; elle ne rejoint pas alors la Sauvegarde d'un Appareil qui a la ROM]`.
- `[HYPOTHÈSE : ROM d'un `.zip` hachée seulement si l'archive tient une seule ROM de l'Adaptateur ; `.7z` introuvable]`.
- `[HYPOTHÈSE : deux fichiers d'une même ROM sur un Appareil restent tous deux retenus, sans choix automatique]`.
- `[HYPOTHÈSE : une ROM de moins de 1 Kio après son en-tête est introuvable]`.
- `[HYPOTHÈSE : les sauvegardes `.bin` (cœurs qui n'écrivent pas de `.srm`) et les horloges `.rtc` ne sont pas couvertes par cette story]`.
- `[HYPOTHÈSE : le cache d'empreinte vit en mémoire seulement ; un redémarrage relit chaque ROM une fois]`.
- `[HYPOTHÈSE : sur un appareil sans liens symboliques, le test e2e garde un vrai dossier `saves` et ne vérifie pas le lien ; les tests du Démon et de detect qui portent sur le lien sont sautés]`.

## Plan Change Log

- 2026-12-09 : implémentation complète dans l'ordre du plan. Deux écarts au plan :
  - `daemon.go` reçoit une ligne modifiée (`HashROM` dans `detectRaw`) : le plan l'admet si l'Env ne peut pas être changé autrement ;
  - la reprise des fichiers est appelée dans `run()` de `sync.go`, et non dans `detectRecovered` (`daemon.go`, fichier partagé).
- 2026-12-10, correctif de la revue de suivi : la ligne de `detectRaw` (`daemon.go`) appelle désormais `o.detectEnv(st)` (`daemon/retroarch.go`), qui ajoute `Pinned` ; `state.go` reçoit `RetroArchFiles` en fin de structure ; contrat `localapi-v1.yaml` : descriptions de `catalog.duplicate_save` et `catalog.rom_found` (client de bureau à régénérer) ; CLI : états « several save files » et ligne `rom_found`.
- 2026-12-09, fusion dans `main` (après 3.3, 4.2, 4.4, 7.2 et 8.1) : conflits résolus en gardant les deux côtés. La règle de la 3.3 (une Sauvegarde dont le Jeu est sa propre référence prend sa clé même retenue) reste ; `coreUnknown` s'y ajoute. Les messages `catalog.confirmation_refused*` et `catalog.unknown_core` coexistent (i18n, contrat local, CLI). Client de bureau régénéré.

## Review Triage Log

- 2026-12-09, première revue, huit correctifs appliqués :
  - une entrée de liste de lecture ne devient la ROM que si l'extension de son contenu est dans `rom_extensions` ;
  - l'Adaptateur générique ne hache aucune ROM ;
  - le cœur d'une entrée se lit dans `core_path` (nom du fichier du cœur sans `_libretro…`), sinon dans `core_name` ; les noms de cœur se comparent sous `adapters.NormalizeCore` (minuscules, espace et `-` lus `_`) ;
  - `rgui_browser_directory` abrégé en `~/` ou `:/` est développé ;
  - `KeepsKeysOf` refuse un cœur retiré d'un Adaptateur ou déplacé vers un autre ;
  - la CLI montre `catalog.unknown_core` et l'état « held: core unknown, not synchronised » ;
  - les contrats nomment `catalog.unknown_core` et le fichier `save.srm` ;
  - le test d'archive porte sur une archive présente, et un test du Démon couvre la reprise d'un fichier mis de côté.
- 2026-12-10, revue de suivi (constats H1-H8, M1-M4, L1-L6), correctifs appliqués selon les décisions de l'orchestrateur :
  - ROM dans un `.zip` : hachée quand l'archive tient une seule ROM d'une extension de l'Adaptateur (`romhash/zip.go` : `ZipEntry`, `ArchivePath`, `SplitArchive`, noms d'entrée sûrs, lecture plafonnée) ; plusieurs ROM ou un `.7z` : introuvable ;
  - listes de lecture : `playlists/*.lpl`, `playlists/builtin/*.lpl` (historique, favoris), `playlist_directory` et son `builtin/` ; chemin d'entrée absolu obligatoire (un chemin relatif est ignoré) ; `savefile_directory` lu (`Emulator.SavesDir`, aussi pour la reprise) ; `sort_savefiles_enable` écarte la copie périmée de l'autre emplacement ;
  - `:/` n'est développé que pour le RetroArch portable de Windows (`retroarch.exe` à la racine) ;
  - un fichier déjà lié garde son Adaptateur et l'empreinte de sa ROM (`state.RetroArchFiles`, `detect.Env.Pinned`, `recordFiles`) quand son cœur ou sa ROM ne sont plus trouvés ;
  - doublons (deux fichiers d'une même ROM sur un Appareil) : détection garde les deux, le Démon les retient tous deux (`catalog.duplicate_save`) jusqu'à ce qu'il n'en reste qu'un ;
  - ROM ambiguë (plusieurs candidates de contenus différents, archive à plusieurs ROM) : introuvable ;
  - une Sauvegarde confirmée par son nom dont la ROM est trouvée ensuite suit la clé d'empreinte : sa base passe par `KeptBases` (`moveBase`), message `catalog.rom_found` ;
  - `KeepsKeysOf` refuse une extension de ROM retirée ; un groupe de familles compatibles ne mêle plus `retroarch_rom` et dossiers ;
  - ROM vide ou de moins de 1 Kio après son en-tête (`romhash.MinBytes`) : `ErrEmpty`, traitée comme introuvable ; ROM de test complétées à 1 Kio ;
  - `version.BuildFile` hache le fichier ouvert seulement s'il est celui vu par `Lstat` (`os.SameFile`) ;
  - cache d'empreinte jugé aussi par l'identité du fichier (`os.SameFile`, `ctime` sous Linux).

## Design Notes

**Contraintes d'exécution (impératives).** Racine : le worktree `C:\Users\AlexandreSarrazin\Documents\syncsave\.claude\worktrees\agent-a28bac579951de6d3` ; y écrire chaque fichier par un chemin absolu, rien ailleurs ; ne pas commiter. Une règle ASR bloque tout exécutable fraîchement compilé : ne lancer ni `go test`, ni `go run`, ni aucun binaire construit ici, et ne jamais contourner. Les tests tournent pour la première fois dans la CI (Linux et Windows) : les écrire complets, horloge simulée, sans attente réelle, et les relire avec soin. Toute édition contenant des `\` passe par Edit ou Write, jamais par un heredoc. Jamais d'échappement Unicode d'un caractère invisible dans du Go : `string(rune(0x…))`. Dans un test qui simule un autre `GOOS`, ne pas juger un chemin avec `filepath.IsAbs`. Ordre, arbre compilable à chaque étape : romhash → scope → adapters et catalogue → version → fsx → detect → i18n → Démon → e2e. Budget : environ 45 minutes ; si le temps manque, livrer dans cet ordre en gardant l'arbre vérifié et dire ce qui manque.

**Un Adaptateur par cœur.** AD-10 : la famille d'une sauvegarde RetroArch est celle de son cœur ; chaque cœur est donc un Adaptateur (`system`, `format_family`, `slot` propres), ce qui garde intacts `bind`, le choix du profil, les clés et la règle E02-REQ-32. Constantes : `KeyFamilyROMHash = "rom-hash"`, `StrategyRetroArchROM = "retroarch_rom"`. Champs nouveaux d'`Adapter`, `omitempty`, permis seulement avec cette stratégie : `CoreNames []string` (`core_names`, noms de cœur tels que RetroArch nomme le dossier de tri et le `core_name` des listes de lecture ; vide = Adaptateur générique des cœurs inconnus), `ROMExtensions []string` (`rom_extensions`, `^\.[a-z0-9]{1,8}$`, chacune refusée par `scope.Denied("x"+ext)`, sinon catalogue refusé), `ROMHash string` (`rom_hash` ∈ `plain`, `nes`, `snes`). Pour `retroarch_rom` : `save_layout` est le dossier des sauvegardes sous la racine, sans paramètre (`saves`) ; `profile_pattern` doit accepter `retroarch` (pseudo-profil `adapters.RetroArchProfile = "retroarch"`, seul profil rendu, choisi seul par `chooseProfile`) ; `title_pattern` vaut `^[0-9A-Za-z._-]{1,64}$` ; `save_patterns` `["*.srm"]` ; `KeyFamily` `rom-hash` obligatoire ; Adaptateur générique : `core_names` vide, `rom_extensions` vide permis. `validateReach` et `validateLayout` restent appliqués aux deux stratégies avec le gabarit adapté. `game_names["rom-hash"]` : identifiant `^[0-9a-f]{32}$`.

**Catalogue embarqué** (`catalog_version` reste 1, Adaptateurs après `lichii`). Racines : `windows` `{SYSTEMDRIVE}/RetroArch-Win64`, `{APPDATA}/RetroArch` ; `linux` `{XDG_CONFIG_HOME}/retroarch`, `{HOME}/.config/retroarch`, `{HOME}/.var/app/org.libretro.RetroArch/config/retroarch` (Flatpak, EmuDeck). Processus `retroarch.exe` / `retroarch`. Stabilité 5 s. Slot `battery`. Adaptateurs : `retroarch-snes9x` (`Snes9x`, `snes`, `retroarch-snes9x`, `.sfc .smc`, `snes`), `retroarch-bsnes` (`bsnes`, `snes`, `retroarch-bsnes`, idem), `retroarch-fceumm` (`FCEUmm`, `nes`, `.nes .fds`, `nes`), `retroarch-nestopia` (`Nestopia`, `nes`, idem), `retroarch-mgba` (`mGBA`, `gba`, `.gba`, `plain`), `retroarch-gambatte` (`Gambatte`, `gb`, `.gb .gbc`, `plain`), `retroarch-genesis-plus-gx` (`Genesis Plus GX`, `md`, `.md .gen .smd .sms .gg`, `plain`), puis `retroarch` générique (`system` `retroarch`, famille `retroarch-unknown`). `compatible_format_families` : `["retroarch-snes9x","retroarch-bsnes"]`, `["retroarch-fceumm","retroarch-nestopia"]`. `[HYPOTHÈSE : liste de cœurs, emplacements et groupes de compatibilité proposés, à confirmer par l'utilisateur]`. `scope.deniedExtensions` reçoit `.md .gen .smd .sms .gg .fds .pce .32x .a26 .a78 .lnx .ngp .ws .wsc .vb`.

**Empreinte** (`romhash`). `File(rule, path string) (string, error)` et `Sum(rule string, data []byte) string` : lit au plus `MaxBytes = 64 << 20` (règle rcheevos `MAX_BUFFER_SIZE`) ; `nes` saute 16 octets si le fichier commence par `NES\x1a` ou `FDS\x1a` ; `snes` saute 512 octets si `taille % 8192 == 512` ; `plain` hache tout ; MD5 en hexadécimal minuscule (32). Règle inconnue : erreur.

**Balayage** (`detect/retroarch.go`, choisi dans `Detect` par la stratégie). Racine par `findRoot` ; dossier des sauvegardes `S = racine/save_layout`, suivi même s'il est un lien (`os.Stat`) ; chaque chemin relatif jugé par `scope.Denied(path.Join(rootEnd, rel))` comme le balayage Switch. Listes de lecture : `racine/playlists/*.lpl`, JSON (`items[].path`, `items[].core_name`), fichier illisible ignoré (journal Warn sans chemin). Fichiers candidats, réguliers seulement : `S/<dossier>/*.srm` dont le dossier vaut un `core_names` (sans casse ; un dossier lien suivi) ; `S/*.srm` dont le cœur, lu dans l'entrée de liste de lecture de même nom de base, vaut un `core_names` (plusieurs cœurs différents ou `DETECT` : inconnu). L'Adaptateur générique prend les `.srm` à plat sans cœur connu d'aucun Adaptateur `retroarch_rom` du catalogue, et ceux d'un dossier qui n'est le cœur d'aucun d'eux. ROM : l'entrée de liste de lecture de même nom de base dont le fichier existe (chemin contenant `#` ou d'extension `.zip`/`.7z` : non hachée), sinon un fichier de même nom de base et d'extension de `rom_extensions` sous le dossier de contenu `rgui_browser_directory` de `racine/retroarch.cfg` (valeur absolue existante), profondeur 3, au plus 20000 entrées lues. Empreinte par `Env.HashROM` (nil : `romhash.File`). `Save` : `ProfileID` `retroarch`, `Dir` = dossier du `.srm` tel que trouvé (sous le lien), `File` = nom du `.srm` (champ nouveau, vide pour une Sauvegarde Switch), `ROMHash` (champ nouveau, vide si ROM introuvable ou illisible), `TitleID` = `ROMHash`, sinon `ref` tiré du nom de base (minuscules, toute suite hors `[0-9a-z._-]` → `-`, bouts `-` retirés, 64 caractères ; vide → `rom-` + 16 hex de SHA-256 du nom), `Key` avec la famille de l'Adaptateur. `Profiles` = `["retroarch"]` quand l'émulateur est trouvé ; aucun `Parents`. Un `TitleID` vu deux fois dans un même Adaptateur : la seconde Sauvegarde est écartée (journal Warn sans chemin). `[HYPOTHÈSE du ticket : ROM cherchée dans les listes de lecture et le dossier de contenu de la configuration seulement ; cœur lu dans le dossier de tri, sinon dans la liste de lecture]`. `[HYPOTHÈSE : ROM dans une archive, ROM N64 : traitées comme introuvables]`.

**Version d'un fichier.** `version.FileName = "save.srm"`. `BuildFile(dir, file, name string) (Manifest, error)` : manifeste vide si `dir/file` est absent ; refuse un fichier non régulier (lien compris) par `ErrInvalidPath` ; `scope.Denied(file)` → manifeste vide et `excluded` 1 ; sinon une entrée `Path: name`, `src: file`. Une Version reçue d'une Sauvegarde d'un fichier doit lister exactement `save.srm`.

**Écriture d'un fichier** (`fsx/file.go`). `FileParams{Dir, File, Name, ArchivePath, TargetID, ExpectID, VaultDir, MaxSize, IsRunning}`. `ApplyFile` : `real := filepath.EvalSymlinks(Dir)` (absent : `ErrAbsent`) puis tout se fait dans `real` (le lien n'est jamais renommé : E03-REQ-47) ; `RecoverFile(real, File, Name, TargetID)` ; contrôle du processus ; manifeste local par `BuildFile` ; égal à la cible : rien ; présent et ≠ `ExpectID` : `ErrLocalChanged` ; coffre de la Version locale (`vault`) ; extraction dans `real/.syncsave-new-<File>-<hex>` (`version.Extract`) qui doit ne contenir que `Name`, fichier régulier (sinon erreur `ErrNotFileVersion`, rien écrit) ; second contrôle du processus et du contenu ; si le fichier local existe, renommage en `real/.syncsave-old-<File>-<hex>`, mesuré de nouveau (différent : remis en place, `ErrLocalChanged`) ; renommage du nouveau fichier en `real/File` (échec : l'ancien est remis) ; suppression de l'ancien et du dossier voisin. `RecoverFile` : supprime les dossiers `.syncsave-new-<File>-<hex>` ; pour un `.syncsave-old-<File>-<hex>` : fichier absent → remis en place ; présent et égal à la cible → supprimé ; sinon renommé `.syncsave-orphan-<File>-<hex>`.

**Démon.** `daemon/retroarch.go` : `spotOf(found, b) (spot{dir, file string}, bool)` (même recherche que `saveDir`) ; `manifestOf(sp, a)` = `BuildFile(dir, file, version.FileName)` si `file != ""`, sinon `version.Build(dir, a.SavePatterns)`. `work` reçoit `file` ; `collect`, `measure`, `statusOf`, `ConfirmShrink` passent par eux ; `propagate` appelle `fsx.ApplyFile` quand `w.file != ""` (mêmes erreurs, même coffre `vault/<adapter>/<profile>/<title>`). `detectRaw` reste inchangé dans `daemon.go` : le cache d'empreinte passe par une variable de paquet ou par un champ d'`Ops` lu dans un `HashROM` posé dans un nouvel assistant que `detectRaw` n'appelle pas ; si l'Env ne peut pas être changé sans toucher `daemon.go`, ajouter à la fin de `detectRaw` une seule ligne et la consigner. Cache : `map[path]{size, modtime, hash}` sous `o.mu` (AD-05 le permet pour les ROM). `evidence` : `KeyFamilyROMHash` → `ROMHash = s.ROMHash`, sinon `Proposed = s.TitleID`. Adaptateur générique (`retroarch_rom` et `CoreNames` vide) : `identified.coreUnknown`, compté dans `withheld()` même après confirmation ; `games()` le montre `to_confirm`, `held`, `Message{Key: "catalog.unknown_core", Args: {"ref": ref}}`. `[HYPOTHÈSE : une Sauvegarde au cœur inconnu reste retenue même confirmée ; le joueur range les sauvegardes par cœur ou lance le jeu depuis une liste de lecture ; un choix du cœur viendra avec E04]`. `[HYPOTHÈSE : confirmer une Sauvegarde sans ROM la relie à son `ref` (nom de la ROM), ou à l'empreinte donnée par `--game-id` ; sans cela elle ne rejoint pas la Sauvegarde d'un Appareil qui a la ROM]`. Deux cœurs du même jeu sur un même Appareil : deux Adaptateurs, la règle E02-REQ-32 existante tranche.

**Tests à écrire** (noms indicatifs). `romhash` : `TestSumReferenceValues` (constantes MD5 ci-dessus), `TestSNESHeaderSkipped`, `TestCapAt64MiB` (lecteur synthétique, sans fichier de 64 Mio sur disque si possible), `TestUnknownRule`. `scope` : extensions ajoutées refusées. `adapters` : l'embarqué valide et contre le schéma ; refus d'une extension de ROM non refusée, d'un champ RetroArch sur `eden_profile_uuid`, d'un `rom_hash` inconnu ; `game_names.rom-hash`. `version` : `BuildFile` (absent, lien, nom canonique, octets RZIP et Zstandard intacts, `WriteArchive` puis `Extract` aller-retour). `fsx` : `ApplyFile` (écriture, base fausse → `ErrLocalChanged` sans écriture, coffre, Version à deux fichiers refusée, lien de dossier préservé sous Linux, reprise après plantage simulé par fichiers voisins). `detect` : `TestRetroArchFoundOnEachSystem` (Windows, Linux, Flatpak, EmuDeck), tri par cœur, liste de lecture, cœur inconnu → générique, ROM absente → `TitleID` `ref`, deux régions, `TitleID` en double écarté, voisins interdits jamais candidats. Démon (`servicetest`, horloge simulée, catalogue de test par `newFixtureWith`) : même ROM sous deux noms sur deux Démons → même Sauvegarde et écriture croisée ; ROM absente → retenue, aucun `PUT /v1/blobs` ; cœur inconnu → retenu ; `.srm` brut/RZIP/Zstandard aller-retour octet pour octet ; cœurs compatibles puis non ; lien préservé (sauté si `os.Symlink` échoue) ; non-écrasement INV-3 ; Version envoyée ne contient que `save.srm` ; même nom, empreintes différentes. e2e : `TestE2ERetroArchAcrossWindowsAndEmuDeck` (Verify du ticket).

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` et sur les nouveaux fichiers -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic (tests compris)
- `go mod tidy -diff` puis `go mod verify` -- expected: aucun écart ; all modules verified
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server`, puis `./cmd/syncsave` en linux/amd64 et en windows/amd64 -- expected: succès
- CI GitHub après la fusion (`go test` interdit sur ce PC) : jobs verts, dont les tests nommés ci-dessus -- expected: aucun `FAIL`

## Auto Run Result

- 2026-12-09, statut `in-review`. Implémentation complète, puis huit correctifs de la première revue (quick : 13 constats, dont 1 high, 3 medium et 9 low ; cinq rejetés avec leur raison, voir le rapport du constructeur).
- Vérification locale verte sur le worktree : `gofmt -l` vide, `go vet ./...` (hôte, `GOOS=windows`, `GOOS=linux`), `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...`, compilations croisées de `./cmd/syncsave-server` (linux/amd64) et de `./cmd/syncsave` (linux/amd64, windows/amd64).
- Aucun test n'a tourné ici (règle Defender) : ils tournent pour la première fois dans la CI après la fusion. Point sensible : l'analyse du catalogue embarqué, dont dépend presque toute la suite.
- Revue de suivi indépendante recommandée (risque élevé, tests jamais exécutés localement).
- 2026-12-10, revue de suivi corrigée (H1-H8, M1-M4, L1-L6, voir Review Triage Log). Tests nouveaux : `TestZipEntry`, `TestEmptyROM`, `TestHashSameFileRefusesAReplacedFile`, `TestRetroArchZipROM`, `TestRetroArchSavefileDirectory`, `TestRetroArchCoreFromHistoryAndPinned`, `TestRetroArchAmbiguousAndPinnedROM`, `TestRetroArchDuplicateTitle`, `TestRetroArchContentFolderForms`, `TestRetroArchDuplicateFilesAreHeld`, `TestRetroArchROMFoundAfterConfirmation`, cas ajoutés à `TestParseRejectsInvalidCatalogues` et `TestKeepsKeysOf`. Vérification locale verte (`gofmt -l`, `go vet` hôte et `GOOS=windows`, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...`) ; aucun test lancé ici (règle Defender), la CI les lance. Contrat local changé (descriptions seulement) : client de bureau à régénérer.
- Hypothèses à soumettre à l'utilisateur : liste des cœurs, emplacements et groupes compatibles ; ROM cherchée seulement dans les listes de lecture et `rgui_browser_directory` (archive et N64 : introuvables) ; cœur inconnu retenu même confirmé ; Sauvegarde sans ROM reliée à son `ref` ou à `--game-id` ; clé de Jeu = MD5 rcheevos, sans base No-Intro ni Redump embarquée ; un `.srm` supprimé n'est pas recréé et un Appareil qui n'a jamais joué ne reçoit rien (AD-07, INV-17).
