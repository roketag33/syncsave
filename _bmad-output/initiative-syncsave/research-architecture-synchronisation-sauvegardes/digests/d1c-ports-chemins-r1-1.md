---
dimension: d1c-ports-chemins
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 13
---
# Digest d1c-ports-chemins — round 1

Note de méthode : 8 sources lues (4 pour la partie A, 4 pour la partie B). Le budget de sources était épuisé après la 8e lecture, la recherche s'est donc arrêtée là. Les sources lues : SaveManager.cpp de SoH, Context.cpp de libultraship (commit épinglé par SoH), README de Zelda64Recomp, platform.c de sm64coopdx, helperFunctions.sh d'EmuDeck, fragments de la recherche de code GitHub dans le dépôt EmuDeck, guide Syncthing de Retro Game Corps, page « folders-filepaths » de RetroDECK. Les éléments marqués « extrait de recherche » viennent de résultats de recherche web sans lecture de la page : confiance basse.

## Constats

### Partie A — ports recompilés ou natifs

- **C1.** Ship of Harkinian (SoH) écrit ses sauvegardes dans un sous-dossier `Save` du « répertoire d'application » de libultraship. Chaque emplacement a son fichier `Save/file<N>.sav` (N = indice d'emplacement + 1), plus un fichier commun `Save/global.sav`.
  - source: https://github.com/HarbourMasters/Shipwright/blob/HEAD/soh/soh/SaveManager.cpp
  - éditeur: HarbourMasters (dépôt Shipwright)
  - date_pub: 2026-11-29 (dernier commit du fichier)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `GetPathRelativeToAppDirectory("Save")` … `("file" + std::to_string(fileNum + 1) + ".sav")` ; `sSavePath / std::string("global.sav")`

- **C2.** Les sauvegardes de SoH sont du JSON texte (bibliothèque nlohmann::json, écrit avec `dump(1)`), découpé en `sections` (`base`, `randomizer`, `sohStats`…) et porteur d'un numéro de version : un fichier sans version est rejeté. Inférence non testée : un format JSON texte se réutilise a priori tel quel d'un OS à l'autre, sans souci d'ordre des octets. La compatibilité entre versions différentes de SoH reste à vérifier.
  - source: https://github.com/HarbourMasters/Shipwright/blob/HEAD/soh/soh/SaveManager.cpp
  - éditeur: HarbourMasters
  - date_pub: 2026-11-29
  - consulté: 2026-12-06
  - confiance: haute (format) ; moyenne (portabilité entre OS, déduite)
  - classe: compat
  - appui: `nlohmann::json& sections = metaSaveBlock["sections"]` ; `WriteFileSafely(GetFileName(fileNum), saveBlock.dump(1))` ; log « Save at {} contains no version »

- **C3.** SoH écrit de façon sûre : il écrit d'abord `<fichier>.temp`, puis le renomme par-dessus le fichier final. Dans certains cas de chargement ou de conversion (contexte exact non lu), il renomme l'ancienne sauvegarde en `Save/file<N>-<horodatage unix>.bak`. L'ancien fichier unique `oot_save.sav`, à la racine du répertoire d'application, devient `oot_save.bak` lors du passage au dossier `Save`. Conséquence pour un agent de synchro : ignorer `*.temp` et `*.bak`, et s'attendre à un remplacement atomique du fichier (nouveau fichier, pas une modification en place).
  - source: https://github.com/HarbourMasters/Shipwright/blob/HEAD/soh/soh/SaveManager.cpp
  - éditeur: HarbourMasters
  - date_pub: 2026-11-29
  - consulté: 2026-12-06
  - confiance: haute (noms de fichiers) ; moyenne (moment exact des renommages)
  - classe: compat
  - appui: `tempFile += ".temp"` ; `std::filesystem::rename(tempFile, fileName, ec)` ; `"-" + std::to_string(GetUnixTimestamp()) + ".bak"` ; `GetPathRelativeToAppDirectory("oot_save.sav")` → `"oot_save.bak"`

