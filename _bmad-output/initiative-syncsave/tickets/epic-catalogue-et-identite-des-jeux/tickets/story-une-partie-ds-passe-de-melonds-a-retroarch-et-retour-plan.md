---
title: "Une partie DS passe de melonDS à RetroArch et retour"
type: feature
ticket: '7'
created: '2026-12-28'
status: built
baseline_revision: 'cf43a7d'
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
  - contracts/catalog/adapter.schema.json
  - AGENTS.md
warnings: []
deferred: ['.dsv de DeSmuME et DraStic : story 3.8']
---

<intent-contract>

## Intent

**Traces:** E03-REQ-58 à E03-REQ-64 ; INV-1, INV-2, INV-3, INV-4, INV-6, INV-9, INV-14 ; OKR-6

**Problem:** Aucun émulateur DS n'est au catalogue. melonDS range par défaut sa sauvegarde à côté de la ROM, dans un dossier plein de fichiers interdits.

**Approach:** Une stratégie `melonds_sav` lit les réglages de melonDS pour savoir où sont les sauvegardes ; une règle d'empreinte `nds` reprend celle de rcheevos ; les cœurs melonDS DS (`.srm`) et melonDS (`.sav`) de RetroArch partagent la famille de format `nds-raw-sram` avec melonDS.

## Boundaries & Constraints

**Always:** seul un `.sav` relié à une ROM DS est pris à côté des ROM ; octets jamais convertis ; un fichier vide n'est pas une partie ; écriture par `fsx.ApplyFile` (émulateur fermé, coffre, renommage).

**Never:** deviner un dossier que les réglages ne donnent pas ; lire `apps/android` ou `mobile/` ; convertir un `.dsv` ; publier un catalogue.

</intent-contract>

## Sources

Faits lus dans le code des projets le 2026-12-28, jamais de mémoire.

| Émulateur | Dossier et réglage | Nom | Contenu | Moment de l'écriture |
| --- | --- | --- | --- | --- |
| melonDS PC 1.1 [1][2][3] | `SaveFilePath` de `[Instance0]` dans `melonDS.toml` ; vide : dossier de la ROM. Réglages : dossier `portable` à côté de l'exécutable s'il existe ; sinon celui de l'exécutable sous Windows (`PORTABLE` actif par défaut), `~/.config/melonDS` sous Linux | nom de la ROM sans extension + `.sav` ; `.sav.2` pour une seconde instance | mémoire de la cartouche brute, sans en-tête ni pied, d'une taille fixée par le jeu : 512 o, 8, 64, 128, 256 ou 512 Kio, 1, 8, 16 ou 64 Mio ; complétée par `0xFF` | 2 s après la dernière écriture du jeu, en vidant puis réécrivant le fichier |
| melonDS Android 2.0.1 [4][5][6] | « Save next to ROM file » actif par défaut ; sinon « Save file directory » ; dossier privé de l'application si celui de la ROM est inconnu | nom du document de la ROM sans extension + `.sav` ; fichier vide créé au premier lancement | mêmes tailles et même remplissage : le code qui charge la mémoire est identique à celui de la 1.1, comme la liste des jeux (`ROMList.cpp`) | le même `SaveManager`, 2 s |
| Cœur melonDS DS [7][8] | dossier `saves` de RetroArch | `.srm`, écrit par RetroArch | la même mémoire brute ; RetroArch peut la compresser (`#RZIPv`), réglage inactif par défaut [9][10] | à la fermeture, ou à l'intervalle de RetroArch |
| Cœur melonDS [11] | dossier `saves` de RetroArch | `.sav`, écrit par le cœur | la même mémoire brute | 2 s |
| DeSmuME et son cœur [12] | dossier `Battery` ; `saves` pour le cœur | `.dsv` | données puis pied de 122 octets | en continu ; hors périmètre (3.8) |

1. https://github.com/melonDS-emu/melonDS/blob/1.1/src/frontend/qt_sdl/EmuInstance.cpp (`getAssetPath`, `loadROM`) et `SaveManager.cpp`
2. https://github.com/melonDS-emu/melonDS/blob/1.1/src/frontend/qt_sdl/main.cpp (`pathInit`) et `CMakeLists.txt` (`PORTABLE`)
3. https://github.com/melonDS-emu/melonDS/blob/1.1/src/NDSCart.cpp (`CartRetail`, tailles)
4. https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/java/me/magnum/melonds/impl/emulator/SramProvider.kt
5. https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/java/me/magnum/melonds/impl/SharedPreferencesSettingsRepository.kt (`getSaveFileDirectory`)
6. https://github.com/rafaelvcaetano/melonDS-android-lib/tree/654270ec019d7311366c5efc09bb1359e8c6223e/src (`NDSCart.cpp`, `ROMList.cpp`, `android/SaveManager.cpp`)
7. https://github.com/JesseTG/melonds-ds/blob/main/src/libretro/sram.cpp et `core/core.cpp`
8. https://github.com/libretro/libretro-core-info (`melondsds_libretro.info`, `melonds_libretro.info`)
9. https://github.com/libretro/RetroArch/blob/master/config.def.h (`DEFAULT_SAVE_FILE_COMPRESSION`)
10. https://github.com/libretro/libretro-common/blob/master/streams/rzip_stream.c
11. https://github.com/libretro/melonDS/blob/master/src/libretro/libretro.cpp et `src/NDSCart_SRAMManager.cpp`
12. https://github.com/TASEmulators/desmume/blob/master/desmume/src/mc.cpp

