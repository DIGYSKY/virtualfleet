# Sauvegardes et instantanés

## Sauvegarder et restaurer

Une **destination** est un dossier du nœud, sur un autre disque ou sur un NAS que le système monte ([ADR-0035](../adr/0035-sauvegardes.md)). Une sauvegarde contient les disques d'une VM, ou les volumes d'un conteneur, avec les réglages de l'instance.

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
