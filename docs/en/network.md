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

A bridge network set on a card (`iface=enp1s0`) changes nothing in the network of the node; in return, the node and these instances do not reach each other. For VMs that the node reaches too, set it on [a bridge of the node](#a-bridge-between-the-node-and-its-vms). For containers, `range=` is mandatory and must stay out of the range of the DHCP. In a network of VMs, the last quarter of the range is for the fixed addresses. VirtualFleet only deletes what it created and what no longer serves ([ADR-0021](../adr/0021-reseaux-et-stockage.md)).

Without `network=`, a new container goes to the network `virtualfleet`, made with the first of them, or to the one of its group. Containers reach each other there by name, as on every network that VirtualFleet created: `api` reaches `db:5432`. Those from before, and those created with `network=bridge`, are on the default network of Docker, which resolves no name. To move one: `vfctl set ctr api network=virtualfleet` ([ADR-0049](../adr/0049-reseau-commun.md)).

A volume created with `vfctl add volume` belongs to no instance: several containers can use it, and it stays after them. With `pool=`, its files are in the folder of the pool, under `virtualfleet-volumes/`. Deleting it leaves these files in place, and creating it again finds them. Without `pool=`, Docker keeps it, and deleting it erases what it holds ([ADR-0038](../adr/0038-volumes-dans-un-pool.md)).

A private image is downloaded with the account of its registry, recognized by the address that begins its name (`docker.io` for Docker Hub). The account is checked, then encrypted with `secret.key`; a token that can only read is enough ([ADR-0024](../adr/0024-comptes-de-registre.md)).

## A bridge between the node and its VMs

With a Linux bridge, the node and its VMs of the local network reach each other, and an entrypoint can lead to them. VirtualFleet creates it from the page “Networks”, or:

```sh
sudo vfctl add bridge enp1s0                         # the card of the node goes into the bridge vfbr0
sudo vfctl add network lan for=vm type=bridge iface=vfbr0
sudo vfctl list bridge
sudo vfctl delete bridge vfbr0                       # the card takes the address of the node back
```

The bridge takes the address of the node, whose network is cut for a few seconds. VirtualFleet checks that the node has its address again and that the router answers, then you have 2 minutes to keep the change, with the button “Keep”, by answering the question of `vfctl`, or with `vfctl keep-bridge` from another terminal. **Otherwise, everything goes back to what it was**, even after a power cut: at once with `vfctl undo-bridge`, after the 2 minutes, or when the node restarts: nothing is written in `/etc` before you agree. Confirm from another machine than the node: this is what proves that it can still be reached. This is why `--yes` does not confirm for you.

- **VMs are already on the card?** Stop them first. Once the bridge is kept, VirtualFleet moves their network to it, and they keep their MAC address. A network of containers set on the card must be deleted, then created again on the bridge.
- **Your firewall names the card?** What comes in then goes through `vfbr0`: a rule such as “refuse on `enp1s0`” no longer sees it, and a hidden service may open. VirtualFleet shows these rules and does not go on without your agreement (`firewall=ignore`). First write the same ones for `vfbr0`. It does not read those of `iptables-legacy`, and says so.
- **The VMs of the bridge are on your local network**, like any other machine: they can open the interface of VirtualFleet if it is open to this network.
- **The node must be set** by systemd-networkd (alone or with netplan), NetworkManager or ifupdown, as Debian and Ubuntu do, with an IPv4 address on a wired card. A card that is Wi-Fi, already in a bridge or a bond, or that carries a VLAN is refused. So is a node with a disk on the network (NFS, iSCSI, NBD, Ceph).
- **With netplan**, its files do not change, but what they say about the card has no effect as long as the bridge exists: to change the address of the node, first delete the bridge.
- **Uninstalling VirtualFleet** leaves the bridge in place.

The change is made by a separate service, which runs as root and only knows these operations ([ADR-0059](../adr/0059-pont-du-noeud.md)). In case of trouble: `sudo journalctl -u virtualfleet-network`.

If it fails several times in a row, for example because it cannot read `/var/lib/virtualfleet-network/keeping.json`, systemd no longer starts it, even once the cause is gone. This file only exists if a change was interrupted, and is there to go back: before you remove it, check the settings of the network. Then:

```sh
sudo systemctl reset-failed virtualfleet-network.service virtualfleet-network.socket
sudo systemctl restart virtualfleet-network.socket
```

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

The firewall refuses what comes in, except from the node, from its entrypoints and to the ports of `open`. It needs the package `nftables`, keeps its rules in a table of its own and does not touch the others, except to let through what stays inside a bridge that VirtualFleet created, which Docker can block. This rule comes before those of `DOCKER-USER` and of `ufw route`, which therefore do not filter this traffic. It can do nothing on a bridge set directly on a network card: VirtualFleet then warns that the VM is exposed ([ADR-0034](../adr/0034-ipv6-et-pare-feu.md)). Such a network made with version 1.0 blocks fixed or random IPv6 addresses: create it again.

## The firewall of the server

The page "Firewall", under "Network", and `vfctl firewall` set the firewall of the server itself, held by UFW or by nftables ([ADR-0070](../adr/0070-pare-feu-du-noeud.md)). Only administrators can:

```sh
vfctl firewall                                                 # the rules, in their order
sudo vfctl firewall allow 22/tcp from=192.168.1.0/24 comment=admin
sudo vfctl firewall limit 2222/tcp                             # unless an address comes back too often
sudo vfctl firewall deny from=203.0.113.66 at=1                # first
sudo vfctl firewall set 2 from=10.0.0.0/8                      # also move, disable, enable, delete
sudo vfctl firewall default in=deny published=deny log=low     # when no rule matches
sudo vfctl firewall redirect 8080/tcp to=192.168.1.20:80       # with nftables only
sudo vfctl firewall on                                         # or off, which keeps the rules
sudo vfctl firewall use nftables                               # change the program
sudo vfctl firewall keep                                       # keep the trial, from another session
```

- **Every change is first a trial of 2 minutes.** VirtualFleet first tells what would close: SSH, the interface, an entrypoint, or your own access. You then have to keep it through a new connection, which the interface does by itself when you click "Keep". In a terminal, open another SSH session and run `sudo vfctl firewall keep` there. Without an answer, everything goes back to what it was, even if VirtualFleet stops or the server restarts.
- **The first rule that matches decides.** A rule on what comes in also applies to a port published by a container, which Docker usually opens past the firewall. A published port that no rule names stays open, unless you set `published=deny`; once a rule lets someone in to this port, the others follow the choice for what comes in. Over IPv6, a port whose container has no IPv6 address is served by a program of Docker on the server: it follows the rules of what comes in, like any other program.
- **One program at a time.** Changing it takes the rules along, and first shows those that the other cannot have. The rules added to UFW without VirtualFleet can be read and changed here; those it cannot represent can be moved or deleted, not changed.
- **The rules of others stay.** Those of Docker, libvirt, fail2ban, the VMs, and those that you wrote for nftables still apply. The page shows them, and VirtualFleet never touches them. Its own rules are in a separate table, `inet virtualfleet_node`.
- **What is already open goes on**: blocking an address stops its new connections, not those in progress.
- It takes an account, its password, and its code with the double authentication. Neither an API token, a routine nor an AI agent can change the firewall; `vfctl` can only do it from the server.
- With `firewalld`, the page shows the rules and cannot change them.
- A rented server often has a second firewall at its provider, which VirtualFleet does not see.

After the package `virtualfleet` is removed, the rules of UFW stay. Those of nftables are no longer put back when the server starts: change to UFW first, or set another firewall.

## Entrypoints and replicas

```sh
sudo vfctl add entrypoint web-in listen=:443 host=example.org target=api
sudo vfctl scale api min=1 max=5 when="conn>50 or cpu>70%"
sudo vfctl list entrypoint
```

An entrypoint shares the traffic of a port of the node between a container and its replicas, or leads to a VM, depending on the requested domain. In HTTPS, the certificate comes from Let's Encrypt and renews itself, if the domain leads to the node and if the port 443 is open from the Internet; `cert=` and `key=` give another one. The port 80 then redirects to HTTPS, unless `redirect=off`. `vfctl list entrypoint` warns when another program already holds the port 80 or 443 ([ADR-0016](../adr/0016-points-d-entree-et-replicas.md), [ADR-0017](../adr/0017-certificats.md)).

VirtualFleet also checks whether the Internet reaches an entrypoint. "Not confirmed" is not a failure: some routers refuse that you come back through their public address. It then gives the ports to forward in the router, and the address of the node ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)).

