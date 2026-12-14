//go:build linux

package launcher

func isZombie(pid int) bool {
	fields, ok := readProcStatFields(pid)
	if !ok {
		return false
	}

	return len(fields) > 0 && fields[0] == "Z"
}
