---
name: "SyncSave (nom de travail)"
description: "Synchro de sauvegardes de jeux émulés : calme, factuelle, lisible à la manette et sur petit écran. Sombre par défaut. Identité de marque en attente du nom définitif (OQ-2)."
version: 1.4.0
status: draft
updated: 2026-12-31
colors:
  surface-base: '#111318'
  surface-raised: '#1A1D23'
  surface-sunken: '#000000'
  border-subtle: '#2C313A'
  border-strong: '#6B7586'
  ink-primary: '#ECEEF2'
  ink-secondary: '#A9B0BC'
  ink-disabled: '#6B7280'
  ink-on-accent: '#0B1020'
  ink-on-attention: '#1A1200'
  accent: '#8AB4FF'
  accent-dim: '#22324F'
  status-ok: '#4FC98B'
  status-sync: '#8AB4FF'
  status-attention: '#F2B84B'
  attention-dim: '#3A2E12'
  status-error: '#FF7A7A'
  status-neutral: '#A9B0BC'
  focus-ring: '#ECEEF2'
  surface-base-light: '#F6F7F9'
  surface-raised-light: '#FFFFFF'
  border-strong-light: '#7A8394'
  ink-primary-light: '#14171C'
  ink-secondary-light: '#4E5562'
  accent-light: '#2F5FD0'
  status-ok-light: '#1F7A4D'
  status-attention-light: '#8A5A00'
  status-error-light: '#B42318'
site-colors:
  night: '#0B1A28'
  deep: '#08131D'
  board: '#0E2130'
  slot: '#142C3C'
  rim: '#4C7F86'
  line: '#274552'
  snow: '#FFF6DA'
  mist: '#B7C6C4'
  ink: '#1A0D12'
  ember: '#F0532D'
  save: '#FFCF4D'
  error: '#FFA695'
  missing: '#F2B84B'
site-typography:
  pixel-family:
    fontFamily: '"Jersey 15" (servie par le Service), dessinée sur 27 pixels par cadratin'
  text-family:
    fontFamily: '"Alegreya Sans", 500 et 800 (servie par le Service)'
  display: { fontSize: '54, 81, 108 ou 135px selon la largeur' }
  display-long: { fontSize: '54, 81 ou 108px, pour le titre A, deux fois plus long' }
  brand: { fontSize: '40.5 ou 54px' }
  title: { fontSize: 54px }
  heading: { fontSize: 27px }
  lead: { fontSize: '22 ou 24px' }
  body: { fontSize: 19px }
  meta: { fontSize: 17px }
  input: { fontSize: 19px }
typography:
  ui-family:
    fontFamily: 'system-ui, "Segoe UI", Cantarell, "Noto Sans", sans-serif'
  handheld-family:
    fontFamily: '"Noto Sans" (police embarquée, sous-ensemble Latin étendu)'
  display:
    fontSize: 32px
    fontWeight: 700
    lineHeight: 1.2
  title:
    fontSize: 20px
    fontWeight: 600
    lineHeight: 1.3
  body:
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.5
  meta:
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.4
  deck-body:
    note: 'Hérite de la police Steam (composants Decky) ; jamais sous 16px'
  handheld-body:
    fontSize: 24px
    fontWeight: 400
    lineHeight: 1.3
  handheld-title:
    fontSize: 30px
    fontWeight: 700
    lineHeight: 1.2
  code:
    fontFamily: 'ui-monospace, "Cascadia Mono", "DejaVu Sans Mono", monospace'
    fontSize: 28px
    fontWeight: 700
    letterSpacing: 0.15em
rounded:
  sm: 4px
  md: 8px
  lg: 12px
  full: 9999px
spacing:
  '1': 4px
  '2': 8px
  '3': 12px
  '4': 16px
  '5': 24px
  '6': 32px
  '8': 48px
  handheld-margin: 24px
  touch-target: 44px
