//go:build windows

package console

import "golang.org/x/sys/windows"

func EnableUTF8() {
	_ = windows.SetConsoleOutputCP(65001)
	_ = windows.SetConsoleCP(65001)
}
