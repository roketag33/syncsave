---
type: epic
title: "Synchro de bout en bout des sauvegardes Switch sur PC"
parent: initiative-syncsave
covers: [E02, CAP-2, CAP-3, CAP-4]
okrs: [OKR-3, OKR-4, OKR-6]
invariants: [INV-1, INV-2, INV-3, INV-4, INV-5, INV-6, INV-7, INV-8, INV-9, INV-10, INV-11, INV-12, INV-14, INV-16, INV-17, INV-18, INV-19]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
after: []
refined: true
risk: high
---

# Synchro de bout en bout des sauvegardes Switch sur PC

## Description

Le squelette complet du produit, sur le cas réel du fondateur : un cœur Go qui trouve les sauvegardes d'Eden et de Lichii sous Windows, le moteur de synchro sans perte, le Démon `syncsave` en ligne de commande, et l'API de synchro avec le stockage des versions (MinIO), ajoutés au Service né avec E01 ([PRD, E02](../../prd-syncsave/prd-syncsave.md#e02-synchro-de-bout-en-bout-des-sauvegardes-switch-sur-pc) ; AD-01 à AD-08, AD-10 à AD-12, AD-16, AD-17, AD-20, AD-21, AD-23). Le prototype passe la porte 3 ; aucune interface graphique ici (E04).

## Outcome

Le fondateur reprend dans Lichii, puis sur un second appareil, une partie faite dans Eden, sans chemin saisi et sans jamais perdre une sauvegarde non envoyée (INV-3, CM-1), ce qui pose la mesure d'OKR-3, OKR-4 et OKR-6.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions récupérées avant et envoyées après sans action du joueur | — | 95 % [HYPOTHÈSE] | 99 % [HYPOTHÈSE] | 99,9 % [HYPOTHÈSE] | enregistrement par le Démon ; relais consenti (INV-19, OQ-11) | S3, S4 |
| OKR-4 | délai sortie du jeu → Version acceptée, p95 | — | 60 s [HYPOTHÈSE] | 15 s [HYPOTHÈSE] | 5 s [HYPOTHÈSE] | durée en horloge monotone mesurée par le Démon (INV-16) | S2, S4 |
| OKR-6 | émulateurs du catalogue trouvés sans chemin saisi | — | 85 % [HYPOTHÈSE] | 95 % [HYPOTHÈSE] | 99 % [HYPOTHÈSE] | enregistrement par le Démon : détection seule ou liaison à la main | S1, S4 |

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-1 — Sauvegardes seulement** (hérité).
- **INV-2 — Aucun contenu protégé** (hérité).
- **INV-3 — Jamais d'écrasement non envoyé** (hérité).
- **INV-4 — Conflit, deux versions** (hérité).
- **INV-5 — Choix du joueur** (hérité).
- **INV-6 — Jamais l'horloge** (hérité).
- **INV-7 — Copie avant écriture** (hérité).
- **INV-8 — Historique** (hérité).
- **INV-9 — Échec visible** (hérité).
- **INV-10 — Auto-hébergé** (hérité).
- **INV-11 — Stockage portable** (hérité).
- **INV-12 — Ressources bornées** (hérité).
- **INV-14 — Aucun chemin à saisir** (hérité).
- **INV-16 — Aucune horloge d'appareil** (hérité).
- **INV-17 — Premier rapprochement** (hérité).
- **INV-18 — Choix reporté** (hérité).
- **INV-19 — Rapports consentis** (hérité).

## Requirements

- **E02-REQ-01 — Détection :** WHEN le Démon démarre sous Windows, il doit trouver Eden et Lichii à leur emplacement par défaut, sans chemin saisi.
- **E02-REQ-02 — Profils énumérés :** Le Démon doit énumérer les dossiers de profil existants, sans jamais en créer.
- **E02-REQ-03 — Choix du profil :** IF un émulateur a plusieurs profils, THEN le Démon doit demander au joueur de choisir un profil, une fois par Appareil.
- **E02-REQ-04 — Clé canonique :** Le Démon doit identifier chaque Sauvegarde par système, TitleID, famille de format et emplacement.
- **E02-REQ-05 — Même jeu, deux émulateurs :** WHEN Eden et Lichii gardent le même TitleID, le Démon doit relier leurs deux Liaisons locales à la même Sauvegarde.
- **E02-REQ-06 — Motifs de l'Adaptateur :** Le Démon doit inclure dans une Version seulement les fichiers qui correspondent aux motifs de sauvegarde de l'Adaptateur.
- **E02-REQ-07 — Liste de refus :** IF un fichier figure dans la liste de refus globale du Cœur, THEN le Démon doit l'exclure de toute Version.
- **E02-REQ-08 — Catalogue v0 :** Le Démon doit lire les Adaptateurs `eden` et `lichii` depuis un catalogue embarqué au format v0.
- **E02-REQ-09 — Version adressée :** WHEN le Démon prépare un envoi, il doit produire une Version identifiée par l'empreinte SHA-256 de son manifeste canonique.
- **E02-REQ-10 — Validation conditionnelle :** WHEN le Démon valide une Version, le Service doit en faire la Tête seulement si la Tête égale la base attendue.
- **E02-REQ-11 — Divergence gardée :** IF la Tête diffère de la base attendue, THEN le Service doit ouvrir un Conflit qui garde les deux Versions.
- **E02-REQ-12 — Refus 409 :** IF la Tête diffère de la base attendue, THEN le Service doit répondre 409 avec la Tête courante.
- **E02-REQ-13 — Stockage portable :** Le Service doit ranger les blobs des Versions par l'interface BlobStore, dans un MinIO privé.
- **E02-REQ-14 — Métadonnées de Version :** WHEN le Service accepte une Version, il doit enregistrer l'Appareil d'origine, la durée de la dernière session et l'heure de réception.
- **E02-REQ-15 — Plafond :** IF une Version dépasse le plafond de taille, THEN le Service doit la refuser.
- **E02-REQ-16 — Jeton inconnu :** IF une requête porte un jeton d'Appareil inconnu, THEN le Service doit la refuser.
- **E02-REQ-17 — Locataire :** Le Service doit filtrer chaque requête sur le Joueur du jeton d'Appareil.
- **E02-REQ-18 — Enrôlement provisoire :** WHEN le fondateur lance la commande d'enrôlement, le Service doit émettre un jeton d'Appareil pour son compte.
- **E02-REQ-19 — Erreurs normalisées :** Le Service doit répondre à chaque erreur de l'API `/v1` au format RFC 9457, avec un code stable.
- **E02-REQ-20 — API locale :** Le Démon doit offrir chaque opération par son API locale sur `127.0.0.1` et par une sous-commande `syncsave`.
- **E02-REQ-21 — Instance unique :** IF une seconde instance du Démon démarre sur le même état local, THEN elle doit refuser de démarrer.
- **E02-REQ-22 (OKR-6) — Détection mesurée :** WHEN la détection finit, le Démon doit enregistrer chaque émulateur trouvé seul ou lié à la main.
- **E02-REQ-23 — Décision à trois points :** Le Cœur doit choisir envoi, récupération, conflit ou rien en comparant base, état local et Tête connue, par empreinte seulement.
- **E02-REQ-24 — Copie avant écriture :** WHEN le Démon va écrire une Version reçue, il doit d'abord archiver la version locale dans le coffre.
- **E02-REQ-25 — Écriture atomique :** Le Démon doit écrire une Version reçue dans un emplacement temporaire voisin, puis la mettre en place par renommage.
- **E02-REQ-26 — Émulateur ouvert :** IF le processus de l'émulateur de la Liaison tourne, THEN le Démon doit reporter l'écriture jusqu'à sa fermeture.
- **E02-REQ-27 — Empreinte fraîche :** WHEN le Démon va écrire une Version reçue, il doit recalculer juste avant l'empreinte complète des fichiers locaux.
- **E02-REQ-28 — Jamais d'écrasement non envoyé :** IF une Liaison porte une modification non envoyée, THEN le Démon doit refuser d'y écrire une Version reçue.
- **E02-REQ-29 — Propagation locale :** WHEN une nouvelle Version d'Eden est prête, le Démon doit l'écrire dans Lichii si Lichii est fermé et sans modification non envoyée.
- **E02-REQ-30 — Propagation hors réseau :** WHILE le Service est injoignable, le Démon doit faire la propagation locale entre Eden et Lichii.
- **E02-REQ-31 — Conflit local :** IF Eden et Lichii ont tous deux écrit depuis leur base commune, THEN le Démon doit ouvrir un Conflit.
- **E02-REQ-32 — Famille de format :** IF deux Liaisons n'ont ni la même famille de format ni des familles déclarées compatibles, THEN le Démon doit refuser de les synchroniser.
- **E02-REQ-33 — Suppression jamais propagée :** IF une Sauvegarde disparaît localement, THEN le Démon doit la passer à l'état « absente » sans propager de suppression.
- **E02-REQ-34 — Fichier stable :** Le Démon doit attendre la durée de stabilité de l'Adaptateur avant d'envoyer une Sauvegarde.
- **E02-REQ-35 — Rétrécissement :** IF une Version est vide ou plus petite que la moitié de sa base, THEN le Démon doit refuser de l'envoyer sans confirmation du joueur.
- **E02-REQ-36 — Envoi à la sortie :** WHEN l'opération `finish` s'exécute, le Démon doit envoyer la nouvelle Version de la Sauvegarde.
- **E02-REQ-37 — File d'envoi :** IF le Service est injoignable à la sortie, THEN le Démon doit garder la Version en file, à l'état « Envoi en attente ».
- **E02-REQ-38 — Rattrapage :** WHEN le Démon démarre, se réveille ou retrouve le réseau, il doit reprendre la file d'envoi.
- **E02-REQ-39 — Synchroniser maintenant :** WHEN le joueur lance « Synchroniser maintenant », le Démon doit synchroniser toutes les Liaisons.
- **E02-REQ-40 — Sept états :** Le Démon doit exposer pour chaque Sauvegarde un des sept états du diagramme d'états du PRD.
- **E02-REQ-41 — Échec visible :** IF un envoi est refusé ou le stockage est en erreur, THEN le Démon doit passer la Sauvegarde à l'état « Échec » avec sa cause.
- **E02-REQ-42 (OKR-4) — Délai d'envoi :** WHEN le Service accepte une Version envoyée par `finish`, le Démon doit enregistrer le délai depuis la sortie, en horloge monotone.
- **E02-REQ-43 — Porte avant le jeu :** WHEN l'opération `prepare` s'exécute, le Démon doit récupérer la Tête avant le jeu, en bloquant au plus 10 secondes.
- **E02-REQ-44 — Non vérifiée :** IF le Service ne répond pas dans le délai de la porte, THEN le Démon doit passer la Sauvegarde à l'état « Non vérifiée ».
- **E02-REQ-45 — Traduction du profil :** WHEN le Démon écrit une Version reçue, il doit la placer sous l'UUID de profil local de cet Appareil.
- **E02-REQ-46 — Rapprochement identique :** WHEN une Liaison rejoint une Sauvegarde du compte avec un contenu identique, le Démon doit la rapprocher sans Conflit.
- **E02-REQ-47 — Rapprochement différent :** IF une Liaison rejoint une Sauvegarde du compte avec un contenu différent sans base commune, THEN le Service doit ouvrir un Conflit.
- **E02-REQ-48 — Création concurrente :** WHEN deux Appareils créent la même Sauvegarde en même temps, le Service doit garder une seule Sauvegarde et ouvrir un Conflit.
- **E02-REQ-49 — Conflit présenté :** WHEN un Conflit existe, le Démon doit fournir ses deux Versions avec origine, durée de session, heure de réception et taille.
- **E02-REQ-50 — Choix du joueur :** WHEN le joueur choisit une Version d'un Conflit, le Démon doit la valider comme Tête, avec la Tête courante pour base.
- **E02-REQ-51 — Choix reporté, version locale :** IF le joueur reporte le choix, THEN le Démon doit laisser en place la version de cet Appareil pour le jeu.
- **E02-REQ-52 — Choix reporté, conflit ouvert :** IF le joueur reporte le choix, THEN le Service doit garder le Conflit ouvert.
- **E02-REQ-53 — Historique :** Le Service doit garder les 10 dernières Versions de chaque Sauvegarde, sa Tête et les Versions de tout Conflit ouvert.
- **E02-REQ-54 — Restauration :** WHEN le joueur restaure une Version de l'historique, le Démon doit la valider comme nouvelle Tête.
- **E02-REQ-55 — Flux de changements :** Le Démon doit apprendre les nouvelles Têtes par le flux de changements du Service, sans lister le stockage.
- **E02-REQ-56 (OKR-3) — Session mesurée :** WHEN une session de jeu se termine, le Démon doit enregistrer si la récupération et l'envoi ont réussi sans action du joueur.
- **E02-REQ-57 — Pile complétée :** La pile `syncsave` de roketlab doit faire tourner l'API de synchro et MinIO à côté du Service et de Postgres.
- **E02-REQ-58 — MinIO interne :** MinIO doit écouter seulement sur le réseau interne `syncsave-internal`.
- **E02-REQ-59 — Copie nocturne :** Le conteneur de copie doit copier chaque nuit la base et les blobs dans un dépôt restic chiffré, hors du volume de production.
- **E02-REQ-60 — Restauration de la copie :** WHEN le fondateur restaure la copie à l'essai, la pile restaurée doit retrouver les Versions de la veille.
- **E02-REQ-61 — Erreurs du Service :** WHEN le Service rencontre une erreur interne, il doit l'envoyer à GlitchTip.
- **E02-REQ-62 — Sondes internes :** Le Service doit exposer `/healthz`, `/readyz` et `/metrics` sur le réseau interne seulement.
- **E02-REQ-63 — Rapports consentis :** IF le joueur n'a pas donné son accord explicite, THEN le Démon ne doit envoyer aucun rapport au Service.
- **E02-REQ-64 — Relais anonymisant :** WHEN le Service reçoit un rapport consenti, il doit retirer les chemins personnels avant de le transmettre.

## Story Coverage Matrix

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **S1** | Le Démon trouve les sauvegardes d'Eden et de Lichii et en envoie une Version au Service (squelette de bout en bout, pile de développement avec MinIO) | E02-REQ-01 à E02-REQ-22 | INV-1, INV-2, INV-4, INV-6, INV-11, INV-12, INV-14, INV-16 | OKR-6 |
| **S2** | La sauvegarde passe d'Eden à Lichii sur le même PC, même hors réseau, et part au retour du réseau | E02-REQ-23 à E02-REQ-42 | INV-3, INV-6, INV-7, INV-9, INV-16 | OKR-4 |
| **S3** | Une sauvegarde reprend sur un second appareil, et un conflit garde les deux versions | E02-REQ-43 à E02-REQ-56 | INV-3, INV-4, INV-5, INV-8, INV-9, INV-14, INV-17, INV-18 | OKR-3 |
| **S4** | Les sauvegardes du fondateur passent par roketlab et survivent à une perte du serveur | E02-REQ-57 à E02-REQ-64 | INV-10, INV-11, INV-12, INV-19 | OKR-3, OKR-4, OKR-6 |

## Done when

- Une sauvegarde faite dans Eden reprend dans Lichii sur le même PC, même hors réseau, puis dans Eden sur un second appareil de test, sans chemin saisi (PRD, Fait quand ; INV-14).
- Un conflit provoqué garde les deux versions, et le choix du joueur laisse l'autre dans l'historique (INV-4, INV-5, INV-8).
- La suite de cas fixes du moteur passe : conflit, rétrécissement, première liaison, hors réseau, deux Liaisons sur un PC ; aucune livraison si un test de non-écrasement échoue (INV-3, CM-1).
- Sur roketlab, la pile complète reste sous 1 cœur au p95 et une restauration de la copie nocturne réussit à l'essai (INV-12, CM-3, AD-20).
- Le Démon enregistre en horloge monotone le délai d'envoi (OKR-4), la réussite des sessions (OKR-3) et la détection seule (OKR-6).

## Boundaries

- Non-goal : interfaces graphiques (E04, E05, E06) ; le Démon s'utilise ici en ligne de commande.
- Non-goal : compte, appairage par code, licence (E07) ; un enrôlement provisoire par commande d'administration le remplace pour le prototype.
- Non-goal : adaptateurs hors Eden et Lichii, catalogue signé et mis à jour à distance (E03) ; accroche au lancement définitive (E04, OQ-17).
- Non-goal : Linux, Steam Deck et ARM (E04 à E06), même si le code reste sans cgo (AD-02).
- Touch point : Service, Postgres et pile Compose — étendus ; owner : epic-page-et-precommandes (story 1.1).
- Touch point : GlitchTip existant — reçoit les erreurs du Service ; owner : utilisateur (OQ-28).

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E02 (notes « Saved for this epic ») ; Noms partagés (diagramme d'états) ; Parcours UJ-1, UJ-2, UJ-4, UJ-8
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-01 à AD-08, AD-10 à AD-12, AD-16, AD-17, AD-20, AD-21, AD-23 ; Conventions de cohérence ; Index des contrats)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-détat
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-03--même-pc--eden-puis-lichii
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-04--second-pc--rapprochement-et-reprise
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md, section L'usage réel du fondateur

## Notes

- Decision: 2026-12-07 — Pas de `prd-epic` pour E02 : le PRD (Fait quand, notes « Saved for this epic »), l'architecture (AD-01 à AD-23) et l'UX (CONF, PARC-03, PARC-04) fixent le fonctionnement et les cas d'échec. Recommandation non bloquante : Winston (`bmad-agent-architect`, `arch-epic` E02) dans un chat neuf pour les charges utiles `/v1`, l'API locale et les colonnes, que l'architecture reporte à cet `arch-epic`.
- Decision: 2026-12-07 — Quatre stories en une seule voie de code (Cœur, Démon, Service) : squelette d'envoi, propagation sur le même PC, second appareil et conflits, exploitation sur roketlab. La quatrième sépare le domaine de panne de l'exploitation (copie, GlitchTip, sondes) et son besoin d'accès à roketlab.
- Source conflict: L'architecture (« États de Sauvegarde ») liste six états, dont « absente », sans « Envoi en attente » ni « Échec » ; le PRD v1.6 impose sept états à l'affichage. Le PRD l'emporte (E02-REQ-40) ; « absente » reste un état interne du Démon (AD-07) [HYPOTHÈSE].
- Decision: 2026-12-07 — Le PRD v1.6 l'emporte sur les six états de l'architecture (règle de l'utilisateur, voir l'initiative) : sept états exposés (E02-REQ-40).
- Source conflict: L'architecture (AD-07) ouvre un Conflit dès que l'Appareil et le Service ont chacun une Version à la première liaison ; le PRD v1.6 (INV-17, UJ-8) rapproche sans conflit un contenu identique. Le PRD l'emporte (E02-REQ-46). → Résolu le 2026-12-07 : AD-07 v1.1.0 n'ouvre pas de Conflit si les identifiants de Version sont égaux (INV-17).
- Decision: 2026-12-07 — Le PRD v1.6 l'emporte sur AD-07 (règle de l'utilisateur) : un contenu identique se rapproche sans conflit (E02-REQ-46, INV-17).
- Decision: 2026-12-07 — Les stories 1.2 et 1.3 et les stories 2.1 à 2.3 partagent le binaire du Service, les migrations et l'entrée `syncsave-server admin`, sans dépendance entre elles : accepté (un développeur, migrations numérotées et additives, Compose de développement et de production séparés). La story 2.4 attend 1.3 (pile de roketlab).
- Open question: Pierres tombales (note du PRD « ne ressuscite pas ») : E02 ne propage aucune suppression (E02-REQ-33) ; la création d'une pierre tombale par action du joueur (AD-07) et le comportement d'une sauvegarde « absente » au synchro suivant restent à fixer, proposés pour E04. (utilisateur, E04)
- Open question: OQ-7 — moyen de tester entre deux appareils avec un seul PC (VM, second compte Windows, VM Windows de roketlab, console empruntée) ; bloque la story 3. (utilisateur)
- Open question: OQ-8 — portée du prototype : Eden et Lichii sous Windows seulement (choix provisoire du PRD), ou aussi une console à firmware alternatif. (utilisateur)
- Open question: OQ-28 GlitchTip bloque la story 4 ; OQ-4 arrive par la story 1.3 ; OQ-5 a un repli (autre volume de roketlab, AD-20) ; OQ-27 supervision reste ouverte sans bloquer. (utilisateur)
- Open question: OQ-29 — statut de l'édition communautaire de MinIO ; à vérifier au début de la story 1 (repli : pilote fichiers ou Garage). (architecte)
- Open question: OQ-23 — compatibilité entre Eden et Lichii : la famille `switch-save-fs` commune est une hypothèse de l'architecture ; le spike se fait dans la story 2 sur les sauvegardes du fondateur. (E02)
- Open question: OQ-11 — télémétrie anonyme : le relais consenti est construit, mais aucun rapport ne part sans accord explicite (INV-19). (utilisateur)
- Assumption: Le prototype enrôle ses Appareils par une commande d'administration du Service (E02-REQ-18), remplacée par l'appairage de E07 ; seul le fondateur l'utilise (AD-20).
- Assumption: Faute d'accroche au lancement (OQ-17, E04), le prototype appelle `prepare` et `finish` par la ligne de commande et par la fin du processus de l'émulateur déclaré par l'Adaptateur.
