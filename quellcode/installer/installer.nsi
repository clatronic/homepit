; Installer for HomePit. Build: see build.sh. It installs for the current user, without administrator rights.
Unicode true
!include MUI2.nsh
!include FileFunc.nsh
!define NAME "HomePit"
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\FlyPadRemote"
!define RUN "Software\Microsoft\Windows\CurrentVersion\Run"
Name "${NAME}"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\flyPad Remote" ; the folders keep the first name of the program, so an update finds everything
InstallDirRegKey HKCU "${UNINST}" "InstallLocation"
RequestExecutionLevel user
ManifestDPIAware true
BrandingText "HomePit ${VERSION}"
SetCompressor /SOLID lzma
VIProductVersion "${VERSION}.0.0"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "FileDescription" "${NAME} Installation"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "GPL-3.0"
!define MUI_ICON "..\winres\flypad.ico"
!define MUI_UNICON "..\winres\flypad.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "side.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "side.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "header.bmp"
!define MUI_WELCOMEPAGE_TITLE "$(WelcomeTitle)"
!define MUI_FINISHPAGE_TITLE "$(FinishTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(Welcome)$\r$\n$\r$\n$(Before)$\r$\n$\r$\n$(Firewall)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\flypad-remote.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(Run)"
!define MUI_FINISHPAGE_TEXT "$(Finish)$\r$\n$\r$\n$(Later)"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!include "worte.nsh" ; the texts in all languages, made by build.sh

!macro StopRunning
  !define OLDER older${__COUNTER__} ; used more than once in a section
  IfFileExists "$INSTDIR\flypad-remote.exe" 0 ${OLDER}
    nsExec::Exec '"$INSTDIR\flypad-remote.exe" -quit'
    Pop $0
  ${OLDER}: ; cannot be asked to end
  !undef OLDER
  nsExec::Exec 'taskkill /F /IM flypad-remote.exe'
  Pop $0
  ; It saves its settings at once, so it has nothing to lose.
  nsExec::Exec 'taskkill /F /IM Cockpitfenster.exe'
  Pop $0
  Sleep 700
!macroend

Section
  !insertmacro StopRunning
  SetOutPath "$INSTDIR"
  RMDir /r "$INSTDIR\quellcode" ; older versions brought it along, now it is a file of its own
  File "..\..\flypad-remote.exe"
  File "..\..\Cockpitfenster.exe"
  File "..\..\LIESMICH.md"
  File "..\..\LICENSE"
  File "..\cockpitfenster\kopf\LICENSE-YuNet.txt"
  File "..\..\LIZENZEN-DRITTER.txt"
  Delete "$SMPROGRAMS\flyPad Remote.lnk" ; its name until 0.35
  CreateShortcut "$SMPROGRAMS\HomePit.lnk" "$INSTDIR\flypad-remote.exe"
  ; Only the first time. Later the pilot's own choice on the settings page counts.
  ReadRegStr $0 HKCU "${UNINST}" "UninstallString"
  StrCmp $0 "" 0 +2
    WriteRegStr HKCU "${RUN}" "FlyPadRemote" '"$INSTDIR\flypad-remote.exe" -autostart'
  WriteUninstaller "$INSTDIR\Entfernen.exe"
  WriteRegStr HKCU "${UNINST}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\flypad-remote.exe"
  WriteRegStr HKCU "${UNINST}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST}" "UninstallString" '"$INSTDIR\Entfernen.exe"'
  WriteRegStr HKCU "${UNINST}" "QuietUninstallString" '"$INSTDIR\Entfernen.exe" /S'
  WriteRegDWORD HKCU "${UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST}" "NoRepair" 1
  ; HomePit updates itself without the pages above, and nobody could tick there that it starts again.
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/START" $1
  IfErrors +2
    Exec '"$INSTDIR\flypad-remote.exe" -autostart'
SectionEnd

Section "Uninstall"
  ; Looks for the simulator first and then changes nothing. Otherwise it ends HomePit with its windows, puts the aircraft back to
  ; its original and switches the start with Windows off.
  nsExec::Exec '"$INSTDIR\flypad-remote.exe" -uninstall -silent'
  Pop $0
  StrCmp $0 "0" original
    MessageBox MB_ICONEXCLAMATION|MB_YESNO|MB_DEFBUTTON2 "$(Stuck)" /SD IDNO IDYES anyway
    ; HomePit has ended if it was not the simulator that stood in the way. Where it still runs, this does nothing.
    Exec '"$INSTDIR\flypad-remote.exe" -autostart'
    Abort
  anyway:
    ; Its frames would lie over the messages.
    !insertmacro StopRunning
    nsExec::Exec '"$INSTDIR\flypad-remote.exe" -uninstall -silent -force'
    Pop $0
    StrCmp $0 "0" original
      MessageBox MB_ICONEXCLAMATION|MB_OK "$(Left)" /SD IDOK
  original:
  !insertmacro StopRunning
  DeleteRegValue HKCU "${RUN}" "FlyPadRemote"
  Delete "$SMPROGRAMS\HomePit.lnk"
  RMDir /r "$INSTDIR\quellcode"
  Delete "$INSTDIR\flypad-remote.exe"
  Delete "$INSTDIR\Cockpitfenster.exe"
  Delete "$INSTDIR\LIESMICH.md"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\LICENSE-YuNet.txt"
  Delete "$INSTDIR\LIZENZEN-DRITTER.txt"
  Delete "$INSTDIR\Entfernen.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINST}"
  RMDir /r "$LOCALAPPDATA\FlyPadRemote"
  MessageBox MB_ICONQUESTION|MB_YESNO|MB_DEFBUTTON2 "$(Data)" /SD IDNO IDNO done
    RMDir /r "$APPDATA\FlyPadRemote"
  done:
SectionEnd
