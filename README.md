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

Statut : planification faite (documents en brouillon) ; premières stories construites : la page et sa liste d'attente (stories 1.1 et 1.4), le Démon Go qui trouve les sauvegardes d'Eden et de Lichii et en envoie une Version au Service (story 2.1), puis fait passer la sauvegarde d'Eden à Lichii sur le même PC, même hors réseau (story 2.2), et la fait reprendre sur un second appareil, un conflit gardant les deux versions (story 2.3). Les décisions prises par délégation le 2026-12-07 sont dans le [registre](_bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md). Pour reprendre le travail, lire [NOTES-REPRISE.md](NOTES-REPRISE.md) et utiliser [PROMPT-REPRISE.md](PROMPT-REPRISE.md).
