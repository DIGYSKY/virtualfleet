# Commands

<!-- Written by "make generate". Do not edit. -->

What `vfctl COMMAND --help` prints. Exit codes: 0 success, 1 error, 2 invalid command or parameter, 3 name already taken, 4 not found, 5 refused (read-only instance, role or token), 6 a person has to accept it first (AI agent).

## vfctl accept

Accept what an AI agent asks for, which does it.

```text
vfctl accept ID

Accept what an AI agent asks for, which does it, once. Nothing is done if things changed since it asked: the agent has
to ask again. The audit log keeps who accepted.

Examples:
  vfctl accept k3m9x2ab
  vfctl accept k3m9x2ab --yes

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not ask for confirmation
```

## vfctl accept-risk

Live with a point of "vfctl security", until its situation changes.

```text
vfctl accept-risk ID reason=TEXT

Examples:
  vfctl security
  vfctl accept-risk 1f0c93ab reason="only my own network reaches it"

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl access

Show the address and the passwords of an app of the catalog.

```text
vfctl access APP

Show the address and the passwords of an app of the catalog. The audit log keeps a trace of it.

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl ack

Hide alerts that you know about, until they change or come back.

```text
vfctl ack ID...

Examples:
  vfctl list alert
  vfctl ack 1f0c93ab
  vfctl ack 1f0c93ab --undo

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --undo            show the alerts again
```

## vfctl add

Create an instance and start it, an entrypoint, a network, a storage pool, an account...

