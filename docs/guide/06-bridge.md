# 6. The Windows Bridge

The Bridge is a single tray program. It finds the NOVA COM port by USB ID `1209:0002` and keeps the
device up to date. It needs **no administrator rights**.

## 6.1 Build

From Linux/WSL or Windows with Go 1.23 or newer:

```sh
cd bridge
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o NOVA-Bridge.exe ./bridge
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o NOVA-Claude-Wrapper.exe ./claudewrap
```

The wrapper must stay a **console** program (no `-H windowsgui`), because it passes the Claude process's
stdin and stdout straight through.

`nova_windows_amd64.syso` holds the tray icon. It is linked in automatically.

## 6.2 Install layout

The Bridge looks for its helpers **next to its exe**, and for the voice lab **one folder up**:

```
C:\NOVA\
├─ Bridge\
│  ├─ NOVA-Bridge.exe
│  ├─ NOVA-Claude-Wrapper.exe        (chapter 7)
│  ├─ PresentMon.exe                 (download, see 6.4)
│  ├─ Prepare-Heart-Smart.py         (from bridge/bridge/)
│  ├─ nova_danish_worker.py          (from bridge/bridge/, optional)
│  └─ nova_plapre.py                 (from bridge/bridge/, optional)
└─ VoiceLab\                         (contents of voicelab/ + models, chapter 8; env NOVA_VOICE_LAB overrides)
```

Settings and state live in `%LOCALAPPDATA%\NOVA Bridge\`:

| File | What |
|---|---|
| `bridge.log` | Everything the Bridge did: `LIVE COMx`, `EVENT ACK`, `CLOCK ACK`, `WEATHER OK`, `GAMING …`. Look here first |
| `voice.json` | Voice on/off, volume, language (`"da"` makes NOVA's own phrases Danish) |
| `visuals.json`, `personality.json`, `reactions.json`, `games.json` | What the settings window edits |
| `weather.json` | `{"enabled": true, "city": "Odense"}`. The Bridge geocodes once and stores the coordinates |
| `claude-quota.json` | Written by the Claude wrapper: percentages and reset times only |

## 6.3 Autostart

Add the Bridge to your **user's** Run key, not as admin:

```powershell
New-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'NOVA Bridge' -Value 'C:\NOVA\Bridge\NOVA-Bridge.exe' -Force
```

The settings window has a **"Use this build at startup"** button that does the same.

## 6.4 FPS for Gaming / Arena mode

Download `PresentMon.exe` (console version 2.x) from
[GameTechDev/PresentMon releases](https://github.com/GameTechDev/PresentMon/releases) and put it next to
the Bridge. ETW capture needs your user in the **Performance Log Users** group, or an elevated Bridge
(not recommended):

```powershell
Add-LocalGroupMember -Group 'Performance Log Users' -Member $env:USERNAME   # elevated, then sign out/in
```

The Bridge uses one fixed ETW session called `NOVA-FPS`. At startup it removes stale `NOVA-FPS-<pid>`
sessions left by older builds. See [lessons learned](11-lessons-learned.md#fps-disappeared) for why.

## 6.5 CPU and GPU temperatures (optional)

GPU load and temperature come from `nvidia-smi` if present. Windows does not expose CPU temperature to
normal programs. `sensor/` holds a small helper built on
[LibreHardwareMonitorLib](https://github.com/LibreHardwareMonitor/LibreHardwareMonitor) (MPL-2.0, not
included). It is compiled locally by `Install-NOVA-Sensor.ps1` with the .NET Framework compiler, runs as a
startup task, and writes `C:\Program Files\NOVA Sensor\readings.json`, which the Bridge reads. It has no
network or input interface. Read the script before you run it: it installs a SYSTEM task, because sensor
access needs a kernel driver.

Without it, NOVA shows `--` for the CPU temperature and everything else works.

## 6.6 Checking that it works

`bridge.log` should show, within about 10 seconds of starting:

```
LIVE COM5 | CPU 21% / 50 C | GPU 19% / 51 C | RAM 61% | …
CLOCK ACK 1796037584,60,1
WEATHER ACK 3,5,5,1
```

If you see `Waiting for Garmin 1209:0002. Detach from WSL first.`, a USB device is still attached to
WSL. Run `usbipd detach --busid …`.

Next: [7. VS Code, Claude Code and Codex](07-vscode-agents.md)
