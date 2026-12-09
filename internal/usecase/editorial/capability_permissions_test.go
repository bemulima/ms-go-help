package editorial

import (
	"context"
	"errors"
	"testing"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type cap77SelectiveAuth struct {
	missing string
	calls   []string
}

func (a *cap77SelectiveAuth) Require(_ context.Context, _ domain.Principal, permission string) error {
	a.calls = append(a.calls, permission)
	if permission == a.missing {
		return domain.ErrForbidden
	}
	return nil
}

func TestCAP77GenericTopicEditCannotBypassCapabilityGrant(t *testing.T) {
	labels := make([]domain.NameTranslation, 0, len(domain.Locales()))
	for _, locale := range domain.Locales() {
		labels = append(labels, domain.NameTranslation{Locale: locale, Title: "Study plan"})
	}
	for _, status := range []string{"ACTIVE", "ARCHIVED"} {
		for _, missing := range []string{"help.topic.manage", "help.translation.manage", "help.alias.manage", "help.capability.manage", ""} {
			t.Run(status+"/"+missing, func(t *testing.T) {
				store := &spy{}
				auth := &cap77SelectiveAuth{missing: missing}
				svc := Service{Store: store, Auth: auth}
				e := domain.Edit{Metadata: domain.Metadata{IdempotencyKey: "cap77-test"},
					Topic: &domain.TopicDraft{Code: "actor.capabilities.learning_path", CategoryID: "00000000-0000-0000-0000-000000000001",
						Status: status, Visibility: "PUBLIC", Translations: labels,
						Capabilities: []domain.Capability{{ActorType: "teacher", Code: "learning_path.create", Required: false}}}}
				_, err := svc.Edit(context.Background(), domain.Principal{ID: "00000000-0000-0000-0000-000000000002"}, e)
				if missing == "" {
					if err != nil || store.writes != 1 || len(auth.calls) != 4 {
						t.Fatalf("complete permission set rejected: %v, %d, %v", err, store.writes, auth.calls)
					}
				} else if !errors.Is(err, domain.ErrForbidden) || store.writes != 0 {
					t.Fatalf("generic edit bypassed missing %s: %v, %d", missing, err, store.writes)
				}
			})
		}
	}
}
