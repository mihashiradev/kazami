package httpapi

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProfile(t *testing.T) {
	_, b := ready(t)
	me := b.signedIn()
	version := me["version"].(float64)
	require.EqualValues(t, 1, version)

	res := b.ok("PATCH", "/me", m{"name": " Olha K. ", "title": "SRE", "telegram": "olha_k", "lang": "en"}, "If-Match", `"1"`)
	require.Equal(t, "Olha K.", res.at("name"))
	require.Equal(t, "en", res.at("lang"))
	require.EqualValues(t, 2, res.at("version"))
	b.do("PATCH", "/me", m{"name": "Other"}, "If-Match", `"1"`).fails(412, "version_mismatch")
	fields := b.do("PATCH", "/me", m{"name": "  ", "lang": "tlh", "telegram": "a b"}).fails(422, "validation_failed").at("error", "fields")
	require.Len(t, fields, 3)

	require.Equal(t, "Olha K.", b.signedIn()["name"])
}

func TestAvatar(t *testing.T) {
	_, b := ready(t)
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	img.Set(5, 5, color.Black)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	got := b.ok("PATCH", "/me", m{"avatar": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}).at("avatar").(string)
	raw, ok := strings.CutPrefix(got, "data:image/jpeg;base64,")
	require.True(t, ok)
	jpg, err := base64.StdEncoding.DecodeString(raw)
	require.NoError(t, err)
	small, err := jpeg.Decode(bytes.NewReader(jpg))
	require.NoError(t, err)
	require.Equal(t, image.Pt(160, 160), small.Bounds().Size())

	b.do("PATCH", "/me", m{"avatar": "data:image/svg+xml;base64,PHN2Zy8+"}).fails(422, "validation_failed")
	b.do("PATCH", "/me", m{"avatar": "https://example.com/a.png"}).fails(422, "validation_failed")
	require.Empty(t, b.ok("PATCH", "/me", m{"avatar": ""}).at("avatar"))
}

func TestChangePassword(t *testing.T) {
	h, b := ready(t)
	other := h.client().login(ownerEmail, ownerPassword)
	b.do("POST", "/me/password", m{"current": "wrong", "next": "a brand new password"}).fails(422, "validation_failed")
	b.do("POST", "/me/password", m{"current": ownerPassword, "next": "short"}).fails(422, "validation_failed")
	b.do("POST", "/me/password", m{"current": ownerPassword, "next": ownerPassword}).fails(422, "validation_failed")
	b.ok("POST", "/me/password", m{"current": ownerPassword, "next": "a brand new password"})
	b.ok("GET", "/me", nil)
	other.ok("GET", "/me", nil) // ending other sessions is a separate button
	h.client().login(ownerEmail, "a brand new password")
}

func TestSessions(t *testing.T) {
	h, b := ready(t)
	second := h.client().login(ownerEmail, ownerPassword)
	third := h.client().login(ownerEmail, ownerPassword)

	items := b.ok("GET", "/me/sessions", nil).at("items").([]any)
	require.Len(t, items, 3)
	id := second.signedIn()["session"].(m)["id"].(string)
	b.ok("DELETE", "/me/sessions/"+id, nil)
	second.do("GET", "/me", nil).fails(401, "unauthorized")
	b.do("DELETE", "/me/sessions/"+id, nil).fails(404, "not_found")
	b.ok("DELETE", "/me/sessions/others", nil)
	third.do("GET", "/me", nil).fails(401, "unauthorized")
	require.Len(t, b.ok("GET", "/me/sessions", nil).at("items"), 1)
}

func TestPrefsAndNotify(t *testing.T) {
	_, b := ready(t)
	require.Nil(t, b.ok("GET", "/me/prefs/layout.sidebar", nil).at("value"))
	b.ok("PATCH", "/me/prefs/layout.sidebar", m{"value": m{"collapsed": true}})
	require.Equal(t, true, b.ok("GET", "/me/prefs/layout.sidebar", nil).at("value", "collapsed"))
	require.Equal(t, m{"collapsed": true}, b.signedIn()["prefs"].(m)["layout.sidebar"])
	b.do("PATCH", "/me/prefs/bad%20key", m{"value": 1}).fails(404, "not_found")

	before := b.ok("GET", "/me/notify", nil).json()
	after := b.ok("PATCH", "/me/notify", m{"quietFrom": "21:30"}).json()
	require.Equal(t, "21:30", after["quietFrom"])
	require.Equal(t, before["quietTo"], after["quietTo"])
	b.do("PATCH", "/me/notify", m{"quietFrom": "25:00"}).fails(422, "validation_failed")
}