- **C4.** Dans la version de libultraship épinglée par SoH (commit `da6daf1`), `Context::GetAppDirectoryPath` choisit le répertoire d'application comme suit :
  - Android → `SDL_AndroidGetExternalStoragePath()` ;
  - iOS → `$HOME/Documents` ;
  - macOS → la variable d'environnement `SHIP_HOME` (le `~` est développé, et un dossier « Application Support » est créé au nom du dernier élément du chemin) ;
  - Linux → `SHIP_HOME` si elle est définie ;
  - builds compilés `NON_PORTABLE` → `SDL_GetPrefPath(NULL, <nom court de l'app>)`.

  La fin de la fonction, qui donne la valeur par défaut des builds portables (Windows, AppImage sans `SHIP_HOME`), n'a pas été lue. Une fonction voisine, `GetAppBundlePath`, renvoie le dossier de l'exécutable (`GetModuleFileNameW` sous Windows, `/proc/self/exe` sous Linux), avec `"."` en dernier recours.
  - source: https://github.com/Kenix3/libultraship/blob/da6daf1a50a5e46d6641408d52227e31e85e46df/src/ship/Context.cpp
  - éditeur: Kenix3 / libultraship (bibliothèque commune des ports Harbour Masters)
  - date_pub: inconnue (commit épinglé dans le sous-module `libultraship` de Shipwright au 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute pour les branches lues ; valeur par défaut Windows/AppImage non établie
  - classe: compat
  - appui: `if (char* fpath = std::getenv("SHIP_HOME"))` ; `#ifdef NON_PORTABLE … SDL_GetPrefPath(NULL, effectiveAppName.c_str())` ; `SDL_AndroidGetExternalStoragePath()`

- **C5.** Sur la branche principale de libultraship, `src/ship/Context.cpp` (dernier commit 2026-07-29) ne contient plus ces fonctions. La recherche de code GitHub situe désormais `GetAppDirectoryPath` dans `src/ship/core/Context.cpp`. Une refactorisation est donc en cours, et elle peut changer la résolution des chemins dans les prochaines versions des ports.
  - source: https://github.com/Kenix3/libultraship (src/ship/Context.cpp sur main + `gh search code GetAppDirectoryPath`)
  - éditeur: Kenix3 / libultraship
  - date_pub: 2026-07-29 (dernier commit du fichier sur main)
  - consulté: 2026-12-06
  - confiance: moyenne (constat de structure ; nouveau code non lu)
  - classe: version
  - appui: aucune occurrence de « AppDirectory » dans `src/ship/Context.cpp@main` ; la recherche de code renvoie `src/ship/core/Context.cpp`

- **C6.** Zelda64Recomp (Majora's Mask via N64Recomp) documente l'emplacement des sauvegardes : Windows `%LOCALAPPDATA%\Zelda64Recompiled\saves` ; Linux `~/.config/Zelda64Recompiled/saves` ; macOS `~/Library/Application Support/Zelda64Recompiled/saves`.
  - source: https://github.com/Zelda64Recomp/Zelda64Recomp/blob/HEAD/README.md
  - éditeur: projet Zelda64Recomp (GitHub)
  - date_pub: 2026-09-25 (dernier commit du README) ; dernière release v1.2.2 du 2025-08-27
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: FAQ « Where is the savefile stored? », qui liste les trois chemins

- **C7.** Zelda64Recomp a un mode portable : un fichier `portable.txt` posé à côté de l'exécutable place les sauvegardes, la configuration et les mods dans le dossier de l'exécutable.
  - source: https://github.com/Zelda64Recomp/Zelda64Recomp/blob/HEAD/README.md
  - éditeur: projet Zelda64Recomp
  - date_pub: 2026-09-25
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « place a file named `portable.txt` in the same folder as the executable … save files, config files, and mods are placed in the same folder »

- **C8.** Zelda64Recomp fournit un binaire Linux et un Flatpak. Sur Steam Deck, le README conseille d'extraire le build Linux puis de l'ajouter à Steam : le chemin Linux de C6 devrait donc s'appliquer. Le README ne donne pas le chemin des sauvegardes dans le bac à sable du Flatpak, ni le format du fichier, et ne mentionne aucun build Android.
  - source: https://github.com/Zelda64Recomp/Zelda64Recomp/blob/HEAD/README.md
  - éditeur: projet Zelda64Recomp
  - date_pub: 2026-09-25
  - consulté: 2026-12-06
  - confiance: haute (ce qui est disponible) ; les absences sont relevées telles quelles
  - classe: compat
  - appui: « A Linux binary as well as a Flatpak is available … including on the Steam Deck » ; « extract the Linux build onto your deck … "Add to Steam" »

- **C9.** Zelda64Recomp a une sauvegarde automatique, désactivable dans le menu du jeu. Elle se déclenche toute seule et remplace la sauvegarde automatique ou de hibou précédente. Le fichier de sauvegarde change donc en cours de partie, pas seulement lors d'une sauvegarde manuelle : c'est un argument pour synchroniser à la fermeture du jeu plutôt qu'à chaque modification du fichier.
  - source: https://github.com/Zelda64Recomp/Zelda64Recomp/blob/HEAD/README.md
  - éditeur: projet Zelda64Recomp
  - date_pub: 2026-09-25
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « triggering automatically and replacing the previous autosave or owl save » ; « simply turn off autosaving in the ingame menu »

- **C10.** sm64coopdx (famille sm64ex) range ses données utilisateur sous Windows dans `%USERPROFILE%\AppData\Roaming\<dossier>` (FOLDERID_RoamingAppData). Sur les autres OS, il utilise `SDL_GetPrefPath("", <dossier>)`. Dans les deux cas, `<dossier>` est le premier qui existe et n'est pas vide entre `sm64coopdx` et `sm64ex-coop` (l'ancien nom), sinon `sm64coopdx`. Non vérifiés dans ce run : les chemins concrets que SDL renvoie sous Linux et macOS, et le nom du fichier de sauvegarde.
  - source: https://github.com/coop-deluxe/sm64coopdx/blob/HEAD/src/pc/platform.c
  - éditeur: coop-deluxe (sm64coopdx)
  - date_pub: 2026-05-09 (dernier commit du fichier)
  - consulté: 2026-12-06
  - confiance: haute (logique du code) ; basse (chemins SDL concrets, non vérifiés)
  - classe: compat
  - appui: `SHGetKnownFolderPath(&(FOLDERID_RoamingAppData), …)` ; `subdirs[] = { "sm64coopdx", "sm64ex-coop", "sm64coopdx", NULL }` ; `SDL_GetPrefPath("", subdirs[i])`

### Partie B — distributions qui déplacent les sauvegardes

- **C11.** EmuDeck (SteamOS/Linux) : la fonction `linkToSaveFolder <emu> <dossier> <chemin>` crée un lien symbolique `$savesPath/<emu>/<dossier>` qui pointe vers le vrai dossier de sauvegarde de l'émulateur. Le rangement se fait donc par émulateur, et le dossier `Emulation/saves` n'est qu'une façade faite de liens.
  - source: https://github.com/dragoonDorise/EmuDeck/blob/main/functions/helperFunctions.sh
  - éditeur: EmuDeck (dragoonDorise)
  - date_pub: 2026-09-28 (dernier commit du fichier ; dernier push sur le dépôt le 2026-12-04)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `setMSG "Linking $emu $folderName to the Emulation/saves folder"` ; `ln -snfv "$path" "$savesPath/$emu/$folderName"`

- **C12.** EmuDeck a ajouté une variante, `linkToSaveFolderPortable`, qui inverse le sens du lien : les vraies données vont dans `$savesPath/<emu>/<dossier>`, et le chemin d'origine de l'émulateur devient un lien vers ce dossier. La migration supprime l'ancien lien, copie sans rien écraser (`cp -a -n`) et renomme un dossier en conflit en `<chemin>.bak.<AAAAMMJJhhmmss>`. Les deux dispositions peuvent donc coexister selon l'émulateur et l'ancienneté de l'installation. Les émulateurs qui utilisent la variante n'ont pas été identifiés.
  - source: https://github.com/dragoonDorise/EmuDeck/blob/main/functions/helperFunctions.sh
  - éditeur: EmuDeck
  - date_pub: 2026-09-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `setMSG "Migrating $emu $folderName to the new saves layout"` ; `mv "$linkPath" "${linkPath}.bak.$(date +%Y%m%d%H%M%S)"` ; `ln -snfv "$realPath" "$linkPath"`

- **C13.** EmuDeck utilise aussi `moveSaveFolder`, par exemple pour DuckStation (memcards, savestates), MAME (`~/.mame/nvram`, `~/.mame/sta`), PCSX2 en Flatpak (`~/.var/app/net.pcsx2.PCSX2/config/PCSX2/memcards`) et ScummVM. Il réécrit aussi certaines configurations d'émulateurs pour les faire pointer vers `$savesPath` : `savepath` de ScummVM vers `$savesPath/scummvm/saves`, `savestate_directory` de RetroArch par override. Le corps de `moveSaveFolder` n'a été lu qu'en partie.
  - source: https://github.com/search?q=repo%3AdragoonDorise%2FEmuDeck+moveSaveFolder&type=code (fragments) + helperFunctions.sh
  - éditeur: EmuDeck
  - date_pub: inconnue (index de la branche main)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: `moveSaveFolder MAME saves "$HOME/.mame/nvram"` ; `newsavepath_directoryOpt=…"$savesPath/scummvm/saves"` ; `RetroArch_setConfigOverride 'savestate_directory'`

- **C14.** Correspondances EmuDeck relevées dans les fragments de code :
  - RetroArch : `retroarch/saves|states` → `$RetroArch_path/saves|states` ;
  - Dolphin : `dolphin/GC` → `~/.var/app/org.DolphinEmu.dolphin-emu/data/dolphin-emu/GC` (Wii probablement aussi, fragment tronqué) ;
  - PPSSPP → `~/.var/app/org.ppsspp.PPSSPP/config/ppsspp/PSP/SAVEDATA` ;
  - Flycast → `~/.var/app/org.flycast.Flycast/data/flycast/` ;
  - Ryujinx → `~/.config/Ryujinx/bis/user/save` (+ `saveMeta`) ;
  - Eden, Citron, Yuzu, Suyu → `${storagePath}/<emu>/nand/user/save/` ;
  - RPCS3 → `${storagePath}/rpcs3/dev_hdd0/home/00000001/savedata` (+ `trophy`) ;
  - Cemu → `${romsPath}/wiiu/mlc01/usr/save` ;
  - Xenia → `$romsPath/xbox360/content` ;
  - Vita3K → `$storagePath/Vita3K/ux0/user/00/savedata` ;
  - Azahar → `$storagePath/azahar/sdmc`.

  Les vraies sauvegardes se trouvent donc souvent hors de `Emulation/saves` : dans les bacs à sable Flatpak, dans `storage` (valeur de `$storagePath` non vérifiée) ou dans le dossier des ROMs.
  - source: https://github.com/search?q=repo%3AdragoonDorise%2FEmuDeck+linkToSaveFolder&type=code
  - éditeur: EmuDeck
  - date_pub: inconnue (index de la branche main)
  - consulté: 2026-12-06
  - confiance: moyenne (fragments de code primaire, fichiers complets non lus)
  - classe: compat
  - appui: `linkToSaveFolder ppsspp saves "$HOME/.var/app/org.ppsspp.PPSSPP/config/ppsspp/PSP/SAVEDATA"` ; `linkToSaveFolder eden saves "${storagePath}/eden/nand/user/save/"`

- **C15.** Plusieurs scripts EmuDeck (Cemu, Citron, Eden, Suyu, Yuzu) commencent par supprimer un lien existant, avec le commentaire « Fix for previous bad symlink ». Des liens erronés ont donc été déployés par le passé. Un agent de synchro doit résoudre les liens (`readlink -f`) et tolérer les liens cassés ou périmés.
  - source: https://github.com/search?q=repo%3AdragoonDorise%2FEmuDeck+linkToSaveFolder&type=code
  - éditeur: EmuDeck
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: `unlink "${savesPath}/Cemu/saves" # Fix for previous bad symlink`

- **C16.** Sous Windows, selon Retro Game Corps, une installation EmuDeck place RetroArch sous « C:\Users\%USERPROFILE%\emudeck\... » (chemin cité tel quel, imprécis) et non sous `C:\RetroArch-Win64`.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps (Russ)
  - date_pub: 2024-08-11 (dernière mise à jour annoncée 2025-01-16 ; date d'en-tête 2025-05-15)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « EmuDeck installs use a different path under "C:\Users\%USERPROFILE%\emudeck\..." »

- **C17.** RetroDECK est un Flatpak unique, `net.retrodeck.retrodeck`. Ses données modifiables sont sous `~/.var/app/net.retrodeck.retrodeck/{cache,config,data}/`, avec le fichier `config/retrodeck/retrodeck.cfg`. Le dossier utilisateur `<Dynamic Path>/retrodeck/` peut être placé où l'utilisateur veut. La page ne décrit ni les dossiers saves/states ni le mécanisme de redirection (réglage de configuration ou liens).
  - source: https://retrodeck.readthedocs.io/en/latest/wiki_development/general/folders-filepaths/
  - éditeur: RetroDECK (documentation officielle)
  - date_pub: inconnue (ni date ni version sur la page)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « Many files are later copied to `~/.var/app/net.retrodeck.retrodeck/config/` » ; dossier utilisateur `<Dynamic Path>/retrodeck/`

- **C18.** D'après des extraits de recherche de la documentation RetroDECK (pages non lues), les sauvegardes sont rangées par système depuis la version 0.5.0b (2022) : `~/retrodeck/saves/<système>/` et `~/retrodeck/states/<système>/`. Exception PPSSPP : `~/retrodeck/saves/PSP/PPSSPP-SA/` correspond au dossier `/PSP/SAVEDATA/` de PPSSPP.
  - source: https://retrodeck.readthedocs.io/en/latest/wiki_management/retrodeck-folders/ (extrait de recherche) ; https://retrodeck.readthedocs.io/en/latest/wiki_rd_versions/version_0.5.0b/0.5.0b/ (extrait de recherche)
  - éditeur: RetroDECK
  - date_pub: 2022 (notes 0.5.0b) ; page « retrodeck folders » : inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait de recherche : sauvegarde NES dans `~/retrodeck/saves/nes/`, état SNES dans `~/retrodeck/states/snes/`

- **C19.** Sur les firmwares basés sur RetroArch, Retro Game Corps constate deux choses. Les sauvegardes sont rangées par défaut par nom de cœur (muOS) ou par dossier de contenu (CrossMix). Les noms de fichiers sont tirés des noms de ROM. Partager une sauvegarde entre appareils suppose donc le même cœur (donc le même sous-dossier) et des noms de ROM identiques.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: les noms de sauvegarde viennent des noms de ROM ; rangement par nom de cœur par défaut, « same core » requis pour partager

- **C20.** muOS : sauvegardes dans `/mnt/mmc/MUOS/save/file` (une carte) ou `/mnt/sdcard/MUOS/save/file` (deux cartes), états dans `…/MUOS/save/state`, rangés par nom de cœur. Ce chemin a changé avec une mise à jour de muOS (note du guide datée du 30 octobre 2024). Un extrait de la documentation officielle de muOS (page non lue) indique plutôt `/run/muos/storage/save`, qui suit le stockage actif. Les deux sources se contredisent : à revérifier.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/ ; https://muos.dev/web/syncthing (extrait de recherche)
  - éditeur: Retro Game Corps ; muOS
  - date_pub: 2024-10-30 (MAJ des chemins muOS dans le guide) ; doc muOS : inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « mnt/mmc/MUOS/save/file » (une carte) / « mnt/sdcard/MUOS/save/file » (deux cartes)

- **C21.** ROCKNIX (anciennement JELOS) écrit par défaut les sauvegardes à côté des ROMs, avec les états dans un dossier à part sous le répertoire des ROMs. Le guide conseille de changer les réglages pour utiliser `/storage/.config/retroarch/saves`, rangé par cœur : mêler sauvegardes et ROMs « can really wreak havoc » avec Syncthing.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: moyenne (source secondaire datée ; ROCKNIX évolue vite)
  - classe: compat
  - appui: « storage/.config/retroarch/saves » après changement de réglages ; saves next to ROMs « can really wreak havoc »

- **C22.** Knulli et Batocera : le dossier à synchroniser est `/userdata/saves`. Les sauvegardes et les états y sont « dumped into the same folder », contrairement à la disposition RetroArch habituelle. L'auteur conseille de ne synchroniser qu'avec d'autres appareils Knulli ou Batocera. Le rangement par système (`/userdata/saves/<système>/`) n'est confirmé par aucune source lue.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/ (la page Syncthing de knulli.org donne aussi `/userdata/saves` en extrait de recherche)
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « userdata/saves » ; saves and states « dumped into the same folder »

- **C23.** CrossMix OS (TrimUI Smart Pro) : sauvegardes dans `/mnt/SDCARD/RetroArch/.retroarch/saves`, états dans `/mnt/SDCARD/RetroArch/.retroarch/states`. Le rangement par défaut se fait par dossier de contenu (par ex. NES) ; le guide le passe en nom de cœur.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: basse (firmware qui change vite, source de 2024-2025)
  - classe: compat
  - appui: « mnt/SDCARD/RetroArch/.retroarch/saves »

- **C24.** spruce (Miyoo A30) : sauvegardes dans `/mnt/SDCARD/Saves/saves`, états dans `/mnt/SDCARD/Saves/states`. La SNES y tourne avec le cœur Supafaust alors que la plupart des autres systèmes utilisent Snes9x : les dossiers par cœur ne correspondent donc pas d'un appareil à l'autre, et l'auteur synchronise à la main les seules sauvegardes. Il conseille aussi de mettre l'horloge (RTC) en UTC en cas de souci de fuseau horaire.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2025-01-16 (notes spruce mises à jour)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « mnt/SDCARD/Saves/saves » ; Supafaust contre Snes9x

- **C25.** Onion OS : le guide ne donne aucun chemin. Syncthing n'y est pas intégré : il faut Onion v4.3.1 ou plus et un Miyoo Mini Plus (modèle avec Wi-Fi).
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: Onion v4.3.1+ requis, Miyoo Mini Plus seulement, renvoi vers une vidéo externe

- **C26.** Android : RetroArch range ses fichiers dans `<racine du stockage>/RetroArch/saves` et `/states`. Les émulateurs autonomes gardent leurs données dans le stockage de l'application. Sans root, la synchro ne marche que pour ceux qui laissent choisir l'emplacement des sauvegardes (PPSSPP et Lime3DS sont cités). DuckStation et Dolphin sont cités comme exigeant le root (état 2024-2025, à revérifier).
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: basse (contraintes Android qui évoluent, source datée)
  - classe: compat
  - appui: « Device root directory > RetroArch > saves » ; synchro « without rooting » seulement si l'appli permet de choisir l'emplacement

- **C27.** Chemins RetroArch de référence cités par le guide : Windows `C:\RetroArch-Win64\saves` et `\states` ; Steam Deck (Flatpak) `/home/deck/.var/app/org.libretro.RetroArch/config/retroarch/saves` et `/states` ; macOS : fichiers RetroArch dans le dossier Documents.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « C:\RetroArch-Win64\saves » ; « /home/deck/.var/app/org.libretro.RetroArch/config/retroarch/saves »

- **C28.** Bonnes pratiques de synchro données par le même guide : quitter complètement le jeu et attendre avant d'éteindre, car la mise en veille puis la reprise perturbe la synchro ; préférer les sauvegardes SRAM (`.srm`) aux états, plus fragiles.
  - source: https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/
  - éditeur: Retro Game Corps
  - date_pub: 2024-08-11 (MAJ 2025-01-16)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: veille/reprise gênante, quitter le jeu ; save states « more fragile » que les sauvegardes SRAM

## Tableau récapitulatif

### (1) Ports

| Port | Fichier(s) et format | Windows | Linux / Steam Deck | macOS | Android | Format indépendant de l'OS ? |
|---|---|---|---|---|---|---|
| Ship of Harkinian | `Save/file<N>.sav` + `Save/global.sav`, JSON texte versionné ; écriture `.temp` puis renommage (C1, C2, C3) | répertoire d'app de libultraship ; valeur par défaut des builds portables non lue (C4) | `$SHIP_HOME` si définie, sinon `SDL_GetPrefPath` pour un build NON_PORTABLE (C4) ; cas AppImage/Flatpak non trouvé | `$SHIP_HOME` (C4) | `SDL_AndroidGetExternalStoragePath()` dans libultraship (C4) ; existence d'un build Android de SoH non vérifiée | probable (JSON texte, déduit) (C2) |
| 2Ship2Harkinian / Starship / SpaghettiKart | non trouvé (hypothèse : même mécanisme libultraship) | non trouvé | non trouvé | non trouvé | non trouvé | non trouvé |
| Zelda64Recomp | dossier `saves` ; nom et format du fichier non trouvés (C8) ; sauvegarde auto (C9) | `%LOCALAPPDATA%\Zelda64Recompiled\saves` (C6) ; mode portable via `portable.txt` (C7) | `~/.config/Zelda64Recompiled/saves` (C6, C8) ; chemin dans le Flatpak non trouvé | `~/Library/Application Support/Zelda64Recompiled/saves` (C6) | non trouvé | non trouvé |
| sm64coopdx (famille sm64ex) | nom du fichier non trouvé | `%APPDATA%\sm64coopdx` ou `\sm64ex-coop` (C10) | `SDL_GetPrefPath("", "sm64coopdx")` (C10) | idem (C10) | non trouvé | non trouvé |
| Perfect Dark (fgsfdsfgs) | non trouvé | non trouvé | non trouvé | non trouvé | non trouvé | non trouvé |

### (2) Distributions

| Distribution | Chemin des sauvegardes | Organisation | Particularités |
|---|---|---|---|
| EmuDeck (SteamOS) | `Emulation/saves/<emu>/<dossier>` (C11) | par émulateur (C11, C14) | liens symboliques vers les vrais dossiers (C11) ; variante au sens inversé (C12) ; `moveSaveFolder` + réécriture des configs (C13) ; vraies données souvent dans un Flatpak, `storage` ou le dossier des ROMs (C14) ; liens erronés par le passé (C15) |
| EmuDeck (Windows) | « C:\Users\%USERPROFILE%\emudeck\... » (C16, basse) | non trouvé | — |
| EmuDeck (Android) | non trouvé | non trouvé | — |
| RetroDECK | `~/retrodeck/saves/<système>/` (C18, basse) | par système (C18, basse) | Flatpak unique `net.retrodeck.retrodeck`, dossier utilisateur déplaçable (C17) ; exception PPSSPP `saves/PSP/PPSSPP-SA` (C18) |
| Batocera / Knulli | `/userdata/saves` (C22) | par système : non confirmé | sauvegardes et états dans le même dossier (C22) |
| ROCKNIX | à côté des ROMs par défaut ; `/storage/.config/retroarch/saves` après réglage (C21) | à côté des ROMs, ou par cœur après réglage (C21) | les sauvegardes mêlées aux ROMs compliquent la synchro (C21) |
| muOS | `/mnt/mmc/MUOS/save/file` ou `/mnt/sdcard/MUOS/save/file` ; doc officielle (extrait) : `/run/muos/storage/save` (C20) | par cœur (C20) | chemin changé fin 2024 ; contradiction à lever (C20) |
| MinUI / NextUI | non trouvé | non trouvé | — |
| Onion OS | non trouvé (C25) | non trouvé | Syncthing seulement sur Miyoo Mini Plus (C25) |
| spruce | `/mnt/SDCARD/Saves/saves` (C24) | par cœur (C24) | Supafaust contre Snes9x pour la SNES ; horloge en UTC (C24) |
| CrossMix OS | `/mnt/SDCARD/RetroArch/.retroarch/saves` (C23) | par dossier de contenu par défaut (C23) | — |
| Android (RetroArch / émulateurs autonomes) | `<racine>/RetroArch/saves` (C26) | selon les réglages RetroArch (C19) | émulateurs autonomes en stockage privé, root parfois requis (C26) |
| ES-DE Android / Daijishō | non trouvé | non trouvé | — |

## Pistes à suivre

- **Famille Harbour Masters.** Lire la fin de `GetAppDirectoryPath` (valeur par défaut des builds portables, probablement `"."`) et les lanceurs de SoH : AppRun de l'AppImage, Info.plist ou lanceur macOS qui fixerait `SHIP_HOME`, éventuel Flatpak `NON_PORTABLE`. Vérifier ensuite que 2Ship2Harkinian, Starship et SpaghettiKart utilisent le même `GetPathRelativeToAppDirectory("Save")` et le même JSON. Si oui, un seul adaptateur couvre toute la famille.
- **Refactorisation de libultraship** (`src/ship/core/Context.cpp`, C5). Risque que les sauvegardes changent de place dans une future version des ports : à surveiller.
- **Versions de SoH.** Compatibilité des sauvegardes JSON entre appareils qui n'ont pas la même version de SoH (sections versionnées, conversions et `.bak`, C2-C3). Risque qu'une version récente convertisse un fichier qu'une version plus ancienne ne saura plus lire.
- **Format des sauvegardes N64Recomp (librecomp).** À vérifier : le nom du fichier dans `saves/`, s'il s'agit d'une image brute de la flash ou de l'EEPROM N64, et l'ordre des octets. Selon la réponse, des échanges seraient possibles avec les sauvegardes d'émulateurs N64 (RetroArch/Mupen64Plus). Reste aussi à trouver le chemin dans le Flatpak de Zelda64Recomp.
- **sm64coopdx / sm64ex / Render96.** Non vérifiés : nom du fichier de sauvegarde, ordre des octets du binaire, option `--savepath` de sm64ex, sauvegardes en texte (option de compilation).
- **EmuDeck.**
  - Identifier les émulateurs passés à `linkToSaveFolderPortable`.
  - Documenter EmuDeck Windows et Android.
  - Étudier la sauvegarde cloud propre à EmuDeck (concurrent direct).
  - Consulter le suivi des bugs sur les liens cassés (C15).
- **Synchro déjà intégrée aux firmwares.** Syncthing est intégré dans Knulli (https://knulli.org/guides/syncthing) et muOS (https://muos.dev/web/syncthing, interface sur le port 7070), et ROCKNIX a une « cloud sync » (https://rocknix.org/configure/cloud-sync/). Sur ces appareils, mieux vaut peut-être interopérer que concurrencer. Lever aussi la contradiction sur le chemin muOS (C20).
- **Écosystème Steam Deck.** Le plugin Decky « decky-romm-sync » (https://danielcopper.github.io/decky-romm-sync/user-guide/save-file-extensions/) et la synchro des sauvegardes de RomM : concurrence ou intégration à étudier.
- **Correspondance entre appareils.** Faire correspondre les rangements par cœur, par système et par émulateur, ainsi que les noms de ROM (C14, C19, C22, C24). C'est probablement le cœur du problème produit, plus que le transport des fichiers.

## Cherché sans trouver

- **Lu, mais l'information n'y figure pas :**
  - README de Zelda64Recomp : pas de chemin dans le Flatpak, pas de format de fichier, pas de build Android.
  - Page « folders-filepaths » de RetroDECK : rien sur les dossiers saves/states, ni date ni version.
  - Extrait de libultraship : la fin de la fonction n'y est pas, donc la valeur par défaut sous Windows et en AppImage reste inconnue.
  - platform.c de sm64coopdx : pas de nom de fichier de sauvegarde.
  - Guide Retro Game Corps : ne couvre ni RetroDECK, ni MinUI/NextUI, ni RetroPie ; aucun chemin pour Onion ni pour ArkOS.
- **Recherche de code GitHub `linkToSaveFolder` sur tout GitHub** : rien d'exploitable. Relancée en se limitant au dépôt EmuDeck, elle a abouti.
- **Non recherché faute de budget** (plafond de 8 sources atteint) :
  - ports : Perfect Dark (README de fgsfdsfgs/perfect_dark), 2Ship2Harkinian, Starship, SpaghettiKart, sm64ex et Render96 ;
  - firmwares : wiki Batocera (rangement par système dans `/userdata/saves/<système>/`), MinUI/NextUI, chemins d'Onion, documentation officielle de ROCKNIX ;
  - frontends Android : ES-DE pour Android et Daijishō (stockent-ils des sauvegardes eux-mêmes ?) ;
  - documentation officielle d'EmuDeck pour Windows et Android.
