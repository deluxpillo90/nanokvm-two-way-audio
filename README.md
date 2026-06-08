# NanoKVM Two-Way Audio

Adds **browser-based two-way audio** to a NanoKVM (Cube / PCIe — the SG2002 / RISC-V models):
**hear the target machine** and **talk to it**, from any browser, no plugins, no client install.

It works by giving the target a **USB Audio device** (the NanoKVM emulates a USB speaker + mic),
then bridging that audio to your browser over a small web service running on the NanoKVM itself.

## In plain English

After you install it and reboot, the NanoKVM shows the target computer a **USB speaker + microphone**,
and hosts a web page where you **hear the target** and **talk to it** from any browser — no client install.

**What installing it changes on the NanoKVM:**
1. Adds a USB Audio device to the emulated USB gadget (keyboard / mouse / touchpad / virtual-disk stay).
2. Drops the USB-network (RNDIS) function to make room for audio on the USB controller.
3. Installs the bridge service and auto-starts it at boot, at low CPU priority (so it never starves
   the video stream, Tailscale, or SSH).

**How you use it:** open `https://<nanokvm-ip>:8080`, click through the one-time certificate warning,
click **Start audio**, and allow the microphone. Then on the **target PC**, set sound **Output** and
**Input** to the "USB Audio Device." That's it — the target's audio comes out of your speakers, and
your microphone goes into the target.

## What's in this bundle
- `nanokvm-audio` — the service (static Linux **riscv64** binary; runs on the NanoKVM)
- `install.sh` — installer (run on the NanoKVM)
- `uninstall.sh` — revert
- `src/` — Go source (`main.go`, `index.go`, `go.mod`, `go.sum`) if you want to read/rebuild it

## Requirements
- A NanoKVM whose kernel has USB Audio gadget support — `CONFIG_USB_CONFIGFS_F_UAC1=y`
  (stock on current NanoKVM firmware; check with `zcat /proc/config.gz | grep F_UAC1`).
- **SSH enabled** on the NanoKVM: Web UI → **Settings → SSH**.

## Install

### Quick install (recommended) — one line on the NanoKVM
SSH into your NanoKVM and run:
```sh
curl -sSL https://raw.githubusercontent.com/deluxpillo90/nanokvm-two-way-audio/main/get.sh | sh
```
Then **`reboot`**. That's it — open `https://<nanokvm-ip>:8080`.

### Manual install (from the zip)
1. Download `nanokvm-audio-pkg.zip` from the Releases page and copy it to the NanoKVM:
   ```
   scp -r nanokvm-audio-pkg root@<nanokvm-ip>:/mnt/data/
   ```
2. SSH into the NanoKVM and run the installer:
   ```
   cd /mnt/data/nanokvm-audio-pkg
   sh install.sh
   ```
3. **Reboot** (required — the USB audio device is added at boot):
   ```
   reboot
   ```

## Use
1. In a browser, open **`https://<nanokvm-ip>:8080`**.
   You'll get a one-time "connection is not private" warning (self-signed cert — expected and safe on
   your own device). Click **Advanced → Proceed**.
2. Pick your **Microphone** / **Output** devices, click **Start audio**, allow the mic.
3. On the **target PC**, set sound **Output** and **Input (mic)** to the **"USB Audio Device."**
   - To actually *hear your voice* on the target, enable **"Listen to this device"** on that mic
     (Windows: Sound → Recording → USB Audio Device → Listen tab), or open any app that records it
     (Discord, OBS, Voice Recorder, …). A USB mic only transmits while the target is listening to it.

## How it works / trade-offs
- The installer edits the gadget boot script (`/etc/init.d/S03usbdev`) to add a `uac1` audio function
  and **drops the USB-network (RNDIS)** function to stay within the USB controller's endpoint budget.
  Keyboard, mouse, touchpad and virtual-disk are unaffected. (The board can't run *every* USB
  function plus audio at once.)
- The change is applied **at boot**, so it survives reboots. A NanoKVM **firmware update may revert
  it** — just re-run `install.sh`.
- The service is **HTTPS with a self-signed cert** — required so browsers allow the microphone over
  the network. For a no-warning certificate, put it behind **Tailscale HTTPS** and use the `*.ts.net`
  hostname.
- **Latency:** the hear-target direction is ~100–200 ms. The mic→target direction also depends on the
  target's monitoring path — Windows "Listen to this device" adds its own buffering.

## Uninstall
```
sh uninstall.sh
reboot
```

## Rebuild from source (optional)
On any machine with Go:
```
cd src
GOOS=linux GOARCH=riscv64 CGO_ENABLED=0 go build -o ../nanokvm-audio .
```

---
*Unofficial community add-on. Not affiliated with Sipeed. Use at your own risk.*
