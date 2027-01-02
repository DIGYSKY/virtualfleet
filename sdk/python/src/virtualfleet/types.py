# Written by "make generate" from api/openapi.yaml. Do not edit.
"""What the API takes and gives. These are plain dictionaries: the types only help an editor."""

from __future__ import annotations

from typing import Any, Literal, NotRequired, TypeAlias, TypedDict

Role: TypeAlias = Literal["viewer", "operator", "admin"]
# `account`: a person. `token`: an API token. `admin_token`: the
# administration token of the node. `local`: the socket of the node, with
# the name of the system account. `routine`: a script, with the name of its
# routine. `virtualfleet`: VirtualFleet itself. `anonymous`: someone who has not
# logged in. `agent`: an AI agent, with the name of its token.
ActorKind: TypeAlias = Literal["account", "token", "agent", "admin_token", "local", "routine", "virtualfleet", "anonymous"]
# `waiting`: nobody has answered. `running`: accepted, and being done. `done`:
# the server took it, and `operation` goes on by itself. `failed`: the server
# refused it, as `error` says. `expired`: nobody answered in 24 hours.
# `outdated`: things changed since, so nothing was done.
ApprovalStatus: TypeAlias = Literal["waiting", "running", "done", "failed", "refused", "expired", "outdated"]
# `running`: the operation has not ended. `refused`: the role does not allow
# it, or the login is wrong. `failed`: it could not be done.
AuditResult: TypeAlias = Literal["done", "running", "refused", "failed"]
InstanceType: TypeAlias = Literal["vm", "ctr"]
# `managed`: created by VirtualFleet. `external`: read-only. `orphan`: carries
# VirtualFleet's marker but is unknown to its state, so it is read-only too.
Ownership: TypeAlias = Literal["managed", "external", "orphan"]
# `absent`: known to VirtualFleet but missing from the engine. `unknown`: the
# engine does not answer.
InstanceState: TypeAlias = Literal["creating", "running", "paused", "restarting", "stopping", "stopped", "failed", "absent", "unknown"]
Engine: TypeAlias = Literal["docker", "libvirt"]
# Engines that did not answer. The list is then incomplete. One that is not installed is only there when an instance needs it.
Warnings: TypeAlias = list[str]
# `screen` is what a VM displays, `serial` the text console of a VM and
# `shell` a new terminal in a container.
ConsoleMode: TypeAlias = Literal["screen", "serial", "shell"]
# What happens to what comes in to a port that no rule names. `partly`: it
# depends on who comes, or cannot be told. Absent when the node has no such
# address.
FirewallVerdict: TypeAlias = Literal["open", "closed", "partly"]
# From where something can be reached. `node`: only from the node and its
# instances. `local`: from the local network or a VPN. `internet`: from everywhere.
SecurityZone: TypeAlias = Literal["node", "local", "internet"]
# `stopped`: an instance stopped without having been asked to, `health`: its
# health check fails, `drift`: it is no longer as asked, `storage`: a storage
# is almost full, `memory`: the node lacks memory, `operation`: the last one of
# an instance failed, `certificate`: it is refused, or expires soon,
# `entrypoint`: no instance answers behind it, or it cannot listen,
# `deployment`: the last version of an app did not go online,
# `repository`: the one of an app cannot be read, `version`: a new one waits
# for someone, `script`: one failed in a new VM, `routine`: its last execution
# failed, `subdomain`: its
# records cannot be changed, or were changed at the provider,
# `firewall`: it does not protect the VMs that ask for it, `backup`: the
# last one failed, one is damaged, or a schedule cannot run, `channel`:
# the notifications no longer go through it, `suggestion`: the
# Dockerfile of an app asks for settings that it does not have,
# `connections`: a PostgreSQL of the catalog has almost all those that it
# accepts, `image`: containers do not run the latest version of their
# images. There is one for all of them. `security`: something serious exposes
# the node. There is one too. `approval`: an AI agent asks for
# something, and waits for a person.
AlertKind: TypeAlias = Literal["stopped", "health", "drift", "storage", "memory", "operation", "certificate", "entrypoint", "deployment", "repository", "version", "script", "routine", "subdomain", "firewall", "backup", "channel", "suggestion", "connections", "image", "approval", "security"]
# Cores in use. Absent until there are two measures to compare.
CpuLoad: TypeAlias = float
HistoryPeriod: TypeAlias = Literal["1h", "24h", "30d", "1y", "all"]
# `conn` counts the requests in progress or waiting, `cpu` and `mem` are in
# percent of the limit of the instance, or of the node without one. `out`
# and `in` are what is sent to the clients and received from them, in
# Mbit/s. `lat` is what 95 % of the requests do not exceed, in ms.
Measure: TypeAlias = Literal["conn", "cpu", "mem", "out", "in", "lat"]
EntrypointProtocol: TypeAlias = Literal["https", "http", "tcp", "udp"]
# `sticky` keeps a client on the same instance, thanks to a cookie, or to
# its address in TCP and UDP. It is the default in UDP, and `least-conn` elsewhere.
BalancingAlgorithm: TypeAlias = Literal["least-conn", "round-robin", "weighted", "sticky"]
# What happens to the requests when every instance is full.
Overflow: TypeAlias = Literal["queue", "reject"]
VisitSpan: TypeAlias = Literal["7d", "30d", "90d", "12mo", "all"]
OperationAction: TypeAlias = Literal["create", "start", "stop", "restart", "delete", "change", "clone", "restore", "adopt", "settle", "release", "backup", "recover", "snapshot", "revert", "drop-snapshot"]
# `nat` reaches the Internet through the node. `isolated` does not: its
# instances only reach each other. On a `bridge`, each instance has an
# address of the local network.
NetworkKind: TypeAlias = Literal["nat", "isolated", "bridge"]
# `deny` stops without an answer, `reject` with one. `limit` allows, unless an address comes back more than 6 times in 30 seconds.
FirewallAction: TypeAlias = Literal["allow", "deny", "reject", "limit"]
# `in`: to the node, or to the port that a container publishes. `out`: from the node. `forward`: through the node, to another machine.
FirewallDirection: TypeAlias = Literal["in", "out", "forward"]
FirewallFamily: TypeAlias = Literal["ipv4", "ipv6"]
VolumeKind: TypeAlias = Literal["volume", "disk", "iso", "image"]
# How a running instance is copied. `pause`: frozen for the time of a copy for a
# container, for an instant for a VM. `stop`: stopped, for the cleanest copy. `live`:
# nothing stops, and a file that changes meanwhile may be damaged in the copy.
BackupMode: TypeAlias = Literal["pause", "stop", "live"]
# `mariadb` stands for MySQL too.
DatabaseEngine: TypeAlias = Literal["postgresql", "mariadb"]
# `lost`: libvirt no longer has it. `unknown`: libvirt does not answer.
SnapshotStatus: TypeAlias = Literal["ready", "busy", "lost", "unknown"]
Weekday: TypeAlias = Literal["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"]
# What the script may do with `vfctl`, which it finds in its own container. `viewer`:
# read. `operator`: also start, stop, save and deploy, but neither create, nor
# delete, nor read a secret. Nothing at all when absent.
RoutineRole: TypeAlias = Literal["viewer", "operator"]
RoutineEvent: TypeAlias = Literal["alert_opened", "alert_ended", "deployment_succeeded", "deployment_failed", "backup_succeeded", "backup_failed"]
DnsProvider: TypeAlias = Literal["ovh", "cloudflare", "godaddy", "hostinger", "ionos", "hetzner", "gandi", "infomaniak", "scaleway", "route53", "google", "azure", "digitalocean"]
# The part of OVH that has the account. The other providers have none.
DnsRegion: TypeAlias = Literal["eu", "ca"]
# Addresses, or `ipv4` and `ipv6` for those of the node on the Internet, which VirtualFleet follows.
LeadsTo: TypeAlias = list[str]
ForgeKind: TypeAlias = Literal["github", "gitea", "gitlab"]
ChannelType: TypeAlias = Literal["webhook", "discord", "email", "ntfy", "telegram", "slack"]
Language: TypeAlias = Literal["en", "fr"]
# What makes a new version: a `commit` on the branch, a new `tag`, a `release`
# published on the forge, or only a person with `manual`.
Trigger: TypeAlias = Literal["commit", "tag", "release", "manual"]
# `port`: the one that the program listens on, `argument`: of the build,
# `variable`: of the container, `volume`: that it keeps data in.
SuggestionKind: TypeAlias = Literal["port", "argument", "variable", "volume"]
# What reaches out of a container: every power on the node, its paths, the socket
# of Docker, its network, its devices, capabilities of Linux, or the ports of the
# node. Without `node_ports` a version is deployed all the same, and its ports
# stay inside.
Right: TypeAlias = Literal["privileged", "host_paths", "docker_socket", "host_network", "devices", "capabilities", "node_ports"]
# What the files of Compose of a project may ask for. A version that asks for
# more fails, with what it lacks in `missing`.
Rights: TypeAlias = list[Right]
AppHealth: TypeAlias = Literal["starting", "healthy", "unhealthy"]
PreviewKind: TypeAlias = Literal["pull", "branch", "tag", "commit"]
# What the database of a preview begins with. `empty`: nothing. `production`: a copy
# of the data of the app, that whoever pushes a branch can then read. `staging`: all the
# previews share the data of another app, which stay. `staging-copy`: each one has a
# copy of them. `script`: what an SQL script of the repository puts there.
PreviewDatabaseMode: TypeAlias = Literal["empty", "production", "staging", "staging-copy", "script"]
# What someone may do with the whole database, the tables to come included: read,
# also write, or also change the tables themselves.
DatabaseProfile: TypeAlias = Literal["none", "read", "write", "owner"]
# `previous` was online, `skipped` waited until a later one took its place.
ReleaseStatus: TypeAlias = Literal["waiting", "building", "deploying", "live", "previous", "failed", "skipped", "canceled"]


class Actor(TypedDict):
    kind: ActorKind
    # Of the account, the token or the system account.
    name: NotRequired[str]


class Access(TypedDict):
    # The name of the node.
    node: str
    # There is no account yet: `setUp` creates the first one.
    setup: bool
    # This address is open to the Internet: an account needs the double
    # authentication, and neither the administration token nor an invitation
    # works. The name of the node is empty.
    outside: NotRequired[bool]


class Setup(TypedDict):
    code: str
    name: str
    password: str


class SetupCode(TypedDict):
    code: str


class SessionOpen(TypedDict):
    """Either an account with its password, or the administration token."""

    account: NotRequired[str]
    password: NotRequired[str]
    # From the authenticator app, or a recovery code.
    code: NotRequired[str]
    token: NotRequired[str]


class Session(TypedDict):
    actor: Actor
    role: Role
    # Absent when the caller has no session but a token, or uses the local socket.
    expires_at: NotRequired[str]
    # The double authentication of the account is on.
    totp: NotRequired[bool]
    # The recovery codes that are left.
    recovery_codes: NotRequired[int]
    agent: NotRequired[AgentLimits]


class AgentLimits(TypedDict):
    """Only for an AI agent. What it also needs the approval of a person for, besides
    creating, changing and deleting.
    """

    # To deploy, to go back to a version and to start a preview.
    ask_to_deploy: bool
    # To start, stop and restart, to take an instance out of the traffic or put it back, and to cancel.
    ask_to_operate: bool


class PasswordChange(TypedDict):
    current: str
    new: str


class PasswordProof(TypedDict):
    password: str


class TotpKey(TypedDict):
    # To type in the app.
    key: str
    # The same key as an otpauth:// address, for a QR code.
    uri: str


class TotpCode(TypedDict):
    code: str


class RecoveryCodes(TypedDict):
    # Each one replaces a code of the app once.
    codes: list[str]


class Account(TypedDict):
    name: str
    role: Role
    # `invited`: no password yet. `expired`: the invitation was not accepted in time.
    state: Literal["active", "invited", "expired"]
    # The double authentication is on.
    totp: bool
    created_at: str
    last_login_at: NotRequired[str]
    # The end of the invitation that waits for an answer.
    invited_until: NotRequired[str]


class AccountList(TypedDict):
    items: list[Account]


class AccountCreate(TypedDict):
    # Lowercase letters, digits and hyphens, 31 at most. Starts with a letter.
    name: str
    role: Role


class AccountChange(TypedDict):
    role: Role


class Invitation(TypedDict):
    account: Account
    token: str
    # The page of the web interface where it is accepted.
    path: str
    expires_at: str


class InvitationToken(TypedDict):
    token: str


class Invited(TypedDict):
    name: str
    role: Role
    expires_at: str


class InvitationAccept(TypedDict):
    token: str
    password: str


class Token(TypedDict):
    name: str
    role: Role
    # It is for an AI agent, which needs the approval of a person for most changes.
    agent: NotRequired[bool]
    # This agent also needs one to deploy.
    ask_to_deploy: NotRequired[bool]
    # This agent also needs one to start, stop and restart.
    ask_to_operate: NotRequired[bool]
    # The account that created it. Absent when it was created on the node itself.
    owner: NotRequired[str]
    created_at: str
    # Absent when it never expires.
    expires_at: NotRequired[str]
    # To the minute.
    last_used_at: NotRequired[str]


class TokenList(TypedDict):
    items: list[Token]


class TokenCreate(TypedDict):
    # As for an account.
    name: str
    role: Role
    # How long it works. 90 by default, 0 for a token that never expires.
    days: NotRequired[int]
    # For an AI agent. Whatever its role, it only reads, starts, stops, restarts
    # and deploys by itself. As an administrator, it may also ask for the rest.
    agent: NotRequired[bool]
    # With `agent`: it also asks before it deploys.
    ask_to_deploy: NotRequired[bool]
    # With `agent`: it also asks before it starts, stops or restarts, takes an
    # instance out of the traffic or puts it back, and cancels a deployment or a
    # routine.
    ask_to_operate: NotRequired[bool]


class TokenCreated(TypedDict):
    token: Token
    secret: str


class Approval(TypedDict):
    """Something that an AI agent asks for, and that a person accepts or refuses."""

    id: str
    # The name of its token.
    agent: str
    # The operationId of the request.
    action: str
    # What it is about, as in the audit log.
    target: NotRequired[str]
    method: str
    # With its parameters, from the root of the API.
    path: str
    # What the request holds, all of it. An agent cannot give a password, nor another secret.
    body: NotRequired[dict[str, Any]]
    plan: Plan
    status: ApprovalStatus
    created_at: str
    expires_at: str
    decided_at: NotRequired[str]
    decided_by: NotRequired[Actor]
    # Why it was refused.
    reason: NotRequired[str]
    # The operation that it started.
    operation: NotRequired[str]
    # Why it failed.
    error: NotRequired[str]


class ApprovalList(TypedDict):
    items: list[Approval]


class ApprovalRefusal(TypedDict):
    # The agent reads it.
    reason: NotRequired[str]


class AuditEntry(TypedDict):
    id: int
    time: str
    actor: Actor
    role: NotRequired[Role]
    # The operationId of the request, or `closeConsole`. `askApproval` when an AI agent had to ask for it.
    action: str
    # What it was about: an instance, an entrypoint, an account...
    target: NotRequired[str]
    result: AuditResult
    # Why it was refused or failed, as the code of an Error.
    code: NotRequired[str]
    message: NotRequired[str]
    # The operation that it started.
    operation: NotRequired[str]
    via: Literal["web", "cli", "api", "socket"]
    # The IP address of the caller.
    address: NotRequired[str]
    # The parameters that matter. Never a secret.
    details: NotRequired[dict[str, str]]


class AuditList(TypedDict):
    items: list[AuditEntry]
    # What to give as `before` for the next page. Absent on the last one.
    next: NotRequired[int]
    # How many entries fit the filters, `result` aside.
    total: int
    # How many of them were refused.
    refused: int
    # Everyone that the log knows.
    actors: list[Actor]


class Node(TypedDict):
    name: str
    # Its private address, in IPv4, on its way to the Internet. Absent when it has none.
    address: NotRequired[str]
    version: str
    engines: list[EngineStatus]


class EngineStatus(TypedDict):
    engine: Engine
    available: bool
    # False on a node that has no such engine: nothing is wrong, unless it has instances for it.
    installed: bool
    version: NotRequired[str]
    error: NotRequired[str]


class Instance(TypedDict):
    name: str
    type: InstanceType
    ownership: Ownership
    state: InstanceState
    # Empty for an external instance.
    group: str
    # VirtualFleet's identifier.
    id: NotRequired[str]
    engine_id: NotRequired[str]
    # Docker Compose project.
    project: NotRequired[str]
    image: NotRequired[str]
    # 0 means no limit.
    vcpu: NotRequired[float]
    # 0 means no limit.
    memory: NotRequired[int]
    addresses: NotRequired[list[str]]
    ports: NotRequired[list[Port]]
    # How the real state and settings differ from the wanted ones. Never corrected on
    # its own. It only counts the environment variables, which may be secret.
    drift: NotRequired[str]
    # Absent without a health check.
    health: NotRequired[Literal["starting", "healthy", "unhealthy"]]
    created_at: NotRequired[str]
    # The instance that this one is a replica of, if any.
    origin: NotRequired[str]
    # The container whose network this one uses, if any.
    holder: NotRequired[str]
    # The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt.
    parent: NotRequired[str]
    # The types of the instances that VirtualFleet can create inside it.
    inside: NotRequired[list[InstanceType]]
    description: NotRequired[str]
    tags: NotRequired[list[str]]
    # It cannot be deleted.
    protected: NotRequired[bool]
    # Some of its settings wait for its next start.
    pending: NotRequired[bool]
    # The database of this container, that nothing exports before its backups yet.
    # Give it to `backup_export`, or `none` to refuse.
    exportable: NotRequired[DatabaseEngine]


class InstanceList(TypedDict):
    items: list[Instance]
    warnings: NotRequired[Warnings]


