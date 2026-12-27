# ADR-0033 — Domaines et sous-domaines

- **Statut** : Accepté
- **Date** : 2026-12-24
- **Décideur** : Lilyan pour OVH, plusieurs accès et domaines, et une adresse IPv4 et une IPv6 sur le point d'entrée ; Claude par délégation pour le reste

## Contexte

Mettre un service en ligne demandait de créer son sous-domaine à la main chez le fournisseur DNS, puis d'ouvrir le port 443 depuis Internet pour obtenir un certificat (ticket 210).

## Décision

- **Un accès, des domaines** : un accès est un compte chez un fournisseur, et il peut y en avoir plusieurs. Chaque domaine à gérer se choisit parmi ceux que l'accès ouvre.
- **OVH d'abord**, par un module à nous dans `internal/dns`, sans dépendance. Un autre fournisseur est un module de plus, derrière la même interface.
- **Clés limitées** : Amiral donne la page d'OVH qui crée des clés valables pour les seuls enregistrements des domaines choisis. Il les vérifie avant de les garder, les chiffre avec `secret.key` et ne les montre plus.
- **Amiral ne touche qu'à ce qu'il a créé.** Il note l'identifiant de chaque enregistrement qu'il crée. Un nom qui en a déjà un est refusé, avec l'adresse où il mène. Si quelqu'un change un enregistrement d'Amiral chez le fournisseur, Amiral le signale et n'y touche plus, jusqu'à « Rétablir » ou `amiral repair` (comme pour une instance, ADR-0009).
- **Où mène un nom** : par défaut à l'adresse publique du nœud, en IPv4 (A) et en IPv6 (AAAA) s'il en a une. Elle est relue toutes les cinq minutes, et les enregistrements suivent. Un domaine ou un sous-domaine peut mener ailleurs.
- **Avec un point d'entrée** : si Amiral gère le domaine et que le nom est libre, le sous-domaine est créé avec le point d'entrée et disparaît avec lui. `dns=off` s'en passe. Le domaine de l'interface (ADR-0028) et celui d'une application (ADR-0025) suivent la même règle.
- **Certificat par le DNS** (DNS-01) quand Amiral gère le domaine : aucun port à ouvrir. Si le fournisseur refuse, Amiral essaie par le port 443, comme avant (ADR-0017).

**Dire si Internet arrive jusqu'au point d'entrée** (ajouté le 2026-12-24, ticket 251 ; Claude par délégation). Un point d'entrée ouvert n'est que « Prêt » : la box ou un pare-feu peut encore bloquer.

- Le nœud résout le domaine, puis se connecte à l'adresse publique trouvée. S'il y retrouve son propre certificat, l'accès est confirmé. Une connexion venue d'Internet dans les dernières 24 heures le confirme aussi. Amiral n'en garde que l'heure, en mémoire.
- Sinon, il affiche « non confirmé », sans alerte : certaines box refusent qu'on revienne par leur adresse publique alors que tout est bien réglé. Il donne les ports à rediriger et l'adresse privée du nœud, lue sur le nœud.
- Un domaine qui mène à une autre machine est signalé sans alerte, car c'est normal derrière un relais.
- Rien n'est dit pour TCP, sans domaine, sur l'adresse locale, ou si le domaine ne mène qu'à des adresses privées.
- Écarté : un service extérieur qui essaierait à notre place. Il faudrait lui donner nos domaines.

## Conséquences

- L'adresse IPv4 d'un nœud derrière une box n'est connue que de l'extérieur : Amiral la demande à Cloudflare (`1.1.1.1/cdn-cgi/trace`), qui n'apprend rien d'autre. Rien n'est demandé si aucun domaine n'est géré, ou si tous mènent à des adresses choisies, sauf pour un point d'entrée dont le domaine mène à une adresse publique où le nœud ne se retrouve pas (ticket 251).
- Si l'adresse n'est plus connue, les enregistrements restent. Une adresse perdue pour de bon n'est retirée qu'après une heure.
- Un domaine dont les serveurs DNS ne sont pas ceux de l'accès est refusé : y écrire n'aurait aucun effet.
- La preuve passe par un enregistrement `_acme-challenge.<nom>`, retiré ensuite. Elle ferait disparaître un nom qui n'existe que grâce à une étoile (RFC 4592) : dans ce cas, Amiral passe par le port 443.
- Les refus d'OVH ne portent pas de code : Amiral les reconnaît à leur texte. S'il change, le refus reste montré, mais avec moins de précision.
- Ne plus gérer un domaine laisse ses enregistrements chez le fournisseur.
- Essayé avec un faux OVH, qui vérifie les signatures et les droits, et avec Pebble. Pas encore avec le vrai OVH : voir [les étapes](../essai-ovh.md).

## Alternatives écartées

- `libdns/ovh` : il ne rend pas les identifiants des enregistrements, sans lesquels on ne sait pas lesquels sont à nous.
- Marquer nos enregistrements par un TXT voisin : visible de tous, et un de plus par nom.
- Certificat pour `*.exemple.fr` : possible maintenant, mais une seule clé vaudrait pour tous les services. À revoir si les limites de Let's Encrypt gênent.
