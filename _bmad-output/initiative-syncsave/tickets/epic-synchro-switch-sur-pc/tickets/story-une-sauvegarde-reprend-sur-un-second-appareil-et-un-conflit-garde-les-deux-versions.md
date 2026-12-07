---
id: 3
type: story
title: "Une sauvegarde reprend sur un second appareil, et un conflit garde les deux versions"
parent: epic-synchro-switch-sur-pc
covers: [E02-REQ-43, E02-REQ-44, E02-REQ-45, E02-REQ-46, E02-REQ-47, E02-REQ-48, E02-REQ-49, E02-REQ-50, E02-REQ-51, E02-REQ-52, E02-REQ-53, E02-REQ-54, E02-REQ-55, E02-REQ-56]
okrs: [OKR-3]
invariants: [INV-3, INV-4, INV-5, INV-8, INV-9, INV-14, INV-17, INV-18]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
after: [2]
refined: true
hitl: true
risk: high
---

# Une sauvegarde reprend sur un second appareil, et un conflit garde les deux versions

## Description

Sur un second appareil de test, le Démon récupère la Tête avant le jeu sous l'UUID de profil local, rapproche ou met en conflit une sauvegarde déjà présente, et le joueur choisit, reporte ou restaure une version de l'historique. Une personne intervient : le fondateur fournit et prépare le second appareil de test (OQ-7).

## Requirements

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

## Invariants & Boundaries

- Binding invariants : `INV-3` (jamais d'écrasement non envoyé), `INV-4` (conflit, deux versions), `INV-5` (choix du joueur), `INV-8` (historique), `INV-9` (échec visible), `INV-14` (aucun chemin à saisir), `INV-17` (premier rapprochement), `INV-18` (choix reporté).
- Must not change : aucune version présélectionnée ni départagée par la date (CONF-2, CONF-3) ; le Démon fournit les données, les écrans viennent avec E04 à E06.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E02-REQ-43, E02-REQ-44 | `syncsave prepare` avec Service joignable ; puis Service injoignable | Tête écrite avant le jeu en moins de 10 s ; sinon état « Non vérifiée » après 10 s au plus | test de bout en bout sur deux appareils |
| INV-14 | `syncsave scan` sur le second appareil | Eden trouvé sans chemin saisi | test sur le second appareil |
| E02-REQ-45 | second appareil avec un autre UUID de profil Eden | Version placée sous l'UUID local, aucun dossier de profil créé | test sur le second appareil |
| E02-REQ-46, E02-REQ-47 | second appareil avec une sauvegarde identique, puis différente, du même jeu | rapprochement sans Conflit ; puis Conflit sans base commune | test d'intégration |
| E02-REQ-48 | deux Appareils créent la même Sauvegarde au même moment | une seule Sauvegarde, un Conflit | test de concurrence API |
| E02-REQ-49 | `syncsave conflicts` | deux Versions avec origine, durée de session, heure de réception, taille ; aucune marquée « recommandée » | test d'intégration |
| E02-REQ-50 | `syncsave resolve --take <version>` | Version choisie devenue Tête ; locale archivée ; l'autre dans l'historique | test d'intégration |
| E02-REQ-51, E02-REQ-52 | `syncsave resolve --later` puis `prepare` | version de l'Appareil laissée en place ; Conflit toujours ouvert | test d'intégration |
| E02-REQ-53, E02-REQ-54 | 12 Versions envoyées, puis restauration de la 8e | 10 dernières Versions, Tête et Versions en conflit gardées ; la 8e redevient Tête | test d'intégration |
| E02-REQ-55 | nouvelle Tête créée par l'autre Appareil | apprise par le flux de changements ; aucune liste du stockage | test d'intégration |
| E02-REQ-56 (OKR-3) | session complète prepare puis finish sans action | session enregistrée « sans intervention » | test d'intégration |

Verify: Sur le second appareil de test retenu (OQ-7), avec une sauvegarde Eden plus ancienne du même jeu : `syncsave prepare` ouvre un Conflit à deux Versions ; le choix de la version du premier PC la place sous le profil local, et la vieille sauvegarde reste dans l'historique, restaurable.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/epic-synchro-switch-sur-pc.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-04, AD-06, AD-07, AD-08, AD-16, AD-17)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-04--second-pc--rapprochement-et-reprise
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Parcours UJ-1, UJ-4, UJ-8

## Notes

- Unknown: OQ-7 — quel second appareil de test (VM, second compte Windows, VM Windows de roketlab, console empruntée) ? La story ne démarre pas sans la réponse de l'utilisateur.
- Assumption: La porte bloque au plus 10 secondes (AD-17) ; la Version née hors accroche porte une durée de session « inconnue » (EXPERIENCE, carte de version).
- Contrôle en plus (risque élevé) : provoquer un conflit pendant que l'émulateur tourne et vérifier qu'aucun fichier ouvert n'est écrit.
