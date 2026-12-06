# Contrôle sémantique des citations : CIT-semantique-1

- Date : 2026-12-06. Contrôleur en contexte neuf. Une seule question : chaque source citée dit-elle bien ce que le texte lui fait dire ?
- Lu : le rapport en entier, annexe des sources comprise ; les trois fichiers V-*.md en entier ; les digests D1 à D6 par recherches ciblées sur les chiffres, les dates et les sources (pas de lecture intégrale).
- Règles appliquées : un verdict ne repose que sur un digest ou sur une page lue pendant ce contrôle. Le contenu des pages est traité comme une donnée ; aucune page lue ne contenait d'instruction. Reddit n'a pas été consulté et aucun blocage n'a été contourné.
- Aucun fichier existant n'a été modifié. Ce fichier ne cite ni pseudonyme ni lien de profil : les URL de l'annexe qui en contiennent sont désignées par leur numéro.

## Bilan

73 passages contrôlés : 56 concordent, 16 présentent un écart mineur (12 écarts distincts), 1 présente un écart majeur, aucun ne renvoie à une source absente des digests.

L'écart majeur touche les Recommandations : « deux concurrents qui vivent de leurs utilisateurs (1Retro, Hoard) ». Les sources disent le contraire pour Hoard et ne disent rien de tel pour 1Retro.

## Tableau des contrôles

