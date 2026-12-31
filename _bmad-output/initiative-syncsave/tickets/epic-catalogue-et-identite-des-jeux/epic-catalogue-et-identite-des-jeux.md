---
type: epic
title: "Catalogue d'adaptateurs et identité des jeux"
parent: initiative-syncsave
covers: [E03, CAP-4]
okrs: [OKR-5, OKR-6]
invariants: [INV-1, INV-2, INV-3, INV-4, INV-5, INV-6, INV-7, INV-9, INV-14, INV-16]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
after: []
refined: true
risk: high
---

# Catalogue d'adaptateurs et identité des jeux

## Description

Le catalogue signé, mis à jour à distance, et les adaptateurs de la liste de départ : famille Eden, Lichii, forks de Ryujinx, Switch 2 dès qu'un émulateur la gère, RetroArch, Dolphin, PCSX2, PPSSPP et trois portages : Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-13, liste du PRD retenue]` ([PRD, E03](../../prd-syncsave/prd-syncsave.md#e03-catalogue-dadaptateurs-et-identité-des-jeux)). Le nom des jeux Switch vient d'un catalogue embarqué indexé par TitleID ; sinon, le TitleID est montré au joueur pour qu'il confirme `[DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-7]`. E03 devient propriétaire du format d'Adaptateur v0 créé par E02 (AD-09) et l'étend aux familles de clés hors Switch. Aucune interface graphique ici : le Démon expose les données par son API locale et sa ligne de commande, les écrans viennent avec E04 à E06.

## Outcome

Sur un appareil neuf, le joueur voit ses émulateurs installés trouvés et reliés au bon jeu, sans chemin saisi, pour au moins 85 % des émulateurs du catalogue (OKR-6).

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-6 | émulateurs du catalogue trouvés sans chemin saisi | — | 85 % | 95 % | 99 % | enregistrement par le Démon (détection seule ou liaison à la main, avec la version du catalogue) ; rapports anonymes consentis, chaque mois (INV-19) | S1 (mesure), S2, S5, S6, S4 (couverture) |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone mesurée par le client | E04 mesure ; E03 y contribue par la détection sans chemin saisi (aucune mesure propre) |

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-1 — Sauvegardes seulement** (hérité).
- **INV-2 — Aucun contenu protégé** (hérité).
- **INV-3 — Jamais d'écrasement non envoyé** (hérité).
- **INV-4 — Conflit, deux versions** (hérité).
- **INV-5 — Choix du joueur** (hérité).
- **INV-6 — Jamais l'horloge** (hérité).
- **INV-7 — Copie avant écriture** (hérité).
- **INV-9 — Échec visible** (hérité).
- **INV-14 — Aucun chemin à saisir** (hérité).
- **INV-16 — Aucune horloge d'appareil** (hérité).

## Requirements

### Catalogue signé et mis à jour à distance (S1)

