package mock

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

// Midia do simulador de clientes: o servidor grava o arquivo enviado pela tela de teste numa
// pasta de espera e manda o webhook do mock com "sim-media://<token>". O job de midia baixa
// por aqui, como baixaria de um provedor real, e o resto do caminho (disco, analise, IA) e o
// mesmo de um cliente de verdade.

const SimulatorMediaScheme = "sim-media://"

// SimulatorMessagePrefix + token e o id externo da mensagem de midia do simulador. A ingestao
// troca media_url pelo caminho interno, entao o download acha o arquivo por este id.
const SimulatorMessagePrefix = "sim-"

var simulatorTokenPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

// SimulatorMediaDir e a pasta de espera (dentro do temp do processo da API).
func SimulatorMediaDir() string {
	return filepath.Join(os.TempDir(), "omni-simulator-media")
}

type simulatorMediaMeta struct {
	MimeType string `json:"mimeType"`
	FileName string `json:"fileName"`
}

// SaveSimulatorMedia grava o arquivo e os metadados com o token informado.
func SaveSimulatorMedia(token, mimeType, fileName string, data io.Reader) error {
	if !simulatorTokenPattern.MatchString(token) {
		return errors.New("mock: token de midia invalido")
	}
	dir := SimulatorMediaDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, token), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(file, data); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	meta, _ := json.Marshal(simulatorMediaMeta{MimeType: mimeType, FileName: fileName})
	return os.WriteFile(filepath.Join(dir, token+".json"), meta, 0o600)
}

func openSimulatorMedia(token string) (io.ReadCloser, channel.MediaMeta, error) {
	dir := SimulatorMediaDir()
	var meta simulatorMediaMeta
	raw, err := os.ReadFile(filepath.Join(dir, token+".json"))
	if err != nil {
		return nil, channel.MediaMeta{}, errors.New("mock: midia do simulador nao encontrada")
	}
	_ = json.Unmarshal(raw, &meta)
	file, err := os.Open(filepath.Join(dir, token))
	if err != nil {
		return nil, channel.MediaMeta{}, errors.New("mock: midia do simulador nao encontrada")
	}
	info, _ := file.Stat()
	size := int64(0)
	if info != nil {
		size = info.Size()
	}
	return removeOnClose{File: file, meta: filepath.Join(dir, token+".json")},
		channel.MediaMeta{MimeType: meta.MimeType, FileName: meta.FileName, SizeBytes: size}, nil
}

// removeOnClose apaga o arquivo de espera quando o job termina de ler.
type removeOnClose struct {
	*os.File
	meta string
}

func (r removeOnClose) Close() error {
	err := r.File.Close()
	_ = os.Remove(r.Name())
	_ = os.Remove(r.meta)
	return err
}
