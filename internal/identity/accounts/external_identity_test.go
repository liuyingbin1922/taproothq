package accounts

import (
	"context"
	"errors"
	"testing"
)

func TestResolveOAuthAccount_WeChatCreatesAnAccountWithoutEmail(t *testing.T) {
	repo := &fakeRepo{
		identityResults: []idResult{{id: 0, err: ErrIdentityNotFound}},
		externalResults: []idResult{{id: 88}},
	}
	svc := New(repo, &fakeHasher{})

	id, err := svc.ResolveOAuthAccount(context.Background(), "wechat", "union-id", "", false)
	if err != nil {
		t.Fatalf("ResolveOAuthAccount: %v", err)
	}
	if id != 88 {
		t.Errorf("id = %d, want the external-only account id 88", id)
	}
	if len(repo.linkCalls) != 0 {
		t.Fatalf("email linking was used for an external-only identity: %+v", repo.linkCalls)
	}
}

func TestResolveOAuthAccount_ExternalIdentityConflictReturnsTheWinner(t *testing.T) {
	repo := &fakeRepo{
		identityResults: []idResult{
			{id: 0, err: ErrIdentityNotFound},
			{id: 91, err: nil},
		},
		externalResults: []idResult{{id: 0, err: ErrIdentityConflict}},
	}
	svc := New(repo, &fakeHasher{})

	id, err := svc.ResolveOAuthAccount(context.Background(), "wechat", "union-id", "", false)
	if err != nil || id != 91 {
		t.Fatalf("id = %d, err = %v; want concurrent winner 91", id, err)
	}
	if len(repo.linkCalls) != 0 {
		t.Fatalf("email linking was used: %+v", repo.linkCalls)
	}
}

func TestResolveOAuthAccount_OtherProvidersStillNeedVerifiedEmail(t *testing.T) {
	repo := &fakeRepo{identityResults: []idResult{{id: 0, err: ErrIdentityNotFound}}}
	svc := New(repo, &fakeHasher{})
	_, err := svc.ResolveOAuthAccount(context.Background(), "google", "google-id", "", false)
	if !errors.Is(err, ErrNoVerifiedEmail) {
		t.Fatalf("err = %v, want ErrNoVerifiedEmail", err)
	}
}
