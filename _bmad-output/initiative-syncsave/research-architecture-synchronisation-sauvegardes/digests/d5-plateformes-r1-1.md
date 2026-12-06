---
dimension: d5-plateformes
round: 1
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 19
---
# Digest d5-plateformes — round 1

Note de méthode : 8 sources lues en entier avec WebFetch (pages Android 11 stockage, politique Play, forum Syncthing, délais des FGS, doc Flatpak, FAQ Steamworks Steam Deck, wiki ROCKNIX, doc libretro). Les constats marqués « extraits de recherche » reposent seulement sur des extraits ou synthèses du moteur de recherche, qui est un agrégateur. Leurs URL d'origine sont citées mais n'ont pas été lues. Ils sont donc cotés basse, ou moyenne s'ils sont corroborés par une source lue. Une tentative de lecture de la FAQ Valve sur help.steampowered.com a échoué : la page n'a renvoyé que la navigation, sans contenu.

## Constats

### A. Android

- **C1.** Depuis Android 11, une application ne peut plus accéder aux fichiers du répertoire propre d'une autre application sur le stockage externe (`Android/data/<package>`). Une application qui cible Android 11 ne peut pas non plus lire le répertoire de données interne d'une autre application, même si cette dernière l'a rendu lisible par tous.
  - source: https://developer.android.com/about/versions/11/privacy/storage
  - éditeur: Google — Android Developers
  - date_pub: inconnue (page « Storage updates in Android 11 », contenu d'origine 2020, aucune date de mise à jour visible)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « On Android 11, apps can no longer access files in *any* other app's dedicated, app-specific directory within external storage. »

- **C2.** Pour les applications qui ciblent Android 11 ou plus, le Storage Access Framework (SAF) ne permet plus de choisir `Android/data/` ni `Android/obb/` (ni leurs sous-dossiers), que ce soit avec `ACTION_OPEN_DOCUMENT_TREE` ou avec `ACTION_OPEN_DOCUMENT`. `ACTION_OPEN_DOCUMENT_TREE` refuse aussi la racine du stockage interne, la racine des cartes SD « fiables » et le dossier `Download`. Le SAF ne permet donc pas d'atteindre les sauvegardes rangées dans `Android/data/<émulateur>`.
  - source: https://developer.android.com/about/versions/11/privacy/storage
  - éditeur: Google — Android Developers
  - date_pub: inconnue (même page que C1)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: section « Document access restrictions » : « You can no longer use the ACTION_OPEN_DOCUMENT_TREE or the ACTION_OPEN_DOCUMENT intent action » … « The Android/data/ directory and all subdirectories ».

- **C3.** Sous Android 11 et plus, `READ_EXTERNAL_STORAGE` ne donne qu'un accès en lecture. Pour lire et écrire tous les fichiers du stockage partagé, il faut l'accès spécial « All files access » (`MANAGE_EXTERNAL_STORAGE`). La page prévient que déclarer cet accès peut empêcher de publier ou de mettre à jour l'application sur Google Play.
  - source: https://developer.android.com/about/versions/11/privacy/storage
  - éditeur: Google — Android Developers
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « To read **and write** to all files in shared storage using this app, you need to have the all files access permission. »

- **C4.** Même avec `MANAGE_EXTERNAL_STORAGE`, une application ne peut pas accéder aux répertoires propres des autres applications, car ce sont des sous-dossiers de `Android/data/`. Cette note du guide officiel « Manage all files » n'a été vue qu'en extrait de recherche. Elle est cohérente avec C1, dont la règle ne prévoit aucune exception.
  - source: https://developer.android.com/training/data-storage/manage-all-files
  - éditeur: Google — Android Developers
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: moyenne (extrait de recherche d'une page officielle non lue en entier, corroboré par C1, qui a été lu)
  - classe: compat
  - appui: extrait : « still cannot access the app-specific directories that belong to other apps ».
- **C5.** La politique Google Play réserve `MANAGE_EXTERNAL_STORAGE` à une liste d'usages, tous « soumis à l'examen et à l'approbation » de Google :
  - gestion de fichiers ;
  - sauvegarde et restauration, si l'application doit accéder automatiquement à plusieurs répertoires hors de son propre stockage ;
  - antivirus ;
  - gestion de documents ;
  - recherche sur l'appareil ;
  - chiffrement ou verrouillage de fichiers ;
  - migration vers un nouvel appareil.

  La « synchronisation » ne figure pas dans la liste. Deux usages sont refusés : l'accès aux fichiers multimédias et la sélection manuelle de fichiers un par un. Pour demander la permission, il faut remplir le formulaire de déclaration des permissions dans la Play Console et mettre la fonction principale en avant dans la fiche de l'application. Sinon, l'application peut être retirée. Une exception temporaire reste possible si l'on justifie pourquoi le SAF et MediaStore ne suffisent pas.
  - source: https://support.google.com/googleplay/android-developer/answer/10467955
  - éditeur: Google — Aide Play Console (politique développeur)
  - date_pub: inconnue (aucune date, pied de page « ©2026 Google »)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: policy
  - appui: « The app must need to automatically access multiple directories outside its app-specific storage for backup and restore. »

- **C6.** L'application Android officielle de Syncthing a été abandonnée. Le mainteneur imsodin (Simon) l'a annoncé le 2024-10-20 sur le forum Syncthing. La dernière version devait sortir avec la version de Syncthing de décembre 2024, sur GitHub et F-Droid. La raison donnée combine deux facteurs : la publication sur Google Play devenue très difficile, et l'absence de maintenance active. Le message ne cite aucune permission et ne donne aucun détail sur un refus lors de l'examen Play.
  - source: https://forum.syncthing.net/t/discontinuing-syncthing-android/23002
  - éditeur: Syncthing (forum officiel du projet)
  - date_pub: 2024-10-20
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: « a combination of Google making Play publishing something between hard and impossible and no active maintenance »

- **C7.** Selon un extrait de recherche, le dépôt GitHub syncthing/syncthing-android a été archivé le 2024-12-03. Sur le forum Joplin, un utilisateur, sans caractère officiel, attribue le retrait de Play au besoin de la permission « all files access ». Dans le fil Syncthing, un membre recommande le fork de Catfriend1 (« Syncthing-Fork ») comme alternative directe. La situation actuelle de Syncthing-Fork sur Google Play n'a pas été établie.
  - source: https://github.com/syncthing/syncthing-android ; https://discourse.joplinapp.org/t/syncthing-android-discontinued/41516 ; https://forum.syncthing.net/t/discontinuing-syncthing-android/23002
  - éditeur: GitHub / forum Joplin / forum Syncthing
  - date_pub: 2024-12-03 (archivage, selon l'extrait) ; 2024-10 environ (fil Joplin)
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche et témoignage d'utilisateur ; seule la mention du fork de Catfriend1 vient d'une source lue)
  - classe: ecosystem
  - appui: extrait : dépôt « archived by the owner on Dec 3, 2024 » ; fil Syncthing : fork de Catfriend1 présenté comme « direct alternative ».
- **C8.** Pour les applications qui ciblent Android 15 ou plus, les services au premier plan (foreground services, FGS) de type `dataSync` ou `mediaProcessing` ne peuvent tourner que 6 heures cumulées par période de 24 heures quand l'application est en arrière-plan.
  - À l'expiration, le système appelle `Service.onTimeout(int,int)`. Le service doit alors appeler `stopSelf()` en quelques secondes, sinon le système lève une `RemoteServiceException`.
  - Ce quota de 6 heures est commun à tous les services `dataSync` de l'application. Il repart à zéro quand l'utilisateur ramène l'application au premier plan.
  - Une fois le quota épuisé, démarrer un nouveau service `dataSync` lève une `ForegroundServiceStartNotAllowedException`.
  - Google recommande de ne lancer ces services qu'après une action directe de l'utilisateur, ou d'utiliser WorkManager ou les autres API de transfert de données.
  - source: https://developer.android.com/develop/background-work/services/fgs/timeout
  - éditeur: Google — Android Developers
  - date_pub: inconnue (comportement introduit avec Android 15)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « The system permits dataSync and mediaProcessing foreground services to run for a total of 6 hours in a 24-hour period »

- **C9.** Shizuku permet à une application d'appeler des fonctions avec les droits du shell ADB, ce qui donne accès à `Android/data` et `Android/obb`.
  - Mise en place : il faut activer le débogage (USB ou sans fil) dans les options pour développeurs, puis associer Shizuku à ADB. Sans root, il faut le relancer après chaque redémarrage.
  - Utilisateurs connus : les gestionnaires de fichiers X-plore et ZArchiver, et l'outil UnscopeMyData (sur F-Droid), qui copie des dossiers protégés de `Android/data` vers un dossier public.
  - Fragilité : selon des utilisateurs, un contournement a été bloqué dans Android 13. Un ticket Shizuku décrit des gestionnaires de fichiers qui n'atteignent plus `Android/data` sous Android 16, même avec Shizuku actif.
  - source: https://www.lonelycatgames.com/docs/xplore/shizuku ; https://f-droid.org/packages/com.kepat.unscopemydata/ ; https://github.com/RikkaApps/Shizuku/issues/1576 ; https://forum.syncthing.net/t/feature-request-ability-to-access-android-data-from-android-syncing-could-shisuku-be-the-way/25814
  - éditeur: Lonely Cat Games (X-plore) / F-Droid / RikkaApps (GitHub) / forum Syncthing
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche seulement ; sources tierces et tickets non lus)
  - classe: compat
  - appui: extraits : « Shizuku must be reconnected after each reboot » ; « X-plore uses Shizuku to access /Android/data and obb folders ».

### B. SteamOS / Steam Deck

- **C10.** D'après la FAQ Steam Deck de Valve pour les développeurs, le système de fichiers de SteamOS est immuable par défaut et se met à jour par image complète. Valve recommande d'installer les applications supplémentaires avec Flatpak. Ce qui est installé autrement (par exemple avec pacman) peut être effacé à la mise à jour suivante. Valve déconseille de désactiver le mode lecture seule. Ce contenu est ancien : il date de la conférence du 2021-11-12, avant la sortie de la console (noyau 5.13).
  - source: https://partner.steamgames.com/doc/steamdeck/faq
  - éditeur: Valve — documentation Steamworks
  - date_pub: 2021-11 (contenu ; la page est toujours en ligne)
  - consulté: 2026-12-06
  - confiance: moyenne (source officielle mais ancienne)
  - classe: compat
  - appui: « anything installed outside of flatpak (via pacman for instance) may be wiped with the next SteamOS update »

- **C11.** Sur les forums Steam, des utilisateurs rapportent que les mises à jour par image annulent les modifications du système hors de `/home`, alors que les données utilisateur et les Flatpak sont conservés. Aucune source Valve lue pendant ce tour ne le confirme explicitement pour `/home`.
  - source: https://steamcommunity.com/app/1675200/discussions/0/4695658272798077070/ ; https://steamcommunity.com/app/1675200/discussions/0/3181237058689666854/
  - éditeur: Communauté Steam (forums utilisateurs)
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: titre d'un fil : « System update destoryed everything that is not in /home » ; extrait : les mises à jour « replace the immutable system while leaving the persistent user data ».

- **C12.** Valve indique que le Steam Deck se déconnecte du Wi-Fi pendant la mise en veille, et conseille de sauvegarder les fichiers de sauvegarde avant la veille. En 2021, Valve disait prévoir des API pour cela ; la page n'indique pas qu'elles aient été livrées. Elle ne dit rien de l'état des processus au réveil.
  - source: https://partner.steamgames.com/doc/steamdeck/faq
  - éditeur: Valve — documentation Steamworks
  - date_pub: 2021-11
  - consulté: 2026-12-06
  - confiance: moyenne (source officielle mais ancienne)
  - classe: compat
  - appui: « Steam Deck will disconnect from Wi-Fi while suspended, so we recommend that you back up your save files before suspending »

- **C13.** Pour utiliser une application hors Steam, on l'installe puis on l'ajoute à la bibliothèque Steam depuis le mode Bureau. Elle apparaît alors comme sur un PC. Les applications externes s'installent avec Flatpak ou autrement, sans passer en mode développeur. La page ne traite pas des processus en arrière-plan dans le mode Jeu (Game Mode).
  - source: https://partner.steamgames.com/doc/steamdeck/faq
  - éditeur: Valve — documentation Steamworks
  - date_pub: 2021-11
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: « add it to Steam from desktop mode and it'll show up just like it would on any PC »
- **C14.** Dans Flatpak, la permission `home` exclut `~/.var/app` : une application ne voit que son propre dossier `~/.var/app/$FLATPAK_ID`. Selon la page, l'accès à ces répertoires doit être demandé explicitement avec `--filesystem`, car les permissions `home`, `host`, `host-os` et `host-etc` ne le donnent pas. La documentation demande de limiter au maximum l'accès permanent au système de fichiers, et de préférer les portails et le mode lecture seule (`:ro`). Elle signale aussi que Flathub impose ses propres règles sur les permissions autorisées.
  - source: https://docs.flatpak.org/en/latest/sandbox-permissions.html
  - éditeur: Projet Flatpak — documentation officielle
  - date_pub: inconnue (la page cite des fonctions de Flatpak 1.17.0, elle est donc récente)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: « The app can access only its own directory in ~/.var/app/$FLATPAK_ID » ; ligne `home` : « Except ~/.var/app ».

- **C15.** Dans Decky Loader, le fichier de description du plugin (`plugin.json`) accepte une option `root`. Avec cette option, la partie serveur du plugin, écrite en Python, tourne en root ; sans elle, elle tourne avec un compte utilisateur normal. Decky lui-même tourne comme service systemd root. L'équipe dit relire tous les plugins et leurs mises à jour publiés dans le Plugin Store officiel. Deux points n'ont pas été vérifiés pendant ce tour : l'interface en TypeScript/React et l'accès aux événements de lancement et d'arrêt des jeux.
  - source: https://wiki.deckbrew.xyz/plugin-dev/getting-started ; https://newreleases.io/project/github/SteamDeckHomebrew/decky-loader/release/v1.2.0 ; https://danielcopper.github.io/decky-romm-sync/architecture/backend-architecture/
  - éditeur: SteamDeckHomebrew (wiki Decky) / notes de version v1.2.0 / documentation d'un plugin tiers (decky-romm-sync)
  - date_pub: 2024 (notes de version v1.2.0) ; autres inconnues
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche seulement)
  - classe: ecosystem
  - appui: extrait du wiki : l'option `root` « tells decky to run your plugin as root », à n'utiliser qu'en cas de besoin.
