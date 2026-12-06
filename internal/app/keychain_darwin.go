package app

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>
#include <string.h>

static OSStatus ledger_get(const char *service, const char *account, void **data, UInt32 *length) {
    return SecKeychainFindGenericPassword(NULL, (UInt32)strlen(service), service, (UInt32)strlen(account), account, length, data, NULL);
}
static OSStatus ledger_set(const char *service, const char *account, const char *value, UInt32 length) {
    SecKeychainItemRef item = NULL;
    OSStatus status = SecKeychainFindGenericPassword(NULL, (UInt32)strlen(service), service, (UInt32)strlen(account), account, NULL, NULL, &item);
    if (status == errSecSuccess) {
        status = SecKeychainItemModifyAttributesAndData(item, NULL, length, value);
        CFRelease(item);
        return status;
    }
    if (status != errSecItemNotFound) return status;
    return SecKeychainAddGenericPassword(NULL, (UInt32)strlen(service), service, (UInt32)strlen(account), account, length, value, NULL);
}
static OSStatus ledger_delete(const char *service, const char *account) {
    SecKeychainItemRef item = NULL;
    OSStatus status = SecKeychainFindGenericPassword(NULL, (UInt32)strlen(service), service, (UInt32)strlen(account), account, NULL, NULL, &item);
    if (status != errSecSuccess) return status;
    status = SecKeychainItemDelete(item);
    CFRelease(item);
    return status;
}
*/
import "C"
import (
	"fmt"
	"sync"
	"unsafe"
)

// Keep values only in process memory to avoid repeated Keychain prompts while
// the app is running. Updates replace the cached value immediately.
var keyCache = struct {
	sync.Mutex
	values map[string]string
}{values: make(map[string]string)}

func keyGet(account string) (string, error) {
	keyCache.Lock()
	defer keyCache.Unlock()
	if value, ok := keyCache.values[account]; ok {
		return value, nil
	}
	service, name := C.CString(keychainService), C.CString(account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(name))
	var data unsafe.Pointer
	var length C.UInt32
	status := C.ledger_get(service, name, &data, &length)
	if status != 0 {
		return "", fmt.Errorf("Keychain error %d", int(status))
	}
	defer C.SecKeychainItemFreeContent(nil, data)
	value := C.GoStringN((*C.char)(data), C.int(length))
	keyCache.values[account] = value
	return value, nil
}

func keySet(account, value string) error {
	keyCache.Lock()
	defer keyCache.Unlock()
	service, name, secret := C.CString(keychainService), C.CString(account), C.CString(value)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(secret))
	status := C.ledger_set(service, name, secret, C.UInt32(len(value)))
	if status != 0 {
		return fmt.Errorf("Keychain error %d", int(status))
	}
	keyCache.values[account] = value
	return nil
}

func keyDelete(account string) error {
	keyCache.Lock()
	defer keyCache.Unlock()
	service, name := C.CString(keychainService), C.CString(account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(name))
	status := C.ledger_delete(service, name)
	if status != 0 {
		return fmt.Errorf("Keychain error %d", int(status))
	}
	delete(keyCache.values, account)
	return nil
}
