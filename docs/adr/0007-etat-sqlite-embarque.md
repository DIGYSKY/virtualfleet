# ADR-0007 — État dans SQLite embarqué

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Amiral doit garder l'état voulu, les opérations en cours, puis en v1 les utilisateurs et l'audit, sur un seul nœud et sans service à installer à côté (question Q4 du cahier des charges).

## Décision

Une base SQLite par nœud, `/var/lib/amiral/amiral.db`, ouverte en mode WAL avec un seul écrivain, par le pilote Go pur `modernc.org/sqlite`. Migrations SQL embarquées dans le binaire et appliquées au démarrage par un petit migrateur maison. L'unicité des noms (N-01) est aussi une contrainte `UNIQUE` en base. La sauvegarde de la v1 (ENF-12) s'appuiera sur `VACUUM INTO`.

## Conséquences

Requêtes et contraintes dès le POC, et un fichier qu'on peut ouvrir avec l'outil `sqlite3` pour déboguer. La réplication de l'état en v2 est hors du cœur et fera l'objet d'un autre ADR.

## Alternatives écartées

- `bbolt` : clé-valeur, requêtes et audit à écrire à la main.
- `mattn/go-sqlite3` : cgo.
- PostgreSQL : un service de plus.
