# ADR-0013 — Bibliothèques de l'interface web

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

L'[ADR-0012](0012-interface-web-v1-react.md) retient React, TypeScript, Vite et Tailwind, et laisse ouverts les composants, le routage, le cache de données et les graphiques. Les maquettes fixent un style propre à Amiral et le niveau WCAG 2.2 AA.

## Décision

- **Composants** : [Base UI](https://base-ui.com) (MIT) pour le comportement des listes, fenêtres, menus, onglets et notifications. Il ne donne aucun style. L'apparence est dans `web/src/components`, les valeurs dans `web/src/styles/tokens.css`.
- **Catalogue** : Storybook. Chaque composant y a ses exemples, qui servent aussi de tests : axe les contrôle en thème clair et en thème sombre.
- **Icônes** : Lucide (ISC). Les états d'une instance ont leurs propres formes.
- **Polices** : Archivo et JetBrains Mono (OFL), servies par Amiral. Rien n'est chargé depuis Internet.
- **Routage et données** : TanStack Router et TanStack Query (MIT), avec un client généré depuis `api/openapi.yaml`. Ils arrivent avec le socle de l'application.
- **Outils** : pnpm, Biome pour le format et l'analyse, Vitest dans un vrai Chromium.

Les graphiques seront choisis avec les premières mesures, que l'API ne fournit pas encore.

## Conséquences

- Les composants sont à nous : plus de code qu'avec une bibliothèque déjà stylée, mais fidèle aux maquettes.
- Base UI insère quelques balises `<style>`. La politique de sécurité (CSP) du serveur demandera un `CSPProvider`.
- axe ne trouve pas tous les défauts d'accessibilité : un essai au clavier et au lecteur d'écran reste nécessaire.
- La CI télécharge une image avec Chromium. Sa version doit suivre celle de `playwright` dans `web/package.json`.

## Alternatives écartées

- Radix : toujours maintenu et proche de Base UI. Base UI couvre en plus la liste filtrable, le curseur et les notifications dans un seul paquet.
- React Aria : très complet, mais plus de code pour chaque composant.
- shadcn/ui : des composants copiés dans le dépôt avec leur style, à refaire presque entièrement pour suivre les maquettes.
- MUI, Mantine : un style à défaire.
