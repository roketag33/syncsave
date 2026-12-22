---
type: epic
title: "Stockage du joueur"
parent: initiative-syncsave
covers: [E08, CAP-2, CAP-9]
okrs: [OKR-3, OKR-5]
invariants: [INV-3, INV-4, INV-8, INV-9, INV-11, INV-13, INV-15, INV-16, INV-20]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: []
refined: true
risk: high
---

# Stockage du joueur

## Description

Les versions vivent dans le stockage du joueur avec la même promesse sans perte ; les métadonnées restent sur roketlab (AD-13). Au MVP, WebDAV seul, donc Nextcloud ; Google Drive et Dropbox viennent dans une seconde vague, hors MVP `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9 ; remplace « WebDAV dont Nextcloud, Google Drive, Dropbox »]`. La synchro dépend de roketlab même avec le stockage du joueur ; la promesse devient « vos sauvegardes restent chez vous, et l'export marche toujours » `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-25]` ([PRD, E08](../../prd-syncsave/prd-syncsave.md#e08-stockage-du-joueur)).

Le Démon écrit chaque blob dans le WebDAV du joueur, sous la clé de blob commune et de façon atomique, avant la validation conditionnelle d'AD-06 ; le Service garde les métadonnées, l'identifiant WebDAV chiffré qu'il remet aux Appareils appairés, et élague l'historique chez le joueur sans toucher aux Versions gardées (INV-8). Tout le MVP se construit et se vérifie sans l'utilisateur : le client WebDAV passe la suite de conformité de `BlobStore` contre un serveur WebDAV de test lancé par les tests Go, et un job d'intégration continue le rejoue contre un conteneur Nextcloud ; seul l'essai avec un vrai compte Nextcloud et un vrai Steam Deck reste un contrôle humain différé.

## Outcome

Un joueur avec un seul compte Nextcloud synchronise son PC et son Steam Deck sans que roketlab garde ses sauvegardes, et garde l'export même quand roketlab ne répond pas.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis (INV-19) ; ici, part des envois repris seuls après une panne du stockage (E08-REQ-22) | 8.1 ; 8.2 et 8.5 en seconde vague |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone mesurée par le client ; la mesure appartient à E04 (ECR-15) ; ici, aucune saisie de stockage sur un Appareil appairé (E08-REQ-09) | 8.1 ; mesure de bout en bout : E04 |

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-3 — Jamais d'écrasement non envoyé** (hérité ; une Version locale reste en place tant que le stockage du joueur refuse ou ne répond pas).
- **INV-4 — Conflit, deux versions** (hérité ; deux envois concurrents vers le stockage du joueur aboutissent à un Conflit par la validation conditionnelle du Service, AD-06).
- **INV-8 — Historique** (hérité, avec la précision v1.6 : SyncSave tient la liste des Versions gardées et élague chez le joueur sans toucher aux 10 dernières Versions ni à celles de moins de 30 jours, OQ-14).
- **INV-9 — Échec visible** (hérité ; un stockage injoignable, un identifiant refusé ou une Version gardée absente se signalent).
- **INV-11 — Stockage portable** (hérité ; le client WebDAV respecte le contrat de `BlobStore` et passe sa suite de conformité).
- **INV-13 — Trois langues** (hérité ; panneau Stockage de l'espace compte et causes d'échec).
- **INV-15 — Licence jamais otage** (hérité ; l'export reste possible, même sans roketlab).
- **INV-16 — Aucune horloge d'Appareil** (hérité ; l'âge des Versions pour l'élagage se lit à l'horloge du Service).
- **INV-20 — Aucun mot de passe SyncSave** (hérité ; le mot de passe d'application WebDAV appartient au stockage du joueur et n'authentifie jamais le joueur auprès du Service).

## Requirements

Connexion du stockage et accès des Appareils (AD-13, AD-14) :

