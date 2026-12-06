---
dimension: d6-backend-stack
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 18
---
# Digest d6-backend-stack — round 1

> **Comptage des sources.** 8 sources lues : 4 pages web (tarifs R2, tarifs B2, scopes Google Drive, Rust Platform Support), 2 réponses de l'API de recherche GitHub (chacune comptée comme 1 document ; elles couvrent 7 et environ 40 dépôts ; le champ `language` n'y donne que le langage principal) et 2 dépôts interrogés directement (rclone/rclone, mtkennerly/ludusavi). Si le responsable compte comme source chaque dépôt vu par la recherche, le budget est dépassé : C19 à C22 reposent sur ces métadonnées.
> Les constats marqués « extrait de recherche » ne reposent que sur des extraits WebSearch, non comptés comme sources lues ; ils sont donc en confiance basse, par règle.
> tool_calls = 18 : 1 ToolSearch, 4 WebFetch, 2 gh, 10 WebSearch, 1 Write.

## Constats

### A1. Stockage objet hébergé par SyncSave (tarifs)

- **C1.** Cloudflare R2 facture le stockage Standard 0,015 $/GB-mois et le stockage Infrequent Access (IA) 0,01 $/GB-mois.
  - source: https://developers.cloudflare.com/r2/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-10-30 (dateModified des données structurées de la page)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: tableau « Standard storage $0.015 / GB-month », « Infrequent Access storage $0.01 / GB-month ».

- **C2.** R2 facture les opérations de classe A 4,50 $/million (Standard) et 9,00 $/million (IA), et celles de classe B 0,36 $/million (Standard) et 0,90 $/million (IA). La sortie vers Internet est gratuite (Standard et IA) quand elle part directement de R2 : API Workers, API S3 ou domaines r2.dev. D'autres services facturés reliés au bucket peuvent facturer.
  - source: https://developers.cloudflare.com/r2/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-10-30
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: « Class A operations $4.50 / million requests » ; sortie « Free » « when egressing directly from R2 ».

- **C3.** Le palier gratuit de R2 couvre chaque mois 10 GB-mois de stockage, 1 million d'opérations de classe A et 10 millions de classe B, pour le stockage Standard seulement. IA impose une durée minimale de 30 jours (facturée même si l'objet est supprimé avant) et 0,01 $/GB de frais de récupération. Standard n'a pas de durée minimale.
  - source: https://developers.cloudflare.com/r2/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-10-30
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: le palier gratuit « only applies to Standard storage » ; IA facturée « even if the object was deleted ».

- **C4.** Backblaze B2 affiche un stockage « à partir de 6,95 $/TB/mois », facturé à l'octet-heure au taux de 6,95 $/TB/30 jours ; les 10 premiers GB sont toujours gratuits. Aucun prix par GB n'est publié ; par calcul, cela fait environ 0,00695 $/GB-mois.
  - source: https://www.backblaze.com/cloud-storage/pricing
  - éditeur: Backblaze
  - date_pub: page en ligne consultée le 2026-12-06 (aucune date de tarif ; le pied de page indique « © 2024 »)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: « Starts at $6.95 / TB / mo. » ; « First 10GB storage is always free. »

- **C5.** B2 offre la sortie jusqu'à 3 fois le stockage moyen mensuel (calculé en octets-heures sur le cycle), puis la facture 0,01 $/GB. Au-delà de 3 fois, la sortie reste gratuite via de nombreux partenaires CDN et calcul.
  - source: https://www.backblaze.com/cloud-storage/pricing
  - éditeur: Backblaze
  - date_pub: page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: sortie gratuite jusqu'à 3x le « average monthly storage » ; au-delà « $0.01 per GB ».

- **C6.** Chez B2, les appels API de classes A, B et C sont gratuits pour les clients à l'usage. La classe D coûte 0,004 $ par 10 000 appels, les 2 500 premiers appels de classe D de chaque jour étant gratuits. Il n'y a ni frais de taille minimale de fichier ni durée minimale de stockage. Les engagements annuels (1 à 5 ans) sont facturés en début de contrat.
  - source: https://www.backblaze.com/cloud-storage/pricing
  - éditeur: Backblaze
  - date_pub: page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute (chiffres cités tels quels ; la page lue ne dit pas quelles opérations relèvent de la classe D)
  - classe: pricing
  - appui: « Class A, B, and C API calls are free for pay-as-you-go customers. » ; « Class D transactions cost $0.004 per 10,000 calls. »

