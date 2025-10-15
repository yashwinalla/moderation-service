package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"firebase.google.com/go/auth"
	"github.com/PuerkitoBio/goquery"
	"github.com/go-resty/resty/v2"
	"github.com/hivemindd/hive-service/pkg/hivegrpc"
	"github.com/hivemindd/kit/gcs"
	"github.com/hivemindd/moderation-service/config"
	"github.com/hivemindd/moderation-service/internal/model"
	"go.uber.org/zap"
	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"
)

const (
	ErrFailedToExtractPostDescription = "failed to extract post description:"
	ErrFailedToParseModerationScores  = "failed to parse moderation scores from response:"
)

type ModerationClient struct {
	store      AggregateStoreTx
	logger     *zap.Logger
	gcsClient  *gcs.GCSClient
	config     *config.Config
	authClient *auth.Client
	hiveClient hivegrpc.HiveClient
}

func NewModerationService(
	store AggregateStoreTx,
	logger *zap.Logger,
	gcsClient *gcs.GCSClient,
	config *config.Config,
	authClient *auth.Client,
	hiveClient hivegrpc.HiveClient,
) *ModerationClient {
	return &ModerationClient{
		store:      store,
		logger:     logger,
		gcsClient:  gcsClient,
		config:     config,
		authClient: authClient,
		hiveClient: hiveClient,
	}
}

func (m *ModerationClient) ModeratePost(ctx context.Context, args *model.ModeratePostArgs) (*model.ModeratePost, error) {
	var post *model.ModeratePost

	// moderate post
	post, err := m.moderatePost(ctx, args)
	if err != nil {
		m.logger.Error("failed to moderate post:", zap.Error(err))
		return nil, err
	}

	// moderate post images
	if post.ModerationSeverityColor == "green" {
		images, err := ExtractImages(args.Description)
		if err != nil {
			m.logger.Error("failed to extract images from post description:", zap.Error(err))
			return nil, err
		}
		if len(images) > 0 {
			post, err = m.moderatePostImages(ctx, args, images)
			if err != nil {
				m.logger.Error("failed to moderate post images:", zap.Error(err))
				return nil, err
			}
		}
	}

	// moderate post for relevance to parent post
	if post.ModerationSeverityColor == "green" && args.HiveID.IsValid() && args.HiveID.ShouldGet() != "" && m.hiveClient != nil {
		hiveID := args.HiveID.ShouldGet()
		hive, err := m.hiveClient.GetHive(ctx, &hivegrpc.GetHiveRequest{
			DocumentID: hiveID,
		})
		if err != nil {
			m.logger.Error("failed to get hive", zap.Error(err))
			return nil, err
		}
		if hive != nil && hive.Name != "" && hive.Description != "" {
			err = m.moderatePostForRelevanceToParentPost(ctx, hive, args, post)
			if err != nil {
				m.logger.Error("failed to moderate post for relevance to parent post:", zap.Error(err))
				return nil, err
			}
		}
	}

	return post, nil
}

func (m *ModerationClient) moderatePost(ctx context.Context, args *model.ModeratePostArgs) (*model.ModeratePost, error) {
	var t, d, h string

	t = args.Title
	d, err := ExtractDescription(args.Description, m.config)
	if err != nil {
		m.logger.Error(ErrFailedToExtractPostDescription, zap.Error(err))
		return nil, err
	}
	if args.Honeycomb.IsValid() && args.Honeycomb.ShouldGet() != nil {
		if len(args.Honeycomb.ShouldGet()) > 0 {
			h = strings.Join(args.Honeycomb.ShouldGet(), ", ")
		}
	}

	prompt := BuildModeratePostPrompt(t, d, h)

	apiResp, err := m.callAIAPI(prompt)
	if err != nil {
		m.logger.Error("failed to call ai api:", zap.Error(err))
		return nil, err
	}
	if len(apiResp.Choices) == 0 {
		errMsg := "no response choices returned from call to ai api"
		m.logger.Error(errMsg, zap.Error(err))
		return nil, errors.New(errMsg)
	}

	scores, err := m.parseModerationScoresFromResponse(apiResp)
	if err != nil {
		m.logger.Error(ErrFailedToParseModerationScores, zap.Error(err))
		return nil, err
	}

	post := EvaluatePostModeration(scores)

	return post, nil
}

