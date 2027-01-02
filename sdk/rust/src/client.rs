// Written by "make generate" from api/openapi.yaml. Do not edit.
#![allow(clippy::doc_lazy_continuation)]

use crate::core::{segment, Client, Error, Events, Query};
use crate::types::*;

impl Client {
    /// Tell what the login page needs.
    pub fn get_access(&self) -> Result<Access, Error> {
        self.json("GET", "/access", Query::new(), None::<&()>)
    }

    /// Tell who the caller is, and what they may do.
    pub fn get_session(&self) -> Result<Session, Error> {
        self.json("GET", "/session", Query::new(), None::<&()>)
    }

    /// List the accounts.
    pub fn list_accounts(&self) -> Result<AccountList, Error> {
        self.json("GET", "/accounts", Query::new(), None::<&()>)
    }

    /// Invite someone.
    ///
    /// The person chooses their password themselves, with the invitation.
    pub fn create_account(&self, body: &AccountCreate) -> Result<Invitation, Error> {
        self.json("POST", "/accounts", Query::new(), Some(body))
    }

    /// Tell what createAccount would do, changing nothing.
    pub fn plan_create_account(&self, body: &AccountCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/accounts", query, Some(body))
    }

    /// Change the role of an account.
    ///
    /// It applies at once, even to the consoles that are open.
    pub fn change_account(&self, name: &str, body: &AccountChange) -> Result<Account, Error> {
        self.json("PATCH", &format!("/accounts/{}", segment(name)), Query::new(), Some(body))
    }