- **C7.** AWS S3 Standard coûterait environ 0,023 $/GB-mois pour les 50 premiers TB (paliers dégressifs au-delà, variations par région), requêtes, récupération et transfert étant facturés à part. Les prix de sortie et des requêtes n'ont pas été obtenus. Les conditions de palier gratuit vues (5 GB, 20 000 GET, 2 000 PUT, 100 GB de sortie par mois pendant un an) viennent, selon le moteur lui-même, de pages AWS anciennes et peuvent être périmées.
  - source: https://aws.amazon.com/s3/pricing/ et https://aws.amazon.com/pricing/ (extraits de recherche ; page de tarifs non lue)
  - éditeur: Amazon Web Services
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pricing
  - appui: extrait : « S3 Standard starts at $0.023 per GB-month for the first 50 TB » ; le moteur précise « from older AWS pages ».

### A2. Stockage apporté par l'utilisateur (BYO) et moteur rclone

- **C8.** Pour l'API Google Drive, `drive.file` et `drive.appdata` (alias `drive.appfolder`) sont classés « non-sensitive (recommended) ». `drive` (accès complet), `drive.readonly`, `drive.metadata(.readonly)`, `drive.activity(.readonly)`, `drive.meet.readonly` et `drive.scripts` sont « restricted ». `drive.file` limite l'accès aux fichiers que l'utilisateur choisit de partager avec l'appli (ouverts avec elle ou via un sélecteur) ; `drive.appdata` limite l'accès aux données de configuration propres à l'appli.
  - source: https://developers.google.com/workspace/drive/api/guides/api-specific-auth
  - éditeur: Google for Developers
  - date_pub: page en ligne consultée le 2026-12-06 (pas de date visible)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: policy
  - appui: tableau des scopes : drive.appdata et drive.file « Non-sensitive (recommended) », drive « Restricted ».

- **C9.** Les scopes Drive restreints exigent la vérification OAuth du niveau « restricted ». Si les données passent par des serveurs ou y sont stockées, une évaluation de sécurité s'ajoute. Seules les applis des catégories « backup and sync », « productivity and education » et « reporting and security » peuvent les utiliser. La page dit aussi que les applis publiques qui accèdent aux données utilisateur « must complete a verification process ». Le texte lu ne précise pas le cas des scopes non sensibles.
  - source: https://developers.google.com/workspace/drive/api/guides/api-specific-auth
  - éditeur: Google for Developers
  - date_pub: page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: policy
  - appui: « store restricted scope data on servers (or transmit) » → « must go through a security assessment ».