```text
vfctl add vm|ctr NAME image=IMAGE [KEY=VALUE...] [-- COMMAND...]
  vfctl add entrypoint NAME target=CONTAINER[:PORT] [KEY=VALUE...]
  vfctl add network NAME for=vm|ctr [KEY=VALUE...]
  vfctl add bridge CARD [firewall=ignore]
  vfctl add pool NAME path=DIRECTORY
  vfctl add volume NAME [pool=POOL]
  vfctl add image NAME for=vm|ctr
  vfctl add registry ADDRESS user=NAME password-file=FILE
  vfctl add group NAME [KEY=VALUE...]
  vfctl add secret GROUP/NAME file=FILE|generate=LENGTH [desc=TEXT]
  vfctl add project NAME
  vfctl add forge NAME type=TYPE token-file=FILE
  vfctl add app NAME project=PROJECT repo=ADDRESS [KEY=VALUE...]
  vfctl add script NAME file=FILE [about=TEXT]
  vfctl add dns NAME type=PROVIDER keys-file=FILE
  vfctl add domain DOMAIN dns=NAME [to=ADDRESSES]
  vfctl add subdomain SUBDOMAIN [to=ADDRESSES]
  vfctl add account NAME [role=ROLE]
  vfctl add token NAME [role=ROLE] [expires=90d]
  vfctl add destination NAME path=DIRECTORY
  vfctl add schedule NAME for=all|NAMES [KEY=VALUE...]
  vfctl add routine NAME file=FILE [KEY=VALUE...]
  vfctl add channel NAME type=TYPE [KEY=VALUE...]

Create an instance and start it, or open an entrypoint that shares the traffic between a container and its replicas.
An account comes with an invitation: whoever opens it chooses their password. The secret of a token is shown only once.

Parameters:
  image=             debian-13, nginx:1.27, or the https address of a qcow2 image for a VM
  group=             lab
  vcpu=              2, or 0.5 for a container
  mem=               512M, 4G
  network=           NAT by default, where containers reach each other by name. Given again, it adds another network
  disk=              vm only, 20G. Given again, it adds an empty disk: 50G, 50G:POOL or NAME:50G:POOL
  user=              account created on first boot, or the one that runs the program of a container
  ssh-key=           vm only, a public key, or the path of its file (repeatable)
  password-file=     vm only, a file that holds the password of the account, or /dev/stdin
  port=              8080:80, 127.0.0.1:53:53/udp, or 80 to let docker choose the host port (repeatable)
  volume=            ctr only, data:/data, /srv/data:/data:ro (repeatable)
  restart=           ctr only, no, always, on-failure or unless-stopped
  desc=              a few words about it
  tags=              web,test (repeatable)
  lock=              on to refuse its deletion
  stop=              60, the seconds before a stop is forced
  after=             db,cache, the instances that start first when several do: a group, or the VMs with the node (repeatable)
  delay=             30s, to wait before its start then
  ip=                a fixed address, with its mask for a VM: 192.168.150.20/24
  ip6=               a fixed IPv6 address, with its mask for a VM: 2001:db8::20/64
  dns=               9.9.9.9,1.1.1.1 (repeatable)
  host=              its name inside, the one of the instance by default
  cpupin=            2-3, the cores of the node it may use
  inside=            ctr, vm or both: what VirtualFleet manages inside it. For a container, ctr is Docker in Docker, and gives it every right on the node (repeatable)
  script=            vm only, docker, a script of "vfctl list script" that it runs once, in order (repeatable)
  source=            vm only, image, iso, disk or network: what image= is
  os=                vm only, linux, windows or other
  cpumodel=          vm only, host, x86-64-v3 or x86-64-v2
  topo=              vm only, cores, sockets or threads
  cpulimit=          vm only, 50, the percentage of its vcpu it may use
  cpuprio=           vm only, low, normal or high
  memmin=            vm only, 1G, down to which the node may take memory back
  balloon=           vm only, off to keep the memory it does not use
  huge=              vm only, on for huge pages, which the node must have
  nested=            vm only, on to run VMs inside it
  pool=              vm only, where its disks are
  format=            vm only, qcow2 or raw
  bus=               vm only, virtio, scsi or sata
  cache=             vm only, none, writeback or writethrough
  iops=              vm only, 2000, the operations per second at most
  discard=           vm only, off to keep the space of deleted files
  gw=                vm only, the gateway of a fixed address
  gw6=               vm only, the gateway of a fixed IPv6 address, if the network does not tell it
  reserve=           vm only, current, or 192.168.122.20: the address that its network always gives it
  firewall=          vm only, on to refuse what comes in, except from the node. By default, on where others can reach the VM
  open=              vm only, 22,53/udp,8000-8010, the ports that the firewall lets in (repeatable)
  mac=               vm only, 52:54:00:12:34:56
  nic=               vm only, virtio or e1000e
  mtu=               vm only, 1500
  rate=              vm only, 100, in Mbit/s
  tz=                vm only, Europe/Paris
  pkgs=              vm only, git,htop, installed on first boot (repeatable)
  sshpw=             vm only, off to refuse the password over SSH
  upgrade=           vm only, off to keep the packages of the image
  ci=                vm only, @cloud-init.yaml, more settings for the first boot
  fw=                vm only, uefi or bios
  boot=              vm only, disk, cdrom or network
  machine=           vm only, q35 or i440fx
  autostart=         vm only, off to leave it stopped when the node starts
  secure=            vm only, on for Secure Boot
  tpm=               vm only, on for a TPM 2.0
  video=             vm only, virtio, std or none
  pci=               vm only, 0000:01:00.0, a card of the node (repeatable)
  usb=               vm only, 1a86:55d4, a device of the node (repeatable)
  vnc=               vm only, off for no screen
  serial=            vm only, off for no serial console
  agent=             vm only, off to do without the agent of QEMU
  crash=             vm only, restart, stop or dump
  watchdog=          vm only, on to restart it when it no longer answers
  runner=            vm only, on to let VirtualFleet run scripts in it as root
  pull=              ctr only, missing, always or never
  share=             ctr only, the container whose network it uses, such as a VPN
  swap=              ctr only, 512M on top of its memory, or 0
  pids=              ctr only, 200, the processes it may have
  shm=               ctr only, 256M, the size of /dev/shm
  logs=              ctr only, 10Mx3: three files of 10M, or unlimited
  cmd=               ctr only, "npm start", instead of the command of the image
  entry=             ctr only, instead of the entrypoint of the image
  dir=               ctr only, /app
  init=              ctr only, on for a small init that ends lost processes
  ro=                ctr only, on to only write to the volumes
  export=            ctr only, postgresql, mariadb, or a command whose output each backup keeps; none for no export
  exporttime=        ctr only, 3600, the seconds before the export is given up
  hc=                ctr only, "curl -f http://localhost", or none
  hci=               ctr only, 30, the seconds between two checks
  hcr=               ctr only, 3, the failures before it is unhealthy
  caps=              ctr only, NET_ADMIN,SYS_TIME (repeatable)
  dev=               ctr only, /dev/ttyUSB0 (repeatable)
  gpu=               ctr only, dri or nvidia
  noesc=             ctr only, off to let its programs gain rights
  priv=              ctr only, on for every right on the node
  env.NAME=          ctr only, an environment variable (repeatable)
  env-file=          ctr only, a file of NAME=value lines such as .env (repeatable)
  env-secret.NAME=   ctr only, the secret of its group that gives this variable its value (repeatable)
  file-secret.PATH=  ctr only, the secret of its group to read in this file, in /run/secrets without a directory (repeatable)
  value.NAME=        vm only, a value that its scripts ask for (repeatable)
  value-file.NAME=   vm only, a file that holds such a value, for a secret (repeatable)

Parameters of an entrypoint:
  target=         api:8080, or api if it only has one port
  proto=          https, http, tcp or udp
  listen=         :443, or 127.0.0.1:8080 for one address of the node
  host=           shop.example.org, or empty for every domain
  dns=            off to leave the DNS of its domain alone. By default, VirtualFleet creates the subdomain when it manages the domain
  from=           web, the only isolated groups that may use it, separated by commas, or none for everybody
  allow=          203.0.113.7,2001:db8:1::/48, the only addresses and networks that may use it, or none for everybody
  password-file=  a file that holds the password that visitors must give, or /dev/stdin, or none to ask for none
  visits=         on to count its visitors and the pages that they see, or off
  uncounted=      203.0.113.7, the addresses and networks whose visits do not count, such as yours, or none
  relays=         cloudflare, or the addresses and networks of the relays that stand before it: they say where the visitors come from. none to believe nobody
  maintenance=    on to show a page that says so instead of the site, or off
  message=        "Back at 6 pm", what the maintenance page says, or empty for the usual words
  visitor-limit=  300, the requests that one address may send in a minute, or none. Behind a relay, set relays= first
  tls=            auto for a certificate from Let's Encrypt, or off
  cert=           your certificate and the intermediate ones, a file in PEM
  key=            its private key, a file in PEM
  redirect=       on to send port 80 to this HTTPS entrypoint, or off
  algo=           least-conn, round-robin, weighted or sticky
  weight=         2:1 to give the origin twice the share of a replica
  rule=           "maxconn=50 over=queue queue=100", what one instance takes at once
  health=         tcp, or a page such as /health. In UDP: udp, a port that does not refuse, or tcp
  every=          10s, between two health checks

Parameters of a network:
  for=     vm or ctr, the instances that will be on it
  type=    nat (default), isolated, or bridge for the local network
  range=   10.84.1.0/24, a free one by default; on a bridge, the addresses that containers may take
  range6=  IPv6 addresses too: auto for a private range behind the node, or a public one such as 2001:db8:1::/64 that your router sends to it
  iface=   the network card of the node, for a bridge

A bridge takes the network card of the node that it holds. firewall=ignore accepts that the rules of the firewall which name this card no longer see what comes in. The VMs on it and the node then reach each other. The network of the node is cut for a few seconds, and everything is undone after 2 minutes unless you confirm. With --yes, confirm with "vfctl keep-bridge".

Parameters of a storage pool, for the disks of VMs and the volumes of containers:
  path=  a directory of the node, such as /srv/vm

Parameters of a volume, that several containers can use and that stays after them:
  pool=  a storage pool, to keep its files on another disk; where docker keeps its own by default

Parameters of an image, to have its latest version before it is needed:
  for=  vm or ctr

Parameters of a registry of images that asks for an account. Its name is its address, docker.io for Docker Hub:
  user=           the name of the account
  password-file=  a file that holds its password, or better, a token that can only read, or /dev/stdin

Parameters of a group, which gives rules to its instances:
  desc=           what it is for
  ctr-network=    the network of the new containers that name none, or none
  vm-network=     the same for the VMs
  pool=           the storage pool of the disks of the new VMs, or none
  max-vcpu=       what its instances may ask for together, stopped ones included, or none
  max-mem=        the same for the memory, such as 8G
  max-disk=       the same for the disks of its VMs, such as 200G
  max-instances=  how many instances it may have, replicas included, or none
  isolated=       on for a network that no other group reaches, or off
  internet=       on (default) or off, for an isolated group

Parameters of a secret, a value that the instances and the apps of a group use by its name:
  file=      the file that holds its value, or /dev/stdin: a command stays in the history of the terminal
  generate=  32, to give it a random value of this many letters and digits instead
  desc=      what it opens

Parameters of a project, which gathers apps:
  desc=        what it is for
  isolated=    on when it is absent: its instances have a network of their own, which no other project reaches. "vfctl set group" changes it afterwards
  vm=          yes, to build and run everything of the project in a VM of its own, instead of the node. It is for good
  vm.vcpu=     2, the processors of this VM
  vm.mem=      4G, its memory
  vm.disk=     40G, its disk
  vm.ssh-key=  a public key that opens it, or the path of a file of keys

Parameters of an access to a forge, for private repositories:
  type=        github, gitea or gitlab
  url=         https://git.example.org, github.com or gitlab.com by default
  token-file=  a file that holds a token that can only read, or /dev/stdin
  The token needs read:repository on Gitea, read_api and read_repository on GitLab, and to read the contents on GitHub.
  The web interface also creates a GitHub App, whose tokens last one hour.

Parameters of an app, which is built from the Dockerfile of a repository. Those of a container also apply, but image= and group=:
  project=     the project that it belongs to
  template=    postgresql, an app of the catalog instead of a repository: see "vfctl catalog". Its settings are var.NAME=
  version=     18, the major version of this app. The usual one by default
  domain=      shop.example.org, to publish it there once it is online
  tls=         auto (default) for a certificate from Let's Encrypt, or off
  repo=        https://git.example.org/me/shop, a public repository unless forge= opens it
  branch=      the main one by default
  forge=       the access that opens a private repository
  on=          commit (default), tag, release or manual: what makes a new version by itself
  tags=        v*, the tags that count
  approve=     yes to accept each new version with "vfctl deploy", or no (default)
  compose=     compose.yaml, a file of Compose instead of a Dockerfile: each service gets its container
  service=     the service of the file of Compose that domain= and listen= are about
  script=      deploy-vm.sh, a script instead of a Dockerfile: each version gets a new VM, where it runs once as root
  vm.image=    debian-13, the image of these VMs, whatever the script asks for
  vm.vcpu=     2, their processors. 0 leaves it to the script
  vm.mem=      4G, their memory. 0 leaves it to the script
  vm.disk=     20G, their disk, which goes away with each version. 0 leaves it to the script
  vm.data=     20G, the disk that goes from one version to the next, in /data. 0 leaves it to the script
  vm.net=      the network of these VMs
  vm.ssh-key=  a public key that opens them, or the path of a file of keys
  dockerfile=  Dockerfile by default, from the root of the repository
  context=     the directory that the build sees, all of the repository by default
  stage=       the stage of the Dockerfile to stop at
  listen=      8080, the port that the program listens on: it must answer before a version goes online
  link=        the apps of the catalog that it uses, separated by commas: it receives their variables. data:STATS_ puts STATS_ before their names, and lea@data uses the user lea of this database
  keep=        5, how many earlier versions can come back at once. 1 with a script: each one is a VM
  arg.NAME=          an argument of the build (repeatable). With compose= or script=, var.NAME= is one of its variables
  secret-file.NAME=  a file that holds a secret of the build, for RUN --mount=type=secret,id=NAME, or a secret variable (repeatable)
  shared-secret.NAME=SECRET  the same, with the value of a secret of its project (repeatable). For a variable of the container: env-secret.NAME=SECRET

Parameters of a script, which a new VM runs once as root:
  file=   the file that holds it, or /dev/stdin
  about=  what it does
Comments at its top say which values it asks for, and gets in its environment:
  # vf-input DOMAIN: the domain of the site
  # vf-input PORT=8080: the port that it listens on, with a default
  # vf-secret TOKEN: opens the account, and never shows

Parameters of an access to a DNS provider, to create subdomains:
  type=       ovh, cloudflare, godaddy, hostinger, ionos, hetzner, gandi, infomaniak, scaleway, route53, google, azure or digitalocean
  region=     of an account at OVH: eu by default, or ca
  keys-file=  a file with the keys of the provider, one per line, or /dev/stdin. For OVH: the application key, the application secret and the consumer key. For Cloudflare, GoDaddy, Hostinger, Hetzner, Gandi, Infomaniak and DigitalOcean: the token. For IONOS: the public prefix and the secret. For Scaleway: the secret key. For AWS Route 53: the access key ID and the secret access key. For Google Cloud DNS: the JSON key of a service account. For Azure DNS: the tenant ID, the client ID and the client secret
  "vfctl dns-keys DOMAIN --type=PROVIDER" gives the page of the provider that creates keys.

Parameters of a domain whose subdomains VirtualFleet manages. The entrypoints then create theirs by themselves:
  dns=  the access that opens it
  to=   where its subdomains lead: 192.0.2.1,2001:db8::1, or ipv4 and ipv6 for the addresses of the node, which VirtualFleet follows. ipv4,ipv6 by default

Parameters of a subdomain:
  to=  192.0.2.1,2001:db8::1, or ipv4 and ipv6 for the addresses of the node, which VirtualFleet follows. By default, or with to=domain, the addresses set for its domain in VirtualFleet

Parameters of an account:
  role=  viewer (default), operator or admin

Parameters of a token:
  role=            viewer (default), operator or admin
  expires=         90d (default), 1y, or never
  agent=           yes for an AI agent: it reads, starts, stops and deploys by itself, and a person accepts the rest
  ask-to-deploy=   yes for an agent that also waits for a person before it deploys
  ask-to-operate=  yes for an agent that also waits for a person before it starts, stops or restarts

Roles:
  viewer    reads everything but the accounts, the tokens and the audit log
  operator  also starts, stops and restarts instances, and opens consoles
  admin     does everything

Parameters of a destination for the backups:
  path=       a directory of the node that exists, such as /mnt/backups, where a NAS may be mounted
  endpoint=   or the address of an S3 storage, such as https://s3.example.org, with the parameters below
  bucket=     a bucket of this storage, which exists
  prefix=     a directory in the bucket, when it has other things
  region=     not needed when the storage can tell it
  keys-file=  a file with the access key on one line and the secret key on the next one, or /dev/stdin
  limit=      what the backups may use of the network, in megabits per second; no limit by default

Parameters of a schedule of backups. Adding it again replaces it:
  for=     all, or instances and groups: web,db,group:shop
  except=  instances to leave out of all: cache,tests
  state=   yes to save the state of VirtualFleet too
  trial=   yes to restore a backup of each instance in a copy about once a month, to see whether it starts
  to=      the destination, not needed when there is only one, or two of them: nas,cloud
  at=      02:00 (default), in the time of the node
  days=    sat,sun; every day by default
  keep=    14 (default) backups of each instance, 30d for thirty days, or 7,30d to keep those that either holds; all keeps everything
  mode=    pause (default), stop or live, as for a backup
  paused=  yes to stop it for now

Parameters of a routine, a script that runs by itself. Adding it again replaces it, and keeps the secrets that are absent:
  file=     the file that holds the script, or /dev/stdin
  about=    what it does
  image=    of its own container: debian:stable-slim (default)
  in=       the instance that runs it instead, or none
  role=     what it may do with vfctl, from its own container: none (default), viewer or operator
  at=       02:00, in the time of the node, or none
  every=    15m or 6h, to run several times a day from the time of at=, or none
  days=     sat,sun; every day by default, or all
  on=       what starts it: alert-opened, alert-ended, deployment-succeeded, deployment-failed, backup-succeeded, backup-failed, separated by commas, or none
  only=     web,shop: only the events of these instances, apps or entrypoints, or none
  alerts=   stopped,health: only the alerts of these kinds, or none
  timeout=  1h (default), up to 24h: the script is then stopped
  paused=   yes to stop it for now
It never runs on the node itself. With a role, its own container has vfctl: viewer reads, and operator also starts, stops,
saves and deploys. Neither can create, delete or read a secret. Its text asks for values as the scripts of the VMs do,
given with value.NAME= or value-file.NAME= for a secret. It also finds VF_EVENT, VF_MESSAGE, VF_INSTANCE, VF_APP and
others in its environment when an event starts it.

Parameters of a channel, which tells the alerts. Adding it again replaces it, and keeps the secrets that are absent:
  type=           webhook, discord, slack, telegram, ntfy or email
  url-file=       a file that holds the address of the webhook or of the topic of ntfy, or /dev/stdin
  secret-file=    a file that holds what signs the messages to a webhook
  token-file=     a file that holds the token of the Telegram bot, or of ntfy if it asks for one
  chat=           the discussion of Telegram: its number, or @name of a public channel
  server=         smtp.example.org:465, for the e-mails
  security=       tls (default on port 465), starttls (default on the others) or none
  user=           the account on the mail server
  password-file=  a file that holds its password, or /dev/stdin
  from=           who sends the e-mails
  to=             who receives them: a@example.org,b@example.org
  alerts=         the kinds to tell, such as backup,deployment,operation. All of them by default
  ended=          no to only tell what begins
  language=       en (default) or fr
  paused=         yes to stop it for now
  VirtualFleet sends a test message before it keeps a channel. Addresses and tokens are secrets.

An automatic certificate means that you accept the terms of Let's Encrypt.

Examples:
  vfctl add vm web vcpu=2 mem=4G disk=20G image=debian-13 ssh-key=~/.ssh/id_ed25519.pub
  vfctl add ctr api image=nginx:1.27 port=8080:80 env.TZ=Europe/Paris volume=api-data:/data
  vfctl add ctr job image=busybox restart=no -- sleep 60
  vfctl add vm home image=debian-13 mem=4G inside=ctr && vfctl add ctr home/db image=postgres:18
  vfctl add entrypoint site-in proto=https host=shop.example.org target=site:80
  vfctl add network lab for=ctr type=isolated
  vfctl add network lan for=vm type=bridge iface=enp3s0
  vfctl add bridge enp3s0
  vfctl add pool data path=/srv/vm
  vfctl add image debian-13 for=vm
  vfctl add registry git.example.org user=dora password-file=token.txt
  vfctl add group lab max-mem=8G max-instances=10 isolated=on
  vfctl add secret lab/db-password generate=32 && vfctl add ctr db image=postgres:18 group=lab env-secret.POSTGRES_PASSWORD=db-password
  vfctl add project shop && vfctl add app front project=shop repo=https://git.example.org/me/front listen=8080 domain=shop.example.org
  vfctl add script docker file=install-docker.sh && vfctl add vm web image=debian-13 script=docker
  vfctl add dns perso type=ovh keys-file=keys.txt && vfctl add domain example.org dns=perso && vfctl add subdomain blog.example.org
  vfctl add account dora role=operator
  vfctl add token ci role=operator expires=1y
  vfctl add destination nas path=/mnt/nas/virtualfleet && vfctl add schedule nightly for=all state=yes at=03:00 keep=7,30d
  vfctl add routine tidy file=tidy.sh at=03:00 days=sun role=viewer
  vfctl add routine wake file=wake.sh on=alert-opened alerts=stopped only=web role=operator
  vfctl add channel team type=discord url-file=webhook.txt alerts=backup,deployment language=fr
  vfctl add channel phone type=ntfy url-file=topic.txt

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             with "bridge": start without asking
```

