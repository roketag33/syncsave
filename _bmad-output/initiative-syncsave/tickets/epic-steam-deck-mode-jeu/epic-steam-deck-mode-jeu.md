---
type: epic
title: "Steam Deck en mode Jeu"
parent: initiative-syncsave
covers: [E05, CAP-6]
okrs: [OKR-3, OKR-4, OKR-5]
invariants: [INV-3, INV-5, INV-7, INV-9, INV-13, INV-15, INV-16, INV-18, INV-20]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: []
refined: true
risk: high
---

# Steam Deck en mode Jeu

## Description

Un plugin Decky gratuit qui pilote le Démon : porte avant le lancement, envoi après la sortie, rattrapage au réveil, conflits et historique à la manette ; la licence s'achète sur le site `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-3]` ([PRD, E05](../../prd-syncsave/prd-syncsave.md#e05-steam-deck-en-mode-jeu)). Le plugin est un client de l'API locale (AD-03) : TypeScript pour l'interface, backend Python, dans `apps/decky` ; le Démon tourne en service systemd utilisateur, hors Flatpak, empaqueté dans `packaging/steamos` (OQ-20 `[DÉCISION DÉLÉGUÉE 2026-12-07]`, AD-17, AD-24). Tout se construit et se vérifie sans Steam Deck : un Steam simulé (faux événements de lancement, de sortie et de reprise, fausse arborescence `~/.steam`) porte les tests Linux de l'intégration continue ; l'essai sur un vrai Steam Deck, qui remplace le spike d'OQ-20, devient un contrôle manuel différé, fait par le fondateur.

## Outcome

Un joueur qui lance un jeu émulé depuis un raccourci non-Steam en mode Jeu démarre sur la dernière version, sans quitter le mode Jeu, et sa partie part vers ses autres appareils après la sortie ou au réveil.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | sessions comptées par le Démon de `prepare` à `finish` (E05-REQ-27), rapports anonymes consentis (INV-19) | 5.1 |
| OKR-4 | délai d'envoi p95, réseau présent | — | 60 s | 15 s | 5 s | durée monotone de la sortie à l'acceptation par le Service ; mesure interrompue par une veille écartée (E05-REQ-28) | 5.1 |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone de la première ouverture du plugin à la première synchro réussie (E05-REQ-61) ; mesure de bout en bout tenue par E04 | 5.2 |

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-3 — Jamais d'écrasement non envoyé** (hérité ; une sortie hors réseau laisse la Version locale en attente).
- **INV-5 — Choix du joueur** (hérité ; aucune version présélectionnée à la manette).
- **INV-7 — Copie avant écriture** (hérité ; un choix ou une restauration archive la version locale).
- **INV-9 — Échec visible** (hérité ; un échec à la sortie ou au rattrapage se voit en mode Jeu).
- **INV-13 — Trois langues** (hérité).
- **INV-15 — Licence jamais otage** (hérité ; la récupération reste à la manette).
- **INV-16 — Aucune horloge d'appareil** (hérité ; durées en horloge monotone, veille comprise).
- **INV-18 — Choix reporté** (hérité ; B lance le jeu avec la version du Deck).
- **INV-20 — Aucun mot de passe SyncSave** (hérité ; appairage par code au clavier Steam).

## Requirements

Démon et plugin sur le Steam Deck (AD-03, AD-24, OQ-20) :

- **E05-REQ-01 — Service utilisateur :** Le paquet SteamOS doit faire tourner le Démon en service systemd utilisateur, hors Flatpak.
- **E05-REQ-02 — Démarrage avec la session :** WHEN la session de l'utilisateur du Steam Deck démarre, systemd doit lancer le Démon.
- **E05-REQ-03 — Relance :** IF le Démon s'arrête sur une erreur, THEN systemd doit le relancer.
- **E05-REQ-04 — Installation par le plugin :** WHEN le plugin démarre sans Démon installé, le plugin doit installer le Démon qu'il embarque et activer son service utilisateur. `[HYPOTHÈSE]`
- **E05-REQ-05 — Un seul Démon :** IF un Démon tient déjà l'état local, comme celui de l'application de bureau, THEN le plugin doit utiliser ce Démon sans en lancer un second.
- **E05-REQ-06 — Client de l'API locale :** Le plugin doit passer par l'API locale du Démon pour chaque opération, sans lire ni écrire une sauvegarde.
- **E05-REQ-07 — Démon injoignable :** IF l'API locale du Démon ne répond pas, THEN le plugin doit signaler l'échec et laisser le jeu démarrer.
- **E05-REQ-08 — Archive du plugin :** La construction doit produire une archive du plugin installable par l'installation manuelle de Decky Loader. `[HYPOTHÈSE : AD-24 laissait le canal à E05]`
- **E05-REQ-09 — Langue :** Le plugin doit présenter chaque texte dans la langue de Steam, en anglais, en français ou en espagnol, l'anglais à défaut.

