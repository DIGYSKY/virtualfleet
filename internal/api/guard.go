package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// rule says who may make a request, and whether the audit log keeps it.
type rule struct {
	operation string // its operationId, which the audit log shows
	needs     access.Role
	public    bool // nobody needs to be logged in
	logged    bool // even when it goes well: a refusal is always logged
	noTokens  bool // an API token cannot: it would outlive its end, or its revocation
	nearby    bool // not by a domain that is open to the Internet
}

func read(operation string) rule { return rule{operation: operation, needs: access.Viewer} }
func manage(operation string) rule {
	return rule{operation: operation, needs: access.Admin, logged: true}
}

// admit is for who may use the node, and for what runs on it as root.
func admit(operation string) rule {
	return rule{operation: operation, needs: access.Admin, logged: true, noTokens: true}
}

func operate(operation string) rule {
	return rule{operation: operation, needs: access.Operator, logged: true}
}
func enter(operation string) rule { return rule{operation: operation, public: true, logged: true} }

// welcome is for who has no double authentication yet.
func welcome(operation string) rule {
	return rule{operation: operation, public: true, logged: true, nearby: true}
}

// own is for what people do on their own account, whatever their role.
func own(operation string) rule {
	return rule{operation: operation, needs: access.Viewer, logged: true}
}

