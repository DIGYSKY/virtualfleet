// Written by "make generate" from api/openapi.yaml. Do not edit.
package fr.virtualfleet.sdk;

import com.fasterxml.jackson.annotation.JsonProperty;
import java.util.List;
import java.util.Map;

/**
 * What the API takes and gives.
 * <p>A text that only accepts some values is a String, so that a newer server can add one.
 * A field that is null is not sent.
 */
public final class Types {
    private Types() {}

    public static class Actor extends Data {
        /** One of: account, token, agent, admin_token, local, routine, virtualfleet, anonymous. */
        @JsonProperty("kind")
        public String kind;
        /** Of the account, the token or the system account. */
        @JsonProperty("name")
        public String name;
    }

    public static class Access extends Data {
        /** The name of the node. */
        @JsonProperty("node")
        public String node;
        /** There is no account yet: `setUp` creates the first one. */
        @JsonProperty("setup")
        public Boolean setup;
        /**
         * This address is open to the Internet: an account needs the double
         * authentication, and neither the administration token nor an invitation
         * works. The name of the node is empty.
         */
        @JsonProperty("outside")
        public Boolean outside;
    }

    public static class Setup extends Data {
        @JsonProperty("code")
        public String code;
        @JsonProperty("name")
        public String name;
        @JsonProperty("password")
        public String password;
    }

    public static class SetupCode extends Data {
        @JsonProperty("code")
        public String code;
    }

    /** Either an account with its password, or the administration token. */
    public static class SessionOpen extends Data {
        @JsonProperty("account")
        public String account;
        @JsonProperty("password")
        public String password;
        /** From the authenticator app, or a recovery code. */
        @JsonProperty("code")
        public String code;
        @JsonProperty("token")
        public String token;
    }

    public static class Session extends Data {
        @JsonProperty("actor")
        public Actor actor;
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
        /** Absent when the caller has no session but a token, or uses the local socket. */
        @JsonProperty("expires_at")
        public String expiresAt;
        /** The double authentication of the account is on. */
        @JsonProperty("totp")
        public Boolean totp;
        /** The recovery codes that are left. */
        @JsonProperty("recovery_codes")
        public Long recoveryCodes;
        @JsonProperty("agent")
        public AgentLimits agent;
    }

    /**
     * Only for an AI agent. What it also needs the approval of a person for, besides
     * creating, changing and deleting.
     */
    public static class AgentLimits extends Data {
        /** To deploy, to go back to a version and to start a preview. */
        @JsonProperty("ask_to_deploy")
        public Boolean askToDeploy;
        /** To start, stop and restart, to take an instance out of the traffic or put it back, and to cancel. */
        @JsonProperty("ask_to_operate")
        public Boolean askToOperate;
    }

    public static class PasswordChange extends Data {
        @JsonProperty("current")
        public String current;
        @JsonProperty("new")
        public String new_;
    }

    public static class PasswordProof extends Data {
        @JsonProperty("password")
        public String password;
    }

    public static class TotpKey extends Data {
        /** To type in the app. */
        @JsonProperty("key")
        public String key;
        /** The same key as an otpauth:// address, for a QR code. */
        @JsonProperty("uri")
        public String uri;
    }

    public static class TotpCode extends Data {
        @JsonProperty("code")
        public String code;
    }

    public static class RecoveryCodes extends Data {
        /** Each one replaces a code of the app once. */
        @JsonProperty("codes")
        public List<String> codes;
    }

