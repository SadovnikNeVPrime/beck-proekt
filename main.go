package main

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// --- Структуры данных ---

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Stream      bool      `json:"stream"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Temperature float64   `json:"temperature,omitempty"` // Добавили температуру
	TopP        float64   `json:"top_p,omitempty"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type AnalyzeRequest struct {
	Teks string `json:"teks"`
	Fz   string `json:"fz"`
}

type AnalyzeResponse struct {
	Result string `json:"result"`
}

type ChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// --- Main ---

func main() {
	// Добавляем таймауты для безопасности сервера
	server := &http.Server{
		Addr:         ":8080",
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 60 * time.Second, // Даем больше времени на ответ от ИИ
		Handler:      nil,
	}

	http.Handle("/", http.FileServer(http.Dir("./static")))
	http.HandleFunc("/analyze", analyzeHandler)

	fmt.Println("🚀 Сервер запущен: http://localhost:8080/analyze")
	if err := server.ListenAndServe(); err != nil {
		fmt.Printf("Ошибка запуска сервера: %v\n", err)
	}
}

// --- Handlers ---

func analyzeHandler(w http.ResponseWriter, r *http.Request) {
	// CORS Headers (чтобы фронтенд не ругался)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	var req AnalyzeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// 1. Получаем токен
	accessToken, err := getAccessToken()
	if err != nil {
		fmt.Println("Error getting token:", err)
		http.Error(w, "Failed to get access token: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 2. Делаем запрос к чату
	result, err := makeChatRequest(accessToken, req.Teks, req.Fz)
	if err != nil {
		fmt.Println("Error inside chat request:", err)
		http.Error(w, "Chat API request failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 3. Отдаем результат
	response := AnalyzeResponse{Result: result}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// --- GigaChat Logic ---

func getAccessToken() (string, error) {
	url := "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"
	method := "POST"

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	payload := strings.NewReader("scope=GIGACHAT_API_PERS")

	req, err := http.NewRequest(method, url, payload)
	if err != nil {
		return "", err
	}

	// Генерируем уникальный RqUID для каждого запроса авторизации
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Add("Accept", "application/json")
	req.Header.Add("RqUID", generateUUID())

	// ВАЖНО: В продакшене этот токен нужно хранить в переменных окружения (os.Getenv)
	token := "MDE5YTRhYzAtNTI3Yy03YWRkLThkZDYtNTk4ZmFlZmUyYjY1OjAzZDAyMWYxLWFhMjMtNDQ0Yi1hOWQ5LWY3ZTU5OWMxOGFiNA=="
	req.Header.Add("Authorization", "Basic "+token)

	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", fmt.Errorf("JSON parse error: %v | Body: %s", err, string(body))
	}
	if tokenResp.AccessToken == "" {
		return "", fmt.Errorf("token not received: %s", string(body))
	}
	return tokenResp.AccessToken, nil
}

func makeChatRequest(accessToken, text, fz string) (string, error) {
	url := "https://gigachat.devices.sberbank.ru/api/v1/chat/completions"
	method := "POST"

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{Transport: tr, Timeout: 60 * time.Second}

	// Формируем системный промпт (инструкцию)
	systemInstruction := getSystemPrompt(fz)

	chatReq := ChatRequest{
		Model: "GigaChat", // Или "GigaChat-Pro", если доступно. "GigaChat:1.0.26.20" - устарело.
		Messages: []Message{
			{
				Role:    "system", // Системная роль задает поведение модели
				Content: systemInstruction,
			},
			{
				Role:    "user", // Пользовательская роль передает данные
				Content: text,
			},
		},
		Stream:      false,
		MaxTokens:   2048, // Увеличили лимит, чтобы ответ не обрезался
		Temperature: 0.1,  // Низкая температура для строгости и фактов
	}

	jsonData, err := json.Marshal(chatReq)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(method, url, strings.NewReader(string(jsonData)))
	if err != nil {
		return "", err
	}

	req.Header.Add("Content-Type", "application/json")
	req.Header.Add("Accept", "application/json")
	req.Header.Add("Authorization", "Bearer "+accessToken)
	req.Header.Add("X-Request-ID", generateUUID()) // Уникальный ID запроса

	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}

	// Проверка на ошибки API (не 200 OK)
	if res.StatusCode != 200 {
		return "", fmt.Errorf("API Error: %s | Body: %s", res.Status, string(body))
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return "", err
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("empty response choices")
	}

	return chatResp.Choices[0].Message.Content, nil
}

// Функция генерации промптов
func getSystemPrompt(fz string) string {
	basePrompt := `Ты профессиональный юрист. Твоя задача — проверить текст договора на соответствие законодательству РФ.`

	specificFz := ""
	switch fz {
	case "152":
		specificFz = "ФЗ-152 «О персональных данных»."
	case "149":
		specificFz = "ФЗ-149 «Об информации, информационных технологиях и о защите информации»."
	case "187":
		specificFz = "ФЗ-187 «О безопасности критической информационной инфраструктуры РФ»."
	default:
		specificFz = "действующему законодательству РФ."
	}

	// Мы РАЗРЕШАЕМ markdown, так как модели так легче структурировать ответ.
	// Фронтенд должен уметь отображать Markdown (ReactMarkdown) или просто текст со звездочками.
	return fmt.Sprintf(`%s Проанализируй предоставленный пользователем текст на соответствие %s.
	
Если пункты не подпадают под действие закона, вынеси их отдельно в конец.

Формат ответа (строго соблюдай структуру):
1. **[Пункт договора]**
   🟢 СООТВЕТСТВУЕТ / 🟡 СПОРНО / 🔴 НАРУШЕНИЕ
   *Причина:* краткое юридическое обоснование.

Не пиши лишних вступлений, сразу переходи к анализу пунктов.`, basePrompt, specificFz)
}

// Простая генерация UUID v4 без внешних библиотек
func generateUUID() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano()) // Fallback
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
