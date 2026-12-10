# ERD

## Visao atual do banco

### Escopo de clientes dos boards de Tasks (migration 0295)

- `tasks.boards.client_scope_mode`: `all`, `active` ou `selected`; default `active` para preservar
  o comportamento seguro dos boards existentes.
- `tasks.boards.client_scope_ids`: array UUID autoritativo quando o modo e `selected`; vazio nos
  demais modos e indexado por GIN.
- A listagem do board cruza `tasks.tasks.client_account_id` com `core.accounts`. Tasks sem cliente
  continuam visiveis em `all`/`active`; `selected` e estrito. O escopo nao substitui as regras
  multi-tenant/RBAC do modulo.

### Paginas-filtro e ultima pagina de Tasks (migration 0296)

- `tasks.boards.task_source_mode`: `own`, `all` ou `selected`; default `own` mantem pagina nova sem
  tasks herdadas.
- `tasks.boards.task_source_board_ids`: UUIDs de paginas de origem da mesma conta para o modo
  `selected`, com indice GIN. A consulta inclui as tasks proprias e as origens sem duplicar registros.
- `tasks.user_preferences`: uma linha por `account_id + user_id`, com `last_board_id` tenant-safe e
  FK composta para `tasks.boards(id, account_id)`.

### Storage compartilhado (migrations 0268-0272)

- `storage.provider_state`: vinculo singleton do adapter `cloudflare_r2` ao account ID e bucket
  dedicado validados na primeira conexao. Troca silenciosa de bucket e proibida.
- `storage.monthly_usage`: ledger global mensal de operacoes Classe A/B mediadas pelo Omni e bytes
  enviados. A reserva ocorre antes da chamada externa e permanece consumida mesmo se ela falhar.
- `storage.settings`: singleton dos limites globais editaveis por `platform_admin`, seletor
  `uploads_enabled` para novos uploads R2/local e `billing_cycle_day` (1..28) alinhado ao inicio do
  periodo exibido pela Cloudflare, com tetos
  absolutos dentro da franquia gratuita, limites independentes para imagem/video/audio/documento
  e auditoria da ultima alteracao. `max_object_bytes` acompanha o maior teto especifico para o
  limite tecnico do multipart HTTP.
- `storage.objects`: metadados tenant-scoped dos objetos privados, com chave R2 unica, origem,
  idempotencia por `account_id + source_module`, tamanho/MIME, ator e lifecycle
  `pending|available|failed|deleted`. Objetos pending contam na reserva global de bytes.
- `storage.multipart_uploads` e `storage.multipart_parts`: sessao R2 e ETags autoritativos de cada
  parte, usados pelo worker Go para continuar sem repetir partes confirmadas.
- `storage.multipart_deliveries`: fila duravel tenant-scoped do staging para o R2, com estado,
  tentativas e proxima execucao. O path aponta para o volume privado `UPLOADS_DIR`; o original so
  e removido depois da confirmacao integral do provider.
- O PostgreSQL nao guarda binarios. O bucket R2 Standard e privado e as credenciais ficam somente
  no ambiente da API.

