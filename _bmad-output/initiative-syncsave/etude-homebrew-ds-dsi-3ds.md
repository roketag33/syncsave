# Étude : SyncSave sur de vraies DS, DSi et 3DS

Note du 2026-12-28, sans code. Question de l'utilisateur : après melonDS sur la Retroid et le PC, peut-on faire un programme pour les consoles elles-mêmes ?

## Ce qui est réaliste

| Console | Réseau | Sauvegardes accessibles | Avis |
| --- | --- | --- | --- |
| 3DS | Bibliothèques curl et Mbed TLS [prêtes pour la 3DS](https://github.com/devkitPro/pacman-packages/tree/master/3ds) | Cartouches DS et 3DS, jeux téléchargés, déjà gérés par [Checkpoint](https://github.com/BernardoGiordano/Checkpoint) ; fichiers `.sav` de la carte SD | Réaliste |
| DSi | WPA2 possible ; Mbed TLS et libcurl [empaquetés par BlocksDS](https://blocksds.skylyrac.net/tutorial/advanced/wifi/) | Fichiers `.sav` de la carte SD, écrits par [nds-bootstrap](https://github.com/DS-Homebrew/nds-bootstrap) ; cartouches par [GodMode9i](https://github.com/DS-Homebrew/GodMode9i) | Possible, à prouver par un essai |
| DS, DS Lite | [Pas de WPA2](https://blocksds.skylyrac.net/tutorial/advanced/wifi/) : réseau ouvert ou WEP | Fichiers `.sav` de la carte du linker | À écarter en réseau direct |

- **Format.** Un `.sav` de cartouche ou de nds-bootstrap devrait être la mémoire brute que lit melonDS `[HYPOTHÈSE : à vérifier octet pour octet sur un vrai fichier]`.
- **DS d'origine.** Demander au joueur d'ouvrir son Wi-Fi pour elle serait une mauvaise idée. Le bon chemin est la carte SD du linker, lue par le PC.
- **Mémoire.** Une DS a très peu de mémoire vive et une DSi un peu plus : le chiffrement tient peut-être sur DSi, aucune mesure n'a été trouvée.
- **Jeu en cours.** Un programme homebrew ne tourne pas pendant le jeu : le joueur le lancerait avant et après.

## Outils et licences

Checkpoint, GodMode9i, nds-bootstrap et TWiLight Menu++ sont sous GPL-3.0 : reprendre leur code imposerait cette licence à notre programme. Mbed TLS (Apache) et curl (licence MIT/curl) ne posent pas ce problème. Checkpoint exécute aussi des scripts, avec accès aux sauvegardes et au réseau, et en fournit un pour Google Drive : c'est le plus court chemin pour un essai, sans programme à écrire.

Ces consoles demandent une modification par le joueur. SyncSave ne fournirait ni ROM, ni clé, ni firmware, et ne guiderait pas cette modification (INV-2).

## Ordre conseillé

1. **Android** (stories 10.4 et 10.2) : c'est la console que l'utilisateur a déjà en main.
2. **Dossier d'une carte SD sur le PC** : SyncSave lit les `.sav` de nds-bootstrap ou d'un linker quand la carte est dans le PC. Presque tout existe déjà (story 3.7), et cela sert les trois consoles.
3. **Script Checkpoint pour la 3DS** : un essai court, pour prouver l'échange avec le Service.
4. **Programme 3DS propre**, seulement si l'essai plaît.
5. **DSi** ensuite, après un essai de chiffrement. **DS d'origine** : rester à l'étape 2.

## Non vérifié

Versions de TLS admises par le Service face à Mbed TLS 2.28 sur 3DS, vitesse et mémoire réelles, comportement sur du vrai matériel, licence exacte de libctru et de DSWiFi.
