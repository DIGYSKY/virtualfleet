# Changelog

What changes for those who use VirtualFleet Core. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), the numbers follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.1.0] - 2026-12-29

### To do when updating

- **Run the installation command again on each node**: `curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh`. The key that signs the packages changes: until then, `apt` refuses the new versions and says that a key is missing. Nothing else changes on the node.

### Added

- The page of an app lists its entrypoints, and creates, changes and deletes them there.
- An entrypoint is private to the server or public, with a warning before it opens to the Internet.
- An entrypoint can ask visitors for a password, or only let in some IP addresses.
- Entrypoints in UDP: a visitor stays on one instance, with the same measures, replicas and limits as in TCP.
- The console of a VM without a password offers to set one. The creation says that the console will need it.
- When a container that lends its network to others, such as a VPN, restarts without VirtualFleet, the containers that use this network are restarted and get it back. One that was stopped on purpose stays stopped.
- Subdomains and certificates at eleven more DNS providers: GoDaddy, Hostinger, IONOS, Hetzner, Gandi, Infomaniak, Scaleway, AWS Route 53, Google Cloud DNS, Azure DNS and DigitalOcean.
- Shared secrets in a read-only file instead of a variable, for containers and apps.
- An alert before a PostgreSQL of the catalog runs out of connections, and a warning before replicas fill it.
- A tab "Update" in the settings: the installed version, the last published one, how to install it, and links to the documentation, the release notes and the license. `vfctl version --check` tells the same.
- The node looks for a new version once a day on `apt.virtualfleet.fr`, without sending anything about itself. `vfctl settings update-check=off` stops it.
- Routines: scripts that run at fixed times, when something happens or on demand, in a disposable container or in an instance, never on the node.
- A Linux bridge made by VirtualFleet, from the page of the networks or with `vfctl add bridge`: the node and its VMs of the local network then reach each other, and an entrypoint can lead to them. The change is undone after 2 minutes, or when the node restarts, unless someone confirms that the node still answers. Rules of the firewall that name the card are shown first. The networks of VMs that were on the card move to the bridge.
- SDKs for the API in JavaScript, Python, Rust, Java and PHP, in `sdk/`, under the MIT licence. They are not published yet.

### Not tried in real conditions yet

The automatic tests pass for all of this, but nobody has used it for real. Tell us what you see, [in the issues](https://github.com/DIGYSKY/virtualfleet/issues).

- The DNS providers, except OVH: no test with a real account.
- Entrypoints in UDP: no test with visitors from the Internet.
- The Linux bridge: tried in virtual machines and containers, not on a real network card. Try it when someone can reach the node without its network.

### Fixed

- An HTTPS entrypoint with an automatic certificate can go back to HTTP.
- The page of a VM on the local network shows its address, as soon as its guest agent gives it, and the SSH command. It no longer offers to go through a node that does not reach the VM.
- A VM on a bridge set directly on a network card answers at a fixed or random IPv6 address. A network made before must be created again.
- `vfctl setup`, run again right after the installation, no longer restarts VirtualFleet for nothing.
- The adoption of a container that Docker calls unhealthy for a moment waits for it instead of failing at once. After a failure, the message quotes the last answer of the health check.

### Security

- Packages are signed with a key that can be replaced: the main one no longer leaves the maintainer. The next keys come with the updates.
- The repository of `apt` only takes back the former packages that can prove where they were built.
- A submodule of a Git repository cannot lead the node to a private network anymore, except on the server of the repository itself. The addresses of the node count as private.
- While it is closed to the Internet, the domain of the interface no longer answers the instances of the node. `VF_INTERFACE_NETWORKS` in `/etc/virtualfleet/environment` chooses the networks that may enter.
- Passwords made of common words or of keys that follow each other are refused, such as `Password2026!`. The present ones still work.
- A session ends after two hours without any open page, and after 12 hours as before.
- The installation code is no longer in the log of the service: `sudo vfctl setup --show` gives it.
- The certificate that a new node makes for itself cannot sign others anymore. A node that has one keeps it.
- An account can have 200 requests in progress, a client has a minute to send a request, and a connection that does nothing is closed after two minutes.
- Many addresses at once no longer give new tries at the password of a preview to those that must wait.

## [1.0.1] - 2026-12-28

### Security

- Many passwords tried at once on a preview no longer go past the limit of ten tries a minute.
- The cookie that opens a preview is hidden from the programs behind the other ports of its domain.
- Only an administrator can open a console in a container that has access to the node, such as one with the socket of Docker, a folder or a device of the node. Before, only privileged containers were kept from the operators.
- An operator, or an API token with this role, can only deploy a commit that the app follows: one of the last 1000 of its branch, or one of its tags. Before, any commit of the forge was accepted, even one that is only in a pull request. An administrator can still deploy any commit.

## [1.0.0] - 2026-12-28

First public version: one node.

### Added

- Docker containers and KVM virtual machines from one web interface, one command line and one API.
- Adoption of what already runs, without interrupting it.
- Entrypoints with load balancing, replicas, automatic scaling and automatic certificates.
- Apps from a Git repository, from a Docker Compose file or from a catalog, with a preview for each pull request.
- A catalog in two parts, with logos: apps that are tried with VirtualFleet, and apps of the community that nobody has tried and that get no right on the node.
- Networks, storage, domains and subdomains, firewall of the virtual machines.
- Consoles, logs, metrics, alerts and notifications.
- Backups, restoration and snapshots.
- Accounts, roles, two-factor authentication, API tokens, shared secrets and audit.
- Packages for Debian 13, Ubuntu 24.04 and Ubuntu 26.04, `vfctl setup` and `vfctl doctor`.
- Updates without refusing a visitor: they wait for a moment instead.
