import type { Entrypoint, Instance, Project } from "@/api/client";
import { listening } from "./entrypoints";

export type Impact = {
  /** Where nothing answers any more. */
  down: string[];
  /** The apps that use what stops, with where they answer. */
  users: { app: string; at: string[] }[];
};

/** What visitors lose when these instances stop: at their own addresses, and at those of the apps that use them. */
export function impactOf(
  names: readonly string[],
  {
    instances,
    entrypoints,
    projects,
  }: {
    instances: readonly Instance[];
    entrypoints: readonly Entrypoint[];
    projects: readonly Project[];
  },
): Impact {
  const stopping = new Set(names);
  // Another replica goes on answering.
  const covered = (name: string) =>
    instances.some((i) => i.origin === name && i.state === "running" && !stopping.has(i.name));
  const at = (name: string) => entrypoints.filter((e) => e.target === name).map(listening);
  const apps = projects.flatMap((p) => p.apps);
  const lost = (name: string | undefined) => !!name && stopping.has(name) && !covered(name);
  const uses = (a: (typeof apps)[number]) =>
    a.services?.some((s) => lost(s.instance)) ||
    a.links?.some((l) => lost(apps.find((other) => other.name === l.app)?.instance));
  return {
    down: [...new Set(names.filter((name) => !covered(name)).flatMap(at))],
    users: apps
      // An app that stops too is already told.
      .filter((a) => !(a.instance && stopping.has(a.instance)) && uses(a))
      .map((a) => ({ app: a.name, at: a.instance ? at(a.instance) : [] })),
  };
}
