# Décisions d'architecture (ADR)

Format et règles : voir [ADR-0001](0001-consigner-les-decisions.md). Un ADR accepté ne se réécrit pas, on le remplace par un nouveau. Ceux d'avant le 0045 disent « Amiral » : c'était le nom de code de VirtualFleet.

| N° | Décision | Statut |
| --- | --- | --- |
| [0001](0001-consigner-les-decisions.md) | Consigner les décisions d'architecture | Accepté |
| [0002](0002-un-binaire-trois-roles.md) | Un binaire, trois rôles, un agent derrière une interface | Accepté |
| [0003](0003-go-pur-sans-cgo.md) | Go pur, sans cgo | Accepté |
| [0004](0004-api-rest-openapi-d-abord.md) | API REST décrite d'abord en OpenAPI | Accepté |
| [0005](0005-pilote-kvm-go-libvirt.md) | Pilote KVM avec go-libvirt et libvirtxml | Accepté |
| [0006](0006-pilote-docker-sdk-moby.md) | Pilote Docker avec le SDK officiel moby | Accepté |
| [0007](0007-etat-sqlite-embarque.md) | État dans SQLite embarqué | Accepté |
| [0008](0008-ressources-gerees-externes-lecture-seule.md) | Ressources gérées marquées, externes en lecture seule | Accepté |
| [0009](0009-reconciliation-sans-ecraser-les-derives.md) | État voulu et réconciliation, sans écraser les dérives | Accepté |
| [0010](0010-cli-cobra-verbe-d-abord.md) | CLI avec cobra, verbe d'abord | Accepté |
| [0011](0011-interface-web-poc-htmx.md) | Interface web du POC en htmx | Accepté, pour le POC seulement (v1 : 0012) |
| [0012](0012-interface-web-v1-react.md) | Interface web de la v1 en React | Accepté |
| [0013](0013-bibliotheques-de-l-interface.md) | Bibliothèques de l'interface web | Accepté |
| [0014](0014-mesures-de-charge.md) | Mesures de charge et historique | Accepté |
| [0015](0015-console.md) | Console des VM et des conteneurs | Accepté |
| [0016](0016-points-d-entree-et-replicas.md) | Points d'entrée, réplicas et capacité automatique | Accepté |
| [0017](0017-certificats.md) | Certificats des points d'entrée | Accepté |
| [0018](0018-comptes-et-audit.md) | Comptes, rôles, jetons d'API et audit | Accepté |
| [0019](0019-un-jeton-n-admet-personne.md) | Un jeton d'API n'admet personne | Accepté, complète 0018 |
| [0020](0020-modifier-et-copier.md) | Modifier et copier une instance | Accepté |
| [0021](0021-reseaux-et-stockage.md) | Réseaux et stockage | Accepté |
| [0022](0022-adopter-une-instance.md) | Adopter une instance | Accepté |
| [0023](0023-instances-imbriquees.md) | Instances imbriquées | Accepté |
| [0024](0024-comptes-de-registre.md) | Comptes des registres d'images | Accepté |
| [0025](0025-deployer-depuis-git.md) | Déployer depuis un dépôt Git | Accepté |
| [0026](0026-forges-et-declencheurs.md) | Accès aux forges et mises à jour automatiques | Accepté |
| [0027](0027-docker-compose.md) | Déployer un fichier Docker Compose | Accepté |
| [0028](0028-domaine-de-l-interface.md) | Domaine et certificat de l'interface | Accepté |
| [0029](0029-journal-serie.md) | Journal série des VM | Accepté |
| [0030](0030-deployer-un-script-dans-une-vm.md) | Déployer un script dans une VM | Accepté |
| [0031](0031-vm-dediee-a-un-projet.md) | Dédier une VM à un projet | Accepté |
| [0032](0032-scripts-des-nouvelles-vm.md) | Scripts exécutés à la création d'une VM | Accepté |
| [0033](0033-domaines-et-sous-domaines.md) | Domaines et sous-domaines | Accepté, complète 0017 |
| [0034](0034-ipv6-et-pare-feu.md) | IPv6 des instances et pare-feu des VM | Accepté, complète 0021 |
| [0035](0035-sauvegardes.md) | Sauvegardes et restauration | Accepté |
| [0036](0036-instantanes-des-vm.md) | Instantanés des VM | Accepté |
| [0037](0037-notifications.md) | Notifications | Accepté |
| [0038](0038-volumes-dans-un-pool.md) | Volumes de conteneurs dans un pool | Accepté |
| [0039](0039-groupes.md) | Groupes d'instances | Accepté |
| [0040](0040-catalogue-d-applications.md) | Catalogue d'applications | Accepté, complète 0027 |
| [0041](0041-adresses-et-reseaux.md) | Adresse gardée par une VM, conteneur sur plusieurs réseaux | Accepté, complète 0021 |
| [0042](0042-secrets-partages.md) | Secrets partagés | Accepté |
| [0043](0043-apercus-par-pull-request.md) | Aperçus par pull request | Accepté, complète 0025 et 0026 |
| [0044](0044-installation-et-mises-a-jour.md) | Installation, service et mises à jour | Accepté, complète 0016 |
| [0045](0045-nom-definitif.md) | Nom définitif : VirtualFleet | Accepté |
| [0046](0046-catalogue-de-la-communaute.md) | Catalogue de la communauté et logos | Accepté, complète 0040 |
| [0047](0047-plusieurs-fournisseurs-dns.md) | Plusieurs fournisseurs DNS | Accepté, complète 0033 |
| [0048](0048-langue-par-defaut.md) | Langue par défaut de l'interface | Accepté |
| [0049](0049-reseau-commun.md) | Un réseau commun pour les nouveaux conteneurs | Accepté, complète 0021 |
| [0050](0050-secrets-en-fichier.md) | Secrets remis dans un fichier | Proposé, complète 0042 |
| [0051](0051-routines.md) | Routines | Accepté, complète 0018 et 0032 |
| [0052](0052-connexions-postgresql.md) | Connexions des bases PostgreSQL | Proposé, complète 0014 et 0040 |
| [0053](0053-points-d-entree-udp.md) | Points d'entrée UDP | Accepté, complète 0016 et 0056 |
| [0054](0054-onze-fournisseurs-dns-de-plus.md) | Onze fournisseurs DNS de plus | Accepté, complète 0047 |
| [0055](0055-sdk-de-l-api.md) | SDK de l'API | Accepté, complète 0004 |
| [0056](0056-proteger-un-point-d-entree.md) | Protéger un point d'entrée : mot de passe et adresses IP | Accepté, complète 0016 et 0043 |
| [0057](0057-cle-des-paquets.md) | Clé qui signe les paquets | Accepté, complète 0044 |
| [0058](0058-savoir-qu-une-mise-a-jour-existe.md) | Savoir qu'une mise à jour existe | Proposé, complète 0044, remplacé en partie par 0064 |
| [0059](0059-pont-du-noeud.md) | Pont du nœud créé par VirtualFleet | Accepté, à confirmer par Lilyan, modifie 0021 |
| [0060](0060-statistiques-et-rapports.md) | Statistiques avec accord et rapports de problème | Accepté |
| [0061](0061-sauvegardes-vers-s3.md) | Sauvegardes vers un stockage S3 | Accepté, confirmé par Lilyan, complète 0035 |
| [0062](0062-bases-des-apercus.md) | Bases de données des aperçus | Accepté, complète 0043 |
| [0063](0063-declencheurs-des-apercus.md) | Déclencheurs des aperçus | Accepté, complète 0043 |
| [0064](0064-installer-une-mise-a-jour.md) | Installer une mise à jour depuis l'interface | Accepté, remplace en partie 0058 |
| [0065](0065-export-des-bases-avant-une-sauvegarde.md) | Exporter les bases de données avant une sauvegarde | Accepté, complète 0035 |
| [0066](0066-recuperer-un-seul-fichier.md) | Récupérer un seul fichier d'une sauvegarde | Accepté, complète 0035 |
| [0067](0067-essayer-une-restauration.md) | Essayer une restauration de temps en temps | Accepté, complète 0035 |
| [0068](0068-poste-de-controle-de-la-securite.md) | Poste de contrôle de la sécurité | Accepté |
| [0069](0069-agents-ia.md) | Donner un accès aux agents IA | Accepté, détail à confirmer par Lilyan, complète 0018 et 0019 |
| [0070](0070-pare-feu-du-noeud.md) | Pare-feu du nœud, par pilotes | Accepté, à confirmer par Lilyan, complète 0034 et 0068 |
| [0071](0071-accord-d-une-personne.md) | L'accord d'une personne avant une action d'un agent | Accepté, complète 0069 |
| [0072](0072-utilisateurs-des-bases.md) | Utilisateurs et rôles des bases de données | Accepté, détails à confirmer par Lilyan, complète 0040, 0042 et 0065 |
| [0073](0073-visites-des-points-d-entree.md) | Compter les visites au point d'entrée | Accepté, durées et limites à confirmer par Lilyan, complète 0016, remplace en partie 0056 |
| [0075](0075-maintenance-et-limite-de-requetes.md) | Page de maintenance et limite de requêtes par visiteur | Accepté, limites et ordre à confirmer par Lilyan, complète 0016 et 0073 |
