package authority

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/bemulima/ms-go-help/internal/domain"
)

func (c *ActorRegistryClient) RenderCapabilityPreview(ctx context.Context, in domain.CapabilityPreviewInput) (domain.CapabilityPreviewResult, error) {
	var out domain.CapabilityPreviewResult
	if c == nil || !in.Valid() {
		return out, domain.ErrInvalid
	}
	body, err := json.Marshal(in)
	if err != nil || len(body) > 64<<10 {
		return out, domain.ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+"/internal/capabilities/v1/preview", bytes.NewReader(body))
	if err != nil {
		return out, domain.ErrUnavailable
	}
	req.Header.Set("X-Internal-Token", c.token)
	req.Header.Set("X-Service-Name", "ms-go-help")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return out, domain.ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, domain.ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<10+1))
	if err != nil || len(raw) > 16<<10 {
		return out, domain.ErrUnavailable
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var extra any
	if dec.Decode(&out) != nil || dec.Decode(&extra) != io.EOF || !out.ValidFor(in) {
		return domain.CapabilityPreviewResult{}, domain.ErrUnavailable
	}
	return out, nil
}
