---
dimension: d4-moteur-sync
round: 2
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 13
---
# Digest d4-moteur-sync — round 2

> **Comptage des sources.** 8 documents lus : RomM (3 pages de doc et 1 spec interne), RetroArch `config.def.h` (consulté, aucune ligne pertinente), Ludo `launcher.ts`, la politique de sync d'Argosy et la doc d'architecture de Tender. Non comptés comme documents : les métadonnées de l'API GitHub (releases, licences, arborescences, chemins renvoyés par la recherche de code) et 3 recherches web, dont seuls les extraits ont servi (constats notés « basse »).
> **Note de méthode.** Pour paginer, des copies temporaires de documents GitHub ont été écrites puis relues dans le scratchpad de session. Ce sont uniquement des contenus récupérés sur le web pendant ce round : aucun fichier du projet n'a été lu.

## Constats

- **C1.** RomM : la dernière version stable est la 5.4.1 (2026-10-22). La ligne 5.5.0 n'existe qu'en pré-versions, de la 5.5.0-alpha.1 (2026-11-11) à la 5.5.0-beta.3 (2026-12-03). Licence AGPL-3.0. Le dépôt est très actif (dernier push le 2026-12-06).
  - source: https://github.com/rommapp/romm/releases
  - éditeur: projet RomM (rommapp), via l'API GitHub
  - date_pub: 2026-12-03
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: `releases/latest` renvoie 5.4.1 du 2026-10-22 ; les 6 releases les plus récentes sont toutes `prerelease=true` (5.5.0-*) ; licence `AGPL-3.0`.

- **C2.** Le protocole de synchronisation d'appareils de RomM fonctionne par sessions :
  1. enregistrement de l'appareil (`POST /api/devices`), idempotent : rapprochement par `mac_address`, sinon par `hostname` + `platform` ;
  2. `POST /api/sync/negotiate` : l'appareil envoie son inventaire et le serveur renvoie une liste d'opérations ;
  3. transferts par `POST /api/saves` et `GET /api/saves/{id}/content`, plus l'accusé `POST /api/saves/{id}/downloaded` ;
  4. clôture par `POST /api/sync/sessions/{id}/complete`, qui peut porter le temps de jeu (sinon `POST /api/play-sessions` séparément).

  Authentification : jeton client `Authorization: Bearer rmm_...` (portées `devices.*`, `assets.*`), ou cookie de session + CSRF. Trois `sync_mode` existent : `api`, `file_transfer`, `push_pull`. Le protocole n'a pas d'endpoint « execute » : l'exécution passe par les endpoints de saves.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/developers/device-sync-protocol.md
  - éditeur: projet RomM (docs officielles, CC0)
  - date_pub: 2026-10-05
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « The device sends the saves it has and RomM returns what to do » ; tableau des endpoints et des portées.

- **C3.** Identification d'une sauvegarde dans le protocole RomM : le client fournit lui-même le `rom_id` RomM de chaque fichier de son inventaire. Le serveur apparie sur le couple (`rom_id`, `slot`). `content_hash` est le MD5 du fichier. Un `slot` nul désigne une sauvegarde d'archive : elle n'est jamais appariée et revient toujours en `upload`. Les opérations ne portent ni URL ni chemin local : c'est le client qui décide où écrire le fichier. La doc ne décrit aucun rapprochement par nom de fichier dans ce protocole, contrairement à la passerelle RetroArch (C12).
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/developers/device-sync-protocol.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-05
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « Saves are paired on (rom_id, slot). » ; `content_hash` « is an MD5 hex digest of the file ».

- **C4.** Détection et résolution chez RomM : negotiate renvoie cinq actions possibles.
  - `upload` : le serveur n'a pas cette version.
  - `download` : le serveur a plus récent, ou l'appareil détient une version supprimée côté serveur.
  - `conflict` : les deux côtés ont changé.
  - `delete` : le slot a été vidé sur le serveur ; cela empêche de ré-uploader une sauvegarde supprimée.
  - `no_op` : les hash sont identiques.

  Le serveur détecte le conflit mais ne le résout pas. La doc suggère une option sûre : garder les deux, en uploadant la copie locale comme sauvegarde d'archive (`slot` nul).
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/developers/device-sync-protocol.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-05
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « A conflict carries no resolution, so the client decides what to do. »

