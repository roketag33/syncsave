---
id: 3
type: story
title: "Le joueur gère son compte sur le web et le retrouve sur un appareil neuf"
parent: epic-comptes-appareils-licences
covers: [E07-REQ-61, E07-REQ-62, E07-REQ-63, E07-REQ-64, E07-REQ-65, E07-REQ-66, E07-REQ-67, E07-REQ-68, E07-REQ-69, E07-REQ-70, E07-REQ-71, E07-REQ-72, E07-REQ-73, E07-REQ-74, E07-REQ-75, E07-REQ-76, E07-REQ-77, E07-REQ-78, E07-REQ-79]
okrs: [OKR-2]
invariants: [INV-13, INV-15, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
after: [4]
refined: true
hitl: false
risk: medium
---

# Le joueur gère son compte sur le web et le retrouve sur un appareil neuf

## Description

L'espace compte web (ECR-06), ouvert par un lien à usage unique venu d'un Appareil relié ou par la clé de licence, montre la licence, l'essai, l'option hébergée et les Appareils, accepte un Code d'appairage et une clé, et rend l'export de toutes les sauvegardes ; sur un Appareil neuf, la clé de licence retrouve le compte de l'acheteur ou convertit une précommande en licence active, sans essai (AD-14, UJ-5, PARC-01). Le tout en anglais, français et espagnol, sans mot de passe ni e-mail. Les clés viennent du fournisseur, par la story 7.4, et du faux fournisseur dans l'intégration continue. Personne n'intervient.

## Requirements

- **E07-REQ-61 — Lien d'accès :** WHEN le joueur demande l'espace compte sur un Appareil relié, le Démon doit afficher un lien d'accès à usage unique, valable 10 minutes.
- **E07-REQ-62 — Session par le lien :** WHEN un navigateur ouvre un lien d'accès valide, le Service doit ouvrir une session web sur le compte de l'Appareil émetteur.
- **E07-REQ-63 — Session par la clé :** WHEN un navigateur saisit la clé d'une licence rattachée, le Service doit ouvrir une session web sur le compte de cette licence.
- **E07-REQ-64 — Durée de session :** IF une session web a plus de 24 heures, THEN le Service doit la fermer.
- **E07-REQ-65 — Licence affichée :** L'espace compte doit afficher l'état de la licence, les jours d'essai restants et la fin de l'option hébergée, comptés par le Service.
- **E07-REQ-66 — Appareils sur le web :** L'espace compte doit lister les Appareils du compte et permettre de renommer ou de retirer chacun.
- **E07-REQ-67 — Code saisi sur le web :** WHEN le joueur saisit un Code d'appairage valide dans l'espace compte, le Service doit relier l'Appareil qui l'affiche à ce compte.
- **E07-REQ-68 — Export sur le web :** WHEN le joueur lance l'export dans l'espace compte, le Service doit rendre une archive des Têtes de toutes ses Sauvegardes.
- **E07-REQ-69 — Récupération par la clé :** WHEN un Appareil sans compte saisit la clé d'une licence rattachée, le Service doit relier cet Appareil au compte de la licence.
- **E07-REQ-70 — Conversion de la précommande :** WHEN un Appareil sans compte saisit la clé d'une précommande, le Service doit créer un compte dont la licence est « active », sans essai.
- **E07-REQ-71 — Clé sur un compte existant :** WHEN un Appareil relié ou une session web saisit la clé d'une licence non rattachée, le Service doit la rattacher au compte comme « active ».
- **E07-REQ-72 — Clé d'un autre compte :** IF un Appareil relié saisit la clé d'une licence rattachée à un autre compte, THEN le Service doit refuser avec un code stable.
- **E07-REQ-73 — Clé normalisée :** Le Service doit lire une clé de licence sans tenir compte des espaces, des tirets ni de la casse.
- **E07-REQ-74 — Clé inconnue :** IF une clé de licence n'est pas reconnue, THEN le Service doit la refuser avec un code stable.
- **E07-REQ-75 — Saisies de clé limitées :** IF une adresse IP dépasse 10 clés fausses en une heure, THEN le Service doit refuser ses saisies de clé pendant une heure.
- **E07-REQ-76 — Formulaires protégés :** IF un formulaire de l'espace compte arrive sans jeton anti-falsification valide, THEN le Service doit le refuser.
- **E07-REQ-77 — Espace compte en trois langues :** L'espace compte doit présenter chaque texte en anglais, en français et en espagnol.
- **E07-REQ-78 (OKR-2) — Compteur des conversions :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les précommandes converties en licences actives.
- **E07-REQ-79 — Clé et lien par le Démon :** Le Démon doit offrir la saisie d'une clé de licence et le lien d'accès à l'espace compte par son API locale et une sous-commande.

Critères propres à la story :

- Le cookie de session doit être `HttpOnly`, `Secure` hors développement et `SameSite=Strict` ; le Service garde seulement l'empreinte de la session et du lien d'accès.
- Le lien d'accès ne doit porter ni l'identifiant du Joueur ni aucune donnée personnelle (AD-14).
- L'espace compte et l'export restent ouverts quand la licence est terminée, remboursée ou non vérifiable (INV-15).
- Un Appareil qui rejoint par la clé compte dans le plafond de trois de la story 7.2.
- Les textes passent par `i18n/{en,fr,es}`, avec la clé `licence.key_invalid` de l'UX pour une clé inconnue ; l'intégration continue échoue si une clé manque (AD-22).

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues), `INV-15` (licence jamais otage), `INV-20` (aucun mot de passe SyncSave).
- Must not change : l'appairage, la liste et le retrait des Appareils réutilisent les règles et les routes de la story 7.1 ; le droit d'envoi suit la story 7.2.
- Hors de cette story : connexion du stockage du joueur dans l'espace compte (E08) ; écrans de saisie de la clé du bureau, de Decky et des consoles (E04 à E06) ; achat (7.4).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E07-REQ-61, E07-REQ-62, E07-REQ-79 | `syncsave account web` puis ouverture du lien ; seconde ouverture du même lien | session ouverte sur le bon compte ; seconde ouverture refusée ; lien refusé après 10 min | test HTTP, horloge simulée |
| E07-REQ-63 | clé d'une licence rattachée saisie dans le navigateur | session ouverte sur le compte de la licence | test HTTP |
| E07-REQ-64 | requête avec une session de 24 h 1 min | session fermée, retour à l'entrée | test HTTP, horloge simulée |
| E07-REQ-65 | compte en essai depuis 3 jours avec option hébergée | « 11 jours d'essai restants » et fin de l'option, à l'heure du Service | test HTTP |
| E07-REQ-66 | renommer puis retirer un Appareil dans l'espace compte | nouveau nom présenté ; jeton révoqué ; Sauvegardes et Versions intactes | test de bout en bout |
| E07-REQ-67 | code affiché par un Démon neuf, saisi dans l'espace compte | le Démon rejoint le compte | test de bout en bout |
| E07-REQ-68 | export lancé dans l'espace compte, licence remboursée | archive avec la Tête de chaque Sauvegarde | test HTTP |
| E07-REQ-69 | Démon neuf : `syncsave account key` avec la clé d'une licence rattachée | le Démon rejoint le compte et récupère ses Sauvegardes | test de bout en bout, faux fournisseur |
| E07-REQ-70 | Démon neuf : clé d'une précommande | compte créé, licence « active », aucun essai | test de bout en bout, faux fournisseur |
| E07-REQ-71 | compte en essai : clé d'une licence non rattachée | licence du compte « active » | test d'intégration |
| E07-REQ-72 | Appareil relié : clé rattachée à un autre compte | refus, code stable ; aucun compte changé | test négatif |
| E07-REQ-73, E07-REQ-74 | clé saisie en minuscules avec espaces et tirets ; puis clé inventée | première acceptée ; seconde refusée, message `licence.key_invalid` dans la langue choisie | test d'intégration |
| E07-REQ-75 | 11 clés fausses depuis une même adresse IP en une heure | 11e refusée, acceptée après une heure | test d'intégration, horloge simulée |
| E07-REQ-76 | formulaire de retrait sans jeton anti-falsification | refus ; Appareil toujours actif | test négatif HTTP |
| E07-REQ-77 | espace compte en `/en`, `/fr`, `/es` | chaque texte dans la langue demandée | test HTTP et contrôle i18n de la CI |
| E07-REQ-78 (OKR-2) | `syncsave-server admin stats` après deux conversions | deux précommandes converties | test de la commande |