In the web interface, the page of an app has an "Entrypoints" tab: they are created, changed and deleted there, without the "Network" section. An entrypoint is **public**, or **private**: it then only listens on `127.0.0.1`, for the programs of the server and for SSH tunnels. In a terminal:

```sh
sudo vfctl set web-in listen=127.0.0.1:8080 proto=http host=    # private
sudo vfctl set web-in listen=:443 host=example.org tls=auto     # public
```

A public entrypoint can ask visitors for a password, over HTTPS, or only let in some IP addresses. VirtualFleet does it before the app receives anything:

```sh
sudo vfctl set web-in password-file=password.txt                # password-file=none removes it
sudo vfctl set web-in allow=203.0.113.7,2001:db8:1:2::/64       # allow=none opens it to all
```

A visitor may come in IPv4 or in IPv6: give both, and in IPv6 rather its network in `/64`. The others get a page that does not exist. The password lasts 7 days in a browser, and VirtualFleet cannot show it again. Three limits: a port that the container publishes still leads to it without any protection; behind a relay such as the proxy of Cloudflare, all visitors have the address of the relay, unless you [name it](visits.md#behind-cloudflare-or-another-relay); an outside service, such as a webhook, cannot give the password ([ADR-0056](../adr/0056-proteger-un-point-d-entree.md)).

`visits=on` counts the pages seen and the visitors of an entrypoint, without adding anything to the site nor keeping any IP address: see [Visits of a site](visits.md).

To tell your visitors about some work, put the site in maintenance. A page says so in its place, in French or in English after their browser, with your message if you give one. The instances keep running, and no alert opens if you stop them:

```sh
sudo vfctl set web-in maintenance=on message="Back at 6 pm"      # maintenance=off opens the site again
```

In the web interface, this is "Put in maintenance", in the menu "…" of the entrypoint. Everybody sees this page, you too; programs get the code 503 and a line of text. When no instance answers, VirtualFleet also shows a plain page, with nothing to set.

So that a single address cannot keep the whole site busy, limit what it may ask for in a minute:

```sh
sudo vfctl set web-in visitor-limit=600                          # visitor-limit=none removes the limit
```

Beyond that, it gets the code 429 and the time to wait. It is off by default. A page often takes dozens of files, and the people of a same home or office share an address: start high. **Behind Cloudflare or another relay, [name it first](visits.md#behind-cloudflare-or-another-relay)**: otherwise all your visitors have the same address, so a single limit for all. This limit does not stop an attack from thousands of addresses. The maintenance and the limit only hold in HTTP and in HTTPS ([ADR-0075](../adr/0075-maintenance-et-limite-de-requetes.md)).

For a program without a domain, over TCP or UDP:

```sh
sudo vfctl add entrypoint game-in proto=udp listen=:34197 target=game:34197
sudo vfctl add entrypoint dns-in proto=udp listen=192.168.1.10:53 target=dns:53 health=tcp
```

In UDP, a visitor stays on the same instance, and VirtualFleet counts sessions: what a visitor exchanges until 2 minutes of silence, or 5 seconds when it sent a single message. The instance is set aside when nothing listens on its port; `health=tcp` checks the same port over TCP instead, for a DNS server for instance. Port 53 is often taken already on one address of the node: give the one to use in `listen=`. The same number can serve in TCP and in UDP, with two entrypoints. The app sees the address of the node, not the one of the visitor. `allow=` works in UDP too, but an address of the Internet can be imitated there: the program must keep its own protections. With the firewall `ufw`, open the port in UDP: `sudo ufw allow 34197/udp` ([ADR-0053](../adr/0053-points-d-entree-udp.md)).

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

The supported providers are OVH, Cloudflare, GoDaddy, Hostinger, IONOS, Hetzner, Gandi, Infomaniak, Scaleway, AWS Route 53, Google Cloud DNS, Azure DNS and DigitalOcean ([ADR-0047](../adr/0047-plusieurs-fournisseurs-dns.md), [ADR-0054](../adr/0054-onze-fournisseurs-dns-de-plus.md)). `vfctl dns-keys` tells where to create the keys of each one, which rights to give them and how to limit them. For Google Cloud, `keys-file=` is the JSON file itself.

**Some keys open more than the domain you choose.** At GoDaddy, Infomaniak and DigitalOcean, they open every domain of the account; at Hostinger and IONOS, the whole account; at Hetzner, the whole project, and at Google Cloud, all its domains. VirtualFleet only touches the domains that you give it, but someone who steals the key could do more.

An alias, or a name whose answer depends on the visitor, is shown but never changed. At Cloudflare, the records are created without its proxy; if you turn it on for one of them, VirtualFleet keeps this choice.

VirtualFleet only changes and deletes the records that it created. When the Internet address of the node changes, they follow. The certificate of a managed domain is obtained with a proof in the DNS, without a port to open. An entrypoint takes its subdomain away with it; `dns=off` creates none. In the web interface, everything is on the page "Domains" ([ADR-0033](../adr/0033-domaines-et-sous-domaines.md)). Before the first try with a real account: the steps for [OVH](../essai-ovh.md), for [Cloudflare](../essai-cloudflare.md) and for [the others](../essai-fournisseurs-dns.md) (in French).
