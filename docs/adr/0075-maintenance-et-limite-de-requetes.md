# ADR-0075 — Page de maintenance et limite de requêtes par visiteur

- **Statut** : Accepté ; le contenu du ticket 363 est validé par Lilyan le 2027-01-01. Les valeurs et l'ordre des contrôles restent à confirmer
- **Date** : 2027-01-01
- **Décideur** : Lilyan, et Claude par délégation
- **Complète** : [ADR-0016](0016-points-d-entree-et-replicas.md), [ADR-0073](0073-visites-des-points-d-entree.md)

## Contexte

Pendant des travaux, les visiteurs d'un site voyaient une ligne de texte avec le code 503. Et rien n'empêchait une seule adresse d'occuper toutes les instances d'un site (ticket 363).

## Décision

### La maintenance

- **Un réglage du point d'entrée**, avec un message facultatif de 500 caractères au plus. C'est du texte, jamais du HTML : rien de ce qu'il contient ne s'exécute. Il reste enregistré une fois la maintenance finie.
- La page répond 503 avec `Retry-After`, pour que les moteurs de recherche gardent le site. Les programmes reçoivent une ligne de texte : une page HTML casserait ceux qui attendent des données.
- Elle passe **après** les adresses autorisées, qui cachent jusqu'à l'existence du site, et **avant** le mot de passe : on ne demande pas un mot de passe pour dire que le site est fermé.
- Tout le monde la voit, administrateurs compris.
- L'état du point d'entrée devient `maintenance`, et l'alerte « aucune instance ne répond » ne s'ouvre pas : arrêter les instances est souvent le but. Ce qui est refusé ainsi ne compte ni dans les mesures ni dans les visites.

### Quand rien ne répond

La même page, sans réglage, remplace la ligne de texte des codes 502 et 503. Elle ne dit rien de la cause au visiteur. Une erreur que l'application écrit elle-même n'est jamais remplacée.

### La limite

- **Des requêtes par minute et par adresse**, entre 10 et 100 000. En IPv6, c'est le réseau du foyer (`/64`) qui compte, sinon il suffirait de changer d'adresse. Arrêtée par défaut.
- Une adresse restée calme peut envoyer d'un coup ce qu'elle a droit d'envoyer en une minute, puis retrouve son droit peu à peu : une page charge beaucoup de fichiers à la fois.
- Au-delà, 429 et le temps à attendre. Ce contrôle passe en premier : il protège aussi le mot de passe et la page de maintenance.
- Les adresses ne sont qu'en mémoire, 50 000 au plus par point d'entrée. Au-delà, les nouvelles passent sans limite : une foule n'est pas un visiteur qui abuse.
- Le journal dit au plus une fois par minute combien de requêtes ont été refusées, sans citer d'adresse.
- **L'adresse est celle que donnent les relais déclarés** avec `relays=`. Derrière un relais qui ne l'est pas, tous les visiteurs partagent une limite : l'interface, `vfctl` et la documentation le disent à côté du réglage.

## Conséquences

- Un bureau ou un opérateur mobile qui partage une adresse partage aussi la limite.
- Redémarrer VirtualFleet remet les compteurs à zéro.
- La limite n'arrête pas une attaque venue de milliers d'adresses : c'est le rôle d'un service placé devant le nœud.
- En TCP et en UDP, il n'y a ni page ni requête : ces réglages y sont refusés.

## Alternatives écartées

- **Un message en HTML** : il faudrait le nettoyer, pour un gain surtout décoratif.
- **Laisser certaines adresses voir le site pendant la maintenance** : utile pour vérifier avant de rouvrir, mais ce n'est pas demandé. Un second point d'entrée privé le permet déjà.
- **Une limite active par défaut** : elle bloquerait des sites qui marchent, surtout derrière un relais pas déclaré.
- **Bannir une adresse un moment** : plus sévère, et c'est le rôle du pare-feu du poste de contrôle.
