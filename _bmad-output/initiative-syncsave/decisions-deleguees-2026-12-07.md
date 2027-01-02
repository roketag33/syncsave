---
title: "SyncSave — décisions tranchées par délégation"
date: 2026-12-07
status: actif
source: demande de l'utilisateur en chat, le 2026-12-07 : « tranche tout toi-même et go la suite »
---

# Décisions tranchées par délégation

Le 2026-12-07, l'utilisateur a demandé à Claude de trancher lui-même les questions ouvertes et de continuer. Ce registre liste ces décisions. Chacune est marquée `[DÉCISION DÉLÉGUÉE 2026-12-07]` là où elle est reportée. Elle prime sur la question ouverte du PRD correspondante, et l'utilisateur peut la reprendre à tout moment.

Certaines questions ne peuvent pas être tranchées à sa place, parce que ce sont des faits qu'il est seul à connaître ou des actes à son nom. Elles sont listées à la fin, avec ce qui est fait en attendant.

## Produit et vente

| Question | Décision | Pourquoi |
|---|---|---|
| OQ-1 Prix | Licence à 12 € au lancement. Précommande à 9 €, remboursable jusqu'à la livraison. Option hébergée à 12 € par an. Essai de 14 jours. Pas d'offre « à vie » au MVP. | Milieu de la fourchette du brief (5 à 15 €) ; les frais fixes des marchands pèsent trop sous 5 €. |
| UXQ-3 Test de prix | Le même prix pour tous les visiteurs, sans prix tiré au hasard. La page montre deux formules : la licence seule, et la licence avec un an d'hébergement. | Transparence pour le joueur, moins de risque face au droit de la consommation ; la mesure est le passage d'inscrit à précommande. |
| Porte 1 Paiement | **Remplacée le 2026-12-12 : Polar en principal, Paddle en secours** (voir plus bas). Avant : Paddle en principal, Polar en secours : deux marchands de référence, qui gèrent la TVA. Pas Lemon Squeezy, qui ferme le 31 mars 2027. | Recommandation du brief. |
| OQ-3 Canaux de vente | Vente directe sur le site, par le marchand de référence. Pas de boutique d'applications au MVP. Le plugin Decky est gratuit ; la licence s'achète sur le site. | Le moins de commission et de dépendance. |
| OQ-2 Nom | « SyncSave » reste le nom de travail jusqu'à la recherche de marques. Le code ne l'écrit qu'à un endroit, le catalogue de messages. Candidats à vérifier : Resave, Carryover, SaveRelay. | Un nom ne se tranche pas sans la recherche de marques de la porte 1. |
| OQ-8 Portée du prototype | Windows seul, avec Eden et Lichii. La preuve sur console à firmware alternatif va dans E06. | C'est l'usage réel du fondateur. |
| OQ-9 Ambition du MVP | Stockage du joueur au MVP : WebDAV, donc Nextcloud, seulement. Google Drive et Dropbox viennent dans une seconde vague. E09 n'ouvre que si la page montre une demande. E06 commence avec un seul firmware. | Réduit E08, l'epic au plus gros risque d'intégration. |
| OQ-10 Paliers des OKR | Les paliers et les seuils des contre-mesures proposés par le PRD sont retenus. | Ils sont cohérents ; on les revoit après E02. |
| OQ-11 Télémétrie | Rapports anonymes, désactivés par défaut, envoyés seulement avec l'accord explicite du joueur (INV-19). | Respect de la vie privée ; mesure d'OKR-3 à OKR-6. |
| OQ-12 Firmwares de départ | muOS d'abord, KNULLI ensuite. | Les deux plus répandus sur les consoles visées. |
| OQ-13 Liste hors Switch | Celle du PRD : RetroArch, Dolphin, PCSX2, PPSSPP, Ship of Harkinian, 2 Ship 2 Harkinian, Zelda64Recomp. | Dolphin est aussi utilisé par le fondateur. |
| OQ-14 Historique et plafond | Garder les 10 dernières versions et toutes celles de moins de 30 jours. L'option hébergée est plafonnée à 1 Gio par compte. | Les sauvegardes pèsent quelques Mo. |
| OQ-25 Stockage du joueur et roketlab | Accepté : la synchro dépend de roketlab, même avec le stockage du joueur. La promesse devient « vos sauvegardes restent chez vous, et l'export marche toujours ». | Honnête, sans changer l'architecture. |
| OQ-26 Connexion | Confirmé : clé de licence et code d'appairage, aucun mot de passe ni e-mail au MVP. La liste d'attente garde une inscription simple avec consentement, sans double confirmation : ECR-02 est abandonnée sur ce point. L'annonce du lancement demandera un relais d'e-mail, à choisir au lancement. | Pas de relais d'e-mail tiers avant d'en avoir besoin. |
| OQ-30 Licence hors ligne | 30 jours. | Proposition de l'architecture. |
| OQ-24 Signature Windows | Pas de signature au prototype. Signer avant la bêta publique de E04, avec le moyen le moins cher auquel l'utilisateur est éligible. | Un coût seulement quand des joueurs installent. |

## Données et page de présentation

| Question | Décision |
|---|---|
| OQ-15 Données des inscrits | Base légale : le consentement. Aucun tiers, données sur roketlab. Une inscription est gardée au plus 12 mois après le lancement, puis supprimée ; elle est supprimée sur simple demande au contact. Les sauvegardes hébergées sont supprimées 90 jours après la fin de l'option. Ce n'est pas un avis juridique : à faire relire avant l'ouverture publique. |
| UXQ-1 Registre | Vouvoiement en français, tutoiement en espagnol neutre, comme dans le code actuel. |
| UXQ-2 Émulateurs Switch sur la page | Aucun émulateur Switch n'est nommé sur la page publique, ni dans la FAQ, ni dans le sondage. La compatibilité cite RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages ». Le support Switch se voit dans l'application. |
| Inscriptions scriptées | Un champ piège invisible et une limite d'inscriptions par adresse IP, dans le service. Pas de CAPTCHA tiers. |
| Typographie | Le code s'aligne sur DESIGN.md, qui reste la référence. |

## Technique

| Question | Décision |
|---|---|
| OQ-29 MinIO | MinIO Community Edition est archivé depuis février 2026 et ne publie plus d'images officielles : on ne l'utilise pas. Au MVP, le service range les versions avec le pilote fichiers, sur un volume Docker sauvegardé par restic ; ça fait un conteneur de moins sur un processeur déjà chargé. Le pilote S3 reste possible derrière l'interface `BlobStore` (INV-11), avec Garage pour cible s'il le faut plus tard. |
| OQ-7 Test entre appareils | Tests automatiques dans la CI : deux Démons simulés, avec des dossiers séparés, face à un seul Service. Essai manuel : le PC de jeu du fondateur comme premier appareil, la VM Windows de roketlab comme second. |
| OQ-16 à OQ-23 | Les réponses de l'architecture sont retenues : AD-13, AD-15, AD-10, et les spikes nommés pour OQ-17, OQ-19, OQ-20 et OQ-21. |
| OQ-27 Supervision | Pas de nouvelle pile de supervision : GlitchTip et les healthchecks Docker. À revoir si roketlab a déjà une supervision. |
| OQ-28 GlitchTip, en partie | Deux projets : `syncsave-server` et `syncsave-clients`. Le DSN passe par une variable d'environnement facultative ; sans elle, rien n'est envoyé. |
| UXQ-4 à UXQ-10 | Les propositions de l'UX et de l'architecture sont retenues. UXQ-7 : un catalogue embarqué donne le nom des jeux à partir du TitleID ; sinon, le TitleID est montré au joueur pour qu'il confirme. UXQ-9 : pas d'action groupée sur les conflits au MVP, chaque choix reste délibéré. |
| Écarts entre documents | Le PRD l'emporte : 7 états de sauvegarde, que l'architecture reprend. INV-16 admet l'exception bornée de TLS et de la licence hors ligne. |
| Outillage | BMad passe en 7.2.1. |

## Le 2026-12-08 : la V1 sans l'utilisateur

Le 2026-12-08, l'utilisateur a écrit : « je te laisse gérer, la V1 doit être prête sans moi ». Les décisions qui suivent sont marquées `[DÉCISION DÉLÉGUÉE]` avec cette date ; les hypothèses restent marquées `[HYPOTHÈSE : …]` dans leurs tickets, à relire par lui.

| Question | Décision | Pourquoi |
|---|---|---|
| Porte des epics derrière E02 | E03 et E07 n'attendent plus la fin de E02 : leur `after` d'epic devient vide et les dépendances passent au niveau des stories (3.1 après 2.1, 7.1 après 2.3). | La seule story restante de E02, la 2.4, attend le domaine (OQ-4) ; E03 et E07 n'ont besoin que de ce que les stories 2.1 à 2.3 ont construit. |
| E03 en six stories | L'ancienne 3.4 est découpée : RetroArch et l'empreinte des ROM (3.5), Dolphin, PCSX2 et PPSSPP (3.6) ; la 3.4 garde les trois portages et la recette sur appareil neuf de toute la liste, et se construit en dernier. | La 3.4 couvrait tous les émulateurs hors Switch ; les epics qui attendent « 3.4 » attendent ainsi toute la liste. |
| Catalogue signé (3.1) | Construit et testé avec une paire de clés générée par les tests. Sans clé publique de production dans le dépôt, le Démon refuse tout catalogue distant et garde l'embarqué. | La clé privée réelle reste sur le poste du fondateur (AD-09 ; remplacé le 2026-12-22 : dans un environnement GitHub protégé) ; `catalog-tool keygen`, l'ajout de la clé publique et la première publication sont des gestes du fondateur, listés dans le Done when de E03. |
| E07 en quatre stories | L'ancienne 7.2 est découpée. La 7.2 devient la licence seule (jeton signé vérifié hors ligne 30 jours, trois appareils, essai de 14 jours), sans compte marchand. Le paiement prend l'id neuf 7.4, derrière une interface de fournisseur (Paddle principal, Polar secours) testée avec un faux fournisseur. La 7.3 reçoit la conversion des précommandes. Ordre : 7.1, 7.2, 7.4, 7.3. | La licence se construit sans les comptes marchands ; sans fournisseur configuré, l'achat disparaît et le reste marche. La 9.2 attend toujours la 7.2 pour les droits de l'option. |
| Portes de E04, E05, E06 et E08 | Levées comme celles de E03 et E07 : `after` d'epic vide, dépendances au niveau des stories. | Même raison : seule la 2.4 reste dans E02, et elle attend le domaine. |
| E04 en six stories | 4.4 (neuve, construite en premier) pose `apps/desktop` (Tauri v2, TypeScript, React, sous hypothèse) et montre l'état des jeux en pilotant le Démon ; 4.1 porte désormais l'installation et la distribution signée (AD-24), ce qu'attendent E05 et E06 ; 4.2 conflits et restauration ; 4.5 (neuve) la première synchro en moins de 10 minutes ; 4.6 (neuve) réglages, clé et licence ; 4.3 l'accroche des lanceurs. | La 4.1 d'origine mêlait mise en route, installation et distribution ; la distribution est ce dont dépendent les autres epics. |
| E05 sans Steam Deck pour construire | Le spike OQ-20 ne bloque plus : construction et tests avec un Steam simulé (faux événements, faux `~/.steam`). Les deux modes de la porte (bloquante et repli ECR-32) sont construits ; l'essai sur un vrai Deck dira lequel est actif. Nouvelle story 5.3 : sans licence, la récupération à la manette. | L'utilisateur veut la V1 sans lui ; le Deck physique sert au contrôle manuel différé. |
| E06 sans console pour construire | Arborescence muOS simulée, compilation croisée arm64 et armv7, binaire arm64 sous qemu-user en CI. Quatre stories ; 6.1 n'attend plus que RetroArch (3.5) et l'appairage (7.1) ; la distribution signée (4.1) n'est attendue que par 6.4. KNULLI vient après l'essai sous muOS. | Même raison ; une console muOS sert au contrôle manuel différé. |
| E08 en quatre stories | 8.1 Nextcloud par WebDAV, testé contre un serveur WebDAV de test et un conteneur Nextcloud en CI ; 8.3 (neuve) élagage chez le joueur et export sans roketlab ; 8.4 (neuve) connexion du stockage depuis l'espace compte ; 8.2 (Google Drive, Dropbox) gardée en seconde vague, `refined: false`. 8.1 n'attend plus E04, seulement 7.1. | OQ-9 limite le MVP à WebDAV ; les applications OAuth sont des démarches au nom de l'éditeur. |
| Paiement de E07 et story 1.2 | E07 n'attend plus E01 : l'interface de fournisseur naît avec la 7.4, et la 1.2 la réutilisera pour la précommande. | La 1.2 attend toujours la porte 1 ; le paiement de la licence peut être prêt avant. |
| Rythme du catalogue sous veille Linux (3.1, 2026-12-09) | Sous Linux, le rythme de 24 h du catalogue signé se mesure sur CLOCK_BOOTTIME : elle reste monotone et compte la veille. Les autres systèmes gardent l'horloge monotone. Les durées de session ne changent pas. | Un Steam Deck mis en veille entre deux parties n'aurait sinon atteint 24 h d'éveil qu'après plusieurs jours. Aucune horloge murale n'entre en jeu (INV-16). |

