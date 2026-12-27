# Security

[Français](#sécurité)

## Report a vulnerability

Please do not open a public issue. [Report it privately on GitHub](https://github.com/DIGYSKY/virtualfleet/security/advisories/new): only the maintainer reads it.

Say which version you use (`vfctl version`), what an attacker needs (an account, a role, access to the network), what they get, and how to reproduce it.

You get an answer within 7 days. A fix comes as soon as possible, within 90 days at most, and the advisory names you if you wish. Please publish nothing before the fix is out.

## Supported versions

Only the last version receives fixes: `sudo apt update && sudo apt upgrade`.

## What counts

- Entering without an account, or doing more than one's role allows.
- Reading secrets, backups or data of an instance without the right to.
- Leaving an instance to reach the node through something that VirtualFleet Core configured.
- Changing what `apt` installs.

By design, these are not vulnerabilities:

- An administrator of VirtualFleet Core can do anything on the node, as anyone in the group `docker` can.
- Whoever is `root` on the node, or a member of the group `virtualfleet`, administers VirtualFleet Core without a password.
- The first connection shows a warning: the certificate comes from the node. `vfctl setup` prints its fingerprint.

## Check what you install

`apt` checks the signature of the repository. Each version on GitHub also has a list of what it holds (`virtualfleet.cdx.json`, CycloneDX), and a proof of where it was built:

```bash
gh attestation verify virtualfleet_1.0.0_amd64.deb --repo DIGYSKY/virtualfleet
```

---

# Sécurité

## Signaler une faille

N'ouvrez pas de ticket public. [Signalez-la en privé sur GitHub](https://github.com/DIGYSKY/virtualfleet/security/advisories/new) : seul le mainteneur la lit.

Indiquez votre version (`vfctl version`), ce dont un attaquant a besoin (un compte, un rôle, l'accès au réseau), ce qu'il obtient, et comment reproduire le problème.

Vous recevez une réponse sous 7 jours. La correction arrive dès que possible, sous 90 jours au plus, et l'avis vous cite si vous le souhaitez. Ne publiez rien avant la correction.

## Versions suivies

Seule la dernière version reçoit des corrections : `sudo apt update && sudo apt upgrade`.

## Ce qui compte

- Entrer sans compte, ou faire plus que ce que son rôle permet.
- Lire des secrets, des sauvegardes ou les données d'une instance sans en avoir le droit.
- Sortir d'une instance pour atteindre le nœud, grâce à un réglage fait par VirtualFleet Core.
- Modifier ce qu'`apt` installe.

Ce qui est voulu, et n'est donc pas une faille :

- Un administrateur de VirtualFleet Core peut tout faire sur le nœud, comme tout membre du groupe `docker`.
- Celui qui est `root` sur le nœud, ou membre du groupe `virtualfleet`, administre VirtualFleet Core sans mot de passe.
- La première connexion affiche un avertissement : le certificat vient du nœud. `vfctl setup` affiche son empreinte.
