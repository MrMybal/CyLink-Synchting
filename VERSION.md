# CyLink-Syncthing — Version notes

[Back to README](README.md) · [Français](VERSION.fr.md)

**CyLink build: v2.1.7-cylink.2**<br>
**Upstream engine: Syncthing v2.1.7**<br>
**C ABI: 1 · Bridge protocol: 1**<br>
**Distribution: source code, branch `cylink`**

This source publication does not assign an Alpha, Beta or Stable maturity level and does not include prebuilt packages.

## Changes in this CyLink build

- Adds BEP application message type `0x4359` and hooks for peer connection, disconnection and incoming data.
- Adds `lib/cylinkbridge`: an authenticated loopback bridge or an embedded bridge using in-memory connections.
- Adds `cmd/libsyncthing` and `cysyncthing.h` for embedding the engine through C ABI 1.
- Adds `lib/cylinkinproc` and REST API wiring for in-memory HTTP connections.
- Routes embedded engine logs through a selectable output instead of the host's standard output.

The standalone executable retains ordinary Syncthing file synchronization. The shared-library integration and its interface are documented in the [integration guide](README-CYLINK.md) and [C header](cmd/libsyncthing/cysyncthing.h).

## Known limitations

- One Syncthing instance per process because locations, protocol hooks and other engine state are process-wide.
- CyLink application traffic needs a compatible build on both peers. Official peers can synchronize files and skip the unknown application message type.
- The bridge serves one host client at a time; a new client replaces the previous one.
- The standalone bridge accepts only numeric loopback addresses and requires a token of at least 16 bytes.
- Shared-library builds need cgo and a C compiler matching the target. Source commands do not imply a supplied binary for each platform.
- The integration guide in `README-CYLINK.md` and source API comments are currently in English.

## Issues and upstream notes

There is no separate confirmed-bug list for this source publication. Consult the [CyLink-Syncthing issue tracker](https://github.com/MrMybal/CyLink-Synchting/issues) for reports.

Syncthing's own release notes remain in [relnotes/](relnotes/). The [upstream v2.1.7 tag](https://github.com/syncthing/syncthing/tree/v2.1.7) identifies the engine base; upstream release packages do not include the CyLink application channel.
