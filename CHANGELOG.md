# Changelog

Display versions are what runs on the NOVA screen. The Bridge is versioned alongside it.

## Unreleased
- NOVA is now presented as display-agnostic: any LVGL screen with USB serial can be a NOVA display.
  The tested NuttX device is a reference integration in `display/reference-nuttx/`.
- Bridge: `device.txt` selects the display by COM port or USB ID (default `1209:0002`), and its
  messages no longer name a specific device.

## v1.0 — Idle clock (2026-11-29)
- The idle bar shows a large clock, the weekday and date (Danish with æøå via a generated Montserrat
  subset, or English) and the weather: icon, temperature, high/low.
- The Bridge sends the time, UTC offset and language (`home visual clock`) and Open-Meteo weather
  (`home visual weather`). The clock runs on uptime between syncs, and weather is hidden after 3 h.

## v0.9.9 — Arena (2026-11-29)
- The gaming face shows during games, also while Claude/Codex work in the background (gaming wins).
- Arena: the face is dimmed and calm, on-device FPS-drop detection with a red FPS flash and wince, a sweat
  drop at GPU ≥ 85 °C, and victory confetti with a jump.
- Fix: the high-FPS award effect no longer triggers the wince.
- Bridge: a fixed `NOVA-FPS` ETW session, clean-up of stale per-PID sessions, FPS state in `bridge.log`.

## v0.9.8 — Premium motion (2026-11-29)
- Tap while NOVA speaks to stop the whole message (firmware and Bridge both drop the queue).
- Four faces that morph with springs: Idle, Claude, Codex, Gaming.
- Reactions: jump, shake, wince, love, dance, Zzz. Hand gestures: stop, wait, no, OK.
- Glints, gradient eyes, thinking dots (Claude) and scan line (Codex), stronger breathing.
- Fix: the theme and agent face no longer fight over the eye shape.
- `home visual perf` frame-time measurement.

## v0.9.7 — Agent faces
- Separate Claude (amber, round) and Codex (green, square) faces.

## v0.9.6 — Voice queue V2
- 4 × 64 KB gapless dynamic voice queue, `home voice queue/flush`, explicit errors when muted.
- Bridge: long narration with a real end-of-speech signal, Claude 5h/week quota through the VS Code
  wrapper, Coding/Gaming/Idle modes with personalities, Danish voice and replies.

Earlier versions (v0.4–v0.7) built the base: hardware bar, social reactions, built-in voice clips, touch
menu and the dual quota bar.
