# tsps-go as a u-root OS image

A bootable Linux initramfs, built with [u-root](https://github.com/u-root/u-root),
that boots straight into the tsps-go game server with the built-in
RuneLite gateway enabled. No distribution, no systemd, no JVM: the
kernel unpacks the image into RAM, u-root's `init` runs
`/bin/tsps-init` (the small supervisor in [`uinit/`](uinit/)), which
brings up networking and starts `/bin/server --root /tsps`,
restarting it if it crashes. Ctrl-C on the console shuts the server
down gracefully (saves flushed) and drops to a `gosh` shell.

The image contains:

- the tsps-go server binary (static, CGO-free), cross-compiled for
  the target arch — the gateway is in the same binary, enabled by
  the supervisor via `GATEWAY_PORT`
- `/tsps/target.txt` and `/tsps/data/definitions/` (the operator's
  `world-admin.token` / `world.local.json` are never baked in)
- a CA bundle so the first start can download the rev-242 cache
  from OpenRS2 over TLS
- a minimal u-root command set (`init`, `gosh`, `ip`, `dhclient`,
  `ls`, `cat`, `ps`, `dmesg`, ...)

Building tsps-go happens on the host (`build.sh` compiles the server
from this repo, then packs it). The image does not carry a Go
toolchain or the source tree, so it cannot rebuild itself in-VM;
that would add hundreds of MB and is a separate exercise.

## Build

Requires Go >= 1.25, `git`, and network access on first build
(u-root is cloned at a pinned tag, default `v0.16.0`, into
`out/u-root-src/`; u-root itself stays out of tsps-go's `go.mod`).

```sh
deploy/uroot/build.sh amd64   # or: arm64
```

Output: `deploy/uroot/out/initramfs-tsps-<arch>.cpio.gz`
(gitignored, like everything under `out/`).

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

Host-side ports can be moved with `GATEWAY_HOST_PORT`,
`GAME_HOST_PORT`, and `ADMIN_HOST_PORT` when they are taken.

First start downloads the rev-242 cache (~250 MB) from OpenRS2, so
the guest needs outbound network and a correct clock (QEMU passes
host time). Boot with `APPEND="tsps.no_cache=1"` to skip the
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
`tsps-init` mounts the first of `/dev/vda`, `/dev/sda`,
`/dev/nvme0n1` (override with `tsps.persist=/dev/...`) at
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
| `tsps.gateway=0\|1` | 1 | RuneLite gateway on/off |
| `tsps.gateway_port=N` | 43594 | Gateway TCP port |
| `tsps.websocket_port=N` | 43596 (43594 without gateway) | Game port |
| `tsps.public_host=HOST` | DHCP address | Host advertised to clients |
| `tsps.no_cache=1` | off | `--no-cache` server boot |
| `tsps.persist=DEV\|none` | auto-detect | State disk, or RAM-only |
| `tsps.admin=0\|1` | 1 | WorldAdmin on `0.0.0.0:49600` (token auth) |
| `tsps.bots=0\|1` | 0 | PlayerBots (off in the image by default) |
| `tsps.dhcp=0\|1` | 1 | DHCP; falls back to QEMU user-net static `10.0.2.15/24` |

Networking notes: DHCP runs on the first `e*` interface. If DHCP
fails, the supervisor configures the QEMU user-net defaults
statically, which is also what makes the host forwards work with
no DHCP server. On a bridged LAN the guest gets a real address and
`PUBLIC_HOST` follows it; set `tsps.public_host=` when clients
reach the guest through NAT/a different name. WorldAdmin binds
`0.0.0.0` in the image (unlike the loopback default on a host)
because loopback inside a VM is unreachable — it is still
token-authenticated, and the token is only printed on the console
and stored on the persist disk. Use `tsps.admin=0` to disable it.

## Files

- `build.sh` — cross-compile server + supervisor, clone/build
  u-root, pack the initramfs
- `run-qemu.sh` — boot in QEMU with forwards + optional persist disk
- `uinit/` — the `/bin/tsps-init` supervisor (network, persist
  mount, token, server restart loop); its command-line parsing is
  unit-tested with the rest of the repo
- `out/` — build output (gitignored): binaries, u-root clone, images

## Verification

Verified 2026-12-27 (amd64): images built for amd64 (159 MiB
cpio, 37 MiB gz, with kernel modules packed) and arm64 (155 MiB /
34 MiB gz; built, not booted). The amd64 image booted headless in
QEMU (TCG, no KVM on the test host) on Ubuntu's 6.8.0-163-generic
kernel with a virtio persist disk:

- u-root init ran `tsps-init`; networking came up via the static
  fallback after DHCP timed out under emulation (expect DHCP to
  work at native speed), `/dev/vda` mounted at `/persist` with
  saves/caches/keys/token created there
- `tsps.no_cache=1` boot: server listened on 43596;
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
