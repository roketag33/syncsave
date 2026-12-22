---
id: 6
type: story
title: "Un lien d'accès envoyé ne livre pas le stockage de quelqu'un d'autre"
parent: epic-stockage-du-joueur
covers: [E08-REQ-71, E08-REQ-72, E08-REQ-73, E08-REQ-74, E08-REQ-75]
okrs: []
invariants: [INV-9, INV-13, INV-15, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - internal/client/blobtargets/blobtargets.go
  - internal/server/web/storage.go
  - internal/server/web/storage_google.go
after: [2, 4]
refined: true
hitl: false
risk: high
---

# Un lien d'accès envoyé ne livre pas le stockage de quelqu'un d'autre

## Description

L'espace compte web s'ouvre par un lien d'accès à usage unique (story 7.3). Une personne qui ouvre le lien d'un autre se trouve dans le compte de cet autre. Si elle y connectait son Google Drive (8.2) ou son Nextcloud (8.4), les Appareils de ce compte recevaient un accès à son stockage, donc aux sauvegardes SyncSave qu'elle y garde déjà. Cette story ferme ce chemin avant l'ouverture de Google Drive aux joueurs.

## Requirements

- **E08-REQ-71 — Stockage d'un autre compte :** IF le stockage que le joueur connecte par l'espace compte web ne garde que les sauvegardes d'autres comptes SyncSave, THEN le Service doit refuser la connexion, avec sa cause, sans rien enregistrer, écrire, déplacer ni supprimer.
- **E08-REQ-72 — Dossier du compte :** WHEN le Service connecte un stockage, il doit y laisser le dossier du compte, pour que le stockage soit reconnu avant la première sauvegarde.
- **E08-REQ-73 — À qui est ce compte :** Le panneau Stockage doit nommer les Appareils du compte et ne commencer aucune connexion sans que le joueur confirme qu'ils sont à lui.
- **E08-REQ-74 — Stockage déjà à ce compte :** WHEN le stockage garde déjà un dossier ou une sauvegarde du compte, le Service doit accepter sa connexion, même si un autre compte s'en sert aussi.
- **E08-REQ-75 — Reprise du stockage :** WHEN un joueur ouvre son ancien compte par sa clé de licence ou par un de ses Appareils, le Service doit lui laisser reconnecter le stockage de ce compte.

Critères propres à la story :

- Le contrôle lit le stockage avant toute écriture. Un stockage qui ne se laisse pas lister n'est jamais accepté.
- Un fichier que quelqu'un d'autre partage avec le joueur dans Google Drive ne compte pas : n'importe qui peut en partager un.
- La règle fait partie de l'interface commune des stockages (`blobtargets.Store`) : un nouveau fournisseur, Dropbox compris (8.5), doit l'appliquer.
- Au plus un geste de plus pour le joueur : une case à cocher.

## Invariants & Boundaries

- Binding invariants : `INV-9` (cause visible), `INV-13` (textes en trois langues), `INV-15` (l'export ne change pas), `INV-20` (ni mot de passe ni e-mail).
- Must not change : la connexion par un Appareil (`PUT /v1/storage`), les contrats, les stockages déjà connectés.
- Hors de cette story : déplacer un stockage d'un compte à un autre ; les autres effets d'un lien envoyé (clé de licence ou Code d'appairage saisis dans le compte d'un autre, notés par la revue de la 7.3).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E08-REQ-71 | lien du compte A ouvert par quelqu'un qui connecte son Google Drive, puis son Nextcloud, où sont ses sauvegardes | 409 et sa cause ; `GET /v1/storage` d'un Appareil de A : aucun stockage ; fichiers inchangés | test de bout en bout |
| E08-REQ-71 | ligne `storage_connections` déjà écrite par A avec l'adresse et l'identifiant d'un autre | refus, ligne inchangée | test HTTP de l'espace compte |
| E08-REQ-72 | stockage connecté, sans aucune sauvegarde ; autre compte | refus | test HTTP de l'espace compte |
| E08-REQ-73 | formulaires sans la case, en trois langues | 409, aucune requête vers le stockage | test HTTP de l'espace compte |
| E08-REQ-74 | reconnexion ; stockage connecté avant cette story ; deux comptes d'une famille ; connexion interrompue puis refaite | connecté | test HTTP de l'espace compte |
| E08-REQ-75 | Appareil neuf dans un compte neuf, puis ancien compte ouvert par sa clé | refus, puis connecté | test HTTP de l'espace compte |

Verify: Dans l'intégration continue, avec les faux serveurs Google et WebDAV : une personne ouvre le lien d'accès du compte d'un autre et y connecte son propre stockage, qui garde déjà ses sauvegardes ; la connexion est refusée, les Appareils de l'expéditeur ne reçoivent aucun accès et aucun fichier ne change. Le même test échoue sur le code d'avant.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/epic-stockage-du-joueur.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-13, AD-14)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-06)

## Notes

- Decision: 2026-12-22 — Story née du risque noté par les revues des stories 7.3 et 8.2.
- Assumption: Une personne qui a perdu son compte ouvre de nouveau ce compte ; le stockage ne passe pas à un autre compte. `[HYPOTHÈSE : l'ancien compte connaît les sauvegardes du stockage, un compte neuf ne les verrait pas ; et une clé demandée dans la page du compte d'un autre serait un nouveau moyen de tromper]`
- Assumption: Deux comptes ne peuvent plus commencer à partager un même stockage par le web ; ceux qui le partagent déjà continuent. `[HYPOTHÈSE]`
- Open question: Un joueur en essai, sans clé, qui a perdu tous ses Appareils ne peut reprendre son Google Drive dans un compte neuf qu'en mettant lui-même à la corbeille ses anciens fichiers SyncSave (dans Nextcloud : déplacer le dossier `syncsave`, ou connecter depuis l'application). La page ne le dit pas, pour ne pas pousser à effacer des sauvegardes. Faut-il l'expliquer dans une page d'aide ? (utilisateur)
- Open question: Un mot de passe d'application Nextcloud ouvre tous les fichiers du joueur, pas seulement ceux de SyncSave. Pour une personne trompée qui n'a jamais utilisé SyncSave, seule la question « Reconnaissez-vous ces appareils ? » protège. Faut-il réserver la connexion de Nextcloud et WebDAV à l'application, au prix de la connexion d'une console sans PC (8.4) ? (utilisateur)
