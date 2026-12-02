package ai

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCosineSimilarity(t *testing.T) {
	// Identical vectors -> 1.0
	v1 := []float32{1.0, 2.0, 3.0}
	v2 := []float32{1.0, 2.0, 3.0}
	sim := CosineSimilarity(v1, v2)
	if math.Abs(float64(sim-1.0)) > 1e-4 {
		t.Fatalf("Expected ~1.0, got %f", sim)
	}

	// Orthogonal vectors -> 0.0
	v3 := []float32{1.0, 0.0}
	v4 := []float32{0.0, 1.0}
	sim2 := CosineSimilarity(v3, v4)
	if math.Abs(float64(sim2)) > 1e-4 {
		t.Fatalf("Expected ~0.0, got %f", sim2)
	}

	// Opposite vectors -> -1.0
	v5 := []float32{1.0, 2.0}
	v6 := []float32{-1.0, -2.0}
	sim3 := CosineSimilarity(v5, v6)
	if math.Abs(float64(sim3 - (-1.0))) > 1e-4 {
		t.Fatalf("Expected ~-1.0, got %f", sim3)
	}
}

func TestEmbeddingsSerialization(t *testing.T) {
	vec := []float32{0.123, -0.456, 0.789}
	raw, err := EncodeEmbedding(vec)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	decoded, err := DecodeEmbedding(raw)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if len(decoded) != len(vec) {
		t.Fatalf("Length mismatch: got %d, expected %d", len(decoded), len(vec))
	}
	if math.Abs(float64(decoded[0]-vec[0])) > 1e-4 {
		t.Fatalf("Value mismatch: got %f, expected %f", decoded[0], vec[0])
	}
}

func TestDisabledProvider(t *testing.T) {
	p := NewProvider(ProviderConfig{Provider: "none"})
	_, err := p.Chat(context.Background(), "", []ChatMessage{{Role: "user", Content: "Hello"}})
	if err == nil {
		t.Fatal("Expected error from disabled provider, got nil")
	}
}

type mockProvider struct {
	reply string
	err   error
}

func (m *mockProvider) Name() string { return "mock" }
func (m *mockProvider) Chat(_ context.Context, _ string, _ []ChatMessage) (string, error) {
	return m.reply, m.err
}
func (m *mockProvider) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{0.5, 0.5}
	}
	return out, m.err
}

func TestRAGAndExtractorServices(t *testing.T) {
	rag := NewRAGService(&mockProvider{reply: "Total is 100 EUR (Document #1)."})
	ans, err := rag.ChatWithDocuments(context.Background(), "What is the total?", []DocumentContext{
		{ID: 1, Title: "Invoice", Created: "2026-01-01", Content: "Total: 100 EUR"},
	}, nil)
	if err != nil || ans == "" {
		t.Fatalf("ChatWithDocuments failed: %v", err)
	}

	sum, err := rag.SummarizeDocument(context.Background(), "Invoice", "Some long invoice text")
	if err != nil || sum == "" {
		t.Fatalf("SummarizeDocument failed: %v", err)
	}

	ext := NewExtractorService(&mockProvider{
		reply: "```json\n{\"invoice_number\":\"INV-1\",\"total_amount\":100.0,\"currency\":\"EUR\",\"summary\":\"An invoice\"}\n```",
	})
	meta, err := ext.ExtractMetadata(context.Background(), "Invoice", "INV-1 100 EUR")
	if err != nil {
		t.Fatalf("ExtractMetadata failed: %v", err)
	}
	if meta.InvoiceNumber == nil || *meta.InvoiceNumber != "INV-1" {
		t.Errorf("expected INV-1, got %v", meta.InvoiceNumber)
	}
	if meta.TotalAmount == nil || *meta.TotalAmount != 100.0 {
		t.Errorf("expected 100.0, got %v", meta.TotalAmount)
	}
}

func TestOpenAIAndOllamaProvidersMockHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/chat/completions":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"choices": []map[string]interface{}{
					{"message": map[string]string{"content": "openai-ok"}},
				},
			})
		case "/v1/embeddings":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []map[string]interface{}{
					{"embedding": []float32{0.1, 0.2}},
				},
			})
		case "/api/chat":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"message": map[string]string{"content": "ollama-ok"},
			})
		case "/api/embeddings":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"embedding": []float32{0.3, 0.4},
			})
		}
	}))
	defer srv.Close()

	oai := NewProvider(ProviderConfig{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "gpt-4o-mini"})
	if res, err := oai.Chat(context.Background(), "sys", []ChatMessage{{Role: "user", Content: "hi"}}); err != nil || res != "openai-ok" {
		t.Errorf("OpenAI Chat failed: res=%q err=%v", res, err)
	}
	if emb, err := oai.Embed(context.Background(), []string{"hi"}); err != nil || len(emb) != 1 || len(emb[0]) != 2 {
		t.Errorf("OpenAI Embed failed: emb=%v err=%v", emb, err)
	}

	oll := NewProvider(ProviderConfig{Provider: "ollama", BaseURL: srv.URL, Model: "llama3"})
	if res, err := oll.Chat(context.Background(), "sys", []ChatMessage{{Role: "user", Content: "hi"}}); err != nil || res != "ollama-ok" {
		t.Errorf("Ollama Chat failed: res=%q err=%v", res, err)
	}
	if emb, err := oll.Embed(context.Background(), []string{"hi"}); err != nil || len(emb) != 1 || len(emb[0]) != 2 {
		t.Errorf("Ollama Embed failed: emb=%v err=%v", emb, err)
	}

	// Gemini provider mock
	gemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/models/gemini-2.0-flash:generateContent" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"candidates": []map[string]interface{}{
					{"content": map[string]interface{}{"parts": []map[string]string{{"text": "gemini-ok"}}}},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"embedding": map[string]interface{}{"values": []float32{0.7, 0.8}},
		})
	}))
	defer gemSrv.Close()

	gem := NewProvider(ProviderConfig{Provider: "gemini", BaseURL: gemSrv.URL, APIKey: "gk", Model: "gemini-2.0-flash"})
	if res, err := gem.Chat(context.Background(), "sys", []ChatMessage{{Role: "user", Content: "hi"}}); err != nil || res != "gemini-ok" {
		t.Errorf("Gemini Chat failed: res=%q err=%v", res, err)
	}
	if emb, err := gem.Embed(context.Background(), []string{"hi"}); err != nil || len(emb) != 1 || len(emb[0]) != 2 {
		t.Errorf("Gemini Embed failed: emb=%v err=%v", emb, err)
	}
}

