# ADR-0035 — Sauvegardes et restauration

- **Statut** : Accepté ; le besoin est de Lilyan, les détails sont à confirmer
- **Date** : 2026-12-24
- **Décideur** : Lilyan, et Claude par délégation
- **Complété par** : [ADR-0061](0061-sauvegardes-vers-s3.md), pour S3 et les deux destinations par plan

## Contexte

Amiral crée des VM et des conteneurs, les modifie et les supprime, mais ne garde aucune copie de leurs données (ticket 211). Il ne sait pas non plus sauvegarder son propre état (ENF-12, ticket 81). Une sauvegarde n'est utile que si la restauration marche, et une restauration écrase des données : c'est l'action la plus dangereuse d'Amiral avec la suppression.

## Décision

**Une destination est un dossier du nœud** : un autre disque, ou un NAS que le système monte. Amiral y écrit un fichier témoin, `amiral-backups.json`, quand on l'ajoute. Sans ce fichier, il refuse d'écrire. Un NAS démonté donne donc une erreur, au lieu de remplir le disque du système.

**Chaque sauvegarde est complète et se suffit.** C'est un dossier `<instance>/<sauvegarde>/`, avec un manifeste et un fichier par disque ou par volume. Tout est compressé avec zstd puis chiffré avec age. Le manifeste contient les réglages de l'instance et l'empreinte de chaque fichier. Il est écrit en dernier : un dossier sans manifeste est une sauvegarde interrompue, qui ne compte pas.

**Tout est chiffré, avec une clé propre au nœud**, `backup.key`, dans le dossier d'état. Les réglages contiennent des mots de passe, et un NAS est souvent lisible par d'autres. Sans cette clé, les sauvegardes sont perdues : l'interface demande de la copier ailleurs tant que personne ne l'a fait. Les fichiers s'ouvrent aussi sans Amiral, avec les outils `age` et `zstd`.

**Une VM allumée est sauvegardée sans l'arrêter.** Si son agent invité répond, il fige les systèmes de fichiers le temps de fixer l'instant de la copie. libvirt copie ensuite les disques dans un volume temporaire du pool, qu'Amiral envoie vers la destination. Sans agent, la copie est comme après une coupure de courant, et la sauvegarde le dit.

**Un conteneur est mis en pause pendant la copie de ses volumes.** Une base de données retrouve alors ses fichiers comme après une coupure, ce qu'elle sait réparer. On peut choisir de l'arrêter proprement (`mode=stop`) ou de ne pas le toucher (`mode=live`). Les dossiers du nœud montés dans le conteneur ne sont pas copiés : ils peuvent contenir tout le système. La sauvegarde les cite. Une image construite sur le nœud est copiée aussi, puisqu'aucun registre ne l'a.

**Une seule sauvegarde à la fois**, dans une file. Pendant la sienne, l'instance ne peut pas être modifiée par Amiral. On peut l'annuler.

**La restauration se fait à côté ou sur place.**

- *À côté* : une nouvelle instance, comme une copie (ADR-0020). Rien n'est touché. C'est le choix proposé d'abord.
- *Sur place* : les données et les réglages reviennent à ce qu'ils étaient. Le nom, le groupe, la protection et la description restent.

**Rien n'est écrasé avant d'avoir relu la sauvegarde en entier**, empreintes comprises. Avant une restauration sur place, l'instance est arrêtée et son état du moment est sauvegardé aussi, pendant 7 jours. On ne peut s'en passer qu'en le demandant (`safety=no`).

- Pour une VM, les disques restaurés sont de nouveaux volumes. Les anciens ne sont supprimés qu'une fois la VM redémarrée. Si elle ne démarre pas, elle retrouve les anciens.
- Pour un conteneur, les volumes gardent leur nom, que d'autres connaissent. Ils sont donc supprimés puis remplis. Si cela échoue, Amiral remet la sauvegarde qu'il vient de faire.
- Un volume qu'Amiral n'a pas créé, ou qu'un autre conteneur utilise, fait refuser la restauration sur place (ADR-0008).

**Un plan sauvegarde à heure fixe** des instances, des groupes ou tout, certains jours, à l'heure du nœud. Il garde les N dernières sauvegardes, celles de moins de N jours, ou les deux : une sauvegarde ne part que si aucune des deux règles ne la garde. Il ne supprime que ses propres sauvegardes, et jamais la dernière qui a réussi. Une exécution manquée, serveur éteint, est rattrapée au démarrage.

**Une sauvegarde qui échoue donne une alerte**, jusqu'à la prochaine qui réussit pour la même instance.

**L'état d'Amiral se sauvegarde en une commande**, `amiral backup-state FICHIER`, ou avec un plan (`state=yes`). C'est un seul fichier, chiffré de la même façon : la base, `secret.key`, le jeton et le certificat. `amiral restore-state FICHIER --key backup.key` le remet, serveur arrêté. La commande vérifie d'abord que la base s'ouvre avec sa clé, et met de côté les fichiers présents sans les supprimer.

**Une destination peut être relue.** Après une réinstallation, Amiral retrouve les sauvegardes qu'elle contient.

## Conséquences

- La copie d'une VM allumée prend temporairement, dans le pool, la place de ses données. La place est vérifiée avant.
- Une sauvegarde complète prend plus de place qu'une sauvegarde différentielle. En échange, en supprimer une n'en abîme aucune autre.
- Ne sont pas sauvegardés : la mémoire d'une VM, ses variables UEFI, son TPM, ses instantanés, et les attributs étendus des fichiers des volumes. Une restauration sur place garde les variables UEFI et le TPM.
- Une instance imbriquée ne se sauvegarde pas seule : on sauvegarde la VM qui la contient.
- Une instance externe doit être adoptée d'abord.
- Le disque de données d'une application déployée par script ne se restaure pas sur place : on restaure à côté.

## Alternatives écartées

- S3 dès maintenant : il faut un compte et des identifiants. Le format s'y prête, et une destination pourra le devenir.
- restic ou borg : un programme de plus à installer et à suivre, avec son propre dépôt et son propre mot de passe. La déduplication manquera si les sauvegardes deviennent nombreuses.
- L'incrémental de libvirt : une chaîne de fichiers dont chacun dépend des précédents, et des repères à garder dans les disques.
- Une commande avant la sauvegarde, comme `pg_dump` : utile, mais elle s'exécute dans l'instance avec tous les droits. À décider avec Lilyan.
- Une copie des volumes à côté avant de les remplacer : le double de place sur le nœud, alors que la sauvegarde de sécurité rend le même service.
