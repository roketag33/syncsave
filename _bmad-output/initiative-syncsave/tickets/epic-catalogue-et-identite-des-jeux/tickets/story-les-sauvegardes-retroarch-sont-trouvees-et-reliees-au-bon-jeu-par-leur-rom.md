---
id: 5
type: story
title: "Les sauvegardes RetroArch sont trouvées et reliées au bon jeu par leur ROM"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-37, E03-REQ-38, E03-REQ-39, E03-REQ-40, E03-REQ-41, E03-REQ-42, E03-REQ-43, E03-REQ-44, E03-REQ-45, E03-REQ-46, E03-REQ-47]
okrs: [OKR-6]
invariants: [INV-1, INV-2, INV-3, INV-6, INV-14]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/catalog/adapter.schema.json
after: [3]
refined: true
hitl: false
risk: high
---

# Les sauvegardes RetroArch sont trouvées et reliées au bon jeu par leur ROM

## Description

Premier adaptateur hors Switch : RetroArch est trouvé sans chemin saisi, chaque sauvegarde est reliée à sa ROM par le nom puis par l'empreinte normalisée des règles rcheevos (second niveau d'identité posé par la story 3.3), les `.srm` compressés passent tels quels, chaque région reste un jeu distinct et les liens d'EmuDeck sont suivis. La ROM est lue pour son empreinte, jamais envoyée (INV-2).

## Requirements

- **E03-REQ-37 — RetroArch trouvé :** WHEN le Démon démarre, il doit trouver RetroArch installé à son emplacement par défaut, sans chemin saisi.
- **E03-REQ-38 — Clé par nom de ROM :** Le Démon doit relier chaque fichier de sauvegarde RetroArch à sa ROM par le nom du fichier.
- **E03-REQ-39 — Empreinte de ROM :** WHEN la ROM d'une sauvegarde RetroArch est trouvée, le Démon doit calculer son empreinte normalisée selon les règles rcheevos du système.
- **E03-REQ-40 — ROM jamais transférée :** Le Démon ne doit jamais inclure dans une Version une ROM lue pour son empreinte.
- **E03-REQ-41 — ROM introuvable :** IF la ROM d'une sauvegarde RetroArch est introuvable, THEN le Démon doit marquer son Jeu « à confirmer ».
- **E03-REQ-42 — Régions distinctes :** Le Démon doit traiter deux régions d'un même jeu comme deux Jeux distincts.
- **E03-REQ-43 — SRM compressé :** Le Démon doit inclure un `.srm` brut, compressé en deflate ou en Zstandard, sans le convertir.
- **E03-REQ-44 — Famille par cœur :** Le Démon doit donner à une sauvegarde RetroArch la famille de format de son cœur, ou d'un cœur déclaré compatible.
- **E03-REQ-45 — Cœur inconnu :** IF le cœur d'une sauvegarde RetroArch ne peut pas être déterminé, THEN le Démon doit marquer cette Sauvegarde « à confirmer ».
- **E03-REQ-46 — Liens suivis :** WHEN un dossier de sauvegarde est un lien symbolique, comme ceux d'EmuDeck, le Démon doit suivre le lien jusqu'à sa cible.
- **E03-REQ-47 — Lien préservé :** WHEN le Démon écrit une Version reçue derrière un lien symbolique, il doit écrire dans la cible sans remplacer le lien.

## Invariants & Boundaries

- Binding invariants : `INV-1` (sauvegardes seulement), `INV-2` (aucun contenu protégé), `INV-3` (jamais d'écrasement non envoyé), `INV-6` (jamais l'horloge), `INV-14` (aucun chemin à saisir).
- Must not change : aucune conversion entre cœurs ni entre formats (AD-10) ; deux Liaisons de familles ni égales ni déclarées compatibles ne se synchronisent jamais (E02-REQ-32).
- Must not change : save states (`.state*`), BIOS et dossier `system` de RetroArch restent hors de toute Version (liste de refus du Cœur, AD-11).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E03-REQ-37 | appareil simulé sous Windows, puis sous Linux (installation native, Flatpak, EmuDeck) | RetroArch trouvé, méthode « seul » | test de détection |
| E03-REQ-38, E03-REQ-39 | deux Démons simulés, même ROM de test sous deux noms différents | même empreinte, même Sauvegarde | test de bout en bout à deux Démons simulés |
| E03-REQ-39 | ROM de test d'un système à cartouche avec en-tête (règle rcheevos d'en-tête ignoré) | empreinte égale à la valeur attendue par les règles rcheevos | test du Cœur avec valeurs de référence |
| E03-REQ-40, INV-2 | ROM, BIOS et save state placés à côté des sauvegardes | aucun dans la Version envoyée | test négatif sur le manifeste |
| E03-REQ-41 | sauvegarde dont la ROM est absente | Jeu « à confirmer » ; aucun envoi avant confirmation (E03-REQ-32) | test du Démon |
| E03-REQ-42 | ROM de test en deux régions, même titre | deux Jeux, deux Sauvegardes | test du Cœur |
| E03-REQ-43 | `.srm` brut, compressé deflate, compressé Zstandard | les trois reconnus ; octets reçus identiques aux octets envoyés | test de bout en bout |
| E03-REQ-44 | même jeu sous deux cœurs déclarés compatibles, puis non déclarés | une Sauvegarde ; puis deux Liaisons refusées à la synchro commune | test du Démon |
| E03-REQ-45 | sauvegarde dont le cœur n'apparaît ni dans le chemin ni dans une liste de lecture | Sauvegarde « à confirmer » | test du Démon |
| E03-REQ-46, E03-REQ-47 | dossier `saves` d'EmuDeck en lien symbolique ; Version reçue | sauvegardes trouvées dans la cible ; Version écrite dans la cible ; le lien existe toujours et pointe au même endroit | test sous Linux simulé (CI Linux) |
| INV-3 | sauvegarde RetroArch modifiée et non envoyée ; Version reçue | aucune écriture | test de non-écrasement |

Verify: Dans GitHub Actions, deux Démons simulés face à un seul Service, l'un sous Windows, l'autre sous Linux avec EmuDeck et son lien symbolique : la même ROM de test, nommée différemment sur chacun, donne la même Sauvegarde ; une partie faite sur le premier reprend sur le second, derrière le lien ; aucune Version ne contient de ROM.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/epic-catalogue-et-identite-des-jeux.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07, AD-08, AD-10, AD-11)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E03 (notes « Saved for this epic »)
- contract — contracts/catalog/adapter.schema.json

## Notes

- Assumption: [HYPOTHÈSE : la ROM est cherchée dans les listes de lecture de RetroArch et dans les dossiers de contenu de sa configuration ; le Démon ne parcourt pas tout le disque].
- Assumption: [HYPOTHÈSE : le cœur se lit dans le dossier de sauvegarde quand RetroArch range par cœur, sinon dans la liste de lecture ; sinon la Sauvegarde est « à confirmer » (E03-REQ-45)].
- Assumption: Les ROM de test sont des fichiers synthétiques générés par les tests, jamais des ROM commerciales ; les valeurs de référence de l'empreinte viennent des règles rcheevos publiées.
- Assumption: La clé de Jeu tirée d'une empreinte doit tenir dans le format d'identifiant de la clé canonique du protocole, ou le constructeur l'étend ; le contrat `/v1` reste compatible avec les Sauvegardes Switch existantes.
- Contrôle en plus (risque élevé) : deux ROM de même nom mais d'empreintes différentes sur deux appareils ne doivent jamais partager une Sauvegarde.
