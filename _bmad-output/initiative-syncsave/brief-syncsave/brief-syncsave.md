---
title: "SyncSave — brief produit"
template: brief
label: "Product Brief"
version: 1.4.0
status: draft
created: 2026-12-06
updated: 2026-12-06
sources:
  - _bmad-output/initiative-syncsave/idee-source.md
  - _bmad-output/initiative-syncsave/research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md
---

# SyncSave — brief produit

Ce brief a été rédigé sans l'utilisateur, à partir de deux sources : [ses propres mots](../idee-source.md) et [la recherche concurrentielle](../research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md), citée par section (D1 à D6, Enseignements croisés, Recommandations). Pendant la rédaction, l'utilisateur a validé les recommandations de la recherche et tranché quatre points :
- le MVP vise le PC, le Steam Deck et les consoles portables à firmware alternatif, et Android vient juste après ;
- les save states sont hors du MVP ;
- en cas de conflit, SyncSave garde les deux versions ;
- la partie hébergée tourne sur son propre serveur, pas sur un cloud tiers.

Ce que l'utilisateur a fixé n'est pas marqué. Les autres choix sont des hypothèses, signalées par (H-n) et listées en fin de document. « SyncSave » est un nom de travail (voir la question du nom, Q-3).

## Résumé exécutif

SyncSave est un petit outil payant qui fait pour les jeux émulés et les portages recompilés ce que Steam Cloud fait pour les jeux Steam : on lance Zelda Wind Waker sur son Steam Deck, et la partie commencée la veille sur le PC fixe est là. Il ne transfère que les sauvegardes, jamais les jeux. Le MVP vise le joueur qui émule sur un PC, un Steam Deck et une console portable à firmware alternatif (muOS, KNULLI, ROCKNIX…) ; Android vient juste après. Aujourd'hui, ce joueur règle lui-même Syncthing, WebDAV ou Dropbox, ou se contente d'une synchro intégrée limitée à un émulateur ou à un abonnement.

La place est en partie prise. Des outils gratuits se multiplient (RetroArch Cloud Sync, Ludonimbus, SaveState, Syncthing), et trois offres payantes existent : 1Retro et Hoard par abonnement, EmuDeck CloudSync via Patreon. Aucune ne réunit, sur le PC, le Steam Deck et les consoles à firmware alternatif, RetroArch, les émulateurs autonomes et les portages, des conflits qui gardent les deux versions et une installation sans chemin à saisir (recherche, D1 et D2). SyncSave vise cette place avec une promesse : « SyncSave ne perd jamais une progression : il ne remplace jamais une sauvegarde non envoyée et garde chaque version remplacée. » Son avance tient à l'ingénierie, pas à un fossé : la fenêtre est courte.

Le modèle suit la recherche : une licence en achat unique de 5 à 15 €, avec synchro via le stockage du joueur, et une option hébergée à l'année sur le serveur de l'utilisateur, sans abonnement mensuel. Le marché est une niche, à l'échelle d'un développeur seul : quelques milliers à quelques dizaines de milliers de clients payants plausibles, selon une estimation de la recherche à confiance basse. D'où une porte avant de construire : une page d'atterrissage doit prouver que des joueurs paient, puis un prototype doit prouver que la synchro tient entre un PC ou un Steam Deck et une console à firmware alternatif. Le MVP couvre ces appareils, une courte liste d'émulateurs et de portages, et les sauvegardes en jeu seulement.

## Problème

Un joueur qui émule sur plusieurs appareils ne peut pas reprendre sa partie ailleurs aussi simplement qu'avec Steam Cloud. Chaque émulateur et chaque portage range ses sauvegardes dans son propre dossier, qui change d'un système à l'autre, et rien ne les fait suivre d'un appareil à l'autre.

Aujourd'hui, il a deux options (recherche, D1 à D3) :
- **Un outil générique**, comme Syncthing, Dropbox, WebDAV ou rclone. Ça marche, au prix d'un travail visible : un partage par dossier d'émulateur, des fichiers d'exclusion écrits à la main, des chemins identiques partout, des appareils allumés en même temps, parfois le root sur Android. C'est le motif le plus répandu, et le seul vérifié dans trois communautés indépendantes.
- **Une synchro intégrée**, limitée à un émulateur, à une distribution ou à un abonnement. Le tableau de la section suivante compare ces offres.

