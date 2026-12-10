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
| Porte 1 Paiement | Paddle en principal, Polar en secours : deux marchands de référence, qui gèrent la TVA. Pas Lemon Squeezy, qui ferme le 31 mars 2027. | Recommandation du brief. |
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
| Catalogue signé (3.1) | Construit et testé avec une paire de clés générée par les tests. Sans clé publique de production dans le dépôt, le Démon refuse tout catalogue distant et garde l'embarqué. | La clé privée réelle reste sur le poste du fondateur (AD-09) ; `catalog-tool keygen`, l'ajout de la clé publique et la première publication sont des gestes du fondateur, listés dans le Done when de E03. |
| E07 en quatre stories | L'ancienne 7.2 est découpée. La 7.2 devient la licence seule (jeton signé vérifié hors ligne 30 jours, trois appareils, essai de 14 jours), sans compte marchand. Le paiement prend l'id neuf 7.4, derrière une interface de fournisseur (Paddle principal, Polar secours) testée avec un faux fournisseur. La 7.3 reçoit la conversion des précommandes. Ordre : 7.1, 7.2, 7.4, 7.3. | La licence se construit sans les comptes marchands ; sans fournisseur configuré, l'achat disparaît et le reste marche. La 9.2 attend toujours la 7.2 pour les droits de l'option. |
| Portes de E04, E05, E06 et E08 | Levées comme celles de E03 et E07 : `after` d'epic vide, dépendances au niveau des stories. | Même raison : seule la 2.4 reste dans E02, et elle attend le domaine. |
| E04 en six stories | 4.4 (neuve, construite en premier) pose `apps/desktop` (Tauri v2, TypeScript, React, sous hypothèse) et montre l'état des jeux en pilotant le Démon ; 4.1 porte désormais l'installation et la distribution signée (AD-24), ce qu'attendent E05 et E06 ; 4.2 conflits et restauration ; 4.5 (neuve) la première synchro en moins de 10 minutes ; 4.6 (neuve) réglages, clé et licence ; 4.3 l'accroche des lanceurs. | La 4.1 d'origine mêlait mise en route, installation et distribution ; la distribution est ce dont dépendent les autres epics. |
| E05 sans Steam Deck pour construire | Le spike OQ-20 ne bloque plus : construction et tests avec un Steam simulé (faux événements, faux `~/.steam`). Les deux modes de la porte (bloquante et repli ECR-32) sont construits ; l'essai sur un vrai Deck dira lequel est actif. Nouvelle story 5.3 : sans licence, la récupération à la manette. | L'utilisateur veut la V1 sans lui ; le Deck physique sert au contrôle manuel différé. |
| E06 sans console pour construire | Arborescence muOS simulée, compilation croisée arm64 et armv7, binaire arm64 sous qemu-user en CI. Quatre stories ; 6.1 n'attend plus que RetroArch (3.5) et l'appairage (7.1) ; la distribution signée (4.1) n'est attendue que par 6.4. KNULLI vient après l'essai sous muOS. | Même raison ; une console muOS sert au contrôle manuel différé. |
| E08 en quatre stories | 8.1 Nextcloud par WebDAV, testé contre un serveur WebDAV de test et un conteneur Nextcloud en CI ; 8.3 (neuve) élagage chez le joueur et export sans roketlab ; 8.4 (neuve) connexion du stockage depuis l'espace compte ; 8.2 (Google Drive, Dropbox) gardée en seconde vague, `refined: false`. 8.1 n'attend plus E04, seulement 7.1. | OQ-9 limite le MVP à WebDAV ; les applications OAuth sont des démarches au nom de l'éditeur. |
| Paiement de E07 et story 1.2 | E07 n'attend plus E01 : l'interface de fournisseur naît avec la 7.4, et la 1.2 la réutilisera pour la précommande. | La 1.2 attend toujours la porte 1 ; le paiement de la licence peut être prêt avant. |
| Rythme du catalogue sous veille Linux (3.1, 2026-12-09) | Sous Linux, le rythme de 24 h du catalogue signé se mesure sur CLOCK_BOOTTIME : elle reste monotone et compte la veille. Les autres systèmes gardent l'horloge monotone. Les durées de session ne changent pas. | Un Steam Deck mis en veille entre deux parties n'aurait sinon atteint 24 h d'éveil qu'après plusieurs jours. Aucune horloge murale n'entre en jeu (INV-16). |

## Ce qui reste à l'utilisateur

Ce sont des faits qu'il est seul à connaître ou des actes à son nom. Claude ne les invente pas.

| Sujet | Pourquoi c'est à lui | En attendant |
|---|---|---|
| OQ-4 Domaine | Il faut un domaine qu'il possède. | Proposition : `syncsave.<le domaine déjà servi par Traefik sur roketlab>`. L'adresse publique passe par `SYNCSAVE_PUBLIC_URL`. La story 1.3 attend. |
| Identité de l'éditeur | Les mentions légales doivent donner son nom ou sa raison sociale, et un contact (obligation en France). | Les mentions légales gardent un emplacement marqué ; pas d'ouverture publique sans lui. |
| Comptes Paddle et Polar, recherche de marques | Des démarches à son nom. | La story 1.2 attend les accords. La 7.4 se construit avec un faux fournisseur ; brancher les clés du mode test reste à faire. |
| OQ-5 et OQ-6 Copie hors machine | Il faut choisir une machine réelle, et la clé d'hôte SSH de « takehome » a changé : seul lui peut la vérifier. | Proposition : takehome, par Tailscale, une fois sa clé vérifiée. |
| OQ-28 Nom d'hôte de GlitchTip | Il est seul à le connaître. | Le DSN est facultatif. |
| Matériel pour les contrôles manuels | Un Steam Deck, une console sous muOS, un compte Nextcloud, un Windows et un Linux réels : c'est son matériel et ses comptes. | Tout se construit et se teste avec des simulations en CI ; ces essais réels sont notés comme contrôles différés dans les Verify. |
| Signature de l'installateur Windows, applications OAuth Google et Dropbox | Des certificats et des comptes au nom de l'éditeur. | Hors construction : la bêta publique attend le certificat ; la 8.2 est en seconde vague. |
| Clé de signature du catalogue | La clé privée Ed25519 ne quitte pas son poste (AD-09). | La story 3.1 se construit avec des clés de test ; il lance `catalog-tool keygen`, ajoute sa clé publique au dépôt, puis signe et publie le premier catalogue. |
| Connexion de gh, exception Defender sur ce PC | Ce sont ses comptes et la politique de son informatique. | La CI se lit dans Chrome ; les tests tournent dans la CI. |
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
