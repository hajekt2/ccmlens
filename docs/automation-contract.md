# Connector automation contract

The two CLIs remain independent executables. A connector invokes released
binaries as child processes and consumes their published JSON. It does not
import either reader's Go packages. Both CLIs are read-only.

Run capability discovery before scheduling work:

```bash
ccmlens-design capabilities --json
ccmlens-package capabilities --format json
ccmlens-package capabilities --format json --generation 1606070
```

The package `--generation` option assesses the supported-version table compiled
into the binary. It does not inspect a file. Run `inspect --format json
<package.pub>` to read the generation from an actual package. `parse_status: ok`
and `format.support: validated` are separate facts. Parsing a package never
upgrades its coverage status. A version absent from that table is `unrecognized`, even when its number falls between two supported versions.

## Operations

The CLIs publish operation names in `capabilities`. The mapping below is the
stable read-only contract:

| Operation | Design CLI | Package CLI | Contract |
| --- | --- | --- | --- |
| `design.describe` | `connect`, `object kinds`, `object list`, `object describe`, `app state` | `inspect`, `state` | JSON commands use published schemas. Package inspection separates a readable but unrecognized or unparsable file from an operating-system read failure. |
| `design.search` | `object search` | `search` | Each searches one source per invocation, filters by an exact kind or object type, pages with a zero-based `--offset` and a positive `--limit`, and reports `has_more`. No match is a successful result with an empty list, never an unsupported answer. |
| `design.compare` | `app diff` | `diff` | Both emit the shared `design_state_diff` document. Consumers must read `summary.verdict` with `summary.comparability`. |

`object describe --kind language --oi <oi> --json` replaces the positional
identifier for a stored language at OI zero without changing positional `0`,
which remains a literal name. Discovery emits the explicit selector for language
OI zero. Other kinds retain their lookup rules.

The package `search` command covers one package per invocation, reuses the
report's exact `--type` filter, and pages with the same zero-based `--offset`,
positive `--limit`, and `has_more` that design `object search` publishes, so one
pager reads both CLIs. Its contract is `package_search`, published by `contract
show` and committed under `schemas/package-cli/v1/`. Each hit names the object
and the report field that matched and carries a snippet bounded to 160
characters, so a search locates a thing without shipping its whole body.

The contract holds these rules:

- JSON success documents use published schemas. JSON failures are one final line
  on standard error, while standard output stays empty.
- Package inspection separates a readable but unrecognized or unparsable file
  from an operating-system read failure.
- Package and design-state comparisons preserve unknown and not-comparable
  fields. A zero difference count is not presented as complete agreement when
  comparability is incomplete; package-to-package comparisons may use a matching
  valid SHA-256 to prove exact byte identity when no achievable or pairing gap
  remains.
- Package reports and diffs have repeatable exact `--type` filters. Design search
  has an exact `--kind` filter and a positive `--limit`.

## Paging and search

Design `object search` accepts a zero-based `--offset` and returns `offset`,
`limit`, and `has_more`. No match is a successful JSON result with an empty
`objects` array. Design object discovery orders by object kind and OI, which
gives every database driver the same stable pages without locale-dependent name
folding. Search offsets stop at 10,000 and limits at 1,000.

Search terms are literal: wildcard characters such as `%`, `_`, `!`, and `[` have
no pattern semantics. Searching folds the case of the stored name and of the
caller's term with one function per backend, so a term differing only in the
case of a non-ASCII character answers the same objects as the lower-case term.
On SQLite that function is the tool's own upper-casing; SQL Server and Access
follow the database collation and locale. Unicode equivalence and collation
beyond case are not part of the contract.

Design object lookup absence exits `7` with error category `not_found`.
Database, file, and driver failures remain operational errors, so a connector
cannot convert an unreadable source to an empty answer.

Design failure reporting removes configured DSNs and common credential values
before writing text or JSON diagnostics. Credential redaction covers five output
boundaries: plain terminal failures, JSON terminal failures, repository-version
advisory warnings, debug diagnostics, and the structured warning returned by
`connect`. Unquoted ODBC credential values are removed through the semicolon or
line boundary, so ampersands and commas inside a value cannot expose suffixes.

