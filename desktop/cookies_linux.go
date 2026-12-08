//go:build linux && !android && cgo && !gtk3 && !purego

package desktop

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <stdlib.h>
#include <webkit/webkit.h>

static void keep_cookies(const char *file) {
	WebKitCookieManager *manager = webkit_network_session_get_cookie_manager(webkit_network_session_get_default());
	webkit_cookie_manager_set_persistent_storage(manager, file, WEBKIT_COOKIE_PERSISTENT_STORAGE_TEXT);
}

// view_constructed adds view_script at the start of each document of a new
// webview. Wails makes the webview and loads its first page in one call, so
// the script goes in when WebKit builds the view, before any page loads.
static char *view_script;
static void (*webkit_constructed)(GObject *);

static void view_constructed(GObject *object) {
	webkit_constructed(object);
	WebKitUserScript *script = webkit_user_script_new(view_script, WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES,
		WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
	webkit_user_content_manager_add_script(webkit_web_view_get_user_content_manager(WEBKIT_WEB_VIEW(object)), script);
	webkit_user_script_unref(script);
}

static void script_each_view(const char *source) {
	if (webkit_constructed != NULL) return;
	view_script = g_strdup(source);
	GObjectClass *class = g_type_class_ref(WEBKIT_TYPE_WEB_VIEW);
	webkit_constructed = class->constructed;
	class->constructed = view_constructed;
}
*/
import "C"

import "unsafe"

// persistCookies makes WebKit keep its cookies in file. Without it, WebKit
// keeps them in memory only, and a port-mode window loses the session of the
// app on each start. It runs on the main thread, before the first page loads.
func persistCookies(file string) {
	name := C.CString(file)
	defer C.free(unsafe.Pointer(name))
	C.keep_cookies(name)
}

// addCookieStore puts cookiestore.js at the start of each document of each
// webview that opens later. It runs on the main thread.
func addCookieStore(source string) {
	text := C.CString(source)
	defer C.free(unsafe.Pointer(text))
	C.script_each_view(text)
}
