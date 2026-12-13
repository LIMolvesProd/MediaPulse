package bank

import (
	"context"
	"testing"
)

func TestAuthorizeCaptureRefundHappyPath(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore())
	if err := svc.EnsureSeedAccount(ctx, "acct-demo", 1_000_000); err != nil {
		t.Fatal(err)
	}

	auth, err := svc.Authorize(ctx, "k-auth", AuthorizeRequest{
		AccountID: "acct-demo", AmountKopecks: 50_000, Currency: CurrencyRUB,
	})
	if err != nil || auth.Status != StatusSucceeded {
		t.Fatalf("authorize = %+v err=%v", auth, err)
	}
	acc, _ := svc.GetAccount(ctx, "acct-demo")
	if acc.AvailableKopecks != 950_000 || acc.HeldKopecks != 50_000 {
		t.Fatalf("after authorize balances = %+v", acc)
	}

	cap, err := svc.Capture(ctx, "k-cap", CaptureRequest{AuthorizeOperationID: auth.OperationID})
	if err != nil || cap.Status != StatusSucceeded {
		t.Fatalf("capture = %+v err=%v", cap, err)
	}
	acc, _ = svc.GetAccount(ctx, "acct-demo")
	if acc.AvailableKopecks != 950_000 || acc.HeldKopecks != 0 {
		t.Fatalf("after capture balances = %+v", acc)
	}

	ref, err := svc.Refund(ctx, "k-ref", RefundRequest{CaptureOperationID: cap.OperationID})
	if err != nil || ref.Status != StatusSucceeded {
		t.Fatalf("refund = %+v err=%v", ref, err)
	}
	acc, _ = svc.GetAccount(ctx, "acct-demo")
	if acc.AvailableKopecks != 1_000_000 || acc.HeldKopecks != 0 {
		t.Fatalf("after refund balances = %+v", acc)
	}
}

func TestAuthorizeInsufficientFundsDeclined(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(ctx, "acct-demo", 1000)

	op, err := svc.Authorize(ctx, "k1", AuthorizeRequest{
		AccountID: "acct-demo", AmountKopecks: 5000, Currency: CurrencyRUB,
	})
	if err != nil || op.Status != StatusDeclined {
		t.Fatalf("want declined, got %+v err=%v", op, err)
	}
	acc, _ := svc.GetAccount(ctx, "acct-demo")
	if acc.AvailableKopecks != 1000 || acc.HeldKopecks != 0 {
		t.Fatalf("balances changed: %+v", acc)
	}
}

func TestIdempotentAuthorizeReplay(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(ctx, "acct-demo", 1_000_000)

	req := AuthorizeRequest{AccountID: "acct-demo", AmountKopecks: 50_000, Currency: CurrencyRUB}
	first, err := svc.Authorize(ctx, "same", req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Authorize(ctx, "same", req)
	if err != nil {
		t.Fatal(err)
	}
	if first.OperationID != second.OperationID {
		t.Fatalf("expected same operation, %s vs %s", first.OperationID, second.OperationID)
	}
	acc, _ := svc.GetAccount(ctx, "acct-demo")
	if acc.HeldKopecks != 50_000 {
		t.Fatalf("held twice? %+v", acc)
	}
}

func TestIdempotencyConflict(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(ctx, "acct-demo", 1_000_000)

	_, err := svc.Authorize(ctx, "same", AuthorizeRequest{
		AccountID: "acct-demo", AmountKopecks: 10_000, Currency: CurrencyRUB,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Authorize(ctx, "same", AuthorizeRequest{
		AccountID: "acct-demo", AmountKopecks: 20_000, Currency: CurrencyRUB,
	})
	if err != ErrIdempotencyConflict {
		t.Fatalf("want conflict, got %v", err)
	}
}

func TestVoidReleasesHold(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(ctx, "acct-demo", 100_000)

	auth, err := svc.Authorize(ctx, "a", AuthorizeRequest{
		AccountID: "acct-demo", AmountKopecks: 40_000, Currency: CurrencyRUB,
	})
	if err != nil {
		t.Fatal(err)
	}
	void, err := svc.Void(ctx, "v", VoidRequest{AuthorizeOperationID: auth.OperationID})
	if err != nil || void.Status != StatusSucceeded {
		t.Fatalf("void = %+v err=%v", void, err)
	}
	acc, _ := svc.GetAccount(ctx, "acct-demo")
	if acc.AvailableKopecks != 100_000 || acc.HeldKopecks != 0 {
		t.Fatalf("balances = %+v", acc)
	}

	// Second capture/void after void must decline.
	cap, err := svc.Capture(ctx, "c", CaptureRequest{AuthorizeOperationID: auth.OperationID})
	if err != nil || cap.Status != StatusDeclined {
		t.Fatalf("capture after void = %+v err=%v", cap, err)
	}
}

func TestRefundReplayDoesNotReturnMoneyTwice(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(ctx, "acct-demo", 100_000)
	auth, err := svc.Authorize(ctx, "a", AuthorizeRequest{
		AccountID: "acct-demo", AmountKopecks: 10_000, Currency: CurrencyRUB,
	})
	if err != nil {
		t.Fatal(err)
	}
	capture, err := svc.Capture(ctx, "c", CaptureRequest{AuthorizeOperationID: auth.OperationID})
	if err != nil || capture.Status != StatusSucceeded {
		t.Fatalf("capture=%+v err=%v", capture, err)
	}
	first, err := svc.Refund(ctx, "r", RefundRequest{CaptureOperationID: capture.OperationID})
	if err != nil || first.Status != StatusSucceeded {
		t.Fatalf("refund=%+v err=%v", first, err)
	}
	second, err := svc.Refund(ctx, "r", RefundRequest{CaptureOperationID: capture.OperationID})
	if err != nil || second.OperationID != first.OperationID {
		t.Fatalf("replay=%+v err=%v", second, err)
	}
	other, err := svc.Refund(ctx, "r-again", RefundRequest{CaptureOperationID: capture.OperationID})
	if err != nil || other.Status != StatusDeclined {
		t.Fatalf("second refund=%+v err=%v", other, err)
	}
	acc, _ := svc.GetAccount(ctx, "acct-demo")
	if acc.AvailableKopecks != 100_000 {
		t.Fatalf("available=%d", acc.AvailableKopecks)
	}
}

func TestDoubleCaptureDeclined(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore())
	_ = svc.EnsureSeedAccount(ctx, "acct-demo", 100_000)
	auth, _ := svc.Authorize(ctx, "a", AuthorizeRequest{
		AccountID: "acct-demo", AmountKopecks: 10_000, Currency: CurrencyRUB,
	})
	first, err := svc.Capture(ctx, "c1", CaptureRequest{AuthorizeOperationID: auth.OperationID})
	if err != nil || first.Status != StatusSucceeded {
		t.Fatalf("first capture = %+v err=%v", first, err)
	}
	second, err := svc.Capture(ctx, "c2", CaptureRequest{AuthorizeOperationID: auth.OperationID})
	if err != nil || second.Status != StatusDeclined {
		t.Fatalf("second capture = %+v err=%v", second, err)
	}
}