### Résumé exécutif

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [32][31] | « 1Retro (2 à 10 $ par mois, 149 $ à vie) … part de RetroArch » | Page de prix lue en direct : 2, 5 et 10 $ par mois ; offre « Plus for life » à 149 $ jusqu'au 4 janvier. Guide Android : conçu d'abord pour RetroArch (D2-r2 B10). | concorde | aucune ; l'offre à vie reste sans confirmation tierce (V-D1D2 A3) |
| [19][16] | « Hoard (1,99 € par mois) vise le PC et le Steam Deck, sans Android trouvé » | Page de prix lue en direct : Pro à 1,99 € par mois, aucun client Android mentionné. Site : Windows, macOS, Linux, SteamOS (D1-r1 A58). | concorde | aucune |
| [4] | « EmuDeck réserve CloudSync à son Patreon à 3 € par mois » | D5-r2 A1 et A3 : palier « EmuDeck EA » à 3 € (champs de données de la page), CloudSync en tête des avantages exclusifs, palier payant le moins cher qui le donne. En direct : la page ne rend pas les paliers. | concorde | inchangée (non vérifié, V-D1D2 A1) ; non revérifiable en direct |
| [23] | « Ludonimbus, gratuit et vieux de deux semaines, revendique les portages recompilés (non vérifié) » | V-D1D2 A5 : créé le 2026-11-23, licence MIT, 29 étoiles ; plus de 140 jeux recompilés selon son README ; aucune source indépendante. | concorde | aucune |
| [36] | « Android malgré la limite de 6 heures d'Android 15 (vérifié) » | Page lue en direct et V-D1D2 A4 : pour les apps qui ciblent Android 15 ou plus, `dataSync` et `mediaProcessing` sont limités à 6 h par 24 h en arrière-plan ; le compteur repart à zéro au retour au premier plan ; Google conseille WorkManager ou une autre API. | concorde | aucune |
| [62][18] | « 0,001 à 0,021 $ par mois en stockage, 0,013 $ tout compris chez Hoard » | D5-r1 A31 et A32 : R2 à 0,015 $ par Go-mois. FUNDING.md lu en direct : 5,88 $ + 3,35 $ = 9,23 $ pour 716 utilisateurs en novembre, soit 0,013 $. | concorde (calcul) | aucune |
| [63][64] | « paiement mensuel de 2, les frais fixes prennent de 14 à 31 % ; barèmes … vérifiés » | La borne de 14 % vient du barème de Stripe [66], absent de cette citation et non vérifié. Le tableau de D5 (D5-r2) donne 31,5 % au plus. Les pourcentages comprennent la part proportionnelle, pas seulement les frais fixes. | écart mineur | « de 14 % (Stripe, traitement seul, texte primaire [66]) à 31,5 % (Polar, carte hors États-Unis) » ; écrire « frais » et non « frais fixes » |
| [33] | « ce signal vient de 11 lecteurs d'une seule communauté » | D3-r1 A3 : 11 commentateurs distincts, développeur exclu. V-D3D4D5 B2 : aucune autre communauté trouvée. | concorde | aucune |
| [18] | « Hoard ne convertit que 0,7 % de ses utilisateurs » | FUNDING.md lu en direct, daté du 29/11/2026 : 716 utilisateurs, 5 abonnés Pro, soit 0,70 %. | concorde | aucune |
| [69][70][71] | « 2,4 M$ contre Yuzu, arrêt de Ryujinx » | V-D6 C1 : montant et mois (mars 2024) confirmés par Engadget. V-D6 C2 : arrêt après une offre d'accord de Nintendo, confirmé. | concorde | aucune ici (voir la ligne D6 sur les dates) |
| [72] | « 32 avis DMCA sur GitHub en 2026, tous contre des émulateurs Switch ou des firmwares de puces » | D6-r1 A9 : 32 fichiers dont le nom contient « nintendo » en 2026 ; décompte par nom de fichier, pas par lecture de chaque avis. D6-r1 A11, A12 et A14 : les avis lus visent des émulateurs Switch et, le 6 novembre, des firmwares de modchips. V-D6 C3 : la cible « modchips » n'a pas été revérifiée sur une page lue. | écart mineur | « 32 fichiers d'avis au nom de Nintendo en 2026 ; ceux qui ont été lus visent des émulateurs Switch ou des firmwares de puces » ; supprimer « tous » |
| [72] | « Aucun avis ne vise un outil de sauvegarde (vérifié) » | V-D6 C3 : absence non contredite (0 résultat pour PKHeX, PKSM, JKSV, save editor, save manager, save sync) ; Checkpoint non couvert ; avis de The Pokémon Company non lus. | concorde | aucune (les limites figurent en D6) |
| [75] | « Stripe soumet les services de sauvegarde de fichiers à un examen renforcé » | Page lue en direct (version française, mise à jour le 2026-09-22) : « Services de sauvegarde et de partage de fichiers » parmi les activités réglementées ; diligence supplémentaire, refus possible. V-D6 C5 : aucun tiers ne confirme. | concorde | aucune |
| [76][77] | « Lemon Squeezy ferme le 31 mars 2027 (vérifié) » | D6-r2 A1 : la documentation annonce la fin des inscriptions et l'arrêt au 31 mars 2027. V-D6 C4 : vérifié par Tech Startups, qui reprend les annonces de Lemon Squeezy (une seule source en amont). | concorde | aucune |
| [25][26] | « le nom « SaveSync » est déjà pris sur Steam (vérifié) » | V-D6 C6 : nom, nature, application 3832010 et prix confirmés par AlternativeTo. En direct : la fiche Steam est active. | concorde | aucune |
| [25][4][19][32] | « SaveSync à 5,99 $ …, EmuDeck à 3 €…, Hoard à 1,99 €…, 1Retro de 20 à 100 $ par an » | D5-r2 A25 : 5,99 $ sur la boutique américaine (5,89 € servis en direct sur la boutique européenne). D5-r2 A1. Pages de prix de Hoard et de 1Retro lues en direct (20, 50 et 100 $ par an). | concorde | aucune |
| sans [n] | « Sur 57 affirmations porteuses, 12 sont vérifiées par une source indépendante » | Les V-*.md donnent 9 statuts « verified » sur 18 contrôles (A2, A3, A4, B6, C1 à C4, C6), 10 si Paddle et Polar comptent à part ; C1 et C6 sont partiels. Les mentions « vérifié » de [37] et de [48][49] ne viennent d'aucun V-*.md. | écart mineur | « 10 vérifiées par le passage de vérification, dont 2 partiellement ; 2 autres corroborées seulement dans les digests de recherche » ; même correction pour `claims_verified` |

