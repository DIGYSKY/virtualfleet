package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// right is what an AI agent may do with a request (ADR-0069).
type right struct {
	asks    bool // a person accepts it first
	deploys bool // only when its token says so
	// operates is for what starts, stops and cancels: also only when its token says so.
	operates bool
	// does says what it does, for a request that has no dry run. {name} is a part of the
	// address, and {.name} a field of the body.
	does string
	body any      // what it reads, when it has no dry run to check it
	with []string // what must not change on its target before someone accepts it
}

var (
	free   = right{}
	asking = right{asks: true}
	// acting has a dry run.
	acting = right{operates: true}
)

func asks(does string, body any, with ...string) right {
	return right{asks: true, does: does, body: body, with: with}
}

func deploys(does string, body any) right { return right{deploys: true, does: does, body: body} }

func operates(does string) right { return right{operates: true, does: does} }

// forAgents holds what an AI agent may do beyond what a viewer reads, when the role of its
// token allows it. Like forRoutines, it is a list of what is allowed, for whatever comes
// later to stay closed: nothing here touches an account, a token, a secret, a firewall, an
// update, nor what opens another service.
var forAgents = map[string]right{
	// It reads, and no answer holds a secret.
	"getSetupScript": free, "listScripts": free, "listSecrets": free, "getSecret": free, "listForges": free, "listRepositories": free,
	"listRegistries": free, "listDNSAccesses": free, "listOpenedDomains": free, "listImages": free, "checkImages": free,
	"checkEntrypoint": free, "checkRepository": free, "outlineRepository": free, "checkAdoption": free, "checkBackup": free,

	"startInstance": acting, "stopInstance": acting, "restartInstance": acting, "startGroup": acting, "stopGroup": acting, "restartGroup": acting,
	"pauseInstance":   operates("send nothing more from the entrypoint {name} to {instance}"),
	"resumeInstance":  operates("send requests from the entrypoint {name} to {instance} again"),
	"cancelRelease":   operates("give up the version {number} of the app {name}"),
	"cancelExecution": operates("stop the execution {number} of the routine {name}"),

	"deployApp":      deploys("deploy the app {name}", apiv1.Deployment{}),
	"restoreRelease": deploys("put the version {number} of the app {name} back online", nil),
	"createPreview":  deploys("preview the app {name}", apiv1.PreviewStart{}),
	"startPreview":   deploys("deploy the preview {preview} of the app {name} again", nil),

	"createInstance": asking, "deleteInstance": asking, "changeInstance": asking, "cloneInstance": asking, "resolveDrift": asking, "scale": asking,
	"createEntrypoint": asking, "changeEntrypoint": asking, "deleteEntrypoint": asking, "eraseEntrypointVisits": asking,
	"renewCertificate": asks("ask for a new certificate for the entrypoint {name}", nil),
	"createNetwork":    asking, "deleteNetwork": asking, "createVolume": asking, "deleteVolume": asking, "createPool": asking, "deletePool": asking,
	"fetchImage":  asks("download the image {.name}", apiv1.ImageFetch{}),
	"deleteImage": asking, "deleteOldImages": asking, "updateImage": asking, "clearBuildCache": asking,

	"createGroup": asks("create the group {.name}", apiv1.GroupCreate{}),
	"changeGroup": asking, "copyGroup": asking,
	"deleteGroup":   asks("delete the group {name}", nil, "instances"),
	"createProject": asks("create the project {.name}", apiv1.ProjectCreate{}),
	"changeProject": asks("change the project {name}", apiv1.ProjectChange{}),
	"deleteProject": asks("delete the project {name}", nil),

	"createApp":         asks("create the app {.name} in the project {name}", apiv1.AppCreate{}),
	"installApp":        asks("install {.template} from the catalog in the project {name}, as the app {.name}", apiv1.Installation{}),
	"changeApp":         asks("change the app {name}", apiv1.AppChange{}),
	"deleteApp":         asking,
	"updateApp":         asks("update the app {name}", apiv1.AppUpdateStart{}, "updates"),
	"answerSuggestions": asks("answer what the repository of the app {name} suggests", apiv1.SuggestionAnswers{}, "suggestions"),
	"changePreviews":    asks("change the previews of the app {name}", apiv1.PreviewsChange{}),
	"deletePreview":     asks("delete the preview {preview} of the app {name}", nil),

	"setScript":    asks("write the script {name}", apiv1.ScriptChange{}),
	"deleteScript": asking,
	"retryScripts": asks("run the scripts of {name} that failed again", nil),
	"setRoutine":   asks("write the routine {name}", apiv1.RoutineChange{}),
	"runRoutine":   asks("run the routine {name}", nil), "deleteRoutine": asking,

	"backUpInstance": asks("back up {name}", apiv1.BackupCreate{}),
	"addSnapshot":    asks("take the snapshot {.name} of {name}", apiv1.SnapshotCreate{}),
	"deleteSnapshot": asking, "revertSnapshot": asking, "restoreBackup": asking, "deleteBackup": asking,
	"setBackupSchedule":    asks("set the backup schedule {name}", apiv1.BackupScheduleChange{}),
	"runBackupSchedule":    asks("run the backup schedule {name}", nil),
	"deleteBackupSchedule": asking,

	"adoptInstances": asks("take instances over", apiv1.AdoptionCreate{}),
	"retryAdoption":  asks("go on with the adoption {id}", nil),
	"undoAdoption":   asks("undo the adoption {id}", nil),

	"setDomain":    asks("set the domain {domain}", apiv1.DomainChange{}),
	"deleteDomain": asking, "setSubdomain": asking, "deleteSubdomain": asking,
	"repairSubdomain": asks("put the records of {host} back at the provider", nil),
}

