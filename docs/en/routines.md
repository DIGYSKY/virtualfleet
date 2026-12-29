# Routines

A routine runs a script by itself: at fixed times, when something happens, or from a button ([ADR-0051](../adr/0051-routines.md)). In the web interface, the page "Routines" does the same as these commands.

```sh
sudo vfctl add routine tidy file=tidy.sh at=03:00 days=sun role=viewer
sudo vfctl add routine wake file=wake.sh on=alert-opened alerts=stopped only=web role=operator
sudo vfctl add routine cache file=empty-cache.sh in=web every=6h    # inside the container web
vfctl list routine                    # when each one runs next, and how it went
sudo vfctl run-routine tidy           # at once, and shows what it prints
vfctl routine-log tidy                # the last time; a number after the name for another one
sudo vfctl cancel-routine tidy
sudo vfctl set routine tidy paused=yes
```

Only an administrator writes a routine, and reads its script. An operator can run it and cancel it. Everyone reads its history and its logs: a script must not print what they should not know. The secrets that it asks for are hidden there. In an instance, whoever may open its console can see them while the script runs: keep a secret for a script that has a container for itself.

## Where the script runs

**Never on the node itself.** Two places are possible:

- **A container made for it**, then deleted. This is the default. `image=` chooses its image, `debian:stable-slim` by default. It has 512 MiB of memory, one processor and access to the network, but no folder of the node.
- **An instance**, with `in=web`. In a container, it runs with the account of the container, which must have the program of its first line: `sh`, `bash`, `python`, `perl`, `ruby` or `node`. In a VM, it runs as root; the VM must have been created with scripts.

A script stops after an hour. `timeout=` changes this, up to 24 hours.

## What the script may do with VirtualFleet

Nothing by default. With `role=`, the container of the script has the command `vfctl`, already connected:

| Role | What the script can do |
| --- | --- |
| none | Nothing: it has no `vfctl` |
| `viewer` | Read the instances, the apps, the alerts and the backups |
| `operator` | Also: start, stop, pause, back up, take a snapshot, deploy, go back to a previous version, hide an alert |

Whatever its role, a script **cannot create, delete, change a setting, read a secret, open a console or run another routine**. As an operator, it only deploys a commit that the app follows. A script that runs in an instance has no `vfctl` at all. The audit names the routine for everything that it asks for.

```sh
#!/bin/sh
# Starts the instance again when it stops by surprise
vfctl start "$VF_INSTANCE"
```

This script goes with `on=alert-opened alerts=stopped role=operator`. The image must hold `sh`.

## When it runs

- **At fixed times**, in the time of the node: `at=03:00`, `days=sat,sun`, or `every=15m` to repeat it from the time of `at=`. If VirtualFleet is off at that time, the routine catches up for 10 minutes. After that, the history says "missed".
- **When something happens**, with `on=`: `alert-opened`, `alert-ended`, `deployment-succeeded`, `deployment-failed`, `backup-succeeded`, `backup-failed`. `only=web,shop` keeps the events of these names, `alerts=stopped,health` keeps these kinds of alerts.
- **On demand**, even when it is paused.

A routine never runs twice at the same time. At a fixed time, the new one is skipped; after an event, it waits for its turn.

A script can cause the event that starts it. To keep such a loop slow, events start a routine 12 times in an hour at most. The next ones are skipped, and the history says so. The alert of a routine that fails starts no routine.

## What the script receives

It asks for values with comments at its beginning, as [the scripts of the VMs](instances.md#scripts-to-prepare-the-vms) do: `# vf-input DAYS=30: how many days to keep` or `# vf-secret TOKEN: opens the account`. Give them with `value.DAYS=7` and `value-file.TOKEN=token.txt`. Its environment also holds:

| Variable | What it holds |
| --- | --- |
| `VF_ROUTINE`, `VF_CAUSE` | The name of the routine, and `demand`, `schedule` or `event` |
| `VF_EVENT` | The event, such as `alert_opened` |
| `VF_INSTANCE`, `VF_APP`, `VF_ENTRYPOINT` | What the event is about |
| `VF_ALERT`, `VF_MESSAGE` | The kind of the alert, and its text in English |
| `VF_PROJECT`, `VF_VERSION`, `VF_COMMIT` | For a deployment |
| `VF_BACKUP` | The identifier of the backup |
| `VF_ERROR` | Why it failed |

A variable that has nothing to say is absent. Put quotes around them: an error can hold any character.

## When it fails

A script fails when it ends with a code other than 0, or when it takes too long. An alert opens, and ends the next time the routine succeeds. It goes through the [notification channels](monitoring.md) like the others.

The last 100 times are kept, with their logs. If VirtualFleet restarts, a script goes on in its own container or in a VM. In a container that VirtualFleet manages, it is stopped and counts as failed.
