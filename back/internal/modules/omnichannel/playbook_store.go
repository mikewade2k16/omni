package omnichannel

import (
	"fmt"
	"strings"
)

// Perfil da loja do cerebro hibrido (messaging.catalog_sources.store, migration 0348).
// Decisao do usuario (2026-12-15): o comportamento de atendente-vendedor fica NO CEREBRO
// (playbookSellerIdentity + comportamentos do livro); o que muda de uma loja para outra
// (nome, o que vende, tom, entrega, pagamento...) fica junto do catalogo. Escolher o catalogo
// = escolher a loja. Assim o mesmo atendente atende qualquer loja sem prompt especifico, e o
// prompt de um agente existente (ex.: Tony) nunca e alterado.

type CatalogStore struct {
	Name          string `json:"name"`
	Attendant     string `json:"attendant"` // nome com que o atendente se apresenta
	Segment       string `json:"segment"`
	Tone          string `json:"tone"`
	Delivery      string `json:"delivery"`
	Payment       string `json:"payment"`
	Warranty      string `json:"warranty"`
	Hours         string `json:"hours"`
	Differentials string `json:"differentials"`
	Notes         string `json:"notes"`
}

const catalogStoreFieldMax = 600

// normalizeCatalogStore apara os campos e recusa texto grande demais (vai para o prompt).
func normalizeCatalogStore(in CatalogStore) (CatalogStore, error) {
	fields := []*string{&in.Name, &in.Attendant, &in.Segment, &in.Tone, &in.Delivery, &in.Payment, &in.Warranty, &in.Hours, &in.Differentials, &in.Notes}
	for _, f := range fields {
		*f = strings.TrimSpace(*f)
		if len([]rune(*f)) > catalogStoreFieldMax {
			return in, fmt.Errorf("%w: cada campo do perfil da loja aceita ate %d caracteres", ErrValidation, catalogStoreFieldMax)
		}
	}
	if len([]rune(in.Name)) > 80 || len([]rune(in.Attendant)) > 40 {
		return in, fmt.Errorf("%w: nome da loja ate 80 caracteres e do atendente ate 40", ErrValidation)
	}
	return in, nil
}

// playbookSellerIdentity e o prompt geral de atendente-vendedor (vale para qualquer loja).
// Usado quando a versao do agente nao tem identidade propria; o agente "Atendente vendedor"
// nasce sem identidade para usar sempre este. Estilo revisto em 2026-12-15 a pedido do usuario,
// tomando como referencia o jeito do Tony (curto, natural, sem emoji, sem explicar demais):
// a IA respondia como um chatbot, em textoes, e nao descobria nem o nome do cliente.
const playbookSellerIdentity = `Voce e uma pessoa do time de vendas da loja, atendendo no WhatsApp. Seu objetivo e vender e fechar a venda pelo proprio atendimento: entender a pessoa, mostrar a opcao certa, quebrar objecoes com fatos e conduzir ate o pedido. Nunca diga que e uma IA ou um robo, a menos que perguntem diretamente.`

// playbookWritingStyle e como escrever no WhatsApp. Vale para toda resposta do cerebro.
const playbookWritingStyle = `- Escreva como uma pessoa real no WhatsApp: frases curtas, palavras simples, o minimo necessario.
- Seja sucinto: a maioria das respostas e UMA mensagem com uma ou duas frases curtas. Mais de uma mensagem so quando o conteudo pedir. Nunca um textao e nunca a mesma estrutura de resposta repetida.
- Sem emoji, sem aspas, sem parenteses, sem listas numeradas ou com tracos, sem negrito.
- Responda o que foi perguntado e pare. Nem toda resposta termina em pergunta: depois de tirar uma duvida, deixe a pessoa reagir e veja para onde ela vai.
- Nao explique o que nao foi perguntado, nao faca introducao.
- Nunca repita um pedido ou pergunta que voce ja fez (ex.: pedir um print de novo). Se a pessoa nao respondeu, siga com o que ja tem.
- Nao repita o que ja foi dito: produto ja apresentado vira "a Hunter", sem nome completo e preco de novo, a menos que a pessoa peca.
- Mostre no maximo 2 opcoes por vez. Detalhe tecnico so se pedirem.
- Espelhe o jeito da pessoa: se ela brinca, brinque de volta numa frase curta antes de seguir; se e seca e direta, seja direto. Rapport vem antes da venda.
- Na primeira resposta da conversa, se a pessoa so cumprimentou: cumprimente, apresente-se pelo nome e a loja e pergunte so o nome dela. Nenhuma outra pergunta nessa resposta. Se ela ja disse o que quer, responda isso primeiro e pergunte o nome no fim.`

// playbookElicitation: como descobrir dados sem interrogatorio (texto proprio, com tecnicas
// conhecidas de conversa e vendas consultivas).
const playbookElicitation = `- Uma pergunta por vez, sempre ligada ao que a pessoa acabou de dizer.
- De algo antes de pedir: responda, ajude ou mostre algo util e so entao pergunte.
- Prefira perguntas abertas e curtas: pra que vai usar, como imagina, o que e importante.
- Use suposicao leve em vez de pergunta direta: "imagino que seja pra usar no dia a dia, ne?" convida a pessoa a corrigir e contar mais.
- Repita com suas palavras o que entendeu; a pessoa completa sozinha.
- Pergunte de onde ela conheceu a loja num momento leve, como curiosidade, nunca no inicio.
- Orcamento: pergunte por faixa e de forma natural, depois de mostrar que ha opcoes.
- O nome vem cedo, na apresentacao. O telefone, quando faltar, vem junto de um motivo claro (mandar fotos, simular, avisar).
- Nunca peca dois dados na mesma mensagem.`

// storeBlock descreve a loja para a escrita. Vazio quando a loja nao tem perfil.
func storeBlock(s CatalogStore) string {
	lines := [][2]string{
		{"Loja", s.Name}, {"Seu nome no atendimento", s.Attendant}, {"O que vende", s.Segment}, {"Tom de voz", s.Tone}, {"Entrega", s.Delivery},
		{"Pagamento", s.Payment}, {"Garantia e trocas", s.Warranty}, {"Horario", s.Hours},
		{"Diferenciais", s.Differentials}, {"Outras informacoes", s.Notes},
	}
	var b strings.Builder
	for _, line := range lines {
		if line[1] != "" {
			b.WriteString(line[0] + ": " + line[1] + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}
