# ADR-0050 — Secrets remis dans un fichier

- **Statut** : Proposé. Contenu de la version 1.1 validé par Lilyan, détails choisis par Claude et à confirmer
- **Date** : 2026-12-27
- **Décideurs** : Lilyan pour le besoin, Claude par délégation pour le détail

## Contexte

Un secret partagé ([ADR-0042](0042-secrets-partages.md)) arrive dans une variable. Elle se lit avec `docker inspect`, passe à tous les programmes que le premier lance, et finit souvent dans un rapport d'erreur. Beaucoup d'images savent lire un fichier à la place, avec une variable en `_FILE`.

Docker n'a de secrets en fichier qu'avec Swarm. Docker Compose monte un fichier du nœud, ce qui ne marche pas quand le moteur est ailleurs, dans une VM ou un autre conteneur.

## Décision

### Le choix

- Pour chaque secret d'un conteneur : une variable, `env-secret.VARIABLE=secret`, ou un fichier, `file-secret.CHEMIN=secret`. Un nom sans dossier va dans `/run/secrets`. L'interface a une case à cocher, et l'API le réglage `file_secrets`.
- Cela vaut pour un conteneur, pour une application construite avec un Dockerfile et pour chaque service d'un projet Compose. La partie `secrets:` d'un fichier Compose donnait déjà des fichiers, et continue de le faire. Les secrets de construction passaient déjà par un fichier que l'image ne garde pas.
- La variable reste le choix par défaut : un programme qui ne sait pas lire un fichier ne démarrerait plus.
- VirtualFleet n'ajoute pas de lui-même la variable en `_FILE` : son nom dépend de l'image. L'interface l'explique.

### Le fichier

- Les fichiers sont dans **un volume Docker propre à chaque conteneur**, rempli avant son démarrage par un conteneur qui ne tourne jamais. Chacun est monté seul, en lecture seule. Le volume passe par l'API de Docker : il marche donc aussi dans un Docker imbriqué et avec une racine en lecture seule.
- Un conteneur recréé a un nouveau volume. L'ancien garde le sien, ce qui permet de revenir en arrière, puis il est supprimé.
- Ce volume n'apparaît ni dans la liste des volumes, ni dans les sauvegardes, ni dans les copies.
- **Le fichier est lisible par tout utilisateur du conteneur** (mode 0444, comme avec Compose et Swarm). VirtualFleet ne sait pas toujours sous quel compte un programme lira le fichier : une image démarre souvent en administrateur, puis change de compte.

### La valeur

- Aucune réponse de l'API ne contient la valeur, sauf la lecture tracée d'un secret. Elle n'est ni dans les variables, ni dans `docker inspect`, ni dans le journal, ni dans l'image.
- Changer un secret n'arrête rien : VirtualFleet propose la relance, comme pour une variable. Le fichier ne change pas sous un programme qui tourne.
- **Une restauration est refusée si le secret n'existe plus.** Une variable garde alors la valeur de la sauvegarde ; un fichier n'a nulle part où la montrer, et personne ne saurait qu'elle est là. Il suffit de recréer le secret.
- Un aperçu de pull request ne reçoit jamais le secret de l'application : il attend une valeur à lui, donnée sous le chemin du fichier.

## Conséquences

- La valeur est écrite en clair sur le disque du nœud, dans le dossier de Docker. Qui est administrateur du nœud, ou a accès à son Docker, peut la lire. C'était déjà le cas des variables : le gain porte sur les programmes, les journaux et les copies d'écran, pas sur le nœud. Un `tmpfs` ne suffirait pas, car il se vide à chaque arrêt du conteneur.
- Un secret remis dans un fichier demande de recréer le conteneur, comme une variable.
- `secret-file.NOM=` existe déjà pour les applications et veut dire autre chose : lire la valeur d'un secret dans un fichier de l'administrateur. D'où le mot `file-secret.`.
