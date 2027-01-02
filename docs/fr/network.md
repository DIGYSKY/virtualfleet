# Réseaux, stockage et trafic

## Réseaux et stockage

```sh
sudo vfctl add network labo for=ctr                  # NAT, avec une plage libre
sudo vfctl add network prive for=vm type=isolated
sudo vfctl add network lan for=vm type=bridge iface=enp1s0
sudo vfctl add ctr api image=nginx:1.27 network=labo
sudo vfctl set ctr api network+=prive-ctr            # sur un autre réseau aussi, sans redémarrage ; network-= l'en retire
sudo vfctl add pool rapide path=/srv/vm              # puis pool=rapide pour une VM
sudo vfctl add volume photos pool=rapide             # puis volume=photos:/data, pour un ou plusieurs conteneurs
sudo vfctl add image debian-13 for=vm                # télécharger à l'avance
sudo vfctl add registry ghcr.io user=moi password-file=jeton.txt   # pour les images privées
sudo vfctl list volume                               # et network, pool, image --check, registry
sudo vfctl delete volume api-data
sudo vfctl delete image --old                        # les anciennes versions que rien n'utilise
```

Un réseau en pont posé sur une carte (`iface=enp1s0`) ne change rien au réseau du nœud ; en contrepartie, le nœud et ces instances ne se joignent pas. Pour des VM que le nœud joint aussi, posez-le sur [un pont du nœud](#un-pont-entre-le-nœud-et-ses-vm). Pour des conteneurs, `range=` est obligatoire et doit rester hors de la plage du DHCP. Dans un réseau de VM, le dernier quart de la plage est pour les adresses fixes. VirtualFleet ne supprime que ce qu'il a créé et qui ne sert plus ([ADR-0021](../adr/0021-reseaux-et-stockage.md)).

Sans `network=`, un nouveau conteneur va sur le réseau `virtualfleet`, créé avec le premier d'entre eux, ou sur celui de son groupe. Les conteneurs s'y joignent par leur nom, comme sur tout réseau créé par VirtualFleet : `api` joint `db:5432`. Ceux d'avant, et ceux créés avec `network=bridge`, sont sur le réseau par défaut de Docker, qui ne résout aucun nom. Pour en déplacer un : `vfctl set ctr api network=virtualfleet` ([ADR-0049](../adr/0049-reseau-commun.md)).

Un volume créé avec `vfctl add volume` n'appartient à aucune instance : plusieurs conteneurs peuvent l'utiliser, et il reste après eux. Avec `pool=`, ses fichiers sont dans le dossier du pool, sous `virtualfleet-volumes/`. Le supprimer laisse ces fichiers en place, et le créer de nouveau les retrouve. Sans `pool=`, Docker le range chez lui, et le supprimer efface ce qu'il contient ([ADR-0038](../adr/0038-volumes-dans-un-pool.md)).

Une image privée est téléchargée avec le compte de son registre, reconnu à l'adresse qui commence son nom (`docker.io` pour Docker Hub). Le compte est vérifié, puis chiffré avec `secret.key` ; un jeton limité à la lecture suffit ([ADR-0024](../adr/0024-comptes-de-registre.md)).

## Un pont entre le nœud et ses VM

Avec un pont Linux, le nœud et ses VM du réseau local se joignent, et un point d'entrée peut mener à elles. VirtualFleet le crée depuis la page « Réseaux », ou :

```sh
sudo vfctl add bridge enp1s0                         # la carte du nœud entre dans le pont vfbr0
sudo vfctl add network lan for=vm type=bridge iface=vfbr0
sudo vfctl list bridge
sudo vfctl delete bridge vfbr0                       # la carte reprend l'adresse du nœud
```

Le pont prend l'adresse du nœud, et son réseau est coupé quelques secondes. VirtualFleet vérifie que le nœud a retrouvé son adresse et que le routeur répond, puis vous avez 2 minutes pour garder le changement, avec le bouton « Garder », en répondant à la question de `vfctl`, ou avec `vfctl keep-bridge` depuis un autre terminal. **Sinon, tout revient comme avant**, même après une coupure de courant : tout de suite avec `vfctl undo-bridge`, au bout des 2 minutes, ou au redémarrage du nœud : rien n'est écrit dans `/etc` avant votre accord. Confirmez depuis une autre machine que le nœud : c'est ce qui prouve qu'on le joint encore. Pour cela, `--yes` ne confirme pas à votre place.

- **Des VM sont déjà sur la carte ?** Arrêtez-les d'abord. Une fois le pont gardé, VirtualFleet y déplace leur réseau, et elles gardent leur adresse MAC. Un réseau de conteneurs posé sur la carte doit être supprimé, puis créé de nouveau sur le pont.
- **Votre pare-feu nomme la carte ?** Ce qui arrive passe ensuite par `vfbr0` : une règle comme « refuser sur `enp1s0` » ne le voit plus, et un service caché peut s'ouvrir. VirtualFleet montre ces règles et refuse de continuer sans votre accord (`firewall=ignore`). Écrivez d'abord les mêmes pour `vfbr0`. Il ne lit pas celles d'`iptables-legacy`, et le dit.
- **Les VM du pont sont sur votre réseau local**, comme n'importe quelle machine : elles peuvent ouvrir l'interface de VirtualFleet si elle est ouverte à ce réseau.
- **Le nœud doit être réglé** par systemd-networkd (seul ou avec netplan), NetworkManager ou ifupdown, comme le font Debian et Ubuntu, avec une adresse IPv4 sur une carte filaire. Une carte Wi-Fi, déjà dans un pont ou un agrégat, ou qui porte un VLAN est refusée. Un nœud qui a un disque sur le réseau aussi (NFS, iSCSI, NBD, Ceph).
- **Avec netplan**, ses fichiers ne changent pas, mais ce qu'ils disent de la carte est sans effet tant que le pont existe : pour changer l'adresse du nœud, supprimez d'abord le pont.
- **Désinstaller VirtualFleet** laisse le pont en place.

Le changement est fait par un service à part, qui tourne en root et ne connaît que ces opérations ([ADR-0059](../adr/0059-pont-du-noeud.md)). En cas de souci : `sudo journalctl -u virtualfleet-network`.

S'il échoue plusieurs fois de suite, par exemple parce qu'il ne peut pas lire `/var/lib/virtualfleet-network/keeping.json`, systemd ne le lance plus, même une fois la cause réglée. Ce fichier n'existe que si un changement a été interrompu, et sert à revenir en arrière : avant de le retirer, vérifiez les réglages du réseau. Puis :

```sh
sudo systemctl reset-failed virtualfleet-network.service virtualfleet-network.socket
sudo systemctl restart virtualfleet-network.socket
```

## IPv6 et pare-feu des VM

Un réseau peut aussi donner de l'IPv6, et une VM que d'autres que le nœud peuvent joindre est fermée par défaut :

```sh
sudo vfctl add network labo6 for=vm range6=auto      # privée, cachée derrière le nœud
sudo vfctl add network direct for=vm range6=2001:db8:1:2::/64   # publique, envoyée au nœud par votre hébergeur
sudo vfctl add vm dns image=debian-13 network=direct open=22,53,53/udp
sudo vfctl set dns open=53,53/udp                    # sans redémarrage ; firewall=off pour tout ouvrir
sudo vfctl set vm labo reserve=current               # le réseau lui donne toujours cette adresse ; reserve= annule
sudo vfctl add vm web image=debian-13 network=lan ip=192.168.1.20/24 gw=192.168.1.1 ip6=2001:db8::20/64
```

Le pare-feu refuse ce qui arrive, sauf du nœud, de ses points d'entrée et vers les ports de `open`. Il demande le paquet `nftables`, garde ses règles dans une table à lui et ne touche pas aux autres, sauf pour laisser passer ce qui reste à l'intérieur d'un pont créé par VirtualFleet, que Docker peut bloquer. Cette règle passe avant celles de `DOCKER-USER` et de `ufw route`, qui ne filtrent donc pas ce trafic. Il ne peut rien sur un pont posé directement sur une carte réseau : VirtualFleet prévient alors que la VM est exposée ([ADR-0034](../adr/0034-ipv6-et-pare-feu.md)). Un tel réseau créé avec la version 1.0 bloque les adresses IPv6 fixes ou tirées au hasard : recréez-le.

## Le pare-feu du serveur

La page « Pare-feu », dans « Réseau », et `vfctl firewall` règlent le pare-feu du serveur lui-même, tenu par UFW ou par nftables ([ADR-0070](../adr/0070-pare-feu-du-noeud.md)). C'est réservé aux administrateurs :

```sh
vfctl firewall                                                 # les règles, dans l'ordre
sudo vfctl firewall allow 22/tcp from=192.168.1.0/24 comment=admin
sudo vfctl firewall limit 2222/tcp                             # sauf une adresse qui revient trop souvent
sudo vfctl firewall deny from=203.0.113.66 at=1                # en premier
sudo vfctl firewall set 2 from=10.0.0.0/8                      # aussi move, disable, enable, delete
sudo vfctl firewall default in=deny published=deny log=low     # quand aucune règle ne correspond
sudo vfctl firewall redirect 8080/tcp to=192.168.1.20:80       # avec nftables seulement
sudo vfctl firewall on                                         # ou off, qui garde les règles
sudo vfctl firewall use nftables                               # changer de programme
sudo vfctl firewall keep                                       # garder l'essai, depuis une autre session
```

- **Chaque changement est d'abord un essai de 2 minutes.** VirtualFleet dit avant ce qui se fermerait : SSH, l'interface, un point d'entrée, ou votre propre accès. Il faut ensuite le garder par une connexion neuve, ce que l'interface fait seule quand vous cliquez sur « Garder ». Dans un terminal, ouvrez une autre session SSH et lancez-y `sudo vfctl firewall keep`. Sans réponse, tout revient comme avant, même si VirtualFleet s'arrête ou si le serveur redémarre.
- **La première règle qui correspond décide.** Une règle sur ce qui entre vaut aussi pour un port publié par un conteneur, que Docker ouvre d'habitude par-dessus le pare-feu. Un port publié qu'aucune règle ne nomme reste ouvert, sauf avec `published=deny` ; dès qu'une règle laisse entrer quelqu'un sur ce port, les autres suivent le choix de ce qui entre. En IPv6, un port dont le conteneur n'a pas d'adresse IPv6 est servi par un programme de Docker sur le serveur : il suit les règles de ce qui entre, comme les autres programmes.
- **Un seul programme à la fois.** En changer reprend les règles, et montre d'abord celles que l'autre ne sait pas avoir. Les règles ajoutées à UFW sans VirtualFleet se lisent et se modifient ici ; celles qu'il ne sait pas représenter peuvent être déplacées ou supprimées, pas modifiées.
- **Les règles des autres restent.** Celles de Docker, de libvirt, de fail2ban, des VM, et celles que vous avez écrites pour nftables s'appliquent toujours. La page les montre, et VirtualFleet n'y touche jamais. Ses règles à lui sont dans une table à part, `inet virtualfleet_node`.
- **Ce qui est déjà ouvert continue** : bloquer une adresse arrête ses nouvelles connexions, pas celles en cours.
- Il faut un compte, son mot de passe, et son code s'il a la double authentification. Ni un jeton d'API, ni une routine, ni un agent IA ne peut changer le pare-feu ; `vfctl` le peut seulement depuis le serveur.
- Avec `firewalld`, la page montre les règles sans pouvoir les changer.
- Un serveur loué a souvent un second pare-feu chez son hébergeur, que VirtualFleet ne voit pas.

Après la suppression du paquet `virtualfleet`, les règles d'UFW restent. Celles de nftables ne sont plus remises au démarrage : passez à UFW avant, ou réglez un autre pare-feu.

## Points d'entrée et réplicas

```sh
sudo vfctl add entrypoint web-in listen=:443 host=exemple.fr target=api
sudo vfctl scale api min=1 max=5 when="conn>50 or cpu>70%"
sudo vfctl list entrypoint
```

Un point d'entrée partage le trafic d'un port du nœud entre un conteneur et ses réplicas, ou mène à une VM, selon le domaine demandé. En HTTPS, le certificat est obtenu auprès de Let's Encrypt et renouvelé seul, si le domaine mène au nœud et si le port 443 est ouvert depuis Internet ; `cert=` et `key=` en donnent un autre. Le port 80 redirige alors vers HTTPS, sauf avec `redirect=off`. `vfctl list entrypoint` prévient quand un autre programme tient déjà le port 80 ou 443 ([ADR-0016](../adr/0016-points-d-entree-et-replicas.md), [ADR-0017](../adr/0017-certificats.md)).

VirtualFleet vérifie aussi si Internet arrive jusqu'à un point d'entrée. « Non confirmé » n'est pas une panne : certaines box refusent qu'on revienne par leur adresse publique. Il donne alors les ports à rediriger dans la box, et l'adresse du nœud ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)).

Dans l'interface web, la page d'une application a un onglet « Points d'entrée » : on les crée, les modifie et les supprime là, sans passer par la rubrique « Réseau ». Un point d'entrée est **public**, ou **privé** : il n'écoute alors que sur `127.0.0.1`, pour les programmes du serveur et les tunnels SSH. En ligne de commande :

```sh
sudo vfctl set web-in listen=127.0.0.1:8080 proto=http host=    # privé
sudo vfctl set web-in listen=:443 host=exemple.fr tls=auto      # public
```

Un point d'entrée public peut demander un mot de passe aux visiteurs, en HTTPS, ou n'admettre que certaines adresses IP. VirtualFleet s'en charge avant que l'application ne reçoive quoi que ce soit :

```sh
sudo vfctl set web-in password-file=mdp.txt                     # password-file=none le retire
sudo vfctl set web-in allow=203.0.113.7,2001:db8:1:2::/64       # allow=none ouvre à tous
```

Un visiteur peut arriver en IPv4 ou en IPv6 : indiquez les deux, et en IPv6 plutôt son réseau en `/64`. Les autres reçoivent une page introuvable. Le mot de passe vaut 7 jours dans un navigateur, et VirtualFleet ne peut pas le redonner. Trois limites : un port publié par le conteneur mène toujours à lui sans protection ; derrière un relais comme le proxy de Cloudflare, tous les visiteurs ont l'adresse du relais, sauf si vous [le déclarez](visits.md#derrière-cloudflare-ou-un-autre-relais) ; un service extérieur, comme un webhook, ne sait pas donner le mot de passe ([ADR-0056](../adr/0056-proteger-un-point-d-entree.md)).

`visits=on` compte les pages vues et les visiteurs d'un point d'entrée, sans rien ajouter au site ni garder d'adresse IP : voir [Visites d'un site](visits.md).

