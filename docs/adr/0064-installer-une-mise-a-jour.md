# ADR-0064 — Installer une mise à jour depuis l'interface

- **Statut** : Accepté
- **Date** : 2026-12-29
- **Décideur** : Lilyan pour qui peut la lancer, d'où, et pour le retour automatique ; Claude par délégation pour la façon de faire, à confirmer
- Remplace, dans l'[ADR-0058](0058-savoir-qu-une-mise-a-jour-existe.md), la décision « VirtualFleet annonce la mise à jour, et ne l'installe pas ». Le reste de l'ADR-0058 tient toujours

## Contexte

L'onglet « Mise à jour » donne une commande à lancer sur le nœud. Il faut donc un terminal et SSH, même pour une correction de sécurité. L'installer depuis l'interface demande `root`, que le serveur n'a pas, et une version qui ne démarre pas emporterait l'interface avec elle : personne ne pourrait plus revenir en arrière sans terminal.

## Décision

### Qui la lance

- **Rien ne s'installe sans un clic.** Seul un administrateur connecté avec son compte peut le faire, de partout où il peut se connecter, Internet compris.
- **Il redonne son mot de passe, et un code si son compte a la double authentification** : un écran laissé ouvert ou une session volée depuis Internet ne suffisent pas. Depuis Internet, la double authentification est donc obligatoire. Les essais ratés sont limités comme à la connexion.
- Ni un jeton d'API, ni un script de routine, ni la socket locale ne le peuvent. Qui a un terminal garde la commande `apt`, qui reste affichée.
- Le clic et le résultat sont dans l'audit.

### Un service root à part

L'installation est faite par `virtualfleet-update.service`, sur le modèle du service du réseau ([ADR-0059](0059-pont-du-noeud.md)) : une socket réservée au compte `virtualfleet`, qui ne le lance que le temps d'une mise à jour.

- **Un seul ordre, un seul paramètre : un numéro `x.y.z`.** Ni adresse, ni chemin, ni option ne viennent du serveur.
- **Il vérifie lui-même** que ce numéro est plus récent que la version installée, et il ne prend les paquets que dans le dépôt officiel, avec la clé livrée dans le paquet. Son adresse et ses options sont écrites dans le programme. Les autres dépôts du nœud ne servent qu'aux dépendances.
- Une fois téléchargé, chaque paquet est recopié là où seul `root` écrit, puis comparé à l'empreinte de la liste signée.
- **Le serveur ne peut que lire** l'état du service, dans `/var/lib/virtualfleet-update`, et ce que gardent `dpkg`, `apt` et `systemd`. Son unité fait aussi de `/var` et `/var/lib` des points de montage : il ne peut pas les renommer pour mettre autre chose à leur place.
- **Ce service n'est pas enfermé.** `dpkg` écrit partout et lance les scripts des paquets, ce qu'un vrai enfermement interdirait. Sa protection est l'étroitesse de l'ordre : par lui, un serveur compromis ne peut que demander une version officielle plus récente.

- Comme dans l'ADR-0059, cela réduit les conséquences d'un défaut sans faire de `virtualfleet` un compte ordinaire : il commande Docker et libvirt, et `CAP_DAC_OVERRIDE` lui laisse écrire hors de `/usr`, `/boot` et `/etc`. L'enfermer mieux est un travail à part.

### Revenir en arrière

