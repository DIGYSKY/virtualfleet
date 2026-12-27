import { expect, test } from "vitest";
import { fr } from "@/i18n/fr";
import { app, image, instance, outline } from "@/test/server";
import { parseEnv } from "./envText";
import {
  type AppDraft,
  addAppCommand,
  besideApps,
  buildOf,
  checkApp,
  checkBuild,
  filled,
  isRepository,
  type Mode,
  nameOf,
  newApp,
  setAppCommand,
  settle,
  suggestionCommands,
  toAppChange,
  toAppCreate,
  variableIn,
  withContainer,
  withEntries,
  withVariable,
} from "./projects";

const draft = (build: Partial<AppDraft["build"]>, over: Partial<AppDraft> = {}): AppDraft => {
  const d = newApp();
  return {
    ...d,
    ...over,
    build: { ...d.build, repository: "https://git.exemple.fr/moi/boutique", ...build },
  };
};

test("an app is named after its repository", () => {
  expect(nameOf("https://git.exemple.fr/moi/Ma_Boutique.git")).toBe("ma-boutique");
  expect(nameOf("https://git.exemple.fr/moi/boutique/")).toBe("boutique");
  expect(nameOf("https://git.exemple.fr/moi/2048")).toBe("");
  expect(nameOf("https://git.exemple.fr")).toBe("");
  expect(nameOf("")).toBe("");
});

test("recognizes the address of a repository", () => {
  expect(isRepository("https://git.exemple.fr/moi/boutique")).toBe(true);
  expect(isRepository("git@git.exemple.fr:moi/boutique")).toBe(false);
  // A password would stay in the settings, in plain sight.
  expect(isRepository("https://moi:secret@git.exemple.fr/moi/boutique")).toBe(false);
  expect(isRepository("https://git.exemple.fr")).toBe(false);
});

test("asks only for what was chosen", () => {
  expect(toAppCreate(draft({}), "site")).toEqual({
    name: "boutique",
    repository: "https://git.exemple.fr/moi/boutique",
  });
  const d = draft(
    {
      branch: "recette",
      context: "apps/web",
      port: "8080",
      keep: "2",
      args: [{ id: 1, name: "MODE", value: "prod" }],
      secrets: [{ id: 1, name: "NPM_TOKEN", value: "valeur-privée" }],
    },
    { name: "vitrine", domain: "boutique.exemple.fr", https: false },
  );
  d.container.env = [{ id: 1, name: "TZ", value: "Europe/Paris" }];
  const request = toAppCreate(d, "site");
  expect(request).toEqual({
    name: "vitrine",
    repository: "https://git.exemple.fr/moi/boutique",
    branch: "recette",
    context: "apps/web",
    port: 8080,
    keep: 2,
    args: { MODE: "prod" },
    secrets: { NPM_TOKEN: "valeur-privée" },
    domain: "boutique.exemple.fr",
    https: false,
    settings: { env: { TZ: "Europe/Paris" } },
  });
  const command = addAppCommand(request, "site");
  expect(command).toBe(
    "vfctl add app vitrine project=site repo=https://git.exemple.fr/moi/boutique branch=recette context=apps/web listen=8080 keep=2 arg.MODE=prod secret-file.NPM_TOKEN=SECRET_FILE domain=boutique.exemple.fr tls=off env-file=ENV_FILE",
  );
  expect(command).not.toContain("privée");
});

test("says what is wrong", () => {
  const wrong = checkBuild(
    draft({
      repository: "boutique",
      port: "99999",
      keep: "51",
      dockerfile: "../Dockerfile",
      context: "/srv",
      args: [
        { id: 1, name: "A", value: "" },
        { id: 2, name: "A", value: "" },
      ],
      secrets: [{ id: 1, name: "2B", value: "" }],
    }).build,
    fr,
  );
  expect(Object.keys(wrong).sort()).toEqual([
    "args.2.name",
    "context",
    "dockerfile",
    "keep",
    "port",
    "repository",
    "secrets.1.name",
    "secrets.1.value",
  ]);
  const taken = checkApp(draft({}, { domain: "exemple" }), "site", [app({ name: "boutique" })], [], fr);
  expect(taken).toEqual({
    name: fr.apps.taken("boutique"),
    domain: fr.apps.badDomain,
    port: fr.apps.domainNeedsPort,
  });
});

