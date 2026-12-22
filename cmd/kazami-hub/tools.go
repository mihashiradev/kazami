package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mihashiradev/kazami/internal/config"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/platform/datadir"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/setup"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const (
	netTimeout  = 15 * time.Second
	toolTimeout = time.Minute
)

func newCore(cfg config.Config, store *meta.Store, keys *crypto.Keys, log *slog.Logger) *core.Core {
	host := cfg.PublicURL.Hostname()
	ip, _ := netip.ParseAddr(host)
	return &core.Core{
		Store: store, Keys: keys, Log: log, PublicURL: cfg.PublicURL, AgentToken: cfg.AgentToken, Now: time.Now,
		// A hub on localhost is a trial on one machine: its mail server and storage are there too.
		Net: safenet.Net{AllowLoopback: host == "localhost" || ip.IsLoopback(), Timeout: netTimeout, Deny: cfg.DenyNetworks},
	}
}

// tool is a command that works with the database of the hub.
type tool struct {
	flags func(*flag.FlagSet)
	// offline tools need the hub to be stopped.
	offline bool
	// long tools copy data and take as much time as they need.
	long bool
	run  func(ctx context.Context, cfg config.Config, store *meta.Store, keys *crypto.Keys, out io.Writer) error
}

func runTool(name string, args []string, getenv func(string) string, stdout, stderr io.Writer, t tool) int {
	cfg, err := config.Load(name, args, getenv, stderr, t.flags)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kazami-hub: %v\n", err)
		return exitUsage
	}
	if err := withStore(cfg, stdout, t); err != nil {
		_, _ = fmt.Fprintf(stderr, "kazami-hub: %v\n", err)
		return exitError
	}
	return exitOK
}

func withStore(cfg config.Config, out io.Writer, t tool) (err error) {
	ctx, cancel := interruptible()
	defer cancel()
	if !t.long {
		ctx, cancel = context.WithTimeout(ctx, toolTimeout)
		defer cancel()
	}
	keys, err := crypto.Derive(cfg.SecretKey.Bytes())
	if err != nil {
		return err
	}
	// A running hub holds the lock of the directory. SQLite itself allows several processes,
	// so other tools work next to the hub without the lock.
	path := filepath.Join(cfg.DataDir, "meta.db")
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("there is no hub data in %s, start the hub first: %w", cfg.DataDir, err)
	}
	if t.offline {
		dir, lockErr := datadir.Open(cfg.DataDir)
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, dir.Close()) }()
	}
	store, err := meta.Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close(ctx)) }()
	return t.run(ctx, cfg, store, keys, out)
}

func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func setupCode() tool {
	return tool{run: func(ctx context.Context, cfg config.Config, store *meta.Store, keys *crypto.Keys, out io.Writer) error {
		if err := store.BindKey(ctx, keys); err != nil {
			return err
		}
		c := newCore(cfg, store, keys, slog.New(slog.DiscardHandler))
		code, err := setup.New(c, auth.New(c)).NewCode(ctx)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s\n\nOpen %s . The code is valid for 24 hours, older codes no longer work.\n", code, setup.Link(c, code))
		return err
	}}
}

func resetOwner() tool {
	var email string
	var dropMFA bool
	return tool{
		flags: func(fs *flag.FlagSet) {
			fs.StringVar(&email, "email", "", "email of the owner, may be omitted if there is only one")
			fs.BoolVar(&dropMFA, "disable-mfa", false, "also turn the second factor off")
		},
		run: func(ctx context.Context, cfg config.Config, store *meta.Store, keys *crypto.Keys, out io.Writer) error {
			if err := store.BindKey(ctx, keys); err != nil {
				return err
			}
			owner, err := findOwner(ctx, store, email)
			if err != nil {
				return err
			}
			c := newCore(cfg, store, keys, slog.New(slog.DiscardHandler))
			a := auth.New(c)
			token, err := a.CreateReset(ctx, owner.ID)
			if err != nil {
				return err
			}
			if dropMFA {
				if err := store.Tx(ctx, func(q *db.Queries) error {
					return q.DisableMFA(ctx, db.DisableMFAParams{UpdatedAt: c.Now().UnixMilli(), ID: owner.ID})
				}); err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(out, "%s\n\nThe link sets a new password for %s. It works once, within an hour.\n", a.ResetLink(token), owner.Email)
			return err
		},
	}
}

func findOwner(ctx context.Context, store *meta.Store, email string) (db.User, error) {
	owners, err := store.Read().ListOwners(ctx)
	if err != nil {
		return db.User{}, err
	}
	if len(owners) == 0 {
		return db.User{}, errors.New("there are no owners yet, finish the setup first")
	}
	if email == "" && len(owners) == 1 {
		return owners[0], nil
	}
	var known []string
	for _, o := range owners {
		if strings.EqualFold(o.Email, strings.TrimSpace(email)) {
			return o, nil
		}
		known = append(known, o.Email)
	}
	return db.User{}, fmt.Errorf("pass --email with the address of an owner: %s", strings.Join(known, ", "))
}

func rotateKey() tool {
	var oldFile string
	return tool{
		offline: true,
		flags: func(fs *flag.FlagSet) {
			fs.StringVar(&oldFile, "old-key-file", "", "file with the previous key; the new one is taken from "+config.EnvSecretKey)
		},
		run: func(ctx context.Context, _ config.Config, store *meta.Store, keys *crypto.Keys, out io.Writer) error {
			if oldFile == "" {
				return errors.New("--old-key-file is required")
			}
			raw, err := os.ReadFile(oldFile) //nolint:gosec // the path is given by the administrator
			if err != nil {
				return err
			}
			old, err := config.ParseSecretKey(oldFile, string(raw))
			if err != nil {
				return err
			}
			from, err := crypto.Derive(old.Bytes())
			if err != nil {
				return err
			}
			n, err := store.RotateKey(ctx, from, keys)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(out, "Encrypted %d secrets with the new key %s. Everyone has to sign in again; API tokens keep working.\n"+
				"Delete the old key file.\n", n, keys.Fingerprint())
			return err
		},
	}
}