Raccourci, porte et sortie (AD-17, ECR-32) :

- **E05-REQ-10 — Raccourci relié :** WHEN un raccourci non-Steam est lancé, le Démon doit trouver son Adaptateur d'après la commande du raccourci et le catalogue.
- **E05-REQ-11 — Identité de session :** Le plugin doit identifier chaque session par le gameID 64 bits du raccourci, jamais par `unAppID`.
- **E05-REQ-12 — Raccourci non relié :** IF le Démon ne relie le raccourci à aucun Adaptateur, THEN le plugin doit laisser le jeu démarrer sans porte.
- **E05-REQ-13 — Porte au lancement :** WHEN un raccourci relié est lancé, le plugin doit appeler `prepare` pour son Adaptateur au signal de lancement de Steam.
- **E05-REQ-14 — Porte bornée :** Le plugin doit laisser démarrer le jeu au plus 10 secondes après le signal de lancement.
- **E05-REQ-15 — Porte rapide :** WHEN `prepare` répond en moins d'une seconde, le plugin ne doit afficher aucun message.
- **E05-REQ-16 — Porte lente :** WHILE `prepare` dure plus d'une seconde, le plugin doit afficher la modale `gate.fetching`.
- **E05-REQ-17 — Lancement hors ligne :** IF `prepare` rend la Liaison `unverified`, THEN le plugin doit afficher le toast `gate.offline`.
- **E05-REQ-18 — Choix non fait :** IF le joueur n'a choisi aucune version d'un Conflit trouvé à la porte, THEN le plugin doit lancer le jeu avec la version du Deck.
- **E05-REQ-19 — Conflit gardé :** WHEN le jeu démarre sans choix sur un Conflit, le Démon doit garder ce Conflit ouvert.
- **E05-REQ-20 — Mode de repli :** IF Steam ne permet pas de retarder le lancement, THEN le plugin doit appeler `prepare` sans bloquer et montrer un Conflit à la sortie. `[DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-4]`
- **E05-REQ-21 — Envoi à la sortie :** WHEN Steam signale la fin d'un raccourci relié, le plugin doit appeler `finish` pour son Adaptateur.
- **E05-REQ-22 — Bouton Steam :** WHEN le joueur quitte le jeu par le bouton Steam, le plugin doit appeler `finish` pour son Adaptateur.
- **E05-REQ-23 — Sortie en double :** IF le Démon a déjà envoyé la Version à la fin de l'émulateur, THEN le `finish` du plugin ne doit créer aucune autre Version.
- **E05-REQ-24 — Aucun script enveloppe :** Le plugin ne doit dépendre d'aucun script enveloppe autour de la commande du jeu.

Rattrapage, retours et mesures (AD-16, AD-17, ECR-35) :

