<table width="100%">
  <tr>
    <td width="300" align="left" valign="top">
      <a href="README-CYLINK.md">Integration guide</a><br>
      <a href="https://github.com/MrMybal/CyLink-Synchting">Repository</a><br>
      <a href="https://docs.syncthing.net/">Syncthing manual</a><br><br>
      <sub>README</sub><br>
      <a href="README.md">English</a> · <a href="README.fr.md">Français</a>
    </td>
    <td width="400" align="center" valign="middle">
      <strong>CyLink-Syncthing</strong><br><sub>Syncthing engine · CyLink channel · C ABI</sub>
    </td>
    <td width="300" align="right" valign="top">
      <p><sub>Application and library license</sub><br><a href="LICENSE"><strong>MPL-2.0</strong></a></p>
      <p><sub>Version</sub><br><a href="VERSION.md"><strong>v2.1.7-cylink.2</strong></a><br><strong>SOURCE DISTRIBUTION</strong></p>
      <p><sub>Syncthing v2.1.7 · C ABI 1</sub></p>
    </td>
  </tr>
</table>

<h1 align="center">CyLink-Syncthing</h1>

The Syncthing component used by [CyLink](https://github.com/MrMybal/CyLink). It adds an application data channel to Syncthing's existing peer connections and exposes the engine as a shared library for host applications.

> **SOURCE DISTRIBUTION · v2.1.7-cylink.2**
>
> Build from the `cylink` branch. This publication contains source code; it does not supply a prebuilt CyLink package or establish a stable-release designation. Read the [changes and known limitations](VERSION.md).

## About CyLink-Syncthing

CyLink can carry its own application messages inside the same BEP connections used for file synchronization. The channel follows Syncthing's device discovery, direct TCP/QUIC connections, NAT traversal and relays.

A host can run Syncthing inside its own process through `cysyncthing`. The REST API, CyLink bridge and log stream are then reached through in-memory connections. Syncthing still opens the network connections needed for discovery and synchronization.

The existing Syncthing web interface remains available. Official Syncthing peers continue to synchronize files; CyLink application data requires a compatible peer. See the [integration guide](README-CYLINK.md) and [C interface](cmd/libsyncthing/cysyncthing.h).

## Features

- **Application channel:** opaque payloads carried by BEP message type `0x4359`, with connection and data callbacks.
- **Peer lifecycle:** notifications when a device connects, disconnects or sends application data.
- **Two bridge modes:** an authenticated loopback TCP bridge for a separate process, or in-memory connections for an embedded engine.
- **C ABI 1:** identity generation, start/stop/state, version queries and connection I/O with timeouts.
- **Shared transport:** file synchronization and application messages use Syncthing's established peer transport.

---

## Installation

This repository is distributed as source. Use the executable when supervising Syncthing as a process, or build the shared library when embedding it in CyLink.

For an existing CyLink checkout, its `tools/build_syncthing.py` helper builds this fork and installs the engine with its notices and source reference. The manual steps below work from this repository.

## Source, build and required libraries

### Requirements

- Go **1.26.2 or later**, as declared in [go.mod](go.mod).
- Git to obtain the `cylink` branch.
- A C compiler compatible with the target for `cgo` shared-library builds; the Windows example uses llvm-mingw.
- Go module dependencies from [go.mod](go.mod) and [go.sum](go.sum). Keep the module path `github.com/syncthing/syncthing`, which is used by the source imports.

### Get the source

```sh
git clone --branch cylink https://github.com/MrMybal/CyLink-Synchting.git
cd CyLink-Synchting
```

### Build and run the executable

```sh
go run build.go -version v2.1.7-cylink.2 build syncthing
```

The executable is written to `bin/`. On Windows, use `./bin/syncthing.exe serve`; on Linux or macOS, use `./bin/syncthing serve`. Syncthing's [getting-started manual](https://docs.syncthing.net/intro/getting-started.html) describes device pairing and folders.

To use the standalone CyLink bridge, the host sets `CYLINK_BRIDGE_ADDRESS` to a numeric loopback address and port, and `CYLINK_BRIDGE_TOKEN` to a generated secret of at least 16 bytes. The bridge protocol is documented in [lib/cylinkbridge/bridge.go](lib/cylinkbridge/bridge.go).

<details>
<summary>Build the shared library on Windows with PowerShell</summary>

Make Go and llvm-mingw available in `PATH`, then run:

```powershell
go run build.go assets
$env:CGO_ENABLED = "1"
$env:CC = "x86_64-w64-mingw32-clang"
go build -trimpath -buildmode=c-shared -ldflags "-s -w -X github.com/syncthing/syncthing/lib/build.Version=v2.1.7-cylink.2" -o bin/cysyncthing.dll ./cmd/libsyncthing
```

Use [cysyncthing.h](cmd/libsyncthing/cysyncthing.h) as the public interface. On Linux or macOS, select the corresponding C compiler and output name (`libcysyncthing.so` or `libcysyncthing.dylib`); target-specific builds require their matching toolchains.

The host supplies a home directory and runtime settings to `cyst_start`, obtains API/bridge/log handles with `cyst_dial`, and releases returned strings with `cyst_free`. Only one Syncthing instance can run in a process.

</details>

---

## License

CyLink-Syncthing and the added integration files use the [Mozilla Public License 2.0](LICENSE). Preserve the upstream [AUTHORS](AUTHORS) and source notices. When redistributing binaries, provide the corresponding MPL-covered source and required notices.

### Main engine and build components

| Library · source | License · terms | Use / scope |
| --- | --- | --- |
| [Syncthing v2.1.7](https://github.com/syncthing/syncthing/tree/v2.1.7) | [MPL-2.0](LICENSE) | Synchronization engine and the base of this fork. |
| [quic-go](https://github.com/quic-go/quic-go) | [MIT](https://github.com/quic-go/quic-go/blob/v0.63.0/LICENSE) | QUIC peer transport. |
| [Protocol Buffers for Go](https://github.com/protocolbuffers/protobuf-go) | [BSD-3-Clause](https://github.com/protocolbuffers/protobuf-go/blob/v1.36.12/LICENSE) | BEP message encoding and opaque application payloads. |
| [LZ4 for Go](https://github.com/pierrec/lz4) | [BSD-3-Clause](https://github.com/pierrec/lz4/blob/v4.1.33/LICENSE) | Protocol compression. |
| [suture](https://github.com/thejerf/suture) | [MIT](https://github.com/thejerf/suture/blob/v4.0.6/LICENSE) | Runtime service supervision. |
| [flock](https://github.com/gofrs/flock) | [BSD-3-Clause](https://github.com/gofrs/flock/blob/v0.13.1/LICENSE) | Home-directory locking. |
| [modernc SQLite](https://gitlab.com/cznic/sqlite) | [BSD-3-Clause](https://gitlab.com/cznic/sqlite/-/blob/v1.60.1/LICENSE), SQLite public domain | Default SQLite backend without cgo. |
| [go-sqlite3](https://github.com/mattn/go-sqlite3) | [MIT](https://github.com/mattn/go-sqlite3/blob/v1.14.52/LICENSE), SQLite public domain | SQLite backend in cgo builds, including the shared library. |
| [Go](https://go.dev/) | [BSD-3-Clause and bundled notices](https://go.dev/LICENSE) | Build toolchain and Go runtime. |

### Bundled web interface

| Library · source | License · terms | Use / scope |
| --- | --- | --- |
| [AngularJS](https://github.com/angular/angular.js) and bundled Angular extensions | [MIT and extension notices](gui/default/vendor/angular/) | Syncthing web interface and translations. |
| [jQuery](https://github.com/jquery/jquery) | [MIT](gui/default/vendor/jquery/LICENSE) | Web interface DOM helpers. |
| [Bootstrap](https://github.com/twbs/bootstrap) | [MIT](gui/default/vendor/bootstrap/LICENSE) | Web interface styling. |
| [Fancytree](https://github.com/mar10/fancytree) | [MIT](gui/default/vendor/fancytree/LICENSE.txt) | Folder tree widgets. |
| [Moment.js](https://github.com/moment/moment) | [MIT](gui/default/vendor/moment/LICENSE) | Date formatting. |
| [HumanizeDuration.js](https://github.com/EvanHahn/HumanizeDuration.js) | [MIT](gui/default/vendor/HumanizeDuration.js/LICENSE.txt) | Duration formatting. |
| [Date Range Picker](https://github.com/dangrossman/daterangepicker) | [MIT](gui/default/vendor/daterangepicker/LICENSE) | Date range controls. |
| [Fork Awesome](https://github.com/ForkAwesome/Fork-Awesome) | [MIT CSS](gui/default/vendor/fork-awesome/css/LICENSE.txt) · [SIL OFL 1.1 fonts](gui/default/vendor/fork-awesome/fonts/LICENSE.txt) | Web interface icons. |

This component index does not replace complete dependency notices. Additional Go modules and their pinned versions are listed in [go.mod](go.mod) and [go.sum](go.sum); retain their terms with distributions.

## References and links

- [Integration guide](README-CYLINK.md) · [C API](cmd/libsyncthing/cysyncthing.h).
- [Version notes and limitations](VERSION.md) · [Issue tracker](https://github.com/MrMybal/CyLink-Synchting/issues).
- [CyLink](https://github.com/MrMybal/CyLink) · [Source repository](https://github.com/MrMybal/CyLink-Synchting).
- [Syncthing manual](https://docs.syncthing.net/) · [Original upstream README](README-SYNCTHING.md) · [Upstream source](https://github.com/syncthing/syncthing).
