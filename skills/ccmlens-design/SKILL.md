---
name: ccmlens-design
description: Read an OpenText Exstream Design repository with the `ccmlens-design` binary - applications, documents, pages, sections, paragraphs, variables, rules, decoded correspondence text, reports, states, and diffs. Use whenever the work touches an Exstream design database or a SQLite, SQL Server, or Access copy of one, and for questions like "what does this application use", "where is this wording defined", "which variables or rules does this document reference", "what changed between approved and latest", or "what is in this repository" - even when the user never names the CLI. Also use before writing raw SQL against a repository, before reaching for a DXF export, and before concluding that something cannot be extracted. Use as well when building software on the CLI's JSON, for questions like "what fields does this command return", "which are optional", or "how should my code handle a failure" - the binary publishes its own JSON Schema.
---

# ccmlens-design

`ccmlens-design` turns an Exstream Design repository into structured, stable
JSON. It is read-only: every command inspects a repository and changes nothing.

Your job when using it is to gather evidence and report it honestly. Everything
the CLI returns is either read from declared structure or explicitly marked as a
boundary. Do not paper over those boundaries with plausible-sounding inference.

## Before anything else

Three checks, in this order, cost seconds:

```bash
ccmlens-design capabilities --json
ccmlens-design version --json
ccmlens-design connect --profile <profile> --json
```

`capabilities --json` needs no profile. It publishes the build's JSON contracts,
the `design.describe`, `design.search`, and `design.compare` operation mappings,
search bounds, and repository-version coverage. `connect` reports the driver
status and repository schema version. `status: supported` means the extraction
surfaces are validated for that schema version. Any other status still runs every
command, but results may contain incompatibilities - say so rather than silently
treating them as validated.

If there is no profile yet, or the configured DSN points at a path that no longer
exists, create a config instead of guessing at connection strings:

```yaml
# ~/.config/ccmlens-design/config.yaml
default_profile: local-sqlite
timeout: 120s
profiles:
  local-sqlite:
    driver: sqlite
    dsn: "file:/absolute/path/sample.sqlite?mode=ro"
```

`--config <path>` selects a different file, which is the clean way to work
against a one-off repository copy without touching the user's own config.

**Name the config and the profile on every command, and check what answered.**
With neither flag the CLI falls back to `~/.config/ccmlens-design/config.yaml`
and whatever `default_profile` it sets. That fallback succeeds quietly, so a
working directory that contains its own `config.yaml` is no guarantee your query
reached the database in it. The failure looks like absence: an object "does not
exist", an application "is not in this repository". Before reporting that
something is missing, confirm you are talking to the repository you think you
are. A wrong-repository answer is indistinguishable from a true negative.

```bash
ccmlens-design connect --config ./config.yaml --profile local-sqlite --json
ccmlens-design db applications --config ./config.yaml --profile local-sqlite --json
```

Environment variables use the `CCMLENS_DESIGN_` prefix: `PROFILE`, `OUTPUT`, and
`TIMEOUT`. `?mode=ro` on SQLite is worth keeping: it opens the file read-only,
so a mistyped path is an error instead of a silently created empty database.

## The output-size rule

A single mid-size application's `app content-tree --max-depth 0 --json` and
`app report --json` can be large. Route anything hierarchical or text-bearing to
a file and query the file:

```bash
ccmlens-design app content-tree "<application>" --profile <profile> --mode approved --max-depth 0 --json \
  > /tmp/tree.json
jq -c '.data.summary' /tmp/tree.json
jq -r '.data.documents[].document.name' /tmp/tree.json
```

Read the summary first, then pull only the branch the question is about.
`app graph`, `db inspect`, `db coverage`, `object list`, `object search`, and any
single `describe` are small enough to read directly. `db assets` returns one
metadata row per standalone image resource, so route its JSON to a file when a
repository has many images.

## Standalone image assets

Use `db assets` for questions about `ORIGINAL_IMAGE` or `LIBCOMP_THUMBNAIL`
resources. `--kind` accepts `original-image` or `libcomp-thumbnail`, and each row
is identified by the exact `(kind, oi, version)` tuple. Do not substitute a name
or nearest version when checking identity.