class InstanceDetail(TypedDict):
    name: str
    type: InstanceType
    ownership: Ownership
    state: InstanceState
    # Empty for an external instance.
    group: str
    # VirtualFleet's identifier.
    id: NotRequired[str]
    engine_id: NotRequired[str]
    # Docker Compose project.
    project: NotRequired[str]
    image: NotRequired[str]
    # 0 means no limit.
    vcpu: NotRequired[float]
    # 0 means no limit.
    memory: NotRequired[int]
    addresses: NotRequired[list[str]]
    ports: NotRequired[list[Port]]
    # How the real state and settings differ from the wanted ones. Never corrected on
    # its own. It only counts the environment variables, which may be secret.
    drift: NotRequired[str]
    # Absent without a health check.
    health: NotRequired[Literal["starting", "healthy", "unhealthy"]]
    created_at: NotRequired[str]
    # The instance that this one is a replica of, if any.
    origin: NotRequired[str]
    # The container whose network this one uses, if any.
    holder: NotRequired[str]
    # The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt.
    parent: NotRequired[str]
    # The types of the instances that VirtualFleet can create inside it.
    inside: NotRequired[list[InstanceType]]
    description: NotRequired[str]
    tags: NotRequired[list[str]]
    # It cannot be deleted.
    protected: NotRequired[bool]
    # Some of its settings wait for its next start.
    pending: NotRequired[bool]
    # The database of this container, that nothing exports before its backups yet.
    # Give it to `backup_export`, or `none` to refuse.
    exportable: NotRequired[DatabaseEngine]
    wanted_state: NotRequired[InstanceState]
    # What VirtualFleet was asked for. Only for an administrator, since it may hold secrets.
    settings: NotRequired[InstanceSettings]
    started_at: NotRequired[str]
    restart: NotRequired[str]
    # How many times the restart policy has started the container again.
    restarts: NotRequired[int]
    last_exit: NotRequired[Exit]
    networks: NotRequired[list[Attachment]]
    volumes: NotRequired[list[Mount]]
    usage: NotRequired[Usage]
    # The account of a VM, or the one that runs the program of a
    # container. Absent when it is not known, or root in a container.
    user: NotRequired[str]
    # The engines that it runs, for VirtualFleet to manage the instances inside it.
    engines: NotRequired[list[InnerEngine]]
    # Whether the account of a VM has a password: without one, its consoles let nobody in. Absent when VirtualFleet
    # did not make this account, as in a VM that was adopted or that started from an ISO.
    password_login: NotRequired[bool]
    # Whether the QEMU guest agent answers in a VM that runs. `none`: the
    # VM has no channel for it. Without it, the access cannot change.
    guest_agent: NotRequired[Literal["ready", "silent", "none"]]
    # The consoles that the caller can open when it runs. An instance
    # that VirtualFleet does not manage has none.
    consoles: NotRequired[list[ConsoleMode]]
    # The scripts that it was created with, in order.
    scripts: NotRequired[list[ScriptRun]]
    # Latest operations, most recent first.
    operations: NotRequired[list[Operation]]
    # Latest engine events since the server started, most recent first.
    events: NotRequired[list[Event]]


class InnerEngine(TypedDict):
    type: InstanceType
    engine: Engine
    # `off` when the instance is stopped, `failed` when its engine does not
    # answer. A VM that did not get what it needs when it was created must
    # run the script of `GET /instances/{name}/setup` once.
    state: Literal["ready", "off", "failed"]
    error: NotRequired[str]


class Image(TypedDict):
    # What `image` takes at the creation.
    name: str
    # VM only: the name of the system.
    title: NotRequired[str]
    # Written by the author of the image.
    description: NotRequired[str]
    # Containers only: an official image of Docker Hub.
    official: NotRequired[bool]
    # VM only: the account that the image creates by itself.
    user: NotRequired[str]


class ImageList(TypedDict):
    items: list[Image]


class Exit(TypedDict):
    """How the program of a container ended. Absent while it runs, and for a VM."""

    # 0 when the program ended without an error.
    code: int
    out_of_memory: NotRequired[bool]
    at: str


class LogLine(TypedDict):
    # Absent for a VM.
    time: NotRequired[str]
    source: Literal["stdout", "stderr"]
    # May hold terminal escape sequences. Cut after 16 KiB.
    text: str


class LogList(TypedDict):
    items: list[LogLine]


class Attachment(TypedDict):
    name: str
    address: NotRequired[str]
    mac: NotRequired[str]
    # VM only. The address that the network keeps for this card. It may only take it at its next start.
    reserved: NotRequired[str]
    # VM only. The address that its system was given when it was created.
    fixed: NotRequired[str]


class Usage(TypedDict):
    # CPU time used since the start.
    cpu_seconds: NotRequired[float]
    memory: NotRequired[int]
    # Space taken by the disks of a VM.
    disk: NotRequired[int]


class Security(TypedDict):
    # When the ports and the firewalls were read.
    checked_at: str
    # The programs are not known: the service that looks as root is not installed.
    nameless: bool
    # Why the node could not be looked at. Its ports are then missing.
    problem: NotRequired[str]
    # Those of the node that the whole Internet may reach.
    public_addresses: list[str]
    firewall: NodeFirewall
    # Why the firewall of the VMs does not work. Absent when it does.
    vm_firewall_problem: NotRequired[str]
    # What answers on the node, from the most exposed.
    ports: list[ExposedPort]
    networks: list[ExposedNetwork]
    vms: list[GuardedVM]
    # What should be corrected, from the worst. Those that are accepted come last.
    points: list[SecurityPoint]
    warnings: NotRequired[list[str]]


class NodeFirewall(TypedDict):
    # The program that holds the rules, such as `ufw`, `firewalld`, `nftables` or `iptables`. Absent when there is none.
    manager: NotRequired[str]
    ipv4: NotRequired[FirewallVerdict]
    ipv6: NotRequired[FirewallVerdict]
    # Why its rules cannot be read.
    problem: NotRequired[str]


class ExposedPort(TypedDict):
    protocol: Literal["tcp", "udp"]
    port: int
    # Where it answers. `0.0.0.0` and `::` are all the addresses of the node.
    addresses: list[str]
    # The only interface where it answers, when there is one.
    link: NotRequired[str]
    # Absent when it is not known.
    program: NotRequired[str]
    # The service of systemd that runs it.
    unit: NotRequired[str]
    # The container that answers.
    instance: NotRequired[str]
    # The one that answers, such as `PostgreSQL`.
    database: NotRequired[str]
    # Those on this port.
    entrypoints: NotRequired[list[str]]
    # The web interface of VirtualFleet answers on it.
    interface: NotRequired[bool]
    zone: SecurityZone
    # Not everybody of the zone may reach it, or it is not sure.
    partly: NotRequired[bool]
    # A firewall closes it to others, who could reach it otherwise.
    filtered: NotRequired[bool]


class ExposedNetwork(TypedDict):
    name: str
    engine: Engine
    kind: NotRequired[NetworkKind]
    # Its instances may be reached without going through the node.
    direct: bool


class GuardedVM(TypedDict):
    name: str
    managed: bool
    # The firewall of VirtualFleet refuses what comes in.
    guarded: bool
    # The ports that it lets in.
    open: NotRequired[list[str]]
    # The networks where others reach it without going through the node.
    direct: list[str]


class SecurityPoint(TypedDict):
    """Something to correct. Only what suits its kind is present."""

    # It stays the same as long as the point is about the same thing.
    id: str
    # `database_exposed`: others than the node reach it. `docker_exposed`: others
    # may give orders to Docker. `vm_unguarded`: every port of a VM can be
    # reached. `container_control`: it has as much power as the root of the
    # node. `entrypoint_plain`: it is public, without HTTPS.
    # `admin_without_totp`: an administrator has no double authentication.
    # `token_endless`: a token of an administrator never ends.
    # `update_available`: of VirtualFleet. `images_behind`: containers do not run
    # the latest version of their images. `node_unfiltered`: the node has a
    # public address and no firewall.
    kind: Literal["database_exposed", "docker_exposed", "vm_unguarded", "container_control", "entrypoint_plain", "admin_without_totp", "token_endless", "update_available", "images_behind", "node_unfiltered"]
    severity: Literal["high", "medium", "low"]
    instance: NotRequired[str]
    type: NotRequired[InstanceType]
    entrypoint: NotRequired[str]
    account: NotRequired[str]
    token: NotRequired[str]
    # That answers, when it is not in an instance.
    program: NotRequired[str]
    database: NotRequired[str]
    # Such as `5432/tcp`.
    ports: NotRequired[list[str]]
    zone: NotRequired[SecurityZone]
    # Not everybody of the zone, or it is not sure.
    partly: NotRequired[bool]
    networks: NotRequired[list[str]]
    # `docker`: it has the socket of Docker.
    power: NotRequired[Literal["privileged", "docker"]]
    # The one that can be installed.
    version: NotRequired[str]
    images: NotRequired[list[str]]
    accepted: NotRequired[RiskAcceptance]


class RiskAcceptance(TypedDict):
    reason: str
    by: Actor
    at: str
    # False once the situation changed: the point is to correct again.
    current: bool


class Alert(TypedDict):
    """Something that deserves a look. Only what suits its kind is present."""

    id: str
    kind: AlertKind
    since: str
    seen_at: NotRequired[str]
    instance: NotRequired[str]
    type: NotRequired[InstanceType]
    storage: NotRequired[str]
    # Why the instance stopped. Absent when nothing tells.
    reason: NotRequired[Literal["out_of_memory", "error", "crash"]]
    exit_code: NotRequired[int]
    # The instance came back by itself.
    restarted: NotRequired[bool]
    # Time of the last stop.
    last_at: NotRequired[str]
    drift: NotRequired[str]
    # Of notifications.
    channel: NotRequired[str]
    # Absent from an alert of kind `certificate` or `entrypoint` when it is about the web interface.
    entrypoint: NotRequired[str]
    action: NotRequired[OperationAction]
    # What went wrong.
    error: NotRequired[str]
    # Of a certificate. Absent when there is none.
    expires_at: NotRequired[str]
    percent: NotRequired[int]
    threshold: NotRequired[int]
    app: NotRequired[str]
    script: NotRequired[str]
    routine: NotRequired[str]
    # The number of the one that failed.
    execution: NotRequired[int]
    # Of the backups. Alone, it is the schedule that cannot run.
    schedule: NotRequired[str]
    # Where the backup was going.
    destination: NotRequired[str]
    # The version that failed.
    release: NotRequired[int]
    # Of a subdomain.
    host: NotRequired[str]
    # The serious ones of the security, each with its kind, a space, then what it is
    # about. Only administrators have them.
    points: NotRequired[list[str]]
    # The storage is about to be full, there is no valid certificate, or a database is about to refuse connections.
    critical: NotRequired[bool]
    # Connections of the database.
    used: NotRequired[int]
    # Connections that the database accepts.
    limit: NotRequired[int]
    # Of a backup that ended well: only the export before it failed.
    export: NotRequired[bool]
    # Of a backup that ended well: a copy restored from it does not start.
    trial: NotRequired[bool]
    # PgBouncer already shares the connections of the database.
    pooled: NotRequired[bool]
    # The images that have a newer version.
    images: NotRequired[list[str]]
    # The containers that do not run it.
    containers: NotRequired[list[str]]
    # The AI agent that asks for something.
    agent: NotRequired[str]
    # The ID of what it asks for.
    approval: NotRequired[str]
    # The operationId of what it asks for.
    request: NotRequired[str]
    # What this is about.
    target: NotRequired[str]


class AlertList(TypedDict):
    items: list[Alert]


class Settings(TypedDict):
    alerts: AlertSettings
    # How long the load is remembered.
    history_days: int
    # How long a console stays open when nobody uses it.
    console_idle_minutes: int
    # Look for a new version of VirtualFleet every day.
    check_updates: bool
    # In bytes, the room that what the builds of VirtualFleet left may take on the
    # node and in the VM of each project: 0 for no limit. After a build, the oldest
    # steps beyond it are deleted.
    build_cache_limit: int
    # How long the visits of the entrypoints are kept.
    visits_months: int
    # In bytes, the room that the visits may take: the oldest days then go first.
    visits_limit: int
    # Tell the country, the city and the Internet provider of the visitors. The node
    # downloads the base of DB-IP each month, as soon as an entrypoint counts its
    # visits. No address leaves the node.
    visits_places: bool
    interface: InterfaceAccess
    heartbeat: Heartbeat


class AlertSettings(TypedDict):
    storage_percent: int
    # Of the node.
    memory_percent: int
    # How long the memory must stay above.
    memory_minutes: int
    # Of those that a PostgreSQL of the catalog accepts.
    connections_percent: int
    # Tell when an instance stops unexpectedly.
    stopped: bool
    # Tell when a health check fails.
    health: bool
    # Tell when an instance is no longer as asked.
    drift: bool
    # Tell when an operation fails.
    operation: bool
    # Tell when a certificate is refused or expires soon.
    certificate: bool
    # Tell when no instance answers behind an entrypoint.
    entrypoint: bool
    # Tell when a backup fails or is damaged.
    backup: bool
    # Tell when a container does not run the latest version of its
    # image. While it is on, the registries are asked once a day.
    image: bool
    # Tell when something serious exposes the node.
    security: bool


class Heartbeat(TypedDict):
    """The sign of life that the node sends to a monitor outside of it, which tells when it
    stops. Nothing about the node goes with it.
    """

    # Of the address that is called: empty when there is none. The address itself is a secret, and never comes out.
    host: str
    every_minutes: int
    # Of the last call that went through.
    sent_at: NotRequired[str]
    # Why the last call did not go through.
    error: NotRequired[str]
    failing_since: NotRequired[str]


class Updates(TypedDict):
    # The one that runs, such as v1.0.1.
    version: str
    commit: str
    # False for a version built by hand. It has the name of its commit, and cannot be compared with those that are published.
    published: bool
    # The last one that was published, such as 1.0.1. Absent until a look succeeds.
    latest: NotRequired[str]
    # Whether the last one that was published is newer than the one that runs.
    available: bool
    # Whether apt follows the repository of VirtualFleet on this node.
    repository: bool
    # Whether the node looks for a new version every day.
    automatic: bool
    # When the last version was read.
    checked_at: NotRequired[str]
    # Why the last look failed.
    error: NotRequired[str]
    # Whether this node can install a new version by itself. It takes the package and systemd.
    installable: bool
    attempt: NotRequired[UpdateAttempt]


# The update that goes on, or the last one as long as it is news.
UpdateAttempt = TypedDict(
    "UpdateAttempt",
    {
        "from": "str",
        "to": "str",
        # `installing` lasts until the new version answers, and the server is away for a
        # part of it. `failed` means that nothing has changed, `returned` that the old
        # version is back, and `broken` that someone has to look at the node.
        "phase": "Literal['downloading', 'installing', 'returning', 'done', 'failed', 'returned', 'broken']",
        # Why it did not succeed. `silent`: the new version did not answer in time. `replaced`: someone installed another version meanwhile.
        "cause": "NotRequired[Literal['download', 'prepare', 'install', 'silent', 'interrupted', 'replaced']]",
        # What the node says about it, for the administrators only.
        "message": "NotRequired[str]",
        "started_at": "str",
        "ended_at": "NotRequired[str]",
    },
)


class UpdateInstall(TypedDict):
    # The last one that was published, such as 1.3.1: it must still be the last one.
    version: str
    # The one of the account. A dry run does not need it.
    password: NotRequired[str]
    # Of the authenticator app, or a recovery code. Only with the double authentication.
    code: NotRequired[str]


class Sharing(TypedDict):
    # Undecided until an administrator answers, and again if more is sent than what was agreed to.
    statistics: Literal["undecided", "on", "off"]
    # Whether the errors of VirtualFleet itself are sent without asking.
    errors: bool
    # Whether it is time to ask about the statistics: nobody answered, and the node has been in use for a week.
    ask: bool
    # False for a version built by hand. It sends nothing.
    published: bool
    # Who receives them.
    site: str
    report: StatisticsReport
    problem: ProblemReport
    # When the last statistics left.
    sent_at: NotRequired[str]
    # Why the last statistics did not leave.
    error: NotRequired[str]
    # How many nodes sent theirs in the last full week. Absent when they are too few to tell, or not known yet.
    installations: NotRequired[int]


class SharingChange(TypedDict):
    statistics: NotRequired[bool]
    errors: NotRequired[bool]


class StatisticsReport(TypedDict):
    """All that the weekly statistics hold. No identifier, no name, no address."""

    format: int
    version: str
    # Such as debian 13, or other for a rare one.
    system: str
    architecture: str
    # A range: 0, 1-5, 6-20 or 20+.
    vms: str
    containers: str
    apps: str
    # Those in use, among git, catalog, backups, groups, routines and internet.
    features: list[str]
    # Whether this node never sent any.
    first: bool


class ProblemReport(TypedDict):
    """All that an error holds when it is sent without anyone reading it. No message, no line of the log."""

    format: int
    version: str
    system: str
    architecture: str
    # One of a fixed list, such as nil-pointer.
    kind: str
    # Places in the code of VirtualFleet, or the operation that failed.
    where: list[str]


class ReportDraft(TypedDict):
    version: str
    system: str
    architecture: str
    details: str


class Report(TypedDict):
    # What happened.
    message: str
    # Those of the draft, as you changed them.
    details: NotRequired[str]
    # To get an answer. The project uses it for nothing else.
    email: NotRequired[str]
    language: NotRequired[Literal["fr", "en"]]


class InterfaceAccess(TypedDict):
    """The domain of the web interface and of this API, on port 443, next to the
    entrypoints. The address given to `vfctl serve` always works as well, with
    the certificate that VirtualFleet signed.
    """

    # Empty when there is none.
    host: str
    # `auto`: from an authority, `own`: given by the user, `virtualfleet`: signed by VirtualFleet, so that browsers warn.
    source: Literal["auto", "own", "virtualfleet"]
    # Why the interface does not answer on its domain.
    problem: NotRequired[str]
    certificate: NotRequired[EntrypointCertificate]
    # Who issues the automatic certificates.
    authority: NotRequired[str]
    # Whether the Internet may use this domain. It then asks everyone for the
    # double authentication, and refuses the administration token, the
    # invitations and the creation of the first account. Else, it only
    # answers the local network.
    open: bool
    reach: NotRequired[EntrypointReach]


class SettingsChange(TypedDict):
    """What is absent does not change."""

    alerts: NotRequired[AlertSettingsChange]
    history_days: NotRequired[int]
    console_idle_minutes: NotRequired[int]
    check_updates: NotRequired[bool]
    build_cache_limit: NotRequired[int]
    visits_months: NotRequired[int]
    visits_limit: NotRequired[int]
    visits_places: NotRequired[bool]
    # The sign of life. A new address is kept once a first call went through.
    heartbeat: NotRequired[HeartbeatChange]
    # An automatic certificate means accepting the terms of the authority.
    interface: NotRequired[InterfaceChange]


class AlertSettingsChange(TypedDict):
    storage_percent: NotRequired[int]
    memory_percent: NotRequired[int]
    memory_minutes: NotRequired[int]
    connections_percent: NotRequired[int]
    stopped: NotRequired[bool]
    health: NotRequired[bool]
    drift: NotRequired[bool]
    operation: NotRequired[bool]
    certificate: NotRequired[bool]
    entrypoint: NotRequired[bool]
    backup: NotRequired[bool]
    image: NotRequired[bool]
    security: NotRequired[bool]


class HeartbeatChange(TypedDict):
    """The sign of life. A new address is kept once a first call went through."""

    # The address to call, with a GET. It is a secret. Empty to stop.
    url: NotRequired[str]
    every_minutes: NotRequired[int]


class InterfaceChange(TypedDict):
    """An automatic certificate means accepting the terms of the authority."""

    # Empty to have no domain.
    host: NotRequired[str]
    # Lets the Internet in. It takes a certificate that the browsers know, and an administrator with the double authentication.
    open: NotRequired[bool]
    # Automatic at first. An empty object chooses the one that VirtualFleet signs.
    certificate: NotRequired[CertificateSource]


class Load(TypedDict):
    time: str
    # Absent when the system of the node cannot be measured.
    node: NotRequired[NodeLoad]
    storage: list[StorageLoad]
    # Only those that run.
    instances: list[InstanceLoad]
    warnings: NotRequired[Warnings]


class NodeLoad(TypedDict):
    cores: int
    cpu: NotRequired[CpuLoad]
    # Bytes in use, without the cache.
    memory: int
    memory_total: int
    network: NotRequired[NetworkLoad]
    disk: NotRequired[DiskLoad]


