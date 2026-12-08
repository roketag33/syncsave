# Notes de reprise — SyncSave

À l'attention de l'agent qui reprend le travail. Dernière mise à jour : 2026-12-08 après-midi, sur le second PC de l'utilisateur. Le 2026-12-07 : PRD, architecture, UX, tickets, AGENTS.md, puis décisions déléguées, stories 1.1, 2.1 et 1.4. Le 2026-12-08 : stories 2.2 et 2.3, chacune avec sa revue et ses correctifs.

## 1. Où on en est

Le projet est piloté avec la BMad Method 7.2.1 (modules Core Tools et Method), installée pour Claude Code. L'initiative active est `initiative-syncsave`. Tous ses documents sont dans `_bmad-output/initiative-syncsave/`.

**Le 2026-12-07, l'utilisateur a délégué ses décisions** (« tranche tout toi-même et go la suite »). Les décisions prises en son nom sont dans [`decisions-deleguees-2026-12-07.md`](_bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md) et marquées `[DÉCISION DÉLÉGUÉE 2026-12-07]` dans les documents. Elles priment sur les questions ouvertes correspondantes, mais l'utilisateur peut les reprendre à tout moment : ce ne sont pas des exigences de la section 3.

| Étape | État | Document |
|---|---|---|
| Installation et configuration de BMad | faite | `_bmad/config.toml`, skills dans `.claude/skills/` |
| Idée de départ (mots de l'utilisateur) | faite | `idee-source.md` |
| Recherche marché et concurrence | faite | `research-synchronisation-des-sauvegardes-de-jeux/…md` |
| Recherche technique | faite | `research-architecture-synchronisation-sauvegardes/…md` |
| Brief produit (Mary) | fait, en brouillon (`status: draft`) | `brief-syncsave/brief-syncsave.md` et `.html` |
| Contexte du serveur et usage du fondateur | fait | `contexte-infra-et-usage.md` |
| PRD (John) | fait, v1.7.0, en brouillon ; décisions déléguées reportées | `prd-syncsave/prd-syncsave.md` |
| Architecture (Winston) | faite, v1.2.0, en brouillon (AD-01 à AD-24) ; plus de MinIO, 7 états, exception d'INV-16 écrite | `arch-spine-syncsave/arch-spine-syncsave.md` |
| Expérience utilisateur (Sally) | faite, v1.2.0, en brouillon (ECR, PARC, CONF) ; inscription simple, prix, confidentialité | `ux-system-syncsave/` (`EXPERIENCE.md`, `DESIGN.md`) |
| Découpage en epics et stories (Sofia) | fait : 10 epics, 28 stories ; E01 et E02 affinés, E03 à E10 en `refined: false` ; alignés sur les décisions déléguées | `initiative-syncsave.md`, `tickets/` |
| AGENTS.md (`bmad-project-context`) | fait puis rafraîchi après le premier code (commandes de la CI, pièges) | `AGENTS.md` à la racine, importé par `CLAUDE.md` |
| Story 1.1 : page et liste d'attente | construite (`built`), CI verte ; le Verify avec Docker Compose n'a jamais tourné | `cmd/syncsave-server`, `internal/server/`, `i18n/`, `web/`, `deploy/roketlab/` |
| Story 2.1 : le Démon trouve Eden et Lichii et envoie une Version | construite (`built`), revue de suivi faite et corrigée, CI verte (Linux et Windows, run 11) ; le Verify manuel sur le PC du fondateur n'a pas tourné | `cmd/syncsave`, `internal/core/`, `internal/client/`, `internal/server/{api,blob}`, `contracts/`, `catalog/` |
| Story 1.4 : la page reflète les décisions | construite (`built`), CI verte sur la fusion (commit 1d1ed5f) ; mentions légales en attente de l'identité de l'éditeur | `web/`, `i18n/`, `internal/server/web` |
| Story 2.2 : la sauvegarde passe d'Eden à Lichii, même hors réseau | construite (`built`), revue de suivi faite (0 bloquant, 3 importants, 8 mineurs, tous corrigés), CI verte (Linux et Windows) ; le Verify manuel sur une copie de la sauvegarde du fondateur et le spike OQ-23 n'ont pas tourné | `internal/core/{engine,fsx}`, `internal/client/{daemon,procs,state}`, `cmd/syncsave` (`sync`, `finish`, `status`, `confirm`) |
| Story 2.3 : une sauvegarde reprend sur un second appareil, et un conflit garde les deux versions | construite (`built`) ; revue rapide (10 constats, 8 corrigés), puis revue de suivi indépendante (0 bloquant, 1 important, 11 mineurs, tous corrigés) ; un constat reste reporté au fondateur (section 4) ; CI verte (Linux et Windows, run 21 ; CM-1 relevé à 9, 10 tests `TestNoOverwrite` passent) ; l'essai à la main sur la VM Windows de roketlab n'a pas tourné | `internal/server/{store,api}` (migration 0004 : flux des changements, résolution, historique, élagage), `internal/client/{daemon,state,localapi}`, `cmd/syncsave` (`prepare`, `conflicts`, `resolve`, `history`, `restore`), `internal/e2e` |

Les hypothèses prises à la place de l'utilisateur sont marquées `[HYPOTHÈSE : …]` dans chaque document et dans les plans des stories. Les questions qui restent à l'utilisateur sont en section 4.

**Les écarts entre documents de la veille sont réglés** (7 états de sauvegarde, exception d'INV-16, double confirmation abandonnée). En cas d'écart nouveau, le PRD fait foi.

Le dépôt GitHub est **privé** : `roketag33/syncsave`, branche `main`. Il n'y a pas d'autre branche : les branches de travail des sous-agents sont fusionnées puis supprimées.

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
- BMad est passé en 7.2.1 avec `npx skills update -p -y`, puis le setup de `_bmad/` relancé sans option pour que « bmad status » dise `current: true`. `npx skills` écrit aussi une copie des skills dans `.agents/`, ignorée par git (la source est `.claude/skills/`).
- **Aucun programme compilé ne peut tourner sur ce PC.** Une règle Defender (ASR 01443614-CD74-433A-B99E-2ECDC07BFC25), gérée par l'informatique de l'utilisateur, bloque les exécutables récents : binaires de `go test`, serveur, outils construits localement. Ne jamais chercher à la contourner. On peut seulement compiler (`go build`, `go vet`, `gofmt`) ; les tests tournent dans la CI GitHub après un push. Go 1.27.4 est installé (winget). Il n'y a ni Docker ni WSL.
- `gh` n'est pas connecté : la CI se lit dans le Chrome de l'utilisateur (page Actions du dépôt), ou après un `gh auth login` fait par l'utilisateur. Le journal brut d'un job s'ouvre à l'adresse `https://github.com/roketag33/syncsave/commit/<sha complet>/checks/<id du job>/logs` ; on y filtre les lignes `--- FAIL`, `FAIL` et `ok`.
- Les sous-agents lancés en worktree créent leurs dossiers sous `.claude/worktrees/`. Ils sont exclus localement par `.git/info/exclude` (`/.claude/worktrees/`), pour qu'un `git add -A` du dossier principal ne les ajoute pas comme sous-modules. À refaire sur un nouveau poste.
- Ne pas faire tourner en même temps deux agents qui écrivent dans le même dossier : `bmad-build-auto` veut un arbre propre et compare tout depuis son point de départ. Les passes de documents vont dans un worktree, fusionné après la construction.
- Un sous-agent de construction peut s'arrêter sans rapport (« stalled », 600 s sans progrès) : regarder `git log`, `git status` et le `status` du plan de la story avant de relancer quoi que ce soit. Pour la 2.2, le code était commité et la revue entamée ; il restait un correctif non commité.
- Le shell des agents peut avaler les `\` d'un heredoc : une fixture JSON de la story 2.2 a perdu ses échappements. Écrire chemins Windows, JSON et regex avec un outil d'édition de fichier.
- Un sous-agent de construction peut lancer ses propres sous-agents (pour la revue, par exemple) et rester en attente. Attendre son rapport final avant de toucher à l'arbre : des fichiers modifiés non commités sont alors son travail en cours, pas un abandon.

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

## 4. Ce qui reste à l'utilisateur

Les autres questions (prix, nom de travail, canaux de vente, second appareil de test, etc.) sont tranchées par délégation : voir le registre. Restent les faits qu'il est seul à connaître et les actes à son nom :

- **OQ-4, le domaine** : proposition `syncsave.<domaine déjà servi par Traefik sur roketlab>`, lu dans `SYNCSAVE_PUBLIC_URL`. Bloque la story 1.3.
- **OQ-31, l'identité de l'éditeur** (nom ou raison sociale, contact) pour les mentions légales : obligatoire en France ; pas d'ouverture publique de la page sans elle.
- **Porte 1** : ouvrir les comptes Paddle et Polar, faire la recherche de marques (et choisir le nom définitif parmi les candidats). Bloque la story 1.2.
- **OQ-5 et OQ-6, la copie hors machine** : choisir la machine ; la clé d'hôte SSH de « takehome » a changé et seul lui peut la vérifier.
- **Le nom d'hôte de GlitchTip** (reste d'OQ-28) : le DSN est facultatif, rien n'est envoyé sans lui.
- **Ses comptes et son poste** : `gh auth login` s'il veut que les agents lisent la CI sans Chrome ; une exception Defender relève de son informatique, pas des agents.
- **Le matériel de test plus tard** : un Steam Deck (E05), une console muOS (E06), un compte Nextcloud (E08), un Windows et un Linux réels (E04). Depuis le 2026-12-08, ils ne bloquent plus la construction : tout se teste avec des simulations en CI, et ces essais réels sont des contrôles manuels différés.
- **Un constat reporté de la story 2.3** : quand un envoi hors ligne avance la Tête pendant qu'un Conflit reste ouvert, `resolve` peut la faire reculer. La Version dépassée n'a jamais été proposée au choix, ce qui est un écart à INV-5. Rien n'est perdu : elle reste dans l'historique et dans le coffre. Le corriger demande une règle du Service : un envoi qui continue un côté du Conflit fait avancer ce côté (INV-18). À décider : le corriger dans une prochaine story, ou l'accepter.
- **Relire les décisions déléguées et les hypothèses** qu'il veut reprendre ; le bilan de la session du 2026-12-07 en liste les principales.

## 5. Façon de travailler voulue par l'utilisateur

- **Faire le plus de choses possible sans lui.** Lancer chaque spécialiste BMad en mode headless, dans un sous-agent neuf : un spécialiste par sous-agent, comme le veut BMad. Enchaîner les phases sans attendre son feu vert.
- Toute décision de produit prise sans lui devient une **hypothèse marquée** et une **question ouverte** à lui soumettre à la fin. Ne jamais inventer de réponse aux questions qui lui reviennent.
- **Les documents sont en français.** On lui parle en français.
- **Donner un budget de temps à chaque sous-agent** et une revue légère. Les deux recherches ont pris environ 2 heures chacune, ce que l'utilisateur a trouvé trop long. Lui donner des points d'étape courts.
- **Commiter et pousser sur `main` après chaque phase**, avec une ligne `Co-Authored-By` en fin de message de commit.
- La recherche n'a pas pu lire Reddit. La voix des joueurs repose sur GitHub, des forums et Hacker News.
- **Sous-agents (consigne du 2026-12-07)** : toujours Opus ; effort « xhigh » pour le travail technique (construction de stories, revue de code, CI), effort « medium » pour les tâches créatives (documents, UX, textes, tickets).

## 6. Prochaines étapes, dans l'ordre

Fait le 2026-12-07 : PRD, architecture, UX, tickets, AGENTS.md, décisions déléguées et leur report dans tous les documents, stories 1.1, 2.1 (avec sa revue de suivi) et 1.4. Fait le 2026-12-08 : stories 2.2 et 2.3 (chacune avec sa revue de suivi) ; affinage de E03 (6 stories), E07 (4), puis E04 (6), E05 (3), E06 (4) et E08 (4) par Sofia, toutes les portes d'epic derrière E02 levées. Le 2026-12-08, l'utilisateur a écrit « je te laisse gérer, la V1 doit être prête sans moi » : on enchaîne affinages et constructions sans l'attendre, en ne laissant de côté que ce qu'il est seul à pouvoir faire (registre des décisions, section du 2026-12-08). Il reste :

1. **Construire les stories prêtes jusqu'à la CI verte**, en parallèle quand elles ne se touchent pas (worktrees git ; `core.longpaths` est activé dans ce dépôt) :
   - prêtes au 2026-12-08 : 3.1 (catalogue signé), 7.1 (compte et appairage), 4.4 (coque Tauri de l'application de bureau) ;
   - ordres : E03 = 3.2, 3.3, 3.5, 3.6, 3.4 ; E07 = 7.2, 7.4, 7.3 ; E04 = 4.4, 4.1, 4.2, 4.5, 4.6, 4.3 ; E05 = 5.1, 5.2, 5.3 ; E06 = 6.1 à 6.4 ; E08 = 8.1, 8.3, 8.4 (8.2 en seconde vague, `refined: false`) ;
   - `uv run _bmad/method/scripts/tickets.py next` donne ce qui est prêt ;
   - E09 n'est pas affiné : il n'ouvre que si la page montre une demande (OQ-9) et sa copie hors site attend OQ-5 ;
   - restent bloquées par l'utilisateur : 1.3 et 2.4 (domaine OQ-4), 1.2 (comptes Paddle et Polar).
2. **Les Verify manuels jamais lancés**, à faire sur une machine qui a Docker et peut exécuter les binaires :
   - la pile `deploy/roketlab/compose.dev.yaml` (page, migrations 0001 à 0004, volume des blobs en écriture pour l'utilisateur nonroot) ;
   - sur le PC du fondateur : `admin enroll`, `syncsave enroll`, `scan`, `push`, et un push à base périmée qui doit ouvrir un Conflit ;
   - le Verify de la 2.2, sur une copie de la sauvegarde : Service arrêté, `syncsave finish`, progression retrouvée dans Lichii, puis `syncsave status` ;
   - le spike OQ-23 sur les 25 fichiers réels ;
   - l'essai de la 2.3 sur la VM Windows de roketlab : enrôler la VM ; `scan` ; `prepare`, qui ouvre un Conflit à deux Versions ; `conflicts`, qui n'en recommande aucune ; `resolve --take` ; `history`, puis `restore` ; et aucune écriture tant qu'Eden est ouvert.
3. **Les relectures recommandées** :
   - hypothèses de la story 2.2 (Implementation Notes de son plan : orphelins `.syncsave-orphan-` jamais supprimés, causes réessayées toutes les 30 s, journaux JSON de la CLI sur la sortie d'erreur…) ;
   - hypothèses de la story 2.3 (Implementation Notes de son plan : `prepare` n'écrit que dans un dossier de titre qui existe déjà, `prepare` sans argument n'ouvre pas de session, session abandonnée après 6 h, `conflicts` liste tous les Conflits du compte, élagage toutes les heures qui garde 30 jours une Version devenue Tête…) ; correctifs F1 et F2 de la story 1.4 ; traductions anglaise et espagnole de la page, à faire relire par un locuteur ; texte de confidentialité, à faire relire par un juriste avant l'ouverture publique.
4. **Facultatif** : Winston fait un `arch-epic` pour E02, E03 (schéma du catalogue signé) et E07 (colonnes, routes, format du jeton de licence) ; Sally fait le `website-design` de la page et un `ux-epic` pour E07 (ECR-06, ECR-27).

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
