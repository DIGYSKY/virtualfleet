//go:build sdk

package sdk

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Each package, installed in an empty project as its registry would give it. The program
// prints the name of the node.
var packages = []struct{ name, install, file, program, run string }{
	{
		"javascript", `npm init -y && npm install --offline "$PACKAGES"/virtualfleet-sdk-*.tgz`,
		"main.mjs", `import { readFileSync } from "node:fs";
import { Client } from "@virtualfleet/sdk";
const { VF_URL: url, VF_TOKEN: token, VF_CA: ca } = process.env;
console.log((await new Client({ url, token, ca: readFileSync(ca) }).getNode()).name);
`, "node main.mjs",
	},
	{
		"python", `python3 -m venv . && bin/pip install --no-index "$PACKAGES"/virtualfleet_sdk-*.whl`,
		"main.py", `import os
from virtualfleet import Client
print(Client(os.environ["VF_URL"], os.environ["VF_TOKEN"], ca=os.environ["VF_CA"]).get_node()["name"])
`, "bin/python main.py",
	},
	{
		"rust", `cargo init --quiet --name first && mkdir sdk && tar -xzf "$PACKAGES"/virtualfleet-sdk-*.crate -C sdk --strip-components 1 && cargo add --quiet --path sdk`,
		"src/main.rs", `use std::env::var;
fn main() -> Result<(), Box<dyn std::error::Error>> {
    let fleet = virtualfleet::Client::builder(&var("VF_URL")?, &var("VF_TOKEN")?)
        .ca(std::fs::read(var("VF_CA")?)?)
        .build()?;
    println!("{}", fleet.get_node()?.name);
    Ok(())
}
`, "cargo run --quiet",
	},
}

func TestPackages(t *testing.T) {
	made := t.TempDir()
	if out, err := exec.Command("../../packaging/sdk", "1.2.3-rc.4", made).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	url, token, ca := startServer(t)
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packages {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			sh := func(script string) string {
				cmd := exec.CommandContext(ctx, "sh", "-ec", script)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "PACKAGES="+made, "VF_URL="+url, "VF_TOKEN="+token, "VF_CA="+ca)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				return string(out)
			}
			sh(p.install)
			if err := os.WriteFile(filepath.Join(dir, p.file), []byte(p.program), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := sh(p.run); got != host+"\n" {
				t.Errorf("the node is %q, not %q", got, host)
			}
		})
	}
}
