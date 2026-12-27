# Watch

## The load

```sh
sudo vfctl top                      # the load of the node and of the instances
sudo vfctl history web --period 30d # what web used for a month
sudo vfctl list alert               # what needs a look
sudo vfctl settings storage-alert=80 history=2y
```

The load is read every 15 seconds. The history of a year is in `/var/lib/virtualfleet/metrics.db`, which can be erased without losing anything else ([ADR-0014](../adr/0014-mesures-de-charge.md)).

## Be told

A **channel** repeats the alerts elsewhere: Discord, e-mail or webhook ([ADR-0037](../adr/0037-notifications.md)). A deployment or a backup that fails opens an alert, so it tells you as well.

```sh
vfctl add channel team type=discord url-file=webhook.txt language=en
vfctl add channel mail type=email server=smtp.example.org:465 user=me password-file=password.txt from=virtualfleet@example.org to=me@example.org alerts=backup,deployment
vfctl add channel home type=webhook url-file=url.txt secret-file=secret.txt ended=no
vfctl list channel
vfctl test-channel team
```

- A test message leaves before a channel is kept. If it fails, nothing is kept.
- The address of a webhook is a secret: it is encrypted and never comes out again.
- The alerts of the same quarter of a minute leave together. A message that fails is tried again for 24 hours.
- A node that is off or without a network tells nobody: that takes something outside to watch it.