## vfctl adopt

Take over instances that VirtualFleet did not create.

```text
vfctl adopt [NAME[:NEW-NAME]...] [group=GROUP]

Take over instances that VirtualFleet did not create. Without --apply, show the plan and change nothing.
Without a name, show the latest adoptions.

Docker cannot mark a container that exists: VirtualFleet makes an identical one, with the same volumes. The old ones stay
on the node, stopped, until every new one works: until then, --undo puts everything back. A VM does not stop, unless
it gets another name.

Examples:
  vfctl adopt vpn media group=home
  vfctl adopt vpn media group=home --apply
  vfctl adopt maison_db_1:db --apply
  vfctl adopt vm/nas --apply

Flags:
      --apply            adopt them, and accept that they stop for a while
      --config string    how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait          do not wait for the end
  -o, --output format    output format: text, json or yaml (default text)
      --retry adoption   try again the step that failed in this adoption
      --socket string    Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --undo adoption    put back what this adoption changed
```

## vfctl audit

Show who did what, and what was refused.

```text
vfctl audit [TEXT]

Show who did what, most recent first: every change, every console, every login, and everything that a role does not
allow. With a text, only the entries that hold it.

Examples:
  vfctl audit
  vfctl audit web --result refused
  vfctl audit --actor dora --limit 200 -o json

Flags:
      --actor string    only what this account or this token did
      --before int      only the entries before this one, to read further back
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --limit int       how many entries to show, 200 at most (default 50)
  -o, --output format   output format: text, json or yaml (default text)
      --result string   only this result: done, running, refused or failed
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl backup

Save an instance and its data.

```text
vfctl backup NAME [KEY=VALUE...]

Save an instance and its data to a destination, that "vfctl add destination" made.

Parameters:
  to=    the destination, not needed when there is only one
  mode=  pause (default), stop for the cleanest copy, or live to stop nothing

Examples:
  vfctl add destination nas path=/mnt/nas/virtualfleet
  vfctl backup web
  vfctl backup db mode=stop to=nas

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for the end
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl backup-key

Write the key that opens the backups to a file, to keep it elsewhere.

```text
vfctl backup-key [FILE]

Write the key that opens the backups to a new file, or show it. Whoever has it can read every backup, and without it nobody can.
Keep it away from this node, such as in a password manager.

Examples:
  vfctl backup-key virtualfleet-backup.key

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl backup-state

Save what VirtualFleet itself knows, in a file or in a destination.

```text
vfctl backup-state FILE|to=DESTINATION

Save what VirtualFleet knows of the instances, its accounts, its keys and its certificate, in one encrypted file. It does not have the data of the instances.
"vfctl restore-state" puts it back, with the key that "vfctl backup-key" gives.

Examples:
  vfctl backup-state virtualfleet.state
  vfctl backup-state to=nas

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for the end
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl cancel

Give up the version of an app that is being built, or that waits.

```text
vfctl cancel APP [VERSION]

Examples:
  vfctl cancel shop

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl cancel-routine

Stop an execution of a routine, the last one by default.

```text
vfctl cancel-routine NAME [NUMBER]

Examples:
  vfctl cancel-routine tidy

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl catalog

List the apps that can be installed without a repository.

```text
vfctl catalog [NAME]

List the apps that can be installed without a repository, or say what one of them asks.
They come with VirtualFleet, and so do their new versions. Those of the community come from a
public collection: nobody has tried them with VirtualFleet, and they get no right.

Examples:
  vfctl catalog postgresql
  vfctl catalog --community
  vfctl add app data template=postgresql project=shop var.DB_NAME=shop

Flags:
      --community       list the apps of the community instead of those that VirtualFleet has tried
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl clear-cache

Clear the cache of the builds of the node, or of the VM of a project.

```text
vfctl clear-cache [PROJECT]

Clear the cache of the builds of the node, or of the VM of a project.

Docker keeps the result of each step, for the next build to go faster. The images and the versions online stay. See its size with "vfctl list build-cache".

Examples:
  vfctl clear-cache
  vfctl clear-cache shop --all

Flags:
      --all             also what was built without VirtualFleet, or before it kept track of the cache
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         say what would be done, and change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not ask for confirmation
```

## vfctl clone

Create an independent copy of a stopped instance, or of a group, and start it.

```text
vfctl clone SOURCE NAME [group=GROUP]
  vfctl clone group SOURCE NAME

Create an independent copy of a stopped instance, and start it. The disks of a VM and the volumes of a container are copied.
What two instances cannot both have stays with the original: a fixed address, the ports of the node, its devices.
The copy of a group has its rules, and a copy of each of its instances: lab-web becomes essai-web in the group essai, and so does web.

Examples:
  vfctl stop web && vfctl clone web web-test group=lab
  vfctl stop group lab && vfctl clone group lab essai

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl console

Open the serial console of a VM, or a shell in a container.

```text
vfctl console [vm|ctr] NAME

Open the serial console of a VM, or a shell in a container. Ctrl + ] leaves it.

The serial console of a VM asks for an account and its password. Press Enter if it shows nothing.

Examples:
  vfctl console web
  vfctl console web --user root --shell bash

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --shell string    program to run in a container (default bash, or sh)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --user string     account to use in a container (default the one of its image)
```

## vfctl database

Show or change the users of a database of the catalog.

```text
vfctl database APP

Show or change the users of a PostgreSQL or a MariaDB of the catalog, which must be running.

VirtualFleet makes the password of a user, and keeps it in a secret of the project: "vfctl reveal"
shows it, and an app uses it with link=USER@APP.

Profiles, on the whole database and the tables to come:
  read   read the tables
  write  also add, change and delete what they hold
  owner  also make, change and delete the tables themselves
  none   nothing more than its roles

Examples:
  vfctl database data
  vfctl database add-user data lea profile=read
  vfctl set app front link=lea@data

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl database add-role

Add a role to a database.

```text
vfctl database add-role APP ROLE [KEY=VALUE...]

Add a role to a database.

Parameters:
  profile=  read, write, owner or none, on the whole database

Profiles, on the whole database and the tables to come:
  read   read the tables
  write  also add, change and delete what they hold
  owner  also make, change and delete the tables themselves
  none   nothing more than its roles

Examples:
  vfctl database add-role data team profile=write

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl database add-user

Add a user to a database.

```text
vfctl database add-user APP USER [KEY=VALUE...]

Add a user to a database.

Parameters:
  profile=  read, write, owner or none, on the whole database
  roles=    the roles that it has, separated by commas, or none. One at most in MariaDB

Profiles, on the whole database and the tables to come:
  read   read the tables
  write  also add, change and delete what they hold
  owner  also make, change and delete the tables themselves
  none   nothing more than its roles

Examples:
  vfctl database add-user data lea profile=read
  vfctl database add-user data tom roles=team

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl database delete-role

Delete a role of a database.

```text
vfctl database delete-role APP ROLE

Delete a role of a database.

Examples:
  vfctl database delete-role data team

Flags:
      --config string    how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --give-to string   who gets the tables that it owns, in PostgreSQL
  -o, --output format    output format: text, json or yaml (default text)
      --socket string    Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes              do not ask
