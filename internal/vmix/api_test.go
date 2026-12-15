package vmix

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAsk(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			http.NotFound(w, r)
			return
		}
		// The start of what vMix 30.0.0.38's API answers.
		w.Write([]byte(`<vmix><version>30.0.0.38</version><edition>4K</edition>` +
			`<preset>C:\Users\someone\Documents\vMixStorage\Show.vmix</preset><inputs></inputs></vmix>`))
	}))
	defer server.Close()
	s, err := ask(server.URL + "/api")
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != "30.0.0.38" || s.Edition != "4K" {
		t.Errorf("state %+v", s)
	}
	if _, err := ask(server.URL + "/elsewhere"); err == nil {
		t.Error("a 404 was taken for vMix's state")
	}
}

func TestAskRefusesHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body>another program</body></html>`))
	}))
	defer server.Close()
	if s, err := ask(server.URL); err == nil {
		t.Errorf("took %+v from another program", s)
	}
}
