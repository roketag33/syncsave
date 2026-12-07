---
id: 2
type: story
title: "Un visiteur précommande à un prix testé"
parent: epic-page-et-precommandes
covers: [E01-REQ-18, E01-REQ-19, E01-REQ-20, E01-REQ-21, E01-REQ-22, E01-REQ-23, E01-REQ-24, E01-REQ-26]
okrs: [OKR-2]
invariants: [INV-13]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
after: [1, 3]
refined: true
hitl: true
risk: high
---

# Un visiteur précommande à un prix testé

## Description

Sur le domaine réel mis en ligne par la story 3, un visiteur choisit « Précommander », paie dans la surcouche du fournisseur retenu, et le Service enregistre la précommande payée avec le prix testé qu'il a vu ; un remboursement la fait passer à « remboursée », et le fondateur lit le compteur de précommandes par prix. Une personne intervient : le fondateur choisit le fournisseur après la porte 1, fixe les prix (OQ-1) et fournit les clés du mode test.

## Requirements

- **E01-REQ-18 — Prix configurés :** WHEN le fondateur change les prix configurés, la page doit afficher les nouveaux prix sans nouvelle version du binaire.
- **E01-REQ-19 — Paiement en surcouche :** WHEN un visiteur choisit « Précommander », la page doit ouvrir le paiement du fournisseur retenu en surcouche.
- **E01-REQ-20 — Aucun moyen de paiement chez nous :** Le Service ne doit recevoir ni stocker aucun numéro de carte ni autre moyen de paiement.
- **E01-REQ-21 — Précommande payée :** WHEN le fournisseur confirme un paiement, le Service doit enregistrer une précommande payée avec le prix testé vu par l'acheteur.
- **E01-REQ-22 — Webhook invalide :** IF la signature d'un webhook du fournisseur est invalide, THEN le Service doit rejeter l'événement.
- **E01-REQ-23 — Remboursement :** WHEN le fournisseur notifie un remboursement, le Service doit passer la précommande à l'état « remboursée ».
- **E01-REQ-24 — Paiement refusé :** IF le fournisseur refuse le paiement, THEN la page doit revenir à l'écran de précommande avec le message du fournisseur.
- **E01-REQ-26 (OKR-2) — Compteur de précommandes :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les précommandes payées par prix testé.

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues : résumé de précommande, politique de remboursement, confirmation).
- Must not change : l'inscription sur la liste d'attente reste acquise après un paiement refusé (PARC-01).
- Hors de cette story : licence, clé de licence et conversion de la précommande (E07) ; le module `billing` isole le fournisseur (AD-15) pour que E07 l'étende.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E01-REQ-18 | prix configurés changés, Service redémarré sans nouvelle image | la section Prix et le résumé ECR-04 montrent les nouveaux prix | test d'intégration |
| E01-REQ-19, E01-REQ-20 | clic « Précommander » | surcouche du fournisseur ouverte ; aucun champ de carte servi par le Service | test de bout en bout en mode test |
| E01-REQ-21 | webhook de paiement signé, mode test | précommande `payée` avec le prix testé vu | test d'intégration |
| E01-REQ-22 | webhook à signature fausse | 4xx, aucune ligne créée ni modifiée | test négatif |
| E01-REQ-23 | webhook de remboursement signé | précommande `remboursée` | test d'intégration |
| E01-REQ-24 | carte de test refusée | retour à ECR-04 avec le message du fournisseur ; inscription intacte | test de bout en bout en mode test |
| E01-REQ-26 (OKR-2) | 1 précommande de test payée | `docker exec … syncsave-server admin counters` affiche les précommandes payées par prix | commande en production |

Verify: en mode test du fournisseur retenu, précommander avec une carte de test acceptée, voir ECR-05 « Précommande confirmée », puis lire en base la précommande payée et son prix ; recommencer avec une carte refusée et revenir à ECR-04.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-page-et-precommandes/epic-page-et-precommandes.md, section Requirements
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-04, ECR-05)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-01--découvrir-sinscrire-précommander
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15 module `billing`, AD-23)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E07 (Paddle ou Polar, pas Lemon Squeezy)

## Notes

- Unknown: Porte 1 et OQ-1 — quel fournisseur de paiement (deux accords à obtenir), quels prix ; UXQ-3 — un prix tiré au hasard par visiteur, ou deux ou trois formules affichées ensemble. La story ne démarre pas avant la réponse de l'utilisateur.
- Assumption: Les clés du fournisseur sont des secrets Docker, jamais dans l'image ni dans Git (Conventions de cohérence).
- Contrôle en plus (risque élevé) : un webhook mal vérifié fausserait OKR-2 ; vérifier aussi qu'un webhook rejoué n'enregistre pas deux précommandes.
- Story 1 n'affiche pas l'action « Précommander » du héros ni de bouton dans la section Prix ; les montants affichent la clé i18n pricing.pending (« Prix en attente »).
