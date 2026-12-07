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
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: [epic-synchro-switch-sur-pc]
refined: false
risk: medium
---

# Steam Deck en mode Jeu

## Description

Un plugin Decky gratuit qui pilote le Démon : porte avant le lancement, envoi après la sortie, rattrapage au réveil, conflits à la manette ; la licence s'achète sur le site `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-3]` ([PRD, E05](../../prd-syncsave/prd-syncsave.md#e05-steam-deck-en-mode-jeu)).

## Outcome

Un joueur qui lance un jeu émulé depuis un raccourci non-Steam en mode Jeu démarre sur la dernière version, sans quitter le mode Jeu.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis | à affiner |
| OKR-4 | délai d'envoi p95 | — | 60 s | 15 s | 5 s | durée monotone | à affiner |
| OKR-5 | installation → première synchro | — | 10 min | 5 min | 3 min | durée monotone | à affiner |

## Invariants

Hérités de l'initiative : INV-3, INV-5, INV-7, INV-9, INV-13, INV-15, INV-16, INV-18, INV-20.

## Done when

- Un jeu lancé depuis un raccourci non-Steam en mode Jeu démarre sur la dernière version (PRD, Fait quand).
- Une sauvegarde faite avant une mise en veille part au réveil, dès le retour du réseau.
- Un conflit se tranche à la manette par maintien de A ; B garde le conflit ouvert (INV-18).

## Boundaries

- Non-goal : interface de bureau (E04 la sert aussi en mode Bureau du Deck).
- Touch point : Démon Linux empaqueté — consommé ; owner : epic-application-de-bureau.
- Touch point : adaptateurs du Steam Deck — consommés ; owner : epic-catalogue-et-identite-des-jeux.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E05
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-03, AD-16, AD-17, AD-24
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#decky-e05

## Notes

- Open question: OQ-20 — API Decky : sortie par le bouton Steam, accroche au réveil ; spike sur Steam Deck. (E05) → Résolu en partie le 2026-12-07 [DÉCISION DÉLÉGUÉE] : approche de l'architecture retenue, `prepare` à `RegisterForGameActionStart`, `finish` à `RegisterForAppLifetimeNotifications`, Démon en service systemd utilisateur hors Flatpak, rattrapage au réveil par l'événement de reprise de Steam s'il existe, sinon par le Démon au retour du réseau. Le spike sur Steam Deck fixe le détail.
- Open question: Le spike OQ-20 demande un Steam Deck physique : à fournir par l'utilisateur (voir OQ-7). (utilisateur) → Toujours ouvert au 2026-12-07 : OQ-7 a tranché le second appareil de E02 (VM Windows de roketlab), pas le Steam Deck ; l'utilisateur doit encore en fournir un.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Plugin Decky gratuit, licence achetée sur le site (OQ-3) ; propositions de l'UX pour la manette retenues (UXQ-4 à UXQ-10), sans action groupée sur les conflits (UXQ-9).