- **C5.** État par appareil côté serveur RomM :
  - **Baseline.** Le `content_hash` envoyé à l'upload (ou confirmé au download) est stocké comme baseline de l'appareil pour cette sauvegarde. Au negotiate suivant, le serveur sait donc si la copie de l'appareil a changé, ce qui permet une comparaison à trois points.
  - **Concurrence optimiste.** Un upload `overwrite=false` avec `device_id` sur un slot déjà occupé renvoie `409`, sauf si l'appareil a synchronisé la dernière version du slot et que rien n'a changé depuis.
  - **Download.** Il est « optimiste » par défaut : l'appareil est marqué synchronisé dès l'envoi du fichier. Avec `optimistic=false`, il faut un accusé `POST /downloaded`.
  - **Versions.** `autocleanup=true` limite le nombre de versions par slot (`autocleanup_limit`, 10 par défaut).
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/developers/device-sync-protocol.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-05
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « The server stores it as the device's baseline for the save » ; section *Upload* sur le `409`.

- **C6.** Sessions RomM :
  - Chaque negotiate ouvre une session censée couvrir un lancement. Selon la doc RomM, un appareil peut en avoir plusieurs ouvertes à la fois (deux jeux en cours, par exemple).
  - Une session jamais complétée est marquée en échec après 24 h par une tâche horaire.
  - `restore_unlisted` re-propose toutes les sauvegardes serveur à un client qui ne supprime jamais rien, par exemple un navigateur dont le stockage peut être évincé.
  - Un appareil en `sync_enabled: false` reçoit `400` au negotiate.

  ⚠ Divergence avec C19 : selon Tender, ouvrir une session annule les sessions en cours de l'appareil.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/developers/device-sync-protocol.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-05
  - consulté: 2026-12-06
  - confiance: haute (pour ce que dit la doc) ; comportement réel à confirmer, voir Pistes
  - classe: pattern
  - appui: « one device can have several open at once » ; nettoyage horaire `23 * * * *`, expiration à 24 h.

- **C7.** Périmètre de la sync RomM :
  - La spec interne du module de sync décrit les manifestes, et le push et le pull des saves **et des states** entre RomM et les appareils enregistrés.
  - Elle y rattache un sous-module RetroArch (« manifest and WebDAV path mapping »).
  - L'arborescence contient notamment `backend/endpoints/sync/retroarch.py`, `backend/handler/sync/retroarch/*`, `backend/sync_watcher.py` et `backend/tasks/sync_push_pull_task.py`.
  - La doc du protocole ne donne d'exemples que pour des saves : le traitement des states via negotiate n'est pas illustré.
  - source: https://github.com/rommapp/romm/blob/HEAD/backend/handler/sync/Sync.spec.md
  - éditeur: projet RomM (code source)
  - date_pub: 2026-11-14
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: « push and pull of saves and states between RomM and registered devices »

- **C8.** Le transport SSH push/pull de RomM est documenté comme « Coming soon », en cours de développement. La doc recommande en attendant HTTPS + jetons clients, ce qu'utilisent déjà, selon elle, Argosy, Playnite et la plupart des apps compagnons. La page date d'avril 2026 : son état actuel n'est pas établi, alors que des fichiers `ssh_handler.py` et `sync_push_pull_task.py` existent dans l'arborescence.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/developers/ssh-sync.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-04-29
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: ecosystem
  - appui: « SSH-based push/pull sync is a work in progress. »

- **C9.** Un service tiers peut servir de cible WebDAV au Cloud Sync intégré de RetroArch, sans modifier RetroArch : RomM le fait sous `/api/sync/retroarch/`, sans app compagnon. Prérequis documentés :
  - RetroArch 1.22 ou plus, compilé avec Cloud Sync et le pilote WebDAV. Les builds 1.19.x pour Windows et Android n'ont pas de menu Cloud Sync.
  - Un compte RomM avec mot de passe, car RetroArch s'authentifie en HTTP Basic. Un compte qui ne se connecte que par OIDC n'en a pas.
  - Une URL qui se termine par un slash, car RetroArch ajoute ses propres chemins à l'URL telle qu'elle est écrite.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/ecosystem/retroarch-cloud-sync.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-08
  - consulté: 2026-12-06
  - confiance: haute pour ce que fait RomM ; moyenne pour le comportement interne de RetroArch (source secondaire pour RetroArch)
  - classe: compat
  - appui: « RetroArch syncs directly into your library without a companion app » ; section *Requirements*.

