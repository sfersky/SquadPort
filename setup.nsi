Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!define REGAPP "Software\Microsoft\Windows\CurrentVersion\Uninstall\SquadPort"
!ifndef RELEASE
!define RELEASE "0.1.0.4"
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
BrandingText "SquadPort  •  ${RELEASE} beta  /  x64"
VIProductVersion "${RELEASE}"
VIAddVersionKey /LANG=1049 "ProductName" "SquadPort"
VIAddVersionKey /LANG=1049 "ProductVersion" "${RELEASE}"
VIAddVersionKey /LANG=1049 "FileVersion" "${RELEASE}"
VIAddVersionKey /LANG=1049 "FileDescription" "Мастер установки SquadPort"
VIAddVersionKey /LANG=1049 "LegalCopyright" "SquadPort"
!define MUI_ICON "art\SquadPort.ico"
!define MUI_UNICON "art\SquadPort.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "art\wizard.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Установка SquadPort"
!define MUI_WELCOMEPAGE_TEXT "Играйте с друзьями в одной виртуальной сети.$\r$\n$\r$\nМастер сохранит ваши комнаты и проверит файлы EasyTier 2.7.2. При необходимости он загрузит архив с GitHub (около 41 МБ). Требуется WebView2.$\r$\n$\r$\nПодключение к комнате создаёт сетевой адаптер и требует прав администратора. В режиме «Авто» используются два сторонних узла сообщества EasyTier."
!insertmacro MUI_PAGE_WELCOME
!define MUI_COMPONENTSPAGE_TEXT_TOP "Выберите, нужен ли ярлык на рабочем столе. Ярлык в меню «Пуск» будет создан автоматически."
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "SquadPort установлен"
!define MUI_FINISHPAGE_TEXT "Откройте SquadPort через меню «Пуск». Создайте комнату или введите код друга. Затем нажмите «Подключиться».$\r$\n$\r$\nДелитесь кодом только с теми, кому доверяете. Участники могут видеть открытые сетевые службы компьютера.$\r$\n$\r$\nВо время игры оставьте приложение открытым."
!insertmacro MUI_PAGE_FINISH
!define MUI_UNCONFIRMPAGE_TEXT_TOP "SquadPort и его сетевые компоненты будут удалены с этого компьютера. Сохранённые комнаты останутся в профиле Windows."
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

!macro InitPaths
  SetRegView 64
  SetShellVarContext all
  StrCpy $INSTDIR "$PROGRAMFILES64\SquadPort"
  checkrunning:
  System::Call 'kernel32::OpenMutexW(i 0x100000, i 0, w "Local\SquadPort.Window.v1") p .r0'
  ${If} $0 != 0
    System::Call 'kernel32::CloseHandle(p r0)'
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Выйдите из SquadPort через значок в трее или закройте окно. Затем повторите попытку." /SD IDCANCEL IDRETRY checkrunning
    SetErrorLevel 1
    Abort
  ${EndIf}
!macroend

Function .onInit
  ${IfNot} ${IsNativeAMD64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "Для этой сборки нужна Windows 10 или 11 на процессоре x64." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  !insertmacro InitPaths
FunctionEnd
Function un.onInit
  !insertmacro InitPaths
FunctionEnd

!macro CopyNetwork FILE
  ClearErrors
  CopyFiles /SILENT "$PLUGINSDIR\network\${FILE}" "$INSTDIR\network"
  IfErrors filefailed
  IfFileExists "$INSTDIR\network\${FILE}" +2
    Goto filefailed
!macroend

Section "SquadPort и сетевой модуль" Core
  SectionIn RO
  AddSize 30148
  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File "dist\Prepare.exe"
  retry:
  DetailPrint "Проверка EasyTier и получение недостающих файлов…"
  nsExec::ExecToStack /TIMEOUT=210000 '"$PLUGINSDIR\Prepare.exe" "$EXEDIR\." "$INSTDIR\network"'
  Pop $0
  Pop $1
  ${If} $0 == "20"
    DetailPrint "Установленные компоненты проверены. Повторная загрузка не нужна."
    Goto installclient
  ${EndIf}
  ${If} $0 != "0"
    StrCpy $2 "Не удалось получить EasyTier. Проверьте соединение и доступ к GitHub."
    ${If} $0 == "13"
      StrCpy $2 "Проверка или распаковка EasyTier не удалась. Проверьте архив и свободное место."
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$2$\r$\n$\r$\nМожно положить официальный файл ${ARCHIVE} рядом с установщиком и повторить попытку.$\r$\n$\r$\nКод ошибки — $0." /SD IDCANCEL IDRETRY retry
    SetErrorLevel 2
    Abort "Установка прервана до копирования файлов."
  ${EndIf}
  DetailPrint "Контрольные суммы SHA-256 совпадают."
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
  WriteRegStr HKLM "${REGAPP}" "DisplayVersion" "${RELEASE}"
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
    Abort "Не удалось записать файлы. Закройте SquadPort и проверьте свободное место."
  done:
SectionEnd

Section "Ярлык на рабочем столе" DesktopLink
  SetOutPath "$INSTDIR"
  CreateShortcut "$DESKTOP\SquadPort.lnk" "$INSTDIR\SquadPort.exe"
SectionEnd
!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${Core} "Игровые комнаты, движок EasyTier, виртуальный сетевой адаптер и справка."
  !insertmacro MUI_DESCRIPTION_TEXT ${DesktopLink} "Добавляет ярлык для запуска SquadPort на рабочий стол."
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
    Abort "Не удалось удалить все файлы. Закройте приложение во всех сеансах Windows и повторите попытку."
  done:
SectionEnd