La douleur la plus répandue est le réglage ; la plus vive, au cas par cas, est la progression perdue. Les plaintes d'écrasement décrivent une horloge fausse sur les consoles portables, une synchro qui arrive après le lancement, un envoi sans téléchargement préalable, ou un émulateur suspendu qui réécrit une vieille sauvegarde. Un joueur résume : « j'ai une sauvegarde de retard, ou 4 heures de décalage ». Ces plaintes sont fortes mais peu nombreuses, et viennent toutes de trackers GitHub (recherche, D3). Quand la synchro casse sans prévenir, le joueur perd confiance. La sûreté reste la promesse centrale, comme l'utilisateur l'a validé, mais son poids auprès des joueurs reste à mesurer : la page d'atterrissage testera deux messages, la continuité sans réglage et la progression jamais perdue (H-1).

Le coût du statu quo : du temps de réglage pour chaque émulateur et chaque appareil, des progressions perdues de temps en temps, et des parties qu'on ne reprend pas sur l'appareil qu'on a sous la main.

## Solution

SyncSave est une petite application à installer sur chaque appareil du joueur : une application de bureau pour Windows et Linux, dont SteamOS sur le Steam Deck, et un client léger pour les consoles portables à firmware alternatif. L'application Android suit juste après le MVP (H-2). SyncSave reconnaît seul les émulateurs et les portages installés, grâce à un catalogue de chemins de sauvegarde mis à jour à distance, sans nouvelle version de l'application. Il récupère la dernière sauvegarde avant le lancement d'un jeu et envoie la nouvelle à la fermeture (H-3). Le joueur ne saisit aucun chemin : il connecte un compte de stockage une fois par appareil, ou rien du tout avec l'option hébergée.

L'expérience visée est celle que l'utilisateur a fixée : on ouvre le jeu sur un appareil et on reprend là où on s'était arrêté sur un autre, comme avec Steam Cloud.

**La promesse :** « SyncSave ne perd jamais une progression : il ne remplace jamais une sauvegarde non envoyée et garde chaque version remplacée. » Trois règles la portent :
- **Garder les deux versions en cas de conflit.** Si deux appareils ont divergé, SyncSave garde les deux et demande laquelle reprendre, sans se fier à l'horloge des appareils. L'utilisateur a validé cette règle.
- **Toujours pouvoir revenir en arrière.** Un historique garde les versions précédentes de chaque sauvegarde (H-4).
- **Dire où on en est.** Avant de jouer, le joueur voit que sa sauvegarde est à jour ; une synchro ratée se signale au lieu de se taire (H-4).

**Le stockage**, validé par l'utilisateur : par défaut, celui du joueur (Google Drive, Dropbox ou WebDAV, dont Nextcloud). En option, payante à l'année en plus de la licence, le serveur de l'utilisateur remplace ce stockage pour qui ne veut rien brancher ; aucun cloud tiers n'intervient. Cette option ouvre dès le MVP si la page d'atterrissage montre une demande (H-5). Les moyens techniques restent à confirmer par le PRD, notamment les accroches au lancement et la connexion d'un compte sur une console sans navigateur (questions QT-2, QT-7 et QT-8).

## Ce qui le distingue

| Outil | Appareils | Couverture | Conflits | Réglage | Prix |
|---|---|---|---|---|---|
| RetroArch Cloud Sync | tous, via WebDAV ; Apple via iCloud | RetroArch seul | fichier gelé, résolution à la main | serveur WebDAV, dossiers identiques | gratuit |
| EmuDeck CloudSync | Steam Deck, Linux, Windows ; Android en cours | émulateurs d'EmuDeck | alerte, pas d'historique décrit ; risque d'écrasement signalé en septembre 2026 | intégré à EmuDeck | Patreon, 3 € par mois |
| 1Retro | bureau, Android (APK), firmwares Linux (muOS, NextUI, OnionOS) | centré sur RetroArch ; pas DraStic sur muOS | non décrit ; une save state chargée seule peut l'emporter | simple, selon l'éditeur | 2 à 10 $ par mois ; 149 $ à vie |
| Hoard | Windows, macOS, Linux, SteamOS ; pas d'Android trouvé | une vingtaine d'émulateurs, jeux PC | le plus récent gagne, copie locale, historique | automatique | gratuit jusqu'à 2 Go ; Pro à 1,99 € par mois |
| Ludonimbus | Windows, Linux, Steam Deck, Switch ; ni macOS, ni Android cité | émulateurs et plus de 140 portages (non vérifié) | garde les deux versions, sans horloge | autour d'un lancement Steam | gratuit |
| SaveState | Windows, Linux, Android | 31 émulateurs, aucun portage cité | non décrit | sauvegarde manuelle en un clic | gratuit |
| Syncthing | presque tous ; intégré à plusieurs firmwares (muOS, KNULLI, ROCKNIX…) | tout, dossier par dossier | non décrit | chemins identiques, appareils allumés ensemble | gratuit |
| **SyncSave (visé)** | **PC, Steam Deck, consoles à firmware alternatif ; Android juste après** | **RetroArch partout ; émulateurs autonomes et portages sur PC et Steam Deck** | **garde les deux versions ; ne remplace jamais une sauvegarde non envoyée** | **aucun chemin à saisir** | **licence unique de 5 à 15 €** |