```mermaid
erDiagram
    USERS {
        uuid id PK
        text email
        text display_name
        text password_hash
        boolean must_change_password
      text employee_code
      text job_title
        text avatar_path
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
    }

    USER_INVITATIONS {
        uuid id PK
        uuid user_id FK
        text email
        uuid invited_by_user_id FK
        text token_hash
        text status
        timestamptz expires_at
        timestamptz accepted_at
        timestamptz revoked_at
        timestamptz created_at
        timestamptz updated_at
    }

    TENANTS {
        uuid id PK
        text slug
        text name
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
    }

    STORES {
        uuid id PK
        uuid tenant_id FK
        text code
        text name
        text city
        boolean is_active
        text default_template_id
        numeric monthly_goal
        numeric weekly_goal
        numeric avg_ticket_goal
        numeric conversion_goal
        numeric pa_goal
        timestamptz created_at
        timestamptz updated_at
    }

    USER_PLATFORM_ROLES {
        uuid user_id PK,FK
        text role
        timestamptz created_at
    }

    USER_TENANT_ROLES {
        uuid id PK
        uuid user_id FK
        uuid tenant_id FK
        text role
        timestamptz created_at
    }

    USER_STORE_ROLES {
        uuid id PK
        uuid user_id FK
        uuid store_id FK
        text role
        timestamptz created_at
    }

    ACCESS_PERMISSIONS {
      text key PK
      text scope
      text description
      timestamptz created_at
    }

    ACCESS_ROLE_PERMISSIONS {
      text role PK
      text permission_key PK,FK
      timestamptz created_at
    }

    USER_ACCESS_OVERRIDES {
      uuid id PK
      uuid user_id FK
      text permission_key FK
      text effect
      uuid tenant_id FK
      uuid store_id FK
      uuid created_by_user_id FK
      text note
      boolean is_active
      timestamptz created_at
      timestamptz updated_at
    }

    STORE_TERMINALS {
      uuid id PK
      uuid tenant_id FK
      uuid store_id FK
      uuid user_id FK
      text code
      text device_label
      text device_slug
      text access_mode
      boolean is_active
      timestamptz last_seen_at
      timestamptz created_at
      timestamptz updated_at
    }

    CONSULTANTS {
        uuid id PK
        uuid tenant_id FK
        uuid store_id FK
        uuid user_id FK
        text name
        text role_label
        text initials
        text color
        numeric monthly_goal
        numeric commission_rate
        numeric conversion_goal
        numeric avg_ticket_goal
        numeric pa_goal
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
    }

    CONSULTANT_ERP_LINKS {
        uuid id PK
        uuid tenant_id FK
        uuid store_id FK
        uuid consultant_id FK
        text erp_store_code
        text erp_employee_id
        text erp_employee_name
        text note
        boolean is_active
        uuid created_by_user_id FK
        uuid updated_by_user_id FK
        timestamptz created_at
        timestamptz updated_at
    }

    STORE_OPERATION_SETTINGS {
        uuid store_id PK,FK
        text selected_operation_template_id
        integer max_concurrent_services
        integer timing_fast_close_minutes
        integer timing_long_service_minutes
        numeric timing_low_sale_amount
        boolean test_mode_enabled
        boolean auto_fill_finish_modal
        numeric alert_min_conversion_rate
        numeric alert_max_queue_jump_rate
        numeric alert_min_pa_score
        numeric alert_min_ticket_average
        text title
        text product_seen_label
        text product_seen_placeholder
        text product_closed_label
        text product_closed_placeholder
        text notes_label
        text notes_placeholder
        text queue_jump_reason_label
        text queue_jump_reason_placeholder
        text loss_reason_label
        text loss_reason_placeholder
        text customer_section_label
        boolean show_customer_name_field
        boolean show_customer_phone_field
        boolean show_email_field
        boolean show_profession_field
        boolean show_notes_field
        boolean show_product_seen_field
        boolean show_product_closed_field
        boolean show_visit_reason_field
        boolean show_customer_source_field
        boolean show_queue_jump_reason_field
        boolean show_loss_reason_field
        text visit_reason_selection_mode
        text visit_reason_detail_mode
        text loss_reason_selection_mode
        text loss_reason_detail_mode
        text customer_source_selection_mode
        text customer_source_detail_mode
        boolean require_customer_name_field
        boolean require_customer_phone_field
        boolean require_email_field
        boolean require_profession_field
        boolean require_notes_field
        boolean require_product
        boolean require_product_seen_field
        boolean require_product_closed_field
        boolean require_visit_reason
        boolean require_customer_source
        boolean require_customer_name_phone
        boolean require_queue_jump_reason_field
        boolean require_loss_reason_field
        timestamptz created_at
        timestamptz updated_at
    }

    STORE_SETTING_OPTIONS {
        uuid store_id PK,FK
        text kind PK
        text option_id PK
        text label
        integer sort_order
        timestamptz created_at
        timestamptz updated_at
    }

    STORE_CATALOG_PRODUCTS {
        uuid store_id PK,FK
        text product_id PK
        text name
        text code
        text category
        numeric base_price
        integer sort_order
        timestamptz created_at
        timestamptz updated_at
    }

    OPERATION_QUEUE_ENTRIES {
        uuid store_id PK,FK
        uuid consultant_id PK,FK
        integer sort_order
        bigint queue_joined_at
        timestamptz created_at
    }

    OPERATION_ACTIVE_SERVICES {
        uuid store_id PK,FK
        uuid consultant_id PK,FK
        text service_id
        bigint service_started_at
        bigint queue_joined_at
        bigint queue_wait_ms
        integer queue_position_at_start
        text start_mode
        jsonb skipped_people_json
        timestamptz created_at
        timestamptz updated_at
    }

    OPERATION_PAUSED_CONSULTANTS {
        uuid store_id PK,FK
        uuid consultant_id PK,FK
        text reason
        text kind
        bigint started_at
        timestamptz created_at
        timestamptz updated_at
    }

    OPERATION_CURRENT_STATUS {
        uuid store_id PK,FK
        uuid consultant_id PK,FK
        text status
        bigint started_at
        timestamptz created_at
        timestamptz updated_at
    }

    OPERATION_STATUS_SESSIONS {
        uuid id PK
        uuid store_id FK
        uuid consultant_id FK
        text status
        bigint started_at
        bigint ended_at
        bigint duration_ms
        timestamptz created_at
    }

    OPERATION_SERVICE_HISTORY {
        uuid id PK
        uuid store_id FK
        text service_id
        uuid person_id FK
        text person_name
        bigint started_at
        bigint finished_at
        bigint duration_ms
        text finish_outcome
        text start_mode
        integer queue_position_at_start
        bigint queue_wait_ms
        jsonb skipped_people_json
        integer skipped_count
        boolean is_window_service
        boolean is_gift
        text product_seen
        text product_closed
        text product_details
        jsonb products_seen_json
        jsonb products_closed_json
        boolean products_seen_none
        boolean visit_reasons_not_informed
        boolean customer_sources_not_informed
        text customer_name
        text customer_phone
        text customer_email
        boolean is_existing_customer
        jsonb visit_reasons_json
        jsonb visit_reason_details_json
        jsonb customer_sources_json
        jsonb customer_source_details_json
        jsonb loss_reasons_json
        jsonb loss_reason_details_json
        text loss_reason_id
        text loss_reason
        numeric sale_amount
        text customer_profession
        text queue_jump_reason
        text notes
        jsonb campaign_matches_json
        numeric campaign_bonus_total
        text close_reason
        text validation_status
        uuid validated_by
        bigint validated_at
        integer snooze_count
        text cancel_reason
        text validation_reason
        timestamptz created_at
    }

    USER_FEEDBACK {
        uuid id PK
        uuid tenant_id FK
        uuid store_id FK
        uuid user_id FK
        text user_name
        text kind
        text status
        text subject
        text body
        text admin_note
        timestamptz user_last_read_at
        timestamptz created_at
        timestamptz updated_at
    }

      FEEDBACK_READ_STATES {
        uuid feedback_id PK, FK
        uuid user_id PK, FK
        timestamptz last_read_at
        timestamptz created_at
        timestamptz updated_at
      }

      ERP_SYNC_RUNS {
        uuid id PK
        uuid tenant_id FK
        uuid store_id FK
        text store_code
        text store_cnpj
        text data_type
        text mode
        text source_path
        text status
        integer files_seen
        integer files_imported
        integer files_skipped
        integer rows_read
        integer raw_rows_imported
        text error_message
        timestamptz started_at
        timestamptz finished_at
        timestamptz created_at
        timestamptz updated_at
      }

      ERP_SYNC_FILES {
        uuid id PK
        uuid run_id FK
        uuid tenant_id FK
        uuid store_id FK
        text store_code
        text store_cnpj
        text data_type
        text source_name
        text source_path
        text source_kind
        date source_batch_date
        text checksum_sha256
        integer record_count
        text status
        timestamptz imported_at
        timestamptz created_at
        timestamptz updated_at
      }

      ERP_ITEM_RAW {
        uuid id PK
        uuid run_id FK
        uuid file_id FK
        uuid tenant_id FK
        uuid store_id FK
        text store_code
        text store_cnpj
        text source_file_name
        date source_batch_date
        integer source_line_number
        text sku
        text name
        text description
        text supplierreference
        text brandname
        text seasonname
        text category1
        text category2
        text category3
        text size
        text color
        text unit
        text price_raw
        bigint price_cents
        text identifier
        text created_at_raw
        text updated_at_raw
        timestamptz created_at
        timestamptz updated_at
        timestamptz created_at_imported
      }

      ERP_CUSTOMER_RAW {
        uuid id PK
        uuid run_id FK
        uuid file_id FK
        uuid tenant_id FK
        uuid store_id FK
        text source_file_name
        integer source_line_number
        text cpf
        text identifier
        text name
        text email
        text tags
        timestamptz created_at_imported
      }

      ERP_EMPLOYEE_RAW {
        uuid id PK
        uuid run_id FK
        uuid file_id FK
        uuid tenant_id FK
        uuid store_id FK
        text source_file_name
        integer source_line_number
        text original_id
        text name
        text is_active_raw
        timestamptz created_at_imported
      }

      ERP_ORDER_RAW {
        uuid id PK
        uuid run_id FK
        uuid file_id FK
        uuid tenant_id FK
        uuid store_id FK
        text source_file_name
        integer source_line_number
        text order_id
        text sku
        bigint amount_cents
        bigint total_amount_cents
        timestamptz order_date
        timestamptz created_at_imported
      }

      ERP_ORDER_CANCELED_RAW {
        uuid id PK
        uuid run_id FK
        uuid file_id FK
        uuid tenant_id FK
        uuid store_id FK
        text source_file_name
        integer source_line_number
        text order_id
        text sku
        bigint amount_cents
        bigint total_amount_cents
        timestamptz order_date
        timestamptz created_at_imported
      }

      ERP_ITEM_CURRENT {
        uuid tenant_id PK,FK
        uuid store_id PK,FK
        text sku PK
        text identifier
        text name
        text description
        text supplierreference
        text brandname
        text seasonname
        text category1
        text category2
        text category3
        text size
        text color
        text unit
        text price_raw
        bigint price_cents
        text source_file_name
        date source_batch_date
        integer source_line_number
        timestamptz source_created_at
        timestamptz source_updated_at
        uuid run_id FK
        uuid file_id FK
        timestamptz created_at
        timestamptz updated_at
      }

    ACCOUNTS {
        uuid id PK
        text slug
        text name
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
    }

    SITE_WEBHOOK_SOURCES {
        uuid id PK
        uuid account_id FK
        text slug
        text name
        text entity_type
        text secret
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
    }

    SITE_LEADS {
        uuid id PK
        uuid account_id FK
        uuid source_id FK
        text nome
        text email
        text telefone
        text status
        jsonb raw_payload
        timestamptz created_at
        timestamptz updated_at
    }

    SITE_PRODUCTS {
        uuid id PK
        uuid account_id FK
        uuid source_id FK
        text name
        text code
        numeric price
        text status
        timestamptz created_at
        timestamptz updated_at
    }

    SITE_TRACKING_EVENTS {
        uuid id PK
        uuid account_id FK
        uuid source_id FK
        text source_event_id
        text visitor_id
        text session_id
        text event_type
        text event_name
        text page_path
        text referrer
        text device_type
        integer active_seconds
        jsonb event_data
        jsonb raw_payload
        timestamptz sent_at
        timestamptz received_at
    }

    TENANTS ||--o{ STORES : owns
    USERS ||--o| USER_PLATFORM_ROLES : has
    USERS ||--o{ USER_TENANT_ROLES : has
    USERS ||--o{ USER_STORE_ROLES : has
    USERS ||--o{ USER_INVITATIONS : onboarding
    USERS ||--o{ USER_ACCESS_OVERRIDES : overrides
    TENANTS ||--o{ USER_TENANT_ROLES : scopes
    STORES ||--o{ USER_STORE_ROLES : scopes
    TENANTS ||--o{ STORE_TERMINALS : owns
    STORES ||--|| STORE_TERMINALS : device_access
    USERS ||--|| STORE_TERMINALS : terminal_login
    ACCESS_PERMISSIONS ||--o{ ACCESS_ROLE_PERMISSIONS : granted_to_role
    ACCESS_PERMISSIONS ||--o{ USER_ACCESS_OVERRIDES : overridden
    TENANTS ||--o{ CONSULTANTS : scopes
    STORES ||--o{ CONSULTANTS : roster
    TENANTS ||--o{ CONSULTANT_ERP_LINKS : scopes
    STORES ||--o{ CONSULTANT_ERP_LINKS : commercial_store
    CONSULTANTS ||--o{ CONSULTANT_ERP_LINKS : erp_identity
    STORES ||--|| STORE_OPERATION_SETTINGS : config
    STORES ||--o{ STORE_SETTING_OPTIONS : catalogs
    STORES ||--o{ STORE_CATALOG_PRODUCTS : catalog
    STORES ||--o{ OPERATION_QUEUE_ENTRIES : queue
    STORES ||--o{ OPERATION_ACTIVE_SERVICES : active_services
    STORES ||--o{ OPERATION_PAUSED_CONSULTANTS : paused
    STORES ||--o{ OPERATION_CURRENT_STATUS : current_status
    STORES ||--o{ OPERATION_STATUS_SESSIONS : status_history
    STORES ||--o{ OPERATION_SERVICE_HISTORY : service_history
    CONSULTANTS ||--o{ OPERATION_QUEUE_ENTRIES : queue_member
    CONSULTANTS ||--o{ OPERATION_ACTIVE_SERVICES : serves
    CONSULTANTS ||--o{ OPERATION_PAUSED_CONSULTANTS : pauses
    CONSULTANTS ||--o{ OPERATION_CURRENT_STATUS : current_status
    CONSULTANTS ||--o{ OPERATION_STATUS_SESSIONS : status_sessions
    CONSULTANTS ||--o{ OPERATION_SERVICE_HISTORY : closes
    TENANTS ||--o{ USER_FEEDBACK : receives
    STORES ||--o{ USER_FEEDBACK : scopes
    USERS ||--o{ USER_FEEDBACK : submits
    TENANTS ||--o{ ERP_SYNC_RUNS : erp_scope
    STORES ||--o{ ERP_SYNC_RUNS : erp_scope
    ERP_SYNC_RUNS ||--o{ ERP_SYNC_FILES : batches
    TENANTS ||--o{ ERP_SYNC_FILES : erp_scope
    STORES ||--o{ ERP_SYNC_FILES : erp_scope
    ERP_SYNC_FILES ||--o{ ERP_ITEM_RAW : imports
    ERP_SYNC_FILES ||--o{ ERP_CUSTOMER_RAW : imports
    ERP_SYNC_FILES ||--o{ ERP_EMPLOYEE_RAW : imports
    ERP_SYNC_FILES ||--o{ ERP_ORDER_RAW : imports
    ERP_SYNC_FILES ||--o{ ERP_ORDER_CANCELED_RAW : imports
    TENANTS ||--o{ ERP_ITEM_CURRENT : erp_catalog
    STORES ||--o{ ERP_ITEM_CURRENT : erp_catalog
    ACCOUNTS ||--o{ SITE_WEBHOOK_SOURCES : owns
    ACCOUNTS ||--o{ SITE_LEADS : owns
    ACCOUNTS ||--o{ SITE_PRODUCTS : owns
    ACCOUNTS ||--o{ SITE_TRACKING_EVENTS : owns
    SITE_WEBHOOK_SOURCES ||--o{ SITE_LEADS : ingests
    SITE_WEBHOOK_SOURCES ||--o{ SITE_PRODUCTS : ingests
    SITE_WEBHOOK_SOURCES ||--o{ SITE_TRACKING_EVENTS : ingests
```

