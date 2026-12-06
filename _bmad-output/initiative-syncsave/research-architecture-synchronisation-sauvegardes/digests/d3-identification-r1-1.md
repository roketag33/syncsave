---
dimension: d3-identification
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 19
---
# Digest d3-identification — round 1

Sources lues (8) : doc RetroAchievements « Game Identification » ; doc libretro « ROMs, Playlists, and Thumbnails » ; RetroArch `tasks/task_cloudsync.c` ; DuckStation `src/core/settings.cpp` et `src/core/settings.h` ; rcheevos `include/rc_hash.h` ; RomM `backend/handler/filesystem/roms_handler.py` ; Eden `docs/user/SyncthingGuide.md`. Les autres constats viennent d'extraits de résultats de recherche seuls. Ils sont marqués confiance basse et leur URL est donnée telle qu'elle apparaît dans les résultats.

## Constats

### A. Méthodes de hachage (RetroAchievements / rcheevos)

- **C1.** Pour beaucoup de systèmes, RetroAchievements identifie un jeu par le MD5 du fichier entier. D'autres systèmes ont une méthode propre. Pour l'arcade, l'empreinte est le hachage du nom de fichier sans extension, sensible à la casse : l'identité y dépend du nom du set, pas du contenu.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12 (la page indique « Last edited about 2 years ago », sans date exacte)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: la page donne « MD5 » pour de nombreux systèmes et des hachages « custom » pour d'autres. Pour l'Arcade, elle hache le nom sans extension (exemple galaga.zip).

- **C2.** NES : si le fichier commence par `NES\x1a`, les 16 premiers octets (en-tête iNES) sont ignorés, sinon tout le fichier est haché. FDS : même règle, 16 octets ignorés si le fichier commence par `FDS\x1a`.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: sections NES et FDS (signature testée, saut de 16 octets).

- **C3.** SNES : si la taille du fichier vaut un multiple de 8 Ko plus 512 octets, les 512 premiers octets (en-tête de copieur) sont ignorés. Sinon, tout le fichier est haché.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: section SNES, règle « taille ≡ 512 modulo 8 Ko ».

- **C4.** Atari 7800 : 128 octets d'en-tête ignorés si le fichier commence par `\1ATARI7800`. Atari Lynx : 64 octets ignorés s'il commence par `LYNX\0`. Sinon, le fichier entier est haché.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: sections Atari 7800 et Lynx.

- **C5.** Nintendo 64 : un `.z64` (big-endian) est haché tel quel. Un `.v64` (octets permutés) ou un `.n64` (little-endian) reçoit le MD5 de son équivalent big-endian. L'ordre des octets est donc normalisé, et un même jeu a la même empreinte quel que soit son format de dump.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: section N64 (z64 direct, v64/n64 convertis en big-endian avant le MD5).

- **C6.** PS1 : rcheevos lit `SYSTEM.CNF`, prend la ligne `BOOT=`, puis hache le chemin et le nom de l'exécutable de démarrage suivis de son contenu. PS2 : même méthode avec `BOOT2=`. PSP : contenu de `PSP_GAME/PARAM.SFO` suivi de `PSP_GAME/SYSDIR/EBOOT.BIN`. Ces méthodes lisent des fichiers précis du système de fichiers du disque, pas l'image entière.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: sections PlayStation, PlayStation 2 et PSP (la page écrit « PARAMS.SFO »).