Pour prévenir vos visiteurs pendant des travaux, mettez le site en maintenance. Une page l'annonce à sa place, en français ou en anglais selon leur navigateur, avec votre message si vous en donnez un. Les instances continuent de tourner, et aucune alerte ne s'ouvre si vous les arrêtez :

```sh
sudo vfctl set web-in maintenance=on message="De retour à 18 h"  # maintenance=off rouvre le site
```

Dans l'interface web, c'est « Mettre en maintenance », dans le menu « … » du point d'entrée. Tout le monde voit cette page, vous aussi ; les programmes reçoivent le code 503 et une ligne de texte. Quand aucune instance ne répond, VirtualFleet montre aussi une page simple, sans rien à régler.

Pour qu'une seule adresse ne puisse pas occuper tout le site, limitez ce qu'elle peut demander en une minute :

```sh
sudo vfctl set web-in visitor-limit=600                          # visitor-limit=none retire la limite
```

Au-delà, elle reçoit le code 429 et le temps à attendre. C'est arrêté par défaut. Une page demande souvent des dizaines de fichiers, et les personnes d'un même foyer ou d'un même bureau partagent une adresse : commencez large. **Derrière Cloudflare ou un autre relais, [déclarez-le d'abord](visits.md#derrière-cloudflare-ou-un-autre-relais)** : sinon tous vos visiteurs ont la même adresse, donc une seule limite pour tous. Cette limite n'arrête pas une attaque venue de milliers d'adresses. La maintenance et la limite ne valent qu'en HTTP et en HTTPS ([ADR-0075](../adr/0075-maintenance-et-limite-de-requetes.md)).

Pour un programme sans domaine, en TCP ou en UDP :

```sh
sudo vfctl add entrypoint jeu-in proto=udp listen=:34197 target=jeu:34197
sudo vfctl add entrypoint dns-in proto=udp listen=192.168.1.10:53 target=dns:53 health=tcp
```

En UDP, un visiteur reste sur la même instance, et VirtualFleet compte des sessions : ce qu'un visiteur échange jusqu'à 2 minutes de silence, ou 5 secondes s'il n'a envoyé qu'un message. L'instance est écartée quand rien n'écoute sur son port ; `health=tcp` vérifie plutôt le même port en TCP, pour un serveur DNS par exemple. Le port 53 est souvent déjà pris sur une adresse du nœud : donnez dans `listen=` celle à utiliser. Le même numéro peut servir en TCP et en UDP, avec deux points d'entrée. L'application voit l'adresse du nœud, pas celle du visiteur. `allow=` vaut aussi en UDP, mais une adresse d'Internet peut y être imitée : le programme doit garder ses propres protections. Avec le pare-feu `ufw`, ouvrez le port en UDP : `sudo ufw allow 34197/udp` ([ADR-0053](../adr/0053-points-d-entree-udp.md)).

Pendant une mise à jour de VirtualFleet, les visiteurs attendent quelques secondes : aucun n'est refusé.

## Domaines et sous-domaines

```sh
vfctl dns-keys exemple.fr                          # la page d'OVH qui crée des clés pour ce seul domaine
sudo vfctl add dns perso type=ovh keys-file=cles.txt   # les trois clés, une par ligne
vfctl dns-keys exemple.fr --type=cloudflare        # ou celle de Cloudflare, où vous choisissez le domaine
sudo vfctl add dns cf type=cloudflare keys-file=jeton.txt   # un seul jeton
sudo vfctl domains perso                           # les domaines que cet accès ouvre
sudo vfctl add domain exemple.fr dns=perso         # ses sous-domaines mènent à ce nœud, en IPv4 et en IPv6
sudo vfctl add subdomain blog.exemple.fr
sudo vfctl add subdomain nas.exemple.fr to=192.0.2.10
sudo vfctl add entrypoint web-in listen=:443 host=boutique.exemple.fr target=api   # crée aussi le sous-domaine
sudo vfctl repair blog.exemple.fr                  # après un changement chez le fournisseur, ou un échec
sudo vfctl delete domain exemple.fr --forget       # ne plus gérer, en laissant les enregistrements
```

Les fournisseurs pris en charge sont OVH, Cloudflare, GoDaddy, Hostinger, IONOS, Hetzner, Gandi, Infomaniak, Scaleway, AWS Route 53, Google Cloud DNS, Azure DNS et DigitalOcean ([ADR-0047](../adr/0047-plusieurs-fournisseurs-dns.md), [ADR-0054](../adr/0054-onze-fournisseurs-dns-de-plus.md)). `vfctl dns-keys` dit où créer les clés de chacun, quels droits leur donner et comment les limiter. Pour Google Cloud, `keys-file=` est le fichier JSON lui-même.

**Certaines clés ouvrent plus que le domaine choisi.** Chez GoDaddy, Infomaniak et DigitalOcean, elles ouvrent tous les domaines du compte ; chez Hostinger et IONOS, tout le compte ; chez Hetzner, tout le projet, et chez Google Cloud, tous ses domaines. VirtualFleet ne touche qu'aux domaines que vous lui confiez, mais quelqu'un qui volerait la clé pourrait davantage.

Un alias, ou un nom dont la réponse dépend du visiteur, est montré mais jamais modifié. Chez Cloudflare, les enregistrements sont créés sans son proxy ; si vous l'activez sur l'un d'eux, VirtualFleet garde ce choix.

VirtualFleet ne modifie et ne supprime que les enregistrements qu'il a créés. Quand l'adresse Internet du nœud change, ils suivent. Le certificat d'un domaine géré est obtenu par une preuve dans le DNS, sans port à ouvrir. Un point d'entrée emporte son sous-domaine avec lui ; `dns=off` n'en crée pas. Dans l'interface web, tout est à la page « Domaines » ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)). Avant le premier essai avec un vrai compte : les étapes pour [OVH](../essai-ovh.md), pour [Cloudflare](../essai-cloudflare.md) et pour [les autres](../essai-fournisseurs-dns.md).
