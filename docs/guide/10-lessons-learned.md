# 10. Lessons learned

These are the real problems we hit, what caused them, and what we changed. Most of them cost more time
than the features themselves.

## Display

**"No sound" was mute.** The display used to acknowledge `QUEUED` for audio while it was muted, and then
silently drop it. Now a muted display answers `NOVA ERROR: … muted or volume 0`, and the Bridge shows that.
Rule: only acknowledge what will really happen.

**Two writers, one property.** The theme and the agent face both set the eye corner radius on every
frame, so the eyes flickered between round and square. The fix was exactly one owner per animated
property (a spring). Everything else only sets its *target*.

**The gaming face never showed.** It required the state `idle`, but while gaming the Bridge reported
`running`, and Claude or Codex were often busy in the background. Now the gaming face is chosen by
*activity*, for any of idle, running, coding, thinking and testing, and it wins over the agent faces.

**An "FPS" effect that meant the opposite.** Effect 13 is the Bridge's *high*-FPS award, but we first
wired it to the wince animation. Now the display detects drops itself from the FPS numbers it gets.

**Fonts are ASCII-only.** LVGL's built-in Montserrat has no æøå, so "lørdag" rendered with boxes. We now
generate a small font with exactly the extra letters (`tools/mkfont_lvgl.py`). Remember that `fmt_txt`
4-bpp bitmaps are a continuous bit stream, not byte-aligned rows.

**Don't trust the device clock.** Ours reported 2013. NOVA's clock comes from the PC and then runs on
uptime, so a display without an RTC works too.

**Design in the browser, verify on the device.** "It doesn't look very different" was fair feedback on
our first premium build. The differences were too subtle for a 5" screen seen from across a desk. Glints,
gradients and stronger breathing fixed it. Mock-ups set the direction, but the physical screen decides.

**Test the image you just built.** A failed build can leave the old binary behind, and it is easy to load
the wrong one. We check the timestamp, size and SHA-256 before every test on the device.

## Windows

<a id="fps-disappeared"></a>
**FPS disappeared for good.** PresentMon uses an ETW session. Our early builds named the session after the
Bridge's PID (`NOVA-FPS-<pid>`). When a Bridge was killed mid-capture, its session lived on and starved
every later capture: PresentMon reported "ETW events were lost" and 0 frames from every process.

The fix has three parts. The Bridge now uses one fixed session name (`NOVA-FPS`). At start-up it ends stale
`NOVA-FPS-<digits>` sessions with `logman query -ets` and `PresentMon --terminate_existing_session`. And it
logs the gaming state. Other software may run its own PresentMon, so leave those sessions alone.

**PresentMon without admin.** Add the user to *Performance Log Users*. Running the whole Bridge elevated
"to make FPS work" is the wrong fix.

**Elevation is sticky.** A Bridge started from an elevated script is elevated too, and a normal shell
can't stop it. Start the Bridge as the normal user.

## Voice

**Language detection fails on short phrases.** Short Danish replies were detected as English. NOVA's own
phrases now carry an explicit language, and only free text from agents is auto-detected.

**Choose voices by ear, on the real speaker.** We tried Piper, Kokoro with Danish text, Plapre and
Chatterbox. Benchmarks didn't decide it. Listening on the display did.

**Verify model downloads.** Compare model files with the SHA-256 shown on Hugging Face. Strip `\r` when
you compare on Windows; that tripped us once.

## Development process

What kept the project safe and moving:

- **Hard gates in scripts, not in good intentions.** Checksums, dry runs, and "test in RAM before making
  anything permanent" are enforced by the tools.
- **Explicit confirmation for irreversible steps.** Approving one version is not approving the next.
- **Automate everything that isn't physical.** Building, testing, logs and packaging are scripted. The
  manual steps are only the physical ones: plug in, click "Yes" on UAC, look at the screen.
- **Don't claim what wasn't tested.** Each release note separates "verified on hardware" from "builds and
  host tests pass".
- **Keep every working release.** Each version is packaged with checksums and stays available as a
  rollback. Never delete a known-good image to "clean up".
- **Write patch scripts as files.** Inline heredocs passed through several tool layers mangled
  backslashes and quotes more than once.

Back to the [README](../../README.md)
