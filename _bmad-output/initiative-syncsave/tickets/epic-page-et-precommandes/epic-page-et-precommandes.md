---
type: epic
title: "Page de présentation et précommandes"
parent: initiative-syncsave
covers: [E01, CAP-1, CAP-3, CAP-8]
okrs: [OKR-1, OKR-2]
invariants: [INV-1, INV-2, INV-10, INV-12, INV-13]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: []
refined: true
risk: high
---

# Page de présentation et précommandes

## Description

Une page en anglais, français et espagnol, avec liste d'attente, court sondage, deux formules au même prix pour tous et précommandes à 9 € (OQ-1, UXQ-3) `[DÉCISION DÉLÉGUÉE 2026-12-07]`, servie par le Service SyncSave qui naît ici sur roketlab avec sa base Postgres ([PRD, E01](../../prd-syncsave/prd-syncsave.md#e01-page-de-présentation-et-précommandes) ; AD-18). Premier epic de la porte de validation : il mesure la demande avant tout développement du MVP et pose le squelette du Service que E02 complète.

## Outcome

Le fondateur lit à J+28 combien de visiteurs, venus d'au moins deux communautés, se sont inscrits (300 visés, OKR-1) ou ont précommandé (50 visés, OKR-2).

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-1 | inscrits sur la liste d'attente, venus d'au moins deux communautés | 0 | 300 en 4 semaines | 600 | 1 500 | compteur de la liste d'attente ; lu à J+28 | S1, S4, S3 |
| OKR-2 | précommandes payées, licence seule ou licence avec un an d'hébergement, au même prix pour tous (UXQ-3) | 0 | 50 | 100 | 250 | tableau de bord du fournisseur ; compteur du Service ; lu à J+28 | S2 |

Paliers Bon et Excellent retenus tels que proposés par le PRD `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-10]`.

## Invariants

- **INV-1 — Sauvegardes seulement :** SyncSave doit transférer uniquement des sauvegardes en jeu ; la page le promet (bloc « Ce que nous ne synchronisons jamais »).
- **INV-2 — Aucun contenu protégé :** SI un fichier est une ROM, un BIOS, une clé ou un firmware, ALORS SyncSave doit l'exclure de toute synchro ; la page le promet.
- **INV-10 — Auto-hébergé :** Le Service SyncSave doit tourner en conteneurs Docker sur roketlab, sans cloud tiers.
- **INV-12 — Ressources bornées :** Chaque conteneur de la pile SyncSave doit déclarer une limite de processeur et une limite de mémoire.
- **INV-13 — Trois langues :** Chaque texte présenté au visiteur doit exister en anglais, en français et en espagnol.

## Requirements

