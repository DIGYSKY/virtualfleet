# Written by "make generate" from api/openapi.yaml. Do not edit.
from __future__ import annotations

from collections.abc import Iterator
from typing import Literal

from . import types as t
from ._core import Core, segment


class Client(Core):
    """One method for each operation of the API of VirtualFleet."""

    def get_access(
        self,
    ) -> t.Access:
        """Tell what the login page needs."""
        return self._json("GET", "/access")

    def get_session(
        self,
    ) -> t.Session:
        """Tell who the caller is, and what they may do."""
        return self._json("GET", "/session")

    def list_accounts(
        self,
    ) -> t.AccountList:
        """List the accounts."""
        return self._json("GET", "/accounts")

    def create_account(
        self,
        body: t.AccountCreate,
    ) -> t.Invitation:
        """Invite someone.

        The person chooses their password themselves, with the invitation.
        """
        return self._json("POST", "/accounts", body=body)

    def plan_create_account(
        self,
        body: t.AccountCreate,
    ) -> t.Plan:
        """Tell what createAccount would do, changing nothing."""
        return self._json("POST", "/accounts", body=body, query={"dry_run": True})

    def change_account(
        self,
        name: str,
        body: t.AccountChange,
    ) -> t.Account:
        """Change the role of an account.

        It applies at once, even to the consoles that are open.
        """
        return self._json("PATCH", f"/accounts/{segment(name)}", body=body)

    def plan_change_account(
        self,
        name: str,
        body: t.AccountChange,
    ) -> t.Plan:
        """Tell what changeAccount would do, changing nothing."""
        return self._json("PATCH", f"/accounts/{segment(name)}", body=body, query={"dry_run": True})

    def delete_account(
        self,
        name: str,
    ) -> None:
        """Remove an account, its sessions and its API tokens."""
        self._json("DELETE", f"/accounts/{segment(name)}")

    def plan_delete_account(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteAccount would do, changing nothing."""
        return self._json("DELETE", f"/accounts/{segment(name)}", query={"dry_run": True})

    def invite_again(
        self,
        name: str,
    ) -> t.Invitation:
        """Give an account a new invitation.

        For an invitation that expired, a forgotten password or a lost phone.
        The account works as before until the invitation is accepted.
        """
        return self._json("POST", f"/accounts/{segment(name)}/invitation")

    def plan_invite_again(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what inviteAgain would do, changing nothing."""
        return self._json("POST", f"/accounts/{segment(name)}/invitation", query={"dry_run": True})

    def list_tokens(
        self,
    ) -> t.TokenList:
        """List the API tokens."""
        return self._json("GET", "/tokens")

    def create_token(
        self,
        body: t.TokenCreate,
    ) -> t.TokenCreated:
        """Create an API token.

        It belongs to the account that creates it: it never has more rights than
        this account, and goes away with it.
        """
        return self._json("POST", "/tokens", body=body)

    def plan_create_token(
        self,
        body: t.TokenCreate,
    ) -> t.Plan:
        """Tell what createToken would do, changing nothing."""
        return self._json("POST", "/tokens", body=body, query={"dry_run": True})

    def delete_token(
        self,
        name: str,
    ) -> None:
        """Revoke an API token.

        It stops working at once, even for the streams that are open.
        """
        self._json("DELETE", f"/tokens/{segment(name)}")

    def plan_delete_token(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteToken would do, changing nothing."""
        return self._json("DELETE", f"/tokens/{segment(name)}", query={"dry_run": True})

    def list_approvals(
        self,
        *,
        status: t.ApprovalStatus | None = None,
    ) -> t.ApprovalList:
        """List what the AI agents ask for.

        An agent only sees what it asked for itself, and needs no role for it. Who
        is not an agent must be an administrator. What ended is kept for 30 days.
        """
        return self._json("GET", "/approvals", query={"status": status})

    def get_approval(
        self,
        id: str,
        *,
        wait: int | None = None,
    ) -> t.Approval:
        """Show what an AI agent asks for.

        `wait`: Seconds to wait for an answer, if there is none yet.
        """
        return self._json("GET", f"/approvals/{segment(id)}", query={"wait": wait})

    def accept_approval(
        self,
        id: str,
    ) -> t.Approval:
        """Let an AI agent do what it asks for.

        It is done at once, one time, in the name of the agent. `status` says how it
        went: `outdated` when the plan is no longer the one that was shown, and then
        nothing was done. Only for a person: no token can do it.
        """
        return self._json("POST", f"/approvals/{segment(id)}/accept")

    def refuse_approval(
        self,
        id: str,
        body: t.ApprovalRefusal | None = None,
    ) -> t.Approval:
        """Refuse what an AI agent asks for."""
        return self._json("POST", f"/approvals/{segment(id)}/refuse", body=body)

    def list_audit(
        self,
        *,
        q: str | None = None,
        action: list[str] | None = None,
        actor: str | None = None,
        actor_kind: t.ActorKind | None = None,
        result: t.AuditResult | None = None,
        before: int | None = None,
        limit: int | None = None,
    ) -> t.AuditList:
        """Tell who did what.

        Every request that changes something, every console, every login, and
        every request that a role does not allow. Entries are never modified, and
        are kept for a year.

        `q`: Only the entries that hold this text.
        `action`: With `q`, also the entries with one of these actions. Alone, only them.
        `actor`: Only what this actor did, by its name.
        `before`: Only the entries older than this one: the `next` of the previous page.
        """
        return self._json("GET", "/audit", query={"q": q, "action": action, "actor": actor, "actor_kind": actor_kind, "result": result, "before": before, "limit": limit})

    def get_node(
        self,
    ) -> t.Node:
        """Describe the node and its engines."""
        return self._json("GET", "/node")

    def get_load(
        self,
    ) -> t.Load:
        """Tell what the node and its instances use now.

        The load is measured every 15 seconds. This gives the latest measure.
        """
        return self._json("GET", "/load")

    def get_node_history(
        self,
        *,
        period: t.HistoryPeriod | None = None,
        until: str | None = None,
    ) -> t.History:
        """Tell what the node used.

        `period`: How far back to go. The further, the fewer the details: a point every
        15 seconds, 5 minutes, 2 hours or day.
        `until`: End of the period, now by default.
        """
        return self._json("GET", "/node/history", query={"period": period, "until": until})

    def get_storage_history(
        self,
        *,
        name: str,
        period: t.HistoryPeriod | None = None,
        until: str | None = None,
    ) -> t.History:
        """Tell how a storage filled up.

        `name`: As the load names it, such as `/`.
        `period`: How far back to go. The further, the fewer the details: a point every
        15 seconds, 5 minutes, 2 hours or day.
        `until`: End of the period, now by default.
        """
        return self._json("GET", "/storage/history", query={"name": name, "period": period, "until": until})

    def list_instances(
        self,
        *,
        type: t.InstanceType | None = None,
        group: str | None = None,
        ownership: t.Ownership | None = None,
    ) -> t.InstanceList:
        """List instances, managed or not.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("GET", "/instances", query={"type": type, "group": group, "ownership": ownership})

    def create_instance(
        self,
        body: t.InstanceCreate,
    ) -> t.Operation:
        """Create an instance and start it."""
        return self._json("POST", "/instances", body=body)

    def plan_create_instance(
        self,
        body: t.InstanceCreate,
    ) -> t.Plan:
        """Tell what createInstance would do, changing nothing."""
        return self._json("POST", "/instances", body=body, query={"dry_run": True})

    def get_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
    ) -> t.InstanceDetail:
        """Describe one instance.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("GET", f"/instances/{segment(name)}", query={"type": type})

    def delete_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        keep_volumes: bool | None = None,
        forget: bool | None = None,
    ) -> t.Operation:
        """Delete a managed instance.

        `type`: Needed only when an external VM and an external container share a name.
        `keep_volumes`: Keep the disks of a VM, or the volumes created for a container.
        `forget`: Only delete it from the state of VirtualFleet. For an instance inside another
        one, whose engine does not answer and may never do again.
        """
        return self._json("DELETE", f"/instances/{segment(name)}", query={"type": type, "keep_volumes": keep_volumes, "forget": forget})

    def plan_delete_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        keep_volumes: bool | None = None,
        forget: bool | None = None,
    ) -> t.Plan:
        """Tell what deleteInstance would do, changing nothing.

        `type`: Needed only when an external VM and an external container share a name.
        `keep_volumes`: Keep the disks of a VM, or the volumes created for a container.
        `forget`: Only delete it from the state of VirtualFleet. For an instance inside another
        one, whose engine does not answer and may never do again.
        """
        return self._json("DELETE", f"/instances/{segment(name)}", query={"dry_run": True, "type": type, "keep_volumes": keep_volumes, "forget": forget})

    def change_instance(
        self,
        name: str,
        body: t.InstanceChange,
        *,
        type: t.InstanceType | None = None,
        restart: bool | None = None,
        timeout: int | None = None,
    ) -> t.Operation:
        """Change the settings of a managed instance.

        `type`: Needed only when an external VM and an external container share a name.
        `restart`: Restart it if that is what it takes. Otherwise, a VM keeps its current
        settings until it starts again, and the change of a running container
        that must be recreated is refused.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("PATCH", f"/instances/{segment(name)}", body=body, query={"type": type, "restart": restart, "timeout": timeout})

    def plan_change_instance(
        self,
        name: str,
        body: t.InstanceChange,
        *,
        type: t.InstanceType | None = None,
        restart: bool | None = None,
        timeout: int | None = None,
    ) -> t.Plan:
        """Tell what changeInstance would do, changing nothing.

        `type`: Needed only when an external VM and an external container share a name.
        `restart`: Restart it if that is what it takes. Otherwise, a VM keeps its current
        settings until it starts again, and the change of a running container
        that must be recreated is refused.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("PATCH", f"/instances/{segment(name)}", body=body, query={"dry_run": True, "type": type, "restart": restart, "timeout": timeout})

    def clone_instance(
        self,
        name: str,
        body: t.InstanceClone,
        *,
        type: t.InstanceType | None = None,
    ) -> t.Operation:
        """Create an independent copy of a stopped instance, and start it.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("POST", f"/instances/{segment(name)}/clone", body=body, query={"type": type})

    def plan_clone_instance(
        self,
        name: str,
        body: t.InstanceClone,
        *,
        type: t.InstanceType | None = None,
    ) -> t.Plan:
        """Tell what cloneInstance would do, changing nothing.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("POST", f"/instances/{segment(name)}/clone", body=body, query={"dry_run": True, "type": type})

    def resolve_drift(
        self,
        name: str,
        body: t.DriftChoice,
        *,
        type: t.InstanceType | None = None,
    ) -> t.Operation | None:
        """Accept what changed outside VirtualFleet, or restore what was asked.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("POST", f"/instances/{segment(name)}/drift", body=body, query={"type": type})

    def plan_resolve_drift(
        self,
        name: str,
        body: t.DriftChoice,
        *,
        type: t.InstanceType | None = None,
    ) -> t.Plan:
        """Tell what resolveDrift would do, changing nothing.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("POST", f"/instances/{segment(name)}/drift", body=body, query={"dry_run": True, "type": type})

    def start_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
    ) -> t.Operation:
        """Start a managed instance.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("POST", f"/instances/{segment(name)}/start", query={"type": type})

    def plan_start_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
    ) -> t.Plan:
        """Tell what startInstance would do, changing nothing.

        `type`: Needed only when an external VM and an external container share a name.
        """
        return self._json("POST", f"/instances/{segment(name)}/start", query={"dry_run": True, "type": type})

    def stop_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        timeout: int | None = None,
    ) -> t.Operation:
        """Stop a managed instance, by force after a delay.

        `type`: Needed only when an external VM and an external container share a name.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/instances/{segment(name)}/stop", query={"type": type, "timeout": timeout})

    def plan_stop_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        timeout: int | None = None,
    ) -> t.Plan:
        """Tell what stopInstance would do, changing nothing.

        `type`: Needed only when an external VM and an external container share a name.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/instances/{segment(name)}/stop", query={"dry_run": True, "type": type, "timeout": timeout})

    def restart_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        timeout: int | None = None,
    ) -> t.Operation:
        """Stop then start a managed instance.

        `type`: Needed only when an external VM and an external container share a name.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/instances/{segment(name)}/restart", query={"type": type, "timeout": timeout})

    def plan_restart_instance(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        timeout: int | None = None,
    ) -> t.Plan:
        """Tell what restartInstance would do, changing nothing.

        `type`: Needed only when an external VM and an external container share a name.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/instances/{segment(name)}/restart", query={"dry_run": True, "type": type, "timeout": timeout})

    def get_setup_script(
        self,
        name: str,
    ) -> str:
        """Give the script that prepares a VM to run instances.

        A VM created with `inside` does this by itself on its first boot. One that
        got it later must run the script once, as root. It installs the engines
        that are missing, and gives this node alone access to them, without the
        network.
        """
        return self._text("GET", f"/instances/{segment(name)}/setup")

    def get_instance_history(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        period: t.HistoryPeriod | None = None,
        until: str | None = None,
    ) -> t.History:
        """Tell what an instance used.

        `type`: Needed only when an external VM and an external container share a name.
        `period`: How far back to go. The further, the fewer the details: a point every
        15 seconds, 5 minutes, 2 hours or day.
        `until`: End of the period, now by default.
        """
        return self._json("GET", f"/instances/{segment(name)}/history", query={"type": type, "period": period, "until": until})

    def get_logs(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        tail: int | None = None,
    ) -> t.LogList:
        """Read what a container wrote, or what the serial console of a VM showed.

        The serial console of a VM is recorded from the first time VirtualFleet starts
        it. Its lines have no time.

        Answers with the latest lines. With `follow`, answers with a server-sent
        event stream instead: each `log` event holds a LogLine, and the stream
        goes on through the restarts, until the instance is deleted. A client
        that connects again with the `Last-Event-ID` it got last receives the
        lines it has missed.

        `type`: Needed only when an external VM and an external container share a name.
        `tail`: How many of the latest lines to start with.
        """
        return self._json("GET", f"/instances/{segment(name)}/logs", query={"type": type, "tail": tail})

    def follow_logs(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
        tail: int | None = None,
    ) -> Iterator[t.LogLine]:
        """Read the same lines as getLogs, then the next ones as they come.

        `type`: Needed only when an external VM and an external container share a name.
        `tail`: How many of the latest lines to start with.
        """
        return self._stream("GET", f"/instances/{segment(name)}/logs", query={"follow": True, "type": type, "tail": tail})

    def get_scaling(
        self,
        name: str,
    ) -> t.Scaling:
        """Tell how many replicas a container has, and why."""
        return self._json("GET", f"/instances/{segment(name)}/scaling")

    def scale(
        self,
        name: str,
        body: t.ScalingChange,
    ) -> t.ScalingStarted:
        """Choose a number of replicas, or the rules that decide of it.

        A replica has the image, the settings and the volumes of its origin, but
        no published port: its traffic comes through an entrypoint. A container
        that writes on a volume is refused with `local_state`, unless `force`.
        """
        return self._json("PUT", f"/instances/{segment(name)}/scaling", body=body)

    def plan_scale(
        self,
        name: str,
        body: t.ScalingChange,
    ) -> t.Plan:
        """Tell what scale would do, changing nothing."""
        return self._json("PUT", f"/instances/{segment(name)}/scaling", body=body, query={"dry_run": True})

    def list_entrypoints(
        self,
    ) -> t.EntrypointList:
        """List the entrypoints with their traffic."""
        return self._json("GET", "/entrypoints")

    def create_entrypoint(
        self,
        body: t.EntrypointCreate,
    ) -> t.Entrypoint:
        """Open an entrypoint.

        Several HTTP or HTTPS entrypoints may share a port, each for its own
        domain. An automatic certificate means accepting the terms of the
        authority.
        """
        return self._json("POST", "/entrypoints", body=body)

    def plan_create_entrypoint(
        self,
        body: t.EntrypointCreate,
    ) -> t.Plan:
        """Tell what createEntrypoint would do, changing nothing."""
        return self._json("POST", "/entrypoints", body=body, query={"dry_run": True})

    def check_entrypoint(
        self,
        body: t.EntrypointChange,
        *,
        entrypoint: str | None = None,
    ) -> t.CheckList:
        """Try what an entrypoint needs, changing nothing.

        `entrypoint`: The entrypoint that would change. Absent for a new one.
        """
        return self._json("POST", "/entrypoints/check", body=body, query={"entrypoint": entrypoint})

    def get_entrypoint(
        self,
        name: str,
    ) -> t.Entrypoint:
        """Describe one entrypoint."""
        return self._json("GET", f"/entrypoints/{segment(name)}")

    def change_entrypoint(
        self,
        name: str,
        body: t.EntrypointChange,
    ) -> t.Entrypoint:
        """Change some of an entrypoint.

        The requests in progress go on.
        """
        return self._json("PATCH", f"/entrypoints/{segment(name)}", body=body)

    def plan_change_entrypoint(
        self,
        name: str,
        body: t.EntrypointChange,
    ) -> t.Plan:
        """Tell what changeEntrypoint would do, changing nothing."""
        return self._json("PATCH", f"/entrypoints/{segment(name)}", body=body, query={"dry_run": True})

    def delete_entrypoint(
        self,
        name: str,
    ) -> None:
        """Close an entrypoint.

        The instances stay.
        """
        self._json("DELETE", f"/entrypoints/{segment(name)}")

    def plan_delete_entrypoint(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteEntrypoint would do, changing nothing."""
        return self._json("DELETE", f"/entrypoints/{segment(name)}", query={"dry_run": True})

    def renew_certificate(
        self,
        name: str,
    ) -> t.Entrypoint:
        """Ask at once for a new automatic certificate.

        VirtualFleet does it alone when a third of the validity is left, and tries again after a failure.
        """
        return self._json("POST", f"/entrypoints/{segment(name)}/certificate")

    def get_entrypoint_history(
        self,
        name: str,
        *,
        period: t.HistoryPeriod | None = None,
        until: str | None = None,
    ) -> t.History:
        """Tell what traffic an entrypoint had.

        `period`: How far back to go. The further, the fewer the details: a point every
        15 seconds, 5 minutes, 2 hours or day.
        `until`: End of the period, now by default.
        """
        return self._json("GET", f"/entrypoints/{segment(name)}/history", query={"period": period, "until": until})

    def get_entrypoint_visits(
        self,
        name: str,
        *,
        period: t.VisitSpan | None = None,
    ) -> t.Visits:
        """Tell who visited an entrypoint.

        Only what was counted while `visits` was on. The address of a visitor is never
        kept: a fingerprint stands for it, which means nothing on another entrypoint.

        `period`: The last days, today included, in the time zone of the node.
        """
        return self._json("GET", f"/entrypoints/{segment(name)}/visits", query={"period": period})

    def erase_entrypoint_visits(
        self,
        name: str,
    ) -> None:
        """Forget every visitor of an entrypoint.

        Nothing gives them back. The fingerprints then change.
        """
        self._json("DELETE", f"/entrypoints/{segment(name)}/visits")

    def plan_erase_entrypoint_visits(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what eraseEntrypointVisits would do, changing nothing."""
        return self._json("DELETE", f"/entrypoints/{segment(name)}/visits", query={"dry_run": True})

    def get_entrypoint_visitor(
        self,
        name: str,
        visitor: str,
        *,
        period: t.VisitSpan | None = None,
    ) -> t.VisitTrail:
        """Tell which pages a visitor saw, in order.

        `period`: The last days, today included, in the time zone of the node.
        """
        return self._json("GET", f"/entrypoints/{segment(name)}/visits/{segment(visitor)}", query={"period": period})

    def pause_instance(
        self,
        name: str,
        instance: str,
    ) -> t.Entrypoint:
        """Send nothing more to an instance.

        It finishes the requests it has. The instance goes on running.
        """
        return self._json("PUT", f"/entrypoints/{segment(name)}/instances/{segment(instance)}/paused")

    def resume_instance(
        self,
        name: str,
        instance: str,
    ) -> t.Entrypoint:
        """Send requests to an instance again."""
        return self._json("DELETE", f"/entrypoints/{segment(name)}/instances/{segment(instance)}/paused")

    def list_operations(
        self,
        *,
        limit: int | None = None,
    ) -> t.OperationList:
        """List the latest operations on every instance."""
        return self._json("GET", "/operations", query={"limit": limit})

    def get_operation(
        self,
        id: str,
        *,
        wait: int | None = None,
    ) -> t.Operation:
        """Follow an operation.

        `wait`: Wait up to this many seconds for the operation to end.
        """
        return self._json("GET", f"/operations/{segment(id)}", query={"wait": wait})

    def check_adoption(
        self,
        body: t.AdoptionCreate,
    ) -> t.AdoptionPlan:
        """Tell what adopting instances would do, changing nothing."""
        return self._json("POST", "/adoptions/check", body=body)

    def list_adoptions(
        self,
    ) -> t.AdoptionList:
        """List the latest adoptions."""
        return self._json("GET", "/adoptions")

    def adopt_instances(
        self,
        body: t.AdoptionCreate,
    ) -> t.Adoption:
        """Take over instances that VirtualFleet did not create.

        Docker cannot mark a container that exists: an identical one takes its
        place, with the same volumes. The old ones stay on the node, stopped,
        until every new one works. A VM is marked while it runs.
        """
        return self._json("POST", "/adoptions", body=body)

    def get_adoption(
        self,
        id: str,
    ) -> t.Adoption:
        """Follow an adoption."""
        return self._json("GET", f"/adoptions/{segment(id)}")

    def retry_adoption(
        self,
        id: str,
    ) -> t.Adoption:
        """Try again the step that failed."""
        return self._json("POST", f"/adoptions/{segment(id)}/retry")

    def undo_adoption(
        self,
        id: str,
    ) -> t.Adoption:
        """Put every instance back as it was.

        Possible until the old containers are deleted, once everything works.
        """
        return self._json("POST", f"/adoptions/{segment(id)}/undo")

    def list_networks(
        self,
    ) -> t.NetworkList:
        """List the networks of every engine."""
        return self._json("GET", "/networks")

    def create_network(
        self,
        body: t.NetworkCreate,
    ) -> t.Network:
        """Create a network for VMs or for containers.

        The configuration of the node itself does not change: a bridge on the
        local network shares a card of the node, or uses a bridge it already has.
        """
        return self._json("POST", "/networks", body=body)

    def plan_create_network(
        self,
        body: t.NetworkCreate,
    ) -> t.Plan:
        """Tell what createNetwork would do, changing nothing."""
        return self._json("POST", "/networks", body=body, query={"dry_run": True})

    def delete_network(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
    ) -> None:
        """Delete a network that no instance uses.

        `type`: Needed only when Docker and libvirt both have a network with this name.
        """
        self._json("DELETE", f"/networks/{segment(name)}", query={"type": type})

    def plan_delete_network(
        self,
        name: str,
        *,
        type: t.InstanceType | None = None,
    ) -> t.Plan:
        """Tell what deleteNetwork would do, changing nothing.

        `type`: Needed only when Docker and libvirt both have a network with this name.
        """
        return self._json("DELETE", f"/networks/{segment(name)}", query={"dry_run": True, "type": type})

    def get_firewall(
        self,
    ) -> t.Firewall:
        """Read the firewall of the node.

        It is the one that protects the node itself and the ports that containers publish,
        held by UFW or by nftables. `others` are the rules of other programs, such as
        Docker, libvirt or fail2ban: they still apply, and VirtualFleet never changes
        them. Neither an API token nor the script of a routine can read it.
        """
        return self._json("GET", "/firewall")

    def change_firewall(
        self,
        body: t.FirewallChange,
    ) -> t.Firewall:
        """Try another firewall.

        For an administrator who is logged in with their account, who gives their password
        again, and a code if their account has the double authentication, or for the socket
        of the node. The whole configuration replaces the one of `revision`: `outdated`
        means that the rules changed in the meantime.

        The change applies at once, for 2 minutes only. Without `POST /firewall/keep`
        through a new connection, the node undoes it, even if VirtualFleet or the node
        itself stops.
        """
        return self._json("PUT", "/firewall", body=body)

    def check_firewall(
        self,
        body: t.FirewallChange,
    ) -> t.FirewallPlan:
        """Tell what another firewall would close.

        It changes nothing, and refuses what `PUT /firewall` would refuse. It needs no password.
        """
        return self._json("POST", "/firewall/check", body=body)

    def keep_firewall(
        self,
        body: t.FirewallAnswer,
    ) -> t.Firewall:
        """Keep the change that is tried.

        Only through a connection that opened after the change: what was open before shows
        nothing, since a firewall does not stop it. Else the answer is `old_connection`, and
        the server closes this one: ask again. Through the socket of the node, it takes a
        session that opened after the change.
        """
        return self._json("POST", "/firewall/keep", body=body)

    def undo_firewall(
        self,
        body: t.FirewallAnswer,
    ) -> t.Firewall:
        """Undo the change that is tried."""
        return self._json("POST", "/firewall/undo", body=body)

    def translate_firewall(
        self,
        *,
        driver: str,
    ) -> t.TranslateFirewallResult:
        """Tell what another program would take of the firewall.

        It changes nothing. Send `config` to `PUT /firewall` to go on.
        """
        return self._json("GET", "/firewall/translation", query={"driver": driver})

    def get_firewall_log(
        self,
    ) -> t.GetFirewallLogResult:
        """Read what the firewall wrote in the journal of the node."""
        return self._json("GET", "/firewall/log")

    def list_bridges(
        self,
    ) -> t.BridgeList:
        """List the bridges that VirtualFleet made on the node."""
        return self._json("GET", "/bridges")

    def create_bridge(
        self,
        body: t.BridgeCreate,
    ) -> t.BridgeList:
        """Put a network card of the node in a bridge.

        The bridge takes the addresses of the card, so that the node and the VMs of the
        local network reach each other. The network of the node stops for a few
        seconds. The change is then a trial: it is undone after two minutes unless
        someone keeps it, and if the node starts again.
        """
        return self._json("POST", "/bridges", body=body)

    def plan_create_bridge(
        self,
        body: t.BridgeCreate,
    ) -> t.Plan:
        """Tell what createBridge would do, changing nothing."""
        return self._json("POST", "/bridges", body=body, query={"dry_run": True})

    def delete_bridge(
        self,
        name: str,
    ) -> t.BridgeList:
        """Give the addresses of a bridge back to its card.

        It is a trial too, as for `createBridge`.
        """
        return self._json("DELETE", f"/bridges/{segment(name)}")

    def plan_delete_bridge(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteBridge would do, changing nothing."""
        return self._json("DELETE", f"/bridges/{segment(name)}", query={"dry_run": True})

    def keep_bridge(
        self,
        name: str,
    ) -> t.BridgeList:
        """Keep a change of the network.

        The request proves that the node still answers. It must come from the network that has to reach it.
        """
        return self._json("POST", f"/bridges/{segment(name)}/keep")

    def undo_bridge(
        self,
        name: str,
    ) -> t.BridgeList:
        """Undo a change of the network without waiting."""
        return self._json("POST", f"/bridges/{segment(name)}/undo")

    def list_volumes(
        self,
    ) -> t.VolumeList:
        """List container volumes and VM disks."""
        return self._json("GET", "/volumes")

    def create_volume(
        self,
        body: t.VolumeCreate,
    ) -> t.Volume:
        """Make a container volume that several instances can use, and that stays after them."""
        return self._json("POST", "/volumes", body=body)

    def plan_create_volume(
        self,
        body: t.VolumeCreate,
    ) -> t.Plan:
        """Tell what createVolume would do, changing nothing."""
        return self._json("POST", "/volumes", body=body, query={"dry_run": True})

    def delete_volume(
        self,
        name: str,
        *,
        pool: str | None = None,
    ) -> None:
        """Delete a volume that no instance uses, with what it holds unless its files are in a pool of containers.

        `pool`: The storage pool of a VM disk. Optional for a container volume.
        """
        self._json("DELETE", f"/volumes/{segment(name)}", query={"pool": pool})

    def plan_delete_volume(
        self,
        name: str,
        *,
        pool: str | None = None,
    ) -> t.Plan:
        """Tell what deleteVolume would do, changing nothing.

        `pool`: The storage pool of a VM disk. Optional for a container volume.
        """
        return self._json("DELETE", f"/volumes/{segment(name)}", query={"dry_run": True, "pool": pool})

    def list_pools(
        self,
    ) -> t.PoolList:
        """List the storage pools for VM disks."""
        return self._json("GET", "/pools")

    def create_pool(
        self,
        body: t.PoolCreate,
    ) -> t.Pool:
        """Keep VM disks in another directory of the node."""
        return self._json("POST", "/pools", body=body)

    def plan_create_pool(
        self,
        body: t.PoolCreate,
    ) -> t.Plan:
        """Tell what createPool would do, changing nothing."""
        return self._json("POST", "/pools", body=body, query={"dry_run": True})

    def delete_pool(
        self,
        name: str,
    ) -> None:
        """Forget an empty storage pool.

        Its directory stays.
        """
        self._json("DELETE", f"/pools/{segment(name)}")

    def plan_delete_pool(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deletePool would do, changing nothing."""
        return self._json("DELETE", f"/pools/{segment(name)}", query={"dry_run": True})

    def list_stored_images(
        self,
    ) -> t.StoredImageList:
        """List the images that the node keeps."""
        return self._json("GET", "/stored-images")

    def fetch_image(
        self,
        body: t.ImageFetch,
    ) -> None:
        """Download the latest version of an image.

        The download goes on in the background: the list of images shows it. The
        instances that exist keep the version they have.
        """
        self._json("POST", "/stored-images", body=body)

    def delete_image(
        self,
        *,
        type: t.InstanceType,
        id: str,
    ) -> None:
        """Delete an image that no instance uses.

        `id`: The one that the list gives.
        """
        self._json("DELETE", "/stored-images", query={"type": type, "id": id})

    def plan_delete_image(
        self,
        *,
        type: t.InstanceType,
        id: str,
    ) -> t.Plan:
        """Tell what deleteImage would do, changing nothing.

        `id`: The one that the list gives.
        """
        return self._json("DELETE", "/stored-images", query={"dry_run": True, "type": type, "id": id})

    def update_image(
        self,
        body: t.ImageRenewal,
    ) -> t.OperationList:
        """Replace the containers that do not run the latest version of an image.

        Downloads the latest version, then replaces each of these containers by
        another one, made from it, with the same settings and volumes. The files
        outside its volumes are lost. The old container comes back if the new one
        does not start. Containers that are told never to download their image
        are left alone. Only the containers of the node are concerned.
        """
        return self._json("POST", "/stored-images/update", body=body)

    def plan_update_image(
        self,
        body: t.ImageRenewal,
    ) -> t.Plan:
        """Tell what updateImage would do, changing nothing."""
        return self._json("POST", "/stored-images/update", body=body, query={"dry_run": True})

    def delete_old_images(
        self,
    ) -> None:
        """Delete the old versions of images that no instance uses.

        Those whose `update` is `old`. An image that was built here is one of them
        once another build took its name.
        """
        self._json("DELETE", "/stored-images/old")

    def plan_delete_old_images(
        self,
    ) -> t.Plan:
        """Tell what deleteOldImages would do, changing nothing."""
        return self._json("DELETE", "/stored-images/old", query={"dry_run": True})

    def list_build_cache(
        self,
    ) -> t.BuildCacheList:
        """Tell the room that the cache of the builds takes.

        Docker keeps the result of each step of a build, for the next ones to go
        faster. The node comes first, then the VM of each project that has one.
        """
        return self._json("GET", "/build-cache")

    def clear_build_cache(
        self,
        *,
        project: str | None = None,
        all: bool | None = None,
    ) -> None:
        """Clear the cache of the builds.

        Only what the builds of VirtualFleet left, unless `all` is true. The next
        builds take longer. The images and the versions online stay. It is refused
        while a version is being built.

        `project`: The one whose VM to clear, or nothing for the node.
        `all`: Also what was built without VirtualFleet, or before it kept track of the cache.
        """
        self._json("DELETE", "/build-cache", query={"project": project, "all": all})

    def plan_clear_build_cache(
        self,
        *,
        project: str | None = None,
        all: bool | None = None,
    ) -> t.Plan:
        """Tell what clearBuildCache would do, changing nothing.

        `project`: The one whose VM to clear, or nothing for the node.
        `all`: Also what was built without VirtualFleet, or before it kept track of the cache.
        """
        return self._json("DELETE", "/build-cache", query={"dry_run": True, "project": project, "all": all})

    def list_registries(
        self,
    ) -> t.RegistryList:
        """List the accounts of the registries of images.

        Their passwords never come out.
        """
        return self._json("GET", "/registries")

    def set_registry(
        self,
        name: str,
        body: t.RegistryChange,
    ) -> t.Registry:
        """Give the account that opens a registry.

        The name is the address of the registry, such as `ghcr.io`, or `docker.io`
        for Docker Hub. VirtualFleet logs in first, and keeps nothing if that fails. The
        account replaces the one that was there. Every image of this registry is
        then downloaded with it.
        """
        return self._json("PUT", f"/registries/{segment(name)}", body=body)

    def delete_registry(
        self,
        name: str,
    ) -> None:
        """Forget the account of a registry.

        The images that the node has stay, and so do the instances.
        """
        self._json("DELETE", f"/registries/{segment(name)}")

    def plan_delete_registry(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteRegistry would do, changing nothing."""
        return self._json("DELETE", f"/registries/{segment(name)}", query={"dry_run": True})

    def list_groups(
        self,
    ) -> t.GroupList:
        """List the groups, with what their instances ask for."""
        return self._json("GET", "/groups")

    def create_group(
        self,
        body: t.GroupCreate,
    ) -> t.Group:
        """Create a group.

        A group gives its instances a usual network and pool, quotas, and maybe a
        network of their own. A project makes the group of its name by itself.
        """
        return self._json("POST", "/groups", body=body)

    def get_group(
        self,
        name: str,
    ) -> t.Group:
        """Describe one group."""
        return self._json("GET", f"/groups/{segment(name)}")

    def change_group(
        self,
        name: str,
        body: t.GroupChange,
        *,
        restart: bool | None = None,
        timeout: int | None = None,
    ) -> t.GroupChanged:
        """Change the rules of a group.

        The usual network and pool only count for the next instances. With another
        isolation, those that exist change of network, which stops them for a while.

        `restart`: Accept that instances stop for a while. Without it, a change that takes this is refused.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("PATCH", f"/groups/{segment(name)}", body=body, query={"restart": restart, "timeout": timeout})

    def plan_change_group(
        self,
        name: str,
        body: t.GroupChange,
        *,
        restart: bool | None = None,
        timeout: int | None = None,
    ) -> t.Plan:
        """Tell what changeGroup would do, changing nothing.

        `restart`: Accept that instances stop for a while. Without it, a change that takes this is refused.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("PATCH", f"/groups/{segment(name)}", body=body, query={"dry_run": True, "restart": restart, "timeout": timeout})

    def delete_group(
        self,
        name: str,
    ) -> None:
        """Delete a group that has no instance."""
        self._json("DELETE", f"/groups/{segment(name)}")

    def copy_group(
        self,
        name: str,
        body: t.GroupCopy,
    ) -> t.GroupChanged:
        """Make a group like another one, with a copy of its instances.

        The originals must be stopped. `lab-web` becomes `essai-web` in the group
        `essai`, and so does `web`. On an isolated network, each copy also answers to
        the name of its original. The entrypoints and the replicas are not copied.
        """
        return self._json("POST", f"/groups/{segment(name)}/copy", body=body)

    def plan_copy_group(
        self,
        name: str,
        body: t.GroupCopy,
    ) -> t.Plan:
        """Tell what copyGroup would do, changing nothing."""
        return self._json("POST", f"/groups/{segment(name)}/copy", body=body, query={"dry_run": True})

    def start_group(
        self,
        name: str,
    ) -> t.OperationList:
        """Start the instances of a group, in order.

        Each one waits for those that its settings name in `after`, until they are
        ready, then for its `delay`. When one fails, those that wait for it do not
        start.
        """
        return self._json("POST", f"/groups/{segment(name)}/start")

    def plan_start_group(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what startGroup would do, changing nothing."""
        return self._json("POST", f"/groups/{segment(name)}/start", query={"dry_run": True})

    def stop_group(
        self,
        name: str,
        *,
        timeout: int | None = None,
    ) -> t.OperationList:
        """Stop the instances of a group, in the opposite order.

        A failure does not keep the others from stopping.

        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/groups/{segment(name)}/stop", query={"timeout": timeout})

    def plan_stop_group(
        self,
        name: str,
        *,
        timeout: int | None = None,
    ) -> t.Plan:
        """Tell what stopGroup would do, changing nothing.

        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/groups/{segment(name)}/stop", query={"dry_run": True, "timeout": timeout})

    def restart_group(
        self,
        name: str,
        *,
        timeout: int | None = None,
    ) -> t.OperationList:
        """Restart the running instances of a group, one at a time.

        In the same order as a start, without the delays.

        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/groups/{segment(name)}/restart", query={"timeout": timeout})

    def plan_restart_group(
        self,
        name: str,
        *,
        timeout: int | None = None,
    ) -> t.Plan:
        """Tell what restartGroup would do, changing nothing.

        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/groups/{segment(name)}/restart", query={"dry_run": True, "timeout": timeout})

    def list_secrets(
        self,
        *,
        group: str | None = None,
    ) -> t.SharedSecretList:
        """List the secrets that the groups share, with what uses them.

        For the administrators. Their values never are in it.

        `group`: Those of all the groups when absent.
        """
        return self._json("GET", "/secrets", query={"group": group})

    def create_secret(
        self,
        name: str,
        body: t.SharedSecretCreate,
    ) -> t.SharedSecret:
        """Give a secret to a group.

        Its containers use it with `env_secrets` or `file_secrets`, and the apps of its project with
        `shared_secrets`: they name the secret, instead of a value. The project `shop`
        has the secrets of the group `shop`.
        """
        return self._json("POST", f"/groups/{segment(name)}/secrets", body=body)

    def get_secret(
        self,
        name: str,
        secret: str,
    ) -> t.SharedSecret:
        """Describe a secret, with what uses it."""
        return self._json("GET", f"/groups/{segment(name)}/secrets/{segment(secret)}")

    def change_secret(
        self,
        name: str,
        secret: str,
        body: t.SharedSecretChange,
    ) -> t.SharedSecret:
        """Change the value of a secret, or its description.

        What uses the secret keeps the earlier value, and is `stale`, until it is
        relaunched.
        """
        return self._json("PATCH", f"/groups/{segment(name)}/secrets/{segment(secret)}", body=body)

    def delete_secret(
        self,
        name: str,
        secret: str,
    ) -> None:
        """Delete a secret that nothing uses."""
        self._json("DELETE", f"/groups/{segment(name)}/secrets/{segment(secret)}")

    def read_secret(
        self,
        name: str,
        secret: str,
    ) -> t.SharedSecretValue:
        """Read the value of a secret.

        For the administrators, and written in the audit log.
        """
        return self._json("GET", f"/groups/{segment(name)}/secrets/{segment(secret)}/value")

    def relaunch_secret(
        self,
        name: str,
        secret: str,
        body: t.SecretRelaunch | None = None,
        *,
        restart: bool | None = None,
        timeout: int | None = None,
    ) -> t.SecretRelaunched:
        """Give the value of a secret to what has an earlier one.

        The containers are made again, with the same volumes. The apps get a new
        version, of the commit that is online.

        `restart`: Accept that containers stop for a while. Without it, a relaunch that takes this is refused.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/groups/{segment(name)}/secrets/{segment(secret)}/relaunch", body=body, query={"restart": restart, "timeout": timeout})

    def plan_relaunch_secret(
        self,
        name: str,
        secret: str,
        body: t.SecretRelaunch | None = None,
        *,
        restart: bool | None = None,
        timeout: int | None = None,
    ) -> t.Plan:
        """Tell what relaunchSecret would do, changing nothing.

        `restart`: Accept that containers stop for a while. Without it, a relaunch that takes this is refused.
        `timeout`: Seconds to wait for a clean stop before forcing it. To stop with 0 an
        instance that is already stopping forces it at once.
        """
        return self._json("POST", f"/groups/{segment(name)}/secrets/{segment(secret)}/relaunch", body=body, query={"dry_run": True, "restart": restart, "timeout": timeout})

    def list_scripts(
        self,
    ) -> t.ScriptList:
        """List the scripts that a new VM can run."""
        return self._json("GET", "/scripts")

    def set_script(
        self,
        name: str,
        body: t.ScriptChange,
    ) -> t.Script:
        """Add a script, or replace the one of this name.

        Lowercase letters, digits and dashes. A VM runs it as root. Comments at its top
        say which values it asks for, and gets as variables of its environment:

        # vf-input DOMAIN: the domain of the site
        # vf-input PORT=8080: the port that it listens on
        # vf-secret TOKEN: opens the account

        A value is required, unless `=` follows its name, with a default or nothing.
        The VMs that already have the script do not change.
        """
        return self._json("PUT", f"/scripts/{segment(name)}", body=body)

    def delete_script(
        self,
        name: str,
    ) -> None:
        """Delete a script.

        The VMs that ran it do not change.
        """
        self._json("DELETE", f"/scripts/{segment(name)}")

    def plan_delete_script(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteScript would do, changing nothing."""
        return self._json("DELETE", f"/scripts/{segment(name)}", query={"dry_run": True})

    def retry_scripts(
        self,
        name: str,
    ) -> t.ScriptRunList:
        """Run the script that failed again, then those that follow it.

        With the text and the values that the VM was created with.
        """
        return self._json("POST", f"/instances/{segment(name)}/scripts/retry")

    def get_script_log(
        self,
        name: str,
        number: int,
    ) -> t.LogList:
        """Read what a script printed in a new VM.

        The secrets that it was given are hidden. `follow` works as it does for the log
        of a version.
        """
        return self._json("GET", f"/instances/{segment(name)}/scripts/{segment(number)}/log")

    def follow_script_log(
        self,
        name: str,
        number: int,
    ) -> Iterator[t.LogLine]:
        """Read the same lines as getScriptLog, then the next ones as they come."""
        return self._stream("GET", f"/instances/{segment(name)}/scripts/{segment(number)}/log", query={"follow": True})

    def list_routines(
        self,
    ) -> t.RoutineList:
        """List the scripts that run by themselves.

        Only an administrator sees their text and their values.
        """
        return self._json("GET", "/routines")

    def get_routine(
        self,
        name: str,
    ) -> t.Routine:
        """Show a routine.

        Only an administrator sees its text and its values.
        """
        return self._json("GET", f"/routines/{segment(name)}")

    def set_routine(
        self,
        name: str,
        body: t.RoutineChange,
    ) -> t.Routine:
        """Add a routine, or replace the one of this name.

        A routine is a script that runs at fixed times, when something happens or when
        someone asks. It never runs on the node itself: it has a container of its own, which
        goes away with it, or it runs in an instance. Its text asks for values as the
        scripts of the VMs do. A secret that is absent keeps its value.

        Its environment also has `VF_ROUTINE`, `VF_CAUSE` and, for an event, `VF_EVENT`
        with what suits it: `VF_MESSAGE`, `VF_ALERT`, `VF_INSTANCE`, `VF_APP`,
        `VF_PROJECT`, `VF_VERSION`, `VF_COMMIT`, `VF_ENTRYPOINT`, `VF_BACKUP` and
        `VF_ERROR`.
        """
        return self._json("PUT", f"/routines/{segment(name)}", body=body)

    def delete_routine(
        self,
        name: str,
    ) -> None:
        """Delete a routine, with the logs of its executions."""
        self._json("DELETE", f"/routines/{segment(name)}")

    def plan_delete_routine(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteRoutine would do, changing nothing."""
        return self._json("DELETE", f"/routines/{segment(name)}", query={"dry_run": True})

    def run_routine(
        self,
        name: str,
    ) -> t.Execution:
        """Run a routine now, even a paused one."""
        return self._json("POST", f"/routines/{segment(name)}/run")

    def list_executions(
        self,
        name: str,
    ) -> t.ExecutionList:
        """List the last 100 executions of a routine."""
        return self._json("GET", f"/routines/{segment(name)}/executions")

    def cancel_execution(
        self,
        name: str,
        number: int,
    ) -> None:
        """Stop an execution, or take it out of the queue."""
        self._json("POST", f"/routines/{segment(name)}/executions/{segment(number)}/cancel")

    def get_execution_log(
        self,
        name: str,
        number: int,
    ) -> t.LogList:
        """Read what a routine printed.

        The secrets that it was given are hidden. `follow` works as it does for the log
        of a version.
        """
        return self._json("GET", f"/routines/{segment(name)}/executions/{segment(number)}/log")

    def follow_execution_log(
        self,
        name: str,
        number: int,
    ) -> Iterator[t.LogLine]:
        """Read the same lines as getExecutionLog, then the next ones as they come."""
        return self._stream("GET", f"/routines/{segment(name)}/executions/{segment(number)}/log", query={"follow": True})

    def back_up_instance(
        self,
        name: str,
        body: t.BackupCreate,
    ) -> t.Backup:
        """Save an instance and its data.

        The backup waits for its turn: VirtualFleet makes one at a time. Nothing else changes
        the instance meanwhile.
        """
        return self._json("POST", f"/instances/{segment(name)}/backups", body=body)

    def list_snapshots(
        self,
        *,
        instance: str | None = None,
    ) -> t.SnapshotList:
        """List the snapshots of the VMs, newest first."""
        return self._json("GET", "/snapshots", query={"instance": instance})

    def add_snapshot(
        self,
        name: str,
        body: t.SnapshotCreate,
    ) -> t.Operation:
        """Keep the disks of a VM as they are now, to go back to them.

        The VM goes on, and its memory is not kept. The snapshot is on the same disk as the
        VM: only a backup protects from its loss.
        """
        return self._json("POST", f"/instances/{segment(name)}/snapshots", body=body)

    def delete_snapshot(
        self,
        name: str,
        snapshot: str,
    ) -> t.Operation:
        """Delete a snapshot.

        What the VM holds now does not change.
        """
        return self._json("DELETE", f"/instances/{segment(name)}/snapshots/{segment(snapshot)}")

    def plan_delete_snapshot(
        self,
        name: str,
        snapshot: str,
    ) -> t.Plan:
        """Tell what deleteSnapshot would do, changing nothing."""
        return self._json("DELETE", f"/instances/{segment(name)}/snapshots/{segment(snapshot)}", query={"dry_run": True})

    def revert_snapshot(
        self,
        name: str,
        snapshot: str,
        body: t.SnapshotRevert,
    ) -> t.Operation:
        """Give a VM the disks and the settings that it had.

        The VM stops. What it holds now is first kept in another snapshot, for a week.
        """
        return self._json("POST", f"/instances/{segment(name)}/snapshots/{segment(snapshot)}/revert", body=body)

    def plan_revert_snapshot(
        self,
        name: str,
        snapshot: str,
        body: t.SnapshotRevert,
    ) -> t.Plan:
        """Tell what revertSnapshot would do, changing nothing."""
        return self._json("POST", f"/instances/{segment(name)}/snapshots/{segment(snapshot)}/revert", body=body, query={"dry_run": True})

    def list_backups(
        self,
        *,
        instance: str | None = None,
        destination: str | None = None,
        schedule: str | None = None,
    ) -> t.BackupList:
        """List the backups, newest first.

        `instance`: Only those of this instance.
        """
        return self._json("GET", "/backups", query={"instance": instance, "destination": destination, "schedule": schedule})

    def get_backup(
        self,
        id: str,
    ) -> t.Backup:
        """Get a backup."""
        return self._json("GET", f"/backups/{segment(id)}")

    def delete_backup(
        self,
        id: str,
    ) -> None:
        """Delete a backup for good, or cancel the one that has not ended."""
        self._json("DELETE", f"/backups/{segment(id)}")

    def plan_delete_backup(
        self,
        id: str,
    ) -> t.Plan:
        """Tell what deleteBackup would do, changing nothing."""
        return self._json("DELETE", f"/backups/{segment(id)}", query={"dry_run": True})

    def restore_backup(
        self,
        id: str,
        body: t.BackupRestore,
    ) -> t.Operation:
        """Give the data of a backup back.

        Without a name, they replace what the instance holds, and so do its settings. The
        instance stops, its present data are saved for a week, and the backup is read to
        its end before anything goes. When the instance is gone, or when a name says so,
        the backup makes a new instance.

        With `export`, only the database of the instance is replaced, by the export of the
        backup. It keeps its settings and goes on, perhaps in a newer version than the one
        that was saved.

        With `file`, only this file or this directory goes back where it was. The instance
        does not stop, and what it made since stays.
        """
        return self._json("POST", f"/backups/{segment(id)}/restore", body=body)

    def plan_restore_backup(
        self,
        id: str,
        body: t.BackupRestore,
    ) -> t.Plan:
        """Tell what restoreBackup would do, changing nothing."""
        return self._json("POST", f"/backups/{segment(id)}/restore", body=body, query={"dry_run": True})

    def download_backup_export(
        self,
        id: str,
    ) -> bytes:
        """Download the export of a backup.

        What the instance gave just before the backup, no longer encrypted. The answer is cut when the backup is damaged.
        """
        return self._bytes("GET", f"/backups/{segment(id)}/export")

    def list_backup_files(
        self,
        id: str,
        *,
        path: str | None = None,
    ) -> t.BackupFiles:
        """List a directory of a backup.

        Of a container only. The paths are those that it has. A backup made before
        VirtualFleet kept the list of the files is `unread`: `POST` reads it to its end.

        `path`: As the container has it, such as /data/notes. By default, where its volumes are.
        """
        return self._json("GET", f"/backups/{segment(id)}/files", query={"path": path})

    def read_backup_files(
        self,
        id: str,
    ) -> t.BackupFiles:
        """Read a backup to its end, to know its files.

        It goes on in the background. A server that stops meanwhile forgets it.
        """
        return self._json("POST", f"/backups/{segment(id)}/files")

    def download_backup_file(
        self,
        id: str,
        *,
        path: str | None = None,
    ) -> bytes:
        """Download a file of a backup, or a directory in a tar archive.

        No longer encrypted. The answer is cut when the backup is damaged.

        `path`: As the container has it, such as /data/notes. By default, where its volumes are.
        """
        return self._bytes("GET", f"/backups/{segment(id)}/files/content", query={"path": path})

    def check_backup(
        self,
        id: str,
    ) -> t.Backup:
        """Read a backup again, to make sure that it is not damaged.

        In the background. `checked_at` and `error` then say what was found.
        """
        return self._json("POST", f"/backups/{segment(id)}/check")

    def list_backup_destinations(
        self,
    ) -> t.BackupDestinationList:
        """List where the backups go."""
        return self._json("GET", "/backup-destinations")

    def add_backup_destination(
        self,
        name: str,
        body: t.BackupDestinationCreate,
    ) -> t.BackupDestination:
        """Make a directory of the node or an S3 storage ready for the backups.

        A directory must exist, and may be where a NAS is mounted. A bucket must exist too:
        VirtualFleet writes, reads, lists and deletes a small file there, and says what is
        refused. It then leaves a file in either, and saves nothing if it does not find it
        later: the disk is then not mounted. The backups that are already there come back in
        the list.

        On a name that is already an S3 storage, this changes its address, its keys and its
        limit. The new address must have the same backups.
        """
        return self._json("PUT", f"/backup-destinations/{segment(name)}", body=body)

    def delete_backup_destination(
        self,
        name: str,
    ) -> None:
        """Forget a destination, and leave its files."""
        self._json("DELETE", f"/backup-destinations/{segment(name)}")

    def plan_delete_backup_destination(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteBackupDestination would do, changing nothing."""
        return self._json("DELETE", f"/backup-destinations/{segment(name)}", query={"dry_run": True})

    def scan_backup_destination(
        self,
        name: str,
    ) -> t.BackupScan:
        """Look for the backups that VirtualFleet does not know."""
        return self._json("POST", f"/backup-destinations/{segment(name)}/scan")

    def list_backup_schedules(
        self,
    ) -> t.BackupScheduleList:
        """List what makes backups at fixed times."""
        return self._json("GET", "/backup-schedules")

    def set_backup_schedule(
        self,
        name: str,
        body: t.BackupScheduleChange,
    ) -> t.BackupSchedule:
        """Add a schedule, or replace the one of this name."""
        return self._json("PUT", f"/backup-schedules/{segment(name)}", body=body)

    def delete_backup_schedule(
        self,
        name: str,
    ) -> None:
        """Delete a schedule, and keep its backups."""
        self._json("DELETE", f"/backup-schedules/{segment(name)}")

    def plan_delete_backup_schedule(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteBackupSchedule would do, changing nothing."""
        return self._json("DELETE", f"/backup-schedules/{segment(name)}", query={"dry_run": True})

    def run_backup_schedule(
        self,
        name: str,
    ) -> None:
        """Make the backups of a schedule now."""
        self._json("POST", f"/backup-schedules/{segment(name)}/run")

    def take_backup_key(
        self,
    ) -> t.BackupKey:
        """Get the key that opens the backups, to keep it elsewhere.

        Without it, nobody can read them once the node is lost. An API token cannot do this.
        """
        return self._json("POST", "/backup-key")

    def download_state(
        self,
    ) -> bytes:
        """Download the state of VirtualFleet.

        What VirtualFleet knows, its keys and its certificate, in a file that only the key of the
        backups opens. `vfctl restore-state` puts it back. A file that was cut does not open.
        """
        return self._bytes("GET", "/state")

    def back_up_state(
        self,
        body: t.StateBackupCreate,
    ) -> t.Backup:
        """Save the state of VirtualFleet in a destination."""
        return self._json("POST", "/state", body=body)

    def list_projects(
        self,
    ) -> t.ProjectList:
        """List the projects with their apps."""
        return self._json("GET", "/projects")

    def create_project(
        self,
        body: t.ProjectCreate,
    ) -> t.Project:
        """Create a project.

        A project gathers the apps that work together. Its instances are in the group
        that has its name. With `vm`, they are all inside a VM of its own, named after
        it.
        """
        return self._json("POST", "/projects", body=body)

    def get_project(
        self,
        name: str,
    ) -> t.Project:
        """Describe one project."""
        return self._json("GET", f"/projects/{segment(name)}")

    def change_project(
        self,
        name: str,
        body: t.ProjectChange,
    ) -> t.Project:
        """Change the description or the rights of a project."""
        return self._json("PATCH", f"/projects/{segment(name)}", body=body)

    def delete_project(
        self,
        name: str,
    ) -> None:
        """Delete a project that has no app, with its VM."""
        self._json("DELETE", f"/projects/{segment(name)}")

    def create_app(
        self,
        name: str,
        body: t.AppCreate,
    ) -> t.App:
        """Deploy a repository.

        Records an app, then builds the last commit of its branch from its Dockerfile
        and puts it online, in a container that has the name of the app. With
        `compose`, each service of the file has its container, named after the app and
        the service, and they share a network of their own. With `script`, each version
        has a VM of its own, which the script sets up as root.
        """
        return self._json("POST", f"/projects/{segment(name)}/apps", body=body)

    def install_app(
        self,
        name: str,
        body: t.Installation,
    ) -> t.App:
        """Install an app of the catalog.

        Records an app that needs no repository, with new passwords, and puts it
        online. Each of its services has its container, like with a file of Compose.
        `getAppAccess` gives the passwords.
        """
        return self._json("POST", f"/projects/{segment(name)}/installations", body=body)

    def list_catalog(
        self,
    ) -> t.Catalog:
        """List the apps that can be installed.

        They come with VirtualFleet, and so do their new versions.
        """
        return self._json("GET", "/catalog")

    def list_channels(
        self,
    ) -> t.ChannelList:
        """List where the alerts are told.

        Their secrets never come out.
        """
        return self._json("GET", "/channels")

    def set_channel(
        self,
        name: str,
        body: t.ChannelChange,
    ) -> t.Channel:
        """Tell the alerts by e-mail, on Discord or to a webhook.

        It replaces the channel that has this name. When what it takes to reach it
        changes, VirtualFleet sends a test message first, and keeps nothing if that fails.
        A secret that is absent keeps its value.

        A webhook receives a `POST` with JSON: `node`, `sent_at`, `test`, `language`,
        `link` to the web interface if it has a domain, and `alerts`, each with its
        `id`, its `event` (`opened` or `ended`), its `kind`, a `title`, a `text`,
        `since`, `at` and `details`. A message may come twice.
        """
        return self._json("PUT", f"/channels/{segment(name)}", body=body)

    def delete_channel(
        self,
        name: str,
    ) -> None:
        """Forget a channel."""
        self._json("DELETE", f"/channels/{segment(name)}")

    def plan_delete_channel(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteChannel would do, changing nothing."""
        return self._json("DELETE", f"/channels/{segment(name)}", query={"dry_run": True})

    def test_channel(
        self,
        name: str,
    ) -> None:
        """Send a test message now."""
        self._json("POST", f"/channels/{segment(name)}/test")

    def list_forges(
        self,
    ) -> t.ForgeList:
        """List the accesses to the forges.

        Their secrets never come out.
        """
        return self._json("GET", "/forges")

    def set_forge(
        self,
        name: str,
        body: t.ForgeChange,
    ) -> t.Forge:
        """Give a token that reads the repositories of a forge.

        VirtualFleet tries the token first, and keeps nothing if that fails. It replaces the
        one of the access that has this name. Reading is enough: `read:repository` for
        Gitea, `read_api` and `read_repository` for GitLab, the contents of the
        repositories for GitHub.
        """
        return self._json("PUT", f"/forges/{segment(name)}", body=body)

    def delete_forge(
        self,
        name: str,
    ) -> None:
        """Forget an access that no app uses."""
        self._json("DELETE", f"/forges/{segment(name)}")

    def plan_delete_forge(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteForge would do, changing nothing."""
        return self._json("DELETE", f"/forges/{segment(name)}", query={"dry_run": True})

    def list_repositories(
        self,
        name: str,
        *,
        search: str | None = None,
    ) -> t.RepositoryList:
        """List the repositories that an access opens.

        `search`: A part of the name.
        """
        return self._json("GET", f"/forges/{segment(name)}/repositories", query={"search": search})

    def list_dns_accesses(
        self,
    ) -> t.DnsAccessList:
        """List the accesses to the DNS providers.

        Their keys never come out.
        """
        return self._json("GET", "/dns-accesses")

    def set_dns_access(
        self,
        name: str,
        body: t.DnsAccessChange,
    ) -> t.DnsAccess:
        """Give the keys that open domains at a DNS provider.

        VirtualFleet tries the keys first, and keeps nothing if that fails. They replace
        those of the access that has this name, and must then open the domains that
        it already manages. At OVH, GET, POST, PUT and DELETE on
        `/domain/zone/example.org/*` are enough, for each domain. At Cloudflare, a
        token with Zone Read and DNS Edit on each domain is. The keys of GoDaddy,
        Hostinger, IONOS, Infomaniak and DigitalOcean open every domain of the
        account.
        """
        return self._json("PUT", f"/dns-accesses/{segment(name)}", body=body)

    def delete_dns_access(
        self,
        name: str,
    ) -> None:
        """Forget an access that no domain uses."""
        self._json("DELETE", f"/dns-accesses/{segment(name)}")

    def plan_delete_dns_access(
        self,
        name: str,
    ) -> t.Plan:
        """Tell what deleteDNSAccess would do, changing nothing."""
        return self._json("DELETE", f"/dns-accesses/{segment(name)}", query={"dry_run": True})

    def list_opened_domains(
        self,
        name: str,
    ) -> t.OpenedDomainList:
        """Ask the provider for the domains that an access opens."""
        return self._json("GET", f"/dns-accesses/{segment(name)}/domains")

    def list_domains(
        self,
    ) -> t.DomainList:
        """List the domains that VirtualFleet manages."""
        return self._json("GET", "/domains")

    def set_domain(
        self,
        domain: str,
        body: t.DomainChange,
    ) -> t.Domain:
        """Let VirtualFleet manage a domain, or change how.

        VirtualFleet only touches the records that it makes. It first checks that the access
        can write there, and that the Internet asks the servers of this provider.
        """
        return self._json("PUT", f"/domains/{segment(domain)}", body=body)

    def delete_domain(
        self,
        domain: str,
        *,
        forget: bool | None = None,
    ) -> None:
        """Stop managing a domain.

        The domain stays at its provider.

        `forget`: Leave the subdomains that VirtualFleet made at the provider. Without it, a domain that has some is refused.
        """
        self._json("DELETE", f"/domains/{segment(domain)}", query={"forget": forget})

    def plan_delete_domain(
        self,
        domain: str,
        *,
        forget: bool | None = None,
    ) -> t.Plan:
        """Tell what deleteDomain would do, changing nothing.

        `forget`: Leave the subdomains that VirtualFleet made at the provider. Without it, a domain that has some is refused.
        """
        return self._json("DELETE", f"/domains/{segment(domain)}", query={"dry_run": True, "forget": forget})

    def list_subdomains(
        self,
    ) -> t.SubdomainList:
        """List the names that VirtualFleet makes lead somewhere."""
        return self._json("GET", "/subdomains")

    def set_subdomain(
        self,
        host: str,
        body: t.SubdomainChange,
    ) -> t.Subdomain:
        """Create a subdomain, or change where it leads.

        A name that already has records that VirtualFleet did not make is refused. The answer
        comes when the provider has the records, or after a few seconds.
        """
        return self._json("PUT", f"/subdomains/{segment(host)}", body=body)

    def plan_set_subdomain(
        self,
        host: str,
        body: t.SubdomainChange,
    ) -> t.Plan:
        """Tell what setSubdomain would do, changing nothing."""
        return self._json("PUT", f"/subdomains/{segment(host)}", body=body, query={"dry_run": True})

    def delete_subdomain(
        self,
        host: str,
    ) -> None:
        """Delete a subdomain that someone asked for.

        If an entrypoint needs it, it leads where its domain does instead.
        """
        self._json("DELETE", f"/subdomains/{segment(host)}")

    def plan_delete_subdomain(
        self,
        host: str,
    ) -> t.Plan:
        """Tell what deleteSubdomain would do, changing nothing."""
        return self._json("DELETE", f"/subdomains/{segment(host)}", query={"dry_run": True})

    def repair_subdomain(
        self,
        host: str,
    ) -> t.Subdomain:
        """Put back what was changed at the provider, or try again what failed."""
        return self._json("POST", f"/subdomains/{segment(host)}/repair")

    def register_github_app(
        self,
        body: t.GithubAppCreate,
    ) -> t.GithubAppManifest:
        """Prepare the creation of a GitHub App.

        The browser then sends the manifest to GitHub, in a form. GitHub sends it back
        to the page, with a code. The App only reads the repositories that the user
        chooses, with tokens of one hour.
        """
        return self._json("POST", "/github-apps", body=body)

    def finish_github_app(
        self,
        body: t.GithubAppFinish,
    ) -> t.Forge:
        """Keep the GitHub App that was just created."""
        return self._json("POST", "/github-apps/finish", body=body)

    def check_repository(
        self,
        body: t.RepositoryCheck,
    ) -> t.RepositoryRefs:
        """List the branches and the tags of a repository."""
        return self._json("POST", "/repositories/check", body=body)

    def outline_repository(
        self,
        body: t.OutlineRequest,
    ) -> t.Outline:
        """Read what a repository offers to deploy.

        Clones the branch, and says which Dockerfiles, files of Compose and scripts for a
        VM it has, with what each script asks for in its first comments. One
        of the files is read: its services, the variables that it waits for, the rights
        that it asks for, and what VirtualFleet would do in its own way. Nothing is built.
        """
        return self._json("POST", "/repositories/outline", body=body)

    def get_app(
        self,
        name: str,
    ) -> t.App:
        """Describe one app."""
        return self._json("GET", f"/apps/{segment(name)}")

    def change_app(
        self,
        name: str,
        body: t.AppChange,
    ) -> t.App:
        """Change how an app is built.

        Counts from the next version. The settings of its container and its entrypoint
        are changed where they are.
        """
        return self._json("PATCH", f"/apps/{segment(name)}", body=body)

    def delete_app(
        self,
        name: str,
        *,
        keep_volumes: bool | None = None,
    ) -> t.Operation | None:
        """Delete an app with its container, its versions and their logs.

        `keep_volumes`: Keep the volumes created for its container.
        """
        return self._json("DELETE", f"/apps/{segment(name)}", query={"keep_volumes": keep_volumes})

    def plan_delete_app(
        self,
        name: str,
        *,
        keep_volumes: bool | None = None,
    ) -> t.Plan:
        """Tell what deleteApp would do, changing nothing.

        `keep_volumes`: Keep the volumes created for its container.
        """
        return self._json("DELETE", f"/apps/{segment(name)}", query={"dry_run": True, "keep_volumes": keep_volumes})

    def get_hook(
        self,
        name: str,
    ) -> t.Hook:
        """Give the address for a webhook.

        VirtualFleet looks at the repositories every minute. A webhook makes it look at once,
        if the forge can reach this server.
        """
        return self._json("GET", f"/apps/{segment(name)}/hook")

    def deploy_app(
        self,
        name: str,
        body: t.Deployment | None = None,
    ) -> t.Release:
        """Build a new version of an app and put it online.

        One version is built at a time on the node. The new one takes the place of
        the one that waits, if any. The version online stays until this one is ready.
        """
        return self._json("POST", f"/apps/{segment(name)}/deploy", body=body)

    def answer_suggestions(
        self,
        name: str,
        body: t.SuggestionAnswers,
    ) -> t.App:
        """Give an app what its Dockerfile now asks for, or not.

        Accepts and ignores some of the `suggestions` of an app. When at least one is
        accepted, the version that asked for it is deployed again: the container gets
        its variables and its volumes with it, and the entrypoints follow the port.
        What is not in the request stays suggested.
        """
        return self._json("POST", f"/apps/{segment(name)}/suggestions", body=body)

    def get_previews(
        self,
        name: str,
    ) -> t.Previews:
        """Say how an app shows its pull requests, and which ones it shows."""
        return self._json("GET", f"/apps/{segment(name)}/previews")

    def change_previews(
        self,
        name: str,
        body: t.PreviewsChange,
    ) -> t.Previews:
        """Change how an app shows its pull requests.

        Each open pull request then has a copy of the app at an address of its own,
        which follows its commits and goes away with it. `triggers` says what else has one:
        the branches or the newest tag that match a pattern. A preview has none of the variables or
        the secrets of the app, and none of its data unless `databases` asks for a copy. To turn the previews off, or to change
        their domain, deletes those that exist, with their volumes.
        """
        return self._json("PATCH", f"/apps/{segment(name)}/previews", body=body)

    def create_preview(
        self,
        name: str,
        body: t.PreviewStart,
    ) -> t.Previews:
        """Make the preview of a branch, of a tag or of a commit.

        Whatever the triggers say. It follows its branch, if it is one, and stays until
        someone deletes it, or for `days` without a commit. An operator can only ask for
        a commit that a branch, a tag or the app has: the forges also give those of the
        strangers.
        """
        return self._json("POST", f"/apps/{segment(name)}/previews", body=body)

    def start_preview(
        self,
        name: str,
        preview: str,
        *,
        fresh: bool | None = None,
    ) -> t.Previews:
        """Deploy a preview again, or make the one of a pull request.

        `fresh`: Fill its databases again, as for a new preview.
        """
        return self._json("POST", f"/apps/{segment(name)}/previews/{segment(preview)}", query={"fresh": fresh})

    def delete_preview(
        self,
        name: str,
        preview: str,
    ) -> None:
        """Delete a preview, with its volumes.

        The next commit brings it back, unless someone had asked for it by hand.
        """
        self._json("DELETE", f"/apps/{segment(name)}/previews/{segment(preview)}")

    def get_previews_password(
        self,
        name: str,
    ) -> t.PreviewsPassword:
        """Give the password of the previews.

        It opens all the previews of the project, and nothing else.
        """
        return self._json("GET", f"/apps/{segment(name)}/previews-password")

    def set_previews_password(
        self,
        name: str,
        body: t.PreviewsPassword,
    ) -> t.PreviewsPassword:
        """Change the password of the previews.

        Those who had opened a preview must give the new one.
        """
        return self._json("PUT", f"/apps/{segment(name)}/previews-password", body=body)

    def update_app(
        self,
        name: str,
        body: t.AppUpdateStart | None = None,
    ) -> t.Release:
        """Go to a new version of an app of the catalog.

        Makes a backup of what holds its data first, which stays for 30 days. When it
        fails, nothing changes.
        """
        return self._json("POST", f"/apps/{segment(name)}/update", body=body)

    def get_app_access(
        self,
        name: str,
    ) -> t.AppAccess:
        """Give the passwords of an app of the catalog.

        For the administrators, and written in the audit log.
        """
        return self._json("GET", f"/apps/{segment(name)}/access")

    def list_database_users(
        self,
        name: str,
    ) -> t.DatabaseUsers:
        """List the users of a database of the catalog, and its roles.

        For a PostgreSQL or a MariaDB of the catalog, which must be running. The database
        is asked each time: whoever was added by hand is there too.
        """
        return self._json("GET", f"/apps/{segment(name)}/database/users")

    def create_database_user(
        self,
        name: str,
        body: t.DatabaseUserCreate,
    ) -> t.DatabaseUser:
        """Add a user to a database.

        VirtualFleet makes its password, and keeps it in a secret of the project, which
        `secret` names. An app takes it with the `user` of its link.
        """
        return self._json("POST", f"/apps/{segment(name)}/database/users", body=body)

    def change_database_user(
        self,
        name: str,
        user: str,
        body: t.DatabaseUserChange,
    ) -> t.DatabaseUser:
        """Change what a user of a database may do, or disable it.

        A user that is disabled keeps its rights and its password, and its connections are
        cut. The main user and those of the database itself cannot change.
        """
        return self._json("PATCH", f"/apps/{segment(name)}/database/users/{segment(user)}", body=body)

    def delete_database_user(
        self,
        name: str,
        user: str,
        *,
        give_to: str | None = None,
    ) -> None:
        """Delete a user of a database, with its secret.

        Refused while an app uses it. Its connections are cut.

        `give_to`: Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some.
        """
        self._json("DELETE", f"/apps/{segment(name)}/database/users/{segment(user)}", query={"give_to": give_to})

    def renew_database_password(
        self,
        name: str,
        user: str,
    ) -> t.DatabaseUser:
        """Give a new password to a user of a database.

        The former one stops working at once for new connections. The secret of the project
        has the new one, and `relaunchSecret` gives it to the apps that use it.
        """
        return self._json("POST", f"/apps/{segment(name)}/database/users/{segment(user)}/password")

    def create_database_role(
        self,
        name: str,
        body: t.DatabaseRoleCreate,
    ) -> t.DatabaseUser:
        """Add a role to a database, which gives its rights to several users."""
        return self._json("POST", f"/apps/{segment(name)}/database/roles", body=body)

    def change_database_role(
        self,
        name: str,
        user: str,
        body: t.DatabaseRoleChange,
    ) -> t.DatabaseUser:
        """Change what the users of a role may do."""
        return self._json("PATCH", f"/apps/{segment(name)}/database/roles/{segment(user)}", body=body)

    def delete_database_role(
        self,
        name: str,
        user: str,
        *,
        give_to: str | None = None,
    ) -> None:
        """Delete a role of a database.

        Its users stay, without what it gave them.

        `give_to`: Who gets the tables and the other objects that it owns, in PostgreSQL. Needed when there are some.
        """
        self._json("DELETE", f"/apps/{segment(name)}/database/roles/{segment(user)}", query={"give_to": give_to})

    def list_releases(
        self,
        name: str,
    ) -> t.ReleaseList:
        """List the versions of an app."""
        return self._json("GET", f"/apps/{segment(name)}/releases")

    def restore_release(
        self,
        name: str,
        number: int,
    ) -> t.Release:
        """Put an earlier version back online.

        Makes a new version from the image of the earlier one, which is only built
        again if it is gone. The settings of the container stay as they are today,
        and so does its data.
        """
        return self._json("POST", f"/apps/{segment(name)}/releases/{segment(number)}/restore")

    def cancel_release(
        self,
        name: str,
        number: int,
    ) -> t.Release:
        """Give up a version that waits or that is being built."""
        return self._json("POST", f"/apps/{segment(name)}/releases/{segment(number)}/cancel")

    def get_release_log(
        self,
        name: str,
        number: int,
    ) -> t.LogList:
        """Read the log of a version.

        Holds the clone, the build and what happened when it went online. The secrets
        of the build are hidden. With `follow`, answers with a server-sent event
        stream: each `log` event holds a LogLine, and an `end` event comes once
        nothing more will. The id of an event is the time of its line, for
        `Last-Event-ID`.
        """
        return self._json("GET", f"/apps/{segment(name)}/releases/{segment(number)}/log")

    def follow_release_log(
        self,
        name: str,
        number: int,
    ) -> Iterator[t.LogLine]:
        """Read the same lines as getReleaseLog, then the next ones as they come."""
        return self._stream("GET", f"/apps/{segment(name)}/releases/{segment(number)}/log", query={"follow": True})

    def check_images(
        self,
    ) -> t.StoredImageList:
        """Ask which images have a newer version.

        Downloads nothing. The registries learn which images the node has.
        """
        return self._json("POST", "/stored-images/check")

    def list_images(
        self,
        *,
        type: t.InstanceType,
        q: str | None = None,
    ) -> t.ImageList:
        """Suggest images for a new instance.

        For a container, searches Docker Hub: `ng` finds nginx, and `nginx:` its
        latest tags. What is typed is sent to Docker Hub. An image of another
        registry gives no suggestion, but can still be used.
        For a VM, filters the catalog of the server.

        `q`: What was typed so far.
        """
        return self._json("GET", "/images", query={"type": type, "q": q})

    def list_alerts(
        self,
    ) -> t.AlertList:
        """List what deserves a look.

        An alert ends by itself, once its cause is gone. The alerts that were
        seen come last.
        """
        return self._json("GET", "/alerts")

    def hide_alert(
        self,
        id: str,
    ) -> t.Alert:
        """Tell that an alert is known.

        It is shown again if the problem changes, or comes back after it ended.
        """
        return self._json("PUT", f"/alerts/{segment(id)}/seen")

    def show_alert(
        self,
        id: str,
    ) -> t.Alert:
        """Show an alert again."""
        return self._json("DELETE", f"/alerts/{segment(id)}/seen")

    def get_settings(
        self,
    ) -> t.Settings:
        """Tell what the alerts watch and how long the load is remembered."""
        return self._json("GET", "/settings")

    def change_settings(
        self,
        body: t.SettingsChange,
    ) -> t.Settings:
        """Change some settings.

        A shorter history erases at once the measures that are older.
        """
        return self._json("PATCH", "/settings", body=body)

    def get_security(
        self,
    ) -> t.Security:
        """Tell what the node is exposed to, and what should be corrected.

        It looks at the ports that programs listen on, at the firewalls and at the
        settings of VirtualFleet, and changes nothing. From where a port can be reached is
        deduced from the node: a router or the firewall of a provider may refuse
        before it, or send it ports.
        """
        return self._json("GET", "/security")

    def accept_risk(
        self,
        id: str,
        body: t.AcceptRiskBody,
    ) -> t.SecurityPoint:
        """Live with a point that should be corrected.

        It comes back among the others once its situation changes.
        """
        return self._json("PUT", f"/security/points/{segment(id)}/acceptance", body=body)

    def reopen_risk(
        self,
        id: str,
    ) -> t.SecurityPoint:
        """Put a point back among those to correct."""
        return self._json("DELETE", f"/security/points/{segment(id)}/acceptance")

    def get_updates(
        self,
    ) -> t.Updates:
        """Tell which version runs, and whether a newer one was published.

        It says what the last look found, and asks nobody.
        """
        return self._json("GET", "/updates")

    def check_updates(
        self,
    ) -> t.Updates:
        """Look for a new version now.

        The node reads the public list of the versions on `apt.virtualfleet.fr`, and
        sends nothing about itself. It works even without the daily look. When the list
        cannot be read, `error` says why. Nothing is installed.
        """
        return self._json("POST", "/updates/check")

    def install_update(
        self,
        body: t.UpdateInstall,
    ) -> t.Updates:
        """Install the last version that was published.

        For an administrator who is logged in with their account: neither an API token nor
        the script of a routine can. They give their password again, and a code if their
        account has the double authentication. The node takes the version from
        `apt.virtualfleet.fr` only, then the server starts again: it does not answer for a
        while, and `attempt` in `GET /updates` says how it goes. When the new version does
        not answer after 5 minutes, the node goes back to the old one.

        It is refused while something works that a restart would interrupt: `busy` in the
        details of the error says what. During an update, every other change is refused.
        """
        return self._json("POST", "/updates/install", body=body)

    def plan_install_update(
        self,
        body: t.UpdateInstall,
    ) -> t.Plan:
        """Tell what installUpdate would do, changing nothing."""
        return self._json("POST", "/updates/install", body=body, query={"dry_run": True})

    def get_sharing(
        self,
    ) -> t.Sharing:
        """Tell what this node sends to the project.

        Nothing leaves without the agreement of an administrator. `report` is exactly what
        the weekly statistics would hold now, and `problem` shows what an error looks like.
        """
        return self._json("GET", "/sharing")

    def change_sharing(
        self,
        body: t.SharingChange,
    ) -> t.Sharing:
        """Agree to send the statistics or the errors, or stop."""
        return self._json("PATCH", "/sharing", body=body)

    def draft_report(
        self,
    ) -> t.ReportDraft:
        """Prepare a report about a problem.

        It holds the last lines of the log of VirtualFleet, and its last crash. The
        addresses, the names and the secrets that are recognized are hidden. Read it before
        you send it: nothing can find them all. Nothing leaves the node.
        """
        return self._json("GET", "/report")

    def send_report(
        self,
        body: t.Report,
    ) -> None:
        """Send a report about a problem to the project."""
        self._json("POST", "/report", body=body)

    def stream_events(
        self,
    ) -> Iterator[t.Event]:
        """Follow changes as they happen.

        A server-sent event stream. Each `data` line holds an Event. Nothing is
        replayed: list the instances after connecting.
        """
        return self._stream("GET", "/events")
