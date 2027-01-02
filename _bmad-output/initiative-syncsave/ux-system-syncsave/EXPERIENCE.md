---
name: "SyncSave (nom de travail)"
version: 1.2.0
status: draft
updated: 2026-12-07
sources:
  - ../decisions-deleguees-2026-12-07.md
  - ../prd-syncsave/prd-syncsave.md
  - ../brief-syncsave/brief-syncsave.md
  - ../research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md
  - ../contexte-infra-et-usage.md
  - ../../../NOTES-REPRISE.md
---

# EXPERIENCE.md — expérience système (initiative SyncSave)

Contrat de comportement partagé par toutes les surfaces. Les jetons visuels vivent dans [DESIGN.md](DESIGN.md). Les écrans portent des identifiants stables `ECR-nn`, les parcours `PARC-nn`, les règles de conflit `CONF-n`. Ils renvoient aux epics `E01` à `E10`, aux invariants `INV-n` et aux parcours `UJ-n` du [PRD](../prd-syncsave/prd-syncsave.md). Rédigé sans l'utilisateur : chaque choix fait à sa place porte `[HYPOTHÈSE : …]`. Depuis la version 1.2.0, les questions que l'utilisateur a demandé de trancher à sa place le 2026-12-07 portent `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; elles suivent le [registre des décisions déléguées](../decisions-deleguees-2026-12-07.md), et l'utilisateur peut reprendre chacune. Le détail des champs et des textes de chaque écran revient aux runs `ux-epic` de chaque epic ; ce contrat fixe ce qu'ils héritent.

## Fondations

- **Promesse d'expérience.** On lance un jeu sur un appareil et on reprend là où on s'était arrêté sur un autre, sans ouvrir un dossier. L'interface ne se montre que pour deux raisons : un conflit à trancher, un échec à connaître.
- **Surfaces.** Page de présentation web (E01) ; application de bureau Windows et Linux dans la zone de notification (E04, aussi en mode Bureau du Steam Deck) ; plugin Decky en mode Jeu (E05) ; client des consoles portables Linux à firmware alternatif (E06) ; plus tard l'application Android (E10). Un espace compte web minimal sert à la licence, à l'appairage et à l'export (ECR-06, repris par le PRD v1.6 dans le périmètre MVP).
- **Compte sans mot de passe ni e-mail (INV-20).** Le premier appareil crée le compte sans rien saisir ; chaque appareil suivant le rejoint par un code d'appairage ; la clé de licence envoyée par le vendeur retrouve le compte et convertit une précommande. La connexion passe par la clé de licence et le code d'appairage ; ni e-mail ni mot de passe au MVP, et la variante par code e-mail est écartée (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. `{produit}` n'envoie aucun e-mail au MVP ; la seule adresse gardée est celle de la liste d'attente (ECR-02), qui ne sert jamais au compte.
- **Posture de système.** Aucun design system existant. Croissance organique : on n'extrait un composant que lorsqu'il se répète sur deux surfaces. Le bureau utilise une interface web légère (Tauri, piste de la recherche) ; Decky hérite des composants Steam ; la console dessine des écrans texte simples, sans moteur web.
- **Modèle mental à imposer partout.** Le joueur pense en **jeux**, pas en émulateurs ni en fichiers. Une ligne = un jeu, même si sa sauvegarde vit dans Eden et Lichii sur le même PC, ou sur trois appareils. Les appareils et les émulateurs sont des métadonnées de la version, jamais l'axe de navigation principal.
- **Nom provisoire.** Les textes utilisent `{produit}` là où le nom est inévitable, et l'évitent ailleurs (« vos sauvegardes »). Changer le nom ne doit toucher que la table des chaînes (OQ-2).

## Architecture de l'information

| Surface | Écrans | Point d'entrée | Rôle | Epic |
|---|---|---|---|---|
| Page de présentation | ECR-01 à ECR-05 | lien partagé dans une communauté | convaincre, inscrire, précommander, mesurer | E01 |
| Espace compte web | ECR-06 | lien ouvert depuis un appareil relié (bureau, Decky, QR code sur console), ou clé de licence | licence et essai, appareils, saisie d'un code d'appairage, saisie de la clé de licence, stockage, export | E07 |
| Bureau | ECR-10 à ECR-27 | installateur, puis icône de la zone de notification | première synchro, état, conflits, historique, appareils, réglages | E04 (E02, E03, E07, E08, E09) |
| Decky (mode Jeu) | ECR-30 à ECR-35 | menu d'accès rapide (bouton « … ») et lancement d'un jeu | porte avant le jeu, état, conflits à la manette | E05 |
| Console à firmware alternatif | ECR-40 à ECR-46 | application dans le menu Applications du firmware, accroches de lancement et d'extinction | appairage, porte avant le jeu, conflits, envoi à l'extinction | E06 |
| Android (après le MVP) | ECR-50 à ECR-56 | icône de l'application, bouton « Jouer », notification de session | appairage, dossiers autorisés, porte avant le jeu, conflits, historique, réglages | E10 |

```mermaid
flowchart LR
  subgraph WEB[Web]
    ECR01[ECR-01 Page] --> ECR02[ECR-02 Liste d'attente] --> ECR03[ECR-03 Sondage]
    ECR01 --> ECR04[ECR-04 Précommande] --> ECR05[ECR-05 Confirmation]
    ECR06[ECR-06 Compte web]
  end
  subgraph BUREAU[Bureau]
    ECR10[ECR-10 Compte] --> ECR11[ECR-11 Stockage] --> ECR12[ECR-12 Détection] --> ECR13[ECR-13 Résultat]
    ECR13 --> ECR14[ECR-14 Rapprochement] --> ECR15[ECR-15 Premier envoi] --> ECR16[ECR-16 Jeux]
    ECR13 --> ECR15
    ECR16 --> ECR17[ECR-17 Détail et historique] --> ECR20[ECR-20 Restauration]
    ECR16 --> ECR19[ECR-19 Conflits] --> ECR18[ECR-18 Conflit]
    ECR16 --> ECR21[ECR-21 Appareils]
    ECR16 --> ECR24[ECR-24 Problèmes]
    ECR16 --> ECR26[ECR-26 Réglages]
    ECR22[ECR-22 Zone de notification] --> ECR29[ECR-29 Qui joue ?] --> ECR16
  end
  subgraph DECK[Decky]
    ECR30[ECR-30 Panneau] --> ECR33[ECR-33 Conflit]
    ECR30 --> ECR34[ECR-34 Historique]
    ECR30 --> ECR31[ECR-31 Appairage]
    ECR32[ECR-32 Porte de lancement] --> ECR33
  end
  subgraph CFW[Console]
    ECR40[ECR-40 Appairage] --> ECR41[ECR-41 Accueil] --> ECR44[ECR-44 Détail]
    ECR42[ECR-42 Porte de lancement] --> ECR43[ECR-43 Conflit]
    ECR41 --> ECR43
    ECR45[ECR-45 Extinction]
  end
  ECR21 -. saisie du code .- ECR40
  ECR21 -. saisie du code .- ECR10
  ECR06 -. saisie du code .- ECR40
  ECR06 -. saisie du code .- ECR31
```

**Règles de navigation.**
- Bureau : quatre onglets fixes (Jeux, Appareils, Historique, Réglages). Les bandeaux « À trancher » et « Problèmes » s'affichent au-dessus des onglets quand ils existent. Une seule modale à la fois.
- Decky : profondeur maximale de deux niveaux sous le panneau ; B revient toujours d'un niveau.
- Console : profondeur maximale de deux niveaux ; B revient toujours d'un niveau ; Menu ou Start quitte l'application `[HYPOTHÈSE : selon la convention du firmware]`.
- Toute surface ouvre directement un conflit en attente quand le joueur lance le jeu concerné (porte de lancement).

## Voix et ton

Microcopie de l'interface. Le discours persuasif de la page vit dans [Page de présentation](#page-de-présentation-e01).

- **Calme et factuel.** On dit ce qui se passe et ce que le joueur peut faire. Pas d'alarme, pas d'enthousiasme forcé.
- **Rassurer par des faits.** « Les deux versions sont à l'abri », pas « Ne vous inquiétez pas ».
- **Mots de joueur.** Joueur, sauvegarde, progression, appareil, jeu. Une progression se dit « sauvegarde », pas « partie » ; une personne se dit « joueur », pas « profil » (bureau, 2027-01-01). Jamais : fichier, empreinte, hash, 409, conflit de synchronisation, serveur, upload, ROM.
- **Jamais de reproche.** Le joueur n'a rien « mal fait » en jouant hors ligne.
- **Court.** Une idée par phrase ; 2 phrases au plus dans un toast ; 3 dans une modale.
- **Registre.** Français au vouvoiement ; espagnol neutre au tutoiement, sans « vosotros » (UXQ-1) `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; anglais direct à la deuxième personne. Vaut pour toutes les surfaces, page comprise.

| Faire | Éviter |
|---|---|
| « Deux versions de {jeu}. Les deux sont à l'abri. » | « Conflit de synchronisation détecté ! » |
| « Votre sauvegarde locale n'a pas été modifiée. » | « Erreur 409 : version obsolète. » |
| « Hors ligne : le jeu démarre avec la sauvegarde de cet appareil. » | « Impossible de joindre le serveur. » |
| « Version de Steam Deck reprise. L'autre est dans l'historique. » | « Opération réussie ✓ » |
| « Eden et Lichii garderont la même sauvegarde. » | « Les liaisons locales ont été fusionnées. » |

**Chaînes clés (INV-13).** Chaque texte présenté au joueur existe en anglais, français et espagnol. La langue suit celle du système, modifiable dans les réglages de chaque surface. Les variables entre accolades ne se traduisent pas. Table de référence pour les runs `ux-epic` :

| Clé | Français | English | Español |
|---|---|---|---|
| `state.ok` | À jour | Up to date | Al día |
| `state.to_upload` | À envoyer | Waiting to upload | Pendiente de subir |
| `state.to_download` | Nouvelle version à récupérer | New version to download | Nueva versión por descargar |
| `state.conflict` | À trancher | Needs your choice | Elige una versión |
| `state.failed` | Échec de la synchro | Sync failed | Error de sincronización |
| `state.unverified` | Non vérifiée (hors ligne) | Not checked (offline) | Sin comprobar (sin conexión) |
| `state.pending_offline` | Envoi en attente | Upload pending | Subida pendiente |
| `state.syncing` | Synchro en cours… | Syncing… | Sincronizando… |
| `gate.fetching` | Récupération de votre sauvegarde… | Getting your latest save… | Obteniendo tu última partida guardada… |
| `gate.ready` | Sauvegarde à jour. Bonne partie ! | Your save is up to date. Have fun! | Partida al día. ¡A jugar! |
| `gate.offline` | Hors ligne : impossible de vérifier votre sauvegarde. Le jeu démarre avec celle de cet appareil. | Offline: couldn't check your save. The game will start with this device's save. | Sin conexión: no se pudo comprobar tu partida. El juego se iniciará con la de este dispositivo. |
| `conflict.title` | Deux versions de {jeu} | Two versions of {game} | Dos versiones de {juego} |
| `conflict.body` | Vous avez joué sur deux appareils sans synchro entre les deux. Les deux versions sont à l'abri. Choisissez celle à reprendre. | You played on two devices without syncing in between. Both versions are safe. Choose the one to continue. | Jugaste en dos dispositivos sin sincronizar entre medias. Las dos versiones están a salvo. Elige con cuál seguir. |
| `conflict.reassure` | L'autre version restera dans l'historique. Rien n'est supprimé. | The other version stays in your history. Nothing is deleted. | La otra versión se quedará en el historial. No se borra nada. |
| `conflict.this_device` | Sur cet appareil | On this device | En este dispositivo |
| `conflict.from_device` | Depuis {appareil} | From {device} | Desde {dispositivo} |
| `conflict.session` | Dernière session : {durée} | Last session: {duration} | Última sesión: {duración} |
| `conflict.clock_warning` | Date donnée par l'appareil, horloge peu fiable | Date from the device, clock may be wrong | Fecha del dispositivo, el reloj puede fallar |
| `conflict.continue` | Reprendre cette version | Continue with this version | Seguir con esta versión |
| `conflict.later` | Plus tard : jouer avec celle de cet appareil | Later: play with this device's save | Más tarde: jugar con la de este dispositivo |
| `conflict.hold` | Maintenez A pour confirmer | Hold A to confirm | Mantén A para confirmar |
| `conflict.done` | Version de {appareil} reprise. L'autre est dans l'historique. | Continuing with {device}'s version. The other one is in your history. | Sigues con la versión de {dispositivo}. La otra está en el historial. |
| `failure.generic` | La synchro de {jeu} a échoué. Votre sauvegarde locale n'a pas été modifiée. Nouvel essai dans {délai}. | Syncing {game} failed. Your local save wasn't changed. Retrying in {delay}. | No se pudo sincronizar {juego}. Tu partida local no se ha modificado. Reintento en {tiempo}. |
| `failure.storage` | Votre stockage refuse la connexion. Reconnectez-le pour reprendre la synchro. | Your storage rejected the connection. Reconnect it to resume syncing. | Tu almacenamiento rechazó la conexión. Vuelve a conectarlo para reanudar la sincronización. |
| `restore.confirm` | Reprendre la version du {date} ? Votre version actuelle restera dans l'historique. | Restore the version from {date}? Your current version stays in your history. | ¿Restaurar la versión del {fecha}? Tu versión actual se quedará en el historial. |
| `pairing.show` | Sur votre PC ou sur {url}, saisissez ce code : | On your PC or at {url}, enter this code: | En tu PC o en {url}, introduce este código: |
| `account.start` | Commencer sur cet appareil | Start on this device | Empezar en este dispositivo |
| `account.join` | J'utilise déjà {produit} sur un autre appareil | I already use {product} on another device | Ya uso {producto} en otro dispositivo |
| `account.key` | J'ai une clé de licence | I have a license key | Tengo una clave de licencia |
| `account.no_password` | Aucun mot de passe à retenir. | No password to remember. | Ninguna contraseña que recordar. |
| `account.trial_hint` | Pendant l'essai, votre compte vit sur vos appareils reliés. Reliez-en un second pour ne pas le perdre. | During the trial, your account lives on your linked devices. Link a second one so you don't lose it. | Durante la prueba, tu cuenta vive en tus dispositivos vinculados. Vincula otro para no perderla. |
| `licence.key_invalid` | Cette clé n'est pas reconnue. Vérifiez l'e-mail du vendeur. | This key isn't recognized. Check the seller's email. | No reconocemos esta clave. Revisa el correo del vendedor. |
| `detection.found` | {n} émulateurs trouvés, {m} jeux avec des sauvegardes. | Found {n} emulators and {m} games with saves. | Se encontraron {n} emuladores y {m} juegos con partidas guardadas. |
| `detection.never` | Nous ne touchons jamais à vos jeux, BIOS, clés ni firmware. | We never touch your games, BIOS, keys or firmware. | Nunca tocamos tus juegos, BIOS, claves ni firmware. |
| `first_sync.done` | Vos sauvegardes sont à l'abri. | Your saves are safe. | Tus partidas guardadas están a salvo. |
| `licence.paused` | Votre essai est terminé. La synchro est en pause, mais vos sauvegardes restent à vous : vous pouvez toujours les récupérer. | Your trial has ended. Syncing is paused, but your saves are still yours: you can always download them. | Tu prueba ha terminado. La sincronización está en pausa, pero tus partidas siguen siendo tuyas: siempre puedes descargarlas. |
| `hosting.ended` | Votre option hébergée est terminée. Vos sauvegardes hébergées restent récupérables jusqu'au {date}, puis seront supprimées. | Your hosted option has ended. You can download your hosted saves until {date}; after that, they'll be deleted. | Tu opción alojada ha terminado. Puedes descargar tus partidas alojadas hasta el {fecha}; después se borrarán. |
| `catalog.unknown_title` | Jeu non reconnu (identifiant {titleid}). De quel jeu s'agit-il ? | Unrecognized game (ID {titleid}). Which game is this? | Juego no reconocido (identificador {titleid}). ¿Qué juego es? |
| `storage.later` | Plus tard | Coming later | Más adelante |

## Résolution des conflits

Le cœur de l'expérience et la promesse du produit. Ce modèle unique s'applique à toutes les surfaces ; seules la disposition et la manette changent ([variantes](#variantes-par-surface)). Il porte INV-3, INV-4, INV-5, INV-6, INV-7, INV-8 et le parcours « trancher un conflit » (UJ-4).

### Règles

- **CONF-1 — Jamais de choix silencieux :** SI un conflit existe, ALORS le client doit montrer les deux versions au joueur avant tout remplacement. (INV-4, INV-5)
- **CONF-2 — Aucune version présélectionnée :** Le client doit présenter les deux versions avec le même poids visuel, sans badge « recommandée » ni « plus récente ». (INV-6)
- **CONF-3 — La date n'est qu'une information :** Le client doit afficher la date donnée par l'appareil comme métadonnée, jamais comme critère de tri ou de conseil. Les heures présentées comme sûres sont celles de réception par le service ; les durées de session sont mesurées en horloge monotone. (INV-6, INV-16)
- **CONF-4 — Horloge douteuse signalée :** SI l'appareil d'origine n'a pas d'horloge fiable ou un décalage de plus de 5 minutes avec le service, ALORS le client doit afficher l'avertissement `conflict.clock_warning` à côté de la date. (INV-16) `[HYPOTHÈSE : seuil de 5 min ; décalage mesuré à chaque contact avec le service]`
- **CONF-5 — Rien n'est supprimé :** Chaque écran de conflit doit afficher `conflict.reassure`. (INV-4, INV-8)
- **CONF-6 — Choix délibéré :** Sur une surface à la manette, le joueur doit maintenir le bouton de validation 800 ms pour choisir une version ; sur le bureau, il doit sélectionner une carte puis cliquer sur « Reprendre cette version ». Aucun appui unique ni Entrée par défaut ne tranche, sauf si le joueur a choisi l'appui simple dans les réglages d'accessibilité (ECR-26, ECR-46). (protège contre le joueur qui martèle A pour lancer son jeu)
- **CONF-7 — Plus tard reste sûr :** Le bouton Retour (B, Échap) doit lancer le jeu avec la version de cet appareil et laisser le conflit ouvert. L'autre version reste à l'abri. (INV-18, repris par le PRD v1.6 depuis EC-4 ; E02 garde le conflit ouvert pendant que la branche locale avance)
- **CONF-8 — Copie avant écriture visible :** WHEN le joueur choisit la version d'un autre appareil, le client doit archiver la version locale avant d'écrire, puis afficher `conflict.done`. (INV-7)
- **CONF-9 — Une sauvegarde, un choix :** Le client doit présenter un conflit par sauvegarde logique, jamais par fichier, même si la sauvegarde contient 25 fichiers (dossier Switch).
- **CONF-10 — Réversible :** Le client doit permettre de revenir sur un choix depuis l'historique de la sauvegarde ([PARC-08](#parc-08--revenir-à-une-version-précédente)).

### Ce que la carte de version montre

Le joueur doit comprendre ce qui diffère sans rien savoir du moteur. Chaque version tient dans une carte de version (DESIGN.md, `version-card`) avec ces lignes, dans cet ordre. Les lignes dont la valeur diffère entre les deux cartes sont marquées d'un repère « diffère » (texte, pas seulement couleur).

| Ligne | Exemple | Source | Remarque |
|---|---|---|---|
| Origine | « Sur cet appareil » / « Depuis Steam Deck » | nom de l'appareil (modifiable, ECR-21) | sur le même PC : « Eden sur ce PC » / « Lichii sur ce PC » |
| Émulateur | « RetroArch · mGBA » | liaison locale | |
| Dernière session | « 2 h 40 » | durée mesurée par le client entre lancement et sortie, horloge monotone | **ne dépend d'aucune horloge murale** ; « inconnue » si la version est née hors accroche `[HYPOTHÈSE : à fournir par E02 dans les métadonnées de version]` |
| État d'envoi | « Envoyée hier à 22:14 » / « Pas encore envoyée » | heure de réception par le service (une seule horloge, celle du serveur) | dit la vérité sur l'arrivée, pas sur le moment du jeu |
| Partie enregistrée | « 12 nov., 23:02 » plus avertissement CONF-4 si besoin | date de l'appareil | information seulement (CONF-3) |
| Taille | « 32 Ko (+2 Ko) » | contenu | écart par rapport à la base commune |
| Fichiers modifiés | « 3 fichiers sur 25 » | contenu | seulement pour les sauvegardes en dossier |
| Détails (repliés) | base commune : « version du 10 nov. depuis PC de bureau » | historique | pour les curieux ; jamais nécessaire au choix |

`[HYPOTHÈSE : plus tard, un adaptateur pourra lire dans la sauvegarde le temps de jeu ou le lieu, l'indice le plus parlant pour un joueur ; hors MVP, question pour E03]`

### Choix et sécurité

```mermaid
stateDiagram-v2
  Detecte : Conflit détecté
  Affiche : Deux cartes affichées
  Choisi : Version choisie
  Ouvert : Conflit laissé ouvert
  [*] --> Detecte : lancement du jeu ou envoi refusé
  Detecte --> Affiche
  Affiche --> Choisi : maintien A ou clic Reprendre
  Affiche --> Ouvert : B, Échap, Plus tard
  Choisi --> [*] : version locale archivée, version choisie écrite, toast
  Ouvert --> Affiche : prochain lancement ou ouverture de l'app
```

- **Détection au lancement** (porte) : la carte s'affiche avant le jeu ; après le choix, le jeu démarre sur la version choisie.
- **Détection à l'envoi** (sortie du jeu, extinction, rattrapage) : aucune modale à ce moment ; toast « Deux versions de {jeu}. Vous choisirez au prochain lancement. » plus badge À trancher. Le joueur peut trancher tout de suite depuis l'app.
- **Après le choix** : toast `conflict.done`. L'autre version apparaît en tête de l'historique avec l'étiquette « Non reprise » pour la retrouver vite.

### Cas particuliers

- **Plusieurs conflits d'un coup** (retour d'un voyage hors ligne) : liste ECR-19 sur le bureau, entrée « À trancher ({n}) » sur Decky et console ; un conflit à la fois. Pas d'action groupée au MVP, sur aucune surface : chaque choix reste délibéré (UXQ-9) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- **Premier rapprochement** : un nouvel appareil a déjà des sauvegardes d'un jeu que le compte possède, sans base commune. Contenu identique : fusion silencieuse. Contenu différent : même carte, regroupée dans ECR-14 pendant la mise en route. (INV-17, UJ-8, repris par le PRD v1.6 depuis EC-3)
- **Même PC, deux émulateurs** : les cartes nomment l'émulateur (« Eden sur ce PC » / « Lichii sur ce PC »). Le cas reste rare si la propagation locale fonctionne ([PARC-03](#parc-03--même-pc--eden-puis-lichii)).
- **Conflit sur un jeu déjà lancé** (accroche trop tardive, OQ-17, OQ-20) : le client ne touche à rien pendant que le jeu tourne ; le conflit s'affiche à la sortie, version jouée envoyée comme branche distincte. (INV-3)
- **Save state automatique du firmware** (muOS) : le client ne modifie pas les réglages de l'émulateur ; ECR-46 explique comment désactiver le chargement automatique si une sauvegarde reçue semble ignorée.

### Variantes par surface

| Surface | Écran | Disposition | Commandes |
|---|---|---|---|
| Bureau | ECR-18 | modale, deux cartes côte à côte, « Sur cet appareil » à gauche | clic ou flèches pour sélectionner ; bouton « Reprendre cette version » actif seulement après sélection ; Échap = Plus tard |
| Decky | ECR-33 | modale plein écran, deux cartes côte à côte (1280 × 800) | gauche/droite pour le focus ; maintenir A = choisir ; B = Plus tard ; Y = détails |
| Console | ECR-43 | une colonne, deux options empilées, détails sous l'option qui a le focus | haut/bas ; maintenir A = choisir ; B = Plus tard |
| Android (E10) | ECR-54 | règles d'ECR-43 ; disposition à fixer dans le run `ux-epic` de E10 | manette seule, ou doigt seul |

## Modèles de composants

Comportements partagés. L'aspect vit dans [DESIGN.md](DESIGN.md#components).

| Composant | Où | Règles de comportement |
|---|---|---|
| Pastille d'état | partout | toujours icône plus mot ; libellé tiré du [vocabulaire des états](#vocabulaire-des-états) ; pas d'animation sauf « Synchro en cours » (rotation lente, coupée si mouvement réduit) |
| Ligne de jeu | ECR-30, ECR-41 ; au bureau, voir ECR-16 | nom du jeu, émulateurs, pastille, dernière activité relative ; clic ou A ouvre le détail ; un jeu = une ligne quel que soit le nombre d'emplacements |
| Carte de version | conflits, historique | voir [Ce que la carte montre](#ce-que-la-carte-de-version-montre) ; jamais présélectionnée dans un conflit |
| Porte de lancement | ECR-32, ECR-42 | invisible si la récupération prend moins d'1 s ; au-delà, message `gate.fetching` ; après 10 s, « Jouer sans attendre » (traite la sauvegarde comme non vérifiée) `[HYPOTHÈSE : seuils 1 s et 10 s]` |
| Maintien pour confirmer | conflits et restaurations à la manette | jauge 800 ms ; relâcher annule ; remplaçable par un appui simple dans les réglages d'accessibilité |
| Toast | bureau, Decky | 2 phrases au plus ; jamais seul porteur d'un échec : un échec reste aussi visible dans ECR-24 ou le panneau |
| Bandeau d'attention | haut des écrans principaux | « {n} sauvegardes à trancher » ou « {n} problèmes » ; ouvre la liste correspondante |
| Code d'appairage | affiché : ECR-10, ECR-31, ECR-40 ; saisi : ECR-21, ECR-31, ECR-06 | affiché par l'appareil qui rejoint le compte, saisi sur un appareil déjà relié ou dans ECR-06 (INV-20) ; 8 caractères en deux groupes de 4, alphabet sans 0/O ni 1/I/L ; expire en 10 min avec compte à rebours, puis un nouveau code s'affiche seul ; QR code vers l'URL de saisie `[HYPOTHÈSE : format et durée]` |
| Clé de licence | ECR-10, ECR-26, ECR-06 | champ unique, collage accepté, espaces et tirets ignorés, casse indifférente ; erreur `licence.key_invalid` ; retrouve le compte de l'acheteur ou fait passer une précommande à « Active » ; pas de saisie à la manette au MVP, la console passe par ECR-06 (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]` |
| Sélecteur de dossier | ECR-25 | sélecteur natif du système, jamais un champ de chemin à taper (INV-14) |

## Modèles d'état

### Vocabulaire des états

Les sept états du diagramme d'états de la sauvegarde du PRD v1.6 (quatre états moteur, plus Non vérifiée, Envoi en attente et Échec, ajoutés depuis EC-2), que toutes les surfaces doivent montrer. Sept états, comme le PRD : l'écart avec l'architecture, qui en listait six, est tranché en faveur du PRD, et l'architecture les reprend `[DÉCISION DÉLÉGUÉE 2026-12-07]`. E02 décide s'ils sont des états du moteur ou des états d'affichage dérivés.

| État moteur | Libellé (FR) | Icône | Jeton couleur | Ce que le joueur peut faire |
|---|---|---|---|---|
| À jour | À jour | coche | `status-ok` | rien |
| Modifiée localement | À envoyer | flèche vers le haut | `status-sync` | Synchroniser maintenant |
| En retard | Nouvelle version à récupérer | flèche vers le bas | `status-sync` | Synchroniser maintenant ; se fait seul au lancement |
| En conflit | À trancher | deux pages | `status-attention` | ouvrir le conflit |
| (affichage) hors ligne au lancement | Non vérifiée (hors ligne) | nuage barré | `status-neutral` | rien ; vérifiée au retour du réseau |
| (affichage) hors ligne à la sortie | Envoi en attente | horloge | `status-neutral` | rien ; rattrapage au réveil ou au lancement suivant |
| (affichage) échec | Échec de la synchro | triangle | `status-error` | voir la cause et l'action dans ECR-24 |

### États globaux

| État | Surfaces | Traitement |
|---|---|---|
| Premier lancement, aucun compte | bureau, Decky, console | bureau : ECR-10 ; Decky : ECR-31 ; console : ECR-40. Deux voies partout : « Commencer sur cet appareil » (nouveau compte, sans saisie) ou « J'utilise déjà {produit} sur un autre appareil » (code d'appairage) ; le bureau ajoute « J'ai une clé de licence ». Aucune autre fonction avant que l'appareil ait un compte (INV-20). |
| Aucun émulateur trouvé | ECR-13 | « Aucun émulateur du catalogue trouvé à son emplacement habituel. » Actions : « Choisir un dossier » (ECR-25) et liste des émulateurs pris en charge. Jamais un écran vide. |
| Sauvegarde supprimée de l'appareil | bureau, Decky | Ni échec, ni attente, ni notification : la ligne passe en fin de liste, pastille « Supprimée » (trait, `status-neutral`), et « Supprimée de cet appareil. Elle reste dans votre compte. » Elle ne compte dans aucun état global. Si un autre émulateur de l'appareil a encore la sauvegarde, la ligne ne parle que de lui. La console et Android ne montrent plus le jeu. Une sauvegarde dont le disque ou la carte n'est plus là reste un échec `[HYPOTHÈSE]`. |
| Aucune sauvegarde encore | ECR-16 | La planche, la silhouette « Un jeu manque ? » et « Jouez à un jeu : sa sauvegarde apparaîtra ici ensuite. » |
| Chargement | toutes | squelette de liste sur le bureau ; texte « Chargement… » sur console ; jamais de spinner seul plus de 1 s sans texte |
| Hors ligne | toutes | pastille globale « Hors ligne » ; les jeux restent jouables ; aucun message bloquant (sauf ECR-42 qui annonce 3 s le lancement non vérifié) |
| Stockage en erreur | bureau, Decky, console | bandeau Problèmes ; `failure.storage` ; action « Reconnecter » sur le bureau, renvoi vers le bureau ou ECR-06 sur les surfaces manette |
| Émulateur ouvert pendant une écriture | bureau | « {émulateur} est ouvert : la sauvegarde sera mise à jour à sa fermeture. » Le client n'écrit jamais dans un fichier ouvert. |
| Espace plein (option hébergée) | bureau | « Votre espace hébergé est plein. Les nouvelles versions attendent sur cet appareil. » Rien n'est supprimé sans action du joueur. Plafond : 1 Gio par compte (OQ-14) `[DÉCISION DÉLÉGUÉE 2026-12-07]` |
| Essai terminé, licence remboursée, option hébergée expirée, licence non vérifiable | toutes | ECR-27 : envoi automatique suspendu ; récupération, restauration de l'historique et export toujours possibles (INV-15, précision v1.6) |
| Option hébergée terminée | toutes, plus ECR-06 | ECR-27, variante `hosting.ended` : les sauvegardes hébergées restent récupérables 90 jours après la fin de l'option, puis sont supprimées (OQ-15) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. La date de suppression est posée par le service, jamais par l'horloge de l'appareil (INV-16). Actions : « Récupérer mes sauvegardes » et « Renouveler l'option ». Les sauvegardes déjà présentes dans les dossiers des émulateurs ne sont jamais touchées. |
| Mise à jour prête | bureau | bandeau « Une mise à jour de {produit} est prête. » et un seul bouton « Mettre à jour » ; puis, dans le même bandeau, téléchargement avec sa barre et installation. Pendant un jeu : « Un jeu est ouvert : la mise à jour se fera juste après. » Fenêtre fermée et sans jeu, elle s'installe seule, sauf réglage contraire (ECR-26) `[HYPOTHÈSE]`. |
| Catalogue mis à jour | bureau | rien à l'écran sauf si un nouvel émulateur est trouvé : toast « Nouveau : {émulateur} est maintenant pris en charge. » |

### États de licence

États du diagramme de licence du PRD v1.6 (E01 et E07 les font avancer), tels que le joueur les voit.

| État | Ce que le joueur voit | Surfaces |
|---|---|---|
| En essai | essai de 14 jours (OQ-1) `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; rien qui bloque ; jours restants dans Réglages > Licence ; `account.trial_hint` après le premier envoi tant qu'un seul appareil est relié (R-10) ; notification « essai bientôt terminé » (ECR-23) | bureau, Decky, console, ECR-06 |
| Essai terminé | ECR-27 avec `licence.paused` | toutes |
| Précommandée | confirmation sur la page (ECR-05) ; au lancement, la clé saisie dans ECR-10, ECR-26 ou ECR-06 fait passer à « Active » | page, bureau, ECR-06 |
| Active | rien à l'écran | — |
| Remboursée | ECR-27, variante sans essai à reprendre ; textes détaillés par le run `ux-epic` de E07 | toutes |
| Non vérifiable (sur un appareil) | rien pendant la validité hors ligne de 30 jours (OQ-30) `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; au-delà, ECR-27, variante « Reconnectez cet appareil à Internet » | toutes |

## Primitives d'interaction

**Bureau (souris et clavier).** Tout se fait au clavier : Tab dans l'ordre de lecture, Entrée active, Échap ferme la modale du dessus, sinon remonte d'un pas. Une manette fait de même quand la fenêtre est devant `[2027-01-01]`. Raccourci global optionnel « Synchroniser maintenant » `[HYPOTHÈSE]`. Le clic sur l'icône de la zone de notification ouvre ECR-22 ; le double-clic ouvre ECR-16.

**Decky (manette du Steam Deck).** Conventions Steam : croix directionnelle pour le focus, A valide, B revient, Y ouvre les détails, X lance « Synchroniser maintenant » sur le panneau `[HYPOTHÈSE]`. L'écran tactile marche aussi, jamais exigé. Le clavier Steam s'ouvre pour la saisie du code d'appairage.

**Console à firmware alternatif.** Croix directionnelle, A, B, L1/R1 pour changer de page. Les glyphes affichés suivent la disposition déclarée par le firmware (A à droite façon Nintendo ou A en bas façon Xbox) `[HYPOTHÈSE : lecture de la configuration du firmware, sinon disposition Nintendo]`. Une barre d'aide en bas de chaque écran rappelle les boutons actifs.

**Interdits partout.**
- Décider un conflit par la date, la taille ou « le plus récent ».
- Un bouton par défaut dans un conflit ou une restauration.
- Un champ de chemin à taper pour un emplacement par défaut (INV-14).
- Une modale sur une modale.
- Un message d'échec qui disparaît sans trace (INV-9).
- Bloquer le lancement d'un jeu plus de 10 s.
- Une pause de la synchro oubliable : pas de bouton « Suspendre » au MVP `[HYPOTHÈSE : une pause oubliée est une progression perdue en puissance]`.
- Toute fonction de navigation dans les fichiers du jeu, d'import de ROM, de BIOS ou de clés (INV-1, INV-2).

## Plancher d'accessibilité

Aucun standard formel n'est demandé ; ce plancher de lisibilité s'applique à toutes les surfaces `[HYPOTHÈSE : WCAG 2.2 AA visée pour la page et le bureau, non exigée]`.

- Contraste d'au moins 4,5:1 pour le texte et 3:1 pour les icônes et bordures utiles (vérifié dans DESIGN.md).
- Jamais la couleur seule : chaque état a une icône et un mot.
- Focus toujours visible : 2 px au clavier, 4 px plus fond à la manette.
- Navigation complète sans souris sur le bureau, complète à la manette sur Decky et console, sans écran tactile requis.
- Texte : aucun texte sous 12 px sur le bureau, 16 px sur Decky, 20 px sur console (corps 24 px) ; le bureau suit le facteur d'échelle du système.
- Mouvement réduit respecté (préférence système sur le bureau et la page) ; aucune animation sur console.
- Lecteurs d'écran : libellés accessibles sur la page et le bureau (interface web) ; les annonces d'état passent par une région live.
- Le maintien pour confirmer a une alternative à appui simple dans les réglages.
- Les textes s'allongent de 30 % en français et en espagnol sans troncature des actions.

## Surfaces et plateformes

| Surface | Contraintes | Comportement |
|---|---|---|
| Page (E01) | mobile d'abord : les liens circulent dans des communautés lues sur téléphone | une colonne sous 768 px ; deux colonnes au-delà pour les sections Appareils et Prix ; aucune dépendance tierce qui exigerait un bandeau de cookies `[HYPOTHÈSE : mesure d'audience sans cookie]` ; aucun CAPTCHA tiers `[DÉCISION DÉLÉGUÉE 2026-12-07]` |
| Bureau Windows | zone de notification standard | fenêtre de 900 × 600 px par défaut, redimensionnable, minimum 640 × 480 ; démarre avec la session (désactivable dans ECR-26) |
| Bureau Linux | la zone de notification manque sur certains bureaux (GNOME) | sans zone de notification, l'app garde une fenêtre réduite et tourne en arrière-plan `[HYPOTHÈSE]` ; même interface en mode Bureau du Steam Deck |
| Bureau Mac | barre des menus et Dock ; macOS demande lui-même l'accès à certains dossiers | même fenêtre ; au repos, seule l'icône de la barre des menus reste, le Dock est vide ; fermer la fenêtre ne quitte pas, `⌘Q` quitte ; rouvrir l'application ramène la fenêtre. Hors du dossier Applications, un bandeau dit d'y glisser l'application, et ni le démarrage avec la session ni la mise à jour ne sont actifs. Un dossier refusé par macOS est une seule entrée de Problèmes par émulateur, avec le chemin dans Réglages Système `[HYPOTHÈSE]` |
| Decky | panneau étroit du menu d'accès rapide ; modales plein écran 1280 × 800 | listes courtes, pas plus de 5 jeux récents dans le panneau ; le reste via « Tous les jeux » |
| Console | 640 × 480 de base (720 × 720 et 750 × 560 existent) ; 128 Mo de RAM sur les plus petites ; pas d'horloge temps réel ; Wi-Fi souvent coupé | écrans texte, une colonne, 6 lignes visibles ; rendu sans moteur web ; aucune animation ; tout tient sans réseau sauf l'appairage |

## Page de présentation (E01)

Premier epic à construire (porte de validation : 300 inscrits en 4 semaines, 50 précommandes ; OKR-1, OKR-2). Une seule page longue en trois langues, avec des adresses distinctes `/en`, `/fr`, `/es` pour les partages dans les communautés `[HYPOTHÈSE]`. Un run `website-design` pourra l'approfondir ; cette section fixe la structure et les messages.

**Style.** Le site suit [« le voyage »](DESIGN.md#site-e01--le-voyage), choisi par l'utilisateur le 2026-12-22.

**Geste du haut de page.** Le même jeu est montré sur trois appareils : « Ce soir, sur le PC », « Cette nuit, sur le Steam Deck », « Demain, sur la console ». Toucher un appareil ou « Reprendre ici » y amène le personnage et l'étiquette dit « Vous reprenez à 41 h 20 ». Sur téléphone, un seul appareil à la fois et trois touches en bas ; la vue suit le personnage. C'est un groupe de boutons radio : il marche au clavier, et chaque étiquette dit l'appareil et l'état.

**Récit (pourquoi, comment, quoi).**
1. **Héros (ECR-01).** Titre testé en A/B (H-1 du brief) :
   - A, continuité : « Reprenez votre partie sur n'importe quel appareil. Sans rien régler. » / “Pick up your game on any device. No setup.” / «Retoma tu partida en cualquier dispositivo. Sin configurar nada.»
   - B, sûreté : « Ne perdez plus jamais une progression. » / “Never lose your progress again.” / «No vuelvas a perder tu progreso.»
   - Sous-titre commun : « Synchronise uniquement les sauvegardes que vous créez en jouant, entre votre PC, votre Steam Deck et votre console portable. Jamais de jeux, de BIOS ni de clés. » / “Syncs only the save files you create while playing, across your PC, Steam Deck and handheld. Never games, BIOS or keys.” / «Sincroniza solo las partidas guardadas que creas al jugar, entre tu PC, tu Steam Deck y tu consola portátil. Nunca juegos, BIOS ni claves.»
   - Actions : l'inscription (un champ « Votre e-mail, pour être prévenu au lancement » et « M'inscrire ») et « Précommander » (secondaire). Le lien « Rejoindre la liste d'attente » du bas de page y ramène.
   - Sur téléphone, le sous-titre passe sous l'image.
2. **Le problème, en mots de joueur.** « Une sauvegarde de retard. Un dossier différent par émulateur. Syncthing à régler sur chaque appareil. » (voix des joueurs, recherche D3). À côté, un écran de sauvegardes : la même partie à trois temps de jeu différents sur trois appareils.
3. **Comment ça marche, en 3 étapes.** Installer sur chaque appareil ; vos émulateurs sont trouvés seuls ; jouez : la sauvegarde vous suit.
4. **La promesse de sûreté.** Trois règles : deux versions gardées en cas de conflit, versions précédentes restaurables, jamais l'horloge. Illustration : une carte de conflit simplifiée (texte, pas de marque).
5. **Appareils et compatibilité.** PC Windows et Linux, Steam Deck, consoles portables Linux à firmware alternatif (muOS d'abord, puis KNULLI ; OQ-12) `[DÉCISION DÉLÉGUÉE 2026-12-07]`, Android bientôt. Pas d'iOS, dit franchement. Émulateurs : RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages » (UXQ-2) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Aucune image de console de marque.
6. **Ce que nous ne synchronisons jamais.** Jeux, ROM, ISO, BIOS, clés, firmware, save states au lancement. Cinq objets, chacun avec son nom. Bloc visible, pas caché en FAQ : il rassure les fournisseurs de paiement et la posture juridique (recherche D6).
7. **Prix** (OQ-1, UXQ-3) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Achat unique, sans abonnement mensuel. Le même prix pour tous les visiteurs. Deux formules, en deux cartes de même poids, sans badge « recommandée » `[HYPOTHÈSE : aucune formule mise en avant]` :
   - **Licence** : 9 € en précommande, puis 12 € au lancement ; avec votre stockage Nextcloud ou WebDAV.
   - **Licence avec un an d'hébergement** : la licence plus l'option hébergée à 12 € par an, soit 21 € en précommande et 24 € au lancement `[HYPOTHÈSE : somme des deux prix, sans remise groupée]` ; ensuite, 12 € par an pour garder l'hébergement (le mode de renouvellement revient au run `ux-epic` de E07).
   - Sous les cartes : « Essai gratuit de 14 jours au lancement. Précommande remboursable jusqu'à la livraison. » Pas d'offre « à vie ».
   - Si l'option hébergée n'ouvre pas, faute de demande (E09 ; OQ-9), la part hébergement des précommandes est remboursée `[HYPOTHÈSE]`.
8. **FAQ.**
   - Où sont mes sauvegardes ? Chez vous, dans votre Nextcloud ou votre serveur WebDAV, ou chez nous avec l'option hébergée ; Google Drive et Dropbox viendront plus tard (OQ-9). Dit honnêtement : avec votre stockage, la synchro passe par notre service, mais vos sauvegardes restent chez vous et l'export marche toujours (OQ-25) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
   - Que se passe-t-il hors ligne ?
   - Quels émulateurs ? Même liste qu'en section 5, et rien de plus (UXQ-2).
   - Le code est-il ouvert ? Non, mais vos sauvegardes restent lisibles dans votre stockage.
   - Android quand ?
   - Remboursement ? Précommande remboursable jusqu'à la livraison (OQ-1).
   - Que faites-vous de mon adresse ? Renvoi vers la [confidentialité](#confidentialité-et-mentions-légales).
9. **Pied de page.** Choix de langue toujours visible, mentions légales, confidentialité, contact ([textes](#confidentialité-et-mentions-légales)).

**Règles de la page.**
- Aucune marque, logo, police ou couleur Nintendo (R-1 du PRD). Aucun émulateur Switch n'est nommé sur la page publique, ni dans la FAQ, ni dans le sondage (ECR-03) ; la compatibilité cite RetroArch, Dolphin, PCSX2 et PPSSPP, puis « d'autres émulateurs et portages ». Le support Switch se voit dans l'application (ECR-12, ECR-13, ECR-25) (UXQ-2) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- Aucun prix tiré au hasard : seul le titre du héros est testé. La mesure du prix est le passage d'inscrit à précommande (UXQ-3) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- Les deux titres sont attribués au hasard, une fois par visiteur ; la variante vue est stockée avec l'inscription.
- La communauté d'origine est relevée par des paramètres de lien (OKR-1 : au moins deux communautés) plus une question facultative du sondage.
- Inscriptions scriptées : un champ piège invisible et une limite d'inscriptions par adresse IP, tenus par le service ; pas de CAPTCHA tiers (détail dans ECR-02) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- **Pas d'ouverture publique** tant que les emplacements des mentions légales ne sont pas remplis par l'utilisateur.

### Confidentialité et mentions légales

Contenu exigé des deux textes du pied de page, en trois langues ; le run `ux-epic` ou `website-design` de E01 rédige le texte complet.

**Confidentialité** (OQ-15, OQ-11) `[DÉCISION DÉLÉGUÉE 2026-12-07]` :
- Ce que nous gardons d'une inscription : l'adresse e-mail, la langue, la variante de titre vue, la communauté d'origine, les réponses facultatives du sondage, la date d'inscription.
- Pourquoi : vous écrire au lancement et mesurer l'intérêt pour `{produit}`.
- Base légale : votre consentement, donné par la case d'ECR-02.
- Où : sur notre propre serveur (roketlab). Aucun tiers ne reçoit ces données. Seule exception prévue : l'e-mail d'annonce du lancement passera par un relais d'e-mail, choisi au lancement (OQ-26) ; ce texte devra le nommer avant le premier envoi `[HYPOTHÈSE : à revoir quand le relais sera choisi]`.
- Combien de temps : au plus 12 mois après le lancement, puis suppression.
- Vos droits : suppression sur simple demande au contact.
- Option hébergée : les sauvegardes hébergées sont supprimées 90 jours après la fin de l'option.
- Rapports anonymes des applications : désactivés par défaut, envoyés seulement avec votre accord explicite (INV-19).
- Jaquettes des jeux : désactivées par défaut ; ce que reçoit GameTDB, directement de l'appareil, et comment tout arrêter (AD-27).
- Paiement des précommandes : chez le marchand, sous sa propre politique ; nous ne voyons aucun moyen de paiement `[HYPOTHÈSE : précision ajoutée ; « aucun tiers » vaut pour les données des inscrits, le marchand de référence (Paddle) traite celles des acheteurs]`.
- Ce texte n'est pas un avis juridique : il doit être relu avant l'ouverture publique.

**Mentions légales** (emplacements marqués, à remplir par l'utilisateur avant toute ouverture publique) :
- Éditeur : `{éditeur_identité}` `[À FOURNIR PAR L'UTILISATEUR : nom ou raison sociale]`.
- Contact : `{éditeur_contact}` `[À FOURNIR PAR L'UTILISATEUR : adresse de contact]`.
- Hébergement : le serveur de l'éditeur (roketlab) ; `{hébergeur}` `[À FOURNIR PAR L'UTILISATEUR : coordonnées demandées pour l'hébergeur]`.

## Écrans clés

Spécifications de niveau initiative. Les runs `ux-epic` détaillent champs, erreurs et textes complets. Wireframes en texte, à titre indicatif ; ce contrat l'emporte sur eux.

### Web (E01, E07)

- **ECR-01 — Page de présentation.** Sections 1 à 9 ci-dessus. Les deux actions du héros restent accessibles en bas de page et, sur mobile, dans un bandeau collant qui apparaît une fois le haut de page passé. L'en-tête mène à « Comment ça marche », « Prix » et aux questions, et aux deux autres langues ; sur téléphone, aux langues seulement.
- **ECR-02 — Inscription à la liste d'attente.** Un seul champ (e-mail), case de consentement non cochée, langue reprise de la page. **Inscription simple, sans double confirmation par e-mail** (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]` : la double confirmation de la v1.1 est abandonnée, l'identifiant ECR-02 reste. Ce qui la remplace :
  - le consentement explicite : case non cochée, obligatoire, dont le texte dit l'usage (vous écrire au lancement) et renvoie à la [confidentialité](#confidentialité-et-mentions-légales) ;
  - la preuve du consentement : le service garde la date d'inscription, qu'il pose lui-même, et la version du texte accepté `[HYPOTHÈSE]` ;
  - la suppression sur simple demande au contact (OQ-15).
  Aucun e-mail ne part à l'inscription. Protection contre les inscriptions scriptées, sans CAPTCHA tiers `[DÉCISION DÉLÉGUÉE 2026-12-07]` : un champ piège invisible, masqué aussi aux lecteurs d'écran et hors de l'ordre de tabulation pour ne piéger aucun humain ; une limite d'inscriptions par adresse IP, tenue par le service, assez haute pour une connexion partagée `[HYPOTHÈSE : valeur fixée par le service]`. Champ piège rempli : rien n'est enregistré, la confirmation habituelle s'affiche `[HYPOTHÈSE : ne rien révéler au robot]`. Limite atteinte : « Trop d'inscriptions depuis cette connexion. Réessayez plus tard. » Adresse déjà inscrite : la confirmation habituelle, sans dire qu'elle l'était `[HYPOTHÈSE : ne pas révéler qui est inscrit]`. Erreurs : « Cette adresse ne semble pas valide. » ; case non cochée : « Cochez la case pour vous inscrire. »
- **ECR-03 — Sondage court.** Juste après l'inscription, facultatif, 3 questions : appareils possédés (cases multiples : PC Windows, PC Linux, Steam Deck, console Linux à firmware alternatif, console Android, Mac, autre) ; émulateurs utilisés (cases multiples : RetroArch, Dolphin, PCSX2, PPSSPP, « D'autres émulateurs ou portages » ; aucun émulateur Switch dans la liste, UXQ-2) `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; « Où nous avez-vous trouvés ? ». Bouton « Passer » visible. Mesure CS-1 (part par famille d'appareils) et la demande macOS.
- **ECR-04 — Précommande.** Choix de la formule (licence seule à 9 €, ou licence avec un an d'hébergement), résumé (ce que vous obtenez, livraison prévue, remboursement possible jusqu'à la livraison), puis paiement chez le marchand de référence, Paddle, ou Polar en secours (porte 1), en surcouche (OQ-1, OQ-3) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Aucun moyen de paiement saisi chez nous.
- **ECR-05 — Confirmation.** « Vous êtes sur la liste » ou « Précommande confirmée » ; ce qui arrive ensuite ; lien de partage. Après une inscription : « Nous vous écrirons au lancement. Aucun e-mail de confirmation à attendre : votre inscription est enregistrée. » Après une précommande : « Le vendeur vous envoie votre clé de licence par e-mail. Gardez-la : elle active {produit} au lancement et retrouve votre compte. » Aucun autre appel à l'action.
- **ECR-06 — Espace compte web** (E07 ; dans le périmètre MVP du PRD v1.6). Licence et essai, liste des appareils (renommer, retirer), saisie d'un code d'appairage, saisie de la clé de licence, connexion du stockage (le panneau nomme les appareils du compte et demande de confirmer qu'ils sont au joueur, story 8.6), export des sauvegardes. Sans mot de passe ni e-mail (INV-20), on y entre par un lien à usage unique ouvert depuis un appareil relié (Réglages du bureau, panneau Decky, QR code de ECR-46), qui porte un code approuvé par cet appareil, ou par la clé de licence ; le navigateur ouvre alors une session comme un nouvel appareil (AD-14, UXQ-10) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.

```
ECR-01 (mobile)
┌──────────────────────────────┐
│ {produit}            FR ▾    │
│                              │
│ Reprenez votre partie sur    │
│ n'importe quel appareil.     │
│ Sans rien régler.            │
│                              │
│ Uniquement vos sauvegardes : │
│ jamais de jeux, BIOS ni clés.│
│                              │
│ [ Rejoindre la liste ]       │
│ [ Précommander ]             │
├──────────────────────────────┤
│ Comment ça marche  1 · 2 · 3 │
│ La promesse de sûreté        │
│ Appareils · Jamais synchro.  │
│ Prix · FAQ                   │
└──────────────────────────────┘
```

### Bureau (E04)

Mise en route visée : moins de 5 minutes d'effort du joueur, soit le palier Bon d'OKR-5 (Passable 10 min, Bon 5 min, Excellent 3 min, PRD v1.6). Indicateur « Étape n sur 4 » : Compte, Stockage, Détection, Premier envoi.

- **ECR-10 — Bienvenue et compte.** Langue du système, modifiable. Aucun mot de passe, aucun e-mail (INV-20) ; rappel `account.no_password`. Trois choix (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]` :
  - `account.start`, action principale : le compte est créé sans rien saisir, l'essai démarre ;
  - `account.join` : l'écran affiche un code d'appairage à saisir sur un appareil déjà relié (ECR-21, ECR-31) ou dans ECR-06 ; une fois le code saisi, le PC rejoint le compte et le stockage du compte est repris (ECR-11 sauté) ;
  - `account.key` : champ de clé de licence ; la clé retrouve le compte d'un acheteur, ou crée le compte avec la licence active si c'était une précommande (Précommandée vers Active), sans essai.
  Case « Envoyer des rapports anonymes » non cochée, avec ce qui part et ce qui ne part jamais (aucune sauvegarde, aucun nom de jeu) ; télémétrie désactivée par défaut, les rapports passent par le service seulement avec cet accord explicite (INV-19, OQ-11) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Un joueur qui a créé un second compte par erreur relie l'appareil au bon compte depuis Réglages > Compte (ECR-26) ; ses sauvegardes locales passent alors par le premier rapprochement (INV-17) `[HYPOTHÈSE]`.
  - *Variante par code e-mail :* écartée au MVP (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Elle ne reviendrait qu'avec un relais d'e-mail (AD-14, section « Si OQ-26 retient… ») ; ECR-10 n'a alors qu'un écran à ajouter, sans mot de passe (INV-20).
- **ECR-11 — Choix du stockage.** Deux cartes : « Hébergé pour vous » (option à l'année, montrée seulement si E09 est ouvert) et « Votre stockage ». Au MVP, « Votre stockage » propose Nextcloud ou WebDAV seulement ; Google Drive et Dropbox restent visibles, non sélectionnables, avec la mention `storage.later` (OQ-9) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Dès que la seconde vague construit un fournisseur (stories 8.2 et 8.5), sa carte devient active s'il est configuré sur le Service, et absente sinon (E08-REQ-47). Nextcloud : adresse du serveur puis connexion dans le navigateur `[HYPOTHÈSE : Login Flow de Nextcloud]`. WebDAV générique : adresse, identifiant, mot de passe d'application. Test immédiat, message clair en cas d'échec. Sur un second appareil, le stockage du compte est repris sans nouvelle saisie : l'appareil appairé reçoit du service l'accès au stockage (AD-13, UXQ-5) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- **ECR-12 — Détection automatique.** Démarre seule. Liste qui se remplit émulateur par émulateur (« Eden… trouvé, 2 jeux »). Rappel `detection.never`. Durée visée : moins de 30 s `[HYPOTHÈSE]`.
- **ECR-13 — Résultat de la détection.** `detection.found`. Par émulateur : nom, nombre de jeux, emplacement en texte secondaire repliable. Regroupement sur le même PC : « Eden et Lichii ont 2 jeux en commun : ils garderont la même sauvegarde » (activé par défaut, réglable par jeu dans ECR-17) (UJ-2). Jeux non identifiés : « 1 jeu à confirmer » (ECR-25). Action principale : « Continuer ». Lien : « Un émulateur manque ? » (ECR-25). `[2026-12-31]` L'écran liste les jeux par leur nom, avec leurs émulateurs ; un même programme n'apparaît qu'une fois. Aucune question pour un jeu dont seul le nom manque : sa sauvegarde part, et « Donner un nom » reste facultatif.
- **ECR-14 — Premier rapprochement.** Seulement si des jeux existent déjà sur le compte avec un contenu différent. « Ce PC a déjà des sauvegardes de 2 jeux que vous avez ailleurs. » Une carte de conflit par jeu ([CONF-1 à CONF-10](#règles)).
- **ECR-15 — Premier envoi et réussite.** Barre de progression par jeu, puis `first_sync.done` avec le nombre de sauvegardes. Action suivante proposée : « Ajouter un autre appareil » (ECR-21), accompagnée de `account.trial_hint` pendant l'essai (R-10). Le temps depuis le premier lancement est mesuré ici, en horloge monotone (OKR-5, INV-16).
- **ECR-29 — « Qui joue ? » (premier écran).** `[2027-01-01, demande de l'utilisateur : « d'abord choisir ton profil, ensuite choisir ton jeu et après choisir ta sauvegarde »]` Les joueurs autour du feu, puis « Nouveau joueur » (huit joueurs au plus). S'ouvre **toujours** quand le joueur ouvre la fenêtre, même avec un seul joueur (sa décision du 2027-01-01). Le dernier joueur a le focus : un appui ou Entrée suffit, sans attente ni changement, hors ligne compris ; les flèches vont de l'un à l'autre, Échap garde le joueur actuel. Jamais devant un Conflit ou un jeu en pause, pendant l'installation guidée, ni dans une fenêtre ouverte cachée, où il attend que quelqu'un la regarde. « Joueur 1 » a un lien « Donner un nom ». Créer un joueur ne le fait pas jouer : il rejoint le feu et reçoit le focus `[HYPOTHÈSE]`. Un échec se dit sur place.
- **ECR-16 — L'étagère (fenêtre principale).** `[2027-01-01, demande de l'utilisateur : « comme sur Netflix, notre profil, ensuite le jeu, parmi les différents jeux classés par console, et ensuite la save »]` Les jeux sont debout sur une planche, chacun sous la forme du support de sa console ; le jeu choisi est en grand.
  - **En haut** : le joueur (« Changer de joueur », même quand il est seul), les onglets Jeux, Appareils, Réglages, l'état global et « Synchroniser maintenant » ; puis les bandeaux À trancher et Problèmes s'il y en a ; puis les consoles du joueur, « Tous » d'abord, dès qu'il en a deux. Une recherche par nom apparaît à partir de 13 jeux `[HYPOTHÈSE]`.
  - **L'ordre** : le dernier jeu joué est choisi à l'arrivée et vient en premier, avec les autres jeux de sa console ; le reste par console, puis par nom. L'ordre se fixe à l'ouverture : une synchro ne déplace jamais un jeu sous la main. « Dernier joué » vient de la date du Service (INV-16), jamais de celle d'un appareil (E04-REQ-17).
  - **« Cartouches » ou « Jaquettes »** `[2027-01-01, décision de l'utilisateur : passer facilement de l'un à l'autre]` : un interrupteur toujours visible au-dessus de la planche ; un clic, la touche V ou le bouton du haut de la manette. L'étagère change sur place : même jeu choisi, au même endroit, même focus. Le choix est gardé et dit au Démon (`shown`). Au départ : cartouches `[HYPOTHÈSE]`. En mode « Cartouches », aucune jaquette n'est lue ni téléchargée. En mode « Jaquettes », un jeu sans jaquette garde sa cartouche.
  - **L'accord pour télécharger** : la première fois que « Jaquettes » est choisi et qu'il en manque, une question sous « Jouer » : « Télécharger les jaquettes ? Le nom ou le code de vos jeux est envoyé à {site}, qui les fournit. Rien d'autre ne part. » « Oui » et « Non » ont la même touche ; rien n'attend la réponse ; elle ne revient pas. « Non » laisse le mode « Jaquettes ». ECR-26, « Jaquettes », permet de changer d'avis et donne le lien du site ; décocher efface celles qui ont été téléchargées, jamais celles du joueur.
  - **Une mauvaise jaquette** téléchargée se retire par un lien sous le jeu, « Retirer cette jaquette », confirmé d'un mot : aucune autre ne viendra pour ce jeu sur cet appareil. Une jaquette du joueur n'a pas ce lien.
  - **L'attente d'une jaquette** `[2027-01-02, demande de l'utilisateur]` : tant que la jaquette d'un jeu est en chemin, sa cartouche s'assombrit et huit carrés s'y allument en tournant ; un lecteur d'écran l'entend. L'attente s'arrête quand la jaquette s'affiche, quand aucun site ne l'a, pendant qu'un site demande d'attendre, et après deux minutes sans aucune arrivée. Jamais en mode « Cartouches ». Sans animations, les carrés restent fixes.
  - **L'image** : avec une jaquette, le jeu est une boîte aux proportions de la jaquette ; avec une icône, elle est sur l'étiquette de la cartouche ou du disque ; sans image, un dessin qui porte son nom, toujours le même pour ce jeu. Une jaquette qui arrive prend la place de la cartouche sans pousser les autres jeux. Un jeu qui n'est pas « À jour » a une petite marque au coin ; le mot est dessous.
  - **Se déplacer** : flèches, Début, Fin, molette, doigt, ou manette. Entrée sur un jeu mène à « Jouer », Entrée encore joue. Échap remonte : sauvegardes, étagère, « Qui joue ? ». Page suivante et Page précédente changent de console. Manette : croix et stick gauche pour parcourir, gâchettes pour changer de console, bouton du bas pour jouer (sur une sauvegarde : la prendre, puis jouer), bouton de droite pour revenir, bouton du haut pour passer des cartouches aux jaquettes ; rien n'est lu quand une autre fenêtre est devant.
  - **Au bout de la planche**, la silhouette « Un jeu manque ? » mène à ECR-25. Sans aucun jeu, elle est seule sur la planche, avec la phrase qui dit comment un jeu arrive.
  - Nom des jeux Switch : donné par un catalogue embarqué à partir du TitleID (ECR-25, `catalog.unknown_title`) (UXQ-7) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- **ECR-17 — Le jeu choisi, ses sauvegardes et « Jouer ».** `[2027-01-01]` Sous la planche, sans changer d'écran : le nom du jeu, sa console, son état s'il n'est pas « À jour », puis un emplacement par sauvegarde (nom, date et appareil, ou « Pas encore commencée »), celle que le jeu ouvre en jaune, et « Nouvelle » (20 au plus). Prendre un emplacement ne change rien : c'est **« Jouer »** qui met cette sauvegarde en place, puis ouvre le jeu. « Le jeu ouvrira « 100 % ». « Sans mourir » est gardée. » le dit avant. « Choisir sans jouer » met la sauvegarde en place sans rien ouvrir. « Renommer » et « Revenir en arrière dans « {sauvegarde} » » sont en liens, dessous. Une carte mémoire de plusieurs jeux n'a qu'un emplacement, et le dit.
  - **Quand seul l'émulateur s'ouvre**, le bouton dit « Ouvrir Eden », et une phrase dit quel jeu y choisir.
  - **Quand cet appareil ne sait pas lancer** (Démon plus ancien), pas de bouton « Jouer » : « Lancez ce jeu comme d'habitude : il ouvrira « Sans mourir ». » Une autre sauvegarde se prend avec « Choisir ».
  - **Chaque refus a sa phrase et sa suite :**

    | Réponse | Ce que le joueur lit | Ce qu'il peut faire |
    |---|---|---|
    | `emulator_open` | Eden est déjà ouvert. Fermez-le, puis recommencez. | « Jouer » |
    | `offline` | Pas de connexion : « 100 % » n'est pas sur cet appareil. | « Prendre « Sans mourir » », celle qui y est |
    | `not_sent` | Votre dernière partie n'est pas encore envoyée. | « Synchroniser maintenant » |
    | `conflict` | Ce jeu a deux sauvegardes différentes. | « Choisir », qui ouvre ECR-19 |
    | `no_program` | Ouvrez Eden une fois vous-même, puis revenez. | « Réessayer » ; « Jouer » disparaît |
    | `failed` (ou une progression faite ailleurs qui n'est pas encore arrivée) | Ce jeu n'est pas encore prêt. Réessayez dans un instant. | « Jouer » |

  - **Place au jeu, puis retour.** `[2027-01-01]` Dès que l'émulateur se montre, il est devant et la fenêtre de {produit} s'efface, comme à sa fermeture. S'il ne vient pas, la fenêtre reste : « Eden ne s'est pas ouvert. Réessayez, ou ouvrez-le vous-même. » Quand il se ferme, la fenêtre revient sur l'étagère, sur le même jeu, sans « Qui joue ? ». Elle ne revient pas si le joueur l'a rouverte entre-temps, si un autre émulateur tourne, si l'appareil a dormi deux heures ou plus pendant le jeu `[HYPOTHÈSE]`, ni après une fermeture de session.
  - **Nouvelle sauvegarde.** Le nom d'abord, obligatoire : « Créer » est inactif tant qu'il est vide. Puis « Depuis le début » (choisi d'avance) ou « Comme « {sauvegarde en cours} » ». Le jeu ouvre ensuite la nouvelle. Rien n'est créé avant « Créer », et deux appuis rapides n'en créent qu'une.
  - **Historique.** Emplacements (émulateur et appareil), état, réglage « Garder ensemble » pour deux émulateurs du même PC, liste des versions (les 10 dernières et toutes celles de moins de 30 jours, au-delà du plancher d'INV-8 ; OQ-14 `[DÉCISION DÉLÉGUÉE 2026-12-07]`) en cartes compactes : origine, session, état d'envoi, taille. Action par version : « Reprendre cette version » (ECR-20).
- **ECR-18 — Conflit (bureau).** Voir [Résolution des conflits](#résolution-des-conflits).
- **ECR-19 — Sauvegardes à trancher.** Liste des conflits ouverts, un clic ouvre ECR-18. Pas d'action groupée au MVP : chaque conflit se tranche seul (UXQ-9) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- **ECR-20 — Restauration.** Modale `restore.confirm` avec la carte de la version visée ; boutons « Reprendre cette version » et « Annuler », sans bouton par défaut. Si le jeu est ouvert : restauration à la fermeture.
- **ECR-21 — Appareils et appairage.** Liste : nom (modifiable, sert dans les cartes de conflit), type, dernière activité, état. « Ajouter un appareil » : tout nouvel appareil (PC, Steam Deck, console) affiche un code d'appairage ; le joueur le saisit ici (INV-20). Pendant l'essai avec un seul appareil relié, `account.trial_hint` en tête de liste (R-10). Retirer un appareil ne supprime aucune sauvegarde.
- **ECR-22 — Menu de la zone de notification.** Ligne d'état, « Synchroniser maintenant », « Ouvrir », « À trancher ({n}) » si besoin, « Quitter ». L'icône change selon l'état global : à jour, synchro en cours, attention (ambre), échec (rouge), hors ligne.
- **ECR-23 — Notifications système.** Seulement pour : conflit détecté, échec qui dure plus de 15 min `[HYPOTHÈSE]`, stockage déconnecté, essai bientôt terminé, mise à jour prête (une fois par version, jamais pendant un jeu, 2026-12-31), option hébergée terminée puis suppression des sauvegardes hébergées dans 7 jours `[HYPOTHÈSE : rappel 7 jours avant la suppression à 90 jours]`. Jamais pour un envoi réussi.
- **ECR-24 — Problèmes.** Liste des échecs actifs, chacun avec cause en mots simples, conséquence (« votre sauvegarde locale n'a pas été modifiée ») et action (Réessayer, Reconnecter, Ouvrir le détail). Disparaît quand la cause est réglée (INV-9).
- **ECR-25 — Liaison manuelle et jeu à confirmer.** `[2026-12-31, demande de l'utilisateur : un joueur ne comprend pas un identifiant]` La question ne se pose que pour une sauvegarde retenue (INV-1) : « Cette sauvegarde vient-elle de {jeu} ? » Oui / Non, d'un autre jeu / Ne pas synchroniser ; sans nom à proposer, le champ est là d'emblée. Le texte qui suit décrit la version d'avant. Émulateur hors emplacement par défaut (installation portable) : sélecteur de dossier natif, puis vérification de la disposition attendue. Jeu à confirmer : « Cette sauvegarde semble être {jeu}. C'est bien ça ? » Oui / Choisir un autre jeu / Ignorer. Jeu Switch absent du catalogue embarqué : `catalog.unknown_title` montre le TitleID ; le joueur choisit le jeu dans une liste ou lui donne un nom, ou ignore (UXQ-7) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Signaler une mauvaise liaison depuis ECR-17 (CM-4).
- **ECR-26 — Réglages.** Langue, démarrage avec la session, rapports anonymes (INV-19 ; désactivés par défaut, OQ-11 `[DÉCISION DÉLÉGUÉE 2026-12-07]`), accessibilité (appui simple au lieu du maintien), compte (ouvrir l'espace compte web, relier cet appareil à un autre compte), licence (état, jours d'essai restants, « Saisir une clé de licence »), stockage, à propos (version, recherche d'une mise à jour, « Installer les mises à jour toutes seules », coché par défaut).
- **ECR-28 : repère pendant le jeu.** Windows seulement, demandé par l'utilisateur le 2027-01-01. Un petit message en haut à gauche du jeu, trois secondes, sans prendre ni le focus ni les clics ; rien n'est ouvert entre deux messages.
  - Après le raccourci : « Envoi en cours » si la réponse tarde, puis « Sauvegarde envoyée », « Hors ligne », « Pas encore envoyée », « Rien de nouveau à envoyer » ou « À voir après le jeu ». Au premier envoi automatique d'une partie : « Sauvegarde envoyée », une seule fois. Après 45 minutes jouées sans sauvegarde : « Pensez à sauvegarder dans le jeu », une fois, puis seulement après une sauvegarde suivie d'un autre long silence `[HYPOTHÈSE : 45 minutes]`.
  - Raccourci Ctrl + Maj + S, tenu seulement quand un émulateur du catalogue est au premier plan. {produit} ne fait jamais sauvegarder le jeu : le raccourci envoie la dernière sauvegarde faite dans le jeu, et aucun texte ne promet plus.
  - ECR-26, « Pendant le jeu », quatre lignes : « Revenir à l'étagère après le jeu » (oui par défaut `[HYPOTHÈSE]`), le message, le raccourci (trois choix ou aucun, et un mot s'il est déjà pris), le rappel. Sur Mac et Linux, la première ligne seule. Sur Steam Deck (Decky) et Android, rien n'apparaît.
  - Limite acceptée : un jeu en plein écran exclusif peut cacher le message.
- **ECR-27 — Licence : essai terminé, remboursée ou non vérifiable ; option hébergée terminée.** Couvre les états qui déclenchent INV-15 ([États de licence](#états-de-licence)). L'envoi automatique est suspendu ; la récupération, la restauration de l'historique et l'export restent ouverts. Texte `licence.paused` pour l'essai terminé ; variante `hosting.ended` pour l'option hébergée terminée, avec la date de suppression à 90 jours ([États globaux](#états-globaux)) ; variantes Remboursée et Non vérifiable détaillées par le run `ux-epic` de E07. Actions : « Acheter la licence » (ou « Saisir une clé de licence ») et « Récupérer mes sauvegardes ». La licence s'achète sur le site, chez le marchand : « Acheter la licence » ouvre la page d'achat dans le navigateur ; sur Decky et console, l'écran montre l'adresse et un QR code, sans achat dans le plugin ni boutique d'applications (OQ-3) `[DÉCISION DÉLÉGUÉE 2026-12-07]`. « Récupérer mes sauvegardes » (téléchargement de toutes les dernières versions sur cet appareil ou en archive). Licence non vérifiable hors ligne : la synchro continue pendant la validité hors ligne (OQ-22, OQ-30), sans message tant qu'elle n'expire pas (INV-15).

```
ECR-16 et ECR-17 L'étagère
┌ {produit} ──────────────────────────────────────── _ □ × ┐
│ [☺ Léo]  Jeux  Appareils  Réglages    ✓ Tout est à jour [↻] │
│ Tous  DS  GameCube  Switch                               │
│ ┌────────┐                                               │
│ │        │ ┌────┐ ┌────┐ │  .--.  │ ┌──┐ ┌──┐ ┌ ─ ┐       │
│ │ jeu A  │ │ B  │ │ C  │ │ ( D  ) │ │E │ │F │   +         │
│ └────────┘ └────┘ └────┘ │  '--'  │ └──┘ └──┘ └ ─ ┘       │
│▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓│
│ Jeu A                                        [  Jouer  ] │
│ Nintendo DS                                              │
│ [◆ Sans mourir     ] [ 100 %            ] [ + Nouvelle ] │
│ [hier, sur Retroid ] [ 3 déc., sur ce PC]                │
│ Renommer   Revenir en arrière                            │
└──────────────────────────────────────────────────────────┘
```

```
ECR-18 Conflit (bureau)
┌ Deux versions de Jeu B ─────────────────────────────────┐
│ Vous avez joué sur deux appareils sans synchro entre les │
│ deux. Les deux versions sont à l'abri. Choisissez celle  │
│ à reprendre.                                             │
│ ┌ Sur cet appareil ─────────┐ ┌ Depuis Steam Deck ──────┐ │
│ │ Eden                      │ │ Eden                    │ │
│ │ Session : 1 h 05   diffère│ │ Session : 2 h 40 diffère│ │
│ │ Pas encore envoyée        │ │ Envoyée hier à 22:14    │ │
│ │ Enregistrée 12 nov. 23:02 │ │ Enregistrée 12 nov. 21:50│ │
│ │ 3 fichiers sur 25 modifiés│ │ 5 fichiers sur 25       │ │
│ └───────────────────────────┘ └─────────────────────────┘ │
│ L'autre version restera dans l'historique. Rien n'est     │
│ supprimé.                                                 │
│        [Plus tard]            [Reprendre cette version]   │
│                               (inactif sans sélection)    │
└──────────────────────────────────────────────────────────┘
```

### Decky (E05)

- **ECR-30 — Panneau Decky.** Ligne d'état global, « Synchroniser maintenant », entrée « À trancher ({n}) » si besoin, 5 jeux récents avec pastilles, entrées « Tous les jeux », « Historique », « Appareil et compte ». Si une version plus récente est publiée, une ligne ouvre l'écran « Mise à jour » : versions, « Mettre à jour », avancement ou cause de l'échec, adresse de téléchargement du plugin (story 5.4).
- **ECR-31 — Appairage à la manette.** Sans compte : `account.join` (focus par défaut) affiche un code à saisir sur le PC ou ECR-06, ou `account.start` crée le compte si le Deck est le premier appareil (INV-20) `[HYPOTHÈSE : focus par défaut sur « déjà ailleurs »]`. Déjà relié : saisir avec le clavier Steam un code affiché par un autre appareil. Si le Deck utilise déjà l'app de bureau en mode Bureau, il est déjà appairé : le plugin le détecte et ne demande rien `[HYPOTHÈSE : le plugin pilote le même cœur que l'app de bureau]`.
- **ECR-32 — Porte de lancement.** Au lancement d'un raccourci non-Steam reconnu : rien si la récupération prend moins d'1 s ; sinon modale courte `gate.fetching` puis le jeu démarre. Conflit : ECR-33 avant le jeu. Hors ligne : toast `gate.offline`, le jeu démarre. Retenu : porte bloquante si l'API Decky le permet (l'architecture propose `RegisterForGameActionStart`, à vérifier par le spike de E05, OQ-20) ; sinon, mode de repli : toast seulement, conflit montré à la sortie (UXQ-4) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
- **ECR-33 — Conflit à la manette.** Voir [Variantes par surface](#variantes-par-surface). Barre d'aide : « Maintenir A : reprendre · B : plus tard · Y : détails ».
- **ECR-34 — Historique et restauration.** Liste des jeux, puis versions d'un jeu en cartes compactes ; restauration par maintien de A.
- **ECR-35 — Toasts.** Envoi rattrapé au réveil (« 2 sauvegardes envoyées »), conflit détecté à la sortie, échec. Un succès à la sortie d'un jeu ne produit aucun toast, sauf si l'envoi a pris plus de 30 s `[HYPOTHÈSE]`.

```
ECR-30 Panneau Decky
┌ {produit} ─────────────────┐
│ ✓ Tout est à jour          │
│ [ Synchroniser maintenant ]│
│ ⧉ À trancher (1)         ▸ │
│ ── Récents ──              │
│ Jeu A          ✓ À jour    │
│ Jeu B          ↑ À envoyer │
│ Tous les jeux            ▸ │
│ Historique               ▸ │
│ Appareil et compte       ▸ │
└────────────────────────────┘
```

### Console à firmware alternatif (E06)

Écrans texte en 640 × 480, une colonne, barre d'aide des boutons en bas. Tout fonctionne sans réseau sauf l'appairage.

- **ECR-40 — Appairage.** Au premier lancement, deux options empilées : `account.join` (focus par défaut) puis `account.start` (la console crée le compte, sans saisie, si c'est le premier appareil) (INV-20). `account.join` : `pairing.show`, le code en grand, un QR code vers l'URL, le compte à rebours. Wi-Fi coupé : « Activez le Wi-Fi dans les réglages de votre console, puis revenez ici. » Une fois validé : « Console reliée à votre compte. » puis ECR-41.
- **ECR-41 — Accueil et état.** État global, liste des jeux (6 visibles), entrée « À trancher ({n}) » en tête s'il en existe, état du Wi-Fi, « Synchroniser maintenant ».
- **ECR-42 — Porte de lancement.** Écran de transition avant l'émulateur : `gate.fetching` si plus d'1 s ; conflit : ECR-43 ; hors ligne : `gate.offline` pendant 3 s avec « B : annuler le lancement », puis le jeu démarre `[HYPOTHÈSE : 3 s]`.
- **ECR-43 — Conflit (console).** Voir le wireframe ci-dessous.
- **ECR-44 — Détail d'un jeu et historique.** Dernières versions (origine, session, état d'envoi) ; restauration par maintien de A.
- **ECR-45 — Sortie et extinction.** À la sortie d'un jeu : envoi en arrière-plan, sans écran. À l'extinction : « Envoi de 2 sauvegardes… Ne pas éteindre. » avec délai maximal de 20 s `[HYPOTHÈSE]` ; hors réseau : « Envoi en attente. Il se fera au prochain démarrage avec Wi-Fi. » (1 s, puis extinction).
- **ECR-46 — Réglages et aide.** Langue, disposition des boutons, appui simple au lieu du maintien, désappairer, version du catalogue, QR code d'accès à l'espace compte web (licence, clé, appareils). Aide : si le firmware charge automatiquement un save state, une sauvegarde reçue peut sembler ignorée ; texte qui explique où le désactiver, sans modifier le réglage (Jamais : réglages des émulateurs).

```
ECR-43 Conflit (console, 640 × 480)
┌────────────────────────────────────────┐
│ Deux versions de Pokémon Émeraude      │
│ Les deux sont à l'abri.                │
│                                        │
│ ▶ Sur cette console                    │
│     Session : 1 h 05 · pas envoyée     │
│   Depuis PC de bureau                  │
│     Session : 2 h 40 · envoyée hier    │
│                                        │
│ L'autre restera dans l'historique.     │
├────────────────────────────────────────┤
│ Maintenir A : reprendre   B : plus tard│
└────────────────────────────────────────┘
```

```
ECR-40 Appairage (console)
┌────────────────────────────────────────┐
│ Relier cette console                   │
│ Sur votre PC ou sur {url},             │
│ saisissez ce code :                    │
│                                        │
│          K7QD - 4MXP          [QR]     │
│                                        │
│ Expire dans 9:42                       │
├────────────────────────────────────────┤
│ B : quitter            X : nouveau code│
└────────────────────────────────────────┘
```

### Android (E10)

`[HYPOTHÈSE 2026-12-22]` ECR-50 Bienvenue et compte (règles d'ECR-10 et ECR-40, sans saisie de clé). ECR-51 Accueil et jeux (ECR-41). ECR-52 Émulateurs et dossiers : liste des émulateurs installés, sélecteur d'Android ouvert au bon endroit, refus expliqué d'un mauvais dossier. ECR-53 Porte avant le jeu (ECR-42), avec « Fermez {émulateur} » et un raccourci vers sa fiche Android. ECR-54 Conflit (ECR-43). ECR-55 Détail et historique (ECR-44). ECR-56 Réglages, licence et appareil. Tout se fait à la manette seule et au doigt seul.

`[HYPOTHÈSE 2026-12-28]` ECR-52, construit par la 10.4, tient en quatre écrans, avec une seule action principale chacun :

1. **Émulateurs** : ceux qui sont installés ; les autres derrière « Un autre émulateur ».
2. **Dossier** : lequel choisir pour cet émulateur, puis le sélecteur d'Android. Un mauvais dossier est refusé avec celui à choisir.
3. **Jeux** : ceux à confirmer d'abord. L'action suit l'état : montrer ses jeux, autoriser de nouveau, relire, ou « C'est bon ». Avec plusieurs profils, la question vient ici, une fois.
4. **Jeu** : pourquoi il est reconnu, à confirmer ou mis de côté.

La lecture des jeux ne bloque aucun écran, se compte et s'arrête. Un accès perdu s'affiche « Échec », à l'accueil aussi.

`[HYPOTHÈSE 2026-12-31]` Après le premier essai sur une vraie console :

- **Un seul émulateur à relier** : son dossier vient sans question ; « Un autre émulateur » mène à la liste, et B à l'accueil.
- **Sélecteur** : il s'ouvre sur le dossier des jeux du système (`ROMs/nds`), sur la console puis sur la carte SD, sinon sur le dossier de tous les jeux, sinon à la racine. Trouvé, le dossier est nommé à l'écran ; s'il est refusé, le sélecteur ne s'y rouvre pas.
- **Sans réseau** : l'appairage et l'accueil reprennent seuls au retour du réseau, et le disent. « Réessayer » reste là.
- **Porte** : à chaque étape, l'anneau va sur l'action à faire.
- **Arrière-plan** (10.5) : rien à faire ni à voir. Un réglage « Sauvegarder en arrière-plan », oui par défaut. Ce qui demande un choix se voit à l'ouverture.

`[HYPOTHÈSE 2026-12-28]` ECR-51 et ECR-53, construits par la 10.2 :

- **Accueil** : « Jouer avec {émulateur} » est l'action principale ; une phrase dit l'état de l'ensemble, le plus important d'abord. L'accueil synchronise seul à l'ouverture et au retour d'un jeu, sans bloquer. « Synchroniser maintenant » reste là.
- **Porte avant le jeu** : une seule chose à faire à la fois.
  1. La récupération. Si tout va bien, l'émulateur s'ouvre sans autre question, et un message bref nomme la partie reçue.
  2. « Fermez d'abord {émulateur} », seulement si une partie est à écrire. Le bouton ouvre la page d'Android ; au retour, la suite est automatique. L'écran rappelle de sauvegarder dans un jeu en pause. À partir de la deuxième fois, il propose l'accès à l'usage.
  3. Deux parties : les deux sont gardées ; le choix se fait sur le PC en attendant la 10.6.
  4. Partie non reçue : la cause, réessayer, ou jouer quand même.
- Hors ligne, le jeu s'ouvre en moins de 10 s, avec `gate.offline` en message bref par-dessus l'émulateur, sans attente de 3 s.
- **États** : les sept mots du vocabulaire, sur chaque jeu, avec une phrase qui les explique. Jaune pour une partie à sa place, rouge pour un échec ; le mot suffit sans la couleur.

`[HYPOTHÈSE 2026-12-31]` Mise à jour de l'application, construite par la 10.7 :

- **Accueil** : « Une nouvelle version de {produit} est prête. » et le bouton « Mettre à jour ». Jamais l'action principale : c'est « Jouer ». Rien d'autre ne le rappelle, ni notification ni fenêtre.
- **La première fois**, un écran prévient qu'Android demande un accord, une seule fois ; au retour de la page d'Android, la suite est automatique, comme à la porte avant le jeu.
- **Pendant** : l'avancement en pourcentage, ce qui va se passer ensuite (l'application se ferme, ou Android demande de confirmer sous Android 11), et ce qui reste en place. « Annuler » jusqu'à la fin du téléchargement ; quitter l'application arrête le téléchargement.
- **Après** : l'application s'est fermée, le joueur la rouvre ; un message bref dit qu'elle est à jour.
- **Tout seul** : console au repos, écran éteint, Wi-Fi. Le joueur ne voit que le message bref à l'ouverture suivante. Réglage « Mises à jour automatiques », oui par défaut.
- **Échec** : une phrase, « Réessayer » et « Retour ». Une vérification manquée ne se dit pas.

`[DÉCISION DE L'UTILISATEUR 2027-01-01]` **Le joueur, puis le jeu, puis la sauvegarde**, dans cet ordre. Ceci remplace l'accueil et le « sans nom à taper » décrits plus haut.

1. **« Qui joue ? »** s'ouvre toujours à l'ouverture de l'application, même quand le compte n'a qu'un joueur. Les voyageurs se tiennent autour du feu, chacun sa cape, puis la silhouette « Nouveau joueur ». L'anneau est sur le dernier joueur : un appui suffit, sans attente ni connexion. Un joueur sans nom s'appelle « Joueur 1 », et un bouton lui en donne un. Un nouveau joueur rejoint le feu et reçoit l'anneau ; il ne joue qu'une fois choisi, comme sur le bureau. L'écran ne vient jamais devant un choix qui attend (conflit, profil d'un émulateur), pendant la mise en route, au retour d'une autorisation, d'une installation ou de l'émulateur, ni quand Android recrée l'écran.
2. **L'étagère** remplace « Les jeux de … » et « Quelle sauvegarde ? » (détail plus bas).
3. **Sous la planche**, le jeu choisi : son nom, sa console, ses sauvegardes et « Jouer ».
4. **Nouvelle sauvegarde** : le nom d'abord, obligatoire, clavier déjà ouvert ; puis « Depuis le début » ou « Comme “…” », et cet appui la crée. « Retour » revient au nom, puis au jeu, sans rien écrire. Le clavier a les lettres accentuées de la langue.

- **« Jouer » n'ouvre l'émulateur qu'une fois la sauvegarde choisie en place.** Sinon l'écran dit pourquoi et propose la suite : fermer l'émulateur, choisir entre deux versions, réessayer (hors ligne, progression pas encore envoyée, licence en pause, arrivée impossible). Il propose aussi de jouer à celle qui est en place, par son nom.
- **Retour** (B) remonte ce chemin : sauvegardes, étagère, « Qui joue ? », puis sort. Le geste de retour d'Android va droit à « Qui joue ? ».
- **Capes** : rouge, bleu, vert, violet, orange, rose, turquoise, gris, selon le rang du joueur dans le compte ; jamais jaune, qui est la sauvegarde.
- **Mots** : « joueur » et « sauvegarde », jamais « profil » ni « partie » pour eux ; en espagnol, « partida » reste le mot d'une sauvegarde. Le « profil » d'un émulateur garde le sien.

`[DEMANDE DE L'UTILISATEUR 2027-01-01]` **L'étagère**, la même que sur le PC (ECR-16, ECR-17) : mêmes dessins, mêmes tailles, même étiquette pour un même jeu. Les valeurs communes sont dans `contracts/shelf/shelf-values.tsv`, que les essais des deux côtés relisent.

- **En haut** : le joueur, l'état de l'ensemble, « Réglages » ; puis les consoles du joueur, dès qu'il en a deux, et l'interrupteur « Cartouches / Jaquettes », toujours visible. Sur un écran bas (moins de 440 dp), tout tient sur une ligne, et l'état passe en bas.
- **La planche** : le dernier jeu joué d'abord, avec les jeux de sa console, puis console par console. L'ordre se fixe à l'ouverture. Le jeu choisi est en grand. Un jeu qui n'est pas « À jour » a une marque au coin. Au bout, la silhouette « Un jeu manque ? » mène aux émulateurs et à leurs dossiers.
- **Dessous** : le nom, la console, l'état s'il n'est pas « À jour », et « Jouer » ; puis une carte par sauvegarde, celle que le jeu ouvre en jaune, et « Nouvelle ». Prendre une carte ne change rien : l'anneau va sur « Jouer », et une phrase dit quelle sauvegarde s'ouvrira et laquelle est gardée. Plus bas : « Renommer », « Synchroniser maintenant », l'essai restant.
- **Sans défiler, sur un écran de 1240 × 1080** : « Jouer » et la première rangée de sauvegardes, nom et date ; les deux réponses de la question des jaquettes ; « Choisir la sauvegarde à reprendre », juste sous le nom du jeu. Le jeu choisi grandit ou rétrécit selon la hauteur libre ; les textes ne changent pas de taille. Un écran plus bas défile.
- **Manette** : croix et stick pour parcourir (le jeu sous l'anneau est le jeu choisi), L et R pour changer de console, A pour aller à « Jouer » puis pour lancer, B pour remonter, Y (ou X) pour passer des cartouches aux jaquettes. Les aides sont en bas de l'écran.
- **Doigt** : toucher un jeu le choisit, toucher une sauvegarde la prend, la planche glisse.
- **Images** : l'étagère s'affiche d'abord, les images ensuite, par petites lectures de 0,4 s, seulement quand rien d'autre n'est en cours. Aucune lecture quand SyncSave n'est pas à l'écran, donc jamais pendant un jeu. Elles viennent du jeu, de la sauvegarde, ou d'un dossier `covers` ou `Boxshelf Art` à côté du jeu, dans les dossiers déjà autorisés.
- **Jaquettes à télécharger** (AD-27) : la même question que sur le PC, la première fois en mode « Jaquettes ». En Wi-Fi seulement ; les données mobiles demandent un second accord, dans les réglages `[HYPOTHÈSE]`. Les réglages donnent aussi le lien du site et permettent de changer d'avis.
- **L'attente d'une jaquette** : comme sur le PC ; rien ne bouge en données mobiles sans l'accord du joueur, ni quand plus rien n'est demandé.
- **Au retour d'un jeu** : l'étagère revient avec ses images, même si Android a reconstruit l'écran. Le temps de relire une image, la fenêtre de la cartouche reste sombre ; l'étiquette dessinée n'apparaît que pour un jeu sans image.
- **Pas de recherche par nom** sur Android `[HYPOTHÈSE]` : elle demanderait un clavier ; L et R mènent à une console.
- **Mouvement** : le jeu pris grandit en trois pas et la planche glisse pour le centrer. Rien au repos.

`[DEMANDE DE L'UTILISATEUR 2027-01-01]` **« Jouer » ouvre le jeu choisi**, pas la liste de l'émulateur. Les refus d'avant passent toujours en premier.

- **Le jeu s'ouvre tout seul** quand une recette est prouvée pour l'émulateur, et que SyncSave sait quel fichier de jeu va avec la sauvegarde. Le bouton dit « Jouer ».
- **Sinon, l'écran le dit avant** `[HYPOTHÈSE]` : le bouton devient « Ouvrir {émulateur} », et une phrase au-dessus des sauvegardes dit quel jeu choisir dans sa liste. Un appui suffit, comme avant.
- **Prévu, mais impossible au dernier moment** (fichier du jeu disparu, émulateur ouvert entre-temps) : l'écran « Ce jeu ne s'est pas ouvert » dit quoi faire, avec « Ouvrir {émulateur} ». Jamais la liste par surprise.
- **L'émulateur s'arrête à l'ouverture** `[HYPOTHÈSE]` : si SyncSave réapparaît tout seul dans les 15 secondes, il demande « Ce jeu ne s'est pas ouvert ? » et propose la liste de l'émulateur. Aucun nouvel essai automatique.
- **RetroArch sans le cœur du jeu** `[HYPOTHÈSE]` : il reste sur un écran noir et ne dit rien, et Android ne laisse pas voir si le cœur est là. Au retour dans la minute, SyncSave demande « Ce jeu ne s'est pas ouvert ? », aide à fermer RetroArch, puis l'ouvre sur sa liste. Ce cœur n'est plus essayé ensuite. « Retour » continue comme si de rien n'était.
- **Retour** : quitter le jeu dans melonDS montre sa liste, puis SyncSave, comme quand on l'y ouvre à la main. Sous Android 11, sans l'accès à l'usage, le jeu mène droit à SyncSave : une liste jamais affichée y ferait redémarrer melonDS après « Forcer l'arrêt ». C'est aussi ce qui prouve, avec l'accès à l'usage, que le jeu est quitté (E10-REQ-37).

Règle d'une recette : le jeu ouvert ainsi lit et écrit **la même sauvegarde** que depuis la liste de l'émulateur. Sans certitude, pas de recette. Sources lues le 2027-01-01 :

| Émulateur | Le jeu s'ouvre tout seul | Ce que dit le code |
|---|---|---|
| melonDS, 2.0.0 à la version de nuit du 2027-01-01 | oui | `EmulatorActivity`, action `{paquet}.LAUNCH_ROM`, avec une adresse de SyncSave (`GameName.kt`) en `data`. `getRomAtUri` ouvre d'abord l'adresse pour comparer le fichier à ceux de sa liste, et rend son propre jeu, donc avec son dossier de sauvegarde. Un jeu qu'il ne connaît pas, il voudrait ensuite le lire, et rangerait sa sauvegarde dans son dossier privé : notre adresse ne s'ouvre qu'une fois, il répond donc « Could not find ROM » et n'écrit rien. Pas l'extra `PATH` : melonDS 2.0.1, fermé, lit alors sa liste pendant qu'il la remplit, et plante si d'autres jeux ont déjà été joués (constaté sur une console). Pas l'adresse du fichier lui-même : c'est le piège. Versions d'avant ou plus récentes : sa liste, tant que leur code n'est pas lu (melonDS-android, `FileSystemRomsRepository.kt`, `SharedPreferencesSettingsRepository.kt`, `EmulatorActivity.kt`). |
| RetroArch du site (`.aarch64`, `.ra32`, et `com.retroarch` du site) | seulement s'il est arrêté | `RetroActivityFuture`, avec les extras de `MainMenuActivity.startRetroActivity`, plus `ROM` et `LIBRETRO` : mêmes réglages, donc même dossier. Le cœur est celui du dossier de la sauvegarde. Déjà ouvert, la 1.22 se termine sans écrire la sauvegarde du jeu en cours (`onNewIntent`, `System.exit`), et les versions d'avant restent sur leur jeu (RetroArch, étiquettes v1.19.1 à v1.22.2, `platform_unix.c`). Jeu dans une archive, sauvegarde hors d'un dossier de cœur, Mupen64Plus-Next et bsnes-mercury : sa liste. |
| RetroArch de Google Play | non | Il n'a pas accès aux chemins du stockage. |
| Snes9x EX+, GBA.emu | non | Ouverts par l'adresse d'un seul fichier, ils ne connaissent pas son dossier et rangent la sauvegarde dans leur dossier privé (`EmuSystem.cc`, `updateContentSaveDirectory`, `fallbackSaveDirectory` ; `FS.cc`, `dirnameUri`). |
| Dolphin, PPSSPP, Azahar, Citra MMJ, Cemu, Eden, Citron, Eglantine | non | Leurs sauvegardes portent le numéro du jeu : SyncSave ne lit pas leurs jeux, et ne sait pas quel fichier ouvrir. |

Pistes lues dans le code, pas encore éprouvées, à reprendre quand SyncSave connaîtra les fichiers de ces jeux :

- **Dolphin** : `MainActivity` ouvre le jeu donné en `data` ou par l'extra `AutoStartFile` (`StartupHandler.kt`). Ses sauvegardes sont dans son dossier à lui, par numéro de jeu ; rester sur sa liste ne tient qu'au fichier manquant.
- **Eden** : l'action `dev.eden.eden_emulator.LAUNCH_WITH_CUSTOM_CONFIG`, extra `title_id`, cherche le jeu dans sa bibliothèque par son numéro, que SyncSave connaît déjà (`EmulationFragment.kt`, `CustomSettingsHandler.kt`, branche master). Mais Eden demande alors une confirmation à chaque lancement. Ni les versions publiées ni ses forks n'ont été vérifiés.

Le chemin d'un jeu ne se déduit pas de son adresse Android : SyncSave ouvre le fichier et demande son nom au noyau, comme melonDS le fait pour sa liste. Cela vaut aussi sur une carte SD. Le chemin n'est ni gardé, ni envoyé, ni journalisé (INV-1, INV-2).

## Parcours clés

Protagonistes fictifs, sauf le fondateur (UJ-2). Chaque parcours cite les parcours du PRD par leur identifiant.

### PARC-01 — Découvrir, s'inscrire, précommander

Sam lit un fil sur une communauté de consoles portables, sur son téléphone. (UJ-5, étape 1 ; E01 ; OKR-1, OKR-2)
1. Sam ouvre le lien `/en` ; il voit le titre B, « Never lose your progress again ».
2. Il fait défiler jusqu'à « Ce que nous ne synchronisons jamais » et « Appareils » : sa console sous muOS y figure.
3. Il touche « Rejoindre la liste d'attente », saisit son e-mail, coche le consentement (ECR-02) ; c'est fait, sans e-mail de confirmation à ouvrir.
4. Il répond au sondage en 20 s : PC Windows, console Linux (ECR-03).
5. **Point culminant :** sur ECR-05, il voit « Vous êtes sur la liste » et la précommande à côté ; il précommande la licence à 9 €, remboursable jusqu'à la livraison, paie dans la surcouche du marchand (ECR-04) et reçoit sa confirmation ; le vendeur lui envoie sa clé de licence par e-mail.
- Échec : paiement refusé par le fournisseur → retour sur ECR-04 avec le message du fournisseur ; l'inscription reste acquise.
- Suite, au lancement (conversion de la précommande, UJ-5 étape 2 ; E07) : Sam installe l'app ; sur ECR-10, il choisit `account.key` et colle la clé reçue du vendeur ; le compte est créé avec la licence active, sans essai. S'il avait déjà commencé un essai, il saisit la clé dans Réglages > Licence (ECR-26) ou dans ECR-06. (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]`

### PARC-02 — Installer et réussir la première synchro sur PC

Malik joue sur Eden sous Windows. Il veut sa partie sur son portable. (UJ-5 étape 3, UJ-1 étapes 1 à 3 ; E04, E03, E07, E08 ou E09 ; OKR-5, OKR-6 ; INV-14, INV-20)
1. Il installe l'app ; ECR-10 s'ouvre en français.
2. Il choisit « Commencer sur cet appareil » : le compte est créé sans rien saisir, ni mot de passe ni e-mail ; l'essai démarre.
3. Il choisit « Votre stockage », Nextcloud, et se connecte dans le navigateur (ECR-11).
4. La détection trouve Eden et 3 jeux en 10 s, sans chemin saisi (ECR-12, ECR-13).
5. Il clique sur « Continuer » ; le premier envoi part (ECR-15).
6. **Point culminant :** « Vos sauvegardes sont à l'abri. 3 sauvegardes. » Moins de 5 minutes se sont écoulées (palier Bon d'OKR-5) ; l'app propose « Ajouter un autre appareil » et rappelle qu'en essai le compte vit sur ses appareils reliés (`account.trial_hint`).
- Échec : le stockage refuse la connexion → message clair sur ECR-11, rien d'autre n'avance ; aucun émulateur trouvé → ECR-13 propose le sélecteur de dossier et la liste des émulateurs pris en charge.

### PARC-03 — Même PC : Eden puis Lichii

Le fondateur joue sur Eden, puis ouvre le même jeu dans Lichii. (UJ-2 ; E02, E04)
1. À la mise en route, ECR-13 annonce : « Eden et Lichii ont 2 jeux en commun : ils garderont la même sauvegarde. »
2. Il joue dans Eden et quitte le jeu ; la version part.
3. Le client recopie aussitôt la nouvelle version dans le dossier de Lichii, puisque Lichii est fermé et n'a rien de non envoyé `[HYPOTHÈSE : propagation locale immédiate ; ne dépend pas de l'accroche au lancement, OQ-17 ; à confirmer par l'architecte]`.
4. **Point culminant :** il ouvre Lichii, lance le jeu et retrouve sa progression, sans avoir rien fait. ECR-16 montre une seule ligne pour le jeu.
- Échec : Lichii est ouvert pendant la sortie d'Eden → le client attend sa fermeture et l'écrit ensuite ; si Lichii a aussi écrit, conflit « Eden sur ce PC » / « Lichii sur ce PC ».

### PARC-04 — Second PC : rapprochement et reprise

Malik installe l'app sur son portable, où Eden contient une vieille sauvegarde du même jeu. (UJ-1 étape 4, UJ-8 ; E02, E03, E04, E07 ; INV-17, INV-20)
1. Sur ECR-10, il choisit « J'utilise déjà {produit} sur un autre appareil » ; un code s'affiche. Sur son PC de bureau, onglet Appareils (ECR-21), il le saisit ; le portable rejoint le compte et le stockage du compte est repris (ECR-11 sauté, UXQ-5). (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]`
2. La détection trouve Eden ; le profil local a un autre UUID, traduit sans qu'il le voie.
3. ECR-14 : « Ce PC a déjà une sauvegarde de Jeu A que vous avez ailleurs. » Deux cartes : « Sur cet appareil · session inconnue · enregistrée en mars » et « Depuis PC de bureau · session 2 h 40 · envoyée hier ».
4. Il sélectionne la carte du PC de bureau et clique sur « Reprendre cette version ».
5. **Point culminant :** il lance Jeu A et reprend là où il s'était arrêté hier ; la vieille sauvegarde du portable est dans l'historique, étiquetée « Non reprise » (INV-8).
- Variantes : contenu identique → rapprochement sans question, ECR-14 sauté (UJ-8 étape 3) ; code expiré → le portable en affiche un nouveau ; PC de bureau hors de portée → saisie du code dans ECR-06, ou clé de licence sur ECR-10 s'il a acheté.

### PARC-05 — Appairer une console et reprendre dans le train

Inès joue à Pokémon dans RetroArch le soir sur son PC, puis dans le train sur sa console sous muOS. (UJ-3 ; E06, E07, E03)
1. Elle installe le paquet du client sur sa console et ouvre l'application ; sur ECR-40, elle garde le choix par défaut, « J'utilise déjà {produit} sur un autre appareil », et un code s'affiche.
2. Sur son PC, onglet Appareils, elle saisit le code (ECR-21) ; la console affiche « Console reliée à votre compte ».
3. Le soir, elle joue sur le PC ; la version part à la sortie.
4. Le matin, au Wi-Fi de la maison, elle lance Pokémon sur la console : la porte récupère la version en moins d'1 s, sans écran (ECR-42).
5. Dans le train, sans réseau, elle joue ; à l'extinction, ECR-45 indique « Envoi en attente ».
6. **Point culminant :** le soir, la console rattrape l'envoi au retour du Wi-Fi ; sur le PC, la ligne Pokémon repasse « À jour » avec « Depuis Console d'Inès ».
- Échec : Wi-Fi coupé à l'appairage → ECR-40 l'explique ; la console joue hors ligne avec une sauvegarde non vérifiée → conflit possible au retour, jamais de perte.

### PARC-06 — Steam Deck en mode Jeu : porte, partie, veille

Diego lance un jeu Dolphin depuis un raccourci non-Steam, interface en espagnol. (UJ-6 ; E05)
1. Il appuie sur Jouer ; la porte récupère la version de son PC (ECR-32), modale de 2 s « Obteniendo tu última partida guardada… ».
2. Le jeu démarre sur la dernière version.
3. Il met le Deck en veille en pleine partie ; le Wi-Fi coupe.
4. Il le rallume le lendemain, quitte le jeu ; l'envoi part dès le retour du réseau.
5. **Point culminant :** toast « 1 partida guardada subida » ; sur son PC, la sauvegarde est à jour avant qu'il ait pensé à vérifier.
- Échec : Decky ne peut pas retarder le lancement (OQ-20) → mode de repli de ECR-32.

### PARC-07 — Trancher un conflit

Inès a joué hors ligne sur sa console et sur son Steam Deck. (UJ-4 ; E02, E04, E05, E06 ; INV-3 à INV-7)
1. Elle lance le jeu sur le Deck ; la porte détecte le conflit.
2. ECR-33 montre deux cartes : « Sur cet appareil · session 0 h 40 · pas envoyée » et « Depuis Console d'Inès · session 1 h 55 · envoyée ce matin · date donnée par l'appareil, horloge peu fiable ».
3. Elle déplace le focus sur la carte de la console et maintient A ; la jauge se remplit.
4. **Point culminant :** toast « Version de Console d'Inès reprise. L'autre est dans l'historique. » ; le jeu démarre sur sa partie la plus avancée, et rien n'a disparu.
- Variante : elle appuie sur B → le jeu démarre avec la version du Deck ; le conflit reste dans « À trancher » (INV-18).

### PARC-08 — Revenir à une version précédente

Malik a écrasé sa partie dans le jeu lui-même (mauvais emplacement de sauvegarde). (INV-7, INV-8 ; E04, E05, E06)
1. Il ouvre Jeu A dans ECR-17.
2. Il repère dans l'historique la version d'hier soir (« PC de bureau · session 2 h 40 »).
3. Il clique sur « Reprendre cette version » ; ECR-20 rappelle que la version actuelle restera dans l'historique.
4. **Point culminant :** il confirme ; la version d'hier est écrite, la version actuelle est archivée, et sa partie de la veille est de retour.
- Échec : le jeu est ouvert → « La version sera reprise à la fermeture de {émulateur}. »

### PARC-09 — Échec visible et rattrapage

Le serveur Nextcloud de Malik est hors service pendant un week-end. (INV-9 ; E04, E08)
1. Après une partie, l'envoi échoue ; l'icône de la zone de notification passe au rouge.
2. Au bout de 15 min, notification système `failure.storage`.
3. ECR-24 indique la cause, la conséquence (« Votre sauvegarde locale n'a pas été modifiée ; 1 sauvegarde attend ») et l'action « Réessayer ».
4. **Point culminant :** lundi, le serveur revient ; l'envoi part seul, le problème disparaît d'ECR-24, l'icône repasse au vert.

### PARC-10 — Essai terminé : récupérer ses sauvegardes

L'essai de Sam se termine avant qu'il ait acheté. (INV-15 ; E07, E04, E05, E06)
1. Sur le bureau, ECR-27 s'affiche une fois : `licence.paused`.
2. Il choisit « Récupérer mes sauvegardes » ; les dernières versions sont écrites sur cet appareil (copie avant écriture).
3. **Point culminant :** il garde sa progression sans payer ; plus tard, « Acheter la licence » ouvre la page d'achat du site (OQ-3) et relance la synchro sans nouvelle mise en route : l'achat lancé depuis l'app est rattaché au compte, et la clé reçue du vendeur servira à retrouver le compte sur un appareil neuf (OQ-26) `[DÉCISION DÉLÉGUÉE 2026-12-07]`.

### PARC-11 — Émulateur hors emplacement par défaut, jeu à confirmer

Malik utilise une version portable de Dolphin dans un dossier à lui. (INV-14 et sa limite ; E03, E04 ; CM-4)
1. ECR-13 ne trouve pas Dolphin ; il clique sur « Un émulateur manque ? ».
2. ECR-25 : il choisit Dolphin dans la liste, puis son dossier avec le sélecteur natif ; rien à taper.
3. Le client vérifie la disposition et trouve 2 jeux ; l'un est « à confirmer » : « Cette sauvegarde semble être {jeu}. C'est bien ça ? »
4. **Point culminant :** il confirme ; les deux jeux passent « À jour ».
- Variante Switch : un jeu d'Eden absent du catalogue embarqué apparaît avec son TitleID (`catalog.unknown_title`) ; Malik le choisit dans la liste, et la ligne prend son nom (UXQ-7).

## Traçabilité

| Id | Epics | Invariants | Parcours PRD | OKR |
|---|---|---|---|---|
| ECR-01 à ECR-05, PARC-01 | E01, E07 (conversion de la précommande) | INV-1, INV-2, INV-13, INV-20 | UJ-5 | OKR-1, OKR-2, OKR-7 |
| ECR-06 | E07 | INV-15, INV-20 | UJ-3, UJ-5, UJ-8 | OKR-2, OKR-7 |
| ECR-10, ECR-11, ECR-15, PARC-02 | E04, E07, E08, E09 | INV-13, INV-14, INV-16, INV-19, INV-20 | UJ-1, UJ-5 | OKR-5 |
| ECR-12, ECR-13, ECR-25, PARC-11 | E03, E04 | INV-1, INV-2, INV-14 | UJ-1, UJ-2 | OKR-6 ; CM-4 |
| ECR-14, PARC-04 | E02, E03, E04, E07 | INV-3, INV-4, INV-5, INV-6, INV-7, INV-8, INV-17, INV-20 | UJ-1, UJ-8 | OKR-5 |
| PARC-03 | E02, E04 | INV-3, INV-14 | UJ-2 | OKR-3 |
| ECR-16, ECR-22, ECR-23, ECR-29 | E04 | INV-9 | UJ-1, UJ-2 | OKR-3, OKR-4 |
| ECR-17, ECR-20, ECR-34, ECR-44, PARC-08 | E02, E04, E05, E06 | INV-7, INV-8, INV-16 | UJ-4 | CM-1 |
| ECR-18, ECR-19, ECR-33, ECR-43, PARC-07, CONF-1 à CONF-10 | E02, E04, E05, E06 | INV-3, INV-4, INV-5, INV-6, INV-7, INV-8, INV-16, INV-17, INV-18 | UJ-4, UJ-8 | CM-1, CM-2 |
| ECR-21, ECR-31, ECR-40, PARC-05 | E04, E05, E06, E07 | INV-13, INV-20 | UJ-3, UJ-8 | OKR-5 |
| ECR-24, PARC-09 | E04, E08 | INV-9 | — | OKR-3 ; CM-1 |
| ECR-26 | E04, E07 | INV-13, INV-19, INV-20 | — | OKR-3 à OKR-6 (rapports anonymes, OQ-11) |
| ECR-27, PARC-10, [États de licence](#états-de-licence) | E04, E05, E06, E07, E09 (option hébergée terminée) | INV-15, INV-16 | UJ-5 | CM-5 |
| ECR-30, ECR-32, ECR-35, PARC-06 | E05 | INV-3, INV-9 | UJ-6 | OKR-3, OKR-4, OKR-5 |
| ECR-41, ECR-42, ECR-45, ECR-46 | E06 | INV-3, INV-9 | UJ-3 | OKR-3, OKR-4 |
| ECR-5x | E10 | — | UJ-7 | — (après le MVP) |

## Inspirations et anti-modèles

- **Repris de Steam Cloud :** l'invisibilité quand tout va bien, la porte avant le lancement, le choix entre deux versions. Amélioré : Steam montre surtout des dates ; ici la date n'est qu'un indice, la session mesurée et l'état d'envoi la remplacent.
- **Repris des menus de console :** barre d'aide des boutons, une colonne, focus épais.
- **Repris du flux d'appairage des télévisions :** code court affiché sur l'appareil sans clavier, saisi sur un appareil qui en a un.
- **Rejeté : « le plus récent gagne »** (Hoard, recherche D1) : c'est la cause des pertes que décrivent les joueurs.
- **Rejeté : fichier « gelé » à résoudre à la main** (RetroArch Cloud Sync) : le joueur ne doit jamais ouvrir un dossier.
- **Rejeté : paramétrage par dossier** (Syncthing) : aucun chemin à saisir, jamais.
- **Rejeté : notifications de réussite** : un envoi réussi ne mérite pas d'interrompre le joueur.
- **Rejeté : gamification, badges, mascotte** : c'est un outil de confiance.