- **E08-REQ-01 — Connexion WebDAV :** WHEN le joueur donne sur un Appareil relié une adresse WebDAV, un identifiant et un mot de passe d'application, le Démon doit tester le stockage avant d'enregistrer la connexion.
- **E08-REQ-02 — Test du stockage :** Le test du stockage doit créer le dossier du Joueur sous `syncsave/`, y écrire un fichier d'essai, le relire, puis le supprimer. `[HYPOTHÈSE : contenu du test]`
- **E08-REQ-03 — Échec du test :** IF le test du stockage échoue, THEN le Démon doit refuser la connexion avec un code stable qui en donne la cause et ne rien enregistrer.
- **E08-REQ-04 — Login Flow de Nextcloud :** WHEN le joueur choisit Nextcloud et donne l'adresse de son serveur, le Démon doit obtenir un mot de passe d'application par le Login Flow v2 de Nextcloud, ouvert dans le navigateur. `[HYPOTHÈSE : Login Flow, repris d'ECR-11]`
- **E08-REQ-05 — Adresse chiffrée :** IF l'adresse du stockage n'est pas en HTTPS, THEN le Démon et le Service doivent la refuser, sauf une adresse de bouclage. `[HYPOTHÈSE]`
- **E08-REQ-06 — Identifiant au Service :** WHEN le test du stockage réussit, le Démon doit remettre l'identifiant WebDAV au Service, qui le garde chiffré au repos.
- **E08-REQ-07 — Clé de chiffrement absente :** IF aucune clé de chiffrement des identifiants de stockage n'est configurée, THEN le Service doit refuser toute connexion de stockage avec un code stable et garder ses autres fonctions. `[HYPOTHÈSE]`
- **E08-REQ-08 — Accès d'un Appareil :** WHEN un Appareil relié du Joueur demande l'accès au stockage, le Service doit lui rendre l'identifiant WebDAV du compte.
- **E08-REQ-09 (OKR-5) — Second Appareil sans saisie :** WHEN un Appareil rejoint un compte dont le stockage est connecté, le Démon doit obtenir l'accès au stockage auprès du Service, sans aucune saisie.
- **E08-REQ-10 — Identifiant tenu secret :** Le Service et le Démon ne doivent écrire l'identifiant WebDAV dans aucun journal, aucune réponse d'erreur ni aucun rapport.
- **E08-REQ-11 — Coffre :** Le Démon doit garder l'identifiant WebDAV dans son état local, protégé comme le jeton d'Appareil.
- **E08-REQ-12 — Commandes du stockage :** Le Démon doit offrir la connexion, l'état et la reconnexion du stockage par son API locale et une sous-commande.

Synchro par le stockage du joueur (AD-04, AD-06, AD-13) :

- **E08-REQ-13 — Blob chez le joueur :** WHILE le compte a un stockage du joueur connecté, le Démon doit écrire le blob de chaque nouvelle Version dans ce stockage, sous la clé de blob commune, avant la validation.
- **E08-REQ-14 — Écriture atomique :** Le Démon doit écrire chaque blob sous un nom temporaire, puis le déplacer vers sa clé sans écraser, pour qu'aucun blob partiel n'apparaisse sous une clé.
- **E08-REQ-15 — Immuabilité :** IF la clé d'un blob existe déjà dans le stockage du joueur, THEN le Démon doit laisser ce blob en place et poursuivre la validation.
- **E08-REQ-16 — Blob vérifié avant validation :** WHEN le Démon a écrit un blob, il doit relire sa taille dans le stockage avant de valider la Version. `[HYPOTHÈSE]`
- **E08-REQ-17 — Métadonnées seules au Service :** WHILE le compte a un stockage du joueur connecté, le Service doit valider une Version sans recevoir son blob et n'écrire aucun blob de ce Joueur sur le volume `syncsave-blobs`.
- **E08-REQ-18 — Emplacement de la Version :** Le Service doit enregistrer pour chaque Version l'emplacement de son blob, volume du Service ou stockage du joueur, et le rendre avec la Version.
- **E08-REQ-19 — Conflit :** WHEN deux Appareils valident chacun une Version sur la même base, le Service doit garder les deux Versions et ouvrir un Conflit, comme en mode hébergé.
- **E08-REQ-20 — Récupération chez le joueur :** WHEN le Démon récupère une Version rangée dans le stockage du joueur, il doit lire son blob dans ce stockage et le vérifier contre l'identifiant de Version avant toute écriture locale.
- **E08-REQ-21 — Stockage en panne :** IF le stockage du joueur refuse une écriture ou ne répond pas, THEN le Démon doit garder la Version locale, signaler l'échec avec un code stable de stockage et réessayer seul.
- **E08-REQ-22 (OKR-3) — Reprise seule :** WHEN le stockage du joueur répond de nouveau, le Démon doit envoyer les Versions en attente sans action du joueur.
- **E08-REQ-23 — Identifiant refusé :** IF le stockage refuse l'identifiant WebDAV, THEN le Démon doit exposer par son API locale l'état « stockage en erreur » jusqu'à une reconnexion.
- **E08-REQ-24 — Conformité :** Le client WebDAV doit passer la suite de conformité commune de `BlobStore` contre un serveur WebDAV de test.
- **E08-REQ-25 — Versions hébergées gardées :** WHEN le joueur connecte son stockage, le Service doit garder lisibles les Versions déjà rangées sur son volume, sans les déplacer. `[HYPOTHÈSE]`
- **E08-REQ-26 — Sans rclone :** Le Démon doit parler au stockage WebDAV par un client HTTP Go, sans rclone ni programme externe.

