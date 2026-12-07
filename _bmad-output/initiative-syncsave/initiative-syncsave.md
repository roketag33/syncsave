---
type: initiative
title: "SyncSave — synchronisation des sauvegardes de jeux émulés et recompilés entre appareils"
parent: none
okrs: [OKR-1, OKR-2, OKR-3, OKR-4, OKR-5, OKR-6, OKR-7]
sources:
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - NOTES-REPRISE.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
companions:
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
risk: high
---

# SyncSave — synchronisation des sauvegardes de jeux émulés et recompilés entre appareils

## Description

Quand l'initiative aboutit, un joueur qui émule sur plusieurs appareils reprend sa partie partout, sans réglage et sans jamais perdre une progression, grâce à un client par appareil et un service auto-hébergé sur roketlab. Le contrat vient du [PRD v1.6.0](prd-syncsave/prd-syncsave.md), source de vérité ; [l'architecture](arch-spine-syncsave/arch-spine-syncsave.md) et [le système UX](ux-system-syncsave/EXPERIENCE.md) le complètent. La porte de validation fixée par l'utilisateur ordonne le travail : accords de paiement et marques, page (E01), prototype (E02), puis MVP (E03 à E09) ; Android (E10) suit le MVP.

## Outcome

Le joueur Switch émulé, puis le joueur multi-appareils, retrouvent la dernière version de leurs sauvegardes sur chaque appareil sans intervention dans au moins 95 % des sessions (OKR-3), après une demande prouvée par 300 inscrits et 50 précommandes (OKR-1, OKR-2).

## OKRs