- **L'ancien paquet est téléchargé avant de commencer**, avec le nouveau, et `apt` installe ces copies : revenir ne demande pas Internet. S'il n'est plus dans le dépôt, la mise à jour est refusée.
- `apt` réussit même si le service ne démarre pas. Le service d'installation **interroge donc lui-même le serveur**, par la socket locale : il attend que la nouvelle version réponde 10 secondes de suite, avec le même processus.
- **Sans réponse 5 minutes après l'arrêt de l'ancienne version, il remet l'ancienne.** Une version qui a répondu n'est jamais retirée toute seule.
- **C'est toujours l'ancienne version qui surveille.** Son programme est copié à côté avant de commencer. S'il est interrompu, ou si le nœud redémarre, `virtualfleet-update-recover.service` relance cette copie, qui finit ou revient en arrière.
- **La base est copiée à chaque mise à jour**, par la nouvelle version, avant qu'elle ne l'ouvre. Si la copie échoue, elle ne démarre pas. Au retour, l'ancienne version remet cette copie : elle ne saurait pas lire une base plus récente. Après une mise à jour restée en panne, réinstaller l'ancienne version à la main remet aussi la copie, pendant un jour. Les trois dernières copies sont gardées dans `/var/lib/virtualfleet/updates`. C'est le compte `virtualfleet` qui le fait : `root` n'écrit jamais dans un dossier de ce compte.

### Rien d'autre pendant ce temps

- La mise à jour est refusée, avec la raison, si une tâche, une sauvegarde, une restauration, un déploiement, une routine, une adoption ou un essai de pont est en cours, ou si la place manque.
- Pendant la mise à jour, l'API refuse les changements, et les travaux automatiques attendent : ce que la nouvelle version ferait avant d'être acceptée serait oublié par un retour en arrière.
- **Attend toute boucle qui commence d'elle-même un travail** : déploiements, dépôts et aperçus, sauvegardes, routines, adaptation à la charge, sous-domaines, certificats, conteneurs qui partagent un réseau, statistiques. Pour les sous-domaines, l'oubli ne se rattrape pas toujours : après un retour, VirtualFleet peut prendre un enregistrement créé entre-temps pour celui de quelqu'un d'autre, et n'y plus toucher.
- **N'attend pas ce qui ne fait que finir un travail commencé** : l'exécution des tâches, les adoptions et les scripts des nouvelles VM. La mise à jour est refusée tant qu'il en reste, et rien ne peut en commencer. Les bloquer laisserait au contraire une tâche à moitié faite.
- N'attendent pas non plus ce qui sert les visiteurs, les mesures, le démarrage ordonné des VM après un redémarrage du nœud, qu'un retour refait sans dommage, et les notifications : après un retour, l'une d'elles peut partir deux fois, ce qui vaut mieux qu'une alerte en retard.
- Chaque étape a une limite de temps. Un service d'installation mort ne bloque donc jamais le nœud.

## Conséquences

- Le bouton ne sert qu'à partir de la version qui suit la première à l'avoir.
- Se connecter, se déconnecter et accepter une invitation restent possibles pendant la mise à jour. Un retour en arrière les oublie : une session fermée pendant ces minutes redevient valable jusqu'à son échéance.
- Une session d'administrateur volée sur le réseau local peut encore créer un autre administrateur, puis mettre à jour avec lui : créer un compte ne redemande pas le mot de passe.
- Le format de `state.json` est lu par deux versions à la fois : il ne peut que s'enrichir.
- `postinst` ne redémarre pas le service d'installation tant qu'il travaille, et `needrestart` est suspendu le temps de l'installation.
- Un paquet retenu par `apt-mark hold` est refusé, comme une version qui n'a pas été publiée.
- Une nouvelle version qui répond mais marche mal se retire avec la commande de la [documentation](../fr/installation.md#revenir-à-la-version-davant), comme avant.
- Un message d'`apt` peut citer un miroir ou un proxy du nœud. L'état ne garde que ses lignes d'erreur, sans mot de passe ; la suite est dans le journal, pour `root`.

## Alternatives écartées

- **Donner au serveur le droit de lancer `apt`** (`sudo`, polkit) : une faille de l'interface installerait n'importe quel paquet.
- **Remplacer le binaire sans `apt`** : `dpkg` ne connaîtrait plus la version installée, et les fichiers du paquet ne suivraient pas.
- **Mettre à jour tout seul la nuit** : Lilyan veut qu'un clic décide.
- **Laisser `systemd` revenir en arrière** (`OnFailure`) : il ne voit pas un serveur qui démarre sans répondre.
- **Une instance de secours pendant la mise à jour** : deux serveurs ne peuvent pas ouvrir la même base.
