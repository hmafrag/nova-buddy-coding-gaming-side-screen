# 8. Serial protocol reference

NOVA speaks plain text on the NuttX shell. The port is a USB CDC-ACM serial port; baud rate is ignored.
On Windows it is the COM port of USB `1209:0002` interface 0, and on Linux `/dev/ttyACM0`. Every command
answers with one line that starts with `NOVA …` or `NOVA ERROR: …`. Each command group also has a
`status` probe, so the Bridge can tell which display features exist before it uses them.

Try it yourself: exit the Bridge, open the port in PuTTY or `screen`, and press Enter a few times.

## Agent state and metrics

| Command | Example | Notes |
|---|---|---|
| `home event <codex\|claude\|local> <state>` | `home event claude thinking` | States: `idle thinking coding running testing waiting speaking success warning error sleep wake listening offline` |
| `home metrics <10 ints>` | `home metrics 23,52,31,48,41,144,72,58,90,85` | CPU %, CPU °C, GPU %, GPU °C, RAM %, FPS, Codex 5h %, Codex week %, Claude 5h %, Claude week %. `-1` = unknown. Also the "I'm alive" signal: after 20 s without metrics or events the face goes offline |
| `home visual quotareset <4 ints>` | `home visual quotareset 214,8700,95,3000` | Minutes until each quota window resets (same order), `-1` = unknown |
| `home visual gameextras <3 ints>` | `home visual gameextras 61,97,95` | VRAM %, 1 % low FPS, session minutes |
| `home visual codestats D,A,P,E,S,T,G,W` | `home visual codestats 5,3,0,0,1,134,2,80` | Jobs done, approved, waiting (0–9), errors, state (0 ready, 1 working, 2 waiting, 3 done, 4 error), seconds in that state, agent (0 none, 1 Codex, 2 Claude), minutes worked today |
| `home visual tokens G,H,P,S,D,W,h0..h23` | `home visual tokens 2,14,1840,23400,96500,412000,0,…` | Active agent, current hour, then tokens in thousands: last prompt, session, today, 7 days, and 24 hourly values for today. Answers `NOVA TOKENS OK <today>` |
| `home visual gameinfo S,T,A,M,NAME` | `home visual gameinfo 4980,160,138,78,Demo_Game` | Session seconds, minutes played today, session average FPS (`-1` unknown), GPU peak °C, game name (`A-Z a-z 0-9 . : + -`, `_` for a space, max 28) |
| `home visual daysum D,W,K,G` | `home visual daysum 5,80,96500,160` | For the idle screen: jobs done, minutes coded, tokens today in thousands, minutes played |
| `home mood <name>` | `home mood playful` | `happy excited playful sad tired bored annoyed focused concerned` |

## Look and layout

| Command | Example | Notes |
|---|---|---|
| `home visual activity <mode>,<music>` | `home visual activity 1,0` | 0 desktop/idle, 1 gaming, 2 coding, 3 music (music = level 0–100). Coding, gaming and idle use the half-and-half layout (small face left, panel right) |
| `home visual effect <id>` | `home visual effect 7` | 1 connect, 2 disconnect, 3 game, 4 code, 5 success, 6 warn, 7 heart, 8 achievement (confetti), 9 secret, 10 holiday, 11 birthday, 12 new year, 13 high-FPS award |
| `home visual alert <0-4>` | | Short alert level shown on the face; clears after 8 s |
| `home visual voice <0-2>` | | Microphone state from the Bridge: 0 none, 1 listening, 2 processing (shows thinking) |
| `home visual config <packed>` | | Theme, motion, brightness etc. as sent by the settings window (`nova_visual.h`) |
| `home visual clock <unix>,<utc-offset-min>,<lang>` | `home visual clock 1796038412,60,1` | Also sets the system clock. lang 1 = Danish |
| `home visual weather <kind>,<t>,<hi>,<lo>` | `home visual weather 3,5,5,1` | kind 1 clear, 2 partly cloudy, 3 cloudy, 4 fog, 5 rain, 6 snow, 7 thunder. °C, rounded |
| `home visual perf` | | `NOVA PERF V1 frames=… avg_us=… max_us=…` since the last call |

## Voice

| Command | Notes |
|---|---|
| `home voice status` | `NOVA VOICE: READY V1` |
| `home voice config <on\|off> <0-100>` | Enable and volume of NOVA's speech. `off` or `0` also flushes the queue |
| `home voice play <clip>` | A built-in clip, e.g. `en_claude_success` |
| `home voice begin <samples> <crc32-hex8>` | Start a streamed sentence (max 128 000 samples = 8 s at 16 kHz) |
| `home voice data <offset> <hex>` | Up to 224 bytes of IMA ADPCM per line, at the exact next offset |
| `home voice commit` / `abort` | Queue it for gapless playback, or drop it. The CRC is checked on commit |
| `home voice queue` / `flush` | `NOVA DYN QUEUE V2 free=… ready=… playing=…`, or clear everything |
| `home sound <on\|off>` | Mute the whole device |

## Touch and screen

| Command | Notes |
|---|---|
| `home buddyui poll <mic 0\|1>` | Returns `NOVA TOUCH EVENT n`: 0 none, 1 listen, 2 wake toggle, 3 joke, 4 talk, 5 **stop speaking**. Since v1.2.3 the face sends 1, 2, 4 (double tap) and 5; 3 is kept for compatibility |
| `home buddyui mirror frame` | A 120×68 preview of the screen as hex rows (used by the Bridge's mirror window) |
| `snap` | A full 480×272 screenshot as RLE+base64 rows. Test-device feature; decode with nuvi52-nuttx `tools/nuvisnap.py` |
| `echo t X Y > /dev/tsinject` | Test-device feature: inject a tap. `s X1 Y1 X2 Y2` for a swipe |

## Rules every NOVA display follows

- No LVGL calls on the shell thread. Commands set pending values under `nova_stats_lock`, and the UI
  thread applies them.
- Every number is range-checked, and a malformed command changes nothing and answers `NOVA ERROR`.
- An ACK is only sent for something that will really happen. A muted device answers `ERROR` to voice,
  it doesn't fake `QUEUED`.

Next: [9. Port NOVA to your device](09-port-to-your-device.md)