class StorageLoad(TypedDict):
    """A space that fills up as a whole, whatever is kept there."""

    # Mount point, or name of a libvirt pool.
    name: str
    uses: list[StorageUse]
    used: int
    capacity: int
    # When it will be full at the pace of the last 30 days. Absent when nothing can be foreseen, or not within a year.
    full_at: NotRequired[str]


class StorageUse(TypedDict):
    engine: Engine
    # Name of the libvirt pool.
    name: str


class InstanceLoad(TypedDict):
    name: str
    type: InstanceType
    cpu: NotRequired[CpuLoad]
    # In cores. Absent without a limit.
    cpu_limit: NotRequired[float]
    # Bytes in use, without the cache.
    memory: int
    # Absent without a limit.
    memory_limit: NotRequired[int]
    # Memory that the node cannot use for anything else.
    resident: int
    network: NotRequired[NetworkLoad]
    disk: NotRequired[DiskLoad]


class NetworkLoad(TypedDict):
    """Bytes per second. Absent when unknown, as for a container on the network of the host."""

    received: float
    sent: float


class DiskLoad(TypedDict):
    """Bytes per second."""

    read: float
    written: float


History = TypedDict(
    "History",
    {
        # Time of the first point.
        "from": "str",
        # Seconds between two points.
        "step": "int",
        # Only the metrics that have at least one point.
        "series": "list[Series]",
    },
)


class Series(TypedDict):
    # `cpu` is in cores, `memory` and `used` in bytes, the network and the
    # disk in bytes per second. For an entrypoint, `requests` and `errors`
    # are per second, `active` counts the requests in progress and
    # `latency` is what 95 % of the requests do not exceed, in seconds.
    metric: Literal["cpu", "memory", "network_in", "network_out", "disk_read", "disk_write", "used", "requests", "errors", "active", "latency"]
    # One value per point. Null where nothing was measured.
    mean: list[float | None]
    # The highest measure of each point.
    peak: list[float | None]


class Port(TypedDict):
    # Every address when empty.
    host_ip: NotRequired[str]
    # 0 lets the engine choose.
    host: NotRequired[int]
    container: int
    protocol: NotRequired[Literal["tcp", "udp"]]


class Mount(TypedDict):
    # A volume name, or an absolute host path.
    source: NotRequired[str]
    target: str
    read_only: NotRequired[bool]
    # Only this file or directory of the volume.
    subpath: NotRequired[str]


class InstanceSettings(TypedDict):
    """Everything that can be chosen about an instance. What is missing has its
    default value. Some settings only apply to a VM, or to a container: they
    are refused elsewhere.
    """

    # A container image. For a VM, what its source tells: a name of the
    # catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
    # the address of a qcow2 image with cloud-init, https://host/file.qcow2,
    # and #sha256=HEX to check it; the address of an ISO, or its name in a
    # pool; the name of an existing disk, as POOL/NAME.
    image: NotRequired[str]
    description: NotRequired[str]
    tags: NotRequired[list[str]]
    # A limit for a container, 0 for none.
    vcpu: NotRequired[float]
    # In bytes. A limit for a container, 0 for none.
    memory: NotRequired[int]
    # The cores it may use, such as 2-3 or 0,2.
    cpuset: NotRequired[str]
    # Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names.
    network: NotRequired[str]
    # A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot.
    ip: NotRequired[str]
    # A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not.
    ip6: NotRequired[str]
    dns: NotRequired[list[str]]
    # The name of the instance when empty.
    hostname: NotRequired[str]
    # Ports of the node that lead to the instance. For a VM, in TCP only.
    ports: NotRequired[list[Port]]
    # The account created on the first boot of a VM, or the one that runs the program of a container.
    user: NotRequired[str]
    # Refuse to delete it.
    protected: NotRequired[bool]
    # The instances that start before this one, when several start: those of a group, or the VMs with the node.
    after: NotRequired[list[str]]
    # Seconds to wait before its start then, once those have started. 3600 at most.
    delay: NotRequired[int]
    # Seconds to wait for a clean stop before forcing it, 30 by default.
    stop_timeout: NotRequired[int]
    # Container only.
    env: NotRequired[dict[str, str]]
    # Container only. More variables, whose values are those of secrets of its
    # group: it gives the name of the secret of each one. A variable is here or in
    # `env`: the last choice counts.
    env_secrets: NotRequired[dict[str, str]]
    # Container only. The secrets of its group that it reads in files, which the
    # variables of the container do not show. It gives the name of the secret of
    # each path, such as `/run/secrets/db-password`. The files are read-only, and
    # any account of the container can read them.
    file_secrets: NotRequired[dict[str, str]]
    # Container only.
    volumes: NotRequired[list[Mount]]
    # Container only.
    command: NotRequired[list[str]]
    # Container only.
    entrypoint: NotRequired[list[str]]
    # Container only.
    restart: NotRequired[Literal["no", "always", "on-failure", "unless-stopped"]]
    # Container only. When to download the image.
    pull: NotRequired[Literal["missing", "always", "never"]]
    # Container only. The container whose network it uses, a VPN for instance.
    share_network: NotRequired[str]
    # Container only. Where its program starts.
    directory: NotRequired[str]
    # Container only. A first process that cleans up after the others.
    init: NotRequired[bool]
    # Container only. Its files cannot change outside its volumes.
    read_only: NotRequired[bool]
    # Container only. In bytes, as much as the memory by default.
    swap: NotRequired[int]
    # Container only. How many processes at most.
    pids: NotRequired[int]
    # Container only. Size of /dev/shm, 64 MiB by default.
    shared_memory: NotRequired[int]
    # Container only. Size of each log file, 10 MiB by default.
    log_size: NotRequired[int]
    # Container only. How many log files are kept, 3 by default.
    log_files: NotRequired[int]
    health_check: NotRequired[ContainerCheck]
    # Container only. Such as NET_ADMIN.
    capabilities: NotRequired[list[str]]
    # Container only. Such as /dev/ttyUSB0.
    devices: NotRequired[list[str]]
    # Container only. dri for an integrated or AMD one.
    gpu: NotRequired[Literal["dri", "nvidia"]]
    # Container only. Its programs cannot gain rights, with sudo for instance.
    no_new_privileges: NotRequired[bool]
    # Container only. Full access to the node: whoever controls the container controls the node.
    privileged: NotRequired[bool]
    # Container only. Its other names on its network.
    aliases: NotRequired[list[str]]
    # Container only. Names to add to /etc/hosts, such as printer:192.168.1.20.
    hosts: NotRequired[list[str]]
    # Container only. Directories in memory, such as /tmp or /tmp:size=64m.
    tmpfs: NotRequired[list[str]]
    # Container only. Rights that it does without, or ALL.
    drop_capabilities: NotRequired[list[str]]
    # Container only. Such as nofile=1024:4096.
    ulimits: NotRequired[list[str]]
    # Container only. Settings of the kernel, for itself.
    sysctls: NotRequired[dict[str, str]]
    # Container only. Such as SIGINT.
    stop_signal: NotRequired[str]
    # Container only. What it runs just before each backup, which keeps what the
    # command writes to its standard output, with the copy of the volumes.
    # `postgresql` and `mariadb` export the database that the variables of the
    # official image name, and VirtualFleet knows how to load them again. Anything
    # else is a command for the shell of the container. `none` says that no export
    # is wanted.
    backup_export: NotRequired[str]
    # Container only. Seconds before the export is given up, 3600 by default.
    backup_export_timeout: NotRequired[int]
    # VM only. What it starts from.
    source: NotRequired[Literal["image", "iso", "disk", "network"]]
    # VM only.
    os: NotRequired[Literal["linux", "windows", "other"]]
    # VM only.
    cpu_model: NotRequired[Literal["host", "x86-64-v3", "x86-64-v2"]]
    # VM only. One socket per vcpu, one socket, or two threads per core.
    cpu_topology: NotRequired[Literal["sockets", "cores", "threads"]]
    # VM only. Percentage of its vcpu that it may use.
    cpu_limit: NotRequired[int]
    # VM only.
    cpu_priority: NotRequired[Literal["low", "normal", "high"]]
    # VM only. Its memory can shrink down to this while it runs.
    memory_min: NotRequired[int]
    # VM only. The node gets back the memory that the VM does not use.
    balloon: NotRequired[bool]
    # VM only. The node must have set some aside.
    huge_pages: NotRequired[bool]
    # VM only. It can run VMs itself.
    nested: NotRequired[bool]
    # What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
    # turns `nested` on, or containers in a container, which makes it
    # privileged and gives it a volume for its images. Only for a Linux
    # system, and not for an instance that runs in another one.
    inside: NotRequired[list[InstanceType]]
    # VM only. It can only grow.
    disk: NotRequired[int]
    # VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node.
    pool: NotRequired[str]
    # VM only.
    disk_format: NotRequired[Literal["qcow2", "raw"]]
    # VM only.
    disk_bus: NotRequired[Literal["virtio", "scsi", "sata"]]
    # VM only.
    disk_cache: NotRequired[Literal["none", "writeback", "writethrough"]]
    # VM only. Operations per second at most, on each disk.
    disk_iops: NotRequired[int]
    # VM only. The space freed in the VM goes back to the pool.
    discard: NotRequired[bool]
    # VM only. More disks.
    disks: NotRequired[list[ExtraDisk]]
    # VM only, with a fixed address.
    gateway: NotRequired[str]
    # VM only, with a fixed IPv6 address. The network usually tells it.
    gateway6: NotRequired[str]
    # VM only. The IPv4 address that its network always gives it, such as
    # 192.168.122.20, without changing anything in the VM. For a VM that runs,
    # `current` is the one that it has. Not on a bridge, where the router of the
    # local network gives the addresses. Another address than the present one
    # comes at its next start.
    reserved_ip: NotRequired[str]
    # VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
    # node and to the ports of `open`. For a new VM, on by default when others
    # than the node can reach it: on a bridge, or on a network with a public
    # IPv6 range.
    firewall: NotRequired[bool]
    # VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010.
    open: NotRequired[list[str]]
    # VM only.
    mac: NotRequired[str]
    # VM only.
    nic_model: NotRequired[Literal["virtio", "e1000e"]]
    # VM only.
    mtu: NotRequired[int]
    # VM only. In Mbit/s at most, each way.
    rate: NotRequired[int]
    # The networks that it is also on: those of the other network cards of a VM.
    nics: NotRequired[list[str]]
    # VM only. Public keys accepted for its account. Those added in another way are not here.
    ssh_keys: NotRequired[list[str]]
    # VM only. Read on its first boot.
    timezone: NotRequired[str]
    # VM only. Installed on its first boot.
    packages: NotRequired[list[str]]
    # VM only. Whether SSH accepts the password. On by default when there is one.
    ssh_password: NotRequired[bool]
    # VM only. Update its system on the first boot.
    upgrade: NotRequired[bool]
    # VM only. More #cloud-config for its first boot.
    cloud_config: NotRequired[str]
    # VM only.
    firmware: NotRequired[Literal["uefi", "bios"]]
    # VM only. What it starts from first.
    boot: NotRequired[Literal["disk", "cdrom", "network"]]
    # VM only.
    machine: NotRequired[Literal["q35", "i440fx"]]
    # VM only. Start with the node.
    autostart: NotRequired[bool]
    # VM only. Needs UEFI.
    secure_boot: NotRequired[bool]
    # VM only. A TPM 2.0.
    tpm: NotRequired[bool]
    # VM only.
    video: NotRequired[Literal["virtio", "std", "none"]]
    # VM only. PCI devices of the node, such as 0000:01:00.0.
    pci: NotRequired[list[str]]
    # VM only. USB devices of the node, such as 1a86:55d4.
    usb: NotRequired[list[str]]
    # VM only. Its remote screen.
    vnc: NotRequired[bool]
    # VM only. Its serial console.
    serial: NotRequired[bool]
    # VM only. The guest agent of QEMU, for a clean stop and to know its addresses.
    agent: NotRequired[bool]
    # VM only.
    on_crash: NotRequired[Literal["restart", "stop", "dump"]]
    # VM only. Restart it when its system no longer answers.
    watchdog: NotRequired[bool]
    # VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image.
    runner: NotRequired[bool]


class ExtraDisk(TypedDict):
    # Chosen by VirtualFleet when empty.
    name: NotRequired[str]
    size: int
    pool: NotRequired[str]
    # The ID of the app whose data it holds. It goes from one VM of the app to the next.
    owner: NotRequired[str]


class ContainerCheck(TypedDict):
    """Container only. A command that says whether it works. The one of the image by default."""

    # For the shell of the container.
    command: str
    # A program to run without any shell, when there is no command.
    exec: NotRequired[list[str]]
    # In seconds, 30 by default.
    interval: NotRequired[int]
    # In seconds, 30 by default.
    timeout: NotRequired[int]
    # Seconds during which a failure does not count, none by default.
    start_period: NotRequired[int]
    # Failures before it is unhealthy, 3 by default.
    retries: NotRequired[int]


class InstanceCreate(TypedDict):
    # A container image. For a VM, what its source tells: a name of the
    # catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
    # the address of a qcow2 image with cloud-init, https://host/file.qcow2,
    # and #sha256=HEX to check it; the address of an ISO, or its name in a
    # pool; the name of an existing disk, as POOL/NAME.
    image: NotRequired[str]
    description: NotRequired[str]
    tags: NotRequired[list[str]]
    # A limit for a container, 0 for none.
    vcpu: NotRequired[float]
    # In bytes. A limit for a container, 0 for none.
    memory: NotRequired[int]
    # The cores it may use, such as 2-3 or 0,2.
    cpuset: NotRequired[str]
    # Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names.
    network: NotRequired[str]
    # A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot.
    ip: NotRequired[str]
    # A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not.
    ip6: NotRequired[str]
    dns: NotRequired[list[str]]
    # The name of the instance when empty.
    hostname: NotRequired[str]
    # Ports of the node that lead to the instance. For a VM, in TCP only.
    ports: NotRequired[list[Port]]
    # The account created on the first boot of a VM, or the one that runs the program of a container.
    user: NotRequired[str]
    # Refuse to delete it.
    protected: NotRequired[bool]
    # The instances that start before this one, when several start: those of a group, or the VMs with the node.
    after: NotRequired[list[str]]
    # Seconds to wait before its start then, once those have started. 3600 at most.
    delay: NotRequired[int]
    # Seconds to wait for a clean stop before forcing it, 30 by default.
    stop_timeout: NotRequired[int]
    # Container only.
    env: NotRequired[dict[str, str]]
    # Container only. More variables, whose values are those of secrets of its
    # group: it gives the name of the secret of each one. A variable is here or in
    # `env`: the last choice counts.
    env_secrets: NotRequired[dict[str, str]]
    # Container only. The secrets of its group that it reads in files, which the
    # variables of the container do not show. It gives the name of the secret of
    # each path, such as `/run/secrets/db-password`. The files are read-only, and
    # any account of the container can read them.
    file_secrets: NotRequired[dict[str, str]]
    # Container only.
    volumes: NotRequired[list[Mount]]
    # Container only.
    command: NotRequired[list[str]]
    # Container only.
    entrypoint: NotRequired[list[str]]
    # Container only.
    restart: NotRequired[Literal["no", "always", "on-failure", "unless-stopped"]]
    # Container only. When to download the image.
    pull: NotRequired[Literal["missing", "always", "never"]]
    # Container only. The container whose network it uses, a VPN for instance.
    share_network: NotRequired[str]
    # Container only. Where its program starts.
    directory: NotRequired[str]
    # Container only. A first process that cleans up after the others.
    init: NotRequired[bool]
    # Container only. Its files cannot change outside its volumes.
    read_only: NotRequired[bool]
    # Container only. In bytes, as much as the memory by default.
    swap: NotRequired[int]
    # Container only. How many processes at most.
    pids: NotRequired[int]
    # Container only. Size of /dev/shm, 64 MiB by default.
    shared_memory: NotRequired[int]
    # Container only. Size of each log file, 10 MiB by default.
    log_size: NotRequired[int]
    # Container only. How many log files are kept, 3 by default.
    log_files: NotRequired[int]
    health_check: NotRequired[ContainerCheck]
    # Container only. Such as NET_ADMIN.
    capabilities: NotRequired[list[str]]
    # Container only. Such as /dev/ttyUSB0.
    devices: NotRequired[list[str]]
    # Container only. dri for an integrated or AMD one.
    gpu: NotRequired[Literal["dri", "nvidia"]]
    # Container only. Its programs cannot gain rights, with sudo for instance.
    no_new_privileges: NotRequired[bool]
    # Container only. Full access to the node: whoever controls the container controls the node.
    privileged: NotRequired[bool]
    # Container only. Its other names on its network.
    aliases: NotRequired[list[str]]
    # Container only. Names to add to /etc/hosts, such as printer:192.168.1.20.
    hosts: NotRequired[list[str]]
    # Container only. Directories in memory, such as /tmp or /tmp:size=64m.
    tmpfs: NotRequired[list[str]]
    # Container only. Rights that it does without, or ALL.
    drop_capabilities: NotRequired[list[str]]
    # Container only. Such as nofile=1024:4096.
    ulimits: NotRequired[list[str]]
    # Container only. Settings of the kernel, for itself.
    sysctls: NotRequired[dict[str, str]]
    # Container only. Such as SIGINT.
    stop_signal: NotRequired[str]
    # Container only. What it runs just before each backup, which keeps what the
    # command writes to its standard output, with the copy of the volumes.
    # `postgresql` and `mariadb` export the database that the variables of the
    # official image name, and VirtualFleet knows how to load them again. Anything
    # else is a command for the shell of the container. `none` says that no export
    # is wanted.
    backup_export: NotRequired[str]
    # Container only. Seconds before the export is given up, 3600 by default.
    backup_export_timeout: NotRequired[int]
    # VM only. What it starts from.
    source: NotRequired[Literal["image", "iso", "disk", "network"]]
    # VM only.
    os: NotRequired[Literal["linux", "windows", "other"]]
    # VM only.
    cpu_model: NotRequired[Literal["host", "x86-64-v3", "x86-64-v2"]]
    # VM only. One socket per vcpu, one socket, or two threads per core.
    cpu_topology: NotRequired[Literal["sockets", "cores", "threads"]]
    # VM only. Percentage of its vcpu that it may use.
    cpu_limit: NotRequired[int]
    # VM only.
    cpu_priority: NotRequired[Literal["low", "normal", "high"]]
    # VM only. Its memory can shrink down to this while it runs.
    memory_min: NotRequired[int]
    # VM only. The node gets back the memory that the VM does not use.
    balloon: NotRequired[bool]
    # VM only. The node must have set some aside.
    huge_pages: NotRequired[bool]
    # VM only. It can run VMs itself.
    nested: NotRequired[bool]
    # What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
    # turns `nested` on, or containers in a container, which makes it
    # privileged and gives it a volume for its images. Only for a Linux
    # system, and not for an instance that runs in another one.
    inside: NotRequired[list[InstanceType]]
    # VM only. It can only grow.
    disk: NotRequired[int]
    # VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node.
    pool: NotRequired[str]
    # VM only.
    disk_format: NotRequired[Literal["qcow2", "raw"]]
    # VM only.
    disk_bus: NotRequired[Literal["virtio", "scsi", "sata"]]
    # VM only.
    disk_cache: NotRequired[Literal["none", "writeback", "writethrough"]]
    # VM only. Operations per second at most, on each disk.
    disk_iops: NotRequired[int]
    # VM only. The space freed in the VM goes back to the pool.
    discard: NotRequired[bool]
    # VM only. More disks.
    disks: NotRequired[list[ExtraDisk]]
    # VM only, with a fixed address.
    gateway: NotRequired[str]
    # VM only, with a fixed IPv6 address. The network usually tells it.
    gateway6: NotRequired[str]
    # VM only. The IPv4 address that its network always gives it, such as
    # 192.168.122.20, without changing anything in the VM. For a VM that runs,
    # `current` is the one that it has. Not on a bridge, where the router of the
    # local network gives the addresses. Another address than the present one
    # comes at its next start.
    reserved_ip: NotRequired[str]
    # VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
    # node and to the ports of `open`. For a new VM, on by default when others
    # than the node can reach it: on a bridge, or on a network with a public
    # IPv6 range.
    firewall: NotRequired[bool]
    # VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010.
    open: NotRequired[list[str]]
    # VM only.
    mac: NotRequired[str]
    # VM only.
    nic_model: NotRequired[Literal["virtio", "e1000e"]]
    # VM only.
    mtu: NotRequired[int]
    # VM only. In Mbit/s at most, each way.
    rate: NotRequired[int]
    # The networks that it is also on: those of the other network cards of a VM.
    nics: NotRequired[list[str]]
    # VM only. Public keys accepted for its account. Those added in another way are not here.
    ssh_keys: NotRequired[list[str]]
    # VM only. Read on its first boot.
    timezone: NotRequired[str]
    # VM only. Installed on its first boot.
    packages: NotRequired[list[str]]
    # VM only. Whether SSH accepts the password. On by default when there is one.
    ssh_password: NotRequired[bool]
    # VM only. Update its system on the first boot.
    upgrade: NotRequired[bool]
    # VM only. More #cloud-config for its first boot.
    cloud_config: NotRequired[str]
    # VM only.
    firmware: NotRequired[Literal["uefi", "bios"]]
    # VM only. What it starts from first.
    boot: NotRequired[Literal["disk", "cdrom", "network"]]
    # VM only.
    machine: NotRequired[Literal["q35", "i440fx"]]
    # VM only. Start with the node.
    autostart: NotRequired[bool]
    # VM only. Needs UEFI.
    secure_boot: NotRequired[bool]
    # VM only. A TPM 2.0.
    tpm: NotRequired[bool]
    # VM only.
    video: NotRequired[Literal["virtio", "std", "none"]]
    # VM only. PCI devices of the node, such as 0000:01:00.0.
    pci: NotRequired[list[str]]
    # VM only. USB devices of the node, such as 1a86:55d4.
    usb: NotRequired[list[str]]
    # VM only. Its remote screen.
    vnc: NotRequired[bool]
    # VM only. Its serial console.
    serial: NotRequired[bool]
    # VM only. The guest agent of QEMU, for a clean stop and to know its addresses.
    agent: NotRequired[bool]
    # VM only.
    on_crash: NotRequired[Literal["restart", "stop", "dump"]]
    # VM only. Restart it when its system no longer answers.
    watchdog: NotRequired[bool]
    # VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image.
    runner: NotRequired[bool]
    # Lowercase letters, digits and dashes. To create it inside another
    # instance, start with the name of that one: home/mqtt.
    name: str
    type: InstanceType
    # default, or the one of its parent, when empty.
    group: NotRequired[str]
    # VM only. Password of its account, for the console and for SSH.
    # 8 to 72 bytes. The server only keeps a hash of it.
    password: NotRequired[str]
    # VM only, from a ready-made image. The scripts that it runs once it has
    # started, in this order. When one fails, the next ones do not run.
    scripts: NotRequired[list[str]]
    # What the scripts ask for. Two that ask for the same name share its value.
    values: NotRequired[dict[str, str]]


