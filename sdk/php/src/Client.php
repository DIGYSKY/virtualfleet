<?php

// Written by "make generate" from api/openapi.yaml. Do not edit.
declare(strict_types=1);

namespace VirtualFleet;

/**
 * One method for each operation of the API of VirtualFleet.
 *
 * What the API takes and gives are arrays. Their types only help an editor and PHPStan.
 *
 * @phpstan-type Role 'viewer'|'operator'|'admin'
 * @phpstan-type ActorKind 'account'|'token'|'agent'|'admin_token'|'local'|'routine'|'virtualfleet'|'anonymous'
 * @phpstan-type ApprovalStatus 'waiting'|'running'|'done'|'failed'|'refused'|'expired'|'outdated'
 * @phpstan-type AuditResult 'done'|'running'|'refused'|'failed'
 * @phpstan-type InstanceType 'vm'|'ctr'
 * @phpstan-type Ownership 'managed'|'external'|'orphan'
 * @phpstan-type InstanceState 'creating'|'running'|'paused'|'restarting'|'stopping'|'stopped'|'failed'|'absent'|'unknown'
 * @phpstan-type Engine 'docker'|'libvirt'
 * @phpstan-type Warnings list<string>
 * @phpstan-type ConsoleMode 'screen'|'serial'|'shell'
 * @phpstan-type FirewallVerdict 'open'|'closed'|'partly'
 * @phpstan-type SecurityZone 'node'|'local'|'internet'
 * @phpstan-type AlertKind 'stopped'|'health'|'drift'|'storage'|'memory'|'operation'|'certificate'|'entrypoint'|'deployment'|'repository'|'version'|'script'|'routine'|'subdomain'|'firewall'|'backup'|'channel'|'suggestion'|'connections'|'image'|'approval'|'security'
 * @phpstan-type CpuLoad float|int
 * @phpstan-type HistoryPeriod '1h'|'24h'|'30d'|'1y'|'all'
 * @phpstan-type Measure 'conn'|'cpu'|'mem'|'out'|'in'|'lat'
 * @phpstan-type EntrypointProtocol 'https'|'http'|'tcp'|'udp'
 * @phpstan-type BalancingAlgorithm 'least-conn'|'round-robin'|'weighted'|'sticky'
 * @phpstan-type Overflow 'queue'|'reject'
 * @phpstan-type VisitSpan '7d'|'30d'|'90d'|'12mo'|'all'
 * @phpstan-type OperationAction 'create'|'start'|'stop'|'restart'|'delete'|'change'|'clone'|'restore'|'adopt'|'settle'|'release'|'backup'|'recover'|'snapshot'|'revert'|'drop-snapshot'
 * @phpstan-type NetworkKind 'nat'|'isolated'|'bridge'
 * @phpstan-type FirewallAction 'allow'|'deny'|'reject'|'limit'
 * @phpstan-type FirewallDirection 'in'|'out'|'forward'
 * @phpstan-type FirewallFamily 'ipv4'|'ipv6'
 * @phpstan-type VolumeKind 'volume'|'disk'|'iso'|'image'
 * @phpstan-type BackupMode 'pause'|'stop'|'live'
 * @phpstan-type DatabaseEngine 'postgresql'|'mariadb'
 * @phpstan-type SnapshotStatus 'ready'|'busy'|'lost'|'unknown'
 * @phpstan-type Weekday 'monday'|'tuesday'|'wednesday'|'thursday'|'friday'|'saturday'|'sunday'
 * @phpstan-type RoutineRole 'viewer'|'operator'
 * @phpstan-type RoutineEvent 'alert_opened'|'alert_ended'|'deployment_succeeded'|'deployment_failed'|'backup_succeeded'|'backup_failed'
 * @phpstan-type DnsProvider 'ovh'|'cloudflare'|'godaddy'|'hostinger'|'ionos'|'hetzner'|'gandi'|'infomaniak'|'scaleway'|'route53'|'google'|'azure'|'digitalocean'
 * @phpstan-type DnsRegion 'eu'|'ca'
 * @phpstan-type LeadsTo list<string>
 * @phpstan-type ForgeKind 'github'|'gitea'|'gitlab'
 * @phpstan-type ChannelType 'webhook'|'discord'|'email'|'ntfy'|'telegram'|'slack'
 * @phpstan-type Language 'en'|'fr'
 * @phpstan-type Trigger 'commit'|'tag'|'release'|'manual'
 * @phpstan-type SuggestionKind 'port'|'argument'|'variable'|'volume'
 * @phpstan-type Right 'privileged'|'host_paths'|'docker_socket'|'host_network'|'devices'|'capabilities'|'node_ports'
 * @phpstan-type Rights list<Right>
 * @phpstan-type AppHealth 'starting'|'healthy'|'unhealthy'
 * @phpstan-type PreviewKind 'pull'|'branch'|'tag'|'commit'
 * @phpstan-type PreviewDatabaseMode 'empty'|'production'|'staging'|'staging-copy'|'script'
 * @phpstan-type DatabaseProfile 'none'|'read'|'write'|'owner'
 * @phpstan-type ReleaseStatus 'waiting'|'building'|'deploying'|'live'|'previous'|'failed'|'skipped'|'canceled'
 * @phpstan-type Actor array{
 *   'kind': ActorKind,
 *   'name'?: string,
 * }
 * @phpstan-type Access array{
 *   'node': string,
 *   'setup': bool,
 *   'outside'?: bool,
 * }
 * @phpstan-type Setup array{
 *   'code': string,
 *   'name': string,
 *   'password': string,
 * }
 * @phpstan-type SetupCode array{
 *   'code': string,
 * }
 * @phpstan-type SessionOpen array{
 *   'account'?: string,
 *   'password'?: string,
 *   'code'?: string,
 *   'token'?: string,
 * }
 * @phpstan-type Session array{
 *   'actor': Actor,
 *   'role': Role,
 *   'expires_at'?: string,
 *   'totp'?: bool,
 *   'recovery_codes'?: int,
 *   'agent'?: AgentLimits,
 * }
 * @phpstan-type AgentLimits array{
 *   'ask_to_deploy': bool,
 *   'ask_to_operate': bool,
 * }
 * @phpstan-type PasswordChange array{
 *   'current': string,
 *   'new': string,
 * }
 * @phpstan-type PasswordProof array{
 *   'password': string,
 * }
 * @phpstan-type TotpKey array{
 *   'key': string,
 *   'uri': string,
 * }
 * @phpstan-type TotpCode array{
 *   'code': string,
 * }
 * @phpstan-type RecoveryCodes array{
 *   'codes': list<string>,
 * }
 * @phpstan-type Account array{
 *   'name': string,
 *   'role': Role,
 *   'state': 'active'|'invited'|'expired',
 *   'totp': bool,
 *   'created_at': string,
 *   'last_login_at'?: string,
 *   'invited_until'?: string,
 * }
 * @phpstan-type AccountList array{
 *   'items': list<Account>,
 * }
 * @phpstan-type AccountCreate array{
 *   'name': string,
 *   'role': Role,
 * }
 * @phpstan-type AccountChange array{
 *   'role': Role,
 * }
 * @phpstan-type Invitation array{
 *   'account': Account,
 *   'token': string,
 *   'path': string,
 *   'expires_at': string,
 * }
 * @phpstan-type InvitationToken array{
 *   'token': string,
 * }
 * @phpstan-type Invited array{
 *   'name': string,
 *   'role': Role,
 *   'expires_at': string,
 * }
 * @phpstan-type InvitationAccept array{
 *   'token': string,
 *   'password': string,
 * }
 * @phpstan-type Token array{
 *   'name': string,
 *   'role': Role,
 *   'agent'?: bool,
 *   'ask_to_deploy'?: bool,
 *   'ask_to_operate'?: bool,
 *   'owner'?: string,
 *   'created_at': string,
 *   'expires_at'?: string,
 *   'last_used_at'?: string,
 * }
 * @phpstan-type TokenList array{
 *   'items': list<Token>,
 * }
 * @phpstan-type TokenCreate array{
 *   'name': string,
 *   'role': Role,
 *   'days'?: int,
 *   'agent'?: bool,
 *   'ask_to_deploy'?: bool,
 *   'ask_to_operate'?: bool,
 * }
 * @phpstan-type TokenCreated array{
 *   'token': Token,
 *   'secret': string,
 * }
 * @phpstan-type Approval array{
 *   'id': string,
 *   'agent': string,
 *   'action': string,
 *   'target'?: string,
 *   'method': string,
 *   'path': string,
 *   'body'?: array<string, mixed>|object,
 *   'plan': Plan,
 *   'status': ApprovalStatus,
 *   'created_at': string,
 *   'expires_at': string,
 *   'decided_at'?: string,
 *   'decided_by'?: Actor,
 *   'reason'?: string,
 *   'operation'?: string,
 *   'error'?: string,
 * }
 * @phpstan-type ApprovalList array{
 *   'items': list<Approval>,
 * }
 * @phpstan-type ApprovalRefusal array{
 *   'reason'?: string,
 * }
 * @phpstan-type AuditEntry array{
 *   'id': int,
 *   'time': string,
 *   'actor': Actor,
 *   'role'?: Role,
 *   'action': string,
 *   'target'?: string,
 *   'result': AuditResult,
 *   'code'?: string,
 *   'message'?: string,
 *   'operation'?: string,
 *   'via': 'web'|'cli'|'api'|'socket',
 *   'address'?: string,
 *   'details'?: array<string, string>|object,
 * }
 * @phpstan-type AuditList array{
 *   'items': list<AuditEntry>,
 *   'next'?: int,
 *   'total': int,
 *   'refused': int,
 *   'actors': list<Actor>,
 * }
 * @phpstan-type Node array{
 *   'name': string,
 *   'address'?: string,
 *   'version': string,
 *   'engines': list<EngineStatus>,
 * }
 * @phpstan-type EngineStatus array{
 *   'engine': Engine,
 *   'available': bool,
 *   'installed': bool,
 *   'version'?: string,
 *   'error'?: string,
 * }
 * @phpstan-type Instance array{
 *   'name': string,
 *   'type': InstanceType,
 *   'ownership': Ownership,
 *   'state': InstanceState,
 *   'group': string,
 *   'id'?: string,
 *   'engine_id'?: string,
 *   'project'?: string,
 *   'image'?: string,
 *   'vcpu'?: float|int,
 *   'memory'?: int,
 *   'addresses'?: list<string>,
 *   'ports'?: list<Port>,
 *   'drift'?: string,
 *   'health'?: 'starting'|'healthy'|'unhealthy',
 *   'created_at'?: string,
 *   'origin'?: string,
 *   'holder'?: string,
 *   'parent'?: string,
 *   'inside'?: list<InstanceType>,
 *   'description'?: string,
 *   'tags'?: list<string>,
 *   'protected'?: bool,
 *   'pending'?: bool,
 *   'exportable'?: DatabaseEngine,
 * }
 * @phpstan-type InstanceList array{
 *   'items': list<Instance>,
 *   'warnings'?: Warnings,
 * }
 * @phpstan-type InstanceDetail array{
 *   'name': string,
 *   'type': InstanceType,
 *   'ownership': Ownership,
 *   'state': InstanceState,
 *   'group': string,
 *   'id'?: string,
 *   'engine_id'?: string,
 *   'project'?: string,
 *   'image'?: string,
 *   'vcpu'?: float|int,
 *   'memory'?: int,
 *   'addresses'?: list<string>,
 *   'ports'?: list<Port>,
 *   'drift'?: string,
 *   'health'?: 'starting'|'healthy'|'unhealthy',
 *   'created_at'?: string,
 *   'origin'?: string,
 *   'holder'?: string,
 *   'parent'?: string,
 *   'inside'?: list<InstanceType>,
 *   'description'?: string,
 *   'tags'?: list<string>,
 *   'protected'?: bool,
 *   'pending'?: bool,
 *   'exportable'?: DatabaseEngine,
 *   'wanted_state'?: InstanceState,
 *   'settings'?: InstanceSettings,
 *   'started_at'?: string,
 *   'restart'?: string,
 *   'restarts'?: int,
 *   'last_exit'?: Exit,
 *   'networks'?: list<Attachment>,
 *   'volumes'?: list<Mount>,
 *   'usage'?: Usage,
 *   'user'?: string,
 *   'engines'?: list<InnerEngine>,
 *   'password_login'?: bool,
 *   'guest_agent'?: 'ready'|'silent'|'none',
 *   'consoles'?: list<ConsoleMode>,
 *   'scripts'?: list<ScriptRun>,
 *   'operations'?: list<Operation>,
 *   'events'?: list<Event>,
 * }
 * @phpstan-type InnerEngine array{
 *   'type': InstanceType,
 *   'engine': Engine,
 *   'state': 'ready'|'off'|'failed',
 *   'error'?: string,
 * }
 * @phpstan-type Image array{
 *   'name': string,
 *   'title'?: string,
 *   'description'?: string,
 *   'official'?: bool,
 *   'user'?: string,
 * }
 * @phpstan-type ImageList array{
 *   'items': list<Image>,
 * }
 * @phpstan-type Exit array{
 *   'code': int,
 *   'out_of_memory'?: bool,
 *   'at': string,
 * }
 * @phpstan-type LogLine array{
 *   'time'?: string,
 *   'source': 'stdout'|'stderr',
 *   'text': string,
 * }
 * @phpstan-type LogList array{
 *   'items': list<LogLine>,
 * }
 * @phpstan-type Attachment array{
 *   'name': string,
 *   'address'?: string,
 *   'mac'?: string,
 *   'reserved'?: string,
 *   'fixed'?: string,
 * }
 * @phpstan-type Usage array{
 *   'cpu_seconds'?: float|int,
 *   'memory'?: int,
 *   'disk'?: int,
 * }
 * @phpstan-type Security array{
 *   'checked_at': string,
 *   'nameless': bool,
 *   'problem'?: string,
 *   'public_addresses': list<string>,
 *   'firewall': NodeFirewall,
 *   'vm_firewall_problem'?: string,
 *   'ports': list<ExposedPort>,
 *   'networks': list<ExposedNetwork>,
 *   'vms': list<GuardedVM>,
 *   'points': list<SecurityPoint>,
 *   'warnings'?: list<string>,
 * }
 * @phpstan-type NodeFirewall array{
 *   'manager'?: string,
 *   'ipv4'?: FirewallVerdict,
 *   'ipv6'?: FirewallVerdict,
 *   'problem'?: string,
 * }
 * @phpstan-type ExposedPort array{
 *   'protocol': 'tcp'|'udp',
 *   'port': int,
 *   'addresses': list<string>,
 *   'link'?: string,
 *   'program'?: string,
 *   'unit'?: string,
 *   'instance'?: string,
 *   'database'?: string,
 *   'entrypoints'?: list<string>,
 *   'interface'?: bool,
 *   'zone': SecurityZone,
 *   'partly'?: bool,
 *   'filtered'?: bool,
 * }
 * @phpstan-type ExposedNetwork array{
 *   'name': string,
 *   'engine': Engine,
 *   'kind'?: NetworkKind,
 *   'direct': bool,
 * }
 * @phpstan-type GuardedVM array{
 *   'name': string,
 *   'managed': bool,
 *   'guarded': bool,
 *   'open'?: list<string>,
 *   'direct': list<string>,
 * }
 * @phpstan-type SecurityPoint array{
 *   'id': string,
 *   'kind': 'database_exposed'|'docker_exposed'|'vm_unguarded'|'container_control'|'entrypoint_plain'|'admin_without_totp'|'token_endless'|'update_available'|'images_behind'|'node_unfiltered',
 *   'severity': 'high'|'medium'|'low',
 *   'instance'?: string,
 *   'type'?: InstanceType,
 *   'entrypoint'?: string,
 *   'account'?: string,
 *   'token'?: string,
 *   'program'?: string,
 *   'database'?: string,
 *   'ports'?: list<string>,
 *   'zone'?: SecurityZone,
 *   'partly'?: bool,
 *   'networks'?: list<string>,
 *   'power'?: 'privileged'|'docker',
 *   'version'?: string,
 *   'images'?: list<string>,
 *   'accepted'?: RiskAcceptance,
 * }
 * @phpstan-type RiskAcceptance array{
 *   'reason': string,
 *   'by': Actor,
 *   'at': string,
 *   'current': bool,
 * }
 * @phpstan-type Alert array{
 *   'id': string,
 *   'kind': AlertKind,
 *   'since': string,
 *   'seen_at'?: string,
 *   'instance'?: string,
 *   'type'?: InstanceType,
 *   'storage'?: string,
 *   'reason'?: 'out_of_memory'|'error'|'crash',
 *   'exit_code'?: int,
 *   'restarted'?: bool,
 *   'last_at'?: string,
 *   'drift'?: string,
 *   'channel'?: string,
 *   'entrypoint'?: string,
 *   'action'?: OperationAction,
 *   'error'?: string,
 *   'expires_at'?: string,
 *   'percent'?: int,
 *   'threshold'?: int,
 *   'app'?: string,
 *   'script'?: string,
 *   'routine'?: string,
 *   'execution'?: int,
 *   'schedule'?: string,
 *   'destination'?: string,
 *   'release'?: int,
 *   'host'?: string,
 *   'points'?: list<string>,
 *   'critical'?: bool,
 *   'used'?: int,
 *   'limit'?: int,
 *   'export'?: bool,
 *   'trial'?: bool,
 *   'pooled'?: bool,
 *   'images'?: list<string>,
 *   'containers'?: list<string>,
 *   'agent'?: string,
 *   'approval'?: string,
 *   'request'?: string,
 *   'target'?: string,
 * }
 * @phpstan-type AlertList array{
 *   'items': list<Alert>,
 * }
 * @phpstan-type Settings array{
 *   'alerts': AlertSettings,
 *   'history_days': int,
 *   'console_idle_minutes': int,
 *   'check_updates': bool,
 *   'build_cache_limit': int,
 *   'visits_months': int,
 *   'visits_limit': int,
 *   'visits_places': bool,
 *   'interface': InterfaceAccess,
 *   'heartbeat': Heartbeat,
 * }
 * @phpstan-type AlertSettings array{
 *   'storage_percent': int,
 *   'memory_percent': int,
 *   'memory_minutes': int,
 *   'connections_percent': int,
 *   'stopped': bool,
 *   'health': bool,
 *   'drift': bool,
 *   'operation': bool,
 *   'certificate': bool,
 *   'entrypoint': bool,
 *   'backup': bool,
 *   'image': bool,
 *   'security': bool,
 * }
 * @phpstan-type Heartbeat array{
 *   'host': string,
 *   'every_minutes': int,
 *   'sent_at'?: string,
 *   'error'?: string,
 *   'failing_since'?: string,
 * }
 * @phpstan-type Updates array{
 *   'version': string,
 *   'commit': string,
 *   'published': bool,
 *   'latest'?: string,
 *   'available': bool,
 *   'repository': bool,
 *   'automatic': bool,
 *   'checked_at'?: string,
 *   'error'?: string,
 *   'installable': bool,
 *   'attempt'?: UpdateAttempt,
 * }
 * @phpstan-type UpdateAttempt array{
 *   'from': string,
 *   'to': string,
 *   'phase': 'downloading'|'installing'|'returning'|'done'|'failed'|'returned'|'broken',
 *   'cause'?: 'download'|'prepare'|'install'|'silent'|'interrupted'|'replaced',
 *   'message'?: string,
 *   'started_at': string,
 *   'ended_at'?: string,
 * }
 * @phpstan-type UpdateInstall array{
 *   'version': string,
 *   'password'?: string,
 *   'code'?: string,
 * }
 * @phpstan-type Sharing array{
 *   'statistics': 'undecided'|'on'|'off',
 *   'errors': bool,
 *   'ask': bool,
 *   'published': bool,
 *   'site': string,
 *   'report': StatisticsReport,
 *   'problem': ProblemReport,
 *   'sent_at'?: string,
 *   'error'?: string,
 *   'installations'?: int,
 * }
 * @phpstan-type SharingChange array{
 *   'statistics'?: bool,
 *   'errors'?: bool,
 * }
 * @phpstan-type StatisticsReport array{
 *   'format': int,
 *   'version': string,
 *   'system': string,
 *   'architecture': string,
 *   'vms': string,
 *   'containers': string,
 *   'apps': string,
 *   'features': list<string>,
 *   'first': bool,
 * }
 * @phpstan-type ProblemReport array{
 *   'format': int,
 *   'version': string,
 *   'system': string,
 *   'architecture': string,
 *   'kind': string,
 *   'where': list<string>,
 * }
 * @phpstan-type ReportDraft array{
 *   'version': string,
 *   'system': string,
 *   'architecture': string,
 *   'details': string,
 * }
 * @phpstan-type Report array{
 *   'message': string,
 *   'details'?: string,
 *   'email'?: string,
 *   'language'?: 'fr'|'en',
 * }
 * @phpstan-type InterfaceAccess array{
 *   'host': string,
 *   'source': 'auto'|'own'|'virtualfleet',
 *   'problem'?: string,
 *   'certificate'?: EntrypointCertificate,
 *   'authority'?: string,
 *   'open': bool,
 *   'reach'?: EntrypointReach,
 * }
 * @phpstan-type SettingsChange array{
 *   'alerts'?: AlertSettingsChange,
 *   'history_days'?: int,
 *   'console_idle_minutes'?: int,
 *   'check_updates'?: bool,
 *   'build_cache_limit'?: int,
 *   'visits_months'?: int,
 *   'visits_limit'?: int,
 *   'visits_places'?: bool,
 *   'heartbeat'?: HeartbeatChange,
 *   'interface'?: InterfaceChange,
 * }
 * @phpstan-type AlertSettingsChange array{
 *   'storage_percent'?: int,
 *   'memory_percent'?: int,
 *   'memory_minutes'?: int,
 *   'connections_percent'?: int,
 *   'stopped'?: bool,
 *   'health'?: bool,
 *   'drift'?: bool,
 *   'operation'?: bool,
 *   'certificate'?: bool,
 *   'entrypoint'?: bool,
 *   'backup'?: bool,
 *   'image'?: bool,
 *   'security'?: bool,
 * }
 * @phpstan-type HeartbeatChange array{
 *   'url'?: string,
 *   'every_minutes'?: int,
 * }
 * @phpstan-type InterfaceChange array{
 *   'host'?: string,
 *   'open'?: bool,
 *   'certificate'?: CertificateSource,
 * }
 * @phpstan-type Load array{
 *   'time': string,
 *   'node'?: NodeLoad,
 *   'storage': list<StorageLoad>,
 *   'instances': list<InstanceLoad>,
 *   'warnings'?: Warnings,
 * }
 * @phpstan-type NodeLoad array{
 *   'cores': int,
 *   'cpu'?: CpuLoad,
 *   'memory': int,
 *   'memory_total': int,
 *   'network'?: NetworkLoad,
 *   'disk'?: DiskLoad,
 * }
 * @phpstan-type StorageLoad array{
 *   'name': string,
 *   'uses': list<StorageUse>,
 *   'used': int,
 *   'capacity': int,
 *   'full_at'?: string,
 * }
 * @phpstan-type StorageUse array{
 *   'engine': Engine,
 *   'name': string,
 * }
 * @phpstan-type InstanceLoad array{
 *   'name': string,
 *   'type': InstanceType,
 *   'cpu'?: CpuLoad,
 *   'cpu_limit'?: float|int,
 *   'memory': int,
 *   'memory_limit'?: int,
 *   'resident': int,
 *   'network'?: NetworkLoad,
 *   'disk'?: DiskLoad,
 * }
 * @phpstan-type NetworkLoad array{
 *   'received': float|int,
 *   'sent': float|int,
 * }
 * @phpstan-type DiskLoad array{
 *   'read': float|int,
 *   'written': float|int,
 * }
 * @phpstan-type History array{
 *   'from': string,
 *   'step': int,
 *   'series': list<Series>,
 * }
 * @phpstan-type Series array{
 *   'metric': 'cpu'|'memory'|'network_in'|'network_out'|'disk_read'|'disk_write'|'used'|'requests'|'errors'|'active'|'latency',
 *   'mean': list<float|int|null>,
 *   'peak': list<float|int|null>,
 * }
 * @phpstan-type Port array{
 *   'host_ip'?: string,
 *   'host'?: int,
 *   'container': int,
 *   'protocol'?: 'tcp'|'udp',
 * }
 * @phpstan-type Mount array{
 *   'source'?: string,
 *   'target': string,
 *   'read_only'?: bool,
 *   'subpath'?: string,
 * }
 * @phpstan-type InstanceSettings array{
 *   'image'?: string,
 *   'description'?: string,
 *   'tags'?: list<string>,
 *   'vcpu'?: float|int,
 *   'memory'?: int,
 *   'cpuset'?: string,
 *   'network'?: string,
 *   'ip'?: string,
 *   'ip6'?: string,
 *   'dns'?: list<string>,
 *   'hostname'?: string,
 *   'ports'?: list<Port>,
 *   'user'?: string,
 *   'protected'?: bool,
 *   'after'?: list<string>,
 *   'delay'?: int,
 *   'stop_timeout'?: int,
 *   'env'?: array<string, string>|object,
 *   'env_secrets'?: array<string, string>|object,
 *   'file_secrets'?: array<string, string>|object,
 *   'volumes'?: list<Mount>,
 *   'command'?: list<string>,
 *   'entrypoint'?: list<string>,
 *   'restart'?: 'no'|'always'|'on-failure'|'unless-stopped',
 *   'pull'?: 'missing'|'always'|'never',
 *   'share_network'?: string,
 *   'directory'?: string,
 *   'init'?: bool,
 *   'read_only'?: bool,
 *   'swap'?: int,
 *   'pids'?: int,
 *   'shared_memory'?: int,
 *   'log_size'?: int,
 *   'log_files'?: int,
 *   'health_check'?: ContainerCheck,
 *   'capabilities'?: list<string>,
 *   'devices'?: list<string>,
 *   'gpu'?: 'dri'|'nvidia',
 *   'no_new_privileges'?: bool,
 *   'privileged'?: bool,
 *   'aliases'?: list<string>,
 *   'hosts'?: list<string>,
 *   'tmpfs'?: list<string>,
 *   'drop_capabilities'?: list<string>,
 *   'ulimits'?: list<string>,
 *   'sysctls'?: array<string, string>|object,
 *   'stop_signal'?: string,
 *   'backup_export'?: string,
 *   'backup_export_timeout'?: int,
 *   'source'?: 'image'|'iso'|'disk'|'network',
 *   'os'?: 'linux'|'windows'|'other',
 *   'cpu_model'?: 'host'|'x86-64-v3'|'x86-64-v2',
 *   'cpu_topology'?: 'sockets'|'cores'|'threads',
 *   'cpu_limit'?: int,
 *   'cpu_priority'?: 'low'|'normal'|'high',
 *   'memory_min'?: int,
 *   'balloon'?: bool,
 *   'huge_pages'?: bool,
 *   'nested'?: bool,
 *   'inside'?: list<InstanceType>,
 *   'disk'?: int,
 *   'pool'?: string,
 *   'disk_format'?: 'qcow2'|'raw',
 *   'disk_bus'?: 'virtio'|'scsi'|'sata',
 *   'disk_cache'?: 'none'|'writeback'|'writethrough',
 *   'disk_iops'?: int,
 *   'discard'?: bool,
 *   'disks'?: list<ExtraDisk>,
 *   'gateway'?: string,
 *   'gateway6'?: string,
 *   'reserved_ip'?: string,
 *   'firewall'?: bool,
 *   'open'?: list<string>,
 *   'mac'?: string,
 *   'nic_model'?: 'virtio'|'e1000e',
 *   'mtu'?: int,
 *   'rate'?: int,
 *   'nics'?: list<string>,
 *   'ssh_keys'?: list<string>,
 *   'timezone'?: string,
 *   'packages'?: list<string>,
 *   'ssh_password'?: bool,
 *   'upgrade'?: bool,
 *   'cloud_config'?: string,
 *   'firmware'?: 'uefi'|'bios',
 *   'boot'?: 'disk'|'cdrom'|'network',
 *   'machine'?: 'q35'|'i440fx',
 *   'autostart'?: bool,
 *   'secure_boot'?: bool,
 *   'tpm'?: bool,
 *   'video'?: 'virtio'|'std'|'none',
 *   'pci'?: list<string>,
 *   'usb'?: list<string>,
 *   'vnc'?: bool,
 *   'serial'?: bool,
 *   'agent'?: bool,
 *   'on_crash'?: 'restart'|'stop'|'dump',
 *   'watchdog'?: bool,
 *   'runner'?: bool,
 * }
 * @phpstan-type ExtraDisk array{
 *   'name'?: string,
 *   'size': int,
 *   'pool'?: string,
 *   'owner'?: string,
 * }
 * @phpstan-type ContainerCheck array{
 *   'command': string,
 *   'exec'?: list<string>,
 *   'interval'?: int,
 *   'timeout'?: int,
 *   'start_period'?: int,
 *   'retries'?: int,
 * }
 * @phpstan-type InstanceCreate array{
 *   'image'?: string,
 *   'description'?: string,
 *   'tags'?: list<string>,
 *   'vcpu'?: float|int,
 *   'memory'?: int,
 *   'cpuset'?: string,
 *   'network'?: string,
 *   'ip'?: string,
 *   'ip6'?: string,
 *   'dns'?: list<string>,
 *   'hostname'?: string,
 *   'ports'?: list<Port>,
 *   'user'?: string,
 *   'protected'?: bool,
 *   'after'?: list<string>,
 *   'delay'?: int,
 *   'stop_timeout'?: int,
 *   'env'?: array<string, string>|object,
 *   'env_secrets'?: array<string, string>|object,
 *   'file_secrets'?: array<string, string>|object,
 *   'volumes'?: list<Mount>,
 *   'command'?: list<string>,
 *   'entrypoint'?: list<string>,
 *   'restart'?: 'no'|'always'|'on-failure'|'unless-stopped',
 *   'pull'?: 'missing'|'always'|'never',
 *   'share_network'?: string,
 *   'directory'?: string,
 *   'init'?: bool,
 *   'read_only'?: bool,
 *   'swap'?: int,
 *   'pids'?: int,
 *   'shared_memory'?: int,
 *   'log_size'?: int,
 *   'log_files'?: int,
 *   'health_check'?: ContainerCheck,
 *   'capabilities'?: list<string>,
 *   'devices'?: list<string>,
 *   'gpu'?: 'dri'|'nvidia',
 *   'no_new_privileges'?: bool,
 *   'privileged'?: bool,
 *   'aliases'?: list<string>,
 *   'hosts'?: list<string>,
 *   'tmpfs'?: list<string>,
 *   'drop_capabilities'?: list<string>,
 *   'ulimits'?: list<string>,
 *   'sysctls'?: array<string, string>|object,
 *   'stop_signal'?: string,
 *   'backup_export'?: string,
 *   'backup_export_timeout'?: int,
 *   'source'?: 'image'|'iso'|'disk'|'network',
 *   'os'?: 'linux'|'windows'|'other',
 *   'cpu_model'?: 'host'|'x86-64-v3'|'x86-64-v2',
 *   'cpu_topology'?: 'sockets'|'cores'|'threads',
 *   'cpu_limit'?: int,
 *   'cpu_priority'?: 'low'|'normal'|'high',
 *   'memory_min'?: int,
 *   'balloon'?: bool,
 *   'huge_pages'?: bool,
 *   'nested'?: bool,
 *   'inside'?: list<InstanceType>,
 *   'disk'?: int,
 *   'pool'?: string,
 *   'disk_format'?: 'qcow2'|'raw',
 *   'disk_bus'?: 'virtio'|'scsi'|'sata',
 *   'disk_cache'?: 'none'|'writeback'|'writethrough',
 *   'disk_iops'?: int,
 *   'discard'?: bool,
 *   'disks'?: list<ExtraDisk>,
 *   'gateway'?: string,
 *   'gateway6'?: string,
 *   'reserved_ip'?: string,
 *   'firewall'?: bool,
 *   'open'?: list<string>,
 *   'mac'?: string,
 *   'nic_model'?: 'virtio'|'e1000e',
 *   'mtu'?: int,
 *   'rate'?: int,
 *   'nics'?: list<string>,
 *   'ssh_keys'?: list<string>,
 *   'timezone'?: string,
 *   'packages'?: list<string>,
 *   'ssh_password'?: bool,
 *   'upgrade'?: bool,
 *   'cloud_config'?: string,
 *   'firmware'?: 'uefi'|'bios',
 *   'boot'?: 'disk'|'cdrom'|'network',
 *   'machine'?: 'q35'|'i440fx',
 *   'autostart'?: bool,
 *   'secure_boot'?: bool,
 *   'tpm'?: bool,
 *   'video'?: 'virtio'|'std'|'none',
 *   'pci'?: list<string>,
 *   'usb'?: list<string>,
 *   'vnc'?: bool,
 *   'serial'?: bool,
 *   'agent'?: bool,
 *   'on_crash'?: 'restart'|'stop'|'dump',
 *   'watchdog'?: bool,
 *   'runner'?: bool,
 *   'name': string,
 *   'type': InstanceType,
 *   'group'?: string,
 *   'password'?: string,
 *   'scripts'?: list<string>,
 *   'values'?: array<string, string>|object,
 * }
 * @phpstan-type InstanceChange array{
 *   'image'?: string|null,
 *   'description'?: string|null,
 *   'tags'?: list<string>|null,
 *   'vcpu'?: float|int|null,
 *   'memory'?: int|null,
 *   'cpuset'?: string|null,
 *   'network'?: string|null,
 *   'ip'?: string|null,
 *   'ip6'?: string|null,
 *   'dns'?: list<string>|null,
 *   'hostname'?: string|null,
 *   'ports'?: list<Port>|null,
 *   'user'?: string|null,
 *   'protected'?: bool|null,
 *   'after'?: list<string>|null,
 *   'delay'?: int|null,
 *   'stop_timeout'?: int|null,
 *   'env'?: array<string, string>|object|null,
 *   'env_secrets'?: array<string, string>|object|null,
 *   'file_secrets'?: array<string, string>|object|null,
 *   'volumes'?: list<Mount>|null,
 *   'command'?: list<string>|null,
 *   'entrypoint'?: list<string>|null,
 *   'restart'?: 'no'|'always'|'on-failure'|'unless-stopped'|null,
 *   'pull'?: 'missing'|'always'|'never'|null,
 *   'share_network'?: string|null,
 *   'directory'?: string|null,
 *   'init'?: bool|null,
 *   'read_only'?: bool|null,
 *   'swap'?: int|null,
 *   'pids'?: int|null,
 *   'shared_memory'?: int|null,
 *   'log_size'?: int|null,
 *   'log_files'?: int|null,
 *   'health_check'?: ContainerCheck|null,
 *   'capabilities'?: list<string>|null,
 *   'devices'?: list<string>|null,
 *   'gpu'?: 'dri'|'nvidia'|null,
 *   'no_new_privileges'?: bool|null,
 *   'privileged'?: bool|null,
 *   'aliases'?: list<string>|null,
 *   'hosts'?: list<string>|null,
 *   'tmpfs'?: list<string>|null,
 *   'drop_capabilities'?: list<string>|null,
 *   'ulimits'?: list<string>|null,
 *   'sysctls'?: array<string, string>|object|null,
 *   'stop_signal'?: string|null,
 *   'backup_export'?: string|null,
 *   'backup_export_timeout'?: int|null,
 *   'source'?: 'image'|'iso'|'disk'|'network'|null,
 *   'os'?: 'linux'|'windows'|'other'|null,
 *   'cpu_model'?: 'host'|'x86-64-v3'|'x86-64-v2'|null,
 *   'cpu_topology'?: 'sockets'|'cores'|'threads'|null,
 *   'cpu_limit'?: int|null,
 *   'cpu_priority'?: 'low'|'normal'|'high'|null,
 *   'memory_min'?: int|null,
 *   'balloon'?: bool|null,
 *   'huge_pages'?: bool|null,
 *   'nested'?: bool|null,
 *   'inside'?: list<InstanceType>|null,
 *   'disk'?: int|null,
 *   'pool'?: string|null,
 *   'disk_format'?: 'qcow2'|'raw'|null,
 *   'disk_bus'?: 'virtio'|'scsi'|'sata'|null,
 *   'disk_cache'?: 'none'|'writeback'|'writethrough'|null,
 *   'disk_iops'?: int|null,
 *   'discard'?: bool|null,
 *   'disks'?: list<ExtraDisk>|null,
 *   'gateway'?: string|null,
 *   'gateway6'?: string|null,
 *   'reserved_ip'?: string|null,
 *   'firewall'?: bool|null,
 *   'open'?: list<string>|null,
 *   'mac'?: string|null,
 *   'nic_model'?: 'virtio'|'e1000e'|null,
 *   'mtu'?: int|null,
 *   'rate'?: int|null,
 *   'nics'?: list<string>|null,
 *   'ssh_keys'?: list<string>|null,
 *   'timezone'?: string|null,
 *   'packages'?: list<string>|null,
 *   'ssh_password'?: bool|null,
 *   'upgrade'?: bool|null,
 *   'cloud_config'?: string|null,
 *   'firmware'?: 'uefi'|'bios'|null,
 *   'boot'?: 'disk'|'cdrom'|'network'|null,
 *   'machine'?: 'q35'|'i440fx'|null,
 *   'autostart'?: bool|null,
 *   'secure_boot'?: bool|null,
 *   'tpm'?: bool|null,
 *   'video'?: 'virtio'|'std'|'none'|null,
 *   'pci'?: list<string>|null,
 *   'usb'?: list<string>|null,
 *   'vnc'?: bool|null,
 *   'serial'?: bool|null,
 *   'agent'?: bool|null,
 *   'on_crash'?: 'restart'|'stop'|'dump'|null,
 *   'watchdog'?: bool|null,
 *   'runner'?: bool|null,
 *   'group'?: string|null,
 *   'password'?: string|null,
 * }
 * @phpstan-type InstanceClone array{
 *   'name': string,
 *   'group'?: string,
 * }
 * @phpstan-type DriftChoice array{
 *   'choice': 'accept'|'restore',
 * }
 * @phpstan-type ScalingRule array{
 *   'min': int,
 *   'max': int,
 *   'when': list<Threshold>,
 *   'all'?: bool,
 *   'for'?: int,
 *   'down'?: int,
 *   'down_for'?: int,
 * }
 * @phpstan-type Threshold array{
 *   'measure': Measure,
 *   'value': float|int,
 * }
 * @phpstan-type Scaling array{
 *   'instance': string,
 *   'instances': list<string>,
 *   'auto'?: ScalingRule,
 *   'measures': list<Threshold>,
 *   'local_state': list<string>,
 *   'databases'?: list<ScalingDatabase>,
 *   'problem'?: string,
 *   'last_change'?: ScalingEvent,
 * }
 * @phpstan-type ScalingDatabase array{
 *   'app': string,
 *   'used': int,
 *   'limit': int,
 *   'own': int,
 *   'pooled': bool,
 * }
 * @phpstan-type ScalingEvent array{
 *   'time': string,
 *   'instances': int,
 *   'added': bool,
 *   'cause': 'overload'|'refusals'|'quiet'|'bounds',
 *   'measure'?: Measure,
 *   'value'?: float|int,
 *   'threshold'?: float|int,
 * }
 * @phpstan-type ScalingChange array{
 *   'replicas'?: int,
 *   'auto'?: ScalingRule,
 *   'force'?: bool,
 * }
 * @phpstan-type ScalingStarted array{
 *   'scaling': Scaling,
 *   'operations': list<Operation>,
 * }
 * @phpstan-type HealthCheck array{
 *   'kind': 'tcp'|'http'|'udp',
 *   'path'?: string,
 *   'every'?: int,
 * }
 * @phpstan-type CertificateSource array{
 *   'auto'?: bool,
 *   'chain'?: string,
 *   'key'?: string,
 * }
 * @phpstan-type EntrypointChange array{
 *   'target'?: string,
 *   'target_port'?: int,
 *   'protocol'?: EntrypointProtocol,
 *   'address'?: string,
 *   'port'?: int,
 *   'host'?: string,
 *   'dns'?: bool,
 *   'certificate'?: CertificateSource,
 *   'from'?: list<string>,
 *   'allow'?: list<string>,
 *   'password'?: string,
 *   'visits'?: bool,
 *   'uncounted'?: list<string>,
 *   'relays'?: list<string>,
 *   'maintenance'?: bool,
 *   'message'?: string,
 *   'visitor_limit'?: int,
 *   'redirect'?: bool,
 *   'check'?: HealthCheck,
 *   'algorithm'?: BalancingAlgorithm,
 *   'origin_weight'?: int,
 *   'replica_weight'?: int,
 *   'max_active'?: int,
 *   'over'?: Overflow,
 *   'queue'?: int,
 * }
 * @phpstan-type EntrypointCreate array{
 *   'name': string,
 *   'entrypoint': EntrypointChange,
 *   'scaling'?: ScalingChange,
 * }
 * @phpstan-type Entrypoint array{
 *   'name': string,
 *   'target': string,
 *   'target_port': int,
 *   'protocol': EntrypointProtocol,
 *   'address'?: string,
 *   'port': int,
 *   'host'?: string,
 *   'dns'?: bool,
 *   'subdomain'?: Subdomain,
 *   'certificate'?: EntrypointCertificate,
 *   'from'?: list<string>,
 *   'allow'?: list<string>,
 *   'password'?: bool,
 *   'visits'?: bool,
 *   'uncounted'?: list<string>,
 *   'relays'?: list<string>,
 *   'maintenance'?: bool,
 *   'message'?: string,
 *   'visitor_limit'?: int,
 *   'preview'?: bool,
 *   'redirect'?: bool,
 *   'redirect_problem'?: string,
 *   'reach'?: EntrypointReach,
 *   'check': HealthCheck,
 *   'algorithm': BalancingAlgorithm,
 *   'origin_weight': int,
 *   'replica_weight': int,
 *   'max_active': int,
 *   'over': Overflow,
 *   'queue': int,
 *   'state': 'serving'|'unavailable'|'closed'|'maintenance',
 *   'problem'?: string,
 *   'traffic': Traffic,
 *   'instances': list<EntrypointInstance>,
 *   'created_at': string,
 * }
 * @phpstan-type VisitCount array{
 *   'visitors': int,
 *   'visits': int,
 *   'views': int,
 *   'in': int,
 *   'out': int,
 * }
 * @phpstan-type VisitApart array{
 *   'robots': int,
 *   'errors': int,
 *   'files': int,
 * }
 * @phpstan-type VisitPlace array{
 *   'country'?: string,
 *   'city'?: string,
 *   'provider'?: string,
 * }
 * @phpstan-type VisitDay array{
 *   'date': string,
 *   'count': VisitCount,
 *   'apart': VisitApart,
 * }
 * @phpstan-type VisitGroup array{
 *   'place': VisitPlace,
 *   'count': VisitCount,
 * }
 * @phpstan-type VisitedPage array{
 *   'path': string,
 *   'count': VisitCount,
 * }
 * @phpstan-type Visitor array{
 *   'id': string,
 *   'place': VisitPlace,
 *   'count': VisitCount,
 *   'first_at': string,
 *   'last_at': string,
 * }
 * @phpstan-type VisitedView array{
 *   'time': string,
 *   'visitor': string,
 *   'place': VisitPlace,
 *   'path': string,
 * }
 * @phpstan-type VisitPlaces array{
 *   'wanted': bool,
 *   'month'?: string,
 *   'loading'?: bool,
 *   'failure'?: string,
 * }
 * @phpstan-type Visits array{
 *   'counting': bool,
 *   'full'?: bool,
 *   'since'?: string,
 *   'total': VisitCount,
 *   'today': VisitCount,
 *   'apart': VisitApart,
 *   'days': list<VisitDay>,
 *   'countries': list<VisitGroup>,
 *   'cities': list<VisitGroup>,
 *   'providers': list<VisitGroup>,
 *   'pages': list<VisitedPage>,
 *   'pages_seen': int,
 *   'visitors': list<Visitor>,
 *   'latest': list<VisitedView>,
 *   'places': VisitPlaces,
 * }
 * @phpstan-type VisitTrail array{
 *   'visitor': Visitor,
 *   'steps': list<VisitStep>,
 *   'more'?: bool,
 * }
 * @phpstan-type VisitStep array{
 *   'time': string,
 *   'path': string,
 *   'begins'?: bool,
 * }
 * @phpstan-type EntrypointReach array{
 *   'state': 'confirmed'|'unconfirmed'|'elsewhere'|'nowhere',
 *   'addresses': list<string>,
 *   'found'?: 'self'|'other'|'open'|'refused'|'silent',
 *   'forward_to'?: string,
 *   'ports': list<int>,
 *   'visited_at'?: string,
 *   'checked_at': string,
 * }
 * @phpstan-type EntrypointCertificate array{
 *   'auto': bool,
 *   'state': 'pending'|'valid'|'failed'|'expired',
 *   'issuer'?: string,
 *   'expires_at'?: string,
 *   'reason'?: 'domain'|'rate_limit'|'unreachable'|'provider'|'other',
 *   'failure'?: string,
 *   'next_try'?: string,
 * }
 * @phpstan-type EntrypointInstance array{
 *   'name': string,
 *   'replica': bool,
 *   'state': 'receiving'|'starting'|'failing'|'draining'|'paused'|'down',
 *   'failure'?: string,
 *   'paused': bool,
 *   'traffic': Traffic,
 * }
 * @phpstan-type Traffic array{
 *   'requests': float|int,
 *   'errors': float|int,
 *   'latency'?: float|int,
 *   'active': int,
 *   'waiting': int,
 *   'in': float|int,
 *   'out': float|int,
 * }
 * @phpstan-type EntrypointList array{
 *   'items': list<Entrypoint>,
 *   'busy_ports': list<BusyPort>,
 *   'authority': string,
 *   'warnings'?: Warnings,
 * }
 * @phpstan-type BusyPort array{
 *   'port': int,
 *   'holder'?: string,
 * }
 * @phpstan-type CheckList array{
 *   'items': list<CheckResult>,
 * }
 * @phpstan-type CheckResult array{
 *   'subject': 'port'|'redirect'|'domain'|'target'|'state',
 *   'status': 'ok'|'warning'|'failed',
 *   'reason': 'port_free'|'port_shared'|'port_taken'|'port_denied'|'redirect_ready'|'redirect_taken'|'redirect_denied'|'redirect_answered'|'domain_here'|'domain_elsewhere'|'domain_unknown'|'domain_taken'|'domain_managed'|'target_answers'|'target_silent'|'target_unhealthy'|'target_stopped'|'local_state',
 *   'details': array<string, string>|object,
 * }
 * @phpstan-type Plan array{
 *   'actions': list<string>,
 *   'changes'?: list<SettingChange>,
 *   'interrupts'?: list<string>,
 *   'unlisted'?: bool,
 *   'volumes'?: list<string>,
 *   'warnings'?: list<string>,
 * }
 * @phpstan-type SettingChange array{
 *   'setting': string,
 *   'before'?: mixed,
 *   'after'?: mixed,
 *   'effect': 'live'|'restart'|'recreate',
 * }
 * @phpstan-type Operation array{
 *   'id': string,
 *   'action': OperationAction,
 *   'instance': string,
 *   'type': InstanceType,
 *   'status': 'pending'|'running'|'succeeded'|'failed',
 *   'error'?: string,
 *   'actor'?: Actor,
 *   'created_at': string,
 *   'finished_at'?: string,
 *   'warnings'?: list<string>,
 * }
 * @phpstan-type OperationList array{
 *   'items': list<Operation>,
 * }
 * @phpstan-type Network array{
 *   'name': string,
 *   'engine': Engine,
 *   'ownership': Ownership,
 *   'kind'?: NetworkKind,
 *   'default'?: bool,
 *   'driver'?: string,
 *   'subnets'?: list<string>,
 *   'interface'?: string,
 *   'project'?: string,
 *   'group'?: string,
 *   'members': list<NetworkMember>,
 * }
 * @phpstan-type NetworkMember array{
 *   'name': string,
 *   'type': InstanceType,
 *   'address'?: string,
 * }
 * @phpstan-type NetworkList array{
 *   'items': list<Network>,
 *   'cards': list<NetworkCard>,
 *   'free_range'?: string,
 *   'free_range6'?: string,
 *   'warnings'?: Warnings,
 * }
 * @phpstan-type NetworkCard array{
 *   'name': string,
 *   'addresses'?: list<string>,
 *   'gateway'?: string,
 *   'bridge'?: bool,
 *   'wireless'?: bool,
 * }
 * @phpstan-type NetworkCreate array{
 *   'name': string,
 *   'type': InstanceType,
 *   'kind': NetworkKind,
 *   'range'?: string,
 *   'range6'?: string,
 *   'interface'?: string,
 * }
 * @phpstan-type BridgeCreate array{
 *   'card'?: string,
 *   'accept_firewall'?: bool,
 * }
 * @phpstan-type BridgeList array{
 *   'items': list<Bridge>,
 *   'trial'?: BridgeTrial,
 * }
 * @phpstan-type Bridge array{
 *   'name': string,
 *   'card': string,
 *   'manager': string,
 *   'files': list<string>,
 *   'networks': list<string>,
 *   'created_at': string,
 * }
 * @phpstan-type FirewallRule array{
 *   'action': FirewallAction,
 *   'direction': FirewallDirection,
 *   'protocol'?: string,
 *   'ports'?: string,
 *   'source_ports'?: string,
 *   'from'?: string,
 *   'to'?: string,
 *   'enter'?: string,
 *   'leave'?: string,
 *   'family'?: FirewallFamily,
 *   'comment'?: string,
 *   'log'?: 'new'|'all',
 *   'disabled'?: bool,
 *   'app'?: string,
 *   'foreign'?: string,
 * }
 * @phpstan-type FirewallRedirect array{
 *   'protocol': 'tcp'|'udp',
 *   'port': int,
 *   'to': string,
 *   'from'?: string,
 *   'enter'?: string,
 *   'comment'?: string,
 *   'disabled'?: bool,
 * }
 * @phpstan-type FirewallDefaults array{
 *   'in': FirewallAction,
 *   'out': FirewallAction,
 *   'forward': FirewallAction,
 *   'published': FirewallAction,
 * }
 * @phpstan-type FirewallConfig array{
 *   'driver': string,
 *   'enabled': bool,
 *   'defaults': FirewallDefaults,
 *   'logging': string,
 *   'rules'?: list<FirewallRule>,
 *   'redirects'?: list<FirewallRedirect>,
 * }
 * @phpstan-type FirewallChange array{
 *   'config': FirewallConfig,
 *   'revision': string,
 *   'password'?: string,
 *   'code'?: string,
 * }
 * @phpstan-type FirewallDriver array{
 *   'name': string,
 *   'installed': bool,
 *   'active': bool,
 *   'package': string,
 *   'protocols': list<string>,
 *   'logging': list<string>,
 *   'redirects': bool,
 *   'log_all': bool,
 * }
 * @phpstan-type FirewallOthers array{
 *   'owner'?: string,
 *   'table': string,
 *   'lines': list<string>,
 * }
 * @phpstan-type FirewallTrial array{
 *   'id': string,
 *   'phase': 'applying'|'waiting'|'undoing'|'undone'|'broken',
 *   'remaining'?: int,
 *   'cause'?: 'expired'|'canceled'|'failed',
 *   'reason'?: string,
 *   'started': string,
 * }
 * @phpstan-type Firewall array{
 *   'config': FirewallConfig,
 *   'revision': string,
 *   'drivers': list<FirewallDriver>,
 *   'managed': bool,
 *   'others': list<FirewallOthers>,
 *   'blocker'?: string,
 *   'trial'?: FirewallTrial,
 * }
 * @phpstan-type FirewallClosure array{
 *   'protocol': string,
 *   'port': int,
 *   'families': list<FirewallFamily>,
 *   'role': 'ssh'|'interface'|'entrypoint'|'instance'|'program',
 *   'name'?: string,
 *   'partly': bool,
 * }
 * @phpstan-type FirewallPlan array{
 *   'closes': list<FirewallClosure>,
 *   'session': bool,
 *   'outgoing': bool,
 * }
 * @phpstan-type FirewallAnswer array{
 *   'trial': string,
 * }
 * @phpstan-type FirewallEntry array{
 *   'at': string,
 *   'passed': bool,
 *   'enter'?: string,
 *   'leave'?: string,
 *   'from'?: string,
 *   'to'?: string,
 *   'protocol'?: string,
 *   'port'?: int,
 * }
 * @phpstan-type BridgeTrial array{
 *   'bridge': string,
 *   'card': string,
 *   'action': 'create'|'remove',
 *   'phase': 'applying'|'waiting'|'undoing'|'undone'|'broken',
 *   'remaining'?: int,
 *   'cause'?: 'expired'|'canceled'|'failed',
 *   'reason'?: string,
 * }
 * @phpstan-type Volume array{
 *   'name': string,
 *   'engine': Engine,
 *   'kind': VolumeKind,
 *   'ownership': Ownership,
 *   'pool'?: string,
 *   'path'?: string,
 *   'capacity'?: int,
 *   'used'?: int,
 *   'project'?: string,
 *   'made_for'?: string,
 *   'used_by': list<string>,
 *   'base'?: bool,
 * }
 * @phpstan-type VolumeCreate array{
 *   'name': string,
 *   'pool'?: string,
 * }
 * @phpstan-type VolumeList array{
 *   'items': list<Volume>,
 *   'warnings'?: Warnings,
 * }
 * @phpstan-type Pool array{
 *   'name': string,
 *   'ownership': Ownership,
 *   'path'?: string,
 *   'active': bool,
 *   'default'?: bool,
 *   'capacity'?: int,
 *   'available'?: int,
 *   'volumes': int,
 * }
 * @phpstan-type PoolList array{
 *   'items': list<Pool>,
 * }
 * @phpstan-type PoolCreate array{
 *   'name': string,
 *   'path': string,
 * }
 * @phpstan-type StoredImage array{
 *   'type': InstanceType,
 *   'id': string,
 *   'name'?: string,
 *   'title'?: string,
 *   'version': string,
 *   'verified'?: bool,
 *   'size'?: int,
 *   'created_at'?: string,
 *   'used_by': list<string>,
 *   'state': 'ready'|'downloading'|'failed',
 *   'update'?: 'current'|'available'|'old',
 *   'error'?: string,
 *   'outdated'?: list<string>,
 * }
 * @phpstan-type ImageRenewal array{
 *   'name': string,
 * }
 * @phpstan-type StoredImageList array{
 *   'items': list<StoredImage>,
 *   'warnings'?: Warnings,
 * }
 * @phpstan-type BuildCache array{
 *   'project'?: string,
 *   'size': int,
 *   'own': int,
 *   'discard'?: bool,
 * }
 * @phpstan-type BuildCacheList array{
 *   'limit': int,
 *   'items': list<BuildCache>,
 *   'warnings'?: Warnings,
 * }
 * @phpstan-type Registry array{
 *   'host': string,
 *   'username': string,
 *   'changed_at': string,
 * }
 * @phpstan-type RegistryList array{
 *   'items': list<Registry>,
 * }
 * @phpstan-type RegistryChange array{
 *   'username': string,
 *   'password': string,
 * }
 * @phpstan-type ScriptInput array{
 *   'name': string,
 *   'description'?: string,
 *   'default'?: string,
 *   'required': bool,
 *   'secret': bool,
 * }
 * @phpstan-type Script array{
 *   'name': string,
 *   'description'?: string,
 *   'text': string,
 *   'inputs': list<ScriptInput>,
 *   'changed_at': string,
 * }
 * @phpstan-type Backup array{
 *   'id': string,
 *   'state': bool,
 *   'instance': string,
 *   'type'?: InstanceType,
 *   'group'?: string,
 *   'exists': bool,
 *   'destination': string,
 *   'schedule'?: string,
 *   'reason': 'manual'|'schedule'|'safety'|'update',
 *   'status': 'waiting'|'running'|'succeeded'|'failed',
 *   'error'?: string,
 *   'size': int,
 *   'read'?: int,
 *   'consistency'?: 'clean'|'frozen'|'crash'|'live',
 *   'warnings'?: list<string>,
 *   'export'?: BackupExport,
 *   'trial'?: BackupTrial,
 *   'created_at': string,
 *   'finished_at'?: string,
 *   'expires_at'?: string,
 *   'checked_at'?: string,
 * }
 * @phpstan-type BackupFiles array{
 *   'state': 'ready'|'unread'|'reading',
 *   'size'?: int,
 *   'read'?: int,
 *   'path': string,
 *   'items': list<BackupFile>,
 *   'total': int,
 * }
 * @phpstan-type BackupFile array{
 *   'path': string,
 *   'kind': 'file'|'directory'|'link'|'hardlink'|'other',
 *   'size'?: int,
 *   'modified_at'?: string,
 *   'target'?: string,
 * }
 * @phpstan-type BackupExport array{
 *   'database'?: DatabaseEngine,
 *   'size': int,
 *   'error'?: string,
 * }
 * @phpstan-type BackupTrial array{
 *   'status': 'running'|'succeeded'|'failed'|'skipped',
 *   'error'?: string,
 *   'notes'?: list<string>,
 *   'started_at': string,
 *   'finished_at'?: string,
 * }
 * @phpstan-type BackupList array{
 *   'items': list<Backup>,
 * }
 * @phpstan-type BackupCreate array{
 *   'destination'?: string,
 *   'mode'?: BackupMode,
 * }
 * @phpstan-type StateBackupCreate array{
 *   'destination'?: string,
 * }
 * @phpstan-type Snapshot array{
 *   'name': string,
 *   'instance': string,
 *   'status': SnapshotStatus,
 *   'auto': bool,
 *   'frozen': bool,
 *   'off': bool,
 *   'parent'?: string,
 *   'current': bool,
 *   'needed_by': list<string>,
 *   'created_at': string,
 *   'expires_at'?: string,
 * }
 * @phpstan-type SnapshotList array{
 *   'items': list<Snapshot>,
 * }
 * @phpstan-type SnapshotCreate array{
 *   'name': string,
 * }
 * @phpstan-type SnapshotRevert array{
 *   'safety'?: bool,
 *   'restart'?: bool,
 * }
 * @phpstan-type BackupRestore array{
 *   'name'?: string,
 *   'group'?: string,
 *   'safety'?: bool,
 *   'restart'?: bool,
 *   'export'?: bool,
 *   'file'?: string,
 *   'into'?: string,
 * }
 * @phpstan-type BackupDestination array{
 *   'name': string,
 *   'path': string,
 *   's3'?: S3Storage,
 *   'problem'?: string,
 *   'mount'?: string,
 *   'free'?: int,
 *   'capacity'?: int,
 *   'backups': int,
 *   'size': int,
 *   'schedules': list<string>,
 *   'notes'?: list<string>,
 *   'created_at': string,
 * }
 * @phpstan-type BackupDestinationList array{
 *   'items': list<BackupDestination>,
 *   'key_saved': bool,
 * }
 * @phpstan-type BackupDestinationCreate array{
 *   'path'?: string,
 *   's3'?: S3StorageChange,
 * }
 * @phpstan-type S3Storage array{
 *   'endpoint': string,
 *   'region': string,
 *   'bucket': string,
 *   'prefix'?: string,
 *   'upload_limit'?: int,
 * }
 * @phpstan-type S3StorageChange array{
 *   'endpoint': string,
 *   'region'?: string,
 *   'bucket': string,
 *   'prefix'?: string,
 *   'access_key'?: string,
 *   'secret_key'?: string,
 *   'upload_limit'?: int,
 * }
 * @phpstan-type BackupScan array{
 *   'found': int,
 *   'unreadable': int,
 * }
 * @phpstan-type BackupScheduleChange array{
 *   'destination'?: string,
 *   'copy_to'?: string,
 *   'all'?: bool,
 *   'except'?: list<string>,
 *   'groups'?: list<string>,
 *   'instances'?: list<string>,
 *   'state'?: bool,
 *   'time': string,
 *   'days'?: list<Weekday>,
 *   'keep'?: int,
 *   'keep_days'?: int,
 *   'mode'?: BackupMode,
 *   'paused'?: bool,
 *   'trial'?: bool,
 * }
 * @phpstan-type BackupSchedule array{
 *   'name': string,
 *   'destination': string,
 *   'copy_to'?: string,
 *   'all': bool,
 *   'except': list<string>,
 *   'groups': list<string>,
 *   'instances': list<string>,
 *   'state': bool,
 *   'time': string,
 *   'days': list<Weekday>,
 *   'keep': int,
 *   'keep_days': int,
 *   'mode'?: BackupMode,
 *   'paused': bool,
 *   'trial': bool,
 *   'problem'?: string,
 *   'last_run_at'?: string,
 *   'next_run_at'?: string,
 * }
 * @phpstan-type BackupScheduleList array{
 *   'items': list<BackupSchedule>,
 * }
 * @phpstan-type BackupKey array{
 *   'key': string,
 * }
 * @phpstan-type ScriptList array{
 *   'items': list<Script>,
 * }
 * @phpstan-type ScriptChange array{
 *   'description'?: string,
 *   'text': string,
 * }
 * @phpstan-type ScriptRun array{
 *   'number': int,
 *   'script': string,
 *   'status': 'waiting'|'running'|'succeeded'|'failed'|'skipped',
 *   'error'?: string,
 *   'started_at'?: string,
 *   'finished_at'?: string,
 * }
 * @phpstan-type ScriptRunList array{
 *   'items': list<ScriptRun>,
 * }
 * @phpstan-type RoutineSchedule array{
 *   'time': string,
 *   'every'?: int,
 *   'days'?: list<Weekday>,
 * }
 * @phpstan-type RoutineChange array{
 *   'description'?: string,
 *   'text': string,
 *   'values'?: array<string, string>|object,
 *   'instance'?: string,
 *   'image'?: string,
 *   'role'?: RoutineRole,
 *   'schedule'?: RoutineSchedule,
 *   'events'?: list<RoutineEvent>,
 *   'about'?: list<string>,
 *   'alerts'?: list<AlertKind>,
 *   'timeout'?: int,
 *   'paused'?: bool,
 * }
 * @phpstan-type Routine array{
 *   'name': string,
 *   'description'?: string,
 *   'text'?: string,
 *   'values'?: array<string, string>|object,
 *   'inputs': list<ScriptInput>,
 *   'instance'?: string,
 *   'gone'?: bool,
 *   'image'?: string,
 *   'role'?: RoutineRole,
 *   'schedule'?: RoutineSchedule,
 *   'events': list<RoutineEvent>,
 *   'about': list<string>,
 *   'alerts': list<AlertKind>,
 *   'timeout': int,
 *   'paused': bool,
 *   'next_run_at'?: string,
 *   'last'?: Execution,
 * }
 * @phpstan-type RoutineList array{
 *   'items': list<Routine>,
 * }
 * @phpstan-type Execution array{
 *   'number': int,
 *   'cause': 'demand'|'schedule'|'event',
 *   'by'?: string,
 *   'event'?: RoutineEvent,
 *   'about'?: string,
 *   'status': 'waiting'|'running'|'succeeded'|'failed'|'canceled'|'missed'|'skipped',
 *   'error'?: string,
 *   'created_at': string,
 *   'started_at'?: string,
 *   'finished_at'?: string,
 * }
 * @phpstan-type ExecutionList array{
 *   'items': list<Execution>,
 * }
 * @phpstan-type DnsAccess array{
 *   'name': string,
 *   'type': DnsProvider,
 *   'region'?: DnsRegion,
 *   'expires_at'?: string,
 *   'changed_at': string,
 *   'domains': list<string>,
 * }
 * @phpstan-type DnsAccessList array{
 *   'items': list<DnsAccess>,
 * }
 * @phpstan-type DnsAccessChange array{
 *   'type': DnsProvider,
 *   'region'?: DnsRegion,
 *   'application_key'?: string,
 *   'application_secret'?: string,
 *   'consumer_key'?: string,
 *   'token'?: string,
 *   'key_prefix'?: string,
 *   'key_secret'?: string,
 *   'access_key_id'?: string,
 *   'secret_access_key'?: string,
 *   'service_account'?: string,
 *   'tenant_id'?: string,
 *   'client_id'?: string,
 *   'client_secret'?: string,
 * }
 * @phpstan-type OpenedDomainList array{
 *   'items': list<string>,
 * }
 * @phpstan-type Domain array{
 *   'name': string,
 *   'access': string,
 *   'leads_to': LeadsTo,
 *   'addresses': list<string>,
 *   'problem'?: string,
 *   'subdomains': int,
 * }
 * @phpstan-type DomainList array{
 *   'items': list<Domain>,
 * }
 * @phpstan-type DomainChange array{
 *   'access'?: string,
 *   'leads_to'?: LeadsTo,
 * }
 * @phpstan-type DnsRecord array{
 *   'type': string,
 *   'value': string,
 * }
 * @phpstan-type Subdomain array{
 *   'host': string,
 *   'domain': string,
 *   'leads_to': LeadsTo,
 *   'inherits': bool,
 *   'asked': bool,
 *   'entrypoints': list<string>,
 *   'previews'?: list<string>,
 *   'removing'?: bool,
 *   'state': 'pending'|'online'|'failed'|'changed'|'foreign',
 *   'problem'?: string,
 *   'records': list<DnsRecord>,
 * }
 * @phpstan-type SubdomainList array{
 *   'items': list<Subdomain>,
 * }
 * @phpstan-type SubdomainChange array{
 *   'leads_to'?: LeadsTo,
 * }
 * @phpstan-type Forge array{
 *   'name': string,
 *   'type': ForgeKind,
 *   'url': string,
 *   'account'?: string,
 *   'app'?: bool,
 *   'install_url'?: string,
 *   'expires_at'?: string,
 *   'changed_at': string,
 *   'apps'?: list<string>,
 * }
 * @phpstan-type ForgeList array{
 *   'items': list<Forge>,
 * }
 * @phpstan-type MailServer array{
 *   'host': string,
 *   'port': int,
 *   'security': 'tls'|'starttls'|'none',
 *   'username'?: string,
 *   'password'?: string,
 *   'from': string,
 *   'to': list<string>,
 * }
 * @phpstan-type ChannelChange array{
 *   'type': ChannelType,
 *   'url'?: string,
 *   'secret'?: string,
 *   'chat'?: string,
 *   'mail'?: MailServer,
 *   'kinds'?: list<AlertKind>,
 *   'only_new'?: bool,
 *   'paused'?: bool,
 *   'language'?: Language,
 * }
 * @phpstan-type Channel array{
 *   'name': string,
 *   'type': ChannelType,
 *   'target': string,
 *   'signed': bool,
 *   'chat'?: string,
 *   'mail'?: MailServer,
 *   'kinds': list<AlertKind>,
 *   'only_new': bool,
 *   'paused': bool,
 *   'language': Language,
 *   'sent_at'?: string,
 *   'error'?: string,
 *   'failing_since'?: string,
 * }
 * @phpstan-type ChannelList array{
 *   'items': list<Channel>,
 * }
 * @phpstan-type ForgeChange array{
 *   'type': ForgeKind,
 *   'url'?: string,
 *   'token': string,
 * }
 * @phpstan-type Repository array{
 *   'address': string,
 *   'name': string,
 *   'description'?: string,
 *   'branch': string,
 *   'private': bool,
 *   'changed_at'?: string,
 * }
 * @phpstan-type RepositoryList array{
 *   'items': list<Repository>,
 *   'more': bool,
 * }
 * @phpstan-type GithubAppCreate array{
 *   'name': string,
 *   'organization'?: string,
 *   'page': string,
 * }
 * @phpstan-type GithubAppManifest array{
 *   'url': string,
 *   'manifest': string,
 *   'state': string,
 * }
 * @phpstan-type GithubAppFinish array{
 *   'state': string,
 *   'code': string,
 * }
 * @phpstan-type Hook array{
 *   'path': string,
 * }
 * @phpstan-type Offer array{
 *   'branch'?: string,
 *   'tag'?: string,
 *   'commit': string,
 * }
 * @phpstan-type Suggestion array{
 *   'kind': SuggestionKind,
 *   'name'?: string,
 *   'value'?: string,
 *   'before'?: string,
 *   'secret'?: bool,
 *   'file': string,
 * }
 * @phpstan-type SuggestionAnswer array{
 *   'kind': SuggestionKind,
 *   'name'?: string,
 *   'value'?: string,
 *   'secret'?: string,
 * }
 * @phpstan-type SuggestionAnswers array{
 *   'accept'?: list<SuggestionAnswer>,
 *   'ignore'?: list<SuggestionAnswer>,
 * }
 * @phpstan-type Group array{
 *   'name': string,
 *   'project': bool,
 *   'created_at': string,
 *   'description'?: string,
 *   'container_network'?: string,
 *   'vm_network'?: string,
 *   'pool'?: string,
 *   'max_vcpu'?: float|int,
 *   'max_memory'?: int,
 *   'max_disk'?: int,
 *   'max_instances'?: int,
 *   'previews'?: bool,
 *   'isolated': bool,
 *   'internet': bool,
 *   'usage': GroupUsage,
 *   'running': int,
 *   'unlimited'?: list<string>,
 *   'networks': list<GroupNetwork>,
 *   'outside'?: list<string>,
 * }
 * @phpstan-type GroupNetwork array{
 *   'name': string,
 *   'type': InstanceType,
 * }
 * @phpstan-type GroupUsage array{
 *   'vcpu': float|int,
 *   'memory': int,
 *   'disk': int,
 *   'instances': int,
 * }
 * @phpstan-type SharedSecret array{
 *   'group': string,
 *   'name': string,
 *   'description'?: string,
 *   'created_at': string,
 *   'changed_at': string,
 *   'uses': list<SharedSecretUse>,
 * }
 * @phpstan-type SharedSecretUse array{
 *   'instance'?: string,
 *   'app'?: string,
 *   'variables': list<string>,
 *   'files'?: list<string>,
 *   'stale': bool,
 * }
 * @phpstan-type SharedSecretList array{
 *   'items': list<SharedSecret>,
 * }
 * @phpstan-type SharedSecretCreate array{
 *   'name': string,
 *   'value': string,
 *   'description'?: string,
 * }
 * @phpstan-type SharedSecretChange array{
 *   'value'?: string,
 *   'description'?: string,
 * }
 * @phpstan-type SharedSecretValue array{
 *   'value': string,
 * }
 * @phpstan-type SecretRelaunch array{
 *   'instances'?: list<string>,
 *   'apps'?: list<string>,
 * }
 * @phpstan-type SecretRelaunched array{
 *   'operations': list<Operation>,
 *   'releases': list<SecretRelease>,
 * }
 * @phpstan-type SecretRelease array{
 *   'app': string,
 *   'release': Release,
 * }
 * @phpstan-type GroupList array{
 *   'items': list<Group>,
 * }
 * @phpstan-type GroupCreate array{
 *   'name': string,
 *   'description'?: string,
 *   'container_network'?: string,
 *   'vm_network'?: string,
 *   'pool'?: string,
 *   'max_vcpu'?: float|int,
 *   'max_memory'?: int,
 *   'max_disk'?: int,
 *   'max_instances'?: int,
 *   'isolated'?: bool,
 *   'internet'?: bool,
 * }
 * @phpstan-type GroupChange array{
 *   'description'?: string,
 *   'container_network'?: string,
 *   'vm_network'?: string,
 *   'pool'?: string,
 *   'max_vcpu'?: float|int,
 *   'max_memory'?: int,
 *   'max_disk'?: int,
 *   'max_instances'?: int,
 *   'isolated'?: bool,
 *   'internet'?: bool,
 * }
 * @phpstan-type GroupCopy array{
 *   'name': string,
 * }
 * @phpstan-type GroupChanged array{
 *   'group': Group,
 *   'operations': list<Operation>,
 * }
 * @phpstan-type Project array{
 *   'name': string,
 *   'description'?: string,
 *   'isolated': bool,
 *   'rights'?: Rights,
 *   'vm'?: ProjectVm,
 *   'created_at': string,
 *   'apps': list<App>,
 * }
 * @phpstan-type ProjectList array{
 *   'items': list<Project>,
 * }
 * @phpstan-type ProjectCreate array{
 *   'name': string,
 *   'description'?: string,
 *   'isolated'?: bool,
 *   'vm'?: ProjectVmCreate,
 * }
 * @phpstan-type ProjectVm array{
 *   'name': string,
 *   'state': InstanceState,
 *   'runs_vms': bool,
 * }
 * @phpstan-type ProjectVmCreate array{
 *   'vcpu'?: int,
 *   'memory'?: int,
 *   'disk'?: int,
 *   'ssh_keys'?: list<string>,
 * }
 * @phpstan-type ProjectChange array{
 *   'description'?: string,
 *   'rights'?: Rights,
 * }
 * @phpstan-type AppService array{
 *   'name': string,
 *   'instance'?: string,
 *   'state'?: InstanceState,
 *   'health'?: AppHealth,
 * }
 * @phpstan-type AppMachine array{
 *   'image'?: string,
 *   'vcpu'?: int,
 *   'memory'?: int,
 *   'disk'?: int,
 *   'data'?: int,
 *   'network'?: string,
 *   'ssh_keys'?: list<string>,
 * }
 * @phpstan-type AppMachineChange array{
 *   'image'?: string,
 *   'vcpu'?: int,
 *   'memory'?: int,
 *   'disk'?: int,
 *   'data'?: int,
 *   'network'?: string,
 *   'ssh_keys'?: list<string>,
 * }
 * @phpstan-type App array{
 *   'name': string,
 *   'project': string,
 *   'repository': string,
 *   'branch': string,
 *   'template'?: string,
 *   'line'?: string,
 *   'updates'?: list<CatalogLine>,
 *   'links'?: list<AppLink>,
 *   'used_by'?: list<string>,
 *   'forge'?: string,
 *   'trigger': Trigger,
 *   'pattern'?: string,
 *   'approve'?: bool,
 *   'paused'?: bool,
 *   'offer'?: Offer,
 *   'suggestions'?: list<Suggestion>,
 *   'looked_at'?: string,
 *   'repository_error'?: string,
 *   'compose'?: string,
 *   'service'?: string,
 *   'services'?: list<AppService>,
 *   'script'?: string,
 *   'vm'?: AppMachine,
 *   'dockerfile'?: string,
 *   'context'?: string,
 *   'target'?: string,
 *   'args'?: array<string, string>|object,
 *   'secret_names'?: list<string>,
 *   'shared_secrets'?: array<string, string>|object,
 *   'port'?: int,
 *   'keep': int,
 *   'domain'?: string,
 *   'https'?: bool,
 *   'previews'?: bool,
 *   'preview'?: PreviewOf,
 *   'created_at': string,
 *   'instance'?: string,
 *   'state'?: InstanceState,
 *   'health'?: AppHealth,
 *   'live'?: Release,
 *   'latest'?: Release,
 *   'next'?: Release,
 * }
 * @phpstan-type PreviewOf array{
 *   'app': string,
 *   'key': string,
 *   'kind': PreviewKind,
 *   'number': int,
 *   'title': string,
 *   'author'?: string,
 *   'url'?: string,
 *   'address': string,
 * }
 * @phpstan-type Previews array{
 *   'enabled': bool,
 *   'domain': string,
 *   'max': int,
 *   'days': int,
 *   'triggers': PreviewTriggers,
 *   'variables': list<string>,
 *   'missing': list<string>,
 *   'group'?: string,
 *   'error'?: string,
 *   'looked_at'?: string,
 *   'databases': list<PreviewDatabase>,
 *   'subdomain'?: Subdomain,
 *   'certificate'?: EntrypointCertificate,
 *   'items': list<PullRequest>,
 * }
 * @phpstan-type PullRequest array{
 *   'key': string,
 *   'kind': PreviewKind,
 *   'number': int,
 *   'title': string,
 *   'author'?: string,
 *   'url'?: string,
 *   'branch': string,
 *   'commit': string,
 *   'fork': bool,
 *   'manual': bool,
 *   'waiting': bool,
 *   'updated_at': string,
 *   'app'?: App,
 *   'address'?: string,
 *   'until'?: string,
 *   'reason'?: 'soon'|'fork'|'limit'|'idle'|'left'|'draft'|'label'|'manual',
 *   'problem'?: string,
 * }
 * @phpstan-type PreviewsChange array{
 *   'enabled'?: bool,
 *   'domain'?: string,
 *   'max'?: int,
 *   'days'?: int,
 *   'triggers'?: PreviewTriggersChange,
 *   'variables'?: array<string, string|null>|object,
 *   'databases'?: list<PreviewDatabaseChange>,
 * }
 * @phpstan-type PreviewTriggers array{
 *   'pulls': bool,
 *   'drafts': bool,
 *   'label': string,
 *   'branches': list<string>,
 *   'tags': string,
 *   'follow': bool,
 * }
 * @phpstan-type PreviewTriggersChange array{
 *   'pulls'?: bool,
 *   'drafts'?: bool,
 *   'label'?: string,
 *   'branches'?: list<string>,
 *   'tags'?: string,
 *   'follow'?: bool,
 * }
 * @phpstan-type PreviewStart array{
 *   'branch'?: string,
 *   'tag'?: string,
 *   'commit'?: string,
 * }
 * @phpstan-type PreviewDatabase array{
 *   'name': string,
 *   'engine': string,
 *   'mode': PreviewDatabaseMode,
 *   'from'?: string,
 *   'renew': bool,
 *   'script'?: string,
 *   'clean'?: string,
 *   'limit': int,
 * }
 * @phpstan-type PreviewDatabaseChange array{
 *   'name': string,
 *   'mode'?: PreviewDatabaseMode,
 *   'from'?: string,
 *   'renew'?: bool,
 *   'script'?: string,
 *   'clean'?: string,
 *   'limit'?: int,
 * }
 * @phpstan-type PreviewsPassword array{
 *   'password'?: string,
 * }
 * @phpstan-type AppChange array{
 *   'repository'?: string,
 *   'branch'?: string,
 *   'compose'?: string,
 *   'service'?: string,
 *   'script'?: string,
 *   'vm'?: AppMachineChange,
 *   'dockerfile'?: string,
 *   'context'?: string,
 *   'target'?: string,
 *   'args'?: array<string, string|null>|object,
 *   'secrets'?: array<string, string|null>|object,
 *   'shared_secrets'?: array<string, string|null>|object,
 *   'port'?: int,
 *   'keep'?: int,
 *   'forge'?: string,
 *   'trigger'?: Trigger,
 *   'pattern'?: string,
 *   'approve'?: bool,
 *   'paused'?: bool,
 *   'links'?: list<AppLinkCreate>,
 * }
 * @phpstan-type AppCreate array{
 *   'repository': string,
 *   'branch'?: string,
 *   'compose'?: string,
 *   'service'?: string,
 *   'script'?: string,
 *   'vm'?: AppMachineChange,
 *   'dockerfile'?: string,
 *   'context'?: string,
 *   'target'?: string,
 *   'args'?: array<string, string|null>|object,
 *   'secrets'?: array<string, string|null>|object,
 *   'shared_secrets'?: array<string, string|null>|object,
 *   'port'?: int,
 *   'keep'?: int,
 *   'forge'?: string,
 *   'trigger'?: Trigger,
 *   'pattern'?: string,
 *   'approve'?: bool,
 *   'paused'?: bool,
 *   'links'?: list<AppLinkCreate>,
 *   'name': string,
 *   'domain'?: string,
 *   'https'?: bool,
 *   'settings'?: InstanceSettings,
 * }
 * @phpstan-type DatabaseUsers array{
 *   'app': string,
 *   'project': string,
 *   'engine': 'postgresql'|'mariadb',
 *   'database': string,
 *   'users': list<DatabaseUser>,
 *   'roles': list<DatabaseUser>,
 * }
 * @phpstan-type DatabaseUser array{
 *   'name': string,
 *   'kind': 'main'|'system'|'user'|'role',
 *   'disabled': bool,
 *   'profile': DatabaseProfile,
 *   'roles': list<string>,
 *   'rights': list<DatabaseRight>,
 *   'more_rights'?: int,
 *   'owns'?: int,
 *   'owns_elsewhere'?: bool,
 *   'secret'?: string,
 *   'apps'?: list<string>,
 * }
 * @phpstan-type DatabaseRight array{
 *   'kind': 'server'|'database'|'schema'|'table'|'routine'|'member',
 *   'on'?: string,
 *   'privileges': list<string>,
 * }
 * @phpstan-type DatabaseUserCreate array{
 *   'name': string,
 *   'profile'?: DatabaseProfile,
 *   'roles'?: list<string>,
 * }
 * @phpstan-type DatabaseUserChange array{
 *   'profile'?: DatabaseProfile,
 *   'roles'?: list<string>,
 *   'disabled'?: bool,
 * }
 * @phpstan-type DatabaseRoleCreate array{
 *   'name': string,
 *   'profile': DatabaseProfile,
 * }
 * @phpstan-type DatabaseRoleChange array{
 *   'profile': DatabaseProfile,
 * }
 * @phpstan-type AppLinkCreate array{
 *   'app': string,
 *   'prefix'?: string,
 *   'user'?: string,
 * }
 * @phpstan-type AppLink array{
 *   'app': string,
 *   'prefix'?: string,
 *   'user'?: string,
 *   'variables': list<string>,
 * }
 * @phpstan-type AppUpdateStart array{
 *   'line'?: string,
 *   'destination'?: string,
 *   'without_backup'?: bool,
 * }
 * @phpstan-type AppAccess array{
 *   'url'?: string,
 *   'values': list<AccessValue>,
 *   'gives': list<AccessValue>,
 * }
 * @phpstan-type AccessValue array{
 *   'name': string,
 *   'label'?: Text,
 *   'value': string,
 *   'secret': bool,
 * }
 * @phpstan-type Text array{
 *   'en': string,
 *   'fr': string,
 * }
 * @phpstan-type Catalog array{
 *   'items': list<CatalogApp>,
 * }
 * @phpstan-type CatalogLine array{
 *   'line': string,
 *   'version': string,
 * }
 * @phpstan-type CatalogApp array{
 *   'name': string,
 *   'title': string,
 *   'summary': Text,
 *   'category': 'database'|'storage'|'tools'|'security'|'ai'|'analytics'|'automation'|'business'|'communication'|'development'|'media'|'monitoring'|'web',
 *   'website': string,
 *   'license': string,
 *   'community'?: bool,
 *   'source'?: string,
 *   'logo'?: string,
 *   'images'?: list<string>,
 *   'volumes'?: list<string>,
 *   'lines': list<CatalogLine>,
 *   'domain': 'none'|'optional'|'required',
 *   'https'?: bool,
 *   'questions': list<CatalogQuestion>,
 *   'gives': list<string>,
 *   'note'?: Text,
 * }
 * @phpstan-type CatalogQuestion array{
 *   'name': string,
 *   'label': Text,
 *   'hint'?: Text,
 *   'default'?: string,
 *   'optional'?: bool,
 *   'option': bool,
 *   'fixed'?: bool,
 * }
 * @phpstan-type Installation array{
 *   'name': string,
 *   'template': string,
 *   'line'?: string,
 *   'answers'?: array<string, string>|object,
 *   'domain'?: string,
 *   'https'?: bool,
 * }
 * @phpstan-type Deployment array{
 *   'commit'?: string,
 *   'accept'?: bool,
 * }
 * @phpstan-type Release array{
 *   'number': int,
 *   'status': ReleaseStatus,
 *   'branch'?: string,
 *   'tag'?: string,
 *   'commit'?: string,
 *   'message'?: string,
 *   'author'?: string,
 *   'committed_at'?: string,
 *   'restores'?: int,
 *   'image'?: string,
 *   'error'?: string,
 *   'missing'?: Rights,
 *   'asks_more'?: bool,
 *   'actor': Actor,
 *   'created_at': string,
 *   'started_at'?: string,
 *   'finished_at'?: string,
 * }
 * @phpstan-type ReleaseList array{
 *   'items': list<Release>,
 * }
 * @phpstan-type RepositoryCheck array{
 *   'repository': string,
 *   'forge'?: string,
 * }
 * @phpstan-type RepositoryRefs array{
 *   'default'?: string,
 *   'branches': list<string>,
 *   'tags': list<string>,
 * }
 * @phpstan-type OutlineRequest array{
 *   'repository': string,
 *   'forge'?: string,
 *   'branch'?: string,
 *   'tag'?: string,
 *   'compose'?: string,
 * }
 * @phpstan-type Outline array{
 *   'compose_files': list<string>,
 *   'dockerfiles': list<string>,
 *   'images': list<OutlineImage>,
 *   'scripts': list<OutlineScript>,
 *   'compose'?: string,
 *   'problem'?: string,
 *   'services': list<OutlineService>,
 *   'variables': list<OutlineVariable>,
 *   'needs': list<OutlineNeed>,
 *   'notes': list<OutlineNote>,
 * }
 * @phpstan-type OutlineImage array{
 *   'file': string,
 *   'problem'?: string,
 *   'args': list<OutlineArg>,
 *   'stages': list<OutlineStage>,
 *   'example'?: string,
 *   'variables': list<OutlineExample>,
 * }
 * @phpstan-type OutlineArg array{
 *   'name': string,
 *   'default'?: string,
 *   'optional': bool,
 * }
 * @phpstan-type OutlineStage array{
 *   'name'?: string,
 *   'ports': list<int>,
 *   'volumes': list<string>,
 *   'env': list<string>,
 * }
 * @phpstan-type OutlineExample array{
 *   'name': string,
 *   'default'?: string,
 *   'secret': bool,
 * }
 * @phpstan-type OutlineScript array{
 *   'file': string,
 *   'image'?: string,
 *   'vcpu'?: int,
 *   'memory'?: int,
 *   'disk'?: int,
 *   'data'?: int,
 *   'port'?: int,
 *   'problem'?: string,
 * }
 * @phpstan-type OutlineService array{
 *   'name': string,
 *   'image'?: string,
 *   'builds': bool,
 *   'ports': list<int>,
 * }
 * @phpstan-type OutlineVariable array{
 *   'name': string,
 *   'default'?: string,
 *   'required': bool,
 * }
 * @phpstan-type OutlineNeed array{
 *   'right': Right,
 *   'service': string,
 *   'what': string,
 * }
 * @phpstan-type OutlineNote array{
 *   'code': 'ignored'|'read_only'|'volume'|'one_network'|'unpublished'|'skipped'|'volume_named',
 *   'service'?: string,
 *   'what'?: string,
 * }
 * @phpstan-type ImageFetch array{
 *   'type': InstanceType,
 *   'name': string,
 * }
 * @phpstan-type AdoptionCreate array{
 *   'instances': list<AdoptionChoice>,
 *   'group'?: string,
 *   'restart'?: bool,
 * }
 * @phpstan-type AdoptionChoice array{
 *   'name': string,
 *   'type'?: InstanceType,
 *   'as'?: string,
 * }
 * @phpstan-type AdoptionPlan array{
 *   'group': string,
 *   'items': list<AdoptionItem>,
 *   'problems': list<AdoptionProblem>,
 *   'pause': int,
 *   'projects': list<ComposeProject>,
 * }
 * @phpstan-type AdoptionItem array{
 *   'name': string,
 *   'as': string,
 *   'type': InstanceType,
 *   'project'?: string,
 *   'recreated': bool,
 *   'running': bool,
 *   'pause': int,
 *   'holder'?: string,
 *   'sharers': list<string>,
 *   'volumes': list<Mount>,
 *   'owned'?: list<string>,
 *   'ports': list<Port>,
 *   'variables': int,
 *   'networks': list<string>,
 *   'image'?: string,
 *   'image_moved'?: bool,
 *   'lost'?: list<string>,
 *   'lost_count'?: int,
 *   'warning'?: string,
 * }
 * @phpstan-type AdoptionProblem array{
 *   'code': 'needs_holder'|'needs_sharer'|'used_by_virtualfleet'|'name'|'name_taken'|'group'|'swarm'|'auto_remove'|'shares_more'|'paused'|'transient',
 *   'instance': string,
 *   'other'?: string,
 *   'message': string,
 * }
 * @phpstan-type ComposeProject array{
 *   'name': string,
 *   'files': list<string>,
 *   'rest': list<string>,
 * }
 * @phpstan-type AdoptionList array{
 *   'items': list<Adoption>,
 * }
 * @phpstan-type Adoption array{
 *   'id': string,
 *   'group': string,
 *   'status': 'running'|'paused'|'done'|'undone',
 *   'undoing': bool,
 *   'can_undo': bool,
 *   'actor'?: Actor,
 *   'created_at': string,
 *   'finished_at'?: string,
 *   'items': list<AdoptionStep>,
 * }
 * @phpstan-type AdoptionStep array{
 *   'name': string,
 *   'former': string,
 *   'type': InstanceType,
 *   'recreated': bool,
 *   'status': 'waiting'|'adopting'|'adopted'|'settling'|'settled'|'releasing'|'released',
 *   'failure'?: string,
 * }
 * @phpstan-type Event array{
 *   'time': string,
 *   'kind': 'instance'|'operation'|'alert'|'settings'|'entrypoint'|'network'|'storage'|'adoption'|'project'|'group'|'domain'|'backup'|'routine'|'approval',
 *   'action': string,
 *   'instance'?: string,
 *   'type'?: InstanceType,
 *   'entrypoint'?: string,
 *   'app'?: string,
 *   'group'?: string,
 *   'routine'?: string,
 * }
 * @phpstan-type Error array{
 *   'code': 'invalid_request'|'unauthorized'|'forbidden'|'code_required'|'too_many_attempts'|'weak_password'|'last_admin'|'totp_required'|'local_only'|'approval_required'|'approval_closed'|'cross_origin'|'read_only'|'not_found'|'name_taken'|'ambiguous_name'|'operation_in_progress'|'engine_unavailable'|'port_in_use'|'domain_in_use'|'local_state'|'restart_needed'|'protected'|'in_use'|'range_in_use'|'outdated'|'old_connection'|'no_space'|'quota_exceeded'|'guest_agent'|'internal',
 *   'message': string,
 *   'details'?: array<string, string>|object,
 * }
 * @phpstan-type TranslateFirewallResult array{
 *   'config': FirewallConfig,
 *   'lost': list<string>,
 * }
 * @phpstan-type GetFirewallLogResult array{
 *   'items': list<FirewallEntry>,
 * }
 * @phpstan-type AcceptRiskBody array{
 *   'reason': string,
 * }
 */
