# ADR-0051 — Routines

- **Statut** : Accepté, complète [ADR-0018](0018-comptes-et-audit.md) et [ADR-0032](0032-scripts-des-nouvelles-vm.md)
- **Date** : 2026-12-27
- **Décideur** : Lilyan pour l'endroit où s'exécute un script, ses droits et ses déclencheurs ; Claude par délégation pour le reste

## Contexte

Lilyan veut « ajouter des scripts pour orchestrer des routines ou automatiser des actions » (ticket 232). Un script qui part seul, la nuit, sans personne devant, est aussi le moyen le plus court de perdre un nœud. VirtualFleet tourne avec les droits de Docker et de libvirt : ce que peut un script lancé par lui est donc d'abord une question de sécurité.

## Décision

### Où s'exécute un script

- **Jamais sur le nœud.** Il s'exécute dans un conteneur créé pour lui puis supprimé, ou dans une instance choisie.
- Le conteneur jetable n'a aucun dossier du nœud, a une mémoire, un processeur et un nombre de processus limités, et ne peut pas gagner de droits. Une étiquette le distingue : il n'apparaît pas parmi les instances, et VirtualFleet ne touche qu'à ceux qui la portent.
- Dans un conteneur géré, le script passe en argument de son interpréteur : l'image peut être en lecture seule. D'où une liste courte d'interpréteurs.
- Dans une VM, il passe par l'exécuteur de l'ADR-0032. La VM doit avoir été créée avec lui.

### Ce qu'il peut demander à VirtualFleet

- **Trois niveaux : rien, lecture, opérateur.** Il n'y a pas de rôle administrateur, même pour une routine écrite par un administrateur.
- **Une liste de ce qui est permis**, et non de ce qui est interdit (`internal/api/guard.go`) : une opération ajoutée plus tard est fermée aux routines tant que personne ne l'ouvre. Une routine ne crée rien, ne supprime rien, ne lit aucun secret, n'ouvre pas de console et ne lance pas d'autre routine. Les limites d'un opérateur valent aussi pour elle : elle ne déploie qu'un commit que l'application suit.
- **Pas de jeton.** Le conteneur reçoit un socket, ouvert pour une seule exécution et fermé avec elle, dans un dossier que le script ne peut pas modifier. Tout ce qui y passe est signé du nom de la routine ; un cookie ou un jeton y est ignoré. Il n'y a donc rien à voler ni à faire expirer.
- Un script qui s'exécute dans une instance n'a pas de socket : tout ce qui tourne dans l'instance pourrait s'en servir.
- L'audit cite la routine.

### Qui fait quoi

Seul un administrateur écrit une routine et en lit le texte. Un opérateur la lance et l'annule. Le texte, les valeurs et les secrets sont chiffrés dans l'état ; les secrets sont masqués dans le journal.

### Quand elle se lance

- À heure fixe, sur un événement (alerte, déploiement, sauvegarde) ou à la demande.
- Une heure manquée se rattrape pendant 10 minutes, pas au-delà : ce qui convient la nuit peut gêner le matin.
- Une routine ne s'exécute jamais deux fois à la fois. À heure fixe, la suivante est ignorée. Un événement attend son tour, car chacun compte.
- **Contre les boucles** : le déploiement demandé par une routine ne la relance pas, l'alerte d'une routine n'en lance aucune, et les événements ne lancent une routine que 12 fois par heure.
- La file est dans l'état : un redémarrage de VirtualFleet ne perd rien.

### Un échec se voit

Une alerte s'ouvre, passe par les canaux de notification et se termine à la prochaine réussite. Les 100 dernières exécutions sont gardées, avec leur journal.

## Conséquences

- Avec le rôle d'opérateur, un script peut arrêter toutes les instances du nœud. L'interface dit ce que chaque rôle permet au moment de le choisir.
- Le conteneur jetable a accès au réseau, donc aux services que le nœud y expose, comme tout conteneur.
- Masquer un secret cherche sa valeur telle quelle : un script qui l'encode avant de l'écrire le montre.
- Le texte d'une routine n'est pas dans l'audit, seulement le fait qu'elle a changé.
- Un script interrompu par un redémarrage dans un conteneur géré compte comme un échec : Docker ne garde ni sa sortie, ni sa fin.
- Une VM créée sans script ne peut pas exécuter de routine.

## Alternatives écartées

- Exécuter sur le nœud, avec un compte à part : une erreur ou une faille y donne accès à tout, et le script dépendrait de ce qui y est installé.
- Donner un jeton d'API au script : il survivrait à l'exécution, finirait dans un journal, et n'a que les trois rôles des comptes.
- Permettre à une routine de créer et de supprimer : le premier script mal écrit supprimerait des données sans personne pour confirmer.
- Une syntaxe cron : précise, mais illisible pour beaucoup. Une heure, des jours et une répétition couvrent les besoins connus.
- Enchaîner des étapes dans un fichier, comme un outil de CI : un script le fait déjà.