class InstanceChange(TypedDict):
    """Only what changes. A setting given as null goes back to its default value,
    and so does an environment variable that goes away. The SSH keys and the
    password of a VM change at once, through its guest agent: it must run.
    """

    # A container image. For a VM, what its source tells: a name of the
    # catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
    # the address of a qcow2 image with cloud-init, https://host/file.qcow2,
    # and #sha256=HEX to check it; the address of an ISO, or its name in a
    # pool; the name of an existing disk, as POOL/NAME.
    image: NotRequired[str | None]
    description: NotRequired[str | None]
    tags: NotRequired[list[str] | None]
    # A limit for a container, 0 for none.
    vcpu: NotRequired[float | None]
    # In bytes. A limit for a container, 0 for none.
    memory: NotRequired[int | None]
    # The cores it may use, such as 2-3 or 0,2.
    cpuset: NotRequired[str | None]
    # Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names.
    network: NotRequired[str | None]
    # A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot.
    ip: NotRequired[str | None]
    # A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not.
    ip6: NotRequired[str | None]
    dns: NotRequired[list[str] | None]
    # The name of the instance when empty.
    hostname: NotRequired[str | None]
    # Ports of the node that lead to the instance. For a VM, in TCP only.
    ports: NotRequired[list[Port] | None]
    # The account created on the first boot of a VM, or the one that runs the program of a container.
    user: NotRequired[str | None]
    # Refuse to delete it.
    protected: NotRequired[bool | None]
    # The instances that start before this one, when several start: those of a group, or the VMs with the node.
    after: NotRequired[list[str] | None]
    # Seconds to wait before its start then, once those have started. 3600 at most.
    delay: NotRequired[int | None]
    # Seconds to wait for a clean stop before forcing it, 30 by default.
    stop_timeout: NotRequired[int | None]
    # Container only.
    env: NotRequired[dict[str, str] | None]
    # Container only. More variables, whose values are those of secrets of its
    # group: it gives the name of the secret of each one. A variable is here or in
    # `env`: the last choice counts.
    env_secrets: NotRequired[dict[str, str] | None]
    # Container only. The secrets of its group that it reads in files, which the
    # variables of the container do not show. It gives the name of the secret of
    # each path, such as `/run/secrets/db-password`. The files are read-only, and
    # any account of the container can read them.
    file_secrets: NotRequired[dict[str, str] | None]
    # Container only.
    volumes: NotRequired[list[Mount] | None]
    # Container only.
    command: NotRequired[list[str] | None]
    # Container only.
    entrypoint: NotRequired[list[str] | None]
    # Container only.
    restart: NotRequired[Literal["no", "always", "on-failure", "unless-stopped"] | None]
    # Container only. When to download the image.
    pull: NotRequired[Literal["missing", "always", "never"] | None]
    # Container only. The container whose network it uses, a VPN for instance.
    share_network: NotRequired[str | None]
    # Container only. Where its program starts.
    directory: NotRequired[str | None]
    # Container only. A first process that cleans up after the others.
    init: NotRequired[bool | None]
    # Container only. Its files cannot change outside its volumes.
    read_only: NotRequired[bool | None]
    # Container only. In bytes, as much as the memory by default.
    swap: NotRequired[int | None]
    # Container only. How many processes at most.
    pids: NotRequired[int | None]
    # Container only. Size of /dev/shm, 64 MiB by default.
    shared_memory: NotRequired[int | None]
    # Container only. Size of each log file, 10 MiB by default.
    log_size: NotRequired[int | None]
    # Container only. How many log files are kept, 3 by default.
    log_files: NotRequired[int | None]
    health_check: NotRequired[ContainerCheck | None]
    # Container only. Such as NET_ADMIN.
    capabilities: NotRequired[list[str] | None]
    # Container only. Such as /dev/ttyUSB0.
    devices: NotRequired[list[str] | None]
    # Container only. dri for an integrated or AMD one.
    gpu: NotRequired[Literal["dri", "nvidia"] | None]
    # Container only. Its programs cannot gain rights, with sudo for instance.
    no_new_privileges: NotRequired[bool | None]
    # Container only. Full access to the node: whoever controls the container controls the node.
    privileged: NotRequired[bool | None]
    # Container only. Its other names on its network.
    aliases: NotRequired[list[str] | None]
    # Container only. Names to add to /etc/hosts, such as printer:192.168.1.20.
    hosts: NotRequired[list[str] | None]
    # Container only. Directories in memory, such as /tmp or /tmp:size=64m.
    tmpfs: NotRequired[list[str] | None]
    # Container only. Rights that it does without, or ALL.
    drop_capabilities: NotRequired[list[str] | None]
    # Container only. Such as nofile=1024:4096.
    ulimits: NotRequired[list[str] | None]
    # Container only. Settings of the kernel, for itself.
    sysctls: NotRequired[dict[str, str] | None]
    # Container only. Such as SIGINT.
    stop_signal: NotRequired[str | None]
    # Container only. What it runs just before each backup, which keeps what the
    # command writes to its standard output, with the copy of the volumes.
    # `postgresql` and `mariadb` export the database that the variables of the
    # official image name, and VirtualFleet knows how to load them again. Anything
    # else is a command for the shell of the container. `none` says that no export
    # is wanted.
    backup_export: NotRequired[str | None]
    # Container only. Seconds before the export is given up, 3600 by default.
    backup_export_timeout: NotRequired[int | None]
    # VM only. What it starts from.
    source: NotRequired[Literal["image", "iso", "disk", "network"] | None]
    # VM only.
    os: NotRequired[Literal["linux", "windows", "other"] | None]
    # VM only.
    cpu_model: NotRequired[Literal["host", "x86-64-v3", "x86-64-v2"] | None]
    # VM only. One socket per vcpu, one socket, or two threads per core.
    cpu_topology: NotRequired[Literal["sockets", "cores", "threads"] | None]
    # VM only. Percentage of its vcpu that it may use.
    cpu_limit: NotRequired[int | None]
    # VM only.
    cpu_priority: NotRequired[Literal["low", "normal", "high"] | None]
    # VM only. Its memory can shrink down to this while it runs.
    memory_min: NotRequired[int | None]
    # VM only. The node gets back the memory that the VM does not use.
    balloon: NotRequired[bool | None]
    # VM only. The node must have set some aside.
    huge_pages: NotRequired[bool | None]
    # VM only. It can run VMs itself.
    nested: NotRequired[bool | None]
    # What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
    # turns `nested` on, or containers in a container, which makes it
    # privileged and gives it a volume for its images. Only for a Linux
    # system, and not for an instance that runs in another one.
    inside: NotRequired[list[InstanceType] | None]
    # VM only. It can only grow.
    disk: NotRequired[int | None]
    # VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node.
    pool: NotRequired[str | None]
    # VM only.
    disk_format: NotRequired[Literal["qcow2", "raw"] | None]
    # VM only.
    disk_bus: NotRequired[Literal["virtio", "scsi", "sata"] | None]
    # VM only.
    disk_cache: NotRequired[Literal["none", "writeback", "writethrough"] | None]
    # VM only. Operations per second at most, on each disk.
    disk_iops: NotRequired[int | None]
    # VM only. The space freed in the VM goes back to the pool.
    discard: NotRequired[bool | None]
    # VM only. More disks.
    disks: NotRequired[list[ExtraDisk] | None]
    # VM only, with a fixed address.
    gateway: NotRequired[str | None]
    # VM only, with a fixed IPv6 address. The network usually tells it.
    gateway6: NotRequired[str | None]
    # VM only. The IPv4 address that its network always gives it, such as
    # 192.168.122.20, without changing anything in the VM. For a VM that runs,
    # `current` is the one that it has. Not on a bridge, where the router of the
    # local network gives the addresses. Another address than the present one
    # comes at its next start.
    reserved_ip: NotRequired[str | None]
    # VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
    # node and to the ports of `open`. For a new VM, on by default when others
    # than the node can reach it: on a bridge, or on a network with a public
    # IPv6 range.
    firewall: NotRequired[bool | None]
    # VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010.
    open: NotRequired[list[str] | None]
    # VM only.
    mac: NotRequired[str | None]
    # VM only.
    nic_model: NotRequired[Literal["virtio", "e1000e"] | None]
    # VM only.
    mtu: NotRequired[int | None]
    # VM only. In Mbit/s at most, each way.
    rate: NotRequired[int | None]
    # The networks that it is also on: those of the other network cards of a VM.
    nics: NotRequired[list[str] | None]
    # VM only. Public keys accepted for its account. Those added in another way are not here.
    ssh_keys: NotRequired[list[str] | None]
    # VM only. Read on its first boot.
    timezone: NotRequired[str | None]
    # VM only. Installed on its first boot.
    packages: NotRequired[list[str] | None]
    # VM only. Whether SSH accepts the password. On by default when there is one.
    ssh_password: NotRequired[bool | None]
    # VM only. Update its system on the first boot.
    upgrade: NotRequired[bool | None]
    # VM only. More #cloud-config for its first boot.
    cloud_config: NotRequired[str | None]
    # VM only.
    firmware: NotRequired[Literal["uefi", "bios"] | None]
    # VM only. What it starts from first.
    boot: NotRequired[Literal["disk", "cdrom", "network"] | None]
    # VM only.
    machine: NotRequired[Literal["q35", "i440fx"] | None]
    # VM only. Start with the node.
    autostart: NotRequired[bool | None]
    # VM only. Needs UEFI.
    secure_boot: NotRequired[bool | None]
    # VM only. A TPM 2.0.
    tpm: NotRequired[bool | None]
    # VM only.
    video: NotRequired[Literal["virtio", "std", "none"] | None]
    # VM only. PCI devices of the node, such as 0000:01:00.0.
    pci: NotRequired[list[str] | None]
    # VM only. USB devices of the node, such as 1a86:55d4.
    usb: NotRequired[list[str] | None]
    # VM only. Its remote screen.
    vnc: NotRequired[bool | None]
    # VM only. Its serial console.
    serial: NotRequired[bool | None]
    # VM only. The guest agent of QEMU, for a clean stop and to know its addresses.
    agent: NotRequired[bool | None]
    # VM only.
    on_crash: NotRequired[Literal["restart", "stop", "dump"] | None]
    # VM only. Restart it when its system no longer answers.
    watchdog: NotRequired[bool | None]
    # VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image.
    runner: NotRequired[bool | None]
    group: NotRequired[str | None]
    # VM only. Another password for its account, 8 to 72 bytes.
    password: NotRequired[str | None]


class InstanceClone(TypedDict):
    name: str
    # The one of the original when empty.
    group: NotRequired[str]


class DriftChoice(TypedDict):
    # `accept` keeps the instance as it is now. `restore` gives it back what
    # VirtualFleet knows.
    choice: Literal["accept", "restore"]


# Adds a replica when a measure stays over its threshold, and removes one
# when they all stay low. Each measure is an average over the instances.
ScalingRule = TypedDict(
    "ScalingRule",
    {
        # Instances, the origin included.
        "min": "int",
        # Instances, the origin included.
        "max": "int",
        "when": "list[Threshold]",
        # Every threshold must be crossed to add a replica, not just one.
        "all": "NotRequired[bool]",
        # Seconds over a threshold before adding a replica.
        "for": "NotRequired[int]",
        # Part of the thresholds, in percent, under which a replica is too many.
        "down": "NotRequired[int]",
        # Seconds under this part before removing a replica.
        "down_for": "NotRequired[int]",
    },
)


class Threshold(TypedDict):
    measure: Measure
    value: float


class Scaling(TypedDict):
    # The origin.
    instance: str
    # The origin, then its replicas.
    instances: list[str]
    auto: NotRequired[ScalingRule]
    # Only what can be measured now.
    measures: list[Threshold]
    # Volumes that the replicas would write to together.
    local_state: list[str]
    # Each PostgreSQL of the catalog that these instances are connected to, without its PgBouncer.
    databases: NotRequired[list[ScalingDatabase]]
    # Why the automatic scaling does not work.
    problem: NotRequired[str]
    last_change: NotRequired[ScalingEvent]


class ScalingDatabase(TypedDict):
    app: str
    # Its connections, counted every minute.
    used: int
    # Those that it accepts.
    limit: int
    # Those of these instances, together.
    own: int
    # Its PgBouncer is on.
    pooled: bool


class ScalingEvent(TypedDict):
    time: str
    # How many there are since.
    instances: int
    added: bool
    cause: Literal["overload", "refusals", "quiet", "bounds"]
    measure: NotRequired[Measure]
    value: NotRequired[float]
    threshold: NotRequired[float]


class ScalingChange(TypedDict):
    """Either a number of replicas or some rules."""

    # Without the origin.
    replicas: NotRequired[int]
    auto: NotRequired[ScalingRule]
    # Accept that the replicas write to the volumes of the origin.
    force: NotRequired[bool]


class ScalingStarted(TypedDict):
    scaling: Scaling
    operations: list[Operation]


class HealthCheck(TypedDict):
    # `tcp` opens the port, `http` also expects an answer under 400. `udp`, for an entrypoint in UDP and its default, only makes sure that the port does not refuse: in UDP, silence is no failure.
    kind: Literal["tcp", "http", "udp"]
    path: NotRequired[str]
    # Seconds between two checks.
    every: NotRequired[int]


class CertificateSource(TypedDict):
    """Automatic, or a certificate with its key."""

    auto: NotRequired[bool]
    # In PEM: the certificate, then the intermediate ones.
    chain: NotRequired[str]
    # In PEM.
    key: NotRequired[str]


# What is absent does not change, or has its default value for a new entrypoint.
EntrypointChange = TypedDict(
    "EntrypointChange",
    {
        # A managed container or VM. The replicas of a container receive traffic too.
        "target": "NotRequired[str]",
        # Known already if the instance only publishes one.
        "target_port": "NotRequired[int]",
        "protocol": "NotRequired[EntrypointProtocol]",
        # Address of the node to listen on, every one when empty.
        "address": "NotRequired[str]",
        # 443 for HTTPS and 80 for HTTP by default.
        "port": "NotRequired[int]",
        # Domain to answer to, every one when empty.
        "host": "NotRequired[str]",
        # Makes the domain lead to this node. By default, when VirtualFleet manages it and nothing is there yet.
        "dns": "NotRequired[bool]",
        "certificate": "NotRequired[CertificateSource]",
        # The isolated groups whose instances may use it, and nobody else. Everybody may when it is empty.
        "from": "NotRequired[list[str]]",
        # The IP addresses that may use it, such as `203.0.113.7`, or whole networks,
        # such as `2001:db8:1::/48`, and nobody else. Others get the answer of a domain
        # that does not exist. Everybody may when it is empty. With `from`, both the
        # addresses and the groups may.
        "allow": "NotRequired[list[str]]",
        # Visitors must give it before anything else, over HTTPS only. Nothing gives it
        # back later. To change it closes what it had opened. Empty to ask for none.
        "password": "NotRequired[str]",
        # Counts the visitors and the pages that they see. Off by default.
        "visits": "NotRequired[bool]",
        # The IP addresses and the networks whose visits do not count, such as yours.
        "uncounted": "NotRequired[list[str]]",
        # In HTTP and HTTPS, the addresses and networks of the relays that stand before this
        # entrypoint, or `cloudflare` for all of its own. They are believed when they
        # say, in `X-Forwarded-For`, for whom they speak: this address is then the one that
        # `allow` checks, that the visits count and that the program gets. From anyone
        # else, this header is ignored.
        "relays": "NotRequired[list[str]]",
        # In HTTP and HTTPS, shows a page that says so instead of the site, with the status
        # 503. The instances keep running, and get nothing.
        "maintenance": "NotRequired[bool]",
        # What the page of the maintenance says, as plain text. Empty for the usual words.
        "message": "NotRequired[str]",
        # In HTTP and HTTPS, the requests that one address may send in a minute, 10 at least,
        # or 0 for no limit, as by default. Beyond, it gets the status 429. Behind a relay
        # that `relays` does not name, all the visitors share one address, and so this limit.
        "visitor_limit": "NotRequired[int]",
        # Sends port 80, in HTTP, to this HTTPS entrypoint. By default, only for a new one on port 443.
        "redirect": "NotRequired[bool]",
        "check": "NotRequired[HealthCheck]",
        "algorithm": "NotRequired[BalancingAlgorithm]",
        "origin_weight": "NotRequired[int]",
        "replica_weight": "NotRequired[int]",
        # Requests at once for each instance, 0 for no limit.
        "max_active": "NotRequired[int]",
        "over": "NotRequired[Overflow]",
        # Requests that may wait.
        "queue": "NotRequired[int]",
    },
)


