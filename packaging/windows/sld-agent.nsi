!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"

!ifndef VERSION
  !define VERSION "1.0.0"
!endif
!ifndef OUTDIR
  !define OUTDIR "."
!endif
!ifndef AGENT_EXE
  !error "AGENT_EXE is required"
!endif
!ifndef INSTALL_PS1
  !error "INSTALL_PS1 is required"
!endif

Name "SLD-Network Print Agent"
OutFile "${OUTDIR}\sld-agent-${VERSION}-windows-amd64-setup.exe"
InstallDir "$PROGRAMFILES64\SLD-Agent"
InstallDirRegKey HKLM "Software\SLD-Network\Agent" "InstallDir"
RequestExecutionLevel admin
Unicode true
SetCompressor /SOLID lzma

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Simple Label Designer - Network Edition"
VIAddVersionKey "CompanyName" "CORESYSTEM VN"
VIAddVersionKey "FileDescription" "SLD-Network Print Agent installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 CORESYSTEM VN"
VIAddVersionKey "Comments" "https://github.com/withcoresystem/SLD-Network"

!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Var ConfigFile
Var LogFile

Function LogSetup
  FileOpen $9 "$LogFile" a
  FileWrite $9 "$R1$\r$\n"
  FileClose $9
FunctionEnd

Function .onInit
  StrCpy $ConfigFile "$EXEDIR\agent-config.json"
  StrCpy $LogFile "$TEMP\sld-agent-setup.log"
  FileOpen $9 "$LogFile" w
  FileWrite $9 "SLD agent setup starting$\r$\n"
  FileClose $9

  ${GetParameters} $R0
  StrCpy $R1 "arguments: $R0"
  Call LogSetup
  ${GetOptions} $R0 "/CONFIG=" $R1
  ${IfNot} ${Errors}
    StrCpy $ConfigFile $R1
  ${EndIf}
  StrCpy $R1 "config: $ConfigFile"
  Call LogSetup

  ${IfNot} ${FileExists} "$ConfigFile"
    StrCpy $R1 "ERROR: config file not found"
    Call LogSetup
    IfSilent silent_config_missing
    MessageBox MB_ICONSTOP "agent-config.json not found.$\r$\n$\r$\nDownload it from SLD-Network (New agent) and place it next to this setup, or pass /CONFIG=<path>."
  silent_config_missing:
    SetErrorLevel 2
    Quit
  ${EndIf}

FunctionEnd

Section "Install SLD Network Print Agent"
  SetOutPath "$PLUGINSDIR"
  File "/oname=sld-agent.exe" "${AGENT_EXE}"
  File "/oname=install-agent-windows.ps1" "${INSTALL_PS1}"

  SetOutPath "$INSTDIR"
  DetailPrint "Installing sld-agent service..."
  StrCpy $R1 "running install-agent-windows.ps1"
  Call LogSetup
  ExecWait 'powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\install-agent-windows.ps1" -ConfigFile "$ConfigFile" -Source "$PLUGINSDIR\sld-agent.exe" -InstallDir "$INSTDIR"' $0
  StrCpy $R1 "powershell exit: $0"
  Call LogSetup
  ${If} $0 != 0
    IfSilent silent_install_failed
    MessageBox MB_ICONSTOP "Agent installation failed (exit code $0). See $TEMP\sld-agent-setup.log"
  silent_install_failed:
    SetErrorLevel $0
    Quit
  ${EndIf}

  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "DisplayName" "SLD-Network Print Agent"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "Publisher" "CORESYSTEM VN"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "URLInfoAbout" "https://github.com/withcoresystem/SLD-Network"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "HelpLink" "https://github.com/withcoresystem/SLD-Network/issues"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "Contact" "support@coresystem.vn"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "NoModify" 1
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent" "NoRepair" 1
  WriteRegStr HKLM "Software\SLD-Network\Agent" "InstallDir" "$INSTDIR"
SectionEnd

Section "Uninstall"
  ExecWait 'sc.exe stop sld-agent'
  Sleep 1000
  ExecWait 'sc.exe delete sld-agent'
  Delete "$INSTDIR\uninstall.exe"
  Delete "$INSTDIR\sld-agent.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\sld-agent"
  DeleteRegKey HKLM "Software\SLD-Network\Agent"
  ; Keep C:\ProgramData\SLD-Agent\config.json by default so an admin can inspect it.
SectionEnd
