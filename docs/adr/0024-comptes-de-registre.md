# ADR-0024 — Comptes des registres d'images

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Amiral ne téléchargeait que des images publiques. Une image privée, sur Docker Hub, GHCR ou une forge Gitea, demande un compte (ticket 202). Le déploiement depuis Git en aura besoin aussi, dès qu'une construction part d'une image privée.

## Décision

- **Un compte par registre**, désigné par son adresse (`ghcr.io`, `git.exemple.fr:5000`, `docker.io` pour Docker Hub).
- **Rien à choisir à la création.** Le registre se lit dans le nom de l'image, et son compte est utilisé partout : créer, remplacer, cloner, répliquer, télécharger à l'avance, chercher une mise à jour. L'interface dit sous le champ « Image » quel compte servira. La maquette proposait un champ à part : avec un seul compte par registre, il n'aurait eu qu'une réponse possible.
- **Vérifié avant d'être gardé** : Docker se connecte au registre. Un mauvais mot de passe se voit tout de suite, pas au prochain téléchargement.
- **Chiffré** avec `secret.key` ([ADR-0018](0018-comptes-et-audit.md)). Le mot de passe ne ressort jamais de l'API, et n'entre dans aucun journal. En ligne de commande, il se lit dans un fichier, jamais dans les arguments.
- **Réservé à l'administrateur**, lecture comprise.
- Le serveur confie les comptes au nœud au démarrage et à chaque changement, comme il le fait pour les points d'entrée. L'agent les garde en mémoire.
- Un compte n'accompagne que les images de son registre : il ne part jamais vers un autre.

## Conséquences

- Tous les conteneurs du nœud profitent du compte : un administrateur qui crée une instance peut prendre toute image que ce compte peut lire. Mieux vaut un jeton limité à la lecture.
- Une instance imbriquée ([ADR-0023](0023-instances-imbriquees.md)) reçoit le compte au moment où son propre Docker télécharge une image de ce registre. Qui est `root` dans cette VM ou ce conteneur peut alors le lire.
- Un compte expiré bloque aussi les images publiques de son registre, comme avec `docker login`. Le message d'erreur le nomme.
- Retirer un compte n'arrête rien : les images déjà là restent.
- Les comptes de `docker login` sur le nœud ne sont pas repris : ils appartiennent à un utilisateur Linux.

## Alternatives écartées

- Plusieurs comptes par registre, choisis pour chaque instance : utile avec des équipes séparées, qu'Amiral n'a pas encore. Un champ facultatif pourra s'ajouter sans rien casser.
- Garder le compte dans les paramètres de l'instance : un changement de mot de passe demanderait de modifier chaque instance.
- Lire `~/.docker/config.json` : le mot de passe y est souvent en clair, et le fichier dépend de l'utilisateur.