Verify: Dans GitHub Actions, avec le faux fournisseur : un Démon neuf saisit la clé d'une licence rattachée par `syncsave account key` et récupère les Sauvegardes du compte ; un autre Démon neuf saisit la clé d'une précommande et obtient un compte à licence active, sans essai ; dans l'espace compte ouvert par `syncsave account web`, un Appareil est renommé puis retiré sans perte de sauvegarde, en anglais, français et espagnol.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-comptes-appareils-licences/epic-comptes-appareils-licences.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-14, AD-15, AD-22, AD-23)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-de-licence
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-de-composants
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-01--découvrir-sinscrire-précommander
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Périmètre (Espace compte web ; Connexion et récupération du compte) ; Parcours UJ-5

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Reçoit la conversion des précommandes (saisie de la clé partagée avec la récupération) ; attend la story 7.4, qui enregistre les clés venues du fournisseur.
- Assumption: Lien d'accès de 10 minutes et session web de 24 heures ; la session web ne compte pas parmi les trois Appareils (AD-14). `[HYPOTHÈSE]`
- Assumption: Une clé rattachée à un autre compte est refusée sur un Appareil déjà relié ; sur un Appareil sans compte, elle retrouve ce compte (E07-REQ-69). `[HYPOTHÈSE]`
- Assumption: Sans `ux-epic` pour E07, l'espace compte suit ECR-06, les Modèles de composants (Code d'appairage, Clé de licence) et DESIGN.md ; les variantes Remboursée et Non vérifiable d'ECR-27 restent aux surfaces de E04 à E06. `[HYPOTHÈSE]`
