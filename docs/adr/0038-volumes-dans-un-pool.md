# ADR-0038 — Volumes de conteneurs dans un pool

- **Statut** : Accepté ; le besoin est au cahier des charges, les détails sont à confirmer par Lilyan
- **Date** : 2026-12-24
- **Décideur** : Claude, par délégation de Lilyan
- **Modifie** : [ADR-0021](0021-reseaux-et-stockage.md), qui avait écarté les volumes Docker dans un pool

## Contexte

Un volume naît avec le conteneur qui le demande, et lui appartient. Il est rangé chez Docker, souvent sur le disque du système. EF-62 (ticket 40) demande des volumes créés dans un pool, donc sur le disque de son choix, et attachables à plusieurs instances. L'ADR-0021 proposait de monter un dossier du nœud à la place. Mais Amiral ne sauvegarde pas ces dossiers, ne les montre pas, et chacun doit connaître leur chemin.

## Décision

**Un volume peut être créé pour lui-même**, sans instance. Il n'appartient alors à aucune : supprimer une instance ne le supprime jamais, même quand on demande d'effacer ses volumes. Un conteneur l'utilise par son nom, comme les autres.

**Dans un pool, ses fichiers sont dans `<dossier du pool>/amiral-volumes/<nom>`.** Pour Docker, c'est un volume local ordinaire, monté depuis ce dossier. Compose, `docker run` et les sauvegardes d'Amiral le voient donc comme un volume. Le pool peut être celui d'Amiral ou un autre du nœud, s'il est un dossier et qu'il est démarré.

**Le pool est facultatif** : un nœud sans KVM n'en a pas. Docker range alors le volume chez lui.

**Seul root traverse `amiral-volumes`**, comme pour les volumes que Docker garde : les fichiers d'un conteneur ne sont pas lisibles par tous les comptes du nœud.

**Supprimer un volume d'un pool laisse ses fichiers**, et Amiral dit où ils sont. C'est la règle des pools : les retirer garde leur dossier. Créer de nouveau le volume retrouve les fichiers. Un volume rangé chez Docker est effacé, puisque Docker ne sait pas faire autrement.

**Un disque absent ne donne pas un volume vide.** Amiral ne crée pas le dossier du pool s'il manque, et Docker refuse de démarrer un conteneur dont le volume n'a plus son dossier. Si Docker a oublié le volume (`docker volume prune -a`), Amiral le refait au même endroit avant de créer un conteneur qui l'utilise. Sinon, Docker en ferait un vide, chez lui.

## Conséquences

- La sauvegarde d'un conteneur copie aussi ses volumes de pool. La restauration sur place est refusée, car d'autres peuvent s'en servir ; à côté, elle les remplit dans de nouveaux volumes.
- Docker ne mesure pas ces volumes : leur taille n'est pas affichée. La place du pool l'est.
- Un pool ne se retire pas tant qu'il a des volumes de conteneurs.
- Rien n'empêche deux conteneurs d'écrire en même temps dans le même fichier. C'est aux programmes de s'entendre.
- Un volume ne va pas dans un conteneur qui tourne à l'intérieur d'une VM.

## Alternatives écartées

- Effacer les fichiers avec le volume : une erreur de nom sur un volume partagé perdrait les données de plusieurs instances.
- Un pilote de volumes Docker à part : un programme de plus à installer, pour le même résultat.
- Donner une taille maximale à un volume : le système de fichiers doit avoir des quotas, ce qui dépend du nœud.
