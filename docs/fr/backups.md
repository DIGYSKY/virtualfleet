# Sauvegardes et instantanés

## Sauvegarder et restaurer

Une **destination** est un dossier du nœud, sur un autre disque ou sur un NAS que le système monte ([ADR-0035](../adr/0035-sauvegardes.md)), ou [un stockage S3](#garder-une-copie-ailleurs-avec-s3), hors de chez vous par exemple. Une sauvegarde contient les disques d'une VM, ou les volumes d'un conteneur, avec les réglages de l'instance.

```sh
vfctl add destination nas path=/mnt/nas/virtualfleet
vfctl backup-key virtualfleet-backup.key          # à garder ailleurs que sur le nœud
vfctl add schedule nuit for=all state=yes at=02:00 keep=14
vfctl backup web                            # tout de suite
vfctl list backup
vfctl restore 1f0c93ab as=web-hier          # à côté, dans une nouvelle instance
vfctl restore 1f0c93ab                      # à la place des données actuelles
```

- Le compte `virtualfleet` doit pouvoir écrire dans le dossier. Sur un NAS en NFS, donnez-lui ce droit : `sudo chown virtualfleet: /mnt/nas/virtualfleet`, ou réglez-le sur le NAS.
- **Tout est chiffré** avec `/var/lib/virtualfleet/backup.key`. Sans cette clé, les sauvegardes sont perdues avec le nœud.
- Une VM reste allumée pendant sa sauvegarde. Un conteneur est mis en pause ; `mode=stop` l'arrête proprement, `mode=live` ne le touche pas.
- Les dossiers du nœud montés dans un conteneur ne sont **pas** sauvegardés. La sauvegarde les cite.
- Une restauration sur place relit d'abord toute la sauvegarde, puis sauvegarde ce que l'instance contient, pour 7 jours.
- Une restauration ne ramène pas l'ancienne valeur d'un secret partagé : l'instance prend celle d'aujourd'hui, et VirtualFleet prévient si elle a changé depuis la sauvegarde.
- Une sauvegarde qui échoue donne une alerte. `vfctl verify` relit une sauvegarde en entier.

**L'état de VirtualFleet** (comptes, réglages, clés) se sauvegarde avec un plan (`state=yes`) ou en une commande, et se remet serveur arrêté :

```sh
sudo vfctl backup-state virtualfleet.state
sudo systemctl stop virtualfleet
sudo vfctl restore-state virtualfleet.state --key virtualfleet-backup.key
sudo systemctl start virtualfleet
```

Après une réinstallation : remettez l'état, démarrez le serveur, puis restaurez les instances. Si l'état est perdu aussi, copiez la clé gardée dans `/var/lib/virtualfleet/backup.key` avant le premier démarrage, puis `vfctl add destination` et `vfctl scan nas` retrouvent les sauvegardes.

`/var/lib/virtualfleet` contient tout l'état. Les secrets de `virtualfleet.db` (clés des certificats, double authentification, paramètres des instances) sont chiffrés avec `/var/lib/virtualfleet/secret.key` : **gardez une copie de ce fichier, ailleurs que la copie de la base**. Sans lui, le serveur refuse de démarrer sur cette base.

## Garder une copie ailleurs, avec S3

Un disque ou un NAS au même endroit que le nœud ne protège ni d'un vol, ni d'un incendie. Une destination peut donc être un **bucket S3** ([ADR-0061](../adr/0061-sauvegardes-vers-s3.md)), chez un hébergeur ou sur une autre machine à vous. Tout stockage compatible convient.

```sh
printf '%s\n' "$CLE_D_ACCES" "$CLE_SECRETE" > s3.keys     # une clé par ligne
vfctl add destination ailleurs endpoint=https://s3.example.org bucket=sauvegardes keys-file=s3.keys
rm s3.keys
vfctl add schedule nuit for=all state=yes to=nas,ailleurs at=02:00 keep=14
```

- **À l'ajout**, VirtualFleet écrit un fichier dans le bucket, le relit et l'efface. Il dit ce qui est refusé. La clé doit pouvoir lister, lire, écrire et supprimer.
- **Rien ne part en clair** : les fichiers sont chiffrés sur le nœud avec `backup.key`, comme pour un dossier. L'hébergeur ne voit que leur taille, leur date et des identifiants.
- **La clé secrète** est chiffrée dans la base du nœud. Ni l'interface, ni l'API, ni `vfctl` ne la montrent ensuite.
- **`to=nas,ailleurs`** envoie chaque sauvegarde aux deux destinations. L'instance n'est lue qu'une fois, puis la copie part. Si une destination ne répond pas, l'autre reçoit quand même la sienne. VirtualFleet réessaie pendant une heure, puis une alerte nomme celle qui manque.
- **`limit=20`** limite l'envoi à 20 Mbit/s, pour ne pas prendre toute la connexion. Il n'y a pas de limite par défaut.
- **`prefix=noeud1`** range tout dans un dossier du bucket : plusieurs nœuds peuvent alors le partager.
- Pour changer les clés, l'adresse ou la limite, lancez de nouveau `vfctl add destination ailleurs`, ou « Modifier » dans l'interface. Sans `keys-file=`, les clés restent. La nouvelle adresse doit mener aux mêmes sauvegardes.

Un conteneur n'attend pas la connexion : ses volumes sont d'abord copiés, chiffrés, dans `/var/lib/virtualfleet/transfers`, puis envoyés une fois le conteneur reparti. **Il faut donc sur le nœud la place de cette copie**, le temps de l'envoi. Avec `mode=live`, rien ne s'arrête et l'envoi est direct.

Un gros fichier part en morceaux de 64 Mio, et un disque ou un volume ne peut pas dépasser 671 Go une fois compressé. Un envoi coupé reprend. S'il échoue, ses morceaux sont effacés. Si le stockage ne répond même plus pour cela, une sauvegarde suivante s'en charge, une fois qu'ils ont plus de trois jours.

### Exemple : Garage sur une autre machine

[Garage](https://garagehq.deuxfleurs.fr) est dans le catalogue de VirtualFleet. Installez-le sur un **autre** nœud, chez un proche par exemple : sur le même, il brûlerait avec lui.

1. Sur l'autre nœud, installez l'application Garage depuis le catalogue, puis créez-lui un point d'entrée avec un certificat, comme `https://s3.example.org`.
2. Relevez dans l'application le nom du bucket, la clé d'accès et la clé secrète.
3. Sur le nœud à protéger, ajoutez la destination avec ces valeurs. La région est demandée au stockage : `region=` n'est pas utile.

Une adresse en `http://` marche aussi, avec un avertissement. Les sauvegardes restent chiffrées, mais quelqu'un sur le chemin pourrait les abîmer ou les effacer. Gardez-la pour un réseau privé ou un VPN.

### Après la perte du nœud

Il faut trois choses, à garder hors du nœud : **les clés du stockage, son adresse, et `virtualfleet-backup.key`**. Installez VirtualFleet, puis :

```sh
sudo vfctl fetch-state virtualfleet.state endpoint=https://s3.example.org bucket=sauvegardes \
  keys-file=s3.keys --key virtualfleet-backup.key
sudo systemctl stop virtualfleet
sudo vfctl restore-state virtualfleet.state --key virtualfleet-backup.key
sudo systemctl start virtualfleet
vfctl scan ailleurs
vfctl list backup
```

`fetch-state` prend le dernier état sauvegardé par un plan (`state=yes`). La destination et ses clés reviennent avec lui. Restaurez ensuite chaque instance.

Avant une restauration sur place depuis S3, ce que l'instance contient est gardé de préférence dans un dossier du nœud, s'il y a une telle destination. Sinon, il part aussi vers S3, et l'instance attend la fin de l'envoi.

## Revenir en arrière avec un instantané

Un instantané garde les disques d'une VM tels qu'ils sont, sans copie, pendant qu'elle continue de tourner. Il faut libvirt 10 ou plus récent.

```sh
vfctl snapshot web name=avant-maj   # quelques secondes, la VM reste allumée
vfctl list snapshot                 # * : celui d'où la VM repart
vfctl revert web/avant-maj          # la VM s'arrête, puis retrouve ses disques et ses réglages
vfctl delete snapshot web/avant-maj # ce que la VM contient ne change pas
```

Revenir garde d'abord l'état présent dans un autre instantané, supprimé après 7 jours. La mémoire de la VM n'est pas gardée. Un instantané est sur le même disque que la VM : seule une sauvegarde protège de la perte de ce disque.

Tant qu'une VM a des instantanés, VirtualFleet refuse de lui retirer un disque et de la restaurer sur place depuis une sauvegarde. La restaurer à côté reste possible.

### Supprimer tous les instantanés sur Debian 13

Sur Debian 13, libvirt 11.3 a un défaut : AppArmor empêche de supprimer un instantané pris avant le dernier démarrage de la VM. VirtualFleet le refuse alors, et l'instantané reste utilisable. libvirt 12.1 ou plus récent corrige ce défaut ([ADR-0036](../adr/0036-instantanes-des-vm.md)). Les rétroportages de Debian, `trixie-backports`, en ont une version assez récente :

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

Seul libvirt change, pas QEMU ni le reste du système. Redémarrez ensuite chaque VM qui tournait : ses anciennes règles AppArmor valent jusque-là. `sudo vfctl doctor` dit si la version de libvirt suffit.
