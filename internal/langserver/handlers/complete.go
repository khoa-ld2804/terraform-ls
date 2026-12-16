// Copyright IBM Corp. 2020, 2026
// SPDX-License-Identifier: MPL-2.0

package handlers

import (
	"context"
	"math"
	"sync"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	lsctx "github.com/hashicorp/terraform-ls/internal/context"
	ilsp "github.com/hashicorp/terraform-ls/internal/lsp"
	lsp "github.com/hashicorp/terraform-ls/internal/protocol"
)

func (svc *service) TextDocumentComplete(ctx context.Context, params lsp.CompletionParams) (lsp.CompletionList, error) {
	var list lsp.CompletionList

	cc, err := ilsp.ClientCapabilities(ctx)
	if err != nil {
		return list, err
	}

	dh := ilsp.HandleFromDocumentURI(params.TextDocument.URI)
	doc, err := svc.stateStore.DocumentStore.GetDocument(dh)
	if err != nil {
		return list, err
	}

	// KEY: until a folder has loaded once (schemas, references), wait for
	// everything like upstream; after that only for the edited file's parse:
	// references and schemas from the last typing pause are fresh enough.
	listJobs := svc.stateStore.JobStore.ListIncompleteJobsForDir
	if _, warm := warmDirs.Load(dh.Dir.URI); warm {
		listJobs = svc.stateStore.JobStore.ListIncompleteParseJobsForDir
	}
	jobIds, err := listJobs(dh.Dir)
	if err != nil {
		return list, err
	}
	svc.stateStore.JobStore.WaitForJobs(ctx, jobIds...)
	warmDirs.Store(dh.Dir.URI, true)

	d, err := svc.decoderForDocument(ctx, doc)
	if err != nil {
		return list, err
	}

	expFeatures, err := lsctx.ExperimentalFeatures(ctx)
	if err != nil {
		return list, err
	}

	d.PrefillRequiredFields = expFeatures.PrefillRequiredFields

	pos, err := ilsp.HCLPositionFromLspPosition(params.TextDocumentPositionParams.Position, doc)
	if err != nil {
		return list, err
	}

	svc.logger.Printf("Looking for candidates at %q -> %#v", doc.Filename, pos)
	candidates, err := d.CompletionAtPos(ctx, doc.Filename, pos)
	svc.logger.Printf("received candidates: %#v", candidates)
	return ilsp.ToCompletionList(candidates, cc.TextDocument), err
}

// warmDirs: folders whose first full load finished (see TextDocumentComplete).
var warmDirs sync.Map

func init() {
	// KEY: the whole candidate list in one response, so the editor filters
	// and ranks it itself while typing instead of asking again per
	// keystroke; fuzzy matching for when it does ask mid-word ("awssqs").
	decoder.MaxCandidates = math.MaxUint32
	lang.MatchCandidate = lang.FuzzyMatch
}
