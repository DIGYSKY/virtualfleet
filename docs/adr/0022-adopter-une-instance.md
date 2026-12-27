# ADR-0022 — Adopter une instance

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Un nœud a déjà des VM et des conteneurs quand Amiral arrive. L'[ADR-0008](0008-ressources-gerees-externes-lecture-seule.md) les montre en lecture seule. La v1 demande de pouvoir les prendre en main sans les refaire (EF-32 à EF-34), et de dire avant ce que cela coupe.

Une VM accepte une marque à chaud. Docker, lui, ne sait pas ajouter une étiquette à un conteneur existant : il faut le recréer. Un conteneur peut aussi passer par le réseau d'un autre (un VPN, par exemple) : recréer le second sans le premier le laisserait sans réseau, ou avec un trafic qui ne passe plus par le VPN.

## Décision

### Ce qui se passe

- **VM** : Amiral pose sa marque dans les métadonnées et garde l'UUID comme identifiant. La VM ne s'arrête que si elle change de nom.
- **Conteneur** : Amiral lit la configuration complète donnée par le moteur et crée une copie identique, moins les étiquettes de Compose, avec les mêmes volumes. L'ancien est renommé `<nom>-amiral-old`, arrêté, et gardé jusqu'à la fin.
- **Orphelin** : marqué par Amiral mais absent de sa base, il est repris avec son identifiant, sans être recréé.
- La fiche d'Amiral décrit ce qu'elle sait décrire. Les réglages qu'elle ne connaît pas restent sur l'instance.
- Ce qui existait n'est jamais effacé, même en supprimant plus tard l'instance : volumes, dossiers et disques restent. Seule exception : les volumes qu'Amiral avait lui-même créés pour un orphelin, et le plan les nomme.

### L'accord

- Un plan montre d'abord ce qui est recréé, renommé, gardé et laissé, la coupure estimée, et les fichiers qui seraient perdus parce qu'ils sont hors des volumes. Dans l'interface, l'accord porte sur ce plan : s'il change, il faut accepter de nouveau. En ligne de commande, `amiral adopt` montre le plan, et `--apply` l'exécute.
- Les conteneurs qui partagent un réseau s'adoptent ensemble. Celui qui le tient passe en premier, et les autres attendent qu'il fonctionne.
- Refusés, avec la raison : une tâche Swarm, un conteneur `--rm` ou en pause, un conteneur qui partage les processus ou la mémoire d'un autre, une VM que libvirt oublie à l'arrêt.

### En cas d'échec

- Une adoption est une suite d'étapes notées en base, qui reprend après un redémarrage du serveur. Une étape qui échoue met le tout en pause : rien d'autre ne bouge avant une décision.
- « Réessayer » reprend l'étape. « Tout remettre » supprime les copies et rend leur nom, leur réseau et leur politique de redémarrage aux anciens conteneurs.
- Les anciens conteneurs ne sont supprimés que quand **toutes** les copies fonctionnent. À partir de là, il n'y a plus de retour.
- Si l'original a disparu entre-temps, un retour arrière ne le recrée pas : la copie reste gérée par Amiral.
- Une instance en cours d'adoption refuse toute autre action.

### Droits

Seul un administrateur adopte. Chaque adoption s'inscrit dans l'audit.

## Conséquences

- Un projet Compose adopté ne doit plus être relancé avec `docker compose up` : Compose, qui ne voit plus ses conteneurs, en créerait d'autres. Le plan le dit ; Amiral ne touche pas au fichier.
- Rétablir une dérive refait le conteneur d'après la fiche : ce que la fiche ne sait pas décrire est alors perdu. Une modification ordinaire le garde.
- Un orphelin n'est pas recréé : s'il passe par le réseau d'un conteneur externe, ce dernier ne peut pas être adopté avant que l'orphelin ait un autre réseau.
- L'adresse MAC d'un conteneur recréé change, et son adresse IP peut changer.
- Une copie doit démarrer et rester en marche. Son contrôle de santé n'est exigé que si l'original le passait.

## Alternatives écartées

- Noter en base qu'un conteneur est géré, sans le marquer : la règle de l'ADR-0008 demande les deux, et une base perdue ferait oublier ce qui appartient à Amiral.
- Convertir le fichier Compose : Amiral devrait comprendre tout son format, alors que le moteur donne le résultat exact.
- Adopter un par un sans suivi commun : un échec au milieu laisserait un projet coupé en deux, sans moyen de revenir.
