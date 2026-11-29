// Package mail sends Filmkväll email through Resend.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	To, Subject, Text, HTML string
}

type Sender interface {
	Send(context.Context, Message) error
}

type Resend struct {
	key, from, endpoint string
	client              http.Client
}

func NewResend(key, from, baseURL string) *Resend {
	if baseURL == "" {
		baseURL = "https://api.resend.com"
	}
	return &Resend{
		key: key, from: from, endpoint: strings.TrimRight(baseURL, "/") + "/emails",
		client: http.Client{
			Timeout:       5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Resend) Send(ctx context.Context, msg Message) error {
	payload := struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
		HTML    string   `json:"html"`
	}{c.from, []string{msg.To}, msg.Subject, msg.Text, msg.HTML}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("resend: invalid endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		// Transport errors can include the request URL or headers.
		return errors.New("resend: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Never expose the response body. It may echo the email or its link.
		return fmt.Errorf("resend: HTTP %d", resp.StatusCode)
	}
	return nil
}
