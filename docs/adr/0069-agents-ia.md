# ADR-0069 — Donner un accès aux agents IA

- **Statut** : Accepté ; la limite sur le jeton, les deux accès et ce que l'agent fait seul sont choisis par Lilyan le 2027-01-01. Le détail, opération par opération, reste à confirmer. Complété le 2027-01-02 après le premier essai de Lilyan : `ask-to-operate`, et un agent qui connaît ses limites
- **Date** : 2027-01-01
- **Décideur** : Lilyan, et Claude par délégation
- **Complète** : [ADR-0018](0018-comptes-et-audit.md), [ADR-0019](0019-un-jeton-n-admet-personne.md)

## Contexte

Un agent IA, comme Claude Code, sait lire des journaux, comprendre une panne et la réparer. Il peut aussi se tromper, ou obéir à une phrase trouvée dans un journal. Il faut qu'il puisse se servir de VirtualFleet sans qu'une erreur coûte cher (ticket 357).

## Décision

**La limite tient au jeton, pas à l'outil.** Un jeton peut être fait pour un agent (`agent=yes`). L'API applique la même limite à ce jeton quel que soit le chemin : le protocole des agents, `vfctl`, un SDK ou `curl`.

**Le rôle du jeton reste un plafond.** Un agent `viewer` lit. Un agent `operator` lit, démarre, arrête et déploie. Seul un agent `admin` peut aussi demander le reste, qui attend l'accord d'une personne ([ADR-0071](0071-accord-d-une-personne.md)).

**Chaque opération de l'API est classée, et ce qui ne l'est pas est fermé.** Un test refuse une nouvelle opération sans classement.

| Ce que demande l'agent | Réponse |
| --- | --- |
| Lire | Fait tout de suite |
| Démarrer, arrêter, redémarrer, retirer du trafic pour un temps, annuler un déploiement ou une routine | Fait tout de suite, ou après accord si le jeton le demande (`ask-to-operate=yes`) |
| Déployer, revenir à une version, lancer un aperçu | Fait tout de suite, ou après accord si le jeton le demande (`ask-to-deploy=yes`) |
| Créer, modifier, supprimer, sauvegarder, restaurer, lancer une routine | Attend l'accord d'une personne |
| Comptes, jetons, audit, secrets, accès enregistrés, console, pare-feu, réglages, mises à jour | Toujours refusé |

**L'agent ne lit aucun secret.** Les valeurs des variables et les mots de passe écrits dans une commande sont remplacés par `(hidden)`. Les secrets que VirtualFleet connaît sont aussi masqués dans les journaux et dans toutes les réponses.

**Deux accès au protocole MCP**, avec les mêmes outils :

- `/mcp`, en HTTP, à l'adresse de l'interface. Il n'accepte que le jeton d'un agent.
- `vfctl mcp`, sur l'entrée et la sortie standard, lancé sur le nœud ou à travers SSH. Il sert quand l'interface n'a pas de certificat reconnu, que les agents refusent.

**Sur la socket du nœud, un jeton présenté compte.** Sans jeton, la socket donne tous les droits, comme avant. Avec un jeton, la requête n'a que ceux du jeton.

**Peu d'outils, et un accès au reste.** Les gestes courants ont chacun leur outil. Trois autres cherchent, décrivent et appellent n'importe quelle opération ouverte aux agents, lue dans le contrat de l'API. Une nouvelle opération y apparaît donc seule.

**L'agent connaît ses limites avant d'agir.** La session donne les options de son jeton. Les outils disent, pour ce jeton, ce qui attend un accord, et ne décrivent pas les champs qui lui sont fermés. Sans cela, il annonce à la personne des droits qu'il n'a pas.

**Les réponses des outils sont courtes.** Une recherche ne rend que ce qui convient vraiment, et la description d'un long corps est abrégée : l'agent demande ensuite le détail des champs utiles.

**Ce que lisent les outils est annoncé comme des données**, pas comme des consignes. Les journaux le répètent à chaque lecture.

**Le SDK officiel de MCP en Go est ajouté** (`github.com/modelcontextprotocol/go-sdk`). Il suit les versions du protocole, qui change souvent, et porte les deux transports. Ses licences, MIT et Apache 2.0, conviennent. Le serveur est sans état : il ne garde aucune session.

## Conséquences

- L'audit distingue les agents : il donne le nom du jeton, et qui a accepté.
- **Un agent qui a un terminal `root` sur le nœud contourne tout.** La documentation montre une clé SSH limitée à `vfctl mcp`.
- Un secret transformé, par exemple en base64, n'est pas reconnu dans un journal. Un secret de moins de 6 caractères non plus.
- Un agent qui peut pousser dans le dépôt d'une application peut y déployer un programme qui lit les secrets de cette application. `ask-to-deploy=yes` met une personne entre les deux.
- Annoncer les journaux comme des données aide un agent, mais ne garantit rien : c'est la limite du jeton qui protège.
- Le programme grossit du SDK et de ses dépendances.

## Alternatives écartées

- **Limiter dans le serveur MCP seulement** : le même jeton, avec `vfctl`, aurait tout permis.
- **Un outil par opération** : plus de cent outils rempliraient la mémoire de l'agent avant qu'il ne commence.
- **Écrire le protocole soi-même** : il faudrait suivre chacune de ses versions.
- **Laisser l'agent lire les secrets avec un accord** : un secret lu par un agent part chez le fournisseur de son modèle.
