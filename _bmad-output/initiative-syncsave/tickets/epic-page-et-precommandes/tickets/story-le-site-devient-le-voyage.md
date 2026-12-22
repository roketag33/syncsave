---
id: 5
type: story
title: "Le site devient « le voyage »"
parent: epic-page-et-precommandes
covers: [E01-REQ-60, E01-REQ-66, E01-REQ-67, E01-REQ-68, E01-REQ-69, E01-REQ-70, E01-REQ-71]
invariants: [INV-1, INV-2, INV-5, INV-13]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
after: [4]
refined: true
hitl: true
risk: low
---

# Le site devient « le voyage »

## Description

Toutes les pages du site prennent le style choisi par l'utilisateur le 2026-12-22 : un monde en pixel art où la même partie passe du PC au Steam Deck puis à la console, du soir au matin. Le geste du haut de page le montre sans script. Le contenu et l'ordre des sections ne changent pas.

## Requirements

- **E01-REQ-60 — Typographie :** Les pages du site doivent utiliser seulement les tailles de texte de la section Site de DESIGN.md.
- **E01-REQ-66 — Le voyage :** WHEN un visiteur choisit un des trois appareils du haut de page, la page doit y montrer la même partie, à la même heure de jeu.
- **E01-REQ-67 — Geste sans script :** Le choix de l'appareil doit marcher sans JavaScript, au toucher, à la souris et au clavier.
- **E01-REQ-68 — Images et polices du Service :** Les pages du site doivent charger leurs images et leurs polices depuis le Service seulement.
- **E01-REQ-69 — Dessins d'une même version :** WHEN une nouvelle version du site change une image ou une police, son adresse doit changer.
- **E01-REQ-70 — Mouvement :** WHERE le système du visiteur demande moins de mouvement, la page ne doit rien animer.
- **E01-REQ-71 — Contraste :** Chaque texte du site doit garder un contraste d'au moins 4,5:1 avec son fond.

Critères propres à la story :

- Les dessins viennent de `web/landing/art/draw.py`, qui rend toujours les mêmes fichiers dans `web/landing/static/img`. Pour en changer un : modifier le programme, puis `uv run web/landing/art/draw.py web/landing/static/img`.
- Les polices (Jersey 15, Alegreya Sans 500 et 800) sont des copies non modifiées de Google Fonts, servies avec leur licence (SIL OFL 1.1) et leur empreinte dans `web/landing/static/fonts/NOTICE.txt`. L'utilisateur a accepté leur téléchargement le 2026-12-22 ; Jersey 25, acceptée aussi, n'a pas servi.
- Une image ou une police que la feuille de style nomme mais qui n'existe pas empêche le Service de démarrer.
- Aucun nom, logo ni couleur d'une marque de console (E01-REQ-16) : les appareils dessinés sont génériques.

## Invariants & Boundaries

- Binding invariants : `INV-1` et `INV-2` (le bloc « jamais synchronisé » reste une section à part), `INV-5` (aucune version choisie d'avance dans l'exemple de conflit), `INV-13` (textes du geste en trois langues).
- Must not change : la politique de sécurité du contenu, le texte de consentement et sa version, les deux titres testés, l'ordre des neuf sections, le poids égal des deux formules.
- Hors de cette story : les applications (bureau, Decky, console), qui gardent leurs jetons ; l'ouverture publique, qui attend les mentions légales (OQ-31).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E01-REQ-66, E01-REQ-67 | accueil en trois langues | trois boutons radio hors du formulaire, le PC choisi, chacun avec son écran, son étiquette et sa touche ; textes du geste présents ; aucun script | `TestHeroJourney`, `TestPagesHaveNoScriptNorCaptcha` ; essai dans un navigateur à 360, 390, 820, 1024, 1280, 1440 et 1920 px |
| E01-REQ-68, E01-REQ-69 | feuille de style servie | chaque `url()` mène à une image ou une police du Service, avec son empreinte, et répond 200 | `TestPagesHaveNoBrandAndNoThirdParty`, `TestVersionedStylesheet` |
| E01-REQ-60 | feuille de style | chaque taille est un jeton de DESIGN.md | `TestTypographyFollowsTheScale` |
| E01-REQ-70 | `prefers-reduced-motion` | aucune transition ni animation | lecture de la feuille de style : tout mouvement est sous `no-preference` |
| E01-REQ-71 | couleurs de la feuille de style | seuils tenus | `TestColoursAreReadable` |
| licence des polices | fichiers servis | `NOTICE.txt` nomme chaque police avec son empreinte ; les deux licences sont là | `TestFontsCarryTheirLicence` |

Contrôle de l'utilisateur : il juge au résultat visible ; les captures lui sont montrées avant la mise en ligne.