// forAgent returns what an AI agent may do with a request, if it may do it at all.
func (r rule) forAgent() (right, bool) {
	if given, ok := forAgents[r.operation]; ok {
		return given, true
	}
	// The command line asks getAccess who it talks to.
	return free, r.operation == "getAccess" || !r.public && !r.logged && r.needs == access.Viewer
}

// needsPerson says whether someone must accept this request first.
func (r right) needsPerson(actor access.Actor, operation string, body map[string]any) bool {
	if r.deploys {
		accept, _ := field(body, "accept").(bool)
		return actor.Agent.AsksToDeploy || operation == "deployApp" && accept // more than what the script may ask for
	}
	return r.asks || r.operates && actor.Agent.AsksToOperate
}

// hidden stands for what an agent does not see.
const hidden = "(hidden)"

// field reads a field as encoding/json does, whatever its case.
func field(fields map[string]any, name string) any {
	for key, value := range fields {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return nil
}

// closedFields are those that an agent never gives, wherever it asks for an instance or
// an entrypoint.
var closedFields = []string{"password", "firewall", "open", "accept_firewall", "secrets"}

// placesOfSettings are the fields that may hold the settings of an instance or of an entrypoint.
var placesOfSettings = []string{"settings", "entrypoint"}

// ClosedToAgents says whether an agent never gives this field of a body. path holds its name,
// after those of the fields around it.
func ClosedToAgents(path ...string) bool {
	if len(path) > 1 && slices.Contains(placesOfSettings, path[0]) {
		path = path[1:]
	}
	return len(path) == 1 && slices.Contains(closedFields, path[0]) || slices.Equal(path, []string{"certificate", "key"})
}

// closedField returns what a body holds and that is closed to the agents.
func closedField(body map[string]any) string {
	places := map[string]map[string]any{"": body}
	for _, name := range placesOfSettings {
		if inside, ok := field(body, name).(map[string]any); ok {
			places[name+"."] = inside
		}
	}
	for _, place := range slices.Sorted(maps.Keys(places)) {
		fields := places[place]
		for name := range fields {
			for _, closed := range closedFields {
				if strings.EqualFold(name, closed) {
					return place + closed
				}
			}
		}
		if certificate, ok := field(fields, "certificate").(map[string]any); ok && field(certificate, "key") != nil {
			return place + "certificate.key"
		}
	}
	return ""
}

// readAgentBody takes the body of a request, and gives it back in a single form: what a
// person reads before accepting is then what will be done.
func readAgentBody(w http.ResponseWriter, r *http.Request) (fields map[string]any, body []byte, err error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		return nil, nil, instance.Errorf(instance.CodeInvalid, "invalid request body: %s", err)
	}
	if raw = bytes.TrimSpace(raw); len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		err := decoder.Decode(&fields)
		if _, more := decoder.Token(); err == nil && more != io.EOF { //nolint:errorlint // the very value
			err = instance.Errorf(instance.CodeInvalid, "more than one object")
		}
		if err != nil || fields == nil {
			return nil, nil, instance.Errorf(instance.CodeInvalid, "the request body must be a JSON object")
		}
		if body, err = json.Marshal(fields); err != nil {
			return nil, nil, err
		}
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	return fields, body, nil
}