> Nota: o diagrama acima ainda usa o modelo legado `tenants/stores`. O schema
> multi-tenant `core.*` (accounts, organizations, users globais, roles) e os
> demais schemas (`queue.*`, `crm.*`) ainda nao foram desenhados aqui — `ACCOUNTS`
> entra como ancora minima para posicionar o schema `site`. Redesenho completo do
> ERD para o modelo `core.*` fica como tarefa de documentacao dedicada.

## Leitura rapida

- `users`
  - identidade base da pessoa autenticada
  - `password_hash` pode nascer nulo durante onboarding por convite
  - `employee_code` guarda matricula quando houver
  - `job_title` guarda o cargo exibivel do acesso
  - `avatar_path` guarda apenas o caminho publico da foto; o arquivo vive no volume do backend
- `user_invitations`
- `users.must_change_password`
  - trilha de convite/onboarding e aceite inicial de senha
- `tenants`
  - cliente/dono do grupo
- `stores`
  - lojas pertencentes a um tenant, incluindo template padrao e metas administrativas
- `user_platform_roles`
  - acesso interno de plataforma, hoje para `platform_admin`
- `user_tenant_roles`
  - papeis no escopo do tenant, hoje `marketing`, `director` e `owner`
- `user_store_roles`
  - papeis no escopo da loja, hoje `consultant`, `manager` e `store_terminal`
- `access_permissions`
  - catalogo central de capacidades por escopo
- `access_role_permissions`
  - grants default por papel para preparar visibilidade configuravel no produto
- `user_access_overrides`
  - excecoes allow/deny por usuario em nivel de tenant ou loja
- `store_terminals`
  - identidade fixa dos computadores das lojas, 1:1 com store e login tecnico read-only
- `consultants`
  - roster administrativo por loja para a operacao
  - no seed MVP cada consultor ja nasce com vinculo 1:1 em `users`
- `planning_store_configs`
  - configuracao versionada de funcionamento, modelos de turno, politica e equipe por `tenant_id + store_id`
- `planning_staff_contracts`
  - jornada, limite diario, peso de meta e disponibilidade normalizados por consultor e loja
- `planning_schedules`
  - escala versionada por `tenant_id + store_id + week_start`, com periodo de meta, rateio individual e estados `saved` e `published`
  - metas individuais derivadas de escalas antigas sao reconciliadas pela migration `0276`; a geracao atual preenche semanas vazias e o consolidado mensal na mesma transacao
- `planning_schedule_revisions`
  - historico imutavel de cada versao salva, publicada ou reaberta da escala
- `consultant_erp_links`
  - vinculo manual e auditavel entre funcionario ERP (`erp_employee_id`) e consultor da Lista de Vez
  - o CRM tenta primeiro esse vinculo manual; quando ele nao existe, usa `users.employee_code` e depois match exato de nome normalizado
- `tenant_operation_settings`
  - fonte de verdade tenant-wide para configuracao operacional
  - inclui limites como `max_concurrent_services` e `max_concurrent_services_per_consultant`
- `tenant_setting_options`
  - catalogos configuraveis tenant-wide para motivos, origens, pausas e correlatos
- `tenant_catalog_products`
  - catalogo de produtos tenant-wide consumido pelo modal e pela operacao
- `store_operation_settings`
  - legado de transicao por loja; deve ser tratado como fallback/backfill, nao como fonte principal de escrita
- `store_setting_options`
  - legado de transicao por loja, tipados por `kind`
  - `kind` atual: `visit_reason`, `customer_source`, `pause_reason`, `queue_jump_reason`, `loss_reason`, `profession`
- `store_catalog_products`
  - legado de transicao por loja para catalogo de produtos
- `operation_queue_entries`
  - fila corrente por loja
- `erp_sync_runs`
  - trilha de execucao por tenant/loja/tipo para bootstrap, sync incremental e futuras exportacoes
- `erp_sync_files`
  - metadados por lote/arquivo com checksum, status e deduplicacao idempotente
- `erp_*_raw`
  - espelho raw do layout FTP por tipo, com metadados de lote e linha de origem
