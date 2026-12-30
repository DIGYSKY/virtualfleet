# ADR-0021 — Réseaux et stockage

- **Statut** : Accepté, à confirmer par Lilyan
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Amiral montrait les réseaux et les volumes sans pouvoir agir dessus. La v1 demande de créer des réseaux NAT, isolés et en pont, de gérer les pools, les volumes et les images, et de libérer la place prise (EF-60 à EF-63). Un nœud a souvent un réseau réglé par ailleurs (NetworkManager, netplan) et des volumes que d'autres programmes ont créés.

## Décision

### À qui appartient quoi

- La règle de l'[ADR-0008](0008-ressources-gerees-externes-lecture-seule.md) vaut pour les réseaux et les pools : Amiral supprime seulement ce qu'il a créé et qu'il connaît. Un réseau Docker porte une étiquette ; un réseau et un pool libvirt portent l'identifiant connu de la base comme UUID.
- Un volume appartient à l'instance pour laquelle il a été créé, même après sa suppression. Le reste est montré en lecture seule.
- Une image n'a pas de propriétaire : tout se télécharge de nouveau. N'importe quelle image Docker sans utilisateur peut être supprimée, après accord. Une image construite sur le nœud est signalée, car elle serait perdue. Côté VM, seules les images gardées par Amiral peuvent l'être.
- Rien de ce qui sert ne se supprime, y compris par une instance à l'arrêt ou par un disque qui dépend d'un autre. Le moteur est interrogé au moment d'agir, et pas seulement la base.

### Réseaux

- Un réseau est à un moteur : « pour des conteneurs » ou « pour des VM ». Relier les deux demanderait un pont partagé entre Docker et libvirt, avec deux serveurs d'adresses.
- **NAT** et **isolé** : Amiral propose une plage libre de `10.84.0.0/16`, par `/24`, et refuse celle qui recouvre un réseau, une carte ou une route du nœud. Pour des VM, le DHCP donne les trois premiers quarts de la plage ; le dernier est pour les adresses fixes.
- **Pont** : macvlan pour des conteneurs, macvtap ou pont existant pour des VM. **La configuration réseau du nœud ne change jamais** : la modifier à distance peut couper l'accès au nœud. Le nœud et ces instances ne se joignent donc pas, sauf sur un pont existant, et l'interface le dit avant la création. (Modifié le 2026-12-28 : VirtualFleet peut créer ce pont, à la demande et avec un retour arrière automatique, voir l'[ADR-0059](0059-pont-du-noeud.md).)
- Docker choisit les adresses d'un macvlan sans parler au DHCP du réseau local. Il faut donc donner une plage hors de celle du DHCP.
- Une carte Wi-Fi est refusée : elle n'accepte qu'une adresse MAC.
- L'IPv6 et le pare-feu des VM sont venus ensuite ([ADR-0034](0034-ipv6-et-pare-feu.md)).

### Stockage

- Le pool de VirtualFleet porte le nom de la machine, pris à sa création (ajouté le 2026-12-27). VirtualFleet le reconnaît à son dossier, `/var/lib/libvirt/images/virtualfleet` : il garde donc son nom, et ses disques, si la machine en change. Si ce nom est déjà pris par un autre pool ou n'est pas utilisable, il s'appelle `virtualfleet`.
- Un pool est un dossier du nœud. Le retirer garde le dossier, et demande qu'il soit vide.
- La taille des volumes Docker demande de lire tous leurs fichiers. Elle est donc lue en arrière-plan, et gardée une minute.
- Les anciennes versions d'images que rien n'utilise se suppriment d'un coup, sur demande et après la liste de ce qui part. Une version est ancienne quand le nœud en a une plus récente ; une image demandée par son empreinte n'en est pas une si elle est la seule de son dépôt.
- Le téléchargement d'une image de VM ne fait attendre que les VM qui demandent la même.
- Chercher des mises à jour d'images apprend aux registres quelles images le nœud possède. Depuis la 1.3 (ticket 356), la recherche se fait aussi une fois par jour, tant que l'alerte des images est allumée, pour les seules images des conteneurs de VirtualFleet. Une alerte unique dit lesquelles sont en retard ; rien ne se télécharge ni ne se remplace sans un clic. Le remplacement est une modification sans changement de réglage : l'image est retéléchargée, et l'ancien conteneur revient si le nouveau ne démarre pas. La version publiée est gardée avec celle que le nœud avait alors : dès que le nœud en a une autre, la réponse du registre ne compte plus.

### Droits

Lire est ouvert à tous les rôles. Créer et supprimer demandent un administrateur, et s'inscrivent dans l'audit.

## Conséquences

- Un point d'entrée ne peut pas mener à une instance en pont, sauf sur un pont existant.
- L'adresse d'une VM en pont n'est connue que si son agent invité répond. Elle est seulement affichée : une VM peut mentir.
- Changer la plage d'un réseau demande d'en créer un autre.

## Alternatives écartées

- Créer un pont Linux et y déplacer la carte du nœud : le seul moyen que le nœud et les instances se joignent, mais une erreur coupe l'accès au nœud. La documentation peut l'expliquer à qui veut le faire.
- Volumes Docker dans un pool choisi : Docker ne connaît pas les pools. Un dossier du nœud (`volume=/srv/data:/data`) répond au même besoin.
- Nettoyage automatique des images et volumes sans utilisateur : le gain de place ne vaut pas le risque de perdre des données.
