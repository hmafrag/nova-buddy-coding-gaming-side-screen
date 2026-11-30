# 4. Build the NOVA firmware

Prerequisite: the plain port builds (chapter 3).

## 4.1 Built-in voice clips

The firmware has 33 short phrases it can say without the PC, such as "Claude has finished the task." The
audio is not in this repository. Make your own, or build silent placeholders:

```sh
python3 tools/make_voice_clips.py --list        # names + suggested English/Danish sentences
```

Make one WAV per name (`en_claude_success.wav`, `da_claude_success.wav` …) with any TTS voice you are
allowed to use. We used the same local Kokoro "Heart" voice as the Bridge. Use 16-bit mono, ideally
16 kHz, at most 8 seconds. Put them all in one folder. Missing files become 0.1 s of silence. If you have
no clips yet, use `--silent-clips` below. The PC voice works either way.

## 4.2 Install the sources

```sh
git clone <this repository> ~/NOVA/nova-buddy
~/NOVA/nova-buddy/tools/install_firmware.sh ~/NOVA/nuvi52-nuttx --clips ~/clips      # or --silent-clips
```

The script:

1. Applies `firmware/patches/nuttx-mt3351-power-telemetry.patch`. It adds `current_ma`/`sense_mv` to
   `/dev/power` and changes nothing else in the kernel.
2. Copies `firmware/nuvihome/*` over `nuttx-apps/examples/nuvihome/`. The old `.c` files are backed up
   first.
3. Generates `nova_voice_clips.h`.
4. Configures `nuvi52:usbdrive` (if not configured yet), plus `CONFIG_LINE_MAX=512` and
   `CONFIG_LV_FONT_MONTSERRAT_12=y`.

`CONFIG_LINE_MAX=512` is needed because the Bridge streams speech in 224-byte chunks per shell line.
Hex-encoded, that is 448 characters plus the command, which is longer than NSH's default allows. The full resulting config is in
`firmware/config/nova-full.defconfig` for comparison.

## 4.3 Build

```sh
cd ~/NOVA/nuvi52-nuttx/nuttxspace/nuttx
make -j$(nproc)
arm-none-eabi-objcopy -O binary nuttx ../../backup/nova-mybuild.bin
sha256sum ../../backup/nova-mybuild.bin
```

This builds a **RAM image**, which you can start without flashing (chapter 5). Ours is about 2.0 MB with
real clips and 1.5 MB with silent ones. The only warnings come from upstream code (a `-Wshadow` in the USB
driver and the FAT `NAME_MAX` note).

**Always check the timestamp, size and SHA-256 of the `.bin` before you upload it.** If `make` failed, the
old `nuttx` binary is still there, and `objcopy` will happily convert it. We made this a hard rule after
nearly testing a stale image.

## 4.4 Permanent image

The flashed image is the port's **boot monitor with your NuttX inside it**:

```sh
cd ~/NOVA/nuvi52-nuttx
cp backup/nova-mybuild.bin nuttxspace/nuttx/nuttx.bin
make -C baremetal/usbdebug OS=../../nuttxspace/nuttx/nuttx.bin
cp baremetal/usbdebug/usbdebug.bin backup/nova-permanent-mybuild.bin
python3 tools/flash_region.py full backup/nova-permanent-mybuild.bin   # dry run: checks only, writes nothing
```

The NuttX image sits at offset `+0x7758` inside the permanent image. You can verify that with `cmp` if you
want to be sure which RAM build went in.

## 4.5 Host tests

The pure-logic headers have small host tests (springs, reactions, confetti tables, the calendar and clock
text, agent face styles, the voice queue):

```sh
cd firmware/nuvihome/test
for t in test_motion test_clock test_agent_face test_dynq; do gcc -O1 -Wall -o /tmp/$t $t.c -lm && /tmp/$t; done
```

All four print `PASS`. `test_clock` compares the calendar code with `gmtime()` over 60 years.

## 4.6 Making your own Danish (or other) letters

LVGL's built-in Montserrat fonts are ASCII plus `°` only. `tools/mkfont_lvgl.py` generates an LVGL
`fmt_txt` 4-bpp font from the Montserrat TTF in the LVGL tree, with extra characters. We used it for
æøåÆØÅ at 14 and 16 px:

```sh
TTF=~/NOVA/nuvi52-nuttx/nuttxspace/apps/graphics/lvgl/lvgl/scripts/built_in_font/Montserrat-Medium.ttf
python3 tools/mkfont_lvgl.py $TTF 16 nova_font_da16 firmware/nuvihome/nova_font_da16.inc
```

To add other letters, edit the `extra` list at the top of the script.

Next: [5. RAM test, flash and recovery](05-ram-test-and-flash.md)
