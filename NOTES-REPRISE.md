# Notes de reprise — SyncSave

À l'attention de l'agent qui reprend le travail. Dernière mise à jour : 2026-12-07, sur le second PC de l'utilisateur (PRD, architecture, UX, tickets et AGENTS.md faits ce jour-là).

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
| PRD (John) | fait, v1.6.0, en brouillon, aligné sur l'architecture et l'UX | `prd-syncsave/prd-syncsave.md` |
| Architecture (Winston) | faite, v1.1.0, en brouillon (AD-01 à AD-24) | `arch-spine-syncsave/arch-spine-syncsave.md` |
| Expérience utilisateur (Sally) | faite, v1.1.0, en brouillon (ECR, PARC, CONF) | `ux-system-syncsave/` (`EXPERIENCE.md`, `DESIGN.md`) |
| Découpage en epics et stories (Sofia) | fait : 10 epics, 27 stories ; E01 et E02 affinés, E03 à E10 en `refined: false` | `initiative-syncsave.md`, `tickets/` |
| AGENTS.md (`bmad-project-context`) | fait, avec un `CLAUDE.md` qui l'importe | `AGENTS.md` à la racine |
| Story 1.1 (`bmad-build-auto`) | construite et relue (`built`) ; CI verte (runs 1 et 2) ; le Verify avec Docker Compose n'a jamais tourné | code à la racine (`cmd/`, `internal/`, `i18n/`, `web/`, `deploy/roketlab/`), plan à côté de la story |

Les hypothèses prises à la place de l'utilisateur sont marquées `[HYPOTHÈSE : …]` dans chaque document. Toutes les questions ouvertes sont regroupées dans le PRD (OQ-1 à OQ-30, UXQ-1 à UXQ-3), plus UXQ-4 à UXQ-10 dans l'UX.

**Écarts restants entre documents :** l'architecture liste 6 états de sauvegarde contre 7 dans le PRD ; la double confirmation par e-mail de la liste d'attente (UX, ECR-02) dépend d'OQ-26 ; INV-16 (aucune horloge d'appareil) doit admettre l'exception bornée de TLS et de la licence hors ligne (écart 7 de l'architecture). En cas d'écart, le PRD fait foi.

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

**Ce qu'on a appris sur le second PC (2026-12-07) :**
- winget installe uv et gh pour l'utilisateur ; Node demande une installation machine (élévation UAC).
- Une session Claude Code déjà ouverte ne voit pas le PATH mis à jour : de petits lanceurs dans `~/bin` (uv, uvx, gh, node, npm, npx) rendent les outils visibles dans Git Bash sans redémarrer.
- `uv python install` affiche « Missing expected target directory for Python minor version link » alors que Python est bien installé : relancer la commande suffit. Python 3.13 est fixé pour uv avec `uv python pin --global 3.13`.
- git n'avait pas d'identité : `user.name` et `user.email` sont réglés au niveau du dépôt, comme sur les commits précédents.
- BMad 7.2.1 est sorti ; l'installation est en 7.2.0 (saine, mais `current: false`). Mise à jour à décider par l'utilisateur (`npx skills update -p -y`).
- **Aucun programme compilé ne peut tourner sur ce PC.** Une règle Defender (ASR 01443614-CD74-433A-B99E-2ECDC07BFC25), gérée par l'informatique de l'utilisateur, bloque les exécutables récents : binaires de `go test`, serveur, outils construits localement. Ne jamais chercher à la contourner. On peut seulement compiler (`go build`, `go vet`, `gofmt`) ; les tests tournent dans la CI GitHub après un push. Go 1.27.4 est installé (winget). Il n'y a ni Docker ni WSL.
- `gh` n'est pas connecté : la CI se lit dans le Chrome de l'utilisateur (page Actions du dépôt), ou après un `gh auth login` fait par l'utilisateur.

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

Ces questions sont devenues OQ-1 à OQ-7 dans le PRD. La liste complète et à jour des questions ouvertes est dans le PRD (section « Décisions reportées et risques »).

## 5. Façon de travailler voulue par l'utilisateur

- **Faire le plus de choses possible sans lui.** Lancer chaque spécialiste BMad en mode headless, dans un sous-agent neuf : un spécialiste par sous-agent, comme le veut BMad. Enchaîner les phases sans attendre son feu vert.
- Toute décision de produit prise sans lui devient une **hypothèse marquée** et une **question ouverte** à lui soumettre à la fin. Ne jamais inventer de réponse aux questions qui lui reviennent.
- **Les documents sont en français.** On lui parle en français.
- **Donner un budget de temps à chaque sous-agent** et une revue légère. Les deux recherches ont pris environ 2 heures chacune, ce que l'utilisateur a trouvé trop long. Lui donner des points d'étape courts.
- **Commiter et pousser sur `main` après chaque phase**, avec une ligne `Co-Authored-By` en fin de message de commit.
- La recherche n'a pas pu lire Reddit. La voix des joueurs repose sur GitHub, des forums et Hacker News.

## 6. Prochaines étapes, dans l'ordre

Les étapes 1 à 4 de la liste précédente (PRD, architecture et UX, epics et stories, AGENTS.md) sont faites le 2026-12-07. Il reste :

1. **Les réponses de l'utilisateur** aux questions ouvertes, surtout celles qui bloquent des stories : OQ-4 (domaine, story 1.3), OQ-1 et UXQ-3 (prix et test de prix, story 1.2), OQ-7 (second appareil de test, story 2.3), OQ-28 (GlitchTip, story 2.4), OQ-26 (connexion et récupération du compte, E07).
2. **Une passe courte de nettoyage** des écarts restants (section 1) : Winston aligne les états de sauvegarde ; John précise la portée d'INV-16.
3. **La story 1.1 est construite** (2026-12-07). Restent : le Verify avec `deploy/roketlab/compose.dev.yaml` sur une machine qui a Docker ; les textes à trancher par l'utilisateur (confidentialité et durée de conservation, OQ-15 ; identité de l'éditeur dans les mentions légales ; typographie face à DESIGN.md) ; une protection contre les inscriptions scriptées, avant le lancement ou dans la story 1.3. Prochaine story constructible sans l'utilisateur : **2.1**, le Démon Go qui détecte les sauvegardes d'Eden et de Lichii et envoie une Version au Service (ses tests aussi ne tourneront que dans la CI).
4. Facultatif, recommandé par Sofia : Winston fait un `arch-epic` pour E02 (charges utiles `/v1`, API locale) ; Sally fait le `website-design` de la page.

## Annexe A — Prompt du sous-agent PRD (John)

Gardé pour mémoire : ce prompt a servi le 2026-12-07. Il sert de modèle pour lancer un autre spécialiste en headless (ajouter le budget de temps, la marque `[HYPOTHÈSE : …]` et l'interdiction de lancer git).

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