Source : recherche, D1, D2 et D5. RomM et ses clients (Argosy sur Android, Grout sur 17 firmwares Linux) synchronisent aussi, mais exigent un serveur RomM auto-hébergé.

**La place à prendre.** Sur les trois familles d'appareils du MVP, chaque concurrent couvre une ou deux colonnes, mais aucun ne les réunit. Hoard et Ludonimbus ne citent pas les consoles à firmware alternatif. 1Retro y va, mais reste centré sur RetroArch et se paie par abonnement. Syncthing y est intégré, mais demande des réglages. SaveState reste manuel et sans portages.

**Positionnement.** Pour le joueur qui émule sur un PC, un Steam Deck et une console portable, SyncSave est la synchro de sauvegardes qui marche sans chemin à saisir, de RetroArch aux émulateurs autonomes et aux portages, et qui ne perd jamais une progression. Contrairement à 1Retro et à Hoard, elle s'achète une fois, pour 5 à 15 €, sans abonnement ni « à vie » à 149 $.

**Un avantage réel mais fragile.** Il tient à l'ingénierie (conflits sans horloge, accroches au lancement, catalogue de chemins) et à la couverture, pas à un fossé : un outil gratuit peut le rattraper. Ludonimbus, créé fin novembre 2026, revendique déjà les portages et des conflits sans horloge (recherche, Preuves contraires). Il faut avancer vite et suivre les concurrents chaque mois. Les fiches de combat par concurrent sont dans la recherche (Recommandation 7).

**Les mots des joueurs.** Ils disent « cross-save » ou « la même sauvegarde sur plusieurs appareils » ; l'expression « comme Steam Cloud » n'apparaît pas chez eux (recherche, D3). Steam Cloud sert de boussole au produit, pas forcément de slogan (H-1).

## Pour qui

**Cible du MVP : le joueur multi-appareils qui émule**, sur les appareils que l'utilisateur a retenus. Il a un PC, fixe ou portable, ou un Steam Deck, et une console portable à firmware alternatif, par exemple une Miyoo ou une Anbernic sous muOS, KNULLI ou ROCKNIX. Sur sa console, il joue souvent avec RetroArch ; sur son PC, avec des émulateurs autonomes comme Dolphin ou PCSX2, parfois avec un portage comme Ship of Harkinian. Il a déjà essayé Syncthing ou la synchro de RetroArch, et trouve le réglage pénible. Il veut commencer une partie de Pokémon le soir sur son PC fixe et la reprendre le lendemain dans le train sur sa console, sans y penser. Pour lui, la réussite, c'est d'installer SyncSave sur ses deux appareils, de se connecter, et de voir sa sauvegarde passer de l'un à l'autre sans ouvrir un seul dossier.

Pourquoi lui d'abord : c'est le scénario de l'utilisateur (PC, Steam Deck, « une plus petite console »), et c'est là que les concurrents laissent un trou. Sur les consoles à firmware alternatif, le choix se limite à Syncthing, gratuit mais technique, et à 1Retro, simple mais par abonnement et centré sur RetroArch (recherche, D2).

**Juste après le MVP : le joueur sur console portable Android** (Retroid, AYN, Anbernic sous Android), comme l'utilisateur l'a décidé. Sur Android, seuls EmuDeck, réservé aux soutiens Patreon, et Argosy, qui exige un serveur RomM, synchronisent des émulateurs autonomes au-delà de RetroArch. La limite de 6 heures d'Android 15 en fait le point technique le plus dur (recherche, D2).

