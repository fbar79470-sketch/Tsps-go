#!/bin/sh
# Boot the osrs-go-server u-root image in QEMU. See README.md in this
# directory. Build the image first: deploy/uroot/build.sh [arch]
#
# Usage:
#   deploy/uroot/run-qemu.sh [amd64|arm64]
#
# Environment:
#   KERNEL       Kernel image (default: /boot/vmlinuz-$(uname -r)
#                for amd64; required for arm64, e.g. a distro
#                vmlinuz or a kernel built from u-root's configs/)
#   MEMORY       Guest RAM (default: 2048; the definitions + cache
#                want 2G+, 4G is comfortable)
#   CPUS         Guest CPUs (default: 2)
#   PERSIST_IMG  Optional raw ext4 disk image for saves/cache/keys;
#                created (PERSIST_SIZE, default 2G) if missing.
#                Without it, state is RAM-only.
#   APPEND       Extra kernel command line (osrs.* options, see
#                README.md; e.g. APPEND="osrs.no_cache=1")
#   QEMU         QEMU binary override
#   MODE         runner (default) or builder image
#   GATEWAY_HOST_PORT / GAME_HOST_PORT / ADMIN_HOST_PORT /
#   SSH_HOST_PORT
#                Host-side forward ports (defaults
#                43594/43596/49600/2222; override when taken)
#
# Networking is QEMU user-mode with host forwards:
#   host 43594 -> guest gateway (RuneLite JS5+login+game)
#   host 43596 -> guest game WebSocket/HTTP (jav_config, browser)
#   host 49600 -> guest WorldAdmin
#   host 2222  -> guest SSH (password on the console)
set -eu

ARCH="${1:-amd64}"
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
OUT="${OUT:-$SCRIPT_DIR/out}"
if [ "${MODE:-runner}" = builder ]; then
	IMAGE="$OUT/initramfs-osrs-builder-$ARCH.cpio.gz"
else
	IMAGE="$OUT/initramfs-osrs-$ARCH.cpio.gz"
fi
MEMORY="${MEMORY:-2048}"
CPUS="${CPUS:-2}"

if [ ! -f "$IMAGE" ]; then
	echo "no image at $IMAGE; run deploy/uroot/build.sh $ARCH ${MODE:-runner} first" >&2
	exit 1
fi

case "$ARCH" in
amd64)
	QEMU="${QEMU:-qemu-system-x86_64}"
	KERNEL="${KERNEL:-/boot/vmlinuz-$(uname -r)}"
	CONSOLE="ttyS0"
	MACHINE=""
	;;
arm64)
	QEMU="${QEMU:-qemu-system-aarch64}"
	KERNEL="${KERNEL:-}"
	CONSOLE="ttyAMA0"
	MACHINE="-machine virt -cpu cortex-a72"
	;;
*)
	echo "usage: $0 [amd64|arm64]" >&2
	exit 2
	;;
esac

if ! command -v "$QEMU" >/dev/null 2>&1; then
	echo "$QEMU not found; install QEMU (e.g. apt install qemu-system-x86 qemu-system-arm)" >&2
	exit 1
fi
if [ -z "$KERNEL" ] || [ ! -f "$KERNEL" ]; then
	echo "kernel not found: ${KERNEL:-<unset>}" >&2
	echo "Set KERNEL to a Linux kernel image for $ARCH with initramfs," >&2
	echo "serial console, and NIC/block drivers (built-in or packed via" >&2
	echo "KERNEL_MODULES at build time). Distro kernels work:" >&2
	echo "  apt install linux-image-generic   # amd64: /boot/vmlinuz-*" >&2
	echo "  apt install linux-image-arm64     # arm64 (on arm64 hosts)" >&2
	exit 1
fi

DISK=""
if [ -n "${PERSIST_IMG:-}" ]; then
	if [ ! -f "$PERSIST_IMG" ]; then
		echo "creating persist disk $PERSIST_IMG (${PERSIST_SIZE:-2G}, ext4)"
		truncate -s "${PERSIST_SIZE:-2G}" "$PERSIST_IMG"
		mkfs.ext4 -q -F "$PERSIST_IMG"
	fi
	DISK="-drive file=$PERSIST_IMG,format=raw,if=virtio"
fi

echo "booting $IMAGE"
echo "  kernel: $KERNEL"
echo "  forwards: gateway ${GATEWAY_HOST_PORT:-43594}, game ${GAME_HOST_PORT:-43596}, WorldAdmin ${ADMIN_HOST_PORT:-49600}, ssh ${SSH_HOST_PORT:-2222}"
# shellcheck disable=SC2086
exec "$QEMU" $MACHINE \
	-kernel "$KERNEL" \
	-initrd "$IMAGE" \
	-append "console=$CONSOLE panic=-1 ${APPEND:-}" \
	-m "$MEMORY" -smp "$CPUS" \
	-nographic \
	-netdev user,id=net0,hostfwd=tcp::${GATEWAY_HOST_PORT:-43594}-:43594,hostfwd=tcp::${GAME_HOST_PORT:-43596}-:43596,hostfwd=tcp::${ADMIN_HOST_PORT:-49600}-:49600,hostfwd=tcp::${SSH_HOST_PORT:-2222}-:22 \
	-device virtio-net-pci,netdev=net0 \
	$DISK
