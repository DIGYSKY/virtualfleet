# ADR-0027 — Déployer un fichier Docker Compose

- **Statut** : Accepté ; le cadre a été choisi par Lilyan, les détails sont à confirmer
- **Date** : 2026-12-23
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

L'[ADR-0025](0025-deployer-depuis-git.md) déploie un dépôt qui a un Dockerfile : une application, un conteneur. Beaucoup de dépôts décrivent plusieurs services dans un fichier Compose (ticket 186). Ce fichier peut demander bien plus qu'un Dockerfile : un dossier du nœud, le socket de Docker, tous les droits. Or qui l'écrit n'a peut-être aucun droit sur le nœud.

## Décision

**Amiral lit le fichier et crée lui-même les conteneurs.** Il ne lance pas `docker compose`. Chaque service devient une instance ordinaire, `<application>-<service>`, dans le groupe du projet, avec ses mesures, sa console et ses réglages. Une option qu'Amiral ne sait pas appliquer est refusée avec son nom. Celles qui ne changent rien d'essentiel, comme les étiquettes, sont ignorées et signalées.

**Tout reste dans l'application.** Les services partagent un réseau à elle, où ils se connaissent par leur nom. Ses volumes s'appellent `<application>_<volume>`. Un réseau, un volume ou une image qui appartient à autre chose est refusé.

**Les droits qui sortent des conteneurs** sont refusés par défaut. Un administrateur les accorde projet par projet :

| Droit | Ce que le fichier demande |
| --- | --- |
| `privileged` | `privileged: true` |
| `docker_socket` | Le socket de Docker |
| `host_paths` | Un dossier du nœud |
| `host_network` | `network_mode: host` |
| `devices` | Un périphérique ou une carte graphique |
| `capabilities` | Une capacité que Docker ne donne pas d'office |
| `node_ports` | Un port ouvert sur le nœud |

Une version qui demande un droit de plus échoue avant de toucher à ce qui est en ligne. L'interface propose à un administrateur de l'accorder et de redéployer. `node_ports` est à part : sans lui, la version est déployée et ses ports restent à l'intérieur, ce qui suffit derrière un point d'entrée.

**Une version va d'un bloc.** Amiral garde, chiffré avec `secret.key`, le texte du fichier et ses fichiers `.env`. Il construit d'abord toutes les images, puis met les services en ligne dans l'ordre de `depends_on`, conditions comprises. Si l'un d'eux échoue, tous reviennent à la version précédente. Un travail ponctuel, comme la migration d'une base, est relancé à chaque version.

**Les fichiers du dépôt montés dans un service** sont copiés dans un volume propre à la version, en lecture seule : ils avancent et reculent avec elle. Un chemin absent du dépôt devient un volume gardé d'une version à l'autre.

**Les réglages changés dans Amiral restent.** Une nouvelle version n'applique à une instance que ce qui a changé dans le fichier depuis la précédente.

**Les variables** se donnent dans Amiral, visibles ou secrètes. Elles passent avant le `.env` du dépôt. Une variable sans valeur est refusée au lieu de devenir vide en silence.

**Un aperçu avant de créer.** Amiral clone la branche et montre les Dockerfiles, les fichiers Compose, les services, les variables attendues, les droits demandés et ce qu'il ferait autrement. Sans choix, il propose Compose si le fichier est à la racine et construit une image, ou s'il n'y a pas de Dockerfile.

## Ce qui diffère de Docker Compose

- Un seul fichier est lu : `compose.override.yaml`, `include` et l'extension d'un autre fichier ne sont pas suivis.
- Les réseaux du fichier n'en font qu'un.
- Le dossier de travail monté par-dessus ce qui vient d'être construit est ignoré : il ne sert qu'à développer.
- Un volume sans nom est ignoré.
- Un service sans `restart` redémarre avec le nœud (`unless-stopped`).
- Un service a un seul conteneur. Les réplicas s'ajoutent sur sa page.
- `pull_policy: always` télécharge l'image, mais un conteneur dont l'étiquette n'a pas changé n'est pas recréé.

## Conséquences

- Un droit accordé vaut pour toutes les applications du projet. Mieux vaut un projet à part pour celle qui en a besoin.
- Une variable secrète placée dans l'environnement d'un service se voit dans les réglages de son instance, comme aujourd'hui pour toute instance.
- Les fichiers tirés d'une variable gardent la valeur qu'elle avait à la création de leur version.
- Le volume d'un service retiré du fichier reste, avec ses données. Il se supprime à la page « Stockage », même après l'application.
- Augmenter la mémoire ou le processeur d'un service ne demande pas d'accord : seule la VM d'un `deploy-vm.sh` en demandera un.
- Une application garde son genre. Pour passer d'un Dockerfile à Compose, il faut en créer une autre.

## Alternatives écartées

- Lancer `docker compose` : Amiral ne verrait les conteneurs qu'après coup, et ne pourrait ni limiter ce que le fichier demande, ni revenir en arrière proprement.
- Ignorer les options inconnues : l'application tournerait autrement que prévu, sans que personne le sache.
- Un accord par option (tel dossier, tel périphérique) : plus précis, mais un accord à redonner à chaque changement du fichier. À revoir si le besoin se présente.
