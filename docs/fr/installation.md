# Installer VirtualFleet Core

## Ce qu'il faut

- Debian 13, Ubuntu 24.04 ou Ubuntu 26.04, sur un processeur x86 64 bits, avec un accès `root`.
- Pour des machines virtuelles : la virtualisation activée dans le BIOS (« AMD-V » ou « SVM », « Intel VT-x »).
- 2 Go libres pour VirtualFleet et les moteurs, plus la place de vos instances.

Docker et libvirt peuvent manquer : l'installation propose de les ajouter. Ceux qui sont déjà là ne changent pas, et ce qui tourne continue de tourner.

## Installer

```sh
curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh
```

Ce script ajoute le dépôt de VirtualFleet à `apt`, installe le paquet, puis lance `vfctl setup`. Pour le lire avant, ouvrez son adresse dans un navigateur. Pour faire la même chose à la main :

```sh
sudo install -d -m 755 /etc/apt/keyrings
sudo curl -fsSL -o /etc/apt/keyrings/virtualfleet.asc https://apt.virtualfleet.fr/virtualfleet.asc
sudo tee /etc/apt/sources.list.d/virtualfleet.sources <<'END'
Types: deb
URIs: https://apt.virtualfleet.fr
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/virtualfleet.asc
END
sudo apt update
sudo apt install virtualfleet
sudo vfctl setup
```

`vfctl setup` pose au plus trois questions :

