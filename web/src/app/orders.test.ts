import { expect, test } from "vitest";
import type { Project } from "@/api/client";
import { app, entrypoint, instance } from "@/test/server";
import { impactOf } from "./orders";

const instances = [
  instance({ name: "storefront" }),
  instance({ name: "storefront-replica-0", origin: "storefront" }),
  instance({ name: "shop-db" }),
];
const entrypoints = [
  entrypoint({ name: "shop-in", host: "shop.example.org", port: 443, target: "storefront" }),
];
const projects = [
  {
    name: "shop",
    apps: [
      app({ name: "storefront", instance: "storefront", links: [{ app: "shop-db", variables: [] }] }),
      app({ name: "shop-db", instance: "shop-db" }),
    ],
  } as unknown as Project,
];
const all = { instances, entrypoints, projects };

test("a database that stops takes along the site that uses it", () => {
  expect(impactOf(["shop-db"], all)).toEqual({
    down: [],
    users: [{ app: "storefront", at: ["shop.example.org:443"] }],
  });
});

test("a replica that goes on answers for the one that stops", () => {
  expect(impactOf(["storefront"], all).down).toEqual([]);
  expect(impactOf(["storefront", "storefront-replica-0"], all).down).toEqual(["shop.example.org:443"]);
  expect(impactOf(["storefront-replica-0"], all)).toEqual({ down: [], users: [] });
});

test("an app that stops too is told once", () => {
  const alone = { ...all, instances: instances.filter((i) => !i.origin) };
  expect(impactOf(["shop-db", "storefront"], alone)).toEqual({ down: ["shop.example.org:443"], users: [] });
});
