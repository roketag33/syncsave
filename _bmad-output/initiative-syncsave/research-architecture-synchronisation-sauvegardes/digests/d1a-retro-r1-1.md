---
dimension: d1a-retro
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 19
---
# Digest d1a-retro — round 1

Note de méthode : 8 sources lues avec WebFetch (docs officielles, ou code source et README sur la branche master). Les constats marqués « basse » reposent seulement sur des extraits de résultats WebSearch (pages non lues) et restent à confirmer. Aucune page de doc officielle consultée n'affiche de date de mise à jour. Le code et les README ont été lus sur master le 2026-12-06. Les champs « appui » sont des paraphrases, sauf une citation courte (C1).

## Constats

### RetroArch

- **C1.** Dans le fichier de référence `retroarch.cfg` (master), `savefile_directory` est le dossier de toutes les sauvegardes en jeu `*.srm`, y compris les fichiers associés `.bsv`, `.rtc` et `.psrm`. `savestate_directory` reçoit les save states `*.state`. Les deux clés sont commentées (vides) par défaut, et les options explicites de la ligne de commande les remplacent.
  - source: https://raw.githubusercontent.com/libretro/RetroArch/master/retroarch.cfg
  - éditeur: libretro (projet RetroArch, GitHub)
  - date_pub: inconnue (branche master lue le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: commentaire « Save all save files (*.srm) to this directory. » (retroarch.cfg), suivi de la mention des fichiers liés .bsv, .rtc, .psrm.

- **C2.** Nommage des save states RetroArch :
  - emplacement 0 : `*.state` ;
  - autres emplacements : `$path%d`, soit le numéro d'emplacement en suffixe (par exemple `.state1`) ;
  - `savestate_auto_save` (false par défaut) écrit `$SRAM_PATH.auto`, rechargé au démarrage si `savestate_auto_load` est actif (true par défaut).

  Autres réglages : `autosave_interval` écrit la SRAM à intervalle régulier (en secondes ; désactivé par défaut), et `block_sram_overwrite` vaut false par défaut. Les save states sont donc des fichiers séparés des `.srm`.
  - source: https://raw.githubusercontent.com/libretro/RetroArch/master/retroarch.cfg
  - éditeur: libretro (GitHub)
  - date_pub: inconnue (master lu le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase des commentaires des blocs « State slots », savestate_auto_save/load, autosave_interval et block_sram_overwrite.

- **C3.** Le `retroarch.cfg` de référence ne contient **pas** les clés suivantes : `savefiles_in_content_dir`, `savestates_in_content_dir`, `sort_savefiles_enable`, `sort_savestates_enable`, `sort_savefiles_by_content_enable`, `sort_savestates_by_content_enable`. Il n'explique pas non plus comment le nom du `.srm` est tiré du nom du contenu. Ce fichier n'est donc pas une liste complète des options actuelles. Les noms exacts de ces clés, leurs valeurs par défaut et la règle de nommage n'ont pas été vérifiés dans le code à ce round.
  - source: https://raw.githubusercontent.com/libretro/RetroArch/master/retroarch.cfg
  - éditeur: libretro (GitHub)
  - date_pub: inconnue (master lu le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute (il s'agit seulement de l'absence de ces clés dans ce fichier)
  - classe: compat
  - appui: une recherche ciblée sur ces clés ne trouve rien. Seuls `$SRAM_PATH.auto` et `$path%d` touchent au nommage.

- **C4.** (basse) D'après la carte des menus XMB de la doc officielle, le menu « Saving » propose `Sort Saves into Folders by Core Name`, `Sort Save States into Folders by Core Name` et `Sort Saves into Folders by Content Directory` (extrait de recherche, page non lue). Sur le forum muOS, un utilisateur rapporte qu'avec l'option « by Content Directory » activée, ses sauvegardes restaient à la racine du dossier de sauvegarde, sans sous-dossiers. Le fil n'est pas résolu.
  - source: https://docs.libretro.com/guides/xmb-menu-map ; https://community.muos.dev/t/sort-saves-into-folders-by-content-directory-not-working-in-retroarch/1150
  - éditeur: libretro docs ; communauté muOS (forum)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits WebSearch uniquement.

- **C5.** (basse) Chemins historiques sous Android :
  - fils du forum libretro de 2016 à 2019 : par défaut, sauvegardes dans les données privées de l'appli (`/data/data/com.retroarch`, accès root nécessaire), avec comme alternatives `/storage/emulated/0/RetroArch/saves` ou `Android/data/com.retroarch/files/saves` ;
  - guide communautaire Joey's Retro Handhelds : `RetroArch/saves` et `RetroArch/states` sur le stockage interne.
  - source: https://forums.libretro.com/t/where-are-my-saved-games/5030 ; https://forums.libretro.com/t/default-savefiles-savestates-directories/13716 ; https://joeysretrohandhelds.com/guides/where-to-find-save-files-for-every-emulator-and-custom-firmware/
  - éditeur: forums libretro ; Joey's Retro Handhelds (site communautaire)
  - date_pub: 2016–2019 (forums) ; inconnue (guide)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits WebSearch. Ces informations sont anciennes et probablement périmées pour les versions actuelles.

- **C6.** (basse) Android et stockage restreint (scoped storage) :
  - un message du forum libretro indique que la version Play Store était bloquée en 1.16 alors que les versions du site et de F-Droid étaient en 1.19.1, faute de prise en charge du scoped storage ;
  - la PR GitHub #16393 proposait de déplacer le dossier RetroArch dans le stockage propre à l'appli, `/sdcard/Android/data/com.retroarch.aarch64/files/RetroArch`. Les utilisateurs auraient alors dû y copier leurs contenus. On ne sait pas si elle a été fusionnée.
  - source: https://github.com/libretro/RetroArch/pull/16393 ; forums.libretro.com (fil exact non identifié parmi les résultats, probablement https://forums.libretro.com/t/should-the-scoped-storage-problem-be-fixed-now/37877)
  - éditeur: libretro (GitHub) ; forums libretro
  - date_pub: inconnue (postérieure à la sortie de la 1.19.1 citée)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits WebSearch, pages non lues. Le nom de paquet `com.retroarch.aarch64` y apparaît à côté de `com.retroarch`.

### mGBA

- **C7.** Dossier de configuration de mGBA :

  | Plateforme | Dossier |
  |---|---|
  | Windows | `%APPDATA%/mGBA` |
  | macOS et *nix | `~/.config/mgba` (ou `$XDG_CONFIG_HOME/mgba`) |
  | 3DS, Switch, Wii | `/mGBA` |
  | Vita | `ux0:/data/mGBA` |

  La version portable range `config.ini` et `qt.ini` dans le dossier de l'exécutable. La FAQ ne précise ni l'emplacement par défaut des sauvegardes en jeu, ni leur extension, ni l'existence d'un `portable.ini`.
  - source: https://mgba.io/faq.html
  - éditeur: projet mGBA
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase de la section de la FAQ sur l'emplacement des réglages. Sous Windows, la FAQ conseille aussi de ne pas mettre jeux et sauvegardes sous Program Files.

- **C8.** mGBA n'a pas de version officielle pour Android ou iOS : selon la FAQ, aucun membre de l'équipe ne développe pour ces plateformes. Pour les autres systèmes, la FAQ renvoie au cœur libretro. Plateformes officielles : Windows 7+, macOS, Linux, BSD, 3DS, Switch, Wii, Vita.
  - source: https://mgba.io/faq.html
  - éditeur: projet mGBA
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: paraphrase des réponses de la FAQ sur Android/iOS et sur les systèmes supportés.

### melonDS

- **C9.** melonDS utilise des sauvegardes brutes (raw), compatibles avec la plupart des autres émulateurs. Il déduit le type de mémoire de sauvegarde de la taille du fichier, qui doit donc être exacte.
  - source: https://melonds.kuribo64.net/faq.php
  - éditeur: projet melonDS
  - date_pub: inconnue (la page mentionne la 0.9.1)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase de la FAQ sur la détection du type de sauvegarde.

- **C10.** Les save states melonDS des emplacements 1 à 8 sont placés à côté du fichier ROM (Shift+F1 à F8, ou Shift+F9 pour choisir le nom). L'option `Separate savefiles` redirige la sauvegarde normale vers un fichier séparé quand on charge ou crée un save state. La FAQ ne donne ni l'emplacement par défaut des sauvegardes en jeu, ni le nom du fichier de config, ni de mode portable. Les portages Android ne sont ni officiels ni supportés.
  - source: https://melonds.kuribo64.net/faq.php
  - éditeur: projet melonDS
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: moyenne (FAQ officielle mais peut-être datée par rapport aux versions 1.x)
  - classe: compat
  - appui: paraphrase des sections savestates et Android de la FAQ.

### DeSmuME

- **C11.** (indirect) Selon la FAQ melonDS, le `.dsv` de DeSmuME n'est pas un dump brut. Pour le convertir à la main, on supprime les octets en trop en fin de fichier jusqu'à obtenir une puissance de deux, puis on le renomme en `.sav`. DeSmuME peut aussi créer un fichier de la mauvaise taille : 256 Ko au lieu des 128 Ko attendus pour Pokémon Mystery Dungeon: Explorers of Sky. melonDS propose `Import savefile` depuis la 0.9.1. L'emplacement par défaut des `.dsv` n'a pas été trouvé.
  - source: https://melonds.kuribo64.net/faq.php
  - éditeur: projet melonDS (source tierce par rapport à DeSmuME)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: paraphrase de la section de la FAQ sur l'import de sauvegardes depuis d'autres émulateurs.

### DuckStation

- **C12.** Répertoire utilisateur de DuckStation selon le README (master). Les cartes mémoire et les save states y sont enregistrés par défaut.

  | OS | Répertoire |
  |---|---|
  | Windows | `AppData\Local\DuckStation` (anciennes installations : `Documents\DuckStation`) |
  | Linux | `$XDG_DATA_HOME/duckstation`, sinon `~/.local/share/duckstation` |
  | macOS | `~/Library/Application Support/DuckStation` |
  - source: https://raw.githubusercontent.com/stenzek/duckstation/master/README.md
  - éditeur: projet DuckStation (stenzek, GitHub)
  - date_pub: inconnue (master lu le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase de la section sur le répertoire utilisateur du README.

- **C13.** Mode portable de DuckStation : un fichier vide `portable.txt` placé dans le dossier de l'exécutable fait de ce dossier le répertoire utilisateur.
  - source: https://raw.githubusercontent.com/stenzek/duckstation/master/README.md
  - éditeur: projet DuckStation (GitHub)
  - date_pub: inconnue (master lu le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase du README.

- **C14.** Canaux de distribution de DuckStation :
  - Windows 10/11 x64 et ARM64, en installeur ou en zip ;
  - Linux en AppImage (x86_64, ARM32, ARM64) ;
  - macOS universel, 13.3 ou plus récent ;
  - Android sur Google Play, sans support ;
  - Flatpak : cité seulement comme ancien paquet, avec une procédure de migration de `~/.var/app/org.duckstation.DuckStation/config/duckstation` vers `~/.local/share`.

  Le README mentionne, sans détail, le changement automatique de carte mémoire pour chaque jeu et une carte partagée entre les disques d'un jeu multi-disques.
  - source: https://raw.githubusercontent.com/stenzek/duckstation/master/README.md
  - éditeur: projet DuckStation (GitHub)
  - date_pub: inconnue (master lu le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: paraphrase des sections téléchargements, migration et fonctionnalités du README.

- **C15.** (basse) Le réglage `Memory Card Type` se trouve dans Settings > Memory Card Settings, avec les choix `Separate Card Per Game` et `Shared Between All Games` (forum RetroPie). D'après un commit de DuckStation repris sur un miroir RetroDECK :
  - les modes « carte par jeu » écrivent dans le dossier `memcards` ;
  - un jeu multi-disques utilise une seule carte, sauf si la case correspondante est décochée ;
  - si le jeu n'a pas de code, DuckStation se rabat sur une carte partagée.

  Le type par défaut et la clé de nommage (titre ou serial) n'ont pas été trouvés.
  - source: https://retropie.org.uk/forum/post/277091 ; https://repo.retrodeck.net/Xargon/Duckstation/commit/74e455a5f7ef839619ebc4f1aa07048681b5d180
  - éditeur: forum RetroPie ; miroir Git RetroDECK du code DuckStation
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits WebSearch uniquement.

### PCSX2

- **C16.** Une carte mémoire « fichier » de PCSX2 est un fichier `.ps2` unique qui contient toutes les sauvegardes de la carte. Tailles disponibles : 8, 16, 32 ou 64 Mo ; 8 Mo est la plus compatible. PCSX2 fournit deux cartes virtuelles.

  Les cartes « dossier » (Folder Memory Cards) rangent les sauvegardes dans un dossier du système hôte. L'extrait de recherche de la même page cite deux avantages : capacité pratiquement illimitée, et copie ou suppression facile d'une sauvegarde isolée. Leurs données sont isolées : le navigateur du BIOS ne les affiche que via System > Change Disc, en choisissant le jeu. Certains jeux ne les supportent pas.
  - source: https://pcsx2.net/docs/configuration/memcards/
  - éditeur: projet PCSX2 (doc officielle)
  - date_pub: inconnue (page signée « Last updated by TheTechnician27 », sans date)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase des sections sur les cartes fichier et les cartes dossier de la page.

- **C17.** Le dossier par défaut des cartes mémoire s'appelle `memcards` et se trouve dans le répertoire de données (accessible via Tools > Open Data Directory ou Settings > Memory Cards > Browse). La page ne donne aucun chemin par OS, aucun nom de fichier par défaut (`Mcd001.ps2` non confirmé), aucune option de carte par jeu et aucun mode portable.
  - source: https://pcsx2.net/docs/configuration/memcards/
  - éditeur: projet PCSX2 (doc officielle)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute (pour ce que dit la page)
  - classe: compat
  - appui: paraphrase de la section de la page sur l'emplacement des cartes.

- **C18.** (basse) Mode portable de PCSX2 : un fichier vide `portable.ini` à côté de `pcsx2.exe`. Un forum renvoie pour cela à la doc officielle `pcsx2.net/docs/post/general/#portable-mode`, non lue. Sans ce fichier, les données vont dans le dossier Documents sous Windows (selon d'anciens messages de forum).
  - source: https://forums.pcsx2.net/Thread-Anyway-to-stop-automatic-folder-creation-in-My-Documents?pid=255163 (et autres fils du forum PCSX2)
  - éditeur: forums PCSX2
  - date_pub: inconnue (fils anciens)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits WebSearch uniquement.

### PPSSPP

- **C19.** PPSSPP simule la Memory Stick par un dossier qui contient `PSP/`. Les vraies sauvegardes PSP vont dans `PSP/SAVEDATA`, les save states dans `PSP/PPSSPP_STATE`. La FAQ ne décrit pas comment les sous-dossiers de SAVEDATA sont nommés.
  - source: https://www.ppsspp.org/docs/faq/
  - éditeur: projet PPSSPP (doc officielle)
  - date_pub: inconnue (pied de page 2012–2026)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase de la réponse de la FAQ sur la Memory Stick.

- **C20.** Emplacement de la Memory Stick :

  | Plateforme | Emplacement |
  |---|---|
  | Windows | dossier `memstick` dans le dossier de PPSSPP, ou dans Documents |
  | Mac/Linux | `~/.config/ppsspp` (certaines distributions le placent ailleurs) |
  | Android, anciennes versions | `/PSP` à la racine du stockage partagé |
  | Android 11+ avec PPSSPP 1.12+ | emplacement configurable |

  Sur ordinateur, à partir de la 1.12, Settings/System > Open Memstick Folder ouvre ce dossier.
  - source: https://www.ppsspp.org/docs/faq/
  - éditeur: projet PPSSPP (doc officielle)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: moyenne (source officielle mais non datée, qui se réfère à la 1.12)
  - classe: compat
  - appui: paraphrase de la réponse de la FAQ sur l'emplacement de la Memory Stick selon la plateforme.

- **C21.** (basse) Sous Android 11+, l'utilisateur crée ou choisit un dossier PSP dans Settings > System > PSP Memory Stick > Memory Stick folder, et PPSSPP le demande au démarrage. Information tirée de l'extrait de recherche de la page « Save data and storage on Android », non lue.
  - source: https://www.ppsspp.org/docs/getting-started/save-data-and-storage/
  - éditeur: projet PPSSPP (doc officielle)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait WebSearch uniquement.

### Dolphin

- **C22.** Répertoire utilisateur par défaut de Dolphin sous Windows, selon la version :
  - jusqu'à 3.5-2368 : dossier `User` à côté de `Dolphin.exe` ;
  - à partir de 3.5-2381 : `Documents\Dolphin Emulator` ;
  - à partir de 5.0-18242 : `%AppData%\Dolphin Emulator`. L'ancien emplacement reste utilisé s'il existe au premier lancement de la 5.0-18242 ou d'une version plus récente.
  - source: https://dolphin-emu.org/docs/guides/controlling-global-user-directory/
  - éditeur: projet Dolphin (guide officiel)
  - date_pub: inconnue (révision oldid=195416)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase de la section Windows du guide.

- **C23.** Sous Linux, Dolphin place son répertoire global selon la spécification XDG Base Directory ; le guide ne donne pas les sous-chemins exacts. Il utilise `~/.dolphin-emu` à la place si ce dossier existe ou si la version est antérieure à 4.0-8143. En Flatpak, le bac à sable oblige à passer par `flatpak override --env=DOLPHIN_EMU_USERPATH=…` et `flatpak override --filesystem=…` pour déplacer le répertoire. Sous macOS : `~/Library/Application Support/Dolphin`.
  - source: https://dolphin-emu.org/docs/guides/controlling-global-user-directory/
  - éditeur: projet Dolphin (guide officiel)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase des sections Linux, Flatpak et macOS du guide.

- **C24.** Sous Android, depuis la 5.0-15348, Dolphin utilise normalement `Android/data/org.dolphinemu.dolphinemu/files` sur le stockage partagé ; ce dossier est supprimé à la désinstallation par défaut. Les anciennes versions utilisaient `dolphin-emu` à la racine. Cet ancien dossier n'est repris que si quatre conditions sont réunies : le scoped storage est désactivé, le nouveau dossier est absent ou vide, l'ancien existe, et l'utilisateur accorde l'accès aux fichiers.
  - source: https://dolphin-emu.org/docs/guides/controlling-global-user-directory/
  - éditeur: projet Dolphin (guide officiel)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase de la section Android du guide.

- **C25.** Moyens de déplacer le répertoire utilisateur de Dolphin :
  - `portable.txt` à côté de l'exécutable (Windows ; Linux depuis la 5.0-148) ;
  - sous Windows, la clé de registre `HKCU\Software\Dolphin Emulator` avec une valeur chaîne `UserConfigPath` (le chemin doit inclure explicitement le dossier User), ou `LocalUserConfig` = 1 ;
  - l'option `-u`, valable pour la session en cours seulement (Windows, Linux, macOS) ;
  - la variable d'environnement `DOLPHIN_EMU_USERPATH` (Linux, macOS).
  - source: https://dolphin-emu.org/docs/guides/controlling-global-user-directory/
  - éditeur: projet Dolphin (guide officiel)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: paraphrase des sections portable.txt, registre, -u et variable d'environnement du guide.

- **C26.** Dans le code source (master), le port de carte A de la GameCube (`MAIN_SLOT_A`) utilise par défaut `EXIDeviceType::MemoryCardFolder`, c'est-à-dire le mode dossier GCI. Le port B (`MAIN_SLOT_B`) vaut `None` par défaut. `MAIN_GCI_FOLDER_A_PATH` et `MAIN_MEMCARD_A_PATH` sont vides par défaut, ce qui déclenche le calcul du chemin. `MAIN_MEMORY_CARD_SIZE` vaut -1.
  - source: https://raw.githubusercontent.com/dolphin-emu/dolphin/master/Source/Core/Core/Config/MainSettings.cpp
  - éditeur: projet Dolphin (GitHub)
  - date_pub: inconnue (master lu le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: déclarations `Info<EXIDeviceType>` de MAIN_SLOT_A et MAIN_SLOT_B relevées dans le fichier.

- **C27.** Chemins calculés par défaut dans ce même fichier :
  - dossier GCI : `GetUserPath(D_GCUSER_IDX)` + dossier de région + `/Card A` (ou `Card B`) ;
  - carte brute : `GetUserPath(D_GCUSER_IDX)` + `GC_MEMCARDA` (ou `GC_MEMCARDB`) + `.` + région + suffixe de taille éventuel + `.raw` ;
  - noms des dossiers de région, fournis par `GetDirectoryForRegion` : `USA_DIR`, `EUR_DIR`, `DEV_DIR`, et `JAP_DIR` (style ancien) ou `JPN_DIR` (style moderne).

  Les valeurs littérales de ces macros ne figurent pas dans ce fichier.
  - source: https://raw.githubusercontent.com/dolphin-emu/dolphin/master/Source/Core/Core/Config/MainSettings.cpp
  - éditeur: projet Dolphin (GitHub)
  - date_pub: inconnue (master lu le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute (structure des chemins) ; les valeurs littérales sont traitées en C28
  - classe: compat
  - appui: appels `fmt::format` des fonctions GetGCIFolderPath et GetMemcardPath relevés dans le fichier.

- **C28.** (basse) Valeurs concrètes citées sur les forums Dolphin :
  - dossier GCI : `Documents\Dolphin Emulator\GC\<région>\Card A` ;
  - carte brute : `...\GC\MemoryCardA.USA.raw`.

  Selon ces mêmes forums, au premier passage en mode dossier GCI, Dolphin exporte automatiquement dans ce dossier les sauvegardes de la carte en cours.
  - source: https://forums.dolphin-emu.org/Thread-portable-txt-and-gc-saves (et autres fils du forum Dolphin)
  - éditeur: forums Dolphin
  - date_pub: inconnue (fils de 2014 à 2021 selon l'extrait)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits WebSearch uniquement.

- **C29.** (basse) Les sauvegardes Wii se trouvent sous `<User>/Wii/title/00010000/<8 caractères hexadécimaux>/data/`. Exemples : `524d4345` pour Mario Kart Wii, `52385045` pour Super Paper Mario. Décodé en ASCII, `524d4345` donne « RMCE », ce qui laisse penser que le dossier porte l'ID de jeu à 4 caractères ; c'est une déduction. Le dossier du jeu est créé dès le lancement, même si le jeu ne sauvegarde pas. L'import d'une sauvegarde échoue si le dossier `data` n'existe pas.
  - source: https://bugs.dolphin-emu.org/issues/12290 ; https://bugs.dolphin-emu.org/issues/11212 ; https://forums.dolphin-emu.org/Thread-post-your-saves-here?pid=6386
  - éditeur: tracker de bugs et forums Dolphin
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits WebSearch uniquement. Aucune doc officielle trouvée sur ce point.

## Tableau récapitulatif

| Émulateur | Sauvegarde en jeu (format, clé de nommage) | Windows | Linux (natif / Flatpak) | macOS | Android | Mode portable / relocalisation |
|---|---|---|---|---|---|---|
| RetroArch | `.srm` (+ `.rtc`, `.bsv`, `.psrm`) dans `savefile_directory` ; save states `.state` / `.stateN` séparés (C1, C2). Clé dérivée du nom du contenu : non trouvé (C3) | non trouvé | non trouvé / non trouvé | non trouvé | chemins historiques et scoped storage en évolution, basse (C5, C6) | `savefile_directory`, `savestate_directory` (C1) ; tri par cœur ou par dossier de contenu (C4, basse) ; `savefiles_in_content_dir` non trouvé (C3) |
| mGBA | non trouvé (C7) | config `%APPDATA%/mGBA` (C7) ; sauvegardes non trouvé | config `~/.config/mgba` (C7) / Flatpak non trouvé | config `~/.config/mgba` (C7) | pas de version officielle (C8) | version portable : `config.ini` et `qt.ini` à côté de l'exe (C7) ; `portable.ini` non trouvé |
| melonDS | brut, type déduit de la taille (C9) ; emplacement et nom par défaut non trouvés ; save states à côté de la ROM (C10) | non trouvé | non trouvé / non trouvé | non trouvé | portages non officiels (C10) | non trouvé |
| DeSmuME | `.dsv` avec octets en trop en fin de fichier par rapport au brut (C11) | non trouvé | non trouvé / non trouvé | non trouvé | non trouvé | non trouvé |
| DuckStation | cartes par jeu dans `memcards` (C15, basse) ; clé titre ou serial et type par défaut non trouvés | `AppData\Local\DuckStation` (anciennes installations : `Documents\DuckStation`) (C12) | `~/.local/share/duckstation` / ancien Flatpak `~/.var/app/org.duckstation.DuckStation/config/duckstation` (C12, C14) | `~/Library/Application Support/DuckStation` (C12) | Google Play, chemin non trouvé (C14) | `portable.txt` (C13) |
| PCSX2 | `.ps2` monolithique de 8 à 64 Mo, ou carte dossier (C16) ; dossier `memcards` (C17) ; noms par défaut et carte par jeu non trouvés | non trouvé (Documents selon d'anciens forums, C18 basse) | non trouvé / non trouvé | non trouvé | non cherché | `portable.ini` (C18, basse) |
| PPSSPP | `PSP/SAVEDATA/` (+ `PSP/PPSSPP_STATE/`) (C19) ; nommage des sous-dossiers non trouvé | `memstick` dans le dossier de PPSSPP ou dans Documents (C20) | `~/.config/ppsspp` (C20) / Flatpak non trouvé | `~/.config/ppsspp` (C20) | `/PSP` (anciennes versions) ; dossier choisi par l'utilisateur sous Android 11+ avec 1.12+ (C20, C21) | non trouvé (FAQ muette) |
| Dolphin | GC : dossier GCI par défaut, `<User>/<GC>/<région>/Card A` (C26, C27, C28) ; `.raw` en option (C27). Wii : `Wii/title/00010000/<hex>/data/` (C29, basse) | `%AppData%\Dolphin Emulator` depuis 5.0-18242, sinon `Documents\Dolphin Emulator` s'il existe (C22) | XDG, sous-chemins non donnés, ou `~/.dolphin-emu` / Flatpak : overrides nécessaires (C23) | `~/Library/Application Support/Dolphin` (C23) | `Android/data/org.dolphinemu.dolphinemu/files` depuis 5.0-15348 (C24) | `portable.txt`, registre, `-u`, `DOLPHIN_EMU_USERPATH` (C25) |

## Pistes à suivre

- **RetroArch (code).** Lire `configuration.c` et `config.def.h` pour obtenir les noms exacts et les valeurs par défaut de `sort_savefiles_enable`, `sort_savefiles_by_content_enable` et `savefiles_in_content_dir`. Établir aussi la règle de nommage du `.srm` : nom de base du contenu, cas des archives `.zip`, des `.m3u` multi-disques et des subsystems. Vérifier enfin quels cœurs écrivent leurs propres fichiers hors du `.srm` (cartes mémoire PS1/PS2, NAND, Memory Stick des cœurs PPSSPP, Dolphin, PCSX2/LRPS2) ; à confirmer, rien n'a été vérifié ce round.
- **RetroArch Android.** Établir le statut de la PR #16393, l'état actuel de la version Play Store par rapport aux versions site et F-Droid, les noms de paquets (`com.retroarch`, `com.retroarch.aarch64`, éventuellement `ra32`) et les dossiers par défaut depuis le scoped storage (C5, C6 : sources anciennes ou indirectes).
- **DuckStation.** Lire `src/core/settings.*` pour trouver le `MemoryCardType` par défaut et la fonction qui nomme la carte par jeu (titre ou serial). Chercher aussi le chemin de données de l'appli Android. Hypothèse non vérifiée : sans Flatpak officiel, les utilisateurs de Steam Deck passeraient par l'AppImage, donc par `~/.local/share/duckstation`.
- **PCSX2.** Lire la doc `pcsx2.net/docs/post/general/#portable-mode` et le code des dossiers (EmuFolders) pour les répertoires de données par OS (Windows, Linux, macOS, Flatpak `net.pcsx2.PCSX2` supposé), les noms de cartes par défaut et le fonctionnement interne des cartes dossier. Un fil du forum PCSX2 intitulé « Automatically managed Folder Memory Card » suggère un filtrage automatique par jeu, ce qui concorde avec l'isolement décrit en C16.
- **PPSSPP.** Trouver le nommage des sous-dossiers de `SAVEDATA` (ID de jeu plus suffixe), le mode portable sous Windows, la page Android sur le stockage (C21 à lire) et l'ID Flatpak.
- **mGBA, melonDS, DeSmuME.** Trouver l'emplacement par défaut des sauvegardes en jeu (`.sav` à côté de la ROM ?), les réglages de chemin, la config et le mode portable de melonDS 1.x, ainsi que l'emplacement par défaut des `.dsv` de DeSmuME et le format de leur pied de fichier. DeSmuME n'a pas été cherché directement, faute de budget.
- **Dolphin.** Vérifier dans `CommonPaths.h` les valeurs `GC_USER_DIR`, `USA_DIR`/`EUR_DIR`/`JAP_DIR`/`JPN_DIR` et `GC_MEMCARDA`. Trouver une source officielle pour l'arborescence NAND Wii (C29) et les sous-chemins XDG sous Linux (données et config séparées ?). L'extrait du rapport d'avancement de juin-juillet 2021 indique que la carte brute par défaut a la taille maximale, 2043 blocs, et qu'un réglage caché Memcard251 existe : à lire si le mode `.raw` compte.
- **Compilations multi-émulateurs, sources secondaires à recouper.** Le guide Joey's Retro Handhelds « where to find save files for every emulator and custom firmware » couvre aussi les firmwares custom (muOS, Knulli, ROCKNIX…). Les listes de chemins Flatpak d'EmuDeck et RetroDECK sont une autre piste. Le guide Joey's « Sync Saves for Retro Games on Android » relève plutôt des dimensions « solutions existantes ».
- **Écart avec les hypothèses du brief.** Les emplacements Windows par défaut ont changé : Dolphin est passé de Documents à `%AppData%` (C22) et DuckStation de Documents à `AppData\Local` (C12), en gardant l'ancien chemin s'il existe. La découverte automatique devra donc tester plusieurs chemins candidats, plus les fichiers marqueurs de mode portable.

## Cherché sans trouver

- **RetroArch :**
  - aucune page de doc officielle sur les chemins de sauvegarde par défaut sous Android (la recherche limitée à docs.libretro.com et libretro.com n'a renvoyé que des forums de 2016 à 2019) ;
  - les clés de tri et `savefiles_in_content_dir` sont absentes du `retroarch.cfg` de référence ;
  - la règle « nom du contenu → `.srm` » n'est documentée dans aucune des sources lues.
- **PCSX2 :** la page officielle sur les cartes mémoire ne donne ni chemin par OS, ni noms de fichiers par défaut (`Mcd001.ps2`), ni option de carte par jeu, ni mode portable.
- **DuckStation :** le README ne dit rien du type de carte par défaut ni de la clé de nommage, et ne donne pas le chemin Android. Aucune page de doc officielle sur les cartes mémoire n'a été trouvée.
- **PPSSPP :** la FAQ ne décrit ni le nommage des sous-dossiers de `SAVEDATA`, ni le mode portable sous Windows, ni les détails du stockage restreint sous Android.
- **mGBA :** la FAQ ne donne ni l'emplacement ni l'extension par défaut des sauvegardes en jeu, et ne mentionne pas `portable.ini`.
- **melonDS :** la FAQ ne donne ni l'emplacement par défaut des sauvegardes en jeu, ni le fichier de config, ni de mode portable.
- **Dolphin :** le guide officiel ne décrit pas l'arborescence GC/Wii (GC, Wii, StateSaves, Card A). Les valeurs littérales des macros de chemin ne figurent pas dans `MainSettings.cpp`.
- **Flatpak :** aucune source lue ne donne d'ID ni de chemin `~/.var/app/<id>/…`, sauf pour l'ancien Flatpak de DuckStation (C14) et pour le mécanisme d'override de Dolphin (C23).