- **E03-REQ-01 — Clé de signature :** WHEN le fondateur lance `catalog-tool keygen`, l'outil doit écrire une clé privée Ed25519 au chemin choisi et afficher la clé publique.
- **E03-REQ-02 — Clé hors du dépôt :** IF le chemin de la clé privée est dans le dépôt Git, THEN `catalog-tool keygen` doit refuser de l'écrire.
- **E03-REQ-03 — Signature :** WHEN le fondateur lance `catalog-tool sign` avec sa clé privée, l'outil doit produire un catalogue signé en Ed25519.
- **E03-REQ-04 — Contrôle avant publication :** WHEN le fondateur lance `catalog-tool verify`, l'outil doit valider le catalogue contre son schéma et contre une clé publique de confiance.
- **E03-REQ-05 — Publication :** WHEN le fondateur publie un catalogue signé, le Service doit le garder et le servir aux Appareils, sans jamais détenir la clé privée.
- **E03-REQ-06 — Publication refusée :** IF la signature d'un catalogue publié est invalide, THEN le Service doit refuser la publication.
- **E03-REQ-07 — Récupération :** WHEN le Démon démarre, puis toutes les 24 heures en horloge monotone, il doit demander au Service le catalogue publié.
- **E03-REQ-08 — Signature vérifiée :** Le Démon doit vérifier la signature Ed25519 d'un catalogue reçu avant d'en lire le contenu.
- **E03-REQ-09 — Signature fausse :** IF la signature d'un catalogue reçu est invalide, THEN le Démon doit le refuser et garder son catalogue courant.
- **E03-REQ-10 — Version minimale :** IF un catalogue reçu exige une version du Démon plus récente, THEN le Démon doit le refuser et garder son catalogue courant.
- **E03-REQ-11 — Format inconnu :** IF un catalogue reçu porte une version de format que le Démon ne lit pas, THEN le Démon doit le refuser.
- **E03-REQ-12 — Jamais de retour en arrière :** IF un catalogue reçu porte une version inférieure ou égale au catalogue courant, THEN le Démon doit l'ignorer.
- **E03-REQ-13 — Application sans nouvelle version :** WHEN le Démon accepte un catalogue, il doit relancer la détection avec ce catalogue, sans redémarrer.
- **E03-REQ-14 — Catalogue gardé :** WHEN le Démon accepte un catalogue, il doit le garder dans son état local pour les démarrages hors réseau.
- **E03-REQ-15 — Catalogue en usage :** Le Démon doit utiliser le catalogue valide de plus haute version entre le catalogue embarqué et le catalogue gardé.
- **E03-REQ-16 — Version exposée :** Le Démon doit exposer par son API locale la version du catalogue en usage.
- **E03-REQ-17 — Nouvel émulateur signalé :** WHEN un catalogue accepté fait trouver un émulateur absent jusque-là, le Démon doit le signaler par son API locale.
- **E03-REQ-18 (OKR-6) — Mesure par catalogue :** WHEN la détection finit, le Démon doit enregistrer la version du catalogue avec chaque émulateur trouvé seul ou lié à la main.

### Forks de Ryujinx et index imkvdb (S2)

- **E03-REQ-19 — Forks trouvés :** WHEN le Démon démarre, il doit trouver chaque fork de Ryujinx du catalogue installé à son emplacement par défaut, sans chemin saisi.
- **E03-REQ-20 — Lecture de l'index :** Le Démon doit retrouver le dossier de sauvegarde d'un jeu d'un fork de Ryujinx par son TitleID et le profil local, en lisant l'index imkvdb.
- **E03-REQ-21 — Index jamais écrit :** Le Démon ne doit jamais créer, modifier ni supprimer une entrée de l'index imkvdb.
- **E03-REQ-22 — SaveDataId présent :** WHEN le Démon écrit une Version reçue dans un fork de Ryujinx, il doit l'écrire dans le SaveDataId déjà présent du jeu et du profil.
- **E03-REQ-23 — Jeu jamais lancé :** IF un jeu du compte n'a aucune entrée imkvdb sur l'Appareil, THEN le Démon doit demander au joueur de lancer ce jeu une fois.
- **E03-REQ-24 — Première liaison :** WHEN le jeu lancé une fois a créé sa sauvegarde, le Démon doit traiter sa Liaison comme une première liaison (INV-17, AD-07).
- **E03-REQ-25 — Index illisible :** IF l'index imkvdb est illisible ou d'un format inconnu, THEN le Démon doit passer les Sauvegardes de cet émulateur à l'état « Échec », sans y écrire.
- **E03-REQ-26 — Même jeu, Eden et fork :** WHEN Eden et un fork de Ryujinx gardent le même TitleID, le Démon doit relier leurs Liaisons à la même Sauvegarde.
- **E03-REQ-27 — Seconde disposition d'Eden :** Le Démon doit choisir la disposition d'Eden par l'existence de ses dossiers, sans jamais en créer.

### Identité des jeux et jeux à confirmer (S3)

