# ADR-0026 — Accès aux forges et mises à jour automatiques

- **Statut** : Accepté ; le cadre a été choisi par Lilyan, les détails sont à confirmer
- **Date** : 2026-12-23
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

L'[ADR-0025](0025-deployer-depuis-git.md) déploie un dépôt public, à la demande. Il faut aussi ouvrir les dépôts privés de GitHub, Gitea et GitLab, choisir parmi ceux d'un compte entier, et déployer sans intervention à chaque commit, tag ou release (ticket 186).

## Décision

**Un accès** porte un nom et ouvre les dépôts d'un compte sur une forge. Une application dit lequel elle utilise. Il en existe deux sortes :

- un **jeton** créé sur la forge, limité à la lecture. Il est essayé avant d'être gardé ;
- une **GitHub App**, créée depuis l'interface web. GitHub remet à Amiral une clé, dont il tire des jetons d'une heure qui ne lisent que le contenu des dépôts choisis.

Le jeton et la clé sont chiffrés avec `secret.key` et ne ressortent pas de l'API. Amiral ne les envoie qu'à l'adresse de leur forge : un dépôt d'un autre serveur est refusé, et une redirection n'est pas suivie.

**Un compte entier** se déploie en choisissant ses dépôts dans une liste. Chacun devient une application. Un dépôt créé plus tard n'est pas ajouté de lui-même.

**Le déclencheur** se choisit par application :

| Déclencheur | Nouvelle version |
| --- | --- |
| `commit` (par défaut) | Le dernier commit de la branche |
| `tag` | Le tag au numéro le plus haut |
| `release` | La release publiée au numéro le plus haut. Il faut un accès à la forge |
| `manual` | Aucune sans demande |

Un modèle comme `v*` limite les tags et les releases. Une préversion (`v2.0-rc1`) ne compte que si le modèle contient un tiret.

**Amiral regarde les dépôts chaque minute.** Il n'a donc pas besoin d'être joignable depuis Internet. Un webhook facultatif évite d'attendre : son adresse secrète demande seulement à Amiral de regarder. Ce que la forge envoie n'est pas lu.

**L'accord.** Une application peut demander un accord avant chaque version. La nouvelle version attend alors, une alerte l'annonce, et un opérateur la déploie.

**Le retour arrière met les mises à jour en pause**, sans quoi la version quittée reviendrait à la minute suivante. À la reprise, seule une version plus récente est déployée.

**Un dépôt illisible** depuis dix minutes ouvre une alerte. L'application en ligne n'est pas touchée.

## Conséquences

- Qui peut pousser sur la branche suivie, ou créer un tag, met du code en ligne sans autre contrôle, sauf si l'accord est demandé.
- Un accès ouvre tous les dépôts de son jeton. Mieux vaut un jeton par usage, avec le moins de dépôts possible.
- Retirer un accès d'Amiral ne supprime ni le jeton ni la GitHub App sur la forge.
- La page web peut envoyer un formulaire à `https://github.com`, et nulle part ailleurs : GitHub ne crée une App que de cette façon.
- La GitHub App demande aussi la lecture des pull requests, pour les aperçus ([ADR-0043](0043-apercus-par-pull-request.md)) : ajouté plus tard, ce droit devrait être accepté de nouveau par chaque compte. Seuls les jetons qui les listent le demandent.
- La création d'une GitHub App n'a pas encore été essayée avec le vrai GitHub.

## Alternatives écartées

- N'utiliser que des webhooks : le nœud devrait être joignable, et un appel perdu laisserait une version en retard.
- Une clé SSH par dépôt : une étape de plus à chaque dépôt, sans accès à la liste ni aux releases.
- Une application OAuth commune à tous les Amiral : il faudrait un service central qui garde un secret.
- Ajouter seuls les nouveaux dépôts d'un compte : un dépôt d'essai se retrouverait en ligne.
