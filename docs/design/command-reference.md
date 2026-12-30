# ccmlens-design command reference

Use JSON output for automation and agent workflows:

```bash
ccmlens-design <command> --profile <profile> --json
```

Every JSON command result uses the versioned envelope summarized in the guide
and specified in [json-contract.md](../json-contract.md); command-specific fields
are under `data`. Design-state documents from `app state` and `app diff` are
not enveloped and carry their own `schema_version` and `kind`.

`ccmlens-design` is read-only. Every command described here inspects a
repository and changes nothing.

Inspect the exact build and compiled database drivers with:

```bash
ccmlens-design version
ccmlens-design version --json
```

Use `--mode approved` for production-oriented analysis and `--mode latest` when
draft state is explicitly needed. The default is `latest`.

## Capability discovery

```bash
ccmlens-design capabilities --json
```

This command needs no profile. It reports the complete build identity, every
published JSON contract and schema version, the fixed command mapping for
`design.describe`, `design.search`, and `design.compare`, and the repository
schema versions this build knows. Other repository versions are reported as
unvalidated even when the CLI can connect and return data.

`object search` and `object list` both accept `--offset <n>` up to 10,000 with
`--limit <n>` up to 1,000. Their JSON includes the zero-based `offset`, the
applied `limit`, and `has_more`. Results use the stable `(kind, oi)` order
across database drivers. An empty page is a successful result with `objects: []`.
`has_more` is read from one row beyond the page rather than inferred from a full
page, so a kind holding exactly as many objects as the limit reports
`has_more: false`. Page by adding the returned object count to the offset.

`--output table`, `csv`, and `markdown` print rows and no bound fields, so a
page cut at `--limit` says so on standard error in one line naming the entries
it printed; the document on standard output keeps its bytes and gains no row.

`--mode approved` is a statement about which versions the answer may contain,
not only about which application version is read: every object it names is
named at its approved version, and a newer work-in-progress version of a
referenced object is not published in its place.

Two classes are not selected that way, because approval does not attach to
them. An inline rule belongs to the page, paragraph, or component that carries
it and its row stays work in progress for life. A class with no `VERSION` column
has no version for an approval to belong to.

Where a referenced object has no approved version at all, the reference is
resolved to its newest version and marked `approved_version_missing`, and the
read reports it under `lifecycle_findings` with the count in
`summary.approval_gaps`. That combination is an inconsistency an Exstream
package build of the application fails on, so the finding is the warning to act
on before asking for that build.

