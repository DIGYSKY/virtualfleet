# ADR-0066 — Récupérer un seul fichier d'une sauvegarde

- **Statut** : Accepté ; la lecture des anciennes sauvegardes à la demande seulement est choisie par Lilyan le 2026-12-29
- **Date** : 2026-12-29
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Pour retrouver un fichier effacé, il fallait restaurer toute la sauvegarde sous un autre nom, puis aller le chercher (ticket 352). Or un volume est une seule archive, compressée puis chiffrée ([ADR-0035](0035-sauvegardes.md)) : rien n'y est accessible sans lire ce qui précède, et rien ne dit ce qu'elle contient.

## Décision

**Chaque sauvegarde d'un conteneur garde la liste de ses fichiers**, dans une partie de plus, compressée et chiffrée comme les autres. Elle est faite au passage, pendant la copie : la sauvegarde ne lit rien deux fois. Si la liste échoue, la sauvegarde est gardée sans elle.

**Le format des sauvegardes ne change pas de numéro.** Une version plus ancienne ignore cette partie.

**Une sauvegarde plus ancienne n'est lue que si quelqu'un le demande.** Il faut la lire en entier, ce qui prend du temps et peut être facturé par un hébergeur S3. L'interface le dit, avec la taille, avant de commencer.

**Une liste ouverte reste sur le nœud une heure**, chiffrée, dans un fichier sans nom qui disparaît avec le serveur. Huit au plus sont gardées.

**Un fichier ou un dossier se télécharge, ou se remet en place.** Les chemins sont ceux que voit le conteneur.

**Remettre en place écrit dans le volume de l'instance, sans l'arrêter ni la recréer.** Le fichier du même nom est remplacé, avec son propriétaire et ses droits. Pour un dossier, ce qui a été créé depuis reste, et les dossiers qui existent gardent leurs droits. Ce que contient l'instance est d'abord sauvegardé, comme pour toute restauration.

**Docker fait l'écriture**, par un conteneur qui ne démarre jamais et qui monte le volume. Les liens et les chemins de l'archive ne peuvent donc pas sortir du volume. Docker refuse aussi de remplacer un dossier par un fichier.

**Réservé aux administrateurs**, comme le reste des restaurations. Le journal d'audit garde le chemin de chaque téléchargement et de chaque remise en place.

## Conséquences

- Prendre un fichier à la fin d'un gros volume demande de lire tout ce qui le précède.
- Un programme qui a le fichier ouvert peut ne pas voir le changement. L'interface le dit, et déconseille ce moyen pour les fichiers d'une base de données.
- Un lien vers un autre fichier ne se télécharge pas : il faut choisir le fichier. Dans un dossier, les liens restent des liens.
- Un fichier qui a plusieurs noms revient avec son contenu, même si le nom qui le portait est hors du dossier choisi.
- Une instance supprimée n'a plus de volume : ses fichiers se téléchargent seulement.
- Les VM et les instances à l'intérieur d'une autre restent hors de portée : leur sauvegarde est faite de disques.

## Alternatives écartées

- **Une archive par fichier** : trop de fichiers sur un NAS ou un stockage S3, et un nouveau format.
- **Un index des positions dans l'archive** : le chiffrement et la compression ne permettent pas d'y sauter.
- **Garder les listes dans la base de VirtualFleet** : elle grossirait de millions de lignes, et une sauvegarde relue ailleurs n'aurait plus la sienne.
- **Lire d'office les anciennes sauvegardes** : des heures de lecture, parfois facturées, pour un besoin rare.
- **Lancer un programme dans le conteneur pour écrire le fichier** : beaucoup d'images n'ont ni shell ni `tar`.
