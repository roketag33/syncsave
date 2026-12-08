---
id: 2
type: story
title: "La console joue hors réseau, envoie à l'extinction et rattrape au retour du Wi-Fi"
parent: epic-client-firmwares-alternatifs
covers: [E06-REQ-32, E06-REQ-33, E06-REQ-34, E06-REQ-35, E06-REQ-36, E06-REQ-37, E06-REQ-38, E06-REQ-39, E06-REQ-40, E06-REQ-41, E06-REQ-42, E06-REQ-43, E06-REQ-44, E06-REQ-45, E06-REQ-46, E06-REQ-47, E06-REQ-48, E06-REQ-49, E06-REQ-50, E06-REQ-51, E06-REQ-52, E06-REQ-53]
okrs: [OKR-3, OKR-4]
invariants: [INV-3, INV-5, INV-7, INV-9, INV-16, INV-18]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
  - internal/client/daemon/sync.go
  - internal/client/daemon/conflicts.go
after: [1]
refined: true
hitl: false
risk: high
---

# La console joue hors réseau, envoie à l'extinction et rattrape au retour du Wi-Fi

## Description

Dans le train, sans réseau, la console lance quand même le jeu, garde la nouvelle sauvegarde en attente, tente l'envoi à l'extinction sans la retarder plus de 20 s, puis rattrape l'envoi au retour du Wi-Fi ; si le PC a aussi joué, la porte montre les deux versions et le joueur tranche par maintien de A, ou reporte par B sans rien perdre (UJ-3 étape 3, UJ-4, PARC-05 étapes 5 et 6, PARC-07). Tout se vérifie dans l'intégration continue avec un Service coupé puis rendu joignable et des événements de manette simulés.

## Requirements

- **E06-REQ-32 — Hors ligne au lancement :** IF le Service est injoignable au lancement d'un jeu, THEN la porte doit afficher `gate.offline` pendant 3 secondes avec « B : annuler le lancement », puis démarrer le jeu.
- **E06-REQ-33 — Lancement annulé :** WHEN le joueur appuie sur B pendant `gate.offline`, la porte doit annuler le lancement du jeu.
- **E06-REQ-34 — Envoi en attente :** IF le réseau manque à la sortie du jeu, THEN le Démon doit garder la Version locale à l'état « Envoi en attente ».
- **E06-REQ-35 — Envoi à l'extinction :** WHEN la console s'éteint avec des Versions non envoyées et du réseau, l'accroche d'extinction doit les envoyer en affichant le message d'envoi d'ECR-45.
- **E06-REQ-36 — Extinction bornée :** IF l'envoi à l'extinction n'a pas fini après 20 secondes, THEN l'accroche doit laisser la console s'éteindre et garder les Versions en attente.
- **E06-REQ-37 — Extinction hors réseau :** IF le réseau manque à l'extinction, THEN l'accroche doit afficher pendant 1 seconde le message hors réseau d'ECR-45, puis laisser la console s'éteindre.
- **E06-REQ-38 — Rattrapage au retour du Wi-Fi :** WHEN la console retrouve le réseau, le Démon doit reprendre la file d'envoi dans les 60 secondes.
- **E06-REQ-39 — Rattrapage au démarrage :** WHEN la console démarre, le Démon doit reprendre la file d'envoi.
- **E06-REQ-40 — Version en attente protégée :** IF une Version locale de la console n'est pas encore envoyée, THEN le Démon doit refuser de la remplacer par une Version reçue.
- **E06-REQ-41 — Sauvegarde stable :** WHILE RetroArch réécrit la SRAM par l'enregistrement automatique de muOS, le Démon doit attendre la durée de stabilité de l'Adaptateur avant d'envoyer.
- **E06-REQ-42 — RetroArch ouvert :** WHILE RetroArch tourne, le Démon ne doit écrire aucune Version reçue dans ses dossiers.
- **E06-REQ-43 — Conflit à la porte :** IF un Conflit est ouvert au lancement d'un jeu, THEN la porte doit afficher ECR-43 avant le jeu.
- **E06-REQ-44 — Deux options égales :** ECR-43 doit présenter les deux versions empilées, avec le même poids, sans présélection ni badge, chacune avec son origine, sa durée de session et son état d'envoi.
- **E06-REQ-45 — Choix par maintien :** WHEN le joueur maintient A pendant 800 ms sur une version, le Démon doit archiver la Version locale au coffre puis reprendre la version choisie.
- **E06-REQ-46 — Plus tard :** WHEN le joueur appuie sur B dans ECR-43, la porte doit lancer le jeu sur la version de la console et laisser le Conflit ouvert.
- **E06-REQ-47 — Rien n'est supprimé :** ECR-43 doit afficher `conflict.reassure`.
- **E06-REQ-48 — Date de l'appareil :** IF l'appareil d'origine d'une version a une horloge douteuse, THEN les détails de cette version doivent afficher `conflict.clock_warning` à côté de sa date.
- **E06-REQ-49 — À trancher :** WHILE des Conflits sont ouverts, l'accueil doit afficher « À trancher ({n}) » en tête et présenter les Conflits un par un.
- **E06-REQ-50 — Conflit né à l'envoi :** WHEN un Conflit naît pendant un envoi, l'application ne doit ouvrir aucune modale.
- **E06-REQ-51 — Échec visible :** IF une synchro échoue, THEN l'accueil doit afficher l'état « Échec » et sa cause jusqu'à la synchro suivante réussie.
- **E06-REQ-52 (OKR-4) — Délai d'envoi mesuré :** WHEN un envoi aboutit, le Démon doit enregistrer en horloge monotone le délai depuis la sortie du jeu, ou marquer la mesure « interrompue » après un redémarrage.
- **E06-REQ-53 (OKR-3) — Sessions sans intervention :** WHEN une session de jeu de la console se termine, le Démon doit la compter sans intervention si elle n'a connu ni Conflit, ni Échec, ni action manuelle de synchro.

