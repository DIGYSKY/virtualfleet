# Architecture

VirtualFleet est un seul programme en Go, sans dépendance à l'exécution : `vfctl serve` est le serveur, et les autres commandes en sont des clientes.

```text
 navigateur ── HTTPS ──┐                       ┌── Docker Engine ── conteneurs
                       ├── API ── cœur ── agent ┤
 vfctl (CLI) ── socket ┘           │            ├── libvirt ── QEMU/KVM ── VM
                                   │            ├── répartiteur ── points d'entrée
                                 SQLite         └── nftables ── pare-feu des VM
```

- **L'API d'abord.** Le contrat est écrit à la main dans `api/openapi.yaml`. Le serveur Go et le client de l'interface web en sont générés. L'interface n'a aucun accès à part.
- **Le cœur** (`internal/core`) porte les règles : noms, quotas, droits, opérations. Il écrit ce qui est demandé dans SQLite, puis le réconciliateur l'exécute. Ce qui change sans passer par VirtualFleet est signalé, jamais corrigé d'office.
- **L'agent** (`internal/agent`) est ce que le cœur demande à un nœud. Aujourd'hui, il est dans le même processus ; un nœud distant pourra prendre sa place.
- **Les pilotes** (`internal/driver`) parlent à Docker et à libvirt par leurs API, sans lancer leurs commandes.
- **Le répartiteur** (`internal/proxy`) reçoit les visiteurs. Pendant une mise à jour, systemd garde ses ports ouverts.
- **Rien d'essentiel ne dépend de VirtualFleet.** S'il s'arrête, les VM et les conteneurs continuent ; seuls les points d'entrée se taisent.

Chaque choix important a sa [décision](../adr/README.md), avec ses raisons et ce qui a été écarté.

## Les dossiers

| Chemin | Rôle |
| --- | --- |
| `cmd/vfctl` | Point d'entrée, signaux |
| `internal/cli` | Commandes et codes de sortie |
| `api/openapi.yaml` | Contrat de l'API publique, écrit à la main |
| `sdk` | SDK de l'API en cinq langages, écrits par `internal/sdkgen` |
| `internal/api` | API HTTP, `v1` est généré depuis le contrat |
| `internal/mcp` | Outils des agents IA (protocole MCP), qui appellent l'API |
| `internal/client` | Client de l'API, par la socket ou en HTTPS |
| `internal/core` | Règles métier |
| `internal/catalog` | Applications du catalogue : un fichier Compose et une fiche chacune. `community` est écrit par `go run ./internal/catalog/convert`, jamais à la main |
| `internal/instance` | Vocabulaire commun : instance, état, erreurs |
| `internal/credentials` | Jeton d'administration et certificat, créés au premier démarrage |
| `internal/store` | État dans SQLite (`/var/lib/virtualfleet/virtualfleet.db`), migrations |
| `internal/metrics` | Historique de la charge (`/var/lib/virtualfleet/metrics.db`) |
| `internal/visits` | Historique des visites (`/var/lib/virtualfleet/visits.db`) |
| `internal/places` | Pays, ville et fournisseur d'une adresse, d'après une base gardée sur le nœud (`/var/lib/virtualfleet/places`) |
| `internal/reconcile` | Exécute les opérations enregistrées, signale les dérives sans les corriger |
| `internal/agent` | Ce que le cœur demande à un nœud, et sa version locale |
| `internal/inside` | Script qui prépare une VM à contenir des instances gérées |
| `internal/vsock` | Connexions du nœud à ses VM, sans réseau |
| `internal/host` | Charge de la machine elle-même, lue dans `/proc` |
| `internal/traffic` | Vocabulaire du trafic : protocoles, algorithmes, mesures |
| `internal/proxy` | Répartiteur HTTP, TCP et UDP, vérifications de santé |
| `internal/firewall` | Pare-feu des VM, dans une table nftables à part |
| `internal/nodeupdate` | Mise à jour de VirtualFleet : le petit service root qui l'installe ou revient en arrière, et ce que le serveur lui demande |
| `internal/roothelper` | Ce que les services root ont en commun : un ordre par socket, et des fichiers écrits en une fois |
| `internal/nodebridge` | Pont Linux du nœud : le petit service root qui change le réseau, et ce que le serveur lui demande |
| `internal/certs` | Certificats obtenus par ACME, ou fournis |
| `internal/backup` | Format des sauvegardes : compression, chiffrement, lecture et écriture dans un dossier ou un stockage S3 |
| `internal/s3` | Client S3, réduit à ce que demandent les sauvegardes |
| `internal/sigv4` | Signature des requêtes S3 et AWS |
| `internal/units` | Tailles lisibles, `512M` ou `2G` |
| `internal/server` | Cycle de vie du serveur, socket Unix et HTTPS |
| `internal/session` | Accès par HTTPS : jeton d'administration ou session du navigateur |
| `internal/access` | Qui appelle, avec quel rôle |
| `internal/accounts` | Comptes, rôles, mots de passe, double authentification, invitations, jetons d'API |
| `internal/vault` | Chiffrement des secrets de la base |
| `internal/web` | Sert l'interface web, embarquée dans le binaire |
| `web` | Interface web en React et système de design, cliente de l'API |
| `internal/doctor` | Ce que `vfctl doctor` vérifie |
| `internal/setup` | Ce que `vfctl setup` installe et règle |
| `internal/systemd` | Garde les ports ouverts pendant un redémarrage |
| `internal/driver` | Ce qu'un moteur doit offrir. `docker` et `libvirt` en sont les pilotes |
| `internal/version` | Version et commit du binaire |
| `packaging` | Paquet Debian, service, dépôt `apt` |
| `test/integration` | Tests contre de vrais moteurs |
| `docs/adr` | [Décisions d'architecture](../adr/README.md) |

## Développer

Il faut Go 1.27 (la version exacte est dans `go.mod` et se télécharge seule), `make`, Node 22.12 ou plus et pnpm.

```sh
make web-build    # l'interface, que le programme embarque
make build        # bin/vfctl
make check        # tout ce que l'intégration continue vérifie en conteneur
make generate     # après un changement de api/openapi.yaml
bin/vfctl serve --socket /tmp/virtualfleet.sock --state-dir /tmp/virtualfleet --log-format text
```

Pour l'interface ([ADR-0012](../adr/0012-interface-web-v1-react.md), [ADR-0013](../adr/0013-bibliotheques-de-l-interface.md)) :

```sh
make web-deps                 # une fois, et après un changement de dépendances
make web-check                # format, types, exemples et accessibilité, catalogue
make web-browsers             # les mêmes essais dans Firefox et dans WebKit, le moteur de Safari
make web-e2e                  # quelques parcours dans un navigateur, contre un vrai serveur (Linux ; VF_VMS=no sans libvirt)
cd web && pnpm dev            # avec l'API de « vfctl serve » sur le port 7443
cd web && pnpm storybook      # le catalogue des composants, sur http://localhost:6006
```

Les essais ouvrent Chromium : `cd web && pnpm exec playwright install chromium-headless-shell` l'installe.

`make test-integration` demande une machine Linux avec Docker, libvirt et KVM. `make deb` fabrique le paquet, avec `dpkg-deb`.

Les commits suivent [Conventional Commits](https://www.conventionalcommits.org/fr/). Voir aussi [comment contribuer](../../CONTRIBUTING.md#contribuer).
