[← README](../README.md)

## Use as a library

Use Go 1.27 or newer and a native PC/SC reader on Linux, macOS or Windows.
On Linux, install the build dependencies and start PC/SC first:

```sh
sudo apt-get install build-essential pkg-config libpcsclite-dev pcscd
sudo systemctl start pcscd
```

macOS needs Xcode Command Line Tools (`xcode-select --install`); PC/SC is provided
by the OS. Windows uses native bindings and does not require cgo. See
[Reader requirements](readers.md#reader-requirements) for reader/driver setup.

In your own Go project:

```sh
mkdir card-demo
cd card-demo
go mod init example.com/card-demo
go get github.com/somprasongd/go-thai-smartcard/v6
```

The module path carries the `/v6` suffix, so `@latest` is the newest v6 release.
The path without the suffix is the older v1 API and stays on v1.3.1. Releases
tagged before the suffix was added, `v6.2.0` back to `v2.0.0`, can not be
required: Go rejects them because the module path does not match the major
version.

Copy [examples/read-card/main.go](../examples/read-card/main.go) into `main.go`,
then run `go run .`. The example imports the public package directly:

```go
import "github.com/somprasongd/go-thai-smartcard/v6/pkg/smc"
```

It checks transport initialization, waits for a card, reads it once, writes JSON
to stdout and closes the transport. Errors go to stderr with a nonzero exit code.
`Read(nil, opts)` watches all attached readers; pass a reader name pointer to
select one. Face-image reading is enabled; NHSO and laser data are opt-in through
`smc.Options`.

To run the standalone example from this repository:

```sh
cd examples/read-card
GOWORK=off go run .
```

Its own `go.mod` pins the published dependency without a local `replace`, so it
also checks that the library can be consumed from another project. `make example`
runs the same demo. A physical reader and card are needed for a successful read.
To keep running and publish instead, use `StartDaemonCtx`, which takes a channel
of `model.Message`.
