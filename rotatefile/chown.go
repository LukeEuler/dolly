//go:build !linux

// Third-party license notice: see ../THIRD_PARTY_NOTICES.
package rotatefile

import (
	"os"
)

func chown(_ string, _ os.FileInfo) error {
	return nil
}
