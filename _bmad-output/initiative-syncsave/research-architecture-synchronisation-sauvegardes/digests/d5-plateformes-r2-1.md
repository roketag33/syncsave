---
dimension: d5-plateformes
round: 2
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 17
---
# Digest d5-plateformes — round 2

> Méthode : 8 sources lues. Il s'agit du manifest Android d'Eden (git.eden-emu.dev), de 5 réponses de l'API de recherche de code GitHub (branches par défaut indexées au 2026-12-06 ; ce sont des fragments de fichiers, pas des fichiers complets) et de 2 pages officielles (developer.android.com, learn.microsoft.com). Tous les autres constats reposent sur des extraits de résultats de recherche ; ils sont donc en confiance **basse** par règle, même quand la page est officielle.

## Constats

### Android : permissions et accès

- **C1.** Sur Android, MANAGE_EXTERNAL_STORAGE (« accès à tous les fichiers ») accorde : la lecture et l'écriture de tout le stockage partagé (dont /sdcard/Android/media), l'accès à la table MediaStore.Files, l'accès aux racines des clés OTG et des cartes SD, et l'écriture dans tous les répertoires du stockage interne **sauf** /Android/data/, /sdcard/Android et la plupart de ses sous-répertoires. Une appli qui détient cette permission ne peut toujours pas accéder aux répertoires propres des autres applis (sous Android/data/).
  - source: https://developer.android.com/training/data-storage/manage-all-files
  - éditeur: Google (Android Developers)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « Apps that are granted this permission still can't access the app-specific directories that belong to other apps »

- **C2.** Par le Storage Access Framework (SAF), détenir MANAGE_EXTERNAL_STORAGE n'ouvre rien de plus : l'appli n'atteint par SAF que ce qu'elle atteindrait sans cette permission. On en déduit directement que combiner MANAGE_EXTERNAL_STORAGE et SAF ne donne pas accès au dossier Android/data/<pkg> d'une autre appli.
  - source: https://developer.android.com/training/data-storage/manage-all-files
  - éditeur: Google (Android Developers)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « you can only access a file or directory if you can do so without having the MANAGE_EXTERNAL_STORAGE permission »

- **C3.** Règle Google Play : depuis mai 2021, Google évalue les applis qui ciblent Android 11+ et déclarent MANAGE_EXTERNAL_STORAGE. L'usage doit figurer parmi les usages permis et être lié à la fonction principale de l'appli ; la liste des cas « probablement » admissibles inclut « Backup and restore apps » et « Device-to-device data migration ». L'utilisateur accorde l'accès dans les Paramètres (intent ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION) ; l'appli le vérifie avec Environment.isExternalStorageManager().
  - source: https://developer.android.com/training/data-storage/manage-all-files
  - éditeur: Google (Android Developers)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: policy
  - appui: « This policy is in effect as of May 2021 » ; la liste contient « Backup and restore apps » et « Device-to-device data migration »

### Android : émulateurs (code source sur la branche par défaut)

- **C4.** RetroArch : le manifest Android principal déclare MANAGE_EXTERNAL_STORAGE, mais les deux saveurs de build Play Store (playStoreNormal, playStorePlus) la retirent explicitement (tools:node="remove"). Le build Play Store n'a donc pas l'accès à tous les fichiers ; les autres saveurs le gardent. Que ces autres saveurs correspondent au build du site web est une inférence non vérifiée. Le fichier CHANGES.md contient une ligne historique « ANDROID/PLAYSTORE: Implement MANAGE_EXTERNAL_STORAGE permission » ; les manifests actuels l'emportent (plus récents). Le build publié peut toutefois être en retard sur HEAD.
  - source: https://github.com/libretro/RetroArch/blob/HEAD/pkg/android/phoenix/src/playStoreNormal/AndroidManifest.xml (aussi …/src/playStorePlus/AndroidManifest.xml et …/pkg/android/phoenix/AndroidManifest.xml, via la recherche de code GitHub)
  - éditeur: libretro
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute (déclarations) / moyenne (correspondance saveur ↔ build du site web)
  - classe: compat
  - appui: `<uses-permission android:name="android.permission.MANAGE_EXTERNAL_STORAGE" tools:node="remove"/>` dans les deux manifests playStore*

