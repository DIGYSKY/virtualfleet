package compose

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/dotenv"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/template"
	"github.com/compose-spec/compose-go/v2/tree"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/sirupsen/logrus"
	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	envFile   = ".env"
	hidden    = "***"
	minHidden = 4 // letters: hiding a shorter value would hide half of a message

	projectName = "COMPOSE_PROJECT_NAME"
	profiles    = "COMPOSE_PROFILES"
)

func init() {
	logrus.SetOutput(io.Discard) // only the library writes there, sometimes with values
}

// handled are the options that VirtualFleet applies. A list or a map counts with what it
// holds, unless something of it is named.
var handled = paths("",
	"version", "name", "networks.*.name", "networks.*.driver", "networks.*.external", "volumes.*.name", "volumes.*.driver",
	"volumes.*.external", "configs.*.name", "configs.*.file", "configs.*.content", "configs.*.environment", "configs.*.external",
	"secrets.*.name", "secrets.*.file", "secrets.*.environment", "secrets.*.external", "secrets.*.Content", "secrets.*.content",
)

var handledInService = paths("services.*.",
	"image", "build.context", "build.dockerfile", "build.target", "build.args.*", "build.args", "build.no_cache", "build.secrets.[].source",
	"build.secrets.[].target", "command", "entrypoint", "environment", "environment.*", "env_file.[].path", "env_file.[].required",
	"ports.[].target", "ports.[].published", "ports.[].host_ip", "ports.[].protocol", "ports.[].mode", "ports.[].name", "ports.[].app_protocol",
	"expose", "volumes.[].type", "volumes.[].source", "volumes.[].target", "volumes.[].read_only", "volumes.[].bind.create_host_path",
	"volumes.[].bind.selinux", "volumes.[].consistency", "volumes.[].volume.subpath", "volumes.[].tmpfs.size", "volumes.[].tmpfs.mode",
	"depends_on.*.condition", "depends_on.*.required", "depends_on.*.restart", "healthcheck.test", "healthcheck.interval",
	"healthcheck.timeout", "healthcheck.retries", "healthcheck.start_period", "healthcheck.disable", "restart", "name", "container_name",
	"hostname", "user", "working_dir", "init", "read_only", "privileged", "cap_add", "cap_drop", "devices.[].source", "devices.[].target",
	"devices.[].permissions", "gpus.[].capabilities", "gpus.[].driver", "gpus.[].count", "security_opt", "network_mode", "networks.*.aliases",
	"links", "dns", "extra_hosts", "extra_hosts.*", "tmpfs", "shm_size", "sysctls", "sysctls.*", "ulimits.*", "ulimits.*.soft", "ulimits.*.hard",
	"stop_grace_period", "stop_signal", "cpus", "cpuset", "mem_limit", "memswap_limit", "pids_limit", "scale", "pull_policy", "profiles",
	"logging.driver", "logging.options.*", "logging.options", "deploy.mode", "deploy.replicas", "deploy.resources.limits.cpus", "deploy.resources.limits.memory",
	"deploy.resources.limits.pids", "deploy.resources.reservations.devices.[].capabilities", "deploy.resources.reservations.devices.[].driver",
	"deploy.resources.reservations.devices.[].count", "deploy.restart_policy.condition", "configs.[].source", "configs.[].target",
	"configs.[].uid", "configs.[].gid", "configs.[].mode", "secrets.[].source", "secrets.[].target", "secrets.[].uid", "secrets.[].gid",
	"secrets.[].mode",
)

