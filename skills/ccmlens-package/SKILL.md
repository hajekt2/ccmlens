---
name: ccmlens-package
description: 'Use `ccmlens-package` to inspect compiled OpenText Exstream `.pub` packages: object inventory, overview, variable settings, data-file mappings, formula, function, and rule source, paragraph wording, version, and diff. Search for text, variables, or logic; diff two packages or a package against a saved JSON report or design-state document. Use whenever a `.pub` is involved, even when the user never names the CLI. No database or Exstream installation is needed. For pipelines, use its JSON output, capability discovery, and published JSON Schema.'
---

# ccmlens-package

`ccmlens-package` reads a compiled Exstream `.pub` package and produces either a
text report in the layout of Exstream's own exported package report, or
structured JSON of the same normalized model. It never modifies the input. It is
read-only and has no runtime dependencies - no Python, no Java, no Exstream
install.

A `.pub` is often the only artifact available: a package handed over for a
deployment, attached to a ticket, or pulled from a production drop folder, with
no access to the Design repository that produced it. This CLI answers questions
about it without guessing.

If the user has repository access instead of, or as well as, a package,
`ccmlens-design` is the richer surface. The package tells you what was actually
shipped; the repository tells you what the design currently is.

## Invocation

One argument, the package path. Options may come before or after it. The
subcommands are `diff`, which takes two inputs, each a `.pub`, a JSON report this
tool wrote, or a design-state document; `inspect`, which reports what a file is
without refusing one it cannot parse; `search`, which takes a term and a package
and reports which fields of that package contain it; `state`, which emits the
package as a design state; `capabilities`, which reads nothing and publishes the
operations, JSON contracts, and support status for package generations; and
`contract`, which reads nothing and describes the JSON this build writes.

```bash
ccmlens-package --version
ccmlens-package SampleLetters.pub                                   # text report
ccmlens-package SampleLetters.pub --format json                     # structured JSON
ccmlens-package SampleLetters.pub --format json --json-mode detailed
ccmlens-package diff old.pub new.pub                                # what changed
ccmlens-package diff baseline.json new.pub                          # or against a saved report
ccmlens-package inspect SampleLetters.pub                           # what is this file
ccmlens-package search "customer id" SampleLetters.pub              # where does this appear
ccmlens-package search --format json --type Variable "currency" SampleLetters.pub
ccmlens-package state SampleLetters.pub --depth detailed            # comparable design state
ccmlens-package capabilities --format json --generation 1606070     # automation contract and support
ccmlens-package contract list                                      # what shape is the JSON
```

**If a package is rejected, run `inspect` before concluding anything.** The
default report has to refuse what it cannot read correctly; `inspect` does not,
and it tells you the Exstream version, the container layout, and the actual parse
error. Never report "the package could not be read" without it.

| Flag | Effect |
| --- | --- |
| `--format text\|json` | Primary output. Default `text`. `diff` also takes `markdown` (review document) and `html` (self-contained review page). |
| `--json-mode standard\|detailed` | `detailed` adds `code`, `code_origin`, `arguments`, `argument_details`, `text_content`, `text_blocks`, `text_runs`, `composed_text_blocks`, and `composed_text_runs`. Default `standard`. |
| `--type <ObjectType>` | Include only that exact type. Repeat for a union. Case-sensitive; quote types with spaces. |
| `--offset <n>` / `--limit <n>` | `search` only. Zero-based offset, positive limit, default `0` and `25`. The document answers `has_more`. Offsets stop at 10,000 and limits at 1,000. |
| `--compact` | One-line JSON instead of indented. |
| `--out <path>` | Write the primary output to a file. |
| `--json-out <path>` | Additionally write JSON to a file. |
| `--depth standard\|detailed` | `state` only. Same two depths as `--json-mode`. Default `standard`. |
| `--fail-on-change` | `diff` only. Exit `3` on object differences, subject differences, or no comparable fields; a partial no-difference comparison does not gate. |
| `--include-unchanged` | `diff` only. Emit a finding per unchanged object as well. |
| `--include-full-values` | `diff` only. Carry both sides' whole lists beside a delta change in the JSON. |
| `--lineage` | `diff` only. Required whenever either side is a design-state document. `same-lineage` when both documents come from one repository lineage; `unrelated-lineage` when they do not. |
| `--population` | `diff` only. Required whenever either side is a design-state document. `same-population` when both describe the same set of objects; `intersecting-populations` when an object only one side holds may be outside the other's scope. |

