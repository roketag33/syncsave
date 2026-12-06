---
dimension: d2-compatibilite
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 17
---
# Digest d2-compatibilite — round 1

Sources lues en entier (8) : README du dépôt save-file-converter ; arbre `frontend/src/save-formats` de ce dépôt ; `FZeroGx.js` de ce dépôt ; README de drehren/ra_mp64_srm_convert ; FAQ Dolphin (rien de pertinent) ; page PPSSPP « save state time warps » ; guide Ryujinx archivé du wiki RetroDECK ; page PCSX2 « General Information ». Tous les autres constats viennent d'extraits de résultats de recherche (pages non lues), d'où leur confiance **basse**.

## Constats

- **C1.** Le projet save-file-converter (savefileconverter.com) liste explicitement des paires d'émulateurs aux formats de sauvegarde incompatibles : GBA Pizza Boy ↔ mGBA (mGBA serait en format brut), PS1 Beetle HW ↔ DuckStation, Saturn SSF ↔ Mednafen/Beetle Saturn, N64 Mupen64Plus Next ↔ Wii64, 32X PicoDrive (format propre). La nature de l'incompatibilité (sauvegarde in-game ou save state) n'est pas précisée.
  - source: https://github.com/euan-forrester/save-file-converter (README.md)
  - éditeur: projet save-file-converter (euan-forrester)
  - date_pub: 2026-11 (dernier push du dépôt le 2026-11-24 ; date propre du README inconnue)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: section « Emulators with incompatible save formats » : « (PS1) Beetle HW incompatible with DuckStation », « (N64) Mupen64Plus Next files incompatible with Wii64 ».

