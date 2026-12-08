---
id: 1
type: story
title: "Un jeu lancé en mode Jeu démarre sur la dernière version et l'envoie après la sortie"
parent: epic-steam-deck-mode-jeu
covers: [E05-REQ-01, E05-REQ-02, E05-REQ-03, E05-REQ-04, E05-REQ-05, E05-REQ-06, E05-REQ-07, E05-REQ-08, E05-REQ-09, E05-REQ-10, E05-REQ-11, E05-REQ-12, E05-REQ-13, E05-REQ-14, E05-REQ-15, E05-REQ-16, E05-REQ-17, E05-REQ-18, E05-REQ-19, E05-REQ-20, E05-REQ-21, E05-REQ-22, E05-REQ-23, E05-REQ-24, E05-REQ-25, E05-REQ-26, E05-REQ-27, E05-REQ-28, E05-REQ-29, E05-REQ-30, E05-REQ-31, E05-REQ-32]
okrs: [OKR-3, OKR-4]
invariants: [INV-3, INV-9, INV-13, INV-16, INV-18]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
after: ["4.1", "3.4"]
refined: true
hitl: false
risk: high
---

# Un jeu lancé en mode Jeu démarre sur la dernière version et l'envoie après la sortie

## Description

Sur le Steam Deck, le Démon tourne en service systemd utilisateur et le plugin Decky relie chaque raccourci non-Steam à son émulateur, appelle `prepare` au lancement et `finish` à la sortie, puis demande un rattrapage au réveil (UJ-6, PARC-06, OQ-20). Cette story pose `apps/decky` (interface TypeScript, backend Python) et `packaging/steamos`, avec les toasts de la porte et de l'envoi ; le panneau et la modale de conflit viennent avec 5.2. Personne n'intervient : tout se teste avec un Steam simulé, et l'essai sur un vrai Deck est un contrôle différé du fondateur.

## Requirements