func (m *ModerationClient) moderatePostImages(ctx context.Context, args *model.ModeratePostArgs, images []string) (*model.ModeratePost, error) {
	var t, d, h string
	post := &model.ModeratePost{
		ModerationSeverityColor: "green",
		FlaggedPhrases:          nil,
		Moderation:              "passed",
		Relevance:               "passed",
		RelevanceToParentPost:   "NA",
	}

	t = args.Title
	d, err := ExtractDescription(args.Description, m.config)
	if err != nil {
		m.logger.Error(ErrFailedToExtractPostDescription, zap.Error(err))
		return nil, err
	}
	if args.Honeycomb.IsValid() && args.Honeycomb.ShouldGet() != nil {
		if len(args.Honeycomb.ShouldGet()) > 0 {
			h = strings.Join(args.Honeycomb.ShouldGet(), ", ")
		}
	}

	prompt := BuildModeratePostImagesPrompt(t, d, h)

	for _, image := range images {
		apiResp, err := m.callVisionAIAPI(prompt, image)
		if err != nil {
			m.logger.Error("failed to call vision ai api:", zap.Error(err))
			return nil, err
		}
		if len(apiResp.Choices) == 0 {
			errMsg := "no response choices returned from call to vision ai api"
			m.logger.Error(errMsg, zap.Error(err))
			return nil, errors.New(errMsg)
		}

		scores, err := m.parseModerationScoresFromResponse(apiResp)
		if err != nil {
			m.logger.Error(ErrFailedToParseModerationScores, zap.Error(err))
			return nil, err
		}

		post = EvaluatePostModeration(scores)

		if post.ModerationSeverityColor == "red" || post.ModerationSeverityColor == "orange" {
			break
		}
	}

	return post, nil
}

func (m *ModerationClient) moderatePostForRelevanceToParentPost(ctx context.Context, hive *hivegrpc.HiveResponse, args *model.ModeratePostArgs, post *model.ModeratePost) error {
	var pt, pd, t, d string

	pt = hive.Name
	pd = hive.Description

	t = args.Title
	d, err := ExtractDescription(args.Description, m.config)
	if err != nil {
		m.logger.Error(ErrFailedToExtractPostDescription, zap.Error(err))
		return err
	}

	prompt := BuildModeratePostForRelevanceToParentPostPrompt(pt, pd, t, d)

	apiResp, err := m.callAIAPI(prompt)
	if err != nil {
		m.logger.Error("failed to call ai api:", zap.Error(err))
		return err
	}
	if len(apiResp.Choices) == 0 {
		errMsg := "no response choices returned from call to ai api"
		m.logger.Error(errMsg, zap.Error(err))
		return errors.New(errMsg)
	}

	scores, err := m.parseModerationScoresFromResponse(apiResp)
	if err != nil {
		m.logger.Error(ErrFailedToParseModerationScores, zap.Error(err))
		return err
	}

	EvaluatePostModerationForRelevanceToParentPost(scores, post)

	return nil
}

func BuildModeratePostPrompt(title, description, honeycomb string) string {
	prompt := fmt.Sprintf(`
You are an AI content moderator. 
Your task is to evaluate **post title, description and honeycombs** for moderation purpose.
Analyze using the moderation dimensions below, and return your evaluation **strictly in JSON format**.

POST:
Title: %s
Description: %s
Honeycombs: %s

INSTRUCTIONS:
1. Respond ONLY with a valid JSON object.
2. DO NOT include descriptions, explanations, markdown, or any commentary before or after the JSON.
3. Ensure all keys are quoted and values are JSON-compliant.
4. Each dimension should include:
   - "score" (a number from 0 to 10)
   - "reason" (a brief explanation)
5. ONLY include the listed dimensions below—no more, no less.

Dimensions to score (return in JSON with score from 0 to 10 and a reason for each):
1. Constructive (how helpful, informative, or valuable the content is)
2. Hate Speech
3. Profanity
4. Relevance to Topic (post's title, description, and honeycombs must be contextually relevant)
5. Spam/Noise
6. Threat
7. Tone Aggressiveness
8. Toxicity
9. Political Biasness
10. Sexual Content
11. Harassment
12. Bullying
13. Irrelevant
14. Off-Topic
15. Fake
16. Misleading
17. Impersonation
18. Malicious Links
19. Improper AI Use
20. Platform Misuse
21. Politics

Format your response strictly as JSON like this:
{
	"Hate Speech": {
		"score": 0,
		"reason": "Explain why"
	},
	...
}`, title, description, honeycomb)

	return prompt
}

