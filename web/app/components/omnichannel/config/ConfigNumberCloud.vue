<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import ConfigNumberCloudForm from '~/components/omnichannel/config/ConfigNumberCloudForm.vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import {
  checkMetaCloud,
  fetchCloudTemplates,
  fetchMetaCloud,
  registerMetaCloud,
  saveMetaCloud,
  subscribeMetaCloud,
  switchInstanceProvider,
  syncCloudTemplates,
} from '~/domain/omnichannel/cloud-api'
import {
  qualityLabel,
  type CloudNumberHealth,
  type CloudTemplate,
  type MetaCloudConfig,
  type MetaCloudConfigInput,
} from '~/domain/omnichannel/cloud'

// API oficial do WhatsApp num numero, em passos curtos: 1 dados da Meta, 2 webhook,
// 3 testar, 4 PIN (so numero proprio), 5 modelos. A troca de API e um botao: a credencial do
// outro lado fica guardada e as conversas continuam as mesmas (o back garante).
const props = defineProps<{ instanceId: string; provider: string; disabled?: boolean }>()
const emit = defineEmits<{ changed: [] }>()

const auth = useAuthStore()
const ui = useUiStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)

const config = ref<MetaCloudConfig | null>(null)
const health = ref<CloudNumberHealth | null>(null)
const templates = ref<CloudTemplate[]>([])
const generatedToken = ref('')
const pin = ref('')
const busy = ref('')
const editing = ref(false)

const active = computed(() => props.provider === 'meta_whatsapp_cloud')
const configured = computed(() => Boolean(config.value?.configured))
const showForm = computed(() => editing.value || !configured.value)
const approved = computed(() => templates.value.filter((t) => t.status === 'APPROVED').length)
const webhookAddress = computed(() => config.value?.webhookUrl || config.value?.webhookPath || '')

async function load(): Promise<void> {
  try {
    config.value = await fetchMetaCloud(api, props.instanceId)
    if (config.value.configured) templates.value = await fetchCloudTemplates(api, props.instanceId)
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível carregar a API oficial deste número.'))
  }
}

async function run<T>(key: string, task: () => Promise<T>, fallback: string): Promise<T | null> {
  busy.value = key
  try {
    return await task()
  } catch (error) {
    ui.error(getApiErrorMessage(error, fallback))
    return null
  } finally {
    busy.value = ''
  }
}

async function save(input: MetaCloudConfigInput): Promise<void> {
  const saved = await run(
    'save',
    () => saveMetaCloud(api, props.instanceId, input),
    'Não foi possível salvar.',
  )
  if (!saved) return
  config.value = saved
  generatedToken.value = saved.generatedVerifyToken || generatedToken.value
  editing.value = false
  ui.success('Dados da Meta salvos. Agora teste a conexão.')
}

async function check(): Promise<void> {
  const result = await run(
    'check',
    () => checkMetaCloud(api, props.instanceId),
    'A Meta não respondeu.',
  )
  if (result) {
    health.value = result
    ui.success('Conexão com a Meta funcionando.')
  }
}

async function register(): Promise<void> {
  if (!/^\d{6}$/.test(pin.value)) return
  const ok = await run(
    'register',
    () => registerMetaCloud(api, props.instanceId, pin.value),
    'Registro recusado.',
  )
  if (ok !== null) {
    pin.value = ''
    ui.success('Número registrado na API oficial.')
  }
}

async function subscribe(): Promise<void> {
  const ok = await run(
    'subscribe',
    () => subscribeMetaCloud(api, props.instanceId),
    'Não foi possível ligar o webhook.',
  )
  if (ok) ui.success('Webhook ligado: as mensagens deste número passam a chegar no Omni.')
}

async function sync(): Promise<void> {
  const items = await run(
    'sync',
    () => syncCloudTemplates(api, props.instanceId),
    'Não foi possível sincronizar.',
  )
  if (items) {
    templates.value = items
    ui.success(`${items.length} modelo(s) sincronizado(s).`)
  }
}

