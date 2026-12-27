# ADR-0008 — Ressources gérées marquées, externes en lecture seule

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Amiral se greffe sur des machines qui tournent déjà. Une erreur pourrait par exemple faire sortir de son VPN une pile qui en dépend. Le cahier des charges exige que les instances externes restent en lecture seule (EF-31) et qu'aucune ne soit modifiée au POC (critère d'acceptation 6).

## Décision

Une ressource est **gérée** seulement si elle porte le marqueur d'Amiral (étiquettes Docker `amiral.*`, ou élément `<metadata>` dans l'espace de noms `urn:amiral:metadata:1` pour libvirt) **et** si son identifiant est connu de la base. Tout le reste est **externe**. Une ressource marquée mais inconnue de la base est **orpheline**, traitée comme externe.

Deux gardes :

1. Les fonctions d'écriture des pilotes n'acceptent qu'un type `Managed` que seul l'état sait fabriquer.
2. Chaque pilote relit le marqueur juste avant d'écrire, et refuse sinon.

## Conséquences

Une erreur de logique ailleurs ne peut pas toucher l'existant. Un test d'intégration vérifie qu'aucun appel d'écriture n'atteint une ressource externe. L'adoption (v1) passera par une opération dédiée qui pose le marqueur.
