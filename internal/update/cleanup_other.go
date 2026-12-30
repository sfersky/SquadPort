//go:build !windows

package update

import "os"

func cleanupStaging(tmp string) { _ = os.RemoveAll(tmp) }
