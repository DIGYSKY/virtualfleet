# Changelog

What changes for those who use VirtualFleet Core. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), the numbers follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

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
