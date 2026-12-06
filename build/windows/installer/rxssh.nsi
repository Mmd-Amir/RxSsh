; RX SSH — Windows Setup (NSIS 3, Unicode, per-user, no admin rights).
;
; Built by scripts\build.ps1, which runs:
;   makensis /INPUTCHARSET UTF8 /DVERSION=1.2.3 /DVERSION4=1.2.3.0
;            "/DSRC_EXE=<abs path to RX SSH.exe>" "/DOUT_FILE=<abs path to Setup>" rxssh.nsi
;
; Design:
;   * Installs for the current user into %LOCALAPPDATA%\Programs\RX SSH, so no
;     UAC prompt is needed and a later Setup can replace the app in place.
;   * Running a newer Setup over an existing install is the update path: same
;     folder, shortcuts refreshed, user data in %APPDATA%\RX SSH untouched.
;   * The uninstaller keeps user data unless the user explicitly asks to remove it.

Unicode true
ManifestDPIAware true
ManifestSupportedOS all
SetCompressor /SOLID lzma
CRCCheck on

!ifndef VERSION
  !define VERSION "1.0.0"
!endif
!ifndef VERSION4
  !define VERSION4 "${VERSION}.0"
!endif
!ifndef SRC_EXE
  !define SRC_EXE "..\..\bin\RX SSH.exe"
!endif
!ifndef OUT_FILE
  !define OUT_FILE "..\..\bin\RX-SSH-Setup-${VERSION}.exe"
!endif

!define PRODUCT     "RX SSH"
!define EXE         "RX SSH.exe"
!define PUBLISHER   "RX SSH"
!define REG_APP     "Software\RX SSH"
!define REG_UNINST  "Software\Microsoft\Windows\CurrentVersion\Uninstall\RXSSH"

Name "${PRODUCT}"
OutFile "${OUT_FILE}"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\RX SSH"
InstallDirRegKey HKCU "${REG_APP}" "InstallDir"
BrandingText "${PRODUCT} ${VERSION}"
ShowInstDetails nevershow
ShowUninstDetails nevershow

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"
!include "WinVer.nsh"

; ------------------------------------------------------------------ look
!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "header.bmp"
!define MUI_ABORTWARNING

; Remember the chosen wizard language for the uninstaller and later updates.
!define MUI_LANGDLL_REGISTRY_ROOT "HKCU"
!define MUI_LANGDLL_REGISTRY_KEY "${REG_APP}"
!define MUI_LANGDLL_REGISTRY_VALUENAME "InstallerLanguage"
!define MUI_LANGDLL_WINDOWTITLE "${PRODUCT}"
!define MUI_LANGDLL_INFO "زبان نصب را انتخاب کنید / Choose the setup language"

; ------------------------------------------------------------------ pages
!define MUI_WELCOMEPAGE_TITLE "$(WelcomeTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(WelcomeText)"
!insertmacro MUI_PAGE_WELCOME
; An update installs into the existing folder, so the folder page is skipped.
!define MUI_PAGE_CUSTOMFUNCTION_PRE SkipDirOnUpdate
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "$(RunNow)"
!define MUI_FINISHPAGE_SHOWREADME ""
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(DesktopShortcut)"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

; First language is the default when the system language is neither.
!insertmacro MUI_LANGUAGE "Farsi"
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_RESERVEFILE_LANGDLL

; ------------------------------------------------------------------ strings
LangString WelcomeTitle ${LANG_FARSI} "به نصب RX SSH خوش آمدید"
LangString WelcomeTitle ${LANG_ENGLISH} "Welcome to RX SSH Setup"
LangString WelcomeText ${LANG_FARSI} "این برنامه RX SSH نسخهٔ ${VERSION} را روی این رایانه نصب می‌کند.$\r$\n$\r$\nRX SSH یک کلاینت SSH و SFTP برای ویندوز است که برای اینترنت ضعیف و ناپایدار ساخته شده.$\r$\n$\r$\nاگر نسخهٔ قبلی نصب است، با همین Setup به‌روز می‌شود و سرورها، تنظیمات و تاریخچهٔ شما حفظ می‌شوند.$\r$\n$\r$\nبرای ادامه «بعدی» را بزنید."
LangString WelcomeText ${LANG_ENGLISH} "This will install RX SSH ${VERSION} on your computer.$\r$\n$\r$\nRX SSH is an SSH and SFTP client for Windows, built for weak and unstable connections.$\r$\n$\r$\nIf an earlier version is installed, this Setup updates it and keeps your servers, settings and history.$\r$\n$\r$\nClick Next to continue."
LangString RunNow ${LANG_FARSI} "اجرای RX SSH"
LangString RunNow ${LANG_ENGLISH} "Run RX SSH"
LangString DesktopShortcut ${LANG_FARSI} "ساخت میانبر روی دسکتاپ"
LangString DesktopShortcut ${LANG_ENGLISH} "Create a desktop shortcut"
LangString AppRunning ${LANG_FARSI} "RX SSH در حال اجراست.$\r$\n$\r$\nبرنامه را ببندید (اگر کنار ساعت ویندوز آیکونش هست، از آنجا «خروج» را بزنید) و سپس «تلاش دوباره» را بزنید."
LangString AppRunning ${LANG_ENGLISH} "RX SSH is running.$\r$\n$\r$\nClose it (if its icon is next to the clock, use Exit there), then click Retry."
LangString NeedsWin10 ${LANG_FARSI} "RX SSH به ویندوز ۱۰ یا ۱۱ نسخهٔ ۶۴ بیتی نیاز دارد."
LangString NeedsWin10 ${LANG_ENGLISH} "RX SSH requires 64-bit Windows 10 or 11."
LangString RemoveData ${LANG_FARSI} "اطلاعات شخصی RX SSH هم حذف شود؟$\r$\n$\r$\nشامل سرورها و رمزهای ذخیره‌شده، تنظیمات، دستورات، تاریخچه، صف انتقال، پشتیبان‌ها و لاگ‌ها:$\r$\n$APPDATA\RX SSH$\r$\n$\r$\nاگر بعداً دوباره نصب می‌کنید «خیر» را بزنید. این کار برگشت‌پذیر نیست."
LangString RemoveData ${LANG_ENGLISH} "Also delete your RX SSH data?$\r$\n$\r$\nThis includes saved servers and passwords, settings, commands, history, the transfer queue, backups and logs:$\r$\n$APPDATA\RX SSH$\r$\n$\r$\nChoose No if you plan to reinstall. This cannot be undone."

