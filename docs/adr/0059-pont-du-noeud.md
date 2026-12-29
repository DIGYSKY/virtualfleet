# ADR-0059 — Pont du nœud créé par VirtualFleet

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-28
- **Décideur** : Lilyan pour le pont lui-même, Claude par délégation pour la façon de faire
- Modifie l'[ADR-0021](0021-reseaux-et-stockage.md) : « la configuration réseau du nœud ne change jamais »

## Contexte

Un réseau de VM posé sur une carte (macvtap) ne laisse pas le nœud et ses VM se joindre : ni point d'entrée, ni sauvegarde par le réseau. Il faut un pont Linux, que l'administrateur devait créer lui-même. Or déplacer l'adresse d'un serveur distant peut le rendre injoignable, et chaque distribution règle son réseau à sa façon.

## Décision

### Un essai, puis un accord

- Le changement est d'abord un **essai**. Rien n'est écrit dans `/etc` : les fichiers de l'essai sont dans `/run`, ou seulement dans la mémoire de NetworkManager. Un redémarrage suffit donc à l'annuler.
- Le nœud vérifie lui-même qu'il a la même adresse IPv4, la même passerelle, qu'elle répond (ARP), et une route IPv6 par défaut s'il en avait une. Il a 45 secondes, sinon il annule.
- Ensuite quelqu'un a **2 minutes** pour confirmer, depuis le navigateur ou un terminal. Sans réponse, tout est annulé. `--yes` ne confirme pas : ce serait la fin de la protection.
- Garder écrit plusieurs fichiers. Ce qu'il faut pour revenir en arrière est donc noté d'abord dans `/var/lib/virtualfleet-network`, et effacé à la fin. Tant que cette note est là, le changement ne compte pas : le service l'annule, et `virtualfleet-network-recover.service` aussi, au démarrage et avant le réseau. NetworkManager, qui doit tourner pour changer ses profils, est réparé juste après son démarrage. Un profil que NetworkManager a fait seul n'existe qu'en mémoire : il est enregistré avant de garder le pont, sinon le retour en arrière n'aurait plus rien à remettre.
- Si le service meurt pendant l'essai, systemd le relance pour annuler (`ExecStopPost`). En dernier recours, il remet l'adresse et la route à la main, et le dit.
- Le pont prend l'adresse MAC de la carte et l'identité DHCP du nœud, qui garde ainsi son adresse. Le STP est coupé.

### Un service root à part

Le serveur tourne sans droits root et ne peut pas écrire dans `/etc`. Le changement est fait par `virtualfleet-network.service`, lancé par sa socket le temps d'un changement.

- Il ne connaît que cinq ordres : vérifier, créer, supprimer, garder, annuler. Leur seul paramètre est le nom d'une carte qui existe, ou d'un pont `vfbr0` à `vfbr99`. Ni commande, ni chemin, ni adresse ne lui viennent du serveur.
- Sa socket est au compte `virtualfleet` seul (0600), et il vérifie en plus le compte de celui qui appelle.
- Il n'a que `CAP_NET_ADMIN` et `CAP_CHOWN` (pour qu'un fichier de réglages garde son groupe), et n'écrit que dans les dossiers de systemd-networkd, `/etc/network` et ses deux dossiers. Le serveur ne peut que lire ces deux derniers, et ce qui en est relu est vérifié de nouveau : noms, et chemins dans une liste fermée.
- Une erreur ne cite jamais les valeurs d'une commande ni une ligne d'un fichier : tout lecteur peut voir pourquoi un essai a échoué.
- Ces limites réduisent les conséquences d'un défaut, sans faire du compte `virtualfleet` un compte ordinaire : il commande Docker et libvirt. De même, le service parle à systemd, et un programme root qui le peut n'est pas vraiment enfermé.
- Les programmes d'ifupdown, dont les scripts sont ceux de l'administrateur, tournent dans des unités à part (`systemd-run`).
- Le serveur lit l'état dans des fichiers publics. Ceux qui peuvent contenir un secret ne sont lisibles que par root.