// rules holds every request of the API. One that is missing prevents the server
// from starting.
var rules = map[string]rule{
	"GET /access":            {operation: "getAccess", public: true},
	"GET /setup":             {operation: "getSetupCode", needs: access.Admin, noTokens: true},
	"POST /setup":            welcome("setUp"),
	"POST /invitation":       welcome("readInvitation"),
	"PUT /invitation":        welcome("acceptInvitation"),
	"POST /session":          enter("openSession"),
	"GET /session":           read("getSession"),
	"DELETE /session":        own("closeSession"),
	"PUT /session/password":  own("changePassword"),
	"POST /session/totp":     own("prepareTotp"),
	"PUT /session/totp":      own("enableTotp"),
	"POST /session/totp/off": own("disableTotp"),

	"GET /accounts":                    {operation: "listAccounts", needs: access.Admin},
	"POST /accounts":                   admit("createAccount"),
	"PATCH /accounts/{name}":           admit("changeAccount"),
	"DELETE /accounts/{name}":          admit("deleteAccount"),
	"POST /accounts/{name}/invitation": admit("inviteAgain"),
	"GET /tokens":                      {operation: "listTokens", needs: access.Admin},
	"POST /tokens":                     admit("createToken"),
	"DELETE /tokens/{name}":            admit("deleteToken"),
	"GET /audit":                       {operation: "listAudit", needs: access.Admin},

	// An agent reads what it asked for, whatever its role. For a person, they check more.
	"GET /approvals":              read("listApprovals"),
	"GET /approvals/{id}":         read("getApproval"),
	"POST /approvals/{id}/accept": admit("acceptApproval"),
	"POST /approvals/{id}/refuse": admit("refuseApproval"),

	"GET /node":            read("getNode"),
	"GET /load":            read("getLoad"),
	"GET /node/history":    read("getNodeHistory"),
	"GET /storage/history": read("getStorageHistory"),

	"GET /instances":                 read("listInstances"),
	"POST /instances":                manage("createInstance"),
	"GET /instances/{name}":          read("getInstance"),
	"DELETE /instances/{name}":       manage("deleteInstance"),
	"PATCH /instances/{name}":        manage("changeInstance"),
	"POST /instances/{name}/clone":   manage("cloneInstance"),
	"POST /instances/{name}/drift":   manage("resolveDrift"),
	"POST /instances/{name}/start":   operate("startInstance"),
	"POST /instances/{name}/stop":    operate("stopInstance"),
	"POST /instances/{name}/restart": operate("restartInstance"),
	"GET /instances/{name}/setup":    {operation: "getSetupScript", needs: access.Admin}, // changes nothing
	"GET /instances/{name}/history":  read("getInstanceHistory"),
	"GET /instances/{name}/logs":     read("getLogs"),
	"GET /instances/{name}/console":  operate("openConsole"),
	"GET /instances/{name}/scaling":  read("getScaling"),
	"PUT /instances/{name}/scaling":  manage("scale"),

	"POST /instances/{name}/scripts/retry":       operate("retryScripts"), // those that an administrator chose
	"GET /instances/{name}/scripts/{number}/log": read("getScriptLog"),
	"GET /scripts":           {operation: "listScripts", needs: access.Admin},
	"PUT /scripts/{name}":    manage("setScript"),
	"DELETE /scripts/{name}": manage("deleteScript"),

	"GET /routines":                                    read("listRoutines"),
	"GET /routines/{name}":                             read("getRoutine"),
	"PUT /routines/{name}":                             manage("setRoutine"),
	"DELETE /routines/{name}":                          manage("deleteRoutine"),
	"POST /routines/{name}/run":                        operate("runRoutine"), // what an administrator wrote
	"GET /routines/{name}/executions":                  read("listExecutions"),
	"POST /routines/{name}/executions/{number}/cancel": operate("cancelExecution"),
	"GET /routines/{name}/executions/{number}/log":     read("getExecutionLog"),

	"POST /instances/{name}/backups":                     operate("backUpInstance"),
	"GET /snapshots":                                     read("listSnapshots"),
	"POST /instances/{name}/snapshots":                   operate("addSnapshot"),
	"DELETE /instances/{name}/snapshots/{snapshot}":      manage("deleteSnapshot"),
	"POST /instances/{name}/snapshots/{snapshot}/revert": manage("revertSnapshot"),
	"GET /backups":                                       read("listBackups"),
	"GET /backups/{id}":                                  read("getBackup"),
	"DELETE /backups/{id}":                               manage("deleteBackup"),
	"POST /backups/{id}/restore":                         manage("restoreBackup"),
	"GET /backups/{id}/export":                           manage("downloadBackupExport"),
	"GET /backups/{id}/files":                            {operation: "listBackupFiles", needs: access.Admin},
	"POST /backups/{id}/files":                           manage("readBackupFiles"),
	"GET /backups/{id}/files/content":                    manage("downloadBackupFile"),
	"POST /backups/{id}/check":                           operate("checkBackup"),
	"GET /backup-destinations":                           read("listBackupDestinations"),
	"PUT /backup-destinations/{name}":                    manage("addBackupDestination"),
	"DELETE /backup-destinations/{name}":                 manage("deleteBackupDestination"),
	"POST /backup-destinations/{name}/scan":              manage("scanBackupDestination"),
	"GET /backup-schedules":                              read("listBackupSchedules"),
	"PUT /backup-schedules/{name}":                       manage("setBackupSchedule"),
	"DELETE /backup-schedules/{name}":                    manage("deleteBackupSchedule"),
	"POST /backup-schedules/{name}/run":                  operate("runBackupSchedule"),
	"POST /backup-key":                                   admit("takeBackupKey"),
	"GET /state":                                         manage("downloadState"),
	"POST /state":                                        manage("backUpState"),

	"GET /entrypoints":                     read("listEntrypoints"),
	"POST /entrypoints":                    manage("createEntrypoint"),
	"POST /entrypoints/check":              {operation: "checkEntrypoint", needs: access.Admin}, // changes nothing
	"GET /entrypoints/{name}":              read("getEntrypoint"),
	"PATCH /entrypoints/{name}":            manage("changeEntrypoint"),
	"DELETE /entrypoints/{name}":           manage("deleteEntrypoint"),
	"POST /entrypoints/{name}/certificate": manage("renewCertificate"),
	"GET /entrypoints/{name}/history":      read("getEntrypointHistory"),
	"GET /entrypoints/{name}/visits":       read("getEntrypointVisits"),
	"DELETE /entrypoints/{name}/visits":    manage("eraseEntrypointVisits"),

	"GET /entrypoints/{name}/visits/{visitor}": read("getEntrypointVisitor"),
	// Less than stopping the instance, which an operator may do.
	"PUT /entrypoints/{name}/instances/{instance}/paused":    operate("pauseInstance"),
	"DELETE /entrypoints/{name}/instances/{instance}/paused": operate("resumeInstance"),

	"GET /channels":                                 {operation: "listChannels", needs: access.Admin},
	"PUT /channels/{name}":                          manage("setChannel"),
	"DELETE /channels/{name}":                       manage("deleteChannel"),
	"POST /channels/{name}/test":                    manage("testChannel"),
	"GET /forges":                                   {operation: "listForges", needs: access.Admin},
	"PUT /forges/{name}":                            manage("setForge"),
	"DELETE /forges/{name}":                         manage("deleteForge"),
	"GET /forges/{name}/repositories":               {operation: "listRepositories", needs: access.Admin},
	"GET /dns-accesses":                             {operation: "listDNSAccesses", needs: access.Admin},
	"PUT /dns-accesses/{name}":                      manage("setDNSAccess"),
	"DELETE /dns-accesses/{name}":                   manage("deleteDNSAccess"),
	"GET /dns-accesses/{name}/domains":              {operation: "listOpenedDomains", needs: access.Admin},
	"GET /domains":                                  read("listDomains"),
	"PUT /domains/{domain}":                         manage("setDomain"),
	"DELETE /domains/{domain}":                      manage("deleteDomain"),
	"GET /subdomains":                               read("listSubdomains"),
	"PUT /subdomains/{host}":                        manage("setSubdomain"),
	"DELETE /subdomains/{host}":                     manage("deleteSubdomain"),
	"POST /subdomains/{host}/repair":                manage("repairSubdomain"),
	"POST /github-apps":                             manage("registerGithubApp"),
	"POST /github-apps/finish":                      manage("finishGithubApp"),
	"GET /apps/{name}/hook":                         {operation: "getHook", needs: access.Admin},
	"POST /hooks/{token}":                           {operation: "knock", public: true}, // as often as the forge likes: it only makes VirtualFleet look
	"GET /groups":                                   read("listGroups"),
	"POST /groups":                                  manage("createGroup"),
	"GET /groups/{name}":                            read("getGroup"),
	"PATCH /groups/{name}":                          manage("changeGroup"),
	"DELETE /groups/{name}":                         manage("deleteGroup"),
	"POST /groups/{name}/copy":                      manage("copyGroup"),
	"POST /groups/{name}/start":                     operate("startGroup"),
	"POST /groups/{name}/stop":                      operate("stopGroup"),
	"POST /groups/{name}/restart":                   operate("restartGroup"),
	"GET /projects":                                 read("listProjects"),
	"POST /projects":                                manage("createProject"),
	"GET /projects/{name}":                          read("getProject"),
	"PATCH /projects/{name}":                        manage("changeProject"),
	"DELETE /projects/{name}":                       manage("deleteProject"),
	"POST /projects/{name}/apps":                    manage("createApp"),
	"POST /projects/{name}/installations":           manage("installApp"),
	"GET /catalog":                                  read("listCatalog"),
	"POST /repositories/check":                      {operation: "checkRepository", needs: access.Admin},   // changes nothing
	"POST /repositories/outline":                    {operation: "outlineRepository", needs: access.Admin}, // changes nothing
	"GET /apps/{name}":                              read("getApp"),
	"PATCH /apps/{name}":                            manage("changeApp"),
	"DELETE /apps/{name}":                           manage("deleteApp"),
	"GET /secrets":                                  {operation: "listSecrets", needs: access.Admin},
	"POST /groups/{name}/secrets":                   manage("createSecret"),
	"GET /groups/{name}/secrets/{secret}":           {operation: "getSecret", needs: access.Admin},
	"PATCH /groups/{name}/secrets/{secret}":         manage("changeSecret"),
	"DELETE /groups/{name}/secrets/{secret}":        manage("deleteSecret"),
	"GET /groups/{name}/secrets/{secret}/value":     manage("readSecret"), // it shows it
	"POST /groups/{name}/secrets/{secret}/relaunch": manage("relaunchSecret"),
	"POST /apps/{name}/deploy":                      operate("deployApp"),
	"POST /apps/{name}/suggestions":                 manage("answerSuggestions"),
	"GET /apps/{name}/previews":                     read("getPreviews"),
	"PATCH /apps/{name}/previews":                   manage("changePreviews"),
	"POST /apps/{name}/previews":                    operate("createPreview"),
	"POST /apps/{name}/previews/{preview}":          operate("startPreview"),
	"DELETE /apps/{name}/previews/{preview}":        operate("deletePreview"),
	"GET /apps/{name}/previews-password":            operate("getPreviewsPassword"),
	"PUT /apps/{name}/previews-password":            manage("setPreviewsPassword"),
	"POST /apps/{name}/update":                      manage("updateApp"),
	"GET /apps/{name}/access":                       manage("getAppAccess"), // it shows passwords
	// The users of its database, if it is one.
	"GET /apps/{name}/database/users":                  {operation: "listDatabaseUsers", needs: access.Admin},
	"POST /apps/{name}/database/users":                 manage("createDatabaseUser"),
	"PATCH /apps/{name}/database/users/{user}":         manage("changeDatabaseUser"),
	"DELETE /apps/{name}/database/users/{user}":        manage("deleteDatabaseUser"),
	"POST /apps/{name}/database/users/{user}/password": manage("renewDatabasePassword"),
	"POST /apps/{name}/database/roles":                 manage("createDatabaseRole"),
	"PATCH /apps/{name}/database/roles/{user}":         manage("changeDatabaseRole"),
	"DELETE /apps/{name}/database/roles/{user}":        manage("deleteDatabaseRole"),
	"GET /apps/{name}/releases":                        read("listReleases"),
	"POST /apps/{name}/releases/{number}/restore":      operate("restoreRelease"),
	"POST /apps/{name}/releases/{number}/cancel":       operate("cancelRelease"),
	"GET /apps/{name}/releases/{number}/log":           read("getReleaseLog"),

	"GET /operations":            read("listOperations"),
	"GET /operations/{id}":       read("getOperation"),
	"POST /adoptions/check":      {operation: "checkAdoption", needs: access.Admin}, // changes nothing, tells which files an instance uses
	"GET /adoptions":             read("listAdoptions"),
	"POST /adoptions":            manage("adoptInstances"),
	"GET /adoptions/{id}":        read("getAdoption"),
	"POST /adoptions/{id}/retry": manage("retryAdoption"),
	"POST /adoptions/{id}/undo":  manage("undoAdoption"),
	"GET /bridges":               read("listBridges"),
	"POST /bridges":              manage("createBridge"),
	"DELETE /bridges/{name}":     manage("deleteBridge"),
	"POST /bridges/{name}/keep":  manage("keepBridge"),
	"POST /bridges/{name}/undo":  manage("undoBridge"),
	"GET /firewall":              {operation: "getFirewall", needs: access.Admin, noTokens: true},
	"PUT /firewall":              admit("changeFirewall"),
	"POST /firewall/check":       {operation: "checkFirewall", needs: access.Admin, noTokens: true},
	"POST /firewall/keep":        admit("keepFirewall"),
	"POST /firewall/undo":        admit("undoFirewall"),
	"GET /firewall/translation":  {operation: "translateFirewall", needs: access.Admin, noTokens: true},
	"GET /firewall/log":          {operation: "getFirewallLog", needs: access.Admin, noTokens: true},
	"GET /networks":              read("listNetworks"),
	"POST /networks":             manage("createNetwork"),
	"DELETE /networks/{name}":    manage("deleteNetwork"),
	"GET /volumes":               read("listVolumes"),
	"POST /volumes":              manage("createVolume"),
	"DELETE /volumes/{name}":     manage("deleteVolume"),
	"GET /pools":                 read("listPools"),
	"POST /pools":                manage("createPool"),
	"DELETE /pools/{name}":       manage("deletePool"),
	"GET /stored-images":         read("listStoredImages"),
	"POST /stored-images":        manage("fetchImage"),
	"DELETE /stored-images":      manage("deleteImage"),
	"DELETE /stored-images/old":  manage("deleteOldImages"),
	"POST /stored-images/update": manage("updateImage"),
	"POST /stored-images/check":  {operation: "checkImages", needs: access.Admin}, // asks the registries, changes nothing
	"GET /build-cache":           read("listBuildCache"),
	"DELETE /build-cache":        manage("clearBuildCache"),
	"GET /registries":            {operation: "listRegistries", needs: access.Admin},
	"PUT /registries/{name}":     manage("setRegistry"),
	"DELETE /registries/{name}":  manage("deleteRegistry"),
	"GET /images":                {operation: "listImages", needs: access.Admin}, // asks Docker Hub, to create an instance
	"GET /alerts":                read("listAlerts"),
	"PUT /alerts/{id}/seen":      operate("hideAlert"),
	"DELETE /alerts/{id}/seen":   operate("showAlert"),
	"GET /settings":              read("getSettings"),
	"PATCH /settings":            manage("changeSettings"),
	"GET /updates":               read("getUpdates"),
	"GET /security":              {operation: "getSecurity", needs: access.Admin},

	"PUT /security/points/{id}/acceptance":    admit("acceptRisk"),
	"DELETE /security/points/{id}/acceptance": admit("reopenRisk"),

	"POST /updates/check":   {operation: "checkUpdates", needs: access.Operator}, // asks the site of VirtualFleet, changes nothing
	"POST /updates/install": admit("installUpdate"),
	"GET /sharing":          {operation: "getSharing", needs: access.Admin},
	"PATCH /sharing":        manage("changeSharing"),
	"GET /report":           {operation: "draftReport", needs: access.Admin}, // it has lines of the log
	"POST /report":          manage("sendReport"),
	"GET /events":           read("streamEvents"),
}