class EntrypointCreate(TypedDict):
    name: str
    entrypoint: EntrypointChange
    scaling: NotRequired[ScalingChange]


Entrypoint = TypedDict(
    "Entrypoint",
    {
        "name": "str",
        "target": "str",
        "target_port": "int",
        "protocol": "EntrypointProtocol",
        "address": "NotRequired[str]",
        "port": "int",
        "host": "NotRequired[str]",
        # VirtualFleet makes the domain lead to this node.
        "dns": "NotRequired[bool]",
        "subdomain": "NotRequired[Subdomain]",
        "certificate": "NotRequired[EntrypointCertificate]",
        # The only groups whose instances may use it. Absent for everybody.
        "from": "NotRequired[list[str]]",
        # The only addresses and networks that may use it. Absent for everybody.
        "allow": "NotRequired[list[str]]",
        # Visitors must give a password.
        "password": "NotRequired[bool]",
        # Its visitors are counted.
        "visits": "NotRequired[bool]",
        # The addresses and networks whose visits do not count. Absent for none.
        "uncounted": "NotRequired[list[str]]",
        # The relays that are believed about the address of the visitors. Absent for none.
        "relays": "NotRequired[list[str]]",
        # A page says that the site is in maintenance.
        "maintenance": "NotRequired[bool]",
        # What this page says, even when it is off. Absent for the usual words.
        "message": "NotRequired[str]",
        # The requests that one address may send in a minute. Absent for no limit.
        "visitor_limit": "NotRequired[int]",
        # It leads to a preview: its password is the one of all the previews of the project.
        "preview": "NotRequired[bool]",
        # Port 80, in HTTP, leads to it.
        "redirect": "NotRequired[bool]",
        # Why the redirect does not work.
        "redirect_problem": "NotRequired[str]",
        "reach": "NotRequired[EntrypointReach]",
        "check": "HealthCheck",
        "algorithm": "BalancingAlgorithm",
        "origin_weight": "int",
        "replica_weight": "int",
        "max_active": "int",
        "over": "Overflow",
        "queue": "int",
        # `unavailable` when no instance can answer, `closed` when the port
        # cannot be opened, `maintenance` when a page says so instead of the site.
        "state": "Literal['serving', 'unavailable', 'closed', 'maintenance']",
        # Why it is closed.
        "problem": "NotRequired[str]",
        "traffic": "Traffic",
        # The origin, then its replicas.
        "instances": "list[EntrypointInstance]",
        "created_at": "str",
    },
)


VisitCount = TypedDict(
    "VisitCount",
    {
        # Each fingerprint counts once. A home, or an office, often has a single address.
        "visitors": "int",
        # How many times they came. A new visit begins after 30 minutes without a page.
        "visits": "int",
        # Pages seen, in HTTP and HTTPS only.
        "views": "int",
        # Bytes received from them, in TCP and UDP only.
        "in": "int",
        # Bytes sent to them, in TCP and UDP only.
        "out": "int",
    },
)


class VisitApart(TypedDict):
    """The requests that are no page seen by somebody."""

    # Requests of the robots that say so and of the programs.
    robots: int
    # Requests that got an error.
    errors: int
    # What the pages load, and what programs ask for.
    files: int


class VisitPlace(TypedDict):
    """Where an address probably is. What is not known is absent."""

    # Two letters, such as `FR`, or `local` for a private address.
    country: NotRequired[str]
    city: NotRequired[str]
    # Who gives access to the Internet.
    provider: NotRequired[str]


class VisitDay(TypedDict):
    # In the time zone of the node, such as 2027-01-31.
    date: str
    count: VisitCount
    apart: VisitApart


class VisitGroup(TypedDict):
    place: VisitPlace
    count: VisitCount


class VisitedPage(TypedDict):
    # Without what follows `?`. What looks like a token is replaced by `…`.
    path: str
    count: VisitCount


class Visitor(TypedDict):
    # The fingerprint, which comes from the address and from a key of this entrypoint.
    id: str
    place: VisitPlace
    count: VisitCount
    # It may come before the period.
    first_at: str
    last_at: str


class VisitedView(TypedDict):
    time: str
    visitor: str
    place: VisitPlace
    path: str


class VisitPlaces(TypedDict):
    """The base that tells the places: DB-IP Lite, under the CC BY 4.0 licence. Who shows them must link to https://db-ip.com."""

    # False when the settings say not to.
    wanted: bool
    # Of the base in use, such as 2027-01. Absent until there is one.
    month: NotRequired[str]
    loading: NotRequired[bool]
    # Why there is none, or no newer one.
    failure: NotRequired[str]


class Visits(TypedDict):
    # False when nobody counts the visitors now. What was counted stays.
    counting: bool
    # The visits of today alone take all the room that the settings give: no more are counted.
    full: NotRequired[bool]
    # The first day that is kept.
    since: NotRequired[str]
    total: VisitCount
    today: VisitCount
    apart: VisitApart
    # Every day of the period, the last one being today.
    days: list[VisitDay]
    # The 50 first ones.
    countries: list[VisitGroup]
    # The 50 first ones.
    cities: list[VisitGroup]
    # The 50 first ones.
    providers: list[VisitGroup]
    # The 1000 most seen.
    pages: list[VisitedPage]
    # How many different pages were seen.
    pages_seen: int
    # The last 100 who came.
    visitors: list[Visitor]
    # The last 50 pages seen.
    latest: list[VisitedView]
    places: VisitPlaces


class VisitTrail(TypedDict):
    visitor: Visitor
    # The pages, the first one first: the last 200 at most.
    steps: list[VisitStep]
    # There are older ones.
    more: NotRequired[bool]


class VisitStep(TypedDict):
    time: str
    path: str
    # Another visit begins.
    begins: NotRequired[bool]


class EntrypointReach(TypedDict):
    """Whether the Internet reaches it by its domain. Absent without a domain,
    when the domain only leads to private addresses, and before the first look.
    """

    # `confirmed`: someone came from the Internet in the last day, or the node
    # finds itself at its public address. `unconfirmed`: neither, which is not
    # always a problem, since some routers do not let the node come back to
    # itself. `elsewhere`: the domain leads to another address than the one of
    # the node, as it does behind a relay. `nowhere`: it has no address.
    state: Literal["confirmed", "unconfirmed", "elsewhere", "nowhere"]
    # Where the domain leads.
    addresses: list[str]
    # What the node meets at the public address: itself, another program,
    # something that nothing identifies, a refusal, or no answer.
    found: NotRequired[Literal["self", "other", "open", "refused", "silent"]]
    # The private address of the node, when what links it to the Internet must send the ports there.
    forward_to: NotRequired[str]
    # Those that must be open from the Internet, the one of the redirect included.
    ports: list[int]
    # When someone last came from the Internet, since the server started.
    visited_at: NotRequired[str]
    checked_at: str


class EntrypointCertificate(TypedDict):
    auto: bool
    # `failed` when there is none, or when it is old and cannot be renewed.
    state: Literal["pending", "valid", "failed", "expired"]
    issuer: NotRequired[str]
    expires_at: NotRequired[str]
    # Why the last request failed: the authority did not find this node
    # behind the domain, refused because there were too many requests, or
    # did not answer. `provider`: the DNS provider did not take the proof.
    reason: NotRequired[Literal["domain", "rate_limit", "unreachable", "provider", "other"]]
    # What the authority said.
    failure: NotRequired[str]
    next_try: NotRequired[str]


class EntrypointInstance(TypedDict):
    name: str
    replica: bool
    state: Literal["receiving", "starting", "failing", "draining", "paused", "down"]
    # What its health check found.
    failure: NotRequired[str]
    # The user took it out.
    paused: bool
    traffic: Traffic


# An average over the last seconds. In TCP, a request is a connection. In UDP,
# it is a session: what an address and a port of a client exchange with an
# instance, until a silence.
Traffic = TypedDict(
    "Traffic",
    {
        # Per second.
        "requests": "float",
        # Per second.
        "errors": "float",
        # Seconds before the answer that 95 % of the requests do not exceed. Absent without a request.
        "latency": "NotRequired[float]",
        # Requests in progress.
        "active": "int",
        # Requests that wait for room.
        "waiting": "int",
        # Bytes per second from the clients.
        "in": "float",
        # Bytes per second to the clients.
        "out": "float",
    },
)


class EntrypointList(TypedDict):
    items: list[Entrypoint]
    # Among 80 and 443, those that another program has.
    busy_ports: list[BusyPort]
    # Who issues the automatic certificates.
    authority: str
    warnings: NotRequired[Warnings]


class BusyPort(TypedDict):
    port: int
    # The program or the container that has it, if it is known.
    holder: NotRequired[str]


class CheckList(TypedDict):
    items: list[CheckResult]


class CheckResult(TypedDict):
    subject: Literal["port", "redirect", "domain", "target", "state"]
    status: Literal["ok", "warning", "failed"]
    reason: Literal["port_free", "port_shared", "port_taken", "port_denied", "redirect_ready", "redirect_taken", "redirect_denied", "redirect_answered", "domain_here", "domain_elsewhere", "domain_unknown", "domain_taken", "domain_managed", "target_answers", "target_silent", "target_unhealthy", "target_stopped", "local_state"]
    details: dict[str, str]


class Plan(TypedDict):
    actions: list[str]
    # The settings that would change.
    changes: NotRequired[list[SettingChange]]
    # The running instances that would stop for a while.
    interrupts: NotRequired[list[str]]
    # Others may be touched too, but an engine inside does not answer.
    unlisted: NotRequired[bool]
    # For a deletion: the disks or volumes that VirtualFleet made for the
    # instance. They are deleted with it, unless `keep_volumes`. The others
    # always stay.
    volumes: NotRequired[list[str]]
    # What it is better to know first, such as a lack of memory.
    warnings: NotRequired[list[str]]


class SettingChange(TypedDict):
    setting: str
    # Absent for the default value.
    before: NotRequired[Any]
    # Absent for the default value.
    after: NotRequired[Any]
    # `live`: at once. `restart`: when the instance starts again.
    # `recreate`: in a new container, which keeps the volumes.
    effect: Literal["live", "restart", "recreate"]


class Operation(TypedDict):
    id: str
    action: OperationAction
    instance: str
    type: InstanceType
    status: Literal["pending", "running", "succeeded", "failed"]
    error: NotRequired[str]
    # Who asked for it. Absent for the operations of older versions.
    actor: NotRequired[Actor]
    created_at: str
    finished_at: NotRequired[str]
    # What it is better to know, such as a lack of memory. Only in the
    # answer to the request for the operation.
    warnings: NotRequired[list[str]]


class OperationList(TypedDict):
    items: list[Operation]


class Network(TypedDict):
    name: str
    engine: Engine
    ownership: Ownership
    # Absent for a network that VirtualFleet cannot make.
    kind: NotRequired[NetworkKind]
    # It holds the instances that name no network.
    default: NotRequired[bool]
    driver: NotRequired[str]
    subnets: NotRequired[list[str]]
    # The network card of the node that a bridge uses.
    interface: NotRequired[str]
    project: NotRequired[str]
    # The only group that may use it.
    group: NotRequired[str]
    members: list[NetworkMember]


class NetworkMember(TypedDict):
    name: str
    type: InstanceType
    # Absent when the instance is stopped, or when only the router of the local network knows it.
    address: NotRequired[str]


class NetworkList(TypedDict):
    items: list[Network]
    # The network cards of the node, for a bridge.
    cards: list[NetworkCard]
    # A range of addresses that nothing uses.
    free_range: NotRequired[str]
    # A private IPv6 range that nothing uses.
    free_range6: NotRequired[str]
    warnings: NotRequired[Warnings]


class NetworkCard(TypedDict):
    name: str
    addresses: NotRequired[list[str]]
    gateway: NotRequired[str]
    # It is a bridge of the node: the VMs on it reach the node too.
    bridge: NotRequired[bool]
    # A Wi-Fi card cannot carry a bridge.
    wireless: NotRequired[bool]


class NetworkCreate(TypedDict):
    name: str
    # The instances that the network is for.
    type: InstanceType
    kind: NetworkKind
    # Such as 10.84.1.0/24, a free one by default. For the containers of a
    # bridge, the part of the local network that they may take, outside the
    # addresses that its router gives.
    range: NotRequired[str]
    # IPv6 addresses too, for a network that is not a bridge: `auto`, or a
    # range from /48 to /112. The node hides a private one, inside fd00::/8,
    # behind its own address. It passes a public one on: a router must send it
    # to the node, and its instances are then reached directly, on the ports
    # that a VM opens or that a container publishes.
    range6: NotRequired[str]
    # The network card of the node, for a bridge. The only one by default.
    interface: NotRequired[str]


class BridgeCreate(TypedDict):
    # The network card of the node. The only one by default.
    card: NotRequired[str]
    # Go on although rules of the firewall of the node name the card, or cannot be
    # read. With a bridge, they no longer see what comes in. The dry run gives them
    # in `warnings`.
    accept_firewall: NotRequired[bool]


class BridgeList(TypedDict):
    items: list[Bridge]
    trial: NotRequired[BridgeTrial]


class Bridge(TypedDict):
    name: str
    # The network card that it holds.
    card: str
    # What sets the network of the node, such as `systemd-networkd`.
    manager: str
    # What VirtualFleet wrote for it.
    files: list[str]
    # The networks that use it.
    networks: list[str]
    created_at: str


# The first rule that matches decides. What is absent matches everything.
FirewallRule = TypedDict(
    "FirewallRule",
    {
        "action": "FirewallAction",
        "direction": "FirewallDirection",
        # One of the `protocols` of the driver, such as tcp.
        "protocol": "NotRequired[str]",
        # Of the destination: 22, 8000:8010, or several with commas.
        "ports": "NotRequired[str]",
        "source_ports": "NotRequired[str]",
        # An address or a network, such as 192.168.1.0/24.
        "from": "NotRequired[str]",
        "to": "NotRequired[str]",
        # The interface of the node that it comes through.
        "enter": "NotRequired[str]",
        # The interface of the node that it goes out by.
        "leave": "NotRequired[str]",
        "family": "NotRequired[FirewallFamily]",
        "comment": "NotRequired[str]",
        # What goes to the journal: the connections that begin, or every packet.
        "log": "NotRequired[Literal['new', 'all']]",
        # It is kept, and does nothing.
        "disabled": "NotRequired[bool]",
        # The profile of UFW that the ports come from.
        "app": "NotRequired[str]",
        # A rule of the driver that the other fields cannot tell. It can be moved or deleted, not changed.
        "foreign": "NotRequired[str]",
    },
)


FirewallRedirect = TypedDict(
    "FirewallRedirect",
    {
        "protocol": "Literal['tcp', 'udp']",
        # The one of the node.
        "port": "int",
        # Another port of the node, or an address and a port such as 192.168.1.20:80.
        "to": "str",
        # Only for this address or network.
        "from": "NotRequired[str]",
        "enter": "NotRequired[str]",
        "comment": "NotRequired[str]",
        "disabled": "NotRequired[bool]",
    },
)


# What happens to what no rule matches.
FirewallDefaults = TypedDict(
    "FirewallDefaults",
    {
        "in": "FirewallAction",
        "out": "FirewallAction",
        "forward": "FirewallAction",
        # For the ports that containers publish and that no rule names: `allow` or `deny`. Once a rule lets someone in to such a port, `in` applies to the others.
        "published": "FirewallAction",
    },
)


class FirewallConfig(TypedDict):
    # `ufw` or `nftables`. Only one applies at a time.
    driver: str
    enabled: bool
    defaults: FirewallDefaults
    # One of the `logging` of the driver, from `off`.
    logging: str
    rules: NotRequired[list[FirewallRule]]
    redirects: NotRequired[list[FirewallRedirect]]


class FirewallChange(TypedDict):
    config: FirewallConfig
    # The one of the firewall that was read.
    revision: str
    # The one of the account. Neither a check nor the socket of the node needs it.
    password: NotRequired[str]
    # Of the authenticator app, or a recovery code. Only with the double authentication.
    code: NotRequired[str]


class FirewallDriver(TypedDict):
    name: str
    installed: bool
    active: bool
    # The one to install to have it.
    package: str
    protocols: list[str]
    logging: list[str]
    # It can redirect ports.
    redirects: bool
    # A rule can log every packet.
    log_all: bool


class FirewallOthers(TypedDict):
    # The program that made them, when their names tell: docker, libvirt, fail2ban or virtualfleet.
    owner: NotRequired[str]
    table: str
    lines: list[str]


class FirewallTrial(TypedDict):
    """The last change, unless it was kept."""

    id: str
    # `applying`, then `waiting` for someone to keep it. Else `undoing`, then
    # `undone`, or `broken` when the node could not go back.
    phase: Literal["applying", "waiting", "undoing", "undone", "broken"]
    # Seconds left to keep it, while it waits.
    remaining: NotRequired[int]
    # Why it was undone: nobody kept it in time, someone canceled it, or it could not be applied.
    cause: NotRequired[Literal["expired", "canceled", "failed"]]
    # The same in words.
    reason: NotRequired[str]
    started: str


class Firewall(TypedDict):
    config: FirewallConfig
    # It changes with the rules, whoever changes them.
    revision: str
    drivers: list[FirewallDriver]
    # VirtualFleet changed it already.
    managed: bool
    others: list[FirewallOthers]
    # A firewall that VirtualFleet does not know how to change, such as firewalld. Nothing can be changed while it runs.
    blocker: NotRequired[str]
    trial: NotRequired[FirewallTrial]


class FirewallClosure(TypedDict):
    protocol: str
    port: int
    families: list[FirewallFamily]
    # What answers there: the SSH of the node, the interface of VirtualFleet, an entrypoint, an instance or another program.
    role: Literal["ssh", "interface", "entrypoint", "instance", "program"]
    name: NotRequired[str]
    # Only for some of those who can come.
    partly: bool


class FirewallPlan(TypedDict):
    # The ports in use that it closes, those of the node that matter most first.
    closes: list[FirewallClosure]
    # You could not come back from where you are.
    session: bool
    # The node would no longer reach the Internet by itself: no name, no update.
    outgoing: bool


class FirewallAnswer(TypedDict):
    # The `id` of the change that is tried.
    trial: str


