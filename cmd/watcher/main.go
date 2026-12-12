// Command watcher checks the FFA exam sessions page, notifies openings on
// Telegram and exports the data shown on the page.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"ffasessions/internal/ffa"
	"ffasessions/internal/telegram"
)

func main() {
	log.SetFlags(0)
	if err := start(); err != nil {
		log.Fatalf("erreur : %v", err)
	}
}

func start() error {
	var a app
	var input string
	var dryRun bool
	flag.StringVar(&a.configPath, "config", "config.json", "fichier de configuration")
	flag.StringVar(&a.statePath, "state", "state.json", "fichier d'état")
	flag.StringVar(&a.outDir, "out", "_site/data", "dossier des données exportées")
	flag.StringVar(&input, "input", "", "page HTML locale à lire à la place du site FFA")
	flag.BoolVar(&dryRun, "dry-run", false, "affiche les messages sans les envoyer ni modifier l'état")
	flag.Parse()

	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return err
	}
	a.now = time.Now().In(paris)
	a.repository = os.Getenv("GITHUB_REPOSITORY")
	a.outputPath = os.Getenv("GITHUB_OUTPUT")

	client := &http.Client{Timeout: 30 * time.Second}
	a.fetch = func(ctx context.Context) ([]byte, error) {
		if input != "" {
			return os.ReadFile(input)
		}
		return ffa.Fetch(ctx, client, ffa.PageURL, 5*time.Second)
	}

	if dryRun {
		a.keepState = true
		a.notify = func(_ context.Context, message string) error {
			fmt.Printf("--- message Telegram ---\n%s\n", message)
			return nil
		}
	} else {
		token, chatID := os.Getenv("TELEGRAM_BOT_TOKEN"), os.Getenv("TELEGRAM_CHAT_ID")
		if token == "" || chatID == "" {
			return errors.New("TELEGRAM_BOT_TOKEN et TELEGRAM_CHAT_ID sont obligatoires (ou utiliser -dry-run)")
		}
		a.notify = telegram.New(token, chatID, client).Send
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return a.run(ctx)
}
