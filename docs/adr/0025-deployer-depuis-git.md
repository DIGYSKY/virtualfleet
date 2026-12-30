# ADR-0025 — Déployer depuis un dépôt Git

- **Statut** : Accepté ; le cadre a été choisi par Lilyan, les détails sont à confirmer
- **Date** : 2026-12-23
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Mettre une application en ligne demandait de construire son image ailleurs, de la pousser dans un registre, puis de modifier l'instance. Amiral doit partir du dépôt (tickets 186 et 207). Cet ADR couvre les dépôts publics avec un Dockerfile, les versions et le retour arrière. Les dépôts privés, les déclencheurs, Compose et `deploy-vm.sh` s'appuieront dessus.

## Décision

**Projets et applications.** Un projet réunit des applications, une par dépôt déployé. Le projet donne son nom au groupe de ses instances. Une application donne le sien à son conteneur, qui reste une instance ordinaire : ses réglages, ses mesures, sa console et ses points d'entrée sont au même endroit que pour les autres. L'application ne garde que ce qui sert à construire.

**Construire sur le nœud**, une version à la fois. L'agent clone le dépôt sans passer par le programme `git`, ni exécuter de script du dépôt, puis confie la construction au BuildKit de Docker. Elle a droit à la moitié de la mémoire et à tous les cœurs sauf un, pendant une heure au plus. Fixer ces limites demande root : sans lui, la construction a lieu quand même, et son journal le signale. Les fichiers du clone ont les droits habituels (`0644`, `0755` pour un dossier ou un programme), quels que soient ceux du service (ajouté le 2026-12-28, ticket 298) : l'image les garde, et le compte de son programme doit pouvoir les lire. Le dossier qui contient le clone reste fermé. L'image s'appelle `localhost/amiral/<application>:<numéro>` : aucun registre ne porte ce nom, rien ne peut donc la télécharger d'ailleurs.

**Une version** est un commit construit, avec un numéro. Elle attend, se construit, se met en ligne, puis devient « précédente ». Une seule attend à la fois : une plus récente prend sa place. L'état est dans la base, et un redémarrage du serveur reprend le travail où il en était.

**Qui n'est pas administrateur ne choisit pas le code** (depuis la 1.0.1). Une version tourne avec les secrets et les droits de son projet, et les forges donnent n'importe quel commit par son numéro, même s'il n'est que dans une pull request. Un opérateur ou un jeton de ce rôle ne peut donc demander qu'un des 1 000 derniers commits de la branche suivie, ou une étiquette suivie : un retour arrière et une CI en retard restent possibles. Un administrateur n'a pas cette limite.

**Mettre en ligne sans coupure.** La nouvelle version démarre à côté de l'ancienne. Elle est prête quand son contrôle de santé réussit ou, sans contrôle, quand son port répond. Elle prend alors le nom de l'ancienne, qui s'arrête proprement quelques secondes plus tard. Deux versions ne peuvent pas partager un volume où elles écrivent, un port du nœud ou une adresse fixe : dans ce cas, l'ancienne s'arrête d'abord, et revient si la nouvelle ne tient pas.

**En cas d'échec**, l'ancienne version reste en ligne. L'erreur et les dernières lignes du programme sont dans le journal de la version, et une alerte reste ouverte jusqu'à la prochaine version réussie.

**Revenir en arrière** crée une nouvelle version à partir d'une image déjà construite. Les réglages du conteneur restent ceux d'aujourd'hui, et ses données ne reculent pas. Cinq versions précédentes gardent leur image, un nombre réglable ; au-delà, l'image est effacée, et reconstruite si on demande cette version.

**Lire le Dockerfile** (ajouté le 2026-12-24, ticket 246 ; choix de Lilyan). Le nœud lit le fichier avec l'analyseur de BuildKit, sans rien construire : port, volumes, étapes, arguments sans valeur par défaut. Les variables viennent du `.env.example` le plus proche du Dockerfile. Ces valeurs remplissent la fenêtre d'ajout et restent modifiables. Celle d'un secret n'est jamais reprise, ni affichée.

