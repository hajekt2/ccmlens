# Architecture

`ccmlens` builds two read-only command-line tools over one format layer. They
share decoders and published output contracts without one binary importing the
other's packages. This document owns the persistence and entity-semantics
boundaries, the permitted dependencies, and where a decoder belongs.

## The two inputs are the same bytes in different wrappers

Exstream keeps design data in two places.

The design repository database stores it in `CONTENT` columns. A `.pub` package
file stores it in an eArchive container with a header, a catalog, and a declared
row layout.

What both hold is the same stream format. A text box is stored the same way
whether it lands in a database column or in a package. So a decoder written for one input is, up to the wrapper, a decoder for
the other.

Both inputs need a reader for the compiled rule blob, for text drawing streams
with their variable-reference control codes, and for the length-prefixed strings
inside them. Those readers live once in `internal/payload`; the database and
package wrappers live outside it. The package format's graphic wrapper and its
drawing-object base are readers of the stored format in
`internal/pub`, where they belong, because they describe the package container
alone. Decoders are structure-driven: they select a record family from its
structure rather than from a fixture name, sample hash, or measured size. The
packaged form of a drawing object is also read through the shared payload reader
so a page's text boxes reach the same text reader a message's do.

## Persistence and entity semantics

**Shared persistence** is common schema knowledge, typed database values, and
bounded reads. Sharing a SQL client alone does not make two
callers agree about an object.

**Shared entity semantics** is one authoritative implementation of identity,
explicit version-selection policies, relationships, `CONTENT` interpretation, and
read behavior. Repository identity includes object kind or table,
OI, and, for versioned rows, VERSION. Relations retain owner version and table
number where applicable. Readers reuse these rules through `internal/designmodel`,
while source-specific formatting stays in projections.

`internal/designmodel` owns the kind identity registry: public kinds map to their
physical tables, with aliases and subtype selectors. Startup validation rejects
ambiguous names, missing tables, and unintended overlaps. Every command reads and changes nothing.

`internal/catalog` supplies the registered storage edges in reader-coverage order.
Resource endpoints bind forward reads and reverse uses; unknown
endpoints stay unknown. Role labels, selection, caps, and policy remain
caller-specific.

Stored and effective values are separate facts. A loader retains NULL, empty
text, whitespace, unknown codes, and opaque bytes. A read rule may show a default
or normalized value, but that does not change the stored fact. Read responses
and complete stored rows can have different shapes. The design-state document is
deliberately lossy and is never a copy of repository rows.

Version policy must be explicit at each call boundary. The shared read-selection
policy preserves intentional differences:

| Caller | Intentional selection behavior |
| --- | --- |
| Application, document, variable, section, page, paragraph, and named-flow descriptions, discovery, and approval dependencies | Latest or strict approved selection; approved requires the approved status without fallback, and a versionless row carries no approval state. |
| Generic model and reference header loads | Latest or approved-with-fallback; approved falls back to latest and marks an approved version missing. Versionless rows and library rules do not filter status. |
| Variable settings and application, document, section, and message owner rows for state and relations | Exact `(OI, VERSION)` selection from the pairs already named by the snapshot or relation; do not reselect latest. |

These are intentional contracts, not one interchangeable meaning of `approved`.
Share policy implementation while preserving each caller's absence, ordering,
fallback, and diagnostic behavior.

## Package responsibilities and dependencies

Here, shared persistence and semantics means shared across the read surfaces, not
across both binaries.

| Package | Responsibility and boundary |
| --- | --- |
| `internal/database` | Connections, drivers, SQL dialect, low-level query and schema mechanics, and target identity. |
| `internal/catalog` | Generated schema, logical types, keys, versioning, table numbers, and relation metadata. Schema facts, not defaults. |
| `internal/rowstore` | Typed values including NULL, predicates, projected reads, and complete rows. Read presentation text does not affect equality. Physical binding, comparison, bounded queries, isolation, and schema closure stay in backend adapters and the shared SQL store. |
| `internal/designmodel` | Shared entity loaders and rules, projected read headers, and explicit selection policies. |
| `internal/exstream` | Read-only descriptions, traversal, settings, and state projections, plus pure `CONTENT` adapters. It issues no raw SQL. Output DTOs stay separate from stored rows. |
| `internal/designstate` | Shared design-state output contract, deterministic ordering, validation, absence declarations, and paragraph projection. No database loading. |
| `internal/jsonstream` | Writes one JSON document one member at a time so a large document is not resident twice on its way out. Shared because both CLIs publish such documents, and the layout stays byte-identical to `encoding/json` in both. |
| `internal/cli` | Command parsing, composition-root wiring, and output rendering. |
| `internal/payload` | Format serialization and common format and enumeration knowledge. Source wrappers remain outside it. |
| `internal/pub`, `internal/packagecli` | Package container, resolution, report projection, and command handling. No design persistence imports. |

