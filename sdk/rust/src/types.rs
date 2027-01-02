// Written by "make generate" from api/openapi.yaml. Do not edit.
//! What the API takes and gives.
//!
//! A text that only accepts some values is a `String`, so that a newer server can add one.
//! The fields that this version does not know are in `extra_fields`.
#![allow(clippy::doc_lazy_continuation)]

use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};
use std::collections::BTreeMap;

/// One of: viewer, operator, admin.
pub type Role = String;

/// `account`: a person. `token`: an API token. `admin_token`: the
/// administration token of the node. `local`: the socket of the node, with
/// the name of the system account. `routine`: a script, with the name of its
/// routine. `virtualfleet`: VirtualFleet itself. `anonymous`: someone who has not
/// logged in. `agent`: an AI agent, with the name of its token.
/// One of: account, token, agent, admin_token, local, routine, virtualfleet, anonymous.
pub type ActorKind = String;

/// `waiting`: nobody has answered. `running`: accepted, and being done. `done`:
/// the server took it, and `operation` goes on by itself. `failed`: the server
/// refused it, as `error` says. `expired`: nobody answered in 24 hours.
/// `outdated`: things changed since, so nothing was done.
/// One of: waiting, running, done, failed, refused, expired, outdated.
pub type ApprovalStatus = String;

/// `running`: the operation has not ended. `refused`: the role does not allow
/// it, or the login is wrong. `failed`: it could not be done.
/// One of: done, running, refused, failed.
pub type AuditResult = String;

/// One of: vm, ctr.
pub type InstanceType = String;

/// `managed`: created by VirtualFleet. `external`: read-only. `orphan`: carries
/// VirtualFleet's marker but is unknown to its state, so it is read-only too.
/// One of: managed, external, orphan.
pub type Ownership = String;

/// `absent`: known to VirtualFleet but missing from the engine. `unknown`: the
/// engine does not answer.
/// One of: creating, running, paused, restarting, stopping, stopped, failed, absent, unknown.
pub type InstanceState = String;

/// One of: docker, libvirt.
pub type Engine = String;

/// Engines that did not answer. The list is then incomplete. One that is not installed is only there when an instance needs it.
pub type Warnings = Vec<String>;

/// `screen` is what a VM displays, `serial` the text console of a VM and
/// `shell` a new terminal in a container.
/// One of: screen, serial, shell.
pub type ConsoleMode = String;

/// What happens to what comes in to a port that no rule names. `partly`: it
/// depends on who comes, or cannot be told. Absent when the node has no such
/// address.
/// One of: open, closed, partly.
pub type FirewallVerdict = String;

/// From where something can be reached. `node`: only from the node and its
/// instances. `local`: from the local network or a VPN. `internet`: from everywhere.
/// One of: node, local, internet.
pub type SecurityZone = String;

/// `stopped`: an instance stopped without having been asked to, `health`: its
/// health check fails, `drift`: it is no longer as asked, `storage`: a storage
/// is almost full, `memory`: the node lacks memory, `operation`: the last one of
/// an instance failed, `certificate`: it is refused, or expires soon,
/// `entrypoint`: no instance answers behind it, or it cannot listen,
/// `deployment`: the last version of an app did not go online,
/// `repository`: the one of an app cannot be read, `version`: a new one waits
/// for someone, `script`: one failed in a new VM, `routine`: its last execution
/// failed, `subdomain`: its
/// records cannot be changed, or were changed at the provider,
/// `firewall`: it does not protect the VMs that ask for it, `backup`: the
/// last one failed, one is damaged, or a schedule cannot run, `channel`:
/// the notifications no longer go through it, `suggestion`: the
/// Dockerfile of an app asks for settings that it does not have,
/// `connections`: a PostgreSQL of the catalog has almost all those that it
/// accepts, `image`: containers do not run the latest version of their
/// images. There is one for all of them. `security`: something serious exposes
/// the node. There is one too. `approval`: an AI agent asks for
/// something, and waits for a person.
/// One of: stopped, health, drift, storage, memory, operation, certificate, entrypoint, deployment, repository, version, script, routine, subdomain, firewall, backup, channel, suggestion, connections, image, approval, security.
pub type AlertKind = String;

/// Cores in use. Absent until there are two measures to compare.
pub type CpuLoad = f64;

/// One of: 1h, 24h, 30d, 1y, all.
pub type HistoryPeriod = String;

/// `conn` counts the requests in progress or waiting, `cpu` and `mem` are in
/// percent of the limit of the instance, or of the node without one. `out`
/// and `in` are what is sent to the clients and received from them, in
/// Mbit/s. `lat` is what 95 % of the requests do not exceed, in ms.
/// One of: conn, cpu, mem, out, in, lat.
pub type Measure = String;

/// One of: https, http, tcp, udp.
pub type EntrypointProtocol = String;

/// `sticky` keeps a client on the same instance, thanks to a cookie, or to
/// its address in TCP and UDP. It is the default in UDP, and `least-conn` elsewhere.
/// One of: least-conn, round-robin, weighted, sticky.
pub type BalancingAlgorithm = String;

/// What happens to the requests when every instance is full.
/// One of: queue, reject.
pub type Overflow = String;

/// One of: 7d, 30d, 90d, 12mo, all.
pub type VisitSpan = String;

/// One of: create, start, stop, restart, delete, change, clone, restore, adopt, settle, release, backup, recover, snapshot, revert, drop-snapshot.
pub type OperationAction = String;

/// `nat` reaches the Internet through the node. `isolated` does not: its
/// instances only reach each other. On a `bridge`, each instance has an
/// address of the local network.
/// One of: nat, isolated, bridge.
pub type NetworkKind = String;

/// `deny` stops without an answer, `reject` with one. `limit` allows, unless an address comes back more than 6 times in 30 seconds.
/// One of: allow, deny, reject, limit.
pub type FirewallAction = String;

/// `in`: to the node, or to the port that a container publishes. `out`: from the node. `forward`: through the node, to another machine.
/// One of: in, out, forward.
pub type FirewallDirection = String;

/// One of: ipv4, ipv6.
pub type FirewallFamily = String;

/// One of: volume, disk, iso, image.
pub type VolumeKind = String;

/// How a running instance is copied. `pause`: frozen for the time of a copy for a
/// container, for an instant for a VM. `stop`: stopped, for the cleanest copy. `live`:
/// nothing stops, and a file that changes meanwhile may be damaged in the copy.
/// One of: pause, stop, live.
pub type BackupMode = String;

/// `mariadb` stands for MySQL too.
/// One of: postgresql, mariadb.
pub type DatabaseEngine = String;

/// `lost`: libvirt no longer has it. `unknown`: libvirt does not answer.
/// One of: ready, busy, lost, unknown.
pub type SnapshotStatus = String;

/// One of: monday, tuesday, wednesday, thursday, friday, saturday, sunday.
pub type Weekday = String;

/// What the script may do with `vfctl`, which it finds in its own container. `viewer`:
/// read. `operator`: also start, stop, save and deploy, but neither create, nor
/// delete, nor read a secret. Nothing at all when absent.
/// One of: viewer, operator.
pub type RoutineRole = String;

/// One of: alert_opened, alert_ended, deployment_succeeded, deployment_failed, backup_succeeded, backup_failed.
pub type RoutineEvent = String;

/// One of: ovh, cloudflare, godaddy, hostinger, ionos, hetzner, gandi, infomaniak, scaleway, route53, google, azure, digitalocean.
pub type DnsProvider = String;

/// The part of OVH that has the account. The other providers have none.
/// One of: eu, ca.
pub type DnsRegion = String;

/// Addresses, or `ipv4` and `ipv6` for those of the node on the Internet, which VirtualFleet follows.
pub type LeadsTo = Vec<String>;

/// One of: github, gitea, gitlab.
pub type ForgeKind = String;

/// One of: webhook, discord, email, ntfy, telegram, slack.
pub type ChannelType = String;

/// One of: en, fr.
pub type Language = String;

/// What makes a new version: a `commit` on the branch, a new `tag`, a `release`
/// published on the forge, or only a person with `manual`.
/// One of: commit, tag, release, manual.
pub type Trigger = String;

/// `port`: the one that the program listens on, `argument`: of the build,
/// `variable`: of the container, `volume`: that it keeps data in.
/// One of: port, argument, variable, volume.
pub type SuggestionKind = String;

/// What reaches out of a container: every power on the node, its paths, the socket
/// of Docker, its network, its devices, capabilities of Linux, or the ports of the
/// node. Without `node_ports` a version is deployed all the same, and its ports
/// stay inside.
/// One of: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports.
pub type Right = String;

/// What the files of Compose of a project may ask for. A version that asks for
/// more fails, with what it lacks in `missing`.
/// One of: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports.
pub type Rights = Vec<Right>;

/// One of: starting, healthy, unhealthy.
pub type AppHealth = String;

/// One of: pull, branch, tag, commit.
pub type PreviewKind = String;

/// What the database of a preview begins with. `empty`: nothing. `production`: a copy
/// of the data of the app, that whoever pushes a branch can then read. `staging`: all the
/// previews share the data of another app, which stay. `staging-copy`: each one has a
/// copy of them. `script`: what an SQL script of the repository puts there.
/// One of: empty, production, staging, staging-copy, script.
pub type PreviewDatabaseMode = String;

/// What someone may do with the whole database, the tables to come included: read,
/// also write, or also change the tables themselves.
/// One of: none, read, write, owner.
pub type DatabaseProfile = String;

