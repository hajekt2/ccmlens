# ccmlens-package guide

`ccmlens-package` is a read-only command-line tool that inventories an OpenText
Exstream `.pub` package and produces text or JSON reports. It does not require
an Exstream, Go, Java, or Python installation.

## Verify the distribution

Compare the archive's SHA-256 value with the accompanying `checksums.txt`
before extracting it.

Windows PowerShell:

```powershell
Get-FileHash .\ccmlens-package_1.0.0_windows_amd64.zip -Algorithm SHA256
```

Linux:

```bash
sha256sum ccmlens-package_1.0.0_linux_amd64.tar.gz
```

The Windows executable is not Authenticode-signed, so Windows may display an
unknown-publisher warning. Download it from the repository's GitHub Release and
verify the archive checksum before running it.

## Confirm the installed version

Windows PowerShell:

```powershell
.\ccmlens-package.exe --version
```

Linux:

```bash
./ccmlens-package --version
```

Record this output when requesting support because it includes the version,
source commit, and build timestamp.

For automation, inspect the binary's declared contracts and coverage before
opening a package:

```bash
./ccmlens-package capabilities --format json --generation 1606070
```

Only Design Manager generation `1606070` reports `validated`. A package from
another generation may parse while its capability status remains `decoded`,
`partial`, or `unrecognized`. Parsing alone is not a support claim.

## Generate reports

Windows text report:

```powershell
.\ccmlens-package.exe "C:\Exstream\Packages\SampleLetters.pub" `
  --out "C:\Exstream\Reports\SampleLetters.txt"
```

Windows standard JSON:

```powershell
.\ccmlens-package.exe "C:\Exstream\Packages\SampleLetters.pub" `
  --format json `
  --out "C:\Exstream\Reports\SampleLetters.json"
```

Linux standard JSON:

```bash
./ccmlens-package /opt/exstream/packages/SampleLetters.pub \
  --format json \
  --out /var/tmp/exstream-reports/SampleLetters.json
```

JSON uses two-space indentation by default. Add `--compact` for one-line output,
or select exact object types with repeatable flags such as `--type Variable
--type Function`. Variable settings, including decoded default entries where the
current framing validates, are included in both standard and detailed reports.

Use `--json-mode detailed` with JSON output to include formula, function, and
rule code, function argument names and decoded argument details, and paragraph
text content:

```powershell
.\ccmlens-package.exe "C:\Exstream\Packages\SampleLetters.pub" `
  --format json --json-mode detailed `
  --out "C:\Exstream\Reports\SampleLetters-detailed.json"
```

Detailed mode reports the code as the author typed it. The package stores the
original Exstream Design source alongside each compiled block, so it normally
returns the author's own text, comments, and indentation included. The
`code_origin` field says whether a body came from the package (`stored_source`)
or was rebuilt from the compiled form (`reconstructed`). Only one body is
reported per object; the compiled representation is not included.

Detailed reports contain proprietary source code, the literal wording of
customer correspondence, local paths, and data mappings. Store and transfer
them according to the customer's sensitive-data requirements. Use the default
`standard` mode when only the object inventory is needed.

## Find wording inside one package

To locate a phrase, a variable setting, or a piece of logic without producing a
whole detailed report:

```bash
./ccmlens-package search "customer id" /opt/exstream/packages/SampleLetters.pub
./ccmlens-package search --format json --type Variable "currency" /opt/exstream/packages/SampleLetters.pub
```

The term is matched as a case-insensitive literal substring, never as a pattern.
Search covers object names, decoded paragraph wording, variable settings, and
formula, function, and rule source, and reports the object and the report field
that matched with a snippet of at most 160 characters around the match. A search
therefore locates wording without writing out the detailed report that contains
it, which keeps the sensitive-data handling above out of the picture for a
lookup. Use `--offset` and `--limit` to page, and `--type` to restrict the object
types searched. A package that does not contain the term returns an empty result
and exits `0`.

## Describe the design as a state document

`state` writes the same design-state document that `ccmlens-design app state`
writes, so the input can be compared with the repository it was built from. Add
`--depth detailed` for code and wording, and `--format html` for one
self-contained page with a searchable object tree. `contract list` names every
JSON document this build writes, and `contract show <kind>` prints its JSON
Schema.

## Compare two packages

Compare a previously deployed package with a new one:

```powershell
.\ccmlens-package.exe diff `
  "C:\Exstream\Packages\old.pub" `
  "C:\Exstream\Packages\new.pub" `
  --out "C:\Exstream\Reports\SampleLetters-diff.txt"
```

```bash
./ccmlens-package diff \
  /opt/exstream/packages/old.pub \
  /opt/exstream/packages/new.pub \
  --format json --out /var/tmp/exstream-reports/SampleLetters-diff.json
```

For a review somebody reads rather than a record a pipeline keeps,
`--format markdown` writes the diff as a Markdown document and `--format html`
as one self-contained HTML page: the verdict and coverage first, the findings as
a collapsible, searchable tree on the left, and the selected finding, its
changed fields, a code body as a coloured patch, on the right. The page fetches
nothing, so it opens from a file share or a build artifact on a machine with no
network.

```bash
./ccmlens-package diff \
  /opt/exstream/packages/old.pub \
  /opt/exstream/packages/new.pub \
  --format html --out /var/tmp/exstream-reports/SampleLetters-diff.html \
  --json-out /var/tmp/exstream-reports/SampleLetters-diff.json
```

