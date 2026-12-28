#!/bin/sh
# Build a u-root initramfs image that boots straight into tsps-go
# (game server + built-in RuneLite gateway). See README.md in this
# directory for booting, networking, and persistence.
#
# Usage:
#   deploy/uroot/build.sh [amd64|arm64]
#
# Environment:
#   GO              Go toolchain (default: go from PATH; needs >= 1.25)
#   UROOT_VERSION   u-root tag to build with (default: v0.16.0, the
#                   newest release whose go.mod accepts Go 1.24+)
#   CA_BUNDLE       CA certificates for the cache download
#                   (default: /etc/ssl/certs/ca-certificates.crt)
#   KERNEL_MODULES  Optional /lib/modules/<version> directory whose
#                   networking/block modules are packed into the
#                   image (needed with distro kernels that build
#                   virtio/e1000/ext4 as modules; see README.md)
#   OUT             Output directory (default: deploy/uroot/out)
set -eu

ARCH="${1:-amd64}"
case "$ARCH" in
amd64 | arm64) ;;
*)
	echo "usage: $0 [amd64|arm64]" >&2
	exit 2
	;;
esac

GO="${GO:-go}"
# The u-root tool shells out to `go`; make sure it can find the same
# toolchain even when GO is a path outside PATH.
case "$GO" in
*/*) PATH="$(dirname "$GO"):$PATH" ;;
esac
export PATH
UROOT_VERSION="${UROOT_VERSION:-v0.16.0}"
CA_BUNDLE="${CA_BUNDLE:-/etc/ssl/certs/ca-certificates.crt}"

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../.." && pwd)
OUT="${OUT:-$SCRIPT_DIR/out}"
mkdir -p "$OUT"
OUT=$(CDPATH= cd -- "$OUT" && pwd)
# The server binary is large; linking it needs more temp space than
# a small tmpfs /tmp may have.
if [ -z "${GOTMPDIR:-}" ]; then
	GOTMPDIR="$OUT/.gotmp"
	mkdir -p "$GOTMPDIR"
	export GOTMPDIR
fi

echo "== building tsps-go server + tsps-init for linux/$ARCH"
cd "$REPO_ROOT"
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" "$GO" build -trimpath -ldflags='-s -w' \
	-o "$OUT/server-$ARCH" ./cmd/server
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" "$GO" build -trimpath -ldflags='-s -w' \
	-o "$OUT/tsps-init-$ARCH" ./deploy/uroot/uinit

# u-root is built from a pinned source clone: the image commands are
# named by path inside that tree, and this keeps u-root out of
# tsps-go's own go.mod.
UROOT_SRC="$OUT/u-root-src"
if [ ! -d "$UROOT_SRC/.git" ]; then
	echo "== cloning u-root $UROOT_VERSION"
	git clone --depth 1 --branch "$UROOT_VERSION" \
		https://github.com/u-root/u-root "$UROOT_SRC"
fi
UROOT_BIN="$OUT/u-root"
if [ ! -x "$UROOT_BIN" ]; then
	echo "== building u-root tool"
	(cd "$UROOT_SRC" && "$GO" build -o "$UROOT_BIN" .)
fi

# Files packed into the image. The server root is /tsps: target.txt
# plus data/definitions (minus the operator's token/local overrides,
# which must never be baked into an image). Saves, caches, and keys
# are created at boot (RAM, or symlinked to the persist disk).
FILES=""
add_file() { # host-path image-path
	FILES="$FILES -files $1:$2"
}
add_file "$OUT/server-$ARCH" "bin/server"
add_file "$OUT/tsps-init-$ARCH" "bin/tsps-init"
add_file "$REPO_ROOT/target.txt" "tsps/target.txt"
for f in "$REPO_ROOT"/data/definitions/*; do
	base=$(basename "$f")
	case "$base" in
	world-admin.token | world.local.json) continue ;;
	esac
	add_file "$f" "tsps/data/definitions/$base"
done
if [ -f "$CA_BUNDLE" ]; then
	add_file "$CA_BUNDLE" "etc/ssl/certs/ca-certificates.crt"
else
	echo "WARNING: no CA bundle at $CA_BUNDLE; the OpenRS2 cache" >&2
	echo "download will fail TLS verification in the image." >&2
	echo "Set CA_BUNDLE or boot with tsps.no_cache=1." >&2
fi

# Optional kernel modules for distro kernels. u-root's init loads
# flat /lib/modules/*.ko in filename order (InstallAllModules, no
# dependency resolution), so pack the usual virtio/e1000/block/ext4
# set plus its modules.dep closure, decompressed, with numeric
# prefixes that put dependencies first. KERNEL_MODULES points at a
# /lib/modules/<version> matching the kernel that will boot.
if [ -n "${KERNEL_MODULES:-}" ]; then
	echo "== packing kernel modules from $KERNEL_MODULES"
	MOD_STAGE="$OUT/modules-$ARCH"
	rm -rf "$MOD_STAGE"
	mkdir -p "$MOD_STAGE"
	WANTED="virtio_net virtio_blk e1000 e1000e ne2k-pci 8139cp ata_piix sd_mod ext4"
	SEEN=""
	ORDER=""
	# Depth-first post-order over modules.dep: dependencies first.
	visit_module() {
		case " $SEEN " in *" $1 "*) return ;; esac
		SEEN="$SEEN $1"
		deps=$(grep "^$1:" "$KERNEL_MODULES/modules.dep" 2>/dev/null | cut -d: -f2- || true)
		for dep in $deps; do
			visit_module "$dep"
		done
		ORDER="$ORDER $1"
	}
	for name in $WANTED; do
		rel=$(cd "$KERNEL_MODULES" && find . -name "$name.ko*" | head -n 1 | sed 's|^\./||')
		[ -n "$rel" ] && visit_module "$rel"
	done
	i=0
	for rel in $ORDER; do
		base=$(basename "$rel")
		name=$(echo "$base" | sed 's/\.ko.*//')
		staged=$(printf '%s/%02d-%s.ko' "$MOD_STAGE" "$i" "$name")
		case "$base" in
		*.ko) cp "$KERNEL_MODULES/$rel" "$staged" ;;
		*.ko.gz) gzip -dc "$KERNEL_MODULES/$rel" >"$staged" ;;
		*.ko.xz) xz -dc "$KERNEL_MODULES/$rel" >"$staged" ;;
		*.ko.zst) zstd -dcq "$KERNEL_MODULES/$rel" >"$staged" ;;
		*) echo "note: skipping module $rel (unknown compression)" >&2; continue ;;
		esac
		add_file "$staged" "lib/modules/$(basename "$staged")"
		i=$((i + 1))
	done
	echo "packed $i kernel modules"
