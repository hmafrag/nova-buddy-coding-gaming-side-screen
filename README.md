# Nova Buddy – Coding and Gaming Side Screen

**A physical desk companion for AI coding agents.** NOVA is a small face on an old Garmin nüvi 52 sat-nav.
It shows what Claude Code and Codex are doing in VS Code, reads their results aloud with a local voice, and
shows your hardware, quota and game FPS. When nothing is happening, it turns into a clock with the weather.

Everything runs locally. There is no cloud AI, no account and no paid voice service, and the device
never sees your prompts or code.

<p align="center">
  <img src="docs/images/idle-clock-weather.png" width="480" alt="NOVA idle: face with clock, Danish date and weather">
</p>

| Claude is thinking | Codex is coding |
|---|---|
| <img src="docs/images/claude-thinking.png" width="400" alt="Amber Claude face with thinking dots and the quota bar"> | <img src="docs/images/codex-coding.png" width="400" alt="Green square Codex face with the quota bar"> |
| **Gaming / Arena mode** | **Success: jump, confetti and an OK hand** |
| <img src="docs/images/gaming-arena.png" width="400" alt="Calm gaming face with CPU, GPU, RAM and FPS bar"> | <img src="docs/images/reaction-success-ok.png" width="400" alt="Happy face with confetti and an OK hand gesture"> |
| **Love reaction** | **Touch menu** |
| <img src="docs/images/reaction-love.png" width="400" alt="Heart eyes with floating hearts"> | <img src="docs/images/touch-menu.png" width="400" alt="Interaction menu: Love, Joke, Dance, Celebrate, Talk, Gaming, Coding, Relax, Surprise"> |

*Real screenshots taken from the device's framebuffer with the firmware's `snap` command, at 480×272.
CPU, GPU and quota numbers are demo values. Clock and weather are live.*

## What it does

- **Four faces that morph into each other.** Idle follows the theme and mood, Claude is amber and round,
  Codex is green and square, and Gaming is calm and focused. Shapes move on damped springs, not linear
  tweens.
- **It follows your agents.** Thinking, coding, running, waiting for input, success and error come from the
  Claude Code and Codex session logs. Only coarse state and public assistant text are read, never prompts
  or tool output.
- **It talks.** Finished answers are read aloud with a local Kokoro "Heart" voice in English and a local
  Chatterbox model in Danish. **Tap the screen while NOVA speaks** to stop the whole message.
- **It reacts.** It jumps on success, shakes on errors, winces when FPS drops, shows heart eyes, dances,
  and makes hand gestures (stop, wait, no, OK).
- **Bottom bar for each mode.** Coding mode shows the Claude and Codex 5-hour and weekly quota with reset
  timers. Gaming mode shows CPU, GPU, RAM and FPS. Idle shows the clock, the date and the weather from
  Open-Meteo (free, no key).
- **Arena mode for games.** FPS is measured with PresentMon, and the device itself detects FPS drops.
  A sweat drop appears when the GPU runs hot, and wins get confetti.
- **Touch menu** with Love, Joke, Dance, Celebrate, Talk, mode switching and quick settings.

## How it fits together

```mermaid
flowchart LR
  subgraph PC["Windows PC"]
    VS["VS Code<br/>Claude Code / Codex"] -- session logs (read-only) --> BR
    WR["NOVA-Claude-Wrapper<br/>(claudeProcessWrapper)"] -- quota % only --> BR
    PM["PresentMon<br/>(FPS)"] --> BR
    SE["NOVA Sensor<br/>(CPU/GPU temps)"] --> BR
    TTS["Local voice<br/>Kokoro Heart · Chatterbox DA"] <--> BR
    BR["NOVA Bridge (Go)"]
  end
  BR -- "USB CDC serial<br/>text commands + ADPCM audio" --> DEV
  subgraph DEV["Garmin nüvi 52 (NuttX + LVGL)"]
    FACE["NOVA face, bars,<br/>voice queue, touch"]
  end
  DEV -- "touch events (tap-to-stop, menu)" --> BR
```