- **E03-REQ-28 — Trois niveaux :** Le Démon doit identifier un Jeu par son identifiant interne, sinon par l'empreinte normalisée de sa ROM, sinon par une liaison confirmée.
- **E03-REQ-29 — Nom par TitleID :** WHEN le Démon trouve une Sauvegarde Switch dont le TitleID figure au catalogue de noms, il doit exposer le nom du Jeu.
- **E03-REQ-29b — Nom lu sur l'appareil (2026-12-31) :** WHERE ni le joueur ni le catalogue ne nomme un Jeu, le Démon doit prendre le nom que l'émulateur en garde : liste des jeux de Lichii, journal d'Eden et de ses forks, commentaire d'un fichier GCI, nom du fichier d'une ROM. Ce nom ne prouve aucune identité (E03-REQ-32) et n'est jamais envoyé.
- **E03-REQ-29c — Jeu jamais lancé ici (2026-12-31) :** WHERE un jeu reconnu à l'empreinte de sa ROM est sur l'Appareil sans sauvegarde, et que le compte en a une, le Démon doit l'écrire là où l'émulateur la cherchera, dès la première synchro. Construit pour melonDS. Une sauvegarde supprimée sur l'Appareil ne revient pas (INV-3 inchangé : rien n'est remplacé).
- **E03-REQ-30 — TitleID inconnu :** IF le TitleID d'une Sauvegarde Switch est absent du catalogue de noms, THEN le Démon doit exposer le TitleID et marquer le Jeu « à confirmer ».
- **E03-REQ-31 — Noms à distance :** Le Démon doit lire le catalogue de noms dans le catalogue signé en usage.
- **E03-REQ-32 — Identité proposée retenue :** IF l'identité d'un Jeu reste seulement proposée, THEN le Démon ne doit pas envoyer sa Sauvegarde avant la confirmation du joueur.
- **E03-REQ-33 — Confirmation :** WHEN le joueur confirme, choisit ou nomme le Jeu d'une Sauvegarde à confirmer, le Démon doit envoyer cette liaison confirmée au Service.
- **E03-REQ-34 — Liaisons gardées :** Le Service doit garder les liaisons confirmées de chaque Joueur, filtrées sur le Joueur du jeton d'Appareil.
- **E03-REQ-35 — Liaison partagée :** WHEN un autre Appareil du Joueur trouve une Sauvegarde déjà confirmée, son Démon doit appliquer la liaison confirmée sans redemander.
- **E03-REQ-36 — Ignorer :** WHEN le joueur ignore une Sauvegarde à confirmer, le Démon doit l'exclure de la synchro sur cet Appareil.

### RetroArch et empreinte des ROM (S5)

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

### Dolphin, PCSX2 et PPSSPP (S6)

- **E03-REQ-48 — Émulateurs à disque trouvés :** WHEN le Démon démarre, il doit trouver Dolphin, PCSX2 et PPSSPP installés à leur emplacement par défaut, sans chemin saisi.
- **E03-REQ-49 — Identité par serial :** Le Démon doit identifier le Jeu d'une sauvegarde de système à disque par l'identifiant de jeu lu dans son chemin.
- **E03-REQ-50 — Conteneur multi-jeux :** Le Démon doit synchroniser une carte mémoire partagée par plusieurs jeux comme une seule Sauvegarde.
- **E03-REQ-51 — Save states exclus :** IF un fichier de Dolphin, de PCSX2 ou de PPSSPP est un save state, THEN le Démon doit l'exclure de toute Version.
- **E03-REQ-52 — Système exclu :** IF un dossier est un dossier de BIOS, de NAND système ou de clés de ces émulateurs, THEN le Démon doit l'exclure de toute Version.

### Portages et appareil neuf (S4)

- **E03-REQ-53 — Portages trouvés :** WHEN le Démon démarre, il doit trouver Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp installés à leur emplacement par défaut.
- **E03-REQ-54 — Jeu fixe :** Le Démon doit relier chaque sauvegarde d'un portage au Jeu que ce portage représente, sans ROM ni identifiant lu.
- **E03-REQ-55 — Assets de ROM exclus :** IF un fichier d'un portage est une archive d'assets extraite de la ROM, THEN le Démon doit l'exclure de toute Version.
- **E03-REQ-56 — Appareil neuf :** WHEN le Démon démarre sur un appareil neuf, il doit trouver chaque émulateur installé de la liste de départ, sans chemin saisi.
- **E03-REQ-57 — Emplacements par système :** Chaque Adaptateur de la liste de départ doit déclarer ses emplacements par défaut sous Windows et sous Linux, Flatpak et EmuDeck compris.

### Nintendo DS (S7, S8)

