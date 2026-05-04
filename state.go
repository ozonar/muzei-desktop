package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	listsDir      = "lists"
	stateFileName = "state.json"
)

// APIResponse представляет ответ Wikimedia API с списком картинок
type APIResponse struct {
	BatchComplete string `json:"batchcomplete"`
	Continue      struct {
		GCMContinue string `json:"gcmcontinue"`
		Continue    string `json:"continue"`
	} `json:"continue"`
	Query struct {
		Pages map[string]struct {
			PageID          int    `json:"pageid"`
			NS              int    `json:"ns"`
			Title           string `json:"title"`
			ImageRepository string `json:"imagerepository"`
			ImageInfo       []struct {
				URL            string `json:"url"`
				DescriptionURL string `json:"descriptionurl"`
				Mime           string `json:"mime"`
				ExtMetadata    struct {
					DateTime struct {
						Value string `json:"value"`
					} `json:"DateTime"`
					Artist struct {
						Value string `json:"value"`
					} `json:"Artist"`
					LicenseShortName struct {
						Value string `json:"value"`
					} `json:"LicenseShortName"`
				} `json:"extmetadata"`
			} `json:"imageinfo"`
		} `json:"pages"`
	} `json:"query"`
}

// ImageItem представляет одну картинку из списка
type ImageItem struct {
	PageID int    `json:"pageid"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Mime   string `json:"mime"`
	Used   bool   `json:"used"`
}

// ImageList представляет сохранённый список картинок
type ImageList struct {
	ID          string      `json:"id"`          // идентификатор списка (timestamp)
	GCMContinue string      `json:"gcmcontinue"` // токен для продолжения
	Images      []ImageItem `json:"images"`
	CreatedAt   time.Time   `json:"created_at"`
}

// AppState представляет состояние приложения
type AppState struct {
	CurrentListID     string `json:"current_list_id"`
	CurrentIndex      int    `json:"current_index"`       // индекс последней использованной картинки в текущем списке
	LastWallpaper     string `json:"last_wallpaper"`      // путь к последним обоям
	CurrentImageTitle string `json:"current_image_title"` // название текущей картины
}

// ensureDirs создаёт необходимые директории
func ensureDirs() error {
	if err := os.MkdirAll(listsDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию %s: %w", listsDir, err)
	}
	if err := os.MkdirAll(wallpaperDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию %s: %w", wallpaperDir, err)
	}
	return nil
}

// loadState загружает состояние приложения из файла
func loadState() (*AppState, error) {
	statePath := filepath.Join(listsDir, stateFileName)
	data, err := os.ReadFile(statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return &AppState{}, nil
		}
		return nil, err
	}
	var state AppState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

// saveState сохраняет состояние приложения в файл
func saveState(state *AppState) error {
	statePath := filepath.Join(listsDir, stateFileName)
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath, data, 0644)
}

// loadImageList загружает список картинок по ID
func loadImageList(listID string) (*ImageList, error) {
	listPath := filepath.Join(listsDir, listID+".json")
	data, err := os.ReadFile(listPath)
	if err != nil {
		return nil, err
	}
	var list ImageList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return &list, nil
}

// saveImageList сохраняет список картинок
func saveImageList(list *ImageList) error {
	listPath := filepath.Join(listsDir, list.ID+".json")
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(listPath, data, 0644)
}

// fetchImageList запрашивает новый список картинок у API
func fetchImageList(gcmcontinue string) (*ImageList, error) {
	url := fmt.Sprintf("https://commons.wikimedia.org/w/api.php?action=query&format=json&origin=*&generator=categorymembers&gcmtitle=Category:Paintings&gcmtype=file&gcmlimit=50&prop=imageinfo&iiprop=url%%7Cextmetadata%%7Cmime")
	if gcmcontinue != "" {
		url += "&gcmcontinue=" + gcmcontinue
	}

	client := &http.Client{}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MuzeiDesktop/1.0 (https://github.com/yourusername/muzei-desktop)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var apiResp APIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("ошибка парсинга JSON: %v", err)
	}

	// Преобразуем в ImageList
	list := &ImageList{
		ID:          fmt.Sprintf("%d", time.Now().Unix()),
		GCMContinue: apiResp.Continue.GCMContinue,
		Images:      []ImageItem{},
		CreatedAt:   time.Now(),
	}

	for _, page := range apiResp.Query.Pages {
		if len(page.ImageInfo) == 0 {
			continue
		}
		info := page.ImageInfo[0]
		// Пропускаем не-изображения
		if len(info.Mime) > 0 && info.Mime[:5] != "image" {
			continue
		}
		list.Images = append(list.Images, ImageItem{
			PageID: page.PageID,
			Title:  page.Title,
			URL:    info.URL,
			Mime:   info.Mime,
			Used:   false,
		})
	}

	log.Printf("Загружен список из %d картинок, gcmcontinue: %s", len(list.Images), list.GCMContinue)
	return list, nil
}

// getNextImageURL возвращает URL следующей картинки для установки обоев
func getNextImageURL() (string, error) {
	// Загружаем состояние
	state, err := loadState()
	if err != nil {
		return "", fmt.Errorf("ошибка загрузки состояния: %w", err)
	}

	// Если нет текущего списка, загружаем новый
	if state.CurrentListID == "" {
		list, err := fetchImageList("")
		if err != nil {
			return "", fmt.Errorf("ошибка загрузки списка: %w", err)
		}
		if err := saveImageList(list); err != nil {
			return "", fmt.Errorf("ошибка сохранения списка: %w", err)
		}
		state.CurrentListID = list.ID
		state.CurrentIndex = 0
	}

	// Загружаем текущий список
	list, err := loadImageList(state.CurrentListID)
	if err != nil {
		return "", fmt.Errorf("ошибка загрузки списка %s: %w", state.CurrentListID, err)
	}

	// Если текущий индекс превышает количество картинок или все использованы, ищем следующую неиспользованную
	for state.CurrentIndex < len(list.Images) && list.Images[state.CurrentIndex].Used {
		state.CurrentIndex++
	}

	// Если дошли до конца списка, загружаем новый список с gcmcontinue
	if state.CurrentIndex >= len(list.Images) {
		log.Printf("Текущий список исчерпан, загружаем следующий с gcmcontinue=%s", list.GCMContinue)
		newList, err := fetchImageList(list.GCMContinue)
		if err != nil {
			return "", fmt.Errorf("ошибка загрузки следующего списка: %w", err)
		}
		if err := saveImageList(newList); err != nil {
			return "", fmt.Errorf("ошибка сохранения нового списка: %w", err)
		}
		state.CurrentListID = newList.ID
		state.CurrentIndex = 0
		list = newList
	}

	// Получаем картинку
	img := list.Images[state.CurrentIndex]
	img.Used = true
	list.Images[state.CurrentIndex] = img

	// Сохраняем обновлённый список
	if err := saveImageList(list); err != nil {
		return "", fmt.Errorf("ошибка сохранения списка после отметки использованной: %w", err)
	}

	// Сохраняем название картины в состояние
	state.CurrentImageTitle = img.Title
	// Увеличиваем индекс для следующего вызова
	state.CurrentIndex++
	if err := saveState(state); err != nil {
		return "", fmt.Errorf("ошибка сохранения состояния: %w", err)
	}

	log.Printf("Выбрана картинка %d из списка %s: %s", state.CurrentIndex-1, list.ID, img.Title)
	return img.URL, nil
}

// markImageAsUsed отмечает текущую картинку как использованную (если нужно)
func markImageAsUsed(listID string, index int) error {
	list, err := loadImageList(listID)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(list.Images) {
		return fmt.Errorf("неверный индекс")
	}
	list.Images[index].Used = true
	return saveImageList(list)
}

// resetToStart сбрасывает состояние приложения к началу текущего списка
// findFirstListID возвращает ID самого первого списка (с наименьшим ID)
func findFirstListID() (string, error) {
	entries, err := os.ReadDir(listsDir)
	if err != nil {
		return "", err
	}
	var firstID string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := filepath.Ext(name)
		if ext != ".json" {
			continue
		}
		id := name[:len(name)-len(ext)]
		if firstID == "" || id < firstID {
			firstID = id
		}
	}
	if firstID == "" {
		return "", fmt.Errorf("нет сохранённых списков")
	}
	return firstID, nil
}

func resetToStart() error {
	state, err := loadState()
	if err != nil {
		return fmt.Errorf("ошибка загрузки состояния: %w", err)
	}
	// Находим самый первый список
	firstID, err := findFirstListID()
	if err != nil {
		return fmt.Errorf("не удалось найти первый список: %w", err)
	}
	// Загружаем его
	list, err := loadImageList(firstID)
	if err != nil {
		return fmt.Errorf("ошибка загрузки списка %s: %w", firstID, err)
	}
	// Помечаем все картинки в этом списке как неиспользованные
	for i := range list.Images {
		list.Images[i].Used = false
	}
	if err := saveImageList(list); err != nil {
		return fmt.Errorf("ошибка сохранения списка: %w", err)
	}
	// Устанавливаем состояние
	state.CurrentListID = firstID
	state.CurrentIndex = 0
	state.CurrentImageTitle = ""
	if err := saveState(state); err != nil {
		return fmt.Errorf("ошибка сохранения состояния: %w", err)
	}
	log.Printf("Состояние сброшено к первому списку %s, индекс 0", firstID)
	return nil
}
