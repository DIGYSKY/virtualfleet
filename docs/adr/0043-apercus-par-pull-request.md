# ADR-0043 — Aperçus par pull request

- **Statut** : Accepté ; les détails sont à confirmer
- **Date** : 2026-12-24
- **Complété par** : [ADR-0062](0062-bases-des-apercus.md), pour les bases de données et les autres services liés, et [ADR-0063](0063-declencheurs-des-apercus.md), pour les branches, les tags et la création à la main
- **Décideur** : Lilyan pour les forks, le mot de passe et le cadrage du ticket 208, Claude par délégation pour le reste

## Contexte

Relire une pull request demandait de la fusionner, ou de la lancer sur son poste. Amiral sait déjà construire un dépôt ([ADR-0025](0025-deployer-depuis-git.md)), suivre une forge ([ADR-0026](0026-forges-et-declencheurs.md)), créer un sous-domaine ([ADR-0033](0033-domaines-et-sous-domaines.md)) et isoler un groupe ([ADR-0039](0039-groupes.md)). Un aperçu lance pourtant du code que personne n'a encore relu, à une adresse publique.

## Décision

### Une application à part

- Chaque pull request ouverte a sa propre application, `boutique-pr-12`, qu'Amiral crée, met à jour et supprime. Elle a ses versions, son journal et son retour arrière, comme les autres. Elle n'est pas dans la liste du projet : on la trouve sur la page de son application.
- Elle reprend de son application la façon de construire et le port, rien d'autre. Ses réglages ne se changent pas à la main.
- Amiral relit les pull requests chaque minute, ou dès que la forge le prévient. Si la lecture échoue, ou si la liste est trop longue pour être lue en entier, rien n'est supprimé.
- Il faut un accès à la forge et un port. Les applications du catalogue et les scripts `deploy-vm.sh` n'ont pas d'aperçu.
- Une version en production passe avant celle d'un aperçu.

### Ce qu'un aperçu ne touche pas

- **Une pull request venue d'un fork n'a jamais d'aperçu.** Dans le doute, par exemple si son dépôt a disparu, elle compte comme un fork.
- **Un aperçu ne reçoit ni les variables, ni les secrets, ni les volumes de son application.** Les aperçus ont leurs propres variables, chiffrées. S'il en manque une, la version s'arrête et la nomme. Les secrets partagés du projet ([ADR-0042](0042-secrets-partages.md)) comptent parmi ceux de l'application : aucun chemin ne les donne à un aperçu, même si sa branche les demande dans son `Dockerfile`.
- Ses volumes sont vides au départ et disparaissent avec lui.
- Les aperçus d'un projet sont dans un groupe à eux, `boutique-previews`, toujours isolé : ils ne joignent ni le projet, ni les autres. Ensemble, ils ont au plus 4 vCPU et 4 Gio. Un conteneur sans limite écrite a un demi-vCPU et 512 Mio.
- Un fichier Compose n'a aucun des droits accordés au projet : celui qui pousse une branche les aurait aussi.
- Dans un projet qui a sa propre VM, les aperçus tournent dans cette VM.

### Adresse, certificat et mot de passe

- L'adresse est `https://boutique-12.apercu.exemple.fr`. `apercu.exemple.fr` doit être sous un domaine géré par Amiral. L'aperçu la lit dans `AMIRAL_URL`.
- Un seul enregistrement `*.apercu.exemple.fr` et un seul certificat servent à tous, par DNS-01. Une adresse par aperçu aurait vite atteint les limites de Let's Encrypt, et chaque nom serait devenu public dans les journaux de certificats.
- **Un mot de passe par projet ouvre ses aperçus**, et rien d'autre. Le proxy le demande avant de transmettre quoi que ce soit, le retient 7 jours dans un cookie et ne donne pas ce cookie à l'application. Dix essais par minute et par adresse, au plus.
- Un opérateur peut lire ce mot de passe, un administrateur peut le changer. Le changer ferme les accès déjà ouverts.

### Combien et jusqu'à quand

- Trois aperçus à la fois par application, retirés après 7 jours sans commit. Les deux se règlent, jusqu'à 20 aperçus et 90 jours.
- Quand la place manque, un aperçu en ligne n'est pas remplacé. Dès qu'une place se libère, la pull request modifiée en dernier passe d'abord.
- Un aperçu retiré à la main ou par son âge revient au commit suivant, ou sur demande.

### La forge

- Amiral reste en lecture seule : il n'écrit pas l'adresse dans la pull request.
- La GitHub App a déjà le droit de lire les pull requests ([ADR-0026](0026-forges-et-declencheurs.md)). Amiral ne demande un jeton avec ce droit que pour les lister : si quelqu'un le retire à l'App, l'accès au code continue. Un jeton de Gitea ou de GitLab doit pouvoir lire les pull requests.

## Conséquences

- Une branche du dépôt lance du code sur le nœud : le droit d'y pousser donne celui d'essayer un conteneur isolé, avec Internet.
- Les aperçus d'un même projet se partagent un réseau : ils peuvent se joindre entre eux.
- Un webhook ou une API d'un aperçu demande aussi le mot de passe : un service extérieur ne peut pas l'appeler.
- Changer le domaine des aperçus supprime ceux qui sont en ligne et les refait.
- Aucun mot de passe n'était proposé pour les points d'entrée ordinaires : l'[ADR-0056](0056-proteger-un-point-d-entree.md) l'ajoute.

## Alternatives écartées

- Un aperçu pour les forks après l'accord de quelqu'un : une approbation vaut pour un commit, et le suivant peut être tout autre. À revoir si un projet reçoit des contributions extérieures.
- Reprendre les variables de production en les masquant : une page d'erreur suffit à les montrer.
- Un certificat par aperçu.
- Commenter l'adresse dans la pull request : il faudrait un accès en écriture à la forge.
