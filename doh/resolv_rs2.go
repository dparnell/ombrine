package doh

import (
	"os"
	"path/filepath"
)

// OS/2's resolv.conf is RESOLV2 (or RESOLV), in the folder ETC names.
func init() {
	etc := os.Getenv("ETC")
	if etc == "" {
		etc = `C:\MPTN\ETC`
	}
	resolvConf = filepath.Join(etc, "RESOLV2")
	if _, err := os.Stat(resolvConf); err != nil {
		resolvConf = filepath.Join(etc, "RESOLV")
	}
}