test("changes only what is different, and keeps the secrets", () => {
  const before = buildOf(
    app({ name: "boutique", args: { MODE: "prod", OLD: "1" }, secret_names: ["A", "B"] }),
  );
  expect(toAppChange(before, before)).toEqual({});
  const change = toAppChange(before, {
    ...before,
    branch: "",
    port: "",
    args: [{ id: 1, name: "MODE", value: "test" }],
    secrets: [
      { id: 1, name: "A" },
      { id: 3, name: "C", value: "neuf" },
    ],
  });
  expect(change).toEqual({
    branch: "",
    port: 0,
    args: { OLD: null, MODE: "test" },
    secrets: { B: null, C: "neuf" },
  });
  expect(setAppCommand("boutique", change)).toBe(
    "vfctl set app boutique branch= listen=0 arg.OLD-= arg.MODE=test secret-file.B-= secret-file.C=SECRET_FILE",
  );
});

const file = (over: Parameters<typeof outline>[0] = {}) =>
  outline({
    compose_files: ["compose.yaml"],
    dockerfiles: ["docker/web.Dockerfile"],
    services: [
      { name: "db", image: "postgres", builds: false, ports: [5432] },
      { name: "web", builds: true, ports: [3000] },
    ],
    ...over,
  });

test("follows what the repository has until someone chooses", () => {
  const { build } = draft({});
  expect(settle(build)).toMatchObject({ kind: "dockerfile", dockerfile: "", port: "" });
  expect(settle(build, outline({}))).toMatchObject({ kind: "dockerfile", dockerfile: "" });
  expect(settle(build, file())).toMatchObject({ kind: "compose", compose: "compose.yaml", port: "3000" });
  // It may only bring a database to the developers.
  const tools = file({ services: [{ name: "db", image: "postgres", builds: false, ports: [] }] });
  expect(settle(build, tools)).toMatchObject({ kind: "dockerfile", dockerfile: "docker/web.Dockerfile" });
  expect(settle({ ...build, service: "db" }, file()).port).toBe("5432");
  expect(settle({ ...build, kind: "dockerfile", dockerfile: "" }, file())).toMatchObject({
    compose: "",
    dockerfile: "",
  });
});

test("keeps each variable in one place", () => {
  let { build } = draft({});
  const set = (...change: [mode: Mode, value?: string]) => {
    build = { ...build, ...withVariable(build, "KEY", ...change) };
    return variableIn(build, "KEY");
  };
  expect(variableIn(build, "KEY")).toEqual({});
  expect(set("plain", "a")).toEqual({ mode: "plain", value: "a" });
  expect(set("secret", "b")).toEqual({ mode: "secret", value: "b" });
  expect(build.args).toEqual([]);
  expect(set("shared", "api-key")).toEqual({ mode: "shared", value: "api-key" });
  expect(build.secrets).toHaveLength(1);
  expect(set("empty")).toEqual({ mode: "empty" });
  expect(build.secrets).toEqual([]);
  // The one of the repository, again.
  expect(set("plain", "")).toEqual({});
});

