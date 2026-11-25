Unicode true
RequestExecutionLevel user
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!ifndef PRODUCT_NAME
  !define PRODUCT_NAME "BoltCode"
!endif
!ifndef PRODUCT_KEY
  !define PRODUCT_KEY "BoltCode.Desktop"
!endif
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_KEY}"
!define WEBVIEW_KEY "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${PRODUCT_NAME} ${APP_VERSION}"
OutFile "${SETUP_FILE}"
InstallDir "$LOCALAPPDATA\Programs\${PRODUCT_NAME}"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
VIProductVersion "${APP_NUMERIC_VERSION}"
VIAddVersionKey "ProductName" "${PRODUCT_NAME}"
VIAddVersionKey "FileDescription" "${PRODUCT_NAME} 安装程序"
VIAddVersionKey "FileVersion" "${APP_VERSION}"
VIAddVersionKey "LegalCopyright" "BoltCode contributors"
!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  ${IfNot} ${RunningX64}
    SetErrorLevel 2
    MessageBox MB_OK|MB_ICONSTOP "此安装包需要 64 位 Windows。" /SD IDOK
    Abort
  ${EndIf}
  SetRegView 32
  ReadRegStr $0 HKLM "${WEBVIEW_KEY}" "pv"
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "${WEBVIEW_KEY}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    IfSilent runtime_missing
    MessageBox MB_YESNO|MB_ICONEXCLAMATION "请先安装 Microsoft Edge WebView2 Runtime。是否打开微软下载页面？" IDNO runtime_missing
    ExecShell "open" "https://developer.microsoft.com/microsoft-edge/webview2/"
    runtime_missing:
      SetErrorLevel 2
      Abort
  ${EndIf}
FunctionEnd

Section "BoltCode"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  ClearErrors
  File /oname=BoltCode.new.exe "${APP_FOLDER}\BoltCode.exe"
  IfErrors install_failed
  System::Call 'kernel32::MoveFileExW(w "$INSTDIR\BoltCode.new.exe", w "$INSTDIR\BoltCode.exe", i 9) i .r0'
  StrCmp $0 "0" install_failed
  File "${APP_FOLDER}\LICENSE.txt"
  File "${APP_FOLDER}\noto-sans-sc-OFL.txt"
  File "${APP_FOLDER}\webview2-sdk-LICENSE.txt"
  File "${APP_FOLDER}\webview2-sdk-NOTICE.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateDirectory "$SMPROGRAMS\${PRODUCT_NAME}"
  CreateShortcut "$SMPROGRAMS\${PRODUCT_NAME}\${PRODUCT_NAME}.lnk" "$INSTDIR\BoltCode.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${PRODUCT_NAME}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\BoltCode.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  Goto installed
  install_failed:
    Delete "$INSTDIR\BoltCode.new.exe"
    SetErrorLevel 1
    MessageBox MB_OK|MB_ICONSTOP "无法写入应用文件。请退出正在运行的 BoltCode 或检查安装目录权限，再重试。" /SD IDOK
    Abort
  installed:
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  ClearErrors
  Delete "$INSTDIR\BoltCode.exe"
  IfErrors uninstall_failed
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\noto-sans-sc-OFL.txt"
  Delete "$INSTDIR\webview2-sdk-LICENSE.txt"
  Delete "$INSTDIR\webview2-sdk-NOTICE.txt"
  Delete "$SMPROGRAMS\${PRODUCT_NAME}\${PRODUCT_NAME}.lnk"
  RMDir "$SMPROGRAMS\${PRODUCT_NAME}"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Goto uninstalled
  uninstall_failed:
    SetErrorLevel 1
    MessageBox MB_OK|MB_ICONSTOP "请退出 BoltCode 后重试卸载。" /SD IDOK
    Abort
  uninstalled:
SectionEnd
