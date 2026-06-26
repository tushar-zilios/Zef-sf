package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"golang.org/x/oauth2/google"
)

type request struct {
	Contents []content `json:"contents"`
}
type content struct {
	Role  string `json:"role"`
	Parts []part `json:"parts"`
}
type part struct {
	Text string `json:"text"`
}
type response struct {
	Candidates []struct {
		Content content `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
}

func model() string {
	if m := os.Getenv("GEMINI_MODEL"); m != "" {
		return m
	}
	return "gemini-2.5-flash"
}

func endpoint() (string, error) {
	return fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent",
		model(),
	), nil
}

func accessToken(ctx context.Context) (string, error) {
	ts, err := google.DefaultTokenSource(ctx, "https://www.googleapis.com/auth/generative-language")
	if err != nil {
		return "", err
	}
	tok, err := ts.Token()
	if err != nil {
		return "", err
	}
	return tok.AccessToken, nil
}

func call(ctx context.Context, prompt string) (*response, error) {
	url, err := endpoint()
	if err != nil {
		return nil, err
	}
	token, err := accessToken(ctx)
	if err != nil {
		return nil, err
	}

	body, _ := json.Marshal(request{
		Contents: []content{{Role: "user", Parts: []part{{Text: prompt}}}},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vertex %d: %s", resp.StatusCode, string(raw))
	}

	var gr response
	if err := json.Unmarshal(raw, &gr); err != nil {
		return nil, err
	}
	if len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("empty response")
	}
	return &gr, nil
}

// GenerateText returns generated text and token counts (total, prompt, completion).
func GenerateText(ctx context.Context, prompt string) (text string, total, promptTok, completionTok int, err error) {
	gr, err := call(ctx, prompt)
	if err != nil {
		return "", 0, 0, 0, err
	}
	return gr.Candidates[0].Content.Parts[0].Text,
		gr.UsageMetadata.TotalTokenCount,
		gr.UsageMetadata.PromptTokenCount,
		gr.UsageMetadata.CandidatesTokenCount,
		nil
}

// GenerateJSON returns the text (caller parses JSON) and total token count.
func GenerateJSON(ctx context.Context, prompt string) (text string, total int, err error) {
	gr, err := call(ctx, prompt)
	if err != nil {
		return "", 0, err
	}
	return gr.Candidates[0].Content.Parts[0].Text,
		gr.UsageMetadata.TotalTokenCount,
		nil
}

// Available returns true if GOOGLE_APPLICATION_CREDENTIALS or ADC is configured.
func Available() bool {
	return os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") != ""
}