// harmless are the options that change nothing essential when they are left out.
var harmless = slices.Concat(paths("services.*.",
	"annotations", "attach", "labels", "label_file", "develop", "tty", "stdin_open", "platform", "mem_reservation", "mem_swappiness", "cpu_shares", "oom_score_adj",
	"build.labels", "build.tags", "build.cache_from", "build.cache_to", "build.platforms", "build.provenance", "build.sbom", "build.pull",
	"healthcheck.start_interval", "deploy.labels", "deploy.update_config", "deploy.rollback_config", "deploy.placement", "deploy.endpoint_mode",
	"deploy.resources.reservations.cpus", "deploy.resources.reservations.memory", "deploy.restart_policy.delay",
	"deploy.restart_policy.max_attempts", "deploy.restart_policy.window", "networks.*.priority", "networks.*.gw_priority", "volumes.[].volume.labels",
	"build.secrets.[].uid", "build.secrets.[].gid", "build.secrets.[].mode",
), paths("",
	"networks.*.labels", "networks.*.internal", "networks.*.ipam", "networks.*.attachable", "networks.*.enable_ipv4", "networks.*.enable_ipv6",
	"volumes.*.labels", "configs.*.labels", "secrets.*.labels",
))

// harmlessKinds are the harmless options that would be tiresome to name.
var silent = paths("services.*.", "attach", "develop", "tty", "stdin_open", "annotations", "build.labels", "build.tags")

func paths(prefix string, names ...string) []tree.Path {
	out := make([]tree.Path, len(names))
	for i, name := range names {
		out[i] = tree.Path(prefix + name)
	}
	return out
}

func matches(list []tree.Path, p tree.Path) bool { return slices.ContainsFunc(list, p.Matches) }

// noOther refuses the files that a file refers to: they would be read from the node.
type noOther struct{}

func (noOther) Accept(string) bool { return true }

func (noOther) Load(_ context.Context, name string) (string, error) {
	return "", invalid("a service extends the one of another file, %s: VirtualFleet only reads one file", name)
}

func (noOther) Dir(string) string { return "" }

// loaded is a file, and what was learned while reading it.
type loaded struct {
	*types.Project
	dir       string // of the file, in the repository
	values    map[string]string
	notes     []Note
	missing   map[string]bool // the variables without a value
	variables []Variable
}

func (l *loaded) lookup(name string) (string, bool) {
	value, found := l.values[name]
	return value, found
}

// hide removes the values of the app from a message.
func hide(text string, values map[string]string) string {
	for _, value := range values {
		if len(value) >= minHidden {
			text = strings.ReplaceAll(text, value, hidden)
		}
	}
	return text
}

// load reads the file of a bundle. The variables are there even when it fails.
func load(ctx context.Context, b Bundle, o Options) (*loaded, error) {
	l := &loaded{dir: path.Dir(b.File), values: map[string]string{}, missing: map[string]bool{}}
	ofRepository := map[string]string{}
	if text, found := b.Env[path.Join(l.dir, envFile)]; found {
		var err error
		if ofRepository, err = readEnv(text, o.Values); err != nil {
			return l, invalid("%s cannot be read: %s", path.Join(l.dir, envFile), hide(err.Error(), o.Values))
		}
		maps.Copy(l.values, ofRepository)
	}
	l.values[projectName] = o.App
	maps.Copy(l.values, o.Values)

	var raw map[string]any
	if err := yaml.Unmarshal([]byte(b.Text), &raw); err != nil {
		return l, invalid("%s cannot be read: %s", b.File, err)
	}
	used := template.ExtractVariables(raw, template.DefaultPattern)
	for _, name := range passed(raw) {
		if _, listed := used[name]; !listed {
			used[name] = template.Variable{Name: name}
		}
	}

	var unknown []loader.UnsupportedAttribute
	project, err := loader.LoadWithContext(ctx, types.ConfigDetails{
		WorkingDir: "/", Environment: l.values, ConfigFiles: []types.ConfigFile{{Filename: b.File, Content: []byte(b.Text)}},
	}, func(options *loader.Options) {
		options.SetProjectName(o.App, true)
		options.SkipInclude, options.SkipResolveEnvironment, options.SkipResolveLabels, options.ResolvePaths = true, true, true, false
		options.ResourceLoaders = []loader.ResourceLoader{noOther{}}
		options.Interpolate.LookupValue = l.lookup
		options.Interpolate.Substitute = l.substitute
		options.Profiles = strings.FieldsFunc(l.values[profiles], func(r rune) bool { return r == ',' })
	}, loader.WithSupportedAttributes(slices.Concat(handled, handledInService), func(list []loader.UnsupportedAttribute) { unknown = list }))

	defer func() {
		for _, name := range slices.Sorted(maps.Keys(used)) {
			if strings.HasPrefix(name, "COMPOSE_") {
				continue
			}
			value, committed := ofRepository[name]
			if !committed {
				value = used[name].DefaultValue
			}
			l.variables = append(l.variables, Variable{Name: name, Default: value, Required: l.missing[name]})
		}
	}()
	var refused []string
	for _, u := range unknown {
		service, option := inService(u.Path)
		switch {
		case !matches(harmless, u.Path):
			refused = append(refused, u.Path.String())
		case !matches(silent, u.Path):
			l.notes = append(l.notes, Note{Code: NoteIgnored, Service: service, What: option})
		}
	}
	if len(refused) > 0 {
		return l, invalid("%s: VirtualFleet cannot apply these options, remove them or use another file: %s", b.File, strings.Join(slices.Compact(refused), ", "))
	}
	if err != nil {
		var known *instance.Error
		if errors.As(err, &known) {
			return l, known
		}
		return l, invalid("%s: %s", b.File, hide(err.Error(), o.Values))
	}
	l.Project = project
	for _, list := range []map[string]types.FileObjectConfig{objects(project.Secrets), objects(project.Configs)} {
		for _, c := range list {
			if _, found := l.values[c.Environment]; c.Environment != "" && !found {
				l.missing[c.Environment] = true
			}
		}
	}
	if len(l.missing) > 0 && !o.Draft {
		return l, invalid("%s uses variables that have no value: %s. Give them one in the settings of the app, even an empty one",
			b.File, strings.Join(slices.Sorted(maps.Keys(l.missing)), ", "))
	}
	return l, nil
}

