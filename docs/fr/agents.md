# Agents IA

Un agent IA, comme Claude Code, peut se servir de VirtualFleet : lire l'état du serveur et les journaux, redémarrer une instance, déployer une application. Ce qui crée, modifie ou supprime attend votre accord.

## Ce que fait un agent

| L'agent veut | Ce qui se passe |
| --- | --- |
| Lire | Fait tout de suite |
| Démarrer, arrêter, redémarrer, retirer une instance du trafic pour un temps, annuler un déploiement ou une routine | Fait tout de suite, sauf avec `ask-to-operate=yes` |
| Déployer, revenir à une version, lancer un aperçu | Fait tout de suite, sauf avec `ask-to-deploy=yes` |
| Créer, modifier, supprimer, sauvegarder, restaurer, lancer une routine | Attend l'accord d'un administrateur |
| Comptes, jetons, audit, secrets, accès enregistrés, console, pare-feu, réglages, mises à jour | Refusé, même avec un accord |

Le rôle de son jeton reste un plafond :

- `viewer` : il lit, et rien d'autre.
- `operator` : il lit, démarre, arrête et déploie. Il ne peut rien demander de plus.
- `admin` : il peut aussi demander le reste.

Cette limite tient au jeton. Elle est la même si l'agent passe par `vfctl` ou par l'API.

## Créer son jeton

Dans l'interface : Réglages, « Jetons d'API », puis cochez « Pour un agent IA ». Ou sur le nœud :

```sh
sudo vfctl add token claude agent=yes role=admin
sudo vfctl add token claude-prudent agent=yes role=admin ask-to-deploy=yes ask-to-operate=yes   # demande aussi avant de déployer et d'arrêter
```

Ces deux options sont des cases à cocher dans l'interface. L'agent sait lesquelles s'appliquent à lui : `vfctl whoami` les donne aussi. Elles se choisissent à la création du jeton.

Un jeton par agent : l'audit dit alors lequel a fait quoi, et vous pouvez en révoquer un seul.

## Connecter l'agent

### Par l'adresse de l'interface

Il faut que l'interface ait [un domaine et un certificat reconnu](installation.md#ouvrir-linterface-ailleurs) : les agents refusent le certificat que VirtualFleet se fait lui-même, sauf si vous leur en donnez [une copie](#avec-le-certificat-de-virtualfleet). Pour Claude Code :

```sh
claude mcp add --transport http virtualfleet https://fleet.example.org/mcp --header "Authorization: Bearer vf_…"
```

Pour un autre agent, donnez la même adresse et le même en-tête.

### Avec le certificat de VirtualFleet

Sans domaine, sur votre réseau local ou à travers un tunnel SSH, l'agent doit connaître le certificat du serveur. Copiez-le sur votre poste : ce n'est pas un secret.

```sh
ssh root@192.168.1.10 cat /var/lib/virtualfleet/tls.crt > ~/virtualfleet.crt
```

Claude Code le lit dans la variable `NODE_EXTRA_CA_CERTS`, à donner dans `~/.claude/settings.json`, avec le chemin complet :

```json
{ "env": { "NODE_EXTRA_CA_CERTS": "/Users/vous/virtualfleet.crt" } }
```

Ajoutez ensuite le serveur comme ci-dessus, avec une adresse que le certificat connaît : `localhost` à travers un tunnel, ou l'adresse locale qu'avait le serveur à l'installation. Les autres agents écrits en Node.js lisent la même variable. N'utilisez pas `NODE_TLS_REJECT_UNAUTHORIZED=0` : l'agent donnerait alors son jeton à n'importe quel serveur.

### Par SSH, sans domaine

`vfctl mcp` parle à l'agent sur l'entrée et la sortie standard. Créez sur le serveur un compte qui ne sert qu'à cela, avec une clé SSH limitée à cette commande :

```sh
sudo useradd --create-home --groups virtualfleet agent
sudo install -d -o agent -g agent -m 700 /home/agent/.ssh
sudo vfctl add token claude agent=yes role=admin | sudo install -o agent -m 600 /dev/stdin /home/agent/token
echo 'command="vfctl mcp --token-file /home/agent/token",restrict ssh-ed25519 AAAA…' | sudo tee /home/agent/.ssh/authorized_keys
```

Puis, sur votre poste, avec cette clé :

```sh
claude mcp add virtualfleet -- ssh -i ~/.ssh/virtualfleet-agent agent@192.168.1.10
```

**Ne donnez pas à un agent un terminal sur le serveur** avec `root`, `sudo`, le groupe `virtualfleet` ou le groupe `docker` : il aurait tous les droits, et rien de cette page ne le retiendrait.

## Répondre à une demande

Quand un agent demande, une alerte s'ouvre et part sur vos [notifications](monitoring.md). La page « Demandes des agents », dans Suivi, montre ce que le serveur prévoit et la demande exacte. Sur le nœud :

```sh
sudo vfctl requests                           # celles qui attendent
sudo vfctl requests k3m9x2ab                  # tout ce que contient l'une d'elles
sudo vfctl accept k3m9x2ab
sudo vfctl refuse k3m9x2ab --reason "pas avant ce soir"
```

- Accepter exécute la demande, une seule fois. L'agent n'a rien à refaire.
- Une demande expire après 24 heures.
- Si la situation a changé depuis, rien n'est fait : l'agent doit demander de nouveau.
- Seul un administrateur répond, jamais un jeton.

Lisez la demande exacte avant d'accepter : une commande, un script ou une image choisis par l'agent s'exécuteront sur votre serveur.

## Les secrets

Un agent ne lit ni les secrets, ni les mots de passe, ni les valeurs des variables : il voit `(hidden)`. Les secrets que VirtualFleet connaît sont aussi masqués dans les journaux. Il reste des limites :

- Un secret qu'un programme écrit sous une autre forme, comme du base64, n'est pas reconnu. Un secret de moins de 6 caractères non plus.
- Un agent qui peut pousser du code dans le dépôt d'une application peut y mettre un programme qui écrit ses secrets. Utilisez `ask-to-deploy=yes` dans ce cas.
- Ce que lit un agent part chez le fournisseur de son modèle, journaux compris.

## Ce que l'agent doit savoir

Le [guide pour les agents](../agent-guide.md), en anglais, est à donner tel quel à un agent qui passe par `vfctl` ou par l'API : commandes, réponses en JSON, codes de sortie et erreurs. Avec le protocole MCP, il n'en a pas besoin : VirtualFleet lui explique tout à la connexion.

## Savoir ce qu'il a fait

```sh
sudo vfctl audit --actor claude               # ses actions, ses demandes et ce qui lui a été refusé
sudo vfctl delete token claude                # lui retirer l'accès aussitôt, et annuler ses demandes
```

L'audit donne aussi, pour chaque action acceptée, le numéro de la demande et qui l'a acceptée. Les raisons de ces choix : [ADR-0069](../adr/0069-agents-ia.md) et [ADR-0071](../adr/0071-accord-d-une-personne.md).
