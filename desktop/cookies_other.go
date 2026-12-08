//go:build !linux || android

package desktop

// preparePort does nothing: WebView2 and WKWebView keep their cookies on disk
// on their own, and have a cookieStore that works.
func preparePort(string) {}
