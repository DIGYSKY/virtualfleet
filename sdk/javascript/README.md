# VirtualFleet for Node.js

Client of the API of [VirtualFleet](https://virtualfleet.fr), which manages Docker containers and KVM virtual machines.

```sh
npm install @virtualfleet/sdk
```

Node.js 22 or newer, with the types for TypeScript. No dependency. It does not run in a browser.

```js
import { readFileSync } from "node:fs";
import { Client } from "@virtualfleet/sdk";

const fleet = new Client({
  url: "https://fleet.example.org:7443",
  token: process.env.VF_TOKEN,
  ca: readFileSync("virtualfleet.crt"),
});
const { items } = await fleet.listInstances();
await fleet.wait(await fleet.restartInstance("web"));
for await (const line of fleet.followLogs("web")) console.log(line.text);
```

The token is made in VirtualFleet, in the settings. `virtualfleet.crt` is the copy of the certificate of the server; with a recognized certificate, leave `ca` out.

The number of a version is the one of the VirtualFleet it was made for. [Documentation](https://github.com/DIGYSKY/virtualfleet/blob/main/docs/en/sdk.md), [issues](https://github.com/DIGYSKY/virtualfleet/issues). Licence: MIT.
