---
id: 3
type: story
title: "Sans licence valable, le joueur récupère ses sauvegardes à la manette"
parent: epic-steam-deck-mode-jeu
covers: [E05-REQ-62, E05-REQ-63, E05-REQ-64, E05-REQ-65, E05-REQ-66, E05-REQ-67, E05-REQ-68, E05-REQ-69]
okrs: []
invariants: [INV-13, INV-15, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/localapi/localapi-v1.yaml
after: [2, "7.2", "7.4", "7.3"]
refined: true
hitl: false
risk: medium
---

# Sans licence valable, le joueur récupère ses sauvegardes à la manette

## Description

Quand l'envoi est suspendu pour la licence, le plugin en montre la cause (ECR-27), garde la porte, l'historique et « Récupérer mes sauvegardes », et renvoie l'achat et l'espace compte vers le site par une adresse et un QR code, sans achat dans le plugin (OQ-3, PARC-10). La story consomme la cause de suspension (7.2), le lien d'achat (7.4) et le lien d'accès à l'espace compte (7.3) par l'API locale. Personne n'intervient.

## Requirements

- **E05-REQ-62 — Envoi suspendu affiché :** WHILE le Démon expose une suspension de l'envoi pour la licence, le plugin doit afficher l'écran de licence avec le texte de cette cause.
- **E05-REQ-63 — Validité hors ligne silencieuse :** WHILE le jeton de licence reste valide hors ligne, le plugin ne doit afficher aucun message de licence.
- **E05-REQ-64 — Acheter sur le site :** WHEN le joueur choisit « Acheter la licence », le plugin doit afficher l'adresse de la page d'achat et son QR code.
- **E05-REQ-65 — Aucun achat dans le plugin :** Le plugin ne doit offrir aucun paiement ni aucune saisie de moyen de paiement.
- **E05-REQ-66 — Récupérer mes sauvegardes :** WHEN le joueur choisit « Récupérer mes sauvegardes », le plugin doit faire écrire par le Démon la Tête de chaque Sauvegarde sur le Deck.
- **E05-REQ-67 — Jeux toujours jouables :** WHILE l'envoi est suspendu pour la licence, le plugin doit garder la porte de lancement, l'historique et la restauration.
- **E05-REQ-68 — Essai restant :** WHILE la licence est en essai, l'écran « Appareil et compte » doit afficher les jours d'essai restants comptés par le Service.
- **E05-REQ-69 — Espace compte :** WHEN le joueur demande l'espace compte, le plugin doit afficher le lien d'accès à usage unique remis par le Démon et son QR code.

Critères propres à la story :

- Chaque cause de suspension exposée par le Démon (essai terminé, remboursée, non vérifiable, option hébergée terminée) doit avoir son texte dans `i18n/{en,fr,es}/` ; les textes de l'essai terminé et de l'option terminée sont `licence.paused` et `hosting.ended`.
- Le plugin ne doit calculer aucune date ni aucun nombre de jours avec l'horloge du Deck (INV-16) ; il affiche ceux du Service, rendus par le Démon.
- Le plugin ne doit écrire dans ses journaux ni le lien d'accès ni le lien d'achat, qui portent une référence à usage unique.

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues), `INV-15` (licence jamais otage : récupération, restauration et porte gardées), `INV-16` (jours d'essai et dates du Service).
- Must not change : la porte, la sortie et le rattrapage de 5.1 (seul l'envoi est suspendu, par le Démon) ; le panneau, les conflits et l'historique de 5.2.
- Hors de cette story : saisie d'une clé de licence à la manette (non-goal de l'epic, la clé passe par l'espace compte web) ; achat, webhooks et espace compte eux-mêmes (E07).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E05-REQ-62 | Démon de test en essai terminé, puis licence remboursée | écran de licence avec `licence.paused`, puis le texte de la licence remboursée | test TypeScript |
| E05-REQ-63 | jeton hors ligne depuis 20 jours, encore valide | aucun écran ni toast de licence | test TypeScript |
| E05-REQ-64, E05-REQ-65 | « Acheter la licence » | adresse de la page d'achat et QR code qui l'encode ; aucun champ de paiement dans le plugin | test TypeScript ; décodage du QR code dans le test |
| E05-REQ-66 | essai terminé, une Version plus récente sur le Service | la Tête est écrite sur le Deck simulé, la version locale archivée avant | test de bout en bout, Service de test avec horloge simulée |
| E05-REQ-67 | essai terminé, faux lancement d'un raccourci relié | `prepare` appelé, jeu lancé ; historique et restauration accessibles ; envoi suspendu par le Démon | test de bout en bout |
| E05-REQ-68 | essai commencé il y a 10 jours à l'horloge du Service, horloge du Deck décalée d'un an | « 4 jours » affichés | test TypeScript |
| E05-REQ-69 | « Espace compte » | lien d'accès et QR code qui l'encode | test TypeScript |

Verify: Dans GitHub Actions, un Démon et un Service de test dont l'horloge simulée a dépassé les 14 jours d'essai : le plugin montre l'écran de licence, « Récupérer mes sauvegardes » écrit sur le Deck simulé la Version venue d'un autre appareil, « Acheter la licence » montre l'adresse et le QR code, et un faux lancement passe encore la porte. Contrôle manuel différé, par le fondateur sur un Steam Deck physique : le QR code s'ouvre sur un téléphone.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/epic-steam-deck-mode-jeu.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15, AD-16, AD-22)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-de-licence
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-10--essai-terminé--récupérer-ses-sauvegardes
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve : l'écran de licence (ECR-27) et le lien d'espace compte (ECR-06) à la manette attendent la cause de suspension (7.2), le lien d'achat (7.4) et le lien d'accès (7.3) ; séparés de 5.2 pour ne pas la retarder.
- Open question: Textes des variantes « Remboursée » et « Non vérifiable » d'ECR-27, laissés par l'UX au run `ux-epic` de E07. (E07 ; sans eux, la story reprend les textes que 7.2 ou 7.3 auront posés dans `i18n/`)