### C. Consoles portables Linux à firmware alternatif

- **C16.** ROCKNIX documente deux mécanismes de synchronisation intégrés :
  - Syncthing : il s'active avec « Enable Syncthing » dans Network Settings et se règle dans une interface web sur le port 8384 (identifiant root et mot de passe système). Les données se synchronisent dès que les appareils sont en ligne en même temps, en passant par des relais si nécessaire.
  - rclone : il se configure en SSH avec `rclone config`. Les réglages sont dans `/storage/.config/cloud_sync.conf` et `cloud_sync-rules.txt`, le journal dans `/var/log/cloud_sync.log`. Seul le premier service distant configuré est utilisé.

  La synchronisation rclone est manuelle : on la lance depuis le menu Tools (« Cloud Backup » ou « Cloud Restore »). Aucune synchronisation automatique au lancement ou à la fermeture d'un jeu n'est décrite. Le Wi-Fi doit être actif, et rclone exige aussi que SSH soit activé. La page prévient que les sauvegardes d'état (save states) cassent souvent d'une version d'émulateur à l'autre.
  - source: https://rocknix.org/configure/cloud-sync/
  - éditeur: équipe ROCKNIX (wiki officiel)
  - date_pub: inconnue (« Copyright © 2025 ROCKNIX Team »)
  - consulté: 2026-12-06
  - confiance: moyenne (source officielle, sans date de mise à jour)
  - classe: ecosystem
  - appui: « has built in support for multiple cloud sync options » ; rclone : Tools → « Cloud Backup » / « Cloud Restore ».

