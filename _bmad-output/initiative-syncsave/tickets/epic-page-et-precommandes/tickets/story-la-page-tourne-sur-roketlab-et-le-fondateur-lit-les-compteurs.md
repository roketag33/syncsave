---
id: 3
type: story
title: "La page tourne sur roketlab et le fondateur lit les compteurs"
parent: epic-page-et-precommandes
covers: [E01-REQ-25, E01-REQ-27, E01-REQ-28, E01-REQ-29, E01-REQ-30]
okrs: [OKR-1]
invariants: [INV-10, INV-12]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
after: [1, 4]
refined: true
hitl: true
risk: high
---

# La page tourne sur roketlab et le fondateur lit les compteurs

## Description

La pile `syncsave` (Service et Postgres) tourne sur roketlab comme stack Portainer, derrière Traefik et CrowdSec, avec ses limites ; le fondateur lit par la ligne de commande les compteurs d'OKR-1 qu'il relèvera à J+28 ; la story 2 y ajoute ensuite le compteur de précommandes. Une personne intervient : le fondateur fournit le domaine (OQ-4), crée l'entrée DNS et déploie la stack dans Portainer sur roketlab.

## Requirements

- **E01-REQ-25 (OKR-1) — Compteurs d'inscrits :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les inscrits par communauté, famille d'appareils et variante de titre.
- **E01-REQ-27 — Administration privée :** Le Service doit offrir l'administration seulement par sa ligne de commande, sans route publique.
- **E01-REQ-28 — Pile sur roketlab :** La pile Docker `syncsave` doit faire tourner le Service et Postgres sur roketlab.
- **E01-REQ-29 — Exposition :** Le Service doit être joignable en HTTPS seulement par Traefik, derrière le middleware CrowdSec.
- **E01-REQ-30 — Postgres interne :** Postgres doit écouter seulement sur le réseau interne `syncsave-internal`.

## Invariants & Boundaries

- Binding invariants : `INV-10` (auto-hébergé), `INV-12` (ressources bornées).
- Must not change : la somme des limites de processeur de la pile reste sous 1 cœur, place gardée pour le conteneur de copie `syncsave-backup` de E02 et la réserve de 0,20 cœur (AD-19). MinIO n'est plus utilisé `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29 : remplace « place gardée pour MinIO et la copie de E02 »]`.
- Hors de cette story : le compteur de précommandes (story 2) et l'ouverture publique de la page, décidée par l'utilisateur à la porte 2 une fois la story 2 livrée.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E01-REQ-25 | 3 inscriptions de test (2 communautés, 2 familles d'appareils) | `docker exec … syncsave-server admin counters` affiche les comptes par communauté, famille et variante | commande en production |
| E01-REQ-27 | balayage des routes publiques | aucune route d'administration ; la sonde interne `/healthz`, créée ici pour le healthcheck Compose, injoignable de l'extérieur | test HTTP depuis Internet |
| E01-REQ-28 | stack Portainer `syncsave` | conteneurs `syncsave-server` et `syncsave-postgres` en bonne santé, limites déclarées | inspection Portainer |
| E01-REQ-29 | HTTP et HTTPS sur le domaine | redirection vers HTTPS ; certificat valide ; CrowdSec actif sur la route | test depuis Internet |
| INV-12 | fichier Compose de production | somme des limites de processeur ≤ 0,70 cœur pour `syncsave-server` et `syncsave-postgres`, place gardée pour `syncsave-backup` (0,10) et la réserve (0,20) (AD-19) | contrôle automatisé du fichier |
| E01-REQ-30 | port Postgres depuis l'hôte et depuis Internet | injoignable hors du réseau `syncsave-internal` | test de port |

Verify: sur le domaine retenu, en HTTPS depuis un téléphone, s'inscrire sur `/en?c=essai`, puis lancer la commande des compteurs par `docker exec` et y voir cette inscription sous la communauté `essai`.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-page-et-precommandes/epic-page-et-precommandes.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-18, AD-19 ; Déploiement sur roketlab ; Enveloppe d'exploitation)
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md (Traefik v3, CrowdSec, Portainer, processeur chargé)

