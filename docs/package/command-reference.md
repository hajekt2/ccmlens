# ccmlens-package command reference

## Purpose

The CLI reads an OpenText Exstream `.pub` package and produces either:

- a text report in the general layout of Exstream's exported package report
- a structured JSON representation of the same normalized package model

The `diff` command reads two packages and reports what changed between them, in
the same two formats, in Markdown for review, and as a self-contained HTML
review page.

It never modifies its input packages.

## Syntax

```text
ccmlens-package [options] <package.pub>
ccmlens-package diff [options] <left> <right>
ccmlens-package inspect [options] <package.pub>
ccmlens-package search [options] <term> <package.pub>
ccmlens-package state [options] <package.pub>
ccmlens-package capabilities [options]
ccmlens-package contract list
ccmlens-package contract show <kind>
```

A `diff` input is a `.pub` package, a JSON report this tool wrote, or a
design-state document written by either CLI; see
[Comparing stored JSON reports](#comparing-stored-json-reports) and
[Comparing against a design state](#comparing-against-a-design-state).
Options may appear before or after the paths. `diff`, `inspect`, `search`,
`state`, `capabilities`, and `contract` are the only subcommands; any other
first argument is treated as a `.pub` path.

## Options

- `--format text|json`: primary output format; default `text`
- `--json-mode standard|detailed`: omit detail, or include code, function
  arguments and argument metadata, and paragraph text with its formatting and
  styled runs
- `--type <object-type>`: include only an exact `object_type`; repeat to include
  more types
- `--compact`: emit JSON output on one line; JSON is indented by default
- `--out <path>`: write primary output to a file instead of standard output
- `--json-out <path>`: additionally write structured JSON
- `--version`: print the semantic version, source commit, and build timestamp
- `--help`: show usage

`state` accepts four options of its own; see [The design state](#the-design-state):

- `--depth standard|detailed`: how far to take the document, with the same
  meaning `--json-mode` has for a report
- `--format json|html`: the JSON document, or the self-contained description
  page
- `--compact`: emit the document on one line
- `--out <path>`: write the document to a file instead of standard output

`capabilities` accepts `--format text|json`, `--compact`, and an optional
`--generation <design-manager-version>`. It opens no package.

`search` accepts `--format`, `--type`, `--offset` (zero-based, default `0`),
`--limit` (positive, default `25`), `--compact`, `--out`, and `--json-out`. It
does not accept `--json-mode`, because search always reads the package at
detailed depth.

`diff` accepts the same options, plus its comparison options, and does not
accept `--version`:

- `--format text|json|markdown|html`: `diff` also takes `markdown`, which renders
  the review document described under
  [Per-object before and after](#per-object-before-and-after), and `html`, which
  renders the same review as one self-contained page
- `--json-mode standard|detailed`: comparison depth
- `--fail-on-change`: exit `3` when object or subject differences are found, or
  when nothing could be compared at all
- `--include-unchanged`: emit a finding for every unchanged object as well

The lineage and population judgements are required when a side is a design-state
document. Between two `.pub` files or stored reports, `--population` is fixed and
refused, and `--lineage` is optional. The inclusion flags apply to every
comparison:

- `--lineage same-lineage|unrelated-lineage`: whether an `oi` names the same
  object on both sides
- `--population same-population|intersecting-populations`: whether an object
  only one side holds is a difference
- `--include-not-comparable-fields`: list, per finding, every field that could
  not be compared and which document declared it
- `--include-out-of-population`: list the objects only one side holds when the
  two populations only intersect
- `--include-full-values`: carry both sides' whole lists beside a delta change
  in the JSON; the delta itself is always present

Output parent directories are created automatically with private permissions
where supported. The CLI refuses to overwrite an existing output, refuses an
output path that aliases an input package, and refuses `--out` and `--json-out`
paths that alias each other. Path aliases through existing symlinks and hard
links are detected. Two inputs may be the same file: comparing a package with
itself is a legitimate read-only request and reports no differences.

Before parsing, the CLI requires the structural `ExstreamPackageFile` marker in
the fixed package header. Empty, truncated, and unrelated files fail rather than
producing a plausible empty report.

`--type` applies to both text and JSON output and preserves the package's report
order. Repeated flags form a union:

```text
ccmlens-package SampleLetters.pub --format json \
  --type Variable --type Function
```

The value is the exact, case-sensitive `object_type` from the JSON contract.
Types containing spaces must be quoted by the shell, for example `--type "Page
Template"`. A valid type that is absent from a `.pub` produces a blank inventory;
a name that is not an object type, such as a misspelling or the wrong case, is
refused with exit `2` and the list of valid types. The filtered JSON summary
reports the selected `object_count` and `counts_by_type`; the overview is
unchanged.

## JSON contract

The shapes described here are also published as JSON Schema, and that is the
artifact to build against:

```bash
ccmlens-package contract list
ccmlens-package contract show package_report
```

`contract list` names every document this CLI writes; `contract show` prints one
schema. The schemas are JSON Schema 2020-12, generated from the Go types the
parser serializes rather than written by hand, so they cannot describe a shape
the code does not produce. The same documents are committed under
`schemas/package-cli` in the source tree.

`contract show` generates from the running binary, so it answers for the build
you have, while the committed files answer for the source tree you have. Prefer
`contract show` when the two could differ.

The schemas stay open to unknown properties on purpose. A minor release may add
optional fields, and a consumer must ignore what it does not recognize, so
validating with a schema that rejects unknown members would break on an upgrade
that broke nothing.

Each document has its own version line because the contracts change for
different reasons. The automation documents are `capabilities`, `package_report`,
`package_search`, `package_inspection`, `error`, `design_state`, and
`design_state_diff`; `contract list` is the complete inventory. Each names itself
in `kind`, so a stored file is identified rather than guessed at from the fields
that happen to be present.

`design_state` is the shared contract both CLIs emit, published under
`schemas/design-state` rather than under `schemas/package-cli`. `contract list`
names it beside the rest, because it is a document this build writes.

JSON uses two-space indentation by default. `--compact` emits JSON on one line,
with one trailing newline. Both forms decode to the same JSON value and use the
same `schema_version`.

The top-level JSON object of a package report contains:

- `schema_version`: currently `6`
- `kind`: always `package_report`
- `json_mode`: `standard` or `detailed`, the depth this report was produced at
- `tool_version`: the build that produced it
- `file`
- `sha256`: the digest of the package bytes the report describes
- `object_types`: the `--type` selection applied, absent when the report covers
  the whole package
- `overview`
- `format`: the container generation the package belongs to and what this build
  reads from it
- `summary`
- `warnings`: the compatibility warnings that applied, absent when there were
  none
- `unsupported_types`: the catalog types omitted, absent when there were none
- `objects`

The first seven exist so a stored report can be read years later by a build that
did not write it. A report that does not say what it is, how deep it goes, what
it covers, and which bytes it describes cannot be safely compared with anything,
which is why `diff` accepts only the current `schema_version` 6 reports.

`warnings` and `unsupported_types` carry the limits that applied while the report
was produced. They are the same facts the CLI writes to standard error, kept
with the report so that a comparison made from stored reports can still report
its own completeness.

### Overview

- `creation_date`
- `created_by`
- `design_manager_version`
- `application`
- `application_oi`
- `application_path`
- `application_revised`
- `application_version`
- `package_object_version`
- `package_as_of_date`

Unknown values are JSON `null`.

`application_oi` is the application's object id in the repository the package
was built from, rendered as a decimal string like every other overview value.
The header stores it as the local id it locates the application record by, and a
local id is a database OI, so it is what pairs a package's design-state subject
with a repository's on the contract's primary key rather than on a name.

Every overview field is read from declared structure: the fixed header, the
application record it points at, the application path block, and the catalog
header. Nothing in the overview is scored or inferred from surrounding text.

### Format

- `label`: the Exstream major.minor line, for example `16.06`
- `design_manager_version`: the value the package's own catalog carries
- `support`: `validated`, `decoded`, `partial`, or `unrecognized`
- `decoders`: what each decoder yields on this generation
- `note`: one sentence explaining the support level

`decoders` names one member per decoder: `inventory`, `variable_settings`,
`code`, `text_content`, `text_blocks`, and `file_info`, each `supported`,
`partial`, `unproven`, or `unsupported`.

This block exists because an absent field means different things on different
generations. A `Rule` with no `code` in a `1606070` package has no code; the same
object in an `806102` package might, and does not say so on its own.
`decoders.code` is what separates the two, and it travels inside the document
because a stored report outlives the run that could have explained it.

`unproven` is not a weaker `supported`. It means this build states no support
for the decoder on that generation, so neither success nor failure is
established.

`support` states how far this build's reading of a generation is checked, not
how complete the format is. Only `1606070` is
`validated`: every decoder is supported and report rows keep the package's own
section and row order. A generation whose decoders all read but which has no
full row-level check is `decoded`.

A version absent from the format table reports `unrecognized` with every
decoder `unproven`, rather than being inferred from its generation line.

### Summary

- `object_count`
- `counts_by_type`
- `variable_defaults`, present when the report contains `Variable` objects:
  - `variable_defaults_declared`: the sum of each bounded Variable record's
    declared default-entry count
  - `variable_defaults_decoded`: the number of default entries emitted in
    `variable_settings.defaults[]`
  - `variable_defaults_unavailable`: the sum of declared entries whose suffix
    could not be structurally decoded
  - `variable_defaults_unknown`: the number of Variable records whose default
    count could not be bounded, not the number of entries

For bounded Variable records, `declared = decoded + unavailable`. Unsupported
default layouts fail closed: their entries are omitted, the unavailable suffix
is counted, and the affected object declares `variable_settings.defaults` as
`not-decoded` with a reason.

### Objects

Every object contains:

- `object_type`
- `name`
- `oi`: the object's identity in the Design repository the package was built
  from
- `version`
- `last_edit_iso`
- `owner`: the Design Manager user name the object belongs to, not a parent
  object

Internal parser fields such as catalog offsets, type codes, and raw record
pointers are deliberately excluded. They are positions inside one file and mean
nothing outside this parser. Object versions are JSON numbers and can contain a
two-digit minor component, such as `1.02`. Objects that report no version, `Font`
among them, carry `null`.

Objects appear in the package's own order, and `last_edit_iso`
is empty for objects whose stored timestamp is zero.

### Identity and edges

`oi` is the object's Design repository identity, carried in the package catalog
row. It is the only key that survives a rename, and the only one that pairs an
object in a package with the object in a design database it was built from.

Three things about it are load-bearing:

- **It is unique per object type, not globally.** The repository numbers each
  class independently, so one `oi` regularly belongs to a `Message` and to a
  `Variable` at the same time. The identity is the pair `(object_type, oi)`.
- **It is meaningful only within one repository lineage.** A database and the
  packages built from it share a lineage. Two unrelated repositories number
  their objects independently, so an `oi` from one says nothing about the other.
- **It is not used for pairing by `diff`.** Two packages built from different
  repositories would pair by coincidence. See [Object pairing](#object-pairing).

`owner` is a Design Manager user name, not an object reference. Across packages
an `owner` value does not name an object the same package holds, so no
object-to-object owner edge is derived from it and none is published. A
package's catalog does not state which document a page belongs to, or which
section owns a message.

The edges that are published are the ones the records declare by OI, each
reported beside the name it resolves to:

- `file_info.mappings[].variable_oi`: the variable a datamap field fills, in
  mapping order.
- `text_runs[].variable_oi`: the variable an inline reference names, in body
  order.
- `text_runs[].font_oi`: the font object a run is drawn in, in body order.

Each is the same fact at two levels: the record stores the OI, and the name is
the catalog's answer for it. A font's name is rendered from its face, point size,
and style flags, by both CLIs alike, so the `font_oi` is what
actually identifies the object a run selects. The name is what a reader
recognizes; the OI is what pairs the reference with the same object read from
the design repository.

Each `Contents` record names its owning `Message`, `Page`, or `Page Template`
by type and OI. The report uses that link to attach wording and formatting to
the right object and does not publish it as a field of its own.

A record is a catalog object in its own right, so an owning `Message`, `Page`,
or `Page Template` can exist with no record naming it. Such an owner stores no
text box, so it reports no wording and no formatting,
and its `text` path is declared `not-stated`: the container holds nothing rather
than a paragraph with nothing in it. A record that is present and carries no
character stream is the other case, and it states the paragraph formatting it was
given, so it stays a known blank box.

The following boundaries require explicit treatment:

- **Containment.** No package parent, child, or ordering edge is published. The
  counted list on `Document`, `Message`, `Page`, and `Section` catalog rows is
  the package index item's jurisdiction metadata, not containment. Each
  twelve-byte entry contains an effective date value, an expiry date value, and
  a jurisdiction OI. The source of package containment remains unknown.
- **Page and Page Template text runs.** Their `Contents` payload is a packaged
  graphic wrapper, and its children are read as drawing objects, so direct text
  boxes and current packaged table cells project styled runs with the same
  `variable_oi` edge a Message's carry. A wrapper that stops at an unsupported
  outside-table structure reports no runs for the boxes after it and names that
  structure.

### Variable settings

`Variable` objects additionally carry four top-level settings, in every mode:

- `data_type`: `string`, `integer`, `boolean`, `float`, `date`, `currency`,
  `placeholder`, `tagged-text`, `unknown`, or `none`
- `calc_method`: how the variable gets its value, one of `constant`, `formula`,
  `counter`, `fileonly`, `system`, `crossref`, or `systemtable`
- `compute_time`: when the engine computes it, one of `as-needed`, `customer`,
  `all-sections`, `page`, `row`, `post-customer`, `initialize`, `completion`,
  `named-section`, `init-post-sort`, `do-not-compute`, or `data-aggregration`
- `post_sort`: when it computes during a post-sort processing run, from the same
  enumeration as `compute_time`

They also carry `variable_settings`, grouped with the same vocabulary as
`ccmlens-design variable describe`:

- `type`: `language_dependent`, `can_set_system_variable`, `multi_valued`,
  `array_type`, `array_max`, `array_reset`, `reset_name`, `is_cas_resource`,
  `show_to_users`
- `format`: `format_type`, `format_string`, `digits`, `leading_zero`,
  `thousands_symbol`, `decimal_symbol`, `zero_format`, `zero_string`,
  `negative_format`, `currency_symbol`, `use_locale_symbol`,
  `currency_after_number`, `currency_after_negative`,
  `currency_in_parentheses`, `use_legacy_behavior`, `convert_yen`
- `calculation`: `is_formula`, `compute_name`, `no_break`, `late_compose`,
  `trace_level`, `watch_level`, `uses_checksum_system_variables`
- `validation`: `type`, `action`, `validate_1`, `validate_2`, `function`
- `lookup`: `auto_lookup`, `type`, `action`, `sorted`
- `defaults`: decoded default entries where the current framing validates, each
  with `sequence`, `language_oi`, and verbatim `value`
- `defaults_declared`: the package record's declared default-entry count when
  that count is bounded
- `defaults_unavailable`: the suffix count that could not be structurally
  decoded, omitted when zero
- `placeholder`: `import_type`, `import_unique`, `import_has_vars`,
  `import_keep`, `dont_convert_html`
- `interactive`: `interview`, `live_selection`, `min_selections_allowed`,
  `max_selections_allowed`, `live_caption`, `default_entry_mask`,
  `exclude_data_sheet`, `custom_options`
- `privacy`: `mask_char`, `mask_all`

Every enum is a label, never a public ordinal. A code outside its stored table
omits that field's value and declares the field `not-decoded` with the reason
`the stored setting leaf has no decoded value`; independently decoded settings
stay available. Local ids for lookup variables, connectors, page-range
variables, and layouts remain internal. The validation function is the one
exception: its non-zero local id is a catalog `Function` reference and is
published as `function: {name, oi}`.

The stored file-only reference remains deliberately absent because its meaning
is not established. `calculation.late_compose`, `lookup.auto_lookup`, and
`validation.function` are published for Design Manager `1606070`, including
false boolean values and non-zero validation function references. When a supported-generation
Variable record fails structural validation, the report declares every
unavailable grouped leaf and top-level setting with its own reason;
independently decoded values and validated defaults remain available.

`defaults` preserves each decoded default entry in stored order where the
current reader validates the complete entry framing. The reader publishes its
`sequence`, `language_oi`, and verbatim `value`; one additional scalar in the
entry is consumed for structural validation but its semantic identity is not
established. Coverage remains partial for package collections whose entry
layouts this reader does not decode, and those entries remain absent rather
than guessed. `defaults_declared` is the count before decoding starts, while
`defaults_unavailable` is the undecoded suffix of that count. Neither field is
an entry list.

The package stores each enum as the ordinal of the matching enumeration in the
stored DTD, and a code the enumeration does not cover reports nothing rather
than a guess. Both CLIs report the operator's vocabulary for the values the
enumeration names twice.

`calc_method` identifies a formula variable. `formula` and the presence of
`code` coincide for the stored records, so it is the reliable check rather
than checking whether a body happens to be present.

`compute_time` answers when that formula runs: `as-needed` is the default,
computed when something reads the value, while `customer`, `page`,
`post-customer`, and `completion` tie the computation to the end of that unit of
work, `initialize` runs it once at startup, `named-section` runs it at a section
the design names, and `do-not-compute` disables it.

`post_sort` answers the same question for a post-sort processing run, which
applications using output sorting and bundling perform after the main run. It is
the same enumeration, but Designer offers a shorter list of choices for it, and
the stored compute-time rule excludes `customer`, `all-sections`, and
`named-section`, the three that describe a boundary a post-sort run does not
have. A variable commonly carries `do-not-compute` here while computing normally
in the main run. `post_sort` is read differently from the other three and can be
absent where they are present. The reader locates it after the counted
page-range list and validates it against the mode-specific boundary before the
first block header. A malformed record or unresolved block run omits `post_sort`
and declares `variable_settings.calculation.post_sort` unavailable on the
accepted generation.

A `Variable` in a package whose Design Manager version is not the validated
baseline reports these three members as `not-decoded` with a generation reason in
the package report and design state. The field region is not self-describing
across generations, so an unvalidated position is not mapped to whatever word
happens to occupy it.

The validation function reference carries the resolved catalog `Function` name
and its OI. If a non-zero local id has no matching `Function` row, the package
keeps the OI in the report and declares `variable_settings.validation.function`
`not-decoded` on that object instead of publishing an unresolved edge.

### Identity and reference edges

The report carries the object's identity and the two reference edges the
records declare by OI:

- `oi` on every object, in every mode
- `variable_oi` on every `file_info.mappings` entry that names a variable, in
  every mode
- `variable_oi` on every `variable` entry of `text_runs`, in detailed mode
- `font_oi` on every entry of `text_runs`, in detailed mode

`diff` does not compare `oi`, because an OI is meaningful only within one
repository lineage, and comparing it would report every object of a package
built from a different repository as changed. `file_info` and `text_runs` are
compared as whole values, so the two `variable_oi` members and `font_oi` are part
of what `diff` compares. A stored report of an earlier `schema_version` does not
carry them, and read back it would differ from a freshly parsed package on every
`File` and every `Message` that references a variable. `diff` therefore refuses
such a report with a message telling you to regenerate it.

### Variable settings members

These `variable_settings` members are optional:

- `variable_settings.calculation.late_compose`, as `"false"` or `"true"` from the
  stored zero test
- `variable_settings.lookup.auto_lookup`, as `"false"` or `"true"` from the
  stored zero test
- `variable_settings.validation.function`, as `{ "name": ..., "oi": ... }` when
  its non-zero catalog `Function` reference resolves
- `availability` on a variable object when the generation or the record does not
  establish one of those members

This reader reads these positions for Design Manager `1606070` only. Older generations
declare all three members `not-decoded` with a reason, and malformed records or
unresolved non-zero validation references do the same at object scope. The
package's stored value is kept when it differs from a repository revision.

`variable_settings` itself is an optional object. `diff` does not compare it
against a stored report that does not carry it.

`post_sort` is present on `Variable` objects in every mode. `diff` compares it,
and a stored report that predates it would read as absent on one side and
populated on the other, announcing a post-sort change on nearly every variable.
`diff` therefore refuses such a report with a message telling you to regenerate
it, rather than comparing it into a wrong answer.

### Self-describing reports

A report states which mode produced it, which package it describes, and what was
left out. It carries `kind`, `json_mode`, `tool_version`, `sha256`,
`object_types`, `warnings`, and `unsupported_types` beside `overview`, `summary`,
and `objects`. The schema requires these fields, so a consumer that validates a
document must expect them. [Package diff](#package-diff) needs all three
statements to compare a stored report with a package.

### Text blocks and runs

`text_blocks` and `text_runs` are present on text-bearing objects in `detailed`
mode. They cover Message, Page, and Page Template objects. Both are optional
members: `text_content` carries the same array of strings with or without them.

On a Message, `text_blocks` carries the paragraph formatting: alignment, indents,
spacing, line height, line spacing, list type, and the list-item `numbering` of
a bullet or number paragraph, decoded from its direct text-body payload.
`text_runs` carries the same Message wording as styled runs, resolving each run's
font to the package's own `Font` object.

`composed_text_blocks` and `composed_text_runs` carry the composed stream for a
Page or Page Template owner, in the order the package stores it: the page's own
drawing children and the children of everything placed on the page, in one
sequence. A Message carries neither, because it is stored as one drawing object
and composes as itself. Where a page's wrapper crosses a logical-content root the
two questions come apart: the composition is stated exactly and the authorship is
not stated at all, so such a page carries `composed_text_runs` and no
`text_runs`. A page whose wrapper does not flatten a component group's wording
carries that wording from its logical-content record, ahead of the wrapper's
runs, as literal runs with no font or colour of their own. Such a page's composed
stream is present at that reduced fidelity, which the design state declares as
`composed_text` `partial`.

`diff` meets both reductions: it compares the wording without whitespace, and it
accepts the recovered runs wherever the other side draws them, whole and in
stored order, while the wrapper's runs keep their order.

### Object rows and overview values

The object rows cover every class the package index lists, including `Font`,
`Named Colors`, `Paragraph`, `Components`, `Connector`, and `Design Pack`. Objects
appear in the order the package index lists them, and `last_edit_iso` is empty for
objects whose stored timestamp is zero.

Overview values are read from declared structure:

- `created_by` is the Design Manager account that built the package.
- `application`, `application_revised`, and `application_version` are read from
  the application record.
- `package_object_version` is read from the stored selector.
- `package_as_of_date` is the stored as-of date.
- `application_path` is the stored path without its length prefix.

The report carries no `source`, `package_file`, `package_version`, or
`engine_version`: the package stores no value for them that describes the
package.

Paragraph text follows these rules:

- `text_content` is attributed to the object the stored record names as its
  owner. A `Variable` does not carry paragraph text.
- The characters stored beside an inline variable reference are reported as the
  reference, not as literal wording. They are the designer's sample value.

`file_info.mappings` covers delimited and columnar files as well as field-layout
files:

- Mapping entries carry `layout`, and columnar entries carry `begin` and `length`.
  A field is identified by its position in the file's complete declared field
  list, so both delimited and columnar entries use stable ordinal paths such as
  `1`; `layout` identifies the record that owns it. Record-layout strings are
  sample or template data and never enter the path.
- `file_type` and `format` report the stored Exstream labels, such as
  `Reference`, `XML` and `JSON`.

`package_object_version` is a package approval state, not a version number. Its
nine values are `WIP for user`, `WIP for all users`, `Approved only`, `Submitted
for user`, `Submitted or Approved only`, `Rejected for user`, `Rejected for all
users`, `Version label`, and `Custom approval state`. A selector the stored
enumeration does not cover reports nothing. Four of those labels name a user or
a version label in Design Manager, and the CLI reports the state without it,
because the package does not contain the name.

`detailed` is the one mode that reports what the author typed. `code` is always
the source body, and the compiled block is not emitted in any mode. Passing
`--json-mode readable` is an argument error, so a caller that passes it fails
loudly instead of receiving different content under the same name.

`references` and `segments` are not emitted. Both would restate facts the same
object already carries: a reference list is a re-index of the code body, the
`{Name}` markers in `text_content`, and `file_info.mappings`, while segments are
the sequence that the wording is rendered from.

`Variable` objects carry `data_type`, `calc_method`, and `compute_time`, the
settings the Design environment shows for a variable.

`text_content` is an array of strings:

```json
"text_content": ["Dear Customer_Name", "Welcome to the sample service."]
```

`--json-mode standard` emits only the standard fields plus `file_info`. The
`code`, `code_origin`, `arguments`, `argument_details`, `text_content`,
`text_blocks`, `text_runs`, `composed_text_blocks`, and `composed_text_runs`
fields are present in `detailed` mode only.

In `--json-mode detailed`, formula, function, and rule objects include a `code`
string holding what the author typed. The package stores the original Exstream
Design source next to each compiled block, so detailed mode returns that stored
source whenever it is present. It keeps the author's comments, indentation,
declared local types, and literal spellings such as `TRUE` and `FALSE`.

When a package holds no stored source, detailed mode falls back to reconstructing
a body from the compiled form. The reconstruction removes the compiled form's wrappers and
translates supported assignments, built-in and function calls, conditions,
`SELECT CASE` blocks, loops, array access, string concatenation, and rule
inclusion. It is an approximation: comments and original formatting are absent,
and boolean literals and string concatenation are not always recovered exactly.
Rules built with the condition editor rather than typed as logic are the normal
case for the fallback, because there is no typed source to store.

`code_origin` states which body was returned:

- `stored_source`: the package's own Design source
- `reconstructed`: a body rebuilt from the compiled block

Only one body is emitted per object, and the compiled block it came from is never
emitted beside it.

Function objects include `arguments`, the declared argument names in order.
Function objects also include `argument_details` in detailed mode. Each entry
carries the raw `pass_method_code` and `data_type_code`, public labels for the codes
the stored enumerations name, the `is_array` and `is_optional` booleans,
and the verbatim `default_value` string. Pass-method labels use the shared
`by-reference` and `by-value` vocabulary. Unknown numeric codes remain in their
code fields and have no label. The package does not carry the repository-only
`REF_OI` member, so it is not inferred.

Message, page, and page template objects include `text_content`, the stored
paragraph content as an array of strings. Each entry is one content stream: the
wording, with inline variable references rendered as `{VariableName}` and run
boundaries as line breaks. Run boundaries are read from the stored control track
rather than inferred from gaps. Packages store the same stream more than once,
and identical blocks are collapsed per object.

`Message`, `Page`, and `Page Template` objects can additionally include
`text_blocks`, the paragraph formatting decoded from attributable text-body
payloads:

- `align`: `left`, `right`, `center`, or `justify`
- `start_indent`, `end_indent`, `text_indent`, `space_before`, `space_after`,
  `space_between`, `line_height`: measurements in the `unit` reported alongside
  them, `lu` (layout units). `line_height` is the exception when `line_spacing`
  is `multiple`: that mode stores a count of tenths of a line space, so the
  stored word is reported unchanged rather than converted, at any design
  resolution
- `line_spacing`: `single`, `one-and-half`, `double`, `at-least`, `exact`,
  `multiple`, or `exact-word`
- `list_type`: `none`, `bullet`, or `number`
- `numbering`: present only on a `bullet` or `number` paragraph
- `unit`: the unit of the numeric measurements above

A `bullet` or `number` paragraph carries a `numbering` object with its list-item
state:

- `value`: the item's start value
- `counter`: the running counter the numbering helpers maintain
- `level`: the list nesting level
- `type`: present only on a `number` list, the counter style, one of `num`,
  `bullet`, `alpha-upper`, `alpha-lower`, `roman-upper`, `roman-lower`, their
  `-paren` and `-double-paren` forms, `text-upper`, `text-mixed`, `text-lower`,
  or `num-ordinal`
- `count_mode`: present only on a `number` list, one of `auto`, `restart`, or
  `never-restart`

The numbering's colour and bullet-font palette indices are decoded but not
reported here: they index the owning text body's colour and font palettes, which
`text_blocks` does not expose, so a bare index would invite a lookup that is not
present.

The blocks preserve paragraph order within each decoded text body and the
package wrapper's text-body order on `Message`, `Page`, and `Page Template`
owners. The array carries formatting only; it is not positionally joined to
`text_content`, whose entries are per-stream rendered strings. A text box whose
payload cannot be read completely, or that carries an enumeration value the
stored tables do not name, contributes no blocks rather than a partial or
guessed answer, so an object can carry `text_content` without `text_blocks`.

### Text runs

`Message`, `Page`, and `Page Template` objects can also include `text_runs`, the
same attributable wording as `text_content` broken into styled runs:

- `kind`: `literal` or `variable`
- `text`: the literal wording, on a `literal` run only
- `variable`: the referenced variable's name, on a `variable` run only
- `variable_oi`: the referenced variable's `oi`, on a `variable` run only
- `font`: the name of the package `Font` object the run is drawn in
- `decoration`: the text-decoration the run's own style entry carries -
  `underline`, `line-through`, or both words joined by a space; absent when the
  style sets neither flag
- `color`: the run's colour, described below
- `script`: `superscript` or `subscript` for a run above or below the line
- `usage_rule_index` and `usage_rule_oi`: the rule that decides whether this
  part of the paragraph is shown. The index is the rule's zero-based place in
  the text's own list of rules, and the OI is the one stored there. That can be
  the OI of an earlier copy of the rule. Both are absent when only the rule of
  the block applies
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
- `repeats_wording`: `true` on every run of a box that repeats the wording of
  an earlier one, described below

A `variable` run carries no `text`. The characters stored beside an inline
reference are the designer's sample value, not the variable's name, so reporting
them as the run's wording would reintroduce the defect `text_content` was fixed
to avoid.

`color` names whichever model the payload stores:

- `{"kind": "rgb", "red": ..., "green": ..., "blue": ...}`
- `{"kind": "cmyk", "cyan": ..., "magenta": ..., "yellow": ..., "black": ...}`
- `{"kind": "named-color", "named": ...}` when the Named Colors record decoded:
  `named` is the palette entry the run's one-based ordinal selects, the same
  name the design repository's `NAMED_COLOR` row and a DXF export carry.
- `{"kind": "named-color"}`, carrying no value, when the record did not decode:
  reporting the kind without a name states exactly that rather than emitting an
  internal palette identifier.

The palette those names come from is reported on the package's one `Named
Colors` object, as `named_colors`: an entry per colour, in the order a run's
ordinal selects them, each with the `ordinal` a run's selector names it by, its
`name`, the `group` it is filed under, and its `color` in the same shape a run's
colour uses. An entry whose stored colour none of the models above can represent
keeps its name and reports no `color`. A record that does not hold the decoder's
expected layout leaves the array absent, and every run that selected from it
reports its kind without a name.

Runs preserve body order and package-wrapper order, and two renderings that
differ in wording, font, colour, or decoration are two renderings; only
identical ones are collapsed, as they are for `text_content`. Two text boxes
can also hold one wording with other details, such as another date format,
link or rule. Both are reported, and each run of the later box carries
`repeats_wording`. A reader of the wording alone skips those runs, as the
design state and `search` do. Two things do not count as a difference, and the
first box's values are reported: another copy of the same rule, with the same
code under another `usage_rule_oi`, and the `width` of a tab, because it is
measured in the layout of each copy. A text box is projected as a whole or not
at all: a body the reader cannot cross, a run with no validated font, a font or
variable the catalog cannot name, or a colour the models above cannot represent
withholds that box's runs entirely, because a consumer cannot tell a withheld
run from an absent one. Details that cannot be read do not withhold a run. A
control that names a rule, a link or a format outside its list does that. The
runs of that text then keep their wording, font and colour, and each carries
the status and no other detail, because a run without its rule or its link
would read as one that has none.

A block without runs has no run to carry its breaks and tabs. Its entry in
`text_blocks` or `composed_text_blocks` then carries them as `line_breaks`,
`page_breaks` and `tabs`.

All strings are encoded by Go's standard JSON encoder. Quotes, backslashes, line
endings, control characters, and Unicode separators are escaped as required and
round-trip without changing the decoded code. Detailed output exposes proprietary
code, the literal wording of customer correspondence, local paths, and data
mappings. Treat it as sensitive customer data.

File objects include `file_info`:

- `file_type`
- `format`
- `datasource`
- `source_path`
- `datamap_path`
- `root_path`
- `encoding`
- `delimiter`
- `mappings`

Mapping entries contain `path` and, when decoded, `attribute`, `variable`,
`variable_oi`, `layout`, `begin`, and `length`. The record stores the field's
variable by OI; `variable` is the catalog's name for that OI, and `variable_oi`
is the OI itself. A field whose variable the catalog cannot name is omitted
rather than reported by its OI alone.

`attribute` is the XML attribute of the element at `path` that the variable
reads. It is absent for a mapping that reads the text of the element. When some
mapping stores a position its element lists no attribute for, the object
declares `data_file.mappings[].attribute` as `partial`; when an attribute list
does not read, the file names no attribute and declares the path `not-decoded`.
`diff` compares it when both sides name an attribute somewhere in the file, so
a stored report without it shows no change. The result then lists the ignored
attributes in `limits`, and its verdict is
`no-differences-among-comparable-fields` unless both sides come from the same
file.

## Package diff

`diff` compares two package inputs through the shared design-state diff engine.
Each `.pub` package and stored package report is first projected into the same
design-state vocabulary used by the design CLI. The package CLI remains
database-free.

```text
ccmlens-package diff old.pub new.pub
ccmlens-package diff old.pub new.pub --format json
ccmlens-package diff old.pub new.pub --format json --json-mode detailed
ccmlens-package diff old.pub new.pub --type Variable --type Rule
ccmlens-package diff old.pub new.pub --fail-on-change
```

A `.pub` side is parsed by the same decoder in the same process as the other,
and a stored-report side carries the schema version, depth, scope, and digest it
was produced with. The projection is the comparison input, so a package and its
stored report remain interchangeable.

### Comparison depth

`--json-mode` selects what is compared, not only what is printed, so it changes
the text diff as well as the JSON one.

`standard` compares the fields the design-state contract exposes at standard
depth. `detailed` additionally compares the contract's detailed code and wording
fields. It costs the same whole-file scans the detailed report costs, on both
packages.

Nothing outside those fields is compared. Catalog offsets, type codes, and record
pointers are parser bookkeeping and stay out of the result, exactly as they stay
out of the package report's JSON. `oi` is public but is not compared.

### Object pairing

`.pub`-to-`.pub` comparisons use `same-population` and, unless `--lineage` says
otherwise, `unrelated-lineage`. The `.pub` documents do not prove that two files
came from one repository lineage, so by default the shared engine pairs by
`(object_type, name)`, and a renamed object reads as one removal and one
addition. Two builds of one application share the repository's `oi` space, and a
rename keeps its `oi`. Pass `--lineage same-lineage` to pair by `oi`: a rename is
then one property change whose finding carries the old name.

The two package inventories are the same population by construction, so one-sided
objects are changes rather than scope differences. The result records `lineage`,
`population`, and `pairing_rule` so the assumptions are not hidden.

### Ambiguous groups

Two consecutive builds of one application can contain a set of same-named rules
on each side, re-saved together by one user, so nothing cancels and nothing
pairs.

Such a group is reported as **one** finding, not one per object. The finding
states what holds whatever the pairing turns out to be:

- `left_count` and `right_count`. Equal counts prove that nothing in the group
  was added or removed, only modified.
- `changes`, for each field that carries a single distinct value on each side.
  That transition is identical under every possible pairing, so it is reported
  exactly as it would be for a paired object.
- `changed_fields`, naming every field whose values differ between the sides,
  including those no single transition can be stated for. A field whose value
  multiset is equal on both sides has not changed and is not listed, even though
  the objects holding those values cannot be told apart.

`summary.not_comparable` counts objects, like every other summary counter, so a
group contributes every object on both sides while producing one finding.

What remains genuinely unknown is only the object-to-object mapping, and the
shared finding's `reason`, counts, and comparability fields say so without
pretending that the group was paired.

### Classifications

- `added`: present only in the right package
- `removed`: present only in the left package
- `property-changed`: paired, and at least one standard field differs
- `content-changed`: paired, and at least one detailed field differs; reported
  only in detailed mode
- `unchanged`: paired with no differences in the compared fields
- `not-comparable`: an ambiguous duplicate group, reported as one finding
  covering the whole group

Unchanged objects are always counted in the summary and are omitted from
`findings` unless `--include-unchanged` is given, because a package inventory is
normally thousands of rows of which a handful changed.

### Verdict and comparability

The shared engine reports `summary.verdict` before its change counts.
`no-differences-found` is the only verdict that means the inputs agree. `.pub`-only
comparisons with matching valid SHA-256 values prove exact byte identity when at
least one field was compared; coverage and limits remain visible. A stored
`design_state` document is still judged by decoded coverage, even when its
source digest matches the package. `no-differences-among-comparable-fields` means
that nothing differed among the fields the two projections exposed, not that
distinct packages fully agree. `differences-found` means at least one comparable
field differed, and `nothing-comparable` means the result says nothing about the
design.

`summary.comparability` counts compared and unavailable object-field pairs, both
overall and per contract path. `limits` explains field families and pairing groups
that held the answer back. The shared engine also reports `population_report`,
`subject_changes`, and the exact `lineage`, `population`, and `pairing_rule`
judgements used.

### Per-object before and after

The text report renders each differing field under its finding, and the shape of
the value decides the rendering.

A code body is rendered as a patch, with the changed lines and the unchanged
lines around them, so a one-identifier change is one line rather than two whole
bodies. A list of records, such as a data file's mappings, an object's
`contains`, or a text stream's runs or blocks, is rendered from the engine's own
delta: removed, added, and changed entries with one entry of context beside them,
unchanged stretches collapsed to a count, and a changed entry naming only the
members that differ. The first column is the mark a patch uses: `-` removed, `+`
added, `~` changed, space for context.

Wording is compared run by run. The runs of both sides are aligned by what each
says, its kind, its literal characters, or the variable it names, and the font
and colour leaves are compared inside each aligned pair, so one deleted run is
one line carrying its font and colour, a restyled run names the attribute that
changed, a span restyled at once folds into one line, and an edited literal shows
the edit inside the sentence.

A scalar keeps the `left -> right` form, and a short list of scalars such as
`text[].order` or `code.arguments` is rendered whole. Every value is rendered
through the same shared function the design CLI uses, so the two CLIs render one
difference identically. Values are rendered as JSON rather than as prose, so an
absent value reads as `null` and is distinguishable from an empty one.

What one finding may print is bounded, and a bounded rendering always says what
it left out and how much. The JSON document is never elided and remains the
complete record of the difference.

### Findings arranged by placement

The text and Markdown reports arrange findings where a designer would look for
them rather than in one list sorted by object type. Where a side carries
hierarchy, a repository document does and a package does not, each finding says
where its object sits, and the findings are printed under their application,
document, and section. A reusable object placed in many documents is printed
once, under its first placement in document order, and the line says how many
more placements it has. Objects the hierarchy places nowhere, variables,
functions, rules, fonts, data files, follow, grouped by object type with the
group's counts in its heading. Where neither side carries hierarchy, which is
every package-to-package comparison, the findings are grouped by object type and
nothing claims a placement.

The placements are read off the nodes one side already carries and claim nothing
the position comparison does not: a repository-to-package diff shows the
repository's placements and still reports `position` as not comparable.

The text report's "Comparability by field" table prints the rows that say
something: a field some object could not compare, or one that differed, and one
line counting the rows that were compared on every paired object and never
differed. The JSON carries every row.

`--format markdown` writes the same content as a review document, for a pull
request, a wiki, or a build artifact. It leads with the same verdict, meaning,
coverage, and change counts the text report does, heads the findings by the
document or page that places them with a breadcrumb on each finding, renders a
code body and a list delta inside a `diff` fence, and is byte-identical to what
`ccmlens-design app diff --output markdown` writes for the same comparison. Exit
codes are unchanged: the format a diff is written in does not change whether
`--fail-on-change` gates.

### The HTML review page

`--format html` writes the same review as one HTML file for a browser.

The page is self-contained: its style and script are inline, it fetches nothing,
and it opens from a build artifact on a machine with no network. It leads with a
one-line header bar: the verdict, a coverage meter, and one chip per
classification with its count, which also filters; the meaning, coverage, and
change-count lines are under Details. Below it the findings are a tree on the
left, the application, document, and section that place each finding where a
side carries hierarchy, with what no node places under the application as
Resources, and one group per object type where nothing is placed, marked with
one-letter classification glyphs. On the right every finding is a card in tree
order, read by scrolling, with the tree following the scroll: its placement, its
facts, a scalar change as a field, before, and after table, and a code body or
list as a unified diff with line numbers or entry positions in the gutters and
the changed words marked inside paired lines.

An added or removed card shows the object's type, name, OI, and placement as
added or removed rows: the diff result carries no body for an object only one
side holds, so its properties, wording, and code are read from that side's
`state`.

A search box filters the tree and the cards by anything a finding or its changes
say, and each card can be marked viewed, which folds it and is remembered by the
browser for this comparison only. The overview card carries the inputs, the
population, what the differences are in, the comparability-by-field table, the
limits, and any subject change; clicking a field under "What the differences are
in" filters to the findings it changed in. Every value is the shared rendering
the text and Markdown reports use, so a difference reads identically in all of
them.

Without script the page still reads: the cards stack in order and the tree is
native `<details>`. Exit codes are unchanged, and `--json-out` still writes the
complete JSON record beside the page.

### Diff JSON contract

The diff document is the shared `design_state_diff` contract at schema version
2, independent of the package report's schema. Its top-level members are
`schema_version`, `kind`, `left`, `right`, `depth`, `lineage`, `population`,
`pairing_rule`, `subject_changes`, `population_report`, `summary`, optional
`limits`, and `findings`. The two sides identify their source, subject, depth,
coverage, tool version, and object and node counts. The summary carries the
verdict, headline, comparability table, and counts for added, removed, moved,
content-changed, property-changed, unchanged, not-comparable, and
out-of-population objects.

Each finding carries its classification, object identity, pairing mode where
applicable, per-object compared and unavailable field counts, field-level
`changes` when a difference is known, and `placements` where a side carries
hierarchy: the side read, the total count, and the first few placements in
document order, each an `order` and the `path` of its ancestors.
`--include-not-comparable-fields` adds the unavailable field declarations to each
finding.

A change takes one of two forms, and `field` names the contract path in both. A
scalar or a code body carries `left` and `right` whole, `null` on a side that has
no value. A list of records carries `delta` instead: its `kind` (`runs`, `blocks`,
or `entries`), the two lengths, the removed, added, and changed counts, and `ops`
in list order, each `equal` with a `count`, `context` or `removed` or `added`
with the entry as `value` and its `left_index` and `right_index`, or `changed`
with the entry's identity as `value` and `changes` naming the members that
differ. Where a text stream is compared box by box, an op also carries `box` and
its indexes are within the box. A runs delta reports for every attribute leaf
that differed inside an aligned pair, such as `text[].runs[].font.weight` or
`text[].runs[].color.rgb`, and names them in `fields`.

`left` and `right` are omitted from a delta change unless `--include-full-values`
asks for them, because repeating every unchanged entry on both sides says nothing
the delta does not and on a text-heavy design is most of the document; the two
design-state documents remain the complete record of each side. A short list of
scalars such as `text[].order` or `code.arguments` keeps `left` and `right`
whole.

The published schema is `schemas/design-state-diff/v2/design-state-diff.json`.
Findings and all collections have deterministic order, so the same projected
inputs and judgements produce byte-identical output.

### Comparing stored JSON reports

Either side may be a `.pub` package or a JSON report this tool wrote:

```text
ccmlens-package diff old-report.json new-report.json
ccmlens-package diff baseline.json new.pub
```

This is what a stored report is for: archive one report per release and compare
later releases against it without keeping the packages, which can be large.

The input kind is decided by content, not by file name. A package begins with the
fixed binary header the parser validates, and a JSON input names its own `kind`,
so a package report, a design state, and a package all reach the right reader,
and a file named none of those ways still does.

**Where a side came from cannot change the answer.** A package parsed here and
the same package read back from its stored report produce the same comparison,
in either position and at either depth. That holds because both become the same
public projection before anything is compared: the report JSON is that
projection written down. A report compared with the package it was made from
therefore reports no differences at all.

A stored report is refused, rather than half-read, when it cannot be trusted:

- a `schema_version` other than 6, including older reports; regenerate them
- a `kind` other than `package_report`, which catches a stored diff passed by
  mistake
- a `json_mode` that is neither `standard` nor `detailed`
- anything that is not the document at all

#### Depth is capped by the shallower side

A report produced at standard depth never carried code or wording, so
`--json-mode detailed` against one cannot compare content and does not pretend
to. The effective depth is the weakest of the requested depth and the two
projected sides; `depth` reports what actually ran, and each side's own depth is
reported beside it.

A depth forced down this way makes the comparison incomplete, because content was
asked for and not compared. The reason names no side deliberately: a side
carrying no detail may be a stored standard report, or a package this run parsed
at standard depth precisely because the other side could never have matched it,
and only one of those is the cause.

When a package is compared against a standard report, the package is parsed at
standard depth as well. The detail would have nothing to be compared against,
and skipping it avoids the whole-file scans detail costs.

#### Scope must match

A report produced with `--type` describes part of a package. Comparing it with
one that describes the whole would report every object outside the narrower scope
as removed, a confident and entirely wrong answer, so it is refused with exit
`2`. `object_types` is what makes this detectable; passing the same `--type` to
`diff` brings both sides to the same scope and the comparison proceeds.

#### Different builds

`tool_version` travels with each side and is reported for both. Two sides
produced by different builds are compared anyway, since the projection is a
contract rather than a build artifact, but the CLI warns: a decoder change between
the two versions can show up as a difference in the packages.

## Comparing against a design state

A **design-state document** on either side is already in the shared engine's
input vocabulary and produces the same `design_state_diff` document.

```text
ccmlens-design app state SampleLetters --profile production --mode latest --depth detailed --json > repository-state.json
ccmlens-package diff repository-state.json SampleLetters.pub --json-mode detailed \
    --lineage same-lineage --population intersecting-populations
```

This is how a repository is compared with a package here, and it is why this CLI
needs no database: the repository arrives as a document and the package is parsed
in place, so the whole cross-source comparison is one export and one command.
Either side may be a state document, and a state document written by either CLI
is the same shape.

Two packages, two stored reports, or one of each also produce that same
`design_state_diff` document after projection.

### The two judgements it will not make for you

`--lineage` and `--population` are **required** with a design-state side and
have no defaults. Both change the answer, nothing in either document settles
them, and a default would be an assumption nobody reads.

| Flag | State it as | When |
| --- | --- | --- |
| `--lineage same-lineage` | An `oi` names the same object on both sides. | A database and the packages built from it, or two builds of one application. |
| `--lineage unrelated-lineage` | It does not, so pairing falls back to object type and name. | Two unrelated repositories, whose `oi` spaces collide freely. |
| `--population same-population` | An object only one side holds was added or removed. | A package against its own exported state, or two builds of one application. |
| `--population intersecting-populations` | Such an object is counted as out of population rather than reported as a change. | A repository application closure against a package inventory: a package carries functions, rules, queues, styles, locales, and paper types the closure never held. |

When either is missing the command says what the two documents look like and
still refuses. A suggestion the tool acted on would be a default under another
name.

`--type` is refused here: a design state describes a whole design, and comparing
a narrowed side with a whole one would report everything outside the narrower
scope as missing.

### Read the verdict and the coverage together

```text
verdict: no-differences-among-comparable-fields
meaning: nothing differed among the field comparisons that were possible, and
this is not a statement that the two designs agree
coverage: compared and possible field comparisons, and paired objects
changes: 0 added, 0 removed, 0 moved, 0 content-changed, 0 property-changed,
against unchanged, not-comparable, and out-of-population counts
```

`summary.verdict` has four values and only one may be read as agreement:

| Verdict | Means |
| --- | --- |
| `no-differences-found` | The inputs agree. `.pub`-only comparisons with at least one compared field and matching valid SHA-256 values prove exact byte identity even when decoded fields have gaps. |
| `no-differences-among-comparable-fields` | Nothing differed among the fields that could be compared, and some could not. Not a statement that the two designs agree. |
| `nothing-comparable` | No field of any object was comparable, so the result says nothing about the design. |
| `differences-found` | Something that could be compared differed. |

`.pub`-only inputs with matching valid SHA-256 values and at least one compared
field report `no-differences-found` even when decoded fields are incomplete. Their
coverage and limits remain visible. A stored `design_state` compared with its
package keeps the decoded verdict because the state document is not a package
artifact. Distinct package artifacts receive
`no-differences-among-comparable-fields` when an entire contract field family was
unavailable on both sides, even if every achievable comparison agreed.

`summary.comparability.fields` says so per contract path, with the declaring
document's own reason, and `limits` names in prose every field family nobody
could compare.

`--include-unchanged`, `--include-not-comparable-fields`,
`--include-out-of-population`, and `--include-full-values` add the per-object
detail those counts summarize.

### Exit codes and the schema

`--fail-on-change` keeps exit `3` and gates on what differed rather than on how
much of the comparison was possible: a comparable difference, a subject
difference, or nothing comparable at all. It does not fire on a partial
comparison that found no difference. Distinct `.pub` files can therefore return
`no-differences-among-comparable-fields` without exit `3`, while `.pub`-only
inputs with equal valid SHA-256 values and at least one compared field yield
`no-differences-found` even when decoded coverage is partial. A package narrowed
to zero comparable fields still returns `nothing-comparable` and gates with
exit `3`.

The document is published as `schemas/design-state-diff/v2/design-state-diff.json`
and is listed in the contract index as shared, because both CLIs emit it in one
shape. It carries no envelope of its own for the same reason the design state
carries none.

## Unsupported catalog types

If a package contains a named catalog entry whose numeric type code is absent from
the parser's known mapping, that object is omitted and the CLI writes a warning
to standard error. Normal text or JSON output remains valid on standard output or
in the requested output file.

```text
warning: omitted 2 objects with unsupported catalog type code 999 (examples: Future Object, Another Object)
```

There is no override to include unsupported types. A newly encountered code
should be investigated, mapped, documented, and covered by a representative test
before it becomes public output. Ordinary packages produce no such warnings.

If the Design Manager version differs from the validated compatibility baseline,
the CLI emits a warning on standard error while keeping standard output and
output files valid. The validated version and platform scope are listed under
"Compatibility and support" in the guide.

## Capability discovery

```bash
ccmlens-package capabilities --format json
ccmlens-package capabilities --format json --generation 1606070
```

The `capabilities` document reports the binary version and build, every JSON
contract and schema version, the operation mapping, the one validated generation,
and the versions in the format table with per-decoder coverage. `--generation`
adds `assessed_generation` for the requested Design Manager version. It does not
inspect a file.

Only `1606070` reports `validated`. A version in the format table may report
`decoded` or `partial`, and any version absent from the table reports
`unrecognized` with every decoder `unproven`. `parse_status: ok` from package
inspection does not change that result.

Package `design.search` is supported by the `search` command and publishes the
`package_search` contract. Package search covers one package per invocation; a
question that spans several packages is not answered by running one search and
treating an empty result as absence in the others.

## Searching a package

```bash
ccmlens-package search "customer id" SampleLetters.pub
ccmlens-package search --format json --type Variable --limit 50 "currency" SampleLetters.pub
ccmlens-package search --offset 50 --limit 50 "summary" SampleLetters.pub
```

`search` reports which fields of one package contain a term, and where. It is a
separate command rather than a filter on the report because the two answer
different questions: a report must not quietly omit the objects that do not
match, while a search returns only the matches.

The term is a case-insensitive literal substring. It is never a pattern: what you
type is what has to appear, so a term containing `.` or `(` matches those
characters rather than silently matching nothing. An empty term is refused,
because an empty substring is contained in every field and answering it would be
a full inventory with extra steps; the default report is the command that
enumerates a package.

Search reads these fields of every object in the package report:

| Field reported | What it is |
| --- | --- |
| `name` | the object's name |
| `data_type`, `calc_method`, `compute_time`, `post_sort` | the stored settings a `Variable` carries outside its settings block |
| `variable_settings.<path>` | one decoded variable setting, addressed by the report path it is published at, such as `variable_settings.format.currency_symbol` or `variable_settings.defaults[2].value` |
| `code` | the formula, function, or rule source the report publishes, stored or reconstructed |
| `text_content[i]` | the i-th content stream the package stored for the object |
| `text_runs` | the wording of the text boxes attributed to the object, folded into one stream |
| `composed_text_runs` | the flattened stream the composition engine reads for a `Page` or `Page Template` |

The three wording fields overlap and none contains the others, so one phrase can
be reported more than once for one object. A multi-language signature survives
only as a stored content stream; the wording of components placed on a page
survives only in that page's composed stream. The `field` on each hit says which
one matched, and that is the path to read in the report.

A variable setting matches on its value or on its own name, which is how "which
variables carry this setting" is asked. A setting the package does not carry is
absent, not empty, and cannot match.

The package is always read at detailed depth, and the document records
`json_mode: "detailed"`. Wording and source exist only at that depth, so without
it an empty hit list could mean either "nothing matched" or "the wording was
never decoded". Search refuses to leave that ambiguity open.

Each hit carries the object's `object_type`, `name`, and `oi`, the `field` that
matched, and a `snippet` of at most 160 characters around the match. A snippet is
a locator, not the payload: a search that returned whole code bodies would be a
report with extra steps, and the whole body is already in the report at detailed
depth. A line break inside a snippet is shown as a space, because the text form
renders one hit per line and a stored wording can hold a break.

Hits follow the package report's object order, and within one object the field
order in the table above. Nothing in the ordering depends on a map or a locale,
so the same package and the same term page identically on every run.

Paging matches design `object search`, so one pager reads both CLIs: `--offset`
is zero-based, `--limit` is positive, and `has_more` is read from one hit beyond
the page rather than inferred from a full one. Offsets stop at 10,000 and limits
at 1,000; a request past either is a usage failure with exit `2`.

The page is a delivery limit and not a bound on the answer, because the document
states the size of the answer beside it. `total_hits` counts every matching field
in the searched scope, and `hits_by_object_type` splits that same count by object
type, leading with the type holding the most matches and breaking a tie on the
type name. Both describe the whole scope rather than the page, so neither changes
with `--offset`, and one call answers "how many places say this" without walking
every page. Both count hits and not objects: an object that matches in its name
and in its wording is counted twice, once per field. The two members are written
on every run, and the published schema declares them optional.

No match is a successful run. It writes a document with `hits: []`,
`total_hits: 0`, a blank `hits_by_object_type`, and `has_more: false`, and exits
`0`. A blank hit list means this `.pub` does not contain the term; it never means
search was unavailable.

`--type` reuses the report's exact, case-sensitive `object_type` filter and
repeats into a union. The document echoes the selection in `object_types`, so a
stored search states the scope it covered. A valid type absent from the package
produces an empty hit list.

The `package_search` document is published as JSON Schema:

```bash
ccmlens-package contract show package_search
```

It carries `schema_version`, `kind`, `file`, `sha256`, `format`, `json_mode`,
`warnings`, and `unsupported_types` for the same reason the report does: a stored
search outlives the run that made it, and a reader has to be able to tell what it
covered and which limits applied.

## Inspecting a package

```bash
ccmlens-package inspect SampleLetters.pub
ccmlens-package inspect --format json SampleLetters.pub
```

`inspect` reports what a file is without committing to parsing it. Unlike the
default report it does not refuse a file: a package from an unrecognized version,
and one whose object catalog does not walk, both produce a document that says so.
Only a file that cannot be read from disk is an error, which makes this the
command to reach for when a package is rejected and the question is why.

It accepts `--format`, `--out`, `--json-out`, and `--compact`, and writes a
`package_inspection` document containing:

- `recognized`: whether the header marker and the fixed constants behind it
  were found
- `container`: the file size, writer version, marker offset, string width,
  catalog anchor, declared catalog row count, declared size, and end marker
- `format`: the same generation block the report carries
- `overview`: the header metadata, read on its own when the catalog did not walk
- `parse_status` and `parse_error`: whether a full report could be produced, and
  why not
- `object_count`: how many objects a successful parse produced
- `notes`

The parse is run rather than predicted, so `parse_status` is the answer the
default report would give for the same file.

`container` is read at offsets that do not move between package generations,
which is why an inspection answers for a package this build cannot parse.
`catalog_rows` is the count the index declares and is not the object count: rows
the parser filters never become objects, so it is always the larger number.

## The design state

```bash
ccmlens-package state SampleLetters.pub
ccmlens-package state --depth detailed --out state.json SampleLetters.pub
ccmlens-package state --depth detailed --format html --out state.html SampleLetters.pub
```

`state` emits the package as a `design_state` document: one shape that describes
an Exstream design regardless of which of the two sources it was read from, so a
compiled package and the repository it was built from can be compared in one
vocabulary. The contract itself is
[design-state-contract.md](../design-state-contract.md); this section covers what
a package fills in it.

It is a separate command rather than a format of the report because it is a
separate document. A report describes a `.pub` file; a design state describes a
design, and the report's own contract is unchanged by it.

The document is projected from the same public snapshot the report JSON encodes,
so a stored report read back with `diff` and the package it came from yield the
same design state.

### What a package fills

- `source` is `{type: package, file, sha256, format_generation}`, so the
  document is tied to the exact bytes parsed and to the container generation
  they belong to.
- `subject` is the application the package was built from, at the version the
  header stores, because that is what the package is a build of. `source.file`
  and `source.sha256` identify the artifact itself. A generation whose overview
  names no application falls back to naming the file and declares `subject`
  unavailable.
- `coverage` is `inventory`. A package proves membership, not containment.
- `objects` carry `{object_type, oi, name, version}`, the catalog owner as an
  `owner_user` property, the grouped variable settings including each decoded
  default entry, the data file description and its mappings, and at detailed
  depth the code bodies and the wording.
- Versions are integer hundredths: design version 1.00 is `100`.
- Object types are the report's own type names in lower case with spaces as
  underscores, so `Page Template` is `page_template` and the types both sources
  share land on the same word from either side. One class is not the report's
  word: a row the report calls a `Message` is published as `paragraph`, because
  the DXF export names it a paragraph and a repository names it the same way.
  The catalog cannot separate that class from the third message class the export
  names a message, so a row of that class is named `paragraph` here and
  stays unpaired rather than being merged into a class it is not; see
  [design-state-contract.md](../design-state-contract.md).
- The reference edges the records declare by OI, a File's datamap fields and a
  Message's variable runs, are references carrying both the OI and the name the
  catalog resolves it to.

### What it declares instead of leaving absent

Absence is three-valued, and only one of the three is a fact about the design.
So the document names the paths it could not fill in an ordered `availability`
list: `not-in-source` where a package cannot carry the field at all,
`not-decoded` where it carries it and this build does not read it yet. A path
the list does not name is real, and no value there is a real emptiness.

Declared for every package:

| Path | State | Why |
| --- | --- | --- |
| `nodes` | `not-in-source` | A package is a flat catalog. It states no traversal, no position, and no parent edge. |
| `objects[].owner` | `not-in-source` | The catalog row's owner is a Design Manager user name, not a parent object. It travels as the `owner_user` property instead. |
| `objects[].contains` | `not-in-source` | The counted twelve-byte-per-entry list on `Document`, `Message`, `Page`, and `Section` rows is jurisdiction metadata, not containment. |
| `objects[].variable_settings.defaults` | `not-decoded` | On a Variable whose declared default count has an unavailable suffix; the reason gives the declared and unavailable counts, while decoded entries remain in `defaults`. |
| `objects[].variable_settings.type.data_type`, `objects[].variable_settings.calculation.method`, `objects[].variable_settings.calculation.compute_time`, `objects[].variable_settings.calculation.post_sort` | `not-decoded` | On the accepted generation, if the enum is unknown or the opening plain-field prefix cannot be validated. |
| `objects[].variable_settings.<group>.<field>` | `not-decoded` | On the accepted generation, if a grouped leaf is unknown or the grouped record framing fails. Each unavailable leaf gets its own reason; decoded values and validated defaults remain available. |
| `objects[].variable_settings.calculation.late_compose` | `available` on Design Manager `1606070` when the record validates; otherwise `not-decoded` | The package value remains visible when a source revision differs. |
| `objects[].variable_settings.lookup.auto_lookup` | `available` on Design Manager `1606070` when the record validates; otherwise `not-decoded` | Zero is false and nonzero is true. |
| `objects[].variable_settings.validation.function` | `available` on Design Manager `1606070` when the record validates and a non-zero catalog reference resolves; otherwise `not-decoded` | The last plain word before the block header is a scoped `Function` reference. Zero is known-unset. An unresolved non-zero id is kept in the package report and declared unavailable on that variable. |

The document also declares four object classes `not-in-source`, because a
package does not carry them as separate objects where a repository does. Those
objects are counted in a diff's `population_report.not_in_source` rather than as
out of population. A package that carries one of them contradicts its own
declaration, and the diff then ignores the declaration for that class.

| Object class | Why |
| --- | --- |
| `library_component` | A `.pub` flattens a design: a library component's wording and drawing arrive inside the page that places it, and the container keeps no class for the component itself. A catalog row of the `Components` class is projected as `library_component`, so a package that carries one is visible to the comparison. |
| `search_key` | The package format carries no Search Key row, so the search keys a design's variables use are outside the inventories a package carries. |
| `flow_target` | The package format carries no Flow Target row, so a named flow the design's pages, sections, and components name is outside the inventories a package carries. |
| `named_color` | A `.pub` carries one Named Colors palette record instead of one object per colour, so the repository's individual named colours have no class in it. |

`design_layer` is not among them: a `.pub` can hold design-layer objects.

Declared at detailed depth, where wording exists at all:

| Path | State | Why |
| --- | --- | --- |
| `objects[].text[].order` | `available` | The package projects one owner-level text box at stable order `1`; it cannot preserve additional source text-box boundaries. |
| `objects[].text[].runs[].font.ref` | `available` | The run's style carries the local id of the Font catalog object, which is published as the reference's `oi` and resolved name. |
| `objects[].text[].runs[].color.named_color` | `available` unless a run's ordinal resolved to nothing, and `not-in-source` where one did | A decoded record answers every run: the run's ordinal selects the entry whose name becomes the reference. The declaration is written from the runs, not from the palette object, so narrowing the report with `--type` cannot withdraw names the runs still carry. The individual `named_color` object class is still `not-in-source` above, because a package carries the palette record instead of one object per colour. |
| `objects[].text` | `partial` on a page whose wording a logical-content record carried | The recovery reads the composition's characters but has not mapped the logical record to formatted boxes. Its glyph form stores no space characters, so word boundaries stay implicit. The wording is projected as one box of literal runs. The diff compares such a wording against spaced text whitespace-free and across run boundaries. |
| `objects[].text[].order`, `objects[].text[].blocks` | `not-in-source` / `not-decoded` on those owners | The projected box ordinal is synthetic. The character-to-paragraph mapping remains unread. |
| `objects[].text[].runs[].font`, `objects[].text[].runs[].color` | `not-decoded` on those owners | The character-to-presentation mapping remains unread; the recovery does not prove source absence. |

Declared per object, because availability genuinely varies between two objects of
one package:

| Path | State | When |
| --- | --- | --- |
| `text` | `not-decoded` | On an owner whose `Contents` record did not read whole, naming the unsupported structure that stopped it; on a `page` or `page_template` whose wrapper read whole but yielded no formatted text, distinguishing zero drawing children, non-text children, and reached text objects whose formatting did not project; and on any owner whose text box or legacy table cell did not project completely. |
| `text` | `not-stated` | On an owner whose `Contents` record the `.pub` does not hold at all: no record names it, so no text box is stored for it and the package holds neither wording nor paragraph formatting for it. A record that is present, even with no character stream, is not this case and still reports the formatting it carries. Declared only where every `Contents` record in the catalog reads whole: one record this build cannot walk might name the owner, and a package whose records carry an older version word names owners it cannot decode, so such a package declares none. |
| `text[].blocks`, `text[].runs` | `not-decoded` | When one of the two projected and the other did not. |
| `identity.version` | `not-in-source` | On an object class the package report lists without a version, where the catalog row's stored version is not published. |
| `identity.oi` | `not-decoded` | On a row that carries no local id. |
| `code` | `not-decoded` | On a function whose arguments decoded and whose body did not. |

Declared when the package's own generation or catalog costs it:

| Path | State | When |
| --- | --- | --- |
| `objects` | `not-decoded` | The population is short: rows whose name did not resolve, a class this parser does not reproduce, or a generation whose inventory decoder is not `supported`. The reason names each with its count. |
| `objects[].variable_settings`, `objects[].data_file`, `objects[].code`, `objects[].text` | `not-decoded` | The matching decoder is anything other than `supported` on this generation. The reason names the generation and quotes its note. |

Depth is not availability. A standard-depth document carries no code and no
wording, `depth` on the envelope says so, and nothing declares those paths
unavailable there.

### The HTML description page

`--format html` writes the same document as one self-contained HTML file for a
browser: the package described as a page, to open locally or to hand to whoever
asked what the package contains.

```text
ccmlens-package state SampleLetters.pub --depth detailed --format html --out state.html
```

The page fetches nothing: its style and script are inline, and it opens from a
build artifact on a machine with no network. It leads with a one-line header
bar naming the subject, the source, the depth, and the object-type filter, with
the file, its sha256, its container generation, and the coverage under Details.
The tree on the left roots at the package's subject and groups the inventory
beneath it by object type, folded, and says that it carries no hierarchy: a
package proves membership and not containment, so the page does not arrange one.
The selected object is on the right: its identity, its properties, a variable's
grouped settings, a data file's mappings, a code body with its origin, and at
detailed depth the wording as flowing text, with each variable reference linked
to the variable it names. The overview pane carries the inventory counts, the
data files, and what the document does not carry; every availability declaration
is shown as such rather than blending into real emptiness. Without script the
page still reads: the panes stack in document order and the tree is native
`<details>`.

The page is the shared rendering, and `ccmlens-design app state --output html`
writes the identical page from a repository, where the tree is the design
hierarchy and a document, page, or section carries a Contents reading view.
`--compact` shapes the JSON document and is refused beside `--format html`.

### What it does not accept

There is no `--type`. A narrowed document would claim to be the design state of
a package while describing part of it, and the contract has no member that could
say so. Narrow a report instead.

## Current boundaries

Read in full:

- object inventory and report ordering
- object identity: `oi` is read from the catalog row
- known type mappings
- early-header metadata
- tagged application-path extraction
- compiled code and function argument lists, read from each object's own record
  and checked against the local id the record names
- stored Design source for formulas and functions, which binds in every stored
  representation
- grouped variable type, format, calculation, validation, lookup, placeholder,
  interactive, and privacy settings, structurally read from the variable record
- Message paragraph block formatting and styled runs, read from the direct
  text-body payload through the readers this tool shares with the design CLI

Partial areas:

- deeper parent/child reconstruction. The catalog states no parent: its `owner`
  column is a user name. The counted list on `Document`, `Message`, `Page`, and
  `Section` rows is jurisdiction metadata containing effective date, expiry
  date, and jurisdiction OI, not containment. The source of package containment
  remains unknown.
- the author of text a page wrapper reaches through a logical-content root. The
  stream reads whole and is published as `composed_text_blocks` and
  `composed_text_runs`; only its attribution to an owner is not established. The repository
  separates page-owned components from library-component placements, and neither
  survives packaging, so such a page reports no `text_blocks` or `text_runs` of
  its own rather than claiming its components' wording.
- variable default collections whose entry layout this reader does not decode.
  `variable_settings.defaults[]` publishes `sequence`, `language_oi`,
  and verbatim `value` where the current reader validates the complete entry
  framing; unresolved entries remain absent rather than guessed.
- the semantic identity of one scalar inside each decoded variable default
  entry. That additional scalar is consumed only to validate the entry's
  structure.
- the word stored where the variable record holds a file-only reference, whose
  meaning is unestablished.
- enumeration values outside the reader's tables.
- the identifier arrays that follow message records.
- full resource payload decoding.
- file formats and mappings this reader does not decode.

Unknown variants remain explicit rather than guessed.

## Exit codes and failures

- `0`: report, diff, search, state, inspect, or version output completed
  successfully
- `1`: input, parsing, encoding, or output filesystem failure, reported with
  `"category": "operational"`
- `2`: invalid arguments or unsafe path combination, reported with
  `"category": "usage"`
- `3`: `diff --fail-on-change` found object or subject differences, or could
  compare nothing at all

Code `3` is a separate code rather than a reuse of `1`, so a CI job can tell a
detected change from a failure to read a package. Overview differences alone do
not produce it. It is a result, not an error, so it writes no error document.

### The error document

Standard output is reserved for the report or the diff, so a failure never
writes there. A caller may pipe standard output straight into a decoder and rely
on a document there meaning the run succeeded.

With `--format json`, a failure writes a machine-readable document to standard
error:

```json
{"schema_version":1,"kind":"error","tool_version":"1.0.0","category":"usage","exit_code":2,"message":"--type requires a non-empty object type"}
```

`category` is derived from the exit code, so the two can never disagree; branch
on either. The exit code travels inside the document because a caller reading a
captured stream, a log, or a queued message has the document and not the process.

**Reading it.** The document is written on one line, and it is the last thing
written. Standard error also carries compatibility warnings and unsupported-type
warnings, so the rule is: on a non-zero exit, decode the last line of standard
error. It stays on one line whatever `--compact` says, because `--compact` is
about standard output and an indented document interleaved among warnings could
not be found again.

The shape is decided from the raw arguments before they are parsed, so an
invalid argument list still reports JSON. That is the case where a
machine-readable answer matters most, since the caller passing bad arguments is
usually another program.

A run that did not ask for JSON gets the same `error: ...` line it always got.
`state` is the exception, because it has no text output shape at all: every one
of its failures is the JSON error document whatever the arguments said.

