package ffa

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	PageURL = "https://examens.ffa-aero.fr/sessions-dexamens/"

	userAgent   = "ffasessions/1.0"
	maxPageSize = 10 << 20
	attempts    = 5
)

// Fetch downloads the sessions page, retrying on transient failures. The site
// sometimes answers 200 without the list of centres, when its own backend is
// slow, so a page that cannot be parsed is retried too.
func Fetch(ctx context.Context, client *http.Client, url string, backoff time.Duration) ([]byte, error) {
	var lastErr error
	for i := range attempts {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, errors.Join(lastErr, ctx.Err())
			case <-time.After(backoff * time.Duration(i)):
			}
		}
		body, err := fetchOnce(ctx, client, url)
		if err == nil {
			_, err = Parse(bytes.NewReader(body))
		}
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("page FFA inutilisable après %d essais : %w", attempts, lastErr)
}

func fetchOnce(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("réponse HTTP %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxPageSize {
		return nil, errors.New("page trop volumineuse")
	}
	return body, nil
}
