# 5. RAM test, flash and recovery

The golden rule: **nothing goes into flash before it has run from RAM and a human has looked at it.**

## 5.1 The gates we used for every release

1. The build succeeded with no new warnings, and the host tests pass.
2. The `.bin` timestamp, size and SHA-256 are written down. Every script checks the SHA-256 again
   before it touches USB.
3. **RAM test:** the image runs from RAM through the boot monitor. A power cycle undoes it.
4. A human checks it on the device: faces, touch, tap-to-stop, voice, and `home visual perf` frame
   times.
5. Dry run of the flasher on the permanent image.
6. **Explicit confirmation of exactly that version** ("flash v1.0 permanently"), then the flash.
7. Power-cycle, then check that the new firmware answers a command only it knows. For v1.0 that was
   `home visual clock`.
8. The previous permanent image is kept as a rollback.

## 5.2 RAM test (Linux)

```sh
# On the running NOVA's console: jump to the boot monitor without touching the screen
#   nsh> reboot bootloader
sudo python3 tools/nuvimon.py run backup/nova-mybuild.bin --seconds 12
```

## 5.2b RAM test (Windows + WSL, automated)

`tools/windows/Nova-RamTest.ps1` does the whole sequence:

1. It verifies the SHA-256 and stops the Bridge.
2. It sends `reboot bootloader` on the NOVA COM port.
3. It waits for the monitor `1209:0001`, binds and attaches it to WSL, and runs `nuvimon.py run`.
4. It gives USB back to Windows, waits for the runtime COM port and restarts the Bridge.

Run it **elevated**, because `usbipd bind` needs admin rights:

```powershell
Start-Process powershell -Verb RunAs -ArgumentList '-NoProfile -ExecutionPolicy Bypass -File "C:\NOVA\tools\windows\Nova-RamTest.ps1" -Image nova-mybuild.bin -Sha256 <sha256>'
```

`Nova-RamTest-Perf.ps1` does the same and then measures 8 seconds of frame times with `home visual perf`.
Our numbers for v0.9.9 were 0.9 ms average and 8 ms maximum per frame, with the Bridge stopped.

> **Gotcha:** a Bridge started by an elevated script is itself elevated, and a normal PowerShell cannot
> stop it. Exit it from the tray, or let the flash script restart it non-elevated (see below).

## 5.3 Flash

The flash writes **region `0x0e` only**. That is the same region Garmin's own updater writes.

```sh
python3 tools/flash_region.py full backup/nova-permanent-mybuild.bin --live --confirm "write region 0x0e" --wait 300
```

1. Start the command. It waits up to 300 s for the Garmin loader.
2. Power the nüvi off (hold power about 15 s if needed).
3. **Hold a finger on the upper-left corner of the screen** and plug in USB. Keep holding until the erase
   starts, about 10 s.
4. About 20–30 s later it reports `all N data packets confirmed processed … status 0x0 (OK)`.
   Ours was 7 917 packets.
5. **Unplug, hold power for 15 s, then replug without touching the screen.** Until you do this, the unit
   stays in loader mode, and that is normal.

On Windows, `tools/windows/Nova-Flash.ps1 -Image … -Sha256 … -WaitSeconds 300` (elevated) runs the flasher
in WSL. It attaches the loader `091e:0003` the moment it appears, and releases it afterwards.
`Nova-Flash-And-Bridge.ps1` also installs a checksum-verified Bridge build but does **not** start it, so
you can start it non-elevated.

## 5.4 Recovery

| Symptom | Fix |
|---|---|
| A RAM-tested build misbehaves | Power-cycle. RAM images are gone and the flashed version boots |
| Black screen or loader after a flash | Unplug, hold power 15 s, replug |
| New permanent build is bad | Flash the previous `nova-permanent-*.bin` the same way |
| You want the sat-nav back | Flash `firmware/fw_all.bin` from the port's `garmin_fw.py` (Garmin's own firmware) |
| USB "Set Address Failed" / device not seen | Another cable or port, power-cycle the nüvi, retry. We had this once and it was transient |
| The system hangs | The port's 10 s hardware watchdog resets into the boot monitor. The console ring buffer survives in RAM |

Next: [6. The Windows Bridge](06-bridge.md)