In `diff`, `--json-mode` selects what is **compared**, not only what is printed,
so it changes the text diff too.

The CLI refuses to overwrite an existing output file, refuses an output path that
aliases an input, and refuses `--out` and `--json-out` aliasing each other. Alias
detection follows symlinks and hard links. When rerunning, remove or rename the
previous output rather than expecting a clobber.

Exit `0` on success, `1` on a parse or read failure including a file that is not
an Exstream package, `2` on an argument error, and `3` when `diff
--fail-on-change` found object or subject differences or could compare no fields.
A partial comparison that found no difference does not gate. With `--format
json`, a failure also writes a machine-readable reason as the last line of
stderr.

## Two things to get right before you run it

**Output can be large.** A single ordinary package can be hundreds of kilobytes
in text, JSON, or detailed JSON. Do not let that land in your context. Write it
to a file and query the file:

```bash
ccmlens-package SampleLetters.pub --format json --json-mode detailed --compact \
  --out /tmp/pkg.json
jq -c '.overview, .summary' /tmp/pkg.json
```

`--type` is the cheapest narrowing when you already know what you are after, and
it applies to both formats while preserving report order:

```bash
ccmlens-package SampleLetters.pub --format json --type Variable --type Function --out /tmp/vars.json
```

**Detailed mode is customer data.** It contains proprietary formulas, functions,
rules, local file paths, data mappings, and the literal wording of customer
correspondence. Use `standard` when the inventory is the question. When you do
need `detailed`, keep it in files, quote only the fragments the answer requires,
and do not paste bodies wholesale into a report, an artifact, or anything that
leaves the user's machine.

## Reading the JSON

`schema_version` is currently `6`. Top level: `kind` (always `package_report`),
`json_mode`, `tool_version`, `file`, `sha256`, `object_types` (only when `--type`
was used), `overview`, `format`, `summary`, `warnings`, `unsupported_types`, and
`objects`.

The envelope exists so a saved report can be trusted later: it says what it is,
how deep it goes, what it covers, which package bytes it describes, and what was
left out. **A report from another `schema_version` is rejected by `diff`, not
silently read** - regenerate it.

When you need a payload's exact shape, ask the build in front of you rather than
inferring it from one package:

```bash
ccmlens-package contract list
ccmlens-package contract show package_report
```

`contract show` prints a JSON Schema 2020-12 document generated from the types
that build serializes. It needs no package, so it works before you have one.
`contract list` is the complete document inventory. Its automation documents
include `capabilities`, `package_report`, `package_search`, `package_inspection`,
`error`, `design_state`, and `design_state_diff`.

`design_state` is the shared contract, not this CLI's own: both CLIs emit it so
that a compiled package and the repository it was built from can be compared in
one vocabulary. Reach for `state` when the question is what changed between a
design and a deployed package and read its `availability` list before concluding
anything from a missing field. A package declares what it cannot carry
(`not-in-source`) and what this build does not read yet (`not-decoded`), and only
a path that list does not name is a real emptiness.

Two properties of the schemas to remember:

- They are **open**. Unknown properties are allowed on purpose, because a minor
  release may add optional fields. An unexpected field is not an error.
- **Required does not mean populated.** A required member is always present but
  may be `null`.

`overview` is read from declared structure: the fixed header, the application
record it points at, the application path block, and the catalog header. Unknown
values are `null`, not omitted.

```json
{"application": "SampleLetters",
 "application_path": "Applications/Letters",
 "application_revised": "03/16/2026  13:06",
 "application_version": "1",
 "created_by": "user",
 "creation_date": "07/25/2026  22:00",
 "design_manager_version": "1606070",
 "package_as_of_date": "07/25/2026  21:59",
 "package_object_version": "WIP for all users"}
```

`format` says which Exstream generation the package is and what this build reads
from it. It matters because **an absent field means different things on different
generations**. A `Rule` with no `code` in a `16.06` package has no code; the same
object in an `8.06` package might, and the object does not say so on its own.
Check `format.decoders` before reporting anything as missing.

