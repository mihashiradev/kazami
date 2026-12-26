package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/service/core"
)

const (
	maxBody     = 1 << 20
	maxBodyMe   = 14 << 20 // a 10 MB photo in base64
	maxBodyFile = 2 << 20  // a file with dashboards up to 1 MB and the answers about it
	bodyTimeout = 30 * time.Second
)

// access says who may call a route.
type access int

const (
	public      access = iota // anyone, at any time
	setupStart                // anyone, until the hub is configured
	setupToken                // a browser that entered the setup code
	anonymous                 // anyone, once the hub is configured
	personal                  // a signed-in person
	personalMFA               // the same, and also a person who still has to set up the second factor
	inOrg                     // a member with the given permission, or an API token
	inOrgPerson               // the same, but not a token
	inProject                 // like inOrg, but the role in the project counts too
	tokenOrg                  // only an API token, the organization is the one of the token
	hubOwner                  // a person who takes care of the hub itself: an owner of the first organization
)

// route is one line of the API: both the handler and the specification come from it.
type route struct {
	method, path string // the path is relative to /api/v1
	access       access
	area         authz.Area
	level        authz.Level
	tag, summary string
	endpoint     endpoint
}

// call is a request on its way through a handler.
type call struct {
	w      http.ResponseWriter
	r      *http.Request
	client core.Client
	who    *core.Identity   // nil for anonymous requests
	org    *core.Membership // only for routes of an organization
}

// endpoint is a handler with the types of its input and output.
type endpoint struct {
	in, out any
	stream  bool
	file    string // type of the content if the answer is a file
	serve   func(ctx context.Context, c *call) error
}

// empty is an answer without a body.
type empty struct{}

// on makes an endpoint from a function. Fields of In with the tags "path", "query" and
// "header" come from the request, the others from the JSON body.
func on[In, Out any](fn func(ctx context.Context, c *call, in In) (Out, error)) endpoint {
	var in In
	var out Out
	return endpoint{in: in, out: out, serve: func(ctx context.Context, c *call) error {
		var in In
		if err := decode(c, &in); err != nil {
			return err
		}
		out, err := fn(ctx, c, in)
		if err != nil {
			return err
		}
		if _, ok := any(out).(empty); ok {
			c.w.Header().Set("Cache-Control", "no-store")
			c.w.WriteHeader(http.StatusNoContent)
			return nil
		}
		writeJSON(c.w, http.StatusOK, out)
		return nil
	}}
}

// stream makes an endpoint that answers with server-sent events of type Event.
func stream[In, Event any](fn func(ctx context.Context, c *call, in In) error) endpoint {
	var in In
	var out Event
	return endpoint{in: in, out: out, stream: true, serve: func(ctx context.Context, c *call) error {
		var in In
		if err := decode(c, &in); err != nil {
			return err
		}
		return fn(ctx, c, in)
	}}
}

// file makes an endpoint that answers with a file. fn writes the headers itself, but only when it
// is sure of success.
func file[In any](kind string, fn func(ctx context.Context, c *call, in In) error) endpoint {
	e := stream[In, string](fn)
	e.stream, e.file = false, kind
	return e
}

// hasBody reports whether a type has fields that come from the JSON body.
func hasBody(t reflect.Type) bool {
	for f := range t.Fields() {
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			if hasBody(f.Type) {
				return true
			}
			continue
		}
		if name, ok := f.Tag.Lookup("json"); ok && name != "-" {
			return true
		}
	}
	return false
}

