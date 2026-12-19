# JSON Output Contract

The design CLI's JSON output is intended for agents and automation as well as
human inspection. This document defines the compatibility rules for the stable
repository-inspection surfaces. The shapes themselves are published as JSON
Schema, and that is the artifact to build against.

```bash
ccmlens-design contract list
```

That lists every kind the binary in front of you writes: the payload kinds
carried under the envelope's `data`, and the shared design documents described
in [Command results and design documents](#command-results-and-design-documents).
`contract show <kind>` prints the schema of any listed kind. Each row names the
schema file it is committed at: `schemas/design-cli` holds the command-result
documents, `schemas/design-state` and `schemas/design-state-diff` hold the
design documents, and `schemas/index.json` indexes them all.

## Command-result envelope

Every JSON command result is one document with these top-level fields:

| Field | Meaning |
| --- | --- |
| `schema_version` | Integer version of the JSON envelope and command-payload contract. |
| `kind` | Names the shape carried under `data`. |
| `generator` | CLI `version`, full `commit`, `built_at`, Go version, OS, architecture, and compiled `drivers`. |
| `data` | The command-specific payload described below. It may be an object or an array. |

The CLI version follows Semantic Versioning. `schema_version` changes only when
the JSON contract breaks; compatible additive fields do not increment it. Use
`generator.drivers` instead of assuming that every platform contains ODBC.

### Command results and design documents

Command results are always enveloped; design documents (`design_state` and
`design_state_diff`, from `app state`, `app diff` in every form, and the package
CLI's `state`/`diff`) are never enveloped and carry their own `schema_version`
and `kind`.

The design state is specified in
[design-state-contract.md](design-state-contract.md) and published as
`schemas/design-state/v1/design-state.json`; the diff is published as
`schemas/design-state-diff/v2/design-state-diff.json`. Both CLIs emit the same
documents, so either CLI can read a stored state or diff produced by the other.

### `kind`

`kind` is the routing member. A document read from a pipe, a file, or a queue
was not necessarily produced by whoever is reading it, so the shape of `data`
has to be discoverable from the document rather than from the invocation that
made it.

A kind names a shape, not a command. Several commands share one deliberately:
the describe-only object families return the same typed payload shape, so the
describe commands publish a few shared schemas rather than one copy per command.
Branch on the kind, not on the command you ran.

Every kind has a schema under `schemas/design-cli/v2/<kind>.json`, and that
schema pins both `kind` and `schema_version` as constants, so a validator can
route as well as check.

## Value-bearing decoder fields

The current `schema_version` is 2. A value-bearing decoder field is one
`<name>` object with `value`, `status`, and optional `reason` members.

The nested `value` member is pointer-backed in the Go model, so decoded `false`,
`0`, and empty-string values remain present rather than being confused with
absence.

A decoded carrier has `status` set to `decoded` and a value.

An unknown carrier has `status` set to `unknown` and the decoder's original
reason. It usually has no `value`, but it may carry a partial one: where the
decoder read part of a structure before it stopped, it keeps what it established
rather than discarding it. A partially read table is the case to know about: the
cells decoded before the stop are retained under an `unknown` carrier.

So `status` gates how a `value` may be used, and the presence of `value` does not
imply `decoded`. Read the status first: treat a value under `unknown` as
recovered fragments that the decoder could not complete, never as the whole of
the field.

Status and reason fields that describe a verdict without a value carrier remain
plain fields, because wrapping them would invent a value or a reason that the
source does not carry.



## Published schemas

The schemas are JSON Schema 2020-12 documents, one for each payload kind the
CLI writes. They describe the shapes the CLI emits and are the artifact to
build against.

Three properties matter when you build against them.

**They are open.** No object sets `"additionalProperties": false`. The
compatibility policy below permits additive fields in a minor release and
requires consumers to ignore what they do not recognize, so a closed schema
would make a conforming newer document fail against an older schema. Validate
with a schema that allows unknown members, and do not treat an unexpected field
as an error.

**A required member may still be null.** Required means the member is always
present, not that it always has a value. Required collections and pointers are
typed to admit `null`, because the CLI legitimately writes it. See
[Missing values and collections](#missing-values-and-collections).

**`raw` is exempt.** The schema describes `raw` because it is emitted, not
because its contents are stable. See
[Decoded CONTENT `raw` members](#decoded-content-raw-members).

`contract show` generates from the running binary, so it answers for the build
you have. The committed files answer for the source tree you have. Prefer
`contract show` when the two could differ.

## Compatibility policy

- Existing field names and meanings are stable within a major CLI version.
- New optional fields may be added in a minor release. Consumers should ignore
  fields they do not recognize.
- Removing or renaming a field, changing its JSON type, or changing the meaning
  of an existing value requires a major-version change or an explicitly
  documented migration period.
- Commands return one enveloped JSON document. Diagnostics and repository-version
  advisories go to stderr, so stdout remains decodable JSON.
- Identifiers such as `oi`, `version`, counts, sequence numbers, and booleans
  retain their JSON scalar types. Repository values whose source type varies
  between schema generations may be represented as strings in `columns` or
  property maps.

### Capability prose

`capabilities` uses envelope version 2. Public bounds and coverage use domain
terms and describe what the CLI does and refuses. Human prose is not an
allowlist: compare structured fields for scheduling, not narrative bytes.

## Decoded CONTENT `raw` members

Several decoded CONTENT carriers expose an optional `raw` object. `raw` groups
stored members whose position in the record is established but whose meaning is
not: no stored label or field name is known for them. It has the shape
`{"words": [{"label": "...", "value": N}], "lists": [{"label": "...",
"values": [N, ...]}]}`. `label` names the member's position in its record
("field 1", "slot 1", ...) and is omitted when the order of the member is
established but its individual position is not.

`raw` is explicitly exempt from the compatibility policy above. Its member
names, offsets, and membership may change without a major version as decoding
evolves. Consumers must not branch on `raw` content, compare it across CLI
versions, or treat its offset labels as durable identifiers. When a member of
`raw` gains an established name, it is promoted to a named field alongside `raw`
rather than renamed in place; that promotion is an additive change, not a
breaking one.

## Enumerations

A repository value that names one of a fixed set of choices is reported as a
`*_code` field carrying the stored value as a string, and a label beside it.
**Branch on the code.** The label is advisory: it is a name this CLI has for that
code, and a code the CLI has no name for reports the code with no label rather
than a guess.

A catalog bit departs from that in one direction. Its `*_code` twin carries the
published `true`/`false` rather than the stored code, because that is the value
the bit publishes. A consumer that accepts either spelling must treat `0` and
`false` as one state and `1`, `-1`, and `true` as the other.

Where the same enumeration is also carried by the package CLI, both report the
same label for the same code. Variable settings are the case that exists today:
`data_type`, `calc_method`, and `compute_time` are one enumeration each, stored
as columns here and as record ordinals in a `.pub`, and owned once so the two
readings cannot disagree.

Those labels follow Designer's vocabulary where the DXF and Designer name a
value differently.
The DXF writes `document`, `subaccount`, and `complete` for the compute times
Designer shows as Customer, All sections, and Completion; both CLIs report
`customer`, `all-sections`, and `completion`. A consumer joining CLI output
against a raw DXF export must translate those three, or join on the code.
`data-aggregration` is the DTD's spelling of a value the same export writes as
`data-aggregation`.

`compute_time` and `post_sort` are the same enumeration, so the same code means
the same thing in both, even though Designer offers a shorter list of choices
for the post-sort one.

## Boolean spelling

A column the catalog declares as a bit is a logical boolean, so the CLI publishes
`true` or `false` for it on every backend: SQLite, Access, and SQL Server. The
published value is the **string** `"true"` or `"false"`, not a JSON boolean.
The schemas type these fields `string`, and a JSON boolean would change the type
of every bit field in every document. Some
objects do carry a real JSON boolean beside them, because that field is the
model's effective result rather than the stored code; a consumer must check the
schema of the field it reads instead of assuming one form.

Only the catalog decides which columns are bits, and the spelling is one
decision in the read model, not a per-backend formatting choice: a document
stored in a converted copy and the same document read natively carry the same
bytes for that field. No read carries a list of bit column names to decide how
one renders, so an Integer column beside bit neighbours keeps its own `0`/`1`
code.

The stored codes behind a bit differ by backend, and none of them reach the
published document. `db rows` is the exception, because it publishes stored
cells rather than the read view.

A NULL bit stays absent, like any other absent optional field; it is not
published as `false`. An ordinary integer column that happens to hold `0` or `1`
keeps its own code, so `max_pages` and a bit column in the same document are
spelled differently on purpose.

A `*_code` field that mirrors a bit follows the same spelling, because it is the
same read.

## Timestamp spelling

A repository date column carries a zone-free wall clock: the digits are the
value and no zone suffix is published with them. The same wall clock is spelled
two ways, so a consumer comparing a timestamp from two commands must compare the
digits and allow for the separator.

| Separator | Reads | Example |
| --- | --- | --- |
| `T`, no suffix | `app describe`, `app content-tree`, `app graph`, `app versions`, `object versions`, `db applications`, `document describe`, and the paragraph entries of `section describe` | `"2025-11-18T13:22:39"` |
| space, whole seconds | the `lifecycle` block of `page describe`, `section describe`, and `librarycomponent describe`, and the design-state document's `objects[].last_edit` | `"2025-11-18 13:22:39"` |

Both spellings can appear in one document.

## Missing values and collections

Required structural fields are emitted even when their value is zero, empty, or
unavailable. Optional fields use `omitempty` and are normally absent rather than
`null`. Consumers must distinguish an absent optional field from a present zero
value.

An omitted optional code means the repository states no value for it, never that
the value is zero. Zero is itself a meaningful code for several enumerations, so
substituting it would invent a fact the repository does not state. Where a
matching label field exists, the label is still emitted and reads `unknown`,
which keeps the absence visible in table output as well as in JSON. The
lightweight identities from `object list` and `object search` are the case to
know: a family that carries `VERSION` or `VERSION_STATUS` always reports
`display_version` and `status_label`, but a row whose column holds no value
omits `version` or `status` and labels it `unknown`. Some repository copies
converted from Access leave those declared-integer columns empty.

The `object` ref of a `describe` or `where-used` answer follows the same rule: a
named flow row that stores no `VERSION_STATUS` code publishes
`status_label: unknown` and omits `status`. A reference entry that names an
object follows it too, which is where `app content-tree`'s
`referenced_named_flows` entries and the `status` property of the resource
inventory an `app state` document carries get their label. A reference to any
other kind publishes no label when its projection holds no code: a reference
reads a projection, so an omitted column shows no approval state rather than an
unrecorded one.

A decoded CONTENT payload may carry an `accessibility` object holding the
object's tagged-PDF metadata. Its enum fields follow the same convention as the
relational commands: a `*_code` field always carries the repository value as a
string, and the label beside it is advisory and omitted when the value is not
one this CLI has a name for. Consumers that branch on accessibility must branch
on the code. An absent `accessibility` object means the object's class cannot
carry the metadata, which is not the same as every field being at its default.

A decoded CONTENT payload reports `status` and, when it is not `decoded`, a
`rejection_reason`. Those describe whether the payload's *body* was decoded, a
table's cells, a paragraph's text runs, a group's members. They do not describe
`ref_id` and `reference_name`, which come from the object's own header and may be
present on a payload whose body was not decoded. Consumers must not infer the
absence of identity from a non-`decoded` status, or a decoded body from the
presence of identity.

CONTENT component fields come from the sequential reader. Each value-bearing
field uses its own reported envelope, so its `status` and `reason` gate the
nested `value` rather than relying on a sibling flat field.

Required collection fields are collection-valued when populated. Depending on
how a result was constructed, an empty required collection may encode as `null`
rather than `[]`; consumers should treat both as an empty collection. Optional
empty collections are omitted. Object-specific detail blocks such as `details`,
`page`, `variable`, and `output_queue` are omitted when they do not apply.

A reported envelope's `value` is an optional pointer to the decoded value, so a
decoder that established an empty collection writes `"value": null` and keeps the
member, because the absence of the member means the decoder established nothing.
The published schemas admit the `null` for every optional pointer to a collection
or map, so a validating consumer accepts it.

## Ordering

JSON object member order has no semantic meaning. Consumers must address fields
by name. Arrays preserve repository or command ordering where it is meaningful,
for example sequence-bearing relationships and application hierarchy. Unless a
field carries an explicit ordering value such as `seq`, array order is not part
of the compatibility contract. Consumers should use identity fields such as
`oi`, `name`, `kind`, and `table` instead of relying on an item's position.

The `app content-tree` top-level `referenced_*` inventories are emitted in
ascending OI order, then version, then reference merge key to break ties.

Support-object `details.references` entries from scalar reference columns are
emitted in ascending source-column name order. The reference configuration is a
map with no declaration order; sorting makes the output deterministic.
Derived references and sequence-bearing relationship arrays retain their
own order.

The reverse application lists, the `used_by` array of `document describe` and the
`included_by_applications` array of `app describe`, `app graph`, and `app
content-tree`, are ordered one way on every backend: application name compared as
bytes, then application version, then application OI, then the relation row's
own `seq`. The name comparison is Go's byte comparison of the stored text: at the
first position where two names differ, the name carrying the larger byte sorts
later. So `Zebra` precedes `alpha`, `A10` precedes `A2`, `Zebra` precedes
`Äpple` because `0x5A` is below `0xC3`, and `AÄ` precedes `B` because `0x41` is
below `0x42`. Two names that both begin with a non-ASCII byte are ordered by the
byte they first differ on there too, and where one name is the whole of the other
the shorter one comes first. No SQL engine supplies that comparison on every
backend, so the adapters order the owner read by keys every engine compares
identically, and the shared model puts the list into the published order for
every backend. A consumer that needs locale collation order has to sort the
array.

## Stable `data` shapes

This table is commentary on the surfaces that most need explaining, not the full
inventory. The schemas are the inventory: `contract list` names every kind, and
each kind's schema describes every member of it. Where this table and a schema
disagree, the schema is right, because it is generated from the code and this is
not.

The set of commands is read-only. Every published result is a read projection of
stored repository or package data.

| Command | Required fields under `data` | Notes |
| --- | --- | --- |
| `capabilities` | `cli`, `contracts`, `operations`, `format_coverage` | Needs no profile. Separates the validated repository version from other versions that may still be readable. |
| `db inspect` | `driver`, `supported_repository_version`, `version_status`, `core_tables`, `system_rows` | `schema`, detected `repository_version`, `versions`, `findings`, and `version_warning` are conditional. |
| `db assets` | `driver`, `tables` | Each table reports whether the standalone asset table exists, exact `(kind, oi, version)` rows, raw byte metadata, standard image metadata status, and duplicate-hash summary. |
| `db assets extract` | `asset`, `output_path`, `bytes_written` | Writes the exact selected bytes to a required new output path and returns the same asset metadata after publication. |
| `db rows` | `catalog_version`, `schema_hash`, `backend`, `table`, `primary_key`, `selector`, `consistency`, `lossless`, `columns`, `rows`, `page` | One bounded typed stored page. Ordered cells distinguish value, NULL, redacted, and `CONTENT`-excluded. Byte, Int16, and Int32 cells use JSON integers. Key-file and continuation keys retain canonical decimal strings. `page.next_after_key` is a validated continuation bound to the target, selector, catalog, sensitivity, and bounds, not SQL. |
| `db coverage` | `driver`, `object_tables`, `relation_tables` | Each table entry always has `kind`, `table`, `exists`, `rows`, `columns`, and `population`; relation `evidence` is conditional. |
| `object kinds` | array | Each entry has `kind`, `table`, `classification`, `evidence`, and `describe_command`. Only standalone kinds are present; `page` and `paragraph` are distinct entries sharing `MESSAGE`. |
| `object list` | `kind`, `mode`, `offset`, `limit`, `has_more`, `objects` | `offset` and `limit` echo the request and `has_more` is determined from one row beyond the page. Every summary has `kind`, `name`, `oi`, and `describe_command`. `version`, `display_version`, `status`, and `status_label` are present when applicable to that explicit registry family. |
| `object search` | `term`, `mode`, `offset`, `limit`, `has_more`, `objects` | `kind` is present when `--kind` was supplied. Summaries have the same shape as `object list`; results are bounded by `--limit`. |
| `variable search` | `query`, `mode`, `has_more`, `matches` | Each match is one variable named at the version `--mode` selects, so `--limit` bounds distinct variables and not their version rows. `has_more` is determined from one variable beyond the page. |
| `object describe` | typed command payload | It is a dispatcher only: its JSON is exactly the typed extractor payload for the selected standalone kind. |
| `object versions` | array | One entry per stored version of every identity the argument selects, ordered by `oi` and then oldest stored `VERSION`, with no mode filter applied. A `NAME` selects identities, so an object renamed between versions keeps the versions stored under its earlier name and each entry carries the `name` that version was stored with. Each entry has the `app versions` header plus `kind`. |
| `object where-used` | `kind`, `table`, `mode`, `object`, `summary` | `direct`, `impact` and `unknown` are omitted when empty. `summary.direct` counts the distinct used-by entries the walk reached, so it can exceed the length of the printed `direct` list when that list stops at the 1,000-entry bound; `summary.truncated` says when a list stopped there, and the section, document, and application counts stay complete. |
| object `describe` | `kind`, `table`, `mode`, `object` | The applicable typed detail block and reverse-usage collections are conditional. Application and document describe commands use their own typed roots. |
| `app graph` | `application`, `mode`, `summary`, `documents`, `output_queues`, `data_files`, `variables` | Optional reference families are omitted when empty; summary counters remain scalar numbers. |
| `app content-tree` | `application`, `mode`, `max_depth`, `summary`, `documents` | Optional reference families are omitted when empty. `max_depth` is the traversal bound used for the result. |
| `app report` | `application`, `mode`, `nodes`, `text_items`, `inventories`, `accounting` | The `text_items` list carries every decoded text fragment once. `composed_text` is conditional: one entry per object that composes wording, naming the drawing order of that composition by `order`, a list of `text_items` entry numbers, or `order_reason` when this build could not establish it. |

`content search`, `content extract`, and `app report` report wording through one
shared decoded-fragment type, so a fragment names `text_occurrence` when this
build determines which text body of its owner holds the wording: `0` for a paragraph
or a page text box, and the stored cell position for a table cell. A `content
search` match additionally names `match_run_index` and `match_run_kind`, the
zero-based decoded run the match begins in and whether that run is a `literal`
run or a `variable` run holding a variable's design-time text, and when one
literal run holds the whole span it carries `literal_locator` with
`text_occurrence`, `block_occurrence`, `literal_run`, `start_unit`, and
`unit_length`. Each of these members is optional and additive, and a missing one
means the fact it names is not established for that fragment rather than that the read
failed.

A repository-wide `content search` answer can also come from the stored source of
a function or a rule, which is a column and not a decoded payload:
`location.owner_kind` is `function` or `rule`, `location.function` or
`location.rule` names that object and the version the mode selected, and
`fragment.kind` is `source`. The run and locator members above are absent from
such a match because a stored body holds no runs, and `summary.owners` gains
`functions` and `rules`, the counts of code objects the search read at that
version. Both are additive, and only a search that opened the two tables writes
them: a repository-wide answer carries both, a `--variable` answer carries
neither. The published schema declares both optional.

Nested identity objects consistently use `oi` and, where available, `name`,
`version`, `display_version`, `role`, `dxf_element`, and lifecycle fields. A
consumer should use `oi` plus the relevant object kind as its durable identity;
names are descriptive and may not be unique.

## Exit codes and failures

A JSON payload on standard output means the command succeeded. That is a
guarantee, not a convention: a failed command writes nothing to standard output,
so a caller may pipe it straight into a decoder. Errors and advisories go to
standard error.

The process exit-code contract is:

| Code | Meaning | `category` |
| --- | --- | --- |
| `0` | Success, including `--help`. | |
| `1` | Unexpected internal failure. | `internal` |
| `2` | Invalid command, arguments, flags, or configuration. | `usage` |
| `3` | Database, driver, query, or other operational failure. | `operational` |
| `4` | Timeout or cancellation. | `timeout` |
| `5` | A `--fail-on` or `--fail-on-change` gate matched the result the command produced. | `gate` |
| `7` | The requested design object was absent from the selected version scope. | `not_found` |

Exit `5` is a verdict, not a failure. Exit `7` means the repository was read;
operational read failures remain exit `3`. The payload is valid and complete; a
caller that treats every non-zero exit as "no usable output" would throw away a
result it asked for, which is why the code is distinct from failure codes.

Unsupported Exstream repository versions remain advisory: a command that
otherwise succeeds returns `0` and writes the compatibility warning to stderr.

### The error document

When JSON output is selected, a failure writes a machine-readable document to
standard error, in the same envelope as a successful payload, with `kind` set to
`error`:

```json
{"schema_version":2,"kind":"error","generator":{"version":"1.0.0","commit":"...","built_at":"...","go":"...","os":"linux","arch":"amd64","drivers":["sqlite","sqlserver"]},"data":{"category":"usage","exit_code":2,"command":"object list","message":"unknown object kind \"nope\""}}
```

One envelope for both outcomes means one decoder handles both.

`data` carries `category`, `exit_code`, `message`, and `command`, the command
path without the binary name. `command` is omitted when the failure happened
before a command was resolved. `category` is derived from the exit code, so the
two can never disagree; branch on either. A `gate` category means the payload on
standard output is still valid. The exit code is repeated inside the document
because a caller reading a captured stream, a log line, or a queued message has
the document and not the process.

**Reading it.** The document is written on one line, and it is the last thing
written. Standard error also carries the logger's human diagnostics and any
repository-version advisory, so the rule is: on a non-zero exit, decode the last
line of standard error. An indented document interleaved among log records could
not be found again, which is why this one is compact even though payloads on
standard output are indented.

Choosing JSON changes the shape of a failure, not the stream it arrives on. A run
that did not ask for JSON gets a plain message.

The error document has its own published schema, listed by `contract list`
alongside every other kind.
