---
id: 4
type: story
title: "Les sauvegardes du fondateur passent par roketlab et survivent à une perte du serveur"
parent: epic-synchro-switch-sur-pc
covers: [E02-REQ-57, E02-REQ-58, E02-REQ-59, E02-REQ-60, E02-REQ-61, E02-REQ-62, E02-REQ-63, E02-REQ-64]
okrs: [OKR-3, OKR-4, OKR-6]
invariants: [INV-10, INV-11, INV-12, INV-19]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
after: [3, "1.3"]
refined: true
hitl: true
risk: high
---

# Les sauvegardes du fondateur passent par roketlab et survivent à une perte du serveur

## Description

L'API de synchro et MinIO rejoignent la pile `syncsave` de roketlab, avec une copie nocturne chiffrée, les erreurs vers GlitchTip, des sondes internes et le relais des rapports consentis ; une restauration à l'essai réussit. Une personne intervient : le fondateur donne l'accès à roketlab et à Portainer, le projet GlitchTip (OQ-28) et la cible de copie (OQ-5).

## Requirements

- **E02-REQ-57 — Pile complétée :** La pile `syncsave` de roketlab doit faire tourner l'API de synchro et MinIO à côté du Service et de Postgres.
- **E02-REQ-58 — MinIO interne :** MinIO doit écouter seulement sur le réseau interne `syncsave-internal`.
- **E02-REQ-59 — Copie nocturne :** Le conteneur de copie doit copier chaque nuit la base et les blobs dans un dépôt restic chiffré, hors du volume de production.
- **E02-REQ-60 — Restauration de la copie :** WHEN le fondateur restaure la copie à l'essai, la pile restaurée doit retrouver les Versions de la veille.
- **E02-REQ-61 — Erreurs du Service :** WHEN le Service rencontre une erreur interne, il doit l'envoyer à GlitchTip.
- **E02-REQ-62 — Sondes internes :** Le Service doit exposer `/healthz`, `/readyz` et `/metrics` sur le réseau interne seulement.
- **E02-REQ-63 — Rapports consentis :** IF le joueur n'a pas donné son accord explicite, THEN le Démon ne doit envoyer aucun rapport au Service.
- **E02-REQ-64 — Relais anonymisant :** WHEN le Service reçoit un rapport consenti, il doit retirer les chemins personnels avant de le transmettre.

## Invariants & Boundaries

- Binding invariants : `INV-10` (auto-hébergé), `INV-11` (stockage portable), `INV-12` (ressources bornées), `INV-19` (rapports consentis).
- Must not change : la somme des limites de processeur de la pile vaut 1,00 cœur au plus (AD-19) ; la pile et la route de roketlab viennent de la story 1.3 ; seul `syncsave-server` rejoint le réseau Traefik.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E02-REQ-57, E02-REQ-58 | stack Portainer `syncsave` mise à jour | `syncsave-minio` et `syncsave-backup` en bonne santé, limites déclarées ; MinIO injoignable hors `syncsave-internal` | inspection et test de port |
| INV-12, CM-3 | une semaine de charge réelle | pile sous 1 cœur au p95 ; somme des limites ≤ 1,00 | lecture de `/metrics` ou de cAdvisor |
| E02-REQ-59 | nuit suivant le déploiement | instantané restic chiffré : `pg_dump` et blobs, hors du volume de production | inspection du dépôt restic |
| E02-REQ-60 | restauration de l'instantané sur une pile vide | les Versions de la veille et leurs Têtes sont présentes | exercice de restauration |
| E02-REQ-61 | erreur interne provoquée | événement dans le projet GlitchTip du Service | test en production |
| E02-REQ-62 | `/healthz`, `/readyz`, `/metrics` depuis Internet puis depuis le réseau interne | injoignables de l'extérieur ; joignables en interne | test HTTP |
| E02-REQ-63 | Démon sans accord explicite | aucune requête vers `/v1/telemetry` | test négatif |
| E02-REQ-64 | rapport consenti contenant `C:\Users\<nom>\…` | chemin personnel retiré avant GlitchTip et les agrégats | test d'intégration |

Verify: Sur roketlab, le Démon du PC du fondateur synchronise par le domaine en HTTPS ; le lendemain, l'instantané de la nuit restauré sur une pile vide retrouve les Versions de la veille.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/epic-synchro-switch-sur-pc.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-12, AD-19, AD-20, AD-21 ; Déploiement sur roketlab ; Enveloppe d'exploitation)
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md

## Notes

- Unknown: OQ-28 — projet GlitchTip et nom d'hôte interne. La story ne démarre pas sans lui.
- Assumption: Tant qu'OQ-5 reste ouverte, la copie va sur un autre volume de roketlab et le Service ne garde que les sauvegardes du fondateur (AD-20).
- Assumption: La sonde `/healthz` existe depuis la story 1.3 ; cette story ajoute `/readyz` et `/metrics` (E02-REQ-62).
- Open question: OQ-27 — supervision existante sur roketlab pour lire `/metrics` et alerter ; OQ-11 — télémétrie anonyme retenue ou non. (utilisateur)
- Contrôle en plus (risque élevé) : mesurer la charge de la pile au p95 pendant une semaine (CM-3, AD-19).
