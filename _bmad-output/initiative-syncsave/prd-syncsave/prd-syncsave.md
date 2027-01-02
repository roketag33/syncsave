---
title: "SyncSave — PRD de l'initiative"
template: prd
label: "Initiative PRD"
version: 1.7.0
status: draft
created: 2026-12-07
updated: 2026-12-07
sources:
  - _bmad-output/initiative-syncsave/idee-source.md
  - _bmad-output/initiative-syncsave/brief-syncsave/brief-syncsave.md
  - _bmad-output/initiative-syncsave/research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md
  - _bmad-output/initiative-syncsave/research-architecture-synchronisation-sauvegardes/research-architecture-synchronisation-sauvegardes.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - NOTES-REPRISE.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/ux-system-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
---

# SyncSave — PRD de l'initiative

## Table des matières

- [Problème et utilisateurs](#problème-et-utilisateurs) : le besoin, les cibles, les non-utilisateurs.
- [OKR](#okr) : ce que la livraison doit prouver, avec trois paliers par résultat clé (OKR-1 à OKR-7) et les contre-mesures.
- [Périmètre et non-objectifs](#périmètre-et-non-objectifs) : dans le MVP, plus tard, jamais ; ambition du MVP.
- [Invariants](#invariants) : les règles que tout epic hérite (INV-1 à INV-20).
- [Noms partagés et coutures](#noms-partagés-et-coutures) : les noms communs à plusieurs epics, les états d'une sauvegarde et d'une licence, les systèmes externes.
- [Parcours](#parcours) : les parcours de bout en bout (UJ-1 à UJ-8).
- [Matrice des capacités](#matrice-des-capacités) : capacités (CAP-1 à CAP-10), epics et OKR.
- [Carte des epics](#carte-des-epics) : E01 à E10, leur phase et le premier epic.
- [Décisions reportées et risques](#décisions-reportées-et-risques) : questions encore ouvertes et questions tranchées par délégation le 2026-12-07 (OQ-1 à OQ-31, UXQ-1 à UXQ-10), risques (R-n), portes, suites pour l'architecture et l'UX.
- [Hypothèses](#hypothèses) : les choix faits sans l'utilisateur, tranchés par délégation ou encore à valider.
- [Journal des modifications](#journal-des-modifications) : ce que change chaque version.

## Problème et utilisateurs

**Lecteurs et sources.** Ce PRD sert au fondateur, à l'architecte, à l'UX, à la Product Owner et aux agents de code. Il s'appuie sur [l'idée source](../idee-source.md), [le brief](../brief-syncsave/brief-syncsave.md), [la recherche concurrentielle](../research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md), [la recherche technique](../research-architecture-synchronisation-sauvegardes/research-architecture-synchronisation-sauvegardes.md), [le contexte du serveur](../contexte-infra-et-usage.md) et [les notes de reprise](../../../NOTES-REPRISE.md). Les décisions de la section 3 des notes sont des exigences : elles ne portent pas de marque. Ce PRD a été rédigé sans l'utilisateur. Chaque choix fait à sa place porte la marque `[HYPOTHÈSE : …]`. Le 2026-12-07, l'utilisateur a délégué ses décisions (« tranche tout toi-même ») : chaque décision prise ainsi porte la marque `[DÉCISION DÉLÉGUÉE 2026-12-07]` et renvoie au [registre des décisions déléguées](../decisions-deleguees-2026-12-07.md). Une décision déléguée prime sur la question ouverte ; l'utilisateur peut la reprendre à tout moment. La recommandation Cloudflare de la recherche technique est écartée : le service tourne sur le serveur de l'utilisateur.

**Version 1.7.0.** Ce PRD reporte les décisions déléguées du 2026-12-07 : questions marquées tranchées, décisions reportées dans le corps (prix, stockage, connexion, données, stockage du service sans MinIO). Les invariants ne changent pas sur le fond ; INV-16 reçoit une précision sur son exception bornée. Aucun identifiant existant n'a changé ; les nouveaux sont OQ-31 et R-11. Détail dans le [journal des modifications](#journal-des-modifications).

**Le problème.** Un joueur qui émule sur plusieurs appareils ne peut pas reprendre sa partie ailleurs aussi simplement qu'avec Steam Cloud. Chaque émulateur et chaque portage range ses sauvegardes à sa façon. Certains les rangent sous un identifiant propre à l'appareil : l'UUID de profil d'Eden, l'index imkvdb de Ryujinx. Les outils qui copient des dossiers (Syncthing, synchro cloud de RetroArch) exigent des réglages identiques partout et ne traduisent pas ces identifiants. Quand la synchro casse, elle écrase parfois une progression : horloge fausse sur une console portable, envoi sans récupération préalable, émulateur suspendu qui réécrit une vieille sauvegarde.

**Qui en souffre le plus.** Le joueur Switch émulé : aucune synchro par dossier ne marche entre deux installations, et même deux émulateurs sur le même PC (Eden et Lichii) ne partagent rien seuls. Puis le joueur qui passe d'un PC ou d'un Steam Deck à une console portable sans horloge temps réel, où la date de modification ment. Le coût : du réglage par émulateur et par appareil, des progressions perdues, des parties qu'on ne reprend pas.

**Ce qu'est SyncSave.** Une petite application sur chaque appareil, plus un service auto-hébergé sur le serveur de l'utilisateur (« roketlab »). Elle synchronise uniquement les sauvegardes en jeu des jeux émulés et des portages recompilés ou natifs. Elle trouve seule les sauvegardes, les récupère avant le jeu et les envoie après. En cas de conflit, elle garde les deux versions et laisse le joueur choisir. Le produit est payant et pas cher : une licence en achat unique avec le stockage du joueur (12 €), plus une option hébergée à l'année (12 € par an) [DÉCISION DÉLÉGUÉE 2026-12-07 : prix, OQ-1].

**Pourquoi maintenant.** La place se remplit : Hoard (mai 2026), Ludonimbus (fin novembre 2026), 1Retro. L'avance de SyncSave tient à l'ingénierie (identité des sauvegardes, conflits sans horloge, accroches au lancement), pas à un fossé.

**Pour qui.**
- **Cible 1 : le joueur Switch émulé sur PC**, l'usage réel du fondateur : Eden et Lichii sous Windows, jeux Switch 1 et Switch 2.
- **Cible 2 : le joueur multi-appareils** : un PC ou un Steam Deck, plus une console portable Linux à firmware alternatif (muOS, KNULLI, ROCKNIX), souvent avec RetroArch.
- **Juste après le MVP : le joueur sur console portable Android.**
- **Non-utilisateurs :** les joueurs iOS, les joueurs sur un seul appareil sans second émulateur, les jeux PC classiques que couvrent Steam Cloud et Ludusavi [HYPOTHÈSE : exclusions reprises du brief, H-6].

## OKR

Les seuils de la porte de validation (300 inscrits en 4 semaines, 50 précommandes) sont des décisions de l'utilisateur : ce sont les paliers Passable d'OKR-1 et d'OKR-2. Tous les autres paliers, et les seuils des contre-mesures, sont des propositions de John, retenues telles quelles [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-10] ; on les revoit après E02. Aujourd'hui, aucun produit n'existe : tous les points de départ valent zéro ou n'existent pas.

Les rapports anonymes des clients sont désactivés par défaut et partent seulement avec l'accord explicite du joueur (INV-19) [DÉCISION DÉLÉGUÉE 2026-12-07 : télémétrie, OQ-11]. Les mesures qui en dépendent (OKR-3, OKR-4, OKR-6) ne couvrent donc que les joueurs qui ont donné leur accord (R-11).

**Objectif 1 — Prouver que des joueurs paient, avant de construire le MVP.**

| ID | Résultat clé | Aujourd'hui | Passable | Bon | Excellent | Mesure en production, lecture | Epics |
|---|---|---|---|---|---|---|---|
| **OKR-1 — Inscriptions** | inscrits sur la liste d'attente, venus d'au moins deux communautés | 0 | 300 en 4 semaines | 600 | 1 500 | compteur de la liste d'attente de la page ; lu à J+28 après l'ouverture | E01 |
| **OKR-2 — Précommandes** | précommandes payées, licence seule ou licence avec un an d'hébergement, au même prix pour tous les visiteurs (UXQ-3) | 0 | 50 | 100 | 250 | tableau de bord du fournisseur de paiement ; lu à J+28 | E01, E07 |

**Objectif 2 — Ne jamais perdre une progression, et rester aussi fluide que Steam Cloud.**

| ID | Résultat clé | Aujourd'hui | Passable | Bon | Excellent | Mesure en production, lecture | Epics |
|---|---|---|---|---|---|---|---|
| **OKR-3 — Sessions sans intervention** | part des sessions de jeu dont la sauvegarde est récupérée avant le jeu et envoyée après, sans action du joueur | — | 95 % | 99 % | 99,9 % | journaux du service (option hébergée) et rapports anonymes des clients, envoyés seulement avec l'accord explicite du joueur (OQ-11, INV-19) ; lu chaque semaine après le lancement | E02, E04, E05, E06, E08, E09 ; E10 après le MVP |
| **OKR-4 — Délai d'envoi** | délai entre la sortie du jeu et la disponibilité de la nouvelle version pour les autres appareils, réseau présent, 95e centile | — | 60 s | 15 s | 5 s | durée mesurée par le client en horloge monotone, de la sortie du jeu à l'acceptation de la version par le service (INV-16), remontée par les rapports anonymes consentis (mesure revue en v1.6, écart 2 de l'architecture, AD-16 ; télémétrie, OQ-11) ; lu chaque semaine | E02, E04, E05, E06, E09 |

**Objectif 3 — Une synchro sans réglage, qui se vend.**

| ID | Résultat clé | Aujourd'hui | Passable | Bon | Excellent | Mesure en production, lecture | Epics |
|---|---|---|---|---|---|---|---|
| **OKR-5 — Première synchro** | temps entre l'installation et la première synchro réussie, sans chemin saisi, médiane | — | 10 min (seuil CS-5 du brief, aligné en v1.6 sur le « Fait quand » de E04 et sur UJ-5 ; UX, EC-1) | 5 min (cible de l'UX, moins de 5 min d'effort du joueur) | 3 min | durée mesurée par le client en horloge monotone, du premier lancement à la première synchro réussie (INV-16) ; 5 tests observés avant le lancement ; lu à chaque version | E03, E04, E05, E06, E07, E08 ; E10 après le MVP |
| **OKR-6 — Détection seule** | part des émulateurs du catalogue installés que le client trouve sans chemin saisi | — | 85 % | 95 % | 99 % | rapports anonymes consentis : détection seule ou liaison à la main ; lu chaque mois | E02, E03 |
| **OKR-7 — Licences** | licences payées la première année | 0 | 300 | 1 000 (seuil CS-6 du brief) | 5 000 | fournisseur de paiement ; lu chaque mois, bilan à M+12 | E07 |

**Contre-mesures.**
- **CM-1 — Zéro perte** (garde OKR-3 et OKR-4 honnêtes) : progressions perdues par la faute de SyncSave = 0. Un cas avéré gèle les nouvelles fonctions jusqu'à correction (règle CS-4 du brief).
- **CM-2 — Conflits présentés** (garde OKR-3 honnête) : part des synchros qui finissent en conflit, sous 1 %. Un moteur qui déclare tout en conflit ne perd rien, mais casse l'expérience.
- **CM-3 — Charge de roketlab** (garde OKR-4 honnête) : la pile SyncSave reste sous 1 cœur au 95e centile. Le serveur tournait à 97 % au relevé.
- **CM-4 — Liaisons fausses** (garde OKR-6 honnête) : part des sauvegardes reliées au mauvais jeu, signalées ou corrigées par le joueur, sous 0,5 %.
- **CM-5 — Remboursements** (garde OKR-7 honnête) : taux de remboursement sous 5 % (seuil CS-7 du brief).

## Périmètre et non-objectifs

**Dans le MVP**
- **Appareils :** PC Windows et Linux, Steam Deck (bureau et mode Jeu), consoles portables Linux à firmware alternatif. Firmwares de départ : muOS d'abord, KNULLI ensuite ; E06 commence avec un seul firmware [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-12, OQ-9].
- **Contenu :** les sauvegardes en jeu seulement : fichiers de sauvegarde, cartes mémoire, dossiers de sauvegarde.
- **Émulateurs Switch, au cœur du MVP :** famille Eden, Lichii, dérivés Switch 1 (forks de Ryujinx), et la Switch 2 dès qu'un émulateur la gère. Le MVP traduit les identifiants propres à l'appareil (index imkvdb de Ryujinx, UUID de profil d'Eden).
- **Deux émulateurs sur le même PC :** la même sauvegarde suit le joueur entre Eden et Lichii.
- **Autres émulateurs et portages de départ :** RetroArch sur les trois familles d'appareils ; Dolphin, PCSX2 et PPSSPP sur PC et Steam Deck ; Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp sur PC et Steam Deck [DÉCISION DÉLÉGUÉE 2026-12-07 : liste du brief (H-11) retenue, OQ-13].
- **Synchro automatique :** récupération avant le jeu, envoi après, rattrapage au retour du réseau et au réveil, « Synchroniser maintenant » à la main.
- **Conflits et historique :** deux versions gardées, choix du joueur, versions précédentes restaurables, état visible. SyncSave garde les 10 dernières versions de chaque sauvegarde et toutes celles de moins de 30 jours [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-14].
- **Catalogue d'adaptateurs** mis à jour à distance, sans nouvelle version de l'application.
- **Stockage :** celui du joueur, limité au MVP à WebDAV, donc Nextcloud ; l'option hébergée sur roketlab, plafonnée à 1 Gio par compte, ouverte seulement si la page de présentation montre une demande [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9, OQ-14].
- **Stockage des versions sur roketlab :** le service range les versions avec le pilote fichiers de l'interface `BlobStore`, sur un volume Docker sauvegardé par restic. Pas de MinIO : son édition communautaire est archivée depuis février 2026 (INV-11) [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-29].
- **Ce que promet le stockage du joueur, dit honnêtement :** les versions restent chez le joueur, mais les métadonnées de synchro restent sur roketlab (architecture, AD-13). Si le service SyncSave s'arrête, le joueur garde ses versions et l'export, mais perd la synchro automatique. La promesse devient « vos sauvegardes restent chez vous, et l'export marche toujours » ; l'argument du brief « rassurant si le service ferme » est abandonné (écart 3 de l'architecture ; R-9) [DÉCISION DÉLÉGUÉE 2026-12-07 : dépendance au service acceptée, OQ-25].
- **Comptes, appareils, licences :** un compte sans mot de passe (INV-20), l'appairage des appareils par code, la licence en achat unique avec un essai, l'option hébergée à l'année.
- **Prix, formules et vente** [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1, OQ-3, OQ-30, UXQ-3, porte 1] :
  - licence à 12 € au lancement ; précommande à 9 €, remboursable jusqu'à la livraison ; option hébergée à 12 € par an ; essai de 14 jours ; pas d'offre « à vie » au MVP ;
  - le même prix pour tous les visiteurs ; la page montre deux formules : la licence seule, et la licence avec un an d'hébergement ;
  - vente directe sur le site, par un marchand de référence qui gère la TVA : Paddle en principal, Polar en secours ; pas de boutique d'applications au MVP ; le plugin Decky est gratuit ;
  - la licence reste vérifiable hors ligne pendant 30 jours.
- **Rapports d'erreur et d'usage :** anonymes, désactivés par défaut, envoyés au service seulement après l'accord explicite du joueur (INV-19) [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-11].
- **Espace compte web :** licence et essai, liste des appareils, saisie d'un code d'appairage, connexion du stockage du joueur, export des sauvegardes [HYPOTHÈSE : repris de l'UX (ECR-06, EC-6) et de l'architecture (AD-13, AD-14) ; nécessaire pour appairer une console sans PC].
- **Connexion et récupération du compte** [DÉCISION DÉLÉGUÉE 2026-12-07 : choix de John confirmé, OQ-26] :
  - le premier appareil crée le compte, sans saisie ;
  - chaque appareil suivant rejoint le compte par un code d'appairage, saisi sur un appareil déjà relié ou dans l'espace compte web ;
  - la clé de licence, envoyée par le marchand à l'acheteur, retrouve le compte sur un appareil neuf et convertit une précommande ;
  - SyncSave ne demande ni mot de passe ni e-mail pour se connecter, et n'envoie aucun e-mail de connexion au MVP.
  - **Pourquoi ce choix plutôt que le code par e-mail de l'UX (ECR-10) :** il garde roketlab sans relais d'e-mail tiers et réutilise l'e-mail que le marchand envoie déjà (architecture, AD-14). En contrepartie, le parcours est moins familier, et un joueur en essai qui perd tous ses appareils ne retrouve pas son compte (R-10).
- **Liste d'attente** [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-26, OQ-15] : une inscription simple, avec une case de consentement, sans double confirmation par e-mail (ECR-02 de l'UX est abandonnée sur ce point). L'annonce du lancement aux inscrits demandera un relais d'e-mail, à choisir au lancement.
- **Langues :** anglais, français, espagnol.
- **Page de présentation** avec liste d'attente, sondage et précommandes, avant tout le reste [HYPOTHÈSE : la page fait partie de cette initiative, car la porte de validation la place en tête].

**Plus tard, et ce qui le ferait entrer**
- **Android :** juste après le MVP, comme l'utilisateur l'a décidé. Entre quand le prototype d'accès aux dossiers des émulateurs réussit (OQ-21).
- **Google Drive et Dropbox** comme stockage du joueur : entrent dans une seconde vague, après WebDAV (E08) [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9].
- **Save states :** entrent si la demande est mesurée et si les versions d'émulateurs les rendent portables.
- **macOS :** entré le 2027-01-01, à la demande de l'utilisateur, sans attendre le sondage [DÉCISION DE L'UTILISATEUR 2027-01-01]. Application de bureau pour macOS 13 ou plus récent, Apple Silicon et Intel dans un même fichier, avec les mêmes invariants que Windows et Linux (E04, section Mac).
- **Conversion entre émulateurs différents** (N64, NDS, horloge GBA) : entre après le MVP, si des joueurs la demandent [HYPOTHÈSE].
- **Endpoint WebDAV compatible RetroArch** (synchro sans agent sur Android et les firmwares) : entre après Android [HYPOTHÈSE].
- **Intégration aux lanceurs** (ES-DE, EmuDeck, RetroDECK) et plus d'émulateurs sur consoles portables (DraStic) : entrent après le MVP [HYPOTHÈSE : ordre de la vision du brief, H-13].
- **Connexion par code envoyé par e-mail** (proposition de l'UX, ECR-10) : pas au MVP (OQ-26) ; entre après le MVP si un relais d'e-mail est retenu, par exemple celui que demandera l'annonce du lancement.

**Jamais**
- ROM, ISO, BIOS, clés, firmware, et toute fonction de téléchargement de contenu.
- iOS.
- Un abonnement mensuel.
- Les jeux PC classiques, le partage de sauvegardes entre joueurs, les réglages des émulateurs, shaders, captures et codes de triche [HYPOTHÈSE : H-6 du brief].
- Un serveur SyncSave à installer chez le joueur : le WebDAV du joueur en tient lieu [HYPOTHÈSE : HORS-9 du brief].

**Ambition du MVP.** Dix epics pour un développeur seul, c'est beaucoup. Le MVP est réduit ainsi [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9] :
- le stockage du joueur se limite à WebDAV, donc Nextcloud (E08), car Google et Dropbox imposent un examen de l'application ; E08 est l'epic au plus gros risque d'intégration ;
- l'option hébergée (E09) n'ouvre que si la page montre une demande ;
- le client des consoles (E06) commence avec un seul firmware, muOS ;
- la largeur du catalogue (E03) reste la liste de départ (OQ-13).

## Invariants

Chaque epic hérite de ces règles. Elles passent ou échouent. Les nombres qui peuvent varier vivent dans les OKR.

- **INV-1 — Sauvegardes seulement :** SyncSave doit transférer uniquement des sauvegardes en jeu.
- **INV-2 — Aucun contenu protégé :** SI un fichier est une ROM, un BIOS, une clé ou un firmware, ALORS SyncSave doit l'exclure de toute synchro.
- **INV-3 — Jamais d'écrasement non envoyé :** SI une version locale n'a pas encore été envoyée, ALORS le moteur de synchro doit refuser de la remplacer.
- **INV-4 — Conflit, deux versions :** SI la version locale et la version du serveur ont changé depuis la dernière synchro, ALORS le moteur de synchro doit garder les deux versions.
- **INV-5 — Choix du joueur :** SI un conflit existe, ALORS le client doit demander au joueur quelle version reprendre.
- **INV-6 — Jamais l'horloge :** Le moteur de synchro doit décider sur l'empreinte du contenu, jamais sur la date de modification.
- **INV-7 — Copie avant écriture :** Le client doit archiver la version locale avant d'écrire une version reçue.
- **INV-8 — Historique :** Le stockage de SyncSave doit garder au moins les 10 dernières versions de chaque sauvegarde. [HYPOTHÈSE : 10 versions, défaut de RomM. DÉCISION DÉLÉGUÉE 2026-12-07 : la rétention garde aussi toutes les versions de moins de 30 jours (OQ-14) ; le plancher reste de 10 versions]
  - *Précision v1.6, stockage du joueur (écart 4 de l'architecture) :* INV-8 vaut aussi quand les versions vivent chez le joueur. SyncSave doit tenir la liste des versions gardées. SyncSave ne doit élaguer aucune des 10 dernières versions. SI une restauration ne trouve pas une version gardée, ALORS le client doit signaler l'échec (INV-9). SyncSave ne garantit pas une version que le joueur ou son fournisseur supprime. [HYPOTHÈSE : l'élagage au-delà de 10 versions revient à SyncSave ; E08 fixe qui l'exécute (architecture, AD-04, AD-13)]
- **INV-9 — Échec visible :** SI une synchro échoue, ALORS le client doit signaler l'échec au joueur.
- **INV-10 — Auto-hébergé :** Le service SyncSave doit tourner en conteneurs Docker sur roketlab, sans cloud tiers.
- **INV-11 — Stockage portable :** Le service SyncSave doit accéder au stockage des sauvegardes uniquement par une interface portable. [DÉCISION DÉLÉGUÉE 2026-12-07 : interface `BlobStore` (AD-12) ; pilote fichiers au MVP, sans MinIO ; pilote S3, vers Garage, possible plus tard (OQ-29)]
- **INV-12 — Ressources bornées :** Chaque conteneur de la pile SyncSave doit déclarer une limite de processeur et une limite de mémoire.
- **INV-13 — Trois langues :** Chaque texte présenté au joueur doit exister en anglais, en français et en espagnol.
- **INV-14 — Aucun chemin à saisir :** SI un émulateur du catalogue est installé à son emplacement par défaut, ALORS le client doit le trouver sans chemin saisi. Sur Android, le système impose que le joueur désigne le dossier ; SyncSave ouvre le sélecteur au bon endroit et ne fait rien taper `[HYPOTHÈSE 2026-12-22]`.
- **INV-15 — Licence jamais otage :** SI la licence ne peut pas être vérifiée ou a expiré, ALORS le client doit laisser le joueur récupérer ses sauvegardes. [HYPOTHÈSE]
  - *Précision v1.6 (UX, EC-7) :* « a expiré » couvre l'essai terminé, la licence remboursée et l'option hébergée expirée. « Ne peut pas être vérifiée » couvre un appareil resté hors ligne au-delà de la validité hors ligne de 30 jours (OQ-22, OQ-30). Dans ces cas, le client suspend l'envoi automatique. Le client garde la récupération, la restauration de l'historique et l'export. [HYPOTHÈSE : architecture AD-15, UX ECR-27 ; états dans [Noms partagés](#noms-partagés-et-coutures)]
- **INV-16 — Aucune horloge d'appareil :** SyncSave ne doit fonder aucune décision, aucun ordre de présentation et aucune mesure sur l'horloge d'un appareil. [HYPOTHÈSE : étend INV-6 aux affichages et aux mesures (architecture AD-16 ; UX EC-5 ; écart 2 de l'architecture). Les heures présentées comme sûres sont celles de réception par le service ; les durées sont mesurées en horloge monotone. La date de l'appareil peut rester affichée comme simple information, signalée si l'horloge est douteuse (UX, CONF-3, CONF-4)]
  - *Précision v1.7, exception bornée (architecture, AD-16, écart 7) [DÉCISION DÉLÉGUÉE 2026-12-07 : écarts entre documents] :* INV-16 vise la synchro, la présentation et les mesures. Hors du moteur de synchro, la validation d'un certificat TLS et la validation d'un jeton de licence hors ligne demandent une heure murale. Pour ces deux usages seulement, le client prend la plus grande de trois heures : l'heure système, la date de construction du binaire, la dernière heure du service vue. Le client ne doit fonder sur cette heure aucune décision, aucun tri et aucune mesure d'une sauvegarde.
- **INV-17 — Premier rapprochement :** SI un appareil rejoint le compte avec une sauvegarde locale différente de la version du compte, sans base commune, ALORS le moteur de synchro doit ouvrir un conflit. [HYPOTHÈSE : UX ECR-14 et architecture AD-07 (EC-3) ; un contenu identique se rapproche sans conflit]
- **INV-18 — Choix reporté :** SI le joueur reporte le choix d'un conflit, ALORS le client doit lancer le jeu avec la version de cet appareil. Le moteur de synchro doit garder le conflit ouvert. [HYPOTHÈSE : UX CONF-7 (EC-4) ; aucune des deux versions n'est remplacée (INV-3, INV-4)]
- **INV-19 — Rapports consentis :** SI le joueur n'a pas donné son accord explicite, ALORS le client ne doit envoyer aucun rapport d'erreur ni d'usage. Avec cet accord, le client doit envoyer ses rapports au service SyncSave, jamais directement à GlitchTip. [HYPOTHÈSE : relais du service qui retire les chemins personnels (architecture AD-21, écart 5). DÉCISION DÉLÉGUÉE 2026-12-07 : rapports anonymes, désactivés par défaut (OQ-11)]
- **INV-20 — Aucun mot de passe SyncSave :** Le compte SyncSave ne doit exiger aucun mot de passe, ni à la connexion, ni à l'ajout d'un appareil. [HYPOTHÈSE : point commun de l'architecture (AD-14) et de l'UX (ECR-10). DÉCISION DÉLÉGUÉE 2026-12-07 : récupération par la clé de licence et le code d'appairage, sans e-mail (OQ-26). Un mot de passe d'application WebDAV appartient au stockage du joueur, pas au compte]

**Contrainte de code, fixée par l'utilisateur :** le code reste fermé, dans un monorepo, sur un dépôt GitHub privé.

## Noms partagés et coutures

| Nom | Ce que c'est | États principaux | Qui tient l'enregistrement |
|---|---|---|---|
| **Joueur** | la personne et son compte SyncSave, créé par son premier appareil, sans mot de passe [HYPOTHÈSE : un compte par joueur, même en stockage du joueur ; création par le premier appareil, AD-14] | invité, essai, licencié | service SyncSave |
| **Appareil** | un PC, un Steam Deck, une console portable, plus tard un appareil Android, appairé au compte | en appairage, actif, retiré | service SyncSave |
| **Code d'appairage** | code court affiché par un appareil qui rejoint le compte, saisi sur un appareil déjà relié ou dans l'espace compte web [HYPOTHÈSE : UX ECR-06, ECR-21, ECR-31 (EC-6) ; architecture AD-14] | émis, utilisé, expiré | service SyncSave |
| **Espace compte web** | pages du service où le joueur gère licence, essai, appareils, codes d'appairage, stockage et export [HYPOTHÈSE : UX ECR-06 (EC-6)] | — | service SyncSave |
| **Licence** | droit d'usage en achat unique (12 €), précédé d'un essai de 14 jours ; vérifiable hors ligne sur chaque appareil pendant 30 jours (OQ-1, OQ-30) | en essai, essai terminé, précommandée, active, remboursée ; sur un appareil : vérifiée ou non vérifiable (voir le diagramme) [HYPOTHÈSE : UX EC-7 ; architecture AD-15] | fournisseur de paiement (paiement, clé de licence), service SyncSave (droits) |
| **Option hébergée** | stockage sur roketlab, payé à l'année (12 € par an), plafonné à 1 Gio par compte ; les sauvegardes hébergées sont supprimées 90 jours après la fin de l'option (OQ-1, OQ-14, OQ-15) | active, expirée | fournisseur de paiement, service SyncSave |
| **Stockage** | où vivent les versions : roketlab (pilote fichiers, OQ-29) ou le stockage du joueur (WebDAV au MVP, OQ-9) | connecté, en erreur, déconnecté | service SyncSave ou stockage du joueur |
| **Adaptateur** | description déclarative d'un émulateur ou d'un portage : chemins, clé, format | publié, retiré | catalogue |
| **Catalogue** | ensemble versionné des adaptateurs, mis à jour à distance | version N | service SyncSave |
| **Jeu** | identité canonique : empreinte de la ROM, identifiant interne (serial, TitleID), ou liaison du joueur | identifié, à confirmer | service SyncSave |
| **Sauvegarde** | objet logique : système, jeu, famille de format, emplacement | voir le diagramme d'états | service SyncSave, dans les deux modes de stockage [DÉCISION DÉLÉGUÉE 2026-12-07 : réponse de l'architecture à OQ-16 retenue, AD-13] |
| **Version** | contenu immuable d'une sauvegarde, adressé par son empreinte ; garde l'appareil d'origine, la durée de la dernière session et l'heure de réception par le service [HYPOTHÈSE : UX EC-5, UXQ-6] | courante, remplacée, en conflit | stockage (roketlab ou celui du joueur) ; métadonnées au service SyncSave |
| **Liaison locale** | où une sauvegarde vit sur un appareil : chemin, profil, identifiant traduit | trouvée, liée à la main | appareil |
| **Conflit** | deux versions divergentes d'une même sauvegarde, ou deux sauvegardes sans base commune (INV-17) | ouvert, reporté, tranché | service SyncSave, dans les deux modes de stockage [DÉCISION DÉLÉGUÉE 2026-12-07 : AD-13, OQ-16] |
| **Précommande** | paiement de 9 € avant le MVP, remboursable jusqu'à la livraison, converti en licence (OQ-1) | payée, convertie, remboursée | fournisseur de paiement |

```mermaid
erDiagram
  JOUEUR ||--o{ APPAREIL : "appaire"
  JOUEUR ||--o| LICENCE : "détient"
  JOUEUR ||--o| OPTION_HEBERGEE : "souscrit"
  JOUEUR ||--|| STOCKAGE : "utilise"
  JOUEUR ||--o{ SAUVEGARDE : "possède"
  SAUVEGARDE }o--|| JEU : "appartient à"
  SAUVEGARDE ||--|{ VERSION : "garde"
  SAUVEGARDE ||--o{ CONFLIT : "ouvre"
  APPAREIL ||--o{ LIAISON_LOCALE : "tient"
  LIAISON_LOCALE }o--|| SAUVEGARDE : "relie"
  LIAISON_LOCALE }o--|| ADAPTATEUR : "vient de"
  CATALOGUE ||--|{ ADAPTATEUR : "contient"
```

États d'une sauvegarde sur un appareil (E02 les définit ; E04, E05, E06 et E10 les affichent). La v1.6 ajoute Non vérifiée, Envoi en attente et Échec (UX, EC-2), le premier rapprochement (INV-17) et le choix reporté (INV-18). Ces sept états font foi pour l'architecture et l'UX [DÉCISION DÉLÉGUÉE 2026-12-07 : écarts entre documents, le PRD l'emporte]. Chaque client doit montrer les sept états ; E02 décide s'ils sont des états du moteur ou des états d'affichage dérivés [HYPOTHÈSE].

```mermaid
stateDiagram-v2
  AJour : À jour
  ModifieeLocalement : Modifiée localement
  EnRetard : En retard
  EnConflit : En conflit
  NonVerifiee : Non vérifiée
  EnvoiEnAttente : Envoi en attente
  Echec : Échec
  [*] --> AJour : première liaison, contenus identiques ou présents d'un seul côté
  [*] --> EnConflit : premier rapprochement, contenus différents (INV-17)
  AJour --> ModifieeLocalement : le jeu écrit
  AJour --> EnRetard : une autre version arrive
  AJour --> NonVerifiee : lancement sans réponse du service
  NonVerifiee --> AJour : vérification faite, rien n'a changé
  NonVerifiee --> EnRetard : vérification faite, une autre version existe
  NonVerifiee --> ModifieeLocalement : le jeu écrit
  ModifieeLocalement --> AJour : envoi accepté
  ModifieeLocalement --> EnvoiEnAttente : pas de réseau à la sortie
  ModifieeLocalement --> Echec : envoi refusé ou stockage en erreur
  EnvoiEnAttente --> ModifieeLocalement : retour du réseau, rattrapage
  Echec --> ModifieeLocalement : nouvel essai
  EnRetard --> AJour : récupération faite
  ModifieeLocalement --> EnConflit : le serveur a aussi changé
  EnRetard --> EnConflit : le jeu a aussi écrit
  EnConflit --> EnConflit : le joueur reporte son choix (INV-18)
  EnConflit --> AJour : le joueur choisit
```

États d'une licence (E01 et E07 les font avancer ; chaque client les lit pour INV-15) [HYPOTHÈSE : UX EC-7, architecture AD-15] :

```mermaid
stateDiagram-v2
  EnEssai : En essai
  EssaiTermine : Essai terminé
  Precommandee : Précommandée
  Active : Active
  Remboursee : Remboursée
  [*] --> EnEssai : premier appareil
  [*] --> Precommandee : précommande sur la page
  EnEssai --> Active : achat
  EnEssai --> EssaiTermine : fin de l'essai
  EssaiTermine --> Active : achat
  Precommandee --> Active : saisie de la clé de licence
  Precommandee --> Remboursee : remboursement
  Active --> Remboursee : remboursement
```

Sur chaque appareil, une licence est aussi vérifiée ou non vérifiable : non vérifiable veut dire hors ligne au-delà de la validité hors ligne de 30 jours (OQ-30). Essai terminé, Remboursée et non vérifiable déclenchent INV-15.

**Coutures.**

| Système externe | Ce qui passe | Qui tient l'autre côté |
|---|---|---|
| Dossiers des émulateurs et portages | lecture et écriture des sauvegardes, index imkvdb, dossiers de profil | projets d'émulateurs (Eden, Lichii, forks de Ryujinx, RetroArch, Dolphin…) |
| Fournisseur de paiement | précommandes, licences, option à l'année, remboursements ; e-mail de la clé de licence à l'acheteur, clé qui retrouve aussi le compte (OQ-26) | Paddle en principal, Polar en secours [DÉCISION DÉLÉGUÉE 2026-12-07 : porte 1] ; comptes à ouvrir par l'utilisateur, à son nom (porte 1) |
| Stockage du joueur | versions des sauvegardes ; jetons d'accès, tenus par le service et remis aux appareils appairés [DÉCISION DÉLÉGUÉE 2026-12-07 : architecture AD-13, OQ-16] | serveur WebDAV du joueur, dont Nextcloud, au MVP ; Google et Dropbox en seconde vague (OQ-9) |
| Traefik et CrowdSec sur roketlab | exposition HTTPS du service | utilisateur (infra existante) |
| GlitchTip | erreurs du service ; erreurs des clients relayées par le service, seulement avec l'accord du joueur (INV-19) | utilisateur (déjà déployé). Deux projets : `syncsave-server` et `syncsave-clients` ; DSN dans une variable d'environnement facultative, sans laquelle rien n'est envoyé [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-28, en partie] ; nom d'hôte interne à donner par l'utilisateur (OQ-28) |
| Healthchecks Docker sur roketlab | état des conteneurs du service ; pas de nouvelle pile de supervision, à revoir si roketlab a déjà une supervision [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-27] | utilisateur (infra existante) |
| Certificat de signature Windows | signature de l'application de bureau, avant la bêta publique de E04 ; pas de signature au prototype [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-24] | autorité de certification ou service de signature, le moins cher auquel l'utilisateur est éligible |
| Machine de copie hors site | copie des données du service, dont le volume des versions (restic) | à choisir par l'utilisateur (OQ-5) ; proposition : takehome, par Tailscale, une fois sa clé d'hôte vérifiée (OQ-6) |
| Steam et Decky Loader | événements de lancement et de sortie en mode Jeu | Valve, communauté Decky |
| Frontends des firmwares | accroches de lancement, de sortie, d'extinction | projets muOS, KNULLI, ROCKNIX |
| Domaine et DNS | nom du service et de la page ; adresse publique lue dans `SYNCSAVE_PUBLIC_URL` | utilisateur (OQ-4) ; proposition : `syncsave.<domaine déjà servi par Traefik sur roketlab>` |

```mermaid
flowchart LR
  EMU[Dossiers des émulateurs] <-->|sauvegardes| CLI[Clients SyncSave : bureau, Decky, firmware, Android]
  STEAM[Steam et Decky Loader] -->|lancement, sortie| CLI
  CFW[Frontends des firmwares] -->|lancement, sortie, extinction| CLI
  CLI <-->|HTTPS : métadonnées, versions, licence, rapports consentis| SRV[Service SyncSave, Docker sur roketlab : page, espace compte web, API]
  CLI <-->|versions| BYO[Stockage du joueur]
  SRV <-->|jetons d'accès| BYO
  TRK[Traefik et CrowdSec] --> SRV
  SRV -->|erreurs du service et des clients, avec accord| GT[GlitchTip]
  SRV -->|copie| BAK[Machine hors site, à choisir]
  SRV <-->|licences, paiements| PAY[Fournisseur de paiement]
  NAV[Navigateur du joueur] -->|page, espace compte web, codes d'appairage| TRK
  NAV -->|précommandes, achats| PAY
  PAY -->|clé de licence par e-mail| NAV
```

## Parcours

La boucle commune à tous les parcours de jeu (E02 la porte ; chaque client l'appelle) :

```mermaid
flowchart TD
  A[Le joueur lance un jeu] --> B{Service joignable à temps ?}
  B -- oui --> C[Récupération avant le jeu]
  B -- non --> D[État Non vérifiée, signalé au joueur]
  C --> E{Local et serveur ont divergé ?}
  E -- non --> F[Le jeu démarre sur la dernière version]
  E -- oui --> G{Conflit : deux versions gardées}
  G -- le joueur choisit --> F
  G -- plus tard --> L[Le jeu démarre sur la version de cet appareil ; conflit ouvert, INV-18]
  D --> M[Le jeu démarre sur la version de cet appareil]
  F --> H[Le joueur quitte le jeu]
  L --> H
  M --> H
  H --> I{Réseau disponible ?}
  I -- oui --> J[Envoi de la nouvelle version]
  I -- non --> K[État Envoi en attente ; rattrapage au réveil, au retour du réseau ou au lancement suivant]
  K --> J
  J -- refus ou stockage en erreur --> N[État Échec, visible, INV-9 ; nouvel essai]
  N --> J
```

- **UJ-1 — Reprendre un jeu Switch sur un autre PC.** Le joueur Switch émulé joue sur Eden, sur son PC fixe. Il obtient sa partie sur un second PC.
  1. Il installe SyncSave ; ce premier appareil crée son compte, sans mot de passe (E04, E07).
  2. SyncSave trouve Eden, le profil et les TitleID (E02, E03).
  3. Il quitte le jeu ; la version part (E02).
  4. Il relie le second PC par un code d'appairage, saisi sur le premier PC (E04, E07).
  5. Sur le second PC, SyncSave traduit l'UUID de profil local et récupère la version avant le jeu (E02, E03). Si ce PC a déjà une autre sauvegarde du jeu : UJ-8.
- **UJ-2 — Deux émulateurs sur le même PC.** Le fondateur joue sur Eden, puis ouvre le même jeu sur Lichii. Il obtient la même progression.
  1. SyncSave voit les deux installations et les relie au même jeu (E02).
  2. À la sortie d'Eden, le client recopie la nouvelle version vers Lichii, si Lichii est fermé et n'a rien de non envoyé, même hors réseau (E02).
  3. La version part au service dès que le réseau le permet (E02).
  4. Si Lichii est ouvert, la recopie attend sa fermeture ; si Lichii a aussi écrit, le joueur tranche (UJ-4).
  - Ce parcours ne dépend pas de l'accroche au lancement (OQ-17) [HYPOTHÈSE : propagation locale entre deux liaisons du même appareil, architecture AD-08, UX PARC-03 ; EC-8].
- **UJ-3 — Du PC à la console portable.** Le joueur multi-appareils joue à Pokémon dans RetroArch le soir sur son PC. Il obtient sa partie le lendemain dans le train, sur sa console à firmware alternatif.
  1. Il appaire la console sans navigateur : elle affiche un code, qu'il saisit sur son PC ou dans l'espace compte web (E06, E07).
  2. La console récupère la version au lancement du jeu (E06, E03).
  3. Hors réseau, la console joue et garde l'envoi en attente ; elle le rattrape au retour du Wi-Fi (E06).
- **UJ-4 — Trancher un conflit.** Le joueur a joué hors ligne sur deux appareils. Il obtient le choix, sans rien perdre.
  1. Au lancement suivant, le client montre les deux versions, sans en recommander une : appareil d'origine, durée de la dernière session, heure de réception par le service, taille (E04, E05, E06).
  2. La date donnée par l'appareil reste une simple information, signalée si l'horloge est douteuse (INV-6, INV-16) [HYPOTHÈSE : métadonnées de l'UX, CONF-2 à CONF-4 ; EC-5].
  3. Le joueur choisit ; l'autre version reste dans l'historique (E02).
  4. Il peut aussi reporter son choix : le jeu démarre sur la version de cet appareil, et le conflit reste ouvert (INV-18).
- **UJ-5 — Acheter et démarrer.** Un joueur découvre SyncSave dans une communauté. Il obtient sa première synchro en moins de 10 minutes (palier Passable d'OKR-5).
  1. Il s'inscrit ou précommande sur la page (E01).
  2. Il achète la licence, ou convertit sa précommande avec la clé de licence reçue du marchand (E07) [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-26].
  3. Il installe le client sur deux appareils et choisit son stockage : le sien (WebDAV au MVP), ou l'option hébergée (E04, E08, E09).
- **UJ-6 — Steam Deck en mode Jeu.** Le joueur lance un jeu émulé depuis un raccourci non-Steam. Il obtient la dernière version avant que le jeu démarre, et l'envoi après la sortie ou au réveil (E05).
- **UJ-7 — Console Android (après le MVP).** Le joueur sur Retroid ou AYN reprend sur Android une partie Eden ou RetroArch commencée sur PC (E10).
- **UJ-8 — Relier un appareil qui a déjà des sauvegardes.** Le joueur Switch émulé relie son portable, où Eden garde une vieille sauvegarde d'un jeu que son compte possède déjà. Il obtient la bonne partie, sans perdre l'ancienne. [HYPOTHÈSE : parcours ajouté en v1.6, UX PARC-04 et ECR-14 (EC-3), architecture AD-07]
  1. Il relie le portable par un code d'appairage (E04, E07).
  2. SyncSave trouve Eden et traduit le profil local (E02, E03).
  3. Contenus identiques : le client les rapproche sans question (E02).
  4. Contenus différents, sans base commune : le moteur ouvre un conflit (INV-17), et le joueur tranche comme dans UJ-4 (E02, E04).
  5. La version non reprise reste dans l'historique (INV-8).

## Matrice des capacités

| ID | Capacité | Epics porteurs | OKR visés |
|---|---|---|---|
| CAP-1 | **Validation de la demande** : page, liste d'attente, sondage, précommandes | E01 | OKR-1, OKR-2 |
| CAP-2 | **Moteur de synchro sans perte** : comparaison à trois points, versions, conflits, historique | E02, E08 | OKR-3, OKR-4 |
| CAP-3 | **Service auto-hébergé** : page, espace compte web, API, métadonnées, stockage portable sur roketlab | E01, E02, E09 | OKR-1, OKR-3, OKR-4 |
| CAP-4 | **Détection et identité des sauvegardes** : adaptateurs, catalogue, traduction d'identifiants | E02, E03 | OKR-5, OKR-6 |
| CAP-5 | **Expérience de bureau** Windows et Linux | E04 | OKR-3, OKR-4, OKR-5 |
| CAP-6 | **Expérience Steam Deck en mode Jeu** | E05 | OKR-3, OKR-4, OKR-5 |
| CAP-7 | **Client des consoles à firmware alternatif** | E06 | OKR-3, OKR-4, OKR-5 |
| CAP-8 | **Comptes, appareils, licences, paiement** | E01, E07 | OKR-2, OKR-7 |
| CAP-9 | **Stockage du joueur** | E08 | OKR-3, OKR-5 |
| CAP-10 | **Client Android** | E10 | OKR-3, OKR-5 (après le MVP) |

## Carte des epics

Phases : **porte de validation** (E01), **prototype** (E02), **MVP** (E03 à E09), **juste après le MVP** (E10). L'ordre suit la porte fixée par l'utilisateur : accords de paiement et recherche de marques, page, prototype, puis MVP.

### E01: Page de présentation et précommandes
- **Phase :** porte de validation. **Capacités :** CAP-1, CAP-3, CAP-8. **OKR :** OKR-1, OKR-2.
- Une page en anglais, français et espagnol, avec liste d'attente, court sondage (appareils possédés), deux formules au même prix pour tous et précommandes à 9 € (OQ-1, UXQ-3).
- La page vit dans le service SyncSave, qui naît ici sur roketlab avec sa base de données et la liste d'attente [HYPOTHÈSE : architecture AD-18, écart 1].
- **Fait quand :** un visiteur s'inscrit ou précommande, et le fondateur lit les compteurs à J+28.
- **Dépend de :** porte 1 (comptes Paddle et Polar, recherche de marques, à l'utilisateur), domaine (OQ-4), identité de l'éditeur pour les mentions légales (OQ-31). Tranchés le 2026-12-07 : prix (OQ-1), nom de travail (OQ-2), données des inscrits (OQ-15), questions de la page (UXQ-1 à UXQ-3).

Saved for this epic:
- Tester deux messages en titre : la continuité sans réglage et la progression jamais perdue (brief, H-1).
- Venir d'au moins deux communautés ; relever la part des inscrits par famille d'appareils (brief, CS-1).
- Décrire le produit comme la synchro de fichiers créés par le joueur, sans ROM, BIOS ni clés (recherche, D6).
- Aucune marque Nintendo dans le nom, l'icône ou la page [HYPOTHÈSE : mesure du risque R-8 du brief].
- Aucun émulateur Switch nommé sur la page, dans la FAQ ni dans le sondage ; la compatibilité cite RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages » ; le support Switch se voit dans l'application [DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-2].
- Vouvoiement en français, tutoiement en espagnol neutre [DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-1].
- Mesure du prix : le passage d'inscrit à précommande, sans prix tiré au hasard [DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-3].
- Inscriptions scriptées : un champ piège invisible et une limite d'inscriptions par adresse IP, dans le service ; pas de CAPTCHA tiers [DÉCISION DÉLÉGUÉE 2026-12-07].
- Données des inscrits : base légale le consentement ; aucun tiers, données sur roketlab ; une inscription est gardée au plus 12 mois après le lancement, puis supprimée ; elle est supprimée sur simple demande au contact. Ce n'est pas un avis juridique : à faire relire avant l'ouverture publique [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-15].
- Mentions légales : un emplacement marqué attend l'identité de l'éditeur ; pas d'ouverture publique sans elle (OQ-31).
- « SyncSave » reste le nom de travail jusqu'à la recherche de marques ; le code ne l'écrit qu'à un endroit, le catalogue de messages ; candidats à vérifier : Resave, Carryover, SaveRelay [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-2].

### E02: Synchro de bout en bout des sauvegardes Switch sur PC
- **Phase :** prototype. **Capacités :** CAP-2, CAP-3, CAP-4. **OKR :** OKR-3, OKR-4, OKR-6.
- Le squelette complet : un cœur Go qui trouve les sauvegardes d'Eden et de Lichii sous Windows, le moteur de synchro, et l'API de synchro avec le stockage des versions (pilote fichiers de `BlobStore`, OQ-29), ajoutés au service né avec E01.
- Portée : Windows seul, avec Eden et Lichii ; la preuve sur console à firmware alternatif va dans E06 [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-8].
- **Fait quand :** une sauvegarde faite dans Eden reprend dans Lichii sur le même PC, même hors réseau, puis dans Eden sur un second appareil de test, sans chemin saisi ; un conflit provoqué garde les deux versions.
- **Dépend de :** E01 (service), domaine (OQ-4) ; le nom d'hôte de GlitchTip (reste d'OQ-28) ne bloque pas, car le DSN est facultatif. Tranchés le 2026-12-07 : moyen de test entre appareils (OQ-7), projets GlitchTip (OQ-28), stockage sans MinIO (OQ-29). Commence une fois la page ouverte [HYPOTHÈSE : lecture de l'ordre de la porte].

Saved for this epic:
- Comparaison à trois points par empreinte (base de l'appareil, état local, version du serveur) ; refus 409 si la version du serveur a changé (recherche, §4).
- Pierres tombales pour qu'une sauvegarde supprimée ne ressuscite pas (recherche, §4).
- Fichier temporaire puis renommage atomique ; ne pas toucher un fichier encore ouvert ; attendre un fichier stable (recherche, §4).
- Ne jamais envoyer un fichier vide ou rétréci de façon implausible (recherche, §4).
- Pas de sondage du stockage par liste ; synchro sur les événements de jeu (recherche, §6).
- Eden et Lichii partagent le même UUID de profil et les mêmes TitleID sur le PC du fondateur ; 25 fichiers, 3,8 Mo (contexte).
- Chaque version garde l'appareil d'origine, la durée de la dernière session en horloge monotone et l'heure de réception par le service (UX, EC-5, UXQ-6 ; architecture AD-16).
- Test entre appareils : dans la CI, deux Démons simulés, avec des dossiers séparés, face à un seul Service ; à la main, le PC de jeu du fondateur comme premier appareil, la VM Windows de roketlab comme second [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-7].
- Pas de signature Windows au prototype (OQ-24).

### E03: Catalogue d'adaptateurs et identité des jeux
- **Phase :** MVP. **Capacités :** CAP-4. **OKR :** OKR-5, OKR-6.
- Le catalogue mis à jour à distance et les adaptateurs de la liste de départ : famille Eden, Lichii, forks de Ryujinx, Switch 2 dès qu'un émulateur la gère, RetroArch, Dolphin, PCSX2, PPSSPP et trois portages.
- **Fait quand :** sur un appareil neuf, les émulateurs installés du catalogue sont trouvés et reliés au bon jeu, sans chemin saisi.
- **Dépend de :** E02 (format des adaptateurs, moteur).

Saved for this epic:
- Identité à trois niveaux : empreinte normalisée de la ROM (règles rcheevos), identifiant interne lu dans le chemin, liaison confirmée par le joueur (recherche, §3).
- Quatre familles de clés : nom de ROM, identifiant interne, identifiant interne plus identifiant d'appareil, conteneur multi-jeux (recherche, §1).
- Énumérer les dossiers de profil existants, ne jamais les construire (règle d'Argosy, recherche §3).
- Suivre les liens d'EmuDeck jusqu'à la cible ; traiter chaque région comme un jeu distinct (recherche, §1 et §2).
- `.srm` compressé de RetroArch : gérer deflate et Zstandard (recherche, §2).
- Nom des jeux Switch : un catalogue embarqué le donne à partir du TitleID ; sinon, le client montre le TitleID au joueur pour qu'il confirme [DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-7].

### E04: Application de bureau Windows et Linux
- **Phase :** MVP. **Capacités :** CAP-5. **OKR :** OKR-3, OKR-4, OKR-5.
- Une application légère dans la zone de notification : mise en route sans mot de passe, saisie d'un code d'appairage, choix du stockage, état de chaque sauvegarde, conflits, historique, « Synchroniser maintenant ».
- **Fait quand :** un joueur installe l'application et réussit sa première synchro en moins de 10 minutes (palier Passable d'OKR-5).
- **Dépend de :** E02, E03, E07 ; mécanisme d'accroche au lancement (OQ-17, spike de E04). Tranchés le 2026-12-07 : signature de code Windows (OQ-24), méthode de connexion (OQ-26).

Saved for this epic:
- Accroches possibles : raccourcis Steam, ES-DE, lanceur propre, surveillance des processus (brief, QT-2).
- Interface légère de type Tauri, moins de 600 Ko (recherche, §6, confiance basse).
- Signer l'application avant la bêta publique, avec le moyen le moins cher auquel l'utilisateur est éligible [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-24].
- Pas d'action groupée sur plusieurs conflits au MVP : chaque choix reste délibéré [DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-9].

### E05: Steam Deck en mode Jeu
- **Phase :** MVP. **Capacités :** CAP-6. **OKR :** OKR-3, OKR-4, OKR-5.
- Un plugin Decky qui pilote le cœur : porte avant le lancement, envoi après la sortie, rattrapage au réveil, conflits à la manette.
- **Fait quand :** un jeu lancé depuis un raccourci non-Steam en mode Jeu démarre sur la dernière version.
- **Dépend de :** E04 (cœur Linux), E03 ; comportement de l'API Decky (OQ-20).

Saved for this epic:
- Le reaper de Steam tue les scripts enveloppes ; le Wi-Fi est coupé en veille (recherche, §5).
- Identifier la session par le gameID 64 bits, car `unAppID` vaut 0 pour un raccourci non-Steam (recherche, §5).
- Flatpak : la permission `home` exclut `~/.var/app` (recherche, §5).
- Le plugin Decky est gratuit ; la licence s'achète sur le site [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-3].

### E06: Client des consoles portables Linux à firmware alternatif
- **Phase :** MVP. **Capacités :** CAP-7. **OKR :** OKR-3, OKR-4, OKR-5.
- Un binaire ARM statique, empaqueté d'abord pour muOS, puis pour KNULLI, appairé par un code saisi sur un autre appareil ou dans l'espace compte web, avec RetroArch d'abord [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-12, OQ-9].
- Porte aussi la preuve sur console que le prototype ne fait pas (OQ-8).
- **Fait quand :** une sauvegarde RetroArch faite sur la console reprend sur le PC, et l'inverse, sans chemin saisi.
- **Dépend de :** E02 (cœur), E03 (adaptateur RetroArch), E07 (code d'appairage).

Saved for this epic:
- Pas d'horloge temps réel ; Wi-Fi souvent coupé ; vérification à l'extinction (recherche, §5).
- muOS : autosave de la SRAM toutes les 60 s et save state automatique qui peut l'emporter sur une sauvegarde synchronisée (recherche, §1 ; brief, R-1).
- Cohabiter avec Syncthing intégré ; partition exFAT sur KNULLI ; 128 Mo de RAM sur Miyoo Mini Plus (recherche, §5).
- Précédent : Grout publie 17 paquets par firmware (recherche, §6).

### E07: Comptes, appareils et licences
- **Phase :** MVP. **Capacités :** CAP-8. **OKR :** OKR-2, OKR-5, OKR-7.
- Le compte sans mot de passe, l'appairage par code, l'espace compte web, la récupération du compte, l'achat de la licence, la conversion des précommandes, l'achat de l'option à l'année.
- **Fait quand :** un acheteur paie, active sa licence sur trois appareils, puis retrouve son compte sur un appareil neuf [HYPOTHÈSE : récupération ajoutée en v1.6, écart 6 de l'architecture].
- **Dépend de :** E01 (fournisseur de paiement, service) ; comptes Paddle et Polar ouverts par l'utilisateur (porte 1). Tranchés le 2026-12-07 : prix et essai (OQ-1), canaux de vente (OQ-3), connexion et récupération (OQ-26), validité hors ligne (OQ-30).

Saved for this epic:
- Paddle en principal, Polar en secours, deux marchands de référence qui gèrent la TVA [DÉCISION DÉLÉGUÉE 2026-12-07 : porte 1] ; pas Lemon Squeezy, qui ferme le 31 mars 2027 ; Stripe examine les services de sauvegarde de fichiers (recherche, D6).
- Gestion des clés de licence chez le marchand choisi (brief, QT-10).
- Essai gratuit de 14 jours (brief, H-7) ; licence à 12 €, précommande à 9 € remboursable jusqu'à la livraison, option hébergée à 12 € par an [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1].
- Vente directe sur le site, par le marchand de référence ; pas de boutique d'applications au MVP [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-3].
- Jeton de licence valable 30 jours hors ligne (architecture, AD-15) [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-30].

### E08: Stockage du joueur
- **Phase :** MVP. **Capacités :** CAP-2, CAP-9. **OKR :** OKR-3, OKR-5.
- Les versions vivent dans le stockage du joueur : WebDAV, donc Nextcloud, au MVP, avec la même promesse sans perte ; Google Drive et Dropbox viennent dans une seconde vague [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9].
- **Fait quand :** un joueur avec un seul compte Nextcloud synchronise entre son PC et son Steam Deck, sans que roketlab garde ses sauvegardes (roketlab garde seulement les métadonnées).
- **Dépend de :** E02 (interface de stockage), E07 (compte, espace compte web). Tranchés le 2026-12-07 : réponse de l'architecture à OQ-16 retenue (AD-13) ; dépendance au service acceptée (OQ-25).

Saved for this epic:
- Seconde vague (stories 8.2 et 8.5) : `drive.file` ne demande que la vérification de la marque chez Google ; Dropbox demande le statut de production dans les deux semaines après le 50e utilisateur. En stockage OAuth, l'export sans roketlab dépend d'un jeton d'accès encore valable.
- rclone pèse 29 à 33 Mo : trop lourd pour les consoles (recherche, §6).
- Connexion d'un compte sur une console sans navigateur (brief, QT-7).
- Élagage de l'historique dans le stockage du joueur : SyncSave le prend en charge, sans toucher aux 10 dernières versions (INV-8, précision v1.6 ; architecture AD-13).

### E09: Option hébergée ouverte aux joueurs
- **Phase :** MVP, si la page montre une demande. **Capacités :** CAP-3. **OKR :** OKR-3, OKR-4.
- Le service de roketlab ouvert aux joueurs payants, à 12 € par an : plafond de 1 Gio par compte, copie hors machine, supervision, export.
- **Fait quand :** un joueur sans stockage synchronise ses appareils, et une restauration depuis la copie hors machine réussit à l'essai.
- **Dépend de :** E02, E07 ; machine de copie hors machine (OQ-5, ouverte). Tranchés le 2026-12-07 : plafond et historique (OQ-14), protection des données (OQ-15), supervision (OQ-27).

Saved for this epic:
- Pile habituelle de roketlab : Postgres, Redis, MinIO ; Traefik et CrowdSec devant ; GlitchTip pour les erreurs (contexte). Des trois bases, SyncSave ne prend que Postgres : pas de Redis au MVP (AD-18), pas de MinIO ; les versions vont sur un volume Docker, par le pilote fichiers, sauvegardé par restic [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-29].
- Supervision : healthchecks Docker et GlitchTip, sans nouvelle pile ; à revoir si roketlab a déjà une supervision [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-27].
- Les sauvegardes hébergées sont supprimées 90 jours après la fin de l'option [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-15 ; à faire relire avant l'ouverture]. Pendant ces 90 jours, INV-15 garde la récupération et l'export ; après, seules les copies locales restent [HYPOTHÈSE : lecture d'INV-15 avec cette suppression].
- Ce que fait le service quand un compte atteint le plafond de 1 Gio : à fixer par E09, sans enfreindre INV-3 ni INV-8.
- Pas d'offre « à vie » au MVP (OQ-1) ; si elle vient, seulement plafonnée et avec préavis écrit (brief, H-7).
- Export complet des sauvegardes par le joueur [HYPOTHÈSE : recherche §6, contrepartie du code fermé].

### E10: Application Android
- **Phase :** juste après le MVP. **Capacités :** CAP-10. **OKR :** OKR-3, OKR-5.
- Une application Kotlin, émulateur par émulateur, précédée d'un prototype d'accès. Reste mince jusqu'à son lancement.
- **Fait quand :** une sauvegarde Eden ou RetroArch faite sur PC reprend sur une console Android.
- **Dépend de :** E02, E03, E07 ; prototype d'accès (OQ-21).

Saved for this epic:
- `Android/data` d'une autre application est fermé depuis Android 11 ; DocumentsProvider chez Dolphin, Eden, RetroArch ; dossier choisi par SAF chez PPSSPP et Azahar (recherche, §5).
- Services `dataSync` limités à 6 h par 24 h pour les applications qui visent Android 15 (recherche, §5).
- Réutiliser le cœur Go par gomobile ou réécrire une partie : question ouverte (recherche, §6).

**Premier epic : E01.** La porte de validation, fixée par l'utilisateur, place la page avant le prototype. E01 pose aussi le service sur roketlab, que E02 complète (architecture, AD-18). E02 suit dès que la page est ouverte [HYPOTHÈSE]. L'epic le moins sûr : E06, car les firmwares sont nombreux, sans horloge, souvent sans Wi-Fi, et la recherche ne cite aucun précédent de synchro sans perte sur ces consoles ; il commence donc avec un seul firmware. E08 porte le plus gros risque d'intégration ; il se limite donc à WebDAV au MVP [DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9].

## Décisions reportées et risques

**Décisions déléguées du 2026-12-07.** L'utilisateur a demandé à Claude de trancher lui-même les questions ouvertes (« tranche tout toi-même »). Le [registre des décisions déléguées](../decisions-deleguees-2026-12-07.md) les liste avec leurs raisons. Dans les tableaux ci-dessous, chaque question tranchée porte `[DÉCISION DÉLÉGUÉE 2026-12-07]` dans la colonne Statut, avec un renvoi au registre ; sa décision est reportée dans le corps du PRD. L'utilisateur peut reprendre une décision déléguée à tout moment. Les identifiants et les responsables d'origine ne changent pas.

**Restent ouvertes, pour l'utilisateur seul** : le domaine (OQ-4), la copie hors machine et la clé de takehome (OQ-5, OQ-6), le nom d'hôte de GlitchTip (reste d'OQ-28), l'identité de l'éditeur (OQ-31) et les démarches de la porte 1 (comptes Paddle et Polar, recherche de marques). Ce sont des faits qu'il est seul à connaître ou des actes à son nom : ce PRD ne les tranche pas. La colonne Statut dit ce qui est fait en attendant.

**Questions réservées à l'utilisateur** (notes de reprise, section 4).

| ID | Question | Statut | Qui tranche | Pour quand |
|---|---|---|---|---|
| OQ-1 | **Prix et formules** : licence, option hébergée, essai, offre « à vie » | [DÉCISION DÉLÉGUÉE 2026-12-07] licence à 12 € au lancement ; précommande à 9 €, remboursable jusqu'à la livraison ; option hébergée à 12 € par an ; essai de 14 jours ; pas d'offre « à vie » au MVP ([registre][dd-vente]) | utilisateur | avant l'ouverture de E01 |
| OQ-2 | **Nom définitif** (« SyncSave » est un nom de travail ; « SaveSync » est pris sur Steam) | [DÉCISION DÉLÉGUÉE 2026-12-07] « SyncSave » reste le nom de travail jusqu'à la recherche de marques ; candidats à vérifier : Resave, Carryover, SaveRelay ([registre][dd-vente]). Le nom définitif suit la recherche de marques, qui reste à l'utilisateur (porte 1) | utilisateur | avant la recherche de marques (porte 1) |
| OQ-3 | **Canaux de vente** | [DÉCISION DÉLÉGUÉE 2026-12-07] vente directe sur le site, par le marchand de référence ; pas de boutique d'applications au MVP ; plugin Decky gratuit, licence achetée sur le site ([registre][dd-vente]) | utilisateur | avant E07 |
| OQ-4 | **Domaine ou sous-domaine du serveur** | **Ouverte** : il faut un domaine que l'utilisateur possède. En attendant : proposition `syncsave.<domaine déjà servi par Traefik sur roketlab>` ; l'adresse publique passe par `SYNCSAVE_PUBLIC_URL` ([registre][dd-reste]) | utilisateur | avant E01 et le déploiement de E02 |
| OQ-5 | **Copie du serveur hors machine** : sur quelle machine | **Ouverte** : il faut choisir une machine réelle. En attendant : proposition de takehome, par Tailscale, une fois sa clé d'hôte vérifiée (OQ-6) ([registre][dd-reste]) | utilisateur | avant que E02 garde de vraies sauvegardes ; au plus tard avant E09 |
| OQ-6 | **Serveur « takehome »** : sa clé d'hôte SSH a changé ou n'est pas reconnue, à vérifier | **Ouverte** : seul l'utilisateur peut vérifier la clé. En attendant : takehome n'est pas utilisé ([registre][dd-reste]) | utilisateur | avant tout usage, par exemple comme machine de copie |
| OQ-7 | **Tester la synchro entre appareils avec un seul PC** : machine virtuelle, second compte Windows, VM Windows du serveur, console empruntée | [DÉCISION DÉLÉGUÉE 2026-12-07] dans la CI, deux Démons simulés, avec des dossiers séparés, face à un seul Service ; à la main, le PC de jeu du fondateur comme premier appareil, la VM Windows de roketlab comme second ([registre][dd-tech]) | utilisateur | avant la fin de E02 |

**Décisions prises ici à la place de l'utilisateur** (v1.5), tranchées par délégation le 2026-12-07.

| ID | Question | Statut | Qui tranche | Pour quand |
|---|---|---|---|---|
| OQ-8 | **Portée du prototype** : Eden et Lichii sous Windows seulement, ou aussi une console à firmware alternatif comme le proposait le brief (CS-3) | [DÉCISION DÉLÉGUÉE 2026-12-07] Windows seul, avec Eden et Lichii ; la preuve sur console à firmware alternatif va dans E06 ([registre][dd-vente]) | utilisateur | avant le début de E02 |
| OQ-9 | **Ambition du MVP** : faut-il reporter une part de E08 (Google Drive, Dropbox), E09 ou de la largeur de E03 ; quel epic lui semble le moins sûr | [DÉCISION DÉLÉGUÉE 2026-12-07] stockage du joueur au MVP : WebDAV, donc Nextcloud, seulement ; Google Drive et Dropbox en seconde vague ; E09 n'ouvre que si la page montre une demande ; E06 commence avec un seul firmware ; E08 est l'epic au plus gros risque d'intégration ([registre][dd-vente]) | utilisateur | après la porte, avant les epics du MVP |
| OQ-10 | **Paliers des OKR** : tous les paliers sauf les Passable d'OKR-1 et d'OKR-2, et les seuils des contre-mesures | [DÉCISION DÉLÉGUÉE 2026-12-07] paliers et seuils proposés retenus ; revus après E02 ([registre][dd-vente]) | utilisateur | avant la fin de E02 |
| OQ-11 | **Télémétrie** : rapports anonymes à accord explicite pour mesurer OKR-3 à OKR-6 | [DÉCISION DÉLÉGUÉE 2026-12-07] rapports anonymes, désactivés par défaut, envoyés seulement avec l'accord explicite du joueur (INV-19) ; voir R-11 ([registre][dd-vente]) | utilisateur | avant E04 |
| OQ-12 | **Firmwares de départ** : un ou deux parmi muOS, KNULLI, ROCKNIX | [DÉCISION DÉLÉGUÉE 2026-12-07] muOS d'abord, KNULLI ensuite ([registre][dd-vente]) | utilisateur, à l'ouverture de E06 | avant E06 |
| OQ-13 | **Liste de départ hors Switch** : émulateurs et portages | [DÉCISION DÉLÉGUÉE 2026-12-07] la liste du PRD : RetroArch, Dolphin, PCSX2, PPSSPP, Ship of Harkinian, 2 Ship 2 Harkinian, Zelda64Recomp ([registre][dd-vente]) | utilisateur, à l'ouverture de E03 | avant E03 |
| OQ-14 | **Historique et plafond** : nombre de versions gardées, durée, plafond par compte de l'option hébergée | [DÉCISION DÉLÉGUÉE 2026-12-07] les 10 dernières versions et toutes celles de moins de 30 jours ; option hébergée plafonnée à 1 Gio par compte ([registre][dd-vente]) | utilisateur, avec E09 | avant E09 |
| OQ-15 | **Protection des données des joueurs** : obligations liées à l'hébergement de leurs sauvegardes, et aux e-mails de la liste d'attente | [DÉCISION DÉLÉGUÉE 2026-12-07] base légale : le consentement ; aucun tiers, données sur roketlab ; une inscription est gardée au plus 12 mois après le lancement, puis supprimée, et supprimée sur simple demande au contact ; les sauvegardes hébergées sont supprimées 90 jours après la fin de l'option. Ce n'est pas un avis juridique : à faire relire avant l'ouverture publique ([registre][dd-donnees]) | utilisateur | avant E01 pour les inscrits ; avant l'ouverture de E09 pour les sauvegardes |

**Décisions techniques laissées aux epics et à l'architecture.**

| ID | Question | Statut | Qui tranche | Pour quand |
|---|---|---|---|---|
| OQ-16 | **Mode stockage du joueur** : où vivent les métadonnées et la base de chaque appareil ; comment refuser une écriture concurrente chez chaque fournisseur ; comment une console reçoit l'accès au stockage | [DÉCISION DÉLÉGUÉE 2026-12-07] réponse de l'architecture retenue (AD-13) ; le spike de E08 garde les portées Google et Dropbox (seconde vague) et la durée des jetons ([registre][dd-tech]) | architecte (arch-spine) | avant E08 |
| OQ-17 | **Accroche au lancement sur le bureau** : raccourcis Steam, ES-DE, lanceur propre ou surveillance des processus | [DÉCISION DÉLÉGUÉE 2026-12-07] penchant de l'architecture retenu (surveillance des processus, plus une commande enveloppe pour une porte bloquante) ; le spike de E04 fixe le détail ([registre][dd-tech]) | E04, avec l'architecte | avant E04 |
| OQ-18 | **Écriture de l'index imkvdb de Ryujinx** sans le corrompre ; seconde disposition d'Eden | [DÉCISION DÉLÉGUÉE 2026-12-07] réponse de l'architecture retenue : au MVP, aucune nouvelle entrée imkvdb ; le spike de E03 lit d'abord l'écriture d'Eden et de Lichii ([registre][dd-tech]) | E03 | avant l'adaptateur Ryujinx |
| OQ-19 | **Switch 2** : quel émulateur, quelle disposition (réglages `nx2` de Lichii) | [DÉCISION DÉLÉGUÉE 2026-12-07] report de l'architecture retenu : aucun travail avant qu'un émulateur gère la Switch 2 ; E03 tranche alors ([registre][dd-tech]) | E03 | quand un émulateur gère la Switch 2 |
| OQ-20 | **API Decky** : événement de sortie par le bouton Steam ; accroche au réveil | [DÉCISION DÉLÉGUÉE 2026-12-07] approche de l'architecture retenue ; le spike de E05 sur Steam Deck fixe le détail ([registre][dd-tech]) | E05 | avant E05 |
| OQ-21 | **Accès Android** par DocumentsProvider et SAF, émulateur par émulateur | [DÉCISION DÉLÉGUÉE 2026-12-07] approche de l'architecture retenue ; le prototype de E10 tranche ([registre][dd-tech]) | E10 (prototype) | avant d'annoncer Android |
| OQ-22 | **Licence hors ligne** : délai de grâce, vérification sur les consoles | [DÉCISION DÉLÉGUÉE 2026-12-07] AD-15 retenue : jeton signé vérifié hors ligne, valable 30 jours (OQ-30) ([registre][dd-tech]) | E07 | avant E07 |
| OQ-23 | **Compatibilité entre versions et forks** d'un même émulateur (Eden et Lichii, cœurs RetroArch) | [DÉCISION DÉLÉGUÉE 2026-12-07] AD-10 retenue : synchro seulement entre liaisons de même famille de format, ou de familles déclarées compatibles, sans conversion ; spike de E02 ([registre][dd-tech]) | E02, puis E03 | avant la fin de E02 |

Le détail des réponses retenues est dans [Réponses aux questions techniques du PRD](../arch-spine-syncsave/arch-spine-syncsave.md#réponses-aux-questions-techniques-du-prd). OQ-17, OQ-19, OQ-20 et OQ-21 gardent leur spike, qui fixe le détail dans son epic.

**Nouvelles questions venues de l'architecture et de l'UX** (v1.6, plus OQ-31 en v1.7 ; identifiants repris de leur source).

| ID | Question | Statut | Qui tranche | Pour quand | Source |
|---|---|---|---|---|---|
| OQ-24 | **Signature de code Windows** : acheter un certificat pour éviter l'alerte SmartScreen, ou livrer sans signature au MVP | [DÉCISION DÉLÉGUÉE 2026-12-07] pas de signature au prototype ; signer avant la bêta publique de E04, avec le moyen le moins cher auquel l'utilisateur est éligible ([registre][dd-vente]) | utilisateur (coût) | avant E04 | [architecture](../arch-spine-syncsave/arch-spine-syncsave.md#questions-ouvertes) |
| OQ-25 | **Dépendance au service en mode stockage du joueur** : accepter que la synchro s'arrête si roketlab s'arrête | [DÉCISION DÉLÉGUÉE 2026-12-07] dépendance acceptée ; la promesse devient « vos sauvegardes restent chez vous, et l'export marche toujours » ([registre][dd-vente]) | utilisateur (promesse produit) | avant E08, et avant que la page décrive ce mode (E01) | architecture, AD-13, écart 3 |
| OQ-26 | **Connexion et récupération du compte** : clé de licence du marchand, ou code par e-mail (UX, UXQ-8) ; double confirmation de la liste d'attente (UX, ECR-02) | [DÉCISION DÉLÉGUÉE 2026-12-07] clé de licence et code d'appairage, aucun mot de passe ni e-mail au MVP ; liste d'attente : inscription simple avec consentement, sans double confirmation (ECR-02 abandonnée sur ce point) ; l'annonce du lancement demandera un relais d'e-mail, à choisir au lancement ([registre][dd-vente]) | utilisateur | avant E04 et E07 | architecture, AD-14, écart 6 ; UX, ECR-10 |
| OQ-27 | **Supervision existante sur roketlab** : Prometheus, Grafana ou une sonde extérieure, pour lire les métriques et alerter | [DÉCISION DÉLÉGUÉE 2026-12-07] pas de nouvelle pile de supervision : GlitchTip et les healthchecks Docker ; à revoir si roketlab a déjà une supervision ([registre][dd-tech]) | utilisateur | avant E02 en production | architecture |
| OQ-28 | **GlitchTip** : nom d'hôte interne, projets à créer (service, clients) | [DÉCISION DÉLÉGUÉE 2026-12-07, en partie] deux projets, `syncsave-server` et `syncsave-clients` ; le DSN passe par une variable d'environnement facultative, sans laquelle rien n'est envoyé ([registre][dd-tech]). **Reste ouvert** : le nom d'hôte interne, que l'utilisateur est seul à connaître ; en attendant, le DSN reste vide ([registre][dd-reste]) | utilisateur | avant E02 en production | architecture |
| OQ-29 | **Statut de MinIO** : édition communautaire encore maintenue en 2027, ou pilote fichiers, ou Garage | [DÉCISION DÉLÉGUÉE 2026-12-07] pas de MinIO : l'édition communautaire est archivée depuis février 2026 et ne publie plus d'images officielles. Au MVP, pilote fichiers sur un volume Docker sauvegardé par restic ; un pilote S3 reste possible derrière `BlobStore` (INV-11), avec Garage pour cible ([registre][dd-tech]) | architecte, vérification web au début de E02 | avant E02 | architecture |
| OQ-30 | **Durée de validité hors ligne de la licence** (30 jours proposés par l'architecture) | [DÉCISION DÉLÉGUÉE 2026-12-07] 30 jours ([registre][dd-vente]) | utilisateur, avec OQ-1 | avant E07 | architecture, AD-15 |
| OQ-31 | **Identité de l'éditeur** : nom ou raison sociale, et contact, pour les mentions légales (obligation en France) | **Ouverte** : acte au nom de l'utilisateur. En attendant : les mentions légales gardent un emplacement marqué ; pas d'ouverture publique sans elle ([registre][dd-reste]) | utilisateur | avant l'ouverture publique de la page (E01) | registre du 2026-12-07 |
| UXQ-1 | **Registre** : vouvoiement en français et tutoiement en espagnol neutre | [DÉCISION DÉLÉGUÉE 2026-12-07] vouvoiement en français, tutoiement en espagnol neutre ([registre][dd-donnees]) | utilisateur | avant E01 | [UX](../ux-system-syncsave/ux-system-syncsave.md#questions-ouvertes) |
| UXQ-2 | **Émulateurs Switch dans la liste de compatibilité de la page**, alors que ce PRD garde la Switch hors vitrine (R-1, E01) et que la cible 1 est le joueur Switch | [DÉCISION DÉLÉGUÉE 2026-12-07] aucun émulateur Switch nommé sur la page, ni dans la FAQ, ni dans le sondage ; la compatibilité cite RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages » ; le support Switch se voit dans l'application ([registre][dd-donnees]) | utilisateur | avant E01 | UX |
| UXQ-3 | **Test de prix sur la page** : un prix tiré au hasard par visiteur, ou deux ou trois formules affichées ensemble | [DÉCISION DÉLÉGUÉE 2026-12-07] le même prix pour tous les visiteurs ; deux formules affichées : la licence seule, et la licence avec un an d'hébergement ; la mesure est le passage d'inscrit à précommande ([registre][dd-vente]) | utilisateur | avant E01 | UX |
| UXQ-4 à UXQ-10 | **Questions du système UX** non reprises en v1.6 : porte Decky, accès d'un second appareil au stockage, nom des jeux Switch, action groupée sur les conflits, accès à l'espace compte web | [DÉCISION DÉLÉGUÉE 2026-12-07] propositions de l'UX et de l'architecture retenues. UXQ-7 : un catalogue embarqué donne le nom des jeux à partir du TitleID, sinon le TitleID est montré au joueur pour qu'il confirme. UXQ-9 : pas d'action groupée sur les conflits au MVP ([registre][dd-tech]) | UX, architecte, epics | avant l'epic concerné | UX |

**Écarts entre documents** [DÉCISION DÉLÉGUÉE 2026-12-07] : le PRD l'emporte. Les sept états d'une sauvegarde font foi, et l'architecture les reprend ([Noms partagés et coutures](#noms-partagés-et-coutures)). INV-16 admet l'exception bornée de TLS et de la licence hors ligne (précision v1.7 d'INV-16 ; architecture, écart 7) ([registre][dd-tech]).

[dd-vente]: ../decisions-deleguees-2026-12-07.md#produit-et-vente
[dd-donnees]: ../decisions-deleguees-2026-12-07.md#données-et-page-de-présentation
[dd-tech]: ../decisions-deleguees-2026-12-07.md#technique
[dd-reste]: ../decisions-deleguees-2026-12-07.md#ce-qui-reste-à-lutilisateur

**Risques pour l'ensemble.**

| ID | Risque | Ce qui est fait |
|---|---|---|
| R-1 | **Écosystème Switch instable** : avis DMCA, dépôt d'Eden bloqué, Ryujinx disparu, forks successifs. La recherche conseillait la Switch hors MVP ; l'utilisateur l'a mise au cœur | adaptateurs versionnés dans le catalogue mis à jour à distance (E03) ; jamais de ROM, clés ni firmware (INV-2) ; Switch au cœur du produit, pas en vitrine sur la page : aucun émulateur Switch nommé sur la page (UXQ-2) |
| R-2 | **Perte de données sur un serveur unique à domicile** : aucune copie hors machine connue | copie avant écriture (INV-7), historique (INV-8), volume des versions sauvegardé par restic (OQ-29), copie hors machine avant E09 (OQ-5, ouverte) |
| R-3 | **roketlab déjà chargé** (97 % du processeur au relevé), débit montant de la maison | limites de ressources (INV-12), synchro sur événements, contre-mesure CM-3 ; un conteneur de moins, sans MinIO (OQ-29) |
| R-4 | **Paiement refusé ou gelé** | deux marchands de référence, Paddle en principal et Polar en secours, avant les précommandes (porte 1) ; vocabulaire « vos sauvegardes » |
| R-5 | **Rattrapage par un outil gratuit** (Hoard, Ludonimbus, SaveState) | avancer vite ; suivi mensuel des concurrents [HYPOTHÈSE : recommandation du brief] |
| R-6 | **Marché trop petit** | porte de validation avant tout développement du MVP |
| R-7 | **Capacité d'un développeur seul face à dix epics** | MVP réduit (OQ-9) : WebDAV seul dans E08, E09 conditionnel, un seul firmware au départ de E06 ; epics futurs gardés minces jusqu'à leur lancement |
| R-8 | **Un seul PC pour tester entre appareils** | deux Démons simulés dans la CI, puis le PC du fondateur et la VM Windows de roketlab (OQ-7) |
| R-9 | **Stockage du joueur dépendant de roketlab** : si le service s'arrête, la synchro s'arrête ; seuls les versions et l'export restent (architecture, AD-13) | dépendance acceptée et promesse révisée : « vos sauvegardes restent chez vous, et l'export marche toujours » (OQ-25) ; export toujours permis (INV-15) |
| R-10 | **Compte en essai irrécupérable** sans e-mail : un joueur en essai qui perd tous ses appareils perd son compte | risque accepté avec la connexion sans e-mail (OQ-26) ; ajout d'appareils par code depuis un appareil relié ; clé de licence après l'achat ; les sauvegardes restent dans les dossiers des émulateurs |
| R-11 | **Mesures d'OKR partielles** : les rapports anonymes sont désactivés par défaut (OQ-11), donc OKR-3, OKR-4 et OKR-6 ne voient que les joueurs qui ont donné leur accord | journaux du service pour l'option hébergée (OKR-3) ; 5 tests observés avant le lancement (OKR-5) ; part des joueurs qui donnent leur accord à suivre avec les mesures [HYPOTHÈSE : risque ajouté en v1.7] |

**Portes.** Aucune date n'a été donnée : les portes ne sont pas datées.

| Porte | Condition de passage | Responsable |
|---|---|---|
| 1 | accord de deux fournisseurs de paiement, Paddle en principal et Polar en secours [DÉCISION DÉLÉGUÉE 2026-12-07 : choix des marchands], et recherche de marques ; les comptes à ouvrir et la recherche à mener sont au nom de l'utilisateur | utilisateur |
| 2 | page ouverte ; à J+28, 300 inscrits et 50 précommandes (OKR-1, OKR-2) | utilisateur |
| 3 | prototype E02 : critère « Fait quand » atteint, aucune sauvegarde non envoyée remplacée | utilisateur |
| 4 | début des epics du MVP (E03 à E09) | utilisateur |

**Suites à reporter dans les autres documents** (v1.7 ; ce PRD ne les modifie pas). Les suites de la v1.6 sont reprises par l'architecture v1.1.0 et par le système UX. Mise à jour du 2026-12-07 : les suites ci-dessous sont reprises par l'[architecture v1.2.0](../arch-spine-syncsave/arch-spine-syncsave.md) et le [système UX v1.2.0](../ux-system-syncsave/ux-system-syncsave.md), écrits le même jour ; il reste à aligner les tickets (epic E02, stories 1.3 et 2.4).
- **Architecture :** retirer MinIO d'AD-12, d'AD-18, de la pile, des conteneurs et des volumes : pilote fichiers sur un volume Docker sauvegardé par restic, pilote S3 et Garage plus tard (OQ-29) ; passer en décisions déléguées la durée de 30 jours d'AD-15 (OQ-30), AD-13 (OQ-16, OQ-25), AD-10 (OQ-23), AD-14 (OQ-26) ; noter l'exception d'INV-16 comme reprise (écart 7) ; GlitchTip à deux projets et DSN facultatif dans AD-21 (OQ-28) ; supervision sans nouvelle pile (OQ-27) ; rétention de 10 versions et 30 jours, plafond de 1 Gio (OQ-14).
- **UX :** ECR-02 sans double confirmation, avec champ piège et limite par adresse IP ; page sans émulateur Switch nommé (UXQ-2) ; deux formules au même prix, sans prix tiré au hasard (UXQ-3) ; registre confirmé (UXQ-1) ; ECR-10, ECR-21, PARC-02, PARC-04 et la conversion des précommandes alignés sur la clé de licence et le code d'appairage, la variante par e-mail passée après le MVP (OQ-26) ; UXQ-4 à UXQ-10 closes ; ECR-11 (choix du stockage) réduit à Nextcloud et WebDAV au MVP, Google Drive et Dropbox en seconde vague (OQ-9).

## Hypothèses

Les choix les plus lourds faits sans l'utilisateur. Le 2026-12-07, une partie est devenue décision déléguée ; le reste, et chaque marque `[HYPOTHÈSE : …]` encore présente dans le document, reste à valider.

**Tranchées par délégation le 2026-12-07** [DÉCISION DÉLÉGUÉE 2026-12-07 ; [registre](../decisions-deleguees-2026-12-07.md)] :

- **Le prototype porte sur le cas réel du fondateur** (Eden et Lichii sous Windows) ; la preuve sur console à firmware alternatif glisse vers E06 (OQ-8).
- **Tous les paliers d'OKR et de contre-mesures**, sauf les seuils de la porte (OQ-10), dont **les paliers d'OKR-5 à 10, 5 et 3 minutes** (EC-1).
- **La télémétrie anonyme à accord explicite**, désactivée par défaut, sert à mesurer OKR-3 à OKR-6 (OQ-11, R-11).
- **La liste de départ hors Switch** vient du brief (OQ-13) ; **le stockage du joueur se limite à WebDAV au MVP** (OQ-9).
- **L'option hébergée ouvre au MVP seulement si la page montre une demande** (brief, H-5 ; OQ-9).
- **Historique** : 10 dernières versions et toutes celles de moins de 30 jours ; plafond de 1 Gio pour l'option hébergée (INV-8, OQ-14).
- **Stockage du service derrière `BlobStore`**, pilote fichiers au MVP, sans MinIO ; il remplace l'interface « compatible S3 » de la v1.6 (INV-11, OQ-29).
- **Essai gratuit de 14 jours** (OQ-1).
- **Switch au cœur du produit, mais pas en vitrine sur la page** : aucun émulateur Switch nommé sur la page (R-1, E01, UXQ-2).
- **Connexion par la clé de licence et le code d'appairage, sans e-mail au MVP**, plutôt que le code par e-mail de l'UX (Périmètre, INV-20, R-10, OQ-26).
- **Métadonnées au service même en mode stockage du joueur**, et SyncSave responsable de l'historique dans ce mode (Noms partagés, INV-8, R-9 ; AD-13 retenue pour OQ-16, dépendance acceptée pour OQ-25).
- **Exception bornée d'INV-16** pour TLS et la licence hors ligne (précision v1.7 d'INV-16).

**Encore à valider** :

- **La page de présentation fait partie de cette initiative**, car la porte la place en tête (Périmètre, E01) ; **E02 commence une fois la page ouverte**.
- **Un compte SyncSave par joueur**, même avec son propre stockage, pour la licence et l'appairage (Noms partagés : Joueur ; E07, E08).
- **Licence jamais otage** des sauvegardes (INV-15).
- **Exclusions reprises du brief** : jeux PC classiques, partage entre joueurs, serveur chez le joueur, réglages des émulateurs (Périmètre : Jamais ; Problème et utilisateurs).
- **Ordre des pistes « plus tard »** (conversions, endpoint WebDAV, lanceurs) (Périmètre).
- **Aucune marque Nintendo** dans le nom, l'icône ou la page (R-1, E01).

Ajoutées en v1.6, pour aligner le PRD sur l'architecture et l'UX, encore à valider :

- **Aucune horloge d'appareil**, ni pour décider, ni pour présenter, ni pour mesurer ; OKR-4 et OKR-5 passent en durées monotones (INV-16).
- **Premier rapprochement traité comme un conflit** et **« Plus tard » qui lance la version de l'appareil en gardant le conflit ouvert** (INV-17, INV-18, UJ-8, UJ-4).
- **Recopie entre Eden et Lichii même hors réseau**, sans accroche au lancement (UJ-2).
- **Espace compte web dans E07** et **service né avec E01** (Périmètre, E01, E07).
- **Rapports des clients relayés par le service, seulement avec accord** (INV-19, Coutures).
- **États de licence** : en essai, essai terminé, précommandée, active, remboursée, et vérifiée ou non vérifiable sur chaque appareil (Noms partagés, INV-15).

Ajoutées en v1.7, encore à valider :

- **R-11** : les mesures d'OKR restent partielles tant que les rapports sont désactivés par défaut (OQ-11).
- **INV-15 face à la suppression à 90 jours** : la récupération des sauvegardes hébergées reste permise pendant les 90 jours qui suivent la fin de l'option, puis seules les copies locales restent (E09, OQ-15).

## Journal des modifications

| Version | Date | Changements |
|---|---|---|
| 1.7.0 | 2026-12-07 | Report des [décisions déléguées](../decisions-deleguees-2026-12-07.md) par l'utilisateur. Questions tranchées marquées `[DÉCISION DÉLÉGUÉE 2026-12-07]` : OQ-1, OQ-2, OQ-3, OQ-7, OQ-8 à OQ-27, OQ-28 en partie, OQ-29, OQ-30, UXQ-1 à UXQ-10, choix des marchands de la porte 1, écarts entre documents. Décisions reportées dans le corps : prix et formules, vente directe, prototype Windows seul, stockage du joueur limité à WebDAV au MVP, télémétrie désactivée par défaut, historique de 10 versions et 30 jours, plafond hébergé de 1 Gio, promesse révisée du stockage du joueur, connexion sans e-mail, liste d'attente sans double confirmation, licence hors ligne de 30 jours, pas de signature au prototype, rétention des données, page sans émulateur Switch nommé, champ piège et limite par adresse IP, pas de MinIO, sept états de sauvegarde, exception bornée d'INV-16 (précision, pas de changement de fond). Restent ouvertes : OQ-4, OQ-5, OQ-6, nom d'hôte de GlitchTip (OQ-28), identité de l'éditeur (OQ-31, nouvelle), comptes de paiement et recherche de marques (porte 1). Nouveaux identifiants : OQ-31, R-11. Aucun identifiant existant n'a changé ; invariants inchangés sur le fond ; découpage E01 à E10 inchangé. |
| 1.6.0 | 2026-12-07 | Alignement sur [l'architecture](../arch-spine-syncsave/arch-spine-syncsave.md) et sur [le système UX](../ux-system-syncsave/ux-system-syncsave.md), écrits à partir de la version 1.5.0 : correction des écarts EC-1 à EC-8 de l'UX et des points 1 à 6 de l'architecture, chaque correction citant son écart. Nouveaux identifiants : INV-16 à INV-20, UJ-8, R-9, R-10, OQ-24 à OQ-30, UXQ-1 à UXQ-3. |
