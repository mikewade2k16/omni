package evolution

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// mediaRequestTimeout cobre download (getBase64FromMediaMessage) e envio (sendMedia) de
// arquivos grandes: a Evolution baixa/sobe o arquivo inteiro para o WhatsApp antes de
// responder. As chamadas de controle continuam no requestTimeout de 30s.
const mediaRequestTimeout = 10 * time.Minute

// maxProviderMediaBytes e o teto DECODIFICADO que o adapter aceita receber. O limite efetivo
// e o menor entre este e o max_upload_mb da conta (mediaFetchLimit). O WhatsApp aceita
// documentos de ate 2 GB; 1 GiB mantem o worker previsivel.
const maxProviderMediaBytes = 1 << 30

// errMediaTooLarge sinaliza midia acima do teto decodificado do adapter.
var errMediaTooLarge = errors.New("evolution: midia acima do limite")

// mediaHTTP devolve o client das chamadas de midia: mesmo transporte do adapter, timeout
// longo. O contexto do job continua mandando no cancelamento.
func (c *client) mediaHTTP() *http.Client {
	return &http.Client{Transport: c.http.Transport, Timeout: mediaRequestTimeout}
}

// tempMediaFile e o ReadCloser devolvido pelo DownloadMedia: o arquivo temporario some no
// Close, entao o worker nunca acumula copias.
type tempMediaFile struct{ *os.File }

func (t tempMediaFile) Close() error {
	name := t.Name()
	err := t.File.Close()
	_ = os.Remove(name) //nolint:gosec // path devolvido por os.CreateTemp
	return err
}

// downloadMediaToTemp chama getBase64FromMediaMessage e decodifica a base64 em STREAMING para
// um arquivo temporario. A resposta JSON nunca e carregada inteira em memoria: um video de
// centenas de MB custaria varias vezes o seu tamanho em RAM com json.Unmarshal.
func (c *client) downloadMediaToTemp(ctx context.Context, instanceName, messageID string, maxBytes int64) (*os.File, mediaResponse, int64, error) {
	body, err := json.Marshal(map[string]any{
		"message":      map[string]any{"key": map[string]any{"id": messageID}},
		"convertToMp4": false,
	})
	if err != nil {
		return nil, mediaResponse{}, 0, fmt.Errorf("evolution: falha ao serializar corpo: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/chat/getBase64FromMediaMessage/"+urlSegment(instanceName), bytes.NewReader(body))
	if err != nil {
		return nil, mediaResponse{}, 0, fmt.Errorf("evolution: falha ao montar request: %w", err)
	}
	req.Header.Set("apikey", c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.mediaHTTP().Do(req)
	if err != nil {
		return nil, mediaResponse{}, 0, errors.New("evolution: falha de transporte em POST")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		return nil, mediaResponse{}, 0, &apiError{StatusCode: resp.StatusCode}
	}

	file, err := os.CreateTemp("", "omni-evolution-media-*")
	if err != nil {
		return nil, mediaResponse{}, 0, err
	}
	meta, size, err := extractBase64Media(resp.Body, file, maxBytes)
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = tempMediaFile{file}.Close()
		return nil, mediaResponse{}, 0, err
	}
	return file, meta, size, nil
}

// extractBase64Media percorre o objeto JSON da Evolution sem materializa-lo: `base64` vai
// decodificado direto para dst (com teto), `mimetype`/`fileName` sao lidos com teto curto e
// qualquer outro campo e descartado em streaming. A ordem dos campos nao importa.
func extractBase64Media(src io.Reader, dst io.Writer, maxBytes int64) (mediaResponse, int64, error) {
	s := &jsonStream{r: bufio.NewReaderSize(src, 64<<10)}
	var meta mediaResponse
	var size int64
	found := false
	if c, err := s.next(); err != nil || c != '{' {
		return meta, 0, errInvalidMediaJSON
	}
	for {
		c, err := s.next()
		if err != nil {
			return meta, 0, errInvalidMediaJSON
		}
		if c == '}' {
			break
		}
		if c == ',' {
			continue
		}
		if c != '"' {
			return meta, 0, errInvalidMediaJSON
		}
		key, err := s.readShortString(256)
		if err != nil {
			return meta, 0, err
		}
		if c, err = s.next(); err != nil || c != ':' {
			return meta, 0, errInvalidMediaJSON
		}
		if c, err = s.next(); err != nil {
			return meta, 0, errInvalidMediaJSON
		}
		switch {
		case key == "base64" && c == '"':
			value := &jsonStringReader{s: s}
			n, copyErr := io.Copy(dst, io.LimitReader(base64.NewDecoder(base64.StdEncoding, value), maxBytes+1))
			if copyErr != nil {
				return meta, 0, errors.New("evolution: midia retornada nao e base64 valida")
			}
			if n > maxBytes {
				return meta, 0, errMediaTooLarge
			}
			// O decoder para no padding; o resto da string (se houver) e descartado.
			if _, drainErr := io.Copy(io.Discard, value); drainErr != nil {
				return meta, 0, errInvalidMediaJSON
			}
			size, found = n, true
		case key == "mimetype" && c == '"':
			if meta.MimeType, err = s.readShortString(1024); err != nil {
				return meta, 0, err
			}
		case key == "fileName" && c == '"':
			if meta.FileName, err = s.readShortString(1024); err != nil {
				return meta, 0, err
			}
		default:
			if err := s.skipValue(c, 0); err != nil {
				return meta, 0, err
			}
		}
	}
	if !found {
		return meta, 0, errors.New("evolution: resposta sem midia")
	}
	return meta, size, nil
}

var errInvalidMediaJSON = errors.New("evolution: resposta de midia fora do contrato JSON")

// jsonStream e um leitor minimo de JSON por bytes, suficiente para o envelope de midia.
type jsonStream struct{ r *bufio.Reader }

// next devolve o proximo byte que nao e espaco.
func (s *jsonStream) next() (byte, error) {
	for {
		c, err := s.r.ReadByte()
		if err != nil {
			return 0, err
		}
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		default:
			return c, nil
		}
	}
}