    /// Tell what changeAccount would do, changing nothing.
    pub fn plan_change_account(&self, name: &str, body: &AccountChange) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("PATCH", &format!("/accounts/{}", segment(name)), query, Some(body))
    }

    /// Remove an account, its sessions and its API tokens.
    pub fn delete_account(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/accounts/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteAccount would do, changing nothing.
    pub fn plan_delete_account(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/accounts/{}", segment(name)), query, None::<&()>)
    }

    /// Give an account a new invitation.
    ///
    /// For an invitation that expired, a forgotten password or a lost phone.
    /// The account works as before until the invitation is accepted.
    pub fn invite_again(&self, name: &str) -> Result<Invitation, Error> {
        self.json("POST", &format!("/accounts/{}/invitation", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what inviteAgain would do, changing nothing.
    pub fn plan_invite_again(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", &format!("/accounts/{}/invitation", segment(name)), query, None::<&()>)
    }

    /// List the API tokens.
    pub fn list_tokens(&self) -> Result<TokenList, Error> {
        self.json("GET", "/tokens", Query::new(), None::<&()>)
    }

    /// Create an API token.
    ///
    /// It belongs to the account that creates it: it never has more rights than
    /// this account, and goes away with it.
    pub fn create_token(&self, body: &TokenCreate) -> Result<TokenCreated, Error> {
        self.json("POST", "/tokens", Query::new(), Some(body))
    }

    /// Tell what createToken would do, changing nothing.
    pub fn plan_create_token(&self, body: &TokenCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/tokens", query, Some(body))
    }

    /// Revoke an API token.
    ///
    /// It stops working at once, even for the streams that are open.
    pub fn delete_token(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/tokens/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteToken would do, changing nothing.
    pub fn plan_delete_token(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/tokens/{}", segment(name)), query, None::<&()>)
    }

    /// List what the AI agents ask for.
    ///
    /// An agent only sees what it asked for itself, and needs no role for it. Who
    /// is not an agent must be an administrator. What ended is kept for 30 days.
    pub fn list_approvals(&self, options: &ListApprovalsOptions) -> Result<ApprovalList, Error> {
        let mut query = Query::new();
        query.add("status", options.status.as_ref());
        self.json("GET", "/approvals", query, None::<&()>)
    }

    /// Show what an AI agent asks for.
    pub fn get_approval(&self, id: &str, options: &GetApprovalOptions) -> Result<Approval, Error> {
        let mut query = Query::new();
        query.add("wait", options.wait.as_ref());
        self.json("GET", &format!("/approvals/{}", segment(id)), query, None::<&()>)
    }

    /// Let an AI agent do what it asks for.
    ///
    /// It is done at once, one time, in the name of the agent. `status` says how it
    /// went: `outdated` when the plan is no longer the one that was shown, and then
    /// nothing was done. Only for a person: no token can do it.
    pub fn accept_approval(&self, id: &str) -> Result<Approval, Error> {
        self.json("POST", &format!("/approvals/{}/accept", segment(id)), Query::new(), None::<&()>)
    }

    /// Refuse what an AI agent asks for.
    pub fn refuse_approval(&self, id: &str, body: Option<&ApprovalRefusal>) -> Result<Approval, Error> {
        self.json("POST", &format!("/approvals/{}/refuse", segment(id)), Query::new(), body)
    }

    /// Tell who did what.
    ///
    /// Every request that changes something, every console, every login, and
    /// every request that a role does not allow. Entries are never modified, and
    /// are kept for a year.
    pub fn list_audit(&self, options: &ListAuditOptions) -> Result<AuditList, Error> {
        let mut query = Query::new();
        query.add("q", options.q.as_ref());
        for item in &options.action {
            query.add("action", Some(item));
        }
        query.add("actor", options.actor.as_ref());
        query.add("actor_kind", options.actor_kind.as_ref());
        query.add("result", options.result.as_ref());
        query.add("before", options.before.as_ref());
        query.add("limit", options.limit.as_ref());
        self.json("GET", "/audit", query, None::<&()>)
    }

    /// Describe the node and its engines.
    pub fn get_node(&self) -> Result<Node, Error> {
        self.json("GET", "/node", Query::new(), None::<&()>)
    }

    /// Tell what the node and its instances use now.
    ///
    /// The load is measured every 15 seconds. This gives the latest measure.
    pub fn get_load(&self) -> Result<Load, Error> {
        self.json("GET", "/load", Query::new(), None::<&()>)
    }

    /// Tell what the node used.
    pub fn get_node_history(&self, options: &GetNodeHistoryOptions) -> Result<History, Error> {
        let mut query = Query::new();
        query.add("period", options.period.as_ref());
        query.add("until", options.until.as_ref());
        self.json("GET", "/node/history", query, None::<&()>)
    }

    /// Tell how a storage filled up.
    pub fn get_storage_history(&self, options: &GetStorageHistoryOptions) -> Result<History, Error> {
        let mut query = Query::new();
        query.add("name", Some(&options.name));
        query.add("period", options.period.as_ref());
        query.add("until", options.until.as_ref());
        self.json("GET", "/storage/history", query, None::<&()>)
    }

    /// List instances, managed or not.
    pub fn list_instances(&self, options: &ListInstancesOptions) -> Result<InstanceList, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        query.add("group", options.group.as_ref());
        query.add("ownership", options.ownership.as_ref());
        self.json("GET", "/instances", query, None::<&()>)
    }

    /// Create an instance and start it.
    pub fn create_instance(&self, body: &InstanceCreate) -> Result<Operation, Error> {
        self.json("POST", "/instances", Query::new(), Some(body))
    }

    /// Tell what createInstance would do, changing nothing.
    pub fn plan_create_instance(&self, body: &InstanceCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/instances", query, Some(body))
    }

    /// Describe one instance.
    pub fn get_instance(&self, name: &str, options: &GetInstanceOptions) -> Result<InstanceDetail, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        self.json("GET", &format!("/instances/{}", segment(name)), query, None::<&()>)
    }

    /// Delete a managed instance.
    pub fn delete_instance(&self, name: &str, options: &DeleteInstanceOptions) -> Result<Operation, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        query.add("keep_volumes", options.keep_volumes.as_ref());
        query.add("forget", options.forget.as_ref());
        self.json("DELETE", &format!("/instances/{}", segment(name)), query, None::<&()>)
    }

    /// Tell what deleteInstance would do, changing nothing.
    pub fn plan_delete_instance(&self, name: &str, options: &DeleteInstanceOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        query.add("keep_volumes", options.keep_volumes.as_ref());
        query.add("forget", options.forget.as_ref());
        self.json("DELETE", &format!("/instances/{}", segment(name)), query, None::<&()>)
    }

    /// Change the settings of a managed instance.
    pub fn change_instance(&self, name: &str, body: &InstanceChange, options: &ChangeInstanceOptions) -> Result<Operation, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        query.add("restart", options.restart.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("PATCH", &format!("/instances/{}", segment(name)), query, Some(body))
    }

    /// Tell what changeInstance would do, changing nothing.
    pub fn plan_change_instance(&self, name: &str, body: &InstanceChange, options: &ChangeInstanceOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        query.add("restart", options.restart.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("PATCH", &format!("/instances/{}", segment(name)), query, Some(body))
    }

    /// Create an independent copy of a stopped instance, and start it.
    pub fn clone_instance(&self, name: &str, body: &InstanceClone, options: &CloneInstanceOptions) -> Result<Operation, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        self.json("POST", &format!("/instances/{}/clone", segment(name)), query, Some(body))
    }

    /// Tell what cloneInstance would do, changing nothing.
    pub fn plan_clone_instance(&self, name: &str, body: &InstanceClone, options: &CloneInstanceOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        self.json("POST", &format!("/instances/{}/clone", segment(name)), query, Some(body))
    }

    /// Accept what changed outside VirtualFleet, or restore what was asked.
    pub fn resolve_drift(&self, name: &str, body: &DriftChoice, options: &ResolveDriftOptions) -> Result<Option<Operation>, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        self.maybe("POST", &format!("/instances/{}/drift", segment(name)), query, Some(body))
    }

    /// Tell what resolveDrift would do, changing nothing.
    pub fn plan_resolve_drift(&self, name: &str, body: &DriftChoice, options: &ResolveDriftOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        self.json("POST", &format!("/instances/{}/drift", segment(name)), query, Some(body))
    }

    /// Start a managed instance.
    pub fn start_instance(&self, name: &str, options: &StartInstanceOptions) -> Result<Operation, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        self.json("POST", &format!("/instances/{}/start", segment(name)), query, None::<&()>)
    }

    /// Tell what startInstance would do, changing nothing.
    pub fn plan_start_instance(&self, name: &str, options: &StartInstanceOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        self.json("POST", &format!("/instances/{}/start", segment(name)), query, None::<&()>)
    }

    /// Stop a managed instance, by force after a delay.
    pub fn stop_instance(&self, name: &str, options: &StopInstanceOptions) -> Result<Operation, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/instances/{}/stop", segment(name)), query, None::<&()>)
    }

    /// Tell what stopInstance would do, changing nothing.
    pub fn plan_stop_instance(&self, name: &str, options: &StopInstanceOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/instances/{}/stop", segment(name)), query, None::<&()>)
    }

    /// Stop then start a managed instance.
    pub fn restart_instance(&self, name: &str, options: &RestartInstanceOptions) -> Result<Operation, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/instances/{}/restart", segment(name)), query, None::<&()>)
    }

    /// Tell what restartInstance would do, changing nothing.
    pub fn plan_restart_instance(&self, name: &str, options: &RestartInstanceOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/instances/{}/restart", segment(name)), query, None::<&()>)
    }

    /// Give the script that prepares a VM to run instances.
    ///
    /// A VM created with `inside` does this by itself on its first boot. One that
    /// got it later must run the script once, as root. It installs the engines
    /// that are missing, and gives this node alone access to them, without the
    /// network.
    pub fn get_setup_script(&self, name: &str) -> Result<String, Error> {
        self.text("GET", &format!("/instances/{}/setup", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what an instance used.
    pub fn get_instance_history(&self, name: &str, options: &GetInstanceHistoryOptions) -> Result<History, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        query.add("period", options.period.as_ref());
        query.add("until", options.until.as_ref());
        self.json("GET", &format!("/instances/{}/history", segment(name)), query, None::<&()>)
    }

    /// Read what a container wrote, or what the serial console of a VM showed.
    ///
    /// The serial console of a VM is recorded from the first time VirtualFleet starts
    /// it. Its lines have no time.
    ///
    /// Answers with the latest lines. With `follow`, answers with a server-sent
    /// event stream instead: each `log` event holds a LogLine, and the stream
    /// goes on through the restarts, until the instance is deleted. A client
    /// that connects again with the `Last-Event-ID` it got last receives the
    /// lines it has missed.
    pub fn get_logs(&self, name: &str, options: &GetLogsOptions) -> Result<LogList, Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        query.add("tail", options.tail.as_ref());
        self.json("GET", &format!("/instances/{}/logs", segment(name)), query, None::<&()>)
    }

    /// Read the same lines as getLogs, then the next ones as they come.
    pub fn follow_logs(&self, name: &str, options: &GetLogsOptions) -> Result<Events<LogLine>, Error> {
        let mut query = Query::new();
        query.add("follow", Some(&true));
        query.add("type", options.r#type.as_ref());
        query.add("tail", options.tail.as_ref());
        self.stream("GET", &format!("/instances/{}/logs", segment(name)), query, None::<&()>)
    }

    /// Tell how many replicas a container has, and why.
    pub fn get_scaling(&self, name: &str) -> Result<Scaling, Error> {
        self.json("GET", &format!("/instances/{}/scaling", segment(name)), Query::new(), None::<&()>)
    }

    /// Choose a number of replicas, or the rules that decide of it.
    ///
    /// A replica has the image, the settings and the volumes of its origin, but
    /// no published port: its traffic comes through an entrypoint. A container
    /// that writes on a volume is refused with `local_state`, unless `force`.
    pub fn scale(&self, name: &str, body: &ScalingChange) -> Result<ScalingStarted, Error> {
        self.json("PUT", &format!("/instances/{}/scaling", segment(name)), Query::new(), Some(body))
    }

    /// Tell what scale would do, changing nothing.
    pub fn plan_scale(&self, name: &str, body: &ScalingChange) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("PUT", &format!("/instances/{}/scaling", segment(name)), query, Some(body))
    }

    /// List the entrypoints with their traffic.
    pub fn list_entrypoints(&self) -> Result<EntrypointList, Error> {
        self.json("GET", "/entrypoints", Query::new(), None::<&()>)
    }

    /// Open an entrypoint.
    ///
    /// Several HTTP or HTTPS entrypoints may share a port, each for its own
    /// domain. An automatic certificate means accepting the terms of the
    /// authority.
    pub fn create_entrypoint(&self, body: &EntrypointCreate) -> Result<Entrypoint, Error> {
        self.json("POST", "/entrypoints", Query::new(), Some(body))
    }

    /// Tell what createEntrypoint would do, changing nothing.
    pub fn plan_create_entrypoint(&self, body: &EntrypointCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/entrypoints", query, Some(body))
    }

    /// Try what an entrypoint needs, changing nothing.
    pub fn check_entrypoint(&self, body: &EntrypointChange, options: &CheckEntrypointOptions) -> Result<CheckList, Error> {
        let mut query = Query::new();
        query.add("entrypoint", options.entrypoint.as_ref());
        self.json("POST", "/entrypoints/check", query, Some(body))
    }

    /// Describe one entrypoint.
    pub fn get_entrypoint(&self, name: &str) -> Result<Entrypoint, Error> {
        self.json("GET", &format!("/entrypoints/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Change some of an entrypoint.
    ///
    /// The requests in progress go on.
    pub fn change_entrypoint(&self, name: &str, body: &EntrypointChange) -> Result<Entrypoint, Error> {
        self.json("PATCH", &format!("/entrypoints/{}", segment(name)), Query::new(), Some(body))
    }

    /// Tell what changeEntrypoint would do, changing nothing.
    pub fn plan_change_entrypoint(&self, name: &str, body: &EntrypointChange) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("PATCH", &format!("/entrypoints/{}", segment(name)), query, Some(body))
    }

    /// Close an entrypoint.
    ///
    /// The instances stay.
    pub fn delete_entrypoint(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/entrypoints/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteEntrypoint would do, changing nothing.
    pub fn plan_delete_entrypoint(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/entrypoints/{}", segment(name)), query, None::<&()>)
    }

    /// Ask at once for a new automatic certificate.
    ///
    /// VirtualFleet does it alone when a third of the validity is left, and tries again after a failure.
    pub fn renew_certificate(&self, name: &str) -> Result<Entrypoint, Error> {
        self.json("POST", &format!("/entrypoints/{}/certificate", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what traffic an entrypoint had.
    pub fn get_entrypoint_history(&self, name: &str, options: &GetEntrypointHistoryOptions) -> Result<History, Error> {
        let mut query = Query::new();
        query.add("period", options.period.as_ref());
        query.add("until", options.until.as_ref());
        self.json("GET", &format!("/entrypoints/{}/history", segment(name)), query, None::<&()>)
    }

    /// Tell who visited an entrypoint.
    ///
    /// Only what was counted while `visits` was on. The address of a visitor is never
    /// kept: a fingerprint stands for it, which means nothing on another entrypoint.
    pub fn get_entrypoint_visits(&self, name: &str, options: &GetEntrypointVisitsOptions) -> Result<Visits, Error> {
        let mut query = Query::new();
        query.add("period", options.period.as_ref());
        self.json("GET", &format!("/entrypoints/{}/visits", segment(name)), query, None::<&()>)
    }

    /// Forget every visitor of an entrypoint.
    ///
    /// Nothing gives them back. The fingerprints then change.
    pub fn erase_entrypoint_visits(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/entrypoints/{}/visits", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what eraseEntrypointVisits would do, changing nothing.
    pub fn plan_erase_entrypoint_visits(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/entrypoints/{}/visits", segment(name)), query, None::<&()>)
    }

    /// Tell which pages a visitor saw, in order.
    pub fn get_entrypoint_visitor(&self, name: &str, visitor: &str, options: &GetEntrypointVisitorOptions) -> Result<VisitTrail, Error> {
        let mut query = Query::new();
        query.add("period", options.period.as_ref());
        self.json("GET", &format!("/entrypoints/{}/visits/{}", segment(name), segment(visitor)), query, None::<&()>)
    }

    /// Send nothing more to an instance.
    ///
    /// It finishes the requests it has. The instance goes on running.
    pub fn pause_instance(&self, name: &str, instance: &str) -> Result<Entrypoint, Error> {
        self.json("PUT", &format!("/entrypoints/{}/instances/{}/paused", segment(name), segment(instance)), Query::new(), None::<&()>)
    }

    /// Send requests to an instance again.
    pub fn resume_instance(&self, name: &str, instance: &str) -> Result<Entrypoint, Error> {
        self.json("DELETE", &format!("/entrypoints/{}/instances/{}/paused", segment(name), segment(instance)), Query::new(), None::<&()>)
    }

    /// List the latest operations on every instance.
    pub fn list_operations(&self, options: &ListOperationsOptions) -> Result<OperationList, Error> {
        let mut query = Query::new();
        query.add("limit", options.limit.as_ref());
        self.json("GET", "/operations", query, None::<&()>)
    }

    /// Follow an operation.
    pub fn get_operation(&self, id: &str, options: &GetOperationOptions) -> Result<Operation, Error> {
        let mut query = Query::new();
        query.add("wait", options.wait.as_ref());
        self.json("GET", &format!("/operations/{}", segment(id)), query, None::<&()>)
    }

    /// Tell what adopting instances would do, changing nothing.
    pub fn check_adoption(&self, body: &AdoptionCreate) -> Result<AdoptionPlan, Error> {
        self.json("POST", "/adoptions/check", Query::new(), Some(body))
    }

    /// List the latest adoptions.
    pub fn list_adoptions(&self) -> Result<AdoptionList, Error> {
        self.json("GET", "/adoptions", Query::new(), None::<&()>)
    }

    /// Take over instances that VirtualFleet did not create.
    ///
    /// Docker cannot mark a container that exists: an identical one takes its
    /// place, with the same volumes. The old ones stay on the node, stopped,
    /// until every new one works. A VM is marked while it runs.
    pub fn adopt_instances(&self, body: &AdoptionCreate) -> Result<Adoption, Error> {
        self.json("POST", "/adoptions", Query::new(), Some(body))
    }

    /// Follow an adoption.
    pub fn get_adoption(&self, id: &str) -> Result<Adoption, Error> {
        self.json("GET", &format!("/adoptions/{}", segment(id)), Query::new(), None::<&()>)
    }

    /// Try again the step that failed.
    pub fn retry_adoption(&self, id: &str) -> Result<Adoption, Error> {
        self.json("POST", &format!("/adoptions/{}/retry", segment(id)), Query::new(), None::<&()>)
    }

    /// Put every instance back as it was.
    ///
    /// Possible until the old containers are deleted, once everything works.
    pub fn undo_adoption(&self, id: &str) -> Result<Adoption, Error> {
        self.json("POST", &format!("/adoptions/{}/undo", segment(id)), Query::new(), None::<&()>)
    }

    /// List the networks of every engine.
    pub fn list_networks(&self) -> Result<NetworkList, Error> {
        self.json("GET", "/networks", Query::new(), None::<&()>)
    }

    /// Create a network for VMs or for containers.
    ///
    /// The configuration of the node itself does not change: a bridge on the
    /// local network shares a card of the node, or uses a bridge it already has.
    pub fn create_network(&self, body: &NetworkCreate) -> Result<Network, Error> {
        self.json("POST", "/networks", Query::new(), Some(body))
    }

    /// Tell what createNetwork would do, changing nothing.
    pub fn plan_create_network(&self, body: &NetworkCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/networks", query, Some(body))
    }

    /// Delete a network that no instance uses.
    pub fn delete_network(&self, name: &str, options: &DeleteNetworkOptions) -> Result<(), Error> {
        let mut query = Query::new();
        query.add("type", options.r#type.as_ref());
        self.nothing("DELETE", &format!("/networks/{}", segment(name)), query, None::<&()>)
    }

    /// Tell what deleteNetwork would do, changing nothing.
    pub fn plan_delete_network(&self, name: &str, options: &DeleteNetworkOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", options.r#type.as_ref());
        self.json("DELETE", &format!("/networks/{}", segment(name)), query, None::<&()>)
    }

    /// Read the firewall of the node.
    ///
    /// It is the one that protects the node itself and the ports that containers publish,
    /// held by UFW or by nftables. `others` are the rules of other programs, such as
    /// Docker, libvirt or fail2ban: they still apply, and VirtualFleet never changes
    /// them. Neither an API token nor the script of a routine can read it.
    pub fn get_firewall(&self) -> Result<Firewall, Error> {
        self.json("GET", "/firewall", Query::new(), None::<&()>)
    }

    /// Try another firewall.
    ///
    /// For an administrator who is logged in with their account, who gives their password
    /// again, and a code if their account has the double authentication, or for the socket
    /// of the node. The whole configuration replaces the one of `revision`: `outdated`
    /// means that the rules changed in the meantime.
    ///
    /// The change applies at once, for 2 minutes only. Without `POST /firewall/keep`
    /// through a new connection, the node undoes it, even if VirtualFleet or the node
    /// itself stops.
    pub fn change_firewall(&self, body: &FirewallChange) -> Result<Firewall, Error> {
        self.json("PUT", "/firewall", Query::new(), Some(body))
    }

    /// Tell what another firewall would close.
    ///
    /// It changes nothing, and refuses what `PUT /firewall` would refuse. It needs no password.
    pub fn check_firewall(&self, body: &FirewallChange) -> Result<FirewallPlan, Error> {
        self.json("POST", "/firewall/check", Query::new(), Some(body))
    }

    /// Keep the change that is tried.
    ///
    /// Only through a connection that opened after the change: what was open before shows
    /// nothing, since a firewall does not stop it. Else the answer is `old_connection`, and
    /// the server closes this one: ask again. Through the socket of the node, it takes a
    /// session that opened after the change.
    pub fn keep_firewall(&self, body: &FirewallAnswer) -> Result<Firewall, Error> {
        self.json("POST", "/firewall/keep", Query::new(), Some(body))
    }

    /// Undo the change that is tried.
    pub fn undo_firewall(&self, body: &FirewallAnswer) -> Result<Firewall, Error> {
        self.json("POST", "/firewall/undo", Query::new(), Some(body))
    }

    /// Tell what another program would take of the firewall.
    ///
    /// It changes nothing. Send `config` to `PUT /firewall` to go on.
    pub fn translate_firewall(&self, options: &TranslateFirewallOptions) -> Result<TranslateFirewallResult, Error> {
        let mut query = Query::new();
        query.add("driver", Some(&options.driver));
        self.json("GET", "/firewall/translation", query, None::<&()>)
    }

    /// Read what the firewall wrote in the journal of the node.
    pub fn get_firewall_log(&self) -> Result<GetFirewallLogResult, Error> {
        self.json("GET", "/firewall/log", Query::new(), None::<&()>)
    }

    /// List the bridges that VirtualFleet made on the node.
    pub fn list_bridges(&self) -> Result<BridgeList, Error> {
        self.json("GET", "/bridges", Query::new(), None::<&()>)
    }

    /// Put a network card of the node in a bridge.
    ///
    /// The bridge takes the addresses of the card, so that the node and the VMs of the
    /// local network reach each other. The network of the node stops for a few
    /// seconds. The change is then a trial: it is undone after two minutes unless
    /// someone keeps it, and if the node starts again.
    pub fn create_bridge(&self, body: &BridgeCreate) -> Result<BridgeList, Error> {
        self.json("POST", "/bridges", Query::new(), Some(body))
    }

    /// Tell what createBridge would do, changing nothing.
    pub fn plan_create_bridge(&self, body: &BridgeCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/bridges", query, Some(body))
    }

    /// Give the addresses of a bridge back to its card.
    ///
    /// It is a trial too, as for `createBridge`.
    pub fn delete_bridge(&self, name: &str) -> Result<BridgeList, Error> {
        self.json("DELETE", &format!("/bridges/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteBridge would do, changing nothing.
    pub fn plan_delete_bridge(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/bridges/{}", segment(name)), query, None::<&()>)
    }

    /// Keep a change of the network.
    ///
    /// The request proves that the node still answers. It must come from the network that has to reach it.
    pub fn keep_bridge(&self, name: &str) -> Result<BridgeList, Error> {
        self.json("POST", &format!("/bridges/{}/keep", segment(name)), Query::new(), None::<&()>)
    }

    /// Undo a change of the network without waiting.
    pub fn undo_bridge(&self, name: &str) -> Result<BridgeList, Error> {
        self.json("POST", &format!("/bridges/{}/undo", segment(name)), Query::new(), None::<&()>)
    }

    /// List container volumes and VM disks.
    pub fn list_volumes(&self) -> Result<VolumeList, Error> {
        self.json("GET", "/volumes", Query::new(), None::<&()>)
    }

    /// Make a container volume that several instances can use, and that stays after them.
    pub fn create_volume(&self, body: &VolumeCreate) -> Result<Volume, Error> {
        self.json("POST", "/volumes", Query::new(), Some(body))
    }

    /// Tell what createVolume would do, changing nothing.
    pub fn plan_create_volume(&self, body: &VolumeCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/volumes", query, Some(body))
    }

    /// Delete a volume that no instance uses, with what it holds unless its files are in a pool of containers.
    pub fn delete_volume(&self, name: &str, options: &DeleteVolumeOptions) -> Result<(), Error> {
        let mut query = Query::new();
        query.add("pool", options.pool.as_ref());
        self.nothing("DELETE", &format!("/volumes/{}", segment(name)), query, None::<&()>)
    }

    /// Tell what deleteVolume would do, changing nothing.
    pub fn plan_delete_volume(&self, name: &str, options: &DeleteVolumeOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("pool", options.pool.as_ref());
        self.json("DELETE", &format!("/volumes/{}", segment(name)), query, None::<&()>)
    }

    /// List the storage pools for VM disks.
    pub fn list_pools(&self) -> Result<PoolList, Error> {
        self.json("GET", "/pools", Query::new(), None::<&()>)
    }

    /// Keep VM disks in another directory of the node.
    pub fn create_pool(&self, body: &PoolCreate) -> Result<Pool, Error> {
        self.json("POST", "/pools", Query::new(), Some(body))
    }

    /// Tell what createPool would do, changing nothing.
    pub fn plan_create_pool(&self, body: &PoolCreate) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/pools", query, Some(body))
    }

    /// Forget an empty storage pool.
    ///
    /// Its directory stays.
    pub fn delete_pool(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/pools/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deletePool would do, changing nothing.
    pub fn plan_delete_pool(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/pools/{}", segment(name)), query, None::<&()>)
    }

    /// List the images that the node keeps.
    pub fn list_stored_images(&self) -> Result<StoredImageList, Error> {
        self.json("GET", "/stored-images", Query::new(), None::<&()>)
    }

    /// Download the latest version of an image.
    ///
    /// The download goes on in the background: the list of images shows it. The
    /// instances that exist keep the version they have.
    pub fn fetch_image(&self, body: &ImageFetch) -> Result<(), Error> {
        self.nothing("POST", "/stored-images", Query::new(), Some(body))
    }

    /// Delete an image that no instance uses.
    pub fn delete_image(&self, options: &DeleteImageOptions) -> Result<(), Error> {
        let mut query = Query::new();
        query.add("type", Some(&options.r#type));
        query.add("id", Some(&options.id));
        self.nothing("DELETE", "/stored-images", query, None::<&()>)
    }

    /// Tell what deleteImage would do, changing nothing.
    pub fn plan_delete_image(&self, options: &DeleteImageOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("type", Some(&options.r#type));
        query.add("id", Some(&options.id));
        self.json("DELETE", "/stored-images", query, None::<&()>)
    }

    /// Replace the containers that do not run the latest version of an image.
    ///
    /// Downloads the latest version, then replaces each of these containers by
    /// another one, made from it, with the same settings and volumes. The files
    /// outside its volumes are lost. The old container comes back if the new one
    /// does not start. Containers that are told never to download their image
    /// are left alone. Only the containers of the node are concerned.
    pub fn update_image(&self, body: &ImageRenewal) -> Result<OperationList, Error> {
        self.json("POST", "/stored-images/update", Query::new(), Some(body))
    }

    /// Tell what updateImage would do, changing nothing.
    pub fn plan_update_image(&self, body: &ImageRenewal) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/stored-images/update", query, Some(body))
    }

    /// Delete the old versions of images that no instance uses.
    ///
    /// Those whose `update` is `old`. An image that was built here is one of them
    /// once another build took its name.
    pub fn delete_old_images(&self) -> Result<(), Error> {
        self.nothing("DELETE", "/stored-images/old", Query::new(), None::<&()>)
    }

    /// Tell what deleteOldImages would do, changing nothing.
    pub fn plan_delete_old_images(&self) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", "/stored-images/old", query, None::<&()>)
    }

    /// Tell the room that the cache of the builds takes.
    ///
    /// Docker keeps the result of each step of a build, for the next ones to go
    /// faster. The node comes first, then the VM of each project that has one.
    pub fn list_build_cache(&self) -> Result<BuildCacheList, Error> {
        self.json("GET", "/build-cache", Query::new(), None::<&()>)
    }

    /// Clear the cache of the builds.
    ///
    /// Only what the builds of VirtualFleet left, unless `all` is true. The next
    /// builds take longer. The images and the versions online stay. It is refused
    /// while a version is being built.
    pub fn clear_build_cache(&self, options: &ClearBuildCacheOptions) -> Result<(), Error> {
        let mut query = Query::new();
        query.add("project", options.project.as_ref());
        query.add("all", options.all.as_ref());
        self.nothing("DELETE", "/build-cache", query, None::<&()>)
    }

    /// Tell what clearBuildCache would do, changing nothing.
    pub fn plan_clear_build_cache(&self, options: &ClearBuildCacheOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("project", options.project.as_ref());
        query.add("all", options.all.as_ref());
        self.json("DELETE", "/build-cache", query, None::<&()>)
    }

    /// List the accounts of the registries of images.
    ///
    /// Their passwords never come out.
    pub fn list_registries(&self) -> Result<RegistryList, Error> {
        self.json("GET", "/registries", Query::new(), None::<&()>)
    }

    /// Give the account that opens a registry.
    ///
    /// The name is the address of the registry, such as `ghcr.io`, or `docker.io`
    /// for Docker Hub. VirtualFleet logs in first, and keeps nothing if that fails. The
    /// account replaces the one that was there. Every image of this registry is
    /// then downloaded with it.
    pub fn set_registry(&self, name: &str, body: &RegistryChange) -> Result<Registry, Error> {
        self.json("PUT", &format!("/registries/{}", segment(name)), Query::new(), Some(body))
    }

    /// Forget the account of a registry.
    ///
    /// The images that the node has stay, and so do the instances.
    pub fn delete_registry(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/registries/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteRegistry would do, changing nothing.
    pub fn plan_delete_registry(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/registries/{}", segment(name)), query, None::<&()>)
    }

    /// List the groups, with what their instances ask for.
    pub fn list_groups(&self) -> Result<GroupList, Error> {
        self.json("GET", "/groups", Query::new(), None::<&()>)
    }

    /// Create a group.
    ///
    /// A group gives its instances a usual network and pool, quotas, and maybe a
    /// network of their own. A project makes the group of its name by itself.
    pub fn create_group(&self, body: &GroupCreate) -> Result<Group, Error> {
        self.json("POST", "/groups", Query::new(), Some(body))
    }

    /// Describe one group.
    pub fn get_group(&self, name: &str) -> Result<Group, Error> {
        self.json("GET", &format!("/groups/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Change the rules of a group.
    ///
    /// The usual network and pool only count for the next instances. With another
    /// isolation, those that exist change of network, which stops them for a while.
    pub fn change_group(&self, name: &str, body: &GroupChange, options: &ChangeGroupOptions) -> Result<GroupChanged, Error> {
        let mut query = Query::new();
        query.add("restart", options.restart.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("PATCH", &format!("/groups/{}", segment(name)), query, Some(body))
    }

    /// Tell what changeGroup would do, changing nothing.
    pub fn plan_change_group(&self, name: &str, body: &GroupChange, options: &ChangeGroupOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("restart", options.restart.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("PATCH", &format!("/groups/{}", segment(name)), query, Some(body))
    }

    /// Delete a group that has no instance.
    pub fn delete_group(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/groups/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Make a group like another one, with a copy of its instances.
    ///
    /// The originals must be stopped. `lab-web` becomes `essai-web` in the group
    /// `essai`, and so does `web`. On an isolated network, each copy also answers to
    /// the name of its original. The entrypoints and the replicas are not copied.
    pub fn copy_group(&self, name: &str, body: &GroupCopy) -> Result<GroupChanged, Error> {
        self.json("POST", &format!("/groups/{}/copy", segment(name)), Query::new(), Some(body))
    }

    /// Tell what copyGroup would do, changing nothing.
    pub fn plan_copy_group(&self, name: &str, body: &GroupCopy) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", &format!("/groups/{}/copy", segment(name)), query, Some(body))
    }

    /// Start the instances of a group, in order.
    ///
    /// Each one waits for those that its settings name in `after`, until they are
    /// ready, then for its `delay`. When one fails, those that wait for it do not
    /// start.
    pub fn start_group(&self, name: &str) -> Result<OperationList, Error> {
        self.json("POST", &format!("/groups/{}/start", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what startGroup would do, changing nothing.
    pub fn plan_start_group(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", &format!("/groups/{}/start", segment(name)), query, None::<&()>)
    }

    /// Stop the instances of a group, in the opposite order.
    ///
    /// A failure does not keep the others from stopping.
    pub fn stop_group(&self, name: &str, options: &StopGroupOptions) -> Result<OperationList, Error> {
        let mut query = Query::new();
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/groups/{}/stop", segment(name)), query, None::<&()>)
    }

    /// Tell what stopGroup would do, changing nothing.
    pub fn plan_stop_group(&self, name: &str, options: &StopGroupOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/groups/{}/stop", segment(name)), query, None::<&()>)
    }

    /// Restart the running instances of a group, one at a time.
    ///
    /// In the same order as a start, without the delays.
    pub fn restart_group(&self, name: &str, options: &RestartGroupOptions) -> Result<OperationList, Error> {
        let mut query = Query::new();
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/groups/{}/restart", segment(name)), query, None::<&()>)
    }

    /// Tell what restartGroup would do, changing nothing.
    pub fn plan_restart_group(&self, name: &str, options: &RestartGroupOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/groups/{}/restart", segment(name)), query, None::<&()>)
    }

    /// List the secrets that the groups share, with what uses them.
    ///
    /// For the administrators. Their values never are in it.
    pub fn list_secrets(&self, options: &ListSecretsOptions) -> Result<SharedSecretList, Error> {
        let mut query = Query::new();
        query.add("group", options.group.as_ref());
        self.json("GET", "/secrets", query, None::<&()>)
    }

    /// Give a secret to a group.
    ///
    /// Its containers use it with `env_secrets` or `file_secrets`, and the apps of its project with
    /// `shared_secrets`: they name the secret, instead of a value. The project `shop`
    /// has the secrets of the group `shop`.
    pub fn create_secret(&self, name: &str, body: &SharedSecretCreate) -> Result<SharedSecret, Error> {
        self.json("POST", &format!("/groups/{}/secrets", segment(name)), Query::new(), Some(body))
    }

    /// Describe a secret, with what uses it.
    pub fn get_secret(&self, name: &str, secret: &str) -> Result<SharedSecret, Error> {
        self.json("GET", &format!("/groups/{}/secrets/{}", segment(name), segment(secret)), Query::new(), None::<&()>)
    }

    /// Change the value of a secret, or its description.
    ///
    /// What uses the secret keeps the earlier value, and is `stale`, until it is
    /// relaunched.
    pub fn change_secret(&self, name: &str, secret: &str, body: &SharedSecretChange) -> Result<SharedSecret, Error> {
        self.json("PATCH", &format!("/groups/{}/secrets/{}", segment(name), segment(secret)), Query::new(), Some(body))
    }

    /// Delete a secret that nothing uses.
    pub fn delete_secret(&self, name: &str, secret: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/groups/{}/secrets/{}", segment(name), segment(secret)), Query::new(), None::<&()>)
    }

    /// Read the value of a secret.
    ///
    /// For the administrators, and written in the audit log.
    pub fn read_secret(&self, name: &str, secret: &str) -> Result<SharedSecretValue, Error> {
        self.json("GET", &format!("/groups/{}/secrets/{}/value", segment(name), segment(secret)), Query::new(), None::<&()>)
    }

    /// Give the value of a secret to what has an earlier one.
    ///
    /// The containers are made again, with the same volumes. The apps get a new
    /// version, of the commit that is online.
    pub fn relaunch_secret(&self, name: &str, secret: &str, body: Option<&SecretRelaunch>, options: &RelaunchSecretOptions) -> Result<SecretRelaunched, Error> {
        let mut query = Query::new();
        query.add("restart", options.restart.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/groups/{}/secrets/{}/relaunch", segment(name), segment(secret)), query, body)
    }

    /// Tell what relaunchSecret would do, changing nothing.
    pub fn plan_relaunch_secret(&self, name: &str, secret: &str, body: Option<&SecretRelaunch>, options: &RelaunchSecretOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("restart", options.restart.as_ref());
        query.add("timeout", options.timeout.as_ref());
        self.json("POST", &format!("/groups/{}/secrets/{}/relaunch", segment(name), segment(secret)), query, body)
    }

    /// List the scripts that a new VM can run.
    pub fn list_scripts(&self) -> Result<ScriptList, Error> {
        self.json("GET", "/scripts", Query::new(), None::<&()>)
    }

    /// Add a script, or replace the one of this name.
    ///
    /// Lowercase letters, digits and dashes. A VM runs it as root. Comments at its top
    /// say which values it asks for, and gets as variables of its environment:
    ///
    /// # vf-input DOMAIN: the domain of the site
    /// # vf-input PORT=8080: the port that it listens on
    /// # vf-secret TOKEN: opens the account
    ///
    /// A value is required, unless `=` follows its name, with a default or nothing.
    /// The VMs that already have the script do not change.
    pub fn set_script(&self, name: &str, body: &ScriptChange) -> Result<Script, Error> {
        self.json("PUT", &format!("/scripts/{}", segment(name)), Query::new(), Some(body))
    }

    /// Delete a script.
    ///
    /// The VMs that ran it do not change.
    pub fn delete_script(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/scripts/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteScript would do, changing nothing.
    pub fn plan_delete_script(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/scripts/{}", segment(name)), query, None::<&()>)
    }

    /// Run the script that failed again, then those that follow it.
    ///
    /// With the text and the values that the VM was created with.
    pub fn retry_scripts(&self, name: &str) -> Result<ScriptRunList, Error> {
        self.json("POST", &format!("/instances/{}/scripts/retry", segment(name)), Query::new(), None::<&()>)
    }

    /// Read what a script printed in a new VM.
    ///
    /// The secrets that it was given are hidden. `follow` works as it does for the log
    /// of a version.
    pub fn get_script_log(&self, name: &str, number: i64) -> Result<LogList, Error> {
        self.json("GET", &format!("/instances/{}/scripts/{}/log", segment(name), number), Query::new(), None::<&()>)
    }

    /// Read the same lines as getScriptLog, then the next ones as they come.
    pub fn follow_script_log(&self, name: &str, number: i64) -> Result<Events<LogLine>, Error> {
        let mut query = Query::new();
        query.add("follow", Some(&true));
        self.stream("GET", &format!("/instances/{}/scripts/{}/log", segment(name), number), query, None::<&()>)
    }

    /// List the scripts that run by themselves.
    ///
    /// Only an administrator sees their text and their values.
    pub fn list_routines(&self) -> Result<RoutineList, Error> {
        self.json("GET", "/routines", Query::new(), None::<&()>)
    }

    /// Show a routine.
    ///
    /// Only an administrator sees its text and its values.
    pub fn get_routine(&self, name: &str) -> Result<Routine, Error> {
        self.json("GET", &format!("/routines/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Add a routine, or replace the one of this name.
    ///
    /// A routine is a script that runs at fixed times, when something happens or when
    /// someone asks. It never runs on the node itself: it has a container of its own, which
    /// goes away with it, or it runs in an instance. Its text asks for values as the
    /// scripts of the VMs do. A secret that is absent keeps its value.
    ///
    /// Its environment also has `VF_ROUTINE`, `VF_CAUSE` and, for an event, `VF_EVENT`
    /// with what suits it: `VF_MESSAGE`, `VF_ALERT`, `VF_INSTANCE`, `VF_APP`,
    /// `VF_PROJECT`, `VF_VERSION`, `VF_COMMIT`, `VF_ENTRYPOINT`, `VF_BACKUP` and
    /// `VF_ERROR`.
    pub fn set_routine(&self, name: &str, body: &RoutineChange) -> Result<Routine, Error> {
        self.json("PUT", &format!("/routines/{}", segment(name)), Query::new(), Some(body))
    }

    /// Delete a routine, with the logs of its executions.
    pub fn delete_routine(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/routines/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteRoutine would do, changing nothing.
    pub fn plan_delete_routine(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/routines/{}", segment(name)), query, None::<&()>)
    }

    /// Run a routine now, even a paused one.
    pub fn run_routine(&self, name: &str) -> Result<Execution, Error> {
        self.json("POST", &format!("/routines/{}/run", segment(name)), Query::new(), None::<&()>)
    }

    /// List the last 100 executions of a routine.
    pub fn list_executions(&self, name: &str) -> Result<ExecutionList, Error> {
        self.json("GET", &format!("/routines/{}/executions", segment(name)), Query::new(), None::<&()>)
    }

    /// Stop an execution, or take it out of the queue.
    pub fn cancel_execution(&self, name: &str, number: i64) -> Result<(), Error> {
        self.nothing("POST", &format!("/routines/{}/executions/{}/cancel", segment(name), number), Query::new(), None::<&()>)
    }

    /// Read what a routine printed.
    ///
    /// The secrets that it was given are hidden. `follow` works as it does for the log
    /// of a version.
    pub fn get_execution_log(&self, name: &str, number: i64) -> Result<LogList, Error> {
        self.json("GET", &format!("/routines/{}/executions/{}/log", segment(name), number), Query::new(), None::<&()>)
    }

    /// Read the same lines as getExecutionLog, then the next ones as they come.
    pub fn follow_execution_log(&self, name: &str, number: i64) -> Result<Events<LogLine>, Error> {
        let mut query = Query::new();
        query.add("follow", Some(&true));
        self.stream("GET", &format!("/routines/{}/executions/{}/log", segment(name), number), query, None::<&()>)
    }

    /// Save an instance and its data.
    ///
    /// The backup waits for its turn: VirtualFleet makes one at a time. Nothing else changes
    /// the instance meanwhile.
    pub fn back_up_instance(&self, name: &str, body: &BackupCreate) -> Result<Backup, Error> {
        self.json("POST", &format!("/instances/{}/backups", segment(name)), Query::new(), Some(body))
    }

    /// List the snapshots of the VMs, newest first.
    pub fn list_snapshots(&self, options: &ListSnapshotsOptions) -> Result<SnapshotList, Error> {
        let mut query = Query::new();
        query.add("instance", options.instance.as_ref());
        self.json("GET", "/snapshots", query, None::<&()>)
    }

    /// Keep the disks of a VM as they are now, to go back to them.
    ///
    /// The VM goes on, and its memory is not kept. The snapshot is on the same disk as the
    /// VM: only a backup protects from its loss.
    pub fn add_snapshot(&self, name: &str, body: &SnapshotCreate) -> Result<Operation, Error> {
        self.json("POST", &format!("/instances/{}/snapshots", segment(name)), Query::new(), Some(body))
    }

    /// Delete a snapshot.
    ///
    /// What the VM holds now does not change.
    pub fn delete_snapshot(&self, name: &str, snapshot: &str) -> Result<Operation, Error> {
        self.json("DELETE", &format!("/instances/{}/snapshots/{}", segment(name), segment(snapshot)), Query::new(), None::<&()>)
    }

    /// Tell what deleteSnapshot would do, changing nothing.
    pub fn plan_delete_snapshot(&self, name: &str, snapshot: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/instances/{}/snapshots/{}", segment(name), segment(snapshot)), query, None::<&()>)
    }

    /// Give a VM the disks and the settings that it had.
    ///
    /// The VM stops. What it holds now is first kept in another snapshot, for a week.
    pub fn revert_snapshot(&self, name: &str, snapshot: &str, body: &SnapshotRevert) -> Result<Operation, Error> {
        self.json("POST", &format!("/instances/{}/snapshots/{}/revert", segment(name), segment(snapshot)), Query::new(), Some(body))
    }

    /// Tell what revertSnapshot would do, changing nothing.
    pub fn plan_revert_snapshot(&self, name: &str, snapshot: &str, body: &SnapshotRevert) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", &format!("/instances/{}/snapshots/{}/revert", segment(name), segment(snapshot)), query, Some(body))
    }

    /// List the backups, newest first.
    pub fn list_backups(&self, options: &ListBackupsOptions) -> Result<BackupList, Error> {
        let mut query = Query::new();
        query.add("instance", options.instance.as_ref());
        query.add("destination", options.destination.as_ref());
        query.add("schedule", options.schedule.as_ref());
        self.json("GET", "/backups", query, None::<&()>)
    }

    /// Get a backup.
    pub fn get_backup(&self, id: &str) -> Result<Backup, Error> {
        self.json("GET", &format!("/backups/{}", segment(id)), Query::new(), None::<&()>)
    }

    /// Delete a backup for good, or cancel the one that has not ended.
    pub fn delete_backup(&self, id: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/backups/{}", segment(id)), Query::new(), None::<&()>)
    }

    /// Tell what deleteBackup would do, changing nothing.
    pub fn plan_delete_backup(&self, id: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/backups/{}", segment(id)), query, None::<&()>)
    }

    /// Give the data of a backup back.
    ///
    /// Without a name, they replace what the instance holds, and so do its settings. The
    /// instance stops, its present data are saved for a week, and the backup is read to
    /// its end before anything goes. When the instance is gone, or when a name says so,
    /// the backup makes a new instance.
    ///
    /// With `export`, only the database of the instance is replaced, by the export of the
    /// backup. It keeps its settings and goes on, perhaps in a newer version than the one
    /// that was saved.
    ///
    /// With `file`, only this file or this directory goes back where it was. The instance
    /// does not stop, and what it made since stays.
    pub fn restore_backup(&self, id: &str, body: &BackupRestore) -> Result<Operation, Error> {
        self.json("POST", &format!("/backups/{}/restore", segment(id)), Query::new(), Some(body))
    }

    /// Tell what restoreBackup would do, changing nothing.
    pub fn plan_restore_backup(&self, id: &str, body: &BackupRestore) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", &format!("/backups/{}/restore", segment(id)), query, Some(body))
    }

    /// Download the export of a backup.
    ///
    /// What the instance gave just before the backup, no longer encrypted. The answer is cut when the backup is damaged.
    pub fn download_backup_export(&self, id: &str) -> Result<Vec<u8>, Error> {
        self.bytes("GET", &format!("/backups/{}/export", segment(id)), Query::new(), None::<&()>)
    }

    /// List a directory of a backup.
    ///
    /// Of a container only. The paths are those that it has. A backup made before
    /// VirtualFleet kept the list of the files is `unread`: `POST` reads it to its end.
    pub fn list_backup_files(&self, id: &str, options: &ListBackupFilesOptions) -> Result<BackupFiles, Error> {
        let mut query = Query::new();
        query.add("path", options.path.as_ref());
        self.json("GET", &format!("/backups/{}/files", segment(id)), query, None::<&()>)
    }

    /// Read a backup to its end, to know its files.
    ///
    /// It goes on in the background. A server that stops meanwhile forgets it.
    pub fn read_backup_files(&self, id: &str) -> Result<BackupFiles, Error> {
        self.json("POST", &format!("/backups/{}/files", segment(id)), Query::new(), None::<&()>)
    }

    /// Download a file of a backup, or a directory in a tar archive.
    ///
    /// No longer encrypted. The answer is cut when the backup is damaged.
    pub fn download_backup_file(&self, id: &str, options: &DownloadBackupFileOptions) -> Result<Vec<u8>, Error> {
        let mut query = Query::new();
        query.add("path", options.path.as_ref());
        self.bytes("GET", &format!("/backups/{}/files/content", segment(id)), query, None::<&()>)
    }

    /// Read a backup again, to make sure that it is not damaged.
    ///
    /// In the background. `checked_at` and `error` then say what was found.
    pub fn check_backup(&self, id: &str) -> Result<Backup, Error> {
        self.json("POST", &format!("/backups/{}/check", segment(id)), Query::new(), None::<&()>)
    }

    /// List where the backups go.
    pub fn list_backup_destinations(&self) -> Result<BackupDestinationList, Error> {
        self.json("GET", "/backup-destinations", Query::new(), None::<&()>)
    }

    /// Make a directory of the node or an S3 storage ready for the backups.
    ///
    /// A directory must exist, and may be where a NAS is mounted. A bucket must exist too:
    /// VirtualFleet writes, reads, lists and deletes a small file there, and says what is
    /// refused. It then leaves a file in either, and saves nothing if it does not find it
    /// later: the disk is then not mounted. The backups that are already there come back in
    /// the list.
    ///
    /// On a name that is already an S3 storage, this changes its address, its keys and its
    /// limit. The new address must have the same backups.
    pub fn add_backup_destination(&self, name: &str, body: &BackupDestinationCreate) -> Result<BackupDestination, Error> {
        self.json("PUT", &format!("/backup-destinations/{}", segment(name)), Query::new(), Some(body))
    }

    /// Forget a destination, and leave its files.
    pub fn delete_backup_destination(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/backup-destinations/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteBackupDestination would do, changing nothing.
    pub fn plan_delete_backup_destination(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/backup-destinations/{}", segment(name)), query, None::<&()>)
    }

    /// Look for the backups that VirtualFleet does not know.
    pub fn scan_backup_destination(&self, name: &str) -> Result<BackupScan, Error> {
        self.json("POST", &format!("/backup-destinations/{}/scan", segment(name)), Query::new(), None::<&()>)
    }

    /// List what makes backups at fixed times.
    pub fn list_backup_schedules(&self) -> Result<BackupScheduleList, Error> {
        self.json("GET", "/backup-schedules", Query::new(), None::<&()>)
    }

    /// Add a schedule, or replace the one of this name.
    pub fn set_backup_schedule(&self, name: &str, body: &BackupScheduleChange) -> Result<BackupSchedule, Error> {
        self.json("PUT", &format!("/backup-schedules/{}", segment(name)), Query::new(), Some(body))
    }

    /// Delete a schedule, and keep its backups.
    pub fn delete_backup_schedule(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/backup-schedules/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteBackupSchedule would do, changing nothing.
    pub fn plan_delete_backup_schedule(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/backup-schedules/{}", segment(name)), query, None::<&()>)
    }

    /// Make the backups of a schedule now.
    pub fn run_backup_schedule(&self, name: &str) -> Result<(), Error> {
        self.nothing("POST", &format!("/backup-schedules/{}/run", segment(name)), Query::new(), None::<&()>)
    }

    /// Get the key that opens the backups, to keep it elsewhere.
    ///
    /// Without it, nobody can read them once the node is lost. An API token cannot do this.
    pub fn take_backup_key(&self) -> Result<BackupKey, Error> {
        self.json("POST", "/backup-key", Query::new(), None::<&()>)
    }

    /// Download the state of VirtualFleet.
    ///
    /// What VirtualFleet knows, its keys and its certificate, in a file that only the key of the
    /// backups opens. `vfctl restore-state` puts it back. A file that was cut does not open.
    pub fn download_state(&self) -> Result<Vec<u8>, Error> {
        self.bytes("GET", "/state", Query::new(), None::<&()>)
    }

    /// Save the state of VirtualFleet in a destination.
    pub fn back_up_state(&self, body: &StateBackupCreate) -> Result<Backup, Error> {
        self.json("POST", "/state", Query::new(), Some(body))
    }

    /// List the projects with their apps.
    pub fn list_projects(&self) -> Result<ProjectList, Error> {
        self.json("GET", "/projects", Query::new(), None::<&()>)
    }

    /// Create a project.
    ///
    /// A project gathers the apps that work together. Its instances are in the group
    /// that has its name. With `vm`, they are all inside a VM of its own, named after
    /// it.
    pub fn create_project(&self, body: &ProjectCreate) -> Result<Project, Error> {
        self.json("POST", "/projects", Query::new(), Some(body))
    }

    /// Describe one project.
    pub fn get_project(&self, name: &str) -> Result<Project, Error> {
        self.json("GET", &format!("/projects/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Change the description or the rights of a project.
    pub fn change_project(&self, name: &str, body: &ProjectChange) -> Result<Project, Error> {
        self.json("PATCH", &format!("/projects/{}", segment(name)), Query::new(), Some(body))
    }

    /// Delete a project that has no app, with its VM.
    pub fn delete_project(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/projects/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Deploy a repository.
    ///
    /// Records an app, then builds the last commit of its branch from its Dockerfile
    /// and puts it online, in a container that has the name of the app. With
    /// `compose`, each service of the file has its container, named after the app and
    /// the service, and they share a network of their own. With `script`, each version
    /// has a VM of its own, which the script sets up as root.
    pub fn create_app(&self, name: &str, body: &AppCreate) -> Result<App, Error> {
        self.json("POST", &format!("/projects/{}/apps", segment(name)), Query::new(), Some(body))
    }

    /// Install an app of the catalog.
    ///
    /// Records an app that needs no repository, with new passwords, and puts it
    /// online. Each of its services has its container, like with a file of Compose.
    /// `getAppAccess` gives the passwords.
    pub fn install_app(&self, name: &str, body: &Installation) -> Result<App, Error> {
        self.json("POST", &format!("/projects/{}/installations", segment(name)), Query::new(), Some(body))
    }

    /// List the apps that can be installed.
    ///
    /// They come with VirtualFleet, and so do their new versions.
    pub fn list_catalog(&self) -> Result<Catalog, Error> {
        self.json("GET", "/catalog", Query::new(), None::<&()>)
    }

    /// List where the alerts are told.
    ///
    /// Their secrets never come out.
    pub fn list_channels(&self) -> Result<ChannelList, Error> {
        self.json("GET", "/channels", Query::new(), None::<&()>)
    }

    /// Tell the alerts by e-mail, on Discord or to a webhook.
    ///
    /// It replaces the channel that has this name. When what it takes to reach it
    /// changes, VirtualFleet sends a test message first, and keeps nothing if that fails.
    /// A secret that is absent keeps its value.
    ///
    /// A webhook receives a `POST` with JSON: `node`, `sent_at`, `test`, `language`,
    /// `link` to the web interface if it has a domain, and `alerts`, each with its
    /// `id`, its `event` (`opened` or `ended`), its `kind`, a `title`, a `text`,
    /// `since`, `at` and `details`. A message may come twice.
    pub fn set_channel(&self, name: &str, body: &ChannelChange) -> Result<Channel, Error> {
        self.json("PUT", &format!("/channels/{}", segment(name)), Query::new(), Some(body))
    }

    /// Forget a channel.
    pub fn delete_channel(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/channels/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteChannel would do, changing nothing.
    pub fn plan_delete_channel(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/channels/{}", segment(name)), query, None::<&()>)
    }

    /// Send a test message now.
    pub fn test_channel(&self, name: &str) -> Result<(), Error> {
        self.nothing("POST", &format!("/channels/{}/test", segment(name)), Query::new(), None::<&()>)
    }

    /// List the accesses to the forges.
    ///
    /// Their secrets never come out.
    pub fn list_forges(&self) -> Result<ForgeList, Error> {
        self.json("GET", "/forges", Query::new(), None::<&()>)
    }

    /// Give a token that reads the repositories of a forge.
    ///
    /// VirtualFleet tries the token first, and keeps nothing if that fails. It replaces the
    /// one of the access that has this name. Reading is enough: `read:repository` for
    /// Gitea, `read_api` and `read_repository` for GitLab, the contents of the
    /// repositories for GitHub.
    pub fn set_forge(&self, name: &str, body: &ForgeChange) -> Result<Forge, Error> {
        self.json("PUT", &format!("/forges/{}", segment(name)), Query::new(), Some(body))
    }

    /// Forget an access that no app uses.
    pub fn delete_forge(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/forges/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteForge would do, changing nothing.
    pub fn plan_delete_forge(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/forges/{}", segment(name)), query, None::<&()>)
    }

    /// List the repositories that an access opens.
    pub fn list_repositories(&self, name: &str, options: &ListRepositoriesOptions) -> Result<RepositoryList, Error> {
        let mut query = Query::new();
        query.add("search", options.search.as_ref());
        self.json("GET", &format!("/forges/{}/repositories", segment(name)), query, None::<&()>)
    }

    /// List the accesses to the DNS providers.
    ///
    /// Their keys never come out.
    pub fn list_dns_accesses(&self) -> Result<DnsAccessList, Error> {
        self.json("GET", "/dns-accesses", Query::new(), None::<&()>)
    }

    /// Give the keys that open domains at a DNS provider.
    ///
    /// VirtualFleet tries the keys first, and keeps nothing if that fails. They replace
    /// those of the access that has this name, and must then open the domains that
    /// it already manages. At OVH, GET, POST, PUT and DELETE on
    /// `/domain/zone/example.org/*` are enough, for each domain. At Cloudflare, a
    /// token with Zone Read and DNS Edit on each domain is. The keys of GoDaddy,
    /// Hostinger, IONOS, Infomaniak and DigitalOcean open every domain of the
    /// account.
    pub fn set_dns_access(&self, name: &str, body: &DnsAccessChange) -> Result<DnsAccess, Error> {
        self.json("PUT", &format!("/dns-accesses/{}", segment(name)), Query::new(), Some(body))
    }

    /// Forget an access that no domain uses.
    pub fn delete_dns_access(&self, name: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/dns-accesses/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Tell what deleteDNSAccess would do, changing nothing.
    pub fn plan_delete_dns_access(&self, name: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/dns-accesses/{}", segment(name)), query, None::<&()>)
    }

    /// Ask the provider for the domains that an access opens.
    pub fn list_opened_domains(&self, name: &str) -> Result<OpenedDomainList, Error> {
        self.json("GET", &format!("/dns-accesses/{}/domains", segment(name)), Query::new(), None::<&()>)
    }

    /// List the domains that VirtualFleet manages.
    pub fn list_domains(&self) -> Result<DomainList, Error> {
        self.json("GET", "/domains", Query::new(), None::<&()>)
    }

    /// Let VirtualFleet manage a domain, or change how.
    ///
    /// VirtualFleet only touches the records that it makes. It first checks that the access
    /// can write there, and that the Internet asks the servers of this provider.
    pub fn set_domain(&self, domain: &str, body: &DomainChange) -> Result<Domain, Error> {
        self.json("PUT", &format!("/domains/{}", segment(domain)), Query::new(), Some(body))
    }

    /// Stop managing a domain.
    ///
    /// The domain stays at its provider.
    pub fn delete_domain(&self, domain: &str, options: &DeleteDomainOptions) -> Result<(), Error> {
        let mut query = Query::new();
        query.add("forget", options.forget.as_ref());
        self.nothing("DELETE", &format!("/domains/{}", segment(domain)), query, None::<&()>)
    }

    /// Tell what deleteDomain would do, changing nothing.
    pub fn plan_delete_domain(&self, domain: &str, options: &DeleteDomainOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("forget", options.forget.as_ref());
        self.json("DELETE", &format!("/domains/{}", segment(domain)), query, None::<&()>)
    }

    /// List the names that VirtualFleet makes lead somewhere.
    pub fn list_subdomains(&self) -> Result<SubdomainList, Error> {
        self.json("GET", "/subdomains", Query::new(), None::<&()>)
    }

    /// Create a subdomain, or change where it leads.
    ///
    /// A name that already has records that VirtualFleet did not make is refused. The answer
    /// comes when the provider has the records, or after a few seconds.
    pub fn set_subdomain(&self, host: &str, body: &SubdomainChange) -> Result<Subdomain, Error> {
        self.json("PUT", &format!("/subdomains/{}", segment(host)), Query::new(), Some(body))
    }

    /// Tell what setSubdomain would do, changing nothing.
    pub fn plan_set_subdomain(&self, host: &str, body: &SubdomainChange) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("PUT", &format!("/subdomains/{}", segment(host)), query, Some(body))
    }

    /// Delete a subdomain that someone asked for.
    ///
    /// If an entrypoint needs it, it leads where its domain does instead.
    pub fn delete_subdomain(&self, host: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/subdomains/{}", segment(host)), Query::new(), None::<&()>)
    }

    /// Tell what deleteSubdomain would do, changing nothing.
    pub fn plan_delete_subdomain(&self, host: &str) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("DELETE", &format!("/subdomains/{}", segment(host)), query, None::<&()>)
    }

    /// Put back what was changed at the provider, or try again what failed.
    pub fn repair_subdomain(&self, host: &str) -> Result<Subdomain, Error> {
        self.json("POST", &format!("/subdomains/{}/repair", segment(host)), Query::new(), None::<&()>)
    }

    /// Prepare the creation of a GitHub App.
    ///
    /// The browser then sends the manifest to GitHub, in a form. GitHub sends it back
    /// to the page, with a code. The App only reads the repositories that the user
    /// chooses, with tokens of one hour.
    pub fn register_github_app(&self, body: &GithubAppCreate) -> Result<GithubAppManifest, Error> {
        self.json("POST", "/github-apps", Query::new(), Some(body))
    }

    /// Keep the GitHub App that was just created.
    pub fn finish_github_app(&self, body: &GithubAppFinish) -> Result<Forge, Error> {
        self.json("POST", "/github-apps/finish", Query::new(), Some(body))
    }

    /// List the branches and the tags of a repository.
    pub fn check_repository(&self, body: &RepositoryCheck) -> Result<RepositoryRefs, Error> {
        self.json("POST", "/repositories/check", Query::new(), Some(body))
    }

    /// Read what a repository offers to deploy.
    ///
    /// Clones the branch, and says which Dockerfiles, files of Compose and scripts for a
    /// VM it has, with what each script asks for in its first comments. One
    /// of the files is read: its services, the variables that it waits for, the rights
    /// that it asks for, and what VirtualFleet would do in its own way. Nothing is built.
    pub fn outline_repository(&self, body: &OutlineRequest) -> Result<Outline, Error> {
        self.json("POST", "/repositories/outline", Query::new(), Some(body))
    }

    /// Describe one app.
    pub fn get_app(&self, name: &str) -> Result<App, Error> {
        self.json("GET", &format!("/apps/{}", segment(name)), Query::new(), None::<&()>)
    }

    /// Change how an app is built.
    ///
    /// Counts from the next version. The settings of its container and its entrypoint
    /// are changed where they are.
    pub fn change_app(&self, name: &str, body: &AppChange) -> Result<App, Error> {
        self.json("PATCH", &format!("/apps/{}", segment(name)), Query::new(), Some(body))
    }

    /// Delete an app with its container, its versions and their logs.
    pub fn delete_app(&self, name: &str, options: &DeleteAppOptions) -> Result<Option<Operation>, Error> {
        let mut query = Query::new();
        query.add("keep_volumes", options.keep_volumes.as_ref());
        self.maybe("DELETE", &format!("/apps/{}", segment(name)), query, None::<&()>)
    }

    /// Tell what deleteApp would do, changing nothing.
    pub fn plan_delete_app(&self, name: &str, options: &DeleteAppOptions) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        query.add("keep_volumes", options.keep_volumes.as_ref());
        self.json("DELETE", &format!("/apps/{}", segment(name)), query, None::<&()>)
    }

    /// Give the address for a webhook.
    ///
    /// VirtualFleet looks at the repositories every minute. A webhook makes it look at once,
    /// if the forge can reach this server.
    pub fn get_hook(&self, name: &str) -> Result<Hook, Error> {
        self.json("GET", &format!("/apps/{}/hook", segment(name)), Query::new(), None::<&()>)
    }

    /// Build a new version of an app and put it online.
    ///
    /// One version is built at a time on the node. The new one takes the place of
    /// the one that waits, if any. The version online stays until this one is ready.
    pub fn deploy_app(&self, name: &str, body: Option<&Deployment>) -> Result<Release, Error> {
        self.json("POST", &format!("/apps/{}/deploy", segment(name)), Query::new(), body)
    }

    /// Give an app what its Dockerfile now asks for, or not.
    ///
    /// Accepts and ignores some of the `suggestions` of an app. When at least one is
    /// accepted, the version that asked for it is deployed again: the container gets
    /// its variables and its volumes with it, and the entrypoints follow the port.
    /// What is not in the request stays suggested.
    pub fn answer_suggestions(&self, name: &str, body: &SuggestionAnswers) -> Result<App, Error> {
        self.json("POST", &format!("/apps/{}/suggestions", segment(name)), Query::new(), Some(body))
    }

    /// Say how an app shows its pull requests, and which ones it shows.
    pub fn get_previews(&self, name: &str) -> Result<Previews, Error> {
        self.json("GET", &format!("/apps/{}/previews", segment(name)), Query::new(), None::<&()>)
    }

    /// Change how an app shows its pull requests.
    ///
    /// Each open pull request then has a copy of the app at an address of its own,
    /// which follows its commits and goes away with it. `triggers` says what else has one:
    /// the branches or the newest tag that match a pattern. A preview has none of the variables or
    /// the secrets of the app, and none of its data unless `databases` asks for a copy. To turn the previews off, or to change
    /// their domain, deletes those that exist, with their volumes.
    pub fn change_previews(&self, name: &str, body: &PreviewsChange) -> Result<Previews, Error> {
        self.json("PATCH", &format!("/apps/{}/previews", segment(name)), Query::new(), Some(body))
    }

    /// Make the preview of a branch, of a tag or of a commit.
    ///
    /// Whatever the triggers say. It follows its branch, if it is one, and stays until
    /// someone deletes it, or for `days` without a commit. An operator can only ask for
    /// a commit that a branch, a tag or the app has: the forges also give those of the
    /// strangers.
    pub fn create_preview(&self, name: &str, body: &PreviewStart) -> Result<Previews, Error> {
        self.json("POST", &format!("/apps/{}/previews", segment(name)), Query::new(), Some(body))
    }

    /// Deploy a preview again, or make the one of a pull request.
    pub fn start_preview(&self, name: &str, preview: &str, options: &StartPreviewOptions) -> Result<Previews, Error> {
        let mut query = Query::new();
        query.add("fresh", options.fresh.as_ref());
        self.json("POST", &format!("/apps/{}/previews/{}", segment(name), segment(preview)), query, None::<&()>)
    }

    /// Delete a preview, with its volumes.
    ///
    /// The next commit brings it back, unless someone had asked for it by hand.
    pub fn delete_preview(&self, name: &str, preview: &str) -> Result<(), Error> {
        self.nothing("DELETE", &format!("/apps/{}/previews/{}", segment(name), segment(preview)), Query::new(), None::<&()>)
    }

    /// Give the password of the previews.
    ///
    /// It opens all the previews of the project, and nothing else.
    pub fn get_previews_password(&self, name: &str) -> Result<PreviewsPassword, Error> {
        self.json("GET", &format!("/apps/{}/previews-password", segment(name)), Query::new(), None::<&()>)
    }

    /// Change the password of the previews.
    ///
    /// Those who had opened a preview must give the new one.
    pub fn set_previews_password(&self, name: &str, body: &PreviewsPassword) -> Result<PreviewsPassword, Error> {
        self.json("PUT", &format!("/apps/{}/previews-password", segment(name)), Query::new(), Some(body))
    }

    /// Go to a new version of an app of the catalog.
    ///
    /// Makes a backup of what holds its data first, which stays for 30 days. When it
    /// fails, nothing changes.
    pub fn update_app(&self, name: &str, body: Option<&AppUpdateStart>) -> Result<Release, Error> {
        self.json("POST", &format!("/apps/{}/update", segment(name)), Query::new(), body)
    }

    /// Give the passwords of an app of the catalog.
    ///
    /// For the administrators, and written in the audit log.
    pub fn get_app_access(&self, name: &str) -> Result<AppAccess, Error> {
        self.json("GET", &format!("/apps/{}/access", segment(name)), Query::new(), None::<&()>)
    }

    /// List the users of a database of the catalog, and its roles.
    ///
    /// For a PostgreSQL or a MariaDB of the catalog, which must be running. The database
    /// is asked each time: whoever was added by hand is there too.
    pub fn list_database_users(&self, name: &str) -> Result<DatabaseUsers, Error> {
        self.json("GET", &format!("/apps/{}/database/users", segment(name)), Query::new(), None::<&()>)
    }

    /// Add a user to a database.
    ///
    /// VirtualFleet makes its password, and keeps it in a secret of the project, which
    /// `secret` names. An app takes it with the `user` of its link.
    pub fn create_database_user(&self, name: &str, body: &DatabaseUserCreate) -> Result<DatabaseUser, Error> {
        self.json("POST", &format!("/apps/{}/database/users", segment(name)), Query::new(), Some(body))
    }

    /// Change what a user of a database may do, or disable it.
    ///
    /// A user that is disabled keeps its rights and its password, and its connections are
    /// cut. The main user and those of the database itself cannot change.
    pub fn change_database_user(&self, name: &str, user: &str, body: &DatabaseUserChange) -> Result<DatabaseUser, Error> {
        self.json("PATCH", &format!("/apps/{}/database/users/{}", segment(name), segment(user)), Query::new(), Some(body))
    }

    /// Delete a user of a database, with its secret.
    ///
    /// Refused while an app uses it. Its connections are cut.
    pub fn delete_database_user(&self, name: &str, user: &str, options: &DeleteDatabaseUserOptions) -> Result<(), Error> {
        let mut query = Query::new();
        query.add("give_to", options.give_to.as_ref());
        self.nothing("DELETE", &format!("/apps/{}/database/users/{}", segment(name), segment(user)), query, None::<&()>)
    }

    /// Give a new password to a user of a database.
    ///
    /// The former one stops working at once for new connections. The secret of the project
    /// has the new one, and `relaunchSecret` gives it to the apps that use it.
    pub fn renew_database_password(&self, name: &str, user: &str) -> Result<DatabaseUser, Error> {
        self.json("POST", &format!("/apps/{}/database/users/{}/password", segment(name), segment(user)), Query::new(), None::<&()>)
    }

    /// Add a role to a database, which gives its rights to several users.
    pub fn create_database_role(&self, name: &str, body: &DatabaseRoleCreate) -> Result<DatabaseUser, Error> {
        self.json("POST", &format!("/apps/{}/database/roles", segment(name)), Query::new(), Some(body))
    }

    /// Change what the users of a role may do.
    pub fn change_database_role(&self, name: &str, user: &str, body: &DatabaseRoleChange) -> Result<DatabaseUser, Error> {
        self.json("PATCH", &format!("/apps/{}/database/roles/{}", segment(name), segment(user)), Query::new(), Some(body))
    }

    /// Delete a role of a database.
    ///
    /// Its users stay, without what it gave them.
    pub fn delete_database_role(&self, name: &str, user: &str, options: &DeleteDatabaseRoleOptions) -> Result<(), Error> {
        let mut query = Query::new();
        query.add("give_to", options.give_to.as_ref());
        self.nothing("DELETE", &format!("/apps/{}/database/roles/{}", segment(name), segment(user)), query, None::<&()>)
    }

    /// List the versions of an app.
    pub fn list_releases(&self, name: &str) -> Result<ReleaseList, Error> {
        self.json("GET", &format!("/apps/{}/releases", segment(name)), Query::new(), None::<&()>)
    }

    /// Put an earlier version back online.
    ///
    /// Makes a new version from the image of the earlier one, which is only built
    /// again if it is gone. The settings of the container stay as they are today,
    /// and so does its data.
    pub fn restore_release(&self, name: &str, number: i64) -> Result<Release, Error> {
        self.json("POST", &format!("/apps/{}/releases/{}/restore", segment(name), number), Query::new(), None::<&()>)
    }

    /// Give up a version that waits or that is being built.
    pub fn cancel_release(&self, name: &str, number: i64) -> Result<Release, Error> {
        self.json("POST", &format!("/apps/{}/releases/{}/cancel", segment(name), number), Query::new(), None::<&()>)
    }

    /// Read the log of a version.
    ///
    /// Holds the clone, the build and what happened when it went online. The secrets
    /// of the build are hidden. With `follow`, answers with a server-sent event
    /// stream: each `log` event holds a LogLine, and an `end` event comes once
    /// nothing more will. The id of an event is the time of its line, for
    /// `Last-Event-ID`.
    pub fn get_release_log(&self, name: &str, number: i64) -> Result<LogList, Error> {
        self.json("GET", &format!("/apps/{}/releases/{}/log", segment(name), number), Query::new(), None::<&()>)
    }

    /// Read the same lines as getReleaseLog, then the next ones as they come.
    pub fn follow_release_log(&self, name: &str, number: i64) -> Result<Events<LogLine>, Error> {
        let mut query = Query::new();
        query.add("follow", Some(&true));
        self.stream("GET", &format!("/apps/{}/releases/{}/log", segment(name), number), query, None::<&()>)
    }

    /// Ask which images have a newer version.
    ///
    /// Downloads nothing. The registries learn which images the node has.
    pub fn check_images(&self) -> Result<StoredImageList, Error> {
        self.json("POST", "/stored-images/check", Query::new(), None::<&()>)
    }

    /// Suggest images for a new instance.
    ///
    /// For a container, searches Docker Hub: `ng` finds nginx, and `nginx:` its
    /// latest tags. What is typed is sent to Docker Hub. An image of another
    /// registry gives no suggestion, but can still be used.
    /// For a VM, filters the catalog of the server.
    pub fn list_images(&self, options: &ListImagesOptions) -> Result<ImageList, Error> {
        let mut query = Query::new();
        query.add("type", Some(&options.r#type));
        query.add("q", options.q.as_ref());
        self.json("GET", "/images", query, None::<&()>)
    }

    /// List what deserves a look.
    ///
    /// An alert ends by itself, once its cause is gone. The alerts that were
    /// seen come last.
    pub fn list_alerts(&self) -> Result<AlertList, Error> {
        self.json("GET", "/alerts", Query::new(), None::<&()>)
    }

    /// Tell that an alert is known.
    ///
    /// It is shown again if the problem changes, or comes back after it ended.
    pub fn hide_alert(&self, id: &str) -> Result<Alert, Error> {
        self.json("PUT", &format!("/alerts/{}/seen", segment(id)), Query::new(), None::<&()>)
    }

    /// Show an alert again.
    pub fn show_alert(&self, id: &str) -> Result<Alert, Error> {
        self.json("DELETE", &format!("/alerts/{}/seen", segment(id)), Query::new(), None::<&()>)
    }

    /// Tell what the alerts watch and how long the load is remembered.
    pub fn get_settings(&self) -> Result<Settings, Error> {
        self.json("GET", "/settings", Query::new(), None::<&()>)
    }

    /// Change some settings.
    ///
    /// A shorter history erases at once the measures that are older.
    pub fn change_settings(&self, body: &SettingsChange) -> Result<Settings, Error> {
        self.json("PATCH", "/settings", Query::new(), Some(body))
    }

    /// Tell what the node is exposed to, and what should be corrected.
    ///
    /// It looks at the ports that programs listen on, at the firewalls and at the
    /// settings of VirtualFleet, and changes nothing. From where a port can be reached is
    /// deduced from the node: a router or the firewall of a provider may refuse
    /// before it, or send it ports.
    pub fn get_security(&self) -> Result<Security, Error> {
        self.json("GET", "/security", Query::new(), None::<&()>)
    }

    /// Live with a point that should be corrected.
    ///
    /// It comes back among the others once its situation changes.
    pub fn accept_risk(&self, id: &str, body: &AcceptRiskBody) -> Result<SecurityPoint, Error> {
        self.json("PUT", &format!("/security/points/{}/acceptance", segment(id)), Query::new(), Some(body))
    }

    /// Put a point back among those to correct.
    pub fn reopen_risk(&self, id: &str) -> Result<SecurityPoint, Error> {
        self.json("DELETE", &format!("/security/points/{}/acceptance", segment(id)), Query::new(), None::<&()>)
    }

    /// Tell which version runs, and whether a newer one was published.
    ///
    /// It says what the last look found, and asks nobody.
    pub fn get_updates(&self) -> Result<Updates, Error> {
        self.json("GET", "/updates", Query::new(), None::<&()>)
    }

    /// Look for a new version now.
    ///
    /// The node reads the public list of the versions on `apt.virtualfleet.fr`, and
    /// sends nothing about itself. It works even without the daily look. When the list
    /// cannot be read, `error` says why. Nothing is installed.
    pub fn check_updates(&self) -> Result<Updates, Error> {
        self.json("POST", "/updates/check", Query::new(), None::<&()>)
    }

    /// Install the last version that was published.
    ///
    /// For an administrator who is logged in with their account: neither an API token nor
    /// the script of a routine can. They give their password again, and a code if their
    /// account has the double authentication. The node takes the version from
    /// `apt.virtualfleet.fr` only, then the server starts again: it does not answer for a
    /// while, and `attempt` in `GET /updates` says how it goes. When the new version does
    /// not answer after 5 minutes, the node goes back to the old one.
    ///
    /// It is refused while something works that a restart would interrupt: `busy` in the
    /// details of the error says what. During an update, every other change is refused.
    pub fn install_update(&self, body: &UpdateInstall) -> Result<Updates, Error> {
        self.json("POST", "/updates/install", Query::new(), Some(body))
    }

    /// Tell what installUpdate would do, changing nothing.
    pub fn plan_install_update(&self, body: &UpdateInstall) -> Result<Plan, Error> {
        let mut query = Query::new();
        query.add("dry_run", Some(&true));
        self.json("POST", "/updates/install", query, Some(body))
    }

    /// Tell what this node sends to the project.
    ///
    /// Nothing leaves without the agreement of an administrator. `report` is exactly what
    /// the weekly statistics would hold now, and `problem` shows what an error looks like.
    pub fn get_sharing(&self) -> Result<Sharing, Error> {
        self.json("GET", "/sharing", Query::new(), None::<&()>)
    }

    /// Agree to send the statistics or the errors, or stop.
    pub fn change_sharing(&self, body: &SharingChange) -> Result<Sharing, Error> {
        self.json("PATCH", "/sharing", Query::new(), Some(body))
    }

    /// Prepare a report about a problem.
    ///
    /// It holds the last lines of the log of VirtualFleet, and its last crash. The
    /// addresses, the names and the secrets that are recognized are hidden. Read it before
    /// you send it: nothing can find them all. Nothing leaves the node.
    pub fn draft_report(&self) -> Result<ReportDraft, Error> {
        self.json("GET", "/report", Query::new(), None::<&()>)
    }

    /// Send a report about a problem to the project.
    pub fn send_report(&self, body: &Report) -> Result<(), Error> {
        self.nothing("POST", "/report", Query::new(), Some(body))
    }

    /// Follow changes as they happen.
    ///
    /// A server-sent event stream. Each `data` line holds an Event. Nothing is
    /// replayed: list the instances after connecting.
    pub fn stream_events(&self) -> Result<Events<Event>, Error> {
        self.stream("GET", "/events", Query::new(), None::<&()>)
    }
}
