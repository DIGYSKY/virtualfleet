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

Le nœud clone le dépôt, construit l'image avec son Dockerfile et la garde pour lui. Le conteneur est une instance ordinaire : ses réglages (`mem=`, `volume=`, `env.NOM=`, `env-file=.env`…) se donnent avec `vfctl add app` et se changent avec `vfctl set`. Une version n'est mise en ligne que si son port répond ; sinon, celle d'avant reste. Sans volume ni port publié, il n'y a pas de coupure. Les secrets de construction se lisent avec `RUN --mount=type=secret,id=npm` et n'entrent pas dans l'image. Construire demande Docker 29.10.2 ou plus récent, à cause de failles des versions d'avant ([ADR-0025](../adr/0025-deployer-depuis-git.md)). Dans l'interface web, tout est à la page « Projets ».

`vfctl delete app` supprime aussi ses images, ses journaux et le cache que ses constructions ont laissé dans Docker, sauf ce qui sert à d'autres. Le dépôt n'est pas touché.

Le cache accélère les constructions suivantes, mais prend de la place, sur le nœud et dans la VM de chaque projet qui en a une. Dans l'interface web, il est à la page « Stockage et images », onglet « Images » :

```sh
sudo vfctl list build-cache             # la place prise, et la part de VirtualFleet
sudo vfctl clear-cache                  # celui du nœud ; « clear-cache boutique » pour la VM d'un projet
sudo vfctl clear-cache --all            # aussi ce qui a été construit sans VirtualFleet
```

Les images et les versions en ligne restent. Les constructions suivantes sont plus longues, et le vidage est refusé pendant l'une d'elles.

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

Un aperçu ne reçoit ni les variables, ni les secrets, ni les données de l'application : il a les siens, et sa version s'arrête en nommant ce qui manque. Une pull request venue d'un fork n'en a jamais. Il faut un accès à la forge et un domaine géré par VirtualFleet. Un jeton de Gitea ou de GitLab doit pouvoir lire les pull requests ([ADR-0043](../adr/0043-apercus-par-pull-request.md)).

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