```json
{"label": "8.06", "design_manager_version": "806102", "support": "partial",
 "decoders": {"inventory": "supported", "variable_settings": "unsupported", "code": "unsupported",
              "text_content": "supported", "text_blocks": "supported", "file_info": "unproven"},
 "note": "inventory, paragraph wording, and formatted text read; variable settings and code do not read, and file information remains unproven"}
```

`support` is `validated` only for `1606070`. `decoded` means everything reads
but the generation has no full row-level check. `partial` means at least one
decoder lacks full support. `unrecognized` means the exact version is
absent from the format table. The package may read perfectly, and nothing is
claimed either way.

A decoder marked `unproven` is **not** a weaker `supported`: this build states no
support for it on that generation, so neither success nor failure is established. Do not
report `unproven` as "not supported".

Only exact versions in the format table carry these claims. Do not generalize
from one format-table entry to its whole release line. Use `capabilities --format json
--generation <version>` for the running binary's assessment.

`package_object_version` is an **approval state, not a version number**. Its nine
values are `WIP for user`, `WIP for all users`, `Approved only`, `Submitted for
user`, `Submitted or Approved only`, `Rejected for user`, `Rejected for all
users`, `Version label`, and `Custom approval state`. Four of them take a user
name or version label in Design Manager; the package does not contain that name.
Do not invent it.

`summary` has `object_count` and `counts_by_type`. When the selected inventory
contains `Variable` objects, it also has `variable_defaults` with declared,
decoded, unavailable, and unknown default-entry counts. Every object has
`object_type`, `name`, `oi`, `version`, `last_edit_iso`, and `owner`. Versions are
numbers and may carry a two-digit minor part such as `1.02`; types that report no
version, `Font` among them, carry `null`. `last_edit_iso` is empty when the stored
timestamp is zero. Objects appear in the package's own order.

`owner` is a Design Manager user name, not an object parent. The counted list on
`Document`, `Message`, `Page`, and `Section` rows is jurisdiction metadata, not
containment. Each entry carries an effective date value, an expiry date value,
and a jurisdiction OI. Do not report that list as parent or child relationships.

Two types will not look like the rest, and neither is a defect:

- **`Image`** is a stored resource, not a design object, but its inventory rows
  are reproduced in both JSON and the text report. Its `name` is the stored
  row name, an image id and the resource name, and it reports no version and no
  timestamp. A batch package can hold thousands of them; `counts_by_type` is
  where you find out before you print anything.
- **`Bin Contents`** is the paper bin definition an output device points at. It
  is a real object and `--type "Bin Contents"` selects it, but Exstream's own
  report has no section for it, so it appears in the JSON inventory and never in
  the text report. **Do not read its absence from a text report as proof the
  package has no bin definitions.**

`Variable` objects also carry `data_type`, `calc_method`, `compute_time`,
`post_sort`, and grouped `variable_settings` in every mode. The grouped object
has `type`, `format`, `calculation`, `validation`, `lookup`, `defaults`,
`defaults_declared`, `defaults_unavailable`, `placeholder`, `interactive`, and
`privacy` sections. These are the stored DTD tokens, including its
spelling of `data-aggregration`. **`calc_method: "formula"` is how you identify
a formula variable** - it coincides with the presence of `code`, so it is the
reliable check rather than checking whether a body happens to be there.
`compute_time` says when that formula runs; `as-needed` is the default.

`variable_settings.defaults` contains decoded entries in stored order. Each entry
proves `sequence`, `language_oi`, and the verbatim `value` string.
`defaults_declared` is the package record's declared entry count when the count
is structurally bounded. `defaults_unavailable` is the undecoded suffix count and
is omitted when zero. For a bounded record, `defaults_declared` equals the
decoded entries plus `defaults_unavailable`. If the count or entry framing cannot
be validated, entries are omitted rather than guessed and the object declares
`availability` for `variable_settings.defaults` with state `not-decoded` and a
reason. The summary's `variable_defaults_unknown` counts Variable records whose
default count was not bounded.

In `detailed` mode:

- `code` on formula, function, and rule objects is what the author typed, with
  comments, indentation, and declared local types intact.
