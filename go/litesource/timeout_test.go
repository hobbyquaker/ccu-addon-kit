package litesource_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

// A call that lasts: the server answers after delay.
func slowServer(t *testing.T, delay time.Duration) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"done"}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestCallTimeout(t *testing.T) {
	const delay = 300 * time.Millisecond
	s := slowServer(t, delay)
	short, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	for _, tc := range []struct {
		name    string
		timeout time.Duration // the client's
		ctx     context.Context
		ok      bool
	}{
		{"the client's default lets it finish", 0, context.Background(), true},
		{"the client's cap ends it", 100 * time.Millisecond, context.Background(), false},
		{"a longer cap of the call's own", 100 * time.Millisecond, litesource.WithCallTimeout(context.Background(), 2*time.Second), true},
		{"no cap for the call", 100 * time.Millisecond, litesource.WithCallTimeout(context.Background(), 0), true},
		{"no cap for the client", -1, context.Background(), true},
		{"a shorter cap of the call's own", 0, litesource.WithCallTimeout(context.Background(), 100*time.Millisecond), false},
		{"the context's deadline still ends it", 100 * time.Millisecond, litesource.WithCallTimeout(short, 0), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := litesource.New(s.URL, nil)
			if tc.timeout != 0 {
				c.Timeout = tc.timeout
			}
			start := time.Now()
			res, err := c.Call(tc.ctx, "BidCos-RF", "updateFirmware", []string{"ABC0000001"})
			if tc.ok {
				if err != nil || string(res) != `"done"` {
					t.Fatalf("Call = %s, %v; want \"done\"", res, err)
				}
				return
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Call err = %v; want a deadline", err)
			}
			if took := time.Since(start); took >= delay {
				t.Fatalf("the call took %v; it should have ended before the answer", took)
			}
		})
	}
}

func TestDefaultTimeout(t *testing.T) {
	if got := litesource.New("", nil).Timeout; got != 60*time.Second {
		t.Fatalf("Timeout = %v; want 60s", got)
	}
}