- **E05-REQ-25 — Rattrapage au réveil :** WHEN Steam signale la reprise après une veille, le plugin doit demander au Démon une synchronisation.
- **E05-REQ-26 — Rattrapage au retour du réseau :** WHEN le réseau revient, le Démon doit envoyer chaque Version en attente sans action du joueur.
- **E05-REQ-27 (OKR-3) — Session comptée :** WHEN un raccourci relié passe par `prepare` puis `finish`, le Démon doit enregistrer une session de jeu de cet Adaptateur.
- **E05-REQ-28 (OKR-4) — Veille pendant la mesure :** IF une veille survient entre la sortie et l'acceptation par le Service, THEN le Démon doit marquer « interrompue » la mesure du délai d'envoi. `[HYPOTHÈSE]`
- **E05-REQ-29 — Toast du rattrapage :** WHEN un rattrapage envoie des Versions, le plugin doit afficher un toast qui en donne le nombre.
- **E05-REQ-30 — Toast d'échec :** IF un envoi à la sortie ou un rattrapage échoue, THEN le plugin doit afficher un toast d'échec.
- **E05-REQ-31 — Conflit à l'envoi :** WHEN un envoi finit en Conflit, le plugin doit afficher le toast qui annonce le choix au prochain lancement.
- **E05-REQ-32 — Succès silencieux :** WHEN un envoi à la sortie réussit en moins de 30 secondes, le plugin ne doit afficher aucun toast. `[HYPOTHÈSE de l'UX, ECR-35]`

Panneau, appairage, conflits et historique à la manette (ECR-30, ECR-31, ECR-33, ECR-34) :

- **E05-REQ-33 — État global :** Le panneau Decky doit afficher l'état global de la synchro, avec une icône et un mot.
- **E05-REQ-34 — Jeux récents :** Le panneau doit lister au plus 5 jeux récents avec l'état de chacun.
- **E05-REQ-35 — Tous les jeux :** Le panneau doit offrir l'entrée « Tous les jeux » vers chaque Sauvegarde du Deck.
- **E05-REQ-36 — Synchroniser maintenant :** WHEN le joueur active « Synchroniser maintenant » ou appuie sur X dans le panneau, le plugin doit lancer une synchronisation. `[HYPOTHÈSE de l'UX pour X]`
- **E05-REQ-37 — À trancher :** WHILE des Conflits sont ouverts, le panneau doit afficher l'entrée « À trancher » avec leur nombre.
- **E05-REQ-38 — Échec dans le panneau :** WHILE une Sauvegarde est en échec, le panneau doit afficher sa cause.
- **E05-REQ-39 — Deux niveaux :** Le plugin doit garder au plus deux niveaux d'écran sous le panneau.
- **E05-REQ-40 — Retour par B :** WHEN le joueur appuie sur B, le plugin doit remonter d'un niveau.
- **E05-REQ-41 — Manette seule :** Le plugin doit permettre chaque action à la manette, sans écran tactile.
- **E05-REQ-42 — Taille du texte :** Le plugin ne doit afficher aucun texte sous 16 px.
- **E05-REQ-43 — Deux voies sans compte :** WHILE le Deck n'a pas de compte, le plugin doit proposer seulement de rejoindre un compte ou de commencer sur cet appareil.
- **E05-REQ-44 — Rejoindre :** WHEN le joueur choisit de rejoindre un compte, le plugin doit afficher le Code d'appairage remis par le Démon.
- **E05-REQ-45 — Commencer :** WHEN le joueur choisit de commencer sur cet appareil, le plugin doit faire créer le compte par le Démon, sans saisie.
- **E05-REQ-46 — Code au clavier Steam :** WHEN un joueur d'un Deck relié saisit au clavier Steam le code d'un autre appareil, le plugin doit le transmettre au Démon.
- **E05-REQ-47 — Déjà relié :** IF le Démon du Deck a déjà un compte, THEN le plugin ne doit demander aucun appairage.
- **E05-REQ-48 — Conflit avant le jeu :** WHEN la porte trouve un Conflit, le plugin doit afficher la modale de conflit avant de lancer le jeu.
- **E05-REQ-49 — Deux cartes égales :** La modale de conflit doit montrer les deux versions côte à côte, sans version présélectionnée ni recommandée.
- **E05-REQ-50 — Lignes de la carte :** Chaque carte de version doit montrer l'origine, l'émulateur, la dernière session, l'état d'envoi, la date de l'appareil et la taille.
- **E05-REQ-51 — Horloge douteuse :** IF une version porte l'indicateur « horloge douteuse », THEN sa carte doit afficher `conflict.clock_warning` à côté de la date.
- **E05-REQ-52 — Rassurer :** La modale de conflit doit afficher `conflict.reassure`.
- **E05-REQ-53 — Maintien de A :** WHEN le joueur maintient A 800 ms sur une carte, le plugin doit faire reprendre cette version par le Démon.
- **E05-REQ-54 — Relâcher annule :** IF le joueur relâche A avant 800 ms, THEN le plugin ne doit choisir aucune version.
- **E05-REQ-55 — Plus tard :** WHEN le joueur appuie sur B dans la modale de conflit, le plugin doit lancer le jeu sans choix sur ce Conflit.
- **E05-REQ-56 — Choix confirmé :** WHEN le Démon a repris la version choisie, le plugin doit afficher le toast `conflict.done`.
- **E05-REQ-57 — Un conflit à la fois :** Le plugin doit présenter les Conflits un par un, sans action groupée. `[DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-9]`
- **E05-REQ-58 — Appui simple :** WHERE le joueur a choisi l'appui simple dans les réglages du plugin, le plugin doit accepter un appui sur A au lieu du maintien. `[HYPOTHÈSE : réglage logé dans « Appareil et compte »]`
- **E05-REQ-59 — Historique :** WHEN le joueur ouvre l'historique d'un jeu, le plugin doit lister ses Versions dans l'ordre de réception par le Service.
- **E05-REQ-60 — Restauration :** WHEN le joueur maintient A 800 ms sur une Version de l'historique, le plugin doit la faire restaurer par le Démon.
- **E05-REQ-61 (OKR-5) — Première synchro :** WHEN la première synchro réussit sur le Deck, le Démon doit enregistrer en horloge monotone la durée depuis la première ouverture du plugin. `[HYPOTHÈSE : même mesure que celle d'E04]`

