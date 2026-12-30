# ADR-0065 — Exporter les bases de données avant une sauvegarde

- **Statut** : Accepté ; l'export d'office pour les nouvelles bases du catalogue, et proposé pour les autres, est choisi par Lilyan le 2026-12-29
- **Date** : 2026-12-29
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Une sauvegarde copie les fichiers d'une base de données ([ADR-0035](0035-sauvegardes.md)). Cette copie ne sert qu'à la même version majeure du même programme : PostgreSQL 18 ne lit pas les fichiers de PostgreSQL 17. Elle ne permet pas non plus de reprendre les données ailleurs (ticket 351).

## Décision

**Un conteneur peut exporter ses données juste avant sa sauvegarde.** Le réglage `backup_export` vaut `postgresql`, `mariadb` (qui sert aussi à MySQL), une commande pour le shell du conteneur, ou `none`. Ce que la commande écrit sur sa sortie standard est gardé dans la sauvegarde, à côté des volumes, compressé et chiffré comme eux.

**L'export s'ajoute à la copie des volumes, il ne la remplace pas.** La copie ramène tout, l'export ramène une base.

**Il se fait pendant que le conteneur tourne**, avant la pause ou l'arrêt. Un conteneur arrêté n'a pas d'export, et la sauvegarde le dit.

**Un export qui échoue ne fait pas échouer la sauvegarde.** Elle est gardée, avec la raison, et une alerte s'ouvre jusqu'au prochain export réussi. Une sortie vide est un échec. Au bout d'une heure, réglable, l'export est abandonné.

**Les bases installées depuis le catalogue sont exportées d'office**, à partir de cette version. Rien ne change pour celles qui existent : l'interface le propose en un clic, et un refus est retenu.

**VirtualFleet sait recharger un export de PostgreSQL et de MariaDB**, dans l'instance d'origine ou dans une autre qui tourne, même plus récente. Ce que contient cette instance est d'abord sauvegardé.

- PostgreSQL charge l'export dans une base à côté, qui ne prend la place de l'ancienne qu'une fois complète.
- MariaDB ne sait pas renommer une base : elle est vidée, puis remplie. Si le chargement échoue, la sauvegarde faite juste avant est remise.

L'export d'une commande se télécharge seulement : VirtualFleet ne sait pas ce qu'il contient.

**Le format des sauvegardes ne change pas de numéro.** L'export est une partie de plus, qu'une version plus ancienne ignore.

## Conséquences

- Seule la base que nomment les variables de l'image officielle est exportée. Une autre base du même serveur demande une commande.
- MariaDB et MySQL n'ont pas d'export d'office quand aucune variable ne nomme leur base.
- L'export et la copie des volumes ne sont pas du même instant : quelques secondes les séparent.
- VirtualFleet recharge les données sans les droits donnés à d'autres comptes. Le fichier de PostgreSQL les contient, pour qui le charge à la main.
- La sauvegarde grossit de la taille de l'export compressé.
- La commande se lit dans les réglages de l'instance : elle ne doit pas contenir de mot de passe. Le journal d'audit dit seulement qu'elle a changé.
- Les VM et les instances à l'intérieur d'une autre n'ont pas d'export.

## Alternatives écartées

- **Remplacer la copie des volumes par l'export** : les autres bases, les comptes et les réglages du serveur seraient perdus.
- **Écrire l'export dans un volume du conteneur** : il faudrait y trouver la place, puis l'effacer.
- **Faire échouer la sauvegarde avec l'export** : un mot de passe changé priverait de toute sauvegarde.
- **L'activer pour toutes les bases existantes** : leurs sauvegardes changeraient de durée et de taille sans que personne ne l'ait demandé.
