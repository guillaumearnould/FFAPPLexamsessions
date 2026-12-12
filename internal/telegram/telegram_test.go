package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const token = "123:SECRET"

func TestSend(t *testing.T) {
	var got map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	c := New(token, "42", srv.Client())
	c.BaseURL = srv.URL
	if err := c.Send(context.Background(), "<b>bonjour</b>"); err != nil {
		t.Fatal(err)
	}
	if path != "/bot"+token+"/sendMessage" || got["chat_id"] != "42" || got["text"] != "<b>bonjour</b>" {
		t.Errorf("requête %s %v", path, got)
	}
}

func TestErrorsNeverContainToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
	}))
	c := New(token, "42", srv.Client())
	c.BaseURL = srv.URL
	refused := c.Send(context.Background(), "x")
	srv.Close()
	unreachable := c.Send(context.Background(), "x")
	c.BaseURL = "http://\x7f"
	malformed := c.Send(context.Background(), "x")

	for _, err := range []error{refused, unreachable, malformed} {
		if err == nil {
			t.Error("erreur attendue")
		} else if strings.Contains(err.Error(), "SECRET") {
			t.Errorf("token exposé : %v", err)
		}
	}
}

func TestSplit(t *testing.T) {
	message := strings.Repeat("une ligne é\n", 50)
	parts := split(message, 100)
	if strings.Join(parts, "") != message {
		t.Error("contenu altéré")
	}
	for _, p := range parts {
		if len([]rune(p)) > 100 || !strings.HasSuffix(p, "\n") {
			t.Errorf("partie invalide : %q", p)
		}
	}
	if got := split("court", 100); len(got) != 1 || got[0] != "court" {
		t.Errorf("message court : %q", got)
	}
}