- **C10.** Disposition côté serveur WebDAV :
  - RetroArch y reflète ses dossiers `saves/`, `states/`, `config/`, `thumbnails/` et `system/`. Les clés de l'exemple sont `cloud_sync_sync_saves`, `cloud_sync_sync_configs`, `cloud_sync_sync_thumbs` et `cloud_sync_sync_system` ; il n'y a pas de clé dédiée aux states.
  - RetroArch y uploade aussi un fichier `manifest.server`. RomM ignore ce manifeste et en reconstruit un depuis sa base à chaque sync : RetroArch compare ainsi toujours avec ce que RomM détient réellement.
  - Les fichiers écrits dans le dossier du contenu (`savefiles_in_content_dir`, `savestates_in_content_dir`) ne sont jamais vus par le Cloud Sync.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/ecosystem/retroarch-cloud-sync.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-08
  - consulté: 2026-12-06
  - confiance: moyenne (haute pour la partie RomM)
  - classe: pattern
  - appui: « RomM also ignores the manifest.server file RetroArch uploads » ; tableau *What syncs*.

- **C11.** Méthodes HTTP de la passerelle WebDAV :
  - Le proxy doit laisser passer OPTIONS, PROPFIND, GET, HEAD, PUT, DELETE, MKCOL, MOVE, LOCK et UNLOCK. LOCK et UNLOCK réussissent toujours, car certains clients refusent de monter un partage sans verrou.
  - Supprimer une sauvegarde dans RetroArch la supprime dans RomM : pour un `.srm`, toutes les versions `autosave` du jeu et du core.
  - En mode non destructif, RetroArch déplace le fichier supprimé dans un dossier `deleted/`. RomM traite ce déplacement comme une suppression, sinon le fichier reviendrait à la sync suivante.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/ecosystem/retroarch-cloud-sync.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-08
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: section *Reverse proxy* (liste des méthodes) ; section *Deletes*.

- **C12.** Rapprochement par nom dans la passerelle RetroArch. Règle : le nom du fichier de sauvegarde ou de state, sans extension (ni suffixe `.state`, `.stateN` ou `.state.auto`), doit être égal au nom du fichier ROM sans extension.
  - Correspondance exacte d'abord, puis insensible à la casse.
  - Seules les ROM visibles par l'utilisateur comptent. Si deux ROM de plateformes différentes portent le même nom, la plus petite ID gagne.
  - Sans correspondance, l'upload est refusé en `409` et RetroArch réessaie à la sync suivante.
  - Ne correspondent jamais : les fichiers globaux d'un core (`backup.bin` de YabaSanshiro, `default.cfg` de MAME) et les sauvegardes renommées ou traduites.
  - PSP : chaque dossier `SAVEDATA` est zippé en `PSP-<dossier>.zip` et rattaché à une ROM via une table serial → ROM (`SYNC_RETROARCH_PSP_SERIAL_MAP`) ou via le titre lu dans `PARAM.SFO`.
  - Le dossier par core (par exemple `saves/Snes9x/`) est converti en nom d'émulateur RomM.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/ecosystem/retroarch-cloud-sync.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-08
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « RomM matches it by file name » ; sections *How files match games* et *PSP saves*.

- **C13.** Versions et appareils dans la passerelle RetroArch :
  - Un `.srm` va dans le slot `autosave`, partagé avec le lecteur web et les autres apps de sync.
  - Chaque upload ajoute une version, sauf si ses octets sont identiques à la plus récente. Au plus `MAX_SAVES_PER_SLOT` versions sont gardées par core.
  - Pour les states, seul le plus récent de chaque slot numéroté est proposé.
  - Toutes les installations RetroArch d'un même utilisateur ne forment qu'un seul appareil « RetroArch », car les requêtes de RetroArch n'identifient pas l'installation.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/ecosystem/retroarch-cloud-sync.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-08
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « RetroArch's requests don't say which install they come from »

- **C14.** Défaillances connues côté RetroArch, documentées par RomM :
  1. **Lancement depuis un frontend.** Quand un frontend lance RetroArch avec un jeu déjà choisi (muOS ; ES-DE, Batocera et les launchers Android « probablement » aussi), le core peut charger la sauvegarde locale avant la fin de la sync de démarrage. Le jeu tourne alors sur l'ancienne sauvegarde, et la sync suivante uploade cette ancienne version comme la plus récente. Contournement : ouvrir RetroArch seul d'abord. Récupération : via l'historique de versions.
  2. **« Begin failed ».** RetroArch journalise parfois « Begin failed » (statut HTTP -1) en se synchronisant après Close Content.
  3. **muOS.** muOS restaure son `retroarch.cfg` par défaut à chaque lancement si l'option « retrofree » n'est pas activée.
  4. **Auto Load State.** Avec cette option, un `.state.auto` synchronisé depuis un autre appareil se charge à la place du `.srm`.
  - source: https://github.com/rommapp/docs/blob/HEAD/docs/ecosystem/retroarch-cloud-sync.md
  - éditeur: projet RomM (docs officielles)
  - date_pub: 2026-10-08
  - consulté: 2026-12-06
  - confiance: moyenne (constats de l'éditeur de RomM ; l'extension aux autres frontends est présentée comme probable)
  - classe: pattern
  - appui: « the core can load the local save before that sync finishes »