- `erp_item_current`
  - projecao rapida e deduplicada por `tenant_id + store_id + sku`, fonte de busca do MVP de produtos
- `operation_active_services`
  - atendimentos em andamento
- `operation_paused_consultants`
  - pausas correntes por consultor
- `operation_current_status`
  - status atual resumido por consultor
- `operation_status_sessions`
  - trilha append-only das transicoes de status
- `operation_service_history`
  - historico append-only do fechamento operacional
- `attendance_recordings`
  - metadados autoritativos da gravacao por conta, loja e atendimento
  - status separados para gravacao, transcricao pelo Whisper local e analise via n8n
  - solicitacao, retry, lease e tentativas formam o job duravel da transcricao
  - `summary_text`, `analysis_report` e o snapshot da configuracao preservam o resultado auditavel
  - guarda apenas a chave do audio privado, hash e tamanho; nunca o binario
- `attendance_recording_settings`
  - gate account-scoped para iniciar novas gravacoes, com autor e instante da alteracao
  - desativar nao remove nem oculta gravacoes, transcricoes ou analises existentes
- `attendance_recording_chunks`
  - manifesto idempotente dos blocos por `account_id + recording_id + sequence`
  - guarda chave privada, MIME, tamanho e SHA-256 de cada parte
- `attendance_live_transcription_segments`
  - jobs duraveis das janelas quase ao vivo, limitadas a 25 segundos novos
  - registra sequencias, sobreposicao de 2,5 segundos, lease, retry e texto parcial
  - a previa agregada fica em `attendance_recordings.live_transcript_text`; a passagem final vence
- `attendance_analysis_configs`
  - configuracao por conta do Whisper, credencial global, modelo de resumo, temperatura e prompt soberano
  - `credential_id` e uma referencia opaca ao cofre account-scoped `messaging.ai_credentials`
  - a migration `0284` reforca a referencia com FK composta `(account_id, credential_id)` e
    `ON DELETE RESTRICT NOT VALID`, sem apagar configuracoes em cascata
- `attendance_analysis_secrets`
  - legado de rollback da primeira versao do MVP; nenhuma leitura ocorre no runtime
- `communications`
  - comunicados account-scoped com titulo, resumo, conteudo, vigencia, publicacao e ordem
  - `archived_at` implementa exclusao logica sem apagar o historico
- `communication_stores`
  - destinos quando o comunicado nao vale para todas as lojas
  - FKs compostas repetem `account_id` e impedem associacao cross-tenant
- `site.webhook_sources`
  - fontes externas do modulo Site; `entity_type` aceita `leads`, `products` e `tracking`
  - `secret` fica em claro porque e chave HMAC; nunca deve aparecer em listagens ou logs
- `site.leads` / `site.products`
  - dados administrativos do site publico, criados manualmente ou por webhook
- `site.tracking_events`
  - eventos brutos de analytics do site, recebidos em lote assinado por HMAC
  - idempotencia por `source_id + source_event_id` para retries do outbox

## Assistente 360 — configuracao e cofre

- `automation.omni_chat_configs` mantem a persona e a matriz de modulos por conta; a ausencia de
  linha numa conta cliente ativa faz o runtime herdar a configuracao da agencia canonica da mesma
  organizacao (a agencia ativa mais antiga por `created_at, id`). O primeiro save no cliente cria
  um override explicito e interrompe a heranca.
- A credencial selecionada continua no cofre unico `messaging.ai_credentials`. Clientes podem usar
  uma credencial propria ou uma credencial da mesma agencia canonica; o segredo nunca e copiado.
- A migration `0284` adiciona FK de `automation.omni_chat_configs.credential_id` para o cofre e FK
  composta em `queue.attendance_analysis_configs`, ambas `ON DELETE RESTRICT NOT VALID`. `NOT VALID`
  preserva linhas legadas existentes, mas novas escritas e exclusoes passam a respeitar a referencia.

## Calendario — chat persistido

- `calendar.chat_conversations`: conversa por conta/usuário, com escopo `client|all` e soft-delete.
- `calendar.chat_messages`: histórico por conversa; além de `role/content`, guarda `proposal`,
  `proposal_status`, `calendar_items` (snapshot de eventos/mídias reais) e `resources` (snapshots
  read-only de posts/campanhas/contas Meta, selecionados por ID e reconstruídos pelo backend).
- Uma proposta nasce `pending` e só passa para `accepted` ou `rejected` por ação explícita do usuário.
- `calendar.chat_proposal_executions` (migration `0287`) e a fonte autoritativa de execucao dos cards
  Calendar. A projecao JSON continua em `chat_messages.proposals`, mas cada card possui receipt unico
  `(account_id, message_id, proposal_id)`, chave idempotente por conta+ator, hashes/snapshots de proposta,
  overrides/before/result e estados `pending|executing|succeeded|failed|unknown|rejected`. FKs compostas
  garantem que mensagem e conversa pertencem a mesma conta. Efeito local suportado, receipt e projecao
  `accepted` fazem commit na mesma transacao; Tasks e qualquer caso sem snapshot/version/atomicidade
  comprovavel ficam fail-closed.
- `calendar.chat_ask_requests` (migration `0287`) deduplica `/ask` por
  `(account_id, actor_user_id, idempotency_key)`, guarda request hash e o snapshot da resposta. Retry com
  o mesmo hash devolve a mesma conversa/mensagens; hash diferente conflita. Os IDs de conversa nao possuem
  FK deliberadamente: o receipt sobrevive ao delete e impede reexecutar a chave. Estados
  `executing|unknown` nunca autorizam retry automatico.

## Omnichannel — CRM e identidades de canal

- `messaging.whatsapp_instances`: `history_visible_from` é o cutoff lógico por conexão e
  `history_reset_revision` serializa confirmações concorrentes. O reset nunca remove mensagens,
  conversas, contatos ou auditoria; uma mensagem WhatsApp só integra projeções operacionais quando
  `created_at` é estritamente posterior ao maior cutoff aplicável entre instância e privacidade do
  contato. Instâncias Instagram não usam esse cutoff. A migration `0298` acrescenta
  `access_policy` (`RESTRICTED|ACCOUNT_SHARED`) e `access_revision`; novas instâncias e o backfill
  nascem restritos.
- `messaging.whatsapp_instance_user_grants`: fonte relacional tenant-scoped de acesso a cada
  conexão. A PK/FK composta `(account_id, instance_id, user_id)` impede associação entre contas;
  `access_level` é `view|reply|manage`, `revision` é otimista e revogação mantém a linha com ator e
  timestamp. `provider_config.assignedUserIds` permanece temporariamente apenas para compatibilidade.
- `messaging.conversations`: estado autoritativo do atendimento, instância, fila e responsável.
  `contact_avatar_checked_at` (0343) marca a última consulta da foto de perfil ao provedor.
  `ai_generation` é um lease monotônico: assumir, atribuir ou encerrar incrementa o valor sob lock;
  qualquer resultado de IA capturado numa geração anterior é descartado antes de merge,
  mensagem ou outbox.
- `messaging.messages`: histórico único inbound/outbound. O índice parcial
  `messaging_messages_own_outbound_idx` (0344, só `OUTBOUND` com origin `human|provider_device`)
  serve o `lastOwnOutboundAt` da conversa e as recentes do Encaminhar. `origin` distingue
  `contact|human|ai|provider_device|system`; reply usa FK local
  `reply_to_message_id` e apenas cai em `reply_to_external_message_id` enquanto a original ainda
  não foi reconciliada. ACKs usam `PENDING|SENT|DELIVERED|READ|FAILED|DELETED`, com
  `provider_status_at` para impedir regressão fora de ordem e `provider_error_code` sanitizado.
  Mídia privada guarda somente storage key/metadados no PostgreSQL e é servida por endpoint
  autenticado; `metadata_json.mediaState` representa `pending|ready|failed`. A busca textual por
  conteúdo usa `messaging_messages_content_trgm_idx` sobre `lower(content)`, compatível com o
  `%LIKE%` do hot path e com a extensão `pg_trgm` já instalada.
