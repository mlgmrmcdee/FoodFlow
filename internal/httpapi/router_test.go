package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }
func TestReady(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{{nil, 200}, {errors.New("offline"), 503}} {
		w := httptest.NewRecorder()
		NewRouter(fakeDB{c.err}).ServeHTTP(w, httptest.NewRequest("GET", "/api/ready", nil))
		if w.Code != c.want {
			t.Fatalf("got %d want %d", w.Code, c.want)
		}
	}
}