## Le 2026-12-12 : décisions de l'utilisateur

L'utilisateur a tranché le 2026-12-12 : « choisis le sous-domaine de roketlab », « pour la vente choisis le mieux » (il vend sous sa micro-entreprise, sans société pour l'instant), « la copie, on peut faire un Drive, débrouille-toi pour que tout marche tout seul ».

| Sujet | Décision | Pourquoi |
|---|---|---|
| OQ-4 Domaine | `https://syncsave.roketlab.duckdns.org` sert la page, `/v1` et `/account` (un seul nom d'hôte, AD-19). `SYNCSAVE_PUBLIC_URL` et la variable de dépôt `SYNCSAVE_SERVICE_URL` prennent cette valeur. | Traefik sert déjà `*.roketlab.duckdns.org` sur roketlab (`transcriptmax.roketlab.duckdns.org`) ; DuckDNS résout tout sous-domaine du nom. Un domaine à soi pourra le remplacer : seule la configuration change. |
| Porte 1 Marchand | **Polar** devient le marchand principal, Paddle le secours. Les deux fournisseurs restent codés derrière la même interface (`internal/server/billing`) ; on bascule par `SYNCSAVE_BILLING_PROVIDER`. Remplace la ligne « Paddle en principal, Polar en secours ». | Vente en micro-entreprise : Polar accepte les personnes seules avec une inscription légère et paie en France par Stripe Connect. Paddle exige une revue du domaine de vente (site en HTTPS, conditions, remboursement et confidentialité au nom exact du vendeur) : un sous-domaine DuckDNS risque le refus. Polar coûte un peu plus cher par vente (environ 4 à 5 % plus 0,40 à 0,50 $ selon les sources de 2026). |
| Identité de l'éditeur | L'éditeur est la micro-entreprise de l'utilisateur. | Reste à lui : nom commercial, SIRET et contact pour les mentions légales (`SYNCSAVE_PUBLISHER`), avant l'ouverture publique. |
| OQ-5 et OQ-6 Copie hors machine | La copie nocturne restic va dans le Google Drive de l'utilisateur, par le dorsal `rclone` de restic (`rclone:gdrive:syncsave-backup`), chiffrée par restic avant de quitter roketlab. takehome n'est plus utilisé. | Aucune seconde machine à tenir ; Google ne voit que des données chiffrées. Une seule action humaine : autoriser rclone sur son Drive une fois (`rclone authorize "drive"`), puis tout tourne seul chaque nuit. |

## Le 2026-12-22 : décision de l'utilisateur

L'utilisateur a répondu « Vas-y » à la proposition d'ouvrir le téléchargement : une page sur le site et la publication d'une première version, avec les deux clés de signature créées sur roketlab. Le même jour, prévenu d'un risque mal présenté, il a choisi (« Oui ») de garder ces clés dans GitHub, avec son accord à chaque version.

| Sujet | Décision | Pourquoi |
|---|---|---|
| Téléchargement et publication | Deux stories de plus dans E04 : 4.7, la page de téléchargement, et 4.8, la publication d'une version signée. | Presque toute la V1 est construite et le site tourne, mais aucun joueur ne peut rien installer. |
| Clés privées de distribution et du catalogue | Elles vivent dans GitHub, dans deux environnements protégés (`release`, `catalog`) qui ne s'ouvrent qu'après l'approbation de l'utilisateur. Remplace « sur le poste du fondateur » (AD-09, AD-24 amendées) et l'accord donné quelques heures plus tôt pour roketlab. | Le fondateur publie sans son PC, dont l'informatique bloque les exécutables compilés. roketlab porte une trentaine de conteneurs, et trois autres projets y ont un accès complet à Docker : une clé y serait prise avec eux. |
| Risque accepté | Qui prend la main sur le compte GitHub de l'utilisateur peut approuver à sa place et signer une fausse mise à jour. | Ce qui le borne : la double authentification du compte, l'approbation à chaque version, un seul job qui reçoit la clé. Une prise de contrôle de roketlab ne permet pas de signer ; elle permettrait encore de servir un faux installateur à une première installation, tant que l'installateur Windows n'est pas signé par un certificat (OQ-24). |
| Clé de secours | Refusée par l'utilisateur (« On reste a 2 ») : une seule clé de distribution et une clé du catalogue. | Deux revues la recommandaient. Risque accepté : si la clé de distribution est perdue ou volée, les appareils installés ne se mettent plus à jour et les joueurs réinstallent à la main. La copie qu'il garde de la clé en est la seule protection. |
| Commande depuis GitHub | Le workflow de publication part à la main, sur `main` seulement, puis attend l'approbation. | Question de la 4.8, tranchée par l'utilisateur. |
| Seconde vague de E08 ouverte | La 8.2 est coupée : 8.2 = chemin OAuth et Google Drive, 8.5 (neuve) = Dropbox. Portées confirmées : `drive.file`, dossier d'application Dropbox. Un fournisseur sans application OAuth reste masqué. `[HYPOTHÈSE]` En stockage OAuth, l'export sans roketlab ne marche que tant que le jeton d'accès court est valable. | L'utilisateur a demandé d'avancer sur plusieurs chantiers à la fois ; la construction passe par de faux serveurs. |
| Android (E10) `[HYPOTHÈSE]` | Cœur Go par gomobile, dossiers par SAF seul, sans accès à tous les fichiers, APK distribué par roketlab avant Google Play, Android 11 au moins. SyncSave demande de fermer l'émulateur avant d'écrire quand il ne peut pas le vérifier, ce qui peut peser sur OKR-3. Le spike 10.1 confirme en CI. **À l'utilisateur :** une console Android pour le contrôle différé, un compte de développeur Android vérifié avant l'annonce. | Choix pris sur documentation, sans console : l'utilisateur a demandé d'avancer sur plusieurs chantiers à la fois. |
| Style du site | « Le voyage » en pixel art : la même partie passe du PC au Steam Deck puis à la console, du soir au matin. Il vaut pour toutes les pages du Service, pas pour les applications (DESIGN.md, section Site ; story 1.5). | L'utilisateur a refusé la première page (« Ta page est nul »), choisi la première de deux directions, refusé ses dessins lisses (« un peu ia »), puis validé le pixel art (« Oui »). |
| Lecture des inscrits | Pas de page privée : l'utilisateur lit la table `waitlist_signups` depuis la console de Portainer (conteneur `syncsave-postgres`). | Proposée et refusée (« Non, ça suffit »). |
| Annonce de la page | La page existe à son adresse, non indexée et sans lien ; `SYNCSAVE_DOWNLOAD_PUBLIC=true` l'annonce. | Les mentions légales sont incomplètes (OQ-31) et l'installateur Windows n'est pas signé par un certificat (OQ-24). |

## Ce qui reste à l'utilisateur

Ce sont des faits qu'il est seul à connaître ou des actes à son nom. Claude ne les invente pas.

| Sujet | Pourquoi c'est à lui | En attendant |
|---|---|---|
| OQ-4 Domaine | Tranché le 2026-12-12 (section ci-dessus). | `syncsave.roketlab.duckdns.org` ; variable de dépôt `SYNCSAVE_SERVICE_URL` créée le 2026-12-12. |
| Identité de l'éditeur | Les mentions légales doivent donner son nom ou sa raison sociale, et un contact (obligation en France). | Éditeur : sa micro-entreprise (2026-12-12). Restent son nom commercial, son SIRET et un contact ; pas d'ouverture publique sans eux. |
| Compte Polar, recherche de marques | Des démarches à son nom (sa micro-entreprise). | Polar retenu le 2026-12-12. La 1.2 se construit en mode test avec le faux fournisseur ; il ouvre le compte Polar (bac à sable puis production) et pose ses clés en secrets Docker. |
| OQ-5 et OQ-6 Copie hors machine | Tranché le 2026-12-12 : son Google Drive (section ci-dessus). | Une seule action : `rclone authorize "drive"` sur son PC, puis coller le jeton dans le secret de `syncsave-backup`. |
| OQ-28 Nom d'hôte de GlitchTip | Il est seul à le connaître. | Le DSN est facultatif. |
| Matériel pour les contrôles manuels | Un Steam Deck, une console sous muOS, un compte Nextcloud, un Windows et un Linux réels : c'est son matériel et ses comptes. | Tout se construit et se teste avec des simulations en CI ; ces essais réels sont notés comme contrôles différés dans les Verify. |
| Signature de l'installateur Windows, applications OAuth Google et Dropbox | Des certificats et des comptes au nom de l'éditeur. | Hors construction : la bêta publique attend le certificat ; les 8.2 et 8.5 se construisent sans ces applications, seul l'essai réel les attend (marche à suivre dans leurs Notes). |
| Clés de signature de la distribution et du catalogue | Tranché le 2026-12-22 : elles vivent dans GitHub, sous son approbation (section ci-dessus). | Claude les crée et ajoute les clés publiques au dépôt. Il lui reste à garder une copie des deux clés privées, car un secret GitHub ne se relit pas, et à vérifier la double authentification de son compte. Le premier catalogue distant n'est pas encore publié. |
| Exception Defender sur ce PC | La politique de son informatique. | `gh` est connecté depuis le 2026-12-12 : la CI se lit par `gh` ; les tests tournent dans la CI. |
| Appareil volé (7.1, revue du 2026-12-09) `[HYPOTHÈSE]` | Choix de produit sur la reprise d'un compte. Aujourd'hui, tout Appareil actif peut retirer tous les autres. Retirer un Appareil ne retire pas ceux qu'il a approuvés. | Rien n'est changé. Deux options à trancher : un Appareil « propriétaire » seul à pouvoir retirer, ou la révocation en cascade des Appareils approuvés par un Appareil retiré. Avant la 7.3 (espace compte web et récupération), un jeton volé pourrait écarter tous les Appareils légitimes. |
| Hypothèses des stories construites | Elles sont prises à sa place, une par une, dans les plans. | À relire : les Implementation Notes et le Review Triage Log de chaque plan, marqués `[HYPOTHÈSE]` (3.1 : publication par `syncsave-server admin publish-catalog`, refus de tout dépôt Git par `keygen`, nouvel essai au bout d'1 h ; 7.1 : 30 codes émis par heure, IPv6 compté par /64, préfixe d'Appareil de 8 caractères). |
| Clé de licence de production (7.2) | La clé privée Ed25519 qui signe les jetons de licence est un secret de l'éditeur. | Le Service refuse de démarrer sans elle. Il la crée par `syncsave-server admin licence keygen --out deploy/roketlab/secrets/licence-signing-key`, la rend lisible par l'image (`chown 65532:65532`), puis ajoute la clé publique à `keys.json` pour que les binaires vérifient le jeton hors ligne. Tant que `keys.json` est vide, le Démon ne connaît que le refus du Service. |
| Clé de stockage de production (8.1) | Elle scelle les identifiants Nextcloud des joueurs ; c'est un secret de son serveur. | Le fichier de développement publié dans le dépôt ne sert qu'aux essais. Il crée 32 octets aléatoires en base64 standard et pointe `SYNCSAVE_STORAGE_KEY_SOURCE` dessus. |
| Licence sous suspension (7.2) `[HYPOTHÈSE]` | Choix de produit. | Un 4ᵉ Appareil ou une licence suspendue garde sa sauvegarde locale, et `syncsave export` lui rend la Tête de chaque jeu ; aucune opération « récupérer » n'écrit dans les dossiers d'émulateur sous suspension (risques sur INV-3, 4, 5 et 7 décrits dans le plan). Un essai expiré ne repart que par `admin licence set --state trial --restart-trial`. Hors ligne, le Démon ne compare aucune heure à `upload_until`. |
| Stockage du joueur (8.1) `[HYPOTHÈSE]` | Choix de sécurité et de produit. | Identifiants scellés en AES-256-GCM par le Service ; l'URL du Nextcloud et l'identifiant restent en clair pour l'affichage ; le Service refuse de démarrer si la clé de stockage est illisible. |
| Bureau (4.4 et 4.2) `[HYPOTHÈSE]` | Choix d'interface. | 4.4 : le statut léger est sondé souvent, l'état complet rarement, sans aucune heure d'appareil (INV-6, INV-16) ; icône de zone de notification neutre ; placement du bouton « Quitter ». 4.2 : les champs de la carte de conflit (appareil, moment relatif) que ni le Démon ni le Service ne remplissent encore ; « Non reprise » gardé en stockage local du bureau. |
| Noms de jeux (3.3) `[HYPOTHÈSE]` | Source et licence des données. | `game_names` exige un catalogue 0.1.0 au moins ; ZWJ et ZWNJ sont refusés dans les noms. La source des noms (et sa licence) reste à choisir avant d'en publier un lot réel. |
| Marchand et page de paiement (7.4) `[HYPOTHÈSE]` | Le choix du marchand, ses comptes et ses clés sont à l'éditeur. | Paddle principal, Polar secours, derrière une interface et un faux fournisseur ; sans fournisseur configuré, rien n'est vendu. Chez Paddle, la page de paiement par défaut doit vivre sur un domaine approuvé et charger Paddle.js, ce que `/buy` (sans script, CSP stricte) ne fait pas : choisir où vit cette page avant l'essai en mode test. Si le Service émet la clé de licence, il doit la produire lui-même, pas la lire dans `custom_data` (modifiable par le navigateur). Autres hypothèses du plan : référence d'achat de 24 h, 30 liens de paiement par adresse et par heure, rétrofacturation ignorée. |
| Lanceurs et `syncsave run` (4.3) `[HYPOTHÈSE]` | Choix d'interface. | L'application compte comme ouverte si elle a lu les lancements depuis moins de 65 s ; un jeu attend le choix au plus 10 min ; fermer la fenêtre de Conflit sans choisir lance le jeu avec la version de cet appareil ; une commande qui ne démarre pas rend 127. |
| Installateur Windows (4.1, revue) `[HYPOTHÈSE]` | Choix d'exploitation. | Si le Démon ne s'arrête pas à la désinstallation ou à la mise à jour, l'installateur force l'arrêt de tout `syncsave.exe` de l'utilisateur, même hors du dossier d'installation, puis abandonne au bout de 20 s. |
| Forks de Ryujinx (3.2) `[HYPOTHÈSE]` | Choix de catalogue. | Fork retenu : Ryubing ; Lichii n'a que la disposition principale ; un fork installé mais jamais utilisé met les jeux Switch du compte en « lancer le jeu une fois », même joués dans Eden (à trancher). |
| Dolphin, PCSX2, PPSSPP (3.6) `[HYPOTHÈSE]` | Choix de catalogue. | Six Adaptateurs et leurs emplacements ; un dossier PPSSPP est une Sauvegarde entière ; seuls les titres Wii `00010000` sont couverts ; la liste de refus refuse désormais les save states (`.sNN`, `.p2s`, `.ppst`, `StateSaves/`…) et les BIOS, y compris à l'envoi par le Service. |
| Élagage chez le joueur (8.3) `[HYPOTHÈSE]` | Choix d'exploitation et de sécurité. | Le Service refuse de joindre un stockage dont une adresse est privée, de bouclage, CGNAT, etc. (E08-REQ-31) : un Nextcloud joint par roketlab sur son réseau local ne sera jamais élagué, et ses archives s'accumulent (une erreur par archive et par passage). Faut-il une liste d'adresses admises côté exploitation ? La course « même contenu revenu pendant une suppression » est corrigée par une revérification du Démon après chaque commit ; une trace des suppressions au Service reste possible si un cas résiduel est observé. Export partiel : code de sortie 1. |
| Console muOS (6.1) `[HYPOTHÈSE]` | Matériel et firmware de l'utilisateur. | Chemins de muOS, marqueur `/opt/muos`, format `.muxzip`, accroche par `mount --bind` devant `/usr/bin/retroarch`, disposition des boutons lue dans `syncsave.conf`. À essayer sur une vraie console : installation, affichage, manette, accroche, reprise de la partie du PC, carte exFAT et deux cartes. |
| Scripts BMad du module `method` | Mise à jour de l'outillage. | Les sous-agents signalent que `_bmad/method/scripts/` est absent ou périmé et proposent `bmad setup` ; tout marche encore, la mise à jour lui revient. |
| Console sans horloge et renouvellement du certificat (6.1, revue) `[HYPOTHÈSE]` | Choix de sécurité et d'exploitation (E06-REQ-24). | Une console à 1970, restée hors ligne plus longtemps que l'intervalle de renouvellement du certificat de roketlab (60 jours avec Let's Encrypt) et dont le binaire est plus ancien que ce renouvellement, ne joint plus le Service, mise à jour comprise : son heure bornée tombe avant le `NotBefore` du nouveau certificat. Deux options : vérifier la chaîne à max(heure bornée, NotBefore), ou un certificat de longue durée sur roketlab. Rien n'est changé en attendant. |
| Délai d'arrêt du Démon à la désinstallation et à la mise à jour Windows (4.1, correctif) `[HYPOTHÈSE]` | Compromis entre attente et fiabilité. | Le crochet NSIS attend jusqu'à 45 s (30 s puis 15 s après `taskkill`) que le Démon libère son fichier avant d'abandonner, au lieu de 20 s. |
| Story 3.4 : emplacements des portages et version du catalogue `[HYPOTHÈSE]` | Faits d'outils tiers non vérifiés sur machine réelle ; politique de version. | Emplacements Windows et Linux, Flatpak, processus et motifs de Ship of Harkinian, 2 Ship 2 Harkinian et Zelda64Recomp ; un Jeu par portage ; tout le dossier forme une Sauvegarde ; Eden et Lichii en disposition XDG de yuzu. Le catalogue embarqué garde `catalog_version` 1 alors que son contenu change (comme en 3.6) : la politique de version reste à décider. |
| Story 7.3 : compte web et clé `[HYPOTHÈSE]` | Choix de produit. | Une clé non rattachée crée un compte actif depuis un Appareil, jamais depuis le navigateur ; une clé rattachée retrouve son compte même remboursée (INV-15) ; une précommande rattachée compte comme conversion ; seules les clés inconnues comptent dans la limite de 10 par heure ; le lien d'accès passe par une page de confirmation ; `syncsave account key` lit la clé sur l'entrée standard ; l'export web ne contient que les Têtes hébergées. |
| Story 7.3, revue : sessions web `[HYPOTHÈSE]` | Choix de sécurité et de produit. | Retirer un Appareil ferme les sessions web ouvertes par ses liens d'accès, sauf celle qui fait le retrait ; une session ouverte par la clé de licence n'est liée à aucun Appareil et reste ouverte ; dix sessions web ouvertes au plus par compte, la onzième ferme la plus ancienne. Restes bas : « don de lien » (quelqu'un envoie son propre lien d'accès à une victime) ; le journal d'accès de Traefik, s'il est activé, garde le `?t=` du lien ; `SYNCSAVE_TRUSTED_PROXIES` doit être réglé sur roketlab, sinon un seul client bloque la saisie de clés pour tous pendant une heure. |
| Story 3.4, revue : dossiers en lien `[HYPOTHÈSE]` | Faits d'outils tiers ; choix de sécurité. | Un dossier nommé `roms`, quelle que soit la casse, n'est jamais un dossier de sauvegarde ; les sauvegardes d'un portage ne sont pas dans des sous-dossiers ; un portage est son propre Jeu. Une écriture à travers un dossier de sauvegarde en lien est refusée hors portages (le suivi complet relève d'une autre story). À prouver sur un vrai Steam Deck, un vrai EmuDeck et une vraie jonction Windows. |
| Story 5.1 : mode Jeu du Steam Deck `[HYPOTHÈSE]` | Faits du client Steam non observés sur un vrai Deck ; choix d'installation. | Le plugin retient un raccourci non-Steam par `CancelGameAction` puis `RunGame`, suit la sortie par `RegisterForAppLifetimeNotifications`, le réveil par `RegisterForOnResumeFromSuspend` ; le nom du jeu vient de `appStore.GetAppOverviewByAppID`. Aucune signature n'est vérifiée sur un vrai Deck : contrôle manuel du fondateur. Le plugin n'installe le Démon dans `~/.local/bin` et son unité systemd utilisateur que si aucun Démon ne répond, aucun verrou n'est tenu et aucune unité n'existe ; l'unité redémarre aussi après une sortie 0 (mise à jour). Un raccourci qui couvre plusieurs Adaptateurs est relié à leur nom de processus commun (`dolphin-emu`) ou à l'alias `retroarch`. Sur muOS, la porte de l'alias `retroarch` ouvre désormais une session de jeu. |
| Story 4.5 : mise en route du bureau `[HYPOTHÈSE]` | Choix de produit ; une action vous revient. | L'application ne demande jamais l'adresse du Service : le Démon la tient de `SYNCSAVE_SERVER_URL` ou de l'adresse posée à la construction. **Action pour vous :** créer sur GitHub la variable de dépôt `SYNCSAVE_SERVICE_URL` (l'adresse publique du Service, après OQ-4) ; sans elle, les paquets construits répondent `invalid_server_url` à la création et à la jonction d'un compte. Le stockage proposé à la mise en route est le seul Service tant que l'écran WebDAV/Nextcloud n'existe pas (4.6/8.4) ; un appareil qui rejoint par code saute l'étape du stockage ; l'événement anonyme `first_sync` (`{schema, event, outcome, duration_ms?, client}`) part une fois, avec accord seulement, sans jeton, borné à 5 s ; « Choisir un autre jeu » demande un nom tapé. |
| Story 5.1, revue : mode de repli de la porte `[HYPOTHÈSE]` | Question ouverte pour vous (INV-3). | Quand Steam ne peut pas retarder le lancement (mode de repli, E05-REQ-20), `prepare` part pendant que le jeu démarre ; seul le contrôle du processus protège l'écriture, et l'émulateur peut ne pas être encore visible. Laissé tel que la story le demande. Alternative : renoncer à `prepare` dans ce mode et laisser `finish` produire un Conflit. Autres choix de la revue : l'horloge système ne sert qu'à raccourcir le délai de `prepare` ; un `~/.local/bin/syncsave` déjà présent sans unité est un Démon à démarrer, jamais remplacé. |
| Story 4.5, revue : sélecteur de dossier et rapport anonyme `[HYPOTHÈSE]` | Faits de plateforme ; vie privée. | Sous Linux, le sélecteur de dossier passe par le portail XDG (`rfd` sans GTK) : sans portail sur le bureau, il ne s'ouvre pas. Le rapport anonyme part avec l'en-tête client réduit à `syncsave` ; le relais voit l'adresse IP de l'appareil, à mentionner dans la politique de confidentialité. |
| Story 6.2 : console hors réseau et extinction `[HYPOTHÈSE]` | Faits de muOS non vérifiés sur une vraie console ; délais. | Délais : écran hors ligne 3 s, extinction bornée à 20 s, message sans Wi-Fi 1 s, maintien de A 800 ms pour trancher. Le script d'arrêt de muOS est `/opt/muos/script/system/halt.sh` (lu dans `halt_script=`) et tourne avant le SIGTERM général ; le `timeout` de busybox existe (deux syntaxes essayées, sinon sans). Le Démon démarre au boot seulement si la console a un compte. L'écran de Conflit de la porte n'a pas de limite de temps, mais chaque appel au Démon y est borné à 5 s. Une session hors réseau ne compte pas « sans intervention ». La date de l'appareil et l'avertissement d'horloge ne s'affichent que si le Service les fournit, ce qu'il ne fait pas encore (E06-REQ-48 différée). |
| Story 8.4 : stockage depuis l'espace compte web `[HYPOTHÈSE]` | Choix de produit et de sécurité. | Sur le web, changer l'adresse du stockage n'est permis (case de confirmation) que si aucune archive n'est gardée dans le stockage connecté, sinon refus `storage_change_unsupported` (règle de la revue de la 8.1, plus stricte que la story). L'état « en erreur » ne vient que d'un 401 signalé par un Démon ou par l'élagage ; une panne passagère n'est pas affichée. 10 tests de connexion échoués par heure et par adresse, puis une heure de blocage. Le Login Flow Nextcloud se poursuit par un bouton « Continuer », sans sondage. Les textes du panneau attendent une relecture UX. |
| Story 6.2, revue : état sur carte FAT `[HYPOTHÈSE]` | Fait de matériel, à vérifier sur une vraie console. | Sur une carte FAT ou exFAT, une coupure pendant le renommage de `state.json` peut ramener l'état précédent : la sauvegarde reste protégée (retrouvée par son empreinte), mais la mesure du délai d'envoi (OKR-4) peut se perdre. Jugé acceptable. |
| Story 5.2 : Deck à la manette `[HYPOTHÈSE]` | API Steam non vérifiées sur un vrai Deck ; choix d'interface. | La modale de Conflit suspend le plafond de 10 s de la porte et reste ouverte jusqu'au choix ou à B ; `resolve` borné à 120 s puis jeu lancé sur la version du Deck. Récents = Sauvegardes des sessions de `status.sessions`, jamais par une date d'appareil. Le réglage « appui simple » vit dans le `localStorage` du CEF de Steam. `onButtonDown`/`onButtonUp`, `onCancelButton` et `TextField` (clavier Steam) supposés se comporter comme documenté. « Commencer » crée le compte sans finir la mise en route du bureau, stockage du Service par défaut. À la porte, la lecture des noms d'émulateurs (5 s au plus) peut s'ajouter après le plafond. |
| Story 8.4, revue : oubli du Login Flow `[HYPOTHÈSE]` | Choix de sécurité. | Le minuteur qui oublie un Login Flow suit l'horloge réelle du Service (20 min) ; fermer la session web oublie son Login Flow, approuvé ou non, et le joueur le relance depuis une nouvelle session. |
| Story 5.3 : licence sur le Deck `[HYPOTHÈSE]` | Règles de licence et d'interface non tranchées. | Jours d'essai calculés sur la dernière heure du Service vue par le Démon (hors ligne, ils peuvent être surestimés). Option hébergée terminée à `hosting_until` (heure du Service), suppression 90 jours plus tard (OQ-15) ; « Renouveler » mène au lien d'achat. « Récupérer mes sauvegardes » = `POST /v1/sync`, pas d'export en archive sur le Deck. Aucune modale ni aucun toast de licence en mode Jeu. « Acheter » absent pour `licence_expired` et `licence_invalid` (une reconnexion les règle), présent pour `licence_device_limit` et `licence_no_upload`. Textes « Remboursée » et « Non vérifiable » provisoires. QR codes par `qrcode-generator` 2.0.4 (MIT) et `jsqr` 1.4.0 (Apache-2.0, tests) ; lecture par téléphone à vérifier sur un vrai Deck. |
| Story 4.6 : réglages, clé, licence suspendue au bureau `[HYPOTHÈSE]` | Règles d'interface et de licence non tranchées ; Rust et NSIS non construits ici. | « Récupérer mes sauvegardes » = synchro, plus « En archive » = export, sans opération nouvelle. Jours d'essai calculés par le Démon sur l'heure du Service (fusion avec la 5.3 : une seule règle). Essai « bientôt terminé » à 3 jours ou moins ; « échec » = problème actif sans interruption pendant 15 min ; « stockage déconnecté » = cause `storage_error` ou `storage_not_connected` ; notifications envoyées fenêtre visible ou non, jamais pour un envoi réussi. Textes Remboursée et Non vérifiable provisoires. Démarrage désactivé sous Windows : marqueur `HKCU\Software\SyncSave\AutostartDisabled` respecté par l'installateur ; revue de suivi : le modèle NSIS de Tauri lance l'ancien désinstalleur sans `/UPDATE` avant une réinstallation, le marqueur survit donc à toute désinstallation, comme le dossier d'état (une réinstallation après désinstallation garde le démarrage coupé ; le joueur le rallume dans les Réglages). Dépendances `tauri-plugin-opener` 2.7.3, `tauri-plugin-notification` 2.8.1, `winreg` 0.56. |
| Story 6.3 : restauration, réglages et licence sur la console `[HYPOTHÈSE]` | Choix d'API, de produit et d'interface. | Route neuve `DELETE /v1/devices/current` (celle de la 7.1 refuse qu'un appareil se retire lui-même). Désappairage permis avec des versions non envoyées : elles restent dans les dossiers et la file, et partiront si la console rejoint le même compte. Jours d'essai : règle commune avec la 5.3 (fin du droit d'envoi du jeton d'essai, dernière heure du Service connue). Réglages dans `console-settings.json` ; langue par défaut celle de `syncsave.conf`, lecture de la langue de muOS reportée. Export par défaut dans `<dossier de l'application>/exports/<n>`. Aide générique sur le save state automatique de RetroArch, à relire sur muOS. ECR-27 s'ouvre une fois à l'ouverture, puis par Réglages > Licence ; l'achat n'est proposé ni pour `licence_expired` ni pour `licence_device_limit`. ECR-44 montre trois versions à la fois. `hosting.ended` pas encore affiché sur la console. |
| Revue des 5.2 et 5.3 : panneau du Deck `[HYPOTHÈSE]` | Choix d'interface. | À la réouverture du menu, le panneau repart du niveau 0 et montre le résultat d'une requête finie menu fermé ; un code de jonction encore valable s'affiche de nouveau et son sondage reprend. Une sauvegarde encore en retard sans écriture, hors émulateur ouvert, est annoncée « un nouvel essai aura lieu ». |
| Story 6.4 : mise à jour signée de la console `[HYPOTHÈSE]` | Distribution non publiée ; matériel non essayé. | Le genre de fichier `muos` étend le manifeste de la 4.1 (un Démon antérieur refuserait un manifeste qui le porte ; sans effet tant qu'aucune clé de distribution n'est publiée). Vérification à chaque démarrage du Démon puis toutes les 24 h d'horloge monotone, Wi-Fi levé : une console souvent redémarrée vérifie plus d'une fois par jour, car garder l'instant d'un démarrage à l'autre exigerait son horloge (INV-16). Script d'init remplacé dans `<app>/../../init/` seulement si ce dossier existe. Clé publique de production manquante : mise à jour désactivée, aucune requête. Restes : l'application console ouverte pendant une installation garde l'adresse de l'ancien Démon jusqu'à sa réouverture ; un binaire signé mais cassé, remis en `syncsave.old`, serait réinstallé à la vérification suivante. |
| Revue des 6.3 et 6.4 : console `[HYPOTHÈSE]` | Choix de sûreté, matériel non essayé. | Un Démon lancé depuis `syncsave.old` (repli après un binaire signé qui ne se lance pas) ne vérifie plus de mise à jour pendant toute la vie de ce processus ; le prochain Démon lancé depuis `syncsave` vérifie de nouveau. Un binaire signé qui démarre puis plante n'a pas de repli. Après un désappairage, le mot de passe d'application Nextcloud reste valable et la console ne l'annonce pas. |

## Le 2026-12-31 : premier essai de l'application de bureau par l'utilisateur

L'utilisateur a trouvé l'interface froide (« elle devrait ressembler au site ») et l'écran des jeux à confirmer incompréhensible pour un joueur.

| Sujet | Décision | Pourquoi |
|---|---|---|
| Style de l'application de bureau | Elle prend le style du site (DESIGN.md 1.4.0). | Demande de l'utilisateur. |
| Thème clair `[HYPOTHÈSE]` | Retiré : l'application est toujours sombre. | Le monde du site n'existe que de nuit et au couchant ; à reprendre si des joueurs demandent un thème clair. |
| Noms de jeux `[HYPOTHÈSE]` | Lus sur l'appareil, dans ce que l'émulateur garde, avant toute base de noms. | Le catalogue ne contient aucun nom et la licence d'une source reste à choisir (3.3) ; la lecture locale marche hors ligne et ne demande rien. La liste de Lichii est un format privé : si elle change, le nom manque, rien d'autre. |
| Jeu sans nom `[HYPOTHÈSE]` | Plus de question quand seul le nom manque. | Le TitleID suffit à l'identité et la sauvegarde part déjà ; la question ne servait à rien. |
| Conflit entre deux émulateurs d'un même PC | Texte propre (« dans deux émulateurs de ce PC ») ; les lignes qu'aucune carte ne connaît ne sont plus montrées. | « Vous avez joué sur deux appareils » était faux ; « inconnu » n'aide aucun choix. |
| Ancienne version sur un appareil neuf `[HYPOTHÈSE]` | Quand un appareil jamais synchronisé tient une version dont descend celle du compte, il reçoit celle du compte sans question ; la sienne va au coffre. | Le Service a déjà ce contenu et sait que l'autre en vient : rien à trancher (INV-3, INV-4 tiennent). Demander serait une question sans objet. |
| Jeux sur disque `[HYPOTHÈSE]` | Reconnus par le nom de leur fichier, étiquettes comprises. | Une image change de contenu d'un format à l'autre (CHD, CUE, PBP). Deux jeux de même nom se rencontrent dans un Conflit, qui garde les deux. |
| Émulateurs abandonnés `[HYPOTHÈSE]` | Pour yuzu, Suyu, Sudachi, Citra et Lime3DS, la sauvegarde d'un jeu que leur successeur a aussi est laissée de côté, et l'application le dit. Elle revient si l'émulateur sert encore : vu ouvert, déjà synchronisé, ou montré par le joueur. | Presque tous leurs joueurs ont migré : ce qui reste est une vieille copie, qui ouvrirait un choix par jeu. |
| Émulateurs portables `[HYPOTHÈSE]` | L'appareil note le dossier d'où un émulateur connu s'ouvre ; ce chemin ne le quitte jamais. | C'est la seule façon de les trouver sans demander un dossier. |
| Jeu Switch jamais lancé `[HYPOTHÈSE]` | Une attente, plus un échec, et seulement pour un jeu que l'émulateur montre. | Un jeu absent de l'appareil n'est pas un problème à signaler. |
| Snes9x compressé `[HYPOTHÈSE]` | Une sauvegarde SNES compressée par RetroArch reste retenue, comme en DS. | Snes9x autonome partage maintenant ces sauvegardes et ne lit pas ce format ; RetroArch ne compresse pas par défaut. |
| Deux formats d'un même jeu `[HYPOTHÈSE]` | Deux émulateurs qui ne partagent pas leurs sauvegardes ont chacun la leur, synchronisée à part ; avant, le second échouait (E02-REQ-32). | La famille est dans la clé : rien ne peut se mélanger. Un échec permanent pour qui joue dans mGBA et dans RetroArch n'aide personne. |
| Changement de dossier `[HYPOTHÈSE]` | Une sauvegarde trouvée ailleurs qu'à la dernière synchro repart sans base : elle est comparée au compte. | Relecture du 2026-12-31 : un disque débranché faisait passer une vieille copie pour la suite, sur tous les appareils. |
| Partie d'une carte mémoire `[HYPOTHÈSE]` | Une carte de plusieurs jeux ne commence pas de nouvelle partie. | Elle viderait tous les jeux de la carte. |
| Fenêtre au repos `[HYPOTHÈSE]` | Fermée depuis 20 secondes et sans rien à dire, la fenêtre est détruite ; la coque lit toutes les 30 secondes le repère `attention` de `GET /v1/launches` et rouvre une fenêtre cachée quand il change. | Mesuré sur le PC de l'utilisateur : 236 Mo de vue web cachée, contre 25 Mo pour le Démon et 28 pour la coque. |
| Disque d'une sauvegarde `[HYPOTHÈSE]` | L'appareil retient le disque où il a vu chaque sauvegarde. Absente alors que son disque est là, elle a été supprimée ; sinon, rien n'est écrit à sa place, et ce qui revient est comparé au compte comme une sauvegarde trouvée. | Une carte sortie laissait un dossier vide : la partie principale devenait la suite d'une autre au retour de la carte. |
| Partie d'un contenu `[HYPOTHÈSE]` | Un dossier où le joueur a ouvert une partie la garde ; seul un dossier trouvé ou déplacé change de partie d'après son contenu, et un contenu inconnu va à la partie principale. | Un jeu qui recommence écrit parfois le même fichier vierge que la première fois. |
| Changement de profil avant l'envoi `[HYPOTHÈSE]` | Ce qui a été joué garde le profil d'avant jusqu'à son envoi ; aucune règle de contenu ne le change. | La première sauvegarde d'une personne partait chez la suivante. |
| Réveil pendant un jeu `[HYPOTHÈSE]` | Rien ne s'ouvre pendant un jeu, même caché, sauf un choix qui bloque un lancement ; le reste est dit à la fin. | « Jouer dans des bonnes conditions. » |
| Moteur arrêté, fenêtre invisible `[HYPOTHÈSE]` | La coque le relance toutes les 30 secondes tant que personne ne voit la fenêtre, et prévient après 5 minutes. | Personne n'est là pour appuyer sur « Relancer ». |
| Démarrage avec la session `[HYPOTHÈSE]` | Aucune fenêtre (`--background`) ; sans zone de notification, elle est réduite. | « Pas qu'il y ait le truc toujours ouvert. » |
| Priorité du Démon `[HYPOTHÈSE]` | Sous la normale, toujours. | Le jeu passe avant une compression ou un envoi. |
| Mise à jour sur PC : recherche `[HYPOTHÈSE]` | Au démarrage du Démon puis toutes les 24 h d'horloge monotone, sans condition de Wi-Fi. Service injoignable ou fichier absent : rien à l'écran, nouvel essai après 15 minutes si le Service n'a pas répondu. Signature, empreinte, version plus ancienne : dites comme quand le joueur demande. | Demande de l'utilisateur, 2026-12-31. Un PC allumé avant son réseau et éteint chaque soir ne verrait jamais une version avec un seul essai par jour. |
| Mise à jour sur PC : installation `[HYPOTHÈSE]` | Toute seule par défaut, réglable. La coque la demande quand la fenêtre est fermée ou réduite, une minute au moins après l'annonce, en deux temps : le fichier, puis l'installation si personne n'a ouvert la fenêtre entre-temps. L'application revient sans fenêtre. | Seule la coque sait si quelqu'un regarde. Une fenêtre ouverte montre le bandeau et rien ne part sans le bouton. |
| Mise à jour pendant un jeu `[HYPOTHÈSE]` | Ni téléchargement ni installation. Un jeu qui démarre coupe le téléchargement, un envoi le met en attente. Ce que le joueur a demandé reprend après le jeu, même réglage coupé. Avant, l'application de bureau s'installait pendant un jeu (5.4). | « Jouer dans des bonnes conditions. » |
| Annonce d'une version `[HYPOTHÈSE]` | Une notification par version, jamais pendant un jeu, fenêtre ouverte ou non. | Demande de l'utilisateur ; l'installation automatique ferme et rouvre l'application, il faut l'avoir dit. |
| Installation qui échoue `[HYPOTHÈSE]` | Dite dans Problèmes ; pas de nouvel essai automatique avant 24 h, le bouton reste. | Ne pas télécharger ni relancer en boucle. |
| Sauvegarde supprimée par le joueur `[HYPOTHÈSE]` | État `behind`, cause `save_removed`, quand le disque où elle a été vue est là : ni échec, ni problème, ni notification, ni attente. Rien n'est réécrit d'office, rien n'est supprimé sur le compte ni ailleurs ; sa base reste, et une sauvegarde remise reprend sans question. Ce qui attendait l'envoi part quand même. Un dossier qui n'a jamais rien contenu est simplement « à jour ». Disque ou carte absents : échec `save_absent`, comme avant. | Prouvé le 2026-12-31 : supprimer un jeu laissait une erreur pour toujours. C'est un geste normal, pas une panne. Limite : un émulateur déplacé sur le même disque, que l'appareil n'a pas encore retrouvé, se lit comme une suppression. |

## Le 2026-12-31 : mise à jour de l'application Android (10.7)

L'utilisateur a demandé que l'application se mette à jour seule, console portable comprise, « avec peut-être un petit bouton ».

| Sujet | Décision | Pourquoi |
|---|---|---|
| Quand l'application s'installe seule `[HYPOTHÈSE]` | Une fois par jour au plus, console au repos et écran éteint, Wi-Fi non compté, batterie pas faible. Écran allumé : seulement sur une pression de « Mettre à jour ». | « Jamais pendant un jeu » : Android ne dit pas de façon sûre qu'un jeu tourne ; un écran éteint, si. |
| Accord demandé une fois `[HYPOTHÈSE]` | L'accord d'installer est demandé à la première pression sur « Mettre à jour », pas à la première ouverture. | Une question de moins au départ, posée quand elle a un sens. |
| Réglage sur non `[HYPOTHÈSE]` | Plus aucune recherche, donc plus de ligne sur l'accueil. Le remettre sur oui cherche aussitôt. | Un seul réglage, sans second bouton « chercher ». |
| Clé Android absente `[HYPOTHÈSE]` | La version est publiée sans Android, avec un avertissement ; une clé fausse ou à moitié réglée arrête tout. | Les autres paquets n'attendent pas ; une mauvaise clé couperait tous les joueurs des mises à jour. |
| Empreinte de la clé dans le dépôt `[HYPOTHÈSE]` | `packaging/keys/android.sha256`, publique, écrite par le script de création. | Refuser une autre clé avant de signer quoi que ce soit. |
| Page de téléchargement `[HYPOTHÈSE]` | Elle propose Android dès qu'une version porte l'APK. La page d'accueil garde « Android : bientôt ». | Il faut une première installation ; l'annonce aux joueurs attend le contrôle sur une vraie console. |
| Passage de la version d'essai à l'officielle | Nouvelle installation et nouvel appairage ; l'essai se désinstalle ensuite. | Autre identifiant et autre clé : pour Android, ce sont deux applications. |

## Le 2027-01-01 : pendant le jeu

L'utilisateur a demandé ce qui arrive si le courant saute pendant une partie, puis accepté l'envoi pendant le jeu. Il a aussi proposé un petit repère à l'écran, « comme Discord », avec un raccourci et un rappel de sauvegarder.

| Sujet | Décision | Pourquoi |
|---|---|---|
| Envoi pendant le jeu `[HYPOTHÈSE]` | Une minute sans changement, au plus un envoi toutes les dix minutes par émulateur ; la fermeture envoie toujours le dernier état. | Une longue partie ne restait que sur le PC jusqu'à la fermeture. Le Service garde chaque version 30 jours : sans limite, une sauvegarde automatique de jeu remplirait le disque. |
| Console muOS `[HYPOTHÈSE]` | Pas concernée pour l'instant. | Peu de mémoire et de batterie ; elle envoie déjà à la fermeture. |
| Repère en jeu `[HYPOTHÈSE]` | Windows seulement, trois secondes, en haut à gauche de la fenêtre du jeu ; « Envoi en cours » quand la réponse tarde. | Linux, Steam Deck et Android attendent. L'envoi prend quelques secondes : sans ce mot, le joueur appuierait de nouveau. |
| Icône de l'application de bureau `[HYPOTHÈSE]` | Le logo du site, sur les trois systèmes. Dans la zone de notification et la barre des menus, le même logo, seul quand tout va bien, avec une pastille d'état sinon. L'image disque du Mac montre un matin du monde du site. | L'utilisateur a demandé que l'application ressemble au site, et l'ancien dessin n'avait rien de commun avec lui. |
| Conflits d'un jeu absent de l'appareil `[HYPOTHÈSE]` | L'application de bureau ne les compte ni ne les montre : ils se tranchent là où le jeu existe. L'installation guidée a « Choisir plus tard », qui la termine sans rien reporter : la fenêtre principale redemande. | Vu le 2027-01-01 sur un Mac neuf : deux choix demandés pour deux « Jeu sans nom ». L'utilisateur : « c'est pas bon ça ». |
| Raccourci `[HYPOTHÈSE]` | Ctrl + Maj + S, E ou F9, ou aucun ; tenu seulement quand un émulateur est au premier plan. | Une courte liste évite une saisie de touches. D'autres logiciels se servent de Ctrl + Maj + S. |
| Rappel `[HYPOTHÈSE]` | Oui par défaut, après 45 minutes jouées sans sauvegarde, une fois par silence. | La veille du PC ne compte pas. Avant de parler, le Démon relit une fois les dossiers, pour voir la première sauvegarde d'un jeu encore inconnu. |
| Choix du joueur `[HYPOTHÈSE]` | Gardés par la fenêtre, comme la langue, et donnés à la coque avec les textes traduits. | La coque ne porte aucun texte, et la fenêtre n'existe pas pendant le jeu. |
| Plein écran exclusif | Le repère peut être caché ; rien n'est tenté. | Passer par-dessus demanderait d'entrer dans le jeu. |

## Le 2027-01-01 : le parcours sur Android

Demande de l'utilisateur : choisir d'abord son joueur, puis son jeu, puis sa sauvegarde, et donner un nom à une sauvegarde qu'on crée.

- [DÉCISION DE L'UTILISATEUR 2027-01-01] « Qui joue ? » s'ouvre toujours à l'ouverture de l'application, même avec un seul joueur.
- [DÉCISION DE L'UTILISATEUR 2027-01-01] Le nom est obligatoire à la création d'une sauvegarde. Le « sans nom à taper » de la 10.6 est levé.
- [DÉCISION DÉLÉGUÉE 2027-01-01] « Jouer » change de sauvegarde puis ouvre l'émulateur, seulement si le dossier contient bien celle qui est choisie (`PlayWith`, `Synced.Refused`). Le changement suit les règles d'AD-25, sans exception. En cas de refus, jouer à celle en place reste possible, par son nom.
- [HYPOTHÈSE : hors ligne, on ne change pas de sauvegarde, même si l'autre est déjà venue sur la console : le choix vaut pour tout le compte, et le moteur le demande au Service.]
- [HYPOTHÈSE : changer de joueur n'impose plus de fermer l'émulateur tout de suite ; « Jouer » le demandera.]
- [HYPOTHÈSE : « Renommer » change les boutons de la page, plutôt que d'ajouter un bouton par ligne ; l'anneau revient sur le dernier jeu lancé.]

## Le 2027-01-01 : le Mac

« Fais le Mac aussi. » [DÉCISION DE L'UTILISATEUR 2027-01-01] : la condition du PRD (attendre une demande constatée) est levée. L'utilisateur a un Mac M3 et fera l'essai réel.

| Sujet | Décision | Pourquoi |
|---|---|---|
| Un fichier pour les deux puces `[HYPOTHÈSE]` | Image disque universelle, macOS 13 ou plus récent. | Personne n'a à connaître sa puce ; Go ne vise plus macOS 12. |
| Signature | Ad hoc, sans compte Apple. La page explique la première ouverture. | Aucun achat ni compte sans l'utilisateur. |
| Installation | Glisser l'icône vers Applications. Ailleurs, ni démarrage automatique ni mise à jour, et un bandeau le dit. | macOS fait tourner une application téléchargée depuis une copie temporaire. |
| État du Démon `[HYPOTHÈSE]` | `~/Library/Application Support/SyncSave`. | L'usage du Mac, et un dossier que le Finder sait ouvrir pour tout enlever. |
| Démarrage avec la session `[HYPOTHÈSE]` | Un agent du joueur (`~/Library/LaunchAgents`), désactivable dans les réglages ; un agent désactivé le reste. | Le réglage natif d'Apple ne permet pas de démarrer sans fenêtre. |
| `⌘Q` `[HYPOTHÈSE]` | Quitte vraiment ; fermer la fenêtre laisse l'icône de la barre des menus. | Un menu « Quitter » qui ne quitte pas tromperait. |
| Retour arrière `[HYPOTHÈSE]` | 90 secondes pour démarrer ; une version en échec ne s'installe plus d'elle-même, le bouton reste. | Ne pas recommencer en boucle. |
| Dossier refusé par macOS `[HYPOTHÈSE]` | Une entrée de Problèmes par émulateur, avec le geste à faire ; les autres émulateurs continuent. | Un refus n'est pas une suppression. |
| Émulateur sans version Mac connue | Il n'est pas proposé, et rien n'est écrit sous lui. | SyncSave ne saurait pas dire s'il tourne (INV-3). |
| Repère pendant le jeu | Pas sur Mac. | Il reste à Windows. |
| Textes | « ce PC » devient « cet appareil » dans l'application de bureau. | La même phrase vaut pour un Mac. |

### Sources des chemins Mac

Lues le 2027-01-01 dans le code de chaque projet, au commit de tête. `AS` est `~/Library/Application Support`.

| Émulateur | Dossier | Processus | Source |
|---|---|---|---|
| RetroArch (tous les cœurs) | `~/Documents/RetroArch`, sinon `AS/RetroArch` ; réglages dans `AS/RetroArch/config` | `RetroArch` | libretro/RetroArch@8305e959, `frontend/drivers/platform_darwin.m` |
| Ryujinx (Ryubing) | `AS/Ryujinx`, sinon `~/.config/Ryujinx` | `Ryujinx` | Ryubing@a33bbeea, `AppDataManager.cs` |
| Eden | `~/.local/share/eden` | `eden` | eden@b0af4917, `src/common/fs/path_util.cpp` |
| Eglantine | `~/.local/share/eglantine` | `eglantine` | Eglantine@0ec41f25, `path_util.cpp` |
| Lichii | `~/.local/share/lichii` | `lichii` | Lichii@5970766a, `path_util.cpp` |
| Dolphin (GC et Wii) | `AS/Dolphin` | `DolphinQt` | dolphin@c0e9ed32, `Common/CommonPaths.h`, `UICommon.cpp` |
| PCSX2 | `AS/PCSX2` | `PCSX2` | pcsx2@2e19051c, `pcsx2/Pcsx2Config.cpp` |
| PPSSPP | `~/.config/ppsspp` | `PPSSPPSDL`, `PPSSPPGold` | ppsspp@ab9a0346, `DarwinFileSystemServices.mm`, `Core/Util/PathUtil.cpp` |
| DuckStation | `AS/DuckStation` | `DuckStation` | duckstation@1d5b5202, `src/core/core.cpp`, `settings.cpp` |
| mGBA | `~/.config/mgba` | `mGBA`, `mgba` | mgba@d9d43713, `src/core/config.c` |
| melonDS | `~/Library/Preferences/melonDS` | `melonDS` | melonDS@068ef390, `qt_sdl/main.cpp` |
| Azahar | `~/.local/share/azahar-emu`, sinon `AS/Azahar` | `azahar` | azahar@8c0a86e5, `file_util.cpp` |
| Lime3DS | `~/.local/share/lime3ds-emu`, sinon `AS/Lime3DS` | `lime3ds` | lime3ds-archive@c9dbb5bb, `file_util.cpp` |
| Cemu | `AS/Cemu` | `Cemu` | Cemu@f1e764ea, `CemuApp.cpp` |
| RPCS3 | `AS/rpcs3` | `rpcs3` | rpcs3@726ef095, `Utilities/File.cpp`, `Emu/vfs_config.h` |
| Vita3K | `AS/Vita3K/Vita3K/fs`, ou son parent s'il a des données | `Vita3K` | Vita3K@22790fda, `app_init.cpp` |
| shadPS4 | `AS/shadPS4` | `shadps4`, `shadPS4QtLauncher` | shadPS4@272a31ba, `path_util.cpp` |
| Snes9x | `AS/Snes9x/SRAMs` | `Snes9x` | snes9x@e466fef5, `macosx/mac-file.mm` |
| VisualBoyAdvance-M | `AS/visualboyadvance-m` | `visualboyadvance-m` | v2.2.3, `src/wx/wxvbam.cpp` |
| Ship of Harkinian | `AS/com.shipofharkinian.soh` | `soh` | Shipwright@101b57f9, `soh/macosx/Info.plist.in` |
| 2 Ship 2 Harkinian | `AS/com.2ship2harkinian.2s2h` | `2s2h` | 2ship2harkinian@abc661fb, `mm/macosx/Info.plist.in` |
| Zelda64Recomp | `AS/Zelda64Recompiled` | `Zelda64Recompiled` | Zelda64Recomp@b65c482e, `src/game/config.cpp` |

Laissés de côté, faute de source sûre : yuzu, Sudachi, Suyu, Citron et Citra (dépôts supprimés ou bloqués) ; RetroArch de l'App Store (bac à sable, chemin non vérifié) ; OpenEmu (il faudrait une fiche par cœur). Limites connues : un dossier choisi dans PPSSPP ou Snes9x est gardé dans les préférences de macOS, que SyncSave ne lit pas ; la prochaine version de VisualBoyAdvance-M passera dans un bac à sable, et sa fiche sera à revoir ; DuckStation portable, qui range ses données dans l'application, n'est pas trouvé.

## Le 2027-01-01 : le joueur, le jeu, la sauvegarde (bureau)

Demande de l'utilisateur : « quand tu lances, tu devrais d'abord choisir ton profil, ensuite choisir ton jeu et après choisir ta sauvegarde, dans cet ordre-là », et donner un nom à une sauvegarde dès sa création. Sa décision du même jour : « Qui joue ? » s'ouvre toujours, même avec un seul joueur.

| Sujet | Décision | Pourquoi |
|---|---|---|
| Date et appareil d'une sauvegarde | Le Service les donne avec la Tête (`head_info`). | Le Démon ne les connaissait pas ; une requête par sauvegarde aurait été trop. Tant que le Service n'est pas à jour, l'écran ne montre pas de date. |
| Une sauvegarde reprise de l'historique | Elle garde la date où elle a été faite, pas celle de la reprise. | C'est la progression que le joueur reconnaît. |
| Couleur des joueurs | Le rang du Service, les archivés comptés. | Un nom ou un archivage ne change pas la couleur des autres. |
| Créer un joueur `[HYPOTHÈSE]` | Il rejoint le feu et reçoit le focus ; il ne joue qu'une fois choisi. | On peut ajouter toute la famille sans changer les sauvegardes en place. |
| Fin de l'installation guidée `[HYPOTHÈSE]` | « Voir mes jeux » ouvre « Qui joue ? » ; « Ajouter un appareil » ouvre les appareils. | Sur un second appareil, il faut dire qui y joue. |
| Nom des appareils `[HYPOTHÈSE]` | « sur Retroid », sans article ; « sur ce PC » ou « sur ce Mac » pour celui-ci. | L'application ne connaît pas le genre d'un nom choisi par le joueur. |
| En-tête | Le joueur prend la place du dessin du campement ; les émulateurs et la dernière activité quittent la liste. | La maquette du 2027-01-01. Les émulateurs restent avec l'historique. |

## Le 2027-01-01 : l'étagère de l'application de bureau

| Sujet | Décision | Pourquoi |
|---|---|---|
| Ordre des jeux `[HYPOTHÈSE]` | Le dernier joué et sa console d'abord, puis par console et par nom, fixé à l'ouverture. | Une étagère rangée par date change de place chaque jour ; on retrouve un jeu parce qu'il ne bouge pas. |
| Entrée sur un jeu `[HYPOTHÈSE]` | Mène à « Jouer », ne lance pas. | Le joueur voit quelle sauvegarde s'ouvrira avant de lancer. |
| Prendre une sauvegarde | Ne change rien avant « Jouer » ou « Choisir sans jouer ». | Regarder ne doit rien déplacer. |
| « Un jeu manque ? » `[HYPOTHÈSE]` | Une silhouette au bout de la planche, comme « Nouveau joueur » autour du feu. | La place où l'on cherche le jeu absent. |
| Recherche `[HYPOTHÈSE]` | À partir de 13 jeux. | En dessous, tout se voit en un ou deux gestes. |
| Place de la question des jaquettes `[HYPOTHÈSE]` | Sous « Jouer », jamais dans une fenêtre. | Ni l'étagère ni « Jouer » ne bougent ; rien n'attend la réponse. |
| Jaquette qui arrive `[HYPOTHÈSE]` | La boîte se loge dans la place de la cartouche ; sa vraie largeur vient au prochain passage. | Rien ne glisse sous la main. |
| « Synchroniser maintenant » | Touche secondaire ; un dessin seul sous 1 200 px. | L'action de l'écran est « Jouer ». |
| Couleurs des supports | Propres à l'application, sans signe ni teinte d'une marque. | Aucun logo ni jaquette : demande de l'utilisateur. |

## Le 2027-01-01 : place au jeu (bureau)

| Sujet | Décision | Pourquoi |
|---|---|---|
| Quand la fenêtre s'efface | Quand l'émulateur montre sa fenêtre (Windows, Mac) ou tourne depuis 2 s (Linux), pas avant. | Un échec ne cache rien ; sous Windows, seule l'application au premier plan peut le céder. |
| Attente `[HYPOTHÈSE]` | 15 s pour démarrer, 60 s pour montrer une fenêtre ; ensuite un message, et la fenêtre reste. | Un gros émulateur est lent au premier lancement. |
| Retour à l'étagère `[HYPOTHÈSE]` | Oui par défaut, réglable, gardé par la fenêtre comme la langue. | L'utilisateur voit l'étagère comme un « Netflix du jeu ». |
| Repos pendant le jeu | La vue web se ferme seule dans la minute ; à défaut, la coque la ferme après 75 s. | macOS fige la page d'une fenêtre cachée : elle ne demande jamais à partir. Vu en CI le 2027-01-01, aussi après un démarrage avec la session, où ce n'est pas corrigé. |
| Fin du jeu | Le système réveille la coque ; aucun regard de plus pendant le jeu. | Jouer dans de bonnes conditions. |
| Autre émulateur ouvert | Windows : la liste des processus, tout de suite. Mac et Linux : le Démon, à son prochain tour (5 s), une fois la sauvegarde traitée, 20 s au plus. | Seul le Démon connaît les noms des émulateurs, et il ne les donne que sous Windows. |
| Veille `[HYPOTHÈSE]` | Pas de retour après deux heures de veille cumulées pendant le jeu, comptées sur des horloges monotones. | Une fenêtre qui surgit le lendemain surprend (INV-16). |
| Émulateur qui se relance lui-même `[HYPOTHÈSE]` | Pas de retour. | Rien ne relie sûrement le nouveau programme au premier. |

## Le 2027-01-01 : installation et mise à jour sûres sous Windows

| Sujet | Décision | Pourquoi |
|---|---|---|
| Fichier tenu par un autre programme | L'installateur silencieux attend 30 secondes avant de rien fermer, puis abandonne. | Le contrôle de Tauri fermait tout programme qui lisait le fichier, ou abandonnait aussitôt. |
| Abandon après la fermeture | Les fichiers d'avant reviennent et l'application repart comme elle était. | La synchro s'arrêtait sans rien dire jusqu'à la session suivante. |
| Nouvel essai automatique `[HYPOTHÈSE]` | Trois heures de fonctionnement après un échec, jamais pendant un jeu ; le bouton reste disponible. | Ne pas fermer l'application en boucle. À 24 heures, un PC éteint chaque soir ne réessaierait jamais. |
| « Ignorer » dans l'installateur lancé à la main `[HYPOTHÈSE]` | Retiré de la question de NSIS sur un fichier qui ne s'écrit pas. | Il laisserait l'application et le Démon dans deux versions. |
| Repère : fenêtre de devant | La fenêtre devant au moment où la nouvelle arrive, pas celle que la nouvelle désigne. | Windows annonce parfois une ancienne fenêtre après coup : le raccourci était rendu en plein jeu. |

## Le 2027-01-01 : l'étagère

Décision de l'utilisateur : « un peu comme un Netflix du jeu » : on choisit son joueur, puis un jeu parmi les siens, rangés par console, puis la sauvegarde, et « Jouer » ouvre ce jeu-là. Elle fait partie de la 0.5.0, qui l'attend. Règles : AD-26.

| Sujet | Décision | Pourquoi |
|---|---|---|
| Où vont les recettes | Dans le code, pas au catalogue. | Les 0.3.0 et 0.4.0 publiées refusent tout champ inconnu (`DisallowUnknownFields`) : elles perdraient le catalogue. Même raison pour le nom des consoles. |
| Id de l'image | Dans la requête (`?image_id=`), pas dans le chemin. | Le contrat n'a pas de paramètre de chemin et la coquille ne laisse passer que des chemins fixes. |
| Jaquettes | Demande de l'utilisateur : celles qu'il a déjà par un autre lanceur, en premier. Boxshelf, ES-DE et RetroArch. | Le nom du fichier du jeu suffit à les trouver. Sources : `USERGUIDE.md` d'ES-DE, « ROMs, Playlists, and Thumbnails » de docs.libretro.com ; pour Boxshelf, les noms de dossiers donnés avec la demande (non vérifiés par nous), son code (GPL-3.0) n'a pas été ouvert. |
| LaunchBox et Playnite | Laissés de côté. | LaunchBox nomme ses images par le titre du jeu, Playnite par un identifiant de sa base : il faudrait deviner ou lire leur base. |
| WebP | Lu, par `golang.org/x/image`. | Déjà une dépendance (les textes des consoles), en Go seul. |
| Image du disque | Pas exposée. | L'écran n'en a pas l'usage. |
| Options `-b`, `-batch`, `--no-gui` `[HYPOTHÈSE]` | Pas passées. | Elles changent ce que fait l'émulateur à la fin du jeu ; les réglages du joueur restent les siens. |
| shadPS4 `[HYPOTHÈSE]` | Pas de recette. | Rien ne dit sûrement quel dossier de jeu va avec la sauvegarde. |
| Plusieurs émulateurs pour une sauvegarde `[HYPOTHÈSE]` | Le jeu porte celui qui sait l'ouvrir directement, sinon le premier. | Le joueur attend son jeu. |
| Deux copies d'un jeu `[HYPOTHÈSE]` | L'émulateur s'ouvre sur sa liste. | Rien ne dit laquelle il joue. |
| Progression faite ailleurs et pas arrivée `[HYPOTHÈSE]` | Le jeu ne s'ouvre pas (`failed`), on peut réessayer. | Jouer sur l'ancienne créerait un choix à faire ensuite. |
| Conflit remis à plus tard | Le jeu s'ouvre sur la sauvegarde de l'appareil. | INV-18. |
| Ticket d'une ROM Switch | Pas lu, même son nom. | Il porte une clé ; on reste loin de tout ce qui y touche. Le titre vient de la liste de l'émulateur ou du nom du fichier. |
| Eglantine | `-g <jeu>` | Eglantine@0ec41f25, `launch_params.cpp` (`-g`), `main_window.cpp` : la ligne de commande et la liste appellent toutes deux `BootGame` avec les mêmes paramètres. |
| Citron, Sudachi, Suyu, yuzu, Citra | Pas de recette. | Source officielle non lue. |
| PCSX2, carte mémoire de Dolphin | Pas de recette. | La sauvegarde est une carte de plusieurs jeux : il n'y a pas un jeu à ouvrir. |

### Sources des recettes (lues le 2027-01-01, branche principale de chaque dépôt)

| Émulateur | Ligne de commande | Preuve que la sauvegarde est la même |
|---|---|---|
| melonDS | `melonDS <rom>` | `qt_sdl/main.cpp`, `CLI.cpp`, `Window.cpp` (`preloadROMs`), `EmuInstance.cpp` (`loadROM` nomme la sauvegarde) |
| mGBA | `mGBA <rom>` | `platform/qt/Window.cpp` (`argumentsPassed` appelle `loadGame`) |
| VisualBoyAdvance-M | `visualboyadvance-m <rom>` | `wx/wxvbam.cpp`, `wx/panel.cpp` (`pending_load`, comme son menu) |
| DuckStation | `duckstation-qt -- <disque>` | `duckstation-qt/qthost.cpp` |
| Dolphin | `Dolphin -e <disque>` | `UICommon/CommandLineParse.cpp`, `DolphinQt/Main.cpp` (`BootParameters::GenerateFromFile`) |
| PPSSPP | `PPSSPP <iso>` | `UI/NativeApp.cpp` (`EmuScreen`) |
| RetroArch | `retroarch -L <cœur> <rom>` | `retroarch.c` ; le dossier vient des réglages et du cœur, vérifiés avant |
| Eden | `eden -g <jeu>` | `core/launch_params.cpp`, `yuzu/main_window.cpp` (`BootGame`, comme la liste) |
| Lichii | `lichii -g <jeu>` | `core/launch_params.cpp`, `lichii/main_window.cpp` (`BootGame`, comme la liste) |
| Ryujinx (Ryubing) | `Ryujinx <jeu>` | `CommandLineState.cs`, `MainWindow.axaml.cs` (`LoadApplication`) ; sans `--profile`, le dernier utilisateur |
| Azahar | `azahar <jeu>` | `citra_qt/citra_qt.cpp` |
| Cemu | `Cemu -g <jeu>` | `config/LaunchSettings.cpp`, `MainWindow.cpp` (`FileLoad`, comme la liste) |
| RPCS3 | `rpcs3 <jeu>` | `rpcs3.cpp` (`Emu.BootGame`) ; sans `--user-id`, l'utilisateur actif |

Ces preuves viennent de la lecture du source. Aucun de ces émulateurs n'a été lancé par SyncSave pour de vrai : les essais utilisent un faux émulateur.

## Le 2027-01-01 : « Jouer » ouvre le jeu (Android)

| Sujet | Décision | Pourquoi |
|---|---|---|
| Place des recettes `[HYPOTHÈSE]` | Dans l'application, pas dans le catalogue signé. | Les versions 0.3.0 et 0.4.0 refusent tout le catalogue pour un champ inconnu. Une recette nouvelle demande donc une mise à jour. |
| melonDS `[HYPOTHÈSE]` | Une adresse de SyncSave qui ne s'ouvre qu'une fois, sa liste posée dessous ; versions 2.0.0 à 2.0.1 et de nuit seulement. | Par chemin, melonDS plante à froid quand d'autres jeux ont été joués. Par l'adresse du fichier, un jeu inconnu aurait sa sauvegarde dans le dossier privé. Une version plus récente pourrait changer cet ordre : elle s'ouvre sur sa liste tant que son code n'est pas lu. La liste dessous garde la preuve d'un jeu quitté. Sous Android 11, elle n'est posée qu'avec l'accès à l'usage : sinon « Forcer l'arrêt » relancerait melonDS (`RootWindowContainer`, corrigé dans Android 12). |
| RetroArch `[HYPOTHÈSE]` | Le jeu s'ouvre tout seul seulement si Android dit RetroArch arrêté ; sinon sa liste, et l'écran le dit. | Ouvert, il pourrait perdre la progression du jeu en cours. Demander de le fermer à chaque fois serait une gêne de plus. |
| Retour de RetroArch en moins d'une minute `[HYPOTHÈSE]` | SyncSave demande si le jeu s'est ouvert. | Sans le cœur du jeu, RetroArch reste noir sans rien dire ; un joueur ne saurait pas quoi faire. |
| Deux fichiers possibles pour une sauvegarde `[HYPOTHÈSE]` | Rien ne s'ouvre tout seul : la liste. | Rien ne dit lequel le joueur ouvre. |
| melonDS déjà dans un jeu `[HYPOTHÈSE]` | melonDS demande lui-même s'il faut arrêter le jeu en cours ; « Non » y revient. | SyncSave ne sait pas à coup sûr si un jeu est en cours. |

## Le 2027-01-01 : les jaquettes téléchargées

**Décision de l'utilisateur**, mot pour mot : « tu peux faire comme Boxshelf et reprendre les boîtes des jeux ou les photos des cartouches depuis les bases de données ». Puis : un interrupteur sur l'étagère entre les cartouches dessinées et les jaquettes. Règles : AD-27.

**Le risque, dit avant sa décision et toujours vrai :** ces images appartiennent aux éditeurs des jeux, et SyncSave doit être vendu. Une source qui permet de s'en servir ne donne pas les droits des éditeurs. Ce qui le réduit, sans l'effacer : aucune image dans l'application, le dépôt, le site ou notre Service ; l'accord du joueur ; une source qui se coupe sans nouvelle version.

### Les sources (conditions lues le 2027-01-01)

| Source | Ce que disent ses pages officielles | Décision |
|---|---|---|
| GameTDB | [FAQ, « Developers »](https://www.gametdb.com/Main/FAQ) : base et images utilisables dans un logiciel, en mettant un lien vers GameTDB et en les prévenant du projet. Sur un site web, il faut une permission. Rien sur l'usage commercial, rien sur le rythme. [Page Legal](https://www.gametdb.com/Main/Legal) : marques à leurs propriétaires. [robots.txt de `art.gametdb.com`](https://art.gametdb.com/robots.txt) : interdit aux robots d'exploration ; l'application n'en est pas un, mais le site ne le dit pas. | Retenue. Le lien est à montrer à l'écran (`sources[].url`). **À faire par l'utilisateur : écrire à GameTDB pour présenter SyncSave, et demander si une application payante leur convient.** |
| Miniatures libretro | Rien trouvé sur l'usage par une autre application : ni dans la [documentation](https://docs.libretro.com/guides/roms-playlists-thumbnails/), ni dans le [dépôt](https://github.com/libretro-thumbnails/libretro-thumbnails) (aucune licence), ni sur le [serveur](https://thumbnails.libretro.com/). Le dépôt dit que les images viennent des éditeurs. Les [conditions du forum](https://forums.libretro.com/tos) (CC BY-NC-SA, non commercial) ne parlent pas des miniatures. | Pas appelée. Le code et ses essais existent ; il manque une permission. Avec elle, ajouter `libretro` à `cover_sources` suffit. |

### Choix pris à la place de l'utilisateur

| Sujet | Décision | Pourquoi |
|---|---|---|
| Consoles couvertes `[HYPOTHÈSE]` | DS, 3DS, GameCube, Wii, Wii U, PS3. Pas les Game Boy, NES, SNES, N64, Mega Drive, PS1, PS2, PSP ni la Switch. | GameTDB n'a pas les premières ; pour la Switch, son code n'est pas lisible sur l'appareil. |
| Liste des sources | Des noms seulement au catalogue, les adresses dans le code. | Un catalogue, même signé par erreur, ne peut pas envoyer les demandes ailleurs. |
| Catalogue embarqué | `min_daemon_version` passe de 0.2.0 à 0.5.0. | Les 0.3.0 et 0.4.0 refusent le champ. Elles gardent leur catalogue (`daemon_too_old`) jusqu'à leur mise à jour. |
| Jeu sans jaquette `[HYPOTHÈSE]` | Pas redemandé, sauf si son fichier change, ou si le joueur dit non puis oui. | Le site n'est pas sollicité pour rien. |
| Langue | L'écran la donne (`language`). | Le Démon ne la connaît pas, et une boîte européenne existe en plusieurs langues. |
| ROM modifiée `[HYPOTHÈSE]` | Elle garde le code du jeu d'origine, donc sa jaquette. | Rien de sûr ne la distingue ; le joueur peut retirer la jaquette. |

Mesure du 2027-01-01, sur des jeux pris au hasard dans des listes publiques (15 par console, adresses demandées sans garder d'image) : DS 14, 3DS 14, GameCube 14, Wii 14, PS3 10. Les codes GameCube et Wii viennent des réglages de Dolphin, donc de jeux plutôt connus. Wii U : deux adresses vérifiées, pas de mesure.

## Le 2027-01-01 : l'étagère sur Android

| Sujet | Décision | Pourquoi |
|---|---|---|
| Une sauvegarde prise `[HYPOTHÈSE]` | A sur une sauvegarde la prend et met l'anneau sur « Jouer » ; un second A lance. | Le même geste partout : A mène à « Jouer », puis lance. Avant, chaque sauvegarde avait son bouton. |
| Données mobiles `[HYPOTHÈSE]` | Jaquettes en Wi-Fi seulement ; un second réglage les permet en données mobiles, éteint au départ. | Demande de l'utilisateur : jamais sans accord. |
| Recherche par nom `[HYPOTHÈSE]` | Absente sur Android. | Elle demande un clavier ; L et R mènent à une console. |
| Le même jeu dans deux émulateurs `[HYPOTHÈSE]` | Deux cartouches, avec le nom de l'émulateur dessous. | Chaque émulateur a son dossier et son « Jouer ». Le PC n'en montre qu'une. |
| Un conflit à l'ouverture | Ce jeu est choisi d'abord, mais ne change pas de place. | Il attend le joueur ; l'ordre de la planche reste celui du PC. |
| Bouton X | Comme Y. | Les manettes n'ont pas toutes les mêmes lettres en haut. |

## Le 2027-01-02 : l'attente des jaquettes et le retour d'un jeu

**Demande de l'utilisateur** : « il faut mettre un loader quand les jaquettes se téléchargent » ; et les icônes ne doivent plus disparaître au retour d'un jeu.

| Sujet | Décision | Pourquoi |
|---|---|---|
| Forme de l'attente `[HYPOTHÈSE]` | Huit carrés en anneau, de deux pixels de dessin, sur la cartouche assombrie. | Le même grain que les dessins ; le jeu reste reconnaissable dessous. |
| Jeux concernés `[HYPOTHÈSE]` | Tous ceux dont la jaquette reste à demander, pas seulement celle en cours. | Elles arrivent une toutes les cinq secondes : sans cela, les autres sembleraient oubliées. |
| Images gardées sur Android `[HYPOTHÈSE]` | Par l'application, plus par l'écran ; toujours 24 Mo au plus. | Android peut reconstruire l'écran pendant un jeu. |
