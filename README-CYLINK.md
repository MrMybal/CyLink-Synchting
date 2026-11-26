# CyLink-Syncthing — Syncthing, CyLink build

This branch (`cylink`) is Syncthing v2.1.7 with two additions for [CyLink](https://github.com/MrMybal/CyLink):

- an application channel that lets the local CyLink engine send its own data inside the BEP
  connections Syncthing maintains with each device. CyLink thus uses a single connection per peer
  and inherits Syncthing's discovery, NAT traversal and relays;
- an embeddable library (`cmd/libsyncthing`, built with `-buildmode=c-shared`) so that Syncthing
  runs inside the CyLink program, reached through in-memory connections.

- `lib/protocol/cylink_app.go`: BEP message type `0x4359` (opaque bytes) and the connection hooks.
- `lib/protocol/protocol.go`: wiring of that message type and of the hooks.
- `lib/cylinkbridge/`: loopback bridge, enabled by `CYLINK_BRIDGE_ADDRESS` and `CYLINK_BRIDGE_TOKEN`.
- `lib/syncthing/syncthing.go`: starts the bridge (`Options.CylinkBridge` or the environment).
- `cmd/libsyncthing/`: the library and its C interface `cysyncthing.h`.
- `lib/cylinkinproc/`: in-memory listener for the REST API; `lib/api/api.go` uses it when enabled.
- `internal/slogutil/cylink_output.go`: `SetOutput`, so that the library never writes to the host's
  standard output.

Official Syncthing builds skip the unknown message type, so this build stays fully compatible with
them for file synchronization. Protocol details: `docs/SyncthingTunnel.md` in the CyLink repository.

Version string: `v2.1.7-cylink.2`. License: MPL-2.0, like Syncthing. Build the library with cgo, for
example on Windows with llvm-mingw:

    CGO_ENABLED=1 CC=x86_64-w64-mingw32-clang go build -buildmode=c-shared -o cysyncthing.dll ./cmd/libsyncthing

## Repository checks

Run Gitleaks 8.30.1 or later against the local Git history and working directory:

    gitleaks git --log-opts="--all" --redact .
    gitleaks dir --redact .

`.gitleaks.toml` extends the default rules with exceptions for the known public
test keys inherited from Syncthing v2.1.7. Each exception requires the expected
file path and either the known PEM body prefix or the exact API key. These test
keys must never be used in production.
Keep credentials in local `.env` files, which Git ignores.

`.claude/settings.json` disables Claude Code's commit attribution for this project.
