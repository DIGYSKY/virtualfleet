# ADR-0045 — Nom définitif : VirtualFleet

- **Statut** : Accepté
- **Date** : 2026-12-27
- **Décideur** : Lilyan pour le nom, les éditions et la commande ; Claude par délégation pour la façon de les appliquer

## Contexte

« Amiral » était un nom de code. Un nom public devait être choisi avant la première version (question Q7 du cahier des charges, ticket 100). Il est inscrit dans la commande, le paquet, les dossiers, mais aussi dans ce que le logiciel laisse dans Docker et libvirt : le changer après publication demanderait une reprise chez chacun.

## Décision

- **VirtualFleet**, en deux éditions : **VirtualFleet Core**, libre, et **VirtualFleet Enterprise**, payante. Ce dépôt est Core.
- **`vfctl`** est la commande. `vfleet` est écarté : un outil voisin, une console pour VMware, porte déjà ce nom.
- **`virtualfleet`** nomme tout ce qui est installé ou enregistré : paquet, service, compte, groupe, dossiers, base, étiquettes Docker (`virtualfleet.*`), métadonnées libvirt (`urn:virtualfleet:metadata:1`), pool, table du pare-feu, images construites (`localhost/virtualfleet/…`).
- **`vf`** sert à ce qu'on tape dans un script : variables `VF_…`, commentaires `# vf:`, `# vf-input` et `# vf-secret`, jetons `vf_…`.
- **`apt.virtualfleet.fr`** est l'adresse du dépôt `apt`, servie par GitHub Pages. Elle est écrite sur chaque machine installée : un domaine à soi permet de changer d'hébergeur sans toucher aux machines.
- **Le module Go** est `github.com/DIGYSKY/virtualfleet`, d'après le futur dépôt public.

### Reprendre une installation faite sous l'ancien nom

Rien n'a été publié sous le nom d'Amiral, et la seule installation connue n'a ni VM ni conteneur. Au démarrage, `vfctl serve` donne donc à `amiral.db` et à ses copies leur nouveau nom, dans le même dossier. Comptes, réglages, accès et projets restent.

Si cette base contient des instances, des réseaux, des pools, des volumes, des applications ou des destinations de sauvegarde, il refuse de démarrer et ne change rien : elles portent l'ancien nom en dehors de la base, et il ne les reconnaîtrait pas. La version d'avant marche toujours.

## Conséquences

- Aucun ancien nom à reconnaître dans le code, sauf `amiral.db`.
- Les ADR d'avant celui-ci et les commentaires des migrations SQL gardent « Amiral ». Les ADR sont l'historique ; les migrations ont une empreinte dans la base, et un caractère changé empêcherait le démarrage.
- Les réglages gardés par le navigateur (langue, thème, clavier, période) reviennent à leur valeur de départ, et il faut se reconnecter.
- Un script qui lit `AMIRAL_…` ou un webhook qui vérifie `X-Amiral-Signature` est à corriger.
- Le nom est descriptif : clair, mais difficile à défendre comme marque. Un conseil en marques doit le valider avant un dépôt.

## Alternatives écartées

- Lire les deux noms partout : une dizaine d'endroits à entretenir pour une installation vide.
- Convertir les instances : Docker ne change pas une étiquette sans recréer le conteneur. À reprendre seulement si une installation remplie apparaissait.
- Garder les anciens noms dans Docker et libvirt : rien à reprendre, mais un nom abandonné resterait visible chez tout le monde.