final class Client extends Core
{
    /**
     * Tell what the login page needs.
     *
     * @return Access
     */
    public function getAccess(): array
    {
        return $this->json('GET', '/access');
    }

    /**
     * Tell who the caller is, and what they may do.
     *
     * @return Session
     */
    public function getSession(): array
    {
        return $this->json('GET', '/session');
    }

    /**
     * List the accounts.
     *
     * @return AccountList
     */
    public function listAccounts(): array
    {
        return $this->json('GET', '/accounts');
    }

    /**
     * Invite someone.
     *
     * The person chooses their password themselves, with the invitation.
     *
     * @param AccountCreate $body
     * @return Invitation
     */
    public function createAccount(array $body): array
    {
        return $this->json('POST', '/accounts', body: $body);
    }

    /**
     * Tell what createAccount would do, changing nothing.
     *
     * @param AccountCreate $body
     * @return Plan
     */
    public function planCreateAccount(array $body): array
    {
        return $this->json('POST', '/accounts', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Change the role of an account.
     *
     * It applies at once, even to the consoles that are open.
     *
     * @param AccountChange $body
     * @return Account
     */
    public function changeAccount(string $name, array $body): array
    {
        return $this->json('PATCH', '/accounts/' . self::segment($name), body: $body);
    }

    /**
     * Tell what changeAccount would do, changing nothing.
     *
     * @param AccountChange $body
     * @return Plan
     */
    public function planChangeAccount(string $name, array $body): array
    {
        return $this->json('PATCH', '/accounts/' . self::segment($name), body: $body, query: ['dry_run' => true]);
    }

    /** Remove an account, its sessions and its API tokens. */
    public function deleteAccount(string $name): void
    {
        $this->json('DELETE', '/accounts/' . self::segment($name));
    }

    /**
     * Tell what deleteAccount would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteAccount(string $name): array
    {
        return $this->json('DELETE', '/accounts/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * Give an account a new invitation.
     *
     * For an invitation that expired, a forgotten password or a lost phone.
     * The account works as before until the invitation is accepted.
     *
     * @return Invitation
     */
    public function inviteAgain(string $name): array
    {
        return $this->json('POST', '/accounts/' . self::segment($name) . '/invitation');
    }

    /**
     * Tell what inviteAgain would do, changing nothing.
     *
     * @return Plan
     */
    public function planInviteAgain(string $name): array
    {
        return $this->json('POST', '/accounts/' . self::segment($name) . '/invitation', query: ['dry_run' => true]);
    }

    /**
     * List the API tokens.
     *
     * @return TokenList
     */
    public function listTokens(): array
    {
        return $this->json('GET', '/tokens');
    }

    /**
     * Create an API token.
     *
     * It belongs to the account that creates it: it never has more rights than
     * this account, and goes away with it.
     *
     * @param TokenCreate $body
     * @return TokenCreated
     */
    public function createToken(array $body): array
    {
        return $this->json('POST', '/tokens', body: $body);
    }

    /**
     * Tell what createToken would do, changing nothing.
     *
     * @param TokenCreate $body
     * @return Plan
     */
    public function planCreateToken(array $body): array
    {
        return $this->json('POST', '/tokens', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Revoke an API token.
     *
     * It stops working at once, even for the streams that are open.
     */
    public function deleteToken(string $name): void
    {
        $this->json('DELETE', '/tokens/' . self::segment($name));
    }

    /**
     * Tell what deleteToken would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteToken(string $name): array
    {
        return $this->json('DELETE', '/tokens/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * List what the AI agents ask for.
     *
     * An agent only sees what it asked for itself, and needs no role for it. Who
     * is not an agent must be an administrator. What ended is kept for 30 days.
     *
     * @param ApprovalStatus|null $status
     * @return ApprovalList
     */
    public function listApprovals(?string $status = null): array
    {
        return $this->json('GET', '/approvals', query: ['status' => $status]);
    }

    /**
     * Show what an AI agent asks for.
     *
     * @param int|null $wait Seconds to wait for an answer, if there is none yet.
     * @return Approval
     */
    public function getApproval(string $id, ?int $wait = null): array
    {
        return $this->json('GET', '/approvals/' . self::segment($id), query: ['wait' => $wait]);
    }

    /**
     * Let an AI agent do what it asks for.
     *
     * It is done at once, one time, in the name of the agent. `status` says how it
     * went: `outdated` when the plan is no longer the one that was shown, and then
     * nothing was done. Only for a person: no token can do it.
     *
     * @return Approval
     */
    public function acceptApproval(string $id): array
    {
        return $this->json('POST', '/approvals/' . self::segment($id) . '/accept');
    }

    /**
     * Refuse what an AI agent asks for.
     *
     * @param ApprovalRefusal|null $body
     * @return Approval
     */
    public function refuseApproval(string $id, ?array $body = null): array
    {
        return $this->json('POST', '/approvals/' . self::segment($id) . '/refuse', body: $body);
    }

    /**
     * Tell who did what.
     *
     * Every request that changes something, every console, every login, and
     * every request that a role does not allow. Entries are never modified, and
     * are kept for a year.
     *
     * @param string|null $q Only the entries that hold this text.
     * @param list<string>|null $action With `q`, also the entries with one of these actions. Alone, only them.
     * @param string|null $actor Only what this actor did, by its name.
     * @param ActorKind|null $actorKind
     * @param AuditResult|null $result
     * @param int|null $before Only the entries older than this one: the `next` of the previous page.
     * @param int|null $limit
     * @return AuditList
     */
    public function listAudit(?string $q = null, ?array $action = null, ?string $actor = null, ?string $actorKind = null, ?string $result = null, ?int $before = null, ?int $limit = null): array
    {
        return $this->json('GET', '/audit', query: ['q' => $q, 'action' => $action, 'actor' => $actor, 'actor_kind' => $actorKind, 'result' => $result, 'before' => $before, 'limit' => $limit]);
    }

    /**
     * Describe the node and its engines.
     *
     * @return Node
     */
    public function getNode(): array
    {
        return $this->json('GET', '/node');
    }

    /**
     * Tell what the node and its instances use now.
     *
     * The load is measured every 15 seconds. This gives the latest measure.
     *
     * @return Load
     */
    public function getLoad(): array
    {
        return $this->json('GET', '/load');
    }

    /**
     * Tell what the node used.
     *
     * @param HistoryPeriod|null $period How far back to go. The further, the fewer the details: a point every 15 seconds, 5 minutes, 2 hours or day.
     * @param string|null $until End of the period, now by default.
     * @return History
     */
    public function getNodeHistory(?string $period = null, ?string $until = null): array
    {
        return $this->json('GET', '/node/history', query: ['period' => $period, 'until' => $until]);
    }

    /**
     * Tell how a storage filled up.
     *
     * @param string $name As the load names it, such as `/`.
     * @param HistoryPeriod|null $period How far back to go. The further, the fewer the details: a point every 15 seconds, 5 minutes, 2 hours or day.
     * @param string|null $until End of the period, now by default.
     * @return History
     */
    public function getStorageHistory(string $name, ?string $period = null, ?string $until = null): array
    {
        return $this->json('GET', '/storage/history', query: ['name' => $name, 'period' => $period, 'until' => $until]);
    }

    /**
     * List instances, managed or not.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param string|null $group
     * @param Ownership|null $ownership
     * @return InstanceList
     */
    public function listInstances(?string $type = null, ?string $group = null, ?string $ownership = null): array
    {
        return $this->json('GET', '/instances', query: ['type' => $type, 'group' => $group, 'ownership' => $ownership]);
    }

    /**
     * Create an instance and start it.
     *
     * @param InstanceCreate $body
     * @return Operation
     */
    public function createInstance(array $body): array
    {
        return $this->json('POST', '/instances', body: $body);
    }

    /**
     * Tell what createInstance would do, changing nothing.
     *
     * @param InstanceCreate $body
     * @return Plan
     */
    public function planCreateInstance(array $body): array
    {
        return $this->json('POST', '/instances', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Describe one instance.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @return InstanceDetail
     */
    public function getInstance(string $name, ?string $type = null): array
    {
        return $this->json('GET', '/instances/' . self::segment($name), query: ['type' => $type]);
    }

    /**
     * Delete a managed instance.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param bool|null $keepVolumes Keep the disks of a VM, or the volumes created for a container.
     * @param bool|null $forget Only delete it from the state of VirtualFleet. For an instance inside another one, whose engine does not answer and may never do again.
     * @return Operation
     */
    public function deleteInstance(string $name, ?string $type = null, ?bool $keepVolumes = null, ?bool $forget = null): array
    {
        return $this->json('DELETE', '/instances/' . self::segment($name), query: ['type' => $type, 'keep_volumes' => $keepVolumes, 'forget' => $forget]);
    }

    /**
     * Tell what deleteInstance would do, changing nothing.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param bool|null $keepVolumes Keep the disks of a VM, or the volumes created for a container.
     * @param bool|null $forget Only delete it from the state of VirtualFleet. For an instance inside another one, whose engine does not answer and may never do again.
     * @return Plan
     */
    public function planDeleteInstance(string $name, ?string $type = null, ?bool $keepVolumes = null, ?bool $forget = null): array
    {
        return $this->json('DELETE', '/instances/' . self::segment($name), query: ['dry_run' => true, 'type' => $type, 'keep_volumes' => $keepVolumes, 'forget' => $forget]);
    }

    /**
     * Change the settings of a managed instance.
     *
     * @param InstanceChange $body
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param bool|null $restart Restart it if that is what it takes. Otherwise, a VM keeps its current settings until it starts again, and the change of a running container that must be recreated is refused.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Operation
     */
    public function changeInstance(string $name, array $body, ?string $type = null, ?bool $restart = null, ?int $timeout = null): array
    {
        return $this->json('PATCH', '/instances/' . self::segment($name), body: $body, query: ['type' => $type, 'restart' => $restart, 'timeout' => $timeout]);
    }

    /**
     * Tell what changeInstance would do, changing nothing.
     *
     * @param InstanceChange $body
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param bool|null $restart Restart it if that is what it takes. Otherwise, a VM keeps its current settings until it starts again, and the change of a running container that must be recreated is refused.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Plan
     */
    public function planChangeInstance(string $name, array $body, ?string $type = null, ?bool $restart = null, ?int $timeout = null): array
    {
        return $this->json('PATCH', '/instances/' . self::segment($name), body: $body, query: ['dry_run' => true, 'type' => $type, 'restart' => $restart, 'timeout' => $timeout]);
    }

    /**
     * Create an independent copy of a stopped instance, and start it.
     *
     * @param InstanceClone $body
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @return Operation
     */
    public function cloneInstance(string $name, array $body, ?string $type = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/clone', body: $body, query: ['type' => $type]);
    }

    /**
     * Tell what cloneInstance would do, changing nothing.
     *
     * @param InstanceClone $body
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @return Plan
     */
    public function planCloneInstance(string $name, array $body, ?string $type = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/clone', body: $body, query: ['dry_run' => true, 'type' => $type]);
    }

    /**
     * Accept what changed outside VirtualFleet, or restore what was asked.
     *
     * @param DriftChoice $body
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @return Operation|null
     */
    public function resolveDrift(string $name, array $body, ?string $type = null): ?array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/drift', body: $body, query: ['type' => $type]);
    }

    /**
     * Tell what resolveDrift would do, changing nothing.
     *
     * @param DriftChoice $body
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @return Plan
     */
    public function planResolveDrift(string $name, array $body, ?string $type = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/drift', body: $body, query: ['dry_run' => true, 'type' => $type]);
    }

    /**
     * Start a managed instance.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @return Operation
     */
    public function startInstance(string $name, ?string $type = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/start', query: ['type' => $type]);
    }

    /**
     * Tell what startInstance would do, changing nothing.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @return Plan
     */
    public function planStartInstance(string $name, ?string $type = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/start', query: ['dry_run' => true, 'type' => $type]);
    }

    /**
     * Stop a managed instance, by force after a delay.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Operation
     */
    public function stopInstance(string $name, ?string $type = null, ?int $timeout = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/stop', query: ['type' => $type, 'timeout' => $timeout]);
    }

    /**
     * Tell what stopInstance would do, changing nothing.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Plan
     */
    public function planStopInstance(string $name, ?string $type = null, ?int $timeout = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/stop', query: ['dry_run' => true, 'type' => $type, 'timeout' => $timeout]);
    }

    /**
     * Stop then start a managed instance.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Operation
     */
    public function restartInstance(string $name, ?string $type = null, ?int $timeout = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/restart', query: ['type' => $type, 'timeout' => $timeout]);
    }

    /**
     * Tell what restartInstance would do, changing nothing.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Plan
     */
    public function planRestartInstance(string $name, ?string $type = null, ?int $timeout = null): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/restart', query: ['dry_run' => true, 'type' => $type, 'timeout' => $timeout]);
    }

    /**
     * Give the script that prepares a VM to run instances.
     *
     * A VM created with `inside` does this by itself on its first boot. One that
     * got it later must run the script once, as root. It installs the engines
     * that are missing, and gives this node alone access to them, without the
     * network.
     */
    public function getSetupScript(string $name): string
    {
        return $this->text('GET', '/instances/' . self::segment($name) . '/setup');
    }

    /**
     * Tell what an instance used.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param HistoryPeriod|null $period How far back to go. The further, the fewer the details: a point every 15 seconds, 5 minutes, 2 hours or day.
     * @param string|null $until End of the period, now by default.
     * @return History
     */
    public function getInstanceHistory(string $name, ?string $type = null, ?string $period = null, ?string $until = null): array
    {
        return $this->json('GET', '/instances/' . self::segment($name) . '/history', query: ['type' => $type, 'period' => $period, 'until' => $until]);
    }

    /**
     * Read what a container wrote, or what the serial console of a VM showed.
     *
     * The serial console of a VM is recorded from the first time VirtualFleet starts
     * it. Its lines have no time.
     *
     * Answers with the latest lines. With `follow`, answers with a server-sent
     * event stream instead: each `log` event holds a LogLine, and the stream
     * goes on through the restarts, until the instance is deleted. A client
     * that connects again with the `Last-Event-ID` it got last receives the
     * lines it has missed.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param int|null $tail How many of the latest lines to start with.
     * @return LogList
     */
    public function getLogs(string $name, ?string $type = null, ?int $tail = null): array
    {
        return $this->json('GET', '/instances/' . self::segment($name) . '/logs', query: ['type' => $type, 'tail' => $tail]);
    }

    /**
     * Read the same lines as getLogs, then the next ones as they come.
     *
     * @param InstanceType|null $type Needed only when an external VM and an external container share a name.
     * @param int|null $tail How many of the latest lines to start with.
     * @return \Generator<int, LogLine, void, void>
     */
    public function followLogs(string $name, ?string $type = null, ?int $tail = null): \Generator
    {
        return $this->stream('GET', '/instances/' . self::segment($name) . '/logs', query: ['follow' => true, 'type' => $type, 'tail' => $tail]);
    }

    /**
     * Tell how many replicas a container has, and why.
     *
     * @return Scaling
     */
    public function getScaling(string $name): array
    {
        return $this->json('GET', '/instances/' . self::segment($name) . '/scaling');
    }

    /**
     * Choose a number of replicas, or the rules that decide of it.
     *
     * A replica has the image, the settings and the volumes of its origin, but
     * no published port: its traffic comes through an entrypoint. A container
     * that writes on a volume is refused with `local_state`, unless `force`.
     *
     * @param ScalingChange $body
     * @return ScalingStarted
     */
    public function scale(string $name, array $body): array
    {
        return $this->json('PUT', '/instances/' . self::segment($name) . '/scaling', body: $body);
    }

    /**
     * Tell what scale would do, changing nothing.
     *
     * @param ScalingChange $body
     * @return Plan
     */
    public function planScale(string $name, array $body): array
    {
        return $this->json('PUT', '/instances/' . self::segment($name) . '/scaling', body: $body, query: ['dry_run' => true]);
    }

    /**
     * List the entrypoints with their traffic.
     *
     * @return EntrypointList
     */
    public function listEntrypoints(): array
    {
        return $this->json('GET', '/entrypoints');
    }

    /**
     * Open an entrypoint.
     *
     * Several HTTP or HTTPS entrypoints may share a port, each for its own
     * domain. An automatic certificate means accepting the terms of the
     * authority.
     *
     * @param EntrypointCreate $body
     * @return Entrypoint
     */
    public function createEntrypoint(array $body): array
    {
        return $this->json('POST', '/entrypoints', body: $body);
    }

    /**
     * Tell what createEntrypoint would do, changing nothing.
     *
     * @param EntrypointCreate $body
     * @return Plan
     */
    public function planCreateEntrypoint(array $body): array
    {
        return $this->json('POST', '/entrypoints', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Try what an entrypoint needs, changing nothing.
     *
     * @param EntrypointChange $body
     * @param string|null $entrypoint The entrypoint that would change. Absent for a new one.
     * @return CheckList
     */
    public function checkEntrypoint(array $body, ?string $entrypoint = null): array
    {
        return $this->json('POST', '/entrypoints/check', body: $body, query: ['entrypoint' => $entrypoint]);
    }

    /**
     * Describe one entrypoint.
     *
     * @return Entrypoint
     */
    public function getEntrypoint(string $name): array
    {
        return $this->json('GET', '/entrypoints/' . self::segment($name));
    }

    /**
     * Change some of an entrypoint.
     *
     * The requests in progress go on.
     *
     * @param EntrypointChange $body
     * @return Entrypoint
     */
    public function changeEntrypoint(string $name, array $body): array
    {
        return $this->json('PATCH', '/entrypoints/' . self::segment($name), body: $body);
    }

    /**
     * Tell what changeEntrypoint would do, changing nothing.
     *
     * @param EntrypointChange $body
     * @return Plan
     */
    public function planChangeEntrypoint(string $name, array $body): array
    {
        return $this->json('PATCH', '/entrypoints/' . self::segment($name), body: $body, query: ['dry_run' => true]);
    }

    /**
     * Close an entrypoint.
     *
     * The instances stay.
     */
    public function deleteEntrypoint(string $name): void
    {
        $this->json('DELETE', '/entrypoints/' . self::segment($name));
    }

    /**
     * Tell what deleteEntrypoint would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteEntrypoint(string $name): array
    {
        return $this->json('DELETE', '/entrypoints/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * Ask at once for a new automatic certificate.
     *
     * VirtualFleet does it alone when a third of the validity is left, and tries again after a failure.
     *
     * @return Entrypoint
     */
    public function renewCertificate(string $name): array
    {
        return $this->json('POST', '/entrypoints/' . self::segment($name) . '/certificate');
    }

    /**
     * Tell what traffic an entrypoint had.
     *
     * @param HistoryPeriod|null $period How far back to go. The further, the fewer the details: a point every 15 seconds, 5 minutes, 2 hours or day.
     * @param string|null $until End of the period, now by default.
     * @return History
     */
    public function getEntrypointHistory(string $name, ?string $period = null, ?string $until = null): array
    {
        return $this->json('GET', '/entrypoints/' . self::segment($name) . '/history', query: ['period' => $period, 'until' => $until]);
    }

    /**
     * Tell who visited an entrypoint.
     *
     * Only what was counted while `visits` was on. The address of a visitor is never
     * kept: a fingerprint stands for it, which means nothing on another entrypoint.
     *
     * @param VisitSpan|null $period The last days, today included, in the time zone of the node.
     * @return Visits
     */
    public function getEntrypointVisits(string $name, ?string $period = null): array
    {
        return $this->json('GET', '/entrypoints/' . self::segment($name) . '/visits', query: ['period' => $period]);
    }

    /**
     * Forget every visitor of an entrypoint.
     *
     * Nothing gives them back. The fingerprints then change.
     */
    public function eraseEntrypointVisits(string $name): void
    {
        $this->json('DELETE', '/entrypoints/' . self::segment($name) . '/visits');
    }

    /**
     * Tell what eraseEntrypointVisits would do, changing nothing.
     *
     * @return Plan
     */
    public function planEraseEntrypointVisits(string $name): array
    {
        return $this->json('DELETE', '/entrypoints/' . self::segment($name) . '/visits', query: ['dry_run' => true]);
    }

    /**
     * Tell which pages a visitor saw, in order.
     *
     * @param VisitSpan|null $period The last days, today included, in the time zone of the node.
     * @return VisitTrail
     */
    public function getEntrypointVisitor(string $name, string $visitor, ?string $period = null): array
    {
        return $this->json('GET', '/entrypoints/' . self::segment($name) . '/visits/' . self::segment($visitor), query: ['period' => $period]);
    }

    /**
     * Send nothing more to an instance.
     *
     * It finishes the requests it has. The instance goes on running.
     *
     * @return Entrypoint
     */
    public function pauseInstance(string $name, string $instance): array
    {
        return $this->json('PUT', '/entrypoints/' . self::segment($name) . '/instances/' . self::segment($instance) . '/paused');
    }

    /**
     * Send requests to an instance again.
     *
     * @return Entrypoint
     */
    public function resumeInstance(string $name, string $instance): array
    {
        return $this->json('DELETE', '/entrypoints/' . self::segment($name) . '/instances/' . self::segment($instance) . '/paused');
    }

    /**
     * List the latest operations on every instance.
     *
     * @param int|null $limit
     * @return OperationList
     */
    public function listOperations(?int $limit = null): array
    {
        return $this->json('GET', '/operations', query: ['limit' => $limit]);
    }

    /**
     * Follow an operation.
     *
     * @param int|null $wait Wait up to this many seconds for the operation to end.
     * @return Operation
     */
    public function getOperation(string $id, ?int $wait = null): array
    {
        return $this->json('GET', '/operations/' . self::segment($id), query: ['wait' => $wait]);
    }

    /**
     * Tell what adopting instances would do, changing nothing.
     *
     * @param AdoptionCreate $body
     * @return AdoptionPlan
     */
    public function checkAdoption(array $body): array
    {
        return $this->json('POST', '/adoptions/check', body: $body);
    }

    /**
     * List the latest adoptions.
     *
     * @return AdoptionList
     */
    public function listAdoptions(): array
    {
        return $this->json('GET', '/adoptions');
    }

    /**
     * Take over instances that VirtualFleet did not create.
     *
     * Docker cannot mark a container that exists: an identical one takes its
     * place, with the same volumes. The old ones stay on the node, stopped,
     * until every new one works. A VM is marked while it runs.
     *
     * @param AdoptionCreate $body
     * @return Adoption
     */
    public function adoptInstances(array $body): array
    {
        return $this->json('POST', '/adoptions', body: $body);
    }

    /**
     * Follow an adoption.
     *
     * @return Adoption
     */
    public function getAdoption(string $id): array
    {
        return $this->json('GET', '/adoptions/' . self::segment($id));
    }

    /**
     * Try again the step that failed.
     *
     * @return Adoption
     */
    public function retryAdoption(string $id): array
    {
        return $this->json('POST', '/adoptions/' . self::segment($id) . '/retry');
    }

    /**
     * Put every instance back as it was.
     *
     * Possible until the old containers are deleted, once everything works.
     *
     * @return Adoption
     */
    public function undoAdoption(string $id): array
    {
        return $this->json('POST', '/adoptions/' . self::segment($id) . '/undo');
    }

    /**
     * List the networks of every engine.
     *
     * @return NetworkList
     */
    public function listNetworks(): array
    {
        return $this->json('GET', '/networks');
    }

    /**
     * Create a network for VMs or for containers.
     *
     * The configuration of the node itself does not change: a bridge on the
     * local network shares a card of the node, or uses a bridge it already has.
     *
     * @param NetworkCreate $body
     * @return Network
     */
    public function createNetwork(array $body): array
    {
        return $this->json('POST', '/networks', body: $body);
    }

    /**
     * Tell what createNetwork would do, changing nothing.
     *
     * @param NetworkCreate $body
     * @return Plan
     */
    public function planCreateNetwork(array $body): array
    {
        return $this->json('POST', '/networks', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Delete a network that no instance uses.
     *
     * @param InstanceType|null $type Needed only when Docker and libvirt both have a network with this name.
     */
    public function deleteNetwork(string $name, ?string $type = null): void
    {
        $this->json('DELETE', '/networks/' . self::segment($name), query: ['type' => $type]);
    }

    /**
     * Tell what deleteNetwork would do, changing nothing.
     *
     * @param InstanceType|null $type Needed only when Docker and libvirt both have a network with this name.
     * @return Plan
     */
    public function planDeleteNetwork(string $name, ?string $type = null): array
    {
        return $this->json('DELETE', '/networks/' . self::segment($name), query: ['dry_run' => true, 'type' => $type]);
    }

    /**
     * Read the firewall of the node.
     *
     * It is the one that protects the node itself and the ports that containers publish,
     * held by UFW or by nftables. `others` are the rules of other programs, such as
     * Docker, libvirt or fail2ban: they still apply, and VirtualFleet never changes
     * them. Neither an API token nor the script of a routine can read it.
     *
     * @return Firewall
     */
    public function getFirewall(): array
    {
        return $this->json('GET', '/firewall');
    }

    /**
     * Try another firewall.
     *
     * For an administrator who is logged in with their account, who gives their password
     * again, and a code if their account has the double authentication, or for the socket
     * of the node. The whole configuration replaces the one of `revision`: `outdated`
     * means that the rules changed in the meantime.
     *
     * The change applies at once, for 2 minutes only. Without `POST /firewall/keep`
     * through a new connection, the node undoes it, even if VirtualFleet or the node
     * itself stops.
     *
     * @param FirewallChange $body
     * @return Firewall
     */
    public function changeFirewall(array $body): array
    {
        return $this->json('PUT', '/firewall', body: $body);
    }

    /**
     * Tell what another firewall would close.
     *
     * It changes nothing, and refuses what `PUT /firewall` would refuse. It needs no password.
     *
     * @param FirewallChange $body
     * @return FirewallPlan
     */
    public function checkFirewall(array $body): array
    {
        return $this->json('POST', '/firewall/check', body: $body);
    }

    /**
     * Keep the change that is tried.
     *
     * Only through a connection that opened after the change: what was open before shows
     * nothing, since a firewall does not stop it. Else the answer is `old_connection`, and
     * the server closes this one: ask again. Through the socket of the node, it takes a
     * session that opened after the change.
     *
     * @param FirewallAnswer $body
     * @return Firewall
     */
    public function keepFirewall(array $body): array
    {
        return $this->json('POST', '/firewall/keep', body: $body);
    }

    /**
     * Undo the change that is tried.
     *
     * @param FirewallAnswer $body
     * @return Firewall
     */
    public function undoFirewall(array $body): array
    {
        return $this->json('POST', '/firewall/undo', body: $body);
    }

    /**
     * Tell what another program would take of the firewall.
     *
     * It changes nothing. Send `config` to `PUT /firewall` to go on.
     *
     * @param string $driver
     * @return TranslateFirewallResult
     */
    public function translateFirewall(string $driver): array
    {
        return $this->json('GET', '/firewall/translation', query: ['driver' => $driver]);
    }

    /**
     * Read what the firewall wrote in the journal of the node.
     *
     * @return GetFirewallLogResult
     */
    public function getFirewallLog(): array
    {
        return $this->json('GET', '/firewall/log');
    }

    /**
     * List the bridges that VirtualFleet made on the node.
     *
     * @return BridgeList
     */
    public function listBridges(): array
    {
        return $this->json('GET', '/bridges');
    }

    /**
     * Put a network card of the node in a bridge.
     *
     * The bridge takes the addresses of the card, so that the node and the VMs of the
     * local network reach each other. The network of the node stops for a few
     * seconds. The change is then a trial: it is undone after two minutes unless
     * someone keeps it, and if the node starts again.
     *
     * @param BridgeCreate $body
     * @return BridgeList
     */
    public function createBridge(array $body): array
    {
        return $this->json('POST', '/bridges', body: $body);
    }

    /**
     * Tell what createBridge would do, changing nothing.
     *
     * @param BridgeCreate $body
     * @return Plan
     */
    public function planCreateBridge(array $body): array
    {
        return $this->json('POST', '/bridges', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Give the addresses of a bridge back to its card.
     *
     * It is a trial too, as for `createBridge`.
     *
     * @return BridgeList
     */
    public function deleteBridge(string $name): array
    {
        return $this->json('DELETE', '/bridges/' . self::segment($name));
    }

    /**
     * Tell what deleteBridge would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteBridge(string $name): array
    {
        return $this->json('DELETE', '/bridges/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * Keep a change of the network.
     *
     * The request proves that the node still answers. It must come from the network that has to reach it.
     *
     * @return BridgeList
     */
    public function keepBridge(string $name): array
    {
        return $this->json('POST', '/bridges/' . self::segment($name) . '/keep');
    }

    /**
     * Undo a change of the network without waiting.
     *
     * @return BridgeList
     */
    public function undoBridge(string $name): array
    {
        return $this->json('POST', '/bridges/' . self::segment($name) . '/undo');
    }

    /**
     * List container volumes and VM disks.
     *
     * @return VolumeList
     */
    public function listVolumes(): array
    {
        return $this->json('GET', '/volumes');
    }

    /**
     * Make a container volume that several instances can use, and that stays after them.
     *
     * @param VolumeCreate $body
     * @return Volume
     */
    public function createVolume(array $body): array
    {
        return $this->json('POST', '/volumes', body: $body);
    }

    /**
     * Tell what createVolume would do, changing nothing.
     *
     * @param VolumeCreate $body
     * @return Plan
     */
    public function planCreateVolume(array $body): array
    {
        return $this->json('POST', '/volumes', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Delete a volume that no instance uses, with what it holds unless its files are in a pool of containers.
     *
     * @param string|null $pool The storage pool of a VM disk. Optional for a container volume.
     */
    public function deleteVolume(string $name, ?string $pool = null): void
    {
        $this->json('DELETE', '/volumes/' . self::segment($name), query: ['pool' => $pool]);
    }

    /**
     * Tell what deleteVolume would do, changing nothing.
     *
     * @param string|null $pool The storage pool of a VM disk. Optional for a container volume.
     * @return Plan
     */
    public function planDeleteVolume(string $name, ?string $pool = null): array
    {
        return $this->json('DELETE', '/volumes/' . self::segment($name), query: ['dry_run' => true, 'pool' => $pool]);
    }

    /**
     * List the storage pools for VM disks.
     *
     * @return PoolList
     */
    public function listPools(): array
    {
        return $this->json('GET', '/pools');
    }

    /**
     * Keep VM disks in another directory of the node.
     *
     * @param PoolCreate $body
     * @return Pool
     */
    public function createPool(array $body): array
    {
        return $this->json('POST', '/pools', body: $body);
    }

    /**
     * Tell what createPool would do, changing nothing.
     *
     * @param PoolCreate $body
     * @return Plan
     */
    public function planCreatePool(array $body): array
    {
        return $this->json('POST', '/pools', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Forget an empty storage pool.
     *
     * Its directory stays.
     */
    public function deletePool(string $name): void
    {
        $this->json('DELETE', '/pools/' . self::segment($name));
    }

    /**
     * Tell what deletePool would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeletePool(string $name): array
    {
        return $this->json('DELETE', '/pools/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * List the images that the node keeps.
     *
     * @return StoredImageList
     */
    public function listStoredImages(): array
    {
        return $this->json('GET', '/stored-images');
    }

    /**
     * Download the latest version of an image.
     *
     * The download goes on in the background: the list of images shows it. The
     * instances that exist keep the version they have.
     *
     * @param ImageFetch $body
     */
    public function fetchImage(array $body): void
    {
        $this->json('POST', '/stored-images', body: $body);
    }

    /**
     * Delete an image that no instance uses.
     *
     * @param InstanceType $type
     * @param string $id The one that the list gives.
     */
    public function deleteImage(string $type, string $id): void
    {
        $this->json('DELETE', '/stored-images', query: ['type' => $type, 'id' => $id]);
    }

    /**
     * Tell what deleteImage would do, changing nothing.
     *
     * @param InstanceType $type
     * @param string $id The one that the list gives.
     * @return Plan
     */
    public function planDeleteImage(string $type, string $id): array
    {
        return $this->json('DELETE', '/stored-images', query: ['dry_run' => true, 'type' => $type, 'id' => $id]);
    }

    /**
     * Replace the containers that do not run the latest version of an image.
     *
     * Downloads the latest version, then replaces each of these containers by
     * another one, made from it, with the same settings and volumes. The files
     * outside its volumes are lost. The old container comes back if the new one
     * does not start. Containers that are told never to download their image
     * are left alone. Only the containers of the node are concerned.
     *
     * @param ImageRenewal $body
     * @return OperationList
     */
    public function updateImage(array $body): array
    {
        return $this->json('POST', '/stored-images/update', body: $body);
    }

    /**
     * Tell what updateImage would do, changing nothing.
     *
     * @param ImageRenewal $body
     * @return Plan
     */
    public function planUpdateImage(array $body): array
    {
        return $this->json('POST', '/stored-images/update', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Delete the old versions of images that no instance uses.
     *
     * Those whose `update` is `old`. An image that was built here is one of them
     * once another build took its name.
     */
    public function deleteOldImages(): void
    {
        $this->json('DELETE', '/stored-images/old');
    }

    /**
     * Tell what deleteOldImages would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteOldImages(): array
    {
        return $this->json('DELETE', '/stored-images/old', query: ['dry_run' => true]);
    }

    /**
     * Tell the room that the cache of the builds takes.
     *
     * Docker keeps the result of each step of a build, for the next ones to go
     * faster. The node comes first, then the VM of each project that has one.
     *
     * @return BuildCacheList
     */
    public function listBuildCache(): array
    {
        return $this->json('GET', '/build-cache');
    }

    /**
     * Clear the cache of the builds.
     *
     * Only what the builds of VirtualFleet left, unless `all` is true. The next
     * builds take longer. The images and the versions online stay. It is refused
     * while a version is being built.
     *
     * @param string|null $project The one whose VM to clear, or nothing for the node.
     * @param bool|null $all Also what was built without VirtualFleet, or before it kept track of the cache.
     */
    public function clearBuildCache(?string $project = null, ?bool $all = null): void
    {
        $this->json('DELETE', '/build-cache', query: ['project' => $project, 'all' => $all]);
    }

    /**
     * Tell what clearBuildCache would do, changing nothing.
     *
     * @param string|null $project The one whose VM to clear, or nothing for the node.
     * @param bool|null $all Also what was built without VirtualFleet, or before it kept track of the cache.
     * @return Plan
     */
    public function planClearBuildCache(?string $project = null, ?bool $all = null): array
    {
        return $this->json('DELETE', '/build-cache', query: ['dry_run' => true, 'project' => $project, 'all' => $all]);
    }

    /**
     * List the accounts of the registries of images.
     *
     * Their passwords never come out.
     *
     * @return RegistryList
     */
    public function listRegistries(): array
    {
        return $this->json('GET', '/registries');
    }

    /**
     * Give the account that opens a registry.
     *
     * The name is the address of the registry, such as `ghcr.io`, or `docker.io`
     * for Docker Hub. VirtualFleet logs in first, and keeps nothing if that fails. The
     * account replaces the one that was there. Every image of this registry is
     * then downloaded with it.
     *
     * @param RegistryChange $body
     * @return Registry
     */
    public function setRegistry(string $name, array $body): array
    {
        return $this->json('PUT', '/registries/' . self::segment($name), body: $body);
    }

    /**
     * Forget the account of a registry.
     *
     * The images that the node has stay, and so do the instances.
     */
    public function deleteRegistry(string $name): void
    {
        $this->json('DELETE', '/registries/' . self::segment($name));
    }

    /**
     * Tell what deleteRegistry would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteRegistry(string $name): array
    {
        return $this->json('DELETE', '/registries/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * List the groups, with what their instances ask for.
     *
     * @return GroupList
     */
    public function listGroups(): array
    {
        return $this->json('GET', '/groups');
    }

    /**
     * Create a group.
     *
     * A group gives its instances a usual network and pool, quotas, and maybe a
     * network of their own. A project makes the group of its name by itself.
     *
     * @param GroupCreate $body
     * @return Group
     */
    public function createGroup(array $body): array
    {
        return $this->json('POST', '/groups', body: $body);
    }

    /**
     * Describe one group.
     *
     * @return Group
     */
    public function getGroup(string $name): array
    {
        return $this->json('GET', '/groups/' . self::segment($name));
    }

    /**
     * Change the rules of a group.
     *
     * The usual network and pool only count for the next instances. With another
     * isolation, those that exist change of network, which stops them for a while.
     *
     * @param GroupChange $body
     * @param bool|null $restart Accept that instances stop for a while. Without it, a change that takes this is refused.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return GroupChanged
     */
    public function changeGroup(string $name, array $body, ?bool $restart = null, ?int $timeout = null): array
    {
        return $this->json('PATCH', '/groups/' . self::segment($name), body: $body, query: ['restart' => $restart, 'timeout' => $timeout]);
    }

    /**
     * Tell what changeGroup would do, changing nothing.
     *
     * @param GroupChange $body
     * @param bool|null $restart Accept that instances stop for a while. Without it, a change that takes this is refused.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Plan
     */
    public function planChangeGroup(string $name, array $body, ?bool $restart = null, ?int $timeout = null): array
    {
        return $this->json('PATCH', '/groups/' . self::segment($name), body: $body, query: ['dry_run' => true, 'restart' => $restart, 'timeout' => $timeout]);
    }

    /** Delete a group that has no instance. */
    public function deleteGroup(string $name): void
    {
        $this->json('DELETE', '/groups/' . self::segment($name));
    }

    /**
     * Make a group like another one, with a copy of its instances.
     *
     * The originals must be stopped. `lab-web` becomes `essai-web` in the group
     * `essai`, and so does `web`. On an isolated network, each copy also answers to
     * the name of its original. The entrypoints and the replicas are not copied.
     *
     * @param GroupCopy $body
     * @return GroupChanged
     */
    public function copyGroup(string $name, array $body): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/copy', body: $body);
    }

    /**
     * Tell what copyGroup would do, changing nothing.
     *
     * @param GroupCopy $body
     * @return Plan
     */
    public function planCopyGroup(string $name, array $body): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/copy', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Start the instances of a group, in order.
     *
     * Each one waits for those that its settings name in `after`, until they are
     * ready, then for its `delay`. When one fails, those that wait for it do not
     * start.
     *
     * @return OperationList
     */
    public function startGroup(string $name): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/start');
    }

    /**
     * Tell what startGroup would do, changing nothing.
     *
     * @return Plan
     */
    public function planStartGroup(string $name): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/start', query: ['dry_run' => true]);
    }

    /**
     * Stop the instances of a group, in the opposite order.
     *
     * A failure does not keep the others from stopping.
     *
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return OperationList
     */
    public function stopGroup(string $name, ?int $timeout = null): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/stop', query: ['timeout' => $timeout]);
    }

    /**
     * Tell what stopGroup would do, changing nothing.
     *
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Plan
     */
    public function planStopGroup(string $name, ?int $timeout = null): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/stop', query: ['dry_run' => true, 'timeout' => $timeout]);
    }

    /**
     * Restart the running instances of a group, one at a time.
     *
     * In the same order as a start, without the delays.
     *
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return OperationList
     */
    public function restartGroup(string $name, ?int $timeout = null): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/restart', query: ['timeout' => $timeout]);
    }

    /**
     * Tell what restartGroup would do, changing nothing.
     *
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Plan
     */
    public function planRestartGroup(string $name, ?int $timeout = null): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/restart', query: ['dry_run' => true, 'timeout' => $timeout]);
    }

    /**
     * List the secrets that the groups share, with what uses them.
     *
     * For the administrators. Their values never are in it.
     *
     * @param string|null $group Those of all the groups when absent.
     * @return SharedSecretList
     */
    public function listSecrets(?string $group = null): array
    {
        return $this->json('GET', '/secrets', query: ['group' => $group]);
    }

    /**
     * Give a secret to a group.
     *
     * Its containers use it with `env_secrets` or `file_secrets`, and the apps of its project with
     * `shared_secrets`: they name the secret, instead of a value. The project `shop`
     * has the secrets of the group `shop`.
     *
     * @param SharedSecretCreate $body
     * @return SharedSecret
     */
    public function createSecret(string $name, array $body): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/secrets', body: $body);
    }

    /**
     * Describe a secret, with what uses it.
     *
     * @return SharedSecret
     */
    public function getSecret(string $name, string $secret): array
    {
        return $this->json('GET', '/groups/' . self::segment($name) . '/secrets/' . self::segment($secret));
    }

    /**
     * Change the value of a secret, or its description.
     *
     * What uses the secret keeps the earlier value, and is `stale`, until it is
     * relaunched.
     *
     * @param SharedSecretChange $body
     * @return SharedSecret
     */
    public function changeSecret(string $name, string $secret, array $body): array
    {
        return $this->json('PATCH', '/groups/' . self::segment($name) . '/secrets/' . self::segment($secret), body: $body);
    }

    /** Delete a secret that nothing uses. */
    public function deleteSecret(string $name, string $secret): void
    {
        $this->json('DELETE', '/groups/' . self::segment($name) . '/secrets/' . self::segment($secret));
    }

    /**
     * Read the value of a secret.
     *
     * For the administrators, and written in the audit log.
     *
     * @return SharedSecretValue
     */
    public function readSecret(string $name, string $secret): array
    {
        return $this->json('GET', '/groups/' . self::segment($name) . '/secrets/' . self::segment($secret) . '/value');
    }

    /**
     * Give the value of a secret to what has an earlier one.
     *
     * The containers are made again, with the same volumes. The apps get a new
     * version, of the commit that is online.
     *
     * @param SecretRelaunch|null $body
     * @param bool|null $restart Accept that containers stop for a while. Without it, a relaunch that takes this is refused.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return SecretRelaunched
     */
    public function relaunchSecret(string $name, string $secret, ?array $body = null, ?bool $restart = null, ?int $timeout = null): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/secrets/' . self::segment($secret) . '/relaunch', body: $body, query: ['restart' => $restart, 'timeout' => $timeout]);
    }

    /**
     * Tell what relaunchSecret would do, changing nothing.
     *
     * @param SecretRelaunch|null $body
     * @param bool|null $restart Accept that containers stop for a while. Without it, a relaunch that takes this is refused.
     * @param int|null $timeout Seconds to wait for a clean stop before forcing it. To stop with 0 an instance that is already stopping forces it at once.
     * @return Plan
     */
    public function planRelaunchSecret(string $name, string $secret, ?array $body = null, ?bool $restart = null, ?int $timeout = null): array
    {
        return $this->json('POST', '/groups/' . self::segment($name) . '/secrets/' . self::segment($secret) . '/relaunch', body: $body, query: ['dry_run' => true, 'restart' => $restart, 'timeout' => $timeout]);
    }

    /**
     * List the scripts that a new VM can run.
     *
     * @return ScriptList
     */
    public function listScripts(): array
    {
        return $this->json('GET', '/scripts');
    }

    /**
     * Add a script, or replace the one of this name.
     *
     * Lowercase letters, digits and dashes. A VM runs it as root. Comments at its top
     * say which values it asks for, and gets as variables of its environment:
     *
     * # vf-input DOMAIN: the domain of the site
     * # vf-input PORT=8080: the port that it listens on
     * # vf-secret TOKEN: opens the account
     *
     * A value is required, unless `=` follows its name, with a default or nothing.
     * The VMs that already have the script do not change.
     *
     * @param ScriptChange $body
     * @return Script
     */
    public function setScript(string $name, array $body): array
    {
        return $this->json('PUT', '/scripts/' . self::segment($name), body: $body);
    }

    /**
     * Delete a script.
     *
     * The VMs that ran it do not change.
     */
    public function deleteScript(string $name): void
    {
        $this->json('DELETE', '/scripts/' . self::segment($name));
    }

    /**
     * Tell what deleteScript would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteScript(string $name): array
    {
        return $this->json('DELETE', '/scripts/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * Run the script that failed again, then those that follow it.
     *
     * With the text and the values that the VM was created with.
     *
     * @return ScriptRunList
     */
    public function retryScripts(string $name): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/scripts/retry');
    }

    /**
     * Read what a script printed in a new VM.
     *
     * The secrets that it was given are hidden. `follow` works as it does for the log
     * of a version.
     *
     * @return LogList
     */
    public function getScriptLog(string $name, int $number): array
    {
        return $this->json('GET', '/instances/' . self::segment($name) . '/scripts/' . self::segment($number) . '/log');
    }

    /**
     * Read the same lines as getScriptLog, then the next ones as they come.
     *
     * @return \Generator<int, LogLine, void, void>
     */
    public function followScriptLog(string $name, int $number): \Generator
    {
        return $this->stream('GET', '/instances/' . self::segment($name) . '/scripts/' . self::segment($number) . '/log', query: ['follow' => true]);
    }

    /**
     * List the scripts that run by themselves.
     *
     * Only an administrator sees their text and their values.
     *
     * @return RoutineList
     */
    public function listRoutines(): array
    {
        return $this->json('GET', '/routines');
    }

    /**
     * Show a routine.
     *
     * Only an administrator sees its text and its values.
     *
     * @return Routine
     */
    public function getRoutine(string $name): array
    {
        return $this->json('GET', '/routines/' . self::segment($name));
    }

    /**
     * Add a routine, or replace the one of this name.
     *
     * A routine is a script that runs at fixed times, when something happens or when
     * someone asks. It never runs on the node itself: it has a container of its own, which
     * goes away with it, or it runs in an instance. Its text asks for values as the
     * scripts of the VMs do. A secret that is absent keeps its value.
     *
     * Its environment also has `VF_ROUTINE`, `VF_CAUSE` and, for an event, `VF_EVENT`
     * with what suits it: `VF_MESSAGE`, `VF_ALERT`, `VF_INSTANCE`, `VF_APP`,
     * `VF_PROJECT`, `VF_VERSION`, `VF_COMMIT`, `VF_ENTRYPOINT`, `VF_BACKUP` and
     * `VF_ERROR`.
     *
     * @param RoutineChange $body
     * @return Routine
     */
    public function setRoutine(string $name, array $body): array
    {
        return $this->json('PUT', '/routines/' . self::segment($name), body: $body);
    }

    /** Delete a routine, with the logs of its executions. */
    public function deleteRoutine(string $name): void
    {
        $this->json('DELETE', '/routines/' . self::segment($name));
    }

    /**
     * Tell what deleteRoutine would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteRoutine(string $name): array
    {
        return $this->json('DELETE', '/routines/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * Run a routine now, even a paused one.
     *
     * @return Execution
     */
    public function runRoutine(string $name): array
    {
        return $this->json('POST', '/routines/' . self::segment($name) . '/run');
    }

    /**
     * List the last 100 executions of a routine.
     *
     * @return ExecutionList
     */
    public function listExecutions(string $name): array
    {
        return $this->json('GET', '/routines/' . self::segment($name) . '/executions');
    }

    /** Stop an execution, or take it out of the queue. */
    public function cancelExecution(string $name, int $number): void
    {
        $this->json('POST', '/routines/' . self::segment($name) . '/executions/' . self::segment($number) . '/cancel');
    }

    /**
     * Read what a routine printed.
     *
     * The secrets that it was given are hidden. `follow` works as it does for the log
     * of a version.
     *
     * @return LogList
     */
    public function getExecutionLog(string $name, int $number): array
    {
        return $this->json('GET', '/routines/' . self::segment($name) . '/executions/' . self::segment($number) . '/log');
    }

    /**
     * Read the same lines as getExecutionLog, then the next ones as they come.
     *
     * @return \Generator<int, LogLine, void, void>
     */
    public function followExecutionLog(string $name, int $number): \Generator
    {
        return $this->stream('GET', '/routines/' . self::segment($name) . '/executions/' . self::segment($number) . '/log', query: ['follow' => true]);
    }

    /**
     * Save an instance and its data.
     *
     * The backup waits for its turn: VirtualFleet makes one at a time. Nothing else changes
     * the instance meanwhile.
     *
     * @param BackupCreate $body
     * @return Backup
     */
    public function backUpInstance(string $name, array $body): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/backups', body: $body);
    }

    /**
     * List the snapshots of the VMs, newest first.
     *
     * @param string|null $instance
     * @return SnapshotList
     */
    public function listSnapshots(?string $instance = null): array
    {
        return $this->json('GET', '/snapshots', query: ['instance' => $instance]);
    }

    /**
     * Keep the disks of a VM as they are now, to go back to them.
     *
     * The VM goes on, and its memory is not kept. The snapshot is on the same disk as the
     * VM: only a backup protects from its loss.
     *
     * @param SnapshotCreate $body
     * @return Operation
     */
    public function addSnapshot(string $name, array $body): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/snapshots', body: $body);
    }

    /**
     * Delete a snapshot.
     *
     * What the VM holds now does not change.
     *
     * @return Operation
     */
    public function deleteSnapshot(string $name, string $snapshot): array
    {
        return $this->json('DELETE', '/instances/' . self::segment($name) . '/snapshots/' . self::segment($snapshot));
    }

    /**
     * Tell what deleteSnapshot would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteSnapshot(string $name, string $snapshot): array
    {
        return $this->json('DELETE', '/instances/' . self::segment($name) . '/snapshots/' . self::segment($snapshot), query: ['dry_run' => true]);
    }

    /**
     * Give a VM the disks and the settings that it had.
     *
     * The VM stops. What it holds now is first kept in another snapshot, for a week.
     *
     * @param SnapshotRevert $body
     * @return Operation
     */
    public function revertSnapshot(string $name, string $snapshot, array $body): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/snapshots/' . self::segment($snapshot) . '/revert', body: $body);
    }

    /**
     * Tell what revertSnapshot would do, changing nothing.
     *
     * @param SnapshotRevert $body
     * @return Plan
     */
    public function planRevertSnapshot(string $name, string $snapshot, array $body): array
    {
        return $this->json('POST', '/instances/' . self::segment($name) . '/snapshots/' . self::segment($snapshot) . '/revert', body: $body, query: ['dry_run' => true]);
    }

    /**
     * List the backups, newest first.
     *
     * @param string|null $instance Only those of this instance.
     * @param string|null $destination
     * @param string|null $schedule
     * @return BackupList
     */
    public function listBackups(?string $instance = null, ?string $destination = null, ?string $schedule = null): array
    {
        return $this->json('GET', '/backups', query: ['instance' => $instance, 'destination' => $destination, 'schedule' => $schedule]);
    }

    /**
     * Get a backup.
     *
     * @return Backup
     */
    public function getBackup(string $id): array
    {
        return $this->json('GET', '/backups/' . self::segment($id));
    }

    /** Delete a backup for good, or cancel the one that has not ended. */
    public function deleteBackup(string $id): void
    {
        $this->json('DELETE', '/backups/' . self::segment($id));
    }

    /**
     * Tell what deleteBackup would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteBackup(string $id): array
    {
        return $this->json('DELETE', '/backups/' . self::segment($id), query: ['dry_run' => true]);
    }

    /**
     * Give the data of a backup back.
     *
     * Without a name, they replace what the instance holds, and so do its settings. The
     * instance stops, its present data are saved for a week, and the backup is read to
     * its end before anything goes. When the instance is gone, or when a name says so,
     * the backup makes a new instance.
     *
     * With `export`, only the database of the instance is replaced, by the export of the
     * backup. It keeps its settings and goes on, perhaps in a newer version than the one
     * that was saved.
     *
     * With `file`, only this file or this directory goes back where it was. The instance
     * does not stop, and what it made since stays.
     *
     * @param BackupRestore $body
     * @return Operation
     */
    public function restoreBackup(string $id, array $body): array
    {
        return $this->json('POST', '/backups/' . self::segment($id) . '/restore', body: $body);
    }

    /**
     * Tell what restoreBackup would do, changing nothing.
     *
     * @param BackupRestore $body
     * @return Plan
     */
    public function planRestoreBackup(string $id, array $body): array
    {
        return $this->json('POST', '/backups/' . self::segment($id) . '/restore', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Download the export of a backup.
     *
     * What the instance gave just before the backup, no longer encrypted. The answer is cut when the backup is damaged.
     */
    public function downloadBackupExport(string $id): string
    {
        return $this->text('GET', '/backups/' . self::segment($id) . '/export');
    }

    /**
     * List a directory of a backup.
     *
     * Of a container only. The paths are those that it has. A backup made before
     * VirtualFleet kept the list of the files is `unread`: `POST` reads it to its end.
     *
     * @param string|null $path As the container has it, such as /data/notes. By default, where its volumes are.
     * @return BackupFiles
     */
    public function listBackupFiles(string $id, ?string $path = null): array
    {
        return $this->json('GET', '/backups/' . self::segment($id) . '/files', query: ['path' => $path]);
    }

    /**
     * Read a backup to its end, to know its files.
     *
     * It goes on in the background. A server that stops meanwhile forgets it.
     *
     * @return BackupFiles
     */
    public function readBackupFiles(string $id): array
    {
        return $this->json('POST', '/backups/' . self::segment($id) . '/files');
    }

    /**
     * Download a file of a backup, or a directory in a tar archive.
     *
     * No longer encrypted. The answer is cut when the backup is damaged.
     *
     * @param string|null $path As the container has it, such as /data/notes. By default, where its volumes are.
     */
    public function downloadBackupFile(string $id, ?string $path = null): string
    {
        return $this->text('GET', '/backups/' . self::segment($id) . '/files/content', query: ['path' => $path]);
    }

    /**
     * Read a backup again, to make sure that it is not damaged.
     *
     * In the background. `checked_at` and `error` then say what was found.
     *
     * @return Backup
     */
    public function checkBackup(string $id): array
    {
        return $this->json('POST', '/backups/' . self::segment($id) . '/check');
    }

    /**
     * List where the backups go.
     *
     * @return BackupDestinationList
     */
    public function listBackupDestinations(): array
    {
        return $this->json('GET', '/backup-destinations');
    }

    /**
     * Make a directory of the node or an S3 storage ready for the backups.
     *
     * A directory must exist, and may be where a NAS is mounted. A bucket must exist too:
     * VirtualFleet writes, reads, lists and deletes a small file there, and says what is
     * refused. It then leaves a file in either, and saves nothing if it does not find it
     * later: the disk is then not mounted. The backups that are already there come back in
     * the list.
     *
     * On a name that is already an S3 storage, this changes its address, its keys and its
     * limit. The new address must have the same backups.
     *
     * @param BackupDestinationCreate $body
     * @return BackupDestination
     */
    public function addBackupDestination(string $name, array $body): array
    {
        return $this->json('PUT', '/backup-destinations/' . self::segment($name), body: $body);
    }

    /** Forget a destination, and leave its files. */
    public function deleteBackupDestination(string $name): void
    {
        $this->json('DELETE', '/backup-destinations/' . self::segment($name));
    }

    /**
     * Tell what deleteBackupDestination would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteBackupDestination(string $name): array
    {
        return $this->json('DELETE', '/backup-destinations/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * Look for the backups that VirtualFleet does not know.
     *
     * @return BackupScan
     */
    public function scanBackupDestination(string $name): array
    {
        return $this->json('POST', '/backup-destinations/' . self::segment($name) . '/scan');
    }

    /**
     * List what makes backups at fixed times.
     *
     * @return BackupScheduleList
     */
    public function listBackupSchedules(): array
    {
        return $this->json('GET', '/backup-schedules');
    }

    /**
     * Add a schedule, or replace the one of this name.
     *
     * @param BackupScheduleChange $body
     * @return BackupSchedule
     */
    public function setBackupSchedule(string $name, array $body): array
    {
        return $this->json('PUT', '/backup-schedules/' . self::segment($name), body: $body);
    }

    /** Delete a schedule, and keep its backups. */
    public function deleteBackupSchedule(string $name): void
    {
        $this->json('DELETE', '/backup-schedules/' . self::segment($name));
    }

    /**
     * Tell what deleteBackupSchedule would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteBackupSchedule(string $name): array
    {
        return $this->json('DELETE', '/backup-schedules/' . self::segment($name), query: ['dry_run' => true]);
    }

    /** Make the backups of a schedule now. */
    public function runBackupSchedule(string $name): void
    {
        $this->json('POST', '/backup-schedules/' . self::segment($name) . '/run');
    }

    /**
     * Get the key that opens the backups, to keep it elsewhere.
     *
     * Without it, nobody can read them once the node is lost. An API token cannot do this.
     *
     * @return BackupKey
     */
    public function takeBackupKey(): array
    {
        return $this->json('POST', '/backup-key');
    }

    /**
     * Download the state of VirtualFleet.
     *
     * What VirtualFleet knows, its keys and its certificate, in a file that only the key of the
     * backups opens. `vfctl restore-state` puts it back. A file that was cut does not open.
     */
    public function downloadState(): string
    {
        return $this->text('GET', '/state');
    }

    /**
     * Save the state of VirtualFleet in a destination.
     *
     * @param StateBackupCreate $body
     * @return Backup
     */
    public function backUpState(array $body): array
    {
        return $this->json('POST', '/state', body: $body);
    }

    /**
     * List the projects with their apps.
     *
     * @return ProjectList
     */
    public function listProjects(): array
    {
        return $this->json('GET', '/projects');
    }

    /**
     * Create a project.
     *
     * A project gathers the apps that work together. Its instances are in the group
     * that has its name. With `vm`, they are all inside a VM of its own, named after
     * it.
     *
     * @param ProjectCreate $body
     * @return Project
     */
    public function createProject(array $body): array
    {
        return $this->json('POST', '/projects', body: $body);
    }

    /**
     * Describe one project.
     *
     * @return Project
     */
    public function getProject(string $name): array
    {
        return $this->json('GET', '/projects/' . self::segment($name));
    }

    /**
     * Change the description or the rights of a project.
     *
     * @param ProjectChange $body
     * @return Project
     */
    public function changeProject(string $name, array $body): array
    {
        return $this->json('PATCH', '/projects/' . self::segment($name), body: $body);
    }

    /** Delete a project that has no app, with its VM. */
    public function deleteProject(string $name): void
    {
        $this->json('DELETE', '/projects/' . self::segment($name));
    }

    /**
     * Deploy a repository.
     *
     * Records an app, then builds the last commit of its branch from its Dockerfile
     * and puts it online, in a container that has the name of the app. With
     * `compose`, each service of the file has its container, named after the app and
     * the service, and they share a network of their own. With `script`, each version
     * has a VM of its own, which the script sets up as root.
     *
     * @param AppCreate $body
     * @return App
     */
    public function createApp(string $name, array $body): array
    {
        return $this->json('POST', '/projects/' . self::segment($name) . '/apps', body: $body);
    }

    /**
     * Install an app of the catalog.
     *
     * Records an app that needs no repository, with new passwords, and puts it
     * online. Each of its services has its container, like with a file of Compose.
     * `getAppAccess` gives the passwords.
     *
     * @param Installation $body
     * @return App
     */
    public function installApp(string $name, array $body): array
    {
        return $this->json('POST', '/projects/' . self::segment($name) . '/installations', body: $body);
    }

    /**
     * List the apps that can be installed.
     *
     * They come with VirtualFleet, and so do their new versions.
     *
     * @return Catalog
     */
    public function listCatalog(): array
    {
        return $this->json('GET', '/catalog');
    }

    /**
     * List where the alerts are told.
     *
     * Their secrets never come out.
     *
     * @return ChannelList
     */
    public function listChannels(): array
    {
        return $this->json('GET', '/channels');
    }

    /**
     * Tell the alerts by e-mail, on Discord or to a webhook.
     *
     * It replaces the channel that has this name. When what it takes to reach it
     * changes, VirtualFleet sends a test message first, and keeps nothing if that fails.
     * A secret that is absent keeps its value.
     *
     * A webhook receives a `POST` with JSON: `node`, `sent_at`, `test`, `language`,
     * `link` to the web interface if it has a domain, and `alerts`, each with its
     * `id`, its `event` (`opened` or `ended`), its `kind`, a `title`, a `text`,
     * `since`, `at` and `details`. A message may come twice.
     *
     * @param ChannelChange $body
     * @return Channel
     */
    public function setChannel(string $name, array $body): array
    {
        return $this->json('PUT', '/channels/' . self::segment($name), body: $body);
    }

    /** Forget a channel. */
    public function deleteChannel(string $name): void
    {
        $this->json('DELETE', '/channels/' . self::segment($name));
    }

    /**
     * Tell what deleteChannel would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteChannel(string $name): array
    {
        return $this->json('DELETE', '/channels/' . self::segment($name), query: ['dry_run' => true]);
    }

    /** Send a test message now. */
    public function testChannel(string $name): void
    {
        $this->json('POST', '/channels/' . self::segment($name) . '/test');
    }

    /**
     * List the accesses to the forges.
     *
     * Their secrets never come out.
     *
     * @return ForgeList
     */
    public function listForges(): array
    {
        return $this->json('GET', '/forges');
    }

    /**
     * Give a token that reads the repositories of a forge.
     *
     * VirtualFleet tries the token first, and keeps nothing if that fails. It replaces the
     * one of the access that has this name. Reading is enough: `read:repository` for
     * Gitea, `read_api` and `read_repository` for GitLab, the contents of the
     * repositories for GitHub.
     *
     * @param ForgeChange $body
     * @return Forge
     */
    public function setForge(string $name, array $body): array
    {
        return $this->json('PUT', '/forges/' . self::segment($name), body: $body);
    }

    /** Forget an access that no app uses. */
    public function deleteForge(string $name): void
    {
        $this->json('DELETE', '/forges/' . self::segment($name));
    }

    /**
     * Tell what deleteForge would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteForge(string $name): array
    {
        return $this->json('DELETE', '/forges/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * List the repositories that an access opens.
     *
     * @param string|null $search A part of the name.
     * @return RepositoryList
     */
    public function listRepositories(string $name, ?string $search = null): array
    {
        return $this->json('GET', '/forges/' . self::segment($name) . '/repositories', query: ['search' => $search]);
    }

    /**
     * List the accesses to the DNS providers.
     *
     * Their keys never come out.
     *
     * @return DnsAccessList
     */
    public function listDNSAccesses(): array
    {
        return $this->json('GET', '/dns-accesses');
    }

    /**
     * Give the keys that open domains at a DNS provider.
     *
     * VirtualFleet tries the keys first, and keeps nothing if that fails. They replace
     * those of the access that has this name, and must then open the domains that
     * it already manages. At OVH, GET, POST, PUT and DELETE on
     * `/domain/zone/example.org/*` are enough, for each domain. At Cloudflare, a
     * token with Zone Read and DNS Edit on each domain is. The keys of GoDaddy,
     * Hostinger, IONOS, Infomaniak and DigitalOcean open every domain of the
     * account.
     *
     * @param DnsAccessChange $body
     * @return DnsAccess
     */
    public function setDNSAccess(string $name, array $body): array
    {
        return $this->json('PUT', '/dns-accesses/' . self::segment($name), body: $body);
    }

    /** Forget an access that no domain uses. */
    public function deleteDNSAccess(string $name): void
    {
        $this->json('DELETE', '/dns-accesses/' . self::segment($name));
    }

    /**
     * Tell what deleteDNSAccess would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteDNSAccess(string $name): array
    {
        return $this->json('DELETE', '/dns-accesses/' . self::segment($name), query: ['dry_run' => true]);
    }

    /**
     * Ask the provider for the domains that an access opens.
     *
     * @return OpenedDomainList
     */
    public function listOpenedDomains(string $name): array
    {
        return $this->json('GET', '/dns-accesses/' . self::segment($name) . '/domains');
    }

    /**
     * List the domains that VirtualFleet manages.
     *
     * @return DomainList
     */
    public function listDomains(): array
    {
        return $this->json('GET', '/domains');
    }

    /**
     * Let VirtualFleet manage a domain, or change how.
     *
     * VirtualFleet only touches the records that it makes. It first checks that the access
     * can write there, and that the Internet asks the servers of this provider.
     *
     * @param DomainChange $body
     * @return Domain
     */
    public function setDomain(string $domain, array $body): array
    {
        return $this->json('PUT', '/domains/' . self::segment($domain), body: $body);
    }

    /**
     * Stop managing a domain.
     *
     * The domain stays at its provider.
     *
     * @param bool|null $forget Leave the subdomains that VirtualFleet made at the provider. Without it, a domain that has some is refused.
     */
    public function deleteDomain(string $domain, ?bool $forget = null): void
    {
        $this->json('DELETE', '/domains/' . self::segment($domain), query: ['forget' => $forget]);
    }

    /**
     * Tell what deleteDomain would do, changing nothing.
     *
     * @param bool|null $forget Leave the subdomains that VirtualFleet made at the provider. Without it, a domain that has some is refused.
     * @return Plan
     */
    public function planDeleteDomain(string $domain, ?bool $forget = null): array
    {
        return $this->json('DELETE', '/domains/' . self::segment($domain), query: ['dry_run' => true, 'forget' => $forget]);
    }

    /**
     * List the names that VirtualFleet makes lead somewhere.
     *
     * @return SubdomainList
     */
    public function listSubdomains(): array
    {
        return $this->json('GET', '/subdomains');
    }

    /**
     * Create a subdomain, or change where it leads.
     *
     * A name that already has records that VirtualFleet did not make is refused. The answer
     * comes when the provider has the records, or after a few seconds.
     *
     * @param SubdomainChange $body
     * @return Subdomain
     */
    public function setSubdomain(string $host, array $body): array
    {
        return $this->json('PUT', '/subdomains/' . self::segment($host), body: $body);
    }

    /**
     * Tell what setSubdomain would do, changing nothing.
     *
     * @param SubdomainChange $body
     * @return Plan
     */
    public function planSetSubdomain(string $host, array $body): array
    {
        return $this->json('PUT', '/subdomains/' . self::segment($host), body: $body, query: ['dry_run' => true]);
    }

    /**
     * Delete a subdomain that someone asked for.
     *
     * If an entrypoint needs it, it leads where its domain does instead.
     */
    public function deleteSubdomain(string $host): void
    {
        $this->json('DELETE', '/subdomains/' . self::segment($host));
    }

    /**
     * Tell what deleteSubdomain would do, changing nothing.
     *
     * @return Plan
     */
    public function planDeleteSubdomain(string $host): array
    {
        return $this->json('DELETE', '/subdomains/' . self::segment($host), query: ['dry_run' => true]);
    }

    /**
     * Put back what was changed at the provider, or try again what failed.
     *
     * @return Subdomain
     */
    public function repairSubdomain(string $host): array
    {
        return $this->json('POST', '/subdomains/' . self::segment($host) . '/repair');
    }

    /**
     * Prepare the creation of a GitHub App.
     *
     * The browser then sends the manifest to GitHub, in a form. GitHub sends it back
     * to the page, with a code. The App only reads the repositories that the user
     * chooses, with tokens of one hour.
     *
     * @param GithubAppCreate $body
     * @return GithubAppManifest
     */
    public function registerGithubApp(array $body): array
    {
        return $this->json('POST', '/github-apps', body: $body);
    }

    /**
     * Keep the GitHub App that was just created.
     *
     * @param GithubAppFinish $body
     * @return Forge
     */
    public function finishGithubApp(array $body): array
    {
        return $this->json('POST', '/github-apps/finish', body: $body);
    }

    /**
     * List the branches and the tags of a repository.
     *
     * @param RepositoryCheck $body
     * @return RepositoryRefs
     */
    public function checkRepository(array $body): array
    {
        return $this->json('POST', '/repositories/check', body: $body);
    }

    /**
     * Read what a repository offers to deploy.
     *
     * Clones the branch, and says which Dockerfiles, files of Compose and scripts for a
     * VM it has, with what each script asks for in its first comments. One
     * of the files is read: its services, the variables that it waits for, the rights
     * that it asks for, and what VirtualFleet would do in its own way. Nothing is built.
     *
     * @param OutlineRequest $body
     * @return Outline
     */
    public function outlineRepository(array $body): array
    {
        return $this->json('POST', '/repositories/outline', body: $body);
    }

    /**
     * Describe one app.
     *
     * @return App
     */
    public function getApp(string $name): array
    {
        return $this->json('GET', '/apps/' . self::segment($name));
    }

    /**
     * Change how an app is built.
     *
     * Counts from the next version. The settings of its container and its entrypoint
     * are changed where they are.
     *
     * @param AppChange $body
     * @return App
     */
    public function changeApp(string $name, array $body): array
    {
        return $this->json('PATCH', '/apps/' . self::segment($name), body: $body);
    }

    /**
     * Delete an app with its container, its versions and their logs.
     *
     * @param bool|null $keepVolumes Keep the volumes created for its container.
     * @return Operation|null
     */
    public function deleteApp(string $name, ?bool $keepVolumes = null): ?array
    {
        return $this->json('DELETE', '/apps/' . self::segment($name), query: ['keep_volumes' => $keepVolumes]);
    }

    /**
     * Tell what deleteApp would do, changing nothing.
     *
     * @param bool|null $keepVolumes Keep the volumes created for its container.
     * @return Plan
     */
    public function planDeleteApp(string $name, ?bool $keepVolumes = null): array
    {
        return $this->json('DELETE', '/apps/' . self::segment($name), query: ['dry_run' => true, 'keep_volumes' => $keepVolumes]);
    }

    /**
     * Give the address for a webhook.
     *
     * VirtualFleet looks at the repositories every minute. A webhook makes it look at once,
     * if the forge can reach this server.
     *
     * @return Hook
     */
    public function getHook(string $name): array
    {
        return $this->json('GET', '/apps/' . self::segment($name) . '/hook');
    }

    /**
     * Build a new version of an app and put it online.
     *
     * One version is built at a time on the node. The new one takes the place of
     * the one that waits, if any. The version online stays until this one is ready.
     *
     * @param Deployment|null $body
     * @return Release
     */
    public function deployApp(string $name, ?array $body = null): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/deploy', body: $body);
    }

    /**
     * Give an app what its Dockerfile now asks for, or not.
     *
     * Accepts and ignores some of the `suggestions` of an app. When at least one is
     * accepted, the version that asked for it is deployed again: the container gets
     * its variables and its volumes with it, and the entrypoints follow the port.
     * What is not in the request stays suggested.
     *
     * @param SuggestionAnswers $body
     * @return App
     */
    public function answerSuggestions(string $name, array $body): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/suggestions', body: $body);
    }

    /**
     * Say how an app shows its pull requests, and which ones it shows.
     *
     * @return Previews
     */
    public function getPreviews(string $name): array
    {
        return $this->json('GET', '/apps/' . self::segment($name) . '/previews');
    }

    /**
     * Change how an app shows its pull requests.
     *
     * Each open pull request then has a copy of the app at an address of its own,
     * which follows its commits and goes away with it. `triggers` says what else has one:
     * the branches or the newest tag that match a pattern. A preview has none of the variables or
     * the secrets of the app, and none of its data unless `databases` asks for a copy. To turn the previews off, or to change
     * their domain, deletes those that exist, with their volumes.
     *
     * @param PreviewsChange $body
     * @return Previews
     */
    public function changePreviews(string $name, array $body): array
    {
        return $this->json('PATCH', '/apps/' . self::segment($name) . '/previews', body: $body);
    }

    /**
     * Make the preview of a branch, of a tag or of a commit.
     *
     * Whatever the triggers say. It follows its branch, if it is one, and stays until
     * someone deletes it, or for `days` without a commit. An operator can only ask for
     * a commit that a branch, a tag or the app has: the forges also give those of the
     * strangers.
     *
     * @param PreviewStart $body
     * @return Previews
     */
    public function createPreview(string $name, array $body): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/previews', body: $body);
    }

    /**
     * Deploy a preview again, or make the one of a pull request.
     *
     * @param bool|null $fresh Fill its databases again, as for a new preview.
     * @return Previews
     */
    public function startPreview(string $name, string $preview, ?bool $fresh = null): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/previews/' . self::segment($preview), query: ['fresh' => $fresh]);
    }

    /**
     * Delete a preview, with its volumes.
     *
     * The next commit brings it back, unless someone had asked for it by hand.
     */
    public function deletePreview(string $name, string $preview): void
    {
        $this->json('DELETE', '/apps/' . self::segment($name) . '/previews/' . self::segment($preview));
    }

    /**
     * Give the password of the previews.
     *
     * It opens all the previews of the project, and nothing else.
     *
     * @return PreviewsPassword
     */
    public function getPreviewsPassword(string $name): array
    {
        return $this->json('GET', '/apps/' . self::segment($name) . '/previews-password');
    }

    /**
     * Change the password of the previews.
     *
     * Those who had opened a preview must give the new one.
     *
     * @param PreviewsPassword $body
     * @return PreviewsPassword
     */
    public function setPreviewsPassword(string $name, array $body): array
    {
        return $this->json('PUT', '/apps/' . self::segment($name) . '/previews-password', body: $body);
    }

    /**
     * Go to a new version of an app of the catalog.
     *
     * Makes a backup of what holds its data first, which stays for 30 days. When it
     * fails, nothing changes.
     *
     * @param AppUpdateStart|null $body
     * @return Release
     */
    public function updateApp(string $name, ?array $body = null): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/update', body: $body);
    }

