//go:build integration

package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/catalog"
	"github.com/DIGYSKY/virtualfleet/internal/cli"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

// catalogServer has no authority for its certificates: nothing leaves the test.
func catalogServer(t *testing.T) (c *client.Client, project string) {
	t.Helper()
	// The path of a socket is short, and t.TempDir has the name of the test.
	state, err := os.MkdirTemp("", "vf")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(state) })
	c, _ = serve(t, state, "--acme-directory", "https://127.0.0.1:1/directory")
	if code := cli.Execute(t.Context(), []string{"--socket", filepath.Join(state, "a.sock"), "add", "destination", "disk", "path=" + shelf(t)}, strings.NewReader(""), testWriter{t}, testWriter{t}); code != cli.ExitOK {
		t.Fatal("no destination")
	}
	project = unique("it")
	dropGroupNetwork(t, project)
	if resp, err := c.CreateProjectWithResponse(t.Context(), apiv1.ProjectCreate{Name: project}); err != nil || resp.JSON201 == nil {
		t.Fatalf("project: %v %s", err, resp.Body)
	}
	return c, project
}

func install(ctx context.Context, t *testing.T, c *client.Client, project string, body apiv1.Installation) map[string]string {
	t.Helper()
	t.Cleanup(func() { // in case of a failure
		for _, what := range [][2]string{{"ps -aq --filter name=^" + body.Name + "-", "rm -f"}, {"volume ls -q --filter name=^" + body.Name, "volume rm"}, {"network ls -q --filter name=^" + body.Name + "$", "network rm"}} {
			out, _ := exec.Command("docker", strings.Fields(what[0])...).Output()
			for id := range strings.FieldsSeq(string(out)) {
				_ = exec.Command("docker", append(strings.Fields(what[1]), id)...).Run()
			}
		}
	})
	resp, err := c.InstallAppWithResponse(ctx, project, body)
	if err != nil || resp.JSON201 == nil {
		t.Fatalf("install: %v %s", err, resp.Body)
	}
	awaitRelease(ctx, t, c, body.Name, 1)
	return accessTo(ctx, t, c, body.Name)
}

func accessTo(ctx context.Context, t *testing.T, c *client.Client, name string) map[string]string {
	t.Helper()
	way, err := c.GetAppAccessWithResponse(ctx, name)
	if err != nil || way.JSON200 == nil {
		t.Fatalf("access: %v %s", err, way.Body)
	}
	out := map[string]string{}
	for _, v := range slices.Concat(way.JSON200.Values, way.JSON200.Gives) {
		out[v.Name] = v.Value
	}
	return out
}

func removeApp(ctx context.Context, t *testing.T, c *client.Client, name string) {
	t.Helper()
	resp, err := c.DeleteAppWithResponse(ctx, name, &apiv1.DeleteAppParams{})
	if err != nil || resp.JSON202 == nil {
		t.Fatalf("delete: %v %s", err, resp.Body)
	}
	await(t, c, resp.JSON202, nil)
	left := name
	for deadline := time.Now().Add(time.Minute); left != "" && time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		left = dockerCLI(t, "volume", "ls", "-q", "--filter", "name=^"+name) // the files go a little later
	}
	if left != "" {
		t.Errorf("volumes of %s are left: %s", name, left)
	}
}