- `code_origin` says which body you got. `stored_source` is the package's own
  Design source. `reconstructed` means it was rebuilt from the compiled block,
  which happens mainly for rules built with the condition editor because there is
  no typed source to store. A reconstruction is an approximation: comments and
  formatting are gone, and boolean literals and string concatenation are not
  always recovered exactly. **Say `reconstructed` out loud when you quote such a
  body.**
- `arguments` on functions is the declared argument names in order.
- `argument_details` on functions is aligned one-for-one with `arguments` and
  carries the raw `pass_method_code` and `data_type_code`, their decoded labels
  when known, `is_array`, `is_optional`, and the verbatim `default_value` string.
  Pass-method labels are `by-reference` and `by-value`. Unknown numeric codes
  remain in their raw code fields without a guessed label.
- `text_content` on message, page, and page-template objects is an array of
  strings, one per content stream, with inline variable references rendered as
  `{VariableName}` and run boundaries as line breaks. Duplicate identical blocks
  are collapsed per object.
- `text_blocks` on Message, Page, and Page Template objects is the paragraph
  formatting: `align`, the indents and spacing, `line_height`, `line_spacing`,
  and `list_type`, in the layout units named by `unit`. A bullet or number
  paragraph also carries `numbering` with its `value`, `counter`, and `level`,
  plus `type` and `count_mode` on a number list.
- `text_runs` on Message, Page, and Page Template objects is that wording broken
  into styled runs. Each run carries `kind` (`literal` or `variable`), its `text`
  or the referenced `variable` name, the `font` it is drawn in as the name of a
  package `Font` object, and its `color`. **A variable run reports the variable's
  name and no text on purpose** - the characters stored beside a reference are
  the designer's sample value, not wording. `color` is `rgb`, `cmyk`, or
  `named-color`. A decoded `named-color` carries `named`, the palette entry's
  name the run's one-based ordinal selects; when the Named Colors record did not
  decode, `named-color` carries no value. The palette is reported on the
  package's one `Named Colors` object as `named_colors`.
  A run can also carry `script`, `usage_rule_index` and `usage_rule_oi`,
  `link`, `line_breaks_before`, `line_breaks_after`, `page_breaks_before`,
  `page_breaks_after`, `tabs_before`, `tabs_after`, and the `format` of one variable use. A part of a paragraph
  with its own rule is shown only when that rule holds, so quote the rule
  beside the wording. A run with `repeats_wording` belongs to a box that
  repeats an earlier one with other details: skip it when you read or count the
  wording. A run with `details_status` `unknown` has details that could not be
  read.
- Page and Page Template `Contents` use a packaged graphic wrapper. Its direct
  text-box children and current packaged table cells are read through the same
  text-body reader as Message objects, so they can contribute `text_blocks` and
  `text_runs`. `composed_text_blocks` and `composed_text_runs` carry the
  flattened stream consumed by composition. If the wrapper crosses a
  logical-content root, the stream is still reported as composed text, but the
  author's own `text_blocks` and `text_runs` are withheld because the package does
  not preserve authorship at that boundary. A wrapper that stops at an unsupported
  child, or a text box that cannot be projected as a whole, declares the affected
  text path `not-decoded` rather than emitting partial formatting. **Do not read a
  missing entry as a plain paragraph.**

`availability` is an object-local list of paths whose absence needs an
explanation. `not-decoded` means the package carries the field but this build
could not prove or read it. `not-in-source` means the package does not carry that
fact, such as authored text past a logical-content root. An absent availability
entry is not permission to infer a value.

`file_info` on `File` objects carries `file_type`, `format`, `datasource`,
`encoding`, `delimiter`, `root_path`, `source_path`, `datamap_path`, and
`mappings`. Mapping entries identify a field by its position in the file's
complete declared field list, so record and columnar entries use ordinal paths
such as `1`; `layout` identifies the owning record. Sample or template strings
never enter the path. An XML mapping with `attribute` reads that attribute of the
element at `path`, not the element's text.

## Comparing two packages, or a package and a saved report

Never hand-roll a comparison out of two JSON reports when `diff` will do it.