- `messaging.webhook_events`: barreira tenant-scoped de dedupe e fonte durável de ACK antecipado.
  Eventos de status guardam somente `external_message_id`, `provider_status`,
  `provider_status_at` e `provider_error_code` sanitizado; eventos sem status mantêm esses campos
  vazios. A reconciliação filtra conta, provider, instância e mensagem, aplicando os eventos por
  `(provider_status_at, id)` para desempate determinístico e pela mesma regra monótona do ACK vivo.
- A unicidade parcial `(account_id, instance_scope_key, external_message_id)` deduplica webhook,
  eco `fromMe` e confirmação do envio. Cursores de conversa/mensagem incluem timestamp + UUID para
  permanecerem estáveis em empates.
- `messaging.audit_events.event_type` inclui, desde 0214, o ciclo de mídia E1:
  `MESSAGE_MEDIA_READY`, `MESSAGE_MEDIA_FAILED` e `MESSAGE_MEDIA_RETRY`.
  A migration `0297` acrescenta `WHATSAPP_INSTANCE_HISTORY_RESET`; seu payload registra ator,
  conta, instância, cutoffs e revisões, sem copiar a confirmação digitada. A `0298` acrescenta
  `WHATSAPP_INSTANCE_ACCESS_CHANGED`, com before/after de política, revisão, responsável e grants.
- `messaging.contacts`: entidade CRM única por conta; telefone é opcional para suportar
  identidades de Instagram, e continua único quando preenchido. Guarda primeira/última
  interação, lifecycle (`lead|prospect|customer|inactive`), tags e campos customizados.
- `messaging.contact_intelligence`: extensão 1:1 tenant-scoped do contato com memória derivada
  limitada (`summary`, `facts`, `preferences`), última intenção/sentimento/confiança e contadores
  de respostas/handoffs. Não replica mensagens; o histórico continua exclusivamente em
  `messaging.messages`. O upsert ocorre apenas quando `ai_generation` ainda é válida.
- `messaging.contact_suppressions`: supressão lógica única por conta+contato. Enquanto ativa,
  remove o contato e suas conversas das projeções de CRM, inbox e automação sem apagar mensagens
  ou auditoria. `history_cleared_at` é o cutoff opcional: após restaurar, mensagens anteriores
  continuam invisíveis e novas mensagens voltam a aparecer normalmente.
- `messaging.contact_identities`: liga o contato a uma identidade externa por
  `channel + provider + instance_scope_key + external_id`; permite WhatsApp oficial,
  Evolution e Instagram no mesmo cadastro.
- `messaging.contact_touchpoints`: trilha de origem por contato/conversa/mensagem, com
  canal, provider, landing page, campanha e metadados. Evento externo é idempotente por
  conta + provider.
- `messaging.customer_data_outbox`: evento de integração ID-only criado atomicamente com cada
  inbound novo cujo snapshot `channel_client_binding` esteja `resolved`. As FKs compostas fixam
  conta, cliente, contato, conversa, mensagem e binding; o payload repete esses IDs sob checks
  de igualdade. A lane tem FIFO por contato e retry/dead-letter próprios, sem competir com
  `messaging.outbox` (efeito no canal) ou `messaging.intelligence_outbox` (resultado de IA).
- `messaging.contact_notes`: notas humanas persistidas e tenant-scoped.
- O webhook inbound cria contato, identidade, touchpoint, conversa e mensagem na mesma
  transação da deduplicação. O n8n nunca escreve diretamente nessas tabelas.

### Omnichannel MVP — automação por cliente

- `messaging.automation_profiles`: vínculo autoritativo `account + client_account +
  whatsapp_instance + ai_agent`. Há somente um perfil por cliente e uma instância não pode
  pertencer a dois clientes na mesma conta.
- `messaging.ai_close_evaluations`: trilha imutável das propostas de encerramento. Registra
  policy, confiança, campos ausentes, flags humano/sensível e geração capturada/atual; nunca
  concede autoridade ao modelo/n8n para alterar o estado.
- As FKs compostas `(account_id, whatsapp_instance_id)` e `(account_id, ai_agent_id)` impedem
  referência cross-tenant. O `client_account_id` usa `core.accounts`, mas a API também valida
  o cliente contra a mesma lista permission-scoped usada pelo Calendário.
- A tabela guarda a policy configurável de encerramento. `auto_close_enabled` nasce `false`;
  confiança mínima nasce `0.900`; exigência de campos, bloqueio por pedido humano e bloqueio
  de sensível nascem `true`.
- A lease `messaging.conversations.ai_generation` não é configurável e sempre precisa continuar
  válida. O n8n apenas sugere; somente o Go pode aceitar `closed` e produzir efeitos/outbox.
- `messaging.ai_agent_versions.max_ai_turns=0` significa sem limite de respostas automáticas;
  valores positivos aplicam o gate de parada e a faixa válida é `0..100`. O default de novas
  versões é zero, sem reescrever versões publicadas já imutáveis.
- O perfil é provider-neutral: trocar uma instância de Evolution para WhatsApp Cloud preserva
  cliente, agente e policy. O contexto estratégico continua em `calendar.client_profiles` e
  chega por adapter explícito, sem SQL cross-module nem cópia em `messaging.*`.

### Omnichannel E3 multimodal

- `messaging.ai_credentials` (migration `0234`): cofre de chaves nomeadas por conta. Guarda
  provider, ciphertext e últimos quatro caracteres; nunca expõe o segredo cru à UI.
- As FKs da migration `0284` impedem excluir uma credencial ainda selecionada pelo Assistente 360
  ou pela analise de atendimento; a remocao nunca faz cascade sobre configuracoes consumidoras.
- `messaging.ai_agent_versions.response_credential_id` e `media_config.*.credentialId` fixam a
  credencial usada por função sem duplicar segredo entre agentes.
- `messaging.ai_agent_versions.media_config`: política imutável por versão (áudio, imagem,
  vídeo, documento, limites e retenção); nunca armazena chave ou token.
- `messaging.media_analyses`: resultado derivado tenant-scoped, com hash SHA-256, kind/status,
  versão/provider/modelo, texto/JSON limitado, tokens/custo, tentativas e retenção. FKs compostas
  prendem conta + mensagem/conversa/versão do agente; unique impede cobrança duplicada.
- Binário permanece no storage privado do Omnichannel. O gateway interno `media-stream.v1` usa
  token cifrado curto e não expõe storage key ao n8n ou ao browser.

### Omnichannel E5 handoff, SLA e políticas

- `messaging.handoffs`: snapshot auditável da transferência da IA para a fila humana,
  idempotência por conta, motivo, resumo/campos coletados, estado de origem e responsável que
  assumiu. `policy_id` referencia a configuração que venceu e `policy_snapshot` preserva a
  policy avaliada mesmo se ela for editada depois. Os motivos `model_handoff` e
  `operator_paused` distinguem pedido do modelo e pausa manual de uma regra genérica.
- `messaging.handoff_policies`: regras administrativas determinísticas, ordenadas por
  `priority + id`, com condições fechadas (motivo/estado/setor/canal/intenção/lifecycle/tag,
  confiança e janela UTC), fila destino/fallback e template opcional. A policy é sempre
  validada no Go e nunca é criada pelo modelo ou pelo n8n.
- `messaging.queue_sla_policies` e `messaging.sla_events`: meta por fila e trilha idempotente de
  início, alerta, breach, pausa/retomada e satisfação. O scheduler calcula o SLA no backend;
  o frontend apenas apresenta a projeção.

### Omnichannel E6 tools e conhecimento

- `messaging.ai_tool_bindings`: vínculo explícito agente↔identificador lógico de ferramenta, com
  modo (`read|propose_write|approved_write`), operações/schema allowlisted, timeout e limite por
  dispatch. Não contém credencial nem URL de sistema.
- `messaging.ai_tool_runs`: trilha tenant-scoped de cada chamada, com `call_id` idempotente,
  argumentos/resultados mascarados, status, latência e erro limitado. Execução real depende do
  registry do módulo Tools e de policy Go.
