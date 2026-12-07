package secret

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Real Keychain, throwaway item, written and read by this test binary (the one program it trusts).
func TestPutGetOrigin(t *testing.T) {
	exe, _ := os.Executable()
	name := fmt.Sprintf("selftest-%d", os.Getpid())
	t.Cleanup(func() { _ = Delete(name, "H") })

	if _, err := Get(name, "H", "https://a.dev"); !errors.Is(err, ErrNotSet) {
		t.Fatalf("before Put: %v", err)
	}
	if Exists(name, "H") {
		t.Fatal("Exists before Put")
	}
	if err := Put(name, "H", "https://a.dev", "s3cr3t-value", exe); err != nil {
		t.Fatal(err)
	}
	if !Exists(name, "H") {
		t.Fatal("not Exists after Put")
	}
	if v, err := Get(name, "H", "https://a.dev"); err != nil || v != "s3cr3t-value" {
		t.Fatalf("Get = %q, %v", v, err)
	}
	_, err := Get(name, "H", "http://127.0.0.1:9999")
	if !errors.Is(err, ErrOrigin) {
		t.Fatalf("other origin: %v", err)
	}
	if strings.Contains(err.Error(), "s3cr3t-value") {
		t.Fatal("the error leaks the value")
	}
}
