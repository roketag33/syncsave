---
title: "SyncSave — système UX de l'initiative"
template: ux-system
label: "System UX Design"
version: 1.2.0
status: draft
created: 2026-12-07
updated: 2026-12-07
companions: [DESIGN.md, EXPERIENCE.md]
sources:
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/brief-syncsave/brief-syncsave.md
  - _bmad-output/initiative-syncsave/research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - NOTES-REPRISE.md
---

# SyncSave — système UX de l'initiative

Index du système UX. Les deux contrats font foi : [DESIGN.md](DESIGN.md) (jetons visuels) et [EXPERIENCE.md](EXPERIENCE.md) (comportement, écrans, parcours, textes). Rédigé par Sally sans l'utilisateur : chaque choix fait à sa place porte `[HYPOTHÈSE : …]` dans les contrats et figure dans [Hypothèses](#hypothèses). Les questions que l'utilisateur a demandé de trancher à sa place le 2026-12-07 portent `[DÉCISION DÉLÉGUÉE 2026-12-07]` là où elles sont reportées ; elles suivent le [registre des décisions déléguées](../decisions-deleguees-2026-12-07.md), et l'utilisateur peut reprendre chacune. Les trois fichiers restent en brouillon tant que le nom (OQ-2), le domaine (OQ-4) et l'identité de l'éditeur pour les mentions légales ne sont pas donnés par l'utilisateur.

