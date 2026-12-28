# Changelog

What changes for those who use VirtualFleet Core. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), the numbers follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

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
