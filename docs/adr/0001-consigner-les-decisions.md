# ADR-0001 — Consigner les décisions d'architecture

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Amiral sera publié en open source et développé sur plusieurs années, souvent à plusieurs semaines d'intervalle. Les raisons d'un choix se perdent plus vite que le code.

## Décision

Chaque décision qui engage l'architecture fait l'objet d'un ADR au format MADR allégé (Contexte, Décision, Conséquences, Alternatives), numéroté, dans `docs/adr/`. Statuts : Proposé, Accepté, Remplacé par ADR-NNNN. Un ADR accepté ne se réécrit pas : on en ajoute un nouveau qui le remplace. Les ADR sont rédigés en français et seront traduits en anglais à la publication du cœur.

## Conséquences

Un ADR par changement de cap, relu avant fusion. Chaque ADR a un ticket étiqueté `decision` qui pointe vers son fichier.
