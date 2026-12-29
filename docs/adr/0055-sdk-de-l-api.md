# ADR-0055 — SDK de l'API

- **Statut** : Accepté
- **Date** : 2026-12-27
- **Décideur** : Lilyan pour la licence, les noms et les langages publiés ; Claude par délégation pour le reste

## Contexte

Lilyan veut un même SDK en plusieurs langages, « JavaScript, Python, Rust, Java, PHP, etc. », pour utiliser l'API avec un jeton (ticket 187). Le contrat, `api/openapi.yaml`, change souvent : ce qui en dépend doit être généré.

## Décision

- **Cinq SDK dans `sdk/`** : JavaScript (avec les types TypeScript), Python, Rust, Java et PHP. Go n'en a pas : personne ne l'a demandé.
- **Un petit générateur dans ce dépôt**, `internal/sdkgen`, écrit les méthodes et les types. `make generate` le lance, la CI vérifie que son résultat est à jour. Il refuse ce qu'il ne connaît pas dans le contrat au lieu de l'oublier.
- **Un noyau écrit à la main** par langage, de 140 à 440 lignes : requêtes, erreurs, flux, attente d'une opération.
- **Une méthode de plus par essai à blanc** : `startInstance` rend une opération, `planStartInstance` un plan. De même, `getLogs` rend des lignes et `followLogs` un flux.
- **Peu ou pas de dépendances** : aucune en JavaScript, en Python et en PHP ; Jackson en Java ; `reqwest`, `rustls` et `serde` en Rust.
- **Les valeurs énumérées restent des textes** à l'exécution : un serveur plus récent peut en ajouter une sans casser un programme.
- **Licence MIT** pour le dossier `sdk/` seulement, choisie par Lilyan le 2026-12-27. L'AGPL du reste du dépôt pourrait s'étendre aux programmes qui utilisent un SDK. Le générateur reste sous AGPL.
- **Publiés avec la 1.2** : JavaScript (`@virtualfleet/sdk` sur npm), Python et Rust (`virtualfleet-sdk` sur PyPI et crates.io), choix de Lilyan du 2026-12-29. Java et PHP attendent. `virtualfleet` est pris sur PyPI par un autre projet ; dans un programme, le module Python et la bibliothèque Rust s'appellent quand même `virtualfleet`.
- **Même numéro que VirtualFleet**, posé par `packaging/sdk` depuis l'étiquette. Dans le dépôt, les paquets restent en 0.0.0. Corriger un SDK seul demande donc une version de VirtualFleet.
- **Aucun mot de passe gardé** : `.github/workflows/sdk.yaml` publie avec la confiance que chaque registre donne à ce fichier et à l'environnement `sdk`, après une approbation.
- **Laissés de côté** : les consoles (WebSocket), la session d'un navigateur, le socket du nœud, l'export du journal complet d'une instance en fichier.

### Le certificat du nœud et Rust

Le certificat que VirtualFleet signe lui-même était aussi sa propre autorité avant la 1.1, et un nœud garde le sien. `rustls` le refuse pour un serveur, contrairement aux autres bibliothèques. Le SDK Rust accepte donc le certificat donné par l'appelant s'il est exactement celui du serveur et porte son nom ; il ne regarde alors pas sa date de fin.

## Conséquences

- Un changement de l'API arrive dans les cinq SDK avec `make generate`. Un nouveau langage demande un fichier dans `internal/sdkgen` et un noyau.
- `make sdk-check` demande les outils des cinq langages. La CI le lance quand l'API ou un SDK change, sous Debian 13, avec les plus vieux Node et Rust acceptés. Il installe aussi chaque paquet dans un projet vide.
- npm et crates.io refusent la confiance pour un paquet qui n'existe pas : la toute première version se publie à la main. Packagist demandera un dépôt à part pour le PHP.

## Alternatives écartées

- **OpenAPI Generator** (7.29.0, essayé) : environ 670 000 lignes pour les cinq langages, et un mauvais type de retour pour les 44 opérations qui ont plusieurs réponses. En TypeScript, en Rust et en Java, `startInstance` y rend un plan au lieu de l'opération.
- **Un générateur différent par langage** : cinq outils à suivre, et cinq façons d'écrire la même chose.
- **Un SDK écrit à la main** : 181 opérations dans cinq langages ne resteraient pas à jour.