**Either side may be a `.pub` or a JSON report this tool wrote**, or a design-state
document from either CLI. The kind is detected from content, not the file name.
This is how a baseline survives without the package - archive one report per
release and diff later releases against it. Where a side came from cannot change
the answer: a package and its own stored report compare as identical, because the
report JSON *is* the projection the comparison runs on.

```bash
ccmlens-package diff old.pub new.pub                                 # text summary
ccmlens-package diff old.pub new.pub --format json --compact --out /tmp/diff.json
ccmlens-package diff old.pub new.pub --json-mode detailed            # also compare code and wording
ccmlens-package diff old.pub new.pub --format html --out review.html # one-file review page
ccmlens-package diff old.pub new.pub --type Variable --type Rule     # narrow both sides
ccmlens-package diff baseline.json new.pub                           # saved baseline vs package
```

Standard and detailed mode select the depth of the design-state projection and
shared comparison. The shared contract includes variable settings, data-file
mappings, and detailed text blocks where the source declares them available.

**Depth is capped by the shallower side.** A report saved at standard depth never
held code or wording, so `--json-mode detailed` against one runs at standard
depth and says so in `limits`. Check `depth` for what actually ran rather than
assuming you got what you asked for. If you need a detailed comparison later,
save the baseline with `--json-mode detailed` now.

**Scope must match.** A report saved with `--type` describes part of a package;
comparing it with a full one is refused with exit `2`, because everything outside
that scope would read as removed. Pass the same `--type` to `diff` to bring both
sides to the same scope.

**A saved report is refused, not half-read,** when its `schema_version` is not
the current one, its `kind` is not `package_report` (a saved diff passed by
mistake hits this), or its `json_mode` is unreadable. The fix is always to
regenerate the report from the package with this build - say that rather than
reporting the diff as impossible. If the package is gone, the report cannot be
upgraded and the baseline is lost; that is why the envelope exists.

Two sides produced by different builds are compared anyway and warn on stderr.
Mention it when you report a difference, because a decoder change between the two
versions can look like a package change.

**Reach for `--json-mode detailed` whenever the question is "did anything really
change".** A body can change with no version bump and no new timestamp. The
standard comparison can still correctly call the object unchanged; only the
detailed comparison sees the code or wording change.

The result is `kind: design_state_diff` and records the `unrelated-lineage` and
`same-population` judgements used for package-to-package comparison.
`--format markdown` renders it as the review document and `--format html` as one
self-contained review page - verdict and coverage first, the findings as a
collapsible, searchable tree on the left (grouped by object type, since a package
carries no hierarchy), the selected finding with its coloured patch or list delta
on the right. Both are the same rendering the text report is, so a difference
reads identically; `--json-out` still writes the complete record beside either.
Findings are classified `added`, `removed`, `moved`, `property-changed`,
`content-changed`, `unchanged`, or `not-comparable`. Unchanged objects are counted
in `summary` but not listed unless you pass `--include-unchanged`.

**Read `not-comparable` as a real answer, not a failure.** Objects are paired by
`(object_type, name)`, which a real package can repeat freely. Identical objects
inside such a group cancel each other first; what cannot then be paired
one-to-one is reported as `not-comparable` rather than guessed.

A group is **one** finding, not one per object, and it still carries real answers.
Use them instead of reporting "cannot compare":

- `left_count` and `right_count`. **Equal counts prove nothing in that group was
  added or removed** - every object in it was modified. Say that.
- `changes`, for fields holding one distinct value per side. That transition holds
  under every possible pairing, so quote it as fact.
- `changed_fields`, naming every field that differs, including ones with no
  single transition. A field absent from this list did not change, even though
  the objects cannot be told apart.

The only genuinely unknown part is which object maps to which. Say that, and
nothing weaker. `summary.not_comparable` counts objects, so a group reads one
finding while counting every object on both sides.

`summary.verdict` and `summary.comparability` say how much of the comparison
actually happened. `no-differences-found` is the only verdict that means complete
agreement. It requires every achievable field to compare, no field to be
not-comparable, and no contract field family to go entirely unobserved. Two `.pub`
inputs with the same valid SHA-256 and at least one compared field also report
`no-differences-found` even when decoded fields have gaps, because identical
bytes cannot differ. In every other case an achievable or pairing gap produces
`no-differences-among-comparable-fields`, which means that some fields were
unavailable and therefore says nothing about those fields.
`limits` carries the reasons, and `--include-not-comparable-fields` adds them to
each finding.

