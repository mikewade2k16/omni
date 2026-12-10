package evolution

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestExtractBase64Media_StreamsAnyFieldOrder(t *testing.T) {
	raw := bytes.Repeat([]byte("video-bytes-\x00\xff"), 5000)
	encoded := base64.StdEncoding.EncodeToString(raw)
	// base64 antes do mimetype, barras escapadas e campos aninhados ignorados.
	encoded = strings.ReplaceAll(encoded, "/", `\/`)
	body := `{"mediaType":"documentMessage","size":{"fileLength":{"low":1,"high":0},"list":[1,true,null,"x\"y"]},` +
		`"base64":"` + encoded + `","caption":null,"mimetype":"video/mp4","fileName":"SBH é.mp4"}`
	var dst bytes.Buffer
	meta, size, err := extractBase64Media(strings.NewReader(body), &dst, 1<<30)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if !bytes.Equal(dst.Bytes(), raw) || size != int64(len(raw)) {
		t.Fatalf("bytes divergentes: size=%d len=%d", size, len(raw))
	}
	if meta.MimeType != "video/mp4" || meta.FileName != "SBH é.mp4" {
		t.Fatalf("meta = %+v", meta)
	}
}

func TestExtractBase64Media_EnforcesLimit(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 2048))
	_, _, err := extractBase64Media(strings.NewReader(`{"base64":"`+encoded+`"}`), &bytes.Buffer{}, 1024)
	if !errors.Is(err, errMediaTooLarge) {
		t.Fatalf("err = %v, queria errMediaTooLarge", err)
	}
}

func TestExtractBase64Media_RejectsMissingMedia(t *testing.T) {
	if _, _, err := extractBase64Media(strings.NewReader(`{"mimetype":"image/png"}`), &bytes.Buffer{}, 1024); err == nil {
		t.Fatal("resposta sem base64 deveria falhar")
	}
	if _, _, err := extractBase64Media(strings.NewReader(`not json`), &bytes.Buffer{}, 1024); err == nil {
		t.Fatal("corpo invalido deveria falhar")
	}
}
