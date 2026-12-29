package main

import (
	"strings"
	"testing"
)

func TestNames(t *testing.T) {
	for name, want := range map[string]string{
		"listDNSAccesses": "list_dns_accesses", "backUpVM": "back_up_vm", "created_at": "created_at", "getScriptLog": "get_script_log",
	} {
		if got := snake(name); got != want {
			t.Errorf("%s gives %s instead of %s", name, got, want)
		}
	}
	if got := camel("max_vcpu"); got != "maxVcpu" {
		t.Error(got)
	}
}

func TestTheContractIsUnderstood(t *testing.T) {
	api, err := Read("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]Method{}
	for _, m := range api.Methods {
		methods[m.Name] = m
	}
	if got := methods["startInstance"].Result.Name; got != "Operation" {
		t.Errorf("startInstance gives %s", got)
	}
	if got := methods["planStartInstance"].Result.Name; got != "Plan" {
		t.Errorf("planStartInstance gives %s", got)
	}
	if m := methods["deleteApp"]; !m.MayBeEmpty || m.Result.Name != "Operation" {
		t.Errorf("deleteApp: %+v", m)
	}
	if m := methods["followLogs"]; m.Answer != Stream || !strings.Contains(m.Fixed, "follow") {
		t.Errorf("followLogs: %+v", m)
	}
}
