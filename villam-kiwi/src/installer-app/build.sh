#!/bin/sh
# Build the custom VANTA installer app (Windows amd64 GUI exe).
# Payload is the stage zipped at build time; it is NOT in git.
set -e
cd "$(dirname "$0")"
STAGE=../../build/VANTA-PC
python3 - <<'PY'
import zipfile, os
stage='../../build/VANTA-PC'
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
# Icon + admin manifest resource (akavel/rsrc). rsrc.syso is committed
# (icon + requireAdministrator manifest); regenerate when the manifest
# or icon is newer and the tool is available, else keep the committed one.
if [ ! -f rsrc.syso ] || [ manifest.xml -nt rsrc.syso ] || [ Vanta.ico -nt rsrc.syso ]; then
  for gp in "${GOPATH:-$HOME/go}" "$HOME/workspace/projects/villam-kiwi-pc/build/tools/gopath"; do
    if GOPATH="$gp" GOPROXY=off go run github.com/akavel/rsrc@v0.10.2 -manifest manifest.xml -ico Vanta.ico -o rsrc.syso 2>/dev/null; then
      break
    fi
  done
fi
strings rsrc.syso | grep -q requireAdministrator || { echo "HIBA: admin manifest hianyzik az rsrc.syso-bol"; exit 1; }
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-H windowsgui -s -w" -o ../../../../your_files/VANTA-Setup.exe .
ls -la ../../../../your_files/VANTA-Setup.exe
sha256sum ../../../../your_files/VANTA-Setup.exe
