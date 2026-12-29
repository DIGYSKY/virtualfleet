// Run by test/sdk, which starts the servers: make sdk-check
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { ApiError, Client, OperationFailed } from "../src/index.js";

const { VF_URL: url, VF_TOKEN: token, VF_CA: ca, VF_STUB: stub } = process.env;
const fleet = new Client({ url, token, ca: readFileSync(ca) });
const fake = new Client({ url: stub, token: "x" });
const refused = (status, code) => (e) => e instanceof ApiError && e.status === status && e.code === code;

test("a real server", async () => {
  assert.equal((await fleet.getSession()).role, "admin");
  assert.ok((await fleet.getNode()).name);
  await assert.rejects(new Client({ url, token: "wrong", ca: readFileSync(ca) }).getNode(), refused(401, "unauthorized"));
  await assert.rejects(new Client({ url, token }).getNode(), /certificate/);

  const events = fleet.streamEvents();
  const changed = (async () => {
    for await (const event of events) if (event.kind === "group" && event.group === "js") return event;
  })();
  await new Promise((resolve) => setTimeout(resolve, 500));
  assert.equal((await fleet.createGroup({ name: "js", description: "Équipe" })).description, "Équipe");
  assert.equal((await changed).group, "js");
  await assert.rejects(fleet.createGroup({ name: "js" }), refused(409, "name_taken"));
  assert.ok(Array.isArray((await fleet.planChangeGroup("js", { max_instances: 3 })).actions));
  assert.ok(!(await fleet.getGroup("js")).max_instances);
  await fleet.createSecret("js", { name: "key", value: "é&=/ ?" });
  assert.equal((await fleet.readSecret("js", "key")).value, "é&=/ ?");
  await fleet.setScript("js", { text: "echo ok\n" });
  await fleet.planDeleteScript("js");
  assert.ok((await fleet.listScripts()).items.some((s) => s.name === "js"));
  assert.equal(await fleet.deleteScript("js"), undefined);
  assert.ok((await fleet.downloadState()).length > 1000);
});

test("rare answers", async () => {
  assert.equal((await fake.wait({ id: "op1", status: "pending" })).error, "wait=30");
  await assert.rejects(fake.wait({ id: "op2", status: "pending" }), (e) => e instanceof OperationFailed && e.message === "no space left");
  const change = await fake.changeInstance("home/mqtt", { memory: null, vcpu: 2 });
  assert.equal(change.error, '{"memory":null,"vcpu":2}');
  assert.equal(change.instance, "/api/v1/instances/home%2Fmqtt");
  assert.deepEqual(change.future, { a: 1 });
  assert.equal(await fake.deleteApp("done"), undefined);
  assert.equal((await fake.listAudit({ action: ["a", "b c"], limit: 5 })).query, "action=a&action=b+c&limit=5");
  await assert.rejects(fake.deployApp("web"), (e) => e.message === "body: " && e.details.field === "x");
  await assert.rejects(fake.getNode(), refused(502, ""));
  await assert.rejects(fake.getSettings(), refused(302, ""));
  await assert.rejects(new Client({ url: stub, token: "x", timeout: 300 }).getLoad(), /does not answer/);
  await assert.rejects(fake.getLoad({ signal: AbortSignal.timeout(200) }), { name: "AbortError" });
  assert.throws(() => fake.getInstance(""), /missing/);
});

test("a stream ends by itself", async () => {
  const lines = [];
  for await (const line of fake.followLogs("web", { tail: 5 })) lines.push(line.text);
  assert.deepEqual(lines, ["démarré ✓", "b"]);
  await assert.rejects(fake.followLogs("none").next(), refused(404, "not_found"));
});