// readShortString le uma string JSON (aspas de abertura ja consumidas) com teto de bytes.
func (s *jsonStream) readShortString(limit int) (string, error) {
	raw := []byte{'"'}
	escaped := false
	for {
		c, err := s.r.ReadByte()
		if err != nil {
			return "", errInvalidMediaJSON
		}
		raw = append(raw, c)
		if len(raw) > limit+2 {
			return "", errInvalidMediaJSON
		}
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == '"' {
			break
		}
	}
	var out string
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", errInvalidMediaJSON
	}
	return out, nil
}

// skipValue descarta um valor JSON cujo primeiro byte ja foi lido.
func (s *jsonStream) skipValue(first byte, depth int) error {
	if depth > 32 {
		return errInvalidMediaJSON
	}
	switch first {
	case '"':
		_, err := io.Copy(io.Discard, &jsonStringReader{s: s, raw: true})
		return err
	case '{', '[':
		closing := byte('}')
		if first == '[' {
			closing = ']'
		}
		for {
			c, err := s.next()
			if err != nil {
				return errInvalidMediaJSON
			}
			switch c {
			case closing:
				return nil
			case ',', ':':
				continue
			default:
				if err := s.skipValue(c, depth+1); err != nil {
					return err
				}
			}
		}
	default:
		// numero, true, false, null: consome ate o delimitador e devolve-o ao buffer.
		for {
			c, err := s.r.ReadByte()
			if err != nil {
				return errInvalidMediaJSON
			}
			switch c {
			case ',', '}', ']', ' ', '\t', '\n', '\r':
				return s.r.UnreadByte()
			}
		}
	}
}

// jsonStringReader expoe o conteudo de uma string JSON (aspas de abertura ja consumidas) como
// io.Reader, ate a aspa de fechamento. Para base64 so aparecem os escapes `\/`, `\n` e `\r`;
// raw=true apenas descarta, aceitando qualquer escape.
type jsonStringReader struct {
	s    *jsonStream
	raw  bool
	done bool
}

func (j *jsonStringReader) Read(p []byte) (int, error) {
	if j.done {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) {
		c, err := j.s.r.ReadByte()
		if err != nil {
			return n, errInvalidMediaJSON
		}
		if c == '"' {
			j.done = true
			if n == 0 {
				return 0, io.EOF
			}
			return n, nil
		}
		if c == '\\' {
			esc, err := j.s.r.ReadByte()
			if err != nil {
				return n, errInvalidMediaJSON
			}
			switch {
			case esc == '/':
				c = '/'
			case esc == 'n':
				c = '\n'
			case esc == 'r':
				c = '\r'
			case j.raw:
				c = esc
			default:
				return n, errInvalidMediaJSON
			}
		}
		p[n] = c
		n++
		if j.s.r.Buffered() == 0 && n > 0 {
			return n, nil
		}
	}
	return n, nil
}

// openPrivateMedia abre a URL interna assinada da midia de saida (gerada pelo proprio back).
// Falha sem corpo nem URL na mensagem: o token assinado nao pode vazar em log.
func openPrivateMedia(ctx context.Context, httpClient *http.Client, mediaURL string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(mediaURL), nil)
	if err != nil {
		return nil, errors.New("evolution: origem da midia invalida")
	}
	response, err := httpClient.Do(request) //nolint:gosec // URL interna assinada gerada pelo proprio back (MediaPrivate).
	if err != nil {
		return nil, errors.New("evolution: origem da midia indisponivel")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_ = response.Body.Close()
		return nil, fmt.Errorf("evolution: origem da midia respondeu %d", response.StatusCode)
	}
	return response.Body, nil
}
