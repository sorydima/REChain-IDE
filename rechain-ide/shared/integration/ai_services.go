package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"rechain-ide/shared/logging"
)

// AIServiceType represents specific AI service types
type AIServiceType string

const (
	AIServiceTypeChat      AIServiceType = "chat"
	AIServiceTypeCompletion AIServiceType = "completion"
	AIServiceTypeEmbedding AIServiceType = "embedding"
	AIServiceTypeImage     AIServiceType = "image"
	AIServiceTypeAudio     AIServiceType = "audio"
)

// AIModel represents an AI model configuration
type AIModel struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Provider    string            `json:"provider"`
	ServiceType AIServiceType     `json:"service_type"`
	MaxTokens   int               `json:"max_tokens"`
	ContextSize int               `json:"context_size"`
	CostPer1K   float64           `json:"cost_per_1k"` // Cost per 1K tokens in USD
	Capabilities []string         `json:"capabilities"`
	Enabled     bool              `json:"enabled"`
}

// AIChatRequest represents a chat completion request
type AIChatRequest struct {
	Model       string                  `json:"model"`
	Messages    []AIChatMessage         `json:"messages"`
	MaxTokens   int                     `json:"max_tokens,omitempty"`
	Temperature float64                 `json:"temperature,omitempty"`
	TopP        float64                 `json:"top_p,omitempty"`
	Stream      bool                    `json:"stream,omitempty"`
	Tools       []AITool                `json:"tools,omitempty"`
	ToolChoice  string                  `json:"tool_choice,omitempty"`
}

// AIChatMessage represents a message in a chat conversation
type AIChatMessage struct {
	Role    string      `json:"role"` // "system", "user", "assistant", "tool"
	Content string      `json:"content"`
	Name    string      `json:"name,omitempty"`
	ToolCalls []AIToolCall `json:"tool_calls,omitempty"`
}

// AITool represents a tool that can be called by the AI
type AITool struct {
	Type     string                 `json:"type"` // "function"
	Function AIToolFunction         `json:"function"`
}

// AIToolFunction represents a function definition for a tool
type AIToolFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// AIToolCall represents a tool call made by the AI
type AIToolCall struct {
	ID       string                 `json:"id"`
	Type     string                 `json:"type"` // "function"
	Function AIToolCallFunction     `json:"function"`
}

// AIToolCallFunction represents the function call in a tool call
type AIToolCallFunction struct {
	Name      string                 `json:"name"`
	Arguments string                 `json:"arguments"`
}

// AIChatResponse represents a chat completion response
type AIChatResponse struct {
	ID      string           `json:"id"`
	Object  string           `json:"object"`
	Created int64            `json:"created"`
	Model   string           `json:"model"`
	Choices []AIChatChoice   `json:"choices"`
	Usage   AIUsage          `json:"usage"`
	Error   *AIError         `json:"error,omitempty"`
}

// AIChatChoice represents a choice in the chat response
type AIChatChoice struct {
	Index        int            `json:"index"`
	Message      AIChatMessage  `json:"message"`
	FinishReason string         `json:"finish_reason"`
}

// AIUsage represents token usage information
type AIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// AIError represents an error from an AI service
type AIError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// AIServiceClient is a specialized client for AI services
type AIServiceClient struct {
	*BaseHTTPClient
	models []AIModel
}

// NewAIServiceClient creates a new AI service client
func NewAIServiceClient(config *ServiceConfig, logger logging.Logger) *AIServiceClient {
	baseClient := NewBaseHTTPClient(config, logger)
	
	// Load models based on provider
	var models []AIModel
	switch config.Provider {
	case "openai":
		models = openAIModels()
	case "anthropic":
		models = anthropicModels()
	case "huggingface":
		models = huggingFaceModels()
	default:
		models = defaultAIModels()
	}
	
	return &AIServiceClient{
		BaseHTTPClient: baseClient,
		models:         models,
	}
}

// Chat sends a chat completion request
func (c *AIServiceClient) Chat(ctx context.Context, req *AIChatRequest) (*AIChatResponse, error) {
	var path string
	var body interface{}
	
	// Adapt request based on provider
	switch c.config.Provider {
	case "openai":
		path = "/chat/completions"
		body = c.adaptOpenAIChatRequest(req)
	case "anthropic":
		path = "/messages"
		body = c.adaptAnthropicChatRequest(req)
	case "huggingface":
		path = "/models/" + req.Model + "/v1/chat/completions"
		body = c.adaptHuggingFaceChatRequest(req)
	default:
		return nil, fmt.Errorf("unsupported AI provider: %s", c.config.Provider)
	}
	
	// Execute request
	resp, err := c.Execute(ctx, "POST", path, body)
	if err != nil {
		return nil, fmt.Errorf("AI service request failed: %w", err)
	}
	
	// Parse response based on provider
	var aiResp *AIChatResponse
	switch c.config.Provider {
	case "openai":
		aiResp, err = c.parseOpenAIChatResponse(resp)
	case "anthropic":
		aiResp, err = c.parseAnthropicChatResponse(resp)
	case "huggingface":
		aiResp, err = c.parseHuggingFaceChatResponse(resp)
	default:
		return nil, fmt.Errorf("unsupported AI provider: %s", c.config.Provider)
	}
	
	if err != nil {
		return nil, fmt.Errorf("failed to parse AI response: %w", err)
	}
	
	return aiResp, nil
}

