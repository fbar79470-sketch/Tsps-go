# osrs-go-server as a u-root OS image

A bootable Linux initramfs, built with [u-root](https://github.com/u-root/u-root),
that boots straight into the osrs-go-server game server with the built-in
RuneLite gateway enabled. No distribution, no systemd, no JVM: the
kernel unpacks the image into RAM, u-root's `init` runs
`/bin/osrs-init` (the small supervisor in [`uinit/`](uinit/)), which
brings up networking and starts `/bin/server --root /tsps`,
restarting it if it crashes. Ctrl-C on the console shuts the server
down gracefully (saves flushed) and drops to a `gosh` shell.

Two image flavours:

- **runner** (default): prebuilt server baked in, boots straight
  into the game.
- **builder**: runner plus a Go toolchain tarball. On boot the
  supervisor extracts the toolchain, downloads the latest source
  snapshot from GitHub (branch tarball — there is no git binary in
  the image), builds the server in-VM, syncs its definitions, and
  runs the fresh binary. If the download or build fails (offline),
  it falls back to the prebuilt server. Source, Go caches, and the
  extracted toolchain live on the persist disk when there is one,
  so rebuilds are incremental. Expect a much larger image
  (toolchain ~65 MiB compressed) and a slow first boot.

Both images contain:

- the osrs-go-server server binary (static, CGO-free), cross-compiled for
  the target arch — the gateway is in the same binary, enabled by
  the supervisor via `GATEWAY_PORT`
- `/bin/osrs-remote`: SSH server plus embedded Tailscale (tsnet).
  SSH listens on port 22 (password printed to the console and
  persisted on the state disk, or keys from
  `/persist/authorized_keys`). With a Tailscale auth key
  (`osrs.tsnet_authkey=` or `/persist/tsnet-authkey`) the node
  joins the tailnet as `osrs-go-server` and SSH + gateway + game +
  WorldAdmin are reachable over the tailnet — NAT traversal with
  no port forwards. tsnet state persists in `/persist/tsnet`.
  `osrs-remote` is a separate Go module (`remote/`) so the
  tailscale dependency tree stays out of osrs-go-server's `go.mod`.
- `/osrs/target.txt` and `/osrs/data/definitions/` (the operator's
  `world-admin.token` / `world.local.json` are never baked in)
- a CA bundle so the first start can download the rev-242 cache
  from OpenRS2 over TLS
- a minimal u-root command set (`init`, `gosh`, `ip`, `dhclient`,
  `ls`, `cat`, `ps`, `dmesg`, ...)

## Build

Requires Go >= 1.25, `git`, and network access on first build
(u-root is cloned at a pinned tag, default `v0.16.0`, into
`out/u-root-src/`; u-root itself stays out of osrs-go-server's `go.mod`).

```sh
deploy/uroot/build.sh amd64           # runner, or: arm64
deploy/uroot/build.sh amd64 builder   # builder flavour
```

Output: `deploy/uroot/out/initramfs-osrs-<arch>.cpio.gz` (runner)
or `initramfs-osrs-builder-<arch>.cpio.gz` (builder), gitignored
like everything under `out/`. Builder mode downloads the Go
toolchain for the target arch from dl.google.com (sha256-checked,
cached in `out/`).

The initramfs is not a complete OS image by itself: it still needs
a Linux kernel to boot it (any recent kernel with initramfs and a
serial console). The kernel is deliberately not bundled — pick the
one for your hypervisor/hardware.

### Kernel drivers: the one gotcha

Distro kernels build the QEMU-friendly drivers (virtio-net,
virtio-blk, e1000, sometimes ext4) as **modules**, and there is no
module tree in the image by default, so the guest may boot with no
network and no disk. Two ways out:

1. Use a kernel with those drivers built in — e.g. one built from
   [u-root's `configs/`](https://github.com/u-root/u-root/tree/main/configs)
   or a LinuxBoot-style kernel.
2. Pack the modules from a distro kernel into the image; u-root's
   init loads modules found in the image at boot:

   ```sh
   KERNEL_MODULES=/lib/modules/$(uname -r) deploy/uroot/build.sh amd64
   ```

   `build.sh` packs the usual virtio/e1000/block/ext4 set plus its
   `modules.dep` closure, decompressed flat into `/lib/modules/`
   with numeric prefixes (u-root's init loads `*.ko` in filename
   order, dependencies first). The modules must match the exact
   kernel you boot. Note some distro kernels already build virtio
   in (Ubuntu's generic kernel does: `CONFIG_VIRTIO_NET=y`,
   `CONFIG_VIRTIO_BLK=y`, `CONFIG_EXT4_FS=y`), in which case no
   modules are needed for QEMU.

## Boot in QEMU

```sh
deploy/uroot/run-qemu.sh amd64
MODE=builder deploy/uroot/run-qemu.sh amd64
# arm64: KERNEL=/path/to/Image deploy/uroot/run-qemu.sh arm64
```

`run-qemu.sh` defaults to `/boot/vmlinuz-$(uname -r)` on amd64,
2 GiB RAM (`MEMORY=4096` for comfort — definitions plus the
downloaded cache are hungry), 2 CPUs, serial console on stdio, and
QEMU user networking with host forwards:

| Host port | Guest | What |
|---|---|---|
| 43594 | 43594 | RuneLite gateway (JS5 + login + game) |
| 43596 | 43596 | Game WebSocket/HTTP (`jav_config`, browser client) |
| 49600 | 49600 | WorldAdmin panel |
| 2222 | 22 | SSH (password on the console) |

Host-side ports can be moved with `GATEWAY_HOST_PORT`,
`GAME_HOST_PORT`, and `ADMIN_HOST_PORT` when they are taken.

First start downloads the rev-242 cache (~250 MB) from OpenRS2, so
the guest needs outbound network and a correct clock (QEMU passes
host time). Boot with `APPEND="osrs.no_cache=1"` to skip the
download (boot/login work; cache-backed features degrade, and the
gateway stays off because it needs the cache).

On boot the console prints the addresses, the WorldAdmin URL with
its token, and — in the server log — the gateway RSA modulus for
the RuneLite client config:

```properties
jav_config=http://<host>:43596/gateway/jav_config.ws
modulus=<modulus from the boot log>
```

## Persistence

An initramfs is RAM: without a disk, character saves, accounts,
the downloaded cache, the gateway RSA key (so the client modulus),
and the WorldAdmin token all vanish on reboot, and every boot
re-downloads the cache.

Give it a disk and state survives:

```sh
PERSIST_IMG=$PWD/tsps-persist.img deploy/uroot/run-qemu.sh amd64
```

The script creates a raw ext4 image (2 GiB, `PERSIST_SIZE` to
change) if missing and attaches it as virtio-blk. At boot,
`osrs-init` mounts the first of `/dev/vda`, `/dev/sda`,
`/dev/nvme0n1` (override with `osrs.persist=/dev/...`) at
`/persist` and symlinks `data/saves`, `caches`, and `keys` there;
the WorldAdmin token is kept at `/persist/world-admin.token`.
Definitions still come from the image, so updating the server is
"build a new image, reboot" while player state carries over.

Caveats: the disk must be ext4 and the kernel needs ext4 +
the block driver (built-in or packed modules, above). There is no
fsync/journal tuning beyond ext4 defaults and no backup story —
snapshot the image file if the world matters.

## Kernel command-line options

Pass via `APPEND="..."` in `run-qemu.sh`, or directly on any
bootloader's command line:

| Parameter | Default | Meaning |
|---|---|---|
| `osrs.gateway=0\|1` | 1 | RuneLite gateway on/off |
| `osrs.gateway_port=N` | 43594 | Gateway TCP port |
| `osrs.websocket_port=N` | 43596 (43594 without gateway) | Game port |
| `osrs.public_host=HOST` | DHCP address | Host advertised to clients |
| `osrs.no_cache=1` | off | `--no-cache` server boot |
| `osrs.persist=DEV\|none` | auto-detect | State disk, or RAM-only |
| `osrs.admin=0\|1` | 1 | WorldAdmin on `0.0.0.0:49600` (token auth) |
| `osrs.bots=0\|1` | 0 | PlayerBots (off in the image by default) |
| `osrs.ssh=0\|1` | 1 | SSH server on port 22 (console-printed password) |
| `osrs.ssh_port=N` | 22 | SSH TCP port |
| `osrs.tsnet=0\|1` | 1 | Embedded Tailscale; needs an auth key |
| `osrs.tsnet_authkey=KEY` | — | Tailscale auth key (prefer `/persist/tsnet-authkey`; cmdline is world-readable in `/proc`) |
| `osrs.tsnet_hostname=H` | `osrs-go-server` | Tailnet hostname |
| `osrs.tsnet_control_url=U` | — | Control server URL (Headscale) |
| `osrs.build=0\|1` | builder images only | Download latest source + build on boot |
| `osrs.repo=OWNER/NAME` | `fbar79470-sketch/osrs-go-server` | Builder source repo |
| `osrs.branch=NAME` | `main` | Builder source branch |
| `osrs.dhcp=0\|1` | 1 | DHCP; falls back to QEMU user-net static `10.0.2.15/24` |

Networking notes: DHCP runs on the first `e*` interface. If DHCP
fails, the supervisor configures the QEMU user-net defaults
statically, which is also what makes the host forwards work with
no DHCP server. On a bridged LAN the guest gets a real address and
`PUBLIC_HOST` follows it; set `osrs.public_host=` when clients
reach the guest through NAT/a different name. WorldAdmin binds
`0.0.0.0` in the image (unlike the loopback default on a host)
because loopback inside a VM is unreachable — it is still
token-authenticated, and the token is only printed on the console
and stored on the persist disk. Use `osrs.admin=0` to disable it.

## Files

- `build.sh` — cross-compile server + supervisor, clone/build
  u-root, pack the initramfs
- `run-qemu.sh` — boot in QEMU with forwards + optional persist disk
- `uinit/` — the `/bin/osrs-init` supervisor (network, persist
  mount, token, builder mode, server restart loop); its
  command-line parsing is unit-tested with the rest of the repo
- `remote/` — `/bin/osrs-remote` (SSH + tsnet), separate Go module
- `out/` — build output (gitignored): binaries, u-root clone, images

## Verification

Verified 2026-12-27 (amd64): images built for amd64 (159 MiB
cpio, 37 MiB gz, with kernel modules packed) and arm64 (155 MiB /
34 MiB gz; built, not booted). The amd64 image booted headless in
QEMU (TCG, no KVM on the test host) on Ubuntu's 6.8.0-163-generic
kernel with a virtio persist disk:

- u-root init ran `osrs-init`; networking came up via the static
  fallback after DHCP timed out under emulation (expect DHCP to
  work at native speed), `/dev/vda` mounted at `/persist` with
  saves/caches/keys/token created there
- `osrs.no_cache=1` boot: server listened on 43596;
  `/api/world-info`, `/gateway/jav_config.ws`, and WorldAdmin
  answered through the host forwards
- full boot with the rev-242 cache seeded onto the persist disk
  (the test host's egress is proxy-only, so the guest could not
  download it): cache-backed definitions loaded, gateway listened
  on 43594 with its RSA modulus in the log, and a JS5 handshake
  (opcode 15, revision 242) through the host forward was accepted

Not verified: cache download from inside the guest (needs normal
guest egress), a RuneLite login against the image, arm64 boot, and
DHCP success. Boot-to-listening under TCG took ~4 minutes, mostly
DHCP timeout and definition loading; KVM should be far faster.

### Phase 177 (2026-12-28)

Runner + builder images, amd64 + arm64, with `osrs-remote`
(SSH + tsnet). Sizes (gz): runner amd64 50,067,422 B, arm64
46,184,761 B; builder amd64 109,225,417 B, arm64 102,854,000 B.
The size jump vs Phase 168 is mostly tsnet (~9 MiB gz) and, for
builder, the Go toolchain tarball.

amd64 QEMU boot-verified (TCG, 6.8.0-163-generic,
`osrs.no_cache=1`, RAM-only): both images reached a listening
server; `/api/world-info`, jav_config, and WorldAdmin answered
200 through host forwards; SSH answered with its banner on the
forwarded port. Builder image extracted the toolchain
(`go version go1.25.1 linux/amd64` in the guest), attempted the
GitHub source download, failed on DNS (proxy-only host egress —
guest has no direct internet here), and fell back to the prebuilt
server as designed.

Not verified: in-guest source download + build end-to-end (needs
guest egress), tsnet joining a real tailnet (no auth key here),
arm64 boot, SSH login against the image (banner + unit tests
only), cache download / gateway login (no-cache boot).