- **C5.** RetroArch expose un DocumentsProvider (RetroDocumentsProvider ; intent-filter DOCUMENTS_PROVIDER dans le manifest principal) avec deux racines, « core » et « user », qui déclarent FLAG_SUPPORTS_CREATE | FLAG_SUPPORTS_SEARCH | FLAG_SUPPORTS_IS_CHILD. RetroArch embarque aussi une couche VFS SAF (VfsImplementationSaf, qui travaille sur l'URI d'arbre renvoyée par ACTION_OPEN_DOCUMENT_TREE).
  - source: https://github.com/libretro/RetroArch/blob/HEAD/pkg/android/phoenix/src/com/retroarch/browser/provider/RetroDocumentsProvider.java ; https://github.com/libretro/RetroArch/blob/HEAD/libretro-common/vfs/saf/src/com/libretro/common/vfs/VfsImplementationSaf.java
  - éditeur: libretro
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `user.add(Root.COLUMN_FLAGS, Root.FLAG_SUPPORTS_CREATE | Root.FLAG_SUPPORTS_SEARCH | Root.FLAG_SUPPORTS_IS_CHILD);`

- **C6.** Dolphin : le manifest Android déclare un DocumentsProvider (DOCUMENTS_PROVIDER). Sa racine (features/DocumentProvider.kt) déclare FLAG_SUPPORTS_CREATE, RECENTS et SEARCH, et le fichier est remonté par la recherche « FLAG_SUPPORTS_IS_CHILD » (fragment tronqué juste avant ce drapeau). Aucune occurrence de MANAGE_EXTERNAL_STORAGE ; ACTION_OPEN_DOCUMENT_TREE sert dans MainPresenter, vraisemblablement pour les dossiers de jeux. Inférence : les données utilisateur de Dolphin (dont les sauvegardes) sont dans son stockage propre, exposé par ce provider.
  - source: https://github.com/dolphin-emu/dolphin/blob/HEAD/Source/Android/app/src/main/AndroidManifest.xml ; https://github.com/dolphin-emu/dolphin/blob/HEAD/Source/Android/app/src/main/java/org/dolphinemu/dolphinemu/features/DocumentProvider.kt
  - éditeur: Dolphin Emulator Project
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute (provider déclaré) / moyenne (IS_CHILD, emplacement des données)
  - classe: compat
  - appui: `<action android:name="android.content.action.DOCUMENTS_PROVIDER" />` ; `DocumentsContract.Root.FLAG_SUPPORTS_CREATE or … FLAG_SUPPORTS_RECENTS or … FLAG_SUPPORTS_SEARCH or …`

- **C7.** Eden (émulateur Switch actif) déclare MANAGE_EXTERNAL_STORAGE (tools:ignore="ScopedStorage") et un provider exporté `.features.DocumentProvider` (authorities `${applicationId}.user`, protégé par android.permission.MANAGE_DOCUMENTS, intent-filter DOCUMENTS_PROVIDER), dont la racine déclare FLAG_SUPPORTS_IS_CHILD. ACTION_OPEN_DOCUMENT_TREE sert aux dossiers de jeux et aux add-ons. Le code Android reste dans l'espace de noms org.yuzu.yuzu_emu (héritage yuzu).
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/android/app/src/main/AndroidManifest.xml ; https://github.com/eden-emulator/mirror/blob/HEAD/src/android/app/src/main/java/org/yuzu/yuzu_emu/features/DocumentProvider.kt
  - éditeur: projet Eden
  - date_pub: inconnue (branche master lue le 2026-12-06 ; miroir GitHub poussé le 2026-12-05)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `android:name=".features.DocumentProvider"` … `android:permission="android.permission.MANAGE_DOCUMENTS"` ; `DocumentsContract.Root.FLAG_SUPPORTS_IS_CHILD`

- **C8.** PPSSPP : sur Android API ≥ 21, hors casques VR, PPSSPP utilise ACTION_OPEN_DOCUMENT_TREE pour laisser l'utilisateur choisir un dossier. Aucune occurrence de MANAGE_EXTERNAL_STORAGE ni de DocumentsProvider. Inférence : le dossier de données (memstick, sauvegardes comprises) peut être un dossier SAF choisi dans le stockage partagé. SyncSave pourrait alors l'atteindre par SAF si l'utilisateur lui désigne le même dossier.
  - source: https://github.com/hrydgard/ppsspp/blob/HEAD/android/jni/app-android.cpp ; https://github.com/hrydgard/ppsspp/blob/HEAD/android/src/org/ppsspp/ppsspp/PpssppActivity.java
  - éditeur: PPSSPP (hrydgard)
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Uses OPEN_DOCUMENT_TREE to let you select a folder. » ; `return (androidVersion >= 21) && (deviceType != DEVICE_TYPE_VR)`

