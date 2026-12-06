---
title: 'Recherche concurrentielle : synchronisation des sauvegardes de jeux émulés et recompilés entre appareils (SyncSave)'
type: 'competitive'
topic: 'Synchronisation des sauvegardes de jeux émulés et recompilés entre appareils (SyncSave)'
decision: "Construire ou non, et comment, un produit payant à bas prix (SyncSave) qui synchronise uniquement les sauvegardes des jeux émulés et des portages recompilés ou natifs entre les appareils d'un même joueur, avec une expérience proche de Steam Cloud ; achat unique ou abonnement à trancher."
source: 'run'
status: complete
preset: 'standard'
validation: 'normal'
created: '2026-12-06'
updated: '2026-12-06'
claims_verified: 12
claims_unverified: 45
claims_disputed: 0
claims_overturned: 0
---

# Recherche concurrentielle : synchronisation des sauvegardes de jeux émulés et recompilés entre appareils (SyncSave)

**Décision que sert cette recherche :** construire ou non, et comment, un produit payant à bas prix (SyncSave) qui synchronise uniquement les sauvegardes des jeux émulés et des portages recompilés ou natifs entre les appareils d'un même joueur, avec une expérience proche de Steam Cloud ; achat unique ou abonnement à trancher.

## Résumé exécutif

**Ce que disent les preuves : construire, mais petit, et pas comme un « Steam Cloud par abonnement ».** Le besoin est réel et ancien : des joueurs bricolent Syncthing, WebDAV ou Dropbox, et les plaintes d'écrasement reviennent. Mais le marché est une niche, avec quelques milliers à quelques dizaines de milliers de clients payants plausibles (hypothèse). Elle est déjà occupée par des outils gratuits qui se multiplient et par deux concurrents payants récents. Un produit à bas prix tient s'il se distingue par la fiabilité et la couverture, s'il se vend en achat unique ou à l'année, et s'il garde un coût de structure faible. Confiance moyenne sur le paysage, basse sur la taille du marché et la disposition à payer.

**Trois constats portent cette réponse.**
1. **Aucun concurrent ne couvre à la fois tous les appareils visés, les émulateurs autonomes et les portages recompilés, avec des conflits gérés sans risque.** 1Retro (2 à 10 $ par mois, 149 $ à vie) vise les consoles portables mais part de RetroArch [32][31]. Hoard (1,99 € par mois) vise le PC et le Steam Deck, sans Android trouvé [19][16]. EmuDeck réserve CloudSync à son Patreon à 3 € par mois [4]. Ludonimbus, gratuit et vieux de deux semaines, revendique les portages recompilés (non vérifié) [23]. Le créneau est technique : conflits gérés sans horloge, accroches au lancement, catalogue de chemins, et Android malgré la limite de 6 heures d'Android 15 (vérifié) [36].
2. **Le stockage ne coûte presque rien ; les frais de paiement, si.** Un utilisateur coûte environ 0,001 à 0,021 $ par mois en stockage, 0,013 $ tout compris chez Hoard [62][18]. Sur un paiement mensuel de 2, les frais prennent de 14 à 31,5 % [63][64][66] ; les barèmes de Paddle et de Polar sont vérifiés, celui de Stripe ne l'est pas. Les joueurs qui s'expriment rejettent l'abonnement et veulent un achat unique ou de l'auto-hébergement, mais ce signal vient de 11 lecteurs d'une seule communauté [33], et Hoard ne convertit que 0,7 % de ses utilisateurs, selon ses propres chiffres [18].
3. **Le risque juridique est bas pour un outil limité aux sauvegardes ; le risque de plateforme est réel.** Nintendo vise le contournement : 2,4 M$ contre Yuzu, arrêt de Ryujinx, 32 fichiers d'avis DMCA à son nom sur GitHub en 2026, dont ceux qui ont été lus visent des émulateurs Switch ou des firmwares de puces [69][71][72]. Aucun avis ne vise un outil de sauvegarde (vérifié) [72]. En revanche, Stripe soumet les services de sauvegarde de fichiers à un examen renforcé [75], Lemon Squeezy ferme le 31 mars 2027 (vérifié) [76], et le nom « SaveSync » est déjà pris sur Steam (vérifié) [25].

**Recommandation de prix, hypothèse à tester.** Pas d'abonnement mensuel sous 5 €. Tester un achat unique de 5 à 15 €, avec synchro via le stockage de l'utilisateur, et une option hébergée à l'année (10 à 20 €) ou à vie, au stockage plafonné. Repères : SaveSync à 5,99 $ en achat unique, EmuDeck à 3 € par mois, Hoard à 1,99 € par mois, 1Retro de 20 à 100 $ par an [25][4][19][32].

**La plus grosse réserve.** Reddit, où vivent les communautés cibles, était inaccessible. La voix des joueurs repose donc sur GitHub, Hacker News, des forums et 11 commentaires. Sur 57 affirmations porteuses, 12 sont confirmées par au moins une source indépendante, dont 2 corroborées hors du passage de vérification ; les autres reposent sur une source unique. Il faut valider la disposition à payer par une page d'atterrissage avant de construire.

## D1 — Solutions existantes côté PC, Steam Deck et auto-hébergé

_Convention de confiance pour tout le rapport : sauf mention contraire, une affirmation repose sur une source unique, récente et crédible, sans vérification indépendante (confiance moyenne). « Vérifié » signale une confirmation par un éditeur indépendant. « Confiance basse » signale une source ancienne, faible ou partiale._

**RetroArch Cloud Sync est la référence gratuite, limitée à RetroArch.** Il synchronise les sauvegardes, les save states et les configurations de RetroArch vers un serveur WebDAV sur toutes les plateformes, ou vers iCloud sur les appareils Apple. La synchro est automatique au démarrage et au déchargement d'un cœur, ou manuelle [1]. Un fichier en conflit est exclu de la synchro jusqu'à une résolution à la main ; des copies locales sont gardées, et les dossiers doivent être réglés à l'identique sur chaque appareil [1]. Le dépôt compte 14 793 étoiles. Une recherche « cloud sync » y renvoie 88 tickets, dont des erreurs récentes d'un backend SMB absent de la documentation et un démarrage retardé quand RetroArch est lancé depuis ES-DE (octobre et novembre 2026) [2].

**EmuDeck CloudSync est l'offre intégrée la plus proche de l'idée, réservée aux soutiens payants.**
- Fonctionnement : téléchargement des sauvegardes au lancement d'un jeu, envoi en arrière-plan, vers Box, Dropbox, Google Drive, Nextcloud, OneDrive, pCloud, SFTP ou EmuDeck Cloud. Un envoi raté déclenche une alerte de conflit ; aucun historique de versions n'est décrit [3].
- Accès : CloudSync est le premier avantage du palier Patreon « EmuDeck EA » à 3 € par mois, le moins cher qui le donne. Il est groupé avec l'accès anticipé et le support. La version EA continue de marcher sans mises à jour après l'arrêt du soutien, et EmuDeck se dit non commercial et sans remboursement [4]. Non vérifié : aucun tiers ne confirme la réservation ni le prix.
- Extension : une mise à jour d'EmuDeck pour Android, diffusée aux abonnés Patreon, ajoute une synchro CloudSync automatique au lancement des jeux dans les émulateurs compatibles [5]. EmuDeck vise donc aussi les consoles portables Android.
- Fiabilité : en septembre 2026, la branche principale ne téléchargeait plus avant le lancement mais envoyait toujours à la sortie, ce qui expose à l'écrasement [6].

**RetroDECK n'a pas de synchro livrée.** La demande « Add: Cloud Sync » est ouverte depuis juin 2022 [7], pour 555 492 installations Flathub cumulées, dont 13 020 le dernier mois [8].

**Les plugins Decky sont confidentiels ou abandonnés.** decky-cloud-save (rclone, le Deck fait foi, synchro bidirectionnelle expérimentale, 128 étoiles) n'est plus maintenu depuis août 2025 [9]. Decky Ludusavi (81 étoiles) est inactif depuis la même date ; SDH-Ludusavi (4 étoiles) et SDH-GameSync (35 étoiles) sont actifs [10]. Dans SDH-GameSync, une copie cloud plus récente a été écrasée en septembre 2026. L'auteur du ticket synchronise un Steam Deck et un PC Windows via pCloud et juge Ludusavi trop compliqué pour l'émulation [11].

**Ludusavi couvre les jeux PC, pas les émulateurs.** Cet outil MIT (Windows, Linux, macOS, Deck) s'appuie sur un manifeste de plus de 19 000 jeux et ne revendique pas les émulateurs [12]. Il pèse 331 569 téléchargements GitHub [13] et 4 597 installations Flathub le dernier mois [8], avec une extension Playnite. Son manifeste contient déjà au moins un portage recompilé, « Banjo: Recompiled » [10]. GameSave Manager n'a été vu qu'à travers la comparaison de Ludusavi : Windows seul, code fermé [12] (confiance basse, source partiale).

**RomM devient une plateforme de synchro auto-hébergée.** Ce serveur de bibliothèque de ROM (14 606 étoiles [10]) a publié en août 2025 une RFC qui prévoit la règle « le plus récent gagne », tout en admettant que les horodatages ne sont pas fiables. Des participants y soulèvent le cas des consoles portables sans horloge temps réel, et un mainteneur pose la règle « Never overwrite an unpushed local save » (« ne jamais écraser une sauvegarde locale pas encore envoyée ») [14]. Depuis septembre 2026, RomM sert le protocole de RetroArch Cloud Sync en WebDAV [15]. Des clients tiers revendiquent la synchro : romm-tender pour Steam Deck (223 étoiles) et RommPS (133 étoiles) [10].

