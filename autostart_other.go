//go:build !windows

package main

import "errors"

func setAutostart(enabled bool) error {
	return errors.New("当前系统不支持开机自启")
}
