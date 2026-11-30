# 2. Hardware and what you need

## The device: Garmin nüvi 52

We used a Garmin nüvi 52, a cheap second-hand 5" sat-nav from around 2013:

| | |
|---|---|
| SoC | MediaTek MT3351, ARM1136 at 468 MHz |
| RAM | 32 MB |
| Screen | 480×272 TFT with a resistive touch panel |
| Audio | Small speaker via the SoC's PCM output |
| USB | Mini-USB: power plus data. NOVA's firmware appears as a COM port and as an SD-card drive |
| Battery | Built-in Li-ion. NOVA runs from USB power, and the battery covers short unplugs |

Why this device: [nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx) already made it run open
firmware. It flashes over plain USB, and Garmin's own corner-hold recovery loader stays in ROM-like boot
blocks that are never written. That makes it very hard to brick.

**Check the hardware ID.** Only HWID **1613** has been tested, by both the port and us. Other nüvi
x2/x4 units (42, 44, 54 …) share Garmin's firmware file but are untested.

## The PC

| Need | We used | Why |
|---|---|---|
| Windows 10/11 x64 | Windows 11 | The Bridge, PresentMon and the sensor helper are Windows programs |
| WSL2 with Ubuntu, or a separate Linux machine | WSL2 Ubuntu | Building NuttX and running the USB flasher |
| [usbipd-win](https://github.com/dorssel/usbipd-win) | 4.x | Hands the Garmin's USB loader and boot monitor over to WSL |
| An NVIDIA GPU (optional) | RTX 4060 | `nvidia-smi` temps, and fast Danish Chatterbox speech. CPU-only works with Kokoro or Plapre |
| VS Code with Claude Code and/or Codex (optional) | | What NOVA's agent faces follow |

## Cables and space

- A **data-capable** Mini-USB cable. Many sat-nav cables are charge-only. If Windows does not see a
  device, try another cable first.
- About 8 GB of disk for the optional voice models, and about 2 GB for the NuttX tree.

## Risks, honestly

- Flashing replaces the Garmin "System Software" region (`0x0e`). The unit stops being a sat-nav until
  you flash Garmin's firmware back, which the port's tools can do.
- The flasher refuses every region except `0x0e`. The boot blocks, the calibration and the device ID are
  never written.
- During development we flashed many times and never bricked the unit. The worst case was
  "stuck in loader mode", and unplugging, holding power for 15 s and replugging always fixed it.
- Old Li-ion cells can be swollen. Open the unit and look if the case bulges.

Next: [3. Build host](03-build-host.md)