- **C7.** GameCube : hachage de l'apploader puis de chaque segment DOL qu'il référence. Nintendo DS : en-tête de 0x160 octets, code de démarrage ARM9 et ARM7 (trouvés via les pointeurs de l'en-tête) et bloc icône/titre de 0xA00 octets. La page ne documente ni la Wii ni la 3DS.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: sections GameCube et Nintendo DS ; Wii et 3DS absentes.

- **C8.** Dreamcast : secteur 0 (signature « SEGA SEGAKATANA ») suivi de l'exécutable principal nommé dans l'en-tête de volume. Sega CD et Saturn : seuls les 512 premiers octets de la piste 0 sont hachés (signatures « SEGADISCSYSTEM » et « SEGA SEGASATURN »). PC Engine CD : 128 octets du secteur 1 suivis du code de boot.
  - source: https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: ≈2024-12
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: sections Dreamcast, Sega CD/Saturn et PC Engine CD.

- **C9.** rcheevos expose `rc_hash_generate_from_file(hash[33], console_id, path)`, `rc_hash_generate_from_buffer(...)` et une API d'itérateur (`rc_hash_initialize_iterator`, `rc_hash_iterate`) qui produit des empreintes candidates successives quand la console n'est pas connue. L'empreinte est une chaîne de 32 caractères hexadécimaux (MD5).
  - source: https://github.com/RetroAchievements/rcheevos/blob/HEAD/include/rc_hash.h
  - éditeur: RetroAchievements (rcheevos)
  - date_pub: 2025-08-14 (dernier commit sur le fichier)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: déclarations `RC_EXPORT` des fonctions `rc_hash_generate*`, `rc_hash_iterate` et `rc_hash_initialize_iterator`.

- **C10.** L'application hôte peut fournir son propre lecteur de disque via `rc_hash_cdreader` (callbacks `open_track`, `read_sector`, `close_track`, `first_track_sector`, `open_track_iterator`) et un lecteur de fichiers personnalisé. Il existe un lecteur CD par défaut (`rc_hash_get_default_cdreader`), mais l'en-tête ne dit pas quels formats il prend en charge (CHD ou non).
  - source: https://github.com/RetroAchievements/rcheevos/blob/HEAD/include/rc_hash.h
  - éditeur: RetroAchievements (rcheevos)
  - date_pub: 2025-08-14
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `typedef struct rc_hash_cdreader` et ses callbacks ; plusieurs anciennes fonctions `rc_hash_init_*` marquées « deprecated ».

- **C11.** Pour un contenu extrait d'un zip, l'API attend que l'hôte passe le contenu déjà décompressé (buffer) et un simple nom de fichier. La décompression est donc à la charge de l'intégrateur.
  - source: https://github.com/RetroAchievements/rcheevos/blob/HEAD/include/rc_hash.h
  - éditeur: RetroAchievements (rcheevos)
  - date_pub: 2025-08-14
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: d'après le commentaire de `rc_hash_initialize_iterator`, avec un buffer fourni, `path` peut être un simple nom (cas d'un fichier extrait d'un zip).

- **C12.** (Inférence de C6 à C10.) Pour les systèmes sur disque, l'empreinte RetroAchievements porte sur des secteurs ou des fichiers précis, lus par des callbacks que l'hôte peut remplacer. Elle devrait donc ne pas dépendre du conteneur (BIN/CUE, ISO, CHD…) si un lecteur adapté est fourni. Les sources ne l'affirment pas : c'est à vérifier par un test.
  - source: https://github.com/RetroAchievements/rcheevos/blob/HEAD/include/rc_hash.h ; https://docs.retroachievements.org/developer-docs/game-identification.html
  - éditeur: RetroAchievements
  - date_pub: 2025-08-14 / ≈2024-12
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: méthodes « boot exe / header » (C6 à C8) combinées à l'API `read_sector` (C10). Raisonnement, pas une affirmation des sources.

### B. Comment les outils existants identifient les jeux

- **C13.** Par défaut, le scanner de RetroArch est strict : le CRC du contenu ou le serial du disque doit correspondre à libretro-database. En scan « loose », un contenu sans correspondance reste jouable, mais peut manquer de vignettes et n'apparaît pas dans le menu Explore.
  - source: https://docs.libretro.com/guides/roms-playlists-thumbnails/
  - éditeur: libretro
  - date_pub: 2026-09-25 (date en pied de page, non présentée comme date de modification)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: section sur le scan automatique ; CRC ou serial doit correspondre aux bases existantes.

- **C14.** Champs d'une playlist `.lpl` : `path` (forme `archive.zip#fichier.ext` pour un fichier dans une archive), `label`, `core_path` et `core_name`, `crc32` (« CRC|crc », « serial|serial » ou `DETECT`) et `db_name` (ex. « Nintendo - Game Boy.lpl »). Une entrée est donc identifiée soit par un CRC32, soit par un serial.
  - source: https://docs.libretro.com/guides/roms-playlists-thumbnails/
  - éditeur: libretro
  - date_pub: 2026-09-25
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: description des champs de playlist.

- **C15.** La doc libretro déconseille de zipper le contenu sur disque pour RetroArch. Elle ne dit pas si le scanner calcule le CRC du fichier contenu dans une archive, ni comment il traite les en-têtes (NES, etc.).
  - source: https://docs.libretro.com/guides/roms-playlists-thumbnails/
  - éditeur: libretro
  - date_pub: 2026-09-25
  - consulté: 2026-12-06
  - confiance: haute (pour la recommandation ; l'absence d'information est elle-même un constat)
  - classe: pattern
  - appui: recommandation sur le contenu disque ; rien sur le CRC interne ni sur les en-têtes.

- **C16.** La synchro cloud de RetroArch n'identifie aucun jeu. Elle synchronise des répertoires entiers selon les réglages `cloud_sync_sync_*` : `config`, `saves` et `states` (réglage `cloud_sync_sync_saves`), `thumbnails`, `system`. Chaque fichier est repéré par son chemin relatif. L'outil tient un manifeste local (`manifest.local`) et un manifeste serveur, et calcule un MD5 par fichier, par blocs de 256 Kio. Deux appareils partagent donc une sauvegarde seulement si son chemin relatif, et donc le nom de fichier du contenu, est identique.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11 (dernier commit sur le fichier)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: blocs `if (settings->bools.cloud_sync_sync_saves)` et suivants ; appel `path_relative_to` ; `MANIFEST_FILENAME_LOCAL` ; `task_cloud_sync_md5_rfile`.

- **C17.** Conflits dans la synchro cloud RetroArch : la résolution a trois modes, 0 = aucun, 1 = keep_local, 2 = keep_server. Il existe un drapeau `destructive`, et une copie de secours remplace le renommage quand celui-ci n'atteint pas le dossier de sauvegarde (commit du 2026-11-09). Le code est activement maintenu (commits des 8, 9 et 11 novembre 2026).
  - source: https://github.com/libretro/RetroArch/blob/HEAD/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: champ `conflict_resolution` commenté « 0=none, 1=keep_local, 2=keep_server » ; historique des commits.

- **C18.** Pour chaque fichier, RomM calcule `crc_hash`, `md5_hash` et `sha1_hash`, et stocke aussi un `ra_hash` (empreinte RetroAchievements). Il détecte les CHD (`is_chd_file`), en extrait un `chd_sha1_hash` (`extract_chd_hash`, donc le SHA-1 stocké dans le CHD) et lit le contenu des archives 7z (`read_7z_archive_files`).
  - source: https://github.com/rommapp/romm/blob/HEAD/backend/handler/filesystem/roms_handler.py
  - éditeur: RomM (rommapp)
  - date_pub: 2026-12-05 (dernier commit sur le fichier)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: champs `crc_hash`, `md5_hash`, `sha1_hash`, `ra_hash` et `chd_sha1_hash` ; imports `extract_chd_hash`, `is_chd_file` et `read_7z_archive_files`.

- **C19.** RomM cumule aussi des empreintes au niveau du « ROM » sur tous ses fichiers (accumulateurs `rom_crc_c`, `rom_md5_h`, `rom_sha1_h`, en plus des empreintes par fichier). Cela gère des jeux en plusieurs fichiers. Constat tiré de la structure du code, pas de la documentation.
  - source: https://github.com/rommapp/romm/blob/HEAD/backend/handler/filesystem/roms_handler.py
  - éditeur: RomM
  - date_pub: 2026-12-05
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: classe dont `update()` alimente à la fois `md5_h`/`sha1_h`/`crc_c` et `rom_md5_h`/`rom_sha1_h`/`rom_crc_c`.

- **C20.** RomM 4.9.0 documente un « device sync protocol ». Le client envoie les métadonnées de ses sauvegardes, groupées par `rom_id`. Le serveur répond par un plan d'opérations : upload, download, conflict ou no-op. Trois modes existent, `pull_only`, `push_only` et `push_pull` (par défaut). Chaque appareil a son suivi (`device_syncs` avec `is_current` et `last_synced_at`). Seules les sauvegardes liées à un slot participent. Selon Grout, une sauvegarde n'est téléchargée que si la ROM est présente sur l'appareil. Ces endpoints sont apparus en 4.9.0-alpha.2, une pré-version.
  - source: https://docs.romm.app/4.9.0/developers/device-sync-protocol/ ; https://docs.rs/crate/romm-cli/0.40.0/source/docs/save-sync.md ; https://grout.romm.app/usage/save-sync/ ; https://danielcopper.github.io/decky-romm-sync/architecture/save-file-sync-architecture/
  - éditeur: RomM ; clients tiers (romm-cli, decky-romm-sync) ; Grout
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche seulement, page officielle non lue)
  - classe: pattern
  - appui: les extraits décrivent la négociation par `rom_id`, le plan d'opérations et les modes de synchro.