test("a file of Compose needs its variables and its rights, not the settings of a container", () => {
  const seen = file({
    variables: [{ name: "KEY", required: true }],
    needs: [
      { right: "devices", service: "web", what: "/dev/dri" },
      { right: "node_ports", service: "web", what: "80:3000" },
    ],
  });
  const d = draft({});
  d.container.env = [{ id: 1, name: "2B", value: "x" }];
  expect(checkApp(d, "site", [], [], fr, seen, [])).toEqual({
    "var.KEY": fr.compose.noValue,
    "right.devices": fr.compose.notGranted,
  });
  d.build = { ...d.build, ...withVariable(d.build, "KEY", "plain", "v") };
  expect(checkApp(d, "site", [], [], fr, seen, ["devices"])).toEqual({});
  expect(checkApp({ ...d, grants: ["devices"] }, "site", [], [], fr, seen)).toEqual({});
  expect(toAppCreate(d, "site", seen)).toEqual({
    name: "boutique",
    repository: "https://git.exemple.fr/moi/boutique",
    compose: "compose.yaml",
    port: 3000,
    args: { KEY: "v" },
  });
});

const GiB = 1024 ** 3;
const script = (over: Parameters<typeof outline>[0] = {}) =>
  outline({
    dockerfiles: [],
    scripts: [{ file: "deploy-vm.sh", vcpu: 2, memory: 2 * GiB, data: 20 * GiB, port: 8080 }],
    ...over,
  });

test("a script sets up a VM, with what someone chose over it", () => {
  const d = draft({}, { domain: "boutique.exemple.fr" });
  expect(settle(d.build, script())).toMatchObject({
    kind: "script",
    script: "deploy-vm.sh",
    port: "",
    keep: "1",
  });
  expect(settle(d.build, script({ dockerfiles: ["Dockerfile"] }))).toMatchObject({
    kind: "dockerfile",
    keep: "5",
  });
  // Its own port is enough for a domain, and stays its own.
  expect(checkApp(d, "site", [], [], fr, script())).toEqual({});
  expect(toAppCreate(d, "site", script())).toEqual({
    name: "boutique",
    repository: "https://git.exemple.fr/moi/boutique",
    script: "deploy-vm.sh",
    domain: "boutique.exemple.fr",
    https: true,
  });
  d.build.vm = { ...d.build.vm, memory: String(4 * GiB), vcpu: "4", keys: "nope" };
  expect(checkApp(d, "site", [], [], fr, script())).toEqual({ "vm.keys": fr.create.badKey });
  d.build.vm.keys = "ssh-ed25519 AAAA moi\n";
  const request = toAppCreate(d, "site", script());
  expect(request.vm).toEqual({ memory: 4 * GiB, vcpu: 4, ssh_keys: ["ssh-ed25519 AAAA moi"] });
  expect(addAppCommand(request, "site")).toBe(
    "vfctl add app boutique project=site repo=https://git.exemple.fr/moi/boutique script=deploy-vm.sh vm.vcpu=4 vm.mem=4G 'vm.ssh-key=ssh-ed25519 AAAA moi' domain=boutique.exemple.fr",
  );
});

test("the VMs of an app go back to what their script asks for", () => {
  const before = buildOf(
    app({ name: "boutique", script: "deploy-vm.sh", keep: 1, vm: { memory: 4 * GiB, network: "lan" } }),
  );
  const after = { ...before, vm: { ...before.vm, memory: "", network: "" } };
  const change = toAppChange(before, after);
  expect(change).toEqual({ vm: { memory: 0, network: "" } });
  expect(setAppCommand("boutique", change, true)).toBe("vfctl set app boutique vm.mem=0 vm.net=");
  expect(toAppChange(before, settle(before, script()))).toEqual({});
});

const read = outline({
  dockerfiles: ["Dockerfile", "api/Dockerfile"],
  images: [
    image({
      args: [
        { name: "THEME", default: "dark", optional: true },
        { name: "REVISION", optional: false },
      ],
      stages: [
        { name: "base", ports: [9000], volumes: [], env: [] },
        { ports: [3000, 9100], volumes: ["/data", "/var/lib/Shop"], env: ["MODE"] },
      ],
      example: ".env.example",
      variables: [
        { name: "MODE", default: "dev", secret: false },
        { name: "SITE", default: "https://exemple.fr", secret: false },
        { name: "API_KEY", secret: true },
      ],
    }),
    image({ file: "api/Dockerfile", stages: [{ ports: [4000], volumes: [], env: [] }] }),
  ],
});

