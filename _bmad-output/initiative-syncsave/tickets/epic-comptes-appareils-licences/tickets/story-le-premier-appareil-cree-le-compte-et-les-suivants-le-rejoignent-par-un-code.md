---
id: 1
type: story
title: "Le premier appareil crée le compte et les suivants le rejoignent par un code"
parent: epic-comptes-appareils-licences
covers: [E07-REQ-01, E07-REQ-02, E07-REQ-03, E07-REQ-04, E07-REQ-05, E07-REQ-06, E07-REQ-07, E07-REQ-08, E07-REQ-09, E07-REQ-10, E07-REQ-11, E07-REQ-12, E07-REQ-13, E07-REQ-14, E07-REQ-15, E07-REQ-16, E07-REQ-17, E07-REQ-18, E07-REQ-19, E07-REQ-80]
okrs: [OKR-5]
invariants: [INV-16, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
after: ["2.3"]
refined: true
hitl: false
risk: high
---

# Le premier appareil crée le compte et les suivants le rejoignent par un code

## Description

Le premier Appareil crée le compte, en essai, sans rien saisir ; chaque Appareil suivant affiche un Code d'appairage que le joueur saisit sur un Appareil relié, puis le joueur liste, renomme et retire ses Appareils sans perdre de sauvegarde (AD-14, UJ-1, UJ-8). Cette story ouvre la voie des joueurs et remplace pour eux l'enrôlement provisoire de E02 (E02-REQ-18) ; les écrans viennent avec E04 à E06, qui consomment l'API locale et les routes `/v1` ajoutées ici. Personne n'intervient.

## Requirements

- **E07-REQ-01 — Compte sans saisie :** WHEN un Appareil sans compte demande la création d'un compte, le Service doit créer un Joueur en essai, sans aucune saisie.
- **E07-REQ-02 — Premier jeton :** WHEN le Service crée un Joueur, il doit émettre un jeton d'Appareil pour l'Appareil créateur.
- **E07-REQ-03 — Début de l'essai :** WHEN le Service crée un Joueur, il doit dater le début de l'essai de 14 jours avec sa propre horloge.
- **E07-REQ-04 — Code affiché :** WHEN un Appareil sans compte demande à rejoindre un compte, le Démon doit afficher un Code d'appairage de 8 caractères, en deux groupes de 4.
- **E07-REQ-05 — Alphabet du code :** Le Service doit tirer chaque Code d'appairage au hasard dans un alphabet sans 0, O, 1, I ni L.
- **E07-REQ-06 — Approbation :** WHEN un Appareil relié saisit un Code d'appairage valide, le Service doit relier l'Appareil qui l'affiche au compte de l'Appareil relié.
- **E07-REQ-07 — Jeton remis une fois :** WHEN un Code d'appairage est approuvé, le Service doit remettre une seule fois un jeton d'Appareil neuf à l'Appareil qui l'affichait.
- **E07-REQ-08 — Usage unique :** IF un Code d'appairage a déjà servi, THEN le Service doit refuser sa nouvelle saisie.
- **E07-REQ-09 — Code expiré :** IF un Code d'appairage a été émis il y a plus de 10 minutes, THEN le Service doit le refuser.
- **E07-REQ-10 — Nouveau code :** WHEN le Code d'appairage affiché expire, le Démon doit en demander puis en afficher un nouveau.
- **E07-REQ-11 — Saisies de code limitées :** IF une adresse IP dépasse 10 saisies de code fausses en une heure, THEN le Service doit refuser ses saisies pendant une heure.
- **E07-REQ-12 — Créations limitées :** IF une adresse IP dépasse 5 créations de compte en une heure, THEN le Service doit refuser ses créations suivantes pendant une heure.
- **E07-REQ-13 — Empreintes seules :** Le Service doit garder seulement l'empreinte de chaque jeton d'Appareil et de chaque Code d'appairage.
- **E07-REQ-14 — Ni mot de passe ni e-mail :** Le Service ne doit demander ni mot de passe ni adresse e-mail pour créer un compte, appairer un Appareil ou s'y connecter.
- **E07-REQ-15 — Liste des Appareils :** WHEN un Appareil relié demande la liste des Appareils, le Service doit rendre le nom, le type, la dernière activité et l'état de chacun.
- **E07-REQ-16 — Renommer :** WHEN le joueur renomme un Appareil, le Service doit présenter ce nom comme origine de ses Versions.
- **E07-REQ-17 — Retirer :** WHEN le joueur retire un Appareil, le Service doit révoquer le jeton de cet Appareil.
- **E07-REQ-18 — Retrait sans perte :** WHEN le Service retire un Appareil, il doit garder toutes les Sauvegardes et toutes les Versions de cet Appareil.
- **E07-REQ-19 — Commandes du compte :** Le Démon doit offrir par son API locale et une sous-commande la création du compte, l'appairage et la gestion des Appareils.
- **E07-REQ-80 (OKR-5) — Durée d'appairage :** WHEN un appairage aboutit, le Démon doit enregistrer en horloge monotone la durée entre l'affichage du code et la réception du jeton.

Critères propres à la story :

- Le Service doit répondre à chaque refus de création, d'appairage ou de gestion d'Appareil au format RFC 9457, avec un `code` stable en `snake_case` (AD-23).
- La dernière activité d'un Appareil doit être une heure du Service, jamais une heure de l'Appareil (INV-16).
- Les routes ajoutées doivent figurer dans `contracts/openapi/syncsave-v1.yaml`, et les opérations du Démon dans `contracts/localapi/localapi-v1.yaml`.
- Le Démon ne doit jamais écrire un jeton ni un Code d'appairage dans ses journaux.

## Invariants & Boundaries

- Binding invariants : `INV-16` (aucune horloge d'appareil), `INV-20` (aucun mot de passe SyncSave).
- Must not change : la synchro de E02 (validation conditionnelle, Conflits, historique) reste identique pour un Appareil appairé ; le filtre de chaque requête sur le Joueur du jeton (E02-REQ-17) couvre les nouvelles routes ; `syncsave-server admin enroll` et `syncsave enroll` continuent de marcher pour le fondateur et les tests.
- Hors de cette story : licence, droit d'envoi et plafond de trois Appareils (7.2) ; espace compte web et saisie du code sur le web (7.3) ; écrans (E04 à E06).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E07-REQ-01 à E07-REQ-03 | `syncsave account start --server <URL>` sur un Démon sans compte | un Joueur en essai, un Appareil, un jeton gardé par le Démon ; début de l'essai à l'heure du Service ; aucune question posée | test d'intégration contre le Postgres embarqué |
| E07-REQ-04, E07-REQ-05 | `syncsave account join --server <URL>` sur un second Démon | code au format `XXXX-XXXX`, aucun caractère parmi 0, O, 1, I, L sur 1 000 tirages | test unitaire et test d'intégration |
| E07-REQ-06, E07-REQ-07 | `syncsave pair <code>` sur le premier Démon | le second Démon reçoit son jeton une fois, puis `syncsave saves` y montre les Sauvegardes du compte | test de bout en bout à deux Démons simulés |
| E07-REQ-08 | même code saisi une seconde fois | refus, code d'erreur stable | test négatif API |
| E07-REQ-09, E07-REQ-10 | code saisi 10 min 1 s après l'émission (horloge du Service simulée) | refus ; le Démon qui attend affiche un nouveau code | test d'intégration |
| E07-REQ-11, E07-REQ-12 | 11 codes faux, puis 6 créations, depuis une même adresse IP en une heure | 11e saisie et 6e création refusées, puis acceptées après une heure | test d'intégration, horloge simulée |
| E07-REQ-13 | lecture des tables après un appairage | aucun jeton ni code en clair, seulement des empreintes SHA-256 | test d'intégration |
| E07-REQ-14 | revue des routes et des requêtes | aucun champ mot de passe ni e-mail dans les routes du compte | test de contrat sur `syncsave-v1.yaml` |
| E07-REQ-15, E07-REQ-16 | `syncsave devices`, puis `syncsave devices rename <id> "Portable"` | nom, type, dernière activité, état ; `syncsave conflicts` montre « Portable » comme origine | test d'intégration |
| E07-REQ-17, E07-REQ-18 | `syncsave devices remove <id>` puis requête avec le jeton retiré | requête refusée (E02-REQ-16) ; Sauvegardes et Versions de l'Appareil toujours listées | test d'intégration |
| E07-REQ-19 | appel des mêmes opérations par l'API locale | mêmes résultats que la sous-commande | test de l'API locale |
| E07-REQ-80 (OKR-5) | appairage approuvé 40 s après l'affichage du code, horloge monotone simulée | durée de 40 000 ms enregistrée ; aucun envoi sans accord du joueur (INV-19) | test unitaire du Démon |

Verify: Dans GitHub Actions, deux Démons simulés face à un seul Service : le premier lance `syncsave account start`, le second `syncsave account join`, le premier saisit le code avec `syncsave pair`, puis une sauvegarde modifiée sur le premier est récupérée par `syncsave prepare` sur le second.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-comptes-appareils-licences/epic-comptes-appareils-licences.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-14, AD-16, AD-23 ; Conventions de cohérence)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-de-composants
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-04--second-pc--rapprochement-et-reprise
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-05--appairer-une-console-et-reprendre-dans-le-train
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Périmètre (Connexion et récupération du compte) ; Parcours UJ-1, UJ-8
- contract — contracts/openapi/syncsave-v1.yaml ; contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-26 : la clé de licence du marchand suffit-elle pour retrouver un compte, ou faut-il un code par e-mail ? » résolue : la clé de licence et le code d'appairage suffisent, aucun mot de passe ni e-mail au MVP.
- Assumption: Flux du type RFC 8628 : l'Appareil qui rejoint obtient le code et un identifiant secret d'attente, puis interroge le Service jusqu'à l'approbation. `[HYPOTHÈSE]`
- Assumption: Le nom par défaut d'un Appareil est le nom d'hôte, modifiable ; il sert dans les cartes de conflit (ECR-21). `[HYPOTHÈSE]`
- Assumption: Seuils anti-abus de 10 saisies fausses et de 5 créations par heure et par adresse IP, réutilisant la limite par adresse IP de la page (E01). `[HYPOTHÈSE]`
- Assumption: Les tests à deux Démons tournent dans GitHub Actions ; Defender bloque les binaires compilés sur le PC du fondateur.
- Contrôle en plus (risque élevé) : un Code d'appairage approuvé pendant que l'Appareil qui l'affiche a abandonné l'attente ne doit créer aucun Appareil fantôme actif ; le jeton non remis expire avec le code.
