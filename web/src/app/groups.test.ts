import { expect, test } from "vitest";
import { fr } from "@/i18n/fr";
import { group } from "@/test/server";
import { checkGroup, copyName, groupCommand, groupDraft, newGroup, toGroupChange } from "./groups";

const GiB = 1024 ** 3;

test("asks only for what differs", () => {
  const before = groupDraft(group({ name: "labo", max_memory: 8 * GiB, vm_network: "lan" }));
  expect(toGroupChange(before, before)).toEqual({});
  const after = { ...before, memory: "", vcpu: "2,5", description: " Essais " };
  const change = toGroupChange(before, after);
  expect(change).toEqual({ description: "Essais", max_memory: 0, max_vcpu: 2.5 });
  expect(groupCommand("set", "labo", change)).toBe(
    "vfctl set group labo desc=Essais max-vcpu=2.5 max-mem=none",
  );
});

test("leaves the networks to the isolation", () => {
  const open = groupDraft(group({ name: "labo", vm_network: "lan" }));
  const isolated = { ...open, isolated: true, internet: false };
  expect(toGroupChange(open, isolated)).toEqual({ isolated: true, internet: false });
  // Without isolation, the Internet is not a choice.
  const closed = groupDraft(group({ name: "labo", isolated: true, internet: false }));
  expect(toGroupChange(closed, { ...closed, isolated: false })).toEqual({ isolated: false });
});

test("says what is wrong", () => {
  const d = { ...newGroup("maison"), vcpu: "deux", memory: "beaucoup", instances: "1,5" };
  expect(Object.keys(checkGroup(d, ["maison"], fr))).toEqual(["name", "vcpu", "memory", "instances"]);
  expect(checkGroup({ ...newGroup("labo"), vcpu: "0,5", disk: "200 Go" }, ["maison"], fr)).toEqual({});
});

test("names the copies like the server", () => {
  expect(copyName("lab-web", "lab", "essai")).toBe("essai-web");
  expect(copyName("web", "lab", "essai")).toBe("essai-web");
  expect(copyName("hote/lab-web", "lab", "essai")).toBe("hote/essai-web");
});
