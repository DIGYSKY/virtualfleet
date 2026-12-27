# ADR-0003 — Go pur, sans cgo

- **Statut** : Accepté
- **Date** : 2026-12-22
- **Décideur** : Lilyan

## Contexte

Le binaire doit être distribué en paquets et en binaire statique pour Linux amd64 et arm64 (ENF-40, ENF-41), et se développer depuis un Mac.

## Décision

`CGO_ENABLED=0` partout. Une bibliothèque qui exige cgo n'est retenue que si aucune alternative en Go pur n'existe, et cela demande un nouvel ADR. Version de Go : 1.27, fixée dans `go.mod`.

## Conséquences

Compilation croisée en une commande, binaire sans dépendance à la version de libvirt de l'hôte, CI plus simple. On renonce à la liaison officielle de libvirt et à `mattn/go-sqlite3` (voir ADR-0005 et ADR-0007).