- **C21.** L'API ScreenScraper `jeuInfos.php` (v2 sous `/api2/`) accepte `crc`, `md5`, `sha1`, `romtaille` (taille en octets), `romnom` (nom de fichier), `systemeid` et `romtype`. Elle exige des identifiants développeur et un compte utilisateur. En 2024, des utilisateurs de Skyscraper ont signalé des recherches par checksum répondant « Rom not found ». Un message ultérieur indique qu'une recherche MD5 fonctionnait de nouveau ; la correction complète n'est pas établie.
  - source: https://retropie.org.uk/forum/post/106856 ; https://retropie.org.uk/forum/post/179458 (attribution exacte par message incertaine)
  - éditeur: forum RetroPie (communauté)
  - date_pub: inconnue (fil Skyscraper ; problème signalé en 2024)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: exemple d'URL `api2/jeuInfos.php?...&crc=...&systemeid=1&romtype=rom&romnom=...&romtaille=...` cité sur le forum.

### C. Normes de hachage (No-Intro / Redump / CHD)

- **C22.** Les checksums des DAT No-Intro NES sont calculés sans en-tête (sans les 16 octets iNES), selon le principe « une cartouche, un fichier ROM ». Un fichier d'en-têtes destiné à clrmamepro (header skipper) est fourni avec le DAT. Un dump avec en-tête ne correspond pas tant que l'en-tête n'est pas retiré.
  - source: https://forum.no-intro.org/viewtopic.php?p=18121 ; https://forum.no-intro.org/viewtopic.php?p=27202 ; https://github.com/emmercm/igir/discussions/347
  - éditeur: forum No-Intro ; projet igir
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: les extraits indiquent des checksums sans en-tête et l'échec des dumps avec en-tête sans retrait de l'en-tête.

