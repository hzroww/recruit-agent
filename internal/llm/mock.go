package llm

import (
	"context"
	"fmt"
)

// MockClient returns pre-configured responses for testing.
type MockClient struct {
	responses []string
	callCount int
}

// NewMockClient creates a MockClient that returns the given responses in order.
func NewMockClient(responses []string) *MockClient {
	return &MockClient{responses: responses}
}

// Chat returns the next pre-configured response. Returns an error when
// responses are exhausted.
func (m *MockClient) Chat(ctx context.Context, messages []Message) (string, error) {
	if m.callCount >= len(m.responses) {
		return "", fmt.Errorf("mock: no more responses (call %d)", m.callCount)
	}
	resp := m.responses[m.callCount]
	m.callCount++
	return resp, nil
}

// CallCount returns the number of times Chat has been called.
func (m *MockClient) CallCount() int {
	return m.callCount
}
