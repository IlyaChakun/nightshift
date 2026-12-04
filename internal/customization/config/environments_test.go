package config

import (
	"strings"
	"testing"
)

const envTenant = `
name: t
governance: solo
data_classification: internal
repos: [github.com/o/r]
people: { owner: { github: o }, approvers: [owner] }
chat: { adapter: example-chat }
tracker: { adapter: example-tracker }
docs: { adapter: git }
providers: { builder: [p] }
review: { mode: all }
schedule: { timezone: Etc/UTC }
`

func TestEnvironmentSchemas(t *testing.T) {
	t.Parallel()
	const project = "name: p\nstack: [go]\nverify: make verify\nblast_radius: b.yaml\n"
	tests := []struct {
		name string
		kind Kind
		doc  string
		ok   bool
	}{
		{"local, pilot and production", KindTenant, envTenant + "environments: [{ name: local, promote: auto }, { name: prod, promote: button, production: true, secrets: [PROD_KEY], hosts: [app.example.test:22] }]\n", true},
		{"production is always a button", KindTenant, envTenant + "environments: [{ name: prod, promote: auto, production: true }]\n", false},
		{"promote is required", KindTenant, envTenant + "environments: [{ name: local }]\n", false},
		{"promote is auto or button", KindTenant, envTenant + "environments: [{ name: local, promote: off }]\n", false},
		{"a secret is a name, not a value", KindTenant, envTenant + "environments: [{ name: dev, promote: auto, secrets: [\"ghp_abc123\"] }]\n", false},
		{"a host is a host, not a URL", KindTenant, envTenant + "environments: [{ name: dev, promote: auto, hosts: [\"https://dev.example.test\"] }]\n", false},
		{"a host has no wildcard", KindTenant, envTenant + "environments: [{ name: dev, promote: auto, hosts: [\"*.example.test\"] }]\n", false},
		{"a target per environment", KindProject, project + "capabilities: { merge_train: true }\nenvironments: { local: { release: { kind: compose-local, file: deploy/compose.yaml } } }\n", true},
		{"a project cannot set promote", KindProject, project + "capabilities: { merge_train: true }\nenvironments: { local: { release: ./r.sh, promote: auto } }\n", false},
		{"an environment needs a release", KindProject, project + "capabilities: { merge_train: true }\nenvironments: { local: { smoke: ./s.sh } }\n", false},
		{"release is not null", KindProject, project + "capabilities: { merge_train: true }\nenvironments: { local: { release: null } }\n", false},
		{"one place for deploy targets", KindProject, project + "capabilities: { merge_train: true, release: ./r.sh }\nenvironments: { local: { release: ./r.sh } }\n", false},
	}
	v := NewValidator()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := v.ValidateYAML(tt.kind, []byte(tt.doc))
			if (err == nil) != tt.ok {
				t.Errorf("ValidateYAML ok = %v, want %v: %v", err == nil, tt.ok, err)
			}
		})
	}
}

func TestStages(t *testing.T) {
	t.Parallel()
	three := Tenant{Name: "t", Environments: []Environment{
		{Name: "local", Promote: PromoteAuto},
		{Name: "pilot", Promote: PromoteButton, Secrets: []string{"PILOT_KEY"}, Hosts: []string{"pilot.example.test"}},
		{Name: "prod", Promote: PromoteButton, Production: true},
	}}
	tests := []struct {
		name    string
		tenant  Tenant
		project string
		want    []string // name:promote:target
		wantErr string
	}{
		{name: "no release, no stages", tenant: Tenant{Name: "t"}, project: "capabilities: { merge_train: true }\n"},
		{name: "no capabilities, no stages", tenant: three, project: "name: p\n"},
		{name: "legacy release is one auto environment", tenant: Tenant{Name: "t"}, project: "capabilities: { merge_train: true, release: ./r.sh, smoke: ./s.sh }\n", want: []string{"release:auto:./r.sh"}},
		{name: "legacy release goes to the tenant's first environment", tenant: three, project: "capabilities: { merge_train: true, release: { kind: compose-local, file: c.yaml } }\n", want: []string{"local:auto:compose-local", "pilot:button:", "prod:button:"}},
		{name: "targets in tenant order", tenant: three, project: "environments: { prod: { release: ./p.sh }, local: { release: ./l.sh }, pilot: { release: ./pi.sh, secrets: [PILOT_KEY], hosts: [pilot.example.test] } }\n", want: []string{"local:auto:./l.sh", "pilot:button:./pi.sh", "prod:button:./p.sh"}},
		{name: "an environment the tenant does not list", tenant: three, project: "environments: { staging: { release: ./s.sh } }\n", wantErr: `environment "staging": tenant t does not list it`},
		{name: "a secret outside the tenant's list", tenant: three, project: "environments: { local: { release: ./l.sh, secrets: [PILOT_KEY] } }\n", wantErr: `environment "local": secret PILOT_KEY is not in the tenant's list`},
		{name: "a host outside the tenant's list", tenant: three, project: "environments: { pilot: { release: ./p.sh, hosts: [evil.example.test] } }\n", wantErr: `environment "pilot": host evil.example.test is not in the tenant's list`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Stages(tt.tenant, []byte(tt.project))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			lines := stageLines(got)
			if strings.Join(lines, ",") != strings.Join(tt.want, ",") {
				t.Errorf("stages = %v, want %v", lines, tt.want)
			}
		})
	}
}

func TestEnvironmentNamesAreUnique(t *testing.T) {
	t.Parallel()
	inst := &Instance{Name: "i", Tenants: map[string]Tenant{"t": {Name: "t", Environments: []Environment{{Name: "local", Promote: PromoteAuto}, {Name: "local", Promote: PromoteButton}}}}}
	if err := inst.check(); err == nil || !strings.Contains(err.Error(), `environment "local" is listed twice`) {
		t.Fatalf("check = %v", err)
	}
}

// stageLines writes each stage as name:promote:target, the target being the release command or kind.
func stageLines(stages []Stage) []string {
	var lines []string
	for _, st := range stages {
		target := ""
		if st.Target != nil {
			target = st.Target.Release.Command
			if st.Target.Release.Kind != "script" {
				target = st.Target.Release.Kind
			}
		}
		lines = append(lines, st.Name+":"+st.Promote+":"+target)
	}
	return lines
}
