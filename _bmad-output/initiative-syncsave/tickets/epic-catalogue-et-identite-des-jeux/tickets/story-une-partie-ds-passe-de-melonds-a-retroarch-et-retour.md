---
id: 7
type: story
title: "Une partie DS passe de melonDS à RetroArch et retour"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-58, E03-REQ-59, E03-REQ-60, E03-REQ-61, E03-REQ-62, E03-REQ-63, E03-REQ-64]
okrs: [OKR-6]
invariants: [INV-1, INV-2, INV-3, INV-4, INV-6, INV-9, INV-14]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/catalog/adapter.schema.json
  - contracts/archive/version-format.md
after: [5]
refined: true
hitl: false
risk: high
---

# Une partie DS passe de melonDS à RetroArch et retour

## Description

L'utilisateur joue à ses jeux DS avec melonDS sur sa Retroid Pocket et veut reprendre la même partie sur son PC, puis l'inverse. Cette story pose la moitié PC, sous Windows et Linux : melonDS autonome, que sa sauvegarde soit à côté du jeu ou dans un dossier choisi, et les cœurs melonDS DS et melonDS de RetroArch. Un même jeu est la même Sauvegarde partout. La story 10.4 réutilise l'adaptateur sur Android.

## Requirements

- **E03-REQ-58 — melonDS trouvé :** WHEN le Démon démarre, il doit trouver melonDS par ses réglages à un emplacement connu, sans chemin saisi.
- **E03-REQ-59 — Dossier des réglages :** Le Démon doit lire les sauvegardes de melonDS dans le dossier choisi dans ses réglages, sinon à côté de chaque ROM.
- **E03-REQ-60 — Empreinte d'une ROM DS :** Le Démon doit identifier un jeu DS par l'empreinte rcheevos de sa ROM, égale pour une ROM entière, réduite ou rangée dans une archive `.zip`.
- **E03-REQ-61 — Rien d'autre que la sauvegarde :** IF un fichier `.sav` est à côté des ROM sans ROM DS du même nom, THEN le Démon doit le laisser de côté.
- **E03-REQ-62 — Cœurs DS de RetroArch :** Le Démon doit relier les `.srm` du cœur melonDS DS et les `.sav` du cœur melonDS au même Jeu que melonDS.
- **E03-REQ-63 — Octets inchangés :** WHEN une partie passe d'un de ces émulateurs à un autre, le Démon doit écrire les mêmes octets sous le nom local du fichier.
- **E03-REQ-64 — Fichier inutilisable retenu :** IF un fichier de sauvegarde est vide, ou compressé par RetroArch alors qu'un autre émulateur lit ce jeu, THEN le Démon ne doit pas l'envoyer.

## Invariants & Boundaries

- Binding invariants : `INV-1` et `INV-2` (ni ROM, ni BIOS, ni firmware, ni NAND, ni save state), `INV-3`, `INV-4`, `INV-6`, `INV-9`, `INV-14`.
- Must not change : clés des Sauvegardes existantes ; aucune conversion de format (AD-10).
- Hors de cette story : DeSmuME et DraStic (`.dsv`, story 3.8) ; Android (10.4, 10.2) ; DSiWare et NAND de la DSi ; sauvegardes GBA du second port.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E03-REQ-58 | réglages chez EmuDeck, Scoop, winget, à la racine du disque ; Linux natif et Flatpak | trouvé, méthode « seul » | test de détection |
| E03-REQ-59 | sauvegarde à côté ; dossier choisi ; ancien `melonDS.ini` ; dossier absent, relatif, réglages illisibles | bon dossier lu ; sinon aucune sauvegarde devinée | test de détection |
| E03-REQ-60 | ROM factice entière, avec remplissage, en `.zip`, tronquée | une empreinte ; aucune pour la ROM tronquée | test du Cœur |
| E03-REQ-61, INV-2 | `.sav` d'un jeu GBA ou SNES, `.sav` seul, save state, firmware, BIOS à côté | aucun dans une Version | tests de détection et de bout en bout |
| E03-REQ-61 | deux jeux de même nom dans deux dossiers ; deux ROM de même nom pour un dossier choisi | deux Jeux ; Sauvegarde « à confirmer » | test de détection |
| E03-REQ-62, E03-REQ-63 | melonDS, puis RetroArch, puis melonDS, sur deux Démons | fichiers égaux octet pour octet ; ROM intacte ; ancien fichier au coffre | test du Démon |
| E03-REQ-64 | fichier vide au premier lancement ; vidé pendant une écriture ; `.srm` compressé | rien n'est envoyé ; le fichier vide reçoit la partie du compte ; le compressé est retenu avec son motif | test du Démon |
| INV-3, INV-4 | partie jouée des deux côtés ; melonDS ouvert | Conflit qui garde les deux ; aucune écriture | test du Démon |

Verify: Dans GitHub Actions, sous Windows et Linux, une partie faite dans melonDS reprend dans le cœur melonDS DS d'un second Démon puis revient, octet pour octet ; un appareil neuf qui porte melonDS est trouvé sans chemin saisi. Contrôle manuel différé : un vrai jeu entre melonDS sur PC et melonDS sur la Retroid.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/epic-catalogue-et-identite-des-jeux.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07 à AD-11)
- contract — contracts/catalog/adapter.schema.json
- sources des émulateurs — section Sources du plan de la story

## Notes

- Decision: 2026-12-28 — L'utilisateur joue avec melonDS sur sa Retroid ; priorité à melonDS Android ↔ melonDS PC ; DraStic et DeSmuME en analyse seule.
- Assumption: [HYPOTHÈSE : seule l'extension `.nds` est une ROM DS cherchée ; `.srl`, `.dsi` et `.ids` attendront une demande, car les ajouter à la liste de refus toucherait les autres systèmes].
- Assumption: [HYPOTHÈSE : `C:/melonDS` et `Documents/melonDS` sont des emplacements courants du `.zip` de melonDS, qui garde ses réglages à côté de son exécutable ; ailleurs, le joueur relie le dossier].
- Assumption: [HYPOTHÈSE : la prochaine version publiée est la 0.2.0 ; le catalogue qui porte la DS l'exige, la 0.1.0 le refuserait].
