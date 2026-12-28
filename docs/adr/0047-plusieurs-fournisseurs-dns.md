# ADR-0047 — Plusieurs fournisseurs DNS

- **Statut** : Accepté
- **Date** : 2026-12-27
- **Décideur** : Lilyan pour Cloudflare et pour la place des fournisseurs suivants ; Claude par délégation pour le reste

## Contexte

OVH était le seul fournisseur DNS (ADR-0033). Cloudflare est le deuxième, et beaucoup d'autres doivent suivre (ticket 282).

## Décision

- **Un fournisseur est un pilote** : une entrée de `drivers`, dans `internal/dns/driver.go`, dit son nom, ses clés, ses régions, la page qui crée les clés et comment lui parler. L'API, la ligne de commande et le chiffrement n'ont rien de particulier à un fournisseur.
- **Les mêmes essais pour tous** : chaque pilote a un faux serveur dans `internal/dns/dnstest`. Les essais des enregistrements, des sous-domaines et des certificats passent chez chacun. Un pilote sans faux serveur fait échouer les essais.
- **Les règles de l'ADR-0033 restent** : clés vérifiées puis chiffrées, domaines choisis, et seuls les enregistrements créés par VirtualFleet sont modifiés.

Pour Cloudflare :

- **Un jeton, pas la clé globale.** Il lui faut « Zone Read » et « DNS Edit » sur les domaines choisis. Les jetons d'une personne et ceux d'un compte conviennent.
- **Sans le proxy** : un nom mène à l'adresse elle-même, comme chez OVH. Si le propriétaire active le proxy sur un enregistrement, ou change son commentaire, VirtualFleet garde ce choix quand l'adresse change.
- **Un commentaire « VirtualFleet »** sur chaque enregistrement créé, pour que personne ne le supprime par erreur. Il n'est pas visible dans le DNS, et ne sert pas à reconnaître nos enregistrements : seul leur identifiant compte.
- **Seulement les domaines dont Cloudflare porte les enregistrements** : une zone partielle ou secondaire est refusée.

## Ajouter un fournisseur

1. Son nom dans `DnsProvider` (`api/openapi.yaml`), puis `make generate`. Une clé d'un nouveau genre s'ajoute aussi à `DnsAccessChange`, à `dns.Account` et là où l'API et la ligne de commande les relient.
2. Son pilote dans `internal/dns`, et son entrée dans `drivers`. Il rend les identifiants des enregistrements, et `ErrNoRecord` seulement quand l'enregistrement a vraiment disparu.
3. Son faux serveur, dans `dnstest.Fakes`.
4. Sa description dans `web/src/app/dnsProviders.ts`, et ses textes en français et en anglais. TypeScript signale ce qui manque.

## Conséquences

- La page de Cloudflare ne peut pas recevoir les domaines : elle propose tous ceux du compte, et la personne doit les choisir. L'interface et `vfctl dns-keys` le disent.
- Un jeton ne dit pas ses droits. VirtualFleet demande donc à modifier, sans rien changer, un enregistrement qui n'existe pas : le refus n'est pas le même quand le droit manque.
- Cloudflare répond pareil pour un jeton expiré et pour un droit qui manque : le message cite les deux.
- Un domaine que le jeton n'ouvre plus est une erreur, jamais un enregistrement disparu.
- Essayé avec un faux Cloudflare et avec Pebble. Les réponses à un jeton faux ont été relevées sur le vrai ; le reste vient de sa documentation, qui ne donne pas les codes d'erreur. Pas encore essayé avec un vrai compte : voir [les étapes](../essai-cloudflare.md).

## Alternatives écartées

- Le SDK de Cloudflare et `libdns` : une dépendance par fournisseur, pour cinq requêtes. `libdns` ne garantit pas les identifiants (ADR-0033).
- Activer le proxy, ou le proposer par domaine : il change l'adresse visible, les certificats et le contrôle de l'accès depuis Internet. À revoir si le besoin vient.
