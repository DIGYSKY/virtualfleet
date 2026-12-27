# ADR-0030 — Déployer un script dans une VM

- **Statut** : Accepté ; le cadre a été choisi par Lilyan, les détails sont à confirmer
- **Date** : 2026-12-23
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Certains dépôts ne se rangent pas dans un conteneur : ils installent des paquets, des services systemd, un noyau à eux. Ils viennent avec un script, `deploy-vm.sh`, qui prépare une machine (ticket 186). Il faut une VM, y mettre le code, lancer le script en administrateur, savoir s'il a réussi, et pouvoir revenir en arrière.

## Décision

**Une VM neuve à chaque version.** Elle s'appelle `<application>-v<numéro>`, dans le groupe du projet. Le script s'y exécute une seule fois, en administrateur, depuis son dossier dans une copie du dépôt (`/opt/app`). La version passe en ligne si le script finit sans erreur et si le port répond. Les points d'entrée mènent alors à la nouvelle VM, et l'ancienne s'arrête.

**Le script dit ce qu'il lui faut** dans ses premières lignes. Un script nu suffit aussi :

```sh
#!/bin/sh
# amiral: image=debian-13 vcpu=2 mem=2G disk=20G port=8080 data=20G
```

Un réglage choisi dans Amiral l'emporte sur cette ligne.

**Un commit ne prend pas plus de ressources que ce qui a été accepté.** Le premier déploiement fixe le maximum de processeurs, de mémoire et de disques. Au-delà, la version échoue avant de créer quoi que ce soit, et un administrateur peut accepter la demande et redéployer.

**Un disque de données, si le script le demande.** `data=20G` donne un disque monté dans `/data`, qui passe d'une version à la suivante. Tout le reste de la VM est jeté avec elle. Une seule VM peut l'utiliser à la fois : l'ancienne s'arrête donc avant que la nouvelle démarre. Sans ce disque, les deux tournent ensemble un moment et rien ne s'interrompt.

**En cas d'échec, l'ancienne version reste ou revient.** La nouvelle VM est supprimée, l'ancienne redémarre si elle avait laissé le disque. L'alerte de déploiement raté prévient.

**Une version précédente garde sa VM, arrêtée.** Le retour arrière la redémarre sans relancer le script. Une par défaut, contre cinq images pour les conteneurs : une VM prend bien plus de place.

**Le script passe par un port série virtuel**, `io.amiral.run`, que seul le nœud peut joindre. Un petit programme Python, déposé par cloud-init, y répond : il reçoit le code et les variables, lance le script, garde ce qu'il affiche et son code de fin. Amiral peut redémarrer pendant ce temps et reprendre où il en était. Ni réseau, ni SSH, ni clé à garder.

**Le jeton de la forge n'entre jamais dans la VM.** Le nœud clone le dépôt et envoie les fichiers, sans l'historique Git. Les variables secrètes ne sont pas écrites sur le disque de la VM par Amiral, et leurs valeurs sont masquées dans le journal.

## Variables données au script

Celles de l'application, puis `AMIRAL_APP`, `AMIRAL_VERSION`, `AMIRAL_COMMIT`, `AMIRAL_BRANCH` ou `AMIRAL_TAG`, `AMIRAL_PORT`, et `AMIRAL_DATA` avec un disque de données.

## Conséquences

- Il faut une image de la bibliothèque, avec cloud-init, systemd et Python 3. Une installation depuis un ISO ne convient pas.
- Le script a une heure. Il doit finir : un programme qui reste au premier plan se lance par un service systemd.
- Après un retour arrière, le disque de données est celui d'aujourd'hui. Si une version a changé la forme de ses données, l'ancienne doit savoir les lire.
- Le disque de données grandit, mais ne rétrécit jamais. Supprimer l'application l'efface avec la dernière VM, sauf si on choisit de garder les volumes.
- Supprimer une VM à la main est possible. La version concernée sera refaite si on y revient.
- Après un redémarrage d'Amiral, le journal de la version reprend la sortie du script depuis son début.
- Le même exécuteur servira aux scripts choisis à la création d'une VM (ticket 231).

## Alternatives écartées

- Garder la même VM et relancer le script : chaque version hérite des restes de la précédente, et le retour arrière n'est plus sûr.
- SSH : il faut une clé, un compte et un réseau qui marche avant même que le script l'ait réglé.
- L'agent de QEMU : il lance un programme, mais transmet mal un dépôt entier et une longue sortie, et il est souvent bridé par les distributions.
- cloud-init seul : il n'a pas de retour fiable, et les secrets restent sur le disque de la VM.