Direct cursor boundaries preserve row errors. Each read checks `rows.Err()`
before treating a missing row as absence. A cursor that ends with a canceled
context preserves that error, whose CLI mapping is exit `4` and category
`timeout`; genuine absence remains exit `7`.

Diff output is intentionally not truncated inside either CLI. The summary and
comparability counts describe the complete comparison, so dropping findings in
the reader would create a document whose verdict and findings disagree. A
connector may cap the child process and reject an oversized result.

The package CLI accepts file paths and output paths, not database or service
credentials.

## Guaranteed behavior

Each of these holds for released binaries.

- **Diagnostics stay off standard output.** A repository reporting an
  unsupported schema version still writes its advisory, the logger's output, and
  both CLIs' error documents to standard error; standard output is one parseable
  document or empty.
- **Failures cannot leak credentials.** `connect`, `object list`, `object
  search`, and `object describe` report a DSN that fails in any of three layers:
  the SQL Server driver's connection-string parser, name resolution, or the ODBC
  driver manager. No password reaches either stream, and no failure writes
  standard output.
- **Interruption is its own category.** A cancelled read of `object list`,
  `object search`, or `object describe` exits `4` with category `timeout`, not
  `7`/`not_found`. An interrupted read reported as an absence would tell a caller that a
  repository does not contain an object it does contain.
- **A malformed package fails closed.** Empty, non-package, truncated, and
  catalog-corrupted files put through `inspect` and `state` behave as follows.
  `inspect` reports a readable file it could not recognize, which is itself an
  answer.
  `state` has no partial document to offer and exits `1` with an operational
  document and empty standard output. A failed read leaves no `--out` file
  behind.
- **Parsing still does not upgrade support.** A package whose catalog magic does not validate reports a version this build has never seen, so its format
  support falls to `unrecognized` and every decoder to `unproven` even though the
  container header still reads. It does not inherit a `validated` status.
- **A failure is machine-readable everywhere.** Both CLIs write nothing to
  standard output on a failure and report the documented exit code and category.
  `capabilities` needs no profile or input, so a connector can report why a
  source is unavailable without opening it.

## Reported, not changed

**A failed output stream leaves bytes already written behind.**
The design CLI's two largest documents, `app report --json` and `app state
--depth detailed --json`, are streamed as they are rendered rather than built in
memory first, because the largest reports can be very large. Validation and an
unreadable source are detected before anything is written, so those failures
still write nothing to standard output and report the same exit code and
category. Only a write that fails after the document opened, such as a closed
pipe or a full filesystem behind `--out`, can leave a prefix of the document
behind. A consumer that reads a non-empty standard output as a complete document
has to check the child's exit status, which it has to do anyway.

`object search` without `--kind` fans out across the standalone families and
fetches `offset + limit + 1` rows from each, so a maximal page scans many rows.
A family whose table the repository does not hold contributes no rows instead of
an answer of its own, because such a repository holds no objects of that kind; a
search that names that kind still refuses and names the missing table. The result
is bounded and the connector's deadline bounds the wall clock, so this is a
scaling property worth knowing before a large repository is searched without a
kind filter.

## Exit behavior

| Outcome | Design CLI | Package CLI |
| --- | --- | --- |
| Success, including an empty search or no differences | `0` | `0` |
| Internal failure | `1` | Included in operational code `1` |
| Invalid arguments | `2` | `2` |
| Source read or operational failure | `3` | `1` |
| Timeout or cancellation | `4` | Connector deadline terminates the process and classifies the result |
| Requested gate matched | `5` | Diff change gate `3` |
| Requested design object absent | `7` | Not applicable to package inspection |


The compatibility boundary preserves published standard-output bytes, exit
codes, and error categories. Error message text is diagnostic and may change.
Success output values are unchanged by this rule.

On a non-zero JSON run, decode the last line of standard error. The document
repeats the exit code and carries a stable category, and every failing code in
both CLIs maps to a category that names it, so a caller may branch on either.
A design search or listing with no matches is not an error; it returns
`objects: []` and `has_more: false`. A package search with no matches is the same
answer in its own document: `hits: []` and `has_more: false`. Neither is
reported as unsupported, because an unavailable operation and an empty source
need different responses from a caller.