Historique et export chez le joueur (INV-8 précision v1.6, OQ-14, OQ-25) :

- **E08-REQ-27 — Élagage chez le joueur :** WHEN le Service élague une Version dont le blob est dans le stockage du joueur, il doit supprimer ce blob de ce stockage, au plus tôt un jour après la ligne de la Version. `[HYPOTHÈSE : le Service exécute l'élagage]`
- **E08-REQ-28 — Versions gardées :** Le Service ne doit supprimer du stockage du joueur aucun blob des 10 dernières Versions, des Versions reçues depuis moins de 30 jours à son horloge, de la Tête ni d'un Conflit ouvert.
- **E08-REQ-29 — Suppression retentée :** IF le stockage du joueur refuse ou ne répond pas pendant l'élagage, THEN le Service doit garder la trace du blob à supprimer et réessayer au passage suivant.
- **E08-REQ-30 — Seuls ses blobs :** Le Service ne doit supprimer du stockage du joueur que les clés de blob de ce Joueur qui nomment une Version élaguée.
- **E08-REQ-31 — Adresses joignables :** IF l'adresse d'un stockage du joueur se résout vers une adresse de bouclage, privée ou locale au lien, THEN le Service doit refuser de la joindre. `[HYPOTHÈSE : garde contre les requêtes forgées côté serveur]`
- **E08-REQ-32 — Version gardée absente :** IF le blob d'une Version gardée manque dans le stockage du joueur, THEN le Démon doit signaler l'échec avec un code stable, sans rien écrire sur l'Appareil.
- **E08-REQ-33 — Export par le stockage :** WHEN le joueur lance l'export sur un Appareil, le Démon doit lire dans le stockage du joueur le blob de chaque Tête qui y est rangée.
- **E08-REQ-34 — Export sans roketlab :** IF le Service ne répond pas pendant l'export, THEN le Démon doit exporter la dernière Tête connue de chaque Sauvegarde, lue dans le stockage du joueur avec l'identifiant de son état local.
- **E08-REQ-35 — Export partiel signalé :** IF une Tête ne peut pas être lue pendant l'export, THEN le Démon doit poursuivre avec les autres et nommer les Sauvegardes manquantes.

Stockage dans l'espace compte web (ECR-06, AD-13) :

- **E08-REQ-36 — État sur le web :** L'espace compte doit afficher l'état du stockage du joueur (connecté, en erreur, déconnecté), son adresse et son identifiant, jamais le mot de passe.
- **E08-REQ-37 — Connexion sur le web :** WHEN le joueur donne dans l'espace compte une adresse WebDAV, un identifiant et un mot de passe d'application, le Service doit tester le stockage puis garder l'identifiant chiffré.
- **E08-REQ-38 — Nextcloud sur le web :** WHEN le joueur choisit Nextcloud dans l'espace compte, le Service doit obtenir le mot de passe d'application par le Login Flow v2 de Nextcloud.
- **E08-REQ-39 — Échec sur le web :** IF le test du stockage échoue dans l'espace compte, THEN l'espace compte doit présenter la cause dans la langue du joueur et ne rien enregistrer.
- **E08-REQ-40 — Reconnexion :** WHEN le joueur reconnecte son stockage, le Service doit remplacer l'identifiant gardé, et chaque Appareil doit reprendre l'envoi à sa synchro suivante.
- **E08-REQ-41 — Autre serveur :** IF une reconnexion vise une autre adresse que le stockage connecté, THEN le Service doit demander une confirmation explicite et dire que les Versions déjà envoyées restent dans l'ancien stockage. `[HYPOTHÈSE]`
- **E08-REQ-42 — Trois langues :** Le panneau Stockage de l'espace compte et chaque cause d'échec du stockage doivent exister en anglais, en français et en espagnol.

