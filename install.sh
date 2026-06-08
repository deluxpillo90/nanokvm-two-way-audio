#!/bin/sh
# NanoKVM Two-Way Audio — installer. Run ON the NanoKVM (root): sh install.sh
echo "== NanoKVM Two-Way Audio installer =="

SRC_DIR=$(dirname "$0")
BIN="$SRC_DIR/nanokvm-audio"

# --- sanity checks ---
if [ ! -f /etc/init.d/S03usbdev ]; then
  echo "ERROR: /etc/init.d/S03usbdev not found. Is this a NanoKVM?"; exit 1
fi
if [ ! -f "$BIN" ]; then
  echo "ERROR: 'nanokvm-audio' binary not found next to this script ($SRC_DIR)."; exit 1
fi
if ! command -v arecord >/dev/null 2>&1 || ! command -v aplay >/dev/null 2>&1; then
  echo "ERROR: arecord/aplay (alsa-utils) not found on this device."; exit 1
fi
if ! command -v python3 >/dev/null 2>&1; then
  echo "ERROR: python3 not found (needed to patch the gadget script)."; exit 1
fi

# --- patch USB gadget boot script: add UAC1 audio, drop RNDIS to free endpoints ---
python3 - <<'PYEOF'
import os
UAC=("    # USB audio (UAC1) - two-way audio (added by nanokvm-audio)\n"
     "    mkdir functions/uac1.GS0\n"
     "    echo 3 > functions/uac1.GS0/p_chmask\n"
     "    echo 48000 > functions/uac1.GS0/p_srate\n"
     "    echo 2 > functions/uac1.GS0/p_ssize\n"
     "    echo 3 > functions/uac1.GS0/c_chmask\n"
     "    echo 48000 > functions/uac1.GS0/c_srate\n"
     "    echo 2 > functions/uac1.GS0/c_ssize\n"
     "    ln -s functions/uac1.GS0 configs/c.1/\n\n")
for p in ("/etc/init.d/S03usbdev","/kvmapp/system/init.d/S03usbdev"):
    if not os.path.exists(p): continue
    s=open(p).read()
    if "uac1.GS0" in s:
        print("  already patched:",p); continue
    i=s.find("ls /sys/class/udc/")
    if i<0:
        print("  WARN: UDC bind marker not found in",p); continue
    ls=s.rfind("\n",0,i)+1
    s=s[:ls]+UAC+s[ls:]
    s=s.replace("ln -s functions/rndis.usb0 configs/c.1/",
                "true # rndis link disabled to free endpoints for uac1")
    open(p,"w").write(s)
    print("  patched:",p)
PYEOF

# --- install binary + auto-start init script ---
cp "$BIN" /mnt/data/nanokvm-audio && chmod +x /mnt/data/nanokvm-audio
echo "  installed: /mnt/data/nanokvm-audio"

cat > /etc/init.d/S99audiobridge <<'SHEOF'
#!/bin/sh
# nice -n 15 so audio only uses spare CPU and never starves video / tailscale / sshd
case "$1" in
  start)   [ -x /mnt/data/nanokvm-audio ] && nice -n 15 /mnt/data/nanokvm-audio > /tmp/nanokvm-audio.log 2>&1 & ;;
  stop)    killall nanokvm-audio 2>/dev/null ;;
  restart) killall nanokvm-audio 2>/dev/null; sleep 1; [ -x /mnt/data/nanokvm-audio ] && nice -n 15 /mnt/data/nanokvm-audio > /tmp/nanokvm-audio.log 2>&1 & ;;
esac
exit 0
SHEOF
chmod +x /etc/init.d/S99audiobridge
echo "  installed: /etc/init.d/S99audiobridge (auto-start)"

echo ""
echo "== Done. =="
echo "REBOOT now to activate the USB audio device:   reboot"
echo "After reboot, open:   https://<this-nanokvm-ip>:8080"
echo "(accept the one-time self-signed certificate warning)"
