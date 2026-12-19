# VANTA telepítő app (egyedi, elsődleges)

Go nyelven írt, külső függőség nélküli Windows telepítő a VANTA
böngészőhöz — a régi NSIS telepítő (`../installer.nsi`, tartalék)
helyett. Egyablakos modern felület: fekete ablak, V logó, fehér
haladássáv, magyar státuszszövegek, nincs varázsló.

- `logic.go` — platformfüggetlen telepítési logika (NSIS-szel egyező:
  %LOCALAPPDATA%\VANTA, profil-migráció, programfájlok frissítése,
  eltávolítás profilmegőrzéssel), egységtesztekkel (`logic_test.go`,
  öntelepítés-szimuláció tiszta és migrált profillal).
- `windows.go` — registry, COM parancsikonok (IShellLinkW), futó
  böngésző ellenőrzés, eltávolító önmásolat.
- `gui_windows.go` — nyers Win32/GDI felület, `/uninstall` és `/S`
  (csendes) mód.
- `payload.zip` — a `build/VANTA-PC` stage beágyazva (build.sh
  generálja, gitbe nem kerül).
- `rsrc.syso` — VANTA ikon az exe-ben (akavel/rsrc, Vanta.ico).

Build: `./build.sh` → `your_files/VANTA-Setup.exe`.
