# ADR-0036 — Instantanés des VM

- **Statut** : Accepté ; le besoin est de Lilyan, les détails sont à confirmer
- **Date** : 2026-12-24
- **Décideur** : Lilyan, et Claude par délégation

## Contexte

Avant une mise à jour risquée, on veut pouvoir revenir en arrière en quelques secondes (EF-11, ticket 11). Une sauvegarde (ADR-0035) protège de la perte du nœud, mais copie tout.

## Décision

**Un instantané fige les disques d'une VM, sans copie.** libvirt met chaque disque de côté et écrit la suite dans un nouveau fichier (instantané « externe »). La VM reste allumée. Si son agent invité répond, il fige les systèmes de fichiers à cet instant.

**La mémoire n'est pas gardée.** Après un retour, la VM redémarre comme après une coupure. Garder la mémoire la bloque pendant l'écriture, et demande autant de place.

**Les instantanés « internes » sont écartés** : libvirt les refuse pour une VM en UEFI, qui est le choix par défaut d'Amiral, et pour un disque `raw`.

**Amiral ne touche qu'à ses instantanés**, nommés `amiral-<identifiant>`. Son état garde leur nom et les réglages de la VM à ce moment. Revenir à un instantané rend aussi ces réglages ; la description, les étiquettes et la protection restent.

**Revenir à un instantané garde d'abord l'état présent**, dans un autre instantané, supprimé après 7 jours. On ne s'en passe qu'en le demandant (`safety=no`).

**Supprimer un instantané fusionne ses fichiers** avec ceux d'après. Aucune donnée de la VM ne change. La place revient à ce moment.

**Amiral corrige ce que libvirt retient des fichiers, avant chaque retour et chaque suppression.** En revenant à un instantané, libvirt supprime les fichiers que l'instantané courant décrit, même si un autre en dépend encore. Il pose aussi un nouveau fichier sur les disques en lecture seule, que l'instantané ne garde pas. Sans cette correction, un retour pouvait rendre un autre instantané inutilisable, ou empêcher de supprimer celui-ci. Enfin, la définition de la VM ne nomme plus les fichiers placés derrière ses disques : libvirt pouvait en laisser une liste incomplète, et AppArmor refusait alors le démarrage.

**Un fichier que libvirt ne connaît pas encore est attendu.** Un instantané crée des fichiers sans que le pool les voie, et libvirt refuse de relire un pool tant qu'il y crée ou copie un disque, même pour une autre VM. Quand Amiral a besoin d'un tel fichier, il attend la fin de cette copie, dix minutes au plus, puis dit pourquoi il renonce. Sans cette attente, un retour pouvait échouer, une sauvegarde laisser un disque de côté, et la suppression d'une VM oublier un fichier.

**Supprimer un instantané est refusé quand AppArmor interdirait la fusion.** Avant sa version 12.1, libvirt interdit à une VM d'écrire dans les fichiers qui étaient derrière ses disques à son démarrage ([libvirt#806](https://gitlab.com/libvirt/libvirt/-/issues/806)). Debian 13 fournit la 11.3 : on n'y supprime en général que les instantanés pris depuis le dernier démarrage de la VM. Essayer quand même n'est pas anodin : libvirt refuse ensuite de revenir à l'instantané précédent. Amiral lit donc d'abord les règles d'AppArmor, dans `/etc/apparmor.d/libvirt`. L'instantané reste utilisable, et ceux de sécurité s'en vont quand c'est possible. La solution est d'installer libvirt depuis `trixie-backports` (essayé avec la 12.9 : ces suppressions y réussissent, et la VM redémarre ensuite) ; retirer la protection d'AppArmor est écarté.

**Refusés, avec une explication :**

- un conteneur : ses volumes n'ont pas d'instantanés, une sauvegarde rend ce service ;
- une VM dont un disque est celui d'une application, et passe d'une VM à la suivante ;
- une VM dont un disque n'est pas un fichier ;
- libvirt avant la version 10, qui ne sait ni revenir à ces instantanés ni les supprimer.

**Tant qu'une VM a des instantanés**, on ne peut ni la restaurer sur place depuis une sauvegarde, ni lui retirer un disque, ni annuler son adoption. Une copie ou une sauvegarde reste possible, et ne contient que l'état présent.

## Conséquences

- Un instantané ne protège pas d'un disque perdu : il est sur le même. L'interface le rappelle.
- La place prise augmente avec ce que la VM écrit depuis. 20 instantanés au plus par VM.
- Les variables UEFI et le TPM ne reviennent pas en arrière.
