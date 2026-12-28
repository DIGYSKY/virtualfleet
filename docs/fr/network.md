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

Un pont ne change rien au réseau du nœud ; en contrepartie, le nœud et ces instances ne se joignent pas, sauf sur un pont Linux déjà en place (`iface=br0`, pour des VM). Pour des conteneurs, `range=` est obligatoire et doit rester hors de la plage du DHCP. Dans un réseau de VM, le dernier quart de la plage est pour les adresses fixes. VirtualFleet ne supprime que ce qu'il a créé et qui ne sert plus ([ADR-0021](../adr/0021-reseaux-et-stockage.md)).

Sans `network=`, un nouveau conteneur va sur le réseau `virtualfleet`, créé avec le premier d'entre eux, ou sur celui de son groupe. Les conteneurs s'y joignent par leur nom, comme sur tout réseau créé par VirtualFleet : `api` joint `db:5432`. Ceux d'avant, et ceux créés avec `network=bridge`, sont sur le réseau par défaut de Docker, qui ne résout aucun nom. Pour en déplacer un : `vfctl set ctr api network=virtualfleet` ([ADR-0049](../adr/0049-reseau-commun.md)).

Un volume créé avec `vfctl add volume` n'appartient à aucune instance : plusieurs conteneurs peuvent l'utiliser, et il reste après eux. Avec `pool=`, ses fichiers sont dans le dossier du pool, sous `virtualfleet-volumes/`. Le supprimer laisse ces fichiers en place, et le créer de nouveau les retrouve. Sans `pool=`, Docker le range chez lui, et le supprimer efface ce qu'il contient ([ADR-0038](../adr/0038-volumes-dans-un-pool.md)).

Une image privée est téléchargée avec le compte de son registre, reconnu à l'adresse qui commence son nom (`docker.io` pour Docker Hub). Le compte est vérifié, puis chiffré avec `secret.key` ; un jeton limité à la lecture suffit ([ADR-0024](../adr/0024-comptes-de-registre.md)).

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

Le pare-feu refuse ce qui arrive, sauf du nœud, de ses points d'entrée et vers les ports de `open`. Il demande le paquet `nftables`, garde ses règles dans une table à lui et ne touche pas aux autres. Il ne peut rien sur un pont posé directement sur une carte réseau : VirtualFleet prévient alors que la VM est exposée ([ADR-0034](../adr/0034-ipv6-et-pare-feu.md)).

## Points d'entrée et réplicas

```sh
sudo vfctl add entrypoint web-in listen=:443 host=exemple.fr target=api
sudo vfctl scale api min=1 max=5 when="conn>50 or cpu>70%"
sudo vfctl list entrypoint
```

Un point d'entrée partage le trafic d'un port du nœud entre un conteneur et ses réplicas, ou mène à une VM, selon le domaine demandé. En HTTPS, le certificat est obtenu auprès de Let's Encrypt et renouvelé seul, si le domaine mène au nœud et si le port 443 est ouvert depuis Internet ; `cert=` et `key=` en donnent un autre. Le port 80 redirige alors vers HTTPS, sauf avec `redirect=off`. `vfctl list entrypoint` prévient quand un autre programme tient déjà le port 80 ou 443 ([ADR-0016](../adr/0016-points-d-entree-et-replicas.md), [ADR-0017](../adr/0017-certificats.md)).

VirtualFleet vérifie aussi si Internet arrive jusqu'à un point d'entrée. « Non confirmé » n'est pas une panne : certaines box refusent qu'on revienne par leur adresse publique. Il donne alors les ports à rediriger dans la box, et l'adresse du nœud ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)).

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

Les fournisseurs pris en charge sont OVH et Cloudflare ([ADR-0047](../adr/0047-plusieurs-fournisseurs-dns.md)). Chez Cloudflare, les enregistrements sont créés sans son proxy ; si vous l'activez sur l'un d'eux, VirtualFleet garde ce choix.

VirtualFleet ne modifie et ne supprime que les enregistrements qu'il a créés. Quand l'adresse Internet du nœud change, ils suivent. Le certificat d'un domaine géré est obtenu par une preuve dans le DNS, sans port à ouvrir. Un point d'entrée emporte son sous-domaine avec lui ; `dns=off` n'en crée pas. Dans l'interface web, tout est à la page « Domaines » ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)). Avant le premier essai avec un vrai compte : les étapes pour [OVH](../essai-ovh.md) et pour [Cloudflare](../essai-cloudflare.md).