async function copy(value: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(value)
    ui.success('Copiado.')
  } catch {
    ui.error('Não foi possível copiar. Selecione e copie manualmente.')
  }
}

async function switchTo(target: 'meta_whatsapp_cloud' | 'evolution'): Promise<void> {
  const toCloud = target === 'meta_whatsapp_cloud'
  const confirmation = (await ui.confirm({
    title: toCloud ? 'Usar a API oficial neste número?' : 'Voltar para o WhatsApp por QR?',
    message: toCloud
      ? 'Envios e recebimentos passam a usar a API oficial da Meta. As conversas continuam as mesmas e a conexão por QR fica guardada para voltar quando quiser. O mesmo número não pode estar nas duas ao mesmo tempo.'
      : 'Envios e recebimentos voltam para a conexão por QR. Os dados da API oficial ficam guardados para voltar com um clique.',
    confirmLabel: toCloud ? 'Usar API oficial' : 'Voltar para QR',
    cancelLabel: 'Cancelar',
  })) as { confirmed?: boolean }
  if (!confirmation.confirmed) return
  const result = await run(
    'switch',
    () => switchInstanceProvider(api, props.instanceId, target, props.provider),
    'Não foi possível trocar a API.',
  )
  if (result) {
    config.value = result
    ui.success(toCloud ? 'API oficial ativada.' : 'Conexão por QR ativada.')
    emit('changed')
  }
}

onMounted(() => void load())
</script>