1. **Installer Docker ?** Il vient du dépôt officiel de Docker : la version de la distribution est trop ancienne pour construire des images sans faille connue.
2. **Installer libvirt et QEMU ?** Ils viennent de votre distribution. Sur Debian 13, cette version de libvirt [ne supprime pas tous les instantanés](backups.md#supprimer-tous-les-instantanés-sur-debian-13).
3. **Ouvrir l'interface à votre réseau ?** Oui est conseillé, pour l'ouvrir depuis vos autres ordinateurs. Si le nœud a une adresse publique, non est conseillé : tout Internet pourrait la joindre.

Il affiche ensuite l'adresse à ouvrir et un code d'installation. La commande se relance sans risque : elle ne demande que ce qui manque, et ne redémarre VirtualFleet que si quelque chose a changé pour lui. `sudo vfctl setup --show` affiche seulement l'adresse et le code, sans rien changer. Sans personne pour répondre, `sudo vfctl setup --yes` prend les réponses conseillées, et `--docker`, `--vms` et `--listen` en imposent d'autres.

## Ouvrir l'interface la première fois

1. Ouvrez l'adresse affichée, comme `https://192.168.1.10:7443`.
2. **Le navigateur affiche un avertissement**, du genre « Votre connexion n'est pas privée ». C'est normal : le certificat vient de votre nœud et non d'une autorité connue des navigateurs. La connexion est bien chiffrée. Pour vérifier que vous parlez au bon nœud, comparez l'empreinte SHA-256 du certificat avec celle que `vfctl setup` a affichée. Puis choisissez « Avancé », « Continuer ».
3. Donnez le code d'installation, et créez le compte administrateur.

L'avertissement revient sur chaque nouvel appareil. Un [domaine avec un certificat reconnu](#ouvrir-linterface-ailleurs) le fait disparaître.

## Mettre deux clés à l'abri

Copiez ces deux fichiers ailleurs que sur le nœud, par exemple dans un gestionnaire de mots de passe :

| Fichier | Sans lui |
| --- | --- |
| `/var/lib/virtualfleet/secret.key` | Les secrets enregistrés dans VirtualFleet sont illisibles |
| `/var/lib/virtualfleet/backup.key` | Les sauvegardes sont illisibles |

## Ouvrir l'interface ailleurs

**Depuis le réseau local.** `sudo vfctl setup --listen=network` l'ouvre à tout le réseau, `--listen=local` au nœud seulement, `--listen=192.168.1.10:7443` sur une seule adresse. Si le pare-feu `ufw` est actif, autorisez le port : `sudo ufw allow from 192.168.1.0/24 to any port 7443 proto tcp`. Ensuite, [la page « Pare-feu »](network.md#le-pare-feu-du-serveur) suffit.

**Depuis un autre ordinateur, sans rien ouvrir.** Un tunnel SSH suffit :

```sh
ssh -L 7443:127.0.0.1:7443 utilisateur@nœud    # puis https://127.0.0.1:7443
```

**De partout, par un réseau privé.** C'est le plus sûr pour y accéder de loin : installez WireGuard ou Tailscale sur le nœud, puis donnez à VirtualFleet l'adresse que le nœud y a. L'interface ne répond alors que là :

```sh
sudo vfctl setup --listen=100.64.0.10:7443    # l'adresse du nœud dans ce réseau
```

**Avec un domaine et un certificat reconnu.** Dans « Réglages », « Accès à l'interface », ou en ligne de commande :

```sh
sudo vfctl settings domain=virtualfleet.exemple.fr tls=auto
```

L'interface partage alors le port 443 avec vos points d'entrée, et ne répond qu'au réseau local, pas aux conteneurs ni aux VM du nœud. L'adresse d'avant marche toujours ([ADR-0028](../adr/0028-domaine-de-l-interface.md)). Si le domaine ne s'ouvre pas chez vous, votre box refuse peut-être qu'un nom public mène à une adresse privée : ajoutez-y une exception pour ce domaine.

Pour choisir les réseaux qui peuvent entrer, par exemple si un relais du réseau local transmet des visites d'Internet, ajoutez-les à `/etc/virtualfleet/environment`, puis lancez `sudo systemctl restart virtualfleet`. Le nœud lui-même entre toujours :

```sh
VF_INTERFACE_NETWORKS=192.168.1.0/24,10.8.0.0/24
```

**Depuis Internet.** « Ouvrir à Internet » au même endroit, ou en ligne de commande :

```sh
sudo vfctl settings internet=on     # internet=off pour refermer
```

**Tout Internet voit alors la page de connexion, et un administrateur qui s'y connecte contrôle toute la machine.** Un VPN reste plus sûr. Ce qu'il faut savoir :

- Chaque compte doit avoir la double authentification sur ce domaine. Activez d'abord la vôtre, dans « Mon compte ».
- Il faut un certificat reconnu, et la box doit envoyer le port 443 au nœud.
- `admin.token`, la première visite et les invitations n'y marchent pas : ils restent sur l'adresse locale.
- Derrière un relais qui cache l'adresse des visiteurs, des essais de connexion ratés bloquent tout le monde pendant 15 minutes. L'adresse locale reste ouverte.

## Utiliser la ligne de commande

Sur le nœud, `sudo vfctl list` marche tout de suite. Pour vous passer de `sudo`, entrez dans le groupe `virtualfleet`, puis ouvrez une nouvelle session. Ce groupe donne tous les droits sur le nœud, comme le groupe `docker` :

```sh
sudo usermod -aG virtualfleet $USER
```

Pour piloter le nœud depuis un autre ordinateur, voir [la ligne de commande à distance](accounts.md#la-ligne-de-commande-à-distance).

## Mettre à jour

L'onglet « Mise à jour » des réglages dit quelle version est installée et si une plus récente est publiée. VirtualFleet ne se met jamais à jour tout seul. Deux façons de l'installer : le bouton « Mettre à jour », ou la commande sur le nœud.

```sh
sudo apt update && sudo apt upgrade
```

Savoir s'il y a une nouvelle version en ligne de commande : `vfctl version --check`.

**De la 1.0 à une version plus récente, relancez d'abord la commande d'installation**, une seule fois : la clé qui signe les paquets a changé avec la 1.1, et `apt` refuse la nouvelle version tant qu'il ne la connaît pas (« Missing key » ou « NO_PUBKEY »). Vos réglages et vos instances ne changent pas. Les clés suivantes arriveront avec les mises à jour.

```sh
curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh
```

Le nœud cherche une nouvelle version une fois par jour : il lit la liste publique d'`apt.virtualfleet.fr`, hébergé par GitHub, sans rien envoyer sur votre installation. GitHub voit seulement l'adresse IP du nœud. Pour ne plus chercher : `vfctl settings update-check=off` ([ADR-0058](../adr/0058-savoir-qu-une-mise-a-jour-existe.md)).

Vos instances continuent de tourner. Les visiteurs de vos points d'entrée attendent quelques secondes, le temps du redémarrage de VirtualFleet. Une connexion qui dure, comme une console ou un gros téléchargement, a 20 secondes pour finir avant d'être coupée.

Avant un changement de format, VirtualFleet copie sa base à côté, dans `/var/lib/virtualfleet/virtualfleet.db.before-…`.

### Avec le bouton

Le bouton « Mettre à jour » apparaît aux administrateurs quand une version plus récente est publiée. Il faut être connecté avec un compte, et redonner son mot de passe, puis un code si la double authentification est active. Les jetons d'API et les routines ne peuvent pas le faire.

1. Le nœud télécharge la nouvelle version et celle qui est installée, depuis `apt.virtualfleet.fr` seulement, et vérifie leur signature.
2. Il installe la nouvelle. La page se reconnecte toute seule et dit comment cela s'est terminé.
3. **Si la nouvelle version ne répond pas au bout de 5 minutes, l'ancienne revient toute seule**, avec la base d'avant la mise à jour. Vos instances ne sont pas touchées.

Pendant ce temps, rien d'autre ne peut être modifié. La mise à jour ne commence pas si une tâche, une sauvegarde, un déploiement ou une routine est en cours, s'il reste moins de 1 Go libre, ou si le paquet est retenu par `apt-mark hold`. Le clic et le résultat sont dans l'audit.

Le bouton n'est pas là si VirtualFleet n'a pas été installé avec son paquet. Le travail est fait par un petit service à part, qui tourne avec `root` et ne sait rien faire d'autre ([ADR-0064](../adr/0064-installer-une-mise-a-jour.md)). S'il s'arrête en route, le nœud finit ou revient en arrière au démarrage suivant. Son journal :

```sh
sudo journalctl -u virtualfleet-update -u virtualfleet-update-recover
```

### Revenir à la version d'avant

Une version qui répond, mais ne vous convient pas, se retire à la main :

```sh
apt list --all-versions virtualfleet
sudo apt install --allow-downgrades virtualfleet=1.0.0
sudo apt-mark hold virtualfleet            # « unhold » pour reprendre les mises à jour
```

Si le journal dit alors que la base est trop récente, remettez la copie faite avant la mise à jour. Une mise à jour en laisse une par changement de format : prenez celle qui porte le plus petit numéro parmi celles de cette mise à jour, `before-0028-…` pour revenir de la 1.4 à la 1.3. Après une mise à jour avec le bouton, il y en a aussi une dans `/var/lib/virtualfleet/updates`, au nom de la date : les trois dernières sont gardées. Ce qui a été changé dans VirtualFleet depuis est perdu, pas vos instances :

```sh
sudo systemctl stop virtualfleet
cd /var/lib/virtualfleet
sudo mkdir recente && sudo mv virtualfleet.db virtualfleet.db-wal virtualfleet.db-shm recente/    # les deux derniers peuvent manquer
sudo cp -a virtualfleet.db.before-0028-… virtualfleet.db    # celle de votre mise à jour
sudo systemctl start virtualfleet
```

## Quand quelque chose ne va pas

```sh
sudo vfctl doctor
```

La commande regarde le système, le service, Docker, libvirt, la virtualisation, le pare-feu, les droits, les ports et la place, puis donne la commande qui corrige chaque manque. Elle ne change rien.

| Marque | Sens |
| --- | --- |
| ✓ | En ordre |
| ? | Impossible à savoir, souvent faute d'être `root` |
| ! | Une partie ne marchera pas |
| ✗ | VirtualFleet ne peut pas travailler |

Le journal du service se lit avec `sudo journalctl -u virtualfleet -n 100`. Le code d'installation n'y est pas : `sudo vfctl setup --show` le donne, tant qu'il n'y a pas de compte.

## Aider le projet

Rien ne quitte votre nœud sans votre décision, dans l'onglet « Partage » des réglages ou en ligne de commande. Aucune fonction n'en dépend.

| Quoi | Quand | Ce qui part |
| --- | --- | --- |
| Statistiques anonymes | Une fois par semaine, si vous l'acceptez. L'interface le demande une seule fois, une semaine après l'installation | La version, le système, le nombre de VM, de conteneurs et d'applications par tranches, les fonctions utilisées |
| Erreurs de VirtualFleet | Quand il y en a une, si vous l'activez | La version, le système, le type d'erreur, l'endroit dans le code. Ni message, ni ligne de journal |
| Un signalement | Quand vous l'envoyez | Ce que vous avez écrit, et les détails que vous avez relus et modifiés |

```sh
vfctl stats show                           # exactement ce qui partirait
vfctl stats on                             # ou off
vfctl report probleme.txt                  # écrit un fichier à relire, puis à envoyer
```

Ni les statistiques ni les erreurs ne contiennent de nom, d'adresse ou d'identifiant : le site les ajoute à ses [totaux publics](https://virtualfleet.fr/statistiques). Dans un signalement, VirtualFleet masque les secrets, les adresses et les noms qu'il reconnaît. **Il peut en oublier : relisez avant d'envoyer.** Les signalements sont effacés au bout de six mois ([ADR-0060](../adr/0060-statistiques-et-rapports.md)).

## Désinstaller

```sh
sudo apt remove virtualfleet               # ou purge, pour retirer aussi /etc/virtualfleet
```

Les VM et les conteneurs restent et tournent toujours. Deux choses s'arrêtent :

- **Les points d'entrée ne répondent plus**, donc vos sites non plus.
- **Le pare-feu des VM ne revient pas** au prochain démarrage du nœud. Une VM que d'autres peuvent joindre devient alors exposée.

`/var/lib/virtualfleet` reste aussi, avec ses clés : réinstaller VirtualFleet reprend tout où vous en étiez. Pour l'effacer pour de bon, avec la seule clé de vos sauvegardes : `sudo rm -r /var/lib/virtualfleet`.

## Ce qui est installé

| Chemin | Rôle |
| --- | --- |
| `/usr/bin/vfctl` | Le programme : le serveur, l'interface web et la ligne de commande |
| `virtualfleet.service` | Le serveur. Il tourne avec le compte `virtualfleet`, pas avec `root` |
| `virtualfleet-firewall.service` | Remet le pare-feu des VM au démarrage, avant elles |
| `virtualfleet-network.service` | Crée ou supprime [un pont du nœud](network.md#un-pont-entre-le-nœud-et-ses-vm), à la demande seulement. Il tourne avec `root`, le temps du changement |
| `virtualfleet-network-recover.service` | Au démarrage, remet le réseau du nœud comme avant si le courant a manqué pendant qu'un pont était gardé |
| `virtualfleet-security.service` | Lit les ports et les règles du pare-feu pour [la page « Sécurité »](monitoring.md#la-sécurité), à la demande seulement. Il tourne avec `root`, et ne peut écrire nulle part |
| `virtualfleet-nodewall.service` | Lit et change [le pare-feu du serveur](network.md#le-pare-feu-du-serveur), à la demande seulement. Il tourne avec `root`, le temps d'un changement et de son essai |
| `virtualfleet-nodewall-load.service` | Au démarrage, remet les règles de pare-feu gardées par VirtualFleet, avant le réseau |
| `virtualfleet-nodewall-recover.service` | Au démarrage, annule un changement du pare-feu que personne n'avait gardé |
| `virtualfleet-update.service` | Installe [une mise à jour](#avec-le-bouton) demandée dans l'interface, et remet l'ancienne version si la nouvelle ne répond pas. Il tourne avec `root`, le temps de la mise à jour |
| `virtualfleet-update-recover.service` | Finit une mise à jour interrompue, ou revient en arrière |
| `/etc/virtualfleet/environment` | L'adresse de l'interface, écrite par `vfctl setup`, et les réseaux qui peuvent l'ouvrir |
| `/var/lib/virtualfleet` | L'état : base, clés, certificat, historique |
| `/var/lib/virtualfleet-update` | L'état de la dernière mise à jour, écrit par `root` seulement |
| `/run/virtualfleet/virtualfleet.sock` | La porte de la ligne de commande |

Le compte `virtualfleet` est membre des groupes `docker` et `libvirt`. Il évite des accidents, mais ne protège pas le nœud de VirtualFleet lui-même : qui commande Docker peut tout faire ([ADR-0044](../adr/0044-installation-et-mises-a-jour.md)).
