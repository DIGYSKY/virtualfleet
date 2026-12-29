# ADR-0054 — Onze fournisseurs DNS de plus

- **Statut** : Accepté
- **Date** : 2026-12-27
- **Décideur** : Lilyan pour la liste et son ordre ; Claude par délégation pour le reste

## Contexte

VirtualFleet parle à OVH et à Cloudflare (ADR-0033, ADR-0047). Le ticket 286 en ajoute le plus possible, les plus gros d'abord : GoDaddy, Hostinger, IONOS, Hetzner, Gandi, Infomaniak et Scaleway, puis AWS Route 53, Google Cloud DNS et Azure DNS, puis DigitalOcean.

Six d'entre eux n'ont pas d'enregistrement avec un identifiant, mais un ensemble de valeurs pour chaque nom et chaque type : Hostinger, Hetzner, Gandi, Route 53, Google Cloud et Azure.

## Décision

- **Un seul adaptateur pour les ensembles** (`internal/dns/sets.go`). L'identifiant d'un enregistrement y est ce qu'il dit : « A blog 192.0.2.1 ». Un changement nomme toujours la valeur qui part et celle qui arrive : celles des autres, sous le même nom et le même type, restent.
- **Jamais les requêtes qui remplacent tout** : ni une zone, ni un ensemble entier sans contrôle. Gandi, Hetzner et Hostinger ont des requêtes pour une seule valeur. Route 53, Google Cloud et Azure remplacent l'ensemble d'un coup, et refusent s'il a changé depuis la lecture.
- **Un identifiant qui change** (`dns.Renaming`) : chez ces six-là, et chez GoDaddy et Scaleway qui ne promettent pas qu'il dure, un enregistrement modifié par quelqu'un semble avoir disparu. VirtualFleet cherche alors sous le même nom et le même type une valeur qui n'est pas la sienne, la montre comme « Modifié chez le fournisseur », et ne la remplace que si la personne choisit « Rétablir ».
- **Ce qui n'est pas une simple valeur est montré, jamais changé** : alias, répartition selon le visiteur, contrôle de santé, ressource Azure. Le nom compte comme pris.
- **La durée de vie d'un ensemble qui existe est gardée**. GoDaddy impose au moins 600 secondes et Gandi 300, même pour une preuve de certificat.
- **Le droit d'écrire est vérifié sans rien changer** quand la clé peut en manquer : VirtualFleet demande à retirer un enregistrement qui n'existe pas, sous un nom tiré au hasard ou un identifiant impossible.
- **Les clés qui ouvrent tout le compte sont acceptées, et l'interface le dit** : GoDaddy, Hostinger, IONOS, Infomaniak et DigitalOcean ne savent pas les limiter à un domaine. Chez Hetzner et Google Cloud, elles ouvrent un projet. VirtualFleet ne touche toujours qu'aux domaines choisis.
- **Aucun SDK** : la signature d'AWS et les jetons de Google Cloud et d'Azure tiennent en deux petits fichiers. Les adresses qui reçoivent les clés sont dans le code : ni celle du fichier de clé de Google, ni celle d'une page suivante d'Azure ne sont suivies.

## Conséquences

- Un enregistrement que le propriétaire crée à la main avec exactement la même valeur que le nôtre ne se distingue pas du nôtre, là où l'identifiant est la valeur.
- Une zone privée est ignorée. Deux zones publiques du même nom sont refusées chez Route 53, Google Cloud et Azure : rien ne dit laquelle est en ligne.
- Hostinger refuse un changement quand le même nom a une valeur désactivée, pour ne pas la remettre en ligne : il faut la supprimer là-bas d'abord. Il ne donne pas toujours les serveurs DNS d'un domaine : VirtualFleet ne peut alors pas vérifier que le domaine les utilise.
- Seuls OVH et Cloudflare disent quand une clé expire. Chez GoDaddy, Gandi et Azure, elle expire toujours : l'interface conseille de noter la date.
- Seul le cloud public mondial d'AWS et d'Azure est pris en charge, pas ceux de Chine ou d'un gouvernement.
- **Pas essayé avec un vrai compte.** Chaque pilote est écrit d'après la documentation officielle de décembre 2026, et essayé avec un faux serveur et avec Pebble. Seule la réponse d'IONOS à une clé fausse a été relevée sur le vrai. La signature d'AWS est vérifiée avec un exemple publié par AWS. [Les étapes d'un essai réel](../essai-fournisseurs-dns.md) valent pour tous.

## Alternatives écartées

- **Namecheap** : sa seule requête d'écriture (`setHosts`) remplace tous les enregistrements du domaine et supprime ceux qu'on ne renvoie pas. C'est contraire à la règle de ne toucher qu'aux nôtres. Son API demande aussi 20 domaines ou 50 dollars, et une adresse IPv4 déclarée à la main.
- `libdns` : une dépendance par fournisseur, et des identifiants qui ne sont pas garantis (ADR-0033).
- Refuser les clés qui ouvrent tout le compte : cela exclurait cinq fournisseurs, dont deux des plus gros.
