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

## Exporter une base de données avant chaque sauvegarde

La copie des fichiers d'une base ne sert qu'à la même version majeure de la même base. Un export, lui, se recharge aussi dans une version plus récente ([ADR-0065](../adr/0065-export-des-bases-avant-une-sauvegarde.md)). VirtualFleet peut en faire un juste avant chaque sauvegarde, en plus de la copie des volumes.

```sh
vfctl set base export=postgresql                     # ou mariadb, qui sert aussi à MySQL
vfctl set outil export="sqlite3 /data/app.db .dump"    # ou une commande, lancée dans le conteneur
vfctl backup base
vfctl restore 1f0c93ab export=yes                    # seulement la base, dans la même instance
vfctl restore 1f0c93ab export=yes into=base-18       # dans une autre, même plus récente
vfctl fetch-export 1f0c93ab base.dump                # le fichier, pour s'en servir ailleurs
```

- **Une base installée depuis le catalogue** est exportée d'office. Pour celles qui existaient avant la version 1.3, l'interface le propose en un clic, dans « Sauvegardes ». Rien ne redémarre.
- `postgresql` et `mariadb` exportent **la base que nomment les variables de l'image officielle**, comme `POSTGRES_DB` ou `MARIADB_DATABASE`. Les autres bases du même serveur ne sont que dans la copie des volumes. `export=none` ne fait aucun export, et ne le propose plus.
- **Une commande** est lancée par le shell du conteneur, et ce qu'elle écrit sur sa sortie standard est gardé. Elle s'affiche dans les réglages : n'y mettez pas de mot de passe, prenez-le dans une variable du conteneur. VirtualFleet ne sait pas recharger son export : téléchargez-le.
- L'export se fait pendant que le conteneur tourne, avant la pause. Un conteneur arrêté n'en a pas.
- **Un export qui échoue** ne fait pas échouer la sauvegarde. La sauvegarde dit pourquoi, et une alerte s'ouvre. `exporttime=600` abandonne l'export au bout de 10 minutes, au lieu d'une heure.
- **Recharger un export** remplace la base d'une instance qui tourne. Ce qu'elle contient est d'abord sauvegardé, pour 7 jours. Ce qui l'utilise perd sa connexion un instant, et ce qui s'écrit pendant ce temps est perdu : arrêtez d'abord l'application si cela compte. Si le chargement échoue, l'ancienne base revient.
- Un fichier de PostgreSQL se lit avec `pg_restore`, un fichier de MariaDB avec le client `mariadb` ou `mysql`. Il n'est plus chiffré.
- Les [utilisateurs de la base](apps.md#les-utilisateurs-dune-base-de-données) sont gardés avec l'export, avec leur profil et leurs rôles : ceux qui manquent sont recréés. Les droits donnés à la main ne reviennent pas : donnez-les de nouveau.

Les VM n'ont pas d'export.

### Changer de version majeure

1. Vérifiez que la dernière sauvegarde a un export : `vfctl list backup` affiche `export`.
2. Créez une instance avec la nouvelle version, et les mêmes nom de base, compte et mot de passe.
3. Arrêtez l'application, faites une dernière sauvegarde, puis chargez son export : `vfctl restore 1f0c93ab export=yes into=base-18`.
4. Faites pointer l'application vers la nouvelle base, puis redémarrez-la.

## Récupérer un seul fichier

Une sauvegarde garde la liste des fichiers de chaque conteneur ([ADR-0066](../adr/0066-recuperer-un-seul-fichier.md)). Un fichier effacé par erreur revient donc sans restaurer tout le reste. Dans l'interface, ouvrez « Sauvegardes », puis « Parcourir les fichiers » dans le menu de la sauvegarde.

```sh
vfctl files 1f0c93ab /data                           # ce que contient un dossier
vfctl fetch-file 1f0c93ab /data/notes.txt notes.txt  # une copie sur votre machine
vfctl fetch-file 1f0c93ab /data/photos photos.tar    # un dossier donne une archive tar
vfctl restore 1f0c93ab file=/data/notes.txt          # le fichier, remis à sa place
```

- Les chemins sont ceux que voit le conteneur. Seuls ses volumes sont sauvegardés : les dossiers du nœud et les fichiers de l'image n'y sont pas.
- **Remettre en place** remplace le fichier du même nom, avec le propriétaire et les droits qu'il avait. Pour un dossier, ce qui a été créé depuis reste. Ce que contient l'instance est d'abord sauvegardé, pour 7 jours : elle est en pause le temps de cette copie, mais ne s'arrête pas.
- Un programme qui a le fichier ouvert peut ne pas voir le changement : redémarrez-le au besoin. **N'utilisez pas cette méthode pour les fichiers d'une base de données** : restaurez toute la sauvegarde, ou son export.
- **Une sauvegarde faite avant la version 1.3** n'a pas cette liste. VirtualFleet doit d'abord la lire en entier, et ne le fait que si vous le demandez : `vfctl files 1f0c93ab --read`. Avec un stockage S3, votre hébergeur peut facturer cette lecture. La liste est ensuite gardée une heure.
- Un dossier de plus de 2 000 éléments n'est pas affiché en entier, mais son téléchargement est complet.
- Télécharger un fichier qui est à la fin d'un gros volume prend du temps : tout ce qui le précède doit être lu.

Seuls les administrateurs peuvent parcourir les fichiers d'une sauvegarde. Le journal d'audit garde les téléchargements et les remises en place. Pour une VM, restaurez la sauvegarde sous un autre nom, puis prenez le fichier dans la copie.

## Essayer une restauration chaque mois

Une sauvegarde intacte ne prouve pas que l'instance redémarre avec. Un plan peut l'essayer lui-même ([ADR-0067](../adr/0067-essayer-une-restauration.md)). Dans l'interface, cochez « Essayer une restauration une fois par mois » dans le plan.

```sh
vfctl add schedule nuit for=all state=yes at=02:00 keep=14 trial=yes
vfctl list backup                           # le résultat est dans la colonne QUALITY
```

Après une sauvegarde, VirtualFleet restaure une copie de l'instance, l'observe pendant 30 secondes ou un peu plus, puis la supprime. Chaque instance passe environ une fois par mois, une à la fois.

- **La copie est isolée** : pas de réseau, pas de port, aucun dossier ni appareil du nœud. Elle ne peut pas écrire dans vos données, ni envoyer de messages à la place de l'original.
- **Si la restauration échoue, ou si la copie s'arrête avec une erreur**, une alerte s'ouvre. L'essai recommence après la sauvegarde suivante, et l'alerte se ferme quand il réussit.
- **Un contrôle de santé qui échoue** est seulement noté à côté de la sauvegarde : sans réseau, une application ne trouve pas sa base de données.
- **Un programme qui s'arrête dès qu'il n'a plus de réseau** donne une fausse alerte. Mettez cette instance dans un autre plan, sans essai.
- S'il n'y a pas assez de place ou de mémoire, l'essai ne se fait pas et la raison est affichée. Il doit rester 1 Gio de disque et 512 Mio de mémoire en plus de ce que prend la copie.
- Un conteneur privilégié, ou qui a accès à Docker, n'est pas essayé.
- Pour une VM, installez l'agent invité. Sans lui, VirtualFleet voit seulement qu'elle est allumée.
- Avec un stockage S3, chaque essai télécharge toute la sauvegarde, ce que votre hébergeur peut facturer.

Pour ne pas attendre la nuit, lancez le plan tout de suite, avec « Lancer maintenant ».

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
