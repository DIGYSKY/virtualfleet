# ADR-0048 — Langue par défaut de l'interface

- **Statut** : Accepté
- **Date** : 2026-12-27
- **Décideur** : Lilyan, sur proposition de Claude

## Contexte

Question Q8 du cahier des charges (ticket 101). L'hypothèse de travail était : anglais par défaut, français disponible. L'interface existe dans les deux langues depuis le début de la v1.

## Décision

- **L'interface web suit le navigateur** : français s'il est en français, anglais pour toutes les autres langues.
- **Le choix fait dans l'interface l'emporte**, et ce navigateur le garde.
- **La commande `vfctl`, l'API et les messages du serveur restent en anglais** : ils servent dans des scripts, et une même erreur doit se chercher avec les mêmes mots partout.

## Conséquences

- Personne n'a de réglage à faire à la première visite.
- Le détail d'une erreur venue du serveur s'affiche en anglais, même dans l'interface en français.
- Une langue de plus demande un fichier de textes et une ligne dans le choix de départ.

## Alternatives écartées

- Anglais pour tout le monde au départ : un geste de plus pour les francophones, sans rien apporter aux autres.
- Une langue réglée pour tout le nœud : deux personnes peuvent ne pas lire la même.
