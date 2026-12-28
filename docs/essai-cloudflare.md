# Essayer les sous-domaines avec le vrai Cloudflare

À faire une fois, avec un domaine d'essai dont les DNS sont chez Cloudflare. Le jeton se saisit dans VirtualFleet seulement : ne l'envoyer à personne, ni dans un message.

`exemple.fr` est à remplacer par le vrai domaine, et `essai-virtualfleet` par un nom qui n'existe pas encore.

## 1. Avant

- Dans Cloudflare, ouvrir le domaine : son état doit être « Active ».
- « DNS », « Records », « Import and Export », « Export » : garder le fichier. C'est la copie de secours.

## 2. Créer le jeton

1. Dans VirtualFleet : « Domaines », « Ajouter un accès », fournisseur « Cloudflare », puis « Créer le jeton chez Cloudflare ». En ligne de commande, `vfctl dns-keys exemple.fr --type=cloudflare` donne la même page.
2. Vérifier qu'il y a deux droits, et aucun autre : « Zone », « Zone », « Read » et « Zone », « DNS », « Edit ».
3. Sous « Zone Resources », choisir « Include », « Specific zone », `exemple.fr`. La page propose « All zones » : ne pas le garder.
4. Restreindre à l'adresse IP du nœud si elle est fixe. Pour un simple essai, donner une fin au jeton.
5. Créer le jeton, le copier dans VirtualFleet, « Vérifier et garder ». Cloudflare ne le montrera plus.

## 3. Essayer

| Étape | Attendu |
| --- | --- |
| Choisir le domaine à gérer | Seul `exemple.fr` est proposé |
| Gérer `exemple.fr` | Le tableau montre les bonnes adresses du nœud. Rien n'a changé chez Cloudflare |
| Ajouter un sous-domaine au nom déjà pris, comme `www` | Refus, avec l'adresse où il mène |
| Ajouter `essai-virtualfleet` | « En ligne ». Chez Cloudflare : « DNS only », avec le commentaire « VirtualFleet » |
| Écrire un autre commentaire chez Cloudflare, puis changer l'adresse du sous-domaine dans VirtualFleet | L'adresse change, le commentaire reste |
| Changer son adresse chez Cloudflare, puis attendre une heure au plus | « Modifié chez le fournisseur », et une alerte. VirtualFleet n'y touche pas |
| « Rétablir » | L'adresse du nœud revient |
| Créer un point d'entrée HTTPS sur `essai-virtualfleet-2` | Le sous-domaine et le certificat arrivent en quelques minutes, sans port ouvert |
| Supprimer ce point d'entrée, puis `essai-virtualfleet` | Les enregistrements disparaissent chez Cloudflare, `_acme-challenge` compris |
| Ajouter un second accès, avec un jeton limité à « DNS Read » au lieu de « DNS Edit », et lui confier `exemple.fr` | Refus : il manque « DNS Edit » |
| Comparer un nouvel export avec la copie de l'étape 1 | Identique, sauf la date et le numéro de série |

Pour des essais répétés de certificats, lancer `vfctl serve` avec `--acme-directory https://acme-staging-v02.api.letsencrypt.org/directory`, comme dans [l'essai d'OVH](essai-ovh.md).

## 4. Revenir en arrière

- Dans VirtualFleet : supprimer les sous-domaines d'essai, « Ne plus gérer » le domaine, puis retirer l'accès.
- Dans Cloudflare : « My Profile », « API Tokens », supprimer le jeton.
- Si la zone a un problème, importer la copie de l'étape 1.
