package cli

import "path/filepath"

// pidStorePath returns the PID-store path of a configuration: the absolute
// configuration path with the .pids.json suffix appended. It is the single
// construction site of the PID-store file name (FR-009); every subcommand
// that opens the PID store goes through it.
func pidStorePath(configPath string) (string, error) {
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return "", err
	}

	return absPath + ".pids.json", nil
}
