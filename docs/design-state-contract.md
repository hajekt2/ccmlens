# The design-state contract

One document shape that describes an Exstream design regardless of which of the
two sources it was read from.

The repository database is where a design is developed and a `.pub` package is
what gets deployed, so the useful question before a deployment is what changed
between them. That question can only be asked once both sides answer in the same
vocabulary. This document is that vocabulary.

The shared types live in `internal/designstate`, and the generated schema is
`schemas/design-state/v1/design-state.json`.

Both CLIs emit it: `ccmlens-design app state <application>` emits it from a
design repository, and `ccmlens-package state <package.pub>` emits it from a
compiled package. What each side fills and what it declares unavailable is in
[design/command-reference.md](design/command-reference.md#application-state) and
[package/command-reference.md](package/command-reference.md#the-design-state).
This page describes the document itself and what a consumer may assume about it.

## The envelope

```json
{
  "schema_version": 1,
  "kind": "design_state",
  "tool_version": "1.0.0",
  "depth": "detailed",
  "source": {
    "type": "repository",
    "profile": "local-sqlite",
    "mode": "approved",
    "dialect": "sqlite"
  },
  "subject": {
    "object_type": "application",
    "name": "SampleLetters",
    "oi": 1,
    "version": 100
  },
  "coverage": "hierarchy-and-inventory",
  "nodes": [],
  "objects": [],
  "availability": []
}
```

`kind` and `schema_version` are pinned constants in the schema, so a stored
document identifies itself and a reader can refuse a version it does not know
without parsing the rest.

`depth` is `standard` or `detailed`: code bodies and wording exist in `detailed`
only. A comparison between two documents runs at the weaker of their two depths,
because on the shallower side the deep fields were never produced.

`coverage` states which structural projections the document populates. A source
that can prove containment fills `nodes`; one that can only prove membership
fills `objects`; one that can do both fills both. Saying so at the top means an
empty collection is never read as a claim that the design has no structure.

`source` is the only part of the document allowed to differ between the two
inputs, and validation enforces the either-or.

| `source.type` | Members |
| --- | --- |
| `repository` | `profile`, `mode`, `dialect` |
| `package` | `file`, `sha256`, `format_generation`, `build` |

`mode` is the design CLI's version selector: `latest`, `approved`, or
`version:N`. `dialect` is the driver the repository was read through, because
Access, SQLite, and SQL Server copies of one repository are not always identical.
`sha256` is the digest of the exact package bytes parsed, so a document can be
tied back to its package after both have been stored. `format_generation` is the
container generation the package belongs to; what that generation costs the
document is stated as availability entries, not left for a reader to infer from a
support level. `build` is the package overview's record of how it was built:
`object_version` (`Approved only` or `WIP for all users`), `as_of_date`,
`creation_date`, and `created_by`, which a diff shows beside its inputs and never
compares, because rebuilding unchanged content moves it.

## Export scope

A `scope` member says which documents a document describes. It is separate from
the availability scope described under [Paths and scopes](#paths-and-scopes).

A document that carries no `scope` member describes its subject's whole design.
A document that carries one describes only the documents it names:

```json
{
  "scope": {
    "documents": [
      { "object_type": "document", "name": "Welcome_Letter", "oi": 2 }
    ]
  }
}
```

`ccmlens-design app state <application> --document <name>` produces a scoped
document; the flag is repeatable and the member carries every document it named.
A compiled package is one whole subject, so `ccmlens-package` never sets `scope`,
and validation refuses one that does.

What a scoped document carries:

- the named documents' node subtrees, every node of them, in the contract's order
- the wording those subtrees own at `detailed` depth
- the objects those nodes and their wording reference: the variables their
  wording draws, the rules their placements slot, the library components they
  place, the fonts and named colours their runs use, the data files behind the
  fields those variables map, and the functions a referenced variable's stored
  settings call

What it deliberately leaves out is the application's own inventory. That
inventory is a closure rather than a scope: it holds every variable the
application's data files map, whether or not any named document draws one, and
can be most of the whole-application document's bytes. Carrying it would
reproduce the size problem the scope exists to remove.

### What absence means in a scoped document

In an unscoped document, an object that is not there is an object the design does
not have. In a scoped document, an object or node that is not there is outside
the scope: the document states a part of the design, and an object it does not
carry may be real, may be referenced by something outside the scope, and is
simply not this document's subject. That is why the member is declared rather
than inferred, and why it is one statement about the whole document: a reader
that does not know whether it holds a scoped document would read an exclusion as
a removal.

A consumer therefore compares two documents only when both are unscoped, or when
both name the same documents. Two scopes are equal when they name the same
identities. The shared engine enforces this rather than trusting the caller: it
refuses a scoped document against an unscoped one, and against a different
scope, for either population judgement. Both CLIs reach that one check.

A consumer built before this member existed reads a scoped document as a
whole-application document, because the member is what says otherwise. A scoped
export is therefore handed only to a consumer that knows the member; the schema
publishes it, so a consumer that validates a document against the published
version learns of it.

A scope is a restriction, not a second production path: every node a scoped
document carries is a node of the whole-application document, and every object
it carries either appears there too or is named by the scoped documents'
reference lists. Validation holds the producer to the visible half of that: every
published node must sit under a document the scope names, so a node from another
document cannot leak in.

### The reference closure, and its one reduced field

The reference set is the one `document describe --references` publishes, and a
scoped document carries every object that list names. The objects the list names
are added from the list, with name, oi, and version, and their rows are read
afterwards, narrowed to what the list named.

One field of an added object is reduced and declared. A data file the document
merely maps is carried with its identity, its format, and its paths, and its
mapping body is declared `not-decoded`: that body is the file's own layout,
hundreds to thousands of rows per file, and it is not the document's data-file
inventory. A data file the application itself declares keeps its mapping body
whole. The declaration is per object, so a consumer comparing that member against
a package sees not-comparable rather than a false removal.

A reference the repository does not resolve to an identity at all, no oi or no
name, is refused rather than dropped, because a scope that silently leaves out an
object its own reference list names is the failure this mechanism exists to
prevent.

## Identity

Every object and every hierarchy node carries the same four members.

```json
{ "object_type": "variable", "name": "Customer_Name", "oi": 1, "version": 100 }
```

An object appears **once** per document. `(object_type, oi)` is the pairing key,
so a row a walk reaches by more than one route is still one object: it is
emitted once, and `nodes[]` carries every placement. A node's identity is the
object's class for the same reason: the role is the node's position and its
properties, so a consumer can follow a node to the object it places.

`oi` is the repository object id and it is the primary pairing key. It is the
same number on both sides: a package catalog row's local id is the database OI
the object was built from. Pairing by OI is what makes a rename reportable as a
property change rather than as a removal plus an addition.

**OIs are meaningful within one repository lineage only.** A database and the
packages built from it share a lineage. Two unrelated repositories do not, and
their OI spaces collide freely, so a consumer comparing across lineages must pair
by name and path instead. Nothing in the document decides this for you: `source`
carries what you need to judge it, and the judgement is the caller's.

`version` is **integer hundredths**. Design version 1.00 is `100` and 2.05 is
`205`. The repository stores hundredths and a package catalog stores the same
number as a version multiplied by 100, so the two are one fact written twice, and
the contract normalizes to the integer because it is exact.

### Object types

`object_type` is lower case with underscores, singular, and named after the
design object rather than after either reader's internal label.

It is not decoration. It groups the inventory, it orders it, and it is half of
the name-and-path fallback a consumer uses when two documents come from
unrelated repository lineages and their OI spaces cannot be trusted. Two
producers writing different words for one design object class would leave OI
equality as the only thing that ever pairs, which is the case the fallback exists
for.

The words both sources are known to share are constants in
`internal/designstate`: `application`, `document`, `page`, `page_template`,
`section`, `paragraph`, `message`, `view`, `library_component`, `variable`,
`rule`, `function`, `data_file`, `output_device`, `field`, `barcode`,
`search_key`, `font`, `named_color`, `language`, `locale`, and `package` for a
package document's own subject.

A class this list does not name is not dropped and not renamed. It is written
through `designstate.ObjectTypeFromLabel`, which lower-cases a source label and
turns every run of non-alphanumeric characters into one underscore, so `Page
Template` becomes `page_template` and an unlisted class still arrives spelled
the same way from either side.

Two classes deliberately do **not** share a word. A repository resolves a named
colour to one object per colour and reports `named_color`; a package holds one
`Named Colors` palette object and reports `named_colors`. They are different
objects, and forcing one word on them would pair a palette with a colour.

#### One table, three classes

`page`, `paragraph`, and `message` are one repository table. `MESSAGE` stores
every page, every paragraph, and a third message class, and `MSGPAGETYPE` is the only
column that says which a row is.

That matters because neither producer can name such a row from where it found
it. A repository walk reaches the same row as a page under a document, as a
paragraph under a section, as a bare reference in an inventory, and as the target
of a preview view; a package labels it from the catalog type stored with it.
Naming it by the route is how one design object came to carry two words: the same
OI and the same name arriving as `paragraph` from one source and `message` from
the other, so that it never paired and its wording could not be compared.

The word follows the DXF export, because it describes design objects rather than
a deployment inventory, and it names one element per class:

| Stored page type | DXF element | `object_type` |
| --- | --- | --- |
| 8 | paragraph | `paragraph` |
| 0 | message | `message` |
| anything else | page | `page` |

A **view is a role, not a class.** The object behind a preview view is a
`MESSAGE` row or a `PAGETEMPLATE` row, and only the view's own target table says
which, because the two tables number their objects independently. It is published
as the class of the row it names, and the role stays visible as the node's
position and its `role`, `target_kind`, and `target_table` properties. There is
no `view` object type.

A package catalog labels a page 24 and everything else in the message table 21,
so it cannot separate page type 0 from 8. A type 21 row is published as
`paragraph`. A row of that third class is therefore `message` from a repository and
`paragraph` from a package and does not pair; it is left unpaired rather than
aliased, because an alias would name a class after one it is not.

The design CLI's own commands are unchanged. `app content-tree`, `app report`,
`app describe`, and `app diff` speak about an object's role in the hierarchy, so
a paragraph inside a section is a paragraph. The reconciliation is the
design-state projection's, where one vocabulary applies.

#### One class with no name

Every other class answers with a stored name. A **font** does not: `FONT` carries
`FACENAME`, `POINTSIZE2X`, `BOLD`, and `ITALIC` and no `NAME` column, and a
package catalog row carries the same four fields. Both sources therefore render a
name.

The label is one rule, the one the package object index uses. The shared font
label writes the face, the point size with a `pt` suffix, `Bold`, and `Italic` in
that order where the flags are set, and the angle list, which is empty and still
written: `Arial 6pt ()`, `Arial 9.5pt Bold Italic ()`, `Arial 12.5pt ()`. Both
sources use the same rule, so a font read from either side renders one label.

A font's name is not a key even so. Two `FONT` rows differing only in code page
or design resolution can render one label. Identity is `(object_type, oi)`, as it
is for everything else. The label is what makes the name-and-path fallback usable
for fonts at all, where the face name alone would name many objects with one
string.

#### One class whose name is composed

A **rule** the designer never shared stores an empty `NAME` and keeps it for
life. A compiled package still shows one label per rule, composed from the
rule's owner. The repository walks the same owner edges
and composes the same words: `Document Rule <document>`, `Section Rule
<section>`, `Queue Rule <queue>`, `Data File Rule <data file>`, `Design Layer
Rule <design layer>`, `<Page|Message> Rule <page or paragraph>`, a library
component's plain name for its own and its relation-referenced rules, and `<Page
Template|Page|Message|Library> Component <owner>` for a rule a component drawing
holds. The `Page`/`Message` word is the package catalog's own class word for the
owner row: paragraphs and the text messages of that class are `Message`, every other
page arrangement is `Page`, and a component whose container is itself a library
component reads `Library Component`, which is the word only when neither page
table answers the owner number.

Two limits keep what is published honest. A component's owner OI says only a
number, and `MESSAGE`, `PAGETEMPLATE`, and `LIBRARYCOMPONENT` number their rows
independently, so an owner resolves only inside the populations this document
proves: the pages, paragraphs, and messages its hierarchy places, the page
templates its closure references, and the library components its closure uses.
And a rule whose owner edges disagree, two owners, or an owner OI more than one
of those tables answers, composes to no single label and stays unnamed, declaring
`identity.name` `not-decoded` like the rest of the residue. Labels shared by
several rules are still published: the identity step pairs them by
`(object_type, oi)` as it pairs everything else, and the composed name is what
makes the name fallback usable when the oi does not carry across.

A `Ref` is an identity without a version, used where one object points at another.
A reference points at an object, not at one of its versions, and the version that
applies is whichever the document carries for the referenced object.

## Ordering

A design state rendered twice from the same state is byte-identical. That is not
automatic, because the two producers build their collections by walking different
structures, and neither walk order is a fact about the design. `Normalize` imposes
one total order on every collection, and `Encode` calls it.

| Collection | Order |
| --- | --- |
| `nodes` | by `order`, the source's own traversal ordinal, unique within a document |
| `objects` | by `object_type`, then `name`, then `oi` |
| `properties` | by `name`, then `value` |
| `contains` | by `order`, then the reference's `oi` and `name` |
| `availability` | by `path` |
| `object_type_availability` | by `object_type` |
| `text`, `composed_text` | by `order` |
| `text[].blocks`, `text[].runs` | body order, not sorted: the order is the content |
| `data_file.mappings` | deterministic source order for record mappings; XML and JSON mappings are sorted by path to match the package projection |

Objects sort by name before OI so that a document from a source that cannot yet
produce OIs still has a stable, readable order instead of collapsing onto a
single zero key.

Nothing in the document is a Go map, which is the other way a JSON encoder
becomes nondeterministic. `Normalize` is idempotent, which is what makes encode,
decode, encode return the same bytes.

## Absence is three-valued; presence has one caveat

This is the contract's load-bearing decision.

A missing field means one of three things:

1. **The source type cannot carry it at all.** A repository has no container
   generation. A package has no hierarchy.
2. **The source carries it and this build does not decode it yet.** Older
   package generations carry record variants that current settings and
   text-block decoders intentionally leave unread.
3. **The object genuinely has nothing there.**

Only the third is a fact about the design. The first two are facts about the
reader. A diff that treated them as emptiness would either report a difference
that does not exist, or, worse, report agreement between two documents neither of
which looked at the field.

A present field can carry one caveat: **partial**, the value is reported from
this source at a reduced fidelity, and the declaration names what the reduction
is. It is not an absence and never reads as one; the characters under it are real
and complete as stored. It exists because one source can prove a fact about its
own storage that no other source can contradict, such as a packaged
logical-content record storing its wording without word boundaries, and the
comparison needs one machine-readable trigger to meet that fidelity instead of
reporting the storage as a change.

So the diff engine turns the first two into `not-comparable`, turns a `partial`
into a comparison that both sides know is reduced, and only a genuine emptiness
into a plain comparison, and the serialized form has to keep them apart.

### How it is encoded

The obvious encoding wraps every value in `{state, value}`. It is precise and it
is unusable: it multiplies the size of a document that already carries thousands
of fields, and it makes the common case, a field that is simply there, the noisy
one.

**This contract declares absence instead.** A document carries an ordered
`availability` list naming the contract paths it could not fill. Every path it
does not name is available: a value there is real, and no value there is a real
emptiness.

```json
"availability": [
  {
    "path": "nodes",
    "state": "not-decoded",
    "reason": "the catalog carries owner edges this build does not project"
  }
]
```

| `state` | Meaning | Diff |
| --- | --- | --- |
| `not-in-source` | This source type cannot carry the field. | `not-comparable` |
| `not-decoded` | The source carries it; this build does not read it yet. | `not-comparable` |
| `not-stated` | The source carries it and this build reads it, and this row never stated it. | `not-comparable` |
| `partial` | The value is reported from this source at the reduced fidelity the declaration names. | compared, at that fidelity |
| `available` | Implicit for every undeclared path. May be declared to narrow a broader declaration. | compared |

`not-stated` is the narrowest of the three and the only one that is a fact about
one row rather than about a source or a build. It exists because some repository
columns store no value for a member, and a package carries the format default
for that member instead. The empty column is then an unset value rather than a
stored value of nothing. Publishing it as an emptiness would report a difference
against every such package where the two sources agree. It is declared only for the members listed
under variable settings below, and only on a row whose own edit markers show it
was never edited.

A package uses the same state one level up. An owning `Message`, `Page`, or
`Page Template` may exist with no `Contents` record naming it. A record that
names the owner states its paragraph formatting even when it holds no character.
Absence of a record is therefore not a paragraph with nothing in it, and the
owner's `text` path is declared `not-stated` rather than projected as an empty
box, but only where every `Contents` record of the catalog reads whole: one
record this build cannot walk might name the owner.

`reason` is prose for a human reading the document. It is not parsed, and a
consumer must branch on `state`.

### Paths and scopes

A path is JSON member names joined by dots, with `[]` after a collection member:
`objects[].variable_settings.calculation.compute_time`. A declaration covers its
path and everything beneath it, so `objects[].text` covers every run and every
colour channel under it.

Declarations exist at three scopes, because availability genuinely varies per
object. Within one package, one Page owner's wrapper can preserve text
attribution while another crosses a logical-content root, so per-document
declarations alone would have to choose between claiming too much and claiming
too little.

| Scope | Where | Paths written against |
| --- | --- | --- |
| document | `availability` at the top | the document: `objects[].text` |
| node | `nodes[].availability` | one node: `path`, `properties` |
| object | `objects[].availability` | one object: `text[].runs[].font.family` |

Resolution for an object-relative path: the object's own declarations first, the
document's second. Within a scope, the longest matching declaration wins. So a
document can say `objects[].text` is `not-decoded` and one object can take it back
with `text` marked `available`.

### Object classes a source cannot carry

A second list, `object_type_availability`, declares the object classes a
document's own source cannot carry at all. It is the population's counterpart to
a path declaration: a path declaration says one path of one object could not be
filled, and this says no object of a class exists on this side because the source
type does not hold that class. A comparison therefore treats an object of a
declared class in the other document as outside that source's boundary rather
than as an object this document holds alone. Those objects are counted in
`population_report.not_in_source`, per class in `by_object_type`, and are
excluded from `left_only`, `right_only`, and `out_of_population`.

```json
"object_type_availability": [
  {
    "object_type": "library_component",
    "state": "not-in-source",
    "reason": "a package flattens a design: a library component's wording and drawing arrive inside the page that places it, and the container keeps no class for the component itself"
  }
]
```

Only `not-in-source` is read here. `not-decoded` and `not-stated` describe a
field of an object that exists, and a class this build cannot read is a gap inside
the population rather than a boundary of the source.

A declaration is honoured only where the declaring document's own population does
not contradict it: a document that holds an object of a class it calls absent has
proved the class reachable in its source, so that declaration is ignored for that
class rather than the document being refused.

### Why a declarative encoding is safe here

The cost of declaring rather than wrapping is that a path could be misspelled and
silently mean nothing.

`Validate` closes that. Every declared path is checked against the paths the
contract types actually define, derived by reflection from those types, so a
declaration that names nothing is a validation failure. A field renamed in the
contract invalidates the declarations that named it, in the same commit.

## The content leaves

Each leaf absorbs a pair of shapes that already existed, one per source, for the
same fact. Where the two agreed, the contract keeps what they agreed on. Where
they disagreed, it picks one reading and records why.

### Paragraph blocks

Paragraph blocks use the package CLI's existing shape unchanged. It is already
the layout-unit-normalized presentation, and the design CLI applies the same
conversion to the same decoded paragraph values. There was nothing to
reconcile.

Measurements are in canonical layout units (`lu`), converted from stored design
units by 1000 over the owning text box's design resolution. The payload's source
layout scale is source metadata and is not used as the cross-source unit
numerator, because package records can carry source-specific values while
repository records carry 1000. A paragraph's position is its position in the
list; there is no ordinal.

The line height is the one block measurement that is not always a length, because
the line-spacing mode decides what its stored word means. In multiple spacing the
word is a count of tenths of a line space, so `line_height` publishes the stored
word unchanged and the design resolution does not enter it; in every other named
mode the word is a length and keeps the conversion above. The line-spacing mode
therefore distinguishes a stored multiple from a stored length; the number alone
does not.

### Text boxes

`objects[].text` is an object's wording, once.

A design object is drawn in many places and both sources store its wording more
than once for that reason: a repository lists a decoded payload row per
placement, a package stores the same text box repeatedly. The package producer
therefore attaches each distinct rendering to its owner once. Two byte-identical
boxes of one owner collapse into one in the package. The repository keeps one box
per decoded payload row, and identifies a row by its language, by the component
that draws it, and by that component's type, so the same rendering read again at
another placement is one box while two languages that say the same thing stay
two.

How many source boxes there are is a separate question from what they say, and a
package cannot preserve that boundary: it attaches an owner's decoded blocks and
runs to the owner and projects one stable text box. The package therefore
declares `objects[].text[].order` `not-in-source`, while a repository can report
the authored boxes. The diff compares the run sequence flat rather than turning a
boundary the package lost into a wording change.

Where two languages say the same thing the repository therefore keeps a box the
package has already collapsed. When the box boundary is not part of the
comparison, the diff leaves out a box whose runs and blocks are both equal to an
earlier box of the same object, on either side, before it flattens. The first box
stays, the remaining boxes keep their order, and a repeat separated from its
first by a different box is left out as well. A box that differs in either its
wording or its layout is kept. A comparison that keeps the boundary, two
documents that state the same box ordinals, keeps every box, so a repository
compared with a repository at the same ordinals is unchanged by this rule. Two
repositories whose ordinals differ lose the boundary instead, so the rule leaves
out their exact repeats there too, and `text[].order` reports the ordinal
difference. The boundary is absent whenever either document declares the ordinal
unavailable, so the rule is not specific to a repository compared with a
package: it applies to a package compared with a package as well. Only the diff
does this: neither document is rewritten, and `objects[].text` still lists every
box the repository read.

A paragraph's root drawing object can place separately stored tables and text
objects. Those children belong to its authored drawing tree, not to independent
boxes ordered by component sequence number. Only paragraphs with drawing edges,
tables, or library placements enter this reconstruction. The repository follows
serialized root slots and nested table-cell positions using language-scoped ref
IDs, then projects that tree once into `text`. No-edge paragraphs retain their
existing authored boxes, language renderings, and layout entries; their public
decoded payload does not gain a `text_component` member. Repeated document or
section uses visit the same physical rows once per drawing container; they do not
create duplicate child identities. Distinct library placements remain distinct
containers, and contradictory drawing data for one physical row fails closed.
Each cell retains the blocks produced by the same shared paragraph-value
projection as its runs. As in the package paragraph projection, a repeated
complete run list contributes its first whole box only; distinct styles and
individual repeated runs remain intact. An unread slot envelope, missing or
ambiguous child, or cyclic drawing tree withholds this text and declares it
`not-decoded`, without a row-order fallback. A readable body whose block layout
is unavailable instead declares `text[].blocks` `not-decoded`.

#### A compiled package holds no library component, so component wording is not compared

A repository keeps reusable wording in library components and places them on
pages by reference. A package holds none: its object inventory has no
library-component class at all, because a package stores the design flattened
into the composed stream, and a component's wording is stored inside the drawing
tree of the page that places it.

That has two visible consequences, and they are the same fact seen from either
end. A library component never pairs, because the other document has no object to
pair it with. It is counted in `population_report.not_in_source` rather than as
removed or out of population, because a package declares the class
`not-in-source`: the design did not lose it, and no package can hold it. A wording
change confined to a component is therefore not reported by a
repository-to-package diff.

The enclosing page then declares its own `text` `not-in-source` and publishes the
whole flattened stream as `composed_text` instead. The page's `Contents` record
is a graphic wrapper whose drawing children include a logical-content root, the
container a designer sees on the page, and the text reached below it may belong
to a component rather than to the page, with no owner edge in the package to say
which. Attributing it to the page would report a difference against a repository
page that never held it, on an object neither source disagrees about, so the
package withholds it instead.

#### A wording recovered from a logical-content record is partial

Some pages store their composition outside the graphic wrapper, in a catalog
record keyed by the page's own local id. Two character recoveries are
established: logical-tree pieces whose word boundaries stay implicit, and
positioned glyph runs stored without space characters. The current recovery does
not map those characters to the record's text boxes or paragraph/style tables.
The repository side holds the same wording with its authored spaces, which is
what makes the recovery checkable against it.

Where such a record resolves for an owner whose wrapper yielded no wording, the
document projects `text`: one box at order 1, one literal run per recovered piece,
and no block, font, or colour. Those presentation mappings are unproved, not
proved absent from the source. The value is real and complete as stored, so `text`
reads **`partial`** rather than an absence, with the reason naming the form's
reduction: word boundaries may be missing, and on the composed form the characters
are stored without their spaces. The paths that would claim unproved structure or
presentation are declared on their own instead of resolving through the partial
cover:

| Path | State | Why |
| --- | --- | --- |
| `text` | `partial` | The wording is real; word boundaries may be missing. The composed form adds that the characters are stored without spaces. |
| `text[].order` | `not-in-source` | The projected box ordinal is synthetic; no serialized edge establishes its authored ordinal. |
| `text[].blocks` | `not-decoded` | The character-to-paragraph mapping is unread. |
| `text[].runs[].font` | `not-decoded` | The character-to-font mapping is unread. |
| `text[].runs[].color` | `not-decoded` | The character-to-colour mapping is unread. |

Where such a record resolves for an owner whose wrapper did reach wording of its
own, the recovered characters join `composed_text` instead, ahead of the wrapper's
runs: the record is the page's own drawing, and it holds the wording a component
group draws when the wrapper does not flatten it. A run is
added only for the times the record states it beyond what the wrapper already
draws, counted per run and not per character: a record restating a run the wrapper
flattened adds nothing, a page that draws a heading or a blank twice keeps both,
and a piece whose words merely occur inside a longer carried run is a run of its
own. The positioned-glyph form is chunked by position rather than by run, so its
pieces are added only when the wrapper does not already carry their characters.
`composed_text` then reads **`partial`** where the wrapper read whole, with
`composed_text[].blocks`, `composed_text[].runs[].font`, and
`composed_text[].runs[].color` declared `not-decoded`: the recovered characters
carry no text box, font, or colour, and the stream is a mix of formatted wrapper
runs and unformatted recovered ones. Where the wrapper stopped short, that
structure's own declaration is kept instead.

The recovered runs sit ahead of the wrapper's runs because the record states no
position for them among the wrapper's drawing, so where a repository draws that
wording mid-composition the two streams hold the same characters in a different
order or chunking. On a `composed_text` one side declares `partial`, the diff
therefore reads that side's opening literal runs with no font and no colour as
unplaced: the two streams agree when the other side is exactly the declaring
side's remaining runs, in order, with each unplaced run's whitespace-free
characters inserted whole somewhere among them, in stored order and never across
a variable. Any other difference falls back to the ordinary run alignment, which
reports it as before. The glyph form cannot be given its spaces back either: each
glyph stores its own coordinate, a word boundary survives only as a wider advance
between two glyphs, and reading it needs font metrics the record does not carry.
Its reason for a wrapper that yielded nothing at all still distinguishes zero
drawing children from drawing children with no text object. The wording and the
composition are different facts, and recovering one says nothing about the other.

**How the diff compares a partial wording.** When either side of a pair declares
`text` partial, the engine strips whitespace from both sides' literal runs before
it compares them, and aligns adjacent literal runs as coalesced stretches rather
than one run at a time: the declaring source chunks its pieces at storage
boundaries where a repository splits runs at formatting boundaries, so per-run
keys would report removals and additions over equal words. A variable run stays
its own alignment unit, because coalescing never crosses a reference, and pure
spacing sits below the declared fidelity and compares as nothing. The repository's
spaced authored words and the package's space-less spelling of the same words
therefore compare equal unless the words themselves differ. The normalization is
a comparison step only: every reported value is the one as stored, so a reader
always sees what each source actually holds. Where neither side declares partial,
nothing changes.

### The composed stream

`objects[].composed_text` is the stream a package stores for an owner, in
composition order. It is a different question from `text`, not a
wider answer to the same one: `text` is the wording an object itself authored, and
`composed_text` is the wording that is drawn when the object is composed, which
includes the wording of every reusable component placed on it.

The two separate because a compiled package flattens the design. A library
component has no class in a package at all: the page's drawing tree stores the
component's drawing objects inline, so the component's wording
arrives inside the placing page's `Contents` record with no edge naming the
component it came from. One stream can therefore have two authors, and nothing in
the container separates them.

So on such an owner a package states `composed_text` exactly and declares `text`
`not-in-source`. That is `not-in-source` and not `not-decoded` on purpose:
`not-decoded` would say the container carries this owner's own wording and this
build does not read it, and the container does not carry it.

Only an owner whose stored form is a composition carries the member. A paragraph
with drawing edges is written as one authored tree, which may include tables and
their cells, and composes as itself. A no-edge paragraph retains its authored
boxes instead. Either paragraph's composed stream would be a second copy of its
`text` and is left absent rather than duplicated.

A page that places nothing whose authorship was lost carries both members, holding
the same runs, and that equality is the fact rather than a redundancy: it says
nothing was flattened away from this owner. Populating `composed_text` only where
`text` is unavailable would answer the same question in two places depending on a
rule the consumer would have to know, so the member is defined for the class
rather than for the failure.

A repository reconstructs `composed_text` from three stored edges. An owner's
rows compose in `(LANGUAGE_OI, SEQ_NUM)` order, a component with type 19 places
the library component its `LIBCOMP_OI` names at that row's own position, and the
ref-id containment edges decoded from component payloads place flat `COMPONENT`
rows inside the drawing containers that own them. When a table cell embeds a
text-bearing child, the repository inserts that child at the cell's serialized
stream position, so it can appear between the parent's own cell bodies rather
than after the complete table. Repeated boxes are collapsed by their projected
runs and blocks, which is the same rule the package projection applies.

A component group is a drawing container with no drawing object of its own, and
what it draws depends on its ref-id edges. When it declares a child edge, those
children are what the composition writes and its own member bodies are
member/template metadata, so composing both would draw the same wording twice.
When it declares no child edge, its members are text flows with nothing drawn
beneath them, so the member bodies are the group's wording and the composition
carries them. Such an owner declares `composed_text[].blocks` `not-decoded` and
compares only the wording, because a package stores its own copy of the
member's paragraph table and the two sources do not state it alike.

The reconstruction fails closed per owner. An unresolved placement or container, a
cyclic library or drawing graph, an ambiguous or missing ref-id edge, or an
undecoded payload withholds the whole composed stream and declares `composed_text`
`not-decoded` on that object with the reason. A partial stream in a plausible
order is worse than an explicit unavailable state because it would report
differences no designer made.

`composed_text` is in the diff engine's detailed field set on the same leaves as
`text`, except for the redundant one-box `order` member. Each leaf is compared
only where both objects make it available, so a failed reconstruction stays
not-comparable while a successful reconstruction participates normally.

### Text runs

Two disagreements, both decided against the database side's shape.

**`text` is the literal characters only, and a variable run has none.** The
database side carried a stored text on a variable run, which is the designer's
sample value: a package stores something like `www.example.com` beside a variable
named for that website. Reporting a sample value as wording is a defect the
package reader already exists to avoid, and carrying it here would make the two
sources disagree by construction on every variable run: a diff would report
wording changes that are not wording at all. The reference is the fact; the sample
is not.

**`font` is a structure, not a bare name.** The two sources prove different
amounts of it. The database resolves the `FONT` row and fills every member it
carries; a package resolves the run's font OI through its catalog and fills
`family`, `point_size_pt`, `style`, and `weight` from the row's face,
tenths-of-a-point size, and italic and bold flags. The shared unit is a string
with two fractional digits and the `pt` suffix, so a stored size of 60 becomes
`6.00pt` and 125 becomes `12.50pt`.

**`font.decoration` travels on the run, not on the font.** Both sources read it
from the same place: the style entry beside the run inside the text payload,
whose flags word carries underline as bit 0 and line-through as bit 1. The
package Font catalog row has no decoration member, and it never had to: the flags
travel beside the font reference, so each source states what its runs are drawn
with and neither guesses from the other's rows. The `FONT` table's own underline
and strikethrough columns stay where they are readable, on the font object,
because they are a designer-side default.

`font.ref` carries the object id on both sides. A repository run stores the
`FONT` row's OI, and a package run's style names the font by the local id its
catalog holds it under, which is the same number. Publishing the name alone would
have left the reference comparable only by a rendered string, and under the
contract's own absence rule, an undeclared missing `oi` would have claimed the
font object has none.

**`color` uses the database side's nested form** (`{kind, rgb|cmyk|named_color}`)
rather than the package's flat channels, because flat channels let an `rgb`
colour carry a cyan and nothing in the type says that is wrong. `named_color` is
a reference: the database resolves it to an OI, while a package resolves it
through its decoded Named Colors record. The package's record carries every
entry's name beside its value, and a run stores the entry's one-based ordinal, so
the reference names the same object the repository's named-colour row names. The
reference carries no package-side OI: an ordinal is a position in one package's
record, not a Design repository identity, so comparison falls to the name, which
is what both sources state.

Run kinds (`literal`, `variable`) and colour kinds (`rgb`, `cmyk`, `named-color`)
already agreed between the two sources and are unchanged.

### Code artifacts

`origin` is required, not optional.

| `origin` | Meaning |
| --- | --- |
| `stored_source` | Authored Design source stored beside the compiled block, with identity references resolved to their stored names. |
| `reconstructed` | A body rebuilt from the compiled form. Normal for rules built in the condition editor rather than typed. |

A reconstructed body and an authored one can differ in whitespace and in the
shape of an expression without differing in meaning, so a consumer comparing two
bodies has to know which it is comparing. The values are the strings the package
CLI publishes as `code_origin`, so one value means one thing across both
contracts.

The repository earns `reconstructed` for its condition-editor rules. A rule built
in the condition editor stores no rule text: its logic is three columns of the
same rule row, naming the variable, the operator, and the compared value, and
the design CLI renders from them exactly the one-statement body the package
reconstructs from its compiled form:

```text
IF Customer_Name = true THEN
  INCLUDE
ENDIF
```

Value spelling follows the condition variable's type: booleans render lowercase whatever case the
column stores, strings are quoted, numeric types stay bare, and a value already
stored quoted passes through verbatim. The row's default-include column decides
the action: a default-include rule excludes when its condition holds. A rule whose row states
neither a body nor a complete condition publishes no `code` on either side and
declares nothing, because there is nothing there for either source to carry.

So the two sources can spell one condition's value differently: a currency row
storing `0` renders `0` from the repository, and the package renders the literal
the package stores, `0.000000`. The shared comparison reads such a pair as one
condition when both bodies reconstructed, the same variable, the same operator,
and the same action, both documents stating that variable's element data type as
`currency`, and the two literals equal as exact decimals where only the zeros a
spelling adds are ignored. So `0` and `0.000000` agree, while a rounded fraction,
a quoted string, a different number, an authored body, a variable either document
states as another type or does not state at all, and a body of any other shape
still report. Neither body is rewritten: each side keeps the spelling its own
source states.

The repository reader resolves function and formula-variable references from the
stored owner and version rows to target OIs and one-based UTF-16 source spans.
The resolution is read-only and applies to the published source; raw queries
remain unchanged and no repaired source is written back. Variable references keep
their stored child order, function references are ordered by span position, and
both include positions in the source line endings. Nonpositive stored positions
and spans outside the current source are skipped rather than treated as failures;
a zero-length span receives the resolved name. Return assignments spelled `VALUE`
keep their authored spelling in the caller's return-value mode.

If a target or recorded span cannot be resolved consistently, the reader declares
`code` not decoded with a reason. It does not publish raw or partially repaired
text as effective source. This is a read boundary.

`arguments` are a function's declared parameters, in declaration order.

### Variable settings

The grouping is the one both CLIs already claimed to share: the package reader's
variable settings were built to match the design CLI's variable description so
that one fact would have one public vocabulary. Two things changed on the way in.

**The stored ordinals are gone.** The design side reported both a label and a
`*_code` for every enumerated setting; the package side reported only the label.
The label is kept and the code dropped, because the code is not a shared fact:
the two inputs write the same enumeration at different ordinals wherever a value
set has been compacted. Publishing codes beside labels would invite a consumer to
compare the one member guaranteed to disagree.

**The calculation method and compute time moved in.** The package reader reported
`data_type`, `calc_method`, `compute_time`, and `post_sort` flat on the object,
while the design side reported the same four inside its `type` and `calculation`
groups. Grouped wins: it is the vocabulary both sides already agreed on for
everything else, and a flat duplicate would be a second place for one fact. They
are now `type.data_type`, `calculation.method`, `calculation.compute_time`, and
`calculation.post_sort`.

The labels themselves are shared, referenced and not copied. A stored code the
table does not cover resolves to no label, which is what a repository or package
from an Exstream version this build has not been checked against would most
likely produce.

Every settings member is a pointer, so a stated value and an unstated one are
different documents. The one exception is `defaults`, a collection: an absent
one is a variable that stores no default entry, and a declaration covers the case
where the source could not be read at all.

**A default value is one entry per sequence and language.** `defaults[]` carries
`sequence`, `language_oi`, and the verbatim `value`, in stored order. The
repository stores one default-value row per sequence and language, and the
package's stored variable stores the same entry with the same sequence and the
same language ordinal, so the collection is compared as the ordered list of
entries rather than as one scalar. `language_oi` zero means the entry applies to
no specific language and both sources write it. The value is the stored text, so
an empty string is a default that says nothing, which is a different fact from a
variable that stores no entry.

Defaults are compared at both depths, like the rest of the settings, and a
repository schema without the default-value table declares the path
`not-in-source` on that object instead of publishing an emptiness a diff would
read as agreement.

An unstated member still needs the three-valued rule applied to it, and the two
producers apply it the same way. A member the producer read and could not name, a
stored code outside the table, gets no value because the label lookup reports
nothing rather than a guess, and its leaf is declared `not-decoded` with one
reason on both sides. The package and the repository then agree that the source
carries a value this build cannot name, instead of one side omitting it
silently. A repository column that is present but stores the empty string is
different again for enumerated settings: when that enumeration defines ordinal
zero, the repository reports the zero label because Exstream treats the unstated
dialog value as that runtime default. This rule is deliberately narrow. An empty
free-text or numeric member remains empty, and a column the query did not return
is declared `not-decoded` rather than being treated as an empty value. A member
whose source row the producer never read is different, and is declared: the
repository side reads the variable table for the document's whole variable
population and declares `variable_settings` `not-decoded` on the object of any
variable whose row that read did not return. Without that per-object declaration
the document would say such a variable holds no settings, which is a claim nobody
made.

The format-symbol columns are integer character-code columns, not enumeration
ordinals. The repository resolves their returned codes to the characters the
contract carries, with code zero becoming an empty symbol and code 32 remaining a
space. The package reader interprets the same values as character units. The
conversion does not change the rule for a column the query did not return, which
remains `not-decoded`.

**A row that was never edited states nothing in its unset columns.** Such a
column stores no value, and a package carries the format default for the member,
so publishing the empty column would report a difference where nothing differs.
A member whose own edit markers show the
row was never edited and whose column stands empty is therefore declared
`not-stated`, for the fixed set of such columns, and a member that is empty on an
edited row remains a real value. The edit count is deliberately not part of the
marker.

**A member with no column behind it is declared one path at a time.** Some
contract members have no repository column that answers them, and each is
declared on its own path rather than the whole group being declared at once,
because a broad declaration would refuse every member under it. Four such
members, `format.leading_zero`, `lookup.sorted`, `interactive.custom_options`,
and `calculation.uses_checksum_system_variables`, have nothing behind them
anywhere: no matching column, no side table, and no other repository row that
answers the member. A DXF export carries a format default for all four, not a
stored value. They are therefore
`not-in-source`, and a comparison must not hold the two sources to them.

`calculation.is_formula` is the one that is not like the others, and it is not
declared at all. The variable table stores no is-formula column but stores the
body the flag stands for. A variable is a formula when it stores one, and the
repository answers the member that way, as `variable describe` already does. The settings read returns the formula text for
this; only a schema that does not return the column declares the member, on the
object it could not be read for. The contract carries the flag separately from
method precisely so a consumer can see a variable whose flag and method disagree.

### Data files

The contract carries the members both sources prove: file type, format,
datasource, source and datamap paths, root path, encoding, delimiter, and
deterministic variable mappings.

Each XML mapping also names the attribute it reads in `attribute`, and carries
none when it reads the text of the element. The repository stores the position
of the attribute with the mapping and the attributes with the element; the
package stores the same two. A mapping whose position its element lists no
attribute for has no `attribute`, and the object then declares
`data_file.mappings[].attribute` `partial`. A comparison reads `attribute` only
when both files name one somewhere: a document that names none was written
without reading them. Without that, the result lists the ignored attributes in
`limits` and its verdict is not `no-differences-found`, unless both documents
come from the same package file.

The database side carries a great deal more about a data file: record layouts,
validation rules. Those are repository facts a package does not
carry at all, so they belong in the object's `properties` rather than here,
where their absence on every package document would have to be declared field by
field forever.

`begin`, `length`, and `layout` are nullable, because zero is a legitimate offset
and a legitimate layout, and the contract has to be able to say a mapping starts
at column zero without that reading as no position stated.

## Field availability by source

A package additionally declares four object classes `not-in-source`, because a
package does not carry them as objects of their own: `library_component`,
`named_color`, `search_key`, and `flow_target`. A package that does carry one of
these classes contradicts its own declaration, which the comparison then ignores
for that class. `design_layer` is
deliberately not among them: a package can hold that class.

What each source can produce is the starting point for the availability
entries the two emitters write; it is not itself machine-read, and a document's
own `availability` list is authoritative for that document.

The repository data state carries identity, the ordered hierarchy, the named
inventories, the decoded wording, and the decode accounting for every payload row
it touched, and adds bounded reads for page types, variable settings, data-file
rows, per-object edit metadata, detailed code, and composed labels of rules no
rule row names.

A repository resource inventory includes campaigns, bin contents, and inserters.
Campaigns follow the application's campaign rows from the selected application
version. Bin contents follow the output device's bin-content rows from selected
output-device versions. Inserters follow both the queue's stored inserter and the
queue relation table from selected queue versions. `paper_type` and
`style_sheet` reach that inventory by two routes: the application's own paper
type and style sheet rows at the selected application version, and any page or
component that names them. A third route names a paper type through a bin
content: an output device selects a bin content, and the bin content's paper
slot rows each name the paper type the slot prints. A banner page follows the
queue banner relation from selected queue versions. Metadata declarations follow
the metadata rows of the owner families the tree reader asks about. A flow target
reaches the inventory from page frame, section, and component columns.
`design_layer` rules are carried beyond the application's closure because a
package of the design carries them. `language` and `locale` are
inventories beyond the application's closure because a design composes in a
language whether or not some content names it, and always composes with a regional
setting an application may never mention. A package is built to compose in each
language the repository has approved, so it carries them all.

The first added variable read is the message page type for the handful of OIs
the document reaches through that table, because the snapshot names such a row by
the route it arrived on and the contract needs the class that row stores. The
second is the settings columns of the variable table for the document's whole
variable population, read in batched strides rather than one query per variable.
A returned empty setting column remains distinguishable from a column omitted by
an older schema, so only the latter is declared `not-decoded`. A data file's row
and mappings are read from its table and mapping tables in the same batched
strides over data-file OIs, with variable names resolved in bounded variable
reads. A rule and function body is read from the document's whole named
population in the same batched strides, with only the source column selected.
Function arguments are read in the same bounded shape and retain declaration
order. `EDIT_LASTEDITED` is read from each object's owning table where that
column exists, including versionless families, whose rows are matched on OI
alone. A missing source row, source column, or argument table is declared
`not-decoded` on that object rather than represented as an empty value. A whole
family with no `EDIT_LASTEDITED` column is the other kind of absence and is
declared `not-in-source` on that object: a font has no edit metadata column at
all, so no font can state when it was last edited.

Every one of those reads names a batch of object ids per query rather than one,
and how many it names is a stride, not a cap: it decides how many round trips the
read costs and never what the read answers. The width is dialect-aware and
decided in one place, so this document names no number. A repository reached
through Jet keeps the narrow width its engine tolerates, because Jet publishes no
parameter limit and refuses a long enough predicate outright; every other dialect
gets the wide one. The result caps elsewhere in the command are a different thing
that happens to share a value, and those do bound what a list shows.

Variable settings are read in bulk rather than per variable because an
application closure can reach hundreds of variables, and a per-variable read
would make the command a query per object.

| Field | Repository (`app state`) | Package (16.06) | Package (pre-16.06) |
| --- | --- | --- | --- |
| `subject`, `objects[].identity` | yes | yes | yes |
| `objects[].identity.oi` | yes | yes | yes |
| `objects[].identity.version` | yes | `not-in-source` on a class the package report lists without a version | same |
| `objects[].identity.name` on a rule | yes for inline rules too: composed from the rule's owner edge, `not-decoded` on the residue whose owner edges resolve to no single label | yes | same |
| `nodes` | yes | `not-in-source` | `not-in-source` |
| `objects[].properties` | yes | yes | yes |
| `objects[].owner` | `not-decoded`: placement is in `nodes[].path`, the folder relation is a separate read | `not-in-source`; the catalog's owner is a user name | same |
| `objects[].contains` | `not-decoded`: `nodes` places every child, so this would be the same edges twice | `not-in-source`; the package has no containment list | same |
| `objects[].last_edit` | yes when the owning row is read; `not-decoded` when the row was not returned, and `not-in-source` on a family whose table has no edit column such as `FONT` | yes | yes |
| `objects[].variable_settings` | yes for every variable the document names; `not-decoded` on a variable whose row the read did not return | yes | `not-decoded` where the generation's rows differ |
| `objects[].variable_settings.calculation.uses_checksum_system_variables`, `format.leading_zero`, `interactive.custom_options`, `lookup.sorted` | `not-in-source` | yes, including `calculation.late_compose`, `lookup.auto_lookup`, and `validation.function` on the validated generation | as 16.06, with those three paths `not-decoded` on unvalidated generations |
| `objects[].variable_settings.calculation.is_formula` | yes, derived from the formula column; `not-decoded` when the schema did not return that column | yes | as 16.06 |
| `objects[].variable_settings.defaults` | yes when the default-value table is present; `not-in-source` when the schema has no such table or no column behind the value | yes where the entry framing validates; `not-decoded` on a Variable whose declared count has an undecoded suffix | `not-decoded`, because a pre-16.06 record proves no default count |
| `objects[].data_file` | yes when the named row is returned; a missing row declares `data_file` `not-decoded`, and missing older-schema columns declare their individual paths | yes | `not-decoded` |
| `objects[].code` | yes at detailed depth when the source row, body column, and function arguments are read, including a condition-editor rule whose row states no body but a complete condition; `not-decoded` when the read could not render what those columns state | yes | `not-decoded` below the generation that carries the compiled block |
| `objects[].text[].blocks` | yes at detailed depth for each payload slice whose complete block layout decoded; `not-decoded` when its text slice has no complete block layout | Message owners and Page and Page Template owners whose wrapper attribution holds; `not-in-source` on an owner whose wrapper crosses a logical-content root | as 16.06 |
| `objects[].text[].runs` | yes, per object: `not-decoded` where that object's payload rows did not all decode | Message, Page, and Page Template owners, same limit | as 16.06 |
| `objects[].composed_text` | yes for a Page or Page Template owner whose placement, payload-containment, and decode edges establish one complete stream; `not-decoded` per object when any edge is unresolved, cyclic, ambiguous, or unread | yes for a Page or Page Template owner; `not-decoded` where the wrapper walk stopped | `not-decoded` |
| `objects[].text[].runs[].font.family`, `.point_size_pt`, `.style`, `.weight` | yes: the snapshot resolves the font row every run names, in one read; `not-decoded` per object where that row did not resolve | yes when the run's Font catalog row resolves | `not-decoded` |
| `objects[].text[].runs[].font.decoration` | yes: the run's own style flags | yes: the same style flags read from the same payload class | as 16.06 |
| `objects[].text[].runs[].color.named_color` | yes | yes when the Named Colors record decoded; `not-in-source` where a run's ordinal resolved to nothing, read from the runs rather than from the presence of the palette object | as 16.06 |
| `source.format_generation` | `not-in-source` | yes | yes |
| `source.profile`, `mode`, `dialect` | yes | `not-in-source` | `not-in-source` |

Anything at `standard` depth carries no `code` and no `text` on either side; that
is depth, not availability, and `depth` on the envelope already says so.

### Decode accounting is availability

The rows above are what a build cannot read at all. There is a second, per-object
kind: a payload row this build could not read *this time*.

The repository reader counts, per owner, how many payload rows decoded, how many
decoded only in part, and how many did not decode. An object with a partial or
unknown row has wording nobody read in full, so `app state` declares that object's
`text` `not-decoded` and puts the counts in the reason. The slices that did decode
are still emitted, because they are evidence; the declaration removes only the
claim that they are all of it.

This is the specific failure the three-valued rule exists for. An unknown slice
that reached a diff as an ordinary empty value would let two documents be reported
as agreeing about wording neither of them ever read.

## Validation and round trips

`Validate` refuses rather than repairs, because a stored state outlives the run
that produced it and a diff has no other way to tell a well-formed document from a
plausible one.

It checks the document kind and schema version, the depth, the source either-or
and its required members, the subject, that a populated collection is one the
coverage claims, that a scope names at least one document with no duplicates and
that every node sits under one of them, that every availability path is real and
declared once at its scope, that every object-class declaration names a class
with a known state and one entry per class, that node orders are unique, and that
a code body states its origin.

`Encode` normalizes, validates, and renders. `Decode` parses and validates.
Encode, decode, encode returns identical bytes.

## Compatibility

The schema is open: no object sets `additionalProperties: false`, because a minor
release may add optional fields and consumers must ignore what they do not
recognize. A required member may still be `null`; treat `null` and `[]` alike.

Enum widenings are additive too, with one asymmetry worth naming: a reader built
before `partial` was added refuses a document that uses it, because `Validate`
rejects an unknown state rather than guessing, so a consumer pinned to an older
build regenerates its documents instead of reading them. The state list lives in
one place, the published schema enum is generated from it, and `schema_version`
stays put because strict-equality version checks would otherwise refuse every
stored document over an addition old readers fail loudly on anyway.

The schema is published with each release and is the authority for the
document shape.

The design-CLI and package-CLI report contracts are separate from this contract
and remain supported beside it.