`db assets extract <kind> <oi> <version> --out <path>` writes one exact
resource's unchanged bytes to a new file while writing only JSON metadata to
standard output. It creates private parent directories, publishes atomically
without clobbering an existing path, and rejects an output path that aliases the
active SQLite database. Check `bytes_written` and `sha256` after extraction.

## Work the ladder, do not start at the bottom

Each rung answers a different question and is cheaper than the one below it.
Stop at the rung that answers the question.

1. **Orient** - what is in this repository at all?
   `db inspect`, `db applications`, `db coverage`, `db assets`, `db events`.
2. **Scope** - what does one application directly use?
   `app graph` follows documents, queues, data files, variables, style sheets,
   paper types, views. It is the fast first pass.
3. **Structure** - the full document/page/section/paragraph tree.
   `app content-tree` (bounded, to a file).
4. **Detail** - one object's properties, relations, and decoded content.
   `app|document|page|section|paragraph|variable|rule|librarycomponent|...
   describe`, by name or by OI.
5. **Text** - wording, without knowing which page owns it.
   `content search` to locate, `content extract` to export in hierarchy order.
   Without `--app` the search also reads stored function and rule source.
6. **Schema follow-up** - use `schema tables` and `schema describe`; use SQLite
   directly only as a last resort on a scratch copy after checking the shape.

Discovery when you do not know what kind of object you are chasing:

```bash
ccmlens-design object kinds --profile <profile> --json
ccmlens-design object search "customer" --profile <profile> --mode latest --limit 25 --json
ccmlens-design object describe --kind folder <oi> --profile <profile> --json
```

`object search` returns a ready-to-run `describe_command` per hit, so use it to
convert a vague name into a concrete next call rather than guessing which typed
command owns the family.

In a summary, a missing `version` or `status` is a fact, not an omission by the
CLI: the family has the column but that row leaves it empty, and the label beside
it reads `unknown`. Report it that way rather than as version zero or as an
unapproved object.

## approved versus latest

The CLI default is `--mode latest`, so pass the mode you mean rather than
inheriting it. `--mode approved` is the production-oriented view and the right
choice for migration, audit, and "what does production actually send"
questions. `--mode latest` is draft state. Use it when the user asks about work
in progress, or when an approved lookup comes back empty and you want to know
whether the object exists at all. Say which mode produced your answer.

## Decode boundaries

The CLI decodes proprietary `CONTENT` payloads only where the stored structure determines
the meaning. Everything else is reported, not guessed. Mirror that in what you
say.

- Every decoded payload carries `status`, and a `rejection_reason` when it is not
  `decoded`. `status` describes the payload's body, not its identity: `ref_id`
  and `reference_name` can be present on a payload whose body was never decoded.
  Do not read identity as proof of content, or a missing body as proof the object
  is empty.
- `content search` and `content extract` report `accounting` with `payload_rows`,
  `decoded`, `partial`, and `unknown`. A "no matches" result over a scope with a
  large `unknown` count means "not found in the part I can read", which is a
  different claim from "not present". Quote the accounting when reporting a
  negative result.
- `summary.truncated` and `limit` bound only what is returned. The scan still
  completes, so `summary.matches` is the honest total. Do not describe a
  truncated list as the full set.
- A `raw` object on a decoded payload holds members whose offset is known but whose meaning is not. It is explicitly exempt from the JSON compatibility
  policy. Never branch on it or present its offset labels as field names.
- Text runs in `details.decoded_content` (`page.decoded_content` for a page)
  carry more than wording: `usage_rule_index` marks a part of a paragraph with
  its own rule, and `link`, `script`, `tabs_before`, `tabs_after`,
  `line_breaks_before`, `line_breaks_after`, `page_breaks_before`,
  `page_breaks_after` and `format` give its link, raised or lowered text, tabs,
  forced breaks and the format of one variable use. The text may have
  no blank at a break, so separate the runs there when you join them.
  Look up the rule in `current_usage_rule_oi`: `usage_rule_oi` is the number
  stored in the text and can be an old one. A run with `details_status`
  `unknown` has details that could not be read, so do not report it as having
  none.
