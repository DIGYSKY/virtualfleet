# ADR-0053 — Points d'entrée UDP

- **Statut** : Accepté, complète [0016](0016-points-d-entree-et-replicas.md) et [0056](0056-proteger-un-point-d-entree.md)
- **Date** : 2026-12-27
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Les points d'entrée transportent HTTP, HTTPS et TCP. Un serveur DNS, un serveur de jeu, un VPN ou un serveur de voix parlent UDP (ticket 98). UDP n'a pas de connexion : rien ne dit qui commence, qui a fini, ni si un programme va bien. Il faut donc décider comment suivre un visiteur, comment le compter et comment vérifier la santé.

## Décision

- **Session** : ce qu'un visiteur, une adresse et un port, échange avec une instance. Son premier datagramme choisit l'instance, tous les autres la suivent. Elle finit par le silence : 5 secondes si le visiteur n'a envoyé qu'un datagramme, 2 minutes sinon. Une question DNS vient chaque fois d'un autre port, et 2 minutes pour chacune rempliraient la table.
- **Même visiteur, même instance par défaut** : l'algorithme par défaut est `sticky` en UDP, selon l'adresse. Qui revient d'un autre port après une coupure retrouve son instance. Les trois autres algorithmes restent possibles, et la session garde son instance avec tous.
- **Panne** : une instance qui refuse un datagramme, ou que la vérification écarte, perd ses sessions. Le datagramme suivant du visiteur ouvre une session sur une autre. Une instance à arrêter ne reçoit plus de nouveau visiteur, et ses sessions finissent après 5 secondes de silence.
- **Santé** : la vérification `udp`, par défaut, envoie un datagramme vide. Seul le refus du système (ICMP, « port fermé ») est un échec : un programme ignore ce qu'il ne comprend pas, donc un silence de 500 ms ne dit rien. `tcp` est aussi permis, pour un programme qui écoute sur le même port dans les deux protocoles, comme un serveur DNS. Une page HTTP est refusée.
- **Mesures** : les mêmes qu'en TCP, où une session tient la place d'une connexion. La latence va jusqu'à la première réponse. `maxconn` et la mesure `conn` de la capacité automatique comptent les sessions. L'interface dit « sessions ».
- **Limites** : 16 384 sessions en tout, 4 096 par adresse IPv4 ou par réseau IPv6 /64, car chacune prend un socket et une adresse d'expéditeur s'invente. Une table pleine compte comme une erreur, pas comme un refus : sinon, une attaque ferait créer des réplicas.
- **Clients admis** (`from=` et `allow=`, [0056](0056-proteger-un-point-d-entree.md)) : les mêmes listes qu'en TCP, et les autres n'ont aucune réponse. En TCP, la poignée de main prouve l'adresse ; en UDP, rien ne la prouve. Une adresse d'un réseau du nœud, comme celle d'un groupe isolé, doit donc arriver par la carte de ce réseau. Une adresse retirée de la liste perd sa session en une seconde.
- **Réponses** : elles partent de l'adresse du nœud à laquelle le visiteur a écrit, même si le nœud en a plusieurs.
- **Ports** : TCP et UDP ont chacun les leurs. 443 en HTTPS et 443 en UDP peuvent cohabiter, avec des cibles différentes.
- **Redémarrage** : systemd garde le socket, comme en TCP ([0044](0044-installation-et-mises-a-jour.md)). Les datagrammes attendent dans le noyau.

## Conséquences

- L'application voit l'adresse du nœud, pas celle du visiteur, comme en TCP. Un programme qui filtre ou limite par adresse doit publier son port lui-même.
- Un redémarrage de VirtualFleet termine les sessions : l'application voit ensuite le même visiteur venir d'un autre port. Un protocole qui ne le supporte pas se reconnecte.
- La vérification `udp` ne voit pas un programme bloqué qui tient encore son port, ni un pare-feu qui jette sans répondre.
- Un visiteur qui se tait plus de 2 minutes peut changer d'instance avec un autre algorithme que `sticky`.
- Une instance qui tourne dans une VM est refusée comme cible : le nœud la joint par une porte vsock faite pour TCP. Il faut publier son port dans la VM, puis viser la VM.
- Le pare-feu des VM ne change pas : le nœud y est toujours admis. Les ports qu'une VM publie sans point d'entrée restent en TCP.
- Le port 53 est souvent déjà pris sur une des adresses du nœud, par `systemd-resolved` ou par le réseau de libvirt. `listen=` accepte une adresse, et l'interface propose maintenant ce champ pour TCP et UDP.
- Une adresse d'Internet peut être imitée : qui connaît une adresse admise peut envoyer des datagrammes à sa place, sans recevoir les réponses. La liste réduit l'exposition, mais ne remplace pas la protection du programme.
- Pas de mot de passe en UDP : il demande HTTPS.
- La vérification depuis Internet reste réservée aux sites, comme pour TCP.
- Un programme qui répond beaucoup à peu, comme un résolveur DNS ouvert à tous, sert à attaquer d'autres machines. Le répartiteur ne s'y oppose pas : c'est au programme de limiter ses réponses.

## Alternatives écartées

- Confier UDP à nftables ou à IPVS : plus rapide, et l'application verrait l'adresse du visiteur, mais sans mesure par instance, sans file d'attente, et avec un second chemin à tester et à expliquer.
- Compter chaque datagramme comme une requête : un appel vocal vaudrait des milliers de requêtes par minute, sans rapport avec la charge.
- Une question propre à chaque protocole pour la santé (DNS, jeu) : précise, mais à écrire pour chacun. Une question au choix de l'utilisateur pourra s'ajouter.
- QUIC et HTTP/3 terminés par VirtualFleet : un autre sujet. Ce point d'entrée peut seulement les transporter jusqu'à une application qui les parle.