Licence et compte à la manette (ECR-27, ECR-06, OQ-3) :

- **E05-REQ-62 — Envoi suspendu affiché :** WHILE le Démon expose une suspension de l'envoi pour la licence, le plugin doit afficher l'écran de licence avec le texte de cette cause.
- **E05-REQ-63 — Validité hors ligne silencieuse :** WHILE le jeton de licence reste valide hors ligne, le plugin ne doit afficher aucun message de licence.
- **E05-REQ-64 — Acheter sur le site :** WHEN le joueur choisit « Acheter la licence », le plugin doit afficher l'adresse de la page d'achat et son QR code.
- **E05-REQ-65 — Aucun achat dans le plugin :** Le plugin ne doit offrir aucun paiement ni aucune saisie de moyen de paiement.
- **E05-REQ-66 — Récupérer mes sauvegardes :** WHEN le joueur choisit « Récupérer mes sauvegardes », le plugin doit faire écrire par le Démon la Tête de chaque Sauvegarde sur le Deck.
- **E05-REQ-67 — Jeux toujours jouables :** WHILE l'envoi est suspendu pour la licence, le plugin doit garder la porte de lancement, l'historique et la restauration.
- **E05-REQ-68 — Essai restant :** WHILE la licence est en essai, l'écran « Appareil et compte » doit afficher les jours d'essai restants comptés par le Service.
- **E05-REQ-69 — Espace compte :** WHEN le joueur demande l'espace compte, le plugin doit afficher le lien d'accès à usage unique remis par le Démon et son QR code.

Mise à jour (AD-24 ; story 5.4, ajoutée le 2026-12-22) :

- **E05-REQ-70 — Nouvelle version annoncée :** WHEN le joueur ouvre le panneau et qu'une version plus récente est publiée, le plugin doit afficher cette version et proposer la mise à jour.
- **E05-REQ-71 — Mise à jour depuis le panneau :** WHEN le joueur choisit « Mettre à jour », le plugin doit faire installer la version par le Démon, en afficher l'avancement, puis afficher la nouvelle version une fois le Démon relancé.
- **E05-REQ-72 — Sur demande seulement :** Le plugin ne doit installer la version publiée d'un Démon que sur un geste du joueur.
- **E05-REQ-73 — Jamais pendant un jeu ni une écriture :** WHILE un jeu tourne ou qu'une sauvegarde s'écrit, ni le plugin ni le Démon ne doivent remplacer le Démon du Deck.
- **E05-REQ-74 — Échec de mise à jour visible :** IF une mise à jour est refusée ou échoue, THEN le plugin doit en afficher la cause et garder la version en place (INV-9).
- **E05-REQ-75 — Démon du plugin plus récent :** WHEN le plugin démarre avec un Démon plus récent que celui installé, le plugin doit remplacer le Démon installé d'un seul renommage, puis le relancer.
- **E05-REQ-76 — Jamais vers une version plus ancienne :** Le plugin ne doit jamais remplacer un Démon plus récent, de même version, de version illisible ou d'une autre installation.
- **E05-REQ-77 — Retour à l'ancien Démon :** IF le nouveau Démon ne démarre pas, THEN le plugin doit remettre l'ancien, le relancer et le dire dans le panneau.
- **E05-REQ-78 — Plugin plus ancien que la version publiée :** WHEN la version publiée est plus récente que celle du plugin, le panneau doit le dire et afficher l'adresse courte de la page de téléchargement.
- **E05-REQ-79 — Versions voisines :** IF le plugin et le Démon sont de versions différentes, THEN le plugin doit garder ses fonctions et dire simplement ce qui manque.

