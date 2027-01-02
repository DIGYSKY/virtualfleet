# ADR-0073 — Compter les visites au point d'entrée

- **Statut** : Accepté ; l'activation en un clic, le comptage au point d'entrée, la ligne facultative, les venues et la base locale sont choisis par Lilyan le 2027-01-01. Les durées et les limites restent à confirmer
- **Date** : 2027-01-01
- **Décideur** : Lilyan, et Claude par délégation
- **Complète** : [ADR-0016](0016-points-d-entree-et-replicas.md)
- **Remplace en partie** : [ADR-0056](0056-proteger-un-point-d-entree.md), pour l'adresse d'un visiteur derrière un relais

## Contexte

Lilyan veut, pour chaque point d'entrée, la page de statistiques d'un de ses sites : pages vues, visiteurs et leur parcours, pays, villes, fournisseurs (ticket 411). Ce site notait chaque page dans l'application et demandait le lieu d'une adresse à un service extérieur. VirtualFleet voit passer toutes les requêtes : il peut compter sans toucher aux applications.

## Décision

### Compter

- **Au point d'entrée, et jamais dans les pages.** Une page vue est une réponse HTML à une navigation. Les robots, les erreurs et les fichiers sont comptés à part, en nombre seulement.
- **Une ligne facultative** compte les pages d'un site qui en change sans se recharger. VirtualFleet ne l'ajoute jamais lui-même. Le script vient du point d'entrée, sous `/.virtualfleet/`, et n'envoie que le chemin.
- **Arrêté par défaut**, même sur les points d'entrée qui existent déjà.
- **Une requête n'attend jamais.** Elle dépose ce qu'elle a vu dans une file de taille fixe, qu'une autre tâche lit. Quand la file est pleine, la visite est perdue, et le journal le dit.
- En TCP et en UDP, seuls les visiteurs, les venues et le volume sont comptés.

### Reconnaître un visiteur sans garder son adresse

- L'adresse n'existe qu'en mémoire. Seule une empreinte est écrite : HMAC-SHA-256 de l'adresse (du `/64` en IPv6), avec une clé propre à chaque point d'entrée. On ne peut pas suivre quelqu'un d'un site à l'autre.
- Les clés sont dans la base principale, chiffrées avec `secret.key`, et non à côté des visites. Qui aurait les deux pourrait retrouver une adresse IPv4 en les essayant toutes : **une empreinte reste une donnée personnelle**, et la documentation le dit.
- Ni le navigateur ni la page d'origine ne sont gardés. Le chemin l'est sans ce qui suit `?`. Un segment qui ressemble à un jeton est remplacé par « … » : certains sites mettent dans une adresse de quoi ouvrir un compte.
- `/.virtualfleet/visits` explique la mesure au visiteur et lui permet de refuser. Son refus est le seul cookie posé. L'administrateur s'en sert aussi pour ne pas se compter.
- Une venue se termine après 30 minutes sans page vue.

### Les lieux

- **Une base sur le nœud, et aucun appel par visiteur.** DB-IP Lite donne la ville et le fournisseur, sans compte, sous licence CC BY 4.0. Le lien vers DB-IP que cette licence demande est dans l'interface et dans `vfctl`.
- Elle n'est téléchargée que si un point d'entrée compte ses visites, chaque mois, puis lue depuis le disque. Le réglage `visits-places=off` l'efface.

### Conserver

- Une base SQLite à part, `<state-dir>/visits.db`, comme les mesures : l'effacer ou l'abîmer ne perd rien d'autre. Les sauvegardes ne la prennent pas.
- 13 mois par défaut, 25 au plus, et 500 Mio en tout : au-delà, les jours les plus anciens partent. Si la journée en cours remplit tout à elle seule, le comptage s'arrête et l'interface le dit.
- Au plus 100 000 visiteurs par jour et par point d'entrée, et 60 pages par minute et par visiteur : le reste compte comme des robots.

### Les relais de confiance

- `relays=` cite les adresses des relais, ou `cloudflare` pour ses réseaux publiés, inscrits dans le programme.
- L'adresse annoncée n'est crue que si la connexion vient d'un relais. `X-Forwarded-For` est lu de droite à gauche, jusqu'au premier qui n'est pas un relais : ce qui précède a pu être écrit par le visiteur.
- Elle sert alors partout : visites, `allow=`, essais du mot de passe, et l'en-tête que reçoit l'application. Deux adresses différentes selon l'usage seraient un piège.

## Mesures

Sur un Mac, avec `go test ./internal/proxy -bench AddedLatency`, une requête prend 32 µs sans point d'entrée, 73 µs avec, et 76 µs quand ses visites sont comptées. L'exigence ENF-21 est de 2 ms. Un rapport sur un an de 3 millions de pages et 300 000 visiteurs prend 4 secondes, et 0,6 seconde sur 30 jours.

## Conséquences

- Un foyer compte pour un visiteur, et quelqu'un qui change de réseau compte comme nouveau. C'est le prix d'une mesure sans cookie.
- Un robot qui imite bien un navigateur est compté.
- Une page servie par le cache du navigateur ou d'un relais n'arrive pas au point d'entrée : elle n'est comptée qu'avec la ligne facultative.
- Les réseaux de Cloudflare changent rarement, mais une nouvelle plage demande une mise à jour de VirtualFleet.
- Un relais cité peut annoncer n'importe quelle adresse, donc passer `allow=`.
- Le nœud télécharge environ 65 Mo par mois dès qu'un point d'entrée compte.

## Alternatives écartées

- **Ajouter le script aux pages automatiquement** : modifier les réponses d'une application peut la casser, et Lilyan ne le veut pas.
- **Demander le lieu à un service comme ip-api.com** : chaque adresse de visiteur partirait à l'extérieur.
- **GeoLite2 de MaxMind** : elle demande un compte et une clé à chaque utilisateur.
- **Un cookie pour reconnaître un visiteur** : plus juste, mais il demande un bandeau de consentement.
- **Une clé qui change chaque jour** : plus discrète, mais elle empêche de compter qui revient, ce que Lilyan demande.
- **Un outil à part**, comme Matomo ou Plausible : il faudrait l'installer, et modifier chaque site.
