---
id: 1
type: story
title: "Le joueur appaire sa console et reprend la partie RetroArch du PC"
parent: epic-client-firmwares-alternatifs
covers: [E06-REQ-01, E06-REQ-02, E06-REQ-03, E06-REQ-04, E06-REQ-05, E06-REQ-06, E06-REQ-07, E06-REQ-08, E06-REQ-09, E06-REQ-10, E06-REQ-11, E06-REQ-12, E06-REQ-13, E06-REQ-14, E06-REQ-15, E06-REQ-16, E06-REQ-17, E06-REQ-18, E06-REQ-19, E06-REQ-20, E06-REQ-21, E06-REQ-22, E06-REQ-23, E06-REQ-24, E06-REQ-25, E06-REQ-26, E06-REQ-27, E06-REQ-28, E06-REQ-29, E06-REQ-30, E06-REQ-31]
okrs: [OKR-5]
invariants: [INV-13, INV-14, INV-16, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/catalog/adapter.schema.json
  - contracts/localapi/localapi-v1.yaml
  - cmd/syncsave/main.go
  - internal/client/daemon/prepare.go
  - .github/workflows/ci.yml
after: ["2.3", "3.5", "7.1"]
refined: true
hitl: false
risk: high
---

# Le joueur appaire sa console et reprend la partie RetroArch du PC

## Description

Le joueur installe le paquet muOS du client, ouvre l'application, choisit « J'utilise déjà {produit} sur un autre appareil » et saisit sur son PC le code affiché ; quand il lance ensuite un jeu RetroArch, la porte récupère la sauvegarde du PC avant le démarrage, sans chemin saisi, même sur une console qui démarre en 1970 (UJ-3 étapes 1 et 2, PARC-05 étapes 1 à 4). C'est le chemin le plus risqué de l'epic : binaire ARM sans cgo, détection sous muOS, appairage et porte. Tout se vérifie dans l'intégration continue avec une arborescence muOS simulée ; l'essai sur une vraie console est un contrôle manuel différé du fondateur.

## Requirements

- **E06-REQ-01 — Binaire statique ARM :** Le Démon doit se compiler avec `CGO_ENABLED=0` pour `linux/arm64` et `linux/arm` (v7), en plus de ses cibles actuelles.
- **E06-REQ-02 — Compilation croisée en CI :** L'intégration continue doit compiler `./cmd/syncsave` pour `linux/arm64` et pour `linux/arm` avec `GOARM=7` à chaque envoi sur `main`.
- **E06-REQ-03 — Paquet muOS :** Le dépôt doit produire, depuis `packaging/cfw/muos/`, une archive arm64 qui installe l'application dans le menu Applications de muOS.
- **E06-REQ-04 — État sur la carte SD :** WHILE le Démon tourne sous muOS, il doit garder son état local dans le dossier de l'application sur la carte SD.
- **E06-REQ-05 — Adresse du Service sans saisie :** Le paquet doit porter l'adresse du Service dans un fichier de configuration, sans saisie sur la console.
- **E06-REQ-06 — Firmware intact :** Le paquet ne doit modifier aucun réglage du firmware ni de RetroArch hors du dossier de l'application et de ses accroches.
- **E06-REQ-07 — Firmware reconnu :** WHEN le Démon démarre sur Linux, il doit reconnaître muOS par des marqueurs du système de fichiers que déclare le catalogue.
- **E06-REQ-08 — Racines par firmware :** Le catalogue doit pouvoir déclarer pour un Adaptateur des racines propres à un firmware, essayées avant ses racines Linux génériques.
- **E06-REQ-09 — RetroArch de muOS trouvé :** WHEN RetroArch de muOS garde ses sauvegardes à l'emplacement par défaut du firmware, le Démon doit les trouver sans chemin saisi.
- **E06-REQ-10 — Seconde carte SD :** WHERE muOS range les sauvegardes sur une seconde carte SD, le Démon doit suivre l'emplacement de stockage que muOS déclare.
- **E06-REQ-11 — Ni save state ni ROM :** Le Démon ne doit envoyer aucun save state de muOS ni aucune ROM lue pour calculer une empreinte.
- **E06-REQ-12 — Premier lancement :** WHEN l'application s'ouvre sur une console sans compte, elle doit proposer `account.join`, avec le focus, puis `account.start`.
- **E06-REQ-13 — Code affiché :** WHEN le joueur choisit `account.join`, l'application doit afficher le Code d'appairage en grand, un QR code et le compte à rebours.
- **E06-REQ-14 — QR code sans le code :** Le QR code d'appairage doit porter l'adresse de la page de saisie de l'espace compte web, sans le Code d'appairage.
- **E06-REQ-15 — Nouveau code :** WHEN le joueur appuie sur X ou que le code affiché expire, l'application doit afficher un nouveau Code d'appairage.
- **E06-REQ-16 — Wi-Fi coupé à l'appairage :** IF le Service est injoignable pendant l'appairage, THEN l'application doit afficher le message Wi-Fi d'ECR-40.
- **E06-REQ-17 — Console reliée :** WHEN l'appairage aboutit, l'application doit afficher « Console reliée à votre compte. », puis l'accueil.
- **E06-REQ-18 — Rien sans compte :** WHILE la console n'a pas de compte, l'application ne doit offrir que l'appairage et la création du compte.
- **E06-REQ-19 — Accueil :** L'accueil doit afficher l'état global, la liste des jeux avec six lignes visibles, l'état du Wi-Fi et « Synchroniser maintenant ».
- **E06-REQ-20 — Porte avant RetroArch :** WHEN le joueur lance un jeu RetroArch depuis muOS, l'accroche doit appeler `prepare` avant le démarrage de RetroArch.
- **E06-REQ-21 — Récupération longue :** IF la récupération dure plus d'1 seconde, THEN la porte doit afficher `gate.fetching`.
- **E06-REQ-22 — Porte bornée :** IF la récupération n'a pas abouti en 10 secondes, THEN la porte doit démarrer le jeu, la Sauvegarde à l'état « Non vérifiée ».
- **E06-REQ-23 — Envoi à la sortie :** WHEN RetroArch se ferme, l'accroche doit appeler `finish` en arrière-plan, sans écran.
- **E06-REQ-24 — TLS sans horloge temps réel :** Le Démon doit valider le certificat TLS du Service avec la plus grande de trois heures : heure système, date de construction du binaire, dernière heure du Service vue.
- **E06-REQ-25 — Heure bornée confinée :** Le Démon ne doit fonder sur l'heure bornée aucune décision, aucun tri ni aucune mesure d'une Sauvegarde ou d'une Version.
- **E06-REQ-26 — Heure du Service gardée :** WHEN le Démon reçoit une réponse du Service, il doit garder dans son état local l'heure que le Service y donne.
- **E06-REQ-27 — Trois langues :** Chaque texte des écrans de la console doit exister en anglais, en français et en espagnol, dans `i18n/`.
- **E06-REQ-28 — Lisibilité :** L'application doit dessiner ses écrans en 640 × 480, avec un corps de 24 px et aucun texte sous 20 px.
- **E06-REQ-29 — Sans cgo ni moteur web :** L'application doit dessiner ses écrans et lire la manette sans cgo ni moteur web.
- **E06-REQ-30 — Boutons affichés :** Chaque écran doit montrer une barre d'aide des boutons actifs, aux glyphes de la disposition que déclare le firmware, sinon de la disposition Nintendo.
- **E06-REQ-31 (OKR-5) — Première synchro mesurée :** WHEN la première synchro de la console aboutit, le Démon doit enregistrer en horloge monotone la durée depuis le premier lancement de l'application.

Critères propres à la story :

- L'interface de la console doit être cliente de l'API locale du Démon, jamais du Service ni du Cœur (AD-03).
- L'extension du format d'Adaptateur doit rester additive : un catalogue sans racines de firmware se lit comme avant, et `contracts/catalog/adapter.schema.json` la décrit (AD-09).
- Les chemins de muOS doivent vivre dans le catalogue, pas dans le code du Démon, pour être corrigés sans nouvelle version (AD-09).
- Le Démon ne doit écrire ni jeton, ni Code d'appairage, ni chemin personnel complet dans ses journaux (Conventions de cohérence).
- Chaque écran doit avoir un rendu de référence vérifiable dans les tests, en mémoire, sans framebuffer réel.

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues), `INV-14` (aucun chemin à saisir), `INV-16` (aucune horloge d'appareil ; seule exception, TLS), `INV-20` (aucun mot de passe SyncSave).
- Must not change : le moteur, les Conflits et l'historique de E02 restent identiques ; les cibles `windows/amd64` et `linux/amd64` se compilent toujours ; un catalogue existant se lit sans changement ; `syncsave enroll` reste une commande du fondateur et des tests.
- Hors de cette story : hors réseau, extinction, rattrapage et écran de conflit (6.2) ; historique, réglages, licence (6.3) ; mise à jour signée (6.4) ; KNULLI.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E06-REQ-01, E06-REQ-02 | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/syncsave`, puis `GOARCH=arm GOARM=7` | deux binaires produits ; étape ajoutée à `.github/workflows/ci.yml` | CI |
| E06-REQ-01 | binaire arm64 lancé sous qemu-user : `syncsave version` | version et date de construction affichées | CI, `docker/setup-qemu-action` `[HYPOTHÈSE]` |
| E06-REQ-03, E06-REQ-06 | construction du paquet depuis `packaging/cfw/muos/` | archive arm64 ; liste de ses fichiers limitée au dossier de l'application et à ses accroches | test du script d'empaquetage |
| E06-REQ-04, E06-REQ-05 | Démon lancé dans l'arborescence muOS simulée | `state.json` sous le dossier de l'application ; adresse du Service lue dans le fichier de configuration | test d'intégration |
| E06-REQ-07 à E06-REQ-10 | arborescence muOS simulée sous `testdata/` (une carte SD, puis deux), `syncsave scan` | muOS reconnu ; RetroArch et ses sauvegardes trouvés aux deux emplacements, sans `syncsave link` | test d'intégration |
| E06-REQ-08 | catalogue sans racines de firmware | lu comme avant ; schéma valide | test de contrat sur `adapter.schema.json` |
| E06-REQ-11 | fixture avec save states et ROM à côté des sauvegardes | aucune Version ne contient de save state ni de ROM | test d'intégration |
| E06-REQ-12 à E06-REQ-18 | écrans ECR-40 rendus en mémoire, événements de manette simulés | focus sur `account.join` ; code `XXXX-XXXX`, QR code décodé égal à l'adresse de saisie sans le code ; X ou expiration : nouveau code ; Service coupé : message Wi-Fi ; succès : « Console reliée à votre compte. » ; aucune autre entrée sans compte | test de rendu et test de bout en bout |
| E06-REQ-19 | accueil avec 9 jeux | 6 lignes visibles, état global, état du Wi-Fi, « Synchroniser maintenant » | test de rendu |
| E06-REQ-20, E06-REQ-23 | accroche de lancement simulée autour d'un faux RetroArch | `prepare` avant le démarrage, `finish` après la fermeture, sans écran | test d'intégration |
| E06-REQ-21, E06-REQ-22 | Service lent de 2 s, puis de 12 s | `gate.fetching` affiché ; à 10 s le jeu démarre, Sauvegarde `unverified` | test d'intégration, horloge monotone simulée |
| E06-REQ-24 à E06-REQ-26 | heure système à 1970-01-01, certificat de test valide | TLS réussit ; dernière heure du Service gardée dans l'état ; aucune Version triée ni décidée sur cette heure | test d'intégration |
| E06-REQ-27, E06-REQ-28, E06-REQ-30 | rendu de chaque écran en `en`, `fr`, `es`, deux dispositions de boutons | aucune clé manquante ; aucun texte sous 20 px ; barre d'aide aux bons glyphes | contrôle i18n et test de rendu |
| E06-REQ-29 | `go build` avec `CGO_ENABLED=0` ; revue des imports | aucune dépendance cgo ni moteur web | CI |
| E06-REQ-31 (OKR-5) | première synchro 95 s après le premier lancement, horloge monotone simulée | durée de 95 000 ms enregistrée ; rien envoyé sans accord (INV-19) | test unitaire du Démon |

Verify: Dans GitHub Actions, compilation de `./cmd/syncsave` pour linux/arm64 et linux/arm v7 sans cgo ; un Démon sur une arborescence muOS simulée lance `syncsave account join`, un Démon PC simulé saisit le code avec `syncsave pair`, puis la porte (`syncsave prepare retroarch`) écrit sur la console la sauvegarde RetroArch du PC, heure système à 1970. Contrôle manuel différé, par le fondateur, sur une vraie console sous muOS : installer le paquet, appairer par le PC, lancer le jeu et retrouver la partie.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/epic-client-firmwares-alternatifs.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-02, AD-03, AD-09, AD-11, AD-14, AD-16, AD-17 ; Conventions de cohérence ; Monorepo)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#console-à-firmware-alternatif-e06
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-05--appairer-une-console-et-reprendre-dans-le-train
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-de-composants
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E06 ; Parcours UJ-3
- contract — contracts/catalog/adapter.schema.json ; contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-12 : quels firmwares de départ (muOS, KNULLI, ROCKNIX) ? » résolue : muOS d'abord, KNULLI ensuite.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — `hitl: false` : la console physique n'est plus nécessaire à la construction ; son essai devient un contrôle manuel différé. `after` passe de [3.4, 7.1, 4.1] à [2.3, 3.5, 7.1].
- Assumption: Chemins de muOS, marqueurs du firmware, format du paquet et mécanisme d'accroche au lancement sont lus dans la documentation publique de muOS ; l'arborescence simulée de `testdata/` les reproduit, et le contrôle manuel les confirme. `[HYPOTHÈSE]`
- Assumption: Paquet arm64 seul ; `linux/arm` v7 se compile sans paquet. `[HYPOTHÈSE]`
- Assumption: Rendu direct dans le framebuffer et lecture des événements evdev, en Go pur ; police embarquée sous licence libre, couvrant les accents du français et de l'espagnol. `[HYPOTHÈSE]`
- Assumption: Adresse du Service lue dans un fichier de configuration du paquet, renseigné à l'empaquetage ; le domaine reste à l'utilisateur (OQ-4) ; la CI utilise une adresse de test. `[HYPOTHÈSE]`
- Assumption: Le binaire arm64 tourne dans GitHub Actions sous qemu-user ; si l'émulation est trop lente pour toute la suite, seuls les tests du paquet `internal/client/...` y tournent. `[HYPOTHÈSE]`
- Assumption: Si la story 7.2 a déjà construit l'heure bornée de la licence (E07-REQ-27), E06-REQ-24 réutilise ce code. `[HYPOTHÈSE]`
- Contrôle en plus (risque élevé) : une console qui perd le Wi-Fi au milieu d'une récupération ne doit laisser aucun fichier à moitié écrit dans les dossiers de RetroArch (AD-07).
