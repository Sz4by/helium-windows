; Villám Kiwi PC installer - per-user, no admin, like Chrome
Unicode True
RequestExecutionLevel user
SetCompressor zlib

!include "MUI2.nsh"

!define APPNAME "Villám Kiwi"
!define APPVERSION "0.23.4.1"
!define STAGE "..\build\VillamKiwi-PC-Helium"

Name "${APPNAME}"
OutFile "..\..\..\your_files\VillamKiwi-Setup.exe"
InstallDir "$LOCALAPPDATA\VillamKiwi"
InstallDirRegKey HKCU "Software\VillamKiwi" "InstallDir"
BrandingText "${APPNAME} - Chromium 159, teljes uBlock Origin, Bitwarden"

!define MUI_ICON "${STAGE}\VillamKiwi.ico"
!define MUI_UNICON "${STAGE}\VillamKiwi.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\VillamKiwi.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Villám Kiwi indítása"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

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

Section "Villám Kiwi" SecMain
  SetOutPath "$INSTDIR"
  File "${STAGE}\VillamKiwi.exe"
  File "${STAGE}\AdGuard bekapcsolasa.exe"
  File "${STAGE}\Bitwarden bekapcsolasa.exe"
  File "${STAGE}\VillamKiwi-Gaming.exe"
  File "${STAGE}\VillamKiwi.ico"
  File "${STAGE}\VillamKiwi.png"
  File "${STAGE}\OLVASD-EL.txt"
  File "${STAGE}\VERZIO.txt"
  File "${STAGE}\Frissites.ps1"

  ; Program files: always refreshed on reinstall/update
  RMDir /r "$INSTDIR\Browser"
  RMDir /r "$INSTDIR\Extensions"
  RMDir /r "$INSTDIR\Szurok"
  SetOutPath "$INSTDIR"
  File /r "${STAGE}\Browser"
  File /r "${STAGE}\Extensions"
  File /r "${STAGE}\Szurok"

  ; Profile: install ONLY if none exists - never overwrite user data
  IfFileExists "$INSTDIR\Profile\*.*" profile_done 0
    SetOutPath "$INSTDIR"
    File /r "${STAGE}\Profile"
  profile_done:

  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortcut "$DESKTOP\Villám Kiwi.lnk" "$INSTDIR\VillamKiwi.exe" "" "$INSTDIR\VillamKiwi.ico"
  CreateDirectory "$SMPROGRAMS\Villám Kiwi"
  CreateShortcut "$SMPROGRAMS\Villám Kiwi\Villám Kiwi.lnk" "$INSTDIR\VillamKiwi.exe" "" "$INSTDIR\VillamKiwi.ico"
  CreateShortcut "$DESKTOP\Villám Kiwi Gaming.lnk" "$INSTDIR\VillamKiwi-Gaming.exe" "" "$INSTDIR\VillamKiwi.ico"
  CreateShortcut "$SMPROGRAMS\Villám Kiwi\Villám Kiwi Gaming.lnk" "$INSTDIR\VillamKiwi-Gaming.exe" "" "$INSTDIR\VillamKiwi.ico"
  CreateShortcut "$SMPROGRAMS\Villám Kiwi\AdGuard bekapcsolása.lnk" "$INSTDIR\AdGuard bekapcsolasa.exe" "" "$INSTDIR\VillamKiwi.ico"
  CreateShortcut "$SMPROGRAMS\Villám Kiwi\Villám Kiwi Jelszóval.lnk" "$INSTDIR\Bitwarden bekapcsolasa.exe" "" "$INSTDIR\VillamKiwi.ico"
  CreateShortcut "$SMPROGRAMS\Villám Kiwi\Eltávolítás.lnk" "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "Software\VillamKiwi" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "DisplayIcon" "$INSTDIR\VillamKiwi.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "DisplayVersion" "${APPVERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "Publisher" "Szaby"
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "EstimatedSize" 565016
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi" "NoRepair" 1
SectionEnd

Section "Uninstall"
  ; Program files removed; Profile folder is KEPT on purpose (user data)
  RMDir /r "$INSTDIR\Browser"
  RMDir /r "$INSTDIR\Extensions"
  RMDir /r "$INSTDIR\Szurok"
  Delete "$INSTDIR\VillamKiwi.exe"
  Delete "$INSTDIR\AdGuard bekapcsolasa.exe"
  Delete "$INSTDIR\Bitwarden bekapcsolasa.exe"
  Delete "$INSTDIR\VillamKiwi-Gaming.exe"
  Delete "$INSTDIR\VillamKiwi.ico"
  Delete "$INSTDIR\VillamKiwi.png"
  Delete "$INSTDIR\OLVASD-EL.txt"
  Delete "$INSTDIR\VERZIO.txt"
  Delete "$INSTDIR\Frissites.ps1"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$DESKTOP\Villám Kiwi.lnk"
  Delete "$DESKTOP\Villám Kiwi Gaming.lnk"
  RMDir /r "$SMPROGRAMS\Villám Kiwi"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\VillamKiwi"
  DeleteRegKey HKCU "Software\VillamKiwi"
  ; Removes install dir only if empty (Profile kept => dir stays with Profile)
  RMDir "$INSTDIR"
SectionEnd
