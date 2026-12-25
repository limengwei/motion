//go:build windows

package main

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestAutostartRegistry(t *testing.T) {
	oldKey, oldName := autostartKeyPath, autostartValueName
	autostartKeyPath = `Software\MotionAutostartTest`
	autostartValueName = "TestMotion"
	defer func() {
		autostartKeyPath, autostartValueName = oldKey, oldName
		registry.DeleteKey(registry.CURRENT_USER, autostartKeyPath)
	}()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, autostartKeyPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	key.Close()

	s := &Studio{}
	if err := s.SetAutostart(true); err != nil {
		t.Fatal(err)
	}
	on, err := s.AutostartEnabled()
	if err != nil || !on {
		t.Fatalf("enabled: %v, %v", on, err)
	}
	if err = s.SetAutostart(false); err != nil {
		t.Fatal(err)
	}
	if on, err = s.AutostartEnabled(); err != nil || on {
		t.Fatalf("disabled: %v, %v", on, err)
	}

	// 键不存在时视为未开启。
	autostartValueName = "Missing"
	if on, err = s.AutostartEnabled(); err != nil || on {
		t.Fatalf("missing value: %v, %v", on, err)
	}
}
