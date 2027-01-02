# Watch

## The load

```sh
sudo vfctl top                      # the load of the node and of the instances
sudo vfctl history web --period 30d # what web used for a month
sudo vfctl list alert               # what needs a look
sudo vfctl settings storage-alert=80 history=2y
```

The load is read every 15 seconds. The history of a year is in `/var/lib/virtualfleet/metrics.db`, which can be erased without losing anything else ([ADR-0014](../adr/0014-mesures-de-charge.md)).

## The connections of a database

PostgreSQL refuses connections beyond a limit, 100 by default. VirtualFleet counts those of each PostgreSQL of the catalog every minute, and opens an alert from 80%:

```sh
sudo vfctl settings connections-alert=70            # another threshold, as a percentage
sudo vfctl set app base var.POOL=true               # share the connections with PgBouncer
sudo vfctl deploy base && sudo vfctl deploy front   # the database, then each app that uses it
```

The alert ends ten points under the threshold. Before you add replicas, VirtualFleet also warns if they may fill the database, from the connections that each instance has now: in the window of the entrypoint, and with `vfctl scale … --dry-run`. Nothing is refused ([ADR-0052](../adr/0052-connexions-postgresql.md)).

## Newer images

An image such as `postgres:18` is published again under the same tag when it is fixed. The containers that exist keep their version: nothing changes without you.

Once a day, VirtualFleet asks the registries for the latest version of the images that its containers use. A single alert, for all the images, says which ones are behind and which containers use them. It leads to the page "Storage and images", tab "Images", where "Update" downloads the new version, then replaces the containers, once you confirm:

```sh
vfctl list image --check                      # look without waiting for the next day
vfctl update-image postgres:18 --dry-run      # what would be done
vfctl update-image postgres:18
vfctl settings image-alert=off                # neither alert nor daily search
```

- The containers are replaced one after another, with the same settings and volumes. What is written outside the volumes is lost, and each one stops for a moment. If the new version does not start, the old one comes back and the next ones are left alone.
- Back up a database first: once the new image has started, going back to the old one is not one click away.
- Only a new publication of the same tag is announced: moving from `nginx:1.29` to `nginx:1.30` is not.
- Not followed: the images of VMs, the containers that run inside a VM, the images built on the node, the images asked for by their digest, and the containers set to `pull=never`.
- Each search counts in the limit of a registry (Docker Hub allows [100 every 6 hours without an account](https://docs.docker.com/docker-hub/usage/pulls/)). A registry that refuses opens no alert: what had been found stands.

## Security

The page "Security", in "Monitoring", tells an administrator what the server is exposed to, and what to correct, from the worst, with what corrects it ([ADR-0068](../adr/0068-poste-de-controle-de-la-securite.md)):

```sh
vfctl security                                          # what to correct, and the ports that others reach
vfctl security --all                                    # also those that only the server reaches
vfctl accept-risk 0a1b2c3d reason="a client connects to it"
vfctl reopen-risk 0a1b2c3d                              # no longer accept it
vfctl settings security-alert=off                       # no alert for the serious points
```

- **The ports** are all those that answer on the server, even for a program installed outside VirtualFleet. From where each one can be reached is worked out from the real rules of the firewall, those that Docker adds included: a port published by a container often goes past UFW.
- **"The Internet" is a deduction.** A home router or the firewall of your provider may refuse before the server, or on the contrary send it ports. "In part" means that only some addresses may come in, or that a rule could not be read.
- **Accepting a point** asks for a reason, kept with your name. The point comes back if its situation changes: another port, a wider reach. An API token cannot accept one: with `vfctl`, only from the server itself.
- **A serious point opens an alert**, within 5 minutes. Only administrators see what it is about.
- The page changes nothing on the server: the firewall is set in [its own](network.md#the-firewall-of-the-server). It does not look at the ports inside the virtual machines: only at their firewall.

If the names of the programs are missing, the service that reads them does not answer: `sudo systemctl status virtualfleet-security.socket`.

## Be told

A **channel** repeats the alerts elsewhere: e-mail, Discord, Slack, Telegram, ntfy or a webhook ([ADR-0037](../adr/0037-notifications.md)). A deployment or a backup that fails opens an alert, so it tells you as well.

```sh
vfctl add channel team type=discord url-file=webhook.txt language=en
vfctl add channel mail type=email server=smtp.example.org:465 user=me password-file=password.txt from=virtualfleet@example.org to=me@example.org alerts=backup,deployment
vfctl add channel home type=webhook url-file=url.txt secret-file=secret.txt ended=no
vfctl add channel phone type=ntfy url-file=topic.txt token-file=token.txt
vfctl add channel bot type=telegram token-file=token.txt chat=-1001234567890
vfctl add channel work type=slack url-file=slack.txt
vfctl list channel
vfctl test-channel team
```

- A test message leaves before a channel is kept. If it fails, nothing is kept.
- Addresses and tokens are secrets: they are encrypted and never come out again.
- The alerts of the same quarter of a minute leave together. A message that fails is tried again for 24 hours.
- A node that is off or without a network tells nobody: that takes something outside to watch it, and the sign of life below.

**ntfy**: give the address of the topic, such as `https://ntfy.sh/my-topic`, or that of your own server. On a public server, who knows the name of the topic can read it: choose a long and random one. The access token is only asked if the topic is protected, and never goes in clear over the network.

**Telegram**: create a bot by writing to `@BotFather`, which gives its token. Then send a message to the bot, or add it to a group, and open `https://api.telegram.org/bot<token>/getUpdates` in a browser: the number of the discussion is in `chat.id` (that of a group begins with `-`). For a public channel, give `@its_name` and make the bot an administrator.

**Slack**: on `api.slack.com/apps`, create an app, turn "Incoming Webhooks" on and add a webhook to the channel you want. The address begins with `https://hooks.slack.com/services/`.

## Sign of life

VirtualFleet can call, at regular times, the address that a monitor outside the node gives it. When the calls stop, because the server is off, frozen or without a network, the monitor tells you. The signal is off at first. Each call is a plain `GET`: nothing about the server is sent.

Set it in "Settings", "Notifications", or on the command line, the address being read from a file:

```sh
vfctl settings heartbeat-file=address.txt heartbeat-every=5m
vfctl settings                      # says where the signal goes, and whether it goes
vfctl settings heartbeat=off
```

- A first call leaves before an address is kept. If it is refused, nothing is kept.
- The address is a secret: it is encrypted and never comes out again.
- A refused call shows in the settings, until one goes through again.

**With [Uptime Kuma](https://github.com/louislam/uptime-kuma)**, free software, to install on **another machine** (it is in the catalog): add a monitor of type "Push", copy its address, and give it an interval a little longer than that of VirtualFleet, such as 360 seconds for a call every 5 minutes.

**With [Healthchecks.io](https://healthchecks.io)**, free for a few checks and free software too: create a check with a period of 5 minutes and a grace time of 5 minutes, then copy its ping address.
