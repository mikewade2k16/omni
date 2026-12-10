package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/access"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/accounting"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/automation"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/bi"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/bio"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/calendar"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/cardapio"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/contentoperations"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/core"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/crm"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/crm/catalog"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/crm/erp"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/customerdata"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/customerintelligence"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/finance"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/knowledge"
	metaads "github.com/mikewade2k16/lista-da-vez/back/internal/modules/meta_ads"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/notifications"
	observabilitymodule "github.com/mikewade2k16/lista-da-vez/back/internal/modules/observability"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/operationgoals"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/planning"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/alerts"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/analytics"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/communications"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/consultants"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/feedback"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/operations"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/performancefeedback"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/reports"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/settings"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/queue/transcriptions"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/realtime"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/roadmap"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/site"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/socialpublishing"
	objectstorage "github.com/mikewade2k16/lista-da-vez/back/internal/modules/storage"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/stores"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/tasks"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/tenants"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/tools"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/users"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/background"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/config"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/events"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/mailer"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/modules"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/observability"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// obs pode ser nil (OBSERVABILITY_ENABLED=false): middleware e coletor viram no-op.
//
// ctx e o contexto raiz dos workers de background (cancelado no shutdown) e bg rastreia as
// goroutines e os Close dos modulos para o shutdown esperar (A-03).
func BuildHTTPHandler(ctx context.Context, bg *background.Group, cfg config.Config, logger *slog.Logger, pool *pgxpool.Pool, obs *observability.Runtime) (http.Handler, error) {
	const operationsAlertMonitorInterval = 3 * time.Second
	const feedbackAttachmentCleanupInterval = 6 * time.Hour

	// Proxies confiaveis para X-Forwarded-For/X-Real-IP (A-01). Env invalido falha o boot em vez
	// de cair em padrao silencioso.
	if err := configureTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, err
	}

	omnichannelSecretBox, err := secretbox.FromEnv()
	if err != nil {
		return nil, err
	}
	hasher := auth.NewBcryptHasher(cfg.BcryptCost)
	userStore := auth.NewPostgresUserStore(pool)
	tokenManager := auth.NewHMACTokenManager(cfg.AuthTokenSecret, cfg.AuthTokenTTL)
	avatarStorage := auth.NewDiskAvatarStorage(cfg.UploadsDir)
	feedbackImageStorage := feedback.NewDiskImageStorage(cfg.UploadsDir)
	passwordResetDelivery, err := auth.BuildPasswordResetDelivery(auth.SMTPPasswordResetDeliveryConfig{
		AppName:            cfg.AppName,
		Host:               cfg.SMTPHost,
		Port:               cfg.SMTPPort,
		Username:           cfg.SMTPUsername,
		Password:           cfg.SMTPPassword,
		FromEmail:          cfg.SMTPFromEmail,
		FromName:           cfg.SMTPFromName,
		TLSMode:            auth.SMTPTLSMode(cfg.SMTPTLSMode),
		InsecureSkipVerify: cfg.SMTPInsecureSkipVerify,
		Timeout:            cfg.SMTPTimeout,
	}, logger)
	if err != nil {
		return nil, err
	}
	consultantRepository := consultants.NewPostgresRepository(pool)
	consultantProfileSync := consultants.NewProfileSync(consultantRepository)
	usersRepository := users.NewPostgresRepository(pool)
	accessRepository := access.NewPostgresRepository(pool)
	accessService := access.NewService(accessRepository, newAccessSubjectResolver(usersRepository))
	authService := auth.NewService(userStore, hasher, tokenManager, avatarStorage, accessService, nil, consultantProfileSync)
	// P0.2: sessoes reais ligadas. Login passa a emitir `sid` + linha em
	// core.user_sessions; Authenticate checa revoked_at; logout revoga. Sem isto
	// o logout era apenas client-side e o token continuava valido ate expirar.
	authService.SetSessionRepository(auth.NewPostgresSessionRepository(pool))
	invitationService := auth.NewInvitationService(userStore, hasher, tokenManager, cfg.WebAppURL, cfg.AuthInviteTTL)
	passwordResetService := auth.NewPasswordResetService(userStore, userStore, hasher, passwordResetDelivery, cfg.AuthPasswordResetTTL)
	authMiddleware := auth.NewMiddleware(authService)
	tenantRepository := tenants.NewPostgresRepository(pool)
	tenantService := tenants.NewService(tenantRepository)
	realtimeHub := realtime.NewHub()
	realtimeService := realtime.NewService(authService, nil, tenantService, cfg.CORSAllowedOrigins, realtimeHub, pool)
	authService.SetContextPublisher(realtimeService)
	accessService.SetContextPublisher(realtimeService)
	storeRepository := stores.NewPostgresRepository(pool)
	storeService := stores.NewService(storeRepository, realtimeService)
	realtimeService.SetStoreFinder(storeService)
	consultantService := consultants.NewService(
		consultantRepository,
		hasher,
		cfg.ConsultantEmailDomain,
		cfg.ConsultantDefaultPassword,
	)
	settingsRepository := settings.NewPostgresRepository(pool)
	settingsService := settings.NewService(settingsRepository, realtimeService)
	catalogRepository := catalog.NewPostgresRepository(pool)
	catalogService := catalog.NewService(catalogRepository, newCatalogStoreFinderAdapter(storeService))
	alertsRepository := alerts.NewPostgresRepository(pool)
	alertsService := alerts.NewService(alertsRepository)
	alertsService.SetContextPublisher(realtimeService)
	operationsRepository := operations.NewPostgresRepository(pool)
	operationsService := operations.NewService(operationsRepository, realtimeService, newOperationsStoreScopeAdapter(storeService))
	communicationsRepository := communications.NewPostgresRepository(pool)
	communicationsService := communications.NewService(communicationsRepository)
	var omnichannelModule *omnichannel.Module
	omniChatCredentials := automationCredentialAdapter{
		service: func() *omnichannel.AIService {
			if omnichannelModule == nil {
				return nil
			}
			return omnichannelModule.AIService()
		},
	}
	transcriptionsCredentials := queueTranscriptionCredentialAdapter{
		service: func() *omnichannel.AIService {
			if omnichannelModule == nil {
				return nil
			}
			return omnichannelModule.AIService()
		},
	}
	transcriptionsRepository := transcriptions.NewPostgresRepository(pool)
	transcriptionsStorage := transcriptions.NewDiskAudioStorage(transcriptions.AudioDirectoryFromEnv())
	transcriptionsService := transcriptions.NewService(transcriptionsRepository, transcriptionsStorage, transcriptionsCredentials)
	transcriptionsService.SetContextPublisher(realtimeService)
	transcriptionsWorker := transcriptions.NewWorker(
		transcriptionsRepository,
		transcriptionsStorage,
		transcriptions.NewWhisperClient(transcriptions.WhisperConfigFromEnv()),
		logger,
	)
	bg.Go(ctx, "transcriptions_worker", transcriptionsWorker.Run)
	transcriptionsAnalysisWorker := transcriptions.NewAnalysisWorker(
		transcriptionsRepository,
		transcriptions.NewN8nAnalyzer(transcriptions.N8nAnalyzerConfigFromEnv()),
		transcriptionsCredentials,
		logger,
	)
	operationsService.SetAlertCoordinator(alertsService)
	alertsService.SetOperationsScanner(operationsService)
	bg.Loop(ctx, "operations_alert_monitor", func(ctx context.Context) {
		ticker := time.NewTicker(operationsAlertMonitorInterval)
		defer ticker.Stop()

		for {
			if err := operationsService.ProcessTimedAlerts(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("operations_alert_monitor_failed", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
	reportsRepository := reports.NewPostgresRepository(pool)
	reportsService := reports.NewService(reportsRepository, storeService)
	analyticsRepository := analytics.NewPostgresRepository(pool)
	analyticsService := analytics.NewService(analyticsRepository, storeService)
	performanceFeedbackRepository := performancefeedback.NewPostgresRepository(pool)
	performanceFeedbackService := performancefeedback.NewService(
		performanceFeedbackRepository,
		storeService,
		newPerformanceFeedbackMetricsAdapter(analyticsService),
	)
	feedbackRepository := feedback.NewPostgresRepository(pool)
	feedbackService := feedback.NewService(feedbackRepository, feedbackImageStorage)
	bg.Loop(ctx, "feedback_attachment_cleanup", func(ctx context.Context) {
		ticker := time.NewTicker(feedbackAttachmentCleanupInterval)
		defer ticker.Stop()

		for {
			deletedCount, err := feedbackService.CleanupExpiredAttachments(ctx)
			if err != nil {
				if ctx.Err() == nil {
					logger.Warn("feedback_attachment_cleanup_failed", "error", err)
				}
			} else if deletedCount > 0 {
				logger.Info("feedback_attachment_cleanup_completed", "deleted_count", deletedCount)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
	erpRepository := erp.NewPostgresRepository(pool)
	erpService := erp.NewService(erpRepository, erp.Options{
		Env:                        cfg.Env,
		SourceKind:                 cfg.ERPSourceKind,
		SourceRecursive:            cfg.ERPSourceRecursive,
		SourceDir:                  cfg.ERPLocalSourceDir,
		StorageDir:                 cfg.ERPStorageDir,
		BootstrapItemFile:          cfg.ERPBootstrapItemFile,
		BootstrapCustomerFile:      cfg.ERPBootstrapCustomerFile,
		BootstrapEmployeeFile:      cfg.ERPBootstrapEmployeeFile,
		BootstrapOrderFile:         cfg.ERPBootstrapOrderFile,
		BootstrapOrderCanceledFile: cfg.ERPBootstrapOrderCanceledFile,
		AllowManualSync:            cfg.ERPAllowManualSync,
		FTPHost:                    cfg.ERPFTPHost,
		FTPPort:                    cfg.ERPFTPPort,
		FTPUser:                    cfg.ERPFTPUser,
		FTPPassword:                cfg.ERPFTPPassword,
		FTPKeyPath:                 cfg.ERPFTPKeyPath,
		FTPRemoteDir:               cfg.ERPFTPRemoteDir,
		FTPHostKey:                 cfg.ERPFTPHostKey,
		RootStoreCode:              cfg.ERPRootStoreCode,
		SyncAutomaticEnabled:       cfg.ERPSyncAutomaticEnabled,
		SyncInterval:               cfg.ERPSyncInterval,
		SyncHourUTC:                cfg.ERPSyncHourUTC,
		SyncDryRunDefault:          cfg.ERPSyncDryRunDefault,
		CSVMaxBytes:                cfg.ERPCSVMaxBytes,
		ManualSyncMaxFiles:         cfg.ERPManualSyncMaxFiles,
		BackfillMaxFiles:           cfg.ERPBackfillMaxFiles,
		ManualSyncMinInterval:      cfg.ERPManualSyncMinInterval,
	})
	// Ponte de meta no snapshot: operations obtem o goalProgress canonico do CRM
	// via o service do erp (adapter na composition root => sem ciclo de import).
	// Injecao opcional/nil-safe: se falhar, o snapshot degrada com GoalStats=nil.
	operationsService.SetGoalProgressProvider(newOperationsGoalProgressAdapter(erpService))
	if recovered, err := erpRepository.RecoverOrphanedSyncRuns(ctx, 2*time.Hour); err != nil {
		logger.Warn("erp_orphan_recovery_failed", "error", err)
	} else if recovered > 0 {
		logger.Info("erp_orphaned_runs_recovered", "count", recovered)
	}

	if cfg.ERPSyncAutomaticEnabled {
		logger.Info("erp_sync_scheduler_started",
			"source_kind", cfg.ERPSourceKind,
			"interval", cfg.ERPSyncInterval.String(),
			"hour_utc", cfg.ERPSyncHourUTC,
			"dry_run", cfg.ERPSyncDryRunDefault,
		)
		bg.Loop(ctx, "erp_sync_scheduler", func(ctx context.Context) {
			if missedFor, ok := missedERPScheduledRun(time.Now().UTC(), cfg.ERPSyncInterval, cfg.ERPSyncHourUTC); ok {
				alreadyRan, err := erpRepository.HasAutomaticCSVSyncRunSince(ctx, missedFor)
				if err != nil {
					logger.Warn("erp_automatic_sync_catchup_check_failed",
						"scheduled_for", missedFor,
						"error", err,
					)
				} else if !alreadyRan {
					logger.Info("erp_automatic_sync_catchup_started",
						"scheduled_for", missedFor,
						"dry_run", cfg.ERPSyncDryRunDefault,
					)
					runERPAutomaticSync(ctx, logger, erpService, cfg.ERPSyncDryRunDefault, missedFor, "catchup")
				}
			}

			for {
				scheduledFor := nextERPScheduledRun(time.Now().UTC(), cfg.ERPSyncInterval, cfg.ERPSyncHourUTC)
				wait := time.Until(scheduledFor)
				if wait > 0 {
					timer := time.NewTimer(wait)
					select {
					case <-ctx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}
				if ctx.Err() != nil {
					return
				}

				runERPAutomaticSync(ctx, logger, erpService, cfg.ERPSyncDryRunDefault, scheduledFor, "scheduled")
			}
		})
	}
	usersService := users.NewService(usersRepository, hasher, invitationService, realtimeService, consultantProfileSync)
	// Atalho unificado: editar/criar consultor pela grade de Usuarios sincroniza o
	// roster (queue.consultants) e transmite operation.updated ao vivo por loja.
	usersService.SetOperationPublisher(realtimeService)
	// AC-01: cache de Principals com TTL curto + invalidacao sincrona. nil quando
	// AUTH_PRINCIPAL_CACHE_TTL=0s (comportamento legado preservado).
	principalCache := wirePrincipalCache(ctx, bg, cfg, logger, authService, accessService, usersService)
	biService := bi.NewService(bi.Options{
		CompanyKey:         cfg.PerolaBICompanyKey,
		Login:              cfg.PerolaBILogin,
		Pass:               cfg.PerolaBIPass,
		StaticToken:        cfg.PerolaBIStaticToken,
		DefaultCNPJEmpresa: cfg.PerolaBICNPJEmpresa,
		TokenTTL:           cfg.PerolaBITokenTTL.String(),
		RequestTimeout:     cfg.PerolaBIRequestTimeout.String(),
		PageLimit:          cfg.PerolaBIPageLimit,
		MaxPages:           cfg.PerolaBIMaxPages,
	})

	mux := http.NewServeMux()
	if strings.TrimSpace(cfg.UploadsDir) != "" {
		mux.Handle("GET /uploads/", newUploadsHandler(cfg.UploadsDir))
	}
	// Painel de observabilidade (platform_admin) + coletor do front (logado).
	observabilityStore := observabilitymodule.NewStore(pool)
	observabilityAlerts := observabilitymodule.NewAlerts(observabilityStore, mailer.New(mailer.Config{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
		FromEmail: cfg.SMTPFromEmail, FromName: cfg.SMTPFromName, TLSMode: mailer.TLSMode(cfg.SMTPTLSMode),
		InsecureSkipVerify: cfg.SMTPInsecureSkipVerify, Timeout: cfg.SMTPTimeout,
	}), observabilitymodule.AlertConfigFromEnv(cfg.WebAppURL), logger)
	if obs.Enabled() {
		// Para com o contexto raiz (shutdown).
		observabilityAlerts.Start(ctx)
	}
	observabilitymodule.RegisterRoutes(mux, observabilitymodule.NewService(observabilityStore, obs, cfg.Env).WithAlerts(observabilityAlerts), authMiddleware)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		// AC-16: ping real no banco (o pool pgx e lazy — sem isso a api responde 200
		// mesmo com o Postgres morto). 503 = healthcheck do compose marca unhealthy e
		// o smoke do deploy falha alto. Erro NUNCA vai no corpo (endpoint publico).
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		status := http.StatusOK
		overall := "ok"
		dbStatus := "ok"
		if err := pool.Ping(pingCtx); err != nil {
			status = http.StatusServiceUnavailable
			overall = "degraded"
			dbStatus = "unreachable"
			logger.Warn("healthz_db_ping_failed", "error", err)
		}

		httpapi.WriteJSON(w, status, map[string]any{
			"service": cfg.AppName,
			"status":  overall,
			"db":      dbStatus,
			"modules": []string{
				"auth",
				"tenants",
				"stores",
				"consultants",
				"settings",
				"catalog",
				"operations",
				"realtime",
				"reports",
				"analytics",
				"alerts",
				"access",
				"feedback",
				"erp",
				"bi",
				"users",
				"customer_data",
				"customer_intelligence",
			},
			"tenantMode":    "owner-is-client",
			"coreV2Enabled": cfg.CoreV2Enabled,
		})
	})

	if cfg.CoreV2Enabled {
		logger.Info("core_v2 feature flag enabled — multi-tenant refactor code paths active")
	}

	auth.RegisterRoutes(mux, authService, invitationService, passwordResetService, authMiddleware, auth.GatewayConfig{
		CookieDomain: cfg.AuthGatewayCookieDomain,
		LoginURL:     cfg.WebAppURL,
	})
	registerContextRoutes(mux, authService, authMiddleware, tenantService, storeService)
	tenants.RegisterRoutes(mux, tenantService, authMiddleware)
	stores.RegisterRoutes(mux, storeService, authMiddleware)
	consultants.RegisterRoutes(mux, consultantService, authMiddleware)
	settings.RegisterRoutes(mux, settingsService, authMiddleware, cfg.Env)
	catalog.RegisterRoutes(mux, catalogService, authMiddleware)
	operations.RegisterRoutes(mux, operationsService, authMiddleware)
	communications.RegisterRoutes(mux, communicationsService, authMiddleware)
	transcriptions.RegisterRoutes(mux, transcriptionsService, authMiddleware)
	alerts.RegisterRoutes(mux, alertsService, authMiddleware)
	realtime.RegisterRoutes(mux, realtimeService, authMiddleware)
	reports.RegisterRoutes(mux, reportsService, authMiddleware)
	analytics.RegisterRoutes(mux, analyticsService, authMiddleware)
	performancefeedback.RegisterRoutes(mux, performanceFeedbackService, authMiddleware)
	access.RegisterRoutes(mux, accessService, authMiddleware)
	feedback.RegisterRoutes(mux, feedbackService, authMiddleware)
	erp.RegisterRoutes(mux, erpService, authMiddleware)
	bi.RegisterRoutes(mux, biService, authMiddleware)
	users.RegisterRoutes(mux, usersService, authMiddleware)

	// P0.5: modulos presentes no codigo mas ausentes do boot (front chamava as
	// rotas e recebia 404). site = admin de leads/produtos/tracking + ingest de
	// webhooks; operationgoals = metas (/v1/operations/goals); roadmap = /v1/roadmap/*.
	siteService := site.NewService(
		site.NewPostgresLeadRepository(pool),
		site.NewPostgresProductRepository(pool),
		site.NewPostgresWebhookSourceRepository(pool),
		site.NewPostgresTrackingRepository(pool),
	).WithProductSync(site.NewPostgresProductSourceRepository(pool), site.NewProductSourceClient()).
		WithImageCache(site.NewImageCache(cfg.UploadsDir)).
		WithProductErp(site.NewPostgresProductErpRepository(pool))
	site.RegisterAdminRoutes(mux, siteService, authMiddleware)
	site.RegisterIngestRoutes(mux, siteService)

	operationGoalsService := operationgoals.NewService(operationgoals.NewPostgresRepository(pool), storeService, realtimeService)
	operationgoals.RegisterRoutes(mux, operationGoalsService, authMiddleware)
	planningService := planning.NewService(planning.NewPostgresRepository(pool), storeService, realtimeService)
	planning.RegisterRoutes(mux, planningService, authMiddleware)

	roadmapService := roadmap.NewService(roadmap.NewPostgresRepository(pool))
	roadmap.RegisterRoutes(mux, roadmapService, authMiddleware)

	// modulesGuard fica nil quando CoreV2 esta desligado (modo legado, sem
	// gating multi-tenant). Quando ligado, e instanciado no bloco abaixo e
	// aplicado no Chain via RequireModuleByPath.
	var modulesGuard *httpapi.AccountModulesGuard

	if cfg.CoreV2Enabled {
		bus := events.NewInMemoryBus(logger)
		notificationService := notifications.NewService(
			notifications.NewPostgresRepository(pool),
			notifications.NewInAppAdapter(realtimeService),
			notifications.NewEmailAdapter(),
			notifications.NewWhatsAppAdapter(),
			notifications.NewPushAdapter(),
		)
		relationRegistry := modules.NewRelationRegistry(
			erp.NewRelationResolver(pool),
			erp.NewCRMRelationResolver(pool),
			operations.NewRelationResolver(pool),
			// calendar: resolve o vinculo evento<->task (contrato C10) para o expand de
			// relations do tasks (label "<date> - <title>", url /calendario?date=).
			calendar.NewRelationResolver(pool),
		)
		// WAVE 5 (E2): registry de sync INVERTIDO tasks->calendar. Fica vazio aqui; o handler
		// do calendar entra abaixo (LAZY), depois que o calendarModule existe. Injetado no
		// tasksModule (WithRelationSync) para o tasks avisar o calendar a cada mudanca de task.
		syncRegistry := modules.NewRelationSyncRegistry()

		registry := modules.NewRegistry(logger)
		registry.MustRegister(core.New())
		storageModule := objectstorage.New(objectstorage.Config{
			Enabled:                           cfg.R2Enabled,
			AccountID:                         cfg.R2AccountID,
			Bucket:                            cfg.R2Bucket,
			AccessKeyID:                       cfg.R2AccessKeyID,
			SecretAccessKey:                   cfg.R2SecretAccessKey,
			RequestTimeout:                    cfg.R2RequestTimeout,
			UploadTimeout:                     cfg.R2UploadTimeout,
			AnalyticsToken:                    cfg.R2AnalyticsToken,
			AllowNonEmptyBucketInitialization: cfg.R2AllowNonEmptyBucketInitialization,
			UploadsDir:                        cfg.UploadsDir,
		})
		registry.MustRegister(storageModule)
		storageProvider := func() *objectstorage.Service { return storageModule.Service() }
		taskVideoStorage := newHybridTaskVideoStorage(storageProvider, tasks.NewDiskVideoStorage(cfg.UploadsDir))
		calendarMediaStorage := newHybridCalendarMediaStorage(storageProvider, calendar.NewDiskMediaStorage(cfg.UploadsDir))
		registry.MustRegister(notifications.New(notificationService))
		// tasksModule e retido para injetar seu Service no calendar (integracao C10) como
		// provider LAZY — a closure resolve o Service so no primeiro uso, imune a ordem de
		// Build no Registry.
		tasksModule := tasks.New(realtimeService, notificationService, relationRegistry, taskVideoStorage).
			WithRelationSync(syncRegistry) // WAVE 5 (E2): tasks avisa o calendar a cada mudanca de task
		registry.MustRegister(tasksModule)
		// queue e crm declaram catalogo (permissoes + role templates) para que
		// core.modules contenha "queue"/"crm". Sem isso, a seed 0124 vira no-op
		// e o RequireModuleByPath fail-close em todas as rotas de queue/crm.
		// Rotas continuam no wiring legado abaixo (Build retorna handle sem rotas).
		registry.MustRegister(queue.New())
		registry.MustRegister(crm.New())
		// automation: painel de WhatsApp/IA. Rotas montadas via handle.RegisterRoutes
		// (loop abaixo); gating em moduleGatingRules (/v1/automation -> automation).
		automationModule := automation.New(
			automation.WithOmniChatCredentialResolver(omniChatCredentials),
		)
		registry.MustRegister(automationModule)
		// meta_ads: painel de Meta/Facebook Ads. Rotas montadas via
		// handle.RegisterRoutes (loop abaixo); gating em moduleGatingRules
		// (/v1/meta-ads -> meta_ads).
		var calendarModule *calendar.Module
		metaAdsModule := metaads.New()
		registry.MustRegister(metaAdsModule)
		// bio: paginas de link-in-bio servidas pelo front bio (repo separado).
		// Painel em /v1/bio (gating abaixo); rota publica /v1/public/bio/{slug}
		// fora do gate. Plano: docs/bio/PLANO_MODULO_BIO.md.
		registry.MustRegister(bio.New())
		// calendar: agenda de conteudo por cliente (eventos + notas por mes).
		// Painel em /v1/calendar (gating abaixo). Plano: docs/CALENDARIO_PLAN.md.
		// WithTasksService injeta o modulo tasks como provider LAZY (integracao C10:
		// createTask/vincular/desvincular + taskId no EventView). WithPublisher injeta o
		// realtimeService como transporte do canal calendar:account:{id} (contrato C11:
		// o Service publica create/update/delete evento, notas, day media, config e plano).
		financeModule := finance.New(omnichannelSecretBox).WithAssistantResolver(financeCredentialResolver(automationModule)).WithOriginalFiles(financeOriginalFiles(storageModule, cfg))
		accountingCatalog := core.NewModuleAccess(pool)
		accountingChecker := auth.NewPostgresAccountMemberChecker(pool)
		accountingModule := accounting.New(accountingPolicy{checker: accountingChecker, catalog: accountingCatalog}).WithPersonalReader(accountingPersonalReader{module: financeModule, catalog: accountingCatalog, checker: accountingChecker}).WithArtifacts(accountingStorage{module: storageModule}).WithArtifactReader(accountingStorage{module: storageModule}).WithKnowledgePorts(accountingKnowledgePorts(privateOriginals{storage: storageModule, dir: cfg.PrivateFilesDir})).WithObligationFinance(accountingObligationFinance{module: financeModule, authorize: plusAuthorizer(accountingChecker, accountingCatalog)})
		publicSearch, publicValidation := publicKnowledgePorts(pool)
		financeModule.WithPlusPorts(finance.PlusPorts{PublicKnowledge: publicSearch, ValidatePublicEvidence: publicValidation, Authorize: plusAuthorizer(accountingChecker, accountingCatalog), Accounting: accountingPlusPort(accountingModule), Knowledge: accountingKnowledgePlusPort(accountingModule), ValidateEvidence: accountingEvidenceValidator(accountingModule)})
		var contentOperationsModule *contentoperations.Module
		calendarModule = calendar.New(
			calendarMediaStorage,
			calendar.WithFinancePlus(calendarPlusPorts(financeModule)),
			calendar.WithFinanceTranscriptionAuthorization(func(ctx context.Context, account string, p auth.Principal) error {
				if err := plusAuthorizer(accountingChecker, accountingCatalog)(ctx, finance.PlusScope{AccountID: account, ActorID: p.UserID}, "finance.sheets.view"); err != nil {
					return calendar.ErrAssistantNoCapability
				}
				return nil
			}),
			calendar.WithFinanceAssistant(financeRuntimeProvider(financeModule), func(ctx context.Context, account string, p auth.Principal, sheet, month string) (any, error) {
				if financeModule.Assistant() == nil {
					return nil, calendar.ErrAssistantRuntimeUnavailable
				}
				value, err := financeModule.Assistant().Context(ctx, account, p, sheet, month)
				if errors.Is(err, finance.ErrSheetNotFound) || errors.Is(err, finance.ErrFiscalNotFound) {
					return nil, calendar.ErrNotFound
				}
				return value, err
			}),
			calendar.WithTasksService(func() *tasks.Service { return tasksModule.Service() }),
			calendar.WithPublisher(realtimeService),
			calendar.WithContentOperationsBrief(func(ctx context.Context, accountID string, principal auth.Principal, clientIDs []string) (any, error) {
				if contentOperationsModule == nil || contentOperationsModule.Service() == nil {
					return nil, contentoperations.ErrNotReady
				}
				brief, err := contentOperationsModule.Service().Brief(ctx, principal, accountID)
				if err != nil {
					return nil, err
				}
				return contentoperations.PrepareCrowBrief(contentoperations.FilterBrief(brief, clientIDs)), nil
			}),
			calendar.WithAssistantRuntimeProvider(func(ctx context.Context, accountID string) (calendar.AssistantRuntime, error) {
				service := automationModule.Service()
				if service == nil {
					return calendar.AssistantRuntime{}, calendar.ErrAssistantRuntimeUnavailable
				}
				runtime, runtimeErr := service.OmniChatRuntime(ctx, accountID)
				if runtimeErr != nil {
					switch {
					case errors.Is(runtimeErr, automation.ErrOmniChatDisabled):
						return calendar.AssistantRuntime{}, calendar.ErrAssistantDisabled
					case errors.Is(runtimeErr, automation.ErrOmniChatCredentialUnavailable):
						return calendar.AssistantRuntime{}, calendar.ErrAssistantCredentialUnavailable
					case errors.Is(runtimeErr, automation.ErrOmniChatInvalidConfig):
						return calendar.AssistantRuntime{}, calendar.ErrAssistantRuntimeUnavailable
					default:
						return calendar.AssistantRuntime{}, runtimeErr
					}
				}
				return calendar.AssistantRuntime{
					Enabled: runtime.Enabled, SystemPrompt: runtime.SystemPrompt,
					Provider: runtime.Provider, Model: runtime.Model, APIKey: runtime.APIKey,
					Temperature: runtime.Temperature, HistoryWindow: runtime.HistoryWindow,
					SurfaceModules: runtime.SurfaceModules,
				}, nil
			}),
			calendar.WithAssistantExecutionCapabilityProvider(func(
				ctx context.Context,
				tx pgx.Tx,
				accountID, surface, module string,
			) (string, error) {
				service := automationModule.Service()
				if service == nil {
					return "off", calendar.ErrAssistantRuntimeUnavailable
				}
				return service.OmniChatSurfaceModuleModeTx(ctx, tx, accountID, surface, module)
			}),
			calendar.WithMetaAssistantContextProvider(func(ctx context.Context, req calendar.MetaAssistantContextRequest) (calendar.MetaAssistantContextResult, error) {
				service := metaAdsModule.Service()
				if service == nil {
					return calendar.MetaAssistantContextResult{}, calendar.ErrAssistantRuntimeUnavailable
				}
				bundle, err := service.AssistantContextBundleForScope(ctx, metaads.AssistantContextRequest{
					AccountID: req.AccountID, ClientAccountID: req.ClientAccountID,
					VisibleClientIDs: req.VisibleClientIDs, IsAgency: req.IsAgency,
				})
				if err != nil {
					return calendar.MetaAssistantContextResult{}, err
				}
				resources := make([]calendar.AssistantResource, 0, len(bundle.Resources))
				for _, resource := range bundle.Resources {
					resources = append(resources, calendar.AssistantResource{
						ID: resource.ID, Kind: resource.Kind, Title: resource.Title,
						Subtitle: resource.Subtitle, Status: resource.Status,
						ImageURL: resource.ImageURL, Permalink: resource.Permalink,
						Metadata: resource.Metadata,
					})
				}
				actionAdAccounts := make([]calendar.MetaAssistantActionAdAccount, 0, len(bundle.Context.AdAccounts))
				for _, account := range bundle.Context.AdAccounts {
					clientAccountID := ""
					if account.ClientAccountID != nil {
						clientAccountID = *account.ClientAccountID
					}
					actionAdAccounts = append(actionAdAccounts, calendar.MetaAssistantActionAdAccount{
						ID: account.ID, Name: account.Name, Currency: account.Currency,
						ClientAccountID: clientAccountID,
					})
				}
				actionCampaigns := make([]calendar.MetaAssistantActionCampaign, 0, len(bundle.Context.Campaigns))
				for _, campaign := range bundle.Context.Campaigns {
					actionCampaigns = append(actionCampaigns, calendar.MetaAssistantActionCampaign{
						ID: campaign.ID, AdAccountID: campaign.AdAccountID, Name: campaign.Name,
						DailyBudget: campaign.DailyBudget, LifetimeBudget: campaign.LifetimeBudget,
					})
				}
				actionInstagramPosts := make([]calendar.MetaAssistantActionInstagramPost, 0, len(bundle.Context.Instagram.Posts))
				for _, post := range bundle.Context.Instagram.Posts {
					clientAccountID := ""
					if post.ClientAccountID != nil {
						clientAccountID = *post.ClientAccountID
					}
					actionInstagramPosts = append(actionInstagramPosts, calendar.MetaAssistantActionInstagramPost{
						ID: post.ID, Title: post.Caption, IGUserID: post.IGUserID,
						PageID: post.PageID, ClientAccountID: clientAccountID,
					})
				}
				return calendar.MetaAssistantContextResult{
					Context: bundle.Context, Resources: resources,
					ActionAdAccounts: actionAdAccounts, ActionCampaigns: actionCampaigns,
					ActionInstagramPosts: actionInstagramPosts,
				}, nil
			}),
			calendar.WithMetaAssistantActionProvider(
				metaAssistantActionProvider(func() *metaads.Service { return metaAdsModule.Service() }),
				metaAssistantActionStatusProvider(func() *metaads.Service { return metaAdsModule.Service() }),
			),
			calendar.WithMetaAssistantActionLifecycle(
				metaAssistantActionBindProvider(func() *metaads.Service { return metaAdsModule.Service() }),
				metaAssistantActionConfirmProvider(func() *metaads.Service { return metaAdsModule.Service() }),
				metaAssistantActionCancelProvider(func() *metaads.Service { return metaAdsModule.Service() }),
				metaAssistantConversationCancelProvider(func() *metaads.Service { return metaAdsModule.Service() }),
			),
			calendar.WithAssistantModuleAvailability(func(ctx context.Context, accountID, moduleID string) (bool, error) {
				// Core e obrigatorio e nao depende de linha em core.account_modules.
				// A capability users continua limitada pela RBAC efetiva abaixo.
				if moduleID == "core" {
					return true, nil
				}
				if modulesGuard == nil {
					return false, nil
				}
				return modulesGuard.IsEnabled(ctx, accountID, moduleID)
			}),
		)
		metaAdsModule.WithAssistantActionSourceValidator(func(
			ctx context.Context, accountID, conversationID, messageID, proposalID string,
		) error {
			service := calendarModule.Service()
			if service == nil {
				return calendar.ErrNotFound
			}
			return service.ValidateMetaAssistantActionSource(
				ctx, accountID, conversationID, messageID, proposalID,
			)
		})
		registry.MustRegister(calendarModule)
		// Operacao de conteudo calcula alertas diretamente de Tasks + Calendario.
		// O Crow apenas recebe o Brief pronto em modo leitura; ele nao participa dos disparos.
		contentOperationsModule = contentoperations.New(
			func(ctx context.Context, accountID string) (contentoperations.Scope, error) {
				service := calendarModule.Service()
				if service == nil {
					return contentoperations.Scope{}, contentoperations.ErrNotReady
				}
				scope, err := service.GetCalendarScope(ctx, accountID)
				if err != nil {
					return contentoperations.Scope{}, err
				}
				clients := make([]contentoperations.ScopeClient, 0, len(scope.Clients))
				for _, client := range scope.Clients {
					clients = append(clients, contentoperations.ScopeClient{ID: client.ID, Name: client.Name})
				}
				return contentoperations.Scope{StorageAccountID: scope.StorageAccountID, LockedClientID: scope.LockedClientID, Clients: clients}, nil
			},
			func(ctx context.Context, principal auth.Principal, accountID string) (contentoperations.Access, error) {
				service := tasksModule.Service()
				if service == nil {
					return contentoperations.Access{}, contentoperations.ErrNotReady
				}
				access, err := service.ResolveAccessContext(ctx, principal, accountID)
				if err != nil {
					return contentoperations.Access{}, err
				}
				ownerBypass := principal.Role == auth.RolePlatformAdmin || principal.Role == auth.RoleOwner
				return contentoperations.Access{Allowed: ownerBypass || (access.Has(tasks.PermTasksView) && access.Has(contentoperations.PermissionCalendarView))}, nil
			},
		)
		registry.MustRegister(contentOperationsModule)
		// WAVE 5 (E2/E3): handler de sync INVERTIDO — quando uma task muda, o calendar mantem
		// o evento-espelho. Provider LAZY (resolve o Service so no 1o uso, imune a ordem de
		// Build). Registrado agora que o calendarModule existe.
		syncRegistry.Register(calendar.NewTaskSyncHandler(func() *calendar.Service { return calendarModule.Service() }))
		// cardapio: cardapios online servidos pelo front estatico no host do
		// cliente. Painel em /v1/cardapio (gating abaixo); rotas publicas
		// /v1/public/* fora do gate. Plano: docs/cardapio/PLANO_MODULO_CARDAPIO.md.
		registry.MustRegister(cardapio.New())
		// finance: planilhas financeiras mensais por cliente (substitui o mock BFF
		// Nitro — ADR 0002). Painel em /v1/finance (gating abaixo).
		// Plano: docs/finance/PLANO_MODULO_FINANCE.md.
		registry.MustRegister(financeModule)
		registry.MustRegister(accountingModule)
		// tools: encurtador de link + gerador de QR Code (reconstroi os mocks do
		// projeto antigo como back real). Painel em /v1/tools (gating abaixo);
		// redirects publicos /s/{slug} e /q/{slug} fora do gate.
		// Plano: docs/tools/PLANO_MODULO_TOOLS.md.
		// realtimeService transporta scripts:account:{id} e as travas por célula (presença).
		registry.MustRegister(tools.New(tools.WithScriptPublisher(realtimeService), tools.WithScriptLocks(realtimeService)))
		// Customer Data e a fonte deterministica de subjects, relacionamentos,
		// identidades, consentimentos, interacoes offline e segmentos. Customer
		// Intelligence consome apenas suas fachadas e mantem fatos derivados,
		// fontes, prompts por processo, runs e recomendacoes em schema proprio.
		customerDataModule := customerdata.New()
		registry.MustRegister(customerDataModule)
		intelligenceScope := customerIntelligenceScopeAdapter{pool: pool}
		intelligenceRelationshipScope := customerIntelligenceRelationshipScopeAdapter{
			service: func() *customerdata.Service { return customerDataModule.Service() },
		}
		var customerIntelligenceModule *customerintelligence.Module
		customerIntelligenceBridge := omnichannelCustomerIntelligenceAdapter{
			customerData: func() *customerdata.Service { return customerDataModule.Service() },
			runtime: func() customerintelligence.Runtime {
				if customerIntelligenceModule == nil {
					return nil
				}
				return customerIntelligenceModule.Runtime()
			},
		}
		customerDataIngestBridge := omnichannelCustomerDataIngestAdapter{
			source: postgresOmnichannelCustomerDataSourceReader{pool: pool},
			customerData: func() customerDataRelationshipResolver {
				return customerDataModule.Service()
			},
			customerIntelligence: func() customerIntelligenceSourceEventTrigger {
				if customerIntelligenceModule == nil {
					return nil
				}
				return customerIntelligenceModule.Service()
			},
		}
		// omnichannel: atendimento WhatsApp (inbox + setores/filas + triagem IA),
		// schema messaging.*. Painel em /v1/omnichannel (gating abaixo); webhook inbound
		// publico /v1/webhooks/omnichannel/* FORA do gate. Plano: docs/omnichannel/PLANO_ATENDIMENTO.md.
		//
		// F3.5 (fail-fast): OMNI_SECRETS_KEY e OBRIGATORIA — a F4 e a 1a consumidora real
		// de credenciais cifradas. Sem a chave a api NAO sobe (erro nomeia a env). O Box e
		// injetado no modulo (WithSecretBox). WithPublisher liga o canal realtime da F5:
		// o realtimeService e o transporte de omnichannel:account:{id} (spec F5 — o webhook
		// inbound publica message.created; F6/F7 publicam message.updated/conversation.updated).
		omnichannelModule = omnichannel.New(
			omnichannel.WithSecretBox(omnichannelSecretBox),
			omnichannel.WithPublisher(realtimeService),
			omnichannel.WithCustomerIntelligence(customerIntelligenceBridge),
			omnichannel.WithCustomerDataIngest(customerDataIngestBridge),
			omnichannel.WithAutomationClientCatalog(omnichannelClientCatalogAdapter{service: tenantService}),
			omnichannel.WithAutomationBusinessContext(omnichannelCalendarContextAdapter{
				service: func() *calendar.Service { return calendarModule.Service() },
			}),
		)
		registry.MustRegister(omnichannelModule)
		// Realtime do inbox entregue por usuario (docs/omnichannel/REALTIME_POR_USUARIO.md).
		// OMNICHANNEL_REALTIME_MODE=invalidate volta ao sinal opaco (chave de emergencia).
		if !strings.EqualFold(strings.TrimSpace(os.Getenv("OMNICHANNEL_REALTIME_MODE")), "invalidate") {
			realtimeService.SetOmnichannelProjector(omnichannelRealtimeProjector{
				service: func() *omnichannel.Service { return omnichannelModule.Service() },
			}, logger)
		}
		// Saude do modulo para a observabilidade: realtime, IA, WhatsApp e trafego (60 s).
		omnichannelHealth := &omnichannelHealthCollector{
			pool:     pool,
			logger:   logger,
			realtime: realtimeService.OmnichannelRealtimeStats,
			service:  func() *omnichannel.Service { return omnichannelModule.Service() },
		}
		bg.Go(ctx, "omnichannel_health_collector", omnichannelHealth.run)
		customerIntelligenceModule = customerintelligence.New(
			customerintelligence.WithSecretBox(omnichannelSecretBox),
			customerintelligence.WithModuleClientScopeAuthorizer(intelligenceScope),
			customerintelligence.WithModuleRelationshipScopeAuthorizer(intelligenceRelationshipScope),
			customerintelligence.WithModulePortfolioScopeAuthorizer(intelligenceScope),
			customerintelligence.WithModuleSourceAdapter(
				"manual.offline",
				customerDataOfflineSourceAdapter{
					service: func() *customerdata.Service { return customerDataModule.Service() },
				},
			),
			customerintelligence.WithModuleSourceAdapter(
				"omnichannel",
				omnichannelSourceAdapter{
					customerData: func() *customerdata.Service { return customerDataModule.Service() },
					omnichannel:  func() *omnichannel.Service { return omnichannelModule.Service() },
				},
			),
			customerintelligence.WithModuleSourceAdapter(
				"calendar.client_profile",
				calendarClientProfileSourceAdapter{
					calendar: func() calendarBusinessContextReader {
						return calendarModule.Service()
					},
				},
			),
			customerintelligence.WithModuleSourceAdapter(
				"erp",
				erpSourceAdapter{
					customerData: func() customerDataSourceEvidenceReader {
						return customerDataModule.Service()
					},
					erp: func() erpCustomerEvidenceReader { return erpService },
				},
			),
			customerintelligence.WithModuleSourceAdapter(
				"site",
				siteSourceAdapter{
					customerData: func() customerDataSourceEvidenceReader {
						return customerDataModule.Service()
					},
					site: func() siteCustomerEvidenceReader { return siteService },
				},
			),
			customerintelligence.WithModuleSourceAdapter(
				"bi.perola",
				biPerolaSourceAdapter{
					bi: func() biCustomerIntelligenceHealthReader { return biService },
				},
			),
		)
		registry.MustRegister(customerIntelligenceModule)
		// social_publishing: agendamento e analytics de publicacoes organicas.
		// O piloto e isolado do Calendar/Crow Assistant; a credencial Instagram usa
		// o mesmo secretbox canonico da plataforma e nunca retorna ao frontend.
		registry.MustRegister(socialpublishing.New(
			socialpublishing.WithSecretBox(omnichannelSecretBox),
		))

		catalogRepo := modules.NewPostgresCatalogRepository(pool)
		if err := registry.SyncCatalog(ctx, catalogRepo); err != nil {
			return nil, err
		}

		// AccountModulesGuard ativo (C20): instancia unica, passada aos modulos
		// via Dependencies e aplicada no Chain via RequireModuleByPath. O core
		// e excecao (e o ponto de descoberta dos modulos habilitados).
		modulesGuard = httpapi.NewAccountModulesGuard(pool)

		// platform_admin gerencia TODAS as accounts e nao esta vinculado aos
		// modulos de uma account especifica — nunca e barrado pelo gating. O guard
		// roda no Chain (antes do RequireAuth por rota), entao o principal ainda
		// nao esta no contexto; autenticamos o token aqui so para checar o papel.
		modulesGuard.SetBypass(func(r *http.Request) bool {
			principal, err := authService.Authenticate(r.Context(), r.Header.Get("Authorization"))
			return err == nil && principal.Role == auth.RolePlatformAdmin
		})

		// Habilita RequireAuthWithAccount: valida membership do user na account
		// informada em X-Account-Id contra core.account_users.
		authMiddleware.SetAccountChecker(auth.NewPostgresAccountMemberChecker(pool))

		moduleHandles, err := registry.Build(modules.Dependencies{
			Pool:           pool,
			Logger:         logger,
			Bus:            bus,
			AuthMiddleware: authMiddleware,
			ModulesGuard:   modulesGuard,
			PasswordHasher: hasher,
			PrincipalCache: principalCache,
		})
		if err != nil {
			return nil, err
		}

		// Invalidacao reativa: ao habilitar/desabilitar modulos de uma account,
		// descarta o cache do guard na hora (403 module_disabled sem esperar o
		// TTL de 60s). AdminService publica este evento apos PUT .../modules.
		bus.Subscribe("account.modules.changed", func(_ context.Context, e events.Event) error {
			if e.AccountID != "" {
				modulesGuard.Invalidate(e.AccountID)
			}
			return nil
		})

		for _, h := range moduleHandles {
			bg.AddCloser("module_"+h.ID(), h.Close)
			h.RegisterRoutes(mux)
			h.RegisterEventHandlers(bus)
		}
		// Curadoria do acervo público do chat (somente platform_admin; CT-15 fase C).
		knowledge.RegisterPublicCurationRoutes(mux, knowledge.NewService(knowledge.NewStore(pool), knowledge.Ports{ExtractPublicPDF: finance.ExtractPublicPDF}), authMiddleware)
	}
	if omnichannelModule != nil {
		bg.Go(ctx, "transcriptions_analysis_worker", transcriptionsAnalysisWorker.Run)
	}

	middlewares := []httpapi.Middleware{
		// SecurityHeaders mais externo: headers de seguranca em TODA resposta,
		// inclusive erros/preflight. HSTS so em producao (HTTPS).
		httpapi.SecurityHeaders(strings.EqualFold(cfg.Env, "production")),
		httpapi.CORS(cfg.CORSAllowedOrigins),
		httpapi.RequestID,
		// Observabilidade logo apos o RequestID (le o correlation ID) e antes do
		// RateLimit: mede tambem 429, e auth/Recover/WriteError enriquecem o estado.
		obs.Middleware(mux),
		// RateLimit antes do Logging para que requisicoes bloqueadas tambem apareçam nos logs
		// com status 429. Identidade preferida = principal.UserID (via callback que evita import
		// cycle com o pacote auth); fallback para IP.
		httpapi.RateLimit(httpapi.RateLimitOptions{
			Limit:  cfg.HTTPRateLimitRequests,
			Window: cfg.HTTPRateLimitWindow,
			// Identidade = usuario do token com assinatura valida (sem banco); sem token valido
			// cai para o IP de origem confiavel (TRUSTED_PROXIES). Ver httpapi/rate_limit.go (A-01).
			Resolver: func(r *http.Request) string {
				userID, _ := authService.RateLimitIdentity(r)
				return userID
			},
			// Cota por tenant: tenant do TOKEN validado (nunca de X-Account-Id), logo requisicao
			// anonima nao consome a cota de nenhum tenant.
			AccountResolver: func(r *http.Request) string {
				_, tenantID := authService.RateLimitIdentity(r)
				return tenantID
			},
		}),
		httpapi.Logging(logger),
		httpapi.Recover(logger),
		// Gzip mais interno (depois do Logging para o status logado ser o real):
		// comprime o corpo das respostas; pula WebSocket/uploads/respostas vazias.
		httpapi.Gzip(),
	}

	// Gating multi-tenant (C20): aplicado por ultimo (mais interno) para que o
	// Logging capture o 403 module_disabled e o Recover proteja de panics. So
	// ativo quando CoreV2 esta ligado (guard instanciado no bloco acima).
	if modulesGuard != nil {
		middlewares = append(middlewares, modulesGuard.RequireModuleByPath(moduleGatingRules()))
	}

	return httpapi.Chain(mux, middlewares...), nil
}

// moduleGatingRules mapeia prefixos de path para o modulo satelite que os
// protege (gate-list do RequireModuleByPath). Espelha o MODULE_PATH_GUARDS do
// front (web/app/middleware/module-enabled.global.ts). Rotas nao listadas
// (auth, me, admin, users, notifications, access, tenants, webhooks, realtime,
// bi, roadmap, uploads, healthz) NAO sao gateadas.
func moduleGatingRules() []httpapi.ModulePathRule {
	return []httpapi.ModulePathRule{
		// queue (modulo central — sempre habilitado na seed 0124)
		{Prefix: "/v1/operations", ModuleID: "queue"},
		{Prefix: "/v1/alerts", ModuleID: "queue"},
		{Prefix: "/v1/reports", ModuleID: "queue"},
		{Prefix: "/v1/analytics", ModuleID: "queue"},
		{Prefix: "/v1/performance-feedback", ModuleID: "queue"},
		{Prefix: "/v1/feedback", ModuleID: "queue"},
		{Prefix: "/v1/consultants", ModuleID: "queue"},
		{Prefix: "/v1/settings", ModuleID: "queue"},
		{Prefix: "/v1/stores", ModuleID: "queue"},
		// crm
		{Prefix: "/v1/erp", ModuleID: "crm"},
		{Prefix: "/v1/catalog", ModuleID: "crm"},
		// tasks
		{Prefix: "/v1/tasks", ModuleID: "tasks"},
		{Prefix: "/v1/task-boards", ModuleID: "tasks"},
		// automation (painel WhatsApp/IA). platform_admin tem bypass; contas sem o
		// modulo habilitado levam 403 module_disabled.
		{Prefix: "/v1/automation", ModuleID: "automation"},
		// meta_ads (painel Meta/Facebook Ads). Mesmo padrao: bypass admin; contas
		// sem o modulo habilitado levam 403 module_disabled.
		{Prefix: "/v1/meta-ads", ModuleID: "meta_ads"},
		// social_publishing (agendamento organico). A integracao futura com o
		// Calendar nao passa por este prefixo enquanto o piloto estiver isolado.
		{Prefix: "/v1/social-publishing", ModuleID: "social_publishing"},
		// bio (paginas de link-in-bio). Rota publica /v1/public/bio fica fora.
		{Prefix: "/v1/bio", ModuleID: "bio"},
		// calendar (agenda de conteudo). platform_admin tem bypass; contas sem o
		// modulo habilitado levam 403 module_disabled.
		{Prefix: "/v1/calendar", ModuleID: "calendar"},
		{Prefix: "/v1/content-operations", ModuleID: "content_operations"},
		// cardapio (cardapio online). Rotas publicas /v1/public/* ficam fora.
		{Prefix: "/v1/cardapio", ModuleID: "cardapio"},
		// finance (planilhas financeiras). platform_admin tem bypass; contas sem o
		// modulo habilitado levam 403 module_disabled.
		{Prefix: "/v1/finance", ModuleID: "finance"},
		{Prefix: "/v1/accounting", ModuleID: "accounting"},
		// tools (encurtador + QR). So o painel /v1/tools e gateado; os redirects
		// publicos /s/{slug} e /q/{slug} NAO estao aqui (sao abertos).
		{Prefix: "/v1/tools", ModuleID: "tools"},
		// Customer Data e Intelligence possuem gates independentes: o perfil
		// deterministico continua operacional sem IA, enquanto a Inteligencia
		// depende do modulo de dados no catalogo e no AdminService.
		{Prefix: "/v1/customer-data", ModuleID: "customer_data"},
		{Prefix: "/v1/customer-intelligence", ModuleID: "customer_intelligence"},
		// omnichannel (atendimento WhatsApp). platform_admin tem bypass; contas sem o
		// modulo habilitado levam 403 module_disabled. So o painel /v1/omnichannel e
		// gateado: o webhook inbound (/v1/webhooks/*, F4) e o runtime NAO entram aqui —
		// mesmo precedente de /v1/public/* e /s/{slug}.
		{Prefix: "/v1/omnichannel", ModuleID: "omnichannel"},
	}
}

func nextERPScheduledRun(now time.Time, interval time.Duration, hourUTC int) time.Time {
	nowUTC := now.UTC()
	if interval > 0 && interval < 24*time.Hour {
		return nowUTC.Add(interval)
	}
	if hourUTC < 0 || hourUTC > 23 {
		hourUTC = 4
	}
	next := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), hourUTC, 0, 0, 0, time.UTC)
	if !next.After(nowUTC) {
		next = next.Add(24 * time.Hour)
	}
	return next
}

func missedERPScheduledRun(now time.Time, interval time.Duration, hourUTC int) (time.Time, bool) {
	nowUTC := now.UTC()
	if interval > 0 && interval < 24*time.Hour {
		return time.Time{}, false
	}
	if hourUTC < 0 || hourUTC > 23 {
		hourUTC = 4
	}
	scheduledToday := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), hourUTC, 0, 0, 0, time.UTC)
	if scheduledToday.After(nowUTC) {
		return time.Time{}, false
	}
	return scheduledToday, true
}

func runERPAutomaticSync(ctx context.Context, logger *slog.Logger, erpService *erp.Service, dryRun bool, scheduledFor time.Time, runKind string) {
	startedAt := time.Now().UTC()
	results, err := erpService.IngestAllStores(ctx, erp.IngestInput{
		DryRun:      dryRun,
		TriggeredBy: erp.SyncTriggeredByCron,
	})
	if err != nil {
		logger.Warn("erp_automatic_sync_failed",
			"scheduled_for", scheduledFor,
			"run_kind", runKind,
			"error", err,
		)
		return
	}

	storeCount, runCount, filesImported, fileFailures, rowsImported := summarizeERPAutomaticResults(results)
	logger.Info("erp_automatic_sync_completed",
		"scheduled_for", scheduledFor,
		"run_kind", runKind,
		"duration", time.Since(startedAt).String(),
		"stores", storeCount,
		"runs", runCount,
		"files_imported", filesImported,
		"file_failures", fileFailures,
		"rows_imported", rowsImported,
	)
}

func summarizeERPAutomaticResults(results []erp.IngestResult) (storeCount int, runCount int, filesImported int, fileFailures int, rowsImported int) {
	storeCount = len(results)
	for _, result := range results {
		runCount += len(result.RunIDs)
		filesImported += result.FilesImported
		fileFailures += len(result.FilesFailed)
		rowsImported += result.RowsImported
	}
	return storeCount, runCount, filesImported, fileFailures, rowsImported
}
