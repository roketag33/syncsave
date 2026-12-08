---
id: 4
type: story
title: "L'application de bureau montre l'état de chaque jeu en pilotant le Démon"
parent: epic-application-de-bureau
covers: [E04-REQ-01, E04-REQ-02, E04-REQ-03, E04-REQ-04, E04-REQ-05, E04-REQ-06, E04-REQ-07, E04-REQ-08, E04-REQ-09, E04-REQ-10, E04-REQ-11, E04-REQ-12, E04-REQ-13, E04-REQ-14, E04-REQ-15, E04-REQ-16, E04-REQ-17, E04-REQ-18, E04-REQ-19, E04-REQ-20, E04-REQ-21, E04-REQ-22]
okrs: [OKR-3]
invariants: [INV-9, INV-13, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/localapi/localapi-v1.yaml
  - .github/workflows/ci.yml
  - i18n/i18n.go
after: ["2.3"]
refined: true
hitl: false
risk: high
---

# L'application de bureau montre l'état de chaque jeu en pilotant le Démon

## Description

Cette story pose `apps/desktop` : une coque Tauri v2 avec vue système, une interface en TypeScript et React, leur outillage et un job de CI à part. L'application lance ou retrouve le Démon, puis le pilote par l'API locale (AD-03) : menu de la zone de notification (ECR-22), fenêtre Jeux aux sept états (ECR-16), « Synchroniser maintenant » et Problèmes (ECR-24), en trois langues. Elle ouvre la voie de code de l'epic ; les écrans de conflit (4.2), de mise en route (4.5) et de réglages (4.6) s'y ajoutent. Personne n'intervient.

## Requirements

- **E04-REQ-01 — Cliente de l'API locale :** L'application de bureau doit lire et changer l'état des Sauvegardes seulement par l'API locale du Démon.
- **E04-REQ-02 — Démon lancé :** WHEN l'application démarre sans Démon actif sur l'état local, l'application doit lancer le Démon livré avec elle.
- **E04-REQ-03 — Démon déjà actif :** WHEN un Démon tient déjà l'état local, l'application doit se connecter à ce Démon sans en lancer un second.
- **E04-REQ-04 — Jeton gardé :** L'application ne doit jamais écrire le jeton de l'API locale dans un journal ni le transmettre à sa vue web.
- **E04-REQ-05 — Démon injoignable :** IF l'API locale ne répond pas, THEN l'application doit afficher que la synchro est arrêtée et proposer de relancer le Démon.
- **E04-REQ-06 — Menu de notification :** L'application doit offrir dans la zone de notification la ligne d'état, « Synchroniser maintenant », « Ouvrir », « À trancher ({n}) » et « Quitter ».
- **E04-REQ-07 — Icône d'état :** L'application doit montrer par l'icône de notification l'état global : à jour, synchro en cours, attention, échec ou hors ligne.
- **E04-REQ-08 — Sans zone de notification :** IF le bureau Linux n'offre aucune zone de notification, THEN l'application doit garder une fenêtre réduite et continuer en arrière-plan.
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

Critères propres à la story :

- Le code de l'application doit vivre dans `apps/desktop` (section Monorepo) ; les textes du joueur dans `i18n/{en,fr,es}/desktop.json`, que vérifie déjà le test `TestEmbeddedCatalog` de la CI (AD-22).
- Les versions de Node, du gestionnaire de paquets, de TypeScript, de React, de Vite et de Tauri doivent être épinglées, avec un fichier de verrouillage commité (arch-spine, Pile technique : « à épingler au premier commit de l'epic »).
- La pastille d'état doit suivre DESIGN.md : icône plus mot, jetons `status-*`, aucune animation sauf « Synchro en cours », coupée si le mouvement est réduit.
- L'interface doit tourner aussi dans un navigateur, la couche native remplacée par un proxy de développement vers l'API locale, pour les tests de bout en bout de la CI.
- Aucun fichier `.go` ne doit naître sous `apps/desktop`, pour que `gofmt -l .` et `go vet ./...` restent inchangés.

## Invariants & Boundaries

- Binding invariants : `INV-9` (échec visible : Problèmes jusqu'à la résolution), `INV-13` (trois langues), `INV-16` (aucune horloge d'appareil : aucun tri par une date d'Appareil).
- Must not change : les jobs `go`, `windows` et `docker` de `.github/workflows/ci.yml` gardent leurs étapes ; l'API locale garde son authentification par jeton et son contrôle de `Host` ; le Démon reste la seule autorité sur les Sauvegardes (AD-03).
- Hors de cette story : conflits, historique et restauration (4.2) ; installateurs et mise à jour (4.1) ; mise en route et onglet Appareils (4.5) ; réglages et licence (4.6) ; accroche au lancement (4.3).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-01 | revue des appels de l'interface | aucun accès direct aux dossiers des émulateurs ni au Service ; seuls des appels à l'API locale | test unitaire sur le client, revue du code |
| E04-REQ-02, E04-REQ-03 | coque lancée sans Démon, puis avec un Démon déjà actif | un Démon lancé dans le premier cas ; aucun second Démon dans le second (verrou intact) | test de la couche native, Démon réel dans la CI |
| E04-REQ-04 | lecture des journaux de la coque et des messages vers la vue web après un appel | le jeton n'apparaît nulle part | test automatisé |
| E04-REQ-05 | Démon arrêté pendant que la fenêtre est ouverte | message « synchro arrêtée » et action de relance ; la relance remet l'état | test de bout en bout |
| E04-REQ-06, E04-REQ-07 | état global à jour, en cours, attention, échec, hors ligne | entrées du menu présentes ; icône propre à chaque état | test unitaire du modèle du menu ; contrôle manuel différé sur Windows et Linux réels |
| E04-REQ-08 | environnement sans zone de notification simulé | fenêtre réduite gardée, Démon toujours actif | test unitaire de la couche native |
| E04-REQ-09, E04-REQ-10 | réponse de `GET /v1/status` couvrant les sept codes d'état | une ligne par jeu (Eden et Lichii sur une ligne), chaque pastille avec son icône et son libellé | test de composant |
| E04-REQ-11 | clic sur « Synchroniser maintenant », Sauvegarde « À envoyer » | appel `POST /v1/sync` ; la ligne passe à « À jour » | test de bout en bout, Démon réel et Service de test |
| E04-REQ-12, E04-REQ-13, E04-REQ-14 | Service arrêté pendant un envoi, puis relancé | échec listé dans Problèmes avec cause, conséquence, action ; retiré après le rattrapage ; un toast ne s'affiche jamais seul | test de bout en bout |
| E04-REQ-15 | Démon sans aucune Sauvegarde | message d'attente de la première partie | test de composant |
| E04-REQ-16 | Démon sans accès au Service | pastille globale « Hors ligne » ; aucune modale bloquante | test de composant |
| E04-REQ-17 | deux Sauvegardes dont les dates d'Appareil sont inversées | ordre de la liste inchangé par ces dates | test unitaire |
| E04-REQ-18, E04-REQ-19 | système en espagnol, puis en japonais | textes en espagnol, puis en anglais ; toute clé présente en `en`, `fr`, `es` | test unitaire ; `TestEmbeddedCatalog` |
| E04-REQ-20 | parcours au clavier seul | chaque action atteinte par Tab et Entrée, focus visible | test de composant au clavier |
| E04-REQ-21 | changement du contrat sans régénération du client | job `desktop` en échec | étape de CI |
| E04-REQ-22 | push sur `main` | job `desktop` vert ; jobs Go inchangés et verts | GitHub Actions |

Verify: Dans GitHub Actions, le job `desktop` passe ; un test de bout en bout lance un Démon réel face à un Service de test, sert l'interface dans un navigateur, et une Sauvegarde passe de « À envoyer » à « À jour » après « Synchroniser maintenant » ; un Service arrêté fait apparaître l'échec dans Problèmes. Contrôle manuel différé : icône et menu dans la zone de notification sur un Windows et un Linux réels.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-03, AD-16, AD-22 ; Pile technique ; Monorepo ; États d'une Sauvegarde sur un Appareil)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#vocabulaire-des-états
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-globaux
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-de-composants
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- contract — contracts/localapi/localapi-v1.yaml
- ci — .github/workflows/ci.yml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve, née du redécoupage : la coque et l'outillage TypeScript se construisent dès que l'API locale existe (2.3), sans attendre E03 ni E07.
- Assumption: Tauri v2, vue système, TypeScript et React : penchant de l'arch-spine retenu. La couche native (Rust, minimale) tient la zone de notification, la fenêtre, le lancement du Démon et le relais des appels ; elle lit `localapi.addr` et `localapi.token` dans l'état local du Démon. `[HYPOTHÈSE]`
- Assumption: L'interface lit `GET /v1/status` environ toutes les 2 s, sans appel au Service. `[HYPOTHÈSE]`
- Assumption: Le binaire du Démon est livré à côté de la coque (sidecar) ; en développement et en CI, il vient de `go build ./cmd/syncsave`. `[HYPOTHÈSE]`
- Assumption: Les tests de bout en bout tournent dans GitHub Actions ; Defender bloque les binaires compilés sur le PC du fondateur.
- Contrôle en plus (risque élevé) : la couche native ne doit relayer que les routes de `localapi-v1.yaml`, jamais une URL arbitraire venue de la vue web.
