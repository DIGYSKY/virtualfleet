# ADR-0031 — Dédier une VM à un projet

- **Statut** : Accepté ; le besoin est de Lilyan, les détails sont à confirmer
- **Date** : 2026-12-23
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Lilyan veut pouvoir isoler un projet : tout ce qu'il déploie se fait dans une VM, et rien ne touche au reste du nœud (ticket 186). Amiral sait déjà gérer des conteneurs et des VM à l'intérieur d'une VM ([ADR-0023](0023-instances-imbriquees.md)). Il manquait d'y construire les images, d'y déployer une application, et d'y amener les visiteurs.

## Décision

**La VM se choisit à la création du projet**, et pour de bon : `amiral add project boutique vm=yes`. Elle s'appelle `<projet>-vm`, avec Debian 13, 2 vCPU, 4 Go de mémoire et 40 Go de disque par défaut. C'est ensuite une VM ordinaire, dont les réglages se changent sur sa page.

**Tout se passe à l'intérieur** : la construction des images, les conteneurs, les réseaux et les volumes, avec le Docker de la VM. Une application s'appelle donc `boutique-vm/panier`. Construire ne prend au nœud que les ressources de la VM.

**Un script `deploy-vm.sh` crée ses VM dans celle du projet.** Si le nœud n'autorise pas la virtualisation imbriquée, il est refusé avec cette explication. Il ne crée jamais une VM à côté.

**Les droits de Docker Compose sont tous accordés dans une VM dédiée.** Un conteneur privilégié, un dossier de la machine ou la socket de Docker n'y donnent accès qu'à cette VM. C'est elle la frontière.

**Le nœud clone le dépôt et envoie les fichiers à la VM.** Le jeton de la forge ou du registre n'est donc jamais écrit dans la VM. Un intrus dans une application ne peut pas lire les autres dépôts. Pour télécharger une image privée, le Docker de la VM reçoit le compte du registre le temps de la demande, comme celui du nœud.

**Les domaines restent au nœud**, qui transmet les visiteurs. Les conteneurs d'une VM ont des adresses que le nœud ne peut pas joindre, et deux VM peuvent avoir les mêmes. La « porte » de la VM gagne donc un port vsock, 7445 : le nœud y écrit une adresse et un port, la VM s'y connecte et relaie. Aucun port n'est ouvert sur le réseau. Le répartiteur ne réutilise jamais pour une VM une connexion ouverte vers une autre.

**La VM vit et disparaît avec le projet.** La supprimer seule est refusé. Supprimer le projet la supprime, s'il n'a plus d'application, si rien d'autre n'y est géré par Amiral et si elle n'est pas protégée.

## Conséquences

- Une VM ordinaire avec `inside=` profite aussi de la porte : un point d'entrée peut mener à ce qu'elle contient. Sur une VM créée avant cette version, il faut relancer `amiral setup-script`.
- Construire demande Docker 29.10.2 ou plus récent. Le script installe donc le Docker officiel sur Debian et Ubuntu, au lieu de celui de la distribution.
- Le premier démarrage prend quelques minutes. Une application ajoutée avant attend jusqu'à 20 minutes que la VM soit prête.
- 384 connexions au plus passent en même temps vers l'intérieur des VM, toutes VM confondues : chacune prend un des ports réservés à root, seule preuve pour la VM que c'est bien le nœud qui appelle.
- Si la VM est arrêtée, toutes les applications du projet le sont. Une version demandée pendant ce temps échoue et le dit.
- Un projet existant ne peut pas passer dans une VM : il faut en créer un autre et y ajouter ses dépôts.
- Le trajet complet dans une vraie VM est essayé par `TestProjectInItsOwnVM`. Le runner de la CI n'a pas `CAP_NET_BIND_SERVICE` et le saute : il a été lancé à la main le 2026-12-24, et la première version était en ligne en 2 min 40.

## Alternatives écartées

- Cloner dans la VM : le jeton de la forge y entrerait, alors que la VM sert justement à contenir ce qui n'est pas sûr.
- Publier les ports sur l'adresse de la VM : ils seraient ouverts à tout son réseau, et il faudrait en choisir un par application.
- Un répartiteur dans chaque VM : une seconde configuration et des certificats à tenir à jour, pour le même résultat.
- Construire sur le nœud et envoyer l'image : un Dockerfile malveillant s'exécuterait hors de la VM.
