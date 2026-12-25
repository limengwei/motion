//go:build !windows

package main

// webview2Installed 非 Windows 平台不依赖 WebView2，恒为可用。
func webview2Installed() bool { return true }

func alertMissingWebview2() {}