### Recommandations

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [18][33] | « deux concurrents qui vivent de leurs utilisateurs (1Retro, Hoard) » | Hoard, FUNDING.md lu en direct : en novembre, 9,73 $ de recettes Pro pour 9,23 $ de coûts ; total laissé en « ?? » ; aucune mention de rentabilité ni de revenu pour le développeur. Sa page de prix dit qu'il comblera un déficit de sa poche. Sur un paiement de 2,48 $, il reste 1,68 $ ; D5-r1 calcule un coût porté par abonné (environ 1,84 $) supérieur à ce net. 1Retro : le développeur dit chercher à en faire son emploi à plein temps (D3-r1 A11) ; aucun chiffre d'adoption public. | écart majeur | « deux concurrents payants qui cherchent à vivre de leurs utilisateurs : Hoard couvre à peine son hébergement, selon ses propres chiffres [18], et 1Retro ne publie aucun chiffre [33] » ; confiance basse |
| [16][23] | « consoles portables Android et Linux, où Hoard et Ludonimbus sont absents » | D1 : aucun client Android de Hoard trouvé, mention « non vérifié ». V-D1D2 A2 : le silence de la fiche tierce n'est pas une preuve. Ludonimbus tourne sous Linux et sur Steam Deck ; sa présence sur les firmwares de consoles portables n'a pas été cherchée. | écart mineur | « où aucune version de Hoard ni de Ludonimbus n'a été trouvée (non vérifié) » |
| [63][64][66] | « haute pour le calcul des frais, appuyé sur des barèmes vérifiés » | V-D3D4D5 B6 : vérifiés, Paddle 5 % + 0,50 $ et Polar 5 % + 0,50 $ avec 1,5 % de plus hors États-Unis. Non vérifiés : le tarif des premiers membres de Polar et le barème de Stripe, qui fournit les bornes basses (14 %, 6,5 %, 2,75 %). | écart mineur | « haute pour Paddle et Polar ; moyenne pour Stripe (texte primaire seul) » |
| [29][30] | « Contre 1Retro : … save states » | [29], l'accueil de 1Retro, annonce les save states ; les guides [30] ne décrivent que les sauvegardes en jeu (D2). | écart mineur | « save states, annoncés par 1Retro mais absents de ses guides : avantage à confirmer » ; confiance basse |
| [16][17][10] | « Contre Hoard : … portages recompilés » | Hoard détecte plus de 20 000 titres via le manifeste communautaire (D1-r1 A59) ; son dépôt annonce 22 000 jeux et « n'importe quel émulateur » (A63). La fiche tierce cite le manifeste Ludusavi parmi ses intégrations (V-D1D2 A2), et ce manifeste contient déjà au moins un portage recompilé [10]. La couverture des portages par Hoard n'a pas été mesurée. | écart mineur | « portages recompilés (couverture par Hoard non mesurée) » ; confiance basse |
| [64][63] | « Paddle et Polar prennent 5 % + 0,50 $ » | En direct : Paddle, 5 % + 50 ¢ sans frais mensuels ; Polar, formule Starter à 5 % + 50 ¢, avec 1,5 % de plus pour les cartes émises hors des États-Unis. | concorde | aucune |
| [25][26] | « Ne pas utiliser « SaveSync », déjà pris (vérifié) » | V-D6 C6 et fiche Steam lue en direct. | concorde | aucune |

