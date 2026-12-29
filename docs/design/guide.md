# ccmlens-design guide

`ccmlens-design` inspects an OpenText Exstream Design repository database and
reports its applications, documents, pages, sections, paragraphs, variables,
rules, output queues, data files, and correspondence wording. It reflects
stored data and performs no writes. It talks to the database directly and
needs no Exstream installation, no Designer session, and no Go, Java, or Python
runtime.

It answers questions such as "what does this application actually use", "where
is this sentence defined", "which applications reference this variable", and
"what changed between the approved version and the working one" without anyone
opening Designer or writing SQL by hand.

## Verify the distribution

Compare the archive's SHA-256 value with the accompanying `checksums.txt`
before extracting it.

Windows PowerShell:

```powershell
Get-FileHash .\ccmlens-design_1.0.0_windows_amd64.zip -Algorithm SHA256
```

Linux:

```bash
sha256sum ccmlens-design_1.0.0_linux_amd64.tar.gz
```

The Windows executable is not Authenticode-signed, so Windows may display an
unknown-publisher warning. Download it from the repository's GitHub Release and
verify the archive checksum before running it. Extract the archive and place
the executable somewhere on `PATH`.

## Confirm the installed version

Windows PowerShell:

```powershell
.\ccmlens-design.exe version
```

Linux:

```bash
./ccmlens-design version
```

The output names the version, the source commit, the build timestamp, and the
database drivers compiled into that exact binary:

```text
ccmlens-design 1.0.0 (a1b2c3d..., linux/amd64, built 2026-01-01T00:00:00Z; drivers sqlite,sqlserver)
```

Include this line when reporting an issue. Use `version --json` to read the same
facts from `generator.drivers` rather than assuming a platform includes a given
driver.

For automation, `capabilities --json` reports the same build identity together
with every JSON contract and the repository schema versions this build knows.
It needs no database profile.

## Connect to a repository

### Which drivers are available

| Platform | SQL Server | SQLite | ODBC (Access and SQL Server) |
| --- | --- | --- | --- |
| Windows amd64 | yes | yes | yes |
| Linux amd64 | yes | yes | no |

ODBC uses the Windows system ODBC API. The default ODBC dialect reads Microsoft
Access `.mdb` or `.accdb` repository copies. A SQL Server repository can also
be reached through a Windows SQL Server ODBC DSN by setting
`dialect: sqlserver`.

### Create a config file

Connections are named profiles in a YAML file. The default location is
`~/.config/ccmlens-design/config.yaml` on Linux and
`C:\Users\<user>\.config\ccmlens-design\config.yaml` on Windows;
`--config <path>` selects a different file, which is the clean way to work
against a one-off repository copy.

```yaml
default_profile: production
output: table
timeout: 60s

profiles:
  production:
    driver: sqlserver
    dsn: "sqlserver://user:password@dbhost:1433?database=ExstreamDesign&encrypt=true"
    schema: dbo
    max_open_conns: 5
    max_idle_conns: 2
    conn_max_lifetime: 5m

  local-sqlite:
    driver: sqlite
    dsn: "file:/data/exstream/RepositoryCopy.sqlite?mode=ro"

  local-access:
    driver: odbc
    dsn: "DSN=ExstreamDesign;"

  sqlserver-over-odbc:
    driver: odbc
    dialect: sqlserver
    dsn: "DSN=ExstreamDesignSqlServer;"
    schema: dbo
```

The config file holds database credentials. Store it with the same protection
as any other connection secret, and prefer a read-only database account.

`?mode=ro` on a SQLite profile is worth keeping: the driver opens the file
read-only, so a mistyped path fails instead of silently creating an empty
database that reports zero objects.

Three environment variables override the config for a single run:
`CCMLENS_DESIGN_PROFILE`, `CCMLENS_DESIGN_OUTPUT`, and `CCMLENS_DESIGN_TIMEOUT`.

### Check the connection first

```bash
ccmlens-design connect --profile production --json
```

This reports the driver status and the repository schema version:

