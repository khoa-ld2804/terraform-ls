# terraform-ls, fast-completion fork

Fork of [hashicorp/terraform-ls](https://github.com/hashicorp/terraform-ls)
v0.39.1 (MPL-2.0). Branch `fast-completion` makes completion keep up with
typing on large repositories; everything else is upstream.

## What changes

Upstream queues 12 jobs per keystroke (re-parse, module metadata, schema,
reference targets and origins, write-only attributes, three validations,
registry lookup, variables) and `textDocument/completion` waits for all of
them (`internal/langserver/handlers/complete.go`).

1. **Completion waits only for the parse** of the edited file once a folder
   has loaded the first time. References, schemas and validation from the
   last typing pause are reused.
2. **Debounced job chain:** a keystroke re-parses the edited file only; the
   full module decode (and the variables decode, for `.tf` edits) runs once,
   300 ms after typing pauses (`internal/debounce`).
3. **Merged schema cached per module:** merging the core schema with every
   provider schema (aws alone ~1,500 resource types) ran on every completion
   (~9 ms and most of the garbage). It is rebuilt only after a non-parse job
   finishes (`internal/generation`), never while typing.
4. **Module record copies share reference lists:** every state update
   deep-copied all reference targets and origins of the module (3 updates
   per keystroke, ~8 MB of garbage); they are only ever replaced whole, so
   copies now share them.
5. **Whole candidate list, fuzzy matching:** upstream caps every list at
   100, so `resource "` returned the first 100 aws types and the editor
   re-asked on every keystroke with an exact prefix (`awssqs` found
   nothing). The list is now complete (the editor filters it locally) and
   names match as an in-order subsequence starting at the first character
   (`awssqs` -> `aws_sqs_queue`). Uses the
   [hcl-lang fork](https://github.com/khoa-ld2804/hcl-lang/tree/fuzzy-completion),
   where both are opt-in switches.
6. **Schema generator filter:** `TFLS_SCHEMA_PROVIDERS="hashicorp/aws,..."`
   limits `go generate ./internal/schemas` to the providers you use instead
   of every official and partner provider (hundreds of provider binaries).

## Measured

Linux, 531-file repository open, a keystroke every 80 ms, completion 10 ms
after each, LSP client driving the server like an editor:

| | per keystroke p50 / p95 | CPU while typing | peak memory |
|---|---|---|---|
| upstream 0.39.1 | 148 / 161 ms | 181 % of a core | 530 MB |
| this fork | 1.7 / 2.0 ms | 5–6 % of a core | 390 MB |

200 keystrokes, 3 runs; garbage per keystroke ~8.4 MB -> ~5.3 MB.

Same completions as upstream for block types, `var.` / `local.`, resource
references and provider fields, a new declaration appears after a pause,
diagnostics are still published.

## Build

```sh
TFLS_SCHEMA_PROVIDERS=hashicorp/aws,hashicorp/archive,hashicorp/local,hashicorp/tls,hashicorp/kubernetes,hashicorp/helm \
  go generate ./internal/schemas
go build -o terraform-ls .
```

Without the generate step the binary has no embedded provider schemas and
provider fields only complete in folders that ran `terraform init`.