**Quatre nouveaux entrants directs sont apparus en 2026, tous gratuits ou presque.**
- **Hoard** (AGPL, développeur solo, créé en mai 2026, 234 étoiles) tourne sous Windows, macOS, Linux et SteamOS. Il couvre une vingtaine d'émulateurs (PCSX2, RPCS3, Dolphin, Ryujinx, Eden, RetroArch, melonDS, shadPS4) et plus de 20 000 jeux PC. Il sauvegarde à chaque écriture et synchronise seul ; en cas de divergence, la version la plus récente gagne et l'autre reste en local ; l'historique n'expire pas [16][17]. Aucun client Android n'a été trouvé (non vérifié).
  - Prix : gratuit avec 2 Go et 3 appareils, Pro à 1,99 € par mois pour 100 Go ; auto-hébergement possible ; dons refusés [19][17]. Vérifié par un annuaire tiers peu fiable [20].
  - Chiffres auto-déclarés au 29 novembre 2026, non audités : 716 utilisateurs dont 5 abonnés Pro (environ 0,7 %), 9,23 $ de coûts et 9,73 $ de recettes en novembre [18].
  - Visibilité : sa soumission sur Hacker News en octobre 2026 a recueilli 1 point [21].
- **SaveState** (GPL, 534 étoiles) tourne sous Windows et Linux, avec une app Android distincte. Il couvre 31 émulateurs par des sauvegardes manuelles en un clic, avec une synchro optionnelle vers le stockage de l'utilisateur (Google Drive, WebDAV, FTP, SMB, Git). Il ne cite aucun portage recompilé [22].
- **Ludonimbus** (MIT, gratuit, créé le 23 novembre 2026, 29 étoiles) récupère les sauvegardes avant un lancement Steam et les envoie à la fermeture. En cas de conflit, il garde les deux versions sans se fier à l'horloge du PC, avec un historique en arbre. Il tourne sous Windows, Linux, Steam Deck (plugin Decky) et Switch (homebrew), pas sous macOS. Il annonce plus de 140 jeux recompilés et portages, dont Ship of Harkinian, 2 Ship 2 Harkinian et Zelda 64: Recompiled, et dit ne toucher ni clés, ni firmware, ni BIOS [23]. Non vérifié : aucune mention indépendante d'un projet vieux de deux semaines.
- **EmuSync** (GPL, Windows et Deck, gratuit plus Patreon, 150 étoiles) est inactif depuis février 2026, avec un bug ouvert de zip corrompu [24].
- Une recherche GitHub « emulator save sync » renvoie 74 dépôts [10] : le terrain open source est encombré.

**Hors cible mais révélateur : SaveSync sur Steam.** Cet utilitaire, vendu 5,99 $ en achat unique et en accès anticipé depuis septembre 2025, partage les sauvegardes de jeux PC en coopération via le Steam Workshop. Il compte 259 évaluations, positives à 93 % [25]. Le nom, la fonction et le prix sont vérifiés [26] ; les évaluations et la date de sortie ne le sont pas. Il montre qu'un utilitaire de sauvegarde à quelques dollars se vend sur Steam, et il occupe le nom « SaveSync ».

