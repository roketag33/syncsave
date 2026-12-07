<!-- bmad:context -->
<!-- Vérifié le 2026-12-07 sur e887483. Géré par bmad-project-context : tout ce qui est écrit entre ces marqueurs est remplacé au prochain refresh. Gardez hors des marqueurs ce que vous voulez conserver. -->

## SyncSave

Synchronisation des seules sauvegardes de jeux émulés et recompilés entre les appareils d'un joueur (PC, Steam Deck, consoles portables Linux, puis Android), avec un service auto-hébergé. Le dépôt est en planification : aucun code n'existe encore. Pile décidée, pas encore en place : Go pour le Cœur, le Démon et le Service, TypeScript pour les interfaces, Postgres et MinIO en Docker (`arch-spine-syncsave.md`, section Pile technique). La planification BMad vit dans `_bmad-output/initiative-syncsave/`, initiative active `initiative-syncsave`.

## Politique

- Écrire les documents en français et parler français à l'utilisateur.
- Marquer `[HYPOTHÈSE : …]` toute décision prise à la place de l'utilisateur et la lui soumettre en question ouverte ; ne jamais inventer de réponse aux questions qui lui reviennent (`NOTES-REPRISE.md` §4, questions OQ du PRD).
- Ne pas reposer en question les décisions de `NOTES-REPRISE.md` §3 : ce sont des exigences.
- Lancer chaque spécialiste BMad en headless, un par sous-agent neuf, avec un budget de temps et une revue légère ; donner à l'utilisateur des points d'étape courts.
- Commiter et pousser sur `main` après chaque phase, avec une ligne `Co-Authored-By` à la fin du message de commit.
- Garde-fous produit, à ne jamais enfreindre ; le texte qui fait foi est la section Invariants du PRD (INV-1 à INV-20) :
  - ne synchroniser que des sauvegardes en jeu ; exclure toute ROM, tout BIOS, toute clé et tout firmware (INV-1, INV-2) ;
  - ne jamais remplacer une version locale non envoyée (INV-3) ; en cas de conflit, garder les deux versions et laisser le joueur choisir (INV-4, INV-5) ;
  - décider sur l'empreinte du contenu, jamais sur l'horloge ni la date de modification d'un appareil (INV-6, INV-16) ;
  - faire tourner le service en conteneurs Docker sur roketlab, le serveur de l'utilisateur, sans cloud tiers ; la recommandation Cloudflare de la recherche technique est écartée (INV-10).

## Où sont les choses

Dans `_bmad-output/initiative-syncsave/` :

- ticket d'initiative : `initiative-syncsave.md` ; epics et stories : `tickets/` ;
- périmètre, invariants, questions ouvertes : `prd-syncsave/prd-syncsave.md` ;
- décisions d'architecture (AD-01 à AD-24) et contrats : `arch-spine-syncsave/arch-spine-syncsave.md` ; créer le code aux emplacements de sa section Monorepo, aucun n'existe encore ;
- UX : `ux-system-syncsave/EXPERIENCE.md` et `ux-system-syncsave/DESIGN.md`.

## Lancer et vérifier

- N'inventer aucune commande de build ni de test : il n'en existe pas encore. TODO au premier refresh après le premier code : inscrire les commandes vérifiées de la pile décidée (un seul module Go, binaires compilés avec `CGO_ENABLED=0`, AD-02).
- Lancer les scripts BMad avec `uv run _bmad/scripts/<script>.py`, jamais avec `python` seul : ils déclarent Python ≥ 3.11 et leurs dépendances en en-tête PEP 723.
- Sur un nouveau poste, recréer `_bmad/custom/config.user.toml`, ignoré par git, avec `active_initiative = "initiative-syncsave"` sous `[core]` : BMad y lit l'initiative active.

## Conventions qui s'écartent des défauts

- Écrire le code, les identifiants et les commentaires en anglais, malgré des documents en français ; les autres conventions de code (identifiants, dates posées par le Service, erreurs, journaux) sont fixées dans l'arch-spine, section Conventions de cohérence.

## Pièges connus

- Le brief dit le modèle économique « validé par l'utilisateur » : c'est trop fort ; lire « direction acceptée, prix à tester », les prix restent reportés (`NOTES-REPRISE.md` §3).

<!-- /bmad:context -->
