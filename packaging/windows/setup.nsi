; Instalacija za Windows 10 i 11: jedan dupli klik. Program ne traži administratora,
; a drajver za karticu (drajver.nsi) traži jednu dozvolu.
Unicode true
ManifestSupportedOS all
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma
!include MUI2.nsh
!include x64.nsh
!include WinVer.nsh
!include LogicLib.nsh

!define APP "RačunBox Potpis"
!define EXE "RacunBox-Potpis.exe"
; Windows u pitanju za dozvolu prikazuje ime fajla. Isto ime je i u kartica_windows.go.
!define DRAJVER "Drajver za ličnu kartu.exe"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\RacunBox-Potpis"
!define WV2 "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${APP}"
OutFile "..\..\dist\RacunBox-Potpis-Setup-${VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\RacunBox Potpis"
BrandingText "racunbox.rs"
AutoCloseWindow true
ShowInstDetails nevershow
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "FileDescription" "${APP}, instalacija"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "RačunBox (racunbox.rs)"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SerbianLatin"

; Aplikacija mora da bude zatvorena da bi se zamenila.
!macro CloseApp un
Function ${un}CloseApp
  ${Do}
    FindWindow $0 "" "${APP}"
    ${If} $0 = 0
      ${Break}
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONINFORMATION "${APP} je otvoren. Zatvorite ga, pa kliknite na Retry." /SD IDCANCEL IDRETRY +2
    Abort
  ${Loop}
FunctionEnd
!macroend
!insertmacro CloseApp ""
!insertmacro CloseApp "un."

Function .onInit
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "Vaša verzija Windows-a nije podržana.$\r$\n$\r$\n${APP} radi na 64-bitnom Windows-u 10 ili 11." /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "Vaš Windows je 32-bitni i nije podržan.$\r$\n$\r$\n${APP} radi samo na 64-bitnom Windows-u 10 ili 11." /SD IDOK
    SetErrorLevel 4
    Quit
  ${EndIf}
FunctionEnd

Section
  Call CloseApp
  SetOutPath "$INSTDIR"
  File "..\..\bin\${EXE}"
  Delete "$INSTDIR\Drajver.exe" ; ime iz probne verzije 1.0.3
  File "/oname=${DRAJVER}" "..\..\bin\Drajver.exe"
  File "/oname=LICENSE.txt" "..\..\LICENSE"
  File /r "..\..\licenses"

  ; WebView2 crta prozor aplikacije. Windows 11 ga ima, a Windows 10 ponekad nema.
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WV2}" "pv"
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "Software\${WV2}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    DetailPrint "Instaliram Microsoft WebView2 (potreban je internet)..."
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2.exe" "..\..\.cache\MicrosoftEdgeWebview2Setup.exe"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install' $1
    ${If} $1 <> 0
      MessageBox MB_OK|MB_ICONEXCLAMATION "Microsoft WebView2 nije instaliran, a bez njega se ${APP} ne otvara.$\r$\n$\r$\nProverite internet vezu, pa ponovo pokrenite ovu instalaciju." /SD IDOK
      SetErrorLevel 5
      Quit
    ${EndIf}
  ${EndIf}

  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}"
  CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXE}"
  WriteUninstaller "$INSTDIR\Ukloni.exe"
  WriteRegStr HKCU "${UNKEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNKEY}" "Publisher" "RačunBox"
  WriteRegStr HKCU "${UNKEY}" "URLInfoAbout" "https://racunbox.rs"
  WriteRegStr HKCU "${UNKEY}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${UNKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\Ukloni.exe"'
  WriteRegStr HKCU "${UNKEY}" "QuietUninstallString" '"$INSTDIR\Ukloni.exe" /S'
  WriteRegDWORD HKCU "${UNKEY}" "EstimatedSize" 26000
  WriteRegDWORD HKCU "${UNKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNKEY}" "NoRepair" 1

  ; Bez dozvole program i dalje radi, a drajver nudi ponovo kad se otvori eUprava.
  DetailPrint "Instaliram drajver za ličnu kartu..."
  ExecShellWait "runas" "$INSTDIR\${DRAJVER}"
  ClearErrors
SectionEnd

Function .onInstSuccess
  ${IfNot} ${Silent}
    Exec '"$INSTDIR\${EXE}"'
  ${EndIf}
FunctionEnd

Section Uninstall
  Call un.CloseApp
  ${If} ${FileExists} "$WINDIR\Sysnative\racunbox-kartica.dll"
    ExecShellWait "runas" "$INSTDIR\${DRAJVER}" "/ukloni"
    ClearErrors
  ${EndIf}
  Delete "$INSTDIR\${DRAJVER}"
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\Ukloni.exe"
  RMDir /r "$INSTDIR\licenses"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNKEY}"
SectionEnd
