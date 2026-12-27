# ADR-0004 — API REST décrite d'abord en OpenAPI

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

La CLI et l'interface web sont deux clients de la même API publique (C-07, §7.1), qui sera aussi celle des modules propriétaires. Le contrat doit rester stable et versionné (`/api/v1`).

## Décision

Le contrat est écrit à la main dans `api/openapi.yaml` (OpenAPI 3.0). `oapi-codegen` en génère l'interface serveur sur `net/http` standard et un client Go, utilisé par la CLI et par le web. Les opérations longues renvoient 202 et un identifiant d'opération. Les événements passent en SSE (`GET /api/v1/events`). WebSocket est réservé à la console et au shell (v1). Les erreurs suivent un format unique (`code`, `message`, `details`).

## Conséquences

Un changement d'API se voit dans un seul fichier relu. La parité CLI/web est garantie par construction. Il faut régénérer le code après chaque changement du contrat, ce que la CI vérifie.

## Alternatives écartées

- Contrat déduit du code (`huma`) : plus rapide au début, mais le contrat n'est plus relu en tant que tel.
- gRPC pour l'API publique : peu commode pour un navigateur et pour `curl`.
