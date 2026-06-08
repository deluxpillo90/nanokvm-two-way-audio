#!/bin/sh
# NanoKVM Two-Way Audio — uninstaller. Run ON the NanoKVM (root): sh uninstall.sh
echo "== Removing NanoKVM Two-Way Audio =="
killall nanokvm-audio 2>/dev/null
rm -f /etc/init.d/S99audiobridge /mnt/data/nanokvm-audio /mnt/data/audio-cert.pem /mnt/data/audio-key.pem

python3 - <<'PYEOF'
import os,re
for p in ("/etc/init.d/S03usbdev","/kvmapp/system/init.d/S03usbdev"):
    if not os.path.exists(p): continue
    s=open(p).read()
    s=re.sub(r"    # USB audio \(UAC1\).*?ln -s functions/uac1.GS0 configs/c.1/\n\n","",s,flags=re.S)
    s=s.replace("true # rndis link disabled to free endpoints for uac1",
                "ln -s functions/rndis.usb0 configs/c.1/")
    open(p,"w").write(s)
    print("  reverted:",p)
PYEOF

echo "Done. Reboot to restore the original USB gadget:   reboot"
