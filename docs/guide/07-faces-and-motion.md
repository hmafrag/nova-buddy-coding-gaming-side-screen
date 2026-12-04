# 7. Faces, motion and the idle clock

The face is drawn from a few LVGL rectangles with rounded corners. They are not images, so every shape,
size, radius and colour can be animated. A 40 ms timer (`nova_blink()`) moves everything one step.

## 7.1 Four faces

| Face | When | Look |
|---|---|---|
| **Idle** | Nothing to do | Theme colour and mood (happy, sleepy …). Breathing, blinking, Zzz when asleep |
| **Claude** | A Claude session is active | Amber (`#e1ad87`), round eyes with glints, thinking dots |
| **Codex** | A Codex session is active | Green (`#85d9b1`), square eyes, scan line while thinking |
| **Gaming** | A game is detected (PresentMon or `games.json`) | Warm orange (`#ffb078`), calm half-lidded eyes. **Wins over Claude/Codex**: you're gaming |

Switching faces does not cut. Width, height, corner radius and colour **spring** from one face to the
next. Before v0.9.8, the theme and the agent face set the radius in two places and fought each other
every frame. One spring per property fixed that for good.

## 7.2 Springs instead of tweens

`nova_motion.h` uses an under-damped spring (stiffness K=51, damping D=158 in fixed point, about
9 % overshoot) stepped at 40 ms. If frames are dropped, it takes several steps in a row, so motion keeps
the same speed on a busy device. It gives the small overshoot and settle that make the face feel alive.
It is tested on the host (`test_motion.c`).

## 7.3 Reactions and hands

| Reaction | Trigger | Motion |
|---|---|---|
| Jump | Success / Celebrate | Squash, stretch, overshoot |
| Shake | Error | Damped side-to-side |
| Wince | FPS drop | Squeeze, red FPS number |
| Love | Effect 7 (heart) | Hearts instead of eyes, floating hearts |
| Dance | Music mode | Procedural sway and music notes |
| Confetti | Achievement / "we won" | 16 pieces on a golden-angle spiral with gravity, 1.6 s |

Hand gestures, drawn from rectangles: **stop** (tap while speaking), **wait** (agent needs input),
**no** (error) and **OK** (success).

## 7.4 Arena (gaming)

- The face dims to 78 % and calms down, so it doesn't distract.
- **The device detects FPS drops itself.** A drop is FPS at least 35 % below the running average, with
  the average at 60 or more and an 8 s cool-down. The FPS number flashes red and NOVA winces.
- A sweat drop appears at a GPU temperature of 85 °C or more.
- The right half shows the game name, the session timer, big FPS with the 1 % low, an FPS graph sampled
  every 3 s, session average FPS, GPU peak and time played today. The bottom line shows CPU, CPU °C, GPU,
  GPU °C, RAM and VRAM.

## 7.5 Idle clock and weather

In idle mode the right half shows a large clock, the weekday and date (Danish or English, following the
voice language) and the weather: icon, temperature and today's high and low. Under them is **today**:
time coded, jobs done, tokens and time played (`home visual daysum`).

- **Time:** the Bridge sends `home visual clock <unix>,<utc-offset-min>,<lang>` at start and every 10
  minutes. The device's RTC is **not** used: on our unit it reported 2013. Between syncs the clock runs on
  the device's uptime. Calendar maths uses Hinnant's days-from-civil algorithm and is tested against
  `gmtime()`.
- **Weather:** the Bridge asks [Open-Meteo](https://open-meteo.com/) every 30 minutes (free, no key) and
  sends `home visual weather <kind>,<t>,<hi>,<lo>`. WMO codes map to 7 icons drawn from shapes: clear,
  partly cloudy, cloudy, fog, rain, snow, thunder. Weather older than 3 hours is hidden instead of shown
  stale.
- **Danish letters:** LVGL's Montserrat has no æøå, so `nova_font_da14/16.inc` were generated with
  `tools/mkfont_lvgl.py` (chapter 3.4). The big clock is Montserrat 24 scaled to 160 % with
  `transform_scale`, which saves memory compared with a 40 px font.

## 7.6 Performance

`home visual perf` prints the average and maximum time LVGL spent per frame since the last call. Measured
on our test display:

| Build | Avg | Max |
|---|---|---|
| v0.9.8b (springs, hands) | 2.3 ms | 7 ms |
| v0.9.8c (+ glints, gradient, thinking dots) | 5.2 ms | 26 ms |
| v0.9.9 (Arena, after optimisation) | 0.9 ms | 8 ms |

The 40 ms frame budget leaves plenty of headroom. Maximums around 50 ms only happen in the first second
after boot.

## 7.7 Design first

We designed the faces as animated HTML mock-ups at 480×272 before writing C. There were several style
directions, a gestures board, an Arena board, and a tuning board for breathing and gradient strength.
Iterating on the look in a browser takes minutes. Iterating on the device takes a build plus a RAM test. The
mock-ups were made with a design tool's runtime, so they are not included. The screenshots in the README
show the result.

## 7.6 Half face, half information (v1.2)

In coding, gaming and idle mode the face shrinks to 66 % and moves into the left half; the right half is a
panel for that mode (token meter, game panel, or clock and today). Every face part goes through one
transform (`nova_frect()` in `nova_tokens_ui.inc`), so springs, reactions and hands keep working, and
the change eases in over a few frames.

The small face is drawn in a **pixel style**: positions snap to a 4 px grid, corners are square,
gradients and glints are off. The normal round face comes back in music mode.

The touch buttons sit in a column at the far left (x 2–38) above the quota line, clear of the small
face. They hide 5 s after the last touch unless auto-hide is switched off on the settings page.

Next: [8. Serial protocol](08-serial-protocol.md)
