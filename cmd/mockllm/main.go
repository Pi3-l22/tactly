// Command mockllm runs a deterministic OpenAI-compatible server for local
// development and UI testing without a real API key.
//
//	go run ./cmd/mockllm -addr 127.0.0.1:11435
//
// Then add an "OpenAI Compatible" provider in Tactly with base URL
// http://127.0.0.1:11435/v1, any API key and the model "mock-chat".
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/Pi3-l22/tactly/internal/mockllm"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:11435", "listen address")
	delay := flag.Duration("delay", 40*time.Millisecond, "delay between streamed chunks")
	flag.Parse()
	server := &mockllm.Server{Delay: *delay}
	log.Printf("mock LLM listening on http://%s/v1 (model: mock-chat)", *addr)
	if err := http.ListenAndServe(*addr, server); err != nil {
		log.Fatal(err)
	}
}