```json
{
  "schema_version": 2,
  "kind": "connect",
  "generator": {
    "version": "1.0.0",
    "commit": "a1b2c3d",
    "built_at": "2026-01-01T00:00:00Z",
    "go": "go1.26.12",
    "os": "linux",
    "arch": "amd64",
    "drivers": ["sqlite", "sqlserver"]
  },
  "data": {
    "profile": "production",
    "result": { "driver": "sqlserver", "dialect": "sqlserver", "status": "ok", "latency": "12ms" },
    "repository": {
      "repository_version": "1606070",
      "supported_repository_version": "1606070",
      "status": "supported"
    }
  }
}
```

`generator.drivers` lists the drivers compiled into the binary; the Windows
binaries add `odbc`. `driver` is the transport that carried the connection and
`dialect` is the SQL syntax sent over it. They differ only for a SQL Server
repository reached through ODBC, where `driver` reads `odbc` and `dialect`
reads `sqlserver`. Check
`dialect` here to confirm a `dialect: sqlserver` profile took effect before
trusting anything else the run produced.

`status: supported` means the extraction surfaces are validated for that
schema version. Any other status still runs every command, but the results are
not validated for that version; treat them as provisional and say so in
whatever you produce from them.

Name the profile on every command. With no `--profile` the CLI silently falls
back to `default_profile`, and a wrong-repository answer is indistinguishable
from a true "this object does not exist".

## Approved versus latest

Exstream keeps approved and working states of the same object side by side, and
every inspection command takes `--mode`:

- `--mode approved` selects the approved state. Use it for anything describing
  what production sends.
- `--mode latest` selects the newest state including work in progress. It is the
  default, so pass `--mode approved` explicitly when production is the question.

Getting this wrong is the single most common way to produce a confident, wrong
answer, because both modes return clean results.

## Find your way around a repository

Start wide, then drill down.

```bash
ccmlens-design db inspect --profile production --json
ccmlens-design db applications --profile production --json
ccmlens-design db coverage --profile production --json
```

`db inspect` reports the repository version and core table population.
`db applications` lists every application with its folder path, version, and
approval status. `db coverage` summarizes which object and relation tables are
populated, which is the fastest way to see what this particular repository
actually uses.

To discover object kinds and search across them:

```bash
ccmlens-design object kinds --profile production --json
ccmlens-design object list --kind variable --profile production --mode approved --limit 50 --json
ccmlens-design object search "customer" --profile production --mode approved --json
```

`object kinds` lists every standalone object kind this build can describe,
together with its repository table and the `describe` command to use for it.
`object search` matches names across all kinds at once, or one kind with
`--kind`, and each result carries the exact command that will describe it. Its
term is a literal name fragment, not a wildcard pattern, and the search folds
case, so a non-ASCII character finds the same names whatever case you type. On
SQLite the fold is the tool's own; on SQL Server and Access it follows the
database collation and locale.

`object list` and `object search` are both bounded by `--limit`, up to 1,000.
Both accept zero-based `--offset`, up to 10,000, and report `offset`, `limit`,
and `has_more` beside their objects, so a truncated page is never mistaken for
a complete kind or search result. Pages use a stable kind-and-OI order; page by
adding the returned object count to the offset.

`object list --unused` keeps only objects that no stored row places or
references and that are not in the Trashcan.

## See who uses an object

`object where-used` answers "what changes if I change this" in one call:

```bash
ccmlens-design object where-used --kind variable Customer_Name --profile production --mode approved --json
```

It returns the used-by entries in `direct` first, each with a role such as
`text_run`, `rule`, `function`, `formula`, `data_file_map`, `metadata`, or
`queue`, and then the sections, documents, and applications those entries
belong to. Every impact entry carries its path and the role that reaches it, so
a variable used in a text run shows the paragraph, section, document, and
application in one answer. Each entry's kind is the class the object's own row
stores, so a paragraph that runs a rule is reported as a paragraph and not as a
page, and a row whose stored page type is none of the known values is reported as a
message with `unknown` saying so.

