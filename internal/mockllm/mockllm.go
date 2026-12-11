// Package mockllm is a deterministic OpenAI-compatible server used by tests
// and by contributors who want to run the UI without a real API key:
//
//	go run ./cmd/mockllm
//
// It recognises Tactly's prompts (reply, polish, opener, analysis, screenshot
// recognition, voice distillation, connection test) and answers with plausible
// canned output, streamed token by token.
package mockllm

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// Server is the mock handler.
type Server struct {
	// Delay between streamed chunks.
	Delay time.Duration
	// Calls counts completion requests.
	Calls atomic.Int64
	// Override, when set, replaces the reply for chat-style prompts.
	Override func(system, last string) string
}

type chatRequest struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	} `json:"messages"`
}

func contentText(content any) string {
	switch value := content.(type) {
	case string:
		return value
	case []any:
		var parts []string
		for _, item := range value {
			if part, ok := item.(map[string]any); ok {
				if text, ok := part["text"].(string); ok {
					parts = append(parts, text)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	switch {
	case strings.HasSuffix(r.URL.Path, "/models"):
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{
			map[string]any{"id": "mock-chat"}, map[string]any{"id": "mock-vision"},
		}})
	case strings.HasSuffix(r.URL.Path, "/chat/completions"):
		s.chat(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	n := s.Calls.Add(1)
	if auth := r.Header.Get("Authorization"); auth == "Bearer invalid" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided"}}`))
		return
	}
	var request chatRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, `{"error":{"message":"bad json"}}`, http.StatusBadRequest)
		return
	}
	system, last := "", ""
	for _, message := range request.Messages {
		text := contentText(message.Content)
		if message.Role == "system" {
			system += text + "\n"
		} else if message.Role == "user" {
			last = text
		}
	}
	reply := s.respond(system, last, n)
	if !request.Stream {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": reply}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": len([]rune(system+last)) / 2, "completion_tokens": len([]rune(reply))},
		})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	for _, chunk := range chunks(reply, 3) {
		select {
		case <-r.Context().Done():
			return
		default:
		}
		data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": chunk}}}})
		fmt.Fprintf(w, "data: %s\n\n", data)
		if flusher != nil {
			flusher.Flush()
		}
		if s.Delay > 0 {
			time.Sleep(s.Delay)
		}
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func chunks(text string, size int) []string {
	runes := []rune(text)
	result := []string{}
	for i := 0; i < len(runes); i += size {
		end := min(i+size, len(runes))
		result = append(result, string(runes[i:end]))
	}
	return result
}

func (s *Server) respond(system, last string, n int64) string {
	switch {
	case strings.Contains(system, "Reply with the single word OK"):
		return "OK"
	case strings.Contains(system, "聊天截图识别工具"):
		return `{"contactName":"小雨","messages":[{"speaker":"them","text":"周末有空吗？"},{"speaker":"me","text":"有呀，怎么啦"},{"speaker":"them","text":"想去看那个新上映的电影，一起吗"}]}`
	case strings.Contains(system, "提炼稳定的说话习惯"):
		return `{"summary":"句子偏短，语气轻松，常用“哈哈”收尾，先回应情绪再说事。","preferredWords":["哈哈","好呀"],"avoidWords":["亲爱的"],"sentenceHabits":["先接情绪再回应","少用感叹号"],"allowEmoji":false,"allowDash":false,"maxLines":1,"preferredMin":8,"preferredMax":30}`
	case strings.Contains(system, "沟通顾问"):
		return `{"emotion":"有点疲惫，但愿意和你分享","intent":"想得到理解和一点轻松的陪伴，而不是建议","subtext":"“好累”背后可能是希望你主动关心她今天经历了什么","signals":["主动提起自己的状态","没有提出具体问题"],"suggestions":["先共情她的累，再轻轻问一句今天发生了什么","给一个轻松的小提议，比如早点休息或吃点好的"],"avoid":["直接讲道理或给解决方案","把话题转到自己身上"]}`
	}
	if s.Override != nil {
		if reply := s.Override(system, last); reply != "" {
			return reply
		}
	}
	isEnglish := strings.Contains(system, "输出语言：英文")
	switch {
	case strings.Contains(system, "修复") && strings.Contains(system, "一次且仅一次"):
		if isEnglish {
			return "Got it, I'm here whenever you want to talk."
		}
		return "好，我在呢，想聊的时候随时找我"
	case strings.Contains(system, "当前模式：polish"):
		var task struct {
			Draft string `json:"draft"`
		}
		_ = json.Unmarshal([]byte(last), &task)
		if isEnglish {
			return "Honestly, " + strings.TrimSpace(task.Draft)
		}
		return "说真的，" + strings.TrimSuffix(strings.TrimSpace(task.Draft), "。") + "，你觉得呢"
	case strings.Contains(system, "当前模式：opener"):
		if isEnglish {
			return "Hey, I just saw something that reminded me of you, how's your week going?"
		}
		return "刚看到一家新开的甜品店，第一反应就是想到你，最近忙不忙呀"
	}
	if isEnglish {
		return "Sounds like a long day, want to tell me about it?"
	}
	replies := []string{
		"辛苦啦，今天是不是特别累，早点休息吧",
		"听起来今天不太轻松，要不要先吃点好的犒劳一下自己",
		"抱抱，累了就别硬撑，有什么想吐槽的随时说",
	}
	return replies[int(n)%len(replies)]
}
