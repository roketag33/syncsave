---
type: epic
title: "Client des consoles portables Linux à firmware alternatif"
parent: initiative-syncsave
covers: [E06, CAP-7]
okrs: [OKR-3, OKR-4, OKR-5]
invariants: [INV-3, INV-5, INV-7, INV-9, INV-13, INV-14, INV-15, INV-16, INV-18, INV-20]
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

# Client des consoles portables Linux à firmware alternatif

## Description

Un binaire ARM statique, empaqueté d'abord pour muOS seul, KNULLI ensuite `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-12, OQ-9 : E06 commence avec un seul firmware]`, appairé par un code saisi ailleurs, avec RetroArch d'abord ; la console est aussi la preuve hors Windows écartée du prototype de E02 (OQ-8) ([PRD, E06](../../prd-syncsave/prd-syncsave.md#e06-client-des-consoles-portables-linux-à-firmware-alternatif)). C'est l'epic le moins sûr selon le PRD.

Le client de la console, c'est le Démon `syncsave` compilé pour ARM (AD-02), des scripts d'accroche au lancement et à l'extinction, et une interface texte minimale de 640 × 480 (ECR-40 à ECR-46), sans moteur web (AD-03, Paradigme et frontières). Tout se construit et se vérifie sans console physique : arborescence muOS simulée, compilation croisée linux/arm64 et linux/arm v7, tests Linux et tests du binaire arm64 sous émulation dans l'intégration continue. L'essai sur une vraie console sous muOS devient un contrôle manuel différé, fait par le fondateur.

## Outcome

Le joueur multi-appareils reprend sur sa console la partie RetroArch du PC, et l'inverse, sans chemin saisi, même après une session hors réseau.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis (INV-19) ; compte par session de la console (E06-REQ-53) | 6.2 |
| OKR-4 | délai d'envoi p95 | — | 60 s | 15 s | 5 s | durée monotone entre la sortie du jeu et l'envoi accepté (E06-REQ-52) | 6.2 |
| OKR-5 | installation → première synchro | — | 10 min | 5 min | 3 min | durée monotone depuis le premier lancement de l'application (E06-REQ-31) | 6.1 |

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-3 — Jamais d'écrasement non envoyé** (hérité ; une Version faite hors réseau reste en place jusqu'à l'envoi).
- **INV-5 — Choix du joueur** (hérité ; ECR-43).
- **INV-7 — Copie avant écriture** (hérité).
- **INV-9 — Échec visible** (hérité).
- **INV-13 — Trois langues** (hérité).
- **INV-14 — Aucun chemin à saisir** (hérité ; RetroArch de muOS trouvé à son emplacement par défaut).
- **INV-15 — Licence jamais otage** (hérité ; ECR-27 sur la console).
- **INV-16 — Aucune horloge d'appareil** (hérité ; console sans horloge temps réel, exception bornée de TLS, AD-16).
- **INV-18 — Choix reporté** (hérité ; B = Plus tard).
- **INV-20 — Aucun mot de passe SyncSave** (hérité ; appairage par code).

Liés sans être portés par l'epic : INV-1 et INV-2 (aucun save state ni ROM envoyé, AD-11), INV-19 (mesures envoyées seulement avec accord).

## Requirements

Paquet, détection, appairage et porte de lancement (story 6.1) :

- **E06-REQ-01 — Binaire statique ARM :** Le Démon doit se compiler avec `CGO_ENABLED=0` pour `linux/arm64` et `linux/arm` (v7), en plus de ses cibles actuelles. (AD-02)
- **E06-REQ-02 — Compilation croisée en CI :** L'intégration continue doit compiler `./cmd/syncsave` pour `linux/arm64` et pour `linux/arm` avec `GOARM=7` à chaque envoi sur `main`.
- **E06-REQ-03 — Paquet muOS :** Le dépôt doit produire, depuis `packaging/cfw/muos/`, une archive arm64 qui installe l'application dans le menu Applications de muOS. `[HYPOTHÈSE : format d'archive d'application de muOS ; paquet arm64 seul, aucun appareil muOS visé n'étant en v7]`
- **E06-REQ-04 — État sur la carte SD :** WHILE le Démon tourne sous muOS, il doit garder son état local dans le dossier de l'application sur la carte SD. (Conventions de cohérence)
- **E06-REQ-05 — Adresse du Service sans saisie :** Le paquet doit porter l'adresse du Service dans un fichier de configuration, sans saisie sur la console. `[HYPOTHÈSE : adresse fixée à l'empaquetage ; le domaine reste à l'utilisateur (OQ-4)]`
- **E06-REQ-06 — Firmware intact :** Le paquet ne doit modifier aucun réglage du firmware ni de RetroArch hors du dossier de l'application et de ses accroches.
- **E06-REQ-07 — Firmware reconnu :** WHEN le Démon démarre sur Linux, il doit reconnaître muOS par des marqueurs du système de fichiers que déclare le catalogue. `[HYPOTHÈSE]`
- **E06-REQ-08 — Racines par firmware :** Le catalogue doit pouvoir déclarer pour un Adaptateur des racines propres à un firmware, essayées avant ses racines Linux génériques. `[HYPOTHÈSE : extension additive du format d'Adaptateur, propriété de E03]`
- **E06-REQ-09 — RetroArch de muOS trouvé :** WHEN RetroArch de muOS garde ses sauvegardes à l'emplacement par défaut du firmware, le Démon doit les trouver sans chemin saisi. (INV-14)
- **E06-REQ-10 — Seconde carte SD :** WHERE muOS range les sauvegardes sur une seconde carte SD, le Démon doit suivre l'emplacement de stockage que muOS déclare. `[HYPOTHÈSE]`
- **E06-REQ-11 — Ni save state ni ROM :** Le Démon ne doit envoyer aucun save state de muOS ni aucune ROM lue pour calculer une empreinte. (INV-1, INV-2, AD-11)
- **E06-REQ-12 — Premier lancement :** WHEN l'application s'ouvre sur une console sans compte, elle doit proposer `account.join`, avec le focus, puis `account.start`. (ECR-40)
- **E06-REQ-13 — Code affiché :** WHEN le joueur choisit `account.join`, l'application doit afficher le Code d'appairage en grand, un QR code et le compte à rebours. (ECR-40, E07-REQ-04)
- **E06-REQ-14 — QR code sans le code :** Le QR code d'appairage doit porter l'adresse de la page de saisie de l'espace compte web, sans le Code d'appairage. `[HYPOTHÈSE]`
- **E06-REQ-15 — Nouveau code :** WHEN le joueur appuie sur X ou que le code affiché expire, l'application doit afficher un nouveau Code d'appairage.
- **E06-REQ-16 — Wi-Fi coupé à l'appairage :** IF le Service est injoignable pendant l'appairage, THEN l'application doit afficher le message Wi-Fi d'ECR-40.
- **E06-REQ-17 — Console reliée :** WHEN l'appairage aboutit, l'application doit afficher « Console reliée à votre compte. », puis l'accueil.
- **E06-REQ-18 — Rien sans compte :** WHILE la console n'a pas de compte, l'application ne doit offrir que l'appairage et la création du compte. (INV-20, États globaux)
- **E06-REQ-19 — Accueil :** L'accueil doit afficher l'état global, la liste des jeux avec six lignes visibles, l'état du Wi-Fi et « Synchroniser maintenant ». (ECR-41)
- **E06-REQ-20 — Porte avant RetroArch :** WHEN le joueur lance un jeu RetroArch depuis muOS, l'accroche doit appeler `prepare` avant le démarrage de RetroArch. `[HYPOTHÈSE : script d'enveloppe du lancement de muOS]`
- **E06-REQ-21 — Récupération longue :** IF la récupération dure plus d'1 seconde, THEN la porte doit afficher `gate.fetching`. (ECR-42)
- **E06-REQ-22 — Porte bornée :** IF la récupération n'a pas abouti en 10 secondes, THEN la porte doit démarrer le jeu, la Sauvegarde à l'état « Non vérifiée ». (AD-17)
- **E06-REQ-23 — Envoi à la sortie :** WHEN RetroArch se ferme, l'accroche doit appeler `finish` en arrière-plan, sans écran. (ECR-45)
- **E06-REQ-24 — TLS sans horloge temps réel :** Le Démon doit valider le certificat TLS du Service avec la plus grande de trois heures : heure système, date de construction du binaire, dernière heure du Service vue. (AD-16)
- **E06-REQ-25 — Heure bornée confinée :** Le Démon ne doit fonder sur l'heure bornée aucune décision, aucun tri ni aucune mesure d'une Sauvegarde ou d'une Version. (INV-16)
- **E06-REQ-26 — Heure du Service gardée :** WHEN le Démon reçoit une réponse du Service, il doit garder dans son état local l'heure que le Service y donne.
- **E06-REQ-27 — Trois langues :** Chaque texte des écrans de la console doit exister en anglais, en français et en espagnol, dans `i18n/`. (INV-13, AD-22)
- **E06-REQ-28 — Lisibilité :** L'application doit dessiner ses écrans en 640 × 480, avec un corps de 24 px et aucun texte sous 20 px. (Plancher d'accessibilité)
- **E06-REQ-29 — Sans cgo ni moteur web :** L'application doit dessiner ses écrans et lire la manette sans cgo ni moteur web. `[HYPOTHÈSE : framebuffer et événements evdev en Go pur]`
- **E06-REQ-30 — Boutons affichés :** Chaque écran doit montrer une barre d'aide des boutons actifs, aux glyphes de la disposition que déclare le firmware, sinon de la disposition Nintendo. (Primitives d'interaction)
- **E06-REQ-31 (OKR-5) — Première synchro mesurée :** WHEN la première synchro de la console aboutit, le Démon doit enregistrer en horloge monotone la durée depuis le premier lancement de l'application. `[HYPOTHÈSE : envoi seulement avec l'accord du joueur, INV-19]`

Hors réseau, extinction, rattrapage et conflits (story 6.2) :

- **E06-REQ-32 — Hors ligne au lancement :** IF le Service est injoignable au lancement d'un jeu, THEN la porte doit afficher `gate.offline` pendant 3 secondes avec « B : annuler le lancement », puis démarrer le jeu. (ECR-42)
- **E06-REQ-33 — Lancement annulé :** WHEN le joueur appuie sur B pendant `gate.offline`, la porte doit annuler le lancement du jeu.
- **E06-REQ-34 — Envoi en attente :** IF le réseau manque à la sortie du jeu, THEN le Démon doit garder la Version locale à l'état « Envoi en attente ». (AD-17)
- **E06-REQ-35 — Envoi à l'extinction :** WHEN la console s'éteint avec des Versions non envoyées et du réseau, l'accroche d'extinction doit les envoyer en affichant le message d'envoi d'ECR-45. `[HYPOTHÈSE : accroche d'extinction de muOS]`
- **E06-REQ-36 — Extinction bornée :** IF l'envoi à l'extinction n'a pas fini après 20 secondes, THEN l'accroche doit laisser la console s'éteindre et garder les Versions en attente. `[HYPOTHÈSE : 20 s, ECR-45]`
- **E06-REQ-37 — Extinction hors réseau :** IF le réseau manque à l'extinction, THEN l'accroche doit afficher pendant 1 seconde le message hors réseau d'ECR-45, puis laisser la console s'éteindre.
- **E06-REQ-38 — Rattrapage au retour du Wi-Fi :** WHEN la console retrouve le réseau, le Démon doit reprendre la file d'envoi dans les 60 secondes. `[HYPOTHÈSE : Démon léger lancé au démarrage de la console ; délai de 60 s]`
- **E06-REQ-39 — Rattrapage au démarrage :** WHEN la console démarre, le Démon doit reprendre la file d'envoi.
- **E06-REQ-40 — Version en attente protégée :** IF une Version locale de la console n'est pas encore envoyée, THEN le Démon doit refuser de la remplacer par une Version reçue. (INV-3)
- **E06-REQ-41 — Sauvegarde stable :** WHILE RetroArch réécrit la SRAM par l'enregistrement automatique de muOS, le Démon doit attendre la durée de stabilité de l'Adaptateur avant d'envoyer. (AD-07)
- **E06-REQ-42 — RetroArch ouvert :** WHILE RetroArch tourne, le Démon ne doit écrire aucune Version reçue dans ses dossiers. (AD-07)
- **E06-REQ-43 — Conflit à la porte :** IF un Conflit est ouvert au lancement d'un jeu, THEN la porte doit afficher ECR-43 avant le jeu.
- **E06-REQ-44 — Deux options égales :** ECR-43 doit présenter les deux versions empilées, avec le même poids, sans présélection ni badge, chacune avec son origine, sa durée de session et son état d'envoi. (CONF-2, INV-5)
- **E06-REQ-45 — Choix par maintien :** WHEN le joueur maintient A pendant 800 ms sur une version, le Démon doit archiver la Version locale au coffre puis reprendre la version choisie. (CONF-6, CONF-8, INV-7)
- **E06-REQ-46 — Plus tard :** WHEN le joueur appuie sur B dans ECR-43, la porte doit lancer le jeu sur la version de la console et laisser le Conflit ouvert. (CONF-7, INV-18)
- **E06-REQ-47 — Rien n'est supprimé :** ECR-43 doit afficher `conflict.reassure`. (CONF-5)
- **E06-REQ-48 — Date de l'appareil :** IF l'appareil d'origine d'une version a une horloge douteuse, THEN les détails de cette version doivent afficher `conflict.clock_warning` à côté de sa date. (CONF-3, CONF-4, INV-16)
- **E06-REQ-49 — À trancher :** WHILE des Conflits sont ouverts, l'accueil doit afficher « À trancher ({n}) » en tête et présenter les Conflits un par un. (ECR-41, UXQ-9)
- **E06-REQ-50 — Conflit né à l'envoi :** WHEN un Conflit naît pendant un envoi, l'application ne doit ouvrir aucune modale. (Choix et sécurité)
- **E06-REQ-51 — Échec visible :** IF une synchro échoue, THEN l'accueil doit afficher l'état « Échec » et sa cause jusqu'à la synchro suivante réussie. (INV-9)
- **E06-REQ-52 (OKR-4) — Délai d'envoi mesuré :** WHEN un envoi aboutit, le Démon doit enregistrer en horloge monotone le délai depuis la sortie du jeu, ou marquer la mesure « interrompue » après un redémarrage. (AD-16)
- **E06-REQ-53 (OKR-3) — Sessions sans intervention :** WHEN une session de jeu de la console se termine, le Démon doit la compter sans intervention si elle n'a connu ni Conflit, ni Échec, ni action manuelle de synchro. `[HYPOTHÈSE : définition ; envoi seulement avec l'accord du joueur, INV-19]`

Historique, réglages, licence et aide (story 6.3) :

- **E06-REQ-54 — Historique d'un jeu :** WHEN le joueur ouvre un jeu, l'application doit lister ses Versions gardées avec origine, durée de session et état d'envoi, dans l'ordre des heures du Service. (ECR-44, INV-16)
- **E06-REQ-55 — Restauration :** WHEN le joueur maintient A sur une Version de l'historique, le Démon doit archiver la Version locale au coffre puis restaurer cette Version. (ECR-44, CONF-10, INV-7)
- **E06-REQ-56 — Langue :** WHEN le joueur choisit une langue dans les réglages, l'application doit afficher tous ses textes dans cette langue. `[HYPOTHÈSE : langue du firmware par défaut, sinon anglais]`
- **E06-REQ-57 — Disposition des boutons :** WHEN le joueur change la disposition des boutons dans les réglages, l'application doit suivre cette disposition et ses glyphes. (ECR-46)
- **E06-REQ-58 — Appui simple :** WHERE le joueur a choisi l'appui simple, un appui sur A doit suffire pour choisir une version ou en restaurer une. (CONF-6, ECR-46)
- **E06-REQ-59 — Désappairer :** WHEN le joueur désappaire la console, le Démon doit demander au Service de retirer cet Appareil, puis oublier son jeton, sans toucher aux sauvegardes des dossiers. `[HYPOTHÈSE : retrait par l'Appareil lui-même, route de la story 7.1]`
- **E06-REQ-60 — Version du catalogue :** Les réglages doivent afficher la version du catalogue utilisée par le Démon. (ECR-46)
- **E06-REQ-61 — Accès à l'espace compte :** WHEN le joueur ouvre l'accès à l'espace compte, l'application doit afficher en QR code le lien d'accès à usage unique émis par le Démon. (ECR-46, E07-REQ-61)
- **E06-REQ-62 — Aide sur le save state automatique :** L'aide doit expliquer où désactiver le chargement automatique du save state de muOS, sans modifier ce réglage. (ECR-46)
- **E06-REQ-63 — Licence suspendue :** WHILE le Démon expose une cause de licence suspendue, l'application doit afficher la variante console d'ECR-27, avec l'adresse et un QR code de la page d'achat. (E07-REQ-34, ECR-27)
- **E06-REQ-64 — Récupération gardée :** WHILE l'envoi est suspendu pour la licence, l'application doit garder la porte avant le jeu, la restauration et « Récupérer mes sauvegardes ». (INV-15)
- **E06-REQ-65 — Silence pendant la validité hors ligne :** WHILE le jeton de licence reste valide hors ligne, l'application ne doit afficher aucun message de licence. (ECR-27)
- **E06-REQ-66 — Essai restant :** WHILE la licence est en essai, les réglages doivent afficher les jours d'essai restants, comptés par le Service. (États de licence, INV-16)

Distribution et mise à jour signées (story 6.4) :

- **E06-REQ-67 — Paquet publié :** La publication des clients doit ajouter le paquet muOS arm64 et son empreinte au manifeste signé que publie le Service. (AD-24)
- **E06-REQ-68 — Mise à jour vérifiée :** WHEN le Démon de la console trouve dans le manifeste une version plus récente, il doit vérifier la signature Ed25519 du manifeste et l'empreinte du paquet avant de l'installer. (AD-24)
- **E06-REQ-69 — Mise à jour refusée :** IF la signature ou l'empreinte est invalide, THEN le Démon doit refuser la mise à jour, garder la version installée et signaler l'échec. (INV-9)
- **E06-REQ-70 — Remplacement sûr :** WHEN le Démon installe une mise à jour, il doit remplacer ses fichiers par renommage atomique, sans toucher à l'état local ni aux sauvegardes.
- **E06-REQ-71 — Jamais pendant un jeu :** WHILE un jeu tourne, le Démon ne doit installer aucune mise à jour.
- **E06-REQ-72 — Clé distincte :** Le Démon doit vérifier le manifeste avec une clé publique embarquée distincte de celle du catalogue. (AD-24)

## Story Coverage Matrix

Ordre de construction : 6.1, 6.2, 6.3, 6.4 (une voie de code : `cmd/syncsave`, `internal/client/`, `packaging/cfw/muos/`).

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **6.1** | Le joueur installe le paquet muOS, appaire sa console par un code et reprend au lancement la partie RetroArch du PC, sans chemin saisi ni horloge temps réel | E06-REQ-01 à E06-REQ-31 | INV-13, INV-14, INV-16, INV-20 | OKR-5 |
| **6.2** | La console joue hors réseau, envoie à l'extinction, rattrape au retour du Wi-Fi et fait trancher un conflit par maintien de A | E06-REQ-32 à E06-REQ-53 | INV-3, INV-5, INV-7, INV-9, INV-16, INV-18 | OKR-3, OKR-4 |
| **6.3** | Le joueur restaure une version, règle la console et garde ses sauvegardes quand la licence suspend l'envoi | E06-REQ-54 à E06-REQ-66 | INV-7, INV-13, INV-15, INV-16 | — |
| **6.4** | La console se met à jour par la distribution signée et refuse un paquet modifié | E06-REQ-67 à E06-REQ-72 | INV-9 | — |

## Done when

- Dans l'intégration continue, `./cmd/syncsave` se compile pour `linux/arm64` et `linux/arm` (v7) sans cgo, et le paquet muOS est produit depuis `packaging/cfw/muos/`.
- Dans l'intégration continue, un Démon sur une arborescence muOS simulée et un Démon PC simulé, face à un seul Service : une sauvegarde RetroArch faite sur l'un reprend sur l'autre, et l'inverse, sans chemin saisi (PRD, Fait quand).
- Dans l'intégration continue, une session hors réseau garde l'envoi en attente et le rattrape au retour du réseau simulé ; un conflit se tranche par maintien de A, et B lance le jeu en laissant le conflit ouvert.
- Dans l'intégration continue, une heure système à 1970 ne fait échouer ni TLS ni la synchro (AD-16).
- Dans l'intégration continue, une licence suspendue garde la porte, la restauration et la récupération sur la console (INV-15) ; un manifeste ou un paquet modifié est refusé (AD-24).
- Contrôle manuel différé, par le fondateur, sur une vraie console sous muOS : installation, appairage, reprise au lancement d'une sauvegarde RetroArch du PC, session hors réseau rattrapée au retour du Wi-Fi, envoi à l'extinction.

## Boundaries

- Non-goal : modifier les réglages de l'émulateur ou du firmware (save state automatique de muOS expliqué, jamais changé).
- Non-goal : saisie d'une clé de licence ou achat à la manette ; la console renvoie à l'espace compte web et à la page d'achat par QR code (ECR-27, Modèles de composants, OQ-3, OQ-26).
- Plus tard dans E06 : KNULLI (partition exFAT, autres chemins), ouvert quand le contrôle manuel sous muOS est passé `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-12, OQ-9]` ; ROCKNIX hors du départ.
- Plus tard : autres émulateurs sur console (DraStic), intégration aux lanceurs, endpoint WebDAV compatible RetroArch (PRD, Plus tard).
- Touch point : adaptateur RetroArch, empreinte des ROM et format d'Adaptateur — consommés, l'extension des racines par firmware est ajoutée ici de façon additive ; owner : epic-catalogue-et-identite-des-jeux (story 3.5).
- Touch point : Cœur et Démon — consommés ; owner : epic-synchro-switch-sur-pc.
- Touch point : compte, Code d'appairage, retrait d'un Appareil (7.1), jeton de licence et cause de suspension (7.2), lien d'accès à l'espace compte (7.3) — consommés ; owner : epic-comptes-appareils-licences.
- Touch point : manifeste signé des clients et sa clé (AD-24) — consommés ; owner : epic-application-de-bureau.
- Touch point : stockage du joueur (WebDAV) sur la console, identifiant remis par le Service (AD-13) — consommé sans écran ici ; owner : epic-stockage-du-joueur.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E06 ; Invariants ; Parcours UJ-3, UJ-4
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-02, AD-03, AD-07, AD-11, AD-13, AD-14, AD-16, AD-17, AD-24 ; Conventions de cohérence ; Monorepo ; Décisions explicitement reportées
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#console-à-firmware-alternatif-e06
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-05--appairer-une-console-et-reprendre-dans-le-train
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Produit et vente ; Le 2026-12-08 ; Ce qui reste à l'utilisateur

## Notes

- Open question: OQ-12 — firmwares de départ (un ou deux parmi muOS, KNULLI, ROCKNIX), à choisir par l'utilisateur. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : muOS d'abord, KNULLI ensuite ; ROCKNIX hors du départ. E06 commence avec un seul firmware (OQ-9).
- Open question: Une console physique est nécessaire pour tester (OQ-7). (utilisateur) → Toujours ouvert au 2026-12-07 : OQ-7 n'a tranché que le second appareil de E02 ; une console sous muOS reste à fournir par l'utilisateur. → Mis à jour le 2026-12-08 : ne bloque plus la construction (décision ci-dessous) ; reste nécessaire au contrôle manuel différé du Done when.
- Open question: Recommandation : John (`prd-epic`) dans un chat neuf une fois OQ-12 tranchée, vu le risque de l'epic. → OQ-12 tranchée le 2026-12-07 : la recommandation s'applique maintenant, à l'ouverture de E06. → Mis à jour le 2026-12-08 : voir la décision « Pas de `prd-epic` ».
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0 : muOS seul au départ, KNULLI ensuite (OQ-12, OQ-9) ; la console porte la preuve hors Windows (OQ-8).
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Porte d'epic levée : `after: [epic-synchro-switch-sur-pc]` devient `after: []`. La seule story restante de E02, la 2.4 (déploiement sur roketlab), attend un domaine que seul l'utilisateur peut choisir (OQ-4), alors que E06 n'a besoin que du Démon et du moteur construits par les stories 2.1 à 2.3. E03 et E07 ont été levés pour la même raison le même jour. Les dépendances restent au niveau des stories : 6.1 après 3.5 et 7.1 ; 6.3 après 7.2 et 7.3 ; 6.4 après 4.1.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Pas de `prd-epic` : le PRD (E06, UJ-3, UJ-4, Invariants), l'arch-spine (AD-02, AD-03, AD-07, AD-16, AD-17, AD-24) et l'UX (ECR-40 à ECR-46, CONF-1 à CONF-10, PARC-05) fixent le parcours, les écrans et les cas d'échec. Ce qui reste inconnu tient à muOS lui-même (chemins, accroches, format du paquet) : c'est un fait à lire sur le firmware, pas une question produit ; les builders le prennent dans la documentation publique de muOS et le marquent `[HYPOTHÈSE]`, et les chemins vivent dans le catalogue, corrigeables sans nouvelle version (AD-09). Recommandations non bloquantes, en chat neuf : Winston (`arch-epic` E06) pour les accroches de muOS et le rendu sans cgo ; Sally (`ux-epic` E06) pour la variante console d'ECR-27 et les textes d'aide d'ECR-46.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Construire sans console physique : chaque story se vérifie dans l'intégration continue par une arborescence muOS simulée (fixtures sous `testdata/`), la compilation croisée linux/arm64 et linux/arm v7, des tests Linux, et le binaire arm64 lancé sous émulation qemu-user. L'essai sur une vraie console est un contrôle manuel différé, fait par le fondateur, noté dans le Verify de chaque story et dans le Done when. Les stories gardent `hitl: false` et aucun `plan_checkpoint`, comme E07.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Découpage en quatre stories, une voie de code. Les ids 1 et 2 gardent leur sens (appairage et reprise RetroArch ; hors réseau, extinction et conflits) ; l'ancienne 2 portait aussi l'historique, les réglages et la licence, qui passent à l'id neuf 3 parce qu'ils attendent 7.2 et 7.3 ; la distribution signée prend l'id neuf 4, seule à attendre E04. Ainsi le chemin le plus risqué (binaire ARM, détection sous muOS, appairage, porte) ne dépend que de 3.5 et 7.1.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — La 6.1 attend la 3.5 (RetroArch et empreinte des ROM), plus la 3.4 : E06 ne consomme que RetroArch, et la 3.4 ajoute les portages et la recette de toute la liste sur PC et Steam Deck. La 4.1 passe de la 6.1 à la 6.4 : le Démon Linux se compile sans E04, seule la distribution signée (AD-24) en vient. Si E04 place le manifeste signé dans une autre story que la 4.1, repointer l'`after` de la 6.4.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — KNULLI reste dans E06, plus tard, sans story pour l'instant : il entre quand le contrôle manuel sous muOS est passé (OQ-9 : un seul firmware au départ).
- Assumption: Cibles : paquet muOS arm64 seul ; `linux/arm` v7 se compile en CI pour tenir AD-02, sans paquet tant qu'aucun firmware visé ne l'exige. `[HYPOTHÈSE]`
- Assumption: Chemins de muOS (stockage des sauvegardes RetroArch, dossier des applications, marqueurs du firmware), format du paquet et accroches de lancement et d'extinction sont pris dans la documentation publique de muOS ; les chemins vont dans le catalogue, les accroches dans `packaging/cfw/muos/`. `[HYPOTHÈSE]`
- Assumption: L'état local reste le fichier `state.json` du Démon (choix de la story 2.1, sans SQLite) : l'hypothèse « SQLite pur Go sur ARM v7 » de l'arch-spine n'a plus d'objet tant que ce choix tient. `[HYPOTHÈSE]`
- Assumption: Un Démon léger tourne en arrière-plan tant que la console est allumée, lancé par le script de démarrage du paquet ; il sonde l'état du réseau local (jamais le stockage, AD-17) pour rattraper l'envoi. Sans lui, le rattrapage se fait à la prochaine accroche. `[HYPOTHÈSE]`
- Assumption: L'heure bornée de TLS (E06-REQ-24) et celle de la licence (E07-REQ-27) partagent le même code ; la première story construite des deux l'écrit, l'autre la réutilise. `[HYPOTHÈSE]`
- Assumption: Le Démon de la console n'entre pas en concurrence avec un Syncthing du firmware : un fichier écrit par Syncthing est un changement local ordinaire, et la décision par empreinte garde la sécurité (INV-3, INV-6). `[HYPOTHÈSE]`
- Open question: Adresse du Service portée par le paquet : elle dépend du domaine (OQ-4), qui revient à l'utilisateur. En attendant, le paquet lit l'adresse d'un fichier de configuration, renseigné à l'empaquetage ; la CI utilise une adresse de test. (utilisateur, ne bloque pas la construction)
- Open question: Console physique sous muOS pour le contrôle manuel différé : quel modèle, et quand. (utilisateur, ne bloque pas la construction)