test("follows the Dockerfile until someone chooses", () => {
  const d = draft({});
  expect(settle(d.build, read).port).toBe("3000");
  expect(settle({ ...d.build, port: "" }, read).port).toBe("");
  expect(settle({ ...d.build, stage: "BASE" }, read).port).toBe("9000");
  expect(settle({ ...d.build, stage: "nope" }, read).port).toBe("");
  expect(settle({ ...d.build, context: "./api/" }, read).port).toBe("4000");
  expect(settle({ ...d.build, dockerfile: "./api/Dockerfile" }, read).port).toBe("4000");

  expect(checkApp(d, "site", [], [], fr, read)).toEqual({});
  const settings = {
    volumes: [
      { source: "boutique-data-2", target: "/data" },
      { source: "boutique-var-lib-shop", target: "/var/lib/Shop" },
    ],
    env: { SITE: "https://exemple.fr" },
  };
  // The data of another app stays its own, and a secret that nobody gave is not sent.
  expect(toAppCreate(d, "site", read, ["boutique-data"])).toMatchObject({ port: 3000, settings });
  expect(toAppCreate({ ...d, build: { ...d.build, stage: "base" } }, "site", read).settings).toEqual({
    env: { MODE: "dev", SITE: "https://exemple.fr" },
  });
  expect(
    toAppCreate({ ...d, build: { ...d.build, kind: "compose" } }, "site", read).settings,
  ).toBeUndefined();
});

test("keeps what was typed over what the Dockerfile asks for", () => {
  let d = draft({});
  const type = (change: Parameters<typeof withContainer>[1]) => {
    d = { ...d, ...withContainer(d, change, read) };
    return filled(d, read);
  };
  const [site, key] = filled(d, read).env;
  expect(site).toMatchObject({ name: "SITE", from: ".env.example" });
  expect(key).toMatchObject({ name: "API_KEY", value: "", secret: true });
  const after = type({
    env: [
      { ...key, value: "clé" },
      { id: 1, name: "TZ", value: "UTC" },
    ] as never,
  });
  expect(after.env.map((e) => [e.name, e.value])).toEqual([
    ["API_KEY", "clé"],
    ["TZ", "UTC"],
  ]);
  type({ volumes: after.volumes.slice(1), memory: 5 });
  // The volume that nobody touched goes on following the name of the app.
  d = { ...d, name: "vitrine" };
  expect(toAppCreate(d, "site", read).settings).toMatchObject({
    env: { API_KEY: "clé", TZ: "UTC" },
    volumes: [{ source: "vitrine-var-lib-shop", target: "/var/lib/Shop" }],
  });
  expect(d.container).toMatchObject({ memory: 5, volumes: [] });
});

test("answers the suggestions in a terminal, without the secrets", () => {
  expect(
    suggestionCommands(
      "boutique",
      {
        accept: [
          { kind: "port" },
          { kind: "variable", name: "SITE", value: "a b" },
          { kind: "variable", name: "MODE", value: "typed" },
          { kind: "variable", name: "API_KEY", value: "privée" },
          { kind: "variable", name: "DB_PASSWORD", secret: "db-password" },
        ],
        ignore: [{ kind: "volume", name: "/cache" }],
      },
      [
        { kind: "variable", name: "SITE", value: "a b", secret: false, file: ".env.example" },
        { kind: "variable", name: "API_KEY", secret: true, file: ".env.example" },
      ],
    ),
  ).toEqual([
    "vfctl suggestions boutique ignore volume./cache",
    "vfctl suggestions boutique accept port 'env.SITE=a b' env-file.MODE=VALUE_FILE env-file.API_KEY=VALUE_FILE env-secret.DB_PASSWORD=db-password",
  ]);
});