It accepts variables, paragraphs, pages, sections, documents, library
components, page templates, design layers, style sheets, functions, rules, data
files, data fields, and output queues, along with the other reusable and
support object families. The command selects one object and does not page. One
printed list holds at most 1,000 used-by entries: once it is full the next entry
is dropped and the answer reports `truncated`. Application entries are exempt
from that bound, so they are printed past 1,000 and a bounded answer still
names every application its count states. The `summary` counts beside it cover
every section, document, and application the object reaches, so a truncated
answer still states how large the impact is.

A source system reports a field, not a variable, so the field is the other way
in. Name the data file and the field and the command resolves the layout row
and answers with the variable's own impact, labelled with the field's layout
path:

```bash
ccmlens-design object where-used --kind data_field --data-file Sample_Customer_Data Customer_Name --profile production --json
```

The sample database stores no data-file layout rows, so this example needs a
repository that does; against the sample, the command exits `7` with
`no layout row matches field`.

`datafile describe <file> --field <tag>` lists the layout rows a tag names, with
the tag and the variable it maps side by side, which is how a repeated tag is
narrowed down before asking for its impact. The sample fixture's data file
carries no layout rows, so a repository with data-file layout rows is needed to
exercise this where-used form.

## Describe individual objects

Every object family has a `describe` command taking a name or an `oi`:

```bash
ccmlens-design app describe "SampleLetters" --profile production --mode approved --json
ccmlens-design document describe "Welcome_Letter" --profile production --mode approved --json
ccmlens-design page describe "<page>" --profile production --mode approved --json
ccmlens-design section describe "<section>" --profile production --mode approved --json
ccmlens-design paragraph describe "<paragraph>" --profile production --mode approved --json
ccmlens-design variable describe "Customer_Name" --profile production --mode approved --json
ccmlens-design rule describe "<rule>" --profile production --mode approved --json
ccmlens-design outputqueue describe "<queue>" --profile production --mode approved --json
ccmlens-design datafile describe "<data-file>" --profile production --mode approved --json
```

Run `ccmlens-design --help` for the full list; the same pattern covers fonts,
styles, encodings, templates, barcodes, library components, and the rest.

Ask what one document uses with `--references`. It adds the variables, rules,
functions, data files, and data fields the document reads, each with the role
`app content-tree` gives the same use and the document path that reaches it:

```bash
ccmlens-design document describe "Welcome_Letter" --profile production --mode approved --references --json
```

`datafile describe` returns the layout one page at a time: `--limit` defaults to
100 items, `--offset` continues where the previous page stopped, and
`next_offset` names the page after a truncated one. A layout larger than one
page is read to the end by following it. `attribute_name` on an item names the XML
attribute the variable reads; without it the variable reads the element's text.

Names are descriptive and are not guaranteed unique. Use `oi` plus the object
kind as the durable identity when storing or comparing results.

### Standalone image resources

Use `db assets` to inventory the raw image bytes stored in `ORIGINAL_IMAGE` and
`LIBCOMP_THUMBNAIL`. The JSON rows include the exact OI and VERSION, byte count,
SHA-256, standard image metadata when the header is valid, and explicit unknown
metadata when it is not.

```bash
ccmlens-design db assets --profile production --json
ccmlens-design db assets extract original-image 61 100 \
  --profile production --out ./assets/original-61.png --json
```

The extract example needs a database with images: the sample database stores no
image assets, so `db assets extract` exits `3` against it. Run `db assets` on a
repository that carries images, then extract one by the OI and version it
lists.

Extraction requires `--out`, preserves the stored bytes, refuses existing
output paths, and will not write binary data to the terminal.

## See what an application is made of

```bash
ccmlens-design app graph "SampleLetters" --profile production --mode approved --json
ccmlens-design app content-tree "SampleLetters" --profile production --mode approved --max-depth 2 --json
ccmlens-design app versions "SampleLetters" --profile production --json
```