    public static class Account extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
        /**
         * `invited`: no password yet. `expired`: the invitation was not accepted in time.
         * One of: active, invited, expired.
         */
        @JsonProperty("state")
        public String state;
        /** The double authentication is on. */
        @JsonProperty("totp")
        public Boolean totp;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("last_login_at")
        public String lastLoginAt;
        /** The end of the invitation that waits for an answer. */
        @JsonProperty("invited_until")
        public String invitedUntil;
    }

    public static class AccountList extends Data {
        @JsonProperty("items")
        public List<Account> items;
    }

    public static class AccountCreate extends Data {
        /** Lowercase letters, digits and hyphens, 31 at most. Starts with a letter. */
        @JsonProperty("name")
        public String name;
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
    }

    public static class AccountChange extends Data {
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
    }

    public static class Invitation extends Data {
        @JsonProperty("account")
        public Account account;
        @JsonProperty("token")
        public String token;
        /** The page of the web interface where it is accepted. */
        @JsonProperty("path")
        public String path;
        @JsonProperty("expires_at")
        public String expiresAt;
    }

    public static class InvitationToken extends Data {
        @JsonProperty("token")
        public String token;
    }

    public static class Invited extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
        @JsonProperty("expires_at")
        public String expiresAt;
    }

    public static class InvitationAccept extends Data {
        @JsonProperty("token")
        public String token;
        @JsonProperty("password")
        public String password;
    }

    public static class Token extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
        /** It is for an AI agent, which needs the approval of a person for most changes. */
        @JsonProperty("agent")
        public Boolean agent;
        /** This agent also needs one to deploy. */
        @JsonProperty("ask_to_deploy")
        public Boolean askToDeploy;
        /** This agent also needs one to start, stop and restart. */
        @JsonProperty("ask_to_operate")
        public Boolean askToOperate;
        /** The account that created it. Absent when it was created on the node itself. */
        @JsonProperty("owner")
        public String owner;
        @JsonProperty("created_at")
        public String createdAt;
        /** Absent when it never expires. */
        @JsonProperty("expires_at")
        public String expiresAt;
        /** To the minute. */
        @JsonProperty("last_used_at")
        public String lastUsedAt;
    }

    public static class TokenList extends Data {
        @JsonProperty("items")
        public List<Token> items;
    }

    public static class TokenCreate extends Data {
        /** As for an account. */
        @JsonProperty("name")
        public String name;
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
        /** How long it works. 90 by default, 0 for a token that never expires. */
        @JsonProperty("days")
        public Long days;
        /**
         * For an AI agent. Whatever its role, it only reads, starts, stops, restarts
         * and deploys by itself. As an administrator, it may also ask for the rest.
         */
        @JsonProperty("agent")
        public Boolean agent;
        /** With `agent`: it also asks before it deploys. */
        @JsonProperty("ask_to_deploy")
        public Boolean askToDeploy;
        /**
         * With `agent`: it also asks before it starts, stops or restarts, takes an
         * instance out of the traffic or puts it back, and cancels a deployment or a
         * routine.
         */
        @JsonProperty("ask_to_operate")
        public Boolean askToOperate;
    }

    public static class TokenCreated extends Data {
        @JsonProperty("token")
        public Token token;
        @JsonProperty("secret")
        public String secret;
    }

    /** Something that an AI agent asks for, and that a person accepts or refuses. */
    public static class Approval extends Data {
        @JsonProperty("id")
        public String id;
        /** The name of its token. */
        @JsonProperty("agent")
        public String agent;
        /** The operationId of the request. */
        @JsonProperty("action")
        public String action;
        /** What it is about, as in the audit log. */
        @JsonProperty("target")
        public String target;
        @JsonProperty("method")
        public String method;
        /** With its parameters, from the root of the API. */
        @JsonProperty("path")
        public String path;
        /** What the request holds, all of it. An agent cannot give a password, nor another secret. */
        @JsonProperty("body")
        public Map<String, Object> body;
        @JsonProperty("plan")
        public Plan plan;
        /** One of: waiting, running, done, failed, refused, expired, outdated. */
        @JsonProperty("status")
        public String status;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("expires_at")
        public String expiresAt;
        @JsonProperty("decided_at")
        public String decidedAt;
        @JsonProperty("decided_by")
        public Actor decidedBy;
        /** Why it was refused. */
        @JsonProperty("reason")
        public String reason;
        /** The operation that it started. */
        @JsonProperty("operation")
        public String operation;
        /** Why it failed. */
        @JsonProperty("error")
        public String error;
    }

    public static class ApprovalList extends Data {
        @JsonProperty("items")
        public List<Approval> items;
    }

    public static class ApprovalRefusal extends Data {
        /** The agent reads it. */
        @JsonProperty("reason")
        public String reason;
    }

    public static class AuditEntry extends Data {
        @JsonProperty("id")
        public Long id;
        @JsonProperty("time")
        public String time;
        @JsonProperty("actor")
        public Actor actor;
        /** One of: viewer, operator, admin. */
        @JsonProperty("role")
        public String role;
        /** The operationId of the request, or `closeConsole`. `askApproval` when an AI agent had to ask for it. */
        @JsonProperty("action")
        public String action;
        /** What it was about: an instance, an entrypoint, an account... */
        @JsonProperty("target")
        public String target;
        /** One of: done, running, refused, failed. */
        @JsonProperty("result")
        public String result;
        /** Why it was refused or failed, as the code of an Error. */
        @JsonProperty("code")
        public String code;
        @JsonProperty("message")
        public String message;
        /** The operation that it started. */
        @JsonProperty("operation")
        public String operation;
        /** One of: web, cli, api, socket. */
        @JsonProperty("via")
        public String via;
        /** The IP address of the caller. */
        @JsonProperty("address")
        public String address;
        /** The parameters that matter. Never a secret. */
        @JsonProperty("details")
        public Map<String, String> details;
    }

    public static class AuditList extends Data {
        @JsonProperty("items")
        public List<AuditEntry> items;
        /** What to give as `before` for the next page. Absent on the last one. */
        @JsonProperty("next")
        public Long next;
        /** How many entries fit the filters, `result` aside. */
        @JsonProperty("total")
        public Long total;
        /** How many of them were refused. */
        @JsonProperty("refused")
        public Long refused;
        /** Everyone that the log knows. */
        @JsonProperty("actors")
        public List<Actor> actors;
    }

    public static class Node extends Data {
        @JsonProperty("name")
        public String name;
        /** Its private address, in IPv4, on its way to the Internet. Absent when it has none. */
        @JsonProperty("address")
        public String address;
        @JsonProperty("version")
        public String version;
        @JsonProperty("engines")
        public List<EngineStatus> engines;
    }

    public static class EngineStatus extends Data {
        /** One of: docker, libvirt. */
        @JsonProperty("engine")
        public String engine;
        @JsonProperty("available")
        public Boolean available;
        /** False on a node that has no such engine: nothing is wrong, unless it has instances for it. */
        @JsonProperty("installed")
        public Boolean installed;
        @JsonProperty("version")
        public String version;
        @JsonProperty("error")
        public String error;
    }

    public static class Instance extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** One of: managed, external, orphan. */
        @JsonProperty("ownership")
        public String ownership;
        /** One of: creating, running, paused, restarting, stopping, stopped, failed, absent, unknown. */
        @JsonProperty("state")
        public String state;
        /** Empty for an external instance. */
        @JsonProperty("group")
        public String group;
        /** VirtualFleet's identifier. */
        @JsonProperty("id")
        public String id;
        @JsonProperty("engine_id")
        public String engineId;
        /** Docker Compose project. */
        @JsonProperty("project")
        public String project;
        @JsonProperty("image")
        public String image;
        /** 0 means no limit. */
        @JsonProperty("vcpu")
        public Double vcpu;
        /** 0 means no limit. */
        @JsonProperty("memory")
        public Long memory;
        @JsonProperty("addresses")
        public List<String> addresses;
        @JsonProperty("ports")
        public List<Port> ports;
        /**
         * How the real state and settings differ from the wanted ones. Never corrected on
         * its own. It only counts the environment variables, which may be secret.
         */
        @JsonProperty("drift")
        public String drift;
        /**
         * Absent without a health check.
         * One of: starting, healthy, unhealthy.
         */
        @JsonProperty("health")
        public String health;
        @JsonProperty("created_at")
        public String createdAt;
        /** The instance that this one is a replica of, if any. */
        @JsonProperty("origin")
        public String origin;
        /** The container whose network this one uses, if any. */
        @JsonProperty("holder")
        public String holder;
        /** The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt. */
        @JsonProperty("parent")
        public String parent;
        /**
         * The types of the instances that VirtualFleet can create inside it.
         * One of: vm, ctr.
         */
        @JsonProperty("inside")
        public List<String> inside;
        @JsonProperty("description")
        public String description;
        @JsonProperty("tags")
        public List<String> tags;
        /** It cannot be deleted. */
        @JsonProperty("protected")
        public Boolean protected_;
        /** Some of its settings wait for its next start. */
        @JsonProperty("pending")
        public Boolean pending;
        /**
         * The database of this container, that nothing exports before its backups yet.
         * Give it to `backup_export`, or `none` to refuse.
         * One of: postgresql, mariadb.
         */
        @JsonProperty("exportable")
        public String exportable;
    }

    public static class InstanceList extends Data {
        @JsonProperty("items")
        public List<Instance> items;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class InstanceDetail extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** One of: managed, external, orphan. */
        @JsonProperty("ownership")
        public String ownership;
        /** One of: creating, running, paused, restarting, stopping, stopped, failed, absent, unknown. */
        @JsonProperty("state")
        public String state;
        /** Empty for an external instance. */
        @JsonProperty("group")
        public String group;
        /** VirtualFleet's identifier. */
        @JsonProperty("id")
        public String id;
        @JsonProperty("engine_id")
        public String engineId;
        /** Docker Compose project. */
        @JsonProperty("project")
        public String project;
        @JsonProperty("image")
        public String image;
        /** 0 means no limit. */
        @JsonProperty("vcpu")
        public Double vcpu;
        /** 0 means no limit. */
        @JsonProperty("memory")
        public Long memory;
        @JsonProperty("addresses")
        public List<String> addresses;
        @JsonProperty("ports")
        public List<Port> ports;
        /**
         * How the real state and settings differ from the wanted ones. Never corrected on
         * its own. It only counts the environment variables, which may be secret.
         */
        @JsonProperty("drift")
        public String drift;
        /**
         * Absent without a health check.
         * One of: starting, healthy, unhealthy.
         */
        @JsonProperty("health")
        public String health;
        @JsonProperty("created_at")
        public String createdAt;
        /** The instance that this one is a replica of, if any. */
        @JsonProperty("origin")
        public String origin;
        /** The container whose network this one uses, if any. */
        @JsonProperty("holder")
        public String holder;
        /** The instance that this one runs in, if any. Its name then starts with the one of its parent, such as home/mqtt. */
        @JsonProperty("parent")
        public String parent;
        /**
         * The types of the instances that VirtualFleet can create inside it.
         * One of: vm, ctr.
         */
        @JsonProperty("inside")
        public List<String> inside;
        @JsonProperty("description")
        public String description;
        @JsonProperty("tags")
        public List<String> tags;
        /** It cannot be deleted. */
        @JsonProperty("protected")
        public Boolean protected_;
        /** Some of its settings wait for its next start. */
        @JsonProperty("pending")
        public Boolean pending;
        /**
         * The database of this container, that nothing exports before its backups yet.
         * Give it to `backup_export`, or `none` to refuse.
         * One of: postgresql, mariadb.
         */
        @JsonProperty("exportable")
        public String exportable;
        /** One of: creating, running, paused, restarting, stopping, stopped, failed, absent, unknown. */
        @JsonProperty("wanted_state")
        public String wantedState;
        /** What VirtualFleet was asked for. Only for an administrator, since it may hold secrets. */
        @JsonProperty("settings")
        public InstanceSettings settings;
        @JsonProperty("started_at")
        public String startedAt;
        @JsonProperty("restart")
        public String restart;
        /** How many times the restart policy has started the container again. */
        @JsonProperty("restarts")
        public Long restarts;
        @JsonProperty("last_exit")
        public Exit lastExit;
        @JsonProperty("networks")
        public List<Attachment> networks;
        @JsonProperty("volumes")
        public List<Mount> volumes;
        @JsonProperty("usage")
        public Usage usage;
        /**
         * The account of a VM, or the one that runs the program of a
         * container. Absent when it is not known, or root in a container.
         */
        @JsonProperty("user")
        public String user;
        /** The engines that it runs, for VirtualFleet to manage the instances inside it. */
        @JsonProperty("engines")
        public List<InnerEngine> engines;
        /**
         * Whether the account of a VM has a password: without one, its consoles let nobody in. Absent when VirtualFleet
         * did not make this account, as in a VM that was adopted or that started from an ISO.
         */
        @JsonProperty("password_login")
        public Boolean passwordLogin;
        /**
         * Whether the QEMU guest agent answers in a VM that runs. `none`: the
         * VM has no channel for it. Without it, the access cannot change.
         * One of: ready, silent, none.
         */
        @JsonProperty("guest_agent")
        public String guestAgent;
        /**
         * The consoles that the caller can open when it runs. An instance
         * that VirtualFleet does not manage has none.
         * One of: screen, serial, shell.
         */
        @JsonProperty("consoles")
        public List<String> consoles;
        /** The scripts that it was created with, in order. */
        @JsonProperty("scripts")
        public List<ScriptRun> scripts;
        /** Latest operations, most recent first. */
        @JsonProperty("operations")
        public List<Operation> operations;
        /** Latest engine events since the server started, most recent first. */
        @JsonProperty("events")
        public List<Event> events;
    }

    public static class InnerEngine extends Data {
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** One of: docker, libvirt. */
        @JsonProperty("engine")
        public String engine;
        /**
         * `off` when the instance is stopped, `failed` when its engine does not
         * answer. A VM that did not get what it needs when it was created must
         * run the script of `GET /instances/{name}/setup` once.
         * One of: ready, off, failed.
         */
        @JsonProperty("state")
        public String state;
        @JsonProperty("error")
        public String error;
    }

    public static class Image extends Data {
        /** What `image` takes at the creation. */
        @JsonProperty("name")
        public String name;
        /** VM only: the name of the system. */
        @JsonProperty("title")
        public String title;
        /** Written by the author of the image. */
        @JsonProperty("description")
        public String description;
        /** Containers only: an official image of Docker Hub. */
        @JsonProperty("official")
        public Boolean official;
        /** VM only: the account that the image creates by itself. */
        @JsonProperty("user")
        public String user;
    }

    public static class ImageList extends Data {
        @JsonProperty("items")
        public List<Image> items;
    }

    /** How the program of a container ended. Absent while it runs, and for a VM. */
    public static class Exit extends Data {
        /** 0 when the program ended without an error. */
        @JsonProperty("code")
        public Long code;
        @JsonProperty("out_of_memory")
        public Boolean outOfMemory;
        @JsonProperty("at")
        public String at;
    }

    public static class LogLine extends Data {
        /** Absent for a VM. */
        @JsonProperty("time")
        public String time;
        /** One of: stdout, stderr. */
        @JsonProperty("source")
        public String source;
        /** May hold terminal escape sequences. Cut after 16 KiB. */
        @JsonProperty("text")
        public String text;
    }

    public static class LogList extends Data {
        @JsonProperty("items")
        public List<LogLine> items;
    }

    public static class Attachment extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("address")
        public String address;
        @JsonProperty("mac")
        public String mac;
        /** VM only. The address that the network keeps for this card. It may only take it at its next start. */
        @JsonProperty("reserved")
        public String reserved;
        /** VM only. The address that its system was given when it was created. */
        @JsonProperty("fixed")
        public String fixed;
    }

    public static class Usage extends Data {
        /** CPU time used since the start. */
        @JsonProperty("cpu_seconds")
        public Double cpuSeconds;
        @JsonProperty("memory")
        public Long memory;
        /** Space taken by the disks of a VM. */
        @JsonProperty("disk")
        public Long disk;
    }

    public static class Security extends Data {
        /** When the ports and the firewalls were read. */
        @JsonProperty("checked_at")
        public String checkedAt;
        /** The programs are not known: the service that looks as root is not installed. */
        @JsonProperty("nameless")
        public Boolean nameless;
        /** Why the node could not be looked at. Its ports are then missing. */
        @JsonProperty("problem")
        public String problem;
        /** Those of the node that the whole Internet may reach. */
        @JsonProperty("public_addresses")
        public List<String> publicAddresses;
        @JsonProperty("firewall")
        public NodeFirewall firewall;
        /** Why the firewall of the VMs does not work. Absent when it does. */
        @JsonProperty("vm_firewall_problem")
        public String vmFirewallProblem;
        /** What answers on the node, from the most exposed. */
        @JsonProperty("ports")
        public List<ExposedPort> ports;
        @JsonProperty("networks")
        public List<ExposedNetwork> networks;
        @JsonProperty("vms")
        public List<GuardedVM> vms;
        /** What should be corrected, from the worst. Those that are accepted come last. */
        @JsonProperty("points")
        public List<SecurityPoint> points;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class NodeFirewall extends Data {
        /** The program that holds the rules, such as `ufw`, `firewalld`, `nftables` or `iptables`. Absent when there is none. */
        @JsonProperty("manager")
        public String manager;
        /** One of: open, closed, partly. */
        @JsonProperty("ipv4")
        public String ipv4;
        /** One of: open, closed, partly. */
        @JsonProperty("ipv6")
        public String ipv6;
        /** Why its rules cannot be read. */
        @JsonProperty("problem")
        public String problem;
    }

    public static class ExposedPort extends Data {
        /** One of: tcp, udp. */
        @JsonProperty("protocol")
        public String protocol;
        @JsonProperty("port")
        public Long port;
        /** Where it answers. `0.0.0.0` and `::` are all the addresses of the node. */
        @JsonProperty("addresses")
        public List<String> addresses;
        /** The only interface where it answers, when there is one. */
        @JsonProperty("link")
        public String link;
        /** Absent when it is not known. */
        @JsonProperty("program")
        public String program;
        /** The service of systemd that runs it. */
        @JsonProperty("unit")
        public String unit;
        /** The container that answers. */
        @JsonProperty("instance")
        public String instance;
        /** The one that answers, such as `PostgreSQL`. */
        @JsonProperty("database")
        public String database;
        /** Those on this port. */
        @JsonProperty("entrypoints")
        public List<String> entrypoints;
        /** The web interface of VirtualFleet answers on it. */
        @JsonProperty("interface")
        public Boolean interface_;
        /** One of: node, local, internet. */
        @JsonProperty("zone")
        public String zone;
        /** Not everybody of the zone may reach it, or it is not sure. */
        @JsonProperty("partly")
        public Boolean partly;
        /** A firewall closes it to others, who could reach it otherwise. */
        @JsonProperty("filtered")
        public Boolean filtered;
    }

    public static class ExposedNetwork extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: docker, libvirt. */
        @JsonProperty("engine")
        public String engine;
        /** One of: nat, isolated, bridge. */
        @JsonProperty("kind")
        public String kind;
        /** Its instances may be reached without going through the node. */
        @JsonProperty("direct")
        public Boolean direct;
    }

    public static class GuardedVM extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("managed")
        public Boolean managed;
        /** The firewall of VirtualFleet refuses what comes in. */
        @JsonProperty("guarded")
        public Boolean guarded;
        /** The ports that it lets in. */
        @JsonProperty("open")
        public List<String> open;
        /** The networks where others reach it without going through the node. */
        @JsonProperty("direct")
        public List<String> direct;
    }

    /** Something to correct. Only what suits its kind is present. */
    public static class SecurityPoint extends Data {
        /** It stays the same as long as the point is about the same thing. */
        @JsonProperty("id")
        public String id;
        /**
         * `database_exposed`: others than the node reach it. `docker_exposed`: others
         * may give orders to Docker. `vm_unguarded`: every port of a VM can be
         * reached. `container_control`: it has as much power as the root of the
         * node. `entrypoint_plain`: it is public, without HTTPS.
         * `admin_without_totp`: an administrator has no double authentication.
         * `token_endless`: a token of an administrator never ends.
         * `update_available`: of VirtualFleet. `images_behind`: containers do not run
         * the latest version of their images. `node_unfiltered`: the node has a
         * public address and no firewall.
         * One of: database_exposed, docker_exposed, vm_unguarded, container_control, entrypoint_plain, admin_without_totp, token_endless, update_available, images_behind, node_unfiltered.
         */
        @JsonProperty("kind")
        public String kind;
        /** One of: high, medium, low. */
        @JsonProperty("severity")
        public String severity;
        @JsonProperty("instance")
        public String instance;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("entrypoint")
        public String entrypoint;
        @JsonProperty("account")
        public String account;
        @JsonProperty("token")
        public String token;
        /** That answers, when it is not in an instance. */
        @JsonProperty("program")
        public String program;
        @JsonProperty("database")
        public String database;
        /** Such as `5432/tcp`. */
        @JsonProperty("ports")
        public List<String> ports;
        /** One of: node, local, internet. */
        @JsonProperty("zone")
        public String zone;
        /** Not everybody of the zone, or it is not sure. */
        @JsonProperty("partly")
        public Boolean partly;
        @JsonProperty("networks")
        public List<String> networks;
        /**
         * `docker`: it has the socket of Docker.
         * One of: privileged, docker.
         */
        @JsonProperty("power")
        public String power;
        /** The one that can be installed. */
        @JsonProperty("version")
        public String version;
        @JsonProperty("images")
        public List<String> images;
        @JsonProperty("accepted")
        public RiskAcceptance accepted;
    }

    public static class RiskAcceptance extends Data {
        @JsonProperty("reason")
        public String reason;
        @JsonProperty("by")
        public Actor by;
        @JsonProperty("at")
        public String at;
        /** False once the situation changed: the point is to correct again. */
        @JsonProperty("current")
        public Boolean current;
    }

    /** Something that deserves a look. Only what suits its kind is present. */
    public static class Alert extends Data {
        @JsonProperty("id")
        public String id;
        /** One of: stopped, health, drift, storage, memory, operation, certificate, entrypoint, deployment, repository, version, script, routine, subdomain, firewall, backup, channel, suggestion, connections, image, approval, security. */
        @JsonProperty("kind")
        public String kind;
        @JsonProperty("since")
        public String since;
        @JsonProperty("seen_at")
        public String seenAt;
        @JsonProperty("instance")
        public String instance;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("storage")
        public String storage;
        /**
         * Why the instance stopped. Absent when nothing tells.
         * One of: out_of_memory, error, crash.
         */
        @JsonProperty("reason")
        public String reason;
        @JsonProperty("exit_code")
        public Long exitCode;
        /** The instance came back by itself. */
        @JsonProperty("restarted")
        public Boolean restarted;
        /** Time of the last stop. */
        @JsonProperty("last_at")
        public String lastAt;
        @JsonProperty("drift")
        public String drift;
        /** Of notifications. */
        @JsonProperty("channel")
        public String channel;
        /** Absent from an alert of kind `certificate` or `entrypoint` when it is about the web interface. */
        @JsonProperty("entrypoint")
        public String entrypoint;
        /** One of: create, start, stop, restart, delete, change, clone, restore, adopt, settle, release, backup, recover, snapshot, revert, drop-snapshot. */
        @JsonProperty("action")
        public String action;
        /** What went wrong. */
        @JsonProperty("error")
        public String error;
        /** Of a certificate. Absent when there is none. */
        @JsonProperty("expires_at")
        public String expiresAt;
        @JsonProperty("percent")
        public Long percent;
        @JsonProperty("threshold")
        public Long threshold;
        @JsonProperty("app")
        public String app;
        @JsonProperty("script")
        public String script;
        @JsonProperty("routine")
        public String routine;
        /** The number of the one that failed. */
        @JsonProperty("execution")
        public Long execution;
        /** Of the backups. Alone, it is the schedule that cannot run. */
        @JsonProperty("schedule")
        public String schedule;
        /** Where the backup was going. */
        @JsonProperty("destination")
        public String destination;
        /** The version that failed. */
        @JsonProperty("release")
        public Long release;
        /** Of a subdomain. */
        @JsonProperty("host")
        public String host;
        /**
         * The serious ones of the security, each with its kind, a space, then what it is
         * about. Only administrators have them.
         */
        @JsonProperty("points")
        public List<String> points;
        /** The storage is about to be full, there is no valid certificate, or a database is about to refuse connections. */
        @JsonProperty("critical")
        public Boolean critical;
        /** Connections of the database. */
        @JsonProperty("used")
        public Long used;
        /** Connections that the database accepts. */
        @JsonProperty("limit")
        public Long limit;
        /** Of a backup that ended well: only the export before it failed. */
        @JsonProperty("export")
        public Boolean export;
        /** Of a backup that ended well: a copy restored from it does not start. */
        @JsonProperty("trial")
        public Boolean trial;
        /** PgBouncer already shares the connections of the database. */
        @JsonProperty("pooled")
        public Boolean pooled;
        /** The images that have a newer version. */
        @JsonProperty("images")
        public List<String> images;
        /** The containers that do not run it. */
        @JsonProperty("containers")
        public List<String> containers;
        /** The AI agent that asks for something. */
        @JsonProperty("agent")
        public String agent;
        /** The ID of what it asks for. */
        @JsonProperty("approval")
        public String approval;
        /** The operationId of what it asks for. */
        @JsonProperty("request")
        public String request;
        /** What this is about. */
        @JsonProperty("target")
        public String target;
    }

    public static class AlertList extends Data {
        @JsonProperty("items")
        public List<Alert> items;
    }

    public static class Settings extends Data {
        @JsonProperty("alerts")
        public AlertSettings alerts;
        /** How long the load is remembered. */
        @JsonProperty("history_days")
        public Long historyDays;
        /** How long a console stays open when nobody uses it. */
        @JsonProperty("console_idle_minutes")
        public Long consoleIdleMinutes;
        /** Look for a new version of VirtualFleet every day. */
        @JsonProperty("check_updates")
        public Boolean checkUpdates;
        /**
         * In bytes, the room that what the builds of VirtualFleet left may take on the
         * node and in the VM of each project: 0 for no limit. After a build, the oldest
         * steps beyond it are deleted.
         */
        @JsonProperty("build_cache_limit")
        public Long buildCacheLimit;
        /** How long the visits of the entrypoints are kept. */
        @JsonProperty("visits_months")
        public Long visitsMonths;
        /** In bytes, the room that the visits may take: the oldest days then go first. */
        @JsonProperty("visits_limit")
        public Long visitsLimit;
        /**
         * Tell the country, the city and the Internet provider of the visitors. The node
         * downloads the base of DB-IP each month, as soon as an entrypoint counts its
         * visits. No address leaves the node.
         */
        @JsonProperty("visits_places")
        public Boolean visitsPlaces;
        @JsonProperty("interface")
        public InterfaceAccess interface_;
        @JsonProperty("heartbeat")
        public Heartbeat heartbeat;
    }

    public static class AlertSettings extends Data {
        @JsonProperty("storage_percent")
        public Long storagePercent;
        /** Of the node. */
        @JsonProperty("memory_percent")
        public Long memoryPercent;
        /** How long the memory must stay above. */
        @JsonProperty("memory_minutes")
        public Long memoryMinutes;
        /** Of those that a PostgreSQL of the catalog accepts. */
        @JsonProperty("connections_percent")
        public Long connectionsPercent;
        /** Tell when an instance stops unexpectedly. */
        @JsonProperty("stopped")
        public Boolean stopped;
        /** Tell when a health check fails. */
        @JsonProperty("health")
        public Boolean health;
        /** Tell when an instance is no longer as asked. */
        @JsonProperty("drift")
        public Boolean drift;
        /** Tell when an operation fails. */
        @JsonProperty("operation")
        public Boolean operation;
        /** Tell when a certificate is refused or expires soon. */
        @JsonProperty("certificate")
        public Boolean certificate;
        /** Tell when no instance answers behind an entrypoint. */
        @JsonProperty("entrypoint")
        public Boolean entrypoint;
        /** Tell when a backup fails or is damaged. */
        @JsonProperty("backup")
        public Boolean backup;
        /**
         * Tell when a container does not run the latest version of its
         * image. While it is on, the registries are asked once a day.
         */
        @JsonProperty("image")
        public Boolean image;
        /** Tell when something serious exposes the node. */
        @JsonProperty("security")
        public Boolean security;
    }

    /**
     * The sign of life that the node sends to a monitor outside of it, which tells when it
     * stops. Nothing about the node goes with it.
     */
    public static class Heartbeat extends Data {
        /** Of the address that is called: empty when there is none. The address itself is a secret, and never comes out. */
        @JsonProperty("host")
        public String host;
        @JsonProperty("every_minutes")
        public Long everyMinutes;
        /** Of the last call that went through. */
        @JsonProperty("sent_at")
        public String sentAt;
        /** Why the last call did not go through. */
        @JsonProperty("error")
        public String error;
        @JsonProperty("failing_since")
        public String failingSince;
    }

    public static class Updates extends Data {
        /** The one that runs, such as v1.0.1. */
        @JsonProperty("version")
        public String version;
        @JsonProperty("commit")
        public String commit;
        /** False for a version built by hand. It has the name of its commit, and cannot be compared with those that are published. */
        @JsonProperty("published")
        public Boolean published;
        /** The last one that was published, such as 1.0.1. Absent until a look succeeds. */
        @JsonProperty("latest")
        public String latest;
        /** Whether the last one that was published is newer than the one that runs. */
        @JsonProperty("available")
        public Boolean available;
        /** Whether apt follows the repository of VirtualFleet on this node. */
        @JsonProperty("repository")
        public Boolean repository;
        /** Whether the node looks for a new version every day. */
        @JsonProperty("automatic")
        public Boolean automatic;
        /** When the last version was read. */
        @JsonProperty("checked_at")
        public String checkedAt;
        /** Why the last look failed. */
        @JsonProperty("error")
        public String error;
        /** Whether this node can install a new version by itself. It takes the package and systemd. */
        @JsonProperty("installable")
        public Boolean installable;
        @JsonProperty("attempt")
        public UpdateAttempt attempt;
    }

    /** The update that goes on, or the last one as long as it is news. */
    public static class UpdateAttempt extends Data {
        @JsonProperty("from")
        public String from;
        @JsonProperty("to")
        public String to;
        /**
         * `installing` lasts until the new version answers, and the server is away for a
         * part of it. `failed` means that nothing has changed, `returned` that the old
         * version is back, and `broken` that someone has to look at the node.
         * One of: downloading, installing, returning, done, failed, returned, broken.
         */
        @JsonProperty("phase")
        public String phase;
        /**
         * Why it did not succeed. `silent`: the new version did not answer in time. `replaced`: someone installed another version meanwhile.
         * One of: download, prepare, install, silent, interrupted, replaced.
         */
        @JsonProperty("cause")
        public String cause;
        /** What the node says about it, for the administrators only. */
        @JsonProperty("message")
        public String message;
        @JsonProperty("started_at")
        public String startedAt;
        @JsonProperty("ended_at")
        public String endedAt;
    }

    public static class UpdateInstall extends Data {
        /** The last one that was published, such as 1.3.1: it must still be the last one. */
        @JsonProperty("version")
        public String version;
        /** The one of the account. A dry run does not need it. */
        @JsonProperty("password")
        public String password;
        /** Of the authenticator app, or a recovery code. Only with the double authentication. */
        @JsonProperty("code")
        public String code;
    }

    public static class Sharing extends Data {
        /**
         * Undecided until an administrator answers, and again if more is sent than what was agreed to.
         * One of: undecided, on, off.
         */
        @JsonProperty("statistics")
        public String statistics;
        /** Whether the errors of VirtualFleet itself are sent without asking. */
        @JsonProperty("errors")
        public Boolean errors;
        /** Whether it is time to ask about the statistics: nobody answered, and the node has been in use for a week. */
        @JsonProperty("ask")
        public Boolean ask;
        /** False for a version built by hand. It sends nothing. */
        @JsonProperty("published")
        public Boolean published;
        /** Who receives them. */
        @JsonProperty("site")
        public String site;
        @JsonProperty("report")
        public StatisticsReport report;
        @JsonProperty("problem")
        public ProblemReport problem;
        /** When the last statistics left. */
        @JsonProperty("sent_at")
        public String sentAt;
        /** Why the last statistics did not leave. */
        @JsonProperty("error")
        public String error;
        /** How many nodes sent theirs in the last full week. Absent when they are too few to tell, or not known yet. */
        @JsonProperty("installations")
        public Long installations;
    }

    public static class SharingChange extends Data {
        @JsonProperty("statistics")
        public Boolean statistics;
        @JsonProperty("errors")
        public Boolean errors;
    }

    /** All that the weekly statistics hold. No identifier, no name, no address. */
    public static class StatisticsReport extends Data {
        @JsonProperty("format")
        public Long format;
        @JsonProperty("version")
        public String version;
        /** Such as debian 13, or other for a rare one. */
        @JsonProperty("system")
        public String system;
        @JsonProperty("architecture")
        public String architecture;
        /** A range: 0, 1-5, 6-20 or 20+. */
        @JsonProperty("vms")
        public String vms;
        @JsonProperty("containers")
        public String containers;
        @JsonProperty("apps")
        public String apps;
        /** Those in use, among git, catalog, backups, groups, routines and internet. */
        @JsonProperty("features")
        public List<String> features;
        /** Whether this node never sent any. */
        @JsonProperty("first")
        public Boolean first;
    }

    /** All that an error holds when it is sent without anyone reading it. No message, no line of the log. */
    public static class ProblemReport extends Data {
        @JsonProperty("format")
        public Long format;
        @JsonProperty("version")
        public String version;
        @JsonProperty("system")
        public String system;
        @JsonProperty("architecture")
        public String architecture;
        /** One of a fixed list, such as nil-pointer. */
        @JsonProperty("kind")
        public String kind;
        /** Places in the code of VirtualFleet, or the operation that failed. */
        @JsonProperty("where")
        public List<String> where;
    }

    public static class ReportDraft extends Data {
        @JsonProperty("version")
        public String version;
        @JsonProperty("system")
        public String system;
        @JsonProperty("architecture")
        public String architecture;
        @JsonProperty("details")
        public String details;
    }

    public static class Report extends Data {
        /** What happened. */
        @JsonProperty("message")
        public String message;
        /** Those of the draft, as you changed them. */
        @JsonProperty("details")
        public String details;
        /** To get an answer. The project uses it for nothing else. */
        @JsonProperty("email")
        public String email;
        /** One of: fr, en. */
        @JsonProperty("language")
        public String language;
    }

    /**
     * The domain of the web interface and of this API, on port 443, next to the
     * entrypoints. The address given to `vfctl serve` always works as well, with
     * the certificate that VirtualFleet signed.
     */
    public static class InterfaceAccess extends Data {
        /** Empty when there is none. */
        @JsonProperty("host")
        public String host;
        /**
         * `auto`: from an authority, `own`: given by the user, `virtualfleet`: signed by VirtualFleet, so that browsers warn.
         * One of: auto, own, virtualfleet.
         */
        @JsonProperty("source")
        public String source;
        /** Why the interface does not answer on its domain. */
        @JsonProperty("problem")
        public String problem;
        @JsonProperty("certificate")
        public EntrypointCertificate certificate;
        /** Who issues the automatic certificates. */
        @JsonProperty("authority")
        public String authority;
        /**
         * Whether the Internet may use this domain. It then asks everyone for the
         * double authentication, and refuses the administration token, the
         * invitations and the creation of the first account. Else, it only
         * answers the local network.
         */
        @JsonProperty("open")
        public Boolean open;
        @JsonProperty("reach")
        public EntrypointReach reach;
    }

    /** What is absent does not change. */
    public static class SettingsChange extends Data {
        @JsonProperty("alerts")
        public AlertSettingsChange alerts;
        @JsonProperty("history_days")
        public Long historyDays;
        @JsonProperty("console_idle_minutes")
        public Long consoleIdleMinutes;
        @JsonProperty("check_updates")
        public Boolean checkUpdates;
        @JsonProperty("build_cache_limit")
        public Long buildCacheLimit;
        @JsonProperty("visits_months")
        public Long visitsMonths;
        @JsonProperty("visits_limit")
        public Long visitsLimit;
        @JsonProperty("visits_places")
        public Boolean visitsPlaces;
        /** The sign of life. A new address is kept once a first call went through. */
        @JsonProperty("heartbeat")
        public HeartbeatChange heartbeat;
        /** An automatic certificate means accepting the terms of the authority. */
        @JsonProperty("interface")
        public InterfaceChange interface_;
    }

    public static class AlertSettingsChange extends Data {
        @JsonProperty("storage_percent")
        public Long storagePercent;
        @JsonProperty("memory_percent")
        public Long memoryPercent;
        @JsonProperty("memory_minutes")
        public Long memoryMinutes;
        @JsonProperty("connections_percent")
        public Long connectionsPercent;
        @JsonProperty("stopped")
        public Boolean stopped;
        @JsonProperty("health")
        public Boolean health;
        @JsonProperty("drift")
        public Boolean drift;
        @JsonProperty("operation")
        public Boolean operation;
        @JsonProperty("certificate")
        public Boolean certificate;
        @JsonProperty("entrypoint")
        public Boolean entrypoint;
        @JsonProperty("backup")
        public Boolean backup;
        @JsonProperty("image")
        public Boolean image;
        @JsonProperty("security")
        public Boolean security;
    }

    /** The sign of life. A new address is kept once a first call went through. */
    public static class HeartbeatChange extends Data {
        /** The address to call, with a GET. It is a secret. Empty to stop. */
        @JsonProperty("url")
        public String url;
        @JsonProperty("every_minutes")
        public Long everyMinutes;
    }

    /** An automatic certificate means accepting the terms of the authority. */
    public static class InterfaceChange extends Data {
        /** Empty to have no domain. */
        @JsonProperty("host")
        public String host;
        /** Lets the Internet in. It takes a certificate that the browsers know, and an administrator with the double authentication. */
        @JsonProperty("open")
        public Boolean open;
        /** Automatic at first. An empty object chooses the one that VirtualFleet signs. */
        @JsonProperty("certificate")
        public CertificateSource certificate;
    }

    public static class Load extends Data {
        @JsonProperty("time")
        public String time;
        /** Absent when the system of the node cannot be measured. */
        @JsonProperty("node")
        public NodeLoad node;
        @JsonProperty("storage")
        public List<StorageLoad> storage;
        /** Only those that run. */
        @JsonProperty("instances")
        public List<InstanceLoad> instances;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class NodeLoad extends Data {
        @JsonProperty("cores")
        public Long cores;
        @JsonProperty("cpu")
        public Double cpu;
        /** Bytes in use, without the cache. */
        @JsonProperty("memory")
        public Long memory;
        @JsonProperty("memory_total")
        public Long memoryTotal;
        @JsonProperty("network")
        public NetworkLoad network;
        @JsonProperty("disk")
        public DiskLoad disk;
    }

    /** A space that fills up as a whole, whatever is kept there. */
    public static class StorageLoad extends Data {
        /** Mount point, or name of a libvirt pool. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("uses")
        public List<StorageUse> uses;
        @JsonProperty("used")
        public Long used;
        @JsonProperty("capacity")
        public Long capacity;
        /** When it will be full at the pace of the last 30 days. Absent when nothing can be foreseen, or not within a year. */
        @JsonProperty("full_at")
        public String fullAt;
    }

    public static class StorageUse extends Data {
        /** One of: docker, libvirt. */
        @JsonProperty("engine")
        public String engine;
        /** Name of the libvirt pool. */
        @JsonProperty("name")
        public String name;
    }

    public static class InstanceLoad extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("cpu")
        public Double cpu;
        /** In cores. Absent without a limit. */
        @JsonProperty("cpu_limit")
        public Double cpuLimit;
        /** Bytes in use, without the cache. */
        @JsonProperty("memory")
        public Long memory;
        /** Absent without a limit. */
        @JsonProperty("memory_limit")
        public Long memoryLimit;
        /** Memory that the node cannot use for anything else. */
        @JsonProperty("resident")
        public Long resident;
        @JsonProperty("network")
        public NetworkLoad network;
        @JsonProperty("disk")
        public DiskLoad disk;
    }

    /** Bytes per second. Absent when unknown, as for a container on the network of the host. */
    public static class NetworkLoad extends Data {
        @JsonProperty("received")
        public Double received;
        @JsonProperty("sent")
        public Double sent;
    }

    /** Bytes per second. */
    public static class DiskLoad extends Data {
        @JsonProperty("read")
        public Double read;
        @JsonProperty("written")
        public Double written;
    }

    public static class History extends Data {
        /** Time of the first point. */
        @JsonProperty("from")
        public String from;
        /** Seconds between two points. */
        @JsonProperty("step")
        public Long step;
        /** Only the metrics that have at least one point. */
        @JsonProperty("series")
        public List<Series> series;
    }

    public static class Series extends Data {
        /**
         * `cpu` is in cores, `memory` and `used` in bytes, the network and the
         * disk in bytes per second. For an entrypoint, `requests` and `errors`
         * are per second, `active` counts the requests in progress and
         * `latency` is what 95 % of the requests do not exceed, in seconds.
         * One of: cpu, memory, network_in, network_out, disk_read, disk_write, used, requests, errors, active, latency.
         */
        @JsonProperty("metric")
        public String metric;
        /** One value per point. Null where nothing was measured. */
        @JsonProperty("mean")
        public List<Double> mean;
        /** The highest measure of each point. */
        @JsonProperty("peak")
        public List<Double> peak;
    }

    public static class Port extends Data {
        /** Every address when empty. */
        @JsonProperty("host_ip")
        public String hostIp;
        /** 0 lets the engine choose. */
        @JsonProperty("host")
        public Long host;
        @JsonProperty("container")
        public Long container;
        /** One of: tcp, udp. */
        @JsonProperty("protocol")
        public String protocol;
    }

    public static class Mount extends Data {
        /** A volume name, or an absolute host path. */
        @JsonProperty("source")
        public String source;
        @JsonProperty("target")
        public String target;
        @JsonProperty("read_only")
        public Boolean readOnly;
        /** Only this file or directory of the volume. */
        @JsonProperty("subpath")
        public String subpath;
    }

    /**
     * Everything that can be chosen about an instance. What is missing has its
     * default value. Some settings only apply to a VM, or to a container: they
     * are refused elsewhere.
     */
    public static class InstanceSettings extends Data {
        /**
         * A container image. For a VM, what its source tells: a name of the
         * catalog such as debian-13 or debian-13&#64;0a1b2c3d4e5f for one version, or
         * the address of a qcow2 image with cloud-init, https://host/file.qcow2,
         * and #sha256=HEX to check it; the address of an ISO, or its name in a
         * pool; the name of an existing disk, as POOL/NAME.
         */
        @JsonProperty("image")
        public String image;
        @JsonProperty("description")
        public String description;
        @JsonProperty("tags")
        public List<String> tags;
        /** A limit for a container, 0 for none. */
        @JsonProperty("vcpu")
        public Double vcpu;
        /** In bytes. A limit for a container, 0 for none. */
        @JsonProperty("memory")
        public Long memory;
        /** The cores it may use, such as 2-3 or 0,2. */
        @JsonProperty("cpuset")
        public String cpuset;
        /** Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names. */
        @JsonProperty("network")
        public String network;
        /** A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot. */
        @JsonProperty("ip")
        public String ip;
        /** A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not. */
        @JsonProperty("ip6")
        public String ip6;
        @JsonProperty("dns")
        public List<String> dns;
        /** The name of the instance when empty. */
        @JsonProperty("hostname")
        public String hostname;
        /** Ports of the node that lead to the instance. For a VM, in TCP only. */
        @JsonProperty("ports")
        public List<Port> ports;
        /** The account created on the first boot of a VM, or the one that runs the program of a container. */
        @JsonProperty("user")
        public String user;
        /** Refuse to delete it. */
        @JsonProperty("protected")
        public Boolean protected_;
        /** The instances that start before this one, when several start: those of a group, or the VMs with the node. */
        @JsonProperty("after")
        public List<String> after;
        /** Seconds to wait before its start then, once those have started. 3600 at most. */
        @JsonProperty("delay")
        public Long delay;
        /** Seconds to wait for a clean stop before forcing it, 30 by default. */
        @JsonProperty("stop_timeout")
        public Long stopTimeout;
        /** Container only. */
        @JsonProperty("env")
        public Map<String, String> env;
        /**
         * Container only. More variables, whose values are those of secrets of its
         * group: it gives the name of the secret of each one. A variable is here or in
         * `env`: the last choice counts.
         */
        @JsonProperty("env_secrets")
        public Map<String, String> envSecrets;
        /**
         * Container only. The secrets of its group that it reads in files, which the
         * variables of the container do not show. It gives the name of the secret of
         * each path, such as `/run/secrets/db-password`. The files are read-only, and
         * any account of the container can read them.
         */
        @JsonProperty("file_secrets")
        public Map<String, String> fileSecrets;
        /** Container only. */
        @JsonProperty("volumes")
        public List<Mount> volumes;
        /** Container only. */
        @JsonProperty("command")
        public List<String> command;
        /** Container only. */
        @JsonProperty("entrypoint")
        public List<String> entrypoint;
        /**
         * Container only.
         * One of: no, always, on-failure, unless-stopped.
         */
        @JsonProperty("restart")
        public String restart;
        /**
         * Container only. When to download the image.
         * One of: missing, always, never.
         */
        @JsonProperty("pull")
        public String pull;
        /** Container only. The container whose network it uses, a VPN for instance. */
        @JsonProperty("share_network")
        public String shareNetwork;
        /** Container only. Where its program starts. */
        @JsonProperty("directory")
        public String directory;
        /** Container only. A first process that cleans up after the others. */
        @JsonProperty("init")
        public Boolean init;
        /** Container only. Its files cannot change outside its volumes. */
        @JsonProperty("read_only")
        public Boolean readOnly;
        /** Container only. In bytes, as much as the memory by default. */
        @JsonProperty("swap")
        public Long swap;
        /** Container only. How many processes at most. */
        @JsonProperty("pids")
        public Long pids;
        /** Container only. Size of /dev/shm, 64 MiB by default. */
        @JsonProperty("shared_memory")
        public Long sharedMemory;
        /** Container only. Size of each log file, 10 MiB by default. */
        @JsonProperty("log_size")
        public Long logSize;
        /** Container only. How many log files are kept, 3 by default. */
        @JsonProperty("log_files")
        public Long logFiles;
        @JsonProperty("health_check")
        public ContainerCheck healthCheck;
        /** Container only. Such as NET_ADMIN. */
        @JsonProperty("capabilities")
        public List<String> capabilities;
        /** Container only. Such as /dev/ttyUSB0. */
        @JsonProperty("devices")
        public List<String> devices;
        /**
         * Container only. dri for an integrated or AMD one.
         * One of: dri, nvidia.
         */
        @JsonProperty("gpu")
        public String gpu;
        /** Container only. Its programs cannot gain rights, with sudo for instance. */
        @JsonProperty("no_new_privileges")
        public Boolean noNewPrivileges;
        /** Container only. Full access to the node: whoever controls the container controls the node. */
        @JsonProperty("privileged")
        public Boolean privileged;
        /** Container only. Its other names on its network. */
        @JsonProperty("aliases")
        public List<String> aliases;
        /** Container only. Names to add to /etc/hosts, such as printer:192.168.1.20. */
        @JsonProperty("hosts")
        public List<String> hosts;
        /** Container only. Directories in memory, such as /tmp or /tmp:size=64m. */
        @JsonProperty("tmpfs")
        public List<String> tmpfs;
        /** Container only. Rights that it does without, or ALL. */
        @JsonProperty("drop_capabilities")
        public List<String> dropCapabilities;
        /** Container only. Such as nofile=1024:4096. */
        @JsonProperty("ulimits")
        public List<String> ulimits;
        /** Container only. Settings of the kernel, for itself. */
        @JsonProperty("sysctls")
        public Map<String, String> sysctls;
        /** Container only. Such as SIGINT. */
        @JsonProperty("stop_signal")
        public String stopSignal;
        /**
         * Container only. What it runs just before each backup, which keeps what the
         * command writes to its standard output, with the copy of the volumes.
         * `postgresql` and `mariadb` export the database that the variables of the
         * official image name, and VirtualFleet knows how to load them again. Anything
         * else is a command for the shell of the container. `none` says that no export
         * is wanted.
         */
        @JsonProperty("backup_export")
        public String backupExport;
        /** Container only. Seconds before the export is given up, 3600 by default. */
        @JsonProperty("backup_export_timeout")
        public Long backupExportTimeout;
        /**
         * VM only. What it starts from.
         * One of: image, iso, disk, network.
         */
        @JsonProperty("source")
        public String source;
        /**
         * VM only.
         * One of: linux, windows, other.
         */
        @JsonProperty("os")
        public String os;
        /**
         * VM only.
         * One of: host, x86-64-v3, x86-64-v2.
         */
        @JsonProperty("cpu_model")
        public String cpuModel;
        /**
         * VM only. One socket per vcpu, one socket, or two threads per core.
         * One of: sockets, cores, threads.
         */
        @JsonProperty("cpu_topology")
        public String cpuTopology;
        /** VM only. Percentage of its vcpu that it may use. */
        @JsonProperty("cpu_limit")
        public Long cpuLimit;
        /**
         * VM only.
         * One of: low, normal, high.
         */
        @JsonProperty("cpu_priority")
        public String cpuPriority;
        /** VM only. Its memory can shrink down to this while it runs. */
        @JsonProperty("memory_min")
        public Long memoryMin;
        /** VM only. The node gets back the memory that the VM does not use. */
        @JsonProperty("balloon")
        public Boolean balloon;
        /** VM only. The node must have set some aside. */
        @JsonProperty("huge_pages")
        public Boolean hugePages;
        /** VM only. It can run VMs itself. */
        @JsonProperty("nested")
        public Boolean nested;
        /**
         * What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
         * turns `nested` on, or containers in a container, which makes it
         * privileged and gives it a volume for its images. Only for a Linux
         * system, and not for an instance that runs in another one.
         * One of: vm, ctr.
         */
        @JsonProperty("inside")
        public List<String> inside;
        /** VM only. It can only grow. */
        @JsonProperty("disk")
        public Long disk;
        /** VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node. */
        @JsonProperty("pool")
        public String pool;
        /**
         * VM only.
         * One of: qcow2, raw.
         */
        @JsonProperty("disk_format")
        public String diskFormat;
        /**
         * VM only.
         * One of: virtio, scsi, sata.
         */
        @JsonProperty("disk_bus")
        public String diskBus;
        /**
         * VM only.
         * One of: none, writeback, writethrough.
         */
        @JsonProperty("disk_cache")
        public String diskCache;
        /** VM only. Operations per second at most, on each disk. */
        @JsonProperty("disk_iops")
        public Long diskIops;
        /** VM only. The space freed in the VM goes back to the pool. */
        @JsonProperty("discard")
        public Boolean discard;
        /** VM only. More disks. */
        @JsonProperty("disks")
        public List<ExtraDisk> disks;
        /** VM only, with a fixed address. */
        @JsonProperty("gateway")
        public String gateway;
        /** VM only, with a fixed IPv6 address. The network usually tells it. */
        @JsonProperty("gateway6")
        public String gateway6;
        /**
         * VM only. The IPv4 address that its network always gives it, such as
         * 192.168.122.20, without changing anything in the VM. For a VM that runs,
         * `current` is the one that it has. Not on a bridge, where the router of the
         * local network gives the addresses. Another address than the present one
         * comes at its next start.
         */
        @JsonProperty("reserved_ip")
        public String reservedIp;
        /**
         * VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
         * node and to the ports of `open`. For a new VM, on by default when others
         * than the node can reach it: on a bridge, or on a network with a public
         * IPv6 range.
         */
        @JsonProperty("firewall")
        public Boolean firewall;
        /** VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010. */
        @JsonProperty("open")
        public List<String> open;
        /** VM only. */
        @JsonProperty("mac")
        public String mac;
        /**
         * VM only.
         * One of: virtio, e1000e.
         */
        @JsonProperty("nic_model")
        public String nicModel;
        /** VM only. */
        @JsonProperty("mtu")
        public Long mtu;
        /** VM only. In Mbit/s at most, each way. */
        @JsonProperty("rate")
        public Long rate;
        /** The networks that it is also on: those of the other network cards of a VM. */
        @JsonProperty("nics")
        public List<String> nics;
        /** VM only. Public keys accepted for its account. Those added in another way are not here. */
        @JsonProperty("ssh_keys")
        public List<String> sshKeys;
        /** VM only. Read on its first boot. */
        @JsonProperty("timezone")
        public String timezone;
        /** VM only. Installed on its first boot. */
        @JsonProperty("packages")
        public List<String> packages;
        /** VM only. Whether SSH accepts the password. On by default when there is one. */
        @JsonProperty("ssh_password")
        public Boolean sshPassword;
        /** VM only. Update its system on the first boot. */
        @JsonProperty("upgrade")
        public Boolean upgrade;
        /** VM only. More #cloud-config for its first boot. */
        @JsonProperty("cloud_config")
        public String cloudConfig;
        /**
         * VM only.
         * One of: uefi, bios.
         */
        @JsonProperty("firmware")
        public String firmware;
        /**
         * VM only. What it starts from first.
         * One of: disk, cdrom, network.
         */
        @JsonProperty("boot")
        public String boot;
        /**
         * VM only.
         * One of: q35, i440fx.
         */
        @JsonProperty("machine")
        public String machine;
        /** VM only. Start with the node. */
        @JsonProperty("autostart")
        public Boolean autostart;
        /** VM only. Needs UEFI. */
        @JsonProperty("secure_boot")
        public Boolean secureBoot;
        /** VM only. A TPM 2.0. */
        @JsonProperty("tpm")
        public Boolean tpm;
        /**
         * VM only.
         * One of: virtio, std, none.
         */
        @JsonProperty("video")
        public String video;
        /** VM only. PCI devices of the node, such as 0000:01:00.0. */
        @JsonProperty("pci")
        public List<String> pci;
        /** VM only. USB devices of the node, such as 1a86:55d4. */
        @JsonProperty("usb")
        public List<String> usb;
        /** VM only. Its remote screen. */
        @JsonProperty("vnc")
        public Boolean vnc;
        /** VM only. Its serial console. */
        @JsonProperty("serial")
        public Boolean serial;
        /** VM only. The guest agent of QEMU, for a clean stop and to know its addresses. */
        @JsonProperty("agent")
        public Boolean agent;
        /**
         * VM only.
         * One of: restart, stop, dump.
         */
        @JsonProperty("on_crash")
        public String onCrash;
        /** VM only. Restart it when its system no longer answers. */
        @JsonProperty("watchdog")
        public Boolean watchdog;
        /** VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image. */
        @JsonProperty("runner")
        public Boolean runner;
    }

    public static class ExtraDisk extends Data {
        /** Chosen by VirtualFleet when empty. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("size")
        public Long size;
        @JsonProperty("pool")
        public String pool;
        /** The ID of the app whose data it holds. It goes from one VM of the app to the next. */
        @JsonProperty("owner")
        public String owner;
    }

    /** Container only. A command that says whether it works. The one of the image by default. */
    public static class ContainerCheck extends Data {
        /** For the shell of the container. */
        @JsonProperty("command")
        public String command;
        /** A program to run without any shell, when there is no command. */
        @JsonProperty("exec")
        public List<String> exec;
        /** In seconds, 30 by default. */
        @JsonProperty("interval")
        public Long interval;
        /** In seconds, 30 by default. */
        @JsonProperty("timeout")
        public Long timeout;
        /** Seconds during which a failure does not count, none by default. */
        @JsonProperty("start_period")
        public Long startPeriod;
        /** Failures before it is unhealthy, 3 by default. */
        @JsonProperty("retries")
        public Long retries;
    }

    public static class InstanceCreate extends Data {
        /**
         * A container image. For a VM, what its source tells: a name of the
         * catalog such as debian-13 or debian-13&#64;0a1b2c3d4e5f for one version, or
         * the address of a qcow2 image with cloud-init, https://host/file.qcow2,
         * and #sha256=HEX to check it; the address of an ISO, or its name in a
         * pool; the name of an existing disk, as POOL/NAME.
         */
        @JsonProperty("image")
        public String image;
        @JsonProperty("description")
        public String description;
        @JsonProperty("tags")
        public List<String> tags;
        /** A limit for a container, 0 for none. */
        @JsonProperty("vcpu")
        public Double vcpu;
        /** In bytes. A limit for a container, 0 for none. */
        @JsonProperty("memory")
        public Long memory;
        /** The cores it may use, such as 2-3 or 0,2. */
        @JsonProperty("cpuset")
        public String cpuset;
        /** Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names. */
        @JsonProperty("network")
        public String network;
        /** A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot. */
        @JsonProperty("ip")
        public String ip;
        /** A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not. */
        @JsonProperty("ip6")
        public String ip6;
        @JsonProperty("dns")
        public List<String> dns;
        /** The name of the instance when empty. */
        @JsonProperty("hostname")
        public String hostname;
        /** Ports of the node that lead to the instance. For a VM, in TCP only. */
        @JsonProperty("ports")
        public List<Port> ports;
        /** The account created on the first boot of a VM, or the one that runs the program of a container. */
        @JsonProperty("user")
        public String user;
        /** Refuse to delete it. */
        @JsonProperty("protected")
        public Boolean protected_;
        /** The instances that start before this one, when several start: those of a group, or the VMs with the node. */
        @JsonProperty("after")
        public List<String> after;
        /** Seconds to wait before its start then, once those have started. 3600 at most. */
        @JsonProperty("delay")
        public Long delay;
        /** Seconds to wait for a clean stop before forcing it, 30 by default. */
        @JsonProperty("stop_timeout")
        public Long stopTimeout;
        /** Container only. */
        @JsonProperty("env")
        public Map<String, String> env;
        /**
         * Container only. More variables, whose values are those of secrets of its
         * group: it gives the name of the secret of each one. A variable is here or in
         * `env`: the last choice counts.
         */
        @JsonProperty("env_secrets")
        public Map<String, String> envSecrets;
        /**
         * Container only. The secrets of its group that it reads in files, which the
         * variables of the container do not show. It gives the name of the secret of
         * each path, such as `/run/secrets/db-password`. The files are read-only, and
         * any account of the container can read them.
         */
        @JsonProperty("file_secrets")
        public Map<String, String> fileSecrets;
        /** Container only. */
        @JsonProperty("volumes")
        public List<Mount> volumes;
        /** Container only. */
        @JsonProperty("command")
        public List<String> command;
        /** Container only. */
        @JsonProperty("entrypoint")
        public List<String> entrypoint;
        /**
         * Container only.
         * One of: no, always, on-failure, unless-stopped.
         */
        @JsonProperty("restart")
        public String restart;
        /**
         * Container only. When to download the image.
         * One of: missing, always, never.
         */
        @JsonProperty("pull")
        public String pull;
        /** Container only. The container whose network it uses, a VPN for instance. */
        @JsonProperty("share_network")
        public String shareNetwork;
        /** Container only. Where its program starts. */
        @JsonProperty("directory")
        public String directory;
        /** Container only. A first process that cleans up after the others. */
        @JsonProperty("init")
        public Boolean init;
        /** Container only. Its files cannot change outside its volumes. */
        @JsonProperty("read_only")
        public Boolean readOnly;
        /** Container only. In bytes, as much as the memory by default. */
        @JsonProperty("swap")
        public Long swap;
        /** Container only. How many processes at most. */
        @JsonProperty("pids")
        public Long pids;
        /** Container only. Size of /dev/shm, 64 MiB by default. */
        @JsonProperty("shared_memory")
        public Long sharedMemory;
        /** Container only. Size of each log file, 10 MiB by default. */
        @JsonProperty("log_size")
        public Long logSize;
        /** Container only. How many log files are kept, 3 by default. */
        @JsonProperty("log_files")
        public Long logFiles;
        @JsonProperty("health_check")
        public ContainerCheck healthCheck;
        /** Container only. Such as NET_ADMIN. */
        @JsonProperty("capabilities")
        public List<String> capabilities;
        /** Container only. Such as /dev/ttyUSB0. */
        @JsonProperty("devices")
        public List<String> devices;
        /**
         * Container only. dri for an integrated or AMD one.
         * One of: dri, nvidia.
         */
        @JsonProperty("gpu")
        public String gpu;
        /** Container only. Its programs cannot gain rights, with sudo for instance. */
        @JsonProperty("no_new_privileges")
        public Boolean noNewPrivileges;
        /** Container only. Full access to the node: whoever controls the container controls the node. */
        @JsonProperty("privileged")
        public Boolean privileged;
        /** Container only. Its other names on its network. */
        @JsonProperty("aliases")
        public List<String> aliases;
        /** Container only. Names to add to /etc/hosts, such as printer:192.168.1.20. */
        @JsonProperty("hosts")
        public List<String> hosts;
        /** Container only. Directories in memory, such as /tmp or /tmp:size=64m. */
        @JsonProperty("tmpfs")
        public List<String> tmpfs;
        /** Container only. Rights that it does without, or ALL. */
        @JsonProperty("drop_capabilities")
        public List<String> dropCapabilities;
        /** Container only. Such as nofile=1024:4096. */
        @JsonProperty("ulimits")
        public List<String> ulimits;
        /** Container only. Settings of the kernel, for itself. */
        @JsonProperty("sysctls")
        public Map<String, String> sysctls;
        /** Container only. Such as SIGINT. */
        @JsonProperty("stop_signal")
        public String stopSignal;
        /**
         * Container only. What it runs just before each backup, which keeps what the
         * command writes to its standard output, with the copy of the volumes.
         * `postgresql` and `mariadb` export the database that the variables of the
         * official image name, and VirtualFleet knows how to load them again. Anything
         * else is a command for the shell of the container. `none` says that no export
         * is wanted.
         */
        @JsonProperty("backup_export")
        public String backupExport;
        /** Container only. Seconds before the export is given up, 3600 by default. */
        @JsonProperty("backup_export_timeout")
        public Long backupExportTimeout;
        /**
         * VM only. What it starts from.
         * One of: image, iso, disk, network.
         */
        @JsonProperty("source")
        public String source;
        /**
         * VM only.
         * One of: linux, windows, other.
         */
        @JsonProperty("os")
        public String os;
        /**
         * VM only.
         * One of: host, x86-64-v3, x86-64-v2.
         */
        @JsonProperty("cpu_model")
        public String cpuModel;
        /**
         * VM only. One socket per vcpu, one socket, or two threads per core.
         * One of: sockets, cores, threads.
         */
        @JsonProperty("cpu_topology")
        public String cpuTopology;
        /** VM only. Percentage of its vcpu that it may use. */
        @JsonProperty("cpu_limit")
        public Long cpuLimit;
        /**
         * VM only.
         * One of: low, normal, high.
         */
        @JsonProperty("cpu_priority")
        public String cpuPriority;
        /** VM only. Its memory can shrink down to this while it runs. */
        @JsonProperty("memory_min")
        public Long memoryMin;
        /** VM only. The node gets back the memory that the VM does not use. */
        @JsonProperty("balloon")
        public Boolean balloon;
        /** VM only. The node must have set some aside. */
        @JsonProperty("huge_pages")
        public Boolean hugePages;
        /** VM only. It can run VMs itself. */
        @JsonProperty("nested")
        public Boolean nested;
        /**
         * What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
         * turns `nested` on, or containers in a container, which makes it
         * privileged and gives it a volume for its images. Only for a Linux
         * system, and not for an instance that runs in another one.
         * One of: vm, ctr.
         */
        @JsonProperty("inside")
        public List<String> inside;
        /** VM only. It can only grow. */
        @JsonProperty("disk")
        public Long disk;
        /** VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node. */
        @JsonProperty("pool")
        public String pool;
        /**
         * VM only.
         * One of: qcow2, raw.
         */
        @JsonProperty("disk_format")
        public String diskFormat;
        /**
         * VM only.
         * One of: virtio, scsi, sata.
         */
        @JsonProperty("disk_bus")
        public String diskBus;
        /**
         * VM only.
         * One of: none, writeback, writethrough.
         */
        @JsonProperty("disk_cache")
        public String diskCache;
        /** VM only. Operations per second at most, on each disk. */
        @JsonProperty("disk_iops")
        public Long diskIops;
        /** VM only. The space freed in the VM goes back to the pool. */
        @JsonProperty("discard")
        public Boolean discard;
        /** VM only. More disks. */
        @JsonProperty("disks")
        public List<ExtraDisk> disks;
        /** VM only, with a fixed address. */
        @JsonProperty("gateway")
        public String gateway;
        /** VM only, with a fixed IPv6 address. The network usually tells it. */
        @JsonProperty("gateway6")
        public String gateway6;
        /**
         * VM only. The IPv4 address that its network always gives it, such as
         * 192.168.122.20, without changing anything in the VM. For a VM that runs,
         * `current` is the one that it has. Not on a bridge, where the router of the
         * local network gives the addresses. Another address than the present one
         * comes at its next start.
         */
        @JsonProperty("reserved_ip")
        public String reservedIp;
        /**
         * VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
         * node and to the ports of `open`. For a new VM, on by default when others
         * than the node can reach it: on a bridge, or on a network with a public
         * IPv6 range.
         */
        @JsonProperty("firewall")
        public Boolean firewall;
        /** VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010. */
        @JsonProperty("open")
        public List<String> open;
        /** VM only. */
        @JsonProperty("mac")
        public String mac;
        /**
         * VM only.
         * One of: virtio, e1000e.
         */
        @JsonProperty("nic_model")
        public String nicModel;
        /** VM only. */
        @JsonProperty("mtu")
        public Long mtu;
        /** VM only. In Mbit/s at most, each way. */
        @JsonProperty("rate")
        public Long rate;
        /** The networks that it is also on: those of the other network cards of a VM. */
        @JsonProperty("nics")
        public List<String> nics;
        /** VM only. Public keys accepted for its account. Those added in another way are not here. */
        @JsonProperty("ssh_keys")
        public List<String> sshKeys;
        /** VM only. Read on its first boot. */
        @JsonProperty("timezone")
        public String timezone;
        /** VM only. Installed on its first boot. */
        @JsonProperty("packages")
        public List<String> packages;
        /** VM only. Whether SSH accepts the password. On by default when there is one. */
        @JsonProperty("ssh_password")
        public Boolean sshPassword;
        /** VM only. Update its system on the first boot. */
        @JsonProperty("upgrade")
        public Boolean upgrade;
        /** VM only. More #cloud-config for its first boot. */
        @JsonProperty("cloud_config")
        public String cloudConfig;
        /**
         * VM only.
         * One of: uefi, bios.
         */
        @JsonProperty("firmware")
        public String firmware;
        /**
         * VM only. What it starts from first.
         * One of: disk, cdrom, network.
         */
        @JsonProperty("boot")
        public String boot;
        /**
         * VM only.
         * One of: q35, i440fx.
         */
        @JsonProperty("machine")
        public String machine;
        /** VM only. Start with the node. */
        @JsonProperty("autostart")
        public Boolean autostart;
        /** VM only. Needs UEFI. */
        @JsonProperty("secure_boot")
        public Boolean secureBoot;
        /** VM only. A TPM 2.0. */
        @JsonProperty("tpm")
        public Boolean tpm;
        /**
         * VM only.
         * One of: virtio, std, none.
         */
        @JsonProperty("video")
        public String video;
        /** VM only. PCI devices of the node, such as 0000:01:00.0. */
        @JsonProperty("pci")
        public List<String> pci;
        /** VM only. USB devices of the node, such as 1a86:55d4. */
        @JsonProperty("usb")
        public List<String> usb;
        /** VM only. Its remote screen. */
        @JsonProperty("vnc")
        public Boolean vnc;
        /** VM only. Its serial console. */
        @JsonProperty("serial")
        public Boolean serial;
        /** VM only. The guest agent of QEMU, for a clean stop and to know its addresses. */
        @JsonProperty("agent")
        public Boolean agent;
        /**
         * VM only.
         * One of: restart, stop, dump.
         */
        @JsonProperty("on_crash")
        public String onCrash;
        /** VM only. Restart it when its system no longer answers. */
        @JsonProperty("watchdog")
        public Boolean watchdog;
        /** VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image. */
        @JsonProperty("runner")
        public Boolean runner;
        /**
         * Lowercase letters, digits and dashes. To create it inside another
         * instance, start with the name of that one: home/mqtt.
         */
        @JsonProperty("name")
        public String name;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** default, or the one of its parent, when empty. */
        @JsonProperty("group")
        public String group;
        /**
         * VM only. Password of its account, for the console and for SSH.
         * 8 to 72 bytes. The server only keeps a hash of it.
         */
        @JsonProperty("password")
        public String password;
        /**
         * VM only, from a ready-made image. The scripts that it runs once it has
         * started, in this order. When one fails, the next ones do not run.
         */
        @JsonProperty("scripts")
        public List<String> scripts;
        /** What the scripts ask for. Two that ask for the same name share its value. */
        @JsonProperty("values")
        public Map<String, String> values;
    }

    /**
     * Only what changes. A setting given as null goes back to its default value,
     * and so does an environment variable that goes away. The SSH keys and the
     * password of a VM change at once, through its guest agent: it must run.
     */
    public static class InstanceChange extends Data {
        /**
         * A container image. For a VM, what its source tells: a name of the
         * catalog such as debian-13 or debian-13&#64;0a1b2c3d4e5f for one version, or
         * the address of a qcow2 image with cloud-init, https://host/file.qcow2,
         * and #sha256=HEX to check it; the address of an ISO, or its name in a
         * pool; the name of an existing disk, as POOL/NAME.
         */
        @JsonProperty("image")
        public String image;
        @JsonProperty("description")
        public String description;
        @JsonProperty("tags")
        public List<String> tags;
        /** A limit for a container, 0 for none. */
        @JsonProperty("vcpu")
        public Double vcpu;
        /** In bytes. A limit for a container, 0 for none. */
        @JsonProperty("memory")
        public Long memory;
        /** The cores it may use, such as 2-3 or 0,2. */
        @JsonProperty("cpuset")
        public String cpuset;
        /** Of a VM, the NAT network of its engine when empty. A new container then goes to the one of its group, or else to `virtualfleet`, which is made for the first one: containers reach each other there by name. An existing container without a network is on the default one of Docker, `bridge`, which has no names. */
        @JsonProperty("network")
        public String network;
        /** A fixed address. With its mask for a VM, such as 192.168.150.20/24: it is only read on the first boot. */
        @JsonProperty("ip")
        public String ip;
        /** A fixed IPv6 address, written the same way: 2001:db8::20, or 2001:db8::20/64 for a VM. It goes with the IPv4 one, fixed or not. */
        @JsonProperty("ip6")
        public String ip6;
        @JsonProperty("dns")
        public List<String> dns;
        /** The name of the instance when empty. */
        @JsonProperty("hostname")
        public String hostname;
        /** Ports of the node that lead to the instance. For a VM, in TCP only. */
        @JsonProperty("ports")
        public List<Port> ports;
        /** The account created on the first boot of a VM, or the one that runs the program of a container. */
        @JsonProperty("user")
        public String user;
        /** Refuse to delete it. */
        @JsonProperty("protected")
        public Boolean protected_;
        /** The instances that start before this one, when several start: those of a group, or the VMs with the node. */
        @JsonProperty("after")
        public List<String> after;
        /** Seconds to wait before its start then, once those have started. 3600 at most. */
        @JsonProperty("delay")
        public Long delay;
        /** Seconds to wait for a clean stop before forcing it, 30 by default. */
        @JsonProperty("stop_timeout")
        public Long stopTimeout;
        /** Container only. */
        @JsonProperty("env")
        public Map<String, String> env;
        /**
         * Container only. More variables, whose values are those of secrets of its
         * group: it gives the name of the secret of each one. A variable is here or in
         * `env`: the last choice counts.
         */
        @JsonProperty("env_secrets")
        public Map<String, String> envSecrets;
        /**
         * Container only. The secrets of its group that it reads in files, which the
         * variables of the container do not show. It gives the name of the secret of
         * each path, such as `/run/secrets/db-password`. The files are read-only, and
         * any account of the container can read them.
         */
        @JsonProperty("file_secrets")
        public Map<String, String> fileSecrets;
        /** Container only. */
        @JsonProperty("volumes")
        public List<Mount> volumes;
        /** Container only. */
        @JsonProperty("command")
        public List<String> command;
        /** Container only. */
        @JsonProperty("entrypoint")
        public List<String> entrypoint;
        /**
         * Container only.
         * One of: no, always, on-failure, unless-stopped.
         */
        @JsonProperty("restart")
        public String restart;
        /**
         * Container only. When to download the image.
         * One of: missing, always, never.
         */
        @JsonProperty("pull")
        public String pull;
        /** Container only. The container whose network it uses, a VPN for instance. */
        @JsonProperty("share_network")
        public String shareNetwork;
        /** Container only. Where its program starts. */
        @JsonProperty("directory")
        public String directory;
        /** Container only. A first process that cleans up after the others. */
        @JsonProperty("init")
        public Boolean init;
        /** Container only. Its files cannot change outside its volumes. */
        @JsonProperty("read_only")
        public Boolean readOnly;
        /** Container only. In bytes, as much as the memory by default. */
        @JsonProperty("swap")
        public Long swap;
        /** Container only. How many processes at most. */
        @JsonProperty("pids")
        public Long pids;
        /** Container only. Size of /dev/shm, 64 MiB by default. */
        @JsonProperty("shared_memory")
        public Long sharedMemory;
        /** Container only. Size of each log file, 10 MiB by default. */
        @JsonProperty("log_size")
        public Long logSize;
        /** Container only. How many log files are kept, 3 by default. */
        @JsonProperty("log_files")
        public Long logFiles;
        @JsonProperty("health_check")
        public ContainerCheck healthCheck;
        /** Container only. Such as NET_ADMIN. */
        @JsonProperty("capabilities")
        public List<String> capabilities;
        /** Container only. Such as /dev/ttyUSB0. */
        @JsonProperty("devices")
        public List<String> devices;
        /**
         * Container only. dri for an integrated or AMD one.
         * One of: dri, nvidia.
         */
        @JsonProperty("gpu")
        public String gpu;
        /** Container only. Its programs cannot gain rights, with sudo for instance. */
        @JsonProperty("no_new_privileges")
        public Boolean noNewPrivileges;
        /** Container only. Full access to the node: whoever controls the container controls the node. */
        @JsonProperty("privileged")
        public Boolean privileged;
        /** Container only. Its other names on its network. */
        @JsonProperty("aliases")
        public List<String> aliases;
        /** Container only. Names to add to /etc/hosts, such as printer:192.168.1.20. */
        @JsonProperty("hosts")
        public List<String> hosts;
        /** Container only. Directories in memory, such as /tmp or /tmp:size=64m. */
        @JsonProperty("tmpfs")
        public List<String> tmpfs;
        /** Container only. Rights that it does without, or ALL. */
        @JsonProperty("drop_capabilities")
        public List<String> dropCapabilities;
        /** Container only. Such as nofile=1024:4096. */
        @JsonProperty("ulimits")
        public List<String> ulimits;
        /** Container only. Settings of the kernel, for itself. */
        @JsonProperty("sysctls")
        public Map<String, String> sysctls;
        /** Container only. Such as SIGINT. */
        @JsonProperty("stop_signal")
        public String stopSignal;
        /**
         * Container only. What it runs just before each backup, which keeps what the
         * command writes to its standard output, with the copy of the volumes.
         * `postgresql` and `mariadb` export the database that the variables of the
         * official image name, and VirtualFleet knows how to load them again. Anything
         * else is a command for the shell of the container. `none` says that no export
         * is wanted.
         */
        @JsonProperty("backup_export")
        public String backupExport;
        /** Container only. Seconds before the export is given up, 3600 by default. */
        @JsonProperty("backup_export_timeout")
        public Long backupExportTimeout;
        /**
         * VM only. What it starts from.
         * One of: image, iso, disk, network.
         */
        @JsonProperty("source")
        public String source;
        /**
         * VM only.
         * One of: linux, windows, other.
         */
        @JsonProperty("os")
        public String os;
        /**
         * VM only.
         * One of: host, x86-64-v3, x86-64-v2.
         */
        @JsonProperty("cpu_model")
        public String cpuModel;
        /**
         * VM only. One socket per vcpu, one socket, or two threads per core.
         * One of: sockets, cores, threads.
         */
        @JsonProperty("cpu_topology")
        public String cpuTopology;
        /** VM only. Percentage of its vcpu that it may use. */
        @JsonProperty("cpu_limit")
        public Long cpuLimit;
        /**
         * VM only.
         * One of: low, normal, high.
         */
        @JsonProperty("cpu_priority")
        public String cpuPriority;
        /** VM only. Its memory can shrink down to this while it runs. */
        @JsonProperty("memory_min")
        public Long memoryMin;
        /** VM only. The node gets back the memory that the VM does not use. */
        @JsonProperty("balloon")
        public Boolean balloon;
        /** VM only. The node must have set some aside. */
        @JsonProperty("huge_pages")
        public Boolean hugePages;
        /** VM only. It can run VMs itself. */
        @JsonProperty("nested")
        public Boolean nested;
        /**
         * What VirtualFleet manages inside it: containers in a VM, VMs in a VM, which
         * turns `nested` on, or containers in a container, which makes it
         * privileged and gives it a volume for its images. Only for a Linux
         * system, and not for an instance that runs in another one.
         * One of: vm, ctr.
         */
        @JsonProperty("inside")
        public List<String> inside;
        /** VM only. It can only grow. */
        @JsonProperty("disk")
        public Long disk;
        /** VM only. Where its disk goes. By default, the pool that VirtualFleet made, named after the node. */
        @JsonProperty("pool")
        public String pool;
        /**
         * VM only.
         * One of: qcow2, raw.
         */
        @JsonProperty("disk_format")
        public String diskFormat;
        /**
         * VM only.
         * One of: virtio, scsi, sata.
         */
        @JsonProperty("disk_bus")
        public String diskBus;
        /**
         * VM only.
         * One of: none, writeback, writethrough.
         */
        @JsonProperty("disk_cache")
        public String diskCache;
        /** VM only. Operations per second at most, on each disk. */
        @JsonProperty("disk_iops")
        public Long diskIops;
        /** VM only. The space freed in the VM goes back to the pool. */
        @JsonProperty("discard")
        public Boolean discard;
        /** VM only. More disks. */
        @JsonProperty("disks")
        public List<ExtraDisk> disks;
        /** VM only, with a fixed address. */
        @JsonProperty("gateway")
        public String gateway;
        /** VM only, with a fixed IPv6 address. The network usually tells it. */
        @JsonProperty("gateway6")
        public String gateway6;
        /**
         * VM only. The IPv4 address that its network always gives it, such as
         * 192.168.122.20, without changing anything in the VM. For a VM that runs,
         * `current` is the one that it has. Not on a bridge, where the router of the
         * local network gives the addresses. Another address than the present one
         * comes at its next start.
         */
        @JsonProperty("reserved_ip")
        public String reservedIp;
        /**
         * VM only. Refuses what comes in, in IPv4 and in IPv6, except from the
         * node and to the ports of `open`. For a new VM, on by default when others
         * than the node can reach it: on a bridge, or on a network with a public
         * IPv6 range.
         */
        @JsonProperty("firewall")
        public Boolean firewall;
        /** VM only, with the firewall. The ports that anyone may reach, such as 22, 53/udp or 8000-8010. */
        @JsonProperty("open")
        public List<String> open;
        /** VM only. */
        @JsonProperty("mac")
        public String mac;
        /**
         * VM only.
         * One of: virtio, e1000e.
         */
        @JsonProperty("nic_model")
        public String nicModel;
        /** VM only. */
        @JsonProperty("mtu")
        public Long mtu;
        /** VM only. In Mbit/s at most, each way. */
        @JsonProperty("rate")
        public Long rate;
        /** The networks that it is also on: those of the other network cards of a VM. */
        @JsonProperty("nics")
        public List<String> nics;
        /** VM only. Public keys accepted for its account. Those added in another way are not here. */
        @JsonProperty("ssh_keys")
        public List<String> sshKeys;
        /** VM only. Read on its first boot. */
        @JsonProperty("timezone")
        public String timezone;
        /** VM only. Installed on its first boot. */
        @JsonProperty("packages")
        public List<String> packages;
        /** VM only. Whether SSH accepts the password. On by default when there is one. */
        @JsonProperty("ssh_password")
        public Boolean sshPassword;
        /** VM only. Update its system on the first boot. */
        @JsonProperty("upgrade")
        public Boolean upgrade;
        /** VM only. More #cloud-config for its first boot. */
        @JsonProperty("cloud_config")
        public String cloudConfig;
        /**
         * VM only.
         * One of: uefi, bios.
         */
        @JsonProperty("firmware")
        public String firmware;
        /**
         * VM only. What it starts from first.
         * One of: disk, cdrom, network.
         */
        @JsonProperty("boot")
        public String boot;
        /**
         * VM only.
         * One of: q35, i440fx.
         */
        @JsonProperty("machine")
        public String machine;
        /** VM only. Start with the node. */
        @JsonProperty("autostart")
        public Boolean autostart;
        /** VM only. Needs UEFI. */
        @JsonProperty("secure_boot")
        public Boolean secureBoot;
        /** VM only. A TPM 2.0. */
        @JsonProperty("tpm")
        public Boolean tpm;
        /**
         * VM only.
         * One of: virtio, std, none.
         */
        @JsonProperty("video")
        public String video;
        /** VM only. PCI devices of the node, such as 0000:01:00.0. */
        @JsonProperty("pci")
        public List<String> pci;
        /** VM only. USB devices of the node, such as 1a86:55d4. */
        @JsonProperty("usb")
        public List<String> usb;
        /** VM only. Its remote screen. */
        @JsonProperty("vnc")
        public Boolean vnc;
        /** VM only. Its serial console. */
        @JsonProperty("serial")
        public Boolean serial;
        /** VM only. The guest agent of QEMU, for a clean stop and to know its addresses. */
        @JsonProperty("agent")
        public Boolean agent;
        /**
         * VM only.
         * One of: restart, stop, dump.
         */
        @JsonProperty("on_crash")
        public String onCrash;
        /** VM only. Restart it when its system no longer answers. */
        @JsonProperty("watchdog")
        public Boolean watchdog;
        /** VM only. Let VirtualFleet run scripts in it as root, without any network. Only when it is created, from a ready-made image. */
        @JsonProperty("runner")
        public Boolean runner;
        @JsonProperty("group")
        public String group;
        /** VM only. Another password for its account, 8 to 72 bytes. */
        @JsonProperty("password")
        public String password;
    }

    public static class InstanceClone extends Data {
        @JsonProperty("name")
        public String name;
        /** The one of the original when empty. */
        @JsonProperty("group")
        public String group;
    }

    public static class DriftChoice extends Data {
        /**
         * `accept` keeps the instance as it is now. `restore` gives it back what
         * VirtualFleet knows.
         * One of: accept, restore.
         */
        @JsonProperty("choice")
        public String choice;
    }

    /**
     * Adds a replica when a measure stays over its threshold, and removes one
     * when they all stay low. Each measure is an average over the instances.
     */
    public static class ScalingRule extends Data {
        /** Instances, the origin included. */
        @JsonProperty("min")
        public Long min;
        /** Instances, the origin included. */
        @JsonProperty("max")
        public Long max;
        @JsonProperty("when")
        public List<Threshold> when;
        /** Every threshold must be crossed to add a replica, not just one. */
        @JsonProperty("all")
        public Boolean all;
        /** Seconds over a threshold before adding a replica. */
        @JsonProperty("for")
        public Long for_;
        /** Part of the thresholds, in percent, under which a replica is too many. */
        @JsonProperty("down")
        public Long down;
        /** Seconds under this part before removing a replica. */
        @JsonProperty("down_for")
        public Long downFor;
    }

    public static class Threshold extends Data {
        /** One of: conn, cpu, mem, out, in, lat. */
        @JsonProperty("measure")
        public String measure;
        @JsonProperty("value")
        public Double value;
    }

    public static class Scaling extends Data {
        /** The origin. */
        @JsonProperty("instance")
        public String instance;
        /** The origin, then its replicas. */
        @JsonProperty("instances")
        public List<String> instances;
        @JsonProperty("auto")
        public ScalingRule auto;
        /** Only what can be measured now. */
        @JsonProperty("measures")
        public List<Threshold> measures;
        /** Volumes that the replicas would write to together. */
        @JsonProperty("local_state")
        public List<String> localState;
        /** Each PostgreSQL of the catalog that these instances are connected to, without its PgBouncer. */
        @JsonProperty("databases")
        public List<ScalingDatabase> databases;
        /** Why the automatic scaling does not work. */
        @JsonProperty("problem")
        public String problem;
        @JsonProperty("last_change")
        public ScalingEvent lastChange;
    }

    public static class ScalingDatabase extends Data {
        @JsonProperty("app")
        public String app;
        /** Its connections, counted every minute. */
        @JsonProperty("used")
        public Long used;
        /** Those that it accepts. */
        @JsonProperty("limit")
        public Long limit;
        /** Those of these instances, together. */
        @JsonProperty("own")
        public Long own;
        /** Its PgBouncer is on. */
        @JsonProperty("pooled")
        public Boolean pooled;
    }

    public static class ScalingEvent extends Data {
        @JsonProperty("time")
        public String time;
        /** How many there are since. */
        @JsonProperty("instances")
        public Long instances;
        @JsonProperty("added")
        public Boolean added;
        /** One of: overload, refusals, quiet, bounds. */
        @JsonProperty("cause")
        public String cause;
        /** One of: conn, cpu, mem, out, in, lat. */
        @JsonProperty("measure")
        public String measure;
        @JsonProperty("value")
        public Double value;
        @JsonProperty("threshold")
        public Double threshold;
    }

    /** Either a number of replicas or some rules. */
    public static class ScalingChange extends Data {
        /** Without the origin. */
        @JsonProperty("replicas")
        public Long replicas;
        @JsonProperty("auto")
        public ScalingRule auto;
        /** Accept that the replicas write to the volumes of the origin. */
        @JsonProperty("force")
        public Boolean force;
    }

    public static class ScalingStarted extends Data {
        @JsonProperty("scaling")
        public Scaling scaling;
        @JsonProperty("operations")
        public List<Operation> operations;
    }

    public static class HealthCheck extends Data {
        /**
         * `tcp` opens the port, `http` also expects an answer under 400. `udp`, for an entrypoint in UDP and its default, only makes sure that the port does not refuse: in UDP, silence is no failure.
         * One of: tcp, http, udp.
         */
        @JsonProperty("kind")
        public String kind;
        @JsonProperty("path")
        public String path;
        /** Seconds between two checks. */
        @JsonProperty("every")
        public Long every;
    }

    /** Automatic, or a certificate with its key. */
    public static class CertificateSource extends Data {
        @JsonProperty("auto")
        public Boolean auto;
        /** In PEM: the certificate, then the intermediate ones. */
        @JsonProperty("chain")
        public String chain;
        /** In PEM. */
        @JsonProperty("key")
        public String key;
    }

    /** What is absent does not change, or has its default value for a new entrypoint. */
    public static class EntrypointChange extends Data {
        /** A managed container or VM. The replicas of a container receive traffic too. */
        @JsonProperty("target")
        public String target;
        /** Known already if the instance only publishes one. */
        @JsonProperty("target_port")
        public Long targetPort;
        /** One of: https, http, tcp, udp. */
        @JsonProperty("protocol")
        public String protocol;
        /** Address of the node to listen on, every one when empty. */
        @JsonProperty("address")
        public String address;
        /** 443 for HTTPS and 80 for HTTP by default. */
        @JsonProperty("port")
        public Long port;
        /** Domain to answer to, every one when empty. */
        @JsonProperty("host")
        public String host;
        /** Makes the domain lead to this node. By default, when VirtualFleet manages it and nothing is there yet. */
        @JsonProperty("dns")
        public Boolean dns;
        @JsonProperty("certificate")
        public CertificateSource certificate;
        /** The isolated groups whose instances may use it, and nobody else. Everybody may when it is empty. */
        @JsonProperty("from")
        public List<String> from;
        /**
         * The IP addresses that may use it, such as `203.0.113.7`, or whole networks,
         * such as `2001:db8:1::/48`, and nobody else. Others get the answer of a domain
         * that does not exist. Everybody may when it is empty. With `from`, both the
         * addresses and the groups may.
         */
        @JsonProperty("allow")
        public List<String> allow;
        /**
         * Visitors must give it before anything else, over HTTPS only. Nothing gives it
         * back later. To change it closes what it had opened. Empty to ask for none.
         */
        @JsonProperty("password")
        public String password;
        /** Counts the visitors and the pages that they see. Off by default. */
        @JsonProperty("visits")
        public Boolean visits;
        /** The IP addresses and the networks whose visits do not count, such as yours. */
        @JsonProperty("uncounted")
        public List<String> uncounted;
        /**
         * In HTTP and HTTPS, the addresses and networks of the relays that stand before this
         * entrypoint, or `cloudflare` for all of its own. They are believed when they
         * say, in `X-Forwarded-For`, for whom they speak: this address is then the one that
         * `allow` checks, that the visits count and that the program gets. From anyone
         * else, this header is ignored.
         */
        @JsonProperty("relays")
        public List<String> relays;
        /**
         * In HTTP and HTTPS, shows a page that says so instead of the site, with the status
         * 503. The instances keep running, and get nothing.
         */
        @JsonProperty("maintenance")
        public Boolean maintenance;
        /** What the page of the maintenance says, as plain text. Empty for the usual words. */
        @JsonProperty("message")
        public String message;
        /**
         * In HTTP and HTTPS, the requests that one address may send in a minute, 10 at least,
         * or 0 for no limit, as by default. Beyond, it gets the status 429. Behind a relay
         * that `relays` does not name, all the visitors share one address, and so this limit.
         */
        @JsonProperty("visitor_limit")
        public Long visitorLimit;
        /** Sends port 80, in HTTP, to this HTTPS entrypoint. By default, only for a new one on port 443. */
        @JsonProperty("redirect")
        public Boolean redirect;
        @JsonProperty("check")
        public HealthCheck check;
        /** One of: least-conn, round-robin, weighted, sticky. */
        @JsonProperty("algorithm")
        public String algorithm;
        @JsonProperty("origin_weight")
        public Long originWeight;
        @JsonProperty("replica_weight")
        public Long replicaWeight;
        /** Requests at once for each instance, 0 for no limit. */
        @JsonProperty("max_active")
        public Long maxActive;
        /** One of: queue, reject. */
        @JsonProperty("over")
        public String over;
        /** Requests that may wait. */
        @JsonProperty("queue")
        public Long queue;
    }

    public static class EntrypointCreate extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("entrypoint")
        public EntrypointChange entrypoint;
        @JsonProperty("scaling")
        public ScalingChange scaling;
    }

    public static class Entrypoint extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("target")
        public String target;
        @JsonProperty("target_port")
        public Long targetPort;
        /** One of: https, http, tcp, udp. */
        @JsonProperty("protocol")
        public String protocol;
        @JsonProperty("address")
        public String address;
        @JsonProperty("port")
        public Long port;
        @JsonProperty("host")
        public String host;
        /** VirtualFleet makes the domain lead to this node. */
        @JsonProperty("dns")
        public Boolean dns;
        @JsonProperty("subdomain")
        public Subdomain subdomain;
        @JsonProperty("certificate")
        public EntrypointCertificate certificate;
        /** The only groups whose instances may use it. Absent for everybody. */
        @JsonProperty("from")
        public List<String> from;
        /** The only addresses and networks that may use it. Absent for everybody. */
        @JsonProperty("allow")
        public List<String> allow;
        /** Visitors must give a password. */
        @JsonProperty("password")
        public Boolean password;
        /** Its visitors are counted. */
        @JsonProperty("visits")
        public Boolean visits;
        /** The addresses and networks whose visits do not count. Absent for none. */
        @JsonProperty("uncounted")
        public List<String> uncounted;
        /** The relays that are believed about the address of the visitors. Absent for none. */
        @JsonProperty("relays")
        public List<String> relays;
        /** A page says that the site is in maintenance. */
        @JsonProperty("maintenance")
        public Boolean maintenance;
        /** What this page says, even when it is off. Absent for the usual words. */
        @JsonProperty("message")
        public String message;
        /** The requests that one address may send in a minute. Absent for no limit. */
        @JsonProperty("visitor_limit")
        public Long visitorLimit;
        /** It leads to a preview: its password is the one of all the previews of the project. */
        @JsonProperty("preview")
        public Boolean preview;
        /** Port 80, in HTTP, leads to it. */
        @JsonProperty("redirect")
        public Boolean redirect;
        /** Why the redirect does not work. */
        @JsonProperty("redirect_problem")
        public String redirectProblem;
        @JsonProperty("reach")
        public EntrypointReach reach;
        @JsonProperty("check")
        public HealthCheck check;
        /** One of: least-conn, round-robin, weighted, sticky. */
        @JsonProperty("algorithm")
        public String algorithm;
        @JsonProperty("origin_weight")
        public Long originWeight;
        @JsonProperty("replica_weight")
        public Long replicaWeight;
        @JsonProperty("max_active")
        public Long maxActive;
        /** One of: queue, reject. */
        @JsonProperty("over")
        public String over;
        @JsonProperty("queue")
        public Long queue;
        /**
         * `unavailable` when no instance can answer, `closed` when the port
         * cannot be opened, `maintenance` when a page says so instead of the site.
         * One of: serving, unavailable, closed, maintenance.
         */
        @JsonProperty("state")
        public String state;
        /** Why it is closed. */
        @JsonProperty("problem")
        public String problem;
        @JsonProperty("traffic")
        public Traffic traffic;
        /** The origin, then its replicas. */
        @JsonProperty("instances")
        public List<EntrypointInstance> instances;
        @JsonProperty("created_at")
        public String createdAt;
    }

    public static class VisitCount extends Data {
        /** Each fingerprint counts once. A home, or an office, often has a single address. */
        @JsonProperty("visitors")
        public Long visitors;
        /** How many times they came. A new visit begins after 30 minutes without a page. */
        @JsonProperty("visits")
        public Long visits;
        /** Pages seen, in HTTP and HTTPS only. */
        @JsonProperty("views")
        public Long views;
        /** Bytes received from them, in TCP and UDP only. */
        @JsonProperty("in")
        public Long in;
        /** Bytes sent to them, in TCP and UDP only. */
        @JsonProperty("out")
        public Long out;
    }

    /** The requests that are no page seen by somebody. */
    public static class VisitApart extends Data {
        /** Requests of the robots that say so and of the programs. */
        @JsonProperty("robots")
        public Long robots;
        /** Requests that got an error. */
        @JsonProperty("errors")
        public Long errors;
        /** What the pages load, and what programs ask for. */
        @JsonProperty("files")
        public Long files;
    }

    /** Where an address probably is. What is not known is absent. */
    public static class VisitPlace extends Data {
        /** Two letters, such as `FR`, or `local` for a private address. */
        @JsonProperty("country")
        public String country;
        @JsonProperty("city")
        public String city;
        /** Who gives access to the Internet. */
        @JsonProperty("provider")
        public String provider;
    }

    public static class VisitDay extends Data {
        /** In the time zone of the node, such as 2027-01-31. */
        @JsonProperty("date")
        public String date;
        @JsonProperty("count")
        public VisitCount count;
        @JsonProperty("apart")
        public VisitApart apart;
    }

    public static class VisitGroup extends Data {
        @JsonProperty("place")
        public VisitPlace place;
        @JsonProperty("count")
        public VisitCount count;
    }

    public static class VisitedPage extends Data {
        /** Without what follows `?`. What looks like a token is replaced by `…`. */
        @JsonProperty("path")
        public String path;
        @JsonProperty("count")
        public VisitCount count;
    }

    public static class Visitor extends Data {
        /** The fingerprint, which comes from the address and from a key of this entrypoint. */
        @JsonProperty("id")
        public String id;
        @JsonProperty("place")
        public VisitPlace place;
        @JsonProperty("count")
        public VisitCount count;
        /** It may come before the period. */
        @JsonProperty("first_at")
        public String firstAt;
        @JsonProperty("last_at")
        public String lastAt;
    }

    public static class VisitedView extends Data {
        @JsonProperty("time")
        public String time;
        @JsonProperty("visitor")
        public String visitor;
        @JsonProperty("place")
        public VisitPlace place;
        @JsonProperty("path")
        public String path;
    }

    /** The base that tells the places: DB-IP Lite, under the CC BY 4.0 licence. Who shows them must link to https://db-ip.com. */
    public static class VisitPlaces extends Data {
        /** False when the settings say not to. */
        @JsonProperty("wanted")
        public Boolean wanted;
        /** Of the base in use, such as 2027-01. Absent until there is one. */
        @JsonProperty("month")
        public String month;
        @JsonProperty("loading")
        public Boolean loading;
        /** Why there is none, or no newer one. */
        @JsonProperty("failure")
        public String failure;
    }

    public static class Visits extends Data {
        /** False when nobody counts the visitors now. What was counted stays. */
        @JsonProperty("counting")
        public Boolean counting;
        /** The visits of today alone take all the room that the settings give: no more are counted. */
        @JsonProperty("full")
        public Boolean full;
        /** The first day that is kept. */
        @JsonProperty("since")
        public String since;
        @JsonProperty("total")
        public VisitCount total;
        @JsonProperty("today")
        public VisitCount today;
        @JsonProperty("apart")
        public VisitApart apart;
        /** Every day of the period, the last one being today. */
        @JsonProperty("days")
        public List<VisitDay> days;
        /** The 50 first ones. */
        @JsonProperty("countries")
        public List<VisitGroup> countries;
        /** The 50 first ones. */
        @JsonProperty("cities")
        public List<VisitGroup> cities;
        /** The 50 first ones. */
        @JsonProperty("providers")
        public List<VisitGroup> providers;
        /** The 1000 most seen. */
        @JsonProperty("pages")
        public List<VisitedPage> pages;
        /** How many different pages were seen. */
        @JsonProperty("pages_seen")
        public Long pagesSeen;
        /** The last 100 who came. */
        @JsonProperty("visitors")
        public List<Visitor> visitors;
        /** The last 50 pages seen. */
        @JsonProperty("latest")
        public List<VisitedView> latest;
        @JsonProperty("places")
        public VisitPlaces places;
    }

    public static class VisitTrail extends Data {
        @JsonProperty("visitor")
        public Visitor visitor;
        /** The pages, the first one first: the last 200 at most. */
        @JsonProperty("steps")
        public List<VisitStep> steps;
        /** There are older ones. */
        @JsonProperty("more")
        public Boolean more;
    }

    public static class VisitStep extends Data {
        @JsonProperty("time")
        public String time;
        @JsonProperty("path")
        public String path;
        /** Another visit begins. */
        @JsonProperty("begins")
        public Boolean begins;
    }

    /**
     * Whether the Internet reaches it by its domain. Absent without a domain,
     * when the domain only leads to private addresses, and before the first look.
     */
    public static class EntrypointReach extends Data {
        /**
         * `confirmed`: someone came from the Internet in the last day, or the node
         * finds itself at its public address. `unconfirmed`: neither, which is not
         * always a problem, since some routers do not let the node come back to
         * itself. `elsewhere`: the domain leads to another address than the one of
         * the node, as it does behind a relay. `nowhere`: it has no address.
         * One of: confirmed, unconfirmed, elsewhere, nowhere.
         */
        @JsonProperty("state")
        public String state;
        /** Where the domain leads. */
        @JsonProperty("addresses")
        public List<String> addresses;
        /**
         * What the node meets at the public address: itself, another program,
         * something that nothing identifies, a refusal, or no answer.
         * One of: self, other, open, refused, silent.
         */
        @JsonProperty("found")
        public String found;
        /** The private address of the node, when what links it to the Internet must send the ports there. */
        @JsonProperty("forward_to")
        public String forwardTo;
        /** Those that must be open from the Internet, the one of the redirect included. */
        @JsonProperty("ports")
        public List<Long> ports;
        /** When someone last came from the Internet, since the server started. */
        @JsonProperty("visited_at")
        public String visitedAt;
        @JsonProperty("checked_at")
        public String checkedAt;
    }

    public static class EntrypointCertificate extends Data {
        @JsonProperty("auto")
        public Boolean auto;
        /**
         * `failed` when there is none, or when it is old and cannot be renewed.
         * One of: pending, valid, failed, expired.
         */
        @JsonProperty("state")
        public String state;
        @JsonProperty("issuer")
        public String issuer;
        @JsonProperty("expires_at")
        public String expiresAt;
        /**
         * Why the last request failed: the authority did not find this node
         * behind the domain, refused because there were too many requests, or
         * did not answer. `provider`: the DNS provider did not take the proof.
         * One of: domain, rate_limit, unreachable, provider, other.
         */
        @JsonProperty("reason")
        public String reason;
        /** What the authority said. */
        @JsonProperty("failure")
        public String failure;
        @JsonProperty("next_try")
        public String nextTry;
    }

    public static class EntrypointInstance extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("replica")
        public Boolean replica;
        /** One of: receiving, starting, failing, draining, paused, down. */
        @JsonProperty("state")
        public String state;
        /** What its health check found. */
        @JsonProperty("failure")
        public String failure;
        /** The user took it out. */
        @JsonProperty("paused")
        public Boolean paused;
        @JsonProperty("traffic")
        public Traffic traffic;
    }

    /**
     * An average over the last seconds. In TCP, a request is a connection. In UDP,
     * it is a session: what an address and a port of a client exchange with an
     * instance, until a silence.
     */
    public static class Traffic extends Data {
        /** Per second. */
        @JsonProperty("requests")
        public Double requests;
        /** Per second. */
        @JsonProperty("errors")
        public Double errors;
        /** Seconds before the answer that 95 % of the requests do not exceed. Absent without a request. */
        @JsonProperty("latency")
        public Double latency;
        /** Requests in progress. */
        @JsonProperty("active")
        public Long active;
        /** Requests that wait for room. */
        @JsonProperty("waiting")
        public Long waiting;
        /** Bytes per second from the clients. */
        @JsonProperty("in")
        public Double in;
        /** Bytes per second to the clients. */
        @JsonProperty("out")
        public Double out;
    }

    public static class EntrypointList extends Data {
        @JsonProperty("items")
        public List<Entrypoint> items;
        /** Among 80 and 443, those that another program has. */
        @JsonProperty("busy_ports")
        public List<BusyPort> busyPorts;
        /** Who issues the automatic certificates. */
        @JsonProperty("authority")
        public String authority;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class BusyPort extends Data {
        @JsonProperty("port")
        public Long port;
        /** The program or the container that has it, if it is known. */
        @JsonProperty("holder")
        public String holder;
    }

    public static class CheckList extends Data {
        @JsonProperty("items")
        public List<CheckResult> items;
    }

    public static class CheckResult extends Data {
        /** One of: port, redirect, domain, target, state. */
        @JsonProperty("subject")
        public String subject;
        /** One of: ok, warning, failed. */
        @JsonProperty("status")
        public String status;
        /** One of: port_free, port_shared, port_taken, port_denied, redirect_ready, redirect_taken, redirect_denied, redirect_answered, domain_here, domain_elsewhere, domain_unknown, domain_taken, domain_managed, target_answers, target_silent, target_unhealthy, target_stopped, local_state. */
        @JsonProperty("reason")
        public String reason;
        @JsonProperty("details")
        public Map<String, String> details;
    }

    public static class Plan extends Data {
        @JsonProperty("actions")
        public List<String> actions;
        /** The settings that would change. */
        @JsonProperty("changes")
        public List<SettingChange> changes;
        /** The running instances that would stop for a while. */
        @JsonProperty("interrupts")
        public List<String> interrupts;
        /** Others may be touched too, but an engine inside does not answer. */
        @JsonProperty("unlisted")
        public Boolean unlisted;
        /**
         * For a deletion: the disks or volumes that VirtualFleet made for the
         * instance. They are deleted with it, unless `keep_volumes`. The others
         * always stay.
         */
        @JsonProperty("volumes")
        public List<String> volumes;
        /** What it is better to know first, such as a lack of memory. */
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class SettingChange extends Data {
        @JsonProperty("setting")
        public String setting;
        /** Absent for the default value. */
        @JsonProperty("before")
        public Object before;
        /** Absent for the default value. */
        @JsonProperty("after")
        public Object after;
        /**
         * `live`: at once. `restart`: when the instance starts again.
         * `recreate`: in a new container, which keeps the volumes.
         * One of: live, restart, recreate.
         */
        @JsonProperty("effect")
        public String effect;
    }

    public static class Operation extends Data {
        @JsonProperty("id")
        public String id;
        /** One of: create, start, stop, restart, delete, change, clone, restore, adopt, settle, release, backup, recover, snapshot, revert, drop-snapshot. */
        @JsonProperty("action")
        public String action;
        @JsonProperty("instance")
        public String instance;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** One of: pending, running, succeeded, failed. */
        @JsonProperty("status")
        public String status;
        @JsonProperty("error")
        public String error;
        /** Who asked for it. Absent for the operations of older versions. */
        @JsonProperty("actor")
        public Actor actor;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("finished_at")
        public String finishedAt;
        /**
         * What it is better to know, such as a lack of memory. Only in the
         * answer to the request for the operation.
         */
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class OperationList extends Data {
        @JsonProperty("items")
        public List<Operation> items;
    }

    public static class Network extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: docker, libvirt. */
        @JsonProperty("engine")
        public String engine;
        /** One of: managed, external, orphan. */
        @JsonProperty("ownership")
        public String ownership;
        /**
         * Absent for a network that VirtualFleet cannot make.
         * One of: nat, isolated, bridge.
         */
        @JsonProperty("kind")
        public String kind;
        /** It holds the instances that name no network. */
        @JsonProperty("default")
        public Boolean default_;
        @JsonProperty("driver")
        public String driver;
        @JsonProperty("subnets")
        public List<String> subnets;
        /** The network card of the node that a bridge uses. */
        @JsonProperty("interface")
        public String interface_;
        @JsonProperty("project")
        public String project;
        /** The only group that may use it. */
        @JsonProperty("group")
        public String group;
        @JsonProperty("members")
        public List<NetworkMember> members;
    }

    public static class NetworkMember extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** Absent when the instance is stopped, or when only the router of the local network knows it. */
        @JsonProperty("address")
        public String address;
    }

    public static class NetworkList extends Data {
        @JsonProperty("items")
        public List<Network> items;
        /** The network cards of the node, for a bridge. */
        @JsonProperty("cards")
        public List<NetworkCard> cards;
        /** A range of addresses that nothing uses. */
        @JsonProperty("free_range")
        public String freeRange;
        /** A private IPv6 range that nothing uses. */
        @JsonProperty("free_range6")
        public String freeRange6;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class NetworkCard extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("addresses")
        public List<String> addresses;
        @JsonProperty("gateway")
        public String gateway;
        /** It is a bridge of the node: the VMs on it reach the node too. */
        @JsonProperty("bridge")
        public Boolean bridge;
        /** A Wi-Fi card cannot carry a bridge. */
        @JsonProperty("wireless")
        public Boolean wireless;
    }

    public static class NetworkCreate extends Data {
        @JsonProperty("name")
        public String name;
        /**
         * The instances that the network is for.
         * One of: vm, ctr.
         */
        @JsonProperty("type")
        public String type;
        /** One of: nat, isolated, bridge. */
        @JsonProperty("kind")
        public String kind;
        /**
         * Such as 10.84.1.0/24, a free one by default. For the containers of a
         * bridge, the part of the local network that they may take, outside the
         * addresses that its router gives.
         */
        @JsonProperty("range")
        public String range;
        /**
         * IPv6 addresses too, for a network that is not a bridge: `auto`, or a
         * range from /48 to /112. The node hides a private one, inside fd00::/8,
         * behind its own address. It passes a public one on: a router must send it
         * to the node, and its instances are then reached directly, on the ports
         * that a VM opens or that a container publishes.
         */
        @JsonProperty("range6")
        public String range6;
        /** The network card of the node, for a bridge. The only one by default. */
        @JsonProperty("interface")
        public String interface_;
    }

    public static class BridgeCreate extends Data {
        /** The network card of the node. The only one by default. */
        @JsonProperty("card")
        public String card;
        /**
         * Go on although rules of the firewall of the node name the card, or cannot be
         * read. With a bridge, they no longer see what comes in. The dry run gives them
         * in `warnings`.
         */
        @JsonProperty("accept_firewall")
        public Boolean acceptFirewall;
    }

    public static class BridgeList extends Data {
        @JsonProperty("items")
        public List<Bridge> items;
        @JsonProperty("trial")
        public BridgeTrial trial;
    }

    public static class Bridge extends Data {
        @JsonProperty("name")
        public String name;
        /** The network card that it holds. */
        @JsonProperty("card")
        public String card;
        /** What sets the network of the node, such as `systemd-networkd`. */
        @JsonProperty("manager")
        public String manager;
        /** What VirtualFleet wrote for it. */
        @JsonProperty("files")
        public List<String> files;
        /** The networks that use it. */
        @JsonProperty("networks")
        public List<String> networks;
        @JsonProperty("created_at")
        public String createdAt;
    }

    /** The first rule that matches decides. What is absent matches everything. */
    public static class FirewallRule extends Data {
        /** One of: allow, deny, reject, limit. */
        @JsonProperty("action")
        public String action;
        /** One of: in, out, forward. */
        @JsonProperty("direction")
        public String direction;
        /** One of the `protocols` of the driver, such as tcp. */
        @JsonProperty("protocol")
        public String protocol;
        /** Of the destination: 22, 8000:8010, or several with commas. */
        @JsonProperty("ports")
        public String ports;
        @JsonProperty("source_ports")
        public String sourcePorts;
        /** An address or a network, such as 192.168.1.0/24. */
        @JsonProperty("from")
        public String from;
        @JsonProperty("to")
        public String to;
        /** The interface of the node that it comes through. */
        @JsonProperty("enter")
        public String enter;
        /** The interface of the node that it goes out by. */
        @JsonProperty("leave")
        public String leave;
        /** One of: ipv4, ipv6. */
        @JsonProperty("family")
        public String family;
        @JsonProperty("comment")
        public String comment;
        /**
         * What goes to the journal: the connections that begin, or every packet.
         * One of: new, all.
         */
        @JsonProperty("log")
        public String log;
        /** It is kept, and does nothing. */
        @JsonProperty("disabled")
        public Boolean disabled;
        /** The profile of UFW that the ports come from. */
        @JsonProperty("app")
        public String app;
        /** A rule of the driver that the other fields cannot tell. It can be moved or deleted, not changed. */
        @JsonProperty("foreign")
        public String foreign;
    }

    public static class FirewallRedirect extends Data {
        /** One of: tcp, udp. */
        @JsonProperty("protocol")
        public String protocol;
        /** The one of the node. */
        @JsonProperty("port")
        public Long port;
        /** Another port of the node, or an address and a port such as 192.168.1.20:80. */
        @JsonProperty("to")
        public String to;
        /** Only for this address or network. */
        @JsonProperty("from")
        public String from;
        @JsonProperty("enter")
        public String enter;
        @JsonProperty("comment")
        public String comment;
        @JsonProperty("disabled")
        public Boolean disabled;
    }

    /** What happens to what no rule matches. */
    public static class FirewallDefaults extends Data {
        /** One of: allow, deny, reject, limit. */
        @JsonProperty("in")
        public String in;
        /** One of: allow, deny, reject, limit. */
        @JsonProperty("out")
        public String out;
        /** One of: allow, deny, reject, limit. */
        @JsonProperty("forward")
        public String forward;
        /**
         * For the ports that containers publish and that no rule names: `allow` or `deny`. Once a rule lets someone in to such a port, `in` applies to the others.
         * One of: allow, deny, reject, limit.
         */
        @JsonProperty("published")
        public String published;
    }

    public static class FirewallConfig extends Data {
        /** `ufw` or `nftables`. Only one applies at a time. */
        @JsonProperty("driver")
        public String driver;
        @JsonProperty("enabled")
        public Boolean enabled;
        @JsonProperty("defaults")
        public FirewallDefaults defaults;
        /** One of the `logging` of the driver, from `off`. */
        @JsonProperty("logging")
        public String logging;
        @JsonProperty("rules")
        public List<FirewallRule> rules;
        @JsonProperty("redirects")
        public List<FirewallRedirect> redirects;
    }

    public static class FirewallChange extends Data {
        @JsonProperty("config")
        public FirewallConfig config;
        /** The one of the firewall that was read. */
        @JsonProperty("revision")
        public String revision;
        /** The one of the account. Neither a check nor the socket of the node needs it. */
        @JsonProperty("password")
        public String password;
        /** Of the authenticator app, or a recovery code. Only with the double authentication. */
        @JsonProperty("code")
        public String code;
    }

    public static class FirewallDriver extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("installed")
        public Boolean installed;
        @JsonProperty("active")
        public Boolean active;
        /** The one to install to have it. */
        @JsonProperty("package")
        public String package_;
        @JsonProperty("protocols")
        public List<String> protocols;
        @JsonProperty("logging")
        public List<String> logging;
        /** It can redirect ports. */
        @JsonProperty("redirects")
        public Boolean redirects;
        /** A rule can log every packet. */
        @JsonProperty("log_all")
        public Boolean logAll;
    }

    public static class FirewallOthers extends Data {
        /** The program that made them, when their names tell: docker, libvirt, fail2ban or virtualfleet. */
        @JsonProperty("owner")
        public String owner;
        @JsonProperty("table")
        public String table;
        @JsonProperty("lines")
        public List<String> lines;
    }

    /** The last change, unless it was kept. */
    public static class FirewallTrial extends Data {
        @JsonProperty("id")
        public String id;
        /**
         * `applying`, then `waiting` for someone to keep it. Else `undoing`, then
         * `undone`, or `broken` when the node could not go back.
         * One of: applying, waiting, undoing, undone, broken.
         */
        @JsonProperty("phase")
        public String phase;
        /** Seconds left to keep it, while it waits. */
        @JsonProperty("remaining")
        public Long remaining;
        /**
         * Why it was undone: nobody kept it in time, someone canceled it, or it could not be applied.
         * One of: expired, canceled, failed.
         */
        @JsonProperty("cause")
        public String cause;
        /** The same in words. */
        @JsonProperty("reason")
        public String reason;
        @JsonProperty("started")
        public String started;
    }

    public static class Firewall extends Data {
        @JsonProperty("config")
        public FirewallConfig config;
        /** It changes with the rules, whoever changes them. */
        @JsonProperty("revision")
        public String revision;
        @JsonProperty("drivers")
        public List<FirewallDriver> drivers;
        /** VirtualFleet changed it already. */
        @JsonProperty("managed")
        public Boolean managed;
        @JsonProperty("others")
        public List<FirewallOthers> others;
        /** A firewall that VirtualFleet does not know how to change, such as firewalld. Nothing can be changed while it runs. */
        @JsonProperty("blocker")
        public String blocker;
        @JsonProperty("trial")
        public FirewallTrial trial;
    }

    public static class FirewallClosure extends Data {
        @JsonProperty("protocol")
        public String protocol;
        @JsonProperty("port")
        public Long port;
        /** One of: ipv4, ipv6. */
        @JsonProperty("families")
        public List<String> families;
        /**
         * What answers there: the SSH of the node, the interface of VirtualFleet, an entrypoint, an instance or another program.
         * One of: ssh, interface, entrypoint, instance, program.
         */
        @JsonProperty("role")
        public String role;
        @JsonProperty("name")
        public String name;
        /** Only for some of those who can come. */
        @JsonProperty("partly")
        public Boolean partly;
    }

    public static class FirewallPlan extends Data {
        /** The ports in use that it closes, those of the node that matter most first. */
        @JsonProperty("closes")
        public List<FirewallClosure> closes;
        /** You could not come back from where you are. */
        @JsonProperty("session")
        public Boolean session;
        /** The node would no longer reach the Internet by itself: no name, no update. */
        @JsonProperty("outgoing")
        public Boolean outgoing;
    }

    public static class FirewallAnswer extends Data {
        /** The `id` of the change that is tried. */
        @JsonProperty("trial")
        public String trial;
    }

    public static class FirewallEntry extends Data {
        @JsonProperty("at")
        public String at;
        /** It was let in. */
        @JsonProperty("passed")
        public Boolean passed;
        @JsonProperty("enter")
        public String enter;
        @JsonProperty("leave")
        public String leave;
        @JsonProperty("from")
        public String from;
        @JsonProperty("to")
        public String to;
        @JsonProperty("protocol")
        public String protocol;
        @JsonProperty("port")
        public Long port;
    }

    /** The last change of the network, unless it was kept. */
    public static class BridgeTrial extends Data {
        @JsonProperty("bridge")
        public String bridge;
        @JsonProperty("card")
        public String card;
        /** One of: create, remove. */
        @JsonProperty("action")
        public String action;
        /**
         * `applying`, then `waiting` for someone to keep it. Else `undoing`, then
         * `undone`, or `broken` when the node only has its address back until it
         * starts again.
         * One of: applying, waiting, undoing, undone, broken.
         */
        @JsonProperty("phase")
        public String phase;
        /** Seconds left to keep it, while it waits. */
        @JsonProperty("remaining")
        public Long remaining;
        /**
         * Why it was undone: nobody kept it in time, someone canceled it, or the network did not answer.
         * One of: expired, canceled, failed.
         */
        @JsonProperty("cause")
        public String cause;
        /** The same in words. */
        @JsonProperty("reason")
        public String reason;
    }

    public static class Volume extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: docker, libvirt. */
        @JsonProperty("engine")
        public String engine;
        /** One of: volume, disk, iso, image. */
        @JsonProperty("kind")
        public String kind;
        /** One of: managed, external, orphan. */
        @JsonProperty("ownership")
        public String ownership;
        /** libvirt storage pool. */
        @JsonProperty("pool")
        public String pool;
        /** For a container volume in a pool, the directory of the node with its files. They stay when the volume is deleted. */
        @JsonProperty("path")
        public String path;
        /** The most it can hold. Absent without a limit. */
        @JsonProperty("capacity")
        public Long capacity;
        /** What it takes. Absent while it is not known. */
        @JsonProperty("used")
        public Long used;
        @JsonProperty("project")
        public String project;
        /** The instance that it was made for, which may be gone. */
        @JsonProperty("made_for")
        public String madeFor;
        /** The instances that have it, running or not. */
        @JsonProperty("used_by")
        public List<String> usedBy;
        /** Other disks only hold their differences with it. */
        @JsonProperty("base")
        public Boolean base;
    }

    public static class VolumeCreate extends Data {
        @JsonProperty("name")
        public String name;
        /** A storage pool of the node. By default, the volume is where Docker keeps its own. */
        @JsonProperty("pool")
        public String pool;
    }

    public static class VolumeList extends Data {
        @JsonProperty("items")
        public List<Volume> items;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class Pool extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: managed, external, orphan. */
        @JsonProperty("ownership")
        public String ownership;
        /** Absent unless it is a directory of the node. */
        @JsonProperty("path")
        public String path;
        @JsonProperty("active")
        public Boolean active;
        /** It holds the images, and the disks that name no pool. */
        @JsonProperty("default")
        public Boolean default_;
        @JsonProperty("capacity")
        public Long capacity;
        @JsonProperty("available")
        public Long available;
        @JsonProperty("volumes")
        public Long volumes;
    }

    public static class PoolList extends Data {
        @JsonProperty("items")
        public List<Pool> items;
    }

    public static class PoolCreate extends Data {
        @JsonProperty("name")
        public String name;
        /** A directory of the node. It is made if it is missing. */
        @JsonProperty("path")
        public String path;
    }

    public static class StoredImage extends Data {
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("id")
        public String id;
        /** Absent when another version has taken it, or when it came from an address. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("title")
        public String title;
        /** The start of its checksum, empty until it is there. */
        @JsonProperty("version")
        public String version;
        /** Its checksum is the one that its publisher gives. */
        @JsonProperty("verified")
        public Boolean verified;
        @JsonProperty("size")
        public Long size;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("used_by")
        public List<String> usedBy;
        /** One of: ready, downloading, failed. */
        @JsonProperty("state")
        public String state;
        /**
         * `available` when the node does not have the latest version, `old` when
         * it also has a newer one. Without a check, only `old` can be there.
         * One of: current, available, old.
         */
        @JsonProperty("update")
        public String update;
        /** Why the last download failed. */
        @JsonProperty("error")
        public String error;
        /**
         * For a container image: those that do not run the latest version of
         * this name. `updateImage` replaces them.
         */
        @JsonProperty("outdated")
        public List<String> outdated;
    }

    public static class ImageRenewal extends Data {
        /** The image of the containers, such as postgres:18. */
        @JsonProperty("name")
        public String name;
    }

    public static class StoredImageList extends Data {
        @JsonProperty("items")
        public List<StoredImage> items;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class BuildCache extends Data {
        /** The one whose VM it is in. Nothing for the node. */
        @JsonProperty("project")
        public String project;
        /** In bytes. What an image holds too does not count. */
        @JsonProperty("size")
        public Long size;
        /** What clearing the builds of VirtualFleet alone would free. */
        @JsonProperty("own")
        public Long own;
        /**
         * The disk of the cache is mounted with "discard": deleting a lot at once may
         * slow it for hours. Only known on the node.
         */
        @JsonProperty("discard")
        public Boolean discard;
    }

    public static class BuildCacheList extends Data {
        /**
         * In bytes, the room that what the builds of VirtualFleet left may take on each
         * engine: 0 for no limit. It is a setting.
         */
        @JsonProperty("limit")
        public Long limit;
        @JsonProperty("items")
        public List<BuildCache> items;
        @JsonProperty("warnings")
        public List<String> warnings;
    }

    public static class Registry extends Data {
        @JsonProperty("host")
        public String host;
        @JsonProperty("username")
        public String username;
        @JsonProperty("changed_at")
        public String changedAt;
    }

    public static class RegistryList extends Data {
        @JsonProperty("items")
        public List<Registry> items;
    }

    public static class RegistryChange extends Data {
        @JsonProperty("username")
        public String username;
        /** A password, or better, a token that can only read. */
        @JsonProperty("password")
        public String password;
    }

    /** A value that a script asks for. */
    public static class ScriptInput extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        @JsonProperty("default")
        public String default_;
        @JsonProperty("required")
        public Boolean required;
        /** Neither the state nor the log shows it. */
        @JsonProperty("secret")
        public Boolean secret;
    }

    public static class Script extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        @JsonProperty("text")
        public String text;
        @JsonProperty("inputs")
        public List<ScriptInput> inputs;
        @JsonProperty("changed_at")
        public String changedAt;
    }

    public static class Backup extends Data {
        @JsonProperty("id")
        public String id;
        /** It is the state of VirtualFleet, and has no instance. */
        @JsonProperty("state")
        public Boolean state;
        @JsonProperty("instance")
        public String instance;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("group")
        public String group;
        /** The instance still exists. */
        @JsonProperty("exists")
        public Boolean exists;
        @JsonProperty("destination")
        public String destination;
        /** The one that asked for it. */
        @JsonProperty("schedule")
        public String schedule;
        /**
         * `safety`: made before a restore, to be able to go back. `update`: made before an update.
         * One of: manual, schedule, safety, update.
         */
        @JsonProperty("reason")
        public String reason;
        /** One of: waiting, running, succeeded, failed. */
        @JsonProperty("status")
        public String status;
        /** Why it failed. On one that succeeded, what the last check found. */
        @JsonProperty("error")
        public String error;
        /** In the destination, in bytes. */
        @JsonProperty("size")
        public Long size;
        /** While it runs, what was read so far. */
        @JsonProperty("read")
        public Long read;
        /**
         * What the copy is worth. `clean`: the instance was stopped, `frozen`: its files
         * were settled first, `crash`: as after a power cut, which databases and file
         * systems recover from, `live`: files changed during the copy.
         * One of: clean, frozen, crash, live.
         */
        @JsonProperty("consistency")
        public String consistency;
        /** What the backup does not have. */
        @JsonProperty("warnings")
        public List<String> warnings;
        @JsonProperty("export")
        public BackupExport export;
        @JsonProperty("trial")
        public BackupTrial trial;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("finished_at")
        public String finishedAt;
        /** When VirtualFleet deletes it. Absent when only its schedule decides. */
        @JsonProperty("expires_at")
        public String expiresAt;
        @JsonProperty("checked_at")
        public String checkedAt;
    }

    public static class BackupFiles extends Data {
        /**
         * `unread` means that the backup must be read to its end first, and `reading` that it goes on.
         * One of: ready, unread, reading.
         */
        @JsonProperty("state")
        public String state;
        /** What there is to read, in bytes. */
        @JsonProperty("size")
        public Long size;
        /** What was read so far. */
        @JsonProperty("read")
        public Long read;
        /** The directory, as the container has it. */
        @JsonProperty("path")
        public String path;
        /** What it has, the directories first. At most 2000. */
        @JsonProperty("items")
        public List<BackupFile> items;
        /** How many there are. */
        @JsonProperty("total")
        public Long total;
    }

    public static class BackupFile extends Data {
        @JsonProperty("path")
        public String path;
        /**
         * A `hardlink` is the same file as its target. `other` is a socket, a pipe or a device.
         * One of: file, directory, link, hardlink, other.
         */
        @JsonProperty("kind")
        public String kind;
        @JsonProperty("size")
        public Long size;
        @JsonProperty("modified_at")
        public String modifiedAt;
        /** Of a link. */
        @JsonProperty("target")
        public String target;
    }

    /** What the instance exported just before the backup. Absent when nothing was asked for. */
    public static class BackupExport extends Data {
        /**
         * The one that VirtualFleet knows how to load again. Absent when a command of the user made the export.
         * One of: postgresql, mariadb.
         */
        @JsonProperty("database")
        public String database;
        /** In bytes, before the compression. */
        @JsonProperty("size")
        public Long size;
        /** Why there is none. The rest of the backup is good. */
        @JsonProperty("error")
        public String error;
    }

    /**
     * What became of a copy restored from this backup, which had no network and nothing of
     * the node, and was deleted at once. Absent when it was not the last one to be tried.
     */
    public static class BackupTrial extends Data {
        /**
         * `skipped`: the copy could not be made, which says nothing of the backup.
         * One of: running, succeeded, failed, skipped.
         */
        @JsonProperty("status")
        public String status;
        /** Why the copy does not start, or was not made. */
        @JsonProperty("error")
        public String error;
        /** What to know about it, such as what the copy did without. */
        @JsonProperty("notes")
        public List<String> notes;
        @JsonProperty("started_at")
        public String startedAt;
        @JsonProperty("finished_at")
        public String finishedAt;
    }

    public static class BackupList extends Data {
        @JsonProperty("items")
        public List<Backup> items;
    }

    public static class BackupCreate extends Data {
        /** Not needed when there is only one. */
        @JsonProperty("destination")
        public String destination;
        /** One of: pause, stop, live. */
        @JsonProperty("mode")
        public String mode;
    }

    public static class StateBackupCreate extends Data {
        /** Not needed when there is only one. */
        @JsonProperty("destination")
        public String destination;
    }

    public static class Snapshot extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("instance")
        public String instance;
        /** One of: ready, busy, lost, unknown. */
        @JsonProperty("status")
        public String status;
        /** Made before going back to another one, and deleted at `expires_at`. */
        @JsonProperty("auto")
        public Boolean auto;
        /** The guest had written everything on its disks. */
        @JsonProperty("frozen")
        public Boolean frozen;
        /** The VM did not run. Without this nor `frozen`, its disks are as after a power cut. */
        @JsonProperty("off")
        public Boolean off;
        /** The name of the one before it. */
        @JsonProperty("parent")
        public String parent;
        /** The VM goes on from this one. */
        @JsonProperty("current")
        public Boolean current;
        /** Those that must be deleted before this one can be. */
        @JsonProperty("needed_by")
        public List<String> neededBy;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("expires_at")
        public String expiresAt;
    }

    public static class SnapshotList extends Data {
        @JsonProperty("items")
        public List<Snapshot> items;
    }

    public static class SnapshotCreate extends Data {
        /** Lowercase letters, digits and dashes. */
        @JsonProperty("name")
        public String name;
    }

    public static class SnapshotRevert extends Data {
        /** Keep first what the VM holds. Without it nothing brings it back. */
        @JsonProperty("safety")
        public Boolean safety;
        /** Accept that what runs stops for a while. */
        @JsonProperty("restart")
        public Boolean restart;
    }

    public static class BackupRestore extends Data {
        /** Of a new instance. Without it, the data go back to where they come from. */
        @JsonProperty("name")
        public String name;
        /** Of the new instance. */
        @JsonProperty("group")
        public String group;
        /** Save first what the instance holds. Without it nothing brings it back. */
        @JsonProperty("safety")
        public Boolean safety;
        /** Accept that what runs stops for a while. */
        @JsonProperty("restart")
        public Boolean restart;
        /** Only load the export of the backup, in a database that runs. */
        @JsonProperty("export")
        public Boolean export;
        /** Only put this file, or this directory, back in the container that was saved. Such as /data/notes.txt. */
        @JsonProperty("file")
        public String file;
        /** With `export`, another instance that exists and runs the same kind of database. By default, the one that was saved. */
        @JsonProperty("into")
        public String into;
    }

    public static class BackupDestination extends Data {
        @JsonProperty("name")
        public String name;
        /** The directory, or the address of the bucket: `s3://host/bucket/directory`. */
        @JsonProperty("path")
        public String path;
        @JsonProperty("s3")
        public S3Storage s3;
        /** Why nothing can go there now. */
        @JsonProperty("problem")
        public String problem;
        /** Where its disk is mounted. `/` is the disk of the system. */
        @JsonProperty("mount")
        public String mount;
        /** An S3 storage does not tell it. */
        @JsonProperty("free")
        public Long free;
        @JsonProperty("capacity")
        public Long capacity;
        @JsonProperty("backups")
        public Long backups;
        /** Of all its backups. */
        @JsonProperty("size")
        public Long size;
        /** Those that save there. */
        @JsonProperty("schedules")
        public List<String> schedules;
        /** What is good to know, when it was just added. */
        @JsonProperty("notes")
        public List<String> notes;
        @JsonProperty("created_at")
        public String createdAt;
    }

    public static class BackupDestinationList extends Data {
        @JsonProperty("items")
        public List<BackupDestination> items;
        /** Someone took a copy of the key. Until then, losing the node means losing the backups. */
        @JsonProperty("key_saved")
        public Boolean keySaved;
    }

    /** Either `path` or `s3`. */
    public static class BackupDestinationCreate extends Data {
        /** The whole path of a directory of the node, such as /mnt/backups. */
        @JsonProperty("path")
        public String path;
        @JsonProperty("s3")
        public S3StorageChange s3;
    }

    /** How to reach a bucket. Its keys are never given back. */
    public static class S3Storage extends Data {
        @JsonProperty("endpoint")
        public String endpoint;
        @JsonProperty("region")
        public String region;
        @JsonProperty("bucket")
        public String bucket;
        @JsonProperty("prefix")
        public String prefix;
        @JsonProperty("upload_limit")
        public Long uploadLimit;
    }

    public static class S3StorageChange extends Data {
        /** The address of the storage, such as https://s3.example.org. Without http:// it uses TLS. */
        @JsonProperty("endpoint")
        public String endpoint;
        /** VirtualFleet asks the storage for it when it is absent. */
        @JsonProperty("region")
        public String region;
        @JsonProperty("bucket")
        public String bucket;
        /** A directory in the bucket, which it may share with other programs or other nodes. */
        @JsonProperty("prefix")
        public String prefix;
        /** The ID of the key. Absent together with `secret_key`, a storage that is already known keeps its own. */
        @JsonProperty("access_key")
        public String accessKey;
        @JsonProperty("secret_key")
        public String secretKey;
        /** In megabits per second. There is none when it is absent or zero. */
        @JsonProperty("upload_limit")
        public Long uploadLimit;
    }

    public static class BackupScan extends Data {
        /** The backups that came back in the list. */
        @JsonProperty("found")
        public Long found;
        /** Those that are damaged, or that another key encrypted. */
        @JsonProperty("unreadable")
        public Long unreadable;
    }

    public static class BackupScheduleChange extends Data {
        /** Not needed when there is only one. */
        @JsonProperty("destination")
        public String destination;
        /** A second destination, which receives the same backups. Each one keeps as many, and one that fails does not stop the other. */
        @JsonProperty("copy_to")
        public String copyTo;
        /** Save every instance, even those to come. */
        @JsonProperty("all")
        public Boolean all;
        /** Instances to leave out of `all`. */
        @JsonProperty("except")
        public List<String> except;
        @JsonProperty("groups")
        public List<String> groups;
        @JsonProperty("instances")
        public List<String> instances;
        /** Save the state of VirtualFleet too. */
        @JsonProperty("state")
        public Boolean state;
        /** In the time of the node, such as 02:00. */
        @JsonProperty("time")
        public String time;
        /**
         * Every day when empty.
         * One of: monday, tuesday, wednesday, thursday, friday, saturday, sunday.
         */
        @JsonProperty("days")
        public List<String> days;
        /** How many backups of each instance to keep. */
        @JsonProperty("keep")
        public Long keep;
        /** How long to keep them. One goes away when neither `keep` nor `keep_days` holds it, and all of them stay without both. */
        @JsonProperty("keep_days")
        public Long keepDays;
        /** One of: pause, stop, live. */
        @JsonProperty("mode")
        public String mode;
        @JsonProperty("paused")
        public Boolean paused;
        /** Restore a backup of each instance in a copy about once a month, to see whether it starts. The copy has no network and nothing of the node, and is deleted at once. */
        @JsonProperty("trial")
        public Boolean trial;
    }

    public static class BackupSchedule extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("destination")
        public String destination;
        /** The second destination, if any. */
        @JsonProperty("copy_to")
        public String copyTo;
        @JsonProperty("all")
        public Boolean all;
        @JsonProperty("except")
        public List<String> except;
        @JsonProperty("groups")
        public List<String> groups;
        @JsonProperty("instances")
        public List<String> instances;
        @JsonProperty("state")
        public Boolean state;
        @JsonProperty("time")
        public String time;
        /** One of: monday, tuesday, wednesday, thursday, friday, saturday, sunday. */
        @JsonProperty("days")
        public List<String> days;
        @JsonProperty("keep")
        public Long keep;
        @JsonProperty("keep_days")
        public Long keepDays;
        /** One of: pause, stop, live. */
        @JsonProperty("mode")
        public String mode;
        @JsonProperty("paused")
        public Boolean paused;
        /** Backups are restored in a copy from time to time. */
        @JsonProperty("trial")
        public Boolean trial;
        /** Why it could not run the last time. */
        @JsonProperty("problem")
        public String problem;
        @JsonProperty("last_run_at")
        public String lastRunAt;
        @JsonProperty("next_run_at")
        public String nextRunAt;
    }

    public static class BackupScheduleList extends Data {
        @JsonProperty("items")
        public List<BackupSchedule> items;
    }

    public static class BackupKey extends Data {
        @JsonProperty("key")
        public String key;
    }

    public static class ScriptList extends Data {
        @JsonProperty("items")
        public List<Script> items;
    }

    public static class ScriptChange extends Data {
        @JsonProperty("description")
        public String description;
        /** Without a first line that begins with `#!`, sh runs it. */
        @JsonProperty("text")
        public String text;
    }

    /** A script that a VM runs once, when it is new. */
    public static class ScriptRun extends Data {
        /** From 1, in the order in which they run. */
        @JsonProperty("number")
        public Long number;
        @JsonProperty("script")
        public String script;
        /**
         * `skipped`: one before it failed.
         * One of: waiting, running, succeeded, failed, skipped.
         */
        @JsonProperty("status")
        public String status;
        @JsonProperty("error")
        public String error;
        @JsonProperty("started_at")
        public String startedAt;
        @JsonProperty("finished_at")
        public String finishedAt;
    }

    public static class ScriptRunList extends Data {
        @JsonProperty("items")
        public List<ScriptRun> items;
    }

    /** Fixed times, in the time of the node. */
    public static class RoutineSchedule extends Data {
        /** Such as 02:00. With `every`, the first time of the day. */
        @JsonProperty("time")
        public String time;
        /** In minutes, at least 5, to run several times a day. */
        @JsonProperty("every")
        public Long every;
        /**
         * Every day when empty.
         * One of: monday, tuesday, wednesday, thursday, friday, saturday, sunday.
         */
        @JsonProperty("days")
        public List<String> days;
    }

    public static class RoutineChange extends Data {
        @JsonProperty("description")
        public String description;
        /** Without a first line that begins with `#!`, sh runs it. */
        @JsonProperty("text")
        public String text;
        /** What the script asks for. */
        @JsonProperty("values")
        public Map<String, String> values;
        /** The one that runs the script, a VM as root. Without it, the script has a container of its own. */
        @JsonProperty("instance")
        public String instance;
        /** Of its own container, debian:stable-slim by default. */
        @JsonProperty("image")
        public String image;
        /** One of: viewer, operator. */
        @JsonProperty("role")
        public String role;
        @JsonProperty("schedule")
        public RoutineSchedule schedule;
        /**
         * What starts it. After 12 times in an hour, the next ones are skipped: it may start itself.
         * One of: alert_opened, alert_ended, deployment_succeeded, deployment_failed, backup_succeeded, backup_failed.
         */
        @JsonProperty("events")
        public List<String> events;
        /** Only the events of these instances, apps or entrypoints. */
        @JsonProperty("about")
        public List<String> about;
        /**
         * Only the alerts of these kinds.
         * One of: stopped, health, drift, storage, memory, operation, certificate, entrypoint, deployment, repository, version, script, routine, subdomain, firewall, backup, channel, suggestion, connections, image, approval, security.
         */
        @JsonProperty("alerts")
        public List<String> alerts;
        /** In minutes, 60 by default. The script is then stopped. */
        @JsonProperty("timeout")
        public Long timeout;
        /** Neither the time nor an event starts it. */
        @JsonProperty("paused")
        public Boolean paused;
    }

    public static class Routine extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        /** Only for an administrator. */
        @JsonProperty("text")
        public String text;
        /** Only for an administrator, and without the secrets. */
        @JsonProperty("values")
        public Map<String, String> values;
        @JsonProperty("inputs")
        public List<ScriptInput> inputs;
        @JsonProperty("instance")
        public String instance;
        /** The instance that ran it no longer exists. */
        @JsonProperty("gone")
        public Boolean gone;
        @JsonProperty("image")
        public String image;
        /** One of: viewer, operator. */
        @JsonProperty("role")
        public String role;
        @JsonProperty("schedule")
        public RoutineSchedule schedule;
        /** One of: alert_opened, alert_ended, deployment_succeeded, deployment_failed, backup_succeeded, backup_failed. */
        @JsonProperty("events")
        public List<String> events;
        @JsonProperty("about")
        public List<String> about;
        /** One of: stopped, health, drift, storage, memory, operation, certificate, entrypoint, deployment, repository, version, script, routine, subdomain, firewall, backup, channel, suggestion, connections, image, approval, security. */
        @JsonProperty("alerts")
        public List<String> alerts;
        @JsonProperty("timeout")
        public Long timeout;
        @JsonProperty("paused")
        public Boolean paused;
        @JsonProperty("next_run_at")
        public String nextRunAt;
        @JsonProperty("last")
        public Execution last;
    }

    public static class RoutineList extends Data {
        @JsonProperty("items")
        public List<Routine> items;
    }

    public static class Execution extends Data {
        /** From 1 for each routine. */
        @JsonProperty("number")
        public Long number;
        /** One of: demand, schedule, event. */
        @JsonProperty("cause")
        public String cause;
        /** Who asked for it. */
        @JsonProperty("by")
        public String by;
        /** One of: alert_opened, alert_ended, deployment_succeeded, deployment_failed, backup_succeeded, backup_failed. */
        @JsonProperty("event")
        public String event;
        /** The instance, the app or the entrypoint of the event. */
        @JsonProperty("about")
        public String about;
        /**
         * `missed`: the server was off at that time. `skipped`: another one was running, or events started too many.
         * One of: waiting, running, succeeded, failed, canceled, missed, skipped.
         */
        @JsonProperty("status")
        public String status;
        @JsonProperty("error")
        public String error;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("started_at")
        public String startedAt;
        @JsonProperty("finished_at")
        public String finishedAt;
    }

    public static class ExecutionList extends Data {
        @JsonProperty("items")
        public List<Execution> items;
    }

    /** What opens domains at a DNS provider. */
    public static class DnsAccess extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: ovh, cloudflare, godaddy, hostinger, ionos, hetzner, gandi, infomaniak, scaleway, route53, google, azure, digitalocean. */
        @JsonProperty("type")
        public String type;
        /** One of: eu, ca. */
        @JsonProperty("region")
        public String region;
        /** Of its keys, when it is known. */
        @JsonProperty("expires_at")
        public String expiresAt;
        @JsonProperty("changed_at")
        public String changedAt;
        /** Those that VirtualFleet manages with it. */
        @JsonProperty("domains")
        public List<String> domains;
    }

    public static class DnsAccessList extends Data {
        @JsonProperty("items")
        public List<DnsAccess> items;
    }

    /**
     * OVH needs the three keys of an application, IONOS `key_prefix` and
     * `key_secret`, Route 53 `access_key_id` and `secret_access_key`, Google Cloud
     * `service_account`, which is the JSON file of a key, and Azure `tenant_id`,
     * `client_id` and `client_secret`. The others need `token`, which is the secret
     * key at Scaleway.
     */
    public static class DnsAccessChange extends Data {
        /** One of: ovh, cloudflare, godaddy, hostinger, ionos, hetzner, gandi, infomaniak, scaleway, route53, google, azure, digitalocean. */
        @JsonProperty("type")
        public String type;
        /** One of: eu, ca. */
        @JsonProperty("region")
        public String region;
        @JsonProperty("application_key")
        public String applicationKey;
        @JsonProperty("application_secret")
        public String applicationSecret;
        @JsonProperty("consumer_key")
        public String consumerKey;
        @JsonProperty("token")
        public String token;
        @JsonProperty("key_prefix")
        public String keyPrefix;
        @JsonProperty("key_secret")
        public String keySecret;
        @JsonProperty("access_key_id")
        public String accessKeyId;
        @JsonProperty("secret_access_key")
        public String secretAccessKey;
        @JsonProperty("service_account")
        public String serviceAccount;
        @JsonProperty("tenant_id")
        public String tenantId;
        @JsonProperty("client_id")
        public String clientId;
        @JsonProperty("client_secret")
        public String clientSecret;
    }

    public static class OpenedDomainList extends Data {
        @JsonProperty("items")
        public List<String> items;
    }

    public static class Domain extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("access")
        public String access;
        @JsonProperty("leads_to")
        public List<String> leadsTo;
        /** What it stands for now, as far as it is known. */
        @JsonProperty("addresses")
        public List<String> addresses;
        /** Why an address of the node is not known. */
        @JsonProperty("problem")
        public String problem;
        @JsonProperty("subdomains")
        public Long subdomains;
    }

    public static class DomainList extends Data {
        @JsonProperty("items")
        public List<Domain> items;
    }

    /** What is absent does not change. */
    public static class DomainChange extends Data {
        /** Needed for a new one. */
        @JsonProperty("access")
        public String access;
        @JsonProperty("leads_to")
        public List<String> leadsTo;
    }

    public static class DnsRecord extends Data {
        @JsonProperty("type")
        public String type;
        @JsonProperty("value")
        public String value;
    }

    public static class Subdomain extends Data {
        @JsonProperty("host")
        public String host;
        @JsonProperty("domain")
        public String domain;
        @JsonProperty("leads_to")
        public List<String> leadsTo;
        /** It leads where its domain does. */
        @JsonProperty("inherits")
        public Boolean inherits;
        /** By someone, and not only by an entrypoint. */
        @JsonProperty("asked")
        public Boolean asked;
        /** Those that need it. */
        @JsonProperty("entrypoints")
        public List<String> entrypoints;
        /** The apps that show their pull requests under it. */
        @JsonProperty("previews")
        public List<String> previews;
        /** Nobody needs it any more. */
        @JsonProperty("removing")
        public Boolean removing;
        /**
         * `changed`: someone changed its records at the provider, and VirtualFleet leaves
         * them so. `foreign`: VirtualFleet did not make its records, and does not touch them.
         * One of: pending, online, failed, changed, foreign.
         */
        @JsonProperty("state")
        public String state;
        @JsonProperty("problem")
        public String problem;
        /** What the provider has, as far as it is known. */
        @JsonProperty("records")
        public List<DnsRecord> records;
    }

    public static class SubdomainList extends Data {
        @JsonProperty("items")
        public List<Subdomain> items;
    }

    public static class SubdomainChange extends Data {
        @JsonProperty("leads_to")
        public List<String> leadsTo;
    }

    /** An access to the repositories of a forge. */
    public static class Forge extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: github, gitea, gitlab. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("url")
        public String url;
        /** Its owner, when the access may read it. */
        @JsonProperty("account")
        public String account;
        /** A GitHub App, and not a token. */
        @JsonProperty("app")
        public Boolean app;
        /** Where to choose the repositories of a GitHub App. */
        @JsonProperty("install_url")
        public String installUrl;
        /** When it is known. */
        @JsonProperty("expires_at")
        public String expiresAt;
        @JsonProperty("changed_at")
        public String changedAt;
        /** The apps that use it. */
        @JsonProperty("apps")
        public List<String> apps;
    }

    public static class ForgeList extends Data {
        @JsonProperty("items")
        public List<Forge> items;
    }

    public static class MailServer extends Data {
        @JsonProperty("host")
        public String host;
        @JsonProperty("port")
        public Long port;
        /**
         * `tls` protects the connection from the start, usually on port 465, and `starttls` right after, usually on port 587.
         * One of: tls, starttls, none.
         */
        @JsonProperty("security")
        public String security;
        @JsonProperty("username")
        public String username;
        /** It never comes out. Give it again when the server or the user name changes. */
        @JsonProperty("password")
        public String password;
        @JsonProperty("from")
        public String from;
        @JsonProperty("to")
        public List<String> to;
    }

    public static class ChannelChange extends Data {
        /** One of: webhook, discord, email, ntfy, telegram, slack. */
        @JsonProperty("type")
        public String type;
        /** Of the webhook of Discord, of Slack or of your own, or of the topic of ntfy. It is a secret: who knows it can write there. */
        @JsonProperty("url")
        public String url;
        /** For a webhook, signs what it receives: the header `X-VirtualFleet-Signature` is `sha256=` with the HMAC-SHA256 of the body. For ntfy, the access token, if the topic asks for one. For Telegram, the token of the bot. */
        @JsonProperty("secret")
        public String secret;
        /** Of Telegram: the number of the discussion, or the &#64;name of a public channel. */
        @JsonProperty("chat")
        public String chat;
        @JsonProperty("mail")
        public MailServer mail;
        /**
         * All of them when empty.
         * One of: stopped, health, drift, storage, memory, operation, certificate, entrypoint, deployment, repository, version, script, routine, subdomain, firewall, backup, channel, suggestion, connections, image, approval, security.
         */
        @JsonProperty("kinds")
        public List<String> kinds;
        /** Do not tell when an alert ends. */
        @JsonProperty("only_new")
        public Boolean onlyNew;
        @JsonProperty("paused")
        public Boolean paused;
        /** One of: en, fr. */
        @JsonProperty("language")
        public String language;
    }

    public static class Channel extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: webhook, discord, email, ntfy, telegram, slack. */
        @JsonProperty("type")
        public String type;
        /** The host that receives the messages, the discussion of Telegram, or who receives the e-mails. */
        @JsonProperty("target")
        public String target;
        /** A secret or a token is kept. */
        @JsonProperty("signed")
        public Boolean signed;
        /** Of Telegram. */
        @JsonProperty("chat")
        public String chat;
        @JsonProperty("mail")
        public MailServer mail;
        /**
         * All of them when empty.
         * One of: stopped, health, drift, storage, memory, operation, certificate, entrypoint, deployment, repository, version, script, routine, subdomain, firewall, backup, channel, suggestion, connections, image, approval, security.
         */
        @JsonProperty("kinds")
        public List<String> kinds;
        @JsonProperty("only_new")
        public Boolean onlyNew;
        @JsonProperty("paused")
        public Boolean paused;
        /** One of: en, fr. */
        @JsonProperty("language")
        public String language;
        /** Of the last message that went through. */
        @JsonProperty("sent_at")
        public String sentAt;
        /** Why the last one did not go through. VirtualFleet tries again for a day. */
        @JsonProperty("error")
        public String error;
        @JsonProperty("failing_since")
        public String failingSince;
    }

    public static class ChannelList extends Data {
        @JsonProperty("items")
        public List<Channel> items;
    }

    public static class ForgeChange extends Data {
        /** One of: github, gitea, gitlab. */
        @JsonProperty("type")
        public String type;
        /** Of its home page. github.com or gitlab.com when absent. */
        @JsonProperty("url")
        public String url;
        @JsonProperty("token")
        public String token;
    }

    public static class Repository extends Data {
        @JsonProperty("address")
        public String address;
        /** With its owner. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        /** The main one. */
        @JsonProperty("branch")
        public String branch;
        @JsonProperty("private")
        public Boolean private_;
        @JsonProperty("changed_at")
        public String changedAt;
    }

    public static class RepositoryList extends Data {
        @JsonProperty("items")
        public List<Repository> items;
        /** There are others, that a search finds. */
        @JsonProperty("more")
        public Boolean more;
    }

    public static class GithubAppCreate extends Data {
        /** Of the access in VirtualFleet. */
        @JsonProperty("name")
        public String name;
        /** The one that will own the App. The account of the user when absent. */
        @JsonProperty("organization")
        public String organization;
        /** The page of this interface where GitHub sends the browser back. */
        @JsonProperty("page")
        public String page;
    }

    public static class GithubAppManifest extends Data {
        /** Where to send the manifest, in the field `manifest` of a form. */
        @JsonProperty("url")
        public String url;
        @JsonProperty("manifest")
        public String manifest;
        @JsonProperty("state")
        public String state;
    }

    public static class GithubAppFinish extends Data {
        @JsonProperty("state")
        public String state;
        @JsonProperty("code")
        public String code;
    }

    public static class Hook extends Data {
        /** To add to the address of this server. It is a secret. */
        @JsonProperty("path")
        public String path;
    }

    /** A new version that waits for someone to accept it. */
    public static class Offer extends Data {
        @JsonProperty("branch")
        public String branch;
        @JsonProperty("tag")
        public String tag;
        /** To give to `deploy`. */
        @JsonProperty("commit")
        public String commit;
    }

    public static class Suggestion extends Data {
        /** One of: port, argument, variable, volume. */
        @JsonProperty("kind")
        public String kind;
        /** Of the argument or of the variable, or the path of the volume. Absent for a port. */
        @JsonProperty("name")
        public String name;
        /** What the repository gives, or the name that the volume would have. Absent when it gives none, and for a secret. */
        @JsonProperty("value")
        public String value;
        /** The port that the app has. */
        @JsonProperty("before")
        public String before;
        /** Its value must not be shown, and has to be given. */
        @JsonProperty("secret")
        public Boolean secret;
        /** The one that asks for it. */
        @JsonProperty("file")
        public String file;
    }

    public static class SuggestionAnswer extends Data {
        /** One of: port, argument, variable, volume. */
        @JsonProperty("kind")
        public String kind;
        @JsonProperty("name")
        public String name;
        /** Instead of the one of the suggestion. */
        @JsonProperty("value")
        public String value;
        /** A secret of the group of the project, instead of a value. */
        @JsonProperty("secret")
        public String secret;
    }

    public static class SuggestionAnswers extends Data {
        @JsonProperty("accept")
        public List<SuggestionAnswer> accept;
        @JsonProperty("ignore")
        public List<SuggestionAnswer> ignore;
    }

    public static class Group extends Data {
        @JsonProperty("name")
        public String name;
        /** It is the one of a project. */
        @JsonProperty("project")
        public Boolean project;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("description")
        public String description;
        /** The network of the new containers that name none. Empty for the one of everybody. */
        @JsonProperty("container_network")
        public String containerNetwork;
        /** The same for the VMs. */
        @JsonProperty("vm_network")
        public String vmNetwork;
        /** The storage pool of the disks of the new VMs that name none. */
        @JsonProperty("pool")
        public String pool;
        /** What the instances may ask for together, whether they run or not. 0 for no limit. */
        @JsonProperty("max_vcpu")
        public Double maxVcpu;
        /** In bytes. 0 for no limit. */
        @JsonProperty("max_memory")
        public Long maxMemory;
        /** For the disks of the VMs, in bytes. 0 for no limit. */
        @JsonProperty("max_disk")
        public Long maxDisk;
        /** Replicas included. 0 for no limit. */
        @JsonProperty("max_instances")
        public Long maxInstances;
        /** It is for the previews of a project: it stays isolated, and goes away with them. */
        @JsonProperty("previews")
        public Boolean previews;
        /** The instances are on a network that no other group reaches. */
        @JsonProperty("isolated")
        public Boolean isolated;
        /** Whether the network of an isolated group leads to the Internet. */
        @JsonProperty("internet")
        public Boolean internet;
        @JsonProperty("usage")
        public GroupUsage usage;
        /** How many of its instances run. */
        @JsonProperty("running")
        public Long running;
        /** The containers without a limit of vCPU or of memory, which the usage does not show. */
        @JsonProperty("unlimited")
        public List<String> unlimited;
        /** Those that only this group has. They are made with its first instance. */
        @JsonProperty("networks")
        public List<GroupNetwork> networks;
        /** The instances that are not on the network of the group, though it is isolated. */
        @JsonProperty("outside")
        public List<String> outside;
    }

    public static class GroupNetwork extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
    }

    /**
     * What the instances of a group ask for, whether they run or not. One that is
     * inside another only counts as one: it lives on what the other has.
     */
    public static class GroupUsage extends Data {
        @JsonProperty("vcpu")
        public Double vcpu;
        @JsonProperty("memory")
        public Long memory;
        @JsonProperty("disk")
        public Long disk;
        @JsonProperty("instances")
        public Long instances;
    }

    /** A value that the containers and the apps of a group use by its name. */
    public static class SharedSecret extends Data {
        @JsonProperty("group")
        public String group;
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        @JsonProperty("created_at")
        public String createdAt;
        /** The last change of its value. */
        @JsonProperty("changed_at")
        public String changedAt;
        @JsonProperty("uses")
        public List<SharedSecretUse> uses;
    }

    /** A container, or an app, some of whose variables or files are the secret. */
    public static class SharedSecretUse extends Data {
        @JsonProperty("instance")
        public String instance;
        @JsonProperty("app")
        public String app;
        @JsonProperty("variables")
        public List<String> variables;
        /** Their paths in the container. */
        @JsonProperty("files")
        public List<String> files;
        /** It still has an earlier value: relaunch it. */
        @JsonProperty("stale")
        public Boolean stale;
    }

    public static class SharedSecretList extends Data {
        @JsonProperty("items")
        public List<SharedSecret> items;
    }

    public static class SharedSecretCreate extends Data {
        /** Letters, digits, dots, dashes and underscores. It never changes. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("value")
        public String value;
        @JsonProperty("description")
        public String description;
    }

    /** Only what changes. */
    public static class SharedSecretChange extends Data {
        @JsonProperty("value")
        public String value;
        @JsonProperty("description")
        public String description;
    }

    public static class SharedSecretValue extends Data {
        @JsonProperty("value")
        public String value;
    }

    /** Everything that is stale, when both are absent. */
    public static class SecretRelaunch extends Data {
        @JsonProperty("instances")
        public List<String> instances;
        @JsonProperty("apps")
        public List<String> apps;
    }

    public static class SecretRelaunched extends Data {
        @JsonProperty("operations")
        public List<Operation> operations;
        @JsonProperty("releases")
        public List<SecretRelease> releases;
    }

    public static class SecretRelease extends Data {
        @JsonProperty("app")
        public String app;
        @JsonProperty("release")
        public Release release;
    }

    public static class GroupList extends Data {
        @JsonProperty("items")
        public List<Group> items;
    }

    public static class GroupCreate extends Data {
        /** Lowercase letters, digits and dashes. It never changes. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        /** The network of the new containers that name none. Empty for the one of everybody. */
        @JsonProperty("container_network")
        public String containerNetwork;
        /** The same for the VMs. */
        @JsonProperty("vm_network")
        public String vmNetwork;
        /** The storage pool of the disks of the new VMs that name none. */
        @JsonProperty("pool")
        public String pool;
        /** What the instances may ask for together, whether they run or not. 0 for no limit. */
        @JsonProperty("max_vcpu")
        public Double maxVcpu;
        /** In bytes. 0 for no limit. */
        @JsonProperty("max_memory")
        public Long maxMemory;
        /** For the disks of the VMs, in bytes. 0 for no limit. */
        @JsonProperty("max_disk")
        public Long maxDisk;
        /** Replicas included. 0 for no limit. */
        @JsonProperty("max_instances")
        public Long maxInstances;
        /** The instances are on a network that no other group reaches. */
        @JsonProperty("isolated")
        public Boolean isolated;
        /** Whether the network of an isolated group leads to the Internet. */
        @JsonProperty("internet")
        public Boolean internet;
    }

    /** Only what changes. */
    public static class GroupChange extends Data {
        @JsonProperty("description")
        public String description;
        /** The network of the new containers that name none. Empty for the one of everybody. */
        @JsonProperty("container_network")
        public String containerNetwork;
        /** The same for the VMs. */
        @JsonProperty("vm_network")
        public String vmNetwork;
        /** The storage pool of the disks of the new VMs that name none. */
        @JsonProperty("pool")
        public String pool;
        /** What the instances may ask for together, whether they run or not. 0 for no limit. */
        @JsonProperty("max_vcpu")
        public Double maxVcpu;
        /** In bytes. 0 for no limit. */
        @JsonProperty("max_memory")
        public Long maxMemory;
        /** For the disks of the VMs, in bytes. 0 for no limit. */
        @JsonProperty("max_disk")
        public Long maxDisk;
        /** Replicas included. 0 for no limit. */
        @JsonProperty("max_instances")
        public Long maxInstances;
        /** The instances are on a network that no other group reaches. */
        @JsonProperty("isolated")
        public Boolean isolated;
        /** Whether the network of an isolated group leads to the Internet. */
        @JsonProperty("internet")
        public Boolean internet;
    }

    public static class GroupCopy extends Data {
        /** The name of the new group. */
        @JsonProperty("name")
        public String name;
    }

    public static class GroupChanged extends Data {
        @JsonProperty("group")
        public Group group;
        @JsonProperty("operations")
        public List<Operation> operations;
    }

    public static class Project extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        /**
         * Whether its instances have a network of their own, which no other project
         * reaches. It is a rule of the group of the project, and changes with it.
         */
        @JsonProperty("isolated")
        public Boolean isolated;
        /** One of: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports. */
        @JsonProperty("rights")
        public List<String> rights;
        @JsonProperty("vm")
        public ProjectVm vm;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("apps")
        public List<App> apps;
    }

    public static class ProjectList extends Data {
        @JsonProperty("items")
        public List<Project> items;
    }

    public static class ProjectCreate extends Data {
        /** Lowercase letters, digits and dashes. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("description")
        public String description;
        /**
         * Gives its instances a network of their own. A group that already has the
         * name of the project keeps its rules, whatever is asked here.
         */
        @JsonProperty("isolated")
        public Boolean isolated;
        @JsonProperty("vm")
        public ProjectVmCreate vm;
    }

    /**
     * The VM where the project builds and runs everything. Absent when its apps run
     * on the node itself, or when the VM is gone.
     */
    public static class ProjectVm extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: creating, running, paused, restarting, stopping, stopped, failed, absent, unknown. */
        @JsonProperty("state")
        public String state;
        /** Whether an app with a script can have its VMs in it, which takes nested virtualization. */
        @JsonProperty("runs_vms")
        public Boolean runsVms;
    }

    /**
     * Gives the project a VM of its own, whatever it is: `{}` has the usual size.
     * Everything that the project deploys is built and runs in it. This cannot
     * change afterwards, but the settings of the VM can.
     */
    public static class ProjectVmCreate extends Data {
        /** 2 when it is absent. */
        @JsonProperty("vcpu")
        public Long vcpu;
        /** In bytes, 4 GiB when it is absent. */
        @JsonProperty("memory")
        public Long memory;
        /** In bytes, 40 GiB when it is absent. */
        @JsonProperty("disk")
        public Long disk;
        @JsonProperty("ssh_keys")
        public List<String> sshKeys;
    }

    /** Only what changes. */
    public static class ProjectChange extends Data {
        @JsonProperty("description")
        public String description;
        /** One of: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports. */
        @JsonProperty("rights")
        public List<String> rights;
    }

    /** A service of a file of Compose. */
    public static class AppService extends Data {
        @JsonProperty("name")
        public String name;
        /** The name of its container. Absent when there is none. */
        @JsonProperty("instance")
        public String instance;
        /** One of: creating, running, paused, restarting, stopping, stopped, failed, absent, unknown. */
        @JsonProperty("state")
        public String state;
        /** One of: starting, healthy, unhealthy. */
        @JsonProperty("health")
        public String health;
    }

    /**
     * What the VM of each version has, whatever its script asks for. What is absent
     * is up to the script, up to what was accepted the first time.
     */
    public static class AppMachine extends Data {
        @JsonProperty("image")
        public String image;
        @JsonProperty("vcpu")
        public Long vcpu;
        @JsonProperty("memory")
        public Long memory;
        @JsonProperty("disk")
        public Long disk;
        /** The size of the disk that goes from one version to the next, in /data. */
        @JsonProperty("data")
        public Long data;
        @JsonProperty("network")
        public String network;
        @JsonProperty("ssh_keys")
        public List<String> sshKeys;
    }

    /** Only what changes, from the next version. 0 or an empty value leaves it to the script again. */
    public static class AppMachineChange extends Data {
        @JsonProperty("image")
        public String image;
        @JsonProperty("vcpu")
        public Long vcpu;
        @JsonProperty("memory")
        public Long memory;
        @JsonProperty("disk")
        public Long disk;
        @JsonProperty("data")
        public Long data;
        @JsonProperty("network")
        public String network;
        @JsonProperty("ssh_keys")
        public List<String> sshKeys;
    }

    /** What VirtualFleet deploys from one repository, or an app of the catalog. */
    public static class App extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("project")
        public String project;
        /** Empty for an app of the catalog. */
        @JsonProperty("repository")
        public String repository;
        @JsonProperty("branch")
        public String branch;
        /** The app of the catalog that it is. `args` are then its settings. */
        @JsonProperty("template")
        public String template;
        /** The major version that it stays on, with a template. */
        @JsonProperty("line")
        public String line;
        /** The versions that `updateApp` can go to. */
        @JsonProperty("updates")
        public List<CatalogLine> updates;
        /** The apps of the catalog that it uses. It receives their addresses and their passwords. */
        @JsonProperty("links")
        public List<AppLink> links;
        /** The apps that are linked to it. */
        @JsonProperty("used_by")
        public List<String> usedBy;
        /** The access that opens the repository. Absent when it is public. */
        @JsonProperty("forge")
        public String forge;
        /** One of: commit, tag, release, manual. */
        @JsonProperty("trigger")
        public String trigger;
        /** Of the tags to follow, such as `v*`. */
        @JsonProperty("pattern")
        public String pattern;
        /** A new version waits for someone, in `offer`. */
        @JsonProperty("approve")
        public Boolean approve;
        /** Nothing is deployed by itself, since an earlier version was put back. */
        @JsonProperty("paused")
        public Boolean paused;
        @JsonProperty("offer")
        public Offer offer;
        /**
         * What the Dockerfile of the last version asks for, and that the app does not
         * have. Nothing changes until someone answers.
         */
        @JsonProperty("suggestions")
        public List<Suggestion> suggestions;
        /** The last time that VirtualFleet read the repository, since it started. */
        @JsonProperty("looked_at")
        public String lookedAt;
        /** Why the repository cannot be read. */
        @JsonProperty("repository_error")
        public String repositoryError;
        /** The file of Compose, from the root of the repository. Absent with a Dockerfile. */
        @JsonProperty("compose")
        public String compose;
        /** The service of the file to publish. The one that needs the others when absent. */
        @JsonProperty("service")
        public String service;
        /** Those of the file, in the order in which they start. */
        @JsonProperty("services")
        public List<AppService> services;
        /** The script that sets up a VM for each version. Absent with a Dockerfile or a file of Compose. */
        @JsonProperty("script")
        public String script;
        @JsonProperty("vm")
        public AppMachine vm;
        /** From the root of the repository. Dockerfile, in the context, when absent. */
        @JsonProperty("dockerfile")
        public String dockerfile;
        /** The directory that the build sees. All of the repository when absent. */
        @JsonProperty("context")
        public String context;
        /** The stage of the Dockerfile to stop at. */
        @JsonProperty("target")
        public String target;
        @JsonProperty("args")
        public Map<String, String> args;
        /** The secrets of the build. Their values never come out. */
        @JsonProperty("secret_names")
        public List<String> secretNames;
        /** More of them, with the name of the secret of its group that each one is. */
        @JsonProperty("shared_secrets")
        public Map<String, String> sharedSecrets;
        /** The port that the program listens on. It must answer before a version goes online. */
        @JsonProperty("port")
        public Long port;
        /** How many earlier versions keep their image, or their VM. */
        @JsonProperty("keep")
        public Long keep;
        /** Where the first version will be published. Absent once it is: see the entrypoints. */
        @JsonProperty("domain")
        public String domain;
        @JsonProperty("https")
        public Boolean https;
        /** It shows its pull requests: see `getPreviews`. */
        @JsonProperty("previews")
        public Boolean previews;
        @JsonProperty("preview")
        public PreviewOf preview;
        @JsonProperty("created_at")
        public String createdAt;
        /** The name of its container or of its VM. Absent when there is none. */
        @JsonProperty("instance")
        public String instance;
        /** One of: creating, running, paused, restarting, stopping, stopped, failed, absent, unknown. */
        @JsonProperty("state")
        public String state;
        /** One of: starting, healthy, unhealthy. */
        @JsonProperty("health")
        public String health;
        /** The version online. */
        @JsonProperty("live")
        public Release live;
        /** The last version, unless it was skipped or canceled. */
        @JsonProperty("latest")
        public Release latest;
        /** The one that waits while another is on its way. */
        @JsonProperty("next")
        public Release next;
    }

    /** What this app is the preview of. VirtualFleet looks after it. */
    public static class PreviewOf extends Data {
        /** The name of the app that has previews. */
        @JsonProperty("app")
        public String app;
        /** What names it among the previews of the app. */
        @JsonProperty("key")
        public String key;
        /** One of: pull, branch, tag, commit. */
        @JsonProperty("kind")
        public String kind;
        /** Of the pull request, or 0. */
        @JsonProperty("number")
        public Long number;
        /** Of the pull request, or the name of the branch or of the tag, or the start of the commit. */
        @JsonProperty("title")
        public String title;
        @JsonProperty("author")
        public String author;
        /** Of its page at the forge. */
        @JsonProperty("url")
        public String url;
        /** Where the preview is, once a version is online. */
        @JsonProperty("address")
        public String address;
    }

    public static class Previews extends Data {
        @JsonProperty("enabled")
        public Boolean enabled;
        /** Their addresses are right under it: `app-12.preview.example.org`. */
        @JsonProperty("domain")
        public String domain;
        /** How many previews the app has at the same time, at most. */
        @JsonProperty("max")
        public Long max;
        /** How long a preview stays without a commit. */
        @JsonProperty("days")
        public Long days;
        @JsonProperty("triggers")
        public PreviewTriggers triggers;
        /** The names of those of the previews. Their values never come out. */
        @JsonProperty("variables")
        public List<String> variables;
        /** The variables that the app has and the previews do not. A preview fails until each has a value, even an empty one. */
        @JsonProperty("missing")
        public List<String> missing;
        /** The one of their instances, isolated. Absent in the VM of a project. */
        @JsonProperty("group")
        public String group;
        /** Why the pull requests cannot be read. Nothing is deleted meanwhile. */
        @JsonProperty("error")
        public String error;
        /** The last time that VirtualFleet read the pull requests, since it started. */
        @JsonProperty("looked_at")
        public String lookedAt;
        /** The databases of the app that VirtualFleet can fill for the previews. The rest of what it is linked to is new and empty in each. */
        @JsonProperty("databases")
        public List<PreviewDatabase> databases;
        @JsonProperty("subdomain")
        public Subdomain subdomain;
        /** The one of all the addresses. Absent until the first preview is online. */
        @JsonProperty("certificate")
        public EntrypointCertificate certificate;
        /** The open pull requests, and what else has a preview or is about to, the last changed first. */
        @JsonProperty("items")
        public List<PullRequest> items;
    }

    /** An open pull request, or the branch, the tag or the commit of a preview. */
    public static class PullRequest extends Data {
        /** What names it among the previews of the app: the number of a pull request, or such as `b-develop`. */
        @JsonProperty("key")
        public String key;
        /** One of: pull, branch, tag, commit. */
        @JsonProperty("kind")
        public String kind;
        /** Of the pull request, or 0. */
        @JsonProperty("number")
        public Long number;
        /** Of the pull request, or the name of the branch or of the tag, or the start of the commit. */
        @JsonProperty("title")
        public String title;
        @JsonProperty("author")
        public String author;
        /** Of its page at the forge. */
        @JsonProperty("url")
        public String url;
        /** Empty for a tag and for a commit. */
        @JsonProperty("branch")
        public String branch;
        @JsonProperty("commit")
        public String commit;
        /** It comes from another repository. */
        @JsonProperty("fork")
        public Boolean fork;
        /** Someone asked for this preview, which no trigger would make. */
        @JsonProperty("manual")
        public Boolean manual;
        /** The preview has an older commit: this one waits for someone to deploy it. */
        @JsonProperty("waiting")
        public Boolean waiting;
        @JsonProperty("updated_at")
        public String updatedAt;
        /** Its preview. */
        @JsonProperty("app")
        public App app;
        @JsonProperty("address")
        public String address;
        /** When the preview goes away, without another commit. */
        @JsonProperty("until")
        public String until;
        /**
         * Why there is no preview. `soon`: it is about to come. `fork`: anyone could run
         * something on this node. `limit`: there are enough of them. `idle`: no commit for
         * a while. `left`: it was deleted, or too old, until the next commit. `draft` and
         * `label`: the triggers do not want it. `manual`: only by hand.
         * One of: soon, fork, limit, idle, left, draft, label, manual.
         */
        @JsonProperty("reason")
        public String reason;
        /** Why the preview could not be made or changed. */
        @JsonProperty("problem")
        public String problem;
    }

    /** Only what changes. */
    public static class PreviewsChange extends Data {
        @JsonProperty("enabled")
        public Boolean enabled;
        /** Under a domain that VirtualFleet manages, and only for the previews. */
        @JsonProperty("domain")
        public String domain;
        @JsonProperty("max")
        public Long max;
        @JsonProperty("days")
        public Long days;
        @JsonProperty("triggers")
        public PreviewTriggersChange triggers;
        /**
         * For the program and for the build. A null value takes the variable away. The
         * others stay.
         */
        @JsonProperty("variables")
        public Map<String, String> variables;
        /** Those that change. The others stay as they are. */
        @JsonProperty("databases")
        public List<PreviewDatabaseChange> databases;
    }

    /** What gets a preview by itself. */
    public static class PreviewTriggers extends Data {
        /** Each open pull request. */
        @JsonProperty("pulls")
        public Boolean pulls;
        /** Even those that are drafts. */
        @JsonProperty("drafts")
        public Boolean drafts;
        /** The one that a pull request must have, if any. */
        @JsonProperty("label")
        public String label;
        /** Patterns such as `develop` or `feat/*`, where a star does not go over a `/`. A branch that has an open pull request only has the preview of it, and the branch that the app follows has none. */
        @JsonProperty("branches")
        public List<String> branches;
        /** A pattern such as `v*-rc*`. Only the newest version has a preview. */
        @JsonProperty("tags")
        public String tags;
        /** Each new commit is deployed. If not, it waits for someone. */
        @JsonProperty("follow")
        public Boolean follow;
    }

    /** Only what changes. */
    public static class PreviewTriggersChange extends Data {
        @JsonProperty("pulls")
        public Boolean pulls;
        @JsonProperty("drafts")
        public Boolean drafts;
        /** Empty for any pull request. */
        @JsonProperty("label")
        public String label;
        /** Replaces the whole list. */
        @JsonProperty("branches")
        public List<String> branches;
        /** Empty for none. */
        @JsonProperty("tags")
        public String tags;
        @JsonProperty("follow")
        public Boolean follow;
    }

    /** One of the three. */
    public static class PreviewStart extends Data {
        @JsonProperty("branch")
        public String branch;
        @JsonProperty("tag")
        public String tag;
        /** Its 40 characters. */
        @JsonProperty("commit")
        public String commit;
    }

    public static class PreviewDatabase extends Data {
        /** The app of the catalog that it is, or `compose/` and the name of a service. */
        @JsonProperty("name")
        public String name;
        /** `postgresql` or `mariadb`, which also stands for MySQL. */
        @JsonProperty("engine")
        public String engine;
        /** One of: empty, production, staging, staging-copy, script. */
        @JsonProperty("mode")
        public String mode;
        /** The app of the catalog that holds the staging data. */
        @JsonProperty("from")
        public String from;
        /** It begins again with each version, instead of staying from one commit to the next. */
        @JsonProperty("renew")
        public Boolean renew;
        /** Where the SQL script is in the repository. */
        @JsonProperty("script")
        public String script;
        /** The SQL that a copy goes through before the preview can read it. */
        @JsonProperty("clean")
        public String clean;
        /** The largest database that is copied, in bytes. */
        @JsonProperty("limit")
        public Long limit;
    }

    /** Only what changes. Another mode also gives `renew` the value that is usual for it. */
    public static class PreviewDatabaseChange extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: empty, production, staging, staging-copy, script. */
        @JsonProperty("mode")
        public String mode;
        /** An app of the same project and of the same kind, that no other app uses. */
        @JsonProperty("from")
        public String from;
        @JsonProperty("renew")
        public Boolean renew;
        @JsonProperty("script")
        public String script;
        @JsonProperty("clean")
        public String clean;
        /** 5 GiB when it is 0. */
        @JsonProperty("limit")
        public Long limit;
    }

    public static class PreviewsPassword extends Data {
        /** A new one is made when it is empty. */
        @JsonProperty("password")
        public String password;
    }

    /** Only what changes. An empty value goes back to the default one. */
    public static class AppChange extends Data {
        @JsonProperty("repository")
        public String repository;
        @JsonProperty("branch")
        public String branch;
        /**
         * A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
         * variables. An app keeps its kind.
         */
        @JsonProperty("compose")
        public String compose;
        /** The service of the file to publish. `port` is its own. */
        @JsonProperty("service")
        public String service;
        /**
         * A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
         * VM, where it runs once, as root. `args` and `secrets` are its variables. An app
         * keeps its kind.
         */
        @JsonProperty("script")
        public String script;
        @JsonProperty("vm")
        public AppMachineChange vm;
        @JsonProperty("dockerfile")
        public String dockerfile;
        @JsonProperty("context")
        public String context;
        @JsonProperty("target")
        public String target;
        /** A null value takes the argument away. The others stay. */
        @JsonProperty("args")
        public Map<String, String> args;
        /**
         * For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
         * value takes the secret away. The others stay.
         */
        @JsonProperty("secrets")
        public Map<String, String> secrets;
        /**
         * More of `secrets`, whose values are those of secrets of the group of the
         * project: it gives the name of the secret of each one. A variable has one
         * origin: the last choice counts. A null value takes it away. The others stay.
         */
        @JsonProperty("shared_secrets")
        public Map<String, String> sharedSecrets;
        @JsonProperty("port")
        public Long port;
        @JsonProperty("keep")
        public Long keep;
        /** The name of an access. Empty for a public repository. */
        @JsonProperty("forge")
        public String forge;
        /**
         * `commit` for a new app, when absent.
         * One of: commit, tag, release, manual.
         */
        @JsonProperty("trigger")
        public String trigger;
        /**
         * Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
         * count when it has a dash.
         */
        @JsonProperty("pattern")
        public String pattern;
        @JsonProperty("approve")
        public Boolean approve;
        /** Stop to deploy by itself for a while, or go on. */
        @JsonProperty("paused")
        public Boolean paused;
        /**
         * All the apps of the catalog that it uses, in its project. The app receives
         * their variables, and reaches them by name.
         */
        @JsonProperty("links")
        public List<AppLinkCreate> links;
    }

    public static class AppCreate extends Data {
        @JsonProperty("repository")
        public String repository;
        @JsonProperty("branch")
        public String branch;
        /**
         * A file of Compose, instead of a Dockerfile. `args` and `secrets` are then its
         * variables. An app keeps its kind.
         */
        @JsonProperty("compose")
        public String compose;
        /** The service of the file to publish. `port` is its own. */
        @JsonProperty("service")
        public String service;
        /**
         * A script such as deploy-vm.sh, instead of a Dockerfile. Each version gets a new
         * VM, where it runs once, as root. `args` and `secrets` are its variables. An app
         * keeps its kind.
         */
        @JsonProperty("script")
        public String script;
        @JsonProperty("vm")
        public AppMachineChange vm;
        @JsonProperty("dockerfile")
        public String dockerfile;
        @JsonProperty("context")
        public String context;
        @JsonProperty("target")
        public String target;
        /** A null value takes the argument away. The others stay. */
        @JsonProperty("args")
        public Map<String, String> args;
        /**
         * For `RUN --mount=type=secret,id=NAME`. They never are in the image. A null
         * value takes the secret away. The others stay.
         */
        @JsonProperty("secrets")
        public Map<String, String> secrets;
        /**
         * More of `secrets`, whose values are those of secrets of the group of the
         * project: it gives the name of the secret of each one. A variable has one
         * origin: the last choice counts. A null value takes it away. The others stay.
         */
        @JsonProperty("shared_secrets")
        public Map<String, String> sharedSecrets;
        @JsonProperty("port")
        public Long port;
        @JsonProperty("keep")
        public Long keep;
        /** The name of an access. Empty for a public repository. */
        @JsonProperty("forge")
        public String forge;
        /**
         * `commit` for a new app, when absent.
         * One of: commit, tag, release, manual.
         */
        @JsonProperty("trigger")
        public String trigger;
        /**
         * Of the tags to follow, such as `v*`. The previews, such as `v2.0-rc1`, only
         * count when it has a dash.
         */
        @JsonProperty("pattern")
        public String pattern;
        @JsonProperty("approve")
        public Boolean approve;
        /** Stop to deploy by itself for a while, or go on. */
        @JsonProperty("paused")
        public Boolean paused;
        /**
         * All the apps of the catalog that it uses, in its project. The app receives
         * their variables, and reaches them by name.
         */
        @JsonProperty("links")
        public List<AppLinkCreate> links;
        /** Also the name of its container. */
        @JsonProperty("name")
        public String name;
        /** Where to publish the app once its first version is online. It takes a port, which a script may tell. */
        @JsonProperty("domain")
        public String domain;
        /** With an automatic certificate. */
        @JsonProperty("https")
        public Boolean https;
        @JsonProperty("settings")
        public InstanceSettings settings;
    }

    public static class DatabaseUsers extends Data {
        @JsonProperty("app")
        public String app;
        @JsonProperty("project")
        public String project;
        /** One of: postgresql, mariadb. */
        @JsonProperty("engine")
        public String engine;
        /** Its name in the server. */
        @JsonProperty("database")
        public String database;
        @JsonProperty("users")
        public List<DatabaseUser> users;
        @JsonProperty("roles")
        public List<DatabaseUser> roles;
    }

    public static class DatabaseUser extends Data {
        /** With its host when MariaDB restricts it, as in `lea&#64;localhost`. */
        @JsonProperty("name")
        public String name;
        /**
         * `main` is the user that the database was made with, and `system` one that the database needs. Neither can change.
         * One of: main, system, user, role.
         */
        @JsonProperty("kind")
        public String kind;
        @JsonProperty("disabled")
        public Boolean disabled;
        /** One of: none, read, write, owner. */
        @JsonProperty("profile")
        public String profile;
        /** Those that it has, and that give it more. */
        @JsonProperty("roles")
        public List<String> roles;
        /** What someone gave it by hand. */
        @JsonProperty("rights")
        public List<DatabaseRight> rights;
        /** How many others it has. */
        @JsonProperty("more_rights")
        public Long moreRights;
        /** The tables and the other objects that are its own in PostgreSQL. In MariaDB, the views and the routines that run with its rights. */
        @JsonProperty("owns")
        public Long owns;
        /** It owns something in another database of the same server. */
        @JsonProperty("owns_elsewhere")
        public Boolean ownsElsewhere;
        /** The secret of the project that has its password, when VirtualFleet gave it. */
        @JsonProperty("secret")
        public String secret;
        /** The apps that are linked to the database with this user. */
        @JsonProperty("apps")
        public List<String> apps;
    }

    public static class DatabaseRight extends Data {
        /** One of: server, database, schema, table, routine, member. */
        @JsonProperty("kind")
        public String kind;
        /** As in SQL. For `member`, a role that VirtualFleet does not manage. */
        @JsonProperty("on")
        public String on;
        @JsonProperty("privileges")
        public List<String> privileges;
    }

    public static class DatabaseUserCreate extends Data {
        /** Lowercase letters, digits and underscores. */
        @JsonProperty("name")
        public String name;
        /** One of: none, read, write, owner. */
        @JsonProperty("profile")
        public String profile;
        /** One at most in MariaDB. */
        @JsonProperty("roles")
        public List<String> roles;
    }

    public static class DatabaseUserChange extends Data {
        /** One of: none, read, write, owner. */
        @JsonProperty("profile")
        public String profile;
        /** All of them: one that is missing is taken away. */
        @JsonProperty("roles")
        public List<String> roles;
        @JsonProperty("disabled")
        public Boolean disabled;
    }

    public static class DatabaseRoleCreate extends Data {
        /** Lowercase letters, digits and underscores. */
        @JsonProperty("name")
        public String name;
        /** One of: none, read, write, owner. */
        @JsonProperty("profile")
        public String profile;
    }

    public static class DatabaseRoleChange extends Data {
        /** One of: none, read, write, owner. */
        @JsonProperty("profile")
        public String profile;
    }

    public static class AppLinkCreate extends Data {
        @JsonProperty("app")
        public String app;
        /** Of the names of the variables, such as `STATS_`, when two apps give the same ones. */
        @JsonProperty("prefix")
        public String prefix;
        /** The user of this database that the app connects with, whose password VirtualFleet gave. The main one when absent. */
        @JsonProperty("user")
        public String user;
    }

    public static class AppLink extends Data {
        @JsonProperty("app")
        public String app;
        @JsonProperty("prefix")
        public String prefix;
        /** Of the database. The main one when absent. */
        @JsonProperty("user")
        public String user;
        /** Their names. */
        @JsonProperty("variables")
        public List<String> variables;
    }

    public static class AppUpdateStart extends Data {
        /** A major version of `updates`. Its own when absent. */
        @JsonProperty("line")
        public String line;
        /** Of the backup. The only one when absent. */
        @JsonProperty("destination")
        public String destination;
        /** Do not save the data first. */
        @JsonProperty("without_backup")
        public Boolean withoutBackup;
    }

    public static class AppAccess extends Data {
        @JsonProperty("url")
        public String url;
        /** To log in for the first time. */
        @JsonProperty("values")
        public List<AccessValue> values;
        /** The variables of the apps that are linked to it. */
        @JsonProperty("gives")
        public List<AccessValue> gives;
    }

    public static class AccessValue extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("label")
        public Text label;
        @JsonProperty("value")
        public String value;
        @JsonProperty("secret")
        public Boolean secret;
    }

    /** The same text in each language. */
    public static class Text extends Data {
        @JsonProperty("en")
        public String en;
        @JsonProperty("fr")
        public String fr;
    }

    public static class Catalog extends Data {
        @JsonProperty("items")
        public List<CatalogApp> items;
    }

    public static class CatalogLine extends Data {
        /** The major version. For the community, a number that changes when the data may not open anymore. */
        @JsonProperty("line")
        public String line;
        @JsonProperty("version")
        public String version;
    }

    public static class CatalogApp extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("title")
        public String title;
        @JsonProperty("summary")
        public Text summary;
        /** One of: database, storage, tools, security, ai, analytics, automation, business, communication, development, media, monitoring, web. */
        @JsonProperty("category")
        public String category;
        @JsonProperty("website")
        public String website;
        /** Empty when it is not known. */
        @JsonProperty("license")
        public String license;
        /**
         * It comes from a public collection, and nobody has tried it with VirtualFleet.
         * It asks for no right.
         */
        @JsonProperty("community")
        public Boolean community;
        /** For the community, the template that it was made from. */
        @JsonProperty("source")
        public String source;
        /** The name of its file, under `/logos/` of the web interface. */
        @JsonProperty("logo")
        public String logo;
        /** For the community, all that it downloads. */
        @JsonProperty("images")
        public List<String> images;
        /** For the community, what keeps its data. */
        @JsonProperty("volumes")
        public List<String> volumes;
        /** The major versions. The first one is the one to choose. */
        @JsonProperty("lines")
        public List<CatalogLine> lines;
        /** One of: none, optional, required. */
        @JsonProperty("domain")
        public String domain;
        /** It does not work without. */
        @JsonProperty("https")
        public Boolean https;
        @JsonProperty("questions")
        public List<CatalogQuestion> questions;
        /** The variables for the apps that are linked to it. */
        @JsonProperty("gives")
        public List<String> gives;
        /** What to know before and after. */
        @JsonProperty("note")
        public Text note;
    }

    public static class CatalogQuestion extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("label")
        public Text label;
        @JsonProperty("hint")
        public Text hint;
        /** Without one, the answer is required, unless it is optional. */
        @JsonProperty("default")
        public String default_;
        /** The answer may be empty. */
        @JsonProperty("optional")
        public Boolean optional;
        /** The answer is `true` or `false`. */
        @JsonProperty("option")
        public Boolean option;
        /** It cannot change after the installation. */
        @JsonProperty("fixed")
        public Boolean fixed;
    }

    public static class Installation extends Data {
        /** Also its address for the apps that are linked to it. */
        @JsonProperty("name")
        public String name;
        @JsonProperty("template")
        public String template;
        /** The first one when absent. */
        @JsonProperty("line")
        public String line;
        @JsonProperty("answers")
        public Map<String, String> answers;
        @JsonProperty("domain")
        public String domain;
        /** With an automatic certificate. */
        @JsonProperty("https")
        public Boolean https;
    }

    public static class Deployment extends Data {
        /** Its 40 characters. The last one of what the app follows when absent. Who is not an administrator may only give one of the last 1000 of its branch, or one of the tags that it follows. */
        @JsonProperty("commit")
        public String commit;
        /** Accept all that the script asks for its VM, now and later. */
        @JsonProperty("accept")
        public Boolean accept;
    }

    /** One version of an app. */
    public static class Release extends Data {
        @JsonProperty("number")
        public Long number;
        /** One of: waiting, building, deploying, live, previous, failed, skipped, canceled. */
        @JsonProperty("status")
        public String status;
        @JsonProperty("branch")
        public String branch;
        @JsonProperty("tag")
        public String tag;
        @JsonProperty("commit")
        public String commit;
        /** The first line of the commit. */
        @JsonProperty("message")
        public String message;
        @JsonProperty("author")
        public String author;
        @JsonProperty("committed_at")
        public String committedAt;
        /** The earlier version that it puts back. */
        @JsonProperty("restores")
        public Long restores;
        /** Absent once it is deleted. */
        @JsonProperty("image")
        public String image;
        @JsonProperty("error")
        public String error;
        /** One of: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports. */
        @JsonProperty("missing")
        public List<String> missing;
        /** It failed because its script asks for a larger VM than what was accepted. */
        @JsonProperty("asks_more")
        public Boolean asksMore;
        @JsonProperty("actor")
        public Actor actor;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("started_at")
        public String startedAt;
        @JsonProperty("finished_at")
        public String finishedAt;
    }

    public static class ReleaseList extends Data {
        @JsonProperty("items")
        public List<Release> items;
    }

    public static class RepositoryCheck extends Data {
        @JsonProperty("repository")
        public String repository;
        /** The name of an access. Absent for a public repository. */
        @JsonProperty("forge")
        public String forge;
    }

    public static class RepositoryRefs extends Data {
        /** The main branch. */
        @JsonProperty("default")
        public String default_;
        @JsonProperty("branches")
        public List<String> branches;
        @JsonProperty("tags")
        public List<String> tags;
    }

    public static class OutlineRequest extends Data {
        @JsonProperty("repository")
        public String repository;
        /** The name of an access. Absent for a public repository. */
        @JsonProperty("forge")
        public String forge;
        /** The main one when absent. */
        @JsonProperty("branch")
        public String branch;
        /** Instead of the branch. */
        @JsonProperty("tag")
        public String tag;
        /** The file of Compose to read. The most likely one when absent. */
        @JsonProperty("compose")
        public String compose;
    }

    public static class Outline extends Data {
        /** The most likely one first. */
        @JsonProperty("compose_files")
        public List<String> composeFiles;
        @JsonProperty("dockerfiles")
        public List<String> dockerfiles;
        /** What each Dockerfile asks for, in the same order. */
        @JsonProperty("images")
        public List<OutlineImage> images;
        /** Those that set up a VM. The most likely one first. */
        @JsonProperty("scripts")
        public List<OutlineScript> scripts;
        /** The file that was read, if any. */
        @JsonProperty("compose")
        public String compose;
        /** Why VirtualFleet cannot deploy this file as it is. */
        @JsonProperty("problem")
        public String problem;
        /** In the order in which they start. */
        @JsonProperty("services")
        public List<OutlineService> services;
        @JsonProperty("variables")
        public List<OutlineVariable> variables;
        /** What an administrator has to grant to the project. */
        @JsonProperty("needs")
        public List<OutlineNeed> needs;
        /** What VirtualFleet does in its own way. */
        @JsonProperty("notes")
        public List<OutlineNote> notes;
    }

    public static class OutlineImage extends Data {
        @JsonProperty("file")
        public String file;
        /** Why it cannot be read. */
        @JsonProperty("problem")
        public String problem;
        /** The arguments of the build. */
        @JsonProperty("args")
        public List<OutlineArg> args;
        /** The build stops at the last one, unless `target` names another. */
        @JsonProperty("stages")
        public List<OutlineStage> stages;
        /** The file that gives `variables`, such as .env.example. */
        @JsonProperty("example")
        public String example;
        /** The ones that the program expects. */
        @JsonProperty("variables")
        public List<OutlineExample> variables;
    }

    public static class OutlineArg extends Data {
        @JsonProperty("name")
        public String name;
        @JsonProperty("default")
        public String default_;
        /** It has a default, which may be empty. */
        @JsonProperty("optional")
        public Boolean optional;
    }

    public static class OutlineStage extends Data {
        @JsonProperty("name")
        public String name;
        /** In TCP. The first one is the most likely. */
        @JsonProperty("ports")
        public List<Long> ports;
        /** The paths that it keeps data in. */
        @JsonProperty("volumes")
        public List<String> volumes;
        /** The names of the variables that it sets. */
        @JsonProperty("env")
        public List<String> env;
    }

    public static class OutlineExample extends Data {
        @JsonProperty("name")
        public String name;
        /** Absent for a secret. */
        @JsonProperty("default")
        public String default_;
        @JsonProperty("secret")
        public Boolean secret;
    }

    public static class OutlineScript extends Data {
        @JsonProperty("file")
        public String file;
        @JsonProperty("image")
        public String image;
        @JsonProperty("vcpu")
        public Long vcpu;
        @JsonProperty("memory")
        public Long memory;
        @JsonProperty("disk")
        public Long disk;
        @JsonProperty("data")
        public Long data;
        @JsonProperty("port")
        public Long port;
        /** Why it cannot be used as it is. */
        @JsonProperty("problem")
        public String problem;
    }

    public static class OutlineService extends Data {
        @JsonProperty("name")
        public String name;
        /** Absent when it is built from the repository. */
        @JsonProperty("image")
        public String image;
        @JsonProperty("builds")
        public Boolean builds;
        /** The ones that it listens on, as far as the file tells. */
        @JsonProperty("ports")
        public List<Long> ports;
    }

    public static class OutlineVariable extends Data {
        @JsonProperty("name")
        public String name;
        /** The value that the repository gives. */
        @JsonProperty("default")
        public String default_;
        /** Nothing gives it a value: the app must. */
        @JsonProperty("required")
        public Boolean required;
    }

    public static class OutlineNeed extends Data {
        /** One of: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports. */
        @JsonProperty("right")
        public String right;
        @JsonProperty("service")
        public String service;
        /** Such as /dev/ttyUSB0. */
        @JsonProperty("what")
        public String what;
    }

    public static class OutlineNote extends Data {
        /** One of: ignored, read_only, volume, one_network, unpublished, skipped, volume_named. */
        @JsonProperty("code")
        public String code;
        @JsonProperty("service")
        public String service;
        @JsonProperty("what")
        public String what;
    }

    public static class ImageFetch extends Data {
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("name")
        public String name;
    }

    public static class AdoptionCreate extends Data {
        @JsonProperty("instances")
        public List<AdoptionChoice> instances;
        /** `default` when absent. */
        @JsonProperty("group")
        public String group;
        /** Accept that they stop for a while. */
        @JsonProperty("restart")
        public Boolean restart;
    }

    public static class AdoptionChoice extends Data {
        @JsonProperty("name")
        public String name;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** Its new name. When absent, the one it has if it follows the rules, or one close to it. */
        @JsonProperty("as")
        public String as;
    }

    public static class AdoptionPlan extends Data {
        @JsonProperty("group")
        public String group;
        /** In the order of the work. */
        @JsonProperty("items")
        public List<AdoptionItem> items;
        /** What keeps the adoption from starting. */
        @JsonProperty("problems")
        public List<AdoptionProblem> problems;
        /** The longest pause of an instance, estimated, in seconds. */
        @JsonProperty("pause")
        public Long pause;
        /** The Docker Compose projects that the instances leave. */
        @JsonProperty("projects")
        public List<ComposeProject> projects;
    }

    public static class AdoptionItem extends Data {
        @JsonProperty("name")
        public String name;
        /** The name that it takes. */
        @JsonProperty("as")
        public String as;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        /** Docker Compose project. */
        @JsonProperty("project")
        public String project;
        /** A copy takes its place, with the same volumes. */
        @JsonProperty("recreated")
        public Boolean recreated;
        @JsonProperty("running")
        public Boolean running;
        /** How long it should be unreachable, in seconds. 0 when it does not stop. */
        @JsonProperty("pause")
        public Long pause;
        /** The container whose network it uses, by its new name. */
        @JsonProperty("holder")
        public String holder;
        /** The containers that use its network, by their new names. */
        @JsonProperty("sharers")
        public List<String> sharers;
        @JsonProperty("volumes")
        public List<Mount> volumes;
        /** The volumes that VirtualFleet made for it, before it lost its state: deleting it deletes them. The others always stay. */
        @JsonProperty("owned")
        public List<String> owned;
        @JsonProperty("ports")
        public List<Port> ports;
        /** How many environment variables it has. */
        @JsonProperty("variables")
        public Long variables;
        @JsonProperty("networks")
        public List<String> networks;
        @JsonProperty("image")
        public String image;
        /** The name of its image now leads to another version. It keeps the one it has. */
        @JsonProperty("image_moved")
        public Boolean imageMoved;
        /** Some of the files written outside of the volumes, which the copy will not have. */
        @JsonProperty("lost")
        public List<String> lost;
        /** How many such files there are. */
        @JsonProperty("lost_count")
        public Long lostCount;
        /** A setting that VirtualFleet would refuse in a new instance. It stays. */
        @JsonProperty("warning")
        public String warning;
    }

    public static class AdoptionProblem extends Data {
        /**
         * `needs_holder`: it uses the network of `other`, which must be adopted
         * too. `needs_sharer`: `other` uses its network. `used_by_virtualfleet`: so
         * does `other`, which VirtualFleet manages. `group`: the group does not let it in.
         * One of: needs_holder, needs_sharer, used_by_virtualfleet, name, name_taken, group, swarm, auto_remove, shares_more, paused, transient.
         */
        @JsonProperty("code")
        public String code;
        @JsonProperty("instance")
        public String instance;
        @JsonProperty("other")
        public String other;
        @JsonProperty("message")
        public String message;
    }

    public static class ComposeProject extends Data {
        @JsonProperty("name")
        public String name;
        /** Its files, which would create the containers a second time. */
        @JsonProperty("files")
        public List<String> files;
        /** Its containers that are not adopted. */
        @JsonProperty("rest")
        public List<String> rest;
    }

    public static class AdoptionList extends Data {
        @JsonProperty("items")
        public List<Adoption> items;
    }

    public static class Adoption extends Data {
        @JsonProperty("id")
        public String id;
        @JsonProperty("group")
        public String group;
        /**
         * `paused`: a step failed, and someone must decide.
         * One of: running, paused, done, undone.
         */
        @JsonProperty("status")
        public String status;
        /** The instances go back to what they were. */
        @JsonProperty("undoing")
        public Boolean undoing;
        @JsonProperty("can_undo")
        public Boolean canUndo;
        @JsonProperty("actor")
        public Actor actor;
        @JsonProperty("created_at")
        public String createdAt;
        @JsonProperty("finished_at")
        public String finishedAt;
        /** In the order of the work. */
        @JsonProperty("items")
        public List<AdoptionStep> items;
    }

    public static class AdoptionStep extends Data {
        @JsonProperty("name")
        public String name;
        /** The name it had. */
        @JsonProperty("former")
        public String former;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("recreated")
        public Boolean recreated;
        /**
         * `adopted`: it works, and what it was is still there. `settled`: what
         * it was is gone. `released`: it is back as it was.
         * One of: waiting, adopting, adopted, settling, settled, releasing, released.
         */
        @JsonProperty("status")
        public String status;
        /** Why the last attempt failed. */
        @JsonProperty("failure")
        public String failure;
    }

    public static class Event extends Data {
        @JsonProperty("time")
        public String time;
        /** One of: instance, operation, alert, settings, entrypoint, network, storage, adoption, project, group, domain, backup, routine, approval. */
        @JsonProperty("kind")
        public String kind;
        /** What happened: start, die, succeeded... */
        @JsonProperty("action")
        public String action;
        @JsonProperty("instance")
        public String instance;
        /** One of: vm, ctr. */
        @JsonProperty("type")
        public String type;
        @JsonProperty("entrypoint")
        public String entrypoint;
        @JsonProperty("app")
        public String app;
        @JsonProperty("group")
        public String group;
        @JsonProperty("routine")
        public String routine;
    }

    public static class Error extends Data {
        /** One of: invalid_request, unauthorized, forbidden, code_required, too_many_attempts, weak_password, last_admin, totp_required, local_only, approval_required, approval_closed, cross_origin, read_only, not_found, name_taken, ambiguous_name, operation_in_progress, engine_unavailable, port_in_use, domain_in_use, local_state, restart_needed, protected, in_use, range_in_use, outdated, old_connection, no_space, quota_exceeded, guest_agent, internal. */
        @JsonProperty("code")
        public String code;
        @JsonProperty("message")
        public String message;
        @JsonProperty("details")
        public Map<String, String> details;
    }

    public static class TranslateFirewallResult extends Data {
        @JsonProperty("config")
        public FirewallConfig config;
        /** The rules that it cannot have. */
        @JsonProperty("lost")
        public List<String> lost;
    }

    public static class GetFirewallLogResult extends Data {
        @JsonProperty("items")
        public List<FirewallEntry> items;
    }

    public static class AcceptRiskBody extends Data {
        /** Why it is accepted. */
        @JsonProperty("reason")
        public String reason;
    }

    /** What {@link VirtualFleet#listApprovals} also accepts. */
    public static class ListApprovalsOptions {
        /** One of: waiting, running, done, failed, refused, expired, outdated. */
        public String status;
    }

    /** What {@link VirtualFleet#getApproval} also accepts. */
    public static class GetApprovalOptions {
        /** Seconds to wait for an answer, if there is none yet. */
        public Long wait;
    }

    /** What {@link VirtualFleet#listAudit} also accepts. */
    public static class ListAuditOptions {
        /** Only the entries that hold this text. */
        public String q;
        /** With `q`, also the entries with one of these actions. Alone, only them. */
        public List<String> action;
        /** Only what this actor did, by its name. */
        public String actor;
        /** One of: account, token, agent, admin_token, local, routine, virtualfleet, anonymous. */
        public String actorKind;
        /** One of: done, running, refused, failed. */
        public String result;
        /** Only the entries older than this one: the `next` of the previous page. */
        public Long before;
        public Long limit;
    }

    /** What {@link VirtualFleet#getNodeHistory} also accepts. */
    public static class GetNodeHistoryOptions {
        /**
         * How far back to go. The further, the fewer the details: a point every
         * 15 seconds, 5 minutes, 2 hours or day.
         * One of: 1h, 24h, 30d, 1y, all.
         */
        public String period;
        /** End of the period, now by default. */
        public String until;
    }

    /** What {@link VirtualFleet#getStorageHistory} also accepts. */
    public static class GetStorageHistoryOptions {
        /**
         * As the load names it, such as `/`.
         * Required.
         */
        public String name;
        /**
         * How far back to go. The further, the fewer the details: a point every
         * 15 seconds, 5 minutes, 2 hours or day.
         * One of: 1h, 24h, 30d, 1y, all.
         */
        public String period;
        /** End of the period, now by default. */
        public String until;
    }

    /** What {@link VirtualFleet#listInstances} also accepts. */
    public static class ListInstancesOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
        public String group;
        /** One of: managed, external, orphan. */
        public String ownership;
    }

    /** What {@link VirtualFleet#getInstance} also accepts. */
    public static class GetInstanceOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
    }

    /** What {@link VirtualFleet#deleteInstance} also accepts. */
    public static class DeleteInstanceOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
        /** Keep the disks of a VM, or the volumes created for a container. */
        public Boolean keepVolumes;
        /**
         * Only delete it from the state of VirtualFleet. For an instance inside another
         * one, whose engine does not answer and may never do again.
         */
        public Boolean forget;
    }

    /** What {@link VirtualFleet#changeInstance} also accepts. */
    public static class ChangeInstanceOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
        /**
         * Restart it if that is what it takes. Otherwise, a VM keeps its current
         * settings until it starts again, and the change of a running container
         * that must be recreated is refused.
         */
        public Boolean restart;
        /**
         * Seconds to wait for a clean stop before forcing it. To stop with 0 an
         * instance that is already stopping forces it at once.
         */
        public Long timeout;
    }

    /** What {@link VirtualFleet#cloneInstance} also accepts. */
    public static class CloneInstanceOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
    }

    /** What {@link VirtualFleet#resolveDrift} also accepts. */
    public static class ResolveDriftOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
    }

    /** What {@link VirtualFleet#startInstance} also accepts. */
    public static class StartInstanceOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
    }

    /** What {@link VirtualFleet#stopInstance} also accepts. */
    public static class StopInstanceOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
        /**
         * Seconds to wait for a clean stop before forcing it. To stop with 0 an
         * instance that is already stopping forces it at once.
         */
        public Long timeout;
    }

    /** What {@link VirtualFleet#restartInstance} also accepts. */
    public static class RestartInstanceOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
        /**
         * Seconds to wait for a clean stop before forcing it. To stop with 0 an
         * instance that is already stopping forces it at once.
         */
        public Long timeout;
    }

    /** What {@link VirtualFleet#getInstanceHistory} also accepts. */
    public static class GetInstanceHistoryOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
        /**
         * How far back to go. The further, the fewer the details: a point every
         * 15 seconds, 5 minutes, 2 hours or day.
         * One of: 1h, 24h, 30d, 1y, all.
         */
        public String period;
        /** End of the period, now by default. */
        public String until;
    }

    /** What {@link VirtualFleet#getLogs} also accepts. */
    public static class GetLogsOptions {
        /**
         * Needed only when an external VM and an external container share a name.
         * One of: vm, ctr.
         */
        public String type;
        /** How many of the latest lines to start with. */
        public Long tail;
    }

    /** What {@link VirtualFleet#checkEntrypoint} also accepts. */
    public static class CheckEntrypointOptions {
        /** The entrypoint that would change. Absent for a new one. */
        public String entrypoint;
    }

    /** What {@link VirtualFleet#getEntrypointHistory} also accepts. */
    public static class GetEntrypointHistoryOptions {
        /**
         * How far back to go. The further, the fewer the details: a point every
         * 15 seconds, 5 minutes, 2 hours or day.
         * One of: 1h, 24h, 30d, 1y, all.
         */
        public String period;
        /** End of the period, now by default. */
        public String until;
    }

    /** What {@link VirtualFleet#getEntrypointVisits} also accepts. */
    public static class GetEntrypointVisitsOptions {
        /**
         * The last days, today included, in the time zone of the node.
         * One of: 7d, 30d, 90d, 12mo, all.
         */
        public String period;
    }

    /** What {@link VirtualFleet#getEntrypointVisitor} also accepts. */
    public static class GetEntrypointVisitorOptions {
        /**
         * The last days, today included, in the time zone of the node.
         * One of: 7d, 30d, 90d, 12mo, all.
         */
        public String period;
    }

    /** What {@link VirtualFleet#listOperations} also accepts. */
    public static class ListOperationsOptions {
        public Long limit;
    }

    /** What {@link VirtualFleet#getOperation} also accepts. */
    public static class GetOperationOptions {
        /** Wait up to this many seconds for the operation to end. */
        public Long wait;
    }

    /** What {@link VirtualFleet#deleteNetwork} also accepts. */
    public static class DeleteNetworkOptions {
        /**
         * Needed only when Docker and libvirt both have a network with this name.
         * One of: vm, ctr.
         */
        public String type;
    }

    /** What {@link VirtualFleet#translateFirewall} also accepts. */
    public static class TranslateFirewallOptions {
        /** Required. */
        public String driver;
    }

    /** What {@link VirtualFleet#deleteVolume} also accepts. */
    public static class DeleteVolumeOptions {
        /** The storage pool of a VM disk. Optional for a container volume. */
        public String pool;
    }

    /** What {@link VirtualFleet#deleteImage} also accepts. */
    public static class DeleteImageOptions {
        /**
         * One of: vm, ctr.
         * Required.
         */
        public String type;
        /**
         * The one that the list gives.
         * Required.
         */
        public String id;
    }

    /** What {@link VirtualFleet#clearBuildCache} also accepts. */
    public static class ClearBuildCacheOptions {
        /** The one whose VM to clear, or nothing for the node. */
        public String project;
        /** Also what was built without VirtualFleet, or before it kept track of the cache. */
        public Boolean all;
    }

    /** What {@link VirtualFleet#changeGroup} also accepts. */
    public static class ChangeGroupOptions {
        /** Accept that instances stop for a while. Without it, a change that takes this is refused. */
        public Boolean restart;
        /**
         * Seconds to wait for a clean stop before forcing it. To stop with 0 an
         * instance that is already stopping forces it at once.
         */
        public Long timeout;
    }

    /** What {@link VirtualFleet#stopGroup} also accepts. */
    public static class StopGroupOptions {
        /**
         * Seconds to wait for a clean stop before forcing it. To stop with 0 an
         * instance that is already stopping forces it at once.
         */
        public Long timeout;
    }

    /** What {@link VirtualFleet#restartGroup} also accepts. */
    public static class RestartGroupOptions {
        /**
         * Seconds to wait for a clean stop before forcing it. To stop with 0 an
         * instance that is already stopping forces it at once.
         */
        public Long timeout;
    }

    /** What {@link VirtualFleet#listSecrets} also accepts. */
    public static class ListSecretsOptions {
        /** Those of all the groups when absent. */
        public String group;
    }

    /** What {@link VirtualFleet#relaunchSecret} also accepts. */
    public static class RelaunchSecretOptions {
        /** Accept that containers stop for a while. Without it, a relaunch that takes this is refused. */
        public Boolean restart;
        /**
         * Seconds to wait for a clean stop before forcing it. To stop with 0 an
         * instance that is already stopping forces it at once.
         */
        public Long timeout;
    }

    /** What {@link VirtualFleet#listSnapshots} also accepts. */
    public static class ListSnapshotsOptions {
        public String instance;
    }

    /** What {@link VirtualFleet#listBackups} also accepts. */
    public static class ListBackupsOptions {
        /** Only those of this instance. */
        public String instance;
        public String destination;
        public String schedule;
    }

    /** What {@link VirtualFleet#listBackupFiles} also accepts. */
    public static class ListBackupFilesOptions {
        /** As the container has it, such as /data/notes. By default, where its volumes are. */
        public String path;
    }

    /** What {@link VirtualFleet#downloadBackupFile} also accepts. */
    public static class DownloadBackupFileOptions {
        /** As the container has it, such as /data/notes. By default, where its volumes are. */
        public String path;
    }

    /** What {@link VirtualFleet#listRepositories} also accepts. */
    public static class ListRepositoriesOptions {
        /** A part of the name. */
        public String search;
    }

    /** What {@link VirtualFleet#deleteDomain} also accepts. */
    public static class DeleteDomainOptions {
        /** Leave the subdomains that VirtualFleet made at the provider. Without it, a domain that has some is refused. */
        public Boolean forget;
    }

    /** What {@link VirtualFleet#deleteApp} also accepts. */
    public static class DeleteAppOptions {
        /** Keep the volumes created for its container. */
        public Boolean keepVolumes;
    }

    /** What {@link VirtualFleet#startPreview} also accepts. */
    public static class StartPreviewOptions {
        /** Fill its databases again, as for a new preview. */
        public Boolean fresh;
    }

    /** What {@link VirtualFleet#deleteDatabaseUser} also accepts. */
    public static class DeleteDatabaseUserOptions {
        /** Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some. */
        public String giveTo;
    }

    /** What {@link VirtualFleet#deleteDatabaseRole} also accepts. */
    public static class DeleteDatabaseRoleOptions {
        /** Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some. */
        public String giveTo;
    }

    /** What {@link VirtualFleet#listImages} also accepts. */
    public static class ListImagesOptions {
        /**
         * One of: vm, ctr.
         * Required.
         */
        public String type;
        /** What was typed so far. */
        public String q;
    }
}
