# ADR-0009 — État voulu et réconciliation, sans écraser les dérives

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Le cahier des charges veut un modèle déclaratif et idempotent (§7.1), des opérations reprises après un redémarrage (ENF-11), aucune instance arrêtée si Amiral s'arrête (ENF-10), et des dérives signalées sans être écrasées (EF-35).

## Décision

L'API écrit l'état voulu et une opération. Un réconciliateur traite une file sans doublons, une entrée par instance, alimentée par l'API, par les événements des moteurs et par une resynchronisation toutes les 30 s. Il ne fait converger que ce qui a été demandé, c'est-à-dire une opération en cours. Un écart sans opération en cours (par exemple un `docker stop` fait à la main) devient une **dérive**, enregistrée et affichée, jamais corrigée d'office. Les instances qui doivent tourner ont une politique de redémarrage Docker ou l'option `autostart` de libvirt.

## Conséquences

Amiral peut planter ou redémarrer sans effet sur les instances. Le traitement des dérives de la v1 (accepter ou rétablir) se construit sur cette base.

## Les conteneurs qui partagent un réseau

Précision du 2026-12-28 (ticket 292). Quand un conteneur qui prête son réseau redémarre sans VirtualFleet, Docker laisse aux conteneurs liés un réseau qui ne mène plus nulle part, alors qu'ils tournent toujours. Ce n'est pas une dérive : rien ne diffère de ce qui était demandé, et personne n'a choisi cet état. VirtualFleet les relance donc de lui-même, par une opération ordinaire, visible dans l'historique :

- un conteneur lié en marche, démarré avant le dernier démarrage de celui qui prête son réseau, est redémarré ;
- un conteneur lié qui doit tourner, mais que Docker n'a pas pu démarrer faute de ce réseau, est démarré ;
- un conteneur arrêté exprès reste arrêté, et rien n'est relancé pendant une opération ou une adoption qui concerne l'un des deux ;
- si celui qui prête son réseau a un contrôle de santé, VirtualFleet attend sa première réponse, bonne ou mauvaise ;
- chaque redémarrage ne donne lieu qu'à une relance : un échec n'est pas réessayé en boucle.

Seuls les conteneurs gérés par VirtualFleet sont relancés. Celui qui prête son réseau peut être géré ou non. S'il est recréé hors de VirtualFleet, une relance ne suffit pas : les conteneurs liés visent encore l'ancien.

## Ce qui est comparé

Précision du 2026-12-23. En plus du nom, de l'état, du processeur et de la mémoire :

- **Conteneur** : image, réseau principal, ports publiés, variables, volumes, politique de redémarrage, cœurs réservés, nombre de processus. Ce que l'image apporte (variables, volumes sans nom) n'est pas une dérive.
- **VM** : disques ajoutés par Amiral, réseau, autres cartes réseau, appareils PCI et USB. C'est la définition du prochain démarrage qui compte : un appareil branché à chaud s'en va de lui-même.

Une dérive n'est signalée que si elle peut être acceptée et rétablie. Ne le sont donc pas : un réseau de plus sur un conteneur, un disque qu'Amiral n'a pas créé, une VM sans aucune carte réseau. Les variables sont comptées, jamais montrées : tout le monde lit une dérive. Seul un administrateur voit lesquelles, avant d'accepter ou de rétablir.