### Trois façons de régler un réseau

| Programme | Essai | Une fois gardé |
| --- | --- | --- |
| systemd-networkd, seul ou avec netplan | Fichiers en plus dans `/run/systemd/network` | Les mêmes dans `/etc/systemd/network` |
| NetworkManager | Profils en mémoire, de priorité plus haute | Les mêmes sur le disque |
| ifupdown | `ifup --interfaces=` sur une copie | `/etc/network/interfaces` et ce qu'il inclut, modifiés |

Sauf avec ifupdown, qui ne permet pas d'ajouter sans toucher, les fichiers de l'administrateur ne changent pas. Tout réglage que VirtualFleet ne sait pas porter sur un pont est refusé avant l'essai : Wi-Fi, 802.1X, agrégat, VLAN sur la carte, disque sur le réseau, option inconnue d'ifupdown, commande qui nomme la carte.

### Ce qui était déjà sur la carte

- Une carte ne peut pas être dans un pont tant qu'un macvtap ou un macvlan est posé dessus. Les VM concernées doivent donc être arrêtées, par leur administrateur : VirtualFleet les nomme et ne les arrête pas de lui-même.
- Une fois le pont gardé, le serveur redéfinit les réseaux libvirt qu'il a créés. Les VM y tiennent par leur nom : elles gardent leur carte et leur adresse MAC. En cas d'échec, il recommence toutes les 30 secondes.
- Un réseau Docker sur la carte, ou un réseau que VirtualFleet n'a pas créé, fait refuser le pont.

### Docker et ufw

Quand le module `br_netfilter` est chargé, ce qui passe à l'intérieur d'un pont est vu par iptables, et la règle générale de Docker ou d'ufw le jette. Le serveur ajoute alors une règle à la chaîne `FORWARD`, qui n'accepte que ce qui entre et sort par le même pont de VirtualFleet, et la remet si elle disparaît. Sans ce module, il n'ajoute rien.

### Le pare-feu de l'administrateur

Une règle qui nomme la carte ne voit plus ce qui arrive, qui passe par le pont. VirtualFleet cherche ces règles avec `nft` et les montre. Il ne crée le pont qu'avec un accord explicite, et ne réécrit pas les règles des autres. S'il ne peut pas les lire (`iptables-legacy`, pas de `nft`), il demande le même accord. Pour une suppression, il prévient seulement.

## Conséquences

- Une annulation faite par le nœud lui-même est inscrite dans l'audit, sauf celle d'un redémarrage, dont il ne reste pas de trace.
- Avec NetworkManager, une deuxième coupure pendant la réparation peut laisser les profils `vfbr0` et `vfbr0-port` enregistrés sans que VirtualFleet les connaisse. Il faut alors les supprimer avec `nmcli`. Le cas est très improbable, et accepté.
- Le paquet demande `iproute2` et installe deux unités de plus. Le retirer laisse le pont, sans lequel le nœud perdrait son réseau.
- Avec netplan, une modification de la carte n'a plus d'effet tant que le pont existe. La documentation le dit.
- Avec netplan, l'attente du réseau au démarrage nomme la carte : elle est redirigée vers le pont, sinon le démarrage prendrait deux minutes de plus.
- Le pare-feu des VM ([ADR-0034](0034-ipv6-et-pare-feu.md)) voit celles du pont, contrairement à celles d'un macvtap.

## Alternatives écartées

- **Donner les droits root au serveur** : une faille de l'interface web donnerait le nœud.
- **`netplan try`** : seulement netplan, et il demande un terminal.
- **Écrire un nouveau fichier netplan** : une erreur y casse tout le réseau au redémarrage, et l'essai ne pourrait pas rester hors de `/etc`.
- **Une interface macvlan pour le nœud** : le nœud joindrait ses VM par une seconde adresse, à gérer et à expliquer.
- **Arrêter et relancer les VM automatiquement** : une coupure de service doit rester un choix.