```

## vfctl database delete-user

Delete a user of a database.

```text
vfctl database delete-user APP USER

Delete a user of a database.

Examples:
  vfctl database delete-user data lea --give-to=tom

Flags:
      --config string    how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --give-to string   who gets the tables that it owns, in PostgreSQL
  -o, --output format    output format: text, json or yaml (default text)
      --socket string    Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes              do not ask
```

## vfctl database disable-user

Cut the connections of a user of a database, and keep it out without deleting it.

```text
vfctl database disable-user APP USER

Cut the connections of a user of a database, and keep it out without deleting it.

Examples:
  vfctl database disable-user data lea

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl database enable-user

Let a user of a database connect again.

```text
vfctl database enable-user APP USER

Let a user of a database connect again.

Examples:
  vfctl database enable-user data lea

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl database new-password

Give a new password to a user of a database.

```text
vfctl database new-password APP USER

Give a new password to a user of a database. The former one stops working at once, and the connections that are open go on.

Examples:
  vfctl database new-password data lea

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl database set-role

Change what a role of a database may do.

```text
vfctl database set-role APP ROLE KEY=VALUE...

Change what a role of a database may do.

Parameters:
  profile=  read, write, owner or none, on the whole database

Profiles, on the whole database and the tables to come:
  read   read the tables
  write  also add, change and delete what they hold
  owner  also make, change and delete the tables themselves
  none   nothing more than its roles

Examples:
  vfctl database set-role data team profile=read

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl database set-user

Change what a user of a database may do.

```text
vfctl database set-user APP USER KEY=VALUE...

Change what a user of a database may do.

Parameters:
  profile=  read, write, owner or none, on the whole database
  roles=    the roles that it has, separated by commas, or none. One at most in MariaDB

Profiles, on the whole database and the tables to come:
  read   read the tables
  write  also add, change and delete what they hold
  owner  also make, change and delete the tables themselves
  none   nothing more than its roles

Examples:
  vfctl database set-user data lea profile=write
  vfctl database set-user data lea profile=none roles=team

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl delete

Delete an instance and the volumes created for it, or something else.

```text
vfctl delete [vm|ctr|entrypoint|network|bridge|volume|pool|image|registry|group|secret|script|project|forge|app|dns|domain|subdomain|account|token|snapshot|backup|destination|schedule|routine|channel|visits] NAME

Delete an instance and the volumes created for it. With a group, all of its instances: .

Examples:
  vfctl delete web
  vfctl delete web --keep-volumes --yes
  vfctl delete entrypoint site-in
  vfctl delete network ctr/lab
  vfctl delete bridge vfbr0
  vfctl delete volume old-data
  vfctl delete image debian-13-95353a3ba848.qcow2
  vfctl delete image --old
  vfctl delete registry ghcr.io
  vfctl delete script docker
  vfctl delete app front --keep-volumes
  vfctl delete subdomain blog.example.org
  vfctl delete token ci
  vfctl delete backup 1f0c93ab
  vfctl delete snapshot web/before-update
  vfctl delete visits site-in

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --forget          only delete from VirtualFleet: an instance inside another one, whose engine does not answer, or a domain, whose subdomains stay at the provider
      --keep-volumes    keep the disks of a VM, or the volumes created for a container
      --no-wait         do not wait for the end of the operation
      --old             with "image": every version that a newer one replaced, and that no instance uses
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not ask for confirmation
```

## vfctl deploy

Build the last commit, tag or release of an app and put it online.

```text
vfctl deploy APP [commit=COMMIT]

Build the last commit, tag or release that an app follows, or the given commit, and put it online.
The version online stays until the new one is ready, and comes back if it fails. With a script that has
a data disk, it stops while the new one is made.

Who is not an administrator may only give one of the last 1000 commits of its branch, or one of the
tags that it follows.

Examples:
  vfctl deploy shop
  vfctl deploy shop --accept
  vfctl deploy shop --no-wait

Flags:
      --accept          give its VM all that its script asks for, now and later
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for the end
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl deploy-log

Show how a version was built and put online, the last one by default.

```text
vfctl deploy-log APP [VERSION]

Show how a version was built and put online, the last one by default. It goes on until the end of the version.

Examples:
  vfctl deploy-log shop
  vfctl deploy-log shop 12

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl dns-keys

Tell where to create the keys that open some domains.

```text
vfctl dns-keys DOMAIN...

Tell where to create keys at a DNS provider that open some domains, and nothing else of the account when the provider allows it.
The page of OVH knows the domains. For the others, the command also says what to choose there, or that the keys open the whole account.
Put the keys in a file, one per line, for "vfctl add dns". At Google Cloud, it is the JSON file itself.

Examples:
  vfctl dns-keys example.org
  vfctl dns-keys example.org --type=cloudflare

Flags:
      --region string   the part of OVH that has the account: eu (by default) or ca
      --type string     the provider: ovh, cloudflare, godaddy, hostinger, ionos, hetzner, gandi, infomaniak, scaleway, route53, google, azure or digitalocean (default "ovh")
```

## vfctl doctor

Check what this node has for VirtualFleet, and say how to add the rest.

```text
vfctl doctor

Look at the virtualization, Docker, libvirt, the firewall, the rights and the ports of this node. Nothing changes.
Without root, some checks only say that they do not know. The exit code is 1 when VirtualFleet itself cannot work.

Examples:
  sudo vfctl doctor
  sudo vfctl doctor -o json

Flags:
  -o, --output format   output format: text, json or yaml (default text)
```

## vfctl domains

List the domains that an access to a DNS provider opens.

```text
vfctl domains DNS

List the domains that an access to a DNS provider opens, managed by VirtualFleet or not. "vfctl list domain" gives those that it manages.

Examples:
  vfctl domains perso

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl drift

Settle a change made outside VirtualFleet: keep it, or restore what was asked.

```text
vfctl drift NAME accept|restore

Examples:
  vfctl drift web restore
  vfctl drift web accept

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not show the differences first
```

## vfctl fetch-export

Copy the export of a backup into a file, to load it elsewhere.

```text
vfctl fetch-export BACKUP FILE

Copy what an instance exported just before a backup into a new file, no longer encrypted. "vfctl set NAME export=..." says what is exported.
pg_restore reads the one of PostgreSQL, and the mariadb or mysql client the one of MariaDB.

Examples:
  vfctl set db export=postgresql
  vfctl backup db
  vfctl fetch-export 1f0c93ab db.dump

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl fetch-file

Copy a file of a backup, or a directory in a tar archive.

```text
vfctl fetch-file BACKUP PATH FILE

Copy a file of a backup of a container into a new file, no longer encrypted. A directory gives a tar archive.

Examples:
  vfctl fetch-file 1f0c93ab /data/notes.txt notes.txt
  vfctl fetch-file 1f0c93ab /data/photos photos.tar

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl fetch-state

Copy the last state of VirtualFleet out of a destination, when the node that saved it is lost.

```text
vfctl fetch-state FILE KEY=VALUE...

Copy the last state of VirtualFleet out of a destination into a new file, that "vfctl restore-state" reads. It needs no server: neither the lost one, nor a new one.
The destination is described as for "vfctl add destination".

Examples:
  vfctl fetch-state virtualfleet.state endpoint=https://s3.example.org bucket=backups keys-file=s3.keys --key virtualfleet-backup.key
  vfctl fetch-state virtualfleet.state path=/mnt/nas/virtualfleet --key virtualfleet-backup.key

Flags:
      --backup string   the end of the ID of an older one, rather than the last one
      --key string      file that holds the key of the backups
```

## vfctl files

List a directory of a backup of a container.

```text
vfctl files BACKUP [PATH]

List a directory of a backup of a container. The paths are those that the container has.
A backup made by VirtualFleet 1.2 or before has no list of its files: --read reads it to its end first, which takes a while.

Examples:
  vfctl files 1f0c93ab
  vfctl files 1f0c93ab /data/photos

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --read            read a backup that has no list of its files, and wait
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl firewall

Show or change the firewall of the node.

```text
vfctl firewall

Show or change the firewall of the node, held by UFW or by nftables.

The first rule that matches decides. A rule on what comes in also applies to the ports that
containers publish. The rules of other programs, such as Docker, libvirt or fail2ban, still
apply, and never change.

A change applies at once, for 2 minutes. To keep it, open another session on the node, such as a
new connection of SSH, and run "sudo vfctl firewall keep" there: this shows that you can still come in.
Otherwise the node undoes it, even if it restarts.

These commands only work on the node itself: no API token can change its firewall.

Examples:
  vfctl firewall
  vfctl firewall allow 22/tcp from=192.168.1.0/24 comment=admin
  vfctl firewall default in=deny
  vfctl firewall on

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl firewall allow

Add a rule that lets through.

```text
vfctl firewall allow [PORTS[/PROTOCOL]] [KEY=VALUE...]

Add a rule that lets through.

Parameters:
  port         22, 8000:8010, or several with commas, then /tcp or /udp
  protocol     tcp, udp, or another one that the firewall knows
  direction    in (default), out, or forward for what goes through the node
  from, to     an address or a network
  source-port  where it comes from
  on           the interface that it comes through
  by           the interface that it leaves by
  family       ipv4 or ipv6, both by default
  log          new for the connections that begin, all for every packet
  comment
  at           the place of the rule, the last one by default

Examples:
  vfctl firewall allow 443/tcp
  vfctl firewall allow direction=in from=10.0.0.0/8 at=1

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall default

Choose what happens to what no rule matches.

```text
vfctl firewall default KEY=VALUE...

Choose what happens to what no rule matches.

Parameters:
  in         what comes to the node: allow, deny or reject
  out        what leaves it
  forward    what goes through it to another machine
  published  the ports of containers that no rule names: allow or deny
  log        what goes to the journal, from off

Examples:
  vfctl firewall default in=deny out=allow
  vfctl firewall default published=deny log=low

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall delete

Delete rules.

```text
vfctl firewall delete NUMBER...

Delete rules.

Examples:
  vfctl firewall delete 3

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall deny

Add a rule that stops without an answer.

