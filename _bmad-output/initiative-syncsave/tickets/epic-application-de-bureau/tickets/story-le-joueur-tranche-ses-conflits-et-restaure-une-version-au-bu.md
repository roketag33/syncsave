---
id: 2
type: story
title: "Le joueur tranche ses conflits et restaure une version au bureau"
parent: epic-application-de-bureau
covers: [E04-REQ-38, E04-REQ-39, E04-REQ-40, E04-REQ-41, E04-REQ-42, E04-REQ-43, E04-REQ-44, E04-REQ-45, E04-REQ-46, E04-REQ-47, E04-REQ-48, E04-REQ-49, E04-REQ-50, E04-REQ-51, E04-REQ-52, E04-REQ-53]
invariants: [INV-4, INV-5, INV-7, INV-8, INV-16, INV-18]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/localapi/localapi-v1.yaml
after: [4]
refined: true
hitl: false
risk: medium
---

# Le joueur tranche ses conflits et restaure une version au bureau

## Description

Le bandeau et la liste « À trancher » (ECR-19) ouvrent chaque Conflit en deux cartes égales (ECR-18), sans présélection ni action groupée ; « Plus tard » le garde ouvert ; le détail d'un jeu (ECR-17) montre l'historique dans l'ordre du Service, et une Version se restaure après confirmation (ECR-20). L'application consomme les opérations `conflicts`, `resolve`, `later`, `history` et `restore` de l'API locale, construites par la story 2.3 ; la carte de version sert aussi au premier rapprochement de la story 4.5. Personne n'intervient.

## Requirements

- **E04-REQ-38 — Bandeau À trancher :** WHILE au moins un Conflit est ouvert, l'application doit afficher le bandeau « {n} sauvegardes à trancher ».
- **E04-REQ-39 — Un conflit à la fois :** L'application ne doit offrir aucune action qui tranche plusieurs Conflits à la fois.
- **E04-REQ-40 — Deux cartes égales :** WHEN le joueur ouvre un Conflit, l'application doit montrer les deux Versions côte à côte, sans présélection ni badge.
- **E04-REQ-41 — Contenu de la carte :** La carte de version doit montrer l'origine, l'émulateur, la dernière session, l'état d'envoi, la date de l'Appareil, la taille et les fichiers modifiés.
- **E04-REQ-42 — Repère diffère :** L'application doit marquer d'un repère écrit chaque ligne de carte dont la valeur diffère entre les deux Versions.
- **E04-REQ-43 — Horloge douteuse :** IF une Version porte l'indicateur d'horloge douteuse, THEN l'application doit afficher `conflict.clock_warning` à côté de sa date.
- **E04-REQ-44 — Choix délibéré :** L'application doit activer « Reprendre cette version » seulement après la sélection d'une carte, sans bouton par défaut.
- **E04-REQ-45 — Choix appliqué :** WHEN le joueur clique « Reprendre cette version », l'application doit faire trancher le Conflit par le Démon, puis afficher `conflict.done`.
- **E04-REQ-46 — Plus tard :** WHEN le joueur choisit « Plus tard » ou appuie sur Échap, l'application doit laisser le Conflit ouvert.
- **E04-REQ-47 — Rien n'est supprimé :** Chaque écran de conflit doit afficher `conflict.reassure`.
- **E04-REQ-48 — Conflit à l'envoi :** WHEN un Conflit naît d'un envoi, l'application doit afficher un toast et le bandeau, sans ouvrir de modale.
- **E04-REQ-49 — Historique ordonné :** WHEN le joueur ouvre un jeu, l'application doit lister ses Versions gardées dans l'ordre des heures de réception du Service.
- **E04-REQ-50 — Non reprise :** WHEN un Conflit est tranché, l'historique doit présenter l'autre Version en tête, avec l'étiquette « Non reprise ».
- **E04-REQ-51 — Restauration confirmée :** WHEN le joueur choisit de reprendre une Version de l'historique, l'application doit demander confirmation par `restore.confirm`, sans bouton par défaut.
- **E04-REQ-52 — Restauration faite :** WHEN le joueur confirme une restauration, l'application doit la faire exécuter par le Démon.
- **E04-REQ-53 — Émulateur ouvert :** IF le Démon répond que l'émulateur de la Sauvegarde est ouvert, THEN l'application doit annoncer la reprise à la fermeture de l'émulateur.

Critères propres à la story :

