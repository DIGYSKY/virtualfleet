# Contributing

[Français](#contribuer)

Bug reports and ideas are welcome. Outside code is not a priority yet: open an issue before you write any, so that you do not work for nothing.

## Report a bug

Use the form of the [issues](https://github.com/DIGYSKY/virtualfleet/issues/new/choose). Join what `sudo vfctl doctor` prints. For a vulnerability, read [SECURITY.md](SECURITY.md) instead.

## Propose a change

1. Agree on it in an issue.
2. Work on a branch from `main`, with one subject for each pull request.
3. Run `make check` and `make web-check`. [The architecture](docs/en/architecture.md) tells where things are.
4. In your first pull request, agree to the [CLA](CLA.md). Without it, the change cannot be accepted.

The work of the maintainer arrives here in one commit for each publication, so the history is short. Your change keeps its own commit and your name.

## Conventions

- Code, API, logs and messages of the command line are in English. Commits, design decisions ([docs/adr](docs/adr/README.md)) and development notes are in French.
- The interface and the documentation exist in French and in English, and both change together. In French, no « tu ».
- The API comes first: change `api/openapi.yaml`, then `make generate`.
- A choice that is hard to undo deserves a decision in `docs/adr`.
- A fix comes with the test that fails without it.

Everyone follows the [code of conduct](CODE_OF_CONDUCT.md).

---

# Contribuer

Les rapports de bug et les idées sont bienvenus. Le code venu de l'extérieur n'est pas encore une priorité : ouvrez un ticket avant d'en écrire, pour ne pas travailler pour rien.

## Signaler un bug

Utilisez le formulaire des [tickets](https://github.com/DIGYSKY/virtualfleet/issues/new/choose). Joignez ce qu'affiche `sudo vfctl doctor`. Pour une faille, lisez plutôt [SECURITY.md](SECURITY.md#sécurité).

## Proposer un changement

1. Mettez-vous d'accord dans un ticket.
2. Travaillez sur une branche partie de `main`, avec un seul sujet par demande de fusion.
3. Lancez `make check` et `make web-check`. [L'architecture](docs/fr/architecture.md) dit où se trouvent les choses.
4. Dans votre première demande de fusion, acceptez le [CLA](CLA.md). Sans lui, le changement ne peut pas être accepté.

Le travail du mainteneur arrive ici en un commit par publication : l'historique est donc court. Votre changement garde son propre commit et votre nom.

## Conventions

- Le code, l'API, les journaux et les messages de la ligne de commande sont en anglais. Les commits, les décisions ([docs/adr](docs/adr/README.md)) et les notes de développement sont en français.
- L'interface et la documentation existent en français et en anglais, et changent ensemble. En français, pas de tutoiement.
- L'API d'abord : modifiez `api/openapi.yaml`, puis `make generate`.
- Un choix difficile à défaire mérite une décision dans `docs/adr`.
- Une correction vient avec l'essai qui échoue sans elle.

Chacun suit le [code de conduite](CODE_OF_CONDUCT.md).
