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
