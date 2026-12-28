# ADR-0017 — Certificats des points d'entrée

- **Statut** : Accepté
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation de Lilyan

## Contexte

Un point d'entrée HTTPS a besoin d'un certificat, fourni ou obtenu et renouvelé tout seul (EF-48). Let's Encrypt réduit la durée des siens : [64 jours, puis 45](https://letsencrypt.org/2025/12/02/from-90-to-45.html). Un renouvellement à date fixe, « 30 jours avant la fin », ne convient plus.

## Décision

- **Client** : `golang.org/x/crypto/acme`, déjà proche de la bibliothèque standard et sans cgo.
- **Preuve** : TLS-ALPN-01, sur le port 443 du point d'entrée lui-même. Pas de port 80 à ouvrir, ni d'accès au DNS à confier.
- **Renouvellement** : quand il reste un tiers de la durée du certificat, quelle qu'elle soit.
- **Échec** : nouvel essai après 15 minutes, puis deux fois plus tard à chaque fois, jusqu'à 12 heures. L'ancien certificat sert tant qu'il est valable. La cause est classée (domaine, limite de l'autorité, autorité injoignable, autre) pour que l'interface dise quoi faire.
- **Rangement** : certificats et clés dans `amiral.db`, lisible par le seul compte du serveur. Une clé n'est jamais renvoyée par l'API.
- **Certificat fourni** : la chaîne et la clé, vérifiées à l'envoi (elles vont ensemble, elles couvrent le domaine, elles ne sont pas expirées).
- **Autorité** : Let's Encrypt par défaut. `--acme-directory` et `--acme-ca` en choisissent une autre, de test ou privée.

## Conséquences

- Un certificat automatique demande un domaine complet, qui mène au nœud, et le port 443 ouvert depuis Internet. La création le vérifie et prévient, sans l'empêcher.
- Pas de certificat pour `*.exemple.fr` : il faudrait la preuve par le DNS. Un tel certificat peut être fourni.
- Essayé avec Pebble, l'autorité de test de Let's Encrypt, sur la VM de développement. Pas encore avec la vraie autorité.
- Les clés ne sont pas chiffrées dans la base tant que les secrets ne le sont pas (ticket 76).
- Un point d'entrée HTTPS peut aussi écouter sur le port 80 pour rediriger vers lui (ticket 212). C'est d'office pour un nouveau sur le port 443, et à activer sur les autres avec `redirect=on`. Le port 80 reste facultatif : s'il est pris, le point d'entrée marche quand même et dit pourquoi il ne redirige pas. Un point d'entrée HTTP sur le même domaine passe avant. La réponse est un 308, que les navigateurs retiennent : après `redirect=off`, un visiteur déjà venu peut encore passer en HTTPS.

- Passer d'un certificat fourni à un certificat automatique ne coupe rien : l'ancien sert jusqu'à l'arrivée du nouveau, même si l'autorité refuse ou si le serveur redémarre, tant qu'il couvre le domaine et n'a pas expiré (2026-12-28).

## Alternatives écartées

- HTTP-01 : il faut aussi le port 80, souvent pris ou fermé.
- DNS-01 : il faut un accès à chaque fournisseur de DNS. Retenu depuis pour les domaines qu'Amiral gère ([ADR-0033](0033-domaines-et-sous-domaines.md)).
- `autocert` : il cache les certificats à sa façon et ne dit pas pourquoi une demande échoue.
- CertMagic : complet, mais beaucoup de dépendances pour ce qui est utilisé ici.
