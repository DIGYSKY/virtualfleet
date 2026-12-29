# ADR-0062 — Bases de données des aperçus

- **Statut** : Accepté
- **Date** : 2026-12-29
- **Décideur** : Lilyan pour les cinq modes et leurs réglages (ticket 368), Claude par délégation pour le reste
- **Complète** : [ADR-0043](0043-apercus-par-pull-request.md)

## Contexte

Un aperçu n'avait rien de ce que son application utilise par un lien ([ADR-0040](0040-catalogue-d-applications.md)) : sa version s'arrêtait en demandant une valeur pour `DATABASE_URL`. Une base écrite dans un fichier Compose existait bien pour chaque aperçu, mais toujours vide au départ. Selon le projet, on veut pourtant essayer sur des données réelles, sur des données de recette ou sur presque rien.

## Décision

### Cinq modes, un réglage par base

| Mode | Ce que l'aperçu reçoit | À chaque version |
|---|---|---|
| `empty`, par défaut | une base neuve | repart de zéro |
| `production` | une copie des données de l'application | la copie reste |
| `staging` | la base de recette, commune à tous les aperçus | elle reste, et n'est jamais supprimée |
| `staging-copy` | une copie de la base de recette | la copie reste |
| `script` | une base neuve, remplie par un script SQL du dépôt | repart de zéro |

- « Repartir de zéro » se règle pour chaque base, sauf en `staging`, et se demande aussi pour un seul aperçu.
- Seul un administrateur change ces réglages, donc seul un administrateur autorise la copie de la production.
- Une base d'un fichier Compose n'a que les modes `empty`, `production` et `script` : c'est le fichier qui la crée.
- VirtualFleet sait remplir PostgreSQL, MariaDB et MySQL. Les autres services liés, comme Valkey, sont toujours neufs et vides.

### Une application du catalogue pour chaque lien

- `boutique-pr-12-donnees` tient lieu de `donnees` pour l'aperçu 12. Elle vient du même modèle et de la même version, avec ses propres mots de passe, dans le groupe isolé des aperçus. Elle ne se règle pas à la main et disparaît avec l'aperçu.
- Elle est limitée à un demi-vCPU et 512 Mio, et ses services d'appoint à un dixième de vCPU, pour tenir dans la part des aperçus.
- Si les aperçus ont déjà une valeur pour tout ce qu'un lien donne, cette valeur l'emporte et rien n'est créé : c'est le comportement d'avant.

### Copier sans toucher à la source

- La copie passe par `pg_dump` et `pg_restore`, ou `mariadb-dump` et `mariadb`, lancés dans les conteneurs. La source continue de servir. Ses mots de passe restent dans son conteneur, et l'aperçu ne la joint jamais.
- Au-delà de 5 Gio, réglable, ou s'il ne resterait pas 1 Gio sur le disque, la copie est refusée avant de commencer.
- L'ancienne version de l'aperçu est arrêtée pendant la copie, pour ne rien y lire avant le nettoyage.
- Le script de nettoyage est écrit dans les réglages, pas dans le dépôt : une branche ne peut donc pas le retirer. S'il échoue, la copie est vidée.

### La recette n'est la base de personne d'autre

- C'est une application du catalogue du même projet, de même type, dont aucune application ne se sert. VirtualFleet refuse ensuite qu'on la lie ou qu'on la supprime tant que des aperçus l'utilisent. Un aperçu ne peut donc pas écrire dans la production par ce chemin.
- En mode `staging` seulement, le groupe des aperçus peut rejoindre le réseau de cette application, et d'aucune autre.

## Conséquences

- **En mode `production`, qui peut pousser une branche peut lire les données copiées.** L'interface le dit au moment du choix.
- La base d'un fichier Compose repart maintenant de zéro à chaque version de l'aperçu. Auparavant, elle gardait ses données d'un commit à l'autre.
- Chaque aperçu prend plus de place : une base liée ajoute un conteneur et ses volumes.
- En mode `staging`, deux pull requests qui changent le schéma se gênent.

## Alternatives écartées

- Copier les volumes : il faudrait arrêter la production, ou risquer une copie incohérente. Les mots de passe de la production viendraient avec.
- Une base par aperçu dans le même serveur que la production : une requête lourde d'un aperçu la ralentirait.
- Des données masquées automatiquement : VirtualFleet ne peut pas savoir ce qui est personnel.