**Lire un fichier de variables** (ajouté le 2026-12-24). Amiral a son propre lecteur, `internal/envfile`, le même en Go et dans l'interface web, avec des cas d'essai communs. Celui de Docker Compose refuse tout le fichier pour une seule ligne qu'il ne comprend pas, comme `MAIL_FROM="Mon site" <moi@exemple.fr>`. Ici, chaque ligne se lit seule et une valeur n'est jamais remplacée par une autre (`$NOM` reste tel quel). Dans un exemple, une ligne fausse est ignorée. Dans ce que quelqu'un saisit ou donne avec `env-file=`, elle est signalée avec son numéro et rien n'est envoyé. La commande que l'interface affiche ne contient pas les valeurs des variables d'un conteneur.

**Quand le fichier change**, Amiral compare chaque version construite avec ce à quoi quelqu'un a déjà répondu, et propose la différence dans une alerte, même si la version a échoué. Accepter donne les variables et les volumes au conteneur avec la version suivante, sans remplacer ce qu'il a ; les points d'entrée suivent le nouveau port une fois la version en ligne. Un port choisi à la main n'est pas remis en cause. La première version ne propose rien, y compris pour une application créée avant cette fonction.

**Supprimer une application efface ce que ses constructions ont laissé** (ajouté le 2026-12-24, ticket 259). Docker garde le résultat de chaque étape pour aller plus vite la fois suivante : une copie du code, et tout ce que la construction a téléchargé, parfois plusieurs gigaoctets. Ce cache est commun à tout le nœud et ne dit pas à qui il sert. Amiral note donc, à la fin de chaque construction, même échouée ou annulée, les étapes qu'elle a créées ou reprises. Quand l'application disparaît, il efface celles qu'elle était seule à utiliser. Il laisse les étapes d'une autre application, celles qu'Amiral n'a pas créées et celles qu'une construction faite sans lui a reprises depuis. Si Docker ou la VM du projet est arrêté, il réessaie plus tard. Chaque application a aussi ses propres dossiers `RUN --mount=type=cache` et sa propre copie du code, qui étaient partagés entre toutes.

**Le cache se voit et se vide à la main** (ajouté le 2026-12-27, ticket 264), pour le nœud et pour la VM de chaque projet. Par défaut, seules partent les étapes notées par VirtualFleet que personne d'autre n'a reprises depuis. Avec `all`, tout part, y compris ce qui a été construit sans lui ou avant ce suivi. C'est réservé à l'administrateur, annoncé avant, et refusé pendant une construction, qui perdrait les étapes qu'elle vient de faire. La place annoncée ne compte pas ce qu'une image garde aussi : le vider ne la libérerait pas.

**Le cache de VirtualFleet a une limite** (ajouté le 2026-12-29, ticket 392). Docker ne réduit son cache que très tard : 19 Gio en deux jours de mises en ligne sur un serveur. Ce que les constructions de VirtualFleet ont laissé est limité à 10 Gio par défaut, réglable ou désactivable, sur le nœud et dans chaque VM de projet. Après une construction, quand plus aucune version n'attend, les étapes utilisées il y a le plus longtemps partent les premières, jamais avant celles qui en viennent. Ce qui n'est pas à VirtualFleet n'est ni compté ni touché. Ce ménage a lieu à côté des déploiements et cède la place : une construction, ou un vidage demandé, l'arrête, et il reprend ensuite. Rien n'a lieu au démarrage : après une mise à jour, l'administrateur peut changer la limite avant la première construction. Un vidage demandé qui dure plus de 45 secondes continue seul, et la réponse le dit (ticket 392 : après 5 minutes, il finissait en « internal error » alors que Docker avait tout effacé).

