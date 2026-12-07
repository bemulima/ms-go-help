package domain

import (
	"context"
	"errors"
	"testing"
)

type registryFixture struct {
	snapshot ActorRegistry
	err      error
}

func (f registryFixture) ReadActorRegistry(context.Context) (ActorRegistry, error) {
	return f.snapshot, f.err
}
func TestCAP77RegistryBindingAdmission(t *testing.T) {
	f := registryFixture{snapshot: ActorRegistry{RegistryVersion: "teacher.capabilities.v2", ActorType: "teacher", PolicyRelease: 1,
		Entries: []RegistryEntry{{Code: "course.search", Owner: "Course", Mode: "READ", Configured: false}}}}
	b := []Capability{{ActorType: "teacher", Code: "course.search"}}
	if err := ValidateRegistryBindings(context.Background(), f, b); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRegistryBindings(context.Background(), nil, b); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing registry: %v", err)
	}
	b[0].Code = "course.delete"
	if err := ValidateRegistryBindings(context.Background(), f, b); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown code: %v", err)
	}
	b[0].Code = "course.search"
	b[0].ActorType = "mentor"
	if err := ValidateRegistryBindings(context.Background(), f, b); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong actor: %v", err)
	}
	f.snapshot.Entries[0].Mode = "DENY"
	if err := ValidateRegistryBindings(context.Background(), f, []Capability{{ActorType: "teacher", Code: "course.search"}}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("DENY registry: %v", err)
	}
}
