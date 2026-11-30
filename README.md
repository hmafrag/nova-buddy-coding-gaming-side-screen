# Nova Buddy – Coding and Gaming Side Screen

**A small side screen with a face for your PC.** NOVA shows what Claude Code and Codex are doing in VS Code,
reads their results aloud with a local voice, and shows your quota, hardware and game FPS. When nothing is
happening, it turns into a clock with the weather.

Everything runs locally. There is no cloud AI, no account and no paid voice service, and the screen never
sees your prompts or code.

<p align="center">
  <img src="docs/images/nova-demo.gif" width="480" alt="NOVA morphing from the idle clock to Claude thinking, Codex coding and gaming mode, then a victory jump with confetti">
</p>

<p align="center">
  <a href="https://github.com/hmafrag/nova-buddy-coding-gaming-side-screen/releases/latest"><img src="https://img.shields.io/github/v/release/hmafrag/nova-buddy-coding-gaming-side-screen?label=download" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0">
  <img src="https://img.shields.io/badge/runs-100%25%20locally-2ea44f" alt="Runs 100% locally">
  <img src="https://img.shields.io/badge/UI-LVGL%209-orange" alt="LVGL 9">
</p>

| Idle: clock, date and weather | Claude is thinking |
|---|---|
| <img src="docs/images/idle-clock-weather.png" width="400" alt="NOVA idle: face with clock, Danish date and weather"> | <img src="docs/images/claude-thinking.png" width="400" alt="Amber Claude face with thinking dots and the quota bar"> |
| **Codex is coding** | **Gaming / Arena mode** |
| <img src="docs/images/codex-coding.png" width="400" alt="Green square Codex face with the quota bar"> | <img src="docs/images/gaming-arena.png" width="400" alt="Calm gaming face with CPU, GPU, RAM and FPS bar"> |
| **Success: jump, confetti and an OK hand** | **Love reaction** |
| <img src="docs/images/reaction-success-ok.png" width="400" alt="Happy face with confetti and an OK hand gesture"> | <img src="docs/images/reaction-love.png" width="400" alt="Heart eyes with floating hearts"> |

<details><summary>Touch menu</summary>

<img src="docs/images/touch-menu.png" width="400" alt="Interaction menu: Love, Joke, Dance, Celebrate, Talk, Gaming, Coding, Relax, Surprise">
</details>

*Real 480×272 captures from our test display. The GIF was assembled from frames captured on the device.
CPU, GPU and quota numbers are demo values; the clock and weather are live.*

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
- **Arena mode for games.** FPS is measured with PresentMon, and the display itself detects FPS drops.
  A sweat drop appears when the GPU runs hot, and wins get confetti.
- **Touch menu** with Love, Joke, Dance, Celebrate, Talk, mode switching and quick settings.

## How it fits together

