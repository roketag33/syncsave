---
id: 4
type: story
title: "Les sauvegardes du fondateur passent par roketlab et survivent à une perte du serveur"
parent: epic-synchro-switch-sur-pc
covers: [E02-REQ-57, E02-REQ-58, E02-REQ-59, E02-REQ-60, E02-REQ-61, E02-REQ-62, E02-REQ-63, E02-REQ-64, E02-REQ-65]
okrs: [OKR-3, OKR-4, OKR-6]
invariants: [INV-10, INV-11, INV-12, INV-19]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
after: [3, "1.3"]
refined: true
hitl: true
risk: high
---

# Les sauvegardes du fondateur passent par roketlab et survivent à une perte du serveur

## Description

L'API de synchro, le volume des blobs `syncsave-blobs` et le conteneur de copie `syncsave-backup` rejoignent la pile `syncsave` de roketlab, avec une copie nocturne chiffrée par restic, les erreurs vers le projet GlitchTip `syncsave-server` quand un DSN est configuré, des sondes internes et le relais des rapports consentis ; une restauration à l'essai réussit. Pas de MinIO : les blobs sont rangés par le pilote fichiers de `BlobStore` `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-29, OQ-28]`. Une personne intervient : le fondateur donne l'accès à roketlab et à Portainer et la cible de copie (OQ-5) ; il fournit le DSN GlitchTip s'il veut recevoir les erreurs, sans que la story l'attende.

## Requirements

- **E02-REQ-57 — Pile complétée :** La pile `syncsave` de roketlab doit ajouter l'API de synchro, le volume `syncsave-blobs` et le conteneur de copie `syncsave-backup` au Service et à Postgres. [DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29 : remplace « l'API de synchro et MinIO »]
- **E02-REQ-58 — Volume des blobs privé :** Le volume `syncsave-blobs` doit être monté seulement dans `syncsave-server`, en écriture, et dans `syncsave-backup`, en lecture seule. [DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29 : remplace « MinIO interne : MinIO doit écouter seulement sur le réseau interne `syncsave-internal` »]
- **E02-REQ-59 — Copie nocturne :** Le conteneur de copie doit copier chaque nuit la base et les blobs dans un dépôt restic chiffré, hors du volume de production.
- **E02-REQ-60 — Restauration de la copie :** WHEN le fondateur restaure la copie à l'essai, la pile restaurée doit retrouver les Versions de la veille.
- **E02-REQ-61 — Erreurs du Service :** WHEN le Service rencontre une erreur interne, il doit l'envoyer au projet GlitchTip `syncsave-server`. [DÉCISION DÉLÉGUÉE 2026-12-07, OQ-28 : deux projets, `syncsave-server` et `syncsave-clients`]
- **E02-REQ-62 — Sondes internes :** Le Service doit exposer `/healthz`, `/readyz` et `/metrics` sur le réseau interne seulement.
- **E02-REQ-63 — Rapports consentis :** IF le joueur n'a pas donné son accord explicite, THEN le Démon ne doit envoyer aucun rapport au Service.
- **E02-REQ-64 — Relais anonymisant :** WHEN le Service reçoit un rapport consenti, il doit retirer les chemins personnels avant de le transmettre.
- **E02-REQ-65 — DSN facultatif :** IF aucun DSN GlitchTip n'est configuré pour un projet, THEN le Service ne doit rien envoyer à ce projet. [DÉCISION DÉLÉGUÉE 2026-12-07, OQ-28 ; ajoutée le 2026-12-07]

## Invariants & Boundaries

