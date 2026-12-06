---
dimension: d1a-retro
round: 2
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 17
---
# Digest d1a-retro — round 2

> Méthode : 8 fichiers sources lus via l'API GitHub (`gh`) sur la branche par défaut de chaque dépôt : RetroArch `runloop.c`, `config.def.h`, `configuration.c`, `frontend/drivers/platform_unix.c`, `frontend/drivers/platform_win32.c` ; PCSX2 `pcsx2/Pcsx2Config.cpp` ; PPSSPP `Core/System.cpp` (aucune correspondance) et `UI/NativeApp.cpp`. `runloop.c` et `config.def.h` ont aussi été relus au tag `v1.22.2`, sans être comptés à part. 8 recherches web ont été faites, mais seuls les extraits ont été vus (aucune page web ouverte) : tout constat qui en dépend est noté « basse ».

## Constats

### RetroArch (Q1)

- **C1.** Le nom de la sauvegarde en jeu est construit dans `runloop_path_set_names()` : `name.savefile = fill_pathname(runtime_content_path_basename, ".srm")`. De même, `.state` sert aux états et `.replay` aux films BSV. Cette règle ne s'applique pas si le chemin de sauvegarde est forcé (`RARCH_OVERRIDE_SETTING_SAVE_PATH`). `runtime_content_path_basename` vient de `runloop_content_basename()` : c'est le chemin du contenu tronqué au dernier point, donc le nom du fichier ROM sans son extension. La construction est la même dans la release v1.22.2.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/runloop.c (l. ~11917-11990) ; https://github.com/libretro/RetroArch/blob/v1.22.2/runloop.c (l. 4209-4212, 8146-8149)
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-12-05 (dernier commit du fichier, 6fb00a798f, branche par défaut) ; tag v1.22.2 du 2025-11-20
  - consulté: 2026-12-06
  - confiance: haute pour la construction. Non vérifié : la sémantique de `fill_pathname` (libretro-common, non lue) sur un nom déjà sans extension. Un nom contenant un point pourrait être tronqué une seconde fois (voir Pistes).
  - classe: compat
  - appui: commentaire « The extension-less path a content's saves are named after » ; appel `fill_pathname(..., runtime_content_path_basename, ".srm", ...)`.
  - recoupe le round 1 : nouveau (règle de nommage non trouvée au round 1) ; confirme `.srm` et `.state`.

- **C2.** Contenu dans une archive, si RetroArch est compilé avec `HAVE_COMPRESSION` et que le chemin a la forme `/chemin/comp.7z#jeu.ext` ou `/chemin/comp.7z#dossier/jeu.ext` : le nom de base retenu est `/chemin/jeu`. C'est le **nom du fichier interne** sans extension, placé dans le dossier de l'archive. Si le chemin du contenu est l'archive elle-même (sans `#`, par exemple un cœur qui ouvre le .zip lui-même), la même fonction donne le nom de l'archive sans extension. Non vérifié (content.c non lu) : le chemin transmis quand RetroArch extrait lui-même l'archive.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/runloop.c (fonction `runloop_content_basename`)
  - éditeur: libretro
  - date_pub: 2026-12-05
  - consulté: 2026-12-06
  - confiance: haute pour le cas `archive#interne` (code et commentaire) ; moyenne pour le cas sans `#` (le code est lu, mais l'appelant n'est pas vérifié)
  - classe: compat
  - appui: « The choice I take here is: /file/to/path/game as basename. »
  - recoupe le round 1 : nouveau

- **C3.** Playlists `.m3u` : runloop.c ne contient aucune occurrence de « m3u ». Le nom de sauvegarde dérive du chemin du contenu chargé, donc une .m3u chargée comme contenu donnerait `<nom de la playlist>.srm`. C'est une inférence non vérifiée : le code du contrôle de disque n'a pas été lu.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/runloop.c (grep « m3u » sans résultat)
  - éditeur: libretro
  - date_pub: 2026-12-05
  - consulté: 2026-12-06
  - confiance: basse (inférence)
  - classe: compat
  - appui: aucun traitement propre aux m3u dans les fonctions de nommage lues.
  - recoupe le round 1 : nouveau

