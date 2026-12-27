# Backups and snapshots

## Back up and restore

A **destination** is a folder of the node, on another disk or on a NAS that the system mounts ([ADR-0035](../adr/0035-sauvegardes.md)). A backup holds the disks of a VM, or the volumes of a container, with the settings of the instance.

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