- `messaging.knowledge_bases`, `messaging.knowledge_documents` e `messaging.knowledge_chunks`:
  versões de documentos e chunks determinísticos com full-text search `tsvector`/GIN; o conteúdo
  recuperado é evidência limitada, não instrução. `messaging.ai_knowledge_bindings` vincula bases
  a agentes dentro da mesma conta. `pgvector` não é requisito desta fase.
- `messaging.audit_events` aceita os eventos E6 `AI_TOOL_REQUESTED`, `AI_TOOL_COMPLETED`,
  `AI_TOOL_DENIED`, `AI_TOOL_FAILED` e `AI_TOOL_TIMEOUT` (migration `0223`). O payload contém
  somente identificadores/código de resultado, nunca argumentos ou credenciais cruas.

## Social publishing - agendamento e analytics

- `social_publishing.connections`: historico de conexoes Instagram por `account_id`, com indice
  parcial que permite apenas uma conexao `connected`. Guarda identidade profissional, status e
  somente o ciphertext `v1:` do `platform/secretbox`; revogacao e soft e zera o ciphertext sem
  apagar o historico nem redirecionar posts para outro perfil.
- `social_publishing.posts`: agregado autoritativo do conteudo e do envio. A FK composta
  `(account_id, connection_id)` impede vinculo cross-tenant; `source_type + source_ref` fornece
  idempotencia para futuros consumidores sem criar FK para Calendar ou Crow Assistant.
- `schedule_revision` invalida jobs de uma revisao antiga e `version` sustenta optimistic locking.
  `publish_attempted_at` impede repeticao automatica quando o resultado de `media_publish` e
  ambiguo. Os estados persistidos sao `draft|scheduled|publishing|published|failed|cancelled`.
- `social_publishing.post_analytics`: projecao corrente 1:1 por post com `views`, `reach`,
  `total_interactions`, `likes`, `comments`, `saved`, `shares` e instante de captura.
- `social_publishing.analytics_snapshots`: historico append-only das mesmas metricas, com FK
  composta para o post e dedupe por `job_key` imutavel da outbox. O default `legacy:<uuid>` e a
  unique por instante de captura permanecem como compatibilidade de rollback do binario.
- `social_publishing.outbox` e `social_publishing.analytics_outbox`: lanes fisicamente
  separadas, ambas coluna-a-coluna compativeis com `platform/jobs`. Cada uma possui idempotencia
  por conta, FIFO por `ordering_key`, `run_after`, retry e dead letter; uma rajada de insights
  nunca atrasa claim ou execucao de publicacao.

## Seeds atuais

A migration de seed cria:

- `tenant-demo`
- 4 lojas operacionais (`Riomar`, `Jardins`, `Garcia`, `Treze`)
- 29 acessos reais de MVP entre consultores, gerentes, marketing, diretoria, terminais e dev
- memberships coerentes com os papeis atuais do auth
- terminais fixos por loja com login tecnico dedicado

## Observacoes de modelagem

- `settings` deixou de viver em um JSON gigante e foi normalizado por tabela
- a fonte de verdade atual de configuracao e catalogos fica nas tabelas `tenant_*`; as tabelas `store_*` seguem apenas para compatibilidade e backfill controlado
- `operations` usa tabelas correntes para snapshot rapido e tabelas append-only para historico
- `reports` le o historico principalmente por `store_id` + `finished_at`, com indices dedicados para tempo, consultor e desfecho
- `user_invitations` guarda o token em hash, nunca o token aberto
- onboarding inicial funciona assim:
  - admin cria usuario sem senha
  - backend gera convite com expiracao
  - usuario aceita o convite e define a primeira senha
- a base agora tambem possui catalogo de permissoes e overrides por usuario para permitir evolucao de visibilidade dentro da plataforma sem redesenhar auth
- alguns campos do historico continuam em `jsonb` por serem listas e mapas variaveis do fechamento, como:
  - `products_seen_json`
  - `products_closed_json`
  - `visit_reasons_json`
  - `visit_reason_details_json`
  - `customer_sources_json`
  - `customer_source_details_json`
  - `loss_reasons_json`
  - `loss_reason_details_json`
- para agregacao e filtros, o dado estruturado em `jsonb` deve ser tratado como fonte de verdade antes dos campos escalares legados
  - `campaign_matches_json`

## Proxima camada que deve entrar aqui

- websocket/outbox de eventos por loja
- campanhas server-side
- relatorios e analytics server-side
- endurecimento do modelo de identidade operacional:
  - consultor como conta real obrigatoria
  - terminal de loja como conta fixa com operacao completa da propria unidade
  - futuras amarras de dispositivo/origem por loja
  - editor de grants/overrides aproveitando `access_permissions` e `user_access_overrides`

## Feedback de desempenho (migrations 0277, 0278, 0279 e 0280)

- `queue.performance_feedback_reviews` possui uma linha unica por
  `tenant_id + store_id + consultant_id + period_month + week`.
- `week=0` representa o mes; S1-S4 cobrem os blocos de sete dias ate o dia 28.
  Meses com dia 29 possuem S5, cobrindo 29-fim; o total e derivado automaticamente.
- `metrics_snapshot` preserva exatamente os KPIs e metas exibidos no card no momento
  em que o feedback e salvo. `feedback_sections` guarda uma lista ordenada de blocos livres com id, titulo
  e HTML; a devolutiva do consultor permanece separada para autorizacao individual.
- `queue.performance_feedback_settings` possui uma linha por `tenant_id` e define
  `cadence` (`monthly` ou `weekly`) e `default_sections`; `version` protege edicoes
  concorrentes da configuracao.
- `consultant_user_id` registra o vinculo que autoriza a devolutiva individual,
  sem FK cross-schema de `queue` para `core`.
- `version` implementa concorrencia otimista; `tenant_id` e repetido em todos os
  hot paths e os indices cobrem consulta por loja e historico por consultor.
- O dominio e separado de `queue.user_feedback`, que continua sendo Suporte.

## Customer Intelligence (migrations 0242, 0243, 0246, 0248, 0250, 0251, 0254 e 0255)

- O schema `intelligence` separa fontes/evidencias/fatos do runtime de prompts, agentes e modelos.
- Todas as linhas individuais repetem `account_id + client_account_id`; ingestion e runtime
  deduplicam por esse mesmo escopo.
- `source_ingestion_runs` usa unique
  `(account_id, client_account_id, idempotency_key)`.
- `source_observations.classification` fecha o escopo: `customer_relationship` exige
  `subject_id + relationship_id`; `client_business_context` exige ambos nulos. A leitura para
  contexto inclui a relação autorizada e o contexto empresarial do mesmo cliente, nunca de outro
  client.
- Cada observação inserida gera `intelligence.audit_events` metadata-only; snapshot, ciphertext,
  external entity id e idempotency key ficam fora do audit log.
- `runtime_runs` referencia process definition/config, prompt binding, agent/model, context
  snapshot e, desde 0246, pipeline definition/version e `execution_mode=active|shadow`.
- `conversation.triage` e `conversation.reply` usam configs v2 publicadas com schemas fechados.
  Os demais processos permanecem `deprecated`, sem config ativa, ate receberem contrato proprio.
- Capability, source, prompt binding, agente e modelo nascem desligados/ausentes; migration nao
  ativa IA nem writer.
- `accepted_outcomes` deduplica por account + client + event/decision. Seu payload pode carregar
  descritores tipados de claims, nunca uma segunda cópia do valor extraído.
- `claims` liga a claim ao outcome/ordinal, prompt binding e runtime run, registra revisão/reviewer
  e nasce `candidate + unverified + llm`.
- A revisão `accepted` não materializa `facts`; fatos manuais/verificados continuam intocados.
  `claim_evidence` só recebe observações do mesmo account/client/subject/relationship.
- `source_configs` aponta uma versão imutável e publicada de `retention_policy_versions`;
  policies novas nascem `draft` e a publicação exige CAS, ator, reason code e referência de
  aprovação. Publicar não reponta fontes nem reescreve expiração histórica.
