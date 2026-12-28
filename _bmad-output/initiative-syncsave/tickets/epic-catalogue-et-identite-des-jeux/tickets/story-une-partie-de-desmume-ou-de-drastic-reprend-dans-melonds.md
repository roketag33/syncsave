---
id: 8
type: story
title: "Une partie de DeSmuME ou de DraStic reprend dans melonDS"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-65, E03-REQ-66, E03-REQ-67, E03-REQ-68]
okrs: [OKR-6]
invariants: [INV-1, INV-3, INV-5, INV-6, INV-7]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/archive/version-format.md
after: [7]
refined: true
hitl: true
risk: high
---

# Une partie de DeSmuME ou de DraStic reprend dans melonDS

## Description

Analyse et cadrage, sans code. DeSmuME et DraStic gardent une partie dans un fichier `.dsv`. Le joueur qui change d'émulateur veut la reprendre dans melonDS, une fois, sans risque pour l'original.

## Analyse

**DeSmuME, établi par son code** ([mc.cpp](https://github.com/TASEmulators/desmume/blob/master/desmume/src/mc.cpp), [mc.h](https://github.com/TASEmulators/desmume/blob/master/desmume/src/mc.h)). Le fichier est la mémoire brute, suivie d'un pied de 122 octets : un texte de 82 octets, cinq entiers (taille écrite, taille complétée, type, taille d'adresse, taille de la mémoire), une version à 0 et la marque `|-DESMUME SAVE-|`.

- `.dsv` vers `.sav` : retirer le pied ne perd aucune donnée du jeu ; la marque, la version et la taille rendent le contrôle sûr.
- `.sav` vers `.dsv` : non neutre. DeSmuME complète aux tailles 512 o, 8, 32, 64, 256, 512 Kio et au-delà ; 128 Kio, taille de melonDS, n'y est pas et devient 256 Kio. Le type et la taille d'adresse ne sont pas dans un `.sav`. L'aller-retour ne rend donc pas toujours les mêmes octets, et l'empreinte porte sur le contenu (INV-6) : une conversion continue ferait naître de fausses versions.
- DeSmuME lit seul un `.sav` brut placé dans son dossier quand aucun `.dsv` n'existe.

**DraStic, non établi.** Son code est fermé et aucune documentation de son format n'a été trouvée. Un outil tiers garde la plus grande puissance de deux du fichier ([drastic2melonDS](https://github.com/uttarayan21/drastic2melonDS)) : il suppose le même principe, sans le prouver. L'application a été [retirée de Google Play en février 2025](https://www.timeextension.com/news/2025/02/nintendo-ds-emulator-drastic-pulled-from-google-play-store).

**Conclusion.** Pas de synchronisation continue. Un import à sens unique, demandé par le joueur, est sûr pour un `.dsv` au pied valide.

## Requirements

- **E03-REQ-65 — Import demandé :** WHEN le joueur importe un `.dsv` pour un jeu DS, le Démon doit créer une nouvelle version de ce jeu avec la mémoire brute du fichier.
- **E03-REQ-66 — Pied contrôlé :** IF la marque, la version ou la taille du pied ne correspondent pas au fichier, THEN le Démon doit refuser l'import et le dire.
- **E03-REQ-67 — Taille connue :** IF la taille de la mémoire brute n'est pas une de celles de melonDS, THEN le Démon doit refuser l'import et le dire.
- **E03-REQ-68 — Original intact :** Le Démon ne doit jamais modifier ni supprimer le `.dsv` importé.

## Invariants & Boundaries

- La version importée passe par la règle normale : version en cours au coffre (INV-7), Conflit si les deux côtés ont changé, choix du joueur.
- Hors périmètre : écrire un `.dsv` ; importer un save state (`.dst`, `.dss`) ; synchroniser DeSmuME ou DraStic en continu.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E03-REQ-65, E03-REQ-68 | `.dsv` factice de 512 Kio au pied valide | version égale aux 512 Kio, octet pour octet ; `.dsv` inchangé | test du Démon |
| E03-REQ-66 | marque absente, version 1, taille fausse, fichier tronqué | refus, rien d'écrit | test du Cœur |
| E03-REQ-67 | mémoire de 32 Kio | refus, rien d'écrit | test du Cœur |
| INV-3, INV-7 | partie melonDS non envoyée | les deux gardées | test du Démon |

Verify: Dans GitHub Actions, un `.dsv` factice importé reprend dans melonDS octet pour octet, et un pied faux est refusé sans rien écrire.

## Notes

- Open question: l'utilisateur joue avec melonDS ; cet import lui sert-il encore ? (utilisateur)
- Open question: DraStic demande un fichier réel fourni par un joueur qui l'accepte, pour vérifier la présence du pied avant toute promesse.