// GetModels returns available AI models
func (c *AIServiceClient) GetModels() []AIModel {
	return c.models
}

// GetModel returns a specific AI model by ID
func (c *AIServiceClient) GetModel(modelID string) (*AIModel, error) {
	for _, model := range c.models {
		if model.ID == modelID && model.Enabled {
			return &model, nil
		}
	}
	return nil, fmt.Errorf("model %s not found or disabled", modelID)
}

// CalculateCost calculates the cost of a request based on token usage
func (c *AIServiceClient) CalculateCost(usage *AIUsage, modelID string) (float64, error) {
	model, err := c.GetModel(modelID)
	if err != nil {
		return 0, err
	}
	
	totalTokens := usage.TotalTokens
	cost := (float64(totalTokens) / 1000.0) * model.CostPer1K
	return cost, nil
}

// adaptOpenAIChatRequest adapts request to OpenAI format
func (c *AIServiceClient) adaptOpenAIChatRequest(req *AIChatRequest) map[string]interface{} {
	return map[string]interface{}{
		"model":       req.Model,
		"messages":    req.Messages,
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
		"top_p":       req.TopP,
		"stream":      req.Stream,
		"tools":       req.Tools,
		"tool_choice": req.ToolChoice,
	}
}

// adaptAnthropicChatRequest adapts request to Anthropic format
func (c *AIServiceClient) adaptAnthropicChatRequest(req *AIChatRequest) map[string]interface{} {
	// Convert messages to Anthropic format
	var messages []map[string]interface{}
	for _, msg := range req.Messages {
		message := map[string]interface{}{
			"role":    msg.Role,
			"content": msg.Content,
		}
		messages = append(messages, message)
	}
	
	return map[string]interface{}{
		"model":     req.Model,
		"messages":  messages,
		"max_tokens": req.MaxTokens,
	}
}

// adaptHuggingFaceChatRequest adapts request to Hugging Face format
func (c *AIServiceClient) adaptHuggingFaceChatRequest(req *AIChatRequest) map[string]interface{} {
	return map[string]interface{}{
		"inputs":     req.Messages[len(req.Messages)-1].Content, // Last message as input
		"parameters": map[string]interface{}{
			"max_new_tokens": req.MaxTokens,
			"temperature":    req.Temperature,
			"top_p":         req.TopP,
		},
	}
}

// parseOpenAIChatResponse parses OpenAI response
func (c *AIServiceClient) parseOpenAIChatResponse(resp *ServiceResponse) (*AIChatResponse, error) {
	var openAIResp struct {
		ID      string           `json:"id"`
		Object  string           `json:"object"`
		Created int64            `json:"created"`
		Model   string           `json:"model"`
		Choices []AIChatChoice   `json:"choices"`
		Usage   AIUsage          `json:"usage"`
		Error   *AIError         `json:"error,omitempty"`
	}
	
	if err := json.Unmarshal(resp.Body, &openAIResp); err != nil {
		return nil, err
	}
	
	return &AIChatResponse{
		ID:      openAIResp.ID,
		Object:  openAIResp.Object,
		Created: openAIResp.Created,
		Model:   openAIResp.Model,
		Choices: openAIResp.Choices,
		Usage:   openAIResp.Usage,
		Error:   openAIResp.Error,
	}, nil
}

