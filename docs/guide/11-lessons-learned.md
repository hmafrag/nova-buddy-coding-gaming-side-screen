# 11. Lessons learned

The real problems we hit, what caused them, and what we changed. Most of these cost more time than the
features themselves.

## Hardware and flashing

**"It's stuck after flashing."** After a flash the nüvi stays in Garmin's loader until it is fully power
cycled: unplug, hold power for 15 s, replug **without touching the screen**. If you touch the screen, the
boot monitor stays open. Every "it didn't boot" we saw was this.

**Never upload an image you didn't just build.** A failed `make` leaves the previous `nuttx` ELF in place,
and `objcopy` converts it without complaint. Our scripts refuse to run without the expected SHA-256, and we
compare timestamp, size and hash before every upload.

**"Set Address Failed" during a RAM test.** Windows USB enumeration of the boot monitor failed once. A
power cycle of the nüvi and a retry fixed it. It was not a firmware problem.

**The device clock said 2013.** The RTC on our unit is not kept. Don't trust it: NOVA's clock comes from
the PC and then runs on uptime.

## Windows

**Elevation is sticky.** The RAM-test and flash scripts need admin rights for `usbipd`. A Bridge started
from them is elevated too, and a normal shell can't stop it. So the flash script installs the new Bridge
but **does not start it**. We start it afterwards as the normal user.

<a id="fps-disappeared"></a>
**FPS disappeared for good.** PresentMon uses an ETW session. Our early builds named it after the Bridge's
PID (`NOVA-FPS-<pid>`). When a Bridge was killed mid-capture, its session lived on, and the orphaned session
starved every later capture: PresentMon reported "ETW events were lost" and 0 frames from every process.
Fix: one fixed session name (`NOVA-FPS`), stale `NOVA-FPS-<digits>` sessions are terminated at start-up
(`logman query -ets` + `PresentMon --terminate_existing_session`), and gaming state is logged. Other
software (in our case another overlay app) may run its own PresentMon. Leave its sessions alone.

**PresentMon without admin.** Add the user to *Performance Log Users*. Running the whole Bridge elevated
"to make FPS work" is the wrong fix.

## Firmware

**"No sound" was mute.** The firmware used to ACK `QUEUED` for audio while the device was muted, then
silently drop it. Now a muted device answers `NOVA ERROR: … muted or volume
0`, and the Bridge shows that.

**Two writers, one property.** The theme and the agent face both set the eye corner radius each frame,
and the eyes flickered between round and square. Fix: exactly one owner per animated property (a spring),
and everything else only sets its *target*.

**The gaming face never showed.** It required state `idle`, but while gaming the Bridge reported
`running` (and Claude/Codex were often busy in the background). Fix: the gaming face is chosen by
*activity*, for any of idle/running/coding/thinking/testing, and it wins over the agent faces.

**An "FPS" effect that meant the opposite.** Effect 13 is the Bridge's *high*-FPS award. We first wired it
to the wince animation. Now the device detects drops itself from the FPS numbers it gets.

**Fonts are ASCII-only.** LVGL's built-in Montserrat has no æøå, and "lørdag" rendered with boxes. We
generate a small font with exactly the extra letters (`tools/mkfont_lvgl.py`). Remember that `fmt_txt`
4-bpp bitmaps are a continuous bit stream, not byte-aligned rows.

**Design in the browser, verify on the device.** "It doesn't look very different" was fair feedback on
our first premium build. The differences were too subtle for a 5" screen viewed from a desk. Glints,
gradients and a stronger breathing amplitude fixed it. Mock-ups set the direction, but the physical
screen decides.

## Voice

**Language detection fails on short phrases.** Short Danish replies were detected as English. NOVA's own phrases
now carry an explicit language. Only free text from agents is auto-detected.

**Choose voices by ear, with the real speaker.** We tried Piper, Kokoro-with-Danish-text, Plapre and
Chatterbox. Benchmarks didn't decide it. Listening on the nüvi did.

**Verify model downloads.** Compare model files with the SHA-256 shown on Hugging Face. Strip `\r`
when you compare on Windows, which tripped us once.

## Development process

What kept the project safe and moving:

- **Hard gates in scripts, not in good intentions.** SHA-256 checks, "region 0x0e only", dry runs and
  RAM-before-flash are enforced by the tools, so a mistake can't reach the flash.
- **Explicit confirmation for irreversible steps.** A permanent flash needs a deliberate "flash v1.0
  permanently". Approving one version is not approving the next.
- **Automate everything that isn't physical.** Building, testing, logs and packaging are scripted. The
  manual steps are only the physical ones: plug in, hold the corner, click "Yes" on UAC, look at the
  screen.
- **Don't claim what wasn't tested.** Each release note separates "verified on hardware" from "builds and
  host tests pass". Features not yet seen on the device are listed as such.
- **Keep every working release.** Each flashed version is packaged with checksums and stays available as a
  rollback. Never delete a known-good image to "clean up".
- **Write patch scripts as files.** Inline heredocs passed through tool layers mangled backslashes and
  quotes in embedded Python more than once.

Next: [12. Porting to a Linux board](12-porting-to-linux.md)
