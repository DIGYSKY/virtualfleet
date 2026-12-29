# Les SDK

Un SDK donne à un programme une méthode pour chaque opération de [l'API](api.md), avec ses types et sa documentation dans l'éditeur. Leur numéro est celui du VirtualFleet pour lequel ils sont faits, à partir de la 1.2. Ceux de Java et de PHP ne sont pas encore publiés : copiez leur dossier depuis [`sdk/`](../../sdk/README.md). Leur licence est [MIT](../../sdk/LICENSE) : un programme qui les utilise garde la sienne.

| Langage | Installation | Version minimale | Dépendances |
|---|---|---|---|
| JavaScript et TypeScript, dans Node.js | `npm install @virtualfleet/sdk` | Node.js 22 | aucune |
| Python | `pip install virtualfleet-sdk` | 3.11 | aucune |
| Rust | `cargo add virtualfleet-sdk` | 1.85 | `reqwest`, `rustls`, `serde` |
| Java | copier `sdk/java` | 17 | Jackson |
| PHP | copier `sdk/php` | 8.2, avec `openssl` | aucune |

## Premier programme

Il faut un [jeton](api.md#premier-appel). `virtualfleet.crt` est la copie du certificat du serveur ; avec un certificat reconnu, ne donnez rien. Ces exemples listent les instances, en redémarrent une, puis suivent ses journaux. En Java, importez `fr.virtualfleet.sdk.*` et `fr.virtualfleet.sdk.Types.*`.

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

## Ce qu'il faut savoir

- **Les noms** sont ceux de l'API. `restartInstance` devient `restart_instance` en Python et en Rust.
- **Attendre** : une action rend une opération, et `wait` attend sa fin. Un échec devient une erreur.
- **Essayer sans rien changer** : `planRestartInstance`, `planDeleteApp` et les autres méthodes en `plan` disent ce qui serait fait.
- **Les erreurs** de l'API ont un `code` stable, `errorCode` en PHP.
- **Suivre** : `streamEvents` et les méthodes en `follow` donnent ce qui arrive, au fur et à mesure. Elles ne se reconnectent pas seules.
- **Revenir à la valeur par défaut** d'un réglage d'une instance se fait avec `null`. En Rust et en Java, où un champ vide n'est pas envoyé, mettez ce `null` dans `extra_fields` ou `extraFields`.
- **En PHP**, un tableau vide est une liste. Pour un objet vide, comme `env` sans variable, écrivez `new stdClass()`.
- **Un champ plus récent** que le SDK n'est pas une erreur. En Rust et en Java, il est dans `extra_fields` ou `extraFields`.
- **Pas dans les SDK** : les consoles, la connexion d'un navigateur et le socket du nœud.
