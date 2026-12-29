# Instances

Une **instance** est un conteneur Docker (`ctr`) ou une machine virtuelle (`vm`). Tout ce que fait l'interface web se fait aussi en ligne de commande, et inversement.

## Créer, modifier, supprimer

```sh
sudo vfctl list                     # tout ce qui tourne, géré par VirtualFleet ou non
sudo vfctl add ctr api image=nginx:1.29 port=8080:80 mem=256M
sudo vfctl add vm web image=debian-13 vcpu=2 mem=4G disk=20G ssh-key=~/.ssh/id_ed25519.pub
sudo vfctl status web               # donne l'adresse : ssh debian@…
sudo vfctl set api image=nginx:1.29 mem=512M  # demande avant une coupure
sudo vfctl set web vcpu=4 disk=40G disk+=donnees:100G
sudo vfctl stop web && sudo vfctl clone web web-essai group=labo
sudo vfctl stop web --timeout 0     # force l'arrêt : des données peuvent être perdues
sudo vfctl drift api restore        # montre ce qui a été changé sans VirtualFleet, puis l'annule
sudo vfctl delete api               # demande confirmation
```

Images de VM : `debian-13`, `debian-12` et `ubuntu-24.04`, téléchargées chez la distribution et vérifiées par leur somme de contrôle. Leurs disques vont dans un pool libvirt qui porte le nom de la machine (`/var/lib/libvirt/images/virtualfleet`), créé à la première VM. Sans `user=`, le compte est celui de l'image (`debian` ou `ubuntu`).

`vfctl set` prend les mêmes paramètres que `vfctl add`, sans valeur pour revenir au défaut (`mem=`). Sur une liste, `port+=8443:443` ajoute et `port-=8443:443` retire. Un conteneur est remplacé par un autre avec les mêmes volumes, et l'ancien revient si le nouveau ne démarre pas ; ce qui est écrit hors des volumes est perdu. Une VM garde ses réglages jusqu'à son prochain démarrage, sauf ses clés SSH et son mot de passe : son agent invité les change tout de suite, si elle est en marche. Rien ne s'arrête sans accord ([ADR-0020](../adr/0020-modifier-et-copier.md)). Avec les images Debian, gardez `nic=virtio` et `bus=virtio` : leur noyau ne connaît pas les autres cartes.

Toute action accepte `--dry-run`, qui montre ce qui serait fait. `vfctl add --help` liste les paramètres, et [la référence](../cli.md) toutes les commandes.

## Ouvrir une console

```sh
sudo vfctl console web              # la console série d'une VM, un terminal dans un conteneur
sudo vfctl logs api -f              # les journaux
```

`vfctl console` se quitte avec Ctrl + ]. Dans l'interface web, l'onglet « Console » montre aussi l'écran des VM. Une console ne s'ouvre que sur une instance créée par VirtualFleet et se ferme après 30 minutes sans saisie (`vfctl settings console-idle=2h`). La console d'une VM demande un mot de passe, à donner à la création, ou plus tard, avec `password-file=` ou depuis l'onglet « Console » ([ADR-0015](../adr/0015-console.md)).

## Des groupes

```sh
sudo vfctl add group labo desc="Essais" max-vcpu=8 max-mem=16G isolated=on
sudo vfctl add ctr labo-db image=postgres:18 vcpu=1 mem=1G group=labo
sudo vfctl add ctr labo-web image=nginx:1.29 vcpu=1 mem=256M group=labo after=labo-db
sudo vfctl start group labo                        # labo-db d'abord, puis labo-web quand elle est prête
sudo vfctl stop group labo && sudo vfctl clone group labo essai   # essai-db et essai-web
sudo vfctl add entrypoint db-in proto=tcp listen=:5432 target=labo-db:5432 from=essai
sudo vfctl set web after=nas delay=30s             # au démarrage du nœud, pour une VM
```

Un groupe se crée avant de servir ; `default` existe toujours. Ses quotas comptent ce que ses instances demandent, même arrêtées, et chaque conteneur doit alors avoir une limite. `ctr-network=`, `vm-network=` et `pool=` ne valent que pour les prochaines instances. Un groupe isolé a un réseau à lui, qu'aucun autre ne joint ; `internet=off` lui retire aussi Internet, et les ports publiés. Un point d'entrée avec `from=` ne laisse passer que les instances des groupes isolés cités ([ADR-0039](../adr/0039-groupes.md)).

Une VM qui a `after=` ou `delay=` est démarrée avec le nœud par VirtualFleet, au lieu de libvirt : elle attend donc que VirtualFleet tourne. Pour des conteneurs, l'ordre vaut quand on démarre leur groupe.

## Secrets partagés

```sh
sudo vfctl add secret labo/db-password generate=32 desc="Base du labo"   # ou file=motdepasse.txt
sudo vfctl add ctr labo-pg image=postgres:18 vcpu=1 mem=1G group=labo env-secret.POSTGRES_PASSWORD=db-password
sudo vfctl set app vitrine shared-secret.npm=npm-token                   # pour la construction, ou un fichier Compose
sudo vfctl status secret labo/db-password          # qui l'utilise, et qui a encore l'ancienne valeur
sudo vfctl set secret labo/db-password generate=32 # n'arrête rien
sudo vfctl relaunch labo/db-password               # donne la nouvelle valeur, après confirmation
sudo vfctl reveal labo/db-password                 # l'affiche, avec une trace dans l'audit
```

