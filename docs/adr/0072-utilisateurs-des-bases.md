# ADR-0072 — Utilisateurs et rôles des bases de données

- **Statut** : Accepté ; la fonction et ses limites viennent du ticket 414, validé par Lilyan le 2027-01-01. Les détails marqués « à confirmer » sont choisis par Claude
- **Date** : 2027-01-01
- **Décideur** : Lilyan, et Claude par délégation
- Complète l'[ADR-0040](0040-catalogue-d-applications.md), l'[ADR-0042](0042-secrets-partages.md) et l'[ADR-0065](0065-export-des-bases-avant-une-sauvegarde.md)

## Contexte

Une base du catalogue n'a qu'un utilisateur, qui peut tout faire, et dont toutes les applications partagent le mot de passe. En créer d'autres demandait d'écrire du SQL dans un terminal, et PostgreSQL oublie les tables créées après coup. Un client de base complet n'est pas l'objet de ce choix.

## Décision

### La base fait foi

VirtualFleet ne tient **aucune liste** d'utilisateurs : il lit ceux de la base à chaque fois, y compris ceux qui ont été créés à la main. Il ne garde que les mots de passe qu'il a créés, chacun dans un secret partagé du projet, `<application>.<utilisateur>`. Un secret déjà connu des applications sait dire qui a encore l'ancienne valeur, et le relancer.

### Trois profils, et des rôles

- Lecture, lecture et écriture, propriétaire, sur toute la base. Un rôle porte un profil et le donne à plusieurs utilisateurs ; un rôle n'en contient pas un autre *(à confirmer)*.
- Les droits plus fins donnés à la main sont montrés, et laissés en place.
- **PostgreSQL** : chaque profil est un rôle `virtualfleet_read`, `virtualfleet_write` ou `virtualfleet_owner`. Un **déclencheur d'événements** donne les droits sur ce qui vient d'être créé, quel que soit son auteur. Dès qu'il y a un propriétaire, les objets passent au rôle `virtualfleet_owner` : sans cela, il ne pourrait pas modifier une table faite par un autre. Les fonctions qui s'exécutent avec les droits de leur auteur (`SECURITY DEFINER`) et les objets des extensions ne changent pas de main.
- **MariaDB** : les droits sont donnés sur la base entière, et valent donc d'eux-mêmes pour la suite. Un utilisateur a un seul rôle, car seul son rôle par défaut agit.

### Ce qui ne doit pas fuir

Tout le SQL passe par l'entrée standard d'un programme du conteneur : rien ne se lit dans la liste des processus. La base ne reçoit que ce qu'elle garde d'un mot de passe (vérificateur SCRAM, haché natif de MariaDB), et son journal est coupé pour cette session. Les messages d'erreur sont nettoyés. L'audit, réservé aux administrateurs, garde le nom de l'utilisateur, jamais son mot de passe.

### Changer et supprimer

- L'utilisateur principal et ceux du système ne se modifient pas.
- Désactiver coupe les connexions et refuse les suivantes ; rien d'autre ne change.
- Un nouveau mot de passe va d'abord dans le secret. Les connexions ouvertes continuent *(à confirmer)*.
- Supprimer un utilisateur de PostgreSQL qui possède des objets demande à qui les donner. Dans MariaDB, rien n'appartient à un utilisateur, mais une vue, une fonction, un déclencheur ou un événement peut s'exécuter avec ses droits : VirtualFleet refuse alors, et propose de le désactiver.
- L'utilisateur d'une application reliée ne se supprime pas.

### Relier une application

Une liaison peut nommer un utilisateur, `lea@base`. L'application reçoit son nom et son mot de passe à la place de ceux du principal. Un aperçu garde l'utilisateur principal de sa propre base *(à confirmer)* : les autres n'y existent pas.

### Sauvegarder

L'export d'avant la sauvegarde s'accompagne d'une partie chiffrée avec les utilisateurs, leur profil, leurs rôles et ce que la base garde de leur mot de passe. À la restauration, ceux qui manquent reviennent ; les autres gardent leur mot de passe d'aujourd'hui, comme tout secret ([ADR-0042](0042-secrets-partages.md)). Les droits donnés à la main ne reviennent pas.

## Conséquences

- Une PostgreSQL gérée ainsi a un schéma et trois rôles de plus. Ils ne sont créés qu'au premier utilisateur ajouté.
- **Un propriétaire doit être une personne de confiance** : il peut poser sur une table un déclencheur, qui s'exécutera avec les droits de l'utilisateur principal quand celui-ci y écrira.
- PgBouncer n'a rien à régler : il demande à la base le mot de passe de chaque nouvel utilisateur, et refuse un utilisateur désactivé.
- La base doit être en marche. La recherche de l'interface interroge chacune d'elles quand un administrateur l'ouvre.
- Ni un opérateur, ni un lecteur, ni un agent IA n'y a accès.

## Alternatives écartées

- **Une liste dans VirtualFleet** : elle mentirait dès le premier `CREATE USER` fait à la main.
- **Les privilèges par défaut de PostgreSQL** (`ALTER DEFAULT PRIVILEGES`) : ils ne suivent que les tables d'un seul auteur. Celles d'un autre propriétaire échapperaient à tous.
- **Faire hériter le propriétaire de l'utilisateur principal** : celui des images officielles est superutilisateur. Essayé : l'héritage donne la lecture des hachés de mots de passe et l'écriture de fichiers du conteneur.
- **Choisir soi-même le mot de passe** : VirtualFleet en crée un long, au hasard, et sait le remettre aux applications.
