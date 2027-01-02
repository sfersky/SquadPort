package main

import (
	"strings"
	"sync/atomic"
)

// Set before opening a profile. UI preferences only affect this Windows user.
var nativeEnglish atomic.Bool

func native(s string) string {
	if nativeEnglish.Load() {
		return messageEN(s)
	}
	return s
}
func (c *client) english() bool {
	return c.data.Language == "en" || c.data.Language == "" && c.os.systemEnglish
}

// Only localize application messages. Never substitute text in room or user names.
var messages = map[string]string{
	"Поиск узла занял слишком много времени. Проверьте связь с узлом.":                                  "Node search timed out. Test node connectivity.",
	"Конфликт виртуального адреса. Повторите подключение.":                                              "Virtual IP conflict. Reconnect to the room.",
	"Проверьте код. Скопируйте его целиком, начиная с SP1-.":                                            "Check the invitation code. Copy the full code starting with SP1-.",
	"Не удалось открыть ссылку в браузере.":                                                             "Could not open the link in your browser.",
	"Проверьте режим меню.":                                                                             "Invalid sidebar setting.",
	"Проверьте настройку уведомлений.":                                                                  "Invalid notification setting.",
	"Такой комнаты нет.":                                                                                "Room not found.",
	"Название должно содержать от 1 до 32 символов. Допустимы буквы, цифры, пробелы, точка, дефис и _.": "Use 1–32 letters, numbers, spaces, periods, hyphens or underscores.",
	"Проверьте адрес узла или выберите автоматический режим.":                                           "Check the node address or select automatic mode.",
	"Проверка уже идёт.":                                                                                "A check is already in progress.",
	"Название — от 1 до 32 символов. Используйте буквы, цифры, пробелы, точку, дефис или _.":            "Use 1–32 letters, numbers, spaces, periods, hyphens or underscores.",
	"Комната с таким идентификатором уже существует.":                                                   "A room with this ID already exists.",
	"Сохранено 40 комнат. Сначала удалите ненужную.":                                                    "You have 40 saved rooms. Remove a room first.",
	"Сначала отключитесь от комнаты.":                                                                   "Disconnect from the room first.",
	"Дождитесь окончания обновления.":                                                                   "Wait for the update to finish.",
	"Сначала отключитесь от текущей комнаты.":                                                           "Disconnect from your current room first.",
	"Проверьте имя и узел в настройках.":                                                                "Check your name and node in Settings.",
	"Введите имя от 1 до 18 символов без спецсимволов.":                                                 "Enter a name of 1–18 characters without special symbols.",
	"Адрес устарел. Выберите автоматический режим.":                                                     "This address is no longer in use. Choose automatic mode.",
	"Укажите домен или IPv4 и порт, например ":                                                          "Enter a domain or IPv4 address and port, for example ",
	"Команда не поддерживается.":                                                                        "Unsupported action.",
	"Профиль не сохранён. Проверьте доступ к папке приложения.":                                         "Could not save your profile. Check access to the application folder.",
	"Игрок-":           "Player-",
	"В комнате":        "Joined",
	"Вышли из комнаты": "Left",
	"Подключение":      "Joined",
	"Отключение":       "Left",
	"%s и ещё %d":      "%s and %d more",
	"Настройка автозапуска недоступна.":                  "Startup settings are unavailable.",
	"Windows не удалось изменить настройку автозапуска.": "Windows could not change your startup settings.",
	"Открыть SquadPort":        "Open SquadPort",
	"Выйти из SquadPort":       "Quit SquadPort",
	"SquadPort · Открыть окно": "SquadPort · Open window",
	"Не удалось завершить установку. Проверьте версию SquadPort через меню «Пуск».": "Could not complete installation. Check your SquadPort version from the Start menu.",
	"Не удалось передать файлы для установки. Повторите проверку обновлений.":       "Could not transfer the installation files. Check for updates again.",
	"Установка отменена до замены файлов.":                                          "Installation was cancelled before replacing any files.",
	"Обновление установлено. Откройте SquadPort через меню «Пуск».":                 "Update installed. Open SquadPort from the Start menu.",
	"Описание выпуска пока недоступно.":                                             "Release details are not yet available.",
	"Не удалось подтвердить издателя. Обновление заблокировано.":                    "Could not confirm the publisher. Update blocked.",
	"Неверный источник обновлений.":                                                 "Invalid update source.",
	"Выпуск изменился. Проверьте обновления ещё раз.":                               "The release has changed. Check for updates again.",
	"Недопустимый адрес загрузки.":                                                  "Invalid download address.",
	"Неверный адрес GitHub.":                                                        "Invalid GitHub address.",
	"Сервер обновлений недоступен. Проверьте интернет и повторите попытку.":         "Cannot reach the update server. Check your internet connection and try again.",
	"Не найден файл обновления. Установка отменена.":                                "Update file missing. Installation cancelled.",
	"Файл выпуска не удалось загрузить полностью.":                                  "Could not download the complete release file.",
	"Установка": "Installing",
	"Предложение изменилось. Снова проверьте обновления.": "The update has changed. Check for updates again.",
	"Издатель изменился.":                                                                        "The publisher has changed.",
	"Неверный тип файла.":                                                                        "Invalid file type.",
	"Некорректный ключ издателя.":                                                                "Invalid publisher key.",
	"Номер версии должен состоять из четырёх чисел.":                                             "The version must consist of four numbers.",
	"Не удалось прочитать версию SquadPort. Повторите установку.":                                "Could not read the SquadPort version. Reinstall the app.",
	"Укажите владельца и репозиторий через / для GitHub.":                                        "Enter the GitHub owner and repository separated by /.",
	"Описание обновления повреждено или не соответствует издателю.":                              "The update manifest is damaged or does not match the publisher.",
	"Издатель отличается от закреплённого при установке обновлений.":                             "The publisher does not match the one saved during installation.",
	"Не удалось настроить загрузку компонентов Windows.":                                         "Could not configure Windows component loading.",
	"Запустите SquadPort через меню «Пуск».":                                                     "Start SquadPort from the Start menu.",
	"Не удалось открыть окно SquadPort.":                                                         "Could not open the SquadPort window.",
	"Для интерфейса нужен Microsoft Edge WebView2 Runtime. Открыть страницу загрузки Microsoft?": "SquadPort needs Microsoft Edge WebView2 Runtime. Open the Microsoft download page?",
	"Профиль Windows недоступен.":                                                                "Windows profile unavailable.",
	"Не удалось создать папку профиля.":                                                          "Could not create the profile folder.",
	"Не удалось загрузить комнаты из профиля Windows. Сохраните резервную копию файла rooms.dat и проверьте доступ к ": "Could not load rooms from your Windows profile. Back up rooms.dat and check access to ",
	"Не удалось прочитать интерфейс. Повторите установку SquadPort.":                                                   "Could not read the interface. Reinstall SquadPort.",
	"Не удалось запустить WebView2. Переустановите среду Microsoft Edge WebView2 Runtime.":                             "Could not start WebView2. Reinstall Microsoft Edge WebView2 Runtime.",
	"Не удалось открыть интерфейс.":                                                                                    "Could not open the interface.",
	"Участник":   "Member",
	"Через узел": "Relayed",
	"Напрямую":   "Direct",
	"Не удалось создать канал для обновления.":             "Could not create the update channel.",
	"Запуск обновления отменён. Текущая версия сохранена.": "Update cancelled. Your current version was kept.",
	"Модуль обновления не ответил.":                        "The updater did not respond.",
	"Не удалось подтвердить модуль обновления.":            "Could not verify the updater.",
	"Идёт установка.": "Installation in progress.",
	"Не удалось сохранить ключ издателя. Проверьте доступ к профилю Windows.":                            "Could not save the publisher key. Check access to your Windows profile.",
	"Проверьте настройку обновлений.":                                                                    "Invalid update setting.",
	"Не удалось сохранить настройки обновлений.":                                                         "Could not save update preferences.",
	"Снова проверьте наличие обновлений.":                                                                "Check for updates again.",
	"Нет доступа к профилю Windows.":                                                                     "Cannot access the Windows profile.",
	"Не удалось создать локальный канал Windows.":                                                        "Could not create a local Windows channel.",
	"Windows не разрешила создание сетевого адаптера. Проверьте запрос прав и повторите.":                "Windows did not allow the network adapter to be created. Check the permission prompt and try again.",
	"Сетевой модуль не ответил. Повторите подключение.":                                                  "The network module did not respond. Reconnect to the room.",
	"Не удалось проверить сетевой модуль.":                                                               "Could not verify the network module.",
	"Не удалось передать параметры сети.":                                                                "Could not send the network settings.",
	"Соединение с сетевым модулем прервано.":                                                             "Lost connection to the network module.",
	"Компоненты EasyTier не прошли проверку. Повторите установку.":                                       "EasyTier verification failed. Reinstall SquadPort.",
	"Windows не создала сеанс.":                                                                          "Windows could not create a session.",
	"Windows не разрешила запуск отдельного сеанса.":                                                     "Windows did not allow a separate session.",
	"Нет свободного локального порта.":                                                                   "No local port available.",
	"Не удалось запустить EasyTier. Повторите установку и проверьте разрешения Windows.":                 "Could not start EasyTier. Reinstall and check Windows permissions.",
	"Сетевой процесс остановился. Проверьте наличие адаптера Wintun и закройте другие сеансы.":           "Network process stopped. Check the Wintun adapter and close other sessions.",
	"EasyTier не отвечает. Отключитесь и попробуйте ещё раз.":                                            "EasyTier is not responding. Disconnect and try again.",
	"Не получен виртуальный IP. Проверьте, разрешила ли Windows установку адаптера.":                     "No virtual IP assigned. Check whether Windows allowed the adapter installation.",
	"IP получен, но EasyTier пока не видит узел. Откройте «Профиль и сеть» и нажмите «Проверить связь».": "IP assigned, but EasyTier cannot see a node yet. Open Profile and network and select Test connection.",
	"Не удалось проверить тестовые версии. Повторите попытку позже.":                                     "Could not check for preview releases. Try again later.",
	"Метка выпуска не совпадает с подписанной версией. Установка отменена.":                              "Release tag does not match the signed version. Installation cancelled.",
	"Проверьте параметры приложения.":                                                                    "Invalid application settings.",
}
var formats = [][4]string{
	{"Проверка ", " не пройдена. Текущие файлы сохранены.", "Could not verify ", ". Your files are unchanged."},
	{"Сервер обновлений вернул ошибку HTTP ", ".", "The update server returned HTTP error ", "."},
	{"Восстановление не завершено. Копии сохранены в ", ". Повторите установку.", "Recovery is incomplete. Backups are in ", ". Try installing again."},
	{"Обновление отменено, предыдущие файлы восстановлены. ", "", "Update cancelled. Previous files restored. ", ""},
	{"Неверный размер или тип файла ", ".", "Invalid file size or type for ", "."},
	{"Проверка установленного файла ", " не пройдена. Повторите установку с помощью полного установщика.", "Could not verify the installed file ", ". Run the full installer again."},
	{"Укажите домен или IPv4 и порт, например ", "", "Enter a domain or IPv4 address and port, for example ", ""},
	{"Не удалось загрузить комнаты из профиля Windows. Сохраните резервную копию файла rooms.dat и проверьте доступ к ", "", "Could not load rooms from your Windows profile. Back up rooms.dat and check access to ", ""},
}

func memberName(english bool) string {
	if english {
		return messageEN("Участник")
	}
	return "Участник"
}
func messageEN(s string) string {
	if t, ok := messages[s]; ok {
		return t
	}
	for _, f := range formats {
		if len(s) >= len(f[0])+len(f[1]) && strings.HasPrefix(s, f[0]) && strings.HasSuffix(s, f[1]) {
			return f[2] + s[len(f[0]):len(s)-len(f[1])] + f[3]
		}
	}
	return s
}
