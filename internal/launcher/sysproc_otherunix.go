//go:build unix && !linux

package launcher

// На не-linux unix зомби не отслеживаем: kill(pid,0) достаточно.
func isZombie(_ int) bool { return false }
