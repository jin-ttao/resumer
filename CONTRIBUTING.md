# Contributing

Thanks for helping improve resumer. Bug fixes, tests, documentation, and focused feature proposals are welcome.

## Development setup

- Install Go 1.24.2 or newer.
- Clone the repository and run commands from its root.

```sh
go vet ./...
go test ./...
```

The end-to-end tests exercise terminal behavior and may require a Unix-like environment. On Windows, run the focused package tests for the code you changed and report any platform-specific failures in your pull request.

## Pull requests

- Keep each pull request focused and link the issue it addresses.
- Add or update tests for behavior changes.
- Run `gofmt` on changed Go files, then run `go vet ./...` and relevant tests.
- Describe the behavior change and validation performed. List known platform limitations clearly.