**Servis dès le MVP, sans être ciblés en priorité :**
- le joueur PC et Steam Deck sans console portable, déjà servi en partie par Hoard, Ludonimbus et EmuDeck ;
- le joueur de portages recompilés : Ship of Harkinian cumule 2,65 millions de téléchargements et Zelda64Recomp 421 000 ; un lanceur de portages a répondu à une demande de synchro par un guide Syncthing (recherche, D1).

**Pas pour :** les joueurs iOS, hors cible selon la recherche (D2), les joueurs sur un seul appareil, et les jeux PC classiques, que Steam Cloud, Ludusavi et Hoard couvrent (H-6).

**Taille.** Le marché est une niche, et le segment du MVP n'est pas dimensionné. La recherche estime le cœur atteignable à quelques centaines de milliers de joueurs, et la base payante plausible à quelques milliers ou dizaines de milliers. Ce sont des hypothèses à confiance basse, tirées surtout du flux d'EmuDeck (environ 130 000 téléchargements par mois), donc des joueurs Linux et Steam Deck. Les consoles portables Linux et Android, comme les joueurs de portages, ne sont pas dimensionnées (recherche, D4) : la page d'atterrissage doit les mesurer (critère d'intérêt, CS-1).

## Modèle économique et prix

L'utilisateur a fixé le cadre, payant mais pas cher, puis validé le modèle conseillé par la recherche : un modèle hybride, sans abonnement mensuel.

| Offre | Prix | Ce que le joueur obtient |
|---|---|---|
| Licence, offre principale | achat unique, de 5 à 15 € ; prix à tester : 5, 10 et 15 € (H-7) | SyncSave sur tous ses appareils, synchro via son propre stockage |
| Option hébergée, en plus de la licence | à l'année, de 10 à 20 €, avec environ 12 € proposés (H-7) ; « à vie » seulement avec un stockage plafonné | le serveur de l'utilisateur remplace le stockage du joueur : aucun compte à brancher |
| Essai | gratuit, limité dans le temps, par exemple 14 jours (H-7) | vérifier que ses émulateurs sont reconnus avant de payer |

**Pourquoi ce modèle** (recherche, D3, D5 et Recommandation 3) :
- **Les frais de paiement pèsent plus que l'hébergement.** Chez Paddle ou Polar (5 % + 0,50 $), un paiement mensuel de 2 € perd environ 30 % en frais, un achat unique de 10 € environ 10 %, et un paiement annuel de 12 € environ 9 %.
- **Les joueurs qui s'expriment rejettent l'abonnement** et préfèrent payer une fois. Le signal est net mais mince : 11 commentaires, dans une seule communauté.
- **Une offre gratuite permanente convertit mal** : Hoard ne convertit que 0,7 % de ses utilisateurs, selon ses propres chiffres.
- **Le stockage du joueur par défaut** ne crée aucun coût récurrent, ce qui colle à l'achat unique. Il rassure aussi ceux qui craignent que le service ferme. Enfin, il éloigne la licence de l'hébergement de fichiers que Stripe examine de près ; l'option hébergée, elle, en relève (H-9).

**Coûts, avec le serveur de l'utilisateur.** L'option hébergée tourne sur le serveur de l'utilisateur, pas sur un cloud tiers. Les chiffres de la recherche ne s'appliquent donc plus tels quels : Cloudflare R2 à 0,015 $ par Go et par mois, ou environ 0,013 $ par utilisateur et par mois chez Hoard. Ils montrent seulement qu'un joueur stocke peu. Sur le serveur de l'utilisateur, le coût par joueur est presque nul tant que le disque suffit. Le coût devient fixe : le serveur, sa sauvegarde, son électricité et le temps d'exploitation. Le prix de l'option paie donc surtout ce temps et la capacité du disque, d'où un plafond de stockage par compte (H-8). La taille réelle des sauvegardes reste à mesurer (question de volume, QT-6). En contrepartie, l'utilisateur porte seul la disponibilité, la sécurité et la sauvegarde du serveur : une panne sans copie toucherait directement la promesse (risque de perte, R-3). Une offre « à vie » engage tant que le service existe ; 1Retro promet au moins trois mois de préavis avant une fermeture (recherche, D2). Sur un serveur unique, ne la proposer que plafonnée et avec un préavis écrit (H-7).

Repères : SaveSync à 5,99 $ en achat unique, Hoard à 1,99 € par mois, EmuDeck à 3 € par mois, 1Retro de 20 à 100 $ par an et 149 $ à vie (recherche, D5).

