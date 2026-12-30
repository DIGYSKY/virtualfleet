# ADR-0058 — Savoir qu'une mise à jour existe

- **Statut** : Proposé, complète [0044](0044-installation-et-mises-a-jour.md) ; « ne l'installe pas » est remplacé par [0064](0064-installer-une-mise-a-jour.md)
- **Date** : 2026-12-28
- **Décideur** : Lilyan pour l'onglet ; Claude par délégation pour le reste, à confirmer

## Contexte

Rien ne disait quelle version tournait, ni qu'une nouvelle était sortie. Une correction de sécurité pouvait attendre longtemps sur un nœud que personne ne met à jour.

## Décision

- **VirtualFleet annonce la mise à jour, et ne l'installe pas.** L'onglet « Mise à jour » donne la commande `apt`. L'installer lui-même demanderait de donner au service le droit d'installer des paquets, donc `root`.
- **Le nœud lit la liste du dépôt `apt`**, celle que lira la commande proposée : l'annonce et l'installation ne peuvent pas se contredire.
- **Une fois par jour, activé par défaut**, et toutes les 6 heures après un échec. Un réglage l'arrête ; le bouton « Vérifier maintenant » marche toujours.
- **Rien n'est dit de l'installation** : ni version, ni identifiant. L'hébergeur voit l'adresse IP du nœud.
- **Une version qui n'a pas la forme d'une version publiée n'est pas comparée** : elle porte le nom d'un commit, et rien ne dit si elle est plus ancienne. L'onglet propose alors la commande d'installation, avec un avertissement.
- **Une pastille sur « Réglages »**, pour les administrateurs seulement : ni alerte, ni notification.

## Conséquences

- Sans Internet, l'onglet garde la dernière version connue et dit pourquoi il n'a pas pu lire la liste.
- La liste n'est protégée que par HTTPS. Une fausse liste ferait annoncer une version, pas l'installer : `apt` vérifie la signature.

## Alternatives écartées

- L'API de GitHub : limitée à 60 requêtes par heure et par adresse, et elle peut annoncer une version avant qu'`apt` ne la propose.
- Désactivé par défaut : ceux qui en ont le plus besoin ne sauraient pas que le réglage existe.
