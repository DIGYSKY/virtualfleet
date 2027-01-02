# L'API

L'interface web et la ligne de commande passent par la même API : tout ce qu'elles font, un programme peut le faire. Son contrat est [`api/openapi.yaml`](../../api/openapi.yaml) (OpenAPI 3). Il décrit chaque adresse, ses champs et ses erreurs ; un éditeur comme [Swagger Editor](https://editor.swagger.io/) l'affiche en pages.

## Premier appel

Créez un jeton, avec le rôle le plus faible qui suffit. Il s'affiche une seule fois :

```sh
sudo vfctl add token script role=viewer
```

```sh
curl --cacert virtualfleet.crt -H "Authorization: Bearer $VF_TOKEN" https://192.168.1.10:7443/api/v1/instances
```

`virtualfleet.crt` est une copie de `/var/lib/virtualfleet/tls.crt`. Avec un [domaine et un certificat reconnu](installation.md#ouvrir-linterface-ailleurs), `--cacert` ne sert plus. Sur le nœud, `root` et le groupe `virtualfleet` se passent de jeton :

```sh
sudo curl --unix-socket /run/virtualfleet/virtualfleet.sock http://virtualfleet/api/v1/instances
```

## Ce qu'il faut savoir

- Les adresses commencent par `/api/v1`. Un champ peut s'ajouter à une réponse ; rien n'y disparaît ni n'y change de sens dans la version 1.
- Un changement rend une **opération**, qui continue après la réponse : lisez-la jusqu'à son état final.
- Une erreur a un `code` stable, fait pour les programmes, et un `message` en anglais.
- Un jeton ne gère ni les comptes ni les jetons ([ADR-0019](../adr/0019-un-jeton-n-admet-personne.md)).
- Le jeton d'un agent IA reçoit `approval_required` pour ce qui attend l'accord d'une personne : voir [Agents IA](agents.md).
- Pour un script, `vfctl … --output json` donne les mêmes données que l'API.
- Pour JavaScript, Python, Rust, Java et PHP, un [SDK](sdk.md) évite d'écrire les requêtes.