components:
  status-pill-ok:
    textColor: '{colors.status-ok}'
    icon: 'coche'
    rounded: '{rounded.full}'
  status-pill-sync:
    textColor: '{colors.status-sync}'
    icon: 'flèche haut ou bas'
    rounded: '{rounded.full}'
  status-pill-attention:
    textColor: '{colors.ink-on-attention}'
    backgroundColor: '{colors.status-attention}'
    icon: 'deux pages'
    rounded: '{rounded.full}'
  status-pill-error:
    textColor: '{colors.status-error}'
    icon: 'triangle'
    rounded: '{rounded.full}'
  status-pill-neutral:
    textColor: '{colors.status-neutral}'
    icon: 'nuage barré'
    rounded: '{rounded.full}'
  button-primary:
    backgroundColor: '{colors.accent}'
    textColor: '{colors.ink-on-accent}'
    rounded: '{rounded.md}'
    padding: '{spacing.3}'
  button-secondary:
    backgroundColor: '{colors.surface-raised}'
    textColor: '{colors.ink-primary}'
    borderColor: '{colors.border-strong}'
    rounded: '{rounded.md}'
    padding: '{spacing.3}'
  version-card:
    backgroundColor: '{colors.surface-raised}'
    borderColor: '{colors.border-strong}'
    selectedBorderColor: '{colors.accent}'
    selectedBackground: '{colors.accent-dim}'
    rounded: '{rounded.lg}'
    padding: '{spacing.4}'
  conflict-banner:
    backgroundColor: '{colors.attention-dim}'
    textColor: '{colors.ink-primary}'
    accentColor: '{colors.status-attention}'
    rounded: '{rounded.md}'
  list-row:
    backgroundColor: '{colors.surface-base}'
    focusBackground: '{colors.accent-dim}'
    dividerColor: '{colors.border-subtle}'
    minHeight: '{spacing.touch-target}'
  focus-ring-pointer:
    color: '{colors.focus-ring}'
    width: 2px
    offset: 2px
  focus-ring-controller:
    color: '{colors.focus-ring}'
    width: 4px
    background: '{colors.accent-dim}'
  hold-to-confirm:
    fillColor: '{colors.accent}'
    trackColor: '{colors.border-subtle}'
    duration: 800ms
  toast:
    backgroundColor: '{colors.surface-raised}'
    textColor: '{colors.ink-primary}'
    rounded: '{rounded.md}'
  pairing-code:
    typography: '{typography.code}'
    textColor: '{colors.ink-primary}'
    backgroundColor: '{colors.surface-sunken}'
    rounded: '{rounded.md}'
  handheld-screen:
    backgroundColor: '{colors.surface-sunken}'
    textColor: '{colors.ink-primary}'
    typography: '{typography.handheld-body}'
    margin: '{spacing.handheld-margin}'
---

# DESIGN.md — système visuel (initiative SyncSave)

