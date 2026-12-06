---
title: 'Recherche technique : architecture de synchronisation des sauvegardes de jeux émulés et de ports recompilés (SyncSave)'
type: 'technical'
topic: 'Architecture technique de SyncSave : synchronisation des sauvegardes de jeux émulés et de ports PC recompilés entre appareils'
decision: 'Comment architecturer SyncSave (synchronisation des seules sauvegardes, expérience type Steam Cloud, PC Windows/macOS/Linux, Steam Deck, consoles Android, consoles Linux à CFW) et quel périmètre technique pour le MVP'
source: 'run'
status: complete
preset: 'standard'
validation: 'normal'
red_team: 'off'
language: 'fr'
created: '2026-12-06'
updated: '2026-12-06'
claims_total: 153
claims_verified: 51
claims_unverified: 102
claims_disputed: 0
claims_overturned: 0
stale_claims: 31
---

# Recherche technique : architecture de synchronisation des sauvegardes (SyncSave)

**Décision servie :** comment architecturer SyncSave et quel périmètre technique retenir pour le MVP. SyncSave synchronise uniquement les sauvegardes de jeux émulés et de ports PC recompilés ou natifs. Appareils visés : PC Windows, macOS et Linux, Steam Deck/SteamOS, consoles Android et consoles Linux à firmware personnalisé (CFW). L'expérience visée est proche de Steam Cloud.

## Synthèse exécutive

**Ce que dit la recherche.** Le transport des fichiers n'est pas le problème difficile. Le difficile est de savoir quel fichier, sur quel appareil, est la sauvegarde de quel jeu. Selon l'émulateur, une sauvegarde est nommée d'après le fichier ROM, rangée par cœur, ou rangée sous un identifiant propre à l'installation. Les outils qui reflètent des dossiers (synchro cloud de RetroArch, Syncthing, rclone) ne font pas cette correspondance entre appareils hétérogènes [69][70][86][87].

**Architecture recommandée.**
- **Serveur médiateur hébergé.** Une API de métadonnées (Cloudflare Workers + D1) et des versions immuables stockées dans R2. Le stockage reste derrière une interface compatible S3, pour pouvoir passer à B2, le second choix (§6).
- **Agent local léger.** Un cœur en Go, avec le même binaire pour Windows, macOS, Linux, SteamOS et les CFW ARM. Android a une appli Kotlin, le Steam Deck un plugin Decky.
- **Adaptateurs déclaratifs par émulateur** (chemins, clé, format), dans un manifeste versionné.
- **Identité de jeu à trois niveaux :** empreinte normalisée de la ROM (méthode rcheevos), puis identifiant interne lu dans le chemin (serial, TitleID), puis liaison confirmée par l'utilisateur.

**Modèle de synchro.** C'est celui de RetroArch et de RomM : comparaison à trois points par empreinte (dernière version synchronisée par l'appareil, état local, version du serveur) et concurrence optimiste (refus 409). En cas de conflit, on garde les deux versions et on demande à l'utilisateur au lancement suivant ; jamais de décision sur la date de modification. On tire avant le lancement du jeu, on pousse après sa sortie, et on rattrape au réveil et au lancement suivant [69][91][96].

**Trois constats pilotent cette réponse.**
1. **Android 11+ ferme `Android/data` des autres applis**, même avec l'accès à tous les fichiers [101][102]. Il reste des voies d'accès émulateur par émulateur : DocumentsProvider exposé par Dolphin, Eden et RetroArch [108][109][110], dossier choisi par SAF pour PPSSPP et Azahar [13][111]. La version Android dépend donc d'un prototype.
2. **Sur Steam Deck en mode Jeu, le reaper de Steam tue les scripts enveloppes**, et le Wi-Fi est coupé pendant la veille [85][113]. Il faut des hooks Decky et un rattrapage au réveil [96][98].
3. **Le coût variable reste sous le centime par utilisateur et par mois**, à condition de ne pas sonder le stockage par LIST, une opération chère sur R2. Il faut consulter un manifeste par utilisateur ou synchroniser sur les événements de jeu [126][131].

**Périmètre MVP conseillé.**
- **Contenu :** sauvegardes en jeu seulement, sans save states.
- **Plateformes :** Windows, Linux, SteamOS (bureau et mode Jeu) et deux ou trois familles de CFW. Android vient en phase 1.5, après le prototype d'accès.
- **Émulateurs :** RetroArch (SRAM), PPSSPP, Dolphin (GCI), DuckStation, PCSX2 (cartes dossier, ou carte entière) et trois ports PC (Ship of Harkinian, 2Ship2Harkinian, Zelda64Recomp).
- **Switch :** best effort, hors MVP, à cause de la pression DMCA [18][19][20] et des identifiants propres à chaque appareil [26][30].

**Principale réserve.** Les dispositions de chemins changent selon les versions et les forks. Le cœur Flycast est passé du nom de fichier au GAME ID [77], et Eden prépare une seconde disposition [29]. L'API Decky est rétro-ingénierée [98]. Le vrai coût récurrent est l'entretien de la table d'adaptateurs.

## 1. Où et comment les sauvegardes sont stockées (D1)

Sources : code des émulateurs (branches par défaut lues le 2026-12-06), docs officielles, guides tiers. Une donnée qui ne repose que sur un guide tiers ou un extrait de recherche est marquée « basse ».

**Tableau 1.1 : émulateurs rétro**

| Émulateur | Emplacement par défaut | Format et clé | Portable ou relocalisable |
|---|---|---|---|
| **RetroArch** (release v1.22.2 du 2025-11-20 ; master identique sur ces points) [6] | `<savefile_directory>/<nom du cœur>/<rom>.srm`. Windows : `saves\` à côté de l'exe [5]. Linux : `~/.config/retroarch/saves` [4]. Flatpak : `~/.var/app/org.libretro.RetroArch/config/retroarch/saves` [49]. Android : `<stockage>/RetroArch/saves` ou dossier de l'appli, selon ce qui est inscriptible [4] | SRAM brute du cœur, nommée d'après le **nom de fichier** du contenu (fichier interne pour `archive#interne`) [2]. Défauts : rangement par cœur oui, par dossier de contenu non, écriture à côté du contenu non [3]. Compression RZIP optionnelle, désactivée par défaut [3][56] | Oui : `savefile_directory`, rangement par cœur ou par contenu, ou à côté du contenu [1][3] |
| **mGBA** (autonome) | non établi en source primaire ; pas d'appli Android ni iOS officielle [7] | `.sav` brut ; 16 octets d'horloge (RTC) ajoutés pour les jeux à horloge (basse) [58] | non vérifié |
| **melonDS** | non établi pour la version autonome ; Android : dossiers choisis par SAF [151] | sauvegarde brute ; le type de mémoire est déduit de la taille, qui doit être exacte [8] | non vérifié |
| **DeSmuME** | `Battery/` (basse) [17] | `.dsv` = sauvegarde brute + pied de fichier DeSmuME [57] | non vérifié |
| **DuckStation** | Windows `%LOCALAPPDATA%\DuckStation` (l'ancien `Documents\DuckStation` reste utilisé s'il existe) ; Linux `~/.local/share/duckstation` ; macOS `~/Library/Application Support/DuckStation` [9] | une carte mémoire par jeu, nommée d'après le **titre** tiré de la base de jeux (défaut du slot 1) ; modes par serial ou par nom de fichier au choix [72][73] | Oui : `portable.txt`. Distribution : AppImage ; ancien Flatpak à migrer ; Android sur Google Play, sans support [9] |
| **PCSX2** | `Documents\PCSX2`, `~/.config/PCSX2`, `~/Library/Application Support/PCSX2`, sous-dossier `memcards/` [11]. Flatpak : `~/.var/app/net.pcsx2.PCSX2/config/PCSX2/memcards` [47] | une carte « fichier » `.ps2` contient les sauvegardes de **tous** les jeux (8 Mo, la taille la plus compatible) ; seule la carte « dossier » isole les jeux [10] | Oui : `portable.ini`, `portable.txt` ou `-portable` [11] |
| **PPSSPP** | `PSP/SAVEDATA` dans la memstick : `memstick/` à côté de l'exe ou dans Documents (Windows), `~/.config/ppsspp` (Linux) [12]. Android avec stockage restreint : dossier choisi par l'utilisateur, mémorisé dans `memstick_dir.txt` [13]. Flatpak : `~/.var/app/org.ppsspp.PPSSPP/config/ppsspp/PSP` [47] | un dossier par sauvegarde, préfixé par l'**ID du jeu** (ex. `ULUS12345`) (basse) [76] | Oui, memstick déplaçable [12][13] |
| **Dolphin** | Windows `%AppData%\Dolphin Emulator` depuis 5.0-18242 ; Linux XDG ou `~/.dolphin-emu` ; macOS `~/Library/Application Support/Dolphin` ; Android `Android/data/org.dolphinemu.dolphinemu/files` depuis 5.0-15348, supprimé à la désinstallation [14]. Flatpak : `~/.var/app/org.DolphinEmu.dolphin-emu/data/dolphin-emu/GC` [47] | GameCube : slot A en mode **dossier GCI** par défaut, `<User>/GC/<région>/Card A/`, un fichier par jeu [15][62]. Wii : `Wii/title/00010000/<ID hex>/data/` (basse) [16] | Oui : `portable.txt`, option `-u`, `DOLPHIN_EMU_USERPATH`, registre [14] |

**Tableau 1.2 : émulateurs modernes**

| Émulateur (lignée) | Chemin de la sauvegarde | Partie propre à l'appareil | Statut 2026 |
|---|---|---|---|
| **Ryujinx et forks** (Ryubing, Hyjinx) | `bis/user/save/<SaveDataId, 16 hex>/0` ; la correspondance TitleID → SaveDataId est dans `bis/system/save/8000000000000000/0/imkvdb.arc` [24][25] | SaveDataId **séquentiel** par installation (`++_lastPublishedId`) [26], donc différent d'une machine à l'autre [75]. Profil par défaut constant (« RyuPlayer ») [27]. Eden et Lichii savent lire cet index [24][28] | `Ryubing/Ryujinx` répond 404 sur GitHub [23] ; Hyjinx actif (preview.248 du 2026-11-24) [22] |
| **Eden** (lignée yuzu) | `nand/user/save/0000000000000000/<UUID de profil>/<TitleID>/` ; une disposition plus récente n'est utilisée que si elle existe déjà [29][74] | UUID de profil **aléatoire** à la création du premier profil [30] | dépôt GitHub des releases bloqué (HTTP 451) depuis le 2026-03-05 [20] ; releases sur sa propre forge, v0.2.1 du 2026-06-01 [21]. Android : `Android/data/dev.eden.eden_emulator/files/nand` (basse) [39] |
| **Xenia Canary** | `content/<XUID>/<TitleID>/<type>/<conteneur>` [31] | XUID **aléatoire** par profil [32] | actif (commit du 2026-11-28) [31] |
| **Cemu** | `mlc01/usr/save/<TitleID haut>/<TitleID bas>/` [34] | compte par défaut constant `80000001` [33] | non étudié |
| **RPCS3** | `dev_hdd0/home/00000001/savedata/` [25] | utilisateur par défaut constant `00000001` [35] | non étudié |
| **Vita3K** | `ux0/user/00/savedata/<TitleID>/` [25] ; Android : dossier choisi, accès à tous les fichiers au-delà d'Android 10 [152] | utilisateur `00` constant [25] | non étudié |
| **shadPS4** | dossier utilisateur = `<répertoire courant>/user`, sinon `%APPDATA%\shadPS4`, `~/.local/share/shadPS4` ou `~/Library/Application Support/shadPS4` [36] ; sauvegardes sous `home/<1000>/savedata/<CUSA…>/` (basse) [37] | utilisateur par défaut constant (basse) [37] | actif (commit du 2026-10-07) [36] |
| **Azahar** (lignée Citra) | `sdmc/Nintendo 3DS/<ID0>/<ID1>/title/…` [38] ; Android : dossier choisi au premier lancement [111] | ID0 et ID1 **constants** (32 zéros), identiques sur tous les appareils [38][39] | non étudié |

