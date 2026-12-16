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
3. **Schema generator filter:** `TFLS_SCHEMA_PROVIDERS="hashicorp/aws,..."`
   limits `go generate ./internal/schemas` to the providers you use instead
   of every official and partner provider (hundreds of provider binaries).

## Measured

Linux, 531-file repository open, a keystroke every 80 ms, completion 10 ms
after each, LSP client driving the server like an editor:

| | per keystroke p50 / p95 | CPU while typing |
|---|---|---|
| upstream 0.39.1 | 148 / 161 ms | 181 % of a core |
| this fork | 7.8 / 14 ms | 24 % of a core (+0.3 s per pause) |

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
