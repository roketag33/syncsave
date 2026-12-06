# Notes de reprise — SyncSave

À l'attention de l'agent qui reprend le travail. Dernière mise à jour : 2026-12-06 au soir, sur le premier PC de l'utilisateur.

## 1. Où on en est

Le projet est piloté avec la BMad Method 7.2.0 (modules Core Tools et Method), installée pour Claude Code. L'initiative active est `initiative-syncsave`. Tous ses documents sont dans `_bmad-output/initiative-syncsave/`.

| Étape | État | Document |
|---|---|---|
| Installation et configuration de BMad | faite | `_bmad/config.toml`, skills dans `.claude/skills/` |
| Idée de départ (mots de l'utilisateur) | faite | `idee-source.md` |
| Recherche marché et concurrence | faite | `research-synchronisation-des-sauvegardes-de-jeux/…md` |
| Recherche technique | faite | `research-architecture-synchronisation-sauvegardes/…md` |
| Brief produit (Mary) | fait, en brouillon (`status: draft`) | `brief-syncsave/brief-syncsave.md` et `.html` |
| Contexte du serveur et usage du fondateur | fait | `contexte-infra-et-usage.md` |
| **PRD (John)** | **à refaire en entier** : l'agent a été arrêté avant d'écrire quoi que ce soit | — |
| Architecture (Winston) | pas commencée | — |
| Expérience utilisateur (Sally) | pas commencée | — |
| Découpage en epics et stories (Sofia) | pas commencé | — |
| AGENTS.md (`bmad-project-context`) | pas commencé | — |
| Code | aucun | — |

Le dépôt GitHub est **privé** : `roketag33/syncsave`, branche `main`. Il n'y a pas d'autre branche.

## 2. Remettre en route sur un nouveau PC

**Ce qu'il faut installer :**
- git ;
- Node 22 ou plus récent (pour `npx`) ;
- `uv` (Python), dont tous les scripts BMad ont besoin ;
- `gh`, connecté au compte GitHub de l'utilisateur.

**Les étapes :**
1. Cloner le dépôt : `git clone git@github.com:roketag33/syncsave.git` (ou en HTTPS), puis ouvrir la session Claude Code **dans ce dossier**. Les skills BMad de `.claude/skills/` ne se chargent que si la session y est ouverte.
2. Recréer le fichier personnel que git ignore, `_bmad/custom/config.user.toml` :
   ```toml
   [core]
   active_initiative = "initiative-syncsave"
   ```
3. Vérifier l'installation : dire « bmad status » (skill `bmad`). Elle doit être à jour (`current: true`). Si des scripts de `_bmad/` manquent, lancer « bmad setup ». Les réponses de configuration sont déjà dans `_bmad/config.toml` (`design_system = ""`, `repo_topology = "monorepo"`).
4. Les MCP SSH et Portainer n'existent peut-être pas sur ce PC. Ce n'est pas grave : les caractéristiques du serveur sont déjà relevées dans `contexte-infra-et-usage.md`.

## 3. Décisions déjà prises par l'utilisateur

Ce sont des exigences. Il ne faut pas les reposer comme questions.

- **Le produit :** synchroniser **uniquement les sauvegardes**, jamais les ROM, les BIOS, les clés ni le firmware. Il couvre les jeux émulés et les portages recompilés ou natifs, avec une expérience façon Steam Cloud. Il est payant et pas cher.
- **Le serveur :** la partie hébergée tourne sur **le serveur de l'utilisateur** (« roketlab »), en auto-hébergé avec Docker. Pas de Cloudflare ni d'autre cloud tiers : la recommandation Cloudflare de la recherche technique est écartée. Le stockage reste derrière une interface portable.
- **Le premier lancement (MVP) :**
  - appareils : PC Windows et Linux, Steam Deck, consoles portables Linux à firmware alternatif ;
  - **Android juste après** le MVP, **iOS exclu** ;
  - sauvegardes en jeu uniquement : **pas de save states** ;
  - **les émulateurs Switch sont au cœur du MVP** (famille Eden, Lichii, les dérivés Switch 1, et la Switch 2 dès qu'un émulateur la gère), parce que c'est l'usage réel du fondateur ;
  - cela comprend la traduction des identifiants de sauvegarde par appareil (index imkvdb de Ryujinx, UUID de profil d'Eden) ;
  - et la synchro entre **deux émulateurs sur le même PC** (Eden et Lichii).
- **Les conflits :** ne jamais remplacer une sauvegarde qui n'a pas été envoyée. En cas de conflit, garder les deux versions et laisser le joueur choisir. Ne jamais départager à la date de modification.
- **Le modèle économique, direction acceptée :** un modèle hybride sans abonnement mensuel, c'est-à-dire une licence en achat unique avec le stockage du joueur, plus une option hébergée à l'année. **Les prix sont reportés** par l'utilisateur. Attention : le brief écrit « validé par l'utilisateur » pour le modèle, c'est trop fort. Il faut lire « direction acceptée, prix à tester ».
- **Le code :** fermé, dans un monorepo, avec un dépôt GitHub privé.
- **Les langues :** anglais, français et espagnol.
- **La porte de validation et ses seuils sont acceptés.** Dans l'ordre :
  1. l'accord de deux fournisseurs de paiement et une recherche de marques ;
  2. une page de présentation (300 inscrits en 4 semaines, 50 précommandes) ;
  3. un prototype ;
  4. seulement ensuite, le MVP.
- **Le nom :** à changer plus tard. « SaveSync » est déjà pris sur Steam, donc « SyncSave » reste un nom de travail.

## 4. Questions encore ouvertes (pour l'utilisateur seulement)

- Les prix et les formules (reportés).
- Le nom définitif (reporté).
- Les canaux de vente (inconnus).
- Le domaine ou sous-domaine du serveur.
- Une copie de sauvegarde du serveur sur une autre machine : laquelle ?
- Le second serveur configuré, « takehome » : sa clé d'hôte SSH a changé ou n'est pas reconnue. Il n'a pas été utilisé, c'est à l'utilisateur de vérifier.
- Le fondateur n'a qu'un PC. Comment tester la synchro entre appareils : une VM, un second compte Windows, la VM Windows du serveur, une console empruntée ?

## 5. Façon de travailler voulue par l'utilisateur

- **Faire le plus de choses possible sans lui.** Lancer chaque spécialiste BMad en mode headless, dans un sous-agent neuf : un spécialiste par sous-agent, comme le veut BMad. Enchaîner les phases sans attendre son feu vert.
- Toute décision de produit prise sans lui devient une **hypothèse marquée** et une **question ouverte** à lui soumettre à la fin. Ne jamais inventer de réponse aux questions qui lui reviennent.
- **Les documents sont en français.** On lui parle en français.
- **Donner un budget de temps à chaque sous-agent** et une revue légère. Les deux recherches ont pris environ 2 heures chacune, ce que l'utilisateur a trouvé trop long. Lui donner des points d'étape courts.
- **Commiter et pousser sur `main` après chaque phase**, avec une ligne `Co-Authored-By` en fin de message de commit.
- La recherche n'a pas pu lire Reddit. La voix des joueurs repose sur GitHub, des forums et Hacker News.

## 6. Prochaines étapes, dans l'ordre

1. **PRD au niveau de l'initiative (John).** Lancer un sous-agent headless avec le prompt de l'annexe A. Il crée le PRD (`prd`) dans `_bmad-output/initiative-syncsave/`, avec des identifiants stables pour les OKR, les invariants et les epics (`E01`…).
2. **En parallèle, une fois le PRD fini :**
   - **Winston** fait l'architecture : une « arch-spine » au niveau de l'initiative, déploiement Docker sur roketlab derrière Traefik, avec des limites de ressources, une sauvegarde hors machine et GlitchTip pour les erreurs ;
   - **Sally** fait l'UX : les écrans du bureau, l'interface manette du plugin Decky, le client des consoles portables, la résolution des conflits.
3. **Sofia** découpe le PRD en epics et stories (arbre de tickets), avec `bmad-agent-po` en headless.
4. **`bmad-project-context`** crée le fichier `AGENTS.md` du dépôt.
5. **`bmad-build`** construit les premières stories prêtes. Suggestion : un squelette de bout en bout, avec un cœur Go qui détecte les sauvegardes d'Eden et de Lichii sur le PC et une API avec stockage en Docker.
6. Publier une synthèse pour l'utilisateur, avec la liste des hypothèses à valider.

## Annexe A — Prompt du sous-agent PRD (John)

À passer tel quel à un sous-agent `general-purpose` :

> You are running a BMad specialist **headless** (no person is present; never ask questions; infer what is missing and tag it `[ASSUMPTION: ...]`; never invent answers to the user-only questions listed below: carry them as open questions).
>
> Project root: the cloned `syncsave` repository (contains `_bmad/`). Active initiative: `initiative-syncsave` under `_bmad-output/`. Do not run git commands; the orchestrator commits.
>
> Invoke the Skill tool with `skill: "bmad-agent-pm"` (John, the Product Manager) and say you are headless. On the user's behalf, the orchestrator requests the **initiative-level PRD** for SyncSave (sync engine and server, desktop/Steam Deck client, CFW handheld client, later Android, licensing/accounts), created through the `bmad-facilitate` engine (intent `create`, headless) inside the active initiative container, with stable ids for OKRs, invariants and epics (`E01`..). Lightest review depth the stakes allow; budget about 40 minutes. **Write the PRD in French.**
>
> Inputs (read the main documents, not the `digests/` folders): `idee-source.md`, `brief-syncsave/brief-syncsave.md`, the two research reports, `contexte-infra-et-usage.md`, and `NOTES-REPRISE.md` section 3 (settled decisions = requirements) and section 4 (user-only open questions = carry as open questions).
>
> Return: (1) the engine's final headless JSON verbatim; (2) a French summary of at most 25 lines (OKRs, invariants, epic list with id, name and phase, assumptions, open questions); (3) the absolute paths written.
