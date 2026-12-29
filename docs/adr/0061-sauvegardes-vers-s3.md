# ADR-0061 — Sauvegardes vers un stockage S3

- **Statut** : Accepté ; le besoin est de Lilyan, les deux destinations par plan et la limite de débit sont confirmées par Lilyan le 2026-12-29
- **Date** : 2026-12-29
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Une destination est un dossier du nœud, sur un autre disque ou un NAS ([ADR-0035](0035-sauvegardes.md)). Un vol ou un incendie emporte alors le nœud et ses sauvegardes. Il faut une copie ailleurs, sans imposer un hébergeur (ticket 342).

## Décision

**Une destination peut être un bucket S3**, chez n'importe qui. VirtualFleet n'utilise que ce que tous les stockages compatibles savent faire : signature v4, bucket dans le chemin, liste, lecture, écriture, suppression, envoi en morceaux de même taille.

**Le format ne change pas** : mêmes fichiers, mêmes noms, chiffrés sur le nœud avant de partir, manifeste écrit en dernier. Le fichier témoin sert aussi : une adresse qui mène à un autre stockage est refusée. Copier un dossier de sauvegardes vers un bucket, ou l'inverse, donne donc une destination valable.

**Le client S3 est écrit ici** (`internal/s3`), avec la signature qui servait déjà à Route 53 (`internal/sigv4`). Il reprend un envoi ou une lecture coupés, abandonne une connexion qui ne donne plus rien, et n'attend pas plus de deux minutes un stockage absent.

**À l'ajout**, VirtualFleet écrit, relit et efface un fichier, puis dit ce qui est refusé. Il demande la région au stockage. `http://` est accepté avec un avertissement, pour un réseau privé.

**Les clés sont chiffrées dans la base** avec `secret.key`, et ne ressortent jamais. Dans `vfctl`, elles viennent d'un fichier, pas de la ligne de commande.

**Un plan peut envoyer à deux destinations.** L'instance n'est lue qu'une fois ; la seconde destination reçoit une copie de la première sauvegarde, après les autres sauvegardes. Si la première échoue, la seconde lit l'instance elle-même. Chacune a son alerte, et sa propre application des règles de conservation.

**Un conteneur n'attend pas le réseau.** Ses volumes sont copiés, chiffrés, dans `transfers/` du dossier d'état, puis envoyés une fois le conteneur reparti. La place est vérifiée pendant la copie. En `mode=live`, l'envoi est direct. Une VM a déjà sa copie dans le pool.

**Une restauration vérifie tout avant de toucher aux données**, comme depuis un dossier. S'il y a la place, elle télécharge d'abord les fichiers ; sinon elle les lit deux fois.

**Une limite de débit** par destination, en Mbit/s, ne vaut que pour l'envoi. Il n'y en a pas par défaut.

**`vfctl fetch-state` lit le dernier état depuis une destination, sans serveur.** Après la perte du nœud, il suffit des clés du stockage et de `backup.key`.

## Conséquences

- Il faut, sur le nœud, la place d'une copie compressée du plus gros conteneur.
- Un disque ou un volume ne dépasse pas 671 Go une fois compressé : 10 000 morceaux de 64 Mio, la limite de S3.
- Qui a les clés du stockage peut effacer les sauvegardes. Un verrou ou des versions se règlent chez l'hébergeur.
- Une restauration télécharge tout, et certains hébergeurs le facturent.
- Les essais automatiques passent avec un vrai Garage, pour un conteneur et pour une VM. Aucun autre stockage n'a été essayé.

## Alternatives écartées

- **Le SDK d'AWS ou celui de MinIO** : des dizaines de modules pour six requêtes, et le SDK d'AWS active des contrôles que d'autres stockages refusent.
- **Monter le bucket avec rclone ou s3fs** : un programme à installer, et des erreurs d'écriture qui ne remontent pas toujours.
- **Lire l'instance une fois par destination** : deux pauses, et deux sauvegardes qui diffèrent.
- **Envoyer aux deux destinations en même temps** : la plus lente retiendrait l'instance.
- **Des sauvegardes différentielles** : elles économiseraient l'envoi, mais changent le format. À décider à part.
