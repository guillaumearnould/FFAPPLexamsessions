package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"time"

	"ffasessions/internal/atomicfile"
	"ffasessions/internal/config"
	"ffasessions/internal/export"
	"ffasessions/internal/ffa"
	"ffasessions/internal/history"
	"ffasessions/internal/state"
	"ffasessions/internal/vault"
	"ffasessions/internal/watch"
)

type app struct {
	configPath  string
	statePath   string
	historyPath string
	backupPath  string
	outDir      string
	outputPath  string // GITHUB_OUTPUT, optional
	repository  string
	password    vault.Password // nothing is published when empty
	keepState   bool
	now         time.Time
	fetch       func(context.Context) ([]byte, error)
	notify      func(context.Context, string) error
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

	past, historyErr := a.loadHistory()
	log.Printf("%d sessions modifiées depuis le relevé précédent", past.Record(a.now, sessions))

	hash, err := export.Write(a.outDir, a.password, export.Data{
		Config:       cfg,
		Centres:      centres,
		Sessions:     sessions,
		History:      past,
		UnknownNames: unknown,
		Repository:   a.repository,
		CheckedAt:    a.now,
	})
	if err != nil {
		return fmt.Errorf("export : %w", err)
	}
	if err := a.saveHistory(past); err != nil {
		return fmt.Errorf("enregistrement de l'historique : %w", err)
	}

	var messages []string
	if historyErr != nil {
		messages = append(messages, historyMessage(historyErr))
	}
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
	return errors.Join(a.output("data_changed", changed), a.output("publish", a.password != ""))
}

// loadHistory falls back to the encrypted backup when the file is missing. It
// always returns a usable history, with an error if past data was lost.
func (a *app) loadHistory() (*history.History, error) {
	past, err := history.Load(a.historyPath)
	if past != nil {
		return past, nil
	}
	sealed, readErr := os.ReadFile(a.backupPath)
	if errors.Is(readErr, fs.ErrNotExist) {
		return &history.History{}, err
	}
	data, openErr := a.password.Open(sealed)
	if openErr = errors.Join(readErr, openErr); openErr == nil {
		past, openErr = history.Decode(data)
	}
	if openErr != nil {
		return &history.History{}, errors.Join(err, fmt.Errorf("sauvegarde : %w", openErr))
	}
	log.Print("historique repris depuis la sauvegarde")
	return past, nil
}

func (a *app) saveHistory(past *history.History) error {
	if a.keepState {
		return nil
	}
	if err := past.Save(a.historyPath); err != nil || a.password == "" {
		return err
	}
	data, err := json.Marshal(past)
	if err != nil {
		return err
	}
	sealed, err := a.password.Seal(data)
	if err != nil {
		return err
	}
	return atomicfile.Write(a.backupPath, sealed)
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
