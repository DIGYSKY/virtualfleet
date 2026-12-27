# ADR-0012 — Interface web de la v1 en React

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

L'interface htmx du POC ([ADR-0011](0011-interface-web-poc-htmx.md)) répond bien et suffit au POC. La v1 demande une interface moderne et fluide, avec la parité avec la CLI, un tableau de bord, la console des VM, un shell et des journaux en direct (EF-81 à EF-87). Une étape de conception avec Claude Design la précède. Cet ADR répond à la question Q3 du cahier des charges.

## Décision

Une application monopage en React et TypeScript, construite par Vite, avec Tailwind pour les styles. Les fichiers construits sont embarqués dans le binaire par `go:embed`. La console des VM utilise noVNC et le shell xterm.js.

Cet ADR prend le relais de l'ADR-0011 pour la v1. L'ADR-0011 reste valable pour l'interface du POC, jusqu'à son remplacement.

Deux raisons :

- La synchronisation d'un système de design entre un dépôt et Claude Design (`/design-sync`) [part de composants React](https://support.claude.com/en/articles/14604397-set-up-your-design-system-in-claude-design). [Svelte n'est pas accepté](https://wmedia.es/en/tips/claude-code-design-sync-your-components) à ce jour.
- Le choix de composants prêts est large : tableaux, formulaires, graphiques.

## Conséquences

- Pas de rendu côté serveur ni de React Server Components : Node sert à construire l'interface, jamais sur le serveur d'Amiral.
- Une chaîne Node à maintenir pour le build et la CI, avec ses dépendances à analyser (ENF-05).
- L'API `/api/v1` devra accepter une authentification par session. Elle n'accepte aujourd'hui que le jeton d'administration.
- Un poids de base plus élevé : 68 Ko compressés contre 15 Ko avec Svelte, mesurés sur une petite liste compilée avec Vite.
- Plus de code à écrire pour que l'affichage en temps réel reste rapide.
- Restent à choisir : la bibliothèque de composants, le routage, le cache de données et les graphiques.

## Alternatives écartées

- Svelte : plus léger et plus simple pour le temps réel, mais ses composants ne se synchronisent pas avec Claude Design. On pourrait seulement reprendre les maquettes à la main ou par leur lien.
- Garder htmx : ni Node ni build, mais trop limité pour l'interface voulue en v1.
