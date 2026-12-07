---
type: epic
title: "Page de présentation et précommandes"
parent: initiative-syncsave
covers: [E01, CAP-1, CAP-3, CAP-8]
okrs: [OKR-1, OKR-2]
invariants: [INV-1, INV-2, INV-10, INV-12, INV-13]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: []
refined: true
risk: high
---

# Page de présentation et précommandes

## Description

Une page en anglais, français et espagnol, avec liste d'attente, court sondage, deux ou trois prix et précommandes, servie par le Service SyncSave qui naît ici sur roketlab avec sa base Postgres ([PRD, E01](../../prd-syncsave/prd-syncsave.md#e01-page-de-présentation-et-précommandes) ; AD-18). Premier epic de la porte de validation : il mesure la demande avant tout développement du MVP et pose le squelette du Service que E02 complète.

## Outcome

Le fondateur lit à J+28 combien de visiteurs, venus d'au moins deux communautés, se sont inscrits (300 visés, OKR-1) ou ont précommandé (50 visés, OKR-2).

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-1 | inscrits sur la liste d'attente, venus d'au moins deux communautés | 0 | 300 en 4 semaines | 600 [HYPOTHÈSE] | 1 500 [HYPOTHÈSE] | compteur de la liste d'attente ; lu à J+28 | S1, S3 |
| OKR-2 | précommandes payées, à l'un des prix testés | 0 | 50 | 100 [HYPOTHÈSE] | 250 [HYPOTHÈSE] | tableau de bord du fournisseur ; compteur du Service ; lu à J+28 | S2 |

## Invariants

- **INV-1 — Sauvegardes seulement :** SyncSave doit transférer uniquement des sauvegardes en jeu ; la page le promet (bloc « Ce que nous ne synchronisons jamais »).
- **INV-2 — Aucun contenu protégé :** SI un fichier est une ROM, un BIOS, une clé ou un firmware, ALORS SyncSave doit l'exclure de toute synchro ; la page le promet.
- **INV-10 — Auto-hébergé :** Le Service SyncSave doit tourner en conteneurs Docker sur roketlab, sans cloud tiers.
- **INV-12 — Ressources bornées :** Chaque conteneur de la pile SyncSave doit déclarer une limite de processeur et une limite de mémoire.
- **INV-13 — Trois langues :** Chaque texte présenté au visiteur doit exister en anglais, en français et en espagnol.

## Requirements

