#!/bin/sh
# Build VANTA Teszt installer; payload = build/VANTA-Teszt-PC stage.
set -e
cd "$(dirname "$0")"
python3 - <<'PY'
import zipfile, os
stage='../../build/VANTA-Teszt-PC'
files=[]
for root,dirs,fs in os.walk(stage):
    for f in fs:
        full=os.path.join(root,f)
        files.append((full, os.path.relpath(full,stage)))
files.sort()
with zipfile.ZipFile('payload.zip','w',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
    for full,arc in files:
        z.write(full,arc)
print(len(files),'payload files',os.path.getsize('payload.zip'))
PY
strings rsrc.syso | grep -q requireAdministrator || { echo "HIBA: admin manifest hianyzik"; exit 1; }
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-H windowsgui -s -w" -o ../../../../your_files/VANTA-Teszt-Setup.exe .
ls -la ../../../../your_files/VANTA-Teszt-Setup.exe
sha256sum ../../../../your_files/VANTA-Teszt-Setup.exe