**Paiement.** Choisir tôt un marchand de référence et obtenir l'accord de deux d'entre eux, comme le conseille la recherche : Paddle ou Polar, pas Lemon Squeezy, qui ferme le 31 mars 2027. Stripe place les services de sauvegarde de fichiers sous examen renforcé. Décrire le produit comme la synchro de fichiers créés par le joueur, sans ROM, sans BIOS et sans clés (recherche, D6 et Recommandation 4).

**Échelle.** À titre d'illustration, 2 000 à 25 000 clients à 10 € font de 20 000 à 250 000 € de recettes brutes cumulées, avant frais et TVA (recherche, Enseignements croisés). L'utilisateur a validé la recommandation de construire petit : le coût de structure doit rester faible, et le serveur qu'il possède déjà y aide. Un achat unique finance mal l'entretien continu du catalogue de chemins ; les nouvelles ventes et l'option hébergée doivent le couvrir.

## Critères de succès

Les seuils sont des propositions, à faire valider par l'utilisateur (H-10 ; voir la question des seuils, Q-7).

**Porte de validation, avant de construire**

| Critère | Mesure | Seuil proposé |
|---|---|---|
| **CS-1 — Intérêt mesuré** | inscriptions sur la liste d'attente, venues d'au moins deux communautés (par exemple r/SBCGaming, r/SteamDeck, r/EmulationOnAndroid) ; un court sondage relève les appareils possédés | 300 inscriptions en 4 semaines ; part des inscrits par famille d'appareils relevée, pour dimensionner les consoles à firmware alternatif et Android |
| **CS-2 — Paiement prouvé** | précommandes payées à l'un des prix testés | 50 précommandes, à 5 € au moins |
| **CS-3 — Synchro fiable** | une sauvegarde faite sur un appareil est reprise sur l'autre au lancement suivant, sans saisir de chemin : RetroArch entre un PC ou un Steam Deck et une console à firmware alternatif ; Dolphin et un portage entre PC et Steam Deck | 100 % des scénarios de test, dont hors ligne, horloge fausse et émulateur suspendu ; aucune sauvegarde non envoyée remplacée |

**Après le lancement du MVP**

| Critère | Mesure | Seuil proposé |
|---|---|---|
| **CS-4 — Zéro perte** | progressions perdues par la faute de SyncSave | aucune ; un cas avéré gèle les nouvelles fonctions jusqu'à correction |
| **CS-5 — Sans réglage** | temps entre l'installation et la première synchro réussie, pour les émulateurs du catalogue | moins de 10 minutes, sans saisir un chemin |
| **CS-6 — Ventes** | licences payées | 1 000 la première année |
| **CS-7 — Satisfaction** | taux de remboursement | moins de 5 % |

## Périmètre du MVP

**Dans le MVP**
- **IN-1 — Appareils :** PC sous Windows, Steam Deck (SteamOS) et consoles portables à firmware alternatif, comme l'utilisateur l'a décidé ; Linux de bureau grâce au client du Steam Deck (H-2). Les firmwares de départ restent à choisir (Q-4, QT-8).
- **IN-2 — Émulateurs de départ :** RetroArch sur les trois familles d'appareils ; Dolphin, PCSX2, PPSSPP et la famille Eden sur PC et Steam Deck (H-11). La famille Eden passe par le catalogue, sans être mise en vitrine, comme la recherche le conseille.
- **IN-3 — Portages de départ :** Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp, sur PC et Steam Deck (H-11).
- **IN-4 — Contenu :** les sauvegardes en jeu seulement, c'est-à-dire les fichiers de sauvegarde, les cartes mémoire et les dossiers de sauvegarde.
- **IN-5 — Synchro automatique :** récupération avant le lancement, envoi à la fermeture, rattrapage au retour du réseau (H-3).
- **IN-6 — Conflits et historique :** la promesse et ses trois règles (section Solution).
- **IN-7 — Stockage :** celui du joueur (Google Drive, Dropbox ou WebDAV, dont Nextcloud), plus l'option hébergée sur le serveur de l'utilisateur si la page d'atterrissage la demande (H-5).
- **IN-8 — Catalogue de chemins :** mis à jour à distance, sans nouvelle version de l'application ; il couvre les émulateurs autonomes et les portages.

