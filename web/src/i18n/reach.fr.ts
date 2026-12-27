const ports = (list: string[]) =>
  list.length > 1 ? `les ports ${list.join(" et ")}` : `le port ${list.join("")}`;

/** Whether the Internet gets to an entrypoint. */
export const reachFr = {
  reach: {
    confirmed: "Joignable depuis Internet",
    visited: (at: string) => `Joignable depuis Internet, dernière visite ${at}`,
    unconfirmed: "Accès depuis Internet non confirmé",
    forward: (to: string, list: string[]) =>
      `Le nœud a une adresse privée, ${to}. L'appareil qui le relie à Internet, souvent une box, doit y envoyer ${ports(list)}.`,
    direct: (list: string[]) =>
      `Personne n'est encore venu d'Internet. Si le site n'y répond pas, ouvrez ${ports(list)} dans le pare-feu qui protège le nœud.`,
    found: {
      refused: (at: string) => `Essai depuis le nœud : ${at} refuse la connexion.`,
      silent: (at: string) => `Essai depuis le nœud : ${at} ne répond pas.`,
      other: (at: string) => `Essai depuis le nœud : à ${at}, c'est un autre programme qui répond.`,
    },
    doubt:
      "Certaines box bloquent cet essai alors que tout est bien réglé : vérifiez depuis un autre réseau, comme celui d'un téléphone.",
    elsewhere: "Le domaine mène à une autre machine",
    elsewhereWhy: (host: string, to: string) =>
      `${host} mène à ${to}, qui n'est pas l'adresse publique de ce nœud. C'est normal si un relais se trouve devant lui.`,
    nowhere: "Le domaine ne mène encore nulle part",
    nowhereWhy: (host: string) => `${host} n'a aucune adresse dans le DNS.`,
  },
};
