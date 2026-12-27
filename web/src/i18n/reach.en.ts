import type { reachFr } from "./reach.fr";

const ports = (list: string[]) => (list.length > 1 ? `ports ${list.join(" and ")}` : `port ${list.join("")}`);

export const reachEn: typeof reachFr = {
  reach: {
    confirmed: "Reachable from the Internet",
    visited: (at) => `Reachable from the Internet, last visit ${at}`,
    unconfirmed: "Access from the Internet not confirmed",
    forward: (to, list) =>
      `The node has a private address, ${to}. The device that links it to the Internet, often a router, must send ${ports(list)} there.`,
    direct: (list) =>
      `Nobody has come from the Internet yet. If the site does not answer there, open ${ports(list)} in the firewall that protects the node.`,
    found: {
      refused: (at) => `Tried from the node: ${at} refuses the connection.`,
      silent: (at) => `Tried from the node: ${at} does not answer.`,
      other: (at) => `Tried from the node: at ${at}, another program answers.`,
    },
    doubt:
      "Some routers block this try even when everything is well set: check from another network, such as the one of a phone.",
    elsewhere: "The domain leads to another machine",
    elsewhereWhy: (host, to) =>
      `${host} leads to ${to}, which is not the public address of this node. This is normal when a relay stands in front of it.`,
    nowhere: "The domain leads nowhere yet",
    nowhereWhy: (host) => `${host} has no address in the DNS.`,
  },
};