- La carte « Sur cet appareil » doit être à gauche ; les cartes suivent l'ordre que rend l'API locale, qui ne présélectionne aucune Version (INV-5).
- La dernière session doit venir de la durée monotone de la Version, ou dire « inconnue » ; l'état d'envoi doit citer l'heure de réception du Service (INV-16).
- Un Conflit doit se présenter par sauvegarde logique, jamais par fichier (CONF-9).
- Une seule modale à la fois ; Échap ferme la modale du dessus et vaut « Plus tard » dans un Conflit.
- Les nouvelles clés de texte doivent exister en anglais, en français et en espagnol (INV-13).

## Invariants & Boundaries

- Binding invariants : `INV-4` et `INV-5` (deux versions gardées, choix du joueur), `INV-7` (copie avant écriture, par le Démon), `INV-8` (historique : 10 Versions et toutes celles de moins de 30 jours), `INV-16` (ordre par les heures du Service), `INV-18` (« Plus tard » garde le Conflit ouvert).
- Must not change : le moteur et les opérations de conflit de la story 2.3 (côté de Conflit confirmé par le Service, élagage qui protège une Version restaurée) ; aucune écriture de Sauvegarde par l'application (AD-03).
- Hors de cette story : premier rapprochement pendant la mise en route (4.5) ; Conflit présenté avant un lancement par `syncsave run` (4.3) ; notification système d'un Conflit (4.6).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-38, E04-REQ-39 | trois Conflits ouverts | bandeau « 3 sauvegardes à trancher » ; liste de trois entrées, aucune action groupée | test de composant |
| E04-REQ-40, E04-REQ-44 | ouverture d'un Conflit | deux cartes de même poids, aucune sélectionnée ; « Reprendre cette version » inactif jusqu'à la sélection ; Entrée ne tranche rien | test de composant au clavier |
| E04-REQ-41, E04-REQ-42 | deux Versions de sessions et tailles différentes | toutes les lignes présentes ; repère « diffère » écrit sur les lignes qui diffèrent | test de composant |
| E04-REQ-43 | Version avec l'indicateur d'horloge douteuse | `conflict.clock_warning` à côté de la date | test de composant |
| E04-REQ-45, E04-REQ-50 | sélection de la carte distante puis « Reprendre cette version » | appel `POST /v1/resolutions` ; toast `conflict.done` ; l'autre Version en tête de l'historique, « Non reprise » | test de bout en bout, deux Démons simulés |
| E04-REQ-46 | « Plus tard », puis Échap | appel `POST /v1/postponements` ; le Conflit reste listé | test de bout en bout |
| E04-REQ-47 | tout écran de conflit | `conflict.reassure` affiché | test de composant |
| E04-REQ-48 | Conflit né d'un envoi refusé | toast et bandeau ; aucune modale ouverte | test de bout en bout |
| E04-REQ-49 | Versions reçues dans un ordre, dates d'Appareil inversées | ordre des heures de réception du Service | test unitaire |
| E04-REQ-51, E04-REQ-52 | « Reprendre cette version » dans l'historique, puis confirmation | modale `restore.confirm` sans bouton par défaut ; appel `POST /v1/restorations` ; la Version redevient la Tête | test de bout en bout |
| E04-REQ-53 | restauration pendant qu'un émulateur simulé tourne | annonce de la reprise à la fermeture ; aucune écriture pendant que l'émulateur tourne | test de bout en bout |

Verify: Dans GitHub Actions, deux Démons simulés face à un Service de test provoquent un Conflit ; dans l'interface servie au navigateur, aucune carte n'est présélectionnée, « Plus tard » laisse le Conflit ouvert, « Reprendre cette version » le ferme et l'autre Version apparaît « Non reprise » en tête de l'historique, puis une restauration confirmée remet une Version ancienne en Tête.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#ce-que-la-carte-de-version-montre
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-07--trancher-un-conflit
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-08--revenir-à-une-version-précédente
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-05, AD-06, AD-07, AD-16)
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupée : l'état des jeux et Problèmes passent à la story 4 ; 4.2 garde les conflits, l'historique et la restauration, et n'attend plus que la coque.
- Assumption: Si l'API locale ne rend pas encore un champ de la carte (fichiers modifiés, indicateur d'horloge douteuse), la story l'ajoute à `localapi-v1.yaml` et au Démon, sans changer le moteur. `[HYPOTHÈSE]`
- Assumption: Si le Démon refuse aujourd'hui une restauration pendant que l'émulateur tourne, la story ajoute la reprise à la fermeture dans le Démon, qui n'écrit qu'après la sortie (E02-REQ-26). `[HYPOTHÈSE]`