```text
vfctl firewall deny [PORTS[/PROTOCOL]] [KEY=VALUE...]

Add a rule that stops without an answer.

Parameters:
  port         22, 8000:8010, or several with commas, then /tcp or /udp
  protocol     tcp, udp, or another one that the firewall knows
  direction    in (default), out, or forward for what goes through the node
  from, to     an address or a network
  source-port  where it comes from
  on           the interface that it comes through
  by           the interface that it leaves by
  family       ipv4 or ipv6, both by default
  log          new for the connections that begin, all for every packet
  comment
  at           the place of the rule, the last one by default

Examples:
  vfctl firewall deny 443/tcp
  vfctl firewall deny direction=in from=10.0.0.0/8 at=1

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall disable

Keep rules without applying them.

```text
vfctl firewall disable NUMBER...

Keep rules without applying them.

Examples:
  vfctl firewall disable 3

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall enable

Apply rules again.

```text
vfctl firewall enable NUMBER...

Apply rules again.

Examples:
  vfctl firewall enable 3

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall keep

Keep the change that is tried, from a new session.

```text
vfctl firewall keep

Examples:
  vfctl firewall keep

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl firewall limit

Add a rule that lets through, unless an address comes back too often.

```text
vfctl firewall limit [PORTS[/PROTOCOL]] [KEY=VALUE...]

Add a rule that lets through, unless an address comes back too often.

Parameters:
  port         22, 8000:8010, or several with commas, then /tcp or /udp
  protocol     tcp, udp, or another one that the firewall knows
  direction    in (default), out, or forward for what goes through the node
  from, to     an address or a network
  source-port  where it comes from
  on           the interface that it comes through
  by           the interface that it leaves by
  family       ipv4 or ipv6, both by default
  log          new for the connections that begin, all for every packet
  comment
  at           the place of the rule, the last one by default

Examples:
  vfctl firewall limit 443/tcp
  vfctl firewall limit direction=in from=10.0.0.0/8 at=1

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall log

Show what the firewall wrote in the journal of the node.

```text
vfctl firewall log

Examples:
  vfctl firewall log

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl firewall move

Move a rule.

```text
vfctl firewall move NUMBER PLACE

Move a rule.

Examples:
  vfctl firewall move 5 1

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall off

Turn the firewall off, and keep its rules.

```text
vfctl firewall off

Turn the firewall off, and keep its rules.

Examples:
  vfctl firewall off

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall on

Turn the firewall on.

```text
vfctl firewall on

Turn the firewall on.

Examples:
  vfctl firewall on

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall redirect

Send a port of the node elsewhere, with nftables only.

```text
vfctl firewall redirect PORT/PROTOCOL to=TARGET [KEY=VALUE...]

Send a port of the node elsewhere, with nftables only.

Parameters:
  to       a port of the node, or an address and a port
  from     only for this address or network
  on       only for what comes through this interface
  comment

Examples:
  vfctl firewall redirect 8080/tcp to=80
  vfctl firewall redirect 2222/tcp to=192.168.1.20:22 from=192.168.1.0/24

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall reject

Add a rule that stops and says so.

```text
vfctl firewall reject [PORTS[/PROTOCOL]] [KEY=VALUE...]

Add a rule that stops and says so.

Parameters:
  port         22, 8000:8010, or several with commas, then /tcp or /udp
  protocol     tcp, udp, or another one that the firewall knows
  direction    in (default), out, or forward for what goes through the node
  from, to     an address or a network
  source-port  where it comes from
  on           the interface that it comes through
  by           the interface that it leaves by
  family       ipv4 or ipv6, both by default
  log          new for the connections that begin, all for every packet
  comment
  at           the place of the rule, the last one by default

Examples:
  vfctl firewall reject 443/tcp
  vfctl firewall reject direction=in from=10.0.0.0/8 at=1

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall set

Change a rule.

```text
vfctl firewall set NUMBER KEY=VALUE...

Change a rule.

Parameters:
  port         22, 8000:8010, or several with commas, then /tcp or /udp
  protocol     tcp, udp, or another one that the firewall knows
  direction    in (default), out, or forward for what goes through the node
  from, to     an address or a network
  source-port  where it comes from
  on           the interface that it comes through
  by           the interface that it leaves by
  family       ipv4 or ipv6, both by default
  log          new for the connections that begin, all for every packet
  comment
  at           the place of the rule, the last one by default
  action       allow, deny, reject or limit

Examples:
  vfctl firewall set 3 from=192.168.1.0/24
  vfctl firewall set 3 action=deny comment=

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall undo

Undo the change that is tried.

```text
vfctl firewall undo

Examples:
  vfctl firewall undo

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl firewall unredirect

Delete a redirection.

```text
vfctl firewall unredirect NUMBER

Delete a redirection.

Examples:
  vfctl firewall unredirect 1

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl firewall use

Hold the firewall with another program: ufw or nftables.

```text
vfctl firewall use PROGRAM

Hold the firewall with another program: ufw or nftables.

It takes the rules with it, and first says which ones it cannot have. The other program is turned off.

Examples:
  vfctl firewall use nftables

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what it would close, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             try the change without asking: it must still be kept
```

## vfctl history

Show what an instance used, the traffic of an entrypoint, or the node without a name.

```text
vfctl history [[vm|ctr|entrypoint] NAME]

Examples:
  vfctl history web --period 1h
  vfctl history
  vfctl history --storage / --period 30d -o json

Flags:
      --config string    how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format    output format: text, json or yaml (default text)
      --period string    how far back to go: 1h, 24h, 30d, 1y, all (default "24h")
      --socket string    Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --storage string   show this storage instead, as "vfctl top" names it
```

## vfctl invite

Give an account a new invitation, to choose another password.

```text
vfctl invite ACCOUNT

Give an account a new invitation: the one before expired, or its owner forgot the password or lost the phone of the
double authentication. The account works as before until the invitation is accepted. "vfctl add account" invites
someone new.

Examples:
  vfctl invite dora

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl keep-bridge

Keep the change of the network that waits for a confirmation.

```text
vfctl keep-bridge

Keep the change of the network that waits for a confirmation.

Adding or deleting a bridge is undone after 2 minutes, or when the node starts again, unless someone confirms that the node still answers. Do it from another machine: from the node itself, it proves nothing.

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl list

List the instances of this node, managed or not, or something else.

```text
vfctl list [entrypoint|network|bridge|volume|pool|image|build-cache|registry|group|secret|script|project|forge|app|dns|domain|subdomain|alert|account|token|snapshot|backup|destination|schedule|routine|channel]

Examples:
  vfctl list --type vm --group lab
  vfctl list -o json
  vfctl list network
  vfctl list alert
  vfctl list entrypoint

Flags:
      --check              for the images, ask which have a newer version
      --config string      how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --group string       only this group
  -o, --output format      output format: text, json or yaml (default text)
      --ownership string   only managed, external or orphan instances
      --socket string      Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --type string        only this type: vm or ctr
```

## vfctl logs

Show what a container wrote, or the serial console of a VM.

```text
vfctl logs [vm|ctr] NAME

Show what a container wrote, or what the serial console of a VM showed.

A VM is recorded from the first time VirtualFleet starts it. Its lines have no time.

Examples:
  vfctl logs web -f
  vfctl logs web -n 50 --times
  vfctl logs vm nas --all > nas.log

Flags:
      --all             everything the engine has kept, with the time and the source of each line
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -f, --follow          wait for the next lines, until Ctrl + C
  -n, --lines int       how many of the latest lines to show (default 200)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --times           show the time of each line
```

## vfctl mcp

Let an AI agent use VirtualFleet, through the Model Context Protocol.

```text
vfctl mcp

Let an AI agent use VirtualFleet, through the Model Context Protocol, on the standard input and output. A program such
as Claude Code starts this command, here or through SSH.

It takes the token of an agent, which "vfctl add token NAME agent=yes" makes: in a file that only you can read, in the
variable VIRTUALFLEET_TOKEN, or in the configuration that reaches a remote server.

An agent that may run any command as root on the node does not need this one, nor its limits. Give its SSH key this
command only, in authorized_keys: command="vfctl mcp --token-file FILE",restrict ssh-ed25519 ...

Examples:
  vfctl mcp --token-file /etc/virtualfleet/claude.token
  claude mcp add virtualfleet -- ssh my-server sudo vfctl mcp --token-file /etc/virtualfleet/claude.token

Flags:
      --config string       how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string       Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --token-file string   the file that holds the token of the agent
```

## vfctl operations

Show what VirtualFleet did lately on the instances, and what it is doing.

```text
vfctl operations

Show what VirtualFleet did lately on the instances, and what it is doing, most recent first. "vfctl status NAME" shows those of
one instance, and "vfctl audit" everything that was asked.

Examples:
  vfctl operations
  vfctl operations --limit 100 -o json

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --limit int       how many operations to show, 200 at most (default 20)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl passwd

Change your own password.

```text
vfctl passwd [ACCOUNT]

Change your own password. The other sessions of your account are closed. If you forgot it, an administrator can invite you
again: "vfctl invite ACCOUNT".

The passwords and the codes are asked in the terminal. Without a terminal, they are read from the input, one by line, in
the same order.

Examples:
  vfctl passwd dora

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl previews

Show each open pull request, branch or tag of an app at an address of its own.

