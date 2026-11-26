package desktop

import (
	"fastskills/internal/branding"
	"runtime"
)

func trayIcon() []byte { return branding.Icon(32, runtime.GOOS == "darwin") }
