package omnichannel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel/mock"
)

// Midia no simulador de clientes (2026-12-15): foto, audio, video ou arquivo enviados pela tela
// de teste entram como midia de um cliente real. O arquivo fica na pasta de espera do mock e o
// webhook leva "sim-media://<token>"; o job de midia baixa, grava em disco e, se a versao do
// agente le midia (media_config), transcreve ou interpreta antes de a IA responder.

const simulatorMaxMediaBytes = 16 << 20

type SimulatorMediaInput struct {
	Contact  string
	Caption  string
	MimeType string
	FileName string
	Data     io.Reader
}

func (s *SimulatorService) SendMedia(ctx context.Context, accountID string, p auth.Principal, instanceID string, in SimulatorMediaInput) (string, error) {
	name, err := s.instance(ctx, accountID, p, instanceID)
	if err != nil {
		return "", err
	}
	contact, err := simulatorContact(in.Contact)
	if err != nil {
		return "", err
	}
	caption := strings.TrimSpace(in.Caption)
	if len([]rune(caption)) > simulatorMaxText {
		return "", fmt.Errorf("%w: legenda longa demais", ErrValidation)
	}
	mimeType := strings.ToLower(strings.TrimSpace(strings.SplitN(in.MimeType, ";", 2)[0]))
	if mimeType == "" {
		mimeType = mime.TypeByExtension(strings.ToLower(filepath.Ext(in.FileName)))
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	fileName := truncateRunes(filepath.Base(strings.TrimSpace(in.FileName)), 120)
	if err := mock.SaveSimulatorMedia(token, mimeType, fileName, io.LimitReader(in.Data, simulatorMaxMediaBytes)); err != nil {
		return "", err
	}
	// O id externo carrega o token: a ingestao troca media_url pelo caminho interno, e o job
	// de midia so recebe o id externo para achar o arquivo.
	body, err := json.Marshal(map[string]any{
		"event": "message", "instance": name, "messageId": mock.SimulatorMessagePrefix + token, "contactId": contact,
		"type": simulatorMediaType(mimeType), "content": caption, "mediaUrl": mock.SimulatorMediaScheme + token,
		"mimeType": mimeType, "fileName": fileName, "timestamp": time.Now().Unix(),
	})
	if err != nil {
		return "", err
	}
	if _, err := s.inbound.Ingest(ctx, accountID, "mock", http.Header{}, body); err != nil {
		return "", err
	}
	return contact, nil
}

// simulatorContact: vazio = cliente novo; senao precisa ser um id do simulador.
func simulatorContact(raw string) (string, error) {
	contact := strings.TrimSpace(raw)
	if contact == "" {
		digits, err := simulatorDigits(12)
		if err != nil {
			return "", err
		}
		return simulatorContactPref + digits, nil
	}
	if !simulatorContactPattern.MatchString(contact) {
		return "", fmt.Errorf("%w: cliente do simulador invalido", ErrValidation)
	}
	return contact, nil
}

func simulatorMediaType(mimeType string) string {
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return "image"
	case strings.HasPrefix(mimeType, "audio/"):
		return "audio"
	case strings.HasPrefix(mimeType, "video/"):
		return "video"
	}
	return "document"
}

// handleSimulatorMedia le o multipart: partes contact e caption (opcionais) e file.
func handleSimulatorMedia(svc *SimulatorService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, simulatorMaxMediaBytes+(1<<20))
		reader, err := r.MultipartReader()
		if err != nil {
			writeInvalidBody(w, r)
			return
		}
		in := SimulatorMediaInput{}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				writeInvalidBody(w, r)
				return
			}
			switch part.FormName() {
			case "contact", "caption":
				value, _ := io.ReadAll(io.LimitReader(part, 16<<10))
				if part.FormName() == "contact" {
					in.Contact = string(value)
				} else {
					in.Caption = string(value)
				}
			case "file":
				in.MimeType, in.FileName, in.Data = part.Header.Get("Content-Type"), part.FileName(), part
				contact, err := svc.SendMedia(r.Context(), p.AccountID, p, r.PathValue("id"), in)
				writePlaybookResult(w, r, http.StatusAccepted, map[string]any{"contact": contact}, err)
				return
			}
		}
		writeInvalidBody(w, r)
	}
}
