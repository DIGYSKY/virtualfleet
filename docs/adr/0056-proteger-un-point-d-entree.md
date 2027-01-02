# ADR-0056 — Protéger un point d'entrée : mot de passe et adresses IP

- **Statut** : Accepté, complété par [0053](0053-points-d-entree-udp.md), complète [0016](0016-points-d-entree-et-replicas.md) et [0043](0043-apercus-par-pull-request.md)
- **Date** : 2026-12-28
- **Décideur** : Lilyan pour le principe ; Claude par délégation pour les détails

## Contexte

Un point d'entrée public est ouvert à tout Internet. Une application sans connexion, ou pas encore réglée, n'a alors rien qui la protège. Le proxy sait déjà demander un mot de passe, mais seulement pour les aperçus, et n'admettre que des groupes isolés ([ADR-0039](0039-groupes.md)), qui sont tous sur le nœud.

## Décision

### Une liste d'adresses

- `allow` cite des adresses IP et des réseaux, en IPv4 et en IPv6, 200 au plus. Vide, tout le monde passe. Elle vaut aussi en TCP.
- **L'adresse d'un visiteur est celle de sa connexion**, jamais celle d'un en-tête : `X-Forwarded-For` et ses semblables s'écrivent à la main. L'application reçoit la vraie dans `X-Forwarded-For`, à la place de ce que le visiteur y avait mis.
- Pour les autres, le point d'entrée n'existe pas : ils reçoivent un 404, sans apprendre qu'il y a un mot de passe. En TCP, la connexion se ferme.
- La liste est relue à chaque requête, même sur une connexion déjà ouverte.
- Avec `from`, les adresses de la liste et les instances des groupes passent.
- Une adresse illisible n'ouvre à personne. `0.0.0.0/0` et `::/0` sont refusés : pour ouvrir à tous, on vide la liste.

### Un mot de passe

- C'est la page des aperçus, avec le même cookie signé de 7 jours, et non la fenêtre du navigateur (« Basic »). Celle-ci occupe l'en-tête `Authorization`, dont beaucoup d'applications ont besoin, et n'a ni déconnexion ni gestionnaire de mots de passe fiable.
- **En HTTPS seulement** : ailleurs, il circulerait en clair. Passer en HTTP demande de le retirer dans la même modification.
- Il a entre 8 et 72 octets. VirtualFleet n'en garde que l'empreinte (bcrypt) : ni l'API, ni l'interface, ni le journal d'audit ne le redonnent. Le journal dit seulement qu'il a changé.
- Le changer ferme les accès déjà ouverts. Un WebSocket en cours continue jusqu'à sa fin.
- Dix essais faux par minute et par adresse, ou par `/64` en IPv6. **Un essai compte dès qu'il commence** : cent essais envoyés ensemble passaient sinon tous avant le premier échec.
- **Le cookie ne quitte pas le proxy.** Un navigateur l'envoie à tous les ports d'un domaine : le proxy le retire donc aussi devant les points d'entrée sans mot de passe, dont l'application pourrait le réutiliser.
- Celui d'un aperçu reste celui de son projet : on ne le change pas depuis son point d'entrée.

### Ce qui passe quand même

- La preuve demandée par l'autorité de certification (`tls-alpn-01`), qui n'atteint jamais l'application, et la redirection de HTTP vers HTTPS.
- Les contrôles de santé, qui vont du nœud à l'instance sans passer par le point d'entrée.

### Dans l'interface

- Passer un point d'entrée en privé retire les deux : il n'écoute plus que sur `127.0.0.1`. L'avertissement avant d'ouvrir à Internet dit ce qui protège, ou que rien ne protège.

## Conséquences

- Un service extérieur, comme un webhook ou une application mobile, ne sait pas répondre au mot de passe. La liste d'adresses peut lui convenir, sinon un autre point d'entrée.
- Derrière un relais, comme le proxy de Cloudflare, tous les visiteurs ont l'adresse du relais : la liste ne les distingue pas. Croire un en-tête demande de déclarer les relais de confiance, ce que permet l'[ADR-0073](0073-visites-des-points-d-entree.md).
- Un visiteur peut arriver en IPv4 ou en IPv6 : il faut souvent ses deux adresses.
- La protection est celle du point d'entrée, pas de l'application : un port publié par le conteneur, ou un autre point d'entrée, y mène toujours sans elle.
- Un seul mot de passe pour tous : il ne dit pas qui est entré.

## Alternatives écartées

- Des comptes par visiteur : c'est le travail d'un fournisseur d'identité, à revoir si le besoin existe.
- Retirer la protection sans le dire en passant en HTTP : le point d'entrée pourrait rester public, sans protection.
- Répondre 403 aux adresses refusées : cela dirait qu'il y a quelque chose à trouver.