Un secret appartient à un groupe ou à un projet, et sert à toutes ses instances et applications. Il est chiffré, et seul un administrateur peut le relire. Un programme reçoit ses secrets à son démarrage : après un changement, VirtualFleet propose de relancer ce qui a encore l'ancienne valeur. Pour une base de données, changez d'abord le mot de passe dans la base elle-même. Dans l'interface web : « Réglages », « Secrets », et la page de chaque projet ([ADR-0042](../adr/0042-secrets-partages.md)).

Une variable se lit dans `docker inspect`, et souvent dans les journaux d'un programme qui plante. Un secret peut être remis **dans un fichier** à la place :

```sh
sudo vfctl set labo-pg env-secret.POSTGRES_PASSWORD-= file-secret.db-password=db-password \
  env.POSTGRES_PASSWORD_FILE=/run/secrets/db-password
sudo vfctl set labo-web file-secret./etc/site/cle.pem=cle-tls            # à un autre endroit
sudo vfctl set labo-web file-secret./etc/site/cle.pem-=                  # le retirer
```

Sans dossier, le fichier va dans `/run/secrets`. Il est en lecture seule, et tout programme du conteneur peut le lire, quel que soit son utilisateur. Le programme doit savoir lire un fichier : beaucoup d'images le font avec une variable en `_FILE`. Cela vaut aussi pour les applications. Dans un fichier Compose, écrivez plutôt la partie `secrets:` avec `environment:`, et donnez la variable avec `shared-secret.`. L'administrateur du nœud, lui, peut toujours lire ces fichiers ([ADR-0050](../adr/0050-secrets-en-fichier.md)).

## Adopter ce qui existe déjà

```sh
sudo vfctl add group maison                       # si le groupe n'existe pas encore
sudo vfctl adopt vpn media group=maison           # montre le plan, sans rien changer
sudo vfctl adopt vpn media group=maison --apply
sudo vfctl adopt maison_db_1:db --apply           # sous un autre nom
sudo vfctl adopt                                  # les dernières adoptions
sudo vfctl adopt --undo ID                         # tout remettre, après un échec
```

Une VM est marquée sans s'arrêter, sauf pour changer de nom. Un conteneur est recréé à l'identique, avec les mêmes volumes ; l'ancien reste, arrêté, jusqu'à ce que toutes les copies fonctionnent. Les conteneurs qui partagent un réseau s'adoptent ensemble. Si celui qui le prête (un VPN, par exemple) redémarre ensuite de lui-même, VirtualFleet relance les autres, qui perdraient sinon leur accès ; un conteneur arrêté exprès reste arrêté. Après l'adoption d'un projet Compose, ne lancez plus `docker compose up` : il créerait les conteneurs une seconde fois ([ADR-0022](../adr/0022-adopter-une-instance.md)).

## Des scripts pour préparer les VM

```sh
sudo vfctl add script docker file=installer-docker.sh about='Installe Docker'
sudo vfctl list script                            # et ce que chacun demande
sudo vfctl add vm web image=debian-13 script=docker script=site value.DOMAIN=exemple.fr value-file.TOKEN=jeton.txt
sudo vfctl script-log web                         # ce que chaque script écrit, jusqu'à sa fin
sudo vfctl retry-scripts web                      # reprendre à celui qui a échoué
```

La VM exécute les scripts une seule fois, en root, à son premier démarrage et dans l'ordre donné ; le premier échec arrête la suite. Un script demande des valeurs avec des commentaires à son début, comme `# vf-input PORT=8080: le port d'écoute` ou `# vf-secret TOKEN: ouvre le compte`, et les lit dans son environnement. Dans l'interface web, ils s'écrivent dans « Réglages », « Scripts », avec trois modèles, et se cochent en créant une VM ([ADR-0032](../adr/0032-scripts-des-nouvelles-vm.md)).

## Des instances dans une instance

```sh
sudo vfctl add vm maison image=debian-13 mem=4G inside=ctr,vm   # Docker et libvirt, installés au premier démarrage
sudo vfctl add ctr maison/mqtt image=eclipse-mosquitto:2
sudo vfctl set ancienne inside=ctr --restart                    # une VM existante
vfctl setup-script ancienne | ssh admin@ancienne sudo sh        # puis, une seule fois
sudo vfctl add ctr ci inside=ctr                                # Docker dans Docker
sudo vfctl delete maison/mqtt --forget                          # si le Docker de la VM a disparu pour de bon
```

VirtualFleet joint les moteurs d'une VM par une vsock, sans réseau ni port ouvert, et sans programme à lui dans la VM. Un seul niveau est possible. Un conteneur avec Docker dedans a tous les droits sur le nœud : préférez une VM ([ADR-0023](../adr/0023-instances-imbriquees.md)).