**Hors MVP**
- **HORS-1 — Les jeux :** ROM, ISO et fichiers de jeu, comme l'utilisateur l'a fixé.
- **HORS-2 — BIOS, clés et firmware**, et toute fonction de téléchargement de contenu : ce ne sont pas des sauvegardes, et c'est la posture juridique validée (recherche, D6).
- **HORS-3 — Save states**, comme l'utilisateur l'a décidé ; c'est une piste de la vision.
- **HORS-4 — Android**, qui vient juste après le MVP, comme l'utilisateur l'a décidé.
- **HORS-5 — Réglages des émulateurs**, shaders, captures et codes de triche (H-6).
- **HORS-6 — Conversion entre émulateurs différents** : le MVP suppose le même émulateur, le même cœur RetroArch ou un fork compatible sur chaque appareil (H-12).
- **HORS-7 — Autres systèmes :** iOS, macOS et vraies consoles en homebrew (H-6).
- **HORS-8 — Jeux PC classiques** et partage de sauvegardes entre joueurs (H-6).
- **HORS-9 — Serveur à installer chez le joueur** ; le WebDAV du joueur en tient lieu (H-6).

## Risques et porte de validation

| Risque | Pourquoi | Atténuation | Source |
|---|---|---|---|
| **R-1 — Consoles à firmware alternatif difficiles** | pas d'horloge temps réel, donc horodatages faux ; parfois pas de Wi-Fi (Miyoo Mini d'origine, confiance basse) ; firmwares nombreux ; Syncthing déjà intégré ; une save state chargée seule peut l'emporter sur une sauvegarde synchronisée | conflits sans horloge ; un ou deux firmwares de départ ; prototype sur console dès la porte de validation | D1, D2, QT-8 |
| **R-2 — Android plus dur encore, juste après** | limite de 6 h d'Android 15 pour la synchro en arrière-plan, accès aux dossiers des émulateurs, émulateurs suspendus qui réécrivent | accroches au lancement et à la fermeture plutôt qu'un service permanent, comme la recherche le conseille ; prototype Android avant de l'annoncer | D2, QT-1 |
| **R-3 — Perte de données** | un seul écrasement détruit la confiance ; le serveur unique de l'utilisateur ajoute un point de panne à l'option hébergée | la promesse et ses règles ; copie locale avant chaque écriture ; sauvegarde du serveur sur une seconde machine (Q-2) ; CS-3 et CS-4 | D3 |
| **R-4 — Paiement refusé ou gelé** | Stripe examine les services de sauvegarde de fichiers, dont relève l'option hébergée ; Paddle refuse ce qui permet d'enfreindre des droits ; Lemon Squeezy ferme | accord de deux marchands avant les précommandes ; vocabulaire « vos sauvegardes » ; aucun lien avec les ROM | D6 |
| **R-5 — Rattrapage gratuit** | Hoard, Ludonimbus ou SaveState ajoutent les consoles portables ou les portages | avancer vite ; suivi mensuel des concurrents | D1 |
| **R-6 — Marché trop petit** | disposition à payer étayée par peu de voix ; Reddit non lu ; segment du MVP non dimensionné ; parc d'appareils qui ne croît plus | porte de validation avant de construire | D3, D4, D5 |
| **R-7 — Chemins cassés** | les émulateurs Switch changent de nom et de dossiers | catalogue mis à jour à distance | D6 |
| **R-8 — Action de Nintendo** | probabilité basse : aucun précédent contre un outil de sauvegardes | jamais de ROM, BIOS, clés ni firmware ; aucune marque Nintendo dans le nom, l'icône ou la fiche | D6 |
| **R-9 — Nom contesté** | « SaveSync » est pris sur Steam, et « SyncSave » en est très proche | recherche de marques avant la page d'atterrissage (Q-3) | D6 |

**La porte de validation**, conseillée par la recherche (Recommandation 1) et validée par l'utilisateur :
1. Obtenir l'accord de deux marchands de référence et faire la recherche de marques sur le nom (R-4, R-9).
2. Ouvrir une page d'atterrissage avec deux ou trois prix, une liste d'attente, des précommandes et un court sondage, dans au moins deux communautés (CS-1, CS-2). Elle teste aussi les deux messages en titre (H-1). En parallèle, lire Reddit à la main, ce que la recherche n'a pas pu faire.
3. Construire un prototype sur deux familles d'appareils : PC et Steam Deck d'un côté, console à firmware alternatif de l'autre (CS-3).
4. Ensuite seulement, développer le MVP.

