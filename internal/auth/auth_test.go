package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func requestWithSession(value string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: value})
	return req
}

func TestSessionRoundTrip(t *testing.T) {
	a := New("secret", "")

	value, err := a.sign()
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if !a.IsAuthed(requestWithSession(value)) {
		t.Fatal("expected signed session to be valid")
	}
}

func TestTamperedSessionRejected(t *testing.T) {
	a := New("secret", "")

	value, err := a.sign()
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	tampered := value[:len(value)-1] + "0"
	if value[len(value)-1] == '0' {
		tampered = value[:len(value)-1] + "1"
	}
	if a.IsAuthed(requestWithSession(tampered)) {
		t.Fatal("expected tampered session to be rejected")
	}
}

func TestExpiredSessionRejected(t *testing.T) {
	a := New("secret", "")

	payload := fmt.Sprintf("%d.abcdef", time.Now().Add(-time.Hour).Unix())
	value := payload + "." + a.mac(payload)

	if a.IsAuthed(requestWithSession(value)) {
		t.Fatal("expected expired session to be rejected")
	}
}

func TestSessionFromDifferentPasswordRejected(t *testing.T) {
	first := New("secret", "")
	second := New("other-secret", "")

	value, err := first.sign()
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if second.IsAuthed(requestWithSession(value)) {
		t.Fatal("expected session from another secret to be rejected")
	}
}

func TestRequireWritesUnauthorized(t *testing.T) {
	a := New("secret", "")
	called := false
	handler := a.Require(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	recorder := httptest.NewRecorder()
	handler(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if called {
		t.Fatal("handler should not run without a session")
	}
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", recorder.Code)
	}
}

func TestExpiredPayloadStillHasValidMAC(t *testing.T) {
	a := New("secret", "")
	payload := "0.abcdef"
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	value := payload + "." + hex.EncodeToString(mac.Sum(nil))

	if a.IsAuthed(requestWithSession(value)) {
		t.Fatal("expected expired payload to be rejected")
	}
}
