---
id: 2
type: story
title: "La licence se vérifie hors ligne et ne prend jamais les sauvegardes en otage"
parent: epic-comptes-appareils-licences
covers: [E07-REQ-20, E07-REQ-21, E07-REQ-22, E07-REQ-23, E07-REQ-24, E07-REQ-25, E07-REQ-26, E07-REQ-27, E07-REQ-28, E07-REQ-29, E07-REQ-30, E07-REQ-31, E07-REQ-32, E07-REQ-33, E07-REQ-34, E07-REQ-35, E07-REQ-36, E07-REQ-37, E07-REQ-38, E07-REQ-39, E07-REQ-40, E07-REQ-41, E07-REQ-42, E07-REQ-43]
okrs: []
invariants: [INV-3, INV-15, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
after: [1]
refined: true
hitl: false
risk: high
---

# La licence se vérifie hors ligne et ne prend jamais les sauvegardes en otage

## Description

Le Service tient l'essai de 14 jours et les cinq états de licence, et remet à chaque Appareil actif, trois au plus par compte, un jeton signé en Ed25519, valable 30 jours, que le Démon vérifie hors ligne avec l'heure bornée d'AD-16 ; sans licence valable, seul l'envoi de nouvelles Versions s'arrête, jamais la récupération, la restauration ni l'export (INV-15, AD-15). Aucun compte marchand n'est nécessaire : une commande d'administration fait avancer la licence pour le support et les tests, et le paiement arrive avec la story 7.4. Personne n'intervient.

## Requirements

- **E07-REQ-20 — États de licence :** Le Service doit tenir chaque licence dans un des cinq états du diagramme de licence du PRD.
- **E07-REQ-21 — Fin de l'essai :** WHEN 14 jours ont passé depuis le début de l'essai, à l'horloge du Service, le Service doit passer la licence à « essai terminé ».
- **E07-REQ-22 — Jeton de licence :** WHEN un Appareil actif se synchronise en ligne, le Service doit lui émettre un jeton de licence signé en Ed25519.
- **E07-REQ-23 — Contenu du jeton :** Le jeton de licence doit porter le Joueur, l'Appareil, les droits, l'heure d'émission et la fin de validité, posées par le Service.
- **E07-REQ-24 — Trente jours :** Le Service doit fixer la fin de validité du jeton de licence à 30 jours après son émission.
- **E07-REQ-25 — Jeton d'essai :** IF la licence est en essai, THEN le Service doit borner la fin du droit d'envoi du jeton à la fin de l'essai.
- **E07-REQ-26 — Vérification hors ligne :** Le Démon doit vérifier le jeton de licence avec la clé publique embarquée, sans appel réseau.
- **E07-REQ-27 — Heure bornée :** WHEN le Démon lit la fin de validité du jeton, il doit retenir la plus grande de trois heures : système, construction du binaire, dernière heure du Service vue.
- **E07-REQ-28 — Heure bornée confinée :** Le Démon ne doit fonder sur l'heure bornée aucune décision, aucun tri ni aucune mesure d'une Sauvegarde ou d'une Version.
- **E07-REQ-29 — Renouvellement :** WHEN le Démon se synchronise en ligne, il doit remplacer son jeton de licence par celui que le Service émet.
- **E07-REQ-30 — Suspension :** IF le jeton de licence est expiré, invalide ou sans droit d'envoi, THEN le Démon doit suspendre l'envoi des nouvelles Versions.
- **E07-REQ-31 — Récupération gardée :** WHILE l'envoi est suspendu pour la licence, le Démon doit garder la récupération, la restauration de l'historique et l'export.
- **E07-REQ-32 — Version locale gardée :** WHILE l'envoi est suspendu pour la licence, le Démon doit garder en place chaque Version locale non envoyée.
- **E07-REQ-33 — Rien supprimé :** Le Démon ne doit supprimer aucune Sauvegarde ni aucune Version pour une raison de licence.
- **E07-REQ-34 — Cause exposée :** WHILE l'envoi est suspendu pour la licence, le Démon doit exposer par son API locale un code stable qui en donne la cause.
- **E07-REQ-35 — Refus au Service :** IF la licence ne donne pas le droit d'envoi à l'horloge du Service, THEN le Service doit refuser toute nouvelle Version avec un code stable.
- **E07-REQ-36 — Restauration sans licence :** WHILE la licence refuse l'envoi, le Service doit accepter la récupération, le choix d'un Conflit et la restauration d'une Version gardée.
- **E07-REQ-37 — Trois Appareils :** Le Service doit donner le droit d'envoi à trois Appareils actifs au plus par compte, sessions web non comptées.
- **E07-REQ-38 — Appareil hors plafond :** IF un compte a déjà trois Appareils avec droit d'envoi, THEN le Service doit appairer l'Appareil suivant sans droit d'envoi.
- **E07-REQ-39 — Export par le Démon :** WHEN le joueur lance l'export sur un Appareil, le Démon doit écrire la Tête de chaque Sauvegarde du compte dans le dossier choisi.
- **E07-REQ-40 — Droit de l'option :** Le Service doit porter dans les droits du jeton la fin de l'option hébergée, posée par son horloge.
- **E07-REQ-41 — Licence par l'administration :** WHEN le fondateur lance la commande d'administration de licence, le Service doit passer la licence d'un Joueur à l'état demandé.
- **E07-REQ-42 — Joueurs existants :** WHEN la migration des licences s'applique, le Service doit placer chaque Joueur existant en essai, daté de la migration.
- **E07-REQ-43 — Clé de signature :** IF aucune clé de signature de licence n'est configurée, THEN le Service doit refuser de démarrer.

Critères propres à la story :

- Le format du jeton, sa signature et des vecteurs de test doivent être décrits dans `contracts/licence/licence-token.md` (Index des contrats de l'arch-spine).
- Une commande d'administration doit générer une paire de clés de signature ; la clé privée vient d'un secret Docker ou d'un fichier monté, jamais de l'image ni de Git ; `deploy/roketlab/.env.example` et la pile de développement en nomment l'emplacement.
- Un Appareil retiré par la story 7.1 libère sa place dans le plafond de trois.
- Les migrations restent numérotées et additives (Conventions de cohérence).

## Invariants & Boundaries

- Binding invariants : `INV-3` (jamais d'écrasement non envoyé), `INV-15` (licence jamais otage), `INV-16` (aucune horloge d'appareil ; seule exception admise : la fin de validité du jeton, par l'heure bornée).
- Must not change : les sept états d'une Sauvegarde restent les seuls états affichés ; une Sauvegarde suspendue reste « Modifiée localement », et la cause de licence s'expose à part ; le moteur de synchro ne lit jamais l'heure bornée.
- Hors de cette story : paiement et webhooks (7.4) ; écrans ECR-27 (E04 à E06) ; plafond de 1 Gio et suppression à 90 jours de l'option hébergée (E09).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E07-REQ-20, E07-REQ-21 | horloge du Service avancée de 14 jours après la création du compte | licence « essai terminé » | test d'intégration, horloge du Service simulée |
| E07-REQ-22 à E07-REQ-25 | synchro en ligne d'un Appareil en essai, puis d'un compte actif | jeton signé, champs posés par le Service, fin à J+30 ; en essai, droit d'envoi borné à la fin de l'essai | test d'intégration et vecteurs de `contracts/licence/licence-token.md` |
| E07-REQ-26 | Démon hors réseau avec un jeton valide, puis avec un jeton à signature altérée | envoi permis, puis envoi suspendu ; aucun appel réseau pour vérifier | test unitaire du Démon |
| E07-REQ-27, E07-REQ-28 | heure système en 1970, jeton émis la veille selon le Service | le Démon retient la dernière heure du Service vue ; aucun tri ni aucune décision de synchro ne change | test unitaire du Démon |
| E07-REQ-29 | deux synchros en ligne à un jour d'intervalle | le jeton gardé est le plus récent | test d'intégration |
| E07-REQ-30 à E07-REQ-34 | jeton expiré depuis 31 jours hors ligne, sauvegarde modifiée, puis `syncsave sync` | aucune Version envoyée ; Version locale intacte ; état « Modifiée localement » ; cause de licence lisible par l'API locale ; `syncsave prepare`, `syncsave restore` et `syncsave export` réussissent | test de bout en bout à deux Démons simulés |
| E07-REQ-35, E07-REQ-36 | licence « remboursée » par la commande d'administration, puis envoi, choix d'un Conflit et restauration | nouvelle Version refusée avec un code stable ; choix et restauration acceptés ; récupération possible | test d'intégration API |
| E07-REQ-37, E07-REQ-38 | quatre Appareils appairés à un compte actif | trois avec droit d'envoi ; le quatrième appairé, sans droit d'envoi, récupère ; après le retrait d'un des trois, il gagne le droit d'envoi à sa synchro suivante | test d'intégration |
| E07-REQ-39 | `syncsave export --out <dossier>` | la Tête de chaque Sauvegarde du compte écrite dans le dossier | test d'intégration |
| E07-REQ-40 | option hébergée fixée par la commande d'administration | sa fin figure dans les droits du jeton | test d'intégration |
| E07-REQ-41 | `syncsave-server admin licence set --player <uuid> --state active` | licence active ; le jeton suivant donne le droit d'envoi | test de la commande |
| E07-REQ-42 | base avec des Joueurs de E02, puis migration | chaque Joueur en essai, début daté de la migration | test de migration |
| E07-REQ-43 | Service lancé sans clé de signature | refus de démarrer, message qui nomme la variable attendue | test du binaire du Service |

Verify: Dans GitHub Actions, horloge du Service simulée : un compte passe la fin de l'essai, puis un Démon reste plus de 30 jours hors ligne ; dans les deux cas une sauvegarde modifiée n'est pas envoyée et reste intacte, tandis que `syncsave prepare`, `syncsave restore` et `syncsave export` réussissent ; un quatrième Appareil s'appaire sans droit d'envoi.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-comptes-appareils-licences/epic-comptes-appareils-licences.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15, AD-16, AD-23 ; Index des contrats, jeton de licence ; Conventions de cohérence)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-de-licence
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-10--essai-terminé--récupérer-ses-sauvegardes
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Invariants (INV-15, INV-16) ; Noms partagés et coutures (états d'une licence)

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-1, OQ-3, OQ-30 : prix et essai, canaux de vente, validité hors ligne de la licence. » résolue : licence 12 €, précommande 9 €, option hébergée 12 € par an, essai de 14 jours ; vente directe sur le site, pas de boutique d'applications ; 30 jours hors ligne.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupée : la licence seule, sans compte marchand ; le paiement passe à la story 7.4 ; plus d'attente sur la story 1.2.
- Assumption: La suspension vise tout envoi de nouvelle Version, automatique ou par « Synchroniser maintenant ». `[HYPOTHÈSE]`
- Assumption: Le plafond de trois Appareils vaut aussi pendant l'essai ; un quatrième s'appaire sans droit d'envoi plutôt que d'être refusé, pour garder la récupération (INV-15). `[HYPOTHÈSE]`
- Assumption: Sans droit d'envoi, le choix d'un Conflit et la restauration d'une Version gardée restent permis : ils n'apportent aucune donnée nouvelle. `[HYPOTHÈSE]`
- Assumption: En essai, la fin du droit d'envoi suit la fin de l'essai ; le jeton garde sa validité de 30 jours pour la récupération. `[HYPOTHÈSE]`
- Assumption: Une seule clé de signature au MVP ; la rotation viendra plus tard. La paire de production et la clé publique des clients distribués relèvent de la distribution signée (E04, AD-24). `[HYPOTHÈSE]`
- Contrôle en plus (risque élevé) : un test vérifie qu'aucune ligne du moteur de synchro (`internal/core/engine`) n'appelle l'heure bornée ni l'heure système.
