---
id: 4
type: story
title: "Le joueur connecte ou reconnecte son stockage depuis l'espace compte web"
parent: epic-stockage-du-joueur
covers: [E08-REQ-36, E08-REQ-37, E08-REQ-38, E08-REQ-39, E08-REQ-40, E08-REQ-41, E08-REQ-42]
okrs: []
invariants: [INV-9, INV-13, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/openapi/syncsave-v1.yaml
  - i18n/i18n.go
after: [1, "7.3"]
refined: true
hitl: false
risk: medium
---

# Le joueur connecte ou reconnecte son stockage depuis l'espace compte web

## Description

L'espace compte web de la story 7.3 reçoit un panneau Stockage (ECR-06) : le joueur y voit l'état de son stockage (connecté, en erreur, déconnecté), son adresse et son identifiant, jamais le mot de passe ; il le connecte par Nextcloud (Login Flow v2 mené par le Service) ou par un WebDAV générique, et le reconnecte après une erreur. Le Service teste le stockage avant de garder l'identifiant chiffré, et les Appareils reprennent l'envoi à leur synchro suivante. C'est la voie d'une console sans PC (PRD, Périmètre, Espace compte web ; AD-13). Personne n'intervient.

## Requirements

- **E08-REQ-36 — État sur le web :** L'espace compte doit afficher l'état du stockage du joueur (connecté, en erreur, déconnecté), son adresse et son identifiant, jamais le mot de passe.
- **E08-REQ-37 — Connexion sur le web :** WHEN le joueur donne dans l'espace compte une adresse WebDAV, un identifiant et un mot de passe d'application, le Service doit tester le stockage puis garder l'identifiant chiffré.
- **E08-REQ-38 — Nextcloud sur le web :** WHEN le joueur choisit Nextcloud dans l'espace compte, le Service doit obtenir le mot de passe d'application par le Login Flow v2 de Nextcloud.
- **E08-REQ-39 — Échec sur le web :** IF le test du stockage échoue dans l'espace compte, THEN l'espace compte doit présenter la cause dans la langue du joueur et ne rien enregistrer.
- **E08-REQ-40 — Reconnexion :** WHEN le joueur reconnecte son stockage, le Service doit remplacer l'identifiant gardé, et chaque Appareil doit reprendre l'envoi à sa synchro suivante.
- **E08-REQ-41 — Autre serveur :** IF une reconnexion vise une autre adresse que le stockage connecté, THEN le Service doit demander une confirmation explicite et dire que les Versions déjà envoyées restent dans l'ancien stockage.
- **E08-REQ-42 — Trois langues :** Le panneau Stockage de l'espace compte et chaque cause d'échec du stockage doivent exister en anglais, en français et en espagnol.

Critères propres à la story :

- Le test de connexion du Service réutilise le client WebDAV de la 8.1 et la garde contre les adresses internes de la 8.3 (E08-REQ-31), ainsi que le refus des adresses non HTTPS (E08-REQ-05).
- Les formulaires du panneau passent par la protection anti-falsification de l'espace compte (E07-REQ-76) ; le mot de passe saisi n'est jamais renvoyé dans la page, même après un échec.
- Les textes passent par le catalogue de messages `i18n/` (AD-22), registre de l'UX : vouvoiement en français, tutoiement en espagnol ; la cause « identifiants refusés » reprend `failure.storage`.
- Le panneau suit `DESIGN.md` et les Modèles de composants d'EXPERIENCE.md ; Google Drive et Dropbox y restent visibles, non sélectionnables, avec la mention `storage.later` (ECR-11, OQ-9).
- Un Appareil qui a mis en cache un identifiant refusé le redemande au Service à sa synchro suivante et repart sans saisie.

## Invariants & Boundaries

- Binding invariants : `INV-9` (une cause d'échec claire, rien d'enregistré), `INV-13` (trois langues), `INV-20` (le mot de passe d'application appartient au stockage, l'accès à l'espace compte reste celui de la 7.3, sans mot de passe SyncSave).
- Must not change : l'entrée dans l'espace compte (lien à usage unique ou clé de licence, 7.3) ; le chiffrement et la remise de l'identifiant aux Appareils (8.1) ; aucune Version n'est déplacée lors d'une reconnexion.
- Hors de cette story : écran ECR-11 du bureau (E04) ; écrans du stockage sur Decky et les consoles (E05, E06), qui renvoient vers ECR-06 ; déconnexion du stockage sans remplaçant ; Google Drive et Dropbox (8.2).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E08-REQ-36 | espace compte ouvert par `syncsave account web` sur un compte au stockage connecté, puis en erreur, puis sans stockage | les trois états, adresse et identifiant affichés ; le mot de passe n'apparaît nulle part dans le HTML | test HTTP de l'espace compte |
| E08-REQ-37, E08-REQ-39 | formulaire WebDAV avec un mot de passe faux, puis le bon, face au serveur WebDAV de test | cause affichée et rien d'enregistré ; puis identifiant gardé chiffré, état « connecté » | test HTTP de l'espace compte |
| E08-REQ-38 | choix Nextcloud face au faux serveur du Login Flow v2 | lien de connexion présenté, sondage par le Service, identifiant testé puis gardé | test Go ; job CI `nextcloud` |
| E08-REQ-40 | stockage en erreur sur un Démon appairé, reconnexion sur le web, puis `syncsave sync` sur le Démon | le Démon reprend l'identifiant neuf et envoie sa Version en attente | test de bout en bout |
| E08-REQ-41 | reconnexion vers une autre adresse, sans puis avec confirmation | refus sans confirmation, avec le texte sur l'ancien stockage ; accepté avec | test HTTP de l'espace compte |
| E08-REQ-42 | panneau et causes d'échec rendus en `en`, `fr`, `es` | chaque texte présent dans les trois langues ; aucune clé manquante | contrôle `i18n` de l'intégration continue |

Verify: Dans GitHub Actions, espace compte ouvert par `syncsave account web` et serveur WebDAV de test : un mot de passe faux affiche la cause en anglais, français et espagnol sans rien enregistrer ; une connexion réussie est reprise par un Démon appairé qui envoie sa Version en attente ; une reconnexion vers une autre adresse exige une confirmation ; le mot de passe n'apparaît jamais dans le HTML rendu.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/epic-stockage-du-joueur.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-13, AD-14, AD-22, AD-23)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-06)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-11, textes du choix du stockage)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-globaux (Stockage en erreur)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve, née du redécoupage : le panneau Stockage d'ECR-06 attend l'espace compte de la 7.3 ; il permet de connecter le stockage d'une console sans PC.
- Assumption: Une reconnexion vers une autre adresse est permise après confirmation, sans déplacer les Versions ; les Versions de l'ancien stockage restent listées et leur récupération échoue de façon visible si l'ancien stockage n'est plus joignable. `[HYPOTHÈSE]`
- Assumption: La déconnexion pure (sans remplaçant) n'est pas offerte au MVP : un compte sans stockage ne pourrait plus ni envoyer ni récupérer ses Versions chez le joueur. `[HYPOTHÈSE]`
- Recommandation non bloquante : textes définitifs du panneau Stockage et des causes d'échec (identifiants refusés, adresse injoignable, écriture refusée, adresse non HTTPS) : Sally (`ux-epic` E08) en chat neuf, non bloquant ; sans elle, le builder écrit des textes courts dans le registre de l'UX.
