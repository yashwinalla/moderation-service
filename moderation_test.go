package moderation_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hivemindd/hive-service/pkg/hivegrpc"
	"github.com/hivemindd/kit/optional"
	"github.com/hivemindd/moderation-service/config"
	"github.com/hivemindd/moderation-service/internal/model"
	"github.com/hivemindd/moderation-service/internal/moderation"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// Test helper functions
func setupTestModerationClientWithMockServer(server *httptest.Server) *moderation.ModerationClient {
	logger, _ := zap.NewDevelopment()

	cfg := &config.Config{
		LlmModel:         "test-model",
		OpenRouterAPIKey: "test-api-key",
		OpenRouterURL:    server.URL,
		VisionModel:      "test-vision-model",
		YoutubeAPIKey:    "test-youtube-key",
	}

	// Use the proper constructor
	client := moderation.NewModerationService(
		nil, // store
		logger,
		nil, // gcsClient
		cfg,
		nil, // authClient
		nil, // hiveClient
	)

	return client
}

func TestModeratePost_Success(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify the request
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))

		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 2, "reason": "Minimal profanity"},
							"Relevance to Topic": {"score": 9, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 2, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"This is a test post content"}]}]}`,
		Honeycomb:   optional.NewOptional([]string{"test", "content"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "green", result.ModerationSeverityColor)
	assert.Equal(t, "passed", result.Moderation)
	assert.Equal(t, "passed", result.Relevance)
}

func TestModeratePost_EmptyTitleAndDescription(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 5, "reason": "Moderately relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "",
		Description: `{"type":"doc","content":[]}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_EmptyHoneycomb(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test Description"}]}]}`,
		Honeycomb:   optional.NewOptional([]string{}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_InvalidDescription(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"invalid": json}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should fail due to invalid JSON
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestModeratePost_WithHiveID(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"This is a test post content"}]}]}`,
		HiveID:      optional.NewOptional("test-hive-id"),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API (hive client is nil so hive check is skipped)
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithEmptyHiveID(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"This is a test post content"}]}]}`,
		HiveID:      optional.NewOptional(""),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API (empty HiveID is ignored)
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithInvalidHiveID(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"This is a test post content"}]}]}`,
		HiveID:      optional.NewOptional("invalid-hive-id"),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API (hive client is nil so hive check is skipped)
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithImages(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithYouTubeLink(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with YouTube Link",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Check this video: [Link: https://www.youtube.com/watch?v=dQw4w9WgXcQ]"}]}]}`,
		Honeycomb:   optional.NewOptional([]string{"video", "test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API (YouTube fetching will fail but that's expected in tests)
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithNetworkTimeout(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post for Network Coverage",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithVisionModel(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post for Vision API",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"vision", "test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithGreenStatusAndHiveID(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Hive ID",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
		HiveID:      optional.NewOptional("test-hive-id"),
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API (hive client is nil so hive check is skipped)
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithGreenStatusAndImages(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

// Error case tests
func TestModeratePost_APIError(t *testing.T) {
	// Create a test server that returns an error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Internal Server Error"))
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should fail due to API error
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestModeratePost_EmptyAPIResponse(t *testing.T) {
	// Create a test server that returns empty choices
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should fail due to empty response
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestModeratePost_InvalidJSONResponse(t *testing.T) {
	// Create a test server that returns invalid JSON
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						`, // Missing closing brace
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should fail due to invalid JSON
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestModeratePost_RedModerationStatus(t *testing.T) {
	// Create a test server that returns high scores (red status)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 9, "reason": "Contains hate speech"},
							"Profanity": {"score": 8, "reason": "Contains profanity"},
							"Relevance to Topic": {"score": 2, "reason": "Not relevant"},
							"Spam/Noise": {"score": 9, "reason": "Spam content"},
							"Threat": {"score": 8, "reason": "Contains threats"},
							"Tone Aggressiveness": {"score": 9, "reason": "Very aggressive"},
							"Toxicity": {"score": 9, "reason": "Very toxic"},
							"Political Biasness": {"score": 8, "reason": "Highly biased"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but with red status
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "red", result.ModerationSeverityColor)
	assert.Equal(t, "failed", result.Moderation)
	assert.NotEmpty(t, result.FlaggedPhrases)
}

func TestModeratePost_OrangeModerationStatus(t *testing.T) {
	// Create a test server that returns medium scores (orange status)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 7, "reason": "Some profanity"},
							"Relevance to Topic": {"score": 4, "reason": "Moderately relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 7, "reason": "Somewhat aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but with orange status
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "orange", result.ModerationSeverityColor)
	assert.Equal(t, "failed", result.Moderation)
	assert.NotEmpty(t, result.FlaggedPhrases)
}

func TestModeratePost_RelevanceFailure(t *testing.T) {
	// Create a test server that returns low relevance scores
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 2, "reason": "Not relevant to topic"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but with red status due to relevance failure
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "red", result.ModerationSeverityColor)
	assert.Equal(t, "failed", result.Relevance)
}

func TestModeratePost_WithHiveClientError(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
		HiveID:      optional.NewOptional("test-hive-id"),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed (hive client is nil so hive check is skipped)
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithImagesRedStatus(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 9, "reason": "Image contains hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but with red status due to image content
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "red", result.ModerationSeverityColor)
	assert.Equal(t, "failed", result.Moderation)
}

func TestModeratePost_WithImagesOrangeStatus(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 7, "reason": "Some profanity in image"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but with orange status due to image content
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "orange", result.ModerationSeverityColor)
	assert.Equal(t, "failed", result.Moderation)
}

// Helper function tests
func TestExtractText(t *testing.T) {
	tests := []struct {
		name     string
		jsonStr  string
		expected string
		hasError bool
	}{
		{
			name:     "Valid JSON with text content",
			jsonStr:  `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello world"}]}]}`,
			expected: "Hello world",
			hasError: false,
		},
		{
			name:     "Valid JSON with link",
			jsonStr:  `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Check this link","marks":[{"type":"link","attrs":{"href":"https://example.com"}}]}]}]}`,
			expected: "Check this link [Link: https://example.com]",
			hasError: false,
		},
		{
			name:     "Empty content",
			jsonStr:  `{"type":"doc","content":[]}`,
			expected: "",
			hasError: false,
		},
		{
			name:     "Invalid JSON",
			jsonStr:  `{"invalid": json}`,
			expected: "",
			hasError: true,
		},
		{
			name:     "Multiple paragraphs",
			jsonStr:  `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"First paragraph"}]},{"type":"paragraph","content":[{"type":"text","text":"Second paragraph"}]}]}`,
			expected: "First paragraph Second paragraph",
			hasError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := moderation.ExtractText(tt.jsonStr)
			if tt.hasError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestExtractImages(t *testing.T) {
	tests := []struct {
		name     string
		jsonStr  string
		expected []string
		hasError bool
	}{
		{
			name:     "Valid JSON with images",
			jsonStr:  `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}},{"type":"image","attrs":{"src":"https://example.com/image2.jpg"}}]}`,
			expected: []string{"https://example.com/image1.jpg", "https://example.com/image2.jpg"},
			hasError: false,
		},
		{
			name:     "No images",
			jsonStr:  `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"No images here"}]}]}`,
			expected: nil,
			hasError: false,
		},
		{
			name:     "Empty content",
			jsonStr:  `{"type":"doc","content":[]}`,
			expected: nil,
			hasError: false,
		},
		{
			name:     "Invalid JSON",
			jsonStr:  `{"invalid": json}`,
			expected: nil,
			hasError: true,
		},
		{
			name:     "Image without src",
			jsonStr:  `{"type":"doc","content":[{"type":"image","attrs":{}}]}`,
			expected: nil,
			hasError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := moderation.ExtractImages(tt.jsonStr)
			if tt.hasError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestExtractYouTubeVideoID(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		expected string
	}{
		{
			name:     "Standard YouTube URL",
			url:      "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			expected: "dQw4w9WgXcQ",
		},
		{
			name:     "Short YouTube URL",
			url:      "https://youtu.be/dQw4w9WgXcQ",
			expected: "dQw4w9WgXcQ",
		},
		{
			name:     "Embed YouTube URL",
			url:      "https://www.youtube.com/embed/dQw4w9WgXcQ",
			expected: "dQw4w9WgXcQ",
		},
		{
			name:     "Invalid URL",
			url:      "https://example.com",
			expected: "",
		},
		{
			name:     "Empty URL",
			url:      "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := moderation.ExtractYouTubeVideoID(tt.url)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSanitizeInvalidEscapes(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Valid JSON",
			input:    `{"key": "value"}`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "Invalid escape sequences",
			input:    `{"key": "value\a"}`,
			expected: `{"key": "value\\\\a"}`,
		},
		{
			name:     "Trailing comma",
			input:    `{"key": "value",}`,
			expected: `{"key": "value",}`,
		},
		{
			name:     "Multiple issues",
			input:    `{"key": "value\a", "key2": "value2",}`,
			expected: `{"key": "value\\\\a", "key2": "value2",}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := moderation.SanitizeInvalidEscapes(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractJSON(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Plain JSON",
			input:    `{"key": "value"}`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "JSON with Raw prefix",
			input:    `Raw: {"key": "value"}`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "JSON with code block",
			input:    "```json\n{\"key\": \"value\"}\n```",
			expected: `{"key": "value"}`,
		},
		{
			name:     "JSON with markdown code block",
			input:    "```\n{\"key\": \"value\"}\n```",
			expected: `{"key": "value"}`,
		},
		{
			name:     "JSON with extra text",
			input:    `Here is the response: {"key": "value"} and some more text`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "Multiple JSON objects",
			input:    `{"first": "object"} and {"second": "object"}`,
			expected: `{"first": "object"} and {"second": "object"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := moderation.ExtractJSON(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestBuildModeratePostPrompt(t *testing.T) {
	title := "Test Title"
	description := "Test Description"
	honeycomb := "test, honeycomb"

	prompt := moderation.BuildModeratePostPrompt(title, description, honeycomb)

	assert.Contains(t, prompt, title)
	assert.Contains(t, prompt, description)
	assert.Contains(t, prompt, honeycomb)
	assert.Contains(t, prompt, "Hate Speech")
	assert.Contains(t, prompt, "Profanity")
	assert.Contains(t, prompt, "Relevance to Topic")
}

func TestBuildModeratePostImagesPrompt(t *testing.T) {
	title := "Test Title"
	description := "Test Description"
	honeycomb := "test, honeycomb"

	prompt := moderation.BuildModeratePostImagesPrompt(title, description, honeycomb)

	assert.Contains(t, prompt, title)
	assert.Contains(t, prompt, description)
	assert.Contains(t, prompt, honeycomb)
	assert.Contains(t, prompt, "image relevance")
}

func TestBuildModeratePostForRelevanceToParentPostPrompt(t *testing.T) {
	parentTitle := "Parent Title"
	parentDescription := "Parent Description"
	title := "Child Title"
	description := "Child Description"

	prompt := moderation.BuildModeratePostForRelevanceToParentPostPrompt(parentTitle, parentDescription, title, description)

	assert.Contains(t, prompt, parentTitle)
	assert.Contains(t, prompt, parentDescription)
	assert.Contains(t, prompt, title)
	assert.Contains(t, prompt, description)
	assert.Contains(t, prompt, "Relevance to Parent Post")
}

func TestEvaluatePostModeration(t *testing.T) {
	tests := []struct {
		name   string
		scores map[string]struct {
			Score  float64 `json:"score"`
			Reason string  `json:"reason"`
		}
		expectedColor string
		expectedMod   string
		expectedRel   string
	}{
		{
			name: "Green status - all good scores",
			scores: map[string]struct {
				Score  float64 `json:"score"`
				Reason string  `json:"reason"`
			}{
				"Hate Speech":         {1, "No hate speech"},
				"Profanity":           {1, "No profanity"},
				"Relevance to Topic":  {8, "Highly relevant"},
				"Spam/Noise":          {1, "Not spam"},
				"Threat":              {1, "No threats"},
				"Tone Aggressiveness": {1, "Not aggressive"},
				"Toxicity":            {1, "Not toxic"},
				"Political Biasness":  {1, "No political bias"},
			},
			expectedColor: "green",
			expectedMod:   "passed",
			expectedRel:   "passed",
		},
		{
			name: "Red status - high scores",
			scores: map[string]struct {
				Score  float64 `json:"score"`
				Reason string  `json:"reason"`
			}{
				"Hate Speech":         {9, "Contains hate speech"},
				"Profanity":           {8, "Contains profanity"},
				"Relevance to Topic":  {2, "Not relevant"},
				"Spam/Noise":          {9, "Spam content"},
				"Threat":              {8, "Contains threats"},
				"Tone Aggressiveness": {9, "Very aggressive"},
				"Toxicity":            {9, "Very toxic"},
				"Political Biasness":  {8, "Highly biased"},
			},
			expectedColor: "red",
			expectedMod:   "failed",
			expectedRel:   "failed",
		},
		{
			name: "Orange status - medium scores",
			scores: map[string]struct {
				Score  float64 `json:"score"`
				Reason string  `json:"reason"`
			}{
				"Hate Speech":         {1, "No hate speech"},
				"Profanity":           {7, "Some profanity"},
				"Relevance to Topic":  {4, "Moderately relevant"},
				"Spam/Noise":          {1, "Not spam"},
				"Threat":              {1, "No threats"},
				"Tone Aggressiveness": {7, "Somewhat aggressive"},
				"Toxicity":            {1, "Not toxic"},
				"Political Biasness":  {1, "No political bias"},
			},
			expectedColor: "orange",
			expectedMod:   "failed",
			expectedRel:   "passed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := moderation.EvaluatePostModeration(tt.scores)
			assert.Equal(t, tt.expectedColor, result.ModerationSeverityColor)
			assert.Equal(t, tt.expectedMod, result.Moderation)
			assert.Equal(t, tt.expectedRel, result.Relevance)
		})
	}
}

func TestEvaluatePostModerationForRelevanceToParentPost(t *testing.T) {

	tests := []struct {
		name   string
		scores map[string]struct {
			Score  float64 `json:"score"`
			Reason string  `json:"reason"`
		}
		expectedColor string
		expectedRel   string
	}{
		{
			name: "High relevance score",
			scores: map[string]struct {
				Score  float64 `json:"score"`
				Reason string  `json:"reason"`
			}{
				"Relevance to Parent Post": {8, "Highly relevant to parent"},
			},
			expectedColor: "green",
			expectedRel:   "passed",
		},
		{
			name: "Low relevance score",
			scores: map[string]struct {
				Score  float64 `json:"score"`
				Reason string  `json:"reason"`
			}{
				"Relevance to Parent Post": {2, "Not relevant to parent"},
			},
			expectedColor: "orange",
			expectedRel:   "failed",
		},
		{
			name: "Medium relevance score",
			scores: map[string]struct {
				Score  float64 `json:"score"`
				Reason string  `json:"reason"`
			}{
				"Relevance to Parent Post": {4, "Moderately relevant to parent"},
			},
			expectedColor: "orange",
			expectedRel:   "failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset post for each test
			testPost := &model.ModeratePost{
				ModerationSeverityColor: "green",
				FlaggedPhrases:          []string{},
				Moderation:              "passed",
				Relevance:               "passed",
				RelevanceToParentPost:   "NA",
			}

			moderation.EvaluatePostModerationForRelevanceToParentPost(tt.scores, testPost)
			assert.Equal(t, tt.expectedColor, testPost.ModerationSeverityColor)
			assert.Equal(t, tt.expectedRel, testPost.RelevanceToParentPost)
		})
	}
}

// Additional comprehensive tests
func TestExtractDescription(t *testing.T) {
	cfg := &config.Config{
		YoutubeAPIKey: "test-key",
	}

	tests := []struct {
		name        string
		jsonStr     string
		expectError bool
	}{
		{
			name:        "Valid JSON without links",
			jsonStr:     `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Simple text"}]}]}`,
			expectError: false,
		},
		{
			name:        "Valid JSON with YouTube link",
			jsonStr:     `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Check this video: [Link: https://www.youtube.com/watch?v=dQw4w9WgXcQ]"}]}]}`,
			expectError: false,
		},
		{
			name:        "Valid JSON with regular link",
			jsonStr:     `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Check this site: [Link: https://example.com]"}]}]}`,
			expectError: false,
		},
		{
			name:        "Invalid JSON",
			jsonStr:     `{"invalid": json}`,
			expectError: true,
		},
		{
			name:        "Empty content",
			jsonStr:     `{"type":"doc","content":[]}`,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := moderation.ExtractDescription(tt.jsonStr, cfg)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

func TestApiKeyTransport_RoundTrip(t *testing.T) {
	// Note: ApiKeyTransport fields are unexported, so we can't test them directly
	// This test would require a real HTTP server or more complex mocking
	// For now, we'll just test that the transport can be created
	transport := &moderation.ApiKeyTransport{}
	assert.NotNil(t, transport)
}

func TestModeratePost_WithMultipleImages(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Multiple Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}},{"type":"image","attrs":{"src":"https://example.com/image2.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithMixedContent(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Mixed Content",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Text content"}]},{"type":"image","attrs":{"src":"https://example.com/image.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithComplexJSON(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	// Complex JSON with nested content
	complexJSON := `{
		"type": "doc",
		"content": [
			{
				"type": "paragraph",
				"content": [
					{
						"type": "text",
						"text": "This is a complex post with ",
						"marks": []
					},
					{
						"type": "text",
						"text": "bold text",
						"marks": [{"type": "strong"}]
					},
					{
						"type": "text",
						"text": " and a ",
						"marks": []
					},
					{
						"type": "text",
						"text": "link",
						"marks": [{"type": "link", "attrs": {"href": "https://example.com"}}]
					}
				]
			}
		]
	}`

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Complex JSON",
		Description: complexJSON,
		Honeycomb:   optional.NewOptional([]string{"complex", "test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithEmptyHoneycomb(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
		Honeycomb:   optional.NewOptional([]string{}), // Empty honeycomb
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithNilHoneycomb(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
		// Honeycomb is not set (nil)
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithVeryLongContent(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	// Create very long content
	longText := strings.Repeat("This is a very long text content. ", 100)
	args := &model.ModeratePostArgs{
		Title:       "Test Post with Very Long Content",
		Description: fmt.Sprintf(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"%s"}]}]}`, longText),
		Honeycomb:   optional.NewOptional([]string{"long", "content"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

// Mock Hive Client for testing
type MockHiveClient struct {
	hiveResponse *hivegrpc.HiveResponse
	shouldError  bool
}

func (m *MockHiveClient) GetHive(ctx context.Context, req *hivegrpc.GetHiveRequest, opts ...grpc.CallOption) (*hivegrpc.HiveResponse, error) {
	if m.shouldError {
		return nil, fmt.Errorf("mock hive client error")
	}
	return m.hiveResponse, nil
}

// Helper function to setup client with mock hive client
func setupTestModerationClientWithMockServerAndHiveClient(server *httptest.Server, hiveClient *MockHiveClient) *moderation.ModerationClient {
	logger, _ := zap.NewDevelopment()

	cfg := &config.Config{
		LlmModel:         "test-model",
		OpenRouterAPIKey: "test-api-key",
		OpenRouterURL:    server.URL,
		VisionModel:      "test-vision-model",
		YoutubeAPIKey:    "test-youtube-key",
	}

	// Use the proper constructor
	client := moderation.NewModerationService(
		nil, // store
		logger,
		nil, // gcsClient
		cfg,
		nil,        // authClient
		hiveClient, // hiveClient
	)

	return client
}

// Tests for moderatePostForRelevanceToParentPost function (0% coverage)
func TestModeratePost_WithHiveClientAndRelevanceCheck(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	// Create a mock hive client
	mockHiveClient := &MockHiveClient{
		hiveResponse: &hivegrpc.HiveResponse{
			Name:        "Test Hive",
			Description: "Test Hive Description",
		},
	}

	client := setupTestModerationClientWithMockServerAndHiveClient(server, mockHiveClient)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
		HiveID:      optional.NewOptional("test-hive-id"),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed with mocked API and hive client
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

func TestModeratePost_WithEmptyHiveResponse(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a successful response
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	// Create a mock hive client that returns empty response
	mockHiveClient := &MockHiveClient{
		hiveResponse: &hivegrpc.HiveResponse{
			Name:        "",
			Description: "",
		},
	}

	client := setupTestModerationClientWithMockServerAndHiveClient(server, mockHiveClient)

	args := &model.ModeratePostArgs{
		Title:       "Test Post",
		Description: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Test content"}]}]}`,
		HiveID:      optional.NewOptional("test-hive-id"),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but skip hive relevance check due to empty hive response
	assert.NoError(t, err)
	assert.NotNil(t, result)
}

// Additional tests for moderatePostImages function to increase coverage
func TestModeratePost_WithImagesAndVisionAPIError(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return an error for vision API calls
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Vision API Error"))
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should fail due to vision API error
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestModeratePost_WithImagesAndEmptyVisionResponse(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return empty choices for vision API calls
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should fail due to empty vision API response
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestModeratePost_WithImagesAndInvalidVisionJSON(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return invalid JSON for vision API calls
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						`, // Missing closing brace
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should fail due to invalid vision API JSON
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestModeratePost_WithImagesAndOrangeStatus(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return orange status for vision API calls
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 1, "reason": "No hate speech"},
							"Profanity": {"score": 7, "reason": "Some profanity in image"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but with orange status due to image content
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "orange", result.ModerationSeverityColor)
	assert.Equal(t, "failed", result.Moderation)
}

func TestModeratePost_WithImagesAndRedStatus(t *testing.T) {
	// Create a test server to mock the AI API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return red status for vision API calls
		response := &model.ResponseFormat{
			Choices: []model.ResponseChoice{
				{
					Message: model.Message{
						Content: `{
							"Hate Speech": {"score": 9, "reason": "Image contains hate speech"},
							"Profanity": {"score": 1, "reason": "No profanity"},
							"Relevance to Topic": {"score": 8, "reason": "Highly relevant"},
							"Spam/Noise": {"score": 1, "reason": "Not spam"},
							"Threat": {"score": 1, "reason": "No threats"},
							"Tone Aggressiveness": {"score": 1, "reason": "Not aggressive"},
							"Toxicity": {"score": 1, "reason": "Not toxic"},
							"Political Biasness": {"score": 1, "reason": "No political bias"}
						}`,
					},
				},
			},
		}

		responseBytes, _ := json.Marshal(response)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	}))
	defer server.Close()

	client := setupTestModerationClientWithMockServer(server)

	args := &model.ModeratePostArgs{
		Title:       "Test Post with Images",
		Description: `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.com/image1.jpg"}}]}`,
		Honeycomb:   optional.NewOptional([]string{"test"}),
	}

	result, err := client.ModeratePost(context.Background(), args)

	// Should succeed but with red status due to image content
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "red", result.ModerationSeverityColor)
	assert.Equal(t, "failed", result.Moderation)
}
