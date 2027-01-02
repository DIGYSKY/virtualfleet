# Applications

## Depuis un dépôt Git

```sh
sudo vfctl add project boutique
sudo vfctl add app vitrine project=boutique repo=https://git.exemple.fr/moi/vitrine listen=8080 domain=boutique.exemple.fr
sudo vfctl deploy vitrine                         # construire le dernier commit de la branche, et le mettre en ligne
sudo vfctl rollback vitrine                       # remettre la version d'avant, sans reconstruire
sudo vfctl status app vitrine                     # ses versions ; « deploy-log » dit comment chacune s'est passée
sudo vfctl set app vitrine branch=stable keep=10 secret-file.npm=jeton.txt
```

Un nouveau projet a son propre réseau : ses applications se joignent par leur nom, et aucun autre projet ne les joint. Leurs domaines et Internet restent ouverts. `isolated=off` le laisse sur le réseau commun, et `sudo vfctl set group boutique isolated=on` isole un projet qui existe déjà, après l'annonce de ce qui redémarre.

Le nœud clone le dépôt, construit l'image avec son Dockerfile et la garde pour lui. Le conteneur est une instance ordinaire : ses réglages (`mem=`, `volume=`, `env.NOM=`, `env-file=.env`…) se donnent avec `vfctl add app` et se changent avec `vfctl set`. Une version n'est mise en ligne que si son port répond ; sinon, celle d'avant reste. Sans volume ni port publié, il n'y a pas de coupure. Les secrets de construction se lisent avec `RUN --mount=type=secret,id=npm` et n'entrent pas dans l'image. Construire demande Docker 29.10.2 ou plus récent, à cause de failles des versions d'avant ([ADR-0025](../adr/0025-deployer-depuis-git.md)). Dans l'interface web, tout est à la page « Projets ». La liste des versions dit lesquelles reviennent tout de suite, les 5 dernières d'ordinaire (`keep=`), et lesquelles sont à reconstruire.

`vfctl delete app` supprime aussi ses images, ses journaux et le cache que ses constructions ont laissé dans Docker, sauf ce qui sert à d'autres. Le dépôt n'est pas touché.

Le cache accélère les constructions suivantes, mais prend de la place, sur le nœud et dans la VM de chaque projet qui en a une. Dans l'interface web, il est à la page « Stockage et images », onglet « Images » :

```sh
sudo vfctl list build-cache             # la place prise, et la part de VirtualFleet
sudo vfctl clear-cache                  # celui du nœud ; « clear-cache boutique » pour la VM d'un projet
sudo vfctl clear-cache --all            # aussi ce qui a été construit sans VirtualFleet
```

Les images et les versions en ligne restent. Les constructions suivantes sont plus longues, et le vidage est refusé pendant l'une d'elles. Un gros vidage peut durer : au-delà de 45 secondes, Docker continue seul, et la place prise diminue au fil de l'effacement.

VirtualFleet limite ce que ses constructions laissent à 10 Gio, sur le nœud et dans la VM de chaque projet. Après une construction, quand plus aucune version n'attend, les étapes utilisées il y a le plus longtemps sont effacées jusqu'à repasser sous la limite. Ce qui a été construit sans lui n'est ni compté ni touché, et une nouvelle construction arrête ce ménage, qui reprend après elle. La limite se change à la page « Stockage et images » ou en ligne de commande :

```sh
sudo vfctl settings build-cache-limit=30G   # off pour aucune limite
```

Ce ménage va doucement, environ 1 Gio toutes les 5 minutes, pour laisser le disque au reste : sur un cache déjà gros, il prend des heures. Le vidage à la main et la suppression d'une application, eux, effacent tout d'un coup.