- **E01-REQ-01 — Trois adresses :** Le Service doit servir la page de présentation sous `/en`, `/fr` et `/es`.
- **E01-REQ-02 — Récit :** La page doit présenter les neuf sections de la page de présentation d'EXPERIENCE.md, dans leur ordre.
- **E01-REQ-03 — Titre tiré au hasard :** WHEN un visiteur arrive pour la première fois, le Service doit lui attribuer au hasard un des deux titres testés.
- **E01-REQ-04 — Titre stable :** WHEN un visiteur revient, la page doit lui montrer le titre de sa première visite.
- **E01-REQ-05 — Communauté d'origine :** WHEN un visiteur arrive par un lien portant un paramètre de communauté, le Service doit garder cette communauté pour son inscription.
- **E01-REQ-06 — Inscription :** WHEN un visiteur envoie une adresse e-mail valide avec le consentement coché, le Service doit l'inscrire sur la liste d'attente.
- **E01-REQ-07 — Consentement absent :** IF le consentement n'est pas coché, THEN le Service doit refuser l'inscription.
- **E01-REQ-08 — Adresse invalide :** IF l'adresse e-mail est invalide, THEN la page doit afficher l'erreur d'adresse dans la langue de la page.
- **E01-REQ-09 — Doublon :** IF l'adresse est déjà inscrite, THEN le Service doit garder une seule inscription pour cette adresse.
- **E01-REQ-10 — Contexte d'inscription :** WHEN le Service inscrit un visiteur, il doit enregistrer la langue, la variante de titre et la communauté d'origine.
- **E01-REQ-11 — Sondage proposé :** WHEN l'inscription réussit, la page doit proposer le sondage facultatif de trois questions, avec un bouton « Passer » visible.
- **E01-REQ-12 — Réponses gardées :** WHEN un inscrit envoie le sondage, le Service doit enregistrer ses réponses avec son inscription.
- **E01-REQ-13 — Confirmation :** WHEN l'inscription réussit, la page doit afficher l'écran de confirmation avec un lien de partage.
- **E01-REQ-14 — Aucun e-mail :** Le Service ne doit envoyer aucun e-mail aux inscrits au MVP.
- **E01-REQ-15 — Jamais synchronisé :** La page doit afficher le bloc « Ce que nous ne synchronisons jamais » hors de la FAQ.
- **E01-REQ-16 — Aucune marque Nintendo :** La page ne doit montrer aucun nom, logo, police ni couleur de marque Nintendo.
- **E01-REQ-17 — Aucun tiers à cookies :** La page ne doit charger aucune ressource tierce qui exigerait un bandeau de cookies.
- **E01-REQ-18 — Prix configurés :** WHEN le fondateur change les prix configurés, la page doit afficher les nouveaux prix sans nouvelle version du binaire.
- **E01-REQ-19 — Paiement en surcouche :** WHEN un visiteur choisit « Précommander », la page doit ouvrir le paiement du fournisseur retenu en surcouche.
- **E01-REQ-20 — Aucun moyen de paiement chez nous :** Le Service ne doit recevoir ni stocker aucun numéro de carte ni autre moyen de paiement.
- **E01-REQ-21 — Précommande payée :** WHEN le fournisseur confirme un paiement, le Service doit enregistrer une précommande payée avec le prix testé vu par l'acheteur.
- **E01-REQ-22 — Webhook invalide :** IF la signature d'un webhook du fournisseur est invalide, THEN le Service doit rejeter l'événement.
- **E01-REQ-23 — Remboursement :** WHEN le fournisseur notifie un remboursement, le Service doit passer la précommande à l'état « remboursée ».
- **E01-REQ-24 — Paiement refusé :** IF le fournisseur refuse le paiement, THEN la page doit revenir à l'écran de précommande avec le message du fournisseur.
- **E01-REQ-25 (OKR-1) — Compteurs d'inscrits :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les inscrits par communauté, famille d'appareils et variante de titre.
- **E01-REQ-26 (OKR-2) — Compteur de précommandes :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les précommandes payées par prix testé.
- **E01-REQ-27 — Administration privée :** Le Service doit offrir l'administration seulement par sa ligne de commande, sans route publique.
- **E01-REQ-28 — Pile sur roketlab :** La pile Docker `syncsave` doit faire tourner le Service et Postgres sur roketlab.
- **E01-REQ-29 — Exposition :** Le Service doit être joignable en HTTPS seulement par Traefik, derrière le middleware CrowdSec.
- **E01-REQ-30 — Postgres interne :** Postgres doit écouter seulement sur le réseau interne `syncsave-internal`.
- **E01-REQ-31 — Langues complètes :** IF une clé de message manque dans une des trois langues, THEN l'intégration continue doit échouer.
- **E01-REQ-32 — Pied de page :** Le pied de page doit offrir le choix de langue, les mentions légales, la confidentialité et le contact.

## Story Coverage Matrix

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **S1** | Un visiteur lit la page dans sa langue et rejoint la liste d'attente (crée le monorepo, le Service, Postgres et la pile Compose) | E01-REQ-01 à E01-REQ-17, E01-REQ-31, E01-REQ-32 | INV-1, INV-2, INV-10, INV-12, INV-13 | OKR-1 |
| **S3** | La page tourne sur roketlab et le fondateur lit les compteurs d'inscrits (construite avant S2) | E01-REQ-25, E01-REQ-27 à E01-REQ-30 | INV-10, INV-12 | OKR-1 |
| **S2** | Un visiteur précommande à un prix testé sur le domaine réel, et le fondateur lit le compteur de précommandes | E01-REQ-18 à E01-REQ-24, E01-REQ-26 | INV-13 | OKR-2 |

## Done when