Either side may instead be a JSON report produced earlier by this tool, so a
baseline can be archived without keeping the package it came from:

```bash
./ccmlens-package /opt/exstream/packages/old.pub \
  --format json --compact --out /var/tmp/baseline.json
./ccmlens-package diff /var/tmp/baseline.json /opt/exstream/packages/new.pub
```

A report compared with the `.pub` it was produced from reports no changes, so a
stored baseline is as good as the `.pub` for this purpose. Its verdict can still
read `no-differences-among-comparable-fields` when different `.pub` files hold a
field this version does not decode; the change counts and `--fail-on-change`
treat that as unchanged. Package-only inputs with matching valid SHA-256 values
and at least one compared field instead report `no-differences-found`, while
keeping coverage and limits visible. A stored `design_state` compared with its
package keeps the verdict from its decoded coverage. Each report records the
version of the tool, the depth, and the object types it was produced with, and a
report that does not fit is rejected with an explanation rather than compared
anyway. Regenerate reports after a tool upgrade if the comparison rejects them.

Each object is reported as added, removed, moved, property-changed,
content-changed, unchanged, or not-comparable. By default the comparison covers
versions, ownership, variable settings, and data-file mappings; add
`--json-mode detailed` to compare code, function arguments and argument metadata,
and correspondence wording as well. `--type` narrows both packages the same way
it narrows a report.

Objects are paired by type and name, so a renamed object reads as one removal
and one addition. Two builds of one application keep each object's id across a
rename; add `--lineage same-lineage` to pair by id, and a rename is reported as
one change that names the old name.

Objects the tool cannot pair unambiguously, such as several objects of the same
type and name that all differ, are reported as `not-comparable` rather than
matched by guesswork. Such a group is reported once, not once per object, and
still states what is certain: how many objects it covers on each side, whether
the counts prove that none was added or removed, and any field whose value moved
the same way across the whole group. Only the object-to-object mapping is left
open. When that happens, the result reports `not-comparable` and preserves the
counts and reasons in its findings and comparability details.

If either package contains an object type this version does not support, the CLI
emits a warning on standard error and omits that type rather than presenting it
as a complete inventory.

Add `--fail-on-change` in an automated pipeline to exit with code `3` when object
or subject differences are found, or when nothing could be compared at all. A
partial comparison with no differences does not gate:

```bash
./ccmlens-package diff old.pub new.pub --fail-on-change
```

Differences in `.pub` metadata alone, meaning the object versions it was built
from (`Approved only` or `WIP for all users`), the creation date, the as-of date,
and who created it, are shown beside each input rather than as findings, and do
not trigger that exit code, because rebuilding unchanged content always moves
them.

## Safety behavior

- Neither input package is ever modified.
- Empty, truncated, or unrelated files are rejected.
- The tool refuses output paths that refer to an input package or to one another.
- Existing output files are not overwritten. Remove, archive, or rename an
  earlier report before rerunning the command.
- Compatibility and unsupported-object warnings are written to standard error;
  JSON written to standard output remains valid.

Exit codes:

- `0`: success
- `1`: input, parsing, JSON encoding, or output filesystem failure
- `2`: invalid arguments or unsafe path combination
- `3`: `diff --fail-on-change` found object or subject differences, or could
  compare nothing at all

## Compatibility and support

| Area | Status |
| --- | --- |
| Windows amd64 | Supported target, built and smoke-tested natively for every released version |
| Linux amd64 | Supported target, built and smoke-tested natively for every released version |
| Design Manager `1606070` | Supported: package overview, inventory, variable settings, code, paragraph wording, and file mappings are read |
| Other Design Manager versions | Read and reported at a stated support level, with a warning on standard error; none of them is a supported version |

Memory use grows with the input file: allow about its size for a standard report
or `inspect`, up to three times its size for `search`, and up to eight times its
size for detailed reports and detailed `state`.

Older packages are read rather than refused, but how much comes out of them
depends on how old they are. Every report carries a `format` block naming the
exact Design Manager version, its support level, and each decoder's support
status. Claims apply only to exact versions in the format table, not to a
whole release line. Check any version against the running binary before relying
on its data:

```bash
./ccmlens-package capabilities --format json --generation <design-manager-version>
```

An exact version absent from the format table reports `unrecognized`, even
when another build from the same Exstream line is known. The package may still
read, but the CLI makes no coverage claim. A decoder marked `unproven` is not a
weaker yes: this build states no support for it on that generation, so nothing
is claimed either way.

Use `ccmlens-package inspect <package.pub>` when a package is rejected and you
need to know why. It reports the container header, the generation, and whether a
full report could be produced, and it does not refuse a file it cannot parse.

A valid package header means the file is structurally recognizable. It does not
mean every payload variant inside it is supported. Compatibility and
unsupported-object warnings go to standard error, so JSON on standard output
stays machine-readable.

If a package from a Design Manager version this build does not validate has to
be processed, treat the report as provisional and report it as described below.

When reporting an issue, provide:

- complete `--version` output
- the warning or error text from standard error
- operating system and architecture
- Exstream Design Manager version
- SHA-256 of the installed archive or executable

Do not attach package files or detailed reports to an issue; they can hold
production data.
