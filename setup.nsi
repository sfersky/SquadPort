Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!define REGAPP "Software\Microsoft\Windows\CurrentVersion\Uninstall\SquadPort"
!ifndef RELEASE
!define RELEASE "0.1.1.0"
!endif
!define ARCHIVE "easytier-windows-x86_64-v2.7.2.zip"
Name "SquadPort"
OutFile "dist\SquadPort-Setup-${RELEASE}-x64.exe"
InstallDir "$PROGRAMFILES64\SquadPort"
RequestExecutionLevel admin
ManifestDPIAware true
SetCompressor /SOLID lzma
CRCCheck force
ShowInstDetails show
ShowUninstDetails show
BrandingText "SquadPort  •  0.1.1 RC1  /  x64"
VIProductVersion "${RELEASE}"
VIAddVersionKey /LANG=1049 "ProductName" "SquadPort"
VIAddVersionKey /LANG=1049 "ProductVersion" "${RELEASE}"
VIAddVersionKey /LANG=1049 "FileVersion" "${RELEASE}"
VIAddVersionKey /LANG=1049 "FileDescription" "Мастер установки SquadPort"
VIAddVersionKey /LANG=1049 "LegalCopyright" "SquadPort"
VIAddVersionKey /LANG=1033 "ProductName" "SquadPort"
VIAddVersionKey /LANG=1033 "ProductVersion" "${RELEASE}"
VIAddVersionKey /LANG=1033 "FileVersion" "${RELEASE}"
VIAddVersionKey /LANG=1033 "FileDescription" "SquadPort Setup"
VIAddVersionKey /LANG=1033 "LegalCopyright" "SquadPort"
!define MUI_ICON "art\SquadPort.ico"
!define MUI_UNICON "art\SquadPort.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "art\wizard.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "$(SPWelcome)"
!define MUI_WELCOMEPAGE_TEXT "$(SPIntro)"
!insertmacro MUI_PAGE_WELCOME
!define MUI_COMPONENTSPAGE_TEXT_TOP "$(SPShortcuts)"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "$(SPFinished)"
!define MUI_FINISHPAGE_TEXT "$(SPNextSteps)"
!insertmacro MUI_PAGE_FINISH
!define MUI_UNCONFIRMPAGE_TEXT_TOP "$(SPRemove)"
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Russian"
!insertmacro MUI_RESERVEFILE_LANGDLL

