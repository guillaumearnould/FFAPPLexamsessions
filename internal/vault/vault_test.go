package vault

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"testing"
)

const fixture = "../../testdata/sealed.bin"

var update = flag.Bool("update", false, "rewrite the fixture shared with the page tests")

func password(t *testing.T, text string) Password {
	t.Helper()
	p, err := NewPassword(text)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSealOpen(t *testing.T) {
	p, data := password(t, "un mot de passe d'été"), []byte(`{"a":1}`)
	first, err := p.Seal(data)
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Seal(data)
	if err != nil || bytes.Equal(first, second) {
		t.Fatalf("deux chiffrements identiques, %v", err)
	}
	// Same password, typed with decomposed accents and a trailing newline.
	got, err := password(t, "un mot de passe d'été\n").Open(first)
	if err != nil || !bytes.Equal(got, data) {
		t.Errorf("relu %q, %v", got, err)
	}
}

func TestOpenRejects(t *testing.T) {
	p := password(t, "un mot de passe")
	sealed, err := p.Seal([]byte("données"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := password(t, "un autre mot de passe").Open(sealed); !errors.Is(err, ErrPassword) {
		t.Errorf("mauvais mot de passe : %v", err)
	}
	altered := bytes.Clone(sealed)
	altered[len(altered)-1] ^= 1
	for _, data := range [][]byte{altered, sealed[:20], nil} {
		if _, err := p.Open(data); !errors.Is(err, ErrPassword) {
			t.Errorf("%d octets : %v", len(data), err)
		}
	}
}

func TestNewPasswordLength(t *testing.T) {
	for _, text := range []string{"", "onze lettre", "  onze lettre  "} {
		if _, err := NewPassword(text); err == nil {
			t.Errorf("%q accepté", text)
		}
	}
}

func TestFixture(t *testing.T) {
	p, want := password(t, "mot de passe de test"), []byte(`{"message":"données d'été"}`)
	if *update {
		sealed, err := p.Seal(want)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fixture, sealed, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sealed, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.Open(sealed); err != nil || !bytes.Equal(got, want) {
		t.Errorf("relu %q, %v", got, err)
	}
}