- **C4.** Valeurs par défaut, dans `config.def.h` (l. 1160-1169) :
  - `DEFAULT_SORT_SAVEFILES_ENABLE true` et `DEFAULT_SORT_SAVESTATES_ENABLE true` ;
  - `DEFAULT_SORT_SAVEFILES_BY_CONTENT_ENABLE false` et `DEFAULT_SORT_SAVESTATES_BY_CONTENT_ENABLE false` ;
  - `DEFAULT_SAVEFILES_IN_CONTENT_DIR false` et `DEFAULT_SAVESTATES_IN_CONTENT_DIR false`.

  On retrouve les mêmes valeurs au tag v1.22.2 (l. 917-918, 924). `configuration.c` relie explicitement la clé `"savefiles_in_content_dir"` à `DEFAULT_SAVEFILES_IN_CONTENT_DIR` (l. 3020). Il déclare `"savefile_directory"` avec une valeur par défaut `NULL` (l. 2249). La clé littérale `"sort_savefiles_enable"` n'apparaît pas dans configuration.c. Le lien entre les clés `sort_*` et leurs macros est donc déduit des noms : runloop.c lit `settings->bools.sort_savefiles_enable`.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/config.def.h ; https://github.com/libretro/RetroArch/blob/HEAD/configuration.c ; https://github.com/libretro/RetroArch/blob/v1.22.2/config.def.h
  - éditeur: libretro
  - date_pub: config.def.h 2026-12-06 (commit 3b573c2cf7) ; configuration.c 2026-12-05 ; tag v1.22.2 du 2025-11-20
  - consulté: 2026-12-06
  - confiance: haute pour les valeurs des macros ; moyenne pour le lien entre les clés `sort_*` et leurs macros
  - classe: compat
  - appui: `#define DEFAULT_SORT_SAVEFILES_ENABLE true` … `#define DEFAULT_SAVEFILES_IN_CONTENT_DIR false`.
  - recoupe le round 1 : nouveau (comble le manque du round 1)

- **C5.** Calcul du dossier effectif dans runloop.c (l. ~12088-12215). La signature de la fonction n'est pas affichée ; ses paramètres sont `old_savefile_dir` et `old_savestate_dir`.
  1. Si `savefile_directory` est vide **ou** si `savefiles_in_content_dir` est vrai, le dossier du contenu est utilisé.
  2. Si un cœur est chargé (`library_name` non vide et différent de « No Core ») : `sort_savefiles_by_content` ajoute le nom du dossier parent du contenu, puis `sort_savefiles` ajoute `library_name`, le nom déclaré par le cœur.
  3. Si ce dossier ne peut pas être créé, RetroArch revient au dossier non trié.

  Les états suivent la même logique. Avec les valeurs de C4, une sauvegarde se trouve donc dans `<savefile_directory>/<library_name>/<nom ROM sans extension>.srm`.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/runloop.c
  - éditeur: libretro
  - date_pub: 2026-12-05
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « Set savefile directory if empty to content directory » ; « Append library_name to the save location ».
  - recoupe le round 1 : confirme « .srm dans savefile_directory » ; le sous-dossier par cœur est nouveau

