# ADR-0041 — Adresse gardée par une VM, conteneur sur plusieurs réseaux

- **Statut** : Accepté
- **Date** : 2026-12-24
- **Décideur** : Claude par délégation

## Contexte

Une VM reçoit son adresse de son réseau, qui peut lui en donner une autre plus tard. L'adresse fixe (`ip=`) ne se choisit qu'à la création, et seulement avec une image prête à l'emploi : une VM Windows, ou qui existe déjà, n'avait aucun moyen de garder la sienne.

Un conteneur peut être sur plusieurs réseaux depuis le catalogue ([ADR-0040](0040-catalogue-d-applications.md)). Les changer le recréait, donc l'arrêtait, alors que Docker sait le faire à chaud.

## Décision

### Garder l'adresse d'une VM

- **Le réseau garde l'adresse, la VM n'en sait rien.** Amiral ajoute une réservation au DHCP du réseau libvirt, pour la carte principale de la VM. L'effet est immédiat, sans redémarrage. Une autre adresse que l'actuelle arrive au prochain démarrage.
- `reserve=current` prend l'adresse que la VM a, le bouton « Garder cette adresse » aussi. `reserve=` annule.
- **La réservation suit la VM.** Elle part quand la VM est supprimée, rendue à l'extérieur ou change de réseau. Une copie n'en hérite pas. Un retour à un instantané ou à une sauvegarde garde la réservation du moment. Une VM recréée depuis une sauvegarde la reprend si l'adresse est encore libre.
- **Le marqueur de la VM dit ce qu'Amiral a réservé** ([ADR-0008](0008-ressources-gerees-externes-lecture-seule.md)). Une réservation faite à la main sur un réseau n'est donc jamais supprimée par erreur.
- Une réservation peut se faire sur un réseau qu'Amiral n'a pas créé, comme `default` : elle n'ajoute que sa propre ligne.
- Amiral refuse une adresse d'un autre réseau, celle du nœud, et celle qu'une autre machine a ou réserve.
- **Sur un pont, Amiral ne réserve rien** : le routeur du réseau local donne les adresses. La page de la VM donne alors l'adresse MAC à y inscrire.
- La page de la VM dit d'où vient son adresse : fixe, réservée, ou donnée par le réseau. Elle lit pour cela le réseau lui-même.

### Les réseaux d'un conteneur

- **Le réseau principal, et les autres.** Le principal porte l'adresse fixe, les ports publiés et la route vers Internet. En changer recrée le conteneur.
- **Les autres se relient et se détachent à chaud**, avec les réglages avancés ou `network+=` et `network-=`. Si l'un d'eux refuse, le conteneur reste comme il était.
- La route vers Internet reste celle du réseau principal. Sans cela, Docker choisit selon le nom des réseaux.
- Un réseau où quelqu'un a relié le conteneur à la main y reste.
- Un conteneur sans réseau, sur celui du nœud ou sur celui d'un autre conteneur ne se relie à rien d'autre.

## Conséquences

- Seule l'IPv4 de la carte principale se réserve. En IPv6, une VM se présente au réseau avec un identifiant qu'Amiral ne connaît pas.
- Si quelqu'un retire la réservation à la main, Amiral la remet au prochain démarrage demandé. S'il n'y arrive pas, la VM démarre quand même, et sa page montre l'adresse comme donnée par le réseau.
- La route vers Internet n'est garantie qu'à partir de Docker 28. Avant, Docker ne lit pas cette priorité.
