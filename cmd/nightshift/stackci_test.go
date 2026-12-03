package main

import (
	"bytes"
	"testing"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

// The CI stack's files (deploy/ci, docker-compose.ci.yml) are data that only a container run
// reads; this keeps them valid without one: the instance names the twin, and the seeded
// project passes the same validation a tenant's repository does.
func TestCIStackConfigIsValid(t *testing.T) {
	t.Parallel()
	inst, err := config.LoadInstance(config.NewValidator(), "../../deploy/ci/config")
	if err != nil {
		t.Fatal(err)
	}
	if inst.CodeHost.API() != "http://twin:8080" || inst.CodeHost.Remote("example/app") != "http://twin:8080/example/app.git" {
		t.Fatalf("the instance does not point at the twin: %+v", inst.CodeHost)
	}
	if _, ok := inst.Tenants["example-ci"]; !ok {
		t.Fatalf("tenants: %v", inst.Tenants)
	}
	var out bytes.Buffer
	if code := configCmd([]string{"validate", "--repo-dir", "../../deploy/ci/seed/app", "--tenant", "example-ci", "--stacks", "../../stacks"}, &out, &out); code != exitOK {
		t.Fatalf("the seeded project is invalid: %s", out.String())
	}
}
