// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-12-16

package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shirtbrotherlabs/LatentTone/internal/auth"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
)

func TestSessionExpirySlidesWhileInUse(t *testing.T) {
	catalog, _ := dbtest.Open(t)
	u, err := catalog.CreateUser("slider", "hash")
	if err != nil {
		t.Fatal(err)
	}
	const ttl = 7 * 24 * time.Hour
	m := auth.NewManager(catalog, auth.AuthModeAuth, ttl, false)
	h := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.UserFrom(r.Context()) == nil {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	call := func(token string) *httptest.ResponseRecorder {
		t.Helper()
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		h.ServeHTTP(rr, req)
		return rr
	}
	expiry := func(token string) time.Time {
		t.Helper()
		s, err := catalog.GetAuthSession(token)
		if err != nil || s == nil {
			t.Fatalf("session %v %v", s, err)
		}
		e, err := time.Parse(time.RFC3339, s.ExpiresAt)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	// Fresh session: no extension, no cookie rewrite on every request.
	if _, err := catalog.CreateAuthSession("fresh-token", u.ID, ttl); err != nil {
		t.Fatal(err)
	}
	before := expiry("fresh-token")
	rr := call("fresh-token")
	if rr.Code != http.StatusOK || len(rr.Result().Cookies()) != 0 {
		t.Fatalf("fresh: code=%d cookies=%v", rr.Code, rr.Result().Cookies())
	}
	if !expiry("fresh-token").Equal(before) {
		t.Fatal("fresh session should not be extended")
	}

	// Session one hour from expiry: extended to a full TTL and cookie re-issued.
	if _, err := catalog.CreateAuthSession("old-token", u.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	rr = call("old-token")
	if rr.Code != http.StatusOK {
		t.Fatalf("old: code=%d", rr.Code)
	}
	if left := time.Until(expiry("old-token")); left < ttl-time.Minute {
		t.Fatalf("old session not extended: %v left", left)
	}
	cookies := rr.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != auth.CookieName || cookies[0].Value != "old-token" ||
		cookies[0].MaxAge != int(ttl.Seconds()) {
		t.Fatalf("cookie not re-issued: %v", cookies)
	}

	// Already expired: still rejected.
	if _, err := catalog.CreateAuthSession("dead-token", u.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.SQL.Exec(`UPDATE auth_sessions SET expires_at = ? WHERE id = ?`,
		time.Now().UTC().Add(-time.Minute).Format(time.RFC3339), "dead-token"); err != nil {
		t.Fatal(err)
	}
	if rr = call("dead-token"); rr.Code != http.StatusForbidden {
		t.Fatalf("expired session should be rejected, got %d", rr.Code)
	}
}
