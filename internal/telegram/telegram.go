// Package telegram sends messages through the Bot API.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf16"
)

const maxLength = 4096

type Client struct {
	Token   string
	ChatID  string
	BaseURL string
	HTTP    *http.Client
}

func New(token, chatID string, client *http.Client) *Client {
	return &Client{Token: token, ChatID: chatID, BaseURL: "https://api.telegram.org", HTTP: client}
}

// Send delivers an HTML message, in several parts if it is too long.
func (c *Client) Send(ctx context.Context, message string) error {
	for _, part := range split(message, maxLength) {
		if err := c.send(ctx, part); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) send(ctx context.Context, message string) error {
	body, err := json.Marshal(map[string]any{
		"chat_id":              c.ChatID,
		"text":                 message,
		"parse_mode":           "HTML",
		"link_preview_options": map[string]bool{"is_disabled": true},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/bot"+c.Token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return errors.New("telegram : requête invalide, vérifier le token")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// url.Error embeds the URL, hence the token.
		if uerr, ok := errors.AsType[*url.Error](err); ok {
			err = uerr.Err
		}
		return fmt.Errorf("telegram : %w", err)
	}
	defer resp.Body.Close()
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("telegram : réponse HTTP %d illisible", resp.StatusCode)
	}
	if !result.OK {
		return fmt.Errorf("telegram : HTTP %d, %s", resp.StatusCode, result.Description)
	}
	return nil
}

// split cuts on line breaks. Messages never have tags spanning several lines,
// so each part stays valid HTML.
func split(message string, limit int) []string {
	var parts []string
	var b strings.Builder
	size := 0
	for line := range strings.SplitAfterSeq(message, "\n") {
		n := len(utf16.Encode([]rune(line)))
		if size > 0 && size+n > limit {
			parts = append(parts, b.String())
			b.Reset()
			size = 0
		}
		b.WriteString(line)
		size += n
	}
	return append(parts, b.String())
}
