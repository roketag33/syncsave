---
id: 5
type: story
title: "Un joueur installe l'application et réussit sa première synchro en moins de 10 minutes"
parent: epic-application-de-bureau
covers: [E04-REQ-54, E04-REQ-55, E04-REQ-56, E04-REQ-57, E04-REQ-58, E04-REQ-59, E04-REQ-60, E04-REQ-61, E04-REQ-62, E04-REQ-63, E04-REQ-64, E04-REQ-65, E04-REQ-66, E04-REQ-67, E04-REQ-68, E04-REQ-69, E04-REQ-70, E04-REQ-71, E04-REQ-72, E04-REQ-73, E04-REQ-74, E04-REQ-75, E04-REQ-76, E04-REQ-77, E04-REQ-78, E04-REQ-79, E04-REQ-80, E04-REQ-81, E04-REQ-82, E04-REQ-83]
okrs: [OKR-5]
invariants: [INV-13, INV-14, INV-16, INV-17, INV-19, INV-20]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
after: [1, 2, "7.1", "3.4"]
refined: true
hitl: false
risk: high
---

# Un joueur installe l'application et réussit sa première synchro en moins de 10 minutes

## Description

La mise en route du bureau (ECR-10 à ECR-15) en quatre étapes : compte créé sans saisie ou rejoint par un Code d'appairage (7.1), choix du stockage parmi ceux que le Démon déclare, détection des émulateurs du catalogue sans chemin saisi (3.4), liaison manuelle par le sélecteur natif et jeux à confirmer (ECR-25, 3.3), premier rapprochement par les cartes de la story 4.2, puis premier envoi et `first_sync.done`. Le Démon mesure la durée en horloge monotone (OKR-5) ; l'onglet Appareils (ECR-21) accepte le code d'un nouvel Appareil. Cette story porte l'Outcome de l'epic (UJ-1, UJ-5, PARC-02, PARC-04, PARC-11). Personne n'intervient pendant la construction ; les cinq tests observés sont un contrôle différé.

## Requirements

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
- **E04-REQ-64 — Stockages proposés :** WHEN le compte n'a pas de stockage, l'application doit proposer les stockages que le Démon déclare disponibles.
- **E04-REQ-65 — Seconde vague visible :** L'écran du stockage doit montrer Google Drive et Dropbox non sélectionnables, avec la mention `storage.later`.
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
- **E04-REQ-76 — Mesure envoyée :** WHEN le joueur a donné son accord, le Démon doit envoyer la durée de la première synchro au relais du Service.
- **E04-REQ-77 — Jeu à confirmer :** WHEN une Sauvegarde est à confirmer, l'application doit proposer « Oui », « Choisir un autre jeu » ou « Ignorer ».
- **E04-REQ-78 — Premier rapprochement :** IF un jeu du compte diffère du contenu local sans base commune, THEN l'application doit présenter sa carte de conflit avant le premier envoi.
- **E04-REQ-79 — Premier envoi :** WHEN le joueur continue après la détection, l'application doit afficher la progression par jeu, puis `first_sync.done` avec le nombre de sauvegardes.
- **E04-REQ-80 — Suite proposée :** WHEN la première synchro réussit, l'application doit proposer « Ajouter un autre appareil », avec `account.trial_hint` pendant l'essai.
- **E04-REQ-81 — Appareils :** L'onglet Appareils doit lister le nom, le type, la dernière activité et l'état de chaque Appareil, et permettre de le renommer ou de le retirer.
- **E04-REQ-82 — Code saisi :** WHEN le joueur saisit un Code d'appairage dans l'onglet Appareils, l'application doit le faire approuver par le Démon.
- **E04-REQ-83 — Retrait rassurant :** WHEN le joueur demande le retrait d'un Appareil, l'application doit dire qu'aucune sauvegarde n'est supprimée.

Critères propres à la story :

