//go:build darwin && cgo

package profiles

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#cgo CFLAGS: -Wno-deprecated-declarations
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

// Use the login keychain directly. The secret never appears in process arguments.
static OSStatus credential(int op, const char *id, const char *secret, UInt32 *size, void **data) {
 const char *service = "FantasyHub.Chat.v1";
 if(op==1) return SecKeychainAddGenericPassword(NULL,strlen(service),service,strlen(id),id,strlen(secret),secret,NULL);
 SecKeychainItemRef item=NULL;
 OSStatus rc=SecKeychainFindGenericPassword(NULL,strlen(service),service,strlen(id),id,size,data,&item);
 if(rc==0 && op==2) rc=SecKeychainItemDelete(item);
 if(item) CFRelease(item);
 return rc;
}
*/
import "C"
import "unsafe"

func credential(op int, id, key string) (string, error) {
	a, b := C.CString(id), C.CString(key)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(b))
	var n C.UInt32
	var p unsafe.Pointer
	rc := C.credential(C.int(op), a, b, &n, &p)
	if p != nil {
		defer C.SecKeychainItemFreeContent(nil, p)
	}
	if rc != 0 {
		return "", errVault
	}
	if op != 0 {
		return "", nil
	}
	return C.GoStringN((*C.char)(p), C.int(n)), nil
}
