---
dimension: d1c-ports-chemins
round: 2
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 7
---
# Digest d1c-ports-chemins — round 2

Méthode : 8 fichiers lus via l'API GitHub (`gh`), sur les branches par défaut au 2026-12-06. Les arbres git n'ont servi qu'à la navigation. Les extraits de la recherche de code GitHub ne servent de preuve qu'à un seul endroit, signalé en confiance basse (C8). Les autres extraits figurent seulement dans les pistes.

## Constats

- **C1.** libultraship : `Ship::Context::GetAppDirectoryPath(appName)` fixe le dossier de configuration et de sauvegarde. Il renvoie, dans cet ordre :
  - Android → `SDL_GetAndroidExternalStoragePath()` ;
  - iOS → `$HOME/Documents` ;
  - macOS → `$SHIP_HOME` s'il est défini (avec développement de `~`) ;
  - Linux → `$SHIP_HOME` s'il est défini ;
  - build compilé avec `NON_PORTABLE` → `SDL_GetPrefPath(NULL, appName)`, avec le nom `"libultraship"` si `appName` est vide ;
  - sinon `"."`, c'est-à-dire le **répertoire de travail courant** du processus.

  Aucune branche n'est propre à Windows. Un build Windows portable écrit donc dans le répertoire courant, et non explicitement à côté de l'exe. C'est pareil sous Linux, AppImage comprise, quand `SHIP_HOME` n'est pas défini.
  - source: https://github.com/Kenix3/libultraship/blob/main/src/ship/core/Context.cpp
  - éditeur: Kenix3/libultraship (code source)
  - date_pub: 2026-09-02 (dernier commit de `main`, 759b13401c ; date propre au fichier non relevée)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: l. 318-364 : `#ifdef NON_PORTABLE … SDL_GetPrefPath(NULL, effectiveAppName.c_str()) … #endif` puis `return ".";`
  - recoupe le round 1 : confirmé (SHIP_HOME, PrefPath, Android) ; nouveau : le défaut portable est `"."`

- **C2.** Dans le même fichier, `GetAppBundlePath()` donne le dossier de l'exe : `GetModuleFileNameW` sous Windows, `readlink("/proc/self/exe")` sous Linux, le bundle principal sous macOS, `CMAKE_INSTALL_PREFIX` en `NON_PORTABLE`. Il ne sert qu'à localiser des ressources : `LocateFileAcrossAppDirs` essaie le dossier app, puis le dossier de l'exe, puis `./`. Le dossier app contient aussi la config, les journaux (`logs/<nom>.log`), l'archive principale et `mods/` par défaut. Conséquence déduite (inférence) : en build portable, lancer le jeu avec un autre répertoire de travail (frontal, raccourci) déplace les sauvegardes et la config. Un outil de synchro doit donc isoler les sauvegardes dans un dossier qui mélange plusieurs types de fichiers.
  - source: https://github.com/Kenix3/libultraship/blob/main/src/ship/core/Context.cpp
  - éditeur: Kenix3/libultraship
  - date_pub: 2026-09-02 (dernier commit de `main`)
  - consulté: 2026-12-06
  - confiance: haute (pour le code ; la conséquence est une inférence)
  - classe: compat
  - appui: l. 112-128 (`logs/`, config, `Game.Main Archive` = `GetAppDirectoryPath()`, `+ "/mods"`) ; l. 374-390 (`LocateFileAcrossAppDirs`)

- **C3.** libultraship émule l'EEPROM N64. `osEepromProbe` renvoie toujours `EEPROM_TYPE_4K`. La lecture et l'écriture portent sur une image brute de 512 octets dans `default.sav` (`GetPathRelativeToAppDirectory("default.sav")`). Si l'écriture est partielle, le code relit d'abord l'image, puis applique le bloc. Il réécrit ensuite les 512 octets avec `fopen(…, "wb")`. C'est un écrasement en place : pas de fichier temporaire, pas de renommage, pas de conversion d'ordre des octets dans cette couche.
  - source: https://github.com/Kenix3/libultraship/blob/main/src/libultraship/libultra/os_eeprom.cpp
  - éditeur: Kenix3/libultraship
  - date_pub: 2026-09-02 (dernier commit de `main`)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `GetPathRelativeToAppDirectory("default.sav"); FILE* fp = fopen(save_file.c_str(), "wb"); … fwrite(content, 1, 512, fp)`
  - recoupe le round 1 : nouveau

