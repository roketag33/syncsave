---
dimension: d4-moteur-sync
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 16
---
# Digest d4-moteur-sync — round 1

> **Comptage des sources.** Un dépôt GitHub lu via `gh` compte pour une source (code ou docs d'un même projet), comme le brief le fait pour RetroArch (« task_cloudsync.c and network/cloud_sync/* »). Les 8 sources :
> - S1 : code RetroArch. `tasks/task_cloudsync.c` (master et tag v1.22.2), `retroarch.c` (master et v1.22.2), en-tête de `samples/runloop/cloudsync_unload/cloudsync_unload_test.c`, listes de `network/cloud_sync/`.
> - S2 : docs Ludusavi. `docs/help/cloud-backup.md` et `docs/help/game-launch-wrapping.md`.
> - S3 : README de `ludusavi-manifest`.
> - S4 : code EmuDeck. `functions/ToolScripts/emuDeckCloudSync.sh`, `functions/cloudSyncHealth.sh`, extrait de `functions/helperFunctions.sh`, `tools/launchers/retroarch.sh`.
> - S5 : page Steamworks « Steam Cloud ».
> - S6 : page Syncthing « Understanding Synchronization ».
> - S7 : page rclone « Bisync ».
> - S8 : une réponse de l'API GitHub Search portant sur les issues de RetroArch, rclone, steam-for-linux, EmuDeck, decky-cloud-save et syncthing (titres et environ 230 premiers caractères du corps).
>
> Les 4 WebSearch, dont seuls les extraits ont été lus, sont notées « basse ». Les champs « appui » paraphrasent la source. Seuls les identifiants techniques (fichiers, options, clés, motifs de nommage) et une citation courte sont repris tels quels.

## Constats

### RetroArch Cloud Sync (S1)

- **C1.** Le moteur de RetroArch fait un diff à trois voies sur des listes de fichiers triées. Les trois listes sont le manifeste serveur, le manifeste local (état du dernier sync) et un manifeste en mémoire de l'état courant du disque. Les phases s'enchaînent ainsi : BEGIN → FETCH_SERVER_MANIFEST → READ_LOCAL_MANIFEST → BUILD_CURRENT_MANIFEST → DIFF → UPDATE_MANIFESTS → END.
  - source: https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11 (dernier commit sur le fichier, branche master)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: le commentaire de `task_cloud_sync_diff_next` décrit un diff à trois voies sur des listes triées, élément par élément. L'enum `CLOUD_SYNC_PHASE_*` liste les phases.

- **C2.** Les manifestes sont des fichiers JSON dont chaque entrée porte `path` et `hash`. Le hash est un MD5 (32 chiffres hexadécimaux), calculé par blocs de 256 Kio. Le manifeste local s'appelle `manifest.local` et se trouve sous le dossier « core assets ». Une suppression est enregistrée comme une entrée à hash vide (pierre tombale), ce qui distingue « supprimé » de « jamais vu ».
  - source: https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: `#define MANIFEST_FILENAME_LOCAL "manifest.local"`, `MD5_CTX`, `CS_HASH_CHUNK (256 * 1024)`. L'écrivain JSON ajoute les clés `"path"` et `"hash"`. Pour une suppression côté serveur, une entrée avec hash NULL est ajoutée.

- **C3.** Règles de décision par fichier :
  - hash serveur = hash disque : rien à faire ;
  - serveur ET disque modifiés depuis le dernier sync : conflit ;
  - disque seul modifié : upload ;
  - serveur seul modifié : download ;
  - pierre tombale côté serveur : suppression locale ;
  - fichier nouveau d'un seul côté : copié vers l'autre ;
  - fichier présent des deux côtés sans historique, avec des hash différents : conflit ;
  - fichier supprimé localement, serveur inchangé : suppression sur le serveur ;
  - fichier supprimé localement, serveur modifié : conflit ;
  - fichier déjà synchronisé mais absent du serveur : RetroArch suppose un serveur réinitialisé et ré-uploade.
  - source: https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: `task_cloud_sync_check_server_current` et `task_cloud_sync_diff_next`. La chaîne de décision est : `server_changed && current_changed` → `resolve_conflict`, sinon `current_changed` → upload, sinon hash serveur non vide → fetch, sinon `delete_current_file`. Des commentaires couvrent la suppression locale avec changement serveur (conflit) et le serveur présumé réinitialisé.

- **C4.** Par défaut, un conflit n'est pas résolu. RetroArch journalise le changement conflictuel, laisse le fichier hors du manifeste local et termine sur une notification dont le titre mentionne « conflicts ». Sur master (non publié), deux commandes « Resolve: Keep Local » et « Resolve: Keep Server » relancent un sync dont le mode s'applique à **tous** les conflits du passage, pas fichier par fichier. Le tag v1.22.2 (2025-11-20, dernière release GitHub) ne contient pas ce mécanisme.
  - source: https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c ; https://github.com/libretro/RetroArch/blob/v1.22.2/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11 (master) ; release v1.22.2 du 2025-11-20
  - consulté: 2026-12-06
  - confiance: haute
  - classe: version
  - appui: le champ `conflict_resolution` vaut 0 (aucune), 1 (keep_local) ou 2 (keep_server) et il est fixé une fois par passage dans `task_push_cloud_sync_with_mode`. Mode 0 : conflit ignoré, fichier gardé hors du manifeste local. `retroarch.c` (master) traite `CMD_EVENT_CLOUD_SYNC_RESOLVE_KEEP_LOCAL/SERVER`. `grep -c conflict_resolution` vaut 0 sur v1.22.2.

- **C5.** Garde-fous contre la perte de données :
  - en mode non destructif (`cloud_sync_destructive` désactivé), le fichier local est déplacé dans `cloud_backups`, sous le dossier assets, avant d'être écrasé par un download ou supprimé suite à une suppression serveur ; si le renommage échoue, il est copié (commit du 2026-11-09) ;
  - les downloads sont écrits en `*.rafetching` puis mis en place ;
  - `manifest.local` est écrit dans un fichier temporaire puis remplacé, pour éviter un manifeste tronqué ;
  - sont ignorés : `.tmp`, `.rafetching`, `.DS_Store`, le `retroarch.cfg` principal et les playlists `content_*.lpl` ;
  - les clés de chemin malformées ou à traversée de dossier venant du serveur sont refusées.
  
  La valeur par défaut de `cloud_sync_destructive` n'a pas été vérifiée.
  - source: https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: `task_cloud_sync_fetch_commit` appelle `backup_file` si `!destructive` et que le fichier local existe. Les autres garde-fous se lisent dans `task_cloud_sync_backup_file` (`"cloud_backups"`), `CS_FETCHING_SUFFIX ".rafetching"`, `task_cloud_sync_should_ignore_file` et le journal de refus des clés malformées.

- **C6.** Sur master (octobre–novembre 2026), RetroArch protège la sauvegarde en cours d'usage. Il diffère toute écriture sur un fichier de sauvegarde que le cœur en cours possède encore. À la fermeture du contenu, il attend que le deinit ait écrit la SRAM sur disque avant de lancer le sync : selon l'en-tête du test, un sync lancé plus tôt uploaderait l'ancien contenu. v1.22.2 n'a pas ce mécanisme.
  - source: https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c ; https://github.com/libretro/RetroArch/blob/master/samples/runloop/cloudsync_unload/cloudsync_unload_test.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-10-12 (commit « serialize save mutations with content ownership ») à 2026-11-11
  - consulté: 2026-12-06
  - confiance: haute
  - classe: version
  - appui: journal de report quand le cœur en cours possède le fichier, drapeau `RARCH_FLAGS_CLOUD_SYNC_ON_DEINIT` dans `CMD_EVENT_UNLOAD_CORE`. Le test vérifie qu'un seul sync part à la fermeture, une fois que le fichier contient la dernière SRAM et qu'aucun cœur ne le possède. 0 occurrence de « Deferring » sur v1.22.2.

- **C7.** Déclencheurs en v1.22.2 :
  - sync à la décharge du cœur, si le mode de sync est « automatique » ;
  - un second appel automatique dans `retroarch.c`, au contexte non identifié ;
  - la commande manuelle `CMD_EVENT_CLOUD_SYNC`.

  Déclencheurs sur master : sync au démarrage (il se termine avant que le cœur prenne la sauvegarde), au chargement et à la fermeture du contenu, « Sync Now » et « Resolve ». Une demande reçue pendant un sync est fusionnée en un seul sync de suivi, et une résolution l'emporte sur un sync simple. Auparavant, les choix du menu étaient ignorés pendant un sync automatique ; c'est corrigé sur master (commit du 2026-11-02). Aucun watcher ni minuterie périodique n'a été repéré dans les appels examinés. Un appel existe aussi dans le pilote UI iOS (`ui_cocoatouch.m`), contexte non vérifié.
  - source: https://github.com/libretro/RetroArch/blob/v1.22.2/retroarch.c ; https://github.com/libretro/RetroArch/blob/master/retroarch.c ; https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2025-11-20 (v1.22.2) ; 2026-11-11 (master)
  - consulté: 2026-12-06
  - confiance: haute (déclencheurs listés) ; moyenne (absence de watcher)
  - classe: pattern
  - appui: v1.22.2, `retroarch.c` l.3721-3723 : sync à la décharge du cœur si `cloud_sync_sync_mode == CLOUD_SYNC_MODE_AUTOMATIC`, plus un autre appel l.6052-6053. Master : commentaire de `tcs_followup_mode` (Sync Now, Resolve, sync de chargement ou de fermeture lancés après le sync en cours) et en-tête du test (voie « startup »).

- **C8.** Backends disponibles :
  - v1.22.2 : WebDAV, iCloud, iCloud Drive ;
  - master : en plus Google Drive, S3, SMB et NFS.

  Changer de backend efface `manifest.local`. Le code explique qu'un serveur différent transforme le diff en diff à quatre voies, source de conflits étranges ou de pertes de données. D'après les règles de C3, au sync suivant, les fichiers qui diffèrent deviennent des conflits au lieu d'être écrasés.
  - source: https://github.com/libretro/RetroArch/tree/master/network/cloud_sync ; https://github.com/libretro/RetroArch/tree/v1.22.2/network/cloud_sync ; task_cloudsync.c (`task_push_cloud_sync_update_driver`)
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11 (master) ; 2025-11-20 (v1.22.2)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: version
  - appui: master contient `google_drive.c icloud.m icloud_drive.m nfs.c s3.c smb.c webdav.c`, v1.22.2 `icloud.m icloud_drive.m webdav.c`. `filestream_delete(manifest_path)` est précédé du commentaire sur le diff à quatre voies.

- **C9.** Le périmètre synchronisé dépend de 4 interrupteurs : `cloud_sync_sync_configs` (dossier de config), `cloud_sync_sync_saves`, `cloud_sync_sync_thumbs` (vignettes) et `cloud_sync_sync_system` (dossier system). Les sous-dossiers couverts par « saves » n'ont pas été vérifiés : sauvegardes seules, ou aussi les états ?
  - source: https://github.com/libretro/RetroArch/blob/master/tasks/task_cloudsync.c
  - éditeur: libretro (RetroArch)
  - date_pub: 2026-11-11
  - consulté: 2026-12-06
  - confiance: haute (interrupteurs) ; sous-dossiers non vérifiés
  - classe: pattern
  - appui: `task_cloud_sync_directory_map_new`, l.666-699.

- **C10.** Côté issues :
  - « CloudSync begin failed » (#17315, ouverte depuis le 2024-12-30, 19 commentaires), signalée après avoir suivi le guide officiel docs.libretro.com/guides/retroarch-cloud-sync/ ;
  - « Cloud Sync WebDAV Support for Android » (#16847, ouverte le 2024-08-05, fermée le 2025-06-04).

  Aucune perte de sauvegarde due à un conflit n'apparaît dans les 8 premiers résultats.
  - source: https://github.com/libretro/RetroArch/issues/17315 ; https://github.com/libretro/RetroArch/issues/16847
  - éditeur: libretro (suivi d'issues)
  - date_pub: 2024-12-30 ; 2024-08-05
  - consulté: 2026-12-06
  - confiance: basse (titres et début du corps seulement)
  - classe: ecosystem
  - appui: réponse de l'API Search (S8), triée par nombre de commentaires.

### Steam Cloud (S5)

- **C11.** Steam Cloud a deux modes : l'API `ISteamRemoteStorage` et Steam Auto-Cloud. Auto-Cloud ne demande aucun code : le développeur déclare des groupes de fichiers. Chaque groupe a une racine (Root) choisie dans une liste prédéfinie, un sous-dossier (Subdirectory) qui accepte `{64BitSteamID}` et `{Steam3AccountID}`, un motif (Pattern) avec `*`, une restriction d'OS (« Cross-Platform » par défaut) et une option récursive (Recursive).
  - source: https://partner.steamgames.com/doc/features/cloud
  - éditeur: Valve (Steamworks)
  - date_pub: inconnue (page en ligne, non datée)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: la page oppose l'API, qui donne plus de contrôle, à Auto-Cloud, où il suffit de déclarer les groupes de fichiers. Elle détaille ensuite les champs Root, Subdirectory, Pattern, OS Restriction et Recursive.

- **C12.** Les « Root Overrides » remplacent une racine selon l'OS, pour des sauvegardes multiplateformes dont les dossiers diffèrent par OS. Champs : Original Root, OS, New Root, Add/Replace Path, et une case Replace Path. La racine de base doit être marquée `[Cross-Platform]`. Exemple Unity : les chemins `Application.persistentDataPath` de macOS et de Linux/SteamOS sont déclarés en override, Windows servant de racine de base.
  - source: https://partner.steamgames.com/doc/features/cloud
  - éditeur: Valve (Steamworks)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: section Root Overrides et exemple Unity de la page.

- **C13.** Steam synchronise les fichiers d'un jeu avant et après chaque session ; les fichiers modifiés partent vers les serveurs après la sortie du jeu. Hors Dynamic Cloud Sync, la page ne décrit aucun sync pendant la partie. Elle prévient que des fichiers gros ou nombreux consomment de la bande passante et peuvent retarder l'arrêt ou la relance.
  - source: https://partner.steamgames.com/doc/features/cloud
  - éditeur: Valve (Steamworks)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: phrase de la page : synchronisation « before and after every session », réplication après la sortie du jeu.

- **C14.** Dynamic Cloud Sync ne concerne que les apps marquées comme compatibles. Steam uploade les fichiers au moment de la mise en veille (exemple : Steam Deck), télécharge les changements à la reprise et notifie l'application que des fichiers locaux ont changé. Le jeu doit encadrer ses écritures avec `BeginFileWriteBatch` / `EndFileWriteBatch` et traiter `RemoteStorageLocalFileChange_t`, `GetLocalFileChangeCount` et `GetLocalFileChange`. Selon la page, l'activer pour des builds qui ne gèrent pas ces API peut entraîner des pertes de données.
  - source: https://partner.steamgames.com/doc/features/cloud
  - éditeur: Valve (Steamworks)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: section Dynamic Cloud Sync. Les wrappers de lot servent d'indices pour un sync sûr, et un avertissement porte sur la perte de données. Commandes de test : `@cloud_testdynamicsyncapp`, `prepare_for_suspend`, `resume_suspended_games`.

- **C15.** Quotas : le développeur fixe un quota d'octets et un nombre maximal de fichiers, appliqués par utilisateur et par jeu. Un `FileWrite` est limité à 100 Mo. La page recommande des fichiers petits, séparés par catégorie, et déconseille de synchroniser des réglages propres à une machine, comme les réglages vidéo. Les valeurs par défaut et le comportement en cas de dépassement ne figurent pas sur la page.
  - source: https://partner.steamgames.com/doc/features/cloud
  - éditeur: Valve (Steamworks)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: policy
  - appui: options « Byte quota per user » et « Number of files allowed per user » ; recommandation d'éviter les configurations propres à une machine.

- **C16.** D'après les extraits de recherche, la FAQ du support Steam dit que la fenêtre de conflit apparaît au lancement quand les fichiers locaux du jeu diffèrent de ceux du cloud, souvent après une partie hors ligne. Des guides tiers décrivent un choix entre « Cloud Save » et « Local Save », avec les dates de modification. Cette FAQ n'a pas été lue en source primaire, et la page Steamworks ne décrit ni la détection ni le dialogue.
  - source: https://help.steampowered.com/faqs/view/68D2-35AB-09A9-7678 (extrait WebSearch)
  - éditeur: Valve (support Steam)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: synthèse de résultats de recherche (FAQ support, guides tiers) ; aucune page lue.

### Ludusavi (S2, S3)

- **C17.** Le manifeste Ludusavi est un format YAML générique, compilé depuis PCGamingWiki, l'API Steam fournissant les noms de dossiers d'installation. Clés principales :
  - `files`, avec `tags` save/config et des contraintes `when` sur `os` et `store` ;
  - `installDir`, `registry`, `steam.id`.

  Les chemins utilisent 16 placeholders : `<root>`, `<game>`, `<base>`, `<home>`, `<storeGameId>`, `<storeUserId>`, `<osUserName>`, `<winAppData>`, `<winLocalAppData>`, `<winLocalAppDataLow>`, `<winDocuments>`, `<winPublic>`, `<winProgramData>`, `<winDir>`, `<xdgData>`, `<xdgConfig>`. On substitue d'abord les placeholders, puis on évalue le chemin comme un glob ; un dossier est inclus récursivement.
  - source: https://github.com/mtkennerly/ludusavi-manifest/blob/master/README.md
  - éditeur: mtkennerly (projet Ludusavi)
  - date_pub: 2026-11-09 (dernier commit du README)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: sections Format (exemple YAML, tableau des placeholders) et Implementation (substitution puis glob, récursivité des dossiers).

- **C18.** Un jeu peut embarquer un manifeste secondaire `.ludusavi.yaml` directement dans son dossier d'installation (`<base>`), et les outils compatibles doivent le détecter automatiquement. Les outils doivent implémenter le schéma tolérant `schema.yaml`, pas `schema.strict.yaml`. Ils peuvent tester un chemin même si sa contrainte d'OS ne s'applique pas, car les données sont parfois incomplètes. Le manifeste primaire se met à jour par GET conditionnel (`ETag` / `If-None-Match`) sur l'URL raw de la branche `data`.
  - source: https://github.com/mtkennerly/ludusavi-manifest/blob/master/README.md
  - éditeur: mtkennerly
  - date_pub: 2026-11-09
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: section Implementation : détection de `.ludusavi.yaml` dans `<base>`, réalité du jeu de données sur les contraintes d'OS, procédure ETag (304 ou 200).

- **C19.** La sauvegarde cloud de Ludusavi passe par rclone, avec n'importe quel remote (support vérifié avec rclone 1.62.2). Avec la synchro automatique, Ludusavi vérifie au début d'un backup que local et cloud sont déjà synchronisés. Si oui, il uploade les changements après le backup. Sinon, il signale un conflit sans toucher aux données du cloud, et l'utilisateur tranche par un upload ou un download manuel.

  Le doc ne dit pas comment l'état « synchronisé » est déterminé, ni si une restauration télécharge d'abord depuis le cloud. Il propose aussi de placer la cible de backup dans un dossier Syncthing, sur Google Drive for Desktop ou sur un montage rclone.
  - source: https://github.com/mtkennerly/ludusavi/blob/master/docs/help/cloud-backup.md
  - éditeur: mtkennerly (Ludusavi)
  - date_pub: 2025-05-06 (dernier commit) ; release courante v0.31.0 du 2026-04-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: paragraphe sur la synchronisation automatique (vérification en début de backup, avertissement de conflit, données cloud laissées intactes) et liste des outils alternatifs.

- **C20.** `ludusavi wrap` restaure les données, lance le jeu, puis sauvegarde après la partie. Intégrations documentées :
  - Steam : options de lancement `ludusavi wrap --infer steam --gui -- %command%`, à poser jeu par jeu. Pour les raccourcis non-Steam, il faut inverser cible et options (constat du 2024-12-27).
  - Heroic 2.9.2+ : un script wrapper avec `--infer heroic` et `--config`, car Heroic surcharge `XDG_CONFIG_HOME`.
  - Lutris : un « Command prefix » global.
  - Playnite : le plugin officiel, ou des scripts « Execute before starting a game » / « Execute after exiting a game ».

  Sur Steam Deck en Game Mode, quitter le jeu par l'overlay Steam tue aussi le wrapper et empêche la sauvegarde post-partie. Sous Flatpak, le wrapper peut ne pas réussir à lancer le jeu.
  - source: https://github.com/mtkennerly/ludusavi/blob/master/docs/help/game-launch-wrapping.md
  - éditeur: mtkennerly (Ludusavi)
  - date_pub: 2026-01-23 (dernier commit)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: sections Steam, Non-Steam shortcuts, Heroic, Playnite et Lutris. Avertissement Steam Deck : l'overlay ferme aussi le wrapper, à éviter en quittant par le menu du jeu.

### Syncthing (S6)

- **C21.** Syncthing détecte un conflit quand un fichier a été modifié sur deux appareils et que les contenus diffèrent. Le perdant est renommé `<filename>.sync-conflict-<date>-<time>-<modifiedBy>.<ext>`. La version dont la mtime est la plus ancienne perd. À mtime égale, perd la version de l'appareil dont les 63 premiers bits de l'ID sont les plus grands. Si une suppression gagne contre une modification, le fichier modifié devient une copie de conflit. Les copies de conflit se propagent ensuite comme des fichiers ordinaires.
  - source: https://docs.syncthing.net/users/syncing.html
  - éditeur: Syncthing Foundation
  - date_pub: inconnue (doc « Written for v2.1.0 », pied de page v2.1.0-26-gf020590)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: section « Conflicting Changes » : nommage, règle de la mtime la plus ancienne, départage par ID d'appareil, cas où la suppression gagne, propagation des copies.

- **C22.** Syncthing n'écrit jamais directement dans le fichier de destination : il écrit une copie temporaire, dont les blocs sont vérifiés en SHA-256, puis la déplace. Le watcher regroupe les changements pendant 10 s (`fsWatcherDelayS`) et retarde les suppressions d'une minute. Un scan complet tourne par défaut toutes les heures environ (intervalle aléatoire entre 3/4 et 5/4). La page ne mentionne pas les version vectors et ne décrit aucune protection propre aux fichiers modifiés pendant un transfert.
  - source: https://docs.syncthing.net/users/syncing.html
  - éditeur: Syncthing Foundation
  - date_pub: inconnue (v2.1.0)
  - consulté: 2026-12-06
  - confiance: haute (écriture temporaire, délais) ; moyenne (absences)
  - classe: pattern
  - appui: sections sur les fichiers temporaires et sur le scan/watcher ; aucune occurrence de « version vector ».

### rclone bisync (S7, S8)

- **C23.** La doc présente `bisync` comme une commande avancée, à utiliser avec prudence (ajoutée en v1.58). La v1.64 a réduit les faux conflits ; la v1.66 l'a refondue sur un modèle « snapshot », avec `--compare` (size, modtime, checksum) et des copies perdantes numérotées par défaut. L'issue « Bisync should be considered experimental » (#6082, ouverte le 2022-04-03) a été fermée le 2024-01-20.
  - source: https://rclone.org/bisync/ ; https://github.com/rclone/rclone/issues/6082
  - éditeur: rclone
  - date_pub: inconnue (statut des tests de backends daté 2026-11-06) ; issue 2022-04-03 → 2024-01-20
  - consulté: 2026-12-06
  - confiance: haute (doc) ; moyenne (issue)
  - classe: version
  - appui: en-tête de la page et notes de version v1.64 et v1.66 ; titre et dates de l'issue.

- **C24.** bisync conserve les listings de Path1 et Path2 du passage précédent dans un dossier de travail, sous des noms dérivés des deux chemins. Par défaut il compare taille et mtime ; les checksums ne sont stockés que si on les utilise. Un contenu modifié sans changement de mtime ni de taille passe inaperçu.
  - source: https://rclone.org/bisync/
  - éditeur: rclone
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: sections sur les listings, `--compare` et les limitations.

- **C25.** `--resync` est obligatoire au premier passage, après un changement de filtres ou de réglages, et pour récupérer de certaines erreurs. Par défaut (`--resync-mode path1`), Path1 écrase Path2 pour les fichiers qui diffèrent. Autres modes : `path2`, `newer`, `older`, `larger`, `smaller`.
  - source: https://rclone.org/bisync/
  - éditeur: rclone
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: sections `--resync` et `--resync-mode`.

- **C26.** Il y a conflit quand un fichier est nouveau ou modifié des deux côtés depuis le dernier passage et qu'il n'est pas identique. Valeurs par défaut :
  - `--conflict-resolve none` (autres options : `newer`, `older`, `larger`, `smaller`, `path1`, `path2`) ;
  - `--conflict-loser num` (autres options : `pathname`, `delete`) ;
  - `--conflict-suffix conflict`, ce qui donne par exemple `file.txt.conflict1`.
  - source: https://rclone.org/bisync/
  - éditeur: rclone
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: sections `--conflict-resolve`, `--conflict-loser` et `--conflict-suffix`.

- **C27.** Garde-fous :
  - `--max-delete` (50 % par défaut) : au-delà, bisync abandonne sans rien modifier ;
  - `--check-access` : exige des fichiers témoins `RCLONE_TEST` ;
  - `--recover` et `--resilient` : évitent un `--resync` après certaines erreurs ;
  - verrous : par défaut ils n'expirent jamais et bloquent les passages suivants, sauf avec `--max-lock` (2 min minimum).

  La doc avertit explicitement : « Files that change during a bisync run may result in data loss. »
  - source: https://rclone.org/bisync/
  - éditeur: rclone
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: sections sur les options de sécurité et les limitations ; citation reprise telle quelle.

- **C28.** Une issue ouverte (#8922, 2025-10-25) demande que `rclone sync` ne supprime plus de fichiers sans option `--delete`. Motif : des utilisateurs venus d'autres outils s'attendent à une synchro bidirectionnelle qui préserve les conflits, alors que la commande, documentée comme destructive, fait un miroir à sens unique. C'est un piège pour les outils de sauvegarde bâtis sur `rclone sync`.
  - source: https://github.com/rclone/rclone/issues/8922
  - éditeur: rclone (suivi d'issues)
  - date_pub: 2025-10-25
  - consulté: 2026-12-06
  - confiance: basse (début du corps seulement)
  - classe: ecosystem
  - appui: résumé de l'issue dans la réponse de l'API Search (S8).

### Outils de sync pour l'émulation (S4, S8, extraits)

- **C29.** EmuDeck CloudSync télécharge son propre binaire rclone. Il transfère avec `rclone copy --update`, local → cloud pour l'upload et cloud → local pour le download, par émulateur ou pour tout le dossier. Avant un download, il compare l'empreinte `.hash` du dossier local à celle du cloud et ne copie que si elles diffèrent. Cette empreinte est le sha256 de la sortie `sha256sum` des seuls fichiers de premier niveau (`find -maxdepth 1 -type f`). Aucune invocation de `bisync` n'apparaît dans les extraits lus.
  - source: https://github.com/dragoonDorise/EmuDeck/blob/main/functions/ToolScripts/emuDeckCloudSync.sh
  - éditeur: EmuDeck
  - date_pub: 2026-09-28 (dernier commit du script) ; dépôt poussé le 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: `cloud_sync_install` (curl, puis unzip de rclone), `cloud_sync_upload` et `cloud_sync_download` (`copy --update`, `copyto` du `.hash`), `cloud_sync_save_hash` (`find -maxdepth 1`).

- **C30.** Déclencheurs EmuDeck :
  - chaque script lanceur d'émulateur (ex. `tools/launchers/retroarch.sh`) appelle `emulatorInit` avant de lancer l'émulateur ; après la sortie, il appelle `cloud_sync_uploadForced` puis supprime le drapeau `.gaming`. `cloud_sync_uploadForced` n'uploade que si un marqueur `.no_upload` existe ;
  - un service systemd utilisateur `EmuDeckCloudSync.service` exécute `tools/cloudSync/cloud_sync_watcher.sh`, avec des drapeaux `.gaming` et `.watching` (watcher pendant le jeu) ;
  - un plugin Decky est installé pour le Game Mode ;
  - un verrou `cloud.lock` bloque les syncs concurrents, avec un message d'attente.

  Le contenu du watcher et la suite d'`emulatorInit` n'ont pas été lus.
  - source: https://github.com/dragoonDorise/EmuDeck/blob/main/tools/launchers/retroarch.sh ; https://github.com/dragoonDorise/EmuDeck/blob/main/functions/ToolScripts/emuDeckCloudSync.sh ; https://github.com/dragoonDorise/EmuDeck/blob/main/functions/cloudSyncHealth.sh
  - éditeur: EmuDeck
  - date_pub: 2026-09-28 ; 2026-08-18 (cloudSyncHealth.sh)
  - consulté: 2026-12-06
  - confiance: haute (code lu) ; moyenne (rôle exact du watcher)
  - classe: pattern
  - appui: script lanceur (init, `flatpak run`, upload forcé, suppression de `.gaming`) ; `cloud_sync_createService` (ExecStart du watcher) ; texte d'installation du plugin Decky ; `cloud_sync_check_lock`.

- **C31.** EmuDeck ne détecte pas les conflits fichier par fichier. Il pose des marqueurs horodatés (`.pending_upload`, `.pending_download`, `.fail_upload`, `.fail_download`). Au lancement ou à l'upload suivant, des dialogues zenity intitulés « CloudSync conflict <émulateur> » demandent d'écraser tout le dossier côté cloud ou côté local. Le dialogue d'upload en attente conseille de ne pas fermer l'émulateur avec le bouton Steam.
  - source: https://github.com/dragoonDorise/EmuDeck/blob/main/functions/ToolScripts/emuDeckCloudSync.sh
  - éditeur: EmuDeck
  - date_pub: 2026-09-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: `cloud_sync_uploadEmu` et `cloud_sync_downloadEmu` (l.360-565) : questions zenity sur l'upload échoué, l'upload en attente et le download échoué.

- **C32.** Issues EmuDeck récentes :
  - #1676 (ouverte le 2026-09-30) : sur la branche main, CloudSync ne télécharge plus les sauvegardes avant le lancement mais continue d'uploader à la sortie. C'est une régression du pull au lancement, avec un risque de push d'une sauvegarde périmée.
  - #1656 (ouverte le 2026-08-14, fermée le 2026-08-18) : des dossiers « Eden » et « eden » se dupliquaient sur Google Drive, à cause de la casse des noms de lanceurs sous Windows.
  - source: https://github.com/dragoonDorise/EmuDeck/issues/1676 ; https://github.com/dragoonDorise/EmuDeck/issues/1656
  - éditeur: EmuDeck (suivi d'issues)
  - date_pub: 2026-09-30 ; 2026-08-14
  - consulté: 2026-12-06
  - confiance: moyenne (titres et début du corps)
  - classe: ecosystem
  - appui: titres et états des issues dans la réponse de l'API Search (S8). Le risque de push périmé est une inférence.

- **C33.** Decky Cloud Save, plugin Steam Deck, s'appuie sur rclone d'après la description de son fork SDH-GameSync. Ses issues « Suggestion: Bidirectional sync? » (#2, ouverte le 2023-01-28, fermée le 2024-09-12) et « Bi-directional syncing not working on two devices » (#75, ouverte le 2024-06-05, fermée le 2024-08-31) suggèrent un outil d'abord à sens unique, rendu bidirectionnel ensuite (inférence). L'issue #75 décrit justement le parcours cible : jouer sur le PC A, la sauvegarde part sur OneDrive, puis reprendre sur l'appareil B.
  - source: https://github.com/GedasFX/decky-cloud-save/issues/2 ; https://github.com/GedasFX/decky-cloud-save/issues/75 ; https://gh.r-mj.com/AkazaRenn/SDH-GameSync (extrait WebSearch)
  - éditeur: GedasFX (suivi d'issues) ; fork tiers
  - date_pub: 2023-01-28 ; 2024-06-05
  - consulté: 2026-12-06
  - confiance: basse
  - classe: ecosystem
  - appui: titres et débuts d'issues (S8) ; extrait de recherche sur le fork.

- **C34.** D'après les extraits de recherche :
  - Argosy, client Android de RomM, synchronise les sauvegardes dans les deux sens avec le serveur RomM ;
  - depuis la v1.7.1, un écran Save Sync résout les conflits (garder local, garder serveur, ignorer) ;
  - la v1.10.0 consulte avant le lancement l'état de sync par appareil tenu par le serveur, ce qui réduit les fausses alertes de conflit ;
  - le protocole RomM suit un cycle negotiate/execute/complete, avec un sync en fin de session et un cycle par défaut de 15 min.
  - source: https://raw.githubusercontent.com/rommapp/argosy-launcher/main/README.md ; https://newreleases.io/project/github/rommapp/argosy-launcher/release/v1.10.0 ; https://danielcopper.github.io/decky-romm-sync/architecture/save-file-sync-architecture/ (extraits WebSearch)
  - éditeur: rommapp ; tiers (decky-romm-sync)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: landscape
  - appui: synthèse de résultats de recherche ; aucune page lue.

### Points d'accroche des lanceurs (extraits)

- **C35.** ES-DE propose des « custom event scripts », à activer dans les réglages (Other Settings → Enable Custom Event Scripts). Les scripts exécutables d'un dossier dédié se déclenchent sur les événements `game-start` et `game-end`. Les arguments transmis (chemin de la ROM, nom du jeu) varient selon les sources, surtout pour `game-end`. Les accroches Steam `%command%`, Heroic, Lutris et Playnite figurent dans C20, les lanceurs EmuDeck dans C30.
  - source: https://retrodeck.readthedocs.io/en/latest/wiki_experiments/retrodeck-music-player/retrodeck-music-player/ ; https://retropie.org.uk/forum/post/291135 (extraits WebSearch)
  - éditeur: RetroDECK (docs) ; forum RetroPie
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: synthèse de résultats de recherche ; le INSTALL.md d'ES-DE n'a pas été lu.

## Tableau récapitulatif

| système | état suivi | détection de conflit | résolution | déclencheurs | claims |
|---|---|---|---|---|---|
| RetroArch Cloud Sync (master nov. 2026 ; stable v1.22.2 du 2025-11-20) | manifeste serveur + `manifest.local` (dernier sync) + manifeste du disque ; JSON path + MD5 ; pierres tombales | diff à 3 voies : modifié des deux côtés, ou présent des deux côtés sans historique avec hash différent, ou supprimé localement mais modifié côté serveur | défaut : aucune (fichier signalé, laissé hors du manifeste local). master : Keep Local / Keep Server pour tout le passage. Mode non destructif : copie dans `cloud_backups` avant écrasement ou suppression | démarrage, chargement et fermeture du contenu (mode auto ; master : après flush de la SRAM), Sync Now manuel ; aucun watcher ni minuterie repérés | C1–C10 |
| Steam Cloud | interne à Steam (non documenté) ; Auto-Cloud = racines + motifs + Root Overrides ; quotas par jeu | non documentée sur Steamworks ; FAQ (extrait) : fichiers locaux ≠ cloud au lancement | dialogue utilisateur local / cloud (extrait, basse) | avant et après chaque session ; Dynamic Cloud Sync (opt-in) : upload à la mise en veille, download à la reprise | C11–C16 |
| Ludusavi | manifeste YAML des emplacements ; dossier de backup synchronisé via rclone (méthode de comparaison non documentée) | au début d'un backup : local et cloud déjà en phase ? | aucune automatique : avertit sans toucher au cloud ; upload ou download manuel | `wrap` (restore avant, backup après) via options Steam, wrapper Heroic, préfixe Lutris, scripts ou plugin Playnite | C17–C20 |
| Syncthing | index local/global par fichier (version vectors absents de la page lue) | modifié sur deux appareils avec contenu différent | la mtime la plus ancienne perd → copie `.sync-conflict-…` propagée ; égalité → ID d'appareil ; suppression gagnante → la modif devient copie de conflit | continu : watcher (10 s), scan complet ~horaire | C21–C22 |
| rclone bisync | listings Path1/Path2 du passage précédent (taille + mtime, checksum en option) | nouveau ou modifié des deux côtés, et non identique | `--conflict-resolve none` par défaut ; perdant renommé `.conflictN` ; `--max-delete` 50 % | à la demande (CLI/cron) ; `--resync` au premier passage | C23–C28 |
| EmuDeck CloudSync | empreinte `.hash` par dossier (sha256 des fichiers de premier niveau), horodatages `.last_*`, marqueurs `.pending_*` et `.fail_*` | pas de diff par fichier ; échecs et attentes repérés par marqueurs | dialogue zenity : écraser tout le dossier, côté cloud ou côté local | lanceur : init avant lancement (pull en régression, #1676), upload forcé après sortie ; service systemd (watcher) ; plugin Decky en Game Mode | C29–C32 |
| Decky Cloud Save | rclone (extrait) | non établie | non établie (bidirectionnel ajouté ensuite, inférence) | non établis | C33 |
| Argosy / RomM | état de sync par appareil côté serveur (extraits) | détection de conflit (extraits) | écran : garder local / garder serveur / ignorer | avant lancement, fin de session, cycle de 15 min (extraits) | C34 |
| ES-DE (accroche) | — | — | — | scripts `game-start` / `game-end` | C35 |

## Pistes à suivre

- **Protocole de sync RomM.** Cycle negotiate/execute/complete et état de sync par appareil côté serveur, plus la doc d'architecture de decky-romm-sync et `romm-cli` `docs/save-sync.md`. C'est l'analogue « serveur médiateur » le plus proche de SyncSave, à lire en source primaire.
- **Doc officielle RetroArch Cloud Sync.** Le guide docs.libretro.com/guides/retroarch-cloud-sync/ est cité dans l'issue #17315. À vérifier :
  - les valeurs par défaut (`cloud_sync_destructive`, mode auto ou manuel) et la couverture des états ;
  - le calendrier de sortie des nouveautés de master : Resolve, report des sauvegardes en cours d'usage, backends Google Drive/S3/SMB/NFS. La dernière release (v1.22.2) date de plus d'un an.
- **Robustesse des accroches post-sortie.** Deux sources indépendantes (Ludusavi C20, EmuDeck C31) montrent que sur Steam Deck en Game Mode, quitter par le bouton ou l'overlay Steam tue le wrapper, donc le push post-sortie ne part pas. À vérifier : la parade courante est-elle le watcher (EmuDeck) ou le rattrapage au lancement suivant (sync au démarrage de RetroArch) ? Voir aussi la régression EmuDeck #1676.
- **EmuDeck.** Lire `tools/cloudSync/cloud_sync_watcher.sh` et la suite d'`emulatorInit`. Deux inférences à vérifier : l'empreinte `.hash` ne couvre que les fichiers de premier niveau et intègre des chemins absolus dans un ordre `find` non trié, ce qui pourrait rater des changements dans les sous-dossiers ou différer d'un appareil à l'autre. La sémantique de `rclone copy --update` est aussi à confirmer dans la doc rclone.
- **Steam.** Lire la FAQ support 68D2-35AB-09A9-7678 pour le texte exact du dialogue de conflit (dates, choix, hors ligne). Établir si Auto-Cloud ou Dynamic Cloud Sync s'appliquent aux raccourcis non-Steam, c'est-à-dire aux émulateurs ajoutés via Steam ROM Manager.
- **Syncthing.** Lire la spec BEP (version vectors) et la page « File Versioning » (Trash Can, Simple, Staggered, External).
- **Ludusavi.** Chercher dans le code quelle commande rclone décide de l'état « en phase », et si `wrap` ou `restore` téléchargent d'abord depuis le cloud. C'est indispensable au parcours « jouer sur A, reprendre sur B ».
- **Casse des chemins entre OS.** EmuDeck #1656 montre le problème ; il faut normaliser les clés de chemin. La sensibilité à la casse de `task_cloud_sync_key_cmp` chez RetroArch n'a pas été vérifiée.

## Cherché sans trouver

- **Page Steamworks Steam Cloud.** Rien sur la détection ou le dialogue de conflit, le comportement hors ligne, les quotas par défaut ou leur dépassement ; aucune date de révision.
- **Page Syncthing « syncing ».** Aucune mention des version vectors. Les modes de versioning sont seulement liés. Aucun mécanisme décrit pour un fichier réécrit pendant un transfert.
- **Issues GitHub** (recherche triée par commentaires) :
  - steam-for-linux : aucune issue pertinente sur des pertes liées aux conflits Steam Cloud, les premiers résultats étaient hors sujet ;
  - syncthing : rien de pertinent pour « sync-conflict » ; le support passe par le forum ;
  - RetroArch : « cloud sync » remonte surtout des issues hors sujet, et aucune perte de sauvegarde liée à un conflit dans les 8 premiers résultats.
- **RetroArch.**
  - Aucun watcher ni sync périodique dans les appels examinés.
  - Fonction englobante non identifiée pour le second appel automatique de v1.22.2 (`retroarch.c`, vers la l.6052) ; contexte de l'appel iOS non identifié.
  - Valeur par défaut de `cloud_sync_destructive` non trouvée.
- **Decky Cloud Save.** README officiel non trouvé par la recherche, donc déclencheurs (lancement, sortie, périodique) non établis.
- **Non cherché ou non vérifié faute de budget.** Accroches de Daijishō (Android), LaunchBox et Steam ROM Manager ; événements d'extension Playnite (`OnGameStarting` / `OnGameStopped`).
