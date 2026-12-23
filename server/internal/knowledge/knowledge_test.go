package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSearchListAndSnippet(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("proxmox.md", "# Proxmox VE\nOfficial guide https://pve.proxmox.com/wiki/Main_Page\nRevisar qm list y pvesm status para almacenamiento.")
	write("docker.md", "# Docker\nOfficial docs https://docs.docker.com/\nRevisar docker ps y logs antes de image prune.")

	store := Load(dir)
	list := store.List()
	if len(list) != 2 || list[0].Slug != "docker" || list[1].Slug != "proxmox" {
		t.Fatalf("unexpected runbook list: %+v", list)
	}
	doc, ok := store.Get("proxmox")
	if !ok || doc.Title != "Proxmox VE" || !strings.HasPrefix(doc.SourceURL, "https://pve.proxmox.com") {
		t.Fatalf("unexpected proxmox doc: %+v", doc)
	}
	matches := store.Search("¿Cómo está el almacenamiento en Proxmox?", 2)
	if len(matches) == 0 || matches[0].Slug != "proxmox" {
		t.Fatalf("expected proxmox runbook first, got %+v", matches)
	}
	snippet := ReferenceSnippet(doc, 120)
	if !strings.Contains(snippet, "Title: Proxmox VE") || !strings.Contains(snippet, "Official source: https://pve.proxmox.com") {
		t.Fatalf("unexpected snippet: %s", snippet)
	}
	if _, ok := store.Get("missing"); ok {
		t.Fatal("missing runbook must not resolve")
	}
	if matches := store.Search("", 2); len(matches) != 0 {
		t.Fatalf("empty query should return no docs, got %+v", matches)
	}
}

func TestLoadMissingDirIsEmpty(t *testing.T) {
	store := Load(filepath.Join(t.TempDir(), "missing"))
	if len(store.List()) != 0 || len(store.Search("docker", 2)) != 0 {
		t.Fatal("missing runbook dir should produce empty store")
	}
}
