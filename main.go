package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/getlantern/systray"
)

const (
	apiURL         = "https://commons.wikimedia.org/w/api.php?action=query&format=json&origin=*&generator=random&prop=imageinfo&iiprop=url%7Cextmetadata"
	updateInterval = 2 * time.Hour
	wallpaperDir   = "wallpapers"
)

// getWallpaperDir возвращает абсолютный путь к директории для обоев
func getWallpaperDir() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	exeDir := filepath.Dir(exePath)
	return filepath.Join(exeDir, wallpaperDir), nil
}

// getIconPath возвращает путь к файлу иконки
func getIconPath() string {
	exePath, err := os.Executable()
	if err != nil {
		return "favicon.ico"
	}
	exeDir := filepath.Dir(exePath)
	return filepath.Join(exeDir, "favicon.ico")
}

func main() {
	// Создаем необходимые директории
	if err := ensureDirs(); err != nil {
		log.Fatalf("Не удалось создать директории: %v", err)
	}

	// Запускаем системный трей
	systray.Run(onReady, onExit)
}

func onReady() {
	// Устанавливаем иконку
	iconData, err := os.ReadFile("favicon.ico")
	if err != nil {
		log.Printf("Не удалось загрузить иконку: %v", err)
	} else {
		systray.SetIcon(iconData)
	}
	systray.SetTitle("Muzei Desktop")
	systray.SetTooltip("Автоматическая смена обоев из Wikimedia Commons")

	// Добавляем пункты меню
	mCurrentTitle := systray.AddMenuItem("Текущая: (нет)", "")
	mCurrentTitle.Disable()
	mChangeWallpaper := systray.AddMenuItem("Сменить обои", "Загрузить и установить новые обои")
	mReset := systray.AddMenuItem("Начать сначала", "Сбросить состояние к первой картинке")
	mQuit := systray.AddMenuItem("Выйти", "Завершить приложение")

	// Функция обновления заголовка текущей картины
	updateTitle := func() {
		state, err := loadState()
		if err != nil {
			mCurrentTitle.SetTitle("Текущая: ошибка загрузки")
			return
		}
		title := state.CurrentImageTitle
		if title == "" {
			mCurrentTitle.SetTitle("Текущая: (нет)")
		} else {
			// Убираем префикс "File:" если есть
			if len(title) > 5 && title[:5] == "File:" {
				title = title[5:]
			}
			mCurrentTitle.SetTitle("Текущая: " + title)
		}
	}

	// Первоначальное обновление заголовка
	updateTitle()

	// Запускаем периодическое обновление
	go periodicUpdate()

	// Обработчики кликов
	go func() {
		for {
			select {
			case <-mChangeWallpaper.ClickedCh:
				log.Println("Ручной запрос на смену обоев")
				if err := updateWallpaper(); err != nil {
					log.Printf("Ошибка при смене обоев: %v", err)
				} else {
					// После успешной смены обновляем заголовок
					updateTitle()
				}
			case <-mReset.ClickedCh:
				log.Println("Сброс состояния к началу")
				if err := resetToStart(); err != nil {
					log.Printf("Ошибка сброса: %v", err)
				} else {
					updateTitle()
				}
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	log.Println("Выход из приложения")
}

// periodicUpdate запускает обновление обоев каждые 2 часа
func periodicUpdate() {
	ticker := time.NewTicker(updateInterval)
	defer ticker.Stop()

	// Первое обновление при запуске
	if err := updateWallpaper(); err != nil {
		log.Printf("Ошибка при первоначальной смене обоев: %v", err)
	}

	for range ticker.C {
		log.Println("Автоматическое обновление обоев")
		if err := updateWallpaper(); err != nil {
			log.Printf("Ошибка при автоматической смене обоев: %v", err)
		}
	}
}

// updateWallpaper выполняет весь процесс: запрос API, загрузка изображения, установка обоев
func updateWallpaper() error {
	// 1. Получение URL изображения из API
	imageURL, err := getNextImageURL()
	if err != nil {
		return fmt.Errorf("ошибка получения URL изображения: %w", err)
	}

	// 2. Загрузка изображения
	filePath, err := downloadImage(imageURL)
	if err != nil {
		return fmt.Errorf("ошибка загрузки изображения: %w", err)
	}

	// 3. Установка обоев
	if err := setWallpaper(filePath); err != nil {
		return fmt.Errorf("ошибка установки обоев: %w", err)
	}

	log.Printf("Обои успешно обновлены: %s", filePath)
	return nil
}

// downloadImage загружает изображение по URL и сохраняет в локальную директорию
func downloadImage(url string) (string, error) {
	client := &http.Client{}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	// Устанавливаем User-Agent как требуется политикой Wikimedia
	req.Header.Set("User-Agent", "MuzeiDesktop/1.0 (https://github.com/yourusername/muzei-desktop)")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	// Проверяем, что ответ является изображением (не HTML)
	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "image/") {
		body, _ := io.ReadAll(resp.Body)
		if len(body) > 200 {
			body = body[:200]
		}
		return "", fmt.Errorf("ответ не является изображением (Content-Type: %s): %s", contentType, string(body))
	}

	// Получаем директорию для обоев
	wallpaperPath, err := getWallpaperDir()
	if err != nil {
		return "", fmt.Errorf("ошибка получения директории обоев: %w", err)
	}

	// Генерируем имя файла на основе текущего времени
	filename := fmt.Sprintf("wallpaper_%d.jpg", time.Now().Unix())
	filePath := filepath.Join(wallpaperPath, filename)

	out, err := os.Create(filePath)
	if err != nil {
		return "", err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return "", err
	}

	return filePath, nil
}
