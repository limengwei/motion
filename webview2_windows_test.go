//go:build windows

package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWebView2Installed(t *testing.T) {
	for _, tc := range []struct {
		version any
		want    bool
	}{
		{"159.0.4402.78", true},
		{"159.0.4402.78 beta", true},
		{"", false},
		{"0.0.0.0", false},
		{nil, false},
	} {
		info := application.EnvironmentInfo{PlatformInfo: map[string]any{"WebView2": tc.version}}
		if got := webview2Installed(info); got != tc.want {
			t.Errorf("WebView2 %v: got %t, want %t", tc.version, got, tc.want)
		}
	}
}
