# ADR-0032 — Scripts exécutés à la création d'une VM

- **Statut** : Accepté ; le besoin est de Lilyan, les détails sont à confirmer
- **Date** : 2026-12-23
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Préparer une VM demande souvent les mêmes gestes : installer Docker, régler SSH, activer les mises à jour. Lilyan veut enregistrer des scripts dans Amiral et en cocher un ou plusieurs en créant une VM (ticket 231). Le champ `cloud-config` le permet presque, mais il ne se réutilise pas, ne demande pas de valeurs, et rien ne dit si ses commandes ont réussi.

Amiral sait déjà exécuter un script une seule fois dans une VM neuve et en suivre le journal ([ADR-0030](0030-deployer-un-script-dans-une-vm.md)).

## Décision

**Le même exécuteur sert aux deux.** Un script de la bibliothèque passe par le port virtio-serial, comme un `deploy-vm.sh` : rien à ouvrir sur le réseau, ni compte SSH, ni clé. Il s'exécute en root, après cloud-init, et s'arrête au bout d'une heure comme les autres.

**Les valeurs à remplir se déclarent en tête du script**, dans des commentaires, comme les ressources d'un `deploy-vm.sh` :

```sh
# amiral-input DOMAIN: le domaine du site
# amiral-input PORT=8080: le port d'écoute
# amiral-secret TOKEN: ouvre le compte
```

Une valeur est obligatoire, sauf si `=` suit son nom. Le script les reçoit dans des variables d'environnement. Deux scripts qui demandent le même nom partagent sa valeur.

**Les scripts s'exécutent dans l'ordre choisi, et le premier échec arrête la suite.** La VM reste, avec une alerte et le journal du script. « Relancer » reprend à celui qui a échoué ; ceux qui ont réussi ne recommencent pas. La création est terminée dès que la VM a démarré : les scripts ont leur propre suivi.

**Une VM garde sa copie de chaque script** jusqu'à ce qu'il réussisse. Modifier ou supprimer un script dans la bibliothèque ne change donc pas ce qu'une VM relancera.

**Seul un administrateur lit et écrit les scripts**, puisqu'ils s'exécutent en root et que lui seul crée des VM. Un opérateur peut relancer ceux qu'un administrateur a choisis, et tout le monde lit leur journal.

**Les textes et les valeurs sont chiffrés dans l'état.** Les secrets sont masqués dans le journal. Une fois le script réussi, sa copie et ses valeurs sont effacées.

## Conséquences

- Il faut une image toute prête, avec cloud-init et Python 3 : ni image ISO, ni disque existant, ni démarrage par le réseau.
- Une VM qui existe déjà ne peut pas recevoir de script. Un clone ne les exécute pas : son disque les contient déjà.
- Un script relancé repart de son début, dans une VM où il a déjà travaillé en partie. Il vaut mieux l'écrire pour qu'il le supporte.
- Le masquage d'un secret cherche sa valeur telle quelle. Un script qui l'encode avant de l'écrire le montre.
- Les trois modèles de l'interface (Docker, SSH par clé seulement, mises à jour automatiques) sont de simples textes de départ. Amiral ne les met pas à jour une fois enregistrés.

## Alternatives écartées

- Ajouter les scripts à cloud-init : pas de journal par script, pas de reprise, et les secrets resteraient dans l'ISO de configuration de la VM.
- Passer par SSH ou par l'agent invité : le premier demande un accès réseau et une clé, le second n'est pas toujours là et ne suit pas une commande longue.
- Faire échouer la création de la VM : elle serait effacée, avec de quoi comprendre l'erreur.
- Des scripts exécutés plus tard ou à heure fixe : c'est le ticket 232, pour une autre version.
