package main

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>

// Creation posts the notification without waiting for a user response.
static CFUserNotificationRef showWarning(SInt32 *error) {
	const void *keys[] = {kCFUserNotificationAlertHeaderKey, kCFUserNotificationAlertMessageKey,
		kCFUserNotificationDefaultButtonTitleKey};
	const void *values[] = {CFSTR("Skai Studio is not responding"),
		CFSTR("Skai will keep waiting. Unsaved strokes may be lost if you force quit Studio."),
		CFSTR("Keep Waiting")};
	CFDictionaryRef options = CFDictionaryCreate(NULL, keys, values, 3,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFUserNotificationRef alert = CFUserNotificationCreate(NULL, 0, kCFUserNotificationCautionAlertLevel, error, options);
	CFRelease(options);
	return alert;
}

static void dismissWarning(CFUserNotificationRef alert) {
	CFUserNotificationCancel(alert);
	CFRelease(alert);
}
*/
import "C"

import "log"

func init() {
	packagedWarning = func() func() {
		var err C.SInt32
		alert := C.showWarning(&err)
		if alert == 0 {
			log.Printf("cannot display Studio warning (%d)", err)
			return nil
		}
		return func() { C.dismissWarning(alert) }
	}
}
