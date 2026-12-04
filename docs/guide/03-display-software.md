# 3. The display software

`display/face/` is the whole NOVA face in C on top of LVGL. Most of it is portable header code. One file
ties it to an app and a shell.

| File | What | Portable? |
|---|---|---|
| `nova_motion.h` | Spring physics, reactions, hand gestures, hearts, confetti, FPS-drop detector | Yes (pure C) |
| `nova_agent_face.h` | Face styles: Claude, Codex, Gaming | Yes |
| `nova_clock.h` | Calendar, Danish/English names, uptime clock, weather parsing | Yes |
| `nova_visual.h`, `nova_dual.h`, `nova_emotion.h`, `nova_touch.h`, `nova_voice_codec.h` | Protocol parsing, themes, moods, touch mailbox, ADPCM decoder | Yes |
| `nova_font_da14.inc`, `nova_font_da16.inc` | Montserrat with æøå for LVGL | Yes (LVGL) |
| `nova_codestats.h`, `nova_tokens.h`, `nova_gamepanel.h`, `nova_idlepanel.h` | Parsing and text for the coding stats, token meter, gaming panel and idle summary | Yes |
| `nova_battery.h` | Parses `/dev/power`; segments, colours and charging animation of the battery indicator | Yes |
| `nova_visual_ui.inc`, `nova_touch_ui.inc`, `nova_battery_ui.inc` | LVGL objects for bars, buttons, the settings page and the battery indicator | LVGL |
| `nova_codestats_ui.inc`, `nova_tokens_ui.inc`, `nova_gamepanel_ui.inc`, `nova_idlepanel_ui.inc` | The half-and-half layout, pixel style and the right-hand panels | LVGL |
| `nova_native_voice.inc`, `nova_dynamic_voice.inc` | Built-in clips player, 4 × 64 KB streamed-speech queue | Needs a PCM output |
| `nuvihome_main.c` | The app: face drawing (`nova_blink()`, 40 ms), state machine, bottom bars, `home …` shell commands | Tied to our test device |

`nuvihome_main.c` is the launcher of the NuttX port our test device runs, with NOVA added. Porting NOVA
mostly means replacing that file's device-specific parts (chapter 9).

## 3.1 Built-in voice clips

The display has 33 short phrases it can say without the PC, such as "Claude has finished the task." The
audio is not in this repository. Make your own, or build silent placeholders:

```sh
python3 tools/make_voice_clips.py --list                        # names + suggested English/Danish sentences
python3 tools/make_voice_clips.py --wav-dir my-clips/ -o display/face/nova_voice_clips.h
python3 tools/make_voice_clips.py --silent -o display/face/nova_voice_clips.h
```

Make one WAV per name (`en_claude_success.wav`, `da_claude_success.wav` …) with any TTS voice you are
allowed to use. We used the same local Kokoro "Heart" voice as the Bridge. Use 16-bit mono, ideally
16 kHz, at most 8 s. Missing files become 0.1 s of silence. The PC voice works either way.

## 3.2 Host tests

The pure-logic headers have host tests (springs, reactions, confetti tables, the calendar and clock text,
agent face styles, the voice queue). They run on any PC with gcc:

```sh
cd display/face/test
for t in test_motion test_clock test_agent_face test_dynq; do gcc -O1 -Wall -o /tmp/$t $t.c -lm && /tmp/$t; done
```

All four print `PASS`. `test_clock` compares the calendar code with `gmtime()` over 60 years.

## 3.3 Our reference build (NuttX test device)

For reproducibility, `display/reference-nuttx/` is exactly how we built NOVA for our test display. It
assumes a working [nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx) tree. Setting that up,
flashing and recovery belong to that project.

```sh
display/reference-nuttx/install.sh ~/NOVA/nuvi52-nuttx --silent-clips     # or --clips my-clips/
cd ~/NOVA/nuvi52-nuttx/nuttxspace/nuttx && make -j$(nproc)
```

The script does four things:

1. It applies one kernel patch to the power driver. The patch switches the battery charger on, with the
   original firmware's limits; without it the battery does not charge. It also adds battery current
   and charger state to `/dev/power`. A tree with the older telemetry-only patch is upgraded.
2. It copies `display/face/*` into the app, after backing up the old files.
3. It generates the voice clips header.
4. It sets the two options NOVA needs:
   - `CONFIG_LINE_MAX=512`, because a hex speech chunk is 448 characters plus the command.
   - `CONFIG_LV_FONT_MONTSERRAT_12`.

`nova-full.defconfig` is the complete configuration for comparison. We verified that a clean tree plus
this script builds with exactly that configuration.

**Rule we kept:** check the build output's timestamp, size and SHA-256 before loading it onto a device.
A failed `make` leaves the old binary behind, and it is easy to test the wrong image.

## 3.4 Your own letters

LVGL's built-in Montserrat fonts are ASCII plus `°` only. `tools/mkfont_lvgl.py` generates an LVGL
`fmt_txt` 4-bpp font from the Montserrat TTF shipped with LVGL (`lvgl/scripts/built_in_font/`), with
extra characters. We used it for æøåÆØÅ:

```sh
python3 tools/mkfont_lvgl.py path/to/Montserrat-Medium.ttf 16 nova_font_da16 display/face/nova_font_da16.inc
```

To add other letters, edit the `extra` list at the top of the script.

## 3.5 Screenshots

The README images were taken with the test device's `snap` shell command (RLE + base64 rows over serial).
`tools/Nova-Snap.ps1` captures one on Windows (exit the Bridge first). On another device, use whatever
screenshot method it has, such as LVGL's `lv_snapshot`.

Next: [4. The Windows Bridge](04-bridge.md)
