# Backups and snapshots

## Back up and restore

A **destination** is a folder of the node, on another disk or on a NAS that the system mounts ([ADR-0035](../adr/0035-sauvegardes.md)), or [an S3 storage](#keep-a-copy-elsewhere-with-s3), away from home for example. A backup holds the disks of a VM, or the volumes of a container, with the settings of the instance.

```sh
vfctl add destination nas path=/mnt/nas/virtualfleet
vfctl backup-key virtualfleet-backup.key          # to keep away from the node
vfctl add schedule night for=all state=yes at=02:00 keep=14
vfctl backup web                            # at once
vfctl list backup
vfctl restore 1f0c93ab as=web-yesterday     # aside, in a new instance
vfctl restore 1f0c93ab                      # in place of the current data
```

- The account `virtualfleet` must be able to write to the folder. On a NAS over NFS, give it this right: `sudo chown virtualfleet: /mnt/nas/virtualfleet`, or set it on the NAS.
- **Everything is encrypted** with `/var/lib/virtualfleet/backup.key`. Without this key, the backups are lost with the node.
- A VM stays on during its backup. A container is paused; `mode=stop` stops it cleanly, `mode=live` does not touch it.
- The folders of the node mounted in a container are **not** backed up. The backup names them.
- A restoration in place first reads the whole backup, then saves what the instance holds, for 7 days.
- A restoration does not bring back the old value of a shared secret: the instance takes the one of today, and VirtualFleet warns if it changed since the backup.
- A backup that fails gives an alert. `vfctl verify` reads a whole backup again.

**The state of VirtualFleet** (accounts, settings, keys) is saved by a schedule (`state=yes`) or with one command, and put back while the server is stopped:

```sh
sudo vfctl backup-state virtualfleet.state
sudo systemctl stop virtualfleet
sudo vfctl restore-state virtualfleet.state --key virtualfleet-backup.key
sudo systemctl start virtualfleet
```

After a new installation: put back the state, start the server, then restore the instances. If the state is lost too, copy the key that you kept to `/var/lib/virtualfleet/backup.key` before the first start, then `vfctl add destination` and `vfctl scan nas` find the backups again.

`/var/lib/virtualfleet` holds the whole state. The secrets of `virtualfleet.db` (keys of the certificates, two-factor authentication, parameters of the instances) are encrypted with `/var/lib/virtualfleet/secret.key`: **keep a copy of this file, away from the copy of the database**. Without it, the server refuses to start on this database.

## Export a database before each backup

A copy of the files of a database only suits the same major version of the same database. An export also loads in a newer version ([ADR-0065](../adr/0065-export-des-bases-avant-une-sauvegarde.md), in French). VirtualFleet can make one just before each backup, on top of the copy of the volumes.

```sh
vfctl set db export=postgresql                       # or mariadb, which is for MySQL too
vfctl set tool export="sqlite3 /data/app.db .dump"    # or a command, run in the container
vfctl backup db
vfctl restore 1f0c93ab export=yes                    # only the database, in the same instance
vfctl restore 1f0c93ab export=yes into=db-18         # in another one, even a newer one
vfctl fetch-export 1f0c93ab db.dump                  # the file, to use it elsewhere
```

- **A database installed from the catalog** is exported without asking. For those that existed before version 1.3, the interface offers it in one click, in "Backups". Nothing restarts.
- `postgresql` and `mariadb` export **the database that the variables of the official image name**, such as `POSTGRES_DB` or `MARIADB_DATABASE`. The other databases of the same server are only in the copy of the volumes. `export=none` makes no export, and stops the offer.
- **A command** is run by the shell of the container, and what it writes to its standard output is kept. It shows in the settings: put no password in it, take it from a variable of the container. VirtualFleet does not know how to load its export: download it.
- The export is made while the container runs, before the pause. A stopped container has none.
- **An export that fails** does not make the backup fail. The backup tells why, and an alert opens. `exporttime=600` gives the export up after 10 minutes, instead of one hour.
- **Loading an export** replaces the database of an instance that runs. What it holds is saved first, for 7 days. What uses it loses its connection for a moment, and what is written meanwhile is lost: stop the app first if that matters. If the load fails, the former database comes back.
- `pg_restore` reads a file of PostgreSQL, and the `mariadb` or `mysql` client a file of MariaDB. It is no longer encrypted.
- The [users of the database](apps.md#the-users-of-a-database) are kept with the export, with their profile and their roles: those that are missing are made again. The rights given by hand do not come back: give them again.

VMs have no export.

### Move to another major version

1. Check that the last backup has an export: `vfctl list backup` shows `export`.
2. Create an instance with the new version, and the same database name, account and password.
3. Stop the app, make a last backup, then load its export: `vfctl restore 1f0c93ab export=yes into=db-18`.
4. Point the app to the new database, then start it again.

## Get a single file back

A backup keeps the list of the files of each container ([ADR-0066](../adr/0066-recuperer-un-seul-fichier.md), in French). A file deleted by mistake therefore comes back without restoring all the rest. In the interface, open "Backups", then "Browse the files" in the menu of the backup.

```sh
vfctl files 1f0c93ab /data                           # what a directory has
vfctl fetch-file 1f0c93ab /data/notes.txt notes.txt  # a copy on your machine
vfctl fetch-file 1f0c93ab /data/photos photos.tar    # a directory gives a tar archive
vfctl restore 1f0c93ab file=/data/notes.txt          # the file, back in its place
```

- The paths are those that the container sees. Only its volumes are saved: the directories of the node and the files of the image are not there.
- **Putting back** replaces the file of the same name, with the owner and the rights that it had. For a directory, what was made since stays. What the instance holds is saved first, for 7 days: it is paused during this copy, but does not stop.
- A program that has the file open may not see the change: restart it if needed. **Do not use this for the files of a database**: restore the whole backup, or its export.
- **A backup made before version 1.3** has no such list. VirtualFleet must first read it to its end, and only does so when you ask: `vfctl files 1f0c93ab --read`. With an S3 storage, your provider may charge for this. The list is then kept for an hour.
- A directory of more than 2,000 items is not shown in full, but its download is complete.
- Downloading a file at the end of a large volume takes time: all that comes before must be read.

Only the administrators can browse the files of a backup. The audit log keeps the downloads, and what was put back. For a VM, restore the backup under another name, then take the file from the copy.

## Try a restore every month

A backup whose files are intact does not prove that the instance starts with them. A schedule can try it by itself ([ADR-0067](../adr/0067-essayer-une-restauration.md), in French). In the interface, tick "Try a restore once a month" in the schedule.

```sh
vfctl add schedule night for=all state=yes at=02:00 keep=14 trial=yes
vfctl list backup                           # the outcome is in the QUALITY column
```

After a backup, VirtualFleet restores a copy of the instance, watches it for 30 seconds or a little more, then deletes it. Each instance has its turn about once a month, one at a time.

- **The copy is isolated**: no network, no port, no directory and no device of the node. It cannot write in your data, or send messages in the place of the original.
- **If the restore fails, or if the copy stops with an error**, an alert opens. The trial starts again after the next backup, and the alert ends once it succeeds.
- **A health check that fails** is only noted beside the backup: without any network, an app does not find its database.
- **A program that stops as soon as it has no network** gives a false alert. Put this instance in another schedule, without trials.
- Without enough room or memory, there is no trial and the reason is shown. 1 GiB of disk and 512 MiB of memory must be left, on top of what the copy takes.
- A container that is privileged, or that has access to Docker, is not tried.
- For a VM, install the guest agent. Without it, VirtualFleet only sees that it is on.
- With an S3 storage, each trial downloads the whole backup, which your provider may charge for.

Not to wait for the night, run the schedule at once, with "Run now".

## Keep a copy elsewhere, with S3

A disk or a NAS in the same place as the node protects neither from a theft nor from a fire. A destination can therefore be an **S3 bucket** ([ADR-0061](../adr/0061-sauvegardes-vers-s3.md)), at a hosting company or on another machine of yours. Any compatible storage will do.

```sh
printf '%s\n' "$ACCESS_KEY" "$SECRET_KEY" > s3.keys     # one key per line
vfctl add destination away endpoint=https://s3.example.org bucket=backups keys-file=s3.keys
rm s3.keys
vfctl add schedule night for=all state=yes to=nas,away at=02:00 keep=14
```

- **When you add it**, VirtualFleet writes a file to the bucket, reads it back and deletes it. It says what is refused. The key must be able to list, read, write and delete.
- **Nothing leaves in clear**: the files are encrypted on the node with `backup.key`, as for a folder. The hosting company only sees their size, their date and identifiers.
- **The secret key** is encrypted in the database of the node. Neither the interface, nor the API, nor `vfctl` shows it afterwards.
- **`to=nas,away`** sends each backup to both destinations. The instance is read only once, then the copy leaves. If a destination does not answer, the other one still gets its own. VirtualFleet tries again for an hour, then an alert names the missing one.
- **`limit=20`** limits the upload to 20 Mbit/s, so that it does not take the whole connection. There is no limit by default.
- **`prefix=node1`** puts everything in a directory of the bucket: several nodes can then share it.
- To change the keys, the address or the limit, run `vfctl add destination away` again, or use "Change" in the interface. Without `keys-file=`, the keys stay. The new address must lead to the same backups.

A container does not wait for the connection: its volumes are first copied, encrypted, to `/var/lib/virtualfleet/transfers`, then sent once the container runs again. **The node therefore needs the room of this copy** during the upload. With `mode=live`, nothing stops and the upload is direct.

A big file leaves in pieces of 64 MiB, and a disk or a volume cannot exceed 671 GB once compressed. An upload that is cut goes on. If it fails, its pieces are deleted. If the storage does not even answer for that, a later backup takes care of it, once they are more than three days old.

### Example: Garage on another machine

[Garage](https://garagehq.deuxfleurs.fr) is in the catalog of VirtualFleet. Install it on **another** node, at a friend's for example: on the same one, it would burn with it.

1. On the other node, install the Garage app from the catalog, then create an entrypoint for it with a certificate, such as `https://s3.example.org`.
2. Find in the app the name of the bucket, the access key and the secret key.
3. On the node to protect, add the destination with these values. The storage is asked for its region: `region=` is not needed.

An address in `http://` works too, with a warning. The backups stay encrypted, but someone on the way could damage or delete them. Keep it for a private network or a VPN.

### After the loss of the node

It takes three things, to keep away from the node: **the keys of the storage, its address, and `virtualfleet-backup.key`**. Install VirtualFleet, then:

```sh
sudo vfctl fetch-state virtualfleet.state endpoint=https://s3.example.org bucket=backups \
  keys-file=s3.keys --key virtualfleet-backup.key
sudo systemctl stop virtualfleet
sudo vfctl restore-state virtualfleet.state --key virtualfleet-backup.key
sudo systemctl start virtualfleet
vfctl scan away
vfctl list backup
```

`fetch-state` takes the last state that a schedule saved (`state=yes`). The destination and its keys come back with it. Then restore each instance.

Before a restoration in place from S3, what the instance holds is rather kept in a folder of the node, when there is such a destination. Otherwise it goes to S3 too, and the instance waits for the end of the upload.

## Go back in time with a snapshot

A snapshot keeps the disks of a VM as they are, without a copy, while it keeps running. It takes libvirt 10 or later.

```sh
vfctl snapshot web name=before-update   # a few seconds, the VM stays on
vfctl list snapshot                     # *: the one from which the VM starts again
vfctl revert web/before-update          # the VM stops, then gets its disks and its settings back
vfctl delete snapshot web/before-update # what the VM holds does not change
```

Going back first keeps the present state in another snapshot, deleted after 7 days. The memory of the VM is not kept. A snapshot is on the same disk as the VM: only a backup protects from the loss of this disk.

As long as a VM has snapshots, VirtualFleet refuses to take a disk away from it and to restore it in place from a backup. Restoring it aside remains possible.

### Delete any snapshot on Debian 13

On Debian 13, libvirt 11.3 has a defect: AppArmor prevents the deletion of a snapshot made before the last start of the VM. VirtualFleet then refuses it, and the snapshot remains usable. libvirt 12.1 or later fixes this defect ([ADR-0036](../adr/0036-instantanes-des-vm.md)). The backports of Debian, `trixie-backports`, have a recent enough version:

```sh
sudo tee /etc/apt/sources.list.d/trixie-backports.sources <<'END'
Types: deb
URIs: https://deb.debian.org/debian
Suites: trixie-backports
Components: main
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
END
sudo apt update
sudo apt install -t trixie-backports libvirt-daemon-system
```

Only libvirt changes, not QEMU nor the rest of the system. Then restart each VM that was running: its former AppArmor rules hold until then. `sudo vfctl doctor` tells whether the version of libvirt is enough.
