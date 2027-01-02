# Documentation de VirtualFleet Core

[In English](../en/README.md)

1. [Installer, ouvrir l'interface, mettre à jour](installation.md)
2. [Instances](instances.md) : créer, modifier, grouper, adopter ce qui existe déjà
3. [Réseaux, stockage et trafic](network.md) : pare-feu, points d'entrée, réplicas, domaines
4. [Visites d'un site](visits.md) : pages vues, visiteurs, provenance
5. [Applications](apps.md) : depuis un dépôt Git, un fichier Docker Compose ou le catalogue
6. [Sauvegardes et instantanés](backups.md)
7. [Surveiller](monitoring.md) : charge, alertes, sécurité, notifications
8. [Routines](routines.md) : des scripts à heure fixe ou quand quelque chose arrive
9. [Comptes, droits et accès](accounts.md)
10. [Agents IA](agents.md) : ce qu'ils font seuls, ce qui attend votre accord

L'interface web a sept rubriques, toujours à gauche : Accueil, Instances, Applis, Réseau, Données, Suivi et Réglages. À côté, une liste montre ce que contient la rubrique ouverte. « Créer », en haut, propose tout ce qui peut être créé. Sur un téléphone, la barre du bas mène à l'accueil, aux instances, à ce qui est à traiter et au reste.

« Rechercher », en haut de chaque page de l'interface, trouve tout ce que votre rôle permet de voir : instances, applications, projets, réseaux, ports, domaines, volumes, images, sauvegardes, alertes, comptes, pages. Elle trouve aussi un réglage par son nom, même celui d'une instance (« web mémoire »), ouvre sa page et le met en évidence. Elle lance enfin les actions que permet votre rôle. L'activité et l'audit se cherchent sur leur page, où la dernière réponse mène. Un secret se trouve par son nom, jamais par sa valeur. La touche : Ctrl + K, ou Cmd + K sur un Mac.

Références : [toutes les commandes](../cli.md) (en anglais), [l'API](api.md), [les SDK](sdk.md), [l'architecture](architecture.md), [les décisions](../adr/README.md), [contribuer](../../CONTRIBUTING.md#contribuer), [la sécurité](../../SECURITY.md#sécurité).