NOVA has two halves. The **Bridge** runs on your Windows PC and does all the thinking. The **display**
is any small screen that can run [LVGL](https://lvgl.io/) and talk over a USB serial port. It only draws,
animates, plays audio and reports touches.

```mermaid
flowchart LR
  subgraph PC["Windows PC"]
    VS["VS Code<br/>Claude Code / Codex"] -- session logs (read-only) --> BR
    WR["NOVA-Claude-Wrapper"] -- quota % only --> BR
    PM["PresentMon (FPS)"] --> BR
    SE["CPU/GPU sensors"] --> BR
    TTS["Local voice<br/>Kokoro · Chatterbox"] <--> BR
    BR["NOVA Bridge (Go)"]
  end
  BR -- "USB serial: text commands<br/>+ ADPCM audio" --> DEV
  subgraph DEV["NOVA display (LVGL, 480×272)"]
    FACE["face · bars · voice queue · touch"]
  end
  DEV -- "touch events" --> BR
```

The link between them is a [plain-text protocol](docs/guide/08-serial-protocol.md). Any device that
speaks it can be a NOVA display.

### Tested hardware

We developed and tested NOVA on one display: an **old 5" sat-nav running
[Apache NuttX](https://nuttx.apache.org/) + LVGL** via the open
[nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx) project (a Garmin nüvi 52, 480×272, touch,
speaker). Preparing and flashing that device is that project's job and is not covered here. Our NOVA
face code for it is in [`display/`](display/).

**Other devices are welcome.** A Raspberry Pi or another Linux board with a small touch screen, or an
ESP32-S3 display board, can run the same face. See
[9. Port NOVA to your device](docs/guide/09-port-to-your-device.md). Please share your build in
Discussions.

## The guide

| # | Chapter | |
|---|---|---|
| 1 | [Overview and architecture](docs/guide/01-overview.md) | Components, data flow, privacy model |
| 2 | [The display device](docs/guide/02-display-device.md) | What a NOVA display needs, and what we tested |
| 3 | [The display software](docs/guide/03-display-software.md) | Face code, building, voice clips, fonts, tests |
| 4 | [The Windows Bridge](docs/guide/04-bridge.md) | Build, install, autostart, choosing the device, sensors, FPS |
| 5 | [Connecting VS Code, Claude Code and Codex](docs/guide/05-vscode-agents.md) | How the face follows your agents |
| 6 | [Voice](docs/guide/06-voice.md) | Local TTS, Danish, tap-to-stop, built-in clips |
| 7 | [Faces, motion and the idle clock](docs/guide/07-faces-and-motion.md) | Springs, reactions, Arena, fonts |
| 8 | [Serial protocol reference](docs/guide/08-serial-protocol.md) | The contract every NOVA display implements |
| 9 | [Port NOVA to your device](docs/guide/09-port-to-your-device.md) | Linux boards and others (design notes) |
| 10 | [Lessons learned](docs/guide/10-lessons-learned.md) | What went wrong, and the fixes |

## Repository layout

```
display/face/             the NOVA face: LVGL C sources (springs, faces, bars, clock, voice, touch) + host tests
display/reference-nuttx/  how we integrated it into our NuttX test device (install script, config, one patch)
bridge/                   Windows Bridge (Go), Claude wrapper and status-line adapter, update publisher
sensor/                   optional CPU/GPU temperature helper built on LibreHardwareMonitorLib
voicelab/                 local English voice setup (Kokoro "Heart") and Danish voice selection files
tools/                    make_voice_clips.py, mkfont_lvgl.py, Nova-Snap.ps1 (screenshots)
config/                   weather.example.json
docs/                     the guide and screenshots
```

## Status

- **Verified on hardware:** everything in the screenshots, on our NuttX test display with Windows 11. It
  has been in daily use since 2026-11-29.
- **Verified in the build:** the Bridge's Go tests and the face's host tests pass. A clean NuttX tree plus
  `display/` builds with exactly our configuration.
- **Not yet done:** displays other than ours, and a Linux or macOS Bridge. The Bridge is Windows-only
  because it uses PresentMon, Win32 APIs and Windows paths.

## Credits and licences

- [LVGL](https://lvgl.io/) (MIT) and [Apache NuttX](https://nuttx.apache.org/) (Apache-2.0).
- [nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx) (Apache-2.0): the NuttX port our test display
  runs. NOVA's display code started from its launcher.
- Montserrat font (SIL OFL 1.1). The Danish glyph subsets in `nova_font_da*.inc` are generated from LVGL's
  copy of it.
- Voices, all run locally: Kokoro-82M / af_heart (Apache-2.0), CoRal roest-v3-chatterbox (OpenRAIL; base
  Chatterbox MIT), Plapre by syv.ai (CC BY 4.0). Model weights are **not** included. See
  [bridge/bridge/VOICE-CREDITS.txt](bridge/bridge/VOICE-CREDITS.txt).
- [PresentMon](https://github.com/GameTechDev/PresentMon) (MIT), downloaded separately.
  [Open-Meteo](https://open-meteo.com/) weather (CC BY 4.0 data).

NOVA's own code is under the Apache License 2.0 ([LICENSE](LICENSE)).

Independent project, not affiliated with or endorsed by any device maker, Anthropic, OpenAI or Microsoft.
Product names are trademarks of their owners. This repository contains no third-party firmware.