FirewallEntry = TypedDict(
    "FirewallEntry",
    {
        "at": "str",
        # It was let in.
        "passed": "bool",
        "enter": "NotRequired[str]",
        "leave": "NotRequired[str]",
        "from": "NotRequired[str]",
        "to": "NotRequired[str]",
        "protocol": "NotRequired[str]",
        "port": "NotRequired[int]",
    },
)


class BridgeTrial(TypedDict):
    """The last change of the network, unless it was kept."""

    bridge: str
    card: str
    action: Literal["create", "remove"]
    # `applying`, then `waiting` for someone to keep it. Else `undoing`, then
    # `undone`, or `broken` when the node only has its address back until it
    # starts again.
    phase: Literal["applying", "waiting", "undoing", "undone", "broken"]
    # Seconds left to keep it, while it waits.
    remaining: NotRequired[int]
    # Why it was undone: nobody kept it in time, someone canceled it, or the network did not answer.
    cause: NotRequired[Literal["expired", "canceled", "failed"]]
    # The same in words.
    reason: NotRequired[str]


class Volume(TypedDict):
    name: str
    engine: Engine
    kind: VolumeKind
    ownership: Ownership
    # libvirt storage pool.
    pool: NotRequired[str]
    # For a container volume in a pool, the directory of the node with its files. They stay when the volume is deleted.
    path: NotRequired[str]
    # The most it can hold. Absent without a limit.
    capacity: NotRequired[int]
    # What it takes. Absent while it is not known.
    used: NotRequired[int]
    project: NotRequired[str]
    # The instance that it was made for, which may be gone.
    made_for: NotRequired[str]
    # The instances that have it, running or not.
    used_by: list[str]
    # Other disks only hold their differences with it.
    base: NotRequired[bool]


class VolumeCreate(TypedDict):
    name: str
    # A storage pool of the node. By default, the volume is where Docker keeps its own.
    pool: NotRequired[str]


class VolumeList(TypedDict):
    items: list[Volume]
    warnings: NotRequired[Warnings]


class Pool(TypedDict):
    name: str
    ownership: Ownership
    # Absent unless it is a directory of the node.
    path: NotRequired[str]
    active: bool
    # It holds the images, and the disks that name no pool.
    default: NotRequired[bool]
    capacity: NotRequired[int]
    available: NotRequired[int]
    volumes: int


class PoolList(TypedDict):
    items: list[Pool]


class PoolCreate(TypedDict):
    name: str
    # A directory of the node. It is made if it is missing.
    path: str


class StoredImage(TypedDict):
    type: InstanceType
    id: str
    # Absent when another version has taken it, or when it came from an address.
    name: NotRequired[str]
    title: NotRequired[str]
    # The start of its checksum, empty until it is there.
    version: str
    # Its checksum is the one that its publisher gives.
    verified: NotRequired[bool]
    size: NotRequired[int]
    created_at: NotRequired[str]
    used_by: list[str]
    state: Literal["ready", "downloading", "failed"]
    # `available` when the node does not have the latest version, `old` when
    # it also has a newer one. Without a check, only `old` can be there.
    update: NotRequired[Literal["current", "available", "old"]]
    # Why the last download failed.
    error: NotRequired[str]
    # For a container image: those that do not run the latest version of
    # this name. `updateImage` replaces them.
    outdated: NotRequired[list[str]]


class ImageRenewal(TypedDict):
    # The image of the containers, such as postgres:18.
    name: str


class StoredImageList(TypedDict):
    items: list[StoredImage]
    warnings: NotRequired[Warnings]


class BuildCache(TypedDict):
    # The one whose VM it is in. Nothing for the node.
    project: NotRequired[str]
    # In bytes. What an image holds too does not count.
    size: int
    # What clearing the builds of VirtualFleet alone would free.
    own: int
    # The disk of the cache is mounted with "discard": deleting a lot at once may
    # slow it for hours. Only known on the node.
    discard: NotRequired[bool]


class BuildCacheList(TypedDict):
    # In bytes, the room that what the builds of VirtualFleet left may take on each
    # engine: 0 for no limit. It is a setting.
    limit: int
    items: list[BuildCache]
    warnings: NotRequired[Warnings]


class Registry(TypedDict):
    host: str
    username: str
    changed_at: str


class RegistryList(TypedDict):
    items: list[Registry]


class RegistryChange(TypedDict):
    username: str
    # A password, or better, a token that can only read.
    password: str


class ScriptInput(TypedDict):
    """A value that a script asks for."""

    name: str
    description: NotRequired[str]
    default: NotRequired[str]
    required: bool
    # Neither the state nor the log shows it.
    secret: bool


class Script(TypedDict):
    name: str
    description: NotRequired[str]
    text: str
    inputs: list[ScriptInput]
    changed_at: str


class Backup(TypedDict):
    id: str
    # It is the state of VirtualFleet, and has no instance.
    state: bool
    instance: str
    type: NotRequired[InstanceType]
    group: NotRequired[str]
    # The instance still exists.
    exists: bool
    destination: str
    # The one that asked for it.
    schedule: NotRequired[str]
    # `safety`: made before a restore, to be able to go back. `update`: made before an update.
    reason: Literal["manual", "schedule", "safety", "update"]
    status: Literal["waiting", "running", "succeeded", "failed"]
    # Why it failed. On one that succeeded, what the last check found.
    error: NotRequired[str]
    # In the destination, in bytes.
    size: int
    # While it runs, what was read so far.
    read: NotRequired[int]
    # What the copy is worth. `clean`: the instance was stopped, `frozen`: its files
    # were settled first, `crash`: as after a power cut, which databases and file
    # systems recover from, `live`: files changed during the copy.
    consistency: NotRequired[Literal["clean", "frozen", "crash", "live"]]
    # What the backup does not have.
    warnings: NotRequired[list[str]]
    export: NotRequired[BackupExport]
    trial: NotRequired[BackupTrial]
    created_at: str
    finished_at: NotRequired[str]
    # When VirtualFleet deletes it. Absent when only its schedule decides.
    expires_at: NotRequired[str]
    checked_at: NotRequired[str]


class BackupFiles(TypedDict):
    # `unread` means that the backup must be read to its end first, and `reading` that it goes on.
    state: Literal["ready", "unread", "reading"]
    # What there is to read, in bytes.
    size: NotRequired[int]
    # What was read so far.
    read: NotRequired[int]
    # The directory, as the container has it.
    path: str
    # What it has, the directories first. At most 2000.
    items: list[BackupFile]
    # How many there are.
    total: int


class BackupFile(TypedDict):
    path: str
    # A `hardlink` is the same file as its target. `other` is a socket, a pipe or a device.
    kind: Literal["file", "directory", "link", "hardlink", "other"]
    size: NotRequired[int]
    modified_at: NotRequired[str]
    # Of a link.
    target: NotRequired[str]


class BackupExport(TypedDict):
    """What the instance exported just before the backup. Absent when nothing was asked for."""

    # The one that VirtualFleet knows how to load again. Absent when a command of the user made the export.
    database: NotRequired[DatabaseEngine]
    # In bytes, before the compression.
    size: int
    # Why there is none. The rest of the backup is good.
    error: NotRequired[str]


class BackupTrial(TypedDict):
    """What became of a copy restored from this backup, which had no network and nothing of
    the node, and was deleted at once. Absent when it was not the last one to be tried.
    """

    # `skipped`: the copy could not be made, which says nothing of the backup.
    status: Literal["running", "succeeded", "failed", "skipped"]
    # Why the copy does not start, or was not made.
    error: NotRequired[str]
    # What to know about it, such as what the copy did without.
    notes: NotRequired[list[str]]
    started_at: str
    finished_at: NotRequired[str]


class BackupList(TypedDict):
    items: list[Backup]


class BackupCreate(TypedDict):
    # Not needed when there is only one.
    destination: NotRequired[str]
    mode: NotRequired[BackupMode]


class StateBackupCreate(TypedDict):
    # Not needed when there is only one.
    destination: NotRequired[str]


class Snapshot(TypedDict):
    name: str
    instance: str
    status: SnapshotStatus
    # Made before going back to another one, and deleted at `expires_at`.
    auto: bool
    # The guest had written everything on its disks.
    frozen: bool
    # The VM did not run. Without this nor `frozen`, its disks are as after a power cut.
    off: bool
    # The name of the one before it.
    parent: NotRequired[str]
    # The VM goes on from this one.
    current: bool
    # Those that must be deleted before this one can be.
    needed_by: list[str]
    created_at: str
    expires_at: NotRequired[str]


class SnapshotList(TypedDict):
    items: list[Snapshot]


class SnapshotCreate(TypedDict):
    # Lowercase letters, digits and dashes.
    name: str


class SnapshotRevert(TypedDict):
    # Keep first what the VM holds. Without it nothing brings it back.
    safety: NotRequired[bool]
    # Accept that what runs stops for a while.
    restart: NotRequired[bool]


class BackupRestore(TypedDict):
    # Of a new instance. Without it, the data go back to where they come from.
    name: NotRequired[str]
    # Of the new instance.
    group: NotRequired[str]
    # Save first what the instance holds. Without it nothing brings it back.
    safety: NotRequired[bool]
    # Accept that what runs stops for a while.
    restart: NotRequired[bool]
    # Only load the export of the backup, in a database that runs.
    export: NotRequired[bool]
    # Only put this file, or this directory, back in the container that was saved. Such as /data/notes.txt.
    file: NotRequired[str]
    # With `export`, another instance that exists and runs the same kind of database. By default, the one that was saved.
    into: NotRequired[str]


class BackupDestination(TypedDict):
    name: str
    # The directory, or the address of the bucket: `s3://host/bucket/directory`.
    path: str
    s3: NotRequired[S3Storage]
    # Why nothing can go there now.
    problem: NotRequired[str]
    # Where its disk is mounted. `/` is the disk of the system.
    mount: NotRequired[str]
    # An S3 storage does not tell it.
    free: NotRequired[int]
    capacity: NotRequired[int]
    backups: int
    # Of all its backups.
    size: int
    # Those that save there.
    schedules: list[str]
    # What is good to know, when it was just added.
    notes: NotRequired[list[str]]
    created_at: str


class BackupDestinationList(TypedDict):
    items: list[BackupDestination]
    # Someone took a copy of the key. Until then, losing the node means losing the backups.
    key_saved: bool


class BackupDestinationCreate(TypedDict):
    """Either `path` or `s3`."""

    # The whole path of a directory of the node, such as /mnt/backups.
    path: NotRequired[str]
    s3: NotRequired[S3StorageChange]


class S3Storage(TypedDict):
    """How to reach a bucket. Its keys are never given back."""

    endpoint: str
    region: str
    bucket: str
    prefix: NotRequired[str]
    upload_limit: NotRequired[int]


class S3StorageChange(TypedDict):
    # The address of the storage, such as https://s3.example.org. Without http:// it uses TLS.
    endpoint: str
    # VirtualFleet asks the storage for it when it is absent.
    region: NotRequired[str]
    bucket: str
    # A directory in the bucket, which it may share with other programs or other nodes.
    prefix: NotRequired[str]
    # The ID of the key. Absent together with `secret_key`, a storage that is already known keeps its own.
    access_key: NotRequired[str]
    secret_key: NotRequired[str]
    # In megabits per second. There is none when it is absent or zero.
    upload_limit: NotRequired[int]


class BackupScan(TypedDict):
    # The backups that came back in the list.
    found: int
    # Those that are damaged, or that another key encrypted.
    unreadable: int


BackupScheduleChange = TypedDict(
    "BackupScheduleChange",
    {
        # Not needed when there is only one.
        "destination": "NotRequired[str]",
        # A second destination, which receives the same backups. Each one keeps as many, and one that fails does not stop the other.
        "copy_to": "NotRequired[str]",
        # Save every instance, even those to come.
        "all": "NotRequired[bool]",
        # Instances to leave out of `all`.
        "except": "NotRequired[list[str]]",
        "groups": "NotRequired[list[str]]",
        "instances": "NotRequired[list[str]]",
        # Save the state of VirtualFleet too.
        "state": "NotRequired[bool]",
        # In the time of the node, such as 02:00.
        "time": "str",
        # Every day when empty.
        "days": "NotRequired[list[Weekday]]",
        # How many backups of each instance to keep.
        "keep": "NotRequired[int]",
        # How long to keep them. One goes away when neither `keep` nor `keep_days` holds it, and all of them stay without both.
        "keep_days": "NotRequired[int]",
        "mode": "NotRequired[BackupMode]",
        "paused": "NotRequired[bool]",
        # Restore a backup of each instance in a copy about once a month, to see whether it starts. The copy has no network and nothing of the node, and is deleted at once.
        "trial": "NotRequired[bool]",
    },
)


BackupSchedule = TypedDict(
    "BackupSchedule",
    {
        "name": "str",
        "destination": "str",
        # The second destination, if any.
        "copy_to": "NotRequired[str]",
        "all": "bool",
        "except": "list[str]",
        "groups": "list[str]",
        "instances": "list[str]",
        "state": "bool",
        "time": "str",
        "days": "list[Weekday]",
        "keep": "int",
        "keep_days": "int",
        "mode": "NotRequired[BackupMode]",
        "paused": "bool",
        # Backups are restored in a copy from time to time.
        "trial": "bool",
        # Why it could not run the last time.
        "problem": "NotRequired[str]",
        "last_run_at": "NotRequired[str]",
        "next_run_at": "NotRequired[str]",
    },
)


class BackupScheduleList(TypedDict):
    items: list[BackupSchedule]


class BackupKey(TypedDict):
    key: str


class ScriptList(TypedDict):
    items: list[Script]


class ScriptChange(TypedDict):
    description: NotRequired[str]
    # Without a first line that begins with `#!`, sh runs it.
    text: str


class ScriptRun(TypedDict):
    """A script that a VM runs once, when it is new."""

    # From 1, in the order in which they run.
    number: int
    script: str
    # `skipped`: one before it failed.
    status: Literal["waiting", "running", "succeeded", "failed", "skipped"]
    error: NotRequired[str]
    started_at: NotRequired[str]
    finished_at: NotRequired[str]


class ScriptRunList(TypedDict):
    items: list[ScriptRun]


class RoutineSchedule(TypedDict):
    """Fixed times, in the time of the node."""

    # Such as 02:00. With `every`, the first time of the day.
    time: str
    # In minutes, at least 5, to run several times a day.
    every: NotRequired[int]
    # Every day when empty.
    days: NotRequired[list[Weekday]]


class RoutineChange(TypedDict):
    description: NotRequired[str]
    # Without a first line that begins with `#!`, sh runs it.
    text: str
    # What the script asks for.
    values: NotRequired[dict[str, str]]
    # The one that runs the script, a VM as root. Without it, the script has a container of its own.
    instance: NotRequired[str]
    # Of its own container, debian:stable-slim by default.
    image: NotRequired[str]
    role: NotRequired[RoutineRole]
    schedule: NotRequired[RoutineSchedule]
    # What starts it. After 12 times in an hour, the next ones are skipped: it may start itself.
    events: NotRequired[list[RoutineEvent]]
    # Only the events of these instances, apps or entrypoints.
    about: NotRequired[list[str]]
    # Only the alerts of these kinds.
    alerts: NotRequired[list[AlertKind]]
    # In minutes, 60 by default. The script is then stopped.
    timeout: NotRequired[int]
    # Neither the time nor an event starts it.
    paused: NotRequired[bool]


class Routine(TypedDict):
    name: str
    description: NotRequired[str]
    # Only for an administrator.
    text: NotRequired[str]
    # Only for an administrator, and without the secrets.
    values: NotRequired[dict[str, str]]
    inputs: list[ScriptInput]
    instance: NotRequired[str]
    # The instance that ran it no longer exists.
    gone: NotRequired[bool]
    image: NotRequired[str]
    role: NotRequired[RoutineRole]
    schedule: NotRequired[RoutineSchedule]
    events: list[RoutineEvent]
    about: list[str]
    alerts: list[AlertKind]
    timeout: int
    paused: bool
    next_run_at: NotRequired[str]
    last: NotRequired[Execution]


class RoutineList(TypedDict):
    items: list[Routine]


class Execution(TypedDict):
    # From 1 for each routine.
    number: int
    cause: Literal["demand", "schedule", "event"]
    # Who asked for it.
    by: NotRequired[str]
    event: NotRequired[RoutineEvent]
    # The instance, the app or the entrypoint of the event.
    about: NotRequired[str]
    # `missed`: the server was off at that time. `skipped`: another one was running, or events started too many.
    status: Literal["waiting", "running", "succeeded", "failed", "canceled", "missed", "skipped"]
    error: NotRequired[str]
    created_at: str
    started_at: NotRequired[str]
    finished_at: NotRequired[str]


class ExecutionList(TypedDict):
    items: list[Execution]


class DnsAccess(TypedDict):
    """What opens domains at a DNS provider."""

    name: str
    type: DnsProvider
    region: NotRequired[DnsRegion]
    # Of its keys, when it is known.
    expires_at: NotRequired[str]
    changed_at: str
    # Those that VirtualFleet manages with it.
    domains: list[str]


class DnsAccessList(TypedDict):
    items: list[DnsAccess]


class DnsAccessChange(TypedDict):
    """OVH needs the three keys of an application, IONOS `key_prefix` and
    `key_secret`, Route 53 `access_key_id` and `secret_access_key`, Google Cloud
    `service_account`, which is the JSON file of a key, and Azure `tenant_id`,
    `client_id` and `client_secret`. The others need `token`, which is the secret
    key at Scaleway.
    """

    type: DnsProvider
    region: NotRequired[DnsRegion]
    application_key: NotRequired[str]
    application_secret: NotRequired[str]
    consumer_key: NotRequired[str]
    token: NotRequired[str]
    key_prefix: NotRequired[str]
    key_secret: NotRequired[str]
    access_key_id: NotRequired[str]
    secret_access_key: NotRequired[str]
    service_account: NotRequired[str]
    tenant_id: NotRequired[str]
    client_id: NotRequired[str]
    client_secret: NotRequired[str]


class OpenedDomainList(TypedDict):
    items: list[str]


class Domain(TypedDict):
    name: str
    access: str
    leads_to: LeadsTo
    # What it stands for now, as far as it is known.
    addresses: list[str]
    # Why an address of the node is not known.
    problem: NotRequired[str]
    subdomains: int


class DomainList(TypedDict):
    items: list[Domain]


class DomainChange(TypedDict):
    """What is absent does not change."""

    # Needed for a new one.
    access: NotRequired[str]
    leads_to: NotRequired[LeadsTo]


class DnsRecord(TypedDict):
    type: str
    value: str


class Subdomain(TypedDict):
    host: str
    domain: str
    leads_to: LeadsTo
    # It leads where its domain does.
    inherits: bool
    # By someone, and not only by an entrypoint.
    asked: bool
    # Those that need it.
    entrypoints: list[str]
    # The apps that show their pull requests under it.
    previews: NotRequired[list[str]]
    # Nobody needs it any more.
    removing: NotRequired[bool]
    # `changed`: someone changed its records at the provider, and VirtualFleet leaves
    # them so. `foreign`: VirtualFleet did not make its records, and does not touch them.
    state: Literal["pending", "online", "failed", "changed", "foreign"]
    problem: NotRequired[str]
    # What the provider has, as far as it is known.
    records: list[DnsRecord]


class SubdomainList(TypedDict):
    items: list[Subdomain]


class SubdomainChange(TypedDict):
    leads_to: NotRequired[LeadsTo]


