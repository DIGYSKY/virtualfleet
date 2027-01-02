# Changelog

What changes for those who use VirtualFleet Core. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), the numbers follow [Semantic Versioning](https://semver.org/).

## [1.4.0] - 2027-01-02

### Added

- AI agents, such as Claude Code, can use VirtualFleet. Give one a token made for it, on the page "API tokens" or with `vfctl add token claude agent=yes`: it reads, starts, stops and deploys by itself, as far as its role allows, sees no secret, and never touches the accounts, the tokens, the firewall or the updates. It connects at the address of the interface followed by `/mcp`, or with `vfctl mcp` on the node or through SSH.
- What an agent wants to create, change or delete waits for an administrator. The page "Agent requests" and `vfctl requests` show exactly what would be done; accepting does it, once. A request expires after 24 hours, and is dropped when things changed since. An alert tells that one waits, and the notifications can carry it. With `ask-to-deploy=yes`, deploying waits too; with `ask-to-operate=yes`, so do starting, stopping and restarting.
- `vfctl` takes the token of the variable `VIRTUALFLEET_TOKEN`, even on the node, and ends with the code 6 when a person has to accept first.
- A page "Security", for administrators, tells what your server is exposed to: the ports that answer, even those of programs installed outside VirtualFleet, and from where each one can be reached, after the rules of the firewall and those of Docker. Above all, it lists what to correct, from the worst, with what corrects it: a database open to the Internet, a virtual machine without a firewall, a container that controls Docker, a public entrypoint without HTTPS, an administrator without double authentication and more. Accept a point with a reason: it comes back only if its situation changes. A new serious point opens an alert. On the command line: `vfctl security`.
- Manage the firewall of your server from the new page "Firewall", or with `vfctl firewall`: add, change, move, turn off and delete rules, for what comes in, goes out or goes through, in IPv4 and IPv6; choose what happens when no rule matches; read what was blocked. It works with UFW, whose rules it reads and keeps, and with nftables, which can also redirect ports; change from one to the other, and VirtualFleet first tells which rules would be lost. A rule also applies to the ports that containers publish, which Docker otherwise opens past the firewall. The rules of Docker, libvirt, fail2ban and your own nftables tables are shown, and never changed.
- A change of the firewall cannot lock you out: VirtualFleet first tells what it would close, then tries it for 2 minutes. You keep it through a new connection, which proves that you can still come in. Otherwise everything goes back to what it was, even if the server restarts.
- Give each person and each app its own user in a PostgreSQL or a MariaDB of the catalog, from the new tab "Users" of the database, or with `vfctl database`. See who may connect and with which rights, even those made by hand; add, disable and delete users, change their password, and gather them in roles. Three profiles, read, write and owner, apply to the whole database and to the tables made later. VirtualFleet makes the passwords and keeps them in the secrets of the project, and an app can connect as one of these users: `link=lea@base`. Deleting a user who owns tables asks who gets them.
- The export of a database before a backup also keeps its users, their profiles and their roles. A restore makes again those that are missing.
- The search of the interface finds everything that your role lets you see: also previews, domains, open ports, images, backups, snapshots, alerts, the catalog and, for an administrator, accounts, tokens, channels, accesses, scripts and the names of the secrets. It finds each setting by its name, even those of an instance, opens its page and highlights it. Its last answers search the activity and the audit log.
- An entrypoint can count its visits, once you ask for it: a tab "Visits" shows the pages seen, the visitors, how many times each one came and what they went through, with their country, city and Internet provider, over 7 days to 12 months. Nothing is added to the site, and no IP address is kept nor sent anywhere. In TCP and UDP, it counts the visitors and the volume. Also with `vfctl visits`.
- An optional line to paste in a site counts the pages of those that change page without loading again. The page `/.virtualfleet/visits` of a site tells its visitors what is counted, and lets them refuse.
- `relays=cloudflare`, or the addresses of your own relay, tell an entrypoint whom to believe about the address of its visitors. It is then the one that the visits, `allow=`, the tries of the password and the app see.
- Put a site in maintenance from the menu of its entrypoint, or with `vfctl set web-in maintenance=on message="Back at 6 pm"`: a page says so instead of the site, in the language of the visitor, and no alert opens meanwhile.
- `visitor-limit=600` limits the requests that one address may send to a site in a minute. Beyond that, it is refused for a moment, with the code 429. Off by default. Behind a relay, name it first with `relays=`.
- Settings for the visits: how long they are kept (13 months), the room that they may take (500 MB), and whether the node downloads the free base of DB-IP each month to tell the places.

### Changed

- When no instance of a site answers, people see a clean page, in French or in English, with a button to try again. Programs still get a line of text, with the same codes.

### Fixed

- On some long pages, the whole interface no longer slides up, with its header cut and an empty strip at the bottom.
- "Export before each backup" is only offered once the container of the database exists: clicked while it was created, it failed.
- On a slow node, a container that uses the network of another one no longer starts again when someone stops both, then starts the other one.

### Not tried in real conditions yet

The automatic tests pass for all of this, and we used it on test machines. Tell us what you see, [in the issues](https://github.com/DIGYSKY/virtualfleet/issues).

- The firewall and the page "Security" on a rented server, with its public address and the firewall of its provider.
- AI agents other than Claude Code, and `/mcp` at a domain of your own.
- The visits behind the real Cloudflare, with the traffic of the Internet, and in Safari or on a phone.
- The users of a database that runs in the virtual machine of a project.

## [1.3.0] - 2026-12-30

### Added

- A container can export its data just before each backup: `export=postgresql`, `export=mariadb`, which is for MySQL too, or a command of your own. The export is kept with the copy of the volumes. The databases that you install from the catalog do it without asking, and the interface offers it for those that you already have. An alert tells when an export fails; the rest of the backup is still good.
- Restore only the database of a backup, in the same instance or in another one that runs, even in a newer version of PostgreSQL or MariaDB: `vfctl restore 1f0c93ab export=yes into=db-18`, or "Only the database" in the interface. What was there is saved first.
- `vfctl fetch-export`, or "Download the export", gives the file to load elsewhere.
- Get a single file of a container back, without restoring the rest: "Browse the files" in the menu of a backup, or `vfctl files`. Download a file or a directory, or put it back in its place without a restart; what was there is saved first. For a backup made by an earlier version, VirtualFleet must first read it to its end, when you ask for it.
- A schedule can try its backups: about once a month, it restores a copy of each instance, without any network, port or access to the node, looks at whether it goes on, then deletes it. The outcome is beside the backup, and an alert opens when the copy does not work. Tick "Try a restore once a month", or use `trial=yes`.
- Alerts can also be sent to ntfy, to a Telegram bot and to Slack, from the page "Notifications" or with `vfctl add channel … type=ntfy|telegram|slack`. As for the others, a test message goes first, and addresses and tokens are encrypted and never shown again.
- An "Update" button in the settings installs the new version of VirtualFleet, without a terminal. An administrator gives their password again, and their code. The page reconnects by itself and says how it ended. If the new version does not answer after 5 minutes, the old one comes back by itself, with its database. The button appears from the version after this one, and the command still works.
- A sign of life can be sent to a monitor outside the server, such as Uptime Kuma or Healthchecks.io, which tells when the server stops: on the page "Notifications", or with `vfctl settings heartbeat-file=…`. Off by default; a plain call, with nothing about the server.
- A single alert says when containers do not run the latest version of their images, after a search made once a day; on by default. The page of the images, or `vfctl update-image IMAGE`, replaces them once you confirm: nothing updates by itself.

### Changed

- What the builds of VirtualFleet leave in the cache of Docker is now limited to 10 GiB, on the node and in the VM of each project: after a build, the oldest steps beyond it are deleted, a little at a time so that the disk stays free for the rest, more slowly still on a disk mounted with "discard". The images, and so the versions kept, stay. Change or remove the limit on the page "Storage and images", or with `vfctl settings build-cache-limit=…`.
- Clearing the build cache warns when the disk of Docker is mounted with "discard": deleting a lot at once may then slow the server for hours.
- A large clearing of the build cache no longer ends in "internal error": after 45 seconds, Docker goes on alone, and the interface and `vfctl` say so.
- While an update is installed with the button, VirtualFleet refuses the other changes, and the deployments, the backups and the routines wait.

### Security

- The services of the node that run as root no longer read files that the server could replace. Someone who had already taken over the server could become root through them.

### Fixed

- An app set up by a script that asks for a small disk can be added to a node with less than 10 GB left.
- A backup that pauses a container no longer raises an alert about its health check, until the next one.
- The versions of an app say which ones come back at once, and which ones have to be built again first. The list says how many are kept, and leads to the setting.
- The summary of an app built from a Dockerfile or a script leads to its container or its VM again.
- An entrypoint no longer says that its domain leads nowhere while VirtualFleet is putting that domain online, and a domain that had no address is noticed within seconds once it has one.
- With less than one request a second, the live share bar of an entrypoint fills its whole width, and the names of the instances are no longer cut.

### Not tried in real conditions yet

The automatic tests pass for all of this, but nobody has used it for real. Tell us what you see, [in the issues](https://github.com/DIGYSKY/virtualfleet/issues).

- Alerts sent to the real Telegram and Slack, and a sign of life sent to a real monitor. Alerts to the real ntfy work.
- The "Update" button on an arm64 server, and on Ubuntu with virtual machines: only tried for real on Debian 13 with an x86-64 processor.
- The export of a database of several gigabytes, and a file taken out of a very large volume.
- The slower clearing of the build cache, on a real disk mounted with "discard".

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
