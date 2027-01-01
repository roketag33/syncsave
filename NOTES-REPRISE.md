# Notes de reprise — SyncSave

À l'attention de l'agent qui reprend le travail. Dernière mise à jour : 2026-12-28, sur le second PC de l'utilisateur. Le 2026-12-07 : PRD, architecture, UX, tickets, AGENTS.md, puis décisions déléguées, stories 1.1, 2.1 et 1.4. Le 2026-12-08 : stories 2.2 et 2.3, puis affinage de E03 à E08. Du 2026-12-08 au 2026-12-11 : toutes les stories prêtes de E03 à E08 construites, chacune avec sa revue rapide, puis une revue de suivi indépendante, et fusionnées CI verte. Ne restent que les stories que seul l'utilisateur peut débloquer (section 4). Le 2026-12-13 : mise en place sur roketlab. Le 2026-12-22 : page de téléchargement et publication signée (4.7, 4.8), Google Drive des joueurs (8.2), spike Android (10.1), le site refait en pixel art (1.5), et l'écriture des sauvegardes renforcée contre une coupure de courant (`internal/core/fsx`).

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
| Architecture (Winston) | faite, en brouillon (AD-01 à AD-24), à jour du 2026-12-22 : clés de signature dans GitHub, chemin OAuth, Android par gomobile et SAF | `arch-spine-syncsave/arch-spine-syncsave.md` |
| Expérience utilisateur (Sally) | faite, en brouillon (ECR, PARC, CONF) ; DESIGN.md v1.3.0 : le site a son propre style, « le voyage », choisi par l'utilisateur ; les applications gardent les jetons de la v1.2.0 | `ux-system-syncsave/` (`EXPERIENCE.md`, `DESIGN.md`) |
| Découpage en epics et stories (Sofia) | fait : 10 epics ; E01 à E08 affinés en 37 stories ; E10 (Android) découpé le 2026-12-22 en 7 stories ; E09 (option hébergée) pas encore découpé | `initiative-syncsave.md`, `tickets/` |
| E03 Catalogue et identité des jeux | 7/8 construites (3.1 à 3.7) ; 3.7 (2026-12-28) : jeux DS de melonDS et des cœurs melonDS de RetroArch, sur Windows et Linux, à partir de la 0.2.0 ; 3.8 (import des `.dsv`) cadrée, à construire seulement à la demande | `catalog/`, `internal/core/{adapters,catalogsign,detect,identity,romhash}`, `internal/server/catalog` |
| E04 Application de bureau | 8/8 construites (4.1 à 4.8) ; 4.7 la page de téléchargement, 4.8 la publication signée depuis GitHub (`release.yml` ; **0.1.0 publiée le 2026-12-28**, étiquette `v0.1.0`, les quatre fichiers relus et leurs empreintes vérifiées) ; Tauri 2 + React, installateurs NSIS et paquets Linux construits en CI seulement | `apps/desktop`, `packaging/{windows,linux}` |
| E05 Steam Deck en mode Jeu | 4/4 construites (5.1 à 5.4 ; 5.4 : la mise à jour depuis le plugin) ; plugin Decky jamais essayé sur un vrai Deck | `apps/decky`, `packaging/steamos` |
| E06 Consoles à firmware alternatif (muOS) | 4/4 construites (6.1 à 6.4) ; jamais essayé sur une vraie console | `internal/client/console`, `packaging/cfw/muos` |
| E07 Comptes, appareils, licences | 4/4 construites (7.1 à 7.4) ; marchand en mode test, aucune clé de production | `internal/server/{api,web,billing}`, `internal/core/licence` |
| E08 Stockage du joueur | 5/6 construites (8.1 à 8.4, 8.6) ; 8.2 (Google Drive) masquée tant que l'application OAuth de l'utilisateur manque, jamais essayée contre le vrai Google ; 8.6 refuse un stockage qui sert déjà un autre compte ; 8.5 (Dropbox) affinée, à construire | `internal/server/{credentials,blob}`, `internal/client/blobtargets` |
| E10 Application Android | 3/7 construites : spike 10.1 ; 10.4 (2026-12-28), l'application trouve les sauvegardes de melonDS, RetroArch et Eden, en lecture seule ; 10.3 (2026-12-28), une application qui crée un compte ou rejoint le sien, APK d'essai dans l'artefact `syncsave-android-debug` du workflow `android`, ouvert sur la Retroid de l'utilisateur dans la version de la 10.3 seulement ; la 10.2 (envoyer et recevoir) est la suivante | `mobile/`, `apps/android/`, `internal/core/savefs`, `.github/workflows/android.yml` |
| Story 1.5 : le site devient « le voyage » | construite et mise en ligne le 2026-12-22 ; toutes les pages du Service, dessins faits par `web/landing/art/draw.py` | `web/landing/`, `internal/server/web/server.go` |
| E01 et E02, stories 1.2, 1.3 et 2.4 | construites le 2026-12-12 et 2026-12-13 après les décisions de l'utilisateur (domaine, Polar, copie vers Google Drive), chacune avec revue rapide et revue de suivi, CI verte ; jamais lancées contre le vrai roketlab ni contre Polar | `deploy/roketlab/` (`compose.yaml`, `backup/`, `README.md`), `.github/workflows/deploy.yml`, `cmd/syncsave-server/counters.go`, `internal/server/{billing,web,telemetry}`, migrations 0014 à 0016 |
| AGENTS.md (`bmad-project-context`) | fait puis rafraîchi après le premier code (commandes de la CI, pièges) | `AGENTS.md` à la racine, importé par `CLAUDE.md` |
| Story 1.1 : page et liste d'attente | construite (`built`), CI verte ; le Verify avec Docker Compose n'a jamais tourné | `cmd/syncsave-server`, `internal/server/`, `i18n/`, `web/`, `deploy/roketlab/` |
| Story 2.1 : le Démon trouve Eden et Lichii et envoie une Version | construite (`built`), revue de suivi faite et corrigée, CI verte (Linux et Windows, run 11) ; le Verify manuel sur le PC du fondateur n'a pas tourné | `cmd/syncsave`, `internal/core/`, `internal/client/`, `internal/server/{api,blob}`, `contracts/`, `catalog/` |
| Story 1.4 : la page reflète les décisions | construite (`built`), CI verte sur la fusion (commit 1d1ed5f) ; mentions légales en attente de l'identité de l'éditeur | `web/`, `i18n/`, `internal/server/web` |
| Story 2.2 : la sauvegarde passe d'Eden à Lichii, même hors réseau | construite (`built`), revue de suivi faite (0 bloquant, 3 importants, 8 mineurs, tous corrigés), CI verte (Linux et Windows) ; le Verify manuel sur une copie de la sauvegarde du fondateur et le spike OQ-23 n'ont pas tourné | `internal/core/{engine,fsx}`, `internal/client/{daemon,procs,state}`, `cmd/syncsave` (`sync`, `finish`, `status`, `confirm`) |
| Story 2.3 : une sauvegarde reprend sur un second appareil, et un conflit garde les deux versions | construite (`built`) ; revue rapide (10 constats, 8 corrigés), puis revue de suivi indépendante (0 bloquant, 1 important, 11 mineurs, tous corrigés) ; un constat reste reporté au fondateur (section 4) ; CI verte (Linux et Windows, run 21 ; CM-1 relevé à 9, 10 tests `TestNoOverwrite` passent) ; l'essai à la main sur la VM Windows de roketlab n'a pas tourné | `internal/server/{store,api}` (migration 0004 : flux des changements, résolution, historique, élagage), `internal/client/{daemon,state,localapi}`, `cmd/syncsave` (`prepare`, `conflicts`, `resolve`, `history`, `restore`), `internal/e2e` |