```text
vfctl previews APP [on|off|set|deploy|delete|password] [PREVIEW [fresh]|key=value...]

Give each open pull request of an app a copy of it, at an address of its own such as
https://shop-12.preview.example.org, which follows its commits and goes away with it.

A preview has neither the variables nor the secrets of the app. A variable that the app has and the previews
do not stops them, until it gets a value here. What the app is linked to, such as a database, is new and
empty in each preview, unless a setting below asks for data. The pull requests that come from another
repository never have a preview.

The settings below say what else has a preview: some branches, the newest tag. You can also ask for any
branch, tag or commit: that preview stays until you delete it, or for as many days without a commit as
the others. PREVIEW is the number of a pull request, or what the list gives, such as b-develop.

  on [key=value...]     start to show them
  off                   stop, and delete the previews with their volumes
  set key=value...      change the settings below
  deploy PREVIEW [fresh]
                        deploy one again, or make it. fresh also fills its databases again
  deploy branch=NAME    make one by hand, or tag=NAME, or commit=HASH with its 40 characters
  delete PREVIEW        delete one with its volumes, until the next commit if it was not made by hand
  password [new|password-file=FILE]
                        show the password that opens the previews of the project, or change it

Settings:
  domain=    preview.example.org, under a domain that VirtualFleet manages: each one is right under it
  max=       3, how many at the same time
  days=      7, how long one stays without a commit
  pulls=     yes or no: a preview for each open pull request (yes)
  drafts=    yes or no: even for the drafts (yes)
  label=     preview, only for the pull requests that have this label. label=none for all of them
  branches=  develop,feat/*, a preview for each branch like these. branches=none for no branch
  tags=      v*-rc*, a preview for the newest tag like this. tags=none for no tag
  follow=    yes or no: deploy each new commit (yes), or wait for "deploy"  var.NAME=          a variable of the previews, for the program and for the build (repeatable). var.NAME-= takes it away
  secret-file.NAME=  the same, from a file: a command stays in the history of the terminal
  db.NAME=           what a database of the app begins with in the previews. NAME is the app of the catalog that it is,
                     or compose/ and the name of a service (repeatable):
                       empty         nothing, again with each version (this is the default)
                       production    a copy of the data of the app: whoever pushes a branch can then read them
                       staging       all the previews share the database of db-from.NAME, which stays
                       staging-copy  a copy of it for each preview
                       script        what the SQL script db-script.NAME of the repository puts there
  db-from.NAME=      staging, an app of the catalog in the same project that no other app uses
  db-script.NAME=    db/seed.sql, where the script is in the repository
  db-renew.NAME=     yes or no: begin again with each version. A copy stays unless you say yes
  db-clean-file.NAME=clean.sql, SQL that a copy goes through before the preview can read it. Empty takes it away
  db-limit.NAME=     5G, the largest database that is copied

Examples:
  vfctl previews shop on domain=preview.example.org var.MODE=test secret-file.API_KEY=test-key.txt
  vfctl previews shop set db.data=staging db-from.data=staging
  vfctl previews shop set branches=develop,feat/* tags=v*-rc*
  vfctl previews shop deploy branch=try
  vfctl previews shop
  vfctl previews shop password

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not ask for confirmation
```

## vfctl refuse

Refuse what an AI agent asks for.

```text
vfctl refuse ID

Examples:
  vfctl refuse k3m9x2ab --reason "wait for tonight"

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --reason string   why, for the agent
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl relaunch

Give the new value of a secret to what uses it.

```text
vfctl relaunch GROUP/SECRET [INSTANCE|app/NAME...]

Give the new value of a secret to what still has an earlier one, or to those that are named.
A container is recreated with its volumes, and an app is deployed again: VirtualFleet asks before anything stops.

Examples:
  vfctl relaunch lab/db-password
  vfctl relaunch lab/db-password web app/shop --yes

Flags:
      --config string      how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run            show what would be done, change nothing
      --no-wait            do not wait for the end of the operation
  -o, --output format      output format: text, json or yaml (default text)
      --socket string      Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --timeout duration   how long to wait for a clean stop before forcing it (default 30s); 0 forces it at once
  -y, --yes                do not ask for confirmation
```

## vfctl renew

Ask for a new automatic certificate at once.

```text
vfctl renew ENTRYPOINT

Ask for a new automatic certificate at once. VirtualFleet renews the certificates by itself when a third of their
validity is left, and tries again after a failure: use it once the cause of a failure is gone.

Examples:
  vfctl renew site-in

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl reopen-risk

Put back a point that was accepted among those to correct.

```text
vfctl reopen-risk ID

Examples:
  vfctl reopen-risk 1f0c93ab

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl repair

Put back the records of a subdomain, or try again.

```text
vfctl repair SUBDOMAIN

Put back the records of a subdomain that were changed or deleted at the provider, or try again at once after a failure.

Examples:
  vfctl repair blog.example.org

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl report

Report a problem to the project.

```text
vfctl report [FILE]

Write a report about a problem in FILE, for you to complete, then send it.

It holds the version, the system, the last crash and the last lines of the log of VirtualFleet. The names,
the addresses and the secrets that it recognizes are hidden, but nothing can find them all: read it first.

With --automatic=on, the errors of VirtualFleet itself also leave without asking. They hold no message and no
line of the log, only a kind of error and a place in the code of VirtualFleet.

For a vulnerability: https://github.com/DIGYSKY/virtualfleet/security/advisories/new

Examples:
  vfctl report problem.txt
  vfctl report --send=problem.txt --email=me@example.org
  vfctl report --automatic=on

Flags:
      --automatic string   on to send the errors of VirtualFleet without asking, or off
      --config string      how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --email string       your address, to get an answer
  -o, --output format      output format: text, json or yaml (default text)
      --send string        send this file, once you have completed it
      --socket string      Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes                send without asking to confirm
```

## vfctl repositories

List the repositories that an access to a forge opens.

```text
vfctl repositories FORGE [TEXT]

List the repositories that an access to a forge opens, or those whose name holds a text.
The archived ones and the empty ones are left out.

Examples:
  vfctl repositories home
  vfctl repositories home shop

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl requests

Show what the AI agents ask for, and wait for a person to accept.

```text
vfctl requests [ID]

Show what the AI agents ask for, and wait for a person to accept. With an ID, show exactly what would be done.

A request expires after 24 hours. Answer it with "vfctl accept" or "vfctl refuse".

Examples:
  vfctl requests
  vfctl requests k3m9x2ab
  vfctl requests --all -o json

Flags:
      --all             also show those that were answered, in the last 30 days
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl restart

Stop instances, then start them.

```text
vfctl restart [vm|ctr] NAME...
  vfctl restart group NAME

Stop instances, then start them. With a group, all of its instances: one at a time, in the order of a start.

Examples:
  vfctl restart web
  vfctl restart web api db
  vfctl restart group lab

Flags:
      --config string      how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run            show what would be done, change nothing
      --no-wait            do not wait for the end of the operation
  -o, --output format      output format: text, json or yaml (default text)
      --socket string      Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --timeout duration   how long to wait for a clean stop before forcing it (default 30s); 0 forces it at once
  -y, --yes                do not ask for confirmation
```

## vfctl restore

Give the data of a backup back to an instance, or to a new one.

```text
vfctl restore BACKUP [KEY=VALUE...]

Give the data of a backup back to the instance that it comes from. What this instance holds now is saved first, and kept for a week.
With as=, or when the instance is gone, the backup makes a new instance.
With export=yes, only the database is replaced, by the export that the instance made just before the backup.
With file=, only this file or this directory goes back where it was, and the container does not stop.

Parameters:
  as=      the name of a new instance, next to the one that was saved
  group=   the group of the new instance
  safety=  yes (default) to save first what the instance holds, or no
  export=  yes to only load the export of the database, in the instance that runs
  into=    with export=yes, another instance that runs the same kind of database, perhaps in a newer version
  file=    a file or a directory of a container, to only put this one back: file=/data/notes.txt

Examples:
  vfctl list backup
  vfctl restore 1f0c93ab
  vfctl restore 1f0c93ab as=web-yesterday
  vfctl restore 1f0c93ab export=yes into=db-18
  vfctl restore 1f0c93ab file=/data/notes.txt

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not ask for confirmation
```

## vfctl restore-state

Put back what VirtualFleet knew, while its server is stopped.

```text
vfctl restore-state FILE

Put back what "vfctl backup-state" or a schedule saved. In a destination, it is the file virtualfleet-state/ID/0-state.zst.age,
which "vfctl fetch-state" copies out of an S3 storage.
The server must be stopped. The files that are there move to a directory next to them: nothing is lost. The instances do not change.

Examples:
  systemctl stop virtualfleet
  vfctl restore-state virtualfleet.state --key virtualfleet-backup.key
  systemctl start virtualfleet

Flags:
      --key string         file that holds the key of the backups
      --state-dir string   directory of the state (default "/var/lib/virtualfleet")
  -y, --yes                do not ask for confirmation
```

## vfctl retry-scripts

Run the script that failed in a VM again, then those that follow it.

```text
vfctl retry-scripts VM

Examples:
  vfctl retry-scripts web

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for their end
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl reveal

Show the value of a secret.

```text
vfctl reveal GROUP/SECRET

Show the value of a secret. Only administrators can, and the audit log keeps a trace of it.

Examples:
  vfctl reveal lab/db-password

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl revert

Give a VM the disks and the settings that it had in a snapshot.

```text
vfctl revert VM/SNAPSHOT [safety=no]

Give a VM the disks and the settings that it had in a snapshot. It stops for a while. What it holds now is first kept in another snapshot, for a week.

Parameters:
  safety=  yes (default) to keep first what the VM holds in another snapshot, or no

Examples:
  vfctl list snapshot
  vfctl revert web/before-update

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not ask for confirmation
```

## vfctl rollback

Put an earlier version of an app back online.

```text
vfctl rollback APP [VERSION]

Put an earlier version of an app back online, the one before by default.
The settings of its container stay as they are today, and so does its data.

Examples:
  vfctl rollback shop
  vfctl rollback shop 12

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for the end
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl routine-log

Show what a routine printed, the last time by default.

```text
vfctl routine-log NAME [NUMBER]

Show what a routine printed, the last time by default. It goes on until the end of the execution.

Examples:
  vfctl routine-log tidy
  vfctl routine-log tidy 12

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl run-routine

Run a routine now, even a paused one, and show what it prints.

```text
vfctl run-routine NAME

Examples:
  vfctl run-routine tidy

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for its end
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl run-schedule

Make the backups of a schedule now.

```text
vfctl run-schedule NAME

Examples:
  vfctl run-schedule nightly
  vfctl list backup

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl scale

Choose how many replicas a container has, or let the load decide.

```text
vfctl scale NAME [KEY=VALUE...]

Choose how many replicas a container has, or let the load decide. Without a parameter, show its replicas.

A replica is a copy of the container, its origin. It shares its volumes, but publishes no port: an entrypoint
shares the traffic between them.

Parameters:
  replicas=  3, without the origin
  min=       1, the origin included
  max=       5, the origin included
  when=      "conn>50 or cpu>70%", among conn, cpu, mem, out, in and lat, joined by or, or by and
  for=       60s over a threshold before adding a replica
  down=      70%, the part of the thresholds under which a replica goes away
  downfor=   5m under it before removing a replica

Examples:
  vfctl scale api
  vfctl scale api replicas=3
  vfctl scale api min=1 max=5 when="conn>50 or cpu>70%" for=60s

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --force           accept that the replicas write to the same volumes as their origin
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl scan

Look in a destination for the backups that VirtualFleet does not know.

```text
vfctl scan DESTINATION

Examples:
  vfctl scan nas

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl script-log

