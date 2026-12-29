# ADR-0034 — IPv6 des instances et pare-feu des VM

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-24
- **Décideur** : Lilyan pour l'IPv6 et un pare-feu fermé par défaut ; Claude par délégation pour le reste

## Contexte

Amiral ne montrait que l'IPv4 d'une instance, et une IPv6 fixe prenait la place de l'IPv4. Ses réseaux n'avaient pas d'IPv6. Or une adresse IPv6 est souvent joignable depuis tout Internet : la donner sans pare-feu exposerait tous les ports d'une VM (ticket 206).

## Décision

### Adresses

- L'IPv6 d'une instance s'affiche à côté de son IPv4. Celle d'une VM en pont vient de son agent invité ; quand le nœud connaît déjà l'adresse, c'est lui qui fait foi.
- `ip6` et `gateway6` s'ajoutent à `ip` et `gateway`. Une IPv6 fixe seule laisse l'IPv4 automatique.

### Réseaux

- L'IPv6 d'un réseau NAT ou isolé se demande (`range6`). Elle n'est jamais activée d'office.
- **Plage privée** (`fd00::/8`, `range6=auto`) : le nœud la cache derrière son adresse, comme en IPv4. Elle est tirée du nom du nœud, pour que deux nœuds n'aient pas la même.
- **Plage publique** : le nœud la fait passer telle quelle. L'hébergeur ou le routeur doit l'envoyer vers le nœud, et elle doit être différente de celle du nœud. Réservée au NAT. Docker 27 ou plus est demandé.
- Un pont reçoit ses adresses IPv6 du réseau local, sans rien régler. Docker n'en donne pas à un conteneur en pont.
- Faire passer l'IPv6 peut faire perdre au nœud la route qu'il a apprise de son routeur. Amiral le voit et refuse, en donnant le réglage à faire (`accept_ra=2`).

### Pare-feu

- Il protège une VM du nœud, en IPv4 et en IPv6 : tout ce qui arrive est refusé, sauf la réponse à ce qu'elle a demandé, ce qui vient du nœud (dont les points d'entrée) et les ports de `open`. Ce qui sort est libre.
- **Actif par défaut pour une nouvelle VM joignable par d'autres que le nœud** : sur un pont Linux du nœud, ou sur un réseau à plage publique. Donner `open` l'active aussi. Les VM qui existent déjà ne changent pas.
- Les règles sont dans une table à part, `bridge amiral`. **Amiral ne lit ni ne change aucune autre règle**, et la table n'existe que si une VM la demande. Elle est en place avant le démarrage de la VM, et remise dans les trente secondes si un autre outil vide nftables.
- Si nftables manque ou refuse les règles, une VM protégée ne démarre pas, et une alerte le dit.
- Un conteneur n'en a pas besoin : Docker ne laisse entrer que vers les ports publiés, même avec une plage publique.

## Conséquences

- Il faut le paquet `nftables` et un noyau 5.3 ou plus, avec le suivi de connexions des ponts (`nf_conntrack_bridge`, présent dans Debian).
- Un pont posé directement sur une carte réseau (macvtap) échappe au nœud : le pare-feu y est refusé, et Amiral prévient que la VM est exposée.
- Sur un tel pont, la carte ne laisse entrer que l'adresse IPv6 tirée de l'adresse MAC : une adresse fixe ou tirée au hasard ne répond pas. Un réseau créé par VirtualFleet y active donc `trustGuestRxFilters` (ajouté le 2026-12-28, ticket 310) : la VM dit elle-même ce que sa carte écoute. En contrepartie, son administrateur peut en changer l'adresse MAC, comme sur un pont Linux. Un réseau créé avant est à recréer.
- **Au démarrage du nœud, une VM que libvirt lance avant Amiral n'est pas protégée jusqu'à ce qu'Amiral démarre.** L'installation doit faire démarrer Amiral avant les VM.
- La VM est reconnue à l'adresse MAC de ses cartes. Un administrateur de la VM peut la changer et sortir du pare-feu : il protège la VM des autres, pas les autres de la VM.
- Un ping venu d'ailleurs que du nœud reste sans réponse. Les trames envoyées à tous ne sont pas filtrées.
- Une VM dans une autre VM n'est pas couverte.

## Vérifié

- Le pare-feu sur un noyau Debian 13 émulé : ouvert, fermé, trafic direct et routé, dans les deux familles, sans toucher aux règles des autres.
- Les réseaux privés, publics et isolés avec un vrai Docker et un vrai libvirt.
- Une adresse IPv6 fixe derrière macvtap, avec un vrai libvirt et une VM émulée : aucune réponse sans `trustGuestRxFilters`, toutes avec.
- Pas encore : une VM entière avec une vraie plage publique, et un nœud qui apprend sa route IPv6 de son routeur.

## Alternatives écartées

- `nwfilter` de libvirt : il ne voit pas le trafic que le nœud fait suivre vers une VM, donc pas celui d'une plage publique.
- Ajouter des règles aux tables de libvirt ou de Docker : ils les réécrivent, et l'administrateur a les siennes.
- Pare-feu dans la VM par cloud-init : il ne vaut que pour les images prêtes, et l'administrateur de la VM peut le retirer sans qu'Amiral le sache.
- Activer l'IPv6 sur tous les réseaux : elle change la façon dont le nœud fait suivre le trafic. Cela doit rester un choix.
