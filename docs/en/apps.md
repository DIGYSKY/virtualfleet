# Apps

## From a Git repository

```sh
sudo vfctl add project shop
sudo vfctl add app front project=shop repo=https://git.example.org/me/front listen=8080 domain=shop.example.org
sudo vfctl deploy front                           # build the last commit of the branch, and put it online
sudo vfctl rollback front                         # put the previous version back, without building it again
sudo vfctl status app front                       # its versions; "deploy-log" says how each one went
sudo vfctl set app front branch=stable keep=10 secret-file.npm=token.txt
```

A new project has a network of its own: its apps reach each other by name, and no other project reaches them. Their domains and the Internet stay open. `isolated=off` leaves it on the common network, and `sudo vfctl set group shop isolated=on` isolates a project that exists, after it announces what starts again.

The node clones the repository, builds the image with its Dockerfile and keeps it for itself. The container is an ordinary instance: give its settings (`mem=`, `volume=`, `env.NAME=`, `env-file=.env`…) with `vfctl add app` and change them with `vfctl set`. A version only goes online if its port answers; otherwise, the previous one stays. Without a volume or a published port, there is no interruption. Read the secrets of the build with `RUN --mount=type=secret,id=npm`: they do not enter the image. Building takes Docker 29.10.2 or later, because of vulnerabilities in the versions before ([ADR-0025](../adr/0025-deployer-depuis-git.md)). In the web interface, everything is on the page "Projects". The list of versions says which ones come back at once, usually the last 5 (`keep=`), and which ones have to be built again.

`vfctl delete app` also deletes its images, its logs and the cache that its builds left in Docker, except what others use. It does not touch the repository.

The cache makes the next builds faster, but takes room, on the node and in the VM of each project that has one. In the web interface, it is on the page "Storage and images", tab "Images":

```sh
sudo vfctl list build-cache             # the room it takes, and the part of VirtualFleet
sudo vfctl clear-cache                  # the one of the node; "clear-cache shop" for the VM of a project
sudo vfctl clear-cache --all            # also what was built without VirtualFleet
```

The images and the versions online stay. The next builds take longer, and clearing is refused during one of them. A large clearing can take a while: after 45 seconds, Docker goes on alone, and the room taken goes down as it does.

VirtualFleet limits what its builds leave to 10 GiB, on the node and in the VM of each project. After a build, when no version waits any more, the steps used the longest ago are deleted until the cache is under the limit again. What was built without it is neither counted nor touched, and a new build stops this cleaning, which goes on after it. Change the limit on the page "Storage and images" or on the command line:

```sh
sudo vfctl settings build-cache-limit=30G   # off for no limit
```

This cleaning goes slowly, about 1 GiB every 5 minutes, to leave the disk to the rest: on a cache that is already large, it takes hours. Clearing by hand and deleting an app delete everything at once.

**A disk mounted with `discard`.** With this option, the disk is told of each piece deleted, one by one. On some rented servers, deleting 17 GB at once kept it busy for hours, and the apps answered badly. VirtualFleet sees this on the node: the cleaning then goes six times less often, 256 MiB at a time, and clearing by hand says so before asking you to confirm. It can still slow the server now and then. To remove the cause, take `discard` off the line of `/` in `/etc/fstab` (and off the one of the disk of Docker if it has its own), then:

```sh
sudo mount -o remount,nodiscard /
sudo systemctl enable --now fstrim.timer   # the freed room is told to the disk once a week
```

The disk of the VM of a project is not looked at.

VirtualFleet reads the Dockerfile to prepare the settings: the port (`EXPOSE`), the folders to keep (`VOLUME`), the stages and the arguments without a default value. It also reads the nearest `.env.example`, or a similar file, for the expected variables; if it finds none, it says so. The web interface fills the window with what it finds and says from which file each value comes; `vfctl add app … --dry-run` prints the same list. The example value of a password is never taken. Type the variables line by line or as the text of a `.env` file: nothing is lost from one to the other. On the command line, `env-file=` reads such a file, so its values do not stay in the history of the terminal. If the repository later asks for another port, a volume, an argument or one more variable, an alert offers it and nothing changes without your agreement:

```sh
vfctl suggestions shop                                      # what the repository now asks for
vfctl suggestions shop accept port env-file.API_KEY=key.txt
vfctl suggestions shop ignore volume./cache
```

An app follows its branch: each new commit is deployed within a minute. It can also follow the tags or the releases, or ask for an agreement before each version. An access that can read opens the private repositories of GitHub, Gitea or GitLab ([ADR-0026](../adr/0026-forges-et-declencheurs.md)).

