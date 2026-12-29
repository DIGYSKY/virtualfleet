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