// forRoutines holds what a script may do beyond reading, when its routine has the role
// for it. It is a list of what is allowed, for whatever comes later to stay forbidden:
// a script creates nothing, deletes nothing, reads no secret, and starts no other one.
var forRoutines = map[string]bool{
	"startInstance": true, "stopInstance": true, "restartInstance": true, "startGroup": true, "stopGroup": true, "restartGroup": true,
	"backUpInstance": true, "runBackupSchedule": true, "checkBackup": true, "addSnapshot": true,
	"deployApp": true, "restoreRelease": true, "cancelRelease": true,
	"pauseInstance": true, "resumeInstance": true, "hideAlert": true, "showAlert": true,
}

// closedToRoutines says whether no script can make this request, whatever its role.
func (r rule) closedToRoutines() bool {
	if r.operation == "getAccess" { // the command line asks it who it talks to
		return false
	}
	return r.public || !forRoutines[r.operation] && (r.logged || r.needs != access.Viewer)
}

// guarded is a mux that applies the rules. It is the only place where the rights
// are decided.
type guarded struct {
	*http.ServeMux
	h *handler
}

func (g guarded) HandleFunc(pattern string, next func(http.ResponseWriter, *http.Request)) {
	found, ok := rules[strings.Replace(pattern, " "+BasePath, " ", 1)]
	if !ok {
		panic("no rule says who may use " + pattern)
	}
	g.Handle(pattern, g.h.guard(found, next))
}