### D1 : PC, Steam Deck et auto-hébergé

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [2] | « Le dépôt compte 14 793 étoiles … 88 tickets » | D1-r1 A9 et A10 : 88 tickets, 14 793 étoiles au 2026-12-06. | concorde | aucune |
| [4] | « palier « EmuDeck EA » à 3 € … continue de marcher sans mises à jour » | D5-r2 A1, A3 et extrait sur l'arrêt du soutien. | concorde | inchangée (non vérifié) |
| [5] | « mise à jour … diffusée aux abonnés Patreon, ajoute une synchro CloudSync automatique au lancement » | V-D1D2 A1 : l'article décrit cette mise à jour et sa diffusion par Patreon. | concorde | aucune |
| [8] | « 555 492 installations Flathub cumulées, dont 13 020 le dernier mois » | D4-r2 A1 : mêmes chiffres (API Flathub, 2026-12-04). | concorde | aucune |
| [16][17] | « une vingtaine d'émulateurs (PCSX2, RPCS3, …) et plus de 20 000 jeux PC » | D5-r1 A25 (dépôt) : une vingtaine d'émulateurs, même liste. D1-r1 A59 : plus de 20 000 titres (le dépôt dit 22 000). | concorde | aucune ; la fiche tierce ne nomme que 14 émulateurs (V-D1D2 A2) |
| [16] | « la version la plus récente gagne et l'autre reste en local ; l'historique n'expire pas » | D1-r1 A61. | concorde | aucune |
| [19][17] | « gratuit avec 2 Go et 3 appareils, Pro à 1,99 € … 100 Go ; … dons refusés » | En direct : 2 Go et 3 appareils ; Pro à 1,99 € par mois, 100 Go, appareils illimités ; auto-hébergement possible ; dons refusés (aussi D5-r1 A22). | concorde | aucune |
| [18] | « 716 utilisateurs dont 5 abonnés Pro …, 9,23 $ de coûts et 9,73 $ de recettes en novembre » | FUNDING.md lu en direct : mêmes chiffres, dans un tableau de juillet à novembre 2026. | concorde | aucune |
| [10] | « RomM (14 606 étoiles) » ; « romm-tender pour Steam Deck (223 étoiles) et RommPS (133 étoiles) » | D2-r1 A51 ; D1-r1 A30 et A54. RommPS vise la PS5 modifiée, ce que le rapport ne dit pas mais ne contredit pas. | concorde | aucune |
| [25][26] | « 5,99 $ …, accès anticipé depuis septembre 2025 … 259 évaluations, positives à 93 % [25] (vérifié [26]) » | [25] concorde : D5-r2 A25, D1-r2 A43 ; en direct, sortie le 19 septembre 2025, accès anticipé, 93 % de 259 évaluations. Mais V-D6 C6 : AlternativeTo confirme le nom, la fonction et le prix (environ 6 $), pas l'accès anticipé, la date ni les évaluations. | écart mineur | limiter « vérifié [26] » au nom, à la fonction et au prix ; le reste à confiance moyenne (Steam seul) |
| [13] | « Ship of Harkinian cumule 2,65 millions … 2 Ship 2 Harkinian 784 000, Zelda64Recomp 421 000, sm64coopdx 1,77 million » | D4-r2 A15 à A18 : 2 652 034 (dont 290 334 pour la version d'octobre 2026), 784 250, 421 390, 1 771 117. | concorde | aucune |
| [8][10][13][40] | (annexe) une seule URL pour les chiffres de plusieurs projets | L'annexe donne une URL unique (dépôt Shipwright pour [13], fiche RetroDECK pour [8], recherche « emulator save sync » pour [10], fiche Lemuroid pour [40]) pour des chiffres tirés d'autres pages : 2 Ship 2 Harkinian, Zelda64Recomp, sm64coopdx et Ludusavi ; RetroArch, Dolphin et PCSX2 ; RomM et plugins Decky ; Dolphin et RetroArch sur Google Play. | écart mineur (traçabilité) | lister les URL individuelles ; confiance inchangée |

### D2 : consoles portables Android et Linux, mobile

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [32] | « gratuit (50 Mo, 5 appareils, 2 versions) ; Basic … 200 Mo ; … Plus à vie 149 $ » | En direct : identique. Gratuit 50 Mo, 5 appareils, 2 sauvegardes par jeu ; Basic 200 Mo ; Plus 1 000 Mo ; Pro 50 Go ; 149 $ jusqu'au 4 janvier ; facturation par Paddle ; « à vie » tant que le service existe, préavis d'au moins trois mois. | concorde | aucune |
| [34] | « Les prix payants sont vérifiés par un guide tiers » ; « l'offre gratuite y est de 20 Mo » | V-D1D2 A3 : prix identiques ; gratuit à 20 Mo ; le guide donne 100 Mo au palier Basic, contre 200 Mo chez l'éditeur. | concorde | aucune ; préciser que les quotas, eux, divergent |
| [31] | « à partir d'Android 15 il ne tourne que pendant 6 heures après la dernière ouverture » | D2-r2 B10 : même formulation chez 1Retro. | concorde | aucune |
| [35] | « 1Retro exige le Wi-Fi, ce qui exclut la Miyoo Mini d'origine » | D2-r1 A15. | concorde | aucune |
| [37][35] | « Syncthing-Fork (… 3 523 étoiles), BasicSync (815) et SyncUp (256) [37][35] (vérifié) » | D2-r1 A19 à A21 : Held Games confirme l'abandon de l'app officielle et le report vers Syncthing-Fork ; dépôt créé le 2025-10-29, 3 523 étoiles. Aucun V-*.md ne contrôle ce point ; BasicSync et SyncUp n'ont qu'une source. | écart mineur | « (abandon et report vers Syncthing-Fork corroborés par [35], hors passage de vérification) » |
| [40] | « Lemuroid (plus de 5 millions de téléchargements sur Google Play) » | D4-r2 A11. | concorde | aucune |
| [33] | « le stockage et la bande passante coûtent, qu'il veut en vivre, … pas de version auto-hébergée » | D2-r1 A11 et D3-r1 A11 : coûts de stockage et de bande passante, projet d'en faire son emploi, auto-hébergement non prévu. | concorde | aucune |

### D3 : voix des utilisateurs

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [48][49] | « Le contournement par un outil générique est vérifié : trois communautés indépendantes » | D3-r2 : environ 13 voix (Hacker News 3, forum libretro 7, GitHub 3), dont 3 récentes ; GitHub n'est pas cité ; aucun V-*.md ne contrôle ce motif. | écart mineur | « corroboré dans trois communautés, surtout par des voix anciennes ; hors passage de vérification » |
| [33] | « 4 rejettent l'abonnement, 5 si l'on compte le refus de dépendre du service » | D3-r1 A3 : 4 rejettent l'abonnement ou réclament un achat unique, un 5e pose une condition. | concorde | aucune |
| [33] | « offre à vie à 149 $, présentée comme la réponse à ceux qui préfèrent payer une fois » | D3-r1 : commentaire du développeur du 2026-11-24, qui propose l'offre à vie à ceux qui préfèrent payer une fois. | concorde | aucune |

### D4 : taille du marché

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [54] | « environ 5,97 millions de PC portables de jeu … 1,485 million en 2024 » | D4-r1 A1 et A3. V-D3D4D5 B3 : non vérifié ; la presse parle de ventes, IDC de livraisons. | concorde | inchangée (basse) |
| [55] | « OLED au moins 789 $, contre 549 $ … jusqu'à -82 % » | D4-r1 A6 ; V-D3D4D5 B4, dont le rapport reprend la nuance. | concorde | inchangée (basse) |
| [56] | « SteamOS pèse 21,66 % des utilisateurs Linux, avec un saut de 13,57 points » | D4-r1 A7. | concorde | aucune |
| [57] | « 304 000 téléchargements en 10 semaines, soit environ 130 000 par mois » | D4-r1 : 303 688 en 10 semaines, soit environ 136 000 par mois ; 130 000 est le rythme de la version précédente (v2.5.0). Le cumul de 6 660 413 est confirmé (A9). | écart mineur | « environ 136 000 par mois (130 000 pour la version précédente) » ; confiance inchangée |
| [8] | « Les 30 derniers jours sont de 7 à 18 % sous la moyenne des 180 jours, sauf Ludusavi » | D4-r2 : de -7,3 % (PCSX2) à -17,5 % (Dolphin) ; Ludusavi à +1,2 %. | concorde | aucune |
| [58] | « RetroArch réunit environ 460 joueurs simultanés en moyenne » | D4-r2 A8 : 460,62 sur 30 jours. | concorde | aucune |
| [40] | « Dolphin dépasse 10 millions …, Lemuroid et RetroArch 5 millions chacun » | D4-r2 A11 à A13. | concorde | aucune |
| [60] | « 70 % des joueurs jouent sur plusieurs appareils » | D4-r1 A13. | concorde | inchangée (basse) |
| [13] | « de 110 000 à 360 000 téléchargements pour la dernière version » | D4-r2 : 114 618 (2 Ship 2 Harkinian), 158 040 (Zelda64Recomp), 290 334 (Ship of Harkinian), 356 947 (sm64coopdx). | concorde | aucune |

### D5 : prix et disposition à payer

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [4] | « 3 € par mois (palier EA), 10 € (palier Fan) » | D5-r2 A1 et A5. | concorde | inchangée (non vérifié) |
| [19] | « annuel « 2 mois offerts », prix non affiché » | En direct : option annuelle avec deux mois offerts, sans prix affiché. | concorde | aucune |
| [64][65] | « Paddle … 5 % + 0,50 $ …, sans frais mensuels, … tarif sur mesure sous 10 $ (vérifié [65]) » | En direct : identique. V-D3D4D5 B6 confirme 5 % + 0,50 $ et l'existence de tarifs sur mesure, pas le seuil de 10 $. | concorde | aucune ; « vérifié » vaut pour le barème |
| [63][65] | « Polar … 4 % + 0,40 $ pour ses premiers membres, et ajoute 1,5 % … hors des États-Unis » | En direct : 5 % + 50 ¢ et 1,5 % de plus confirmés. Le tarif des premiers membres (4 % + 40 ¢) ajoute 0,5 % sur les abonnements et ne vaut que pour les organisations créées avant le 27 mai 2026. | écart mineur | ajouter « plus 0,5 % sur les abonnements, réservé aux organisations créées avant le 27 mai 2026, donc hors de portée d'un nouveau marchand » |
| [66] | « Stripe en France prend 1,5 % + 0,25 € …, Managed Payments ajoute 3,5 % » | D5-r2 A18 et A20. | concorde | inchangée (moyenne) |
| [18] | « paiement Pro d'environ 2,48 $ passé par Polar, 32,26 % prélevés … » | FUNDING.md lu en direct : 2,48 $ brut, 0,18 $ de taxe, 0,62 $ de frais (libellés Stripe), 32,26 % ; Polar est nommé pour la conversion de l'euro en dollar ; l'annuel ramènerait les frais à environ 1 $ au lieu de 6 $. | concorde | aucune |
| [62] | « 0,015 $ par Go et par mois, sans frais de sortie, avec 10 Go … offerts » | D5-r1 A31 et A32 : 10 Go-mois, 1 million d'opérations Class A et 10 millions de Class B offerts. | concorde | inchangée (non vérifié) |
| [32] | « 1Retro la vend environ trois ans de tarif annuel » | 149 $ contre 50 $ par an pour Plus (page lue en direct). | concorde (calcul) | aucune |
| [63][64][66] | « un paiement annuel ou unique n'en perd que 3 à 15 % » | Tableau de D5 sur les mêmes barèmes (D5-r2) : de 2,75 % à 16,5 % (paiement de 5 par Polar, carte hors États-Unis). | écart mineur (calcul) | « de 3 à 16,5 % » |
| [18] | « Sur cinq ans, cela fait de 0,26 à 0,78 $ par utilisateur » | D5-r1 : 60 × 0,0044 $, soit 0,26 $ (R2 seul, profil moyen supposé) ; 60 × 0,013 $, soit 0,78 $ (ratio tout compris de Hoard). | concorde (calcul) | aucune |

### D6 : risques juridiques et de plateforme

| [n] | Passage du rapport (moins de 20 mots) | Ce que dit la source ou le digest | Verdict | Correction de confiance proposée |
|---|---|---|---|---|
| [69][70] | « Le montant et la date sont vérifiés [70] ; les fondements ne sont pas revérifiés » | V-D6 C1 : seuls le montant et le mois (mars 2024) sont confirmés ; ni la date de la plainte (26 février) ni celle du jugement proposé (4 mars). | écart mineur | « le montant et le mois sont vérifiés ; les dates exactes et les fondements ne le sont pas » |
| [71][70] | « Ryujinx : le développement s'est arrêté en octobre 2024 … aucun procès n'a été rapporté » | V-D6 C2 : vérifié ; Engadget relaie l'annonce du projet. | concorde | aucune |
| [72] | « 8 en 2023, 28 en 2024, 15 en 2025 et 32 en 2026, le dernier le 12 novembre » | D6-r1 A9 : mêmes chiffres, mais il s'agit de fichiers dont le nom contient « nintendo ». V-D6 ne les a pas recomptés. | écart mineur | « fichiers d'avis au nom de Nintendo » ; confiance moyenne pour les volumes (haute seulement pour l'absence d'outils de sauvegarde) |
| [75] | « Faciliter la violation d'une marque est interdit ; les émulateurs ne sont pas cités » | En direct : interdit tout produit ou service qui viole ou facilite la violation d'une marque ; les mots émulateur, ROM et contournement n'apparaissent pas. | concorde | aucune |
| [76][77] | « n'accepte plus d'inscriptions depuis le 16 novembre 2026 … oriente vers Stripe Managed Payments » | D6-r2 A1 : fermeture des inscriptions et date d'arrêt. La date du 16 novembre vient de [77] (V-D6 C4). | concorde | aucune ; attribuer la date du 16 novembre à [77] |
| [77] | « Managed Payments ne délivre pas de clés de licence, ne livre pas de fichiers » | V-D6 C4 : mêmes limites, et d'autres. | concorde | aucune |
| [74] | « demande de ne pas utiliser les marques d'autrui sans permission » | D6-r1 A23. | concorde | aucune |
| [81] | « 115 dépôts nommés « savesync », dont un homebrew Switch …, et 7 petits dépôts « syncsave » » | V-D6 C6 : identique. | concorde | aucune |

## Marqueurs non contrôlés

[1], [3], [6], [7], [9], [11], [12], [14], [15], [21], [22], [24], [27], [28], [38], [39], [41] à [47], [50] à [53], [59], [61], [67], [68], [73], [78] à [80]. Ils n'ont été ni comparés aux digests ni relus en direct, faute de budget. Aucun verdict n'est donné à leur sujet.

## Pages contrôlées en direct (9 pages, 10 lectures)

1. 1Retro, tarifs (https://1retro.com/pricing) : concorde avec [32], quotas, offre à vie, Paddle et préavis compris.
2. Hoard, tarifs (https://hoard.services/pricing) : concorde avec [19] ; aucune mention d'Android ; dons refusés ; déficit couvert par le développeur.
3. Hoard, FUNDING.md (dépôt GitHub du projet, URL de l'annexe [18]), lu deux fois : concorde avec [18] ; Polar y est nommé ; rien n'indique que Hoard couvre ses coûts.
4. Paddle, tarifs (https://www.paddle.com/pricing) : concorde avec [64].
5. Polar, frais (https://polar.sh/docs/merchant-of-record/fees) : concorde avec [63], sauf le tarif des premiers membres (0,5 % de plus sur les abonnements, organisations créées avant le 27 mai 2026).
6. Page Patreon d'EmuDeck (URL de l'annexe [4]) : paliers, prix et avantages non rendus ; ni confirmation ni contradiction.
7. Android Developers, délais des services de premier plan (https://developer.android.com/develop/background-work/services/fgs/timeout) : concorde avec [36].
8. Stripe, activités restreintes (https://stripe.com/legal/restricted-businesses ; version française servie, mise à jour le 2026-09-22) : concorde avec [75].
9. Steam, fiche SaveSync (https://store.steampowered.com/app/3832010) : concorde avec [25] ; prix servi en euros (5,89 €), sortie le 19 septembre 2025, accès anticipé, 93 % de 259 évaluations.

## Appels d'outils

22 appels avant la remise du rapport : 1 listage, 2 lectures du rapport, 7 lectures et recherches par Bash dans les V-*.md et les digests, 1 chargement d'outil, 10 lectures web sur 9 pages, 1 écriture. La remise du rapport porte le total à 23, sous le plafond de 25.
