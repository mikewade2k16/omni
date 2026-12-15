package omnichannel

import (
	"bytes"
	"context"
	"fmt"
)

// SendAIAttachments manda as fotos/fichas de produto que a IA escolheu, depois do texto. Cada
// arquivo sai do banco (catalog_media), vai para o disco de midia da conversa e entra no outbox
// como anexo da IA, com a mesma trava de geracao das mensagens de texto. Chave idempotente
// "ai-reply:<run>:a<n>": repetir o job nao duplica; arquivo de uma tentativa repetida e removido.
func (s *SendService) SendAIAttachments(ctx context.Context, accountID, conversationID string, refs []CatalogMediaRef, runID, inboundMessageID string, generation int64) error {
	if s.media == nil {
		return ErrMediaInvalid
	}
	base := "ai-reply:" + firstNonEmpty(runID, inboundMessageID)
	for i, ref := range refs {
		meta, data, err := s.store.CatalogMediaData(ctx, accountID, ref.ID)
		if err != nil {
			return err
		}
		stored, err := s.media.SaveReader(accountID, conversationID, meta.MimeType, meta.FileName, bytes.NewReader(data), int64(len(data))+1)
		if err != nil {
			return err
		}
		messageType := "IMAGE"
		if meta.Kind == catalogMediaDocument {
			messageType = "DOCUMENT"
		}
		view, created, err := s.store.CreateAIOutboundMedia(ctx, accountID, conversationID, meta.Caption, runID,
			fmt.Sprintf("%s:a%d", base, i+1), generation, aiOutboundMedia{MessageType: messageType, Stored: stored})
		if err != nil || !created {
			_ = s.media.Remove(stored.StorageKey)
			if err != nil {
				return err
			}
			continue
		}
		s.publishMessageCreated(ctx, accountID, view)
		s.audit(ctx, accountID, "", conversationID, view.ID, "MESSAGE_OUTBOUND_QUEUED")
	}
	return nil
}