- Les opérations du compte et de l'appairage sont celles que la story 7.1 ajoute à l'API locale ; les opérations de stockage, de consentement et de mesure ajoutées ici doivent figurer dans `contracts/localapi/localapi-v1.yaml` et exister en sous-commande (AD-03).
- L'événement de la première synchro doit figurer dans `contracts/telemetry/events.schema.json` (Index des contrats : « E02 crée ; E04 complète ») ; la durée est en millisecondes entières, sans heure murale ni chemin ni nom de jeu (AD-16, AD-21).
- La dernière activité d'un Appareil doit être une heure du Service (INV-16).
- Le sélecteur de dossier doit être celui du système, ouvert par la couche native ; la vérification de la disposition attendue est faite par le Démon (`POST /v1/links`).
- Le nom d'un jeu Switch absent du catalogue embarqué doit s'afficher par `catalog.unknown_title`, avec son TitleID (UXQ-7).

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues), `INV-14` (aucun chemin à saisir), `INV-16` (durée en horloge monotone, dernière activité du Service), `INV-17` (premier rapprochement : un Conflit, jamais un remplacement), `INV-19` (case non cochée, aucun rapport sans accord), `INV-20` (aucun mot de passe).
- Must not change : la création de compte et l'appairage du Service (7.1) ; la détection et la logique « jeu à confirmer » (3.3, 3.4) ; les cartes de conflit de la story 4.2 ; l'enrôlement du fondateur (`syncsave enroll`) reste disponible.
- Hors de cette story : clé de licence à l'accueil et dans les réglages (4.6) ; connexion WebDAV et Nextcloud (E08) ; ouverture de l'option hébergée (E09) ; relais `/v1/telemetry` du Service (2.4).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-54, E04-REQ-55, E04-REQ-59 | premier lancement sur un Démon sans compte | deux choix, aucun autre onglet ; aucun champ mot de passe ni e-mail | test de composant |
| E04-REQ-56 | `account.start` | compte créé par le Démon, sans question ; étape suivante affichée | test de bout en bout, Service de test |
| E04-REQ-57, E04-REQ-58 | `account.join`, puis expiration du code (horloge du Service simulée) | code `XXXX-XXXX` avec compte à rebours ; nouveau code affiché seul | test de bout en bout |
| E04-REQ-60, E04-REQ-61, E04-REQ-62 | mise en route sans cocher la case, puis en la cochant | aucune requête vers `/v1/telemetry` sans accord ; accord lu dans le Démon après la case cochée | test négatif sur un Service de test qui compte les requêtes |
| E04-REQ-63 | chaque étape | « Étape n sur 4 » juste | test de composant |
| E04-REQ-64, E04-REQ-65 | Démon qui déclare seulement le Service | carte du Service sélectionnable ; Google Drive et Dropbox visibles, inactifs, `storage.later` | test de composant |
| E04-REQ-66 | second Démon qui rejoint un compte doté d'un stockage | étape Stockage sautée | test de bout en bout |
| E04-REQ-67 | test du stockage en échec | cause affichée ; étape Stockage gardée | test de composant |
| E04-REQ-68, E04-REQ-69, E04-REQ-70 | dossiers simulés d'Eden et de Lichii aux emplacements par défaut | émulateurs listés un à un ; `detection.never` ; `detection.found` et nombre de jeux à confirmer | test de bout en bout |
| E04-REQ-71, E04-REQ-72, E04-REQ-73 | aucun émulateur, puis dossier choisi par le sélecteur | sélecteur et liste proposés ; dossier lié par `POST /v1/links` ; aucun champ de chemin dans tout l'arbre de l'interface | test de bout en bout, sélecteur simulé ; recherche d'`input` de chemin |
| E04-REQ-74 (OKR-5) | première synchro réussie 4 min après le premier lancement, horloge monotone simulée | durée de 240 000 ms enregistrée par le Démon | test unitaire du Démon |
| E04-REQ-75 | redémarrage du Démon pendant la mesure | mesure marquée « interrompue », jamais complétée | test unitaire du Démon |
| E04-REQ-76 | accord donné, Service de test avec relais simulé, puis Service qui répond 404 | événement reçu par le relais ; avec 404, mesure gardée et aucun échec visible | test d'intégration |
| E04-REQ-77 | Sauvegarde à confirmer rendue par le Démon | trois actions ; « Oui » confirme la liaison | test de composant |
| E04-REQ-78 | compte avec une Version différente du contenu local, sans base commune | carte de conflit avant le premier envoi ; aucun remplacement | test de bout en bout, deux Démons simulés |
| E04-REQ-79, E04-REQ-80 | « Continuer » après la détection | progression par jeu, `first_sync.done` avec le nombre, « Ajouter un autre appareil » et `account.trial_hint` | test de bout en bout |
| E04-REQ-81, E04-REQ-82, E04-REQ-83 | code affiché par un second Démon saisi dans l'onglet Appareils ; renommage ; retrait | second Démon relié ; nom changé ; message « aucune sauvegarde supprimée » | test de bout en bout |

Verify: Dans GitHub Actions, un Démon neuf face à un Service de test et des dossiers d'émulateurs simulés : l'interface servie au navigateur va de l'accueil à `first_sync.done` sans aucun champ de chemin ni mot de passe, la durée monotone est enregistrée et aucun rapport ne part sans accord ; un second Démon rejoint le compte par un code saisi dans l'onglet Appareils. Contrôle manuel différé : cinq tests observés avec des joueurs sur des PC réels, médiane sous 10 minutes (OKR-5, palier Passable).

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-02--installer-et-réussir-la-première-synchro-sur-pc
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-04--second-pc--rapprochement-et-reprise
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-11--émulateur-hors-emplacement-par-défaut-jeu-à-confirmer
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-de-composants
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-13, AD-14, AD-16, AD-21)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section OKR (OKR-5) ; Parcours UJ-1, UJ-5
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve, née du redécoupage de l'ancienne 4.1 : elle garde son Outcome (OKR-5) et ses attentes sur 7.1 et 3.4, et reçoit l'onglet Appareils, venu de l'ancienne 4.3. Les cinq tests observés deviennent un contrôle manuel différé ; hitl passe à false.
- Assumption: L'écran du stockage présente ce que le Démon déclare ; avant la story 8.1, seul le Service est déclaré ; la carte WebDAV/Nextcloud s'active quand le Démon la déclare. `[HYPOTHÈSE]`
- Assumption: La mesure démarre quand l'application signale au Démon son premier lancement, et s'arrête au premier envoi réussi. `[HYPOTHÈSE]`
- Assumption: Le relais `/v1/telemetry` naît avec la story 2.4 ; avant lui, le Démon garde la mesure et ne signale aucun échec. `[HYPOTHÈSE]`
- Open question: Quel stockage proposer aux joueurs de la bêta si la story 8.1 n'est pas prête : le Service (option hébergée, que E09 n'ouvre que sur demande mesurée) ou attendre 8.1 ? (utilisateur ; ne bloque pas la construction)
- Contrôle en plus (risque élevé) : un appairage abandonné pendant l'attente du code ne doit laisser aucun compte à moitié créé sur l'Appareil ; l'accueil reste proposé.
