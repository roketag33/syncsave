---
id: 2
type: story
title: "Un joueur synchronise par son Google Drive ou son Dropbox"
parent: epic-stockage-du-joueur
covers: [E08-REQ-43, E08-REQ-44, E08-REQ-45, E08-REQ-46, E08-REQ-47]
okrs: [OKR-3, OKR-5]
invariants: [INV-8, INV-9, INV-11]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - internal/server/blob/blobtest/blobtest.go
after: [1, 3, 4]
refined: false
hitl: true
risk: medium
---

# Un joueur synchronise par son Google Drive ou son Dropbox

> **Seconde vague, hors MVP** `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-9]`. Ne pas construire avant la fin du MVP. La story reste `refined: false` pour qu'aucune construction sans surveillance ne la prenne ; elle sera affinée à son ouverture, avec le spike des portées et de la durée des jetons (OQ-16).

## Description

Le joueur connecte Google Drive ou Dropbox sur la page de son compte ou dans l'application de bureau. Le Service, client OAuth, garde les jetons de rafraîchissement chiffrés et remet aux Appareils appairés, consoles comprises, des jetons d'accès courts ; une console n'a jamais besoin d'un navigateur (AD-13). Les blobs suivent la même clé, la même écriture atomique, le même élagage et la même validation conditionnelle que WebDAV (8.1, 8.3), et chaque client passe la suite de conformité de `BlobStore`.

**Comment la construire sans compte réel.** Tout le code et tous les tests passent par des doubles : un faux serveur d'autorisation OAuth 2.0 (code d'autorisation avec PKCE, rafraîchissement, révocation) et de faux serveurs des API Google Drive v3 et Dropbox v2, lancés par `httptest`, qui reproduisent les routes, les erreurs et les limites décrites dans leur documentation publique. Les identifiants de client OAuth viennent de la configuration du Service ; sans eux, le fournisseur reste masqué (E08-REQ-47). Seuls les essais réels attendent l'utilisateur : création des applications OAuth au nom de l'éditeur, vérification de l'application par Google, examen Dropbox à partir de 50 utilisateurs (PRD, E08, Saved for this epic).

## Requirements

- **E08-REQ-43 — Google Drive :** WHEN le joueur connecte Google Drive, le Service doit obtenir par OAuth un jeton de rafraîchissement de portée `drive.file` et le garder chiffré.
- **E08-REQ-44 — Dropbox :** WHEN le joueur connecte Dropbox, le Service doit obtenir par OAuth un jeton de rafraîchissement limité au dossier de l'application et le garder chiffré.
- **E08-REQ-45 — Jeton court :** WHEN un Appareil relié demande l'accès à un stockage OAuth, le Service doit lui remettre un jeton d'accès court, jamais le jeton de rafraîchissement.
- **E08-REQ-46 — Conformité OAuth :** Chaque client Google Drive et Dropbox doit passer la suite de conformité commune de `BlobStore` contre un faux serveur de l'API du fournisseur.
- **E08-REQ-47 — Fournisseurs masqués :** WHILE aucune application OAuth n'est configurée pour un fournisseur, le Service doit masquer ce fournisseur et garder WebDAV.

Critères propres à la story (provisoires, à revoir à l'affinage) :

- Les clients vivent dans `internal/client/blobtargets/gdrive` et `internal/client/blobtargets/dropbox` (Monorepo).
- L'écriture atomique et l'immuabilité suivent ce que chaque API offre (téléversement puis renommage, ou mode « ajout sans écraser ») ; le spike le fixe.

## Invariants & Boundaries

- Binding invariants : `INV-8` (élagage de la 8.3 étendu à ces fournisseurs), `INV-9` (jeton révoqué ou expiré visible), `INV-11` (clients conformes au contrat de `BlobStore`).
- Must not change : WebDAV reste disponible ; la concurrence se règle au Service (AD-13), sans écriture conditionnelle chez le fournisseur.
- Hors de cette story : tout le MVP de E08 (8.1, 8.3, 8.4).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E08-REQ-43, E08-REQ-44 | connexion face au faux serveur OAuth | jeton de rafraîchissement gardé chiffré ; portée demandée `drive.file` ou dossier d'application | test Go |
| E08-REQ-45 | Démon appairé demande l'accès | jeton d'accès court seulement ; le jeton de rafraîchissement n'apparaît dans aucune réponse | test d'intégration |
| E08-REQ-46 | `blobtest.Run` sur chaque client face à son faux serveur d'API | suite verte | test Go |
| E08-REQ-47 | Service sans identifiants de client OAuth | Google Drive et Dropbox masqués ; WebDAV disponible | test HTTP |
| essai réel | applications OAuth de l'éditeur configurées | une sauvegarde passe d'un PC à un autre par Google Drive, puis par Dropbox, sans navigateur sur le second | contrôle humain, après les examens |

Verify: Dans GitHub Actions, faux serveurs OAuth et faux serveurs des API Google Drive et Dropbox : les deux clients passent la suite de conformité de `BlobStore` et une sauvegarde passe d'un Démon simulé à l'autre sans navigateur sur le second ; contrôle humain : les mêmes essais avec les applications OAuth réelles de l'éditeur.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/epic-stockage-du-joueur.md, section Requirements (Seconde vague)
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-13 ; Réponses aux questions techniques, OQ-16)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E08 (Saved for this epic) ; Périmètre (Google Drive et Dropbox)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-11, `storage.later`)

## Notes

- hitl : création des applications OAuth Google et Dropbox au nom de l'éditeur, vérification Google et examen Dropbox, par l'utilisateur.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-9 : Google Drive et Dropbox font-ils partie du MVP ou d'une seconde vague ? » résolue : seconde vague, hors MVP. L'entrée reste au plan pour garder la trace ; le spike de E08 garde les portées Google et Dropbox et la durée des jetons pour cette vague.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Garde son id ; passe après 3 et 4 pour réutiliser l'élagage et le panneau Stockage ; reste `refined: false`.
- Assumption: Portées `drive.file` (Google) et dossier d'application (Dropbox), reprises d'AD-13, à confirmer par le spike. `[HYPOTHÈSE]`
- Open question: Applications OAuth au nom de l'éditeur, identité de l'éditeur (OQ-31), vérification Google et examen Dropbox. (utilisateur, à l'ouverture de la seconde vague)
