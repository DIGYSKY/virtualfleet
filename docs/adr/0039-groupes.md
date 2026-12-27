# ADR-0039 — Groupes d'instances

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-24
- **Décideur** : Claude, par délégation

## Contexte

Un groupe n'était qu'un mot sur chaque instance, qu'une faute de frappe suffisait à créer. Le cahier des charges demande qu'il porte des règles, des quotas, un réseau isolé et des actions sur l'ensemble (EF-20 à EF-24, EF-72), et un délai entre les VM au démarrage du nœud (reste d'EF-127).

## Décision

### Le groupe

- Un groupe se crée avant de servir. Un nom inconnu est refusé. Les groupes déjà utilisés sont créés par la mise à jour.
- Une instance est dans un seul groupe. `default` existe toujours et ne se supprime pas.
- Un projet ([ADR-0025](0025-deployer-depuis-git.md)) a le groupe de son nom, créé avec lui. Les règles d'un projet sont donc celles de son groupe.
- Un nom ne change jamais, comme celui d'un projet. Un groupe se supprime quand il est vide.
- Créer, régler, copier et supprimer demandent un administrateur. Démarrer, arrêter et redémarrer sont ouverts à un opérateur.

### Règles et quotas

- **Réseau et pool par défaut** : ils remplissent ce qu'une création ne dit pas. Ils sont écrits dans les réglages de l'instance : les changer ne touche pas aux instances qui existent.
- **Quotas** : processeurs, mémoire, disque, nombre d'instances. Ils comptent ce qui est demandé, même à l'arrêt, réplicas compris. Une instance dans une autre ne compte que dans le nombre : ses ressources sont celles de son hôte.
- Avec un quota de processeurs ou de mémoire, un conteneur doit avoir une limite. Le disque ne compte que pour les VM : Docker ne sait pas limiter celui d'un conteneur.
- Un quota refuse ce qui le dépasserait. L'abaisser sous l'usage actuel est permis : rien ne s'arrête, mais rien ne peut plus grandir.

### Réseau isolé

- Un groupe isolé a **son propre réseau**, un par moteur, créé avec sa première instance. Toutes ses instances y sont, et aucune autre. Docker et libvirt refusent d'eux-mêmes le trafic d'un réseau à l'autre : Amiral n'ajoute aucune règle de pare-feu.
- **Internet reste joignable** depuis le groupe, sauf avec `internet=off`. C'est alors un autre réseau : en changer coupe aussi les instances un moment.
- Une sauvegarde ([ADR-0035](0035-sauvegardes.md)) revient sur le réseau de son groupe d'aujourd'hui, et compte dans ses quotas. Si le groupe a disparu, elle revient dans `default`, avec un avertissement.
- Une instance ne s'adopte pas dans un groupe isolé, car l'adoption garde son réseau : elle s'adopte ailleurs, puis change de groupe.
- Le réseau qu'une application Compose a pour elle ([ADR-0027](0027-docker-compose.md)) fait partie du groupe de son projet.
- Isoler un groupe qui a des instances les fait changer de réseau : les conteneurs sont recréés et les VM redémarrent, après accord. Une adresse fixe est à retirer avant.
- **La règle explicite est un point d'entrée** : `from=web` n'y laisse passer que les instances du groupe isolé `web`. Il mène à n'importe quelle instance, VM ou conteneur, sans relier les réseaux. Un port publié sur le nœud reste ouvert à tous, groupes compris. Un groupe cité par un `from=` ne peut être ni supprimé ni rouvert.
- `default` ne s'isole pas : son réseau est celui de tout le monde.

### Réseau d'un projet

- **Un nouveau projet est isolé**, sauf avec `isolated=off` ou la case décochée. Ses applications se joignent par leur nom, et aucun autre projet ne les joint. Leurs domaines, leurs ports publiés et Internet restent ouverts.
- **Un projet existant garde son réseau.** L'isoler est un choix, car ses applications sont recréées : le bouton de sa page annonce d'abord ce qui s'arrête.
- Si un groupe de ce nom existe déjà, le projet en garde les règles, isolé ou non, et le dit.
- Le groupe d'un projet supprimé part avec lui, isolé ou non, sauf s'il a d'autres règles, une description, des instances, ou s'il est cité par un `from=`.

### Ordre et actions groupées

- Une instance dit après lesquelles elle démarre (`after=db`) et combien de temps attendre avant (`delay=30s`). Compose le remplit depuis `depends_on`. Partager le réseau d'un conteneur vaut dépendance. Une boucle ou un nom inconnu est refusé ; un nom qui n'existe plus est ignoré. Les bornes sont 50 noms et une heure.
- Le délai ne compte que pour un démarrage groupé, une copie de groupe ou le démarrage du nœud. Pendant ce délai, l'instance est occupée et l'attente ne s'annule pas.
- **Démarrer** suit cet ordre, et attend qu'un conteneur dont dépendent d'autres soit prêt. Si l'une échoue, celles qui en dépendent ne sont pas tentées. **Arrêter** suit l'ordre inverse, sans s'arrêter à un échec.
- **Redémarrer** redémarre une par une celles qui tournent, dans l'ordre, sans tout arrêter d'abord : la coupure est plus courte.
- Une action part pour toutes ou pour aucune. Ce qui est dans une instance du groupe suit celle-ci.
- **Copier un groupe** copie ses instances arrêtées dans un nouveau groupe, avec ses règles et son ordre. `lab-web` devient `essai-web`, et `web` aussi. Sur un réseau isolé, chaque copie répond aussi à l'ancien nom de l'original : un programme qui cherche `db` trouve la copie. Les points d'entrée et les réplicas ne sont pas copiés. Le groupe d'un projet ne se copie pas : ses applications viennent de leurs dépôts.

### Démarrage du nœud

- libvirt démarre toutes les VM ensemble. Une VM qui a `after` ou `delay` est démarrée par Amiral à la place, dans l'ordre. Un échec n'empêche pas les suivantes.
- Les autres restent à libvirt, qui les démarre même si Amiral ne tourne pas.

## Conséquences

- Une VM avec un ordre ou un délai ne démarre pas avec le nœud si Amiral ne tourne pas.
- Docker démarre ses conteneurs ensemble : l'ordre ne vaut pour eux qu'avec les actions groupées, ou s'ils précèdent une VM.
- Une instance d'un groupe isolé joint encore le nœud lui-même, donc ses ports publiés et ses points d'entrée ouverts à tous.
- Un pare-feu du nœud qui refuse les connexions entrantes refuse aussi celles des instances vers un point d'entrée.

## Alternatives écartées

- Isoler aussi les projets existants à la mise à jour : leurs applications s'arrêteraient un moment, et celles qui en joignent d'autres seraient coupées sans prévenir.
- Créer un groupe au premier usage : une faute de frappe échapperait aux quotas et à l'isolement.
- Relier un groupe à un autre par leurs réseaux : l'ouverture serait dans les deux sens et sur tous les ports, et un conteneur ne peut pas joindre une VM ainsi.
- Ajouter des règles dans les chaînes de Docker et de libvirt : ils les réécrivent, et l'administrateur a les siennes.
- Ranger l'ordre dans le groupe, en étapes numérotées : il faudrait les revoir à chaque ajout.
- Faire démarrer toutes les VM par Amiral : une panne d'Amiral les laisserait toutes arrêtées.