// letAgent says whether the request of an AI agent goes on now. Otherwise, it has been
// answered: it is closed to the agents, or it waits for a person.
func (h *handler) letAgent(seen *observed, r *http.Request, rule rule, actor access.Actor) bool {
	given, ok := rule.forAgent()
	if !ok {
		seen.details("needs", "person")
		h.fail(seen, instance.Errorf(instance.CodeForbidden, "an AI agent cannot do this, even with an approval: a person has to"))
		h.record(r.Context(), seen)
		return false
	}
	if r.Method == http.MethodGet {
		return true
	}
	fields, body, err := readAgentBody(seen, r)
	if err == nil {
		if name := closedField(fields); name != "" {
			seen.details("needs", "person")
			err = instance.Errorf(instance.CodeForbidden, "an AI agent cannot give %q: ask a person to do it", name)
		} else if bytes.Contains(body, []byte(hidden)) {
			err = instance.Errorf(instance.CodeInvalid, "%s stands for a value that is not shown to you: leave it out, so that it does not change", hidden)
		}
	}
	if err != nil {
		h.fail(seen, err)
		h.record(r.Context(), seen)
		return false
	}
	if isDryRun(r) || approvedIn(r.Context()) != nil || !given.needsPerson(actor, rule.operation, fields) {
		return true
	}
	h.ask(seen, r, rule, given, actor, fields, body)
	return false
}

// What often holds a secret, when a setting only has a name to tell it.
var (
	secretName = regexp.MustCompile(`(?i)pass|pwd|secret|token|credential|private|(?:api|access)[_-]?key|[_-]key$|^-*key$`)
	secretFlag = regexp.MustCompile(`(?i)((?:pass(?:word|wd)?|pwd|secret|token|credentials?|(?:api|access|private)[-_]?key)[\w-]*(?:\s*[=:]\s*|\s+))("[^"]*"|'[^']*'|\S+)`)
	secretURL  = regexp.MustCompile(`([a-zA-Z][\w+.-]*://[^\s/:@]*:)[^\s@]+@`)
)

func maskText(text string) string {
	return secretURL.ReplaceAllString(secretFlag.ReplaceAllString(text, "${1}"+hidden), "${1}"+hidden+"@")
}

// maskWords does it for a command, whose words are apart.
func maskWords(words []string) []string {
	out := slices.Clone(words)
	for i, word := range out {
		if out[i] = maskText(word); i > 0 && strings.HasPrefix(words[i-1], "-") && !strings.Contains(words[i-1], "=") && secretName.MatchString(words[i-1]) {
			out[i] = hidden
		}
	}
	return out
}

func maskValues(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	out := map[string]string{}
	for name := range values {
		out[name] = hidden
	}
	return out
}

// maskSettings hides from an agent what may be a secret in the settings of an instance.
func maskSettings(s *apiv1.InstanceSettings) {
	s.Env = maskValues(s.Env)
	if s.CloudConfig != "" {
		s.CloudConfig = hidden
	}
	s.Command, s.Entrypoint, s.BackupExport = maskWords(s.Command), maskWords(s.Entrypoint), maskText(s.BackupExport)
	if s.HealthCheck != nil {
		check := *s.HealthCheck
		check.Command = maskText(check.Command)
		s.HealthCheck = &check
	}
}

