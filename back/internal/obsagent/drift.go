package obsagent

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Imagem defasada: o container roda uma imagem diferente da que o compose dele pede (caso
// real: o deploy mudou a tag da WAHA e o container ficou na imagem antiga). O caminho do
// compose vem do label que o Docker Compose grava em cada container; o arquivo e lido
// pelo disco do host montado so leitura (HostRoot). Imagem com variavel (${IMAGE_TAG} de
// api/web) fica de fora: o deploy ja confere essas.

const (
	composeFilesLabel  = "com.docker.compose.project.config_files"
	composeMaxFileSize = 1 << 20
)

// ImageDrift e um item de metrics.imageDrift da amostra source='agent'.
type ImageDrift struct {
	Container string    `json:"container"`
	Service   string    `json:"service"`
	Running   string    `json:"running"`
	Expected  string    `json:"expected"`
	Since     time.Time `json:"since"`
}

type composeCacheEntry struct {
	modTime time.Time
	size    int64
	images  map[string]string
}

// driftTracker guarda o compose lido (por mtime) e desde quando cada divergencia existe.
type driftTracker struct {
	mu    sync.Mutex
	cache map[string]composeCacheEntry
	since map[string]time.Time
}

// parseComposeImages le services.<nome>.image de um compose em YAML de blocos. So o
// filho direto do servico conta; ancoras e merges nao sao resolvidos (sem imagem = sem
// comparacao, nunca alerta falso).
func parseComposeImages(data []byte) map[string]string {
	out := map[string]string{}
	inServices, serviceIndent, childIndent, service := false, -1, -1, ""
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, " \t\r")
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(trimmed)
		switch {
		case indent == 0:
			inServices, serviceIndent, childIndent, service = trimmed == "services:", -1, -1, ""
		case !inServices:
		case serviceIndent < 0 || indent <= serviceIndent:
			serviceIndent, childIndent, service = indent, -1, ""
			if strings.HasSuffix(trimmed, ":") {
				service = strings.TrimSuffix(trimmed, ":")
			}
		case service == "":
		default:
			if childIndent < 0 {
				childIndent = indent
			}
			if indent == childIndent && strings.HasPrefix(trimmed, "image:") {
				if image := composeScalar(strings.TrimPrefix(trimmed, "image:")); image != "" {
					out[service] = image
				}
			}
		}
	}
	return out
}

func composeScalar(value string) string {
	if cut := strings.Index(value, " #"); cut >= 0 {
		value = value[:cut]
	}
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	if strings.Contains(value, "$") {
		return ""
	}
	return value
}

// normalizeImage iguala as grafias equivalentes do Docker Hub e a tag implicita.
func normalizeImage(image string) string {
	image = strings.TrimPrefix(strings.TrimPrefix(image, "docker.io/"), "library/")
	if strings.Contains(image, "@") {
		return image
	}
	if slash := strings.LastIndex(image, "/"); !strings.Contains(image[slash+1:], ":") {
		image += ":latest"
	}
	return image
}

// composeImages junta as imagens dos arquivos do label (o ultimo arquivo prevalece).
func (t *driftTracker) composeImages(hostRoot, files string) map[string]string {
	merged := map[string]string{}
	for _, path := range strings.Split(files, ",") {
		for service, image := range t.fileImages(hostRoot, strings.TrimSpace(path)) {
			merged[service] = image
		}
	}
	return merged
}

func (t *driftTracker) fileImages(hostRoot, path string) map[string]string {
	ext := filepath.Ext(path)
	if !filepath.IsAbs(path) || (ext != ".yml" && ext != ".yaml") {
		return nil
	}
	full := filepath.Join(hostRoot, filepath.Clean(path))
	info, err := os.Stat(full)
	if err != nil || !info.Mode().IsRegular() || info.Size() > composeMaxFileSize {
		return nil
	}
	if entry, ok := t.cache[full]; ok && entry.modTime.Equal(info.ModTime()) && entry.size == info.Size() {
		return entry.images
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	images := parseComposeImages(data)
	t.cache[full] = composeCacheEntry{modTime: info.ModTime(), size: info.Size(), images: images}
	return images
}

// Detect compara cada container em execucao com o compose dele. since sobrevive entre
// ciclos enquanto a mesma divergencia (container + imagem esperada) continuar.
func (t *driftTracker) Detect(hostRoot string, containers []ContainerSample, now time.Time) []ImageDrift {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cache == nil {
		t.cache, t.since = map[string]composeCacheEntry{}, map[string]time.Time{}
	}
	out := []ImageDrift{}
	current := map[string]time.Time{}
	for _, c := range containers {
		if c.State != "running" || c.Service == "" || c.composeFiles == "" || c.image == "" {
			continue
		}
		expected := t.composeImages(hostRoot, c.composeFiles)[c.Service]
		if expected == "" || normalizeImage(expected) == normalizeImage(c.image) {
			continue
		}
		key := c.Container + "|" + expected
		since, ok := t.since[key]
		if !ok {
			since = now
		}
		current[key] = since
		out = append(out, ImageDrift{Container: c.Container, Service: c.Service, Running: c.image, Expected: expected, Since: since})
	}
	t.since = current
	return out
}