The device runs **[Apache NuttX](https://nuttx.apache.org/)**, a small POSIX RTOS (not Linux), on the
nüvi 52's MediaTek MT3351 ARM CPU. You build it on **Linux**: native Linux, or WSL2 on Windows as we did.
The NuttX port for this sat-nav is the excellent
**[nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx)** project. NOVA is a set of firmware sources on
top of that port, plus a Windows companion program.

## The guide

Start at chapter 1. Each chapter says what has been verified on real hardware and what has not.

| # | Chapter | |
|---|---|---|
| 1 | [Overview and architecture](docs/guide/01-overview.md) | Components, data flow, privacy model |
| 2 | [Hardware and what you need](docs/guide/02-hardware.md) | nüvi 52, PC, cables, risks |
| 3 | [Build host: Linux / WSL2](docs/guide/03-build-host.md) | Toolchain, USB passthrough, the NuttX port |
| 4 | [Build the NOVA firmware](docs/guide/04-firmware.md) | Install sources, voice clips, build, images |
| 5 | [RAM test, flash and recovery](docs/guide/05-ram-test-and-flash.md) | The safe path to a permanent install |
| 6 | [The Windows Bridge](docs/guide/06-bridge.md) | Build, install, autostart, sensors, FPS |
| 7 | [Connecting VS Code, Claude Code and Codex](docs/guide/07-vscode-agents.md) | How the face follows your agents |
| 8 | [Voice](docs/guide/08-voice.md) | Local TTS, Danish, tap-to-stop, built-in clips |
| 9 | [Faces, motion and the idle clock](docs/guide/09-faces-and-motion.md) | Springs, reactions, Arena, fonts |
| 10 | [Serial protocol reference](docs/guide/10-serial-protocol.md) | Every `home …` command |
| 11 | [Lessons learned](docs/guide/11-lessons-learned.md) | What went wrong, and the fixes |
| 12 | [Porting NOVA to a Linux board](docs/guide/12-porting-to-linux.md) | Raspberry Pi or similar (design notes, untested) |

## Repository layout

```
firmware/nuvihome/   NOVA firmware sources (drop-in for nuttx-apps examples/nuvihome) + host tests
firmware/patches/    small kernel patch (battery telemetry) and the nuvihome_main.c diff for review
firmware/config/     the full NuttX defconfig we build with
bridge/              Windows Bridge (Go): bridge/, Claude wrapper, Claude statusline adapter, update publisher
sensor/              optional CPU/GPU temperature helper built on LibreHardwareMonitorLib
tools/               install_firmware.sh, make_voice_clips.py, mkfont_lvgl.py, windows/ (RAM test, flash)
config/              weather.example.json (copy to %LOCALAPPDATA%\NOVA Bridge\weather.json)
voicelab/            local English voice setup (Kokoro "Heart") and Danish voice selection files
docs/guide/          the guide
docs/images/         screenshots from the device
```

## Status

- Tested on **one** nüvi 52 (hardware ID 1613) with Windows 11 and WSL2 Ubuntu. Firmware v1.0 has run
  from flash since 2026-11-29.
- Verified: a clean checkout of the port plus this repository builds with exactly our NuttX configuration.
  The only thing you add yourself is the built-in voice clips, which are not distributed.
- The Bridge is Windows-only: it uses PresentMon, Win32 APIs and Windows paths. The
  firmware protocol is plain text over USB serial, so a Linux or macOS Bridge is possible but not written.
- Flashing replaces the Garmin software on the unit. Garmin's recovery loader is never touched, and the
  original firmware can be flashed back. **Use at your own risk.**

## Credits and licences

- **[nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx)**: the NuttX port, boot monitor, flasher and
  hardware research NOVA is built on (Apache-2.0).
- [Apache NuttX](https://nuttx.apache.org/) (Apache-2.0) and [LVGL](https://lvgl.io/) (MIT).
- Montserrat font (SIL OFL 1.1). The Danish glyph subsets in `nova_font_da*.inc` are generated from LVGL's
  copy of it.
- Voices, all run locally: Kokoro-82M / af_heart (Apache-2.0), CoRal roest-v3-chatterbox (OpenRAIL; base
  Chatterbox MIT), Plapre by syv.ai (CC BY 4.0). Model weights are **not** included. See
  [bridge/bridge/VOICE-CREDITS.txt](bridge/bridge/VOICE-CREDITS.txt).
- [PresentMon](https://github.com/GameTechDev/PresentMon) (MIT), downloaded separately.
  [Open-Meteo](https://open-meteo.com/) weather (CC BY 4.0 data).

NOVA's own code is under the Apache License 2.0 ([LICENSE](LICENSE)), the same as NuttX and the port.

Not affiliated with or endorsed by Garmin, MediaTek, Anthropic, OpenAI or Microsoft. "Garmin" and "nüvi"
are trademarks of Garmin Ltd. This repository contains no Garmin or MediaTek code or firmware.