- `observation_legal_holds` referencia `source_observations` por
  `(account_id, client_account_id, observation_id)`. Um hold ativo é único por observação e
  impede tombstone/crypto-shred; liberação preserva a linha e gera auditoria.
- `context_snapshots` usa `retention_state=active|crypto_shredded`; após `expires_at`, o worker
  limpa payload, versão de chave e hash sem remover a linha referenciada. `tombstoned_at` e
  `retention_reason_code` conservam somente o estado auditável.
- `context_snapshot_legal_holds` repete `(account_id, client_account_id, context_snapshot_id)` e
  possui lifecycle auditado `active→released`. Holds de observações do mesmo subject/relationship
  — ou de contexto empresarial do cliente — também bloqueiam a retenção do snapshot.

## Assistente 360 — cofre/provider (0282/0284/0292)

```text
core.accounts ──< messaging.ai_credentials
                         │ provider: openai|anthropic|gemini|glm
                         │ secret cifrado; view HTTP sempre mascarada
                         │
                         └──< automation.omni_chat_configs.credential_id
                                  provider/model/prompt/surface_modules
```

- A FK é `ON DELETE RESTRICT`; uma chave ativa não pode ser apagada silenciosamente.
- Cliente pode herdar configuração e credencial da agência canônica, mas o segredo só é resolvido
  no servidor. O primeiro save cria override local.
- A 0292 altera apenas os checks de provider; não duplica tabela nem migra ciphertext.

## Meta Ads — OAuth de primeira parte (0285)

```text
core.accounts (1) ────< meta_ads.oauth_states >──── (1) core.users
                              │
                              ├─ state_hash bytea UNIQUE (SHA-256; nunca state bruto)
                              ├─ redirect_uri + expires_at
                              └─ consumed_at (single-use atomico)

meta_ads.oauth_states.account_id ──callback──> meta_ads.connections.account_id
                                           token cifrado via pgcrypto
```

## Meta Ads — propostas de acao confirmadas (0286/0289/0290/0291/0293/0294)

```text
core.accounts (viewer) ────< meta_ads.action_proposals >──── core.accounts (resource owner)
                                      │
                                      ├──< meta_ads.action_proposal_events (append-only)
                                      ├──< meta_ads.action_proposal_steps (campaign/ad_set/creative/ad)
                                      └── target campaign UUID/Meta ID (snapshot validado)

core.accounts (resource owner) ────< meta_ads.action_policies >──── meta_ads.ad_accounts
                                            │
                                            ├─ caps daily/lifetime numeric(15,2)
                                            └─ allow create/duplicate/resume (false por default)

meta_ads.connections.revision ──snapshot/claim──> meta_ads.action_proposals
meta_ads.ad_accounts/campaigns (is_current) ──hash guard──> meta_ads.action_proposals
```

- Idempotencia de criacao: UNIQUE `(account_id, idempotency_key)`; idempotencia de confirmacao:
  UNIQUE parcial `(account_id, confirmation_idempotency_key)`.
- O row lock faz somente uma transicao `pending -> executing`, com `attempt_count <= 1`.
  Efeito externo ambiguo fica `unknown` e e resolvido por leitura/reconciliacao, nunca por retry.
- A 0290 captura hashes de connection revision, mapping, policy e campanha. O claim bloqueia e
  compara todas as linhas autoritativas na mesma transacao; mismatch falha sem tentativa externa.
- `claimed_connection_id/revision` ancora o token-at-revision. Rotacao/delete aguardam advisory
  lease durante Graph; expiracao/revisao stale e budget nao-BRL encerram antes do POST.
- O target da campanha nao referencia o cache por FK: apagar uma conexao limpa campanhas, mas nao
  a auditoria. IDs interno/externo e ownership sao revalidados no service antes da confirmacao.
- Eventos sao append-only durante a vida da account/proposta; o cascade e reservado ao lifecycle
  administrativo dessas entidades, pois nao ha endpoint operacional de delete/update de eventos.
- A 0294 mantém um receipt único por etapa da promoção de post. Um receipt
  `executing|unknown` bloqueia retry; `succeeded` conserva o ID Meta e permite projetar
  campaign/ad set/creative/ad no histórico sem consultar texto do modelo.

## Meta Ads — identidade Page/Instagram por cliente (0288)

```text
core.accounts (agencia/resource owner)
       │
       ├──── meta_ads.connections
       │              │
       │              └──(account_id, connection_id)──<
       │                                                meta_ads.instagram_identity_client_mappings
       │                                                          │
       └──────────────── account_id ───────────────────────────────┤
                                                                  └── client_account_id ──> core.accounts (cliente)
```

- UNIQUE `(account_id, ig_user_id)` e `(account_id, page_id)` impedem atribuir a mesma identidade
  a dois clientes da conexao. A FK composta ancora o resource owner; desconectar remove os mappings.
- O banco guarda apenas IDs e atribuicao. O service valida agencia/organizacao/cliente e cruza o par
  com a Graph atual antes de gravar e antes de liberar feed para um client scope.

## Accounting — fundação CT-03 (migration 0310)

Schema novo, sem mover tabelas pessoais Finance. Toda raiz possui account_id;
filhos usam FKs compostas account_id/issuer_id e, na cadeia fiscal, document_id.
Valores monetários NUMERIC(20,2), JSON de borda decimal string, sem blob/segredo.

```mermaid
erDiagram
    core_accounts ||--o{ accounting_issuers : owns
    accounting_issuers ||--o{ accounting_issuer_members : authorizes
    core_users ||--o{ accounting_issuer_members : participates
    accounting_issuers ||--o{ accounting_issuer_profiles : versions
    accounting_issuer_profiles ||--o{ accounting_diagnoses : informs
    accounting_diagnoses ||--o{ accounting_documents : prepares
    accounting_documents ||--o{ accounting_document_reviews : reviews
    accounting_document_reviews ||--o{ accounting_submission_authorizations : authorizes
    accounting_submission_authorizations ||--o{ accounting_executions : commands
    accounting_executions ||--o{ accounting_execution_events : audits
    accounting_executions ||--o{ accounting_artifacts : references
    core_accounts ||--o{ accounting_outbox : queues
    core_accounts ||--o{ accounting_request_receipts : deduplicates
```

- `issuers`: status/version/access_version; `issuer_members`: grants/status/version,
  UNIQUE(account,issuer,user); `issuer_profiles`: JSON declarado/version imutável.
- `diagnoses`: intenção/competência/answers com origem/pendências/versionamento.
- `documents`: tipo/estado/payload, content_version independente das transições,
  amount, origem pessoal selecionada, contexto de validação e exclusão lógica.
- `document_reviews`: snapshot/hash/ator/versões/revogação, sem segredo.
- `submission_authorizations`: revisão/documento, conector/ambiente, validade,
  consumo/revogação e access_version; revisão não implica autorização de envio.
- `executions`: business_key única por conta/emitente/operação/ambiente, lease/fence,
  referência remota/protocolo e artifacts_pending; uma execução ativa por documento.
- `execution_events`: sequência append-only por execução; `artifacts`: referência
  privada do storage/hash/tamanho, sem armazenar o original no banco.
- `request_receipts`: conta+ator+emitente+operação+chave e hash de payload; `outbox`:
  contrato platform/jobs, UNIQUE(account,idempotency_key), payload só executionId.

Bindings e aplicabilidade de conhecimento pertencem a CT-06 e não foram criados.

## CT-05 — Continuidade Plus (migration0311)

Calendar conserva a fonte autoritativa de conversa: chat_conversations ganha
assistant_mode (`legacy`/`plus`), issuer_id opcional e contract_version;
chat_messages ganha plus_envelope JSONB; chat_ask_requests ganha assistant_mode.
Índice por conta/criador/emitente/modo e índice único de mensagem por request/role.
Recibo existente vincula hash/resultado para replay e quarentena de efeito incerto.
Sem nova tabela de configuração/histórico e sem habilitação automática.

## CT-06 — Conhecimento (migration0312)

