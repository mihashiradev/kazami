package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

type m = map[string]any

// api is a browser of the owner.
type api struct {
	base, csrf string
	http       *http.Client
}

func (a *api) call(ctx context.Context, method, path string, body, out any) error {
	var in io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+"/api/v1"+path, in)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kazami-CSRF", a.csrf)
	res, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, raw[:min(len(raw), 300)])
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// place is a project with the keys of its agents and programs.
type place struct{ org, project, agentKey, sourceKey string }

// prepare finishes the wizard, then makes organizations, projects and keys.
func prepare(ctx context.Context, o options) ([]place, *api, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, nil, err
	}
	a := &api{base: strings.TrimRight(o.hub, "/"), http: &http.Client{Jar: jar, Timeout: time.Minute, Transport: &http.Transport{MaxIdleConnsPerHost: 50}}}
	if err := a.call(ctx, "POST", "/setup/verify", m{"code": o.code}, nil); err != nil {
		return nil, nil, err
	}
	first := "load-1"
	if err := a.call(ctx, "POST", "/setup/apply", m{
		"org":    m{"name": "Load 1", "slug": first, "timezone": "UTC", "timeFormat": "24"},
		"owner":  m{"name": "Load", "email": "load@example.com", "password": rand.Text(), "lang": "en"},
		"signin": m{"sso": false}, "mail": m{"enabled": false}, "ai": m{"enabled": false},
		"data": m{"retention": m{"metrics": 30, "logs": 14}, "backups": false},
	}, nil); err != nil && !strings.Contains(err.Error(), "invalid character") { // the answer is a stream of events
		return nil, nil, err
	}
	var me struct {
		CSRF string `json:"csrfToken"`
	}
	if err := a.call(ctx, "GET", "/me", nil, &me); err != nil {
		return nil, nil, err
	}
	a.csrf = me.CSRF

	places := make([]place, o.projects)
	for i := range places {
		n := i%o.orgs + 1
		org := fmt.Sprintf("load-%d", n)
		if i == n-1 && n > 1 {
			if err := a.call(ctx, "POST", "/orgs", m{"name": fmt.Sprintf("Load %d", n), "slug": org}, nil); err != nil {
				return nil, nil, err
			}
		}
		var project struct {
			ID string `json:"id"`
		}
		path := "/orgs/" + url.PathEscape(org)
		if err := a.call(ctx, "POST", path+"/projects", m{"name": fmt.Sprintf("Shop %02d", i+1), "tint": "blue"}, &project); err != nil {
			return nil, nil, err
		}
		places[i] = place{org: org, project: project.ID}
		for kind, to := range map[string]*string{"agent": &places[i].agentKey, "source": &places[i].sourceKey} {
			var key struct {
				Value string `json:"token"`
			}
			if err := a.call(ctx, "POST", path+"/ingest-keys", m{"kind": kind, "name": "load", "project": project.ID}, &key); err != nil {
				return nil, nil, err
			}
			*to = key.Value
		}
	}
	return places, a, nil
}

// page is one request of a page of the UI.
type page struct {
	name, method, path string
	body               any
}

func prom(name, query string, back time.Duration, now time.Time) page {
	step := max(back/240, 15*time.Second)
	return page{name, "GET", "/prom/api/v1/query_range?" + url.Values{
		"query": {query}, "start": {fmt.Sprint(now.Add(-back).Unix())}, "end": {fmt.Sprint(now.Unix())}, "step": {fmt.Sprint(int(step.Seconds()))},
	}.Encode(), nil}
}

// pages are the requests that the screens make most, from light to heavy ones.
func pages(p place, now time.Time) []page {
	logs := func(name, path string, back time.Duration, more m) page {
		body := m{"from": now.Add(-back).UTC().Format(time.RFC3339Nano), "to": now.UTC().Format(time.RFC3339Nano)}
		for k, v := range more {
			body[k] = v
		}
		return page{name, "POST", "/logs/" + path, body}
	}
	return []page{
		{"hosts", "GET", "/hosts", nil},
		{"containers of all hosts", "GET", "/containers", nil},
		{"alerts", "GET", "/alerts", nil},
		prom("processor of all hosts, 1 h", "max by (host) (host_cpu_usage_percent{})", time.Hour, now),
		prom("network of all hosts, 1 h", "sum by (host) (rate(host_network_receive_bytes_total{}[1m])) * 8 / 1e6", time.Hour, now),
		prom("containers of a project, 1 h", fmt.Sprintf("topk(10, container_memory_rss_bytes{project=%q})", p.project), time.Hour, now),
		prom("requests of a project, 1 h", fmt.Sprintf("sum by (code) (rate(app_requests_total{project=%q}[5m]))", p.project), time.Hour, now),
		prom("quantile of a project, 1 h", fmt.Sprintf("histogram_quantile(0.95, sum by (le) (rate(app_request_seconds_bucket{project=%q}[5m])))", p.project), time.Hour, now),
		prom("requests of the organization, 1 h", "topk(10, sum by (project) (rate(app_requests_total[5m])))", time.Hour, now),
		logs("last lines", "search", time.Hour, nil),
		logs("errors in logs", "search", time.Hour, m{"level": []string{"error"}}),
		logs("a word in logs", "search", time.Hour, m{"query": "timeout"}),
		logs("chart of logs", "histogram", time.Hour, m{"buckets": 60}),
	}
}

// browse opens pages one after another.
func (a *api) browse(ctx context.Context, n int, o options, places []place, s *stats) {
	for i := n * 5; ctx.Err() == nil; i++ {
		p := places[(n+i/13*7)%len(places)]
		all := pages(p, time.Now())
		one := all[i%len(all)]
		started := time.Now()
		var answer json.RawMessage
		err := a.call(ctx, one.method, "/orgs/"+p.org+one.path, one.body, &answer)
		if ctx.Err() != nil {
			return
		}
		took := time.Since(started)
		if bytes.Contains(answer, []byte(`"result":[]`)) {
			err = errors.New("there is no data in the answer")
		}
		s.page(one.name, took, err)
		wait(ctx, o.think)
	}
}

func wait(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
