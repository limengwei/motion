//go:build windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// 使用创建窗口时同一个 Wails 加载器探测到的版本，避免自行猜测注册表位置。
func webview2Installed(info application.EnvironmentInfo) bool {
	version, _ := info.PlatformInfo["WebView2"].(string)
	return version != "" && version != "0.0.0.0"
}

// alertMissingWebview2 在没有 WebView2 时用原生消息框引导安装（此时 wails 窗口无法创建）。
func alertMissingWebview2() {
	title, _ := windows.UTF16PtrFromString("Motion 需要 WebView2 Runtime")
	text, _ := windows.UTF16PtrFromString("未检测到 Microsoft WebView2 Runtime，桌面窗口无法创建。\n\n请从 https://developer.microsoft.com/microsoft-edge/webview2/ 安装后重新启动 Motion。")
	windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
}
