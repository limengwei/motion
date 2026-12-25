//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// webview2Installed 非 Windows 平台不依赖 WebView2，恒为可用。
func webview2Installed(application.EnvironmentInfo) bool { return true }

func alertMissingWebview2() {}