- **E03-REQ-58 — melonDS trouvé :** WHEN le Démon démarre, il doit trouver melonDS par ses réglages à un emplacement connu, sans chemin saisi.
- **E03-REQ-59 — Dossier des réglages :** Le Démon doit lire les sauvegardes de melonDS dans le dossier choisi dans ses réglages, sinon à côté de chaque ROM.
- **E03-REQ-60 — Empreinte d'une ROM DS :** Le Démon doit identifier un jeu DS par l'empreinte rcheevos de sa ROM, égale pour une ROM entière, réduite ou rangée dans une archive `.zip`.
- **E03-REQ-61 — Rien d'autre que la sauvegarde :** IF un fichier `.sav` est à côté des ROM sans ROM DS du même nom, THEN le Démon doit le laisser de côté.
- **E03-REQ-62 — Cœurs DS de RetroArch :** Le Démon doit relier les `.srm` du cœur melonDS DS et les `.sav` du cœur melonDS au même Jeu que melonDS.
- **E03-REQ-63 — Octets inchangés :** WHEN une partie passe d'un de ces émulateurs à un autre, le Démon doit écrire les mêmes octets sous le nom local du fichier.
- **E03-REQ-64 — Fichier inutilisable retenu :** IF un fichier de sauvegarde est vide, ou compressé par RetroArch alors qu'un autre émulateur lit ce jeu, THEN le Démon ne doit pas l'envoyer.
- **E03-REQ-65 — Import demandé :** WHEN le joueur importe un `.dsv` pour un jeu DS, le Démon doit créer une nouvelle version de ce jeu avec la mémoire brute du fichier.
- **E03-REQ-66 — Pied contrôlé :** IF la marque, la version ou la taille du pied ne correspondent pas au fichier, THEN le Démon doit refuser l'import et le dire.
- **E03-REQ-67 — Taille connue :** IF la taille de la mémoire brute n'est pas une de celles de melonDS, THEN le Démon doit refuser l'import et le dire.
- **E03-REQ-68 — Original intact :** Le Démon ne doit jamais modifier ni supprimer le `.dsv` importé.

## Story Coverage Matrix

Ordre de construction : S1, S2, S3, S5, S6, S4 (une seule voie de code : catalogue, Cœur, Démon). L'identifiant 4 reste la story qui clôt la liste de départ, attendue par E04, E05, E06 et E10.

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **S1** (3.1) | Le catalogue signé arrive sur un Démon installé sans nouvelle version | E03-REQ-01 à E03-REQ-18 | INV-2, INV-14, INV-16 | OKR-6 (mesure) |
| **S2** (3.2) | Les sauvegardes des forks de Ryujinx suivent le joueur malgré l'index imkvdb | E03-REQ-19 à E03-REQ-27 | INV-3, INV-9, INV-14 | OKR-6 |
| **S3** (3.3) | Chaque sauvegarde est reliée au bon jeu, ou présentée à confirmer | E03-REQ-28 à E03-REQ-36 | INV-1, INV-6 | OKR-6 |
| **S5** (3.5) | Les sauvegardes RetroArch sont trouvées et reliées au bon jeu par leur ROM | E03-REQ-37 à E03-REQ-47 | INV-1, INV-2, INV-3, INV-6, INV-14 | OKR-6 |
| **S6** (3.6) | Les sauvegardes de Dolphin, PCSX2 et PPSSPP sont trouvées seules | E03-REQ-48 à E03-REQ-52 | INV-1, INV-2, INV-14 | OKR-6 |
| **S4** (3.4) | Les portages sont trouvés et toute la liste de départ l'est sur un appareil neuf | E03-REQ-53 à E03-REQ-57 | INV-1, INV-2, INV-14 | OKR-5, OKR-6 |
| **S7** (3.7) | Une partie DS passe de melonDS à RetroArch et retour | E03-REQ-58 à E03-REQ-64 | INV-1, INV-2, INV-3, INV-4, INV-6, INV-9, INV-14 | OKR-6 |
| **S8** (3.8) | Une partie de DeSmuME ou de DraStic reprend dans melonDS | E03-REQ-65 à E03-REQ-68 | INV-1, INV-3, INV-5, INV-6, INV-7 | OKR-6 |

## Done when