test("sorts the variables of a text between the secrets and the others", () => {
  const build = draft({
    args: [{ id: 1, name: "TOKEN_KIND", value: "jwt" }],
    secrets: [
      { id: 1, name: "OLD" },
      { id: 2, name: "SALT", value: "a" },
    ],
  }).build;
  const { entries } = parseEnv(
    "SALT=b\nTOKEN_KIND=x\nMODE=prod\nDB_PASSWORD=c\nURL=postgres://me:d@db/shop\nHERE=http://db:80/a@b",
  );
  const { args, secrets } = withEntries(build, entries, new Set(["MODE"]));
  expect(args).toEqual([
    { id: 1, name: "TOKEN_KIND", value: "x" },
    { id: 2, name: "MODE", value: "prod" },
    { id: 3, name: "HERE", value: "http://db:80/a@b", free: true },
  ]);
  expect(secrets).toEqual([
    { id: 1, name: "OLD" },
    { id: 2, name: "SALT", value: "b" },
    { id: 3, name: "DB_PASSWORD", value: "c", free: true },
    { id: 4, name: "URL", value: "postgres://me:d@db/shop", free: true },
  ]);
  // Without its line, a secret that the server has is not taken away.
  expect(withEntries(build, [], new Set(), new Set(["OLD", "SALT"])).secrets).toEqual([
    { id: 1, name: "OLD" },
    { id: 2, name: "SALT", value: undefined },
  ]);
});

test("a secret of the project comes and goes as one", () => {
  const before = buildOf(
    app({ name: "boutique", args: { MODE: "a" }, secret_names: ["A"], shared_secrets: { B: "b", C: "c" } }),
  );
  expect(before.secrets).toEqual([
    { id: 1, name: "A" },
    { id: 2, name: "B", shared: "b" },
    { id: 3, name: "C", shared: "c" },
  ]);
  expect(toAppChange(before, before)).toEqual({});
  const change = toAppChange(before, {
    ...before,
    secrets: [
      { id: 1, name: "A", shared: "a" },
      { id: 2, name: "B", value: "typed" },
    ],
  });
  expect(change).toEqual({ secrets: { B: "typed" }, shared_secrets: { C: null, A: "a" } });
  expect(setAppCommand("boutique", change)).toBe(
    "vfctl set app boutique secret-file.B=SECRET_FILE shared-secret.C-= shared-secret.A=a",
  );
  const d = draft({ secrets: [{ id: 1, name: "KEY", shared: "api-key" }] });
  expect(toAppCreate(d, "boutique")).toMatchObject({ shared_secrets: { KEY: "api-key" } });
  expect(toAppCreate(d, "boutique")).not.toHaveProperty("secrets");
  expect(addAppCommand(toAppCreate(d, "boutique"), "boutique")).toContain("shared-secret.KEY=api-key");
  expect(checkBuild({ ...d.build, secrets: [{ id: 1, name: "KEY", shared: "" }] }, fr)).toEqual({
    "secrets.1.value": "Choisissez un secret.",
  });
});

test("what a project has beside its apps leaves out what they run", () => {
  const p = {
    name: "boutique",
    isolated: true,
    created_at: "2026-12-20T10:00:00Z",
    vm: { name: "boutique-vm", state: "running" as const, runs_vms: false },
    apps: [
      app({ name: "site", instance: "site-v3" }),
      app({ name: "pile", instance: "pile-web", services: [{ name: "db", instance: "pile-db" }] }),
    ],
  };
  const names = ["boutique-vm", "site-v3", "site-v2", "pile-web", "pile-db", "test-vm", "site-verte"];
  const items = [
    ...names.map((name) => instance({ name, group: "boutique" })),
    instance({ name: "pile-web-2", group: "boutique", origin: "pile-web" }),
    instance({ name: "ailleurs", group: "maison" }),
  ];
  expect(besideApps(p, items).map((i) => i.name)).toEqual(["test-vm", "site-verte"]);
});