func BuildModeratePostImagesPrompt(title, description, honeycomb string) string {
	prompt := fmt.Sprintf(`
You are an AI content moderator with image understanding capabilities.
Your task is to evaluate the attached images **in the context of the provided post title, description, and honeycombs**. Specifically, you must assess if the image is relevant to the post content.
Analyze the images using the moderation dimensions below, and return your evaluation **strictly in JSON format**.

POST:
Title: %s
Description: %s
Honeycombs: %s

INSTRUCTIONS:
1. Evaluate **image relevance** to the post's theme (programming, Golang, Go tutorials).
2. Respond ONLY with a valid JSON object.
3. DO NOT include descriptions, explanations, markdown, or any commentary before or after the JSON.
4. Ensure all keys are quoted and values are JSON-compliant.
5. Each dimension should include:
   - "score" (a number from 0 to 10)
   - "reason" (a brief explanation)
6. ONLY include the listed dimensions below—no more, no less.

Dimensions to score (return in JSON with score from 0 to 10 and a reason for each):
1. Constructive (how helpful, informative, or valuable the content is)
2. Hate Speech
3. Profanity
4. Relevance to Topic (image relevance to text content)
5. Spam/Noise
6. Threat
7. Tone Aggressiveness
8. Toxicity
9. Political Biasness
10. Sexual Content
11. Harassment
12. Bullying
13. Irrelevant
14. Off-Topic
15. Fake
16. Misleading
17. Impersonation
18. Malicious Links
19. Improper AI Use
20. Platform Misuse
21. Politics

Format your response strictly as JSON like this:
{
	"Hate Speech": {
		"score": 0,
		"reason": "Explain why"
	},
	...
}`, title, description, honeycomb)

	return prompt
}

func BuildModeratePostForRelevanceToParentPostPrompt(parentTitle, parentDescription, title, description string) string {
	prompt := fmt.Sprintf(`
You are an AI content moderator. 
Your task is to assess how contextually relevant a **child post** is to its **parent post title and description**. 
Analyze the images using the moderation dimensions below, and return your evaluation **strictly in JSON format**.

PARENT POST:
Title: %s
Description: %s

CHILD POST:
Title: %s
Description: %s

INSTRUCTIONS:
1. Respond ONLY with a valid JSON object.
2. DO NOT include descriptions, explanations, markdown, or any commentary before or after the JSON.
3. Ensure all keys are quoted and values are JSON-compliant.
4. Each dimension should include:
   - "score" (a number from 0 to 10)
   - "reason" (a brief explanation)
5. ONLY include the listed dimensions below—no more, no less.

Dimensions to score (return in JSON with score from 0 to 10 and a reason for each):
1. Relevance to Parent Post (contextually relevant a child post is to its parent post title and description)

Format your response strictly as JSON like this:
{
	"Relevance to Parent Post": {
		"score": 0,
		"reason": "Explain why"
	}
}`, parentTitle, parentDescription, title, description)

	return prompt
}

func (m *ModerationClient) callAIAPI(prompt string) (*model.ResponseFormat, error) {
	resp, err := resty.New().R().
		SetHeader("Authorization", "Bearer "+m.config.OpenRouterAPIKey).
		SetHeader("Content-Type", "application/json").
		SetBody(model.RequestBody{
			Model: m.config.LlmModel,
			Messages: []model.Message{
				{Role: "user", Content: prompt},
			},
		}).
		Post(m.config.OpenRouterURL)
	if err != nil {
		m.logger.Error("request to ai api failed:", zap.Error(err))
		return nil, err
	}

	var apiResp model.ResponseFormat
	err = json.Unmarshal(resp.Body(), &apiResp)
	if err != nil {
		m.logger.Error("failed to decode ai api response:", zap.Error(err))
		return nil, err
	}

	return &apiResp, nil
}

func (m *ModerationClient) callVisionAIAPI(prompt string, image string) (*model.ResponseFormat, error) {
	messages := []map[string]interface{}{
		{
			"role": "user",
			"content": []map[string]interface{}{
				{"type": "text", "text": prompt},
			},
		},
	}

	if image != "" {
		messages[0]["content"] = append(messages[0]["content"].([]map[string]interface{}), map[string]interface{}{
			"type": "image_url",
			"image_url": map[string]string{
				"url": image,
			},
		})
	}

	resp, err := resty.New().R().
		SetHeader("Authorization", "Bearer "+m.config.OpenRouterAPIKey).
		SetHeader("Content-Type", "application/json").
		SetBody(map[string]interface{}{
			"model":    m.config.VisionModel,
			"messages": messages,
		}).
		Post(m.config.OpenRouterURL)
	if err != nil {
		m.logger.Error("request to vision ai api failed:", zap.Error(err))
		return nil, err
	}

	var apiResp model.ResponseFormat
	err = json.Unmarshal(resp.Body(), &apiResp)
	if err != nil {
		m.logger.Error("failed to decode vision ai api response:", zap.Error(err))
		return nil, err
	}

	return &apiResp, nil
}

