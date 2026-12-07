package keychain

import (
	"fmt"
	"os"
	"testing"
)

// Round trip on a throwaway item of the real login keychain, written and read by this test binary
// (the one program the item trusts), so no dialog is expected. The item is deleted at the end.
func TestRoundTrip(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("selftest/%d", os.Getpid())
	t.Cleanup(func() { _ = Delete("connectors", account) })

	if Exists("connectors", account) {
		t.Fatal("item exists before it was stored")
	}
	if err := Set("connectors", account, []byte(`dummy "value"`), exe); err != nil {
		t.Fatal(err)
	}
	if !Exists("connectors", account) {
		t.Fatal("item missing after Set")
	}
	got, err := Get("connectors", account)
	if err != nil || string(got) != `dummy "value"` {
		t.Fatalf("Get = %q, %v", got, err)
	}
	// Setting again replaces the value.
	if err := Set("connectors", account, []byte("second"), exe); err != nil {
		t.Fatal(err)
	}
	if got, _ := Get("connectors", account); string(got) != "second" {
		t.Fatalf("after replace Get = %q", got)
	}
	if err := Delete("connectors", account); err != nil {
		t.Fatal(err)
	}
	if _, err := Get("connectors", account); err != ErrNotFound {
		t.Fatalf("after Delete Get err = %v", err)
	}
}

// KEYCHAIN_SPIKE=<account> stores a dummy value and leaves it there, so a human can check from another
// program that macOS refuses to hand the value over silently. Not part of the normal run.
func TestSpikeKeep(t *testing.T) {
	account := os.Getenv("KEYCHAIN_SPIKE")
	if account == "" {
		t.Skip("set KEYCHAIN_SPIKE=<account> to leave a dummy item in the keychain")
	}
	exe, _ := os.Executable()
	if err := Set("connectors", account, []byte("DUMMY-NOT-A-SECRET"), exe); err != nil {
		t.Fatal(err)
	}
}
