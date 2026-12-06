---
dimension: d1b-modernes
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 17
---
# Digest d1b-modernes — round 1

Note de méthode : 8 sources lues en entier ou par extraits ciblés, dont 4 fichiers de code source primaires (2 d'Eden, 1 de Xenia Canary, 1 de shadPS4). Le reste vient de fragments de la recherche de code GitHub (mode text-match : du code officiel, mais le document n'a pas été lu en entier) et d'extraits de recherche web. Ces deux types d'appui sont toujours marqués « basse ». En cours de route, la recherche de code GitHub a atteint sa limite de débit (10 requêtes/min), ce qui a empêché de vérifier RPCS3, Vita3K et les racines par OS de Cemu.

## Constats

### A. Nintendo Switch : paysage et maintenance

- **C1.** Un avis DMCA daté du 2026-02-12, publié dans le dépôt github/dmca, vise « Nintendo Switch emulators, including but not limited to Citron, Eden, Kenji-NX, MeloNX, Pine, Pomelo, Ryubing, Ryujinx, Skyline, Sudachi, Sumi, Suyu, and Yuzu ». Il liste environ 38 URL principales et plus de 200 forks ; GitHub indique avoir traité des réseaux de 127 et 218 dépôts. Motifs invoqués : contournement de mesures techniques (17 U.S.C. §1201) et usage des « prod.keys ».
  - source: https://github.com/github/dmca/blob/master/2026/02/2026-02-12-nintendo.md
  - éditeur: GitHub (dépôt public github/dmca). Le plaignant n'est pas nommé, mais l'avis renvoie aux jeux et à la console de Nintendo.
  - date_pub: 2026-02-12
  - consulté: 2026-12-06
  - confiance: haute
  - classe: policy
  - appui: liste des cibles citée ci-dessus. L'avis invoque aussi les décisions *Nintendo v. Tropic Haze* et *Nintendo v. Keighin*.

- **C2.** Le dépôt GitHub qui distribuait les binaires d'Eden (eden-emulator/Releases) renvoie HTTP 451 « Repository access blocked » (raison « dmca », bloqué le 2026-03-05T21:36:39Z). On ne peut donc plus récupérer les releases d'Eden via GitHub.
  - source: https://api.github.com/repos/eden-emulator/Releases/releases
  - éditeur: GitHub (API REST)
  - date_pub: 2026-03-05
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: `"message":"Repository access blocked","block":{"reason":"dmca","created_at":"2026-03-05T21:36:39Z"`

