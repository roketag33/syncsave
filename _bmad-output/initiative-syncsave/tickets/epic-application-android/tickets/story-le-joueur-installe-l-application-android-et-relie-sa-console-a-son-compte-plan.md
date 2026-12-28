---
title: "Le joueur installe l'application Android et relie sa console à son compte"
type: feature
ticket: '3'
created: '2026-12-28'
status: built
baseline_revision: 'cf43a7d'
risk: 'medium'
review: 'quick'
lenses_ran: [self]
deferred:
  - summary: >-
      L'adresse par défaut du QR code des consoles muOS, <Service>/pair, n'existe pas sur le Service (404).
    evidence: |-
      packaging/cfw/muos/muos.go et internal/client/console/config.go forment <server>/pair ; internal/server/web ne sert aucune route de ce nom. L'application Android montre <Service>/account, qui existe.
    location: >-
      packaging/cfw/muos/muos.go ; internal/client/console/config.go ; internal/server/web/account.go
    severity: medium
  - summary: >-
      Un appel de création ou d'appairage abandonné juste après la réponse du Service peut laisser un appareil sans console dans la liste.
    evidence: |-
      Même limite que les autres clients : le Service a répondu, le client n'a pas lu. Le joueur peut retirer cet appareil.
    severity: low
---

# Construction de la story 10.3

## Ce qui est fait

- `mobile/app.go` : la façade du compte (créer, rejoindre, renommer, licence, espace compte, se désappairer, QR code, messages). Elle appelle l'exécuteur du Démon dans le processus de l'application ; aucune API locale n'écoute.
- `internal/client/daemon/accountstate.go` : l'état du compte et de la licence sans aucun émulateur ni synchro. `Sync` aurait terminé la mesure d'OKR-5 avant la première vraie synchro.
- `apps/android/app` : l'application. `Session.kt` tient l'état hors de l'activité ; `MainActivity.kt` dessine ; `Ui.kt` porte le style.
- `internal/e2e/harness_test.go` : le vrai Service et un PC simulé, pilotés par les tests instrumentés.
- `.github/workflows/android.yml` : l'APK `syncsave-android-debug`, ses contrôles, et le job `app` sur les API 30 et 36.

## Décisions

- `[HYPOTHÈSE]` Vues d'Android plutôt que Jetpack Compose, contre l'hypothèse du ticket : aucune bibliothèque à livrer, focus à la manette tenu par le système, une seule permission dans l'APK.
- `[HYPOTHÈSE]` Identifiants : `app.syncsave` pour la version publiée (10.7), `app.syncsave.debug` pour l'essai à la main, `app.syncsave.e2e` pour la CI. Seule la variante `e2e` accepte le trafic en clair, vers `127.0.0.1`, et la clé de licence du Service de test.
- `[HYPOTHÈSE]` L'APK d'essai ne contient que `arm64-v8a` ; la variante `x86_64` ne sert qu'à la CI.
- `[HYPOTHÈSE]` Style du site, en plus sobre (DESIGN.md, section Site).
- `[HYPOTHÈSE]` Le nom de la console se tape sur un clavier de l'application, car celui d'Android demande le doigt. Il n'a ni accents ni symboles rares.
- `[HYPOTHÈSE]` A valide et B revient, selon ce que la console déclare ; sur le premier écran, B ne quitte pas l'application.
- `[HYPOTHÈSE]` Le QR code et l'adresse de l'appairage mènent à `<Service>/account`, seule page web où un code se saisit.
- `[HYPOTHÈSE]` Un appel au Service dure 9 s au plus. Pendant l'appairage, l'application demande toutes les 2 s, 5 s après une coupure, et jamais quand elle n'est pas à l'écran.
- `[HYPOTHÈSE]` L'accueil dit que la synchro n'est pas encore là, plutôt que de montrer une liste de jeux vide.
- `[HYPOTHÈSE]` Le workflow part à chaque envoi sur `main` qui touche l'application, le Cœur, le client ou les textes, pas aux autres.

## Ce que la CI prouve, et ne prouve pas

- Sur les API 30 et 36 en `x86_64` : les parcours à la manette et au doigt, contre le vrai Service, et tous les écrans dans trois langues et quatre tailles.
- Sur un vrai processeur arm64 : les tests Go de la façade et du Démon, pas l'application.
- L'APK arm64 s'installe sur les émulateurs mais ne s'y ouvre pas : leur traducteur annonce `HWCAP_CPUID` sans fournir le registre `MIDR_EL1` que lit alors le runtime Go. Un noyau arm64 qui l'annonce le fournit. La première ouverture sur une console reste donc à voir.

## Reste au joueur

Contrôle différé : installer l'APK sur la vraie console et la relier à la manette.