Seconde vague, hors MVP `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9 ; ouverte le 2026-12-22]`.

Chemin OAuth et Google Drive (8.2) :

- **E08-REQ-43 — Google Drive :** WHEN le joueur connecte Google Drive, le Service doit obtenir par OAuth un jeton de rafraîchissement de portée `drive.file` et le garder chiffré.
- **E08-REQ-45 — Jeton court :** WHEN un Appareil relié demande l'accès à un stockage OAuth, le Service doit lui remettre un jeton d'accès court, jamais le jeton de rafraîchissement.
- **E08-REQ-46 — Conformité Google Drive :** Le client Google Drive doit passer la suite de conformité commune de `BlobStore` contre un faux serveur de l'API Google Drive v3.
- **E08-REQ-47 — Fournisseurs masqués :** WHILE aucune application OAuth n'est configurée pour un fournisseur, le Service doit masquer ce fournisseur et garder WebDAV.
- **E08-REQ-48 — Retour lié à la session :** IF un retour OAuth porte un `state` inconnu, déjà servi, émis pour une autre session web ou vieux de plus de 20 minutes, THEN le Service doit le refuser sans rien enregistrer.
- **E08-REQ-49 — Code avec PKCE :** Le Service doit demander l'autorisation par code, avec un défi PKCE `S256` neuf à chaque demande.
- **E08-REQ-50 — Accord incomplet :** IF le joueur refuse l'accord, ou si la réponse n'a pas la portée demandée ou le jeton de rafraîchissement, THEN l'espace compte doit afficher la cause sans rien enregistrer.
- **E08-REQ-51 — Test avant enregistrement :** WHEN l'autorisation est obtenue, le Service doit écrire, relire et supprimer un fichier d'essai avant de garder la connexion.
- **E08-REQ-52 — Accès retiré :** IF le fournisseur répond `invalid_grant` à un rafraîchissement, THEN le Service doit mettre le stockage en erreur jusqu'à une reconnexion.
- **E08-REQ-53 — Fournisseur en panne :** IF le serveur de jetons ne répond pas ou répond une erreur passagère, THEN le Service doit rendre un code stable temporaire sans mettre le stockage en erreur.
- **E08-REQ-54 (OKR-3) — Jeton renouvelé seul :** WHEN le jeton d'accès est refusé ou expire dans moins de 5 minutes, le Démon doit en demander un autre au Service sans action du joueur.
- **E08-REQ-55 — Contenu vérifié :** IF la taille ou l'empreinte SHA-256 rendue par Google Drive diffère de celle envoyée, THEN le client doit supprimer ce fichier et rendre un échec.
- **E08-REQ-56 — Doublons :** IF plusieurs fichiers de Google Drive portent la même clé, THEN le client doit lire le plus ancien selon Google, départagé par le plus petit identifiant.
- **E08-REQ-57 — Doublons élagués :** WHEN le Service élague une Version rangée dans Google Drive, il doit supprimer chaque fichier qui porte sa clé, sous les règles E08-REQ-27 à E08-REQ-30.
- **E08-REQ-58 — Limite de débit :** IF le fournisseur répond une limite de débit ou une erreur 5xx, THEN le client doit réessayer après une attente croissante, puis rendre un échec temporaire.
- **E08-REQ-59 — Autre compte :** IF une reconnexion approuve un autre compte du fournisseur, THEN le Service doit appliquer les règles d'un autre stockage (E08-REQ-41).
- **E08-REQ-60 — Export sans jeton :** IF le Service ne répond pas et que le jeton d'accès n'est plus valable, THEN l'export doit nommer les Sauvegardes manquantes et le dossier où le joueur les trouve.
- **E08-REQ-61 — Stockage inconnu :** IF le Service annonce un genre de stockage que le Démon ne connaît pas, THEN le Démon doit garder la Version locale et signaler un code stable qui demande une mise à jour.
- **E08-REQ-62 (OKR-5) — Depuis le bureau :** WHEN le joueur choisit un fournisseur OAuth dans l'application de bureau, elle doit ouvrir l'espace compte web, puis afficher le stockage une fois connecté.
- **E08-REQ-63 — Jetons tenus secrets :** Le Service et le Démon ne doivent écrire aucun jeton, code d'autorisation ni secret client dans un journal, une réponse d'erreur ou un rapport.
- **E08-REQ-64 — Données expliquées :** La page de confidentialité doit dire en anglais, français et espagnol ce que SyncSave lit, garde et supprime dans le stockage OAuth du joueur.