```sh
sudo vfctl add forge mine type=gitea url=https://git.example.org token-file=token.txt
sudo vfctl repositories mine                      # the repositories that this access opens
sudo vfctl add app stock project=shop forge=mine repo=https://git.example.org/me/stock listen=3000
sudo vfctl set app stock on=tag 'tags=v*' approve=yes   # on=commit, tag, release or manual
sudo vfctl set app front paused=no                # start again after a rollback, which pauses it
```

The web interface offers the list of the repositories of the access, adds several at once and creates a GitHub App, which replaces the token with accesses of one hour. The App reads nothing until it is installed on GitHub, even for its owner: the interface leads there right after its creation. Removing an access from VirtualFleet does not delete the token on the forge.

Each open pull request can have its preview, a copy of the app at an address of its own, such as `https://front-12.preview.example.org`. It follows its commits and goes away with it:

```sh
sudo vfctl previews front on domain=preview.example.org var.MODE=test secret-file.API_KEY=test-key.txt
sudo vfctl previews front                         # the pull requests, their addresses and what is missing
sudo vfctl previews front password                # the password that opens the previews of the project
sudo vfctl previews front set max=5 days=14       # 5 at a time at most, removed after 14 days without a commit
```

A preview receives neither the variables nor the secrets of the app: it has its own, and its version stops and names what is missing. A pull request from a fork never has one. It takes an access to the forge and a domain managed by VirtualFleet. A token of Gitea or GitLab must be able to read the pull requests ([ADR-0043](../adr/0043-apercus-par-pull-request.md)).

Other triggers can come with the pull requests, or replace them:

```sh
sudo vfctl previews front set drafts=no label=preview       # only the pull requests that are ready, with this label
sudo vfctl previews front set 'branches=develop,feat/*'     # a preview for each branch like these, as long as it exists
sudo vfctl previews front set 'tags=v*-rc*'                 # a preview of the newest tag like this
sudo vfctl previews front set pulls=no                      # nothing more for the pull requests
sudo vfctl previews front set follow=no                     # a new commit waits for "deploy"
sudo vfctl previews front deploy branch=try                 # by hand: also tag=v2.0.0 or commit=…
sudo vfctl previews front delete b-try                      # the name that the list gives
```

VirtualFleet looks at the repository every minute. With the webhook of the app, it reacts within seconds: at the forge, choose the events for pushes, for branches and tags created and deleted, for pull requests and for their labels.

A branch whose pull request has a preview only has that one. A preview made by hand stays until someone deletes it, or for the time without a commit, as the others ([ADR-0063](../adr/0063-declencheurs-des-apercus.md)).

Each preview also has its own databases, with passwords of their own. For each one, you choose what it holds at first:

| Mode | What the preview gets | With each new version |
|---|---|---|
| `empty` (default) | an empty database | starts over |
| `production` | a copy of the data of the app | the copy stays |
| `staging` | the same staging database for all the previews | it stays, and is never deleted |
| `staging-copy` | a copy of the staging database | the copy stays |
| `script` | a database filled by an SQL script of the repository | starts over |

```sh
sudo vfctl previews front set db.data=production db-clean-file.data=clean.sql               # a copy, cleaned before use
sudo vfctl previews front set db.data=staging db-from.data=staging                          # one database for all
sudo vfctl previews front set db.compose/db=script db-script.compose/db=db/sample.sql       # the service db of the Compose file
sudo vfctl previews front set db-renew.data=yes db-limit.data=10G
sudo vfctl previews front deploy 12 fresh         # start over for one preview
```

With `production`, anyone who can push a branch can read the copied data: take away what is personal with a cleaning script. The real database is only read, and is not copied beyond 5 GiB unless you allow more. The staging database is an app of the catalog, in the same project, that no other app uses. PostgreSQL, MariaDB and MySQL are supported; the other linked services, such as Valkey, are always new and empty ([ADR-0062](../adr/0062-bases-des-apercus.md)).

With a Docker Compose file, each service has its container:

```sh
sudo vfctl add app shop project=site repo=https://git.example.org/me/shop --dry-run   # what the repository offers, without creating anything
sudo vfctl add app shop project=site repo=https://git.example.org/me/shop compose=compose.yaml service=web listen=8080 domain=shop.example.org secret-file.DB_PASSWORD=password.txt
sudo vfctl set app shop var.MODE=test
sudo vfctl set project site rights+=devices      # let its Compose files use the devices of the node
```

The services share a network of their own, and a version goes as a whole: if one fails, all go back to the previous one. What leaves the containers (folder of the node, socket of Docker, privileged mode, device…) is refused until an administrator grants it to the project. The ports of the file are only open on the node with the right `node_ports`; an entrypoint does not need it. An option that VirtualFleet does not know is refused with its name ([ADR-0027](../adr/0027-docker-compose.md)).

With a script `deploy-vm.sh`, each version has a new VM, where it runs once as an administrator:

```sh
#!/bin/sh
# vf: image=debian-13 vcpu=2 mem=2G disk=20G port=8080 data=20G
```

