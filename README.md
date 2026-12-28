# SyncSave (nom de travail)

Synchroniser les sauvegardes des jeux émulés et recompilés entre tous ses appareils : PC fixe, PC portable, Steam Deck, consoles portables Android et Linux. On commence une partie sur un appareil, on la reprend sur un autre, comme avec Steam Cloud. Seules les sauvegardes circulent : jamais les jeux, les BIOS ni les clés.

Le projet est piloté avec la [BMad Method](https://docs.bmad-method.org/). Les documents de planification sont dans [`_bmad-output/initiative-syncsave/`](_bmad-output/initiative-syncsave/) :

- [l'idée de départ](_bmad-output/initiative-syncsave/idee-source.md) ;
- [la recherche marché et concurrence](_bmad-output/initiative-syncsave/research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md) ;
- [la recherche technique](_bmad-output/initiative-syncsave/research-architecture-synchronisation-sauvegardes/research-architecture-synchronisation-sauvegardes.md) ;
- [le brief produit](_bmad-output/initiative-syncsave/brief-syncsave/brief-syncsave.md) ;
- [le PRD](_bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md), avec les questions ouvertes ;
- [l'architecture](_bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md) ;
- [l'expérience utilisateur](_bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md) et [ses jetons visuels](_bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md) ;
- [les epics et les stories](_bmad-output/initiative-syncsave/initiative-syncsave.md), dans [`tickets/`](_bmad-output/initiative-syncsave/tickets/).

Les consignes pour les agents de code sont dans [AGENTS.md](AGENTS.md).

Statut au 2026-12-22 : planification faite (documents en brouillon) ; toutes les stories du MVP que le fondateur n'a pas à débloquer sont construites, revues et vertes en CI :

- le site `syncsave.roketlab.duckdns.org` et sa liste d'attente, en trois langues ;
- le Démon Go et la synchro Switch sur PC (Eden, Lichii, conflits qui gardent les deux versions) ;
- le catalogue signé et la détection de RetroArch, melonDS, Dolphin, PCSX2, PPSSPP, des forks de Ryujinx et des portages ;
- l'application de bureau Tauri pour Windows et Linux ;
- le plugin Steam Deck en mode Jeu ;
- le client des consoles muOS ;
- les comptes, appareils et licences ;
- le stockage du joueur par WebDAV ou Nextcloud, et par Google Drive (masqué tant que l'application OAuth manque) ;
- la pile de production de roketlab (`syncsave.roketlab.duckdns.org`), son déploiement automatique par Portainer et sa copie nocturne chiffrée vers Google Drive ;
- les précommandes par Polar, en mode test ;
- la page de téléchargement et la publication signée depuis GitHub ;
- un spike Android : le Cœur écrit une sauvegarde par SAF sans en perdre.

Restent la publication de la première version, la story 8.5 (Dropbox), l'application Android (E10), l'option hébergée (E09) et les essais sur du vrai matériel. Les décisions prises par délégation le 2026-12-07 sont dans le [registre](_bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md). Pour reprendre le travail, lire [NOTES-REPRISE.md](NOTES-REPRISE.md) et utiliser [PROMPT-REPRISE.md](PROMPT-REPRISE.md).