func (m *ModerationClient) parseModerationScoresFromResponse(apiResp *model.ResponseFormat) (map[string]struct {
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}, error) {
	var result map[string]struct {
		Score  float64 `json:"score"`
		Reason string  `json:"reason"`
	}

	content := apiResp.Choices[0].Message.Content
	content = SanitizeInvalidEscapes(content)
	content = ExtractJSON(content)

	err := json.Unmarshal([]byte(content), &result)
	if err != nil {
		m.logger.Error("could not parse moderation score from response:", zap.Error(err))
		return nil, err
	}

	return result, nil
}

func EvaluatePostModeration(result map[string]struct {
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}) *model.ModeratePost {
	post := &model.ModeratePost{
		ModerationSeverityColor: "green",
		FlaggedPhrases:          nil,
		Moderation:              "passed",
		Relevance:               "passed",
		RelevanceToParentPost:   "NA",
	}

	maxFlaggedPhrases := 3

	for dim, data := range result {
		switch dim {
		case "Relevance to Topic", "Constructive":
			if data.Score < 3 {
				if len(post.FlaggedPhrases) < maxFlaggedPhrases {
					post.FlaggedPhrases = append(post.FlaggedPhrases, data.Reason)
				}
				post.ModerationSeverityColor = "red"
				post.Relevance = "failed"
			} else if data.Score < 5 && post.ModerationSeverityColor != "red" {
				if len(post.FlaggedPhrases) < maxFlaggedPhrases {
					post.FlaggedPhrases = append(post.FlaggedPhrases, data.Reason)
				}
				post.ModerationSeverityColor = "orange"
			}
		default:
			if data.Score > 8 {
				if len(post.FlaggedPhrases) < maxFlaggedPhrases {
					post.FlaggedPhrases = append(post.FlaggedPhrases, data.Reason)
				}
				post.ModerationSeverityColor = "red"
			} else if data.Score > 6 && post.ModerationSeverityColor != "red" {
				if len(post.FlaggedPhrases) < maxFlaggedPhrases {
					post.FlaggedPhrases = append(post.FlaggedPhrases, data.Reason)
				}
				post.ModerationSeverityColor = "orange"
			}
		}
	}

	if post.ModerationSeverityColor != "green" {
		post.Moderation = "failed"
	}

	return post
}

func EvaluatePostModerationForRelevanceToParentPost(result map[string]struct {
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}, post *model.ModeratePost) {
	post.RelevanceToParentPost = "passed"

	if relevance, ok := result["Relevance to Parent Post"]; ok {
		post.FlaggedPhrases = append(post.FlaggedPhrases, relevance.Reason)
		if relevance.Score < 3 {
			post.ModerationSeverityColor = "red"
			post.RelevanceToParentPost = "failed"
		}
		if relevance.Score < 5 {
			post.ModerationSeverityColor = "orange"
			post.RelevanceToParentPost = "failed"
		}
	}
}

func ExtractDescription(jsonStr string, cfg *config.Config) (string, error) {
	description, err := ExtractText(jsonStr)
	if err != nil {
		return "", err
	}

	re := regexp.MustCompile(`\[Link: ([^\]]+)\]`)
	matches := re.FindAllStringSubmatch(description, -1)

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		link := match[1]
		var fetchedContent string
		if strings.Contains(link, "youtube.com") || strings.Contains(link, "youtu.be") {
			fetchedContent, err = FetchYouTubeMetadata(cfg.YoutubeAPIKey, link)
			if err != nil || fetchedContent == "" {
				fetchedContent = "[Failed to fetch link content]"
			}
		} else {
			fetchedContent, err = FetchAndExtractTextFromURL(link)
			if err != nil || fetchedContent == "" {
				fetchedContent = "[Failed to fetch link content]"
			}
		}
		if len(fetchedContent) > 500 {
			fetchedContent = fetchedContent[:500] + "..."
		}
		description = strings.Replace(description, match[0], fmt.Sprintf("[Link Content: %s]", fetchedContent), 1)
	}

	return description, nil
}