/// `previous` was online, `skipped` waited until a later one took its place.
/// One of: waiting, building, deploying, live, previous, failed, skipped, canceled.
pub type ReleaseStatus = String;

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Actor {
    pub kind: ActorKind,
    /// Of the account, the token or the system account.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Access {
    /// The name of the node.
    pub node: String,
    /// There is no account yet: `setUp` creates the first one.
    pub setup: bool,
    /// This address is open to the Internet: an account needs the double
    /// authentication, and neither the administration token nor an invitation
    /// works. The name of the node is empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub outside: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Setup {
    pub code: String,
    pub name: String,
    pub password: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SetupCode {
    pub code: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Either an account with its password, or the administration token.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SessionOpen {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub account: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    /// From the authenticator app, or a recovery code.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub code: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub token: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Session {
    pub actor: Actor,
    pub role: Role,
    /// Absent when the caller has no session but a token, or uses the local socket.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    /// The double authentication of the account is on.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub totp: Option<bool>,
    /// The recovery codes that are left.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub recovery_codes: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub agent: Option<AgentLimits>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only for an AI agent. What it also needs the approval of a person for, besides
/// creating, changing and deleting.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AgentLimits {
    /// To deploy, to go back to a version and to start a preview.
    pub ask_to_deploy: bool,
    /// To start, stop and restart, to take an instance out of the traffic or put it back, and to cancel.
    pub ask_to_operate: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PasswordChange {
    pub current: String,
    pub new: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PasswordProof {
    pub password: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct TotpKey {
    /// To type in the app.
    pub key: String,
    /// The same key as an otpauth:// address, for a QR code.
    pub uri: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct TotpCode {
    pub code: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RecoveryCodes {
    /// Each one replaces a code of the app once.
    pub codes: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Account {
    pub name: String,
    pub role: Role,
    /// `invited`: no password yet. `expired`: the invitation was not accepted in time.
    /// One of: active, invited, expired.
    pub state: String,
    /// The double authentication is on.
    pub totp: bool,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_login_at: Option<String>,
    /// The end of the invitation that waits for an answer.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub invited_until: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AccountList {
    pub items: Vec<Account>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AccountCreate {
    /// Lowercase letters, digits and hyphens, 31 at most. Starts with a letter.
    pub name: String,
    pub role: Role,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AccountChange {
    pub role: Role,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Invitation {
    pub account: Account,
    pub token: String,
    /// The page of the web interface where it is accepted.
    pub path: String,
    pub expires_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InvitationToken {
    pub token: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Invited {
    pub name: String,
    pub role: Role,
    pub expires_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InvitationAccept {
    pub token: String,
    pub password: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Token {
    pub name: String,
    pub role: Role,
    /// It is for an AI agent, which needs the approval of a person for most changes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub agent: Option<bool>,
    /// This agent also needs one to deploy.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ask_to_deploy: Option<bool>,
    /// This agent also needs one to start, stop and restart.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ask_to_operate: Option<bool>,
    /// The account that created it. Absent when it was created on the node itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub owner: Option<String>,
    pub created_at: String,
    /// Absent when it never expires.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    /// To the minute.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_used_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct TokenList {
    pub items: Vec<Token>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct TokenCreate {
    /// As for an account.
    pub name: String,
    pub role: Role,
    /// How long it works. 90 by default, 0 for a token that never expires.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub days: Option<i64>,
    /// For an AI agent. Whatever its role, it only reads, starts, stops, restarts
    /// and deploys by itself. As an administrator, it may also ask for the rest.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub agent: Option<bool>,
    /// With `agent`: it also asks before it deploys.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ask_to_deploy: Option<bool>,
    /// With `agent`: it also asks before it starts, stops or restarts, takes an
    /// instance out of the traffic or puts it back, and cancels a deployment or a
    /// routine.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ask_to_operate: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct TokenCreated {
    pub token: Token,
    pub secret: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Something that an AI agent asks for, and that a person accepts or refuses.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Approval {
    pub id: String,
    /// The name of its token.
    pub agent: String,
    /// The operationId of the request.
    pub action: String,
    /// What it is about, as in the audit log.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    pub method: String,
    /// With its parameters, from the root of the API.
    pub path: String,
    /// What the request holds, all of it. An agent cannot give a password, nor another secret.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub body: Option<BTreeMap<String, serde_json::Value>>,
    pub plan: Plan,
    pub status: ApprovalStatus,
    pub created_at: String,
    pub expires_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub decided_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub decided_by: Option<Actor>,
    /// Why it was refused.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    /// The operation that it started.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub operation: Option<String>,
    /// Why it failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ApprovalList {
    pub items: Vec<Approval>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ApprovalRefusal {
    /// The agent reads it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AuditEntry {
    pub id: i64,
    pub time: String,
    pub actor: Actor,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub role: Option<Role>,
    /// The operationId of the request, or `closeConsole`. `askApproval` when an AI agent had to ask for it.
    pub action: String,
    /// What it was about: an instance, an entrypoint, an account...
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    pub result: AuditResult,
    /// Why it was refused or failed, as the code of an Error.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub code: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
    /// The operation that it started.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub operation: Option<String>,
    /// One of: web, cli, api, socket.
    pub via: String,
    /// The IP address of the caller.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub address: Option<String>,
    /// The parameters that matter. Never a secret.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub details: Option<BTreeMap<String, String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AuditList {
    pub items: Vec<AuditEntry>,
    /// What to give as `before` for the next page. Absent on the last one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub next: Option<i64>,
    /// How many entries fit the filters, `result` aside.
    pub total: i64,
    /// How many of them were refused.
    pub refused: i64,
    /// Everyone that the log knows.
    pub actors: Vec<Actor>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Node {
    pub name: String,
    /// Its private address, in IPv4, on its way to the Internet. Absent when it has none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub address: Option<String>,
    pub version: String,
    pub engines: Vec<EngineStatus>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct EngineStatus {
    pub engine: Engine,
    pub available: bool,
    /// False on a node that has no such engine: nothing is wrong, unless it has instances for it.
    pub installed: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub version: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Instance {
    pub name: String,
    pub r#type: InstanceType,
    pub ownership: Ownership,
    pub state: InstanceState,
    /// Empty for an external instance.
    pub group: String,
    /// VirtualFleet's identifier.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub engine_id: Option<String>,
    /// Docker Compose project.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    /// 0 means no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<f64>,
    /// 0 means no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub addresses: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ports: Option<Vec<Port>>,
    /// How the real state and settings differ from the wanted ones. Never corrected on
    /// its own. It only counts the environment variables, which may be secret.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drift: Option<String>,
    /// Absent without a health check.
    /// One of: starting, healthy, unhealthy.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub created_at: Option<String>,
    /// The instance that this one is a replica of, if any.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub origin: Option<String>,
    /// The container whose network this one uses, if any.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub holder: Option<String>,
    /// The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent: Option<String>,
    /// The types of the instances that VirtualFleet can create inside it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub inside: Option<Vec<InstanceType>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tags: Option<Vec<String>>,
    /// It cannot be deleted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protected: Option<bool>,
    /// Some of its settings wait for its next start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pending: Option<bool>,
    /// The database of this container, that nothing exports before its backups yet.
    /// Give it to `backup_export`, or `none` to refuse.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exportable: Option<DatabaseEngine>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InstanceList {
    pub items: Vec<Instance>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Warnings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InstanceDetail {
    pub name: String,
    pub r#type: InstanceType,
    pub ownership: Ownership,
    pub state: InstanceState,
    /// Empty for an external instance.
    pub group: String,
    /// VirtualFleet's identifier.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub engine_id: Option<String>,
    /// Docker Compose project.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    /// 0 means no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<f64>,
    /// 0 means no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub addresses: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ports: Option<Vec<Port>>,
    /// How the real state and settings differ from the wanted ones. Never corrected on
    /// its own. It only counts the environment variables, which may be secret.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drift: Option<String>,
    /// Absent without a health check.
    /// One of: starting, healthy, unhealthy.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub created_at: Option<String>,
    /// The instance that this one is a replica of, if any.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub origin: Option<String>,
    /// The container whose network this one uses, if any.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub holder: Option<String>,
    /// The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent: Option<String>,
    /// The types of the instances that VirtualFleet can create inside it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub inside: Option<Vec<InstanceType>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tags: Option<Vec<String>>,
    /// It cannot be deleted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protected: Option<bool>,
    /// Some of its settings wait for its next start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pending: Option<bool>,
    /// The database of this container, that nothing exports before its backups yet.
    /// Give it to `backup_export`, or `none` to refuse.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exportable: Option<DatabaseEngine>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub wanted_state: Option<InstanceState>,
    /// What VirtualFleet was asked for. Only for an administrator, since it may hold secrets.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub settings: Option<InstanceSettings>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub started_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart: Option<String>,
    /// How many times the restart policy has started the container again.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restarts: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_exit: Option<Exit>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub networks: Option<Vec<Attachment>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volumes: Option<Vec<Mount>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub usage: Option<Usage>,
    /// The account of a VM, or the one that runs the program of a
    /// container. Absent when it is not known, or root in a container.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub user: Option<String>,
    /// The engines that it runs, for VirtualFleet to manage the instances inside it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub engines: Option<Vec<InnerEngine>>,
    /// Whether the account of a VM has a password: without one, its consoles let nobody in. Absent when VirtualFleet
    /// did not make this account, as in a VM that was adopted or that started from an ISO.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password_login: Option<bool>,
    /// Whether the QEMU guest agent answers in a VM that runs. `none`: the
    /// VM has no channel for it. Without it, the access cannot change.
    /// One of: ready, silent, none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub guest_agent: Option<String>,
    /// The consoles that the caller can open when it runs. An instance
    /// that VirtualFleet does not manage has none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub consoles: Option<Vec<ConsoleMode>>,
    /// The scripts that it was created with, in order.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub scripts: Option<Vec<ScriptRun>>,
    /// Latest operations, most recent first.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub operations: Option<Vec<Operation>>,
    /// Latest engine events since the server started, most recent first.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub events: Option<Vec<Event>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InnerEngine {
    pub r#type: InstanceType,
    pub engine: Engine,
    /// `off` when the instance is stopped, `failed` when its engine does not
    /// answer. A VM that did not get what it needs when it was created must
    /// run the script of `GET /instances/{name}/setup` once.
    /// One of: ready, off, failed.
    pub state: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Image {
    /// What `image` takes at the creation.
    pub name: String,
    /// VM only: the name of the system.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    /// Written by the author of the image.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// Containers only: an official image of Docker Hub.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub official: Option<bool>,
    /// VM only: the account that the image creates by itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub user: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ImageList {
    pub items: Vec<Image>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// How the program of a container ended. Absent while it runs, and for a VM.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Exit {
    /// 0 when the program ended without an error.
    pub code: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub out_of_memory: Option<bool>,
    pub at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct LogLine {
    /// Absent for a VM.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub time: Option<String>,
    /// One of: stdout, stderr.
    pub source: String,
    /// May hold terminal escape sequences. Cut after 16 KiB.
    pub text: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct LogList {
    pub items: Vec<LogLine>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Attachment {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub address: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mac: Option<String>,
    /// VM only. The address that the network keeps for this card. It may only take it at its next start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reserved: Option<String>,
    /// VM only. The address that its system was given when it was created.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub fixed: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Usage {
    /// CPU time used since the start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_seconds: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    /// Space taken by the disks of a VM.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Security {
    /// When the ports and the firewalls were read.
    pub checked_at: String,
    /// The programs are not known: the service that looks as root is not installed.
    pub nameless: bool,
    /// Why the node could not be looked at. Its ports are then missing.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// Those of the node that the whole Internet may reach.
    pub public_addresses: Vec<String>,
    pub firewall: NodeFirewall,
    /// Why the firewall of the VMs does not work. Absent when it does.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm_firewall_problem: Option<String>,
    /// What answers on the node, from the most exposed.
    pub ports: Vec<ExposedPort>,
    pub networks: Vec<ExposedNetwork>,
    pub vms: Vec<GuardedVM>,
    /// What should be corrected, from the worst. Those that are accepted come last.
    pub points: Vec<SecurityPoint>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct NodeFirewall {
    /// The program that holds the rules, such as `ufw`, `firewalld`, `nftables` or `iptables`. Absent when there is none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub manager: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ipv4: Option<FirewallVerdict>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ipv6: Option<FirewallVerdict>,
    /// Why its rules cannot be read.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ExposedPort {
    /// One of: tcp, udp.
    pub protocol: String,
    pub port: i64,
    /// Where it answers. `0.0.0.0` and `::` are all the addresses of the node.
    pub addresses: Vec<String>,
    /// The only interface where it answers, when there is one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub link: Option<String>,
    /// Absent when it is not known.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub program: Option<String>,
    /// The service of systemd that runs it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub unit: Option<String>,
    /// The container that answers.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    /// The one that answers, such as `PostgreSQL`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub database: Option<String>,
    /// Those on this port.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoints: Option<Vec<String>>,
    /// The web interface of VirtualFleet answers on it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub interface: Option<bool>,
    pub zone: SecurityZone,
    /// Not everybody of the zone may reach it, or it is not sure.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub partly: Option<bool>,
    /// A firewall closes it to others, who could reach it otherwise.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub filtered: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ExposedNetwork {
    pub name: String,
    pub engine: Engine,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub kind: Option<NetworkKind>,
    /// Its instances may be reached without going through the node.
    pub direct: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GuardedVM {
    pub name: String,
    pub managed: bool,
    /// The firewall of VirtualFleet refuses what comes in.
    pub guarded: bool,
    /// The ports that it lets in.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub open: Option<Vec<String>>,
    /// The networks where others reach it without going through the node.
    pub direct: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Something to correct. Only what suits its kind is present.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SecurityPoint {
    /// It stays the same as long as the point is about the same thing.
    pub id: String,
    /// `database_exposed`: others than the node reach it. `docker_exposed`: others
    /// may give orders to Docker. `vm_unguarded`: every port of a VM can be
    /// reached. `container_control`: it has as much power as the root of the
    /// node. `entrypoint_plain`: it is public, without HTTPS.
    /// `admin_without_totp`: an administrator has no double authentication.
    /// `token_endless`: a token of an administrator never ends.
    /// `update_available`: of VirtualFleet. `images_behind`: containers do not run
    /// the latest version of their images. `node_unfiltered`: the node has a
    /// public address and no firewall.
    /// One of: database_exposed, docker_exposed, vm_unguarded, container_control, entrypoint_plain, admin_without_totp, token_endless, update_available, images_behind, node_unfiltered.
    pub kind: String,
    /// One of: high, medium, low.
    pub severity: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub r#type: Option<InstanceType>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoint: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub account: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub token: Option<String>,
    /// That answers, when it is not in an instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub program: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub database: Option<String>,
    /// Such as `5432/tcp`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ports: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub zone: Option<SecurityZone>,
    /// Not everybody of the zone, or it is not sure.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub partly: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub networks: Option<Vec<String>>,
    /// `docker`: it has the socket of Docker.
    /// One of: privileged, docker.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub power: Option<String>,
    /// The one that can be installed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub version: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub images: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accepted: Option<RiskAcceptance>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RiskAcceptance {
    pub reason: String,
    pub by: Actor,
    pub at: String,
    /// False once the situation changed: the point is to correct again.
    pub current: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Something that deserves a look. Only what suits its kind is present.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Alert {
    pub id: String,
    pub kind: AlertKind,
    pub since: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub seen_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub r#type: Option<InstanceType>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub storage: Option<String>,
    /// Why the instance stopped. Absent when nothing tells.
    /// One of: out_of_memory, error, crash.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exit_code: Option<i64>,
    /// The instance came back by itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restarted: Option<bool>,
    /// Time of the last stop.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drift: Option<String>,
    /// Of notifications.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub channel: Option<String>,
    /// Absent from an alert of kind `certificate` or `entrypoint` when it is about the web interface.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoint: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action: Option<OperationAction>,
    /// What went wrong.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// Of a certificate. Absent when there is none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub percent: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub threshold: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub app: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub script: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub routine: Option<String>,
    /// The number of the one that failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub execution: Option<i64>,
    /// Of the backups. Alone, it is the schedule that cannot run.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub schedule: Option<String>,
    /// Where the backup was going.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub destination: Option<String>,
    /// The version that failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub release: Option<i64>,
    /// Of a subdomain.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host: Option<String>,
    /// The serious ones of the security, each with its kind, a space, then what it is
    /// about. Only administrators have them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub points: Option<Vec<String>>,
    /// The storage is about to be full, there is no valid certificate, or a database is about to refuse connections.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub critical: Option<bool>,
    /// Connections of the database.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub used: Option<i64>,
    /// Connections that the database accepts.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub limit: Option<i64>,
    /// Of a backup that ended well: only the export before it failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub export: Option<bool>,
    /// Of a backup that ended well: a copy restored from it does not start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trial: Option<bool>,
    /// PgBouncer already shares the connections of the database.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pooled: Option<bool>,
    /// The images that have a newer version.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub images: Option<Vec<String>>,
    /// The containers that do not run it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub containers: Option<Vec<String>>,
    /// The AI agent that asks for something.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub agent: Option<String>,
    /// The ID of what it asks for.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub approval: Option<String>,
    /// The operationId of what it asks for.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub request: Option<String>,
    /// What this is about.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AlertList {
    pub items: Vec<Alert>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Settings {
    pub alerts: AlertSettings,
    /// How long the load is remembered.
    pub history_days: i64,
    /// How long a console stays open when nobody uses it.
    pub console_idle_minutes: i64,
    /// Look for a new version of VirtualFleet every day.
    pub check_updates: bool,
    /// In bytes, the room that what the builds of VirtualFleet left may take on the
    /// node and in the VM of each project: 0 for no limit. After a build, the oldest
    /// steps beyond it are deleted.
    pub build_cache_limit: i64,
    /// How long the visits of the entrypoints are kept.
    pub visits_months: i64,
    /// In bytes, the room that the visits may take: the oldest days then go first.
    pub visits_limit: i64,
    /// Tell the country, the city and the Internet provider of the visitors. The node
    /// downloads the base of DB-IP each month, as soon as an entrypoint counts its
    /// visits. No address leaves the node.
    pub visits_places: bool,
    pub interface: InterfaceAccess,
    pub heartbeat: Heartbeat,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AlertSettings {
    pub storage_percent: i64,
    /// Of the node.
    pub memory_percent: i64,
    /// How long the memory must stay above.
    pub memory_minutes: i64,
    /// Of those that a PostgreSQL of the catalog accepts.
    pub connections_percent: i64,
    /// Tell when an instance stops unexpectedly.
    pub stopped: bool,
    /// Tell when a health check fails.
    pub health: bool,
    /// Tell when an instance is no longer as asked.
    pub drift: bool,
    /// Tell when an operation fails.
    pub operation: bool,
    /// Tell when a certificate is refused or expires soon.
    pub certificate: bool,
    /// Tell when no instance answers behind an entrypoint.
    pub entrypoint: bool,
    /// Tell when a backup fails or is damaged.
    pub backup: bool,
    /// Tell when a container does not run the latest version of its
    /// image. While it is on, the registries are asked once a day.
    pub image: bool,
    /// Tell when something serious exposes the node.
    pub security: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The sign of life that the node sends to a monitor outside of it, which tells when it
/// stops. Nothing about the node goes with it.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Heartbeat {
    /// Of the address that is called: empty when there is none. The address itself is a secret, and never comes out.
    pub host: String,
    pub every_minutes: i64,
    /// Of the last call that went through.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sent_at: Option<String>,
    /// Why the last call did not go through.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failing_since: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Updates {
    /// The one that runs, such as v1.0.1.
    pub version: String,
    pub commit: String,
    /// False for a version built by hand. It has the name of its commit, and cannot be compared with those that are published.
    pub published: bool,
    /// The last one that was published, such as 1.0.1. Absent until a look succeeds.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub latest: Option<String>,
    /// Whether the last one that was published is newer than the one that runs.
    pub available: bool,
    /// Whether apt follows the repository of VirtualFleet on this node.
    pub repository: bool,
    /// Whether the node looks for a new version every day.
    pub automatic: bool,
    /// When the last version was read.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub checked_at: Option<String>,
    /// Why the last look failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// Whether this node can install a new version by itself. It takes the package and systemd.
    pub installable: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub attempt: Option<UpdateAttempt>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The update that goes on, or the last one as long as it is news.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct UpdateAttempt {
    pub from: String,
    pub to: String,
    /// `installing` lasts until the new version answers, and the server is away for a
    /// part of it. `failed` means that nothing has changed, `returned` that the old
    /// version is back, and `broken` that someone has to look at the node.
    /// One of: downloading, installing, returning, done, failed, returned, broken.
    pub phase: String,
    /// Why it did not succeed. `silent`: the new version did not answer in time. `replaced`: someone installed another version meanwhile.
    /// One of: download, prepare, install, silent, interrupted, replaced.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cause: Option<String>,
    /// What the node says about it, for the administrators only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
    pub started_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ended_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct UpdateInstall {
    /// The last one that was published, such as 1.3.1: it must still be the last one.
    pub version: String,
    /// The one of the account. A dry run does not need it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    /// Of the authenticator app, or a recovery code. Only with the double authentication.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub code: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Sharing {
    /// Undecided until an administrator answers, and again if more is sent than what was agreed to.
    /// One of: undecided, on, off.
    pub statistics: String,
    /// Whether the errors of VirtualFleet itself are sent without asking.
    pub errors: bool,
    /// Whether it is time to ask about the statistics: nobody answered, and the node has been in use for a week.
    pub ask: bool,
    /// False for a version built by hand. It sends nothing.
    pub published: bool,
    /// Who receives them.
    pub site: String,
    pub report: StatisticsReport,
    pub problem: ProblemReport,
    /// When the last statistics left.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sent_at: Option<String>,
    /// Why the last statistics did not leave.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// How many nodes sent theirs in the last full week. Absent when they are too few to tell, or not known yet.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub installations: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SharingChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub statistics: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub errors: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// All that the weekly statistics hold. No identifier, no name, no address.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct StatisticsReport {
    pub format: i64,
    pub version: String,
    /// Such as debian 13, or other for a rare one.
    pub system: String,
    pub architecture: String,
    /// A range: 0, 1-5, 6-20 or 20+.
    pub vms: String,
    pub containers: String,
    pub apps: String,
    /// Those in use, among git, catalog, backups, groups, routines and internet.
    pub features: Vec<String>,
    /// Whether this node never sent any.
    pub first: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// All that an error holds when it is sent without anyone reading it. No message, no line of the log.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ProblemReport {
    pub format: i64,
    pub version: String,
    pub system: String,
    pub architecture: String,
    /// One of a fixed list, such as nil-pointer.
    pub kind: String,
    /// Places in the code of VirtualFleet, or the operation that failed.
    pub r#where: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ReportDraft {
    pub version: String,
    pub system: String,
    pub architecture: String,
    pub details: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Report {
    /// What happened.
    pub message: String,
    /// Those of the draft, as you changed them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub details: Option<String>,
    /// To get an answer. The project uses it for nothing else.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub email: Option<String>,
    /// One of: fr, en.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub language: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The domain of the web interface and of this API, on port 443, next to the
/// entrypoints. The address given to `vfctl serve` always works as well, with
/// the certificate that VirtualFleet signed.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InterfaceAccess {
    /// Empty when there is none.
    pub host: String,
    /// `auto`: from an authority, `own`: given by the user, `virtualfleet`: signed by VirtualFleet, so that browsers warn.
    /// One of: auto, own, virtualfleet.
    pub source: String,
    /// Why the interface does not answer on its domain.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub certificate: Option<EntrypointCertificate>,
    /// Who issues the automatic certificates.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub authority: Option<String>,
    /// Whether the Internet may use this domain. It then asks everyone for the
    /// double authentication, and refuses the administration token, the
    /// invitations and the creation of the first account. Else, it only
    /// answers the local network.
    pub open: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reach: Option<EntrypointReach>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What is absent does not change.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SettingsChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub alerts: Option<AlertSettingsChange>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub history_days: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub console_idle_minutes: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub check_updates: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub build_cache_limit: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visits_months: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visits_limit: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visits_places: Option<bool>,
    /// The sign of life. A new address is kept once a first call went through.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub heartbeat: Option<HeartbeatChange>,
    /// An automatic certificate means accepting the terms of the authority.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub interface: Option<InterfaceChange>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AlertSettingsChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub storage_percent: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory_percent: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory_minutes: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub connections_percent: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stopped: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drift: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub operation: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub certificate: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoint: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backup: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub security: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The sign of life. A new address is kept once a first call went through.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct HeartbeatChange {
    /// The address to call, with a GET. It is a secret. Empty to stop.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub every_minutes: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// An automatic certificate means accepting the terms of the authority.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InterfaceChange {
    /// Empty to have no domain.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host: Option<String>,
    /// Lets the Internet in. It takes a certificate that the browsers know, and an administrator with the double authentication.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub open: Option<bool>,
    /// Automatic at first. An empty object chooses the one that VirtualFleet signs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub certificate: Option<CertificateSource>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Load {
    pub time: String,
    /// Absent when the system of the node cannot be measured.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub node: Option<NodeLoad>,
    pub storage: Vec<StorageLoad>,
    /// Only those that run.
    pub instances: Vec<InstanceLoad>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Warnings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct NodeLoad {
    pub cores: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu: Option<CpuLoad>,
    /// Bytes in use, without the cache.
    pub memory: i64,
    pub memory_total: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub network: Option<NetworkLoad>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<DiskLoad>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// A space that fills up as a whole, whatever is kept there.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct StorageLoad {
    /// Mount point, or name of a libvirt pool.
    pub name: String,
    pub uses: Vec<StorageUse>,
    pub used: i64,
    pub capacity: i64,
    /// When it will be full at the pace of the last 30 days. Absent when nothing can be foreseen, or not within a year.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub full_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct StorageUse {
    pub engine: Engine,
    /// Name of the libvirt pool.
    pub name: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InstanceLoad {
    pub name: String,
    pub r#type: InstanceType,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu: Option<CpuLoad>,
    /// In cores. Absent without a limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_limit: Option<f64>,
    /// Bytes in use, without the cache.
    pub memory: i64,
    /// Absent without a limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory_limit: Option<i64>,
    /// Memory that the node cannot use for anything else.
    pub resident: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub network: Option<NetworkLoad>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<DiskLoad>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Bytes per second. Absent when unknown, as for a container on the network of the host.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct NetworkLoad {
    pub received: f64,
    pub sent: f64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Bytes per second.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DiskLoad {
    pub read: f64,
    pub written: f64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct History {
    /// Time of the first point.
    pub from: String,
    /// Seconds between two points.
    pub step: i64,
    /// Only the metrics that have at least one point.
    pub series: Vec<Series>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Series {
    /// `cpu` is in cores, `memory` and `used` in bytes, the network and the
    /// disk in bytes per second. For an entrypoint, `requests` and `errors`
    /// are per second, `active` counts the requests in progress and
    /// `latency` is what 95 % of the requests do not exceed, in seconds.
    /// One of: cpu, memory, network_in, network_out, disk_read, disk_write, used, requests, errors, active, latency.
    pub metric: String,
    /// One value per point. Null where nothing was measured.
    pub mean: Vec<Option<f64>>,
    /// The highest measure of each point.
    pub peak: Vec<Option<f64>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Port {
    /// Every address when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host_ip: Option<String>,
    /// 0 lets the engine choose.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host: Option<i64>,
    pub container: i64,
    /// One of: tcp, udp.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protocol: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Mount {
    /// A volume name, or an absolute host path.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub source: Option<String>,
    pub target: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub read_only: Option<bool>,
    /// Only this file or directory of the volume.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subpath: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Everything that can be chosen about an instance. What is missing has its
/// default value. Some settings only apply to a VM, or to a container: they
/// are refused elsewhere.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InstanceSettings {
    /// A container image. For a VM, what its source tells: a name of the
    /// catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
    /// the address of a qcow2 image with cloud-init, https://host/file.qcow2,
    /// and #sha256=HEX to check it; the address of an ISO, or its name in a
    /// pool; the name of an existing disk, as POOL/NAME.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tags: Option<Vec<String>>,
    /// A limit for a container, 0 for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<f64>,
    /// In bytes. A limit for a container, 0 for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    /// The cores it may use, such as 2-3 or 0,2.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpuset: Option<String>,
    /// Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub network: Option<String>,
    /// A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ip: Option<String>,
    /// A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ip6: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dns: Option<Vec<String>>,
    /// The name of the instance when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hostname: Option<String>,
    /// Ports of the node that lead to the instance. For a VM, in TCP only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ports: Option<Vec<Port>>,
    /// The account created on the first boot of a VM, or the one that runs the program of a container.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub user: Option<String>,
    /// Refuse to delete it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protected: Option<bool>,
    /// The instances that start before this one, when several start: those of a group, or the VMs with the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub after: Option<Vec<String>>,
    /// Seconds to wait before its start then, once those have started. 3600 at most.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub delay: Option<i64>,
    /// Seconds to wait for a clean stop before forcing it, 30 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stop_timeout: Option<i64>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub env: Option<BTreeMap<String, String>>,
    /// Container only. More variables, whose values are those of secrets of its
    /// group: it gives the name of the secret of each one. A variable is here or in
    /// `env`: the last choice counts.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub env_secrets: Option<BTreeMap<String, String>>,
    /// Container only. The secrets of its group that it reads in files, which the
    /// variables of the container do not show. It gives the name of the secret of
    /// each path, such as `/run/secrets/db-password`. The files are read-only, and
    /// any account of the container can read them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub file_secrets: Option<BTreeMap<String, String>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volumes: Option<Vec<Mount>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub command: Option<Vec<String>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoint: Option<Vec<String>>,
    /// Container only.
    /// One of: no, always, on-failure, unless-stopped.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart: Option<String>,
    /// Container only. When to download the image.
    /// One of: missing, always, never.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pull: Option<String>,
    /// Container only. The container whose network it uses, a VPN for instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub share_network: Option<String>,
    /// Container only. Where its program starts.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub directory: Option<String>,
    /// Container only. A first process that cleans up after the others.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub init: Option<bool>,
    /// Container only. Its files cannot change outside its volumes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub read_only: Option<bool>,
    /// Container only. In bytes, as much as the memory by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub swap: Option<i64>,
    /// Container only. How many processes at most.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pids: Option<i64>,
    /// Container only. Size of /dev/shm, 64 MiB by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub shared_memory: Option<i64>,
    /// Container only. Size of each log file, 10 MiB by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub log_size: Option<i64>,
    /// Container only. How many log files are kept, 3 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub log_files: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health_check: Option<ContainerCheck>,
    /// Container only. Such as NET_ADMIN.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capabilities: Option<Vec<String>>,
    /// Container only. Such as /dev/ttyUSB0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub devices: Option<Vec<String>>,
    /// Container only. dri for an integrated or AMD one.
    /// One of: dri, nvidia.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gpu: Option<String>,
    /// Container only. Its programs cannot gain rights, with sudo for instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub no_new_privileges: Option<bool>,
    /// Container only. Full access to the node: whoever controls the container controls the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub privileged: Option<bool>,
    /// Container only. Its other names on its network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub aliases: Option<Vec<String>>,
    /// Container only. Names to add to /etc/hosts, such as printer:192.168.1.20.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hosts: Option<Vec<String>>,
    /// Container only. Directories in memory, such as /tmp or /tmp:size=64m.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tmpfs: Option<Vec<String>>,
    /// Container only. Rights that it does without, or ALL.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drop_capabilities: Option<Vec<String>>,
    /// Container only. Such as nofile=1024:4096.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ulimits: Option<Vec<String>>,
    /// Container only. Settings of the kernel, for itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sysctls: Option<BTreeMap<String, String>>,
    /// Container only. Such as SIGINT.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stop_signal: Option<String>,
    /// Container only. What it runs just before each backup, which keeps what the
    /// command writes to its standard output, with the copy of the volumes.
    /// `postgresql` and `mariadb` export the database that the variables of the
    /// official image name, and VirtualFleet knows how to load them again. Anything
    /// else is a command for the shell of the container. `none` says that no export
    /// is wanted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backup_export: Option<String>,
    /// Container only. Seconds before the export is given up, 3600 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backup_export_timeout: Option<i64>,
    /// VM only. What it starts from.
    /// One of: image, iso, disk, network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub source: Option<String>,
    /// VM only.
    /// One of: linux, windows, other.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub os: Option<String>,
    /// VM only.
    /// One of: host, x86-64-v3, x86-64-v2.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_model: Option<String>,
    /// VM only. One socket per vcpu, one socket, or two threads per core.
    /// One of: sockets, cores, threads.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_topology: Option<String>,
    /// VM only. Percentage of its vcpu that it may use.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_limit: Option<i64>,
    /// VM only.
    /// One of: low, normal, high.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_priority: Option<String>,
    /// VM only. Its memory can shrink down to this while it runs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory_min: Option<i64>,
    /// VM only. The node gets back the memory that the VM does not use.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub balloon: Option<bool>,
    /// VM only. The node must have set some aside.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub huge_pages: Option<bool>,
    /// VM only. It can run VMs itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nested: Option<bool>,
    /// What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
    /// turns `nested` on, or containers in a container, which makes it
    /// privileged and gives it a volume for its images. Only for a Linux
    /// system, and not for an instance that runs in another one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub inside: Option<Vec<InstanceType>>,
    /// VM only. It can only grow.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    /// VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// VM only.
    /// One of: qcow2, raw.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_format: Option<String>,
    /// VM only.
    /// One of: virtio, scsi, sata.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_bus: Option<String>,
    /// VM only.
    /// One of: none, writeback, writethrough.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_cache: Option<String>,
    /// VM only. Operations per second at most, on each disk.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_iops: Option<i64>,
    /// VM only. The space freed in the VM goes back to the pool.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub discard: Option<bool>,
    /// VM only. More disks.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disks: Option<Vec<ExtraDisk>>,
    /// VM only, with a fixed address.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway: Option<String>,
    /// VM only, with a fixed IPv6 address. The network usually tells it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway6: Option<String>,
    /// VM only. The IPv4 address that its network always gives it, such as
    /// 192.168.122.20, without changing anything in the VM. For a VM that runs,
    /// `current` is the one that it has. Not on a bridge, where the router of the
    /// local network gives the addresses. Another address than the present one
    /// comes at its next start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reserved_ip: Option<String>,
    /// VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
    /// node and to the ports of `open`. For a new VM, on by default when others
    /// than the node can reach it: on a bridge, or on a network with a public
    /// IPv6 range.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firewall: Option<bool>,
    /// VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub open: Option<Vec<String>>,
    /// VM only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mac: Option<String>,
    /// VM only.
    /// One of: virtio, e1000e.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nic_model: Option<String>,
    /// VM only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mtu: Option<i64>,
    /// VM only. In Mbit/s at most, each way.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rate: Option<i64>,
    /// The networks that it is also on: those of the other network cards of a VM.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nics: Option<Vec<String>>,
    /// VM only. Public keys accepted for its account. Those added in another way are not here.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_keys: Option<Vec<String>>,
    /// VM only. Read on its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timezone: Option<String>,
    /// VM only. Installed on its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub packages: Option<Vec<String>>,
    /// VM only. Whether SSH accepts the password. On by default when there is one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_password: Option<bool>,
    /// VM only. Update its system on the first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub upgrade: Option<bool>,
    /// VM only. More #cloud-config for its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cloud_config: Option<String>,
    /// VM only.
    /// One of: uefi, bios.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firmware: Option<String>,
    /// VM only. What it starts from first.
    /// One of: disk, cdrom, network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub boot: Option<String>,
    /// VM only.
    /// One of: q35, i440fx.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub machine: Option<String>,
    /// VM only. Start with the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub autostart: Option<bool>,
    /// VM only. Needs UEFI.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secure_boot: Option<bool>,
    /// VM only. A TPM 2.0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tpm: Option<bool>,
    /// VM only.
    /// One of: virtio, std, none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub video: Option<String>,
    /// VM only. PCI devices of the node, such as 0000:01:00.0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pci: Option<Vec<String>>,
    /// VM only. USB devices of the node, such as 1a86:55d4.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub usb: Option<Vec<String>>,
    /// VM only. Its remote screen.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vnc: Option<bool>,
    /// VM only. Its serial console.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub serial: Option<bool>,
    /// VM only. The guest agent of QEMU, for a clean stop and to know its addresses.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub agent: Option<bool>,
    /// VM only.
    /// One of: restart, stop, dump.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub on_crash: Option<String>,
    /// VM only. Restart it when its system no longer answers.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub watchdog: Option<bool>,
    /// VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub runner: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ExtraDisk {
    /// Chosen by VirtualFleet when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    pub size: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// The ID of the app whose data it holds. It goes from one VM of the app to the next.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub owner: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Container only. A command that says whether it works. The one of the image by default.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ContainerCheck {
    /// For the shell of the container.
    pub command: String,
    /// A program to run without any shell, when there is no command.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exec: Option<Vec<String>>,
    /// In seconds, 30 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub interval: Option<i64>,
    /// In seconds, 30 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timeout: Option<i64>,
    /// Seconds during which a failure does not count, none by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub start_period: Option<i64>,
    /// Failures before it is unhealthy, 3 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub retries: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InstanceCreate {
    /// A container image. For a VM, what its source tells: a name of the
    /// catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
    /// the address of a qcow2 image with cloud-init, https://host/file.qcow2,
    /// and #sha256=HEX to check it; the address of an ISO, or its name in a
    /// pool; the name of an existing disk, as POOL/NAME.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tags: Option<Vec<String>>,
    /// A limit for a container, 0 for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<f64>,
    /// In bytes. A limit for a container, 0 for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    /// The cores it may use, such as 2-3 or 0,2.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpuset: Option<String>,
    /// Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub network: Option<String>,
    /// A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ip: Option<String>,
    /// A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ip6: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dns: Option<Vec<String>>,
    /// The name of the instance when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hostname: Option<String>,
    /// Ports of the node that lead to the instance. For a VM, in TCP only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ports: Option<Vec<Port>>,
    /// The account created on the first boot of a VM, or the one that runs the program of a container.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub user: Option<String>,
    /// Refuse to delete it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protected: Option<bool>,
    /// The instances that start before this one, when several start: those of a group, or the VMs with the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub after: Option<Vec<String>>,
    /// Seconds to wait before its start then, once those have started. 3600 at most.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub delay: Option<i64>,
    /// Seconds to wait for a clean stop before forcing it, 30 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stop_timeout: Option<i64>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub env: Option<BTreeMap<String, String>>,
    /// Container only. More variables, whose values are those of secrets of its
    /// group: it gives the name of the secret of each one. A variable is here or in
    /// `env`: the last choice counts.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub env_secrets: Option<BTreeMap<String, String>>,
    /// Container only. The secrets of its group that it reads in files, which the
    /// variables of the container do not show. It gives the name of the secret of
    /// each path, such as `/run/secrets/db-password`. The files are read-only, and
    /// any account of the container can read them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub file_secrets: Option<BTreeMap<String, String>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volumes: Option<Vec<Mount>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub command: Option<Vec<String>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoint: Option<Vec<String>>,
    /// Container only.
    /// One of: no, always, on-failure, unless-stopped.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart: Option<String>,
    /// Container only. When to download the image.
    /// One of: missing, always, never.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pull: Option<String>,
    /// Container only. The container whose network it uses, a VPN for instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub share_network: Option<String>,
    /// Container only. Where its program starts.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub directory: Option<String>,
    /// Container only. A first process that cleans up after the others.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub init: Option<bool>,
    /// Container only. Its files cannot change outside its volumes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub read_only: Option<bool>,
    /// Container only. In bytes, as much as the memory by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub swap: Option<i64>,
    /// Container only. How many processes at most.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pids: Option<i64>,
    /// Container only. Size of /dev/shm, 64 MiB by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub shared_memory: Option<i64>,
    /// Container only. Size of each log file, 10 MiB by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub log_size: Option<i64>,
    /// Container only. How many log files are kept, 3 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub log_files: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health_check: Option<ContainerCheck>,
    /// Container only. Such as NET_ADMIN.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capabilities: Option<Vec<String>>,
    /// Container only. Such as /dev/ttyUSB0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub devices: Option<Vec<String>>,
    /// Container only. dri for an integrated or AMD one.
    /// One of: dri, nvidia.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gpu: Option<String>,
    /// Container only. Its programs cannot gain rights, with sudo for instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub no_new_privileges: Option<bool>,
    /// Container only. Full access to the node: whoever controls the container controls the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub privileged: Option<bool>,
    /// Container only. Its other names on its network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub aliases: Option<Vec<String>>,
    /// Container only. Names to add to /etc/hosts, such as printer:192.168.1.20.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hosts: Option<Vec<String>>,
    /// Container only. Directories in memory, such as /tmp or /tmp:size=64m.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tmpfs: Option<Vec<String>>,
    /// Container only. Rights that it does without, or ALL.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drop_capabilities: Option<Vec<String>>,
    /// Container only. Such as nofile=1024:4096.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ulimits: Option<Vec<String>>,
    /// Container only. Settings of the kernel, for itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sysctls: Option<BTreeMap<String, String>>,
    /// Container only. Such as SIGINT.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stop_signal: Option<String>,
    /// Container only. What it runs just before each backup, which keeps what the
    /// command writes to its standard output, with the copy of the volumes.
    /// `postgresql` and `mariadb` export the database that the variables of the
    /// official image name, and VirtualFleet knows how to load them again. Anything
    /// else is a command for the shell of the container. `none` says that no export
    /// is wanted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backup_export: Option<String>,
    /// Container only. Seconds before the export is given up, 3600 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backup_export_timeout: Option<i64>,
    /// VM only. What it starts from.
    /// One of: image, iso, disk, network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub source: Option<String>,
    /// VM only.
    /// One of: linux, windows, other.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub os: Option<String>,
    /// VM only.
    /// One of: host, x86-64-v3, x86-64-v2.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_model: Option<String>,
    /// VM only. One socket per vcpu, one socket, or two threads per core.
    /// One of: sockets, cores, threads.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_topology: Option<String>,
    /// VM only. Percentage of its vcpu that it may use.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_limit: Option<i64>,
    /// VM only.
    /// One of: low, normal, high.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_priority: Option<String>,
    /// VM only. Its memory can shrink down to this while it runs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory_min: Option<i64>,
    /// VM only. The node gets back the memory that the VM does not use.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub balloon: Option<bool>,
    /// VM only. The node must have set some aside.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub huge_pages: Option<bool>,
    /// VM only. It can run VMs itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nested: Option<bool>,
    /// What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
    /// turns `nested` on, or containers in a container, which makes it
    /// privileged and gives it a volume for its images. Only for a Linux
    /// system, and not for an instance that runs in another one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub inside: Option<Vec<InstanceType>>,
    /// VM only. It can only grow.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    /// VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// VM only.
    /// One of: qcow2, raw.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_format: Option<String>,
    /// VM only.
    /// One of: virtio, scsi, sata.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_bus: Option<String>,
    /// VM only.
    /// One of: none, writeback, writethrough.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_cache: Option<String>,
    /// VM only. Operations per second at most, on each disk.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_iops: Option<i64>,
    /// VM only. The space freed in the VM goes back to the pool.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub discard: Option<bool>,
    /// VM only. More disks.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disks: Option<Vec<ExtraDisk>>,
    /// VM only, with a fixed address.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway: Option<String>,
    /// VM only, with a fixed IPv6 address. The network usually tells it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway6: Option<String>,
    /// VM only. The IPv4 address that its network always gives it, such as
    /// 192.168.122.20, without changing anything in the VM. For a VM that runs,
    /// `current` is the one that it has. Not on a bridge, where the router of the
    /// local network gives the addresses. Another address than the present one
    /// comes at its next start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reserved_ip: Option<String>,
    /// VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
    /// node and to the ports of `open`. For a new VM, on by default when others
    /// than the node can reach it: on a bridge, or on a network with a public
    /// IPv6 range.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firewall: Option<bool>,
    /// VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub open: Option<Vec<String>>,
    /// VM only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mac: Option<String>,
    /// VM only.
    /// One of: virtio, e1000e.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nic_model: Option<String>,
    /// VM only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mtu: Option<i64>,
    /// VM only. In Mbit/s at most, each way.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rate: Option<i64>,
    /// The networks that it is also on: those of the other network cards of a VM.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nics: Option<Vec<String>>,
    /// VM only. Public keys accepted for its account. Those added in another way are not here.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_keys: Option<Vec<String>>,
    /// VM only. Read on its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timezone: Option<String>,
    /// VM only. Installed on its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub packages: Option<Vec<String>>,
    /// VM only. Whether SSH accepts the password. On by default when there is one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_password: Option<bool>,
    /// VM only. Update its system on the first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub upgrade: Option<bool>,
    /// VM only. More #cloud-config for its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cloud_config: Option<String>,
    /// VM only.
    /// One of: uefi, bios.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firmware: Option<String>,
    /// VM only. What it starts from first.
    /// One of: disk, cdrom, network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub boot: Option<String>,
    /// VM only.
    /// One of: q35, i440fx.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub machine: Option<String>,
    /// VM only. Start with the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub autostart: Option<bool>,
    /// VM only. Needs UEFI.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secure_boot: Option<bool>,
    /// VM only. A TPM 2.0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tpm: Option<bool>,
    /// VM only.
    /// One of: virtio, std, none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub video: Option<String>,
    /// VM only. PCI devices of the node, such as 0000:01:00.0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pci: Option<Vec<String>>,
    /// VM only. USB devices of the node, such as 1a86:55d4.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub usb: Option<Vec<String>>,
    /// VM only. Its remote screen.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vnc: Option<bool>,
    /// VM only. Its serial console.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub serial: Option<bool>,
    /// VM only. The guest agent of QEMU, for a clean stop and to know its addresses.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub agent: Option<bool>,
    /// VM only.
    /// One of: restart, stop, dump.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub on_crash: Option<String>,
    /// VM only. Restart it when its system no longer answers.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub watchdog: Option<bool>,
    /// VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub runner: Option<bool>,
    /// Lowercase letters, digits and dashes. To create it inside another
    /// instance, start with the name of that one: home/mqtt.
    pub name: String,
    pub r#type: InstanceType,
    /// default, or the one of its parent, when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    /// VM only. Password of its account, for the console and for SSH.
    /// 8 to 72 bytes. The server only keeps a hash of it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    /// VM only, from a ready-made image. The scripts that it runs once it has
    /// started, in this order. When one fails, the next ones do not run.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub scripts: Option<Vec<String>>,
    /// What the scripts ask for. Two that ask for the same name share its value.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub values: Option<BTreeMap<String, String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes. A setting given as null goes back to its default value,
/// and so does an environment variable that goes away. The SSH keys and the
/// password of a VM change at once, through its guest agent: it must run.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InstanceChange {
    /// A container image. For a VM, what its source tells: a name of the
    /// catalog such as debian-13 or debian-13@0a1b2c3d4e5f for one version, or
    /// the address of a qcow2 image with cloud-init, https://host/file.qcow2,
    /// and #sha256=HEX to check it; the address of an ISO, or its name in a
    /// pool; the name of an existing disk, as POOL/NAME.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tags: Option<Vec<String>>,
    /// A limit for a container, 0 for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<f64>,
    /// In bytes. A limit for a container, 0 for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    /// The cores it may use, such as 2-3 or 0,2.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpuset: Option<String>,
    /// Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub network: Option<String>,
    /// A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ip: Option<String>,
    /// A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ip6: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dns: Option<Vec<String>>,
    /// The name of the instance when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hostname: Option<String>,
    /// Ports of the node that lead to the instance. For a VM, in TCP only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ports: Option<Vec<Port>>,
    /// The account created on the first boot of a VM, or the one that runs the program of a container.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub user: Option<String>,
    /// Refuse to delete it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protected: Option<bool>,
    /// The instances that start before this one, when several start: those of a group, or the VMs with the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub after: Option<Vec<String>>,
    /// Seconds to wait before its start then, once those have started. 3600 at most.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub delay: Option<i64>,
    /// Seconds to wait for a clean stop before forcing it, 30 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stop_timeout: Option<i64>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub env: Option<BTreeMap<String, String>>,
    /// Container only. More variables, whose values are those of secrets of its
    /// group: it gives the name of the secret of each one. A variable is here or in
    /// `env`: the last choice counts.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub env_secrets: Option<BTreeMap<String, String>>,
    /// Container only. The secrets of its group that it reads in files, which the
    /// variables of the container do not show. It gives the name of the secret of
    /// each path, such as `/run/secrets/db-password`. The files are read-only, and
    /// any account of the container can read them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub file_secrets: Option<BTreeMap<String, String>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volumes: Option<Vec<Mount>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub command: Option<Vec<String>>,
    /// Container only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoint: Option<Vec<String>>,
    /// Container only.
    /// One of: no, always, on-failure, unless-stopped.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart: Option<String>,
    /// Container only. When to download the image.
    /// One of: missing, always, never.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pull: Option<String>,
    /// Container only. The container whose network it uses, a VPN for instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub share_network: Option<String>,
    /// Container only. Where its program starts.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub directory: Option<String>,
    /// Container only. A first process that cleans up after the others.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub init: Option<bool>,
    /// Container only. Its files cannot change outside its volumes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub read_only: Option<bool>,
    /// Container only. In bytes, as much as the memory by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub swap: Option<i64>,
    /// Container only. How many processes at most.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pids: Option<i64>,
    /// Container only. Size of /dev/shm, 64 MiB by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub shared_memory: Option<i64>,
    /// Container only. Size of each log file, 10 MiB by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub log_size: Option<i64>,
    /// Container only. How many log files are kept, 3 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub log_files: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health_check: Option<ContainerCheck>,
    /// Container only. Such as NET_ADMIN.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capabilities: Option<Vec<String>>,
    /// Container only. Such as /dev/ttyUSB0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub devices: Option<Vec<String>>,
    /// Container only. dri for an integrated or AMD one.
    /// One of: dri, nvidia.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gpu: Option<String>,
    /// Container only. Its programs cannot gain rights, with sudo for instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub no_new_privileges: Option<bool>,
    /// Container only. Full access to the node: whoever controls the container controls the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub privileged: Option<bool>,
    /// Container only. Its other names on its network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub aliases: Option<Vec<String>>,
    /// Container only. Names to add to /etc/hosts, such as printer:192.168.1.20.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hosts: Option<Vec<String>>,
    /// Container only. Directories in memory, such as /tmp or /tmp:size=64m.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tmpfs: Option<Vec<String>>,
    /// Container only. Rights that it does without, or ALL.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drop_capabilities: Option<Vec<String>>,
    /// Container only. Such as nofile=1024:4096.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ulimits: Option<Vec<String>>,
    /// Container only. Settings of the kernel, for itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sysctls: Option<BTreeMap<String, String>>,
    /// Container only. Such as SIGINT.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stop_signal: Option<String>,
    /// Container only. What it runs just before each backup, which keeps what the
    /// command writes to its standard output, with the copy of the volumes.
    /// `postgresql` and `mariadb` export the database that the variables of the
    /// official image name, and VirtualFleet knows how to load them again. Anything
    /// else is a command for the shell of the container. `none` says that no export
    /// is wanted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backup_export: Option<String>,
    /// Container only. Seconds before the export is given up, 3600 by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backup_export_timeout: Option<i64>,
    /// VM only. What it starts from.
    /// One of: image, iso, disk, network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub source: Option<String>,
    /// VM only.
    /// One of: linux, windows, other.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub os: Option<String>,
    /// VM only.
    /// One of: host, x86-64-v3, x86-64-v2.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_model: Option<String>,
    /// VM only. One socket per vcpu, one socket, or two threads per core.
    /// One of: sockets, cores, threads.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_topology: Option<String>,
    /// VM only. Percentage of its vcpu that it may use.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_limit: Option<i64>,
    /// VM only.
    /// One of: low, normal, high.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpu_priority: Option<String>,
    /// VM only. Its memory can shrink down to this while it runs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory_min: Option<i64>,
    /// VM only. The node gets back the memory that the VM does not use.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub balloon: Option<bool>,
    /// VM only. The node must have set some aside.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub huge_pages: Option<bool>,
    /// VM only. It can run VMs itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nested: Option<bool>,
    /// What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
    /// turns `nested` on, or containers in a container, which makes it
    /// privileged and gives it a volume for its images. Only for a Linux
    /// system, and not for an instance that runs in another one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub inside: Option<Vec<InstanceType>>,
    /// VM only. It can only grow.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    /// VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// VM only.
    /// One of: qcow2, raw.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_format: Option<String>,
    /// VM only.
    /// One of: virtio, scsi, sata.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_bus: Option<String>,
    /// VM only.
    /// One of: none, writeback, writethrough.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_cache: Option<String>,
    /// VM only. Operations per second at most, on each disk.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk_iops: Option<i64>,
    /// VM only. The space freed in the VM goes back to the pool.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub discard: Option<bool>,
    /// VM only. More disks.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disks: Option<Vec<ExtraDisk>>,
    /// VM only, with a fixed address.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway: Option<String>,
    /// VM only, with a fixed IPv6 address. The network usually tells it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway6: Option<String>,
    /// VM only. The IPv4 address that its network always gives it, such as
    /// 192.168.122.20, without changing anything in the VM. For a VM that runs,
    /// `current` is the one that it has. Not on a bridge, where the router of the
    /// local network gives the addresses. Another address than the present one
    /// comes at its next start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reserved_ip: Option<String>,
    /// VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
    /// node and to the ports of `open`. For a new VM, on by default when others
    /// than the node can reach it: on a bridge, or on a network with a public
    /// IPv6 range.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firewall: Option<bool>,
    /// VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub open: Option<Vec<String>>,
    /// VM only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mac: Option<String>,
    /// VM only.
    /// One of: virtio, e1000e.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nic_model: Option<String>,
    /// VM only.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mtu: Option<i64>,
    /// VM only. In Mbit/s at most, each way.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rate: Option<i64>,
    /// The networks that it is also on: those of the other network cards of a VM.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub nics: Option<Vec<String>>,
    /// VM only. Public keys accepted for its account. Those added in another way are not here.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_keys: Option<Vec<String>>,
    /// VM only. Read on its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timezone: Option<String>,
    /// VM only. Installed on its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub packages: Option<Vec<String>>,
    /// VM only. Whether SSH accepts the password. On by default when there is one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_password: Option<bool>,
    /// VM only. Update its system on the first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub upgrade: Option<bool>,
    /// VM only. More #cloud-config for its first boot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cloud_config: Option<String>,
    /// VM only.
    /// One of: uefi, bios.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firmware: Option<String>,
    /// VM only. What it starts from first.
    /// One of: disk, cdrom, network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub boot: Option<String>,
    /// VM only.
    /// One of: q35, i440fx.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub machine: Option<String>,
    /// VM only. Start with the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub autostart: Option<bool>,
    /// VM only. Needs UEFI.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secure_boot: Option<bool>,
    /// VM only. A TPM 2.0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tpm: Option<bool>,
    /// VM only.
    /// One of: virtio, std, none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub video: Option<String>,
    /// VM only. PCI devices of the node, such as 0000:01:00.0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pci: Option<Vec<String>>,
    /// VM only. USB devices of the node, such as 1a86:55d4.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub usb: Option<Vec<String>>,
    /// VM only. Its remote screen.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vnc: Option<bool>,
    /// VM only. Its serial console.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub serial: Option<bool>,
    /// VM only. The guest agent of QEMU, for a clean stop and to know its addresses.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub agent: Option<bool>,
    /// VM only.
    /// One of: restart, stop, dump.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub on_crash: Option<String>,
    /// VM only. Restart it when its system no longer answers.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub watchdog: Option<bool>,
    /// VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub runner: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    /// VM only. Another password for its account, 8 to 72 bytes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct InstanceClone {
    pub name: String,
    /// The one of the original when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DriftChoice {
    /// `accept` keeps the instance as it is now. `restore` gives it back what
    /// VirtualFleet knows.
    /// One of: accept, restore.
    pub choice: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Adds a replica when a measure stays over its threshold, and removes one
/// when they all stay low. Each measure is an average over the instances.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScalingRule {
    /// Instances, the origin included.
    pub min: i64,
    /// Instances, the origin included.
    pub max: i64,
    pub when: Vec<Threshold>,
    /// Every threshold must be crossed to add a replica, not just one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub all: Option<bool>,
    /// Seconds over a threshold before adding a replica.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub r#for: Option<i64>,
    /// Part of the thresholds, in percent, under which a replica is too many.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub down: Option<i64>,
    /// Seconds under this part before removing a replica.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub down_for: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Threshold {
    pub measure: Measure,
    pub value: f64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Scaling {
    /// The origin.
    pub instance: String,
    /// The origin, then its replicas.
    pub instances: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub auto: Option<ScalingRule>,
    /// Only what can be measured now.
    pub measures: Vec<Threshold>,
    /// Volumes that the replicas would write to together.
    pub local_state: Vec<String>,
    /// Each PostgreSQL of the catalog that these instances are connected to, without its PgBouncer.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub databases: Option<Vec<ScalingDatabase>>,
    /// Why the automatic scaling does not work.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_change: Option<ScalingEvent>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScalingDatabase {
    pub app: String,
    /// Its connections, counted every minute.
    pub used: i64,
    /// Those that it accepts.
    pub limit: i64,
    /// Those of these instances, together.
    pub own: i64,
    /// Its PgBouncer is on.
    pub pooled: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScalingEvent {
    pub time: String,
    /// How many there are since.
    pub instances: i64,
    pub added: bool,
    /// One of: overload, refusals, quiet, bounds.
    pub cause: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub measure: Option<Measure>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub value: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub threshold: Option<f64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Either a number of replicas or some rules.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScalingChange {
    /// Without the origin.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub replicas: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub auto: Option<ScalingRule>,
    /// Accept that the replicas write to the volumes of the origin.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub force: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScalingStarted {
    pub scaling: Scaling,
    pub operations: Vec<Operation>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct HealthCheck {
    /// `tcp` opens the port, `http` also expects an answer under 400. `udp`, for an entrypoint in UDP and its default, only makes sure that the port does not refuse: in UDP, silence is no failure.
    /// One of: tcp, http, udp.
    pub kind: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
    /// Seconds between two checks.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub every: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Automatic, or a certificate with its key.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct CertificateSource {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub auto: Option<bool>,
    /// In PEM: the certificate, then the intermediate ones.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub chain: Option<String>,
    /// In PEM.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub key: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What is absent does not change, or has its default value for a new entrypoint.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct EntrypointChange {
    /// A managed container or VM. The replicas of a container receive traffic too.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    /// Known already if the instance only publishes one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target_port: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protocol: Option<EntrypointProtocol>,
    /// Address of the node to listen on, every one when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub address: Option<String>,
    /// 443 for HTTPS and 80 for HTTP by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub port: Option<i64>,
    /// Domain to answer to, every one when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host: Option<String>,
    /// Makes the domain lead to this node. By default, when VirtualFleet manages it and nothing is there yet.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dns: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub certificate: Option<CertificateSource>,
    /// The isolated groups whose instances may use it, and nobody else. Everybody may when it is empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<Vec<String>>,
    /// The IP addresses that may use it, such as `203.0.113.7`, or whole networks,
    /// such as `2001:db8:1::/48`, and nobody else. Others get the answer of a domain
    /// that does not exist. Everybody may when it is empty. With `from`, both the
    /// addresses and the groups may.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub allow: Option<Vec<String>>,
    /// Visitors must give it before anything else, over HTTPS only. Nothing gives it
    /// back later. To change it closes what it had opened. Empty to ask for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    /// Counts the visitors and the pages that they see. Off by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visits: Option<bool>,
    /// The IP addresses and the networks whose visits do not count, such as yours.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub uncounted: Option<Vec<String>>,
    /// In HTTP and HTTPS, the addresses and networks of the relays that stand before this
    /// entrypoint, or `cloudflare` for all of its own. They are believed when they
    /// say, in `X-Forwarded-For`, for whom they speak: this address is then the one that
    /// `allow` checks, that the visits count and that the program gets. From anyone
    /// else, this header is ignored.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub relays: Option<Vec<String>>,
    /// In HTTP and HTTPS, shows a page that says so instead of the site, with the status
    /// 503. The instances keep running, and get nothing.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub maintenance: Option<bool>,
    /// What the page of the maintenance says, as plain text. Empty for the usual words.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
    /// In HTTP and HTTPS, the requests that one address may send in a minute, 10 at least,
    /// or 0 for no limit, as by default. Beyond, it gets the status 429. Behind a relay
    /// that `relays` does not name, all the visitors share one address, and so this limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visitor_limit: Option<i64>,
    /// Sends port 80, in HTTP, to this HTTPS entrypoint. By default, only for a new one on port 443.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub redirect: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub check: Option<HealthCheck>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub algorithm: Option<BalancingAlgorithm>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub origin_weight: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub replica_weight: Option<i64>,
    /// Requests at once for each instance, 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_active: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub over: Option<Overflow>,
    /// Requests that may wait.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub queue: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct EntrypointCreate {
    pub name: String,
    pub entrypoint: EntrypointChange,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub scaling: Option<ScalingChange>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Entrypoint {
    pub name: String,
    pub target: String,
    pub target_port: i64,
    pub protocol: EntrypointProtocol,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub address: Option<String>,
    pub port: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host: Option<String>,
    /// VirtualFleet makes the domain lead to this node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dns: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subdomain: Option<Subdomain>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub certificate: Option<EntrypointCertificate>,
    /// The only groups whose instances may use it. Absent for everybody.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<Vec<String>>,
    /// The only addresses and networks that may use it. Absent for everybody.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub allow: Option<Vec<String>>,
    /// Visitors must give a password.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<bool>,
    /// Its visitors are counted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visits: Option<bool>,
    /// The addresses and networks whose visits do not count. Absent for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub uncounted: Option<Vec<String>>,
    /// The relays that are believed about the address of the visitors. Absent for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub relays: Option<Vec<String>>,
    /// A page says that the site is in maintenance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub maintenance: Option<bool>,
    /// What this page says, even when it is off. Absent for the usual words.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
    /// The requests that one address may send in a minute. Absent for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visitor_limit: Option<i64>,
    /// It leads to a preview: its password is the one of all the previews of the project.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub preview: Option<bool>,
    /// Port 80, in HTTP, leads to it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub redirect: Option<bool>,
    /// Why the redirect does not work.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub redirect_problem: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reach: Option<EntrypointReach>,
    pub check: HealthCheck,
    pub algorithm: BalancingAlgorithm,
    pub origin_weight: i64,
    pub replica_weight: i64,
    pub max_active: i64,
    pub over: Overflow,
    pub queue: i64,
    /// `unavailable` when no instance can answer, `closed` when the port
    /// cannot be opened, `maintenance` when a page says so instead of the site.
    /// One of: serving, unavailable, closed, maintenance.
    pub state: String,
    /// Why it is closed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    pub traffic: Traffic,
    /// The origin, then its replicas.
    pub instances: Vec<EntrypointInstance>,
    pub created_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitCount {
    /// Each fingerprint counts once. A home, or an office, often has a single address.
    pub visitors: i64,
    /// How many times they came. A new visit begins after 30 minutes without a page.
    pub visits: i64,
    /// Pages seen, in HTTP and HTTPS only.
    pub views: i64,
    /// Bytes received from them, in TCP and UDP only.
    pub r#in: i64,
    /// Bytes sent to them, in TCP and UDP only.
    pub out: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The requests that are no page seen by somebody.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitApart {
    /// Requests of the robots that say so and of the programs.
    pub robots: i64,
    /// Requests that got an error.
    pub errors: i64,
    /// What the pages load, and what programs ask for.
    pub files: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Where an address probably is. What is not known is absent.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitPlace {
    /// Two letters, such as `FR`, or `local` for a private address.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub country: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub city: Option<String>,
    /// Who gives access to the Internet.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub provider: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitDay {
    /// In the time zone of the node, such as 2027-01-31.
    pub date: String,
    pub count: VisitCount,
    pub apart: VisitApart,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitGroup {
    pub place: VisitPlace,
    pub count: VisitCount,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitedPage {
    /// Without what follows `?`. What looks like a token is replaced by `…`.
    pub path: String,
    pub count: VisitCount,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Visitor {
    /// The fingerprint, which comes from the address and from a key of this entrypoint.
    pub id: String,
    pub place: VisitPlace,
    pub count: VisitCount,
    /// It may come before the period.
    pub first_at: String,
    pub last_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitedView {
    pub time: String,
    pub visitor: String,
    pub place: VisitPlace,
    pub path: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The base that tells the places: DB-IP Lite, under the CC BY 4.0 licence. Who shows them must link to https://db-ip.com.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitPlaces {
    /// False when the settings say not to.
    pub wanted: bool,
    /// Of the base in use, such as 2027-01. Absent until there is one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub month: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub loading: Option<bool>,
    /// Why there is none, or no newer one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failure: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Visits {
    /// False when nobody counts the visitors now. What was counted stays.
    pub counting: bool,
    /// The visits of today alone take all the room that the settings give: no more are counted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub full: Option<bool>,
    /// The first day that is kept.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub since: Option<String>,
    pub total: VisitCount,
    pub today: VisitCount,
    pub apart: VisitApart,
    /// Every day of the period, the last one being today.
    pub days: Vec<VisitDay>,
    /// The 50 first ones.
    pub countries: Vec<VisitGroup>,
    /// The 50 first ones.
    pub cities: Vec<VisitGroup>,
    /// The 50 first ones.
    pub providers: Vec<VisitGroup>,
    /// The 1000 most seen.
    pub pages: Vec<VisitedPage>,
    /// How many different pages were seen.
    pub pages_seen: i64,
    /// The last 100 who came.
    pub visitors: Vec<Visitor>,
    /// The last 50 pages seen.
    pub latest: Vec<VisitedView>,
    pub places: VisitPlaces,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitTrail {
    pub visitor: Visitor,
    /// The pages, the first one first: the last 200 at most.
    pub steps: Vec<VisitStep>,
    /// There are older ones.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub more: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VisitStep {
    pub time: String,
    pub path: String,
    /// Another visit begins.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub begins: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Whether the Internet reaches it by its domain. Absent without a domain,
/// when the domain only leads to private addresses, and before the first look.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct EntrypointReach {
    /// `confirmed`: someone came from the Internet in the last day, or the node
    /// finds itself at its public address. `unconfirmed`: neither, which is not
    /// always a problem, since some routers do not let the node come back to
    /// itself. `elsewhere`: the domain leads to another address than the one of
    /// the node, as it does behind a relay. `nowhere`: it has no address.
    /// One of: confirmed, unconfirmed, elsewhere, nowhere.
    pub state: String,
    /// Where the domain leads.
    pub addresses: Vec<String>,
    /// What the node meets at the public address: itself, another program,
    /// something that nothing identifies, a refusal, or no answer.
    /// One of: self, other, open, refused, silent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub found: Option<String>,
    /// The private address of the node, when what links it to the Internet must send the ports there.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub forward_to: Option<String>,
    /// Those that must be open from the Internet, the one of the redirect included.
    pub ports: Vec<i64>,
    /// When someone last came from the Internet, since the server started.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub visited_at: Option<String>,
    pub checked_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct EntrypointCertificate {
    pub auto: bool,
    /// `failed` when there is none, or when it is old and cannot be renewed.
    /// One of: pending, valid, failed, expired.
    pub state: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub issuer: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    /// Why the last request failed: the authority did not find this node
    /// behind the domain, refused because there were too many requests, or
    /// did not answer. `provider`: the DNS provider did not take the proof.
    /// One of: domain, rate_limit, unreachable, provider, other.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    /// What the authority said.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failure: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub next_try: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct EntrypointInstance {
    pub name: String,
    pub replica: bool,
    /// One of: receiving, starting, failing, draining, paused, down.
    pub state: String,
    /// What its health check found.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failure: Option<String>,
    /// The user took it out.
    pub paused: bool,
    pub traffic: Traffic,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// An average over the last seconds. In TCP, a request is a connection. In UDP,
/// it is a session: what an address and a port of a client exchange with an
/// instance, until a silence.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Traffic {
    /// Per second.
    pub requests: f64,
    /// Per second.
    pub errors: f64,
    /// Seconds before the answer that 95 % of the requests do not exceed. Absent without a request.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub latency: Option<f64>,
    /// Requests in progress.
    pub active: i64,
    /// Requests that wait for room.
    pub waiting: i64,
    /// Bytes per second from the clients.
    pub r#in: f64,
    /// Bytes per second to the clients.
    pub out: f64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct EntrypointList {
    pub items: Vec<Entrypoint>,
    /// Among 80 and 443, those that another program has.
    pub busy_ports: Vec<BusyPort>,
    /// Who issues the automatic certificates.
    pub authority: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Warnings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BusyPort {
    pub port: i64,
    /// The program or the container that has it, if it is known.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub holder: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct CheckList {
    pub items: Vec<CheckResult>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct CheckResult {
    /// One of: port, redirect, domain, target, state.
    pub subject: String,
    /// One of: ok, warning, failed.
    pub status: String,
    /// One of: port_free, port_shared, port_taken, port_denied, redirect_ready, redirect_taken, redirect_denied, redirect_answered, domain_here, domain_elsewhere, domain_unknown, domain_taken, domain_managed, target_answers, target_silent, target_unhealthy, target_stopped, local_state.
    pub reason: String,
    pub details: BTreeMap<String, String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Plan {
    pub actions: Vec<String>,
    /// The settings that would change.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub changes: Option<Vec<SettingChange>>,
    /// The running instances that would stop for a while.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub interrupts: Option<Vec<String>>,
    /// Others may be touched too, but an engine inside does not answer.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub unlisted: Option<bool>,
    /// For a deletion: the disks or volumes that VirtualFleet made for the
    /// instance. They are deleted with it, unless `keep_volumes`. The others
    /// always stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volumes: Option<Vec<String>>,
    /// What it is better to know first, such as a lack of memory.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SettingChange {
    pub setting: String,
    /// Absent for the default value.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub before: Option<serde_json::Value>,
    /// Absent for the default value.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub after: Option<serde_json::Value>,
    /// `live`: at once. `restart`: when the instance starts again.
    /// `recreate`: in a new container, which keeps the volumes.
    /// One of: live, restart, recreate.
    pub effect: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Operation {
    pub id: String,
    pub action: OperationAction,
    pub instance: String,
    pub r#type: InstanceType,
    /// One of: pending, running, succeeded, failed.
    pub status: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// Who asked for it. Absent for the operations of older versions.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub actor: Option<Actor>,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<String>,
    /// What it is better to know, such as a lack of memory. Only in the
    /// answer to the request for the operation.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OperationList {
    pub items: Vec<Operation>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Network {
    pub name: String,
    pub engine: Engine,
    pub ownership: Ownership,
    /// Absent for a network that VirtualFleet cannot make.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub kind: Option<NetworkKind>,
    /// It holds the instances that name no network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub driver: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subnets: Option<Vec<String>>,
    /// The network card of the node that a bridge uses.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub interface: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project: Option<String>,
    /// The only group that may use it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    pub members: Vec<NetworkMember>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct NetworkMember {
    pub name: String,
    pub r#type: InstanceType,
    /// Absent when the instance is stopped, or when only the router of the local network knows it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub address: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct NetworkList {
    pub items: Vec<Network>,
    /// The network cards of the node, for a bridge.
    pub cards: Vec<NetworkCard>,
    /// A range of addresses that nothing uses.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub free_range: Option<String>,
    /// A private IPv6 range that nothing uses.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub free_range6: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Warnings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct NetworkCard {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub addresses: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway: Option<String>,
    /// It is a bridge of the node: the VMs on it reach the node too.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub bridge: Option<bool>,
    /// A Wi-Fi card cannot carry a bridge.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub wireless: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct NetworkCreate {
    pub name: String,
    /// The instances that the network is for.
    pub r#type: InstanceType,
    pub kind: NetworkKind,
    /// Such as 10.84.1.0/24, a free one by default. For the containers of a
    /// bridge, the part of the local network that they may take, outside the
    /// addresses that its router gives.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub range: Option<String>,
    /// IPv6 addresses too, for a network that is not a bridge: `auto`, or a
    /// range from /48 to /112. The node hides a private one, inside fd00::/8,
    /// behind its own address. It passes a public one on: a router must send it
    /// to the node, and its instances are then reached directly, on the ports
    /// that a VM opens or that a container publishes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub range6: Option<String>,
    /// The network card of the node, for a bridge. The only one by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub interface: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BridgeCreate {
    /// The network card of the node. The only one by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub card: Option<String>,
    /// Go on although rules of the firewall of the node name the card, or cannot be
    /// read. With a bridge, they no longer see what comes in. The dry run gives them
    /// in `warnings`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accept_firewall: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BridgeList {
    pub items: Vec<Bridge>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trial: Option<BridgeTrial>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Bridge {
    pub name: String,
    /// The network card that it holds.
    pub card: String,
    /// What sets the network of the node, such as `systemd-networkd`.
    pub manager: String,
    /// What VirtualFleet wrote for it.
    pub files: Vec<String>,
    /// The networks that use it.
    pub networks: Vec<String>,
    pub created_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The first rule that matches decides. What is absent matches everything.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallRule {
    pub action: FirewallAction,
    pub direction: FirewallDirection,
    /// One of the `protocols` of the driver, such as tcp.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protocol: Option<String>,
    /// Of the destination: 22, 8000:8010, or several with commas.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ports: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub source_ports: Option<String>,
    /// An address or a network, such as 192.168.1.0/24.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub to: Option<String>,
    /// The interface of the node that it comes through.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub enter: Option<String>,
    /// The interface of the node that it goes out by.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub leave: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub family: Option<FirewallFamily>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub comment: Option<String>,
    /// What goes to the journal: the connections that begin, or every packet.
    /// One of: new, all.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub log: Option<String>,
    /// It is kept, and does nothing.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disabled: Option<bool>,
    /// The profile of UFW that the ports come from.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub app: Option<String>,
    /// A rule of the driver that the other fields cannot tell. It can be moved or deleted, not changed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub foreign: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallRedirect {
    /// One of: tcp, udp.
    pub protocol: String,
    /// The one of the node.
    pub port: i64,
    /// Another port of the node, or an address and a port such as 192.168.1.20:80.
    pub to: String,
    /// Only for this address or network.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub enter: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub comment: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disabled: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What happens to what no rule matches.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallDefaults {
    pub r#in: FirewallAction,
    pub out: FirewallAction,
    pub forward: FirewallAction,
    /// For the ports that containers publish and that no rule names: `allow` or `deny`. Once a rule lets someone in to such a port, `in` applies to the others.
    pub published: FirewallAction,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallConfig {
    /// `ufw` or `nftables`. Only one applies at a time.
    pub driver: String,
    pub enabled: bool,
    pub defaults: FirewallDefaults,
    /// One of the `logging` of the driver, from `off`.
    pub logging: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rules: Option<Vec<FirewallRule>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub redirects: Option<Vec<FirewallRedirect>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallChange {
    pub config: FirewallConfig,
    /// The one of the firewall that was read.
    pub revision: String,
    /// The one of the account. Neither a check nor the socket of the node needs it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    /// Of the authenticator app, or a recovery code. Only with the double authentication.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub code: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallDriver {
    pub name: String,
    pub installed: bool,
    pub active: bool,
    /// The one to install to have it.
    pub package: String,
    pub protocols: Vec<String>,
    pub logging: Vec<String>,
    /// It can redirect ports.
    pub redirects: bool,
    /// A rule can log every packet.
    pub log_all: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallOthers {
    /// The program that made them, when their names tell: docker, libvirt, fail2ban or virtualfleet.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub owner: Option<String>,
    pub table: String,
    pub lines: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The last change, unless it was kept.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallTrial {
    pub id: String,
    /// `applying`, then `waiting` for someone to keep it. Else `undoing`, then
    /// `undone`, or `broken` when the node could not go back.
    /// One of: applying, waiting, undoing, undone, broken.
    pub phase: String,
    /// Seconds left to keep it, while it waits.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub remaining: Option<i64>,
    /// Why it was undone: nobody kept it in time, someone canceled it, or it could not be applied.
    /// One of: expired, canceled, failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cause: Option<String>,
    /// The same in words.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    pub started: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Firewall {
    pub config: FirewallConfig,
    /// It changes with the rules, whoever changes them.
    pub revision: String,
    pub drivers: Vec<FirewallDriver>,
    /// VirtualFleet changed it already.
    pub managed: bool,
    pub others: Vec<FirewallOthers>,
    /// A firewall that VirtualFleet does not know how to change, such as firewalld. Nothing can be changed while it runs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub blocker: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trial: Option<FirewallTrial>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallClosure {
    pub protocol: String,
    pub port: i64,
    pub families: Vec<FirewallFamily>,
    /// What answers there: the SSH of the node, the interface of VirtualFleet, an entrypoint, an instance or another program.
    /// One of: ssh, interface, entrypoint, instance, program.
    pub role: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    /// Only for some of those who can come.
    pub partly: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallPlan {
    /// The ports in use that it closes, those of the node that matter most first.
    pub closes: Vec<FirewallClosure>,
    /// You could not come back from where you are.
    pub session: bool,
    /// The node would no longer reach the Internet by itself: no name, no update.
    pub outgoing: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallAnswer {
    /// The `id` of the change that is tried.
    pub trial: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct FirewallEntry {
    pub at: String,
    /// It was let in.
    pub passed: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub enter: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub leave: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub to: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protocol: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub port: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The last change of the network, unless it was kept.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BridgeTrial {
    pub bridge: String,
    pub card: String,
    /// One of: create, remove.
    pub action: String,
    /// `applying`, then `waiting` for someone to keep it. Else `undoing`, then
    /// `undone`, or `broken` when the node only has its address back until it
    /// starts again.
    /// One of: applying, waiting, undoing, undone, broken.
    pub phase: String,
    /// Seconds left to keep it, while it waits.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub remaining: Option<i64>,
    /// Why it was undone: nobody kept it in time, someone canceled it, or the network did not answer.
    /// One of: expired, canceled, failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cause: Option<String>,
    /// The same in words.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Volume {
    pub name: String,
    pub engine: Engine,
    pub kind: VolumeKind,
    pub ownership: Ownership,
    /// libvirt storage pool.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// For a container volume in a pool, the directory of the node with its files. They stay when the volume is deleted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
    /// The most it can hold. Absent without a limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capacity: Option<i64>,
    /// What it takes. Absent while it is not known.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub used: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project: Option<String>,
    /// The instance that it was made for, which may be gone.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub made_for: Option<String>,
    /// The instances that have it, running or not.
    pub used_by: Vec<String>,
    /// Other disks only hold their differences with it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub base: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VolumeCreate {
    pub name: String,
    /// A storage pool of the node. By default, the volume is where Docker keeps its own.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct VolumeList {
    pub items: Vec<Volume>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Warnings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Pool {
    pub name: String,
    pub ownership: Ownership,
    /// Absent unless it is a directory of the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
    pub active: bool,
    /// It holds the images, and the disks that name no pool.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capacity: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub available: Option<i64>,
    pub volumes: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PoolList {
    pub items: Vec<Pool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PoolCreate {
    pub name: String,
    /// A directory of the node. It is made if it is missing.
    pub path: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct StoredImage {
    pub r#type: InstanceType,
    pub id: String,
    /// Absent when another version has taken it, or when it came from an address.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    /// The start of its checksum, empty until it is there.
    pub version: String,
    /// Its checksum is the one that its publisher gives.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub verified: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub size: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub created_at: Option<String>,
    pub used_by: Vec<String>,
    /// One of: ready, downloading, failed.
    pub state: String,
    /// `available` when the node does not have the latest version, `old` when
    /// it also has a newer one. Without a check, only `old` can be there.
    /// One of: current, available, old.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub update: Option<String>,
    /// Why the last download failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// For a container image: those that do not run the latest version of
    /// this name. `updateImage` replaces them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub outdated: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ImageRenewal {
    /// The image of the containers, such as postgres:18.
    pub name: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct StoredImageList {
    pub items: Vec<StoredImage>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Warnings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BuildCache {
    /// The one whose VM it is in. Nothing for the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project: Option<String>,
    /// In bytes. What an image holds too does not count.
    pub size: i64,
    /// What clearing the builds of VirtualFleet alone would free.
    pub own: i64,
    /// The disk of the cache is mounted with "discard": deleting a lot at once may
    /// slow it for hours. Only known on the node.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub discard: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BuildCacheList {
    /// In bytes, the room that what the builds of VirtualFleet left may take on each
    /// engine: 0 for no limit. It is a setting.
    pub limit: i64,
    pub items: Vec<BuildCache>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Warnings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Registry {
    pub host: String,
    pub username: String,
    pub changed_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RegistryList {
    pub items: Vec<Registry>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RegistryChange {
    pub username: String,
    /// A password, or better, a token that can only read.
    pub password: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// A value that a script asks for.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScriptInput {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<String>,
    pub required: bool,
    /// Neither the state nor the log shows it.
    pub secret: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Script {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    pub text: String,
    pub inputs: Vec<ScriptInput>,
    pub changed_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Backup {
    pub id: String,
    /// It is the state of VirtualFleet, and has no instance.
    pub state: bool,
    pub instance: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub r#type: Option<InstanceType>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    /// The instance still exists.
    pub exists: bool,
    pub destination: String,
    /// The one that asked for it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub schedule: Option<String>,
    /// `safety`: made before a restore, to be able to go back. `update`: made before an update.
    /// One of: manual, schedule, safety, update.
    pub reason: String,
    /// One of: waiting, running, succeeded, failed.
    pub status: String,
    /// Why it failed. On one that succeeded, what the last check found.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// In the destination, in bytes.
    pub size: i64,
    /// While it runs, what was read so far.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub read: Option<i64>,
    /// What the copy is worth. `clean`: the instance was stopped, `frozen`: its files
    /// were settled first, `crash`: as after a power cut, which databases and file
    /// systems recover from, `live`: files changed during the copy.
    /// One of: clean, frozen, crash, live.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub consistency: Option<String>,
    /// What the backup does not have.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warnings: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub export: Option<BackupExport>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trial: Option<BackupTrial>,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<String>,
    /// When VirtualFleet deletes it. Absent when only its schedule decides.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub checked_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupFiles {
    /// `unread` means that the backup must be read to its end first, and `reading` that it goes on.
    /// One of: ready, unread, reading.
    pub state: String,
    /// What there is to read, in bytes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub size: Option<i64>,
    /// What was read so far.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub read: Option<i64>,
    /// The directory, as the container has it.
    pub path: String,
    /// What it has, the directories first. At most 2000.
    pub items: Vec<BackupFile>,
    /// How many there are.
    pub total: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupFile {
    pub path: String,
    /// A `hardlink` is the same file as its target. `other` is a socket, a pipe or a device.
    /// One of: file, directory, link, hardlink, other.
    pub kind: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub size: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub modified_at: Option<String>,
    /// Of a link.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What the instance exported just before the backup. Absent when nothing was asked for.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupExport {
    /// The one that VirtualFleet knows how to load again. Absent when a command of the user made the export.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub database: Option<DatabaseEngine>,
    /// In bytes, before the compression.
    pub size: i64,
    /// Why there is none. The rest of the backup is good.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What became of a copy restored from this backup, which had no network and nothing of
/// the node, and was deleted at once. Absent when it was not the last one to be tried.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupTrial {
    /// `skipped`: the copy could not be made, which says nothing of the backup.
    /// One of: running, succeeded, failed, skipped.
    pub status: String,
    /// Why the copy does not start, or was not made.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// What to know about it, such as what the copy did without.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub notes: Option<Vec<String>>,
    pub started_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupList {
    pub items: Vec<Backup>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupCreate {
    /// Not needed when there is only one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub destination: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mode: Option<BackupMode>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct StateBackupCreate {
    /// Not needed when there is only one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub destination: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Snapshot {
    pub name: String,
    pub instance: String,
    pub status: SnapshotStatus,
    /// Made before going back to another one, and deleted at `expires_at`.
    pub auto: bool,
    /// The guest had written everything on its disks.
    pub frozen: bool,
    /// The VM did not run. Without this nor `frozen`, its disks are as after a power cut.
    pub off: bool,
    /// The name of the one before it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent: Option<String>,
    /// The VM goes on from this one.
    pub current: bool,
    /// Those that must be deleted before this one can be.
    pub needed_by: Vec<String>,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SnapshotList {
    pub items: Vec<Snapshot>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SnapshotCreate {
    /// Lowercase letters, digits and dashes.
    pub name: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SnapshotRevert {
    /// Keep first what the VM holds. Without it nothing brings it back.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub safety: Option<bool>,
    /// Accept that what runs stops for a while.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupRestore {
    /// Of a new instance. Without it, the data go back to where they come from.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    /// Of the new instance.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    /// Save first what the instance holds. Without it nothing brings it back.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub safety: Option<bool>,
    /// Accept that what runs stops for a while.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart: Option<bool>,
    /// Only load the export of the backup, in a database that runs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub export: Option<bool>,
    /// Only put this file, or this directory, back in the container that was saved. Such as /data/notes.txt.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub file: Option<String>,
    /// With `export`, another instance that exists and runs the same kind of database. By default, the one that was saved.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub into: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupDestination {
    pub name: String,
    /// The directory, or the address of the bucket: `s3://host/bucket/directory`.
    pub path: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub s3: Option<S3Storage>,
    /// Why nothing can go there now.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// Where its disk is mounted. `/` is the disk of the system.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mount: Option<String>,
    /// An S3 storage does not tell it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub free: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capacity: Option<i64>,
    pub backups: i64,
    /// Of all its backups.
    pub size: i64,
    /// Those that save there.
    pub schedules: Vec<String>,
    /// What is good to know, when it was just added.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub notes: Option<Vec<String>>,
    pub created_at: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupDestinationList {
    pub items: Vec<BackupDestination>,
    /// Someone took a copy of the key. Until then, losing the node means losing the backups.
    pub key_saved: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Either `path` or `s3`.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupDestinationCreate {
    /// The whole path of a directory of the node, such as /mnt/backups.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub s3: Option<S3StorageChange>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// How to reach a bucket. Its keys are never given back.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct S3Storage {
    pub endpoint: String,
    pub region: String,
    pub bucket: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub prefix: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub upload_limit: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct S3StorageChange {
    /// The address of the storage, such as https://s3.example.org. Without http:// it uses TLS.
    pub endpoint: String,
    /// VirtualFleet asks the storage for it when it is absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub region: Option<String>,
    pub bucket: String,
    /// A directory in the bucket, which it may share with other programs or other nodes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub prefix: Option<String>,
    /// The ID of the key. Absent together with `secret_key`, a storage that is already known keeps its own.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub access_key: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret_key: Option<String>,
    /// In megabits per second. There is none when it is absent or zero.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub upload_limit: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupScan {
    /// The backups that came back in the list.
    pub found: i64,
    /// Those that are damaged, or that another key encrypted.
    pub unreadable: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupScheduleChange {
    /// Not needed when there is only one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub destination: Option<String>,
    /// A second destination, which receives the same backups. Each one keeps as many, and one that fails does not stop the other.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub copy_to: Option<String>,
    /// Save every instance, even those to come.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub all: Option<bool>,
    /// Instances to leave out of `all`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub except: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub groups: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instances: Option<Vec<String>>,
    /// Save the state of VirtualFleet too.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub state: Option<bool>,
    /// In the time of the node, such as 02:00.
    pub time: String,
    /// Every day when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub days: Option<Vec<Weekday>>,
    /// How many backups of each instance to keep.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub keep: Option<i64>,
    /// How long to keep them. One goes away when neither `keep` nor `keep_days` holds it, and all of them stay without both.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub keep_days: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mode: Option<BackupMode>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub paused: Option<bool>,
    /// Restore a backup of each instance in a copy about once a month, to see whether it starts. The copy has no network and nothing of the node, and is deleted at once.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trial: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupSchedule {
    pub name: String,
    pub destination: String,
    /// The second destination, if any.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub copy_to: Option<String>,
    pub all: bool,
    pub except: Vec<String>,
    pub groups: Vec<String>,
    pub instances: Vec<String>,
    pub state: bool,
    pub time: String,
    pub days: Vec<Weekday>,
    pub keep: i64,
    pub keep_days: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mode: Option<BackupMode>,
    pub paused: bool,
    /// Backups are restored in a copy from time to time.
    pub trial: bool,
    /// Why it could not run the last time.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_run_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub next_run_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupScheduleList {
    pub items: Vec<BackupSchedule>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct BackupKey {
    pub key: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScriptList {
    pub items: Vec<Script>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScriptChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// Without a first line that begins with `#!`, sh runs it.
    pub text: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// A script that a VM runs once, when it is new.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScriptRun {
    /// From 1, in the order in which they run.
    pub number: i64,
    pub script: String,
    /// `skipped`: one before it failed.
    /// One of: waiting, running, succeeded, failed, skipped.
    pub status: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub started_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ScriptRunList {
    pub items: Vec<ScriptRun>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Fixed times, in the time of the node.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RoutineSchedule {
    /// Such as 02:00. With `every`, the first time of the day.
    pub time: String,
    /// In minutes, at least 5, to run several times a day.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub every: Option<i64>,
    /// Every day when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub days: Option<Vec<Weekday>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RoutineChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// Without a first line that begins with `#!`, sh runs it.
    pub text: String,
    /// What the script asks for.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub values: Option<BTreeMap<String, String>>,
    /// The one that runs the script, a VM as root. Without it, the script has a container of its own.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    /// Of its own container, debian:stable-slim by default.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub role: Option<RoutineRole>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub schedule: Option<RoutineSchedule>,
    /// What starts it. After 12 times in an hour, the next ones are skipped: it may start itself.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub events: Option<Vec<RoutineEvent>>,
    /// Only the events of these instances, apps or entrypoints.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub about: Option<Vec<String>>,
    /// Only the alerts of these kinds.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub alerts: Option<Vec<AlertKind>>,
    /// In minutes, 60 by default. The script is then stopped.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timeout: Option<i64>,
    /// Neither the time nor an event starts it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub paused: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Routine {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// Only for an administrator.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub text: Option<String>,
    /// Only for an administrator, and without the secrets.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub values: Option<BTreeMap<String, String>>,
    pub inputs: Vec<ScriptInput>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    /// The instance that ran it no longer exists.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gone: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub role: Option<RoutineRole>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub schedule: Option<RoutineSchedule>,
    pub events: Vec<RoutineEvent>,
    pub about: Vec<String>,
    pub alerts: Vec<AlertKind>,
    pub timeout: i64,
    pub paused: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub next_run_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last: Option<Execution>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RoutineList {
    pub items: Vec<Routine>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Execution {
    /// From 1 for each routine.
    pub number: i64,
    /// One of: demand, schedule, event.
    pub cause: String,
    /// Who asked for it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub by: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub event: Option<RoutineEvent>,
    /// The instance, the app or the entrypoint of the event.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub about: Option<String>,
    /// `missed`: the server was off at that time. `skipped`: another one was running, or events started too many.
    /// One of: waiting, running, succeeded, failed, canceled, missed, skipped.
    pub status: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub started_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ExecutionList {
    pub items: Vec<Execution>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What opens domains at a DNS provider.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DnsAccess {
    pub name: String,
    pub r#type: DnsProvider,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub region: Option<DnsRegion>,
    /// Of its keys, when it is known.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    pub changed_at: String,
    /// Those that VirtualFleet manages with it.
    pub domains: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DnsAccessList {
    pub items: Vec<DnsAccess>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// OVH needs the three keys of an application, IONOS `key_prefix` and
/// `key_secret`, Route 53 `access_key_id` and `secret_access_key`, Google Cloud
/// `service_account`, which is the JSON file of a key, and Azure `tenant_id`,
/// `client_id` and `client_secret`. The others need `token`, which is the secret
/// key at Scaleway.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DnsAccessChange {
    pub r#type: DnsProvider,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub region: Option<DnsRegion>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub application_key: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub application_secret: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub consumer_key: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub token: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub key_prefix: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub key_secret: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub access_key_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret_access_key: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub service_account: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tenant_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub client_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub client_secret: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OpenedDomainList {
    pub items: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Domain {
    pub name: String,
    pub access: String,
    pub leads_to: LeadsTo,
    /// What it stands for now, as far as it is known.
    pub addresses: Vec<String>,
    /// Why an address of the node is not known.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    pub subdomains: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DomainList {
    pub items: Vec<Domain>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What is absent does not change.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DomainChange {
    /// Needed for a new one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub access: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub leads_to: Option<LeadsTo>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DnsRecord {
    pub r#type: String,
    pub value: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Subdomain {
    pub host: String,
    pub domain: String,
    pub leads_to: LeadsTo,
    /// It leads where its domain does.
    pub inherits: bool,
    /// By someone, and not only by an entrypoint.
    pub asked: bool,
    /// Those that need it.
    pub entrypoints: Vec<String>,
    /// The apps that show their pull requests under it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub previews: Option<Vec<String>>,
    /// Nobody needs it any more.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub removing: Option<bool>,
    /// `changed`: someone changed its records at the provider, and VirtualFleet leaves
    /// them so. `foreign`: VirtualFleet did not make its records, and does not touch them.
    /// One of: pending, online, failed, changed, foreign.
    pub state: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// What the provider has, as far as it is known.
    pub records: Vec<DnsRecord>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SubdomainList {
    pub items: Vec<Subdomain>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SubdomainChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub leads_to: Option<LeadsTo>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// An access to the repositories of a forge.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Forge {
    pub name: String,
    pub r#type: ForgeKind,
    pub url: String,
    /// Its owner, when the access may read it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub account: Option<String>,
    /// A GitHub App, and not a token.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub app: Option<bool>,
    /// Where to choose the repositories of a GitHub App.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub install_url: Option<String>,
    /// When it is known.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<String>,
    pub changed_at: String,
    /// The apps that use it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub apps: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ForgeList {
    pub items: Vec<Forge>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct MailServer {
    pub host: String,
    pub port: i64,
    /// `tls` protects the connection from the start, usually on port 465, and `starttls` right after, usually on port 587.
    /// One of: tls, starttls, none.
    pub security: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub username: Option<String>,
    /// It never comes out. Give it again when the server or the user name changes.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    pub from: String,
    pub to: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ChannelChange {
    pub r#type: ChannelType,
    /// Of the webhook of Discord, of Slack or of your own, or of the topic of ntfy. It is a secret: who knows it can write there.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    /// For a webhook, signs what it receives: the header `X-VirtualFleet-Signature` is `sha256=` with the HMAC-SHA256 of the body. For ntfy, the access token, if the topic asks for one. For Telegram, the token of the bot.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret: Option<String>,
    /// Of Telegram: the number of the discussion, or the @name of a public channel.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub chat: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mail: Option<MailServer>,
    /// All of them when empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub kinds: Option<Vec<AlertKind>>,
    /// Do not tell when an alert ends.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub only_new: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub paused: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub language: Option<Language>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Channel {
    pub name: String,
    pub r#type: ChannelType,
    /// The host that receives the messages, the discussion of Telegram, or who receives the e-mails.
    pub target: String,
    /// A secret or a token is kept.
    pub signed: bool,
    /// Of Telegram.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub chat: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mail: Option<MailServer>,
    /// All of them when empty.
    pub kinds: Vec<AlertKind>,
    pub only_new: bool,
    pub paused: bool,
    pub language: Language,
    /// Of the last message that went through.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sent_at: Option<String>,
    /// Why the last one did not go through. VirtualFleet tries again for a day.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failing_since: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ChannelList {
    pub items: Vec<Channel>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ForgeChange {
    pub r#type: ForgeKind,
    /// Of its home page. github.com or gitlab.com when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    pub token: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Repository {
    pub address: String,
    /// With its owner.
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// The main one.
    pub branch: String,
    pub private: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub changed_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RepositoryList {
    pub items: Vec<Repository>,
    /// There are others, that a search finds.
    pub more: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GithubAppCreate {
    /// Of the access in VirtualFleet.
    pub name: String,
    /// The one that will own the App. The account of the user when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub organization: Option<String>,
    /// The page of this interface where GitHub sends the browser back.
    pub page: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GithubAppManifest {
    /// Where to send the manifest, in the field `manifest` of a form.
    pub url: String,
    pub manifest: String,
    pub state: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GithubAppFinish {
    pub state: String,
    pub code: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Hook {
    /// To add to the address of this server. It is a secret.
    pub path: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// A new version that waits for someone to accept it.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Offer {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub branch: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tag: Option<String>,
    /// To give to `deploy`.
    pub commit: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Suggestion {
    pub kind: SuggestionKind,
    /// Of the argument or of the variable, or the path of the volume. Absent for a port.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    /// What the repository gives, or the name that the volume would have. Absent when it gives none, and for a secret.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub value: Option<String>,
    /// The port that the app has.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub before: Option<String>,
    /// Its value must not be shown, and has to be given.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret: Option<bool>,
    /// The one that asks for it.
    pub file: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SuggestionAnswer {
    pub kind: SuggestionKind,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    /// Instead of the one of the suggestion.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub value: Option<String>,
    /// A secret of the group of the project, instead of a value.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SuggestionAnswers {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accept: Option<Vec<SuggestionAnswer>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ignore: Option<Vec<SuggestionAnswer>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Group {
    pub name: String,
    /// It is the one of a project.
    pub project: bool,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// The network of the new containers that name none. Empty for the one of everybody.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub container_network: Option<String>,
    /// The same for the VMs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm_network: Option<String>,
    /// The storage pool of the disks of the new VMs that name none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// What the instances may ask for together, whether they run or not. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_vcpu: Option<f64>,
    /// In bytes. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_memory: Option<i64>,
    /// For the disks of the VMs, in bytes. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_disk: Option<i64>,
    /// Replicas included. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_instances: Option<i64>,
    /// It is for the previews of a project: it stays isolated, and goes away with them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub previews: Option<bool>,
    /// The instances are on a network that no other group reaches.
    pub isolated: bool,
    /// Whether the network of an isolated group leads to the Internet.
    pub internet: bool,
    pub usage: GroupUsage,
    /// How many of its instances run.
    pub running: i64,
    /// The containers without a limit of vCPU or of memory, which the usage does not show.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub unlimited: Option<Vec<String>>,
    /// Those that only this group has. They are made with its first instance.
    pub networks: Vec<GroupNetwork>,
    /// The instances that are not on the network of the group, though it is isolated.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub outside: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GroupNetwork {
    pub name: String,
    pub r#type: InstanceType,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What the instances of a group ask for, whether they run or not. One that is
/// inside another only counts as one: it lives on what the other has.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GroupUsage {
    pub vcpu: f64,
    pub memory: i64,
    pub disk: i64,
    pub instances: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// A value that the containers and the apps of a group use by its name.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SharedSecret {
    pub group: String,
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    pub created_at: String,
    /// The last change of its value.
    pub changed_at: String,
    pub uses: Vec<SharedSecretUse>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// A container, or an app, some of whose variables or files are the secret.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SharedSecretUse {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub app: Option<String>,
    pub variables: Vec<String>,
    /// Their paths in the container.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub files: Option<Vec<String>>,
    /// It still has an earlier value: relaunch it.
    pub stale: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SharedSecretList {
    pub items: Vec<SharedSecret>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SharedSecretCreate {
    /// Letters, digits, dots, dashes and underscores. It never changes.
    pub name: String,
    pub value: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SharedSecretChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub value: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SharedSecretValue {
    pub value: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Everything that is stale, when both are absent.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SecretRelaunch {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instances: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub apps: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SecretRelaunched {
    pub operations: Vec<Operation>,
    pub releases: Vec<SecretRelease>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SecretRelease {
    pub app: String,
    pub release: Release,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GroupList {
    pub items: Vec<Group>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GroupCreate {
    /// Lowercase letters, digits and dashes. It never changes.
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// The network of the new containers that name none. Empty for the one of everybody.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub container_network: Option<String>,
    /// The same for the VMs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm_network: Option<String>,
    /// The storage pool of the disks of the new VMs that name none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// What the instances may ask for together, whether they run or not. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_vcpu: Option<f64>,
    /// In bytes. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_memory: Option<i64>,
    /// For the disks of the VMs, in bytes. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_disk: Option<i64>,
    /// Replicas included. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_instances: Option<i64>,
    /// The instances are on a network that no other group reaches.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub isolated: Option<bool>,
    /// Whether the network of an isolated group leads to the Internet.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub internet: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GroupChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// The network of the new containers that name none. Empty for the one of everybody.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub container_network: Option<String>,
    /// The same for the VMs.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm_network: Option<String>,
    /// The storage pool of the disks of the new VMs that name none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pool: Option<String>,
    /// What the instances may ask for together, whether they run or not. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_vcpu: Option<f64>,
    /// In bytes. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_memory: Option<i64>,
    /// For the disks of the VMs, in bytes. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_disk: Option<i64>,
    /// Replicas included. 0 for no limit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_instances: Option<i64>,
    /// The instances are on a network that no other group reaches.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub isolated: Option<bool>,
    /// Whether the network of an isolated group leads to the Internet.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub internet: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GroupCopy {
    /// The name of the new group.
    pub name: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GroupChanged {
    pub group: Group,
    pub operations: Vec<Operation>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Project {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// Whether its instances have a network of their own, which no other project
    /// reaches. It is a rule of the group of the project, and changes with it.
    pub isolated: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rights: Option<Rights>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm: Option<ProjectVm>,
    pub created_at: String,
    pub apps: Vec<App>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ProjectList {
    pub items: Vec<Project>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ProjectCreate {
    /// Lowercase letters, digits and dashes.
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    /// Gives its instances a network of their own. A group that already has the
    /// name of the project keeps its rules, whatever is asked here.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub isolated: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm: Option<ProjectVmCreate>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The VM where the project builds and runs everything. Absent when its apps run
/// on the node itself, or when the VM is gone.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ProjectVm {
    pub name: String,
    pub state: InstanceState,
    /// Whether an app with a script can have its VMs in it, which takes nested virtualization.
    pub runs_vms: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Gives the project a VM of its own, whatever it is: `{}` has the usual size.
/// Everything that the project deploys is built and runs in it. This cannot
/// change afterwards, but the settings of the VM can.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ProjectVmCreate {
    /// 2 when it is absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<i64>,
    /// In bytes, 4 GiB when it is absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    /// In bytes, 40 GiB when it is absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_keys: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ProjectChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rights: Option<Rights>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// A service of a file of Compose.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppService {
    pub name: String,
    /// The name of its container. Absent when there is none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub state: Option<InstanceState>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health: Option<AppHealth>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What the VM of each version has, whatever its script asks for. What is absent
/// is up to the script, up to what was accepted the first time.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppMachine {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    /// The size of the disk that goes from one version to the next, in /data.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub data: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub network: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_keys: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes, from the next version. 0 or an empty value leaves it to the script again.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppMachineChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub data: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub network: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ssh_keys: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What VirtualFleet deploys from one repository, or an app of the catalog.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct App {
    pub name: String,
    pub project: String,
    /// Empty for an app of the catalog.
    pub repository: String,
    pub branch: String,
    /// The app of the catalog that it is. `args` are then its settings.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub template: Option<String>,
    /// The major version that it stays on, with a template.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub line: Option<String>,
    /// The versions that `updateApp` can go to.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub updates: Option<Vec<CatalogLine>>,
    /// The apps of the catalog that it uses. It receives their addresses and their passwords.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub links: Option<Vec<AppLink>>,
    /// The apps that are linked to it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub used_by: Option<Vec<String>>,
    /// The access that opens the repository. Absent when it is public.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub forge: Option<String>,
    pub trigger: Trigger,
    /// Of the tags to follow, such as `v*`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pattern: Option<String>,
    /// A new version waits for someone, in `offer`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub approve: Option<bool>,
    /// Nothing is deployed by itself, since an earlier version was put back.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub paused: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub offer: Option<Offer>,
    /// What the Dockerfile of the last version asks for, and that the app does not
    /// have. Nothing changes until someone answers.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub suggestions: Option<Vec<Suggestion>>,
    /// The last time that VirtualFleet read the repository, since it started.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub looked_at: Option<String>,
    /// Why the repository cannot be read.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub repository_error: Option<String>,
    /// The file of Compose, from the root of the repository. Absent with a Dockerfile.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub compose: Option<String>,
    /// The service of the file to publish. The one that needs the others when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub service: Option<String>,
    /// Those of the file, in the order in which they start.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub services: Option<Vec<AppService>>,
    /// The script that sets up a VM for each version. Absent with a Dockerfile or a file of Compose.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub script: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm: Option<AppMachine>,
    /// From the root of the repository. Dockerfile, in the context, when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dockerfile: Option<String>,
    /// The directory that the build sees. All of the repository when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub context: Option<String>,
    /// The stage of the Dockerfile to stop at.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub args: Option<BTreeMap<String, String>>,
    /// The secrets of the build. Their values never come out.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret_names: Option<Vec<String>>,
    /// More of them, with the name of the secret of its group that each one is.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub shared_secrets: Option<BTreeMap<String, String>>,
    /// The port that the program listens on. It must answer before a version goes online.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub port: Option<i64>,
    /// How many earlier versions keep their image, or their VM.
    pub keep: i64,
    /// Where the first version will be published. Absent once it is: see the entrypoints.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub domain: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub https: Option<bool>,
    /// It shows its pull requests: see `getPreviews`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub previews: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub preview: Option<PreviewOf>,
    pub created_at: String,
    /// The name of its container or of its VM. Absent when there is none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub state: Option<InstanceState>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub health: Option<AppHealth>,
    /// The version online.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub live: Option<Release>,
    /// The last version, unless it was skipped or canceled.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub latest: Option<Release>,
    /// The one that waits while another is on its way.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub next: Option<Release>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What this app is the preview of. VirtualFleet looks after it.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewOf {
    /// The name of the app that has previews.
    pub app: String,
    /// What names it among the previews of the app.
    pub key: String,
    pub kind: PreviewKind,
    /// Of the pull request, or 0.
    pub number: i64,
    /// Of the pull request, or the name of the branch or of the tag, or the start of the commit.
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub author: Option<String>,
    /// Of its page at the forge.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    /// Where the preview is, once a version is online.
    pub address: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Previews {
    pub enabled: bool,
    /// Their addresses are right under it: `app-12.preview.example.org`.
    pub domain: String,
    /// How many previews the app has at the same time, at most.
    pub max: i64,
    /// How long a preview stays without a commit.
    pub days: i64,
    pub triggers: PreviewTriggers,
    /// The names of those of the previews. Their values never come out.
    pub variables: Vec<String>,
    /// The variables that the app has and the previews do not. A preview fails until each has a value, even an empty one.
    pub missing: Vec<String>,
    /// The one of their instances, isolated. Absent in the VM of a project.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    /// Why the pull requests cannot be read. Nothing is deleted meanwhile.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// The last time that VirtualFleet read the pull requests, since it started.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub looked_at: Option<String>,
    /// The databases of the app that VirtualFleet can fill for the previews. The rest of what it is linked to is new and empty in each.
    pub databases: Vec<PreviewDatabase>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subdomain: Option<Subdomain>,
    /// The one of all the addresses. Absent until the first preview is online.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub certificate: Option<EntrypointCertificate>,
    /// The open pull requests, and what else has a preview or is about to, the last changed first.
    pub items: Vec<PullRequest>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// An open pull request, or the branch, the tag or the commit of a preview.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PullRequest {
    /// What names it among the previews of the app: the number of a pull request, or such as `b-develop`.
    pub key: String,
    pub kind: PreviewKind,
    /// Of the pull request, or 0.
    pub number: i64,
    /// Of the pull request, or the name of the branch or of the tag, or the start of the commit.
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub author: Option<String>,
    /// Of its page at the forge.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    /// Empty for a tag and for a commit.
    pub branch: String,
    pub commit: String,
    /// It comes from another repository.
    pub fork: bool,
    /// Someone asked for this preview, which no trigger would make.
    pub manual: bool,
    /// The preview has an older commit: this one waits for someone to deploy it.
    pub waiting: bool,
    pub updated_at: String,
    /// Its preview.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub app: Option<App>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub address: Option<String>,
    /// When the preview goes away, without another commit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub until: Option<String>,
    /// Why there is no preview. `soon`: it is about to come. `fork`: anyone could run
    /// something on this node. `limit`: there are enough of them. `idle`: no commit for
    /// a while. `left`: it was deleted, or too old, until the next commit. `draft` and
    /// `label`: the triggers do not want it. `manual`: only by hand.
    /// One of: soon, fork, limit, idle, left, draft, label, manual.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    /// Why the preview could not be made or changed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewsChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub enabled: Option<bool>,
    /// Under a domain that VirtualFleet manages, and only for the previews.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub domain: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub days: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub triggers: Option<PreviewTriggersChange>,
    /// For the program and for the build. A null value takes the variable away. The
    /// others stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub variables: Option<BTreeMap<String, Option<String>>>,
    /// Those that change. The others stay as they are.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub databases: Option<Vec<PreviewDatabaseChange>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What gets a preview by itself.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewTriggers {
    /// Each open pull request.
    pub pulls: bool,
    /// Even those that are drafts.
    pub drafts: bool,
    /// The one that a pull request must have, if any.
    pub label: String,
    /// Patterns such as `develop` or `feat/*`, where a star does not go over a `/`. A branch that has an open pull request only has the preview of it, and the branch that the app follows has none.
    pub branches: Vec<String>,
    /// A pattern such as `v*-rc*`. Only the newest version has a preview.
    pub tags: String,
    /// Each new commit is deployed. If not, it waits for someone.
    pub follow: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewTriggersChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pulls: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drafts: Option<bool>,
    /// Empty for any pull request.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    /// Replaces the whole list.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub branches: Option<Vec<String>>,
    /// Empty for none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tags: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub follow: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// One of the three.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewStart {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub branch: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tag: Option<String>,
    /// Its 40 characters.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub commit: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewDatabase {
    /// The app of the catalog that it is, or `compose/` and the name of a service.
    pub name: String,
    /// `postgresql` or `mariadb`, which also stands for MySQL.
    pub engine: String,
    pub mode: PreviewDatabaseMode,
    /// The app of the catalog that holds the staging data.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<String>,
    /// It begins again with each version, instead of staying from one commit to the next.
    pub renew: bool,
    /// Where the SQL script is in the repository.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub script: Option<String>,
    /// The SQL that a copy goes through before the preview can read it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub clean: Option<String>,
    /// The largest database that is copied, in bytes.
    pub limit: i64,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes. Another mode also gives `renew` the value that is usual for it.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewDatabaseChange {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mode: Option<PreviewDatabaseMode>,
    /// An app of the same project and of the same kind, that no other app uses.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub renew: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub script: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub clean: Option<String>,
    /// 5 GiB when it is 0.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub limit: Option<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PreviewsPassword {
    /// A new one is made when it is empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub password: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// Only what changes. An empty value goes back to the default one.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub repository: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub branch: Option<String>,
    /// A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
    /// variables. An app keeps its kind.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub compose: Option<String>,
    /// The service of the file to publish. `port` is its own.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub service: Option<String>,
    /// A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
    /// VM, where it runs once, as root. `args` and `secrets` are its variables. An app
    /// keeps its kind.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub script: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm: Option<AppMachineChange>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dockerfile: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub context: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    /// A null value takes the argument away. The others stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub args: Option<BTreeMap<String, Option<String>>>,
    /// For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
    /// value takes the secret away. The others stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secrets: Option<BTreeMap<String, Option<String>>>,
    /// More of `secrets`, whose values are those of secrets of the group of the
    /// project: it gives the name of the secret of each one. A variable has one
    /// origin: the last choice counts. A null value takes it away. The others stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub shared_secrets: Option<BTreeMap<String, Option<String>>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub port: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub keep: Option<i64>,
    /// The name of an access. Empty for a public repository.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub forge: Option<String>,
    /// `commit` for a new app, when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trigger: Option<Trigger>,
    /// Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
    /// count when it has a dash.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pattern: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub approve: Option<bool>,
    /// Stop to deploy by itself for a while, or go on.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub paused: Option<bool>,
    /// All the apps of the catalog that it uses, in its project. The app receives
    /// their variables, and reaches them by name.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub links: Option<Vec<AppLinkCreate>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppCreate {
    pub repository: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub branch: Option<String>,
    /// A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
    /// variables. An app keeps its kind.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub compose: Option<String>,
    /// The service of the file to publish. `port` is its own.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub service: Option<String>,
    /// A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
    /// VM, where it runs once, as root. `args` and `secrets` are its variables. An app
    /// keeps its kind.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub script: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vm: Option<AppMachineChange>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub dockerfile: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub context: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target: Option<String>,
    /// A null value takes the argument away. The others stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub args: Option<BTreeMap<String, Option<String>>>,
    /// For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
    /// value takes the secret away. The others stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secrets: Option<BTreeMap<String, Option<String>>>,
    /// More of `secrets`, whose values are those of secrets of the group of the
    /// project: it gives the name of the secret of each one. A variable has one
    /// origin: the last choice counts. A null value takes it away. The others stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub shared_secrets: Option<BTreeMap<String, Option<String>>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub port: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub keep: Option<i64>,
    /// The name of an access. Empty for a public repository.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub forge: Option<String>,
    /// `commit` for a new app, when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trigger: Option<Trigger>,
    /// Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
    /// count when it has a dash.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pattern: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub approve: Option<bool>,
    /// Stop to deploy by itself for a while, or go on.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub paused: Option<bool>,
    /// All the apps of the catalog that it uses, in its project. The app receives
    /// their variables, and reaches them by name.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub links: Option<Vec<AppLinkCreate>>,
    /// Also the name of its container.
    pub name: String,
    /// Where to publish the app once its first version is online. It takes a port, which a script may tell.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub domain: Option<String>,
    /// With an automatic certificate.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub https: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub settings: Option<InstanceSettings>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DatabaseUsers {
    pub app: String,
    pub project: String,
    /// One of: postgresql, mariadb.
    pub engine: String,
    /// Its name in the server.
    pub database: String,
    pub users: Vec<DatabaseUser>,
    pub roles: Vec<DatabaseUser>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DatabaseUser {
    /// With its host when MariaDB restricts it, as in `lea@localhost`.
    pub name: String,
    /// `main` is the user that the database was made with, and `system` one that the database needs. Neither can change.
    /// One of: main, system, user, role.
    pub kind: String,
    pub disabled: bool,
    pub profile: DatabaseProfile,
    /// Those that it has, and that give it more.
    pub roles: Vec<String>,
    /// What someone gave it by hand.
    pub rights: Vec<DatabaseRight>,
    /// How many others it has.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub more_rights: Option<i64>,
    /// The tables and the other objects that are its own in PostgreSQL. In MariaDB, the views and the routines that run with its rights.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub owns: Option<i64>,
    /// It owns something in another database of the same server.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub owns_elsewhere: Option<bool>,
    /// The secret of the project that has its password, when VirtualFleet gave it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret: Option<String>,
    /// The apps that are linked to the database with this user.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub apps: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DatabaseRight {
    /// One of: server, database, schema, table, routine, member.
    pub kind: String,
    /// As in SQL. For `member`, a role that VirtualFleet does not manage.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub on: Option<String>,
    pub privileges: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DatabaseUserCreate {
    /// Lowercase letters, digits and underscores.
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub profile: Option<DatabaseProfile>,
    /// One at most in MariaDB.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub roles: Option<Vec<String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DatabaseUserChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub profile: Option<DatabaseProfile>,
    /// All of them: one that is missing is taken away.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub roles: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disabled: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DatabaseRoleCreate {
    /// Lowercase letters, digits and underscores.
    pub name: String,
    pub profile: DatabaseProfile,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct DatabaseRoleChange {
    pub profile: DatabaseProfile,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppLinkCreate {
    pub app: String,
    /// Of the names of the variables, such as `STATS_`, when two apps give the same ones.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub prefix: Option<String>,
    /// The user of this database that the app connects with, whose password VirtualFleet gave. The main one when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub user: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppLink {
    pub app: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub prefix: Option<String>,
    /// Of the database. The main one when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub user: Option<String>,
    /// Their names.
    pub variables: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppUpdateStart {
    /// A major version of `updates`. Its own when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub line: Option<String>,
    /// Of the backup. The only one when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub destination: Option<String>,
    /// Do not save the data first.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub without_backup: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AppAccess {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    /// To log in for the first time.
    pub values: Vec<AccessValue>,
    /// The variables of the apps that are linked to it.
    pub gives: Vec<AccessValue>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AccessValue {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub label: Option<Text>,
    pub value: String,
    pub secret: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// The same text in each language.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Text {
    pub en: String,
    pub fr: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Catalog {
    pub items: Vec<CatalogApp>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct CatalogLine {
    /// The major version. For the community, a number that changes when the data may not open anymore.
    pub line: String,
    pub version: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct CatalogApp {
    pub name: String,
    pub title: String,
    pub summary: Text,
    /// One of: database, storage, tools, security, ai, analytics, automation, business, communication, development, media, monitoring, web.
    pub category: String,
    pub website: String,
    /// Empty when it is not known.
    pub license: String,
    /// It comes from a public collection, and nobody has tried it with VirtualFleet.
    /// It asks for no right.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub community: Option<bool>,
    /// For the community, the template that it was made from.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub source: Option<String>,
    /// The name of its file, under `/logos/` of the web interface.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub logo: Option<String>,
    /// For the community, all that it downloads.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub images: Option<Vec<String>>,
    /// For the community, what keeps its data.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volumes: Option<Vec<String>>,
    /// The major versions. The first one is the one to choose.
    pub lines: Vec<CatalogLine>,
    /// One of: none, optional, required.
    pub domain: String,
    /// It does not work without.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub https: Option<bool>,
    pub questions: Vec<CatalogQuestion>,
    /// The variables for the apps that are linked to it.
    pub gives: Vec<String>,
    /// What to know before and after.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub note: Option<Text>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct CatalogQuestion {
    pub name: String,
    pub label: Text,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hint: Option<Text>,
    /// Without one, the answer is required, unless it is optional.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<String>,
    /// The answer may be empty.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub optional: Option<bool>,
    /// The answer is `true` or `false`.
    pub option: bool,
    /// It cannot change after the installation.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub fixed: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Installation {
    /// Also its address for the apps that are linked to it.
    pub name: String,
    pub template: String,
    /// The first one when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub line: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub answers: Option<BTreeMap<String, String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub domain: Option<String>,
    /// With an automatic certificate.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub https: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Deployment {
    /// Its 40 characters. The last one of what the app follows when absent. Who is not an administrator may only give one of the last 1000 of its branch, or one of the tags that it follows.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub commit: Option<String>,
    /// Accept all that the script asks for its VM, now and later.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accept: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// One version of an app.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Release {
    pub number: i64,
    pub status: ReleaseStatus,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub branch: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tag: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub commit: Option<String>,
    /// The first line of the commit.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub author: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub committed_at: Option<String>,
    /// The earlier version that it puts back.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restores: Option<i64>,
    /// Absent once it is deleted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub missing: Option<Rights>,
    /// It failed because its script asks for a larger VM than what was accepted.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub asks_more: Option<bool>,
    pub actor: Actor,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub started_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ReleaseList {
    pub items: Vec<Release>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RepositoryCheck {
    pub repository: String,
    /// The name of an access. Absent for a public repository.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub forge: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RepositoryRefs {
    /// The main branch.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<String>,
    pub branches: Vec<String>,
    pub tags: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineRequest {
    pub repository: String,
    /// The name of an access. Absent for a public repository.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub forge: Option<String>,
    /// The main one when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub branch: Option<String>,
    /// Instead of the branch.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tag: Option<String>,
    /// The file of Compose to read. The most likely one when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub compose: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Outline {
    /// The most likely one first.
    pub compose_files: Vec<String>,
    pub dockerfiles: Vec<String>,
    /// What each Dockerfile asks for, in the same order.
    pub images: Vec<OutlineImage>,
    /// Those that set up a VM. The most likely one first.
    pub scripts: Vec<OutlineScript>,
    /// The file that was read, if any.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub compose: Option<String>,
    /// Why VirtualFleet cannot deploy this file as it is.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// In the order in which they start.
    pub services: Vec<OutlineService>,
    pub variables: Vec<OutlineVariable>,
    /// What an administrator has to grant to the project.
    pub needs: Vec<OutlineNeed>,
    /// What VirtualFleet does in its own way.
    pub notes: Vec<OutlineNote>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineImage {
    pub file: String,
    /// Why it cannot be read.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// The arguments of the build.
    pub args: Vec<OutlineArg>,
    /// The build stops at the last one, unless `target` names another.
    pub stages: Vec<OutlineStage>,
    /// The file that gives `variables`, such as .env.example.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub example: Option<String>,
    /// The ones that the program expects.
    pub variables: Vec<OutlineExample>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineArg {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<String>,
    /// It has a default, which may be empty.
    pub optional: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineStage {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    /// In TCP. The first one is the most likely.
    pub ports: Vec<i64>,
    /// The paths that it keeps data in.
    pub volumes: Vec<String>,
    /// The names of the variables that it sets.
    pub env: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineExample {
    pub name: String,
    /// Absent for a secret.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<String>,
    pub secret: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineScript {
    pub file: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vcpu: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub disk: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub data: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub port: Option<i64>,
    /// Why it cannot be used as it is.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineService {
    pub name: String,
    /// Absent when it is built from the repository.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    pub builds: bool,
    /// The ones that it listens on, as far as the file tells.
    pub ports: Vec<i64>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineVariable {
    pub name: String,
    /// The value that the repository gives.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<String>,
    /// Nothing gives it a value: the app must.
    pub required: bool,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineNeed {
    pub right: Right,
    pub service: String,
    /// Such as /dev/ttyUSB0.
    pub what: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct OutlineNote {
    /// One of: ignored, read_only, volume, one_network, unpublished, skipped, volume_named.
    pub code: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub service: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub what: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ImageFetch {
    pub r#type: InstanceType,
    pub name: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AdoptionCreate {
    pub instances: Vec<AdoptionChoice>,
    /// `default` when absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    /// Accept that they stop for a while.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart: Option<bool>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AdoptionChoice {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub r#type: Option<InstanceType>,
    /// Its new name. When absent, the one it has if it follows the rules, or one close to it.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub r#as: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AdoptionPlan {
    pub group: String,
    /// In the order of the work.
    pub items: Vec<AdoptionItem>,
    /// What keeps the adoption from starting.
    pub problems: Vec<AdoptionProblem>,
    /// The longest pause of an instance, estimated, in seconds.
    pub pause: i64,
    /// The Docker Compose projects that the instances leave.
    pub projects: Vec<ComposeProject>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AdoptionItem {
    pub name: String,
    /// The name that it takes.
    pub r#as: String,
    pub r#type: InstanceType,
    /// Docker Compose project.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project: Option<String>,
    /// A copy takes its place, with the same volumes.
    pub recreated: bool,
    pub running: bool,
    /// How long it should be unreachable, in seconds. 0 when it does not stop.
    pub pause: i64,
    /// The container whose network it uses, by its new name.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub holder: Option<String>,
    /// The containers that use its network, by their new names.
    pub sharers: Vec<String>,
    pub volumes: Vec<Mount>,
    /// The volumes that VirtualFleet made for it, before it lost its state: deleting it deletes them. The others always stay.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub owned: Option<Vec<String>>,
    pub ports: Vec<Port>,
    /// How many environment variables it has.
    pub variables: i64,
    pub networks: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    /// The name of its image now leads to another version. It keeps the one it has.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image_moved: Option<bool>,
    /// Some of the files written outside of the volumes, which the copy will not have.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub lost: Option<Vec<String>>,
    /// How many such files there are.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub lost_count: Option<i64>,
    /// A setting that VirtualFleet would refuse in a new instance. It stays.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub warning: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AdoptionProblem {
    /// `needs_holder`: it uses the network of `other`, which must be adopted
    /// too. `needs_sharer`: `other` uses its network. `used_by_virtualfleet`: so
    /// does `other`, which VirtualFleet manages. `group`: the group does not let it in.
    /// One of: needs_holder, needs_sharer, used_by_virtualfleet, name, name_taken, group, swarm, auto_remove, shares_more, paused, transient.
    pub code: String,
    pub instance: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub other: Option<String>,
    pub message: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ComposeProject {
    pub name: String,
    /// Its files, which would create the containers a second time.
    pub files: Vec<String>,
    /// Its containers that are not adopted.
    pub rest: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AdoptionList {
    pub items: Vec<Adoption>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Adoption {
    pub id: String,
    pub group: String,
    /// `paused`: a step failed, and someone must decide.
    /// One of: running, paused, done, undone.
    pub status: String,
    /// The instances go back to what they were.
    pub undoing: bool,
    pub can_undo: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub actor: Option<Actor>,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<String>,
    /// In the order of the work.
    pub items: Vec<AdoptionStep>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AdoptionStep {
    pub name: String,
    /// The name it had.
    pub former: String,
    pub r#type: InstanceType,
    pub recreated: bool,
    /// `adopted`: it works, and what it was is still there. `settled`: what
    /// it was is gone. `released`: it is back as it was.
    /// One of: waiting, adopting, adopted, settling, settled, releasing, released.
    pub status: String,
    /// Why the last attempt failed.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failure: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Event {
    pub time: String,
    /// One of: instance, operation, alert, settings, entrypoint, network, storage, adoption, project, group, domain, backup, routine, approval.
    pub kind: String,
    /// What happened: start, die, succeeded...
    pub action: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub r#type: Option<InstanceType>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub entrypoint: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub app: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub routine: Option<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Error {
    /// One of: invalid_request, unauthorized, forbidden, code_required, too_many_attempts, weak_password, last_admin, totp_required, local_only, approval_required, approval_closed, cross_origin, read_only, not_found, name_taken, ambiguous_name, operation_in_progress, engine_unavailable, port_in_use, domain_in_use, local_state, restart_needed, protected, in_use, range_in_use, outdated, old_connection, no_space, quota_exceeded, guest_agent, internal.
    pub code: String,
    pub message: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub details: Option<BTreeMap<String, String>>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct TranslateFirewallResult {
    pub config: FirewallConfig,
    /// The rules that it cannot have.
    pub lost: Vec<String>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct GetFirewallLogResult {
    pub items: Vec<FirewallEntry>,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct AcceptRiskBody {
    /// Why it is accepted.
    pub reason: String,
    /// The other fields. In a request, they are sent as they are.
    #[serde(flatten)]
    pub extra_fields: Map<String, Value>,
}

/// What [`crate::Client::list_approvals`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListApprovalsOptions {
    pub status: Option<ApprovalStatus>,
}

/// What [`crate::Client::get_approval`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetApprovalOptions {
    /// Seconds to wait for an answer, if there is none yet.
    pub wait: Option<i64>,
}

/// What [`crate::Client::list_audit`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListAuditOptions {
    /// Only the entries that hold this text.
    pub q: Option<String>,
    /// With `q`, also the entries with one of these actions. Alone, only them.
    pub action: Vec<String>,
    /// Only what this actor did, by its name.
    pub actor: Option<String>,
    pub actor_kind: Option<ActorKind>,
    pub result: Option<AuditResult>,
    /// Only the entries older than this one: the `next` of the previous page.
    pub before: Option<i64>,
    pub limit: Option<i64>,
}

/// What [`crate::Client::get_node_history`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetNodeHistoryOptions {
    /// How far back to go. The further, the fewer the details: a point every
    /// 15 seconds, 5 minutes, 2 hours or day.
    pub period: Option<HistoryPeriod>,
    /// End of the period, now by default.
    pub until: Option<String>,
}

/// What [`crate::Client::get_storage_history`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetStorageHistoryOptions {
    /// As the load names it, such as `/`.
    pub name: String,
    /// How far back to go. The further, the fewer the details: a point every
    /// 15 seconds, 5 minutes, 2 hours or day.
    pub period: Option<HistoryPeriod>,
    /// End of the period, now by default.
    pub until: Option<String>,
}

/// What [`crate::Client::list_instances`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListInstancesOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
    pub group: Option<String>,
    pub ownership: Option<Ownership>,
}

/// What [`crate::Client::get_instance`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetInstanceOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
}

/// What [`crate::Client::delete_instance`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteInstanceOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
    /// Keep the disks of a VM, or the volumes created for a container.
    pub keep_volumes: Option<bool>,
    /// Only delete it from the state of VirtualFleet. For an instance inside another
    /// one, whose engine does not answer and may never do again.
    pub forget: Option<bool>,
}

/// What [`crate::Client::change_instance`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ChangeInstanceOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
    /// Restart it if that is what it takes. Otherwise, a VM keeps its current
    /// settings until it starts again, and the change of a running container
    /// that must be recreated is refused.
    pub restart: Option<bool>,
    /// Seconds to wait for a clean stop before forcing it. To stop with 0 an
    /// instance that is already stopping forces it at once.
    pub timeout: Option<i64>,
}

/// What [`crate::Client::clone_instance`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct CloneInstanceOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
}

/// What [`crate::Client::resolve_drift`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ResolveDriftOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
}

/// What [`crate::Client::start_instance`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct StartInstanceOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
}

/// What [`crate::Client::stop_instance`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct StopInstanceOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
    /// Seconds to wait for a clean stop before forcing it. To stop with 0 an
    /// instance that is already stopping forces it at once.
    pub timeout: Option<i64>,
}

/// What [`crate::Client::restart_instance`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct RestartInstanceOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
    /// Seconds to wait for a clean stop before forcing it. To stop with 0 an
    /// instance that is already stopping forces it at once.
    pub timeout: Option<i64>,
}

/// What [`crate::Client::get_instance_history`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetInstanceHistoryOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
    /// How far back to go. The further, the fewer the details: a point every
    /// 15 seconds, 5 minutes, 2 hours or day.
    pub period: Option<HistoryPeriod>,
    /// End of the period, now by default.
    pub until: Option<String>,
}

/// What [`crate::Client::get_logs`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetLogsOptions {
    /// Needed only when an external VM and an external container share a name.
    pub r#type: Option<InstanceType>,
    /// How many of the latest lines to start with.
    pub tail: Option<i64>,
}

/// What [`crate::Client::check_entrypoint`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct CheckEntrypointOptions {
    /// The entrypoint that would change. Absent for a new one.
    pub entrypoint: Option<String>,
}

/// What [`crate::Client::get_entrypoint_history`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetEntrypointHistoryOptions {
    /// How far back to go. The further, the fewer the details: a point every
    /// 15 seconds, 5 minutes, 2 hours or day.
    pub period: Option<HistoryPeriod>,
    /// End of the period, now by default.
    pub until: Option<String>,
}

/// What [`crate::Client::get_entrypoint_visits`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetEntrypointVisitsOptions {
    /// The last days, today included, in the time zone of the node.
    pub period: Option<VisitSpan>,
}

/// What [`crate::Client::get_entrypoint_visitor`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetEntrypointVisitorOptions {
    /// The last days, today included, in the time zone of the node.
    pub period: Option<VisitSpan>,
}

/// What [`crate::Client::list_operations`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListOperationsOptions {
    pub limit: Option<i64>,
}

/// What [`crate::Client::get_operation`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct GetOperationOptions {
    /// Wait up to this many seconds for the operation to end.
    pub wait: Option<i64>,
}

/// What [`crate::Client::delete_network`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteNetworkOptions {
    /// Needed only when Docker and libvirt both have a network with this name.
    pub r#type: Option<InstanceType>,
}

/// What [`crate::Client::translate_firewall`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct TranslateFirewallOptions {
    pub driver: String,
}

/// What [`crate::Client::delete_volume`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteVolumeOptions {
    /// The storage pool of a VM disk. Optional for a container volume.
    pub pool: Option<String>,
}

/// What [`crate::Client::delete_image`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteImageOptions {
    pub r#type: InstanceType,
    /// The one that the list gives.
    pub id: String,
}

/// What [`crate::Client::clear_build_cache`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ClearBuildCacheOptions {
    /// The one whose VM to clear, or nothing for the node.
    pub project: Option<String>,
    /// Also what was built without VirtualFleet, or before it kept track of the cache.
    pub all: Option<bool>,
}

/// What [`crate::Client::change_group`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ChangeGroupOptions {
    /// Accept that instances stop for a while. Without it, a change that takes this is refused.
    pub restart: Option<bool>,
    /// Seconds to wait for a clean stop before forcing it. To stop with 0 an
    /// instance that is already stopping forces it at once.
    pub timeout: Option<i64>,
}

/// What [`crate::Client::stop_group`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct StopGroupOptions {
    /// Seconds to wait for a clean stop before forcing it. To stop with 0 an
    /// instance that is already stopping forces it at once.
    pub timeout: Option<i64>,
}

/// What [`crate::Client::restart_group`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct RestartGroupOptions {
    /// Seconds to wait for a clean stop before forcing it. To stop with 0 an
    /// instance that is already stopping forces it at once.
    pub timeout: Option<i64>,
}

/// What [`crate::Client::list_secrets`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListSecretsOptions {
    /// Those of all the groups when absent.
    pub group: Option<String>,
}

/// What [`crate::Client::relaunch_secret`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct RelaunchSecretOptions {
    /// Accept that containers stop for a while. Without it, a relaunch that takes this is refused.
    pub restart: Option<bool>,
    /// Seconds to wait for a clean stop before forcing it. To stop with 0 an
    /// instance that is already stopping forces it at once.
    pub timeout: Option<i64>,
}

/// What [`crate::Client::list_snapshots`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListSnapshotsOptions {
    pub instance: Option<String>,
}

/// What [`crate::Client::list_backups`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListBackupsOptions {
    /// Only those of this instance.
    pub instance: Option<String>,
    pub destination: Option<String>,
    pub schedule: Option<String>,
}

/// What [`crate::Client::list_backup_files`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListBackupFilesOptions {
    /// As the container has it, such as /data/notes. By default, where its volumes are.
    pub path: Option<String>,
}

/// What [`crate::Client::download_backup_file`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DownloadBackupFileOptions {
    /// As the container has it, such as /data/notes. By default, where its volumes are.
    pub path: Option<String>,
}

/// What [`crate::Client::list_repositories`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListRepositoriesOptions {
    /// A part of the name.
    pub search: Option<String>,
}

/// What [`crate::Client::delete_domain`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteDomainOptions {
    /// Leave the subdomains that VirtualFleet made at the provider. Without it, a domain that has some is refused.
    pub forget: Option<bool>,
}

/// What [`crate::Client::delete_app`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteAppOptions {
    /// Keep the volumes created for its container.
    pub keep_volumes: Option<bool>,
}

/// What [`crate::Client::start_preview`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct StartPreviewOptions {
    /// Fill its databases again, as for a new preview.
    pub fresh: Option<bool>,
}

/// What [`crate::Client::delete_database_user`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteDatabaseUserOptions {
    /// Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some.
    pub give_to: Option<String>,
}

/// What [`crate::Client::delete_database_role`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct DeleteDatabaseRoleOptions {
    /// Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some.
    pub give_to: Option<String>,
}

/// What [`crate::Client::list_images`] also accepts.
#[derive(Clone, Debug, Default)]
pub struct ListImagesOptions {
    pub r#type: InstanceType,
    /// What was typed so far.
    pub q: Option<String>,
}