; ------------------------------------------------------------------ version info
VIProductVersion "${VERSION4}"
VIFileVersion "${VERSION4}"
VIAddVersionKey /LANG=${LANG_ENGLISH} "ProductName" "${PRODUCT}"
VIAddVersionKey /LANG=${LANG_ENGLISH} "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=${LANG_ENGLISH} "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=${LANG_ENGLISH} "FileDescription" "${PRODUCT} Setup"
VIAddVersionKey /LANG=${LANG_ENGLISH} "CompanyName" "${PUBLISHER}"
VIAddVersionKey /LANG=${LANG_ENGLISH} "LegalCopyright" "Copyright (c) 2026 ${PUBLISHER}"

; ------------------------------------------------------------------ helpers
; A running exe is mapped by Windows and cannot be opened for writing, which
; is a dependency-free way to tell whether RX SSH is still open. Waits a few
; seconds first (the app may be shutting down), then asks the user.
!macro WAIT_APP_CLOSED UN
Function ${UN}WaitAppClosed
  StrCpy $R1 0
  check:
    IfFileExists "$INSTDIR\${EXE}" 0 done
    ClearErrors
    FileOpen $R0 "$INSTDIR\${EXE}" a
    IfErrors busy
    FileClose $R0
    Goto done
  busy:
    IntOp $R1 $R1 + 1
    ${If} $R1 < 10
      Sleep 500
      Goto check
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(AppRunning)" /SD IDCANCEL IDRETRY retry
    Abort
  retry:
    StrCpy $R1 10
    Goto check
  done:
FunctionEnd
!macroend
!insertmacro WAIT_APP_CLOSED ""
!insertmacro WAIT_APP_CLOSED "un."

; Skips the folder page when RX SSH is already installed: the update goes
; into the same folder ($INSTDIR comes from InstallDirRegKey).
Function SkipDirOnUpdate
  ReadRegStr $0 HKCU "${REG_APP}" "InstallDir"
  ${If} $0 != ""
  ${AndIf} ${FileExists} "$0\${EXE}"
    Abort
  ${EndIf}
FunctionEnd

Function CreateDesktopShortcut
  CreateShortcut "$DESKTOP\${PRODUCT}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\${EXE}" 0
FunctionEnd

Function .onInit
  SetShellVarContext current
  !insertmacro MUI_LANGDLL_DISPLAY
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "$(NeedsWin10)" /SD IDOK
    Abort
  ${EndIf}
FunctionEnd

Function un.onInit
  SetShellVarContext current
  !insertmacro MUI_UNGETLANGUAGE
FunctionEnd

; ------------------------------------------------------------------ install
Section "RX SSH" SecMain
  SectionIn RO
  Call WaitAppClosed

  SetOutPath "$INSTDIR"
  SetOverwrite on
  File "/oname=${EXE}" "${SRC_EXE}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  ; Start menu entry is always (re)created; an existing desktop shortcut is
  ; refreshed so it keeps working if the install folder changed.
  CreateShortcut "$SMPROGRAMS\${PRODUCT}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\${EXE}" 0
  ${If} ${FileExists} "$DESKTOP\${PRODUCT}.lnk"
    CreateShortcut "$DESKTOP\${PRODUCT}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\${EXE}" 0
  ${EndIf}

  WriteRegStr HKCU "${REG_APP}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${REG_APP}" "Version" "${VERSION}"

  ; Settings > Apps entry (per-user)
  WriteRegStr HKCU "${REG_UNINST}" "DisplayName" "${PRODUCT}"
  WriteRegStr HKCU "${REG_UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${REG_UNINST}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${REG_UNINST}" "DisplayIcon" "$INSTDIR\${EXE},0"
  WriteRegStr HKCU "${REG_UNINST}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${REG_UNINST}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${REG_UNINST}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${REG_UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${REG_UNINST}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${REG_UNINST}" "EstimatedSize" "$0"
SectionEnd

; ------------------------------------------------------------------ uninstall
Section "Uninstall"
  Call un.WaitAppClosed

  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\${PRODUCT}.lnk"
  Delete "$DESKTOP\${PRODUCT}.lnk"

  DeleteRegKey HKCU "${REG_UNINST}"
  DeleteRegKey HKCU "${REG_APP}"

  ; User data is kept unless the user explicitly says yes (default: No).
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(RemoveData)" /SD IDNO IDNO keep
    RMDir /r "$APPDATA\RX SSH"
  keep:
SectionEnd
