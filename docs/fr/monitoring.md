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

## Les images plus récentes

Une image comme `postgres:18` est publiée de nouveau sous la même étiquette quand elle est corrigée. Les conteneurs qui existent gardent leur version : rien ne change sans vous.

Une fois par jour, VirtualFleet demande aux registres la dernière version des images que ses conteneurs utilisent. Une seule alerte, pour toutes les images, dit lesquelles sont en retard et quels conteneurs les utilisent. Elle mène à la page « Stockage et images », onglet « Images », où « Mettre à jour » télécharge la nouvelle version puis remplace les conteneurs, après confirmation :

```sh
vfctl list image --check                      # chercher sans attendre le lendemain
vfctl update-image postgres:18 --dry-run      # ce qui serait fait
vfctl update-image postgres:18
vfctl settings image-alert=off                # ni alerte, ni recherche quotidienne
```

- Les conteneurs sont remplacés l'un après l'autre, avec les mêmes réglages et volumes. Ce qui est écrit hors des volumes est perdu, et chacun s'arrête un moment. Si la nouvelle version ne démarre pas, l'ancienne revient et les suivants ne sont pas touchés.
- Faites d'abord une sauvegarde d'une base de données : revenir à l'ancienne image ne se fait pas d'un clic une fois la nouvelle démarrée.
- Seule une nouvelle publication de la même étiquette est annoncée : le passage de `nginx:1.29` à `nginx:1.30` ne l'est pas.
- Ne sont pas suivis : les images des VM, les conteneurs qui tournent dans une VM, les images construites sur le nœud, les images demandées par leur empreinte et les conteneurs réglés avec `pull=never`.
- Chaque recherche compte dans la limite d'un registre (Docker Hub en accorde [100 toutes les 6 heures sans compte](https://docs.docker.com/docker-hub/usage/pulls/)). Un registre qui refuse n'ouvre pas d'alerte : ce qui avait été trouvé reste.

## La sécurité

La page « Sécurité », dans « Suivi », dit à un administrateur ce que le serveur expose, et ce qu'il faut corriger, du plus grave au moins grave, avec le geste qui corrige ([ADR-0068](../adr/0068-poste-de-controle-de-la-securite.md)) :

```sh
vfctl security                                          # ce qu'il faut corriger, et les ports joignables d'ailleurs
vfctl security --all                                    # aussi ceux que seul le serveur peut joindre
vfctl accept-risk 0a1b2c3d reason="un client s'y connecte"
vfctl reopen-risk 0a1b2c3d                              # ne plus l'accepter
vfctl settings security-alert=off                       # pas d'alerte pour les points graves
```

- **Les ports** sont tous ceux qui répondent sur le serveur, même pour un programme installé hors de VirtualFleet. D'où chacun est joignable se déduit des vraies règles du pare-feu, y compris celles que Docker ajoute : un port publié par un conteneur passe souvent par-dessus UFW.
- **« Internet » est une déduction.** Une box ou le pare-feu de votre hébergeur peuvent bloquer avant le serveur, ou au contraire lui rediriger des ports. « En partie » veut dire que seules certaines adresses peuvent entrer, ou qu'une règle n'a pas pu être lue.
- **Accepter un point** demande une raison, gardée avec votre nom. Le point revient si sa situation change : un autre port, une portée plus large. Un jeton d'API ne peut pas en accepter : avec `vfctl`, seulement depuis le serveur lui-même.
- **Un point grave ouvre une alerte**, dans les 5 minutes. Seuls les administrateurs voient ce qu'elle vise.
- La page ne change rien au serveur : le pare-feu se règle dans [la sienne](network.md#le-pare-feu-du-serveur). Elle ne regarde pas les ports à l'intérieur des VM : seulement leur pare-feu.

Si le nom des programmes manque, le service qui les lit ne répond pas : `sudo systemctl status virtualfleet-security.socket`.

## Être prévenu

Un **canal** répète les alertes ailleurs : e-mail, Discord, Slack, Telegram, ntfy ou webhook ([ADR-0037](../adr/0037-notifications.md)). Un déploiement ou une sauvegarde qui échoue ouvre une alerte, donc prévient aussi.

```sh
vfctl add channel equipe type=discord url-file=webhook.txt language=fr
vfctl add channel mail type=email server=smtp.example.org:465 user=moi password-file=mdp.txt from=virtualfleet@example.org to=moi@example.org alerts=backup,deployment
vfctl add channel maison type=webhook url-file=url.txt secret-file=secret.txt ended=no
vfctl add channel telephone type=ntfy url-file=sujet.txt token-file=jeton.txt
vfctl add channel robot type=telegram token-file=jeton.txt chat=-1001234567890
vfctl add channel chantier type=slack url-file=slack.txt
vfctl list channel
vfctl test-channel equipe
```

- Un message d'essai part avant de garder un canal. S'il échoue, rien n'est gardé.
- Les adresses et les jetons sont des secrets : ils sont chiffrés et ne ressortent jamais.
- Les alertes d'un même quart de minute partent ensemble. Un envoi qui échoue est réessayé pendant 24 heures.
- Un nœud éteint ou sans réseau ne prévient de rien : il faut une surveillance extérieure, et le signal de vie ci-dessous.

**ntfy** : donnez l'adresse du sujet, comme `https://ntfy.sh/mon-sujet`, ou celle de votre propre serveur. Sur un serveur public, qui connaît le nom du sujet peut le lire : choisissez-le long et au hasard. Le jeton d'accès n'est demandé que si le sujet est protégé, et ne part jamais en clair sur le réseau.

**Telegram** : créez un robot en écrivant à `@BotFather`, qui donne son jeton. Écrivez ensuite un message au robot, ou ajoutez-le à un groupe, puis ouvrez `https://api.telegram.org/bot<jeton>/getUpdates` dans un navigateur : le numéro de la discussion est dans `chat.id` (celui d'un groupe commence par `-`). Pour un canal public, donnez `@son_nom` et faites du robot un administrateur.

**Slack** : sur `api.slack.com/apps`, créez une application, activez « Incoming Webhooks » et ajoutez un webhook au salon voulu. L'adresse commence par `https://hooks.slack.com/services/`.

## Signal de vie

VirtualFleet peut appeler à intervalle régulier l'adresse qu'une surveillance extérieure lui donne. Quand les appels s'arrêtent, parce que le serveur est éteint, planté ou sans réseau, c'est elle qui prévient. Le signal est éteint au départ. Chaque appel est un simple `GET` : rien sur le serveur n'est envoyé.

Il se règle dans « Réglages », « Notifications », ou en ligne de commande, l'adresse étant lue dans un fichier :

```sh
vfctl settings heartbeat-file=adresse.txt heartbeat-every=5m
vfctl settings                      # dit où va le signal, et s'il passe
vfctl settings heartbeat=off
```

- Un premier appel part avant de garder une adresse. S'il est refusé, rien n'est gardé.
- L'adresse est un secret : elle est chiffrée et ne ressort jamais.
- Un appel refusé se voit dans les réglages, jusqu'au premier qui repasse.

**Avec [Uptime Kuma](https://github.com/louislam/uptime-kuma)**, libre, à installer sur **une autre machine** (elle est au catalogue) : ajoutez une sonde de type « Push », copiez son adresse, et donnez-lui un intervalle un peu plus long que celui de VirtualFleet, comme 360 secondes pour un appel toutes les 5 minutes.

**Avec [Healthchecks.io](https://healthchecks.io)**, gratuit pour quelques vérifications et lui aussi libre : créez une vérification avec une période de 5 minutes et un délai de grâce de 5 minutes, puis copiez son adresse de « ping ».