Permitted direction, with arrows meaning imports or calls downward:

```text
cli -> exstream projections -> designmodel -> rowstore -> catalog
cli -> designmodel, rowstore adapters
exstream projections -> designstate -> payload
exstream / pub -> payload                 (source-specific wrappers)
packagecli -> pub -> designstate          (no design-owned dependency)
```

`rowstore.ReadStore` composes the required store-level read ports, including
physical reads and table inspection. Model construction and backend constructors
use this interface, and production adapters assert it at compile time. Wrappers
embed it once so every port forwards. Component, variable usage, and
tree-resource ports remain separate families.

`database.Dialect` owns transport parameter markers separately from SQL syntax.
The reader and row-store adapters reuse its quoting, limits, and payload-size
expressions. Changes
preserve published stdout bytes, exit codes, and error categories; diagnostic
error text may change.

Schema-cache mechanics live in `rowstore.PhysicalSchema` and column inspection
lives in `database.InspectPhysicalColumns`. Reader and model instances keep
separate cache lifetimes. Column inspection inside a
read transaction uses that transaction's connection, without the pooled cache.

Keep SQL and backend value encoding in adapters and their low-level `database`
helper. Shared entity loaders select and interpret through ports. Projections may
format but must not independently reinterpret the same object in SQL enrichment,
Go state construction, and verification.

The two command package sets stay separate: each binary imports its own
packages and the shared format and contract packages listed above, never the
other CLI's packages.

## Where a new decoder belongs

Ask what the code is reading.

If it reads a structure the format writes, it belongs in
`internal/payload`, even when only one CLI needs it today. If it reads the
container around those structures, or presents them, it belongs in `internal/pub`
or `internal/exstream`.

The test for the first case is whether the reader would still be correct if the
same bytes arrived from the other source. A text drawing reader would be. A
catalog-pointer walk would not.

### Object type identities

`payload.ObjectTypeMappings` builds repository table-number and package-report
label lookups from one table. An absent repository table or report label
stays absent. Each caller receives independent maps. Package report order,
unreported and unsupported classes, and the two public JSON label overrides
remain package policy. The kind manifest reads the design model identities; its
classification, aliases, versioning, and subtype selectors remain repository
policy. The contract's singular object vocabulary remains in `designstate`.

## The one real difference: character width

The archive writes strings at one of two character widths, and the width is not
in the stream, so neither form can be inferred from the bytes alone.

The database payloads the design CLI reads are wide throughout: every string in
a database payload carries the width tag, so `payload.Cursor` decodes UTF-16LE and
refuses a non-empty untagged string rather than guessing.

Package payloads are not always wide. The package parser handles this by walking
a record at both widths and requiring exactly one to consume its fields exactly.

This is why the shared cursor takes the width as an explicit mode rather than
assuming one. A decoder states the field order; the caller, which knows where the
payload came from, states the width. `internal/pub` still tries both widths and
requires exactly one to consume a record's fields exactly, because for a package
that is the only way to find out.

Two things follow from the width that are easy to get wrong.

A character count bounded against the remaining payload has to be multiplied by
the width, not by two. Assuming two rejects a narrow string that fits.

Single-byte strings are in the Windows ANSI code page, not Latin-1. The two
agree except on `0x80`-`0x9f`, where CP1252 keeps the curly quotes, dashes, and
ellipsis that occur throughout correspondence wording. `payload.DecodeANSI` is
the one decoder for this, and reading those bytes as Latin-1 would turn them into
C1 control characters.

## What this buys

Sharing the decoders does more than remove duplicate code.

The package format boundaries are maintained in the package command reference
rather than duplicated here. When one of those boundaries concerns a class
`internal/payload` already decodes for the database side, decoding it on the package side is often a matter of routing.

The drawing-object classes are the counter-example, and they mark the limit of
that argument. A packaged drawing component stores a child's nested record in a
packaged form, while the design repository form stores the plain database form.
The packaged form includes the reference id, the floating-point members, the
inline usage rule and reference name, while the plain form omits them and
chooses between a length-prefixed string and four skipped bytes. The whole family
therefore has a second on-disk form.

