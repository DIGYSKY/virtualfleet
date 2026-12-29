# ADR-0042 — Secrets partagés

- **Statut** : Accepté. Choix de Lilyan, détails confirmés le 2026-12-24
- **Date** : 2026-12-24
- **Décideurs** : Lilyan pour le cadrage, Claude par délégation pour le détail

## Contexte

Un mot de passe utilisé par trois applications s'écrivait trois fois, et se changeait trois fois. Rien ne disait qui l'utilisait, ni qui l'avait lu. Un logiciel séparé, comme OpenBao, a été écarté : sur la même machine il ne protège pas mieux, et c'est un service de plus à entretenir et à déverrouiller.

## Décision

### Le secret

- Un secret appartient à **un groupe**, donc aussi à un projet, qui a le groupe de son nom ([ADR-0039](0039-groupes.md)). Il sert aux conteneurs et aux applications de ce groupe, et à aucun autre.
- Il a un nom, qui ne change pas, une valeur et une description facultative. La valeur est chiffrée avec `secret.key`, comme les autres secrets de la base ([ADR-0018](0018-comptes-et-audit.md)).
- Amiral peut la tirer au hasard : des lettres et des chiffres seulement, car certains programmes la mettent dans une adresse.
- Seul un administrateur les voit, les crée, les change et les supprime.
- **Un administrateur peut relire une valeur.** Chaque lecture est écrite dans l'audit. Aucune autre réponse de l'API ne la contient : ni l'instance, ni le plan d'un changement, ni le journal.

### L'utiliser

- Une variable prend un secret au lieu d'une valeur : `env-secret.VARIABLE=secret` pour un conteneur, `shared-secret.VARIABLE=secret` pour la construction ou le fichier Compose d'une application. Elle a une seule origine, la dernière choisie.
- L'instance garde le lien et la valeur qu'elle a reçue. Un changement qui ne la concerne pas ne la recrée donc pas.
- Un conteneur qui change de groupe doit y trouver des secrets de mêmes noms, sinon le changement est refusé. Copier un groupe copie ses secrets.
- **Une restauration ne ramène jamais l'ancienne valeur d'un secret** : l'instance prend celle d'aujourd'hui (choix de Lilyan). Si elle a changé depuis la sauvegarde, Amiral l'annonce avant de restaurer, car les données peuvent encore attendre l'ancienne, un mot de passe de base par exemple. Si le secret n'existe plus, la variable garde la valeur de la sauvegarde et perd son lien, avec un avertissement.
- Un secret utilisé ne se supprime pas, ni un groupe qui en a. Celui d'un projet supprimé reste, avec son groupe.

### Changer une valeur

- Un programme lit ses variables à son démarrage : changer un secret **n'arrête rien**. Amiral dit ce qui a encore l'ancienne valeur et **propose de le relancer**, tout ou partie.
- Un conteneur est recréé avec ses volumes. Celui d'une application laisse la place au nouveau sans coupure. Une application qui a le secret dans sa construction ou son fichier Compose est déployée de nouveau, au même commit.
- Une nouvelle version, elle, prend toujours les valeurs du moment.
- **Le cache de construction dépend des secrets.** BuildKit, lui, ignore leur valeur : l'image gardait ce qu'une étape avait fait avec l'ancienne, ou avec celle d'une autre application au même Dockerfile. Une empreinte des secrets donne maintenant son nom à la machine de construction, dont BuildKit tient compte. Cela vaut aussi pour les secrets propres à une application.

## Conséquences

- Le premier déploiement après la mise à jour refait les étapes `RUN` des applications qui ont un secret de construction.
- `docker inspect` montre les variables d'un conteneur en clair : qui a accès au Docker du nœud lit ses secrets.
- Un fichier Compose peut composer une variable avec un secret, comme `postgres://app:${PASSWORD}@db`. Cette valeur calculée se lit dans les réglages du conteneur, par un administrateur, sans trace dans l'audit. C'était déjà le cas des variables confidentielles.
- Un secret peut aussi être remis dans un fichier, hors des variables ([ADR-0050](0050-secrets-en-fichier.md)).
- Reste à faire : partager les mots de passe tirés au hasard par le catalogue ([ADR-0040](0040-catalogue-d-applications.md)).