Show what the scripts of a new VM printed.

```text
vfctl script-log VM [SCRIPT]

Show what the scripts of a new VM printed, all of them by default. It goes on until they end.

Examples:
  vfctl script-log web
  vfctl script-log web docker

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl security

Tell what the node is exposed to, and what to correct.

```text
vfctl security

Tell what the node is exposed to, and what to correct, from the worst.

It shows the ports that programs listen on, VirtualFleet's or not, and from where they can be
reached. This is deduced from the node, which it does not change: a router or the firewall of a
provider may refuse before it, or send it ports.

Examples:
  vfctl security
  vfctl security --all

Flags:
      --all             also show the ports that only the node reaches
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl serve

Run the server and the local agent.

```text
vfctl serve

Flags:
      --acme-ca string              PEM file with the certificates that authenticate this authority, if the system does not know it
      --acme-directory string       address of the authority that issues the certificates of the entrypoints (default "https://acme-v02.api.letsencrypt.org/directory")
      --interface-networks string   networks that may open the domain of the interface while it is closed to the Internet, such as 192.168.1.0/24,10.8.0.0/24 (default: the local ones, without those of the instances)
      --listen string               HTTPS address, empty to serve the socket only (default "127.0.0.1:7443")
      --log-format string           log format: json or text (default "json")
      --log-level string            log level: debug, info, warn or error (default "info")
      --socket string               path of the Unix socket to listen on (default "/run/virtualfleet/virtualfleet.sock")
      --state-dir string            directory of the state, the keys, the token and the certificate (default "/var/lib/virtualfleet")
```

## vfctl set

Change an instance, an entrypoint without interrupting its traffic, or the role of an account.

```text
vfctl set [vm|ctr|entrypoint] NAME KEY=VALUE...
  vfctl set account NAME role=ROLE
  vfctl set app NAME KEY=VALUE...
  vfctl set project NAME KEY=VALUE...
  vfctl set group NAME KEY=VALUE...
  vfctl set secret GROUP/NAME KEY=VALUE...
  vfctl set routine NAME KEY=VALUE...
  vfctl set domain DOMAIN [dns=NAME] [to=ADDRESSES]
  vfctl set subdomain SUBDOMAIN to=ADDRESSES

Change an instance, an entrypoint without interrupting its traffic, or the role of an account.
The parameters of an instance are those of "vfctl add". A container is recreated with its volumes when it must be, and a VM
gets most of its settings when it starts again: VirtualFleet asks before anything stops.

A list such as port= is replaced as a whole. port+=8080:80 adds to it, and port-=8080:80 takes away.
disk= grows the main disk, disk+=NAME:50G:POOL adds or grows another one, and disk-=NAME detaches it.
A key without a value goes back to the default, and env.NAME-= takes a variable away. env-file= gives several, and leaves the others.
env-secret.NAME=SECRET takes the value of a secret of its group, and env-secret.NAME-= takes the variable away.
file-secret.PATH=SECRET gives it in a file, in /run/secrets without a directory, and file-secret.PATH-= takes the file away.

Parameters of an entrypoint:
  target=         api:8080, or api if it only has one port
  proto=          https, http, tcp or udp
  listen=         :443, or 127.0.0.1:8080 for one address of the node
  host=           shop.example.org, or empty for every domain
  dns=            off to leave the DNS of its domain alone. By default, VirtualFleet creates the subdomain when it manages the domain
  from=           web, the only isolated groups that may use it, separated by commas, or none for everybody
  allow=          203.0.113.7,2001:db8:1::/48, the only addresses and networks that may use it, or none for everybody
  password-file=  a file that holds the password that visitors must give, or /dev/stdin, or none to ask for none
  visits=         on to count its visitors and the pages that they see, or off
  uncounted=      203.0.113.7, the addresses and networks whose visits do not count, such as yours, or none
  relays=         cloudflare, or the addresses and networks of the relays that stand before it: they say where the visitors come from. none to believe nobody
  maintenance=    on to show a page that says so instead of the site, or off
  message=        "Back at 6 pm", what the maintenance page says, or empty for the usual words
  visitor-limit=  300, the requests that one address may send in a minute, or none. Behind a relay, set relays= first
  tls=            auto for a certificate from Let's Encrypt, or off
  cert=           your certificate and the intermediate ones, a file in PEM
  key=            its private key, a file in PEM
  redirect=       on to send port 80 to this HTTPS entrypoint, or off
  algo=           least-conn, round-robin, weighted or sticky
  weight=         2:1 to give the origin twice the share of a replica
  rule=           "maxconn=50 over=queue queue=100", what one instance takes at once
  health=         tcp, or a page such as /health. In UDP: udp, a port that does not refuse, or tcp
  every=          10s, between two health checks
  pause=          an instance that must receive nothing more
  resume=         an instance that may receive traffic again

Parameters of an account:
  role=  viewer (default), operator or admin

Roles:
  viewer    reads everything but the accounts, the tokens and the audit log
  operator  also starts, stops and restarts instances, and opens consoles
  admin     does everything

Parameters of an app. arg.NAME-= and secret-file.NAME-= take one away:
  repo=        https://git.example.org/me/shop, a public repository unless forge= opens it
  branch=      the main one by default
  forge=       the access that opens a private repository
  on=          commit (default), tag, release or manual: what makes a new version by itself
  tags=        v*, the tags that count
  approve=     yes to accept each new version with "vfctl deploy", or no (default)
  compose=     compose.yaml, a file of Compose instead of a Dockerfile: each service gets its container
  service=     the service of the file of Compose that domain= and listen= are about
  script=      deploy-vm.sh, a script instead of a Dockerfile: each version gets a new VM, where it runs once as root
  vm.image=    debian-13, the image of these VMs, whatever the script asks for
  vm.vcpu=     2, their processors. 0 leaves it to the script
  vm.mem=      4G, their memory. 0 leaves it to the script
  vm.disk=     20G, their disk, which goes away with each version. 0 leaves it to the script
  vm.data=     20G, the disk that goes from one version to the next, in /data. 0 leaves it to the script
  vm.net=      the network of these VMs
  vm.ssh-key=  a public key that opens them, or the path of a file of keys
  dockerfile=  Dockerfile by default, from the root of the repository
  context=     the directory that the build sees, all of the repository by default
  stage=       the stage of the Dockerfile to stop at
  listen=      8080, the port that the program listens on: it must answer before a version goes online
  link=        the apps of the catalog that it uses, separated by commas: it receives their variables. data:STATS_ puts STATS_ before their names, and lea@data uses the user lea of this database
  keep=        5, how many earlier versions can come back at once. 1 with a script: each one is a VM
  paused=      yes to stop deploying by itself for a while, or no to go on
  arg.NAME=          an argument of the build (repeatable). With compose= or script=, var.NAME= is one of its variables
  secret-file.NAME=  a file that holds a secret of the build, for RUN --mount=type=secret,id=NAME, or a secret variable (repeatable)
  shared-secret.NAME=SECRET  the same, with the value of a secret of its project (repeatable). For a variable of the container: env-secret.NAME=SECRET

Parameters of a project:
  desc=    what it is for
  rights=  what its files of Compose may ask for, separated by commas: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports, or none. rights+= adds some

Parameters of a domain:
  dns=  the access that opens it
  to=   where its subdomains lead: 192.0.2.1,2001:db8::1, or ipv4 and ipv6 for the addresses of the node, which VirtualFleet follows. ipv4,ipv6 by default

Parameters of a subdomain:
  to=  192.0.2.1,2001:db8::1, or ipv4 and ipv6 for the addresses of the node, which VirtualFleet follows. By default, or with to=domain, the addresses set for its domain in VirtualFleet

Parameters of a group:
  desc=           what it is for
  ctr-network=    the network of the new containers that name none, or none
  vm-network=     the same for the VMs
  pool=           the storage pool of the disks of the new VMs, or none
  max-vcpu=       what its instances may ask for together, stopped ones included, or none
  max-mem=        the same for the memory, such as 8G
  max-disk=       the same for the disks of its VMs, such as 200G
  max-instances=  how many instances it may have, replicas included, or none
  isolated=       on for a network that no other group reaches, or off
  internet=       on (default) or off, for an isolated group

Parameters of a secret:
  file=      the file that holds its value, or /dev/stdin: a command stays in the history of the terminal
  generate=  32, to give it a random value of this many letters and digits instead
  desc=      what it opens

Parameters of a routine. What is not given does not change:
  file=     the file that holds the script, or /dev/stdin
  about=    what it does
  image=    of its own container: debian:stable-slim (default)
  in=       the instance that runs it instead, or none
  role=     what it may do with vfctl, from its own container: none (default), viewer or operator
  at=       02:00, in the time of the node, or none
  every=    15m or 6h, to run several times a day from the time of at=, or none
  days=     sat,sun; every day by default, or all
  on=       what starts it: alert-opened, alert-ended, deployment-succeeded, deployment-failed, backup-succeeded, backup-failed, separated by commas, or none
  only=     web,shop: only the events of these instances, apps or entrypoints, or none
  alerts=   stopped,health: only the alerts of these kinds, or none
  timeout=  1h (default), up to 24h: the script is then stopped
  paused=   yes to stop it for now

Examples:
  vfctl set web mem=2G vcpu=2
  vfctl set api image=nginx:1.29 port+=8443:443 env.TZ=Europe/Paris
  vfctl set site-in host=www.example.org
  vfctl set site-in algo=sticky rule="maxconn=50 over=reject"
  vfctl set site-in pause=site-replica-0
  vfctl set account dora role=viewer
  vfctl set app front branch=stable

Flags:
      --config string      how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run            show what would be done, change nothing
      --no-wait            do not wait for the end of the operation
  -o, --output format      output format: text, json or yaml (default text)
      --restart            restart the instance if that is what it takes, without asking
      --socket string      Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --timeout duration   how long to wait for a clean stop before forcing it (default 30s); 0 forces it at once
  -y, --yes                do not ask before an instance stops for a while
```

## vfctl settings

Show or change the settings of the server.