func decode(c *call, in any) error {
	v := reflect.ValueOf(in).Elem()
	f := apperr.Fields{}
	fillParams(c.r, v, f)
	if err := f.Err(); err != nil {
		return err
	}
	if !hasBody(v.Type()) {
		return nil
	}
	if kind, _, err := mime.ParseMediaType(c.r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		return apperr.New(http.StatusUnsupportedMediaType, "bad_content_type", "err.badRequest")
	}
	// The server has no common read timeout because of streams, so a slow body is limited here.
	// The deadline must be lifted afterwards: it would also cancel the context of the handler.
	rc := http.NewResponseController(c.w)
	_ = rc.SetReadDeadline(time.Now().Add(bodyTimeout)) // tests do not support it
	defer func() { _ = rc.SetReadDeadline(time.Time{}) }()

	limit := int64(maxBody)
	switch {
	case strings.HasSuffix(c.r.URL.Path, "/me"):
		limit = maxBodyMe
	case strings.HasSuffix(c.r.URL.Path, "/dashboards/import"):
		limit = maxBodyFile
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.w, c.r.Body, limit))
	dec.DisallowUnknownFields() // a misspelled field must not be silently ignored
	err := dec.Decode(in)
	if err == nil {
		if _, err = dec.Token(); errors.Is(err, io.EOF) {
			return nil
		}
		return apperr.BadRequest()
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return apperr.New(http.StatusRequestEntityTooLarge, "too_large", "err.tooLarge")
	}
	var wrong *json.UnmarshalTypeError
	if errors.As(err, &wrong) && wrong.Field != "" {
		return apperr.Field(wrong.Field, "err.value")
	}
	return apperr.BadRequest()
}

func fillParams(r *http.Request, v reflect.Value, f apperr.Fields) {
	for i := range v.NumField() {
		field, value := v.Type().Field(i), v.Field(i)
		if field.Anonymous && field.Type.Kind() == reflect.Struct {
			fillParams(r, value, f)
			continue
		}
		var raw, name string
		if name = field.Tag.Get("path"); name != "" {
			raw = r.PathValue(name)
		} else if name = field.Tag.Get("query"); name != "" {
			if value.Kind() == reflect.Slice {
				value.Set(reflect.ValueOf(r.URL.Query()[name]))
				continue
			}
			raw = r.URL.Query().Get(name)
		} else if name = field.Tag.Get("header"); name != "" {
			raw = strings.Trim(strings.TrimPrefix(r.Header.Get(name), "W/"), `"`)
		}
		if raw == "" {
			continue
		}
		if value.Kind() == reflect.String {
			value.SetString(raw)
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			f.Add(name, "err.value")
			continue
		}
		value.SetInt(n)
	}
}

type errorBody struct {
	Error errorInfo `json:"error"`
}

type errorInfo struct {
	Code               string            `json:"code" description:"Stable name for programs"`
	Message            string            `json:"message" description:"Text for people in the language of Accept-Language"`
	Fields             map[string]string `json:"fields,omitempty"`
	RequiredPermission string            `json:"requiredPermission,omitempty"`
	Position           *int              `json:"position,omitempty" description:"Where a query is wrong, in UTF-16 units from the start"`
	Query              string            `json:"query,omitempty" description:"The letter of the wrong query of a widget: A, B…"`
}

func errorInfoOf(e *apperr.Error, lang i18n.Lang) errorInfo {
	info := errorInfo{Code: e.Code, Message: i18n.T(lang, e.Message), RequiredPermission: e.Permission, Position: e.Position, Query: e.Query}
	if len(e.Fields) > 0 {
		info.Fields = make(map[string]string, len(e.Fields))
		for name, m := range e.Fields {
			info.Fields[name] = i18n.T(lang, m)
		}
	}
	return info
}

// statusClientGone is the status that nginx uses when the client did not wait for the answer.
const statusClientGone = 499

// expected turns an error into one for the client; anything unknown becomes a 500 and goes to the log.
func (a *api) expected(r *http.Request, w http.ResponseWriter, err error) *apperr.Error {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e
	}
	if r.Context().Err() != nil {
		return apperr.New(statusClientGone, "canceled", "err.internal") // nobody reads the answer, the status is for the log
	}
	a.Log.ErrorContext(r.Context(), "request failed", "error", err, "request_id", w.Header().Get(headerRequestID))
	return apperr.New(http.StatusInternalServerError, "internal", "err.internal")
}

func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	e := a.expected(r, w, err)
	if e.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(e.RetryAfter.Seconds())+1))
	}
	writeJSON(w, e.Status, errorBody{Error: errorInfoOf(e, i18n.FromHeader(r.Header.Get("Accept-Language")))})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the client is gone, nothing to do
}
