package domain

import "context"

type RegistryEntry struct {
	Code       string `json:"code"`
	Owner      string `json:"owner"`
	Mode       string `json:"mode"`
	Configured bool   `json:"configured"`
}
type ActorRegistry struct {
	RegistryVersion string          `json:"registry_version"`
	ActorType       string          `json:"actor_type"`
	PolicyRelease   int64           `json:"policy_release"`
	Entries         []RegistryEntry `json:"entries"`
}
type ActorRegistryReader interface {
	ReadActorRegistry(context.Context) (ActorRegistry, error)
}

func (r ActorRegistry) Valid() bool {
	if r.RegistryVersion != "teacher.capabilities.v2" || r.ActorType != "teacher" ||
		r.PolicyRelease < 0 || len(r.Entries) == 0 || len(r.Entries) > 100 {
		return false
	}
	seen := map[string]bool{}
	for _, e := range r.Entries {
		if !ValidCode(e.Code) || !bounded(e.Owner, 1, 100) || seen[e.Code] ||
			(e.Mode != "READ" && e.Mode != "ANSWER" && e.Mode != "CLARIFY" && e.Mode != "CONFIRM") {
			return false
		}
		seen[e.Code] = true
	}
	return true
}
func ValidateRegistryBindings(ctx context.Context, reader ActorRegistryReader, bindings []Capability) error {
	if len(bindings) == 0 {
		return nil
	}
	if reader == nil {
		return ErrUnavailable
	}
	r, err := reader.ReadActorRegistry(ctx)
	if err != nil || !r.Valid() {
		return ErrUnavailable
	}
	known := map[string]bool{}
	for _, e := range r.Entries {
		known[e.Code] = true
	}
	for _, b := range bindings {
		if b.ActorType != r.ActorType || !known[b.Code] {
			return ErrInvalid
		}
	}
	return nil
}
