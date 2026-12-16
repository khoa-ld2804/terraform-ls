// Copyright IBM Corp. 2020, 2026
// SPDX-License-Identifier: MPL-2.0

// Package schemabin stores a provider schema so that each resource type
// is decoded on its own, the first time a configuration uses it.
//
// Layout of a schema.bin file:
//
//	"TFSB" version(byte) headerLen(uint32 LE)
//	header: eager(uvarint length + flate JSON) count(uvarint) entry...
//	entry:  kind(byte) name deprecated(byte) description descKind(byte)
//	        blobOffset(uvarint) blobLength(uvarint)
//	blobs:  one flate stream per entry, its tfjson.Schema in binary
//
// The eager part is the provider's JSON schema without resource, data
// source and ephemeral resource schemas (provider config, functions, list
// resources, actions): small, converted at startup like upstream.
package schemabin

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	tfjson "github.com/hashicorp/terraform-json"
	tfaddr "github.com/hashicorp/terraform-registry-address"
	tfschema "github.com/hashicorp/terraform-schema/schema"
)

const (
	magic         = "TFSB"
	formatVersion = 1
)

const (
	kindResource byte = iota
	kindDataSource
	kindEphemeral
)

type entry struct {
	kind        byte
	name        string
	deprecated  bool
	description string
	descKind    tfjson.SchemaDescriptionKind
	off, len    uint64
}

// Encode writes ps in the schema.bin layout.
func Encode(ps *tfjson.ProviderSchema) ([]byte, error) {
	eager := *ps
	eager.ResourceSchemas, eager.DataSourceSchemas, eager.EphemeralResourceSchemas = nil, nil, nil
	eagerJSON, err := json.Marshal(&eager)
	if err != nil {
		return nil, err
	}
	header := &enc{}
	header.bytes(deflate(eagerJSON))

	lazy := []map[string]*tfjson.Schema{kindResource: ps.ResourceSchemas, kindDataSource: ps.DataSourceSchemas, kindEphemeral: ps.EphemeralResourceSchemas}
	count := 0
	for _, m := range lazy {
		count += len(m)
	}
	header.u(uint64(count))
	var blobs []byte
	for kind, m := range lazy {
		for _, name := range slices.Sorted(maps.Keys(m)) {
			s := m[name]
			body := &enc{}
			body.schema(s)
			if body.err != nil {
				return nil, fmt.Errorf("%s: %w", name, body.err)
			}
			blob := deflate(body.b)
			block := s.Block
			if block == nil {
				block = &tfjson.SchemaBlock{}
			}
			header.byte1(byte(kind))
			header.s(name)
			header.bool1(block.Deprecated)
			header.s(block.Description)
			header.byte1(codeOf(header, descKinds, block.DescriptionKind))
			header.u(uint64(len(blobs)))
			header.u(uint64(len(blob)))
			blobs = append(blobs, blob...)
		}
	}
	if header.err != nil {
		return nil, header.err
	}
	out := append([]byte(magic), formatVersion)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(header.b)))
	out = append(out, header.b...)
	return append(out, blobs...), nil
}

// File is an opened schema.bin: its header in memory, blobs read on demand.
type File struct {
	r       io.ReaderAt
	blobs   int64 // offset of the blob section
	eager   *tfjson.ProviderSchema
	entries []entry
}

// Open reads only the header of a schema.bin.
func Open(r io.ReaderAt) (*File, error) {
	head := make([]byte, len(magic)+1+4)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, err
	}
	if string(head[:len(magic)]) != magic || head[len(magic)] != formatVersion {
		return nil, fmt.Errorf("not a schema.bin version %d file", formatVersion)
	}
	header := make([]byte, binary.LittleEndian.Uint32(head[len(magic)+1:]))
	if _, err := r.ReadAt(header, int64(len(head))); err != nil {
		return nil, err
	}
	d := &dec{b: header}
	eagerJSON, err := inflate(d.bytes())
	if err != nil {
		return nil, err
	}
	eager := &tfjson.ProviderSchema{}
	if err := json.Unmarshal(eagerJSON, eager); err != nil {
		return nil, err
	}
	entries := make([]entry, d.count())
	for i := range entries {
		e := &entries[i]
		e.kind = d.code(int(kindEphemeral) + 1)
		e.name = d.s()
		e.deprecated = d.byte1() == 1
		e.description = d.s()
		e.descKind = descKinds[d.code(len(descKinds))]
		e.off = d.u()
		e.len = d.u()
	}
	if d.err != nil {
		return nil, d.err
	}
	return &File{r: r, blobs: int64(len(head) + len(header)), eager: eager, entries: entries}, nil
}

