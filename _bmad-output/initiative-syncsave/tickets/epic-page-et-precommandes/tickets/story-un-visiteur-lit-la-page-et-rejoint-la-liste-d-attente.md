---
id: 1
type: story
title: "Un visiteur lit la page dans sa langue et rejoint la liste d'attente"
parent: epic-page-et-precommandes
covers: [E01-REQ-01, E01-REQ-02, E01-REQ-03, E01-REQ-04, E01-REQ-05, E01-REQ-06, E01-REQ-07, E01-REQ-08, E01-REQ-09, E01-REQ-10, E01-REQ-11, E01-REQ-12, E01-REQ-13, E01-REQ-14, E01-REQ-15, E01-REQ-16, E01-REQ-17, E01-REQ-31, E01-REQ-32]
okrs: [OKR-1]
invariants: [INV-1, INV-2, INV-10, INV-12, INV-13]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
after: []
refined: true
hitl: false
risk: medium
---

# Un visiteur lit la page dans sa langue et rejoint la liste d'attente

## Description

Un visiteur venu d'une communauté lit la page en EN, FR ou ES, s'inscrit sur la liste d'attente avec son consentement, répond ou non au sondage et voit la confirmation. Cette story crée le squelette que E02 complète : monorepo Go, binaire `syncsave-server` qui sert la page, Postgres avec migrations SQL numérotées appliquées au démarrage, entrée d'administration `syncsave-server admin`, catalogue de messages `i18n/`, intégration continue GitHub Actions (tests, contrôle i18n) et pile Compose de développement avec limites.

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
- **E01-REQ-31 — Langues complètes :** IF une clé de message manque dans une des trois langues, THEN l'intégration continue doit échouer.
- **E01-REQ-32 — Pied de page :** Le pied de page doit offrir le choix de langue, les mentions légales, la confidentialité et le contact.

## Invariants & Boundaries

- Binding invariants : `INV-1` (sauvegardes seulement, promis par la page), `INV-2` (aucun contenu protégé, promis par la page), `INV-10` (auto-hébergé), `INV-12` (ressources bornées), `INV-13` (trois langues).
- Must not change : aucune route publique d'administration (AD-19) ; la page est servie par le binaire, sans runtime Node en production (AD-18).
- Hors de cette story : prix et précommande (story 2), déploiement sur roketlab et compteurs (story 3).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E01-REQ-01 | GET `/en`, `/fr`, `/es` | 200, page dans la langue demandée | test HTTP automatisé |
| E01-REQ-02 | page `/fr` | sections héros, problème, 3 étapes, sûreté, appareils, jamais synchronisé, prix, FAQ, pied de page, dans cet ordre | test de rendu |
| E01-REQ-03, E01-REQ-04 | 1 000 premières visites simulées, puis retour d'un même visiteur | répartition des deux titres proche de 50/50 ; le visiteur revenu voit le même titre | test automatisé |
| E01-REQ-05, E01-REQ-10 | visite `/es?c=<communauté>`, puis inscription valide | ligne d'inscription avec langue `es`, variante de titre et communauté | test d'intégration sur Postgres |
| E01-REQ-06 | e-mail valide, consentement coché | inscription créée, écran de confirmation | test d'intégration |
| E01-REQ-07 | consentement non coché | refus, aucune ligne créée | test négatif |
| E01-REQ-08 | `abc@` sur `/fr` | message « Cette adresse ne semble pas valide. » en français | test négatif |
| E01-REQ-09 | même e-mail deux fois | une seule inscription | test négatif |
| E01-REQ-11, E01-REQ-12 | sondage rempli, puis un autre passé | réponses liées à la première inscription ; « Passer » ne crée rien | test d'intégration |
| E01-REQ-13 | inscription réussie | écran de confirmation avec lien de partage, sans autre appel à l'action | test de rendu |
| E01-REQ-14 | inscription réussie | aucun appel à un relais d'e-mail ; aucune dépendance d'envoi d'e-mail dans le Service | revue et test |
| E01-REQ-15, E01-REQ-16, E01-REQ-17 | page rendue dans les trois langues | bloc « jamais synchronisé » hors FAQ ; aucune marque Nintendo ; aucune requête vers un domaine tiers | test de rendu et inspection réseau |
| E01-REQ-31 | clé retirée de `i18n/es/` | l'intégration continue échoue | test du contrôle i18n |
| E01-REQ-32 | pied de page | choix de langue, mentions légales, confidentialité, contact | test de rendu |
| INV-12 | fichiers Compose | chaque conteneur déclare une limite de processeur et de mémoire | contrôle automatisé du fichier |

Verify: avec la pile de développement lancée (`deploy/roketlab/compose.dev.yaml`), ouvrir `/fr?c=test`, s'inscrire, passer le sondage, voir la confirmation, puis lire en base une inscription portant `fr`, la variante de titre et la communauté `test`.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-page-et-precommandes/epic-page-et-precommandes.md, section Requirements
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#page-de-présentation-e01
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-01, ECR-02, ECR-03, ECR-05)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#voix-et-ton
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-02, AD-18, AD-19, AD-22, AD-23 ; Conventions de cohérence ; Monorepo ; Environnements)

## Notes

- Assumption: La racine `/` redirige vers la langue préférée du navigateur, l'anglais par défaut ; le titre tiré est gardé dans un cookie propre au Service, sans tiers.
- Assumption: Les montants de la section Prix restent « en attente » tant qu'OQ-1 n'est pas tranchée ; leur configuration arrive avec la story 2. → OQ-1 tranchée le 2026-12-07 [DÉCISION DÉLÉGUÉE] : la story 4 affiche les montants et les deux formules ; la configuration des prix reste à la story 2.
- Assumption: Les versions de Go et de Postgres sont épinglées au premier commit (Pile technique de l'architecture).
- Open question: UXQ-1 (registre FR et ES) et UXQ-2 (émulateurs Switch nommés dans la FAQ) changent des textes, pas la structure ; à trancher par l'utilisateur avant l'ouverture publique. → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : vouvoiement en français, tutoiement en espagnol neutre ; aucun émulateur Switch nommé sur la page, la FAQ ni le sondage. La story 4 aligne les textes, la confidentialité (OQ-15), les mentions légales et la typographie sur ces décisions.
