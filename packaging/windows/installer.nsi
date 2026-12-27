Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "WinVer.nsh"

!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\MAImg"
!define WEBVIEW2_KEY "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "MAImg"
OutFile "${OUTPUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\MAImg"
RequestExecutionLevel user
ManifestDPIAware true

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

VIProductVersion "${APP_VERSION}.0"
VIAddVersionKey "ProductName" "MAImg"
VIAddVersionKey "FileDescription" "MAImg Setup (${APP_ARCH})"
VIAddVersionKey "ProductVersion" "${APP_VERSION}"
VIAddVersionKey "FileVersion" "${APP_VERSION}"
VIAddVersionKey "CompanyName" "ModelAI"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 ModelAI. All rights reserved."

Function .onInit
    ${Unless} ${AtLeastWin10}
        MessageBox MB_OK|MB_ICONSTOP "MAImg requires Windows 10 or later." /SD IDOK
        SetErrorLevel 64
        Abort
    ${EndUnless}
    !if "${APP_ARCH}" == "arm64"
        ${Unless} ${IsNativeARM64}
    !else if "${APP_ARCH}" == "amd64"
        ${Unless} ${IsNativeAMD64}
    !else
        !error "Unsupported MAImg architecture"
    !endif
        MessageBox MB_OK|MB_ICONSTOP "Use the MAImg installer for your Windows architecture." /SD IDOK
        SetErrorLevel 65
        Abort
    ${EndUnless}

    SetRegView 64
    ReadRegStr $0 HKCU "${UNINSTALL_KEY}" "InstallLocation"
    ${If} $0 != ""
        StrCpy $INSTDIR $0
    ${EndIf}
FunctionEnd

Function EnsureWebView2
    SetRegView 64
    ReadRegStr $0 HKLM "Software\WOW6432Node\${WEBVIEW2_KEY}" "pv"
    ${If} $0 != ""
    ${AndIf} $0 != "0.0.0.0"
        Return
    ${EndIf}
    ReadRegStr $0 HKCU "Software\${WEBVIEW2_KEY}" "pv"
    ${If} $0 != ""
    ${AndIf} $0 != "0.0.0.0"
        Return
    ${EndIf}

    DetailPrint "Installing the Microsoft Edge WebView2 Runtime"
    InitPluginsDir
    SetOutPath "$PLUGINSDIR"
    File "/oname=WebView2RuntimeSetup.exe" "${RUNTIME_INSTALLER}"
    ClearErrors
    ExecWait '"$PLUGINSDIR\WebView2RuntimeSetup.exe" /silent /install' $0
    ${If} ${Errors}
    ${OrIf} $0 != 0
        MessageBox MB_OK|MB_ICONSTOP "Microsoft Edge WebView2 could not be installed." /SD IDOK
        SetErrorLevel 66
        Abort
    ${EndIf}
FunctionEnd

Section "MAImg"
    Call EnsureWebView2
    SetShellVarContext current
    SetRegView 64
    SetOutPath "$INSTDIR"
    File "/oname=MAImg.exe" "${APP_BINARY}"
    File "/oname=LICENSE" "${LICENSE_FILE}"
    File "/oname=THIRD_PARTY_NOTICES.txt" "${NOTICES_FILE}"
    WriteUninstaller "$INSTDIR\uninstall.exe"
    CreateShortcut "$SMPROGRAMS\MAImg.lnk" "$INSTDIR\MAImg.exe"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "MAImg"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${APP_VERSION}"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "ModelAI"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\MAImg.exe"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '$\"$INSTDIR\uninstall.exe$\"'
    WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
    WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
    SetRegView 64
    SetShellVarContext current
    Delete "$SMPROGRAMS\MAImg.lnk"
    Delete "$INSTDIR\MAImg.exe"
    Delete "$INSTDIR\LICENSE"
    Delete "$INSTDIR\THIRD_PARTY_NOTICES.txt"
    Delete "$INSTDIR\uninstall.exe"
    DeleteRegKey HKCU "${UNINSTALL_KEY}"
    RMDir "$INSTDIR"
SectionEnd