Dropbox (8.5) :

- **E08-REQ-44 — Dropbox :** WHEN le joueur connecte Dropbox, le Service doit obtenir par OAuth un jeton de rafraîchissement limité au dossier de l'application et le garder chiffré.
- **E08-REQ-65 — Règles OAuth de Dropbox :** Le Service et le Démon doivent appliquer à Dropbox les exigences E08-REQ-45, E08-REQ-47 à E08-REQ-54 et E08-REQ-58 à E08-REQ-64.
- **E08-REQ-66 — Conformité Dropbox :** Le client Dropbox doit passer la suite de conformité commune de `BlobStore` contre un faux serveur de l'API Dropbox v2.
- **E08-REQ-67 — Écriture sans écraser :** IF Dropbox répond qu'un fichier existe déjà sous la clé, THEN le client doit laisser ce fichier en place et rendre sa taille.
- **E08-REQ-68 — Gros blob :** IF un blob dépasse 150 Mio, THEN le client doit l'envoyer par une session de téléversement, sans fichier visible avant la fin de la session.
- **E08-REQ-69 — Contenu vérifié :** WHEN le client envoie un blob, il doit joindre son `content_hash` et traiter un refus de Dropbox comme un échec d'envoi.
- **E08-REQ-70 — Élagage chez Dropbox :** WHEN le Service élague une Version rangée chez Dropbox, il doit supprimer le fichier de sa clé, sous les règles E08-REQ-27 à E08-REQ-30.

Compte et stockage de la même personne (8.6) :

- **E08-REQ-71 — Stockage d'un autre compte :** IF le stockage que le joueur connecte par l'espace compte web ne garde que les sauvegardes d'autres comptes SyncSave, THEN le Service doit refuser la connexion, avec sa cause, sans rien enregistrer, écrire, déplacer ni supprimer.
- **E08-REQ-72 — Dossier du compte :** WHEN le Service connecte un stockage, il doit y laisser le dossier du compte, pour que le stockage soit reconnu avant la première sauvegarde.
- **E08-REQ-73 — À qui est ce compte :** Le panneau Stockage doit nommer les Appareils du compte et ne commencer aucune connexion sans que le joueur confirme qu'ils sont à lui.
- **E08-REQ-74 — Stockage déjà à ce compte :** WHEN le stockage garde déjà un dossier ou une sauvegarde du compte, le Service doit accepter sa connexion, même si un autre compte s'en sert aussi.
- **E08-REQ-75 — Reprise du stockage :** WHEN un joueur ouvre son ancien compte par sa clé de licence ou par un de ses Appareils, le Service doit lui laisser reconnecter le stockage de ce compte.

## Story Coverage Matrix

