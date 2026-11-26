package ui

import (
	"context"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
)

func TestNewShellRequiresCurrentApp(t *testing.T) {
	previous := fyne.CurrentApp()
	fyne.SetCurrentApp(nil)
	t.Cleanup(func() { fyne.SetCurrentApp(previous) })

	_, err := NewShell(context.Background(), nil, "")
	if err == nil {
		t.Fatal("NewShell succeeded without a current Fyne app")
	}
	if !strings.Contains(err.Error(), "Fyne app") {
		t.Fatalf("unexpected error: %v", err)
	}
}