Ce contrat fixe les jetons visuels partagés par les applications : bureau (E04), plugin Decky (E05), client des consoles à firmware alternatif (E06), puis Android (E10). Le site (E01) a ses propres jetons, dans la section [Site](#site-e01--le-voyage). Le comportement, les écrans et les textes vivent dans [EXPERIENCE.md](EXPERIENCE.md). En cas de conflit avec une maquette, ces deux contrats l'emportent.

> Rédigé sans l'utilisateur. Toute la palette et la typographie sont des propositions fonctionnelles `[HYPOTHÈSE : palette neutre, sans marque, en attendant le nom définitif (OQ-2) ; l'accent sera remplacé par la couleur de la marque]`. Les rapports de contraste ci-dessous ont été calculés (formule WCAG 2.x).
>
> Version 1.2.0 : aucun jeton n'a changé. Ce contrat reste la référence typographique ; le code s'y aligne `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Ajouts : la règle des options à venir (composants) et celle des champs de saisie de la page (typographie).
>
> Version 1.3.0 : le site reçoit son propre style, « le voyage », choisi par l'utilisateur le 2026-12-22. Les applications gardent les jetons de la 1.2.0.
>
> Version 1.4.0 : l'application de bureau prend le style du site, à la demande de l'utilisateur le 2026-12-31 (section [Application de bureau](#application-de-bureau-e04)). Les jetons de la 1.2.0 ne valent plus que pour le plugin Decky et les consoles à firmware alternatif.
>
> Version 1.5.0 : le parcours joueur, jeu, sauvegarde de l'application de bureau, demandé par l'utilisateur le 2027-01-01.

## Brand & Style

Pour les applications : un outil de confiance, pas un jeu. L'interface se fait oublier : elle dit en un coup d'œil « votre partie est là » et ne se montre vraiment que lorsqu'une décision revient au joueur (un conflit). Ton visuel calme, sombre, technique sans être austère, proche des menus de console que le joueur connaît déjà. Pas de mascotte, pas de gamification, pas d'illustrations de consoles ni de marques tierces `[HYPOTHÈSE : aucune marque Nintendo ni visuel de console, mesure du risque R-8 du brief reprise par E01]`.

Le nom n'apparaît que là où il est inévitable (titre de fenêtre, page, boutique). Partout ailleurs, l'interface parle de « vos sauvegardes », jamais du produit. Le logo reste un simple mot-symbole provisoire tant que le nom n'est pas tranché.

## Colors

Sombre par défaut sur toutes les surfaces : le mode Jeu du Steam Deck et les firmwares sont sombres, et le joueur y passe la plupart du temps. L'application de bureau suit le thème du système et dispose donc de variantes claires (`-light`). Le site a ses propres couleurs ([Site](#site-e01--le-voyage)).

| Rôle | Jeton | Usage | Interdit pour |
|---|---|---|---|
| Fond | `{colors.surface-base}` | fond des fenêtres, de la page | — |
| Fond relevé | `{colors.surface-raised}` | cartes de version, panneaux, toasts | — |
| Fond console | `{colors.surface-sunken}` | écrans des consoles portables (noir, économe sur OLED), code d'appairage | — |
| Texte | `{colors.ink-primary}` | tout texte courant | — |
| Texte secondaire | `{colors.ink-secondary}` | métadonnées (appareil, taille, durée) | actions |
| Accent | `{colors.accent}` | action principale, sélection, élément actif | états d'erreur |
| À jour | `{colors.status-ok}` | état « À jour » | décoration |
| En mouvement | `{colors.status-sync}` | « À envoyer », « À récupérer », synchro en cours | — |
| À trancher | `{colors.status-attention}` | conflit : décision attendue, rien n'est perdu | erreurs |
| Échec | `{colors.status-error}` | synchro échouée, stockage en erreur | conflits |
| Neutre | `{colors.status-neutral}` | hors ligne, non vérifiée, en attente | — |

**Règle clé : un conflit n'est jamais rouge.** Le rouge dit « perdu » ; un conflit dit « deux versions à l'abri, choisissez ». L'ambre porte l'attention sans panique.

**Contraste calculé (thème sombre)** : `ink-primary` sur `surface-base` 16,0:1 ; `ink-secondary` sur `surface-raised` 7,7:1 ; `accent` sur `surface-raised` 8,1:1 ; `status-error` sur `surface-raised` 6,7:1 ; `status-attention` sur `surface-base` 10,4:1 ; `ink-on-accent` sur `accent` 9,1:1 ; `ink-on-attention` sur `status-attention` 10,4:1 ; `ink-primary` sur `accent-dim` 11,0:1 ; `border-strong` sur `surface-raised` 3,6:1.
**Thème clair** : `ink-primary-light` sur `surface-raised-light` 18,0:1 ; `ink-secondary-light` 7,5:1 ; `accent-light` 5,7:1 ; `status-ok-light` 5,3:1 ; `status-attention-light` 5,9:1 ; `status-error-light` 6,6:1 ; blanc sur `accent-light` 5,7:1 ; `border-strong-light` sur `surface-base-light` 3,6:1.

`status-ok` et `accent` ont une luminance proche : ils se distinguent par la teinte et toujours par une icône et un mot. Aucune information ne repose sur la couleur seule.

## Typography

**Référence.** Ces jetons font foi pour toutes les applications ; ceux du site sont dans sa section. Quand le code s'en écarte, c'est le code qui s'aligne `[DÉCISION DÉLÉGUÉE 2026-12-07]`.

- **Bureau :** police du système (`{typography.ui-family}`), corps `{typography.body.fontSize}`, titres `{typography.title.fontSize}`. Les tailles suivent le facteur d'échelle du système.
- **Decky :** police et composants de Steam hérités ; aucun texte sous 16 px (`{typography.deck-body}`).
- **Consoles portables :** police embarquée couvrant le Latin étendu (é, è, ç, ñ, ¿, ¡), corps `{typography.handheld-body.fontSize}`, titres `{typography.handheld-title.fontSize}` sur une base 640 × 480 ; mise à l'échelle proportionnelle au-delà `[HYPOTHÈSE : Noto Sans en sous-ensemble, quelques centaines de Ko]`.
- **Code d'appairage :** `{typography.code}`, chasse fixe, espacement large, groupes de 4 caractères.

Pas de capitales intégrales pour les libellés (le français et l'espagnol s'allongent déjà de 20 à 30 %). Aucun texte dans une image.

## Layout & Spacing

Échelle de 4 px : `{spacing.1}` à `{spacing.8}`. Cibles cliquables d'au moins `{spacing.touch-target}` (le Steam Deck est tactile). Sur console portable, marge `{spacing.handheld-margin}`, une seule colonne, six lignes de liste visibles au plus. Les mises en page prévoient 30 % de longueur de texte en plus pour le français et l'espagnol.

## Elevation & Depth

Pas d'ombres portées pour la hiérarchie : on sépare par le ton (`surface-base` puis `surface-raised`). Les fenêtres modales assombrissent le fond. Une seule modale à la fois.

## Shapes

`{rounded.md}` pour les boutons et les champs, `{rounded.lg}` pour les cartes de version, `{rounded.full}` pour les pastilles d'état. Les consoles portables utilisent des angles droits ou `{rounded.sm}` (rendu simple, sans anticrénelage coûteux).

## Components

- **Pastille d'état** (`status-pill-*`) : icône plus mot, jamais l'un sans l'autre. Cinq variantes : À jour, En mouvement, À trancher, Échec, Neutre. Le libellé exact vient d'[EXPERIENCE.md](EXPERIENCE.md#vocabulaire-des-états).
- **Carte de version** (`version-card`) : bloc de comparaison d'une version en conflit ou dans l'historique. Bordure `{colors.border-strong}` ; sélectionnée : bordure `{colors.accent}` et fond `{colors.accent-dim}`. Aucune carte n'est mise en avant par défaut.
- **Bandeau de conflit** (`conflict-banner`) : fond `{colors.attention-dim}`, filet `{colors.status-attention}`, texte `{colors.ink-primary}`.
- **Bouton principal / secondaire** (`button-primary`, `button-secondary`) : un seul bouton principal par écran.
- **Ligne de liste** (`list-row`) : hauteur minimale `{spacing.touch-target}` ; à la manette, la ligne qui a le focus prend le fond `{colors.accent-dim}` et l'anneau `focus-ring-controller`.
- **Anneau de focus** : pointeur et clavier `focus-ring-pointer` (2 px) ; manette `focus-ring-controller` (4 px plus fond). Le focus est toujours visible, jamais masqué.
- **Maintien pour confirmer** (`hold-to-confirm`) : jauge qui se remplit en 800 ms quand le joueur maintient le bouton de validation ; sert aux choix de conflit et aux restaurations sur les surfaces manette.
- **Toast** (`toast`) : message bref, sans action bloquante.
- **Code d'appairage** (`pairing-code`) : code en `{typography.code}` sur `{colors.surface-sunken}`.
- **Écran de console** (`handheld-screen`) : fond noir, texte `{typography.handheld-body}`, barre d'aide des boutons en bas.
- **Option à venir** (par exemple Google Drive et Dropbox dans ECR-11 au MVP) : carte visible mais non sélectionnable, sans anneau de focus, nom et mention « Plus tard » en `{colors.ink-secondary}` (7,7:1). Jamais `{colors.ink-disabled}` pour un texte à lire : 3,5:1 sur `{colors.surface-raised}`, sous le seuil de 4,5:1.

## Site (E01) : « le voyage »

Direction choisie par l'utilisateur le 2026-12-22, après trois maquettes : une même partie voyage du PC au Steam Deck puis à la console, du coucher du soleil au matin. Elle s'applique à toutes les pages du Service (accueil, téléchargement, précommande, achat, compte, textes légaux), jamais aux applications, sauf celles d'Android et de bureau.

**Application Android (10.3).** `[HYPOTHÈSE 2026-12-28 : le style du site plutôt que les jetons des autres applications]` Elle reprend les couleurs, les cadres en marches, les deux polices et des dessins du site, en plus sobre : fond `{site-colors.deep}`, un seul dessin par écran, aucun mouvement. Titres et boutons en Jersey 15, dans des tailles multiples de la moitié de sa grille ; le reste en Alegreya Sans, 17 dp au moins, 19 dp pour le corps. Focus : anneau de 4 dp en `{site-colors.snow}`, toujours visible, au doigt aussi.

**Une seule audace.** Le haut de l'accueil porte l'image et le geste : choisir un appareil y fait venir le personnage, à la même heure de jeu. Le reste est calme et reprend le même monde : écran de sauvegardes, trois scènes du soir au matin, étagère, objets refusés, lever du soleil. Chaque dessin répond à la phrase qu'il accompagne ; aucun ne sert à remplir.

**Dessin.** Pixel art tiré d'un programme du dépôt (`web/landing/art/draw.py`) : palettes fixes, tramage ordonné, ni flou ni dégradé lisse. Un pixel de dessin vaut toujours un nombre entier de pixels CSS (`--p` : 3, 4, 5 ou 6 selon la largeur), un pixel de cadre ou de bouton en vaut 4 (`--u`). Les appareils sont génériques : ni nom, ni logo, ni couleurs d'une marque de console (E01-REQ-16) ; les quatre boutons de la petite console sont d'une seule teinte.

**Une couleur, un sens.**

| Jeton | Sens |
|---|---|
| `{site-colors.ember}` | une action, et le joueur (la cape du personnage) |
| `{site-colors.save}` | la sauvegarde, et elle seule |
| `{site-colors.snow}`, `{site-colors.mist}` | texte, texte secondaire |
| `{site-colors.night}`, `{site-colors.deep}` | ciel du haut de l'accueil, fond de toutes les pages |
| `{site-colors.board}`, `{site-colors.slot}`, `{site-colors.rim}` | panneaux, cartes dans un panneau, leur bord |
| `{site-colors.error}` | erreur, toujours avec un signe et une phrase ; jamais pour un conflit |

**Contraste calculé :** `snow` sur `night` 16,3:1, sur `board` 15,2:1 ; `mist` sur `deep` 10,6:1, sur `slot` 8,2:1 ; `ink` sur `ember` 5,4:1 ; `save` sur `board` 11,2:1 ; `error` sur `night` 9,3:1 ; `rim` sur `board` 3,7:1. Un test du Service refuse une couleur qui descend sous ces seuils (4,5:1 pour un texte, 3:1 pour un bord).

**Texte.** Titres, boutons et noms en police pixel, dans des tailles multiples de sa grille de 27 (jusqu'à la moitié) ; tout ce qui se lit en `{site-typography.text-family}`, jamais sous 17 px. Le titre de l'accueil prend la taille du pixel du dessin. Aucune étoile vive derrière un texte.

**Composants.** Un cadre a des coins en deux marches. Un bouton a une lèvre qu'il perd quand on appuie. Deux versions en conflit ont le même cadre, sans choix fait d'avance (INV-5) ; les deux formules aussi (E01-REQ-42).

**Mouvement.** Il répond à un geste, puis s'arrête : 1,1 s pour le trajet. Rien ne bouge seul. Sans mouvement si le système le demande.

**Technique.** Aucun script, aucun style en ligne, rien d'un tiers : images et polices viennent du Service, avec une empreinte dans leur adresse. Trois étiquettes HTML par appareil et trois boutons radio suffisent au geste, au clavier comme au toucher.

## Application de bureau (E04)

Demandée par l'utilisateur le 2026-12-31 : l'application doit ressembler au site, « plus chaleureux ». Elle en prend les couleurs, les cadres en marches, les deux polices et les dessins ; les fichiers sont ceux de `web/landing/static`, embarqués par Vite, sans copie.

- **Première audace, la mise en route.** Les quatre étapes sont un voyage dans le paysage du site : coucher du soleil, nuit, aube, matin. Le personnage marche quand l'étape change (1,1 s), puis s'arrête ; rien ne bouge sans animation demandée au système.
- **Seconde audace, « Qui joue ? ».** Les joueurs sont les voyageurs du site, debout autour du feu (`fireside.png`, `players.png`, dessinés par `web/landing/art/draw.py`). Huit capes, dans l'ordre : rouge, bleu, vert, violet, orange, rose, turquoise, gris ; jamais jaune. Le nouveau joueur est une silhouette. Le décor et les voyageurs ont le même pixel, qui diminue quand ils sont nombreux (6, 4, 3 px à 900 px de large). Le nom en braise est celui qu'Entrée choisit. Un nom tient sur trois lignes, entier au survol. Rien ne bouge au repos ; le joueur choisi fait un petit saut (320 ms), sauf si le système demande moins de mouvement.
- **Troisième audace, l'étagère.** Les jeux sont debout sur une planche (`plank.png`), chacun sous la forme de ce que sa console lit (`carts.png`), dessinés par `web/landing/art/draw.py`. Formes génériques : aucun logo, aucun nom, aucune couleur de marque, aucune jaquette.
  - **`carts.png`** : 16 cases de 56 × 50 pixels, la forme en bas à gauche de sa case, sa fenêtre transparente. Dans l'ordre : DS, 3DS, Switch, GBA, Game Boy, NES, SNES, N64, Mega Drive, disque GameCube, Wii, Wii U, PlayStation (et Saturn), UMD, carte neutre, silhouette « Un jeu manque ? ». Les tailles et les fenêtres sont dans `apps/desktop/src/model/shelf.ts` (`shapes`) ; les changer demande de changer le dessin aussi.
  - **`labels.png`** : 8 colonnes (les couleurs des capes, jamais jaune), 4 lignes (sommets, mer, sapins, tours), cases de 48 × 48, dont on montre le milieu du bas. Étiquette d'un jeu sans image : empreinte FNV-1a sur 32 bits de `système/IDENTIFIANT` (identifiant en capitales) ; colonne = empreinte modulo 8, ligne = (empreinte décalée de 8 bits à droite) modulo 4. Android fait le même calcul ; `contracts/shelf/shelf-values.tsv` donne les valeurs que les essais des deux côtés vérifient.
  - **Le nom** est écrit par l'écran, pas dans l'image : en `snow` sur la teinte sombre, ou en `ink` sur une bande de papier pour un disque, sous le moyeu. Police pixel sur le jeu choisi quand il y tient, sinon Alegreya Sans grasse ; coupé à la dernière ligne entière, entier sous la planche.
  - **Une jaquette** fait une boîte : l'image entière, lissée, dans un cadre d'un pixel de dessin, clair en haut et à gauche, avec une tranche à gauche. 45 pixels de haut au plus quand elle est debout, moins quand elle est carrée ou couchée, pour qu'aucune ne pèse plus qu'une cartouche. Un jeu à l'écran garde sa place : la boîte s'y loge. Rien n'est ajouté sur l'image.
  - **Charge** : une image est demandée à moins de 600 px de l'écran, quatre à la fois au plus, et quitte la page plus loin ; 32 Mo au plus restent en mémoire.
  - **Une icône** grandit en carrés nets jusqu'à 64 px de côté, et se réduit en douceur au-delà ; entière sur fond sombre quand la remplir en couperait plus d'un quart.
  - **Tailles** : un pixel de dessin vaut 3 px sur la planche, et 4, 5 ou 6 px pour le jeu choisi selon la hauteur de la fenêtre ; 4 et 8 px dès 1 300 × 800, 5 et 9 px dès 1 900 × 1 000. À 640 × 480, le jeu, « Jouer » et la première rangée de sauvegardes tiennent sans défiler.
  - **Mouvement** : le jeu pris grandit depuis la planche en trois pas (180 ms) et la planche glisse pour le centrer ; rien d'autre, rien au repos, rien si le système demande moins de mouvement.
- **Fenêtre principale.** En haut à gauche, le joueur ; puis les onglets ; à droite, l'état global et « Synchroniser maintenant », qui n'est plus l'action principale : la braise est à « Jouer ». Dans un jeu, « Retour » et le chemin « Léo › Ocarina of Time » prennent la place du joueur.
- **Emplacements.** Une sauvegarde : une carte d'au moins 216 px de large, en rangées sous le jeu. Le losange jaune et le cadre jaune sont la sauvegarde que le jeu ouvre, et elle seule ; celle qu'on vient de prendre a un cadre `snow`. « À jour » ne s'écrit pas : seul ce qui ne l'est pas se dit.
- **Toujours sombre.** `[HYPOTHÈSE 2026-12-31 : plus de variante claire, comme le site]`
- **Tailles.** Police pixel en 27 et 40,5 px seulement (54 px pour le code d'appairage, les numéros et « Qui joue ? », 81 px sur un grand écran) ; Alegreya Sans en 18 px, 16 px pour les textes secondaires. Un pixel de cadre vaut 3 px ; un pixel de dessin vaut 3, 4, 5 ou 6 px selon la largeur.
- **États.** Les couleurs d'état restent propres à l'application, toujours avec une icône et un mot : à jour `#8FDBA0`, en mouvement `#9FD3E0`, à trancher `{site-colors.missing}`, échec `{site-colors.error}`, neutre `{site-colors.mist}`. Le jaune `{site-colors.save}` reste celui de la sauvegarde : version choisie, version actuelle.
- **Titre qui reçoit le focus.** Un titre prend le focus pour les lecteurs d'écran, sans anneau : ce n'est pas une commande.

## Do's and Don'ts

| À faire | À éviter |
|---|---|
| Ambre pour un conflit, rouge pour un échec | Rouge pour un conflit (« perdu ») |
| Icône plus mot pour chaque état | Couleur seule, pastille muette |
| Deux cartes de version de même poids visuel | Une version « recommandée », mise en avant ou présélectionnée |
| Sombre par défaut, contraste mesuré | Gris sur gris décoratif sous 4,5:1 pour du texte |
| Police embarquée avec accents sur console | Police bitmap ASCII qui casse « é » ou « ñ » |
| Mot-symbole neutre en attendant le nom | Logo, icône ou couleur inspirés d'une marque de console |