class Forge(TypedDict):
    """An access to the repositories of a forge."""

    name: str
    type: ForgeKind
    url: str
    # Its owner, when the access may read it.
    account: NotRequired[str]
    # A GitHub App, and not a token.
    app: NotRequired[bool]
    # Where to choose the repositories of a GitHub App.
    install_url: NotRequired[str]
    # When it is known.
    expires_at: NotRequired[str]
    changed_at: str
    # The apps that use it.
    apps: NotRequired[list[str]]


class ForgeList(TypedDict):
    items: list[Forge]


MailServer = TypedDict(
    "MailServer",
    {
        "host": "str",
        "port": "int",
        # `tls` protects the connection from the start, usually on port 465, and `starttls` right after, usually on port 587.
        "security": "Literal['tls', 'starttls', 'none']",
        "username": "NotRequired[str]",
        # It never comes out. Give it again when the server or the user name changes.
        "password": "NotRequired[str]",
        "from": "str",
        "to": "list[str]",
    },
)


class ChannelChange(TypedDict):
    type: ChannelType
    # Of the webhook of Discord, of Slack or of your own, or of the topic of ntfy. It is a secret: who knows it can write there.
    url: NotRequired[str]
    # For a webhook, signs what it receives: the header `X-VirtualFleet-Signature` is `sha256=` with the HMAC-SHA256 of the body. For ntfy, the access token, if the topic asks for one. For Telegram, the token of the bot.
    secret: NotRequired[str]
    # Of Telegram: the number of the discussion, or the @name of a public channel.
    chat: NotRequired[str]
    mail: NotRequired[MailServer]
    # All of them when empty.
    kinds: NotRequired[list[AlertKind]]
    # Do not tell when an alert ends.
    only_new: NotRequired[bool]
    paused: NotRequired[bool]
    language: NotRequired[Language]


class Channel(TypedDict):
    name: str
    type: ChannelType
    # The host that receives the messages, the discussion of Telegram, or who receives the e-mails.
    target: str
    # A secret or a token is kept.
    signed: bool
    # Of Telegram.
    chat: NotRequired[str]
    mail: NotRequired[MailServer]
    # All of them when empty.
    kinds: list[AlertKind]
    only_new: bool
    paused: bool
    language: Language
    # Of the last message that went through.
    sent_at: NotRequired[str]
    # Why the last one did not go through. VirtualFleet tries again for a day.
    error: NotRequired[str]
    failing_since: NotRequired[str]


class ChannelList(TypedDict):
    items: list[Channel]


class ForgeChange(TypedDict):
    type: ForgeKind
    # Of its home page. github.com or gitlab.com when absent.
    url: NotRequired[str]
    token: str


class Repository(TypedDict):
    address: str
    # With its owner.
    name: str
    description: NotRequired[str]
    # The main one.
    branch: str
    private: bool
    changed_at: NotRequired[str]


class RepositoryList(TypedDict):
    items: list[Repository]
    # There are others, that a search finds.
    more: bool


class GithubAppCreate(TypedDict):
    # Of the access in VirtualFleet.
    name: str
    # The one that will own the App. The account of the user when absent.
    organization: NotRequired[str]
    # The page of this interface where GitHub sends the browser back.
    page: str


class GithubAppManifest(TypedDict):
    # Where to send the manifest, in the field `manifest` of a form.
    url: str
    manifest: str
    state: str


class GithubAppFinish(TypedDict):
    state: str
    code: str


class Hook(TypedDict):
    # To add to the address of this server. It is a secret.
    path: str


class Offer(TypedDict):
    """A new version that waits for someone to accept it."""

    branch: NotRequired[str]
    tag: NotRequired[str]
    # To give to `deploy`.
    commit: str


class Suggestion(TypedDict):
    kind: SuggestionKind
    # Of the argument or of the variable, or the path of the volume. Absent for a port.
    name: NotRequired[str]
    # What the repository gives, or the name that the volume would have. Absent when it gives none, and for a secret.
    value: NotRequired[str]
    # The port that the app has.
    before: NotRequired[str]
    # Its value must not be shown, and has to be given.
    secret: NotRequired[bool]
    # The one that asks for it.
    file: str


class SuggestionAnswer(TypedDict):
    kind: SuggestionKind
    name: NotRequired[str]
    # Instead of the one of the suggestion.
    value: NotRequired[str]
    # A secret of the group of the project, instead of a value.
    secret: NotRequired[str]


class SuggestionAnswers(TypedDict):
    accept: NotRequired[list[SuggestionAnswer]]
    ignore: NotRequired[list[SuggestionAnswer]]


class Group(TypedDict):
    name: str
    # It is the one of a project.
    project: bool
    created_at: str
    description: NotRequired[str]
    # The network of the new containers that name none. Empty for the one of everybody.
    container_network: NotRequired[str]
    # The same for the VMs.
    vm_network: NotRequired[str]
    # The storage pool of the disks of the new VMs that name none.
    pool: NotRequired[str]
    # What the instances may ask for together, whether they run or not. 0 for no limit.
    max_vcpu: NotRequired[float]
    # In bytes. 0 for no limit.
    max_memory: NotRequired[int]
    # For the disks of the VMs, in bytes. 0 for no limit.
    max_disk: NotRequired[int]
    # Replicas included. 0 for no limit.
    max_instances: NotRequired[int]
    # It is for the previews of a project: it stays isolated, and goes away with them.
    previews: NotRequired[bool]
    # The instances are on a network that no other group reaches.
    isolated: bool
    # Whether the network of an isolated group leads to the Internet.
    internet: bool
    usage: GroupUsage
    # How many of its instances run.
    running: int
    # The containers without a limit of vCPU or of memory, which the usage does not show.
    unlimited: NotRequired[list[str]]
    # Those that only this group has. They are made with its first instance.
    networks: list[GroupNetwork]
    # The instances that are not on the network of the group, though it is isolated.
    outside: NotRequired[list[str]]


class GroupNetwork(TypedDict):
    name: str
    type: InstanceType


class GroupUsage(TypedDict):
    """What the instances of a group ask for, whether they run or not. One that is
    inside another only counts as one: it lives on what the other has.
    """

    vcpu: float
    memory: int
    disk: int
    instances: int


class SharedSecret(TypedDict):
    """A value that the containers and the apps of a group use by its name."""

    group: str
    name: str
    description: NotRequired[str]
    created_at: str
    # The last change of its value.
    changed_at: str
    uses: list[SharedSecretUse]


class SharedSecretUse(TypedDict):
    """A container, or an app, some of whose variables or files are the secret."""

    instance: NotRequired[str]
    app: NotRequired[str]
    variables: list[str]
    # Their paths in the container.
    files: NotRequired[list[str]]
    # It still has an earlier value: relaunch it.
    stale: bool


class SharedSecretList(TypedDict):
    items: list[SharedSecret]


class SharedSecretCreate(TypedDict):
    # Letters, digits, dots, dashes and underscores. It never changes.
    name: str
    value: str
    description: NotRequired[str]


class SharedSecretChange(TypedDict):
    """Only what changes."""

    value: NotRequired[str]
    description: NotRequired[str]


class SharedSecretValue(TypedDict):
    value: str


class SecretRelaunch(TypedDict):
    """Everything that is stale, when both are absent."""

    instances: NotRequired[list[str]]
    apps: NotRequired[list[str]]


class SecretRelaunched(TypedDict):
    operations: list[Operation]
    releases: list[SecretRelease]


class SecretRelease(TypedDict):
    app: str
    release: Release


class GroupList(TypedDict):
    items: list[Group]


class GroupCreate(TypedDict):
    # Lowercase letters, digits and dashes. It never changes.
    name: str
    description: NotRequired[str]
    # The network of the new containers that name none. Empty for the one of everybody.
    container_network: NotRequired[str]
    # The same for the VMs.
    vm_network: NotRequired[str]
    # The storage pool of the disks of the new VMs that name none.
    pool: NotRequired[str]
    # What the instances may ask for together, whether they run or not. 0 for no limit.
    max_vcpu: NotRequired[float]
    # In bytes. 0 for no limit.
    max_memory: NotRequired[int]
    # For the disks of the VMs, in bytes. 0 for no limit.
    max_disk: NotRequired[int]
    # Replicas included. 0 for no limit.
    max_instances: NotRequired[int]
    # The instances are on a network that no other group reaches.
    isolated: NotRequired[bool]
    # Whether the network of an isolated group leads to the Internet.
    internet: NotRequired[bool]


class GroupChange(TypedDict):
    """Only what changes."""

    description: NotRequired[str]
    # The network of the new containers that name none. Empty for the one of everybody.
    container_network: NotRequired[str]
    # The same for the VMs.
    vm_network: NotRequired[str]
    # The storage pool of the disks of the new VMs that name none.
    pool: NotRequired[str]
    # What the instances may ask for together, whether they run or not. 0 for no limit.
    max_vcpu: NotRequired[float]
    # In bytes. 0 for no limit.
    max_memory: NotRequired[int]
    # For the disks of the VMs, in bytes. 0 for no limit.
    max_disk: NotRequired[int]
    # Replicas included. 0 for no limit.
    max_instances: NotRequired[int]
    # The instances are on a network that no other group reaches.
    isolated: NotRequired[bool]
    # Whether the network of an isolated group leads to the Internet.
    internet: NotRequired[bool]


class GroupCopy(TypedDict):
    # The name of the new group.
    name: str


class GroupChanged(TypedDict):
    group: Group
    operations: list[Operation]


class Project(TypedDict):
    name: str
    description: NotRequired[str]
    # Whether its instances have a network of their own, which no other project
    # reaches. It is a rule of the group of the project, and changes with it.
    isolated: bool
    rights: NotRequired[Rights]
    vm: NotRequired[ProjectVm]
    created_at: str
    apps: list[App]


class ProjectList(TypedDict):
    items: list[Project]


class ProjectCreate(TypedDict):
    # Lowercase letters, digits and dashes.
    name: str
    description: NotRequired[str]
    # Gives its instances a network of their own. A group that already has the
    # name of the project keeps its rules, whatever is asked here.
    isolated: NotRequired[bool]
    vm: NotRequired[ProjectVmCreate]


class ProjectVm(TypedDict):
    """The VM where the project builds and runs everything. Absent when its apps run
    on the node itself, or when the VM is gone.
    """

    name: str
    state: InstanceState
    # Whether an app with a script can have its VMs in it, which takes nested virtualization.
    runs_vms: bool


class ProjectVmCreate(TypedDict):
    """Gives the project a VM of its own, whatever it is: `{}` has the usual size.
    Everything that the project deploys is built and runs in it. This cannot
    change afterwards, but the settings of the VM can.
    """

    # 2 when it is absent.
    vcpu: NotRequired[int]
    # In bytes, 4 GiB when it is absent.
    memory: NotRequired[int]
    # In bytes, 40 GiB when it is absent.
    disk: NotRequired[int]
    ssh_keys: NotRequired[list[str]]


class ProjectChange(TypedDict):
    """Only what changes."""

    description: NotRequired[str]
    rights: NotRequired[Rights]


class AppService(TypedDict):
    """A service of a file of Compose."""

    name: str
    # The name of its container. Absent when there is none.
    instance: NotRequired[str]
    state: NotRequired[InstanceState]
    health: NotRequired[AppHealth]


class AppMachine(TypedDict):
    """What the VM of each version has, whatever its script asks for. What is absent
    is up to the script, up to what was accepted the first time.
    """

    image: NotRequired[str]
    vcpu: NotRequired[int]
    memory: NotRequired[int]
    disk: NotRequired[int]
    # The size of the disk that goes from one version to the next, in /data.
    data: NotRequired[int]
    network: NotRequired[str]
    ssh_keys: NotRequired[list[str]]


class AppMachineChange(TypedDict):
    """Only what changes, from the next version. 0 or an empty value leaves it to the script again."""

    image: NotRequired[str]
    vcpu: NotRequired[int]
    memory: NotRequired[int]
    disk: NotRequired[int]
    data: NotRequired[int]
    network: NotRequired[str]
    ssh_keys: NotRequired[list[str]]


class App(TypedDict):
    """What VirtualFleet deploys from one repository, or an app of the catalog."""

    name: str
    project: str
    # Empty for an app of the catalog.
    repository: str
    branch: str
    # The app of the catalog that it is. `args` are then its settings.
    template: NotRequired[str]
    # The major version that it stays on, with a template.
    line: NotRequired[str]
    # The versions that `updateApp` can go to.
    updates: NotRequired[list[CatalogLine]]
    # The apps of the catalog that it uses. It receives their addresses and their passwords.
    links: NotRequired[list[AppLink]]
    # The apps that are linked to it.
    used_by: NotRequired[list[str]]
    # The access that opens the repository. Absent when it is public.
    forge: NotRequired[str]
    trigger: Trigger
    # Of the tags to follow, such as `v*`.
    pattern: NotRequired[str]
    # A new version waits for someone, in `offer`.
    approve: NotRequired[bool]
    # Nothing is deployed by itself, since an earlier version was put back.
    paused: NotRequired[bool]
    offer: NotRequired[Offer]
    # What the Dockerfile of the last version asks for, and that the app does not
    # have. Nothing changes until someone answers.
    suggestions: NotRequired[list[Suggestion]]
    # The last time that VirtualFleet read the repository, since it started.
    looked_at: NotRequired[str]
    # Why the repository cannot be read.
    repository_error: NotRequired[str]
    # The file of Compose, from the root of the repository. Absent with a Dockerfile.
    compose: NotRequired[str]
    # The service of the file to publish. The one that needs the others when absent.
    service: NotRequired[str]
    # Those of the file, in the order in which they start.
    services: NotRequired[list[AppService]]
    # The script that sets up a VM for each version. Absent with a Dockerfile or a file of Compose.
    script: NotRequired[str]
    vm: NotRequired[AppMachine]
    # From the root of the repository. Dockerfile, in the context, when absent.
    dockerfile: NotRequired[str]
    # The directory that the build sees. All of the repository when absent.
    context: NotRequired[str]
    # The stage of the Dockerfile to stop at.
    target: NotRequired[str]
    args: NotRequired[dict[str, str]]
    # The secrets of the build. Their values never come out.
    secret_names: NotRequired[list[str]]
    # More of them, with the name of the secret of its group that each one is.
    shared_secrets: NotRequired[dict[str, str]]
    # The port that the program listens on. It must answer before a version goes online.
    port: NotRequired[int]
    # How many earlier versions keep their image, or their VM.
    keep: int
    # Where the first version will be published. Absent once it is: see the entrypoints.
    domain: NotRequired[str]
    https: NotRequired[bool]
    # It shows its pull requests: see `getPreviews`.
    previews: NotRequired[bool]
    preview: NotRequired[PreviewOf]
    created_at: str
    # The name of its container or of its VM. Absent when there is none.
    instance: NotRequired[str]
    state: NotRequired[InstanceState]
    health: NotRequired[AppHealth]
    # The version online.
    live: NotRequired[Release]
    # The last version, unless it was skipped or canceled.
    latest: NotRequired[Release]
    # The one that waits while another is on its way.
    next: NotRequired[Release]


class PreviewOf(TypedDict):
    """What this app is the preview of. VirtualFleet looks after it."""

    # The name of the app that has previews.
    app: str
    # What names it among the previews of the app.
    key: str
    kind: PreviewKind
    # Of the pull request, or 0.
    number: int
    # Of the pull request, or the name of the branch or of the tag, or the start of the commit.
    title: str
    author: NotRequired[str]
    # Of its page at the forge.
    url: NotRequired[str]
    # Where the preview is, once a version is online.
    address: str


class Previews(TypedDict):
    enabled: bool
    # Their addresses are right under it: `app-12.preview.example.org`.
    domain: str
    # How many previews the app has at the same time, at most.
    max: int
    # How long a preview stays without a commit.
    days: int
    triggers: PreviewTriggers
    # The names of those of the previews. Their values never come out.
    variables: list[str]
    # The variables that the app has and the previews do not. A preview fails until each has a value, even an empty one.
    missing: list[str]
    # The one of their instances, isolated. Absent in the VM of a project.
    group: NotRequired[str]
    # Why the pull requests cannot be read. Nothing is deleted meanwhile.
    error: NotRequired[str]
    # The last time that VirtualFleet read the pull requests, since it started.
    looked_at: NotRequired[str]
    # The databases of the app that VirtualFleet can fill for the previews. The rest of what it is linked to is new and empty in each.
    databases: list[PreviewDatabase]
    subdomain: NotRequired[Subdomain]
    # The one of all the addresses. Absent until the first preview is online.
    certificate: NotRequired[EntrypointCertificate]
    # The open pull requests, and what else has a preview or is about to, the last changed first.
    items: list[PullRequest]


class PullRequest(TypedDict):
    """An open pull request, or the branch, the tag or the commit of a preview."""

    # What names it among the previews of the app: the number of a pull request, or such as `b-develop`.
    key: str
    kind: PreviewKind
    # Of the pull request, or 0.
    number: int
    # Of the pull request, or the name of the branch or of the tag, or the start of the commit.
    title: str
    author: NotRequired[str]
    # Of its page at the forge.
    url: NotRequired[str]
    # Empty for a tag and for a commit.
    branch: str
    commit: str
    # It comes from another repository.
    fork: bool
    # Someone asked for this preview, which no trigger would make.
    manual: bool
    # The preview has an older commit: this one waits for someone to deploy it.
    waiting: bool
    updated_at: str
    # Its preview.
    app: NotRequired[App]
    address: NotRequired[str]
    # When the preview goes away, without another commit.
    until: NotRequired[str]
    # Why there is no preview. `soon`: it is about to come. `fork`: anyone could run
    # something on this node. `limit`: there are enough of them. `idle`: no commit for
    # a while. `left`: it was deleted, or too old, until the next commit. `draft` and
    # `label`: the triggers do not want it. `manual`: only by hand.
    reason: NotRequired[Literal["soon", "fork", "limit", "idle", "left", "draft", "label", "manual"]]
    # Why the preview could not be made or changed.
    problem: NotRequired[str]


class PreviewsChange(TypedDict):
    """Only what changes."""

    enabled: NotRequired[bool]
    # Under a domain that VirtualFleet manages, and only for the previews.
    domain: NotRequired[str]
    max: NotRequired[int]
    days: NotRequired[int]
    triggers: NotRequired[PreviewTriggersChange]
    # For the program and for the build. A null value takes the variable away. The
    # others stay.
    variables: NotRequired[dict[str, str | None]]
    # Those that change. The others stay as they are.
    databases: NotRequired[list[PreviewDatabaseChange]]


class PreviewTriggers(TypedDict):
    """What gets a preview by itself."""

    # Each open pull request.
    pulls: bool
    # Even those that are drafts.
    drafts: bool
    # The one that a pull request must have, if any.
    label: str
    # Patterns such as `develop` or `feat/*`, where a star does not go over a `/`. A branch that has an open pull request only has the preview of it, and the branch that the app follows has none.
    branches: list[str]
    # A pattern such as `v*-rc*`. Only the newest version has a preview.
    tags: str
    # Each new commit is deployed. If not, it waits for someone.
    follow: bool


