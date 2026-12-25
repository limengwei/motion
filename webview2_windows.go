//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// webview2KeyPaths 允许测试替换为独立注册表位置。
var webview2KeyPaths = []string{
	`SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9FC1F64}`,
	`SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9FC1F64}`,
}

// webview2Installed 检测本机是否装有 WebView2 Runtime（按 EdgeUpdate 客户端登记的 pvda 版本）。
func webview2Installed() bool {
	for _, path := range webview2KeyPaths {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		version, _, err := key.GetStringValue("pvda")
		key.Close()
		if err == nil && version != "" {
			return true
		}
	}
	return false
}

// alertMissingWebview2 在没有 WebView2 时用原生消息框引导安装（此时 wails 窗口无法创建）。
func alertMissingWebview2() {
	title, _ := windows.UTF16PtrFromString("Motion 需要 WebView2 Runtime")
	text, _ := windows.UTF16PtrFromString("未检测到 Microsoft WebView2 Runtime，桌面窗口无法创建。\n\n请从 https://developer.microsoft.com/microsoft-edge/webview2/ 安装后重新启动 Motion。")
	windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
}
