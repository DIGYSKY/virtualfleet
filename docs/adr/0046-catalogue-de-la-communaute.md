# ADR-0046 — Catalogue de la communauté et logos

- **Statut** : Accepté, complète [ADR-0040](0040-catalogue-d-applications.md)
- **Date** : 2026-12-27
- **Décideur** : Lilyan pour la source, l'absence des modèles à droit sensible et le périmètre ; Claude par délégation pour le reste

## Contexte

Le catalogue proposait huit applications, toutes essayées à la main. C'est peu, et chaque application de plus demande un essai et un suivi. Des collections publiques en ont des centaines, mais personne ne les a essayées avec VirtualFleet, et certaines demandent des droits qui donnent la main sur le nœud.

## Décision

### Deux parties

- **Vérifié** : les applications écrites et essayées une par une. Douze de plus : WordPress, n8n, Immich, Paperless-ngx, Jellyfin, Umami, Grafana, Metabase, Meilisearch, Authentik, Stirling PDF et RabbitMQ.
- **Communauté** : une copie convertie des modèles de Dokploy (licence MIT), avec la mention que personne ne les a essayés. Leur nom commence par `community/`.

### La conversion

- `internal/catalog/convert` lit une copie du dépôt de Dokploy et écrit des modèles du même format que les nôtres. Le résultat est dans ce dépôt, relu comme du code, et dans le binaire. **Rien n'est lu en ligne à l'installation.**
- Un modèle est écarté s'il demande un droit sensible, un dossier du nœud, un port sur le nœud indispensable, une image à construire ou une image sans version précise. Il l'est aussi s'il a plusieurs domaines, aucune page web, ou un mot de passe écrit dans une commande.
- Un mot de passe écrit dans un modèle devient un mot de passe créé par VirtualFleet.
- Une base de données connue reçoit un contrôle de santé, et les programmes qui la nomment l'attendent. Docker relancerait un programme parti trop tôt ; VirtualFleet y verrait un échec.
- Un test relit chaque modèle à chaque changement et échoue si l'un d'eux demande un droit.
- Un modèle qui disparaît de la source reste lisible pour ceux qui l'ont installé, mais ne se propose plus.

### Leurs mises à jour

- Dokploy ne dit pas si une version sait lire les données de la précédente. Quand la version majeure d'une image change, le modèle passe donc à une autre ligne, et l'application installée reste sur la sienne.
- Un nouveau mot de passe ou un nouveau réglage demandé par une version est ajouté au moment de la mise à jour. Les anciens ne changent pas.

### Les logos

- Ils viennent de Dashboard Icons (Apache 2.0) et de Dokploy, et sont servis par l'interface : aucun autre serveur n'apprend ce que l'on regarde.
- Un SVG qui contient un script, un style importé ou un lien vers l'extérieur est refusé. Les grandes images sont réduites.
- Les marques restent à leurs propriétaires. Les logos ne servent qu'à reconnaître une application ou un système, et l'interface le dit. Sans logo, l'initiale le remplace.

## Conséquences

- Le binaire grossit d'environ 6 Mo.
- Les textes de la communauté sont en anglais.
- Une application de la communauté peut ne pas démarrer, ou garder un compte par défaut : l'interface demande de le changer à la première ouverture, et conseille un projet qui a sa propre VM.
- Mettre la partie Communauté à jour se fait avant chaque version de VirtualFleet, à la main, avec une relecture des différences.

## Alternatives écartées

- Lire la collection en ligne : une modification chez un tiers s'installerait sans relecture.
- Garder les modèles à droit sensible avec un avertissement : beaucoup l'accepteraient sans mesurer qu'ils donnent le nœud entier.
- Runtipi (GPLv3), Umbrel et les listes de Portainer (sans licence trouvée) : leur reprise n'est pas claire.
- Afficher les logos depuis un CDN : chaque visite serait connue d'un tiers.
