package ui

import (
	"os"
	"testing"
)

// TestMain keeps undo copies made by discard tests out of the real cache.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "loretui-test-")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"XDG_CACHE_HOME", "LocalAppData"} {
		os.Setenv(name, dir)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
