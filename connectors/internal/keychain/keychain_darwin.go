//go:build darwin && cgo

// Package keychain stores connector secrets in the macOS login keychain through the Security framework.
// The item trusts one program, the connectors binary that stored it. Measured on a throwaway item:
// `security find-generic-password -w` from another program waited on a Keychain dialog and printed
// nothing (killed by a timeout, nobody clicked). If a person answers that dialog with Allow, the value
// is handed over, and with Always Allow that program is trusted from then on: never do that.
package keychain

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

static CFMutableDictionaryRef kc_query(const char *service, const char *account) {
	CFStringRef svc = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFStringRef acc = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, svc);
	CFDictionarySetValue(q, kSecAttrAccount, acc);
	CFRelease(svc);
	CFRelease(acc);
	return q;
}

// kc_add replaces any item with the same service and account, trusting only the program at exe.
static OSStatus kc_add(const char *service, const char *account, const void *data, size_t len, const char *exe) {
	SecTrustedApplicationRef app = NULL;
	OSStatus st = SecTrustedApplicationCreateFromPath(exe, &app);
	if (st != errSecSuccess) return st;
	CFArrayRef trusted = CFArrayCreate(NULL, (const void **)&app, 1, &kCFTypeArrayCallBacks);
	CFStringRef descr = CFStringCreateWithCString(NULL, "connectors secret", kCFStringEncodingUTF8);
	SecAccessRef access = NULL;
	st = SecAccessCreate(descr, trusted, &access);
	CFRelease(descr);
	CFRelease(trusted);
	CFRelease(app);
	if (st != errSecSuccess) return st;

	CFMutableDictionaryRef q = kc_query(service, account);
	SecItemDelete(q);
	CFDataRef value = CFDataCreate(NULL, (const UInt8 *)data, (CFIndex)len);
	CFDictionarySetValue(q, kSecValueData, value);
	CFDictionarySetValue(q, kSecAttrAccess, access);
	st = SecItemAdd(q, NULL);
	CFRelease(value);
	CFRelease(access);
	CFRelease(q);
	return st;
}

static OSStatus kc_get(const char *service, const char *account, void **out, size_t *outlen) {
	CFMutableDictionaryRef q = kc_query(service, account);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef res = NULL;
	OSStatus st = SecItemCopyMatching(q, &res);
	CFRelease(q);
	if (st == errSecSuccess && res != NULL) {
		CFDataRef d = (CFDataRef)res;
		*outlen = (size_t)CFDataGetLength(d);
		*out = malloc(*outlen ? *outlen : 1);
		memcpy(*out, CFDataGetBytePtr(d), *outlen);
		CFRelease(res);
	}
	return st;
}

// kc_exists asks for the attributes only, never the value: it cannot prompt.
static OSStatus kc_exists(const char *service, const char *account) {
	CFMutableDictionaryRef q = kc_query(service, account);
	CFDictionarySetValue(q, kSecReturnAttributes, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef res = NULL;
	OSStatus st = SecItemCopyMatching(q, &res);
	CFRelease(q);
	if (res != NULL) CFRelease(res);
	return st;
}

static OSStatus kc_delete(const char *service, const char *account) {
	CFMutableDictionaryRef q = kc_query(service, account);
	OSStatus st = SecItemDelete(q);
	CFRelease(q);
	return st;
}

static void kc_message(OSStatus st, char *buf, int n) {
	buf[0] = 0;
	CFStringRef m = SecCopyErrorMessageString(st, NULL);
	if (m != NULL) {
		CFStringGetCString(m, buf, n, kCFStringEncodingUTF8);
		CFRelease(m);
	}
}
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// ErrNotFound means no item has that service and account.
var ErrNotFound = errors.New("keychain: item not found")

const errSecItemNotFound = -25300

func fail(st C.OSStatus) error {
	if st == errSecItemNotFound {
		return ErrNotFound
	}
	buf := make([]byte, 256)
	C.kc_message(st, (*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	return fmt.Errorf("keychain: %s (OSStatus %d)", C.GoString((*C.char)(unsafe.Pointer(&buf[0]))), int(st))
}

func strs(service, account string) (*C.char, *C.char) { return C.CString(service), C.CString(account) }

// Set stores value, replacing an item with the same service and account. Only the program at exe
// is trusted to read it back without asking.
func Set(service, account string, value []byte, exe string) error {
	if len(value) == 0 {
		return errors.New("keychain: empty value")
	}
	s, a := strs(service, account)
	e := C.CString(exe)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(e))
	if st := C.kc_add(s, a, unsafe.Pointer(&value[0]), C.size_t(len(value)), e); st != 0 {
		return fail(st)
	}
	return nil
}

// Get returns the stored value. From a program the item does not trust, macOS asks the person first.
func Get(service, account string) ([]byte, error) {
	s, a := strs(service, account)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	var out unsafe.Pointer
	var n C.size_t
	if st := C.kc_get(s, a, &out, &n); st != 0 {
		return nil, fail(st)
	}
	defer C.free(out)
	return C.GoBytes(out, C.int(n)), nil
}

// Exists says whether the item is there. It reads attributes only, so it never reads the value and never prompts.
func Exists(service, account string) bool {
	s, a := strs(service, account)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	return C.kc_exists(s, a) == 0
}

// Delete removes the item; a missing item is not an error.
func Delete(service, account string) error {
	s, a := strs(service, account)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	if st := C.kc_delete(s, a); st != 0 && st != errSecItemNotFound {
		return fail(st)
	}
	return nil
}
