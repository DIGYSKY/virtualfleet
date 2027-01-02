<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/pictures/logo-dark.svg">
    <img src="docs/pictures/logo-light.svg" alt="VirtualFleet Core" width="480">
  </picture>
</p>

<p align="center">
  <strong>Toute votre flotte, un seul poste de commande.</strong><br>
  Les machines virtuelles et les conteneurs Docker de votre serveur, dans une interface web et une ligne de commande.<br>
  Libre, et installé chez vous.
</p>

<p align="center">
  <a href="https://virtualfleet.fr">Site</a> ·
  <a href="LICENSE">AGPL v3</a> ·
  <a href="docs/fr/installation.md">Installer</a> ·
  <a href="docs/fr/README.md">Documentation</a> ·
  <a href="CHANGELOG.md">Changements</a> ·
  <a href="README.md">English</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/pictures/fr/summary-dark.webp">
  <img src="docs/pictures/fr/summary-light.webp" alt="L'accueil d'un nœud : ce qui est à traiter, les dernières tâches, la charge et qui occupe la mémoire">
</picture>

VirtualFleet Core s'ajoute à une machine Linux que vous utilisez déjà. Il montre ce qui y tourne, n'y touche pas tant que vous ne le demandez pas, et gère le reste : de la machine virtuelle à l'application déployée à chaque commit, avec son domaine et son certificat. C'est un seul programme, et s'il s'arrête, vos machines virtuelles et vos conteneurs continuent.

## Ce qu'il fait

- **Tout voir.** Ce que VirtualFleet Core a créé et ce qui était là avant, sur la même page. Adoptez le reste quand vous voulez.
- **Mettre en ligne.** Points d'entrée en HTTP, HTTPS, TCP et UDP, avec certificats, répartition de charge, réplicas, capacité automatique, domaines et sous-domaines.
- **Déployer.** Depuis un dépôt Git, un fichier Docker Compose ou un catalogue d'applications, avec un retour arrière, et des aperçus des pull requests, des branches et des tags, chacun avec ses propres bases de données.
- **Protéger.** Sauvegardes chiffrées vers un disque, un NAS ou un stockage S3, instantanés, pare-feu du serveur et des machines virtuelles, une page qui dit quoi corriger, secrets partagés, comptes avec rôles, double authentification et audit.
- **Automatiser.** Des scripts qui se lancent à heure fixe, quand quelque chose arrive ou à la demande, des SDK de l'API en cinq langages, et des agents IA qui attendent votre accord pour créer, modifier ou supprimer.
- **Comprendre.** Charge sur un an, visites de vos sites, journaux, consoles, et alertes par e-mail, Discord, Slack, Telegram, ntfy ou webhook.

<table>
  <tr>
    <td width="50%"><img src="docs/pictures/fr/app-light.webp" alt="Une application déployée depuis Git, avec les aperçus de deux pull requests et ses versions"><br><sub>Une application qui suit son dépôt Git, et ses aperçus</sub></td>
    <td width="50%"><img src="docs/pictures/fr/traffic-light.webp" alt="Un point d'entrée HTTPS qui partage ses requêtes entre un conteneur et son réplica"><br><sub>Un point d'entrée, partagé entre un conteneur et son réplica</sub></td>
  </tr>
  <tr>
    <td><img src="docs/pictures/fr/instances-light.webp" alt="Machines virtuelles et conteneurs dans la même liste, par groupe"><br><sub>Machines virtuelles et conteneurs dans la même liste</sub></td>
    <td><img src="docs/pictures/fr/catalog-light.webp" alt="Le catalogue : bases de données, stockage, outils et sécurité"><br><sub>Le catalogue d'applications</sub></td>
  </tr>
</table>

<sub>C'est la vraie interface, avec des données d'exemple.</sub>

## Installer

Sur Debian 13, Ubuntu 24.04 ou Ubuntu 26.04, avec un processeur x86 64 bits :

```sh
curl -fsSL https://apt.virtualfleet.fr/install.sh | sudo sh
```

