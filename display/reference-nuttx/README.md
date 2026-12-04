# Reference integration: NuttX test display

This is how we built NOVA for the display we tested on. It is a small 480×272 device running
[Apache NuttX](https://nuttx.apache.org/) + LVGL through the
[nuvi52-nuttx](https://github.com/sjd1976/nuvi52-nuttx) project.

Setting up that NuttX tree, loading images and recovering the device are all covered by that project.
This folder only adds NOVA on top:

| File | What |
|---|---|
| `install.sh` | Copies `display/face/` into the tree's `examples/nuvihome`, generates the voice clips header, applies the patch, and sets `CONFIG_LINE_MAX=512` and `CONFIG_LV_FONT_MONTSERRAT_12` |
| `patches/nuttx-mt3351-power.patch` | Power driver only: switches the battery charger on (the port never did, so the battery did not charge), powers off below 3.40 V on battery, and adds battery current and charger state to `/dev/power` |
| `patches/old/nuttx-mt3351-power-telemetry.patch` | The v1.0–v1.2.3 telemetry-only patch, kept so `install.sh` can upgrade a tree that has it |
| `patches/apps-nuvihome-main.patch` | The NOVA changes to the launcher as a diff, for review |
| `nova-full.defconfig` | Our complete NuttX configuration, for comparison |

```sh
display/reference-nuttx/install.sh ~/NOVA/nuvi52-nuttx --silent-clips     # or --clips my-clips/
cd ~/NOVA/nuvi52-nuttx/nuttxspace/nuttx && make -j$(nproc)
```

Tested against nuttx `b3f8697995` and nuttx-apps `2271c87c1`, the heads after that project's patches. A
clean tree plus this script builds with exactly `nova-full.defconfig`.

For any other device, see [chapter 9 of the guide](../../docs/guide/09-port-to-your-device.md).