- **C9.** Azahar (3DS) : le manifest principal déclare MANAGE_EXTERNAL_STORAGE, que la saveur googlePlay retire (tools:node="remove"). L'assistant de configuration (SetupFragment.kt) lance ACTION_OPEN_DOCUMENT_TREE et traite la permission spéciale. Aucun DocumentsProvider trouvé. Inférence : le dossier utilisateur est choisi par l'utilisateur (par SAF sur la version Play), donc dans le stockage partagé, où SAF peut l'atteindre.
  - source: https://github.com/azahar-emu/azahar/blob/HEAD/src/android/app/src/googlePlay/AndroidManifest.xml ; https://github.com/azahar-emu/azahar/blob/HEAD/src/android/app/src/main/java/org/citra/citra_emu/fragments/SetupFragment.kt
  - éditeur: projet Azahar
  - date_pub: inconnue (dernier push du dépôt le 2026-12-05)
  - consulté: 2026-12-06
  - confiance: haute (déclarations) / moyenne (usage du dossier choisi)
  - classe: compat
  - appui: `MANAGE_EXTERNAL_STORAGE" tools:node="remove"` (googlePlay) ; « MANAGE_EXTERNAL_STORAGE is a special snowflake »

- **C10.** melonDS Android utilise ACTION_OPEN_DOCUMENT_TREE (DirectoryPickerContract) et n'a ni MANAGE_EXTERNAL_STORAGE ni DocumentsProvider. Ce round n'a pas établi l'emplacement exact des sauvegardes (à côté de la ROM ou dossier dédié).
  - source: https://github.com/rafaelvcaetano/melonDS-android/blob/HEAD/app/src/main/java/me/magnum/melonds/common/contracts/DirectoryPickerContract.kt
  - éditeur: rafaelvcaetano (melonDS Android)
  - date_pub: inconnue (dernier push du dépôt le 2026-11-20)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: `val intent = Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)`

- **C11.** Vita3K : le code Android est dans le dépôt principal Vita3K/Vita3K (android/app/…) ; le dépôt séparé Vita3K/Vita3K-Android n'a plus reçu de push depuis le 2025-02-22. Le manifest prévoit le stockage « Legacy » jusqu'à Android 10, puis MANAGE_EXTERNAL_STORAGE ; StorageAccess.kt construit un Intent ACTION_OPEN_DOCUMENT_TREE. Pas de DocumentsProvider trouvé.
  - source: https://github.com/Vita3K/Vita3K/blob/HEAD/android/app/src/main/AndroidManifest.xml ; https://github.com/Vita3K/Vita3K/blob/HEAD/android/app/src/main/java/org/vita3k/emulator/StorageAccess.kt
  - éditeur: projet Vita3K
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « For android API <= 29 (Up to Android 10), use Legacy storage, otherwise use the MANAGE_EXTERNAL_STORAGE permission »

- **C12.** ARMSX2 (PS2) : un dépôt GitHub ARMSX2/ARMSX2 existe (marqué fork, dernier push le 2026-12-06), mais la recherche de code n'y renvoie rien. D'après un guide communautaire, ARMSX2 demande au premier lancement où stocker ses données ; l'option par défaut est le dossier privé Android/data, et le guide recommande plutôt un dossier à la racine du stockage. Il conseille des cartes mémoire de type « Folder » et explique comment importer les memcards d'un export NetherSX2.
  - source: https://www.joeysretrohandhelds.com/?p=8978 (extrait de recherche) ; métadonnées https://github.com/ARMSX2/ARMSX2
  - éditeur: Joey's Retro Handhelds (communautaire)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « we do not want the default option of the private Android/data folder »

### Firmwares Linux pour consoles portables (CFW)

- **C13.** Batocera embarque Syncthing comme paquet du système : package/batocera/utils/syncthing, que batocera-system sélectionne pour « sync files across multiple batoceras ». La configuration est dans /userdata/system/configs/syncthing/ et l'interface écoute sur 0.0.0.0:8384. Le changelog mentionne le passage à Syncthing 2.0.15.
  - source: https://github.com/batocera-linux/batocera.linux/blob/HEAD/package/batocera/utils/syncthing/syncthing ; https://github.com/batocera-linux/batocera.linux/blob/HEAD/package/batocera/core/batocera-system/Config.in ; https://github.com/batocera-linux/batocera.linux/blob/HEAD/batocera-Changelog.md
  - éditeur: Batocera
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `SYNCTHING_CONFIG="/userdata/system/configs/syncthing/"` ; « select BR2_PACKAGE_SYNCTHING # sync files across multiple batoceras » ; « Syncthing to 2.0.15 »

