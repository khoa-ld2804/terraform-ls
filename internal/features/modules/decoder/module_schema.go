// Copyright IBM Corp. 2020, 2026
// SPDX-License-Identifier: MPL-2.0

package decoder

import (
	"sync"

	"github.com/hashicorp/go-version"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/terraform-ls/internal/features/modules/state"
	"github.com/hashicorp/terraform-ls/internal/generation"
	tfmodule "github.com/hashicorp/terraform-schema/module"
	tfschema "github.com/hashicorp/terraform-schema/schema"
)

type cachedSchema struct {
	gen    uint64
	schema *schema.BodySchema
}

// schemaCache: module path -> merged schema of the generation it was built in.
var schemaCache sync.Map

// KEY: merging the core schema with every provider schema (aws alone has
// ~1,500 resource types) took ~9 ms and most of the garbage per completion.
// It only changes when a non-parse job finishes (see generation), never
// while typing, so build it once per generation.
func schemaForModule(mod *state.ModuleRecord, stateReader CombinedReader) (*schema.BodySchema, error) {
	gen := generation.Current()
	if c, ok := schemaCache.Load(mod.Path()); ok && c.(cachedSchema).gen == gen {
		return c.(cachedSchema).schema, nil
	}
	s, err := mergeSchemaForModule(mod, stateReader)
	if err != nil {
		return nil, err
	}
	schemaCache.Store(mod.Path(), cachedSchema{gen: gen, schema: s})
	return s, nil
}

func mergeSchemaForModule(mod *state.ModuleRecord, stateReader CombinedReader) (*schema.BodySchema, error) {
	resolvedVersion := tfschema.ResolveVersion(stateReader.TerraformVersion(mod.Path()), mod.Meta.CoreRequirements)
	sm := tfschema.NewSchemaMerger(mustCoreSchemaForVersion(resolvedVersion))
	sm.SetTerraformVersion(resolvedVersion)
	sm.SetStateReader(stateReader)

	meta := &tfmodule.Meta{
		Path:                 mod.Path(),
		CoreRequirements:     mod.Meta.CoreRequirements,
		ProviderRequirements: mod.Meta.ProviderRequirements,
		ProviderReferences:   mod.Meta.ProviderReferences,
		Variables:            mod.Meta.Variables,
		Filenames:            mod.Meta.Filenames,
		ModuleCalls:          mod.Meta.ModuleCalls,
	}

	return sm.SchemaForModule(meta)
}

func mustCoreSchemaForVersion(v *version.Version) *schema.BodySchema {
	s, err := tfschema.CoreModuleSchemaForVersion(v)
	if err != nil {
		// this should never happen
		panic(err)
	}
	return s
}