- **E01-REQ-01 — Trois adresses :** Le Service doit servir la page de présentation sous `/en`, `/fr` et `/es`.
- **E01-REQ-02 — Récit :** La page doit présenter les neuf sections de la page de présentation d'EXPERIENCE.md, dans leur ordre.
- **E01-REQ-03 — Titre tiré au hasard :** WHEN un visiteur arrive pour la première fois, le Service doit lui attribuer au hasard un des deux titres testés.
- **E01-REQ-04 — Titre stable :** WHEN un visiteur revient, la page doit lui montrer le titre de sa première visite.
- **E01-REQ-05 — Communauté d'origine :** WHEN un visiteur arrive par un lien portant un paramètre de communauté, le Service doit garder cette communauté pour son inscription.
- **E01-REQ-06 — Inscription :** WHEN un visiteur envoie une adresse e-mail valide avec le consentement coché, le Service doit l'inscrire sur la liste d'attente.
- **E01-REQ-07 — Consentement absent :** IF le consentement n'est pas coché, THEN le Service doit refuser l'inscription.
- **E01-REQ-08 — Adresse invalide :** IF l'adresse e-mail est invalide, THEN la page doit afficher l'erreur d'adresse dans la langue de la page.
- **E01-REQ-09 — Doublon :** IF l'adresse est déjà inscrite, THEN le Service doit garder une seule inscription pour cette adresse.
- **E01-REQ-10 — Contexte d'inscription :** WHEN le Service inscrit un visiteur, il doit enregistrer la langue, la variante de titre et la communauté d'origine.
- **E01-REQ-11 — Sondage proposé :** WHEN l'inscription réussit, la page doit proposer le sondage facultatif de trois questions, avec un bouton « Passer » visible.
- **E01-REQ-12 — Réponses gardées :** WHEN un inscrit envoie le sondage, le Service doit enregistrer ses réponses avec son inscription.
- **E01-REQ-13 — Confirmation :** WHEN l'inscription réussit, la page doit afficher l'écran de confirmation avec un lien de partage.
- **E01-REQ-14 — Aucun e-mail :** Le Service ne doit envoyer aucun e-mail aux inscrits au MVP.
- **E01-REQ-15 — Jamais synchronisé :** La page doit afficher le bloc « Ce que nous ne synchronisons jamais » hors de la FAQ.
- **E01-REQ-16 — Aucune marque Nintendo :** La page ne doit montrer aucun nom, logo, police ni couleur de marque Nintendo.
- **E01-REQ-17 — Aucun tiers à cookies :** La page ne doit charger aucune ressource tierce qui exigerait un bandeau de cookies.
- **E01-REQ-18 — Prix configurés :** WHEN le fondateur change les prix configurés, la page doit afficher les nouveaux prix sans nouvelle version du binaire.
- **E01-REQ-19 — Paiement en surcouche :** WHEN un visiteur choisit « Précommander », la page doit ouvrir le paiement du marchand de référence en surcouche. `[DÉCISION DÉLÉGUÉE 2026-12-07, porte 1 : Paddle en principal, Polar en secours ; remplace « du fournisseur retenu »]`
- **E01-REQ-20 — Aucun moyen de paiement chez nous :** Le Service ne doit recevoir ni stocker aucun numéro de carte ni autre moyen de paiement.
- **E01-REQ-21 — Précommande payée :** WHEN le fournisseur confirme un paiement, le Service doit enregistrer une précommande payée avec la formule et le prix vus par l'acheteur. `[DÉCISION DÉLÉGUÉE 2026-12-07, UXQ-3 : remplace « avec le prix testé vu par l'acheteur » ; plus de prix tiré au hasard]`
- **E01-REQ-22 — Webhook invalide :** IF la signature d'un webhook du fournisseur est invalide, THEN le Service doit rejeter l'événement.
- **E01-REQ-23 — Remboursement :** WHEN le fournisseur notifie un remboursement, le Service doit passer la précommande à l'état « remboursée ».
- **E01-REQ-24 — Paiement refusé :** IF le fournisseur refuse le paiement, THEN la page doit revenir à l'écran de précommande avec le message du fournisseur.
- **E01-REQ-25 (OKR-1) — Compteurs d'inscrits :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les inscrits par communauté, famille d'appareils et variante de titre.
- **E01-REQ-26 (OKR-2) — Compteur de précommandes :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les précommandes payées par formule. `[DÉCISION DÉLÉGUÉE 2026-12-07, UXQ-3 : remplace « par prix testé »]`
- **E01-REQ-27 — Administration privée :** Le Service doit offrir l'administration seulement par sa ligne de commande, sans route publique.
- **E01-REQ-28 — Pile sur roketlab :** La pile Docker `syncsave` doit faire tourner le Service et Postgres sur roketlab.
- **E01-REQ-29 — Exposition :** Le Service doit être joignable en HTTPS seulement par Traefik, derrière le middleware CrowdSec.
- **E01-REQ-30 — Postgres interne :** Postgres doit écouter seulement sur le réseau interne `syncsave-internal`.
- **E01-REQ-31 — Langues complètes :** IF une clé de message manque dans une des trois langues, THEN l'intégration continue doit échouer.
- **E01-REQ-32 — Pied de page :** Le pied de page doit offrir le choix de langue, les mentions légales, la confidentialité et le contact.

Exigences ajoutées le 2026-12-07 pour reporter les [décisions déléguées](../../decisions-deleguees-2026-12-07.md) `[DÉCISION DÉLÉGUÉE 2026-12-07]` (PRD v1.7.0, E01 ; UX v1.2.0, page, ECR-02 à ECR-05) :

- **E01-REQ-33 — Compatibilité nommée :** La section Appareils doit citer RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages » (UXQ-2).
- **E01-REQ-34 — Aucun émulateur Switch :** La page, la FAQ et le sondage ne doivent nommer aucun émulateur Switch (UXQ-2).
- **E01-REQ-35 — Firmwares nommés :** La section Appareils doit nommer muOS, puis KNULLI, pour les consoles portables Linux à firmware alternatif (OQ-12).
- **E01-REQ-36 — Émulateurs du sondage :** Le sondage doit proposer comme émulateurs RetroArch, Dolphin, PCSX2, PPSSPP et « D'autres émulateurs ou portages » (ECR-03).
- **E01-REQ-37 — Deux formules :** La section Prix doit afficher deux formules : la licence seule, et la licence avec un an d'hébergement (UXQ-3).
- **E01-REQ-38 — Prix de la licence :** La formule Licence doit afficher 9 € en précommande et 12 € au lancement (OQ-1).
- **E01-REQ-39 — Prix avec hébergement :** La formule avec hébergement doit afficher 21 € en précommande, 24 € au lancement, puis 12 € par an (OQ-1).
- **E01-REQ-40 — Même prix pour tous :** Le Service doit afficher les mêmes prix à chaque visiteur, quelles que soient sa variante de titre et sa communauté (UXQ-3).
- **E01-REQ-41 — Essai et remboursement :** La section Prix doit annoncer l'essai gratuit de 14 jours et la précommande remboursable jusqu'à la livraison (OQ-1).
- **E01-REQ-42 — Formules de même poids :** La section Prix doit présenter les deux formules avec le même poids visuel, sans badge « recommandée ». `[HYPOTHÈSE de l'UX v1.2.0]`
- **E01-REQ-43 — Part hébergement :** La formule avec hébergement doit dire que sa part hébergement est remboursée si l'option hébergée n'ouvre pas. `[HYPOTHÈSE de l'UX v1.2.0]`
- **E01-REQ-44 — Stockage au lancement :** La page doit présenter Nextcloud et WebDAV comme les seuls stockages du joueur au lancement (OQ-9).
- **E01-REQ-45 — Stockage plus tard :** La page doit présenter Google Drive et Dropbox comme stockages à venir, « plus tard » (OQ-9).
- **E01-REQ-46 — Promesse du stockage :** La FAQ doit dire que, avec le stockage du joueur, la synchro passe par le Service et l'export marche toujours (OQ-25).
- **E01-REQ-47 — Case décochée :** La page doit afficher la case de consentement décochée (OQ-26).
- **E01-REQ-48 — Texte de consentement :** Le texte de la case de consentement doit nommer l'usage de l'adresse, avec un lien vers la page Confidentialité.
- **E01-REQ-49 — Preuve du consentement :** WHEN le Service inscrit un visiteur, il doit enregistrer la date du consentement, posée par le Service, et la version du texte accepté.
- **E01-REQ-50 — Doublon discret :** IF l'adresse est déjà inscrite, THEN la page doit afficher la même réponse qu'à une nouvelle inscription.
- **E01-REQ-51 — Champ piège :** La page doit porter un champ piège masqué à l'écran, aux lecteurs d'écran et à l'ordre de tabulation.
- **E01-REQ-52 — Piège rempli, rien gardé :** IF le champ piège est rempli, THEN le Service ne doit enregistrer aucune inscription.
- **E01-REQ-53 — Piège rempli, réponse habituelle :** IF le champ piège est rempli, THEN la page doit afficher la même réponse qu'à une inscription réussie.
- **E01-REQ-54 — Limite par adresse IP :** IF une adresse IP dépasse la limite d'inscriptions du Service, THEN le Service doit refuser l'inscription.
- **E01-REQ-55 — Message de limite :** IF le Service refuse une inscription pour la limite par adresse IP, THEN la page doit afficher le message de limite dans sa langue.
- **E01-REQ-56 — Aucun CAPTCHA :** La page ne doit charger aucun CAPTCHA tiers.
- **E01-REQ-57 — Confirmation sans e-mail :** WHEN l'inscription réussit, la confirmation doit dire qu'aucun e-mail de confirmation n'est à attendre (ECR-05).
- **E01-REQ-58 — Confidentialité :** La page Confidentialité doit donner chaque rubrique de la section Confidentialité d'EXPERIENCE.md, dont la base légale, la durée et la suppression sur demande (OQ-15).
- **E01-REQ-59 — Mentions légales :** WHILE l'identité de l'éditeur, son contact ou l'hébergeur manque, la page Mentions légales doit afficher à sa place un emplacement marqué « à fournir » (OQ-31).
- **E01-REQ-60 — Typographie :** Les pages du site doivent utiliser seulement les tailles de texte de la section Site de DESIGN.md.
- **E01-REQ-61 — Champs à 16 px :** Les champs de saisie de la page doivent afficher leur texte à 16 px au moins.
- **E01-REQ-62 — Vouvoiement :** Chaque texte français présenté au visiteur doit vouvoyer le visiteur (UXQ-1).
- **E01-REQ-63 — Tutoiement :** Chaque texte espagnol présenté au visiteur doit tutoyer le visiteur, sans « vosotros » (UXQ-1).
- **E01-REQ-64 — Choix de la formule :** WHEN un visiteur choisit « Précommander », la page doit lui faire choisir une des deux formules avant le paiement (ECR-04).
- **E01-REQ-65 — Résumé de précommande :** Avant le paiement, la page doit afficher la formule, son prix, la livraison prévue et le remboursement possible jusqu'à la livraison (ECR-04).
- **E01-REQ-66 — Le voyage :** WHEN un visiteur choisit un des trois appareils du haut de page, la page doit y montrer la même partie, à la même heure de jeu.
- **E01-REQ-67 — Geste sans script :** Le choix de l'appareil doit marcher sans JavaScript, au toucher, à la souris et au clavier.
- **E01-REQ-68 — Images et polices du Service :** Les pages du site doivent charger leurs images et leurs polices depuis le Service seulement.
- **E01-REQ-69 — Dessins d'une même version :** WHEN une nouvelle version du site change une image ou une police, son adresse doit changer.
- **E01-REQ-70 — Mouvement :** WHERE le système du visiteur demande moins de mouvement, la page ne doit rien animer.
- **E01-REQ-71 — Contraste :** Chaque texte du site doit garder un contraste d'au moins 4,5:1 avec son fond.

## Story Coverage Matrix

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **S1** | Un visiteur lit la page dans sa langue et rejoint la liste d'attente (crée le monorepo, le Service, Postgres et la pile Compose) | E01-REQ-01 à E01-REQ-17, E01-REQ-31, E01-REQ-32 | INV-1, INV-2, INV-10, INV-12, INV-13 | OKR-1 |
| **S4** | La page reflète les décisions du 2026-12-07 : compatibilité sans émulateur Switch, deux formules affichées, stockage, inscription protégée et prouvée, confidentialité, typographie, registre (construite avant S3 et S2) | E01-REQ-33 à E01-REQ-63 | INV-1, INV-2, INV-13 | OKR-1 |
| **S3** | La page tourne sur roketlab et le fondateur lit les compteurs d'inscrits (construite avant S2) | E01-REQ-25, E01-REQ-27 à E01-REQ-30 | INV-10, INV-12 | OKR-1 |
| **S2** | Un visiteur précommande une des deux formules sur le domaine réel, et le fondateur lit le compteur de précommandes | E01-REQ-18 à E01-REQ-24, E01-REQ-26, E01-REQ-64, E01-REQ-65 | INV-13 | OKR-2 |
| **S5** | Le site devient « le voyage » : un monde en pixel art, du soir au matin, sur toutes les pages | E01-REQ-60, E01-REQ-66 à E01-REQ-71 | INV-1, INV-2, INV-5, INV-13 | OKR-1 |

## Done when

- Sur roketlab, en HTTPS, un visiteur s'inscrit en EN, FR ou ES et voit la confirmation ; un autre précommande une des deux formules dans la surcouche du marchand (INV-13).
- Le fondateur lit à J+28, par la ligne de commande, les inscrits par communauté (OKR-1) et les précommandes payées par formule (OKR-2).
- La page publique ne nomme aucun émulateur Switch, montre les deux formules au même prix pour tous, et refuse en silence les inscriptions scriptées (champ piège, limite par adresse IP) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- Avant l'ouverture publique, les mentions légales portent l'identité de l'éditeur fournie par l'utilisateur (OQ-31) et le texte de confidentialité a été relu (OQ-15).
- Chaque conteneur de la pile déclare ses limites et la somme des limites de processeur reste sous 1 cœur (INV-12, CM-3).
- L'intégration continue échoue si une clé de message manque dans une langue (INV-13).

## Boundaries

- Non-goal : compte joueur, licence, essai et espace compte web (E07) ; seule la précommande payée naît ici.
- Non-goal : API de synchro et stockage des versions (E02) ; E01 crée seulement le Service, Postgres et la liste d'attente (AD-18). MinIO n'est plus utilisé `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29]`.
- Non-goal : tout envoi d'e-mail par SyncSave au MVP, double confirmation de l'inscription comprise ; l'annonce du lancement demandera un relais d'e-mail, choisi au lancement `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-26]`.
- Non-goal : prix tiré au hasard (seul le titre du héros est testé), offre « à vie », CAPTCHA tiers `[DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-3, OQ-1]`.
- Touch point : fournisseur de paiement — surcouche de paiement et webhooks, Paddle en principal, Polar en secours `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; owner : utilisateur, qui ouvre les comptes à son nom (porte 1).
- Touch point : Traefik et CrowdSec sur roketlab — exposition HTTPS ; owner : utilisateur.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E01 (et notes « Saved for this epic »)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#page-de-présentation-e01
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-01 à ECR-05)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-01--découvrir-sinscrire-précommander
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15, AD-18, AD-19, AD-22, AD-23 ; Socle structurel et exploitation ; Monorepo)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#confidentialité-et-mentions-légales
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Produit et vente, Données et page de présentation

## Notes

- Decision: 2026-12-07 — Pas de `prd-epic` pour E01 : le PRD, l'UX (page, ECR-01 à ECR-05, PARC-01) et l'architecture fixent le fonctionnement ; les questions restantes sont des valeurs réservées à l'utilisateur (prix, nom, domaine, fournisseur), portées par les stories `hitl`. Recommandation non bloquante : Sally (`bmad-agent-ux-designer`, run `website-design` ou `ux-epic`) dans un chat neuf pour les maquettes de la page.
- Decision: 2026-12-07 — Trois stories : la liste d'attente (avec le squelette du Service), la précommande, puis la mise en ligne sur roketlab avec la lecture des compteurs. Le sondage reste dans le parcours d'inscription ; le déploiement est plié dans la story des compteurs, que le fondateur lit en production.
- Source conflict: L'UX (ECR-02) prévoit une double confirmation de l'inscription par e-mail [HYPOTHÈSE de Sally] ; le PRD v1.6 dit que SyncSave n'envoie aucun e-mail au MVP (OQ-26). Le PRD l'emporte : inscription simple avec case de consentement (E01-REQ-14) [HYPOTHÈSE]. → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : l'UX v1.2.0 abandonne la double confirmation d'ECR-02 ; elle la remplace par le consentement explicite et sa preuve, un champ piège et une limite par adresse IP (E01-REQ-47 à E01-REQ-56, story 4).
- Decision: 2026-12-07 — Le PRD v1.6 l'emporte sur ECR-02 (règle de l'utilisateur, voir l'initiative) : aucun e-mail de confirmation au MVP ; à revoir si OQ-26 retient un relais d'e-mail.
- Decision: 2026-12-07 — Ordre des stories 1, 3, 2 : la précommande (2) se construit sur le domaine réel, pour recevoir les webhooks du fournisseur en HTTPS, et porte le compteur de précommandes (E01-REQ-26) ; la story 3 ne dépend donc plus d'une précommande.
- Open question: OQ-1 prix et formules ; UXQ-3 test de prix (un prix tiré au hasard par visiteur, ou deux ou trois formules affichées ensemble). (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : licence à 12 € au lancement, précommande à 9 € remboursable jusqu'à la livraison, option hébergée à 12 € par an, essai de 14 jours, pas d'offre « à vie » ; le même prix pour tous, sans prix tiré au hasard ; deux formules, la licence seule et la licence avec un an d'hébergement (E01-REQ-37 à E01-REQ-43, story 4 ; E01-REQ-64, E01-REQ-65, story 2).
- Open question: OQ-2 nom définitif, OQ-4 domaine ou sous-domaine, porte 1 (deux accords de paiement, recherche de marques). (utilisateur) → Résolu en partie le 2026-12-07 [DÉCISION DÉLÉGUÉE] : « SyncSave » reste le nom de travail jusqu'à la recherche de marques, écrit seulement dans le catalogue de messages ; marchands Paddle en principal, Polar en secours. Restent à l'utilisateur : OQ-4 (story 3), l'ouverture des comptes Paddle et Polar et la recherche de marques (story 2).
- Open question: OQ-15 protection des données des inscrits : contenu de la page de confidentialité et durée de conservation des e-mails. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : base légale le consentement, aucun tiers, données sur roketlab, inscription gardée au plus 12 mois après le lancement puis supprimée, suppression sur simple demande au contact (E01-REQ-58, story 4). Ce n'est pas un avis juridique : relecture avant l'ouverture publique.
- Open question: UXQ-1 registre (vouvoiement en français, tutoiement en espagnol neutre) ; UXQ-2 émulateurs Switch nommés dans la FAQ de compatibilité. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : vouvoiement en français, tutoiement en espagnol neutre (E01-REQ-62, E01-REQ-63) ; aucun émulateur Switch nommé sur la page, ni dans la FAQ, ni dans le sondage (E01-REQ-33, E01-REQ-34, E01-REQ-36).
- Open question: OQ-25 : la page décrit-elle le mode stockage du joueur comme « vos sauvegardes restent chez vous » ? (utilisateur, avant que la page décrive ce mode) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : dépendance à roketlab acceptée ; la promesse devient « vos sauvegardes restent chez vous, et l'export marche toujours », en disant que la synchro passe par le Service (E01-REQ-46).
- Assumption: Les compteurs d'OKR-1 et d'OKR-2 se lisent par la ligne de commande du binaire (`docker exec`), sans tableau de bord web (AD-19).
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE 2026-12-07] — Epic aligné sur le registre des décisions déléguées, le PRD v1.7.0, l'arch-spine v1.2.0 et l'UX v1.2.0 : E01-REQ-19, E01-REQ-21 et E01-REQ-26 gardent leur identifiant avec un texte nouveau ; E01-REQ-33 à E01-REQ-65 ajoutées ; aucun identifiant renuméroté.
- Decision: 2026-12-07 — Nouvelle story 4, « La page reflète les décisions du 2026-12-07 » (E01-REQ-33 à E01-REQ-63), après la story 1 ; ordre de construction 1, 4, 3, 2. Elle se construit sans l'utilisateur, alors que 3 attend le domaine et 2 la porte 1.
- Decision: 2026-12-07 — La story 2 attend la story 4 : elle ajoute le bouton « Précommander » et la configuration des prix (E01-REQ-18) sur la section Prix et les textes que la story 4 écrit.
- Decision: 2026-12-07 — La story 3 attend la story 4 : en production, la limite par adresse IP (E01-REQ-54) doit compter l'adresse du visiteur transmise par Traefik, que la story 3 configure ; les compteurs de la story 3 lisent la table d'inscriptions que la story 4 étend (preuve du consentement).
- Decision: 2026-12-07 — Les stories 4 (E01) et 2.1 (E02, construite en parallèle) partagent le binaire du Service et ses migrations numérotées, sans dépendance entre elles, comme la décision déjà prise pour 1.2, 1.3 et 2.1 à 2.3 (epic E02) : la seconde fusionnée prend le numéro de migration libre suivant.
- Decision: 2026-12-22 — Nouvelle story 5, « Le site devient « le voyage » » : l'utilisateur a refusé l'aspect de la page (« Ta page est nul »), choisi la première de deux directions, puis demandé des dessins qui ne fassent pas « un peu ia » ; il a validé la version en pixel art (« Oui »). E01-REQ-60 suit maintenant la section Site de DESIGN.md ; E01-REQ-66 à E01-REQ-71 ajoutées. Le contenu de la page ne change pas, sauf les textes du geste, le libellé du champ e-mail et la ponctuation de la liste « jamais ».
- Open question: OQ-31 — identité de l'éditeur pour les mentions légales (nom ou raison sociale, contact, coordonnées de l'hébergeur) ; pas d'ouverture publique sans elle. La story 4 pose les emplacements marqués (E01-REQ-59). (utilisateur)
- Open question: Relecture du texte de confidentialité avant l'ouverture publique : il suit OQ-15, mais ce n'est pas un avis juridique. (utilisateur)
