package update

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// During the first update after a migration the updater can be running
// from the old UI executable. Windows may keep its image mapped until exit.
// Only the disposable backup in this transaction is eligible for cleanup.
func cleanupStaging(tmp string) {
	if os.RemoveAll(tmp) == nil {
		return
	}
	file := filepath.Join(tmp, "old-SquadPort.exe")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	for _, name := range []string{file, tmp} {
		path, err := windows.UTF16PtrFromString(name)
		if err != nil || windows.MoveFileEx(path, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT) != nil {
			return
		}
	}
}
