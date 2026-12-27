# Essayer les sous-domaines avec le vrai OVH

À faire une fois, avec un domaine dont les DNS sont chez OVH. Les clés se saisissent dans VirtualFleet seulement : ne les envoyer à personne, ni dans un message.

`exemple.fr` est à remplacer par le vrai domaine, et `essai-virtualfleet` par un nom qui n'existe pas encore.

## 1. Avant

- Dans l'espace client d'OVH, ouvrir « Noms de domaine », le domaine, puis « Zone DNS ».
- Exporter la zone en texte (« Modifier en mode textuel », copier, puis annuler) et la garder dans un fichier. C'est la copie de secours.

## 2. Créer les clés

1. Dans VirtualFleet : « Trafic », « Domaines », « Ajouter un accès ».
2. Donner le domaine dans « Domaines à ouvrir », puis « Créer les clés chez OVH ». En ligne de commande, `vfctl dns-keys exemple.fr` donne la même page.
3. Sur la page d'OVH, se connecter et vérifier les droits. Il doit y en avoir cinq, et aucun autre :

   | Méthode | Chemin |
   | --- | --- |
   | GET | `/auth/currentCredential` |
   | GET, POST, PUT, DELETE | `/domain/zone/exemple.fr/*` |

4. Validité : « Unlimited », ou un jour pour un simple essai.
5. Restreindre à l'adresse IP du nœud si elle est fixe.
6. Valider, puis copier les trois clés dans VirtualFleet, « Vérifier et garder ». Fermer la page d'OVH, qui ne les montrera plus.

## 3. Essayer

| Étape | Attendu |
| --- | --- |
| Gérer `exemple.fr` | Le tableau montre les bonnes adresses du nœud. La zone chez OVH n'a pas changé |
| Ajouter un sous-domaine au nom déjà pris, comme `www` | Refus, avec l'adresse où il mène |
| Ajouter `essai-virtualfleet` | « En ligne ». `dig +short essai-virtualfleet.exemple.fr A` et `AAAA` donnent les adresses du nœud |
| Changer son adresse chez OVH, puis attendre une heure au plus | « Modifié chez le fournisseur », et une alerte. VirtualFleet n'y touche pas |
| « Rétablir » | L'adresse du nœud revient |
| Créer un point d'entrée HTTPS sur `essai-virtualfleet-2` | Le sous-domaine et le certificat arrivent en quelques minutes, sans port ouvert |
| Supprimer ce point d'entrée, puis `essai-virtualfleet` | Les enregistrements disparaissent chez OVH, `_acme-challenge` compris |
| Comparer la zone avec la copie de l'étape 1 | Identique, sauf le numéro de série |

Let's Encrypt limite les certificats par domaine et par semaine : ne pas recréer le même point d'entrée en boucle. Pour des essais répétés, lancer `vfctl serve` avec `--acme-directory https://acme-staging-v02.api.letsencrypt.org/directory`, dont les certificats ne sont pas reconnus par les navigateurs.

## 4. Revenir en arrière

- Dans VirtualFleet : supprimer les sous-domaines d'essai, « Ne plus gérer » le domaine, puis retirer l'accès.
- Chez OVH, supprimer aussi l'application : dans la [console de l'API](https://eu.api.ovh.com/console/), avec le compte, `GET /me/api/application` donne les numéros et `DELETE /me/api/application/{applicationId}` supprime. Des clés d'un jour s'éteignent seules.
- Si la zone a un problème, recoller la copie de l'étape 1 en mode textuel.
