; VANTA PC installer (formerly Villám Kiwi) - per-user, no admin, like Chrome
Unicode True
RequestExecutionLevel user
SetCompressor zlib

!include "MUI2.nsh"
!include "nsDialogs.nsh"
!include "LogicLib.nsh"
!include "WinMessages.nsh"

!define APPNAME "VANTA"
!define APPVERSION "0.23.4.1"
!define STAGE "..\build\VANTA-PC"

Name "${APPNAME}"
OutFile "..\..\..\your_files\VANTA-Setup.exe"
InstallDir "$LOCALAPPDATA\VANTA"
InstallDirRegKey HKCU "Software\VANTA" "InstallDir"
BrandingText "${APPNAME} - Chromium 159, teljes uBlock Origin, sötét mód"

!define MUI_ICON "${STAGE}\Vanta.ico"
!define MUI_UNICON "${STAGE}\Vanta.ico"
!define MUI_ABORTWARNING
; Modern one-window VANTA look, Chrome-style but black: no wizard,
; installation starts immediately on the progress page and advances
; by itself to the custom finish page. NSIS/MUI2 limits: the window
; frame and buttons stay native Windows controls (their colours
; cannot be themed), everything inside is black/white VANTA.
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_BITMAP "installer-header.bmp"
!define MUI_WELCOMEFINISHPAGE_BITMAP "installer-welcome.bmp"
!define MUI_BGCOLOR "000000"
!define MUI_TEXTCOLOR "FFFFFF"
!define MUI_INSTFILESPAGE_COLORS "FFFFFF 000000"
!define MUI_INSTFILESPAGE_PROGRESSBAR "smooth"
!define MUI_INSTFILESPAGE_FINISHHEADER_TEXT "VANTA"
!define MUI_INSTFILESPAGE_FINISHHEADER_SUBTEXT "Telepítés kész"
!define MUI_PAGE_CUSTOMFUNCTION_SHOW InstFilesShow
!define MUI_CUSTOMFUNCTION_GUIINIT VantaGuiInit
ShowInstDetails nevershow
ShowUninstDetails nevershow

!insertmacro MUI_PAGE_INSTFILES
Page custom FinishPageCreate FinishPageLeave

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH

!insertmacro MUI_LANGUAGE "Hungarian"
!insertmacro MUI_LANGUAGE "English"

VIProductVersion "0.23.4.1"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "FileDescription" "${APPNAME} telepítő"
VIAddVersionKey "FileVersion" "${APPVERSION}"
VIAddVersionKey "ProductVersion" "${APPVERSION}"
VIAddVersionKey "CompanyName" "Szaby"
VIAddVersionKey "LegalCopyright" "Szaby"

Var FinishLaunchCheckbox
Var FinishDialog

Function VantaGuiInit
  SetCtlColors $HWNDPARENT 0xFFFFFF 0x000000
FunctionEnd

Function InstFilesShow
  ; Black page, white text; hide Back (one-window flow, no wizard).
  SetCtlColors $HWNDPARENT 0xFFFFFF 0x000000
  GetDlgItem $0 $HWNDPARENT 3
  ShowWindow $0 0
  FindWindow $0 "#32770" "" $HWNDPARENT
  SetCtlColors $0 0xFFFFFF 0x000000
  GetDlgItem $1 $0 1006
  SetCtlColors $1 0xFFFFFF 0x000000
  GetDlgItem $1 $0 1016
  SetCtlColors $1 0xFFFFFF 0x000000
FunctionEnd

