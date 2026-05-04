//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	spiSetDeskWallpaper = 0x0014
	spifUpdateINIFile   = 0x01
	spifSendChange      = 0x02
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	systemParametersInfo = user32.NewProc("SystemParametersInfoW")
)

// setWallpaper устанавливает изображение как обои рабочего стола для Windows
func setWallpaper(filePath string) error {
	// Проверяем существование файла
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return fmt.Errorf("файл не существует: %s", filePath)
	}

	// Преобразуем путь в абсолютный
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("ошибка получения абсолютного пути: %w", err)
	}

	// Пытаемся использовать Win32 API
	if err := setWallpaperWin32(absPath); err != nil {
		// Если Win32 API не сработал, пробуем PowerShell
		return setWallpaperPowerShell(absPath)
	}

	return nil
}

// setWallpaperWin32 использует SystemParametersInfoW для установки обоев
func setWallpaperWin32(filePath string) error {
	// Конвертируем строку в UTF-16
	pathPtr, err := syscall.UTF16PtrFromString(filePath)
	if err != nil {
		return err
	}

	// Вызываем SystemParametersInfoW
	ret, _, err := systemParametersInfo.Call(
		uintptr(spiSetDeskWallpaper),
		uintptr(0),
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(spifUpdateINIFile|spifSendChange),
	)

	if ret == 0 {
		return fmt.Errorf("SystemParametersInfoW failed: %v", err)
	}

	return nil
}

// setWallpaperPowerShell использует PowerShell для установки обоев
func setWallpaperPowerShell(filePath string) error {
	// Экранируем путь для PowerShell
	escapedPath := filePath
	// Заменяем обратные слеши на двойные обратные слеши
	// и экранируем кавычки

	// Команда PowerShell для установки обоев
	psScript := fmt.Sprintf(`Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;
public class Wallpaper {
    [DllImport("user32.dll", CharSet = CharSet.Auto)]
    public static extern int SystemParametersInfo(int uAction, int uParam, string lpvParam, int fuWinIni);
}
"@; [Wallpaper]::SystemParametersInfo(20, 0, "%s", 3)`, escapedPath)

	cmd := exec.Command("powershell", "-Command", psScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("PowerShell error: %v, output: %s", err, output)
	}

	return nil
}
