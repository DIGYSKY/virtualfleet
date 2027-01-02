# ADR-0070 — Pare-feu du nœud, par pilotes

- **Statut** : Accepté ; un gestionnaire complet, par pilotes, UFW et nftables d'abord : choix de Lilyan le 2027-01-01. Les détails marqués « à confirmer » sont choisis par Claude
- **Date** : 2027-01-01
- **Décideur** : Lilyan, et Claude par délégation
- Complète l'[ADR-0034](0034-ipv6-et-pare-feu.md), qui ne traite que le pare-feu des VM, et l'[ADR-0068](0068-poste-de-controle-de-la-securite.md)

## Contexte

Le poste de contrôle dit ce que le serveur expose, sans pouvoir le corriger. Lilyan veut un vrai gestionnaire de pare-feu (ticket 413), capable de piloter plusieurs programmes, un seul à la fois. Le risque est connu : une mauvaise règle coupe SSH, et un serveur loué devient injoignable.

## Décision

### Une interface commune, des pilotes

Une configuration (règles, choix par défaut, redirections, journal) est la même pour tous. Chaque pilote dit ce qu'il sait faire, et l'interface ne propose rien d'autre. firewalld viendra avec les distributions qui l'utilisent (ticket 92) ; actif, il rend la page en lecture seule.

- **UFW** reste maître de ses fichiers. VirtualFleet n'écrit que les lignes qui décrivent ses règles (« tuple ») dans `user.rules` et `user6.rules`, puis demande à UFW de réécrire lui-même ce qui en découle, et relit le tout. Lancer une commande `ufw` par règle laisserait le serveur à moitié changé entre deux. Une règle qu'on ne sait pas représenter se déplace ou se supprime, et garde son texte.
- **nftables** a une table à lui, `inet virtualfleet_node`, remplacée d'un seul coup. **Jamais de `flush ruleset`** : les règles de Docker, de libvirt, de fail2ban, des VM et des ponts ([ADR-0059](0059-pont-du-noeud.md)) n'y survivraient pas. La configuration de l'administrateur (`/etc/nftables.conf`) est montrée et laissée en place, pas reprise *(à confirmer)*.
- **Changer de pilote** traduit la configuration, montre ce qui serait perdu, puis suit le même essai que le reste.
- Les règles désactivées, qu'aucun des deux ne connaît, sont gardées par VirtualFleet et remises à leur place.

### Les ports publiés par Docker

Docker détourne un port publié avant que la chaîne d'entrée ne le voie : une règle d'UFW n'y fait rien. Les règles d'entrée sont donc appliquées aussi à ce trafic, avec le port que le visiteur a demandé, dans la table de VirtualFleet, même quand UFW tient le reste.

Un port publié qu'aucune règle ne nomme reste ouvert *(à confirmer)* : allumer un pare-feu ne doit pas couper des sites que l'administrateur a publiés exprès. Un réglage ferme tout. Dès qu'une règle laisse entrer quelqu'un sur un port, les autres suivent le choix par défaut de ce qui entre : « autoriser 5432 depuis mon bureau » veut dire « et personne d'autre ».

### Un essai, puis un accord

- Avant, VirtualFleet rejoue les règles d'avant et d'après sur les ports qui répondent, et dit ce qui se ferme : SSH, l'interface, les points d'entrée, la session de celui qui demande.
- Tout ce qu'un pare-feu applique est dans des fichiers. Ceux d'avant sont d'abord copiés dans `undo.json`. Revenir, c'est les remettre et recharger : le même chemin sert à l'expiration, à l'annulation, à la mort du service (`ExecStopPost`) et au redémarrage, avant que le pare-feu ne démarre.
- **L'accord doit venir d'une connexion ouverte après le changement.** Un pare-feu laisse vivre les connexions en cours : un clic dans la page déjà ouverte ne prouverait rien. Le serveur ferme les anciennes connexions qui confirment, le navigateur en ouvre alors une autre. Par le socket local, c'est l'heure de la connexion SSH qui compte, lue par le numéro que le noyau donne à chaque connexion : `sudo` et `tmux` ne la rajeunissent pas.
- `--yes` lance l'essai sans question, et ne le garde jamais.

### Un service root à part

`virtualfleet-nodewall.service`, lancé par sa socket, sur le modèle du pont. Il ne reçoit qu'une configuration, qu'il valide de nouveau : ni commande, ni chemin, ni texte de règle libre (celui d'une règle inconnue doit être déjà dans les fichiers). Ses droits : réseau, et écriture dans `/etc/ufw`, `/etc/default` et ses dossiers.

Toutes les 5 minutes, le serveur lui demande de remettre la table si un autre programme l'a effacée. Un changement annulé par le nœud est noté dans l'audit.

### Qui peut

Un administrateur avec son compte, son mot de passe et son code, ou `vfctl` sur le serveur. Ni jeton d'API, ni jeton d'administration, ni routine, ni agent IA : une clé volée ne doit pas pouvoir ouvrir le serveur.

## Conséquences

- Les redirections n'existent qu'avec nftables *(à confirmer)* : UFW les demande dans `before.rules`, écrit à la main.
- Ce qui traverse par un pont, entre des VM ou des conteneurs, ne dépend pas du choix « ce qui traverse » : Docker, libvirt et les VM ont leurs règles.
- Une règle d'un autre programme peut bloquer ce qu'une règle d'ici laisse passer. La page les montre pour cette raison.
- En IPv6, un port publié dont le conteneur n'a pas d'adresse IPv6 est servi par `docker-proxy`, un programme du serveur : il suit les règles d'entrée. L'essai l'annonce avant.
- Une adresse bloquée garde ses connexions ouvertes.
- Sans le paquet, rien ne remet la table de nftables au démarrage.

## Alternatives écartées

- **Une commande `ufw` par règle** : lente, et sans retour en arrière d'un bloc.
- **Écrire dans `/etc/nftables.conf`** : il commence d'habitude par `flush ruleset`, et appartient à l'administrateur.
- **Se fier à un minuteur (`at`, `sleep`) pour annuler** : il disparaît avec un redémarrage.
- **Confirmer par la page déjà ouverte** : c'est le piège que l'essai doit éviter.
- **Fermer par défaut les ports des conteneurs** : plus sûr, mais le premier essai couperait tous les sites publiés.
