# ADR-0015 — Console des VM et des conteneurs

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

La CLI et l'interface doivent ouvrir une console sur une instance (EF-12, EF-83) : l'écran et la console série d'une VM, un terminal dans un conteneur. Une console permet de tout changer. Elle ne doit donc ni contourner l'authentification, ni ouvrir de port sur le nœud. noVNC et xterm.js sont déjà choisis ([ADR-0012](0012-interface-web-v1-react.md)).

## Décision

- **Transport** : une WebSocket, `GET /api/v1/instances/{name}/console`, pour l'interface comme pour la CLI. Les messages binaires portent les octets bruts, les messages texte la taille du terminal et l'inactivité. Le code de fermeture dit pourquoi la console finit, car un navigateur ne montre rien d'un refus HTTP.
- **Accès** : la même authentification que le reste. Le serveur vérifie l'origine de la page, puisqu'un navigateur laisse n'importe quel site ouvrir une WebSocket avec le cookie de l'utilisateur. La console finit avec la session qui l'a ouverte.
- **Instances gérées seulement** : une console compte comme une écriture ([ADR-0008](0008-ressources-gerees-externes-lecture-seule.md)). Pour une instance externe, l'interface donne la commande à lancer soi-même. Un compte en lecture seule n'y aura pas droit non plus, quand les comptes existeront.
- **Écran d'une VM** : une carte VNC sans aucune écoute. libvirt donne au serveur le descripteur d'une connexion déjà ouverte (`DomainOpenGraphicsFD`).
- **Console série** : un flux de libvirt. Elle n'a de place que pour une personne : la dernière arrivée la prend, et l'autre en est prévenue.
- **Terminal d'un conteneur** : `docker exec`, avec `bash` s'il existe et `sh` sinon. Le shell reçoit `SIGHUP` à la fermeture, car Docker le laisserait tourner.
- **Inactivité** : 30 minutes sans saisie ferment la console, avec un avertissement une minute avant. Le délai se règle de 1 minute à 24 heures.
- **Clavier de l'écran** : l'interface traduit ce qui est tapé vers un clavier américain, celui des images du catalogue. On peut aussi transmettre les touches à leur place, pour une VM réglée sur le même clavier que soi.

## Conséquences

- `go-libvirt` ne sait ni écrire dans un flux ni recevoir un descripteur. `internal/driver/libvirt/channel.go` parle lui-même les cinq appels utiles du protocole RPC de libvirt, stable et documenté.
- Une VM créée avant cette version n'a pas d'écran. Sa console série marche.
- La console série et l'écran demandent un mot de passe : une VM créée avec une clé SSH seulement n'y laisse entrer personne.
- Une image de conteneur sans shell n'a pas de terminal.
- L'écran est une image : les lecteurs d'écran passent par la console série, qui donne le même accès en texte.
- xterm.js écrit des styles dans la page, ce que la politique de sécurité refuse. `web/src/lib/strictStyles.ts` les transforme plutôt que d'assouplir la politique. noVNC demande les images `data:`, qui sont permises.
- Un texte collé dans l'écran est tapé touche par touche, à 30 caractères par seconde : plus vite, le clavier de la VM en perd.
- noVNC est sous licence MPL 2.0, compatible avec une distribution dans le binaire tant que ses fichiers ne sont pas modifiés ou que leurs changements sont publiés.

## Alternatives écartées

- VNC sur un port de `127.0.0.1` : tout compte du nœud pourrait l'ouvrir, et il faudrait gérer un mot de passe par VM.
- SPICE : plus riche, mais il lui faut un autre client web que noVNC, déjà choisi.
- `virsh console` et `docker exec` lancés comme programmes : deux dépendances de plus, et des erreurs à lire dans du texte.
- SSH vers les VM depuis le serveur : il faudrait une clé d'Amiral dans chaque VM, et rien ne marcherait avant le réseau.
