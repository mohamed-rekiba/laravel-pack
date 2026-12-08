package pack

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// windowLoads stands in for the window: it records each path that the
// window would load.
func windowLoads(t *testing.T) chan string {
	t.Helper()
	loads := make(chan string, 4)
	UseLoader(func(path string) { loads <- path })
	t.Cleanup(func() { UseLoader(nil) })
	return loads
}

func TestLoopbackLoadsTheOneRedirectInTheWindow(t *testing.T) {
	loads := windowLoads(t)

	redirect, err := Loopback("/auth/google/callback")
	if err != nil {
		t.Fatal(err)
	}
	address, err := url.Parse(redirect)
	if err != nil {
		t.Fatal(err)
	}
	if address.Scheme != "http" || address.Hostname() != "127.0.0.1" || address.Port() == "" || address.Path != "/auth/google/callback" {
		t.Fatalf("redirect = %s, want http://127.0.0.1:<port>/auth/google/callback", redirect)
	}

	res, err := http.Get(redirect + "?code=abc&state=xyz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "close this tab") {
		t.Fatalf("browser got %d %q, want 200 and a page that says to close the tab", res.StatusCode, body)
	}
	if got := <-loads; got != "/auth/google/callback?code=abc&state=xyz" {
		t.Fatalf("window loaded %q", got)
	}

	// The code works once: the address closes after the one redirect.
	deadline := time.Now().Add(2 * time.Second)
	for {
		res, err := http.Get(redirect + "?code=again")
		if err != nil {
			break
		}
		_ = res.Body.Close()
		if time.Now().After(deadline) {
			t.Fatalf("the loopback address still answers after the redirect: %d", res.StatusCode)
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case got := <-loads:
		t.Fatalf("window loaded a second redirect %q", got)
	default:
	}
}

func TestLoopbackIgnoresOtherRequests(t *testing.T) {
	loads := windowLoads(t)
	redirect, err := Loopback("/callback")
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(redirect, "/callback")

	for _, request := range []func() (*http.Response, error){
		func() (*http.Response, error) { return http.Get(base + "/favicon.ico") },
		func() (*http.Response, error) { return http.Post(redirect+"?code=1", "text/plain", nil) },
		func() (*http.Response, error) {
			// A page of another site that a DNS name points at 127.0.0.1.
			r, _ := http.NewRequest(http.MethodGet, redirect+"?code=1", nil)
			r.Host = "attacker.example:" + strings.TrimPrefix(base, "http://127.0.0.1:")
			return http.DefaultClient.Do(r)
		},
	} {
		res, err := request()
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode == http.StatusOK {
			t.Fatalf("%s %s: got 200", res.Request.Method, res.Request.URL)
		}
	}
	select {
	case got := <-loads:
		t.Fatalf("window loaded %q", got)
	default:
	}

	// The redirect still works after them.
	res, err := http.Get(redirect + "?code=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if got := <-loads; got != "/callback?code=1" {
		t.Fatalf("window loaded %q", got)
	}
}

func TestLoopbackClosesWhenNoRedirectComes(t *testing.T) {
	windowLoads(t)
	wait := loopbackWait
	loopbackWait = 50 * time.Millisecond
	t.Cleanup(func() { loopbackWait = wait })

	redirect, err := Loopback("/callback")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if res, err := http.Get(redirect); err == nil {
		_ = res.Body.Close()
		t.Fatalf("the loopback address still answers after the wait: %d", res.StatusCode)
	}
}

func TestLoopbackNeedsTheWindow(t *testing.T) {
	UseLoader(nil)
	if _, err := Loopback("/callback"); err == nil {
		t.Fatal("Loopback with no window: want an error")
	}
	windowLoads(t)
	if _, err := Loopback("callback"); err == nil {
		t.Fatal("Loopback of a path with no leading slash: want an error")
	}
}