Critères propres à la story :

- Un appui unique sur A ne doit jamais trancher un Conflit (CONF-6) ; l'appui simple arrive avec les réglages de la story 6.3.
- Aucun écran ne doit trier ni recommander une version par sa date, sa taille ou « la plus récente » (CONF-2, CONF-3, INV-16).
- Une Version reçue ne doit jamais remplacer un fichier à moitié écrit : écriture dans un temporaire voisin puis renommage (AD-07).
- Le Démon ne doit jamais sonder le stockage pour détecter le retour du réseau (AD-17).

## Invariants & Boundaries

- Binding invariants : `INV-3` (jamais d'écrasement non envoyé), `INV-5` (choix du joueur), `INV-7` (copie avant écriture), `INV-9` (échec visible), `INV-16` (aucune horloge d'appareil), `INV-18` (choix reporté).
- Must not change : la décision à trois points, les Conflits et l'historique de E02 ; la porte et l'appairage de la story 6.1 ; un Conflit reporté reste ouvert côté Service comme sur le PC.
- Hors de cette story : historique, restauration, réglages, aide sur le save state automatique et licence (6.3) ; mise à jour signée (6.4).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E06-REQ-32, E06-REQ-33 | Service coupé, lancement d'un jeu ; puis B pendant `gate.offline` | `gate.offline` 3 s puis jeu démarré, Sauvegarde `unverified` ; avec B, aucun lancement | test d'intégration, horloge monotone simulée |
| E06-REQ-34, E06-REQ-40 | sortie du jeu sans réseau, puis Tête plus récente arrivée au Service | état `upload_pending` ; la Version locale n'est pas remplacée ; un Conflit s'ouvre au rattrapage | test d'intégration à deux Démons simulés |
| E06-REQ-35 à E06-REQ-37 | accroche d'extinction : avec réseau, avec un Service qui ne répond pas, sans réseau | message d'envoi puis envoi ; arrêt à 20 s, Versions toujours en attente ; message hors réseau 1 s | test de l'accroche, horloge monotone simulée |
| E06-REQ-38, E06-REQ-39 | réseau simulé rendu au Démon en arrière-plan ; redémarrage simulé | file reprise en moins de 60 s ; file reprise au démarrage ; le Démon PC récupère la Version | test d'intégration |
| E06-REQ-41, E06-REQ-42 | SRAM réécrite toutes les 60 s ; faux processus RetroArch actif | envoi seulement après la durée de stabilité ; aucune écriture reçue tant que le processus tourne | test d'intégration |
| E06-REQ-43 à E06-REQ-48 | Conflit au lancement ; ECR-43 rendu en mémoire ; maintien de A 799 ms, puis 800 ms ; B | deux options sans badge, `conflict.reassure`, avertissement d'horloge si douteuse ; 799 ms ne tranche pas ; 800 ms archive la locale au coffre puis écrit la choisie ; B lance la version de la console, Conflit ouvert | test de rendu et test de bout en bout |
| E06-REQ-49, E06-REQ-50 | trois Conflits nés à l'envoi au rattrapage | aucune modale ; accueil « À trancher (3) », un Conflit à la fois | test de rendu |
| E06-REQ-51 | stockage en erreur à l'envoi | accueil à l'état « Échec » avec sa cause, jusqu'au prochain envoi réussi | test d'intégration |
| E06-REQ-52 (OKR-4) | envoi accepté 12 s après la sortie ; puis redémarrage pendant l'attente | délai de 12 000 ms ; mesure « interrompue », jamais complétée par l'heure système | test unitaire du Démon |
| E06-REQ-53 (OKR-3) | une session sans incident, une avec Conflit, une avec « Synchroniser maintenant » | une seule comptée sans intervention ; rien envoyé sans accord (INV-19) | test unitaire du Démon |