LangString SPWelcome ${LANG_ENGLISH} "Install SquadPort"
LangString SPWelcome ${LANG_RUSSIAN} "Установка SquadPort"
LangString SPIntro ${LANG_ENGLISH} "Connect for gaming and work. This is a preview release.$\r$\n$\r$\nSetup keeps your rooms and checks EasyTier 2.7.2. It downloads missing components from GitHub if needed (about 41 MB). WebView2 is required.$\r$\n$\r$\nConnecting to a room creates a network adapter and requires administrator permission. Auto mode uses two third-party EasyTier community nodes."
LangString SPIntro ${LANG_RUSSIAN} "Общая сеть для игр и работы. Это тестовая версия.$\r$\n$\r$\nМастер сохранит ваши комнаты и проверит файлы EasyTier 2.7.2. При необходимости он загрузит архив с GitHub (около 41 МБ). Требуется WebView2.$\r$\n$\r$\nПодключение к комнате создаёт сетевой адаптер и требует прав администратора. В режиме «Авто» используются два сторонних узла сообщества EasyTier."
LangString SPShortcuts ${LANG_ENGLISH} "Choose whether to add a desktop shortcut. Setup will also create a Start menu shortcut."
LangString SPShortcuts ${LANG_RUSSIAN} "Выберите, нужен ли ярлык на рабочем столе. Ярлык в меню «Пуск» будет создан автоматически."
LangString SPFinished ${LANG_ENGLISH} "SquadPort is installed"
LangString SPFinished ${LANG_RUSSIAN} "SquadPort установлен"
LangString SPNextSteps ${LANG_ENGLISH} "Open SquadPort from the Start menu. Create a room or enter a friend's code, then click Connect.$\r$\n$\r$\nOnly share your code with people you trust. Members may be able to access exposed network services on your computer.$\r$\n$\r$\nKeep SquadPort open while playing."
LangString SPNextSteps ${LANG_RUSSIAN} "Откройте SquadPort через меню «Пуск». Создайте комнату или введите код друга. Затем нажмите «Подключиться».$\r$\n$\r$\nДелитесь кодом только с теми, кому доверяете. Участники могут видеть открытые сетевые службы компьютера.$\r$\n$\r$\nВо время игры оставьте приложение открытым."
LangString SPRemove ${LANG_ENGLISH} "SquadPort and its network components will be removed. Saved rooms will stay in your Windows profile."
LangString SPRemove ${LANG_RUSSIAN} "SquadPort и его сетевые компоненты будут удалены с этого компьютера. Сохранённые комнаты останутся в профиле Windows."
LangString SPQuitFirst ${LANG_ENGLISH} "Quit SquadPort from the system tray or close its window. Then try again."
LangString SPQuitFirst ${LANG_RUSSIAN} "Выйдите из SquadPort через значок в трее или закройте окно. Затем повторите попытку."
LangString SPSystem ${LANG_ENGLISH} "This build requires Windows 10 or 11 on an x64 processor."
LangString SPSystem ${LANG_RUSSIAN} "Для этой сборки нужна Windows 10 или 11 на процессоре x64."
LangString SPCore ${LANG_ENGLISH} "SquadPort and networking"
LangString SPCore ${LANG_RUSSIAN} "SquadPort и сетевой модуль"
LangString SPFetch ${LANG_ENGLISH} "Checking EasyTier and retrieving missing files…"
LangString SPFetch ${LANG_RUSSIAN} "Проверка EasyTier и получение недостающих файлов…"
LangString SPVerified ${LANG_ENGLISH} "Installed components verified. No download needed."
LangString SPVerified ${LANG_RUSSIAN} "Установленные компоненты проверены. Повторная загрузка не нужна."
LangString SPDownloadError ${LANG_ENGLISH} "Could not download EasyTier. Check your internet connection and access to GitHub."
LangString SPDownloadError ${LANG_RUSSIAN} "Не удалось получить EasyTier. Проверьте соединение и доступ к GitHub."
LangString SPArchiveError ${LANG_ENGLISH} "Could not verify or extract EasyTier. Check the archive and available disk space."
LangString SPArchiveError ${LANG_RUSSIAN} "Проверка или распаковка EasyTier не удалась. Проверьте архив и свободное место."
LangString SPRetry ${LANG_ENGLISH} "$2$\r$\n$\r$\nYou can place the official ${ARCHIVE} file next to the installer and try again.$\r$\n$\r$\nError code $0."
LangString SPRetry ${LANG_RUSSIAN} "$2$\r$\n$\r$\nМожно положить официальный файл ${ARCHIVE} рядом с установщиком и повторить попытку.$\r$\n$\r$\nКод ошибки — $0."
LangString SPStopped ${LANG_ENGLISH} "Installation stopped before copying files."
LangString SPStopped ${LANG_RUSSIAN} "Установка прервана до копирования файлов."
LangString SPChecked ${LANG_ENGLISH} "SHA-256 checksums match."
LangString SPChecked ${LANG_RUSSIAN} "Контрольные суммы SHA-256 совпадают."
LangString SPWriteFailed ${LANG_ENGLISH} "Could not write files. Close SquadPort and check available disk space."
LangString SPWriteFailed ${LANG_RUSSIAN} "Не удалось записать файлы. Закройте SquadPort и проверьте свободное место."
LangString SPDesktop ${LANG_ENGLISH} "Desktop shortcut"
LangString SPDesktop ${LANG_RUSSIAN} "Ярлык на рабочем столе"
LangString SPCoreInfo ${LANG_ENGLISH} "Game rooms, EasyTier, virtual network adapter and help."
LangString SPCoreInfo ${LANG_RUSSIAN} "Игровые комнаты, движок EasyTier, виртуальный сетевой адаптер и справка."
LangString SPDesktopInfo ${LANG_ENGLISH} "Adds a SquadPort shortcut to the desktop."
LangString SPDesktopInfo ${LANG_RUSSIAN} "Добавляет ярлык для запуска SquadPort на рабочий стол."
LangString SPRemoveError ${LANG_ENGLISH} "Could not remove all files. Close SquadPort in all Windows sessions and try again."
LangString SPRemoveError ${LANG_RUSSIAN} "Не удалось удалить все файлы. Закройте приложение во всех сеансах Windows и повторите попытку."

!macro InitPaths
  SetRegView 64
  SetShellVarContext all
  StrCpy $INSTDIR "$PROGRAMFILES64\SquadPort"
  checkrunning:
  System::Call 'kernel32::OpenMutexW(i 0x100000, i 0, w "Local\SquadPort.Window.v1") p .r0'
  ${If} $0 != 0
    System::Call 'kernel32::CloseHandle(p r0)'
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(SPQuitFirst)" /SD IDCANCEL IDRETRY checkrunning
    SetErrorLevel 1
    Abort
  ${EndIf}
