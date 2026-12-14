package contract_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
)

func TestStubs_DenyByDefault(t *testing.T) {
	ctx := t.Context()
	user, conv := uuid.New(), uuid.New()

	if ok, err := (contract.StubMessenger{}).CanPost(ctx, user, conv); ok || err != nil {
		t.Fatalf("CanPost = %v, %v; want false, nil", ok, err)
	}
	if ok, err := (contract.StubTaskAccess{}).CanView(ctx, user, conv); ok || err != nil {
		t.Fatalf("CanView = %v, %v; want false, nil", ok, err)
	}
	if _, err := (contract.StubMessenger{}).EnsureDM(ctx, nil, user, conv); !errors.Is(err, contract.ErrNotImplemented) {
		t.Fatalf("EnsureDM err = %v, want ErrNotImplemented", err)
	}
	if _, created, err := (contract.StubMessenger{}).PostMessage(ctx, nil, contract.NewMessage{}); created || !errors.Is(err, contract.ErrNotImplemented) {
		t.Fatalf("PostMessage = %v, %v; want false, ErrNotImplemented", created, err)
	}
}