```bash
# Rank what actually changed
jq -r '.summary' /tmp/diff.json
jq -r '.findings[] | [.classification, .object_type, .name] | @tsv' /tmp/diff.json

# Which fields moved on a given object
jq -r '.findings[] | select(.name == "<Name>") | .changes[] | [.field, (.left|tostring), (.right|tostring)] | @tsv' /tmp/diff.json

# Ambiguous groups, with what is known about them anyway
jq -r '.findings[] | select(.classification == "not-comparable")
       | [.name, .left_count, .right_count, (.changed_fields | join(","))] | @tsv' /tmp/diff.json

# Anything the comparison could not cover
jq -r '.summary.verdict, .summary.comparability, .limits[]?' /tmp/diff.json
```

## Repository design vs the deployed package

This is the cross-source question the shared contract exists for: what changed
between the design in the repository and the package that was actually shipped?
This CLI compares the two without a database, because the repository reaches this
CLI as a design-state document that `ccmlens-design` writes.

```bash
# 1. The repository side, written once by the other CLI at the same depth
ccmlens-design app state <app> --profile <profile> --mode latest --depth detailed --json > repo-state.json

# 2. Compare the package against that document, or against its own stored state
ccmlens-package diff repo-state.json SampleLetters.pub --json-mode detailed \
  --lineage same-lineage --population intersecting-populations
ccmlens-package state SampleLetters.pub --depth detailed --out pkg-state.json
ccmlens-package diff repo-state.json pkg-state.json --json-mode detailed \
  --lineage same-lineage --population intersecting-populations
```

`--lineage` and `--population` are required for this comparison and have no
defaults, because both change the answer and neither document settles them.
`same-lineage` says object ids are the same numbers on both sides;
`intersecting-populations` says an object only one side holds may be outside the
other's scope, which is the normal case here - a package carries encodings, fonts,
and styles the repository state does not, and those count as `out_of_population`
rather than as `added` or `removed`. The other CLI's `app diff <app> --right-state
pkg-state.json --lineage same-lineage --population intersecting-populations` runs
the same comparison.

Read `summary.verdict` beside `summary.comparability`, never on its own.
`field_coverage_percent` is compared fields over every field the contract names;
`achievable_field_coverage_percent` is compared over the ones both sources can
state, and `limits` names the rest. A cross-source run covers most but not all of
the contract's fields, because a package carries no hierarchy and the repository
has no column for some settings, so quote both figures when the answer turns on
completeness.

## What the tool will not tell you, and why that is the point

Nothing in the output is inferred. Every value is read from structure the format
declares, or reported as absent. Preserve that distinction in your answers rather
than filling gaps with plausible guesses.

Known boundaries:

- The report's `Add-in` section is not reproduced. Its catalog type is known as
  `111`, and any such rows are omitted from `objects` and listed under
  `unsupported_types` with a warning.
- Image rows are reproduced, including the names the package stores. Do not treat
  Image as an unsupported type.
- Variable default collections are partially decoded. Use `defaults_declared`,
  `defaults_unavailable`, `summary.variable_defaults`, and object-local
  `availability` to distinguish decoded entries from an unavailable suffix.
- A `named-color` run whose Named Colors record did not decode carries no name;
  the palette entries are reported on the package's one `Named Colors` object.
- The validated baseline is Design Manager version `1606070`, the only version
  whose decoders are all supported. Older packages are read, not
  refused, but how much comes out depends on how old they are. Every report
  carries a `format` block - read it before you answer. If you see a warning about
  the generation, carry it into your answer.
- A catalog type the parser cannot read is omitted and reported as a warning on
  stderr, naming the class where it is known and the numeric type code either
  way. Treat it as a real finding rather than background noise: it means the
  package holds objects this build cannot account for, and a `diff` run emits the
  warning rather than silently treating those objects as absent.

Check stderr. It is empty on a clean run against a supported package, so anything
on it is signal.

## When a run fails

Exit `0` is success, `1` is an input, parsing, encoding, or output failure, `2`
is invalid arguments or an unsafe path combination, and `3` is `diff
--fail-on-change` reporting object or subject differences or no comparable fields.
Exit `3` is a result, not an error, so it writes no error document.

With `--format json`, a failure writes a machine-readable reason to stderr. stdout
stays empty, so a document there always means the run succeeded:

```bash
ccmlens-package --format json /nonexistent/SampleLetters.pub 2>&1 >/dev/null | tail -1
# {"schema_version":1,"kind":"error","tool_version":"1.0.0","category":"operational","exit_code":1,"message":"read package: open /nonexistent/SampleLetters.pub: no such file or directory"}
```

It is one line and it is the last thing on stderr, because warnings share that
stream. On a non-zero exit, read the last line rather than quoting the whole
stream at the user. `category` mirrors the exit code (`usage` for `2`,
`operational` for `1`), so branch on either.

## Recipes

```bash
# What is in this package, at a glance
ccmlens-package SampleLetters.pub --format json --out /tmp/p.json
jq -c '.summary' /tmp/p.json