// crashed notes a crash of a request, which the server survives, and lets it go on.
func (h *handler) crashed() {
	cause := recover()
	if cause == nil {
		return
	}
	if cause != http.ErrAbortHandler { //nolint:errorlint // the very value
		stack := string(debug.Stack())
		h.log.Error("a request crashed", "cause", cause, "stack", stack)
		h.service.NoteProblem(sharing.KindOf(fmt.Sprint(cause)), sharing.Places(stack)...)
	}
	panic(cause)
}

func (h *handler) guard(rule rule, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen := &observed{ResponseWriter: w}
		seen.entry.Action, seen.entry.Target = rule.operation, target(r)
		actor, known := access.Of(r.Context())
		if actor.Kind == access.Routine && rule.closedToRoutines() {
			h.fail(seen, instance.Errorf(instance.CodeForbidden, "the script of a routine cannot do this, whatever its role"))
			h.record(r.Context(), seen)
			return
		}
		if actor.Kind == access.Agent {
			veil, err := h.veil(r.Context(), w, rule.operation)
			if err != nil {
				h.fail(seen, err)
				return
			}
			seen.ResponseWriter = veil
		}
		if !rule.public {
			if !known {
				err := denied(r.Context())
				if instance.CodeOf(err) == instance.CodeUnauthorized { // else, the state cannot be read
					w.Header().Set("WWW-Authenticate", "Bearer")
				}
				h.fail(w, err)
				return
			}
			if !actor.Role.Allows(rule.needs) {
				err := instance.Errorf(instance.CodeForbidden, "the role %s does not allow this: it takes the role %s", actor.Role, rule.needs)
				err.Details = map[string]string{"role": string(actor.Role), "needs": string(rule.needs)}
				h.fail(seen, err)
				h.record(r.Context(), seen)
				return
			}
		}
		if rule.nearby && access.OriginOf(r.Context()).Outside {
			h.fail(w, errLocalOnly) // not logged: anyone can ask
			return
		}
		if rule.noTokens && (actor.Kind == access.Token || actor.Kind == access.Agent) {
			seen.details("needs", "person")
			h.fail(seen, instance.Errorf(instance.CodeForbidden, "an API token cannot do this: log in with an account"))
			h.record(r.Context(), seen)
			return
		}
		// What happens during an update may be forgotten.
		if rule.logged && !rule.public && rule.operation != "closeSession" && !isDryRun(r) && h.service.Updating(r.Context()) {
			h.fail(w, core.ErrUpdating)
			return
		}
		if actor.Kind == access.Agent && !h.letAgent(seen, r, rule, actor) {
			return
		}
		run := approvedIn(r.Context())
		if run != nil {
			seen.details("approval", run.ID)
			seen.details("approved_by", cmp.Or(run.By.Name, string(run.By.Kind)))
		}
		defer h.crashed()
		next(seen, r)
		if run != nil {
			run.operation = seen.entry.Operation
		}
		failedDryRun := seen.status >= http.StatusBadRequest && isDryRun(r)
		// Anyone can send a public request, as often as they like: of those that
		// fail, the log keeps the wrong guesses, which are limited.
		noise := rule.public && seen.status >= http.StatusBadRequest && !seen.guess
		if rule.logged && !seen.skip && !failedDryRun && !noise {
			h.record(r.Context(), seen)
		}
	})
}