The class being shared is not sufficient; the serialized form has to be shared
too. Where a class has one form, a decoder moved here serves both inputs. Where
the format has two forms, the shared reader needs both arms before either CLI
can route to it. The two arms are deliberately separate readers rather than one
reader behind a flag. The two forms differ in length as well as in content,
because one form omits fields rather than writing them, so a single reader that
is wrong in one arm can still look right in the other.

The text drawing class is the one class in the family the two forms genuinely
share, and it is read once: its single package-form difference is a revision
note's two words behind the archive's wide-string flag, which is the archive's own
state and is expressed against the cursor's character width rather than
duplicated into a second copy of the class.

Because one decoder serves both inputs, the same application can be decoded from
its database snapshot and from its `.pub` export, and the two results compared.
Where they agree, two independently produced files state the same design.

`internal/pub` holds a stricter standard than the rest of the repository. Nothing
in the package report is inferred. Every value is read from structure the format
declares or reported as unknown, and every decoder selects what it reads from
the stored structure.

## Where the two CLIs meet

Nowhere, in production code: each binary imports only its own packages and the
shared format and contract packages listed above. Both CLIs emit the same
design-state document, so a repository state and a package state can be compared
in one vocabulary.

## Shared format knowledge

The two producers read one set of format enumerations from `internal/payload`.
The variable calculation-method, compute-time and related tables live there, bound
to the stored DTD position by position, so a repository state and a package state
use one label for the same stored code. A deliberate display rename is declared in
that binding rather than duplicated in a producer.

Paragraph formatting uses the same layering. The five paragraph label tables live
in `internal/payload/paragraph.go`, bound to the DTD and pinned positionally for
the values the DTD does not declare. The design-to-layout unit conversion is
`payload.LayoutScaler`, whose constructor is the single place a conversion can be
refused. `designstate.ProjectParagraph` turns a decoded paragraph value into the
contract's block or states the reason it will not; both CLIs call it and each adds
only the members its own report shape carries beyond the contract.

`designstate/enums.go` holds the `Label` lookup that turns a stored code into the
label of its table. A code outside the table resolves to no label rather than a
guess.

### What internal/designstate owns, and what it does not

`internal/designstate` owns the contract's construction rules: total ordering in
one place, validation that refuses rather than repairs, and byte-stable
round-tripping. It also owns two rules about how a document comes to exist,
because both are facts about the contract rather than about either source.

The first is which member of a colour its kind selects. The invariant is enforced
by the contract constructors, so an `rgb` value cannot carry a `cmyk` member and
an absent channel is reported as absent rather than filled by a producer.

The second is which path a producer declares an absence at. The shared paths are
issued as constants from `designstate/build.go` and validated against the contract
types. A producer that stopped declaring a path, or two producers declining the
same absence at two different paths, is rejected rather than silently accepted.

What is deliberately not shared is the source-shaped work. A repository resolves
objects through SQL closure and a package through catalog resolution; those are
two things, and a fact one source stores and the other does not is not a
construction rule. Font and run construction stay with their producers for the
same reason: the two sources store different amounts of a font, so a shared constructor there would be a
field copy with the differences passed in as arguments.

### Shared variable-settings fields

`designstate` owns the seven common settings field lists. Named types in
`internal/pub` retain the published schema definition names. The shared count
fields accept `uint32` for package records and `int64` for the design-state
contract. Type and calculation groups embed the common fields after their
contract-only members, retaining JSON field order. Validation references remain
separate because the package edge has optional unsigned OI and name members while
the contract uses a reference.

Each source still converts its own values. Package settings retain empty strings
in reports and omit them in states; repository descriptions retain raw codes and unread-column markers. `designstate.SettingsGroup` owns the common rule that a
zero-valued group is omitted. Stored model scalars and public description DTOs
remain separate from the contract because their absence rules differ.

### Shared run projection and signatures

`designstate.ProjectRuns` walks a decoded text body and validates each font and
colour assignment once. Source callbacks resolve catalog or repository
references and retain their report shapes and refusal policies. Both readers
still reject the complete collection when any run fails.

`designstate.BlocksSignature` keeps two collapse encodings,
including the repository's unit member. `RunsSignature` shares the repository
wording and reference prefix between authored and composed keys. The package run
signature remains separate because it keys flat report fonts and colour channels,
while repository keys carry resolved contract references and font properties.

`payload` owns the common block, variable, and anchor controls. The package's
permissive wording scan and the complete body reader retain their different
position thresholds, so exporting the controls does not widen body decoding.