- In `datafile describe`, a layout item with `attribute_name` reads that XML
  attribute of its tag, and one without reads the element's text. `app state`
  says the same in `data_file.mappings[].attribute`.
- An absent `accessibility` block means the object's class cannot carry that
  metadata. It does not mean the defaults apply. `read_option: do-not-read` is
  the default and is reported deliberately.
- Enum fields pair a `*_code` string with an advisory label. Branch on the code;
  the label is omitted when the CLI has no name for that value.

## Schema discovery

Use `schema tables` and `schema describe` to inspect repository structure.

## Envelope and exit codes

Every `--json` command returns one document: `schema_version`, `kind`,
`generator`, `data`. Command payloads live under `data`, and `kind` names their
shape. Branch on `kind`, not on the command you ran.

Diagnostics and repository-version advisories go to standard error, so stdout
stays decodable. `generator.drivers` tells you which drivers this build actually
has - do not assume ODBC is present.

| Exit | Meaning | What to do |
| --- | --- | --- |
| `0` | Success, including `--help` | - |
| `1` | Unexpected internal failure | Report it; this is a bug worth capturing |
| `2` | Invalid command, arguments, flags, or config | Fix the invocation; check profile name and flag spelling |
| `3` | Database, driver, query, or operational failure | Check the repository and driver; do not treat it as absence |
| `4` | Timeout or cancellation | Raise `--timeout`, or narrow the request |
| `5` | A `--fail-on` gate matched | Not a failure: the payload on stdout is valid, and the gate is a verdict on its content |
| `7` | Requested object not found | Verify name or OI and mode; retry the other mode when appropriate |

Exit `7` on a `describe` means the repository was read and the object was absent
in that mode. Exit `3` means the read itself failed.

**A failed `--json` run writes a machine-readable reason.** stdout is empty, a
JSON payload there always means success, and the failure goes to stderr in the
same envelope with `kind: "error"`:

```bash
ccmlens-design --json object list --kind nope 2>&1 >/dev/null | tail -1 | jq .data
# { "category": "usage", "exit_code": 2, "command": "object list", "message": "unknown object kind \"nope\"; run object kinds" }
```

It is one line and it is the last thing on stderr, because the logger's
diagnostics share that stream. So on a non-zero exit, read the last line of
stderr. `category` mirrors the exit code, so branch on either.

## Asking the binary what it emits

When you need a payload's exact shape, ask the build in front of you instead of
inferring it from one sample:

```bash
ccmlens-design contract list
ccmlens-design contract show app.graph
```

`contract list` names every payload kind; `contract show` prints its JSON Schema
2020-12 document, covering the whole envelope. These need no database and no
profile, so they work before `connect` does. Prefer this over guessing from a
single response, and over assuming a field is absent because one repository
happened not to populate it.

Two properties of the schemas to remember:

- They are **open**. Unknown properties are allowed on purpose, because a minor
  release may add optional fields. An unexpected field is not an error.
- **Required does not mean populated.** A required member is always present but
  may be `null`, and a required collection may be `null` rather than `[]`. Treat
  both as empty.

## Recipes

| Question | Command path |
| --- | --- |
| What does this application depend on? | `app graph` |
| Full page/section/paragraph structure | `app content-tree --max-depth 0 --json > file`, then query the file |
| Where is this wording defined? | `content search "<phrase>" --app <app>`, then `describe` the owning page or paragraph |
| Wording in a function or rule body? | `content search "<phrase>"` with no `--app`, then function or rule describe |
| Where is this variable used in text? | `content search --variable <name> --resolve-names` |
| Export all text of an application | `content extract <app> --output csv > file` |
| Migration or audit document | `app report <app> --mode approved --out report.md` |
| What changed between two states? | `app diff <app> --left-mode approved --right-mode latest --json` |
| One application as a comparable design state | `app state <app> --mode latest --depth detailed --json > repo-state.json` |
| Same application across two repositories | `app diff <app> --profile src --right-profile dst --json` |
| Dialect copy of one repository | `app diff <app> --profile src --right-profile dst --lineage same-lineage --json` |
| Repository design vs the deployed package | `app state` then `app diff <app> --right-state pkg-state.json --lineage same-lineage --population intersecting-populations --json` |
| A diff somebody will read or browse | `app diff <app> ... --output markdown > review.md`, or `--output html > review.html` |
| Will this design survive its output encoding? | `content encoding-check <app> --encoding <name> --json` |
| How much of this repository can the CLI read? | `db coverage`, `db decode-health`, `db content-payloads` |
| Where did this inherited database come from? | `db events --details` |

