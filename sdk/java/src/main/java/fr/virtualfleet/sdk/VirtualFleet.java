// Written by "make generate" from api/openapi.yaml. Do not edit.
package fr.virtualfleet.sdk;

import com.fasterxml.jackson.core.type.TypeReference;
import fr.virtualfleet.sdk.Types.*;
import java.util.List;

/**
 * One method for each operation of the API of VirtualFleet.
 * <p>A client can be shared by several threads.
 */
public final class VirtualFleet extends Core {
    /** Talks to a server whose certificate the system knows. */
    public VirtualFleet(String url, String token) {
        this(url, token, new Options());
    }

    public VirtualFleet(String url, String token, Options options) {
        super(url, token, options);
    }

    /** Tell what the login page needs. */
    public Access getAccess() {
        return json("GET", "/access", new Query(), null, new TypeReference<Access>() {});
    }

    /** Tell who the caller is, and what they may do. */
    public Session getSession() {
        return json("GET", "/session", new Query(), null, new TypeReference<Session>() {});
    }

    /** List the accounts. */
    public AccountList listAccounts() {
        return json("GET", "/accounts", new Query(), null, new TypeReference<AccountList>() {});
    }

    /**
     * Invite someone.
     * <p>The person chooses their password themselves, with the invitation.
     */
    public Invitation createAccount(AccountCreate body) {
        return json("POST", "/accounts", new Query(), body, new TypeReference<Invitation>() {});
    }