## Story Coverage Matrix

Ordre de construction : 5.1, 5.2, 5.3, 5.4 (une voie de code : Démon et paquet SteamOS, puis `apps/decky`).

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **5.1** | Un jeu lancé en mode Jeu démarre sur la dernière version et l'envoie après la sortie ou au réveil : service systemd utilisateur, plugin installable, raccourci relié, porte, sortie, rattrapage, toasts | E05-REQ-01 à E05-REQ-32 | INV-3, INV-9, INV-13, INV-16, INV-18 | OKR-3, OKR-4 |
| **5.2** | Le joueur appaire le Deck, tranche un conflit et restaure une version à la manette : panneau, appairage, modale de conflit, historique | E05-REQ-33 à E05-REQ-61 | INV-5, INV-7, INV-9, INV-13, INV-16, INV-18, INV-20 | OKR-5 |
| **5.3** | Sans licence valable, le joueur voit pourquoi l'envoi s'arrête et récupère ses sauvegardes à la manette ; achat et espace compte par QR code | E05-REQ-62 à E05-REQ-69 | INV-13, INV-15, INV-16 | — |
| **5.4** | Le joueur met SyncSave à jour depuis le panneau ; un plugin plus récent apporte son Démon ; l'adresse de téléchargement pour le plugin lui-même | E05-REQ-70 à E05-REQ-79 | INV-3, INV-9, INV-13, INV-16 | — |

## Done when

- Dans l'intégration continue Linux, avec un Steam simulé et un Service de test : un faux lancement de raccourci non-Steam fait récupérer la dernière Version avant le jeu, une fausse sortie l'envoie, et une sortie hors réseau suivie d'un faux réveil l'envoie au retour du réseau (OKR-3, OKR-4, INV-3).
- Dans l'intégration continue, le fichier d'unité systemd du paquet SteamOS passe `systemd-analyze verify`, et la fausse arborescence `~/.steam` relie chaque raccourci de test à son Adaptateur ou à aucun.
- Dans l'intégration continue, les tests de l'interface du plugin tranchent un Conflit par maintien de A ; B lance le jeu et laisse le Conflit ouvert (INV-5, INV-18) ; chaque texte existe en anglais, en français et en espagnol (INV-13).
- Dans l'intégration continue, une licence d'essai terminé suspend l'envoi et laisse « Récupérer mes sauvegardes » écrire les Têtes sur le Deck simulé (INV-15).
- Dans l'intégration continue, sous un vrai systemd utilisateur, le Démon installé par le plugin passe de la version N à la version N+1 depuis le backend du panneau, puis par un plugin plus récent, et l'ancien revient si le nouveau ne démarre pas.
- Contrôle manuel différé, par le fondateur sur un Steam Deck physique : un raccourci non-Steam démarre sur la version du PC ; une sortie par le bouton Steam envoie la Version ; après une veille, l'envoi part au retour du Wi-Fi ; un conflit se tranche à la manette par maintien de A (PRD, Fait quand). Ce contrôle remplace le spike d'OQ-20 et fixe le choix entre la porte bloquante et le mode de repli.

## Boundaries

