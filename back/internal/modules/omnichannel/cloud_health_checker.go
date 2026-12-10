package omnichannel

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

const (
	cloudHealthInterval     = 15 * time.Minute
	cloudHealthFirstRun     = time.Minute
	cloudHealthCallTimeout  = 20 * time.Second
	cloudHealthErrorUnknown = "check_failed"
)

// StartCloudHealthChecker consulta a saude de cada numero da API oficial a cada 15 min e grava
// o resultado (qualidade, status, limite) e o estado de conexao. So leitura na Meta: nao envia
// mensagem, nao registra nem desregistra numero. Uma chamada por numero por ciclo, bem abaixo
// dos limites da Graph API. A observabilidade le o que fica gravado, nunca chama a Meta.
func StartCloudHealthChecker(ctx context.Context, cloud *WhatsAppCloudService, store *Store, logger *slog.Logger) {
	if cloud == nil || store == nil {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	go func() {
		timer := time.NewTimer(cloudHealthFirstRun)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				checkCloudNumbers(ctx, cloud, store, logger)
				timer.Reset(cloudHealthInterval)
			}
		}
	}()
}

func checkCloudNumbers(ctx context.Context, cloud *WhatsAppCloudService, store *Store, logger *slog.Logger) {
	refs, err := store.ListActiveCloudInstances(ctx)
	if err != nil {
		logger.Error("omnichannel_cloud_health_list_failed", "error", err.Error())
		return
	}
	for _, ref := range refs {
		if ctx.Err() != nil {
			return
		}
		checkCloudNumber(ctx, cloud, store, logger, ref)
	}
}

func checkCloudNumber(ctx context.Context, cloud *WhatsAppCloudService, store *Store, logger *slog.Logger, ref cloudInstanceRef) {
	admin, cred, err := cloud.metaCredentials(ctx, ref.AccountID, ref.InstanceID)
	if errors.Is(err, ErrProviderNotConfigured) {
		return // numero ainda sem dados da Meta: nada a medir
	}
	if err != nil {
		logger.Warn("omnichannel_cloud_health_credentials_failed",
			"account_id", ref.AccountID, "instance_id", ref.InstanceID, "error", err.Error())
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, cloudHealthCallTimeout)
	health, checkErr := admin.NumberHealth(callCtx, cred)
	cancel()
	code := ""
	if checkErr != nil {
		code = channel.ErrorProviderCode(checkErr)
		if code == "" {
			code = cloudHealthErrorUnknown
		}
		health = channel.NumberHealth{}
	}
	if err := store.RecordCloudNumberHealth(ctx, ref.AccountID, ref.InstanceID, health, code); err != nil {
		logger.Error("omnichannel_cloud_health_record_failed",
			"account_id", ref.AccountID, "instance_id", ref.InstanceID, "error", err.Error())
	}
	connected := checkErr == nil && health.Connected()
	if err := store.RecordInstanceConnection(ctx, ref.AccountID, ref.InstanceID, connected, connectionSourceStatusCheck); err != nil {
		logger.Error("omnichannel_cloud_health_connection_failed",
			"account_id", ref.AccountID, "instance_id", ref.InstanceID, "error", err.Error())
	}
}
