# 9. Port NOVA to your device

> **Status: design notes.** NOVA runs daily on our NuttX test display. The steps below are the plan for
> other devices and have **not** been built by us yet. If you build one, please share it in Discussions,
> or send a pull request that adds it under `display/`.

## 9.1 Why it's easier than it looks

- The look and motion live in **header-only C** (`nova_motion.h`, `nova_agent_face.h`, `nova_clock.h`,
  `nova_visual.h`, `nova_dual.h`, `nova_emotion.h`). They use only standard C, and their host tests
  already run on Linux.
- The UI is **LVGL 9**, which runs on Linux (fbdev, DRM/KMS, SDL, Wayland), on ESP32, on STM32, on Zephyr
  and more.
- The PC link is **text over a serial port**, and the Bridge can be pointed at any serial device
  (see 9.4).

## 9.2 A Linux board (Raspberry Pi or similar)

| Part | Suggestion | Note |
|---|---|---|
| Board | Raspberry Pi Zero 2 W, or Pi 4/5 | Zero 2 W has USB OTG (gadget mode), so one cable gives both power and serial |
| Display | 480×272 or 480×320 SPI/DPI panel, or a 5"/7" DSI touch screen | Keep 480×272 for a 1:1 layout, or scale the coordinates |
| Audio | I²S DAC/amp (MAX98357A) + a small speaker, or USB audio | The voice player outputs 16 kHz mono PCM |

Steps:

1. **App skeleton.** Start from LVGL's `lv_port_linux` example at 480×272 (fbdev or DRM display, evdev
   touch).
2. **Move the face.** Copy `display/face/`. In `nuvihome_main.c`, keep `nova_blink()`, the bar builders and
   the `home …` command handlers. Remove the test device's launcher tiles, GPS, `/dev/power` and
   `/dev/tsinject`. Without `/dev/power` the battery indicator simply stays hidden; to keep it, provide a
   line with `bat_pct=`, `ext=` and optionally `chg=` (see `nova_battery.h`).
3. **Replace the shell.** On NuttX the commands arrive as NSH built-ins (`home …`). On Linux, read lines
   from the serial device in a thread and pass them to the same handler as `argc/argv`. The handlers
   already only set pending values under a mutex, and the UI thread applies them.
4. **USB serial gadget.** On a Pi Zero 2 W, enable `dtoverlay=dwc2` and `modules-load=dwc2,g_serial`. The
   PC then sees a COM port. Point the Bridge at it with `device.txt` (9.4).
5. **Audio.** Replace the PCM output in the voice player with ALSA (`snd_pcm_writei` of the decoded 16-bit
   samples). The ADPCM decoder (`nova_voice_codec.h`) and the queue (`nova_dynamic_voice.inc`) stay as they
   are.
6. **Clock.** Linux has real time, but keep accepting `home visual clock` so the Bridge stays compatible.
7. **Service.** Run the app as a systemd service with the video and audio groups, not as root.

## 9.3 A microcontroller display (ESP32-S3 and similar)

1. Use the board's LVGL setup (ESP-IDF + `esp_lvgl_port`) at 480×272.
2. Add the `display/face` headers. Read lines from USB CDC (TinyUSB) and dispatch them to the same
   handlers.
3. RAM is tight: start with 1–2 voice slots instead of 4, or leave audio out at first. The face works
   without it.

## 9.4 Pointing the Bridge at your device

By default the Bridge looks for USB ID `1209:0002`, which is what our test display reports. For your
device, create `%LOCALAPPDATA%\NOVA Bridge\device.txt` with **one** line:

```
COM7
```

or the USB ID of your device:

```
2E8A:000A
```

The Bridge then sends the same commands to it. Start with `home event local idle` and `home metrics …`.
Only those two are needed for a living face. Add the voice and touch commands from
[chapter 8](08-serial-protocol.md) as you go.

## 9.5 A Bridge for Linux or macOS

The Bridge's logic is platform-neutral Go (`*.go`). Only the `*_windows.go` files touch Windows: COM-port
discovery, the tray, PresentMon and the sensors. A port would replace those files. The session-log
tailing and the protocol would work unchanged.

Next: [10. Lessons learned](10-lessons-learned.md)
