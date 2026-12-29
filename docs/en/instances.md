# Instances

An **instance** is a Docker container (`ctr`) or a virtual machine (`vm`). Everything that the web interface does can be done on the command line, and the other way round.

## Create, change, delete

```sh
sudo vfctl list                     # everything that runs, managed by VirtualFleet or not
sudo vfctl add ctr api image=nginx:1.29 port=8080:80 mem=256M
sudo vfctl add vm web image=debian-13 vcpu=2 mem=4G disk=20G ssh-key=~/.ssh/id_ed25519.pub
sudo vfctl status web               # gives the address: ssh debian@…
sudo vfctl set api image=nginx:1.29 mem=512M  # asks before an interruption
sudo vfctl set web vcpu=4 disk=40G disk+=data:100G
sudo vfctl stop web && sudo vfctl clone web web-test group=lab
sudo vfctl stop web --timeout 0     # forces it to stop: data may be lost
sudo vfctl drift api restore        # shows what was changed without VirtualFleet, then undoes it
sudo vfctl delete api               # asks for confirmation
```

Images of VMs: `debian-13`, `debian-12` and `ubuntu-24.04`, downloaded from the distribution and checked with their checksum. Their disks go to a libvirt pool named after the machine (`/var/lib/libvirt/images/virtualfleet`), created with the first VM. Without `user=`, the account is the one of the image (`debian` or `ubuntu`).

`vfctl set` takes the same parameters as `vfctl add`, without a value to go back to the default (`mem=`). On a list, `port+=8443:443` adds and `port-=8443:443` removes. A container is replaced by another one with the same volumes, and the old one comes back if the new one does not start; what is written outside the volumes is lost. A VM keeps its settings until its next start, except its SSH keys and its password: its guest agent changes them at once, if it is running. Nothing stops without your agreement ([ADR-0020](../adr/0020-modifier-et-copier.md)). With the images of Debian, keep `nic=virtio` and `bus=virtio`: their kernel does not know the other cards.

Every action accepts `--dry-run`, which shows what would be done. `vfctl add --help` lists the parameters, and [the reference](../cli.md) every command.

## Open a console

```sh
sudo vfctl console web              # the serial console of a VM, a terminal in a container
sudo vfctl logs api -f              # the logs
```

Leave `vfctl console` with Ctrl + ]. In the web interface, the tab "Console" also shows the screen of the VMs. A console only opens on an instance created by VirtualFleet, and closes after 30 minutes without typing (`vfctl settings console-idle=2h`). The console of a VM asks for a password, to give at its creation, or later, with `password-file=` or from the tab "Console" ([ADR-0015](../adr/0015-console.md)).

## Groups

```sh
sudo vfctl add group lab desc="Tests" max-vcpu=8 max-mem=16G isolated=on
sudo vfctl add ctr lab-db image=postgres:18 vcpu=1 mem=1G group=lab
sudo vfctl add ctr lab-web image=nginx:1.29 vcpu=1 mem=256M group=lab after=lab-db
sudo vfctl start group lab                         # lab-db first, then lab-web when it is ready
sudo vfctl stop group lab && sudo vfctl clone group lab test   # test-db and test-web
sudo vfctl add entrypoint db-in proto=tcp listen=:5432 target=lab-db:5432 from=test
sudo vfctl set web after=nas delay=30s             # when the node starts, for a VM
```

Create a group before you use it; `default` always exists. Its quotas count what its instances ask for, even stopped, and each container must then have a limit. `ctr-network=`, `vm-network=` and `pool=` only apply to the next instances. An isolated group has a network of its own, that no other reaches; `internet=off` also takes the Internet away from it, and the published ports. An entrypoint with `from=` only lets in the instances of the isolated groups that it names ([ADR-0039](../adr/0039-groupes.md)).

A VM that has `after=` or `delay=` is started with the node by VirtualFleet, instead of libvirt: so it waits for VirtualFleet to run. For containers, the order applies when you start their group.

## Shared secrets