Verify: Dans GitHub Actions, Service coupé puis rendu joignable : une sauvegarde faite sur l'arborescence muOS simulée reste « Envoi en attente », l'accroche d'extinction s'arrête à 20 s, puis le Démon l'envoie dans les 60 s après le retour du réseau et le Démon PC la récupère ; un conflit entre les deux se tranche par maintien de A 800 ms, et B lance le jeu en laissant le Conflit ouvert. Contrôle manuel différé, par le fondateur, sur une vraie console sous muOS : jouer Wi-Fi coupé, éteindre, rallumer avec le Wi-Fi et retrouver la partie sur le PC.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/epic-client-firmwares-alternatifs.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-06, AD-07, AD-16, AD-17 ; États d'une Sauvegarde sur un Appareil)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#console-à-firmware-alternatif-e06
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-07--trancher-un-conflit
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Parcours UJ-3, UJ-4 ; Invariants
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — `hitl: false` (contrôle manuel différé) ; l'aide sur le save state automatique part à la story 6.3, avec les autres réglages d'ECR-46.
- Assumption: Un Démon léger tourne en arrière-plan tant que la console est allumée, lancé par le script de démarrage du paquet, et sonde l'état du réseau local ; délai de rattrapage de 60 s. `[HYPOTHÈSE]`
- Assumption: L'accroche d'extinction passe par le mécanisme d'arrêt de muOS, lu dans sa documentation publique ; sans accroche, le rattrapage au démarrage suffit à tenir INV-3. `[HYPOTHÈSE]`
- Assumption: Délais de l'UX retenus : `gate.offline` 3 s, extinction 20 s au plus, message hors réseau 1 s, maintien de 800 ms. `[HYPOTHÈSE]`
- Assumption: Une session « sans intervention » n'a connu ni Conflit, ni Échec, ni « Synchroniser maintenant » ; le compte n'est envoyé qu'avec l'accord du joueur (INV-19). `[HYPOTHÈSE]`
- Contrôle en plus (risque élevé) : une extinction coupée pendant l'envoi ne doit laisser ni Version perdue ni Tête avancée à moitié ; au redémarrage, la Version est toujours en attente ou déjà acceptée, jamais les deux à moitié.