- Non-goal : interface de bureau (E04 la sert aussi en mode Bureau du Deck).
- Non-goal : saisie d'une clé de licence à la manette ; la clé passe par l'espace compte web (EXPERIENCE.md, Modèles de composants) `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-26]`.
- Non-goal : renommer ou retirer un appareil à la manette ; le bureau (ECR-21) et l'espace compte web (ECR-06) le font `[HYPOTHÈSE]`.
- Non-goal : publication dans la boutique de plugins de Decky ; elle demande un dépôt public au nom de l'éditeur (OQ-31) et reste un geste du fondateur après la V1 `[HYPOTHÈSE]`.
- Non-goal : save states et réglages des émulateurs (INV-1, INV-2).
- Touch point : Démon Linux, distribution signée et mise à jour des clients (AD-24) — consommés ; owner : epic-application-de-bureau (4.1).
- Touch point : Adaptateurs de la liste de départ, emplacements Linux, Flatpak et EmuDeck (E03-REQ-57) — consommés ; owner : epic-catalogue-et-identite-des-jeux (3.4).
- Touch point : création du compte, appairage par code, cause de suspension de licence, lien d'achat, lien d'accès à l'espace compte — consommés par l'API locale ; owner : epic-comptes-appareils-licences (7.1, 7.2, 7.4, 7.3).
- Touch point : Steam et Decky Loader (événements de lancement, de sortie et de reprise) — lus ; owners : Valve, communauté Decky.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E05 (notes « Saved for this epic ») ; Invariants ; Parcours UJ-6 ; Décisions reportées et risques, OQ-20
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-03, AD-16, AD-17, AD-22, AD-24 ; Réponses aux questions techniques du PRD (OQ-20) ; États d'une Sauvegarde sur un Appareil ; Monorepo
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#decky-e05
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-06--steam-deck-en-mode-jeu--porte-partie-veille
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-de-licence
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- contract — contracts/localapi/localapi-v1.yaml
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Technique ; Le 2026-12-08 : la V1 sans l'utilisateur

## Notes