// passed lists the variables that a file takes by their name alone, for a service,
// a configuration or a secret.
func passed(raw map[string]any) []string {
	var out []string
	each := func(section, field string, do func(value any)) {
		list, _ := raw[section].(map[string]any)
		for _, one := range list {
			if fields, ok := one.(map[string]any); ok {
				do(fields[field])
			}
		}
	}
	each("services", "environment", func(value any) {
		switch list := value.(type) {
		case map[string]any:
			for name, v := range list {
				if v == nil {
					out = append(out, name)
				}
			}
		case []any:
			for _, item := range list {
				if name, ok := item.(string); ok && !strings.Contains(name, "=") && !strings.Contains(name, "$") {
					out = append(out, name)
				}
			}
		}
	})
	for _, section := range []string{"secrets", "configs"} {
		each(section, "environment", func(value any) {
			if name, ok := value.(string); ok && !strings.Contains(name, "$") {
				out = append(out, name)
			}
		})
	}
	return out
}

func objects[T types.SecretConfig | types.ConfigObjConfig](list map[string]T) map[string]types.FileObjectConfig {
	out := make(map[string]types.FileObjectConfig, len(list))
	for name, c := range list {
		out[name] = types.FileObjectConfig(c)
	}
	return out
}

// inService cuts a path such as services.web.labels.
func inService(p tree.Path) (service, option string) {
	parts := p.Parts()
	if len(parts) < 3 || parts[0] != "services" {
		return "", p.String()
	}
	return parts[1], strings.Join(parts[2:], ".")
}

// substitute replaces the variables of a text, and remembers those that have no
// value: Compose would make them empty, which is a bad password.
func (l *loaded) substitute(text string, mapping template.Mapping) (string, error) {
	return template.SubstituteWithOptions(text, mapping, template.WithoutLogging,
		template.WithReplacementFunction(func(part string, mapping template.Mapping, config *template.Config) (string, error) {
			value, applied, err := template.DefaultReplacementAppliedFunc(part, mapping, config)
			var required *template.MissingRequiredError
			if errors.As(err, &required) {
				l.missing[required.Variable] = true
				return "", nil
			}
			if err == nil && !applied {
				groups := template.DefaultPattern.FindStringSubmatch(part)
				name := cmp.Or(groups[template.DefaultPattern.SubexpIndex("named")], groups[template.DefaultPattern.SubexpIndex("braced")])
				if name != "" {
					l.missing[name] = true
				}
			}
			return value, err
		}))
}