fi

# Minimal command set: init + shell for the console, networking for
# tsps-init, and just enough tools to inspect a running image.
COMMANDS="init gosh ls cat echo ip dhclient mount umount ps kill \
	dmesg cp mkdir rm date printenv hostname ping wget shutdown \
	poweroff insmod lsmod"
CMD_PATHS=""
for cmd in $COMMANDS; do
	if [ -d "$UROOT_SRC/cmds/core/$cmd" ]; then
		CMD_PATHS="$CMD_PATHS ./cmds/core/$cmd"
	else
		echo "note: u-root $UROOT_VERSION has no cmds/core/$cmd; skipping" >&2
	fi
done

IMAGE="$OUT/initramfs-tsps-$ARCH.cpio"
echo "== building initramfs $IMAGE"
# -skip-ldd: everything packed is a static Go binary or data; never
# pull host libraries into a cross-arch image.
# shellcheck disable=SC2086
(cd "$UROOT_SRC" && GOOS=linux GOARCH="$ARCH" "$UROOT_BIN" \
	-build=bb -skip-ldd \
	-uinitcmd="/bin/tsps-init" \
	-defaultsh=gosh \
	-o "$IMAGE" \
	$FILES \
	$CMD_PATHS)

gzip -9 -f -k "$IMAGE"
ls -lh "$IMAGE" "$IMAGE.gz"
echo "done: $IMAGE.gz"
echo "boot it with: deploy/uroot/run-qemu.sh $ARCH"