    /** Tell what createAccount would do, changing nothing. */
    public Plan planCreateAccount(AccountCreate body) {
        return json("POST", "/accounts", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Change the role of an account.
     * <p>It applies at once, even to the consoles that are open.
     */
    public Account changeAccount(String name, AccountChange body) {
        return json("PATCH", "/accounts/" + segment(name), new Query(), body, new TypeReference<Account>() {});
    }

    /** Tell what changeAccount would do, changing nothing. */
    public Plan planChangeAccount(String name, AccountChange body) {
        return json("PATCH", "/accounts/" + segment(name), new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /** Remove an account, its sessions and its API tokens. */
    public void deleteAccount(String name) {
        nothing("DELETE", "/accounts/" + segment(name), new Query(), null);
    }

    /** Tell what deleteAccount would do, changing nothing. */
    public Plan planDeleteAccount(String name) {
        return json("DELETE", "/accounts/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Give an account a new invitation.
     * <p>For an invitation that expired, a forgotten password or a lost phone.
     * The account works as before until the invitation is accepted.
     */
    public Invitation inviteAgain(String name) {
        return json("POST", "/accounts/" + segment(name) + "/invitation", new Query(), null, new TypeReference<Invitation>() {});
    }

    /** Tell what inviteAgain would do, changing nothing. */
    public Plan planInviteAgain(String name) {
        return json("POST", "/accounts/" + segment(name) + "/invitation", new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** List the API tokens. */
    public TokenList listTokens() {
        return json("GET", "/tokens", new Query(), null, new TypeReference<TokenList>() {});
    }

    /**
     * Create an API token.
     * <p>It belongs to the account that creates it: it never has more rights than
     * this account, and goes away with it.
     */
    public TokenCreated createToken(TokenCreate body) {
        return json("POST", "/tokens", new Query(), body, new TypeReference<TokenCreated>() {});
    }

    /** Tell what createToken would do, changing nothing. */
    public Plan planCreateToken(TokenCreate body) {
        return json("POST", "/tokens", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Revoke an API token.
     * <p>It stops working at once, even for the streams that are open.
     */
    public void deleteToken(String name) {
        nothing("DELETE", "/tokens/" + segment(name), new Query(), null);
    }

    /** Tell what deleteToken would do, changing nothing. */
    public Plan planDeleteToken(String name) {
        return json("DELETE", "/tokens/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * List what the AI agents ask for.
     * <p>An agent only sees what it asked for itself, and needs no role for it. Who
     * is not an agent must be an administrator. What ended is kept for 30 days.
     */
    public ApprovalList listApprovals() {
        return listApprovals(new ListApprovalsOptions());
    }

    /**
     * List what the AI agents ask for.
     * <p>An agent only sees what it asked for itself, and needs no role for it. Who
     * is not an agent must be an administrator. What ended is kept for 30 days.
     */
    public ApprovalList listApprovals(ListApprovalsOptions options) {
        return json("GET", "/approvals", new Query().add("status", options.status), null, new TypeReference<ApprovalList>() {});
    }

    /** Show what an AI agent asks for. */
    public Approval getApproval(String id) {
        return getApproval(id, new GetApprovalOptions());
    }

    /** Show what an AI agent asks for. */
    public Approval getApproval(String id, GetApprovalOptions options) {
        return json("GET", "/approvals/" + segment(id), new Query().add("wait", options.wait), null, new TypeReference<Approval>() {});
    }

    /**
     * Let an AI agent do what it asks for.
     * <p>It is done at once, one time, in the name of the agent. `status` says how it
     * went: `outdated` when the plan is no longer the one that was shown, and then
     * nothing was done. Only for a person: no token can do it.
     */
    public Approval acceptApproval(String id) {
        return json("POST", "/approvals/" + segment(id) + "/accept", new Query(), null, new TypeReference<Approval>() {});
    }

    /** Refuse what an AI agent asks for. */
    public Approval refuseApproval(String id, ApprovalRefusal body) {
        return json("POST", "/approvals/" + segment(id) + "/refuse", new Query(), body, new TypeReference<Approval>() {});
    }

    /**
     * Tell who did what.
     * <p>Every request that changes something, every console, every login, and
     * every request that a role does not allow. Entries are never modified, and
     * are kept for a year.
     */
    public AuditList listAudit() {
        return listAudit(new ListAuditOptions());
    }

    /**
     * Tell who did what.
     * <p>Every request that changes something, every console, every login, and
     * every request that a role does not allow. Entries are never modified, and
     * are kept for a year.
     */
    public AuditList listAudit(ListAuditOptions options) {
        return json("GET", "/audit", new Query().add("q", options.q).add("action", options.action).add("actor", options.actor).add("actor_kind", options.actorKind).add("result", options.result).add("before", options.before).add("limit", options.limit), null, new TypeReference<AuditList>() {});
    }

    /** Describe the node and its engines. */
    public Node getNode() {
        return json("GET", "/node", new Query(), null, new TypeReference<Node>() {});
    }

    /**
     * Tell what the node and its instances use now.
     * <p>The load is measured every 15 seconds. This gives the latest measure.
     */
    public Load getLoad() {
        return json("GET", "/load", new Query(), null, new TypeReference<Load>() {});
    }

    /** Tell what the node used. */
    public History getNodeHistory() {
        return getNodeHistory(new GetNodeHistoryOptions());
    }

    /** Tell what the node used. */
    public History getNodeHistory(GetNodeHistoryOptions options) {
        return json("GET", "/node/history", new Query().add("period", options.period).add("until", options.until), null, new TypeReference<History>() {});
    }

    /** Tell how a storage filled up. */
    public History getStorageHistory(GetStorageHistoryOptions options) {
        return json("GET", "/storage/history", new Query().add("name", options.name).add("period", options.period).add("until", options.until), null, new TypeReference<History>() {});
    }

    /** List instances, managed or not. */
    public InstanceList listInstances() {
        return listInstances(new ListInstancesOptions());
    }

    /** List instances, managed or not. */
    public InstanceList listInstances(ListInstancesOptions options) {
        return json("GET", "/instances", new Query().add("type", options.type).add("group", options.group).add("ownership", options.ownership), null, new TypeReference<InstanceList>() {});
    }

    /** Create an instance and start it. */
    public Operation createInstance(InstanceCreate body) {
        return json("POST", "/instances", new Query(), body, new TypeReference<Operation>() {});
    }

    /** Tell what createInstance would do, changing nothing. */
    public Plan planCreateInstance(InstanceCreate body) {
        return json("POST", "/instances", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /** Describe one instance. */
    public InstanceDetail getInstance(String name) {
        return getInstance(name, new GetInstanceOptions());
    }

    /** Describe one instance. */
    public InstanceDetail getInstance(String name, GetInstanceOptions options) {
        return json("GET", "/instances/" + segment(name), new Query().add("type", options.type), null, new TypeReference<InstanceDetail>() {});
    }

    /** Delete a managed instance. */
    public Operation deleteInstance(String name) {
        return deleteInstance(name, new DeleteInstanceOptions());
    }

    /** Delete a managed instance. */
    public Operation deleteInstance(String name, DeleteInstanceOptions options) {
        return json("DELETE", "/instances/" + segment(name), new Query().add("type", options.type).add("keep_volumes", options.keepVolumes).add("forget", options.forget), null, new TypeReference<Operation>() {});
    }

    /** Tell what deleteInstance would do, changing nothing. */
    public Plan planDeleteInstance(String name) {
        return planDeleteInstance(name, new DeleteInstanceOptions());
    }

    /** Tell what deleteInstance would do, changing nothing. */
    public Plan planDeleteInstance(String name, DeleteInstanceOptions options) {
        return json("DELETE", "/instances/" + segment(name), new Query().add("dry_run", true).add("type", options.type).add("keep_volumes", options.keepVolumes).add("forget", options.forget), null, new TypeReference<Plan>() {});
    }

    /** Change the settings of a managed instance. */
    public Operation changeInstance(String name, InstanceChange body) {
        return changeInstance(name, body, new ChangeInstanceOptions());
    }

    /** Change the settings of a managed instance. */
    public Operation changeInstance(String name, InstanceChange body, ChangeInstanceOptions options) {
        return json("PATCH", "/instances/" + segment(name), new Query().add("type", options.type).add("restart", options.restart).add("timeout", options.timeout), body, new TypeReference<Operation>() {});
    }

    /** Tell what changeInstance would do, changing nothing. */
    public Plan planChangeInstance(String name, InstanceChange body) {
        return planChangeInstance(name, body, new ChangeInstanceOptions());
    }

    /** Tell what changeInstance would do, changing nothing. */
    public Plan planChangeInstance(String name, InstanceChange body, ChangeInstanceOptions options) {
        return json("PATCH", "/instances/" + segment(name), new Query().add("dry_run", true).add("type", options.type).add("restart", options.restart).add("timeout", options.timeout), body, new TypeReference<Plan>() {});
    }

    /** Create an independent copy of a stopped instance, and start it. */
    public Operation cloneInstance(String name, InstanceClone body) {
        return cloneInstance(name, body, new CloneInstanceOptions());
    }

    /** Create an independent copy of a stopped instance, and start it. */
    public Operation cloneInstance(String name, InstanceClone body, CloneInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/clone", new Query().add("type", options.type), body, new TypeReference<Operation>() {});
    }

    /** Tell what cloneInstance would do, changing nothing. */
    public Plan planCloneInstance(String name, InstanceClone body) {
        return planCloneInstance(name, body, new CloneInstanceOptions());
    }

    /** Tell what cloneInstance would do, changing nothing. */
    public Plan planCloneInstance(String name, InstanceClone body, CloneInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/clone", new Query().add("dry_run", true).add("type", options.type), body, new TypeReference<Plan>() {});
    }

    /**
     * Accept what changed outside VirtualFleet, or restore what was asked.
     * <p>Gives null when there was nothing to do.
     */
    public Operation resolveDrift(String name, DriftChoice body) {
        return resolveDrift(name, body, new ResolveDriftOptions());
    }

    /**
     * Accept what changed outside VirtualFleet, or restore what was asked.
     * <p>Gives null when there was nothing to do.
     */
    public Operation resolveDrift(String name, DriftChoice body, ResolveDriftOptions options) {
        return json("POST", "/instances/" + segment(name) + "/drift", new Query().add("type", options.type), body, new TypeReference<Operation>() {});
    }

    /** Tell what resolveDrift would do, changing nothing. */
    public Plan planResolveDrift(String name, DriftChoice body) {
        return planResolveDrift(name, body, new ResolveDriftOptions());
    }

    /** Tell what resolveDrift would do, changing nothing. */
    public Plan planResolveDrift(String name, DriftChoice body, ResolveDriftOptions options) {
        return json("POST", "/instances/" + segment(name) + "/drift", new Query().add("dry_run", true).add("type", options.type), body, new TypeReference<Plan>() {});
    }

    /** Start a managed instance. */
    public Operation startInstance(String name) {
        return startInstance(name, new StartInstanceOptions());
    }

    /** Start a managed instance. */
    public Operation startInstance(String name, StartInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/start", new Query().add("type", options.type), null, new TypeReference<Operation>() {});
    }

    /** Tell what startInstance would do, changing nothing. */
    public Plan planStartInstance(String name) {
        return planStartInstance(name, new StartInstanceOptions());
    }

    /** Tell what startInstance would do, changing nothing. */
    public Plan planStartInstance(String name, StartInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/start", new Query().add("dry_run", true).add("type", options.type), null, new TypeReference<Plan>() {});
    }

    /** Stop a managed instance, by force after a delay. */
    public Operation stopInstance(String name) {
        return stopInstance(name, new StopInstanceOptions());
    }

    /** Stop a managed instance, by force after a delay. */
    public Operation stopInstance(String name, StopInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/stop", new Query().add("type", options.type).add("timeout", options.timeout), null, new TypeReference<Operation>() {});
    }

    /** Tell what stopInstance would do, changing nothing. */
    public Plan planStopInstance(String name) {
        return planStopInstance(name, new StopInstanceOptions());
    }

    /** Tell what stopInstance would do, changing nothing. */
    public Plan planStopInstance(String name, StopInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/stop", new Query().add("dry_run", true).add("type", options.type).add("timeout", options.timeout), null, new TypeReference<Plan>() {});
    }

    /** Stop then start a managed instance. */
    public Operation restartInstance(String name) {
        return restartInstance(name, new RestartInstanceOptions());
    }

    /** Stop then start a managed instance. */
    public Operation restartInstance(String name, RestartInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/restart", new Query().add("type", options.type).add("timeout", options.timeout), null, new TypeReference<Operation>() {});
    }

    /** Tell what restartInstance would do, changing nothing. */
    public Plan planRestartInstance(String name) {
        return planRestartInstance(name, new RestartInstanceOptions());
    }

    /** Tell what restartInstance would do, changing nothing. */
    public Plan planRestartInstance(String name, RestartInstanceOptions options) {
        return json("POST", "/instances/" + segment(name) + "/restart", new Query().add("dry_run", true).add("type", options.type).add("timeout", options.timeout), null, new TypeReference<Plan>() {});
    }

    /**
     * Give the script that prepares a VM to run instances.
     * <p>A VM created with `inside` does this by itself on its first boot. One that
     * got it later must run the script once, as root. It installs the engines
     * that are missing, and gives this node alone access to them, without the
     * network.
     */
    public String getSetupScript(String name) {
        return text("GET", "/instances/" + segment(name) + "/setup", new Query(), null);
    }

    /** Tell what an instance used. */
    public History getInstanceHistory(String name) {
        return getInstanceHistory(name, new GetInstanceHistoryOptions());
    }

    /** Tell what an instance used. */
    public History getInstanceHistory(String name, GetInstanceHistoryOptions options) {
        return json("GET", "/instances/" + segment(name) + "/history", new Query().add("type", options.type).add("period", options.period).add("until", options.until), null, new TypeReference<History>() {});
    }

    /**
     * Read what a container wrote, or what the serial console of a VM showed.
     * <p>The serial console of a VM is recorded from the first time VirtualFleet starts
     * it. Its lines have no time.
     * <p>Answers with the latest lines. With `follow`, answers with a server-sent
     * event stream instead: each `log` event holds a LogLine, and the stream
     * goes on through the restarts, until the instance is deleted. A client
     * that connects again with the `Last-Event-ID` it got last receives the
     * lines it has missed.
     */
    public LogList getLogs(String name) {
        return getLogs(name, new GetLogsOptions());
    }

    /**
     * Read what a container wrote, or what the serial console of a VM showed.
     * <p>The serial console of a VM is recorded from the first time VirtualFleet starts
     * it. Its lines have no time.
     * <p>Answers with the latest lines. With `follow`, answers with a server-sent
     * event stream instead: each `log` event holds a LogLine, and the stream
     * goes on through the restarts, until the instance is deleted. A client
     * that connects again with the `Last-Event-ID` it got last receives the
     * lines it has missed.
     */
    public LogList getLogs(String name, GetLogsOptions options) {
        return json("GET", "/instances/" + segment(name) + "/logs", new Query().add("type", options.type).add("tail", options.tail), null, new TypeReference<LogList>() {});
    }

    /** Read the same lines as getLogs, then the next ones as they come. */
    public Events<LogLine> followLogs(String name) {
        return followLogs(name, new GetLogsOptions());
    }

    /** Read the same lines as getLogs, then the next ones as they come. */
    public Events<LogLine> followLogs(String name, GetLogsOptions options) {
        return stream("GET", "/instances/" + segment(name) + "/logs", new Query().add("follow", true).add("type", options.type).add("tail", options.tail), null, new TypeReference<LogLine>() {});
    }

    /** Tell how many replicas a container has, and why. */
    public Scaling getScaling(String name) {
        return json("GET", "/instances/" + segment(name) + "/scaling", new Query(), null, new TypeReference<Scaling>() {});
    }

    /**
     * Choose a number of replicas, or the rules that decide of it.
     * <p>A replica has the image, the settings and the volumes of its origin, but
     * no published port: its traffic comes through an entrypoint. A container
     * that writes on a volume is refused with `local_state`, unless `force`.
     */
    public ScalingStarted scale(String name, ScalingChange body) {
        return json("PUT", "/instances/" + segment(name) + "/scaling", new Query(), body, new TypeReference<ScalingStarted>() {});
    }

    /** Tell what scale would do, changing nothing. */
    public Plan planScale(String name, ScalingChange body) {
        return json("PUT", "/instances/" + segment(name) + "/scaling", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /** List the entrypoints with their traffic. */
    public EntrypointList listEntrypoints() {
        return json("GET", "/entrypoints", new Query(), null, new TypeReference<EntrypointList>() {});
    }

    /**
     * Open an entrypoint.
     * <p>Several HTTP or HTTPS entrypoints may share a port, each for its own
     * domain. An automatic certificate means accepting the terms of the
     * authority.
     */
    public Entrypoint createEntrypoint(EntrypointCreate body) {
        return json("POST", "/entrypoints", new Query(), body, new TypeReference<Entrypoint>() {});
    }

    /** Tell what createEntrypoint would do, changing nothing. */
    public Plan planCreateEntrypoint(EntrypointCreate body) {
        return json("POST", "/entrypoints", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /** Try what an entrypoint needs, changing nothing. */
    public CheckList checkEntrypoint(EntrypointChange body) {
        return checkEntrypoint(body, new CheckEntrypointOptions());
    }

    /** Try what an entrypoint needs, changing nothing. */
    public CheckList checkEntrypoint(EntrypointChange body, CheckEntrypointOptions options) {
        return json("POST", "/entrypoints/check", new Query().add("entrypoint", options.entrypoint), body, new TypeReference<CheckList>() {});
    }

    /** Describe one entrypoint. */
    public Entrypoint getEntrypoint(String name) {
        return json("GET", "/entrypoints/" + segment(name), new Query(), null, new TypeReference<Entrypoint>() {});
    }

    /**
     * Change some of an entrypoint.
     * <p>The requests in progress go on.
     */
    public Entrypoint changeEntrypoint(String name, EntrypointChange body) {
        return json("PATCH", "/entrypoints/" + segment(name), new Query(), body, new TypeReference<Entrypoint>() {});
    }

    /** Tell what changeEntrypoint would do, changing nothing. */
    public Plan planChangeEntrypoint(String name, EntrypointChange body) {
        return json("PATCH", "/entrypoints/" + segment(name), new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Close an entrypoint.
     * <p>The instances stay.
     */
    public void deleteEntrypoint(String name) {
        nothing("DELETE", "/entrypoints/" + segment(name), new Query(), null);
    }

    /** Tell what deleteEntrypoint would do, changing nothing. */
    public Plan planDeleteEntrypoint(String name) {
        return json("DELETE", "/entrypoints/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Ask at once for a new automatic certificate.
     * <p>VirtualFleet does it alone when a third of the validity is left, and tries again after a failure.
     */
    public Entrypoint renewCertificate(String name) {
        return json("POST", "/entrypoints/" + segment(name) + "/certificate", new Query(), null, new TypeReference<Entrypoint>() {});
    }

    /** Tell what traffic an entrypoint had. */
    public History getEntrypointHistory(String name) {
        return getEntrypointHistory(name, new GetEntrypointHistoryOptions());
    }

    /** Tell what traffic an entrypoint had. */
    public History getEntrypointHistory(String name, GetEntrypointHistoryOptions options) {
        return json("GET", "/entrypoints/" + segment(name) + "/history", new Query().add("period", options.period).add("until", options.until), null, new TypeReference<History>() {});
    }

    /**
     * Tell who visited an entrypoint.
     * <p>Only what was counted while `visits` was on. The address of a visitor is never
     * kept: a fingerprint stands for it, which means nothing on another entrypoint.
     */
    public Visits getEntrypointVisits(String name) {
        return getEntrypointVisits(name, new GetEntrypointVisitsOptions());
    }

    /**
     * Tell who visited an entrypoint.
     * <p>Only what was counted while `visits` was on. The address of a visitor is never
     * kept: a fingerprint stands for it, which means nothing on another entrypoint.
     */
    public Visits getEntrypointVisits(String name, GetEntrypointVisitsOptions options) {
        return json("GET", "/entrypoints/" + segment(name) + "/visits", new Query().add("period", options.period), null, new TypeReference<Visits>() {});
    }

    /**
     * Forget every visitor of an entrypoint.
     * <p>Nothing gives them back. The fingerprints then change.
     */
    public void eraseEntrypointVisits(String name) {
        nothing("DELETE", "/entrypoints/" + segment(name) + "/visits", new Query(), null);
    }

    /** Tell what eraseEntrypointVisits would do, changing nothing. */
    public Plan planEraseEntrypointVisits(String name) {
        return json("DELETE", "/entrypoints/" + segment(name) + "/visits", new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** Tell which pages a visitor saw, in order. */
    public VisitTrail getEntrypointVisitor(String name, String visitor) {
        return getEntrypointVisitor(name, visitor, new GetEntrypointVisitorOptions());
    }

    /** Tell which pages a visitor saw, in order. */
    public VisitTrail getEntrypointVisitor(String name, String visitor, GetEntrypointVisitorOptions options) {
        return json("GET", "/entrypoints/" + segment(name) + "/visits/" + segment(visitor), new Query().add("period", options.period), null, new TypeReference<VisitTrail>() {});
    }

    /**
     * Send nothing more to an instance.
     * <p>It finishes the requests it has. The instance goes on running.
     */
    public Entrypoint pauseInstance(String name, String instance) {
        return json("PUT", "/entrypoints/" + segment(name) + "/instances/" + segment(instance) + "/paused", new Query(), null, new TypeReference<Entrypoint>() {});
    }

    /** Send requests to an instance again. */
    public Entrypoint resumeInstance(String name, String instance) {
        return json("DELETE", "/entrypoints/" + segment(name) + "/instances/" + segment(instance) + "/paused", new Query(), null, new TypeReference<Entrypoint>() {});
    }

    /** List the latest operations on every instance. */
    public OperationList listOperations() {
        return listOperations(new ListOperationsOptions());
    }

    /** List the latest operations on every instance. */
    public OperationList listOperations(ListOperationsOptions options) {
        return json("GET", "/operations", new Query().add("limit", options.limit), null, new TypeReference<OperationList>() {});
    }

    /** Follow an operation. */
    public Operation getOperation(String id) {
        return getOperation(id, new GetOperationOptions());
    }

    /** Follow an operation. */
    public Operation getOperation(String id, GetOperationOptions options) {
        return json("GET", "/operations/" + segment(id), new Query().add("wait", options.wait), null, new TypeReference<Operation>() {});
    }

    /** Tell what adopting instances would do, changing nothing. */
    public AdoptionPlan checkAdoption(AdoptionCreate body) {
        return json("POST", "/adoptions/check", new Query(), body, new TypeReference<AdoptionPlan>() {});
    }

    /** List the latest adoptions. */
    public AdoptionList listAdoptions() {
        return json("GET", "/adoptions", new Query(), null, new TypeReference<AdoptionList>() {});
    }

    /**
     * Take over instances that VirtualFleet did not create.
     * <p>Docker cannot mark a container that exists: an identical one takes its
     * place, with the same volumes. The old ones stay on the node, stopped,
     * until every new one works. A VM is marked while it runs.
     */
    public Adoption adoptInstances(AdoptionCreate body) {
        return json("POST", "/adoptions", new Query(), body, new TypeReference<Adoption>() {});
    }

    /** Follow an adoption. */
    public Adoption getAdoption(String id) {
        return json("GET", "/adoptions/" + segment(id), new Query(), null, new TypeReference<Adoption>() {});
    }

    /** Try again the step that failed. */
    public Adoption retryAdoption(String id) {
        return json("POST", "/adoptions/" + segment(id) + "/retry", new Query(), null, new TypeReference<Adoption>() {});
    }

    /**
     * Put every instance back as it was.
     * <p>Possible until the old containers are deleted, once everything works.
     */
    public Adoption undoAdoption(String id) {
        return json("POST", "/adoptions/" + segment(id) + "/undo", new Query(), null, new TypeReference<Adoption>() {});
    }

    /** List the networks of every engine. */
    public NetworkList listNetworks() {
        return json("GET", "/networks", new Query(), null, new TypeReference<NetworkList>() {});
    }

    /**
     * Create a network for VMs or for containers.
     * <p>The configuration of the node itself does not change: a bridge on the
     * local network shares a card of the node, or uses a bridge it already has.
     */
    public Network createNetwork(NetworkCreate body) {
        return json("POST", "/networks", new Query(), body, new TypeReference<Network>() {});
    }

    /** Tell what createNetwork would do, changing nothing. */
    public Plan planCreateNetwork(NetworkCreate body) {
        return json("POST", "/networks", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /** Delete a network that no instance uses. */
    public void deleteNetwork(String name) {
        deleteNetwork(name, new DeleteNetworkOptions());
    }

    /** Delete a network that no instance uses. */
    public void deleteNetwork(String name, DeleteNetworkOptions options) {
        nothing("DELETE", "/networks/" + segment(name), new Query().add("type", options.type), null);
    }

    /** Tell what deleteNetwork would do, changing nothing. */
    public Plan planDeleteNetwork(String name) {
        return planDeleteNetwork(name, new DeleteNetworkOptions());
    }

    /** Tell what deleteNetwork would do, changing nothing. */
    public Plan planDeleteNetwork(String name, DeleteNetworkOptions options) {
        return json("DELETE", "/networks/" + segment(name), new Query().add("dry_run", true).add("type", options.type), null, new TypeReference<Plan>() {});
    }

    /**
     * Read the firewall of the node.
     * <p>It is the one that protects the node itself and the ports that containers publish,
     * held by UFW or by nftables. `others` are the rules of other programs, such as
     * Docker, libvirt or fail2ban: they still apply, and VirtualFleet never changes
     * them. Neither an API token nor the script of a routine can read it.
     */
    public Firewall getFirewall() {
        return json("GET", "/firewall", new Query(), null, new TypeReference<Firewall>() {});
    }

    /**
     * Try another firewall.
     * <p>For an administrator who is logged in with their account, who gives their password
     * again, and a code if their account has the double authentication, or for the socket
     * of the node. The whole configuration replaces the one of `revision`: `outdated`
     * means that the rules changed in the meantime.
     * <p>The change applies at once, for 2 minutes only. Without `POST /firewall/keep`
     * through a new connection, the node undoes it, even if VirtualFleet or the node
     * itself stops.
     */
    public Firewall changeFirewall(FirewallChange body) {
        return json("PUT", "/firewall", new Query(), body, new TypeReference<Firewall>() {});
    }

    /**
     * Tell what another firewall would close.
     * <p>It changes nothing, and refuses what `PUT /firewall` would refuse. It needs no password.
     */
    public FirewallPlan checkFirewall(FirewallChange body) {
        return json("POST", "/firewall/check", new Query(), body, new TypeReference<FirewallPlan>() {});
    }

    /**
     * Keep the change that is tried.
     * <p>Only through a connection that opened after the change: what was open before shows
     * nothing, since a firewall does not stop it. Else the answer is `old_connection`, and
     * the server closes this one: ask again. Through the socket of the node, it takes a
     * session that opened after the change.
     */
    public Firewall keepFirewall(FirewallAnswer body) {
        return json("POST", "/firewall/keep", new Query(), body, new TypeReference<Firewall>() {});
    }

    /** Undo the change that is tried. */
    public Firewall undoFirewall(FirewallAnswer body) {
        return json("POST", "/firewall/undo", new Query(), body, new TypeReference<Firewall>() {});
    }

    /**
     * Tell what another program would take of the firewall.
     * <p>It changes nothing. Send `config` to `PUT /firewall` to go on.
     */
    public TranslateFirewallResult translateFirewall(TranslateFirewallOptions options) {
        return json("GET", "/firewall/translation", new Query().add("driver", options.driver), null, new TypeReference<TranslateFirewallResult>() {});
    }

    /** Read what the firewall wrote in the journal of the node. */
    public GetFirewallLogResult getFirewallLog() {
        return json("GET", "/firewall/log", new Query(), null, new TypeReference<GetFirewallLogResult>() {});
    }

    /** List the bridges that VirtualFleet made on the node. */
    public BridgeList listBridges() {
        return json("GET", "/bridges", new Query(), null, new TypeReference<BridgeList>() {});
    }

    /**
     * Put a network card of the node in a bridge.
     * <p>The bridge takes the addresses of the card, so that the node and the VMs of the
     * local network reach each other. The network of the node stops for a few
     * seconds. The change is then a trial: it is undone after two minutes unless
     * someone keeps it, and if the node starts again.
     */
    public BridgeList createBridge(BridgeCreate body) {
        return json("POST", "/bridges", new Query(), body, new TypeReference<BridgeList>() {});
    }

    /** Tell what createBridge would do, changing nothing. */
    public Plan planCreateBridge(BridgeCreate body) {
        return json("POST", "/bridges", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Give the addresses of a bridge back to its card.
     * <p>It is a trial too, as for `createBridge`.
     */
    public BridgeList deleteBridge(String name) {
        return json("DELETE", "/bridges/" + segment(name), new Query(), null, new TypeReference<BridgeList>() {});
    }

    /** Tell what deleteBridge would do, changing nothing. */
    public Plan planDeleteBridge(String name) {
        return json("DELETE", "/bridges/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Keep a change of the network.
     * <p>The request proves that the node still answers. It must come from the network that has to reach it.
     */
    public BridgeList keepBridge(String name) {
        return json("POST", "/bridges/" + segment(name) + "/keep", new Query(), null, new TypeReference<BridgeList>() {});
    }

    /** Undo a change of the network without waiting. */
    public BridgeList undoBridge(String name) {
        return json("POST", "/bridges/" + segment(name) + "/undo", new Query(), null, new TypeReference<BridgeList>() {});
    }

    /** List container volumes and VM disks. */
    public VolumeList listVolumes() {
        return json("GET", "/volumes", new Query(), null, new TypeReference<VolumeList>() {});
    }

    /** Make a container volume that several instances can use, and that stays after them. */
    public Volume createVolume(VolumeCreate body) {
        return json("POST", "/volumes", new Query(), body, new TypeReference<Volume>() {});
    }

    /** Tell what createVolume would do, changing nothing. */
    public Plan planCreateVolume(VolumeCreate body) {
        return json("POST", "/volumes", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /** Delete a volume that no instance uses, with what it holds unless its files are in a pool of containers. */
    public void deleteVolume(String name) {
        deleteVolume(name, new DeleteVolumeOptions());
    }

    /** Delete a volume that no instance uses, with what it holds unless its files are in a pool of containers. */
    public void deleteVolume(String name, DeleteVolumeOptions options) {
        nothing("DELETE", "/volumes/" + segment(name), new Query().add("pool", options.pool), null);
    }

    /** Tell what deleteVolume would do, changing nothing. */
    public Plan planDeleteVolume(String name) {
        return planDeleteVolume(name, new DeleteVolumeOptions());
    }

    /** Tell what deleteVolume would do, changing nothing. */
    public Plan planDeleteVolume(String name, DeleteVolumeOptions options) {
        return json("DELETE", "/volumes/" + segment(name), new Query().add("dry_run", true).add("pool", options.pool), null, new TypeReference<Plan>() {});
    }

    /** List the storage pools for VM disks. */
    public PoolList listPools() {
        return json("GET", "/pools", new Query(), null, new TypeReference<PoolList>() {});
    }

    /** Keep VM disks in another directory of the node. */
    public Pool createPool(PoolCreate body) {
        return json("POST", "/pools", new Query(), body, new TypeReference<Pool>() {});
    }

    /** Tell what createPool would do, changing nothing. */
    public Plan planCreatePool(PoolCreate body) {
        return json("POST", "/pools", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Forget an empty storage pool.
     * <p>Its directory stays.
     */
    public void deletePool(String name) {
        nothing("DELETE", "/pools/" + segment(name), new Query(), null);
    }

    /** Tell what deletePool would do, changing nothing. */
    public Plan planDeletePool(String name) {
        return json("DELETE", "/pools/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** List the images that the node keeps. */
    public StoredImageList listStoredImages() {
        return json("GET", "/stored-images", new Query(), null, new TypeReference<StoredImageList>() {});
    }

    /**
     * Download the latest version of an image.
     * <p>The download goes on in the background: the list of images shows it. The
     * instances that exist keep the version they have.
     */
    public void fetchImage(ImageFetch body) {
        nothing("POST", "/stored-images", new Query(), body);
    }

    /** Delete an image that no instance uses. */
    public void deleteImage(DeleteImageOptions options) {
        nothing("DELETE", "/stored-images", new Query().add("type", options.type).add("id", options.id), null);
    }

    /** Tell what deleteImage would do, changing nothing. */
    public Plan planDeleteImage(DeleteImageOptions options) {
        return json("DELETE", "/stored-images", new Query().add("dry_run", true).add("type", options.type).add("id", options.id), null, new TypeReference<Plan>() {});
    }

    /**
     * Replace the containers that do not run the latest version of an image.
     * <p>Downloads the latest version, then replaces each of these containers by
     * another one, made from it, with the same settings and volumes. The files
     * outside its volumes are lost. The old container comes back if the new one
     * does not start. Containers that are told never to download their image
     * are left alone. Only the containers of the node are concerned.
     */
    public OperationList updateImage(ImageRenewal body) {
        return json("POST", "/stored-images/update", new Query(), body, new TypeReference<OperationList>() {});
    }

    /** Tell what updateImage would do, changing nothing. */
    public Plan planUpdateImage(ImageRenewal body) {
        return json("POST", "/stored-images/update", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Delete the old versions of images that no instance uses.
     * <p>Those whose `update` is `old`. An image that was built here is one of them
     * once another build took its name.
     */
    public void deleteOldImages() {
        nothing("DELETE", "/stored-images/old", new Query(), null);
    }

    /** Tell what deleteOldImages would do, changing nothing. */
    public Plan planDeleteOldImages() {
        return json("DELETE", "/stored-images/old", new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Tell the room that the cache of the builds takes.
     * <p>Docker keeps the result of each step of a build, for the next ones to go
     * faster. The node comes first, then the VM of each project that has one.
     */
    public BuildCacheList listBuildCache() {
        return json("GET", "/build-cache", new Query(), null, new TypeReference<BuildCacheList>() {});
    }

    /**
     * Clear the cache of the builds.
     * <p>Only what the builds of VirtualFleet left, unless `all` is true. The next
     * builds take longer. The images and the versions online stay. It is refused
     * while a version is being built.
     */
    public void clearBuildCache() {
        clearBuildCache(new ClearBuildCacheOptions());
    }

    /**
     * Clear the cache of the builds.
     * <p>Only what the builds of VirtualFleet left, unless `all` is true. The next
     * builds take longer. The images and the versions online stay. It is refused
     * while a version is being built.
     */
    public void clearBuildCache(ClearBuildCacheOptions options) {
        nothing("DELETE", "/build-cache", new Query().add("project", options.project).add("all", options.all), null);
    }

    /** Tell what clearBuildCache would do, changing nothing. */
    public Plan planClearBuildCache() {
        return planClearBuildCache(new ClearBuildCacheOptions());
    }

    /** Tell what clearBuildCache would do, changing nothing. */
    public Plan planClearBuildCache(ClearBuildCacheOptions options) {
        return json("DELETE", "/build-cache", new Query().add("dry_run", true).add("project", options.project).add("all", options.all), null, new TypeReference<Plan>() {});
    }

    /**
     * List the accounts of the registries of images.
     * <p>Their passwords never come out.
     */
    public RegistryList listRegistries() {
        return json("GET", "/registries", new Query(), null, new TypeReference<RegistryList>() {});
    }

    /**
     * Give the account that opens a registry.
     * <p>The name is the address of the registry, such as `ghcr.io`, or `docker.io`
     * for Docker Hub. VirtualFleet logs in first, and keeps nothing if that fails. The
     * account replaces the one that was there. Every image of this registry is
     * then downloaded with it.
     */
    public Registry setRegistry(String name, RegistryChange body) {
        return json("PUT", "/registries/" + segment(name), new Query(), body, new TypeReference<Registry>() {});
    }

    /**
     * Forget the account of a registry.
     * <p>The images that the node has stay, and so do the instances.
     */
    public void deleteRegistry(String name) {
        nothing("DELETE", "/registries/" + segment(name), new Query(), null);
    }

    /** Tell what deleteRegistry would do, changing nothing. */
    public Plan planDeleteRegistry(String name) {
        return json("DELETE", "/registries/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** List the groups, with what their instances ask for. */
    public GroupList listGroups() {
        return json("GET", "/groups", new Query(), null, new TypeReference<GroupList>() {});
    }

    /**
     * Create a group.
     * <p>A group gives its instances a usual network and pool, quotas, and maybe a
     * network of their own. A project makes the group of its name by itself.
     */
    public Group createGroup(GroupCreate body) {
        return json("POST", "/groups", new Query(), body, new TypeReference<Group>() {});
    }

    /** Describe one group. */
    public Group getGroup(String name) {
        return json("GET", "/groups/" + segment(name), new Query(), null, new TypeReference<Group>() {});
    }

    /**
     * Change the rules of a group.
     * <p>The usual network and pool only count for the next instances. With another
     * isolation, those that exist change of network, which stops them for a while.
     */
    public GroupChanged changeGroup(String name, GroupChange body) {
        return changeGroup(name, body, new ChangeGroupOptions());
    }

    /**
     * Change the rules of a group.
     * <p>The usual network and pool only count for the next instances. With another
     * isolation, those that exist change of network, which stops them for a while.
     */
    public GroupChanged changeGroup(String name, GroupChange body, ChangeGroupOptions options) {
        return json("PATCH", "/groups/" + segment(name), new Query().add("restart", options.restart).add("timeout", options.timeout), body, new TypeReference<GroupChanged>() {});
    }

    /** Tell what changeGroup would do, changing nothing. */
    public Plan planChangeGroup(String name, GroupChange body) {
        return planChangeGroup(name, body, new ChangeGroupOptions());
    }

    /** Tell what changeGroup would do, changing nothing. */
    public Plan planChangeGroup(String name, GroupChange body, ChangeGroupOptions options) {
        return json("PATCH", "/groups/" + segment(name), new Query().add("dry_run", true).add("restart", options.restart).add("timeout", options.timeout), body, new TypeReference<Plan>() {});
    }

    /** Delete a group that has no instance. */
    public void deleteGroup(String name) {
        nothing("DELETE", "/groups/" + segment(name), new Query(), null);
    }

    /**
     * Make a group like another one, with a copy of its instances.
     * <p>The originals must be stopped. `lab-web` becomes `essai-web` in the group
     * `essai`, and so does `web`. On an isolated network, each copy also answers to
     * the name of its original. The entrypoints and the replicas are not copied.
     */
    public GroupChanged copyGroup(String name, GroupCopy body) {
        return json("POST", "/groups/" + segment(name) + "/copy", new Query(), body, new TypeReference<GroupChanged>() {});
    }

    /** Tell what copyGroup would do, changing nothing. */
    public Plan planCopyGroup(String name, GroupCopy body) {
        return json("POST", "/groups/" + segment(name) + "/copy", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Start the instances of a group, in order.
     * <p>Each one waits for those that its settings name in `after`, until they are
     * ready, then for its `delay`. When one fails, those that wait for it do not
     * start.
     */
    public OperationList startGroup(String name) {
        return json("POST", "/groups/" + segment(name) + "/start", new Query(), null, new TypeReference<OperationList>() {});
    }

    /** Tell what startGroup would do, changing nothing. */
    public Plan planStartGroup(String name) {
        return json("POST", "/groups/" + segment(name) + "/start", new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Stop the instances of a group, in the opposite order.
     * <p>A failure does not keep the others from stopping.
     */
    public OperationList stopGroup(String name) {
        return stopGroup(name, new StopGroupOptions());
    }

    /**
     * Stop the instances of a group, in the opposite order.
     * <p>A failure does not keep the others from stopping.
     */
    public OperationList stopGroup(String name, StopGroupOptions options) {
        return json("POST", "/groups/" + segment(name) + "/stop", new Query().add("timeout", options.timeout), null, new TypeReference<OperationList>() {});
    }

    /** Tell what stopGroup would do, changing nothing. */
    public Plan planStopGroup(String name) {
        return planStopGroup(name, new StopGroupOptions());
    }

    /** Tell what stopGroup would do, changing nothing. */
    public Plan planStopGroup(String name, StopGroupOptions options) {
        return json("POST", "/groups/" + segment(name) + "/stop", new Query().add("dry_run", true).add("timeout", options.timeout), null, new TypeReference<Plan>() {});
    }

    /**
     * Restart the running instances of a group, one at a time.
     * <p>In the same order as a start, without the delays.
     */
    public OperationList restartGroup(String name) {
        return restartGroup(name, new RestartGroupOptions());
    }

    /**
     * Restart the running instances of a group, one at a time.
     * <p>In the same order as a start, without the delays.
     */
    public OperationList restartGroup(String name, RestartGroupOptions options) {
        return json("POST", "/groups/" + segment(name) + "/restart", new Query().add("timeout", options.timeout), null, new TypeReference<OperationList>() {});
    }

    /** Tell what restartGroup would do, changing nothing. */
    public Plan planRestartGroup(String name) {
        return planRestartGroup(name, new RestartGroupOptions());
    }

    /** Tell what restartGroup would do, changing nothing. */
    public Plan planRestartGroup(String name, RestartGroupOptions options) {
        return json("POST", "/groups/" + segment(name) + "/restart", new Query().add("dry_run", true).add("timeout", options.timeout), null, new TypeReference<Plan>() {});
    }

    /**
     * List the secrets that the groups share, with what uses them.
     * <p>For the administrators. Their values never are in it.
     */
    public SharedSecretList listSecrets() {
        return listSecrets(new ListSecretsOptions());
    }

    /**
     * List the secrets that the groups share, with what uses them.
     * <p>For the administrators. Their values never are in it.
     */
    public SharedSecretList listSecrets(ListSecretsOptions options) {
        return json("GET", "/secrets", new Query().add("group", options.group), null, new TypeReference<SharedSecretList>() {});
    }

    /**
     * Give a secret to a group.
     * <p>Its containers use it with `env_secrets` or `file_secrets`, and the apps of its project with
     * `shared_secrets`: they name the secret, instead of a value. The project `shop`
     * has the secrets of the group `shop`.
     */
    public SharedSecret createSecret(String name, SharedSecretCreate body) {
        return json("POST", "/groups/" + segment(name) + "/secrets", new Query(), body, new TypeReference<SharedSecret>() {});
    }

    /** Describe a secret, with what uses it. */
    public SharedSecret getSecret(String name, String secret) {
        return json("GET", "/groups/" + segment(name) + "/secrets/" + segment(secret), new Query(), null, new TypeReference<SharedSecret>() {});
    }

    /**
     * Change the value of a secret, or its description.
     * <p>What uses the secret keeps the earlier value, and is `stale`, until it is
     * relaunched.
     */
    public SharedSecret changeSecret(String name, String secret, SharedSecretChange body) {
        return json("PATCH", "/groups/" + segment(name) + "/secrets/" + segment(secret), new Query(), body, new TypeReference<SharedSecret>() {});
    }

    /** Delete a secret that nothing uses. */
    public void deleteSecret(String name, String secret) {
        nothing("DELETE", "/groups/" + segment(name) + "/secrets/" + segment(secret), new Query(), null);
    }

    /**
     * Read the value of a secret.
     * <p>For the administrators, and written in the audit log.
     */
    public SharedSecretValue readSecret(String name, String secret) {
        return json("GET", "/groups/" + segment(name) + "/secrets/" + segment(secret) + "/value", new Query(), null, new TypeReference<SharedSecretValue>() {});
    }

    /**
     * Give the value of a secret to what has an earlier one.
     * <p>The containers are made again, with the same volumes. The apps get a new
     * version, of the commit that is online.
     */
    public SecretRelaunched relaunchSecret(String name, String secret, SecretRelaunch body) {
        return relaunchSecret(name, secret, body, new RelaunchSecretOptions());
    }

    /**
     * Give the value of a secret to what has an earlier one.
     * <p>The containers are made again, with the same volumes. The apps get a new
     * version, of the commit that is online.
     */
    public SecretRelaunched relaunchSecret(String name, String secret, SecretRelaunch body, RelaunchSecretOptions options) {
        return json("POST", "/groups/" + segment(name) + "/secrets/" + segment(secret) + "/relaunch", new Query().add("restart", options.restart).add("timeout", options.timeout), body, new TypeReference<SecretRelaunched>() {});
    }

    /** Tell what relaunchSecret would do, changing nothing. */
    public Plan planRelaunchSecret(String name, String secret, SecretRelaunch body) {
        return planRelaunchSecret(name, secret, body, new RelaunchSecretOptions());
    }

    /** Tell what relaunchSecret would do, changing nothing. */
    public Plan planRelaunchSecret(String name, String secret, SecretRelaunch body, RelaunchSecretOptions options) {
        return json("POST", "/groups/" + segment(name) + "/secrets/" + segment(secret) + "/relaunch", new Query().add("dry_run", true).add("restart", options.restart).add("timeout", options.timeout), body, new TypeReference<Plan>() {});
    }

    /** List the scripts that a new VM can run. */
    public ScriptList listScripts() {
        return json("GET", "/scripts", new Query(), null, new TypeReference<ScriptList>() {});
    }

    /**
     * Add a script, or replace the one of this name.
     * <p>Lowercase letters, digits and dashes. A VM runs it as root. Comments at its top
     * say which values it asks for, and gets as variables of its environment:
     * <p># vf-input DOMAIN: the domain of the site
     * # vf-input PORT=8080: the port that it listens on
     * # vf-secret TOKEN: opens the account
     * <p>A value is required, unless `=` follows its name, with a default or nothing.
     * The VMs that already have the script do not change.
     */
    public Script setScript(String name, ScriptChange body) {
        return json("PUT", "/scripts/" + segment(name), new Query(), body, new TypeReference<Script>() {});
    }

    /**
     * Delete a script.
     * <p>The VMs that ran it do not change.
     */
    public void deleteScript(String name) {
        nothing("DELETE", "/scripts/" + segment(name), new Query(), null);
    }

    /** Tell what deleteScript would do, changing nothing. */
    public Plan planDeleteScript(String name) {
        return json("DELETE", "/scripts/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Run the script that failed again, then those that follow it.
     * <p>With the text and the values that the VM was created with.
     */
    public ScriptRunList retryScripts(String name) {
        return json("POST", "/instances/" + segment(name) + "/scripts/retry", new Query(), null, new TypeReference<ScriptRunList>() {});
    }

    /**
     * Read what a script printed in a new VM.
     * <p>The secrets that it was given are hidden. `follow` works as it does for the log
     * of a version.
     */
    public LogList getScriptLog(String name, long number) {
        return json("GET", "/instances/" + segment(name) + "/scripts/" + segment(number) + "/log", new Query(), null, new TypeReference<LogList>() {});
    }

    /** Read the same lines as getScriptLog, then the next ones as they come. */
    public Events<LogLine> followScriptLog(String name, long number) {
        return stream("GET", "/instances/" + segment(name) + "/scripts/" + segment(number) + "/log", new Query().add("follow", true), null, new TypeReference<LogLine>() {});
    }

    /**
     * List the scripts that run by themselves.
     * <p>Only an administrator sees their text and their values.
     */
    public RoutineList listRoutines() {
        return json("GET", "/routines", new Query(), null, new TypeReference<RoutineList>() {});
    }

    /**
     * Show a routine.
     * <p>Only an administrator sees its text and its values.
     */
    public Routine getRoutine(String name) {
        return json("GET", "/routines/" + segment(name), new Query(), null, new TypeReference<Routine>() {});
    }

    /**
     * Add a routine, or replace the one of this name.
     * <p>A routine is a script that runs at fixed times, when something happens or when
     * someone asks. It never runs on the node itself: it has a container of its own, which
     * goes away with it, or it runs in an instance. Its text asks for values as the
     * scripts of the VMs do. A secret that is absent keeps its value.
     * <p>Its environment also has `VF_ROUTINE`, `VF_CAUSE` and, for an event, `VF_EVENT`
     * with what suits it: `VF_MESSAGE`, `VF_ALERT`, `VF_INSTANCE`, `VF_APP`,
     * `VF_PROJECT`, `VF_VERSION`, `VF_COMMIT`, `VF_ENTRYPOINT`, `VF_BACKUP` and
     * `VF_ERROR`.
     */
    public Routine setRoutine(String name, RoutineChange body) {
        return json("PUT", "/routines/" + segment(name), new Query(), body, new TypeReference<Routine>() {});
    }

    /** Delete a routine, with the logs of its executions. */
    public void deleteRoutine(String name) {
        nothing("DELETE", "/routines/" + segment(name), new Query(), null);
    }

    /** Tell what deleteRoutine would do, changing nothing. */
    public Plan planDeleteRoutine(String name) {
        return json("DELETE", "/routines/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** Run a routine now, even a paused one. */
    public Execution runRoutine(String name) {
        return json("POST", "/routines/" + segment(name) + "/run", new Query(), null, new TypeReference<Execution>() {});
    }

    /** List the last 100 executions of a routine. */
    public ExecutionList listExecutions(String name) {
        return json("GET", "/routines/" + segment(name) + "/executions", new Query(), null, new TypeReference<ExecutionList>() {});
    }

    /** Stop an execution, or take it out of the queue. */
    public void cancelExecution(String name, long number) {
        nothing("POST", "/routines/" + segment(name) + "/executions/" + segment(number) + "/cancel", new Query(), null);
    }

    /**
     * Read what a routine printed.
     * <p>The secrets that it was given are hidden. `follow` works as it does for the log
     * of a version.
     */
    public LogList getExecutionLog(String name, long number) {
        return json("GET", "/routines/" + segment(name) + "/executions/" + segment(number) + "/log", new Query(), null, new TypeReference<LogList>() {});
    }

    /** Read the same lines as getExecutionLog, then the next ones as they come. */
    public Events<LogLine> followExecutionLog(String name, long number) {
        return stream("GET", "/routines/" + segment(name) + "/executions/" + segment(number) + "/log", new Query().add("follow", true), null, new TypeReference<LogLine>() {});
    }

    /**
     * Save an instance and its data.
     * <p>The backup waits for its turn: VirtualFleet makes one at a time. Nothing else changes
     * the instance meanwhile.
     */
    public Backup backUpInstance(String name, BackupCreate body) {
        return json("POST", "/instances/" + segment(name) + "/backups", new Query(), body, new TypeReference<Backup>() {});
    }

    /** List the snapshots of the VMs, newest first. */
    public SnapshotList listSnapshots() {
        return listSnapshots(new ListSnapshotsOptions());
    }

    /** List the snapshots of the VMs, newest first. */
    public SnapshotList listSnapshots(ListSnapshotsOptions options) {
        return json("GET", "/snapshots", new Query().add("instance", options.instance), null, new TypeReference<SnapshotList>() {});
    }

    /**
     * Keep the disks of a VM as they are now, to go back to them.
     * <p>The VM goes on, and its memory is not kept. The snapshot is on the same disk as the
     * VM: only a backup protects from its loss.
     */
    public Operation addSnapshot(String name, SnapshotCreate body) {
        return json("POST", "/instances/" + segment(name) + "/snapshots", new Query(), body, new TypeReference<Operation>() {});
    }

    /**
     * Delete a snapshot.
     * <p>What the VM holds now does not change.
     */
    public Operation deleteSnapshot(String name, String snapshot) {
        return json("DELETE", "/instances/" + segment(name) + "/snapshots/" + segment(snapshot), new Query(), null, new TypeReference<Operation>() {});
    }

    /** Tell what deleteSnapshot would do, changing nothing. */
    public Plan planDeleteSnapshot(String name, String snapshot) {
        return json("DELETE", "/instances/" + segment(name) + "/snapshots/" + segment(snapshot), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Give a VM the disks and the settings that it had.
     * <p>The VM stops. What it holds now is first kept in another snapshot, for a week.
     */
    public Operation revertSnapshot(String name, String snapshot, SnapshotRevert body) {
        return json("POST", "/instances/" + segment(name) + "/snapshots/" + segment(snapshot) + "/revert", new Query(), body, new TypeReference<Operation>() {});
    }

    /** Tell what revertSnapshot would do, changing nothing. */
    public Plan planRevertSnapshot(String name, String snapshot, SnapshotRevert body) {
        return json("POST", "/instances/" + segment(name) + "/snapshots/" + segment(snapshot) + "/revert", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /** List the backups, newest first. */
    public BackupList listBackups() {
        return listBackups(new ListBackupsOptions());
    }

    /** List the backups, newest first. */
    public BackupList listBackups(ListBackupsOptions options) {
        return json("GET", "/backups", new Query().add("instance", options.instance).add("destination", options.destination).add("schedule", options.schedule), null, new TypeReference<BackupList>() {});
    }

    /** Get a backup. */
    public Backup getBackup(String id) {
        return json("GET", "/backups/" + segment(id), new Query(), null, new TypeReference<Backup>() {});
    }

    /** Delete a backup for good, or cancel the one that has not ended. */
    public void deleteBackup(String id) {
        nothing("DELETE", "/backups/" + segment(id), new Query(), null);
    }

    /** Tell what deleteBackup would do, changing nothing. */
    public Plan planDeleteBackup(String id) {
        return json("DELETE", "/backups/" + segment(id), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /**
     * Give the data of a backup back.
     * <p>Without a name, they replace what the instance holds, and so do its settings. The
     * instance stops, its present data are saved for a week, and the backup is read to
     * its end before anything goes. When the instance is gone, or when a name says so,
     * the backup makes a new instance.
     * <p>With `export`, only the database of the instance is replaced, by the export of the
     * backup. It keeps its settings and goes on, perhaps in a newer version than the one
     * that was saved.
     * <p>With `file`, only this file or this directory goes back where it was. The instance
     * does not stop, and what it made since stays.
     */
    public Operation restoreBackup(String id, BackupRestore body) {
        return json("POST", "/backups/" + segment(id) + "/restore", new Query(), body, new TypeReference<Operation>() {});
    }

    /** Tell what restoreBackup would do, changing nothing. */
    public Plan planRestoreBackup(String id, BackupRestore body) {
        return json("POST", "/backups/" + segment(id) + "/restore", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Download the export of a backup.
     * <p>What the instance gave just before the backup, no longer encrypted. The answer is cut when the backup is damaged.
     */
    public byte[] downloadBackupExport(String id) {
        return bytes("GET", "/backups/" + segment(id) + "/export", new Query(), null);
    }

    /**
     * List a directory of a backup.
     * <p>Of a container only. The paths are those that it has. A backup made before
     * VirtualFleet kept the list of the files is `unread`: `POST` reads it to its end.
     */
    public BackupFiles listBackupFiles(String id) {
        return listBackupFiles(id, new ListBackupFilesOptions());
    }

    /**
     * List a directory of a backup.
     * <p>Of a container only. The paths are those that it has. A backup made before
     * VirtualFleet kept the list of the files is `unread`: `POST` reads it to its end.
     */
    public BackupFiles listBackupFiles(String id, ListBackupFilesOptions options) {
        return json("GET", "/backups/" + segment(id) + "/files", new Query().add("path", options.path), null, new TypeReference<BackupFiles>() {});
    }

    /**
     * Read a backup to its end, to know its files.
     * <p>It goes on in the background. A server that stops meanwhile forgets it.
     */
    public BackupFiles readBackupFiles(String id) {
        return json("POST", "/backups/" + segment(id) + "/files", new Query(), null, new TypeReference<BackupFiles>() {});
    }

    /**
     * Download a file of a backup, or a directory in a tar archive.
     * <p>No longer encrypted. The answer is cut when the backup is damaged.
     */
    public byte[] downloadBackupFile(String id) {
        return downloadBackupFile(id, new DownloadBackupFileOptions());
    }

    /**
     * Download a file of a backup, or a directory in a tar archive.
     * <p>No longer encrypted. The answer is cut when the backup is damaged.
     */
    public byte[] downloadBackupFile(String id, DownloadBackupFileOptions options) {
        return bytes("GET", "/backups/" + segment(id) + "/files/content", new Query().add("path", options.path), null);
    }

    /**
     * Read a backup again, to make sure that it is not damaged.
     * <p>In the background. `checked_at` and `error` then say what was found.
     */
    public Backup checkBackup(String id) {
        return json("POST", "/backups/" + segment(id) + "/check", new Query(), null, new TypeReference<Backup>() {});
    }

    /** List where the backups go. */
    public BackupDestinationList listBackupDestinations() {
        return json("GET", "/backup-destinations", new Query(), null, new TypeReference<BackupDestinationList>() {});
    }

    /**
     * Make a directory of the node or an S3 storage ready for the backups.
     * <p>A directory must exist, and may be where a NAS is mounted. A bucket must exist too:
     * VirtualFleet writes, reads, lists and deletes a small file there, and says what is
     * refused. It then leaves a file in either, and saves nothing if it does not find it
     * later: the disk is then not mounted. The backups that are already there come back in
     * the list.
     * <p>On a name that is already an S3 storage, this changes its address, its keys and its
     * limit. The new address must have the same backups.
     */
    public BackupDestination addBackupDestination(String name, BackupDestinationCreate body) {
        return json("PUT", "/backup-destinations/" + segment(name), new Query(), body, new TypeReference<BackupDestination>() {});
    }

    /** Forget a destination, and leave its files. */
    public void deleteBackupDestination(String name) {
        nothing("DELETE", "/backup-destinations/" + segment(name), new Query(), null);
    }

    /** Tell what deleteBackupDestination would do, changing nothing. */
    public Plan planDeleteBackupDestination(String name) {
        return json("DELETE", "/backup-destinations/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** Look for the backups that VirtualFleet does not know. */
    public BackupScan scanBackupDestination(String name) {
        return json("POST", "/backup-destinations/" + segment(name) + "/scan", new Query(), null, new TypeReference<BackupScan>() {});
    }

    /** List what makes backups at fixed times. */
    public BackupScheduleList listBackupSchedules() {
        return json("GET", "/backup-schedules", new Query(), null, new TypeReference<BackupScheduleList>() {});
    }

    /** Add a schedule, or replace the one of this name. */
    public BackupSchedule setBackupSchedule(String name, BackupScheduleChange body) {
        return json("PUT", "/backup-schedules/" + segment(name), new Query(), body, new TypeReference<BackupSchedule>() {});
    }

    /** Delete a schedule, and keep its backups. */
    public void deleteBackupSchedule(String name) {
        nothing("DELETE", "/backup-schedules/" + segment(name), new Query(), null);
    }

    /** Tell what deleteBackupSchedule would do, changing nothing. */
    public Plan planDeleteBackupSchedule(String name) {
        return json("DELETE", "/backup-schedules/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** Make the backups of a schedule now. */
    public void runBackupSchedule(String name) {
        nothing("POST", "/backup-schedules/" + segment(name) + "/run", new Query(), null);
    }

    /**
     * Get the key that opens the backups, to keep it elsewhere.
     * <p>Without it, nobody can read them once the node is lost. An API token cannot do this.
     */
    public BackupKey takeBackupKey() {
        return json("POST", "/backup-key", new Query(), null, new TypeReference<BackupKey>() {});
    }

    /**
     * Download the state of VirtualFleet.
     * <p>What VirtualFleet knows, its keys and its certificate, in a file that only the key of the
     * backups opens. `vfctl restore-state` puts it back. A file that was cut does not open.
     */
    public byte[] downloadState() {
        return bytes("GET", "/state", new Query(), null);
    }

    /** Save the state of VirtualFleet in a destination. */
    public Backup backUpState(StateBackupCreate body) {
        return json("POST", "/state", new Query(), body, new TypeReference<Backup>() {});
    }

    /** List the projects with their apps. */
    public ProjectList listProjects() {
        return json("GET", "/projects", new Query(), null, new TypeReference<ProjectList>() {});
    }

    /**
     * Create a project.
     * <p>A project gathers the apps that work together. Its instances are in the group
     * that has its name. With `vm`, they are all inside a VM of its own, named after
     * it.
     */
    public Project createProject(ProjectCreate body) {
        return json("POST", "/projects", new Query(), body, new TypeReference<Project>() {});
    }

    /** Describe one project. */
    public Project getProject(String name) {
        return json("GET", "/projects/" + segment(name), new Query(), null, new TypeReference<Project>() {});
    }

    /** Change the description or the rights of a project. */
    public Project changeProject(String name, ProjectChange body) {
        return json("PATCH", "/projects/" + segment(name), new Query(), body, new TypeReference<Project>() {});
    }

    /** Delete a project that has no app, with its VM. */
    public void deleteProject(String name) {
        nothing("DELETE", "/projects/" + segment(name), new Query(), null);
    }

    /**
     * Deploy a repository.
     * <p>Records an app, then builds the last commit of its branch from its Dockerfile
     * and puts it online, in a container that has the name of the app. With
     * `compose`, each service of the file has its container, named after the app and
     * the service, and they share a network of their own. With `script`, each version
     * has a VM of its own, which the script sets up as root.
     */
    public App createApp(String name, AppCreate body) {
        return json("POST", "/projects/" + segment(name) + "/apps", new Query(), body, new TypeReference<App>() {});
    }

    /**
     * Install an app of the catalog.
     * <p>Records an app that needs no repository, with new passwords, and puts it
     * online. Each of its services has its container, like with a file of Compose.
     * `getAppAccess` gives the passwords.
     */
    public App installApp(String name, Installation body) {
        return json("POST", "/projects/" + segment(name) + "/installations", new Query(), body, new TypeReference<App>() {});
    }

    /**
     * List the apps that can be installed.
     * <p>They come with VirtualFleet, and so do their new versions.
     */
    public Catalog listCatalog() {
        return json("GET", "/catalog", new Query(), null, new TypeReference<Catalog>() {});
    }

    /**
     * List where the alerts are told.
     * <p>Their secrets never come out.
     */
    public ChannelList listChannels() {
        return json("GET", "/channels", new Query(), null, new TypeReference<ChannelList>() {});
    }

    /**
     * Tell the alerts by e-mail, on Discord or to a webhook.
     * <p>It replaces the channel that has this name. When what it takes to reach it
     * changes, VirtualFleet sends a test message first, and keeps nothing if that fails.
     * A secret that is absent keeps its value.
     * <p>A webhook receives a `POST` with JSON: `node`, `sent_at`, `test`, `language`,
     * `link` to the web interface if it has a domain, and `alerts`, each with its
     * `id`, its `event` (`opened` or `ended`), its `kind`, a `title`, a `text`,
     * `since`, `at` and `details`. A message may come twice.
     */
    public Channel setChannel(String name, ChannelChange body) {
        return json("PUT", "/channels/" + segment(name), new Query(), body, new TypeReference<Channel>() {});
    }

    /** Forget a channel. */
    public void deleteChannel(String name) {
        nothing("DELETE", "/channels/" + segment(name), new Query(), null);
    }

    /** Tell what deleteChannel would do, changing nothing. */
    public Plan planDeleteChannel(String name) {
        return json("DELETE", "/channels/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** Send a test message now. */
    public void testChannel(String name) {
        nothing("POST", "/channels/" + segment(name) + "/test", new Query(), null);
    }

    /**
     * List the accesses to the forges.
     * <p>Their secrets never come out.
     */
    public ForgeList listForges() {
        return json("GET", "/forges", new Query(), null, new TypeReference<ForgeList>() {});
    }

    /**
     * Give a token that reads the repositories of a forge.
     * <p>VirtualFleet tries the token first, and keeps nothing if that fails. It replaces the
     * one of the access that has this name. Reading is enough: `read:repository` for
     * Gitea, `read_api` and `read_repository` for GitLab, the contents of the
     * repositories for GitHub.
     */
    public Forge setForge(String name, ForgeChange body) {
        return json("PUT", "/forges/" + segment(name), new Query(), body, new TypeReference<Forge>() {});
    }

    /** Forget an access that no app uses. */
    public void deleteForge(String name) {
        nothing("DELETE", "/forges/" + segment(name), new Query(), null);
    }

    /** Tell what deleteForge would do, changing nothing. */
    public Plan planDeleteForge(String name) {
        return json("DELETE", "/forges/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** List the repositories that an access opens. */
    public RepositoryList listRepositories(String name) {
        return listRepositories(name, new ListRepositoriesOptions());
    }

    /** List the repositories that an access opens. */
    public RepositoryList listRepositories(String name, ListRepositoriesOptions options) {
        return json("GET", "/forges/" + segment(name) + "/repositories", new Query().add("search", options.search), null, new TypeReference<RepositoryList>() {});
    }

    /**
     * List the accesses to the DNS providers.
     * <p>Their keys never come out.
     */
    public DnsAccessList listDNSAccesses() {
        return json("GET", "/dns-accesses", new Query(), null, new TypeReference<DnsAccessList>() {});
    }

    /**
     * Give the keys that open domains at a DNS provider.
     * <p>VirtualFleet tries the keys first, and keeps nothing if that fails. They replace
     * those of the access that has this name, and must then open the domains that
     * it already manages. At OVH, GET, POST, PUT and DELETE on
     * `/domain/zone/example.org/*` are enough, for each domain. At Cloudflare, a
     * token with Zone Read and DNS Edit on each domain is. The keys of GoDaddy,
     * Hostinger, IONOS, Infomaniak and DigitalOcean open every domain of the
     * account.
     */
    public DnsAccess setDNSAccess(String name, DnsAccessChange body) {
        return json("PUT", "/dns-accesses/" + segment(name), new Query(), body, new TypeReference<DnsAccess>() {});
    }

    /** Forget an access that no domain uses. */
    public void deleteDNSAccess(String name) {
        nothing("DELETE", "/dns-accesses/" + segment(name), new Query(), null);
    }

    /** Tell what deleteDNSAccess would do, changing nothing. */
    public Plan planDeleteDNSAccess(String name) {
        return json("DELETE", "/dns-accesses/" + segment(name), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** Ask the provider for the domains that an access opens. */
    public OpenedDomainList listOpenedDomains(String name) {
        return json("GET", "/dns-accesses/" + segment(name) + "/domains", new Query(), null, new TypeReference<OpenedDomainList>() {});
    }

    /** List the domains that VirtualFleet manages. */
    public DomainList listDomains() {
        return json("GET", "/domains", new Query(), null, new TypeReference<DomainList>() {});
    }

    /**
     * Let VirtualFleet manage a domain, or change how.
     * <p>VirtualFleet only touches the records that it makes. It first checks that the access
     * can write there, and that the Internet asks the servers of this provider.
     */
    public Domain setDomain(String domain, DomainChange body) {
        return json("PUT", "/domains/" + segment(domain), new Query(), body, new TypeReference<Domain>() {});
    }

    /**
     * Stop managing a domain.
     * <p>The domain stays at its provider.
     */
    public void deleteDomain(String domain) {
        deleteDomain(domain, new DeleteDomainOptions());
    }

    /**
     * Stop managing a domain.
     * <p>The domain stays at its provider.
     */
    public void deleteDomain(String domain, DeleteDomainOptions options) {
        nothing("DELETE", "/domains/" + segment(domain), new Query().add("forget", options.forget), null);
    }

    /** Tell what deleteDomain would do, changing nothing. */
    public Plan planDeleteDomain(String domain) {
        return planDeleteDomain(domain, new DeleteDomainOptions());
    }

    /** Tell what deleteDomain would do, changing nothing. */
    public Plan planDeleteDomain(String domain, DeleteDomainOptions options) {
        return json("DELETE", "/domains/" + segment(domain), new Query().add("dry_run", true).add("forget", options.forget), null, new TypeReference<Plan>() {});
    }

    /** List the names that VirtualFleet makes lead somewhere. */
    public SubdomainList listSubdomains() {
        return json("GET", "/subdomains", new Query(), null, new TypeReference<SubdomainList>() {});
    }

    /**
     * Create a subdomain, or change where it leads.
     * <p>A name that already has records that VirtualFleet did not make is refused. The answer
     * comes when the provider has the records, or after a few seconds.
     */
    public Subdomain setSubdomain(String host, SubdomainChange body) {
        return json("PUT", "/subdomains/" + segment(host), new Query(), body, new TypeReference<Subdomain>() {});
    }

    /** Tell what setSubdomain would do, changing nothing. */
    public Plan planSetSubdomain(String host, SubdomainChange body) {
        return json("PUT", "/subdomains/" + segment(host), new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Delete a subdomain that someone asked for.
     * <p>If an entrypoint needs it, it leads where its domain does instead.
     */
    public void deleteSubdomain(String host) {
        nothing("DELETE", "/subdomains/" + segment(host), new Query(), null);
    }

    /** Tell what deleteSubdomain would do, changing nothing. */
    public Plan planDeleteSubdomain(String host) {
        return json("DELETE", "/subdomains/" + segment(host), new Query().add("dry_run", true), null, new TypeReference<Plan>() {});
    }

    /** Put back what was changed at the provider, or try again what failed. */
    public Subdomain repairSubdomain(String host) {
        return json("POST", "/subdomains/" + segment(host) + "/repair", new Query(), null, new TypeReference<Subdomain>() {});
    }

    /**
     * Prepare the creation of a GitHub App.
     * <p>The browser then sends the manifest to GitHub, in a form. GitHub sends it back
     * to the page, with a code. The App only reads the repositories that the user
     * chooses, with tokens of one hour.
     */
    public GithubAppManifest registerGithubApp(GithubAppCreate body) {
        return json("POST", "/github-apps", new Query(), body, new TypeReference<GithubAppManifest>() {});
    }

    /** Keep the GitHub App that was just created. */
    public Forge finishGithubApp(GithubAppFinish body) {
        return json("POST", "/github-apps/finish", new Query(), body, new TypeReference<Forge>() {});
    }

    /** List the branches and the tags of a repository. */
    public RepositoryRefs checkRepository(RepositoryCheck body) {
        return json("POST", "/repositories/check", new Query(), body, new TypeReference<RepositoryRefs>() {});
    }

    /**
     * Read what a repository offers to deploy.
     * <p>Clones the branch, and says which Dockerfiles, files of Compose and scripts for a
     * VM it has, with what each script asks for in its first comments. One
     * of the files is read: its services, the variables that it waits for, the rights
     * that it asks for, and what VirtualFleet would do in its own way. Nothing is built.
     */
    public Outline outlineRepository(OutlineRequest body) {
        return json("POST", "/repositories/outline", new Query(), body, new TypeReference<Outline>() {});
    }

    /** Describe one app. */
    public App getApp(String name) {
        return json("GET", "/apps/" + segment(name), new Query(), null, new TypeReference<App>() {});
    }

    /**
     * Change how an app is built.
     * <p>Counts from the next version. The settings of its container and its entrypoint
     * are changed where they are.
     */
    public App changeApp(String name, AppChange body) {
        return json("PATCH", "/apps/" + segment(name), new Query(), body, new TypeReference<App>() {});
    }

    /**
     * Delete an app with its container, its versions and their logs.
     * <p>Gives null when there was nothing to do.
     */
    public Operation deleteApp(String name) {
        return deleteApp(name, new DeleteAppOptions());
    }

    /**
     * Delete an app with its container, its versions and their logs.
     * <p>Gives null when there was nothing to do.
     */
    public Operation deleteApp(String name, DeleteAppOptions options) {
        return json("DELETE", "/apps/" + segment(name), new Query().add("keep_volumes", options.keepVolumes), null, new TypeReference<Operation>() {});
    }

    /** Tell what deleteApp would do, changing nothing. */
    public Plan planDeleteApp(String name) {
        return planDeleteApp(name, new DeleteAppOptions());
    }

    /** Tell what deleteApp would do, changing nothing. */
    public Plan planDeleteApp(String name, DeleteAppOptions options) {
        return json("DELETE", "/apps/" + segment(name), new Query().add("dry_run", true).add("keep_volumes", options.keepVolumes), null, new TypeReference<Plan>() {});
    }

    /**
     * Give the address for a webhook.
     * <p>VirtualFleet looks at the repositories every minute. A webhook makes it look at once,
     * if the forge can reach this server.
     */
    public Hook getHook(String name) {
        return json("GET", "/apps/" + segment(name) + "/hook", new Query(), null, new TypeReference<Hook>() {});
    }

    /**
     * Build a new version of an app and put it online.
     * <p>One version is built at a time on the node. The new one takes the place of
     * the one that waits, if any. The version online stays until this one is ready.
     */
    public Release deployApp(String name, Deployment body) {
        return json("POST", "/apps/" + segment(name) + "/deploy", new Query(), body, new TypeReference<Release>() {});
    }

    /**
     * Give an app what its Dockerfile now asks for, or not.
     * <p>Accepts and ignores some of the `suggestions` of an app. When at least one is
     * accepted, the version that asked for it is deployed again: the container gets
     * its variables and its volumes with it, and the entrypoints follow the port.
     * What is not in the request stays suggested.
     */
    public App answerSuggestions(String name, SuggestionAnswers body) {
        return json("POST", "/apps/" + segment(name) + "/suggestions", new Query(), body, new TypeReference<App>() {});
    }

    /** Say how an app shows its pull requests, and which ones it shows. */
    public Previews getPreviews(String name) {
        return json("GET", "/apps/" + segment(name) + "/previews", new Query(), null, new TypeReference<Previews>() {});
    }

    /**
     * Change how an app shows its pull requests.
     * <p>Each open pull request then has a copy of the app at an address of its own,
     * which follows its commits and goes away with it. `triggers` says what else has one:
     * the branches or the newest tag that match a pattern. A preview has none of the variables or
     * the secrets of the app, and none of its data unless `databases` asks for a copy. To turn the previews off, or to change
     * their domain, deletes those that exist, with their volumes.
     */
    public Previews changePreviews(String name, PreviewsChange body) {
        return json("PATCH", "/apps/" + segment(name) + "/previews", new Query(), body, new TypeReference<Previews>() {});
    }

    /**
     * Make the preview of a branch, of a tag or of a commit.
     * <p>Whatever the triggers say. It follows its branch, if it is one, and stays until
     * someone deletes it, or for `days` without a commit. An operator can only ask for
     * a commit that a branch, a tag or the app has: the forges also give those of the
     * strangers.
     */
    public Previews createPreview(String name, PreviewStart body) {
        return json("POST", "/apps/" + segment(name) + "/previews", new Query(), body, new TypeReference<Previews>() {});
    }

    /** Deploy a preview again, or make the one of a pull request. */
    public Previews startPreview(String name, String preview) {
        return startPreview(name, preview, new StartPreviewOptions());
    }

    /** Deploy a preview again, or make the one of a pull request. */
    public Previews startPreview(String name, String preview, StartPreviewOptions options) {
        return json("POST", "/apps/" + segment(name) + "/previews/" + segment(preview), new Query().add("fresh", options.fresh), null, new TypeReference<Previews>() {});
    }

    /**
     * Delete a preview, with its volumes.
     * <p>The next commit brings it back, unless someone had asked for it by hand.
     */
    public void deletePreview(String name, String preview) {
        nothing("DELETE", "/apps/" + segment(name) + "/previews/" + segment(preview), new Query(), null);
    }

    /**
     * Give the password of the previews.
     * <p>It opens all the previews of the project, and nothing else.
     */
    public PreviewsPassword getPreviewsPassword(String name) {
        return json("GET", "/apps/" + segment(name) + "/previews-password", new Query(), null, new TypeReference<PreviewsPassword>() {});
    }

    /**
     * Change the password of the previews.
     * <p>Those who had opened a preview must give the new one.
     */
    public PreviewsPassword setPreviewsPassword(String name, PreviewsPassword body) {
        return json("PUT", "/apps/" + segment(name) + "/previews-password", new Query(), body, new TypeReference<PreviewsPassword>() {});
    }

    /**
     * Go to a new version of an app of the catalog.
     * <p>Makes a backup of what holds its data first, which stays for 30 days. When it
     * fails, nothing changes.
     */
    public Release updateApp(String name, AppUpdateStart body) {
        return json("POST", "/apps/" + segment(name) + "/update", new Query(), body, new TypeReference<Release>() {});
    }

    /**
     * Give the passwords of an app of the catalog.
     * <p>For the administrators, and written in the audit log.
     */
    public AppAccess getAppAccess(String name) {
        return json("GET", "/apps/" + segment(name) + "/access", new Query(), null, new TypeReference<AppAccess>() {});
    }

    /**
     * List the users of a database of the catalog, and its roles.
     * <p>For a PostgreSQL or a MariaDB of the catalog, which must be running. The database
     * is asked each time: whoever was added by hand is there too.
     */
    public DatabaseUsers listDatabaseUsers(String name) {
        return json("GET", "/apps/" + segment(name) + "/database/users", new Query(), null, new TypeReference<DatabaseUsers>() {});
    }

    /**
     * Add a user to a database.
     * <p>VirtualFleet makes its password, and keeps it in a secret of the project, which
     * `secret` names. An app takes it with the `user` of its link.
     */
    public DatabaseUser createDatabaseUser(String name, DatabaseUserCreate body) {
        return json("POST", "/apps/" + segment(name) + "/database/users", new Query(), body, new TypeReference<DatabaseUser>() {});
    }

    /**
     * Change what a user of a database may do, or disable it.
     * <p>A user that is disabled keeps its rights and its password, and its connections are
     * cut. The main user and those of the database itself cannot change.
     */
    public DatabaseUser changeDatabaseUser(String name, String user, DatabaseUserChange body) {
        return json("PATCH", "/apps/" + segment(name) + "/database/users/" + segment(user), new Query(), body, new TypeReference<DatabaseUser>() {});
    }

    /**
     * Delete a user of a database, with its secret.
     * <p>Refused while an app uses it. Its connections are cut.
     */
    public void deleteDatabaseUser(String name, String user) {
        deleteDatabaseUser(name, user, new DeleteDatabaseUserOptions());
    }

    /**
     * Delete a user of a database, with its secret.
     * <p>Refused while an app uses it. Its connections are cut.
     */
    public void deleteDatabaseUser(String name, String user, DeleteDatabaseUserOptions options) {
        nothing("DELETE", "/apps/" + segment(name) + "/database/users/" + segment(user), new Query().add("give_to", options.giveTo), null);
    }

    /**
     * Give a new password to a user of a database.
     * <p>The former one stops working at once for new connections. The secret of the project
     * has the new one, and `relaunchSecret` gives it to the apps that use it.
     */
    public DatabaseUser renewDatabasePassword(String name, String user) {
        return json("POST", "/apps/" + segment(name) + "/database/users/" + segment(user) + "/password", new Query(), null, new TypeReference<DatabaseUser>() {});
    }

    /** Add a role to a database, which gives its rights to several users. */
    public DatabaseUser createDatabaseRole(String name, DatabaseRoleCreate body) {
        return json("POST", "/apps/" + segment(name) + "/database/roles", new Query(), body, new TypeReference<DatabaseUser>() {});
    }

    /** Change what the users of a role may do. */
    public DatabaseUser changeDatabaseRole(String name, String user, DatabaseRoleChange body) {
        return json("PATCH", "/apps/" + segment(name) + "/database/roles/" + segment(user), new Query(), body, new TypeReference<DatabaseUser>() {});
    }

    /**
     * Delete a role of a database.
     * <p>Its users stay, without what it gave them.
     */
    public void deleteDatabaseRole(String name, String user) {
        deleteDatabaseRole(name, user, new DeleteDatabaseRoleOptions());
    }

    /**
     * Delete a role of a database.
     * <p>Its users stay, without what it gave them.
     */
    public void deleteDatabaseRole(String name, String user, DeleteDatabaseRoleOptions options) {
        nothing("DELETE", "/apps/" + segment(name) + "/database/roles/" + segment(user), new Query().add("give_to", options.giveTo), null);
    }

    /** List the versions of an app. */
    public ReleaseList listReleases(String name) {
        return json("GET", "/apps/" + segment(name) + "/releases", new Query(), null, new TypeReference<ReleaseList>() {});
    }

    /**
     * Put an earlier version back online.
     * <p>Makes a new version from the image of the earlier one, which is only built
     * again if it is gone. The settings of the container stay as they are today,
     * and so does its data.
     */
    public Release restoreRelease(String name, long number) {
        return json("POST", "/apps/" + segment(name) + "/releases/" + segment(number) + "/restore", new Query(), null, new TypeReference<Release>() {});
    }

    /** Give up a version that waits or that is being built. */
    public Release cancelRelease(String name, long number) {
        return json("POST", "/apps/" + segment(name) + "/releases/" + segment(number) + "/cancel", new Query(), null, new TypeReference<Release>() {});
    }

    /**
     * Read the log of a version.
     * <p>Holds the clone, the build and what happened when it went online. The secrets
     * of the build are hidden. With `follow`, answers with a server-sent event
     * stream: each `log` event holds a LogLine, and an `end` event comes once
     * nothing more will. The id of an event is the time of its line, for
     * `Last-Event-ID`.
     */
    public LogList getReleaseLog(String name, long number) {
        return json("GET", "/apps/" + segment(name) + "/releases/" + segment(number) + "/log", new Query(), null, new TypeReference<LogList>() {});
    }

    /** Read the same lines as getReleaseLog, then the next ones as they come. */
    public Events<LogLine> followReleaseLog(String name, long number) {
        return stream("GET", "/apps/" + segment(name) + "/releases/" + segment(number) + "/log", new Query().add("follow", true), null, new TypeReference<LogLine>() {});
    }

    /**
     * Ask which images have a newer version.
     * <p>Downloads nothing. The registries learn which images the node has.
     */
    public StoredImageList checkImages() {
        return json("POST", "/stored-images/check", new Query(), null, new TypeReference<StoredImageList>() {});
    }

    /**
     * Suggest images for a new instance.
     * <p>For a container, searches Docker Hub: `ng` finds nginx, and `nginx:` its
     * latest tags. What is typed is sent to Docker Hub. An image of another
     * registry gives no suggestion, but can still be used.
     * For a VM, filters the catalog of the server.
     */
    public ImageList listImages(ListImagesOptions options) {
        return json("GET", "/images", new Query().add("type", options.type).add("q", options.q), null, new TypeReference<ImageList>() {});
    }

    /**
     * List what deserves a look.
     * <p>An alert ends by itself, once its cause is gone. The alerts that were
     * seen come last.
     */
    public AlertList listAlerts() {
        return json("GET", "/alerts", new Query(), null, new TypeReference<AlertList>() {});
    }

    /**
     * Tell that an alert is known.
     * <p>It is shown again if the problem changes, or comes back after it ended.
     */
    public Alert hideAlert(String id) {
        return json("PUT", "/alerts/" + segment(id) + "/seen", new Query(), null, new TypeReference<Alert>() {});
    }

    /** Show an alert again. */
    public Alert showAlert(String id) {
        return json("DELETE", "/alerts/" + segment(id) + "/seen", new Query(), null, new TypeReference<Alert>() {});
    }

    /** Tell what the alerts watch and how long the load is remembered. */
    public Settings getSettings() {
        return json("GET", "/settings", new Query(), null, new TypeReference<Settings>() {});
    }

    /**
     * Change some settings.
     * <p>A shorter history erases at once the measures that are older.
     */
    public Settings changeSettings(SettingsChange body) {
        return json("PATCH", "/settings", new Query(), body, new TypeReference<Settings>() {});
    }

    /**
     * Tell what the node is exposed to, and what should be corrected.
     * <p>It looks at the ports that programs listen on, at the firewalls and at the
     * settings of VirtualFleet, and changes nothing. From where a port can be reached is
     * deduced from the node: a router or the firewall of a provider may refuse
     * before it, or send it ports.
     */
    public Security getSecurity() {
        return json("GET", "/security", new Query(), null, new TypeReference<Security>() {});
    }

    /**
     * Live with a point that should be corrected.
     * <p>It comes back among the others once its situation changes.
     */
    public SecurityPoint acceptRisk(String id, AcceptRiskBody body) {
        return json("PUT", "/security/points/" + segment(id) + "/acceptance", new Query(), body, new TypeReference<SecurityPoint>() {});
    }

    /** Put a point back among those to correct. */
    public SecurityPoint reopenRisk(String id) {
        return json("DELETE", "/security/points/" + segment(id) + "/acceptance", new Query(), null, new TypeReference<SecurityPoint>() {});
    }

    /**
     * Tell which version runs, and whether a newer one was published.
     * <p>It says what the last look found, and asks nobody.
     */
    public Updates getUpdates() {
        return json("GET", "/updates", new Query(), null, new TypeReference<Updates>() {});
    }

    /**
     * Look for a new version now.
     * <p>The node reads the public list of the versions on `apt.virtualfleet.fr`, and
     * sends nothing about itself. It works even without the daily look. When the list
     * cannot be read, `error` says why. Nothing is installed.
     */
    public Updates checkUpdates() {
        return json("POST", "/updates/check", new Query(), null, new TypeReference<Updates>() {});
    }

    /**
     * Install the last version that was published.
     * <p>For an administrator who is logged in with their account: neither an API token nor
     * the script of a routine can. They give their password again, and a code if their
     * account has the double authentication. The node takes the version from
     * `apt.virtualfleet.fr` only, then the server starts again: it does not answer for a
     * while, and `attempt` in `GET /updates` says how it goes. When the new version does
     * not answer after 5 minutes, the node goes back to the old one.
     * <p>It is refused while something works that a restart would interrupt: `busy` in the
     * details of the error says what. During an update, every other change is refused.
     */
    public Updates installUpdate(UpdateInstall body) {
        return json("POST", "/updates/install", new Query(), body, new TypeReference<Updates>() {});
    }

    /** Tell what installUpdate would do, changing nothing. */
    public Plan planInstallUpdate(UpdateInstall body) {
        return json("POST", "/updates/install", new Query().add("dry_run", true), body, new TypeReference<Plan>() {});
    }

    /**
     * Tell what this node sends to the project.
     * <p>Nothing leaves without the agreement of an administrator. `report` is exactly what
     * the weekly statistics would hold now, and `problem` shows what an error looks like.
     */
    public Sharing getSharing() {
        return json("GET", "/sharing", new Query(), null, new TypeReference<Sharing>() {});
    }

    /** Agree to send the statistics or the errors, or stop. */
    public Sharing changeSharing(SharingChange body) {
        return json("PATCH", "/sharing", new Query(), body, new TypeReference<Sharing>() {});
    }

    /**
     * Prepare a report about a problem.
     * <p>It holds the last lines of the log of VirtualFleet, and its last crash. The
     * addresses, the names and the secrets that are recognized are hidden. Read it before
     * you send it: nothing can find them all. Nothing leaves the node.
     */
    public ReportDraft draftReport() {
        return json("GET", "/report", new Query(), null, new TypeReference<ReportDraft>() {});
    }

    /** Send a report about a problem to the project. */
    public void sendReport(Report body) {
        nothing("POST", "/report", new Query(), body);
    }

    /**
     * Follow changes as they happen.
     * <p>A server-sent event stream. Each `data` line holds an Event. Nothing is
     * replayed: list the instances after connecting.
     */
    public Events<Event> streamEvents() {
        return stream("GET", "/events", new Query(), null, new TypeReference<Event>() {});
    }
}
