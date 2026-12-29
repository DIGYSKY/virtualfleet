# ADR-0016 — Points d'entrée, réplicas et capacité automatique

- **Statut** : Accepté, complété par [0044](0044-installation-et-mises-a-jour.md) et [0053](0053-points-d-entree-udp.md)
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Un conteneur doit pouvoir être copié en plusieurs réplicas, qui se partagent son trafic derrière un point d'entrée (EF-40 à EF-52). Le passage de 1 à 5 réplicas, puis le retour, ne doit perdre aucune requête sous charge. Lilyan a choisi un répartiteur fait maison, le tri des sites par domaine dès la v1, plusieurs mesures de charge au choix et les conteneurs seulement.

## Décision

- **Répartiteur dans le serveur** : `internal/proxy`, avec `net/http` et `httputil.ReverseProxy` pour HTTP, et une copie d'octets pour TCP. Rien d'autre à installer.
- **Port partagé** : les points d'entrée d'un même port et d'une même adresse ont le même protocole, `https`, `http` ou `tcp`. Le domaine les départage : le SNI choisit le certificat, l'en-tête `Host` choisit la cible. Celui qui n'a pas de domaine reçoit le reste. Un domaine inconnu reçoit une erreur 404.
- **Cibles** : les conteneurs créés par Amiral, hors réplicas. Le répartiteur joint leur adresse sur le réseau de Docker, sans port publié. Un conteneur du réseau `host` est joint sur `127.0.0.1` et n'a pas de réplica, car le port serait pris.
- **Réplica** : une instance liée à son origine, nommée `<origine>-replica-<n>`, avec les mêmes réglages, le même groupe et les mêmes volumes, sans port publié. Supprimer l'origine supprime d'abord ses points d'entrée et ses réplicas. Au plus 50 instances par origine.
- **Données partagées** : si l'origine écrit dans un volume, les réplicas sont refusés sans `--force`. Amiral ne sait pas si le programme supporte plusieurs écrivains, donc il demande.
- **Algorithmes** : moins de connexions par défaut, chacun son tour, pondéré (origine 2, réplica 1), et même visiteur même instance (cookie en HTTP, adresse en TCP).
- **Protection** : un nombre de requêtes en cours par instance, puis une file d'attente bornée ou un refus. Une requête attend au plus 30 secondes, puis reçoit une erreur 503.
- **Santé** : une vérification active, port ouvert ou page HTTP, toutes les 10 secondes, et une vérification passive sur les échecs de connexion. Le port ouvert est le défaut, car rien ne dit qu'une image a une page `/health`.
- **Retrait** : une instance à arrêter, à redémarrer ou à supprimer ne reçoit plus rien, puis finit ce qu'elle fait, 60 secondes au plus.
- **Capacité automatique** : une décision toutes les 5 secondes, un réplica à la fois, et les délais repartent de zéro après chaque changement. Ajout après 60 secondes au-dessus d'un seuil, retrait quand toutes les mesures choisies sont restées 5 minutes sous 70 % du leur. Tout se règle. Les requêtes refusées comptent comme un seuil dépassé, sinon la file pleine cacherait la charge. Un échec fait attendre de 1 à 30 minutes avant de recommencer.
- **En ligne de commande** : `amiral scale web min=1 max=5 when="conn>50 or cpu>70%" for=60s down=70% downfor=300s`. Le pourcentage de retrait et sa durée s'écrivent `down` et `downfor`.

## Conséquences

- Critère vérifié sur la VM de développement, de 1 à 5 instances puis retour : 864 422 requêtes HTTPS, aucune perdue. `TestEntrypointFollowsItsReplicas` le rejoue à chaque PR, en plus petit.
- Latence médiane ajoutée sur cette VM : moins de 0,1 ms en HTTP et 0,3 ms en HTTPS avec un visiteur, de 1,1 à 1,5 ms avec vingt. La cible est de 2 ms (ENF-21).
- Redémarrer Amiral coupe le trafic un court instant : le répartiteur vit dans le même processus. Depuis l'ADR-0044, les visiteurs attendent au lieu d'être refusés.
- De 2 à 1 instance, la charge de la dernière double. Un seuil trop juste peut donc la faire remonter à 2. Les délais limitent ces allers-retours sans les exclure.
- Un point d'entrée mène aussi à une VM (ticket 221), avec le même contrôle de santé et le même certificat. Elle n'a pas de réplicas : ils restent réservés aux conteneurs (ticket 95). Son port est à donner, sauf si elle n'en publie qu'un. Une VM branchée directement sur le réseau local est refusée, car le nœud ne la joint pas.
- Vers les instances, le trafic est en HTTP/1.1. gRPC passe par un point d'entrée TCP.
- Un `X-Forwarded-For` reçu est remplacé. Derrière un autre proxy, l'application voit l'adresse de ce proxy.
- Un port tenu par un autre programme est signalé dans la liste, à la création et par la CLI, avec le nom du programme quand le système le donne.

## Alternatives écartées

- Traefik, Caddy ou HAProxy à piloter : un programme de plus à installer, à mettre à jour et à surveiller, et des mesures à lire dans un autre format. Le choix du fait maison est celui de Lilyan.
- IPVS ou nftables : rapides, mais sans domaine, sans certificat et sans file d'attente.
- Docker Swarm : ses services ont leur propre cycle de vie, qui n'est pas celui des instances d'Amiral.
- Ajouter plusieurs réplicas à la fois : plus vite prêt pour un pic, mais plus d'erreurs tant que les mesures n'ont pas suivi.
