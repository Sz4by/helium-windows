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
- Állapotgép (2026-12-20): telepítés közben nincs gomb, csak
  státusz+haladássáv; hiba esetén Ismét+Bezárás hibaüzenettel;
  kész esetén VANTA indítása+Bezárás. Dupla Ismét nem indít
  második telepítést, régi callbackek eldobódnak.
- `manifest.xml` — requireAdministrator: a telepítő magától kér
  UAC rendszergazdai jogot; a böngésző de-eleváltan (normál
  joggal) indul a befejező oldalról.
- Telepítéskor a profilba is beíródik: Google kereső
  (template+mirror), NetMozi popup-engedély, monochrome
  kiemelő szín; plusz ajánlott (recommended) kereső-policy
  registrybe, mert a Windows a kívülről írt kereső-prefet
  HMAC-tamperként reseteli.
- Automatikus bezárás (2026-12-20): ha a VANTA ablaka zárva, de a
  folyamatai háttérben futnak és zárolják a fájlokat (telepítő
  78%-nál megállt, üzenet nélkül), a telepítő magától bezárja a
  saját folyamatait az install mappából („Futó VANTA bezárása…”,
  WM_CLOSE, majd terminate, zárfelszabadulás-várás), és folytatja
  Ismét nélkül. Más böngészőt/programot nem zár. Hibaállapotban a
  magyar üzenet panelben, soronként rajzolva mindig látszik.
