# 2. The display device

NOVA's display is deliberately simple. It draws, animates, plays sound and reports touches. All
intelligence lives in the Bridge on the PC.

## 2.1 What a NOVA display needs

| Need | Minimum | Why |
|---|---|---|
| Screen | **480×272** colour (the layout is made for it; other sizes need the coordinates scaled) | Face area 480×199 plus a 73 px bottom bar |
| Graphics | [LVGL 9.x](https://lvgl.io/), with `LV_DRAW_SW_COMPLEX` for rotation and scaling | All shapes are LVGL objects |
| Link to the PC | A **USB serial port** (CDC-ACM) that accepts lines of text | The [protocol](08-serial-protocol.md) is plain text |
| Line length | At least **512 characters** per command line | Speech arrives in 224-byte hex chunks |
| RAM | About 300 KB for the voice queue (4 × 64 KB) plus LVGL | Gapless speech |
| Audio (optional) | Any speaker output that can play 16 kHz mono PCM | NOVA's voice |
| Touch (optional) | A touch panel | Tap-to-stop, menu, reactions |
| CPU | Enough for a 40 ms LVGL frame with a few dozen rounded rectangles | Ours averages 1–5 ms per frame on a 468 MHz ARM11 |

It does **not** need networking, storage, an operating system with processes, or a real-time clock: the
Bridge sends the time.

## 2.2 What we tested on

One device, used daily since 2026-11-29:

| | |
|---|---|
| Device | An old 5" sat-nav (Garmin nüvi 52) given a second life |
| OS | [Apache NuttX](https://nuttx.apache.org/) via the open [nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx) project |
| Screen | 480×272 TFT, resistive touch, small speaker, USB CDC serial (`1209:0002`) |
| PC | Windows 11, built with WSL2 Ubuntu |

Getting NuttX onto that device (building, flashing, recovery) is fully documented by that project, and
we did not change any of it. This repository only adds the NOVA face on top. The exact integration is in
[`display/reference-nuttx/`](../../display/reference-nuttx/) (chapter 3).

## 2.3 Good candidates for your own NOVA

Not tested by us yet. See [chapter 9](09-port-to-your-device.md) for how to port.

| Device | Why it fits |
|---|---|
| **Raspberry Pi Zero 2 W** + a 4.3"–5" DSI/DPI/SPI touch screen + I²S amp | Linux with LVGL's fbdev/DRM driver. USB gadget mode gives one cable for power and serial, just like our device |
| Raspberry Pi 4/5 + official touch display | Plenty of power, connected over USB serial or a USB gadget |
| ESP32-S3 display boards (4.3" 480×272) | LVGL is native there and the boards have USB CDC. Small RAM, so reduce the voice queue |
| Any old Android-era or sat-nav hardware you can run Linux or NuttX on | Recycling is half the fun |

Next: [3. The display software](03-display-software.md)
