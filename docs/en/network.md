# Networks, storage and traffic

## Networks and storage

```sh
sudo vfctl add network lab for=ctr                   # NAT, with a free range
sudo vfctl add network private for=vm type=isolated
sudo vfctl add network lan for=vm type=bridge iface=enp1s0
sudo vfctl add ctr api image=nginx:1.27 network=lab
sudo vfctl set ctr api network+=private-ctr          # on another network too, without a restart; network-= takes it out
sudo vfctl add pool fast path=/srv/vm                # then pool=fast for a VM
sudo vfctl add volume photos pool=fast               # then volume=photos:/data, for one or several containers
sudo vfctl add image debian-13 for=vm                # download in advance
sudo vfctl add registry ghcr.io user=me password-file=token.txt   # for private images
sudo vfctl list volume                               # and network, pool, image --check, registry
sudo vfctl delete volume api-data
sudo vfctl delete image --old                        # the old versions that nothing uses
```

A bridge changes nothing in the network of the node; in return, the node and these instances do not reach each other, except on a Linux bridge that already exists (`iface=br0`, for VMs). For containers, `range=` is mandatory and must stay out of the range of the DHCP. In a network of VMs, the last quarter of the range is for the fixed addresses. VirtualFleet only deletes what it created and what no longer serves ([ADR-0021](../adr/0021-reseaux-et-stockage.md)).

Without `network=`, a new container goes to the network `virtualfleet`, made with the first of them, or to the one of its group. Containers reach each other there by name, as on every network that VirtualFleet created: `api` reaches `db:5432`. Those from before, and those created with `network=bridge`, are on the default network of Docker, which resolves no name. To move one: `vfctl set ctr api network=virtualfleet` ([ADR-0049](../adr/0049-reseau-commun.md)).

A volume created with `vfctl add volume` belongs to no instance: several containers can use it, and it stays after them. With `pool=`, its files are in the folder of the pool, under `virtualfleet-volumes/`. Deleting it leaves these files in place, and creating it again finds them. Without `pool=`, Docker keeps it, and deleting it erases what it holds ([ADR-0038](../adr/0038-volumes-dans-un-pool.md)).

A private image is downloaded with the account of its registry, recognized by the address that begins its name (`docker.io` for Docker Hub). The account is checked, then encrypted with `secret.key`; a token that can only read is enough ([ADR-0024](../adr/0024-comptes-de-registre.md)).

## IPv6 and firewall of the VMs

A network can also give IPv6, and a VM that others than the node can reach is closed by default:

```sh
sudo vfctl add network lab6 for=vm range6=auto       # private, hidden behind the node
sudo vfctl add network direct for=vm range6=2001:db8:1:2::/64   # public, sent to the node by your provider
sudo vfctl add vm dns image=debian-13 network=direct open=22,53,53/udp
sudo vfctl set dns open=53,53/udp                    # without a restart; firewall=off to open everything
sudo vfctl set vm lab reserve=current                # the network always gives it this address; reserve= undoes it
sudo vfctl add vm web image=debian-13 network=lan ip=192.168.1.20/24 gw=192.168.1.1 ip6=2001:db8::20/64
```

The firewall refuses what comes in, except from the node, from its entrypoints and to the ports of `open`. It needs the package `nftables`, keeps its rules in a table of its own and does not touch the others. It can do nothing on a bridge set directly on a network card: VirtualFleet then warns that the VM is exposed ([ADR-0034](../adr/0034-ipv6-et-pare-feu.md)).

## Entrypoints and replicas

```sh
sudo vfctl add entrypoint web-in listen=:443 host=example.org target=api
sudo vfctl scale api min=1 max=5 when="conn>50 or cpu>70%"
sudo vfctl list entrypoint
```

An entrypoint shares the traffic of a port of the node between a container and its replicas, or leads to a VM, depending on the requested domain. In HTTPS, the certificate comes from Let's Encrypt and renews itself, if the domain leads to the node and if the port 443 is open from the Internet; `cert=` and `key=` give another one. The port 80 then redirects to HTTPS, unless `redirect=off`. `vfctl list entrypoint` warns when another program already holds the port 80 or 443 ([ADR-0016](../adr/0016-points-d-entree-et-replicas.md), [ADR-0017](../adr/0017-certificats.md)).

VirtualFleet also checks whether the Internet reaches an entrypoint. "Not confirmed" is not a failure: some routers refuse that you come back through their public address. It then gives the ports to forward in the router, and the address of the node ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)).

During an update of VirtualFleet, the visitors wait for a few seconds: none is refused.

## Domains and subdomains

```sh
vfctl dns-keys example.org                         # the page of OVH that creates keys for this domain only
sudo vfctl add dns mine type=ovh keys-file=keys.txt    # the three keys, one on each line
vfctl dns-keys example.org --type=cloudflare       # or that of Cloudflare, where you choose the domain
sudo vfctl add dns cf type=cloudflare keys-file=token.txt   # a single token
sudo vfctl domains mine                            # the domains that this access opens
sudo vfctl add domain example.org dns=mine         # its subdomains lead to this node, in IPv4 and in IPv6
sudo vfctl add subdomain blog.example.org
sudo vfctl add subdomain nas.example.org to=192.0.2.10
sudo vfctl add entrypoint web-in listen=:443 host=shop.example.org target=api   # also creates the subdomain
sudo vfctl repair blog.example.org                 # after a change at the provider, or a failure
sudo vfctl delete domain example.org --forget      # stop managing it, and leave the records
```

The supported providers are OVH and Cloudflare ([ADR-0047](../adr/0047-plusieurs-fournisseurs-dns.md)). At Cloudflare, the records are created without its proxy; if you turn it on for one of them, VirtualFleet keeps this choice.

VirtualFleet only changes and deletes the records that it created. When the Internet address of the node changes, they follow. The certificate of a managed domain is obtained with a proof in the DNS, without a port to open. An entrypoint takes its subdomain away with it; `dns=off` creates none. In the web interface, everything is on the page "Domains" ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)). Before the first try with a real account: the steps for [OVH](../essai-ovh.md) and for [Cloudflare](../essai-cloudflare.md) (in French).
