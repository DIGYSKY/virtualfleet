# Architecture

VirtualFleet is a single program in Go, without a dependency at run time: `vfctl serve` is the server, and the other commands are its clients.

```text
 browser ────── HTTPS ─┐                        ┌── Docker Engine ── containers
                       ├── API ── core ── agent ┤
 vfctl (CLI) ── socket ┘           │            ├── libvirt ── QEMU/KVM ── VMs
                                   │            ├── load balancer ── entrypoints
                                 SQLite         └── nftables ── firewall of the VMs
```

- **The API first.** The contract is written by hand in `api/openapi.yaml`. The Go server and the client of the web interface are generated from it. The interface has no access of its own.
- **The core** (`internal/core`) holds the rules: names, quotas, rights, operations. It writes what is asked in SQLite, then the reconciler does it. What changes without VirtualFleet is reported, never corrected on its own.
- **The agent** (`internal/agent`) is what the core asks of a node. Today, it is in the same process; a remote node will be able to take its place.
- **The drivers** (`internal/driver`) talk to Docker and libvirt through their APIs, without running their commands.
- **The load balancer** (`internal/proxy`) receives the visitors. During an update, systemd keeps its ports open.
- **Nothing essential depends on VirtualFleet.** If it stops, the VMs and the containers go on; only the entrypoints fall silent.

Each important choice has its [decision](../adr/README.md), with its reasons and what was set aside (in French).

## The folders

| Path | Role |
| --- | --- |
| `cmd/vfctl` | Entry point, signals |
| `internal/cli` | Commands and exit codes |
| `api/openapi.yaml` | Contract of the public API, written by hand |
| `sdk` | SDKs for the API in five languages, written by `internal/sdkgen` |
| `internal/api` | HTTP API, `v1` is generated from the contract |
| `internal/mcp` | Tools of the AI agents (MCP protocol), which call the API |
| `internal/client` | Client of the API, through the socket or over HTTPS |
| `internal/core` | Business rules |
| `internal/catalog` | Apps of the catalog: a Compose file and a sheet each. `community` is written by `go run ./internal/catalog/convert`, never by hand |
| `internal/instance` | Common vocabulary: instance, state, errors |
| `internal/credentials` | Administration token and certificate, created at the first start |
| `internal/store` | State in SQLite (`/var/lib/virtualfleet/virtualfleet.db`), migrations |
| `internal/metrics` | History of the load (`/var/lib/virtualfleet/metrics.db`) |
| `internal/visits` | History of the visits (`/var/lib/virtualfleet/visits.db`) |
| `internal/places` | Country, city and provider of an address, from a base kept on the node (`/var/lib/virtualfleet/places`) |
| `internal/reconcile` | Runs the recorded operations, reports the drifts without correcting them |
| `internal/agent` | What the core asks of a node, and its local version |
| `internal/inside` | Script that prepares a VM to hold managed instances |
| `internal/vsock` | Connections from the node to its VMs, without a network |
| `internal/host` | Load of the machine itself, read in `/proc` |
| `internal/traffic` | Vocabulary of the traffic: protocols, algorithms, measures |
| `internal/proxy` | HTTP, TCP and UDP load balancer, health checks |
| `internal/firewall` | Firewall of the VMs, in an nftables table of its own |
| `internal/nodeupdate` | Update of VirtualFleet: the small root service that installs it or goes back, and what the server asks from it |
| `internal/roothelper` | What the root services share: one order on a socket, and files written at once |
| `internal/nodebridge` | Linux bridge of the node: the small root service that changes the network, and what the server asks from it |
| `internal/certs` | Certificates obtained with ACME, or given |
| `internal/backup` | Format of the backups: compression, encryption, reading and writing in a directory or an S3 storage |
| `internal/s3` | S3 client, reduced to what the backups need |
| `internal/sigv4` | Signature of the S3 and AWS requests |
| `internal/units` | Readable sizes, `512M` or `2G` |
| `internal/server` | Life cycle of the server, Unix socket and HTTPS |
| `internal/session` | Access over HTTPS: administration token or session of the browser |
| `internal/access` | Who calls, with which role |
| `internal/accounts` | Accounts, roles, passwords, two-factor authentication, invitations, API tokens |
| `internal/vault` | Encryption of the secrets of the database |
| `internal/web` | Serves the web interface, embedded in the program |
| `web` | Web interface in React and design system, client of the API |
| `internal/doctor` | What `vfctl doctor` checks |
| `internal/setup` | What `vfctl setup` installs and sets |
| `internal/systemd` | Keeps the ports open during a restart |
| `internal/driver` | What an engine must offer. `docker` and `libvirt` are its drivers |
| `internal/version` | Version and commit of the program |
| `packaging` | Debian package, service, `apt` repository |
| `test/integration` | Tests against real engines |
| `docs/adr` | [Architecture decisions](../adr/README.md), in French |

## Develop

You need Go 1.27 (the exact version is in `go.mod` and downloads itself), `make`, Node 22.12 or later and pnpm.

```sh
make web-build    # the interface, which the program embeds
make build        # bin/vfctl
make check        # everything that the continuous integration checks in a container
make generate     # after a change of api/openapi.yaml
bin/vfctl serve --socket /tmp/virtualfleet.sock --state-dir /tmp/virtualfleet --log-format text
```

For the interface ([ADR-0012](../adr/0012-interface-web-v1-react.md), [ADR-0013](../adr/0013-bibliotheques-de-l-interface.md)):

```sh
make web-deps                 # once, and after a change of the dependencies
make web-check                # format, types, examples and accessibility, catalog
make web-browsers             # the same tests in Firefox and in WebKit, the engine of Safari
make web-e2e                  # a few journeys in a browser, against a real server (Linux; VF_VMS=no without libvirt)
cd web && pnpm dev            # with the API of "vfctl serve" on the port 7443
cd web && pnpm storybook      # the catalog of the components, on http://localhost:6006
```

The tests open Chromium: `cd web && pnpm exec playwright install chromium-headless-shell` installs it.

`make test-integration` needs a Linux machine with Docker, libvirt and KVM. `make deb` makes the package, with `dpkg-deb`.

The commits follow [Conventional Commits](https://www.conventionalcommits.org/). See also [how to contribute](../../CONTRIBUTING.md).