- **C17.** Knulli intègre Syncthing : on l'active dans System Settings > Services, puis on y accède par une interface web à l'adresse IP de la console. Un guide de Retro Game Corps (2024-08-11) affirme que muOS, Knulli et ROCKNIX prennent en charge Syncthing nativement. Il signale deux problèmes :
  - sur Knulli, un très gros dossier synchronisé peut bloquer l'accès à la carte SD pendant des minutes, voire des heures ;
  - sur ROCKNIX, les sauvegardes sont rangées par défaut à côté des ROM, selon le réglage de tri de RetroArch.

  Pour muOS, il existe un module communautaire « Syncthing + Tailscale », non intégré au système.
  - source: https://knulli.org/configure/syncthing/ ; https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/ ; https://community.muos.dev/t/syncthing-tailscale/1520
  - éditeur: Knulli (documentation officielle) / Retro Game Corps (guide) / forum communautaire muOS
  - date_pub: 2024-08-11 (guide) ; autres inconnues
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche ; le guide a plus de 12 mois et les problèmes ont pu être corrigés depuis)
  - classe: ecosystem
  - appui: extrait : « a blocking I/O operation which locks the OS out of any SD card access for minutes, potentially hours ».

### D. iOS / iPadOS
- **C18.** La synchronisation cloud intégrée à RetroArch (Cloud Sync) fonctionne ainsi :
  - Services de stockage : WebDAV sur toutes les plateformes, iCloud (CloudKit) sur macOS, iOS et tvOS, iCloud Drive sur macOS et iOS.
  - Contenu synchronisé par défaut : les sauvegardes, les sauvegardes d'état et la configuration. Les vignettes et les fichiers système sont désactivés par défaut. `retroarch.cfg` et les listes de jeux sont toujours exclus.
  - Moments de synchronisation : automatiquement au démarrage et quand on revient au menu après un jeu. Sur iOS, aussi quand l'application revient de l'arrière-plan.
  - Limites : quitter RetroArch pendant qu'un jeu tourne peut empêcher la synchronisation. La page déconseille d'utiliser RetroArch sur plusieurs appareils en même temps.
  - Conflits : ils sont détectés en comparant les empreintes des fichiers (hachages) enregistrées dans deux index, l'un sur le serveur, l'autre sur l'appareil. Rien n'est écrasé : le conflit est journalisé et le fichier est exclu de la synchronisation jusqu'à sa résolution. Si l'option « Destructive Cloud Sync » est désactivée, les fichiers écrasés ou supprimés sont copiés dans `cloud_backups`, avec la date et l'heure ajoutées au nom.
  - source: https://docs.libretro.com/guides/retroarch-cloud-sync/
  - éditeur: Libretro — documentation officielle
  - date_pub: 2026-08-23 (dernière mise à jour affichée)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: « Quitting RetroArch while content is still running may skip the sync. »