Function FinishPageCreate
  nsDialogs::Create 1018
  Pop $FinishDialog
  ${If} $FinishDialog == error
    Abort
  ${EndIf}
  SetCtlColors $FinishDialog 0xFFFFFF 0x000000
  ${NSD_CreateBitmap} 115u 2u 70u 70u ""
  Pop $0
  ${NSD_SetImage} $0 "$PLUGINSDIR\installer-logo.bmp" $1
  ${NSD_CreateLabel} 0u 76u 300u 22u "VANTA kész"
  Pop $0
  ${NSD_AddStyle} $0 ${SS_CENTER}
  CreateFont $1 "Segoe UI" 20 700
  SendMessage $0 ${WM_SETFONT} $1 1
  SetCtlColors $0 0xFFFFFF 0x000000
  ${NSD_CreateLabel} 0u 102u 300u 26u "Gyors. Sötét. Reklám nélkül.$\r$\nChromium 159, teljes uBlock Origin, sötét weboldalak, saját DNS."
  Pop $0
  ${NSD_AddStyle} $0 ${SS_CENTER}
  SetCtlColors $0 0xC8C8C8 0x000000
  ${NSD_CreateCheckbox} 0u 134u 300u 14u "VANTA indítása"
  Pop $FinishLaunchCheckbox
  SetCtlColors $FinishLaunchCheckbox 0xFFFFFF 0x000000
  ${NSD_Check} $FinishLaunchCheckbox
  nsDialogs::Show
  ${NSD_FreeImage} $1
FunctionEnd

Function FinishPageLeave
  ${NSD_GetState} $FinishLaunchCheckbox $0
  ${If} $0 == ${BST_CHECKED}
    Exec '"$INSTDIR\Vanta.exe"'
  ${EndIf}
FunctionEnd

Function .onInit
  InitPluginsDir
  File /oname=$PLUGINSDIR\installer-logo.bmp "installer-logo.bmp"
FunctionEnd

