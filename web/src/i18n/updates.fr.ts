/** The version of VirtualFleet and its updates: the French catalog. */
export const updatesFr = {
  updates: {
    title: "Mise à jour",
    waiting: "mise à jour disponible",
    menu: "Réglages, mise à jour disponible",
    installed: "Version installée",
    byHand: (version: string) => `${version}, installée à la main`,
    latest: "Dernière version publiée",
    unknown: "Pas encore connue",
    checked: "Dernière vérification",
    never: "Jamais",
    check: "Vérifier maintenant",
    checkFailed: "La vérification n'a pas pu se faire",
    available: (version: string) => `La version ${version} est disponible`,
    news: "Voir les nouveautés",
    howTo: "Sur le serveur :",
    during:
      "Vos instances continuent de tourner. Les visiteurs de vos points d'entrée attendent quelques secondes.",
    orByHand: "Ou, sur le serveur :",
    install: "Mettre à jour",
    needsAccount: "Connectez-vous avec un compte : le jeton d'administration ne suffit pas.",
    dialog: (version: string) => `Installer la version ${version} ?`,
    fromTo: (from: string, to: string) => `VirtualFleet passe de la version ${from} à la version ${to}.`,
    steps: [
      "Vos instances continuent de tourner.",
      "VirtualFleet redémarre : cette page se coupe un moment, puis se reconnecte toute seule. Les visiteurs de vos points d'entrée attendent quelques secondes.",
      "Si la nouvelle version ne répond pas au bout de 5 minutes, l'ancienne revient toute seule, avec les réglages d'avant la mise à jour.",
    ],
    identity: "Votre mot de passe est redemandé, car cette action touche tout le serveur.",
    code: "Code à usage unique, ou code de secours",
    codeRefused: "Ce code est faux, ou a déjà servi.",
    submit: (version: string) => `Installer la version ${version}`,
    failedToStart: "La mise à jour n'a pas commencé",
    notNow: "La mise à jour ne peut pas commencer maintenant",
    busy: {
      update: "Une mise à jour de VirtualFleet est en cours. Réessayez dans quelques minutes.",
      operation: "Une opération est en cours. Attendez qu'elle se termine.",
      deployment: "Un déploiement est en cours. Attendez qu'il se termine.",
      backup: "Une sauvegarde est en cours. Attendez qu'elle se termine.",
      routine: "Une routine est en cours. Attendez qu'elle se termine.",
      script: "Une VM exécute ses premiers scripts. Attendez qu'elle ait fini.",
      adoption: "Une adoption est en cours. Attendez qu'elle se termine.",
      bridge: "Un changement du réseau du nœud attend votre réponse.",
      firewall: "Un changement du pare-feu attend votre réponse.",
    } as Record<string, string>,
    going: {
      downloading: (to: string) => `Téléchargement de la version ${to}`,
      installing: (to: string) => `Installation de la version ${to}`,
      returning: (_: string, from: string) => `Retour à la version ${from}`,
    },
    goingHint: {
      downloading:
        "VirtualFleet fonctionne encore. Rien ne peut être modifié jusqu'à la fin de la mise à jour.",
      installing:
        "Le serveur redémarre : cette page se reconnecte toute seule. Si la nouvelle version ne répond pas au bout de 5 minutes, l'ancienne revient.",
      returning:
        "La nouvelle version n'a pas fonctionné. L'ancienne se réinstalle, avec les réglages d'avant la mise à jour.",
    },
    away: "Le serveur ne répond pas pour le moment, c'est normal pendant une mise à jour.",
    tooLong:
      "Le serveur ne répond plus depuis un quart d'heure. Vos instances continuent de tourner. Pour savoir ce qui se passe, sur le serveur :",
    ended: {
      done: (to: string) => `La version ${to} est installée`,
      failed: (to: string) => `La version ${to} n'a pas été installée`,
      returned: (_: string, from: string) => `Retour à la version ${from}`,
      broken: () => "La mise à jour s'est arrêtée avant la fin",
    },
    endedHint: {
      done: () => "VirtualFleet répond à nouveau, et vos instances n'ont pas été touchées.",
      failed: (from: string) => `Rien n'a changé : la version ${from} continue de fonctionner.`,
      returned: () =>
        "L'ancienne version fonctionne, avec les réglages d'avant la mise à jour. Vos instances n'ont pas été touchées.",
      broken: () =>
        "Vos instances n'ont pas été touchées, mais VirtualFleet a besoin de vous. Sur le serveur :",
    },
    causes: {
      download:
        "La nouvelle version n'a pas pu être téléchargée, ou ne porte pas la bonne signature. Le serveur doit pouvoir joindre apt.virtualfleet.fr.",
      prepare: "Le serveur n'était pas prêt pour l'installation.",
      install: "L'installation du paquet a échoué.",
      silent: "La nouvelle version n'a pas répondu à temps.",
      interrupted: "Le serveur s'est arrêté pendant la mise à jour.",
      replaced: "Une autre version a été installée au même moment.",
    },
    detail: "Ce que dit le serveur :",
    journal: "Journal de la mise à jour :",
    newPage: (version: string) => `VirtualFleet est passé à la version ${version}`,
    newPageHint: "Rechargez la page pour utiliser la nouvelle interface.",
    reload: "Recharger la page",
    current: "VirtualFleet est à jour",
    manual: "Cette version ne peut pas être comparée",
    manualHint:
      "La commande ci-dessous installe la dernière version publiée, puis laisse apt suivre les suivantes.",
    manualRisk:
      "Cette version a été installée à la main : elle est peut-être plus récente que la dernière publiée. Revenir à une version plus ancienne peut empêcher la base de données de s'ouvrir. Dans le doute, attendez la version suivante, et sauvegardez /var/lib/virtualfleet avant d'installer.",
    offline: "Impossible de chercher une mise à jour",
    offlineHint:
      "Le serveur n'a pas pu lire la liste des versions. Il lui faut un accès à apt.virtualfleet.fr.",
    automatic: "Chercher une mise à jour chaque jour",
    automaticHint:
      "Le serveur lit la liste publique des versions sur apt.virtualfleet.fr, hébergé par GitHub. Il n'envoie rien sur votre installation. Rien ne s'installe tout seul.",
    saved: "Le réglage est enregistré",
    about: "À propos",
    license: "Licence",
    licenseName: "GNU AGPL v3, logiciel libre",
    links: "Liens",
    site: "Site web",
    docs: "Documentation",
    notes: "Notes de version",
    source: "Code source",
  },
};
