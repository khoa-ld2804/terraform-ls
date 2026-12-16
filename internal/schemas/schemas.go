// Copyright IBM Corp. 2020, 2026
// SPDX-License-Identifier: MPL-2.0

package schemas

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"

	"github.com/hashicorp/go-version"
	tfaddr "github.com/hashicorp/terraform-registry-address"
)

//go:embed data
var FS embed.FS

type ProviderSchema struct {
	File    io.ReaderAt
	Version *version.Version
}

type SchemaNotAvailable struct {
	Addr tfaddr.Provider
}

func (e SchemaNotAvailable) Error() string {
	return fmt.Sprintf("embedded schema not available for %s", e.Addr)
}

func FindProviderSchemaFile(filesystem fs.ReadDirFS, pAddr tfaddr.Provider) (*ProviderSchema, error) {
	providerPath := path.Join("data", pAddr.Hostname.String(), pAddr.Namespace, pAddr.Type)

	entries, err := fs.ReadDir(filesystem, providerPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, SchemaNotAvailable{Addr: pAddr}
		}
		return nil, err
	}

	if len(entries) != 1 {
		return nil, fmt.Errorf("%q: schema not found", pAddr)
	}

	rawVersion := entries[0].Name()

	filePath := path.Join(providerPath, rawVersion, "schema.bin")
	file, err := filesystem.Open(filePath)
	if err != nil {
		return nil, err
	}

	version, err := version.NewVersion(rawVersion)
	if err != nil {
		return nil, err
	}

	// KEY: random access, so a type's schema is read only when it is used;
	// embedded files and in-memory test files both support it.
	r, ok := file.(io.ReaderAt)
	if !ok {
		return nil, fmt.Errorf("%s: file does not support random access", filePath)
	}

	return &ProviderSchema{
		File:    r,
		Version: version,
	}, nil
}
