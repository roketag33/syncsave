---
id: 4
type: story
title: "La page reflète les décisions du 2026-12-07"
parent: epic-page-et-precommandes
covers: [E01-REQ-33, E01-REQ-34, E01-REQ-35, E01-REQ-36, E01-REQ-37, E01-REQ-38, E01-REQ-39, E01-REQ-40, E01-REQ-41, E01-REQ-42, E01-REQ-43, E01-REQ-44, E01-REQ-45, E01-REQ-46, E01-REQ-47, E01-REQ-48, E01-REQ-49, E01-REQ-50, E01-REQ-51, E01-REQ-52, E01-REQ-53, E01-REQ-54, E01-REQ-55, E01-REQ-56, E01-REQ-57, E01-REQ-58, E01-REQ-59, E01-REQ-60, E01-REQ-61, E01-REQ-62, E01-REQ-63]
okrs: [OKR-1]
invariants: [INV-1, INV-2, INV-13]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
after: [1]
refined: true
hitl: false
risk: medium
---

# La page reflète les décisions du 2026-12-07

## Description

Sur la page construite par la story 1, le visiteur lit une compatibilité qui ne nomme aucun émulateur Switch, deux formules au même prix pour tous, un stockage Nextcloud ou WebDAV au lancement, et des textes de confidentialité et de mentions légales qui suivent les [décisions déléguées du 2026-12-07](../../../decisions-deleguees-2026-12-07.md) ; son inscription est prouvée et protégée des robots, sans CAPTCHA tiers. Les prix sont affichés seulement : le bouton « Précommander » et le paiement restent à la story 2.

## Requirements

- **E01-REQ-33 — Compatibilité nommée :** La section Appareils doit citer RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages ».
- **E01-REQ-34 — Aucun émulateur Switch :** La page, la FAQ et le sondage ne doivent nommer aucun émulateur Switch.
- **E01-REQ-35 — Firmwares nommés :** La section Appareils doit nommer muOS, puis KNULLI, pour les consoles portables Linux à firmware alternatif.
- **E01-REQ-36 — Émulateurs du sondage :** Le sondage doit proposer comme émulateurs RetroArch, Dolphin, PCSX2, PPSSPP et « D'autres émulateurs ou portages ».
- **E01-REQ-37 — Deux formules :** La section Prix doit afficher deux formules : la licence seule, et la licence avec un an d'hébergement.
- **E01-REQ-38 — Prix de la licence :** La formule Licence doit afficher 9 € en précommande et 12 € au lancement.
- **E01-REQ-39 — Prix avec hébergement :** La formule avec hébergement doit afficher 21 € en précommande, 24 € au lancement, puis 12 € par an.
- **E01-REQ-40 — Même prix pour tous :** Le Service doit afficher les mêmes prix à chaque visiteur, quelles que soient sa variante de titre et sa communauté.
- **E01-REQ-41 — Essai et remboursement :** La section Prix doit annoncer l'essai gratuit de 14 jours et la précommande remboursable jusqu'à la livraison.
- **E01-REQ-42 — Formules de même poids :** La section Prix doit présenter les deux formules avec le même poids visuel, sans badge « recommandée ».
- **E01-REQ-43 — Part hébergement :** La formule avec hébergement doit dire que sa part hébergement est remboursée si l'option hébergée n'ouvre pas.
- **E01-REQ-44 — Stockage au lancement :** La page doit présenter Nextcloud et WebDAV comme les seuls stockages du joueur au lancement.
- **E01-REQ-45 — Stockage plus tard :** La page doit présenter Google Drive et Dropbox comme stockages à venir, « plus tard ».
- **E01-REQ-46 — Promesse du stockage :** La FAQ doit dire que, avec le stockage du joueur, la synchro passe par le Service et l'export marche toujours.
- **E01-REQ-47 — Case décochée :** La page doit afficher la case de consentement décochée.
- **E01-REQ-48 — Texte de consentement :** Le texte de la case de consentement doit nommer l'usage de l'adresse, avec un lien vers la page Confidentialité.
- **E01-REQ-49 — Preuve du consentement :** WHEN le Service inscrit un visiteur, il doit enregistrer la date du consentement, posée par le Service, et la version du texte accepté.
- **E01-REQ-50 — Doublon discret :** IF l'adresse est déjà inscrite, THEN la page doit afficher la même réponse qu'à une nouvelle inscription.
- **E01-REQ-51 — Champ piège :** La page doit porter un champ piège masqué à l'écran, aux lecteurs d'écran et à l'ordre de tabulation.
- **E01-REQ-52 — Piège rempli, rien gardé :** IF le champ piège est rempli, THEN le Service ne doit enregistrer aucune inscription.
- **E01-REQ-53 — Piège rempli, réponse habituelle :** IF le champ piège est rempli, THEN la page doit afficher la même réponse qu'à une inscription réussie.
- **E01-REQ-54 — Limite par adresse IP :** IF une adresse IP dépasse la limite d'inscriptions du Service, THEN le Service doit refuser l'inscription.
- **E01-REQ-55 — Message de limite :** IF le Service refuse une inscription pour la limite par adresse IP, THEN la page doit afficher le message de limite dans sa langue.
- **E01-REQ-56 — Aucun CAPTCHA :** La page ne doit charger aucun CAPTCHA tiers.
- **E01-REQ-57 — Confirmation sans e-mail :** WHEN l'inscription réussit, la confirmation doit dire qu'aucun e-mail de confirmation n'est à attendre.
- **E01-REQ-58 — Confidentialité :** La page Confidentialité doit donner chaque rubrique de la section Confidentialité d'EXPERIENCE.md, dont la base légale, la durée et la suppression sur demande.
- **E01-REQ-59 — Mentions légales :** WHILE l'identité de l'éditeur, son contact ou l'hébergeur manque, la page Mentions légales doit afficher à sa place un emplacement marqué « à fournir ».
- **E01-REQ-60 — Typographie :** La page doit utiliser seulement les tailles de texte display, title, body et meta de DESIGN.md.
- **E01-REQ-61 — Champs à 16 px :** Les champs de saisie de la page doivent afficher leur texte à 16 px au moins.
- **E01-REQ-62 — Vouvoiement :** Chaque texte français présenté au visiteur doit vouvoyer le visiteur.
- **E01-REQ-63 — Tutoiement :** Chaque texte espagnol présenté au visiteur doit tutoyer le visiteur, sans « vosotros ».

