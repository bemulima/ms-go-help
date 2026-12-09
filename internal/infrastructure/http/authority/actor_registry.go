package authority

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/bemulima/ms-go-help/internal/config"
	"github.com/bemulima/ms-go-help/internal/domain"
)

type ActorRegistryClient struct {
	origin, token string
	http          *http.Client
}

func NewActorRegistry(origin, token string) (*ActorRegistryClient, error) {
	if !validOrigin(origin) || !config.ValidServiceToken(token) {
		return nil, errors.New("invalid Teacher registry configuration")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return &ActorRegistryClient{origin: strings.TrimSuffix(origin, "/"), token: token, http: &http.Client{
		Transport: tr, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}
func (c *ActorRegistryClient) ReadActorRegistry(ctx context.Context) (domain.ActorRegistry, error) {
	var out domain.ActorRegistry
	if c == nil {
		return out, domain.ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+"/internal/capabilities/v1/registry", nil)
	if err != nil {
		return out, domain.ErrUnavailable
	}
	req.Header.Set("X-Internal-Token", c.token)
	req.Header.Set("X-Service-Name", "ms-go-help")
	resp, err := c.http.Do(req)
	if err != nil {
		return out, domain.ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, domain.ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<10+1))
	if err != nil || len(raw) > 32<<10 {
		return out, domain.ErrUnavailable
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var extra any
	if dec.Decode(&out) != nil || dec.Decode(&extra) != io.EOF || !out.Valid() {
		return domain.ActorRegistry{}, domain.ErrUnavailable
	}
	return out, nil
}
