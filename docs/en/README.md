# Documentation of VirtualFleet Core

[En français](../fr/README.md)

1. [Install, open the interface, update](installation.md)
2. [Instances](instances.md): create, change, group, adopt what already runs
3. [Networks, storage and traffic](network.md): firewall, entrypoints, replicas, domains
4. [Apps](apps.md): from a Git repository, a Docker Compose file or the catalog
5. [Backups and snapshots](backups.md)
6. [Watch](monitoring.md): load, alerts, notifications
7. [Routines](routines.md): scripts at fixed times or when something happens
8. [Accounts, roles and access](accounts.md)

The web interface has seven sections, always on the left: Home, Instances, Apps, Network, Data, Monitoring and Settings. Next to them, a list shows what the open section holds. "Create", at the top, offers everything that can be made. On a phone, the bar at the bottom leads to the home page, the instances, what needs attention, and the rest.

"Search", at the top of each page of the interface, finds an instance, an app, a network or a page, and runs the actions that your role allows. The shortcut: Ctrl + K, or Cmd + K on a Mac.

References: [every command](../cli.md), [the API](api.md), [the SDKs](sdk.md), [the architecture](architecture.md), [the decisions](../adr/README.md) (in French), [contributing](../../CONTRIBUTING.md), [security](../../SECURITY.md).
