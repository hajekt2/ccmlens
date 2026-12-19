# Contributing

All participation follows the [Code of Conduct](CODE_OF_CONDUCT.md). Report
security issues privately as described in [SECURITY.md](SECURITY.md).

## Development certificate of origin

Sign off every commit to certify that you created the change or have the right
to submit it under the project license. Use the
[Developer Certificate of Origin 1.1](https://developercertificate.org/) sign-off:

```bash
git commit -s
```

The sign-off adds a `Signed-off-by:` trailer with your name and email. A pull
request must contain commits signed off in this way.

## Build and test

The project uses Go. Read the Go version from `go.mod`, then run:

```bash
go build ./...
go vet ./...
go test ./...
```

Check formatting with:

```bash
gofmt -l .
```

The fixture `testdata/synthetic/sample.sqlite` is a synthetic sample repository.
Tests and examples use
the synthetic application `SampleLetters`, its documents `Welcome_Letter` and
`Summary_Letter`, its variables `Customer_Name`, `Customer_ID`, and
`Service_Date`, and the sample package names `SampleLetters.pub`, `old.pub`,
and `new.pub`.

## Data handling

Do not include real customer data in issues, pull requests, tests, fixtures,
screenshots, or logs. That includes repository databases, `.pub` packages,
extracted correspondence text, formula or rule source, connection strings,
credentials, and design exports. Use the synthetic fixture or construct minimal
synthetic inputs instead.

## Pull requests

Keep changes focused. Describe the problem, the resulting behavior, and how you
tested the change. Update nearby docs when a command, flag, JSON shape, exit
code, or safety rule changes.
