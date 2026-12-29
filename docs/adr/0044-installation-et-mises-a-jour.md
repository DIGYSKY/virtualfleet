# ADR-0044 — Installation, service et mises à jour

- **Statut** : Accepté, complète [0016](0016-points-d-entree-et-replicas.md)
- **Date** : 2026-12-24
- **Décideur** : Lilyan pour les systèmes, l'installation de Docker et de libvirt, `apt`, GitHub et la licence ; Claude par délégation pour le reste

## Contexte

Amiral n'avait ni paquet, ni service, ni version publiée. Redémarrer `amiral serve` coupait les points d'entrée, donc chaque mise à jour refusait des visiteurs. Le pare-feu des VM n'était en place qu'une fois Amiral démarré.

## Décision

- **Un paquet Debian**, pour Debian 13, Ubuntu 24.04 et Ubuntu 26.04, en x86 64 bits. Le même pour les trois : le programme n'a aucune dépendance à l'exécution, sauf `nft`.
- **Un dépôt `apt` signé, sur GitHub Pages**, fait des dix dernières versions. Une clé réservée à cet usage le signe, dans un environnement GitHub qui demande un accord ([0057](0057-cle-des-paquets.md) dit laquelle). Un script d'une ligne l'ajoute, puis installe.
- **Le paquet n'installe pas les moteurs.** `amiral setup` le propose, avec un oui ou un non pour chacun : Docker depuis son dépôt officiel, à cause des failles des versions des distributions (ADR-0025), libvirt et QEMU depuis la distribution. Un moteur déjà là ne change jamais. Un moteur absent n'est pas une panne : l'interface ne signale que ceux qui sont installés, ou dont une instance a besoin (ajouté le 2026-12-28, ticket 299).
- **Relancer `setup` ne redémarre VirtualFleet que s'il le faut** (ajouté le 2026-12-28, ticket 297) : quand il a une nouvelle adresse à lire, ou un moteur dont il n'a pas encore le groupe. `setup --show` redonne l'adresse et le code d'installation sans rien changer.
- **L'interface s'ouvre au réseau local si on l'accepte**, en HTTPS et en IPv4 seulement : à la maison, une adresse IPv6 est souvent joignable depuis tout Internet. Si le nœud a une adresse publique, la réponse conseillée devient non.
- **Un compte à part**, `amiral`, dans les groupes `docker` et `libvirt`, avec trois droits de `root` : le réseau (`CAP_NET_ADMIN`), les ports 80 et 443 (`CAP_NET_BIND_SERVICE`), et les fichiers que libvirt et les groupes de contrôle gardent pour `root` (`CAP_DAC_OVERRIDE`). Les groupes sont revus à chaque démarrage, car un moteur peut arriver après Amiral.
- **systemd garde les ports** pendant un redémarrage (« file descriptor store »). Les visiteurs s'y mettent en attente, et la nouvelle version les sert. L'ancienne finit d'abord les requêtes en cours, pendant 20 secondes au plus. Les premiers visiteurs attendent aussi la première vérification de santé.
- **Le pare-feu des VM est écrit dans un fichier**, qu'un petit service remet au démarrage du nœud, avant libvirt.
- **`amiral doctor` ne fait que regarder**, et donne la commande qui corrige.
- **Retirer le paquet, même avec `purge`, laisse `/var/lib/amiral`** : il contient la seule clé des sauvegardes.

## Conséquences

- Une mise à jour ne refuse aucun visiteur, mais les fait attendre. Une connexion longue est coupée après 20 secondes. Ceci remplace ce que l'ADR-0016 disait d'un redémarrage.
- Le compte à part évite des accidents, pas une attaque : le groupe `docker` vaut `root`. Il en va de même du groupe `amiral`, qui ouvre la ligne de commande sans `sudo`.
- `CAP_DAC_OVERRIDE` ne vaut rien sur un NAS en NFS : le compte `amiral` doit pouvoir y écrire.
- Un libvirt qui ne répond plus ne retient plus l'arrêt.
- Chaque version contient la liste de ce qu'elle embarque (CycloneDX), les licences, et une preuve de l'endroit où elle a été construite.
- GitHub Pages limite un site à 1 Go et à environ 100 Go par mois, et interdit d'y vendre. Le dépôt peut déménager avec la même clé.

## Alternatives écartées

- Tourner en `root` : plus simple, mais une erreur d'Amiral pourrait alors écrire partout.
- Remplacer le processus sans l'arrêter, ou séparer le répartiteur dans un autre service : pas de coupure des connexions longues, mais deux versions à faire cohabiter.
- Faire dépendre le paquet de Docker et de libvirt : l'un des deux peut être de trop, et le Docker des distributions est trop ancien.
- Un `.rpm` et l'architecture ARM : pas demandés pour le moment.
- `reprepro` ou `aptly` : un dépôt d'un seul paquet tient en quatre fichiers.