// ProviderSchema converts the eager part now and returns placeholders for
// resources, data sources and ephemeral resources that decode on first use
// (schema.BodySchema.Load). Callers set the provider version afterwards,
// like with tfschema.ProviderSchemaFromJson.
func (f *File) ProviderSchema(pAddr tfaddr.Provider) *tfschema.ProviderSchema {
	ps := tfschema.ProviderSchemaFromJson(f.eager, pAddr)
	byKind := []map[string]*schema.BodySchema{kindResource: ps.Resources, kindDataSource: ps.DataSources, kindEphemeral: ps.EphemeralResources}
	for _, e := range f.entries {
		stub := &schema.BodySchema{IsDeprecated: e.deprecated, Description: markupContent(e.description, e.descKind)}
		stub.Load = f.loader(e, pAddr, stub)
		byKind[e.kind][e.name] = stub
	}
	if pAddr.IsBuiltIn() {
		// KEY: the module schema merger copies terraform_remote_state and
		// edits its attributes, which a placeholder doesn't have yet. The
		// built-in provider is tiny, so it loads whole.
		for _, m := range byKind {
			for name, stub := range m {
				m[name] = stub.Resolve()
			}
		}
	}
	return ps
}

// KEY: one decode per type for the whole process; copies of the
// placeholder share this loader, and concurrent first uses wait for it.
func (f *File) loader(e entry, pAddr tfaddr.Provider, stub *schema.BodySchema) func() *schema.BodySchema {
	var once sync.Once
	var body *schema.BodySchema
	return func() *schema.BodySchema {
		once.Do(func() {
			body = f.convert(e, pAddr)
			// Set by SetProviderVersion on the placeholder after Open.
			body.Detail, body.HoverURL, body.DocsLink = stub.Detail, stub.HoverURL, stub.DocsLink
		})
		return body
	}
}

func (f *File) convert(e entry, pAddr tfaddr.Provider) *schema.BodySchema {
	s, err := f.schema(e)
	if err != nil {
		// A bad blob is a build bug (tests load every entry); an empty
		// body keeps the server running.
		return &schema.BodySchema{IsDeprecated: e.deprecated, Description: markupContent(e.description, e.descKind)}
	}
	one := map[string]*tfjson.Schema{e.name: s}
	jsonSchema := &tfjson.ProviderSchema{}
	switch e.kind {
	case kindResource:
		jsonSchema.ResourceSchemas = one
	case kindDataSource:
		jsonSchema.DataSourceSchemas = one
	case kindEphemeral:
		jsonSchema.EphemeralResourceSchemas = one
	}
	ps := tfschema.ProviderSchemaFromJson(jsonSchema, pAddr)
	return []map[string]*schema.BodySchema{kindResource: ps.Resources, kindDataSource: ps.DataSources, kindEphemeral: ps.EphemeralResources}[e.kind][e.name]
}

func (f *File) schema(e entry) (*tfjson.Schema, error) {
	blob := make([]byte, e.len)
	if _, err := f.r.ReadAt(blob, f.blobs+int64(e.off)); err != nil {
		return nil, err
	}
	raw, err := inflate(blob)
	if err != nil {
		return nil, err
	}
	d := &dec{b: raw}
	s := d.schema()
	if d.err != nil {
		return nil, fmt.Errorf("%s: %w", e.name, d.err)
	}
	return s, nil
}

// markupContent matches terraform-schema's conversion of descriptions.
func markupContent(value string, kind tfjson.SchemaDescriptionKind) lang.MarkupContent {
	if value == "" {
		return lang.MarkupContent{}
	}
	if kind == tfjson.SchemaDescriptionKindMarkdown {
		return lang.Markdown(value)
	}
	return lang.PlainText(value)
}

func deflate(b []byte) []byte {
	var buf bytes.Buffer
	w, _ := flate.NewWriter(&buf, flate.BestCompression)
	w.Write(b)
	w.Close()
	return buf.Bytes()
}

func inflate(b []byte) ([]byte, error) {
	return io.ReadAll(flate.NewReader(bytes.NewReader(b)))
}
