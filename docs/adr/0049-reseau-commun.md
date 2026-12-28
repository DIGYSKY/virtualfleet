# ADR-0049 — Un réseau commun pour les nouveaux conteneurs

- **Statut** : Accepté, complète [0021](0021-reseaux-et-stockage.md)
- **Date** : 2026-12-27
- **Décideur** : Lilyan pour le principe ; Claude par délégation pour les détails

## Contexte

Sans choix de réseau, un conteneur allait sur `bridge`, le réseau par défaut de Docker. C'est le seul où Docker ne résout aucun nom : `api` n'y joint pas `db`, alors que cela marche dans un projet ou sur un réseau créé à la main (ticket 46).

## Décision

- **Un nouveau conteneur sans réseau choisi va sur `virtualfleet`**, un réseau NAT que VirtualFleet crée avec le premier d'entre eux. Le réseau du groupe, s'il en a un, passe avant ; un groupe isolé garde le sien.
- **Rien ne bouge pour les conteneurs qui existent**, y compris quand on les restaure ou les copie. Les déplacer reste un geste : `vfctl set ctr api network=virtualfleet`.
- **`network=bridge` reste possible** pour qui veut le réseau de Docker.
- **Sa plage est un `/20`** de `10.84.0.0/16`, soit environ 4 000 conteneurs. Le `/24` des autres réseaux s'arrêterait à 250.
- **Si un réseau `virtualfleet` existe déjà**, il sert, même si VirtualFleet ne l'a pas créé.
- **Supprimé alors que rien ne l'utilise, il revient** avec le conteneur suivant.

## Conséquences

- Les conteneurs de ce réseau se joignent entre eux, comme sur `bridge` : ce n'est pas une isolation. Pour séparer, il y a les groupes et les projets isolés.
- Un conteneur d'avant et un nouveau ne sont pas sur le même réseau : Docker les empêche de se joindre directement.
- Un conteneur dans une VM reste sur le réseau par défaut du Docker de cette VM : VirtualFleet n'y gère que les réseaux des applications.
- Une adresse fixe devient possible sans choisir de réseau, une fois celui-ci créé.

## Alternatives écartées

- Déplacer les conteneurs existants : il faudrait les recréer, donc les arrêter.
- Un réseau par groupe : deux groupes ne se joindraient plus par défaut, alors que l'isolation est un choix.
- Expliquer la limite dans la documentation : c'est ce qui était fait, et chacun la découvrait en panne.
