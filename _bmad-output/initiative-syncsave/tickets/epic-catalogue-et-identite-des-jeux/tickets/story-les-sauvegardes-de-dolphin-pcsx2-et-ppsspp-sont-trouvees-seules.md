---
id: 6
type: story
title: "Les sauvegardes de Dolphin, PCSX2 et PPSSPP sont trouvées seules"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-48, E03-REQ-49, E03-REQ-50, E03-REQ-51, E03-REQ-52]
okrs: [OKR-6]
invariants: [INV-1, INV-2, INV-14]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - contracts/catalog/adapter.schema.json
after: [5]
refined: true
hitl: false
risk: medium
---

# Les sauvegardes de Dolphin, PCSX2 et PPSSPP sont trouvées seules

## Description

Les adaptateurs des trois émulateurs à disque de la liste de départ sont trouvés sans chemin saisi : chaque jeu est identifié par l'identifiant lu dans son chemin (serial, identifiant de jeu GameCube ou Wii), une carte mémoire partagée par plusieurs jeux est une seule Sauvegarde, et save states, BIOS et NAND système restent hors de toute Version. Dolphin est aussi l'émulateur du fondateur, à côté d'Eden et de Lichii.

## Requirements

- **E03-REQ-48 — Émulateurs à disque trouvés :** WHEN le Démon démarre, il doit trouver Dolphin, PCSX2 et PPSSPP installés à leur emplacement par défaut, sans chemin saisi.
- **E03-REQ-49 — Identité par serial :** Le Démon doit identifier le Jeu d'une sauvegarde de système à disque par l'identifiant de jeu lu dans son chemin.
- **E03-REQ-50 — Conteneur multi-jeux :** Le Démon doit synchroniser une carte mémoire partagée par plusieurs jeux comme une seule Sauvegarde.
- **E03-REQ-51 — Save states exclus :** IF un fichier de Dolphin, de PCSX2 ou de PPSSPP est un save state, THEN le Démon doit l'exclure de toute Version.
- **E03-REQ-52 — Système exclu :** IF un dossier est un dossier de BIOS, de NAND système ou de clés de ces émulateurs, THEN le Démon doit l'exclure de toute Version.

## Invariants & Boundaries

- Binding invariants : `INV-1` (sauvegardes seulement), `INV-2` (aucun contenu protégé), `INV-14` (aucun chemin à saisir).
- Must not change : aucune extraction ni fusion par jeu dans une carte mémoire partagée ; aucune conversion entre une carte et des fichiers par jeu (AD-10).
- Must not change : les règles d'écriture sûre (AD-07) valent pour une carte mémoire entière, qui n'est jamais écrite pendant que l'émulateur tourne.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E03-REQ-48 | appareil simulé sous Windows (dont `%APPDATA%\Dolphin Emulator`), puis sous Linux (natif, Flatpak, EmuDeck) | les trois émulateurs trouvés, méthode « seul » | test de détection |
| E03-REQ-49 | sauvegardes PPSSPP par dossier de serial ; fichiers GCI de Dolphin ; sauvegarde Wii par identifiant de titre | chaque Sauvegarde porte l'identifiant de son Jeu | test du Cœur |
| E03-REQ-50 | carte mémoire PCSX2 et carte GameCube de Dolphin, chacune partagée par deux jeux | une Sauvegarde par carte ; reprise de la carte entière sur un second Démon simulé | test de bout en bout à deux Démons simulés |
| E03-REQ-51 | `StateSaves/` de Dolphin, save states de PCSX2 et de PPSSPP à côté des sauvegardes | aucun dans une Version | test négatif sur le manifeste |
| E03-REQ-52, INV-2 | dossier `bios` de PCSX2, NAND système et fichiers de clés Wii de Dolphin, `flash0` de PPSSPP | aucun dans une Version ; un Adaptateur dont la racine les contient est refusé par la validation du catalogue | test négatif |

Verify: Dans GitHub Actions, sur un appareil simulé sous Windows qui reprend la disposition de Dolphin du fondateur (`GC/`, `Wii/`, `StateSaves/`), puis sous Linux avec PCSX2 et PPSSPP : `syncsave scan` trouve les trois émulateurs sans chemin saisi, chaque jeu porte son identifiant, une carte mémoire partagée donne une seule Sauvegarde, et aucune Version ne contient de save state ni de BIOS.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/epic-catalogue-et-identite-des-jeux.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07, AD-08, AD-10, AD-11)
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md (disposition de Dolphin)
- contract — contracts/catalog/adapter.schema.json

## Notes

- Assumption: [HYPOTHÈSE : une carte mémoire partagée est une seule Sauvegarde nommée par la carte et son emplacement ; elle n'a pas de Jeu unique et n'est donc jamais « à confirmer »].
- Assumption: Les fixtures reprennent les dispositions publiées par chaque émulateur, avec des fichiers synthétiques ; aucun BIOS ni aucune clé réels n'entrent dans le dépôt (INV-2).
- Assumption: La disposition en dossier GCI et la carte `.raw` de Dolphin sont deux familles de format distinctes, jamais synchronisées ensemble (AD-10).