**Version 1.2.0.** Reporte les décisions déléguées du 2026-12-07 qui touchent l'expérience : connexion, liste d'attente sans double confirmation (ECR-02), prix et formules, page sans émulateur Switch nommé, stockage du joueur limité à WebDAV et Nextcloud au MVP, protection des inscriptions sans CAPTCHA, registre, télémétrie, confidentialité et mentions légales, UXQ-4 à UXQ-10, typographie, sept états. Détail dans le [journal des versions](#journal-des-versions). Aucun identifiant ECR, PARC ni CONF n'a changé.

## Table des matières

- [Brief et fondations](#brief-et-fondations) : surfaces, posture, sources.
- [Identité visuelle et jetons](#identité-visuelle-et-jetons) : palette sombre fonctionnelle, typographie par surface.
- [Architecture de l'information](#architecture-de-linformation) : écrans ECR-01 à ECR-46 par surface.
- [Composants et états](#composants-et-états) : vocabulaire des états, états globaux.
- [Interaction et accessibilité](#interaction-et-accessibilité) : manette, clavier, plancher de lisibilité, ton, trois langues.
- [Parcours système clés](#parcours-système-clés) : PARC-01 à PARC-11, résolution des conflits CONF-1 à CONF-10.
- [Artefacts et passations](#artefacts-et-passations) : ce qui est produit, ce qui revient aux `ux-epic`.
- [Écarts relevés dans le PRD](#écarts-relevés-dans-le-prd) : EC-1 à EC-8, tous repris par le PRD v1.6.0.
- [Questions ouvertes](#questions-ouvertes) : ce qui reste à l'utilisateur, et les questions tranchées par délégation le 2026-12-07.
- [Hypothèses](#hypothèses) : les choix les plus lourds faits sans l'utilisateur.
- [Journal des versions](#journal-des-versions) : 1.0.0, 1.1.0, 1.2.0.

## Brief et fondations

- **Source de vérité :** le [PRD](../prd-syncsave/prd-syncsave.md) v1.6.0 (périmètre, invariants INV-1 à INV-20, parcours UJ-1 à UJ-8, epics E01 à E10). Le brief, la recherche concurrentielle (voix des joueurs, D3) et les notes de reprise (section 3 : décisions de l'utilisateur) complètent.
- **Surfaces couvertes, par priorité :** résolution des conflits sur toutes les surfaces ; application de bureau Windows et Linux (E04) ; plugin Decky en mode Jeu (E05) ; client des consoles portables à firmware alternatif (E06) ; page de présentation avec précommandes (E01). Android (E10) a des identifiants réservés (ECR-50 et suivants).
- **Posture :** aucun design system existant (`design_system` vide) ; nouveau socle, croissance organique. Decky hérite des composants Steam ; la console dessine des écrans texte sans moteur web.
- **Modèle mental imposé :** le joueur pense en jeux ; une ligne = un jeu, quels que soient les émulateurs et les appareils ([EXPERIENCE.md#fondations](EXPERIENCE.md#fondations)).
- **Nom provisoire :** l'interface évite le nom ; les textes utilisent `{produit}` (OQ-2).
- **Compte :** aucun mot de passe ni e-mail au MVP (INV-20) ; le premier appareil crée le compte, les suivants le rejoignent par un code d'appairage, la clé de licence du vendeur retrouve le compte et convertit une précommande (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]` ([EXPERIENCE.md#fondations](EXPERIENCE.md#fondations)).
- **Page :** liste d'attente simple avec consentement explicite, sans double confirmation ; deux formules au même prix pour tous ; aucun émulateur Switch nommé ; textes de confidentialité et mentions légales à emplacements marqués ([EXPERIENCE.md#page-de-présentation-e01](EXPERIENCE.md#page-de-présentation-e01)) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.

## Identité visuelle et jetons

Résumé de [DESIGN.md](DESIGN.md) : thème sombre par défaut (variantes claires pour le bureau), accent provisoire bleu calme en attendant la marque, cinq couleurs d'état. **Un conflit est ambre, jamais rouge** : rien n'est perdu. Contrastes calculés : texte principal 16:1, secondaire 7,7:1, toutes les couleurs d'état au-dessus de 4,5:1 sur les deux fonds. Police du système sur le bureau, police Steam sur Decky, police embarquée avec accents (Latin étendu) sur console, corps 24 px en 640 × 480. DESIGN.md reste la référence typographique : le code s'y aligne `[DÉCISION DÉLÉGUÉE 2026-12-07]`.

## Architecture de l'information

Détail dans [EXPERIENCE.md#architecture-de-linformation](EXPERIENCE.md#architecture-de-linformation).

| Surface | Écrans | Epic |
|---|---|---|
| Page de présentation | ECR-01 à ECR-05 | E01 |
| Espace compte web | ECR-06 | E07 |
| Bureau | ECR-10 à ECR-27 | E04 |
| Decky | ECR-30 à ECR-35 | E05 |
| Console à firmware alternatif | ECR-40 à ECR-46 | E06 |
| Android | ECR-50 et suivants (réservés) | E10 |

## Composants et états

Vocabulaire commun : les sept états de la sauvegarde du PRD v1.6 (À jour, À envoyer, Nouvelle version à récupérer, À trancher, Non vérifiée, Envoi en attente, Échec), chacun avec icône, mot et jeton de couleur ; sept et non six, le PRD l'emporte sur l'architecture `[DÉCISION DÉLÉGUÉE 2026-12-07]` ([EXPERIENCE.md#vocabulaire-des-états](EXPERIENCE.md#vocabulaire-des-états)). Composants partagés : pastille d'état, ligne de jeu, carte de version, porte de lancement, maintien pour confirmer, code d'appairage, clé de licence, sélecteur de dossier natif ([EXPERIENCE.md#modèles-de-composants](EXPERIENCE.md#modèles-de-composants)). Tous les états vides, de chargement, hors ligne et d'erreur sont réglés ([EXPERIENCE.md#états-globaux](EXPERIENCE.md#états-globaux)), ainsi que les six états de licence (En essai, Essai terminé, Précommandée, Active, Remboursée, Non vérifiable) ([EXPERIENCE.md#états-de-licence](EXPERIENCE.md#états-de-licence)).

## Interaction et accessibilité

- **Commandes :** bureau entièrement au clavier ; Decky et console entièrement à la manette, barre d'aide des boutons toujours visible ([EXPERIENCE.md#primitives-dinteraction](EXPERIENCE.md#primitives-dinteraction)).
- **Plancher :** contraste mesuré, jamais la couleur seule, focus toujours visible, tailles minimales par surface, mouvement réduit, alternative au maintien ([EXPERIENCE.md#plancher-daccessibilité](EXPERIENCE.md#plancher-daccessibilité)).
- **Ton :** calme, factuel, rassurant par des faits, mots de joueur ; vouvoiement en français, tutoiement en espagnol neutre (UXQ-1) `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; table de chaînes clés en anglais, français et espagnol (INV-13) ([EXPERIENCE.md#voix-et-ton](EXPERIENCE.md#voix-et-ton)).

## Parcours système clés

**La résolution des conflits** ([EXPERIENCE.md#résolution-des-conflits](EXPERIENCE.md#résolution-des-conflits)) tient en dix règles CONF-1 à CONF-10 : deux cartes de même poids, aucune présélection ; la date n'est qu'une information, signalée quand l'horloge est douteuse ; la durée de session mesurée et l'état d'envoi (heure de réception par le service) disent ce qui diffère ; maintien de A 800 ms à la manette, sélection puis bouton sur le bureau ; B ou Échap lance le jeu avec la version de l'appareil et laisse le conflit ouvert (INV-18) ; copie avant écriture puis toast ; un choix par sauvegarde, jamais par fichier ; tout choix réversible depuis l'historique.

| Parcours | Protagoniste | Parcours PRD | Epics |
|---|---|---|---|
| PARC-01 — Découvrir, s'inscrire, précommander, puis convertir la précommande par la clé de licence | Sam | UJ-5 | E01, E07 |
| PARC-02 — Première synchro sur PC (compte créé sans saisie) | Malik | UJ-5, UJ-1 | E04, E03, E07, E08/E09 |
| PARC-03 — Même PC : Eden puis Lichii | le fondateur | UJ-2 | E02, E04 |
| PARC-04 — Second PC : appairage par code, rapprochement et reprise | Malik | UJ-1, UJ-8 | E02, E03, E04, E07 |
| PARC-05 — Appairer une console, reprendre dans le train | Inès | UJ-3 | E06, E07 |
| PARC-06 — Steam Deck en mode Jeu | Diego | UJ-6 | E05 |
| PARC-07 — Trancher un conflit | Inès | UJ-4 | E02, E04, E05, E06 |
| PARC-08 — Revenir à une version précédente | Malik | — | E04, E05, E06 |
| PARC-09 — Échec visible et rattrapage | Malik | — | E04, E08 |
| PARC-10 — Essai terminé : récupérer ses sauvegardes | Sam | UJ-5 | E07, E04 |
| PARC-11 — Émulateur hors emplacement, jeu à confirmer | Malik | UJ-1 | E03, E04 |

Matrice complète écrans, invariants (dont INV-16 à INV-20) et OKR : [EXPERIENCE.md#traçabilité](EXPERIENCE.md#traçabilité).

## Artefacts et passations

- **Produits :** [DESIGN.md](DESIGN.md), [EXPERIENCE.md](EXPERIENCE.md), wireframes texte intégrés (ECR-01, ECR-16, ECR-18, ECR-30, ECR-40, ECR-43) et diagrammes Mermaid (carte des écrans, cycle d'un conflit).
- **Non produits, à dessein :** aucune maquette graphique, aucun outil externe (Stitch, Figma, Claude Design), sur demande de l'orchestrateur. DESIGN.md et EXPERIENCE.md l'emporteront sur toute maquette future.
- **Passations :** chaque epic à interface (E01, E04, E05, E06, E07, plus tard E10) ouvre un run `ux-epic` qui hérite de ces contrats et détaille champs, erreurs et textes complets. E01 peut aussi passer par un run `website-design`. Les points techniques vont à Winston (voir [Écarts](#écarts-relevés-dans-le-prd) et [Questions ouvertes](#questions-ouvertes)).

## Écarts relevés dans le PRD

Relevés sur le PRD v1.5.0 ; **tous repris par le PRD v1.6.0**, qui cite chaque écart. Gardés ici pour la traçabilité.

| Écart | Constat (v1.5.0) | Reprise dans le PRD v1.6.0 |
|---|---|---|
| **EC-1 — Seuil de première synchro incohérent** | OKR-5 à 15 / 10 min, alors que E04 et UJ-5 exigent moins de 10 min | **Résolu :** OKR-5 passe à 10 / 5 / 3 min (Passable, Bon, Excellent), mesuré en horloge monotone (INV-16). Le design vise le palier Bon (ECR-15, PARC-02). |
| **EC-2 — États d'affichage absents du diagramme** | Non vérifiée, Envoi en attente et Échec manquaient | **Résolu :** diagramme à sept états ; E02 décide moteur ou affichage dérivé. |
| **EC-3 — Premier rapprochement non couvert** | appareil qui rejoint avec ses propres sauvegardes, sans base commune | **Résolu :** INV-17 et UJ-8 (ECR-14, PARC-04). |
| **EC-4 — « Plus tard » non défini** | rien ne disait ce qui suit un choix reporté | **Résolu :** INV-18 (CONF-7). |
| **EC-5 — Date comme critère implicite** | la date d'une console sans horloge ment | **Résolu :** INV-16 ; chaque version garde la durée de session et l'heure de réception (E02, AD-16) ; CONF-3 et CONF-4 inchangés. |
| **EC-6 — Pas de surface de saisie du code d'appairage** | ni lieu de saisie, ni espace compte web | **Résolu :** espace compte web dans le périmètre MVP ; saisie dans ECR-06, ECR-21, ECR-31. |
| **EC-7 — États de licence** | ni essai ni expiration dans la Licence | **Résolu :** En essai, Essai terminé, Précommandée, Active, Remboursée, plus Vérifiée ou Non vérifiable par appareil ; précision d'INV-15 (ECR-27, [États de licence](EXPERIENCE.md#états-de-licence)). |
| **EC-8 — Propagation entre deux émulateurs du même PC** | UJ-2 dépendait de l'accroche au lancement (OQ-17) | **Résolu :** UJ-2 ne dépend plus d'OQ-17 ; propagation locale (AD-08, PARC-03). |

## Questions ouvertes

**Réservées à l'utilisateur.** Ce sont des faits qu'il est seul à connaître ou des actes à son nom ; rien n'est inventé ici.

| Id | Question | Effet sur l'expérience | Pour quand |
|---|---|---|---|
| OQ-2 (PRD) | Nom définitif ; « SyncSave » reste le nom de travail jusqu'à la recherche de marques | mot-symbole, couleur d'accent, `{produit}` dans la table des chaînes | avant l'ouverture publique de E01 |
| OQ-4 (PRD) | Domaine du service | `{url}` de `pairing.show`, adresses `/en`, `/fr`, `/es` de la page | avant la story 1.3 |
| Identité de l'éditeur | Nom ou raison sociale, contact, coordonnées de l'hébergeur | emplacements `{éditeur_identité}`, `{éditeur_contact}` et `{hébergeur}` des [mentions légales](EXPERIENCE.md#confidentialité-et-mentions-légales) ; pas d'ouverture publique sans eux | avant l'ouverture publique de E01 |
| Relecture du texte de confidentialité | Le texte suit OQ-15, mais ce n'est pas un avis juridique : à faire relire | [confidentialité](EXPERIENCE.md#confidentialité-et-mentions-légales) | avant l'ouverture publique de E01 |

**À reprendre plus tard.** Le relais d'e-mail de l'annonce du lancement est choisi au lancement (OQ-26) ; le texte de confidentialité, qui dit « aucun tiers », devra le nommer avant le premier envoi.

**Tranchées par délégation le 2026-12-07** ([registre](../decisions-deleguees-2026-12-07.md)), marquées `[DÉCISION DÉLÉGUÉE 2026-12-07]` dans les contrats.

| Id | Décision | Reportée dans |
|---|---|---|
| OQ-26 | Connexion par la clé de licence et le code d'appairage, ni e-mail ni mot de passe au MVP ; variante par code e-mail écartée. Liste d'attente simple avec consentement explicite, sans double confirmation : ECR-02 garde son identifiant, et sa double confirmation est remplacée par le consentement explicite, sa preuve (date posée par le service, version du texte) et la suppression sur simple demande | EXPERIENCE.md : Fondations, ECR-02, ECR-05, ECR-10, PARC-01, PARC-04, PARC-10 |
| OQ-1, UXQ-3 | Précommande à 9 €, remboursable jusqu'à la livraison ; licence à 12 € au lancement ; option hébergée à 12 € par an ; essai de 14 jours ; pas d'offre « à vie ». Même prix pour tous ; deux formules : la licence seule, et la licence avec un an d'hébergement | page (section 7, FAQ, règles), ECR-04, PARC-01, états de licence |
| UXQ-2 | Aucun émulateur Switch nommé sur la page publique, ni dans la FAQ, ni dans le sondage ; compatibilité : RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages ». Le support Switch se voit dans l'application | page (sections 5 et 8, règles), ECR-03 |
| OQ-9 | Stockage du joueur au MVP : WebDAV et Nextcloud seulement ; Google Drive et Dropbox affichés « plus tard » | ECR-11, FAQ, `storage.later` ; DESIGN.md (option à venir) |
| Inscriptions scriptées | Champ piège invisible et limite par adresse IP, dans le service ; pas de CAPTCHA tiers | ECR-02, règles de la page, surfaces |
| UXQ-1 | Vouvoiement en français, tutoiement en espagnol neutre | Voix et ton |
| OQ-11 | Télémétrie désactivée par défaut, accord explicite du joueur | ECR-10, ECR-26, confidentialité |
| OQ-15 | Base légale : le consentement ; données sur roketlab ; aucun tiers ; inscription gardée au plus 12 mois après le lancement ; suppression sur simple demande ; sauvegardes hébergées supprimées 90 jours après la fin de l'option | confidentialité, ECR-02, états globaux, ECR-23, ECR-27, `hosting.ended` |
| Mentions légales | Emplacement marqué pour l'identité de l'éditeur et son contact ; pas d'ouverture publique sans lui | mentions légales, règles de la page |
| UXQ-4 | Proposition retenue : porte bloquante si l'API Decky le permet (spike de E05, OQ-20), sinon mode de repli | ECR-32 |
| UXQ-5 | Proposition retenue : l'appareil appairé reçoit du service l'accès au stockage, sans nouvelle saisie (AD-13) | ECR-11, PARC-04 |
| UXQ-6 | Déjà close en 1.1.0 (PRD v1.6, E02, AD-16) | — |
| UXQ-7 | Catalogue embarqué qui donne le nom du jeu à partir du TitleID ; sinon le TitleID est montré au joueur pour qu'il confirme | ECR-16, ECR-25, PARC-11, `catalog.unknown_title` |
| UXQ-8 | Tranchée avec OQ-26 | — |
| UXQ-9 | Pas d'action groupée sur les conflits au MVP | cas particuliers des conflits, ECR-19 |
| UXQ-10 | Proposition retenue : lien à usage unique ouvert depuis un appareil relié, qui porte un code approuvé (AD-14), ou clé de licence | ECR-06 |
| Typographie | DESIGN.md reste la référence ; le code s'y aligne | DESIGN.md (typographie) |
| États de sauvegarde | Sept, comme le PRD | vocabulaire des états |

Également reportées parce qu'elles touchent l'expérience : OQ-3 (licence achetée sur le site, plugin Decky gratuit ; ECR-27, PARC-10), porte 1 (Paddle, Polar en secours ; ECR-04), OQ-12 (muOS d'abord, puis KNULLI ; page, section 5), OQ-14 (10 dernières versions et toutes celles de moins de 30 jours, plafond de 1 Gio ; ECR-17, états globaux), OQ-25 (« vos sauvegardes restent chez vous, et l'export marche toujours » ; FAQ), OQ-30 (validité hors ligne de 30 jours ; états de licence).

## Hypothèses

Les plus lourdes ; toutes les autres sont marquées en ligne dans les contrats.

- **Palette, typographie et accent** neutres et provisoires, en attendant le nom (DESIGN.md).
- **Traduction du compte sans mot de passe ni e-mail** (décision déléguée, OQ-26) en trois choix sur ECR-10 (commencer ici, rejoindre par un code, clé de licence) et deux sur Decky et console, focus par défaut sur « déjà ailleurs » ; changement de compte depuis les réglages ; rappel `account.trial_hint` contre la perte d'un compte en essai (R-10).
- **Liste d'attente (ECR-02) :** preuve du consentement par la date et la version du texte ; champ piège rempli ou adresse déjà inscrite : confirmation habituelle, sans rien révéler ; limite par adresse IP assez haute pour une connexion partagée.
- **Formules de prix :** la licence avec un an d'hébergement vaut la somme des deux prix (21 € en précommande, 24 € au lancement), sans remise ; deux cartes de même poids, aucune « recommandée » ; part hébergement remboursée si E09 n'ouvre pas.
- **Fin de l'option hébergée :** rappel 7 jours avant la suppression à 90 jours (ECR-23).
- **Confidentialité :** mention du paiement chez le marchand, tiers pour l'acheteur ; relais d'e-mail du lancement à nommer avant le premier envoi.
- **Champs de saisie de la page à 16 px au moins**, contre le zoom automatique des navigateurs mobiles (DESIGN.md).
- **CONF-6 — maintien de 800 ms** à la manette pour trancher ou restaurer, remplaçable par un appui simple.
- **CONF-4 — seuil de 5 min** de décalage d'horloge pour signaler une date douteuse.
- **Porte de lancement :** invisible sous 1 s, « Jouer sans attendre » après 10 s ; sur console, avertissement hors ligne de 3 s.
- **Code d'appairage** de 8 caractères valable 10 min.
- **Propagation locale immédiate** entre Eden et Lichii (PARC-03), désormais aussi hypothèse du PRD (AD-08).
- *Ne sont plus des hypothèses de l'UX, reprises par le PRD v1.6 :* « Plus tard » (INV-18), premier rapprochement traité comme un conflit (INV-17), espace compte web ECR-06 (périmètre MVP). *Tranchées par délégation en 1.2.0 :* accès à ECR-06 (UXQ-10) ; double confirmation d'ECR-02 et action groupée sur les conflits, toutes deux abandonnées.
- **Pas de bouton de pause** de la synchro au MVP.
- **Page :** adresses `/en`, `/fr`, `/es`, titres A et B tirés au hasard, mesure d'audience sans cookie.
- **Linux sans zone de notification :** fenêtre réduite en arrière-plan.

## Journal des versions

- **1.2.0 — 2026-12-07.** Report des [décisions déléguées](../decisions-deleguees-2026-12-07.md) qui touchent l'expérience, chacune marquée `[DÉCISION DÉLÉGUÉE 2026-12-07]` : connexion par clé de licence et code d'appairage (OQ-26) ; ECR-02 sans double confirmation, remplacée par le consentement explicite, sa preuve et la suppression sur demande, plus un champ piège et une limite par adresse IP, sans CAPTCHA ; prix et deux formules au même prix pour tous (OQ-1, UXQ-3) ; aucun émulateur Switch nommé sur la page, dans la FAQ ni dans le sondage (UXQ-2) ; WebDAV et Nextcloud seuls au MVP (OQ-9) ; registre (UXQ-1) ; télémétrie désactivée par défaut (OQ-11) ; nouvelle sous-section « Confidentialité et mentions légales » (OQ-15, emplacements de l'éditeur) ; UXQ-4 à UXQ-10 fermées ; DESIGN.md confirmé comme référence typographique ; sept états. Aussi : OQ-3, porte 1, OQ-12, OQ-14, OQ-25, OQ-30. Nouvelles chaînes : `hosting.ended`, `catalog.unknown_title`, `storage.later`. DESIGN.md : aucun jeton changé ; règles des options à venir et des champs de saisie de la page. Aucun identifiant ECR, PARC ni CONF n'a changé.
- **1.1.0 — 2026-12-07.** Alignée sur le [PRD v1.6.0](../prd-syncsave/prd-syncsave.md) : compte sans mot de passe ni e-mail au MVP (premier appareil, code d'appairage, clé de licence ; INV-20, OQ-26) appliqué à ECR-10, ECR-21, ECR-31, ECR-40, PARC-02, PARC-04 et à la conversion des précommandes (PARC-01), variante par code e-mail gardée sous ECR-10 ; écarts EC-1 à EC-8 repris par le PRD ; INV-16 à INV-20 et UJ-8 reportés dans la traçabilité ; états de licence du PRD ajoutés à EXPERIENCE.md. Aucun identifiant ECR, PARC ni CONF n'a changé. DESIGN.md inchangé.
- **1.0.0 — 2026-12-07.** Création du système UX à partir du PRD v1.5.0 ; écarts EC-1 à EC-8 relevés.