// An app of the project reaches the one of the catalog by its name, with what it gives.
func TestLinkToAnInstalledApp(t *testing.T) {
	alone(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	c, project := catalogServer(t)
	f, cache, site := sourcetest.New(t), unique("cache"), unique("site")
	given := install(ctx, t, c, project, apiv1.Installation{Name: cache, Template: "valkey"})
	f.Repository("site", map[string]string{"Dockerfile": "FROM " + testImage + "\nCMD [\"sleep\", \"3600\"]\n"})
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", site).Run() })
	resp, err := c.CreateAppWithResponse(ctx, project, apiv1.AppCreate{
		Name: site, Repository: f.URL + "/site", Trigger: new(apiv1.OnDemand), Links: &[]apiv1.AppLinkCreate{{App: cache}},
	})
	if err != nil || resp.JSON201 == nil {
		t.Fatalf("app: %v %s", err, resp.Body)
	}
	awaitRelease(ctx, t, c, site, 1)
	ping := `printf 'AUTH %s\r\nPING\r\nQUIT\r\n' "$REDIS_PASSWORD" | nc -w 3 "$REDIS_HOST" "$REDIS_PORT"`
	if out := dockerCLI(t, "exec", site, "sh", "-c", ping); !strings.Contains(out, "+PONG") || given["REDIS_HOST"] != cache {
		t.Errorf("answer = %q", out)
	}
	if out := dockerCLI(t, "exec", site, "nslookup", cache); !strings.Contains(out, "Address") {
		t.Errorf("name = %q", out)
	}
	del, err := c.DeleteAppWithResponse(ctx, site, &apiv1.DeleteAppParams{})
	if err != nil || del.JSON202 == nil {
		t.Fatalf("delete: %v %s", err, del.Body)
	}
	await(t, c, del.JSON202, nil)
	removeApp(ctx, t, c, cache)
}

// Every app of the catalog starts and lets someone in. It downloads some gigabytes: only
// for those that VF_CATALOG names, or all.
func TestEveryAppOfTheCatalog(t *testing.T) {
	alone(t)
	wanted := os.Getenv("VF_CATALOG")
	if wanted == "" {
		t.Skip("set VF_CATALOG to all, or to some names")
	}
	const domain = "app.example.org"
	inside := func(service, command string) func(*testing.T, string, map[string]string) string {
		return func(t *testing.T, name string, given map[string]string) string {
			args := []string{"exec"}
			for key, value := range given {
				args = append(args, "-e", key+"="+value)
			}
			return dockerCLI(t, append(args, name+"-"+service, "sh", "-c", command)...)
		}
	}
	beside := func(image, command string) func(*testing.T, string, map[string]string) string {
		return func(t *testing.T, name string, given map[string]string) string {
			args := []string{"run", "--rm", "--network", name, "--entrypoint", "sh"}
			for key, value := range given {
				args = append(args, "-e", key+"="+value)
			}
			return dockerCLI(t, append(args, image, "-c", command)...)
		}
	}
	psql := beside("postgres:18.7-trixie", `psql "$DATABASE_URL" -Atc "select 'works'" && psql "${DATABASE_DIRECT_URL:-$DATABASE_URL}" -Atc "select 'direct'"`)
	maria := beside("mariadb:12.3.4-noble", `mariadb -h "$MYSQL_HOST" -u "$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" -Ne "select 'works'"`)
	cloud := inside("web", `curl -fsS -H "Host: `+domain+`" -H "OCS-APIRequest: true" -u "$ADMIN_USER:$ADMIN_PASSWORD" "http://127.0.0.1/ocs/v2.php/cloud/user?format=json"`)
	for _, a := range []struct {
		template, line, option, next string
		https                        bool
		check                        func(*testing.T, string, map[string]string) string
		want                         string
	}{
		{template: "postgresql", check: psql, want: "works\ndirect"},
		{template: "postgresql", line: "19", option: "POOL", check: psql, want: "works\ndirect"},
		{template: "mariadb", check: maria, want: "works"},
		{template: "mariadb", line: "11.8", check: maria, want: "works"},
		{template: "valkey", check: beside("valkey/valkey:9.2.2-alpine", `valkey-cli -u "$REDIS_URL" ping`), want: "PONG"},
		{
			template: "garage", want: "hello",
			check: beside("curlimages/curl:latest", `s3() { curl -fsS --aws-sigv4 "aws:amz:$AWS_REGION:s3" -u "$AWS_ACCESS_KEY_ID:$AWS_SECRET_ACCESS_KEY" "$@" "$S3_ENDPOINT/$S3_BUCKET/one"; }; s3 -X PUT --data-binary hello && s3`),
		},
		{template: "gitea", check: inside("gitea", `curl -fsS -u "$ADMIN_USER:$ADMIN_PASSWORD" http://127.0.0.1:3000/api/v1/user`), want: `"is_admin":true`},
		{
			template: "vaultwarden", https: true, want: "VW_ADMIN=",
			check: inside("vaultwarden", `curl -fsS -o /dev/null -D - --data-urlencode "token=$ADMIN_TOKEN" http://127.0.0.1/admin`),
		},
		{template: "uptime-kuma", check: beside("curlimages/curl:latest", `curl -fsSL "http://$HOST:3001/" && curl -fsS "http://$HOST:3001/api/entry-page"`), want: `"entryPage"`},
		{template: "wordpress", check: beside("curlimages/curl:latest", `curl -fsSL -H "Host: `+domain+`" "http://$HOST/wp-admin/install.php"`), want: "WordPress"},
		{template: "n8n", https: true, check: inside("n8n", `wget -q -O - http://127.0.0.1:5678/rest/settings`), want: `"showSetupOnFirstLoad":true`},
		{template: "immich", check: inside("server", `curl -fsS http://127.0.0.1:2283/api/server/config`), want: `"isInitialized":false`},
		{template: "paperless-ngx", check: inside("web", `curl -fsS -u "$ADMIN_USER:$ADMIN_PASSWORD" http://127.0.0.1:8000/api/users/`), want: `"is_superuser":true`},
		// Its first letters are capitals or not, from one start to the next.
		{template: "jellyfin", check: inside("jellyfin", `curl -fsS http://127.0.0.1:8096/System/Info/Public`), want: `tartupWizardCompleted":false`},
		{template: "umami", check: inside("umami", `curl -fsS -H "Content-Type: application/json" -d '{"username":"admin","password":"umami"}' http://127.0.0.1:3000/api/auth/login`), want: `"token"`},
		{template: "grafana", check: inside("grafana", `curl -fsS -u "$ADMIN_USER:$ADMIN_PASSWORD" http://127.0.0.1:3000/api/user`), want: `"isGrafanaAdmin":true`},
		{template: "metabase", check: inside("metabase", `curl -fsS http://127.0.0.1:3000/api/session/properties`), want: `"has-user-setup":false`},
		{template: "meilisearch", check: beside("curlimages/curl:latest", `curl -fsS -H "Authorization: Bearer $MEILISEARCH_API_KEY" "$MEILISEARCH_HOST/keys"`), want: `"results"`},
		{template: "authentik", check: inside("server", `ak shell -c "from authentik.core.models import User; print('works', User.objects.get(username='akadmin').check_password('$ADMIN_PASSWORD'))"`), want: "works True"},
		{template: "stirling-pdf", check: inside("pdf", `curl -fsS -H "Content-Type: application/json" -d "{\"username\":\"$ADMIN_USER\",\"password\":\"$ADMIN_PASSWORD\"}" http://127.0.0.1:8080/api/v1/auth/login`), want: "token"},
		{template: "rabbitmq", check: beside("curlimages/curl:latest", `curl -fsS -u "$USER:$PASSWORD" "http://$HOST:15672/api/whoami"`), want: `"administrator"`},
		{template: "nextcloud", line: "34", next: "35", check: cloud, want: `"id":"admin"`},
	} {
		if wanted != "all" && !slices.Contains(strings.Split(wanted, ","), a.template) {
			continue
		}
		t.Run(strings.Trim(a.template+"-"+a.line+"-"+a.option, "-"), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
			defer cancel()
			c, project := catalogServer(t)
			body := apiv1.Installation{Name: unique("it"), Template: a.template, Line: a.line, Https: &a.https, Answers: map[string]string{}}
			if a.option != "" {
				body.Answers[a.option] = "true"
			}
			list, err := c.ListCatalogWithResponse(ctx)
			if err != nil || list.JSON200 == nil {
				t.Fatal(err)
			}
			for _, one := range list.JSON200.Items {
				if one.Name == a.template && one.Domain == apiv1.DomainRequired {
					body.Domain = domain
				}
			}
			if a.template == "gitea" || a.template == "authentik" {
				body.Answers["ADMIN_EMAIL"] = "camille@example.org"
			}
			check := func() {
				given := accessTo(ctx, t, c, body.Name)
				given["HOST"] = body.Name
				if got := a.check(t, body.Name, given); !strings.Contains(got, a.want) {
					t.Errorf("answer = %q, want %q", got, a.want)
				}
			}
			install(ctx, t, c, project, body)
			check()
			t.Log(dockerCLI(t, "stats", "--no-stream", "--format", "{{.Name}} {{.MemUsage}}"))

			// The setup goes on again with each version: it must not break what is there.
			if resp, err := c.DeployAppWithResponse(ctx, body.Name, apiv1.Deployment{}); err != nil || resp.JSON202 == nil {
				t.Fatalf("deploy: %v %s", err, resp.Body)
			}
			awaitRelease(ctx, t, c, body.Name, 2)
			check()
			if a.next != "" {
				if resp, err := c.UpdateAppWithResponse(ctx, body.Name, apiv1.AppUpdateStart{Line: a.next}); err != nil || resp.JSON202 == nil {
					t.Fatalf("update: %v %s", err, resp.Body)
				}
				awaitRelease(ctx, t, c, body.Name, 3)
				check()
				saved, err := c.ListBackupsWithResponse(ctx, &apiv1.ListBackupsParams{})
				if err != nil || saved.JSON200 == nil || len(saved.JSON200.Items) != 3 { // the database, the site and its tasks
					t.Fatalf("backups: %v %s", err, saved.Body)
				}
				for _, b := range saved.JSON200.Items {
					if b.Reason != apiv1.BackupUpdate || b.Status != apiv1.BackupSucceeded || b.Size == 0 {
						t.Errorf("backup = %+v", b)
					}
					t.Log(b.Instance, b.Size, b.Consistency, b.Warnings)
				}
			}
			removeApp(ctx, t, c, body.Name)
		})
	}
}

