# ADR-0068 — Poste de contrôle de la sécurité

- **Statut** : Accepté ; le contenu et la lecture seule d'abord sont choisis par Lilyan le 2027-01-01, les gravités restent à confirmer
- **Date** : 2027-01-01
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

VirtualFleet savait ce qu'il publie, pas ce que le serveur expose vraiment : une base installée à la main, un port ouvert par Docker par-dessus UFW, une VM sans pare-feu (ticket 412). Or le compte `virtualfleet` ne voit ni le programme d'un port, ni les règles du pare-feu : il faut `root`.

## Décision

**Une page « Sécurité », pour les administrateurs seulement**, dit ce qui écoute sur le serveur, d'où on peut le joindre, ce qui protège le serveur et ses VM, et surtout **ce qu'il faut corriger**, du plus grave au moins grave, avec le geste qui corrige. `vfctl security` dit la même chose.

**Un service à part lit ce qui demande `root`**, sur le modèle du pont du nœud ([ADR-0059](0059-pont-du-noeud.md)). Il ne démarre que le temps d'une question, n'en connaît qu'une, sans aucun paramètre, et ne peut écrire nulle part. Sans lui, la page marche encore, sans le nom des programmes.

**D'où un port est joignable se déduit des vraies règles**, pas du nom du pare-feu : VirtualFleet suit un paquet imaginaire, venu d'Internet puis du réseau local, dans les règles d'iptables et de nftables, y compris celles que Docker ajoute. Une règle qu'il ne sait pas lire, ou qui ne vise que certaines adresses, donne « en partie » : jamais une fausse assurance.

**« Joignable depuis Internet » reste une déduction**, et la page le dit. Une box ou le pare-feu d'un hébergeur peuvent bloquer avant le serveur, ou lui rediriger des ports. Rien n'est demandé à un service extérieur. Un point d'entrée déjà vu depuis Internet par son domaine fait exception : c'est alors une certitude.

**Les gravités :**

| Point | Gravité |
| --- | --- |
| Base de données joignable | Grave depuis Internet, moyen depuis le réseau local ou en partie |
| Docker qui accepte des ordres d'autres machines | Grave |
| VM sans pare-feu sur un réseau relié à l'extérieur | Grave avec une IPv4 publique, sinon moyen |
| Conteneur privilégié, ou qui tient le socket de Docker | Grave s'il est joignable depuis Internet, sinon moyen |
| Point d'entrée public sans HTTPS | Moyen |
| Administrateur sans double authentification | Moyen |
| Jeton administrateur sans fin | Moyen |
| Adresse publique sans pare-feu | Moyen |
| VirtualFleet en retard | Moyen |
| Images en retard | Léger |

**Un point s'accepte avec une raison.** Il quitte la liste, mais reste visible plus bas avec qui l'a accepté et pourquoi. VirtualFleet garde l'empreinte de la situation : si le port, la portée ou la gravité change, le point revient. Accepter demande un compte : ni jeton d'API, ni routine.

**Un point grave ouvre une alerte**, une seule pour tous, qui se ferme quand ils sont corrigés ou acceptés. VirtualFleet regarde toutes les 5 minutes. Ceux qui ne sont pas administrateurs voient l'alerte, pas ce qu'elle vise : ce serait une liste de ce qu'il faut attaquer. Un agent IA ([ADR-0069](0069-agents-ia.md)) n'a ni la page, ni ce détail, même avec un jeton administrateur.

## Conséquences

- Un point qui dépend d'une lecture ratée manque, et la page le dit. L'alerte, elle, ne se ferme pas pour autant.
- Une base est reconnue à son programme, ou à son port habituel derrière Docker. Sur un autre port, dans un conteneur, elle passe inaperçue.
- Les ports ouverts à l'intérieur des VM ne sont pas lus : seul leur pare-feu est regardé.
- La page ne change rien au serveur. Le pare-feu du nœud se règle dans une décision à part (ticket 413).

## Alternatives écartées

- **Essayer les ports depuis l'extérieur** : il faudrait un service sur Internet, qui saurait ce que chaque serveur expose.
- **Lancer un outil d'audit existant** : il connaît le système, pas les instances, les points d'entrée ni les comptes de VirtualFleet, et ne dit pas le geste qui corrige ici.
- **Donner plus de droits au serveur** : une faille de l'interface donnerait alors aussi ces droits.
- **Lire `ufw status`** : il ne montre pas les ports que Docker ouvre par-dessus, qui sont justement le piège.