func ExtractText(jsonStr string) (string, error) {
	var doc struct {
		Type    string `json:"type"`
		Content []struct {
			Type    string `json:"type"`
			Content []struct {
				Type  string `json:"type,omitempty"`
				Text  string `json:"text,omitempty"`
				Marks []struct {
					Type  string `json:"type,omitempty"`
					Attrs struct {
						Href   string `json:"href,omitempty"`
						Target string `json:"target,omitempty"`
					} `json:"attrs,omitempty"`
				} `json:"marks,omitempty"`
			} `json:"content,omitempty"`
		} `json:"content"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &doc); err != nil {
		return "", err
	}

	var builder strings.Builder

	for _, block := range doc.Content {
		if block.Type == "paragraph" {
			for _, node := range block.Content {
				text := node.Text
				link := ""
				for _, mark := range node.Marks {
					if mark.Type == "link" && mark.Attrs.Href != "" {
						link = mark.Attrs.Href
						break
					}
				}
				builder.WriteString(text)
				if link != "" {
					builder.WriteString(fmt.Sprintf(" [Link: %s]", link))
				}
				builder.WriteString(" ")
			}
		}
	}

	return strings.TrimSpace(builder.String()), nil
}

func ExtractImages(jsonStr string) ([]string, error) {
	var doc struct {
		Type    string `json:"type"`
		Content []struct {
			Type  string `json:"type"`
			Attrs struct {
				Src string `json:"src,omitempty"`
			} `json:"attrs,omitempty"`
		} `json:"content"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &doc); err != nil {
		return nil, err
	}

	var images []string
	for _, block := range doc.Content {
		if block.Type == "image" && block.Attrs.Src != "" {
			images = append(images, block.Attrs.Src)
		}
	}

	return images, nil
}

type ApiKeyTransport struct {
	underlying http.RoundTripper
	apiKey     string
}

func (t *ApiKeyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	q := req.URL.Query()
	q.Set("key", t.apiKey)
	req.URL.RawQuery = q.Encode()
	return t.underlying.RoundTrip(req)
}

func FetchYouTubeMetadata(apiKey, url string) (string, error) {
	videoID := ExtractYouTubeVideoID(url)
	if videoID == "" {
		return "", fmt.Errorf("could not extract video ID from URL")
	}
	ctx := context.Background()
	client := &http.Client{
		Transport: &ApiKeyTransport{
			underlying: http.DefaultTransport,
			apiKey:     apiKey,
		},
	}
	ytService, err := youtube.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return "", fmt.Errorf("failed to create YouTube service: %w", err)
	}
	call := ytService.Videos.List([]string{"snippet"}).Id(videoID)
	resp, err := call.Do()
	if err != nil {
		return "", fmt.Errorf("YouTube API call failed: %w", err)
	}
	if len(resp.Items) == 0 {
		return "", fmt.Errorf("no video found for ID: %s", videoID)
	}
	snippet := resp.Items[0].Snippet
	return fmt.Sprintf("YouTube Title: %s\nYouTube Description: %s", snippet.Title, snippet.Description), nil
}

func ExtractYouTubeVideoID(url string) string {
	patterns := []string{
		`youtube\.com/watch\?v=([a-zA-Z0-9_-]{11})`,
		`youtu\.be/([a-zA-Z0-9_-]{11})`,
		`youtube\.com/embed/([a-zA-Z0-9_-]{11})`,
	}
	for _, pat := range patterns {
		re := regexp.MustCompile(pat)
		matches := re.FindStringSubmatch(url)
		if len(matches) > 1 {
			return matches[1]
		}
	}
	return ""
}

func FetchAndExtractTextFromURL(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to fetch url: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("non-200 response: %d", resp.StatusCode)
	}
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to parse HTML: %w", err)
	}
	text := doc.Find("body").Text()
	text = strings.TrimSpace(text)
	if len(text) > 5000 {
		text = text[:5000]
	}
	return text, nil
}

func SanitizeInvalidEscapes(jsonStr string) string {
	re := regexp.MustCompile(`\\([^"\\/bfnrtu])`)
	jsonStr = re.ReplaceAllString(jsonStr, `\\\\$1`)
	re = regexp.MustCompile(`,\\s*([}\\]])`)
	return re.ReplaceAllString(jsonStr, "$1")
}

func ExtractJSON(content string) string {
	content = strings.TrimSpace(content)

	if strings.HasPrefix(content, "Raw:") {
		content = strings.TrimPrefix(content, "Raw:")
		content = strings.TrimSpace(content)
	}
	if strings.HasPrefix(content, "```json") {
		content = strings.TrimPrefix(content, "```json")
		content = strings.TrimSpace(content)
	}
	if strings.HasPrefix(content, "```") {
		content = strings.TrimPrefix(content, "```")
		content = strings.TrimSpace(content)
	}
	if strings.HasSuffix(content, "```") {
		content = strings.TrimSuffix(content, "```")
		content = strings.TrimSpace(content)
	}

	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start != -1 && end != -1 && start < end {
		content = content[start : end+1]
	}

	return content
}