The sample fixture stores no user encodings, so use a repository with one for
`content encoding-check`. Two traps in that command must not be read as a pass:
`status: unavailable` means the encoding's repertoire is unknown so nothing was
checked (`UTF-8` up to U+FFFF and `ISO-8859-1` up to U+00FF are checked from
their standard), and `checked_coverage` is the share of payload rows whose text
could be decoded, which is often well under 1. An empty finding list at low
coverage means very little.

`app diff` emits the shared `design_state_diff` document and classifies each
finding as `added`, `removed`, `moved`, `content-changed`, `property-changed`,
`unchanged`, or `not-comparable`. Read `summary.verdict`, `summary.comparability`,
and `limits` before the change counts. A list change is a `delta` of removed,
added, and changed entries rather than two whole lists; pass
`--include-full-values` to carry both sides as well. Each finding says where its
object sits in the repository hierarchy in `placements`, and the table,
markdown, and html renderings arrange findings under their document and section;
`--output html` writes a self-contained review page with that tree on the left
and the selected finding on the right. Ambiguous pairings and payloads that are
partial or unknown on either side become `not-comparable` rather than a guess.

### Repository design vs the deployed package

This is the question this CLI and `ccmlens-package` exist to answer together:
what changed between the design in the repository and the package that was
actually shipped? It takes two steps, because this binary does not link the
package parser. Each side writes the same design-state document, and then either
CLI can compare the two.

```bash
# 1. Write both sides at detailed depth
ccmlens-design app state <app> --profile <profile> --mode latest --depth detailed --json > repo-state.json
ccmlens-package state SampleLetters.pub --depth detailed --out pkg-state.json

# 2. Compare. --lineage and --population are required here.
ccmlens-design app diff <app> --profile <profile> --left-mode latest --right-state pkg-state.json \
  --lineage same-lineage --population intersecting-populations --json > diff.json
```
This cross-source example needs a `.pub` package supplied by the reader; the
SQLite sample alone provides only the repository side.

`ccmlens-package diff repo-state.json SampleLetters.pub --json-mode detailed
--lineage same-lineage --population intersecting-populations` runs the same
comparison in one command and needs no database, so it is the cheaper route once
`repo-state.json` exists. `--json-mode detailed` matters there: the package side
is read at standard depth by default, and the comparison runs at the shallower
side's depth.

`--lineage same-lineage` says object ids are the same numbers on both sides,
which is what lets a renamed object read as a rename rather than as one removal
plus one addition. `--population intersecting-populations` says an object only
one side holds may simply be outside the other's scope: a package carries
encodings, fonts, and styles the design document does not, so those count as
`out_of_population` rather than as `added` or `removed`.

`app state` and `app diff --right-state` write the shared documents unwrapped,
with no `generator` and no `data`: each carries its own `schema_version` and
`kind`, and `ccmlens-package` emits the identical shapes. Read fields at the top
level, not under `.data`.

Read `summary.verdict` beside `summary.comparability`, never on its own.
`no-differences-found` is the only verdict that means complete agreement;
`no-differences-among-comparable-fields` means the comparable fields agreed and
says nothing about the rest; `differences-found` means something that could be
compared differed. `field_coverage_percent` is compared fields over every field
the contract names, `achievable_field_coverage_percent` is compared over the ones
both sources can state, and `limits` names why the rest could not be compared.
Quote both coverage figures when the answer turns on completeness.

## Deeper references

- In a release archive: `README.md` at the root and `docs/design/command-reference.md`.
- In the source tree: `docs/design/command-reference.md`, `docs/design/guide.md`,
  `docs/json-contract.md`, and `docs/design-state-contract.md`.
- In the source tree, `schemas/design-cli/` holds the same schema documents `contract
  show` prints. Prefer `contract show` when the source tree and the binary could
  be different builds.
