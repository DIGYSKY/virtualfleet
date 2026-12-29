import type { Instance, InstanceDetail, InstanceType, OperationAction } from "@/api/client";

export type Action = Extract<
  OperationAction,
  "start" | "stop" | "restart" | "change" | "clone" | "delete" | "adopt"
>;

type Named = { name: string; type: InstanceType };

export const instanceKey = (i: Named) => `${i.type}/${i.name}`;

/** An external VM and an external container may share a name: the type tells them apart. */
export const instanceHref = (i: Named & Pick<Instance, "ownership">) =>
  `/instances/${encodeURIComponent(i.name)}${i.ownership === "managed" ? "" : `?type=${i.type}`}`;

/** What an instance shows besides its summary: pages that can be shared. */
export const views = ["console", "logs", "measures", "backups", "configuration"] as const;
export type View = (typeof views)[number];

export const viewHref = (i: Parameters<typeof instanceHref>[0], view: View) => {
  const href = instanceHref(i);
  return `${href}${href.includes("?") ? "&" : "?"}view=${view}`;
};

/** What may be asked of an instance now. The server has the last word. */
export function actionsFor(i: Instance): Action[] {
  // VirtualFleet only adopts what runs on the node.
  if (i.ownership !== "managed") return i.parent ? [] : ["adopt"];
  // A replica follows its original.
  const more: Action[] = i.origin ? [] : ["change", "clone"];
  switch (i.state) {
    case "running":
    case "paused":
    case "restarting":
      return ["stop", "restart", ...more, "delete"];
    case "stopped":
    case "failed":
      return ["start", ...more, "delete"];
    case "absent":
      return ["delete"];
    default:
      // VirtualFleet can still forget it.
      return isLost(i) ? ["delete"] : [];
  }
}

/** It runs in an instance whose engine does not answer: nothing can be asked of it. */
export const isLost = (i: Instance) => !!i.parent && i.ownership === "managed" && i.state === "unknown";

/** Visitors can be sent to it: on the node, or in a VM. A container keeps the network of its own to itself. */
export const isReachable = (i: Instance, items?: readonly Instance[]) =>
  !i.parent || byName(items, i.parent)?.type === "vm";

/** The name of an instance, without the one it runs in. */
export const shortName = (i: Pick<Instance, "name" | "parent">) =>
  i.parent ? i.name.slice(i.parent.length + 1) : i.name;

/** What runs inside an instance. Only a managed one has children. */
export const childrenOf = (i: Instance, items: readonly Instance[] | undefined) =>
  i.ownership === "managed" ? (items ?? []).filter((c) => c.parent === i.name) : [];

/** The managed instance that has this name. */
export const byName = (items: readonly Instance[] | undefined, name: string | undefined) =>
  items?.find((i) => i.name === name && i.ownership === "managed");

/**
 * Instances by group in alphabetical order, « default » first, then those VirtualFleet
 * does not manage. What nobody manages inside an instance stays with it.
 */
export function byGroup(items: readonly Instance[]) {
  const groups = new Map<string, Instance[]>();
  for (const i of items) {
    const key = i.ownership === "managed" ? i.group : (byName(items, i.parent)?.group ?? "");
    groups.set(key, [...(groups.get(key) ?? []), i]);
  }
  const rank = (name: string) => (name === "default" ? 0 : name ? 1 : 2);
  return [...groups]
    .map(([name, instances]) => ({ name, instances }))
    .sort((a, b) => rank(a.name) - rank(b.name) || a.name.localeCompare(b.name));
}

/**
 * The addresses to show. The node does not see those of a VM on the local network:
 * its guest agent gives them, for each card. A VM may lie: never send traffic there.
 */
export const addressesOf = (i: Pick<InstanceDetail, "addresses" | "networks">) => {
  const told = (i.networks ?? []).flatMap((n) => n.address?.split(", ") ?? []);
  return [...new Set([...(i.addresses ?? []), ...told])].filter(Boolean);
};
