# ADR-0010 — CLI avec cobra, verbe d'abord

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

La syntaxe est fixée au §4.2 du cahier des charges : `amiral <verbe> [<type>] <nom> [clé=valeur ...]`, avec des codes de sortie documentés et la complétion shell.

## Décision

`github.com/spf13/cobra`, une commande par verbe. Le type est un argument : il est obligatoire pour `add` et facultatif ailleurs, puisque les noms sont uniques. Un analyseur commun lit `clé=valeur` et les unités (C-01). Une table unique fait correspondre les erreurs de l'API aux codes de sortie (C-03 : 409 → 3, 404 → 4, 403 → 5). Sortie texte, ou `--output json|yaml`. La CLI passe par la socket Unix quand elle tourne sur le nœud, sinon par HTTPS avec le jeton de `~/.config/amiral/config.toml`.

## Conséquences

Complétion bash, zsh et fish générée par cobra. La CLI ne contient aucune logique métier (C-07).
