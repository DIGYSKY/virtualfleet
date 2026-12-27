# ADR-0019 — Un jeton d'API n'admet personne

- **Statut** : Accepté, complète l'[ADR-0018](0018-comptes-et-audit.md)
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Une seconde relecture de sécurité de l'ADR-0018 a montré qu'un jeton d'API au rôle `admin` pouvait survivre à sa fin. Il pouvait créer un jeton sans expiration, ou refaire le lien d'invitation d'un compte et en choisir le mot de passe. Le révoquer ne suffisait donc plus à reprendre la main après une fuite.

## Décision

- Un jeton d'API ne peut ni créer, ni changer, ni supprimer un compte ou un jeton, quel que soit son rôle. Il peut les lister.
- Ces actions demandent un compte connecté, `admin.token` ou la socket du nœud.
- Un mot de passe correct qui n'est pas suivi d'un code dans les 5 minutes figure au journal d'audit : quelqu'un d'autre le connaît peut-être.
- Une clé de double authentification sans premier code expire après 30 minutes.
- `secret.key` n'est créé que si rien n'est encore chiffré : une clé neuve ne peut pas prendre la place de la bonne dans une sauvegarde.

## Conséquences

- Révoquer un jeton suffit à fermer l'accès qu'il donnait.
- Un script qui gère des comptes doit tourner sur le nœud, ou avec `admin.token`.

## Alternatives écartées

- Limiter la fin des jetons enfants à celle du parent, et les révoquer avec lui : plus de règles à expliquer, et l'invitation d'un compte resterait possible.
