# 12. Porting NOVA to a Linux board

> **Status: design notes, not built or tested.** Everything above this chapter runs on real hardware. This
> chapter is the plan for running NOVA on a small Linux computer (Raspberry Pi, Radxa, Orange Pi …) with a
> display. If you build it, please share what changed.

## Why it's easier than it looks

NOVA was written so that the face logic has almost no NuttX-specific code:

- The look and motion are in **header-only C** (`nova_motion.h`, `nova_agent_face.h`, `nova_clock.h`,
  `nova_visual.h`, `nova_dual.h`, `nova_emotion.h`). They use only `<stdint.h>`-style C and have host
  tests that already run on Linux.
- The UI uses **LVGL 9.2**, which runs on Linux via `/dev/fb0` (fbdev), DRM/KMS, SDL or Wayland.
- The PC link is **text over a serial port**. A Linux board can offer exactly the same thing.

## Suggested hardware

| Part | Suggestion | Note |
|---|---|---|
| Board | Raspberry Pi Zero 2 W or Pi 4/5 | Zero 2 W has USB OTG (gadget mode), so one cable gives power and serial like the nüvi |
| Display | 480×272 or 480×320 SPI/DPI panel, or the official 5"/7" DSI touch screen | Keep 480×272 for a 1:1 layout, or scale the coordinates |
| Audio | I²S DAC/amp (MAX98357A) + small speaker, or USB audio | The firmware's player outputs 16 kHz mono PCM |

## Plan

1. **App skeleton.** Start from LVGL's `lv_port_linux` example and set the resolution to 480×272. Use the
   fbdev or DRM display driver and the evdev touch driver.
2. **Move the face code.** Copy `nuvihome_main.c` and the `nova_*` files. Remove the port-specific parts:
   the launcher tiles, GPS, `/dev/power`, `mt3351` audio and `/dev/tsinject`. Keep `nova_blink()`, the bar
   builders and the command handlers.
3. **Replace the shell.** On NuttX the commands arrive as NSH built-ins (`home …`). On Linux, read lines
   from the serial device in a thread and pass them to the same handler with `argc/argv`. The handlers
   already only set pending values under a mutex, and the UI thread applies them.
4. **USB serial gadget.** On a Pi Zero 2 W, enable `dtoverlay=dwc2` and `modules-load=dwc2,g_serial`. The
   PC then sees a CDC-ACM COM port. Change the Bridge's port discovery (`VID_1209&PID_0002` in
   `bridge/bridge/main.go`) to also match your gadget's VID/PID (Linux `g_serial`: `0525:a4a7`), or set
   the gadget to `1209:0002` through configfs (`libcomposite`). Use your own VID/PID if you publish it.
5. **Audio.** Replace the mt3351 PCM output in the voice player with ALSA (`snd_pcm_writei` of the decoded
   16-bit samples). The ADPCM decoder (`nova_voice_codec.h`) and the queue (`nova_dynamic_voice.inc`) stay
   as they are.
6. **Clock.** Linux has real time: you can drop the uptime clock and use `clock_gettime()`, but keep
   accepting `home visual clock` so the Bridge stays compatible.
7. **Service.** Run it as a systemd service with the display and audio groups, not as root.

## Alternative: the Bridge on the board itself

A Pi could also run the Bridge's job itself (weather, a clock, even agent state over the network). But
the session logs, PresentMon FPS and GPU sensors live on the PC. Keeping a thin device and a PC-side
Bridge is why the protocol exists. A Linux or macOS port of the Bridge would mostly mean replacing the
`*_windows.go` files: COM-port discovery, tray, PresentMon and sensors.

Back to the [README](../../README.md)