**Le 2027-01-01, le Mac** (branche `mac`, à fusionner) : l'application de bureau existe pour macOS 13 ou plus récent, Apple Silicon et Intel, essayée en CI sur de vrais Mac. L'utilisateur a un Mac M3 et doit faire l'essai réel avec l'artefact `package-macos`. Décisions, sources des chemins et limites : registre, « Le 2027-01-01 : le Mac ».

Les hypothèses prises à la place de l'utilisateur sont marquées `[HYPOTHÈSE : …]` dans chaque document et dans les plans des stories. Les questions qui restent à l'utilisateur sont en section 4.

**Les écarts entre documents de la veille sont réglés** (7 états de sauvegarde, exception d'INV-16, double confirmation abandonnée). En cas d'écart nouveau, le PRD fait foi.

Le dépôt GitHub est **public** depuis le 2026-12-13 (section 4) : `roketag33/syncsave`, branche `main`. Il n'y a pas d'autre branche : les branches de travail des sous-agents sont fusionnées puis supprimées.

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
- **Le code :** fermé, dans un monorepo. Le dépôt GitHub, privé au départ, est public depuis le 2026-12-13 à sa demande (section 4) ; sans licence, le code reste fermé en droit, mais la FAQ du site dit seulement « Non » à « Le code est-il ouvert ? ».
- **Les langues :** anglais, français et espagnol.
- **La porte de validation et ses seuils sont acceptés.** Dans l'ordre :
  1. l'accord de deux fournisseurs de paiement et une recherche de marques ;
  2. une page de présentation (300 inscrits en 4 semaines, 50 précommandes) ;
  3. un prototype ;
  4. seulement ensuite, le MVP.
- **Le nom :** à changer plus tard. « SaveSync » est déjà pris sur Steam, donc « SyncSave » reste un nom de travail.

## 4. Ce qui reste à l'utilisateur

Les autres questions (prix, nom de travail, canaux de vente, second appareil de test, etc.) sont tranchées par délégation : voir le registre. Restent les faits qu'il est seul à connaître et les actes à son nom :

**Bloquent des stories :**
- **OQ-4, le domaine** : tranché le 2026-12-12, `https://syncsave.roketlab.duckdns.org` ; variable de dépôt `SYNCSAVE_SERVICE_URL` créée. **Mis en place le 2026-12-13** par l'agent, via Portainer : secrets générés sur roketlab dans `/opt/syncsave/secrets`, stack Portainer `syncsave` (id 140, environnement 3), runner `syncsave-deploy-1` ajouté à la stack `github-runners` (sans socket Docker), workflows des forks soumis à approbation. Le site répond en HTTPS. Clé d'API Portainer `github-actions-syncsave-deploy` créée par lui, secret `PORTAINER_TOKEN` et `SYNCSAVE_DEPLOY=true` posés ; premier déploiement automatique réussi (3d598ea).
- **Porte 1** : marchand tranché le 2026-12-12, **Polar** (Paddle en secours), vente sous sa micro-entreprise. Reste à lui : ouvrir le compte Polar (bac à sable puis production), poser ses clés en secrets Docker, et la recherche de marques pour le nom définitif. La 1.2 se construit en mode test.
- **OQ-5 et OQ-6, la copie hors machine** : tranché le 2026-12-12, son Google Drive par rclone, chiffré par restic. Autorisé le 2026-12-13 (scope `drive.file`) ; dépôt restic créé dans son Drive. Avant le 2027-04-01, il devra créer son propre client OAuth Google : celui que rclone partage reste en service mais sera fortement bridé à cette date (README de roketlab, hypothèses).
- **Avant d'ouvrir Google Drive aux joueurs** : le risque du lien d'accès envoyé à quelqu'un d'autre est fermé par la story 8.6 (un stockage qui sert déjà un autre compte est refusé). Restent un essai contre le vrai Google, et les journaux d'accès de Traefik : ils ne doivent pas garder le code de retour OAuth.
- **Applications OAuth Google Drive et Dropbox** (comptes développeur à son nom). Ne bloquent que les essais réels de la story 8.2 (seconde vague, OQ-9) : elle s'affine et se construit sans elles, avec de faux serveurs.

**Dépôt public depuis le 2026-12-13**, à la demande de l'utilisateur, pour que GitHub Actions ne soit plus facturé (la CI était bloquée par la facturation du dépôt privé). Aucun secret n'était dans l'historique. Ne jamais y commiter de secret ni de donnée personnelle ; les images GHCR restent privées.

**Avant une ouverture publique :**
- **OQ-31, l'identité de l'éditeur** : sa micro-entreprise (2026-12-12). Restent son nom commercial, son SIRET et un contact pour les mentions légales : obligatoire en France.
- **Les clés de production** : la clé de signature des licences existe depuis le 2026-12-13 (privée sur roketlab, publique `369ed93d082c8af3` dans `internal/core/licence/keys.json`) ; il doit en garder une copie hors de roketlab, comme de `storage-key` et `restic-password`. Les clés du catalogue (`05944e3fcaee596d`) et de la distribution (`9c98992a02657479`) existent depuis le 2026-12-22 : privées dans deux environnements GitHub protégés (`catalog`, `release`), qui attendent son approbation à chaque usage ; publiques dans le dépôt. Il a refusé une clé de secours. Il doit ranger sa copie des deux clés privées dans son gestionnaire de mots de passe, car un secret GitHub ne se relit pas.
- **Les certificats** : signature de code Windows (sinon SmartScreen avertit) ; certificat de roketlab pour les consoles sans horloge fiable (registre, story 6.1).
- **Sur roketlab** : régler `SYNCSAVE_TRUSTED_PROXIES` sur l'adresse de Traefik (registre, revue 7.3) ; le nom d'hôte de GlitchTip (reste d'OQ-28 ; le DSN est facultatif, rien n'est envoyé sans lui).

**Choix à trancher (registre des décisions) :**
- la politique de `catalog_version` (story 3.4) ;
- le mode de repli de la porte du Deck quand le Démon ne répond pas (revue 5.1) ;
- s'il faut commiter `apps/desktop/src-tauri/Cargo.lock` (la CI le résout sans `--locked` et le publie en artefact) ;
- le constat reporté de la story 2.3 : quand un envoi hors ligne avance la Tête pendant qu'un Conflit reste ouvert, `resolve` peut la faire reculer. La Version dépassée n'a jamais été proposée au choix (écart à INV-5) ; rien n'est perdu, elle reste dans l'historique et le coffre. Le corriger demande une règle du Service : un envoi qui continue un côté du Conflit fait avancer ce côté (INV-18). À corriger dans une prochaine story, ou à accepter ;
- relire les décisions déléguées et les hypothèses `[HYPOTHÈSE]` du registre, une ligne par story.

**Essais réels, qui ne bloquent pas la construction** (tout est simulé en CI) : un Steam Deck (E05 : API de Steam et de Decky, clavier, QR codes), une console muOS (E06 : script d'arrêt, `timeout` de busybox, carte FAT, mise à jour), un compte Nextcloud (E08), un Windows et un Linux réels (E04 : installateurs, démarrage avec la session, jonction de dossiers, EmuDeck).

**Son poste** : `gh` est connecté (compte roketag33, 2026-12-12) : les agents lisent la CI par `gh run list` et `gh run view --log-failed`, sans Chrome ; une exception Defender relève de son informatique, pas des agents (l'installateur publié y est bloqué aussi, voir section 6) ; « bmad setup » si `tickets.py` signale des scripts du module `method` manquants ou périmés.

## 5. Façon de travailler voulue par l'utilisateur

- **Faire le plus de choses possible sans lui.** Lancer chaque spécialiste BMad en mode headless, dans un sous-agent neuf : un spécialiste par sous-agent, comme le veut BMad. Enchaîner les phases sans attendre son feu vert.
- Toute décision de produit prise sans lui devient une **hypothèse marquée** et une **question ouverte** à lui soumettre à la fin. Ne jamais inventer de réponse aux questions qui lui reviennent.
- **Les documents sont en français.** On lui parle en français.
- **Donner un budget de temps à chaque sous-agent** et une revue légère. Les deux recherches ont pris environ 2 heures chacune, ce que l'utilisateur a trouvé trop long. Lui donner des points d'étape courts.
- **Commiter et pousser sur `main` après chaque phase**, avec une ligne `Co-Authored-By` en fin de message de commit.
- La recherche n'a pas pu lire Reddit. La voix des joueurs repose sur GitHub, des forums et Hacker News.
- **Sous-agents (consigne du 2026-12-10, qui remplace celle du 2026-12-07)** : toujours Opus, effort « medium » pour tout, revues et tâches créatives comprises, jamais « high » ni « xhigh » ; 3 ou 4 sous-agents en même temps au plus.

## 6. Prochaines étapes, dans l'ordre

**Premier essai réel, 2026-12-31 (branche `appli-bureau-voyage`, qui contient `story-10.2`).** Sur un PC sans règle Defender et la Retroid Pocket Classic de l'utilisateur : compte créé, console reliée par un code, deux parties DS envoyées par la console et reçues par le PC, identiques à l'octet près. Le sens inverse n'a tourné que dans les tests. Le cap donné par l'utilisateur ce jour-là, et ce qui manque, sont dans [`cap-simplicite-2026-12-31.md`](_bmad-output/initiative-syncsave/cap-simplicite-2026-12-31.md) : **le lire avant de choisir la suite**. Restent aussi les essais instrumentés rouges de la 10.2 (la croix ne va pas de l'en-tête à la liste des jeux ; porte ouverte en 10,01 s).

**Fait ensuite, le même jour, sur la même branche** : profils et parties de bout en bout (AD-25 : Service, Démon, PC, console), réception d'une première sauvegarde sur un appareil neuf, 79 fiches d'émulateurs, émulateurs portables, choix entre deux parties sur la console. **Reste** : fusionner dans `main` quand le CI et `android` sont verts (le Service déploie alors la migration 0018, sans laquelle les profils ne marchent pas pour de vrai), installer les nouvelles versions sur le PC et la console, rejouer les deux sens.

**À reprendre en premier (2026-12-28) : la même partie DS sur la Retroid et sur un PC, avec melonDS des deux côtés.** L'utilisateur veut que SyncSave fasse le passage, jamais une copie à la main.

- **Sa console** : Retroid Pocket Classic, Android 14, arm64, écran 1240x1080, melonDS 2.0.1 au réglage d'usine (`.sav` à côté des ROM, dans `ROMs/nds`). L'APK de la 10.3 y est installé et s'y ouvre ; l'écran d'appairage reçoit un code du vrai Service. Aucun compte n'y a été créé. Deux de ses ROM sont des copies modifiées : leur empreinte diffère de l'original, donc il faut le même fichier sur le PC, ou la question « est-ce le même jeu ? » proposée dans le plan de la 10.4 (elle change AD-08, à décider avant la 10.2).
- **Story 10.4** (trouver les sauvegardes, en lecture seule) : fusionnée, `android` 52331392740 et `ci` 52331398984 verts sur `f34472b`. Seuls de faux émulateurs ont servi : **l'APK reste à essayer sur la console** (« Trouver mes jeux », melonDS, dossier `ROMs`).
- **Story 10.2** (envoyer et recevoir) : affinée, c'est la suite. melonDS reste en mémoire après la partie sans être « arrêté » : elle doit prouver que la partie est fermée avant d'écrire. `[DÉCISION DÉLÉGUÉE 2026-12-28]` Elle se construit sans changer AD-08 : d'ici là, il faut la même copie du jeu sur le PC et sur la console ; la question « est-ce le même jeu ? » est une story à part, à affiner après la 10.2.
- **PC** : la 0.1.0 publiée ne connaît pas la DS ; il faut la **0.2.0** (le code est en `0.2.0-dev`), que l'utilisateur approuve dans GitHub.
- **Second essai réel, 2026-12-31, sur `main`** (PC de l'utilisateur, sans règle Defender, et sa Retroid Pocket Classic) :
  - serveur mis à jour (migration 0018, `/v1/library`) ; deux envois d'image refusés par GHCR (« unknown blob »), passé au troisième ; `push-image.sh` continue désormais tant qu'un envoi avance ;
  - PC : démarrage avec la session sans fenêtre ; de 255 à 67 Mo en moins d'une minute ; la croix la ferme, une relance la rouvre. L'assistant d'installation non terminé la gardait en mémoire et taisait les Conflits : corrigé ;
  - PC vers console : reçue par le travail de fond 20 secondes après le retour du Wi-Fi, SyncSave jamais ouvert, melonDS arrêté, identique au bit près (faux jeu « Essai SyncSave ») ;
  - console vers PC : une vraie partie, identique au bit près ;
  - restent à l'utilisateur : ses deux Conflits Eden et Lichii, et la fin de l'installation guidée.
- **0.2.0 publiée le 2026-12-31**, approuvée par l'utilisateur ; son PC s'est mis à jour par l'application elle-même en 17 secondes, compte et sauvegardes intacts. Console vers PC prouvé avec la nouvelle version, SyncSave fermé, identique au bit près.
- **0.3.0 publiée le 2027-01-01**, Android compris, signée par la clé que l'utilisateur a créée et gardée dans son gestionnaire de mots de passe ; empreinte publique dans `packaging/keys/android.sha256`. Son PC s'est mis à jour seul, fenêtre fermée, 88 secondes après avoir vu la version.
- **Retroid passée à l'application officielle** (`app.syncsave`) : essai désappairé puis désinstallé, console reliée, dossier `ROMs/nds` autorisé, trois jeux reconnus, « Tout est à jour » sans Conflit, sauvegardes inchangées à l'octet près. La première mise à jour de l'application Android depuis elle-même reste à voir sur cette console, à la prochaine version.
- **0.4.0 publiée le 2027-01-01** : une sauvegarde faite en jeu part du PC sans attendre la fermeture de l'émulateur ; sous Windows, petit message dans le jeu, raccourci Ctrl+Maj+S et rappel après 45 minutes. Le PC de l'utilisateur s'est mis à jour seul en 81 secondes, sauvegardes inchangées. Pas encore vu avec un vrai émulateur ; un jeu en plein écran exclusif peut cacher le message.
- **0.5.0 prête sur la branche `version-0.5.0`, pas encore fusionnée** : parcours joueur, jeu, sauvegarde sur PC, Mac et Android, nom demandé à la création ; application pour Mac ; installateur Windows qui attend un fichier tenu et remet l'ancienne version s'il abandonne ; état local relu par une version plus ancienne.
- **Mac essayé sur un vrai Mac le 2027-01-01** (Apple M3, macOS 26.6, 0.4.0 d'essai non publiée, melonDS 1.1, faux jeu) : premier blocage levé par le joueur, application lancée depuis Applications, appareil relié, melonDS trouvé tout seul, sauvegarde de la Retroid reçue et sauvegarde du Mac envoyée en une dizaine de secondes, sans Conflit. macOS demande l'accès à Documents à la fermeture du premier jeu, fenêtre fermée : la synchro attend la réponse, sans limite de temps, et reprend 2 secondes après. Restent à voir : la mise à jour par l'application elle-même, et si macOS redemande l'accès après elle (signature ad hoc).
- **Message à GameTDB, pas encore envoyé** (2027-01-01) : leur FAQ permet les images dans un logiciel, avec un lien et un message qui présente le projet ; elle ne dit rien d'un logiciel payant. L'utilisateur l'envoie lui-même par leur page de contact, qui demande un code recopié à la main. La 0.5.0 peut sortir avec le lien seul ; avoir leur réponse avant d'ouvrir les ventes. Un refus se traite en retirant `gametdb` de `cover_sources` dans le catalogue signé.
- **À surveiller** : le 2026-12-31, une fois, SyncSave est resté sur un écran vide plus d'une minute sur l'émulateur Android 11, juste après l'accord d'installer (Android ferme alors l'application). Pas revu en huit essais, dont quatre séries complètes ; cause inconnue. `apps/android/ci/app.sh` relève désormais les fils de l'application quand un bouton n'apparaît pas.
- **Reste à faire** : l'utilisateur tranche ses deux Conflits Eden et Lichii et finit l'installation guidée de son PC ; le faux jeu « Essai SyncSave » est retiré des appareils, sa ligne reste dans le compte, faute de pouvoir y supprimer un jeu ; supprimer les branches `diag-android11-1` à `-4`.
- **Trois relectures de sûreté le 2026-12-31** : dix, neuf puis cinq façons de perdre ou de mélanger des parties, toutes corrigées avec un essai (`internal/client/daemon/safety_test.go`) ; la dernière n'a plus rien trouvé de bloquant. Une correction de sûreté se relit : les deux premières en avaient ouvert d'autres.
- **Le PC géré par son entreprise refuse SyncSave** : le 2026-12-28, l'installateur publié 0.1.0, lancé normalement, a été bloqué par la règle Defender ASR 01443614. Ne pas contourner. L'utilisateur essaiera sur un autre PC. `adb` de Google (signé) fonctionne sur le PC géré.

Fait du 2026-12-07 au 2026-12-11 : PRD, architecture, UX, tickets, AGENTS.md, décisions déléguées ; stories 1.1, 1.4, 2.1 à 2.3 ; affinage de E03 à E08 ; construction de toutes les stories prêtes de E03 à E08, chacune avec revue rapide, revue de suivi indépendante en effort medium, et CI verte. `uv run _bmad/method/scripts/tickets.py next` ne propose plus rien à construire. Il reste :

1. **Faire essayer la 0.1.0** à l'utilisateur sur ses vrais appareils (jamais fait), corriger, puis publier la suivante : changer la version, CI verte, `gh workflow run release -R roketag33/syncsave --ref main -f version=X.Y.Z`, et il approuve dans GitHub (les fichiers préparés expirent au bout de 7 jours). Ensuite : le retour arrière de muOS si un nouveau binaire plante, la 8.5 (Dropbox), la story Android 10.2, l'étude DS/3DS (`etude-homebrew-ds-dsi-3ds.md`), puis E09 si la page montre une demande (OQ-9). Restent aussi les Verify des stories 1.3, 2.4 et 1.2 sur le vrai serveur.
2. **Les Verify manuels jamais lancés**, sur une machine qui a Docker et peut exécuter les binaires, puis sur le vrai matériel (section 4) :
   - la pile `deploy/roketlab/compose.dev.yaml` (page, migrations 0001 à 0013, volume des blobs en écriture pour l'utilisateur nonroot) ;
   - sur le PC du fondateur : installer l'application de bureau, faire la mise en route, synchroniser Eden et Lichii, provoquer un Conflit et le trancher ; le spike OQ-23 sur les 25 fichiers réels ;
   - le Deck, la console muOS et Nextcloud, avec les points listés dans le registre pour chaque story.
3. **Les relectures recommandées** : le registre des décisions et ses hypothèses ; traductions anglaise et espagnole, à faire relire par un locuteur ; texte de confidentialité, à faire relire par un juriste avant l'ouverture publique ; textes provisoires des variantes « Remboursée » et « Non vérifiable » de l'écran de licence suspendue (ECR-27).
4. **Facultatif** : une image d'aperçu pour les liens du site partagés dans les communautés ; un `ux-epic` pour E07 (ECR-06, ECR-27) ; une rétrospective par epic (`bmad-retrospective`).
5. **Ménage local** : les worktrees de sous-agents sous `.claude/worktrees/` dont la branche est fusionnée peuvent être supprimés.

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