`app graph` gives first-level composition: documents, output queues, data
files, and variables the application references. `app content-tree` walks deeper
into the page and section hierarchy. `--max-depth` bounds only how far nested
library-component and message references are expanded; every page, section, and
paragraph is always walked, so the output stays large for a large application
at any depth. Route it to a file and query the file.

## Read the correspondence wording

The text customers actually receive is stored as proprietary binary payloads,
not as plain columns. These commands decode it:

```bash
ccmlens-design content search "summary" --profile production --mode approved --json
ccmlens-design content search "summary" --profile production --app "SampleLetters" --limit 50 --json
ccmlens-design content extract "SampleLetters" --profile production --mode approved --json
```

`content search` finds decoded paragraph and page text across the repository,
or within one application via `--app`. A repository-wide search also reads the
stored source of every function and rule, so wording a designer wrote in code is
findable too; such a hit names its own function or rule and no application,
because nothing draws one. A version in the Trashcan is not searched,
and a search for one variable reads no code and reports no code counts. A
repository-wide search also reads wording no application draws, such as a paragraph no attached document draws, and reports it with
`"unreached": true` and its `summary.unreached` accounting instead of leaving it
out.

`--variable <name-or-oi>` finds the text runs that use a given variable instead
of matching on wording, and reads no function or rule source because a stored
body has no runs. `--resolve-names` includes resolved variable names in the
returned runs.

`content extract` returns the ordered decoded text of one whole application.

Results carry `decoded`, `decoded_no_text`, `partial`, and `unknown` counts.
`decoded_no_text` counts payloads that decoded and hold no wording, such as an
image drawn beside text, so a nonzero `unknown` is the number you have to
explain. A payload the decoder could not fully read is reported as such rather
than being quietly dropped, so check those counts before treating an extract as
complete.

Decoded text is the literal wording of customer correspondence. Treat these
outputs as sensitive customer data.

To check that an application's text survives its configured output encoding:

```bash
ccmlens-design content encoding-check "SampleLetters" --profile production --encoding "<encoding>" --mode approved --json
```

`--encoding` is required and names a user encoding by name or `oi`. `--mode`
selects the application; the encoding is read at its latest stored version. The
sample fixture carries no user encodings, so a repository that stores one is
needed for this check.

This reports characters that would be replaced by the encoding's substitution
sequence in production output. Read `status` and `checked_coverage` before
reading the findings. The findings cover only text the CLI could decode, so an
empty finding list on a low coverage is not a pass, and a `status` other than
`decoded` states why nothing could be measured. `UTF-8` (up to U+FFFF) and
`ISO-8859-1` (up to U+00FF) are measured from their standard; the other
built-in converters (`UTF-16`, `US-ASCII`, SCSU, and the escape-driven families)
carry no table to check against and report `unavailable`.

## Compare states and produce a report

```bash
ccmlens-design app diff "SampleLetters" --profile production --left-mode approved --right-mode latest --json
ccmlens-design app diff "SampleLetters" --profile production --left-version 1 --right-version 2 --json
ccmlens-design app diff "SampleLetters" --profile production --right-profile local-sqlite --json
```

`app diff` compares two states of the same application: approved against latest
by default, two explicit versions with `--left-version` and `--right-version`,
or the same application in two different repositories with `--right-profile`.
That last form answers "is acceptance the same as production" without exporting
anything. A version number may be either form `app versions` shows for one
history: the stored `version` and the display version beside it both select that
history.

`app state` writes one application as a shared design-state document, which can
be compared with a compiled `.pub` package:

```bash
ccmlens-design app state "SampleLetters" --profile production --mode approved --json > sample-state.json
ccmlens-design app state "SampleLetters" --profile production --mode approved --depth detailed --output html > sample-state.html
ccmlens-design app diff "SampleLetters" --profile production --left-mode latest \
  --right-state package-state.json --lineage same-lineage --population intersecting-populations --json
```

