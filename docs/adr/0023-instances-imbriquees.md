# ADR-0023 — Instances imbriquées

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

La v1 doit gérer des conteneurs dans une VM, des VM dans une VM et Docker dans Docker (EF-130 à EF-137). Le cahier des charges prévoyait un agent d'Amiral dans la VM, joint par vsock.

Un agent, c'est un second binaire à livrer pour chaque système, à mettre à jour en même temps que le nœud, et un protocole de plus à garder compatible. Or Docker et libvirt ont déjà chacun une API complète, et Amiral a déjà un pilote pour chacune. Il ne manque que le chemin jusqu'à elles.

Une VM n'est pas digne de confiance : son administrateur, ou un intrus, peut y remplacer Docker par ce qu'il veut.

## Décision

### Ce qui tourne dans une VM

- **Aucun programme d'Amiral.** Un script, `amiral-setup`, installe Docker ou libvirt s'ils manquent, puis ouvre une « porte » vers chacun : un service systemd qui écoute sur un port vsock (7443 pour Docker, 7444 pour libvirt, et 7445 vers les programmes de la VM, voir l'[ADR-0031](0031-vm-dediee-a-un-projet.md)) et relaie vers la socket Unix du moteur, avec une quarantaine de lignes de Python. SELinux interdit à systemd d'ouvrir lui-même cette socket : la porte est donc un service, pas une unité `.socket`.
- Le nœud utilise les mêmes pilotes que pour lui-même, à travers cette porte. Aucun port n'est ouvert sur le réseau, et la VM peut même ne pas avoir de réseau.
- **Installation** : cloud-init lance le script au premier démarrage d'une VM créée avec `inside=`. Pour une VM existante, activer `inside=`, la redémarrer (elle reçoit sa carte vsock), puis lancer une fois `amiral setup-script VM | ssh … sudo sh`. Amiral n'entre jamais lui-même dans une VM.
- **Mise à jour** : la porte ne connaît rien des API, il n'y a rien à tenir à jour avec Amiral. Relancer le script la remplace. Docker et libvirt se mettent à jour avec le système de la VM.
- **Authentification** : la porte n'accepte que le nœud (identifiant 2, attribué par le noyau) depuis un port inférieur à 1024, que seul root peut prendre. Les programmes de la VM, les autres VM et les comptes ordinaires du nœud sont refusés. Amiral a donc besoin de root, ou de `CAP_NET_BIND_SERVICE`.
- **Méfiance** : le nœud borne la taille et la durée de ce que répond un moteur interne. Un moteur muet est laissé tranquille 15 secondes, sans retarder le reste.

### Docker dans Docker

- Un conteneur avec `inside=ctr` utilise par défaut l'image officielle `docker:29-dind`, avec ses données dans un volume. Amiral parle à son Docker par `docker system dial-stdio`, lancé dans le conteneur : pas de port non plus.
- Il est forcément privilégié : il a tous les droits sur le nœud. Seul un administrateur en crée un, l'interface avertit et propose une VM à la place. Pour la même raison, la console d'un conteneur privilégié est réservée aux administrateurs. Depuis la 1.0.1, c'est le cas de tout conteneur qui a accès au nœud : dossier ou socket du nœud, périphérique, réseau, capacité que Docker ne donne pas d'office.
- Retirer `inside=` lui retire aussi ces droits, sauf demande contraire.

### Les règles

- **Un seul niveau.** Une instance imbriquée n'en contient pas d'autre.
- Le nom complet est `parent/enfant`, unique dans son parent seulement. Sur le moteur interne, l'instance porte le nom court.
- Les règles de l'[ADR-0008](0008-ressources-gerees-externes-lecture-seule.md) valent aussi à l'intérieur : ce qui existait dans la VM est visible en lecture seule, et ne s'adopte pas.
- La consommation d'une instance imbriquée est déjà dans celle de son parent : elle ne s'ajoute pas aux totaux.
- Arrêter, redémarrer ou supprimer un parent annonce d'abord ce qui s'arrête ou disparaît avec lui. Une opération sur l'un bloque celles de l'autre.
- L'arrêt du parent n'est pas une dérive de ses enfants. Si le moteur interne ne répond plus, leur état est « inconnu », jamais « arrêté » ni « absent ». S'il a disparu pour de bon, `amiral delete --forget` les retire d'Amiral sans rien supprimer dans la VM.
- Une VM imbriquée ne compte pas comme un nœud, et l'imbrication reste dans la version gratuite (choix de Lilyan).

## Conséquences

- La VM a besoin de systemd et de Python 3, présents dans toutes les images du catalogue. Les VM Windows ou sans systemd ne peuvent pas être des parents.
- Le premier démarrage est plus long, le temps d'installer les moteurs : une à deux minutes sur Debian, parfois dix sur les images qui mettent d'abord tout leur système à jour.
- Le script ajoute le dépôt de Docker sur Debian, Ubuntu, Rocky Linux et AlmaLinux. Les deux derniers n'ont pas Docker dans les leurs, et celui des deux premiers est trop ancien pour construire des images sans danger.
- La VM redémarre une fois quand il lui faut un autre noyau : celui des images openSUSE ne fait pas tourner de VM, et une mise à jour peut remplacer le noyau en marche. Sur une VM existante, le script le demande au lieu de redémarrer lui-même.
- Pas de réplica, d'écran graphique ni de port de VM pour une instance imbriquée. Un point d'entrée peut mener à une instance d'une VM, mais pas à celle d'un conteneur. Un conteneur dans une VM peut publier ses ports sur l'adresse de la VM.
- Cloner une VM copie aussi ses conteneurs : dans la copie, ils portent la marque d'Amiral mais sont inconnus de sa base, donc en lecture seule.
- Sur un processeur AMD, une VM qui fait tourner des VM ne peut être ni migrée ni enregistrée à chaud.
- L'agent des nœuds distants ([ADR-0002](0002-un-binaire-trois-roles.md)) n'est pas concerné : les ordres qui visent une instance imbriquée nomment déjà son parent, et passeront par l'agent du nœud.

## Alternatives écartées

- **Un agent d'Amiral dans la VM** : tout ce qu'il ferait, les moteurs le font déjà.
- **L'API Docker en TLS sur le réseau de la VM** : des certificats à gérer, et un port ouvert à tout le réseau.
- **SSH** : il faudrait garder une clé qui entre dans chaque VM.
- **Les commandes de l'agent invité QEMU** : il n'exécute que des commandes ponctuelles, sans flux pour les journaux, les événements et les consoles.
- **Monter la socket Docker du nœud dans un conteneur**, au lieu de Docker dans Docker : les conteneurs créés seraient ceux du nœud, sans parent ni limite commune.
