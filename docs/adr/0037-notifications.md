# ADR-0037 — Notifications

- **Statut** : Accepté ; le besoin est de Lilyan, les détails sont à confirmer
- **Date** : 2026-12-24
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Une alerte ne se voit que dans l'interface. Il faut être prévenu ailleurs quand elle s'ouvre, ou quand un déploiement ou une sauvegarde échoue (EF-94, ticket 60).

## Décision

**Tout passe par les alertes.** Un déploiement ou une sauvegarde qui échoue en ouvre déjà une. Une notification dit qu'une alerte s'ouvre, change au point de redevenir « non vue », ou se termine. Il n'y a pas de deuxième liste d'événements à régler.

**Un canal** est un endroit où écrire. Six types : webhook générique (JSON), Discord, e-mail (SMTP) et, depuis la 1.3 (ticket 355), Slack, Telegram et ntfy. Chacun choisit ses sortes d'alertes (toutes par défaut), sa langue, et s'il veut aussi les fins d'alerte (oui par défaut).

**Amiral envoie un message d'essai avant de garder un canal**, comme il essaie un compte de registre. S'il échoue, rien n'est gardé.

**Les adresses des webhooks sont des secrets** : qui les connaît peut écrire. Elles sont chiffrées dans l'état avec le mot de passe SMTP, ne ressortent jamais, et sont retirées des erreurs. L'API ne montre que le nom du serveur. Changer de serveur SMTP ou de compte demande de redonner le mot de passe.

**Slack, Telegram et ntfy** ont chacun leur format, sans bibliothèque. Slack n'accepte que `https://hooks.slack.com/services/…`, comme Discord son propre domaine. Telegram reçoit du texte sans mise en forme : le jeton du robot est dans l'adresse appelée, il n'apparaît donc dans aucune erreur. ntfy reçoit son JSON à la racine du serveur, le sujet étant tiré de l'adresse donnée ; son jeton d'accès, facultatif, suit la règle du mot de passe SMTP et ne part pas en clair sur le réseau. Chaque message est coupé sous la limite du service (ntfy : 4096 octets, Telegram : 4096 caractères). Un refus pour trop de messages sans délai annoncé reprend les attentes habituelles.

**Le signal de vie** (1.3, ticket 354) couvre le cas que les canaux ne peuvent pas couvrir : un nœud éteint. C'est un `GET`, à intervalle régulier (5 minutes par défaut, de 1 minute à 24 heures), vers l'adresse d'une surveillance extérieure, éteint par défaut et sans aucune donnée sur le serveur. L'adresse est un secret, chiffrée comme celle d'un webhook, et un premier appel doit passer avant qu'elle soit gardée. Un échec se voit dans les réglages ; il n'ouvre pas d'alerte, la surveillance extérieure prévenant de toute façon.

**L'envoi se fait à part.** Le message est écrit dans l'état avec l'alerte, dans la même transaction, puis envoyé. Un redémarrage n'en perd pas. En cas d'échec, Amiral réessaie après 1, 2, 5, 15 minutes, puis toutes les heures, pendant 24 heures. Un message peut arriver deux fois, jamais zéro sans que cela se voie.

**Les alertes proches partent ensemble.** Amiral attend 15 secondes : dix instances qui tombent avec un moteur font un message, pas dix. Une alerte ouverte puis finie avant l'envoi ne donne que sa fin.

**Un canal qui échoue trois fois de suite ouvre une alerte**, envoyée aux autres canaux.

**Le webhook générique** reçoit un `POST` en JSON. Avec un secret, l'en-tête `X-Amiral-Signature: sha256=…` porte le HMAC du corps. Les redirections ne sont pas suivies.

## Conséquences

- Un message sort du nœud : il contient des noms d'instances et la cause d'un échec, coupée à 300 caractères.
- Un nœud éteint ou sans réseau ne prévient de rien. Il faut une surveillance extérieure pour cela.
- SMTP : TLS, STARTTLS ou en clair. Un mot de passe ne part jamais en clair, sauf vers le nœud lui-même.
- Seul un administrateur voit et règle les canaux.

## Alternatives écartées

- Prévenir directement depuis chaque opération : deux chemins, et des doublons avec les alertes.
- Une bibliothèque de connecteurs (Shoutrrr) : beaucoup de services pour quelques besoins. Le webhook générique couvre les autres.
- Un modèle de message à écrire soi-même : à revoir si un service en a besoin.