**Ce qui ferait renoncer ou changer de cap :** moins de précommandes que le seuil au meilleur prix testé, ou une synchro impossible à rendre fiable sur les consoles à firmware alternatif. Dans le second cas, revoir l'ordre des appareils avant de construire (R-1).

## Vision

Si le MVP tient sa promesse, SyncSave peut devenir la couche de sauvegarde commune des jeux émulés et recompilés, pour « pouvoir jouer à n'importe quel jeu […] de n'importe où avec la même sauvegarde », comme le dit l'utilisateur. Après Android, déjà décidé, voici les pistes dans un ordre probable (H-13) :
1. les save states ;
2. macOS ;
3. plus d'émulateurs autonomes sur les consoles portables, comme DraStic, que 1Retro ne prend pas en charge ;
4. l'intégration aux lanceurs (ES-DE, EmuDeck, RetroDECK) ; chez RetroDECK, la demande de synchro est ouverte depuis 2022, pour plus de 555 000 installations (recherche, D1) ;
5. les vraies consoles en homebrew.

## Questions ouvertes pour l'utilisateur

Ce sont les décisions qui restent à l'utilisateur. Tant qu'il n'a pas tranché, la recommandation du brief vaut par défaut.

| Question | Décision à prendre | Recommandation du brief | À trancher avant |
|---|---|---|---|
| **Q-1 — Prix et formules** | les trois prix de licence à tester ; le prix de l'option hébergée ; une offre « à vie » ou non ; l'essai gratuit | 5, 10 et 15 € ; environ 12 € par an ; « à vie » seulement plafonnée, avec préavis ; essai de 14 jours | la page d'atterrissage |
| **Q-2 — Serveur** | capacité réservée à SyncSave, plafond par compte, sauvegarde du serveur, disponibilité visée | un plafond par compte ; une copie quotidienne sur une seconde machine de l'utilisateur, sans cloud tiers | l'ouverture de l'option hébergée |
| **Q-3 — Nom** | garder « SyncSave », si proche de « SaveSync », ou chercher un nom distinctif | recherche de marques, puis nom distinctif | la page d'atterrissage |
| **Q-4 — Usage de l'utilisateur** | appareils, firmwares, émulateurs, portages et jeux qu'il utilise lui-même : ils font la liste de départ et le premier banc d'essai | la liste de IN-2 et IN-3 ; un ou deux firmwares parmi muOS, KNULLI et ROCKNIX | le prototype |
| **Q-5 — Code** | code ouvert ou fermé ; contre-signal : 3 voix sur 11 veulent du code ouvert ou de l'auto-hébergement, et les concurrents gratuits sont ouverts (recherche, D1 et D3) | fermé, mais sauvegardes lisibles dans le stockage du joueur, donc aucun enfermement (H-14) | le PRD |
| **Q-6 — Canaux et langue** | site direct, Steam, puis Google Play ou APK ; langue de lancement | site direct, en anglais d'abord ; Steam à étudier (H-15) | le lancement |
| **Q-7 — Seuils** | seuils et durée de la porte de validation | ceux de CS-1 à CS-3 | la page d'atterrissage |

## Questions ouvertes pour le PRD

Ces points dépendent de faits techniques. La [recherche technique en cours](../research-architecture-synchronisation-sauvegardes/research-architecture-synchronisation-sauvegardes.md) doit y répondre ; ce brief ne l'a pas lue. Le PRD en est responsable, avec l'architecte, et les revoit dès que cette recherche est terminée.