**Les portages recompilés ont une vraie audience et une synchro bricolée.** Ship of Harkinian cumule 2,65 millions de téléchargements de fichiers sur GitHub (290 000 pour sa version d'octobre 2026), 2 Ship 2 Harkinian 784 000, Zelda64Recomp 421 000 et sm64coopdx 1,77 million [13]. Le lanceur Recompia a répondu à une demande de synchro par un guide Syncthing [27]. Un portage Android de Wind Waker HD crée son dossier de sauvegarde avec des droits qui empêchent Syncthing d'écrire [28]. Seul Ludonimbus revendique une couverture large de ces portages [23]. Les chemins de sauvegarde de ces portages n'ont pas été relevés.

| Produit | Plateformes | Couverture | Déclenchement | Conflits | Stockage | Prix | Signal d'adoption |
|---|---|---|---|---|---|---|---|
| RetroArch Cloud Sync | toutes (WebDAV), Apple (iCloud) | RetroArch seul | auto au démarrage et au cœur, ou manuel | fichier gelé, résolution à la main | WebDAV, iCloud | gratuit | 14 793 étoiles [2] |
| EmuDeck CloudSync | Steam Deck et Linux, Windows ; Android en cours | émulateurs d'EmuDeck | auto (lancement, arrière-plan) | alerte, pas d'historique décrit | 7 clouds et EmuDeck Cloud | Patreon, 3 € par mois | 130 000 à 136 000 téléchargements par mois (voir D4) |
| RetroDECK | Linux | aucune synchro livrée | sans objet | sans objet | sans objet | gratuit | 13 020 installations par mois [8] |
| Plugins Decky | Steam Deck | dossiers choisis ou Ludusavi | variable | règle fixe ; écrasement signalé | rclone, Ludusavi | gratuit | 4 à 128 étoiles, deux abandonnés |
| Ludusavi | Windows, Linux, macOS, Deck | jeux PC, pas les émulateurs | non relevé | non relevé | non relevé | gratuit | 4 597 installations par mois [8] |
| RomM et clients | serveur auto-hébergé, clients Deck et Android | sauvegardes par ROM | via les clients | « le plus récent gagne » prévu | auto-hébergé | gratuit | 14 606 étoiles [10] |
| Hoard | Windows, macOS, Linux, SteamOS | une vingtaine d'émulateurs et 20 000 jeux PC | auto à chaque écriture | plus récent gagne, copie locale, historique | cloud UE ou auto-hébergé | gratuit 2 Go ; Pro 1,99 € par mois | 716 utilisateurs, 5 Pro (auto-déclaré) |
| SaveState | Windows, Linux, Android | 31 émulateurs | manuel | non décrit | stockage de l'utilisateur | gratuit | 534 étoiles |
| Ludonimbus | Windows, Linux, Deck, Switch | émulateurs et plus de 140 portages | auto avant et après un lancement Steam | garde les deux versions | stockage de l'utilisateur | gratuit | 29 étoiles en deux semaines |

**Ce que montre D1.** Aucun produit ne réunit quatre choses à la fois :
- les émulateurs autonomes et les portages recompilés ;
- le côté PC et Steam Deck et les consoles portables Android et Linux ;
- une gestion des conflits qui n'écrase jamais une progression non envoyée ;
- une installation sans réglage.

Chaque concurrent en couvre une ou deux. Le terrain gratuit bouge vite : Hoard, SaveState et Ludonimbus sont tous actifs en décembre 2026.

## D2 — Consoles portables Android et Linux, mobile et nouveaux entrants

**1Retro est le concurrent payant le plus direct sur les consoles portables.**
- Plateformes : bureau (macOS, Windows, Linux), Android en APK hors Play Store, guides pour muOS, NextUI, OnionOS et MiSTer, plus une ligne de commande [29][30][31]. La page d'accueil cite aussi MinUI, Retrobat et le Steam Deck, sans guide trouvé [29]. Chaque sauvegarde est associée à la ROM du même nom, selon des règles propres à chaque plateforme [52] (confiance basse).
- Sur muOS : synchro d'une pression de bouton, surveillance en arrière-plan optionnelle, démarrage possible au boot. Les guides décrivent la synchro des sauvegardes en jeu, pas des save states, alors que la page d'accueil annonce les save states [30][29]. DraStic n'est pas pris en charge. Une save state chargée automatiquement peut l'emporter sur une sauvegarde synchronisée plus récente, d'où le conseil de désactiver le chargement automatique [30].
- Sur Android : un service d'arrière-plan synchronise, mais à partir d'Android 15 il ne tourne que pendant 6 heures après la dernière ouverture de l'app. 1Retro se dit « built for RetroArch first » [31]. Cette limite vient du système : pour les apps qui ciblent Android 15 ou plus, les services de premier plan de type dataSync sont plafonnés à 6 heures par 24 heures en arrière-plan ; le compteur repart à zéro quand l'utilisateur rouvre l'app, et Google recommande WorkManager à la place [36] (vérifié).
- Réseau : selon Held Games, 1Retro exige le Wi-Fi, ce qui exclut la Miyoo Mini d'origine [35] (confiance basse, guide avec affiliation).
- Prix : gratuit (50 Mo, 5 appareils, 2 versions par jeu) ; Basic à 2 $ par mois ou 20 $ par an (200 Mo) ; Plus à 5 $ par mois ou 50 $ par an (1 000 Mo) ; Pro à 10 $ par mois ou 100 $ par an (50 Go) ; « Plus à vie » à 149 $ en promotion jusqu'au 4 janvier. Paddle est le marchand de référence, et « à vie » signifie tant que le service existe, avec au moins 3 mois de préavis [32]. Les prix payants sont vérifiés par un guide tiers [34]. L'offre gratuite y est de 20 Mo, comme chez Time Extension en septembre [33], et le guide relève des quotas incohérents d'une page à l'autre chez l'éditeur [34] : le quota gratuit a sans doute été relevé récemment, et l'offre à vie n'est pas confirmée par un tiers.
- Modèle : dans les commentaires de Time Extension, le développeur explique que le stockage et la bande passante coûtent, qu'il veut en vivre, qu'il n'y aura pas de version auto-hébergée et que l'offre à vie vise ceux qui préfèrent payer une fois [33]. Aucun chiffre d'adoption n'est public.

**Syncthing reste le contournement gratuit de référence.** L'application Android officielle est archivée depuis décembre 2024. La communauté s'est reportée sur Syncthing-Fork (nouveau dépôt en octobre 2025, 3 523 étoiles), BasicSync (815 étoiles) et SyncUp (256 étoiles) [37][35] (corroboré par plusieurs sources indépendantes, hors passage de vérification). Selon le guide de Retro Game Corps, Syncthing est intégré à muOS, KNULLI, ROCKNIX, spruceOS et CrossMix. Il exige des chemins et des cœurs identiques et des appareils allumés en même temps ; il consomme de la batterie et peut demander le root sur Android [38] (confiance basse, guide de 2024-2025).

**Côté Android, les émulateurs et lanceurs offrent peu de synchro générale.**
- Lemuroid (plus de 5 millions de téléchargements sur Google Play) annonce une « cloud save sync » sans nommer de fournisseur [39][40].
- Argosy, le lanceur Android de RomM (774 étoiles), fait une synchro bidirectionnelle automatique avec détection des conflits, mais exige un serveur RomM [41]. Grout couvre 17 firmwares Linux, couplé aux versions de RomM [42].
- NeoStation propose NeoSync, lié à un compte, à des prix inconnus [43].
- ES-DE vend sa version Android, à un prix non relevé [67] ; aucune synchro propre à ES-DE n'a été trouvée [2].

**iOS est hors cible.** Delta synchronise via Google Drive ou Dropbox [44] ; Phosphor (ex-SyncBoy) passe par iCloud, gratuitement, avec une note de 4,7 sur 5 pour 46 avis [45].

**Ce que montre D2.** Sur les consoles portables Linux, le joueur choisit entre Syncthing (gratuit, technique) et 1Retro (simple, par abonnement, centré sur RetroArch). Sur Android, seuls EmuDeck (réservé aux soutiens Patreon) et Argosy (serveur RomM requis) synchronisent des émulateurs autonomes au-delà de RetroArch. La limite de 6 heures d'Android 15 et les émulateurs suspendus qui réécrivent une sauvegarde (voir D3) font d'Android le point technique le plus dur.

## D3 — Voix des utilisateurs

Reddit était inaccessible à nos outils et n'a pas été contourné. Les voix viennent des trackers GitHub, de Hacker News, du forum libretro, de Steam Community, de Lemmy et des commentaires de Time Extension. Les nombres sont des voix distinctes, pas des messages.

| Motif | Voix distinctes | Communautés | Intensité | Sources |
|---|---|---|---|---|
| Conflits et écrasements : horodatage faux, synchro après le lancement, envoi sans téléchargement préalable, émulateur suspendu qui réécrit | au moins 6 de 2024 à 2026, plus 7 tickets récents | GitHub seulement (RetroArch, EmuDeck, RomM, plugins Deck, lanceur Android) | forte au cas par cas, faible en volume (12 réactions au plus) | [46][6][50][11][14] |
| Couverture partielle : émulateurs autonomes, cœurs, noms de fichiers | au moins 8 | 5 (Steam Community et trackers GitHub) | moyenne à forte | [47][2][14] |
| Installation trop technique : WebDAV, SSL, droits Android, flatpak, Syncthing | au moins 8 | au moins 4 | moyenne ; certains abandonnent | [46][33][28] |
| Contournement par un outil générique : Syncthing, Dropbox, WebDAV, rclone | environ 13 | 3 (Hacker News, forum libretro, GitHub) | moyenne : ça marche, au prix d'un travail visible | [48][49] |
| Synchro qui casse sans prévenir | au moins 4 | 3 | forte : perte de confiance | [47][6] |
| Friction du verrou Patreon d'EmuDeck | 5, toutes de 2023-2024 | 1 (GitHub) | faible, ton tolérant | [51] |
| Portages recompilés non couverts | 2 | 2 projets sur GitHub | faible à moyenne | [27][28] |

Le contournement par un outil générique est corroboré par trois communautés indépendantes [48][49], hors passage de vérification. Les autres motifs de fréquence ne sont pas vérifiés. Pour les conflits, aucune voix hors GitHub n'a été trouvée.

**Les mots des joueurs.**
- Le besoin : « cross-save », « the same save on more than one device » [27].
- La douleur : « I am one save behind or 4 hours delayed before syncing correctly » (« j'ai une sauvegarde de retard, ou 4 heures de décalage ») [46] ; « it used to sync » (« avant, ça synchronisait ») [47] ; une sauvegarde récupérée peut être écrasée par un émulateur suspendu [50].
- L'effort : avec Syncthing, il faut écrire ses propres fichiers d'exclusion et créer un partage par dossier d'émulateur [48].
- L'expression « like Steam Cloud » n'a jamais été rencontrée. Côté vendeur, 1Retro parle de « setup once, it just works » [33].

**Disposition à payer : un signal clair mais mince.** Sur 11 lecteurs de Time Extension qui commentent 1Retro, une seule communauté [33] :
- 4 rejettent l'abonnement, 5 si l'on compte le refus de dépendre du service : « I was all in until I saw the word subscription. » (« j'étais partant jusqu'à ce que je voie le mot abonnement ») ; « I would be happy to pay a one time fee. » (« je paierais volontiers une fois ») ;
- 3 veulent de l'open source ou de l'auto-hébergement, dont un par crainte que le service ferme ;
- 1 apprécie un produit étroit, limité aux sauvegardes, et facile à installer.

Le développeur a ensuite ajouté une offre à vie à 149 $, présentée comme la réponse à ceux qui préfèrent payer une fois [33]. Aucune deuxième communauté n'a été trouvée sur le prix (non vérifié). Le verrou Patreon d'EmuDeck suscite surtout des frictions techniques, sur un ton compréhensif : « no judgement here, I understand » (« je ne juge pas, je comprends ») [51]. Un projet concurrent présente CloudSync, réservé au Patreon, comme son concurrent direct [53].

## D4 — Taille du marché et segments

Les données publiques sont minces. Les chiffres ci-dessous sont des indicateurs indirects : un téléchargement ou une installation n'est pas une personne.

**Parc d'appareils.**
- Selon IDC, environ 5,97 millions de PC portables de jeu ont été livrés de 2022 à 2024, dont plus de 3,7 millions de Steam Deck ; 1,485 million en 2024 ; environ 1,9 million prévus pour 2025, sans croissance significative [54] (confiance basse : chiffres de 2025, relayés par la presse, communiqué d'IDC non lu).
- Selon Notebookcheck, qui reprend Boiling Steam, Valve a arrêté le Steam Deck LCD et vend l'OLED au moins 789 $, contre 549 $ avant une hausse en 2026. Les ventes hebdomadaires seraient passées de 11 000-18 000 à 1 400-3 000 unités, soit jusqu'à -82 % [55] (confiance basse : estimation approximative d'une seule source ; des titres de presse placent l'arrêt du LCD fin 2025, à 549 $, et la hausse de 2026 n'est pas confirmée).
- Dans l'enquête matérielle Steam de novembre 2026, SteamOS pèse 21,66 % des utilisateurs Linux, avec un saut de 13,57 points en un mois qui évoque un changement de libellé [56].
- Consoles portables Android et Linux : aucun volume trouvé. Seul repère, Ayaneo déclare plus de 20 000 KONKR Pocket Advance vendues au lancement sur un seul canal chinois, à 89-109 $ [61].

**Flux de joueurs qui émulent.**
- EmuDeck : 6,66 millions de téléchargements cumulés de l'AppImage Linux depuis 2022. La version de septembre 2026 a fait environ 304 000 téléchargements en 10 semaines, soit environ 136 000 par mois, contre environ 130 000 pour la version précédente : le rythme est stable depuis 2025 [57]. C'est l'indicateur le plus solide.
- Flathub, dernier mois : PPSSPP 58 000 installations, RetroArch 57 000, Dolphin 49 500, PCSX2 21 500, RetroDECK 13 000, Ludusavi 4 600. Les 30 derniers jours sont de 7 à 18 % sous la moyenne des 180 jours, sauf Ludusavi, stable [8].
- Steam : RetroArch réunit environ 460 joueurs simultanés en moyenne [58]. Steam paraît un canal mineur pour l'émulation (interprétation).
- Android : Dolphin dépasse 10 millions de téléchargements sur Google Play, Lemuroid et RetroArch 5 millions chacun [40]. Ce sont des cumuls, sans chiffre d'utilisateurs actifs.
- Portages recompilés : de 110 000 à 360 000 téléchargements pour la dernière version de Ship of Harkinian, 2 Ship 2 Harkinian, Zelda64Recomp et sm64coopdx [13].
- Communautés : en décembre 2023, r/SteamDeck comptait 545 000 abonnés, r/emulation 337 000, r/EmulationOnAndroid 136 000, r/RetroArch 117 000 et r/SBCGaming 69 500 [59] (confiance basse : relevé ancien).
- Selon Bain, 70 % des joueurs jouent sur plusieurs appareils, et la moitié de ceux qui veulent regrouper leur pratique se disent prêts à payer ; il s'agit de regrouper des plateformes, pas de synchroniser des sauvegardes [60] (confiance basse : 2024, méthode non visible).

**Estimation de l'audience payante : hypothèses, ordre de grandeur seulement.**
- Chaîne 1 : un cœur de 0,2 à 0,5 million d'installations EmuDeck actives (hypothèse), dont 0,15 à 0,35 million de joueurs multi-appareils, converti à 1-5 %, donne 2 000 à 25 000 clients payants.
- Chaîne 2, segment Linux et Steam Deck seul : environ 1,56 million de téléchargements EmuDeck par an, avec 30 à 50 % de personnes uniques, 20 à 40 % de joueurs multi-appareils et 2 à 5 % prêts à payer, donne 1 900 à 15 600 acheteurs par an.
- Repère réel : Hoard convertit 0,7 % de ses utilisateurs en payants avec une offre gratuite généreuse [18], sous les 2 à 5 % supposés.
- Non dimensionnés : les consoles portables Android, les consoles portables Linux et les joueurs de portages PC.

Bilan : un marché de niche. Le cœur atteignable se compte en centaines de milliers de joueurs, la base payante plausible en milliers ou en dizaines de milliers. Le parc d'appareils ne croît plus en 2026, mais le flux d'installation de l'émulation reste stable.

## D5 — Prix et disposition à payer

**Grille des comparables.**

| Produit | Modèle | Prix | Ce qui est payant | Source |
|---|---|---|---|---|
| EmuDeck CloudSync | soutien Patreon mensuel | 3 € par mois (palier EA), 10 € (palier Fan) | CloudSync groupé avec l'accès anticipé et le support | [4] |
| Hoard Pro | abonnement mensuel ; annuel « 2 mois offerts », prix non affiché | 1,99 € par mois | 100 Go et appareils illimités (gratuit : 2 Go, 3 appareils) | [19] |
| 1Retro | abonnement mensuel ou annuel ; offre à vie | 2, 5 ou 10 $ par mois ; 20, 50 ou 100 $ par an ; 149 $ à vie | le stockage au-delà de l'offre gratuite | [32] |
| SaveSync (Steam) | achat unique | 5,99 $ | l'application (sauvegardes coop PC) | [25] |
| ES-DE Android | application payante | non relevé | l'app Android ; versions bureau gratuites | [67] |
| Resilio Sync | gratuit | 0 | les fonctions de l'ex-offre Pro, désormais gratuites | [68] |
| Syncthing, RetroArch, Ludusavi, SaveState, Ludonimbus, RomM | gratuit, open source | 0 | rien | voir D1 et D2 |

Dans cette communauté, payer prend trois formes : le soutien Patreon (EmuDeck, ES-DE Android), le petit abonnement (Hoard à 1,99 €, 1Retro dès 2 $) et l'achat unique sur Steam (SaveSync à 5,99 $). Les joueurs qui s'expriment rejettent l'abonnement, mais dans une seule communauté (voir D3).

**Frais de paiement : le poste dominant à bas prix.** Paddle prend 5 % + 0,50 $ par transaction, sans frais mensuels, et propose un tarif sur mesure sous 10 $ [64] (vérifié [65]). Polar prend aussi 5 % + 0,50 $ dans son offre de base, et ajoute 1,5 % pour les cartes émises hors des États-Unis. Les organisations créées avant le 27 mai 2026 gardent 4 % + 0,40 $, plus 0,5 % sur les abonnements [63] (vérifié [65], sauf ce tarif des premiers membres). Stripe en France prend 1,5 % + 0,25 € par carte de l'EEE, et son offre de marchand de référence, Managed Payments, ajoute 3,5 % [66].

| Barème | Paiement de 2 (mensuel) | Paiement de 5 (achat unique) | Paiement de 20 (annuel) |
|---|---|---|---|
| Polar de base, carte américaine (5 % + 0,50) | 30 % | 15 % | 7,5 % |
| Polar de base, carte hors États-Unis (+1,5 %) | 31,5 % | 16,5 % | 9 % |
| Paddle (5 % + 0,50) | 30 % | 15 % | 7,5 % |
| Stripe, carte de l'EEE, traitement seul (1,5 % + 0,25) | 14 % | 6,5 % | 2,75 % |

Calcul sur [63][64][66], hors TVA, versements et litiges. Cas réel : sur un paiement Pro d'environ 2,48 $ passé par Polar, Hoard déclare 32,26 % prélevés en taxe et en frais. Selon son développeur, la facturation annuelle ramène les frais à environ 1 $ par an au lieu de 6 $ [18].

**Coût d'hébergement : négligeable.** Cloudflare R2 facture 0,015 $ par Go et par mois, sans frais de sortie, avec 10 Go, un million d'opérations d'écriture et dix millions de lectures offerts chaque mois [62]. Avec des hypothèses de 0,02 à 1 Go stockés par utilisateur, versions comprises, et de 30 à 120 sessions par mois, le coût va d'environ 0,001 à 0,021 $ par utilisateur et par mois (calcul sur hypothèses). Hoard déclare environ 0,013 $ par utilisateur et par mois, serveur compris : 9,23 $ pour 716 utilisateurs en novembre [18]. Sur cinq ans, cela fait de 0,26 à 0,78 $ par utilisateur. La taille réelle des sauvegardes (cartes mémoire PS2 et Dolphin, Switch, PS3) n'a pas été mesurée.

**Ce que cela implique.**
- Le stockage ne pèse pas ; les frais de paiement, le support et les utilisateurs gratuits pèsent.
- Un abonnement mensuel de 2 perd de 14 à 31,5 % en frais ; un achat unique de 5 en perd de 6,5 à 16,5 %, un paiement annuel de 20 de 2,75 à 9 %.
- Une offre hébergée « à vie » est tenable si le stockage par utilisateur est plafonné : 1Retro la vend environ trois ans de tarif annuel [32].
- La disposition à payer reste peu étayée : 11 commentaires dans une seule communauté [33], une conversion auto-déclarée de 0,7 % chez Hoard [18] et 259 évaluations Steam pour SaveSync [25].

## D6 — Risques juridiques et de plateforme

**Climat juridique de l'émulation : Nintendo vise le contournement, pas les sauvegardes.**
- Yuzu : Nintendo a assigné son éditeur le 26 février 2024. Un jugement convenu de 2,4 millions de dollars a été proposé le 4 mars 2024, sur le fondement de l'anti-contournement du DMCA, y compris le trafic d'outils de contournement. L'injonction vise tout logiciel qui contourne les protections de Nintendo, et la plainte reprochait aux développeurs d'avoir encouragé les joueurs à se procurer leurs clés [69]. Le montant et le mois (mars 2024) sont vérifiés [70] ; les dates du 26 février et du 4 mars et les fondements ne sont pas revérifiés.
- Ryujinx : le développement s'est arrêté en octobre 2024, après que Nintendo a contacté le développeur principal et lui a proposé un accord ; aucun procès n'a été rapporté [71] (vérifié [70]).
- Dolphin : l'émulateur a été retiré de Steam en mai 2023, après une mise en demeure de Nintendo invoquant le DMCA, adressée à Valve [73] (confiance moyenne, fait ancien).
- Avis DMCA de Nintendo sur GitHub : le dépôt public github/dmca contient 8 fichiers d'avis dont le nom contient « nintendo » en 2023, 28 en 2024, 15 en 2025 et 32 en 2026, le dernier le 12 novembre. Les avis de 2026 qui ont été lus visent des émulateurs Switch (Citron, Eden, Suyu, Yuzu, forks de Ryujinx, Kenji-NX, MeloNX, Sumi) et des firmwares de puces de modification, au titre du contournement. Aucun avis ne cite PKHeX, JKSV, PKSM ni un « save editor », « save manager » ou outil de synchro de sauvegardes [72]. Cette absence a été revérifiée, mais Checkpoint n'a pas été couvert et les avis de The Pokémon Company n'ont pas été lus.

Pour un outil qui ne touche qu'aux sauvegardes, la probabilité d'action est basse, mais une absence de preuve n'est pas une preuve d'absence. Le risque pratique est ailleurs : les émulateurs Switch changent de nom, se scindent et disparaissent, et leurs chemins de sauvegarde avec eux. Un ticket d'EmuDeck signale déjà des dossiers en double, « Eden » et « eden » [6].

**Magasins d'applications.**
- Google Play interdit les apps qui incitent à violer le droit d'auteur. Sa page de propriété intellectuelle ne contient aucune règle propre aux émulateurs et demande de ne pas utiliser les marques d'autrui sans permission [74].
- La règle 4.7 d'Apple autorise les émulateurs de consoles rétro et de PC à proposer des jeux, sous la responsabilité de l'éditeur [79] ; iOS est hors cible.
- Steam : la politique de Valve pour un utilitaire qui synchronise des sauvegardes d'émulateurs n'a pas été étudiée. SaveSync prouve qu'un utilitaire de sauvegarde s'y vend [25] ; le précédent Dolphin concerne un émulateur [73].

**Processeurs et marchands de référence.**
- Stripe classe les « services de sauvegarde et de partage de fichiers », sous la rubrique « services d'hébergement de fichiers », parmi les activités soumises à conditions : un examen renforcé s'applique et Stripe peut refuser. La catégorie n'est pas interdite. Faciliter la violation d'une marque est interdit ; les émulateurs ne sont pas cités [75]. Texte primaire seulement, sans confirmation par un tiers.
- Lemon Squeezy n'accepte plus d'inscriptions depuis le 16 novembre 2026 et s'arrêtera le 31 mars 2027 ; il oriente vers Stripe Managed Payments [76] (vérifié [77]). Selon Tech Startups, Managed Payments ne délivre pas de clés de licence, ne livre pas de fichiers et n'est pas disponible dans tous les pays [77].
- Paddle interdit tout produit qui enfreint, ou permet d'enfreindre, des droits d'auteur, des marques ou les conditions de tiers. Il refuse les dons, le financement participatif et la vente d'accès à une communauté [78]. Paddle est le marchand de référence de 1Retro [32].
- La politique de PayPal n'a pas pu être lue (erreur 403).

**Marques et nom.**
- Dans l'UE, l'article 14 de la directive 2015/2436 permet d'utiliser la marque d'autrui pour désigner ses produits, par exemple pour indiquer la destination d'un produit, si l'usage est conforme aux usages honnêtes [80]. La doctrine américaine de l'usage nominatif n'a pas été lue.
- Le nom « SaveSync » est pris : l'application Steam et son domaine savesync.games [25][26]. GitHub compte 115 dépôts nommés « savesync », dont un homebrew Switch qui synchronise les sauvegardes avec Steam Cloud, sur le même créneau, et 7 petits dépôts « syncsave » [81]. Aucun registre de marques n'a été consulté.

| Risque | Probabilité | Impact | Atténuation |
|---|---|---|---|
| Action de Nintendo contre un outil de sauvegardes seul | basse : aucun précédent trouvé [72] | élevé | ne jamais toucher ROM, BIOS, clés ni firmware ; aucun téléchargement de contenu ; aucun marketing lié au piratage |
| Pression hors procès, sur le modèle de Ryujinx [71] | basse, non démontrée | élevé | profil bas sur les marques Nintendo |
| Chemins cassés par les changements des émulateurs Switch | élevée [72][6] | moyen | catalogue de chemins mis à jour sans nouvelle version de l'app |
| Examen ou refus par le processeur de paiement | moyenne [75] | élevé | décrire le produit comme une synchro de fichiers créés par l'utilisateur ; demander tôt l'accord de deux marchands |
| Perte de Lemon Squeezy | certaine [76] | moyen | choisir Paddle, Polar ou Stripe Managed Payments |
| Lecture large de « permettre une atteinte » chez Paddle ou Stripe | basse à moyenne [78][75] | élevé | aucun lien avec les ROM ; vocabulaire centré sur « vos sauvegardes » |
| Marque de tiers dans le nom, l'icône ou la fiche | moyenne ; basse pour une simple mention de compatibilité [80][74] | moyen | mentions de compatibilité seulement ; recherche de marques avant lancement |
| Nom déjà pris | certaine pour « SaveSync » [25][81] | moyen | nom distinctif |
| Politique de PayPal | inconnue | moyen | à vérifier |

## Enseignements croisés

1. **Le stockage est gratuit, le paiement ne l'est pas (D5 et D1).** Un utilisateur coûte de 0,001 à 0,021 $ par mois en stockage, 0,013 $ tout compris chez Hoard, alors qu'un paiement mensuel de 2 perd de 14 à 31,5 % en frais. La contrainte d'un produit bon marché est la facturation et le support, pas l'hébergement. Cela pousse vers l'achat unique ou l'annuel, et vers le stockage choisi par l'utilisateur.
2. **Vendre l'accès à la synchro convertira mal (D3, D1 et D5).** Aversion à l'abonnement, préférence pour l'open source, multiplication des outils gratuits en 2026 et 0,7 % de conversion chez Hoard pointent dans le même sens. La valeur payante doit être « ça marche partout sans réglage et ça ne perd jamais une progression ». Cet enseignement repose sur une preuve mince : une communauté et un chiffre auto-déclaré.
3. **Le créneau est technique et correspond aux plaintes (D3, D1 et D2).**
   - Les plaintes portent sur les conflits et les écrasements, alors que les concurrents appliquent « le plus récent gagne » ou une résolution à la main.
   - Les consoles portables sans horloge rendent les horodatages faux.
   - La limite d'Android 15 et les émulateurs suspendus rendent la synchro en arrière-plan peu fiable.

   Le différenciateur est donc d'ingénierie : un modèle de conflits qui ne dépend pas de l'horloge, des points d'accroche au lancement et à la fermeture sur chaque plateforme, et un catalogue de chemins. Ludonimbus en revendique déjà une partie (non vérifié) : la fenêtre est courte.
4. **Le segment le plus douloureux est le plus instable juridiquement (D3, D6 et D1).** Les sauvegardes Switch et les portages sont les plus utiles à synchroniser. Or les émulateurs Switch sont ceux que Nintendo vise et ceux qui changent le plus. Il faut les prendre en charge avec agilité, sans les mettre en avant dans le marketing.
5. **Le marché a la taille d'une activité d'appoint (D4 et D5).** À titre illustratif, 2 000 à 25 000 clients à 10 € donneraient de 20 000 à 250 000 € de recettes brutes cumulées, avant frais et TVA (calcul sur hypothèses). C'est l'échelle d'un développeur seul ou d'une petite équipe, pas celle d'un produit financé.
6. **Les canaux restent à choisir (D4 et D6).** Steam pèse peu pour l'émulation, mais un utilitaire de sauvegarde s'y vend. Sur Android, la distribution hors Play Store est courante : 1Retro en APK, ES-DE via Patreon et d'autres boutiques.

## Preuves contraires

Le passage adversarial (red team) était désactivé, réglage par défaut : aucune recherche dédiée de contre-preuves n'a été menée. Trois contre-points sont apparus en chemin et pèsent sur les conclusions :
- l'aversion à l'abonnement ne vient que de 11 lecteurs d'une seule communauté, et 1Retro comme Hoard vendent quand même des abonnements [33][19] ;
- le marché ne croît pas : ventes de Steam Deck en baisse (non vérifié) et installations Flathub sous leur moyenne [55][8] ;
- Ludonimbus, gratuit, revendique déjà les portages recompilés et une gestion des conflits sans horloge [23].

## Recommandations

1. **Décision, pour le brief (alternatives) : construire petit, derrière une porte de validation.** Le marché est une niche, avec une base payante plausible de quelques milliers de clients, de solides outils gratuits et deux concurrents payants qui cherchent à vivre de leurs utilisateurs : Hoard couvre à peine son hébergement, 1Retro ne publie aucun chiffre [18][33] (confiance basse). La porte : une page d'atterrissage avec deux ou trois prix et une liste d'attente, puis un prototype sur deux familles d'appareils, avant tout développement large. Confiance basse à moyenne : la taille du marché repose sur des hypothèses, et la disposition à payer sur peu de voix.
2. **Différenciation, pour le PRD.**
   - Faire de la sûreté des conflits la promesse centrale : ne jamais écraser une progression non envoyée, garder les deux versions, ne pas se fier à l'horloge.
   - Fournir un catalogue de chemins sans réglage qui couvre les émulateurs autonomes et les portages recompilés.
   - Couvrir réellement les consoles portables Android et Linux, où aucun client de Hoard ni de Ludonimbus n'a été trouvé (non vérifié) et où 1Retro est centré sur RetroArch.
   - Sur Android, prévoir des accroches au lancement et à la fermeture des jeux plutôt qu'un service permanent, à cause de la limite de 6 heures.

   Confiance moyenne : les capacités des concurrents viennent surtout de leur propre documentation, et Ludonimbus n'est pas vérifié.
3. **Prix.**
   - Écarter l'abonnement mensuel sous 5 €.
   - Tester un achat unique, avec synchro via le stockage de l'utilisateur (Google Drive, Dropbox, WebDAV), dans une fourchette de 5 à 15 €.
   - Tester en option un hébergement facturé à l'année, de l'ordre de 10 à 20 € par an, ou une offre à vie au stockage plafonné.

   Les repères : SaveSync à 5,99 $ en achat unique, Hoard à 1,99 € par mois, EmuDeck à 3 € par mois, 1Retro de 20 à 100 $ par an et 149 $ à vie. Confiance basse pour les montants (11 commentaires, une communauté). Pour le calcul des frais : haute avec Paddle et Polar (barèmes vérifiés), moyenne avec Stripe (texte primaire seul).
4. **Paiement.** Choisir tôt un marchand de référence et obtenir son accord : Lemon Squeezy ferme ; Paddle et Polar prennent 5 % + 0,50 $ ; Stripe classe la catégorie parmi les activités soumises à conditions. Décrire le produit comme une synchro de fichiers créés par l'utilisateur, sans ROM, sans BIOS et sans clés. Pas de modèle de dons chez Paddle. Vérifier que Managed Payments sait gérer des clés de licence. Confiance moyenne.
5. **Nom et marques, pour le GTM.** Ne pas utiliser « SaveSync », déjà pris (vérifié). Faire une recherche de marques avant de fixer le nom. N'utiliser aucune marque ni logo Nintendo dans le nom, l'icône ou la fiche ; s'en tenir à des mentions de compatibilité, conformes aux usages honnêtes au sens du droit de l'UE. Confiance moyenne pour les faits, basse pour l'interprétation juridique, et aucune lecture du droit américain.
6. **Posture juridique.** Ne jamais toucher aux ROM, BIOS, clés ni firmware ; aucune fonction de téléchargement ; aucun discours lié au piratage ; prendre en charge les émulateurs Switch par le catalogue de chemins, sans les mettre en vitrine. Confiance moyenne : aucune action trouvée contre des outils de sauvegarde, mais c'est une absence de preuve.
7. **Fiches de combat, pour le GTM.**
   - Contre 1Retro : achat unique au lieu de l'abonnement ; émulateurs autonomes et portages au-delà de RetroArch ; save states, avantage à confirmer car la page d'accueil de 1Retro les annonce (confiance basse).
   - Contre Hoard : consoles portables Android et Linux ; portages recompilés, dont la couverture par Hoard n'est pas mesurée (son manifeste en contient au moins un).
   - Contre EmuDeck CloudSync : produit indépendant de la distribution d'émulateurs, sans Patreon, fiabilité des conflits.
   - Contre Syncthing et RetroArch Cloud Sync : aucune configuration, couverture hors RetroArch, conflits sûrs.
   - Contre Ludonimbus : Android, macOS et support ; à réévaluer, le projet évolue chaque jour.

   Confiance moyenne : profils concurrents à source unique pour la plupart.

## Questions ouvertes

1. **Voix des joueurs sur Reddit** (r/SteamDeck, r/SBCGaming, r/EmulationOnAndroid, r/RetroArch), inaccessible à nos outils. Il faudrait une lecture manuelle, un prompt de recherche approfondie lancé dans un outil externe, ou un sondage.
2. **Disposition à payer réelle et prix acceptable.** Il faudrait une page d'atterrissage avec plusieurs prix, des précommandes et un court sondage, dans au moins deux communautés.
3. **Adoption de 1Retro et suivi de Hoard.** Aucun chiffre public pour 1Retro ; ceux de Hoard sont auto-déclarés. Il faudrait suivre chaque mois le fichier FUNDING de Hoard et la page Product Hunt de 1Retro, ou interroger les développeurs.
4. **Émulateurs autonomes sur Android** (Dolphin, Eden et ses forks, DraStic, PPSSPP, NetherSX2) : chemins de sauvegarde, permissions d'accès au stockage, accroches possibles sous la limite d'Android 15. Il faudrait un prototype technique.
5. **Chemins de sauvegarde des portages recompilés** (Ship of Harkinian, 2 Ship 2 Harkinian, Zelda64Recomp, portages de sm64) sur chaque système. Il faudrait lire leur documentation et leur code, et vérifier la licence du catalogue de RecompLauncher.
6. **Taille réelle des sauvegardes** (cartes mémoire PS2 et Dolphin, Switch, PS3), qui fixe le coût des gros utilisateurs. Il faudrait les mesurer.
7. **Tarifs de Backblaze B2 et d'AWS S3**, pour comparer avec R2. Il faudrait lire leurs pages de prix.
8. **Distribution sur Steam et Google Play** : part prélevée, acceptation d'un utilitaire de sauvegardes d'émulateurs. Il faudrait lire la documentation Steamworks et les frais de service de Google Play.
9. **Accord des marchands de référence** (Paddle, Polar, Stripe Managed Payments) pour cette catégorie, et politique de PayPal. Il faudrait une demande préalable ou un ticket au support.
10. **Droit des marques** : doctrine américaine de l'usage nominatif et recherche du nom final dans les registres de l'EUIPO, de l'USPTO et de l'INPI.
11. **Actions de Nintendo ou de The Pokémon Company contre des outils de sauvegarde hors GitHub** (Checkpoint non couvert, avis Pokémon non lus). Il faudrait une recherche ciblée dans la presse juridique.
12. **Hausse de prix et ventes du Steam Deck en 2026** (non vérifiées), et volumes des consoles portables Android et Linux (Retroid, AYN, Anbernic, Miyoo). Il faudrait la boutique de Valve, des déclarations de fabricants et des classements de revendeurs.
13. **Comportement de RetroArch Cloud Sync sous Android** (problèmes de WebDAV et de SSL) et option iCloud Drive. Il faudrait lire le ticket #16847 en entier et le code.

## Annexe des sources

| [n] | Affirmation ou constat | Éditeur | Publication | Consultée | Confiance |
|---|---|---|---|---|---|
| [1] | Fonctionnement de RetroArch Cloud Sync : backends, déclenchement, conflits | [Libretro, documentation](https://docs.libretro.com/guides/retroarch-cloud-sync/) | 2026-08-23 | 2026-12-06 | moyenne (non vérifié) |
| [2] | Dépôt RetroArch : étoiles, 88 tickets « cloud sync », SMB, délai via ES-DE | [GitHub, libretro/RetroArch](https://github.com/libretro/RetroArch/issues?q=%22cloud%20sync%22) | instantané (tickets 2026-09 à 2026-11) | 2026-12-06 | moyenne |
| [3] | EmuDeck CloudSync : fournisseurs, déclenchement, alertes | [EmuDeck, manuel](https://manual.emudeck.com/using-app/10_cloud_saves) | inconnue | 2026-12-06 | moyenne |
| [4] | Paliers Patreon d'EmuDeck, CloudSync au palier EA à 3 € | [EmuDeck, page Patreon](https://www.patreon.com/cw/dragoonDorise) | campagne 2022-01-17, paliers lus en direct | 2026-12-06 | moyenne (non vérifié) |
| [5] | EmuDeck pour Android : synchro CloudSync au lancement, diffusion Patreon | [Retro Handhelds](https://retrohandhelds.gg/emudeck-for-android-just-got-a-new-launcher-and-a-ton-of-upgrades/) | 2026-07-06 | 2026-12-06 | moyenne |
| [6] | EmuDeck : plus de téléchargement avant lancement ; dossiers Eden en double | [GitHub, ticket EmuDeck #1676](https://github.com/dragoonDorise/EmuDeck/issues/1676) | 2026-09-30 | 2026-12-06 | moyenne |
| [7] | RetroDECK : demande de synchro ouverte depuis 2022 | [GitHub, RetroDECK #27](https://github.com/RetroDECK/RetroDECK/issues/27) | 2022-06-10 | 2026-12-06 | moyenne |
| [8] | Installations Flathub (RetroDECK, RetroArch, Dolphin, PCSX2, PPSSPP, Ludusavi), tendance sur 180 jours ; même API interrogée projet par projet, lien donné pour RetroArch | [Flathub, API de statistiques](https://flathub.org/api/v2/stats/org.libretro.RetroArch) | 2026-12-04 | 2026-12-06 | moyenne |
| [9] | decky-cloud-save : rclone, synchro expérimentale, abandon | [GitHub, decky-cloud-save](https://github.com/GedasFX/decky-cloud-save) | dernier push 2025-08-05 | 2026-12-06 | moyenne |
| [10] | Instantané des dépôts : RomM et clients, plugins Decky, ludusavi-manifest, recherche « emulator save sync » (74 dépôts) ; un dépôt par projet, lien donné pour la recherche | [GitHub, API et recherche](https://github.com/search?q=emulator+save+sync&type=repositories) | instantané | 2026-12-06 | moyenne |
| [11] | SDH-GameSync : copie cloud plus récente écrasée | [GitHub, SDH-GameSync #26](https://github.com/AkazaRenn/SDH-GameSync/issues/26) | 2026-09-14 | 2026-12-06 | moyenne |
| [12] | Ludusavi : manifeste de 19 000 jeux, pas d'émulateurs ; comparaison avec GameSave Manager | [GitHub, Ludusavi](https://github.com/mtkennerly/ludusavi) | inconnue | 2026-12-06 | moyenne ; basse pour GameSave Manager |
| [13] | Téléchargements GitHub des portages recompilés et de Ludusavi ; une page de versions par dépôt, lien donné pour Ship of Harkinian | [GitHub, versions publiées](https://github.com/HarbourMasters/Shipwright/releases) | instantané | 2026-12-06 | moyenne |
| [14] | RFC de synchro de RomM : « le plus récent gagne », horloges peu fiables | [GitHub, RomM #2199](https://github.com/rommapp/romm/discussions/2199) | 2025-08-04 (réponses jusqu'au 2026-07-05) | 2026-12-06 | moyenne |
| [15] | RomM sert RetroArch Cloud Sync en WebDAV | [GitHub, RomM PR #3904](https://github.com/rommapp/romm/pull/3904) | 2026-09-24 | 2026-12-06 | moyenne |
| [16] | Hoard : plateformes, synchro à chaque écriture, conflits, historique | [Hoard, site](https://hoard.services/) | inconnue (v1.3.1) | 2026-12-06 | moyenne (registre marketing) |
| [17] | Hoard : émulateurs, déduplication, auto-hébergement, refus des dons | [Hoard, dépôt GitHub](https://github.com/rleeon/hoard) | dernier push 2026-12-05 | 2026-12-06 | moyenne |
| [18] | Hoard : utilisateurs, abonnés, coûts, recettes et frais auto-déclarés | [Hoard, FUNDING.md](https://github.com/rleeon/hoard/blob/HEAD/FUNDING.md) | 2026-11-29 | 2026-12-06 | moyenne (auto-déclaré, non audité) |
| [19] | Prix de Hoard : gratuit 2 Go, Pro 1,99 € par mois | [Hoard, tarifs](https://hoard.services/pricing) | inconnue | 2026-12-06 | moyenne (vérifié par un annuaire peu fiable) |
| [20] | Fiche tierce de Hoard qui confirme plateformes de bureau et prix | [iTechGuides](https://www.itechguides.com/products/hoard/) | mise à jour 2026-11-14 | 2026-12-06 | basse (annuaire monétisé) |
| [21] | Soumission de Hoard sur Hacker News : 1 point | [Hacker News](https://news.ycombinator.com/item?id=50033933) | 2026-10-10 | 2026-12-06 | moyenne |
| [22] | SaveState : plateformes, 31 émulateurs, synchro optionnelle | [GitHub, SaveState](https://github.com/Matteo842/SaveState) | inconnue (push 2026-12-06) | 2026-12-06 | moyenne |
| [23] | Ludonimbus : synchro avant et après lancement, conflits, portages recompilés | [GitHub, Ludonimbus](https://github.com/Shupian0510/Ludonimbus) | inconnue (push 2026-12-05) | 2026-12-06 | moyenne (non vérifié) |
| [24] | EmuSync : plateformes, inactivité, bug de zip | [GitHub, EmuSync](https://github.com/emu-sync/EmuSync) | dernier push 2026-02-23 | 2026-12-06 | moyenne |
| [25] | SaveSync sur Steam : 5,99 $, coop PC via Workshop, 259 évaluations | [Steam, fiche SaveSync](https://store.steampowered.com/app/3832010) | sortie 2025-09-19 | 2026-12-06 | haute pour le nom, la fonction et le prix (vérifiés) ; moyenne pour les évaluations |
| [26] | Fiche tierce de SaveSync, domaine savesync.games | [AlternativeTo](https://alternativeto.net/software/savesync/about/) | 2026-10-23 | 2026-12-06 | moyenne |
| [27] | Recompia répond à une demande de synchro par un guide Syncthing | [GitHub, Recompia PR #676](https://github.com/Dittobyte/Recompia/pull/676) | 2026-11-14 | 2026-12-06 | moyenne |
| [28] | Portage Android de Wind Waker HD : dossier non inscriptible par Syncthing | [GitHub, ZeldaWWHDRecompAndroid #70](https://github.com/GreenNaugahyde/ZeldaWWHDRecompAndroid/issues/70) | 2026-11-04 | 2026-12-06 | moyenne |
| [29] | 1Retro : plateformes annoncées, save states annoncés | [1Retro, accueil](https://1retro.com/) | inconnue | 2026-12-06 | moyenne |
| [30] | 1Retro sur muOS : déclenchement, sauvegardes en jeu, DraStic, save states automatiques | [1Retro, guide muOS](https://1retro.com/getting-started/muos/) | inconnue | 2026-12-06 | moyenne |
| [31] | 1Retro sur Android : service limité à 6 h sous Android 15, « RetroArch first » | [1Retro, guide Android](https://1retro.com/getting-started/android/) | inconnue | 2026-12-06 | moyenne |
| [32] | Prix de 1Retro, offre à vie, Paddle, préavis | [1Retro, tarifs](https://1retro.com/pricing) | inconnue (promotion jusqu'au 4 janvier) | 2026-12-06 | haute pour les offres payantes (vérifié) ; moyenne pour l'offre gratuite et à vie |
| [33] | Article sur 1Retro et commentaires : refus de l'abonnement, réponses du développeur | [Time Extension](https://www.timeextension.com/news/2026/09/i-built-1retro-so-we-would-stop-losing-save-files-this-cloud-sync-for-retro-players-could-be-a-game-changer) | 2026-09-22 (commentaires jusqu'au 2026-11-25) | 2026-12-06 | moyenne |
| [34] | Guide tiers qui confirme les prix payants de 1Retro | [Held Games, guide 1Retro](https://heldgames.com/guides/1retro-cloud-saves) | 2026-11-05 | 2026-12-06 | moyenne |
| [35] | Guide de synchro : Wi-Fi requis par 1Retro, Syncthing-Fork | [Held Games, guide de synchro](https://heldgames.com/guides/sync-saves-across-devices) | 2026-07-18, mis à jour 2026-11-05 | 2026-12-06 | basse (affiliation) |
| [36] | Android 15 : services dataSync limités à 6 h par 24 h en arrière-plan | [Android Developers](https://developer.android.com/develop/background-work/services/fgs/timeout) | inconnue | 2026-12-06 | haute (vérifié) |
| [37] | App Syncthing Android archivée ; Syncthing-Fork, BasicSync, SyncUp | [GitHub, syncthing-android](https://github.com/syncthing/syncthing-android) | instantané (dernier push 2024-12-03) | 2026-12-06 | haute (corroboré par des sources indépendantes) |
| [38] | Syncthing sur les firmwares de consoles portables : intégration et contraintes | [Retro Game Corps](https://retrogamecorps.com/2024/08/11/guide-using-syncthing-with-retro-handhelds/) | 2024-08-11, mis à jour 2025-01-16 | 2026-12-06 | basse (ancienne) |
| [39] | Lemuroid annonce une synchro cloud des sauvegardes | [GitHub, Lemuroid](https://github.com/Swordfish90/Lemuroid) | inconnue (push 2026-11-24) | 2026-12-06 | moyenne |
| [40] | Téléchargements Google Play : Dolphin, Lemuroid, RetroArch et RetroArch Plus ; une fiche par application, lien donné pour Dolphin | [Google Play, fiche Dolphin](https://play.google.com/store/apps/details?id=org.dolphinemu.dolphinemu) | instantané | 2026-12-06 | moyenne |
| [41] | Argosy : synchro bidirectionnelle avec détection des conflits, serveur RomM | [GitHub, Argosy](https://github.com/rommapp/argosy-launcher) | inconnue (push 2026-12-05) | 2026-12-06 | moyenne |
| [42] | Grout : 17 firmwares Linux, couplé à RomM | [GitHub, Grout](https://github.com/rommapp/grout) | inconnue (push 2026-12-04) | 2026-12-06 | moyenne |
| [43] | NeoStation : NeoSync lié à un compte | [GitHub, NeoStation](https://github.com/misobadev/neostation-frontend) | inconnue (push 2026-12-05) | 2026-12-06 | moyenne |
| [44] | Delta Sync : Google Drive ou Dropbox | [Delta, FAQ](https://faq.deltaemulator.com/using-delta/delta-sync) | inconnue | 2026-12-06 | moyenne |
| [45] | Phosphor (ex-SyncBoy) : iCloud, gratuit, 4,7 sur 5 | [App Store, fiche Phosphor](https://apps.apple.com/app/syncboy/id6759676286) | inconnue | 2026-12-06 | moyenne |
| [46] | RetroArch sous Android : « one save behind », SSL, conflits | [GitHub, RetroArch #16847](https://github.com/libretro/RetroArch/issues/16847) | 2024-08-05 (commentaires jusqu'au 2025-06-17) | 2026-12-06 | moyenne |
| [47] | Forum Steam de RetroArch : synchro cassée sans changement, noms de ROM | [Steam Community](https://steamcommunity.com/app/1118310/discussions/0/7735567974669846016) | 2024-03-17 | 2026-12-06 | basse (ancienne) |
| [48] | Commentaires Hacker News : contournements par Syncthing et WebDAV | [Hacker News, recherche Algolia](https://hn.algolia.com/api/v1/search?query=emulator%20save%20sync&tags=comment) | 2014 à 2026-11 | 2026-12-06 | moyenne |
| [49] | Forum libretro : demandes de synchro, contournements par Dropbox | [Forum libretro](https://forums.libretro.com/search?q=cloud%20sync%20saves) | 2014-04 à 2026-11 | 2026-12-06 | moyenne |
| [50] | Android : un émulateur suspendu écrase une sauvegarde récupérée | [GitHub, handheld-launcher #51](https://github.com/sargunv/handheld-launcher/issues/51) | 2026-11-26 | 2026-12-06 | moyenne |
| [51] | Friction du verrou Patreon d'EmuDeck | [GitHub, ticket EmuDeck #1082](https://github.com/dragoonDorise/EmuDeck/issues/1082) | 2023 à 2024 | 2026-12-06 | basse (ancienne) |
| [52] | 1Retro associe chaque sauvegarde à la ROM du même nom | [Lemmy.World](https://lemmy.world/comment/24915032) | vers 2026-06 | 2026-12-06 | basse |
| [53] | Un concurrent présente CloudSync, réservé au Patreon, comme son concurrent direct | [GitHub, slot2sync #235](https://github.com/jIDvDIj/slot2sync/issues/235) | 2026-09-19 | 2026-12-06 | moyenne |
| [54] | IDC : PC portables de jeu livrés de 2022 à 2024 | [GIGAZINE (IDC)](https://gigazine.net/gsc_news/en/20250226-handheld-gaming-shipments) | 2025-02-26 | 2026-12-06 | basse (non vérifié, ancien) |
| [55] | Steam Deck : arrêt du LCD, prix de l'OLED, baisse des ventes | [Notebookcheck (Boiling Steam)](https://www.notebookcheck.net/The-Great-Steam-Deck-Crash-Analysis-shows-how-much-revenue-Valve-may-have-lost.1347906.0.html) | 2026-07-21 (mis à jour 2026-10-05) | 2026-12-06 | basse (non vérifié) |
| [56] | Enquête matérielle Steam : part de SteamOS chez les utilisateurs Linux | [Valve, enquête matérielle Steam](https://store.steampowered.com/hwsurvey/Steam-Hardware-Software-Survey-Welcome-to-Steam?platform=linux) | 2026-11 | 2026-12-06 | moyenne |
| [57] | EmuDeck : étoiles et téléchargements des versions | [GitHub, versions d'EmuDeck](https://github.com/EmuDeck/emudeck-electron/releases) | instantané | 2026-12-06 | moyenne |
| [58] | RetroArch sur Steam : joueurs simultanés | [Steam Charts](https://steamcharts.com/app/1118310) | 2026-12-06 | 2026-12-06 | moyenne |
| [59] | Abonnés des subreddits d'émulation | [subredditstats.com](https://subredditstats.com/r/SteamDeck) | 2023-12 | 2026-12-06 | basse (ancienne) |
| [60] | Bain : joueurs multi-appareils et disposition à payer pour regrouper | [Bain & Company](https://www.bain.com/fr-ca/insights/next-big-disruption-in-video-games-distribution-gaming-report-2024/) | 2024-08-28 | 2026-12-06 | basse (ancienne) |
| [61] | Ayaneo : plus de 20 000 KONKR Pocket Advance vendues | [Notebookcheck (Ayaneo)](https://www.notebookcheck.net/Ayaneo-s-Game-Boy-Advance-remake-has-sold-20-000-units-but-it-s-likely-more.1378018.0.html) | 2026-08-25 | 2026-12-06 | moyenne |
| [62] | Tarifs de Cloudflare R2 et offre gratuite | [Cloudflare, tarifs R2](https://developers.cloudflare.com/r2/pricing/) | 2026-10-30 | 2026-12-06 | moyenne (non vérifié) |
| [63] | Frais de Polar | [Polar, frais](https://polar.sh/docs/merchant-of-record/fees) | inconnue | 2026-12-06 | haute (vérifié) |
| [64] | Frais de Paddle, tarif sur mesure sous 10 $ | [Paddle, tarifs](https://www.paddle.com/pricing) | inconnue | 2026-12-06 | haute (vérifié) |
| [65] | Comparatif tiers qui confirme les frais de Polar et de Paddle | [Flavio Copes](https://flaviocopes.com/payment-providers/polar-vs-paddle/) | prix vérifiés le 2026-11-25 | 2026-12-06 | moyenne |
| [66] | Frais de Stripe en France, Managed Payments | [Stripe, tarifs](https://stripe.com/fr/pricing) | inconnue | 2026-12-06 | moyenne |
| [67] | ES-DE : version Android payante | [ES-DE](https://es-de.org/) | inconnue | 2026-12-06 | moyenne |
| [68] | Resilio Sync : ex-offre Pro désormais gratuite | [Resilio](https://www.resilio.com/sync/) | inconnue | 2026-12-06 | moyenne |
| [69] | Nintendo contre Yuzu : date, fondements, 2,4 M$ | [TorrentFreak](https://torrentfreak.com/?p=247971) | 2024-03-05 | 2026-12-06 | haute pour le montant et le mois (vérifiés) ; moyenne pour les dates précises et les fondements |
| [70] | Confirmation indépendante : accord Yuzu de 2,4 M$, arrêt de Ryujinx | [Engadget](https://www.engadget.com/gaming/nintendo/switch-emulator-ryujinx-is-kaput-after-nintendo-pressure-211524968.html) | 2024-10-01 | 2026-12-06 | haute |
| [71] | Arrêt de Ryujinx après une proposition d'accord de Nintendo | [Nintendo Life](https://www.nintendolife.com/news/2024/10/nintendo-slays-switch-emulator-ryujinx) | 2024-10-01 | 2026-12-06 | haute (vérifié) |
| [72] | Fichiers d'avis DMCA au nom de Nintendo sur GitHub : volumes, cibles des avis lus, absence d'outils de sauvegarde | [GitHub, dépôt github/dmca](https://github.com/github/dmca) | mise à jour continue (dernier avis Nintendo 2026-11-12) | 2026-12-06 | haute (absence revérifiée) |
| [73] | Dolphin retiré de Steam après une mise en demeure de Nintendo | [Dolphin, blog](https://dolphin-emu.org/blog/2023/05/27/dolphin-steam-indefinitely-postponed/) | 2023-05-27 | 2026-12-06 | moyenne (ancienne) |
| [74] | Google Play : propriété intellectuelle et marques | [Google, aide Play Console](https://support.google.com/googleplay/android-developer/answer/9888072) | inconnue | 2026-12-06 | moyenne |
| [75] | Stripe : activités soumises à conditions et interdites | [Stripe, activités restreintes](https://stripe.com/legal/restricted-businesses) | 2026-09-22 | 2026-12-06 | moyenne (texte primaire, non vérifié) |
| [76] | Lemon Squeezy : fermeture des inscriptions, arrêt le 2027-03-31 | [Lemon Squeezy, documentation](https://docs.lemonsqueezy.com/help/getting-started/prohibited-products) | inconnue | 2026-12-06 | haute (vérifié) |
| [77] | Arrêt de Lemon Squeezy et limites de Managed Payments | [Tech Startups](https://techstartups.com/?p=140481) | 2026-11-16 | 2026-12-06 | moyenne |
| [78] | Paddle : produits interdits, refus des dons | [Paddle, centre d'aide](https://www.paddle.com/help/start/intro-to-paddle/what-am-i-not-allowed-to-sell-on-paddle) | inconnue | 2026-12-06 | moyenne |
| [79] | Apple, règle 4.7 sur les émulateurs | [Apple, App Review Guidelines](https://developer.apple.com/app-store/review/guidelines/) | inconnue | 2026-12-06 | moyenne |
| [80] | Directive (UE) 2015/2436, article 14 : usage de la marque d'autrui | [EUR-Lex](https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX:32015L2436) | 2015-12-16 | 2026-12-06 | moyenne (texte primaire) |
| [81] | Dépôts GitHub nommés « savesync » et « syncsave » | [GitHub, recherche de dépôts](https://github.com/search?q=savesync+in%3Aname&type=repositories) | instantané | 2026-12-06 | moyenne |

## Carte de fraîcheur

Calculée par `recon_kit.py staleness` le 2026-12-06, sur les 57 affirmations suivies dans `claims.md`. Fenêtres en mois : prix et fonctions 3, trajectoire et adoption 6, politiques des plateformes 6, sentiment 12, droit 12, taille 18, comportements 24.

**Déjà à revérifier : 13 affirmations.**

| Affirmation | Réf. | Classe | Publication | Revérifier depuis le |
|---|---|---|---|---|
| Directive (UE) 2015/2436, article 14 | [80] | droit | 2015-12 | 2016-12-01 |
| Dolphin retiré de Steam | [73] | droit | 2023-05 | 2024-05-01 |
| Nintendo contre Yuzu, 2,4 M$ | [69] | droit | 2024-03 | 2025-03-01 |
| Friction du verrou Patreon d'EmuDeck | [51] | sentiment | 2024-03 | 2025-03-01 |
| Abonnés des subreddits | [59] | taille | 2023-12 | 2025-06-01 |
| Arrêt de Ryujinx | [71] | droit | 2024-10 | 2025-10-01 |
| RFC de synchro de RomM | [14] | fonctions | 2025-08 | 2025-11-01 |
| RetroArch sous Android : « one save behind » | [46] | sentiment | 2025-06 | 2026-06-01 |
| IDC : PC portables de jeu livrés | [54] | taille | 2025-02 | 2026-08-01 |
| Bain : joueurs multi-appareils | [60] | comportement | 2024-08 | 2026-08-01 |
| EmuDeck pour Android et CloudSync | [5] | fonctions | 2026-07 | 2026-10-01 |
| Fonctionnement de RetroArch Cloud Sync | [1] | fonctions | 2026-08 | 2026-11-01 |
| RomM sert RetroArch Cloud Sync | [15] | fonctions | 2026-09 | 2026-12-01 |

Les textes de loi en vigueur et les événements datés (Yuzu, Ryujinx, Dolphin) ne vieillissent pas comme des faits : les revérifier, c'est chercher des amendements ou de nouvelles affaires. Les données de marché (IDC, Bain, subreddits) et les voix de 2024-2025 sont, elles, vraiment périmées.

**Prochaines échéances.**

| Date | Affirmations |
|---|---|
| 2027-01-01 | Syncthing sur les firmwares [38], prix et ventes du Steam Deck [55], tarifs de R2 [62] |
| 2027-02-01 | Portage Android de Wind Waker HD [28], ventes d'Ayaneo [61] |
| 2027-03-01 | Prix et fonctions des concurrents : EmuDeck [3][4], Hoard [16][17][19], SaveState [22], Ludonimbus [23], SaveSync [25], 1Retro [29][30][31][32], Argosy [41] ; frais de Polar, Paddle et Stripe [63][64][66] ; liste de Stripe [75] ; dépôts « savesync » [81] |
| 2027-05-01 | Chiffres auto-déclarés de Hoard [18], arrêt de Lemon Squeezy [76] |
| 2027-06-01 | Compteurs d'adoption [8][10][13][40][57][58] ; politiques d'Android, de Google Play et de Paddle [36][74][78] |
| 2027-09-01 à 2028-11-01 | Plaintes et voix des joueurs [2][6][33][50], absence d'avis DMCA contre des outils de sauvegarde [72], enquête Steam [56], comportements [27][48] |

La date de revérification calculée la plus ancienne est le 2016-12-01, celle de la directive de 2015. En pratique, les premières échéances utiles tombent début janvier 2027 : le 2027-01-01 pour les ventes du Steam Deck et les tarifs de R2, puis le 4 janvier, fin de la promotion de l'offre à vie de 1Retro. Ludonimbus, qui évolue chaque jour, mérite un suivi plus serré que sa fenêtre de 3 mois. Refresh et Deepen prennent ce travail en charge.