- **C2.** Les fichiers de sauvegarde RetroArch ne sont pas toujours bruts : certains sont compressés en ZLIB, et le mainteneur dit ne pas savoir dans quels cas (renvoi à l'issue RetroArch #14031). Un outil de synchro qui compare ou convertit des `.srm` doit donc détecter cette compression.
  - source: https://github.com/euan-forrester/save-file-converter (README.md, section « Retroarch »)
  - éditeur: projet save-file-converter
  - date_pub: 2026-11 (dernier push du dépôt)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Some save files are compressed with ZLIB compression. I'm not sure the circumstances under which this happens »

- **C3.** Certaines plateformes (par exemple certains cores MiSTer) ajoutent les données d'horloge temps réel (RTC) à la fin du fichier de sauvegarde ; bgb documente un format RTC « courant » (MBC3, Game Boy).
  - source: https://github.com/euan-forrester/save-file-converter (README.md, section « Real-Time Clock save format ») ; renvoie à https://bgb.bircd.org/rtcsave.html
  - éditeur: projet save-file-converter
  - date_pub: 2026-11 (dernier push du dépôt)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Some platforms (e.g. some MiSTer cores) append RTC data to the end of a save file. »

- **C4.** Game Boy MBC2 : une même sauvegarde peut être stockée en demi-octets (quartet haut à zéro, le cas le plus courant) ou en octets « packed ». mGBA utilise le format packed mais sait convertir. Jeux cités : F-1 Race, Golf, Kirby's Pinball Land, Top Rank Tennis. C'est un exemple de conversion qui demande de connaître le type de cartouche du jeu.
  - source: https://github.com/euan-forrester/save-file-converter (README.md, section « Gameboy »)
  - éditeur: projet save-file-converter
  - date_pub: 2026-11 (dernier push du dépôt)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Half bytes are more common; mGBA uses packed bytes but can convert »

- **C5.** D'après le mainteneur, le portage web de RetroArch (webretro) a la même compatibilité de sauvegardes que RetroArch classique et ses émulateurs. Cela suggère que les sauvegardes in-game d'un core ne dépendent pas de la plateforme hôte, sans que ce soit démontré core par core.
  - source: https://github.com/euan-forrester/save-file-converter (README.md, section « Online emulators »)
  - éditeur: projet save-file-converter
  - date_pub: 2026-11 (dernier push du dépôt)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Its save file compatibility is the same as regular Retroarch and the emulators therein »

- **C6.** save-file-converter ne gère pas encore la PS2 (« Upcoming features: PS2 formats »). Le README renvoie à des outils tiers pour les cartes mémoire PS2 : mymc / mymcplus, ps2vmc-tool, psv-save-converter (conversion de formats PS2), ainsi qu'à la documentation du système de fichiers des cartes PS2.
  - source: https://github.com/euan-forrester/save-file-converter (README.md)
  - éditeur: projet save-file-converter
  - date_pub: 2026-11 (dernier push du dépôt)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: landscape
  - appui: « Upcoming features — PS2 formats » ; liste « mymc save tool », « Manage PS2 memory cards: …ps2vmc-tool ».

- **C7.** Les sauvegardes PSP d'une vraie console sont chiffrées. Certaines exigent une clé propre au jeu, et pour Gran Turismo la clé dépend de l'appareil. save-file-converter embarque du code de déchiffrement repris de PPSSPP et compilé en WebAssembly (`PSP/psp-encryption/psp-encryption.wasm`, `PspEncryptionUtil.js`).
  - source: https://github.com/euan-forrester/save-file-converter (README.md + arbre `frontend/src/save-formats/PSP/`)
  - éditeur: projet save-file-converter
  - date_pub: 2026-11 (dernier push du dépôt)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « note that some files require a per-game key » ; « For Gran Turismo the game key is device-specific ».

- **C8.** Pour la N64, le README recense plusieurs outils de conversion : saveswap (inversion d'endianness pour passer d'un Everdrive aux émulateurs), N64SaveConverter (inversion d'endianness, padding et troncature, lecture des fichiers RetroArch qui stockent les sauvegardes cartouche « at various offsets »), ra_mp64_srm_convert (fusion et découpe des sauvegardes RetroArch) et pj64tosrm (« convert raw save to emulator format »).
  - source: https://github.com/euan-forrester/save-file-converter (README.md, section « N64 »)
  - éditeur: projet save-file-converter
  - date_pub: 2026-11 (dernier push du dépôt)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Does endian swaps, padding/trimming of files, and parses retroarch files that store n64 cart saves at various offsets »

- **C9.** Le dossier `frontend/src/save-formats` (branche main) contient des modules pour : PS1 (carte brute « Memcard », DexDrive, PS3, PSP), N64 (Mempack, DexDrive, nom de fichier de note), GameCube (image de carte, GCI, GameShark, MaxDrive, correctifs propres à F-Zero GX et Phantasy Star Online), PSP (Savefile + chiffrement), Saturn (mednafen, yabause, yabasanshiro, BUP, Saroo), Dreamcast, MiSTer, Nintendo Switch Online, Retron5, émulateurs en ligne (mGBA, VBA-Next, Snes9x, Gambatte), cartouches flash et Wii VC. Aucun fichier ne porte un nom NDS, PS2, 3DS, Switch (hors NSO) ou « .srm N64 RetroArch ». Cette absence est déduite des seuls noms de fichiers.
  - source: https://github.com/euan-forrester/save-file-converter/tree/main/frontend/src/save-formats (API Git trees)
  - éditeur: projet save-file-converter
  - date_pub: 2026-11-24 (état de main au dernier push)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: fichiers « PS1/DexDrive.js », « PS1/Ps3.js », « PS1/Psp.js », « GameCube/IndividualSaves/Gci.js », « GameCube/GameSpecificFixups/PhantasyStarOnline.js ».

- **C10.** Pour déplacer la sauvegarde de F-Zero GX (`f_zero.dat`, 4 blocs) vers une autre carte mémoire GameCube, il faut réécrire dans la sauvegarde les numéros de série de la carte cible, puis recalculer une somme de contrôle sur 16 bits. Le code dit être « Taken from » `GCMemcard.cpp` de Dolphin, qui applique donc lui-même ce correctif propre au jeu. Un correctif du même type existe pour Phantasy Star Online (C9).
  - source: https://github.com/euan-forrester/save-file-converter/blob/main/frontend/src/save-formats/GameCube/GameSpecificFixups/FZeroGx.js
  - éditeur: projet save-file-converter (code dérivé de dolphin-emu)
  - date_pub: inconnue (lu sur main, dépôt poussé le 2026-11-24)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « // Set the new serial numbers » puis « // Calculate a new 16 bit checksum » ; « Taken from https://github.com/dolphin-emu/dolphin/…/GCMemcard.cpp ».

- **C11.** Le core Mupen64Plus de RetroArch range toutes les sauvegardes N64 d'un jeu dans un seul `.srm` de 290 Kio. ra_mp64_srm_convert le découpe en `.eep` (512 o ou 2 Kio), `.sra` (32 Kio), `.fla` (128 Kio) et `.mpk1–4` (32 Kio chacun), ou le reconstruit à partir de ces fichiers. À la découpe, seuls les contenus non vides sont écrits.
  - source: https://github.com/drehren/ra_mp64_srm_convert (README)
  - éditeur: drehren (outil tiers, licence MIT)
  - date_pub: 2024-09 (dernier push du dépôt le 2024-09-04)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: tableau « RA - SRM | *.srm | 290 KiB » ; « only those contents with data will be created ».

- **C12.** Le même outil a une option d'inversion d'octets limitée à l'EEPROM et à la FlashRAM. Il attribue toujours un `.mpk` isolé au Controller Pak du joueur 1. Une conversion vers un émulateur à fichiers séparés peut donc demander un byte-swap selon la cible, que le README ne nomme pas.
  - source: https://github.com/drehren/ra_mp64_srm_convert (README)
  - éditeur: drehren
  - date_pub: 2024-09 (dernier push)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « --change-endianness If set, EEP and FlashRAM bytes will be swapped » ; « An *.mpk file will always be assigned to the first player controller pack. »

- **C13.** Pour certains jeux, PPSSPP recommande de s'en tenir aux sauvegardes normales et de ne pas utiliser les save states. Le « time warp » peut pousser le jeu à refuser de charger ou de sauvegarder, parce qu'il croit que la sauvegarde vient d'une autre PSP ou d'une autre session. Il ne faut jamais resauvegarder après avoir chargé un state plus ancien que la dernière vraie sauvegarde. C'est un risque direct pour une synchro qui mélange states et sauvegardes entre appareils.
  - source: https://www.ppsspp.org/docs/troubleshooting/save-state-time-warps/
  - éditeur: PPSSPP Project (doc officielle)
  - date_pub: inconnue (« Copyright © 2012–2026 »)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « safest, and recommended, to stick to regular saves and to NOT use save states »

- **C14.** PCSX2 déclare officiellement que les save states ne sont pas garantis compatibles d'une version de PCSX2 à l'autre, et demande d'utiliser la carte mémoire pour les sauvegardes durables. La page ne lie pas cette compatibilité à l'OS ni à l'architecture CPU.
  - source: https://pcsx2.net/docs/configuration/general/
  - éditeur: PCSX2 (doc officielle)
  - date_pub: inconnue (« Last updated by chaoticgd », © 2026)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « NOT guaranteed to be compatible across different PCSX2 versions » ; « Always use your memory card for long-term game saves storage. »

- **C15.** (Extrait de recherche, page non lue) La doc PPSSPP « How to update » dirait que les states d'une version récente échouent en général sur une version plus ancienne, que les states anciens se chargent souvent sur une version récente, et que les sauvegardes in-game sont conservées. D'où le conseil de faire une sauvegarde in-game avant de changer de version.
  - source: http://dev.ppsspp.org/docs/reference/how-to-update/
  - éditeur: PPSSPP Project
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: synthèse de l'extrait de résultat de recherche (non vérifiée sur la page).

- **C16.** (Extrait de recherche, forum) Un administrateur du forum Dolphin explique que la structure des save states change d'une version à l'autre (ajouts et suppressions de données) et qu'on ne peut pas simplement la corriger.
  - source: https://forums.dolphin-emu.org/Thread-updated-can-t-play-game-file-help
  - éditeur: forums Dolphin
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « the layout of the save state data changes between versions, sometimes stuff gets added or removed » (cité dans l'extrait).

- **C17.** (Extraits de forum) Dans les réglages des cartes mémoire, PCSX2 a une fonction « Convert » qui transforme une carte fichier `.ps2` en carte dossier et inversement (type « MB File »), en gardant l'original. L'outil communautaire FMCM ne copie des sauvegardes qu'entre cartes dossiers.
  - source: https://forums.pcsx2.net/archive/index.php/thread-50524.html ; https://forums.pcsx2.net/Thread-Tutorial-Convert-save-files-for-another-region ; https://forums.pcsx2.net/Thread-Folder-Memory-Card-Manager-FMCM?page=3
  - éditeur: forums PCSX2
  - date_pub: inconnue (fils probablement anciens)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extraits : sortie nommée « _converted.ps2 », retour via le type « MB File ».

- **C18.** Le wiki RetroDECK (page archivée) décrit un transfert manuel des sauvegardes Switch de yuzu vers Ryujinx. On ouvre les deux émulateurs et on fait un clic droit sur le jeu. On choisit « Open User Save Directory » dans Ryujinx et l'entrée « dossier de sauvegarde » dans yuzu. On copie ensuite les fichiers d'un dossier à l'autre. Ryujinx range les sauvegardes sous `…/Ryujinx/bis/user/save/`. La page ne dit rien du nommage des dossiers, des profils utilisateur ni du transfert dans l'autre sens.
  - source: https://retrodeck.readthedocs.io/en/latest/wiki_archive/ryujinx/ryujinx-guide/
  - éditeur: RetroDECK (wiki, section archive)
  - date_pub: inconnue (page d'archive ; « As of RetroDECK 0.9.0b Ryujinx was removed »)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: étapes « Open both applications… Right-click the game… Copy the files from one directory to the other » (rapportées par l'outil de lecture).

- **C19.** (Extrait de recherche, script pastebin) yuzu range les sauvegardes sous un dossier d'ID utilisateur, alors que le chemin Ryujinx pointe vers un dossier de profil numéroté. Les arborescences diffèrent entre les deux lignées, ce qui oblige à faire la correspondance jeu par jeu.
  - source: https://pastebin.com/raw/8Aj5yUnG
  - éditeur: anonyme (pastebin)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: synthèse de l'extrait (« take the user ID from the folder name, not the app »).

- **C20.** (Extraits de recherche) 3DS : le dossier de données d'Azahar s'appelle `azahar-emu`, avec `citra-emu` et `lime3ds-emu` comme dossiers hérités. Les sauvegardes sont dans la carte SD émulée (`user/sdmc`). Un core libretro Azahar est documenté. Azahar est né de la fusion de Lime3DS et du fork de PabloMK7, annoncée le 2024-10-30.
  - source: https://abdess.github.io/retrobios/emulators/azahar/ ; https://docs.libretro.com/library/azahar/ ; https://github.com/azahar-emu/azahar
  - éditeur: secondaire (retrobios) + libretro docs (titre seul)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait « azahar-emu (legacy: citra-emu, lime3ds-emu) ». Un comparatif tech-insider (registre SEO, signal d'alerte) affirme aussi qu'Azahar « points to existing Citra directory ».

- **C21.** (Extraits de recherche) NDS : un `.dsv` de DeSmuME est la sauvegarde brute suivie d'un pied de fichier DeSmuME. DeSmuME propose « Export Backup Memory » pour écrire un `.sav` brut. Un utilisateur rapporte que renommer un `.sav` melonDS en `.dsv` n'a pas marché avec le core RetroArch DeSmuME 2015. Un membre du forum DeSmuME note que la taille des données ne peut être déterminée de façon fiable ni par le jeu ni par le `.sav` brut importé.
  - source: https://forums.libretro.com/t/how-to-use-melonds-save-file-in-desmume-core/38193 ; https://forums.desmume.org/viewtopic.php?pid=31180 ; https://www.ghacks.net/2020/05/12/how-to-import-saves-from-drastic-to-desmume-and-vice-versa/
  - éditeur: forums libretro / DeSmuME, ghacks
  - date_pub: inconnue (ghacks 2020-05-12)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait libretro « the only way I seemed to be able to get this to work was to import a MelonDS standalone .sav file into standalone Desmume ».

- **C22.** (Extraits de recherche, forum officiel mGBA) mGBA ajoute un enregistrement RTC de 16 octets à la fin du `.sav` des jeux à horloge (131 072 → 131 088 octets). Selon le développeur (endrift), cet export ne peut pas être désactivé : il n'est pas ajouté si la RTC est désactivée, mais il n'est pas retiré non plus. PKHeX récent le gère. D'autres émulateurs stockent la RTC en fin de fichier autrement (convention MBC3 : 44 ou 48 octets).
  - source: https://forums.mgba.io/showthread.php?tid=5723 ; https://forums.mgba.io/showthread.php?tid=5710 ; https://bgb.bircd.org/rtcsave.html
  - éditeur: forums mGBA (propos du développeur), bgb
  - date_pub: inconnue (un fil daté 2024-06-20 dans les résultats)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait « the 16 bytes at the end are the state of the RTC itself ».

- **C23.** (Extrait de recherche, commit de code sur un miroir) L'importateur de cartes mémoire de DuckStation accepte `.mcd`, `.mcr`, `.mc` et `.gme`. Il retire un en-tête de 64 octets sur certains fichiers et rejette les tailles ou en-têtes invalides. La taille « 131 072 octets » d'une carte brute ne vient que de guides pulsegeek (registre SEO, signal d'alerte) et n'est pas confirmée par une source primaire.
  - source: https://repo.retrodeck.net/Xargon/Duckstation/commit/3dcd90188536b94badfbaed40e87bebeb1d2664e
  - éditeur: miroir RetroDECK du code DuckStation
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: synthèse de l'extrait (filtre de fichiers et chemin « strip 64-byte header »).

- **C24.** (Extrait de recherche, bug tracker officiel Dolphin) Dolphin exige que les dossiers GCI respectent un format de code région, ce qui veut dire que les sauvegardes GameCube sont rangées par région. Le bug #13540 porte sur un chemin GCI personnalisé.
  - source: https://bugs.dolphin-emu.org/issues/13540
  - éditeur: Dolphin (bug tracker)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « The folder Card A does not conform to Dolphin's region code format for GCI folders. Please rename this folder to either USA, EUR, or JPN. »

## Matrice de compatibilité

| système | paire d'émulateurs / formats | compatible tel quel ? | conversion nécessaire | claims |
|---|---|---|---|---|
| Multi (RetroArch) | RetroArch natif ↔ RetroArch web | oui (selon le mainteneur) | aucune | C5 |
| Multi (RetroArch) | `.srm` compressé ↔ `.srm` brut | non si compressé | décompression ZLIB (conteneur) | C2 |
| GB (MBC2) | mGBA ↔ émulateurs « demi-octets » | non pour 4 jeux cités | propre au jeu (packed ↔ demi-octets) | C4 |
| GB/GBA (RTC) | émulateurs/cores avec RTC | variable | ajout/retrait du pied RTC (16 o chez mGBA ; 44/48 o convention MBC3) | C3, C22 |
| GBA | mGBA `.sav` ↔ cores RetroArch `.srm` (mGBA, VBA-M, gpSP) | probable (format brut), non vérifié par core | renommage + pied RTC éventuel | C1, C22 |
| GBA | Pizza Boy ↔ mGBA | non | inconnue | C1 |
| NDS | melonDS `.sav` ↔ DeSmuME `.dsv` (standalone et core 2015) | non | pied de fichier DeSmuME (retirer/ajouter) ; taille de sauvegarde non déductible | C21 |
| N64 | RA Mupen64Plus(-Next) `.srm` 290 Kio ↔ `.eep`/`.sra`/`.fla`/`.mpk1–4` | non | conteneur (découpe/fusion) + byte-swap EEP/FlashRAM selon la cible | C8, C11, C12 |
| N64 | Mupen64Plus Next ↔ Wii64 | non | inconnue | C1 |
| PS1 | carte brute (`.mcd`/`.mcr`/`.mc`) ↔ DexDrive `.gme` / PSP `.vmp` / PS3 `.psv` | non | conteneur (en-tête/signature) ; DuckStation importe `.gme` | C9, C23 |
| PS1 | Beetle HW ↔ DuckStation | non selon save-file-converter (nature non précisée) | à établir | C1 |
| PS2 | PCSX2 carte fichier `.ps2` ↔ carte dossier | non | conteneur (« Convert » intégré à PCSX2 ; mymc/mymcplus) | C6, C17 |
| PS2 | PCSX2 ↔ core LRPS2 | non trouvé | — | — |
| GameCube | Dolphin GCI ↔ image de carte `.raw` | non | conteneur (pack/unpack) + correctifs propres au jeu (F-Zero GX, PSO) | C9, C10 |
| GameCube | dossiers GCI par région | séparés (USA/EUR/JPN) | aucune entre régions documentée | C24 |
| PSP | vraie PSP ↔ émulateur | non (chiffré) | déchiffrement avec clé de jeu (parfois liée à l'appareil) | C7 |
| PSP | PPSSPP standalone ↔ core PPSSPP | non trouvé | — | — |
| 3DS | Citra ↔ Lime3DS ↔ Azahar | probable (même arborescence `sdmc`, basse) | copie/migration du dossier utilisateur | C20 |
| Switch | lignée yuzu ↔ lignée Ryujinx | non tel quel (arborescences différentes) | copie manuelle jeu par jeu entre dossiers de sauvegarde | C18, C19 |
| Save states | même émulateur, versions différentes | non garanti (PCSX2, Dolphin) ; PPSSPP : ancien → récent souvent OK | ne pas traiter les states comme sauvegarde durable | C13, C14, C15, C16 |

## Pistes à suivre

- **Réutiliser save-file-converter comme bibliothèque de conversion** : vérifier la licence du dépôt (le README dit seulement « free and open source ») et le découpage de ses modules JS (GameCube GCI ↔ image + correctifs par jeu, PS1, N64 Mempack, PSP). C'est le meilleur gisement de conversions déjà codées.
- **Contradiction PS1** : la note « Beetle HW incompatible with DuckStation » (C1) s'oppose à un DuckStation qui importe les cartes brutes (C23). À préciser : save states, format `.srm` particulier, ou autre ?
- **Compression `.srm` RetroArch** : lire l'issue RetroArch #14031 et identifier le réglage en cause (nom exact, format du conteneur compressé). C'est indispensable pour hacher ou comparer les sauvegardes.
- **Cores libretro ↔ standalone** : lire docs.libretro.com/library/melonds_ds/, /library/dolphin/, /library/ppsspp/ et /library/azahar/ (pages repérées, non lues) pour les emplacements et formats des sauvegardes.
- **Switch** : établir à partir du code source le nommage des dossiers de sauvegarde Ryujinx et de ses forks (ID de sauvegarde numérique ou title ID ? table de correspondance ?) et celui des forks yuzu (Eden, Citron). Aucune doc officielle n'a été trouvée.
- **N64** : savoir quels émulateurs à fichiers séparés (Project64, simple64, Mupen64Plus standalone) attendent un EEP/FlashRAM inversé. Docs à lire : saveswap, N64SaveConverter, pj64tosrm.
- **Région PS2** : il existe un fil « Tutorial - Convert save files for another region » sur les forums PCSX2, ce qui laisse penser que les sauvegardes PS2 sont liées à la région ou au serial (non lu). La page PCSX2 « General » a aussi une section Gran Turismo 4 qui parle des cartes mémoire (non détaillée par l'outil de lecture).
- **Région GameCube/Wii** : vérifier si l'ID de jeu (avec sa lettre de région) sépare les sauvegardes NTSC et PAL même sur une carte commune. C'est une hypothèse non vérifiée ce round ; seul le rangement par dossier de région est attesté (C24).
- **Portabilité multi-OS et multi-architecture** : aucune source lue ne lie la compatibilité des sauvegardes in-game à l'OS ou au CPU. Hypothèse non vérifiée : x86-64 et ARM64 sont tous deux little-endian, donc pas d'inversion d'octets liée à l'hôte.
- **Règles de noms de fichiers** (caractères et noms réservés sous Windows, FAT32/exFAT sur carte SD Android, sensibilité à la casse sous Linux) : non couvert ce round faute de budget.
- **Confirmer en lecture complète** : les fils mGBA tid=5723 et tid=5710 (pied RTC de 16 o), la page PPSSPP « how-to-update » (C15) et le code officiel DuckStation (stenzek/duckstation, `memory_card_image.cpp`) pour la liste exacte des formats importés.

## Cherché sans trouver

- **FAQ officielle Dolphin** (lue) : rien sur la compatibilité des save states entre versions, OS ou architectures, rien sur les dossiers GCI, l'import/export ou la séparation par région, rien sur les sauvegardes Wii.
- **Page PCSX2 « General Information »** (lue) : rien sur les cartes fichier ou dossier, la fonction Convert ou le filtrage par jeu. Une recherche ciblée sur pcsx2.net n'a renvoyé que des fils de forum, aucune page de doc sur les cartes mémoire.
- **Page PPSSPP « time warps »** (lue) : rien sur la compatibilité des states entre versions, OS, architectures ou entre standalone et core, rien sur l'emplacement de SAVEDATA.
- **Guide Ryujinx archivé de RetroDECK** (lu) : rien sur le nommage des dossiers (title ID ou ID numérique), les profils utilisateur ou le transfert Ryujinx → yuzu.
- **Aucun guide officiel de migration Azahar** (Citra/Lime3DS → Azahar) dans les résultats.
- **Aucun module NDS, PS2, 3DS ou Switch** dans save-file-converter, d'après les noms de fichiers.
- **Aucune déclaration officielle de DuckStation** sur la portabilité des save states. Seuls des guides pulsegeek au registre SEO sont sortis ; ils ont été écartés comme preuve.
- **Aucune déclaration officielle** (Dolphin, PPSSPP, DuckStation, PCSX2, RetroArch) sur la portabilité des save states entre OS ou architectures CPU, ni entre un core et son standalone.
- **Rien sur l'effet des révisions de cartouche ou des versions linguistiques** sur la compatibilité des sauvegardes.
- **Rien sur le format exact** des fichiers Project64 ou simple64, ni sur l'organisation des cartes mémoire du core LRPS2.