- **C15.** Statut des clients RomM (API GitHub, 2026-12-06) :
  - **Argosy** (`rommapp/argosy-launcher`, Android, GPL-3.0) : v3.3.0 stable, 2026-12-04.
  - **Grout** (`rommapp/grout`, CFW Linux, MIT) : v5.4.1.0 stable, 2026-10-28.
  - **Ludo** (`rommapp/ludo`, plugin Decky pour Steam Deck + desktop, licence non identifiée par GitHub) : v1.0.0-beta.37, pré-version du 2026-11-30.
  - **Tender** (`danielcopper/romm-tender`, GPL-3.0) : tender-v0.33.1 stable, 2026-11-17. C'est l'ancien « decky-romm-sync » : l'API GitHub redirige `danielcopper/decky-romm-sync` vers `danielcopper/romm-tender`.
  - **romm-cli** : seul `patricksmill/romm-cli` (MIT, 5 étoiles, mis à jour le 2026-11-16) a été trouvé ; son identité avec le romm-cli du round 1 n'est pas confirmée.
  - source: https://github.com/rommapp ; https://github.com/danielcopper/romm-tender
  - éditeur: GitHub (métadonnées API)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute (romm-cli : basse)
  - classe: ecosystem
  - appui: `gh api repos/danielcopper/decky-romm-sync` renvoie `full_name` = `danielcopper/romm-tender` ; releases listées avec `prerelease` vrai ou faux.

- **C16.** Tender synchronise RetroDECK ↔ RomM sur Steam Deck : upload après la session de jeu, download avant le lancement.
  - Le pré-lancement n'utilise pas les notifications de cycle de vie des apps. Un « launch watcher » écoute `SteamClient.Apps.RegisterForGameActionStart` (action `"LaunchApp"`).
  - Il annule le démarrage avant toute requête au backend, synchronise, puis relance : une porte de lancement unique (ADR-0015).
  - Un appel au backend n'a pas de timeout et peut attendre indéfiniment un backend absent. Le watcher borne donc ses appels et affiche « Tender isn't responding ».
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « Pre-launch sync is not triggered via RegisterForAppLifetimeNotifications » ; section *Pre-launch sync*.

- **C17.** Tender, sortie de jeu :
  1. `SteamClient.GameSessions.RegisterForAppLifetimeNotifications` émet `bRunning: false` pour **toute** app suivie par Steam. Tender ne finalise que si l'app qui s'arrête est celle qui a ouvert la session : aucune sync post-exit ne tourne contre un jeu qui tient encore son fichier ouvert.
  2. Un appel unique `finalizeGameSession` enchaîne ensuite temps de jeu, sync post-exit et rafraîchissement.
  3. Si le contexte JS de Steam est reconstruit en cours de partie, la session est « adoptée » pour que la sync post-exit ne soit pas sautée.

  Bornes : `recordSessionStart` attend au plus 5 s ; `finalizeGameSession` bloque la chaîne au plus 15 s, et une réponse tardive est quand même appliquée. Pas de sync post-exit pendant l'installation d'une mise à jour ou une migration RetroDECK ; un toast l'indique.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « The notification arrives for every app Steam tracks » ; section *Post-exit sync*.

- **C18.** Ludo (plugin Decky officiel RomM) utilise aussi `GameSessions.RegisterForAppLifetimeNotifications` pour détecter l'arrêt de sa session d'émulateur.
  - Il ignore les événements où `bRunning` est vrai.
  - L'identifiant peut arriver sous la forme d'un gameID 64 bits dont le mot de poids fort est l'appid 32 bits : le code vérifie les deux formes.
  - Dans l'extrait lu, l'arrêt sert à rendre le focus et à revenir à la bibliothèque ; le déclenchement de la sync n'y figure pas. Une surveillance de disparition de fenêtre (« window-gone watch ») sert de voie parallèle.
  - Mesure faite sur l'appareil : Steam n'émet aucun événement de focus pendant environ 5,5 s après la sortie d'une app.

  ⇒ Le client Steam expose bien des événements de démarrage et d'arrêt aux plugins Decky, via l'objet JS `SteamClient`. Aucune documentation officielle de Valve n'a été consultée.
  - source: https://github.com/rommapp/ludo/blob/HEAD/decky_plugin/src/host/launcher.ts
  - éditeur: projet RomM (code de Ludo)
  - date_pub: 2026-11-27
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « only care about stop events » ; « NO focus events for ~5.5s after an app exits »