- Sur un appareil neuf, chaque émulateur installé de la liste de départ est trouvé et relié au bon jeu sans chemin saisi (INV-14) : dans l'intégration continue, par un appareil simulé sous Windows et sous Linux qui porte toute la liste à ses emplacements par défaut (S4).
- Un catalogue signé atteint un Démon déjà installé sans nouvelle version de l'application (AD-09) : dans l'intégration continue avec une paire de clés de test générée par le test ; puis à la main, une fois, par le fondateur avec sa clé réelle (S1).
- Un catalogue à la signature invalide est refusé par le Démon et par le Service.
- Aucune Version ne contient une ROM, un BIOS, une clé, un firmware, un save state ou une archive d'assets de portage (INV-1, INV-2) : une fixture de chaque émulateur de la liste les place à côté des sauvegardes.
- Gestes humains, hors construction : le fondateur génère sa paire de clés (`catalog-tool keygen`), ajoute la clé publique au dépôt, signe et publie le premier catalogue réel (AD-09).

## Boundaries

- Non-goal : conversion entre formats ou entre émulateurs (AD-10) ; profils Switch multiples par Appareil.
- Non-goal : écran de liaison manuelle, toast « Nouveau : {émulateur} », écran des réglages (E04 à E06 les portent ; E03 fournit les données et la logique de jeu à confirmer par l'API locale et la ligne de commande).
- Non-goal : Switch 2 tant qu'aucun émulateur ne la gère ; même famille `switch-save-fs` si la disposition est la même `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-19]`.
- Non-goal : création d'une entrée imkvdb `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-18]`.
- Non-goal : extraction d'une sauvegarde par jeu depuis une carte mémoire partagée ; la carte entière est une Sauvegarde.
- Non-goal : macOS, Android (E10) ; le Démon tourne sous Linux à partir de E04, mais les emplacements Linux du catalogue sont livrés et testés ici avec un système simulé.
- Touch point : Cœur, moteur de synchro, Démon et API `/v1` — consommés et étendus ; owner : epic-synchro-switch-sur-pc (stories 2.1 à 2.3).
- Touch point : contrat `contracts/catalog/adapter.schema.json` — E03 en devient propriétaire (AD-09).
- Touch point : écrans ECR-13, ECR-16, ECR-25, ECR-46 — consomment les données de E03 ; owner : E04, E05, E06.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E03 (notes « Saved for this epic ») ; section Invariants
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07, AD-08, AD-09, AD-10, AD-11, AD-16 ; Réponses aux questions techniques du PRD, OQ-18 et OQ-19 ; Monorepo ; Index des contrats)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-11--émulateur-hors-emplacement-par-défaut-jeu-à-confirmer
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-13, ECR-16, ECR-25)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-globaux (« Catalogue mis à jour »)
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Technique et Ce qui reste à l'utilisateur

## Notes