!macroend

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
  ${IfNot} ${IsNativeAMD64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "$(SPSystem)" /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  !insertmacro InitPaths
FunctionEnd
Function un.onInit
  !insertmacro MUI_LANGDLL_DISPLAY
  !insertmacro InitPaths
FunctionEnd

!macro CopyNetwork FILE
  ClearErrors
  CopyFiles /SILENT "$PLUGINSDIR\network\${FILE}" "$INSTDIR\network"
  IfErrors filefailed
  IfFileExists "$INSTDIR\network\${FILE}" +2
    Goto filefailed
!macroend

Section "$(SPCore)" Core
  SectionIn RO
  AddSize 30148
  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File "dist\Prepare.exe"
  retry:
  DetailPrint "$(SPFetch)"
  nsExec::ExecToStack /TIMEOUT=210000 '"$PLUGINSDIR\Prepare.exe" "$EXEDIR\." "$INSTDIR\network"'
  Pop $0
  Pop $1
  ${If} $0 == "20"
    DetailPrint "$(SPVerified)"
    Goto installclient
  ${EndIf}
  ${If} $0 != "0"
    StrCpy $2 "$(SPDownloadError)"
    ${If} $0 == "13"
      StrCpy $2 "$(SPArchiveError)"
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(SPRetry)" /SD IDCANCEL IDRETRY retry
    SetErrorLevel 2
    Abort "$(SPStopped)"
  ${EndIf}
  DetailPrint "$(SPChecked)"
  SetOutPath "$INSTDIR\network"
  !insertmacro CopyNetwork "easytier-core.exe"
  !insertmacro CopyNetwork "easytier-cli.exe"
  !insertmacro CopyNetwork "Packet.dll"
  !insertmacro CopyNetwork "wintun.dll"
  installclient:
  ClearErrors
  SetOutPath "$INSTDIR"
  File "dist\SquadPort.exe"
  File "dist\SPUpdate.exe"
  File "ui.html"
  File "release.json"
  File "README.txt"
  File "NOTICES.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  IfErrors filefailed
  CreateShortcut "$SMPROGRAMS\SquadPort.lnk" "$INSTDIR\SquadPort.exe"
  WriteRegStr HKLM "${REGAPP}" "DisplayName" "SquadPort"
  WriteRegStr HKLM "${REGAPP}" "DisplayVersion" "0.1.1 RC1"
  WriteRegStr HKLM "${REGAPP}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${REGAPP}" "DisplayIcon" "$INSTDIR\SquadPort.exe,0"
  WriteRegStr HKLM "${REGAPP}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKLM "${REGAPP}" "NoModify" 1
  WriteRegDWORD HKLM "${REGAPP}" "NoRepair" 1
  WriteRegDWORD HKLM "${REGAPP}" "EstimatedSize" 44200
  IfErrors filefailed
  Goto done
  filefailed:
    SetErrorLevel 3
    Abort "$(SPWriteFailed)"
  done:
SectionEnd

Section "$(SPDesktop)" DesktopLink
  SetOutPath "$INSTDIR"
  CreateShortcut "$DESKTOP\SquadPort.lnk" "$INSTDIR\SquadPort.exe"
SectionEnd
!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${Core} "$(SPCoreInfo)"
  !insertmacro MUI_DESCRIPTION_TEXT ${DesktopLink} "$(SPDesktopInfo)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  ClearErrors
  Delete "$INSTDIR\SquadPort.exe"
  Delete "$INSTDIR\SPUpdate.exe"
  Delete "$INSTDIR\ui.html"
  Delete "$INSTDIR\release.json"
  Delete "$INSTDIR\network\easytier-core.exe"
  Delete "$INSTDIR\network\easytier-cli.exe"
  Delete "$INSTDIR\network\Packet.dll"
  Delete "$INSTDIR\network\wintun.dll"
  IfErrors busyfile
  RMDir "$INSTDIR\network"
  Delete "$INSTDIR\publisher.txt"
  Delete "$INSTDIR\README.txt"
  Delete "$INSTDIR\NOTICES.txt"
  Delete "$SMPROGRAMS\SquadPort.lnk"
  Delete "$DESKTOP\SquadPort.lnk"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "SquadPort"
  ClearErrors
  DeleteRegKey HKLM "${REGAPP}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Goto done
  busyfile:
    SetErrorLevel 4
    Abort "$(SPRemoveError)"
  done:
SectionEnd