- **E05-REQ-01 — Service utilisateur :** Le paquet SteamOS doit faire tourner le Démon en service systemd utilisateur, hors Flatpak.
- **E05-REQ-02 — Démarrage avec la session :** WHEN la session de l'utilisateur du Steam Deck démarre, systemd doit lancer le Démon.
- **E05-REQ-03 — Relance :** IF le Démon s'arrête sur une erreur, THEN systemd doit le relancer.
- **E05-REQ-04 — Installation par le plugin :** WHEN le plugin démarre sans Démon installé, le plugin doit installer le Démon qu'il embarque et activer son service utilisateur.
- **E05-REQ-05 — Un seul Démon :** IF un Démon tient déjà l'état local, comme celui de l'application de bureau, THEN le plugin doit utiliser ce Démon sans en lancer un second.
- **E05-REQ-06 — Client de l'API locale :** Le plugin doit passer par l'API locale du Démon pour chaque opération, sans lire ni écrire une sauvegarde.
- **E05-REQ-07 — Démon injoignable :** IF l'API locale du Démon ne répond pas, THEN le plugin doit signaler l'échec et laisser le jeu démarrer.
- **E05-REQ-08 — Archive du plugin :** La construction doit produire une archive du plugin installable par l'installation manuelle de Decky Loader.
- **E05-REQ-09 — Langue :** Le plugin doit présenter chaque texte dans la langue de Steam, en anglais, en français ou en espagnol, l'anglais à défaut.
- **E05-REQ-10 — Raccourci relié :** WHEN un raccourci non-Steam est lancé, le Démon doit trouver son Adaptateur d'après la commande du raccourci et le catalogue.
- **E05-REQ-11 — Identité de session :** Le plugin doit identifier chaque session par le gameID 64 bits du raccourci, jamais par `unAppID`.
- **E05-REQ-12 — Raccourci non relié :** IF le Démon ne relie le raccourci à aucun Adaptateur, THEN le plugin doit laisser le jeu démarrer sans porte.
- **E05-REQ-13 — Porte au lancement :** WHEN un raccourci relié est lancé, le plugin doit appeler `prepare` pour son Adaptateur au signal de lancement de Steam.
- **E05-REQ-14 — Porte bornée :** Le plugin doit laisser démarrer le jeu au plus 10 secondes après le signal de lancement.
- **E05-REQ-15 — Porte rapide :** WHEN `prepare` répond en moins d'une seconde, le plugin ne doit afficher aucun message.
- **E05-REQ-16 — Porte lente :** WHILE `prepare` dure plus d'une seconde, le plugin doit afficher la modale `gate.fetching`.
- **E05-REQ-17 — Lancement hors ligne :** IF `prepare` rend la Liaison `unverified`, THEN le plugin doit afficher le toast `gate.offline`.
- **E05-REQ-18 — Choix non fait :** IF le joueur n'a choisi aucune version d'un Conflit trouvé à la porte, THEN le plugin doit lancer le jeu avec la version du Deck.
- **E05-REQ-19 — Conflit gardé :** WHEN le jeu démarre sans choix sur un Conflit, le Démon doit garder ce Conflit ouvert.
- **E05-REQ-20 — Mode de repli :** IF Steam ne permet pas de retarder le lancement, THEN le plugin doit appeler `prepare` sans bloquer et montrer un Conflit à la sortie.
- **E05-REQ-21 — Envoi à la sortie :** WHEN Steam signale la fin d'un raccourci relié, le plugin doit appeler `finish` pour son Adaptateur.
- **E05-REQ-22 — Bouton Steam :** WHEN le joueur quitte le jeu par le bouton Steam, le plugin doit appeler `finish` pour son Adaptateur.
- **E05-REQ-23 — Sortie en double :** IF le Démon a déjà envoyé la Version à la fin de l'émulateur, THEN le `finish` du plugin ne doit créer aucune autre Version.
- **E05-REQ-24 — Aucun script enveloppe :** Le plugin ne doit dépendre d'aucun script enveloppe autour de la commande du jeu.
- **E05-REQ-25 — Rattrapage au réveil :** WHEN Steam signale la reprise après une veille, le plugin doit demander au Démon une synchronisation.
- **E05-REQ-26 — Rattrapage au retour du réseau :** WHEN le réseau revient, le Démon doit envoyer chaque Version en attente sans action du joueur.
- **E05-REQ-27 (OKR-3) — Session comptée :** WHEN un raccourci relié passe par `prepare` puis `finish`, le Démon doit enregistrer une session de jeu de cet Adaptateur.
- **E05-REQ-28 (OKR-4) — Veille pendant la mesure :** IF une veille survient entre la sortie et l'acceptation par le Service, THEN le Démon doit marquer « interrompue » la mesure du délai d'envoi.
- **E05-REQ-29 — Toast du rattrapage :** WHEN un rattrapage envoie des Versions, le plugin doit afficher un toast qui en donne le nombre.
- **E05-REQ-30 — Toast d'échec :** IF un envoi à la sortie ou un rattrapage échoue, THEN le plugin doit afficher un toast d'échec.
- **E05-REQ-31 — Conflit à l'envoi :** WHEN un envoi finit en Conflit, le plugin doit afficher le toast qui annonce le choix au prochain lancement.
- **E05-REQ-32 — Succès silencieux :** WHEN un envoi à la sortie réussit en moins de 30 secondes, le plugin ne doit afficher aucun toast.

Critères propres à la story :

- Les opérations ajoutées au Démon (relier un raccourci à un Adaptateur, signaler une veille si besoin) doivent figurer dans `contracts/localapi/localapi-v1.yaml` et exister aussi en sous-commande de `syncsave` (AD-03).
- Chaque nouveau texte du plugin doit avoir sa clé dans `i18n/{en,fr,es}/`, et le contrôle de complétude de l'intégration continue doit couvrir ces clés (AD-22).
- L'intégration continue doit faire tourner les tests du plugin (TypeScript et Python) sur Linux, à côté des tests Go, et compiler `./cmd/syncsave` pour `linux/amd64` avec `CGO_ENABLED=0`.
- Le plugin ne doit écrire dans ses journaux ni le jeton de l'API locale ni un chemin personnel complet.

