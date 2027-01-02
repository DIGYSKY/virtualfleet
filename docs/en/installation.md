# Install VirtualFleet Core

## What you need

- Debian 13, Ubuntu 24.04 or Ubuntu 26.04, on a 64-bit x86 processor, with `root` access.
- For virtual machines: virtualization turned on in the BIOS ("AMD-V" or "SVM", "Intel VT-x").
- 2 GB free for VirtualFleet and the engines, plus the space of your instances.

Docker and libvirt may be missing: the installation offers to add them. Those that are already there do not change, and what runs keeps running.

## Install

```sh
curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh
```

This script adds the repository of VirtualFleet to `apt`, installs the package, then starts `vfctl setup`. To read it first, open its address in a browser. To do the same by hand:

```sh
sudo install -d -m 755 /etc/apt/keyrings
sudo curl -fsSL -o /etc/apt/keyrings/virtualfleet.asc https://apt.virtualfleet.fr/virtualfleet.asc
sudo tee /etc/apt/sources.list.d/virtualfleet.sources <<'END'
Types: deb
URIs: https://apt.virtualfleet.fr
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/virtualfleet.asc
END
sudo apt update
sudo apt install virtualfleet
sudo vfctl setup
```

`vfctl setup` asks three questions at most:

1. **Install Docker?** It comes from the official repository of Docker: the version of the distribution is too old to build images without a known vulnerability.
2. **Install libvirt and QEMU?** They come from your distribution. On Debian 13, this version of libvirt [does not delete every snapshot](backups.md#delete-any-snapshot-on-debian-13).
3. **Open the interface to your network?** Yes is advised, to open it from your other computers. If the node has a public address, no is advised: the whole Internet could reach it.

Then it shows the address to open and an installation code. You can run the command again without risk: it only asks for what is missing, and only restarts VirtualFleet when something changed for it. `sudo vfctl setup --show` only shows the address and the code, and changes nothing. When nobody can answer, `sudo vfctl setup --yes` takes the advised answers, and `--docker`, `--vms` and `--listen` impose others.

## Open the interface for the first time

1. Open the address that is shown, such as `https://192.168.1.10:7443`.
2. **The browser shows a warning**, such as "Your connection is not private". This is expected: the certificate comes from your node, and not from an authority that browsers know. The connection is encrypted. To make sure that you talk to the right node, compare the SHA-256 fingerprint of the certificate with the one that `vfctl setup` printed. Then choose "Advanced", "Proceed".
3. Give the installation code, and create the administrator account.

The warning comes back on each new device. A [domain with a recognized certificate](#open-the-interface-elsewhere) makes it go away.

## Keep two keys safe

Copy these two files away from the node, for example to a password manager:

| File | Without it |
| --- | --- |
| `/var/lib/virtualfleet/secret.key` | Nobody can read the secrets stored in VirtualFleet |
| `/var/lib/virtualfleet/backup.key` | Nobody can read the backups |

## Open the interface elsewhere

**From the local network.** `sudo vfctl setup --listen=network` opens it to the whole network, `--listen=local` to the node only, `--listen=192.168.1.10:7443` on a single address. If the firewall `ufw` is active, let the port in: `sudo ufw allow from 192.168.1.0/24 to any port 7443 proto tcp`. Afterwards, [the page "Firewall"](network.md#the-firewall-of-the-server) is enough.

**From another computer, without opening anything.** An SSH tunnel is enough:

```sh
ssh -L 7443:127.0.0.1:7443 user@node    # then https://127.0.0.1:7443
```

**From anywhere, through a private network.** This is the safest way to reach it from afar: install WireGuard or Tailscale on the node, then give VirtualFleet the address that the node has there. The interface then only answers there:

```sh
sudo vfctl setup --listen=100.64.0.10:7443    # the address of the node in this network
```

**With a domain and a recognized certificate.** In "Settings", "Access to the interface", or on the command line:

```sh
sudo vfctl settings domain=virtualfleet.example.org tls=auto
```

The interface then shares the port 443 with your entrypoints, and only answers the local network, not the containers nor the VMs of the node. The previous address still works ([ADR-0028](../adr/0028-domaine-de-l-interface.md)). If the domain does not open at home, your router may refuse that a public name leads to a private address: add an exception for this domain.

To choose the networks that may enter, for instance when a relay of the local network passes on visits from the Internet, add them to `/etc/virtualfleet/environment`, then run `sudo systemctl restart virtualfleet`. The node itself always enters:

```sh
VF_INTERFACE_NETWORKS=192.168.1.0/24,10.8.0.0/24
```

**From the Internet.** "Open to the Internet" in the same place, or on the command line:

```sh
sudo vfctl settings internet=on     # internet=off to close it
```

**The whole Internet then sees the sign-in page, and an administrator who signs in there controls the whole machine.** A VPN remains safer. What to know:

- Each account must have two-factor authentication on this domain. Turn on yours first, in "My account".
- It takes a recognized certificate, and the router must send the port 443 to the node.
- `admin.token`, the first visit and the invitations do not work there: they stay on the local address.
- Behind a relay that hides the address of the visitors, failed attempts to sign in block everybody for 15 minutes. The local address stays open.

## Use the command line

On the node, `sudo vfctl list` works at once. To do without `sudo`, join the group `virtualfleet`, then open a new session. This group gives every right on the node, as the group `docker` does:

```sh
sudo usermod -aG virtualfleet $USER
```

To drive the node from another computer, see [the remote command line](accounts.md#the-remote-command-line).

## Update

The tab "Update" of the settings tells which version is installed, and whether a newer one is published. VirtualFleet never updates itself. There are two ways to install it: the button "Update", or the command on the node.

```sh
sudo apt update && sudo apt upgrade
```

To know on the command line whether there is a new version: `vfctl version --check`.

**From 1.0 to a newer version, first run the installation command again**, once: the key that signs the packages changed with 1.1, and `apt` refuses the new version as long as it does not know it ("Missing key" or "NO_PUBKEY"). Your settings and your instances do not change. The next keys will come with the updates.

```sh
curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh
```

The node looks for a new version once a day: it reads the public list of `apt.virtualfleet.fr`, hosted by GitHub, and sends nothing about your installation. GitHub only sees the IP address of the node. To stop looking: `vfctl settings update-check=off` ([ADR-0058](../adr/0058-savoir-qu-une-mise-a-jour-existe.md)).

Your instances keep running. The visitors of your entrypoints wait for a few seconds, while VirtualFleet restarts. A connection that lasts, such as a console or a big download, has 20 seconds to end before it is cut.

Before a change of format, VirtualFleet copies its database next to it, in `/var/lib/virtualfleet/virtualfleet.db.before-…`.

### With the button

The button "Update" shows to the administrators when a newer version is published. You must be logged in with an account, and give your password again, then a code if the double authentication is on. The API tokens and the routines cannot do it.

1. The node downloads the new version and the installed one, from `apt.virtualfleet.fr` only, and checks their signature.
2. It installs the new one. The page reconnects by itself and says how it ended.
3. **If the new version does not answer after 5 minutes, the old one comes back by itself**, with the database from before the update. Your instances are not touched.

Meanwhile, nothing else can be changed. The update does not begin while a task, a backup, a deployment or a routine is in progress, with less than 1 GB free, or when the package is held by `apt-mark hold`. The click and the result are in the audit log.

The button is not there if VirtualFleet was not installed with its package. The work is done by a small separate service, which runs as `root` and can do nothing else ([ADR-0064](../adr/0064-installer-une-mise-a-jour.md)). If it stops on the way, the node ends the work or goes back at the next startup. Its journal:

```sh
sudo journalctl -u virtualfleet-update -u virtualfleet-update-recover
```

### Go back to the previous version

A version that answers, but does not suit you, is removed by hand:

```sh
apt list --all-versions virtualfleet
sudo apt install --allow-downgrades virtualfleet=1.0.0
sudo apt-mark hold virtualfleet            # "unhold" to get the updates again
```

If the log then says that the database is too recent, put back the copy made before the update. An update leaves one for each change of format: take the one with the lowest number among those of this update, `before-0028-…` to go back from 1.4 to 1.3. After an update with the button, there is one in `/var/lib/virtualfleet/updates` too, named after the date: the last three are kept. What changed in VirtualFleet since then is lost, your instances are not:

```sh
sudo systemctl stop virtualfleet
cd /var/lib/virtualfleet
sudo mkdir recent && sudo mv virtualfleet.db virtualfleet.db-wal virtualfleet.db-shm recent/    # the last two may be missing
sudo cp -a virtualfleet.db.before-0028-… virtualfleet.db    # that of your update
sudo systemctl start virtualfleet
```

## When something is wrong

```sh
sudo vfctl doctor
```

The command looks at the system, the service, Docker, libvirt, the virtualization, the firewall, the rights, the ports and the space, then gives the command that fixes each problem. It changes nothing.

| Mark | Meaning |
| --- | --- |
| ✓ | Fine |
| ? | Cannot tell, often for want of being `root` |
| ! | A part will not work |
| ✗ | VirtualFleet cannot work |

Read the log of the service with `sudo journalctl -u virtualfleet -n 100`. The installation code is not in it: `sudo vfctl setup --show` gives it, as long as there is no account.

## Help the project

Nothing leaves your node unless you decide so, in the tab "Sharing" of the settings or on the command line. No feature depends on it.

| What | When | What leaves |
| --- | --- | --- |
| Anonymous statistics | Once a week, if you agree. The interface asks once, a week after the installation | The version, the system, the number of VMs, containers and apps in ranges, the features in use |
| Errors of VirtualFleet | When one happens, if you turn it on | The version, the system, the kind of error, its place in the code. No message, no line of the log |
| A report | When you send it | What you wrote, and the details that you read and changed |

```sh
vfctl stats show                           # exactly what would leave
vfctl stats on                             # or off
vfctl report problem.txt                   # writes a file to read, then to send
```

Neither the statistics nor the errors hold any name, address or identifier: the site adds them to its [public totals](https://virtualfleet.fr/en/statistics). In a report, VirtualFleet hides the secrets, addresses and names that it recognizes. **It cannot find them all: read it before you send it.** Reports are deleted after six months ([ADR-0060](../adr/0060-statistiques-et-rapports.md)).

## Uninstall

```sh
sudo apt remove virtualfleet               # or purge, to remove /etc/virtualfleet as well
```

The virtual machines and the containers stay and keep running. Two things stop:

- **The entrypoints no longer answer**, so your sites do not either.
- **The firewall of the virtual machines does not come back** at the next start of the node. A virtual machine that others can reach is then exposed.

`/var/lib/virtualfleet` stays as well, with its keys: install VirtualFleet again and everything is as you left it. To erase it for good, with the only key of your backups: `sudo rm -r /var/lib/virtualfleet`.

## What is installed

| Path | Role |
| --- | --- |
| `/usr/bin/vfctl` | The program: the server, the web interface and the command line |
| `virtualfleet.service` | The server. It runs as the account `virtualfleet`, not as `root` |
| `virtualfleet-firewall.service` | Puts back the firewall of the virtual machines at startup, before them |
| `virtualfleet-network.service` | Creates or deletes [a bridge of the node](network.md#a-bridge-between-the-node-and-its-vms), only on demand. It runs as `root`, for the time of the change |
| `virtualfleet-network-recover.service` | At startup, puts the network of the node back as it was if the power went out while a bridge was being kept |
| `virtualfleet-security.service` | Reads the ports and the rules of the firewall for [the page "Security"](monitoring.md#security), only on demand. It runs as `root`, and can write nowhere |
| `virtualfleet-nodewall.service` | Reads and changes [the firewall of the server](network.md#the-firewall-of-the-server), only when asked. It runs as `root`, for the time of a change and of its trial |
| `virtualfleet-nodewall-load.service` | When the server starts, puts back the firewall rules that VirtualFleet keeps, before the network |
| `virtualfleet-nodewall-recover.service` | When the server starts, undoes a change of the firewall that nobody had kept |
| `virtualfleet-update.service` | Installs [an update](#with-the-button) asked in the interface, and puts the old version back if the new one does not answer. It runs as `root`, for the time of the update |
| `virtualfleet-update-recover.service` | Ends an update that was interrupted, or goes back |
| `/etc/virtualfleet/environment` | The address of the interface, written by `vfctl setup`, and the networks that may open it |
| `/var/lib/virtualfleet` | The state: database, keys, certificate, history |
| `/var/lib/virtualfleet-update` | The state of the last update, that only `root` writes |
| `/run/virtualfleet/virtualfleet.sock` | The door of the command line |

The account `virtualfleet` is in the groups `docker` and `libvirt`. It prevents accidents, but it does not protect the node from VirtualFleet itself: whoever drives Docker can do anything ([ADR-0044](../adr/0044-installation-et-mises-a-jour.md)).
