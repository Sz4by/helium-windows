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
# Icon resource (akavel/rsrc); rsrc.syso is committed, regenerate only if missing
if [ ! -f rsrc.syso ]; then
  GOPATH="${GOPATH:-$HOME/go}" GOPROXY=off go run github.com/akavel/rsrc@v0.10.2 -ico Vanta.ico -o rsrc.syso
fi
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-H windowsgui -s -w" -o ../../../../your_files/VANTA-Setup.exe .
ls -la ../../../../your_files/VANTA-Setup.exe
sha256sum ../../../../your_files/VANTA-Setup.exe
