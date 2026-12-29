# ADR-0028 — Domaine et certificat de l'interface

- **Statut** : Accepté
- **Date** : 2026-12-23
- **Décideur** : Lilyan pour le partage du port 443 et l'accès depuis l'extérieur, Claude par délégation pour le reste
- **Complété** : le 2026-12-24, ouverture à Internet (ticket 255)

## Contexte

`amiral serve` écoute sur le port 7443 avec un certificat qu'Amiral signe lui-même : le navigateur affiche un avertissement. Pour un vrai certificat, il fallait remplacer `tls.crt` et `tls.key` à la main, et une erreur fermait l'interface.

## Décision

- **Un domaine sur le port 443**, partagé avec les points d'entrée (choix de Lilyan, ticket 217). Le proxy trie par domaine et donne les requêtes de celui-ci à l'interface, dans le même processus.
- **L'adresse de `--listen` ne change jamais** : elle garde le certificat d'Amiral, son empreinte et ses clients. Quoi qu'il arrive au domaine ou à son certificat, il reste une entrée.
- **Trois certificats** : automatique (Let's Encrypt, comme pour un point d'entrée, ADR-0017), fourni, ou celui d'Amiral.
- **Tout est vérifié avant de changer** : le domaine, le port, le certificat et sa clé. En attendant un certificat automatique, l'ancien sert encore s'il couvre le domaine, sinon celui d'Amiral.
- **Rangement** : le choix dans les réglages, le certificat et sa clé chiffrés avec `secret.key`. L'audit note le domaine et « certificat changé ».
- **Alertes** : celles des certificats et des points d'entrée valent aussi pour l'interface.

## Ouverture à Internet

L'interface donne tous les droits sur la machine. Son domaine ne répond donc qu'au réseau local, sauf si un administrateur l'ouvre à Internet.

- **Fermé, par défaut** : seules les adresses privées entrent, ainsi que le réseau IPv6 du nœud. Celles des instances n'entrent plus (2026-12-28) : VirtualFleet les reconnaît au pont réseau, qui n'a aucune carte physique. `--interface-networks`, ou `VF_INTERFACE_NETWORKS` avec le service, remplace cette règle par une liste. Les autres reçoivent une erreur 403, avant toute page. Les en-têtes comme `X-Forwarded-For`, que n'importe qui peut écrire, ne comptent pas.
- **Ouvert** : la double authentification est exigée de tous les comptes, à la connexion et à chaque requête. Elle l'est quelle que soit l'adresse du visiteur : derrière un relais, tout le monde semble venir du réseau local.
- **Ce qui reste local** : `admin.token` et ses sessions, la première visite et les invitations. Aucune seconde preuve ne les protège. Les jetons d'API nommés passent : ils ont un rôle, une fin, et se révoquent.
- **Pour ouvrir**, il faut un certificat reconnu, et un administrateur qui a déjà la double authentification.
- **Fermer** coupe aussitôt les consoles et les flux de ceux qui sont entrés par là.
- **Discrétion** : la page de connexion ne donne pas le nom du nœud et demande aux moteurs de recherche de l'ignorer. Le nom du domaine reste public, dans les journaux des autorités de certification.
- **HSTS d'une semaine**, pas plus : sous ce nom, le navigateur refuse ensuite le certificat d'Amiral. L'adresse de secours s'utilise donc avec l'adresse IP du nœud.
- Amiral dit si Internet joint ce domaine, comme pour un point d'entrée.

## Conséquences

- Un domaine choisi avant ce changement ne répond plus qu'au réseau local, jusqu'à ce qu'on l'ouvre.
- Fermé, le sous-domaine créé par Amiral mène à l'adresse locale du nœud, et à son adresse publique une fois ouvert. Un domaine géré ailleurs doit mener à l'adresse locale : par l'adresse publique, une box ne laisse pas toujours rentrer les visiteurs de la maison.
- Certaines box refusent qu'un nom public mène à une adresse privée (protection contre le « DNS rebinding ») : il faut alors y ajouter une exception pour ce domaine, ou garder l'adresse IP.
- Fermé, les appels des forges n'entrent pas non plus par ce domaine : Amiral regarde de toute façon les dépôts chaque minute.
- Derrière un relais qui cache l'adresse des visiteurs, le blocage des essais vaut pour tous à la fois : des essais ratés bloquent aussi les autres, 15 minutes. L'adresse locale reste ouverte. Un domaine fermé y laisserait entrer tout Internet : le relais ne doit pas envoyer ce domaine au nœud, ou `VF_INTERFACE_NETWORKS` doit laisser le relais dehors.
- Le domaine est réservé : aucun point d'entrée ne peut le prendre, et inversement.
- Si un autre programme tient le port 443, le domaine est refusé avec le nom de ce programme.
- Pas de redirection depuis le port 80 : ce port resterait pris, sans moyen de le rendre à un conteneur. Les navigateurs récents essaient HTTPS d'eux-mêmes.

## Alternatives écartées

- N'exiger la double authentification que des administrateurs : un opérateur arrête et supprime des instances, et un lecteur voit tout.
- L'exiger seulement des adresses publiques : un relais les cache.
- Changer le certificat du port 7443 : les clients qui connaissent l'empreinte de l'ancien ne se connecteraient plus, et un mauvais certificat fermerait la seule entrée.
- Un point d'entrée ordinaire vers le port 7443 : l'interface verrait l'adresse du proxy à la place de celle du visiteur, et le supprimer couperait l'accès.