class PreviewTriggersChange(TypedDict):
    """Only what changes."""

    pulls: NotRequired[bool]
    drafts: NotRequired[bool]
    # Empty for any pull request.
    label: NotRequired[str]
    # Replaces the whole list.
    branches: NotRequired[list[str]]
    # Empty for none.
    tags: NotRequired[str]
    follow: NotRequired[bool]


class PreviewStart(TypedDict):
    """One of the three."""

    branch: NotRequired[str]
    tag: NotRequired[str]
    # Its 40 characters.
    commit: NotRequired[str]


PreviewDatabase = TypedDict(
    "PreviewDatabase",
    {
        # The app of the catalog that it is, or `compose/` and the name of a service.
        "name": "str",
        # `postgresql` or `mariadb`, which also stands for MySQL.
        "engine": "str",
        "mode": "PreviewDatabaseMode",
        # The app of the catalog that holds the staging data.
        "from": "NotRequired[str]",
        # It begins again with each version, instead of staying from one commit to the next.
        "renew": "bool",
        # Where the SQL script is in the repository.
        "script": "NotRequired[str]",
        # The SQL that a copy goes through before the preview can read it.
        "clean": "NotRequired[str]",
        # The largest database that is copied, in bytes.
        "limit": "int",
    },
)


# Only what changes. Another mode also gives `renew` the value that is usual for it.
PreviewDatabaseChange = TypedDict(
    "PreviewDatabaseChange",
    {
        "name": "str",
        "mode": "NotRequired[PreviewDatabaseMode]",
        # An app of the same project and of the same kind, that no other app uses.
        "from": "NotRequired[str]",
        "renew": "NotRequired[bool]",
        "script": "NotRequired[str]",
        "clean": "NotRequired[str]",
        # 5 GiB when it is 0.
        "limit": "NotRequired[int]",
    },
)


class PreviewsPassword(TypedDict):
    # A new one is made when it is empty.
    password: NotRequired[str]


class AppChange(TypedDict):
    """Only what changes. An empty value goes back to the default one."""

    repository: NotRequired[str]
    branch: NotRequired[str]
    # A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
    # variables. An app keeps its kind.
    compose: NotRequired[str]
    # The service of the file to publish. `port` is its own.
    service: NotRequired[str]
    # A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
    # VM, where it runs once, as root. `args` and `secrets` are its variables. An app
    # keeps its kind.
    script: NotRequired[str]
    vm: NotRequired[AppMachineChange]
    dockerfile: NotRequired[str]
    context: NotRequired[str]
    target: NotRequired[str]
    # A null value takes the argument away. The others stay.
    args: NotRequired[dict[str, str | None]]
    # For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
    # value takes the secret away. The others stay.
    secrets: NotRequired[dict[str, str | None]]
    # More of `secrets`, whose values are those of secrets of the group of the
    # project: it gives the name of the secret of each one. A variable has one
    # origin: the last choice counts. A null value takes it away. The others stay.
    shared_secrets: NotRequired[dict[str, str | None]]
    port: NotRequired[int]
    keep: NotRequired[int]
    # The name of an access. Empty for a public repository.
    forge: NotRequired[str]
    # `commit` for a new app, when absent.
    trigger: NotRequired[Trigger]
    # Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
    # count when it has a dash.
    pattern: NotRequired[str]
    approve: NotRequired[bool]
    # Stop to deploy by itself for a while, or go on.
    paused: NotRequired[bool]
    # All the apps of the catalog that it uses, in its project. The app receives
    # their variables, and reaches them by name.
    links: NotRequired[list[AppLinkCreate]]


class AppCreate(TypedDict):
    repository: str
    branch: NotRequired[str]
    # A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
    # variables. An app keeps its kind.
    compose: NotRequired[str]
    # The service of the file to publish. `port` is its own.
    service: NotRequired[str]
    # A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
    # VM, where it runs once, as root. `args` and `secrets` are its variables. An app
    # keeps its kind.
    script: NotRequired[str]
    vm: NotRequired[AppMachineChange]
    dockerfile: NotRequired[str]
    context: NotRequired[str]
    target: NotRequired[str]
    # A null value takes the argument away. The others stay.
    args: NotRequired[dict[str, str | None]]
    # For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
    # value takes the secret away. The others stay.
    secrets: NotRequired[dict[str, str | None]]
    # More of `secrets`, whose values are those of secrets of the group of the
    # project: it gives the name of the secret of each one. A variable has one
    # origin: the last choice counts. A null value takes it away. The others stay.
    shared_secrets: NotRequired[dict[str, str | None]]
    port: NotRequired[int]
    keep: NotRequired[int]
    # The name of an access. Empty for a public repository.
    forge: NotRequired[str]
    # `commit` for a new app, when absent.
    trigger: NotRequired[Trigger]
    # Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
    # count when it has a dash.
    pattern: NotRequired[str]
    approve: NotRequired[bool]
    # Stop to deploy by itself for a while, or go on.
    paused: NotRequired[bool]
    # All the apps of the catalog that it uses, in its project. The app receives
    # their variables, and reaches them by name.
    links: NotRequired[list[AppLinkCreate]]
    # Also the name of its container.
    name: str
    # Where to publish the app once its first version is online. It takes a port, which a script may tell.
    domain: NotRequired[str]
    # With an automatic certificate.
    https: NotRequired[bool]
    settings: NotRequired[InstanceSettings]


class DatabaseUsers(TypedDict):
    app: str
    project: str
    engine: Literal["postgresql", "mariadb"]
    # Its name in the server.
    database: str
    users: list[DatabaseUser]
    roles: list[DatabaseUser]


class DatabaseUser(TypedDict):
    # With its host when MariaDB restricts it, as in `lea@localhost`.
    name: str
    # `main` is the user that the database was made with, and `system` one that the database needs. Neither can change.
    kind: Literal["main", "system", "user", "role"]
    disabled: bool
    profile: DatabaseProfile
    # Those that it has, and that give it more.
    roles: list[str]
    # What someone gave it by hand.
    rights: list[DatabaseRight]
    # How many others it has.
    more_rights: NotRequired[int]
    # The tables and the other objects that are its own in PostgreSQL. In MariaDB, the views and the routines that run with its rights.
    owns: NotRequired[int]
    # It owns something in another database of the same server.
    owns_elsewhere: NotRequired[bool]
    # The secret of the project that has its password, when VirtualFleet gave it.
    secret: NotRequired[str]
    # The apps that are linked to the database with this user.
    apps: NotRequired[list[str]]


class DatabaseRight(TypedDict):
    kind: Literal["server", "database", "schema", "table", "routine", "member"]
    # As in SQL. For `member`, a role that VirtualFleet does not manage.
    on: NotRequired[str]
    privileges: list[str]


class DatabaseUserCreate(TypedDict):
    # Lowercase letters, digits and underscores.
    name: str
    profile: NotRequired[DatabaseProfile]
    # One at most in MariaDB.
    roles: NotRequired[list[str]]


class DatabaseUserChange(TypedDict):
    profile: NotRequired[DatabaseProfile]
    # All of them: one that is missing is taken away.
    roles: NotRequired[list[str]]
    disabled: NotRequired[bool]


class DatabaseRoleCreate(TypedDict):
    # Lowercase letters, digits and underscores.
    name: str
    profile: DatabaseProfile


class DatabaseRoleChange(TypedDict):
    profile: DatabaseProfile


class AppLinkCreate(TypedDict):
    app: str
    # Of the names of the variables, such as `STATS_`, when two apps give the same ones.
    prefix: NotRequired[str]
    # The user of this database that the app connects with, whose password VirtualFleet gave. The main one when absent.
    user: NotRequired[str]


class AppLink(TypedDict):
    app: str
    prefix: NotRequired[str]
    # Of the database. The main one when absent.
    user: NotRequired[str]
    # Their names.
    variables: list[str]


class AppUpdateStart(TypedDict):
    # A major version of `updates`. Its own when absent.
    line: NotRequired[str]
    # Of the backup. The only one when absent.
    destination: NotRequired[str]
    # Do not save the data first.
    without_backup: NotRequired[bool]


class AppAccess(TypedDict):
    url: NotRequired[str]
    # To log in for the first time.
    values: list[AccessValue]
    # The variables of the apps that are linked to it.
    gives: list[AccessValue]


class AccessValue(TypedDict):
    name: str
    label: NotRequired[Text]
    value: str
    secret: bool


class Text(TypedDict):
    """The same text in each language."""

    en: str
    fr: str


class Catalog(TypedDict):
    items: list[CatalogApp]


class CatalogLine(TypedDict):
    # The major version. For the community, a number that changes when the data may not open anymore.
    line: str
    version: str


class CatalogApp(TypedDict):
    name: str
    title: str
    summary: Text
    category: Literal["database", "storage", "tools", "security", "ai", "analytics", "automation", "business", "communication", "development", "media", "monitoring", "web"]
    website: str
    # Empty when it is not known.
    license: str
    # It comes from a public collection, and nobody has tried it with VirtualFleet.
    # It asks for no right.
    community: NotRequired[bool]
    # For the community, the template that it was made from.
    source: NotRequired[str]
    # The name of its file, under `/logos/` of the web interface.
    logo: NotRequired[str]
    # For the community, all that it downloads.
    images: NotRequired[list[str]]
    # For the community, what keeps its data.
    volumes: NotRequired[list[str]]
    # The major versions. The first one is the one to choose.
    lines: list[CatalogLine]
    domain: Literal["none", "optional", "required"]
    # It does not work without.
    https: NotRequired[bool]
    questions: list[CatalogQuestion]
    # The variables for the apps that are linked to it.
    gives: list[str]
    # What to know before and after.
    note: NotRequired[Text]


class CatalogQuestion(TypedDict):
    name: str
    label: Text
    hint: NotRequired[Text]
    # Without one, the answer is required, unless it is optional.
    default: NotRequired[str]
    # The answer may be empty.
    optional: NotRequired[bool]
    # The answer is `true` or `false`.
    option: bool
    # It cannot change after the installation.
    fixed: NotRequired[bool]


class Installation(TypedDict):
    # Also its address for the apps that are linked to it.
    name: str
    template: str
    # The first one when absent.
    line: NotRequired[str]
    answers: NotRequired[dict[str, str]]
    domain: NotRequired[str]
    # With an automatic certificate.
    https: NotRequired[bool]


class Deployment(TypedDict):
    # Its 40 characters. The last one of what the app follows when absent. Who is not an administrator may only give one of the last 1000 of its branch, or one of the tags that it follows.
    commit: NotRequired[str]
    # Accept all that the script asks for its VM, now and later.
    accept: NotRequired[bool]


class Release(TypedDict):
    """One version of an app."""

    number: int
    status: ReleaseStatus
    branch: NotRequired[str]
    tag: NotRequired[str]
    commit: NotRequired[str]
    # The first line of the commit.
    message: NotRequired[str]
    author: NotRequired[str]
    committed_at: NotRequired[str]
    # The earlier version that it puts back.
    restores: NotRequired[int]
    # Absent once it is deleted.
    image: NotRequired[str]
    error: NotRequired[str]
    missing: NotRequired[Rights]
    # It failed because its script asks for a larger VM than what was accepted.
    asks_more: NotRequired[bool]
    actor: Actor
    created_at: str
    started_at: NotRequired[str]
    finished_at: NotRequired[str]


class ReleaseList(TypedDict):
    items: list[Release]


class RepositoryCheck(TypedDict):
    repository: str
    # The name of an access. Absent for a public repository.
    forge: NotRequired[str]


class RepositoryRefs(TypedDict):
    # The main branch.
    default: NotRequired[str]
    branches: list[str]
    tags: list[str]


class OutlineRequest(TypedDict):
    repository: str
    # The name of an access. Absent for a public repository.
    forge: NotRequired[str]
    # The main one when absent.
    branch: NotRequired[str]
    # Instead of the branch.
    tag: NotRequired[str]
    # The file of Compose to read. The most likely one when absent.
    compose: NotRequired[str]


class Outline(TypedDict):
    # The most likely one first.
    compose_files: list[str]
    dockerfiles: list[str]
    # What each Dockerfile asks for, in the same order.
    images: list[OutlineImage]
    # Those that set up a VM. The most likely one first.
    scripts: list[OutlineScript]
    # The file that was read, if any.
    compose: NotRequired[str]
    # Why VirtualFleet cannot deploy this file as it is.
    problem: NotRequired[str]
    # In the order in which they start.
    services: list[OutlineService]
    variables: list[OutlineVariable]
    # What an administrator has to grant to the project.
    needs: list[OutlineNeed]
    # What VirtualFleet does in its own way.
    notes: list[OutlineNote]


class OutlineImage(TypedDict):
    file: str
    # Why it cannot be read.
    problem: NotRequired[str]
    # The arguments of the build.
    args: list[OutlineArg]
    # The build stops at the last one, unless `target` names another.
    stages: list[OutlineStage]
    # The file that gives `variables`, such as .env.example.
    example: NotRequired[str]
    # The ones that the program expects.
    variables: list[OutlineExample]


class OutlineArg(TypedDict):
    name: str
    default: NotRequired[str]
    # It has a default, which may be empty.
    optional: bool


class OutlineStage(TypedDict):
    name: NotRequired[str]
    # In TCP. The first one is the most likely.
    ports: list[int]
    # The paths that it keeps data in.
    volumes: list[str]
    # The names of the variables that it sets.
    env: list[str]


class OutlineExample(TypedDict):
    name: str
    # Absent for a secret.
    default: NotRequired[str]
    secret: bool


class OutlineScript(TypedDict):
    file: str
    image: NotRequired[str]
    vcpu: NotRequired[int]
    memory: NotRequired[int]
    disk: NotRequired[int]
    data: NotRequired[int]
    port: NotRequired[int]
    # Why it cannot be used as it is.
    problem: NotRequired[str]


class OutlineService(TypedDict):
    name: str
    # Absent when it is built from the repository.
    image: NotRequired[str]
    builds: bool
    # The ones that it listens on, as far as the file tells.
    ports: list[int]


class OutlineVariable(TypedDict):
    name: str
    # The value that the repository gives.
    default: NotRequired[str]
    # Nothing gives it a value: the app must.
    required: bool


class OutlineNeed(TypedDict):
    right: Right
    service: str
    # Such as /dev/ttyUSB0.
    what: str


class OutlineNote(TypedDict):
    code: Literal["ignored", "read_only", "volume", "one_network", "unpublished", "skipped", "volume_named"]
    service: NotRequired[str]
    what: NotRequired[str]


class ImageFetch(TypedDict):
    type: InstanceType
    name: str


class AdoptionCreate(TypedDict):
    instances: list[AdoptionChoice]
    # `default` when absent.
    group: NotRequired[str]
    # Accept that they stop for a while.
    restart: NotRequired[bool]


AdoptionChoice = TypedDict(
    "AdoptionChoice",
    {
        "name": "str",
        "type": "NotRequired[InstanceType]",
        # Its new name. When absent, the one it has if it follows the rules, or one close to it.
        "as": "NotRequired[str]",
    },
)


class AdoptionPlan(TypedDict):
    group: str
    # In the order of the work.
    items: list[AdoptionItem]
    # What keeps the adoption from starting.
    problems: list[AdoptionProblem]
    # The longest pause of an instance, estimated, in seconds.
    pause: int
    # The Docker Compose projects that the instances leave.
    projects: list[ComposeProject]


AdoptionItem = TypedDict(
    "AdoptionItem",
    {
        "name": "str",
        # The name that it takes.
        "as": "str",
        "type": "InstanceType",
        # Docker Compose project.
        "project": "NotRequired[str]",
        # A copy takes its place, with the same volumes.
        "recreated": "bool",
        "running": "bool",
        # How long it should be unreachable, in seconds. 0 when it does not stop.
        "pause": "int",
        # The container whose network it uses, by its new name.
        "holder": "NotRequired[str]",
        # The containers that use its network, by their new names.
        "sharers": "list[str]",
        "volumes": "list[Mount]",
        # The volumes that VirtualFleet made for it, before it lost its state: deleting it deletes them. The others always stay.
        "owned": "NotRequired[list[str]]",
        "ports": "list[Port]",
        # How many environment variables it has.
        "variables": "int",
        "networks": "list[str]",
        "image": "NotRequired[str]",
        # The name of its image now leads to another version. It keeps the one it has.
        "image_moved": "NotRequired[bool]",
        # Some of the files written outside of the volumes, which the copy will not have.
        "lost": "NotRequired[list[str]]",
        # How many such files there are.
        "lost_count": "NotRequired[int]",
        # A setting that VirtualFleet would refuse in a new instance. It stays.
        "warning": "NotRequired[str]",
    },
)


class AdoptionProblem(TypedDict):
    # `needs_holder`: it uses the network of `other`, which must be adopted
    # too. `needs_sharer`: `other` uses its network. `used_by_virtualfleet`: so
    # does `other`, which VirtualFleet manages. `group`: the group does not let it in.
    code: Literal["needs_holder", "needs_sharer", "used_by_virtualfleet", "name", "name_taken", "group", "swarm", "auto_remove", "shares_more", "paused", "transient"]
    instance: str
    other: NotRequired[str]
    message: str


class ComposeProject(TypedDict):
    name: str
    # Its files, which would create the containers a second time.
    files: list[str]
    # Its containers that are not adopted.
    rest: list[str]


class AdoptionList(TypedDict):
    items: list[Adoption]


class Adoption(TypedDict):
    id: str
    group: str
    # `paused`: a step failed, and someone must decide.
    status: Literal["running", "paused", "done", "undone"]
    # The instances go back to what they were.
    undoing: bool
    can_undo: bool
    actor: NotRequired[Actor]
    created_at: str
    finished_at: NotRequired[str]
    # In the order of the work.
    items: list[AdoptionStep]


class AdoptionStep(TypedDict):
    name: str
    # The name it had.
    former: str
    type: InstanceType
    recreated: bool
    # `adopted`: it works, and what it was is still there. `settled`: what
    # it was is gone. `released`: it is back as it was.
    status: Literal["waiting", "adopting", "adopted", "settling", "settled", "releasing", "released"]
    # Why the last attempt failed.
    failure: NotRequired[str]


class Event(TypedDict):
    time: str
    kind: Literal["instance", "operation", "alert", "settings", "entrypoint", "network", "storage", "adoption", "project", "group", "domain", "backup", "routine", "approval"]
    # What happened: start, die, succeeded...
    action: str
    instance: NotRequired[str]
    type: NotRequired[InstanceType]
    entrypoint: NotRequired[str]
    app: NotRequired[str]
    group: NotRequired[str]
    routine: NotRequired[str]


class Error(TypedDict):
    code: Literal["invalid_request", "unauthorized", "forbidden", "code_required", "too_many_attempts", "weak_password", "last_admin", "totp_required", "local_only", "approval_required", "approval_closed", "cross_origin", "read_only", "not_found", "name_taken", "ambiguous_name", "operation_in_progress", "engine_unavailable", "port_in_use", "domain_in_use", "local_state", "restart_needed", "protected", "in_use", "range_in_use", "outdated", "old_connection", "no_space", "quota_exceeded", "guest_agent", "internal"]
    message: str
    details: NotRequired[dict[str, str]]


class TranslateFirewallResult(TypedDict):
    config: FirewallConfig
    # The rules that it cannot have.
    lost: list[str]


class GetFirewallLogResult(TypedDict):
    items: list[FirewallEntry]


class AcceptRiskBody(TypedDict):
    # Why it is accepted.
    reason: str
