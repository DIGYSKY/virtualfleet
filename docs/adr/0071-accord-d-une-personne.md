# ADR-0071 — L'accord d'une personne avant une action d'un agent

- **Statut** : Accepté ; l'accord, l'expiration après 24 heures et l'invalidation si la situation change sont choisis par Lilyan le 2027-01-01
- **Date** : 2027-01-01
- **Décideur** : Lilyan, et Claude par délégation
- **Complète** : [ADR-0069](0069-agents-ia.md)

## Contexte

Un agent IA ne doit pas créer, modifier ni supprimer seul (ticket 358). Lui refuser ces actions le rendrait peu utile. Les confirmations que propose l'agent lui-même ne protègent pas : c'est lui qui les affiche.

## Décision

**L'API met la demande de côté au lieu de la refuser.** Elle répond `approval_required`, avec un numéro. Rien n'est fait. `vfctl` sort avec le code 6.

**La demande garde l'appel exact** : l'adresse, les paramètres et le corps entier, sous une forme unique. La personne voit ce qui sera fait, pas ce que l'agent en dit. Le plan vient de l'essai à blanc de l'opération (`dry_run`), fait par le serveur. Les opérations qui n'en ont pas reçoivent une phrase écrite par le serveur, avec ce qui change.

**Une demande qui échouerait n'est pas gardée.** L'agent reçoit l'erreur tout de suite, et peut se corriger.

**Accepter exécute la demande, une seule fois**, avec les droits du jeton. L'agent n'a rien à refaire.

**Le plan est refait au moment d'accepter.** S'il n'est plus le même, ou si l'instance a été remplacée par une autre du même nom, rien n'est fait : la demande est périmée, et l'agent la refait.

**Seul un administrateur répond**, depuis une session de l'interface, avec `admin.token` ou sur la socket du nœud. Un jeton d'API ne répond jamais, et celui d'un agent encore moins.

**Une demande expire après 24 heures.** Une demande identique déjà en attente n'est pas doublée. Un agent a 20 demandes en attente au plus. Révoquer son jeton les annule.

**Une alerte s'ouvre tant qu'une demande attend.** Elle part sur les canaux de notification comme les autres. Un nouveau type d'alerte permet de ne choisir qu'elle.

**L'audit garde tout** : la demande et l'agent, la réponse et la personne, puis l'action, avec le numéro de la demande et qui l'a acceptée. Les demandes elles-mêmes sont gardées 30 jours.

## Conséquences

- Un changement de l'état d'une instance, comme un arrêt, ne périme pas une demande si le plan reste le même.
- Le corps d'une demande peut contenir ce que l'agent a écrit dans une variable. Il est chiffré dans la base, et montré à l'administrateur.
- Accepter une instance qui reçoit un secret donne ce secret au programme que l'agent a choisi. L'agent ne peut pas poser la question lui-même : les champs qui donnent un secret lui sont fermés.
- Le plan vient du serveur en anglais. L'interface traduit l'action et les réglages, et montre aussi le plan tel quel.
- La notification ne permet pas de répondre : il faut ouvrir l'interface ou un terminal.

## Alternatives écartées

- **Un accord donné d'avance pour une heure** : il couvrirait aussi ce que personne n'a lu.
- **Répondre depuis Discord ou Telegram** : qui lit le salon pourrait accepter. À revoir si le besoin est là.
- **Laisser l'agent refaire l'appel après l'accord** : il pourrait demander une chose et en faire une autre.
- **Exiger le mot de passe pour accepter** : la session d'un administrateur permet déjà la même action.