- Binding invariants : `INV-10` (auto-hébergé), `INV-11` (stockage portable), `INV-12` (ressources bornées), `INV-19` (rapports consentis, désactivés par défaut).
- Must not change : les limites de processeur attribuées valent 0,80 cœur (`syncsave-server` 0,40, `syncsave-postgres` 0,30, `syncsave-backup` 0,10), avec 0,20 de réserve, 1,00 au plus (AD-18, AD-19) ; la pile et la route de roketlab viennent de la story 1.3 ; seul `syncsave-server` rejoint le réseau Traefik ; aucun conteneur de stockage objet, l'interface `BlobStore` garde la porte ouverte à un pilote S3 plus tard (AD-12).
- Hors de cette story : une nouvelle pile de supervision (OQ-27 : non) ; l'envoi d'erreurs des applications vers `syncsave-clients` (E03, E04).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E02-REQ-57 | stack Portainer `syncsave` mise à jour | `syncsave-server`, `syncsave-postgres` et `syncsave-backup` en bonne santé, limites déclarées ; aucun conteneur MinIO ni autre stockage objet | inspection Portainer et contrôle automatisé du fichier Compose |
| E02-REQ-58 | montages déclarés dans le Compose de production | `syncsave-blobs` monté en écriture dans `syncsave-server`, en lecture seule dans `syncsave-backup`, dans aucun autre conteneur | contrôle automatisé du fichier |
| INV-12 | fichier Compose de production | limites 0,40 + 0,30 + 0,10 = 0,80 cœur ; somme ≤ 1,00 | contrôle automatisé du fichier |
| INV-12, CM-3 | une semaine de charge réelle | pile sous 1 cœur au p95 | lecture de `/metrics` ou de cAdvisor |
| E02-REQ-59 | nuit suivant le déploiement | instantané restic chiffré : `pg_dump` et contenu de `syncsave-blobs`, hors du volume de production ; healthcheck de `syncsave-backup` en mauvaise santé si la dernière copie réussie a plus de 26 h (AD-21) | inspection du dépôt restic et test du healthcheck |
| E02-REQ-60 | restauration de l'instantané sur une pile vide | les Versions de la veille et leurs Têtes sont présentes | exercice de restauration |
| E02-REQ-61 | erreur interne provoquée, `SYNCSAVE_GLITCHTIP_SERVER_DSN` configuré | événement dans le projet GlitchTip `syncsave-server` | test en production |
| E02-REQ-65 | erreur interne provoquée, aucun DSN configuré | aucune requête vers GlitchTip ; le Service démarre et sert normalement | test automatisé |
| E02-REQ-62 | `/healthz`, `/readyz`, `/metrics` depuis Internet puis depuis le réseau interne | injoignables de l'extérieur ; joignables en interne | test HTTP |
| E02-REQ-63 | Démon sans accord explicite, réglage par défaut | aucune requête vers `/v1/telemetry` | test négatif |
| E02-REQ-64 | rapport consenti contenant `C:\Users\<nom>\…` | chemin personnel retiré avant GlitchTip et les agrégats | test d'intégration |

Verify: Sur roketlab, le Démon du PC du fondateur synchronise par le domaine en HTTPS ; le lendemain, l'instantané de la nuit restauré sur une pile vide retrouve les Versions de la veille.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/epic-synchro-switch-sur-pc.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-12, AD-18, AD-19, AD-20, AD-21 ; Déploiement sur roketlab ; Enveloppe d'exploitation)
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, section Technique

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-28 — projet GlitchTip et nom d'hôte interne. La story ne démarre pas sans lui. » résolue : projet `syncsave-server` (et `syncsave-clients` pour les applications), DSN facultatif `SYNCSAVE_GLITCHTIP_SERVER_DSN` ; sans DSN, rien n'est envoyé (E02-REQ-65). La story démarre sans lui ; le nom d'hôte reste à fournir par l'utilisateur.
- Assumption: Tant qu'OQ-5 reste ouverte, la copie va sur un autre volume de roketlab et le Service ne garde que les sauvegardes du fondateur (AD-20).
- Assumption: La sonde `/healthz` existe depuis la story 1.3 ; cette story ajoute `/readyz` et `/metrics` (E02-REQ-62).
- Open question: OQ-27 — supervision existante sur roketlab pour lire `/metrics` et alerter ; OQ-11 — télémétrie anonyme retenue ou non. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-27, pas de nouvelle pile de supervision ; `/readyz`, `/metrics` et le healthcheck de `syncsave-backup` suffisent au MVP. OQ-11, rapports anonymes désactivés par défaut, envoyés seulement après un accord explicite.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Story alignée sur l'arch-spine v1.2.0 : MinIO remplacé par le volume `syncsave-blobs` (E02-REQ-57 et E02-REQ-58, mêmes identifiants), deux projets GlitchTip (E02-REQ-61), E02-REQ-65 ajoutée ; le contrôle « MinIO injoignable » devient « aucun conteneur MinIO » et le contrôle des montages du volume.
- Contrôle en plus (risque élevé) : mesurer la charge de la pile au p95 pendant une semaine (CM-3, AD-19).
- Decision: 2026-12-07 — Suite de la revue de la story 2.1 : après une restauration du Service à un point plus ancien, un Appareil doit renvoyer les Versions que le Service a perdues. Prévoir la détection (Tête locale inconnue du Service) et le renvoi, et les vérifier dans l'essai de restauration.
- Decision: 2026-12-12 (utilisateur) — OQ-5 et OQ-6 tranchées : le dépôt restic de E02-REQ-59 est dans le Google Drive de l'utilisateur, par le dorsal rclone de restic (`RESTIC_REPOSITORY=rclone:gdrive:syncsave-backup`), chiffré par restic avant de quitter roketlab. L'image de `syncsave-backup` embarque restic et rclone ; la configuration rclone (jeton OAuth obtenu une fois par `rclone authorize "drive"` sur le PC de l'utilisateur) et le mot de passe restic sont des secrets Docker, jamais dans Git. Remplace l'hypothèse « la copie va sur un autre volume de roketlab ». Le domaine est `syncsave.roketlab.duckdns.org` (story 1.3).