- **C3.** Le développement d'Eden continue hors de GitHub. Sa forge auto-hébergée git.eden-emu.dev sert le code le 2026-12-06. Le dernier commit touchant `src/core/file_sys/savedata_factory.cpp` date du 2026-11-09T19:16:23+01:00, et les en-têtes portent « Copyright 2026 Eden Emulator Project ». Selon un extrait de presse, l'équipe a déclaré que l'avis ne visait que le dépôt Releases, pas le code source.
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/core/file_sys/savedata_factory.cpp (et l'API des commits de ce dépôt)
  - éditeur: Eden Emulator Project
  - date_pub: 2026-11-09
  - consulté: 2026-12-06
  - confiance: haute (activité du code) ; aucune liste de releases Eden n'a été lue
  - classe: ecosystem
  - appui: `SPDX-FileCopyrightText: Copyright 2026 Eden Emulator Project` ; API : `"created":"2026-11-09T19:16:23+01:00"`

- **C4.** Le statut de Ryubing, principal fork de Ryujinx, est contesté et n'a pas été vérifié en source primaire. Les extraits de recherche donnent :
  - une build stable Flathub `io.github.ryubing.Ryujinx` publiée le 2026-04-19 ;
  - un miroir Codeberg avec des commits jusqu'en juillet 2026 ;
  - un article de septembre 2026 qui donne la 1.3.3 comme dernière stable ;
  - un arrêt du développement le 2026-02-16, selon tech-insider.org seul (site de registre SEO, faible qualité) ;
  - le retrait de l'émulation Switch par RetroDECK.

  Mon sondage de git.ryujinx.app (`/api/v4/projects/ryubing%2Fryujinx`, API de type GitLab) a renvoyé 404/405. Ce n'est pas concluant : la forge n'est peut-être pas une GitLab.
  - source: https://builds.flathub.org/status/io.github.ryubing.Ryujinx ; https://codeberg.org/Software_arch/Ryubing ; https://tech-insider.org/?p=34501 ; https://www.techpowerup.com/news-tags/Ryubing
  - éditeur: Flathub, Codeberg (miroir communautaire), tech-insider.org, TechPowerUp (extraits de recherche uniquement)
  - date_pub: 2026 (dates précises inconnues)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: ecosystem
  - appui: extraits de recherche : « latest stable release still sitting at version 1.3.3 » ; d'après la page de statut Flathub, build stable du 2026-04-19.

- **C5.** Citron : le 2026-12-06, `git.citron-emu.org` et `citron-emu.org` ne résolvent pas depuis cet environnement (curl code 6, HTTP 000), alors que git.eden-emu.dev et git.ryujinx.app répondent. Un extrait de presse décrit le site de Citron comme « appears to be dead » après la vague de février. Une seule source évoque une restauration de son infrastructure git. Statut incertain ; Citron n'est probablement plus distribué publiquement.
  - source: https://git.citron-emu.org/ (sondage direct) ; https://www.androidauthority.com/nintendo-switch-emulator-github-dmca-3640722/ (extrait)
  - éditeur: observation directe ; Android Authority
  - date_pub: 2026-02 (presse) ; 2026-12-06 (sondage)
  - consulté: 2026-12-06
  - confiance: basse (un échec DNS ponctuel peut être local)
  - classe: ecosystem
  - appui: `git.citron-emu.org HTTP:000`, `citron-emu.org HTTP:000` (exit code 6)

- **C6.** La recherche de code GitHub sur « imkvdb » retrouve le fichier d'Eden `src/common/fs/ryujinx_compat.cpp` recopié dans plusieurs dépôts dérivés : zortos293/Lichii, heydemoura/EglantinePS5, igawa6/eden-duo, xatyy/Eden4, Dimi-Sama/OrbitalsPCRecomp (`runtime/edenvk/...`). Le code d'Eden alimente donc d'autres forks et des projets de recompilation ; leur maintenance n'a pas été vérifiée.
  - source: https://api.github.com/search/code?q=imkvdb (liste de résultats)
  - éditeur: GitHub (recherche de code)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: ecosystem
  - appui: `zortos293/Lichii :: src/common/fs/ryujinx_compat.cpp` ; `heydemoura/EglantinePS5 :: Eglantine/src/common/fs/ryujinx_compat.cpp`

- **C7.** Eden v0.0.4-rc1 a introduit le « Ryujinx save linking », qui partage les sauvegardes d'un titre entre Eden et Ryujinx par un lien du système de fichiers. Les rc2 et rc3 corrigent de nombreux bugs :
  - sous Windows, la création du lien échouait souvent, surtout avec des espaces dans le chemin ;
  - un lien « From Eden » était détruit après une sauvegarde dans Ryujinx ;
  - la détection des liens était peu fiable.

  La rc1 avertit aussi qu'un correctif de gestion des profils peut faire perdre des sauvegardes.
  - source: https://newreleases.io/project/github/eden-emulator/Releases/release/v0.0.4-rc1 ; https://newreleases.io/project/github/eden-emulator/Releases/release/v0.0.4-rc2 ; https://newreleases.io/project/github/eden-emulator/Releases/release/v0.0.4-rc3
  - éditeur: newreleases.io (agrégateur des notes de release GitHub d'Eden, dépôt aujourd'hui bloqué, cf. C2)
  - date_pub: inconnue (vers 2025, non vérifié)
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche d'un agrégateur)
  - classe: compat
  - appui: « This release also fixes a lot of bugs related to Ryujinx save linking, as always back up your saves! »

### B. Switch : lignée Ryujinx (Ryujinx, Ryubing et forks)

- **C8.** La sauvegarde d'un titre est un dossier `<racine Ryujinx>/bis/user/save/<SaveDataId en 16 chiffres hexa minuscules>/0`. Eden construit ce chemin avec `std::format("{:016x}", save_id)`. EmuDeck pointe la même racine sur SteamOS : `/home/deck/.config/Ryujinx/bis/user/save`.
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/common/fs/ryujinx_compat.cpp ; https://emudeck.github.io/save-management/steamos/save-management/
  - éditeur: Eden Emulator Project (code d'interopérabilité) ; EmuDeck
  - date_pub: 2026 (en-tête copyright d'Eden) ; 2025-01-22 (EmuDeck)
  - consulté: 2026-12-06
  - confiance: haute pour la racine `bis/user/save` (deux sources indépendantes) ; le suffixe `/0` ne vient que d'Eden
  - classe: compat
  - appui: `return path / "bis" / "user" / "save" / hex / "0";`

- **C9.** Le chemin ne contient pas le Title ID. La correspondance TitleID → SaveDataId se trouve dans l'index `<racine Ryujinx>/bis/system/save/8000000000000000/0/imkvdb.arc`. Format, d'après le parseur d'Eden :
  - un en-tête de 12 octets avec la magie « IMKV » ;
  - puis des enregistrements « IMEN » de 0x8C (140) octets ;
  - dans chaque enregistrement, `title_id` (u64) à l'offset 0xC et `save_id` (u64) à l'offset 0x4C, lus dans l'ordre d'octets natif.

  Le parseur ne lit que ces deux champs et saute le reste. J'en déduis, sans l'avoir vérifié, qu'il saute aussi l'ID utilisateur.
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/common/fs/ryujinx_compat.cpp
  - éditeur: Eden Emulator Project
  - date_pub: 2026 (en-tête copyright)
  - consulté: 2026-12-06
  - confiance: moyenne (source primaire, mais c'est une implémentation d'interopérabilité tierce, pas le code de Ryujinx ou de LibHac)
  - classe: compat
  - appui: `path / "bis" / "system" / "save" / "8000000000000000" / "0" / "imkvdb.arc"` ; commentaire « imkvdb is 140 bytes »

- **C10.** Un dossier de sauvegarde Ryujinx contient au moins les sous-dossiers `0` et `1` : le code d'Eden porte le commentaire « TODO: what's the difference between 0 and 1? » et ne lit que `0`. Ryujinx stocke aussi des métadonnées dans `bis/user/saveMeta`, qu'EmuDeck lie par symlink à côté des sauvegardes.
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/common/fs/ryujinx_compat.cpp ; https://emudeck.github.io/save-management/steamos/save-management/
  - éditeur: Eden Emulator Project ; EmuDeck
  - date_pub: 2026 ; 2025-01-22
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: symlink `Emulation/saves/Ryujinx/saveMeta` vers `/home/deck/.config/Ryujinx/bis/user/saveMeta`

- **C11.** Sur SteamOS, avec une installation non-Flatpak gérée par EmuDeck, la racine Ryujinx est `/home/deck/.config/Ryujinx/`. L'identifiant Flatpak de Ryubing est `io.github.ryubing.Ryujinx`, ce qui placerait ses données sous `~/.var/app/io.github.ryubing.Ryujinx/` (sous-chemin exact non vérifié).
  - source: https://emudeck.github.io/save-management/steamos/save-management/ ; https://builds.flathub.org/status/io.github.ryubing.Ryujinx (extrait)
  - éditeur: EmuDeck ; Flathub
  - date_pub: 2025-01-22 (EmuDeck, qui décrit le Ryujinx d'origine, pas Ryubing) ; inconnue
  - consulté: 2026-12-06
  - confiance: basse (page EmuDeck ancienne pour Ryubing ; identifiant Flatpak tiré d'un extrait)
  - classe: compat
  - appui: « Saves: symlink Emulation/saves/ryujinx/saves → /home/deck/.config/Ryujinx/bis/user/save »

### C. Switch : lignée yuzu (Eden, et par héritage Citron, Sudachi…)

- **C12.** Dans Eden (code de 2026), l'emplacement historique des sauvegardes de jeu (types Account et Device) est `<NAND>/user/save/0000000000000000/<UserID>/<TitleID>/` :
  - `<UserID>` = `user_id[1]` puis `user_id[0]`, chacun formaté en 16 hexa MAJUSCULES (32 caractères au total) ;
  - `<TitleID>` = 16 hexa MAJUSCULES.

  Autres types :
  - System : `<NAND>/system/save/<SaveId>/<UserID>`
  - Temporary : `<NAND>/temp/0000000000000000/<UserID>/<TitleID>`
  - Cache : `<NAND>/user/save/cache/<TitleID>`

  Si le Title ID d'une sauvegarde vaut 0, Eden le remplace par l'ID du programme courant (règle tirée de switchbrew).
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/core/file_sys/savedata_factory.cpp
  - éditeur: Eden Emulator Project (code hérité de yuzu, « Copyright 2018 yuzu Emulator Project »)
  - date_pub: 2026-11-09 (dernier commit du fichier)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `std::format("{}save/{:016X}/{:016X}{:016X}/{:016X}", out, 0, user_id[1], user_id[0], ...)` avec `out = "/user/"`

- **C13.** Eden a ajouté un emplacement « futur » (présent au commit du 2026-11-09). Pour les sauvegardes Account et Device de la NAND utilisateur, `GetFullPath` teste d'abord :
  - `/user/save/account/<UUID.RawString()>/<TitleID & ~0xFF>/0`
  - `/user/save/device/<TitleID & ~0xFF>/0`

  Eden n'utilise ce chemin que s'il existe déjà ; sinon il retombe sur le chemin historique. Le Title ID y est masqué sur son octet bas. Le dossier final `0` ressemble à la disposition de Ryujinx (rapprochement de ma part, non documenté).
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/core/file_sys/savedata_factory.cpp
  - éditeur: Eden Emulator Project
  - date_pub: 2026-11-09
  - consulté: 2026-12-06
  - confiance: haute pour le comportement du code ; ce que désigne « future impl » n'est pas documenté
  - classe: compat
  - appui: « // For compat with a future impl. » ; « // Check if this location exists, and prefer it over the old. »

- **C14.** Eden écrit donc la même identité de profil sous deux formes :
  - dans le chemin historique, deux moitiés u64 (`user_id[1]` puis `user_id[0]`) : `"/user/save/{:016X}/{:016X}{:016X}"` ;
  - dans le chemin futur, `UUID::RawString()` : `"/user/save/account/{}"`.

  Les deux formes apparaissent dans `GetUserGameSaveDataRoot`. Un connecteur devra normaliser l'ID de profil avant de comparer deux appareils ou deux lignées (inférence).
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/core/file_sys/savedata_factory.cpp
  - éditeur: Eden Emulator Project
  - date_pub: 2026-11-09
  - consulté: 2026-12-06
  - confiance: haute (pour les deux formats ; la conséquence est une inférence)
  - classe: compat
  - appui: `return std::format("/user/save/account/{}", uuid.RawString());`

- **C15.** EmuDeck déplace la NAND de yuzu dans son dossier Emulation : les sauvegardes sont dans `Emulation/storage/yuzu/nand/user/save/`, avec un symlink `Emulation/saves/yuzu/`. Eden et Citron ne figurent pas sur la page.
  - source: https://emudeck.github.io/save-management/steamos/save-management/
  - éditeur: EmuDeck
  - date_pub: 2025-01-22
  - consulté: 2026-12-06
  - confiance: moyenne (page datée, yuzu seulement)
  - classe: compat
  - appui: « symlink Emulation/saves/yuzu/ → target Emulation/storage/yuzu/nand/user/save/ »

- **C16.** Eden sur Android : la NAND (donc les sauvegardes) est dans `Android/data/dev.eden.eden_emulator/files/nand`. Le stockage restreint d'Android (scoped storage) bloque l'accès direct ; le guide recommande l'import/export intégré « Manage save data ».
  - source: https://www.joeysretrohandhelds.com/resources/where-to-find-save-files-for-every-emulator-and-custom-firmware/
  - éditeur: Joey's Retro Handhelds (blog)
  - date_pub: inconnue (© 2026, commentaires de novembre 2024 à janvier 2026)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « internal storage > Android > data > dev.eden.eden_emulator > files > nand folder »

### D. RPCS3 (PS3)

- **C17.** Les sauvegardes RPCS3 sont dans `dev_hdd0/home/00000001/savedata/` (utilisateur PS3 « 00000001 »). EmuDeck déplace `dev_hdd0` vers `Emulation/storage/rpcs3/dev_hdd0/home/00000001/savedata`, ce qui montre que `dev_hdd0` est relocalisable. La structure par jeu (dossier `<TITLEID+suffixe>` contenant PARAM.SFO) n'a pas été vérifiée.
  - source: https://emudeck.github.io/save-management/steamos/save-management/ ; extraits concordants : https://androidgram.com/rpcs3-save-game-location-how-to-find-and-backup-your-progress/
  - éditeur: EmuDeck ; Android Gram (extrait)
  - date_pub: 2025-01-22 ; inconnue
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « symlink Emulation/saves/rpcs3/saves → target Emulation/storage/rpcs3/dev_hdd0/home/00000001/savedata »

- **C18.** Racine de configuration de RPCS3 : le dossier de l'exécutable sous Windows, `~/.config/rpcs3/` sous Linux et Steam Deck. Ces deux points ne viennent que d'extraits de recherche ; macOS et Flatpak n'ont pas été trouvés.
  - source: https://androidgram.com/rpcs3-save-game-location-how-to-find-and-backup-your-progress/ (extrait)
  - éditeur: Android Gram (secondaire)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait de recherche : dans le dossier RPCS3 sous Windows, sous `~/.config/rpcs3/` sous Linux et Steam Deck.

### E. Cemu (Wii U)

- **C19.** Le dossier de sauvegarde d'un titre Cemu est `<mlc>/usr/save/<TitleID haut, 8 hexa minuscules>/<TitleID bas, 8 hexa>/`. Il est calculé sur le Title ID de base (`GameInfo2::GetSaveFolder`, `SaveInfo::GetStorageSubpathByTitleId`). EmuDeck confirme la racine `mlc01/usr/save`. Les sous-dossiers `user/<persistent id>` et `common/` n'ont pas été vus.
  - source: https://github.com/cemu-project/Cemu/blob/main/src/Cafe/TitleList/SaveInfo.cpp (fragment de recherche de code) ; https://emudeck.github.io/save-management/steamos/save-management/
  - éditeur: Cemu project ; EmuDeck
  - date_pub: inconnue ; 2025-01-22
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: `// usr/save/<titleIdHigh>/<titleIdLow>/`

- **C20.** Les comptes Cemu, identifiés par un « persistent ID » sur 8 hexa, sont stockés dans `<mlc>/usr/save/system/act/<persistent_id>`.
  - source: https://github.com/cemu-project/Cemu/blob/main/src/Cafe/Account/Account.cpp (fragment)
  - éditeur: Cemu project
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: `ActiveSettings::GetMlcPath(fmt::format(L"usr/save/system/act/{:08x}", m_persistent_id))`

- **C21.** Mode portable de Cemu : s'il existe un dossier `portable` à côté de l'exécutable (sur macOS, à côté du bundle .app), Cemu tourne en mode portable. Ce code est compilé sous `#ifdef CEMU_ALLOW_PORTABLE`, et l'interface affiche « Cemu is running in portable mode ».
  - source: https://github.com/cemu-project/Cemu/blob/main/src/gui/wxgui/CemuApp.cpp (fragment)
  - éditeur: Cemu project
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: `fs::path portablePath = appPath.extension() == ".app" ? appPath.parent_path() / "portable" : exePath.parent_path() / "portable";`

- **C22.** Racines par défaut de Cemu :
  - Windows `%APPDATA%\Cemu`, Linux `~/.local/share/Cemu` (extraits de recherche seulement) ;
  - build Android `info.cemu.cemu` : par défaut `Android/data/info.cemu.cemu/files/mlc01/usr/save`, ou sous le dossier de données choisi à l'installation ;
  - EmuDeck place `mlc01` dans `Emulation/roms/wiiu/mlc01`, en natif comme sous Proton.
  - source: https://www.joeysretrohandhelds.com/resources/where-to-find-save-files-for-every-emulator-and-custom-firmware/ ; https://emudeck.github.io/save-management/steamos/save-management/ ; extraits web (recherche étendue)
  - éditeur: Joey's Retro Handhelds ; EmuDeck
  - date_pub: inconnue ; 2025-01-22
  - consulté: 2026-12-06
  - confiance: basse (Windows, Linux et Android) ; la partie EmuDeck seule serait « moyenne »
  - classe: compat
  - appui: « Internal Storage > Android > Data > info.cemu.cemu > files > mlc01 > usr > save folder »

### F. Xenia Canary (Xbox 360)

- **C23.** Dans Xenia Canary (`content_manager.cc`, dernier commit 2026-11-28), la racine d'un paquet de contenu est `<content_root>/<XUID 16 hexa MAJ>/<TitleID 8 hexa MAJ>/<type de contenu 8 hexa MAJ>/`, suivie du nom du conteneur.
  - Le XUID porté par le contenu est utilisé s'il est valide (≠ -1 et ≠ 0), sinon c'est celui du profil courant.
  - Les DLC sont forcés sous le XUID 0 (« All DLCs are stored in common directory »).
  - Les profils sont énumérés comme sous-dossiers de 16 hexa à la racine.

  La valeur attendue `00000001` pour le type « sauvegarde » n'apparaît pas dans l'extrait lu.
  - source: https://github.com/xenia-canary/xenia-canary/blob/canary_experimental/src/xenia/kernel/xam/content_manager.cc
  - éditeur: Xenia Canary project
  - date_pub: 2026-11-28 (dernier commit du fichier, 6fa2dcd83b)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `return root_path_ / xuid_str / title_id_str / content_type_str;`

- **C24.** Les commentaires du même fichier décrivent encore l'ancien format sans XUID (« content_root/title_id/content_type/ »), alors que le code insère le XUID (cf. C23). La documentation interne est en retard sur le code, donc les guides fondés sur l'ancien format risquent d'être obsolètes.
  - source: https://github.com/xenia-canary/xenia-canary/blob/canary_experimental/src/xenia/kernel/xam/content_manager.cc
  - éditeur: Xenia Canary project
  - date_pub: 2026-11-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `// Package root path:` `// content_root/title_id/content_type/` juste au-dessus du `return` qui inclut `xuid_str`

- **C25.** Emplacement de `content_root` : EmuDeck (Xenia Windows sous Proton) indique `Emulation/roms/xbox360/content`, c'est-à-dire un dossier `content` placé avec l'exécutable. Un guide tiers indique `Documents\Xenia\content` sous Windows, sans confirmation. Le mécanisme portable (portable.txt) n'a pas été vérifié.
  - source: https://emudeck.github.io/save-management/steamos/save-management/ ; extraits web
  - éditeur: EmuDeck ; guides tiers
  - date_pub: 2025-01-22 ; inconnue
  - consulté: 2026-12-06
  - confiance: basse (page EmuDeck antérieure au changement de disposition par XUID ; extrait non corroboré)
  - classe: compat
  - appui: « Xenia — Saves: Emulation/roms/xbox360/content (no symlink listed) »

- **C26.** Xenia Canary est activement développé : dernier commit sur `content_manager.cc` le 2026-11-28 (« [Kernel] Release title objects, modules and content on termination »).
  - source: https://github.com/xenia-canary/xenia-canary/commits/canary_experimental/src/xenia/kernel/xam/content_manager.cc
  - éditeur: Xenia Canary project
  - date_pub: 2026-11-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: `2026-11-28T15:40:51Z 6fa2dcd83b [Kernel] Release title objects, modules and content on termination`

### G. Vita3K (PS Vita)

- **C27.** Les sauvegardes Vita3K sont dans `ux0/user/00/savedata/<TitleID>/` (utilisateur « 00 »). EmuDeck utilise `Emulation/storage/Vita3K/ux0/user/00/savedata`, avec des dossiers nommés d'après le Title ID.
  - source: https://emudeck.github.io/save-management/steamos/save-management/
  - éditeur: EmuDeck
  - date_pub: 2025-01-22
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Saves: Emulation/storage/Vita3K/ux0/user/00/savedata … Save folders match the game's Title ID »

- **C28.** Sur Android, les sauvegardes Vita3K sont sous le dossier choisi à l'installation (« that folder you set > ux0 > … », dans une entrée en partie copiée de celle de Cemu). Le module `packages/savedata` de Vita3K expose `is_encrypted()` et `can_export()`, avec le commentaire « Only savedata that came from a PS Vita has the sealedkey needed to encrypt it again ». Vita3K gère donc le chiffrement et l'export des sauvegardes, ce qui peut servir de point d'intégration.
  - source: https://www.joeysretrohandhelds.com/resources/where-to-find-save-files-for-every-emulator-and-custom-firmware/ ; https://github.com/Vita3K/Vita3K/blob/master/vita3k/packages/include/packages/savedata.h (fragment)
  - éditeur: Joey's Retro Handhelds ; Vita3K project
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: `bool can_export(const fs::path &save_path);`

### H. shadPS4 (PS4)

- **C29.** Dossier utilisateur de shadPS4 (`path_util.cpp`, dernier commit 2026-10-07) : shadPS4 essaie d'abord `<répertoire de travail courant>/user` (`PORTABLE_DIR = "user"`). Attention : c'est le répertoire courant, pas celui de l'exécutable. À défaut :
  - macOS : `~/Library/Application Support/shadPS4`
  - Linux : `$XDG_DATA_HOME/shadPS4`, sinon `~/.local/share/shadPS4`
  - Windows : `%APPDATA%\shadPS4` (SHGetFolderPath CSIDL_APPDATA)

  Un commentaire contradictoire affirme que sous Windows le dossier portable est créé à la place ; le comportement réel sous Windows reste à vérifier.
  - source: https://github.com/shadps4-emu/shadPS4/blob/main/src/common/path_util.cpp
  - éditeur: shadPS4 Emulator Project
  - date_pub: 2026-10-07 (dernier commit du fichier, #5306)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `auto user_dir = std::filesystem::current_path() / PORTABLE_DIR;` ; « NOTE: On Windows we currently just create the portable directory instead. »

- **C30.** Disposition actuelle des sauvegardes shadPS4 : `<HomeDir>/<user_id>/savedata/<serial CUSAxxxxx>/<nom du dossier de sauvegarde>`.
  - `HomeDir` vaut `<dossier utilisateur>/home` par défaut (`HOME_DIR = "home"`), modifiable par le réglage `general.home_dir`.
  - L'utilisateur par défaut a l'ID `1000`.
  - Une fonction de migration déplace l'ancienne disposition `<dossier utilisateur>/savedata/1/...` vers `<home>/1000/savedata`.

  Les fragments de code du dépôt officiel concordent ; une lecture complète reste à faire.
  - source: https://github.com/shadps4-emu/shadPS4/blob/main/src/core/libraries/save_data/save_instance.cpp ; https://github.com/shadps4-emu/shadPS4/blob/main/src/core/user_manager.cpp ; https://github.com/shadps4-emu/shadPS4/blob/main/src/core/emulator_settings.cpp (fragments)
  - éditeur: shadPS4 Emulator Project
  - date_pub: inconnue (code 2026)
  - consulté: 2026-12-06
  - confiance: basse (fragments ; `HomeDir = user_dir / HOME_DIR` est en revanche confirmé dans `path_util.cpp`, lu)
  - classe: compat
  - appui: `return EmulatorSettings.GetHomeDir() / std::to_string(user_id) / "savedata" / game_serial;` ; `new_save_dir = ... / "1000" / "savedata"` ; `old_save_dir = ... / "savedata" / "1"`

- **C31.** shadPS4 est activement développé : en-tête « Copyright 2024-2026 shadPS4 Emulator Project », dernier commit sur `path_util.cpp` le 2026-10-07. Un gestionnaire d'utilisateurs (`user_manager.cpp`) crée un dossier home par utilisateur.
  - source: https://github.com/shadps4-emu/shadPS4/blob/main/src/common/path_util.cpp
  - éditeur: shadPS4 Emulator Project
  - date_pub: 2026-10-07
  - consulté: 2026-12-06
  - confiance: haute (activité) ; basse pour le détail du gestionnaire d'utilisateurs (fragment)
  - classe: ecosystem
  - appui: `2026-10-07T19:25:25Z 0fe263a476 fixed legancy network transfer issues (#5306)`

### I. Azahar (3DS)

- **C32.** Les sauvegardes 3DS d'Azahar sont sous `<sdmc>/Nintendo 3DS/<ID0>/<ID1>/title/`. ID0 (SYSTEM_ID) et ID1 (SDCARD_ID) sont des constantes de 32 zéros dans l'émulateur, donc identiques sur tous les appareils. Joey's Retro Handhelds donne le même chemin pour Android. Le sous-chemin par titre (`00040000/<TitleID bas>/data/…`) n'a pas été vu.
  - source: https://github.com/azahar-emu/azahar/blob/master/src/core/hle/service/fs/archive.h (fragment) ; https://github.com/azahar-emu/azahar/blob/master/src/core/file_sys/archive_source_sd_savedata.cpp (fragment) ; https://www.joeysretrohandhelds.com/resources/where-to-find-save-files-for-every-emulator-and-custom-firmware/
  - éditeur: Azahar project ; Joey's Retro Handhelds
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: moyenne (fragment de code et blog concordants)
  - classe: compat
  - appui: `static constexpr char SDCARD_ID[]{"00000000000000000000000000000000"};` ; `fmt::format("{}Nintendo 3DS/{}/{}/title/", sdmc_directory, SYSTEM_ID, SDCARD_ID)`

- **C33.** Sur macOS, le dossier utilisateur d'Azahar est `~/Library/Application Support/Azahar` (`EMU_APPLE_DATA_DIR`). Le code définit aussi les dossiers hérités de Citra et de Lime3DS (`Library/Application Support/Citra`, `…/Lime3DS`, et `Documents/Citra`, `Documents/Lime3DS` dans une autre branche de compilation). Azahar connaît donc les emplacements de Citra et Lime3DS, signe d'une lignée fusionnée avec migration.
  - source: https://github.com/azahar-emu/azahar/blob/master/src/common/common_paths.h (fragment)
  - éditeur: Azahar project
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (fragment)
  - classe: compat
  - appui: `#define EMU_APPLE_DATA_DIR "Library" DIR_SEP "Application Support" DIR_SEP "Azahar"` ; `LEGACY_LIME3DS_APPLE_DATA_DIR`

- **C34.** Sur Android, le dossier utilisateur d'Azahar est créé ou choisi au premier lancement. La release 2120.3 ajoute, pour les utilisateurs venant de Lime3DS sur Android, un choix entre le nouveau et l'ancien dossier ; le projet qualifie de bug la resélection forcée. La release 2116 annonce pour le bureau « Migrated to a new user data directory ».
  - source: https://www.joeysretrohandhelds.com/resources/where-to-find-save-files-for-every-emulator-and-custom-firmware/ ; https://newreleases.io/project/github/azahar-emu/azahar/release/2120.3 ; https://newreleases.io/project/github/azahar-emu/azahar/release/2116 (extraits)
  - éditeur: Joey's Retro Handhelds ; newreleases.io (agrégateur des releases GitHub d'Azahar)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « Desktop: Migrated to a new user data directory » (2116, extrait)

- **C35.** Racines Windows et Linux d'Azahar :
  - la page wiki « User Directory » (contenu de l'époque Citra) indique le dossier Roaming d'AppData sous Windows et `$XDG_DATA_HOME` sous Linux ;
  - les anciennes versions utilisaient un dossier `user` à côté de l'exécutable (mode portable hérité) ;
  - une liste tierce nomme le dossier de données `azahar-emu`, avec les anciens noms `citra-emu` et `lime3ds-emu`.
  - source: https://citra.azahar-emu.org/wiki/user-directory/ (extrait) ; https://abdess.github.io/retrobios/emulators/azahar/ (extrait)
  - éditeur: Azahar (wiki hérité de Citra) ; site tiers
  - date_pub: inconnue (probablement ancienne)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait : « Windows path under AppData/Roaming/Citra… older versions used a user folder next to the executable »

- **C36.** Exemple de disposition Flatpak pour la lignée Citra (EmuDeck) : les sauvegardes sont dans `/home/deck/.var/app/org.citra_emu.citra/data/citra-emu/sdmc` et les états dans `…/citra-emu/states`. Azahar n'est pas listé sur cette page de janvier 2025.
  - source: https://emudeck.github.io/save-management/steamos/save-management/
  - éditeur: EmuDeck
  - date_pub: 2025-01-22
  - consulté: 2026-12-06
  - confiance: moyenne (datée ; ne concerne pas Azahar directement)
  - classe: compat
  - appui: « Emulation/saves/citra/saves → /home/deck/.var/app/org.citra_emu.citra/data/citra-emu/sdmc »

### J. Transverse

- **C37.** EmuDeck centralise les sauvegardes avec des symlinks `Emulation/saves/<émulateur>/…` qui pointent vers les vrais dossiers. La page avertit qu'il faut sauvegarder la cible (« Target »), car sauvegarder le symlink ne préserve pas les fichiers. Un agent de synchro doit donc résoudre les liens.
  - source: https://emudeck.github.io/save-management/steamos/save-management/
  - éditeur: EmuDeck
  - date_pub: 2025-01-22
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: « be sure to use the Target location » ; sauvegarder le symlink « will not preserve the original save files »

- **C38.** Firmwares personnalisés : Knulli et Batocera rangent sauvegardes et états dans `/userdata/saves` ; muOS utilise `/MUOS/save/file/<core>` et `/MUOS/save/state/<core>`. ROCKNIX n'est pas couvert.
  - source: https://www.joeysretrohandhelds.com/resources/where-to-find-save-files-for-every-emulator-and-custom-firmware/
  - éditeur: Joey's Retro Handhelds
  - date_pub: inconnue (© 2026)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « Knulli and Batocera: /userdata/saves » ; « muOS: /MUOS/save/file/xxx »

- **C39.** Des outils tiers lisent déjà l'index Ryujinx `imkvdb` pour gérer ou transférer des sauvegardes : Matteo842/SaveState (`emulator_utils/ryujinx_manager.py`, gestionnaire multi-émulateurs), minhnhattonthat/ryujinx-tool (`imkvdb.py`), jhaizhou-ops/S2Arm (`SaveTransfer.cs`, `tools/save_import.py`). Ce sont des concurrents ou des références d'implémentation.
  - source: https://api.github.com/search/code?q=imkvdb (liste de résultats)
  - éditeur: GitHub (recherche de code)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (repérage seulement, non lus)
  - classe: landscape
  - appui: `Matteo842/SaveState :: emulator_utils/ryujinx_manager.py`

## Tableau récapitulatif

| Émulateur (statut) | Clé de la sauvegarde | Motif de chemin | Windows | Linux (natif / AppImage / Flatpak) | macOS | Android | Portable / relocalisation |
|---|---|---|---|---|---|---|---|
| Azahar (statut non vérifié ; releases 2116 et 2120.3 vues en extrait, C34) | ID0/ID1 constants (zéros) + Title ID (C32) | `sdmc/Nintendo 3DS/0…0/0…0/title/…` (C32) | AppData\Roaming (C35, basse) | `$XDG_DATA_HOME`, dossier `azahar-emu` (C35) ; exemple Flatpak lignée Citra (C36) | `~/Library/Application Support/Azahar` (C33) | dossier choisi au 1er lancement (C32, C34) | ancien `user` près de l'exe (C35) ; migration Citra/Lime3DS (C33, C34) |
| Eden (actif, commits nov. 2026, C3 ; releases GitHub bloquées, C2) | UUID de profil + Title ID (C12–C14) | `nand/user/save/0000000000000000/<UID hi+lo>/<TID>/` ; futur `user/save/account/<uuid>/<TID>/0` (C12, C13) | non trouvé | non trouvé (yuzu/EmuDeck : NAND relocalisée, C15) | non trouvé | `Android/data/dev.eden.eden_emulator/files/nand` (C16) | non trouvé ; lien Ryujinx (C7) |
| Ryujinx / Ryubing (statut contesté, C4) | SaveDataId alloué + index `imkvdb.arc` (C8, C9) | `bis/user/save/<SaveDataId>/0` (+`1`, `saveMeta`) (C8, C10) | non trouvé | `~/.config/Ryujinx` (C11) ; Flatpak `io.github.ryubing.Ryujinx` (C11) | non trouvé | non trouvé | non trouvé |
| Citron (incertain, C5) | non vérifié (lignée yuzu) | non vérifié | non trouvé | non trouvé | non trouvé | non trouvé | non trouvé |
| RPCS3 (statut non vérifié) | utilisateur `00000001` + dossier par jeu (C17) | `dev_hdd0/home/00000001/savedata/` (C17) | dossier de l'exe (C18) | `~/.config/rpcs3` (C18) ; `dev_hdd0` relocalisé par EmuDeck (C17) | non trouvé | non trouvé | `dev_hdd0` relocalisable (C17) |
| Cemu (statut non vérifié) | Title ID haut/bas ; comptes par persistent ID (C19, C20) | `mlc01/usr/save/<haut>/<bas>/` (C19) | `%APPDATA%\Cemu` (C22) | `~/.local/share/Cemu` (C22) ; EmuDeck : `mlc01` dans `roms/wiiu` (C22) | non trouvé | `info.cemu.cemu` ou dossier choisi (C22) | dossier `portable` (C21) |
| Xenia Canary (actif, C26) | XUID + Title ID + type de contenu (C23) | `content/<XUID>/<TitleID>/<type>/<conteneur>/` (C23, C24) | `Documents\Xenia\content` ? (C25) | via Proton/EmuDeck : `roms/xbox360/content` (C25) | non trouvé | non trouvé | non trouvé (portable.txt non vérifié) |
| Vita3K (statut non vérifié) | utilisateur `00` + Title ID (C27) | `ux0/user/00/savedata/<TitleID>/` (C27) | non trouvé | EmuDeck : `storage/Vita3K` (C27) | non trouvé | dossier choisi (C28) | non trouvé |
| shadPS4 (actif, C31) | user_id numérique (`1000` par défaut) + serial CUSA + dossier (C30) | `user/home/<uid>/savedata/<CUSA>/<dir>/` (C30) | `%APPDATA%\shadPS4` (C29) | `$XDG_DATA_HOME/shadPS4` ou `~/.local/share/shadPS4` (C29) | `~/Library/Application Support/shadPS4` (C29) | non trouvé | `<répertoire courant>/user` ; `home_dir` réglable (C29, C30) |

## Pistes à suivre

- **Identité inter-appareils (priorité 1).** Vérifier en source primaire comment chaque émulateur génère ses identifiants :
  - l'ID utilisateur par défaut de Ryujinx/Ryubing (`AccountManager.cs`) — souvenir non vérifié : un UUID constant ;
  - le profil par défaut d'Eden (`profile_manager.cpp`) : aléatoire à chaque installation ?
  - le XUID des profils Xenia Canary, l'user_id `1000` de shadPS4 et le persistent ID de Cemu (80000001 ?).

  La réponse décide si SyncSave doit traduire les identifiants de profil entre appareils.
- **Allocation des SaveDataId de Ryujinx.** Lire LibHac (`SaveDataIndexer`) pour confirmer que l'ID est alloué par installation, donc différent d'un appareil à l'autre. Déterminer ce qui se passe quand une sauvegarde arrive pour un titre absent d'`imkvdb.arc` sur l'appareil cible : faut-il écrire l'index, ou exiger un premier lancement du jeu ? SaveState, S2Arm et ryujinx-tool (C39) ont déjà traité ce cas.
- **Disposition « future » d'Eden (C13).** Suivre les commits et notes de release sur git.eden-emu.dev : une migration vers `account/<uuid>/<TID>/0` est-elle prévue, et quand ? Impact direct sur un connecteur Eden.
- **Liens Eden ↔ Ryujinx (C7).** Ce sont des liens symboliques ou des jonctions sous Windows. Un agent de synchro doit les détecter et les suivre, sous peine de double synchronisation ou de casse du lien.
- **Paysage Switch.**
  - Vérifier dans `github/dmca/2026/08` la seconde vague DMCA du 2026-08-17 (« 7 avis, plus de 400 dépôts »), qui ne vient que de tech-insider.org.
  - Établir la forge actuelle et les releases de Ryubing : git.ryujinx.app ne répond pas à l'API de type GitLab, la piste est Forgejo (`/api/v1/repos/ryubing/ryujinx/releases`).
  - Vérifier le statut de Citron, Kenji-NX, Sudachi et des forks d'Eden (Lichii, Eglantine).
- **shadPS4.** Confirmer par une lecture complète (`save_instance.cpp`, `user_manager.cpp`, notes de release) la version et la date d'introduction de `home/<uid>/savedata`, et la migration depuis `savedata/1`.
- **Android.** Eden renvoie vers son import/export intégré à cause du stockage restreint ; Azahar, Vita3K et Cemu utilisent un dossier choisi par l'utilisateur, peut-être via SAF. Un agent Android aura donc besoin d'une autorisation de dossier, ou d'une intégration côté émulateur. À creuser dans la dimension « plateformes ».
- **Racines par OS manquantes.** À compléter depuis le code : Eden (`path_util.cpp` et `fs_paths.h`, avec la liste des chemins hérités yuzu/Citron/Sudachi/Ryujinx qu'Eden semble connaître via `GetLegacyPath(EmuPath::RyujinxDir)`), Ryujinx (`AppDataManager.cs`), RPCS3 (`Utilities/File.cpp`), Cemu (`CemuApp.cpp`), Xenia (cvars `storage_root`/`content_root` dans `xenia_main.cc`), Vita3K (pref path). Relever aussi les identifiants Flatpak.

## Cherché sans trouver

- `AccountManager.cs` de Ryubing sur git.ryujinx.app : l'URL brute de type GitLab n'a rien renvoyé, et l'API GitLab a répondu 404 puis 405. L'ID de profil par défaut de la lignée Ryujinx n'est donc pas vérifié.
- Listes de releases en source primaire : celle d'Eden est bloquée sur GitHub (HTTP 451), les domaines de Citron ne résolvent pas, et l'API de Ryubing n'est pas concluante. Aucun statut de release de RPCS3, Cemu, Vita3K ou Azahar n'a été vérifié ce tour-ci, faute de budget.
- `portable.txt` dans Xenia Canary : la recherche de code GitHub ne renvoie rien, et le `content_root` par défaut n'est pas vérifié.
- Racines Windows, Linux et macOS d'Eden et son dossier portable `user` : non lus.
- RPCS3, Vita3K et les racines par OS de Cemu : les recherches de code ont été bloquées par la limite de débit GitHub ; il ne reste que des extraits web.
- Azahar : le sous-chemin par titre (`00040000/<bas>/data/00000001`) et les données extdata n'ont pas été observés. C'est important pour les jeux qui gardent leur progression en extdata.
- Cemu : les sous-dossiers `user/<persistent id>` et `common/` n'ont pas été observés. RPCS3 : la structure du dossier par jeu (`TITLEID+suffixe`, PARAM.SFO) non plus.
- Aucun retour d'expérience trouvé sur des UUID de profil Eden différents entre Steam Deck et Android. La recherche sur le forum Syncthing n'a rien donné de pertinent ; le fil « Syncthing Eden emulator sync between SteamDeck and Android handheld » (forum.syncthing.net), repéré au premier tour, n'a pas été lu.
- Aucun convertisseur yuzu ↔ Ryujinx maintenu n'a été vérifié, en dehors du lien intégré à Eden (C7) et des outils tiers repérés par recherche de code (C39).