```sh
sudo vfctl add app server project=site repo=https://git.example.org/me/server script=deploy-vm.sh domain=server.example.org var.MODE=live
sudo vfctl set app server vm.mem=4G              # from the next version, whatever the script asks for
sudo vfctl deploy server --accept                # give the script a bigger VM than the one accepted
```

`data=` gives a disk that is kept from one version to the next, in `/data`; the rest of the VM goes away with it. With this disk, the app stops during the update. If the script fails or if the port does not answer, the old VM stays or comes back ([ADR-0030](../adr/0030-deployer-un-script-dans-une-vm.md)).

A project can have a VM of its own, chosen when it is created. Everything that it deploys is then built and runs inside, apart from the rest of the node, which only passes on the visitors of the domains:

```sh
sudo vfctl add project lab vm=yes                 # lab-vm: 2 vCPU, 4 GB, 40 GB
sudo vfctl add project lab vm.vcpu=4 vm.mem=8G    # or bigger
sudo vfctl add app test project=lab repo=https://git.example.org/me/test listen=8080 domain=test.example.org
```

A script `deploy-vm.sh` creates its VMs inside it, if the node allows nested virtualization. The VM goes away with the project ([ADR-0031](../adr/0031-vm-dediee-a-un-projet.md)).

## From the catalog

```sh
vfctl catalog                                     # the verified apps: PostgreSQL, Nextcloud, WordPress, Immich, Grafana…
vfctl catalog --community                         # those of the community
vfctl catalog postgresql                          # its versions, what it asks for and what it gives
vfctl add app base project=shop template=postgresql var.POOL=true   # with PgBouncer
vfctl set app front link=base && vfctl deploy front   # front receives DATABASE_URL, and reaches the database
vfctl access base                                 # its address and its passwords
vfctl add app cloud project=home template=nextcloud domain=cloud.example.org
vfctl update cloud version=35 to=nas              # after a backup of its data
```

VirtualFleet configures the app and creates its passwords, which it keeps encrypted. `link=base:STATS_` puts a prefix before the variables, when two apps give the same ones; `link=` removes all the links. Both apps are in the same project. In the web interface: the tab "Catalog", which can also create the project, or "Install an app" in a project.

A new version of VirtualFleet brings those of the apps, and nothing updates by itself. The data are backed up before the change, for 30 days; `backup=no` does without. PostgreSQL and MariaDB keep the major version of their installation ([ADR-0040](../adr/0040-catalogue-d-applications.md)).

The **Community** part comes from the public templates of Dokploy, converted and embedded. Nobody has tried them with VirtualFleet, and none of them gets a right on the node: those that ask for one are absent. Their name starts with `community/`, as in `template=community/ghost`. Before you install one, look at the images that it downloads and at who publishes them, prefer a project with its own VM, and change the default password if there is one ([ADR-0046](../adr/0046-catalogue-de-la-communaute.md)).

### The users of a database

A PostgreSQL or a MariaDB of the catalog starts with a single user, who can do everything. Give each person and each app its own, with only the rights that it needs: in the tab "Users" of the database, or on the command line ([ADR-0072](../adr/0072-utilisateurs-des-bases.md), in French). The database must be running, and you must be an administrator.

```sh
vfctl database base                                  # who may connect, and with which rights
vfctl database add-user base lea profile=read        # reads everything, even the tables to come
vfctl reveal shop/base.lea                           # the password, kept in the secrets of the project
vfctl database add-role base team profile=write && vfctl database add-user base tom roles=team
vfctl set app front link=lea@base && vfctl deploy front   # front connects as lea
vfctl database new-password base lea && vfctl relaunch shop/base.lea
vfctl database disable-user base tom                 # the connections are cut, nothing is lost
vfctl database delete-user base tom --give-to=lea    # what tom owns goes to lea
```

- **Three profiles** apply to the whole database, the tables made later included: `read`, `write`, which also reads, and `owner`, which can also make, change and delete the tables. Keep `owner` for people that you trust: with a trigger, an owner can act with the rights of the main user.
- **A role** gives the same profile to several users. In MariaDB, a user has only one.
- **The users made by hand** show too, with their rights. VirtualFleet does not know their password: change it to be able to choose them in a link.
- **The main user** and those of the system cannot be changed.
- **A new password** makes the former one refused at once. The connections that are open go on, and the apps take the new one when they are relaunched.
- **Deleting** a user of PostgreSQL who owns tables asks who gets them. In MariaDB, a view or a trigger that runs with the rights of a user keeps it from being deleted: disable it instead.
- **A backup** with an export keeps the users and their rights. A restore makes again those that are missing, and leaves the others their password of today. The rights given by hand do not come back.
- PostgreSQL gets a schema `virtualfleet` and three roles `virtualfleet_…` for this: do not delete them.