**Disque monté avec `discard`.** Avec cette option, le disque est prévenu de chaque morceau effacé, un par un. Sur certains serveurs loués, effacer 17 Go d'un coup l'a occupé pendant des heures, et les applications répondaient mal. VirtualFleet le voit sur le nœud : le ménage va alors six fois moins souvent, par 256 Mio, et le vidage à la main l'annonce avant de demander l'accord. Il peut encore ralentir le serveur par moments. Pour supprimer la cause, retirez `discard` de la ligne de `/` dans `/etc/fstab` (et de celle du disque de Docker s'il est à part), puis :

```sh
sudo mount -o remount,nodiscard /
sudo systemctl enable --now fstrim.timer   # la place libérée est signalée au disque une fois par semaine
```

Le disque d'une VM de projet n'est pas regardé.

VirtualFleet lit le Dockerfile pour préparer les réglages : le port (`EXPOSE`), les dossiers à garder (`VOLUME`), les étapes et les arguments sans valeur par défaut. Il lit aussi le `.env.example` le plus proche, ou un fichier du même genre, pour les variables attendues ; s'il n'en trouve pas, il le dit. L'interface web remplit la fenêtre d'ajout avec ce qu'il trouve et dit de quel fichier vient chaque valeur ; `vfctl add app … --dry-run` affiche la même liste. La valeur d'exemple d'un mot de passe n'est jamais reprise. Les variables se saisissent ligne par ligne ou comme le texte d'un fichier `.env`, et passer de l'un à l'autre ne perd rien. En ligne de commande, `env-file=` lit un tel fichier : ses valeurs ne restent pas dans l'historique du terminal. Si le dépôt demande plus tard un autre port, un volume, un argument ou une variable de plus, une alerte le propose et rien ne change sans accord :

```sh
vfctl suggestions boutique                                  # ce que le dépôt demande de nouveau
vfctl suggestions boutique accept port env-file.API_KEY=cle.txt
vfctl suggestions boutique ignore volume./cache
```

Une application suit sa branche : chaque nouveau commit est déployé dans la minute. Elle peut aussi suivre les tags ou les releases, ou demander un accord avant chaque version. Un accès en lecture ouvre les dépôts privés de GitHub, Gitea ou GitLab ([ADR-0026](../adr/0026-forges-et-declencheurs.md)).

```sh
sudo vfctl add forge perso type=gitea url=https://git.exemple.fr token-file=jeton.txt
sudo vfctl repositories perso                     # les dépôts que cet accès ouvre
sudo vfctl add app stock project=boutique forge=perso repo=https://git.exemple.fr/moi/stock listen=3000
sudo vfctl set app stock on=tag 'tags=v*' approve=yes   # on=commit, tag, release ou manual
sudo vfctl set app vitrine paused=no              # reprendre après un retour arrière, qui met en pause
```

L'interface web propose la liste des dépôts de l'accès, en ajoute plusieurs à la fois et crée une GitHub App, qui remplace le jeton par des accès d'une heure. L'App ne lit rien tant qu'elle n'est pas installée sur GitHub, même pour son propriétaire : l'interface y mène juste après sa création. Retirer un accès de VirtualFleet ne supprime pas le jeton sur la forge.

Chaque pull request ouverte peut avoir son aperçu, une copie de l'application à sa propre adresse, comme `https://vitrine-12.apercu.exemple.fr`. Il suit ses commits et disparaît avec elle :

```sh
sudo vfctl previews vitrine on domain=apercu.exemple.fr var.MODE=test secret-file.API_KEY=cle-de-test.txt
sudo vfctl previews vitrine                       # les pull requests, leurs adresses et ce qui manque
sudo vfctl previews vitrine password              # le mot de passe qui ouvre les aperçus du projet
sudo vfctl previews vitrine set max=5 days=14     # au plus 5 à la fois, retirés après 14 jours sans commit
```

Un aperçu ne reçoit ni les variables, ni les secrets de l'application : il a les siens, et sa version s'arrête en nommant ce qui manque. Une pull request venue d'un fork n'en a jamais. Il faut un accès à la forge et un domaine géré par VirtualFleet. Un jeton de Gitea ou de GitLab doit pouvoir lire les pull requests ([ADR-0043](../adr/0043-apercus-par-pull-request.md)).

D'autres déclencheurs peuvent s'ajouter aux pull requests, ou les remplacer :

```sh
sudo vfctl previews vitrine set drafts=no label=preview          # seulement les pull requests prêtes, avec cette étiquette
sudo vfctl previews vitrine set 'branches=develop,feat/*'        # un aperçu par branche de ce type, tant qu'elle existe
sudo vfctl previews vitrine set 'tags=v*-rc*'                    # un aperçu du tag le plus récent de ce type
sudo vfctl previews vitrine set pulls=no                         # plus rien pour les pull requests
sudo vfctl previews vitrine set follow=no                        # un nouveau commit attend « deploy »
sudo vfctl previews vitrine deploy branch=essai                  # à la main : aussi tag=v2.0.0 ou commit=…
sudo vfctl previews vitrine delete b-essai                       # le nom que donne la liste
```

VirtualFleet regarde le dépôt chaque minute. Avec le webhook de l'application, il réagit en quelques secondes : sur la forge, cochez les événements de push, de création et de suppression de branches et de tags, de pull request et de leurs étiquettes.

Une branche qui a une pull request suivie n'a que l'aperçu de celle-ci. Un aperçu créé à la main reste jusqu'à ce que quelqu'un le supprime, ou jusqu'à la durée sans commit, comme les autres ([ADR-0063](../adr/0063-declencheurs-des-apercus.md)).

Chaque aperçu a aussi ses propres bases de données, avec leurs propres mots de passe. Pour chacune, vous choisissez ce qu'elle contient au départ :

| Mode | Ce que l'aperçu reçoit | À chaque nouvelle version |
|---|---|---|
| `empty` (par défaut) | une base vide | repart de zéro |
| `production` | une copie des données de l'application | la copie reste |
| `staging` | la même base de recette pour tous les aperçus | elle reste, et n'est jamais supprimée |
| `staging-copy` | une copie de la base de recette | la copie reste |
| `script` | une base remplie par un script SQL du dépôt | repart de zéro |

```sh
sudo vfctl previews vitrine set db.donnees=production db-clean-file.donnees=nettoyage.sql   # une copie, nettoyée avant usage
sudo vfctl previews vitrine set db.donnees=staging db-from.donnees=recette                  # une base commune à tous
sudo vfctl previews vitrine set db.compose/db=script db-script.compose/db=db/exemple.sql    # le service db du fichier Compose
sudo vfctl previews vitrine set db-renew.donnees=yes db-limit.donnees=10G
sudo vfctl previews vitrine deploy 12 fresh       # repartir de zéro pour un seul aperçu
```

Avec `production`, toute personne qui peut pousser une branche peut lire les données copiées : retirez ce qui est personnel avec un script de nettoyage. La vraie base est seulement lue, et n'est pas copiée au-delà de 5 Gio, sauf réglage contraire. La base de recette est une application du catalogue, dans le même projet, dont aucune autre application ne se sert. Les bases PostgreSQL, MariaDB et MySQL sont prises en charge ; les autres services liés, comme Valkey, sont toujours neufs et vides ([ADR-0062](../adr/0062-bases-des-apercus.md)).

Avec un fichier Docker Compose, chaque service a son conteneur :

```sh
sudo vfctl add app boutique project=site repo=https://git.exemple.fr/moi/boutique --dry-run   # ce que le dépôt propose, sans rien créer
sudo vfctl add app boutique project=site repo=https://git.exemple.fr/moi/boutique compose=compose.yaml service=web listen=8080 domain=boutique.exemple.fr secret-file.DB_PASSWORD=motdepasse.txt
sudo vfctl set app boutique var.MODE=test
sudo vfctl set project site rights+=devices       # laisser ses fichiers Compose utiliser les périphériques du nœud
```

Les services partagent un réseau à eux, et une version va d'un bloc : si l'un échoue, tous reviennent à la précédente. Ce qui sort des conteneurs (dossier du nœud, socket de Docker, mode privilégié, périphérique…) est refusé tant qu'un administrateur ne l'accorde pas au projet. Les ports du fichier ne sont ouverts sur le nœud qu'avec le droit `node_ports` ; un point d'entrée n'en a pas besoin. Une option que VirtualFleet ne connaît pas est refusée avec son nom ([ADR-0027](../adr/0027-docker-compose.md)).

Avec un script `deploy-vm.sh`, chaque version a une VM neuve, où il s'exécute une fois en administrateur :

```sh
#!/bin/sh
# vf: image=debian-13 vcpu=2 mem=2G disk=20G port=8080 data=20G
```

```sh
sudo vfctl add app serveur project=site repo=https://git.exemple.fr/moi/serveur script=deploy-vm.sh domain=serveur.exemple.fr var.MODE=live
sudo vfctl set app serveur vm.mem=4G              # à partir de la version suivante, quoi que demande le script
sudo vfctl deploy serveur --accept                # donner au script une VM plus grande que celle acceptée
```

`data=` donne un disque gardé d'une version à l'autre, dans `/data` ; le reste de la VM est jeté avec elle. Avec ce disque, l'application s'arrête pendant la mise à jour. Si le script échoue ou si le port ne répond pas, l'ancienne VM reste ou revient ([ADR-0030](../adr/0030-deployer-un-script-dans-une-vm.md)).

Un projet peut avoir sa propre VM, choisie à sa création. Tout ce qu'il déploie est alors construit et tourne dedans, séparé du reste du nœud, qui transmet seulement les visiteurs des domaines :

```sh
sudo vfctl add project labo vm=yes                # labo-vm : 2 vCPU, 4 Go, 40 Go
sudo vfctl add project labo vm.vcpu=4 vm.mem=8G   # ou plus grande
sudo vfctl add app essai project=labo repo=https://git.exemple.fr/moi/essai listen=8080 domain=essai.exemple.fr
```

Un script `deploy-vm.sh` y crée ses VM à l'intérieur, si le nœud autorise la virtualisation imbriquée. La VM disparaît avec le projet ([ADR-0031](../adr/0031-vm-dediee-a-un-projet.md)).

## Depuis le catalogue

```sh
vfctl catalog                                     # les applications vérifiées : PostgreSQL, Nextcloud, WordPress, Immich, Grafana…
vfctl catalog --community                         # celles de la communauté
vfctl catalog postgresql                          # ses versions, ce qu'il demande et ce qu'il donne
vfctl add app base project=boutique template=postgresql var.POOL=true   # avec PgBouncer
vfctl set app vitrine link=base && vfctl deploy vitrine   # vitrine reçoit DATABASE_URL, et joint la base
vfctl access base                                 # son adresse et ses mots de passe
vfctl add app nuage project=maison template=nextcloud domain=nuage.exemple.fr
vfctl update nuage version=35 to=nas              # après une sauvegarde de ses données
```

VirtualFleet configure l'application et crée ses mots de passe, qu'il garde chiffrés. `link=base:STATS_` met un préfixe devant les variables, quand deux applications donnent les mêmes ; `link=` retire toutes les liaisons. Les deux applications sont dans le même projet. Dans l'interface web : l'onglet « Catalogue », qui peut aussi créer le projet, ou « Installer une application » dans un projet.

Une nouvelle version de VirtualFleet apporte celles des applications, et rien ne se met à jour tout seul. Les données sont sauvegardées avant le changement, pour 30 jours ; `backup=no` s'en passe. PostgreSQL et MariaDB gardent la version majeure de leur installation ([ADR-0040](../adr/0040-catalogue-d-applications.md)).

La partie **Communauté** vient des modèles publics de Dokploy, convertis et embarqués. Personne ne les a essayés avec VirtualFleet, et aucun n'obtient de droit sur le nœud : ceux qui en demandent sont absents. Leur nom commence par `community/`, comme dans `template=community/ghost`. Avant d'installer, regardez les images téléchargées et leurs éditeurs, préférez un projet qui a sa propre VM, et changez le mot de passe par défaut s'il y en a un ([ADR-0046](../adr/0046-catalogue-de-la-communaute.md)).

### Les utilisateurs d'une base de données

Une PostgreSQL ou une MariaDB du catalogue commence avec un seul utilisateur, qui peut tout faire. Donnez à chaque personne et à chaque application le sien, avec les seuls droits dont elle a besoin : dans l'onglet « Utilisateurs » de la base, ou en ligne de commande ([ADR-0072](../adr/0072-utilisateurs-des-bases.md)). La base doit être en marche, et il faut être administrateur.

```sh
vfctl database base                                  # qui peut se connecter, avec quels droits
vfctl database add-user base lea profile=read        # elle lit tout, même les tables à venir
vfctl reveal boutique/base.lea                       # son mot de passe, gardé dans les secrets du projet
vfctl database add-role base equipe profile=write && vfctl database add-user base tom roles=equipe
vfctl set app vitrine link=lea@base && vfctl deploy vitrine   # vitrine se connecte comme lea
vfctl database new-password base lea && vfctl relaunch boutique/base.lea
vfctl database disable-user base tom                 # ses connexions sont coupées, rien n'est perdu
vfctl database delete-user base tom --give-to=lea    # ce qu'il possède va à lea
```

- **Trois profils** valent pour toute la base, y compris les tables créées ensuite : lecture (`read`), lecture et écriture (`write`), propriétaire (`owner`), qui peut aussi créer, modifier et supprimer les tables. Réservez `owner` à des personnes de confiance : avec un déclencheur, un propriétaire peut agir avec les droits de l'utilisateur principal.
- **Un rôle** donne le même profil à plusieurs utilisateurs. Dans MariaDB, un utilisateur en a un seul.
- **Les utilisateurs créés à la main** apparaissent aussi, avec leurs droits. VirtualFleet ne connaît pas leur mot de passe : changez-le pour pouvoir les choisir dans une liaison.
- **L'utilisateur principal** et ceux du système ne se modifient pas.
- **Changer un mot de passe** refuse l'ancien tout de suite. Les connexions ouvertes continuent, et les applications prennent le nouveau quand elles sont relancées.
- **Supprimer** un utilisateur de PostgreSQL qui possède des tables demande à qui les donner. Dans MariaDB, une vue ou un déclencheur qui s'exécute avec ses droits empêche de le supprimer : désactivez-le.
- **Une sauvegarde** avec export garde les utilisateurs et leurs droits. Une restauration recrée ceux qui manquent, et laisse aux autres leur mot de passe d'aujourd'hui. Les droits donnés à la main ne reviennent pas.
- PostgreSQL reçoit pour cela un schéma `virtualfleet` et trois rôles `virtualfleet_…` : ne les supprimez pas.
