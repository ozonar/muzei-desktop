//go:build !windows

package main

import (
	"fmt"
	"log"
)

// setWallpaper устанавливает изображение как обои рабочего стола для не-Windows систем
func setWallpaper(filePath string) error {
	// TODO: реализовать установку обоев для Linux и macOS
	// Для Linux можно использовать gsettings, feh, etc.
	// Для macOS можно использовать osascript
	log.Printf("Установка обоев (заглушка для не-Windows): %s", filePath)
	return fmt.Errorf("установка обоев для данной ОС ещё не реализована")
}
