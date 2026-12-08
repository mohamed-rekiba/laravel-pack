package desktop

import (
	"net"
	"net/http"
	"testing"
	"time"
)

// A program on the local socket is another site to the app, whatever it
// claims.
func TestTheLocalSocketGivesTheAppNoSecFetchSite(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan http.Header, 1)
	stop := serveLocal(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Clone()
	}), "localhost", listener, func() {})
	t.Cleanup(func() { stop(time.Second) })

	r, _ := http.NewRequest(http.MethodPost, "http://"+listener.Addr().String()+"/notes", nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if site := (<-got).Get("Sec-Fetch-Site"); site != "" {
		t.Errorf("Sec-Fetch-Site = %q, want none", site)
	}
}
