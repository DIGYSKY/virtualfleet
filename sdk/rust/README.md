# VirtualFleet for Rust

Client of the API of [VirtualFleet](https://virtualfleet.fr), which manages Docker containers and KVM virtual machines.

```sh
cargo add virtualfleet-sdk
```

Rust 1.85 or newer. The crate is used as `virtualfleet`. Its calls block: in an asynchronous program, make them in a thread of their own.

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

The token is made in VirtualFleet, in the settings. `virtualfleet.crt` is the copy of the certificate of the server; with a recognized certificate, leave `ca` out.

The number of a version is the one of the VirtualFleet it was made for. [Documentation](https://github.com/DIGYSKY/virtualfleet/blob/main/docs/en/sdk.md), [issues](https://github.com/DIGYSKY/virtualfleet/issues). Licence: MIT.
