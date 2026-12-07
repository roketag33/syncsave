---
id: 1
type: story
title: "Le Démon trouve les sauvegardes d'Eden et de Lichii et en envoie une Version au Service"
parent: epic-synchro-switch-sur-pc
covers: [E02-REQ-01, E02-REQ-02, E02-REQ-03, E02-REQ-04, E02-REQ-05, E02-REQ-06, E02-REQ-07, E02-REQ-08, E02-REQ-09, E02-REQ-10, E02-REQ-11, E02-REQ-12, E02-REQ-13, E02-REQ-14, E02-REQ-15, E02-REQ-16, E02-REQ-17, E02-REQ-18, E02-REQ-19, E02-REQ-20, E02-REQ-21, E02-REQ-22]
okrs: [OKR-6]
invariants: [INV-1, INV-2, INV-4, INV-6, INV-11, INV-12, INV-14, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
after: ["1.1"]
refined: true
hitl: false
risk: high
---

# Le Démon trouve les sauvegardes d'Eden et de Lichii et en envoie une Version au Service

## Description

Sur le PC Windows du fondateur, le Démon trouve Eden et Lichii sans chemin saisi, relie leurs sauvegardes au même jeu et valide une Version auprès du Service, qui range le blob avec le pilote fichiers de `BlobStore`, sur un volume Docker. C'est le squelette de bout en bout demandé par les notes : Cœur Go sans cgo, Démon `syncsave` en ligne de commande, API `/v1` décrite en OpenAPI et volume des blobs ajouté à la pile de développement née avec la story 1.1. [DÉCISION DÉLÉGUÉE 2026-12-07] Pas de MinIO (OQ-29, `decisions-deleguees-2026-12-07.md`).

## Requirements

- **E02-REQ-01 — Détection :** WHEN le Démon démarre sous Windows, il doit trouver Eden et Lichii à leur emplacement par défaut, sans chemin saisi.
- **E02-REQ-02 — Profils énumérés :** Le Démon doit énumérer les dossiers de profil existants, sans jamais en créer.
- **E02-REQ-03 — Choix du profil :** IF un émulateur a plusieurs profils, THEN le Démon doit demander au joueur de choisir un profil, une fois par Appareil.
- **E02-REQ-04 — Clé canonique :** Le Démon doit identifier chaque Sauvegarde par système, TitleID, famille de format et emplacement.
- **E02-REQ-05 — Même jeu, deux émulateurs :** WHEN Eden et Lichii gardent le même TitleID, le Démon doit relier leurs deux Liaisons locales à la même Sauvegarde.
- **E02-REQ-06 — Motifs de l'Adaptateur :** Le Démon doit inclure dans une Version seulement les fichiers qui correspondent aux motifs de sauvegarde de l'Adaptateur.
- **E02-REQ-07 — Liste de refus :** IF un fichier figure dans la liste de refus globale du Cœur, THEN le Démon doit l'exclure de toute Version.
- **E02-REQ-08 — Catalogue v0 :** Le Démon doit lire les Adaptateurs `eden` et `lichii` depuis un catalogue embarqué au format v0.
- **E02-REQ-09 — Version adressée :** WHEN le Démon prépare un envoi, il doit produire une Version identifiée par l'empreinte SHA-256 de son manifeste canonique.
- **E02-REQ-10 — Validation conditionnelle :** WHEN le Démon valide une Version, le Service doit en faire la Tête seulement si la Tête égale la base attendue.
- **E02-REQ-11 — Divergence gardée :** IF la Tête diffère de la base attendue, THEN le Service doit ouvrir un Conflit qui garde les deux Versions.
- **E02-REQ-12 — Refus 409 :** IF la Tête diffère de la base attendue, THEN le Service doit répondre 409 avec la Tête courante.
- **E02-REQ-13 — Stockage portable :** Le Service doit ranger les blobs des Versions par l'interface BlobStore ; au MVP, avec le pilote fichiers sur un volume Docker privé [DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29].
- **E02-REQ-14 — Métadonnées de Version :** WHEN le Service accepte une Version, il doit enregistrer l'Appareil d'origine, la durée de la dernière session et l'heure de réception.
- **E02-REQ-15 — Plafond :** IF une Version dépasse le plafond de taille, THEN le Service doit la refuser.
- **E02-REQ-16 — Jeton inconnu :** IF une requête porte un jeton d'Appareil inconnu, THEN le Service doit la refuser.
- **E02-REQ-17 — Locataire :** Le Service doit filtrer chaque requête sur le Joueur du jeton d'Appareil.
- **E02-REQ-18 — Enrôlement provisoire :** WHEN le fondateur lance la commande d'enrôlement, le Service doit émettre un jeton d'Appareil pour son compte.
- **E02-REQ-19 — Erreurs normalisées :** Le Service doit répondre à chaque erreur de l'API `/v1` au format RFC 9457, avec un code stable.
- **E02-REQ-20 — API locale :** Le Démon doit offrir chaque opération par son API locale sur `127.0.0.1` et par une sous-commande `syncsave`.
- **E02-REQ-21 — Instance unique :** IF une seconde instance du Démon démarre sur le même état local, THEN elle doit refuser de démarrer.
- **E02-REQ-22 (OKR-6) — Détection mesurée :** WHEN la détection finit, le Démon doit enregistrer chaque émulateur trouvé seul ou lié à la main.

## Invariants & Boundaries

- Binding invariants : `INV-1` (sauvegardes seulement), `INV-2` (aucun contenu protégé), `INV-4` (conflit, deux versions), `INV-6` (jamais l'horloge), `INV-11` (stockage portable), `INV-12` (ressources bornées), `INV-14` (aucun chemin à saisir), `INV-16` (aucune horloge d'appareil).
- Must not change : la page et la liste d'attente de E01 ; toute écriture de Tête passe par la validation conditionnelle (Conventions de cohérence).
- Hors de cette story : écriture d'une Version reçue (story 2), second appareil (story 3), roketlab (story 4).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E02-REQ-01, E02-REQ-02, E02-REQ-05 | copie des dossiers `%APPDATA%\eden` et `%APPDATA%\lichii` du fondateur (même UUID de profil, mêmes TitleID) | `syncsave scan` liste Eden, Lichii et 2 jeux, chacun relié aux deux Liaisons ; aucun dossier créé | test d'intégration sur données de test |
| E02-REQ-03 | deux dossiers de profil sous `nand/user/save/0000000000000000/` | le Démon demande le profil une fois, puis s'en souvient | test d'intégration |
| E02-REQ-04, E02-REQ-08 | catalogue embarqué v0 | clé (switch, TitleID, switch-save-fs, emplacement) ; Adaptateurs `eden` et `lichii` valides contre `contracts/catalog/adapter.schema.json` | test unitaire |
| E02-REQ-06, E02-REQ-07 | dossier de sauvegarde contenant aussi `prod.keys` et un fichier `.nsp` | ni `prod.keys` ni `.nsp` dans le manifeste | test négatif |
| E02-REQ-09 | même contenu, chemins listés dans un autre ordre | même identifiant `sha256:` ; manifeste sans champ date | test unitaire |
| E02-REQ-10, E02-REQ-14 | `syncsave push` avec la bonne base | 200, nouvelle Tête ; Appareil d'origine, durée de session (« inconnue » hors session) et heure de réception du Service enregistrés | test d'intégration API |
| E02-REQ-11, E02-REQ-12 | second push avec une base périmée | 409 avec la Tête courante ; Conflit ouvert ; les deux Versions présentes | test négatif |
| E02-REQ-13 | blob envoyé | fichier sous `<racine>/syncsave/<joueur>/v/<2 hex>/<64 hex>.tar.zst`, écrit de façon atomique ; une suite de conformité `BlobStore` commune, que tout pilote futur (S3, Garage) devra passer | test d'intégration du pilote fichiers et suite de conformité |
| E02-REQ-15 | Version au-delà du plafond | refus, code d'erreur stable | test négatif |
| E02-REQ-16, E02-REQ-17, E02-REQ-18 | jeton inconnu ; jeton d'un autre Joueur ; commande d'enrôlement | 401 ; aucune donnée d'un autre Joueur ; jeton émis, seule son empreinte gardée | tests négatifs et commande d'administration |
| INV-12 | `compose.dev.yaml` avec le volume des blobs | chaque conteneur déclare une limite de processeur et de mémoire ; aucun conteneur MinIO | contrôle automatisé du fichier |
| E02-REQ-19 | toute erreur de l'API | corps `application/problem+json` avec `code` en `snake_case` | test API |
| E02-REQ-20, E02-REQ-21 | appel de l'API locale sans jeton ; seconde instance | refus sans jeton ; la seconde instance s'arrête avec un message | test d'intégration |
| E02-REQ-22 (OKR-6) | détection terminée | un enregistrement local par émulateur : « trouvé seul » ou « lié à la main » | test d'intégration |

Verify: Pile de développement lancée (Postgres, Service avec le volume des blobs), sur le PC Windows du fondateur avec une copie de ses dossiers Eden et Lichii : `syncsave scan` montre Eden et Lichii et leurs 2 jeux communs, `syncsave push` crée une Tête lisible au Service, et un push avec une base périmée reçoit 409 et ouvre un Conflit à deux Versions.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/epic-synchro-switch-sur-pc.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-02, AD-03, AD-04, AD-06, AD-08, AD-09, AD-11, AD-12, AD-14, AD-16, AD-23 ; Conventions de cohérence ; Index des contrats ; Monorepo)
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md, section L'usage réel du fondateur
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E02