- Open question: OQ-20 — API Decky : sortie par le bouton Steam, accroche au réveil ; spike sur Steam Deck. (E05) → Résolu en partie le 2026-12-07 [DÉCISION DÉLÉGUÉE] : approche de l'architecture retenue, `prepare` à `RegisterForGameActionStart`, `finish` à `RegisterForAppLifetimeNotifications`, Démon en service systemd utilisateur hors Flatpak, rattrapage au réveil par l'événement de reprise de Steam s'il existe, sinon par le Démon au retour du réseau. Le spike sur Steam Deck fixe le détail. → Mis à jour le 2026-12-08 : voir la décision sur le Steam simulé.
- Open question: Le spike OQ-20 demande un Steam Deck physique : à fournir par l'utilisateur (voir OQ-7). (utilisateur) → Toujours ouvert au 2026-12-08 : le Steam Deck reste à fournir par l'utilisateur, mais il ne bloque plus la construction ; il sert au contrôle manuel différé du Done when.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Plugin Decky gratuit, licence achetée sur le site (OQ-3) ; propositions de l'UX pour la manette retenues (UXQ-4 à UXQ-10), sans action groupée sur les conflits (UXQ-9).
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Porte d'epic levée : `after: [epic-synchro-switch-sur-pc]` devient `after: []`. La seule story restante de E02, la 2.4 (déploiement sur roketlab), attend un domaine que seul l'utilisateur peut choisir (OQ-4) ; E03 et E07 ont été levés pour la même raison le 2026-12-08. Les dépendances restent au niveau des stories : 5.1 après 4.1 et 3.4, 5.2 après 5.1 et 7.1, 5.3 après 5.2, 7.2, 7.4 et 7.3.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Le spike d'OQ-20 sur un Steam Deck physique ne bloque plus la construction : les stories se construisent et se testent avec un Steam simulé (faux `SteamClient` qui émet lancement, sortie et reprise ; fausse arborescence `~/.steam` avec `shortcuts.vdf`), dans les tests Linux de l'intégration continue. L'essai sur un vrai Deck devient un contrôle manuel différé, noté dans le Done when et le Verify de chaque story, que le fondateur fera. L'inconnue de l'entrée 1 est levée pour cette raison, et les stories passent à `hitl: false`, sans `plan_checkpoint`.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Les deux modes de la porte (porte bloquante, mode de repli d'ECR-32) se construisent tous les deux, derrière une seule détection ; l'essai sur Deck dit lequel sert. Ainsi le résultat du spike ne change aucun code à écrire, seulement le mode actif.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupage en trois stories, ids gardés : 5.1 garde la porte, la sortie et le rattrapage, avec leurs toasts (ECR-32, ECR-35) ; 5.2 garde le panneau, l'appairage, les conflits et l'historique (ECR-30, ECR-31, ECR-33, ECR-34) ; l'id neuf 3 prend la licence et l'espace compte à la manette (ECR-27, ECR-06), parce qu'ils attendent 7.2, 7.4 et 7.3, la fin de E07 ; les mettre dans 5.2 l'aurait retardée d'autant. Les dépendances que d'autres epics poseraient sur « 5.1 » ou « 5.2 » restent justes.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Pas de `prd-epic` ni d'`ux-epic` : le PRD (E05, notes « Saved for this epic »), OQ-20 tranchée, AD-03, AD-16, AD-17, AD-24 et l'UX (ECR-30 à ECR-35, PARC-06, PARC-07, Résolution des conflits) fixent le fonctionnement et les cas d'échec ; les trous restants sont des `[HYPOTHÈSE]` listées ici. Recommandation non bloquante, en chat neuf : Winston (`arch-epic` E05) pour le contrat entre le plugin et le Démon (opération qui relie un raccourci à un Adaptateur, signal de veille) ; sans lui, la story 5.1 fixe ces opérations dans `contracts/localapi/localapi-v1.yaml`.
- Assumption: Le plugin embarque le Démon `linux/amd64` et l'installe avec son unité systemd utilisateur si aucun Démon n'est présent ; avec l'application de bureau, les deux partagent l'état local `$XDG_STATE_HOME/syncsave` et le verrou d'AD-03, et le Deck n'est appairé qu'une fois (ECR-31). `[HYPOTHÈSE]`
- Assumption: Le backend Python du plugin tourne sans le drapeau `root` de Decky, en utilisateur du Deck, et pilote le service par `systemctl --user`. `[HYPOTHÈSE]`
- Assumption: Le Démon relie un raccourci à un Adaptateur en lisant `shortcuts.vdf` sous `~/.steam/steam/userdata/*/config/` et en comparant la commande et les options de lancement aux exécutables déclarés par le catalogue (Flatpak, EmuDeck, AppImage) ; un raccourci non relié n'a ni porte ni envoi par le plugin, l'envoi par la fin du processus de l'émulateur restant celui de E02. `[HYPOTHÈSE]`
- Assumption: La porte bloquante retarde le jeu par le signal `RegisterForGameActionStart` ; si ce signal ne donne aucun moyen d'attendre, la détection passe en mode de repli (UXQ-4). `[HYPOTHÈSE]`
- Assumption: Le réveil se voit de deux façons : l'événement de reprise de Steam côté plugin (`RegisterForOnResumeFromSuspend` ou son équivalent), et côté Démon un écart entre horloge de démarrage et horloge monotone, qui ne compte pas la veille ; la nouvelle tentative de la file toutes les 30 s, construite en E02, couvre le retour du réseau. `[HYPOTHÈSE]`
- Assumption: Une veille pendant la mesure du délai d'envoi rend la mesure « interrompue », comme un redémarrage (AD-16) ; elle sort du calcul d'OKR-4, qui vaut « réseau présent ». `[HYPOTHÈSE]`
- Assumption: Distribution du plugin au MVP par installation manuelle dans Decky Loader (archive publiée avec les binaires des clients, AD-24) ; la boutique de Decky viendra plus tard. `[HYPOTHÈSE : AD-24 laissait ce choix à E05]`
- Decision: 2026-12-22 — Story 5.4 ajoutée après deux revues de la 4.7 : rien ne mettait à jour le Démon du Deck, un joueur serait resté sur la première version. Le plugin lui-même reste mis à jour par Decky, à la main (AD-24).
- Open question: Identité de l'éditeur dans le fichier `plugin.json` et dans une future fiche de la boutique Decky (OQ-31). (utilisateur, ne bloque pas la construction : champ marqué en attendant)
