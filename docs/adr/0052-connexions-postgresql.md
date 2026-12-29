# ADR-0052 — Connexions des bases PostgreSQL

- **Statut** : Proposé. Contenu de la version 1.1 validé par Lilyan, détails choisis par Claude et à confirmer
- **Date** : 2026-12-27
- **Décideurs** : Lilyan pour le besoin, Claude par délégation pour le détail

## Contexte

PostgreSQL accepte 100 connexions par défaut, puis refuse les suivantes : l'application tombe en panne d'un coup, alors que ni la mémoire ni le processeur ne manquent. Cela arrive surtout quand les réplicas se multiplient, à la main ou tout seuls, car chacun ouvre les siennes. PgBouncer est déjà une option du catalogue ([ADR-0040](0040-catalogue-d-applications.md)), mais rien ne disait quand l'activer.

La question ouverte était : mesurer les connexions réelles, ou estimer « réplicas × connexions de chacun » ?

## Décision

### Les deux, chacun à sa place

- **L'alerte se fonde sur les connexions réelles.** Une estimation dépendrait d'un réglage de l'application que VirtualFleet ne connaît pas.
- **Avant d'ajouter des réplicas, VirtualFleet estime**, à partir de la mesure : la base dit d'où vient chaque connexion, donc combien chaque instance en a. Il prévient si le nombre demandé, ou le maximum de la mise à l'échelle automatique, ferait passer le seuil. C'est un avertissement, jamais un refus.

### La mesure

- Une fois par minute, à part des autres mesures : une base lente ne doit pas les retarder.
- `psql` est lancé dans le conteneur, par sa connexion locale. L'image officielle n'y demande pas de mot de passe : rien ne passe par le réseau. La limite est lue en même temps.
- Une base pleine refuse aussi cette connexion-là. Ce refus vaut « 100 % ».
- Seules les bases installées avec le modèle PostgreSQL du catalogue sont concernées, sur le nœud ou dans la VM d'un projet.

### L'alerte

- Elle s'ouvre à 80 % de la limite. Le seuil se règle dans l'interface et avec `vfctl settings connections-alert=`.
- Elle se ferme dix points plus bas : des connexions vont et viennent sans cesse, et chaque passage du seuil enverrait un message.
- À 95 %, elle revient si elle avait été masquée.
- Si la base ne répond pas, une alerte ouverte le reste. Si la base est arrêtée, elle se ferme.
- Elle propose PgBouncer s'il n'est pas activé. Sinon, elle rappelle de redéployer les applications qui gardent l'adresse directe.
- VirtualFleet n'active pas PgBouncer lui-même : il faut redéployer la base et ses applications, et certaines ont besoin d'une vraie connexion.

## Conséquences

- Un pic de moins d'une minute peut passer inaperçu.
- La mise à l'échelle automatique ne s'arrête pas quand la base est presque pleine : c'est l'alerte qui prévient.
- L'historique des connexions n'est pas gardé.
- Une base qui vient d'un dépôt, d'un autre modèle ou d'ailleurs n'est pas surveillée.
