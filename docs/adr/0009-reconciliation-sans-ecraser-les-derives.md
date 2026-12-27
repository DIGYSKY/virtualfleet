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

## Ce qui est comparé

Précision du 2026-12-23. En plus du nom, de l'état, du processeur et de la mémoire :

- **Conteneur** : image, réseau principal, ports publiés, variables, volumes, politique de redémarrage, cœurs réservés, nombre de processus. Ce que l'image apporte (variables, volumes sans nom) n'est pas une dérive.
- **VM** : disques ajoutés par Amiral, réseau, autres cartes réseau, appareils PCI et USB. C'est la définition du prochain démarrage qui compte : un appareil branché à chaud s'en va de lui-même.

Une dérive n'est signalée que si elle peut être acceptée et rétablie. Ne le sont donc pas : un réseau de plus sur un conteneur, un disque qu'Amiral n'a pas créé, une VM sans aucune carte réseau. Les variables sont comptées, jamais montrées : tout le monde lit une dérive. Seul un administrateur voit lesquelles, avant d'accepter ou de rétablir.
