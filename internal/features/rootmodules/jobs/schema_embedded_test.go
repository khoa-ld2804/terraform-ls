// Copyright IBM Corp. 2020, 2026
// SPDX-License-Identifier: MPL-2.0

package jobs

import (
	"encoding/json"
	"log"
	"testing"
	"testing/fstest"

	"github.com/hashicorp/go-version"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-ls/internal/features/rootmodules/state"
	"github.com/hashicorp/terraform-ls/internal/schemas/schemabin"
	globalState "github.com/hashicorp/terraform-ls/internal/state"
	"github.com/hashicorp/terraform-ls/internal/terraform/exec"
	tfaddr "github.com/hashicorp/terraform-registry-address"
	"github.com/stretchr/testify/mock"
)

func providerJSON(t *testing.T, attr string) *tfjson.ProviderSchema {
	t.Helper()
	var ps tfjson.ProviderSchema
	err := json.Unmarshal([]byte(`{"provider": {"version": 0, "block": {"attributes": {"`+attr+`": {"type": "string", "optional": true}}}}}`), &ps)
	if err != nil {
		t.Fatal(err)
	}
	return &ps
}

// The embedded FS has aws 6.75.0 and kubernetes 3.6.0; Terraform answers with
// its own schema for both.
func TestObtainSchema_embeddedVersion(t *testing.T) {
	const dir = "data/registry.terraform.io/hashicorp/"
	schemaFS := fstest.MapFS{}
	for _, p := range []string{"aws/6.75.0", "kubernetes/3.6.0"} {
		b, err := schemabin.Encode(providerJSON(t, "embedded"))
		if err != nil {
			t.Fatal(err)
		}
		schemaFS[dir+p+"/schema.bin"] = &fstest.MapFile{Data: b}
	}
	aws, k8s := globalState.NewDefaultProvider("aws"), globalState.NewDefaultProvider("kubernetes")

	tests := map[string]struct {
		locked   map[tfaddr.Provider]string
		cliCalls int
		want     map[tfaddr.Provider]string
	}{
		"all embedded": {
			locked: map[tfaddr.Provider]string{aws: "6.75.0", k8s: "3.6.0"},
			want:   map[tfaddr.Provider]string{aws: "embedded", k8s: "embedded"},
		},
		"one other version": {
			locked:   map[tfaddr.Provider]string{aws: "6.75.0", k8s: "2.38.0"},
			cliCalls: 1,
			want:     map[tfaddr.Provider]string{aws: "embedded", k8s: "cli"},
		},
		"no lock file": {
			cliCalls: 1,
			want:     map[tfaddr.Provider]string{aws: "cli", k8s: "cli"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			gs, err := globalState.NewStateStore()
			if err != nil {
				t.Fatal(err)
			}
			rs, err := state.NewRootStore(gs.ChangeStore, gs.ProviderSchemas)
			if err != nil {
				t.Fatal(err)
			}
			modPath := t.TempDir()
			if err := rs.Add(modPath); err != nil {
				t.Fatal(err)
			}
			if tc.locked != nil {
				pvs := make(map[tfaddr.Provider]*version.Version)
				for addr, v := range tc.locked {
					pvs[addr] = testVersion(t, v)
				}
				if err := rs.UpdateInstalledProviders(modPath, pvs, nil); err != nil {
					t.Fatal(err)
				}
			}

			calls := 0
			ctx := exec.WithExecutorOpts(t.Context(), &exec.ExecutorOpts{ExecPath: "mock"})
			ctx = exec.WithExecutorFactory(ctx, exec.NewMockExecutor(&exec.TerraformMockCalls{
				PerWorkDir: map[string][]*mock.Call{modPath: {{
					Method:    "ProviderSchemas",
					Arguments: []interface{}{mock.AnythingOfType("")},
					RunFn:     func(mock.Arguments) { calls++ },
					ReturnArguments: []interface{}{&tfjson.ProviderSchemas{
						FormatVersion: "1.0",
						Schemas: map[string]*tfjson.ProviderSchema{
							aws.String(): providerJSON(t, "cli"),
							k8s.String(): providerJSON(t, "cli"),
						},
					}, nil},
				}}},
			}))
			if err := ObtainSchema(ctx, log.Default(), schemaFS, rs, gs.ProviderSchemas, modPath); err != nil {
				t.Fatal(err)
			}

			if calls != tc.cliCalls {
				t.Errorf("Terraform asked %d times, want %d", calls, tc.cliCalls)
			}
			for addr, attr := range tc.want {
				ps, err := gs.ProviderSchemas.ProviderSchema(modPath, addr, nil)
				if err != nil {
					t.Fatal(err)
				}
				if _, ok := ps.Provider.Attributes[attr]; !ok {
					t.Errorf("%s: schema is not from %q", addr, attr)
				}
			}
		})
	}
}
