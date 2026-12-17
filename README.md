# terraform-ls, fast-completion fork

Fork of [hashicorp/terraform-ls](https://github.com/hashicorp/terraform-ls)
v0.39.1 (MPL-2.0), built as `0.39.1-fast.8`. Completion keeps up with typing
on large repositories; everything not listed here is upstream. Three of the
changes live in the
[hcl-lang fork](https://github.com/khoa-ld2804/hcl-lang/tree/fuzzy-completion)
(branch `fuzzy-completion`, opt-in switches that keep upstream's behaviour by
default), which `go.mod` pulls in with a `replace`. The upstream README
follows below.

## Install

Prebuilt binaries for Linux, macOS, Windows, FreeBSD, OpenBSD and Solaris
are on the [releases page](https://github.com/khoa-ld2804/terraform-ls/releases).
They embed the schemas of 32 official providers (every `hashicorp/*`
provider plus `ansible/aap`, `IBM/ode`, `IBM/turbonomic`, all versions
released before 2026-12-05); other providers' fields complete in folders
that ran `terraform init`.

Linux, macOS, BSD, Solaris:

```sh
curl -fsSL https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/install.sh | sh
```

Windows (PowerShell):

```powershell
powershell -ExecutionPolicy Bypass -c "irm https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/install.ps1 | iex"
```

The installer checks the archive's SHA-256 against the release's
`SHA256SUMS` and installs `terraform-ls` to `~/.local/bin` (Windows:
`%LOCALAPPDATA%\Programs\terraform-ls-fast`), adding it to your PATH. A
`terraform-ls` already in that folder that isn't this fork is kept as
`terraform-ls.before-fast`. `--version X` / `-Version X` installs a given
release, `--bin-dir` / `-BinDir` another folder.

Then:

- Neovim (nvim-lspconfig `terraformls`), Helix and other editors that start
  `terraform-ls serve` from PATH: restart the editor.
- VS Code (HashiCorp Terraform extension): set
  `"terraform.languageServer.path"` to the path the installer prints.

Uninstall (removes only this fork's build and puts back a kept one):

```sh
curl -fsSL https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/uninstall.sh | sh
```

```powershell
powershell -ExecutionPolicy Bypass -c "irm https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/uninstall.ps1 | iex"
```

## What changed

| | Upstream 0.39.1 | This fork |
|---|---|---|
| Work per keystroke | 12 jobs: re-parse, module metadata, schema, reference targets and origins, write-only attributes, 3 validations, registry lookup, variables | Re-parse of the edited file only; the full decode runs once, 300 ms after typing pauses (`internal/debounce`) |
| Completion waits for | every queued job in the folder | the edited file's parse, once the folder has loaded the first time (`internal/langserver/handlers/complete.go`) |
| Merged module schema (core + every provider) | rebuilt on every completion | built once per change of metadata or schemas (`internal/generation`) |
| Module state updates | deep-copy every reference target and origin of the module, 3 times per keystroke (~8 MB of garbage) | copies share them; they are only ever replaced whole (`internal/features/modules/state/module_record.go`) |
| Candidate list | first 100, marked incomplete, so the editor asks again on every keystroke | the whole list once, filtered by the editor (hcl-lang `decoder.MaxCandidates`) |
| Name matching | exact prefix: `awssqs` finds nothing | starts with the first character, the rest in order: `awssqs` → `aws_sqs_queue`, `var.rgn` → `var.region` (hcl-lang `lang.FuzzyMatch`) |
| Embedded provider schemas | `schema.json.gz`: a provider's whole JSON is parsed when a folder needs it (aws: 17 MB, 2,470 types) | `schema.bin`: an index plus one binary blob per type, decoded the first time a configuration uses that type, ~14x faster than JSON (`internal/schemas/schemabin`, hcl-lang `BodySchema.Load`) |
| Folders that ran `terraform init` | each keeps its own full copy of every provider's schema (aws: ~200 MB), loaded even for closed folders when their lock file changes | only open folders load schemas; a provider locked at the embedded version uses the shared embedded schema, Terraform is asked only for other versions (`internal/features/rootmodules`) |
| `go generate ./internal/schemas` | every official and partner provider (hundreds of provider binaries) | `TFLS_SCHEMA_PROVIDERS` limits it to the providers you use |

## Measured

Linux, a 531-file repository that uses 120 of the 2,470 aws types; an LSP
client types a key every 80 ms and requests completion after each, 200
keystrokes, 3 runs:

| | Upstream 0.39.1 | This fork |
|---|---|---|
| Completion per keystroke (p50) | 148 ms | 1.7 ms |
| CPU while typing | 181 % of a core | 6 % |
| Peak memory while typing | 530 MB | 51 MB |
| Opening the folder | 1.8 s CPU, 391 MB | 0.31 s CPU, 45 MB |

The first completion inside a type not used before costs 1–3 ms more (12 ms
for the largest, such as `aws_quicksight_analysis`). Completions match
upstream for block types, `var.` / `local.`, resource references and provider
fields; a new declaration appears after a typing pause; diagnostics are still
published.

Other requests, same repository, one file of a stack that ran
`terraform init`: each request sent right after a keystroke (30 keystrokes,
80 ms apart), and with no edit pending (idle). Median, upstream 0.39.1 → this
fork:

| | After a keystroke | Idle |
|---|---|---|
| Hover | 192 → 3 ms | 6 → 0.3 ms |
| Go to definition | 192 → 4 ms | 8 → 0.8 ms |
| References | 214 → 4 ms | 36 → 0.8 ms |
| Outline (document symbols) | 184 → 5 ms | 9 → 1.6 ms |
| Semantic highlighting | 216 → 28 ms | 35 → 25 ms |
| Signature help | 182 → 3 ms | 6 → 0.5 ms |
| Formatting (runs `terraform fmt`) | 50 → 42 ms | 37 → 45 ms |

CPU while typing drops from 115–170 % of a core to 9–12 % (39 % for
highlighting). Right after a keystroke these answers come from the last full
decode, which reruns after a 300 ms pause in typing, so references to a name
you just typed appear once you pause.

## Build

```sh
TFLS_SCHEMA_PROVIDERS=hashicorp/aws,hashicorp/archive,hashicorp/local,hashicorp/tls,hashicorp/kubernetes,hashicorp/helm \
  go generate ./internal/schemas
go build -o terraform-ls .
```

Without the generate step the binary has no embedded provider schemas and
provider fields only complete in folders that ran `terraform init`.
Release builds list the 32 providers named under Install.

## Following upstream

On a new upstream release:

1. Rebase the hcl-lang fork's `fuzzy-completion` branch onto the hcl-lang
   commit the new release's `go.mod` pins.
2. Rebase `fast-completion` onto the new tag and point the `replace` in
   `go.mod` at the rebased hcl-lang commit.
3. Regenerate the schemas, run `go test ./...`, build.

---

# Terraform Language Server

The official [Terraform](https://www.terraform.io) language server (`terraform-ls`) maintained by [HashiCorp](https://www.hashicorp.com) provides IDE features to any [LSP](https://microsoft.github.io/language-server-protocol/)-compatible editor.

## Current Status

Not all language features (from LSP's or any other perspective) are available
at the time of writing, but this is an active project with the aim of delivering
smaller, incremental updates over time. You can review [the LSP feature matrix](./docs/features.md).

We encourage you to [browse existing issues](https://github.com/hashicorp/terraform-ls/issues)
and/or [open new issue](https://github.com/hashicorp/terraform-ls/issues/new/choose)
if you experience a bug or have an idea for a feature.

## Stability

We aim to communicate our intentions regarding breaking changes via [semver](https://semver.org). Relatedly we may use pre-releases, such as `MAJOR.MINOR.PATCH-beta1` to gather early feedback on certain features and changes.

We ask that you [report any bugs](https://github.com/hashicorp/terraform-ls/issues/new/choose) in any versions but especially in pre-releases, if you decide to use them.

## Installation

Some editors have built-in logic to install and update the language server automatically, so you may not need to worry about installation or updating of the server.

Read the [installation page](./docs/installation.md) for installation instructions.

## Usage

The most reasonable way you will interact with the language server
is through a client represented by an IDE, or a plugin of an IDE.

Please follow the [relevant guide for your IDE](./docs/USAGE.md).

## Contributing

Please refer to [.github/CONTRIBUTING.md](.github/CONTRIBUTING.md) for more information on how to contribute to this project.

## Credits

- [Martin Atkins](https://github.com/apparentlymart) - particularly the virtual filesystem
- [Zhe Cheng](https://github.com/njuCZ) - research, design, prototyping assistance
- [Julio Sueiras](https://github.com/juliosueiras) - particularly his [language server implementation](https://github.com/juliosueiras/terraform-lsp)

## Telemetry

The server will collect data only if the _client_ requests it during initialization. Telemetry is opt-in by default.

[Read more about telemetry](./docs/telemetry.md).