// parseAnthropicChatResponse parses Anthropic response
func (c *AIServiceClient) parseAnthropicChatResponse(resp *ServiceResponse) (*AIChatResponse, error) {
	var anthropicResp struct {
		ID           string           `json:"id"`
		Type         string           `json:"type"`
		Role         string           `json:"role"`
		Content      []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Model        string           `json:"model"`
		StopReason   string           `json:"stop_reason"`
		StopSequence string           `json:"stop_sequence"`
		Usage        struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	
	if err := json.Unmarshal(resp.Body, &anthropicResp); err != nil {
		return nil, err
	}
	
	// Convert to standard format
	var messageContent strings.Builder
	for _, content := range anthropicResp.Content {
		if content.Type == "text" {
			messageContent.WriteString(content.Text)
		}
	}
	
	return &AIChatResponse{
		ID:      anthropicResp.ID,
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   anthropicResp.Model,
		Choices: []AIChatChoice{{
			Index: 0,
			Message: AIChatMessage{
				Role:    "assistant",
				Content: messageContent.String(),
			},
			FinishReason: anthropicResp.StopReason,
		}},
		Usage: AIUsage{
			PromptTokens:     anthropicResp.Usage.InputTokens,
			CompletionTokens: anthropicResp.Usage.OutputTokens,
			TotalTokens:      anthropicResp.Usage.InputTokens + anthropicResp.Usage.OutputTokens,
		},
	}, nil
}

// parseHuggingFaceChatResponse parses Hugging Face response
func (c *AIServiceClient) parseHuggingFaceChatResponse(resp *ServiceResponse) (*AIChatResponse, error) {
	var hfResp []struct {
		GeneratedText string `json:"generated_text"`
	}
	
	if err := json.Unmarshal(resp.Body, &hfResp); err != nil {
		return nil, err
	}
	
	if len(hfResp) == 0 {
		return nil, fmt.Errorf("empty response from Hugging Face")
	}
	
	return &AIChatResponse{
		ID:      fmt.Sprintf("hf-%d", time.Now().UnixNano()),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   "huggingface-model",
		Choices: []AIChatChoice{{
			Index: 0,
			Message: AIChatMessage{
				Role:    "assistant",
				Content: hfResp[0].GeneratedText,
			},
			FinishReason: "stop",
		}},
		Usage: AIUsage{
			PromptTokens:     0, // Hugging Face doesn't provide token counts
			CompletionTokens: 0,
			TotalTokens:      0,
		},
	}, nil
}

// Default AI models
func openAIModels() []AIModel {
	return []AIModel{
		{
			ID:          "gpt-4-turbo-preview",
			Name:        "GPT-4 Turbo",
			Provider:    "openai",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   128000,
			ContextSize: 128000,
			CostPer1K:   0.01, // $0.01 per 1K tokens
			Capabilities: []string{"chat", "function_calling", "vision"},
			Enabled:     true,
		},
		{
			ID:          "gpt-4",
			Name:        "GPT-4",
			Provider:    "openai",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   8192,
			ContextSize: 8192,
			CostPer1K:   0.03,
			Capabilities: []string{"chat", "function_calling"},
			Enabled:     true,
		},
		{
			ID:          "gpt-3.5-turbo",
			Name:        "GPT-3.5 Turbo",
			Provider:    "openai",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   16385,
			ContextSize: 16385,
			CostPer1K:   0.001,
			Capabilities: []string{"chat", "function_calling"},
			Enabled:     true,
		},
	}
}

func anthropicModels() []AIModel {
	return []AIModel{
		{
			ID:          "claude-3-opus-20240229",
			Name:        "Claude 3 Opus",
			Provider:    "anthropic",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   4096,
			ContextSize: 200000,
			CostPer1K:   0.075,
			Capabilities: []string{"chat", "vision"},
			Enabled:     true,
		},
		{
			ID:          "claude-3-sonnet-20240229",
			Name:        "Claude 3 Sonnet",
			Provider:    "anthropic",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   4096,
			ContextSize: 200000,
			CostPer1K:   0.003,
			Capabilities: []string{"chat", "vision"},
			Enabled:     true,
		},
		{
			ID:          "claude-3-haiku-20240307",
			Name:        "Claude 3 Haiku",
			Provider:    "anthropic",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   4096,
			ContextSize: 200000,
			CostPer1K:   0.00025,
			Capabilities: []string{"chat", "vision"},
			Enabled:     true,
		},
	}
}

func huggingFaceModels() []AIModel {
	return []AIModel{
		{
			ID:          "mistralai/Mistral-7B-Instruct-v0.2",
			Name:        "Mistral 7B Instruct",
			Provider:    "huggingface",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   32768,
			ContextSize: 32768,
			CostPer1K:   0.0, // Free for self-hosted
			Capabilities: []string{"chat"},
			Enabled:     true,
		},
		{
			ID:          "meta-llama/Llama-2-7b-chat-hf",
			Name:        "Llama 2 7B Chat",
			Provider:    "huggingface",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   4096,
			ContextSize: 4096,
			CostPer1K:   0.0,
			Capabilities: []string{"chat"},
			Enabled:     true,
		},
	}
}

func defaultAIModels() []AIModel {
	return []AIModel{
		{
			ID:          "default-chat",
			Name:        "Default Chat Model",
			Provider:    "unknown",
			ServiceType: AIServiceTypeChat,
			MaxTokens:   2048,
			ContextSize: 4096,
			CostPer1K:   0.001,
			Capabilities: []string{"chat"},
			Enabled:     true,
		},
	}
}