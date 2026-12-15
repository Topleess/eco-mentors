package logger

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitializeCreatesPrivateLogDirectory(t *testing.T) {
	previous := Log
	t.Cleanup(func() { Log = previous })
	dir := filepath.Join(t.TempDir(), "logs")
	if err := Initialize(Config{Level: "info", Environment: "production", LogDir: dir}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode&0o027 != 0 {
		t.Fatalf("log directory mode %04o grants group write or other access", mode)
	}
}
