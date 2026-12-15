package obsagent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseComposeImagesRealProdFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "docker-compose.prod.yml"))
	if err != nil {
		t.Skip("docker-compose.prod.yml fora do alcance deste teste")
	}
	images := parseComposeImages(data)
	if images["waha"] == "" || images["n8n"] == "" || images["postgres"] == "" {
		t.Fatalf("imagens fixas nao lidas: %v", images)
	}
	if _, ok := images["api"]; ok {
		t.Fatalf("imagem com variavel nao pode entrar: %q", images["api"])
	}
}

func TestParseComposeImagesOnlyDirectChild(t *testing.T) {
	images := parseComposeImages([]byte(`
x-common: &common
  image: nao-conta:1
services:
  waha:
    image: "devlikeapro/waha:gows-2026.11.1" # fixa
    environment:
      image: nao-conta:2
  api:
    image: ghcr.io/x/omni-api:${IMAGE_TAG}
  build-only:
    build: .
volumes:
  data:
`))
	if len(images) != 1 || images["waha"] != "devlikeapro/waha:gows-2026.11.1" {
		t.Fatalf("images = %v", images)
	}
}

func TestDriftDetectKeepsSinceAndClears(t *testing.T) {
	root := t.TempDir()
	composePath := "/home/deploy/omni/docker-compose.prod.yml"
	full := filepath.Join(root, composePath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(waha string) {
		body := "services:\n  waha:\n    image: " + waha + "\n  n8n:\n    image: n8nio/n8n:2.23.2\n  redis:\n    image: redis\n"
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		// mtime diferente garante que o cache relê o arquivo.
		stamp := time.Now().Add(time.Duration(len(waha)) * time.Second)
		if err := os.Chtimes(full, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	containers := func(waha string) []ContainerSample {
		return []ContainerSample{
			{Container: "omni-waha-1", Service: "waha", State: "running", image: waha, composeFiles: composePath},
			{Container: "omni-n8n-1", Service: "n8n", State: "running", image: "n8nio/n8n:2.23.2", composeFiles: composePath},
			{Container: "omni-redis-1", Service: "redis", State: "running", image: "docker.io/library/redis:latest", composeFiles: composePath},
			{Container: "solto", Service: "", State: "running", image: "x:1"},
			{Container: "omni-waha-old", Service: "waha", State: "exited", image: "devlikeapro/waha:gows-2026.7.1", composeFiles: composePath},
		}
	}
	var tracker driftTracker
	first := time.Date(2026, 12, 12, 17, 0, 0, 0, time.UTC)

	write("devlikeapro/waha:gows-2026.11.1")
	got := tracker.Detect(root, containers("devlikeapro/waha:gows-2026.7.1"), first)
	if len(got) != 1 || got[0].Container != "omni-waha-1" || got[0].Expected != "devlikeapro/waha:gows-2026.11.1" || !got[0].Since.Equal(first) {
		t.Fatalf("primeira leitura = %+v", got)
	}
	got = tracker.Detect(root, containers("devlikeapro/waha:gows-2026.7.1"), first.Add(20*time.Minute))
	if len(got) != 1 || !got[0].Since.Equal(first) {
		t.Fatalf("since deveria continuar o mesmo: %+v", got)
	}
	if got = tracker.Detect(root, containers("devlikeapro/waha:gows-2026.11.1"), first.Add(30*time.Minute)); len(got) != 0 {
		t.Fatalf("container atualizado ainda diverge: %+v", got)
	}
	// Nova tag no compose: divergencia nova, since recomeça.
	write("devlikeapro/waha:gows-2026.12.1")
	later := first.Add(40 * time.Minute)
	got = tracker.Detect(root, containers("devlikeapro/waha:gows-2026.11.1"), later)
	if len(got) != 1 || !got[0].Since.Equal(later) {
		t.Fatalf("nova divergencia = %+v", got)
	}
}

func TestDriftIgnoresUnsafeComposePaths(t *testing.T) {
	var tracker driftTracker
	root := t.TempDir()
	for _, path := range []string{"relativo.yml", "/etc/passwd", ""} {
		got := tracker.Detect(root, []ContainerSample{{Container: "c", Service: "s", State: "running", image: "x:1", composeFiles: path}}, time.Now())
		if len(got) != 0 {
			t.Fatalf("caminho %q gerou divergencia: %+v", path, got)
		}
	}
}
