---
type: epic
title: "Comptes, appareils et licences"
parent: initiative-syncsave
covers: [E07, CAP-8]
okrs: [OKR-2, OKR-5, OKR-7]
invariants: [INV-3, INV-13, INV-15, INV-16, INV-20]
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

# Comptes, appareils et licences

## Description

Le compte sans mot de passe créé par le premier appareil, l'appairage par code, la licence vérifiable hors ligne, l'achat de la licence et de l'option à l'année chez le marchand, l'espace compte web, la récupération du compte et la conversion des précommandes par la clé de licence. Tranché le 2026-12-07 `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1, OQ-3, OQ-26, OQ-30, UXQ-3]` : licence à 12 €, précommande à 9 € remboursable jusqu'à la livraison, option hébergée à 12 € par an, essai de 14 jours, même prix pour tous et pas d'offre « à vie » ; vente directe sur le site par Paddle, Polar en secours ; connexion et récupération par la clé de licence et le code d'appairage, sans mot de passe ni e-mail ; licence vérifiable hors ligne pendant 30 jours ([PRD, E07](../../prd-syncsave/prd-syncsave.md#e07-comptes-appareils-et-licences) ; AD-14, AD-15, AD-16, AD-22, AD-23). Tout se construit et se vérifie sans compte marchand : le paiement passe par une interface de fournisseur, testée avec un faux fournisseur ; seul l'essai en mode test du marchand attend l'utilisateur.

## Outcome

Un acheteur paie, active sa licence sur trois appareils, puis retrouve son compte sur un appareil neuf, sans mot de passe (INV-20), ce qui ouvre la mesure d'OKR-7.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-7 | licences payées la première année | 0 | 300 | 1 000 | 5 000 | fournisseur de paiement et compteur du Service (E07-REQ-58) ; chaque mois | 7.4 |
| OKR-2 | précommandes payées (converties ici) | 0 | 50 | 100 | 250 | fournisseur de paiement ; compteur des conversions du Service (E07-REQ-78) ; J+28 | 7.3 (avec 1.2) |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone mesurée par le client ; la mesure appartient à E04 (ECR-15) | 7.1 (durée d'appairage, E07-REQ-80) ; mesure de bout en bout : E04 |

CM-5 (remboursements sous 5 %) se lit par le compteur des remboursements (E07-REQ-58).

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-3 — Jamais d'écrasement non envoyé** (hérité ; une Version locale dont l'envoi est suspendu pour la licence reste en place).
- **INV-13 — Trois langues** (hérité).
- **INV-15 — Licence jamais otage** (hérité).
- **INV-16 — Aucune horloge d'appareil** (hérité ; exception bornée de la licence hors ligne, AD-16).
- **INV-20 — Aucun mot de passe SyncSave** (hérité).

## Requirements

Compte et appairage (AD-14) :

- **E07-REQ-01 — Compte sans saisie :** WHEN un Appareil sans compte demande la création d'un compte, le Service doit créer un Joueur en essai, sans aucune saisie.
- **E07-REQ-02 — Premier jeton :** WHEN le Service crée un Joueur, il doit émettre un jeton d'Appareil pour l'Appareil créateur.
- **E07-REQ-03 — Début de l'essai :** WHEN le Service crée un Joueur, il doit dater le début de l'essai de 14 jours avec sa propre horloge.
- **E07-REQ-04 — Code affiché :** WHEN un Appareil sans compte demande à rejoindre un compte, le Démon doit afficher un Code d'appairage de 8 caractères, en deux groupes de 4.
- **E07-REQ-05 — Alphabet du code :** Le Service doit tirer chaque Code d'appairage au hasard dans un alphabet sans 0, O, 1, I ni L.
- **E07-REQ-06 — Approbation :** WHEN un Appareil relié saisit un Code d'appairage valide, le Service doit relier l'Appareil qui l'affiche au compte de l'Appareil relié.
- **E07-REQ-07 — Jeton remis une fois :** WHEN un Code d'appairage est approuvé, le Service doit remettre une seule fois un jeton d'Appareil neuf à l'Appareil qui l'affichait.
- **E07-REQ-08 — Usage unique :** IF un Code d'appairage a déjà servi, THEN le Service doit refuser sa nouvelle saisie.
- **E07-REQ-09 — Code expiré :** IF un Code d'appairage a été émis il y a plus de 10 minutes, THEN le Service doit le refuser. `[HYPOTHÈSE : durée d'AD-14]`
- **E07-REQ-10 — Nouveau code :** WHEN le Code d'appairage affiché expire, le Démon doit en demander puis en afficher un nouveau.
- **E07-REQ-11 — Saisies de code limitées :** IF une adresse IP dépasse 10 saisies de code fausses en une heure, THEN le Service doit refuser ses saisies pendant une heure. `[HYPOTHÈSE : seuils]`
- **E07-REQ-12 — Créations limitées :** IF une adresse IP dépasse 5 créations de compte en une heure, THEN le Service doit refuser ses créations suivantes pendant une heure. `[HYPOTHÈSE : seuils]`
- **E07-REQ-13 — Empreintes seules :** Le Service doit garder seulement l'empreinte de chaque jeton d'Appareil et de chaque Code d'appairage.
- **E07-REQ-14 — Ni mot de passe ni e-mail :** Le Service ne doit demander ni mot de passe ni adresse e-mail pour créer un compte, appairer un Appareil ou s'y connecter.
- **E07-REQ-15 — Liste des Appareils :** WHEN un Appareil relié demande la liste des Appareils, le Service doit rendre le nom, le type, la dernière activité et l'état de chacun.
- **E07-REQ-16 — Renommer :** WHEN le joueur renomme un Appareil, le Service doit présenter ce nom comme origine de ses Versions.
- **E07-REQ-17 — Retirer :** WHEN le joueur retire un Appareil, le Service doit révoquer le jeton de cet Appareil.
- **E07-REQ-18 — Retrait sans perte :** WHEN le Service retire un Appareil, il doit garder toutes les Sauvegardes et toutes les Versions de cet Appareil.
- **E07-REQ-19 — Commandes du compte :** Le Démon doit offrir par son API locale et une sous-commande la création du compte, l'appairage et la gestion des Appareils.

Licence vérifiable hors ligne (AD-15, AD-16) :

- **E07-REQ-20 — États de licence :** Le Service doit tenir chaque licence dans un des cinq états du diagramme de licence du PRD.
- **E07-REQ-21 — Fin de l'essai :** WHEN 14 jours ont passé depuis le début de l'essai, à l'horloge du Service, le Service doit passer la licence à « essai terminé ».
- **E07-REQ-22 — Jeton de licence :** WHEN un Appareil actif se synchronise en ligne, le Service doit lui émettre un jeton de licence signé en Ed25519.
- **E07-REQ-23 — Contenu du jeton :** Le jeton de licence doit porter le Joueur, l'Appareil, les droits, l'heure d'émission et la fin de validité, posées par le Service.
- **E07-REQ-24 — Trente jours :** Le Service doit fixer la fin de validité du jeton de licence à 30 jours après son émission. `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-30]`
- **E07-REQ-25 — Jeton d'essai :** IF la licence est en essai, THEN le Service doit borner la fin du droit d'envoi du jeton à la fin de l'essai. `[HYPOTHÈSE]`
- **E07-REQ-26 — Vérification hors ligne :** Le Démon doit vérifier le jeton de licence avec la clé publique embarquée, sans appel réseau.
- **E07-REQ-27 — Heure bornée :** WHEN le Démon lit la fin de validité du jeton, il doit retenir la plus grande de trois heures : système, construction du binaire, dernière heure du Service vue.
- **E07-REQ-28 — Heure bornée confinée :** Le Démon ne doit fonder sur l'heure bornée aucune décision, aucun tri ni aucune mesure d'une Sauvegarde ou d'une Version.
- **E07-REQ-29 — Renouvellement :** WHEN le Démon se synchronise en ligne, il doit remplacer son jeton de licence par celui que le Service émet.
- **E07-REQ-30 — Suspension :** IF le jeton de licence est expiré, invalide ou sans droit d'envoi, THEN le Démon doit suspendre l'envoi des nouvelles Versions. `[HYPOTHÈSE : envoi automatique et « Synchroniser maintenant »]`
- **E07-REQ-31 — Récupération gardée :** WHILE l'envoi est suspendu pour la licence, le Démon doit garder la récupération, la restauration de l'historique et l'export.
- **E07-REQ-32 — Version locale gardée :** WHILE l'envoi est suspendu pour la licence, le Démon doit garder en place chaque Version locale non envoyée.
- **E07-REQ-33 — Rien supprimé :** Le Démon ne doit supprimer aucune Sauvegarde ni aucune Version pour une raison de licence.
- **E07-REQ-34 — Cause exposée :** WHILE l'envoi est suspendu pour la licence, le Démon doit exposer par son API locale un code stable qui en donne la cause.
- **E07-REQ-35 — Refus au Service :** IF la licence ne donne pas le droit d'envoi à l'horloge du Service, THEN le Service doit refuser toute nouvelle Version avec un code stable.
- **E07-REQ-36 — Restauration sans licence :** WHILE la licence refuse l'envoi, le Service doit accepter la récupération, le choix d'un Conflit et la restauration d'une Version gardée. `[HYPOTHÈSE]`
- **E07-REQ-37 — Trois Appareils :** Le Service doit donner le droit d'envoi à trois Appareils actifs au plus par compte, sessions web non comptées. `[HYPOTHÈSE : même plafond pendant l'essai]`
- **E07-REQ-38 — Appareil hors plafond :** IF un compte a déjà trois Appareils avec droit d'envoi, THEN le Service doit appairer l'Appareil suivant sans droit d'envoi. `[HYPOTHÈSE]`
- **E07-REQ-39 — Export par le Démon :** WHEN le joueur lance l'export sur un Appareil, le Démon doit écrire la Tête de chaque Sauvegarde du compte dans le dossier choisi.
- **E07-REQ-40 — Droit de l'option :** Le Service doit porter dans les droits du jeton la fin de l'option hébergée, posée par son horloge.
- **E07-REQ-41 — Licence par l'administration :** WHEN le fondateur lance la commande d'administration de licence, le Service doit passer la licence d'un Joueur à l'état demandé. `[HYPOTHÈSE : support et tests sans marchand]`
- **E07-REQ-42 — Joueurs existants :** WHEN la migration des licences s'applique, le Service doit placer chaque Joueur existant en essai, daté de la migration. `[HYPOTHÈSE]`
- **E07-REQ-43 — Clé de signature :** IF aucune clé de signature de licence n'est configurée, THEN le Service doit refuser de démarrer.

Paiement derrière une interface de fournisseur (AD-15) :

- **E07-REQ-44 — Interface de fournisseur :** Le module `billing` du Service doit isoler chaque fournisseur de paiement derrière une seule interface.
- **E07-REQ-45 — Deux adaptateurs :** Le Service doit offrir un adaptateur Paddle, principal, et un adaptateur Polar, de secours, choisis par configuration. `[DÉCISION DÉLÉGUÉE 2026-12-07, porte 1]`
- **E07-REQ-46 — Aucun fournisseur :** IF aucun fournisseur de paiement n'est configuré, THEN le Service doit masquer l'achat et garder toutes ses autres fonctions.
- **E07-REQ-47 — Lien d'achat :** WHEN un Appareil relié demande l'achat, le Service doit rendre un lien d'achat qui porte une référence opaque à usage unique.
- **E07-REQ-48 — Page d'achat :** WHEN un acheteur ouvre la page d'achat, le Service doit présenter la licence à 12 € et l'option hébergée à 12 € par an. `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-1]`
- **E07-REQ-49 — Même prix :** Le Service doit présenter le même prix à chaque acheteur. `[DÉCISION DÉLÉGUÉE 2026-12-07, UXQ-3]`
- **E07-REQ-50 — Aucun moyen de paiement chez nous :** Le Service ne doit recevoir ni stocker aucun numéro de carte ni autre moyen de paiement.
- **E07-REQ-51 — Webhook invalide :** IF la signature d'un webhook du fournisseur est invalide, THEN le Service doit rejeter l'événement sans rien changer.
- **E07-REQ-52 — Webhook rejoué :** IF un webhook déjà traité revient, THEN le Service doit l'accepter sans le traiter une seconde fois.
- **E07-REQ-53 — Achat rattaché :** WHEN le fournisseur confirme un achat qui porte une référence d'achat, le Service doit passer la licence de ce compte à « active ».
- **E07-REQ-54 — Achat sans compte :** WHEN le fournisseur confirme un achat sans référence d'achat, le Service doit enregistrer une licence active non rattachée, avec sa clé.
- **E07-REQ-55 — Précommande :** WHEN le fournisseur confirme une précommande payée, le Service doit enregistrer une licence « précommandée » non rattachée, avec sa clé.
- **E07-REQ-56 — Option achetée :** WHEN le fournisseur confirme l'achat de l'option à l'année, le Service doit repousser d'un an la fin de l'option, à son horloge.
- **E07-REQ-57 — Remboursement :** WHEN le fournisseur notifie un remboursement, le Service doit passer la licence à « remboursée » ou fermer l'option remboursée.
- **E07-REQ-58 (OKR-7) — Compteurs de vente :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les licences payées, les options à l'année et les remboursements.
- **E07-REQ-59 — Achat depuis le Démon :** WHEN le joueur lance l'achat sur un Appareil relié, le Démon doit afficher le lien d'achat du Service.
- **E07-REQ-60 — Page d'achat en trois langues :** La page d'achat doit présenter chaque texte en anglais, en français et en espagnol.

Espace compte web, récupération et conversion (AD-14, ECR-06) :

- **E07-REQ-61 — Lien d'accès :** WHEN le joueur demande l'espace compte sur un Appareil relié, le Démon doit afficher un lien d'accès à usage unique, valable 10 minutes. `[HYPOTHÈSE : durée]`
- **E07-REQ-62 — Session par le lien :** WHEN un navigateur ouvre un lien d'accès valide, le Service doit ouvrir une session web sur le compte de l'Appareil émetteur.
- **E07-REQ-63 — Session par la clé :** WHEN un navigateur saisit la clé d'une licence rattachée, le Service doit ouvrir une session web sur le compte de cette licence.
- **E07-REQ-64 — Durée de session :** IF une session web a plus de 24 heures, THEN le Service doit la fermer. `[HYPOTHÈSE : durée reportée à E07 par l'arch-spine]`
- **E07-REQ-65 — Licence affichée :** L'espace compte doit afficher l'état de la licence, les jours d'essai restants et la fin de l'option hébergée, comptés par le Service.
- **E07-REQ-66 — Appareils sur le web :** L'espace compte doit lister les Appareils du compte et permettre de renommer ou de retirer chacun.
- **E07-REQ-67 — Code saisi sur le web :** WHEN le joueur saisit un Code d'appairage valide dans l'espace compte, le Service doit relier l'Appareil qui l'affiche à ce compte.
- **E07-REQ-68 — Export sur le web :** WHEN le joueur lance l'export dans l'espace compte, le Service doit rendre une archive des Têtes de toutes ses Sauvegardes.
- **E07-REQ-69 — Récupération par la clé :** WHEN un Appareil sans compte saisit la clé d'une licence rattachée, le Service doit relier cet Appareil au compte de la licence.
- **E07-REQ-70 — Conversion de la précommande :** WHEN un Appareil sans compte saisit la clé d'une précommande, le Service doit créer un compte dont la licence est « active », sans essai.
- **E07-REQ-71 — Clé sur un compte existant :** WHEN un Appareil relié ou une session web saisit la clé d'une licence non rattachée, le Service doit la rattacher au compte comme « active ».
- **E07-REQ-72 — Clé d'un autre compte :** IF un Appareil relié saisit la clé d'une licence rattachée à un autre compte, THEN le Service doit refuser avec un code stable. `[HYPOTHÈSE]`
- **E07-REQ-73 — Clé normalisée :** Le Service doit lire une clé de licence sans tenir compte des espaces, des tirets ni de la casse.
- **E07-REQ-74 — Clé inconnue :** IF une clé de licence n'est pas reconnue, THEN le Service doit la refuser avec un code stable.
- **E07-REQ-75 — Saisies de clé limitées :** IF une adresse IP dépasse 10 clés fausses en une heure, THEN le Service doit refuser ses saisies de clé pendant une heure. `[HYPOTHÈSE : seuils]`
- **E07-REQ-76 — Formulaires protégés :** IF un formulaire de l'espace compte arrive sans jeton anti-falsification valide, THEN le Service doit le refuser.
- **E07-REQ-77 — Espace compte en trois langues :** L'espace compte doit présenter chaque texte en anglais, en français et en espagnol.
- **E07-REQ-78 (OKR-2) — Compteur des conversions :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les précommandes converties en licences actives.
- **E07-REQ-79 — Clé et lien par le Démon :** Le Démon doit offrir la saisie d'une clé de licence et le lien d'accès à l'espace compte par son API locale et une sous-commande.

Mesure, ajoutée après les quatre groupes pour garder les identifiants :

- **E07-REQ-80 (OKR-5) — Durée d'appairage :** WHEN un appairage aboutit, le Démon doit enregistrer en horloge monotone la durée entre l'affichage du code et la réception du jeton. `[HYPOTHÈSE : part de l'appairage dans la première synchro mesurée par E04 ; envoi seulement avec l'accord du joueur, INV-19]`

## Story Coverage Matrix

Ordre de construction : 7.1, 7.2, 7.4, 7.3.

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants | OKRs Moved |
| --- | --- | --- | --- | --- |
| **7.1** | Le premier appareil crée le compte, les suivants le rejoignent par un code ; liste, nom et retrait des Appareils | E07-REQ-01 à E07-REQ-19, E07-REQ-80 | INV-16, INV-20 | OKR-5 (durée d'appairage ; mesure de bout en bout par E04) |
| **7.2** | La licence se vérifie hors ligne et ne prend jamais les sauvegardes en otage : essai, jeton signé de 30 jours, trois Appareils, suspension de l'envoi seulement, export | E07-REQ-20 à E07-REQ-43 | INV-3, INV-15, INV-16 | — |
| **7.4** | Un acheteur paie sa licence ou l'option à l'année chez le marchand, derrière une interface de fournisseur vérifiée avec un faux fournisseur | E07-REQ-44 à E07-REQ-60 | INV-13, INV-16 | OKR-7 |
| **7.3** | Le joueur gère son compte sur le web, le retrouve sur un appareil neuf par la clé de licence et convertit sa précommande | E07-REQ-61 à E07-REQ-79 | INV-13, INV-15, INV-20 | OKR-2 |

## Done when

- Dans l'intégration continue, deux Démons simulés : le premier crée le compte sans saisie, le second le rejoint par un Code d'appairage, et une sauvegarde passe de l'un à l'autre (INV-20).
- Dans l'intégration continue, un jeton expiré, invalide ou d'essai terminé suspend l'envoi et laisse récupération, restauration de l'historique et export ; aucune Version locale n'est perdue (INV-3, INV-15, AD-15).
- Dans l'intégration continue, avec le faux fournisseur et des webhooks signés par un secret de test : un achat active la licence sur trois Appareils, un quatrième s'appaire sans droit d'envoi, un remboursement suspend l'envoi (OKR-7).
- Dans l'intégration continue, un Appareil neuf retrouve le compte par la clé de licence, et la clé d'une précommande crée un compte à licence active (OKR-2).
- Après la porte 1, à la main : l'utilisateur branche les clés du mode test de Paddle, et un achat de test active la licence de bout en bout (PRD, Fait quand).

## Boundaries

- Non-goal : connexion par code e-mail, écartée au MVP `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-26 : remplace « entre seulement si OQ-26 retient un relais »]` ; un relais d'e-mail sera choisi au lancement, pour l'annonce seulement.
- Non-goal : mot de passe SyncSave (INV-20).
- Non-goal : offre « à vie » et vente en boutique d'applications au MVP `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1, OQ-3]`.
- Non-goal : ouverture des comptes Paddle et Polar, configuration des produits chez le marchand et clés réelles : actes de l'utilisateur (porte 1) ; aucune story ne les présume.
- Non-goal : écrans de compte du bureau, de Decky et des consoles (E04, E05, E06) ; ils consomment l'API locale construite ici.
- Non-goal : plafond de 1 Gio, élagage et suppression à 90 jours de l'option hébergée (E09) ; ici seulement l'achat et la fin de l'option.
- Touch point : précommande payée et compteur des précommandes par formule — produits par la story 1.2 (E01-REQ-21, E01-REQ-26) ; la story 7.4 construit d'abord l'interface de fournisseur que 1.2 réutilise ; owner : epic-page-et-precommandes.
- Touch point : connexion du stockage du joueur dans l'espace compte — owner : epic-stockage-du-joueur.
- Touch point : compte, code d'appairage et espace compte web — produits ici, consommés par E04, E06, E08 et E10 ; la fin de l'option à l'année est consommée par E09. L'appairage remplace l'enrôlement provisoire de E02 (E02-REQ-18) pour les joueurs.
- Touch point : paire de clés de signature de licence de production et clé publique embarquée dans les clients distribués ; owner : epic-application-de-bureau (distribution signée, AD-24).

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E07 ; Noms partagés et coutures (états de licence) ; Périmètre (Connexion et récupération du compte ; Prix, formules et vente) ; Parcours UJ-1, UJ-3, UJ-5, UJ-8
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-14, AD-15, AD-16, AD-22, AD-23 ; Index des contrats (jeton de licence) ; Monorepo
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-de-licence
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-de-composants
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-10--essai-terminé--récupérer-ses-sauvegardes
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Produit et vente ; Ce qui reste à l'utilisateur

## Notes

- Open question: OQ-1 prix et essai, OQ-3 canaux de vente, OQ-26 connexion et récupération, OQ-30 validité hors ligne (30 jours proposés) — à trancher par l'utilisateur avant E07. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-1, licence 12 €, précommande 9 € remboursable jusqu'à la livraison, option hébergée 12 € par an, essai de 14 jours, pas d'offre « à vie » ; OQ-3, vente directe sur le site, pas de boutique d'applications, plugin Decky gratuit ; OQ-26, clé de licence et code d'appairage, aucun mot de passe ni e-mail ; OQ-30, 30 jours. Restent à l'utilisateur : l'ouverture des comptes Paddle et Polar à son nom et l'identité de l'éditeur (OQ-31).
- Source conflict: L'UX (ECR-10, ECR-21) connecte un autre PC par e-mail ; le PRD v1.6 retient le code d'appairage et la clé de licence, sans e-mail. Le PRD l'emporte tant qu'OQ-26 reste ouverte. → Résolu le 2026-12-07 : l'UX v1.1.0 suit le PRD (clé de licence et code d'appairage ; variante e-mail gardée si OQ-26 la retient). → Mis à jour le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-26 écarte la variante e-mail ; l'UX v1.2.0 l'a retirée.
- Open question: Recommandation : John (`prd-epic`) dans un chat neuf une fois OQ-26 tranchée ; Sally (`ux-epic`) pour l'espace compte web ECR-06. → OQ-26 tranchée le 2026-12-07 : la recommandation s'applique à l'ouverture de E07. → Mis à jour le 2026-12-08 : voir la décision suivante.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0, arch-spine v1.2.0 (AD-14, AD-15) et UX v1.2.0 : prix, deux formules au même prix pour tous, Paddle en principal et Polar en secours, clé de licence et code d'appairage sans e-mail, licence hors ligne de 30 jours.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Porte d'epic levée : `after: [epic-synchro-switch-sur-pc]` devient `after: []`. La seule story restante de E02, la 2.4 (déploiement sur roketlab), attend un domaine que seul l'utilisateur peut choisir (OQ-4), alors que la 7.1 n'a besoin que du Démon et de la reprise sur un second appareil, construits par la story 2.3. Les dépendances restent au niveau des stories (7.1 après « 2.3 »).
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Pas de `prd-epic` : le PRD (E07, Noms partagés, INV-15, INV-16, INV-20), le registre du 2026-12-07, AD-14 à AD-16 et l'UX (ECR-06, ECR-10, ECR-27, États de licence, Modèles de composants) fixent le fonctionnement et les cas d'échec ; les trous restants sont des `[HYPOTHÈSE]` listées ici. Recommandations non bloquantes, en chat neuf : Sally (`ux-epic` E07) pour les textes des variantes Remboursée et Non vérifiable d'ECR-27 et la mise en page d'ECR-06 ; Winston (`arch-epic` E07) pour les colonnes, les routes `/v1` et le format du jeton. Sans elles, la story 7.3 suit ECR-06 et DESIGN.md, et les builders fixent les charges utiles dans `contracts/`.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupage pour une V1 prête sans l'utilisateur : l'ancienne 7.2 mêlait la licence et le paiement chez Paddle, qui attend la story 1.2 et les comptes marchands. La 7.2 garde son id et devient la licence seule (aucun compte marchand) ; le paiement prend l'id neuf 4, derrière une interface de fournisseur testée avec un faux fournisseur et des webhooks signés par un secret de test ; la 7.3 garde son id et reçoit aussi la conversion des précommandes, qui partage la saisie de la clé avec la récupération. Ordre : 7.1, 7.2, 7.4, 7.3. La 7.2 garde son id parce que la 9.2 l'attend pour les droits de l'option hébergée, portés par le jeton.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Les stories gardent `hitl: false` et aucun `plan_checkpoint`, pour se construire sans l'utilisateur. Le seul geste humain, brancher les clés du mode test de Paddle après la porte 1, figure dans le Verify de la 7.4 et dans `Done when`, comme contrôle différé.
- Assumption: L'enrôlement provisoire (`syncsave-server admin enroll`, `syncsave enroll`) reste une commande du fondateur et des tests ; l'appairage devient la seule voie des joueurs. `[HYPOTHÈSE]`
- Assumption: Le plafond de trois Appareils vaut aussi pendant l'essai ; un quatrième Appareil s'appaire sans droit d'envoi et garde la récupération (INV-15), plutôt que d'être refusé. `[HYPOTHÈSE]`
- Assumption: Sans droit d'envoi, le Service accepte encore le choix d'un Conflit et la restauration d'une Version déjà gardée, qui n'apportent aucune donnée nouvelle ; c'est ce qui garde la « restauration de l'historique » d'INV-15. `[HYPOTHÈSE]`
- Assumption: La suspension vise tout envoi de nouvelle Version, automatique ou par « Synchroniser maintenant » ; la Sauvegarde reste « Modifiée localement », et la cause de licence s'expose à part, sans huitième état. `[HYPOTHÈSE]`
- Assumption: Seuils anti-abus (10 saisies fausses par heure et par adresse IP pour les codes et les clés, 5 créations de compte), lien d'accès de 10 minutes et session web de 24 heures. `[HYPOTHÈSE]`
- Assumption: La clé de signature de licence vient d'un secret Docker ; une commande d'administration génère la paire ; la pile de développement et l'intégration continue utilisent une paire de test. `[HYPOTHÈSE]`
- Assumption: Les formats de webhook de Paddle Billing et de Polar sont pris dans leur documentation publique ; l'essai en mode test les confirme après la porte 1. `[HYPOTHÈSE]`
- Open question: Qui émet la clé de licence chez Paddle : le marchand (gestion des clés chez lui, brief QT-10) ou le Service, qui la lui transmet ? L'interface de fournisseur rend la clé dans l'événement de paiement dans les deux cas ; la réponse se lit pendant l'essai en mode test. (story 7.4, avec l'utilisateur après la porte 1)
- Open question: Conditions générales de vente et identité de l'éditeur sur la page d'achat (OQ-31) : la page garde un emplacement marqué, sans ouverture publique de la vente avant la réponse. (utilisateur, ne bloque pas la construction)
