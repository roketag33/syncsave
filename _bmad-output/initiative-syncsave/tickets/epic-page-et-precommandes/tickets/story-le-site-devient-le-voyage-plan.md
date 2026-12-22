---
title: 'Le site devient « le voyage »'
type: feature
ticket: '5'
created: '2026-12-22'
status: built
risk: low
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-page-et-precommandes/tickets/story-le-site-devient-le-voyage.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
---

# Plan : le site devient « le voyage »

Le style se cherche en image, avec l'utilisateur, avant le code : trois maquettes montrées, une choisie, ses dessins refaits en pixel art, puis validés. Le code reprend ensuite la maquette validée.

## Implementation Notes

- `web/landing/art/draw.py` dessine tout, du monde de l'accueil aux objets de la section « jamais ». Il ne tourne pas dans la CI : ses images sont commitées. Une palette exacte garde le monde entier sous 16 Ko.
- Le haut de page tient sur trois boutons radio et des propriétés CSS (`--x`, la place du personnage ; `--view`, le milieu de la vue). Chaque écran a son personnage, coupé au bord de l'écran ; la sauvegarde jaune passe derrière les appareils.
- La place gardée sous chaque colonne de texte est la hauteur de l'appareil qui se trouve dessous : un texte plus long pousse les appareils, il ne passe jamais dessus. Vérifié dans les trois langues avec les deux titres.
- `versionedStylesheet` (`internal/server/web/server.go`) ajoute l'empreinte de chaque image et police dans la feuille de style. Les couches du haut de page ne s'ajustent que si elles sont de la même version.
- Écart avec la maquette : le titre est en Jersey 15 à 108 px au lieu de Jersey 25 à 100 px, pour que ses pixels aient exactement la taille de ceux du dessin.
- Les textes français du site gagnent des espaces insécables avant « : », « ? », « ; » et dans les guillemets.

## Review Triage Log

- Vu en passant sur la page : un texte sur une étoile vive (étoiles ternies derrière les textes), la lune derrière le titre espagnol (gardée dans la bande de l'en-tête, absente entre 760 et 1 099 px), un débordement à 360 px (colonne bornée), deux sols superposés en bas de la confirmation (la scène se pose sur celui du pied de page).
- Reporté : une image d'aperçu pour les liens partagés dans les communautés.
