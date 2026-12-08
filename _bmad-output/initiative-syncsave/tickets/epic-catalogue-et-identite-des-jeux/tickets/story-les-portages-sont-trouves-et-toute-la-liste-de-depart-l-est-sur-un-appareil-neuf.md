---
id: 4
type: story
title: "Les portages sont trouvés, et toute la liste de départ l'est sur un appareil neuf"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-53, E03-REQ-54, E03-REQ-55, E03-REQ-56, E03-REQ-57]
okrs: [OKR-5, OKR-6]
invariants: [INV-1, INV-2, INV-14]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/catalog/adapter.schema.json
after: [6]
refined: true
hitl: false
risk: medium
---

# Les portages sont trouvés, et toute la liste de départ l'est sur un appareil neuf

## Description

Les adaptateurs de Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp relient leurs sauvegardes au jeu que chaque portage représente, sans les archives d'assets tirées de la ROM `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-13]`. Cette story clôt la liste de départ : une recette sur appareil neuf simulé, sous Windows et sous Linux, prouve que chaque émulateur de la liste est trouvé et relié au bon jeu sans chemin saisi. Elle se construit en dernier ; E04, E05, E06 et E10 l'attendent sous le nom « 3.4 ».

## Requirements

- **E03-REQ-53 — Portages trouvés :** WHEN le Démon démarre, il doit trouver Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp installés à leur emplacement par défaut.
- **E03-REQ-54 — Jeu fixe :** Le Démon doit relier chaque sauvegarde d'un portage au Jeu que ce portage représente, sans ROM ni identifiant lu.
- **E03-REQ-55 — Assets de ROM exclus :** IF un fichier d'un portage est une archive d'assets extraite de la ROM, THEN le Démon doit l'exclure de toute Version.
- **E03-REQ-56 — Appareil neuf :** WHEN le Démon démarre sur un appareil neuf, il doit trouver chaque émulateur installé de la liste de départ, sans chemin saisi.
- **E03-REQ-57 — Emplacements par système :** Chaque Adaptateur de la liste de départ doit déclarer ses emplacements par défaut sous Windows et sous Linux, Flatpak et EmuDeck compris.

## Invariants & Boundaries

- Binding invariants : `INV-1` (sauvegardes seulement), `INV-2` (aucun contenu protégé : les archives d'assets `.otr` et `.o2r` sont tirées de la ROM), `INV-14` (aucun chemin à saisir).
- Must not change : les adaptateurs des stories 3.1, 3.2, 3.3, 3.5 et 3.6 ; la recette sur appareil neuf les exerce sans les modifier, sauf correction d'un emplacement par défaut.
- Must not change : la Switch 2 reste hors périmètre tant qu'aucun émulateur ne la gère `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-19]`.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E03-REQ-53 | appareil simulé sous Windows, puis sous Linux, avec les trois portages | trois portages trouvés, méthode « seul » | test de détection |
| E03-REQ-54 | sauvegardes de chaque portage | chaque Sauvegarde reliée au Jeu du portage, sans état « à confirmer » | test du Cœur |
| E03-REQ-55, INV-2 | archives `.otr` et `.o2r` à côté des sauvegardes | aucune dans une Version | test négatif sur le manifeste |
| E03-REQ-56 (OKR-6) | appareil neuf simulé qui porte toute la liste de départ (Eden, Lichii, un fork de Ryujinx, RetroArch, Dolphin, PCSX2, PPSSPP, trois portages) à ses emplacements par défaut, sans état local | chaque émulateur trouvé « seul », chaque jeu relié ; enregistrement de détection avec la version du catalogue | test de bout en bout sous Windows et sous Linux simulés |
| E03-REQ-57 | validation du catalogue embarqué | chaque Adaptateur de la liste déclare des emplacements Windows et Linux ; un Adaptateur sans l'un des deux fait échouer le test | test du catalogue |
| OKR-5 | même recette | aucune saisie de chemin ni question avant la première synchro, hors jeux « à confirmer » | test de bout en bout ; la durée est mesurée par E04 |

Verify: Dans GitHub Actions, sur un appareil neuf simulé sous Windows puis sous Linux qui porte toute la liste de départ à ses emplacements par défaut, `syncsave scan` trouve chaque émulateur sans chemin saisi et relie chaque jeu ; aucune Version envoyée ne contient de ROM, de BIOS, de clé, de save state ni d'archive d'assets de portage.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/epic-catalogue-et-identite-des-jeux.md, sections Requirements et Done when
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-09, AD-11)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E03 ; section Invariants (INV-14)
- contract — contracts/catalog/adapter.schema.json

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — OQ-13 : la liste du PRD, RetroArch, Dolphin, PCSX2, PPSSPP, Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupage : RetroArch passe dans la 3.5, Dolphin, PCSX2 et PPSSPP dans la 3.6 ; la 3.4 garde les portages et la recette sur appareil neuf, et se construit en dernier.
- Assumption: [HYPOTHÈSE : un portage représente un seul Jeu, nommé par l'Adaptateur ; ses emplacements suivent les dispositions publiées par chaque portage, sous Windows et sous Linux].
- Assumption: [HYPOTHÈSE : E03 livre les emplacements Linux et les teste avec un système simulé ; la preuve sur un vrai Linux, sur Steam Deck et sur console vient avec E04, E05 et E06].