# Every formula variable, when it computes, and its number format
jq -r '.objects[] | select(.calc_method == "formula")
       | [.name, .data_type, .compute_time, .variable_settings.format.format_type] | @tsv' /tmp/p.json

# One formula's source, and whether it is authored or reconstructed
ccmlens-package SampleLetters.pub --format json --json-mode detailed --type Variable --out /tmp/v.json
jq -r '.objects[] | select(.name == "Customer_Name") | .code_origin, .code' /tmp/v.json

# Which bodies are reconstructions, so you know what to caveat
jq -r '.objects[] | select(.code_origin == "reconstructed") | [.object_type, .name] | @tsv' /tmp/v.json

# Data files and where they read from
jq -r '.objects[] | select(.object_type == "File")
       | [.name, .file_info.file_type, .file_info.format, .file_info.source_path] | @tsv' /tmp/p.json

# Find a phrase, a setting, or a piece of logic without dumping the detailed report
ccmlens-package search --format json --compact "summary" SampleLetters.pub \
  | jq -r '.hits[] | [.object_type, .name, .field, .snippet] | @tsv'

# Page it, or restrict the object types searched
ccmlens-package search --format json --compact --offset 50 --limit 50 "summary" SampleLetters.pub
ccmlens-package search --format json --compact --type Variable "currency" SampleLetters.pub

# All wording the package sends
ccmlens-package SampleLetters.pub --format json --json-mode detailed --out /tmp/d.json
jq -r '.objects[] | select(.text_content != null) | .name as $n
       | .text_content[] | "\($n)\t\(.)"' /tmp/d.json

# Human-readable report for a ticket or handover
ccmlens-package SampleLetters.pub --out /tmp/SampleLetters_report.txt

# Archive a baseline that outlives the package, then compare later releases to it
ccmlens-package old.pub --format json --json-mode detailed --compact --out /tmp/baseline.json
ccmlens-package diff /tmp/baseline.json new.pub --json-mode detailed \
  --format json --compact --out /tmp/diff.json

# What changed between two packages, including code and wording
ccmlens-package diff old.pub new.pub --json-mode detailed \
  --format json --compact --out /tmp/diff.json
jq -r '.summary, (.findings[] | [.classification, .object_type, .name] | @tsv)' /tmp/diff.json

# Gate a pipeline on detected changes or no comparable fields
ccmlens-package diff old.pub new.pub --fail-on-change >/dev/null || echo "changed"

# A review somebody reads: Markdown for a pull request, or one self-contained HTML page
ccmlens-package diff old.pub new.pub --json-mode detailed --format markdown --out review.md
ccmlens-package diff old.pub new.pub --json-mode detailed --format html \
  --out review.html --json-out diff.json
```

## Deeper references

- In a release archive: `README.md` at the root and `docs/package/command-reference.md`.
- In the source tree: `docs/package/command-reference.md`,
  `docs/package/guide.md`, `docs/design-state-contract.md`, and
  `docs/json-contract.md`.
- In the source tree, `schemas/package-cli/` holds the same schema documents
  `contract show` prints. Prefer `contract show` when the source tree and the
  binary could be different builds.