Ordre de construction : 8.1, 8.3, 8.4, puis 8.2, 8.6 et 8.5 en seconde vague.

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **8.1** | Le joueur connecte son Nextcloud une fois ; ses Appareils appairés le reprennent sans saisie, écrivent les blobs chez lui, et le Service ne garde que les métadonnées | E08-REQ-01 à E08-REQ-26 | INV-3, INV-4, INV-9, INV-11, INV-20 | OKR-3, OKR-5 |
| **8.3** | SyncSave élague l'historique dans le stockage du joueur sans toucher aux Versions gardées, et l'export marche même sans roketlab | E08-REQ-27 à E08-REQ-35 | INV-8, INV-9, INV-15, INV-16 | — |
| **8.4** | Le joueur connecte ou reconnecte son stockage depuis l'espace compte web, sans PC | E08-REQ-36 à E08-REQ-42 | INV-9, INV-13, INV-20 | — |
| **8.2** | Seconde vague : le joueur connecte son Google Drive ; le Service, client OAuth, remet des jetons courts aux Appareils | E08-REQ-43, E08-REQ-45 à E08-REQ-64 | INV-3, INV-8, INV-9, INV-11, INV-13, INV-15, INV-16, INV-20 | OKR-3, OKR-5 |
| **8.5** | Seconde vague : le joueur connecte son Dropbox, par le même chemin OAuth | E08-REQ-44, E08-REQ-65 à E08-REQ-70 | INV-3, INV-8, INV-9, INV-11, INV-13, INV-20 | OKR-3, OKR-5 |
| **8.6** | Un stockage qui garde déjà les sauvegardes d'un autre compte n'est plus connecté par le web, même par un lien d'accès envoyé | E08-REQ-71 à E08-REQ-75 | INV-9, INV-13, INV-15, INV-20 | — |

## Done when

- Dans l'intégration continue, deux Démons simulés face à un Service et à un serveur WebDAV de test : le premier connecte le stockage, le second le reprend sans saisie après appairage, une sauvegarde passe de l'un à l'autre, et le volume des blobs du Service ne contient aucun blob de ce Joueur (PRD, Fait quand).
- Dans l'intégration continue, deux envois concurrents vers le stockage du joueur aboutissent à un Conflit à deux Versions (AD-06, INV-4) ; un stockage qui refuse puis revient laisse la Version locale intacte et l'envoi repart seul (INV-3, INV-9).
- Dans l'intégration continue, horloge du Service simulée : l'élagage ne supprime du stockage du joueur aucune des 10 dernières Versions ni aucune Version de moins de 30 jours (INV-8) `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-14]`.
- Dans l'intégration continue, Service arrêté : l'export écrit la dernière Tête connue de chaque Sauvegarde, lue dans le stockage du joueur `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-25]`.
- Dans l'intégration continue, le client WebDAV passe la suite de conformité de `BlobStore` contre le serveur WebDAV de test, puis contre un conteneur Nextcloud (INV-11).
- Seconde vague, dans l'intégration continue, faux serveurs OAuth, Google Drive v3 et Dropbox v2 : chaque client passe la suite de conformité de `BlobStore`, et une sauvegarde passe d'un Démon simulé à l'autre sans navigateur sur le second (8.2, 8.5).
- Contrôle humain différé, sans bloquer la construction : l'utilisateur, avec un compte Nextcloud réel et son Steam Deck, refait le premier point de bout en bout.

## Boundaries

- Non-goal : rclone sur les clients (AD-13).
- Non-goal : Google Drive et Dropbox au MVP ; seconde vague, avec leurs examens d'application (stories 8.2 et 8.5) `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9]`.
- Non-goal : déplacer des blobs d'un stockage à un autre (du volume du Service vers le stockage du joueur, ou d'un serveur WebDAV à un autre) au MVP ; les Versions restent là où elles ont été écrites (E08-REQ-25, E08-REQ-41).
- Non-goal : endpoint WebDAV compatible RetroArch (PRD, plus tard).
- Non-goal : écritures conditionnelles ou verrous chez le fournisseur ; la concurrence se règle au Service (AD-13).
- Touch point : validation conditionnelle, format de Version, clé de blob et suite de conformité de `BlobStore` — consommés ; owner : epic-synchro-switch-sur-pc (stories 2.1 à 2.3, construites).
- Touch point : compte, appairage et jeton d'Appareil — consommés ; owner : epic-comptes-appareils-licences (story 7.1) ; export par le Démon (E07-REQ-39) — étendu ici au stockage du joueur ; owner : story 7.2 ; espace compte web et ses formulaires protégés — étendus ici d'un panneau Stockage ; owner : story 7.3.
- Touch point : écran ECR-11 du bureau (choix du stockage pendant la mise en route) ; owner : epic-application-de-bureau ; il consomme l'API locale de la story 8.1. Démon Linux du Steam Deck et plugin Decky ; owner : epic-application-de-bureau et epic-steam-deck-mode-jeu ; le Démon Linux est déjà compilé par l'intégration continue.
- Touch point : volume `syncsave-blobs`, plafond de 1 Gio et suppression à 90 jours de l'option hébergée ; owner : epic-option-hebergee (E09).

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E08 ; Invariants (INV-8 précision v1.6) ; Périmètre (Stockage ; Ce que promet le stockage du joueur) ; Matrice des capacités (CAP-2, CAP-9)
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-04, AD-06, AD-11, AD-12, AD-13, AD-14, AD-16, AD-20 ; Conventions de cohérence (Clé de blob) ; Enveloppe d'exploitation (Secrets) ; Monorepo
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-11)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-06)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-globaux (Stockage en erreur)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-09--échec-visible-et-rattrapage
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Produit et vente (OQ-9, OQ-25) ; Le 2026-12-08 : la V1 sans l'utilisateur
- code — internal/server/blob (interface `Store`, `blobtest.Run`), internal/server/api/prune.go (élagage, `BlobGrace`), internal/core/version (`BlobKey`), internal/client/service (client du Service)

