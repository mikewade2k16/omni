package omnichannel

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Upload direto do anexo (multipart/form-data), alternativa ao data URL base64 no JSON.
// O base64 infla o arquivo em ~33% e obrigava o servidor a manter o corpo inteiro em memoria;
// aqui o arquivo vai em streaming para um spool privado em disco, com o teto da conta, ANTES
// da transacao de envio (nenhuma conexao do banco fica presa esperando o upload).
//
// Contrato: parte `payload` (JSON do SendMessageInput, sem mediaUrl) seguida da parte `file`.

const (
	// uploadPayloadMaxBytes limita a parte JSON (texto, metadata, ids).
	uploadPayloadMaxBytes = 1 << 20
	// uploadMultipartOverhead cobre cabecalhos e boundaries alem do arquivo.
	uploadMultipartOverhead = 2 << 20
	// uploadReadTimeout substitui o ReadTimeout global (15s) apenas nesta rota: um video de
	// centenas de MB numa conexao comum leva minutos.
	uploadReadTimeout = 30 * time.Minute
	uploadSpoolDir    = ".uploads"
)

func isMultipartRequest(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "multipart/form-data"
}

// receiveMultipartSend le payload + arquivo. Devolve o caminho do spool (o caller remove ao
// final, com ou sem erro) e preenche in. Erros ja vem como sentinelas do envio.
func (s *SendService) receiveMultipartSend(w http.ResponseWriter, r *http.Request, accountID string, in *SendMessageInput) (string, error) {
	if s.media == nil {
		return "", ErrMediaInvalid
	}
	maxBytes, err := s.store.GetMaxUploadBytes(r.Context(), accountID)
	if err != nil {
		return "", err
	}
	return receiveMultipartUpload(w, r, s.media, accountID, maxBytes, in)
}

// receiveMultipartUpload e a leitura em si, sem banco: payload, arquivo e spool com teto.
func receiveMultipartUpload(w http.ResponseWriter, r *http.Request, media *DiskMediaStorage, accountID string, maxBytes int64, in *SendMessageInput) (string, error) {
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(uploadReadTimeout))
	_ = controller.SetWriteDeadline(time.Now().Add(uploadReadTimeout))
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+uploadMultipartOverhead)

	reader, err := r.MultipartReader()
	if err != nil {
		return "", ErrInvalidBody
	}
	payload, err := reader.NextPart()
	if err != nil || payload.FormName() != "payload" {
		return "", uploadReadError(err, ErrInvalidBody)
	}
	if err := json.NewDecoder(io.LimitReader(payload, uploadPayloadMaxBytes)).Decode(in); err != nil {
		return "", uploadReadError(err, ErrInvalidBody)
	}
	// O arquivo vem do upload; um mediaUrl no payload seria uma segunda fonte.
	in.MediaURL = ""
	in.uploadPath = ""

	file, err := reader.NextPart()
	if err != nil || file.FormName() != "file" {
		return "", uploadReadError(err, ErrInvalidBody)
	}
	if strings.TrimSpace(in.MediaFileName) == "" {
		in.MediaFileName = file.FileName()
	}
	if strings.TrimSpace(in.MediaMimeType) == "" {
		in.MediaMimeType = file.Header.Get("Content-Type")
	}
	in.MediaMimeType = normalizeMime(in.MediaMimeType)

	path, err := media.spoolUpload(accountID, file, maxBytes)
	if err != nil {
		return path, uploadReadError(err, err)
	}
	in.uploadPath = path
	return path, nil
}

// uploadReadError traduz o corte do MaxBytesReader para 413; o resto vira o fallback.
func uploadReadError(err, fallback error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) || errors.Is(err, ErrMediaTooLarge) {
		return ErrMediaTooLarge
	}
	if fallback == nil {
		return ErrInvalidBody
	}
	return fallback
}

// spoolUpload grava o arquivo recebido em {raiz}/.uploads/{conta}/ com o teto decodificado.
func (s *DiskMediaStorage) spoolUpload(accountID string, src io.Reader, maxBytes int64) (string, error) {
	account := sanitizeSegment(accountID)
	if account == "" {
		return "", ErrMediaInvalid
	}
	dir := filepath.Join(s.rootDir, uploadSpoolDir, account)
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // raiz privada + segmento sanitizado
		return "", err
	}
	file, err := os.CreateTemp(dir, "upload-*") //nolint:gosec // dir validado acima
	if err != nil {
		return "", err
	}
	path := file.Name()
	size, copyErr := copyCapped(file, src, maxBytes)
	closeErr := file.Close()
	switch {
	case copyErr != nil:
		return path, copyErr
	case closeErr != nil:
		return path, closeErr
	case size == 0:
		return path, ErrMediaInvalid
	}
	return path, nil
}

// SaveUpload move o arquivo do spool para o storage definitivo, com a mesma validacao de
// tipo/categoria/teto do Save.
func (s *DiskMediaStorage) SaveUpload(accountID, conversationID, msgType, mimeType, fileName, uploadPath string, maxBytes int64) (StoredMedia, error) {
	account := sanitizeSegment(accountID)
	conversation := sanitizeSegment(conversationID)
	if account == "" || conversation == "" || !s.isUploadPath(uploadPath) {
		return StoredMedia{}, ErrMediaInvalid
	}
	src, err := os.Open(uploadPath) //nolint:gosec // caminho checado por isUploadPath
	if err != nil {
		return StoredMedia{}, ErrMediaInvalid
	}
	defer func() { _ = src.Close() }()
	return s.writeMedia(account, conversation, categoryForType(msgType), normalizeMime(mimeType), fileName, src, maxBytes, "")
}

// removeUpload apaga o arquivo do spool (sempre, depois do envio).
func (s *DiskMediaStorage) removeUpload(path string) {
	if s.isUploadPath(path) {
		_ = os.Remove(path) //nolint:gosec // caminho checado por isUploadPath
	}
}

// isUploadPath garante que o caminho esta dentro de {raiz}/.uploads.
func (s *DiskMediaStorage) isUploadPath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	root, err := filepath.Abs(filepath.Join(s.rootDir, uploadSpoolDir))
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(path)
	return err == nil && strings.HasPrefix(abs, root+string(filepath.Separator))
}
