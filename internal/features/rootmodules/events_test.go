// Copyright IBM Corp. 2020, 2026
// SPDX-License-Identifier: MPL-2.0

package rootmodules

import (
	"testing"

	lsctx "github.com/hashicorp/terraform-ls/internal/context"
	"github.com/hashicorp/terraform-ls/internal/document"
	"github.com/hashicorp/terraform-ls/internal/eventbus"
	"github.com/hashicorp/terraform-ls/internal/filesystem"
	"github.com/hashicorp/terraform-ls/internal/state"
	"github.com/hashicorp/terraform-ls/internal/terraform/exec"
	op "github.com/hashicorp/terraform-ls/internal/terraform/module/operation"
)

func TestPluginLockChange_schemaOnlyForOpenFolders(t *testing.T) {
	ss, err := state.NewStateStore()
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewRootModulesFeature(eventbus.NewEventBus(), ss, filesystem.NewFilesystem(ss.DocumentStore), exec.NewMockExecutor(nil))
	if err != nil {
		t.Fatal(err)
	}
	dir := document.DirHandleFromPath(t.TempDir())
	ctx := lsctx.WithDocumentContext(t.Context(), lsctx.Document{})

	jobs := func() int {
		t.Helper()
		ids, err := f.pluginLockChange(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(ids)
	}

	// loaded while open, then closed: the next open has to load again
	if err := f.Store.AddIfNotExists(dir.Path()); err != nil {
		t.Fatal(err)
	}
	if err := f.Store.SetProviderSchemaState(dir.Path(), op.OpStateLoaded); err != nil {
		t.Fatal(err)
	}
	if n := jobs(); n != 1 {
		t.Fatalf("closed folder: %d jobs, want only the version job", n)
	}
	record, err := f.Store.RootRecordByPath(dir.Path())
	if err != nil {
		t.Fatal(err)
	}
	if record.ProviderSchemaState != op.OpStateUnknown {
		t.Fatalf("schema state %v, want unknown", record.ProviderSchemaState)
	}

	err = ss.DocumentStore.OpenDocument(document.Handle{Dir: dir, Filename: "main.tf"}, "terraform", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := jobs(); n != 2 {
		t.Fatalf("open folder: %d jobs, want version and schema", n)
	}
}
