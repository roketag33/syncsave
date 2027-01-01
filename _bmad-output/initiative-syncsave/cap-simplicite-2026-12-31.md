# Cap produit : pour monsieur tout le monde (2026-12-31)

Dit par l'utilisateur pendant le premier essai réel, sur son PC et sa Retroid. Ce sont des exigences, au même titre que `NOTES-REPRISE.md` §3.

## Ce qu'il veut

- L'application est faite pour monsieur tout le monde : le moins de choses à faire possible, jamais une galère, aucun terme technique.
- Le parcours : installer sur A, créer un compte ; installer sur B, se connecter ; chaque appareil trouve ses jeux et ses sauvegardes. Ce qui n'est pas trouvé, le joueur en montre le dossier.
- Une sauvegarde sur A et une autre sur B : l'application se débrouille, ou demande laquelle garder, ou garde les deux. Un compte peut avoir plusieurs sauvegardes d'un même jeu.
- Des profils dans un compte (deux personnes), sans doute dans la version payante.
- Choisir la sauvegarde que l'on veut, peut-être avant de lancer le jeu.
- « C'est tout, pas plus. Pour l'instant, on reste là-dessus. »
- Dit plus tard le même jour : l'application sauvegarde en arrière-plan, sans que l'interface soit ouverte, sur PC comme sur Android ; mais elle ne reste pas ouverte au point de gêner celui qui joue.

## Où on en est (fin du 2026-12-31, branche `appli-bureau-voyage`)

| Étape du joueur | Aujourd'hui | Ce qui manque |
|---|---|---|
| Installer sur A, créer un compte | un bouton, rien à remplir | rien |
| Installer sur B, se connecter | un code affiché sur B, saisi sur A ; tout reprend seul au retour du Wi-Fi | rien |
| Trouver les jeux, PC | automatique ; un émulateur portable est trouvé la première fois qu'il s'ouvre, ou dans le dossier montré | rien |
| Trouver les jeux, Android | un dossier par émulateur (règle d'Android) ; le sélecteur s'ouvre au bon endroit, un seul émulateur vient sans question | DraStic, My Boy!, Pizza Boy : dossiers fermés ou format à convertir |
| Reconnaître les jeux | leur nom est lu sur l'appareil, sans question : Switch, DS, 3DS, GameCube, Wii, Wii U, PSP, PS3, Vita et tout ce qui porte le nom de la ROM | noms des cartes PS2 |
| Recevoir ses parties sur un appareil neuf | RetroArch, melonDS, Eden, Lichii, Dolphin GameCube, PPSSPP, portages, mGBA | sur Android, le dossier du jeu doit exister ; Wii, 3DS et Wii U : lancer le jeu une fois |
| Deux parties différentes | une ancienne version du compte se met à jour seule ; sinon on choisit, ou on garde les deux, sur PC comme sur la console | rien |
| Plusieurs sauvegardes par jeu | des parties nommées, dont une en cours, sur tous les appareils (AD-25) | rien |
| Choisir avant de jouer | dans la page du jeu, sur PC et console | un choix au lancement même |
| Sauvegarder sans y penser, PC | le moteur tourne avec la session, en priorité basse ; fenêtre fermée, la vue web s'éteint et ne revient que pour prévenir d'un choix ou d'un échec | rien |
| Sauvegarder sans y penser, Android | de brefs travaux d'Android (story 10.5) : à la sortie de l'application, cinq minutes après le lancement d'un jeu, puis tous les quarts d'heure ; ni service ouvert ni notification permanente ; réglage pour l'arrêter | Android ne garantit pas l'heure : 15 minutes au mieux ; une sauvegarde venue d'ailleurs n'est écrite qu'émulateur arrêté |
| Profils | « Qui joue ? » s'ouvre en premier, même avec un seul joueur (2027-01-01, bureau) | réservés à la version payante `[HYPOTHÈSE]` : aujourd'hui ouverts à tous |

## Émulateurs gérés

79 fiches au catalogue, chemins vérifiés dans le code de chaque émulateur. Aucun essai réel hors Eden, Lichii, Dolphin GameCube, melonDS et la détection de Cemu.

- **PC et Linux** : Eden, Lichii, Eglantine, Citron, Ryujinx, Azahar, Cemu, Dolphin, melonDS, mGBA, VBA-M, Snes9x, DuckStation, PCSX2, PPSSPP, RPCS3, Vita3K, shadPS4, les trois portages Zelda, et RetroArch (46 cœurs).
- **Android** : melonDS, RetroArch, Eden, Eglantine, Citron, Dolphin, PPSSPP, Azahar, Citra MMJ, Cemu, Snes9x EX+, GBA.emu.
- **Abandonnés, gérés tant que leur successeur n'a pas de sauvegarde** : yuzu, Suyu, Sudachi, Citra, Lime3DS.

## Règles qui en sortent

- Un jeu sur disque est reconnu par le nom de son fichier, pas par son contenu : le même disque compressé autrement resterait sinon un autre jeu.
- Un émulateur abandonné ne crée jamais de choix à lui seul.
- Un jeu jamais lancé sur un appareil n'est pas un échec : il attend, et seulement si l'émulateur montre ce jeu.

Questions à lui poser : combien de parties par jeu dans la version gratuite ; les profils réservés ou non à la version payante.