- **C6.** Windows : le pilote frontal fixe `DEFAULT_DIR_SRAM` à `":\\saves"` et `DEFAULT_DIR_SAVESTATE` à `":\\states"`, via `fill_pathname_expand_special`. `configuration.c` applique ce défaut à `savefile_directory` s'il est non vide (l. 6653-6654). Par convention dans RetroArch, le préfixe `:` désigne le dossier de l'exécutable, mais la fonction d'expansion n'a pas été lue. Défaut attendu : `<dossier de RetroArch>\saves\<library_name>\`.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/frontend/drivers/platform_win32.c (l. 1336-1339) ; https://github.com/libretro/RetroArch/blob/HEAD/configuration.c
  - éditeur: libretro
  - date_pub: platform_win32.c 2026-11-24 ; configuration.c 2026-12-05
  - consulté: 2026-12-06
  - confiance: haute pour les chaînes littérales ; moyenne pour le sens du préfixe `:`
  - classe: compat
  - appui: `fill_pathname_expand_special(g_defaults.dirs[DEFAULT_DIR_SRAM], ":\\saves", ...)`.
  - recoupe le round 1 : nouveau

- **C7.** Linux natif (branche non-Android de platform_unix.c) :
  - `base_path` vaut `$XDG_CONFIG_HOME/retroarch` si la variable existe, sinon `$HOME/.config/retroarch`, sinon le chemin relatif `retroarch` ;
  - `DEFAULT_DIR_SRAM` vaut alors `base_path/saves` et `DEFAULT_DIR_SAVESTATE` vaut `base_path/states` (l. 3910-3913) ;
  - variantes de compilation : avec `RARCH_UNIX_CWD_ENV`, `base_path` est le dossier de travail courant (`getcwd`) ; avec `DINGUX`, il vient de `dingux_get_base_path()`.

  Défaut attendu : `~/.config/retroarch/saves/<library_name>/`.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/frontend/drivers/platform_unix.c (l. 3694-3716, 3910-3913)
  - éditeur: libretro
  - date_pub: 2026-12-05
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `strlcpy_lit(base_path + _len, "/.config/retroarch", ...)` ; `fill_pathname_join(g_defaults.dirs[DEFAULT_DIR_SRAM], base_path, "saves", ...)`.
  - recoupe le round 1 : nouveau ; confirme l'hypothèse `~/.config/retroarch` du brief

- **C8.** Android : `DEFAULT_DIR_SRAM` vaut `parent_path/saves` et `DEFAULT_DIR_SAVESTATE` vaut `parent_path/states`. `parent_path` dépend de l'état d'écriture détecté :
  - `INTERNAL_STORAGE_WRITABLE` donne `<stockage interne>/RetroArch` (cas le plus courant selon le commentaire) ;
  - `INTERNAL_STORAGE_APPDIR_WRITABLE` donne `internal_storage_app_path` (commentaire : seul `/sdcard/Android/data/com.retroarch` est inscriptible) ;
  - `INTERNAL_STORAGE_NOT_WRITABLE` donne `app_dir`.

  Une autre fonction obtient aussi `getExternalFilesDir(null)`, soit `/storage/emulated/0/Android/data/<package>/files` (selon le commentaire, le dossier que passait autrefois le lanceur Java). Le code ne dit pas quel build (site web ou Play Store) tombe dans quel cas.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/frontend/drivers/platform_unix.c (l. 1870-1884, 3536-3562)
  - éditeur: libretro
  - date_pub: 2026-12-05
  - consulté: 2026-12-06
  - confiance: haute pour la logique ; le lien entre build et cas n'est pas établi
  - classe: compat
  - appui: « only /sdcard/Android/data/com.retroarch is writable » ; « sdcard is writable, this should be the case most of the time ».
  - recoupe le round 1 : nouveau

- **C9.** Build Play Store ou build du site (extraits de recherche uniquement) :
  - la PR #16393 vise à abandonner la permission de stockage externe et à déplacer le dossier vers `/sdcard/Android/data/com.retroarch.aarch64/files/RetroArch`, en lien avec les mises à jour Play Store bloquées ;
  - un commit (1c18ae47eb) signale que le dossier RetroArch a changé d'emplacement et qu'on le trouve dans l'app Fichiers sous « RetroArch > User Data » ;
  - des guides tiers, non identifiés précisément, donnent `/storage/emulated/0/Android/data/com.retroarch/files/RetroArch/saves/` ;
  - un fil du forum Dolphin (date inconnue) affirmait que le Play Store en était resté à la 1.16, quand le site et F-Droid proposaient la 1.19.1.

  Le statut de fusion de la PR n'est pas vérifié.
  - source: https://www.github.com/libretro/RetroArch/pull/16393 ; https://www.github.com/libretro/RetroArch/commit/1c18ae47ebc6864ee6e7471ef7c077006f494a84 ; https://forums.dolphin-emu.org/Thread-proposing-a-workaround-for-scoped-storage (extraits)
  - éditeur: libretro (vu en extrait de recherche) ; forum Dolphin ; guides tiers
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait de la PR : déplacement vers le stockage propre à l'app ; extrait du commit : « RetroArch > User Data ».
  - recoupe le round 1 : la PR était déjà citée au round 1 ; sa fusion reste non vérifiée, mais le commit laisse penser qu'elle a été appliquée

- **C10.** Versions : l'API GitHub `releases/latest` renvoie `v1.22.2`, publiée le 2025-11-20. Les fichiers lus sur la branche par défaut ont pourtant des commits de fin novembre et début décembre 2026. Les comportements de C1 et C4 sont identiques dans les deux versions.
  - source: https://api.github.com/repos/libretro/RetroArch/releases/latest
  - éditeur: GitHub / libretro
  - date_pub: 2025-11-20
  - consulté: 2026-12-06
  - confiance: haute pour la métadonnée ; cela n'exclut pas des versions publiées hors de GitHub
  - classe: version
  - appui: `tag_name` v1.22.2, `published_at` 2025-11-20T03:12:17Z.

### PCSX2 (Q2)

- **C11.** Dossier de données hors mode portable et sans chemin personnalisé (`EmuFolders::SetDataDirectory`, `pcsx2/Pcsx2Config.cpp`) :
  - Windows : `Documents\PCSX2` (FOLDERID_Documents) ;
  - Linux et FreeBSD : `$XDG_CONFIG_HOME/PCSX2` si la variable contient un chemin absolu, sinon `~/.config/PCSX2` ;
  - macOS : `~/Library/Application Support/PCSX2`.

  Si `CustomDataPath` est défini, le dossier devient `<chemin>/PCSX2`. Les fichiers ini sont toujours dans `<DataRoot>/inis`.
  - source: https://github.com/PCSX2/pcsx2/blob/HEAD/pcsx2/Pcsx2Config.cpp (l. 2226-2300)
  - éditeur: PCSX2
  - date_pub: 2026-10-24 (dernier commit du fichier, branche par défaut)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « On Windows, use My Documents\PCSX2 to match old installs » ; `MAC_DATA_DIR[] = "Library/Application Support/PCSX2"`.
  - recoupe le round 1 : nouveau

- **C12.** Le mode portable s'active si `portable.ini` **ou** `portable.txt` existe dans le dossier du programme, ou si l'argument `-portable` est passé. DataRoot vaut alors le dossier du programme, complété par le chemin éventuellement écrit dans `portable.txt` (fichier vide : dossier du programme). Sous Linux, en mode portable avec la variable `APPIMAGE` définie, DataRoot vaut `<dossier de l'AppImage>/PCSX2`.
  - source: https://github.com/PCSX2/pcsx2/blob/HEAD/pcsx2/Pcsx2Config.cpp (l. 2205-2224, 2275-2292)
  - éditeur: PCSX2
  - date_pub: 2026-10-24
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « Check whether portable.ini/txt exists in the program directory » (le même commentaire cite l'argument `-portable`).
  - recoupe le round 1 : confirmé et précisé. Le round 1 citait portable.ini avec une confiance basse ; ce round ajoute portable.txt et `-portable`.

- **C13.** Cartes mémoire : leur dossier est `[Folders] MemoryCards`, par défaut `memcards`, relatif à DataRoot (l. 2308, 2334). Le nom de fichier par défaut de chaque emplacement vient de `FileMcd_GetDefaultName(slot)` (l. 1982). Le nom littéral qu'elle renvoie n'a pas été lu.
  - source: https://github.com/PCSX2/pcsx2/blob/HEAD/pcsx2/Pcsx2Config.cpp
  - éditeur: PCSX2
  - date_pub: 2026-10-24
  - consulté: 2026-12-06
  - confiance: haute pour le dossier ; le nom par défaut n'est pas vérifié
  - classe: compat
  - appui: `si.SetStringValue("Folders", "MemoryCards", "memcards");` ; `Mcd[slot].Filename = FileMcd_GetDefaultName(slot);`
  - recoupe le round 1 : « carte unique .ps2 de 8-64 Mo » et « cartes dossier isolées par jeu » non revérifiés

### PPSSPP (Q3)

- **C14.** Android (`UI/NativeApp.cpp`, NativeInit) : si `SYSPROP_ANDROID_SCOPED_STORAGE` est vrai, il n'y a pas de dossier par défaut et l'utilisateur choisit. Sinon, `memStickDirectory = external_dir`. Le fichier `memstick_dir.txt`, dans `internalDataDirectory`, mémorise le dossier choisi et prime si ce dossier existe. S'il est illisible sous stockage restreint, PPSSPP redemande un dossier. Ce fichier ne montre pas le seuil de version Android ou PPSSPP. Le guide officiel s'intitule « … on Android 11+ with PPSSPP 1.12+ » (titre vu en extrait seulement).
  - source: https://github.com/hrydgard/ppsspp/blob/HEAD/UI/NativeApp.cpp (l. 729-781) ; https://ppsspp.org/guide_storage.html (titre vu en extrait)
  - éditeur: PPSSPP (hrydgard)
  - date_pub: 2026-12-04 (dernier commit du fichier, branche par défaut)
  - consulté: 2026-12-06
  - confiance: haute pour le mécanisme ; basse pour le seuil de version
  - classe: compat
  - appui: « There's no sensible default directory. Let the user browse for files. »
  - recoupe le round 1 : confirmé (dossier choisi par l'utilisateur sur Android récent) ; le mécanisme `memstick_dir.txt` est nouveau

- **C15.** Autres plateformes, dans la même fonction :
  - macOS et iOS : `DarwinFileSystemServices::appropriateMemoryStickDirectoryToUse()` ;
  - Linux et autres bureaux non-Windows (branche `#else`) : `GetDefaultDesktopMemStickDirectory()` ;
  - Switch : `internalDataDirectory/config/ppsspp` ;
  - Windows : la branche est vide ici (« // ... »), la logique est ailleurs.

  L'option `--memstick` remplace la carte mémoire, configuration comprise. Les définitions des deux fonctions de défaut n'ont pas été lues. `Core/System.cpp` ne contient aucune logique `installed.txt` ou `memstick`.
  - source: https://github.com/hrydgard/ppsspp/blob/HEAD/UI/NativeApp.cpp (l. 795-825) ; https://github.com/hrydgard/ppsspp/blob/HEAD/Core/System.cpp (grep sans résultat)
  - éditeur: PPSSPP
  - date_pub: NativeApp.cpp 2026-12-04 ; System.cpp 2026-12-02
  - consulté: 2026-12-06
  - confiance: haute pour l'aiguillage par plateforme ; les chemins par défaut restent non résolus
  - classe: compat
  - appui: « --memstick replaces the memory stick, the config in it included ».
  - recoupe le round 1 : nouveau

- **C16.** Docs officielles (extraits seulement) :
  - la FAQ dit que, sous Windows sans installeur, la carte mémoire est le sous-dossier `memstick` du dossier PPSSPP, et qu'elle est dans `~/.config/PPSSPP/` sous Mac et Linux ;
  - la page de dépannage écrit `~/.config/ppsspp` ; la différence de casse compte sous Linux ;
  - une page « Save data and storage on Windows » existe ; le menu Paramètres > Système > « Show Memory Stick folder » ouvre le dossier.

  EmuDeck (source secondaire) donne pour le Flatpak `~/.var/app/org.ppsspp.PPSSPP/config/ppsspp/PSP`. Un conflit reste ouvert pour macOS : le code (C15) passe par une fonction propre à Darwin, alors que la FAQ dit `~/.config`.
  - source: https://ppsspp.org/docs/faq ; https://ppsspp.org/docs/troubleshooting/my-saves-wont-load ; https://www.ppsspp.org/docs/getting-started/save-data-and-storage-windows ; https://emudeck.github.io/emulators/steamos/ppsspp (extraits)
  - éditeur: PPSSPP ; EmuDeck
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait de la FAQ : « On Windows without installer, the memory stick is the "memstick" subdirectory ».
  - recoupe le round 1 : nouveau

### melonDS, mGBA, DeSmuME (Q4)

- **C17.** mGBA : selon une réponse de forum attribuée au développeur, les sauvegardes en jeu et les états vont par défaut dans le dossier de la ROM. Ce choix se modifie dans Settings > Paths. Le fil exact n'a pas été identifié parmi les résultats de forums.mgba.io. L'ID Flathub de mGBA n'a pas été trouvé.
  - source: résultats forums.mgba.io (https://forums.mgba.io/printthread.php?tid=470, tid=5719, tid=5776, tid=5836… ; fil exact non identifié, extraits)
  - éditeur: forum mGBA
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « by default put in the same directory as the ROM » ; modifiable via Settings > Paths.
  - recoupe le round 1 : nouveau

- **C18.** melonDS : seule la doc du cœur libretro (et non l'émulateur autonome) indique `*.sav` comme sauvegarde batterie. L'emplacement par défaut de la version autonome n'a pas été trouvé. ID Flathub : `net.kuribo64.melonDS`, d'après l'URL de la fiche Flathub vue dans les résultats.
  - source: https://docs.libretro.com/library/melonds_ds/ ; https://flathub.org/de/apps/net.kuribo64.melonDS (extraits)
  - éditeur: docs libretro ; Flathub
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « *.sav | Cartridge battery save ».
  - recoupe le round 1 : nouveau

- **C19.** DeSmuME :
  - les sauvegardes en jeu sont des `.dsv`, une par jeu, créée dès le lancement, rangées dans un dossier `Battery` ;
  - sous Windows, ce dossier `Battery` est dans le dossier de l'exécutable (les builds anciens ou portables utilisent `Saves`) ;
  - sous macOS, il se trouve dans `~/Library/Application Support/DeSmuME/Battery` ;
  - selon le forum DeSmuME, un .dsv remplacé pendant que l'émulateur tourne peut être ignoré.

  Sur Flathub, `org.desmume.DeSmuME` montre une version vieille d'environ 11 ans, marquée « unverified » et construite par la communauté.
  - source: https://www.ghacks.net/2020/05/12/how-to-import-saves-from-drastic-to-desmume-and-vice-versa/ ; https://www.pokemoncoders.com/where-does-desmume-store-save-files/ ; https://forums.desmume.org/viewtopic.php?id=12625 ; https://flathub.org/apps/org.desmume.DeSmuME (extraits)
  - éditeur: gHacks ; PokemonCoders ; forum DeSmuME ; Flathub
  - date_pub: 2020-05-12 (gHacks) ; autres inconnues
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait gHacks : dossier Battery dans le dossier de l'exécutable ; macOS `~/Library/Application Support/DeSmuME/Battery`.
  - recoupe le round 1 : nouveau (DeSmuME non couvert au round 1)

- **C20.** Steam Deck avec EmuDeck (source secondaire) : EmuDeck range les sauvegardes dans une arborescence commune `Emulation/saves/<émulateur>/…`, par exemple `Emulation/saves/melonds/saves` ou `Emulation/saves/mgba/saves`. Le wiki GitHub d'EmuDeck est signalé comme non maintenu.
  - source: https://emudeck.github.io/emulators/steamos/melonds/ ; https://github.com/dragoonDorise/EmuDeck/wiki/mGBA (extraits)
  - éditeur: EmuDeck
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: ecosystem
  - appui: « Saves: Emulation/saves/mgba/saves ».
  - recoupe le round 1 : nouveau

### Dolphin et DuckStation sous Linux et macOS (Q5)

- **C21.** Dolphin, d'après le guide officiel « Controlling the Global User Directory » (extrait) :
  - sous Linux, Dolphin suit la spécification XDG Base Directory ;
  - `~/.dolphin-emu` est utilisé s'il existe, ou pour les versions antérieures à 4.0-8143 ;
  - l'option `-u` et la variable `DOLPHIN_EMU_USERPATH` permettent de forcer le dossier ;
  - `portable.txt` est utilisable sous Linux depuis la 5.0-148.

  Les sous-dossiers XDG exacts et le chemin macOS n'apparaissent pas dans l'extrait.
  - source: https://de.dolphin-emu.org/docs/guides/controlling-global-user-directory ; https://central-new.dolphin-emu.org/docs/guides/controlling-global-user-directory (extraits, miroirs du site officiel)
  - éditeur: Dolphin Emulator Project
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait : `~/.dolphin-emu` reste prioritaire s'il existe, ou avant la 4.0-8143.
  - recoupe le round 1 : nouveau ; les constats Windows et Android du round 1 ne sont pas revérifiés

- **C22.** Dolphin en Flatpak : un Flatpak officiel a été annoncé en préparation en août 2024. EmuDeck place la configuration sous `~/.var/app/org.DolphinEmu.dolphin-emu`.
  - source: https://gamingonlinux.com/2024/08/gamecube-and-wii-emulator-dolphin-getting-an-official-flatpak-for-linux-and-steam-deck ; https://emudeck.github.io/emulators/steamos/dolphin (extraits)
  - éditeur: GamingOnLinux ; EmuDeck
  - date_pub: 2024-08 (GamingOnLinux) ; inconnue (EmuDeck)
  - consulté: 2026-12-06
  - confiance: basse ; l'annonce dépasse aussi le seuil de fraîcheur écosystème de 6 mois
  - classe: ecosystem
  - appui: extrait EmuDeck : `/home/deck/.var/app/org.DolphinEmu.dolphin-emu`.
  - recoupe le round 1 : nouveau

- **C23.** DuckStation sous Linux : une fiche Flathub `org.duckstation.DuckStation` existe, mais son statut actuel n'a pas été vu. L'AppImage des releases GitHub est la voie citée. En août 2025, GamingOnLinux rapporte que le développeur a menacé de retirer le support Linux ; un commentaire y déconseille le Flatpak. Les dossiers de données sous Linux et macOS n'ont pas été trouvés.
  - source: https://flathub.org/vi/apps/org.duckstation.DuckStation ; https://www.gamingonlinux.com/2025/08/developer-of-playstation-1-emulator-duckstation-threatens-removing-linux-support-entirely-but-not-yet/comment_id=281695 (extraits)
  - éditeur: Flathub ; GamingOnLinux
  - date_pub: 2025-08 (GamingOnLinux)
  - consulté: 2026-12-06
  - confiance: basse ; l'article dépasse aussi le seuil de fraîcheur de 6 mois
  - classe: ecosystem
  - appui: extrait : Flatpak déconseillé (limites de Flatpak, casse côté Flathub), AppImage recommandée.
  - recoupe le round 1 : nouveau ; les constats Windows du round 1 ne sont pas revérifiés

## Tableau récapitulatif

| Émulateur | Sauvegarde en jeu (format, clé de nommage) | Windows | Linux natif | Flatpak | macOS | Android | Portable / relocalisation |
|---|---|---|---|---|---|---|---|
| RetroArch | `.srm` (+ `.state`) = nom du contenu sans extension ; avec `archive#` : nom du fichier interne ; sous-dossier `<library_name>` par défaut (C1, C2, C4, C5) ; .m3u : inférence seulement (C3) | `<dossier RetroArch>\saves` via `":\saves"` (C6) | `$XDG_CONFIG_HOME/retroarch/saves` ou `~/.config/retroarch/saves` (C7) | non vérifié (dépend de `XDG_CONFIG_HOME` dans le bac à sable, cf. C7) | non trouvé | `<stockage interne>/RetroArch/saves`, ou dossier propre à l'app, ou `app_dir`, selon les droits d'écriture (C8) ; Play Store vs site : C9 (basse) | `savefile_directory`, `savefiles_in_content_dir`, `sort_savefiles*` (C4, C5) ; builds `RARCH_UNIX_CWD_ENV` / `DINGUX` (C7) |
| PCSX2 | carte `.ps2` dans `memcards/` ; nom par défaut fourni par `FileMcd_GetDefaultName` (non lu) (C13) | `Documents\PCSX2` (C11) | `$XDG_CONFIG_HOME/PCSX2` ou `~/.config/PCSX2` (C11) | non trouvé | `~/Library/Application Support/PCSX2` (C11) | non cherché | `portable.ini` / `portable.txt` / `-portable` ; AppImage en portable : `<dossier AppImage>/PCSX2` ; `CustomDataPath` ; `[Folders] MemoryCards` (C12, C13) |
| PPSSPP | `PSP/SAVEDATA/…` non vérifié | `memstick` à côté de l'exe sans installeur (C16, basse) ; logique Windows hors de NativeApp.cpp (C15) | `GetDefaultDesktopMemStickDirectory()` (C15) ; d'après les docs : `~/.config/ppsspp` (C16) | `~/.var/app/org.ppsspp.PPSSPP/config/ppsspp` (C16, basse) | conflit : fonction Darwin (C15) contre `~/.config/PPSSPP` dans la FAQ (C16) | dossier choisi par l'utilisateur sous stockage restreint, mémorisé dans `memstick_dir.txt` (C14) | `--memstick`, `memstick_dir.txt` (C14, C15) |
| melonDS | `.sav` (cœur libretro) (C18) ; version autonome non trouvée | non trouvé | non trouvé | `net.kuribo64.melonDS` (C18) ; chemin non trouvé | non trouvé | non cherché | EmuDeck : `Emulation/saves/melonds/saves` (C20) |
| mGBA | `.sav` à côté de la ROM par défaut (C17, basse) | à côté de la ROM (C17) | à côté de la ROM (C17) | ID non trouvé | à côté de la ROM (C17) | non cherché | Settings > Paths (C17) ; EmuDeck (C20) |
| DeSmuME | `.dsv` dans `Battery/` (C19) | `Battery` dans le dossier de l'exe (C19) | non trouvé | `org.desmume.DeSmuME` (paquet ancien) (C19) | `~/Library/Application Support/DeSmuME/Battery` (C19) | non cherché | non trouvé |
| Dolphin | constat du round 1 (GCI Folder) non revérifié | constat du round 1 non revérifié | XDG ; `~/.dolphin-emu` hérité (C21) | `~/.var/app/org.DolphinEmu.dolphin-emu` (C22) | non trouvé | constat du round 1 non revérifié | `-u`, `DOLPHIN_EMU_USERPATH`, `portable.txt` (C21) |
| DuckStation | constat du round 1 non revérifié | constat du round 1 non revérifié | AppImage (C23) ; dossier de données non trouvé | `org.duckstation.DuckStation`, statut incertain (C23) | non trouvé | non cherché | constat du round 1 (`portable.txt`) non revérifié |

## Pistes à suivre

- **PCSX2.** Lire `pcsx2/SIO/Memcard/MemoryCardFolder.cpp` et `MemoryCardFile.cpp`. Le premier donne la structure sur disque des cartes dossier ; si elle compte un sous-dossier par sauvegarde, une synchronisation par jeu devient possible. Le second donne le nom littéral de `FileMcd_GetDefaultName` et le filtrage éventuel des cartes dossier sur le jeu lancé.
- **RetroArch en Flatpak, sous macOS et dans les paquets.** Lire le manifeste Flathub `org.libretro.RetroArch` et la doc Flatpak (valeur de `XDG_CONFIG_HOME` dans le bac à sable), ainsi que `frontend/drivers/platform_darwin.m`. Vérifier aussi si des paquets (Flatpak, distributions, Steam) livrent un `retroarch.cfg` qui modifie `savefile_directory`.
- **RetroArch, cas limites du nommage.** Lire `libretro-common/file/file_path.c` (`fill_pathname`) pour savoir si un nom contenant un point, comme « Super Mario Bros. 3 (USA) », est tronqué une seconde fois avant `.srm`. Lire aussi `content.c`, pour le chemin transmis quand RetroArch extrait une archive, et le contrôle de disque, pour les .m3u.
- **RetroArch sur Android.** Vérifier le statut de fusion de la PR #16393 et le commit 1c18ae47eb. Lire le lanceur Java pour relier les builds Play Store et site aux cas `INTERNAL_STORAGE_*` et aux noms de paquet (`com.retroarch`, `com.retroarch.aarch64`).
- **PPSSPP.** Trouver la définition de `GetDefaultDesktopMemStickDirectory()`, la logique Windows (`installed.txt` ?), le défaut de `DarwinFileSystemServices` sur macOS et le nommage SAVEDATA (`Core/Dialog/SavedataParam.cpp`).
- **Dolphin et DuckStation.** Lire `Source/Core/UICommon/UICommon.cpp` (SetUserDirectory) pour la séparation config/data XDG et le chemin macOS de Dolphin. Lire le README ou le code de dossier de données de DuckStation. Vérifier l'état actuel de leurs Flatpaks sur Flathub.
- **melonDS et mGBA.** Confirmer par source primaire : `EmuInstance.cpp` (clé `SaveFilePath`) pour melonDS, `src/core/directories.c` (`savegamePath`) pour mGBA. Trouver aussi l'ID Flathub de mGBA.
- **EmuDeck et RetroDECK.** Leurs conventions (racine commune `Emulation/saves/…`, doc RetroDECK « Flatpak Directory Structure » vue dans les résultats) pourraient servir de racines de synchronisation naturelles sur Steam Deck.

## Cherché sans trouver

- **RetroArch :**
  - la clé littérale `"sort_savefiles_enable"` est absente de configuration.c (lien avec la macro déduit des noms) ;
  - runloop.c ne mentionne pas « m3u » ;
  - défaut macOS non trouvé (`platform_darwin.m` non lu, faute de budget) ;
  - chemin Flatpak non trouvé (aucune source primaire lue) ;
  - `.rtc` et `.stateN` non revérifiés.
- **PCSX2 :**
  - Pcsx2Config.cpp ne contient ni `McdFolderAutoManage` ni le nom littéral d'une carte (« Mcd00… ») ;
  - le filtrage des cartes dossier sur le jeu lancé n'est pas établi ;
  - chemin Flatpak `net.pcsx2.PCSX2` non trouvé.
- **PPSSPP :**
  - `Core/System.cpp` ne contient ni `installed.txt`, ni `memstick`, ni `InitSysDirectories` ;
  - la branche Windows de NativeApp.cpp est vide ;
  - les définitions des fonctions de défaut pour bureau et Darwin n'ont pas été lues ;
  - aucune preuve du nommage `PSP/SAVEDATA/<ID…>`.
- **Q4 et Q5 :** non trouvés ou établis seulement par extraits :
  - emplacement par défaut de melonDS autonome ;
  - chemin de DeSmuME sous Linux ;
  - ID Flathub de mGBA ;
  - dossiers de DuckStation sous Linux et macOS ;
  - sous-dossiers XDG exacts et chemin macOS de Dolphin.
- **Constats du round 1 non revérifiés ce round, faute de budget de sources :**
  - Dolphin : mode GCI Folder, chemin Wii `title/00010000/…`, passage à `%AppData%` à partir de la 5.0-18242, chemin Android à partir de la 5.0-15348 ;
  - DuckStation : passage à `%LOCALAPPDATA%`, `portable.txt`, cartes nommées d'après le titre ;
  - PCSX2 : carte unique `.ps2` de 8-64 Mo, cartes dossier isolées par jeu ;
  - RetroArch : `.rtc` et `.stateN`.