- Open question: OQ-13 — liste de départ hors Switch (émulateurs et portages) à confirmer par l'utilisateur à l'ouverture de E03 ; OQ-9 — largeur du catalogue peut-être réduite d'abord. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-13, la liste du PRD (RetroArch, Dolphin, PCSX2, PPSSPP, Ship of Harkinian, 2 Ship 2 Harkinian, Zelda64Recomp) ; OQ-9 réduit le stockage du joueur (WebDAV seul) et E06 (un seul firmware), pas la largeur du catalogue.
- Open question: OQ-18 — création d'entrées imkvdb pour les forks de Ryujinx ; spike prévu par l'architecture. OQ-19 — Switch 2 : quel émulateur, quelle disposition. (E03) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-18, au MVP le Démon n'écrit que dans un SaveDataId déjà présent et ne crée jamais d'entrée imkvdb ; un jeu sans sauvegarde sur l'Appareil se lance une fois, puis la première liaison ouvre un Conflit (AD-07) ; le spike lit d'abord l'écriture d'Eden et de Lichii. OQ-19, aucun travail avant qu'un émulateur gère la Switch 2 ; même famille `switch-save-fs` si la disposition est la même.
- Open question: Recommandation : John (`bmad-agent-pm`, `prd-epic`) dans un chat neuf si la liste OQ-13 change le périmètre ; Winston (`arch-epic`) pour le schéma `contracts/catalog/adapter.schema.json`. → Mis à jour le 2026-12-07 : la liste OQ-13 ne change pas le périmètre, `prd-epic` n'est plus nécessaire ; `arch-epic` reste recommandé pour le schéma. → Mis à jour le 2026-12-08 : `arch-epic` reste recommandé mais ne bloque pas ; chaque story étend le schéma pour sa famille de clés et sa stratégie, avec revue, comme E02 l'a fait pour la v0.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0 et arch-spine v1.2.0 : trois portages nommés, catalogue de noms par TitleID (UXQ-7), OQ-13, OQ-18 et OQ-19 résolues.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Porte d'epic levée : `after: [epic-synchro-switch-sur-pc]` devient `after: []`. La seule story restante de E02, la 2.4 (déploiement sur roketlab), attend le domaine (OQ-4), que seul l'utilisateur peut choisir ; E03 n'a besoin que du format d'Adaptateur v0 et du moteur, construits par les stories 2.1 à 2.3. Les dépendances passent au niveau des stories (3.1 après 2.1, 3.2 après 2.3, 3.3 après 2.3).
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Pas de `prd-epic` pour E03 : le PRD (notes « Saved for this epic »), l'architecture (AD-08 à AD-11, OQ-18, OQ-19) et l'UX (PARC-11, ECR-13, ECR-16, ECR-25) fixent le fonctionnement et les cas d'échec ; l'utilisateur a demandé une V1 prête sans lui.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupage en six stories, une seule voie de code. L'ancienne 3.4 (tous les émulateurs hors Switch) était trop large : RetroArch et l'empreinte des ROM passent dans la nouvelle 3.5, Dolphin, PCSX2 et PPSSPP dans la nouvelle 3.6 ; la 3.4 garde les trois portages et la recette sur appareil neuf de toute la liste, et se construit en dernier. Ainsi les dépendances de E04, E05, E06 et E10 sur « 3.4 » restent justes sans toucher ces epics. L'empreinte des ROM quitte la 3.3, qui garde le modèle à trois niveaux, les noms Switch et la confirmation ; la 3.5 y branche le second niveau.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Construction sans l'utilisateur : la 3.1 se construit et se teste avec une paire de clés générée dans les tests ; la génération de la clé réelle, l'ajout de sa clé publique au dépôt et la première publication restent des gestes du fondateur, hors construction (Done when). Tant que le dépôt n'a aucune clé publique de production, le Démon refuse tout catalogue distant et garde le catalogue embarqué, ce qui est sûr.
- Decision: 2026-12-28 — Nintendo DS ajoutée à la demande de l'utilisateur, qui joue avec melonDS sur une Retroid Pocket : la 3.7 pose melonDS et les cœurs DS de RetroArch sur PC, la 3.8 cadre l'import d'un `.dsv` sans le construire, la 10.4 reprend l'adaptateur sur Android.
- Assumption: [HYPOTHÈSE : le Démon interroge le Service au démarrage puis toutes les 24 heures, en horloge monotone (E03-REQ-07)] — rythme proposé, à confirmer par l'utilisateur.
- Assumption: [HYPOTHÈSE : le Service vérifie la signature à la publication avec les mêmes clés publiques que le Démon, et sert le catalogue sous `/v1` aux Appareils enrôlés ; la publication passe par une commande d'administration du Service, comme l'enrôlement provisoire (E02-REQ-18)].
- Assumption: [HYPOTHÈSE : un catalogue qui exige un Démon plus récent est refusé en entier ; le Démon ne lit pas seulement les Adaptateurs qu'il comprend (E03-REQ-10)]. Conséquence acceptée : un Démon ancien garde son catalogue courant jusqu'à sa mise à jour (AD-24).
- Assumption: [HYPOTHÈSE : une Sauvegarde Switch dont seul le nom manque se synchronise, puisque son TitleID est son identité ; seule une identité proposée (empreinte absente, nom ambigu, cœur inconnu) retient l'envoi (E03-REQ-32)].
- Assumption: [HYPOTHÈSE : une carte mémoire partagée (PCSX2, carte GameCube de Dolphin) est une seule Sauvegarde nommée par la carte ; aucune extraction par jeu (E03-REQ-50)].
- Assumption: [HYPOTHÈSE : E03 déclare les emplacements Windows et Linux, Flatpak et EmuDeck compris, et les teste avec un système simulé ; macOS reste hors périmètre (E03-REQ-57)].
- Parked: OKR-5 (installation → première synchro) n'a pas de mesure propre dans E03 ; elle est mesurée par E04, qui pose l'installation. E03 y contribue par la détection sans chemin saisi.