```text
vfctl settings [key=value ...]

Show the settings of the server, or change those that are given:

  storage-alert        85%
  memory-alert         90%
  memory-alert-after   5m
  connections-alert    80%, of those that a PostgreSQL of the catalog accepts
  stop-alert           on or off
  health-alert         on or off
  drift-alert          on or off
  operation-alert      on or off
  certificate-alert    on or off
  entrypoint-alert     on or off
  backup-alert         on or off
  image-alert          on or off; while on, the registries are asked once a day
  security-alert       on or off, when something serious exposes the node
  history              30d, 1y; what is older is erased at once
  console-idle         30m, before a console that nobody uses is closed
  update-check         on to look for a new version of VirtualFleet every day, or off
  build-cache-limit    10G, the room that the cache of the builds of VirtualFleet may take on each engine; off for no limit
  visits-history       13mo, how long the visits of the entrypoints are kept: 25mo at most
  visits-limit         500M, the room that the visits may take: the oldest days then go first
  visits-places        on to tell the country, the city and the provider of the visitors, with the base of DB-IP that the node downloads, or off
  heartbeat-file       a file that holds the address that a monitor outside the node gave, or /dev/stdin
  heartbeat            off to no longer send a sign of life; heartbeat-file= gives its address
  heartbeat-every      5m, between two signs of life
  domain               of the web interface, on port 443; nothing after = to have none
  internet             on lets the Internet reach this domain, and asks every account for the double authentication there; off for the local network only
  tls                  auto for a certificate from Let's Encrypt on this domain, or virtualfleet for its own
  cert                 your certificate for this domain and the intermediate ones, a file in PEM
  key                  the key of this certificate, a file in PEM

Examples:
  vfctl settings
  vfctl settings storage-alert=80 history=1y
  vfctl settings domain=virtualfleet.example.org tls=auto
  vfctl settings internet=on

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl setup

Finish the installation: engines, access to the interface, first account.

```text
vfctl setup

Offer to install Docker and libvirt when they are missing, and to open the web interface to the local network.
Then show its address and the code that creates the first account. It can be run again at any time: it only asks about what is missing.
What already runs on this node does not change, and VirtualFleet only restarts when it has to.

Examples:
  sudo vfctl setup
  sudo vfctl setup --yes                     # accept what it advises
  sudo vfctl setup --yes --vms=no --listen=local
  sudo vfctl setup --show                    # only read the address and the code again

Flags:
      --docker string   install Docker if it is missing: yes, no or ask (default "ask")
      --listen string   where the interface answers: local, network, or an address such as 192.168.1.10:7443
      --show            only show the address of the interface and the installation code: nothing changes, nothing restarts
      --vms string      install libvirt and QEMU if they are missing: yes, no or ask (default "ask")
  -y, --yes             accept what VirtualFleet advises instead of asking
```

## vfctl setup-script

Print what prepares an existing VM to run instances.

```text
vfctl setup-script VM

Print the script that prepares a VM to run instances that VirtualFleet manages. It must run once in the VM, as root.
A VM created with inside= has already done it. Another one needs inside= first, then a restart.
The script installs what is missing, and lets this node alone reach the engines of the VM, without the network.

Examples:
  vfctl set home inside=ctr --restart
  vfctl setup-script home | ssh admin@home sudo sh

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl snapshot

Keep the disks of a VM as they are now, to go back to them.

```text
vfctl snapshot VM [name=NAME]

Keep the disks of a VM as they are now, to go back to them. The VM goes on, and its memory is not kept.
A snapshot is on the same disk as the VM: only a backup protects from its loss.

Parameters:
  name=  lowercase letters, digits and dashes; the time by default

Examples:
  vfctl snapshot web
  vfctl snapshot web name=before-update
  vfctl revert web/before-update

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for the end
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl start

Start instances.

```text
vfctl start [vm|ctr] NAME...
  vfctl start group NAME

Start instances. With a group, all of its instances: each one waits for those that after= names, until they are ready, then for its delay=.

Examples:
  vfctl start web
  vfctl start web api db
  vfctl start group lab

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl stats

See or share anonymous statistics with the project.

```text
vfctl stats [show|on|off]

Help the project to know what is used. Nothing leaves without your agreement.

Once a week, the server sends the few lines that "vfctl stats" shows: no identifier, no name, no address.
The totals are public: https://virtualfleet.fr/en/statistics

Examples:
  vfctl stats        # exactly what would leave
  vfctl stats on
  vfctl stats off

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl status

Show an instance, an entrypoint, an app, a script, a routine or a secret in detail, or the node without a name.

```text
vfctl status [[vm|ctr|entrypoint|app|script|routine|secret] NAME]

Examples:
  vfctl status web
  vfctl status entrypoint site-in
  vfctl status app front
  vfctl status

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl stop

Stop instances, by force after a delay.

```text
vfctl stop [vm|ctr] NAME...
  vfctl stop group NAME

Stop instances, by force after a delay. With a group, all of its instances: in the opposite order of a start.

Examples:
  vfctl stop web
  vfctl stop web api db
  vfctl stop group lab

Flags:
      --config string      how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run            show what would be done, change nothing
      --no-wait            do not wait for the end of the operation
  -o, --output format      output format: text, json or yaml (default text)
      --socket string      Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --timeout duration   how long to wait for a clean stop before forcing it (default 30s); 0 forces it at once
  -y, --yes                do not ask for confirmation
```

## vfctl suggestions

Show what the Dockerfile of an app now asks for, and accept or ignore it.

```text
vfctl suggestions APP [accept|ignore [SETTING...]]

Show what the Dockerfile of an app, or its .env.example, now asks for and that the app does not have.
To accept deploys the version that asks for it again. Without any setting, it is about all of them.

Settings:
  port[=PORT]               the one that the program listens on. The entrypoints follow it
  arg.NAME=VALUE            an argument of the build
  env.NAME[=VALUE]          a variable of the container, by default with the value of the repository
  env-file.NAME=FILE        the same, from a file: a command stays in the history of the terminal
  env-secret.NAME=SECRET    the same, with the value of a secret of its project
  volume.PATH[=NAME]        a volume that keeps what the program writes there

Examples:
  vfctl suggestions shop
  vfctl suggestions shop accept
  vfctl suggestions shop accept port env-file.API_KEY=key.txt
  vfctl suggestions shop ignore volume./cache

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for the end
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl test-channel

Send a test message through a channel of notifications.

```text
vfctl test-channel NAME

Examples:
  vfctl list channel
  vfctl test-channel team

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl top

Show what the node and its instances use now.

```text
vfctl top

Examples:
  vfctl top
  vfctl top --sort cpu

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --sort string     order of the instances: cpu or memory (default "memory")
```

## vfctl totp

Turn your own double authentication on or off.

```text
vfctl totp

Turn your own double authentication on or off. Once it is on, a login also asks for a code from an authenticator app,
such as Aegis, 2FAS or Google Authenticator.
```

## vfctl totp off

Turn your own double authentication off.

```text
vfctl totp off [ACCOUNT]

Turn your own double authentication off: the password is enough again. This login still needs a code, or a recovery code.
Without any, an administrator can invite you again: "vfctl invite ACCOUNT".

The passwords and the codes are asked in the terminal. Without a terminal, they are read from the input, one by line, in
the same order.

Examples:
  vfctl totp off dora

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl totp on

Turn your own double authentication on.

```text
vfctl totp on [ACCOUNT]

Turn your own double authentication on. Nothing changes until a code of the app confirms its new key.

The passwords and the codes are asked in the terminal. Without a terminal, they are read from the input, one by line, in
the same order.

Examples:
  vfctl totp on dora

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl undo-bridge

Undo the change of the network that waits for a confirmation.

```text
vfctl undo-bridge

Undo the change of the network that waits for a confirmation.

Adding or deleting a bridge is undone after 2 minutes, or when the node starts again, unless someone confirms that the node still answers. Do it from another machine: from the node itself, it proves nothing.

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl update

Go to a new version of an app of the catalog.

```text
vfctl update APP [KEY=VALUE]...

Go to a new version of an app of the catalog. What holds its data is saved first, and the backup
stays for 30 days. When it fails, nothing changes. "vfctl rollback" goes back.

Parameters:
  version=  another major version, for the apps that can change it
  to=       where to put the backup, when there are several destinations
  backup=   no, to go on without saving the data first

Examples:
  vfctl update data
  vfctl update cloud version=35 to=nas

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --no-wait         do not wait for the end
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl update-image

Replace the containers that do not run the latest version of an image.

```text
vfctl update-image IMAGE

Download the latest version of an image, then replace the containers that do not run it, one after another,
with the same settings and volumes. The files outside their volumes are lost. A container whose new version
does not start gets its old one back. "vfctl list image --check" tells which images have a newer version.

Examples:
  vfctl update-image postgres:18 --dry-run
  vfctl update-image nginx:1.29 --yes

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --dry-run         show what would be done, change nothing
      --no-wait         do not wait for the end of the operation
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
  -y, --yes             do not ask for confirmation
```

## vfctl verify

Read a backup to its end, to make sure that it is not damaged.

```text
vfctl verify BACKUP

Examples:
  vfctl verify 1f0c93ab

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl version

Print the version of VirtualFleet.

```text
vfctl version

Print the version of this command.

With --check, the server looks for a newer version of itself, and tells how to install it.
It reads the public list of apt.virtualfleet.fr and sends nothing about itself.

Examples:
  vfctl version
  vfctl version --check

Flags:
      --check           look for a newer version of the server
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```

## vfctl visits

Show who visited an entrypoint, and which pages they saw.

```text
vfctl visits ENTRYPOINT

Show who visited an entrypoint, and which pages they saw.

Nothing counts them until "vfctl set entrypoint NAME visits=on". The addresses are never kept: a fingerprint stands for each visitor.
"vfctl delete visits ENTRYPOINT" erases everything.

Examples:
  vfctl visits site-in
  vfctl visits site-in --period 12mo -o json
  vfctl visits site-in --visitor 5f1d6c2a9b3e4870

Flags:
      --config string    how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format    output format: text, json or yaml (default text)
      --period string    how far back to go: 7d, 30d, 90d, 12mo, all (default "30d")
      --socket string    Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
      --visitor string   show the way of this visitor through the site, by fingerprint
```

## vfctl whoami

Show who the server takes you for, and what you may do.

```text
vfctl whoami

Examples:
  vfctl whoami

Flags:
      --config string   how to reach a remote server (default ~/.config/virtualfleet/config.toml)
  -o, --output format   output format: text, json or yaml (default text)
      --socket string   Unix socket of the server (default /run/virtualfleet/virtualfleet.sock)
```
