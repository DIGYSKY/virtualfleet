# ADR-0060 — Statistiques avec accord et rapports de problème

- **Statut** : Accepté
- **Date** : 2026-12-28
- **Décideur** : Lilyan pour l'accord demandé une fois, l'absence d'identifiant, la relecture et l'envoi automatique en option ; Claude par délégation pour le reste

## Contexte

Le projet ne sait ni combien de nœuds tournent, ni ce qui sert, ni ce qui casse. Mais VirtualFleet s'installe chez les autres et voit tout ce qui y tourne : ce qu'il enverrait doit être peu, visible et voulu.

## Décision

### Statistiques

- **Rien ne part sans l'accord d'un administrateur.** Une carte le demande une semaine après l'installation, avec le contenu exact et deux boutons de même poids. Un refus est définitif, et ne retire rien.
- **Une fois par semaine, sans aucun identifiant** : version, système, architecture, nombre de VM, de conteneurs et d'applications par tranches (0, 1-5, 6-20, 20+), fonctions utilisées, et si c'est le premier envoi. Un système rare devient `other`.
- Le nœud choisit un moment au hasard dans la semaine et le garde pour lui, pour que tous n'arrivent pas ensemble.
- **Si la liste s'allonge, l'accord est redemandé.** `StatsFormat` et `ProblemFormat` (`internal/sharing`) disent quelle liste a été acceptée.
- Le site répond avec le nombre d'installations de la dernière semaine complète, pour remercier ceux qui partagent. Rien d'autre n'est lu dans sa réponse.

### Erreurs, sans relecture

Un second accord, distinct et éteint par défaut. Comme personne ne relit, **aucun texte libre ne part** : ni message, ni ligne de journal. Seulement le type d'erreur, pris dans une liste fixe, et des endroits du code (`internal/core/groups.go:120`) ou le nom de l'opération de l'API. Une même erreur part une fois par version, 20 au plus.

Après un plantage, Go écrit sa trace dans `/var/lib/virtualfleet/crash.txt`. Le démarrage suivant la met de côté et n'en tire que ces deux informations.

### Rapport écrit par une personne

- Le nœud prépare un brouillon : version, système, dernier plantage, dernières lignes de son journal, gardées en mémoire. Il masque les secrets, adresses, domaines, e-mails, et les noms qu'il connaît.
- **Le masquage ne peut pas tout trouver** : la personne relit et modifie tout avant d'envoyer, ou enregistre le fichier.
- L'audit note qu'un rapport est parti, pas ce qu'il contient.

### Réception

- Tout va à `virtualfleet.fr`, sur le serveur du projet, sans service tiers.
- **Une version posée à la main n'envoie rien d'elle-même** : ce sont surtout des essais, qui fausseraient les totaux. Un rapport écrit par une personne part quand même.

## Conséquences

- Sans identifiant, le site ne peut ni suivre un nœud, ni repérer un envoi en double, ni effacer celui d'une personne : il ne garde que des totaux.
- Les totaux ne comptent que ceux qui acceptent. Ils montrent des tendances, pas le nombre d'installations.
- N'importe qui peut envoyer de faux chiffres. Le site limite les envois par adresse, sans pouvoir l'empêcher.
- L'adresse IP du nœud est visible du serveur pendant l'envoi, comme pour toute connexion.

## Alternatives écartées

- **Un identifiant au hasard par nœud** : des totaux plus justes, mais c'est un traceur.
- **Une question pendant l'installation** : personne ne sait encore s'il veut aider, et la réponse serait donnée pour passer à la suite.
- **Activé par défaut** : contraire à ce que VirtualFleet promet.
- **Un service comme Sentry** : il reçoit des traces complètes, avec des valeurs, chez un tiers.