## Invariants & Boundaries

- Binding invariants : `INV-1` (sauvegardes seulement, promis par la page), `INV-2` (aucun contenu protégé, promis par la page), `INV-13` (trois langues).
- Must not change : ce que la story 1 vérifie (E01-REQ-01 à E01-REQ-17, E01-REQ-31, E01-REQ-32), sauf les attentes que cette story remplace et que son plan nomme : « Prix en attente », liste des émulateurs du sondage, réponses de la FAQ sur le stockage, les émulateurs et le remboursement, texte de la confirmation. Le titre du héros reste le seul élément tiré au hasard ; aucune route publique d'administration (AD-19) ; aucun e-mail envoyé (E01-REQ-14) ; aucune ressource tierce (E01-REQ-17).
- Hors de cette story : le bouton « Précommander », le paiement et la configuration des prix sans nouvelle version (story 2, E01-REQ-18) ; le domaine, le déploiement et les compteurs (story 3) ; l'identité de l'éditeur, que l'utilisateur fournit (OQ-31) ; le relais d'e-mail de l'annonce du lancement, choisi au lancement (OQ-26).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E01-REQ-33, E01-REQ-35 | section Appareils sur `/en`, `/fr`, `/es` | RetroArch, Dolphin, PCSX2, PPSSPP, puis « d'autres émulateurs et portages » ; muOS puis KNULLI | test de rendu |
| E01-REQ-34 | chaque page rendue (page, sondage, confirmation, Confidentialité, Mentions légales, Contact) et le catalogue `i18n/` dans les trois langues | aucun des noms Eden, Lichii, Ryujinx, yuzu, suyu, Sudachi, Citron ni Torzu, en mot entier, casse ignorée | test automatisé sur une liste de noms interdits |
| E01-REQ-36 | sondage dans les trois langues ; puis réponse portant l'ancien code `duckstation` | exactement cinq cases : RetroArch, Dolphin, PCSX2, PPSSPP, « D'autres émulateurs ou portages » ; le code inconnu est ignoré | test de rendu et test négatif |
| E01-REQ-37, E01-REQ-38, E01-REQ-39, E01-REQ-41 | section Prix sur `/fr` | carte Licence : 9 € en précommande, 12 € au lancement ; carte Licence avec un an d'hébergement : 21 €, 24 €, puis 12 € par an ; sous les cartes : essai gratuit de 14 jours, précommande remboursable jusqu'à la livraison ; aucune offre « à vie » | test de rendu |
| E01-REQ-40 | visites avec la variante de titre `a` puis `b`, avec et sans `?c=` | mêmes montants dans les quatre cas | test automatisé |
| E01-REQ-42, E01-REQ-43 | section Prix | deux cartes du même composant, sans badge « recommandée » ; la carte avec hébergement dit le remboursement de la part hébergement si l'option n'ouvre pas | test de rendu |
| Hors story (story 2) | héros et section Prix | aucun bouton « Précommander », aucun lien vers un marchand, aucun formulaire de paiement | test de rendu |
| E01-REQ-44, E01-REQ-45, E01-REQ-46 | carte Licence et FAQ « Où sont mes sauvegardes ? » | Nextcloud et WebDAV au lancement ; Google Drive et Dropbox « plus tard » ; la synchro passe par le Service et l'export marche toujours | test de rendu |
| E01-REQ-47, E01-REQ-48 | formulaire d'inscription | case décochée ; texte qui dit l'usage (vous écrire au lancement) avec un lien vers la page Confidentialité de la même langue | test de rendu |
| E01-REQ-49 | inscription valide | ligne avec la date du consentement posée par le Service et la version du texte de consentement ; un changement de version ne modifie aucune ligne existante | test d'intégration sur Postgres |
| E01-REQ-50, E01-REQ-09 | même adresse envoyée deux fois, casse différente | même statut et même écran qu'une nouvelle inscription, sans mention « déjà inscrite » ; une seule ligne | test négatif d'intégration |
| E01-REQ-51 | formulaire rendu | champ piège présent, masqué à l'écran, absent de l'arbre d'accessibilité, hors de l'ordre de tabulation, sans autocomplétion | test de rendu et contrôle d'accessibilité |
| E01-REQ-52, E01-REQ-53 | inscription valide avec le champ piège rempli | même statut et même écran qu'une inscription réussie ; aucune ligne créée ; le sondage qui suit n'écrit rien | test négatif d'intégration |
| E01-REQ-54, E01-REQ-55 | depuis une même adresse IP, une inscription de plus que la limite configurée, sur `/es` | la dernière est refusée, sans ligne, avec le message de limite en espagnol ; une autre adresse IP s'inscrit normalement | test négatif d'intégration |
| E01-REQ-56, E01-REQ-17 | chaque page rendue | aucun script, cadre ni requête vers un service de CAPTCHA ou un autre domaine | test de rendu et inspection réseau |
| E01-REQ-57 | confirmation après inscription, trois langues | « Nous vous écrirons au lancement. Aucun e-mail de confirmation à attendre : votre inscription est enregistrée. » et ses traductions | test de rendu |
| E01-REQ-58 | page Confidentialité, trois langues | données gardées, finalité, base légale (consentement), lieu (roketlab, aucun tiers, sauf le relais d'e-mail du lancement nommé avant le premier envoi), durée (au plus 12 mois après le lancement), suppression sur demande au contact, option hébergée (suppression 90 jours après la fin), rapports anonymes désactivés par défaut, paiement chez le marchand | test de rendu |
| E01-REQ-59 | page Mentions légales sans configuration de l'éditeur ; puis avec | emplacements « à fournir » pour l'éditeur, le contact et l'hébergeur ; une fois fournies, les valeurs les remplacent | test de rendu |
| E01-REQ-60, E01-REQ-61 | feuille de style de la page | tailles de texte seulement display (32 px), title (20 px), body (14 px) et meta (12 px) ; champs de saisie à 16 px au moins | contrôle automatisé de la feuille de style |
| E01-REQ-62, E01-REQ-63 | catalogues `i18n/fr` et `i18n/es` | aucun « tu », « toi », « ton », « ta », « tes » en français ; aucun « usted », « ustedes », « vosotros », « vuestro » en espagnol ; textes nouveaux relus | contrôle automatisé et relecture |
| INV-13, E01-REQ-31 | catalogue après la story | chaque nouvelle clé existe en EN, FR et ES ; le contrôle i18n passe | intégration continue |
| INV-1, INV-2, E01-REQ-15 | page dans les trois langues | bloc « Ce que nous ne synchronisons jamais » toujours présent, hors FAQ | test de rendu |
| Non-régression de la story 1 | suite de tests de la story 1 | passe ; seules changent les attentes que cette story remplace, chacune nommée dans le plan | intégration continue |

Verify: dans l'intégration continue (ou avec `deploy/roketlab/compose.dev.yaml` sur une machine qui a Docker), ouvrir `/fr?c=test` : la section Appareils cite RetroArch, Dolphin, PCSX2, PPSSPP et « d'autres émulateurs et portages », sans émulateur Switch ; la section Prix montre deux cartes, 9 € et 21 € en précommande, 12 € et 24 € au lancement ; s'inscrire case cochée et lire en base la date et la version du consentement ; renvoyer le formulaire avec le champ piège rempli et voir la même confirmation sans nouvelle ligne ; ouvrir Mentions légales et voir les trois emplacements « à fournir ».

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-page-et-precommandes/epic-page-et-precommandes.md, section Requirements (E01-REQ-33 à E01-REQ-63)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#page-de-présentation-e01 (sections 5, 7, 8 ; règles de la page)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#confidentialité-et-mentions-légales
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-02, ECR-03, ECR-05)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#voix-et-ton
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md#typography
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-18 une réplique, AD-19 champ piège et limite par adresse IP, AD-22 catalogue de messages ; Conventions de cohérence)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E01 (notes « Saved for this epic ») ; Périmètre et non-objectifs (Prix, formules et vente ; Liste d'attente)
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Produit et vente, Données et page de présentation

## Notes

- Assumption: La limite par défaut vaut 20 inscriptions par adresse IP et par heure, réglable par une variable d'environnement `SYNCSAVE_*` du Service ; l'UX la veut « assez haute pour une connexion partagée » `[HYPOTHÈSE : valeur fixée par le service]`.
- Assumption: Le Service prend l'adresse IP de la connexion, ou celle que transmet Traefik seulement quand la connexion vient d'un proxy de confiance configuré ; la story 3 règle ce proxy en production. Aucune adresse IP n'est enregistrée en base : le compteur de la limite vit en mémoire, le Service tournant en une seule réplique (AD-18) ; la confidentialité n'a donc pas à la lister.
- Assumption: La version du texte de consentement est un identifiant stable, changé à chaque modification du texte de la case dans une des trois langues ; une inscription garde la version qu'elle a acceptée.
- Assumption: L'identité de l'éditeur, son contact et les coordonnées de l'hébergeur arrivent par la configuration du Service (variables `SYNCSAVE_*`, dont `SYNCSAVE_CONTACT_EMAIL` qui existe déjà), pour que l'utilisateur les remplisse sans nouvelle version.
- Assumption: « Même réponse » veut dire même statut HTTP et même écran (le sondage, puis la confirmation). Le sondage envoyé après un doublon n'écrase pas des réponses déjà enregistrées (premier envoi gagnant, comme dans la story 1) ; après un champ piège rempli, il n'écrit rien.
- Assumption: Le sondage ne propose plus le code `duckstation`, absent de la liste d'ECR-03 ; les réponses déjà enregistrées le gardent.
- Assumption: Les montants vivent dans le catalogue de messages ou la configuration ; leur réglage sans nouvelle version reste à la story 2 (E01-REQ-18).
- Decision: 2026-12-07 — `after: [1]` est la notation interne à l'epic de la story 1.1 ; la story se construit sans l'utilisateur, avant les stories 3 et 2.
- Decision: 2026-12-07 — Les tests de cette story tournent dans l'intégration continue GitHub : le PC du fondateur ne lance aucun binaire compilé (règle Defender, `NOTES-REPRISE.md` §2) ; ne jamais contourner cette règle.
- Decision: 2026-12-07 — Cette story et la story 2.1, construite en parallèle, ajoutent chacune une migration au Service : la seconde fusionnée prend le numéro de migration libre suivant (décision de l'epic).