- **C14.** Les « services » Batocera (v38 et plus) sont des scripts shell lancés au démarrage et à l'arrêt. Les services système sont dans /usr/share/batocera/services/, ceux de l'utilisateur dans /userdata/system/services/ (nom alphanumérique ou underscore, sans « .sh »). On les active dans System Settings → Services ou avec la commande `batocera-services`. custom.sh est ignoré depuis la v44.
  - source: https://wiki.batocera.org/scripting_services_rules_examples (extrait de recherche) ; https://wiki.batocera.org/launch_a_script
  - éditeur: Batocera (wiki officiel)
  - date_pub: inconnue (révisions vues datées d'octobre 2024)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « The user services can be created and modified by the user in /userdata/system/services/ »

- **C15.** Knulli (dérivé de Batocera) livre Syncthing préinstallé, activable par START > System Settings > Services > Syncthing (même menu Services que C14). Sa doc avertit qu'un dossier très volumineux risque une opération d'E/S bloquante, qui prive l'OS de tout accès à la carte SD pendant des minutes, voire des heures.
  - source: https://knulli.org/configure/syncthing/ (extrait de recherche)
  - éditeur: Knulli
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « blocking I/O operation which locks the OS out of any SD card access for minutes, potentially hours »

- **C16.** Knulli : depuis la version « Gladiator », la partition SHARE est formatée en exFAT par défaut, pour un accès direct depuis Windows et macOS. Avant, c'était ext4, à cause des liens symboliques des jeux PortMaster. La doc juge ext4 plus rapide et plus robuste face aux corruptions lors d'écritures interrompues ; le formateur intégré propose ext4 ou exFAT.
  - source: https://knulli.org/play/add-games/formatting/ ; https://knulli.org/guides/portmaster-and-exfat/ (extraits de recherche)
  - éditeur: Knulli
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « Since KNULLI Gladiator, the SHARE partition is now formatted to exFAT by default »

- **C17.** ROCKNIX embarque Syncthing comme démon systemd (unité syncthing.service avec ExecStart=/usr/bin/start_syncthing.sh), activé selon le réglage `syncthing.enabled`. L'interface est protégée par l'utilisateur root et le mot de passe root. Le README annonce une synchronisation d'appareil à appareil et vers le cloud avec Syncthing et rclone (paquet synctools : rsync, rclone, syncthing).
  - source: https://github.com/ROCKNIX/distribution/blob/HEAD/projects/ROCKNIX/packages/network/syncthing/system.d/syncthing.service ; https://github.com/ROCKNIX/distribution/blob/HEAD/projects/ROCKNIX/packages/network/syncthing/daemons/007-syncthing ; https://github.com/ROCKNIX/distribution/blob/HEAD/README.md
  - éditeur: ROCKNIX
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `ExecStart=/usr/bin/start_syncthing.sh` ; `STATE=$(get_setting syncthing.enabled)` ; « Device to device and device to cloud sync with Syncthing and rclone. »

- **C18.** spruceOS embarque Syncthing sur la carte SD (/mnt/SDCARD/spruce/bin/Syncthing/bin/syncthing), activable par « Enable Syncthing » dans Network Settings, avec une configuration dans /mnt/SDCARD/Saves/syncthing/config/. spruce vérifie l'état de la synchro Syncthing à l'extinction (save_poweroff.sh, dim_screen_and_do_syncthing_check) et propose une tâche manuelle de synchro.
  - source: https://github.com/spruceUI/spruceOS/blob/HEAD/spruce/scripts/network/syncthingFunctions.sh ; https://github.com/spruceUI/spruceOS/blob/HEAD/spruce/scripts/save_poweroff.sh ; https://github.com/spruceUI/spruceOS/blob/HEAD/App/PyUI/spruce-tasks.json
  - éditeur: spruceUI
  - date_pub: inconnue (dernier push du dépôt le 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `ST_BIN=/mnt/SDCARD/spruce/bin/Syncthing/bin/syncthing` ; « connect to WiFi and sync all configured Syncthing folders »

- **C19.** Onion OS : la doc ne présente Syncthing que comme appli communautaire (XK9274/syncthing-app-miyoo), qui installe Syncthing et s'injecte dans le runtime.sh d'Onion. Aucune intégration native n'a été vue. Dernier push du dépôt Onion : 2026-02-07.
  - source: https://github.com/OnionUI/Onion/blob/HEAD/website/docs/07-apps/02-community-apps/index.mdx
  - éditeur: OnionUI
  - date_pub: inconnue (dernier push du dépôt le 2026-02-07)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Sets up Syncthing and injects into Onion 4.2.0 beta runtime.sh »

- **C20.** muOS : Syncthing fait partie des « Web Services » (Configuration > Connectivity > Web Services > Syncthing), avec une interface sur http://muos.local:7070. La doc suggère de partager /run/muos/storage/save, un chemin qui suit le stockage actif. À noter : la recherche de code dans MustardOS/internal n'a pas fait apparaître « syncthing » dans la partie de la sortie qui a été lue (voir « Cherché sans trouver »).
  - source: https://muos.dev/web/syncthing ; https://muos.dev/tour/modules/muxwebserv (extraits de recherche)
  - éditeur: muOS (MustardOS)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « Configuration > Connectivity > Web Services > Syncthing » ; « /run/muos/storage/save »

- **C21.** NextUI : il existe un « PAK Store » communautaire, par exemple le NextUI Updater PAK, qui s'installe en dézippant l'archive à la racine de la carte SD. Le dépôt LoveRetro/NextUI est un fork, donc probablement absent de l'index de recherche de code ; la présence de Syncthing n'est pas établie.
  - source: https://newreleases.io/project/github/LanderN/nextui-updater-pak/release/0.4.0 (extrait de recherche)
  - éditeur: newreleases.io (agrégateur de releases GitHub)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: ecosystem
  - appui: le pak est disponible dans le « PAK Store under System » ; installation : dézipper à la racine de la SD

- **C22.** Matériel : la Miyoo Mini Plus a un SoC SigmaStar SSD202D, un CPU double cœur Cortex-A7 à 1,2 GHz et 128 Mo de DDR3. L'Anbernic RG35XX Plus a un Allwinner H700 quadricœur Cortex-A53 à 1,5 GHz, un GPU Mali-G31 MP2 et 1 Go de LPDDR4. (Cortex-A7 = ARMv7 32 bits et A53 = ARMv8 64 bits : croyance non vérifiée dans ce round.) Un extrait affirme qu'en 2025 la RG35XX Plus n'avait « pas de CFW pleinement fonctionnel » ; c'est contredit par les CFW qui la ciblent (C15, C16), donc écarté.
  - source: https://retrocatalog.com/retro-handhelds/miyoo-mini-plus ; https://retrocatalog.com/retro-handhelds/rg-35xx-plus ; https://gamesradar.com/anbernic-rg35xx-plus-review (extraits de recherche)
  - éditeur: retrocatalog.com, GamesRadar (secondaires)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « dual-core ARM Cortex-A7 … 128MB of RAM » ; « Allwinner H700 quad-core Cortex-A53 … 1 GB of LPDDR4 RAM »

### Portabilité des noms de fichiers (Windows, FAT, exFAT)

- **C23.** Caractères interdits dans un nom de fichier Windows : < > : " / \ | ? *, le caractère NUL (0) et les codes 1 à 31 (sauf dans les flux de données alternatifs), plus « tout autre caractère que le système de fichiers cible n'autorise pas ».
  - source: https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file
  - éditeur: Microsoft Learn
  - date_pub: 2024-08-28 (ms.date ; mise à jour de la page le 2025-04-11)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: liste « < > : " / \ | ? * » ; « Characters whose integer representations are in the range from 1 through 31 »

- **C24.** Noms réservés : CON, PRN, AUX, NUL, COM1–COM9, COM¹, COM², COM³, LPT1–LPT9, LPT¹, LPT², LPT³. Il faut aussi les éviter suivis d'une extension (NUL.txt et NUL.tar.gz équivalent à NUL). Les chiffres en exposant sont reconnus comme chiffres et donc réservés dans tous les répertoires. Cette page ne cite ni COM0 ni LPT0.
  - source: https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file
  - éditeur: Microsoft Learn
  - date_pub: 2024-08-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « NUL.txt and NUL.tar.gz are both equivalent to NUL » ; « making them reserved in every directory »

- **C25.** Un nom de fichier ou de dossier ne doit pas se terminer par un espace ni par un point : le shell et l'interface Windows ne le gèrent pas, même si le système de fichiers l'accepte. Il ne faut pas non plus supposer la sensibilité à la casse (OSCAR = Oscar = oscar) ; NTFS sait gérer la casse à la POSIX, mais ce n'est pas le comportement par défaut.
  - source: https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file
  - éditeur: Microsoft Learn
  - date_pub: 2024-08-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « Do not end a file or directory name with a space or a period » ; « Do not assume case sensitivity »

- **C26.** Avant Windows 10 version 1607, la longueur maximale d'un chemin est MAX_PATH = 260 caractères. Sur les versions suivantes, lever la limite exige une clé de registre ou une stratégie de groupe ; les détails sont sur la page « Maximum Path Length Limitation », non lue. Le préfixe \\?\ avec les API Unicode permet de dépasser MAX_PATH, mais toutes les API ne le gèrent pas.
  - source: https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file
  - éditeur: Microsoft Learn
  - date_pub: 2024-08-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « changing a registry key or using the Group Policy tool is required to remove the limit » ; « Many but not all file I/O APIs support "\\?\" »

- **C27.** Chaque système de fichiers (NTFS, CDFS, exFAT, UDFS, FAT, FAT32) peut avoir ses propres règles pour former un nom. Sur NTFS, exFAT, UDFS et FAT32, Windows stocke les noms longs en Unicode, ce qui préserve le nom d'origine.
  - source: https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file
  - éditeur: Microsoft Learn
  - date_pub: 2024-08-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « each file system … can have specific and differing rules » ; « Windows stores the long file names on disk in Unicode »

- **C28.** Horodatage. Sur FAT, l'heure de modification a une résolution de 2 s (création : 10 ms ; accès : 1 jour) et elle est stockée en heure locale. exFAT stocke des horodatages à 2 s, complétés par un champ 10msIncrement (0 à 199, par pas de 10 ms). Selon MS-FSA, LastWriteTime sur exFAT est en UTC si l'information est disponible, sinon en heure locale, avec une granularité de 10 ms. Un fil Q&A communautaire rapporte que Windows n'affiche qu'une précision de 2 s sur exFAT.
  - source: https://learn.microsoft.com/en-us/windows/win32/sysinfo/file-times ; https://learn.microsoft.com/en-us/windows/win32/fileio/exfat-specification ; https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-fsa/4e3695bd-7574-4f24-a223-b4679c065b63 (extraits de recherche ; pages non lues)
  - éditeur: Microsoft Learn
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: FAT : modification 2 s, création 10 ms, accès 1 jour, heure locale ; exFAT : champ « 10msIncrement » jusqu'à 199 unités

### macOS

- **C29.** macOS Sonoma (14) exige l'autorisation de l'utilisateur avant qu'une appli accède aux données du conteneur d'une appli d'un autre développeur. L'autorisation dure tant que l'appli reste ouverte et se réinitialise à sa fermeture. Les applis d'un même Team ID en sont exemptées ; la clé NSDataAccessSecurityPolicy (Info.plist) permet une liste blanche explicite (AllowList).
  - source: https://developer.apple.com/videos/play/wwdc2023/10053/ (extrait de recherche)
  - éditeur: Apple (WWDC23, « What's new in privacy »)
  - date_pub: 2023-06
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: l'utilisateur accorde l'accès « before an app can reach data in another developer's application data container » (paraphrase de l'extrait)

- **C30.** Sur les forums développeurs Apple, des développeurs signalent que l'invite « would like to access data from other apps » réapparaît à chaque lancement. Une réponse l'explique : c'est un privilège TCC transitoire, valable le temps du processus. Des installeurs .pkg et des App Groups l'ont aussi déclenchée après des mises à jour de macOS.
  - source: https://developer.apple.com/forums/thread/742147 ; https://developer.apple.com/forums/thread/738627 (extraits de recherche)
  - éditeur: Apple Developer Forums (posts de développeurs)
  - date_pub: inconnue (fils de l'ère Sonoma/Sequoia)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « transient, process-lifetime group of TCC privileges »

## Tableau récapitulatif

**(1) Émulateurs Android**

| Émulateur | Emplacement des sauvegardes | Accessible à une appli tierce (SAF / non / Shizuku) |
|---|---|---|
| Règle générale | Android/data/<pkg> d'une autre appli | Non, même avec MANAGE_EXTERNAL_STORAGE ou par SAF (C1, C2) ; Shizuku/root non re-vérifiés ce round |
| RetroArch (Play Store) | Non établi ; build sans accès à tous les fichiers (C4) ; VFS SAF (C5) | SAF via DocumentsProvider, racines « core »/« user » avec IS_CHILD (C5), à tester ; SAF si un dossier partagé est choisi |
| RetroArch (hors Play, site web supposé) | Accès à tous les fichiers déclaré, donc stockage partagé possible (C4, inférence) | SAF (dossier partagé) + DocumentsProvider (C5) |
| Dolphin | Stockage propre à l'appli (inférence, C6) | SAF via DocumentsProvider (C6), à tester |
| PPSSPP | Dossier choisi par OPEN_DOCUMENT_TREE (C8) | SAF sur le même dossier (C8) |
| DuckStation | Non trouvé | Non trouvé |
| ARMSX2 (PS2) | Par défaut Android/data privé ; dossier personnalisé possible (C12) | Non par défaut ; SAF si dossier partagé (C12, basse) |
| NetherSX2 (PS2) | Non trouvé | Non trouvé |
| Azahar (3DS) | Dossier choisi par SAF (version Play) ; accès à tous les fichiers hors Play (C9) | SAF sur le même dossier ; pas de provider (C9) |
| Eden (Switch) | Stockage propre (inférence) ; MANAGE_EXTERNAL_STORAGE déclaré (C7) | SAF via DocumentsProvider avec IS_CHILD (C7), à tester |
| melonDS | Non établi ; dossiers choisis par SAF (C10) | SAF probable ; pas de provider (C10) |
| Vita3K | Accès à tous les fichiers (API > 29) + sélecteur SAF (C11) | Stockage partagé / SAF probable (C11) |

**(2) Firmwares CFW**

| Firmware CFW | Empaquetage d'une appli tierce | Syncthing intégré | Appareils typiques (SoC, RAM) | Système de fichiers |
|---|---|---|---|---|
| Batocera | Service shell dans /userdata/system/services, v38+ (C14) | Oui (C13) | Non trouvé | Non trouvé |
| Knulli | Menu Services hérité de Batocera (C15 ; mécanisme C14, inférence) | Oui (C15) | H700 : RG35XX Plus, 4×A53, 1 Go (C22) | SHARE en exFAT par défaut depuis Gladiator, ext4 en option (C16) |
| ROCKNIX | Unité systemd (C17) | Oui (C17) | Non trouvé | Non trouvé |
| muOS | Non trouvé | Oui, dans les « Web Services » (C20) | Non trouvé | Non trouvé |
| MinUI | Non trouvé (Paks non vérifiés) | Non établi | Non trouvé | Non trouvé |
| NextUI | « PAK Store » communautaire (C21) | Non établi | Non trouvé | Non trouvé |
| Onion OS | Appli communautaire injectée dans runtime.sh (C19) | Non (appli communautaire seulement) (C19) | Miyoo Mini Plus : SSD202D, 2×A7, 128 Mo (C22) | Non trouvé |
| spruce | Non trouvé (dossier App/ observé dans le dépôt) | Oui, avec contrôle de synchro à l'extinction (C18) | Non trouvé | Non trouvé |

## Pistes à suivre

- **Prototype Android, le point le plus décisif.** Depuis une appli tierce, lancer ACTION_OPEN_DOCUMENT_TREE sur les providers de Dolphin, d'Eden et de RetroArch, puis appeler takePersistableUriPermission. À vérifier en même temps dans la doc Android : que FLAG_SUPPORTS_IS_CHILD est bien la condition pour qu'une racine soit sélectionnable comme arbre (croyance non vérifiée), et ce qu'implique la permission MANAGE_DOCUMENTS qui protège le provider d'Eden (accès réservé au sélecteur système ? non vérifié). À mesurer aussi : la latence quand c'est le provider qui démarre le processus de l'émulateur. Si ça marche, ces trois émulateurs n'exigent ni Shizuku ni root.
- **Code d'emplacement précis.** Lire DirectoryInitialization.kt (Dolphin), build.gradle de RetroArch (quelle saveur va sur quel canal, répertoires par défaut), SetupFragment.kt (Azahar, dossier utilisateur ?), le code SRAM de melonDS, et le manifest d'ARMSX2 via `gh api repos/ARMSX2/ARMSX2/contents/...` (fork absent de l'index de recherche). Vérifier aussi l'état de distribution 2026 et l'emplacement des données de DuckStation Android et de NetherSX2.
- **Restrictions SAF d'Android 11+.** Re-vérifier dans la doc « Access documents and other files from shared storage » le blocage d'Android/data, de la racine du stockage et de Download (constat du round 1, pas re-vérifié ici).
- **Stratégie CFW.** Choisir entre « s'appuyer sur le Syncthing intégré » (Batocera/Knulli, ROCKNIX, muOS, spruce) et un démon natif. Pour cela, lire les docs d'empaquetage (applications muOS, Paks MinUI/NextUI, Apps Onion, unités systemd utilisateur ROCKNIX), l'avertissement de Knulli sur les E/S bloquantes et la logique de spruce (vérification de synchro à l'extinction), un schéma adapté aux appareils dont le Wi-Fi est coupé.
- **Activité des dépôts, à mesurer dans la durée et non sur un instantané.** knulli-cfw/distribution (fork, dernier push le 2026-06-16) : où se fait aujourd'hui le développement de Knulli ? Onion (dernier push le 2026-02-07), MinUI (2025-11-27).
- **Moteur de synchro.** Les horodatages FAT (2 s, heure locale) et exFAT (incréments de 10 ms, UTC optionnel) rendent fragile une détection de conflit fondée sur mtime (C28) ; envisager un hachage du contenu. Normaliser les noms selon C23 à C25. Vérifier la normalisation Unicode entre plateformes (NFC/NFD), non couverte ici.
- **macOS.** Lire la transcription de la session WWDC23 10053 et l'article https://support.apple.com/en-us/149699 (titre vu : « If an app asks for Full Disk Access or System & App Protection Override on your Mac »). Vérifier si ~/Library/Application Support/<autre appli> est protégé, et le modèle Developer ID + notarisation face à l'App Sandbox.
- **Matériel et systèmes de fichiers des autres appareils.** RG353 (RK3566), RG40XX, TrimUI Smart Pro, Miyoo Flip, Miyoo A30 ; systèmes de fichiers de ROCKNIX, muOS, Onion, MinUI et spruce.
- **iOS / Delta (question 5).** Non couvert, faute de budget.

## Cherché sans trouver

- Une requête booléenne `A OR B OR C` sur l'API de recherche de code GitHub (ancienne API) a renvoyé 0 résultat : l'opérateur OR ne semble pas pris en charge. Des requêtes séparées l'ont remplacée.
- **DocumentsProvider** : aucune occurrence pour PPSSPP, Azahar, melonDS et Vita3K, alors que la recherche était complète sur les branches par défaut indexées (INCOMPLETE=false, toutes les réponses affichées). C'est une absence de preuve (limites de l'index : branche par défaut, fichiers de moins de 384 Ko), pas une preuve d'absence.
- **ARMSX2** : aucune occurrence. Le dépôt est marqué fork et est sans doute hors de l'index de recherche de code (non vérifié).
- **DuckStation Android, NetherSX2** : aucun élément trouvé (pas de recherche dédiée faute de budget).
- **Chemins de sauvegarde par défaut** de RetroArch (Play), Dolphin, Eden et melonDS : non établis, seulement inférés.
- **Syncthing dans MinUI, NextUI et muOS (code)** : la recherche multi-dépôts « syncthing » a renvoyé 124 résultats, mais la sortie a été tronquée aux 78 premières lignes environ. Ces dépôts n'apparaissaient pas dans cette partie, ce qui **n'établit pas** l'absence. NextUI est un fork, probablement hors index.
- **Empaquetage d'applis tierces** : la structure d'une appli muOS (script de lancement), d'un Pak MinUI/NextUI, d'une App Onion et des unités systemd utilisateur de ROCKNIX n'a pas été trouvée. La recherche « NextUI pak launch.sh » n'a donné aucun résultat utile.
- **Microsoft** : la page « Maximum Path Length Limitation » (LongPathsEnabled, manifeste longPathAware) n'a pas été lue ; la page du FAT32 sur l'insensibilité à la casse n'a pas été cherchée séparément (C25 couvre le principe général).
- **Apple** : rien trouvé sur la protection de ~/Library/Application Support/<autre appli>, sur Full Disk Access, ni de doc Developer ID + notarisation face à l'App Sandbox ; seuls des extraits sur l'invite « App Data » de Sonoma.