## Invariants & Boundaries

- Binding invariants : `INV-3` (une sortie hors réseau laisse la Version en attente, jamais remplacée), `INV-9` (échec visible en mode Jeu), `INV-13` (trois langues), `INV-16` (durées en horloge monotone, veille comprise), `INV-18` (sans choix, le jeu part sur la version du Deck et le Conflit reste ouvert).
- Must not change : le moteur de E02 (validation conditionnelle, Conflits, historique, file et nouvelle tentative toutes les 30 s) ; l'envoi par la fin du processus de l'émulateur reste actif pour un raccourci non relié ; les codes d'erreur existants de l'API locale.
- Hors de cette story : panneau, appairage, modale de conflit et historique (5.2) ; écran de licence et espace compte (5.3) ; publication dans la boutique de Decky.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E05-REQ-01 à E05-REQ-03 | unité systemd de `packaging/steamos` | `systemd-analyze verify` passe ; l'unité est de type utilisateur, démarre avec la session (`default.target`) et porte `Restart=on-failure` | contrôle de l'intégration continue sur Ubuntu |
| E05-REQ-04, E05-REQ-05 | backend du plugin avec un faux `systemctl --user`, sans Démon puis avec un Démon qui tient le verrou | installation et activation dans le premier cas ; aucune installation ni second Démon dans le second | test Python |
| E05-REQ-06, E05-REQ-07 | interface du plugin face à une API locale coupée | toast d'échec ; le faux Steam reçoit l'autorisation de lancer ; aucun accès direct aux dossiers des émulateurs dans le code du plugin | test TypeScript ; revue par recherche de chemins dans `apps/decky` |
| E05-REQ-08 | construction du plugin | une archive avec `plugin.json`, l'interface compilée, le backend et le Démon `linux/amd64` | étape de l'intégration continue |
| E05-REQ-09 | faux Steam en espagnol, puis en allemand | textes en espagnol, puis en anglais | test TypeScript |
| E05-REQ-10, E05-REQ-12 | fausse arborescence `~/.steam/steam/userdata/<id>/config/shortcuts.vdf` avec un raccourci Dolphin Flatpak, un RetroArch EmuDeck et un navigateur | les deux premiers reliés à `dolphin` et `retroarch` ; le troisième relié à rien, sans porte | test Go du Démon sous Linux |
| E05-REQ-11 | faux événement de lancement dont `unAppID` vaut 0 et le gameID vaut une valeur de 64 bits | la session suit le gameID de bout en bout | test TypeScript |
| E05-REQ-13, E05-REQ-15 | faux lancement ; `prepare` répond en 300 ms | `prepare` appelé pour l'Adaptateur ; aucune modale ni toast ; le faux Steam lance le jeu | test TypeScript |
| E05-REQ-14, E05-REQ-16 | `prepare` qui ne répond pas | modale `gate.fetching` après 1 s ; lancement autorisé à 10 s au plus | test TypeScript, horloge simulée |
| E05-REQ-17 | `prepare` rend `unverified`, cause `offline` | toast `gate.offline` ; jeu lancé | test TypeScript |
| E05-REQ-18, E05-REQ-19 | `prepare` rend `conflict` | jeu lancé sur la version du Deck ; `syncsave conflicts` liste toujours le Conflit après `finish` | test de bout en bout, Démon et Service de test |
| E05-REQ-20 | faux Steam sans moyen de retarder le lancement | `prepare` appelé sans attendre ; à la sortie, toast de conflit | test TypeScript |
| E05-REQ-21, E05-REQ-22 | fausse fin de l'application, puis fausse sortie par le bouton Steam | `finish` appelé une fois pour l'Adaptateur dans chaque cas | test TypeScript |
| E05-REQ-23 | `finish` du plugin après l'envoi fait par le Démon à la fin du processus | `syncsave history` montre une seule nouvelle Version | test Go |
| E05-REQ-24 | lecture de la commande des raccourcis de test après installation du plugin | commande inchangée, aucune enveloppe ajoutée | test Python |
| E05-REQ-25, E05-REQ-26, E05-REQ-29 | sortie avec le Service coupé (`upload_pending`), puis faux réveil et Service rétabli | synchronisation demandée au réveil ; Version acceptée sans action ; toast « 1 sauvegarde envoyée » | test de bout en bout |
| E05-REQ-27 (OKR-3) | `prepare` puis `finish` d'un raccourci relié | une session de l'Adaptateur dans `syncsave status` | test Go |
| E05-REQ-28 (OKR-4) | veille simulée entre la sortie et l'acceptation | mesure marquée « interrompue », jamais complétée par l'heure système | test Go, horloges simulées |
| E05-REQ-30, E05-REQ-31 | envoi refusé (`failed`), puis envoi qui finit en `conflict` | toast d'échec, puis toast du choix au prochain lancement | test TypeScript |
| E05-REQ-32 | envoi réussi en 5 s, puis en 40 s | aucun toast, puis un toast | test TypeScript, horloge simulée |