- **C10.** Une appli API Dropbox naît en statut « development » et peut lier jusqu'à 500 utilisateurs. La demande de production n'est examinée qu'à partir de 50 utilisateurs liés. L'éditeur a alors deux semaines pour être approuvé, faute de quoi les nouvelles liaisons sont gelées. L'examen vérifie que les permissions ne sont pas plus larges que nécessaire. Le guide recommande l'« App Folder » si l'appli n'a besoin que de ses propres fichiers.
  - source: https://www.dropbox.com/developers/reference/developer-guide ; https://www.dropboxforum.com/t5/Dropbox-API-Support-Feedback/Production-Approval-for-a-very-small-amount-of-users/td-p/503543 (extraits de recherche)
  - éditeur: Dropbox (guide développeur) ; Dropbox Community (forum)
  - date_pub: guide non daté ; fils de forum anciens (dont un de l'ère 2020)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: policy
  - appui: extrait : « it will not be reviewed until your app has linked with at least 50 Dropbox users ».

- **C11.** Sur OneDrive (Microsoft Graph), le dossier d'appli s'obtient par `GET /drive/special/approot`. Il est créé à la première requête, en général sous /Apps/{Nom de l'appli}, avec le scope `Files.ReadWrite.AppFolder`. Une page dit la forme déléguée valable seulement pour les comptes personnels ; une autre page et une table de compatibilité se contredisent pour OneDrive Entreprise et SharePoint. Le dossier compte dans le quota de l'utilisateur. Un fil Q&A signale des dossiers nommés « Graph » au lieu du nom de l'appli ; correction non vérifiée.
  - source: https://learn.microsoft.com/en-us/graph/onedrive-sharepoint-appfolder ; https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/special-folders-appfolder?view=odsp-graph-online ; https://learn.microsoft.com/en-us/answers/questions/2129599/onedrive-app-folder-named-graph-instead-of-applica (extraits de recherche)
  - éditeur: Microsoft Learn
  - date_pub: non datées
  - consulté: 2026-12-06
  - confiance: basse
  - classe: policy
  - appui: extrait : « The app folder counts against quota ».

- **C12.** rclone v1.76.0 (publiée le 2026-11-06) fournit ces archives officielles : linux-arm64.zip 29 231 141 octets, linux-arm-v7.zip 30 389 321, linux-arm.zip 30 453 025, linux-amd64.zip 32 194 302, osx-arm64.zip 33 189 281 et windows-amd64.zip 32 193 987. Ce sont des tailles compressées ; le binaire décompressé n'a pas été mesuré. Aucun asset de cette version n'a « android » dans son nom.
  - source: https://api.github.com/repos/rclone/rclone/releases/latest (= https://github.com/rclone/rclone/releases/tag/v1.76.0)
  - éditeur: projet rclone (GitHub)
  - date_pub: 2026-11-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: version
  - appui: réponse API : tag_name v1.76.0, published_at 2026-11-06T16:29:59Z, champ size de chaque asset.

- **C13.** Le dépôt rclone (Go, licence MIT, voir C19) contient 72 répertoires sous `backend/`. Le compte inclut le paquet d'enregistrement `all` et des backends virtuels ou enveloppes (alias, crypt, chunker, union, combine, compress, hasher, cache, memory, local…). Parmi les backends de stockage figurent s3, b2, drive, dropbox, onedrive, webdav, sftp, smb, protondrive et iclouddrive. Le nombre de backends de stockage réels est donc inférieur à 72 ; il n'a pas été décompté.
  - source: https://api.github.com/repos/rclone/rclone/contents/backend
  - éditeur: projet rclone (GitHub)
  - date_pub: état de la branche par défaut au 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute (décompte brut des répertoires)
  - classe: compat
  - appui: l'API contents renvoie 72 répertoires (alias … zoho).

- **C14.** librclone compile rclone en bibliothèque C, avec des « shims » pour C et d'autres langages ; c'est une mince enveloppe au-dessus de l'RPC rclone. Elle repose sur cgo (Go et un compilateur GCC ou Clang requis) et se construit avec `go build --buildmode=c-shared` ou `c-archive`. Ses interfaces sont déclarées expérimentales.
  - source: https://github.com/rclone/rclone/blob/master/librclone/README.md (lu via l'API contents)
  - éditeur: projet rclone (GitHub)
  - date_pub: état de la branche par défaut au 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « the interfaces defined here are experimental and may change in the future ».

### A3. Pair-à-pair

- **C15.** Syncthing utilise par défaut des serveurs de découverte globale exploités par le projet (un « global cluster for public use »). Leur opérateur varie selon la source : la page sécurité nomme le développeur principal, un fil du forum la Syncthing Foundation. Les relais forment un pool public que n'importe qui peut héberger ; ils ne servent qu'en dernier recours. On peut auto-héberger un serveur de découverte. L'opérateur de découverte peut relier identifiants d'appareils et adresses IP ; un opérateur de relais voit l'identifiant de l'appareil.
  - source: https://docs.syncthing.net/users/stdiscosrv.html ; https://docs.syncthing.net/users/security.html ; https://docs.syncthing.net/v1.19.1/dev/infrastructure.html ; https://forum.syncthing.net/t/security-privacy-implications-of-using-the-global-discovery-servers-i-e-for-zero-days/22301 (extraits de recherche)
  - éditeur: projet Syncthing (documentation) ; Syncthing Community Forum
  - date_pub: non datées ; âges mixtes (la page d'infrastructure v1.19.1 est ancienne)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: extrait : les relais sont « a last resort if direct connections are not possible ».

### A4. Tailles de sauvegardes (pour estimer le stockage par utilisateur)

- **C16.** Nintendo a vendu trois cartes mémoire GameCube officielles : 59 blocs = 512 KB (4 Mb), 251 blocs = 2 MB (16 Mb) et 1019 blocs = 8 MB (64 Mb). 5 blocs sont réservés au système (capacités physiques de 64, 256 et 1024 blocs) et un secteur fait 8 KB. La carte de 1019 blocs est incompatible avec certains jeux. La carte tierce Datel MAX fait 16 MB (2048 blocs). La taille des fichiers GCI n'a pas été trouvée.
  - source: https://en.wikipedia.org/wiki/Nintendo_GameCube_Memory_Card (article « GameCube accessories ») ; https://en.wikipedia.org/wiki/GameCube (extraits de recherche)
  - éditeur: Wikipedia
  - date_pub: non datée
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: extrait : « 59 blocks (gray): 512 KB », « 251 blocks (black): 2 MB », « 1019 blocks (white): 8 MB ».

- **C17.** Les save states sont bien plus gros que les sauvegardes internes des jeux :
  - Un guide non officiel de Dolphin (GameCube/Wii) donne 50 à 500 MB par state, selon la RAM du jeu et les réglages.
  - mGBA stocke un state non compressé, de taille fixe par plateforme, quand la capture d'écran est désactivée ; sinon le state est compressé.
  - Le manuel MiB64 (N64) juge les states « relativement gros » face aux sauvegardes natives.
  - source: https://www.mintlify.com/dolphin-emu/dolphin/user-guide/save-states ; https://forums.mgba.io/showthread.php?tid=5624 ; https://mib64.github.io/manual/save-load-games (extraits de recherche)
  - éditeur: guide tiers (Mintlify, non officiel) ; forum mGBA ; manuel MiB64
  - date_pub: non datées
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: extrait : « Typical sizes: 50-500 MB per state » ; « Native saves are more reliable (and smaller!) ».

- **C18.** Certaines sauvegardes Switch sont volumineuses :
  - Une sauvegarde Minecraft Bedrock peut dépasser 300 MB après une longue exploration, et toutes les données du jeu partagent un « Game Data Save File » plafonné à 2 GB (traqueur de bugs Mojang).
  - Une sauvegarde Factorio de 71 MB a fait planter le jeu.
  - Les compilations BG1/BG2 et IWD/PS:T réservent chacune 61,5 MB de sauvegarde.
  - source: https://bugs-legacy.mojang.com/browse/MCPE-41863 ; https://mojira.dev/MCPE-93302 ; https://forums.factorio.com/viewtopic.php?p=672094 ; https://forums.beamdog.com/discussion/comment/1101431 (extraits de recherche)
  - éditeur: Mojang (traqueur de bugs) ; forums Factorio et Beamdog
  - date_pub: non datées (le traqueur « legacy » est ancien)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: extrait : « a Switch save can grow past 300MB » ; « maximum file size of 2GB ».

### B1. Langages des outils comparables

- **C19.** Voici, au 2026-12-06, le langage principal GitHub, la licence, les étoiles et la date du dernier push de chaque dépôt :

  | Dépôt | Langage | Licence | Étoiles | Dernier push |
  |---|---|---|---|---|
  | syncthing/syncthing | Go | MPL-2.0 | 91 373 | 2026-12-06 |
  | rclone/rclone | Go | MIT | 61 578 | 2026-12-04 |
  | JosefNemec/Playnite | C# | MIT | 14 686 | 2026-12-06 |
  | rommapp/romm | Python | AGPL-3.0 | 14 607 | 2026-12-06 |
  | SteamDeckHomebrew/decky-loader | TypeScript | GPL-2.0 | 7 573 | 2026-12-04 |
  | mtkennerly/ludusavi | Rust | MIT | 6 663 | 2026-12-06 |
  | dragoonDorise/EmuDeck | Shell | GPL-3.0 | 3 551 | 2026-12-04 |

  - source: https://api.github.com/search/repositories?q=repo:syncthing/syncthing+repo:rclone/rclone+repo:mtkennerly/ludusavi+repo:SteamDeckHomebrew/decky-loader+repo:rommapp/romm+repo:JosefNemec/Playnite+repo:dragoonDorise/EmuDeck
  - éditeur: GitHub (métadonnées des dépôts)
  - date_pub: données au 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute (langage principal seulement ; instantané, sans série temporelle)
  - classe: ecosystem
  - appui: champs language, license.spdx_id, stargazers_count et pushed_at de la réponse.

- **C20.** L'écosystème RomM compte des clients dans toutes les piles :
  - rommapp/argosy-launcher, en Kotlin : client Android natif (774 étoiles, push le 2026-12-05).
  - rommapp/grout, en Go : client pour handhelds Linux rétro (260 étoiles, push le 2026-12-04).
  - rommapp/ludo, en Python : client Steam Deck (plugin Decky) et bureau.
  - RompEmu/RomP, en Rust : bureau Windows, Linux et macOS.
  - chaun14/romm-client, en TypeScript : client de bureau qui synchronise aussi les sauvegardes.
  - ilyas-hallak/romm-ios-app, en Swift : client iOS.
  - AverageConsumer/R-Shop, en Dart : client Android.
  - mattsays/romm-mobile, en TypeScript : client Android (dernier push le 2026-06-29).

  RomM lui-même se décrit comme « self-hosted ».
  - source: https://api.github.com/search/repositories?q=romm+OR+syncthing-android+OR+emudeck+in:name,description&sort=stars&per_page=40
  - éditeur: GitHub (métadonnées et descriptions déclarées par les dépôts)
  - date_pub: données au 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute (métadonnées primaires ; langage principal seulement)
  - classe: ecosystem
  - appui: argosy-launcher « A native Android client for RomM for syncing, installing, and launching games » ; grout « A RomM Client for your Linux retro handheld ».

- **C21.** Côté Syncthing sur Android, l'appli officielle syncthing/syncthing-android (Java) n'a plus été poussée depuis le 2024-12-03. Le fork actif est researchxxl/syncthing-android, « Syncthing-Fork » (Java, 3 523 étoiles, push le 2026-12-06). chenxiaolong/BasicSync (Kotlin, 815 étoiles) sert à faire tourner Syncthing sur Android. Hors Android, d0nizam/kosyncthing_plus.koplugin (Lua) embarque un démon Syncthing dans KOReader. Toutes ces intégrations se décrivent comme des enveloppes autour du démon Syncthing.
  - source: https://api.github.com/search/repositories?q=romm+OR+syncthing-android+OR+emudeck+in:name,description&sort=stars&per_page=40
  - éditeur: GitHub (métadonnées des dépôts)
  - date_pub: données au 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute (métadonnées déclarées)
  - classe: ecosystem
  - appui: « Syncthing-Fork - A Syncthing Wrapper for Android. » ; « embeds a fully managed Syncthing daemon inside KOReader ».

- **C22.** Le dépôt principal d'EmuDeck est en Shell (C19). L'appli de bureau est EmuDeck/emudeck-electron (JavaScript, push le 2026-11-04). S'y ajoutent une édition Windows en PowerShell (EmuDeck/emudeck-we) et des plugins Decky en TypeScript (EmuDecky, MetaDeck, Emuchievements).
  - source: https://api.github.com/search/repositories?q=romm+OR+syncthing-android+OR+emudeck+in:name,description&sort=stars&per_page=40
  - éditeur: GitHub (métadonnées des dépôts)
  - date_pub: données au 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: description « EmuDeck Desktop Electron Wrapper » ; emudeck-we « Windows Edition ».

### B2. Tailles de binaires et d'applis

- **C23.** Ludusavi v0.31.0 (Rust, publiée le 2026-04-04) était encore la dernière version au 2026-12-06. Ses archives : linux.tar.gz 14 389 479 octets, mac.tar.gz 11 557 467, win64.zip 13 802 820, win32.zip 12 240 939. Il n'existe aucun asset ARM Linux ni Android.
  - source: https://api.github.com/repos/mtkennerly/ludusavi/releases/latest
  - éditeur: mtkennerly/ludusavi (GitHub)
  - date_pub: 2026-04-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: version
  - appui: réponse API : tag_name v0.31.0, published_at 2026-04-04T20:56:28Z, tailles des assets.

- **C24.** Ludusavi délègue la sauvegarde cloud à Rclone, utilisé comme outil externe. Elle accepte tout remote Rclone et aide à configurer Google Drive, OneDrive, Dropbox, Box, FTP, SMB et WebDAV. Le support est vérifié avec Rclone 1.62.2. Si le local et le cloud ne sont pas synchronisés au départ, Ludusavi avertit d'un conflit et laisse les données cloud intactes.
  - source: https://github.com/mtkennerly/ludusavi/blob/master/docs/help/cloud-backup.md (lu via l'API contents)
  - éditeur: mtkennerly/ludusavi (GitHub)
  - date_pub: état de la branche par défaut au 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « Ludusavi integrates with Rclone to provide cloud backups. » ; « Any Rclone remote is supported ».

- **C25.** Selon la doc officielle, une appli Tauri minimale peut peser moins de 600 KB, car elle utilise la webview du système. Un bundle Linux AppImage passe de 2 à 6 MB à plus de 70 MB, car il embarque toutes les dépendances.
  - source: https://v2.tauri.app/start/ ; https://v2.tauri.app/concept/size/ ; https://v2.tauri.app/distribute/appimage/ (extraits de recherche)
  - éditeur: Tauri
  - date_pub: non datées
  - consulté: 2026-12-06
  - confiance: basse
  - classe: version
  - appui: « A minimal Tauri app can be less than 600KB in size. » ; « from the 2-6 MB range to 70+ MB ».

- **C26.** D'après la doc officielle de Flutter, une appli release minimale contient le moteur, le framework et le code de l'appli ; sa taille dépend surtout des assets, des polices et des paquets. Les extraits obtenus ne donnent aucun chiffre exact ; le résumé parle de « quelques mégaoctets » compressés pour le moteur.
  - source: https://docs.flutter.dev/perf/app-size (extrait de recherche)
  - éditeur: Flutter (Google)
  - date_pub: non datée
  - consulté: 2026-12-06
  - confiance: basse
  - classe: version
  - appui: « A minimal release Flutter application includes the Flutter engine, the framework, and your application code. »

### B3. Compilation croisée et embarquement mobile

- **C27.** Niveaux de support Rust des cibles utiles (page Platform Support) :

  | Cible | Niveau | Notes |
  |---|---|---|
  | aarch64-unknown-linux-gnu | Tier 1 avec outils hôtes | noyau 4.1+, glibc 2.17+ |
  | aarch64-unknown-linux-musl | Tier 2 avec outils hôtes | musl 1.2.5 |
  | armv7-unknown-linux-gnueabihf | Tier 2 avec outils hôtes | glibc 2.17 |
  | armv7-unknown-linux-musleabihf | Tier 2 sans outils hôtes | musl 1.2.5, std ✓ |
  | arm-unknown-linux-gnueabihf (Armv6) | Tier 2 avec outils hôtes | |
  | aarch64-linux-android, armv7-linux-androideabi | Tier 2 sans outils hôtes | std ✓ |
  | x86_64 Linux, aarch64 macOS, x86_64 et aarch64 Windows MSVC | Tier 1 | macOS 11+ |

  - source: https://doc.rust-lang.org/rustc/platform-support.html
  - éditeur: Rust Project (rustc book)
  - date_pub: page en ligne consultée le 2026-12-06 (non datée)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: tableau des cibles : « aarch64-unknown-linux-musl … ARM64 Linux with musl 1.2.5 » en Tier 2 with Host Tools.

- **C28.** Pour Rust, Tier 1 signifie « guaranteed to work » : binaires officiels et tests automatisés à chaque changement. Tier 2 signifie « guaranteed to build » : bibliothèque standard officielle construite, mais tests automatisés pas toujours exécutés.
  - source: https://doc.rust-lang.org/rustc/platform-support.html
  - éditeur: Rust Project
  - date_pub: page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « Tier 1 targets can be thought of as 'guaranteed to work'. » ; Tier 2 « 'guaranteed to build' ».

- **C29.** En pratique, Go produit des binaires pour ARM Linux : rclone publie des binaires officiels linux-arm, linux-arm-v7 et linux-arm64 (C12), et Grout, client RomM pour handhelds Linux rétro, est écrit en Go (C20). La liste officielle GOOS/GOARCH (go.dev) n'a pas été lue.
  - source: https://api.github.com/repos/rclone/rclone/releases/latest ; https://api.github.com/search/repositories?q=romm+OR+syncthing-android+OR+emudeck+in:name,description&sort=stars&per_page=40
  - éditeur: projet rclone ; GitHub
  - date_pub: 2026-11-06 ; données au 2026-12-06
  - consulté: 2026-12-06
  - confiance: moyenne (inférence tirée de deux observations primaires, sans la doc Go)
  - classe: compat
  - appui: assets « rclone-v1.76.0-linux-arm64.zip » et « linux-arm-v7.zip » ; grout, langage Go.

- **C30.** UniFFI (Mozilla) génère des liaisons à partir de code Rust :
  - Kotlin, Swift, Python et Ruby sont pris en charge d'office ; C# et Go le sont par des projets tiers.
  - UniFFI sert dans Firefox mobile et desktop.
  - Ses liaisons Kotlin passent par JNA. Un projet tiers signale que JNI_OnLoad n'est alors pas appelé, ce qui gêne les crates qui ont besoin du contexte Android ; correction non vérifiée.
  - Un plugin Gradle « Cargo NDK » enveloppe cargo-ndk.
  - Les crates uniffi sont reprises dans AOSP (external/rust/crates).
  - source: https://docs.rs/crate/uniffi/latest ; https://android.googlesource.com/platform/external/rust/crates/uniffi/ ; https://github.com/loshine/gobley (extraits de recherche)
  - éditeur: Mozilla (via docs.rs) ; Android Open Source Project ; projet tiers
  - date_pub: non datées (version 0.31.2 mentionnée)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: extrait : « support for Kotlin, Swift, Python and Ruby » ; liaisons C# et Golang tierces.

## Tableau récapitulatif

**Tableau 1 : options de backend**

| Option backend | Coût stockage | Coût sortie / opérations | Contraintes (quotas, validation OAuth, minimums) | Exploitation |
|---|---|---|---|---|
| Cloudflare R2 (service SyncSave) | Standard 0,015 $/GB-mois ; IA 0,01 (C1) | sortie gratuite ; A 4,50 $/M, B 0,36 $/M (C2) | gratuit chaque mois : 10 GB-mois, 1 M A, 10 M B (Standard) ; IA : 30 j minimum et 0,01 $/GB à la récupération (C3) | à opérer par SyncSave ; API S3 et Workers (C2) |
| Backblaze B2 (service SyncSave) | 6,95 $/TB-mois, soit ≈ 0,00695 $/GB ; 10 GB gratuits (C4) | sortie gratuite jusqu'à 3× le stockage moyen, puis 0,01 $/GB (C5) ; classes A/B/C gratuites ; D à 0,004 $/10 000 au-delà de 2 500/jour (C6) | pas de taille ni de durée minimale (C6) | à opérer par SyncSave ; non trouvé (détails de l'API) |
| AWS S3 Standard | ≈ 0,023 $/GB-mois jusqu'à 50 TB (C7, basse) | non trouvé | palier gratuit peut-être périmé (C7) | à opérer par SyncSave |
| Hetzner / Scaleway | non trouvé | non trouvé | non trouvé | non trouvé |
| Google Drive (BYO) | quota de l'utilisateur (non vérifié pour Drive) | non trouvé (quotas d'API) | drive.file et drive.appdata non sensibles ; drive restreint, donc vérification, plus évaluation de sécurité si les données passent par des serveurs (C8, C9) | aucun stockage chez SyncSave ; projet OAuth Google à maintenir (C9) |
| Dropbox (BYO) | non trouvé | non trouvé | statut dev limité à 500 utilisateurs ; examen de production obligatoire dès 50 utilisateurs, sous 2 semaines, sinon gel (C10, basse) | approbation de l'appli Dropbox (C10) |
| OneDrive / Graph (BYO) | compte dans le quota de l'utilisateur (C11, basse) | non trouvé | Files.ReadWrite.AppFolder ; délégué réservé aux comptes perso selon une page, docs contradictoires pour Entreprise (C11) | dossier approot ; anomalie de nommage « Graph » (C11) |
| WebDAV / Nextcloud (BYO) | non trouvé | non trouvé | non trouvé | non trouvé |
| rclone / librclone (moteur BYO embarqué) | — | — | librclone expérimental, cgo (C14) ; 72 répertoires de backends, dont des virtuels (C13) | archives de 29 à 33 MB compressées (C12) |
| Syncthing (P2P) | sans objet (P2P ; non sourcé ce tour) | non trouvé | découverte globale exploitée par le projet ; relais publics bénévoles en dernier recours (C15, basse) | dépend des serveurs du projet, sauf découverte auto-hébergée (C15) |

**Tableau 2 : outils comparables et piles client**

| Outil comparable ou stack | Langage / framework | Taille de binaire ou d'appli | Cibles (OS / ARM / Android) |
|---|---|---|---|
| Syncthing | Go (C19) | non trouvé (assets non interrogés) | Android via des enveloppes Java ou Kotlin (C21) ; le reste non trouvé |
| rclone | Go (C19) | de 29,2 MB (linux-arm64) à 33,2 MB (osx-arm64), compressé (C12) | Linux amd64, arm, armv7 et arm64 ; macOS arm64 ; Windows amd64 ; pas d'asset Android (C12) |
| Ludusavi | Rust (C19) | archives de 11,6 à 14,4 MB (C23) | Windows 32 et 64 bits, Linux, macOS ; ni ARM ni Android (C23) |
| EmuDeck | Shell (C19) ; appli Electron en JavaScript (C22) | non trouvé | édition Windows en PowerShell (C22) ; le reste non trouvé |
| Decky Loader | TypeScript, langage principal (C19) | non trouvé | non trouvé |
| RomM | Python, serveur auto-hébergé (C19, C20) | — | — |
| Argosy (client RomM) | Kotlin (C20) | non trouvé | Android (C20) |
| Grout (client RomM) | Go (C20) | non trouvé | handhelds Linux rétro (C20) |
| Syncthing-Fork | Java (C21) | non trouvé | Android (C21) |
| Playnite | C# (C19) | non trouvé | non trouvé |
| Tauri | Rust et webview du système | moins de 600 KB en minimal ; AppImage de 2–6 MB à plus de 70 MB (C25, basse) | non trouvé ce tour |
| Electron | — | non trouvé | non trouvé |
| Flutter | Dart | aucun chiffre exact (C26, basse) | non trouvé ce tour |
| Rust (cibles) | — | — | aarch64-musl en Tier 2 avec outils hôtes ; armv7-musl en Tier 2 ; Android aarch64 et armv7 en Tier 2 ; desktop en Tier 1 (C27, C28) |
| Go (cibles) | — | — | linux arm, armv7 et arm64 en pratique (C29) |
| UniFFI (Rust vers Kotlin) | Rust | — | Android via Kotlin et JNA (C30, basse) |

## Pistes à suivre

- **Le coût des opérations peut dépasser celui du stockage.** Calculs faits à partir de C1, C2, C4, C6 et C7, à confirmer.
  - Pour 100 MB par utilisateur, le stockage coûte environ 0,0015 $/mois chez R2, 0,0007 $ chez B2 et 0,0023 $ chez AWS (basse).
  - Un appareil qui interroge le bucket toutes les 5 min fait 8 640 requêtes/mois. Facturées en classe A chez R2, elles coûtent environ 0,039 $ par appareil et par mois au-delà du palier gratuit, soit environ 0,12 $ pour 3 appareils, au-dessus de la cible « quelques centimes ».
  - Il faut vérifier quelles opérations S3 sont en classe A ou B chez R2 (ListObjects, PutObject, HeadObject) et en classe D chez B2. L'enjeu : savoir s'il faut une couche de métadonnées ou de notifications plutôt que lister le bucket.
- **La grille B2 a pu changer.** La page lue (6,95 $/TB, classes A/B/C gratuites, nouvelle classe D) diffère de ce que je crois savoir de la grille antérieure : 6 $/TB, classes B et C payantes. C'est une croyance non vérifiée. À confirmer sur la page des transactions B2 et dans un éventuel billet d'annonce daté.
- **La sortie B2 peut dépasser 3× pour une appli de synchro.** De petits fichiers souvent re-téléchargés par plusieurs appareils peuvent dépasser 3 fois le stockage moyen. Le surcoût reste faible (0,01 $/GB, C5) mais doit être modélisé.
- **Grout (rommapp/grout, Go) et Argosy (rommapp/argosy-launcher, Kotlin) sont des précédents directs.** Ils montrent un démon pour handheld CFW et un client Android. À lire : leurs tailles de release, les CFW pris en charge (muOS, Knulli, ROCKNIX, NextUI… à vérifier) et leur usage de l'API de synchronisation des sauvegardes de RomM. RomM est sous AGPL-3.0 : c'est une référence de protocole, pas une option grand public.
- **Syncthing comme moteur P2P.** Les intégrations observées enveloppent le démon (C21). Restent à mesurer la taille du binaire ARM et la RAM sur des appareils de 1 GB ou moins, et à confirmer l'absence d'API de bibliothèque stable. Une contradiction est à trancher : la découverte est-elle hébergée par le développeur principal ou par la Syncthing Foundation (C15) ?
- **Google Drive : vérifier ce que coûtent les scopes non sensibles.** Il faut savoir si une appli limitée à drive.file ou drive.appdata doit quand même passer la vérification de marque, et si elle subit l'écran « unverified app » ou un plafond d'utilisateurs. Il faut aussi vérifier si drive.file couvre les fichiers créés par l'appli (croyance non vérifiée) et comment le dossier caché appdata se comporte vis-à-vis du quota.
- **Dropbox et OneDrive : relire les docs actuelles.** Pour Dropbox, relire le guide développeur en direct (C10 vient d'extraits mêlés à des fils de forum anciens). Pour OneDrive, savoir si l'AppFolder est pris en charge sur les comptes Entreprise et si l'anomalie « Graph » est corrigée (C11).
- **rclone et librclone.** librclone est expérimental (C14) et les archives rclone pèsent environ 29 MB (C12). Une version allégée de rclone, limitée aux backends utiles, est-elle possible ? Sinon, faut-il appeler directement les SDK et API (Drive, Dropbox, Graph, S3) ? À chercher aussi dans le traqueur d'issues : l'état réel de librclone.
- **Tailles de sauvegardes manquantes.** La page https://snes.nesdev.org/wiki/Save_file_formats et un fil TASVideos sur la SaveRAM N64 sont apparus dans les résultats sans être lus. Restent à couvrir : PS1, PS2 (les 8 MB du brief, non revérifiés), NDS, Wii, PSP, 3DS, PS3 et la taille des fichiers GCI.
- **Base de comparaison des tailles d'appli.** Manquent la taille de référence d'Electron, un chiffre officiel pour une appli Flutter minimale (je crois que la FAQ Flutter en donne un, non vérifié) et des mesures de RAM pour Tauri, Flutter, Go et Rust sur ARM.
- **Option européenne.** Les tarifs de Hetzner Object Storage et de Scaleway n'ont pas été cherchés, faute de budget.

## Cherché sans trouver

- **AWS S3 :** la page de tarifs n'a pas été lue (budget). Prix de sortie, prix des requêtes et conditions actuelles du palier gratuit non obtenus ; seul le stockage est connu, en confiance basse (C7).
- **Hetzner Object Storage et Scaleway :** non cherchés (budget).
- **WebDAV et Nextcloud :** non cherchés.
- **Syncthing :** aucune preuve d'embarquement comme bibliothèque ; seules des enveloppes autour du démon ont été observées (C21). La spécification du Block Exchange Protocol n'a pas été lue, ni les tailles des binaires publiés.
- **Taille d'une appli Electron :** non cherchée.
- **Chiffre exact pour une appli Flutter minimale :** absent des extraits (C26).
- **Empreinte mémoire (RAM) de Tauri, d'un démon Go ou Rust sur handheld ARM :** non trouvée.
- **Doc officielle de gomobile et liste GOOS/GOARCH (go.dev), doc de cargo-ndk, flutter_rust_bridge :** non cherchées. cargo-ndk n'apparaît que via l'extrait UniFFI (C30).
- **Tailles de sauvegardes :** non trouvées pour les sauvegardes sur batterie GB, GBA, NES et SNES, pour NDS, N64 (hors states), PS1, PS2, Wii, PSP, 3DS et PS3, ni pour les fichiers GCI. Seuls la GameCube (C16), les states (C17) et des cas extrêmes Switch (C18) sont couverts, tous en confiance basse.
- **Métriques GitHub dans le temps** (historique des étoiles, cadence des releases) : seuls des instantanés au 2026-12-06 ont été lus (C19 à C22).
- **Langages secondaires :** le langage du backend de Decky Loader et les OS ciblés par Playnite n'ont pas été trouvés ; seul le langage principal est connu.