## Notes

- Decision: 2026-12-07 — Première story de E02 et squelette de bout en bout des notes (cœur Go Eden et Lichii, API et stockage en Docker) ; `plan_checkpoint` proposé : une personne relit le plan avant le code, vu le risque.
- Assumption: La commande d'enrôlement crée le Joueur du fondateur s'il n'existe pas ; E07 possède les comptes.
- Assumption: Le Démon s'enrôle par un jeton émis par la commande d'administration du Service (E02-REQ-18), en attendant l'appairage de E07.
- Assumption: Les charges utiles `/v1` et de l'API locale sont fixées dans cette story, dans les règles AD-03, AD-06 et AD-23, faute d'`arch-epic` E02 ; elles vivent dans `contracts/openapi/` et `contracts/localapi/`.
- Open question: OQ-29 — édition communautaire de MinIO encore maintenue ? À vérifier au début de la story ; repli : pilote fichiers ou Garage derrière la même interface. (architecte) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : MinIO CE est archivé depuis février 2026 ; pilote fichiers au MVP, S3 ou Garage plus tard derrière `BlobStore`.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Le `plan_checkpoint` est tenu par Claude, à qui l'utilisateur a délégué les décisions : le plan est relu après la construction, avec la revue de code.
- Decision: 2026-12-07 — Données de test synthétiques seulement : même arborescence qu'Eden et Lichii, TitleID et contenus inventés. Jamais de copie des vrais dossiers `%APPDATA%` du fondateur dans le dépôt (son dossier `keys` contient des clés, INV-2).
- Contrôle en plus (risque élevé) : lancer la suite de cas fixes du moteur à chaque commit dès cette story (CM-1).
