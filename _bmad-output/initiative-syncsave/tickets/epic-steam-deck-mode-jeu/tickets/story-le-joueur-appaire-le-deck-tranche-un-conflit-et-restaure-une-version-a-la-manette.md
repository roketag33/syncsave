---
id: 2
type: story
title: "Le joueur appaire le Deck, tranche un conflit et restaure une version à la manette"
parent: epic-steam-deck-mode-jeu
covers: [E05-REQ-33, E05-REQ-34, E05-REQ-35, E05-REQ-36, E05-REQ-37, E05-REQ-38, E05-REQ-39, E05-REQ-40, E05-REQ-41, E05-REQ-42, E05-REQ-43, E05-REQ-44, E05-REQ-45, E05-REQ-46, E05-REQ-47, E05-REQ-48, E05-REQ-49, E05-REQ-50, E05-REQ-51, E05-REQ-52, E05-REQ-53, E05-REQ-54, E05-REQ-55, E05-REQ-56, E05-REQ-57, E05-REQ-58, E05-REQ-59, E05-REQ-60, E05-REQ-61]
okrs: [OKR-5]
invariants: [INV-5, INV-7, INV-9, INV-13, INV-16, INV-18, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/localapi/localapi-v1.yaml
after: [1, "7.1"]
refined: true
hitl: false
risk: medium
---

# Le joueur appaire le Deck, tranche un conflit et restaure une version à la manette

## Description

Le panneau Decky montre l'état des jeux ; le joueur y appaire le Deck par code, tranche un conflit avant le jeu par maintien de A ou le reporte par B, et restaure une version de l'historique, tout à la manette (ECR-30, ECR-31, ECR-33, ECR-34, PARC-07). La story consomme la création du compte et l'appairage de 7.1, et les Conflits, l'historique et la restauration de 2.3, par l'API locale. Personne n'intervient : l'essai sur un vrai Deck est un contrôle différé.

## Requirements

- **E05-REQ-33 — État global :** Le panneau Decky doit afficher l'état global de la synchro, avec une icône et un mot.
- **E05-REQ-34 — Jeux récents :** Le panneau doit lister au plus 5 jeux récents avec l'état de chacun.
- **E05-REQ-35 — Tous les jeux :** Le panneau doit offrir l'entrée « Tous les jeux » vers chaque Sauvegarde du Deck.
- **E05-REQ-36 — Synchroniser maintenant :** WHEN le joueur active « Synchroniser maintenant » ou appuie sur X dans le panneau, le plugin doit lancer une synchronisation.
- **E05-REQ-37 — À trancher :** WHILE des Conflits sont ouverts, le panneau doit afficher l'entrée « À trancher » avec leur nombre.
- **E05-REQ-38 — Échec dans le panneau :** WHILE une Sauvegarde est en échec, le panneau doit afficher sa cause.
- **E05-REQ-39 — Deux niveaux :** Le plugin doit garder au plus deux niveaux d'écran sous le panneau.
- **E05-REQ-40 — Retour par B :** WHEN le joueur appuie sur B, le plugin doit remonter d'un niveau.
- **E05-REQ-41 — Manette seule :** Le plugin doit permettre chaque action à la manette, sans écran tactile.
- **E05-REQ-42 — Taille du texte :** Le plugin ne doit afficher aucun texte sous 16 px.
- **E05-REQ-43 — Deux voies sans compte :** WHILE le Deck n'a pas de compte, le plugin doit proposer seulement de rejoindre un compte ou de commencer sur cet appareil.
- **E05-REQ-44 — Rejoindre :** WHEN le joueur choisit de rejoindre un compte, le plugin doit afficher le Code d'appairage remis par le Démon.
- **E05-REQ-45 — Commencer :** WHEN le joueur choisit de commencer sur cet appareil, le plugin doit faire créer le compte par le Démon, sans saisie.
- **E05-REQ-46 — Code au clavier Steam :** WHEN un joueur d'un Deck relié saisit au clavier Steam le code d'un autre appareil, le plugin doit le transmettre au Démon.
- **E05-REQ-47 — Déjà relié :** IF le Démon du Deck a déjà un compte, THEN le plugin ne doit demander aucun appairage.
- **E05-REQ-48 — Conflit avant le jeu :** WHEN la porte trouve un Conflit, le plugin doit afficher la modale de conflit avant de lancer le jeu.
- **E05-REQ-49 — Deux cartes égales :** La modale de conflit doit montrer les deux versions côte à côte, sans version présélectionnée ni recommandée.
- **E05-REQ-50 — Lignes de la carte :** Chaque carte de version doit montrer l'origine, l'émulateur, la dernière session, l'état d'envoi, la date de l'appareil et la taille.
- **E05-REQ-51 — Horloge douteuse :** IF une version porte l'indicateur « horloge douteuse », THEN sa carte doit afficher `conflict.clock_warning` à côté de la date.
- **E05-REQ-52 — Rassurer :** La modale de conflit doit afficher `conflict.reassure`.
- **E05-REQ-53 — Maintien de A :** WHEN le joueur maintient A 800 ms sur une carte, le plugin doit faire reprendre cette version par le Démon.
- **E05-REQ-54 — Relâcher annule :** IF le joueur relâche A avant 800 ms, THEN le plugin ne doit choisir aucune version.
- **E05-REQ-55 — Plus tard :** WHEN le joueur appuie sur B dans la modale de conflit, le plugin doit lancer le jeu sans choix sur ce Conflit.
- **E05-REQ-56 — Choix confirmé :** WHEN le Démon a repris la version choisie, le plugin doit afficher le toast `conflict.done`.
- **E05-REQ-57 — Un conflit à la fois :** Le plugin doit présenter les Conflits un par un, sans action groupée.
- **E05-REQ-58 — Appui simple :** WHERE le joueur a choisi l'appui simple dans les réglages du plugin, le plugin doit accepter un appui sur A au lieu du maintien.
- **E05-REQ-59 — Historique :** WHEN le joueur ouvre l'historique d'un jeu, le plugin doit lister ses Versions dans l'ordre de réception par le Service.
- **E05-REQ-60 — Restauration :** WHEN le joueur maintient A 800 ms sur une Version de l'historique, le plugin doit la faire restaurer par le Démon.
- **E05-REQ-61 (OKR-5) — Première synchro :** WHEN la première synchro réussit sur le Deck, le Démon doit enregistrer en horloge monotone la durée depuis la première ouverture du plugin.

Critères propres à la story :

- Le plugin doit afficher chaque état d'une Sauvegarde par son libellé traduit et son icône, pour les sept codes d'état de l'API locale, jamais par la couleur seule.
- Le plugin ne doit trier aucune Version ni aucune Sauvegarde par la date de l'appareil (INV-16) ; la date de l'appareil reste une ligne d'information.
- Un choix ou une restauration doit passer par les opérations `resolve`, `later` et `restore` de l'API locale, qui archivent la version locale avant d'écrire (INV-7) ; le plugin n'écrit rien lui-même.
- La ligne qui a le focus doit porter l'anneau `focus-ring-controller` et la jauge du maintien le composant `hold-to-confirm` de DESIGN.md.

## Invariants & Boundaries

- Binding invariants : `INV-5` (choix du joueur, aucune présélection), `INV-7` (copie avant écriture), `INV-9` (échec visible dans le panneau), `INV-13` (trois langues), `INV-16` (ordre par l'heure du Service), `INV-18` (B lance le jeu, Conflit ouvert), `INV-20` (appairage par code, sans mot de passe).
- Must not change : la porte, la sortie et le rattrapage de 5.1 ; sans choix, E05-REQ-18 et E05-REQ-19 restent vrais ; le mode de repli de 5.1 montre le Conflit à la sortie avec la même modale.
- Hors de cette story : écran de licence, achat et espace compte (5.3) ; saisie d'une clé de licence à la manette (non-goal) ; renommer ou retirer un appareil (bureau et espace compte web).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E05-REQ-33 à E05-REQ-35, E05-REQ-38 | faux Démon avec 7 Sauvegardes, dont une `failed` | état global avec icône et mot ; 5 récents ; « Tous les jeux » mène aux 7 ; la cause de l'échec est lisible | test TypeScript du panneau |
| E05-REQ-36 | appui sur X dans le panneau | une opération `sync` appelée | test TypeScript, fausse manette |
| E05-REQ-37 | 2 Conflits ouverts, puis 0 | « À trancher (2) », puis l'entrée disparaît | test TypeScript |
| E05-REQ-39, E05-REQ-40 | navigation panneau → Tous les jeux → Historique d'un jeu, puis B deux fois | jamais plus de deux niveaux ; retour au panneau | test TypeScript |
| E05-REQ-41, E05-REQ-42 | parcours complet sans événement tactile ; styles calculés | chaque action atteinte à la manette ; aucun texte sous 16 px | test TypeScript |
| E05-REQ-43 à E05-REQ-45 | Démon de test sans compte | deux choix seulement ; « rejoindre » montre un code `XXXX-XXXX` ; « commencer » crée le compte sans saisie | test de bout en bout avec le Service de test |
| E05-REQ-46 | code d'un second Démon saisi au faux clavier Steam sur le Deck relié | le second Démon reçoit son jeton et rejoint le compte | test de bout en bout |
| E05-REQ-47 | Démon de test déjà relié (cas de l'application de bureau) | aucun écran d'appairage | test TypeScript |
| E05-REQ-48 à E05-REQ-52 | `prepare` rend un Conflit dont une version a l'horloge douteuse | modale avant le lancement ; deux cartes de même poids, sans badge ; six lignes ; `conflict.clock_warning` ; `conflict.reassure` | test TypeScript |
| E05-REQ-53, E05-REQ-56 | maintien de A 800 ms sur la carte de l'autre appareil | `resolve` appelé pour cette version ; toast `conflict.done` ; jeu lancé ; `syncsave history` garde la version du Deck | test de bout en bout |
| E05-REQ-54 | A relâché à 500 ms | aucun appel à `resolve` | test TypeScript, horloge simulée |
| E05-REQ-55 | appui sur B | jeu lancé sur la version du Deck ; Conflit toujours listé | test de bout en bout |
| E05-REQ-57 | 3 Conflits ouverts | un Conflit par écran ; aucune action « tout prendre » | test TypeScript |
| E05-REQ-58 | réglage « appui simple » activé, appui bref sur A | version choisie | test TypeScript |
| E05-REQ-59 | trois Versions dont les dates d'appareil sont dans le désordre | ordre de réception par le Service | test TypeScript |
| E05-REQ-60 | maintien de A sur une Version ancienne | `restore` appelé ; la Version devient la Tête ; l'ancienne Tête reste dans l'historique | test de bout en bout |
| E05-REQ-61 (OKR-5) | première ouverture du plugin, puis première synchro 90 s plus tard, horloge monotone simulée | durée de 90 000 ms enregistrée ; aucun envoi sans accord du joueur (INV-19) | test Go du Démon |

Verify: Dans GitHub Actions, l'interface du plugin pilotée par une fausse manette face à un Démon et un Service de test : le Deck simulé rejoint un compte par code, la porte trouve un Conflit, le maintien de A reprend la version de l'autre appareil, un second Conflit reporté par B reste dans « À trancher », puis une Version de l'historique est restaurée. Contrôle manuel différé, par le fondateur sur un Steam Deck physique : le même parcours à la manette seule, en français et en espagnol.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/epic-steam-deck-mode-jeu.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-03, AD-14, AD-16, AD-22 ; États d'une Sauvegarde sur un Appareil)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#decky-e05
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-07--trancher-un-conflit
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#primitives-dinteraction
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Attend aussi 7.1, qui construit la création du compte et l'appairage par code dans l'API locale ; hitl passe de true à false (contrôle manuel différé). Les toasts de rattrapage passent à 5.1, qui porte le rattrapage.
- Assumption: Focus par défaut sur « J'utilise déjà {produit} sur un autre appareil » (ECR-31). `[HYPOTHÈSE de l'UX]`
- Assumption: Le réglage « appui simple » vit dans l'écran « Appareil et compte » du plugin. `[HYPOTHÈSE]`
- Assumption: La dernière session d'une carte vient de la durée de session que le Démon joint aux Versions depuis E02 ; « inconnue » sinon. `[HYPOTHÈSE de l'UX]`
