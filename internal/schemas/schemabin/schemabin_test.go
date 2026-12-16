// Copyright IBM Corp. 2020, 2026
// SPDX-License-Identifier: MPL-2.0

package schemabin

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"path"
	"reflect"
	"testing"

	"github.com/hashicorp/go-version"
	"github.com/hashicorp/hcl-lang/schema"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-ls/internal/schemas"
	tfaddr "github.com/hashicorp/terraform-registry-address"
	tfschema "github.com/hashicorp/terraform-schema/schema"
)

// One of each attribute flag, cty type kind, nesting mode and description
// kind, so a field the codec drops or reorders fails the comparison.
const fixture = `{
  "provider": {"version": 0, "block": {"attributes": {
    "region": {"type": "string", "optional": true, "description": "AWS region", "description_kind": "plain"}}}},
  "resource_schemas": {
    "aws_queue": {"version": 1, "block": {
      "attributes": {
        "name": {"type": "string", "required": true, "description": "Queue **name**", "description_kind": "markdown"},
        "arn": {"type": "string", "computed": true},
        "tags": {"type": ["map", "string"], "optional": true},
        "redrive": {"type": ["list", ["object", {"dead_letter_arn": "string", "max": "number"}, ["max"]]], "optional": true, "computed": true},
        "outputs": {"type": ["list", ["object", {"id": "string"}]], "computed": true},
        "rules": {"nested_type": {"attributes": {"id": {"type": "string", "required": true}}, "nesting_mode": "list", "min_items": 1}, "optional": true},
        "shape": {"type": ["tuple", ["string", "bool", "dynamic"]], "optional": true, "sensitive": true, "write_only": true},
        "old": {"type": ["set", "number"], "optional": true, "deprecated": true}
      },
      "block_types": {
        "timeouts": {"nesting_mode": "single", "block": {"attributes": {"create": {"type": "string", "optional": true}}}},
        "rule": {"nesting_mode": "set", "min_items": 1, "max_items": 3, "block": {
          "attributes": {"x": {"type": "string", "optional": true}}, "deprecated": true}},
        "grouped": {"nesting_mode": "group", "block": {}},
        "named": {"nesting_mode": "map", "block": {"attributes": {"y": {"type": "bool", "optional": true}}}}
      },
      "description": "A queue", "description_kind": "plain"}}
  },
  "data_source_schemas": {
    "aws_queue": {"version": 0, "block": {"attributes": {"name": {"type": "string", "required": true}}, "deprecated": true}}},
  "ephemeral_resource_schemas": {
    "aws_secret": {"version": 0, "block": {"attributes": {"value": {"type": "string", "computed": true, "sensitive": true}}}}},
  "functions": {"arn_parse": {"return_type": "string", "parameters": [{"name": "arn", "type": "string"}]}}
}`

func encodeFixture(t *testing.T) (*tfjson.ProviderSchema, []byte) {
	t.Helper()
	var js tfjson.ProviderSchema
	if err := json.Unmarshal([]byte(fixture), &js); err != nil {
		t.Fatal(err)
	}
	b, err := Encode(&js)
	if err != nil {
		t.Fatal(err)
	}
	return &js, b
}

func TestProviderSchema_matchesUpstreamConversion(t *testing.T) {
	js, b := encodeFixture(t)
	f, err := Open(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	addr := tfaddr.MustParseProviderSource("hashicorp/aws")
	v := version.Must(version.NewVersion("6.0.0"))
	got := f.ProviderSchema(addr)
	got.SetProviderVersion(addr, v)
	want := tfschema.ProviderSchemaFromJson(js, addr)
	want.SetProviderVersion(addr, v)

	if !reflect.DeepEqual(got.Provider, want.Provider) || !reflect.DeepEqual(got.Functions, want.Functions) {
		t.Error("eager part differs from upstream conversion")
	}
	for kind, pair := range map[string][2]map[string]*schema.BodySchema{
		"resource":  {got.Resources, want.Resources},
		"data":      {got.DataSources, want.DataSources},
		"ephemeral": {got.EphemeralResources, want.EphemeralResources},
	} {
		if len(pair[0]) != len(pair[1]) {
			t.Fatalf("%s: %d types, want %d", kind, len(pair[0]), len(pair[1]))
		}
		for name, w := range pair[1] {
			stub := pair[0][name]
			if stub.Load == nil {
				t.Fatalf("%s %s: not a placeholder", kind, name)
			}
			if stub.IsDeprecated != w.IsDeprecated || stub.Detail != w.Detail || !reflect.DeepEqual(stub.Description, w.Description) {
				t.Errorf("%s %s: placeholder label fields differ", kind, name)
			}
			if g := stub.Resolve(); !reflect.DeepEqual(g, w) {
				t.Errorf("%s %s: loaded body differs from upstream conversion", kind, name)
			}
		}
	}
}

func TestProviderSchema_builtInLoadsWhole(t *testing.T) {
	_, b := encodeFixture(t)
	f, err := Open(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	ps := f.ProviderSchema(tfaddr.NewProvider(tfaddr.BuiltInProviderHost, tfaddr.BuiltInProviderNamespace, "terraform"))
	if body := ps.DataSources["aws_queue"]; body.Load != nil || body.Attributes["name"] == nil {
		t.Fatal("built-in provider body is a placeholder")
	}
}

func TestCorrupt(t *testing.T) {
	_, b := encodeFixture(t)
	if _, err := Open(bytes.NewReader(b[:12])); err == nil {
		t.Error("truncated header opened")
	}
	f, err := Open(bytes.NewReader(b[:len(b)-20]))
	if err != nil {
		t.Fatal(err)
	}
	ps := f.ProviderSchema(tfaddr.MustParseProviderSource("hashicorp/aws"))
	for _, m := range []map[string]*schema.BodySchema{ps.Resources, ps.DataSources, ps.EphemeralResources} {
		for _, stub := range m {
			stub.Resolve() // must not panic
		}
	}
}

// Every generated schema.bin decodes; skipped until go generate ran.
func TestEmbeddedSchemas(t *testing.T) {
	files := 0
	err := fs.WalkDir(schemas.FS, "data", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Base(p) != "schema.bin" {
			return err
		}
		files++
		file, err := schemas.FS.Open(p)
		if err != nil {
			return err
		}
		f, err := Open(file.(io.ReaderAt))
		if err != nil {
			t.Errorf("%s: %s", p, err)
			return nil
		}
		for _, e := range f.entries {
			if _, err := f.schema(e); err != nil {
				t.Errorf("%s: %s", p, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Skip("no generated schemas: go generate ./internal/schemas")
	}
}
