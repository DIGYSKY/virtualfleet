# Visites d'un site

VirtualFleet compte les visites d'un point d'entrée : les pages vues, les visiteurs, d'où ils viennent et ce qu'ils parcourent. Rien n'est ajouté aux pages du site, et aucune adresse IP n'est conservée ni envoyée ailleurs. C'est arrêté tant que vous ne le demandez pas.

## Compter les visites

Dans l'interface web, ouvrez un point d'entrée, puis l'onglet « Visites » et « Compter les visites ». Ou :

```sh
sudo vfctl set entrypoint web-in visits=on     # off arrête, et garde ce qui est déjà compté
vfctl visits web-in                            # les 30 derniers jours
vfctl visits web-in --period 12mo              # ou 7d, 90d, all
vfctl visits web-in --visitor 5f1d6c2a9b3e4870 # le parcours d'un visiteur
sudo vfctl delete visits web-in                # tout effacer
```

La page montre les visiteurs, les venues et les pages vues du jour et de la période, un graphique par jour, les pages avec une recherche, les pays, les villes, les fournisseurs d'accès, les derniers visiteurs avec leur parcours, et les 50 dernières pages vues.

- **Un visiteur** est une adresse IP. Les personnes d'un même foyer comptent donc souvent pour une seule, et quelqu'un qui passe du Wi-Fi au réseau mobile compte comme nouveau. En IPv6, c'est le réseau du foyer (`/64`) qui compte.
- **Une venue** se termine après 30 minutes sans page vue. Le nombre de venues dit si un visiteur est revenu.
- **Une page vue** est une page que quelqu'un a ouverte. La même page rechargée dans les 10 secondes ne compte pas deux fois.
- **Sont comptés à part** : les robots qui s'annoncent, les erreurs, et les fichiers que les pages chargent. Un robot qui se fait passer pour un navigateur est compté comme un visiteur, jusqu'à 60 pages par minute.
- **En TCP et en UDP**, il n'y a pas de pages : VirtualFleet compte les visiteurs, leurs venues, leur provenance et le volume échangé.

Compter n'attend rien et ne ralentit pas le site : mesuré sur un Mac, cela ajoute environ 3 millionièmes de seconde par page. Si le nœud est débordé, des visites sont perdues, jamais des requêtes.

## Ne pas compter certaines visites

```sh
sudo vfctl set entrypoint web-in uncounted=203.0.113.7,2001:db8:1:2::/64   # votre bureau ; none pour compter tout le monde
```

Quand votre adresse change, ouvrez plutôt `/.virtualfleet/visits` sur votre site, avec chaque navigateur : un bouton y arrête de compter ce navigateur pendant un an. Vos visiteurs peuvent faire de même.

## Un site qui change de page sans se recharger

Certains sites, comme ceux faits avec React ou Vue, n'appellent le serveur qu'à la première page. Pour compter les suivantes, collez cette ligne dans le site :

```html
<script src="/.virtualfleet/visits.js" defer></script>
```

Elle est facultative. Ce petit fichier vient de votre point d'entrée, n'écrit rien dans le navigateur, et n'envoie que l'adresse de la page, sans ce qui suit `?`. Si le site a une politique de sécurité du contenu (CSP), elle doit accepter `'self'` pour `script-src` et `connect-src`.

## Le pays, la ville et le fournisseur

Dès qu'un point d'entrée compte ses visites, le nœud télécharge chaque mois la base gratuite de [DB-IP](https://db-ip.com), environ 65 Mo, qui en prend 130 sur le disque. Les adresses sont cherchées dans cette copie : aucune ne part vers un service extérieur. Les lieux sont approximatifs, surtout la ville.

```sh
sudo vfctl settings visits-places=off          # ni téléchargement, ni pays ; la base est effacée
```

La licence de cette base demande un lien vers DB-IP partout où ses résultats sont montrés : il est déjà dans l'interface. Ajoutez-le si vous les publiez ailleurs.

## Derrière Cloudflare, ou un autre relais

Un relais reçoit les visiteurs à la place de votre nœud : sans rien dire, tous semblent avoir son adresse. Indiquez celui à qui vous faites confiance :

```sh
sudo vfctl set entrypoint web-in relays=cloudflare      # ses réseaux sont connus
sudo vfctl set entrypoint web-in relays=192.0.2.10      # l'adresse de votre propre relais ; none pour aucun
```

L'adresse qu'il annonce dans `X-Forwarded-For` devient alors celle du visiteur, pour les visites, pour `allow=`, pour les essais du mot de passe, pour `visitor-limit=` et pour l'application. Le même en-tête envoyé par n'importe qui d'autre est ignoré.

- N'indiquez que des machines de confiance : un relais peut annoncer l'adresse qu'il veut, donc aussi une de celles que `allow=` laisse entrer.
- Avec `relays=cloudflare`, un autre client de Cloudflare peut faire passer ses requêtes par ces mêmes réseaux. Ne comptez pas sur `allow=` seul pour protéger un site placé derrière.
- Cela ne vaut qu'en HTTP et en HTTPS.

## Ce qui est conservé

| Conservé | Jamais conservé |
| --- | --- |
| Une empreinte de l'adresse IP, propre à chaque point d'entrée | L'adresse IP |
| L'adresse de la page, sans ce qui suit `?` | Ce qui suit `?`, et les longs codes dans l'adresse |
| La date et l'heure | Le navigateur, l'appareil, la page d'origine |
| Le pays, la ville et le fournisseur d'accès | Un cookie, sauf pour qui refuse d'être compté |

Les visites sont gardées 13 mois, et prennent 500 Mo au plus : au-delà, les jours les plus anciens de tous les points d'entrée sont effacés.

```sh
sudo vfctl settings visits-history=6mo visits-limit=1G   # 25 mois au plus
```

Elles sont dans `/var/lib/virtualfleet/visits.db`, que les sauvegardes de VirtualFleet ne prennent pas. Supprimer un point d'entrée efface aussi ses visites.

## Informer les visiteurs

Une empreinte reste une donnée personnelle : VirtualFleet l'utilise pour reconnaître quelqu'un qui revient. Vos visiteurs doivent le savoir, et pouvoir refuser. Voici un texte à adapter, pour la page « Confidentialité » de votre site :

> Ce site mesure son audience pour savoir quelles pages sont utiles. À chaque page ouverte, il enregistre son adresse, la date et l'heure, et la ville et le fournisseur d'accès déduits de votre adresse IP. L'adresse IP elle-même n'est pas conservée : elle est remplacée par une empreinte propre à ce site. Ces informations sont conservées 13 mois sur notre serveur et ne sont transmises à personne. Aucun cookie n'est utilisé pour cette mesure. Pour ne plus être compté, ouvrez la page `/.virtualfleet/visits`.

Cette page existe sur chaque point d'entrée qui compte ses visites, en français et en anglais. Ce texte est une aide, pas un avis juridique : ce que la loi demande dépend de votre site et de votre pays.
