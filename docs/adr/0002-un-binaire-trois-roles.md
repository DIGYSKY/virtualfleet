# ADR-0002 — Un binaire, trois rôles, un agent derrière une interface

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Le cahier des charges veut un seul binaire (§7.1) et un découpage serveur/agent dès le POC, pour permettre le multi-nœuds en v2 dans un module propriétaire séparé (§11.7).

## Décision

Un binaire `amiral` : `serve` (serveur et agent local), `agent` (agent seul, v2), et les verbes de la CLI. Le serveur ne parle aux moteurs qu'à travers une interface Go `Agent` (inventaire, application d'un changement, flux d'événements). Cette interface n'échange que des données sérialisables et porte un numéro de version. Au POC, son implémentation est locale, dans le même processus.

## Conséquences

Pas de surcoût réseau au POC. En v2, une implémentation réseau de la même interface suffit pour que le module cluster pilote des agents distants. Il faut tenir la discipline : aucun appel direct du serveur vers un pilote.

## Alternatives écartées

- Deux processus dès le POC : coût en temps sans gain.
- Plugins Go chargés dans le cœur : fragiles, liés à la version exacte de Go, déjà refusés au §11.7.
