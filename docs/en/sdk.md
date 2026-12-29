# The SDKs

An SDK gives a program one method for each operation of [the API](api.md), with its types and its documentation in the editor. Their number is the one of the VirtualFleet they are made for, from 1.2 on. Those of Java and PHP are not published yet: copy their directory from [`sdk/`](../../sdk/README.md). Their licence is [MIT](../../sdk/LICENSE): a program that uses them keeps its own.

| Language | Installation | Oldest version | Dependencies |
|---|---|---|---|
| JavaScript and TypeScript, in Node.js | `npm install @virtualfleet/sdk` | Node.js 22 | none |
| Python | `pip install virtualfleet-sdk` | 3.11 | none |
| Rust | `cargo add virtualfleet-sdk` | 1.85 | `reqwest`, `rustls`, `serde` |
| Java | copy `sdk/java` | 17 | Jackson |
| PHP | copy `sdk/php` | 8.2, with `openssl` | none |

## First program

It takes a [token](api.md#first-call). `virtualfleet.crt` is the copy of the certificate of the server; with a recognized certificate, give nothing. These examples list the instances, restart one, then follow its logs. In Java, import `fr.virtualfleet.sdk.*` and `fr.virtualfleet.sdk.Types.*`.

### JavaScript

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

### Python

```python
import os
from virtualfleet import Client

fleet = Client("https://fleet.example.org:7443", os.environ["VF_TOKEN"], ca="virtualfleet.crt")
items = fleet.list_instances()["items"]
fleet.wait(fleet.restart_instance("web"))
for line in fleet.follow_logs("web"):
    print(line["text"])
```

### Rust

```rust
use virtualfleet::Client;

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let fleet = Client::builder("https://fleet.example.org:7443", &std::env::var("VF_TOKEN")?)
        .ca(std::fs::read("virtualfleet.crt")?)
        .build()?;
    let items = fleet.list_instances(&Default::default())?.items;
    fleet.wait(&fleet.restart_instance("web", &Default::default())?)?;
    for line in fleet.follow_logs("web", &Default::default())? {
        println!("{}", line?.text);
    }
    Ok(())
}
```

### Java

```java
Options options = new Options();
options.ca = Path.of("virtualfleet.crt");
VirtualFleet fleet = new VirtualFleet("https://fleet.example.org:7443", System.getenv("VF_TOKEN"), options);
List<Instance> items = fleet.listInstances().items;
fleet.wait(fleet.restartInstance("web"));
try (Events<LogLine> lines = fleet.followLogs("web")) {
    for (LogLine line : lines) {
        System.out.println(line.text);
    }
}
```

### PHP

```php
use VirtualFleet\Client;

$fleet = new Client('https://fleet.example.org:7443', getenv('VF_TOKEN'), ca: 'virtualfleet.crt');
$items = $fleet->listInstances()['items'];
$fleet->wait($fleet->restartInstance('web'));
foreach ($fleet->followLogs('web') as $line) {
    echo $line['text'], "\n";
}
```

## What to know

- **The names** are those of the API. `restartInstance` becomes `restart_instance` in Python and in Rust.
- **Waiting**: an action gives an operation, and `wait` waits for its end. A failure becomes an error.
- **Trying without changing anything**: `planRestartInstance`, `planDeleteApp` and the other `plan` methods tell what would be done.
- **The errors** of the API have a stable `code`, `errorCode` in PHP.
- **Following**: `streamEvents` and the `follow` methods give what happens as it comes. They do not connect again by themselves.
- **Going back to the default value** of a setting of an instance is done with `null`. In Rust and in Java, where an empty field is not sent, put this `null` in `extra_fields` or `extraFields`.
- **In PHP**, an empty array is a list. For an empty object, such as `env` without a variable, write `new stdClass()`.
- **A field newer** than the SDK is not an error. In Rust and in Java, it is in `extra_fields` or `extraFields`.
- **Not in the SDKs**: the consoles, the login of a browser and the socket of the node.
