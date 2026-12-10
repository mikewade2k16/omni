package omnichannel

import (
	"encoding/json"
	"regexp"
	"strings"
)

var templatePlaceholder = regexp.MustCompile(`\{\{\s*(\d+)\s*\}\}`)

// templateBody extrai o texto do componente BODY e conta as variaveis {{n}}. O texto serve
// de preview e de conteudo gravado (o que o cliente le); o envio usa nome + parametros.
func templateBody(components json.RawMessage) (string, int) {
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(components, &parts) != nil {
		return "", 0
	}
	for _, part := range parts {
		if strings.EqualFold(part.Type, "BODY") {
			highest := 0
			for _, match := range templatePlaceholder.FindAllStringSubmatch(part.Text, -1) {
				n := 0
				for _, r := range match[1] {
					n = n*10 + int(r-'0')
				}
				if n > highest {
					highest = n
				}
			}
			return part.Text, highest
		}
	}
	return "", 0
}
