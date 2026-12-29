# Changelog

What changes for those who use VirtualFleet Core. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), the numbers follow [Semantic Versioning](https://semver.org/).

## [1.2.0] - 2026-12-29

### Added

- Backups to an S3 storage, at a hosting company or on another machine, such as Garage: a copy that survives a theft or a fire. The files are encrypted on the node before they leave, and the keys of the storage are never shown again.
- A schedule of backups can send to two destinations, such as a NAS and an S3 storage. When one fails, the other still gets its backup.
- An upload limit for each S3 destination, without any by default.
- `vfctl fetch-state` takes the last state of VirtualFleet out of a destination when the node is lost, without any server.
- The SDKs for JavaScript, Python and Rust are installed like any other package: `npm install @virtualfleet/sdk`, `pip install virtualfleet-sdk`, `cargo add virtualfleet-sdk`.
- Anonymous statistics, only if an administrator agrees: once a week, the version, the system, how much runs in ranges, and the features in use. No name, no address, no identifier. The interface asks once, a week after the installation, and shows what would leave. `vfctl stats` does the same.
- "Report a problem", in the interface and with `vfctl report`: VirtualFleet prepares the report and hides what it recognizes, you read it, change it, then send it or keep the file.
- The errors of VirtualFleet itself can leave without asking each time. It is off until you turn it on, and only sends the kind of error and its place in the code.
- The preview of a pull request has its own databases, for what its app is linked to: empty, a copy of production, a staging database that all share, a copy of it, or filled by an SQL script of the repository. Each database has its setting, with a cleaning script and a size limit for the copies. "Start over" fills the databases of one preview again.
- Previews are no longer only for pull requests: also for the branches that match a pattern, such as `feat/*`, for the newest tag that matches one, such as `v*-rc*`, and for any branch, tag or commit that you ask for. The pull requests can be limited to those that are ready, or that have a label. New commits can wait until someone redeploys the preview.

### Changed

- In a preview, a database written in a Compose file now starts over with each new version. Turn "Start over with each new version" off to keep its data between commits, as before.
- The seven sections of the interface stay on the side of every page: Home, Instances, Apps, Network, Data, Monitoring and Settings. The list next to them only shows the open section, can be filtered, and starts with what needs attention.
- With the keyboard, that list is one stop, then the arrows go through it.
- The task log takes one line at the bottom: the last task, and how many failed. One click opens it, on the failures if there are any.
- The instances are in one table, with a line for each group and its menu. What needs attention comes first, with its cause. On a small laptop, ten instances are visible instead of one.
- The home page starts with what needs attention and the last tasks. Each line offers what helps: start the instance again, see its logs, see the storage.
- One number says how much needs attention, the same in the header, on the home page and on a phone. The sections show their part of it.
- The usual causes of a failure are told in the language of the interface: a full disk, a port already taken, an image that does not exist. The words of the engine stay in the activity.
- On a node where VirtualFleet runs nothing yet, the home page says where to begin: install an app, link a repository, or adopt what is already there.
- One Create button, on every page, for everything that can be made: VM, container, group, app from Git or of the catalog, entrypoint, domain, network, volume, scheduled backup and routine.
- The advanced settings of a VM or a container are in sections that open one by one, each with its summary. A section says when it was changed, and opens by itself when something in it is to be corrected.
- Every page of an instance, an app or an entrypoint has the same shape: its name and state, two or three buttons and a menu, then tabs that start with a summary. The page of an app has a tab for its versions, its previews, its entrypoints, its log and its settings, each with its own address. The links given before still work.
- The summary of an instance shows its use, its health and its last backup first, says which app uses it, and gathers its tasks and its events.
- On a phone: the bar at the bottom leads to Home, Instances, what needs attention, and More, which holds the rest by section, the theme and the account. The instances are a list with their button and their menu, and the menus and questions come from the bottom, under the thumb.
- On a phone, each row of a table is a small block that shows everything, headers included, instead of a table to scroll sideways.
- On the page of an instance, cloning and deleting are in the menu next to the daily actions.
- Every stop and restart asks first, and names the entrypoints that will stop answering and the apps that use what stops.

### Fixed

- On a version installed by hand, the tab "Update" warns, before the command, that going back to an older version can stop the database from opening.
- Where a domain is asked for, an administrator with a DNS access and no managed domain is told why there is no list, with a link to add one.
- The window that sets the password of a VM says that it does not open SSH, and leads to the SSH keys.
- An instance that runs but fails its health check says so in the tree, the list, the search and its page, instead of a green "Running".
- While the server does not answer, the filters and the task log no longer show 0, as if everything were gone.
- On a phone, the key figures of the home page are larger than their unit again.

### Not tried in real conditions yet

The automatic tests pass for all of this, but nobody has used it for real. Tell us what you see, [in the issues](https://github.com/DIGYSKY/virtualfleet/issues).

- Backups to the S3 storage of a hosting company: only tried with Garage, SeaweedFS and Versity, on our own machines. Restore one before you count on it.
- What starts a preview, with GitHub and GitLab: only tried with a real Gitea.
- In a preview, the copy of a database of several gigabytes.
- The new interface on a real phone, in Safari itself and with a screen reader: only tried in Chrome, Firefox and the engine of Safari, at the size of a phone too.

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