Verify: Dans GitHub Actions sur Ubuntu, un faux `SteamClient` et une fausse arborescence `~/.steam` pilotent le plugin face à un vrai Démon et à un Service de test : un faux lancement du raccourci Dolphin récupère la Version venue d'un second Démon avant le jeu, une fausse sortie l'envoie, puis une sortie Service coupé suivie d'un faux réveil l'envoie au retour du Service. Contrôle manuel différé, par le fondateur sur un Steam Deck physique : le même parcours avec un vrai raccourci non-Steam, une sortie par le bouton Steam et une veille avec Wi-Fi coupé ; il note quel mode de la porte s'active.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/epic-steam-deck-mode-jeu.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-03, AD-16, AD-17, AD-22, AD-24 ; Réponses aux questions techniques du PRD, OQ-20 ; Monorepo)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#decky-e05
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-06--steam-deck-en-mode-jeu--porte-partie-veille
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E05 (notes « Saved for this epic »)
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-20 : la sortie par le bouton Steam et l'événement de reprise sont-ils exposés par Decky ? » levée : la construction suit l'approche de l'architecture avec un Steam simulé, les deux modes de la porte sont construits, et l'essai sur un Steam Deck physique devient un contrôle manuel différé ; hitl passe de true à false.
- Assumption: Le plugin embarque le Démon `linux/amd64` et l'installe avec son unité systemd utilisateur si aucun Démon n'est présent ; il partage l'état local et le verrou de l'application de bureau. `[HYPOTHÈSE]`
- Assumption: Le backend Python tourne sans le drapeau `root` de Decky et pilote le service par `systemctl --user`. `[HYPOTHÈSE]`
- Assumption: Le Démon relie un raccourci à un Adaptateur en lisant `shortcuts.vdf` et en comparant la commande aux exécutables déclarés par le catalogue (Flatpak, EmuDeck, AppImage). `[HYPOTHÈSE]`
- Assumption: Le réveil se voit par l'événement de reprise de Steam côté plugin et par l'écart entre horloge de démarrage et horloge monotone côté Démon ; une veille rend la mesure d'OKR-4 « interrompue ». `[HYPOTHÈSE]`
- Assumption: Les noms des événements Steam (`RegisterForGameActionStart`, `RegisterForAppLifetimeNotifications`, événement de reprise) sont ceux de l'architecture et de la communauté Decky ; le faux `SteamClient` les imite, et le contrôle sur Deck les confirme. `[HYPOTHÈSE]`
- Contrôle en plus (risque élevé) : un lancement suivi d'une sortie en moins de 10 s, pendant que `prepare` attend encore, ne doit ni écrire une Version reçue pendant que le jeu tourne, ni perdre l'appel à `finish`.
