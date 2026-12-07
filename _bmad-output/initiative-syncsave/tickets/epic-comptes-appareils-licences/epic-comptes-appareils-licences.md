---
type: epic
title: "Comptes, appareils et licences"
parent: initiative-syncsave
covers: [E07, CAP-8]
okrs: [OKR-2, OKR-5, OKR-7]
invariants: [INV-13, INV-15, INV-16, INV-20]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: [epic-synchro-switch-sur-pc]
refined: false
risk: high
---

# Comptes, appareils et licences

## Description

Le compte sans mot de passe créé par le premier appareil, l'appairage par code, l'espace compte web, la récupération du compte par la clé de licence, l'achat de la licence, la conversion des précommandes et l'achat de l'option à l'année. Tranché le 2026-12-07 `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1, OQ-3, OQ-26, OQ-30, UXQ-3]` : licence à 12 €, précommande à 9 € remboursable jusqu'à la livraison, option hébergée à 12 € par an, essai de 14 jours, même prix pour tous et pas d'offre « à vie » ; vente directe sur le site par Paddle, Polar en secours ; connexion et récupération par la clé de licence et le code d'appairage, sans mot de passe ni e-mail ; licence vérifiable hors ligne pendant 30 jours ([PRD, E07](../../prd-syncsave/prd-syncsave.md#e07-comptes-appareils-et-licences)).

## Outcome

Un acheteur paie, active sa licence sur trois appareils, puis retrouve son compte sur un appareil neuf, sans mot de passe (INV-20), ce qui ouvre la mesure d'OKR-7.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-7 | licences payées la première année | 0 | 300 | 1 000 | 5 000 | fournisseur de paiement ; chaque mois | à affiner |
| OKR-2 | précommandes payées (converties ici) | 0 | 50 | 100 | 250 | fournisseur de paiement ; J+28 | à affiner (avec E01) |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone mesurée par le client | à affiner (avec E04) |

## Invariants

Hérités de l'initiative : INV-13 (trois langues), INV-15 (licence jamais otage), INV-16 (aucune horloge d'appareil), INV-20 (aucun mot de passe SyncSave).

## Done when

- Un acheteur paie, active sa licence sur trois appareils, puis retrouve son compte sur un appareil neuf (PRD, Fait quand).
- Une précommande se convertit en licence active par la clé reçue du marchand.
- Une licence expirée ou non vérifiable suspend l'envoi automatique et laisse récupération, historique et export (INV-15, AD-15).

## Boundaries

- Non-goal : connexion par code e-mail, écartée au MVP `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-26 : remplace « entre seulement si OQ-26 retient un relais »]` ; un relais d'e-mail sera choisi au lancement, pour l'annonce seulement.
- Non-goal : mot de passe SyncSave (INV-20).
- Non-goal : offre « à vie » et vente en boutique d'applications au MVP `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1, OQ-3]`.
- Touch point : fournisseur de paiement et précommandes — consommés ; owner : epic-page-et-precommandes.
- Touch point : compte, code d'appairage et espace compte web — produits ici, consommés par E04, E06, E08 et E10 ; l'achat de l'option à l'année est consommé par E09. L'appairage remplace l'enrôlement provisoire de E02 (E02-REQ-18).

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E07 ; Noms partagés (états de licence)
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-14, AD-15, AD-23
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07

## Notes

- Open question: OQ-1 prix et essai, OQ-3 canaux de vente, OQ-26 connexion et récupération, OQ-30 validité hors ligne (30 jours proposés) — à trancher par l'utilisateur avant E07. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-1, licence 12 €, précommande 9 € remboursable jusqu'à la livraison, option hébergée 12 € par an, essai de 14 jours, pas d'offre « à vie » ; OQ-3, vente directe sur le site, pas de boutique d'applications, plugin Decky gratuit ; OQ-26, clé de licence et code d'appairage, aucun mot de passe ni e-mail ; OQ-30, 30 jours. Restent à l'utilisateur : l'ouverture des comptes Paddle et Polar à son nom et l'identité de l'éditeur (OQ-31).
- Source conflict: L'UX (ECR-10, ECR-21) connecte un autre PC par e-mail ; le PRD v1.6 retient le code d'appairage et la clé de licence, sans e-mail. Le PRD l'emporte tant qu'OQ-26 reste ouverte. → Résolu le 2026-12-07 : l'UX v1.1.0 suit le PRD (clé de licence et code d'appairage ; variante e-mail gardée si OQ-26 la retient). → Mis à jour le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-26 écarte la variante e-mail ; l'UX v1.2.0 l'a retirée.
- Open question: Recommandation : John (`prd-epic`) dans un chat neuf une fois OQ-26 tranchée ; Sally (`ux-epic`) pour l'espace compte web ECR-06. → OQ-26 tranchée le 2026-12-07 : la recommandation s'applique à l'ouverture de E07.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0, arch-spine v1.2.0 (AD-14, AD-15) et UX v1.2.0 : prix, deux formules au même prix pour tous, Paddle en principal et Polar en secours, clé de licence et code d'appairage sans e-mail, licence hors ligne de 30 jours.