- **C4.** Inférence tirée de C1 et C3 : `default.sav` est demandé sans nom d'application. En build `NON_PORTABLE` sans `SHIP_HOME`, il irait donc dans `SDL_GetPrefPath(NULL, "libultraship")`. Ce dossier serait commun à tous les ports EEPROM packagés ainsi, avec un risque de collision entre jeux. Point non vérifié : la valeur par défaut du paramètre `appName` dans `include/ship/core/Context.h`, non lu.
  - source: https://github.com/Kenix3/libultraship/blob/main/src/ship/core/Context.cpp + https://github.com/Kenix3/libultraship/blob/main/src/libultraship/libultra/os_eeprom.cpp
  - éditeur: Kenix3/libultraship
  - date_pub: 2026-09-02
  - consulté: 2026-12-06
  - confiance: moyenne (inférence avec un maillon non lu)
  - classe: compat
  - appui: `effectiveAppName = appName.empty() ? "libultraship" : appName` (Context.cpp), et un appel à un seul argument (os_eeprom.cpp)

- **C5.** 2Ship2Harkinian (Majora's Mask) range ses sauvegardes dans `<dossier app>/saves/` (`GetPathRelativeToAppDirectory("saves", appShortName)`).
  - Il y a un fichier JSON par emplacement, `file<N>.json` (N commence à 1), et une copie de secours `file<N>backup.json`. Chaque fichier contient les clés `newCycleSave` et `owlSave`.
  - `global.json` ne sert plus qu'à une migration unique vers le fichier de config.
  - Un fichier illisible est renommé `<nom>_invalid_<horodatage unix>.json`.
  - Le JSON est indenté et versionné (`CURRENT_SAVE_VERSION = 8`, dossier `Migrations/`).
  - `SaveManager_WriteSaveFile` écrit directement le fichier final avec `std::ofstream`. Il n'y a ni fichier `.temp` ni renommage, contrairement à SoH au round 1.
  - source: https://github.com/HarbourMasters/2ship2harkinian/blob/develop/mm/2s2h/SaveManager/SaveManager.cpp
  - éditeur: HarbourMasters
  - date_pub: 2026-12-01 (dernier commit de `develop`, 99a989d7a6)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `return "file" + std::to_string(fileNum) + (isBackup ? "backup" : "") + ".json";`
  - recoupe le round 1 : nouveau. Le mécanisme de dossier est le même que pour SoH, mais le nom du dossier (`saves` contre `Save`), l'extension (`.json` contre `.sav`) et la stratégie d'écriture diffèrent.

- **C6.** Starship (Star Fox 64) et SpaghettiKart (Mario Kart 64) : aucun JSON visible, et le mécanisme n'est pas confirmé.
  - L'arbre de Starship contient `src/sys/sys_save.c`, `src/engine/fox_save.c` et `include/sf64save.h`, mais aucune implémentation `osEeprom*` propre. Ses appels EEPROM aboutiraient donc à libultraship (`default.sav`, C3).
  - SpaghettiKart embarque ses propres `src/os/osEepromLongRead.c`, `osEepromLongWrite.c`, etc., ainsi que `src/save.c`. Leur rôle dans le build PC n'est pas vérifié.
  - La recherche de code `"default.sav"` dans l'organisation HarbourMasters ne renvoie aucun fichier de ces deux dépôts.
  - source: https://github.com/HarbourMasters/Starship (arbre de `main`) ; https://github.com/HarbourMasters/SpaghettiKart (arbre de `main`)
  - éditeur: HarbourMasters
  - date_pub: 2026-09-15 (Starship, 3322643f0b) / 2026-10-22 (SpaghettiKart, ce0f9358f0)
  - consulté: 2026-12-06
  - confiance: basse (structure du dépôt seulement, fichiers non lus)
  - classe: compat
  - appui: liste des chemins git qui contiennent save/eeprom/sram
  - recoupe le round 1 : nouveau

- **C7.** sm64coopdx : `src/pc/ultra_reimplementation.c` remplace l'EEPROM par une image brute de 512 octets.
  - Lecture : `fs_open(SAVE_FILENAME)`, via le système de fichiers virtuel.
  - Écriture : `fopen(fs_get_write_path(SAVE_FILENAME), "wb")`, en relisant puis en modifiant l'image, comme libultraship (C3).
  - Un pointeur `gOverrideEeprom` permet de substituer une EEPROM en mémoire pour le jeu en réseau. Un extrait de `packet_join.c` montre que l'hôte relit ces 512 octets quand un joueur se connecte.
  - source: https://github.com/coop-deluxe/sm64coopdx/blob/main/src/pc/ultra_reimplementation.c
  - éditeur: coop-deluxe/sm64coopdx
  - date_pub: 2026-06-01 (dernier commit de `main`, 8cd6e5977d ; dépôt poussé le 2026-12-06 sur une autre branche)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: l. 155-165 : `u8 content[512] = { 0 }; … fopen(fs_get_write_path(SAVE_FILENAME), "wb"); … fwrite(content, 1, 512, fp)`
  - recoupe le round 1 : nouveau

- **C8.** Ce fichier s'appelle `sm64_save_file.bin` (`#define SAVE_FILENAME "sm64_save_file.bin"` dans `src/pc/fs/fs.h`). Ce nom n'a été vu que dans un extrait de la recherche de code GitHub. L'emplacement par OS (`fs_get_write_path`) n'a pas été lu.
  - source: https://github.com/coop-deluxe/sm64coopdx/blob/main/src/pc/fs/fs.h (extrait de recherche, fichier non lu)
  - éditeur: coop-deluxe/sm64coopdx
  - date_pub: inconnue (index de recherche de la branche par défaut)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: fragment `#define SAVE_FILENAME "sm64_save_file.bin"`

- **C9.** Perfect Dark (port fgsfdsfgs) : le README demande de placer la ROM `pd.ntsc-final.z64` dans un dossier `data`. Les exécutables `pd.pal.x86_64` et `pd.jpn.x86_64` attendent respectivement `pd.pal-final.z64` et `pd.jpn-final.z64`. En option, `pd.gbc` permet d'émuler le Transfer Pak. Le dossier `data` peut être déplacé vers `~/.local/share/perfectdark` (Linux) ou `~/Library/Application Support/perfectdark` (macOS). Le README ne parle pas des fichiers de sauvegarde.
  - source: https://github.com/fgsfdsfgs/perfect_dark/blob/port/README.md
  - éditeur: fgsfdsfgs/perfect_dark
  - date_pub: 2026-10-27 (dernier commit de la branche `port`, a4b58e6dd1)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: l. 71 : « you can move the data folder to `~/.local/share/perfectdark` on Linux or `~/Library/Application Support/perfectdark` on MacOS »
  - recoupe le round 1 : nouveau

- **C10.** Perfect Dark, `port/src/fs.c` : le dossier de sauvegarde est choisi ainsi.
  - `--savedir`, s'il est passé.
  - Sinon, avec `--portable`, le dossier de l'exe (`$E`).
  - Sinon, sous Linux et macOS : le répertoire courant si un fichier de config s'y trouve, à défaut le dossier personnel `$H` (`sysGetHomePath`, non lu).
  - Sinon, sur les autres plateformes (Windows) : le répertoire courant s'il est inscriptible, à défaut `$H`, avec un avertissement.

  Le dossier `data` est cherché dans `./data`, puis `$H/data`, sinon `$E/data`. Les dossiers retenus sont écrits dans le journal (`base dir: …`, `save dir: …`).
  - source: https://github.com/fgsfdsfgs/perfect_dark/blob/port/port/src/fs.c
  - éditeur: fgsfdsfgs/perfect_dark
  - date_pub: 2026-10-27 (dernier commit de `port`)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `// check if working directory is writable, otherwise default to homeDir`, puis `path = ".";` / `path = "$H";`
  - recoupe le round 1 : nouveau

- **C11.** MinUI (`minarch.c`) :
  - Les sauvegardes SRAM vont dans `<SDCARD>/Saves/<TAG>/<game.name>.sav`, l'horloge dans `…/<game.name>.rtc` (exemple en commentaire : `/mnt/sdcard/Saves/GB`). `game.name` est le nom de la ROM ; on ne sait pas s'il inclut l'extension. Ce même dossier est transmis aux cœurs libretro comme dossier de sauvegarde.
  - Les états vont dans `<SHARED_USERDATA>/<TAG>-<cœur>/<game.name>.st<slot>` (exemple : `/mnt/sdcard/.userdata/arm-480/GB-gambatte`).
  - La config va dans `USERDATA_PATH/<TAG>-<cœur>` (exemple : `/mnt/sdcard/.userdata/rg35xx/GB-gambatte`), le BIOS dans `<SDCARD>/Bios/<TAG>`.

  En résumé : sauvegardes rangées par système (TAG du dossier de ROMs), extension `.sav` et non `.srm`, états séparés et rangés par famille de plateforme.
  - source: https://github.com/shauninman/MinUI/blob/main/workspace/all/minarch/minarch.c
  - éditeur: shauninman/MinUI
  - date_pub: 2025-11-27 (dernier commit de `main`, dbf89435a5)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: l. 2942 `sprintf((char*)core.saves_dir, SDCARD_PATH "/Saves/%s", core.tag);` ; l. 386 `"%s/%s.sav"` ; l. 1988 `*out = core.saves_dir;`
  - recoupe le round 1 : nouveau

- **C12.** muOS (`share/emulator/retroarch/retroarch.default.cfg`, branche `main`) fixe ces valeurs :
  - `savefile_directory = "/run/muos/storage/save/file"` et `savestate_directory = "/run/muos/storage/save/state"` ;
  - `sort_savefiles_enable = "true"` et `sort_savestates_enable = "true"`, avec le tri par contenu désactivé ;
  - `savefiles_in_content_dir = "false"` ;
  - `savestate_auto_save = "true"` et `savestate_auto_load = "true"` ;
  - `autosave_interval = "60"` ;
  - BIOS dans `/run/muos/storage/bios`.

  Le chemin canonique actuel est donc `/run/muos/storage/save/file/<cœur>/`. Le tri par nom de cœur suit la sémantique RetroArch, non relue ici. Des fichiers `device/<modèle>/control/retroarch.device.cfg` existent ; ils peuvent surcharger ces valeurs et n'ont pas été lus.
  - source: https://github.com/MustardOS/internal/blob/main/share/emulator/retroarch/retroarch.default.cfg
  - éditeur: MustardOS (muOS)
  - date_pub: 2026-12-06 (dernier commit de `main`, 502a4cc33f)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: l. 3098 `savefile_directory = "/run/muos/storage/save/file"` ; l. 3141 `sort_savefiles_enable = "true"` ; l. 3102 `savestate_auto_save = "true"`
  - recoupe le round 1 : précise la contradiction. Il y a un seul chemin logique (`/run/muos/storage/…`) ; sa correspondance avec la carte SD physique n'est pas vérifiée.

## Tableau récapitulatif

**(1) Ports**

| port | fichier(s) et format | Windows | Linux / Steam Deck | macOS | Android | format indépendant de l'OS ? | compatible avec une sauvegarde d'émulateur N64 ? |
|---|---|---|---|---|---|---|---|
| libultraship (base commune) | — | `.` (répertoire courant), ou PrefPath si `NON_PORTABLE` (C1, C2) | `$SHIP_HOME`, sinon `.` ou PrefPath (C1) | `$SHIP_HOME`, sinon `.` ou PrefPath (C1) | stockage externe SDL (C1) | — | — |
| 2Ship2Harkinian | `saves/file<N>.json` (+ `file<N>backup.json`), JSON versionné (C5) | `<dossier app>/saves` (C1, C5) | idem (C1, C5) | idem (C1, C5) | idem (C1) | probable (JSON texte, non testé) | non vérifié : format JSON propre au port ; `BinarySaveConverter.cpp` existe mais n'a pas été lu |
| Starship, SpaghettiKart | probablement `default.sav`, image EEPROM 4K brute de 512 o (C3, C6 ; confiance basse) | `<dossier app>/default.sav` si le mécanisme est confirmé (C3, C6) | idem ; en `NON_PORTABLE`, risque de dossier partagé `libultraship` (C4) | idem (C1, C4) | idem (C1) | probable (octets bruts), non vérifié | non vérifié : 512 o correspond à une EEPROM 4 Kbit, mais l'ordre des octets n'est pas vérifié |
| sm64coopdx | `sm64_save_file.bin` (nom en confiance basse, C8), image EEPROM brute de 512 o (C7) | non trouvé | non trouvé | non trouvé | non trouvé (aucun dossier android dans l'arbre) | probable (octets bruts), non vérifié | non vérifié |
| Perfect Dark | non trouvé (C9) | `.` s'il est inscriptible, sinon `$H` ; dossier de l'exe avec `--portable` (C10) | `.` si une config y est présente, sinon `$H` (≈ `~/.local/share/perfectdark` d'après le README) (C9, C10) | idem (≈ `~/Library/Application Support/perfectdark`) (C9, C10) | non trouvé | non trouvé | non trouvé |

**(2) Firmwares**

| firmware | chemin des sauvegardes | organisation | source |
|---|---|---|---|
| MinUI | `<SDCARD>/Saves/<TAG>/<rom>.sav` (+ `.rtc`) ; états dans `<SDCARD>/.userdata/<plateforme>/<TAG>-<cœur>/<rom>.st<N>` | par système (TAG) ; états par TAG et cœur | C11 |
| NextUI | non trouvé (fork de MinUI, non vérifié) | — | non trouvé |
| muOS | `/run/muos/storage/save/file/<cœur>/` ; états dans `/run/muos/storage/save/state/<cœur>/` | par cœur (RetroArch), état automatique à la sortie | C12 |
| Onion OS | indice non vérifié : `/mnt/SDCARD/Saves/CurrentProfile/saves` | non vérifié | non trouvé (extrait de code, voir Pistes) |
| spruce | non recherché (budget) | — | non trouvé |
| Batocera | indice non vérifié : `/userdata/saves/` | non vérifié (round 1 : sauvegardes et états ensemble) | non trouvé (extrait de code, voir Pistes) |

## Pistes à suivre

- **Packaging réel des ports libultraship.** À lire : AppRun des AppImage, `Info.plist` ou lanceur macOS (qui définit `SHIP_HOME` ?), manifestes Flatpak, option CMake `NON_PORTABLE` dans chaque port. C'est ce packaging qui fixe le chemin effectif (C1, C4).
- **Confirmer `default.sav`.** À lire : `include/ship/core/Context.h` (valeur par défaut d'`appName`), `src/sys/sys_save.c` de Starship, `CMakeLists.txt` et `src/os/` de SpaghettiKart (C4, C6).
- **Compatibilité avec les `.eep` d'émulateur.** Vérifier l'ordre des octets de la structure de sauvegarde, pour `default.sav` comme pour `sm64_save_file.bin` (`src/game/save_file.c` de sm64coopdx). Lire aussi `src/pc/platform.c` (`sys_user_path`) de sm64coopdx pour l'emplacement par OS.
- **Onion.** Lire `static/configs/RetroArch/.retroarch/retroarch.cfg` du dépôt OnionUI/Onion. Indice tiré d'un extrait de recherche, non vérifié : `savefile_directory = "/mnt/SDCARD/Saves/CurrentProfile/saves"`, `savestate_auto_load = "true"`. L'option de tri par cœur reste à vérifier.
- **Batocera.** Indice non vérifié : `python-src/batocera-launch-libretro/batocera_launch_libretro/emulator.py` fixe `savefile_directory` et `savestate_directory` à `/userdata/saves/`. À confirmer dans le générateur libretro de configgen et dans le wiki, y compris l'existence d'un sous-dossier par système.
- **muOS.** Lire les scripts qui montent `/run/muos/storage` (SD1 ou SD2 ?), les surcharges `retroarch.device.cfg` et les chemins des émulateurs autonomes.
- **NextUI et spruce.** Confirmer le dépôt exact de NextUI et vérifier si les deux gardent le schéma `/Saves/<TAG>/` de MinUI.
- **Perfect Dark.** Trouver le code qui nomme les fichiers de sauvegarde (EEPROM et/ou Controller Pak), lire `port/src/system.c` pour `$H`, et consulter les issues GitHub.
- **Ghostship et PaperBoat (HarbourMasters).** `android/…/SaveStore.kt` et `src/port/data/Saves.cpp` citent `default.sav` (résultats de recherche, non lus). Ce serait la gestion Android des sauvegardes dans les ports récents.
- **Q5 (ES-DE Android, Daijishō).** Non traitée faute de budget.

## Cherché sans trouver

- **Fichiers de sauvegarde de Perfect Dark.** Le README n'en parle pas (seules occurrences : « Transfer Pak »). Les recherches de code `eeprom` et `osEepromLongWrite` dans le dépôt ne renvoient rien. Aucun fichier `*eep*`, `*pak*` ou `*save*` n'existe sous `port/`.
- **sm64coopdx.** Aucun chemin contenant `android` dans l'arbre de `main`, donc pas de build Android visible dans ce dépôt (absence faible). L'emplacement par OS n'a pas été lu (budget).
- **`"default.sav"` dans l'organisation HarbourMasters.** Aucun fichier de Starship, SpaghettiKart ou 2Ship. L'index de recherche est peut-être incomplet, et libultraship est hors de l'organisation.
- **NextUI.** La recherche `saves_dir Saves repo:LoveRetro/NextUI` ne renvoie rien ; le nom du dépôt ou l'index est incertain.
- **Compatibilité octet à octet avec les sauvegardes `.eep` d'émulateurs N64.** Aucun élément lu ne la démontre ni ne l'infirme, ni pour `default.sav` ni pour `sm64_save_file.bin`.
- **Valeur de `SHIP_HOME` fixée par les bundles macOS et les AppImage.** Non trouvée ; non cherchée faute de budget.
