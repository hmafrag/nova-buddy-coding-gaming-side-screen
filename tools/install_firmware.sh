#!/usr/bin/env bash
# Install the NOVA firmware sources into a nuvi52-nuttx tree and configure it.
#
#   tools/install_firmware.sh ~/NOVA/nuvi52-nuttx [--clips DIR | --silent-clips]
#
# The nuvi52-nuttx tree must already be set up per its own README (nuttxspace/ with
# the port's patch series applied). Nothing is flashed or uploaded by this script.
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
tree="${1:?usage: install_firmware.sh NUVI52_NUTTX_DIR [--clips DIR | --silent-clips]}"
shift
clips_mode="${1:-}"; clips_dir="${2:-}"
nuttx="$tree/nuttxspace/nuttx"; app="$tree/nuttxspace/apps/examples/nuvihome"
[ -d "$app" ] && [ -d "$nuttx/arch/arm/src/mt3351" ] || { echo "not a prepared nuvi52-nuttx tree: $tree" >&2; exit 1; }

# 1. Kernel: battery current/sense telemetry in /dev/power (used by the hardware bar).
if git -C "$nuttx" apply --check "$here/firmware/patches/nuttx-mt3351-power-telemetry.patch" 2>/dev/null; then
  git -C "$nuttx" apply "$here/firmware/patches/nuttx-mt3351-power-telemetry.patch"; echo "kernel patch applied"
else
  echo "kernel patch already applied or does not fit (check manually)"
fi

# 2. App: the NOVA launcher face (replaces examples/nuvihome/nuvihome_main.c, adds nova_*).
backup="$app/.before-nova-$(date +%Y%m%d-%H%M%S)"; mkdir -p "$backup"; cp "$app"/*.c "$backup"/
cp "$here"/firmware/nuvihome/*.c "$here"/firmware/nuvihome/*.h "$here"/firmware/nuvihome/*.inc "$app"/
echo "nuvihome sources installed (previous .c files saved in $backup)"

# 3. Built-in voice clips (not distributed; see tools/make_voice_clips.py).
if [ "$clips_mode" = "--clips" ]; then
  python3 "$here/tools/make_voice_clips.py" --wav-dir "$clips_dir" -o "$app/nova_voice_clips.h"
elif [ "$clips_mode" = "--silent-clips" ] || [ ! -f "$app/nova_voice_clips.h" ]; then
  python3 "$here/tools/make_voice_clips.py" --silent -o "$app/nova_voice_clips.h"
fi

# 4. Configuration: the port's usbdrive config plus NOVA's two options.
cd "$nuttx"
if [ ! -f .config ]; then ./tools/configure.sh -l nuvi52:usbdrive; fi
kconfig-tweak --file .config --set-val CONFIG_LINE_MAX 512      # 224-byte voice chunks on the console
kconfig-tweak --file .config --enable CONFIG_LV_FONT_MONTSERRAT_12
make olddefconfig >/dev/null
echo "configured. Build with: cd $nuttx && make -j\$(nproc) && arm-none-eabi-objcopy -O binary nuttx nuttx.bin"