func isDryRun(r *http.Request) bool {
	dry, _ := strconv.ParseBool(r.URL.Query().Get("dry_run"))
	return dry
}

// target is what a request is about, as far as its address tells.
func target(r *http.Request) string {
	if name := r.PathValue("instance"); name != "" {
		return name
	}
	if secret := r.PathValue("secret"); secret != "" {
		return r.PathValue("name") + "/" + secret
	}
	return cmp.Or(r.PathValue("name"), r.PathValue("host"), r.PathValue("domain"), r.PathValue("id"))
}

func (h *handler) record(ctx context.Context, seen *observed) {
	if seen.entry.Result == "" {
		seen.entry.Result = store.AuditDone
		if seen.status >= http.StatusBadRequest {
			seen.entry.Result = store.AuditFailed
		}
	}
	h.keeper.Record(ctx, seen.entry)
}

// observed is a response of which the audit log will keep something. The handlers
// complete the entry with note.
type observed struct {
	http.ResponseWriter
	status int
	skip   bool // nothing was done
	guess  bool // a password, a code or a token was wrong
	entry  store.AuditEntry
}

// Unwrap lets http.ResponseController and the WebSockets reach the connection.
func (o *observed) Unwrap() http.ResponseWriter { return o.ResponseWriter }

// WriteHeader implements http.ResponseWriter.
func (o *observed) WriteHeader(status int) {
	if o.status == 0 {
		o.status = status
	}
	o.ResponseWriter.WriteHeader(status)
}

