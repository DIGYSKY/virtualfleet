# Essayer les sous-domaines avec un vrai fournisseur DNS

Les étapes valent pour tous les fournisseurs sauf [OVH](essai-ovh.md) et [Cloudflare](essai-cloudflare.md), qui ont les leurs. À faire une fois chez chacun, avec un domaine d'essai dont les DNS sont chez lui. Les clés se saisissent dans VirtualFleet seulement : ne les envoyer à personne, ni dans un message.

`exemple.fr` est à remplacer par le vrai domaine, et `essai-virtualfleet` par un nom qui n'existe pas encore.

## 1. Avant

- Garder une copie des enregistrements : un export de la zone si le fournisseur le propose, sinon des captures d'écran.
- Dans VirtualFleet : « Domaines », « Ajouter un accès », choisir le fournisseur et suivre le texte sous le bouton. `vfctl dns-keys exemple.fr --type=…` donne la même page et les mêmes conseils.
- Donner une fin proche à la clé quand c'est possible.

## 2. Essayer

| Étape | Attendu |
| --- | --- |
| Choisir le domaine à gérer | `exemple.fr` est proposé |
| Gérer `exemple.fr` | Les bonnes adresses du nœud. Rien n'a changé chez le fournisseur |
| Ajouter un sous-domaine au nom déjà pris, comme `www` | Refus, avec l'adresse où il mène |
| Ajouter `essai-virtualfleet` | « En ligne » |
| Ajouter à la main une seconde adresse au même nom chez le fournisseur, puis changer l'adresse du sous-domaine dans VirtualFleet | Seule celle de VirtualFleet change |
| Retirer cette seconde adresse, changer celle de VirtualFleet chez le fournisseur, puis attendre une heure au plus | « Modifié chez le fournisseur », et une alerte. VirtualFleet n'y touche pas |
| « Rétablir » | L'adresse du nœud revient, et l'autre disparaît |
| Créer un point d'entrée HTTPS sur `essai-virtualfleet-2` | Le sous-domaine et le certificat arrivent en quelques minutes, sans port ouvert |
| Supprimer ce point d'entrée, puis `essai-virtualfleet` | Les enregistrements disparaissent chez le fournisseur, `_acme-challenge` compris |
| Ajouter un second accès avec une clé qui ne peut que lire, si le fournisseur en propose, et lui confier `exemple.fr` | Refus, avec le droit qui manque |
| Comparer avec la copie de l'étape 1 | Identique, sauf la date et le numéro de série |

Pour des essais répétés de certificats, lancer `vfctl serve` avec `--acme-directory https://acme-staging-v02.api.letsencrypt.org/directory`, comme dans [l'essai d'OVH](essai-ovh.md).

## 3. Revenir en arrière

- Dans VirtualFleet : supprimer les sous-domaines d'essai, « Ne plus gérer » le domaine, puis retirer l'accès.
- Chez le fournisseur : supprimer la clé.
