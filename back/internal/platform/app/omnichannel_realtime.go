package app

import (
	"context"
	"errors"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel"
)

// omnichannelRealtimeProjector liga o realtime por usuario ao servico do omnichannel. O
// servico so existe depois do Init do modulo, por isso a resolucao e preguicosa.
type omnichannelRealtimeProjector struct {
	service func() *omnichannel.Service
}

var errOmnichannelRealtimeUnavailable = errors.New("omnichannel realtime: servico indisponivel")

func (p omnichannelRealtimeProjector) svc() (*omnichannel.Service, error) {
	if p.service == nil {
		return nil, errOmnichannelRealtimeUnavailable
	}
	s := p.service()
	if s == nil {
		return nil, errOmnichannelRealtimeUnavailable
	}
	return s, nil
}

func (p omnichannelRealtimeProjector) RealtimeVisibility(ctx context.Context, accountID, userID string) (omnichannel.VisibilityScope, bool, error) {
	s, err := p.svc()
	if err != nil {
		return omnichannel.VisibilityScope{}, false, err
	}
	return s.RealtimeVisibility(ctx, accountID, userID)
}

func (p omnichannelRealtimeProjector) RealtimeResolveTarget(ctx context.Context, accountID, conversationID, messageID string) (omnichannel.RealtimeChangeTarget, bool, error) {
	s, err := p.svc()
	if err != nil {
		return omnichannel.RealtimeChangeTarget{}, false, err
	}
	return s.RealtimeResolveTarget(ctx, accountID, conversationID, messageID)
}

func (p omnichannelRealtimeProjector) RealtimeProjectConversation(ctx context.Context, accountID string, visibility omnichannel.VisibilityScope, conversationID string) (*omnichannel.ConversationView, error) {
	s, err := p.svc()
	if err != nil {
		return nil, err
	}
	return s.RealtimeProjectConversation(ctx, accountID, visibility, conversationID)
}

func (p omnichannelRealtimeProjector) RealtimeProjectMessage(ctx context.Context, accountID string, visibility omnichannel.VisibilityScope, conversationID, messageID string) (*omnichannel.MessageView, error) {
	s, err := p.svc()
	if err != nil {
		return nil, err
	}
	return s.RealtimeProjectMessage(ctx, accountID, visibility, conversationID, messageID)
}