Corpus textual canônico permanece em messaging.knowledge_bases/documents/chunks.
accounting.knowledge_bindings: account_id/issuer_id/knowledge_base_id, enabled,
version, timestamps; FKs compostas e ownership de base por emitente.
messaging.knowledge_document_applicability: account_id/document_id/version,
metadata JSON tipado (órgão, jurisdição, regime, classificação, publicação, vigência
e fonte), revisor/data/status, original_storage_id lógico privado, checksum e CAS.
Chunks ganham location JSONB (offsets unicode); índice FTS existente é reutilizado.
Triggers preservam texto/documento publicado; novas versões não substituem versões
referenciadas. Não existe cópia de documentos, corpus global ou banco vetorial.

## CT-07 — Ledger de uso IA (migration0313)

finance.plus_llm_runs: id/account_id/actor_id/issuer_id lógico/request_id;
provider/model/task_class; prompt_version/schema_version/policy_version/config_version;
pricing_snapshot (tabela declarada sem segredo); evidence_refs (IDs/versões, sem trechos); status e timestamps; prompt_tokens/
completion_tokens/total_tokens/latency_ms/cost_usd/reserved_cost_usd/pricing_version
nullable; expires_at30dias. UNIQUE(account,actor,request); índices account/date e
expiry. Nenhuma cópia de evidência, mensagem ou configuração de IA.

## CT-08 — uso das tabelas existentes

Sem migration/tabela de runtime nova. Adapter NFS-e usa motor/executions/artifacts
existentes. Download resolve artifacts por account/issuer/execution/id e referencia
Storage privado, sem duplicar binário. accounting.ct08_fixture_manifests é somente
scaffold de teste em PostgreSQL descartável, não tabela/migration de produto.
Producer do manifesto de DPS assinado/config/cofre ainda pendente de qualificação;
nenhuma referência sintética foi ligada ao runtime.

### CT-11 — obrigações (migration0314, estrutura sem regra ativa)

- accounting.obligation_rules: account_id+issuer_id+code+version únicos; regime,
  jurisdição, vigência, parâmetros fechados, fonte/revisão técnica/ator. Sem seed.
- accounting.obligations: FK composta emitente/regra; identidade única
  conta/emitente/código/competência; CAS, perfil, estado, base/valor NUMERIC(20,2),
  vencimento nullable, pendências/memória e informação manual de pagamento.
- accounting.obligation_events: FK composta obrigação e versão única; snapshots
  preservados com ator/operação, sem sobrescrever histórico revisado.
- finance.obligation_links: PK conta/emitente/obrigação; referência lógica de
  sheet/line canônicos, valor NUMERIC(14,2), proveniência/versão/ator. Ausência de
  linha após edição/exclusão gera conflito, não recriação nem pagamento confirmado.

### CT-12 — ingestão Knowledge (migration0315)

- messaging.knowledge_source_subscriptions: conta/emitente/base/fonte únicos,
  FK composta binding/base, ator, revisão do catálogo, versão/opt-in/intervalo,
  próxima coleta e último hash/documento canônico. Índice parcial de habilitadas.
- messaging.knowledge_ingestion_runs: escopo/FK subscrição, versão e ator imutáveis
  do comando, estado/attempts/recoveries/fence/lease, doc/hash/erro; índice único
  parcial de run ativa por subscrição e índices de escopo/recuperação.
- messaging.knowledge_ingestion_receipts: conta/emitente/ator/operação/key únicos,
  hash e resultado JSON. Sem arquivo original ou segredo duplicado no banco.
- Corpus/chunks/Storage e outbox Accounting existentes reutilizados; sem vetor,
  extensão PostgreSQL, reindexação global ou alteração do FTS Omnichannel.

### Finance — migration0316 (2026-11-06)

finance.plus_llm_runs.issuer_id passa a aceitar NULL para classe conversation
pessoal. Conta/ator/request continuam obrigatórios e únicos por conta/ator/request.
source_summary empresarial preserva emitente explícito pelo serviço. Não há tabela
nova de conversa; sem alteração de mensagens, senhas ou seeds. Finalização usa
comparação NULL-safe pelo owner. Cadeia completa testada sem seeds em banco vazio.

## Busca pública e evidências de conversa — 0317/0318

`knowledge.public_sources`: UUID, chave de origem/versão única, título, origem HTTPS,
excerto limitado1600, metadata, status draft/published/withdrawn, revisão e FTS GIN.
Exceção global explícita: somente material público curado, nenhuma conta/upload
privado. Publicação exige revisão; versão publicada imutável, retirada mantém ID.
`finance.access_messages.public_evidence`: array JSONB de evidências públicas;
histórico permanece conta+usuário e revalida fontes antes de retornar snapshot.
0318 inclui acervo informativo inicial conforme manifesto público no módulo.

## Clientes recorrentes do emitente pessoal — 0319

`finance.fiscal_customers`: tomadores salvos por conta + usuário (mesmo escopo do perfil
fiscal e dos templates). Documento normalizado único por escopo; nome, descrição do
serviço, template usado e valor da última nota completa; `version` e `last_used_at`.
`finance.fiscal_customer_versions`: histórico append-only (trigger bloqueia update) por
versão, com `source_draft_id`. Escrita somente ao concluir um rascunho no chat; leitura
em GET `/v1/finance/fiscal/customers` e `/{id}/versions`. Tomadores do emitente
empresarial (Accounting) não estão nesta tabela.

## Vínculo comprovante ↔ lançamento — 0320

`finance.receipt_links`: PK conta+usuário+documento (um lançamento por comprovante) e
unique conta+planilha+linha (um comprovante por lançamento). Guarda tipo entrada/saída,
escopo pessoal/empresarial, valor e se a linha foi criada. Sem FK para `finance.lines`
(linhas são regravadas pela edição): leitura revalida e devolve linked/amount_changed/
line_removed. FKs para documento e planilha com cascade.

## Originais de comprovantes e retenção — 0322

`finance.document_originals`: PK documento (cascade de `document_drafts`), conta+usuário,
`storage_ref` (`r2:`/`disk:` + UUID; nunca o binário), nome, MIME, tamanho, SHA-256,
status stored/not_stored/purged/removed, motivo, datas de guarda/expurgo e tentativas.
`finance.retention_settings`: prazo dos originais por conta (1–3650 dias, padrão 90
quando ausente), versão para CAS e autor. `finance.retention_setting_events`:
histórico append-only (trigger bloqueia update). A retenção apaga só o arquivo;
documento extraído, vínculos e históricos permanecem.

## Curadoria do acervo público — 0323

`knowledge.public_collections`: coleta versionada por chave do catálogo (URL, tipo,
SHA-256, bytes, páginas, quantidade de trechos, status collected/published/superseded/
discarded, quem coletou/publicou). `knowledge.public_collection_attempts`: todas as
tentativas (collected/unchanged/failed + código). `knowledge.public_sources` ganha
`collection_id`/`chunk_index` (trechos coletados nascem draft). `knowledge.public_reviews`:
revisões append-only (dono, IA, contador; aprovado/ajustes/reprovado), sem tenant porque
o acervo é público global e curado só por platform_admin.

### Roteiros (`tools.scripts`, migration 0325)

`id UUID PK`, `account_id UUID FK → core.accounts(id) ON DELETE CASCADE`, `title TEXT`,
`rows JSONB` (linhas de áudio/vídeo), `description TEXT`, `created_at TIMESTAMPTZ`,
`updated_at TIMESTAMPTZ`. Índice `(account_id, updated_at DESC)`; todas as operações filtram
pela conta autenticada/validada. `updated_at` também é o token de concorrência de edição.
Não há importação automática dos documentos históricos do PHP.

### Presenca publica (migration 0335)

`obs.public_sources`: id, label, domain, token_hash unico, enabled.
`obs.public_presence`: PK (source_id, session_id), FK para public_sources e last_seen indexado.
Fonte autenticada pelo token do servidor; leitura global exclusiva platform_admin.
Apenas identificadores anonimos, sem IP/URL/nome. Instalacao local pendente.
