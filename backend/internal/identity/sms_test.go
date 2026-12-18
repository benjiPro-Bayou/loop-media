package identity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAfroMessage(t *testing.T) {
	var got map[string]string
	ack := "success"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/send" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", 401)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"acknowledge":"` + ack + `","response":{"status":"Send"}}`))
	}))
	defer srv.Close()
	a := AfroMessage{Token: "tok", IdentifierID: "id1", SenderName: "Loop", BaseURL: srv.URL}
	if err := a.Send(t.Context(), "+251911234567", "Your Loop code is 123456"); err != nil {
		t.Fatal(err)
	}
	if got["to"] != "+251911234567" || got["from"] != "id1" || got["sender"] != "Loop" || got["message"] == "" {
		t.Fatalf("body = %v", got)
	}
	ack = "error"
	if err := a.Send(t.Context(), "+251911234567", "x"); err == nil {
		t.Fatal("error acknowledge accepted")
	}
	if err := (AfroMessage{Token: "bad", BaseURL: srv.URL}).Send(t.Context(), "+251911234567", "x"); err == nil {
		t.Fatal("401 accepted")
	}
}