func isAgent(ctx context.Context) bool {
	actor, _ := access.Of(ctx)
	return actor.Kind == access.Agent
}

const (
	// A short value would hide words that are not secrets, which matters less in a log.
	shortestInLogs = 6
	shortest       = 12
	veilFresh      = time.Minute
)

// The answers that hold what programs wrote.
var logOperations = []string{"getLogs", "getReleaseLog", "getScriptLog", "getExecutionLog"}

// veiled keeps the secrets that VirtualFleet knows out of what an agent reads. Every line of a
// log, and every other answer, is written at once: none is cut in two.
type veiled struct {
	http.ResponseWriter
	values func() (*strings.Replacer, error)
	hides  *strings.Replacer
	at     time.Time
}

// Unwrap lets http.ResponseController reach the connection.
func (v *veiled) Unwrap() http.ResponseWriter { return v.ResponseWriter }

// Write implements http.ResponseWriter.
func (v *veiled) Write(data []byte) (int, error) {
	if time.Since(v.at) > veilFresh { // a log may be followed for days
		hides, err := v.values()
		if err != nil {
			return 0, err
		}
		v.hides, v.at = hides, time.Now()
	}
	if _, err := io.WriteString(v.ResponseWriter, v.hides.Replace(string(data))); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (h *handler) veil(ctx context.Context, w http.ResponseWriter, operation string) (*veiled, error) {
	length := shortest
	if slices.Contains(logOperations, operation) {
		length = shortestInLogs
	}
	values := func() (*strings.Replacer, error) {
		known, err := h.service.SecretValues(ctx)
		if err != nil {
			return nil, err
		}
		return hiding(known, length), nil
	}
	hides, err := values()
	return &veiled{ResponseWriter: w, values: values, hides: hides, at: time.Now()}, err
}

// hiding replaces the secrets that have at least this length, as they are or as JSON and
// addresses write them. A secret of several lines comes out one line at a time.
func hiding(secrets []string, length int) *strings.Replacer {
	forms := map[string]bool{}
	for _, secret := range secrets {
		for line := range strings.Lines(secret) {
			if line = strings.TrimSpace(line); len(line) < length || strings.Contains(hidden, line) {
				continue
			}
			quoted, _ := json.Marshal(line)
			for _, form := range []string{line, string(quoted[1 : len(quoted)-1]), url.QueryEscape(line), url.PathEscape(line)} {
				forms[form] = true
			}
		}
	}
	// The longest first: one may be the start of another.
	sorted := slices.SortedFunc(maps.Keys(forms), func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, form := range sorted {
		pairs = append(pairs, form, hidden)
	}
	return strings.NewReplacer(pairs...)
}

// checkBody reads a body as the request itself will, for an agent to learn at once that it
// is wrong.
func checkBody(body []byte, as any) error {
	if as == nil || len(body) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(reflect.New(reflect.TypeOf(as)).Interface()); err != nil {
		return instance.Errorf(instance.CodeInvalid, "invalid request body: %s", err)
	}
	return nil
}

// Need says what an AI agent needs to make a request.
type Need string

// What it may need.
const (
	NeedsNothing Need = "no"
	NeedsPerson  Need = "yes"
	// Only when its token says so.
	NeedsPersonToDeploy  Need = "to_deploy"
	NeedsPersonToOperate Need = "to_operate"
)

// NeedsOfAgents says what an AI agent needs for each operation that is open to it.
func NeedsOfAgents() map[string]Need {
	out := map[string]Need{}
	for _, r := range rules {
		given, open := r.forAgent()
		switch {
		case !open:
		case given.asks:
			out[r.operation] = NeedsPerson
		case given.deploys:
			out[r.operation] = NeedsPersonToDeploy
		case given.operates:
			out[r.operation] = NeedsPersonToOperate
		default:
			out[r.operation] = NeedsNothing
		}
	}
	return out
}