- **C23.** `chdman info` affiche deux SHA-1 : l'un combiné (données et métadonnées), l'autre sur les seules données. Les métadonnées, et certaines versions de chdman, modifient le SHA-1 combiné. Un utilisateur libretro constate que le SHA-1 de la base RetroAchievements ne correspond ni au SHA-1 affiché par chdman, ni aux checksums des BIN extraits. Un CHD ne permet donc pas de comparer directement avec les hachages Redump par piste.
  - source: https://forum.mamedev.org/viewtopic.php?p=1622 ; https://forums.libretro.com/t/database-hashes-and-serials/44090 ; https://www.github.com/MetalSlug/MAMERedump
  - éditeur: forum MAME ; forum libretro ; projet communautaire
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: d'après les extraits, deux SHA-1 dans `chdman info` et des SHA-1 qui ne concordent pas.

### D. Clé des sauvegardes : nom de fichier ou identifiant interne

- **C24.** DuckStation propose six modes de carte mémoire par slot : `None`, `Shared`, `PerGame` (« Separate Card Per Game (Serial) »), `PerGameTitle` (« (Title) »), `PerGameFileTitle` (« (File Title) ») et `NonPersistent`. Par défaut, le slot 1 est en `PerGameTitle` et le slot 2 en `None`. Avec le réglage par défaut, le nom de la carte ne dépend donc pas du nom de fichier de l'image ; seul le mode « File Title » en dépend.
  - source: https://github.com/stenzek/duckstation/blob/HEAD/src/core/settings.cpp ; https://github.com/stenzek/duckstation/blob/HEAD/src/core/settings.h
  - éditeur: DuckStation (stenzek)
  - date_pub: 2026-12-04 (dernier commit sur settings.cpp ; settings.h lu sur la branche par défaut, date inconnue)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: tableaux `s_memory_card_type_names` et `s_memory_card_type_display_names` ; `DEFAULT_MEMORY_CARD_1_TYPE = MemoryCardType::PerGameTitle` ; `GetGameMemoryCardPath(serial, slot)`.