- **QT-1 — Android, juste après le MVP :** accès aux dossiers de sauvegarde des émulateurs (stockage cloisonné, dossiers privés des applications), accroches au lancement et à la fermeture sous la limite de 6 h d'Android 15, émulateurs suspendus qui réécrivent.
- **QT-2 — Accroches sur PC et Steam Deck :** passer par Steam (raccourcis), par ES-DE, par EmuDeck ou par un lanceur propre ; fonctionnement en mode Jeu du Steam Deck.
- **QT-3 — Conflits :** modèle de versions qui ne dépend pas de l'horloge ; format et durée de l'historique.
- **QT-4 — Chemins :** dossiers de sauvegarde des portages recompilés et des émulateurs sur chaque firmware ; licence d'un catalogue tiers comme celui de RecompLauncher.
- **QT-5 — Compatibilité :** sauvegardes entre versions et forks d'un même émulateur (famille Eden, cœurs RetroArch de versions différentes) ; conversion éventuelle plus tard, par exemple entre DraStic et melonDS.
- **QT-6 — Volume :** taille réelle des sauvegardes (cartes mémoire PS2 et Dolphin, Switch, PS3), qui fixe le plafond de l'option hébergée et la capacité du serveur.
- **QT-7 — Connexion des comptes :** API de Google Drive, de Dropbox et de WebDAV (connexion, quotas, validation des applications) ; connexion d'un compte sur une console sans navigateur, par exemple par un code d'appairage.
- **QT-8 — Consoles à firmware alternatif :** quels firmwares d'abord ; client et accroches au lancement dans chacun ; absence d'horloge temps réel ; consoles sans Wi-Fi ; cohabitation avec Syncthing intégré ; chargement automatique des save states, qui peut l'emporter sur une sauvegarde synchronisée.
- **QT-9 — Serveur de l'utilisateur :** architecture de l'option hébergée, sécurité, sauvegarde, supervision, et obligations de protection des données des joueurs.
- **QT-10 — Vente et licences :** gestion des clés de licence chez le marchand choisi (Stripe Managed Payments n'en délivre pas, selon la recherche) ; part prélevée et acceptation sur Steam, puis sur Google Play.
- **QT-11 — iOS :** confirmer qu'il reste hors cible, à cause du bac à sable.

## Hypothèses

Ces choix ont été faits sans l'utilisateur et restent à valider. Chaque ligne indique les sections touchées et ce qui la tranche.

| Hypothèse | Contenu | Sections touchées | À valider par |
|---|---|---|---|
| **H-1 — Message à tester** | Steam Cloud sert de boussole, pas forcément de slogan ; la page d'atterrissage teste deux titres, la continuité sans réglage et la progression jamais perdue | Problème, Ce qui le distingue, porte de validation | CS-1, CS-2 |
| **H-2 — Forme** | application de bureau Windows et Linux (dont SteamOS), client léger pour les consoles à firmware alternatif, application Android après le MVP ; Linux de bureau inclus | Solution, IN-1 | QT-2, QT-8 |
| **H-3 — Déclencheurs** | synchro au lancement et à la fermeture des jeux sur tous les appareils, et pas seulement sous Android | Solution, IN-5 | QT-2, QT-8 |
| **H-4 — Règles 2 et 3** | historique des versions, et état de synchro visible avant de jouer | Solution, IN-6 | QT-3 |
| **H-5 — Option hébergée conditionnelle** | l'option ouvre dès le MVP si la page d'atterrissage montre une demande | Solution, IN-7 | CS-1, CS-2 |
| **H-6 — Exclusions** | iOS, macOS, vraies consoles, réglages des émulateurs, jeux PC classiques, partage entre joueurs, serveur chez le joueur, joueurs sur un seul appareil | Pour qui, HORS-5 à HORS-9 | QT-11, utilisateur |
| **H-7 — Prix précis, essai, « à vie »** | licence testée à 5, 10 et 15 € ; option hébergée à environ 12 € par an ; « à vie » plafonnée avec préavis écrit ; essai gratuit de 14 jours | Modèle économique et prix | Q-1 |
| **H-8 — Plafond par compte** | l'option hébergée plafonne le stockage par compte pour tenir sur le serveur de l'utilisateur | Modèle économique et prix, IN-7 | Q-2, QT-6 |
| **H-9 — Lecture de Stripe** | la licence avec stockage du joueur relève moins de l'examen renforcé de Stripe que l'option hébergée (inférence non vérifiée) | Modèle économique et prix, R-4 | QT-10 |
| **H-10 — Seuils** | seuils de CS-1 à CS-7 ; communautés anglophones pour la page d'atterrissage | Critères de succès | Q-7 |
| **H-11 — Liste de départ** | RetroArch partout ; Dolphin, PCSX2, PPSSPP, la famille Eden et trois portages sur PC et Steam Deck | IN-2, IN-3 | Q-4 |
| **H-12 — Même émulateur** | même émulateur, même cœur RetroArch ou fork compatible sur chaque appareil ; aucune conversion de format | HORS-6 | QT-5 |
| **H-13 — Ordre de la vision** | ordre des pistes après Android | Vision | utilisateur |
| **H-14 — Code fermé** | code fermé, sauvegardes lisibles dans le stockage du joueur | Q-5 | Q-5 |
| **H-15 — Canaux** | site direct, en anglais d'abord ; Steam à étudier | Q-6 | Q-6 |