**Tableau 1.3 : ports PC recompilés ou décompilés**

| Port | Emplacement | Format | Portable |
|---|---|---|---|
| **Ship of Harkinian** (Ocarina of Time) | `Save/file<N>.sav` et `global.sav` dans le dossier d'application de libultraship [40] | JSON versionné ; écrit dans `.temp` puis renommé ; copies `.bak` [40] | dossier d'application = `$SHIP_HOME` (Linux, macOS), `SDL_GetPrefPath` (builds non portables), stockage externe (Android), sinon `"."`, c'est-à-dire le **répertoire courant** [41] |
| **2Ship2Harkinian** (Majora's Mask) | `saves/file<N>.json` + copie de secours [43] | JSON version 8, écrit directement, sans fichier temporaire [43] | comme libultraship [41] |
| Ports libultraship à EEPROM | `default.sav` [42] | image brute de 512 octets, réécrite sur place [42] | comme libultraship [41] |
| **Zelda64Recomp** | `%LOCALAPPDATA%\Zelda64Recompiled\saves`, `~/.config/Zelda64Recompiled/saves`, `~/Library/Application Support/Zelda64Recompiled/saves` [44] | sauvegarde N64 ; autosave activé par défaut, donc le fichier change en cours de partie [44] | `portable.txt` [44] |
| **sm64coopdx** | `%APPDATA%\sm64coopdx` ou `SDL_GetPrefPath` [45] | image EEPROM de 512 octets [45] | non établi |
| **Perfect Dark** (port) | `--savedir`, sinon dossier de l'exe avec `--portable`, sinon répertoire courant, sinon home [46] | non établi | oui, par options [46] |

**Tableau 1.4 : distributions et CFW**

| Environnement | Emplacement | Remarque |
|---|---|---|
| EmuDeck (SteamOS, Windows) | façade de liens `Emulation/saves/<émulateur>/…` vers les vrais dossiers ; variante inversée et migration en `.bak.<horodatage>` [47] | sauvegarder la cible du lien, pas le lien [25] |
| RetroDECK | Flatpak unique `net.retrodeck.retrodeck` ; `~/retrodeck/saves/<système>/` (basse) [48] | — |
| Batocera, Knulli | `/userdata/saves`, sauvegardes et états mêlés [49] | — |
| ROCKNIX | à côté des ROM par défaut [49] | — |
| muOS | `/run/muos/storage/save/file/<cœur>/` ; autosave de la SRAM toutes les 60 s ; save state automatique [51] | rangement par cœur [51] |
| MinUI | `<SD>/Saves/<TAG>/<rom>.sav` [50] | clé = nom de la ROM [50] |
| spruce | `/mnt/SDCARD/Saves/saves` [49] | — |

**Quatre familles de clés.** Cette classification est le résultat central de D1.
1. **Nom du fichier ROM** : RetroArch, mGBA, melonDS, DeSmuME, MinUI et les CFW basés sur RetroArch. La clé dépend du nom de la ROM sur chaque appareil et, chez RetroArch, du dossier par cœur [2][49][50].
2. **Identifiant interne du jeu** : Dolphin GCI, PPSSPP, DuckStation (titre), RPCS3, Vita3K, Cemu, Azahar, shadPS4 [15][76][72][25][34][38][37]. La clé est la même sur tous les appareils, car l'utilisateur ou le profil par défaut y est constant.
3. **Identifiant interne + identifiant propre à l'appareil** : Ryujinx (SaveDataId séquentiel), Eden (UUID aléatoire), Xenia (XUID aléatoire) [26][30][32]. Il faut une table de traduction par appareil.
4. **Conteneurs multi-jeux** : carte fichier PCSX2 [10], cartes `.raw` de Dolphin (mode optionnel) [15]. L'unité synchronisable est la carte entière.

**Ports PC.** Les chemins sont fixes par OS (Zelda64Recomp) ou dépendent du répertoire courant (libultraship, Perfect Dark) [41][46]. L'agent doit découvrir le chemin réel (raccourci, configuration, processus) au lieu de le deviner. Sur Steam Deck, EmuDeck et RetroDECK ajoutent une couche de liens ou un Flatpak unique [47][48] : l'adaptateur doit suivre les liens jusqu'à la cible [25].

## 2. Compatibilité des sauvegardes entre appareils (D2)

**Même émulateur, autre OS : compatible en pratique.** Une sauvegarde en jeu est une image de la mémoire de sauvegarde du jeu, indépendante de l'hôte. Par exemple, RetroArch sur le web a la même compatibilité de sauvegardes que RetroArch classique [52], et Ship of Harkinian écrit du JSON texte [40]. Deux pièges subsistent :
- les règles de noms de fichiers (§5) ;
- la compression optionnelle de RetroArch. Un `.srm` compressé est un conteneur RZIP, en deflate jusqu'à v1.22.2 et en Zstandard sur master : l'outil qui le lit doit gérer les deux [56][3].

**Même système, émulateurs différents : conversion souvent nécessaire.**

| Cas | Différence | Conversion |
|---|---|---|
| N64 : cœur Mupen64Plus de RetroArch ↔ émulateurs à fichiers séparés | un `.srm` unique de taille fixe (≈ 290 Kio : EEPROM de 512 o ou 2 Kio, 4 Controller Paks, SRAM de 32 Kio, FlashRAM de 128 Kio) ↔ fichiers `.eep`, `.sra`, `.fla`, `.mpk` [54][55][146] | découpage ou assemblage, inversion d'octets éventuelle [54] |
| NDS : DeSmuME ↔ melonDS | `.dsv` = brut + pied DeSmuME ↔ brut de taille exacte [57][8] | retirer ou ajouter le pied [57] |
| GBA : mGBA ↔ autres | 16 octets de RTC en fin de fichier (basse) [58] | tronquer ou compléter |
| PS1 : DuckStation ↔ autres | une carte par jeu nommée par titre ; import de `.mcd`, `.mcr`, `.mc`, `.gme` (basse) [72][63] | import et export de cartes |
| GameCube : carte ↔ autre carte | dossiers GCI par région [62] ; sauvegardes liées au numéro de série de la carte (F-Zero GX) [53] | réécriture du serial et de la somme de contrôle, jeu par jeu [53] |
| PS2, NDS, 3DS, Switch | aucun module dans save-file-converter [52] | outils tiers, ou rien |

save-file-converter liste aussi des paires incompatibles, par exemple PS1 Beetle HW ↔ DuckStation [52].

**Save states : à exclure du MVP.**
- Ils ne sont pas garantis d'une version à l'autre : PCSX2 refuse un state plus récent ou d'une autre version majeure [59][60].
- Chez PPSSPP, un « time warp » peut amener certains jeux à refuser de charger ou d'enregistrer [61].
- ROCKNIX prévient qu'ils cassent souvent d'une version d'émulateur à l'autre [64].
- Ils sont volumineux : 50 à 500 Mo par state Dolphin (basse) [149].
- Le guide Retro Game Corps conseille de préférer les sauvegardes SRAM [49].

**Région.** La clé interne contient la région : serial PSP `ULUS` ou `ULES` [76], dossiers GCI par région [62]. Pour l'émulateur, une version d'une autre région est donc un autre jeu, et la conversion dépend de chaque jeu. Recommandation : traiter les régions comme des jeux distincts, avec une liaison manuelle optionnelle.

**Conversions réalistes.** Le MVP n'en fait aucune automatiquement : il synchronise au sein d'une même famille d'émulateur ou de cœur. En phase 2, trois conversions sont documentées et peu risquées : N64 (RetroArch ↔ fichiers séparés), NDS (`.dsv` ↔ `.sav`) et RTC GBA [52][54][57].

## 3. Identifier le même jeu (D3)

**Méthodes des outils existants**

| Outil | Méthode | Limite |
|---|---|---|
| Synchro cloud de RetroArch | aucune identification : dossiers entiers, clé = chemin relatif, MD5 par fichier [69][70] | exige les mêmes noms de ROM et les mêmes réglages de rangement sur tous les appareils [70] |
| Scanner de RetroArch | CRC (cartouches) ou serial (disques), comparé à libretro-database [68] | ne nomme pas les sauvegardes |
| RetroAchievements (rcheevos) | MD5 normalisé par console : en-têtes NES, FDS, SNES, 7800 et Lynx retirés ; N64 ramené en big-endian ; exécutable de boot pour PS1 et PS2 ; `PARAM.SFO` + `EBOOT.BIN` pour PSP ; nom du set pour l'arcade [65][67]. API C `rc_hash_generate_from_file`, lecteur de disque remplaçable [66] | Wii et 3DS non documentées ; formats lus par le lecteur CD par défaut (CHD ?) non établis [65][66] |
| RomM | CRC32, MD5, SHA-1, empreinte RetroAchievements et SHA-1 interne des CHD [71]. Protocole de sync : c'est le client qui fournit le `rom_id` [91]. Passerelle WebDAV : rapprochement par nom de fichier [93] | le SHA-1 d'un CHD ne se compare pas aux hachages Redump par piste (basse) [79] |
| DuckStation | carte nommée d'après le titre de sa base de jeux (serial → titre) [72][73] | dépend de la base de DuckStation |
| DAT No-Intro | checksums calculés sans en-tête pour la NES (basse) [78] | un dump avec en-tête ne correspond pas |
| Flycast (cœur libretro) | passé du nom de fichier au GAME ID, ce qui a cassé LaunchBox (basse) [77] | la règle change avec la version du cœur |

**Identité canonique recommandée : trois niveaux.**
1. **Empreinte de contenu normalisée** (règles rcheevos), quand la ROM est présente. Elle ne dépend ni du nom de fichier ni du format de dump (z64, v64 ou n64 ; en-tête iNES) [65][67]. L'agent la calcule et la met en cache par (chemin, taille, mtime). C'est aussi l'une des empreintes que calcule RomM [71].
2. **Identifiant interne lu dans le chemin de sauvegarde**, pour les familles 2 et 3 (serial, TitleID, GAME ID). La ROM n'est alors pas nécessaire [76][15][29].
3. **Liaison confirmée par l'utilisateur**, quand ni 1 ni 2 ne suffit (hack, traduction, autre région, ROM absente). Elle est mémorisée côté serveur.

**Clé et liaison locale.** La clé canonique d'une sauvegarde est (système, identité du jeu, famille de format, emplacement). La liaison locale (chemin, nom, profil) est propre à chaque appareil et vient de l'adaptateur :
- les dossiers de profil existants sont énumérés, jamais construits, selon la règle d'Argosy [99] ;
- pour Ryujinx, l'adaptateur lit l'index `imkvdb`, comme Eden et Lichii [24][28].

C'est ce qui permet de reprendre sur la console une partie commencée sur PC, même quand les ROM portent des noms différents. La passerelle de RomM, qui rapproche par nom, ne le permet pas [93].

## 4. Moteur de synchronisation : art antérieur et modèle recommandé (D4)

**Art antérieur**

| Système | État suivi | Conflit | Déclencheurs |
|---|---|---|---|
| Synchro cloud de RetroArch (v1.22.2 ; master de novembre 2026) | manifeste serveur + `manifest.local` + état du disque ; JSON chemin + MD5 ; pierres tombales pour les suppressions [69] | détecté, **non résolu** par défaut : le fichier est exclu jusqu'à résolution manuelle ; Keep Local et Keep Server seulement sur master [69][70] ; copie dans `cloud_backups` en mode non destructif [69] | démarrage, retour au menu, retour au premier plan sur iOS [70] ; master attend que le cœur ait écrit la SRAM [69] |
| Steam Cloud | Auto-Cloud : racines, motifs, racines de remplacement par OS (Root Overrides) [80] | dialogue au lancement, l'utilisateur choisit (basse) [81] | avant et après chaque session ; Dynamic Cloud Sync, à activer par le jeu : upload à la veille, download à la reprise [80]. Ne couvre pas les raccourcis non-Steam (basse) [153] |
| Syncthing | index par fichier [86] | la version dont la mtime est la plus ancienne devient `.sync-conflict-…` [86] | continu : watcher (10 s), scan horaire [86] |
| rclone bisync | listings du passage précédent (taille + mtime) [87] | `--conflict-resolve none` par défaut ; abandon au-delà de 50 % de suppressions ; la doc prévient qu'un fichier modifié pendant le passage peut être perdu [87] | à la demande |
| EmuDeck CloudSync | empreinte `.hash` par dossier, fichiers de premier niveau seulement [88] | pas de comparaison par fichier ; dialogue « écraser tout le dossier » [88] | lanceur : pull avant, push après ; pull en régression (#1676) [89] |
| Ludusavi | manifeste YAML des emplacements (16 placeholders) [82] ; transport rclone [84] | avertit sans toucher au cloud [84] | `wrap` : restauration avant, backup après ; tué par l'overlay Steam en mode Jeu [83] |
| RomM (5.4.1 stable) | baseline par appareil ; clé (`rom_id`, slot) ; MD5 ; versions par slot [90][91] | détecté (`conflict`), jamais résolu ; 409 sur un upload concurrent [91][92] ; la doc suggère de garder les deux [91] | à l'initiative du client [91] |
| Tender (Steam Deck → RomM) | `last_sync_hash` et `last_sync_server_hash` par fichier [96] | décision côté client, jamais sur la mtime ; fenêtre Keep Local / Use Server / Cancel au lancement suivant [96] | porte de pré-lancement (`RegisterForGameActionStart`), sync post-sortie (`RegisterForAppLifetimeNotifications`) [96][98] |

**Modèle recommandé pour SyncSave**

1. **Objets et versions.** Une sauvegarde est un objet logique (clé canonique, §3), fait d'un ou plusieurs fichiers. Chaque version est un blob immuable adressé par son empreinte, accompagné de métadonnées : appareil, date, taille, empreinte. On garde N versions par objet ; RomM en garde 10 par défaut quand le nettoyage automatique est activé [91].
2. **Décision à trois points.** Pour chaque objet, l'agent compare trois états : sa base (la dernière version qu'il a synchronisée), l'état local et la tête du serveur. Local seul modifié : upload. Serveur seul modifié : download. Les deux modifiés : conflit. C'est la règle de RetroArch et de RomM [69][91]. Une suppression laisse une pierre tombale, pour qu'une sauvegarde supprimée ne ressuscite pas [69][91].
3. **Concurrence optimiste.** Chaque upload indique la version de base attendue ; le serveur répond 409 si la tête a changé entre-temps [92]. Pas de verrou global.
4. **Conflits : ne rien perdre et demander plus tard.** Le serveur garde les deux versions, et l'appareil garde sa copie locale en archive. L'utilisateur tranche au lancement suivant, avec la taille, la date et l'appareil d'origine sous les yeux. C'est ce que font Tender et Steam [96][81]. Aucun choix automatique sur la date : la mtime FAT a une résolution de 2 s et les horloges dérivent [122][96].
5. **Garde-fous d'écriture.**
   - Ne jamais uploader un fichier vide ou rétréci de façon implausible [96].
   - Écrire chaque download dans un fichier temporaire, puis le renommer de façon atomique après une copie de secours [96][69].
   - Ne pas toucher un fichier que l'émulateur tient encore ouvert ; RetroArch master diffère ses écritures pour cette raison [69].
   - Attendre que le fichier soit stable, car certains ports écrivent sur place [43][42].
   - Normaliser les noms : casse, caractères interdits sous Windows [121].
6. **Déclencheurs.**
   - **Pull bloquant avant le lancement.** Le jeu ne démarre qu'une fois la sync faite. Sinon, un frontend qui lance le cœur trop tôt charge l'ancienne sauvegarde, puis la repousse comme la plus récente [93][96].
   - **Push après la sortie.**
   - **Watcher avec anti-rebond**, en filet de sécurité ; Syncthing regroupe les changements sur 10 s [86].
   - **Rattrapage au démarrage, au réveil et au lancement suivant.** Les hooks de sortie peuvent être tués et le réseau absent [85][113].
   - **« Synchroniser maintenant »**, à la main.
   - Pas de sondage périodique par LIST, pour des raisons de coût (§6).

## 5. Contraintes des plateformes (D5)

| Plateforme | Contraintes dures | Conséquence pour SyncSave |
|---|---|---|
| **Android 11+** | Le dossier `Android/data/<pkg>` d'une autre appli est inaccessible, même avec MANAGE_EXTERNAL_STORAGE et par SAF [101][102]. Sur Google Play, MANAGE_EXTERNAL_STORAGE n'est accordé que pour des usages listés, dont la sauvegarde et la restauration, après examen [103][102]. L'appli Syncthing officielle a quitté Play puis a été abandonnée [104]. Les services `dataSync` au premier plan sont limités à 6 h par 24 h pour les applis qui ciblent Android 15 [105][106]. Shizuku passe par ADB, doit être relancé à chaque redémarrage et reste fragile (basse) [112] | Accès émulateur par émulateur. DocumentsProvider de Dolphin, Eden et RetroArch, à prototyper [109][110][108]. Dossier SAF choisi pour PPSSPP, Azahar, melonDS et Vita3K [13][111][151][152]. Les builds Play de RetroArch et d'Azahar retirent l'accès à tous les fichiers [107][111]. Syncs courtes, au premier plan ou sur action de l'utilisateur |
| **SteamOS / Steam Deck** | Système immuable : on installe en Flatpak ou dans `/home` [113]. Dans Flatpak, la permission `home` exclut `~/.var/app` : l'accès aux données d'une autre appli doit être demandé explicitement [114]. En mode Jeu, le reaper de Steam tue l'arbre de processus du jeu, scripts enveloppes compris [85][83]. Le Wi-Fi est coupé pendant la veille [113][115] | Agent hors Flatpak (dossier utilisateur + service utilisateur), ou Flatpak avec un `--filesystem` par émulateur. Plugin Decky pour les hooks du mode Jeu [96][98]. `unAppID` vaut 0 pour les raccourcis non-Steam : il faut identifier la session par le gameID 64 bits [98][97]. Rattrapage au réveil |
| **CFW Linux** (Batocera/Knulli, ROCKNIX, muOS, spruce, MinUI, Onion) | Syncthing est déjà intégré à plusieurs firmwares [116][117][118][119] ; sur Onion, c'est une appli communautaire [125]. Le format de paquet change selon le CFW : Grout en publie 17 [100]. La partition SHARE de Knulli est en exFAT (basse) [120], et un gros dossier Syncthing peut y bloquer la carte SD (basse) [119]. La Miyoo Mini Plus n'a que 128 Mo de RAM (basse) [123]. Le Wi-Fi est souvent coupé | Un binaire ARM statique et sobre, empaqueté par CFW. Sync au lancement et à la sortie, via les hooks du frontend ou un watcher, plus une vérification à l'extinction comme le fait spruce [118] |
| **Tous OS, systèmes de fichiers** | Windows interdit certains caractères (`<`, `>`, `:`, `"`, `/`, `\`, `?`, `*`, barre verticale) et certains noms (CON, NUL, COM1…), ainsi qu'un espace ou un point final ; la casse n'est pas garantie [121]. Sur FAT, la mtime a une résolution de 2 s, en heure locale ; sur exFAT, 10 ms (basse) [122] | Normaliser les clés ; décider sur l'empreinte, jamais sur la mtime |
| **iOS / iPadOS** | L'accès aux fichiers d'une autre appli n'est pas établi (bac à sable présumé). RetroArch synchronise par WebDAV ou iCloud [70] | Pas d'agent iOS. SyncSave peut servir de cible WebDAV compatible RetroArch, comme RomM [93][94] |
| **macOS** | Depuis Sonoma, une invite d'autorisation protège les conteneurs des applis d'autres éditeurs (basse) [124] | Peu d'impact si les émulateurs écrivent hors conteneur, dans `~/Library/Application Support` (non vérifié). Agent signé et notarisé |

## 6. Backend et stack client (D6, méthode de sélection)

**6.1 Exigences.** Elles ont été posées en mode headless, sans l'utilisateur, et sont consignées comme hypothèse dans `claims.md`.
- **Barrières dures :**
  - un client sur Windows, macOS, Linux x86_64 et ARM64, et Android ARM64 ;
  - un démon léger possible sur les CFW ARM ;
  - un coût d'exploitation de quelques centimes par utilisateur et par mois ;
  - aucune infrastructure à gérer par l'utilisateur.
- **Poids :** prise en main 3, coût et marge 3, portabilité CFW 3, effort du MVP 2, empreinte binaire et mémoire 2, chiffrement de bout en bout 1, coût de sortie 1.

**6.2 Tri des candidats.** Quatre finalistes :
- **A.** Hébergé, tout chez Cloudflare : Workers + D1 (ou Durable Objects) + R2.
- **B.** Hébergé : API sur Workers, blobs sur Backblaze B2.
- **C.** Hébergé en Europe : Hetzner Object Storage + un petit serveur.
- **D.** Stockage apporté par l'utilisateur : Google Drive (`drive.file` ou `appdata`), dossier d'appli Dropbox ou OneDrive, WebDAV.

Écartés :
- **Pair-à-pair** (Syncthing ou protocole maison). Il faut deux appareils en ligne en même temps, ce qui est rare pour des consoles en veille [64][113]. La découverte dépend de serveurs publics du projet Syncthing [148], et l'appli Android de Syncthing n'a pas tenu sur Play [104]. À garder éventuellement plus tard, comme accélérateur en réseau local.
- **RomM.** Auto-hébergé, sous AGPL-3.0 [90][142] : il échoue la barrière « aucune infrastructure pour l'utilisateur ». Il reste une référence de protocole.
- **AWS S3.** Prix des requêtes proche de R2 (basse), sans avantage, et page tarifaire illisible hors navigateur [135].

**6.3 Coût par utilisateur (calcul).** Hypothèses : 3 appareils, 100 Mo stockés avec l'historique, 20 sessions par appareil et par mois, soit environ 120 écritures, 300 lectures et 200 appels d'API par mois. Ordres de grandeur : une sauvegarde N64 va de 512 octets à 128 Kio [146] ; une carte PS1 pèse 128 Ko et une carte PS2 8 Mo (basse) [147][10]. 100 Mo couvrent donc largement des sauvegardes en jeu avec leur historique. Les save states et certaines sauvegardes Switch changent l'ordre de grandeur [149][150].

| Poste | A : Workers + D1 + R2 | B : Workers + B2 | C : Hetzner | D : BYO |
|---|---|---|---|---|
| Stockage (100 Mo) | 0,0015 $ [126] | ≈ 0,0007 $ (6,95 $/To) [128][130] | inclus dans la base de 6,49 €/mois (1 To de stockage, 1 To de sortie) [133] ; 64 Ko facturés au minimum par objet [134] | 0 (quota de l'utilisateur) |
| Écritures | ≈ 0,0005 $ (Class A à 4,50 $/M) [126] | 0 (appels d'API gratuits depuis le 2026-05-01) [130][129] | 0 (appels d'API gratuits) [133] | 0 |
| Lectures | ≈ 0,0001 $ (Class B à 0,36 $/M) [126] | 0 [130] | 0 [133] | 0 |
| Sortie | 0 [126] | 0 jusqu'à 3 fois le stockage moyen, puis 0,01 $/Go [128][129] | 1 To inclus [133] | 0 |
| API de métadonnées | ≈ 0,00006 $ au-delà des 10 M de requêtes incluses ; 5 $/mois minimum par compte [131][132] | idem | petit serveur (prix non étudié) | aucune, ou un service de licence |
| **Total variable** | **≈ 0,002 $** | **≈ 0,001 $** | **≈ 0,001 € une fois la base amortie** | **≈ 0** |
| Piège | sonder par LIST toutes les 5 min coûte 0,039 $ par appareil et par mois (Class A), contre 0,0031 $ pour un HEAD sur un manifeste [126][127] | la page des transactions affiche encore un prix de stockage périmé [129] | base fixe payée dès zéro utilisateur ; 750 requêtes/s par IP et par bucket [134] | quotas et vérification OAuth propres à chaque fournisseur [136][137][138] |

Les quatre finalistes restent très en dessous de « quelques centimes » tant que le stockage n'est pas sondé par LIST.

**6.4 Matrice pondérée.** Notes de 1 à 5. On peut repondérer.

| Critère (poids) | A : Workers + D1 + R2 | B : Workers + B2 | C : Hetzner | D : BYO |
|---|---|---|---|---|
| Prise en main (3) | 5 : un compte SyncSave, appairage par code | 5 | 5 | 2 : OAuth par fournisseur, connexion par code sur les consoles sans navigateur, vérification Google, examen Dropbox à partir de 50 utilisateurs [136][137][138] |
| Coût et marge (3) | 5 | 5 | 4 : base fixe, serveur non chiffré | 5 |
| Portabilité CFW (3) | 5 : HTTPS + JSON | 5 | 5 | 2 : SDK ou rclone sur chaque appareil |
| Effort du MVP (2) | 4 : serverless, un seul fournisseur | 3 : deux fournisseurs, URL présignées | 2 : serveur à exploiter (TLS, sauvegardes, disponibilité) | 2 : un adaptateur par fournisseur, conflits arbitrés sans serveur |
| Empreinte du client (2) | 5 : un simple client HTTP | 5 | 5 | 2 : rclone pèse 29 à 33 Mo compressé [139] ; librclone est expérimental [140] |
| Chiffrement de bout en bout (1) | 4 : possible côté client ; le serveur voit les métadonnées | 4 | 4 | 5 |
| Coût de sortie (1) | 3 : Workers et D1 propriétaires ; R2 compatible S3 | 4 : B2 compatible S3 | 5 : S3 + serveur standard | 5 |
| **Total pondéré (sur 75)** | **70** | **69** | **65** | **45** |

**6.5 Verdict.**
- **Choix : A.** API de métadonnées sur Cloudflare Workers, index dans D1, Durable Objects seulement si un push en temps réel devient nécessaire, et blobs dans R2.
- **Second : B,** même API avec les blobs dans B2. B l'emporte si le volume par utilisateur grossit, car le prix du stockage domine alors : save states, sauvegardes Switch de plusieurs centaines de Mo [149][150]. B l'emporte aussi si l'on veut répartir le risque fournisseur.
- **Argument contraire le plus fort :** tout repose sur Cloudflare, dont les API Workers et D1 sont propriétaires. Les fournisseurs changent leurs prix : Backblaze l'a fait en 2026 [130].
- **Couverture la moins chère :**
  - blobs adressés par empreinte, derrière une interface S3 (R2, B2 et Hetzner sont interchangeables) ;
  - API HTTP + JSON minimale, avec un schéma SQL qui tourne aussi sur SQLite ou PostgreSQL ;
  - export complet par l'utilisateur ;
  - plus tard, un mode « mon propre bucket S3 ou WebDAV » sur le même protocole.

**6.6 Stack client.**

| Critère (poids) | Cœur en Go | Cœur en Rust | Electron / Node |
|---|---|---|---|
| Portabilité CFW (3) | 5 : précédent direct, Grout (Go, MIT) publie 17 paquets par CFW d'environ 25 Mo, Onion compris [100] ; rclone publie des binaires linux-arm, arm-v7 et arm64 [139] | 4 : aarch64-musl et armv7-musl en Tier 2 [144] ; aucun précédent CFW dans nos sources ; Ludusavi ne publie pas de build ARM [141] | 1 : pas de Chromium sur une console à 128 Mo [123] |
| Empreinte (2) | 4 : environ 25 Mo par paquet Grout, ressources comprises [100] | 5 : les archives de Ludusavi, interface comprise, pèsent 11,6 à 14,4 Mo [141] | 1 |
| Effort du MVP (2) | 4 | 3 | 4, bureau seulement |
| Intégration Android (1) | 3 : gomobile, non étudié | 4 : UniFFI vers Kotlin (basse) | 1 |
| **Total (sur 40)** | **34** | **32** | **14** |

**Choix : un cœur en Go,** démon ou CLI sans interface. Il contient le moteur de synchro, les adaptateurs et l'identification, et le même binaire tourne sur Windows, macOS, Linux, SteamOS et les CFW ARM.
- **Android :** une appli Kotlin, car SAF et DocumentsProvider passent par les API Java et Kotlin ; Argosy, client Android de RomM, est écrit en Kotlin [143]. Réutiliser le cœur par gomobile ou en réécrire une partie reste une question ouverte.
- **Steam Deck :** un plugin Decky en TypeScript [142], qui pilote le démon.
- **Bureau :** une interface légère, dans la zone de notification ; une appli Tauri minimale pèse moins de 600 Ko (basse) [145].

**Second : Rust,** s'il faut embarquer le cœur dans les applis mobiles (UniFFI) ou réduire l'empreinte. Point d'attention : rcheevos est une bibliothèque C [66]. L'appeler depuis Go impose cgo, ce qui complique la compilation croisée. L'alternative est de réimplémenter les règles de hachage, simples pour les cartouches [65].

**Fraîcheur.** Un rapport de sélection de plus de deux trimestres doit être rafraîchi avant qu'on agisse sur lui. Les prix ont une fenêtre de 3 mois (voir la carte de péremption).

## Insights croisés

1. **La vraie valeur est l'identité et la correspondance des chemins, pas le transport (D1 + D3 + D4).**
   - Trois mécanismes cassent la synchro par dossiers entre appareils hétérogènes : la clé par nom de ROM, le rangement par cœur et les identifiants propres à l'appareil [2][26][30][70].
   - Les clients RomM les plus avancés ont appris à leurs dépens que la table d'adaptateurs fait la qualité. Chez Tender, la table d'extensions établie « sur table » était fausse dans les deux sens [96]. Argosy n'enregistre une disposition que s'il l'a lue dans le code de l'émulateur [99].
2. **La viabilité d'Android dépend de l'endroit où chaque émulateur range ses données (D1 + D5).** Dolphin et Eden écrivent dans `Android/data`, qui est fermé, mais exposent un DocumentsProvider. PPSSPP et Azahar écrivent dans un dossier choisi par SAF, que SyncSave peut atteindre [14][109][110][13][111]. Un sous-ensemble d'émulateurs est donc probablement accessible sans Shizuku ni root, sous réserve du prototype.
3. **L'interopérabilité WebDAV de RetroArch couvre iOS sans agent (D4 + D5 + D6).**
   - Un endpoint WebDAV compatible avec la synchro cloud de RetroArch sert RetroArch sur iOS, Android et les CFW sans rien installer ; RomM le prouve en version stable [93][94]. Le client WebDAV de RetroArch s'authentifie en Basic [95] : l'endpoint doit donc être servi en HTTPS.
   - RetroArch compare par chemin relatif [70]. Le serveur doit donc traduire les noms, comme le fait RomM par nom de ROM [93]. Les sauvegardes passent alors par l'identité canonique.
4. **Le cycle de vie du Steam Deck impose des hooks natifs (D4 + D5).**
   - Les scripts enveloppes sont tués et le Wi-Fi est coupé en veille [85][113].
   - Steam Cloud ne synchronise lui-même qu'avant et après les sessions, sauf si le jeu gère Dynamic Cloud Sync [80].
   - D'où le plugin Decky, avec une porte au lancement, une sync à la sortie et un rattrapage [96].
5. **Les coûts suivent les déclencheurs (D4 + D6).** Synchroniser sur les événements de jeu (lancement, sortie) plutôt que par sondage rend le coût marginal. Le sondage par LIST sur R2 dépasserait le budget à lui seul [126].
6. **L'instabilité de l'écosystème Switch (D1).**
   - Avis DMCA de Nintendo, 32 avis en 2026, dépôts bloqués [18][19][20].
   - Forks qui se succèdent, avec des dispositions différentes : Ryujinx → Ryubing et Hyjinx ; yuzu → Eden [22][23][29].
   - La Switch relève donc d'adaptateurs versionnés, en best effort.
7. **La mtime n'est pas fiable (D2 + D4 + D5).** Résolution FAT de 2 s, heure locale, ports qui réécrivent sur place [122][42] : toutes les décisions se prennent sur l'empreinte.
8. **Les save states ne sont pas portables et pèsent lourd (D2 + D6)** [59][61][149]. Le MVP se limite aux sauvegardes en jeu.

## Preuves contraires

Le passage red team n'a pas tourné (`red_team = off` dans la configuration). Contre-arguments relevés en chemin :
- **Des alternatives gratuites couvrent une partie du besoin :**
  - la synchro cloud intégrée à RetroArch [70] ;
  - Syncthing, intégré à plusieurs CFW [116][117][118] ;
  - l'écosystème RomM (Argosy, Grout, Tender) pour qui accepte d'auto-héberger [90][100][96].

  Le manque réel est le parcours sans serveur et l'hétérogénéité des appareils. Steam Cloud ne couvre pas les raccourcis non-Steam (basse) [153].
- **Contre le modèle hébergé :** SyncSave devient responsable de la confidentialité et de la disponibilité des sauvegardes. Le stockage apporté par l'utilisateur (D) évite cette responsabilité, au prix de la prise en main [136][138].

## Recommandations

Chaque recommandation alimente l'architecture (architecture spine et ADR) et le PRD de l'initiative. Aucun de ces documents n'existe encore.

1. **Architecture « serveur médiateur + agents + adaptateurs »** (§4, §6). Confiance haute : RetroArch, RomM, Tender et Steam convergent vers ce modèle [69][91][96][80]. → architecture spine.
2. **Identité à trois niveaux et table de traduction par appareil** (§3). Confiance haute pour les familles 1 et 2. Confiance moyenne pour la famille 3 : les données Switch viennent en partie de code de forks et d'inférences [26][30][32]. → ADR « identité des sauvegardes ».
3. **Modèle de conflit « garder les deux, demander au lancement suivant », décisions sur l'empreinte** (§4). Confiance haute [96][91][86]. → ADR « conflits ».
4. **Déclencheurs : porte de pré-lancement, sync post-sortie, rattrapage.** Confiance haute sur Steam Deck, où l'API Decky a été vérifiée [98]. Confiance moyenne sur Android : aucun hook de lancement d'émulateur n'est établi, et Argosy lance lui-même les jeux pour avoir ces points d'accroche [99]. → PRD (parcours) et architecture.
5. **Périmètre MVP** (synthèse). Confiance moyenne : il dépend du prototype Android et de la stabilité juridique de la Switch [18][101]. → PRD.
6. **Backend A avec interface S3, cœur client en Go** (§6). Confiance moyenne : les exigences ont été posées sans l'utilisateur, mais les prix porteurs sont vérifiés par deux sources [126][127][131][132]. → ADR « backend » et ADR « stack client ».
7. **Phase 2 : endpoint WebDAV compatible RetroArch**, pour iOS et pour Android sans agent. Confiance moyenne : RomM prouve que c'est faisable [93][94], mais aucun test de bout en bout n'a été fait.

**Faisabilité.** Aucune brique ne demande de technologie nouvelle : des précédents existent pour chaque couche (moteur RetroArch et RomM, hooks Tender, client CFW Grout). Le risque se concentre sur trois points :
- l'accès Android, émulateur par émulateur ;
- l'API Decky non documentée ;
- l'entretien des adaptateurs face aux changements de dispositions (Flycast, Eden, forks Switch) [77][29].

**Étape suivante suggérée.** Confier les §3, §4 et §6 à l'architecte BMad (bmad-agent-architect) pour une architecture spine et ses ADR. En parallèle, lancer le prototype d'accès Android (question ouverte 1).

## Questions ouvertes

1. **Accès Android par DocumentsProvider** (Dolphin, Eden, RetroArch). Pour y répondre : un prototype `ACTION_OPEN_DOCUMENT_TREE` + `takePersistableUriPermission` sur chaque provider, en vérifiant le rôle du drapeau `FLAG_SUPPORTS_IS_CHILD` et de la permission `MANAGE_DOCUMENTS` chez Eden [110].
2. **rcheevos.** Quels formats lit le lecteur CD par défaut (CHD ?), quelle licence, quel coût de hachage sur une console ARM ? Pour y répondre : lire `src/hash/` et tester un même jeu en CHD et en BIN/CUE [66][79].
3. **Écriture côté Ryujinx.** Comment créer ou mettre à jour une entrée de l'index `imkvdb` sans le corrompre ? Pour y répondre : lire le code de Ryubing (forge inaccessible lors de cette recherche) et la fonction d'écriture de Lichii [23][28].
4. **Decky.** L'événement `bRunning: false` part-il quand on quitte par le bouton Steam ? Pour y répondre : un test sur appareil [98].
5. **Steam Deck.** Comment se comporte un service systemd utilisateur en mode Jeu, et existe-t-il un point d'accroche à la reprise après veille ? Pour y répondre : un test sur appareil et les notes de version de SteamOS [113].
6. **RetroArch.** Quand sortiront les nouveautés de master (Keep Local et Keep Server, report des écritures, nouveaux backends) ? v1.22.2 a plus d'un an [6][69].
7. **RomM.** La doc et Tender divergent sur les sessions. À trancher seulement si SyncSave interopère avec RomM [91][96].
8. **macOS.** Y a-t-il une invite TCC pour `~/Library/Application Support` des autres applis ? Faut-il une distribution Developer ID ou le bac à sable App Store ? [124]
9. **iOS.** Non couvert, faute de budget.
10. **Normalisation Unicode** (NFC, NFD) des noms entre macOS, Linux et Windows. Non couverte.
11. **Go et cgo** (rcheevos, SQLite) face à la compilation croisée, et gomobile pour Android. Non étudiés.
12. **Volume réel par utilisateur** (states, sauvegardes Switch) et quotas à fixer. Il faut des mesures sur un panel d'utilisateurs.
13. **Licences de save-file-converter et de rcheevos,** si SyncSave réutilise leur code. Non vérifiées [52][66].

## Annexe des sources

Toutes les sources ont été consultées le 2026-12-06. Une date de publication « inconnue » signifie que la page ou le fichier ne porte pas de date ; la branche lue à cette date fait foi.

| [n] | Constat appuyé | Éditeur | Date pub. | Consulté | Confiance |
|---|---|---|---|---|---|
| [1] | `savefile_directory` et `savestate_directory` de RetroArch | [libretro, retroarch.cfg](https://raw.githubusercontent.com/libretro/RetroArch/master/retroarch.cfg) | inconnue (master) | 2026-12-06 | haute |
| [2] | Nom de la sauvegarde = nom du contenu + `.srm` ; fichier interne pour `archive#interne` | [libretro, runloop.c](https://github.com/libretro/RetroArch/blob/HEAD/runloop.c) | 2026-12-05 | 2026-12-06 | haute |
| [3] | Défauts de rangement ; compression des sauvegardes désactivée par défaut | [libretro, config.def.h](https://github.com/libretro/RetroArch/blob/HEAD/config.def.h) | 2026-12-06 | 2026-12-06 | haute |
| [4] | Dossiers par défaut Linux et Android de RetroArch | [libretro, platform_unix.c](https://github.com/libretro/RetroArch/blob/HEAD/frontend/drivers/platform_unix.c) | 2026-12-05 | 2026-12-06 | haute |
| [5] | Dossier par défaut Windows de RetroArch | [libretro, platform_win32.c](https://github.com/libretro/RetroArch/blob/HEAD/frontend/drivers/platform_win32.c) | 2026-11-24 | 2026-12-06 | haute |
| [6] | Dernière release RetroArch : v1.22.2 | [GitHub API, RetroArch releases](https://api.github.com/repos/libretro/RetroArch/releases/latest) | 2025-11-20 | 2026-12-06 | haute |
| [7] | mGBA sans appli Android ni iOS officielle | [mGBA, FAQ](https://mgba.io/faq.html) | inconnue | 2026-12-06 | haute |
| [8] | melonDS : sauvegardes brutes, type déduit de la taille | [melonDS, FAQ](https://melonds.kuribo64.net/faq.php) | inconnue | 2026-12-06 | haute |
| [9] | Dossiers DuckStation par OS ; `portable.txt` ; canaux de distribution | [stenzek, README DuckStation](https://raw.githubusercontent.com/stenzek/duckstation/master/README.md) | inconnue (master) | 2026-12-06 | haute |
| [10] | Carte fichier `.ps2` unique pour tous les jeux ; 8 Mo plus compatible | [PCSX2, doc Memory Cards](https://pcsx2.net/docs/configuration/memcards/) | inconnue | 2026-12-06 | haute |
| [11] | Dossiers de données PCSX2 et mode portable | [PCSX2, Pcsx2Config.cpp](https://github.com/PCSX2/pcsx2/blob/HEAD/pcsx2/Pcsx2Config.cpp) | 2026-10-24 | 2026-12-06 | haute |
| [12] | PPSSPP : `PSP/SAVEDATA`, emplacement de la memstick | [PPSSPP, FAQ](https://www.ppsspp.org/docs/faq/) | inconnue | 2026-12-06 | moyenne |
| [13] | PPSSPP Android : dossier choisi, `memstick_dir.txt`, sélecteur SAF | [hrydgard, NativeApp.cpp](https://github.com/hrydgard/ppsspp/blob/HEAD/UI/NativeApp.cpp) | 2026-12-04 | 2026-12-06 | haute |
| [14] | Dossier utilisateur Dolphin par OS, Android, relocalisation | [Dolphin, guide User Directory](https://dolphin-emu.org/docs/guides/controlling-global-user-directory/) | inconnue | 2026-12-06 | haute |
| [15] | Slot A GameCube en dossier GCI par défaut | [Dolphin, MainSettings.cpp](https://raw.githubusercontent.com/dolphin-emu/dolphin/master/Source/Core/Core/Config/MainSettings.cpp) | inconnue (master) | 2026-12-06 | haute |
| [16] | Chemin des sauvegardes Wii | [Dolphin, bug tracker #12290](https://bugs.dolphin-emu.org/issues/12290) | inconnue | 2026-12-06 | basse |
| [17] | DeSmuME : `.dsv` dans `Battery/` | [gHacks](https://www.ghacks.net/2020/05/12/how-to-import-saves-from-drastic-to-desmume-and-vice-versa/) | 2020-05-12 | 2026-12-06 | basse |
| [18] | Avis DMCA de Nintendo contre les émulateurs Switch | [GitHub, dmca 2026-02-12](https://github.com/github/dmca/blob/master/2026/02/2026-02-12-nintendo.md) | 2026-02-12 | 2026-12-06 | haute |
| [19] | 32 avis Nintendo en 2026 | [GitHub, dmca/2026](https://github.com/github/dmca/tree/master/2026) | 2026-11-12 | 2026-12-06 | haute |
| [20] | Dépôt des releases d'Eden bloqué (451) | [GitHub API, eden-emulator/Releases](https://api.github.com/repos/eden-emulator/Releases/releases) | 2026-03-05 | 2026-12-06 | haute |
| [21] | Eden v0.2.1 sur sa forge | [Eden, API de la forge](https://git.eden-emu.dev/api/v1/repos/eden-emu/eden/releases?limit=3) | 2026-06-01 | 2026-12-06 | haute |
| [22] | Hyjinx, fork Ryujinx actif | [GitHub API, Hyjinx releases](https://api.github.com/repos/hyjinx-emu/Hyjinx/releases) | 2026-11-24 | 2026-12-06 | haute |
| [23] | Ryubing/Ryujinx en 404 sur GitHub ; forge protégée par Anubis | [GitHub API, Ryubing/Ryujinx](https://api.github.com/repos/Ryubing/Ryujinx) | 2026-12-06 | 2026-12-06 | haute |
| [24] | Chemin Ryujinx `bis/user/save/<id>/0` et index `imkvdb.arc` | [Eden, ryujinx_compat.cpp](https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/common/fs/ryujinx_compat.cpp) | 2026 | 2026-12-06 | moyenne |
| [25] | Chemins EmuDeck (Ryujinx, RPCS3, Vita3K) ; sauvegarder la cible des liens | [EmuDeck, Save management](https://emudeck.github.io/save-management/steamos/save-management/) | 2025-01-22 | 2026-12-06 | moyenne |
| [26] | SaveDataId séquentiel (`++_lastPublishedId`) | [Hyjinx, SaveDataIndexer.cs](https://github.com/hyjinx-emu/Hyjinx/blob/HEAD/src/Hyjinx.LibHac/FsSrv/SaveDataIndexer.cs) | 2026-10-21 | 2026-12-06 | moyenne |
| [27] | Profil par défaut constant « RyuPlayer » | [Hyjinx, AccountManager.cs](https://github.com/hyjinx-emu/Hyjinx/blob/HEAD/src/Hyjinx.HLE/HOS/Services/Account/Acc/AccountManager.cs) | 2025-05-21 | 2026-12-06 | moyenne |
| [28] | Lichii lit l'index Ryujinx | [zortos293, Lichii](https://github.com/zortos293/Lichii/blob/HEAD/src/common/fs/ryujinx_compat.cpp) | 2026-11-19 | 2026-12-06 | haute |
| [29] | Chemin Eden `nand/user/save/0…0/<UUID>/<TitleID>` ; nouvelle disposition | [Eden, savedata_factory.cpp](https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/core/file_sys/savedata_factory.cpp) | 2026-11-09 | 2026-12-06 | haute |
| [30] | UUID de profil aléatoire chez Eden | [Eden, profile_manager.cpp](https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/core/hle/service/acc/profile_manager.cpp) | inconnue (master) | 2026-12-06 | haute |
| [31] | Chemin Xenia `content/<XUID>/<TitleID>/…` | [xenia-canary, content_manager.cc](https://github.com/xenia-canary/xenia-canary/blob/canary_experimental/src/xenia/kernel/xam/content_manager.cc) | 2026-11-28 | 2026-12-06 | haute |
| [32] | XUID aléatoire par profil | [xenia-canary, profile_manager.cc](https://github.com/xenia-canary/xenia-canary/blob/HEAD/src/xenia/kernel/xam/profile_manager.cc) | 2026-11-28 | 2026-12-06 | haute |
| [33] | Compte Cemu par défaut `80000001` | [cemu-project, Account.cpp](https://github.com/cemu-project/Cemu/blob/HEAD/src/Cafe/Account/Account.cpp) | 2026-03-24 | 2026-12-06 | haute |
| [34] | Chemin Cemu `mlc01/usr/save/<hi>/<lo>` | [cemu-project, SaveInfo.cpp](https://github.com/cemu-project/Cemu/blob/main/src/Cafe/TitleList/SaveInfo.cpp) | inconnue | 2026-12-06 | moyenne |
| [35] | Utilisateur RPCS3 par défaut `00000001` | [RPCS3, System.h](https://github.com/RPCS3/rpcs3/blob/HEAD/rpcs3/Emu/System.h) | inconnue | 2026-12-06 | moyenne (fragment de code, corroboré par [25]) |
| [36] | Dossier utilisateur shadPS4 (répertoire courant, puis dossiers par OS) | [shadPS4, path_util.cpp](https://github.com/shadps4-emu/shadPS4/blob/main/src/common/path_util.cpp) | 2026-10-07 | 2026-12-06 | haute |
| [37] | Chemin des sauvegardes shadPS4, utilisateur par défaut | [shadPS4, save_instance.cpp](https://github.com/shadps4-emu/shadPS4/blob/main/src/core/libraries/save_data/save_instance.cpp) | inconnue | 2026-12-06 | basse |
| [38] | ID0 et ID1 constants chez Azahar | [azahar-emu, archive.h](https://github.com/azahar-emu/azahar/blob/HEAD/src/core/hle/service/fs/archive.h) | inconnue | 2026-12-06 | moyenne |
| [39] | Guide des emplacements : Eden Android, Azahar | [Joey's Retro Handhelds](https://www.joeysretrohandhelds.com/resources/where-to-find-save-files-for-every-emulator-and-custom-firmware/) | inconnue (© 2026) | 2026-12-06 | basse |
| [40] | SoH : `Save/file<N>.sav`, JSON versionné, `.temp` puis renommage | [HarbourMasters, SaveManager.cpp (SoH)](https://github.com/HarbourMasters/Shipwright/blob/HEAD/soh/soh/SaveManager.cpp) | 2026-11-29 | 2026-12-06 | haute |
| [41] | Dossier d'application libultraship, dont `"."` par défaut | [Kenix3, Context.cpp](https://github.com/Kenix3/libultraship/blob/main/src/ship/core/Context.cpp) | 2026-09-02 | 2026-12-06 | haute |
| [42] | EEPROM `default.sav` de 512 octets réécrite sur place | [Kenix3, os_eeprom.cpp](https://github.com/Kenix3/libultraship/blob/main/src/libultraship/libultra/os_eeprom.cpp) | 2026-09-02 | 2026-12-06 | haute |
| [43] | 2Ship : `saves/file<N>.json`, version 8, écriture directe | [HarbourMasters, SaveManager.cpp (2Ship)](https://github.com/HarbourMasters/2ship2harkinian/blob/develop/mm/2s2h/SaveManager/SaveManager.cpp) | 2026-12-01 | 2026-12-06 | haute |
| [44] | Zelda64Recomp : chemins par OS, `portable.txt`, autosave | [Zelda64Recomp, README](https://github.com/Zelda64Recomp/Zelda64Recomp/blob/HEAD/README.md) | 2026-09-25 | 2026-12-06 | haute |
| [45] | sm64coopdx : image EEPROM de 512 octets, dossiers par OS | [coop-deluxe, ultra_reimplementation.c](https://github.com/coop-deluxe/sm64coopdx/blob/main/src/pc/ultra_reimplementation.c) | 2026-06-01 | 2026-12-06 | haute |
| [46] | Perfect Dark : ordre de choix du dossier de sauvegarde | [fgsfdsfgs, fs.c](https://github.com/fgsfdsfgs/perfect_dark/blob/port/port/src/fs.c) | 2026-10-27 | 2026-12-06 | haute |
| [47] | EmuDeck : façade de liens, chemins Flatpak des émulateurs | [EmuDeck, helperFunctions.sh](https://github.com/dragoonDorise/EmuDeck/blob/main/functions/helperFunctions.sh) | 2026-09-28 | 2026-12-06 | haute |
| [48] | RetroDECK : Flatpak unique, dossiers | [RetroDECK, Folders and filepaths](https://retrodeck.readthedocs.io/en/latest/wiki_development/general/folders-filepaths/) | inconnue | 2026-12-06 | moyenne |
| [49] | Chemins RetroArch Flatpak et CFW ; préférer la SRAM aux states | [Retro Game Corps, guide Syncthing](https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/) | 2024-08-11 (MAJ 2025-01-16) | 2026-12-06 | moyenne |
| [50] | MinUI : `<SD>/Saves/<TAG>/<rom>.sav` | [shauninman, minarch.c](https://github.com/shauninman/MinUI/blob/main/workspace/all/minarch/minarch.c) | 2025-11-27 | 2026-12-06 | haute |
| [51] | muOS : rangement par cœur, autosave 60 s, state automatique | [MustardOS, retroarch.default.cfg](https://github.com/MustardOS/internal/blob/main/share/emulator/retroarch/retroarch.default.cfg) | 2026-12-06 | 2026-12-06 | haute |
| [52] | Paires incompatibles, couverture des formats, RetroArch web | [euan-forrester, save-file-converter](https://github.com/euan-forrester/save-file-converter) | 2026-11 | 2026-12-06 | moyenne |
| [53] | F-Zero GX : réécriture du serial et de la somme de contrôle | [euan-forrester, FZeroGx.js](https://github.com/euan-forrester/save-file-converter/blob/main/frontend/src/save-formats/GameCube/GameSpecificFixups/FZeroGx.js) | inconnue (main 2026-11-24) | 2026-12-06 | haute |
| [54] | `.srm` Mupen64Plus de 290 Kio, découpable | [drehren, ra_mp64_srm_convert](https://github.com/drehren/ra_mp64_srm_convert) | 2024-09 | 2026-12-06 | moyenne |
| [55] | Structure de la SRAM exposée par le cœur (vérification V1) | [libretro, mupen64plus-libretro-nx](https://github.com/libretro/mupen64plus-libretro-nx) | inconnue | 2026-12-06 | haute |
| [56] | Conteneur RZIP : deflate en v1.22.2, Zstandard sur master | [libretro, rzip_stream.c](https://github.com/libretro/RetroArch/blob/HEAD/libretro-common/streams/rzip_stream.c) | 2025-11-20 | 2026-12-06 | haute |
| [57] | Pied de fichier du `.dsv` DeSmuME | [TASEmulators, mc.cpp](https://github.com/TASEmulators/desmume/blob/HEAD/desmume/src/mc.cpp) | 2026-08-10 | 2026-12-06 | haute |
| [58] | mGBA ajoute 16 octets de RTC | [forum mGBA](https://forums.mgba.io/showthread.php?tid=5723) | inconnue | 2026-12-06 | basse |
| [59] | Save states PCSX2 non garantis entre versions | [PCSX2, doc General](https://pcsx2.net/docs/configuration/general/) | inconnue | 2026-12-06 | haute |
| [60] | PCSX2 refuse un state plus récent ou d'une autre version majeure | [PCSX2, SaveState.cpp](https://github.com/PCSX2/pcsx2/blob/HEAD/pcsx2/SaveState.cpp) | inconnue | 2026-12-06 | haute |
| [61] | « Time warp » des save states PPSSPP | [PPSSPP, Save state time warps](https://www.ppsspp.org/docs/troubleshooting/save-state-time-warps/) | inconnue | 2026-12-06 | haute |
| [62] | Dossiers GCI rangés par région | [Dolphin, bug tracker #13540](https://bugs.dolphin-emu.org/issues/13540) | inconnue | 2026-12-06 | basse |
| [63] | Formats importés par DuckStation | [miroir RetroDECK, commit DuckStation](https://repo.retrodeck.net/Xargon/Duckstation/commit/3dcd90188536b94badfbaed40e87bebeb1d2664e) | inconnue | 2026-12-06 | basse |
| [64] | ROCKNIX : Syncthing et rclone ; states fragiles ; appareils en ligne en même temps | [ROCKNIX, Cloud Sync](https://rocknix.org/configure/cloud-sync/) | inconnue (© 2025) | 2026-12-06 | moyenne |
| [65] | Règles de hachage RetroAchievements par console | [RetroAchievements, Game Identification](https://docs.retroachievements.org/developer-docs/game-identification.html) | ≈ 2024-12 | 2026-12-06 | moyenne |
| [66] | API `rc_hash`, lecteur de disque remplaçable | [RetroAchievements, rc_hash.h](https://github.com/RetroAchievements/rcheevos/blob/HEAD/include/rc_hash.h) | 2025-08-14 | 2026-12-06 | haute |
| [67] | En-tête NES ignoré, N64 normalisé (vérification V1) | [RetroAchievements, rc_hash_rom.c](https://github.com/RetroAchievements/rcheevos/blob/HEAD/src/hash/rc_hash_rom.c) | inconnue | 2026-12-06 | haute |
| [68] | Scanner RetroArch par CRC ou serial ; champs des playlists | [libretro, ROMs, Playlists and Thumbnails](https://docs.libretro.com/guides/roms-playlists-thumbnails/) | 2026-09-25 | 2026-12-06 | haute |
| [69] | Moteur RetroArch : diff à trois voies, MD5, pierres tombales, conflits, garde-fous | [libretro, task_cloudsync.c](https://github.com/libretro/RetroArch/blob/HEAD/tasks/task_cloudsync.c) | 2026-11-11 | 2026-12-06 | haute |
| [70] | Doc de la synchro cloud RetroArch : backends, déclencheurs, conflits, réglages identiques | [libretro, RetroArch Cloud Sync](https://docs.libretro.com/guides/retroarch-cloud-sync/) | 2026-08-23 | 2026-12-06 | haute |
| [71] | Empreintes calculées par RomM, dont CHD | [rommapp, roms_handler.py](https://github.com/rommapp/romm/blob/HEAD/backend/handler/filesystem/roms_handler.py) | 2026-12-05 | 2026-12-06 | haute |
| [72] | DuckStation : carte par jeu nommée par titre (défaut) | [stenzek, settings.cpp](https://github.com/stenzek/duckstation/blob/HEAD/src/core/settings.cpp) | 2026-12-04 | 2026-12-06 | haute |
| [73] | Bascule vers le nom de fichier pour échanger avec RetroArch (vérification V1) | [Arch-R, duckstation_card_filetitle.sh](https://github.com/archr-linux/Arch-R/blob/HEAD/projects/ArchR/packages/emulators/standalone/duckstation-sa/scripts/duckstation_card_filetitle.sh) | inconnue | 2026-12-06 | moyenne |
| [74] | Guide Syncthing d'Eden : dossiers par TitleID, conflits | [Eden, SyncthingGuide.md](https://git.eden-emu.dev/eden-emu/eden/src/branch/master/docs/user/SyncthingGuide.md) | 2026-09-01 | 2026-12-06 | haute |
| [75] | Numéros de sauvegarde Ryujinx différents selon la machine | [Ryujinx, issue #6806](https://github.com/Ryujinx/Ryujinx/issues/6806) | inconnue | 2026-12-06 | basse |
| [76] | Dossiers SAVEDATA PPSSPP préfixés par l'ID du jeu | [PPSSPP, My saves won't load](https://ppsspp.org/docs/troubleshooting/my-saves-wont-load) | inconnue | 2026-12-06 | basse |
| [77] | Flycast passe au GAME ID et casse LaunchBox | [LaunchBox, retours utilisateurs](https://feedback.launchbox-app.com/p/launchbox-save-management-no-longer-recognizes-flycast-saves-after-recent) | inconnue | 2026-12-06 | basse |
| [78] | DAT No-Intro NES calculés sans en-tête | [forum No-Intro](https://forum.no-intro.org/viewtopic.php?p=18121) | inconnue | 2026-12-06 | basse |
| [79] | SHA-1 des CHD sans correspondance avec les bases | [forum libretro](https://forums.libretro.com/t/database-hashes-and-serials/44090) | inconnue | 2026-12-06 | basse |
| [80] | Steam Cloud : Auto-Cloud, Root Overrides, sync avant et après la session, Dynamic Cloud Sync | [Valve, Steamworks Steam Cloud](https://partner.steamgames.com/doc/features/cloud) | inconnue | 2026-12-06 | haute |
| [81] | Dialogue de conflit Steam au lancement | [Valve, FAQ Steam Support](https://help.steampowered.com/en/faqs/view/68D2-35AB-09A9-7678) | inconnue | 2026-12-06 | basse |
| [82] | Manifeste Ludusavi et placeholders | [mtkennerly, ludusavi-manifest](https://github.com/mtkennerly/ludusavi-manifest/blob/master/README.md) | 2026-11-09 | 2026-12-06 | haute |
| [83] | `ludusavi wrap` ; l'overlay Steam tue l'enveloppe | [mtkennerly, game-launch-wrapping.md](https://github.com/mtkennerly/ludusavi/blob/master/docs/help/game-launch-wrapping.md) | 2026-01-23 | 2026-12-06 | haute |
| [84] | Backup cloud Ludusavi par rclone ; avertissement de conflit | [mtkennerly, cloud-backup.md](https://github.com/mtkennerly/ludusavi/blob/master/docs/help/cloud-backup.md) | 2025-05-06 | 2026-12-06 | haute |
| [85] | Le reaper de Steam tue l'arbre de processus (vérification V1) | [SteamTinkerLaunch, wiki Steam Reaper](https://github.com/sonic2kk/steamtinkerlaunch/wiki/Steam-Reaper) | 2023-06-03 | 2026-12-06 | moyenne |
| [86] | Conflits Syncthing, fichiers temporaires, watcher | [Syncthing, Understanding Synchronization](https://docs.syncthing.net/users/syncing.html) | inconnue (v2.1.0) | 2026-12-06 | haute |
| [87] | rclone bisync : défauts, garde-fous, risque de perte | [rclone, Bisync](https://rclone.org/bisync/) | 2026-11-06 | 2026-12-06 | haute |
| [88] | EmuDeck CloudSync : `copy --update`, `.hash`, dialogues par dossier | [EmuDeck, emuDeckCloudSync.sh](https://github.com/dragoonDorise/EmuDeck/blob/main/functions/ToolScripts/emuDeckCloudSync.sh) | 2026-09-28 | 2026-12-06 | haute |
| [89] | Régression du pull au lancement | [EmuDeck, issue #1676](https://github.com/dragoonDorise/EmuDeck/issues/1676) | 2026-09-30 | 2026-12-06 | moyenne |
| [90] | RomM 5.4.1 stable, 5.5.0 en bêta, AGPL-3.0 | [rommapp, releases RomM](https://github.com/rommapp/romm/releases) | 2026-12-03 | 2026-12-06 | haute |
| [91] | Protocole de sync RomM : negotiate, (rom_id, slot), baseline, 409, conflits non résolus | [rommapp, device-sync-protocol.md](https://github.com/rommapp/docs/blob/HEAD/docs/developers/device-sync-protocol.md) | 2026-10-05 | 2026-12-06 | haute |
| [92] | Logique 409 de RomM 5.4.1 (vérification V1) | [rommapp, saves.py 5.4.1](https://github.com/rommapp/romm/blob/5.4.1/backend/endpoints/saves.py) | 2026-10-22 | 2026-12-06 | haute |
| [93] | Passerelle WebDAV RomM pour RetroArch ; rapprochement par nom ; course au lancement | [rommapp, retroarch-cloud-sync.md](https://github.com/rommapp/docs/blob/HEAD/docs/ecosystem/retroarch-cloud-sync.md) | 2026-10-08 | 2026-12-06 | haute |
| [94] | Méthodes WebDAV et défi Basic de RomM (vérification V1) | [rommapp, endpoints/sync/retroarch.py 5.4.1](https://github.com/rommapp/romm/blob/5.4.1/backend/endpoints/sync/retroarch.py) | 2026-10-22 | 2026-12-06 | haute |
| [95] | Client WebDAV RetroArch en authentification Basic (vérification V1) | [libretro, webdav.c v1.22.2](https://github.com/libretro/RetroArch/blob/v1.22.2/network/cloud_sync/webdav.c) | 2025-11-20 | 2026-12-06 | haute |
| [96] | Tender : porte de pré-lancement, sync post-sortie, règles de sûreté, fenêtre de conflit, machine-id | [danielcopper, architecture de Tender](https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md) | 2026-12-04 | 2026-12-06 | haute |
| [97] | Ludo : arrêt via `RegisterForAppLifetimeNotifications`, gameID 64 bits | [rommapp, launcher.ts (Ludo)](https://github.com/rommapp/ludo/blob/HEAD/decky_plugin/src/host/launcher.ts) | 2026-11-27 | 2026-12-06 | haute |
| [98] | Typage `GameSessions` de Decky ; `unAppID` à 0 pour les raccourcis non-Steam | [SteamDeckHomebrew, GameSessions.ts](https://github.com/SteamDeckHomebrew/decky-frontend-lib/blob/HEAD/src/globals/steam-client/GameSessions.ts) | 2025-04-23 | 2026-12-06 | haute |
| [99] | Argosy : sync au pré-lancement et en fin de session ; chemins énumérés, jamais construits | [rommapp, politique de sync d'Argosy](https://github.com/rommapp/argosy-launcher/blob/HEAD/.takt/facets/policies/argosy-sync-saves.md) | 2026-10-28 | 2026-12-06 | moyenne |
| [100] | Grout : Go, MIT, 17 paquets par CFW (~25 Mo), table de dossiers par CFW | [rommapp, Grout](https://github.com/rommapp/grout) | 2026-10-28 | 2026-12-06 | haute |
| [101] | Android 11 : `Android/data` des autres applis fermé, y compris par SAF | [Google, Storage updates in Android 11](https://developer.android.com/about/versions/11/privacy/storage) | inconnue (2020) | 2026-12-06 | haute |
| [102] | MANAGE_EXTERNAL_STORAGE n'ouvre pas `Android/data` ; usages admis | [Google, Manage all files](https://developer.android.com/training/data-storage/manage-all-files) | inconnue | 2026-12-06 | haute |
| [103] | Politique Play : usages listés, déclaration, examen | [Google, aide Play Console](https://support.google.com/googleplay/android-developer/answer/10467955) | inconnue | 2026-12-06 | haute |
| [104] | Abandon de l'appli Android officielle de Syncthing | [Syncthing, forum](https://forum.syncthing.net/t/discontinuing-syncthing-android/23002) | 2024-10-20 | 2026-12-06 | haute |
| [105] | Limite `dataSync` de 6 h par 24 h | [Google, FGS timeout](https://developer.android.com/develop/background-work/services/fgs/timeout) | inconnue | 2026-12-06 | haute |
| [106] | Même limite, notes de comportement d'Android 15 (vérification D5-D6) | [Google, Behavior changes Android 15](https://developer.android.com/about/versions/15/behavior-changes-15) | inconnue | 2026-12-06 | haute |
| [107] | Builds Play de RetroArch sans MANAGE_EXTERNAL_STORAGE | [libretro, manifeste playStoreNormal](https://github.com/libretro/RetroArch/blob/HEAD/pkg/android/phoenix/src/playStoreNormal/AndroidManifest.xml) | inconnue | 2026-12-06 | haute |
| [108] | DocumentsProvider de RetroArch (racines core et user) | [libretro, RetroDocumentsProvider.java](https://github.com/libretro/RetroArch/blob/HEAD/pkg/android/phoenix/src/com/retroarch/browser/provider/RetroDocumentsProvider.java) | inconnue | 2026-12-06 | haute |
| [109] | DocumentsProvider de Dolphin | [Dolphin, DocumentProvider.kt](https://github.com/dolphin-emu/dolphin/blob/HEAD/Source/Android/app/src/main/java/org/dolphinemu/dolphinemu/features/DocumentProvider.kt) | inconnue | 2026-12-06 | haute |
| [110] | Eden : MANAGE_EXTERNAL_STORAGE et DocumentsProvider protégé par MANAGE_DOCUMENTS | [Eden, AndroidManifest.xml](https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/android/app/src/main/AndroidManifest.xml) | inconnue (master) | 2026-12-06 | haute |
| [111] | Azahar : build Play sans accès à tous les fichiers ; dossier choisi par SAF | [azahar-emu, manifeste googlePlay](https://github.com/azahar-emu/azahar/blob/HEAD/src/android/app/src/googlePlay/AndroidManifest.xml) | inconnue | 2026-12-06 | haute |
| [112] | Shizuku : droits ADB, à relancer après redémarrage | [Lonely Cat Games, X-plore et Shizuku](https://www.lonelycatgames.com/docs/xplore/shizuku) | inconnue | 2026-12-06 | basse |
| [113] | SteamOS immuable, Flatpak recommandé, Wi-Fi coupé en veille | [Valve, FAQ Steam Deck](https://partner.steamgames.com/doc/steamdeck/faq) | 2021-11 | 2026-12-06 | moyenne |
| [114] | Flatpak : `home` exclut `~/.var/app` | [Flatpak, Sandbox Permissions](https://docs.flatpak.org/en/latest/sandbox-permissions.html) | inconnue | 2026-12-06 | haute |
| [115] | Dynamic Cloud Sync : upload avant la veille (vérification D5-D6) | [PC Gamer](https://www.pcgamer.com/steam-deck-will-let-you-suspend-play-and-continue-on-another-device) | 2022-01 | 2026-12-06 | moyenne |
| [116] | Syncthing intégré à Batocera | [Batocera, paquet syncthing](https://github.com/batocera-linux/batocera.linux/blob/HEAD/package/batocera/utils/syncthing/syncthing) | inconnue | 2026-12-06 | haute |
| [117] | Syncthing en démon systemd sur ROCKNIX | [ROCKNIX, syncthing.service](https://github.com/ROCKNIX/distribution/blob/HEAD/projects/ROCKNIX/packages/network/syncthing/system.d/syncthing.service) | inconnue | 2026-12-06 | haute |
| [118] | Syncthing sur spruce, vérification à l'extinction | [spruceUI, syncthingFunctions.sh](https://github.com/spruceUI/spruceOS/blob/HEAD/spruce/scripts/network/syncthingFunctions.sh) | inconnue | 2026-12-06 | haute |
| [119] | Knulli : Syncthing intégré, E/S bloquantes sur gros dossiers | [Knulli, Syncthing](https://knulli.org/configure/syncthing/) | inconnue | 2026-12-06 | basse |
| [120] | Knulli : partition SHARE en exFAT par défaut | [Knulli, Formatting](https://knulli.org/play/add-games/formatting/) | inconnue | 2026-12-06 | basse |
| [121] | Règles de noms de fichiers Windows | [Microsoft Learn, Naming Files](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file) | 2024-08-28 | 2026-12-06 | haute |
| [122] | Résolution des horodatages FAT et exFAT | [Microsoft Learn, File Times](https://learn.microsoft.com/en-us/windows/win32/sysinfo/file-times) | inconnue | 2026-12-06 | basse |
| [123] | Miyoo Mini Plus : 2 cœurs Cortex-A7, 128 Mo de RAM | [retrocatalog](https://retrocatalog.com/retro-handhelds/miyoo-mini-plus) | inconnue | 2026-12-06 | basse |
| [124] | macOS Sonoma : protection des conteneurs d'applis | [Apple, Protecting local app data](https://developer.apple.com/documentation/xcode/protecting-local-app-data-using-containers) | inconnue | 2026-12-06 | basse |
| [125] | Onion : Syncthing en appli communautaire | [OnionUI, Community apps](https://github.com/OnionUI/Onion/blob/HEAD/website/docs/07-apps/02-community-apps/index.mdx) | inconnue | 2026-12-06 | moyenne |
| [126] | Tarifs R2 et classes d'opérations (ListObjects en Class A) | [Cloudflare, R2 pricing](https://developers.cloudflare.com/r2/pricing/) | 2026-10-30 | 2026-12-06 | haute |
| [127] | Même classement et mêmes prix R2 (vérification D5-D6) | [Upstash, R2 pricing 2026](https://upstash.com/kb/cloudflare-r2-pricing-in-2026-storage-operations-and-real-monthly-bills) | 2026-10-26 | 2026-12-06 | moyenne |
| [128] | B2 : 6,95 $/To, sortie gratuite jusqu'à 3 fois le stockage | [Backblaze, B2 pricing](https://www.backblaze.com/cloud-storage/pricing) | inconnue | 2026-12-06 | haute |
| [129] | Classes de transactions B2 ; Class D = notifications d'événements | [Backblaze, transaction pricing](https://www.backblaze.com/cloud-storage/transaction-pricing) | inconnue (© 2024) | 2026-12-06 | moyenne |
| [130] | Appels d'API B2 gratuits à partir du 2026-05-01 | [Backblaze, billet de blog](https://www.backblaze.com/blog/backblaze-pricing-and-product-updates/) | 2026-03-17 | 2026-12-06 | haute |
| [131] | Workers Paid : 5 $/mois, 10 M de requêtes, 0,30 $/M ; DO, D1, KV | [Cloudflare, Workers pricing](https://developers.cloudflare.com/workers/platform/pricing/) | 2026-12-03 | 2026-12-06 | haute |
| [132] | Mêmes prix Workers (vérification D5-D6) | [Activepieces, Workers pricing 2026](https://www.activepieces.com/blog/cloudflare-workers-pricing-2026-free-vs-paid-plans.md) | 2026-11-09 | 2026-12-06 | moyenne |
| [133] | Hetzner : 6,49 €/mois, 1 To + 1 To, appels d'API gratuits | [Hetzner, Object Storage](https://www.hetzner.com/storage/object-storage/) | inconnue (© 2026) | 2026-12-06 | haute |
| [134] | Hetzner : 64 Ko minimum par objet, 750 req/s par IP et par bucket | [Hetzner Docs, Object Storage overview](https://docs.hetzner.com/storage/object-storage/overview) | inconnue | 2026-12-06 | haute |
| [135] | AWS S3 : 100 Go de sortie gratuits ; crédits Free Tier | [AWS, S3 pricing](https://aws.amazon.com/s3/pricing/) | inconnue (© 2026) | 2026-12-06 | haute |
| [136] | Scopes Drive : `drive.file` et `drive.appdata` non sensibles | [Google, Choose Drive API scopes](https://developers.google.com/workspace/drive/api/guides/api-specific-auth) | inconnue | 2026-12-06 | haute |
| [137] | `drive.file` sans évaluation de sécurité (vérification D5-D6) | [Google Cloud Help, Requesting Minimum Scopes](https://support.google.com/cloud/answer/13807380) | inconnue | 2026-12-06 | haute |
| [138] | Dropbox : examen de production à partir de 50 utilisateurs | [Dropbox, developer guide](https://www.dropbox.com/developers/reference/developer-guide) | inconnue | 2026-12-06 | basse |
| [139] | Archives rclone v1.76.0 de 29 à 33 Mo, pas d'asset Android | [rclone, release v1.76.0](https://github.com/rclone/rclone/releases/tag/v1.76.0) | 2026-11-06 | 2026-12-06 | haute |
| [140] | librclone expérimental, dépend de cgo | [rclone, librclone README](https://github.com/rclone/rclone/blob/master/librclone/README.md) | inconnue | 2026-12-06 | haute |
| [141] | Ludusavi v0.31.0 : archives de 11,6 à 14,4 Mo, pas de build ARM | [GitHub API, Ludusavi releases](https://api.github.com/repos/mtkennerly/ludusavi/releases/latest) | 2026-04-04 | 2026-12-06 | haute |
| [142] | Langages et licences (Syncthing, rclone, RomM, Ludusavi, Decky, EmuDeck) | [GitHub API, métadonnées de 7 dépôts](https://api.github.com/search/repositories?q=repo:syncthing/syncthing+repo:rclone/rclone+repo:mtkennerly/ludusavi+repo:SteamDeckHomebrew/decky-loader+repo:rommapp/romm+repo:JosefNemec/Playnite+repo:dragoonDorise/EmuDeck) | 2026-12-06 | 2026-12-06 | haute |
| [143] | Clients RomM par langage (Argosy en Kotlin) ; forks Android de Syncthing | [GitHub API, recherche de dépôts](https://api.github.com/search/repositories?q=romm+OR+syncthing-android+OR+emudeck+in:name,description&sort=stars&per_page=40) | 2026-12-06 | 2026-12-06 | haute |
| [144] | Niveaux de support Rust des cibles ARM et Android | [Rust Project, Platform Support](https://doc.rust-lang.org/rustc/platform-support.html) | inconnue | 2026-12-06 | haute |
| [145] | Taille d'une appli Tauri minimale | [Tauri, App Size](https://v2.tauri.app/concept/size/) | inconnue | 2026-12-06 | basse |
| [146] | Tailles des sauvegardes N64 | [meeq, SaveTest-N64](https://github.com/meeq/SaveTest-N64) | 2023-05 | 2026-12-06 | moyenne |
| [147] | Cartes mémoire PS1 de 128 Ko et PS2 de 8 Mo | [Wikipédia, via extrait de recherche](https://wikipedia.com/wiki/Portal:Video_games/Picture/61) | inconnue | 2026-12-06 | basse |
| [148] | Découverte globale Syncthing gérée par le projet ; relais publics | [Syncthing, Security Principles](https://docs.syncthing.net/users/security.html) | inconnue | 2026-12-06 | basse |
| [149] | Save states Dolphin de 50 à 500 Mo | [guide non officiel Dolphin (Mintlify)](https://www.mintlify.com/dolphin-emu/dolphin/user-guide/save-states) | inconnue | 2026-12-06 | basse |
| [150] | Sauvegarde Minecraft Switch de plus de 300 Mo | [Mojang, bug MCPE-41863](https://bugs-legacy.mojang.com/browse/MCPE-41863) | inconnue | 2026-12-06 | basse |
| [151] | melonDS Android : dossiers choisis par SAF | [rafaelvcaetano, DirectoryPickerContract.kt](https://github.com/rafaelvcaetano/melonDS-android/blob/HEAD/app/src/main/java/me/magnum/melonds/common/contracts/DirectoryPickerContract.kt) | inconnue | 2026-12-06 | moyenne |
| [152] | Vita3K Android : accès à tous les fichiers au-delà d'Android 10, sélecteur SAF | [Vita3K, StorageAccess.kt](https://github.com/Vita3K/Vita3K/blob/HEAD/android/app/src/main/java/org/vita3k/emulator/StorageAccess.kt) | inconnue | 2026-12-06 | haute |
| [153] | Steam Cloud ne couvre pas les raccourcis non-Steam | [forum Steam Community](https://steamcommunity.com/discussions/forum/1/4334229587331299080) | 2024-05-15 | 2026-12-06 | basse |

## Carte de péremption

Calcul : `recon_kit staleness` au 2026-12-06, sur les 153 constats du ledger, avec les fenêtres du pack technique (version 1 mois, prix 3 mois, compatibilité, écosystème et politiques 6 mois, paysage 12 mois, patterns 24 mois). Une source sans date prend la date de consultation comme référence ; une année seule compte pour le 1er janvier (hypothèse consignée dans le ledger).

**Bilan :** 31 constats sur 153 ont dépassé leur fenêtre. 71 constats viennent de sources sans date : leur fraîcheur repose sur la lecture du 2026-12-06.

| Classe (fenêtre) | Constats | Fenêtre dépassée | Sans date |
|---|---|---|---|
| version (1 mois) | 7 | 6 | 0 |
| prix (3 mois) | 10 | 1 | 5 |
| compatibilité (6 mois) | 62 | 9 | 30 |
| écosystème (6 mois) | 46 | 12 | 23 |
| politique (6 mois) | 9 | 0 | 9 |
| paysage (12 mois) | 7 | 1 | 0 |
| pattern (24 mois) | 12 | 2 | 4 |

**Constats porteurs dont la fenêtre est dépassée**

| Groupe | Constats | Date de la source | Ce que cela change |
|---|---|---|---|
| Cycle de vie du Steam Deck | reaper de Steam [85] ; FAQ Valve, veille et Wi-Fi [113] ; Dynamic Cloud Sync [115] ; typage Decky [98] ; `ludusavi wrap` [83] ; raccourcis non-Steam [153] | 2021-11 à 2026-01 | Ces constats portent la recommandation des déclencheurs (Recommandation 4). Le typage Decky reste utilisé par Ludo et Tender en 2026 [97][96], ce qui le corrobore indirectement. À relire par un test sur appareil (questions ouvertes 4 et 5) |
| Versions relevées par API | RetroArch v1.22.2 [6] ; Eden v0.2.1 [21] ; Hyjinx [22] ; Grout [100] ; rclone [139] ; Ludusavi [141] | 2025-11 à 2026-11 | Relevées le 2026-12-06 comme dernières versions ; la date est celle de la release. À relire avant toute décision qui dépend d'une version précise |
| Chemins et formats d'émulateurs | Ryujinx [24] ; profil Hyjinx [27] ; Cemu [33] ; sm64coopdx [45] ; MinUI [50] ; `.srm` N64 [54] ; RZIP [56] ; règles RetroAchievements [65] ; API rc_hash [66] ; DeSmuME [17] | 2020-05 à 2026-06 | À relire au moment d'écrire chaque adaptateur. Les adaptateurs se versionnent par version d'émulateur |
| Distributions et CFW | EmuDeck [25] ; guide Retro Game Corps [49] ; ROCKNIX [64] | 2025 | À relire avant d'empaqueter pour chaque CFW |
| Paysage | abandon de Syncthing Android [104] | 2024-10 | Toujours vrai en 2026 d'après les métadonnées GitHub [143] |
| Prix | appels d'API B2 gratuits [130] | 2026-03 | Corroboré par les pages tarifaires lues le 2026-12-06 [128][129] |
| Faits stables | règles de noms Windows [121] ; tailles des sauvegardes N64 [146] | 2023-05, 2024-08 | Risque faible : matériel et système de fichiers figés |

**Prochaines échéances** (constats encore frais) :
- **2027-01-01** : prix R2 [126][127], version stable de RomM [90].
- **2027-02-01** : avis DMCA [18], doc de la synchro cloud RetroArch [70], format `.dsv` [57].
- **2027-03-01** : prix Workers [131], doc et scripts EmuDeck [47][88][89], libultraship et Zelda64Recomp [41][42][44].
- **2027-03-06** : prix B2, Hetzner et AWS [128][129][133][134][135].

**Validité de la sélection (§6).** Le verdict repose sur des prix dont la fenêtre est de 3 mois : il faut relire les prix R2 avant le 2027-01-01 pour agir sur ce verdict. Au-delà du 2027-06-06 (deux trimestres), le rapport de sélection entier doit être rafraîchi.
