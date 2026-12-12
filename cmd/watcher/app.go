package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"ffasessions/internal/config"
	"ffasessions/internal/export"
	"ffasessions/internal/ffa"
	"ffasessions/internal/state"
	"ffasessions/internal/watch"
)

type app struct {
	configPath string
	statePath  string
	outDir     string
	outputPath string // GITHUB_OUTPUT, optional
	repository string
	keepState  bool
	now        time.Time
	fetch      func(context.Context) ([]byte, error)
	notify     func(context.Context, string) error
}

func (a *app) run(ctx context.Context) error {
	st, err := state.Load(a.statePath)
	if err != nil {
		log.Printf("%v, réinitialisation", err)
		st = &state.State{}
	}

	cfg, page, err := a.load(ctx)
	if err != nil {
		return a.fail(ctx, st, err)
	}
	for _, w := range page.Warnings {
		log.Print(w)
	}

	today := a.now.Format(ffa.DateLayout)
	var sessions []ffa.Session
	for _, s := range page.Sessions {
		if s.Date >= today {
			sessions = append(sessions, s)
		}
	}
	centres, unknown := watch.Select(cfg, page.Centres)
	watched := 0
	for _, c := range centres {
		if c.Watched {
			watched++
		}
		if !c.HasCoords {
			log.Printf("centre sans coordonnées : %s", c.Name)
		}
	}
	for _, name := range unknown {
		log.Printf("centre inconnu dans la configuration : %s", name)
	}
	log.Printf("%d sessions à venir, %d centres dont %d surveillés", len(sessions), len(centres), watched)

	hash, err := export.Write(a.outDir, export.Data{
		Config:       cfg,
		Centres:      centres,
		Sessions:     sessions,
		UnknownNames: unknown,
		Repository:   a.repository,
		CheckedAt:    a.now,
	})
	if err != nil {
		return fmt.Errorf("export : %w", err)
	}

	var messages []string
	if st.Failing {
		messages = append(messages, recoveryMessage())
		st.Failing = false
	}
	added, removed := st.SetWatched(centres)
	if len(added)+len(removed) > 0 {
		messages = append(messages, centresMessage(cfg, centres, sessions, added, removed))
	}
	if st.Initialized() {
		open := watch.Openings(cfg, st.Sessions, centres, sessions)
		log.Printf("%d ouvertures", len(open))
		if len(open) > 0 {
			messages = append(messages, openingsMessage(centres, open))
		}
	} else {
		log.Print("premier lancement : état initialisé sans notification")
	}
	st.Update(sessions, today)
	changed := hash != st.DataHash
	st.DataHash = hash

	// The state is saved last: if sending fails, the next run tries again.
	for _, m := range messages {
		if err := a.notify(ctx, m); err != nil {
			return err
		}
	}
	if err := a.save(st); err != nil {
		return err
	}
	return a.output("data_changed", changed)
}

func (a *app) load(ctx context.Context) (*config.Config, *ffa.Page, error) {
	cfg, err := config.Load(a.configPath)
	if err != nil {
		return nil, nil, fmt.Errorf("configuration invalide : %w", err)
	}
	body, err := a.fetch(ctx)
	if err != nil {
		return nil, nil, err
	}
	page, err := ffa.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, nil, fmt.Errorf("page FFA inattendue : %w", err)
	}
	return cfg, page, nil
}

// fail reports an error once, then stays quiet until the next success.
func (a *app) fail(ctx context.Context, st *state.State, cause error) error {
	if st.Failing {
		return cause
	}
	if err := a.notify(ctx, failureMessage(cause)); err != nil {
		return errors.Join(cause, err)
	}
	st.Failing = true
	return errors.Join(cause, a.save(st))
}

func (a *app) save(st *state.State) error {
	if a.keepState {
		return nil
	}
	if err := st.Save(a.statePath); err != nil {
		return fmt.Errorf("enregistrement de l'état : %w", err)
	}
	return nil
}

func (a *app) output(name string, value bool) error {
	if a.outputPath == "" {
		return nil
	}
	f, err := os.OpenFile(a.outputPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s=%t\n", name, value)
	return errors.Join(err, f.Close())
}