**Le ménage automatique efface par petites quantités** (ajouté le 2026-12-30, ticket 392). Sur un serveur dont `/` est monté avec `discard`, effacer 17 Go d'un coup a saturé le disque pendant des heures, et une application a répondu 503. Le ménage retire au plus environ 1 Gio par moteur toutes les 5 minutes, sans rien retenir entre deux, donc une construction passe quand elle veut. Comme les autres travaux, il attend pendant une mise à jour de VirtualFleet. Quand le disque du nœud est monté avec `discard`, il retire 256 Mio toutes les 30 minutes : les pauses ne réduisent pas le travail total du disque, elles l'étalent pour qu'il réponde encore à côté. Retirer `discard` au profit de `fstrim.timer` est le vrai remède, et VirtualFleet ne le fait pas à la place de l'administrateur. Le vidage demandé à la main reste en une fois, après un avertissement : la personne veut la place tout de suite.

**Sécurité.**
- Construire demande Docker 29.10.2 ou plus récent : les versions d'avant laissent un Dockerfile sortir de sa construction (CVE-2026-147367 et CVE-2026-147368).
- Le dépôt ne choisit aucun droit : les réglages du conteneur viennent d'Amiral, jamais du code.
- Les secrets de construction sont chiffrés avec `secret.key`, passent par les montages de BuildKit et sont masqués dans le journal. Ils ne ressortent pas de l'API. Changer un secret refait les étapes : BuildKit ignore sa valeur, donc une empreinte lente des secrets donne son nom à la machine de construction, dont il tient compte.
- Créer, modifier et supprimer est réservé à l'administrateur. Un opérateur peut déployer, revenir en arrière et annuler.

## Conséquences

- Qui peut écrire dans la branche déployée choisit ce qui tourne sur le nœud, avec les droits donnés au conteneur.
- Qui écrit dans le dépôt choisit aussi les adresses des sous-modules, et c'est le nœud qui s'y rend. Elles ne peuvent donc pas mener à un réseau privé, même par une redirection, sauf sur le serveur du dépôt lui-même (2026-12-28). Les adresses du nœud, même publiques, comptent comme privées. Quand le nœud passe par un proxy HTTP, c'est ce proxy qui décide où mènent les noms.
- La mémoire doit suffire aux deux versions pendant la bascule.
- Les images de construction occupent le disque du nœud. Amiral efface les siennes. Tant que l'application existe, Docker gère le cache de ses étapes, que l'administrateur peut vider.
- Ce qui a été construit avant le suivi du cache n'est pas noté, et reste après la suppression : seul un vidage complet l'enlève.
- BuildKit ne donne que des dates : une construction faite sans Amiral et finie à la même seconde peut être prise pour la sienne. Au pire, ses étapes sont à refaire. De même, une étape encore occupée cinq secondes après une annulation peut rester.
- Les journaux des versions sont des fichiers, dans `<state-dir>/releases`. Ils disparaissent avec leur application.
- Ce que le dépôt ne demande plus n'est pas retiré, ni signalé : un volume peut encore contenir des données.
- Les fichiers Compose et les scripts n'ont pas ces propositions : leurs variables manquantes arrêtent déjà la version avec un message clair.
- Revenir à une version d'avant un changement de port demande de remettre l'ancien port : le retour échoue sinon, et la version en ligne reste.
- Changer un réglage du conteneur ne crée pas de version : le retour arrière ne le défait pas.

## Alternatives écartées

- Pousser l'image dans un registre : un service de plus à gérer pour un seul nœud. À revoir avec plusieurs nœuds.
- Deviner comment construire sans Dockerfile : beaucoup de cas, et un résultat difficile à prévoir.
- Garder les réglages avec chaque version : revenir en arrière remettrait aussi d'anciens mots de passe et d'anciennes limites.
- Vider tout le cache à chaque suppression : les autres applications, et ce qui se construit sans Amiral, repartiraient de zéro.
- Un BuildKit par application : un conteneur privilégié de plus pour chacune, et les images de base en double.
- Lancer `git` et `docker build` : deux programmes à installer et à surveiller, et des options à protéger de ce que contient le dépôt.
