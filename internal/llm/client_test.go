package llm

import (
	"context"
	"testing"
)

func TestMockClient(t *testing.T) {
	mock := NewMockClient([]string{"hello", "world"})

	resp, err := mock.Chat(context.Background(), []Message{
		{Role: "user", Content: "hi"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "hello" {
		t.Errorf("expected 'hello', got '%s'", resp)
	}

	resp, err = mock.Chat(context.Background(), []Message{
		{Role: "user", Content: "again"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "world" {
		t.Errorf("expected 'world', got '%s'", resp)
	}

	// Third call should fail — responses exhausted.
	_, err = mock.Chat(context.Background(), []Message{})
	if err == nil {
		t.Fatal("expected error on exhausted mock, got nil")
	}
}

func TestMockClient_CallCount(t *testing.T) {
	mock := NewMockClient([]string{"a", "b"})
	if mock.CallCount() != 0 {
		t.Errorf("expected 0, got %d", mock.CallCount())
	}
	mock.Chat(context.Background(), nil)
	if mock.CallCount() != 1 {
		t.Errorf("expected 1, got %d", mock.CallCount())
	}
	mock.Chat(context.Background(), nil)
	if mock.CallCount() != 2 {
		t.Errorf("expected 2, got %d", mock.CallCount())
	}
}

func TestMockClient_EmptyResponses(t *testing.T) {
	mock := NewMockClient(nil)
	_, err := mock.Chat(context.Background(), []Message{})
	if err == nil {
		t.Fatal("expected error with empty responses, got nil")
	}
}

func TestInterfaceSatisfaction(t *testing.T) {
	// Compile-time check: MockClient satisfies LLMClient.
	var _ LLMClient = (*MockClient)(nil)
}

func TestLLMClientInterface(t *testing.T) {
	// Compile-time check: MockClient implements LLMClient.
	var c LLMClient = NewMockClient([]string{"ok"})
	resp, err := c.Chat(context.Background(), []Message{
		{Role: "system", Content: "You are a helpful assistant."},
		{Role: "user", Content: "Hello"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "ok" {
		t.Errorf("expected 'ok', got '%s'", resp)
	}
}
