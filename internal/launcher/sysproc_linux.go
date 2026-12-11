//go:build linux

package launcher

import (
	"fmt"
	"os"
	"strings"
)

func isZombie(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	closeParen := strings.LastIndex(string(data), ")")
	if closeParen < 0 {
		return false
	}
	fields := strings.Fields(string(data[closeParen+1:]))

	return len(fields) > 0 && fields[0] == "Z"
}