## Notes

- Open question: OQ-25 — l'utilisateur accepte-t-il que la synchro dépende de roketlab en mode stockage du joueur (« vos sauvegardes restent chez vous ») ? (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : accepté ; la promesse devient « vos sauvegardes restent chez vous, et l'export marche toujours ».
- Open question: OQ-9 — Google Drive et Dropbox peuvent attendre une seconde vague (examens d'application). (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : WebDAV, donc Nextcloud, seul au MVP ; Google Drive et Dropbox en seconde vague.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0 et arch-spine v1.2.0 : WebDAV seul au MVP, élagage au-delà de 10 versions et de 30 jours, plus de MinIO côté Service (volume `syncsave-blobs`). L'entrée 2 (Google Drive et Dropbox) reste dans le plan, marquée seconde vague hors MVP, pour garder la trace du travail prévu.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Porte d'epic levée : `after: [epic-synchro-switch-sur-pc]` devient `after: []`. La seule story restante de E02, la 2.4 (déploiement sur roketlab), attend un domaine que seul l'utilisateur peut choisir (OQ-4), alors que E08 n'a besoin que de ce que les stories 2.1 à 2.3 ont construit (validation conditionnelle, format de Version, `BlobStore` et sa suite de conformité). E03 et E07 ont été levés pour la même raison le même jour. Les dépendances restent au niveau des stories.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Pas de `prd-epic` : le PRD (E08, INV-8 précision v1.6, Périmètre), le registre (OQ-9, OQ-14, OQ-25), AD-04, AD-06, AD-12, AD-13 et l'UX (ECR-06, ECR-11, Stockage en erreur, PARC-09) fixent le fonctionnement et les cas d'échec ; les trous restants sont des `[HYPOTHÈSE]` listées ici. Recommandations non bloquantes, en chat neuf : Winston (`arch-epic` E08) pour la colonne d'emplacement des Versions, les routes `/v1/storage`, le chiffrement de l'identifiant et le paquet du client WebDAV partagé par le Démon et le Service ; Sally (`ux-epic` E08) pour le panneau Stockage d'ECR-06 et les textes des causes d'échec. Sans eux, les builders fixent les charges utiles dans `contracts/` et suivent ECR-06, ECR-11 et DESIGN.md.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupage pour une V1 prête sans l'utilisateur. La 8.1 garde son id et son titre ; elle devient la synchro de bout en bout par WebDAV et n'attend plus que la 7.1 (compte et appairage) et la 2.3, déjà construite, au lieu de « 7.3 » et « 4.1 » : la connexion se fait par l'API locale et une sous-commande, l'écran ECR-11 du bureau la consomme (touch point E04), et le Démon Linux est déjà compilé par l'intégration continue. Deux ids neufs : la 8.3 (élagage chez le joueur et export sans roketlab, un domaine d'échec à part : la suppression chez le joueur ; après 8.1 et 7.2, propriétaire de l'export) et la 8.4 (panneau Stockage de l'espace compte, après 8.1 et 7.3, pour une console sans PC). La 8.2 garde son id et reste en seconde vague. Ordre : 8.1, 8.3, 8.4, 8.2.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Les stories 8.1, 8.3 et 8.4 gardent `hitl: false` et aucun `plan_checkpoint`, pour se construire sans l'utilisateur ; l'ancien geste humain de la 8.1 (serveur Nextcloud de test et Steam Deck) devient un serveur WebDAV de test dans les tests Go et un conteneur Nextcloud dans l'intégration continue, plus un contrôle humain différé dans le Verify et dans `Done when`. La 8.2 garde `hitl: true` et `refined: false` : seconde vague, à ne pas construire avant la fin du MVP.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Seconde vague ouverte et affinée, à la demande de l'utilisateur d'avancer sur plusieurs chantiers à la fois ; la réserve « à ne pas construire avant la fin du MVP » est levée. La 8.2 est coupée : elle garde son id et prend le chemin OAuth et Google Drive (la voie la plus risquée : aucun nom unique chez Google) ; la 8.5, neuve, prend Dropbox. Les deux passent à `refined: true` et `hitl: false` : la création des applications OAuth et l'essai réel sont un contrôle humain différé, et un fournisseur sans application reste masqué (E08-REQ-47). E08-REQ-46 ne vise plus que Google Drive ; E08-REQ-66 la reprend pour Dropbox. Portées confirmées sur la documentation publique : `drive.file`, dossier d'application Dropbox.
- Assumption: En stockage OAuth, l'export sans roketlab ne marche que tant que le jeton d'accès court est valable ; ensuite SyncSave nomme les Sauvegardes manquantes et le dossier du joueur où elles se trouvent (E08-REQ-60). Limite à la promesse d'OQ-25. `[HYPOTHÈSE]`
- Assumption: Le Service exécute l'élagage chez le joueur avec l'identifiant qu'il garde, sur le même passage horaire que l'élagage hébergé (`internal/server/api/prune.go`) et le même délai d'un jour (`BlobGrace`), parce qu'il tourne même quand aucun Appareil n'est en ligne. L'autre voie, un élagage par le Démon, est écartée. `[HYPOTHÈSE]`
- Assumption: Le client WebDAV vit dans `internal/client/blobtargets/webdav`, comme le dit le Monorepo, et respecte l'interface `blob.Store` ; le Service le réutilise pour le test de connexion sur le web et pour l'élagage. Si l'import d'un paquet `internal/client` par le Service gêne, le builder le déplace dans un paquet neutre et le note. `[HYPOTHÈSE]`
- Assumption: Le serveur WebDAV de test des tests Go est `golang.org/x/net/webdav`, sous-dépôt officiel de Go, ajouté au `go.mod` pour les tests ; le job Nextcloud de l'intégration continue utilise l'image officielle `nextcloud` épinglée par empreinte, derrière une étiquette de compilation, pour que `go test ./...` reste sans Docker. `[HYPOTHÈSE]`
- Assumption: En mode stockage du joueur, le Service fait confiance à la taille et au nombre de fichiers que le Démon déclare à la validation, après que le Démon a relu le blob dans le stockage (E08-REQ-16) ; un blob manquant se révèle à la récupération, par un échec visible (E08-REQ-32). `[HYPOTHÈSE]`
- Assumption: L'identifiant WebDAV est chiffré par le Service avec une clé symétrique venue d'un secret Docker (AES-256-GCM) ; la pile de développement et l'intégration continue utilisent une clé de test. `[HYPOTHÈSE]`
- Assumption: Sans stockage connecté, un compte reste en mode hébergé comme l'a construit E02 (fondateur et tests) ; qui peut utiliser le mode hébergé relève de E09. Une fois le stockage connecté, `PUT /v1/blobs` est refusé pour ce Joueur avec un code stable. `[HYPOTHÈSE]`
- Assumption: Le mot de passe d'application se lit sur l'entrée standard de la sous-commande, jamais en argument, pour ne pas paraître dans la liste des processus. `[HYPOTHÈSE]`
- Open question: L'utilisateur a-t-il un compte Nextcloud réel pour le contrôle humain différé, et sur quel serveur ? (utilisateur, ne bloque pas la construction ; le contrôle attend sa réponse)
- Open question: Seconde vague (8.2, 8.5) : création des applications OAuth Google et Dropbox au nom de l'éditeur, vérification Google, examen Dropbox, et identité de l'éditeur (OQ-31). (utilisateur, ne bloque ni le MVP ni la construction ; marche à suivre dans les Notes des deux stories)
