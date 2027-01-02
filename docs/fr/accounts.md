# Comptes, droits et accès

| Rôle | Ce qu'il permet |
| --- | --- |
| `viewer` | Tout consulter, sauf l'audit, les comptes et les jetons. Pas de console |
| `operator` | En plus : démarrer, arrêter, ouvrir une console (sauf dans un conteneur qui a accès au nœud), déployer une application (un commit de la branche ou une étiquette qu'elle suit), relancer les scripts d'une VM, lancer une routine, retirer une instance d'un point d'entrée pour un temps, masquer une alerte |
| `admin` | Tout |

Un administrateur invite avec un lien, valable une fois et 24 heures (`vfctl add account`). `vfctl invite` en refait un : c'est aussi la réponse à un mot de passe oublié ou à un téléphone perdu. La double authentification s'active dans « Mon compte ». Un mot de passe a au moins 12 caractères, et pas seulement des mots courants ou des touches qui se suivent. Une session se ferme après 12 heures, ou après 2 heures sans page ouverte. Cinq échecs de connexion bloquent l'adresse 15 minutes.

Un jeton d'API n'a jamais plus de droits que le compte qui l'a créé, et disparaît avec lui. Il dure 90 jours, sauf avec `expires=`. Il ne gère ni les comptes ni les jetons : il faut un compte, `admin.token` ou la socket du nœud ([ADR-0019](../adr/0019-un-jeton-n-admet-personne.md)). `vfctl audit` garde un an de ce qui a été fait, demandé ou refusé, avec l'auteur et l'origine ([ADR-0018](../adr/0018-comptes-et-audit.md)).

```sh
sudo vfctl add account dora role=operator   # donne un lien d'invitation
sudo vfctl add token ci role=viewer         # un accès pour un programme ; pour un agent IA, voir plus bas
sudo vfctl passwd dora                      # changer son propre mot de passe ; aussi : totp on, totp off
sudo vfctl operations                       # ce que VirtualFleet a fait ou fait en ce moment
sudo vfctl audit --result refused           # qui a tenté quoi
```

Un jeton fait pour un agent IA (`agent=yes`) a d'autres limites : voir [Agents IA](agents.md).

## La ligne de commande à distance

Sur le nœud, `vfctl` passe par `/run/virtualfleet/virtualfleet.sock`, sans mot de passe, pour `root` et le groupe `virtualfleet`. Depuis une autre machine, il lit `~/.config/virtualfleet/config.toml` (en `chmod 600`) :

```toml
server = "https://192.168.1.10:7443"
token = "vf_…"        # donné par « vfctl add token »
fingerprint = "…"         # l'empreinte affichée par « vfctl setup »
```

La variable `VIRTUALFLEET_TOKEN` remplace le jeton de ce fichier. Sur le nœud, elle remplace aussi tous les droits que donne la socket par ceux du jeton.

Avec le paquet, bash, zsh et fish complètent les commandes avec la touche Tab.
