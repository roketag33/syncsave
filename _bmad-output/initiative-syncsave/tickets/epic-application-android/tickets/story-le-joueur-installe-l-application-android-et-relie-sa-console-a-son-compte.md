---
id: 3
type: story
title: "Le joueur installe l'application Android et relie sa console à son compte"
parent: epic-application-android
covers: [E10-REQ-01, E10-REQ-02, E10-REQ-03, E10-REQ-04, E10-REQ-05, E10-REQ-06, E10-REQ-07, E10-REQ-08, E10-REQ-09, E10-REQ-10, E10-REQ-11, E10-REQ-12, E10-REQ-13, E10-REQ-14, E10-REQ-15, E10-REQ-16, E10-REQ-17, E10-REQ-18]
invariants: [INV-9, INV-13, INV-15, INV-16, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/openapi/syncsave-v1.yaml
  - internal/client/daemon/daemon.go
  - internal/client/daemon/account.go
  - .github/workflows/ci.yml
after: [1, "7.1"]
refined: true
hitl: false
risk: medium
---

# Le joueur installe l'application Android et relie sa console à son compte

## Description

Le joueur installe l'application sur sa console Android, commence un compte sans rien saisir ou rejoint le sien par un code, puis voit son appareil et sa licence. L'application embarque le Cœur prouvé par le spike ; elle ne lit encore aucun dossier d'émulateur.

## Requirements

- **E10-REQ-01 — Cœur embarqué :** L'application doit exécuter les opérations du Démon dans son propre processus, sans API locale en écoute. `[HYPOTHÈSE]`
- **E10-REQ-02 — Une seule autorité :** L'application doit laisser au Cœur seul la lecture, l'écriture et la décision sur les Sauvegardes.
- **E10-REQ-03 — APK installable :** La CI doit produire à chaque envoi sur `main` un APK `arm64-v8a` pour Android 11 et plus. `[HYPOTHÈSE : API 30 au moins, cible 36]`
- **E10-REQ-04 — Pages de 16 Ko :** Chaque bibliothèque native de l'APK doit être alignée sur 16 Ko.
- **E10-REQ-05 — Permissions bornées :** L'APK ne doit pas demander l'accès à tous les fichiers.
- **E10-REQ-06 — Adresse du Service :** L'application doit connaître l'adresse du Service sans la demander au joueur.
- **E10-REQ-07 — Compte neuf :** WHEN le joueur choisit de commencer sur cet appareil, l'application doit créer le compte sans aucune saisie.
- **E10-REQ-08 — Rejoindre par un code :** WHEN le joueur a déjà un compte, l'application doit afficher le Code d'appairage, son compte à rebours et son QR code.
- **E10-REQ-09 — Code expiré :** WHEN le code expire, l'application doit en afficher un nouveau sans action du joueur.
- **E10-REQ-10 — Genre d'appareil :** L'application doit s'inscrire avec le genre d'appareil `android`.
- **E10-REQ-11 — Hors réseau :** IF le Service est injoignable pendant l'appairage, THEN l'application doit le dire et proposer un nouvel essai.
- **E10-REQ-12 — État gardé :** WHEN Android arrête le processus ou redémarre l'appareil, l'application doit retrouver son compte et son état.
- **E10-REQ-13 — Jeton protégé :** L'application doit garder son état dans son stockage privé, exclu des sauvegardes d'Android.
- **E10-REQ-14 — Licence visible :** L'application doit afficher l'état de licence rendu par le Cœur.
- **E10-REQ-15 — Se désappairer :** WHEN le joueur confirme le retrait, l'application doit retirer cet appareil sans toucher à une Sauvegarde.
- **E10-REQ-16 — Trois langues :** L'application doit prendre ses textes du catalogue commun, en anglais, français et espagnol.
- **E10-REQ-17 — Manette et doigt :** Chaque action doit être possible à la manette seule et au doigt seul.
- **E10-REQ-18 — Début de la mesure :** WHEN l'application s'ouvre pour la première fois, elle doit commencer la mesure de la première synchro en temps monotone.

Critères propres à la story :

- Écrans livrés : bienvenue et choix du compte, code d'appairage, accueil sans émulateur relié, réglages (appareil, langue, licence, à propos). Ils reprennent les règles de ECR-10, ECR-40 et ECR-41.
- La saisie de la clé de licence passe par l'espace compte web, ouvert par lien ou QR code, comme sur les consoles à firmware alternatif. `[HYPOTHÈSE]`
- Le nom proposé de l'appareil est son modèle, modifiable ; il ne contient ni numéro de série ni nom de compte Google.
- L'APK de la CI porte une clé de signature jetable et n'est pas publiable. Une variante `x86_64` sert aux essais seulement.
- Le trafic en clair n'est permis que dans la variante d'essai, vers le Service local de la CI.
- La fin d'un appel réseau doit rendre l'écran utilisable dans les 10 s, même si le Service ne répond pas.
- Le journal ne contient ni jeton, ni code d'appairage, ni chemin.
- La CI construit l'application sans changer la durée des jobs existants : le job Android est séparé.

## Invariants & Boundaries

- Binding invariants : `INV-9` (échec visible), `INV-13` (trois langues), `INV-15` (licence jamais otage), `INV-16` (durées monotones ; exceptions d'AD-16 seules), `INV-20` (aucun mot de passe).
- Must not change : le contrat du Service, qui connaît déjà le genre `android` ; les binaires sans cgo ; l'API locale des autres clients.
- Hors de cette story : dossiers des émulateurs de jeu (10.4), synchro (10.2), arrière-plan (10.5), clé de signature Android et téléchargement (10.7), Google Play.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E10-REQ-01, E10-REQ-02 | application ouverte et reliée | aucun port en écoute pour son identifiant ; aucune logique de Version dans le code Kotlin | `adb shell` dans la CI ; revue |
| E10-REQ-03, E10-REQ-04, E10-REQ-05 | APK de la CI | API 30 au moins, `arm64-v8a`, segments alignés, liste de permissions égale à la liste attendue | GitHub Actions, outils du SDK |
| E10-REQ-06 | APK sans réglage | adresse de `SYNCSAVE_SERVICE_URL` ; sans elle, message d'erreur clair | GitHub Actions |
| E10-REQ-07, E10-REQ-10 | « Commencer sur cet appareil » | compte créé au Service, appareil de genre `android`, aucun champ rempli | test instrumenté, Service local |
| E10-REQ-08 | « J'utilise déjà SyncSave », code saisi par un Démon PC simulé | même joueur sur les deux appareils ; QR code lu égal à l'adresse de saisie | test instrumenté, Service local |
| E10-REQ-09 | code expiré, durée raccourcie pour l'essai | nouveau code affiché, l'ancien refusé | test instrumenté |
| E10-REQ-11 | Service arrêté, puis rendu | message et bouton d'essai, puis succès | test instrumenté |
| E10-REQ-12 | processus tué, puis émulateur Android redémarré | accueil du même compte, sans nouvel appairage | test instrumenté en deux temps |
| E10-REQ-13 | sauvegarde d'Android demandée par `adb` | état et jeton absents de la sauvegarde ; fichier d'état illisible par une autre application | GitHub Actions |
| E10-REQ-14 | essai, active, suspendue | libellé attendu pour chaque état | test instrumenté |
| E10-REQ-15 | retrait confirmé, puis Service injoignable | appareil retiré au Service ; hors réseau, échec dit et appareil gardé | test instrumenté |
| E10-REQ-16 | trois langues, puis une clé manquante | aucun texte en dur, aucun texte tronqué ; échec du contrôle | test i18n et captures en artefacts |
| E10-REQ-17 | parcours complet par touches de manette, puis par le doigt | chaque écran atteint, focus toujours visible | test instrumenté |
| E10-REQ-18 | premier lancement, heure système changée ensuite | durée inchangée par l'heure système ; redémarrage noté « interrompue » | test unitaire et test instrumenté |

Verify: Dans GitHub Actions, sur les API 30 et 36, l'APK installé crée un compte, puis, après effacement, rejoint par un code le compte d'un Démon PC simulé sur un Service local, retrouve ce compte après un redémarrage de l'émulateur Android et se désappaire, à la manette seule ; l'APK `arm64-v8a` est aligné sur 16 Ko. Contrôle différé, sur une vraie console : installer l'APK et relier l'appareil à la manette.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-android/epic-application-android.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-02, AD-03, AD-14, AD-15, AD-16, AD-22 ; Monorepo)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md, sections Modèles de composants, Modèles d'état, Primitives d'interaction, Plancher d'accessibilité, Console à firmware alternatif (E06)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- contract — contracts/openapi/syncsave-v1.yaml

## Notes

- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — L'application appelle l'exécuteur du Démon par la façade gomobile ; l'API locale HTTP n'a pas d'autre client sur Android.
- Assumption: Interface en Jetpack Compose, une activité, orientation paysage et portrait. `[HYPOTHÈSE]`
- Assumption: Les textes neufs vont dans un fichier `android.json` par langue, contrôlé comme les autres. `[HYPOTHÈSE]`
- Assumption: Les versions de Kotlin, du plugin Gradle, du SDK et du NDK (r28 au moins) sont épinglées par la construction, puis reportées dans la Pile technique de l'arch-spine. `[HYPOTHÈSE]`
- Assumption: Si le spike retient une voie de repli, seule la liaison change ; les exigences restent, sauf E10-REQ-01, à relire. `[HYPOTHÈSE]`
- Spike 10.1 : lier ./mobile seul, sans ./mobile/mobiletest ; installer Go après les autres outils dans le job.
- Construction du 2026-12-28 : voir le plan de même nom (`-plan.md`) pour les choix, les essais et les suites.
