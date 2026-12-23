; Drajver za ličnu kartu u Chrome-u i Edge-u. Jedini deo koji traži administratora,
; pa je odvojen od instalacije programa. Sa /ukloni briše drajver.
Unicode true
ManifestSupportedOS all
RequestExecutionLevel admin
SilentInstall silent
SetCompressor /SOLID lzma
!include x64.nsh
!include LogicLib.nsh
!include FileFunc.nsh

!define DLL "$SYSDIR\racunbox-kartica.dll"

Name "RačunBox Potpis, drajver za ličnu kartu"
OutFile "..\..\bin\Drajver.exe"
Icon "icon.ico"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "RačunBox Potpis"
VIAddVersionKey "FileDescription" "RačunBox Potpis, drajver za ličnu kartu"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "RačunBox (racunbox.rs)"

Section
  SetRegView 64
  ${DisableX64FSRedirection} ; drajver ide u pravi, 64-bitni System32
  nsExec::Exec '"$SYSDIR\net.exe" stop CertPropSvc /y'
  Pop $0

  ${If} ${FileExists} "${DLL}"
    ExecWait '"$SYSDIR\regsvr32.exe" /s /u "${DLL}"'
    Delete "${DLL}"
    ${If} ${FileExists} "${DLL}" ; otvoren browser ga još koristi
      System::Call 'kernel32::GetTickCount()i.r1'
      Rename "${DLL}" "${DLL}.$1.old"
      Delete /REBOOTOK "${DLL}.$1.old"
    ${EndIf}
  ${EndIf}

  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/ukloni" $1
  ${If} ${Errors}
    ClearErrors
    File "/oname=${DLL}" "..\..\bin\racunbox-kartica.dll"
    ${If} ${Errors}
      StrCpy $2 1
    ${Else}
      ExecWait '"$SYSDIR\regsvr32.exe" /s "${DLL}"' $2
    ${EndIf}
    SetErrorLevel $2
  ${EndIf}

  ; Ovaj servis predaje sertifikat Windows-u. Posle pokretanja ponovo pregleda čitače.
  nsExec::Exec '"$SYSDIR\net.exe" start CertPropSvc'
  Pop $0
  ${EnableX64FSRedirection}
SectionEnd