- **C25.** Eden, émulateur Switch de la famille yuzu, range les sauvegardes dans `nand/user/save/0000000000000000/<dossier de 32 hex>/<TitleID>`. Son guide Syncthing officiel fait synchroniser le dossier qui contient les dossiers TitleID. Il met en garde contre les conflits (copies `.sync-conflict` à nettoyer à la main) et contre la propagation des suppressions. Il couvre Windows et Linux ; le Steam Deck a un guide séparé ; Android n'est pas traité.
  - source: https://git.eden-emu.dev/eden-emu/eden/src/branch/master/docs/user/SyncthingGuide.md
  - éditeur: projet Eden
  - date_pub: 2026-09-01 (dernier commit 858f9e5, PR #4315)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: d'après le guide, ce dossier contient des sous-dossiers nommés par TitleID ; exemple `nand\user\save\0000000000000000\EC5737…7E`.

- **C26.** Chez Eden, les sauvegardes sont liées au profil utilisateur. Le dossier de 32 caractères hexadécimaux est vraisemblablement l'identifiant de profil, que le guide ne nomme pas (inférence). La v0.0.4-rc1 a corrigé « Open Save Data Location », qui ouvrait le mauvais dossier. Les notes de version préviennent aussi qu'un correctif de la gestion des profils peut faire perdre des sauvegardes (saves « orphelines »). La clé de chemin combine donc TitleID et un identifiant de profil propre à chaque installation.
  - source: https://newreleases.io/project/github/eden-emulator/Releases/release/v0.0.4-rc1 ; https://evilperson1337.notion.site/Importing-Saves-Into-Eden-2b057c2edaf681fe968df8d63821ccae
  - éditeur: notes de version Eden (miroir newreleases.io) ; guide communautaire
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: d'après les extraits, sauvegardes séparées par utilisateur, sauvegardes orphelines sans profil, et correctif de profil en v0.0.4-rc1.

- **C27.** Ryujinx range les sauvegardes dans `bis/user/save/<numéro séquentiel>`, par exemple `0000000000000026` sur une machine et `0000000000000003` sur une autre, et non sous le TitleID. Un même jeu a donc un chemin différent selon l'appareil, ce qui casse la synchro par chemin, comme le signale une issue.
  - source: https://github.com/Ryujinx/Ryujinx/issues/6806 (vu via redirect.github.com) ; https://pastebin.com/8Aj5yUnG
  - éditeur: dépôt Ryujinx (issue) ; script communautaire
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (extrait seulement ; impossible de vérifier si les forks actuels ont changé ce comportement)
  - classe: compat
  - appui: d'après l'extrait de l'issue, des dossiers numérotés aléatoirement qui diffèrent d'une machine à l'autre et cassent la synchro cloud.

- **C28.** PPSSPP range les sauvegardes dans `PSP/SAVEDATA` (dossier memstick). Chaque sauvegarde est un dossier dont le nom commence par l'ID du jeu, par exemple `ULUS1234501` pour la sauvegarde « 01 » de `ULUS12345`. La clé est donc l'ID, pas le nom du fichier ISO.
  - source: https://ppsspp.org/docs/troubleshooting/my-saves-wont-load
  - éditeur: PPSSPP (doc officielle)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (extrait d'une doc officielle, page non lue)
  - classe: compat
  - appui: d'après l'extrait, chaque sauvegarde a son propre dossier dans SAVEDATA, préfixé par l'ID du jeu.

- **C29.** Dolphin range les sauvegardes Wii sous `User/Wii/title/00010000/<ID hexadécimal>/data` (exemple `524d474a`). Pour la GameCube, en mode « GCI folder », présenté comme le mode par défaut, chaque jeu a un fichier `.gci` sous `<REGION>/Card A/`. La clé est donc un ID de jeu, pas le nom du fichier.
  - source: https://forums.dolphin-emu.org/Thread-user-folder-wii-savegames ; autres pages bugs.dolphin-emu.org (rapport exact non identifié pour l'exemple `524d474a` et pour « GCI par défaut »)
  - éditeur: forums et bug tracker Dolphin
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: un utilisateur trouve dans `User\Wii\title\00010000` des sauvegardes rangées sous forme d'IDs ; un rapport de bug montre `/title/00010000/524d474a/data/`.

- **C30.** PCSX2 garde les cartes mémoire dans le sous-dossier `memcards`. Une carte de type « dossier » avec l'option « Automatically manage saves based on running game » donne à chaque jeu sa propre carte. Le mode par défaut (fichier partagé ou non) et la clé exacte (serial ?) ne sont pas établis par ces extraits.
  - source: https://wiki.pcsx2.net/Memcard ; https://github-wiki-see.page/m/dragoonDorise/EmuDeck/wiki/PCSX2-QT
  - éditeur: wiki PCSX2 ; wiki EmuDeck (miroir)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits sur le dossier memcards et la gestion automatique par jeu en cours.

- **C31.** Côté RetroArch, la communauté rapporte que les sauvegardes (SRAM `.srm`) et les états portent le nom du fichier de contenu. Pour la synchro cloud, elle conseille d'avoir les mêmes noms de ROM sur tous les appareils et le même réglage « Sort Saves into Folders by Core Name ». Aucune doc officielle trouvée sur ce point.
  - source: https://retropie.org.uk/forum/post/21452 ; https://steamcommunity.com/app/1118310/discussions/0/7735567974669846016 (attribution par message incertaine)
  - éditeur: forum RetroPie ; discussions Steam (communauté)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: d'après les extraits, la sauvegarde doit porter le même nom que la ROM ; même nom de ROM conseillé sur tous les appareils.

- **C32.** Pour les ROM zippées, un rapport LaunchBox indique que la sauvegarde prend le nom du fichier contenu dans le zip, pas celui du zip. Ce comportement vient peut-être de l'extraction faite par LaunchBox et non de RetroArch : contradiction à lever.
  - source: https://forums.launchbox-app.com/topic/88732-save-files-being-named-incorrectly
  - éditeur: forum LaunchBox (communauté)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: d'après l'extrait, LaunchBox nomme la sauvegarde comme le fichier contenu dans le zip.

- **C33.** Le cœur Flycast (Dreamcast) nomme désormais ses sauvegardes d'après l'ID interne du jeu (GAME ID) et non plus d'après le nom du fichier ROM. Ce changement a cassé la reconnaissance des sauvegardes Flycast dans LaunchBox. La règle de nommage peut donc changer d'une version de cœur à l'autre.
  - source: https://feedback.launchbox-app.com/p/launchbox-save-management-no-longer-recognizes-flycast-saves-after-recent
  - éditeur: retours utilisateurs LaunchBox (communauté)
  - date_pub: inconnue (qualifié de « recent » par le titre)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: titre et extrait : LaunchBox ne reconnaît plus les sauvegardes Flycast, désormais nommées par GAME ID.

- **C34.** Switch : un exemple de l'outil NX-Update-Checker liste la mise à jour de Super Mario Odyssey sous `0100000000010800` (suffixe `800`). Cela suggère que l'ID d'une mise à jour dérive de l'ID du jeu de base. Aucune source primaire ne confirme la règle (base, mise à jour ou DLC).
  - source: https://gamebrew.org/wiki/NX-Update-Checker_Switch
  - éditeur: GameBrew (wiki communautaire)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: d'après l'extrait, exemple d'ignore-list : « Super Mario Odyssey Update » = 0100000000010800.

## Tableau récapitulatif

| système | identifiant interne (où le lire) | hash de référence (No-Intro / Redump / méthode RA) | sauvegarde nommée d'après le fichier ou un ID ? | claims |
|---|---|---|---|---|
| NES / FDS | aucun ID établi dans ce round | No-Intro : sans en-tête (basse) ; RA : 16 octets sautés si `NES\x1a` / `FDS\x1a` | RetroArch : nom du fichier (basse) | C2, C22, C31 |
| SNES | titre d'en-tête interne : non vérifié | RA : 512 octets sautés si taille ≡ 512 mod 8 Ko | RetroArch : nom du fichier (basse) | C3, C31 |
| N64 | ID cartouche : non vérifié | RA : MD5 de la forme big-endian (`.z64`) | RetroArch : nom du fichier (basse) | C5, C31 |
| Atari 7800 / Lynx | — | RA : 128 / 64 octets d'en-tête sautés | RetroArch : nom du fichier (basse) | C4 |
| Nintendo DS | code jeu de l'en-tête : non vérifié | RA : en-tête 0x160 + ARM9 + ARM7 + icône 0xA00 | RetroArch : nom du fichier (basse) | C7 |
| PS1 | serial (`SYSTEM.CNF`, ligne `BOOT=`) ; base RetroArch par serial | RA : chemin et contenu de l'exécutable de boot ; CHD ≠ hachages Redump (basse) | DuckStation : par titre (défaut), serial ou nom de fichier au choix | C6, C14, C23, C24 |
| PS2 | `SYSTEM.CNF` (`BOOT2=`) | RA : idem PS1 avec `BOOT2` | PCSX2 : carte dossier gérée selon le jeu en cours (basse) | C6, C30 |
| PSP | `PARAM.SFO` (ID type `ULUS12345`) | RA : `PARAM.SFO` + `EBOOT.BIN` | PPSSPP : dossier SAVEDATA préfixé par l'ID (basse) | C6, C28 |
| GameCube | ID à 6 caractères : non vérifié dans ce round | RA : apploader + segments DOL | Dolphin : `.gci` par jeu (basse) | C7, C29 |
| Wii | title ID (nom de dossier hexadécimal) | RA : non documenté | Dolphin : `Wii/title/00010000/<ID>` (basse) | C7, C29 |
| Dreamcast | GAME ID (IP.BIN, secteur 0) | RA : IP.BIN + exécutable principal | Flycast : GAME ID (basse, changement récent) | C8, C33 |
| Sega CD / Saturn / PCE CD | signature d'en-tête du disque | RA : 512 octets de la piste 0 / secteur 1 + boot | non étudié | C8 |
| Switch | TitleID (nom de dossier) ; MAJ = suffixe `800` ? (basse) | — | Eden : `…/<profil 32 hex>/<TitleID>` ; Ryujinx : numéro séquentiel propre à chaque machine (basse) | C25, C26, C27, C34 |
| Arcade | nom du set (fichier sans extension) | RA : hachage du nom de fichier | RetroArch : nom du fichier (basse) | C1 |
| Tous (synchro cloud RetroArch) | aucun | aucun (MD5 par fichier, pour détecter les changements) | chemin relatif dans `saves/`, `states/`… | C16, C17 |

## Pistes à suivre

- **RomM 4.9 « device sync protocol »** : lire la page officielle (docs.romm.app/4.9.x/developers/device-sync-protocol/). RomM gère déjà une synchro multi-appareils indexée par `rom_id`, avec plan d'opérations et conflits. C'est à la fois un concurrent direct et un backend possible. Questions : comment un appareil associe-t-il son fichier local à un `rom_id` (empreinte ou chemin) ? Quel est l'état de stabilité (alpha) ? Quels clients existent (Grout, decky-romm-sync, romm-cli) ?
- **rcheevos comme bibliothèque d'identification côté client** : lire `src/rhash/*.c`. Points à vérifier : formats gérés par le lecteur CD par défaut (BIN/CUE, ISO, CHD ?), traitement des `.m3u` et des jeux multi-disques, couverture Wii, 3DS et Switch, licence. Tester l'hypothèse C12 : même empreinte pour une image en CHD et en BIN/CUE.
- **Clés de chemin propres à chaque appareil chez les émulateurs Switch** : un profil UUID par installation (famille yuzu/Eden, C26) et un numéro de sauvegarde séquentiel (Ryujinx, C27). Il faudrait une table « TitleID + profil → chemin local » par appareil. Vérifier le comportement des forks actuels de Ryujinx et l'emplacement de cet index (fichier `imkvdb` ?, non vérifié).
- **DuckStation** : d'où vient le « Title » en mode PerGameTitle (base de jeux indexée par serial ?) et les jeux multi-disques partagent-ils une carte ? À lire : `src/core/system.cpp` et la base de jeux.
- **RetroArch, nommage des sauvegardes** : lire `runloop.c` et les fonctions de chemins pour connaître le nom de la sauvegarde pour `archive.zip#interne.ext` et pour une `.m3u`. Lever la contradiction C32 (comportement LaunchBox ou RetroArch).
- **CHD et Redump** : documentation officielle chdman (docs.mamedev.org/tools/chdman.html). Quel champ RomM extrait-il exactement (`extract_chd_hash` : SHA-1 des données ou SHA-1 combiné) ?
- **Dolphin** : confirmer le mode GCI par défaut, le nommage des `.gci` (code jeu et éditeur) et la vérification RVZ contre Redump. Hypothèse non vérifiée : le dossier hexadécimal des sauvegardes Wii (ex. `524d474a`) serait le code ASCII de l'ID de jeu (« RMGJ »).
- **Switch** : confirmer sur switchbrew comment les ID de mise à jour et de DLC dérivent de l'ID de base, et sous quel ID la sauvegarde est rangée.
- **ScreenScraper** : lire la doc officielle de l'API v2 (paramètres, quotas, fiabilité de la recherche par checksum après 2024).
- **Hasheous**, fournisseur de métadonnées de RomM, n'a pas été étudié : mode de lookup (MD5/SHA-1 ?) et couverture.

## Cherché sans trouver

- La doc RetroAchievements ne parle ni de CHD, RVZ, CSO/ZSO, PBP ou `.m3u`, ni de la Wii, de la 3DS, des ROM hacks ou des traductions. Elle n'affiche pas de date exacte (environ 2 ans).
- La doc libretro ne dit pas si le scanner calcule le CRC du fichier contenu dans un zip ou 7z, ni comment il traite les en-têtes NES, ni comment les sauvegardes sont nommées.
- Aucune page officielle RetroArch trouvée sur le nommage des sauvegardes (forums seulement).
- Pas de documentation officielle de l'API ScreenScraper dans les résultats (exemples de forum seulement).
- Pas de documentation officielle Ryujinx sur le nommage des dossiers de sauvegarde.
- Pas de source primaire sur la règle des ID Switch (base, mise à jour, DLC).
- Pas de documentation officielle No-Intro sur le header skipper (forums et outils tiers seulement).
- Non recherché, faute de budget, donc sans preuve et non affirmé : TITLE_ID PS3, title ID Vita, ID CUSA PS4, title ID 3DS, Wii U et Xbox 360 ; offsets du code jeu GBA et NDS, de l'ID cartouche N64 et du titre d'en-tête SNES/GB ; ID à 6 caractères de la GameCube (en-tête du disque).
- Non recherché : identification des jeux émulés par Playnite et ES-DE (gamelists par nom de fichier, scraping).
- Non établi : égalité des hachages Redump pour les formats RVZ, CSO/ZSO et PBP ; hachages Redump par piste.