Empreinte : https://github.com/RetroAchievements/rcheevos/blob/develop/src/hash/rc_hash_rom.c (`rc_hash_nintendo_ds`). Emplacements : https://github.com/ScoopInstaller/Extras/blob/master/bucket/melonds.json ; https://github.com/microsoft/winget-pkgs/tree/master/manifests/m/melonDS/melonDS ; https://github.com/EmuDeck/emudeck-we ; https://github.com/flathub/net.kuribo64.melonDS

## Code Map

- `internal/core/detect/melonds.go` -- lecture des réglages, ROM candidates, sauvegardes.
- `internal/core/detect/retroarch.go` -- extension par cœur (`savedBy`, `coreOf`), fichier compressé (`Compressed`), `hashROMs` partagé.
- `internal/core/romhash/nds.go` -- règle `nds`, lue en un seul passage.
- `internal/core/adapters/{melonds.go,adapters.go,features.go}`, `catalog/v0/catalog.json`, `contracts/catalog/adapter.schema.json` -- stratégie, trois Adaptateurs.
- `internal/core/version/file.go` -- un fichier vide donne un manifeste vide.
- `internal/core/scope/scope.go` -- firmware, BIOS et NAND de la DS et de la DSi, save states `.ml0` à `.ml9`.
- `internal/client/daemon/{games.go,retroarch.go}`, `i18n/*/catalog.json` -- Sauvegarde compressée retenue, message `catalog.compressed_save` ; empreinte gardée si la ROM disparaît.

## Design Notes

- **Fichier vide.** La règle vaut pour toute Sauvegarde d'un seul fichier : le moteur traite le vide comme une absence, ce qui n'envoie rien et laisse arriver la partie du compte. Une Sauvegarde déjà synchronisée puis vidée est signalée (`shrink_unconfirmed`).
- **Compression.** Seule une famille lue aussi hors de RetroArch est concernée : les `.srm` compressés des autres systèmes passent toujours tels quels (E03-REQ-43).
- **Archives.** Un `.zip` d'une seule ROM DS est lu ; un `.7z` ou un `.nds.zst` ne l'est pas : la Sauvegarde est « à confirmer ».
- **Android.** Un dossier relié à la main sans réglages est pris comme dossier des sauvegardes ou des ROM : c'est tout ce que donne un dossier autorisé (10.4).
- **Bibliothèque ajoutée** : `github.com/BurntSushi/toml` (MIT, Go pur, sans dépendance) pour `melonDS.toml`.
- `[HYPOTHÈSE : catalog_version reste 1, aucun catalogue n'étant publié ; le premier publié portera 2]`.
- `[HYPOTHÈSE : version de développement 0.2.0-dev, puisque la 0.1.0 est publiée]`.
- Limites connues : deux copies d'un même jeu, l'une déchiffrée et l'autre non, ont deux empreintes ; un dossier de sauvegardes commun à melonDS et à RetroArch n'est pas traité à part ; un chemin relatif dans les réglages n'est pas suivi.

## Review Triage Log

### 2026-12-28 — Relecture légère par le constructeur
- `[high]` `[patch]` un `.srm` compressé par RetroArch aurait été écrit tel quel dans melonDS — retenu avec son motif.
- `[medium]` `[patch]` un même jeu ouvert sous deux cœurs qui n'écrivent pas la même extension perdait un fichier — `coreOf` préfère le cœur qui écrit cette extension.
- `[medium]` `[patch]` une écriture interrompue dans un dossier de ROM en `.zip` n'aurait pas été réparée — tous les dossiers de ROM sont notés dans `FileDirs`.
- `[medium]` `[patch]` un même dossier atteint par deux chemins aurait donné un faux doublon — comparé par son dossier réel.

## Verification

- `gofmt -l .`, `go vet ./...` (Windows et Linux), `go mod verify`, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...` : verts sur ce poste.
- Tests : dans la CI seulement (règle Defender).
