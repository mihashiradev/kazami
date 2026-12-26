package hosts

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	maxLogFiles   = 20
	maxLogName    = 100
	maxLogPath    = 300
	maxLogFolders = 20
	maxFoundLogs  = 50
)

// LogFile is a file whose lines the agent sends, or a mask of files.
type LogFile struct {
	Path string `json:"path" description:"Full path on the host; * and ? in it make a mask"`
	Name string `json:"name" description:"Name of the source of the lines"`
}

// LogAccess is what the agent of a host tells about files with logs.
type LogAccess struct {
	State   string          `json:"state" enum:",on,off" description:"off if the owner of the machine forbade to read files, empty if the agent is too old"`
	Folders []string        `json:"folders" description:"Where the agent may read"`
	Found   []string        `json:"found" description:"Files there that look like logs"`
	Status  []LogFileStatus `json:"status"`
}

// LogFileStatus tells what became of a path.
type LogFileStatus struct {
	Path  string `json:"path"`
	Files int64  `json:"files" description:"That are read now"`
	Code  string `json:"code" enum:",none,forbidden,denied,outside,binary,too_many,behind,failed" description:"Empty if all is well"`
}

func accessOf(r *agentproto.Report) LogAccess {
	agent := r.GetAgent()
	out := LogAccess{Folders: []string{}, Found: []string{}, Status: []LogFileStatus{}}
	if on := agent.GetLogFiles(); on == agentproto.LogFilesOn || on == agentproto.LogFilesOff {
		out.State = on
	}
	paths := func(list []string, count int) []string {
		list = slices.DeleteFunc(slices.Clone(list), func(p string) bool { return !agentproto.ValidLogPath(p) })
		return append([]string{}, list[:min(len(list), count)]...)
	}
	out.Folders, out.Found = paths(agent.GetLogFolders(), maxLogFolders), paths(agent.GetFoundLogs(), maxFoundLogs)
	for _, s := range r.GetLogFiles()[:min(len(r.GetLogFiles()), maxLogFiles)] {
		out.Status = append(out.Status, LogFileStatus{Path: clip(s.GetPath(), maxLogPath), Files: int64(s.GetFiles()), Code: clip(s.GetCode(), maxTag)})
	}
	return out
}

// Config is what the agent has to do.
func (l Logs) Config(perSecond uint32) *agentproto.LogConfig {
	c := &agentproto.LogConfig{Containers: l.Containers, Journal: l.System, LinesPerSecond: perSecond}
	for _, f := range l.Files {
		c.Files = append(c.Files, &agentproto.LogFiles{Path: f.Path, Name: f.Name})
	}
	return c
}

// New reports whether the agent has not told anything about some of the files yet: a person may be
// waiting for that.
func (l Logs) New(r *agentproto.Report) bool {
	return r.GetAgent().GetLogFiles() == agentproto.LogFilesOn && slices.ContainsFunc(l.Files, func(f LogFile) bool {
		return !slices.ContainsFunc(r.GetLogFiles(), func(s *agentproto.LogFilesStatus) bool { return s.GetPath() == f.Path })
	})
}

func checkLogFiles(list []LogFile) error {
	if len(list) > maxLogFiles {
		return apperr.Field("files", "err.tooMany", "n", maxLogFiles)
	}
	f := apperr.Fields{}
	for i := range list {
		one := &list[i]
		one.Path, one.Name = strings.TrimSpace(one.Path), strings.TrimSpace(one.Name)
		at := fmt.Sprintf("files.%d.", i)
		switch {
		case !agentproto.ValidLogPath(one.Path):
			f.Add(at+"path", "err.logPath")
		case slices.ContainsFunc(list[:i], func(o LogFile) bool { return o.Path == one.Path }):
			f.Add(at+"path", "err.logPathTwice")
		}
		if !valid.Text(one.Name, 1, maxLogName) {
			f.Add(at+"name", "err.value")
		}
	}
	return f.Err()
}

func logFileTexts(list []LogFile) []string {
	out := []string{}
	for _, f := range list {
		out = append(out, f.Name+": "+f.Path)
	}
	return out
}

// SetLogs chooses which logs the agent of a host collects. It learns that with its next report.
func (s *Service) SetLogs(ctx context.Context, who *core.Identity, m *core.Membership, name string, want Logs) (Host, error) {
	if err := checkLogFiles(want.Files); err != nil {
		return Host{}, err
	}
	var h db.Host
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		if h, err = s.find(ctx, q, m, name); err != nil {
			return err
		}
		old, err := logsOf(h)
		if err != nil {
			return err
		}
		if want.Files == nil {
			want.Files = old.Files
		}
		diff := map[string]audit.Change{}
		if old.Containers != want.Containers {
			diff["containers"] = audit.Change{From: old.Containers, To: want.Containers}
		}
		if old.System != want.System {
			diff["system"] = audit.Change{From: old.System, To: want.System}
		}
		if !slices.Equal(old.Files, want.Files) {
			diff["files"] = audit.Change{From: logFileTexts(old.Files), To: logFileTexts(want.Files)}
		}
		if len(diff) == 0 {
			return nil
		}
		files, err := json.Marshal(want.Files)
		if err != nil {
			return err
		}
		if err := q.SetHostLogs(ctx, db.SetHostLogsParams{LogsContainers: want.Containers, LogsSystem: want.System, LogFiles: string(files), OrgID: m.Org.ID, ID: h.ID}); err != nil {
			return err
		}
		return s.record(ctx, q, who, h, audit.HostLogs, diff)
	})
	if err != nil {
		return Host{}, err
	}
	s.publish(live.Hosts, m.Org.ID, h.ProjectID)
	return s.Get(ctx, m, h.Name)
}