- Sur roketlab, en HTTPS, un visiteur s'inscrit en EN, FR ou ES et voit la confirmation ; un autre précommande dans la surcouche du fournisseur (INV-13).
- Le fondateur lit à J+28, par la ligne de commande, les inscrits par communauté (OKR-1) et les précommandes payées par prix (OKR-2).
- Chaque conteneur de la pile déclare ses limites et la somme des limites de processeur reste sous 1 cœur (INV-12, CM-3).
- L'intégration continue échoue si une clé de message manque dans une langue (INV-13).

## Boundaries

- Non-goal : compte joueur, licence, essai et espace compte web (E07) ; seule la précommande payée naît ici.
- Non-goal : API de synchro et MinIO (E02) ; E01 crée seulement le Service, Postgres et la liste d'attente (AD-18).
- Non-goal : tout envoi d'e-mail par SyncSave au MVP.
- Touch point : fournisseur de paiement — surcouche de paiement et webhooks ; owner : utilisateur (porte 1).
- Touch point : Traefik et CrowdSec sur roketlab — exposition HTTPS ; owner : utilisateur.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E01 (et notes « Saved for this epic »)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#page-de-présentation-e01
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-01 à ECR-05)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-01--découvrir-sinscrire-précommander
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15, AD-18, AD-19, AD-22, AD-23 ; Socle structurel et exploitation ; Monorepo)

## Notes

- Decision: 2026-12-07 — Pas de `prd-epic` pour E01 : le PRD, l'UX (page, ECR-01 à ECR-05, PARC-01) et l'architecture fixent le fonctionnement ; les questions restantes sont des valeurs réservées à l'utilisateur (prix, nom, domaine, fournisseur), portées par les stories `hitl`. Recommandation non bloquante : Sally (`bmad-agent-ux-designer`, run `website-design` ou `ux-epic`) dans un chat neuf pour les maquettes de la page.
- Decision: 2026-12-07 — Trois stories : la liste d'attente (avec le squelette du Service), la précommande, puis la mise en ligne sur roketlab avec la lecture des compteurs. Le sondage reste dans le parcours d'inscription ; le déploiement est plié dans la story des compteurs, que le fondateur lit en production.
- Source conflict: L'UX (ECR-02) prévoit une double confirmation de l'inscription par e-mail [HYPOTHÈSE de Sally] ; le PRD v1.6 dit que SyncSave n'envoie aucun e-mail au MVP (OQ-26). Le PRD l'emporte : inscription simple avec case de consentement (E01-REQ-14) [HYPOTHÈSE].
- Decision: 2026-12-07 — Le PRD v1.6 l'emporte sur ECR-02 (règle de l'utilisateur, voir l'initiative) : aucun e-mail de confirmation au MVP ; à revoir si OQ-26 retient un relais d'e-mail.
- Decision: 2026-12-07 — Ordre des stories 1, 3, 2 : la précommande (2) se construit sur le domaine réel, pour recevoir les webhooks du fournisseur en HTTPS, et porte le compteur de précommandes (E01-REQ-26) ; la story 3 ne dépend donc plus d'une précommande.
- Open question: OQ-1 prix et formules ; UXQ-3 test de prix (un prix tiré au hasard par visiteur, ou deux ou trois formules affichées ensemble). (utilisateur)
- Open question: OQ-2 nom définitif, OQ-4 domaine ou sous-domaine, porte 1 (deux accords de paiement, recherche de marques). (utilisateur)
- Open question: OQ-15 protection des données des inscrits : contenu de la page de confidentialité et durée de conservation des e-mails. (utilisateur)
- Open question: UXQ-1 registre (vouvoiement en français, tutoiement en espagnol neutre) ; UXQ-2 émulateurs Switch nommés dans la FAQ de compatibilité. (utilisateur)
- Open question: OQ-25 : la page décrit-elle le mode stockage du joueur comme « vos sauvegardes restent chez vous » ? (utilisateur, avant que la page décrive ce mode)
- Assumption: Les compteurs d'OKR-1 et d'OKR-2 se lisent par la ligne de commande du binaire (`docker exec`), sans tableau de bord web (AD-19).
