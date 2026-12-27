# ADR-0011 — Interface web du POC en htmx

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Le POC demande seulement une liste des instances avec démarrer et arrêter (EF-80), et c'est la première chose coupée si le temps manque. Le choix du framework de la v1 reste ouvert (Q3).

## Décision

Pages rendues par le serveur avec `html/template` et `htmx`, embarquées dans le binaire par `go:embed`. Les pages appellent l'API par le client Go généré, comme la CLI. Rafraîchissement de l'état par SSE.

## Conséquences

Ni Node ni étape de build au POC, et tout reste en Go. Le choix est revu au bilan du POC, avant la console VM, le shell et les journaux en direct (EF-83 à EF-85). htmx reste possible en v1 (noVNC et xterm.js s'intègrent sans framework), mais ce n'est pas acquis.

## Alternatives écartées pour le POC

SvelteKit ou React : plus confortables pour une grosse interface, mais une chaîne Node à maintenir dès maintenant.
