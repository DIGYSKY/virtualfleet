package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// The settings of an instance have the same names here and in core, apart from
// these. A test checks that none is missing on either side.
const (
	apiVolumes  = "volumes"
	coreVolumes = "mounts"
	hiddenHash  = "password_hash" // never leaves the server
)

// secretSettings often hold a password or a token.
var secretSettings = []string{"backup_export", "cloud_config", "command", "entrypoint", "health_check", "ssh_keys"}

func rename(fields map[string]json.RawMessage, from, to string) {
	if value, ok := fields[from]; ok {
		delete(fields, from)
		fields[to] = value
	}
}

// specFields gives the settings under their public names, without the values of the
// variables that are secrets.
func specFields(s instance.Spec) map[string]json.RawMessage {
	fields := s.Shown().Fields()
	delete(fields, hiddenHash)
	rename(fields, coreVolumes, apiVolumes)
	return fields
}

// convert goes from one type to another that has the same names in JSON.
func convertJSON(from, to any) error {
	data, err := json.Marshal(from)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(to); err != nil {
		var wrong *json.UnmarshalTypeError
		if errors.As(err, &wrong) {
			return instance.Errorf(instance.CodeInvalid, "%s cannot be %s", wrong.Field, wrong.Value)
		}
		return instance.Errorf(instance.CodeInvalid, "%s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

func toInstanceSettings(s instance.Spec) (*apiv1.InstanceSettings, error) {
	out := &apiv1.InstanceSettings{}
	return out, convertJSON(specFields(s), out)
}

// fromInstanceSettings checks only what the types of core cannot hold.
func fromInstanceSettings(s apiv1.InstanceSettings) (instance.Spec, error) {
	for _, p := range s.Ports {
		if p.Container < 1 || p.Container > 65535 || p.Host < 0 || p.Host > 65535 {
			return instance.Spec{}, instance.Errorf(instance.CodeInvalid, "port %d:%d is out of range", p.Host, p.Container)
		}
	}
	var fields map[string]json.RawMessage
	if err := convertJSON(s, &fields); err != nil {
		return instance.Spec{}, err
	}
	rename(fields, apiVolumes, coreVolumes)
	for name, secret := range s.EnvSecrets {
		if _, there := s.Env[name]; there {
			return instance.Spec{}, instance.Errorf(instance.CodeInvalid, "the variable %s has a value and a secret: choose one", name)
		}
		if secret == "" {
			return instance.Spec{}, instance.Errorf(instance.CodeInvalid, "say which secret the variable %s is", name)
		}
	}
	for name, secret := range s.FileSecrets {
		if secret == "" {
			return instance.Spec{}, instance.Errorf(instance.CodeInvalid, "say which secret the file %s is", name)
		}
	}
	var out instance.Spec
	return out, convertJSON(fields, &out)
}

// oneOrigin takes away the value of a variable that becomes a secret, and the secret
// of one that gets a value, or that goes away.
func oneOrigin(current, change map[string]any) {
	values, _ := change["env"].(map[string]any)
	secrets, _ := change["env_secrets"].(map[string]any)
	drop := func(setting, name string) {
		if fields, ok := current[setting].(map[string]any); ok {
			delete(fields, name)
		}
	}
	for name := range values {
		drop("env_secrets", name)
	}
	for name, secret := range secrets {
		if secret != nil {
			drop("env", name)
		}
	}
}

// merge applies a change as RFC 7396 says: null takes a value away.
func merge(value, change any) any {
	fields, ok := change.(map[string]any)
	if !ok {
		return change
	}
	before, _ := value.(map[string]any)
	out := maps.Clone(before)
	if out == nil {
		out = map[string]any{}
	}
	for name, v := range fields {
		if v == nil {
			delete(out, name)
		} else {
			out[name] = merge(out[name], v)
		}
	}
	return out
}

// editSettings returns what gives the new settings from the current ones.
func editSettings(change map[string]any) func(instance.Spec) (instance.Spec, error) {
	return func(before instance.Spec) (instance.Spec, error) {
		var current map[string]any
		if err := convertJSON(specFields(before), &current); err != nil {
			return before, err
		}
		oneOrigin(current, change)
		var settings apiv1.InstanceSettings
		if err := convertJSON(merge(current, change), &settings); err != nil {
			return before, err
		}
		return fromInstanceSettings(settings)
	}
}

func fromCreate(c apiv1.InstanceCreate) (core.CreateRequest, error) {
	if !c.Type.Valid() {
		return core.CreateRequest{}, instance.Errorf(instance.CodeInvalid, "unknown type %q: use vm or ctr", c.Type)
	}
	req := core.CreateRequest{Name: c.Name, Kind: instance.Kind(c.Type), Group: c.Group, Password: c.Password, Scripts: c.Scripts, Values: c.Values}
	var fields map[string]json.RawMessage
	if err := convertJSON(c, &fields); err != nil {
		return req, err
	}
	for _, name := range []string{"name", "type", "group", "password", "scripts", "values"} {
		delete(fields, name)
	}
	var settings apiv1.InstanceSettings
	err := convertJSON(fields, &settings)
	if err == nil {
		req.Spec, err = fromInstanceSettings(settings)
	}
	for _, d := range req.Spec.Disks {
		if err == nil && d != nil && d.Owner != "" {
			err = instance.Errorf(instance.CodeInvalid, "the disk %s cannot be given to an app", d.Name)
		}
	}
	return req, err
}

var settingNames = func() map[string]bool {
	out := map[string]bool{"group": true}
	for field := range reflect.TypeFor[apiv1.InstanceSettings]().Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		out[name] = true
	}
	return out
}()

// auditSettings keeps the choices, but only the names of what may be secret.
func auditSettings(entry *observed, change map[string]any) {
	for name, value := range change {
		if !settingNames[name] { // perhaps a secret that a creation takes
			entry.details(name, "refused")
			continue
		}
		if value == nil {
			entry.details(name, "default")
			continue
		}
		if slices.Contains(secretSettings, name) {
			entry.details(name, "changed")
			continue
		}
		if variables, ok := value.(map[string]any); ok && (name == "env" || name == "env_secrets" || name == "file_secrets") {
			entry.details(name, strings.Join(slices.Sorted(maps.Keys(variables)), ", "))
			continue
		}
		if text, ok := value.(string); ok {
			entry.details(name, text)
			continue
		}
		text, _ := json.Marshal(value)
		entry.details(name, string(text))
	}
}

func gracePeriod(timeout *int) (*time.Duration, error) {
	if timeout == nil {
		return nil, nil //nolint:nilnil // the default
	}
	if *timeout < 0 || *timeout > maxTimeout {
		return nil, instance.Errorf(instance.CodeInvalid, "timeout must be between 0 and %d seconds", maxTimeout)
	}
	return new(time.Duration(*timeout) * time.Second), nil
}

func (h *handler) ChangeInstance(w http.ResponseWriter, r *http.Request, name string, p apiv1.ChangeInstanceParams) {
	var change map[string]any // not InstanceChange, which cannot tell null from nothing
	err := readJSON(w, r, &change)
	timeout, wrong := gracePeriod(p.Timeout)
	if err = errors.Join(err, wrong); err != nil {
		h.fail(w, err)
		return
	}
	req := core.ChangeRequest{Name: name, Restart: p.Restart, Timeout: timeout}
	if password, given := change["password"]; given {
		text, ok := password.(string)
		if !ok || text == "" {
			h.fail(w, instance.Errorf(instance.CodeInvalid, "give the new password: it cannot be taken away"))
			return
		}
		req.Password = text
		delete(change, "password")
		note(w).details("password", "changed")
	}
	auditSettings(note(w), change)
	if p.Restart {
		note(w).details("restart_now", strconv.FormatBool(p.Restart))
	}
	if group, given := change["group"]; given {
		text, ok := group.(string)
		if !ok && group != nil {
			h.fail(w, instance.Errorf(instance.CodeInvalid, "group must be a name"))
			return
		}
		if req.Group = text; text == "" {
			req.Group = instance.DefaultGroup
		}
		delete(change, "group")
	}
	req.Edit = editSettings(change)
	for setting, value := range change {
		if value == nil {
			req.Reset = append(req.Reset, setting)
		}
	}
	if p.DryRun {
		plan, err := h.service.PlanChange(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	op, err := h.service.Change(r.Context(), req)
	h.answerOperation(w, op, err)
}

func (h *handler) CloneInstance(w http.ResponseWriter, r *http.Request, name string, p apiv1.CloneInstanceParams) {
	var body apiv1.InstanceClone
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).details("source", name)
	req := core.CloneRequest{Source: name, Name: body.Name, Group: body.Group}
	if p.DryRun {
		plan, err := h.service.PlanClone(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	op, err := h.service.Clone(r.Context(), req)
	h.answerOperation(w, op, err)
}

func (h *handler) ResolveDrift(w http.ResponseWriter, r *http.Request, name string, p apiv1.ResolveDriftParams) {
	var body apiv1.DriftChoice
	err := readJSON(w, r, &body)
	if err == nil && !body.Choice.Valid() {
		err = instance.Errorf(instance.CodeInvalid, "unknown choice %q: use accept or restore", body.Choice)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("choice", string(body.Choice))
	req := core.DriftRequest{Name: name, Kind: instance.Kind(p.Type), Accept: body.Choice == apiv1.DriftAccept}
	if p.DryRun {
		plan, err := h.service.PlanDrift(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	op, err := h.service.SettleDrift(r.Context(), req)
	if err == nil && op == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.answerOperation(w, *op, nil)
}

func toChange(c instance.Changed) apiv1.SettingChange {
	out := apiv1.SettingChange{Setting: c.Setting, Effect: apiv1.SettingChangeEffect(c.Effect)}
	if c.Setting == coreVolumes {
		out.Setting = apiVolumes
	}
	if c.Before != nil {
		out.Before = c.Before
	}
	if c.After != nil {
		out.After = c.After
	}
	return out
}
