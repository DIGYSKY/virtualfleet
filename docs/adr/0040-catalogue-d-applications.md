# ADR-0040 — Catalogue d'applications

- **Statut** : Accepté
- **Date** : 2026-12-24
- **Décideur** : Lilyan pour les applications, les mises à jour et la lecture des mots de passe, Claude par délégation pour le reste

## Contexte

Installer une application courante demandait d'écrire un fichier Compose, d'inventer ses mots de passe et de les recopier dans l'application qui s'en sert. Une application Compose a aussi son propre réseau ([ADR-0027](0027-docker-compose.md)) : un site ne pouvait pas joindre la base d'une autre application du même projet.

## Décision

### Les modèles

- Au départ : PostgreSQL avec PgBouncer en option, MariaDB, Valkey, Garage (stockage S3), Nextcloud, Gitea, Vaultwarden et Uptime Kuma.
- Un modèle est un fichier Compose, lu comme ceux des dépôts, et une fiche : ce qu'il demande, les mots de passe à créer, ce qu'il donne aux autres applications.
- **Les modèles sont dans le binaire.** Une nouvelle version d'Amiral apporte celles des applications. Rien n'est téléchargé en dehors des images.
- Chaque version est écrite en entier, jamais `latest`.
- Une application installée est une application de son projet : versions, journal, retour arrière, points d'entrée et groupe marchent comme pour un dépôt.

### Réponses et mots de passe

- Amiral crée les mots de passe et les garde chiffrés. Seul un administrateur les lit, et chaque lecture est dans le journal d'audit.
- Certaines réponses ne comptent qu'au premier démarrage (le nom d'une base, un compte) : elles ne se changent plus ensuite.
- Une installation est refusée si un volume du même nom existe déjà : ses données ne s'ouvriraient pas avec les nouveaux mots de passe.
- Changer le domaine se fait sur le point d'entrée. L'application prend la nouvelle adresse au déploiement suivant.

### Relier deux applications

- Une application d'un dépôt se relie à une application du catalogue du même projet. Elle rejoint son réseau et reçoit ses variables, comme `DATABASE_URL`. L'adresse est le nom de l'application.
- La liaison va dans un sens : les variables ne vont que de l'application du catalogue vers l'autre.
- Un préfixe distingue deux applications qui donnent les mêmes noms.
- Une liaison compte à partir de la version suivante. Une application reliée ne se supprime pas tant qu'une autre s'en sert.
- Un script `deploy-vm.sh` ne se relie pas : une VM n'est pas sur un réseau de Docker.

### Mises à jour

- Amiral signale une nouvelle version et ne l'installe jamais seul.
- **Les données sont sauvegardées avant** ([ADR-0035](0035-sauvegardes.md)), et cette sauvegarde est gardée 30 jours. Si elle échoue, rien ne change. Continuer sans sauvegarde est un choix explicite.
- Une version majeure ne se propose que si l'application sait la passer, une à la fois. PostgreSQL et MariaDB restent sur celle de leur installation : la changer demande de convertir ou d'exporter les données.
- Redéployer garde la version en ligne.
- Le retour arrière reste dans la même version majeure. Au-delà, il faut restaurer la sauvegarde.

## Conséquences

- Une faille corrigée dans une application attend une nouvelle version d'Amiral.
- L'application s'arrête pendant sa sauvegarde et son changement de version.
- Les applications reliées à une même base sont sur son réseau : elles peuvent aussi se joindre entre elles.
- Sans destination de sauvegarde, une mise à jour demande d'accepter de s'en passer.

## Alternatives écartées

- Un catalogue en ligne : il faudrait le signer, l'héberger et faire confiance à ce qu'il installe.
- MinIO, SeaweedFS et RustFS pour le S3 : la comparaison est dans le cadrage du ticket 209. Lilyan a choisi Garage.
- PgBouncer en application à part : il n'a de sens que devant une base, avec ses comptes.
- Un réseau commun à tout le projet : chaque application joindrait toutes les bases, même sans s'en servir.
- Mettre à jour automatiquement : une version peut casser des données pendant que personne ne regarde.