// Some apps of the community start and answer. Nobody promises it for all of them: it only
// tells whether the conversion still makes sense.
func TestAppsOfTheCommunity(t *testing.T) {
	alone(t)
	wanted := os.Getenv("VF_COMMUNITY")
	if wanted == "" {
		t.Skip("set VF_COMMUNITY to some names, such as miniflux,linkwarden")
	}
	for name := range strings.SplitSeq(wanted, ",") {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
			defer cancel()
			c, project := catalogServer(t)
			template, err := catalog.Find(catalog.CommunityPrefix + name)
			if err != nil {
				t.Fatal(err)
			}
			body := apiv1.Installation{Name: unique("it"), Template: template.Name, Domain: "app.example.org", Answers: map[string]string{}}
			for _, q := range template.Questions {
				if q.Default == "" && !q.Optional {
					body.Answers[q.Name] = "camille@example.org"
				}
			}
			install(ctx, t, c, project, body)
			var code string
			for deadline := time.Now().Add(3 * time.Minute); time.Now().Before(deadline); time.Sleep(3 * time.Second) {
				out, _ := exec.Command("docker", "run", "--rm", "--network", body.Name, "curlimages/curl:latest", "-s", "-o", "/dev/null", "-w", "%{http_code}",
					"-H", "Host: "+body.Domain, "-H", "X-Forwarded-Proto: https", "http://"+template.Service+":"+strconv.Itoa(int(template.Port))+"/").Output()
				if code = string(out); len(code) == 3 && code >= "200" && code < "500" {
					break
				}
			}
			if code < "200" || code >= "500" {
				t.Errorf("it answers %q", code)
			}
			t.Log(code)
			removeApp(ctx, t, c, body.Name)
		})
	}
}