Paliers et mesures repris du [PRD, section OKR](prd-syncsave/prd-syncsave.md#okr). Seuls les Passable d'OKR-1 et d'OKR-2 sont des décisions de l'utilisateur ; les autres paliers sont des hypothèses de John (OQ-10).

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Children |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-1 | inscrits sur la liste d'attente, venus d'au moins deux communautés | 0 | 300 en 4 semaines | 600 [HYPOTHÈSE] | 1 500 [HYPOTHÈSE] | compteur de la liste d'attente ; lu à J+28 après l'ouverture | E01 |
| OKR-2 | précommandes payées, à l'un des prix testés | 0 | 50 | 100 [HYPOTHÈSE] | 250 [HYPOTHÈSE] | tableau de bord du fournisseur de paiement ; lu à J+28 | E01, E07 |
| OKR-3 | part des sessions dont la sauvegarde est récupérée avant le jeu et envoyée après, sans action du joueur | — | 95 % [HYPOTHÈSE] | 99 % [HYPOTHÈSE] | 99,9 % [HYPOTHÈSE] | journaux du service et rapports anonymes consentis (OQ-11) ; chaque semaine après le lancement | E02, E04, E05, E06, E08, E09 ; E10 après le MVP |
| OKR-4 | délai sortie du jeu → acceptation de la version par le service, p95, réseau présent | — | 60 s [HYPOTHÈSE] | 15 s [HYPOTHÈSE] | 5 s [HYPOTHÈSE] | durée en horloge monotone mesurée par le client (INV-16), rapports anonymes ; chaque semaine | E02, E04, E05, E06, E09 |
| OKR-5 | temps installation → première synchro réussie, sans chemin saisi, médiane | — | 10 min [HYPOTHÈSE] | 5 min [HYPOTHÈSE] | 3 min [HYPOTHÈSE] | durée en horloge monotone mesurée par le client ; 5 tests observés avant le lancement ; à chaque version | E03, E04, E05, E06, E07, E08 ; E10 après le MVP |
| OKR-6 | part des émulateurs du catalogue installés trouvés sans chemin saisi | — | 85 % [HYPOTHÈSE] | 95 % [HYPOTHÈSE] | 99 % [HYPOTHÈSE] | rapports anonymes : détection seule ou liaison à la main ; chaque mois | E02, E03 |
| OKR-7 | licences payées la première année | 0 | 300 [HYPOTHÈSE] | 1 000 [HYPOTHÈSE] | 5 000 [HYPOTHÈSE] | fournisseur de paiement ; chaque mois, bilan à M+12 | E07 |

Contre-mesures (PRD) : CM-1 zéro perte (un cas gèle les nouvelles fonctions), CM-2 conflits sous 1 %, CM-3 pile sous 1 cœur au p95, CM-4 liaisons fausses sous 0,5 %, CM-5 remboursements sous 5 %.

## Capabilities

| ID | Capability / Workstream | Owning Children | OKRs Moved |
| --- | --- | --- | --- |
| E01 | Page de présentation et précommandes (CAP-1, CAP-3, CAP-8) ; le Service naît ici sur roketlab | epic-page-et-precommandes | OKR-1, OKR-2 |
| E02 | Synchro de bout en bout des sauvegardes Switch sur PC (CAP-2, CAP-3, CAP-4) | epic-synchro-switch-sur-pc | OKR-3, OKR-4, OKR-6 |
| E03 | Catalogue d'adaptateurs et identité des jeux (CAP-4) | epic-catalogue-et-identite-des-jeux | OKR-5, OKR-6 |
| E04 | Application de bureau Windows et Linux (CAP-5) | epic-application-de-bureau | OKR-3, OKR-4, OKR-5 |
| E05 | Steam Deck en mode Jeu (CAP-6) | epic-steam-deck-mode-jeu | OKR-3, OKR-4, OKR-5 |
| E06 | Client des consoles portables Linux à firmware alternatif (CAP-7) | epic-client-firmwares-alternatifs | OKR-3, OKR-4, OKR-5 |
| E07 | Comptes, appareils et licences (CAP-8) | epic-comptes-appareils-licences | OKR-2, OKR-5, OKR-7 |
| E08 | Stockage du joueur (CAP-2, CAP-9) | epic-stockage-du-joueur | OKR-3, OKR-5 |
| E09 | Option hébergée ouverte aux joueurs (CAP-3) | epic-option-hebergee | OKR-3, OKR-4 |
| E10 | Application Android, juste après le MVP (CAP-10) | epic-application-android | OKR-3, OKR-5 |
| CAP-1 | Validation de la demande : page, liste d'attente, sondage, précommandes | epic-page-et-precommandes | OKR-1, OKR-2 |
| CAP-2 | Moteur de synchro sans perte : comparaison à trois points, versions, conflits, historique | epic-synchro-switch-sur-pc, epic-stockage-du-joueur | OKR-3, OKR-4 |
| CAP-3 | Service auto-hébergé : page, espace compte web, API, métadonnées, stockage portable sur roketlab | epic-page-et-precommandes, epic-synchro-switch-sur-pc, epic-option-hebergee | OKR-1, OKR-3, OKR-4 |
| CAP-4 | Détection et identité des sauvegardes : adaptateurs, catalogue, traduction d'identifiants | epic-synchro-switch-sur-pc, epic-catalogue-et-identite-des-jeux | OKR-5, OKR-6 |
| CAP-5 | Expérience de bureau Windows et Linux | epic-application-de-bureau | OKR-3, OKR-4, OKR-5 |
| CAP-6 | Expérience Steam Deck en mode Jeu | epic-steam-deck-mode-jeu | OKR-3, OKR-4, OKR-5 |
| CAP-7 | Client des consoles à firmware alternatif | epic-client-firmwares-alternatifs | OKR-3, OKR-4, OKR-5 |
| CAP-8 | Comptes, appareils, licences, paiement | epic-page-et-precommandes, epic-comptes-appareils-licences | OKR-2, OKR-7 |
| CAP-9 | Stockage du joueur | epic-stockage-du-joueur | OKR-3, OKR-5 |
| CAP-10 | Client Android | epic-application-android | OKR-3, OKR-5 (après le MVP) |

## Invariants

Texte de référence : [PRD, section Invariants](prd-syncsave/prd-syncsave.md#invariants), précisions v1.6 comprises.

- **INV-1 — Sauvegardes seulement :** SyncSave doit transférer uniquement des sauvegardes en jeu.
- **INV-2 — Aucun contenu protégé :** SI un fichier est une ROM, un BIOS, une clé ou un firmware, ALORS SyncSave doit l'exclure de toute synchro.
- **INV-3 — Jamais d'écrasement non envoyé :** SI une version locale n'a pas encore été envoyée, ALORS le moteur de synchro doit refuser de la remplacer.
- **INV-4 — Conflit, deux versions :** SI la version locale et la version du serveur ont changé depuis la dernière synchro, ALORS le moteur de synchro doit garder les deux versions.
- **INV-5 — Choix du joueur :** SI un conflit existe, ALORS le client doit demander au joueur quelle version reprendre.
- **INV-6 — Jamais l'horloge :** Le moteur de synchro doit décider sur l'empreinte du contenu, jamais sur la date de modification.
- **INV-7 — Copie avant écriture :** Le client doit archiver la version locale avant d'écrire une version reçue.
- **INV-8 — Historique :** Le stockage de SyncSave doit garder au moins les 10 dernières versions de chaque sauvegarde, y compris dans le stockage du joueur (précision v1.6).
- **INV-9 — Échec visible :** SI une synchro échoue, ALORS le client doit signaler l'échec au joueur.
- **INV-10 — Auto-hébergé :** Le service SyncSave doit tourner en conteneurs Docker sur roketlab, sans cloud tiers.
- **INV-11 — Stockage portable :** Le service SyncSave doit accéder au stockage des sauvegardes uniquement par une interface portable.
- **INV-12 — Ressources bornées :** Chaque conteneur de la pile SyncSave doit déclarer une limite de processeur et une limite de mémoire.
- **INV-13 — Trois langues :** Chaque texte présenté au joueur doit exister en anglais, en français et en espagnol.
- **INV-14 — Aucun chemin à saisir :** SI un émulateur du catalogue est installé à son emplacement par défaut, ALORS le client doit le trouver sans chemin saisi.
- **INV-15 — Licence jamais otage :** SI la licence ne peut pas être vérifiée ou a expiré, ALORS le client doit laisser le joueur récupérer ses sauvegardes.
- **INV-16 — Aucune horloge d'appareil :** SyncSave ne doit fonder aucune décision, aucun ordre de présentation et aucune mesure sur l'horloge d'un appareil.
- **INV-17 — Premier rapprochement :** SI un appareil rejoint le compte avec une sauvegarde locale différente de la version du compte, sans base commune, ALORS le moteur de synchro doit ouvrir un conflit.
- **INV-18 — Choix reporté :** SI le joueur reporte le choix d'un conflit, ALORS le client doit lancer le jeu avec la version de cet appareil, et le moteur doit garder le conflit ouvert.
- **INV-19 — Rapports consentis :** SI le joueur n'a pas donné son accord explicite, ALORS le client ne doit envoyer aucun rapport d'erreur ni d'usage ; avec l'accord, seulement au service SyncSave.
- **INV-20 — Aucun mot de passe SyncSave :** Le compte SyncSave ne doit exiger aucun mot de passe, ni à la connexion, ni à l'ajout d'un appareil.

Contrainte de code fixée par l'utilisateur : code fermé, monorepo, dépôt GitHub privé.

## Done when

- La porte 2 est lue à J+28 de l'ouverture de la page : compteurs d'OKR-1 (par communauté) et d'OKR-2 relevés par le fondateur (E01).
- La porte 3 est passée : le « Fait quand » de E02 est démontré et aucune sauvegarde non envoyée n'a été remplacée (INV-3, CM-1).
- Chaque epic du MVP (E03 à E09) démontre son « Fait quand » du PRD ; la première synchro observée sur 5 tests tient le palier Passable d'OKR-5.
- Après le lancement, OKR-3 et OKR-4 sont lus chaque semaine au palier Passable au moins, avec CM-1 à zéro et CM-3 sous 1 cœur au p95.
- Chaque texte présenté au joueur existe en EN, FR et ES, contrôlé en intégration continue (INV-13).

## Boundaries

- Non-goal : ROM, ISO, BIOS, clés, firmware, et toute fonction de téléchargement de contenu (INV-1, INV-2).
- Non-goal : iOS, abonnement mensuel, jeux PC classiques, partage entre joueurs, réglages d'émulateurs, serveur SyncSave chez le joueur.
- Non-goal au MVP : save states, macOS, conversion entre émulateurs, endpoint WebDAV pour RetroArch, intégration aux lanceurs, connexion par code e-mail (entre seulement si OQ-26 retient un relais).
- Touch point : Traefik et CrowdSec sur roketlab — exposition HTTPS ; owner : utilisateur (consommé par E01, E02, E09).
- Touch point : GlitchTip existant — erreurs du Service et rapports consentis relayés ; owner : utilisateur (consommé par E02).
- Touch point : fournisseur de paiement — précommandes, licences, remboursements ; owner : utilisateur (porte 1), consommé par E01 puis E07.
- Touch point : stockage du joueur (WebDAV dont Nextcloud, Google Drive, Dropbox, avec les examens d'application Google et Dropbox) ; owners : tiers, consommé par E08.
- Touch point : machine de copie hors site (OQ-5) et supervision de roketlab (OQ-27) ; owner : utilisateur, consommés par E02 puis E09.
- Touch point : dossiers des émulateurs, Steam/Decky, frontends des firmwares — lus et écrits par les clients ; owners : projets tiers.

## References

- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, sections Matrice des capacités, Carte des epics, Invariants, OKR
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, sections Invariants et décisions (AD-01 à AD-24), Carte des capacités, Index des contrats
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md, sections Écrans clés, Parcours clés, Résolution des conflits
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- notes — NOTES-REPRISE.md, sections 3 (décisions de l'utilisateur) et 4 (questions de l'utilisateur)
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md

## Notes

- Decision: 2026-12-07 — Découpage repris tel quel de la Carte des epics du PRD v1.6.0 (E01 à E10, ids stables) ; aucun epic ajouté, fusionné ni coupé. Les ids de `tickets.toml` suivent les numéros du PRD (1 = E01 … 10 = E10).
- Decision: 2026-12-07 — Ordre de construction : E01, E02, E03, E07, E04, E05, E06, E08, E09, E10. E07 passe avant E04 et E06, que le PRD fait dépendre de E07 (mécanique d'ordre, pas de périmètre).
- Decision: 2026-12-07 — E02 attend seulement le squelette du Service créé par la story 1.1, pas tout E01, pour que le squelette de bout en bout des notes (cœur Go Eden et Lichii, API et stockage en Docker) soit constructible tôt [HYPOTHÈSE : mécanique d'ordre prise par Sofia en headless].
- Decision: 2026-12-07 — Le brief (brouillon) et les deux recherches (terminées) servent à travers le PRD v1.6.0, qui les cite ; ils ne sont pas adoptés directement dans l'arbre.
- Decision: 2026-12-07 — E07 attend aussi E02 (story 2.3) : le premier appareil crée le compte par le Démon. Le « Dépend de » du PRD ne cite que E01 ; dépendance technique ajoutée par Sofia [HYPOTHÈSE].
- Decision: 2026-12-07 — Les epics E03 à E10 portent `after: [epic-synchro-switch-sur-pc]` : rien n'y démarre avant la fin de E02 (porte 3 du PRD).
- Decision: 2026-12-07 — E08 attend aussi E04 (story 4.1) et E06 attend E04 (story 4.1) : le Démon Linux empaqueté et la distribution signée (AD-24) naissent dans E04 ; E06 garde seulement les parties ARM et firmware. Le « Dépend de » du PRD ne les cite pas [HYPOTHÈSE].
- Decision: 2026-12-07 — En cas d'écart, le PRD v1.6.0 l'emporte sur l'architecture et l'UX (règle donnée par l'orchestrateur au nom de l'utilisateur) ; chaque écart reste noté en `Source conflict:`.
- Open question: Le PRD fait commencer E02 « une fois la page ouverte » [HYPOTHÈSE de John] ; les notes proposent de construire d'abord le squelette de bout en bout. L'utilisateur accepte-t-il de construire E02 avant l'ouverture de la page ? (utilisateur)
- Open question: Questions réservées à l'utilisateur (notes, section 4), jamais tranchées ici : OQ-1 prix et formules, OQ-2 nom définitif, OQ-3 canaux de vente, OQ-4 domaine, OQ-5 machine de copie hors site, OQ-6 serveur « takehome », OQ-7 test entre appareils avec un seul PC. (utilisateur)
- Open question: Décisions du PRD à confirmer par l'utilisateur : OQ-8 portée du prototype, OQ-9 ambition du MVP (report possible d'une part de E03, E08, E09), OQ-10 paliers d'OKR, OQ-11 télémétrie, OQ-12 firmwares, OQ-13 liste hors Switch, OQ-14 historique et plafond, OQ-15 protection des données. (utilisateur)
- Open question: Questions venues de l'architecture et de l'UX : OQ-24 signature Windows, OQ-25 dépendance au service en stockage du joueur, OQ-26 connexion et récupération, OQ-27 supervision, OQ-28 GlitchTip, OQ-29 statut de MinIO (architecte), OQ-30 validité hors ligne, UXQ-1 registre, UXQ-2 Switch dans la liste de compatibilité, UXQ-3 mode du test de prix. (utilisateur, sauf OQ-29)
- Open question: CM-1 à CM-5 n'ont pas d'epic propriétaire dans le PRD. Rattachement proposé pour la mesure : CM-1, CM-2, CM-4 avec la télémétrie de E02 puis E04, CM-3 avec E02 (limites et `/metrics`), CM-5 avec E07. À confirmer. (utilisateur)
- Open question: Portes 2 et 4 : aucune entrée de E03 à E09 ne doit être tirée avant que l'utilisateur passe la porte 2 (lecture à J+28) et donne son feu vert (porte 4) ; l'arbre ne peut pas l'encoder. L'utilisateur confirme-t-il cette règle ? (utilisateur)
- Open question: Export des sauvegardes : le PRD le place dans E09 (conditionnel) et dans l'espace compte web (E07, ECR-06) ; INV-15 en dépend. Quel epic le porte de façon non conditionnelle (proposition : E07) ? (utilisateur)
- Source conflict: L'architecture (« OKR à tenir », « Vérification ») garde OKR-5 à 15 min Passable et 10 min Bon ; le PRD v1.6 fixe 10, 5 et 3 min. Le PRD l'emporte ; à reporter dans l'architecture (suite listée par le PRD). → Résolu le 2026-12-07 : l'architecture v1.1.0 reprend 10 / 5 / 3 min.
- Source conflict: L'UX (ECR-10, ECR-21, PARC-02, PARC-04) connecte le joueur par un code envoyé par e-mail ; le PRD v1.6 retient la clé de licence et le code d'appairage, sans e-mail au MVP (INV-20, OQ-26). Le PRD l'emporte ; concerne E04 et E07. → Résolu le 2026-12-07 : l'UX v1.1.0 suit le PRD (clé de licence et code d'appairage ; variante e-mail gardée si OQ-26 la retient).
- Source conflict: L'architecture (conventions, « États de Sauvegarde ») liste six états (`up_to_date`, `local_changes`, `behind`, `conflict`, `unverified`, `absent`) ; le PRD v1.6 en impose sept à l'affichage (avec Envoi en attente et Échec). Le PRD l'emporte ; E02 tranche états du moteur ou d'affichage.
- Assumption: Les CM et les OKR mesurés par rapports anonymes restent sans instrument tant qu'OQ-11 n'est pas tranchée ; E02 pose la mesure locale et le relais consenti (INV-19).
