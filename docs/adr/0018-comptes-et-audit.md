# ADR-0018 — Comptes, rôles, jetons d'API et audit

- **Statut** : Accepté
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan, sauf ce qui est marqué « Lilyan »

## Contexte

Jusqu'ici, un seul jeton d'administration ouvrait tout, sans dire qui agissait. Le cahier des charges demande des comptes avec double authentification (EF-90), trois rôles (EF-91), des jetons d'API nominatifs (EF-92), un journal d'audit (EF-93) et des secrets chiffrés (ENF-03, ENF-04).

## Décision

### Rôles

- Trois rôles, chacun incluant le précédent : `viewer`, `operator`, `admin`. L'opérateur agit sur ce qui existe : démarrer, arrêter, console, pause d'une instance dans un point d'entrée, masquer une alerte. Créer, supprimer et régler reviennent à l'administrateur.
- La console est fermée au rôle `viewer` (Lilyan).
- Une seule table dit le rôle demandé par chaque opération de l'API (`internal/api/guard.go`). Une opération absente de cette table empêche le serveur de démarrer : un oubli se voit tout de suite.
- Le rôle est relu à chaque requête. Un changement de rôle, de compte ou de jeton coupe les flux et les consoles ouverts.
- Il reste toujours un administrateur actif.

### Entrer

- **Première visite** : un code d'installation crée le premier compte. `vfctl setup --show` le donne ; il n'est plus dans le journal du serveur, que d'autres comptes du nœud lisent (2026-12-28). Il est en mémoire et change à chaque démarrage.
- **`admin.token`** continue d'ouvrir l'API et l'interface. C'est l'accès de secours, et une mise à jour n'enferme personne dehors.
- **Sur le nœud**, la socket Unix donne le rôle `admin`, sous le nom du compte Linux.
- **En ligne de commande**, `passwd` et `totp` ouvrent une session avec le nom et le mot de passe de la personne, le temps de la commande. Ni la socket ni un jeton ne changent le mot de passe de quelqu'un. Sur la socket, une requête qui porte une session n'a que les droits de ce compte.
- **Mot de passe** : Argon2id (64 Mio, 3 passes), 12 caractères au moins, sans règle de composition. Depuis le 2026-12-28, il est refusé s'il ne contient presque que des mots courants, des touches qui se suivent et le nom du compte. Une courte liste et une règle, plutôt qu'une liste de mots de passe volés : à partir de 12 caractères, presque tous sont faits ainsi.
- **Double authentification** : codes TOTP de 6 chiffres, chacun accepté une fois, et 10 codes de secours.
- **Essais** : 5 échecs bloquent l'adresse 15 minutes. Les codes et la preuve du mot de passe sont aussi comptés par compte.
- **Invitation** : un lien valable une fois et 24 heures. Il sert aussi à remplacer un mot de passe ou un téléphone perdu.
- **Session** : 12 heures, ou 2 heures sans requête ni page ouverte (2026-12-28). Un compte a au plus 200 requêtes en cours. Elle survit à un redémarrage du serveur depuis le ticket 225 : la base garde l'empreinte de son cookie, pas son contenu. Changer `admin.token` ferme les sessions qu'il a ouvertes.

### Jetons d'API

- Un jeton a un nom, un rôle et une fin : 90 jours par défaut, ou jamais, avec un avertissement (Lilyan). Seule son empreinte est gardée.
- Il appartient au compte qui l'a créé. Ses droits ne dépassent pas ceux de ce compte, et il disparaît avec lui.

### Audit

- Une ligne par changement demandé, réussi ou refusé, avec l'auteur, l'origine et l'adresse. Une console a deux lignes : ouverture et fermeture. Les lectures n'y sont pas.
- Une ligne ne se modifie pas : un déclencheur SQL le refuse. Elle est retirée après un an. Au-delà de 200 000 lignes, les plus vieux refus et échecs partent d'abord, pour qu'une attaque n'efface pas le reste.
- Le nom tapé à la connexion n'est gardé que s'il existe : on y tape parfois son mot de passe.

### Secrets

- AES-256-GCM, avec une clé dans `<state-dir>/secret.key`. Sont chiffrés : les clés TOTP, les clés privées des certificats, celle du compte ACME, et les paramètres des instances.
- Les mots de passe, jetons et codes de secours sont hachés, donc illisibles même avec la clé.

## Conséquences

- La clé est à côté de la base : le chiffrement protège une base copiée ou sauvegardée seule, pas un accès `root` au nœud.
- `secret.key` perdu, la base ne s'ouvre plus. Le serveur le dit et refuse de démarrer au lieu de repartir à zéro. Il faut donc le sauvegarder à part.
- La copie faite avant cette mise à jour, `amiral.db.before-0004-…`, contient encore les secrets en clair.
- Un administrateur du nœud peut modifier la base elle-même : l'audit protège d'Amiral et de ses comptes, pas de `root`.
- Plusieurs personnes derrière une même adresse partagent le blocage. `admin.token` et la socket passent toujours.

## Alternatives écartées

- Droits par instance ou par projet : pas demandé en v1, et la table des rôles pourra s'étendre.
- JWT : une révocation immédiate demande de toute façon un état côté serveur.
- Clé dans le TPM ou un coffre externe : à revoir, tous les nœuds n'en ont pas.
- OIDC et passkeys : utiles plus tard, sans remplacer un compte local.
