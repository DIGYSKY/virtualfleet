# ADR-0067 — Essayer une restauration de temps en temps

- **Statut** : Accepté ; la case par plan, le rythme d'une fois par mois et la règle des alertes sont choisis par Lilyan le 2026-12-29
- **Date** : 2026-12-29
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Relire une sauvegarde en entier dit que ses fichiers sont intacts, pas que l'instance redémarre avec (ticket 353). On ne l'apprend sinon que le jour où l'on en a besoin.

## Décision

**Une case dans chaque plan, éteinte par défaut.** Le serveur restaure alors une sauvegarde de chaque instance dans une copie, regarde si elle marche, puis la supprime.

**Environ une fois par mois et par instance, une à la fois**, dans les six heures qui suivent la sauvegarde, et jamais pendant qu'une autre sauvegarde se fait. Une instance dont l'essai a échoué, ou n'a pas pu se faire, repasse après sa sauvegarde suivante.

**La copie est seule.** Elle n'a aucun réseau, aucun port, aucun dossier ni appareil du nœud, et aucune capacité que Docker ne donne pas à tous les conteneurs. Ses volumes et ses disques sont neufs et portent son nom. L'agent refuse un essai dont un volume porterait un autre nom, puisque tout est supprimé à la fin.

**La copie n'est pas une instance.** Elle n'apparaît nulle part et personne ne peut agir dessus. L'état garde une ligne par essai, avec l'identifiant de la copie : si le serveur s'arrête, elle est supprimée au démarrage suivant. Son marqueur porte un groupe que personne ne peut créer.

**La place et la mémoire sont vérifiées avant.** Il doit rester 1 Gio de disque et 512 Mio de mémoire en plus de ce que prend la copie.

**Trois résultats :**

- *réussi* : la copie tourne encore après 30 secondes, ou son programme s'est terminé sans erreur. Un contrôle de santé qui échoue est seulement noté : une application sans sa base paraît en panne sans l'être.
- *échoué* : la restauration échoue, ou la copie s'arrête avec une erreur. Une alerte s'ouvre, et reste jusqu'à un essai réussi.
- *pas fait* : pas assez de place, destination muette, serveur arrêté. La raison est affichée à côté de la sauvegarde, sans alerte, car cela ne dit rien de la sauvegarde.

**Un conteneur privilégié, ou qui a accès à Docker, n'est pas essayé** : sans ces droits, il s'arrêterait toujours, et les lui laisser donnerait à la copie accès aux autres instances.

## Conséquences

- Un programme qui s'arrête dès qu'il ne joint pas sa base, ou sans un dossier du nœud, donne une fausse alerte. Le texte le dit, et la case se décoche.
- Une VM sans agent invité est seulement vue allumée : rien ne dit si son système a démarré, et le résultat le précise.
- Une sauvegarde sur un stockage S3 est téléchargée en entier à chaque essai, ce qui peut être facturé.
- L'alerte ne reprend pas ce que le programme a écrit, qui peut contenir un secret. Ces lignes sont à côté de la sauvegarde.

## Alternatives écartées

- **Une vraie instance, marquée comme un essai** : les plans, les alertes, les routines, les mises à jour et l'interface auraient tous dû apprendre à l'ignorer.
- **Un réseau fermé au lieu d'aucun** : Docker y laisse un accès au nœud, et rien n'y répondrait de toute façon.
- **Un essai après chaque sauvegarde** : trop de lecture et d'écriture pour ce que cela apprend de plus.
