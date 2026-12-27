# ADR-0005 — Pilote KVM avec go-libvirt et libvirtxml

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Il faut piloter libvirt en Go sans cgo (ADR-0003). La liaison officielle `libvirt.org/go/libvirt` exige cgo et les en-têtes de libvirt.

## Décision

Le pilote KVM utilise `github.com/digitalocean/go-libvirt`, qui parle le protocole RPC de libvirt par sa socket, et `libvirt.org/go/libvirtxml` pour écrire et lire le XML des domaines, réseaux et volumes. Connexion à `qemu:///system`, par la socket de `virtqemud` puis par celle de `libvirtd`. Les disques sont des qcow2 adossés à une image cloud en cache, dans un pool répertoire `amiral`. Les événements de cycle de vie des domaines alimentent l'agent.

Le développement et les tests du pilote se font dans une VM Debian de développement, avec virtualisation imbriquée, qui sert aussi de runner de CI. La recette finale du POC se fait sur un vrai serveur.

## Conséquences

Binaire statique. L'API est plus brute que la liaison officielle : le pilote enveloppe les appels utiles dans quelques fonctions à nous. Un essai de connexion tôt dans le POC valide ce choix avant le reste.

## Alternatives écartées

- Liaison officielle en cgo (ADR-0003).
- Appeler `virsh` en ligne de commande : fragile et lent.
