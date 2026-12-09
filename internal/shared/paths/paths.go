package paths

import (
	"os"
	"path/filepath"
)

// PortableDir is set at startup by the portable executable.
var PortableDir string

func DataDir() string {
	if PortableDir != "" {
		return PortableDir
	}
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "ZapretAuto")
}

func ReleasesDir() string        { return filepath.Join(DataDir(), "releases") }
func ReleaseDir(v string) string { return filepath.Join(ReleasesDir(), v) }
func ConfigPath() string         { return filepath.Join(DataDir(), "config.json") }
func StatePath() string          { return filepath.Join(DataDir(), "state.json") }
func LogPath() string            { return filepath.Join(DataDir(), "zapretauto.log") }
func InstalledExe() string       { return filepath.Join(DataDir(), "ZapretAuto.exe") }
