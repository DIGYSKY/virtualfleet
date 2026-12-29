# Routines

Une routine lance un script toute seule : à heure fixe, quand quelque chose arrive, ou d'un bouton ([ADR-0051](../adr/0051-routines.md)). Dans l'interface web, la page « Routines » fait la même chose que ces commandes.

```sh
sudo vfctl add routine menage file=menage.sh at=03:00 days=sun role=viewer
sudo vfctl add routine reveil file=reveil.sh on=alert-opened alerts=stopped only=web role=operator
sudo vfctl add routine cache file=vider-cache.sh in=web every=6h    # dans le conteneur web
vfctl list routine                    # la prochaine fois de chacune, et comment elle s'est passée
sudo vfctl run-routine menage         # tout de suite, en montrant ce qu'elle écrit
vfctl routine-log menage              # la dernière fois ; un numéro après le nom pour une autre
sudo vfctl cancel-routine menage
sudo vfctl set routine menage paused=yes
```

Seul un administrateur écrit une routine et lit son script. Un opérateur peut la lancer et l'annuler. Tout le monde lit son historique et ses journaux : un script ne doit pas y écrire ce qu'ils n'ont pas à savoir. Les secrets qu'il demande y sont masqués. Dans une instance, qui peut ouvrir sa console peut les voir pendant l'exécution : gardez un secret pour un script qui a son propre conteneur.

## Où s'exécute le script

**Jamais sur le nœud lui-même.** Deux endroits sont possibles :

- **Un conteneur créé pour lui**, puis supprimé. C'est le choix par défaut. `image=` choisit son image, `debian:stable-slim` sinon. Il a 512 Mio de mémoire, un processeur et l'accès au réseau, mais aucun dossier du nœud.
- **Une instance**, avec `in=web`. Dans un conteneur, il s'exécute avec le compte du conteneur, qui doit avoir le programme de sa première ligne : `sh`, `bash`, `python`, `perl`, `ruby` ou `node`. Dans une VM, il s'exécute en root ; la VM doit avoir été créée avec des scripts.

Un script s'arrête au bout d'une heure. `timeout=` change cette durée, jusqu'à 24 heures.

## Ce que le script peut faire avec VirtualFleet

Rien par défaut. Avec `role=`, le conteneur du script a la commande `vfctl`, déjà connectée :

| Rôle | Ce que le script peut faire |
| --- | --- |
| aucun | Rien : il n'a pas `vfctl` |
| `viewer` | Lire les instances, les applications, les alertes et les sauvegardes |
| `operator` | En plus : démarrer, arrêter, mettre en pause, sauvegarder, prendre un instantané, déployer, revenir à une version précédente, masquer une alerte |

Quel que soit son rôle, un script **ne peut ni créer, ni supprimer, ni changer un réglage, ni lire un secret, ni ouvrir une console, ni lancer une autre routine**. Comme un opérateur, il ne déploie qu'un commit que l'application suit. Un script qui s'exécute dans une instance n'a pas du tout `vfctl`. L'audit cite la routine pour tout ce qu'elle demande.

```sh
#!/bin/sh
# Redémarre l'instance quand elle s'arrête sans prévenir
vfctl start "$VF_INSTANCE"
```

Ce script va avec `on=alert-opened alerts=stopped role=operator`. L'image doit contenir `sh`.

## Quand elle se lance

- **À heure fixe**, à l'heure du nœud : `at=03:00`, `days=sat,sun`, ou `every=15m` pour la répéter à partir de l'heure de `at=`. Si VirtualFleet est arrêté à cette heure, la routine se rattrape pendant 10 minutes. Ensuite, l'historique indique « manquée ».
- **Quand quelque chose arrive**, avec `on=` : `alert-opened` (une alerte s'ouvre), `alert-ended` (elle se termine), `deployment-succeeded`, `deployment-failed`, `backup-succeeded`, `backup-failed`. `only=web,shop` ne garde que les événements de ces noms, `alerts=stopped,health` que ces sortes d'alertes.
- **À la demande**, même quand elle est en pause.

Une routine ne s'exécute jamais deux fois en même temps. À heure fixe, la nouvelle est ignorée ; après un événement, elle attend son tour.

Un script peut provoquer l'événement qui le lance. Pour qu'une telle boucle reste lente, les événements lancent une routine 12 fois par heure au plus. Les suivantes sont ignorées, et l'historique le dit. L'alerte d'une routine en échec ne lance aucune routine.

## Ce que le script reçoit

Il demande des valeurs avec des commentaires à son début, comme [les scripts des VM](instances.md#des-scripts-pour-préparer-les-vm) : `# vf-input DAYS=30: nombre de jours à garder` ou `# vf-secret TOKEN: ouvre le compte`. Donnez-les avec `value.DAYS=7` et `value-file.TOKEN=jeton.txt`. Son environnement contient aussi :

| Variable | Ce qu'elle contient |
| --- | --- |
| `VF_ROUTINE`, `VF_CAUSE` | Le nom de la routine, et `demand` (à la demande), `schedule` (à son heure) ou `event` (un événement) |
| `VF_EVENT` | L'événement, comme `alert_opened` |
| `VF_INSTANCE`, `VF_APP`, `VF_ENTRYPOINT` | Ce que l'événement concerne |
| `VF_ALERT`, `VF_MESSAGE` | La sorte de l'alerte, et son texte en anglais |
| `VF_PROJECT`, `VF_VERSION`, `VF_COMMIT` | Pour un déploiement |
| `VF_BACKUP` | L'identifiant de la sauvegarde |
| `VF_ERROR` | La raison de l'échec |

Une variable qui n'a rien à dire est absente. Mettez-les entre guillemets : une erreur peut contenir n'importe quel caractère.

## Quand elle échoue

Un script échoue quand il se termine avec un autre code que 0, ou quand il dure trop longtemps. Une alerte s'ouvre, et se termine à la prochaine réussite de la routine. Elle passe par les [canaux de notification](monitoring.md) comme les autres.

Les 100 dernières fois sont gardées, avec leurs journaux. Si VirtualFleet redémarre, un script continue dans son propre conteneur ou dans une VM. Dans un conteneur que VirtualFleet gère, il est arrêté et compte comme un échec.
