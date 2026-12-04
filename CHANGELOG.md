# Changelog

Display versions are what runs on the NOVA screen. The Bridge is versioned alongside it.

## v1.2.4 — Battery and reset times (2026-12-04)
- **Battery fix (reference device).** The NuttX port only measured the battery and never switched the
  charger on, so the battery did not charge while NOVA ran and could be drained flat. The kernel patch now
  enables the MT3351 charger the way the original firmware does: precharge, then 225 mA (the stock value
  on a PC USB port) up to 4.10 V. It keeps the stock safety limits: USB voltage 4.0–6.0 V, a
  battery-temperature (NTC) window, 30 minutes per precharge phase and 8 hours in total. A fault keeps the
  charger off until the cable is plugged in again.
- On battery, the device powers itself off when the cell stays below 3.40 V for 30 s, so it cannot be
  drained flat again.
- `/dev/power` reports the charger state as well: `chg=` (off, pre, pre2, fast, cv, done, wait, fault),
  `vbus_mv=`, `ntc_mv=`, `pstat=` and `chg_s=`.
- **Battery indicator.** A small pixel battery with the percentage at the top left. It is green and
  fills up in a loop while charging, amber or red when low, and blinks below 8 %. Plug in the cable, or
  tap the battery, to see a big charging animation for 3 s. The settings page shows e.g.
  "Batteri 45%  lader" (charging).
- **Reset times are back.** The usage line alternates every 5 s between the percentages and the time
  until each quota resets, e.g. `CODEX 5H ↻2t13m · 7D ↻5d21t`, for Codex and Claude, in coding and idle
  mode. They had been hidden since the one-line bar in v1.2. The Bridge now sends the reset times in
  every mode except gaming.
- `install.sh` upgrades a tree that has the older telemetry-only kernel patch in place.

## v1.2.3 — Buttons and settings (2026-12-04)
- The touch buttons sit in one column on the left, just above the quota line: MIC (tap: listen,
  hold: "Hey Nova" on/off), sound (tap: mute, hold: settings) and settings. The small face moved right
  to make room.
- Removed: the "+" interaction menu (Love, Joke, Dance, Celebrate, Talk, mode buttons) and the "Zz"
  button. Swipe down still opens settings; double tap still talks.
- One settings page in Danish or English: status line (light, volume, Bridge, microphone, version),
  light −/+, volume −/+, theme, auto-hide, "Hey Nova", test sound, reset face, screen off. Light and
  volume are saved to the SD card when the page closes.

## v1.2.2 — Idle screen (2026-12-04)
- Idle uses the same half-and-half layout: small pixel NOVA on the left; clock, date and weather on the
  right, and under them **today**: time coded, jobs done, tokens and time played. The quota line stays
  at the bottom.
- New command `home visual daysum D,W,K,G`, sent by the Bridge in every mode.

## v1.2.1 — Gaming screen (2026-12-04)
- Gaming uses the half-and-half layout: the face with headphones on the left; on the right the game name,
  the session timer and start time, big FPS with the 1 % low, an FPS graph (last ~2 minutes), session
  average FPS, GPU peak and time played today. CPU, GPU, RAM and VRAM in one line at the bottom.
- New command `home visual gameinfo S,T,A,M,NAME`. The Bridge keeps today's play time in
  `gaming-stats.json`.

## v1.2 — Token meter and pixel face (2026-12-03)
- The Bridge counts tokens from the Claude Code and Codex session logs (input, cache and output; Claude
  messages de-duplicated, sub-agents count toward their session): per prompt, per session, today and
  7 days, plus an hourly chart for today. History is kept in `token-history.json`.
- Coding mode: the face shrinks to the left half in a minimalist pixel style (4 px grid, square corners,
  no gradients) and the token meter fills the right half. The quota bar is one 24 px line.
- Fix: the typing keys no longer overlap the mouth.
- New command `home visual tokens G,H,P,S,D,W,h0..h23`.

## v1.1 — Coding stats (2026-12-03)
- A status line on the coding screen: working/waiting state and timer, jobs done, approved, waiting
  and errors. Typing keys light up under NOVA while an agent works. New command
  `home visual codestats D,A,P,E,S,T,G,W`.
- NOVA no longer reads agent answers aloud. It says one short sentence when an agent needs you, has
  finished or has failed, and stays silent while it works and while you game.
- Bridge: keeps Claude usage tracking switched on in the VS Code extension settings (wrapper guard).
- NOVA is presented as display-agnostic: any LVGL screen with USB serial can be a NOVA display.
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
