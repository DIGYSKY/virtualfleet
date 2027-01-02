# Documentation of VirtualFleet Core

[En français](../fr/README.md)

1. [Install, open the interface, update](installation.md)
2. [Instances](instances.md): create, change, group, adopt what already runs
3. [Networks, storage and traffic](network.md): firewall, entrypoints, replicas, domains
4. [Visits of a site](visits.md): pages seen, visitors, where they come from
5. [Apps](apps.md): from a Git repository, a Docker Compose file or the catalog
6. [Backups and snapshots](backups.md)
7. [Watch](monitoring.md): load, alerts, security, notifications
8. [Routines](routines.md): scripts at fixed times or when something happens
9. [Accounts, roles and access](accounts.md)
10. [AI agents](agents.md): what they do by themselves, what waits for your approval

The web interface has seven sections, always on the left: Home, Instances, Apps, Network, Data, Monitoring and Settings. Next to them, a list shows what the open section holds. "Create", at the top, offers everything that can be made. On a phone, the bar at the bottom leads to the home page, the instances, what needs attention, and the rest.

"Search", at the top of each page of the interface, finds everything that your role lets you see: instances, apps, projects, networks, ports, domains, volumes, images, backups, alerts, accounts, pages. It also finds a setting by its name, even one of an instance ("web memory"), opens its page and highlights it. It runs the actions that your role allows too. The activity and the audit log are searched on their own page, where the last answer leads. A secret is found by its name, never by its value. The shortcut: Ctrl + K, or Cmd + K on a Mac.

References: [every command](../cli.md), [the API](api.md), [the SDKs](sdk.md), [the architecture](architecture.md), [the decisions](../adr/README.md) (in French), [contributing](../../CONTRIBUTING.md), [security](../../SECURITY.md).
