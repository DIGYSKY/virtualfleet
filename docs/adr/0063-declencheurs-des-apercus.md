# ADR-0063 — Déclencheurs des aperçus

- **Statut** : Accepté
- **Date** : 2026-12-29
- **Décideur** : Lilyan pour les déclencheurs (ticket 373), la mise à jour à chaque commit et le dernier tag seulement ; Claude par délégation pour le reste
- **Complète** : [ADR-0043](0043-apercus-par-pull-request.md)

## Contexte

Seule une pull request ouverte donnait un aperçu. Certaines équipes travaillent pourtant sans pull request, veulent voir en permanence une branche comme `develop`, essayer une version candidate avant de la publier, ou montrer une seule fois une branche ou un commit.

## Décision

Plusieurs déclencheurs peuvent être actifs à la fois pour une application :

| Déclencheur | Un aperçu est créé pour | Il disparaît |
|---|---|---|
| Pull request, seul actif par défaut | chaque pull request ouverte, sans les brouillons ou avec une étiquette si on le demande | à sa fermeture, ou si elle ne remplit plus la condition |
| Branche | chaque branche qui correspond à un motif, comme `feat/*` | quand la branche est supprimée |
| Tag | la version la plus haute qui correspond à un motif, comme `v*-rc*` | quand un tag plus récent la remplace |
| À la main | la branche, le tag ou le commit demandé | quand quelqu'un le supprime |

- Le nombre d'aperçus, la durée sans commit et le mot de passe sont communs à tous. Un aperçu créé à la main expire donc aussi.
- Les aperçus suivent les commits. Un réglage fait attendre chaque nouveau commit jusqu'à ce que quelqu'un redéploie. Les nouveaux aperçus se créent toujours seuls.
- Une branche qui a une pull request suivie n'a que l'aperçu de celle-ci : quand la pull request s'ouvre, il remplace celui de la branche, bases comprises.
- La branche que l'application suit n'a pas d'aperçu par un motif : elle est déjà en ligne.
- Les motifs sont ceux des tags de déploiement : `*` ne traverse pas `/`.

### Qui choisit

- Un administrateur règle les déclencheurs. Un opérateur peut demander un aperçu à la main.
- Pour un commit, un opérateur ne peut désigner que le dernier d'une branche ou d'un tag, ou un de ceux que l'application suit. Les forges donnent en effet aussi les commits proposés par des inconnus. Un administrateur peut désigner n'importe quel commit, comme pour un déploiement.
- Une pull request venue d'un fork n'a toujours pas d'aperçu, même à la main.

### Noms et adresses

- Une pull request garde son nom et son adresse : `web-pr-12`, `web-12.apercu.exemple.fr`. Les autres prennent une lettre et leur nom réduit : `web-b-develop`, `web-t-…`, `web-c-…`.
- Un nom changé ou coupé par cette réduction reçoit quatre caractères de contrôle, pour que `feat/a` et `feat-a` ne se confondent pas.
- L'API désigne un aperçu par cette clé. Le numéro d'une pull request en est une : les appels d'avant marchent toujours.

## Conséquences

- La date d'un commit vient de la forge, une seule fois par commit. Au-delà de 100 branches pour un motif, VirtualFleet refuse et demande un motif plus précis.
- Un accès à la forge reste nécessaire, même sans pull request.
- Qui peut pousser une branche qui correspond à un motif lance du code sur le nœud sans ouvrir de pull request.
- Changer le domaine des aperçus supprime aussi ceux créés à la main, qui ne reviennent pas.

## Alternatives écartées

- Un aperçu pour chaque commit : ils s'accumuleraient sans que personne les regarde. Le commit choisi à la main répond au besoin.
- Garder un aperçu par tag : seul le dernier est utile, et la création à la main permet d'en garder un autre.
- Un nombre d'aperçus par déclencheur : un réglage de plus, pour une limite qui protège le nœud dans son ensemble.
