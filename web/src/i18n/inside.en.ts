import type { insideFr } from "./inside.fr";

const list = (names: readonly string[]) => names.join(", ");

/** Instances that run inside another one, in English. */
export const insideEn: typeof insideFr = {
  inside: {
    title: "Inside",
    empty: "Nothing runs inside yet.",
    place: "Location",
    onNode: (node) => `On the node ${node}`,
    in: (parent) => `Inside ${parent}`,
    within: (parent) => `inside ${parent}`,
    nameHint: (parent) => `Lowercase letters, digits and dashes. The full name starts with ${parent}/.`,
    create: { vm: "Create a VM inside", ctr: "Create a container inside" },
    engine: { docker: "Docker", libvirt: "libvirt (KVM)" },
    state: { ready: "Answers", off: "Stopped with the instance", failed: "Does not answer" },
    setupTitle: "This VM may not be ready",
    setupHint:
      "A new VM gets ready by itself in a few minutes, sometimes ten, and may restart once. An older one waits for this script, to run once inside it. It installs what is missing and opens an access that only the node can reach.",
    setupCommand: "From the node, with an account of the VM that can use sudo",
    download: "Download the script",
    dockerStarts: "Docker takes a few seconds to answer after the container starts.",
    parentOff: (parent) => `${parent} is stopped: start it first.`,
    parentOffTitle: (parent) => `${parent}, which this instance runs in, is stopped`,
    parentSilent: (parent) => `The engine of ${parent} does not answer`,
    parentSilentHint: "The state of this instance is therefore unknown.",
    open: (parent) => `Open ${parent}`,
    openedFrom: (parent) => `From ${parent}`,
    readOnly: (parent) => `Created in ${parent} outside of VirtualFleet, read-only`,
    stops: (names) => `Also ${names.length > 1 ? "stop" : "stops"}: ${list(names)}.`,
    restarts: (names) => `Also ${names.length > 1 ? "stop" : "stops"} during the restart: ${list(names)}.`,
    deletes: (names) =>
      `Will be deleted too, with ${names.length > 1 ? "their" : "its"} data: ${list(names)}.`,
    forgets: (parent) =>
      `The engine of ${parent} does not answer. VirtualFleet will only forget this instance: nothing is deleted in ${parent}.`,
    unknown: "An engine inside does not answer: other instances may be affected.",
    confirmStop: (names) => (names.length > 1 ? `Stop ${names.length} instances?` : `Stop ${list(names)}?`),
    confirmRestart: (names) =>
      names.length > 1 ? `Restart ${names.length} instances?` : `Restart ${list(names)}?`,
    memoryOf: (parent) => `Memory of ${parent}`,
    tooMuchMemory: (parent, free) => `Only ${free} of memory is left in ${parent}`,
    counted: (parent) => `What it uses is taken from ${parent}, and counted with it.`,
    privilegedConsole:
      "This container has every right on the node: only an administrator can open a console in it.",
  },
};