`--output` takes `table`, `json`, `csv`, `markdown`, or `html`.
`markdown` renders a command's table as a Markdown table, for a pull request, a
wiki, or a build artifact. `app diff` and `app state` have renderings of their
own. `app diff --output markdown` emits the review document described under
[Application Diff](#application-diff) rather than its table, because a patch
inside a table cell is not a review, and `--output html` writes that review as a
self-contained page. `app state --output html` writes the application's
description page, described under [Application State](#application-state).
Every other command refuses `html` as a usage error rather than printing a table
under another name, whether it arrives on `--output`, in the config file, or
from `CCMLENS_DESIGN_OUTPUT`.

## Connection and schema

```bash
ccmlens-design connect --profile production --json
ccmlens-design schema tables --profile production --json
ccmlens-design schema describe APPLICATION --profile production --json
```

`connect` reports the driver status and repository schema version. `schema
tables` lists tables and views; `schema describe <table>` lists columns.

## Repository overview

```bash
ccmlens-design db inspect --profile production --json
ccmlens-design db coverage --profile production --json
ccmlens-design db compatibility --profile production --json
ccmlens-design db content-payloads --profile production --json
ccmlens-design db assets --profile production --json
ccmlens-design db decode-health --profile production --json
ccmlens-design db applications --profile production --json
ccmlens-design db events --profile production --json
```

`db inspect` reports the repository version and core table population.
`db coverage` reports object and relation table availability, row counts, the `evidence` each relation family
is read from, and component type distribution.
`db compatibility` reports the stored repository version, absent registered
tables, missing required columns, and unclassified populated tables.
`db content-payloads` reports which tables carry `CONTENT`, how many rows, and
aggregate bytes.
`db decode-health` scans stored `CONTENT` columns and reports consumed-exactly
counts, decoder families, and named structural stops.
`db applications` lists every application with its folder path, version, and
approval status.
`db events` lists repository administration events and stored detail logs.
`--details` decodes the reports, `--oi <n>` reads one event, and `--limit`
bounds the list.

### Image assets

`db assets` inventories standalone `ORIGINAL_IMAGE` and `LIBCOMP_THUMBNAIL`
resources by exact `(kind, oi, version)`, with byte counts, SHA-256 values,
duplicate-hash summaries, payload status, and standard image metadata when the header states it. `--kind` accepts `original-image` or `libcomp-thumbnail`.

```bash
ccmlens-design db assets extract original-image <oi> <version> \
  --profile production --out ./assets/image.bin --json
```

Extraction requires `--out`, writes the unchanged bytes to a new path, creates
private parent directories, publishes atomically, refuses existing paths, and
never writes binary data to standard output. A NULL payload fails without
creating a file; an empty non-NULL payload succeeds as a zero-byte file.

### Exact catalog rows

`db rows <table>` exports one bounded page of typed non-`CONTENT` catalog rows
and is a diagnostic surface. It requires `--page` to enumerate a page and
supports bounded `--limit`, `--max-cell-bytes`, and `--max-page-bytes`, with
continuation and private key files. Cells distinguish value, NULL, redacted,
and `CONTENT`-excluded states. Use domain commands first.

## Application commands

```bash
ccmlens-design app list --profile production --json
ccmlens-design app describe "<application>" --profile production --mode approved --json
ccmlens-design app versions "<application>" --profile production --json
ccmlens-design app graph "<application>" --profile production --mode approved --json
ccmlens-design app content-tree "<application>" --profile production --mode approved --max-depth 1 --json
```

Every command here names one application identity: its stored `NAME`, or its
application OI. An all-digit argument is an OI lookup for `app describe`, `app
graph`, `app state`, and `app diff`. `app versions` reads the stored `NAME`
first, so an application literally named `6` keeps the history that name has
always returned and OI `6` answers only when no application carries that name.
`app versions` returns the selected identity's whole history: a `NAME` selects
the applications that have carried it, so an application renamed between
versions still answers with the versions it stored under its earlier name, and
the list arrives ordered by application OI and then oldest stored `VERSION`.
`object versions --kind application` returns the same versions for the same
argument.

`app list` answers with one row per application. An application with no version
in the selected mode has no row, so the command takes `latest` and `approved`
only.

`--mode` says which application version is read by the application commands:
`latest` by default, `approved`, or `version:<N>` for one stored version. `N`
is the stored `VERSION` that `app versions --json` prints, or the display
version it prints beside it, and both name the same version. A number the
application does not store is refused with the versions it does. An exact
version reports the object versions that version stores, not the newest or
approved row of each object; a reference that stores no target version still
resolves to the newest row of that target. `app diff --left-version` and
`--right-version` use the same selection.

`app describe` returns application metadata and selected resolved references.

`app graph` is the fast first-pass dependency view. It follows direct
application documents, queues, data files, variables, style sheets, paper
types, interactive views, and author views.

`app content-tree` is the deep structural view. It walks documents, pages,
sections, paragraphs, page/view/paragraph components, component references,
selected nested library or message-owned components up to `--max-depth`, and
reusable resource references such as barcodes, search keys, colors, and fonts
where relation rows exist. Its variable population includes the variables an
attached data file's layout binds, read from `DATAAREA` and `XMLAREA`.

For bounded diagnostics, add `--diagnostics`. Normal output remains unchanged
on standard output; one JSON object is written to standard error after a
successful traversal with elapsed milliseconds, dispatched query count, query
families sorted by frequency, output bytes, selected depth and mode, and the
content-tree summary.

```bash
ccmlens-design app content-tree SampleLetters --profile production \
  --mode approved --max-depth 1 --json --diagnostics > tree.json 2> diagnostics.json
```

## Application report

`app report` builds one canonical application snapshot and uses that same data
for every output form. With `--out <file>` and the default output mode, it
writes a deterministic Markdown migration or audit report. JSON returns the
complete snapshot under the standard envelope; table and CSV provide a compact
hierarchy and decode-accounting index. `--out` is Markdown-only and is rejected
when combined with `--output json`, `--output csv`, or `--json`.

The JSON snapshot carries each decoded text fragment once, in `text_items`. A
`composed_text` entry does not copy that wording: its `order` lists the entry
numbers of `text_items` the composition draws, in drawing order, and
`order_reason` states why the order could not be established when `order` is
absent.

```bash
ccmlens-design app report SampleLetters --profile production --mode approved --out report.md
ccmlens-design app report SampleLetters --profile production --mode approved --output json > report.json
ccmlens-design app report SampleLetters --profile production --mode approved --output csv > report.csv
```

The Markdown report contains selected application metadata, the ordered
document/page/section/paragraph/component hierarchy, decoded text grouped by
language, named variable/rule/resource inventories, and a decode-accounting
appendix. Partial and unknown payload rows are always listed by repository
location and are never rendered as text.

## Application state

`app state` emits one application as a **design-state document**: the shared
contract both CLIs answer in, so a repository state and a compiled `.pub`
package can be diffed against each other. Objects are paired by `oi`, which is
the same number on both sides. The contract is specified in
[design-state-contract.md](../design-state-contract.md) and published as JSON
Schema by `contract show design_state`.

```bash
ccmlens-design app state SampleLetters --profile production --mode approved --json > state.json
ccmlens-design app state SampleLetters --profile production --mode approved --depth detailed --json > state-detailed.json
ccmlens-design app state SampleLetters --profile production --mode approved --output html > state.html
```

Command results are always enveloped; design documents (`design_state` and
`design_state_diff`, from `app state`, `app diff` in every form, and
`state`/`diff` on the other CLI) are never enveloped and carry their own
`schema_version` and `kind`. The state document declares its `tool_version`,
and either CLI can read a stored state file produced by the other. Table and CSV
output summarize the document rather than reproducing it.

`--depth standard` carries identity, the ordered hierarchy, the named
inventories, properties, and a variable's calculation settings.
`--depth detailed` adds decoded wording and code bodies. A comparison between
two documents runs at the weaker of their two depths.

### Reading one document instead of the whole application

`--document` restricts the document to the documents you name, and may be given
more than once.

```bash
ccmlens-design app state SampleLetters --profile production \
  --document Welcome_Letter --depth detailed --compact --json > welcome-state.json
```

A scoped document carries those documents' node subtrees, the wording they own,
and every object their nodes and wording reference, plus the function a
referenced variable's stored settings call. The document states the restriction
in its `scope` member, because in a scoped document an absent object is outside
the scope rather than absent from the design. An unknown document name is
refused with the application's document names. A scoped document compares only
with another document of the same scope.

`--compact` writes the document on one line instead of indented. It changes
whitespace only.

### The HTML description page

`--output html` renders the document as one self-contained HTML file: the whole
application as a page a reader opens in a browser, or a file to hand to whoever
asked what the application contains.

```bash
ccmlens-design app state SampleLetters --profile production --mode approved \
  --depth detailed --output html > sample.html
```

The page fetches nothing; its style and script are inline. A one-line header
bar names the subject, source, depth, and object-type filters, with coverage
statements under Details. On the left is the design hierarchy as a collapsible,
searchable tree: documents, pages, sections, and paragraphs in document order,
with unplaced objects under Resources. On the right is the selected object under
a breadcrumb of where it sits: identity, placements, properties, grouped
variable settings, data-file mappings, a code body with its origin, and at
detailed depth the wording as flowing text with variable references linked to
the variables they name. A document, page, or section also carries a reading
view of its placed children in order. The overview pane carries the inventory,
data files, and availability declarations.

Without script the page still reads: the panes stack in document order and the
tree is native `<details>`. The package CLI writes the same page from a compiled
package.

### What the document contains

`nodes` is the ordered hierarchy, one entry per position, each with its full
path. `objects` is the inventory the hierarchy, reference lists, and resource
rows prove, keyed by `object_type` and `oi`.

Object types are lower case with underscores, named after the design object
rather than after the route this walk reached it by. A row of the `MESSAGE`
table is named the way a DXF export names it: `paragraph` for
page type 8, `message` for 0, `page` otherwise, so a repository and a package
call one design object by one word. An object reached by more than one route is
emitted once and placed by every node that reaches it. A component with no OI
is inline content of its parent and not a separate object.

### What it declares unavailable

A field this build cannot fill is named in `availability` with its reason, and
both unavailable states mean not-comparable rather than unchanged. An absent
value at a path the document does not name is a real emptiness.

| Path | State | Why |
| --- | --- | --- |
| `source.format_generation` | `not-in-source` | A container generation is a property of a package file. |
| `objects[].owner` | `not-decoded` | Placement is carried exactly and in order by `nodes[].path`; the owning folder relation is a separate read. |
| `objects[].contains` | `not-decoded` | `nodes[]` places every child, so `contains` would be a second representation of the same edges. |
| `objects[].last_edit` | `not-decoded` when the row was not returned; `not-in-source` when the family has no edit column | Edit metadata is read in bounded batches and missing rows stay object-local declarations. |
| `objects[].variable_settings.calculation.is_formula` | `not-decoded` when the schema did not return the formula column | The variable row stores the formula body the flag stands for. |
| `objects[].variable_settings.defaults` | `not-in-source` when the schema has no default-value table | Default values are their own table, read in bounded batches beside the variable. |
| `objects[].data_file` | `not-decoded` when the data-file row was not returned | Data-file description contains additional repository-only layout detail. |
| `objects[].code` | `not-decoded` when the body could not be read | Code and function arguments are read in bounded batches at detailed depth. |
| `objects[].text[].blocks` | `not-decoded` when the complete block layout did not decode | Only a paragraph layout that decodes completely is published. |

The variable settings groups come from batched reads of the variable table.
Settings are labels, never stored ordinals. A default entry is carried as
`{sequence, language_oi, value}` in stored order. A stored code the label table
does not cover is emitted as nothing on both sides and is not declared, because
the column was read. A variable whose row the read did not return declares
`variable_settings` `not-decoded` on its own object rather than looking like a
variable with no settings.

Per-object declarations carry what varies by object. An object whose `CONTENT`
payload rows did not all decode has its `text` declared `not-decoded` with the
counts in the reason. The slices that did decode are still emitted; the declaration removes the claim
that they are all of it.

## Application diff

`app diff` compares two repository states through the shared design-state diff
engine. By default it compares the approved application state with latest;
exact application versions can replace either selector.

```bash
ccmlens-design app diff SampleLetters --profile production --left-mode approved --right-mode latest --json
ccmlens-design app diff SampleLetters --profile production --left-version 100 --right-version 200 --output csv
ccmlens-design app diff SampleLetters --profile production --right-profile local-sqlite \
  --left-mode approved --right-mode approved --json
```

The JSON and text outputs represent the shared `design_state_diff` document
emitted by both CLIs. Same-profile repository versions are `same-lineage` and
`same-population` by construction: both snapshots come from one repository and
both are the named application's closure. They pair by identity, falling back to
names where an OI is unavailable.

`--right-profile` opens a second configured repository for migration comparison.
It records `unrelated-lineage` by default, because OIs are not portable across
repositories, but still records `same-population` because both sides were
selected as the named application's closure. The shared engine therefore pairs
by object type and name.

Pass `--lineage same-lineage` where the two profiles are two copies of one
repository rather than two repositories. There the OIs are the same numbers and
objects pair by identity, so a rename reads as a property change instead of one
removal and one addition.

`--depth` applies to every `app diff` comparison and defaults to `detailed`.
`--depth standard` compares identity, structure, and settings and skips the
per-object code-body reads that detailed adds.

The result classifies findings as `added`, `removed`, `moved`,
`content-changed`, `property-changed`, `unchanged`, and `not-comparable`, with
explicit coverage and limits. `--fail-on-change` exits `5` when object or
subject differences are found, or when nothing could be compared at all.

### Comparing against a package or a stored state

`--right-state <file.json>` replaces the right side with a stored
**design-state document**, from either CLI. That is the cross-source comparison:
a repository application against the compiled package built from it.

```bash
ccmlens-package state SampleLetters.pub --depth detailed --out package-state.json
ccmlens-design app diff SampleLetters --profile production --left-mode latest \
  --right-state package-state.json \
  --lineage same-lineage --population intersecting-populations --json
```

The `package-state.json` file is written by `ccmlens-package state` from a `.pub`
package, so a package file is needed for this cross-source form; the sample
SQLite fixture alone does not provide one.

There is no `--right-package`. Reading a `.pub` needs the package parser, which
this binary does not link. The package reaches this command as a document, which
is what the shared vocabulary is for. The same comparison runs in one command
on the other CLI: `ccmlens-package diff repository-state.json SampleLetters.pub`.

`--right-mode`, `--right-version`, and `--right-profile` do not apply with
`--right-state`; `--left-mode` and `--left-version` select the repository side
as usual. `--depth` is a ceiling on the comparison and defaults to `detailed`;
the stored document may lower it, and the result reports the depth it actually
ran at.

`--lineage` and `--population` are required with `--right-state` and have no
defaults. Both change the answer and neither document settles them.

### Reading the verdict and coverage

```text
verdict: no-differences-among-comparable-fields
meaning: nothing differed among the field comparisons that were possible, and
this is not a statement that the two designs agree.
coverage: visible beside the verdict
```

`summary.verdict` has four values and only one may be read as agreement:

| Verdict | Means |
| --- | --- |
| `no-differences-found` | The inputs agree. |
| `no-differences-among-comparable-fields` | Nothing differed among the fields that could be compared, and some could not. Not a statement that the designs agree. |
| `nothing-comparable` | No field of any object was comparable. |
| `differences-found` | Something that could be compared differed. |

`--include-unchanged`, `--include-not-comparable-fields`,
`--include-out-of-population`, and `--include-full-values` add per-object
detail those counts summarize.

### The review document and HTML page

`--output markdown` writes the diff as a review document. `--output html`
writes the same review as one self-contained HTML page: verdict and coverage
first, the findings as a collapsible, searchable tree on the left, and the
selected finding on the right with its changed fields, list delta, or coloured
code patch. The page fetches nothing, so it opens from a file share or build
artifact on a machine with no network. Each finding is classified `added`,
`removed`, `moved`, `property-changed`, `content-changed`, `unchanged`, or
`not-comparable`.

### Per-object before and after

The text and Markdown reports render each differing field under its finding.
Scalars keep the `left -> right` form. A list of records is rendered from the
engine's delta: removed, added, and changed entries with one entry of context
beside them, unchanged stretches collapsed to a count, and a changed entry
naming only the members that differ. A code body is rendered as a patch with
changed and unchanged lines. Wording is compared run by run, aligning both
sides by what each says and comparing font and colour inside each aligned pair.
A bounded rendering says what it left out and how much; the JSON document is
never elided.

`--include-full-values` carries both sides' whole lists beside a delta in JSON;
the delta itself is always present.

## Aggregate content commands

Use `content search` when you need repository text without first knowing the
owning page or paragraph. The pattern is a literal, case-insensitive substring.
Without `--app`, the command searches one scope per latest or approved
application, every page, paragraph, and text library component that no
application reaches, and the stored source of every function and rule of the
mode. Wording is defined on the object, not on the application that happens to
draw it.

`--app` accepts an application name or OI and restricts the search to that
application's wording, so it reports no stored source. `--limit` bounds only the
returned matches. The scan still runs to completion so accounting and the total
match count remain honest.

```bash
ccmlens-design content search "summary" --profile production --mode approved --json
ccmlens-design content search "summary" --profile production --app SampleLetters --mode approved --limit 100 --json
ccmlens-design content search --variable Customer_Name --resolve-names --profile production --app SampleLetters --mode approved --json
ccmlens-design content extract SampleLetters --profile production --mode approved --json
ccmlens-design content extract SampleLetters --profile production --mode approved --output csv
```

`--variable <name-or-oi>` is mutually exclusive with a text pattern and finds
decoded runs that reference the resolved variable. `--resolve-names` adds
`variable_name` next to each returned run's `variable_oi`. A variable search
reads neither code table: a stored body holds no decoded runs.

Each search match includes `match_start` and `match_end` byte offsets in
`fragment.text`, the zero-based `match_run_index` of the run the match begins
in, and that run's `match_run_kind`. When one literal run holds the whole span,
the match also carries `literal_locator`: `text_occurrence`, `block_occurrence`,
`literal_run`, `start_unit`, and `unit_length`. A match carries no locator when
no one literal run holds its wording, such as a hit in a variable run, a span
straddling two runs, or a component-group member.

A repository-wide search reads the owners once and decodes each stored payload
row once, so a paragraph that many applications draw costs one decode. It
reports each application path it finds, and a match in wording no application
draws carries `"unreached": true` with a location that names the owner and no
application. `summary.owners` counts the pages, paragraphs, library components,
functions, and rules the search named, `summary.unreached` accounts the ones no
application reaches, and `--app` runs report neither. A match in stored source
names its own object and no application: `location.owner_kind` is `function` or
`rule`, `location.function` or `location.rule` carries its name, OI, and the
version the mode selected, and `fragment.kind` is `source` with the body in
`fragment.text`. A version in the Trashcan is skipped by that read.

`content extract` visits the application hierarchy in relation order. The
searchable families are message-owned tables, page text, paragraph text, and
component groups. Application document pages and direct interactive view pages
are included, and so are the messages an application's campaigns draw.
Page- and paragraph-referenced library components are followed recursively.
Direct shapes and images carry no wording: they are counted as
`decoded_no_text`, a subset of `decoded`, not as unknown. Direct tables whose
cell bodies remain unknown are counted as unknown and are never searched.

Every application scope reports `accounting.payload_rows`, `decoded`,
`decoded_no_text`, `partial`, and `unknown`. A physical component row is counted
once per application even when the same owner is reused at several hierarchy
locations. `decoded` means the selected text body is completely searchable.
`partial` means at least one table cell or component-group member is searchable
and at least one remains unknown. `unknown` means no text slice from that row
can be safely searched. Unknown slices are excluded from matching and extraction;
they are never inferred from undecoded bytes.

`content extract` emits a flat `items` array in application relation order:
document pages, section/paragraph paths including nested sections, then the
campaign messages, then direct application view pages. Each item contains the
complete hierarchy location including library-component ownership, language,
component sequence and type, decode status, text, and ordered runs. Variable OIs
and block breaks remain in the runs; the convenience `text` field concatenates
only decoded stored text and uses a newline for a decoded block break.

### Character encoding coverage

```bash
ccmlens-design encoding describe "<encoding>" --profile production --json
ccmlens-design outputdevice describe "<device>" --profile production --mode approved --json
```

`encoding describe` reports a user encoding, the base encoding it resolves to,
and what that encoding can emit. `status: decoded` means the encoding's
repertoire is known, `unavailable` means it has no table and its name identifies
no measurable standard, and `unknown` means a table is present and could not be
read. `checkpoints` report ranges such as printable ASCII, accented Latin-1
letters, and the euro sign.

`content encoding-check` measures one application's decoded text against a user
encoding and reports characters that would be replaced by its substitution
sequence in production output. Each finding carries an occurrence count and the
location it was first seen.

## Object discovery

```bash
ccmlens-design object kinds --profile production --json
ccmlens-design object list --kind page --profile production --mode approved --offset 0 --limit 25 --json
ccmlens-design object list --kind paragraph --profile production --unused --limit 25 --json
ccmlens-design object search "customer" --kind variable --profile production --mode latest --limit 25 --json
ccmlens-design object search "customer" --profile production --mode latest --limit 25 --json
ccmlens-design object describe --kind folder 1 --profile production --json
ccmlens-design object describe --kind language --oi 1 --profile production --mode latest --json
```

`--oi` selects a language by its stored object identity. The sample database
stores its language row at OI 1; a repository that stores a language row at OI
zero is addressed with `--oi 0`.

`object kinds` reports `kind`, repository table, classification, `evidence`, and the typed
describe command. `object list` and `object search`
return bounded summaries with `kind`, `name`, `oi`, lifecycle and version
fields where the repository family has them, and an OI-based
`describe_command`. For stored language OI zero, that command uses `--oi 0` to
distinguish the identity from an object whose literal name is `0`. Both
`language describe` and `object describe --kind language` accept `--oi` instead
of a positional identifier. It does not change `--mode`: a work-in-progress-only
OI zero remains absent in `approved` mode.

The limit ceiling is 1,000, and offsets stop at 10,000. Both commands report
`offset`, `limit`, and `has_more` beside their objects, so a truncated page is
never mistaken for a complete kind.

Search terms are literal name fragments, and the search folds case before it
compares. `object search` escapes wildcard characters before matching, so a term
has no pattern semantics. A row whose family carries a lifecycle column but
whose own value is empty reports the label as `unknown` and omits the numeric
code rather than reporting a status the repository does not state.

Pages and paragraphs are separate kinds although both use `MESSAGE`. A rule is
listed only when its stored `INLIBRARY` says it is a standalone library rule:
the unnamed inline rule an owner carries is not a listing entry, while
`object describe --kind rule <oi>` and `object where-used --kind rule` still
answer for it by the OI its owner stores.

`object list --unused` keeps only objects that no stored row of any version
places or references and whose selected version is not in the Trashcan. The result
publishes the reference families it consulted in `references`. A kind
with no family from either source is refused rather than given a guessed
closure. Embedded structures and relations such as `COMPONENT`, `PAGEFRAME`,
`XMLLAYOUT`, `E_DEFAULT_VALUE`, and component relation rows are represented
beneath their owning objects rather than as independent identities.

A repository that holds no table for a kind holds no objects of that kind, so an
unqualified `object search` answers without them while `object list`,
`object search --kind`, and `object describe --kind` for that kind refuse and
name the missing table as the reason.

## Every stored version of one object

```bash
ccmlens-design object versions --kind section "<name-or-oi>" --profile production --json
ccmlens-design object versions --kind rule 1 --profile production
```

`object versions` lists every version the repository stores for the objects the
argument selects. The order is stated: identities by `OI`, and each identity's
versions by oldest stored `VERSION` first. A `NAME` selects identities rather
than rows, so an object renamed between versions still answers with the versions
it stored under its earlier name, while each entry keeps the `NAME` that version
was stored with; a `NAME` several objects of the kind share answers with each
object's versions kept together.

Each version carries the stored `version` and its display form, `status` with
its `status_label`, the `created` and `last_edited` stamps, the stored
`checkout_status` and `checkout_user` columns, and the folder the version hung under
(`folder_oi`, `folder_path`, `folder`). Unlike the other object reads, no
`--mode` narrows the answer: the history is the answer, so the list holds every
version of the selected identity whatever its stored status or folder.

`--kind` is required. The kinds it accepts are the ones `object versions --help`
lists. Any other value is refused before the repository is opened, so
`--kind folder`, `--kind font`, `--kind component`, and `--kind no_such_kind`
each answer that the kind has no registered versioned object table rather than
returning no entries. A registered kind is never refused because one repository
happens to store no rows of its table; an argument that answers to no object of
that kind is a not-found failure, so no question is answered with a blank list.
Identity resolution follows the shared rule: stored `NAME` first, then OI.

`app versions "<application>"` returns the same versions as
`--kind application` for the same argument.

## Where is an object used

```bash
ccmlens-design object where-used --kind variable Customer_Name --profile production --mode latest --json
```

`object where-used` selects one object by name or OI in the chosen mode. It
accepts `data_field` (with `--data-file`) and every object kind whose describe
command publishes a used-by list, including applications, variables,
paragraphs, pages, sections, documents, library components, page templates,
design layers, style sheets, functions, rules, data files, output queues,
fonts, styles, paper types, output devices, search keys, languages, message
types, named colors, named flows, barcodes, bin contents, inserters, campaigns,
banner pages, color families, container labels, cascading style sheets,
editable properties, form fields, hyperlink anchors, metadata declarations,
message templates, and the versioned repository settings kinds. A kind whose
describe reports no used-by family, such as `font_face` or `folder`, is refused
and the refusal names the cause.

Each kind reads the families its describe command already reads. A page template
is used by the pages and paragraphs whose `PGTEMPLATE_OI` names it; a design
layer by the components whose `DESIGNLAYER_OI` names it; a style sheet by the
pages, templates, message types, library components, and applications that
apply it; a font by the page, component, template, and style lists that name it;
a language by the components and page frames whose `LANGUAGE_OI` names it; a
metadata declaration by every object that carries a value for it.

`direct` reports the objects that use the target in the selected mode. Each entry
carries a `role`: `text_run`, `rule`, `function`, `formula`, `data_file_map`,
`metadata`, `queue`, `component`, `style_sheet`, or `placement`, or the family
word the describe command names. An entry's `kind` names the class the owner's
own row stores, not the class of the column that referenced it. A `MESSAGE` row
that states no class is published as a `message` with an `unknown` entry naming
the gap.

`impact` reports the sections, documents, and applications reachable through
those used-by entries, one entry per route and use family. Each entry repeats
the role that led to it and carries `path`: the used-by entries between the
queried object and the entry, nearest first. A section reached through another
section is followed, so a variable used by a nested section reaches the document
that places it. A variable mapped into a data file reaches every application
whose selected version consumes that data file.

`summary` counts the used-by entries the walk reached and the distinct section,
document, and application versions it reached; `truncated` reports that a list
reached its 1,000-entry length and dropped a used-by entry. Application entries
are exempt from that bound, so a bounded answer names every application its
count states. `unknown` names a used-by entry whose own class the repository
does not state.

Every reverse relation is filtered to the owner version the mode selects, so a
row stored only by a superseded version is not attributed to the current one.
In `approved` mode an owner with no approved version keeps the newest stored
version, the same fallback every reference read applies.

### Starting from a data field

```bash
ccmlens-design object where-used --kind data_field --data-file Sample_Customer_Data Customer_Name --profile production --json
```

The sample database stores no data-file layout rows, so this example needs a
repository that does; against the sample, the command exits `7` with
`no layout row matches field`.

A source system reports a field, not a variable. `--kind data_field` resolves
the named data file's layout row and reports the impact of the variable it maps,
with the field's layout path as the location. `datafile describe <file>` with
`--field` lists the candidate rows so a repeated tag can be narrowed first. The
sample fixture's data file carries no layout rows, so a repository with data-file
layout rows is needed to exercise this form.

## Describe commands by family

Every typed describe command takes a name or, where supported, a numeric OI,
plus `--mode` where the family is versioned.

```bash
ccmlens-design app describe "<application>" --profile production --mode approved --json
ccmlens-design document describe "<document>" --profile production --mode approved --json
ccmlens-design page describe "<page>" --profile production --mode approved --json
ccmlens-design section describe "<section>" --profile production --mode approved --json
ccmlens-design paragraph describe "<paragraph>" --profile production --mode approved --json
ccmlens-design variable describe "<variable>" --profile production --mode approved --json
ccmlens-design rule describe "<rule-name-or-oi>" --profile production --mode approved --json
ccmlens-design librarycomponent describe "<component>" --profile production --mode approved --json
ccmlens-design function describe "<function>" --profile production --mode approved --json
ccmlens-design field describe "<field>" --profile production --mode approved --json
```

`variable search` answers at most `--limit` distinct variables, each named at the
version `--mode` selects, and reports `has_more` beside `matches`. That flag is
read from one variable beyond the page rather than inferred from a full page.
A variable that carries several versions costs one slot on the page. A `table`,
`csv`, or `markdown` page names the variables it printed on standard error and
says more remain.

Reusable and support object families include:

```bash
ccmlens-design stylesheet describe "<style-sheet>" --profile production --mode approved --json
ccmlens-design style describe "<style>" --profile production --mode approved --json
ccmlens-design cascadingstylesheet describe "<cascading-style-sheet>" --profile production --mode approved --json
ccmlens-design papertype describe "<paper-type>" --profile production --mode approved --json
ccmlens-design pagetemplate describe "<page-template>" --profile production --mode approved --json
ccmlens-design template describe "<template>" --profile production --mode approved --json
ccmlens-design messagetype describe "<message-type>" --profile production --mode approved --json
ccmlens-design metadata describe "<metadata>" --profile production --mode approved --json
ccmlens-design namedflow describe "<named-flow>" --profile production --mode approved --json
ccmlens-design language describe "<language>" --profile production --mode approved --json
ccmlens-design language describe --oi 1 --profile production --mode latest --json
ccmlens-design outputqueue describe "<queue>" --profile production --mode approved --json
ccmlens-design outputdevice describe "<device>" --profile production --mode approved --json
ccmlens-design datafile describe "<data-file>" --profile production --mode approved --json
ccmlens-design datafile describe "<data-file>" --profile production --mode approved --offset 100 --limit 100 --json
ccmlens-design inserter describe "<inserter>" --profile production --mode approved --json
ccmlens-design bannerpage describe "<banner-page>" --profile production --mode approved --json
ccmlens-design folder describe "<folder-name-or-path>" --profile production --mode approved --json
ccmlens-design namedcolor describe "<named-color>" --profile production --mode approved --json
ccmlens-design colorfamily describe "<color-family>" --profile production --mode approved --json
ccmlens-design font describe "<font-oi-name-or-face>" --profile production --mode approved --json
ccmlens-design fontface describe "<font-face>" --profile production --mode approved --json
ccmlens-design barcode describe "<barcode>" --profile production --mode approved --json
ccmlens-design searchkey describe "<search-key>" --profile production --mode approved --json
ccmlens-design designlayer describe "<design-layer>" --profile production --mode approved --json
ccmlens-design campaign describe "<campaign>" --profile production --mode approved --json
ccmlens-design containerlabel describe "<container-label>" --profile production --mode approved --json
ccmlens-design regional-settings describe "<locale>" --profile production --mode approved --json
```

The sample stores English at OI 1. A repository with a stored language row at
OI zero is addressed with `--oi 0`.

`folder describe` names each object whose version selected by `--mode` is held
by the folder. `contained_objects` carries one entry per selected object, with
`kind`, `table`, `oi`, and `name`, plus the selected `version` and
`display_version` for versioned kinds. The order is the kinds in `object_counts`
order, then object number within each kind. The list is bounded at 1,000
entries and `contained_objects_truncated` says selected objects were omitted;
`object_counts` and `contained_rows` remain unbounded.

`datafile describe` returns the layout one page at a time. `--limit` defaults to
100 items and `--offset` starts later in the same order, so a layout larger than
one page is read to the end by following `next_offset`. `item_count`,
`truncated`, and `next_offset` describe the page. Every layout item carries
`tag_name` beside `name`, because the tag is what the source feed sends.
`--field` lists only the rows one field reference names and pages over those
rows. A repeated tag lists every row it names.

An XML mapping can read an attribute of its tag instead of the text of the
element. Such an item carries `attribute_name`, and `attribute_index`, the
zero-based position the mapping stores. An item with an index and no name
stores a position its tag lists no attribute for. An item with neither reads
the text, or maps nothing.

Fourteen further families are read at one exact stored version, so their
commands take `--oi` and `--version` instead of a name and a mode:

```bash
ccmlens-design dictionary describe --oi <oi> --version <version> --profile production --json
ccmlens-design dlf-key describe --oi <oi> --version <version> --profile production --json
ccmlens-design empower-settings describe --oi <oi> --version <version> --profile production --json
ccmlens-design live-action describe --oi <oi> --version <version> --profile production --json
ccmlens-design live-toolbar describe --oi <oi> --version <version> --profile production --json
ccmlens-design live-settings describe --oi <oi> --version <version> --profile production --json
ccmlens-design live-theme describe --oi <oi> --version <version> --profile production --json
ccmlens-design live-interface describe --oi <oi> --version <version> --profile production --json
ccmlens-design approval-proc describe --oi <oi> --version <version> --profile production --json
ccmlens-design color-table describe --oi <oi> --version <version> --profile production --json
ccmlens-design connector describe --oi <oi> --version <version> --profile production --json
ccmlens-design recipient-profile describe --oi <oi> --version <version> --profile production --json
ccmlens-design resource-pack describe --oi <oi> --version <version> --profile production --json
ccmlens-design tag-set describe --oi <oi> --version <version> --profile production --json
```

Both inputs are required. These reads never select a version themselves, so the
output reports `mode: exact` and the requested `(OI, VERSION)`; an identity that
is not stored is `not_found` (exit 7), not a neighbouring version. Aliases:
`dlfkey`, `empowersettings`, `liveaction`, `livetoolbar`, `livesettings`,
`livetheme`, `liveinterface`, `approvalproc`, `colortable`,
`recipientprofile`, `resourcepack`, `tagset`.

Each exact-version description reports `object`, the stored columns as
`details.properties`, and every owned child array the typed read loaded as
`details.owned_rows`, with each row keeping its stored columns in `SEQ_NUM`
order. Opaque `CONTENT` is reported as `has_content` and `content_bytes`, never
as a text reading. An owned array this build does not read is reported as
`details.unsupported_owned` with the reason, so it never
reads as an array the owner does not store.

`metadata describe` reports applied-value owners at their exact table, OI, and
version. `variable describe` uses the same identities for metadata
value-variable where-used entries.

A font has no name of its own. `FONT` carries `FACENAME`, `POINTSIZE2X`, `BOLD`,
and `ITALIC` and no `NAME` column, so every command names a font by one label,
rendered from those four columns. `font describe`
accepts that name, an OI, or a bare face name; a face names a family rather than
an object, so it resolves to the lowest OI carrying it.

`barcode describe` exposes barcode, Data Matrix, PDF417, QR, HRI, BCOCA,
bar/space-size, font-reference, and ordered build-part values when the
repository columns are populated. `campaign describe` exposes relational
targeting, scheduling, tracking, priority, date, sort, rule, and message values.
`variable describe` exposes formula, compute, reset, and other DXF-aligned
variable details, while page-frame rows under `page describe` include raw enum
codes plus labels for flow, footnote, relative placement, orientation, and
multiple-message behavior.

`regional-settings describe` (alias `regionalsettings`) describes one stored
locale by name or OI in the requested mode. It reports the stored locale columns
and nothing derived from them: the language reference is an OI, format and
position values are the stored codes, and a column the repository leaves NULL is
absent from the output instead of replaced by an operating-system default.
`REGIONAL_SETTINGS` is a discoverable standalone family, so
`object describe --kind regional_settings` dispatches to this same read.

`stylesheet` describes ordinary `STYLE_SHEET` objects and includes structured
`STYLE_USE` style/font details. `style` describes reusable `STYLES` objects,
their paragraph or text scope, next-style reference, and the stylesheets that use
them. `cascadingstylesheet` (alias `cascading-style-sheet`) describes distinct
`CASCADING_STYLE` objects, including storage and insertion semantics and stored
CSS text.

DXF-style aliases are accepted for several families, including
`library-component`, `usage-rule`, `style-sheet`, `paper-type`,
`cascading-style-sheet`, `page-template`, `message-type`, `named-flow`,
`message-template`, `banner-page`, `output-device`, `bin-content`, `metadata`,
`named-color`, `color-family`, `font-face`, `search-key`, `design-layer`, and
`container-label`.

### What a document references

```bash
ccmlens-design document describe "Welcome_Letter" --profile production \
  --mode approved --references --json
```

`--references` adds the objects one document uses: its variables, rules,
functions, data files, and the data-file layout rows behind those variables.
Each entry carries the role `app content-tree` publishes for the same edge and
the document path that reaches it. Roles include `document_rule`,
`section_usage_rule`, `paragraph_usage_rule`, `variable_use`,
`content_variable_use`, `data_file_variable_reference`, and
`data_file_layout_variable`. `data_field` entries name the data file, record,
and sequence of the layout row that maps the variable.

Only the document's own hierarchy and its direct components are read. Use
`object where-used` for the transitive closure.

`paragraph describe`, `pagetemplate describe`, and `librarycomponent describe`
also expose `details.decoded_content`, and `page describe` exposes
`page.decoded_content`, for decoded
slices of proprietary `CONTENT` payloads, including ordered literal and variable
runs, block layout, links, and table cells where the frame decodes. Every
decoded payload reports its status, and anything not fully read remains explicit
as `partial` or `unknown` with a reason rather than being guessed.

### Details of a text run

Beside its wording, font and colour, a run in `text_runs`, and in the runs of a
text component or a table cell, can carry these members. Each is absent when it
does not apply.

- `script`: `superscript` or `subscript` for a run above or below the line
- `usage_rule_index`, `usage_rule_oi` and `current_usage_rule_oi`: the rule
  that decides whether this part of the paragraph is shown. The index is the
  rule's zero-based place in the text's own list of rules: `body_rule_ois` of a
  paragraph, `usage_rule_ois` of a text component. The list of a table cell is
  not published. `usage_rule_oi` is the stored OI, the one the text holds in
  that place. It can be the OI of an earlier copy of the rule.
  `current_usage_rule_oi` is the rule the repository names for that place
  today, so look that one up. The describe commands resolve it. It is absent
  when the repository has no row for the place, for a member of a component
  group, and in `app report`, `content extract` and `content search`. All three
  are absent when only the rule of the block applies
- `link`: the hyperlink the run belongs to, with a `link_type` of `static` and
  an `external_destination`, `dynamic` and the `variable_oi` that holds the
  address, or `internal` and a `hyperlink_anchor_oi`
- `line_breaks_before`: the number of forced line breaks between the run and
  the run before it in the same block. Two in a row are a blank line
- `line_breaks_after`: the number of forced line breaks between the last run of
  a block and the end of the block
- `page_breaks_before` and `page_breaks_after`: the number of page breaks in the
  same places. In a table cell, Exstream prints the text behind one in a new
  line. How it prints elsewhere was not observed
- `tabs_before`: the tabs between the run and the run or break before it,
  with their `count`, the `width` from the first of them on the run's line to
  the run, and its `unit`. The width is the one the stored layout has, and is
  absent for a run without a stored position
- `tabs_after`: the `count` of the tabs after the run that no run follows,
  because a line or page break or the end of the block does
- `format`: the format set on this one use of a variable, which replaces the
  format of the variable: `format_type_code`, `format_type`, `format_string`
  for a custom format, and `digits`
- `details_status` and `details_reason`: `unknown`, and why, when the details
  of the text could not be read

A control that names a rule, a link or a format outside its list does that. The
runs of that text then keep their wording, font and colour, and each carries
the status and no other detail, because a run without its rule or its link
would read as one that has none.

A block without runs has no run to carry its breaks and tabs. The entry of the
block in `text_blocks` or `blocks` then carries them as `line_breaks`,
`page_breaks` and `tabs`.

```json
{"kind": "literal", "stored_text": ", with delivery", "usage_rule_index": 0, "usage_rule_oi": 500, "current_usage_rule_oi": 731}
{"kind": "literal", "stored_text": "2", "script": "superscript", "line_breaks_after": 1}
{"kind": "variable", "variable_oi": 12, "tabs_before": {"count": 1, "width": 600, "unit": "lu"}, "format": {"format_type_code": 0, "format_type": "custom", "format_string": "## ## ##", "digits": 2}}
```

## Output configuration

```bash
ccmlens-design outputqueue configuration "<queue-name-or-oi>" --profile production --mode approved --json
ccmlens-design outputdevice configuration "<device-name-or-oi>" --profile production --mode approved --json
ccmlens-design outputqueue configuration "<queue-name-or-oi>" --profile production --mode approved --fail-on incomplete --json
ccmlens-design contract show output.configuration
```

These read-only commands emit the `output.configuration` envelope. A queue read follows its stored printer and report-file references in
the requested repository mode. A device read inspects only the device. Neither traverses an application.

Numeric facts distinguish `state: missing`, `null`, `malformed`, and `value`.
`stored` preserves non-NULL scalar spelling; `value` is its signed 32-bit
integer, and `effective` is the integer after this command's read rules, and is null when
they yield none. Missing columns do not
receive SQL-NULL defaults. Text retains NULL, empty strings, and whitespace.

`findings` identifies unresolved values and references. Unknown codes remain
raw. `support` is `supported`, and `complete` is false only when this read left
a value or reference unresolved. A column the selected repository does not
store is `missing` and unresolved; a stored SQL NULL or blank string is a known
fact. `unknowns` names what this input leaves unread and stays blank when
nothing does.

`--fail-on findings` exits `5` after writing the report when findings exist.
`--fail-on incomplete` exits `5` when this read left a value or reference
unresolved. With no gate, inspection exits `0` even when findings exist.
Absent selected objects exit `7`; backend failures do not become absence.

## Notable flags

| Flag | Applies to | Note |
| --- | --- | --- |
| `--config <path>` | all | Work against a one-off config without touching the user's own. |
| `--profile <name>` | data commands | Selects the configured connection profile. |
| `--json` | all | Shortcut for `--output json`. |
| `--output <format>` | all | `table`, `json`, `csv`, `markdown`; `html` only on `app diff` and `app state`. |
| `--timeout <duration>` | all | Default 30s. Raise it for heavy commands on large applications. |
| `--mode <mode>` | version-selecting commands | `latest`, `approved`; application commands also take `version:<N>`. |
| `--left-mode`, `--right-mode`, `--left-version`, `--right-version` | `app diff` | Select the two compared states. |
| `--right-profile <profile>` | `app diff` | Compare against an application in a second configured profile. |
| `--right-state <path>` | `app diff` | Compare against a stored design-state document. Requires `--lineage` and `--population`. |
| `--lineage <word>` | `app diff` | `same-lineage` or `unrelated-lineage`; required with `--right-state`. |
| `--population <word>` | `app diff` | `same-population` or `intersecting-populations`; required with `--right-state`. |
| `--depth <word>` | `app state`, `app diff` | `standard` or `detailed`. |
| `--compact` | `app state` | One-line JSON. |
| `--document <name-or-oi>` | `app state` | Repeat to scope the state to named documents. |
| `--references` | `document describe` | Adds the document's referenced variables, rules, functions, data files, and fields. |
| `--max-depth <n>` | `app content-tree` | Default 1. |
| `--diagnostics` | `app content-tree` | Writes timing and query statistics as JSON to standard error. |
| `--include-raw` | `variable describe` | Adds raw repository columns. |
| `--kind <kind>` | `db assets` | Restrict to `original-image` or `libcomp-thumbnail`. |
| `--out <path>` | `app report`, `db assets extract` | Output destination; extraction requires a new path. |
| `--fail-on-change` | `app diff` | Exit `5` on object or subject differences or nothing comparable. |

## Exit codes and failures

| Code | Meaning | `category` |
| --- | --- | --- |
| `0` | Success, including `--help` and a gate that did not match. | |
| `1` | Unexpected internal failure. | `internal` |
| `2` | Invalid command, arguments, flags, or configuration. | `usage` |
| `3` | Database, driver, query, or other operational failure. | `operational` |
| `4` | Timeout or cancellation. | `timeout` |
| `5` | A `--fail-on` or `--fail-on-change` gate matched the result. | `gate` |
| `7` | The requested design object was absent from the selected version scope. | `not_found` |

Exit `5` is a verdict, not a failure. Exit `7` means the
repository was read; operational read failures remain exit `3`.

Errors and advisories go to standard error. A failed JSON command writes
nothing to standard output and writes one compact error document as the last
line of standard error, with `kind: "error"` and the same envelope. See
[json-contract.md](../json-contract.md) for its fields.
