# ADR-0057 — Clé qui signe les paquets

- **Statut** : Accepté, complète [0044](0044-installation-et-mises-a-jour.md)
- **Date** : 2026-12-28
- **Décideur** : Lilyan pour le retrait immédiat de la clé principale de GitHub, Claude par délégation pour le reste

## Contexte

Une seule clé, sans fin, signait le dépôt `apt`, et GitHub l'avait. Si elle fuyait, rien ne permettait de la remplacer : les machines gardent la première clé reçue, et il aurait fallu passer sur chacune d'elles.

## Décision

- **La clé principale ne sort plus du gestionnaire de mots de passe de Lilyan.** Elle ne signe plus de paquet : elle sert à créer, prolonger et révoquer les clés secondaires.
- **Une clé secondaire signe, sur GitHub**, pendant 2 ans. Elle ne peut rien faire d'autre.
- **Une seconde clé secondaire attend**, avec la principale. Les machines la connaissent déjà : si la première fuit, elle la remplace le jour même.
- **La clé publique est dans Core** (`packaging/apt/virtualfleet.asc`), et chaque paquet la pose à la place de celle de la machine. Une clé nouvelle ou prolongée arrive donc avant de servir.
- **La publication s'arrête** si la signature ne vient pas d'une clé que `virtualfleet.asc` contient, ou si cette clé est révoquée ou expirée.
- **Une vérification échoue chaque semaine** quand une clé secondaire a moins de 90 jours devant elle.
- **Les anciens paquets sont vérifiés avant d'être signés de nouveau** : chacun doit prouver que notre publication l'a construit, à partir de son étiquette.

## Conséquences

- Les machines installées avec la 1.0 ne connaissent pas les clés secondaires. Elles doivent relancer une fois la commande d'installation (choix de Lilyan, seul utilisateur à cette date).
- Une machine qui ne se met pas à jour pendant plus de 2 ans devra la relancer aussi.
- Révoquer une clé ne prévient pas les machines qui n'ont pas encore la mise à jour : jusque-là, elles acceptent encore l'ancienne.

## Alternatives écartées

- Signer avec les deux clés pendant trois mois : personne n'aurait eu à relancer l'installation, mais la clé principale serait restée sur GitHub.
- Une date limite sur le dépôt (`Valid-Until`) : elle gêne qui voudrait servir une vieille copie du dépôt, mais un oubli de quelques semaines arrêterait les mises à jour de tout le monde.
- Un dépôt signé hors de GitHub : plus sûr, mais chaque version attendrait Lilyan et son ordinateur.
