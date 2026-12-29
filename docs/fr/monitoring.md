# Surveiller

## La charge

```sh
sudo vfctl top                      # la charge du nœud et des instances
sudo vfctl history web --period 30d # ce que web a utilisé depuis un mois
sudo vfctl list alert               # ce qui demande un coup d'œil
sudo vfctl settings storage-alert=80 history=2y
```

La charge est relevée toutes les 15 secondes. L'historique d'un an est dans `/var/lib/virtualfleet/metrics.db`, qu'on peut effacer sans rien perdre d'autre ([ADR-0014](../adr/0014-mesures-de-charge.md)).

## Les connexions d'une base

PostgreSQL refuse les connexions au-delà d'une limite, 100 par défaut. VirtualFleet compte chaque minute celles de chaque PostgreSQL du catalogue, et ouvre une alerte à partir de 80 % :

```sh
sudo vfctl settings connections-alert=70            # un autre seuil, en pourcentage
sudo vfctl set app base var.POOL=true               # partager les connexions avec PgBouncer
sudo vfctl deploy base && sudo vfctl deploy vitrine # la base, puis chaque application qui l'utilise
```

L'alerte se ferme une fois redescendu dix points sous le seuil. Avant d'ajouter des réplicas, VirtualFleet prévient aussi s'ils risquent de remplir la base, d'après les connexions que chaque instance a en ce moment : dans la fenêtre du point d'entrée, et avec `vfctl scale … --dry-run`. Rien n'est refusé ([ADR-0052](../adr/0052-connexions-postgresql.md)).

## Être prévenu

Un **canal** répète les alertes ailleurs : Discord, e-mail ou webhook ([ADR-0037](../adr/0037-notifications.md)). Un déploiement ou une sauvegarde qui échoue ouvre une alerte, donc prévient aussi.

```sh
vfctl add channel equipe type=discord url-file=webhook.txt language=fr
vfctl add channel mail type=email server=smtp.example.org:465 user=moi password-file=mdp.txt from=virtualfleet@example.org to=moi@example.org alerts=backup,deployment
vfctl add channel maison type=webhook url-file=url.txt secret-file=secret.txt ended=no
vfctl list channel
vfctl test-channel equipe
```

- Un message d'essai part avant de garder un canal. S'il échoue, rien n'est gardé.
- L'adresse d'un webhook est un secret : elle est chiffrée et ne ressort jamais.
- Les alertes d'un même quart de minute partent ensemble. Un envoi qui échoue est réessayé pendant 24 heures.
- Un nœud éteint ou sans réseau ne prévient de rien : il faut une surveillance extérieure.
