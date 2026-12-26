package dashboards

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/internal/service/core"
)

const (
	fileKind = "dashboards"
	// fileVersion grows when a hub that knows only the older format would read a file wrong.
	fileVersion = 1
	maxFile     = 1 << 20
)

// DashboardFile carries dashboards from one hub to another. There is nothing of the first hub in it: no
// authors, ids of organizations or favorites, and projects are written by their short names.
type DashboardFile struct {
	Kazami     string           `json:"kazami" enum:"dashboards" description:"What is in the file"`
	Version    int              `json:"version" description:"Version of the format, 1 now"`
	Dashboards []DashboardInput `json:"dashboards"`

	bad     error            // why the file cannot be read
	reports []*GrafanaReport // for a file of Grafana, one for every dashboard
}

func refuse(key string, kv ...any) error {
	return apperr.New(http.StatusUnprocessableEntity, "bad_file", "err."+key, kv...)
}

var reUnknown = regexp.MustCompile(`unknown field "([^"]+)"`)

func strict(raw []byte, to any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(to)
}

// UnmarshalJSON reads a file that may be from a newer Kazami or written by hand. A person has to
// know what is wrong with it, so the reason stays in the file and is not an error of the request.
func (f *DashboardFile) UnmarshalJSON(raw []byte) error {
	f.bad = f.read(raw)
	return nil
}

func (f *DashboardFile) read(raw []byte) error {
	if len(raw) > maxFile {
		return refuse("fileBig")
	}
	if found, ok := grafanaOf(raw); ok {
		f.Kazami, f.Version = fileKind, fileVersion
		f.Dashboards, f.reports = fromGrafana(found)
		return nil
	}
	var head struct {
		Kazami     string            `json:"kazami"`
		Version    int               `json:"version"`
		Dashboards []json.RawMessage `json:"dashboards"`
	}
	if json.Unmarshal(raw, &head) != nil || head.Kazami != fileKind || head.Version < 1 {
		return refuse("fileOther")
	}
	if head.Version > fileVersion {
		return refuse("fileNewer", "version", head.Version, "known", fileVersion)
	}
	if err := strict(raw, &head); err != nil {
		return refuse("fileTop", "field", fieldOf(err))
	}
	if len(head.Dashboards) == 0 {
		return refuse("fileOther")
	}
	f.Kazami, f.Version = head.Kazami, head.Version
	for _, one := range head.Dashboards {
		var in DashboardInput
		if err := strict(one, &in); err != nil {
			var name struct {
				Title string `json:"title"`
			}
			_ = json.Unmarshal(one, &name) // it is only for the message
			if reUnknown.MatchString(err.Error()) {
				return refuse("fileField", "title", name.Title, "field", fieldOf(err))
			}
			return refuse("fileWrong", "title", name.Title, "field", fieldOf(err))
		}
		f.Dashboards = append(f.Dashboards, in)
	}
	return nil
}

func fieldOf(err error) string {
	if found := reUnknown.FindStringSubmatch(err.Error()); found != nil {
		return found[1]
	}
	var wrong *json.UnmarshalTypeError
	if errors.As(err, &wrong) {
		return wrong.Field
	}
	return ""
}

// check has the same rules as a new dashboard, but tells where the mistake is.
func (f *DashboardFile) check() error {
	if f.bad != nil {
		return f.bad
	}
	if len(f.Dashboards) == 0 {
		return refuse("fileOther")
	}
	for i := range f.Dashboards {
		in := &f.Dashboards[i]
		if in.Icon == "" {
			in.Icon = "dashboard"
		}
		if in.Color == "" {
			in.Color = "navy"
		}
		for k := range in.Widgets {
			w := &in.Widgets[k]
			if w.ID == "" {
				w.ID = fmt.Sprintf("w%d", k+1)
			}
			if types[w.Type] == "" {
				return refuse("fileType", "title", in.Title, "widget", w.Title, "type", w.Type)
			}
			if p := w.Data.Preset; p != nil && !presets.KnownWidget(p.ID) {
				return refuse("filePreset", "title", in.Title, "widget", w.Title, "id", p.ID)
			}
		}
		if len(in.Widgets) > maxWidgets {
			return refuse("fileWidgets", "title", in.Title, "n", maxWidgets)
		}
		var wrong *apperr.Error
		if err := in.check(); errors.As(err, &wrong) {
			return refuse("fileWrong", "title", in.Title, "field", slices.Min(slices.Collect(maps.Keys(wrong.Fields))))
		} else if err != nil {
			return err
		}
	}
	return nil
}

// Export writes dashboards into a file: one of them, or all that the caller may see if the id is empty.
func (s *Service) Export(ctx context.Context, m *core.Membership, dashboardID string) (DashboardFile, error) {
	out := DashboardFile{Kazami: fileKind, Version: fileVersion, Dashboards: []DashboardInput{}}
	q := s.Store.Read()
	if dashboardID != "" {
		r, err := see(ctx, q, m, dashboardID)
		if err != nil {
			return out, err
		}
		d, err := dashboardOf(r)
		out.Dashboards = append(out.Dashboards, d.input())
		return out, err
	}
	if !Anywhere(m) {
		return out, forbidden(authz.Read)
	}
	rows, err := q.ListDashboards(ctx, m.Org.ID)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		if !may(m, r.ProjectID, authz.Read) {
			continue
		}
		d, err := dashboardOf(r)
		if err != nil {
			return out, err
		}
		out.Dashboards = append(out.Dashboards, d.input())
	}
	return out, nil
}
