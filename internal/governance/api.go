package governance

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// All GitHub operations use the public API origin, the pinned repository
// and no redirects. Do not log credentials, provider bodies or PR text.
func (gh GitHub) request(ctx context.Context, transport http.RoundTripper, method, path string, payload, target any) error {
	if err := gh.validate(); err != nil {
		return err
	}
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com/repos/"+gh.Repository+"/"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token := os.Getenv("SDLC_GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("GitHub unavailable, reconcile any attempted write before retrying")
	}
	defer resp.Body.Close()
	expected := http.StatusOK
	if method == "POST" {
		expected = http.StatusCreated
	}
	if resp.StatusCode != expected {
		if method == "GET" && resp.StatusCode == http.StatusNotFound {
			return errNotFound
		}
		return fmt.Errorf("GitHub returned HTTP %d, check the pinned repository, revision and service permissions", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, target) != nil {
		return errors.New("invalid or oversized GitHub response")
	}
	return nil
}

var errNotFound = errors.New("GitHub resource missing or access denied")
