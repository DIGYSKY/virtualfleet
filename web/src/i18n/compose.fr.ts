import type { Schemas } from "@/api/client";

type Note = Schemas["Outline"]["notes"][number]["code"];

/** The files of Docker Compose of the repositories, and what a project lets them do. */
export const composeFr = {
  compose: {
    kind: "Déployer avec",
    kinds: { dockerfile: "Dockerfile", compose: "Docker Compose", script: "Script dans une VM" },
    reading: "VirtualFleet lit le contenu du dépôt…",
    unread: "Le contenu du dépôt n'a pas pu être lu",
    unreadHint: "Vous pouvez quand même remplir ces champs à la main.",
    nothing: "Ni Dockerfile, ni fichier Compose, ni deploy-vm.sh sur cette branche",
    nothingHint: "Choisissez une autre branche, ou ajoutez l'un des trois au dépôt.",
    file: "Fichier Compose",
    fileHint: "Son chemin depuis la racine du dépôt, par exemple compose.yaml.",
    noFile: "Donnez le chemin d'un fichier du dépôt, par exemple compose.yaml",
    problem: "VirtualFleet ne peut pas déployer ce fichier tel quel",
    services: "Services",
    built: "construit depuis le dépôt",
    ports: (ports: readonly number[]) =>
      ports.length > 1 ? `ports ${ports.join(", ")}` : `port ${ports[0]}`,
    published: "Service à publier",
    publishedHint: "Le port et le domaine sont les siens. Les autres restent joignables entre eux.",
    automatic: (name?: string) => (name ? `Automatique : ${name}` : "Automatique"),
    variables: "Variables du fichier",
    variablesHint: "Une variable secrète est chiffrée et ne se relit plus dans VirtualFleet.",
    noValue: "Donnez une valeur, ou choisissez « Laissée vide ».",
    byDefault: (value: string) => (value ? `Vide, la valeur du dépôt : ${value}` : "Vide par défaut."),
    mode: (name: string) => `Affichage de ${name}`,
    modes: { plain: "Visible", secret: "Secrète", shared: "Secret partagé", empty: "Laissée vide" },
    others: "Autres variables",
    otherSecrets: "Autres variables secrètes",
    variable: (n: number) => `Variable ${n}`,
    secret: (n: number) => `Variable secrète ${n}`,
    addVariable: "Ajouter une variable",
    addSecret: "Ajouter une variable secrète",
    notes: "Ce que VirtualFleet fait à sa façon",
    note: {
      ignored: (what) => `${what} n'est pas pris en compte`,
      read_only: (what) => `${what} vient du dépôt : le conteneur peut seulement le lire`,
      volume: (what) =>
        `${what} n'existe pas dans le dépôt : un volume le remplace, gardé d'une version à l'autre`,
      one_network: (what) => `Les réseaux ${what} deviennent un seul réseau, réservé à l'application`,
      unpublished: (what) => `Le port ${what} n'est pas ouvert sur le nœud`,
      skipped: () => "Pas déployé, à cause de son profil",
      volume_named: (what) => `Le volume ${what} prend un nom propre à l'application`,
    } as Record<Note, (what: string) => string>,
    settings: "Réglages des conteneurs",
    settingsHint:
      "Ils viennent du fichier. Ils se changent ensuite sur la page de chaque conteneur, et VirtualFleet garde vos changements d'une version à l'autre.",
    names: "Lettres minuscules, chiffres et tirets. Chaque conteneur ajoute le nom de son service.",
    afterwards:
      "VirtualFleet clone le dépôt, construit les images qui le demandent et met les services en ligne dans l'ordre.",

    rights: "Droits demandés",
    rightsHint: (project: string) =>
      `Ce fichier a besoin de plus que ses conteneurs. Un droit accordé vaut pour toutes les applications de ${project}.`,
    grant: (project: string) => `Accorder à ${project}`,
    notGranted: "Sans ce droit, l'application ne peut pas être déployée.",
    asks: (service: string, what: string) => `${service} : ${what}`,
    right: {
      privileged: "Tous les droits sur le nœud",
      host_paths: "Dossiers du nœud",
      docker_socket: "Docker du nœud",
      host_network: "Réseau du nœud",
      devices: "Périphériques du nœud",
      capabilities: "Capacités Linux",
      node_ports: "Ports du nœud",
    },
    rightHint: {
      privileged: "Un conteneur privilégié peut tout faire sur le nœud, comme son administrateur.",
      host_paths: "Lire et modifier les dossiers du nœud que le fichier nomme.",
      docker_socket: "Commander tous les conteneurs du nœud. Équivaut à tous les droits.",
      host_network: "Voir et utiliser les cartes réseau du nœud, sans isolation.",
      devices: "Utiliser les appareils du nœud que le fichier nomme.",
      capabilities: "Recevoir les capacités que le fichier nomme, comme NET_ADMIN.",
      node_ports:
        "Ouvrir les ports du fichier sur l'adresse du nœud. Sans lui, l'application marche quand même.",
    },
    projectRights: "Droits des fichiers Compose",
    projectRightsHint:
      "Ce que les fichiers Compose de ce projet peuvent demander au nœud. Un changement compte à partir de leur prochaine version.",
    granted: "Droits accordés",
    missing: (n: number) => `La version ${n} demande des droits que le projet n'a pas`,
    grantAndDeploy: "Accorder et déployer",
    grantTitle: (project: string) => `Accorder ces droits au projet ${project} ?`,
    grantBody: (project: string) =>
      `Ils valent pour toutes les applications de ${project}. L'application est ensuite déployée de nouveau.`,
    grantFailed: "Les droits n'ont pas été accordés",
    adminOnly: "Un administrateur peut accorder ces droits au projet.",

    service: "Service",
    container: "Conteneur",
    state: "État",
    health: { starting: "Démarre", healthy: "En bonne santé", unhealthy: "Ne répond pas bien" },
    main: "Publié",
    noContainer: "Aucun pour l'instant",
    removeBody:
      "Ses conteneurs, leur réseau, ses versions, leurs images, leurs journaux et le cache de leurs constructions sont supprimés. Le dépôt n'est pas touché.",
    apart:
      "Il attend des variables ou des droits. Ajoutez ce dépôt seul, avec le bouton « Ajouter un dépôt ».",
  },
};
