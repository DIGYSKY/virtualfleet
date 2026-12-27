# ADR-0029 — Journal série des VM

- **Statut** : Accepté
- **Date** : 2026-12-23
- **Décideur** : Claude, par délégation

## Contexte

Les journaux d'un conteneur se lisent dans Amiral, pas ceux d'une VM (EF-13). La console série montre le démarrage et les pannes du noyau, mais seulement à celui qui la regarde à ce moment-là.

## Décision

- **libvirt écrit le journal**, avec `<log>` sur le port série : `virtlogd` l'écrit même quand Amiral est arrêté, sans occuper la console. Fichier : `/var/log/libvirt/qemu/amiral-<id>.serial`, coupé par `virtlogd` (par défaut 2 Mio, et les trois précédents).
- **L'enregistrement commence au démarrage lancé par Amiral**. Une VM déjà créée ou adoptée l'obtient ainsi sans être recréée. Si libvirt refuse de démarrer avec ce réglage, la VM démarre sans.
- **Un fichier choisi par quelqu'un d'autre** est lu et n'est pas remplacé.
- **Lecture directe du fichier** par l'agent, sur le nœud. La suite se reprend à une position dans le fichier : les lignes n'ont pas d'heure, ni libvirt ni la VM ne la donnent.
- Le journal disparaît avec la VM.

## Conséquences

- `amiral serve` doit tourner en root pour lire ce dossier. Sinon, la lecture est refusée avec la raison.
- Comme les journaux d'un conteneur, il est lisible par le rôle `viewer`. Ce qui est tapé dans la console s'y trouve, sauf les mots de passe, que le terminal n'affiche pas.
- Pas de journal pour une VM sans console série, ni pour une VM dans une autre VM.

## Alternatives écartées

- Garder la console série ouverte dans Amiral : elle n'a de place que pour une personne, et rien ne serait gardé quand Amiral est arrêté.
- Lire les journaux dans la VM par l'agent invité : il faut un système démarré, justement ce qui manque lors d'une panne.
