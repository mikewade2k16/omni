package omnichannel

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

const (
	testUploadAccount      = "0d88ff7b-b274-4a0f-83c0-972983e9a081"
	testUploadConversation = "47002e81-4327-452a-b9aa-ea4f77854702"
	testUploadMessage      = "11111111-2222-4333-8444-555555555555"
)

func TestSpoolUpload_SaveUploadMovesFileAndAcceptsVideoAsDocument(t *testing.T) {
	storage := NewDiskMediaStorage(t.TempDir())
	content := bytes.Repeat([]byte("mp4"), 4096)
	path, err := storage.spoolUpload(testUploadAccount, bytes.NewReader(content), 1<<20)
	if err != nil {
		t.Fatalf("spool: %v", err)
	}
	if !storage.isUploadPath(path) {
		t.Fatalf("spool fora de .uploads: %s", path)
	}
	// Video enviado como DOCUMENTO (como no WhatsApp) precisa ser aceito.
	stored, err := storage.SaveUpload(testUploadAccount, testUploadConversation, "DOCUMENT",
		"video/mp4", "SBH_CBH26_006 Sabino_v.mp4", path, 1<<20)
	if err != nil {
		t.Fatalf("SaveUpload: %v", err)
	}
	if stored.SizeBytes != int64(len(content)) || stored.MimeType != "video/mp4" || stored.FileName != "SBH_CBH26_006 Sabino_v.mp4" {
		t.Fatalf("stored = %+v", stored)
	}
	storage.removeUpload(path)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("spool deveria ser removido: %v", err)
	}
}

func TestSpoolUpload_EnforcesAccountLimit(t *testing.T) {
	storage := NewDiskMediaStorage(t.TempDir())
	path, err := storage.spoolUpload(testUploadAccount, bytes.NewReader(make([]byte, 2048)), 1024)
	if !errors.Is(err, ErrMediaTooLarge) {
		t.Fatalf("err = %v, queria ErrMediaTooLarge", err)
	}
	storage.removeUpload(path)
}

func TestSaveUpload_RejectsPathOutsideSpool(t *testing.T) {
	root := t.TempDir()
	storage := NewDiskMediaStorage(root)
	outside := filepath.Join(root, "outro.mp4")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.SaveUpload(testUploadAccount, testUploadConversation, "DOCUMENT", "video/mp4", "a.mp4", outside, 1<<20); !errors.Is(err, ErrMediaInvalid) {
		t.Fatalf("err = %v, queria ErrMediaInvalid", err)
	}
}