- **C19.** Tender décide côté client (ADR-0017) :
  - Le negotiate de RomM ne sert que de « transport », pour sérialiser les syncs par appareil. Selon Tender, ouvrir une session annule les sessions en cours de l'appareil. Les opérations renvoyées par le serveur sont ignorées.
  - Un noyau unique, `compute_sync_action`, décide upload, download, conflict ou no_op à partir de deux entrées :
    - côté serveur, `GET /api/saves`, dont chaque sauvegarde porte un tableau `device_syncs` (`device_id`, `is_current`, `last_synced_at`) ;
    - côté local, l'état de chaque fichier : `last_sync_hash` (baseline locale) et `last_sync_server_hash` (hash serveur au dernier point de sync).
  - Si l'appareil n'a pas d'historique, le noyau compare directement le hash local au hash serveur.
  - Tender exige RomM 5.4.1 ou plus et appelle negotiate et complete : le protocole est donc disponible dans une version stable. Cela corrige le round 1, qui le situait en pré-version 4.9.x.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute pour Tender ; la divergence avec C6 n'est pas résolue
  - classe: pattern
  - appui: « the sync transport, not the sync brain » ; « opening cancels this device's prior sessions »

- **C20.** Tender, hash :
  - MD5 simple pour un fichier unique.
  - Pour une sauvegarde multi-fichiers zippée : MD5 « combiné par entrée » (lignes `nom:md5(entrée)` triées, jointes par `\n`, puis passées au MD5), reproduit à l'octet près pour converger avec RomM.
  - Ce schéma zip est un comportement interne non documenté de RomM, à re-vérifier à chaque montée de version du serveur. Une dérive produirait de faux conflits, jamais de perte de données.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: moyenne (constat d'un client tiers sur le serveur)
  - classe: pattern
  - appui: « RomM's zip scheme is undocumented internal behavior »

- **C21.** Tender, règles de sûreté :
  - **Pas de décision par date.** La date de modification est jugée non fiable : une ambiguïté devient un conflit soumis à l'utilisateur, jamais un download silencieux.
  - **Garde contre la corruption.** Un fichier local de 0 octet, ou rétréci de façon implausible, ne part pas en upload : il devient un conflit (#1062).
  - **Uploads.** Les uploads automatiques passent en `overwrite=false`, avec le `409` comme filet ; `overwrite=true` est réservé au « Keep Local » choisi explicitement.
  - **Downloads.** Le fichier est écrit dans `<save>.tmp` et ne remplace le fichier local qu'une fois complet, après mise de côté de l'ancien en `.romm-backup`.
  - **Slot non confirmé.** Une ROM dont le slot n'est pas confirmé ne se synchronise jamais automatiquement ; un assistant de configuration de slot gère le premier usage.
  - **Verrou.** Un verrou asyncio par ROM.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « mtime is unreliable (filesystem touches, migrations, clock skew) »

- **C22.** Tender, interface de conflit. Le modal `SyncConflictModal` montre côte à côte la sauvegarde locale et la sauvegarde serveur, avec taille et horodatage. Trois actions :
  - **Keep Local** : uploade la copie locale comme nouvelle version serveur ; l'ancienne est conservée.
  - **Use Server** : télécharge la version serveur ; l'ancien fichier local part en `.romm-backup`.
  - **Cancel** : aucun changement ; le conflit réapparaît à la sync suivante.

  Après une sortie de jeu, un conflit ne produit qu'un toast ; le modal s'ouvre au pré-lancement suivant. Il n'y a pas d'état « reporté » persistant : si un autre appareil pousse entre-temps, le conflit peut disparaître de lui-même.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « The modal is not opened post-exit » ; sections *The modal* et *Why no defer state*.

- **C23.** Tender, identité d'appareil : `/etc/machine-id` est envoyé à RomM comme `hostname`. Raison : deux Steam Deck d'origine rapportent tous deux le nom d'hôte `steamdeck`, et la déduplication `hostname` + `platform` les fusionnerait en un seul appareil. Si le machine-id est illisible, le champ est omis.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « two stock Steam Decks both report steamdeck »

- **C24.** Tender, périmètre des fichiers :
  - Les fichiers à synchroniser pour un jeu dépendent de l'émulateur qui l'ouvre. Ils sont résolus à chaud par le résolveur « emu-atlas », intégré au code de Tender.
  - L'ancienne table d'extensions par système, issue d'un audit « sur table », était fausse dans les deux sens : elle cherchait un `.nvr` Amiga qu'aucun core n'écrit, et ignorait le `<stem>.0.srm` de la 3DO. Ces échecs étaient invisibles.
  - Chaque ROM est classée dans l'un de sept états de sauvegarde ; la sync ne tourne que dans le premier.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pattern
  - appui: « it was wrong in both directions » ; section *Overview*.

- **C25.** Comportements de l'API RomM relevés par Tender (titres de section lus, corps non lus) :
  - `is_current` est calculé, pas stocké.
  - `GET /api/saves` n'écrit aucune ligne de sync.
  - POST et PUT mettent tous deux à jour la ligne de sync de l'appareil appelant.
  - Tender n'accuse un download qu'une fois le fichier placé.
  - Un POST avec `slot=default` ajoute un horodatage au nom (`Game [2026-03-24_15-18-50].srm`). Même nom + même slot = mise à jour de l'entrée existante.
  - `autocleanup` vaut `false` par défaut.
  - source: https://github.com/danielcopper/romm-tender/blob/HEAD/docs/architecture/save-file-sync-architecture.md
  - éditeur: projet Tender (danielcopper)
  - date_pub: 2026-12-04
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pattern
  - appui: titres « `is_current` is computed, not stored » et « `GET /api/saves` writes no sync row » ; tableau *RomM Save API*.

- **C26.** Argosy (Android), d'après sa politique de revue du code de sync :
  - **Déclencheurs.** Sync au pré-lancement et en fin de session ; les lancements de « variantes » les sautent.
  - **Conflits.** `planReconcile` et `ConflictResolutionService` doivent traiter chaque action et chaque résolution, sans retomber silencieusement sur `NO_OP`.
  - **Disque.** La sync ne supprime jamais de contenu sur disque par effet de bord.
  - **Saves et states.** Ils passent par des pipelines séparés ; la sync des states n'attend jamais une save en échec.
  - **Chemins.** Les niveaux de chemin découverts (id0/id1 de la 3DS, utilisateur et profil Switch, XUID Xbox 360) sont énumérés, jamais construits. Un chemin de sauvegarde n'est enregistré que pour un émulateur dont la disposition a été lue dans son code source.
  - **Archives.** Changer de format d'archive ne doit pas rendre orphelines les sauvegardes déjà sur le serveur.
  - Le projet qualifie cette zone de « fragile » : la lecture du code ne suffit jamais à prouver qu'elle est correcte.
  - source: https://github.com/rommapp/argosy-launcher/blob/HEAD/.takt/facets/policies/argosy-sync-saves.md
  - éditeur: projet Argosy (rommapp)
  - date_pub: 2026-10-28
  - consulté: 2026-12-06
  - confiance: moyenne (politique de revue : preuve indirecte du comportement)
  - classe: pattern
  - appui: « Variant launches still skip pre-launch and session-end sync. » ; « Sync never deletes content on disk as a side effect. »

- **C27.** Grout (CFW Linux) : le dépôt contient une table de répertoires de sauvegarde par firmware, `cfw/<cfw>/data/save_directories.json`, pour allium, batocera, knulli, koriki, leaf, minui, muos, nextui, onion et spruce. Il contient aussi des modules `cache/save_sync.go` et `cache/background_sync.go`. Seuls les noms de fichiers ont été vus : contenu et déclencheurs non lus.
  - source: https://github.com/rommapp/grout
  - éditeur: projet Grout (rommapp), arborescence via l'API GitHub
  - date_pub: 2026-12-04 (dernier push)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: chemins `cfw/muos/data/save_directories.json` et `cache/background_sync.go` dans l'arborescence.

- **C28.** Conflits Steam Cloud (extraits de recherche seulement, FAQ non lue) :
  - La fenêtre de conflit s'ouvre au lancement quand les fichiers locaux diffèrent de ceux du cloud.
  - Steam ne tranche pas : l'utilisateur choisit. La FAQ conseille en général de garder les fichiers modifiés le plus récemment.
  - Jouer hors ligne retarde la sync et rend un conflit très probable.
  - Le support ne récupère pas les sauvegardes perdues.
  - source: https://help.steampowered.com/en/faqs/view/68D2-35AB-09A9-7678
  - éditeur: Valve (Steam Support)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: paraphrase de l'extrait de recherche (fenêtre de conflit au lancement ; garder le plus récent ; le mode hors ligne crée des conflits).

- **C29.** Steam Cloud et raccourcis non-Steam (extraits seulement) : des réponses de forum et un article secondaire indiquent que Steam Cloud ne s'applique pas à un jeu ajouté comme raccourci non-Steam. Raisons données : la configuration Cloud est définie par app Steam, et il faut posséder le jeu sur Steam. Des outils tiers disent combler ce manque : une fiche du Steam Store, « Universal Steam Cloudsave Manager » (app 4217870), et CloudRedirect.
  - source: https://steamcommunity.com/discussions/forum/1/4334229587331299080 ; https://store.steampowered.com/app/4217870
  - éditeur: forum Steam Community (utilisateurs) ; fiche Steam Store
  - date_pub: 2024-05-15 (forum) ; inconnue (fiche)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: paraphrase des extraits (la possession sur Steam conditionne Cloud ; un raccourci non-Steam n'a pas de configuration Cloud).

- **C30.** ES-DE (extrait seulement) : un fil du forum RetroPie renvoie à la section « custom event scripts » de l'INSTALL.md d'ES-DE, où l'événement `game-end` recevrait les arguments de la ROM. La doc primaire n'a pas été lue.
  - source: https://retropie.org.uk/forum/post/291171
  - éditeur: forum RetroPie (utilisateur)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: paraphrase de l'extrait : la section « custom event scripts » d'ES-DE passe à `game-end` les arguments de la ROM.

## Tableau récapitulatif

| système | identification de la sauvegarde | état suivi | détection / résolution de conflit | déclencheurs | statut | claims |
|---|---|---|---|---|---|---|
| RomM, protocole de sync d'appareils (serveur) | `rom_id` fourni par le client + `slot` ; MD5 du fichier ; slot nul = archive | baseline `content_hash` par appareil et par sauvegarde ; sessions de sync (échec après 24 h) ; N versions par slot | le serveur détecte (`conflict` = deux côtés modifiés) sans résoudre ; `409` sur upload `overwrite=false` ; `delete` empêche la résurrection d'une sauvegarde supprimée | à l'initiative du client (1 negotiate ≈ 1 lancement) ; push/pull SSH « coming soon » | 5.4.1 stable (2026-10-22) ; 5.5.0-beta.3 ; AGPL-3.0 | C1–C8 |
| RomM, passerelle WebDAV pour RetroArch | nom du fichier = nom de la ROM sans extension (exact, puis sans casse) ; dossier de core → émulateur ; PSP par serial ou PARAM.SFO | `manifest.server` de RetroArch ignoré, reconstruit depuis la base ; toutes les installations = 1 appareil | côté RomM : chaque upload = nouvelle version `autosave`, `409` si aucune ROM ; côté RetroArch : comparaison à trois points (round 1) | ceux de RetroArch (démarrage, Close Content) ; course au chargement si un frontend lance le jeu | doc du 2026-10-08 ; RetroArch ≥ 1.22 | C9–C14 |
| Tender (Steam Deck, ex-decky-romm-sync) | ROM de la bibliothèque RomM ; fichiers résolus par émulateur (emu-atlas) ; MD5, ou MD5 combiné pour un zip | local : `last_sync_hash` + `last_sync_server_hash` par fichier ; serveur : `device_syncs` / `is_current` | noyau côté client, jamais de décision par date ; modal Keep Local / Use Server / Cancel ; après la sortie, simple toast puis modal au lancement suivant | pré-lancement (`RegisterForGameActionStart`, annuler puis relancer) ; post-exit (`RegisterForAppLifetimeNotifications`, `bRunning:false`) ; « Sync All » manuel | tender-v0.33.1 stable (2026-11-17) ; GPL-3.0 | C15–C17, C19–C25 |
| Ludo (rommapp, Decky + desktop) | non lu | non lu | non lu | arrêt détecté via `RegisterForAppLifetimeNotifications` + surveillance de fenêtre (lien avec la sync non vu) | v1.0.0-beta.37 (pré-version) | C15, C18 |
| Argosy (Android) | registre de chemins par plateforme et émulateur (dispositions lues dans le code des émulateurs) ; archives par plateforme | non lu | `planReconcile` + `ConflictResolutionService` ; écran keep local / keep server / skip vu au round 1, non re-vérifié | pré-lancement + fin de session | v3.3.0 stable (2026-12-04) ; GPL-3.0 | C15, C26 |
| Grout (CFW Linux) | table `save_directories.json` par CFW (noms de fichiers seulement) | non lu | non lu | `background_sync.go` (nom seul) | v5.4.1.0 stable (2026-10-28) ; MIT | C15, C27 |
| Steam Cloud | chemins par app Steam ; ne couvre pas les raccourcis non-Steam (extraits) | — | fenêtre au lancement, l'utilisateur choisit (extraits) | avant et après la session (round 1) | — | C28, C29 |

## Pistes à suivre

- **Sessions RomM : divergence à trancher.** La doc RomM dit qu'un appareil peut avoir plusieurs sessions ouvertes (C6) ; Tender dit que chaque negotiate annule les précédentes (C19). Lire `backend/endpoints/sync/__init__.py` et `backend/handler/database/sync_sessions_handler.py` au tag 5.4.1 et sur master.
- **Modèle de serveur WebDAV compatible RetroArch.** Lire `backend/endpoints/sync/retroarch.py` et `backend/handler/sync/retroarch/sync_handler.py` (RomM) : profondeur PROPFIND, ETag et dates, manifeste synthétisé, MOVE vers `deleted/`. C'est un modèle direct pour un endpoint WebDAV tiers que RetroArch utiliserait sans modification.
- **Défauts de RetroArch.** Lire `configuration.c` et `network/cloud_sync/webdav.c` : valeur par défaut de `cloud_sync_destructive`, sync des states par défaut ou non, existence d'un mode manuel ou automatique, Basic contre Digest. Les défauts ne sont pas dans `config.def.h`.
- **Tender, suite.** Lire les sections « Pre-launch sync » (étape 8, hors ligne), « Surviving a JS-context rebuild mid-session » et « Session scoping » ; le fichier `frontend/src/bigpicture/StrandedPanelCard.tsx`, qui touche aux notifications de cycle de vie et semble gérer les sessions dont la sync post-exit n'a pas eu lieu (non vérifié) ; les ADR 0015 à 0018.
- **Sortie par le bouton Steam.** Vérifier que la notification `bRunning:false` est bien émise quand on quitte un jeu par le bouton Steam en mode Jeu. C'est le scénario où les scripts d'enveloppe sont tués (round 1). Probable, puisque le hook vit dans le client Steam, mais aucune source ne l'affirme.
- **Argosy.** Lire `ConflictResolutionService`, `SessionSaveFinalizer`, `ExternalSessionStart` et `docs/save-id-to-path.md` pour re-vérifier l'écran keep local / keep server / skip et les déclencheurs côté Android, notamment quand l'émulateur est lancé hors d'Argosy.
- **Grout.** Lire `cache/save_sync.go`, `cache/background_sync.go` et un `save_directories.json` : déclencheurs (périodique ? au lancement ?) et table par CFW.
- **Steam.** Lire la FAQ Steam Cloud (68D2-35AB-09A9-7678) et la doc Steamworks (`partner.steamgames.com/doc/features/cloud`) pour confirmer C28 et C29.
- **Paysage (autre dimension).** « Universal Steam Cloudsave Manager » (Steam Store, app 4217870) et CloudRedirect disent synchroniser les jeux non-Steam : concurrents ou références à examiner.
- **Frontends et outils (Q5).** Lire l'INSTALL.md d'ES-DE (GitLab, section custom event scripts `game-start` / `game-end`), les événements Playnite (OnGameStarting / OnGameStopped) et le `cloud_sync_watcher.sh` d'EmuDeck : aucun n'a été lu.
- **romm-cli.** Identifier le bon dépôt (`patricksmill/romm-cli` ? `chaun14/romm-client` ?) et lire `docs/save-sync.md`.

## Cherché sans trouver

- **Défauts du Cloud Sync dans `config.def.h`** (dernier commit le 2026-12-06) : aucune ligne `cloud_sync`. La valeur par défaut de `cloud_sync_destructive`, la sync des states par défaut et le mode automatique ou manuel ne sont pas établis ce round.
- **Endpoint « execute » de RomM** (mentionné au round 1) : absent de la doc du protocole, qui ne connaît que negotiate et complete, plus les endpoints de saves.
- **Récupération quand le hook de sortie est tué** : aucune section de la doc d'architecture de Tender ne contient « stranded » ni « killed ». Seul un nom de fichier frontend (`StrandedPanelCard.tsx`) est apparu dans la recherche de code.
- **Argosy et Grout via `gh search repos`** (« argosy romm », « grout romm ») : 0 résultat. Les deux dépôts ont été trouvés en listant l'organisation rommapp.
- **Documentation officielle Valve des API JS de `SteamClient`** (`GameSessions.RegisterForAppLifetimeNotifications`, `Apps.RegisterForGameActionStart`) : non cherchée ni consultée. Leur usage n'est établi que par le code et la doc de projets tiers.
- **Doc primaire d'ES-DE** : la recherche web n'a renvoyé presque que du bruit, plus un fil du forum RetroPie.
- **État réel du push/pull SSH de RomM** : la doc dit toujours « Coming soon » (2026-04-29), mais l'arborescence contient `ssh_handler.py` et `sync_push_pull_task.py`. L'état réel n'est pas établi.