## Notes

- Unknown: OQ-4 — quel domaine ou sous-domaine sert la page et l'API ? La story ne démarre pas sans lui. (Toujours ouvert au 2026-12-07 : le registre le laisse à l'utilisateur ; proposition en attendant : `syncsave.<domaine déjà servi par Traefik sur roketlab>`, adresse publique par `SYNCSAVE_PUBLIC_URL`.)
- Open question: OQ-15 — obligations de protection des données pour les e-mails stockés sur roketlab dès E01 (page de confidentialité, durée de conservation). (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : consentement, aucun tiers, données sur roketlab, inscription gardée au plus 12 mois après le lancement, suppression sur simple demande ; la story 4 publie le texte (E01-REQ-58). Relecture avant l'ouverture publique, par l'utilisateur.
- Decision: 2026-12-07 — Cette story attend la story 4 : la limite d'inscriptions par adresse IP (E01-REQ-54) doit compter, en production, l'adresse du visiteur transmise par Traefik ; les compteurs lisent la table d'inscriptions que la story 4 étend.
- Contrôle en plus : en production derrière Traefik, deux inscriptions depuis deux connexions différentes ne partagent pas la même limite par adresse IP (la limite ne voit pas l'adresse de Traefik).
- Assumption: Cette story crée la sonde interne `/healthz` pour le healthcheck Compose ; E02-REQ-62 (story 2.4) ajoute `/readyz` et `/metrics`.
- Assumption: Un seul nom d'hôte sert `/`, `/v1` et `/account` (AD-19) ; les données des inscrits n'ont pas de copie hors machine avant E02 (AD-20, OQ-5).
- Contrôle en plus (risque élevé) : roketlab tourne à 97 % de processeur ; vérifier après déploiement que la pile reste sous ses limites au p95 (CM-3).
- Story 1 laisse /healthz public (AD-21 : réseau interne seulement) et seulement deploy/roketlab/compose.dev.yaml (services postgres et server) ; créer compose.yaml de production avec syncsave-server et syncsave-postgres, compose_test.go vérifie déjà les limites de tout deploy/**/compose*.yaml.
- Revue story 1.4 (F5, reportée) : derrière Traefik, renseigner SYNCSAVE_TRUSTED_PROXIES avec l'adresse ou le réseau Docker du proxy ; sans elle, toutes les inscriptions semblent venir du proxy et la limite par adresse (E01-REQ-54, 20/h par défaut) devient une limite globale. Vérifier aussi ce que Traefik et CrowdSec gardent des adresses IP dans leurs journaux, pour que la page de confidentialité reste exacte.
- Revue de suivi de la story 7.1 (2026-12-09) : le Compose de production (`deploy/roketlab/compose.yaml`) devra poser `SYNCSAVE_TRUSTED_PROXIES` sur le réseau Docker de Traefik. Sans elle, les limites de la liste d'attente et les limites anti-abus de `/v1` (comptes, codes d'appairage, codes faux : E07-REQ-11, E07-REQ-12) deviennent globales, et un seul abus bloque tout nouvel Appareil. `compose_test` devra contrôler que la variable est posée et non vide dans le Compose de production. Le Service journalise désormais un avertissement, une fois par processus et sans adresse, quand un `X-Forwarded-For` arrive d'un pair non déclaré : le chercher dans les journaux après le premier déploiement.
- Decision: 2026-12-12 (utilisateur) — OQ-4 tranchée : le domaine est `syncsave.roketlab.duckdns.org`, servi par le Traefik existant de roketlab (comme `transcriptmax.roketlab.duckdns.org`), certificat Let's Encrypt de Traefik. `SYNCSAVE_PUBLIC_URL=https://syncsave.roketlab.duckdns.org` ; la variable de dépôt `SYNCSAVE_SERVICE_URL` porte la même adresse. La story démarre.