// details adds a parameter that matters. It must not be a secret.
func (o *observed) details(key, value string) {
	if o.entry.Details == nil {
		o.entry.Details = map[string]string{}
	}
	o.entry.Details[key] = value
}

// changed keeps what a request asks to change: the numbers, the names and the
// choices, but only the presence of a certificate, whose key is a secret, and of a
// password. The body must hold no other secret.
func (o *observed) changed(body any) {
	data, err := json.Marshal(body)
	if err != nil {
		return
	}
	var fields map[string]any
	if json.Unmarshal(data, &fields) != nil {
		return
	}
	for key, value := range fields {
		if key == "password" {
			o.details(key, "changed")
			if value == "" {
				o.details(key, "removed")
			}
			continue
		}
		switch value := value.(type) {
		case string:
			o.details(key, value)
		case bool:
			o.details(key, strconv.FormatBool(value))
		case float64:
			o.details(key, strconv.FormatFloat(value, 'f', -1, 64))
		case []any:
			if text, err := json.Marshal(value); err == nil && (key == "from" || key == "allow") {
				o.details(key, string(text))
			}
		case map[string]any:
			if key == "certificate" {
				o.details(key, "changed")
				continue
			}
			if _, ok := value["certificate"].(map[string]any); ok {
				value["certificate"] = "changed"
			}
			if address, ok := value["url"]; ok && key == "heartbeat" {
				value["url"] = "changed" // it is a secret
				if address == "" {
					value["url"] = "removed"
				}
			}
			text, _ := json.Marshal(value)
			o.details(key, string(text))
		}
	}
}

// note returns what the audit log will keep of a response.
func note(w http.ResponseWriter) *observed {
	if o, ok := w.(*observed); ok {
		return o
	}
	return &observed{ResponseWriter: w}
}

// failed says why a request did not go well.
func (o *observed) failed(err error) {
	code := instance.CodeOf(err)
	o.entry.Code, o.entry.Result = string(code), store.AuditFailed
	var known *instance.Error
	if errors.As(err, &known) {
		o.entry.Message = known.Message
	}
	switch code {
	case instance.CodeUnauthorized, instance.CodeForbidden, instance.CodeTooManyAttempts, instance.CodeTOTPRequired, instance.CodeLocalOnly:
		o.entry.Result = store.AuditRefused
	case instance.CodeCodeRequired: // half a login
		o.skip = true
	}
	var refusal *accounts.Refusal
	if errors.As(err, &refusal) {
		o.skip, o.guess = refusal.Silent, true
		if refusal.Blocked {
			o.details("blocked", "15m")
		}
	}
}
