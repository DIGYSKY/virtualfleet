# ADR-0014 — Mesures de charge et historique

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

L'interface doit montrer la charge du nœud, de ses stockages et de chaque instance, avec un historique d'un an par défaut et une durée réglable. L'autoscaling (EF-52) lira les mêmes mesures. La base d'état ne reçoit ni mesures ni journaux ([ADR-0007](0007-etat-sqlite-embarque.md)), le binaire reste sans cgo ([ADR-0003](0003-go-pur-sans-cgo.md)) et le serveur doit tenir dans 100 Mo de mémoire au repos (ENF-22).

## Décision

- **Relevé** : l'agent lit toutes les 15 secondes les compteurs du nœud (`/proc`, `statfs`), de Docker (`stats` en une fois) et de libvirt (`ConnectGetAllDomainStats`). Il ne renvoie que des compteurs. Le cœur en déduit les débits, comme il le fera pour un agent distant ([ADR-0002](0002-un-binaire-trois-roles.md)).
- **Ce qui est mesuré** : processeur en cœurs utilisés, mémoire sans le cache récupérable, octets par seconde du réseau et du disque. Pour chaque stockage, l'espace occupé.
- **Mémoire d'une VM** : ce que le système invité déclare quand il le fait, sinon ce que QEMU occupe sur le nœud. Les nouvelles VM le déclarent toutes les 10 secondes.
- **Stockages** : un par système de fichiers, même si plusieurs moteurs s'y trouvent, plus les pools libvirt qui ont leur propre espace (LVM, Ceph…).
- **Historique** : une base SQLite à part, `<state-dir>/metrics.db`, en `synchronous=NORMAL`. Quatre finesses, remplies en même temps, avec la moyenne et le pic :

| Un point toutes les | Gardé | Sert à |
| --- | --- | --- |
| 15 s | 2 h | la dernière heure |
| 5 min | 8 jours | le dernier jour, et ce qui a précédé une panne |
| 2 h | 32 jours | le dernier mois |
| 1 jour | la durée réglée, 1 an par défaut | la dernière année et au-delà |

- **Identité** : l'historique suit l'identifiant d'une instance gérée, et le nom d'une instance externe, car Docker Compose change l'identifiant à chaque mise à jour.

## Conséquences

- Environ 3 500 lignes par courbe pour un an, quel que soit l'âge du nœud : quelques dizaines de mégaoctets pour cinquante instances.
- L'historique est jetable. Illisible, il est mis de côté et recommence à zéro ; le serveur démarre quand même. La sauvegarde de l'état n'a pas à le prendre.
- Au-delà de 32 jours, il ne reste qu'un point par jour. Le pic garde la trace des pointes.
- Une coupure de moins de 15 secondes peut passer entre deux relevés.
- Une VM créée avant cette version montre la mémoire vue du nœud, plus haute que celle vue de l'invité.
- Hors de Linux, le nœud lui-même n'est pas mesuré.

## Alternatives écartées

- Tables dans la base d'état : chaque relevé passerait par le seul écrivain et par un `fsync`, et la sauvegarde grossirait pour rien.
- Prometheus à côté : un service de plus à installer. Sa base embarquée : lourde en dépendances et en mémoire.
- Fichiers circulaires à la RRD : la même chose que les quatre finesses, avec un format à écrire et à réparer nous-mêmes.
- `gopsutil` : beaucoup de code pour quatre fichiers de `/proc`.