<template>
  <div class="ccl">
    <header class="ccl__head">
      <span class="ccl__badge" :class="active ? 'is-on' : configured ? 'is-ready' : ''">
        {{ active ? 'Em uso' : configured ? 'Pronta para ativar' : 'Não configurada' }}
      </span>
      <UButton
        v-if="configured && !editing"
        size="xs"
        color="neutral"
        variant="ghost"
        icon="i-lucide-pencil"
        label="Editar dados"
        @click="editing = true"
      />
    </header>

    <ConfigNumberCloudForm
      v-if="showForm"
      :config="config"
      :saving="busy === 'save'"
      :disabled="disabled"
      @save="save"
    />

    <template v-if="configured && !editing">
      <ol class="ccl__steps">
        <li class="ccl__step">
          <div class="ccl__step-head">
            <strong>Webhook</strong>
            <span>endereço para a Meta entregar as mensagens</span>
          </div>
          <div class="ccl__copy">
            <code>{{ webhookAddress }}</code>
            <UButton
              size="xs"
              color="neutral"
              variant="soft"
              icon="i-lucide-copy"
              @click="copy(webhookAddress)"
            />
          </div>
          <p v-if="!config?.webhookUrl" class="ccl__warn">
            Falta o endereço público (OMNI_PUBLIC_WEBHOOK_BASE_URL). No computador, use um túnel
            https; no servidor, o domínio da API.
          </p>
          <div v-if="generatedToken" class="ccl__copy">
            <span class="ccl__label">Verify token</span>
            <code>{{ generatedToken }}</code>
            <UButton
              size="xs"
              color="neutral"
              variant="soft"
              icon="i-lucide-copy"
              @click="copy(generatedToken)"
            />
          </div>
          <UButton
            size="sm"
            color="neutral"
            variant="outline"
            icon="i-lucide-webhook"
            label="Ligar webhook automaticamente"
            :loading="busy === 'subscribe'"
            :disabled="disabled || (config?.webhookMode === 'waba_override' && !config?.webhookUrl)"
            @click="subscribe"
          />
        </li>

        <li class="ccl__step">
          <div class="ccl__step-head">
            <strong>Testar conexão</strong>
            <span>confere o token e o número na Meta</span>
          </div>
          <dl v-if="health" class="ccl__health">
            <div>
              <dt>Número</dt>
              <dd>{{ health.displayPhoneNumber || '—' }}</dd>
            </div>
            <div>
              <dt>Nome verificado</dt>
              <dd>{{ health.verifiedName || '—' }}</dd>
            </div>
            <div>
              <dt>Qualidade</dt>
              <dd>{{ qualityLabel(health.qualityRating) }}</dd>
            </div>
            <div>
              <dt>Situação</dt>
              <dd>{{ health.status || health.codeVerificationStatus || '—' }}</dd>
            </div>
          </dl>
          <UButton
            size="sm"
            color="neutral"
            variant="outline"
            icon="i-lucide-plug-zap"
            label="Testar conexão"
            :loading="busy === 'check'"
            :disabled="disabled"
            @click="check"
          />
        </li>

        <li class="ccl__step">
          <div class="ccl__step-head">
            <strong>Registrar com PIN</strong>
            <span>só para número próprio; o número de teste da Meta já vem pronto</span>
          </div>
          <div class="ccl__inline">
            <UInput
              v-model="pin"
              type="password"
              inputmode="numeric"
              maxlength="6"
              placeholder="PIN de 6 dígitos"
              :disabled="disabled"
            />
            <UButton
              size="sm"
              color="neutral"
              variant="outline"
              label="Registrar"
              :loading="busy === 'register'"
              :disabled="disabled || !/^\d{6}$/.test(pin)"
              @click="register"
            />
          </div>
        </li>

        <li class="ccl__step">
          <div class="ccl__step-head">
            <strong>Modelos de mensagem</strong>
            <span>
              {{ approved }} aprovado(s) de {{ templates.length }} · usados fora da janela de 24 h
            </span>
          </div>
          <UButton
            size="sm"
            color="neutral"
            variant="outline"
            icon="i-lucide-refresh-cw"
            label="Sincronizar modelos"
            :loading="busy === 'sync'"
            :disabled="disabled"
            @click="sync"
          />
        </li>
      </ol>

      <div class="ccl__switch">
        <AppPanelButton
          v-if="!active"
          variant="primary"
          :disabled="disabled || busy === 'switch'"
          @click="switchTo('meta_whatsapp_cloud')"
        >
          <UIcon name="i-lucide-badge-check" />
          {{ busy === 'switch' ? 'Trocando…' : 'Usar a API oficial neste número' }}
        </AppPanelButton>
        <UButton
          v-else
          color="neutral"
          variant="ghost"
          icon="i-lucide-qr-code"
          label="Voltar para o WhatsApp por QR"
          :loading="busy === 'switch'"
          :disabled="disabled"
          @click="switchTo('evolution')"
        />
      </div>
    </template>
  </div>
</template>

<style scoped>
.ccl {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ccl__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.ccl__badge {
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  background: var(--ui-bg-elevated);
  color: var(--ui-text-muted);
}

.ccl__badge.is-on {
  background: color-mix(in srgb, var(--ui-success) 16%, transparent);
  color: var(--ui-success);
}

.ccl__badge.is-ready {
  background: color-mix(in srgb, var(--ui-primary) 14%, transparent);
  color: var(--ui-primary);
}

.ccl__steps {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.ccl__step {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--ui-border);
  border-radius: 10px;
}

.ccl__step-head {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.ccl__step-head strong {
  font-size: 13px;
}

.ccl__step-head span,
.ccl__label {
  font-size: 12px;
  color: var(--ui-text-muted);
}

.ccl__copy {
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
}

.ccl__copy code {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: 4px 8px;
  border-radius: 6px;
  background: var(--ui-bg-elevated);
  font-size: 12px;
}

.ccl__warn {
  margin: 0;
  font-size: 12px;
  color: var(--ui-warning);
}

.ccl__health {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 8px;
  width: 100%;
  margin: 0;
}

.ccl__health dt {
  font-size: 11px;
  color: var(--ui-text-muted);
}

.ccl__health dd {
  margin: 0;
  font-size: 13px;
}

.ccl__inline {
  display: flex;
  gap: 8px;
}

.ccl__switch {
  display: flex;
  justify-content: flex-end;
}
</style>
