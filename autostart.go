package main

// 开机自启的注册表位置与值名；测试时替换为独立键路径避免污染真实配置。
var (
	autostartKeyPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartValueName = "Motion"
)

// SetAutostart 开启或关闭开机自启（桌面 service 方法，注册表为权威来源）。
func (s *Studio) SetAutostart(enabled bool) error {
	return setAutostart(enabled)
}

// AutostartEnabled 读取开机自启状态（桌面 service 方法）。
func (s *Studio) AutostartEnabled() (bool, error) {
	return autostartEnabled()
}