    /**
     * Give the passwords of an app of the catalog.
     *
     * For the administrators, and written in the audit log.
     *
     * @return AppAccess
     */
    public function getAppAccess(string $name): array
    {
        return $this->json('GET', '/apps/' . self::segment($name) . '/access');
    }

    /**
     * List the users of a database of the catalog, and its roles.
     *
     * For a PostgreSQL or a MariaDB of the catalog, which must be running. The database
     * is asked each time: whoever was added by hand is there too.
     *
     * @return DatabaseUsers
     */
    public function listDatabaseUsers(string $name): array
    {
        return $this->json('GET', '/apps/' . self::segment($name) . '/database/users');
    }

    /**
     * Add a user to a database.
     *
     * VirtualFleet makes its password, and keeps it in a secret of the project, which
     * `secret` names. An app takes it with the `user` of its link.
     *
     * @param DatabaseUserCreate $body
     * @return DatabaseUser
     */
    public function createDatabaseUser(string $name, array $body): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/database/users', body: $body);
    }

    /**
     * Change what a user of a database may do, or disable it.
     *
     * A user that is disabled keeps its rights and its password, and its connections are
     * cut. The main user and those of the database itself cannot change.
     *
     * @param DatabaseUserChange $body
     * @return DatabaseUser
     */
    public function changeDatabaseUser(string $name, string $user, array $body): array
    {
        return $this->json('PATCH', '/apps/' . self::segment($name) . '/database/users/' . self::segment($user), body: $body);
    }

    /**
     * Delete a user of a database, with its secret.
     *
     * Refused while an app uses it. Its connections are cut.
     *
     * @param string|null $giveTo Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some.
     */
    public function deleteDatabaseUser(string $name, string $user, ?string $giveTo = null): void
    {
        $this->json('DELETE', '/apps/' . self::segment($name) . '/database/users/' . self::segment($user), query: ['give_to' => $giveTo]);
    }

    /**
     * Give a new password to a user of a database.
     *
     * The former one stops working at once for new connections. The secret of the project
     * has the new one, and `relaunchSecret` gives it to the apps that use it.
     *
     * @return DatabaseUser
     */
    public function renewDatabasePassword(string $name, string $user): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/database/users/' . self::segment($user) . '/password');
    }

    /**
     * Add a role to a database, which gives its rights to several users.
     *
     * @param DatabaseRoleCreate $body
     * @return DatabaseUser
     */
    public function createDatabaseRole(string $name, array $body): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/database/roles', body: $body);
    }

    /**
     * Change what the users of a role may do.
     *
     * @param DatabaseRoleChange $body
     * @return DatabaseUser
     */
    public function changeDatabaseRole(string $name, string $user, array $body): array
    {
        return $this->json('PATCH', '/apps/' . self::segment($name) . '/database/roles/' . self::segment($user), body: $body);
    }

    /**
     * Delete a role of a database.
     *
     * Its users stay, without what it gave them.
     *
     * @param string|null $giveTo Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some.
     */
    public function deleteDatabaseRole(string $name, string $user, ?string $giveTo = null): void
    {
        $this->json('DELETE', '/apps/' . self::segment($name) . '/database/roles/' . self::segment($user), query: ['give_to' => $giveTo]);
    }

    /**
     * List the versions of an app.
     *
     * @return ReleaseList
     */
    public function listReleases(string $name): array
    {
        return $this->json('GET', '/apps/' . self::segment($name) . '/releases');
    }

    /**
     * Put an earlier version back online.
     *
     * Makes a new version from the image of the earlier one, which is only built
     * again if it is gone. The settings of the container stay as they are today,
     * and so does its data.
     *
     * @return Release
     */
    public function restoreRelease(string $name, int $number): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/releases/' . self::segment($number) . '/restore');
    }

    /**
     * Give up a version that waits or that is being built.
     *
     * @return Release
     */
    public function cancelRelease(string $name, int $number): array
    {
        return $this->json('POST', '/apps/' . self::segment($name) . '/releases/' . self::segment($number) . '/cancel');
    }

    /**
     * Read the log of a version.
     *
     * Holds the clone, the build and what happened when it went online. The secrets
     * of the build are hidden. With `follow`, answers with a server-sent event
     * stream: each `log` event holds a LogLine, and an `end` event comes once
     * nothing more will. The id of an event is the time of its line, for
     * `Last-Event-ID`.
     *
     * @return LogList
     */
    public function getReleaseLog(string $name, int $number): array
    {
        return $this->json('GET', '/apps/' . self::segment($name) . '/releases/' . self::segment($number) . '/log');
    }

    /**
     * Read the same lines as getReleaseLog, then the next ones as they come.
     *
     * @return \Generator<int, LogLine, void, void>
     */
    public function followReleaseLog(string $name, int $number): \Generator
    {
        return $this->stream('GET', '/apps/' . self::segment($name) . '/releases/' . self::segment($number) . '/log', query: ['follow' => true]);
    }

    /**
     * Ask which images have a newer version.
     *
     * Downloads nothing. The registries learn which images the node has.
     *
     * @return StoredImageList
     */
    public function checkImages(): array
    {
        return $this->json('POST', '/stored-images/check');
    }

    /**
     * Suggest images for a new instance.
     *
     * For a container, searches Docker Hub: `ng` finds nginx, and `nginx:` its
     * latest tags. What is typed is sent to Docker Hub. An image of another
     * registry gives no suggestion, but can still be used.
     * For a VM, filters the catalog of the server.
     *
     * @param InstanceType $type
     * @param string|null $q What was typed so far.
     * @return ImageList
     */
    public function listImages(string $type, ?string $q = null): array
    {
        return $this->json('GET', '/images', query: ['type' => $type, 'q' => $q]);
    }

    /**
     * List what deserves a look.
     *
     * An alert ends by itself, once its cause is gone. The alerts that were
     * seen come last.
     *
     * @return AlertList
     */
    public function listAlerts(): array
    {
        return $this->json('GET', '/alerts');
    }

    /**
     * Tell that an alert is known.
     *
     * It is shown again if the problem changes, or comes back after it ended.
     *
     * @return Alert
     */
    public function hideAlert(string $id): array
    {
        return $this->json('PUT', '/alerts/' . self::segment($id) . '/seen');
    }

    /**
     * Show an alert again.
     *
     * @return Alert
     */
    public function showAlert(string $id): array
    {
        return $this->json('DELETE', '/alerts/' . self::segment($id) . '/seen');
    }

    /**
     * Tell what the alerts watch and how long the load is remembered.
     *
     * @return Settings
     */
    public function getSettings(): array
    {
        return $this->json('GET', '/settings');
    }

    /**
     * Change some settings.
     *
     * A shorter history erases at once the measures that are older.
     *
     * @param SettingsChange $body
     * @return Settings
     */
    public function changeSettings(array $body): array
    {
        return $this->json('PATCH', '/settings', body: $body);
    }

    /**
     * Tell what the node is exposed to, and what should be corrected.
     *
     * It looks at the ports that programs listen on, at the firewalls and at the
     * settings of VirtualFleet, and changes nothing. From where a port can be reached is
     * deduced from the node: a router or the firewall of a provider may refuse
     * before it, or send it ports.
     *
     * @return Security
     */
    public function getSecurity(): array
    {
        return $this->json('GET', '/security');
    }

    /**
     * Live with a point that should be corrected.
     *
     * It comes back among the others once its situation changes.
     *
     * @param AcceptRiskBody $body
     * @return SecurityPoint
     */
    public function acceptRisk(string $id, array $body): array
    {
        return $this->json('PUT', '/security/points/' . self::segment($id) . '/acceptance', body: $body);
    }

    /**
     * Put a point back among those to correct.
     *
     * @return SecurityPoint
     */
    public function reopenRisk(string $id): array
    {
        return $this->json('DELETE', '/security/points/' . self::segment($id) . '/acceptance');
    }

    /**
     * Tell which version runs, and whether a newer one was published.
     *
     * It says what the last look found, and asks nobody.
     *
     * @return Updates
     */
    public function getUpdates(): array
    {
        return $this->json('GET', '/updates');
    }

    /**
     * Look for a new version now.
     *
     * The node reads the public list of the versions on `apt.virtualfleet.fr`, and
     * sends nothing about itself. It works even without the daily look. When the list
     * cannot be read, `error` says why. Nothing is installed.
     *
     * @return Updates
     */
    public function checkUpdates(): array
    {
        return $this->json('POST', '/updates/check');
    }

    /**
     * Install the last version that was published.
     *
     * For an administrator who is logged in with their account: neither an API token nor
     * the script of a routine can. They give their password again, and a code if their
     * account has the double authentication. The node takes the version from
     * `apt.virtualfleet.fr` only, then the server starts again: it does not answer for a
     * while, and `attempt` in `GET /updates` says how it goes. When the new version does
     * not answer after 5 minutes, the node goes back to the old one.
     *
     * It is refused while something works that a restart would interrupt: `busy` in the
     * details of the error says what. During an update, every other change is refused.
     *
     * @param UpdateInstall $body
     * @return Updates
     */
    public function installUpdate(array $body): array
    {
        return $this->json('POST', '/updates/install', body: $body);
    }

    /**
     * Tell what installUpdate would do, changing nothing.
     *
     * @param UpdateInstall $body
     * @return Plan
     */
    public function planInstallUpdate(array $body): array
    {
        return $this->json('POST', '/updates/install', body: $body, query: ['dry_run' => true]);
    }

    /**
     * Tell what this node sends to the project.
     *
     * Nothing leaves without the agreement of an administrator. `report` is exactly what
     * the weekly statistics would hold now, and `problem` shows what an error looks like.
     *
     * @return Sharing
     */
    public function getSharing(): array
    {
        return $this->json('GET', '/sharing');
    }

    /**
     * Agree to send the statistics or the errors, or stop.
     *
     * @param SharingChange $body
     * @return Sharing
     */
    public function changeSharing(array $body): array
    {
        return $this->json('PATCH', '/sharing', body: $body);
    }

    /**
     * Prepare a report about a problem.
     *
     * It holds the last lines of the log of VirtualFleet, and its last crash. The
     * addresses, the names and the secrets that are recognized are hidden. Read it before
     * you send it: nothing can find them all. Nothing leaves the node.
     *
     * @return ReportDraft
     */
    public function draftReport(): array
    {
        return $this->json('GET', '/report');
    }

    /**
     * Send a report about a problem to the project.
     *
     * @param Report $body
     */
    public function sendReport(array $body): void
    {
        $this->json('POST', '/report', body: $body);
    }

    /**
     * Follow changes as they happen.
     *
     * A server-sent event stream. Each `data` line holds an Event. Nothing is
     * replayed: list the instances after connecting.
     *
     * @return \Generator<int, Event, void, void>
     */
    public function streamEvents(): \Generator
    {
        return $this->stream('GET', '/events');
    }
}
