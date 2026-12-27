# ADR-0006 — Pilote Docker avec le SDK officiel moby

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Il faut piloter un Docker Engine existant, avec ses conteneurs et projets Compose déjà en place.

## Décision

Le pilote Docker utilise `github.com/moby/moby/client` et les types de `github.com/moby/moby/api`, modules publiés à part depuis Docker 29. Négociation automatique de la version d'API avec le démon. Les ressources créées par Amiral portent les étiquettes `amiral.managed=true`, `amiral.id=<uuid>` et `amiral.group=<groupe>`. Les projets Compose existants sont reconnus par l'étiquette `com.docker.compose.project`. Les événements Docker alimentent l'agent.

## Conséquences

On suit le client maintenu par Docker. Ces modules sont encore en version 0.x : on fixe la version et on lit les notes à chaque montée.

## Alternatives écartées

- `github.com/docker/docker/client` : figé en v28.
- Un client HTTP maison sur la socket : beaucoup de types à réécrire.
