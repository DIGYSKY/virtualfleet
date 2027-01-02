<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/pictures/logo-dark.svg">
    <img src="docs/pictures/logo-light.svg" alt="VirtualFleet Core" width="480">
  </picture>
</p>

<p align="center">
  <strong>Your whole fleet, one command deck.</strong><br>
  The virtual machines and the Docker containers of your server, in one web interface and one command line.<br>
  Free, and installed at your place.
</p>

<p align="center">
  <a href="https://virtualfleet.fr">Website</a> ·
  <a href="LICENSE">AGPL v3</a> ·
  <a href="docs/en/installation.md">Install</a> ·
  <a href="docs/en/README.md">Documentation</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="README.fr.md">Français</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/pictures/en/summary-dark.webp">
  <img src="docs/pictures/en/summary-light.webp" alt="The home page of a node: what needs attention, the last tasks, the load and who uses the memory">
</picture>

VirtualFleet Core adds itself to a Linux machine that you already use. It shows what runs there, touches none of it until you ask, and manages the rest: from a virtual machine to an app deployed at each commit, with its domain and its certificate. It is a single program, and if it stops, your virtual machines and your containers go on.

## What it does

- **See everything.** What VirtualFleet Core created and what was there before, on the same page. Adopt the rest when you want to.
- **Put online.** Entrypoints in HTTP, HTTPS, TCP and UDP, with certificates, load balancing, replicas, automatic scaling, domains and subdomains.
- **Deploy.** From a Git repository, a Docker Compose file or a catalog of apps, with a rollback, and previews of the pull requests, branches and tags, each with its own databases.
- **Protect.** Encrypted backups to a disk, a NAS or an S3 storage, snapshots, a firewall for the server and one for the virtual machines, a page that tells what to correct, shared secrets, accounts with roles, two-factor authentication and an audit.
- **Automate.** Scripts that run at fixed times, when something happens or on demand, SDKs for the API in five languages, and AI agents that wait for your approval to create, change or delete.
- **Understand.** Load over a year, visits of your sites, logs, consoles, and alerts by e-mail, Discord, Slack, Telegram, ntfy or webhook.

<table>
  <tr>
    <td width="50%"><img src="docs/pictures/en/app-light.webp" alt="An app deployed from Git, with the previews of two pull requests and its versions"><br><sub>An app that follows its Git repository, and its previews</sub></td>
    <td width="50%"><img src="docs/pictures/en/traffic-light.webp" alt="An HTTPS entrypoint that shares its requests between a container and its replica"><br><sub>An entrypoint, shared between a container and its replica</sub></td>
  </tr>
  <tr>
    <td><img src="docs/pictures/en/instances-light.webp" alt="Virtual machines and containers in the same list, by group"><br><sub>Virtual machines and containers in the same list</sub></td>
    <td><img src="docs/pictures/en/catalog-light.webp" alt="The catalog: databases, storage, tools and security"><br><sub>The catalog of apps</sub></td>
  </tr>
</table>

<sub>This is the real interface, with example data.</sub>

## Install

On Debian 13, Ubuntu 24.04 or Ubuntu 26.04, on a 64-bit x86 processor:

```sh
curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh
```

It offers to install Docker and libvirt if they are missing, then gives the address of the interface and the code that creates the first account. To read before you run it, or to do it by hand: [the installation](docs/en/installation.md). Updates come with `apt`.

## Use

Everything that the interface does, the command line does too:

```sh
sudo vfctl list                     # everything that runs, managed by VirtualFleet Core or not
sudo vfctl add ctr api image=nginx:1.29 port=8080:80 mem=256M
sudo vfctl add vm web image=debian-13 vcpu=2 mem=4G disk=20G
sudo vfctl add entrypoint web-in listen=:443 host=example.org target=api
sudo vfctl backup web to=nas        # once the destination "nas" is added
sudo vfctl doctor                   # what is missing, and how to add it
```

[The documentation](docs/en/README.md) says the rest, with [every command](docs/cli.md) and [the API](docs/en/api.md).

## What to know before you start

- **One node.** VirtualFleet Core manages the machine on which it is installed. It neither joins several machines, nor moves an instance from one to another.
- **It is young.** Try it on a machine that you can afford to break, and keep backups elsewhere.
- **An administrator controls the whole machine**, as anyone who can use Docker does. Do not open the interface to the Internet without [reading this](docs/en/installation.md#open-the-interface-elsewhere).
- **Subdomains are created with thirteen DNS providers**: OVH, Cloudflare, GoDaddy, Hostinger, IONOS, Hetzner, Gandi, Infomaniak, Scaleway, AWS Route 53, Google Cloud DNS, Azure DNS and DigitalOcean. Only OVH was tried with a real account so far. With another provider, create the record yourself.
- **Some novelties have not been used for real yet**: entrypoints in UDP with visitors from the Internet, the Linux bridge on a real network card, backups to the S3 storage of a hosting company, what starts a preview with GitHub and GitLab, alerts to Telegram and Slack, and the firewall on a rented server.
- **Statistics only leave if an administrator agrees**, and the interface shows them first: no name, no address, no identifier.
- Folders of the node that are mounted in a container are not backed up: the backup names them.
- It drives Docker and KVM, and neither Podman, LXC nor Kubernetes.

## Two editions

| | VirtualFleet Core | VirtualFleet Enterprise |
| --- | --- | --- |
| What for | Everything on one node: all that this page describes | Several nodes, and what companies need: single sign-on, detailed roles, an audit to export |
| Licence | AGPL v3 | Commercial |
| State | This repository | Planned, not available yet |

Enterprise will be made of separate programs, which talk to Core through its public API. Core stays complete without it: no feature of Core will become a paid one.

## Take part

[Report a bug or an idea](https://github.com/DIGYSKY/virtualfleet/issues/new/choose), [report a vulnerability in private](SECURITY.md), [contribute](CONTRIBUTING.md). To build VirtualFleet Core and find your way in the code: [the architecture](docs/en/architecture.md).

## Licence

[AGPL v3](LICENSE), except the SDKs, under [MIT](sdk/LICENSE): use it, study it, change it and share it. Whoever offers a changed version as a service also publishes its source. What VirtualFleet Core embeds keeps its own licence: the list comes with the package, in `/usr/share/doc/virtualfleet/third-party.txt.gz`.