- **C19.** La synchronisation de Delta (« Delta Sync ») transfère les jeux, sauvegardes, sauvegardes d'état, codes de triche et réglages de manettes entre appareils, via Google Drive et Dropbox. Selon la FAQ de Delta (copie communautaire), seuls les fichiers de sauvegarde et les ROM sont compatibles avec d'autres émulateurs. Une sauvegarde peut être exportée seule avec « Export Save ».
  - source: https://apps.apple.com/US/app/id1048524688 ; https://github.com/noah978/Delta-Docs/blob/master/faq.md
  - éditeur: App Store (fiche de Delta) / documentation communautaire de Delta
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche seulement)
  - classe: ecosystem
  - appui: extrait : « Delta save states and cheat files are only compatible with Delta ».

### E. macOS

- **C20.** Depuis macOS Sonoma 14.0, une catégorie d'autorisations TCC (`kTCCServiceSystemPolicyAppData`) protège les dossiers de données des applications (leurs « conteneurs »).
  - macOS associe chaque conteneur à la signature de code de son application. Quand une autre application y accède, macOS demande l'autorisation à l'utilisateur (message « would like to access data from other apps »).
  - Selon la documentation Apple, cette demande concerne les applications qui ne sont pas en bac à sable (sans l'autorisation App Sandbox). Une fois accordé, l'accès vaut pour tous les conteneurs, jusqu'à la fermeture de l'application.
  - Des développeurs signalent des demandes qui reviennent sans cesse, liées à un problème de signature, et des lenteurs dans `~/Library/Containers`.
  - macOS Sequoia a étendu une protection similaire (SIP) aux conteneurs partagés entre applications d'un même éditeur (conteneurs de groupe).
  - source: https://developer.apple.com/documentation/xcode/protecting-local-app-data-using-containers ; https://jhftss.github.io/CVE-2023-42929-Why-Do-We-Need-The-App-Container-Protection ; https://developer.apple.com/forums/thread/742147 ; https://developer.apple.com/forums/thread/756701
  - éditeur: Apple (documentation et forums développeurs) / chercheur en sécurité (blog jhftss)
  - date_pub: inconnue (protection introduite en 2023 avec Sonoma)
  - consulté: 2026-12-06
  - confiance: basse (extraits de recherche ; la documentation Apple n'a pas été lue en entier)
  - classe: compat
  - appui: extrait de la documentation Apple : « If the person grants permission, then the app can access files in any app sandbox container until it exits ».
## Tableau récapitulatif

| plateforme | accès aux sauvegardes des autres applis | exécution en arrière-plan / déclencheurs possibles | distribution / empaquetage | contrainte dure pour SyncSave | claims |
|---|---|---|---|---|---|
| Android 11+ | `Android/data/<pkg>` des autres applis fermé, y compris via le SAF. `MANAGE_EXTERNAL_STORAGE` ouvre le stockage partagé mais pas `Android/data`. Shizuku (droits ADB) : contournement fragile, à relancer après chaque redémarrage | Service au premier plan `dataSync` limité à 6 h par 24 h en arrière-plan (cible Android 15+). Le compteur repart à zéro quand l'appli revient au premier plan. WorkManager recommandé | Google Play : `MANAGE_EXTERNAL_STORAGE` soumis à déclaration et examen. La catégorie « backup and restore » est plausible, la « synchronisation » n'est pas citée. Sinon F-Droid ou APK | Les sauvegardes rangées dans `Android/data` sont inaccessibles sans Shizuku ni root. Précédent : Syncthing a abandonné son appli en 2024 (publication sur Play « between hard and impossible ») | C1–C9 |
| SteamOS / Steam Deck | Appli installée hors Flatpak : accès à `/home` probable, non vérifié ici. En Flatpak : `home` exclut `~/.var/app`, l'accès aux dossiers des autres applis doit être demandé explicitement | Mode Jeu : comportement non documenté. Plugins Decky : partie serveur en Python, root en option. Le Wi-Fi est coupé pendant la veille : il faut synchroniser avant la veille ou au réveil | Valve recommande Flatpak. Ce qui est installé autrement peut être effacé par les mises à jour. Les applis s'ajoutent comme jeux hors Steam depuis le mode Bureau. Plugin Store de Decky relu par l'équipe | Veille fréquente, sans réseau. En Flatpak/Flathub, une permission explicite par émulateur, à justifier | C10–C15 |
| Firmwares alternatifs Linux (ROCKNIX, Knulli, muOS) | Accès direct au système de fichiers probable (services en root), non vérifié pour tous | Syncthing intégré, qui synchronise en continu. rclone manuel (ROCKNIX). Aucun déclencheur au lancement ou à la fin d'un jeu documenté | Services intégrés, à activer dans les menus. Formats des applis tierces (Paks, Apps) non vérifiés | Wi-Fi obligatoire. Gros dossiers Syncthing bloquants sur Knulli (basse). Sauvegardes à côté des ROM sur ROCKNIX (basse) | C16–C17 |
| iOS / iPadOS | Non établi pendant ce tour (bac à sable présumé, non vérifié) | RetroArch synchronise au démarrage, au retour au menu et quand l'appli revient de l'arrière-plan | App Store | Passer par les synchronisations intégrées : RetroArch (WebDAV, iCloud), Delta (Google Drive, Dropbox) | C18–C19 |
| macOS | Depuis Sonoma : l'utilisateur doit autoriser l'accès aux conteneurs des autres applis (applis hors bac à sable). Accès aux autres emplacements non vérifié | Non étudié | Distribution Developer ID ou Mac App Store : non vérifié | Demande d'autorisation à l'utilisateur, qui revient sans cesse si la signature n'est pas stable | C20 |

## Pistes à suivre

- **Compatibilité WebDAV avec RetroArch (déduction, à vérifier)** : RetroArch Cloud Sync passe par WebDAV sur toutes les plateformes et suit les fichiers par empreintes (C18). Un serveur SyncSave compatible pourrait couvrir RetroArch sur iOS et Android sans accéder aux fichiers. À vérifier dans le code source de RetroArch : le format des index d'empreintes, le protocole, et la version qui a introduit la fonction (absente de la page libretro).
- **Où les émulateurs Android rangent leurs sauvegardes** : lister ceux qui les mettent dans `Android/data` (inaccessible) et ceux qui utilisent le stockage partagé ou un dossier choisi par l'utilisateur (accessible par le SAF ou par « All files access »). Vérifier aussi lesquels exposent un fournisseur de documents (DocumentsProvider). Cela détermine si une version Android du MVP est viable sans Shizuku.
- **Précédents d'examen Play** : chercher les applis de sauvegarde ou de synchronisation qui ont obtenu `MANAGE_EXTERNAL_STORAGE` (FolderSync, Syncthing-Fork…). Vérifier la situation actuelle de Syncthing-Fork sur Play (non trouvée).
- **Shizuku sous Android 16** : suivre le ticket RikkaApps/Shizuku #1576 et le fil du forum Syncthing #25814 pour savoir si l'accès à `Android/data` par Shizuku fonctionne encore.
- **Decky** : vérifier si le client Steam expose des événements de lancement et d'arrêt des jeux. Étudier les plugins existants `decky-romm-sync` (synchronisation avec RomM) et `deck-steam-save-uploads`, qui sont des précédents directs.
- **Veille du Steam Deck** : Valve a-t-il livré les API annoncées en 2021 (C12) ? Vérifier aussi le comportement des services systemd utilisateur en mode Jeu et les scripts exécutables à la mise en veille sur la version actuelle de SteamOS 3.x.
- **Android 14** : étudier les tâches de transfert de données lancées par l'utilisateur (« user-initiated data transfer jobs ») comme alternative au service au premier plan `dataSync` (évoquées indirectement en C8).
- **Knulli et ROCKNIX** : confirmer le blocage de la carte SD avec de gros dossiers (C17) dans le suivi de tickets de Knulli, et l'emplacement par défaut des sauvegardes sur ROCKNIX.
- **macOS** : lire en entier la documentation Apple sur la protection des conteneurs : différence entre applis Developer ID hors bac à sable et applis en bac à sable, et rôle de l'accès complet au disque (Full Disk Access).

## Cherché sans trouver
- **FAQ Valve « Steam Deck and Steam Machine Desktop »** (help.steampowered.com, article 671A-4453-E8D2-323C) : la page n'a renvoyé que la navigation, sans contenu. Aucune confirmation récente de Valve n'a donc été obtenue sur la conservation de `/home`, les AppImage ou les services systemd utilisateur. Le titre de la page mentionne désormais la « Steam Machine ».
- **Documentation officielle sur le mode Jeu** : rien trouvé sur le comportement des services utilisateur en mode Jeu, ni sur l'option de lancement `%command%`, qui permet de lancer un script autour d'un jeu. Ces points n'ont pas été cherchés, faute de budget.
- **Documentation officielle de Decky** : rien de lu sur l'interface en TypeScript/React ni sur les événements des jeux, seulement des extraits de recherche.
- **Refus de Syncthing par Google Play** : le message du mainteneur et les réponses ne donnent aucun détail (permission concernée, échanges avec l'équipe d'examen).
- **Syncthing-Fork** : situation actuelle sur Google Play non trouvée.
- **Changements d'accès à `Android/data` entre Android 12 et 16** : aucune documentation officielle trouvée, seulement des témoignages d'utilisateurs (C9).
- **Économie de batterie Android** (optimisation de la batterie, mode Doze, contraintes de WorkManager) : rien au-delà de C8.
- **Firmwares de consoles portables** : non recherchés, faute de budget :
  - formats des applis tierces : MinUI/NextUI (Paks), Onion OS/spruce (Apps), muOS ;
  - processeur et mémoire des appareils courants (puces H700 et RK3566, Miyoo Mini Plus) ;
  - contraintes des cartes SD en FAT32/exFAT.
- **iOS** : aucune source primaire lue sur la possibilité, pour une appli tierce, d'accéder aux fichiers de Delta, RetroArch ou PPSSPP (bac à sable, visibilité dans l'app Fichiers). L'impossibilité reste une supposition non vérifiée.
- **macOS** : différences entre App Sandbox (Mac App Store) et distribution Developer ID notarisée, et accès complet au disque (Full Disk Access) : non recherchés.
- **RetroArch** : la page libretro n'indique pas la version qui a introduit Cloud Sync.
