const list = (names: readonly string[]) => names.join(", ");

/** Instances that run inside another one. */
export const insideFr = {
  inside: {
    title: "À l'intérieur",
    empty: "Rien ne tourne dedans pour l'instant.",
    place: "Emplacement",
    onNode: (node: string) => `Sur le nœud ${node}`,
    in: (parent: string) => `Dans ${parent}`,
    /** In a sentence. */
    within: (parent: string) => `dans ${parent}`,
    nameHint: (parent: string) =>
      `Lettres minuscules, chiffres et tirets. Le nom complet commence par ${parent}/.`,
    create: { vm: "Créer une VM dedans", ctr: "Créer un conteneur dedans" },
    engine: { docker: "Docker", libvirt: "libvirt (KVM)" },
    state: { ready: "Répond", off: "Arrêté avec l'instance", failed: "Ne répond pas" },
    setupTitle: "Cette VM n'est peut-être pas prête",
    setupHint:
      "Une nouvelle VM se prépare seule, en quelques minutes, parfois dix, et peut redémarrer une fois. Une VM plus ancienne attend ce script, à lancer une fois dedans. Il installe ce qui manque et ouvre un accès que seul le nœud peut joindre.",
    setupCommand: "Depuis le nœud, avec un compte de la VM qui peut utiliser sudo",
    download: "Télécharger le script",
    dockerStarts: "Docker met quelques secondes à répondre après le démarrage du conteneur.",
    /** The instance that has it does not run. */
    parentOff: (parent: string) => `${parent} est arrêtée : démarrez-la d'abord.`,
    parentOffTitle: (parent: string) => `${parent}, où tourne cette instance, est arrêtée`,
    parentSilent: (parent: string) => `Le moteur de ${parent} ne répond pas`,
    parentSilentHint: "L'état de cette instance n'est donc pas connu.",
    open: (parent: string) => `Ouvrir ${parent}`,
    openedFrom: (parent: string) => `Depuis ${parent}`,
    readOnly: (parent: string) => `Créée dans ${parent} en dehors de VirtualFleet, en lecture seule`,
    stops: (names: readonly string[]) =>
      names.length > 1 ? `S'arrêtent aussi : ${list(names)}.` : `S'arrête aussi : ${list(names)}.`,
    restarts: (names: readonly string[]) =>
      names.length > 1
        ? `S'arrêtent aussi, le temps du redémarrage : ${list(names)}.`
        : `S'arrête aussi, le temps du redémarrage : ${list(names)}.`,
    deletes: (names: readonly string[]) =>
      names.length > 1
        ? `Seront supprimées aussi, avec leurs données : ${list(names)}.`
        : `Sera supprimée aussi, avec ses données : ${list(names)}.`,
    forgets: (parent: string) =>
      `Le moteur de ${parent} ne répond pas. VirtualFleet va seulement oublier cette instance : rien n'est supprimé dans ${parent}.`,
    unknown: "Un moteur à l'intérieur ne répond pas : d'autres instances peuvent être touchées.",
    confirmStop: (names: readonly string[]) =>
      names.length > 1 ? `Arrêter ${names.length} instances ?` : `Arrêter ${list(names)} ?`,
    confirmRestart: (names: readonly string[]) =>
      names.length > 1 ? `Redémarrer ${names.length} instances ?` : `Redémarrer ${list(names)} ?`,
    memoryOf: (parent: string) => `Mémoire de ${parent}`,
    tooMuchMemory: (parent: string, free: string) => `Il ne reste que ${free} de mémoire dans ${parent}`,
    counted: (parent: string) => `Ce qu'elle utilise est pris sur ${parent}, et compté avec.`,
    privilegedConsole:
      "Ce conteneur a tous les droits sur le nœud : seul un administrateur peut y ouvrir une console.",
  },
};
