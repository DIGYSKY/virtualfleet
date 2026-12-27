# ADR-0020 — Modifier et copier une instance

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Une instance ne se réglait qu'à sa création, avec une dizaine de réglages. La v1 demande de la modifier, de la copier et de choisir tous les réglages du mode avancé (EF-08, EF-09, EF-14, EF-35, EF-129, tickets 9, 14, 22 à 25). Docker ne sait changer que les limites d'un conteneur existant, et une VM ne lit la plupart de ses réglages qu'au démarrage. Des programmes écrivent aussi dans ces instances sans passer par Amiral.

## Décision

### Des réglages, un seul vocabulaire

- La création, la modification et la fiche d'une instance partagent les mêmes réglages, sous les mêmes noms. La modification est une fusion JSON (RFC 7396) : seul ce qui change est envoyé, et `null` rend la valeur par défaut.
- Un réglage absent garde le sens qu'il avait avant d'exister : les instances d'une version précédente ne changent pas. Les valeurs par défaut des nouvelles instances sont écrites à leur création.
- Chaque réglage dit ce que son changement coûte : rien (`live`), un redémarrage (`restart`), un nouveau conteneur (`recreate`) ou une nouvelle VM (`fixed`, refusé). Le plan le montre avant l'accord.
- Les réglages complets ne sont montrés qu'aux administrateurs : l'environnement d'un conteneur contient souvent des mots de passe. Le journal d'audit garde les choix, mais seulement le nom des variables.

### Modifier

- **Un conteneur** est remplacé par un autre, avec les mêmes volumes. L'ancien est renommé et gardé à l'arrêt ; il revient si le nouveau ne démarre pas ou s'arrête sur une erreur dans les 3 secondes. L'image est téléchargée avant la coupure.
- **Une VM** en marche garde ses réglages jusqu'à son prochain démarrage, sauf si on demande de la redémarrer. Elle est alors marquée « en attente ». Si QEMU refuse les nouveaux réglages, elle revient avec les anciens.
- Les clés SSH et le mot de passe du compte d'une VM font exception (ticket 219) : l'agent invité les change tout de suite, dans la VM en marche. Sans lui, la demande est refusée avec ce qu'il faut faire. Amiral envoie l'empreinte du mot de passe, jamais le mot de passe, et ne retire que les clés qu'il a mises. Il ne touche pas au réglage de SSH : une VM créée sans mot de passe ne l'accepte que dans sa console.
- Le pilote part de ce qui existe et n'écrit que ce qui change : ce que quelqu'un a ajouté à la main reste.
- Rien ne s'arrête sans accord : l'API répond `restart_needed`, l'interface et la ligne de commande demandent.
- Si l'opération échoue, l'état retrouve les réglages d'avant.
- Les réplicas suivent leur origine, une par une. Un conteneur qui utilise le réseau d'un autre (un VPN) est recréé avec lui, sinon il le perdrait ; si Amiral ne l'a pas créé, la modification est refusée.

### Copier

- La source doit être à l'arrêt, et aucune action n'est acceptée sur elle pendant la copie.
- La copie a ses propres disques et volumes. Les dossiers du nœud restent partagés, et le plan le dit.
- Ce que deux instances ne peuvent pas avoir reste à l'original : adresse fixe, adresse MAC, ports du nœud, périphériques. Une VM copiée reçoit un nouveau nom, un nouvel identifiant de machine et de nouvelles clés SSH d'hôte.

### Dérives

Quand quelqu'un a changé une instance sans Amiral, on peut accepter la différence, qui devient ce qui est attendu, ou rétablir ce qui était demandé.

### Choix techniques d'une VM

- UEFI par défaut, sans Secure Boot. Le micrologiciel, la machine et le Secure Boot se choisissent à la création : un système installé ne survit pas toujours à leur changement.
- Une carte vidéo standard reste par défaut. Sans carte, le noyau des images Debian redémarre en boucle quand la console série est présente.
- Les cartes réseau reçoivent une adresse MAC fixe, et le DHCP s'y fie : une copie n'obtient pas l'adresse de l'original.
- L'agent invité est installé au premier démarrage.
- Les ports publiés d'une VM passent par le proxy d'Amiral, en TCP, comme les points d'entrée. L'hôte ne reçoit aucune règle de pare-feu.
- Une version précise d'une image s'écrit avec son empreinte : `debian-13@95353a3ba848`.

## Conséquences

- Les fichiers écrits hors des volumes d'un conteneur sont perdus quand il est remplacé, comme avec Docker Compose. Le plan le dit.
- Un disque ne peut que grandir. Retirer un disque de la liste le détache et garde son contenu.
- Le proxy doit tourner pour que les ports d'une VM répondent.

## Alternatives écartées

- Exporter et réimporter le conteneur (`docker commit`) : garde les fichiers écrits hors des volumes, mais fabrique des images sans origine que rien ne met à jour.
- Copier une instance en marche : demande un instantané cohérent, prévu avec EF-11.
- Ports d'une VM par règles nftables : Amiral devrait partager le pare-feu avec libvirt, Docker et l'administrateur.