// readEnv reads a file of variables, which may use other ones.
func readEnv(text string, values map[string]string) (map[string]string, error) {
	return dotenv.ParseWithLookup(bytes.NewBufferString(text), func(name string) (string, bool) {
		value, found := values[name]
		return value, found
	})
}

// inRepository gives the path of something that the file names, from the root of
// the repository.
func (l *loaded) inRepository(name string) (string, error) {
	full := path.Join(l.dir, name)
	if path.IsAbs(name) || !filepath.IsLocal(filepath.FromSlash(full)) {
		return "", invalid("%q is not in the repository", name)
	}
	return full, nil
}

func readText(root *os.Root, name string) (string, error) {
	file, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", invalid("%q is not a file of the repository", name)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	if err == nil && len(data) > maxFile {
		err = invalid("%q is too large: %d KiB at most", name, maxFile>>10)
	}
	return string(data), err
}

// Collect takes from a repository what the file needs, so that the version can be
// put online again without it.
func Collect(ctx context.Context, root *os.Root, file string, o Options) (Bundle, error) {
	b := Bundle{File: path.Clean(file), Env: map[string]string{}, Paths: map[string]Kind{}}
	var err error
	if b.Text, err = readText(root, b.File); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = invalid("the repository has no %q", file)
		}
		return b, err
	}
	own := path.Join(path.Dir(b.File), envFile)
	if text, err := readText(root, own); err == nil {
		b.Env[own] = text
	} else if !errors.Is(err, fs.ErrNotExist) {
		return b, err
	}
	l, err := load(ctx, b, o)
	if err != nil {
		return b, err
	}
	for _, s := range l.Services {
		for _, f := range s.EnvFiles {
			name, err := l.inRepository(f.Path)
			if err != nil {
				return b, err
			}
			if name == own {
				continue // the variables of the app stand for it
			}
			text, err := readText(root, name)
			switch {
			case errors.Is(err, fs.ErrNotExist) && !bool(f.Required):
				continue
			case errors.Is(err, fs.ErrNotExist) && o.Draft:
				l.notes = append(l.notes, Note{Code: NoteIgnored, Service: s.Name, What: "env_file " + name})
				continue
			case errors.Is(err, fs.ErrNotExist):
				return b, invalid("%s: the repository has no %q", s.Name, name)
			case err != nil:
				return b, err
			}
			b.Env[name] = text
		}
		for _, v := range s.Volumes {
			if v.Type == types.VolumeTypeBind && !path.IsAbs(v.Source) && !strings.HasPrefix(v.Source, "~") {
				if err := b.look(root, l, v.Source); err != nil {
					return b, err
				}
			}
		}
	}
	for _, list := range []map[string]types.FileObjectConfig{objects(l.Secrets), objects(l.Configs)} {
		for _, c := range list {
			if c.File != "" {
				if err := b.look(root, l, c.File); err != nil {
					return b, err
				}
			}
		}
	}
	return b, nil
}

// look records what a path of the repository leads to.
func (b *Bundle) look(root *os.Root, l *loaded, name string) error {
	full, err := l.inRepository(name)
	if err != nil {
		return err
	}
	info, err := root.Stat(filepath.FromSlash(full))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		b.Paths[full] = None
	case err != nil:
		return invalid("%q cannot be read in the repository: it may lead out of it", full)
	case info.Mode().IsRegular():
		b.Paths[full] = File
	case !info.IsDir():
		return invalid("%q is neither a file nor a directory", full)
	default:
		b.Paths[full] = Directory
		if empty, err := placeholder(root, full); err != nil {
			return err
		} else if empty {
			b.Paths[full] = None
		}
	}
	return nil
}

// placeholder says whether a directory is only there for Git to keep it.
func placeholder(root *os.Root, name string) (bool, error) {
	dir, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return false, err
	}
	defer func() { _ = dir.Close() }()
	names, err := dir.Readdirnames(maxKeepers + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return !slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(keepers, n) }), nil
}

const maxKeepers = 3

var keepers = []string{".gitkeep", ".keep", ".gitignore"}
