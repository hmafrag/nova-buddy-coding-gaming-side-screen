# 1. Overview and architecture

NOVA has two halves that talk over one USB cable:

| Half | Runs on | Language | Job |
|---|---|---|---|
| **Firmware** | Garmin nüvi 52 (ARM11, 32 MB RAM, 480×272 touch screen, speaker) | C, NuttX + LVGL 9.2 | Draws the face and the bars, animates, plays audio, handles touch |
| **Bridge** | Windows PC | Go, plus small Python helpers for the voices | Watches the agents, sensors and games, makes speech, and sends everything as text commands |

The device does not need the PC to stay alive. Without the Bridge it keeps animating. The clock keeps
ticking from the device's own uptime, and the built-in voice clips can still play. When the Bridge has
been silent for 20 seconds, the face shows "offline".

## Data flow

```
Claude Code ──► ~/.claude/projects/**.jsonl ─┐
Codex       ──► ~/.codex/sessions/**.jsonl ──┤ tail (read-only)
VS Code ext ──► NOVA-Claude-Wrapper ─────────┤ quota % + reset time only
codex app-server (RPC) ──────────────────────┤ Codex quota
PresentMon (ETW) ────────────────────────────┤ FPS of the foreground game
NOVA Sensor / nvidia-smi ────────────────────┤ CPU/GPU load + temperature
Open-Meteo ──────────────────────────────────┤ weather for one city
                                             ▼
                                     NOVA Bridge (Go)
                                             │  "home event claude thinking"
                                             │  "home metrics 23,52,31,…"
                                             │  "home voice begin … / chunk … / end"
                                             ▼  USB CDC-ACM (COMx)
                                     NSH shell on the nüvi ──► LVGL UI thread
                                             ▲
                                   "home buddyui poll" ◄── touch events
                                   (tap-to-stop, menu actions)
```

Every command is a line of text on the NuttX shell (NSH), so you can drive NOVA by hand from any
serial terminal. See [chapter 10](10-serial-protocol.md). The firmware never runs LVGL calls on the shell
thread. Commands set "pending" values under a mutex, and the UI thread applies them on its next
40 ms frame.

## Firmware pieces

All of them are in `firmware/nuvihome/`, and all are header-style so the port's build files don't change:

| File | What |
|---|---|
| `nuvihome_main.c` | The port's launcher with NOVA added: face drawing, state machine, bars, shell commands |
| `nova_motion.h` | Spring physics, reaction keyframes, hand gestures, hearts, confetti, FPS-drop detector |
| `nova_agent_face.h` | Face styles: Claude, Codex, Gaming |
| `nova_visual.h`, `nova_visual_ui.inc` | Themes, effects, bar layout and parsing of visual settings |
| `nova_clock.h`, `nova_font_da14/16.inc` | Idle clock and date, Danish/English names, weather icons, Montserrat with æøå |
| `nova_touch.h`, `nova_touch_ui.inc` | Side buttons, menus, touch mailbox to the Bridge, tap-to-stop |
| `nova_native_voice.inc`, `nova_voice_codec.h` | Built-in IMA-ADPCM clips and their player |
| `nova_dynamic_voice.inc` | 4 × 64 KB gapless queue for speech streamed from the PC |
| `nova_dual.h`, `nova_emotion.h`, `nova_mirror.h` | Quota parsing, moods, low-resolution screen mirror for the Bridge |

## Bridge pieces

`bridge/bridge/` is one Go program (`main` package) with platform-neutral logic in `*.go`, Windows glue in
`*_windows.go` and unit tests in `*_test.go`. The most important workers, started from `main.go`, are:
`agentWorker` (session logs), `codexWorker` (quota), `gamingWorker` (PresentMon), `sensorWorker`,
`voiceWorker`, `weatherWorker`, and the serial `worker`, which owns the COM port.

## Privacy model (by design)

- **No prompts, tool arguments, tool results or reasoning** are read for narration. Only the public
  assistant message and coarse lifecycle events are used (`agent.go`).
- Before speaking, text is stripped of code blocks, tables and URLs. Anything that looks like a secret
  (API keys, tokens, JWTs, "password", long base64 strings) is **not spoken at all**.
- The Claude wrapper reads only the `rate_limit_event` from the VS Code extension's stream and stores
  percentages and reset times. It never reads or stores login data.
- The only network traffic is to Open-Meteo, and it carries only your city or coordinates. The optional
  update check talks only to `https://github.com/...`, and only for signed release assets.
- Voices run on your own CPU or GPU. Nothing is sent to a speech service.

Next: [2. Hardware](02-hardware.md)
