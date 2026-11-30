# 3. Build host: Linux / WSL2

You build NuttX and run the USB flasher on Linux. We used WSL2 Ubuntu on the same Windows PC that runs the
Bridge. A native Linux machine works the same way, minus the `usbipd` steps.

## 3.1 Packages

```sh
sudo apt update
sudo apt install -y build-essential git python3 python3-pip python3-usb python3-pil \
     gcc-arm-none-eabi binutils-arm-none-eabi kconfig-frontends unzip usbutils
```

To build the Bridge on Linux as well, install Go 1.23 or newer. We put it in `~/.local/go`.

## 3.2 USB access

The port's README sets up udev rules so the Garmin loader (`091e:*`) and the boot monitor and runtime
(`1209:0001`/`0002`) are accessible, and it blacklists the kernel's `garmin_gps` driver. Follow it as is.

**WSL2 extra:** USB devices belong to Windows until you attach them. Install
[usbipd-win](https://github.com/dorssel/usbipd-win) and, in an **elevated** PowerShell:

```powershell
usbipd list                                   # find the BUSID of 091e:0003 (loader) or 1209:0001 (monitor)
usbipd bind --busid 2-3 --force               # once per device
usbipd attach --wsl --busid 2-3               # now lsusb in WSL shows it
```

The helper scripts in `tools/windows/` do this automatically, including detaching again so the NOVA
runtime (`1209:0002`) goes back to Windows, where the Bridge needs its COM port.

> Running USB tools inside WSL needs root (`wsl -u root …`) unless you add the udev rules inside WSL too.

## 3.3 The NuttX port

Clone [nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx) and follow its README up to and including
**"3. Build NuttX"**. That means the udev rules, `tools/garmin_fw.py` (it downloads Garmin's official
firmware and extracts the GPS DSP program, which is never redistributed), cloning upstream `nuttx` and
`nuttx-apps` at the pinned commits, and applying the port's patch series. We keep it at
`~/NOVA/nuvi52-nuttx`, which is also the default path in our Windows scripts.

```sh
mkdir -p ~/NOVA && cd ~/NOVA
git clone https://github.com/sjd1976/nuvi52-nuttx.git
cd nuvi52-nuttx
# … follow its README steps 1-3 …
```

**Do one plain build of the port first**, before adding NOVA. If the stock launcher builds, boots in RAM
and shows its home screen, your toolchain and USB path are good. Problems later are then NOVA's, not the
setup's.

The versions we built NOVA v1.0 against:

| Repo | Commit (HEAD after the port's patches) |
|---|---|
| nuttx | `b3f8697995` "mt3351: steadier battery percentage" |
| nuttx-apps | `2271c87c1` "nuvigps: replay publishes the state at the end of each epoch" |

## 3.4 Development loop of the port

You can always do this from the port without NOVA:

- Touch the screen during the boot monitor's 3 s countdown to stay in the monitor.
- Run `tools/nuvimon.py run nuttx.bin` to upload an image to **RAM** and start it in about 3 s. Nothing is
  flashed. Power-cycle and the flashed version is back.
- Use `tools/nuvi.py sh "command"` to run shell commands, and `tools/nuvi.py snap out.png` to take
  screenshots. The README images come from the same firmware `snap` command, captured from Windows by
  `tools/windows/Nova-Snap.ps1` and decoded with the port's `tools/nuvisnap.py`.

Next: [4. Build the NOVA firmware](04-firmware.md)