func TestSaveUpload_ImageCategoryStillRequiresImage(t *testing.T) {
	storage := NewDiskMediaStorage(t.TempDir())
	path, err := storage.spoolUpload(testUploadAccount, strings.NewReader("abc"), 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.removeUpload(path)
	if _, err := storage.SaveUpload(testUploadAccount, testUploadConversation, "IMAGE", "video/mp4", "a.mp4", path, 1024); !errors.Is(err, ErrMediaUnsupported) {
		t.Fatalf("err = %v, queria ErrMediaUnsupported", err)
	}
}

func TestOutboundMediaURL_TokenBoundToMessageAndAccount(t *testing.T) {
	box, err := secretbox.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	raw := outboundMediaURL(box, "http://api:8080/", testUploadAccount, testUploadMessage)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host != "api:8080" || parsed.Path != outboundMediaPathPrefix+testUploadMessage {
		t.Fatalf("url = %q (%v)", raw, err)
	}
	gateway := &OutboundMediaGateway{box: box}
	claims, ok := gateway.claims(parsed.Query().Get("token"))
	if !ok || claims.AccountID != testUploadAccount || claims.MessageID != testUploadMessage {
		t.Fatalf("claims = %+v ok=%v", claims, ok)
	}
	if _, ok := gateway.claims("forjado"); ok {
		t.Fatal("token forjado nao pode valer")
	}
	other, _ := secretbox.New(bytes.Repeat([]byte{7}, 32))
	if _, ok := (&OutboundMediaGateway{box: other}).claims(parsed.Query().Get("token")); ok {
		t.Fatal("token de outra chave nao pode valer")
	}
	if outboundMediaURL(nil, "http://api:8080", testUploadAccount, testUploadMessage) != "" ||
		outboundMediaURL(box, "", testUploadAccount, testUploadMessage) != "" {
		t.Fatal("sem chave ou sem base nao deve assinar")
	}
}

func multipartSendRequest(t *testing.T, payload string, file []byte, fileName, mime string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("payload", payload); err != nil {
		t.Fatal(err)
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+fileName+`"`)
	header.Set("Content-Type", mime)
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(file)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/v1/omnichannel/conversations/c/messages", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestReceiveMultipartUpload_ReadsPayloadAndSpoolsFile(t *testing.T) {
	storage := NewDiskMediaStorage(t.TempDir())
	content := bytes.Repeat([]byte{0, 1, 2, 3}, 50_000)
	req := multipartSendRequest(t,
		`{"type":"DOCUMENT","mediaUrl":"data:text/plain;base64,Zm9yamFkbw==","mediaCaption":"legenda"}`,
		content, "SBH_CBH26_006 Sabino_v_inst.mp4", "video/mp4")
	if !isMultipartRequest(req) {
		t.Fatal("multipart nao detectado")
	}
	var in SendMessageInput
	path, err := receiveMultipartUpload(httptest.NewRecorder(), req, storage, testUploadAccount, 1<<20, &in)
	defer storage.removeUpload(path)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	if in.MediaURL != "" || in.uploadPath != path || in.MediaMimeType != "video/mp4" ||
		in.MediaFileName != "SBH_CBH26_006 Sabino_v_inst.mp4" || in.MediaCaption != "legenda" {
		t.Fatalf("input = %+v", in)
	}
	if err := validateSendBody("DOCUMENT", in); err != nil {
		t.Fatalf("upload sem mediaUrl deve ser valido: %v", err)
	}
	stored, err := storage.SaveUpload(testUploadAccount, testUploadConversation, "DOCUMENT",
		in.MediaMimeType, in.MediaFileName, path, 1<<20)
	if err != nil || stored.SizeBytes != int64(len(content)) {
		t.Fatalf("SaveUpload: %+v %v", stored, err)
	}
}

func TestReceiveMultipartUpload_TooLargeIs413(t *testing.T) {
	storage := NewDiskMediaStorage(t.TempDir())
	req := multipartSendRequest(t, `{"type":"DOCUMENT"}`, make([]byte, 64<<10), "a.mp4", "video/mp4")
	var in SendMessageInput
	path, err := receiveMultipartUpload(httptest.NewRecorder(), req, storage, testUploadAccount, 1024, &in)
	storage.removeUpload(path)
	if !errors.Is(err, ErrMediaTooLarge) {
		t.Fatalf("err = %v, queria ErrMediaTooLarge", err)
	}
	rec := httptest.NewRecorder()
	writeSendError(rec, req, err)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, queria 413", rec.Code)
	}
}

func TestReceiveMultipartUpload_RequiresPayloadFirst(t *testing.T) {
	storage := NewDiskMediaStorage(t.TempDir())
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "a.pdf")
	_, _ = part.Write([]byte("%PDF"))
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/x", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	var in SendMessageInput
	path, err := receiveMultipartUpload(httptest.NewRecorder(), req, storage, testUploadAccount, 1<<20, &in)
	storage.removeUpload(path)
	if !errors.Is(err, ErrInvalidBody) {
		t.Fatalf("err = %v, queria ErrInvalidBody", err)
	}
}

// Guarda de regressao: o handler de envio precisa rotear multipart para o upload direto (o
// front manda TODA midia assim). Sem storage, o ramo multipart devolve ErrMediaInvalid; se o
// handler voltar a tratar tudo como JSON, o erro vira ErrInvalidBody ("Body invalido").
func TestReadSendInput_RoutesMultipartToUpload(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("payload", `{"type":"image"}`)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/v1/omnichannel/conversations/x/messages", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	var in SendMessageInput
	_, err := readSendInput(&SendService{}, httptest.NewRecorder(), req, testUploadAccount, &in)
	if !errors.Is(err, ErrMediaInvalid) {
		t.Fatalf("multipart caiu fora do upload: err = %v", err)
	}

	jsonReq := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"content":"oi"}`))
	jsonReq.Header.Set("Content-Type", "application/json")
	if _, err := readSendInput(&SendService{}, httptest.NewRecorder(), jsonReq, testUploadAccount, &in); err != nil || in.Content != "oi" {
		t.Fatalf("JSON: err = %v, content = %q", err, in.Content)
	}

	badReq := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{`))
	badReq.Header.Set("Content-Type", "application/json")
	if _, err := readSendInput(&SendService{}, httptest.NewRecorder(), badReq, testUploadAccount, &in); !errors.Is(err, ErrInvalidBody) {
		t.Fatalf("JSON invalido: err = %v", err)
	}
}