La commande propose d'installer Docker et libvirt s'ils manquent, puis donne l'adresse de l'interface et le code qui crée le premier compte. Pour lire avant de lancer, ou tout faire à la main : [l'installation](docs/fr/installation.md). Les mises à jour arrivent par `apt`.

## Utiliser

Tout ce que fait l'interface, la ligne de commande le fait aussi :

```sh
sudo vfctl list                     # tout ce qui tourne, géré par VirtualFleet Core ou non
sudo vfctl add ctr api image=nginx:1.29 port=8080:80 mem=256M
sudo vfctl add vm web image=debian-13 vcpu=2 mem=4G disk=20G
sudo vfctl add entrypoint web-in listen=:443 host=exemple.fr target=api
sudo vfctl backup web to=nas        # une fois la destination « nas » ajoutée
sudo vfctl doctor                   # ce qui manque, et comment l'ajouter
```

[La documentation](docs/fr/README.md) dit le reste, avec [toutes les commandes](docs/cli.md) et [l'API](docs/fr/api.md).

## À savoir avant de commencer

- **Un seul nœud.** VirtualFleet Core gère la machine sur laquelle il est installé. Il ne réunit pas plusieurs machines, et ne déplace pas une instance de l'une à l'autre.
- **Il est jeune.** Essayez-le sur une machine que vous pouvez vous permettre de casser, et gardez des sauvegardes ailleurs.
- **Un administrateur contrôle toute la machine**, comme toute personne qui peut utiliser Docker. N'ouvrez pas l'interface à Internet sans [lire ceci](docs/fr/installation.md#ouvrir-linterface-ailleurs).
- **Les sous-domaines se créent chez treize fournisseurs DNS** : OVH, Cloudflare, GoDaddy, Hostinger, IONOS, Hetzner, Gandi, Infomaniak, Scaleway, AWS Route 53, Google Cloud DNS, Azure DNS et DigitalOcean. Seul OVH a été essayé avec un vrai compte à ce jour. Chez un autre fournisseur, créez vous-même l'enregistrement.
- **Des nouveautés n'ont pas encore servi en vrai** : les points d'entrée en UDP avec des visiteurs venus d'Internet, le pont Linux sur une vraie carte réseau, les sauvegardes vers le stockage S3 d'un hébergeur, les déclencheurs des aperçus avec GitHub et GitLab, les alertes vers Telegram et Slack, et le pare-feu sur un serveur loué.
- **Des statistiques ne partent que si un administrateur l'accepte**, et l'interface les montre avant : ni nom, ni adresse, ni identifiant.
- Les dossiers du nœud montés dans un conteneur ne sont pas sauvegardés : la sauvegarde les nomme.
- Il pilote Docker et KVM, mais ni Podman, ni LXC, ni Kubernetes.

## Deux éditions

| | VirtualFleet Core | VirtualFleet Enterprise |
| --- | --- | --- |
| Pour quoi | Tout sur un nœud : ce que décrit cette page | Plusieurs nœuds, et ce dont les entreprises ont besoin : authentification unique, rôles détaillés, audit à exporter |
| Licence | AGPL v3 | Commerciale |
| État | Ce dépôt | Prévue, pas encore disponible |

Enterprise sera faite de programmes séparés, qui parlent à Core par son API publique. Core reste complet sans elle : aucune fonction de Core ne deviendra payante.

## Participer

[Signaler un bug ou une idée](https://github.com/DIGYSKY/virtualfleet/issues/new/choose), [signaler une faille en privé](SECURITY.md#sécurité), [contribuer](CONTRIBUTING.md#contribuer). Pour construire VirtualFleet Core et vous repérer dans le code : [l'architecture](docs/fr/architecture.md).

## Licence

[AGPL v3](LICENSE), sauf les SDK, sous [MIT](sdk/LICENSE) : utilisez-le, étudiez-le, modifiez-le et partagez-le. Qui propose une version modifiée comme service en publie aussi les sources. Ce que VirtualFleet Core embarque garde sa propre licence : la liste vient avec le paquet, dans `/usr/share/doc/virtualfleet/third-party.txt.gz`.
