package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

type ChatRequest struct {
	Model     string    `json:"model"`
	Messages  []Message `json:"messages"`
	Stream    bool      `json:"stream"`
	MaxTokens int       `json:"max_tokens,omitempty"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Структуры для API фронтенда
type AnalyzeRequest struct {
	Teks string `json:"teks"`
	Fz   string `json:"fz"` // "152", "149", "187"
}

type AnalyzeResponse struct {
	Result string `json:"result"`
}

func main() {
	// HTTP маршруты
	http.Handle("/", http.FileServer(http.Dir("./static")))
	http.HandleFunc("/analyze", analyzeHandler)

	fmt.Println("🚀 Сервер запущен: http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}

func analyzeHandler(w http.ResponseWriter, r *http.Request) {
	// CORS заголовки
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

	accessToken, err := getAccessToken()
	if err != nil {
		http.Error(w, "Failed to get access token", http.StatusInternalServerError)
		return
	}

	result, err := makeChatRequest(accessToken, req.Teks, req.Fz)
	if err != nil {
		http.Error(w, "Chat API request failed", http.StatusInternalServerError)
		return
	}

	response := AnalyzeResponse{Result: result}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// Получение OAuth токена
func getAccessToken() (string, error) {
	url := "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"
	method := "POST"

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{Transport: tr}
	payload := strings.NewReader("scope=GIGACHAT_API_PERS")

	req, err := http.NewRequest(method, url, payload)
	if err != nil {
		return "", err
	}

	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Add("Accept", "application/json")
	req.Header.Add("RqUID", "6f0b1291-c7f3-43c6-bb2e-9f3efb2dc98e")
	token := "MDE5YTRhYzAtNTI3Yy03YWRkLThkZDYtNTk4ZmFlZmUyYjY1OjcyN2Y2ODM1LTU2NDktNDJkMi05MWFmLTA1ZTJhM2NlOWRmNg=="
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
		return "", err
	}
	if tokenResp.AccessToken == "" {
		return "", fmt.Errorf("token not received")
	}
	return tokenResp.AccessToken, nil
}

type ChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Универсальный запрос для всех ФЗ
func makeChatRequest(accessToken, text, fz string) (string, error) {
	url := "https://gigachat.devices.sberbank.ru/api/v1/chat/completions"
	method := "POST"

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{Transport: tr}

	prompt := getPromptForFz(fz, text)

	chatReq := ChatRequest{
		Model: "GigaChat:1.0.26.20",
		Messages: []Message{
			{
				Role:    "user",
				Content: prompt,
			},
		},
		Stream:    false,
		MaxTokens: 1024,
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
	req.Header.Add("X-Client-ID", "test-client-123")
	req.Header.Add("X-Request-ID", "6f0b1291-c7f3-43c6-bb2e-9f3efb2dc98e")
	req.Header.Add("X-Session-ID", "session-12345")

	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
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

// Промпты для разных ФЗ
// Промпты для разных ФЗ (строго без markdown + светофор со смайликами)
func getPromptForFz(fz, text string) string {
	switch fz {
	case "152":
		return fmt.Sprintf(`Проанализируй текст по ФЗ-152. Если в этом договоре присутствуют пункты не подподающие под действие закона вынеси их отдельно в конец не анализируя и подчерки, что это не подподает под действие закона
ОТВЕЧАЙ ТОЛЬКО в формате светофора: 🟢 ЗЕЛЕНЫЙ - соответствует, 🟡 ЖЕЛТЫЙ - спорно, 🔴 КРАСНЫЙ - нарушение. 
Для каждого пункта пиши: Пункт "текст" - [цвет] причина. 
НЕ ИСПОЛЬЗУЙ **, ###, _, markdown, списки. Только смайлики 🟢🟡🔴 и текст. Текст: %s`, text)
	case "149":
		return fmt.Sprintf(`Проанализируй текст по ФЗ-149. Если в этом договоре присутствуют пункты не подподающие под действие закона вынеси их отдельно в конец не анализируя и подчерки, что это не подподает под действие закона
ОТВЕЧАЙ ТОЛЬКО в формате светофора: 🟢 ЗЕЛЕНЫЙ - соответствует, 🟡 ЖЕЛТЫЙ - спорно, 🔴 КРАСНЫЙ - нарушение. 
Для каждого пункта пиши: Пункт "текст" - [цвет] причина. 
НЕ ИСПОЛЬЗУЙ **, ###, _, markdown, списки. Только смайлики 🟢🟡🔴 и текст. Текст: %s`, text)
	case "187":
		return fmt.Sprintf(`Проанализируй текст по ФЗ-187. Если в этом договоре присутствуют пункты не подподающие под действие закона вынеси их отдельно в конец не анализируя и подчерки, что это не подподает под действие закона 
ОТВЕЧАЙ ТОЛЬКО в формате светофора: 🟢 ЗЕЛЕНЫЙ - соответствует, 🟡 ЖЕЛТЫЙ - спорно, 🔴 КРАСНЫЙ - нарушение. 
Для каждого пункта пиши: Пункт "текст" - [цвет] причина. 
НЕ ИСПОЛЬЗУЙ **, ###, _, markdown, списки. Только смайлики 🟢🟡🔴 и текст. Текст: %s`, text)
	default:
		return fmt.Sprintf(`Проанализируй по законодательству РФ. 
ОТВЕЧАЙ ТОЛЬКО в формате светофора: 🟢 ЗЕЛЕНЫЙ - соответствует, 🟡 ЖЕЛТЫЙ - спорно, 🔴 КРАСНЫЙ - нарушение. 
НЕ ИСПОЛЬЗУЙ **, ###, _, markdown, списки. Только смайлики 🟢🟡🔴 и текст. Текст: %s`, text)
	}
}