`--document` restricts a state document to the named documents; it may be given
more than once. A scoped document carries those documents' subtrees, wording,
and referenced objects and declares its scope in `scope`. The `--right-state`
example above expects a design-state document written by `ccmlens-package state`
from a `.pub` package; the sample SQLite fixture alone does not provide one.

```bash
ccmlens-design app report "SampleLetters" --profile production --mode approved --out report.md
```

`app report` renders a deterministic migration report for one application: its
hierarchy, its text items, and the decode status of each. Being deterministic,
two reports of the same state are byte-identical, so they can be committed or
diffed with ordinary tools.

## Schema discovery

Use `schema tables` and `schema describe` to inspect repository structure.

## Output formats

`--output table` is the default and is meant for reading. `--output json` (or
the `--json` shortcut) is the format for automation, and `--output csv` suits
spreadsheet handoff. `--output markdown` renders the same table as a Markdown
table, for a pull request, a wiki, or a build artifact; on `app diff` it renders
the review document instead, with a per-object before and after.

`--output html` is accepted by `app diff` and `app state` only. On `app diff`
it writes the review as one self-contained HTML page: the findings as a
collapsible, searchable tree on the left and the selected finding on the right.
On `app state` it writes the application's description page: the design
hierarchy as a searchable tree and the selected object's properties, settings,
code, and wording beside it. Every other command refuses `html` as a usage
error.

Command results are always enveloped; design documents (`design_state` and
`design_state_diff`, from `app state`, `app diff` in every form, and
`state`/`diff` on the other CLI) are never enveloped and carry their own
`schema_version` and `kind`.

```json
{
  "schema_version": 2,
  "kind": "contract.list",
  "generator": {
    "version": "1.0.0",
    "commit": "...",
    "built_at": "...",
    "go": "...",
    "os": "linux",
    "arch": "amd64",
    "drivers": ["sqlite", "sqlserver"]
  },
  "data": {}
}
```

Command-specific fields are under `data`. Within a major version, existing
field names and meanings are stable and new optional fields may appear in a
minor release, so a consumer must ignore fields it does not recognize.
`schema_version` changes only when the JSON shape breaks.

Fields whose name ends in `_code` carry the repository's own value; any label
beside such a field is advisory and is omitted when the value is not one this
version has a name for. Branch on the code, never on the label.

## Safety behavior

- Inspection commands never write to the source repository. The CLI has no
  write commands.
- Diagnostics, compatibility advisories, and errors go to standard error, so
  JSON on standard output stays valid and decodable.
- JSON is written only for commands that succeeded.

Exit codes:

- `0`: success, including `--help` and commands that succeeded with a
  compatibility warning
- `1`: unexpected internal failure
- `2`: invalid command, arguments, flags, or configuration
- `3`: database, driver, query, or other operational failure
- `4`: timeout or cancellation
- `5`: a requested failure gate matched
- `7`: the requested design object was not found

An unsupported repository version is advisory, not fatal: the command returns
`0` and writes the warning to standard error. Automation that must not act on unvalidated results should check `connect`'s `repository.status` rather than the
exit code.

## Compatibility and support

| Area | Status |
| --- | --- |
| Windows amd64 | Supported target, built and smoke-tested natively for every released version |
| Linux amd64 | Supported target, built and smoke-tested natively for every released version |
| Repository schema `1606070` | Supported |
| Other repository schema versions | Not validated, reported by `connect` with a warning on standard error |
| SQL Server, SQLite | Supported on every platform |
| ODBC / Microsoft Access | Windows amd64 only |

Proprietary `CONTENT` payloads are decoded only where their stored structure is
known. Anything the decoder cannot read is reported as `partial` or
`unknown` with a reason, never guessed at.

When reporting an issue, provide:

- complete `version` output, including the driver list
- the warning or error text from standard error
- operating system and architecture
- the `repository.status` and `repository_version` reported by `connect`
- the exact command line, with credentials removed

Do not attach repository databases, extracted text, or reports to an issue: they can contain correspondence and design data.

## Further reading

[command-reference.md](command-reference.md) covers every command family, its
options, and the recommended drill-down path for a given question.
