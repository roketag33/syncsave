---
type: epic
title: "Application de bureau Windows et Linux"
parent: initiative-syncsave
covers: [E04, CAP-5]
okrs: [OKR-3, OKR-4, OKR-5]
invariants: [INV-3, INV-4, INV-5, INV-7, INV-8, INV-9, INV-10, INV-12, INV-13, INV-14, INV-15, INV-16, INV-17, INV-18, INV-19, INV-20]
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

# Application de bureau Windows et Linux

## Description

Une application légère dans la zone de notification, cliente de l'API locale du Démon (AD-03) : mise en route sans mot de passe ni e-mail, par clé de licence et code d'appairage `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-26]`, choix du stockage (Service ou WebDAV/Nextcloud au MVP, OQ-9), état de chaque sauvegarde parmi les sept états, conflits tranchés un par un sans action groupée (UXQ-9), historique, « Synchroniser maintenant », accroche au lancement (OQ-17), installateurs Windows et Linux et distribution signée des clients (AD-24) ([PRD, E04](../../prd-syncsave/prd-syncsave.md#e04-application-de-bureau-windows-et-linux)). L'epic pose aussi la pile TypeScript de l'interface (arch-spine, Pile technique) et le Démon Linux empaqueté, que consomment E05, E06 et E08. Tout se construit et se vérifie dans GitHub Actions ; les essais sur des machines réelles, les cinq tests observés et la signature de code Windows payante sont des contrôles manuels différés, qui ne bloquent pas la construction.

## Outcome

Un joueur installe l'application et réussit sa première synchro en moins de 10 minutes, palier Passable d'OKR-5, sans chemin saisi (INV-14) ni mot de passe (INV-20).

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone mesurée par le Démon, du premier lancement de l'application à la première synchro réussie (E04-REQ-74) ; 5 tests observés avant le lancement ; rapports anonymes consentis | 4.5 |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | résultat de chaque session enregistré par le Démon (E04-REQ-107) ; rapports anonymes consentis | 4.3 (avec 4.4 pour les échecs visibles) |
| OKR-4 | délai d'envoi p95 | — | 60 s | 15 s | 5 s | durée monotone de la sortie de l'émulateur à l'acceptation par le Service (E04-REQ-106) ; rapports anonymes consentis | 4.3 |

Les rapports anonymes partent seulement avec l'accord explicite du joueur (INV-19), par le relais `/v1/telemetry` que construit la story 2.4 ; avant elle, les mesures restent sur l'Appareil.

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-3 — Jamais d'écrasement non envoyé** (hérité ; une mise à jour, une désinstallation ou une accroche ne remplace aucune Version locale non envoyée).
- **INV-4 — Conflit, deux versions** (hérité ; deux cartes).
- **INV-5 — Choix du joueur** (hérité ; aucune présélection).
- **INV-7 — Copie avant écriture** (hérité ; tenue par le Démon, montrée par `conflict.done`).
- **INV-8 — Historique** (hérité ; tenu par le Démon et le Service, montré par l'application).
- **INV-9 — Échec visible** (hérité ; un échec reste dans Problèmes jusqu'à sa résolution).
- **INV-10 — Auto-hébergé** (hérité ; distribution des clients par roketlab, sans service tiers pour le joueur).
- **INV-12 — Ressources bornées** (hérité ; conteneur de publication compris).
- **INV-13 — Trois langues** (hérité).
- **INV-14 — Aucun chemin à saisir** (hérité ; le sélecteur natif remplace tout champ de chemin).
- **INV-15 — Licence jamais otage** (hérité).
- **INV-16 — Aucune horloge d'appareil** (hérité ; tri par les heures du Service, durées en horloge monotone).
- **INV-17 — Premier rapprochement** (hérité).
- **INV-18 — Choix reporté** (hérité).
- **INV-19 — Rapports consentis** (hérité ; case non cochée par défaut).
- **INV-20 — Aucun mot de passe SyncSave** (hérité).

## Requirements

Coque de l'application et pilotage du Démon (AD-03, AD-22, ECR-16, ECR-22, ECR-24) :

- **E04-REQ-01 — Cliente de l'API locale :** L'application de bureau doit lire et changer l'état des Sauvegardes seulement par l'API locale du Démon.
- **E04-REQ-02 — Démon lancé :** WHEN l'application démarre sans Démon actif sur l'état local, l'application doit lancer le Démon livré avec elle.
- **E04-REQ-03 — Démon déjà actif :** WHEN un Démon tient déjà l'état local, l'application doit se connecter à ce Démon sans en lancer un second.
- **E04-REQ-04 — Jeton gardé :** L'application ne doit jamais écrire le jeton de l'API locale dans un journal ni le transmettre à sa vue web. `[HYPOTHÈSE]`
- **E04-REQ-05 — Démon injoignable :** IF l'API locale ne répond pas, THEN l'application doit afficher que la synchro est arrêtée et proposer de relancer le Démon.
- **E04-REQ-06 — Menu de notification :** L'application doit offrir dans la zone de notification la ligne d'état, « Synchroniser maintenant », « Ouvrir », « À trancher ({n}) » et « Quitter ».
- **E04-REQ-07 — Icône d'état :** L'application doit montrer par l'icône de notification l'état global : à jour, synchro en cours, attention, échec ou hors ligne.
- **E04-REQ-08 — Sans zone de notification :** IF le bureau Linux n'offre aucune zone de notification, THEN l'application doit garder une fenêtre réduite et continuer en arrière-plan. `[HYPOTHÈSE de l'UX]`
- **E04-REQ-09 — Une ligne par jeu :** La fenêtre Jeux doit présenter une ligne par jeu, avec ses émulateurs, sa pastille d'état et sa dernière activité.
- **E04-REQ-10 — Sept états :** L'application doit montrer chaque Sauvegarde dans un des sept états, par une icône et un mot.
- **E04-REQ-11 — Synchroniser maintenant :** WHEN le joueur clique « Synchroniser maintenant », l'application doit demander une synchro au Démon.
- **E04-REQ-12 — Problèmes listés :** WHILE un échec reste actif, l'application doit le lister dans Problèmes, avec sa cause, sa conséquence et son action.
- **E04-REQ-13 — Problème réglé :** WHEN le Démon ne rapporte plus un échec, l'application doit le retirer de Problèmes.
- **E04-REQ-14 — Toast jamais seul :** L'application ne doit porter aucun échec par un toast seul.
- **E04-REQ-15 — Aucune sauvegarde encore :** WHILE le Démon ne connaît aucune Sauvegarde, la fenêtre Jeux doit afficher le message d'attente de la première partie.
- **E04-REQ-16 — Hors ligne :** WHILE le Démon n'atteint pas le Service, l'application doit afficher « Hors ligne » sans bloquer aucun jeu.
- **E04-REQ-17 — Aucune date d'appareil pour trier :** L'application ne doit trier aucune Sauvegarde ni aucune Version selon une date venue d'un Appareil.
- **E04-REQ-18 — Trois langues :** L'application doit présenter chaque texte en anglais, en français et en espagnol, lu dans `i18n/`.
- **E04-REQ-19 — Langue du système :** WHEN l'application démarre pour la première fois, elle doit prendre la langue du système, ou l'anglais si cette langue manque.
- **E04-REQ-20 — Clavier :** L'application doit permettre chaque action au clavier, avec un focus visible.
- **E04-REQ-21 — Client typé :** Le client TypeScript de l'API locale doit être généré de `contracts/localapi/localapi-v1.yaml`, et la CI doit échouer s'il en diffère.
- **E04-REQ-22 — Job de CI :** La CI doit vérifier les types, le lint, les tests et la construction de l'application dans un job à part, sans changer les jobs Go.

Installation et distribution signée (AD-02, AD-16, AD-24) :

- **E04-REQ-23 — Installateur Windows :** La construction doit produire un installateur Windows qui installe l'application et le Démon pour l'utilisateur, sans droits d'administrateur. `[HYPOTHÈSE]`
- **E04-REQ-24 — Paquet Linux :** La construction doit produire un paquet Linux amd64 de l'application et du Démon, installable sans droits d'administrateur. `[HYPOTHÈSE : AppImage]`
- **E04-REQ-25 — Démon Linux seul :** La construction doit livrer le Démon Linux seul, avec une unité systemd utilisateur, pour les clients sans fenêtre.
- **E04-REQ-26 — Démarrage avec la session :** WHEN l'installation se termine, l'application doit démarrer avec la session de l'utilisateur.
- **E04-REQ-27 — Désinstallation sans perte :** WHEN le joueur désinstalle l'application, le désinstallateur doit garder l'état local du Démon et chaque dossier de sauvegarde.
- **E04-REQ-28 — Manifeste signé :** WHEN le fondateur publie une version des clients, l'outil de publication doit signer en Ed25519 le manifeste des binaires.
- **E04-REQ-29 — Clé distincte :** L'outil de publication doit refuser de signer le manifeste avec la clé du catalogue.
- **E04-REQ-30 — Publication par le Service :** Le Service doit servir sans authentification le dernier manifeste signé et les binaires qu'il nomme.
- **E04-REQ-31 — Vérification avant mise à jour :** WHEN le Démon trouve une version plus récente, il doit vérifier la signature du manifeste et l'empreinte de chaque binaire avant de l'installer.
- **E04-REQ-32 — Mise à jour refusée :** IF une signature ou une empreinte diffère, THEN le Démon doit refuser la mise à jour, garder la version en place et signaler l'échec.
- **E04-REQ-33 — Pas de retour en arrière :** IF le manifeste annonce une version antérieure à la version installée, THEN le Démon doit refuser la mise à jour.
- **E04-REQ-34 — Sans clé de production :** IF aucune clé publique de distribution de production n'est embarquée, THEN le Démon doit refuser toute mise à jour distante.
- **E04-REQ-35 — Clés embarquées :** La construction des clients doit embarquer les clés publiques du catalogue, de la licence et de la distribution lues dans le dépôt. `[HYPOTHÈSE]`
- **E04-REQ-36 — Mise à jour sans perte :** WHILE un envoi ou une écriture de Sauvegarde est en cours, le Démon ne doit installer aucune mise à jour.
- **E04-REQ-31a — Recherche automatique :** L'application de bureau doit chercher une version plus récente à son démarrage puis toutes les 24 heures d'horloge monotone, sans rien dire d'une recherche qui n'aboutit pas. `[Demande de l'utilisateur 2026-12-31 ; HYPOTHÈSE : délais]`
- **E04-REQ-31b — Un seul bouton :** WHEN une version plus récente est connue, l'application doit montrer sur son écran principal un bandeau avec un seul bouton, qui télécharge, installe et rouvre l'application.
- **E04-REQ-31c — Installation sans geste :** WHERE le réglage « Installer les mises à jour toutes seules » est actif (par défaut) `[HYPOTHÈSE]`, l'application doit installer la version quand personne ne regarde sa fenêtre, puis revenir sans fenêtre.
- **E04-REQ-36a — Jamais pendant un jeu :** WHILE un émulateur tourne, l'application ne doit ni télécharger ni installer ; elle le dit et reprend après.
- **E04-REQ-37 — Signature Windows facultative :** WHERE un certificat de signature de code est fourni à la CI, la construction doit signer l'installateur Windows. `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-24]`

Conflits, historique et restauration (CONF-1 à CONF-10, ECR-17 à ECR-20) :

- **E04-REQ-38 — Bandeau À trancher :** WHILE au moins un Conflit est ouvert, l'application doit afficher le bandeau « {n} sauvegardes à trancher ».
- **E04-REQ-39 — Un conflit à la fois :** L'application ne doit offrir aucune action qui tranche plusieurs Conflits à la fois. `[DÉCISION DÉLÉGUÉE 2026-12-07, UXQ-9]`
- **E04-REQ-40 — Deux cartes égales :** WHEN le joueur ouvre un Conflit, l'application doit montrer les deux Versions côte à côte, sans présélection ni badge.
- **E04-REQ-41 — Contenu de la carte :** La carte de version doit montrer l'origine, l'émulateur, la dernière session, l'état d'envoi, la date de l'Appareil, la taille et les fichiers modifiés.
- **E04-REQ-42 — Repère diffère :** L'application doit marquer d'un repère écrit chaque ligne de carte dont la valeur diffère entre les deux Versions.
- **E04-REQ-43 — Horloge douteuse :** IF une Version porte l'indicateur d'horloge douteuse, THEN l'application doit afficher `conflict.clock_warning` à côté de sa date.
- **E04-REQ-44 — Choix délibéré :** L'application doit activer « Reprendre cette version » seulement après la sélection d'une carte, sans bouton par défaut.
- **E04-REQ-45 — Choix appliqué :** WHEN le joueur clique « Reprendre cette version », l'application doit faire trancher le Conflit par le Démon, puis afficher `conflict.done`.
- **E04-REQ-46 — Plus tard :** WHEN le joueur choisit « Plus tard » ou appuie sur Échap, l'application doit laisser le Conflit ouvert.
- **E04-REQ-47 — Rien n'est supprimé :** Chaque écran de conflit doit afficher `conflict.reassure`.
- **E04-REQ-48 — Conflit à l'envoi :** WHEN un Conflit naît d'un envoi, l'application doit afficher un toast et le bandeau, sans ouvrir de modale.
- **E04-REQ-49 — Historique ordonné :** WHEN le joueur ouvre un jeu, l'application doit lister ses Versions gardées dans l'ordre des heures de réception du Service.
- **E04-REQ-50 — Non reprise :** WHEN un Conflit est tranché, l'historique doit présenter l'autre Version en tête, avec l'étiquette « Non reprise ».
- **E04-REQ-51 — Restauration confirmée :** WHEN le joueur choisit de reprendre une Version de l'historique, l'application doit demander confirmation par `restore.confirm`, sans bouton par défaut.
- **E04-REQ-52 — Restauration faite :** WHEN le joueur confirme une restauration, l'application doit la faire exécuter par le Démon.
- **E04-REQ-53 — Émulateur ouvert :** IF le Démon répond que l'émulateur de la Sauvegarde est ouvert, THEN l'application doit annoncer la reprise à la fermeture de l'émulateur.

Mise en route et première synchro (ECR-10 à ECR-15, ECR-21, ECR-25, OKR-5) :

- **E04-REQ-54 — Accueil sans compte :** WHEN l'application démarre sur un Appareil sans compte, elle doit proposer `account.start` et `account.join`.
- **E04-REQ-55 — Rien avant le compte :** WHILE l'Appareil n'a pas de compte, l'application ne doit offrir que la mise en route, la langue et « Quitter ».
- **E04-REQ-56 — Compte sans saisie :** WHEN le joueur choisit `account.start`, l'application doit faire créer le compte par le Démon, sans aucune saisie.
- **E04-REQ-57 — Code affiché :** WHEN le joueur choisit `account.join`, l'application doit afficher le Code d'appairage du Démon en deux groupes de 4, avec son compte à rebours.
- **E04-REQ-58 — Code renouvelé :** WHEN le Code d'appairage affiché expire, l'application doit afficher le nouveau code du Démon.
- **E04-REQ-59 — Ni mot de passe ni e-mail :** L'application ne doit demander ni mot de passe ni adresse e-mail pour le compte.
- **E04-REQ-60 — Rapports non cochés :** L'écran d'accueil doit présenter la case des rapports anonymes non cochée, avec ce qui part et ce qui ne part jamais.
- **E04-REQ-61 — Accord enregistré :** WHEN le joueur coche la case des rapports anonymes, l'application doit enregistrer son accord dans le Démon.
- **E04-REQ-62 — Aucun rapport sans accord :** IF le joueur n'a pas donné son accord, THEN le Démon ne doit envoyer aucun rapport.
- **E04-REQ-63 — Étapes :** Pendant la mise en route, l'application doit afficher « Étape {n} sur 4 » : Compte, Stockage, Détection, Premier envoi.
- **E04-REQ-64 — Stockages proposés :** WHEN le compte n'a pas de stockage, l'application doit proposer les stockages que le Démon déclare disponibles. `[HYPOTHÈSE]`
- **E04-REQ-65 — Seconde vague visible :** L'écran du stockage doit montrer Google Drive et Dropbox non sélectionnables, avec la mention `storage.later`. `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-9]`
- **E04-REQ-66 — Stockage repris :** WHEN l'Appareil rejoint un compte qui a déjà un stockage, l'application doit sauter le choix du stockage.
- **E04-REQ-67 — Stockage refusé :** IF le Démon rapporte l'échec du test du stockage, THEN l'application doit afficher la cause et rester sur le choix du stockage.
- **E04-REQ-68 — Détection seule :** WHEN le stockage est prêt, l'application doit lancer la détection du Démon et afficher chaque émulateur trouvé, sans chemin saisi.
- **E04-REQ-69 — Rien de protégé :** L'écran de détection doit afficher `detection.never`.
- **E04-REQ-70 — Résultat de la détection :** WHEN la détection finit, l'application doit afficher `detection.found` et le nombre de jeux à confirmer.
- **E04-REQ-71 — Aucun émulateur :** IF la détection ne trouve aucun émulateur, THEN l'application doit proposer le sélecteur de dossier natif et la liste des émulateurs pris en charge.
- **E04-REQ-72 — Liaison par le sélecteur :** WHEN le joueur choisit un dossier dans le sélecteur natif, l'application doit faire lier ce dossier par le Démon.
- **E04-REQ-73 — Aucun champ de chemin :** L'application ne doit offrir aucun champ où taper un chemin.
- **E04-REQ-74 (OKR-5) — Durée de la première synchro :** WHEN la première synchro réussit, le Démon doit enregistrer en horloge monotone la durée depuis le premier lancement de l'application.
- **E04-REQ-75 — Mesure interrompue :** IF l'Appareil redémarre pendant la mesure de la première synchro, THEN le Démon doit marquer la mesure « interrompue », sans la compléter par l'heure système.
- **E04-REQ-76 — Mesure envoyée :** WHEN le joueur a donné son accord, le Démon doit envoyer la durée de la première synchro au relais du Service. `[HYPOTHÈSE : relais de la story 2.4]`
- **E04-REQ-77 — Jeu à confirmer :** WHEN une Sauvegarde est à confirmer, l'application doit proposer « Oui », « Choisir un autre jeu » ou « Ignorer ».
- **E04-REQ-78 — Premier rapprochement :** IF un jeu du compte diffère du contenu local sans base commune, THEN l'application doit présenter sa carte de conflit avant le premier envoi.
- **E04-REQ-79 — Premier envoi :** WHEN le joueur continue après la détection, l'application doit afficher la progression par jeu, puis `first_sync.done` avec le nombre de sauvegardes.
- **E04-REQ-80 — Suite proposée :** WHEN la première synchro réussit, l'application doit proposer « Ajouter un autre appareil », avec `account.trial_hint` pendant l'essai.
- **E04-REQ-81 — Appareils :** L'onglet Appareils doit lister le nom, le type, la dernière activité et l'état de chaque Appareil, et permettre de le renommer ou de le retirer.
- **E04-REQ-82 — Code saisi :** WHEN le joueur saisit un Code d'appairage dans l'onglet Appareils, l'application doit le faire approuver par le Démon.
- **E04-REQ-83 — Retrait rassurant :** WHEN le joueur demande le retrait d'un Appareil, l'application doit dire qu'aucune sauvegarde n'est supprimée.

Réglages, clé de licence, licence suspendue et notifications (ECR-10, ECR-23, ECR-26, ECR-27) :

- **E04-REQ-84 — Clé à l'accueil :** WHEN le joueur choisit `account.key`, l'application doit transmettre au Démon la clé saisie ou collée.
- **E04-REQ-85 — Clé refusée :** IF le Démon refuse la clé de licence, THEN l'application doit afficher `licence.key_invalid`.
- **E04-REQ-86 — Réglages :** L'onglet Réglages doit offrir la langue, le démarrage avec la session, les rapports anonymes, le compte, la licence, le stockage et « À propos ».
- **E04-REQ-87 — Langue changée :** WHEN le joueur change la langue, l'application doit présenter chaque texte dans la nouvelle langue, sans redémarrer.
- **E04-REQ-88 — Accord retiré :** WHEN le joueur décoche les rapports anonymes, le Démon doit cesser tout envoi de rapport.
- **E04-REQ-89 — Licence affichée :** L'onglet Réglages doit afficher l'état de la licence et les jours d'essai restants, comptés par le Service.
- **E04-REQ-90 — Espace compte :** WHEN le joueur ouvre l'espace compte, l'application doit ouvrir dans le navigateur le lien d'accès que rend le Démon.
- **E04-REQ-91 — Licence suspendue :** WHILE le Démon expose une suspension pour la licence, l'application doit afficher ECR-27 dans la variante de sa cause.
- **E04-REQ-92 — Récupération gardée :** WHILE l'envoi est suspendu pour la licence, l'application doit garder ouverts « Récupérer mes sauvegardes », la restauration et l'export.
- **E04-REQ-93 — Achat sur le site :** WHEN le joueur choisit « Acheter la licence », l'application doit ouvrir dans le navigateur le lien d'achat que rend le Démon.
- **E04-REQ-94 — Notifications limitées :** L'application doit notifier le système seulement pour un Conflit détecté, un échec de plus de 15 minutes, un stockage déconnecté, un essai bientôt terminé ou, une fois par version, une mise à jour prête (2026-12-31). `[HYPOTHÈSE de l'UX : 15 min]`
- **E04-REQ-95 — Aucune notification de réussite :** L'application ne doit émettre aucune notification pour un envoi réussi.

Accroche au lancement et mesures (AD-17, OQ-17, OKR-3, OKR-4) :

- **E04-REQ-96 — Émulateur lancé :** WHEN un émulateur du catalogue démarre hors de `syncsave run`, le Démon doit récupérer les Têtes de ses Sauvegardes.
- **E04-REQ-97 — Aucune écriture pendant le jeu :** IF une Tête récupérée ne peut être écrite parce que l'émulateur tourne, THEN le Démon doit laisser la Sauvegarde « En retard », sans rien écrire.
- **E04-REQ-98 — Émulateur fermé :** WHEN un émulateur du catalogue se ferme, le Démon doit lancer l'envoi de ses Sauvegardes changées.
- **E04-REQ-99 — Porte bloquante :** WHEN le joueur lance `syncsave run -- <commande>`, le Démon doit finir la récupération avant de lancer la commande, en 10 secondes au plus.
- **E04-REQ-100 — Porte dépassée :** IF la récupération dépasse 10 secondes, THEN `syncsave run` doit lancer la commande et marquer les Sauvegardes concernées « Non vérifiée ».
- **E04-REQ-101 — Fin de commande :** WHEN la commande lancée par `syncsave run` se termine, le Démon doit lancer l'envoi des Sauvegardes changées.
- **E04-REQ-102 — Code de sortie :** `syncsave run` doit rendre le code de sortie de la commande lancée.
- **E04-REQ-103 — Conflit avant le jeu :** IF la récupération de `syncsave run` trouve un Conflit ouvert, THEN l'application doit présenter ce Conflit avant le lancement de la commande.
- **E04-REQ-104 — Plus tard au lancement :** WHEN le joueur reporte ce Conflit, `syncsave run` doit lancer la commande avec la version de cet Appareil.
- **E04-REQ-105 — Sans application :** IF aucune application n'est ouverte pendant `syncsave run`, THEN le Démon doit lancer la commande avec la version de cet Appareil et garder le Conflit ouvert.
- **E04-REQ-106 (OKR-4) — Délai d'envoi :** WHEN le Service accepte la Version envoyée après une sortie, le Démon doit enregistrer en horloge monotone la durée depuis la sortie.
- **E04-REQ-107 (OKR-3) — Session sans intervention :** WHEN une session de jeu se termine, le Démon doit enregistrer si la récupération et l'envoi ont réussi sans action du joueur.

Page de téléchargement et manifeste lisible par les futures versions (AD-22, AD-24) :

- **E04-REQ-108 — Page de téléchargement :** Le Service doit servir une page de téléchargement en anglais, en français et en espagnol, sans JavaScript.
- **E04-REQ-109 — Version publiée :** WHEN un manifeste signé par une clé embarquée dans le Service est publié, la page doit afficher la version du manifeste.
- **E04-REQ-110 — Fichier par plateforme :** La page doit montrer, pour Windows, Linux, Steam Deck et muOS, le lien, la taille lisible et le SHA-256 du fichier publié.
- **E04-REQ-111 — Étapes d'installation :** La page doit donner les étapes d'installation de chaque plateforme proposée.
- **E04-REQ-112 — Plateforme absente :** IF le manifeste ne nomme aucun fichier pour une plateforme, THEN la page ne doit pas proposer cette plateforme.
- **E04-REQ-113 — Fichier manquant :** IF un fichier nommé manque dans le dossier publié ou n'a pas la taille du manifeste, THEN la page ne doit pas le proposer.
- **E04-REQ-114 — Aucune version :** IF aucun manifeste n'a de signature valide pour les clés du Service, THEN la page doit dire qu'aucune version n'est disponible, avec un lien vers la liste d'attente.
- **E04-REQ-115 — Première version :** La page doit conseiller au joueur de garder une copie de ses sauvegardes avant d'installer cette première version.
- **E04-REQ-116 — Alerte SmartScreen :** WHERE l'installateur Windows n'est pas signé par un certificat, la page doit expliquer l'alerte SmartScreen de Windows.
- **E04-REQ-117 — Page non indexée :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` ne vaut pas `true`, la page doit porter `noindex`.
- **E04-REQ-118 — Page non annoncée :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` ne vaut pas `true`, aucune autre page du site ne doit mener à la page de téléchargement.
- **E04-REQ-119 — Lien d'accueil :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` vaut `true`, l'accueil doit mener à la page de téléchargement.
- **E04-REQ-120 — Page indexable :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` vaut `true`, la page ne doit pas porter `noindex`.
- **E04-REQ-121 — Plugin Decky au manifeste :** Le manifeste des binaires doit accepter le genre `decky` pour la cible `linux-amd64`.
- **E04-REQ-122 — Genre ou cible inconnu :** WHEN un manifeste signé nomme un genre ou une cible inconnus de forme valide, le Démon doit ignorer ce fichier sans refuser le manifeste.
- **E04-REQ-123 — Forme invalide :** IF un genre ou une cible du manifeste n'a pas la forme valide, THEN le Démon doit refuser le manifeste.
- **E04-REQ-124 — Signature stricte :** IF un genre ou une cible est inconnu de l'outil de publication, THEN l'outil doit refuser de signer.

Publication d'une version signée depuis GitHub, servie par roketlab (AD-09, AD-24) :

- **E04-REQ-125 — Clés du dépôt :** WHERE le dépôt liste des clés publiques de distribution, les paquets publiables de la CI doivent embarquer exactement ces clés.
- **E04-REQ-126 — Clé de test :** WHERE le dépôt ne liste aucune clé de distribution, les paquets de la CI doivent embarquer une clé de test jetée après la construction.
- **E04-REQ-127 — Version unique :** Chaque paquet publiable doit porter la version de l'application de bureau, Démon du plugin Decky et paquet muOS compris.
- **E04-REQ-128 — Version divergente :** IF un paquet publiable porte une autre version, THEN la CI doit échouer.
- **E04-REQ-129 — Adresse du Service :** Chaque Démon livré dans un paquet publiable doit connaître l'adresse publique du Service sans réglage du joueur.
- **E04-REQ-130 — Paquets en artefacts :** La CI de `main` doit garder en artefacts l'installateur Windows, l'AppImage, le Démon Linux brut, le plugin Decky et le paquet muOS.
- **E04-REQ-131 — Noms versionnés :** Chaque fichier publié doit porter sa version dans son nom.
- **E04-REQ-132 — Mise à jour Windows :** WHEN un manifeste signé annonce N+1 à une application N installée par NSIS, la CI doit constater l'application et le Démon en N+1.
- **E04-REQ-133 — Mise à jour AppImage :** WHEN un manifeste signé annonce N+1 à une AppImage N, la CI doit constater l'AppImage et son Démon en N+1.
- **E04-REQ-134 — Mise à jour du Démon seul :** WHEN un manifeste signé annonce N+1 à un Démon Linux seul installé en N, la CI doit constater ce Démon en N+1.
- **E04-REQ-135 — Mise à jour falsifiée :** IF le manifeste de l'essai est falsifié, THEN la CI doit constater le refus et la version N toujours en place.
- **E04-REQ-136 — Lancement à la main :** Le workflow de publication doit partir seulement d'un lancement manuel sur `main`.
- **E04-REQ-137 — Clés protégées :** Les clés privées de distribution et du catalogue doivent vivre dans deux environnements GitHub distincts, protégés par l'approbation du fondateur et limités à `main`.
- **E04-REQ-138 — Approbation avant signature :** Le workflow de publication doit attendre l'approbation du fondateur avant de recevoir la clé.
- **E04-REQ-139 — Approbation refusée :** IF le fondateur refuse l'approbation ou la laisse expirer, THEN rien ne doit être signé ni publié.
- **E04-REQ-140 — Artefacts de la CI verte :** WHEN le fondateur lance la publication, le workflow doit publier les artefacts de la CI verte de la tête de `main`, sans rien reconstruire.
- **E04-REQ-141 — CI absente ou rouge :** IF la CI de la tête de `main` n'est pas verte, THEN la publication doit échouer sans rien publier.
- **E04-REQ-142 — Version demandée fausse :** IF la version demandée n'est pas celle de l'application de bureau, THEN la publication doit échouer sans rien publier.
- **E04-REQ-143 — Version déjà dépassée :** IF la version demandée n'est pas plus récente que la version publiée, THEN la publication doit refuser de la remplacer.
- **E04-REQ-144 — Clé non embarquée :** IF la clé de signature n'est pas listée dans le dépôt au commit publié, THEN la publication doit échouer sans rien publier.
- **E04-REQ-145 — Signature isolée :** Le workflow doit signer dans un job à part, sur un runner hébergé par GitHub, seul à recevoir la clé, qu'il efface à la fin.
- **E04-REQ-146 — Remplacement sûr :** WHILE une version en remplace une autre, le manifeste servi doit nommer seulement des fichiers présents et complets.
- **E04-REQ-147 — Contrôle public :** WHEN la version est en place, le workflow doit contrôler par HTTPS la signature du manifeste, puis la taille et le SHA-256 de chaque fichier.
- **E04-REQ-148 — Étiquette :** WHEN le contrôle public réussit, le workflow doit poser l'étiquette Git `vX.Y.Z` sur le commit construit.
- **E04-REQ-149 — Contrôle public en échec :** IF le contrôle public échoue, THEN le workflow doit échouer sans poser d'étiquette.
- **E04-REQ-150 — Reprise :** WHEN la publication est relancée pour la version publiée avec des fichiers identiques, le workflow doit reprendre au contrôle public.
- **E04-REQ-151 — Clé jamais montrée :** La clé privée ne doit apparaître dans aucun journal, aucun artefact et aucune image.
- **E04-REQ-152 — Clé hors de roketlab :** Aucune clé privée de distribution ni du catalogue ne doit se trouver sur roketlab.
- **E04-REQ-153 — Envoi d'image retenté :** IF l'envoi d'une image vers GHCR échoue, THEN le workflow doit le retenter, trois essais sans avancer au plus, dix en tout ; un essai qui a envoyé une nouvelle couche ne compte pas (constaté le 2026-12-31). `[HYPOTHÈSE : trois et dix]`
- **E04-REQ-154 — Runbook :** Le runbook de roketlab doit décrire publier, corriger une mauvaise version, changer ou perdre une clé, et garder une copie des clés.
- **E04-REQ-155 — Scripts essayés :** La CI doit essayer les scripts du conteneur de publication avec des clés jetables.

### Mac (demande de l'utilisateur, 2027-01-01)

- **E04-REQ-156 — Un seul fichier :** L'application Mac doit être une image disque unique, pour Apple Silicon et Intel, qui contient l'application et son Démon.
- **E04-REQ-157 — À sa place :** WHILE l'application ne tourne pas depuis un dossier Applications, elle ne doit ni démarrer avec la session ni se mettre à jour, et doit dire d'y être glissée.
- **E04-REQ-158 — Au repos :** WHILE la fenêtre est fermée, l'application doit garder son icône de la barre des menus et quitter le Dock ; rouverte, elle doit montrer sa fenêtre, sans second exemplaire.
- **E04-REQ-159 — Démarrage :** WHEN la session s'ouvre, l'application installée doit démarrer sans fenêtre, sauf si le joueur l'a désactivé.
- **E04-REQ-160 — Émulateur ouvert :** WHILE un émulateur tourne, ou si la liste des processus est illisible, aucune sauvegarde reçue ne doit être écrite sous lui (INV-3).
- **E04-REQ-161 — Dossier refusé :** IF macOS refuse un dossier, THEN l'application doit le dire avec le geste à faire, et ne jamais tenir ses sauvegardes pour supprimées.
- **E04-REQ-162 — Mise à jour :** WHEN une version vérifiée s'installe, l'application doit être remplacée en un seul renommage, hors de tout jeu, sans toucher à l'état ni aux sauvegardes.
- **E04-REQ-163 — Retour arrière :** IF la nouvelle version ne démarre pas, THEN la précédente doit revenir et tourner, et la nouvelle ne doit plus s'installer d'elle-même.

Prouvé par `.github/workflows/mac.yml` sur Apple Silicon et Intel : `TestMacInstall`, `TestMacUpdate`, `TestMacAutomatic`, `TestMacRollback` (`packaging/updatetest/darwin_test.go`). Reste à la main, sur le Mac de l'utilisateur : la première ouverture bloquée par macOS, la question d'accès à Documents, et la mise à jour par-dessus une application téléchargée.

## Story Coverage Matrix

Ordre de construction : 4.4, 4.1, 4.2, 4.5, 4.6, 4.3, puis 4.7 et 4.8 en parallèle (4.7 fusionne la première).

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **4.4** | La coque Tauri et TypeScript pilote le Démon par l'API locale : zone de notification, fenêtre Jeux aux sept états, « Synchroniser maintenant », Problèmes ; outillage et job de CI | E04-REQ-01 à E04-REQ-22 | INV-9, INV-13, INV-16 | OKR-3 (échecs visibles) |
| **4.1** | L'application et le Démon s'installent sur Windows et Linux, démarrent avec la session et se mettent à jour par un manifeste signé servi par le Service | E04-REQ-23 à E04-REQ-37 | INV-3, INV-9, INV-16 | — |
| **4.2** | Le joueur tranche un Conflit sans présélection, le reporte, consulte l'historique et restaure une Version | E04-REQ-38 à E04-REQ-53 | INV-4, INV-5, INV-7, INV-8, INV-16, INV-18 | — |
| **4.5** | Mise en route sans mot de passe, choix du stockage, détection, liaison manuelle, premier rapprochement et premier envoi en moins de 10 minutes ; onglet Appareils | E04-REQ-54 à E04-REQ-83 | INV-13, INV-14, INV-16, INV-17, INV-19, INV-20 | OKR-5 |
| **4.6** | Réglages, clé de licence, ECR-27 quand la licence suspend l'envoi, notifications système | E04-REQ-84 à E04-REQ-95 | INV-13, INV-15, INV-19, INV-20 | — |
| **4.3** | La sauvegarde est récupérée avant le jeu et envoyée après, par la surveillance des processus ou `syncsave run` ; délai d'envoi et sessions mesurés | E04-REQ-96 à E04-REQ-107 | INV-3, INV-9, INV-16, INV-18 | OKR-3, OKR-4 |
| **4.7** | Le joueur télécharge sa version sur le site, seulement si sa signature est valide ; le manifeste accepte le plugin Decky et tolère les genres futurs | E04-REQ-108 à E04-REQ-124 | INV-9, INV-13, INV-16 | — |
| **4.8** | Le fondateur publie depuis GitHub une version essayée en CI, signée après son approbation et contrôlée par HTTPS | E04-REQ-125 à E04-REQ-155 | INV-3, INV-10, INV-12, INV-16 | — |

## Done when

- Dans GitHub Actions, le job de l'application passe (types, lint, tests, construction), et les jobs Go restent identiques et verts.
- Dans GitHub Actions, un test de bout en bout lance un Démon réel face à un Service de test, sert l'interface dans un navigateur et montre une Sauvegarde passer de « À envoyer » à « À jour » après « Synchroniser maintenant » (E04-REQ-11).
- Dans GitHub Actions, la mise en route simulée va de l'accueil à `first_sync.done` sans chemin saisi ni mot de passe, et la durée monotone est enregistrée (OKR-5, INV-14, INV-20).
- Dans GitHub Actions, un Conflit provoqué se tranche sans version présélectionnée, et « Plus tard » le garde ouvert (INV-5, INV-18) ; un échec reste dans Problèmes jusqu'à sa résolution (INV-9).
- Dans GitHub Actions, les installateurs Windows et Linux sont construits, et un manifeste falsifié est refusé par le Démon (AD-24).
- Dans GitHub Actions, une version N installée passe à N+1 sur Windows et Linux par un manifeste signé (E04-REQ-132 à E04-REQ-135).
- En exploitation, après la fusion de 4.7 et 4.8 : une première version est publiée, et la page de téléchargement la montre (E04-REQ-147).
- À la main, contrôle différé : installation sur un Windows et un Linux réels ; cinq tests observés avec des joueurs avant le lancement, médiane sous 10 minutes (OKR-5) ; installateur Windows signé avant la bêta publique, avec le moyen que l'utilisateur choisit (OQ-24).

## Boundaries

- Non-goal : interface manette et plugin Decky (E05) ; client des consoles (E06) ; application Android (E10).
- Non-goal : connexion WebDAV et Nextcloud et ses écrans de connexion (E08) ; ici seulement l'écran du choix, qui présente les stockages que le Démon déclare.
- Non-goal : ouverture de l'option hébergée aux joueurs (E09) ; achat, clé de licence et espace compte côté Service (E07).
- Non-goal : achat d'un certificat de signature de code Windows et choix de l'identité de l'éditeur : actes de l'utilisateur (OQ-24, OQ-31).
- Non-goal : relais `/v1/telemetry` du Service (story 2.4) ; ici seulement l'accord du joueur, les mesures et leur envoi.
- Non-goal : raccourcis Steam, ES-DE et intégration aux lanceurs (après le MVP, ou E05 pour Steam en mode Jeu).
- Touch point : Démon, API locale et moteur — consommés, et étendus par les opérations dont l'application a besoin ; owner : epic-synchro-switch-sur-pc.
- Touch point : compte, appairage, licence, clé, espace compte, achat — consommés par l'API locale ; owner : epic-comptes-appareils-licences (7.1, 7.2, 7.3, 7.4).
- Touch point : catalogue de départ, logique « jeu à confirmer », version du catalogue — consommés ; l'écran de liaison manuelle ECR-25 est porté ici ; owner : epic-catalogue-et-identite-des-jeux (3.3, 3.4).
- Touch point : Démon Linux empaqueté et distribution signée (AD-24) — produits ici par la story 4.1, consommés par epic-steam-deck-mode-jeu, epic-client-firmwares-alternatifs et epic-stockage-du-joueur.
- Touch point : clés publiques de licence et de distribution embarquées dans les clients — produites ici ; la paire de licence appartient à E07, la clé privée de distribution de production vit dans un environnement GitHub protégé (story 4.8, décision de l'utilisateur du 2026-12-22).
- Touch point : plugin Decky et paquet muOS — publiés ici par la story 4.8, avec leur version et l'adresse du Service ; owners : epic-steam-deck-mode-jeu (5.1) et epic-client-firmwares-alternatifs (6.1, 6.4).
- Touch point : clé de signature du catalogue — créée ici par la story 4.8 ; le premier catalogue distant reste à epic-catalogue-et-identite-des-jeux (3.1).
- Touch point : site public et ses gabarits — étendus ici par la page de téléchargement (4.7) ; owner : epic-page-et-precommandes.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E04 ; Invariants ; OKR (OKR-3, OKR-4, OKR-5)
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-02, AD-03, AD-16, AD-17, AD-21, AD-22, AD-24 ; Pile technique ; Monorepo ; États d'une Sauvegarde sur un Appareil
- contract — contracts/localapi/localapi-v1.yaml
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#résolution-des-conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-détat
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-02--installer-et-réussir-la-première-synchro-sur-pc
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Produit et vente ; Le 2026-12-08 : la V1 sans l'utilisateur ; Le 2026-12-22 : décision de l'utilisateur ; Ce qui reste à l'utilisateur

## Notes

- Open question: OQ-17 accroche au lancement (spike d'écriture pendant la liste de jeux d'Eden) ; OQ-24 signature de code Windows (utilisateur, coût) ; OQ-26 méthode de connexion (utilisateur) ; OQ-11 télémétrie (utilisateur). → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-17, penchant de l'architecture retenu (surveillance des processus des émulateurs du catalogue, plus `syncsave run -- <commande>` pour une porte bloquante), le spike de la story 3 fixe le détail ; OQ-24, pas de signature au prototype, signer avant la bêta publique de E04 avec le moyen le moins cher auquel l'utilisateur est éligible ; OQ-26, clé de licence et code d'appairage, aucun mot de passe ni e-mail ; OQ-11, rapports anonymes désactivés par défaut, activés seulement par accord explicite.
- Source conflict: L'UX (ECR-10) connecte par un code e-mail à 6 chiffres ; le PRD v1.6 retient la clé de licence et le code d'appairage. Le PRD l'emporte. → Résolu le 2026-12-07 : l'UX v1.1.0 suit le PRD (clé de licence et code d'appairage ; variante e-mail gardée si OQ-26 la retient). → Mis à jour le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-26 écarte la variante e-mail au MVP.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0 et UX v1.2.0 : aucune connexion par e-mail ; le choix du stockage (ECR-11) ne propose au MVP que le Service et WebDAV/Nextcloud, Google Drive et Dropbox en seconde vague (OQ-9) ; pas d'action groupée sur les conflits (UXQ-9) ; installateur Windows non signé au prototype, signé avant la bêta publique (OQ-24).
- Source conflict: L'architecture garde OKR-5 à 15 min Passable ; le PRD v1.6 fixe 10 min, que vise le « Fait quand » de E04. Le PRD l'emporte. → Résolu le 2026-12-07 : l'architecture v1.1.0 reprend 10 / 5 / 3 min.
- Open question: Recommandation : Sally (`ux-epic`) pour les écrans du bureau, Winston (`arch-epic`) pour l'accroche et le shell (Tauri v2 pressenti), dans des chats neufs. → Mis à jour le 2026-12-08 : voir la décision « Pas de prd-epic ».
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Porte d'epic levée : `after: [epic-synchro-switch-sur-pc]` devient `after: []`. La seule story restante de E02, la 2.4 (déploiement sur roketlab), attend un domaine que seul l'utilisateur peut choisir (OQ-4), alors que E04 n'a besoin que du Démon, de son API locale et du moteur, construits par les stories 2.1 à 2.3. E03 et E07 ont été levés pour la même raison le 2026-12-08. Les dépendances restent au niveau des stories : 4.4 après « 2.3 », 4.5 après « 7.1 » et « 3.4 », 4.6 après « 7.2 » et « 7.3 ».
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Pas de `prd-epic` : le PRD (E04, INV-3 à INV-20, OKR-3 à OKR-5), l'arch-spine (AD-03, AD-16, AD-17, AD-24, Pile technique) et l'UX (ECR-10 à ECR-27, CONF-1 à CONF-10, PARC-02, PARC-04, PARC-07 à PARC-11) fixent le fonctionnement et les cas d'échec ; les trous restants sont des `[HYPOTHÈSE]` listées ici. Recommandations non bloquantes, en chat neuf : Sally (`ux-epic` E04) pour les maquettes des écrans du bureau ; Winston (`arch-epic` E04) pour la coque, la couche native et les opérations ajoutées à l'API locale. Sans elles, les stories suivent EXPERIENCE.md et DESIGN.md, et les builders fixent les charges utiles dans `contracts/localapi/`.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupage pour une V1 prête sans l'utilisateur, en six stories sur une voie de code (`apps/desktop`, `packaging/`, Démon) : 4.4 (id neuf) pose la coque, l'outillage TypeScript et son job de CI, sans attendre E03 ni E07 ; 4.1 garde son id et devient l'installation et la distribution signée, parce que E05, E06 et E08 attendent « 4.1 » pour le Démon Linux empaqueté et AD-24, pas pour la mise en route ; la mise en route et la première synchro prennent l'id neuf 5, après 7.1, 3.4 et 4.2 (cartes de conflit du premier rapprochement) ; réglages, clé et licence suspendue prennent l'id neuf 6, après 7.2 et 7.3 ; 4.2 et 4.3 gardent leur id. L'ajout d'un appareil (onglet Appareils) passe de 4.3 à 4.5, où naît le compte. Ordre : 4.4, 4.1, 4.2, 4.5, 4.6, 4.3.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Les stories gardent `hitl: false` et aucun `plan_checkpoint`, pour se construire sans l'utilisateur. Les essais sur un Windows et un Linux réels, les cinq tests observés d'OKR-5 et la signature de code Windows figurent comme contrôles manuels différés dans les Verify et dans `Done when`.
- Assumption: Coque Tauri v2 avec vue système, interface en TypeScript et React : penchant de l'arch-spine (Pile technique) retenu ; versions épinglées au premier commit de la story 4.4. La couche native de la coque lit `localapi.addr` et `localapi.token` et relaie les appels ; la vue web ne voit jamais le jeton, et l'API locale reste sans CORS. `[HYPOTHÈSE]`
- Assumption: L'application lit l'état par l'API locale à intervalle court (environ 2 s), sans appel au Service : `GET /v1/status` ne touche que l'état local ; AD-17 interdit de sonder le stockage, pas le Démon local. `[HYPOTHÈSE]`
- Assumption: Installateur Windows par utilisateur (NSIS de Tauri) et AppImage sous Linux, installables sans droits d'administrateur, y compris en mode Bureau du Steam Deck, dont le système est en lecture seule. `[HYPOTHÈSE]`
- Assumption: Les clés publiques embarquées (catalogue, licence, distribution) sont des fichiers du dépôt lus à la construction ; la CI construit avec des paires de test ; sans clé publique de production, le Démon refuse toute mise à jour distante, comme il refuse tout catalogue distant (décision 3.1). La paire de distribution de production se génère sur le poste du fondateur, comme celle du catalogue (AD-09). `[HYPOTHÈSE]` → Remplacé le 2026-12-22 par l'utilisateur : les deux clés privées vivent dans des environnements GitHub protégés par son approbation.
- Assumption: L'outil de publication des clients est une commande du fondateur, placée dans `cmd/` à côté de `catalog-tool` ; le Service sert le manifeste et les binaires depuis un volume Docker en lecture seule. `[HYPOTHÈSE : emplacement et volume à reporter dans la section Monorepo et le déploiement de l'arch-spine]`
- Assumption: L'écran du stockage présente ce que le Démon déclare ; avant la story 8.1, seul le Service est déclaré, et la carte WebDAV/Nextcloud s'active quand le Démon la déclare. L'application ne décide pas qui reçoit l'option hébergée. `[HYPOTHÈSE]`
- Assumption: La mesure d'OKR-5 démarre quand l'application signale au Démon son premier lancement et s'arrête au premier envoi réussi ; un redémarrage du Démon pendant la mesure la marque « interrompue » (AD-16). Les mesures partent par le relais `/v1/telemetry` de la story 2.4 ; avant lui, une réponse 404 du Service garde la mesure sur l'Appareil, sans échec visible. `[HYPOTHÈSE]`
- Assumption: Une Tête récupérée pendant que l'émulateur tourne n'est pas écrite (E02-REQ-26) : la porte sûre est `syncsave run`. Si le spike de la story 4.3 montre qu'Eden ne lit la sauvegarde qu'au lancement d'un jeu, assouplir cette règle demande une décision d'architecture, pas une story. `[HYPOTHÈSE]`
- Open question: Quel stockage proposer aux joueurs de la bêta si la story 8.1 (WebDAV) n'est pas prête : le Service, c'est-à-dire l'option hébergée que E09 n'ouvre que sur demande mesurée, ou attendre 8.1 ? (utilisateur ; ne bloque pas la construction, l'écran suit ce que le Démon déclare)
- Open question: Identité de l'éditeur dans « À propos », dans les métadonnées de l'installateur et du certificat de signature Windows (OQ-31) : un emplacement marqué en attendant. (utilisateur ; ne bloque pas la construction)
- Open question: Raccourci du bureau qui lance un émulateur par `syncsave run` : aucun écran de l'UX ne le décrit ; l'accroche marche sans lui, par la surveillance des processus et par `syncsave run` dans n'importe quel lanceur. (Sally, `ux-epic` E04 ; ne bloque pas)
- Decision: 2026-12-22 — L'utilisateur a accepté (« Vas-y ») deux stories de plus : 4.7, la page de téléchargement, et 4.8, la publication d'une version, avec les clés privées de distribution et du catalogue dans des environnements GitHub protégés (AD-09 et AD-24 amendées). Sans elles, aucun joueur ne peut installer SyncSave.
- Parked: « Relier cet appareil à un autre compte » (ECR-26, Réglages > Compte) demande une opération que 7.1 ne prévoit pas ; à reprendre après 7.1 avec E07.
- Decision: 2027-01-01 : repère pendant le jeu, demandé par l'utilisateur (ECR-28). Le Démon dit quoi afficher (`GET /v1/play`, ni disque ni verrou) et envoie la dernière sauvegarde (`POST /v1/play/send`) ; la coque affiche, par une fenêtre Win32 à part (`apps/desktop/src-tauri/overlay`), sans injection, sans crochet clavier et sans lecture de la mémoire du jeu.
- Assumption: Un jeu en plein écran exclusif peut cacher le repère ; aucun contournement. Le rappel compte le temps joué sur l'horloge monotone du Démon ; un changement de date d'un fichier sans changement de contenu compte comme une sauvegarde, ce qui ne peut que retarder un rappel. `[HYPOTHÈSE]`
- Decision: 2027-01-01 : parcours joueur, jeu, sauvegarde, demandé par l'utilisateur (ECR-29, ECR-16, ECR-17, AD-25). « Qui joue ? » s'ouvre toujours en premier, même avec un seul joueur : sa décision. Seul l'écran change, plus deux informations : l'origine de chaque Tête (`head_info`, donnée par le Service) et le rang stable de chaque joueur (`rank`). Aucune règle de changement de sauvegarde n'est ajoutée ni affaiblie.
- Decision: 2027-01-01 : l'étagère, demandée par l'utilisateur après Boxshelf (« comme sur Netflix, notre profil, ensuite le jeu, et ensuite la save »), dans la 0.5.0 (ECR-16, ECR-17). Elle remplace la liste « Les jeux de … » et l'écran « Quelle sauvegarde ? ». « Jouer » passe par `POST /v1/games/open`, l'image par `GET /v1/game-images` ; un Démon plus ancien garde tout consultable, sans « Jouer ».
- Decision: 2027-01-01 : E04-REQ-09 se lit « un jeu, une place sur l'étagère » ; E04-REQ-17 tient : le dernier joué vient de la date du Service, le reste est trié par console et par nom.
- Decision: 2027-01-01 : l'utilisateur garde les cartouches dessinées et veut passer facilement aux jaquettes, et retour (ECR-16). L'accord pour télécharger ne se demande qu'au premier passage aux jaquettes, quand il en manque.
- Assumption: Le choix de départ est « Cartouches ». `[HYPOTHÈSE]`
- Assumption: La recherche apparaît à partir de 13 jeux ; l'ordre de l'étagère se fixe à l'ouverture ; Entrée sur un jeu mène à « Jouer » sans le lancer. `[HYPOTHÈSE]`
- Assumption: La manette n'est essayée qu'avec une manette simulée ; sur Linux, WebKitGTK peut ne pas la donner à la page, et rien n'en dépend. `[HYPOTHÈSE]`
- Decision: 2027-01-01 : l'étagère, décidée par l'utilisateur (AD-26). `GET /v1/library` donne le nom de la console, l'image et si « Jouer » ouvre le jeu ; `GET /v1/game-images` donne l'image ; `POST /v1/games/open` met la sauvegarde en place puis ouvre le jeu. Les lanceurs tiers et les raccourcis restent hors périmètre.
- Decision: 2027-01-01 : les jaquettes téléchargées, décidées par l'utilisateur, qui connaît le risque sur les droits (AD-27). `GET` et `POST /v1/covers` portent l'accord du joueur, ce que l'étagère montre et les sources ; `POST /v1/covers/remove` retire une jaquette ; `cover_id`, `icon_id` et `cover_source` s'ajoutent à chaque jeu de `GET /v1/library`. Source : GameTDB, par le code du jeu, depuis l'appareil. Aucune vraie image dans les essais ; l'écran vient sur `etagere-pc`.
- Decision: 2027-01-01 : « Jouer » laisse la place au jeu, puis l'étagère revient (ECR-17, ECR-26). La coque seule s'en charge (`play.rs`, `program.rs`) : elle reconnaît le programme que le Démon vient de lancer, le met devant, cache la fenêtre, et attend sa fin par le système (poignée de processus, pidfd, kqueue), sans rien demander plus souvent pendant le jeu. Ni le contrat de l'API locale ni les permissions de la vue web ne changent.
- Assumption: Retour par défaut ; 15 s pour qu'un émulateur démarre, 60 s pour qu'il montre sa fenêtre ; pas de retour après deux heures de veille. `[HYPOTHÈSE]`
- Assumption: Un émulateur qui se relance lui-même (sa propre mise à jour) ne ramène pas la fenêtre. `[HYPOTHÈSE]`
- Assumption: Le premier lancement d'un émulateur qui n'est pas à côté de ses données se fait encore à la main : SyncSave apprend alors où il est (`no_program` avant). `[HYPOTHÈSE]`
- Assumption: Créer un joueur ne le fait pas jouer, il faut encore l'appuyer ; une fenêtre fermée puis rouverte dans les vingt secondes revient où elle était, sans redemander qui joue. `[HYPOTHÈSE]`