```sh
sudo vfctl add secret lab/db-password generate=32 desc="Database of the lab"   # or file=password.txt
sudo vfctl add ctr lab-pg image=postgres:18 vcpu=1 mem=1G group=lab env-secret.POSTGRES_PASSWORD=db-password
sudo vfctl set app front shared-secret.npm=npm-token                     # for the build, or a Compose file
sudo vfctl status secret lab/db-password           # who uses it, and who still has the old value
sudo vfctl set secret lab/db-password generate=32  # stops nothing
sudo vfctl relaunch lab/db-password                # gives the new value, after a confirmation
sudo vfctl reveal lab/db-password                  # shows it, and leaves a trace in the audit
```

A secret belongs to a group or to a project, and serves all its instances and apps. It is encrypted, and only an administrator can read it again. A program gets its secrets when it starts: after a change, VirtualFleet offers to start again what still has the old value. For a database, first change the password in the database itself. In the web interface: "Settings", "Secrets", and the page of each project ([ADR-0042](../adr/0042-secrets-partages.md)).

A variable can be read in `docker inspect`, and often in the logs of a program that crashes. A secret can be given **in a file** instead:

```sh
sudo vfctl set lab-pg env-secret.POSTGRES_PASSWORD-= file-secret.db-password=db-password \
  env.POSTGRES_PASSWORD_FILE=/run/secrets/db-password
sudo vfctl set lab-web file-secret./etc/site/key.pem=tls-key             # somewhere else
sudo vfctl set lab-web file-secret./etc/site/key.pem-=                   # take it away
```

Without a directory, the file goes to `/run/secrets`. It is read-only, and every program of the container can read it, whatever its user. The program must be able to read a file: many images do so with a variable that ends with `_FILE`. This also works for apps. In a Compose file, write the `secrets:` part with `environment:` instead, and give the variable with `shared-secret.`. The administrator of the node can still read these files ([ADR-0050](../adr/0050-secrets-en-fichier.md)).

## Adopt what already runs

```sh
sudo vfctl add group home                         # if the group does not exist yet
sudo vfctl adopt vpn media group=home             # shows the plan, without changing anything
sudo vfctl adopt vpn media group=home --apply
sudo vfctl adopt home_db_1:db --apply             # under another name
sudo vfctl adopt                                  # the last adoptions
sudo vfctl adopt --undo ID                         # put everything back, after a failure
```

A VM is marked without stopping, unless its name changes. A container is created again, identical, with the same volumes; the old one stays, stopped, until all the copies work. Containers that share a network are adopted together. If the one that lends it (a VPN, for example) later restarts by itself, VirtualFleet restarts the others, which would otherwise lose their access; a container stopped on purpose stays stopped. After the adoption of a Compose project, do not run `docker compose up` anymore: it would create the containers a second time ([ADR-0022](../adr/0022-adopter-une-instance.md)).

## Scripts to prepare the VMs

```sh
sudo vfctl add script docker file=install-docker.sh about='Installs Docker'
sudo vfctl list script                            # and what each one asks for
sudo vfctl add vm web image=debian-13 script=docker script=site value.DOMAIN=example.org value-file.TOKEN=token.txt
sudo vfctl script-log web                         # what each script writes, until its end
sudo vfctl retry-scripts web                      # start again from the one that failed
```

The VM runs the scripts only once, as root, at its first start and in the given order; the first failure stops the rest. A script asks for values with comments at its beginning, such as `# vf-input PORT=8080: the port to listen on` or `# vf-secret TOKEN: opens the account`, and reads them in its environment. In the web interface, write them in "Settings", "Scripts", with three models, and tick them when you create a VM ([ADR-0032](../adr/0032-scripts-des-nouvelles-vm.md)).

## Instances in an instance

```sh
sudo vfctl add vm home image=debian-13 mem=4G inside=ctr,vm     # Docker and libvirt, installed at the first start
sudo vfctl add ctr home/mqtt image=eclipse-mosquitto:2
sudo vfctl set old inside=ctr --restart                         # a VM that exists
vfctl setup-script old | ssh admin@old sudo sh                  # then, only once
sudo vfctl add ctr ci inside=ctr                                # Docker in Docker
sudo vfctl delete home/mqtt --forget                            # if the Docker of the VM is gone for good
```

VirtualFleet reaches the engines of a VM through a vsock, without a network or an open port, and without a program of its own in the VM. Only one level is possible. A container with Docker inside has every right on the node: prefer a VM ([ADR-0023](../adr/0023-instances-imbriquees.md)).
