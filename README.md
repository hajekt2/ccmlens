# ccmlens

`ccmlens` is a pair of read-only command-line tools for inspecting OpenText
Exstream design data where it lives. `ccmlens-design` reads Design repository
databases on SQL Server, SQLite, and Access or SQL Server through ODBC, and
reports applications, documents, pages, sections, paragraphs, variables, rules,
data files, output queues, correspondence wording, states, and diffs.
`ccmlens-package` reads compiled `.pub` packages and reports their object
inventory, variable settings, data-file mappings, formula, function, and rule
source, paragraph wording, design state, and diffs. Both tools are independent
executables with no runtime dependency on Exstream, Java, Python, or a Go
toolchain.

## About and services

ccmlens is maintained by Tomas Hajek, a customer communications management
(CCM) consultant who works with OpenText Exstream every day. ccmlens was built
for that work.

I offer:

- Exstream design reviews, audits and troubleshooting
- migration from OpenText Exstream to a new CCM solution
- tooling and integration around Exstream design data
- write-capable ccmlens versions for design repository edits and approval workflows

The public ccmlens tools are read-only. Write capabilities are available separately;
contact me to discuss them.

Homepage: <https://hajek.no>. Contact:
[tomas@hajek.no](mailto:tomas@hajek.no).

ccmlens has been developed since 2025 and in production use since August 2026.
ccmlens and these services are independent of OpenText; see
[License](#license).

## Install

Download the archive for your platform from
[GitHub Releases](https://github.com/hajekt2/ccmlens/releases), verify its
SHA-256 value against the accompanying `checksums.txt`, extract it, and put the
executable on `PATH`. Windows amd64 and Linux amd64 are published.

The Windows executables are not Authenticode-signed, so Windows may display an
unknown-publisher warning. Every release also publishes one SPDX JSON software
bill of materials for each archive.

## Quickstart

Confirm both installed versions:

```bash
ccmlens-design version
ccmlens-package --version
```

### Design repositories

`ccmlens-design` reads a named profile from a YAML configuration file. The
default path is `~/.config/ccmlens-design/config.yaml` on Linux and
`C:\Users\<user>\.config\ccmlens-design\config.yaml` on Windows. Use
`--config <path>` to select a different file.

```yaml
default_profile: local-sqlite
output: table
timeout: 60s

profiles:
  production:
    driver: sqlserver
    dsn: "sqlserver://user:password@dbhost:1433?database=ExstreamDesign&encrypt=true"
    schema: dbo

  local-sqlite:
    driver: sqlite
    dsn: "file:/data/exstream/RepositoryCopy.sqlite?mode=ro"

  local-access:
    driver: odbc
    dsn: "DSN=ExstreamDesign;"
```

The sample repository in this project is the synthetic
`testdata/synthetic/sample.sqlite`. Point a `local-sqlite` profile at it, then
connect and inspect:

```bash
ccmlens-design connect --profile local-sqlite --json
ccmlens-design db applications --profile local-sqlite --json
ccmlens-design app describe SampleLetters --profile local-sqlite --mode approved --json
ccmlens-design app graph SampleLetters --profile local-sqlite --mode approved --json
ccmlens-design app content-tree SampleLetters --profile local-sqlite --mode approved --max-depth 1 --json
ccmlens-design document describe Welcome_Letter --profile local-sqlite --mode approved --json
ccmlens-design variable describe Customer_Name --profile local-sqlite --mode approved --json
ccmlens-design content search "summary" --profile local-sqlite --mode approved --json
```

Use `--mode approved` for the production-oriented view and `--mode latest` when
the question is about draft or work-in-progress state. The default is `latest`.

Environment variables use the `CCMLENS_DESIGN_` prefix:

```bash
export CCMLENS_DESIGN_PROFILE=local-sqlite
export CCMLENS_DESIGN_OUTPUT=json
export CCMLENS_DESIGN_TIMEOUT=30s
```

### Compiled packages

`ccmlens-package` needs no database configuration and no Exstream installation.
A `.pub` package must be supplied; no sample package ships with this
distribution.

```bash
ccmlens-package SampleLetters.pub --format json --out SampleLetters.json
ccmlens-package SampleLetters.pub --format json --json-mode detailed --out SampleLetters-detailed.json
ccmlens-package search --format json "summary" SampleLetters.pub
ccmlens-package state SampleLetters.pub --depth detailed --out SampleLetters-state.json
ccmlens-package diff old.pub new.pub --format json
ccmlens-package diff old.pub new.pub --format markdown --out review.md
```

`--json-mode detailed` includes formula, function, and rule source, function
argument details, paragraph formatting, and correspondence wording.

## Output formats

Both tools print readable text by default and publish JSON for automation.

- `ccmlens-design` accepts `--output table`, `json`, `csv`, and `markdown`.
  `--json` is a shortcut for `--output json`. `app diff` and `app state` also
  accept `--output html`.
- `ccmlens-package` accepts `--format text` and `json`. `diff` also accepts
  `markdown` and `html`; `state` accepts `json` and `html`.
- JSON is indented by default. `ccmlens-design app state <application> --compact` writes one
  line; `ccmlens-package` accepts `--compact` on every JSON output.

Design-state documents from `ccmlens-design app state` and
`ccmlens-package state`, and their diffs, are shared unwrapped documents with
their own `schema_version` and `kind`. Other command results use the published
JSON envelope.

The exact shapes are published as JSON Schema by each binary:

```bash
ccmlens-design contract list
ccmlens-design contract show app.graph
ccmlens-package contract list
ccmlens-package contract show package_report
```

See the [JSON contract](docs/json-contract.md) for the design CLI compatibility
rules, error document, and exit codes, and the
[package command reference](docs/package/command-reference.md#json-contract)
for the package CLI.

## HTML review pages

`ccmlens-design app diff` and `ccmlens-design app state` support
`--output html`, and `ccmlens-package diff` and `ccmlens-package state` support
`--format html`. Each writes one self-contained HTML file: style and script are
inline, nothing is fetched, and the output can be opened from a file share or
build artifact.

- A diff review page shows the verdict and coverage, a searchable findings tree
  on the left, and the selected finding or change with its values or code patch
  on the right.
- A state description page shows the design hierarchy or package inventory as
  a searchable tree on the left and the selected object's properties, settings,
  mappings, code, and wording on the right.

## Safety

Both tools are read-only. Neither modifies a repository database or a `.pub`
package, and there are no write commands.

Detailed output contains proprietary formulas, rules, data mappings, local
paths, and the literal wording of customer correspondence. Treat detailed JSON,
reports, extracted text, and review pages as sensitive customer data. Read
config files as credentials too; they can contain database connection strings.

Diagnostics and warnings go to standard error, so standard output remains
readable JSON on success. On a non-zero JSON run, the last line of standard
error is the machine-readable error document.

## Documentation

- [Design CLI guide](docs/design/guide.md)
- [Design CLI command reference](docs/design/command-reference.md)
- [Package CLI guide](docs/package/guide.md)
- [Package CLI command reference](docs/package/command-reference.md)
- [JSON contract](docs/json-contract.md)
- [Automation contract](docs/automation-contract.md)
- [Design-state contract](docs/design-state-contract.md)
- [Architecture](docs/architecture.md)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security issues privately as
described in [SECURITY.md](SECURITY.md). Participation follows the
[Code of Conduct](CODE_OF_CONDUCT.md).

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

OpenText and Exstream are trademarks of their respective owners. This project
is not affiliated with, sponsored by, or endorsed by OpenText.