Section "VANTA" SecMain
  ; A running browser locks VantaBrowser.exe/chrome.dll, and the
  ; install would fail mid-copy with a raw file error. Ask in plain
  ; Hungarian instead, before touching anything.
  check_running:
    IfFileExists "$INSTDIR\Browser\VantaBrowser.exe" 0 browser_not_running
    ClearErrors
    FileOpen $0 "$INSTDIR\Browser\VantaBrowser.exe" a
    IfErrors browser_running
    FileClose $0
    Goto browser_not_running
  browser_running:
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "A VANTA (vagy a régi Villám Kiwi) még fut, ezért a fájljai nem írhatók felül.$\r$\n$\r$\nZárd be teljesen a böngészőt (minden ablakát), utána nyomd meg az Ismét gombot. A profilod, beállításaid és szűrőid megmaradnak." IDRETRY check_running
    Abort
  browser_not_running:
  check_old_running:
    IfFileExists "$LOCALAPPDATA\VillamKiwi\Browser\VillamKiwiBrowser.exe" 0 old_not_running
    ClearErrors
    FileOpen $0 "$LOCALAPPDATA\VillamKiwi\Browser\VillamKiwiBrowser.exe" a
    IfErrors old_running
    FileClose $0
    Goto old_not_running
  old_running:
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "A régi Villám Kiwi még fut, ezért a profilod nem másolható át.$\r$\n$\r$\nZárd be teljesen a böngészőt (minden ablakát), utána nyomd meg az Ismét gombot. A profilod, beállításaid és szűrőid megmaradnak." IDRETRY check_old_running
    Abort
  old_not_running:

  DetailPrint "VANTA telepítése…"
  SetOutPath "$INSTDIR"
  File "${STAGE}\Vanta.exe"
  File "${STAGE}\AdGuard bekapcsolasa.exe"
  File "${STAGE}\Bitwarden bekapcsolasa.exe"
  File "${STAGE}\Vanta-Gaming.exe"
  File "${STAGE}\Vanta.ico"
  File "${STAGE}\Vanta.png"
  File "${STAGE}\OLVASD-EL.txt"
  File "${STAGE}\VERZIO.txt"
  File "${STAGE}\Frissites.ps1"

  DetailPrint "Böngészőmotor és bővítmények telepítése…"
  ; Program files: always refreshed on reinstall/update
  RMDir /r "$INSTDIR\Browser"
  RMDir /r "$INSTDIR\Extensions"
  RMDir /r "$INSTDIR\Szurok"
  SetOutPath "$INSTDIR"
  File /r "${STAGE}\Browser"
  File /r "${STAGE}\Extensions"
  File /r "${STAGE}\Szurok"

  ; Profile: never overwrite user data. If this is the first VANTA
  ; install and a Villám Kiwi profile exists, migrate (copy) it so
  ; settings, filters and logins carry over. The old folder is left
  ; in place as a backup.
  DetailPrint "Profil átköltöztetése…"
  IfFileExists "$INSTDIR\Profile\*.*" profile_done 0
    IfFileExists "$LOCALAPPDATA\VillamKiwi\Profile\*.*" 0 fresh_profile
      CreateDirectory "$INSTDIR\Profile"
      CopyFiles /SILENT "$LOCALAPPDATA\VillamKiwi\Profile\*.*" "$INSTDIR\Profile"
      Goto profile_done
    fresh_profile:
    SetOutPath "$INSTDIR"
    File /r "${STAGE}\Profile"
  profile_done:

  DetailPrint "Parancsikonok létrehozása…"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  ; Remove old Villám Kiwi shortcuts so only VANTA remains visible
  Delete "$DESKTOP\Villám Kiwi.lnk"
  Delete "$DESKTOP\Villám Kiwi Gaming.lnk"
  RMDir /r "$SMPROGRAMS\Villám Kiwi"
  CreateShortcut "$DESKTOP\VANTA.lnk" "$INSTDIR\Vanta.exe" "" "$INSTDIR\Vanta.ico"
  CreateDirectory "$SMPROGRAMS\VANTA"
  CreateShortcut "$SMPROGRAMS\VANTA\VANTA.lnk" "$INSTDIR\Vanta.exe" "" "$INSTDIR\Vanta.ico"
  CreateShortcut "$DESKTOP\VANTA Gaming.lnk" "$INSTDIR\Vanta-Gaming.exe" "" "$INSTDIR\Vanta.ico"
  CreateShortcut "$SMPROGRAMS\VANTA\VANTA Gaming.lnk" "$INSTDIR\Vanta-Gaming.exe" "" "$INSTDIR\Vanta.ico"
  CreateShortcut "$SMPROGRAMS\VANTA\AdGuard bekapcsolása.lnk" "$INSTDIR\AdGuard bekapcsolasa.exe" "" "$INSTDIR\Vanta.ico"
  CreateShortcut "$SMPROGRAMS\VANTA\VANTA Jelszóval.lnk" "$INSTDIR\Bitwarden bekapcsolasa.exe" "" "$INSTDIR\Vanta.ico"
  CreateShortcut "$SMPROGRAMS\VANTA\Eltávolítás.lnk" "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "Software\VANTA" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "DisplayIcon" "$INSTDIR\Vanta.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "DisplayVersion" "${APPVERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "Publisher" "Szaby"
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "EstimatedSize" 565016
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA" "NoRepair" 1
  DetailPrint "Kész."
  ; Advance to the finish page by itself (Chrome-style one click).
  SendMessage $HWNDPARENT ${WM_COMMAND} 1 0
SectionEnd

Section "Uninstall"
  ; Program files removed; Profile folder is KEPT on purpose (user data)
  RMDir /r "$INSTDIR\Browser"
  RMDir /r "$INSTDIR\Extensions"
  RMDir /r "$INSTDIR\Szurok"
  Delete "$INSTDIR\Vanta.exe"
  Delete "$INSTDIR\AdGuard bekapcsolasa.exe"
  Delete "$INSTDIR\Bitwarden bekapcsolasa.exe"
  Delete "$INSTDIR\Vanta-Gaming.exe"
  Delete "$INSTDIR\Vanta.ico"
  Delete "$INSTDIR\Vanta.png"
  Delete "$INSTDIR\OLVASD-EL.txt"
  Delete "$INSTDIR\VERZIO.txt"
  Delete "$INSTDIR\Frissites.ps1"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$DESKTOP\VANTA.lnk"
  Delete "$DESKTOP\VANTA Gaming.lnk"
  RMDir /r "$SMPROGRAMS\VANTA"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VANTA"
  DeleteRegKey HKCU "Software\VANTA"
  ; Removes install dir only if empty (Profile kept => dir stays with Profile)
  RMDir "$INSTDIR"
SectionEnd
