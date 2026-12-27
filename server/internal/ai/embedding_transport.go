package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

func embeddingHTTPClient(client *http.Client) *http.Client {
	ordered := http.Client{Timeout: 30 * time.Second}
	if client != nil {
		ordered = *client
	}
	next := ordered.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	ordered.Transport = indexedEmbeddings{next: next}
	return &ordered
}

// The Eino OpenAI embedder returns the data array in wire order. Normalize
// it by index first so a compatible server can reply out of input order.
type indexedEmbeddings struct{ next http.RoundTripper }

func (t indexedEmbeddings) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	const maxBody = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxBody {
		return nil, errors.New("embedding response exceeds size limit")
	}
	body, err := orderEmbeddings(raw)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Del("Content-Length")
	return resp, nil
}

func orderEmbeddings(raw []byte) ([]byte, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, fmt.Errorf("decode embedding response: %w", err)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(object["data"], &rows); err != nil {
		return nil, fmt.Errorf("decode embedding rows: %w", err)
	}
	ordered := make([]json.RawMessage, len(rows))
	changed := false
	for position, row := range rows {
		var key struct {
			Index *int `json:"index"`
		}
		if err := json.Unmarshal(row, &key); err != nil {
			return nil, fmt.Errorf("decode embedding index: %w", err)
		}
		if key.Index == nil || *key.Index < 0 || *key.Index >= len(rows) || ordered[*key.Index] != nil {
			return nil, errors.New("embedding response has missing, duplicate, or out-of-range indices")
		}
		changed = changed || *key.Index != position
		ordered[*key.Index] = row
	}
	if !changed {
		return raw, nil
	}
	data, err := json.Marshal(ordered)
	if err != nil {
		return nil, err
	}
	object["data"] = data
	return json.Marshal(object)
}
