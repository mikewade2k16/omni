<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import AppToggleSwitch from '~/components/ui/AppToggleSwitch.vue'
import ConfigAiAgentPlaybookConversation from '~/components/omnichannel/config/ConfigAiAgentPlaybookConversation.vue'
import ConfigAiAgentPlaybookActions from '~/components/omnichannel/config/ConfigAiAgentPlaybookActions.vue'
import ConfigAiAgentPlaybookSimulator from '~/components/omnichannel/config/ConfigAiAgentPlaybookSimulator.vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import {
  PLAYBOOK_RULE_LABEL,
  fetchCatalogSources,
  fetchDefaultPlaybook,
  playbookLabel,
  playbookProblem,
  type CatalogSource,
  type PlaybookConfig,
} from '~/domain/omnichannel/playbook'

// Livro de regras da versao (cerebro hibrido). Desligado = cerebro classico intacto.
// Tudo aqui e configuracao: mudar o fluxo nao exige codigo. Salva junto com a versao.
const model = defineModel<PlaybookConfig | null>({ required: true })
defineProps<{ agentId: string; versionId: string; disabled?: boolean }>()

const auth = useAuthStore()
const ui = useUiStore()
const runtimeConfig = useRuntimeConfig()
const api = createApiRequest(runtimeConfig, () => auth.accessToken)

const sources = ref<CatalogSource[]>([])
const loadingDefault = ref(false)
const problem = computed(() => playbookProblem(model.value))
const behaviorsText = computed({
  get: () => (model.value?.behaviors || []).join('\n'),
  set: (value: string) => {
    if (model.value) model.value.behaviors = value.split('\n')
  },
})

async function createFromDefault(): Promise<void> {
  loadingDefault.value = true
  try {
    model.value = await fetchDefaultPlaybook(api)
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível carregar o livro padrão.'))
  } finally {
    loadingDefault.value = false
  }
}

function move(index: number, delta: number): void {
  const list = model.value?.priorities
  if (!list) return
  const target = index + delta
  // "estagio" e sempre a ultima: nao sobe nem deixa nada passar dela.
  if (target < 0 || target >= list.length - 1 || index >= list.length - 1) return
  const [item] = list.splice(index, 1)
  list.splice(target, 0, item as string)
}

function removeRule(index: number): void {
  if (model.value && index < model.value.priorities.length - 1) {
    model.value.priorities.splice(index, 1)
  }
}

onMounted(async () => {
  try {
    sources.value = await fetchCatalogSources(api)
  } catch {
    sources.value = []
  }
})
</script>

<template>
  <details class="calendar-config__collapse">
    <summary class="calendar-config__collapse-head">
      Livro de regras (cérebro híbrido)
      {{ model ? (model.enabled ? '(ligado)' : '(desligado)') : '(não criado)' }}
    </summary>
    <div class="calendar-config__collapse-body cfg-pb">
      <p class="calendar-config__hint">
        Com o livro ligado, o código decide a próxima ação e a IA só entende a mensagem e escreve a
        resposta. Desligado, o agente segue no cérebro atual. Teste no simulador antes de ligar.
      </p>

      <AppPanelButton
        v-if="!model"
        variant="secondary"
        :disabled="disabled || loadingDefault"
        @click="createFromDefault"
      >
        Criar livro a partir do fluxograma padrão
      </AppPanelButton>

      <template v-else>
        <div class="cfg-pb__row">
          <AppToggleSwitch
            v-model="model.enabled"
            :disabled="disabled"
            :label="model.enabled ? 'Ligado no atendimento' : 'Só no simulador'"
          />
          <AppPanelButton variant="ghost" :disabled="disabled" @click="model = null">
            Remover livro
          </AppPanelButton>
        </div>
        <p v-if="model.enabled" class="calendar-config__hint">
          Ligado: as conversas atendidas por este agente seguem o livro.
        </p>

        <ConfigAiAgentPlaybookConversation v-model="model" :disabled="disabled" />

        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Catálogo consultado</span>
          <select
            v-model="model.catalogSourceId"
            class="calendar-config__input"
            :disabled="disabled"
          >
            <option value="">Sem catálogo</option>
            <option v-for="source in sources" :key="source.id" :value="source.id">
              {{ source.name }} ({{ source.kind === 'http' ? 'API' : `${source.itemCount} itens` }})
            </option>
          </select>
          <small class="calendar-config__hint">
            Cadastre catálogos na aba "Catálogos". Preço e estoque vêm só daqui.
          </small>
        </label>

        <div class="calendar-config__grid2">
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Tentativas antes de oferecer vendedor</span>
            <input
              v-model.number="model.maxAttempts"
              class="calendar-config__input"
              type="number"
              min="1"
              max="10"
              :disabled="disabled"
            />
          </label>
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Confiança mínima da leitura (0 a 1)</span>
            <input
              v-model.number="model.minConfidence"
              class="calendar-config__input"
              type="number"
              min="0"
              max="1"
              step="0.05"
              :disabled="disabled"
            />
          </label>
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Opções por mensagem</span>
            <input
              v-model.number="model.maxOptions"
              class="calendar-config__input"
              type="number"
              min="1"
              max="5"
              :disabled="disabled"
            />
          </label>
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Tamanho máximo da resposta</span>
            <input
              v-model.number="model.maxReplyChars"
              class="calendar-config__input"
              type="number"
              min="80"
              max="2000"
              :disabled="disabled"
            />
          </label>
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Prazo do vendedor (minutos)</span>
            <input
              v-model.number="model.sellerSlaMinutes"
              class="calendar-config__input"
              type="number"
              min="0"
              max="1440"
              :disabled="disabled"
            />
          </label>
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Modelo avançado (nível 2)</span>
            <input
              v-model.trim="model.advancedModel"
              class="calendar-config__input"
              type="text"
              placeholder="vazio = modelo da versão"
              :disabled="disabled"
            />
          </label>
        </div>

        <div class="calendar-config__grid2">
          <AppToggleSwitch
            v-model="model.discount.allowed"
            :disabled="disabled"
            label="IA pode oferecer desconto"
          />
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Desconto máximo (%)</span>
            <input
              v-model.number="model.discount.maxPercent"
              class="calendar-config__input"
              type="number"
              min="0"
              max="90"
              :disabled="disabled || !model.discount.allowed"
            />
          </label>
          <AppToggleSwitch
            v-model="model.closing.aiCanClose"
            :disabled="disabled"
            label="IA pode confirmar pedido"
          />
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">
              Valor máximo do pedido (0 = sem limite)
            </span>
            <input
              v-model.number="model.closing.maxOrderValue"
              class="calendar-config__input"
              type="number"
              min="0"
              :disabled="disabled || !model.closing.aiCanClose"
            />
          </label>
        </div>

        <section class="cfg-pb__block">
          <span class="calendar-config__field-label">
            Ordem das regras (a primeira que casar decide)
          </span>
          <ol class="cfg-pb__list">
            <li v-for="(rule, index) in model.priorities" :key="rule" class="cfg-pb__item">
              <span>{{ index + 1 }}. {{ playbookLabel(PLAYBOOK_RULE_LABEL, rule) }}</span>
              <span v-if="index < model.priorities.length - 1" class="cfg-pb__item-actions">
                <AppPanelButton
                  variant="ghost"
                  :disabled="disabled || index === 0"
                  @click="move(index, -1)"
                >
                  Subir
                </AppPanelButton>
                <AppPanelButton
                  variant="ghost"
                  :disabled="disabled || index >= model.priorities.length - 2"
                  @click="move(index, 1)"
                >
                  Descer
                </AppPanelButton>
                <AppPanelButton variant="ghost" :disabled="disabled" @click="removeRule(index)">
                  Tirar
                </AppPanelButton>
              </span>
              <small v-else class="calendar-config__hint">sempre a última</small>
            </li>
          </ol>
        </section>

        <section class="cfg-pb__block">
          <span class="calendar-config__field-label">Temperatura: pontos que o código soma</span>
          <div class="cfg-pb__scores">
            <label
              v-for="rule in model.scoring.rules"
              :key="`${rule.signal}-${rule.equals}`"
              class="cfg-pb__score"
            >
              <input
                v-model.number="rule.points"
                class="calendar-config__input"
                type="number"
                min="-100"
                max="100"
                :disabled="disabled"
              />
              <span>{{ rule.label || rule.signal }}</span>
            </label>
          </div>
          <div class="calendar-config__grid2">
            <label class="calendar-config__field">
              <span class="calendar-config__field-label">Frio a partir de</span>
              <input
                v-model.number="model.scoring.bands.cold"
                class="calendar-config__input"
                type="number"
                min="0"
                max="100"
                :disabled="disabled"
              />
            </label>
            <label class="calendar-config__field">
              <span class="calendar-config__field-label">Morno a partir de</span>
              <input
                v-model.number="model.scoring.bands.warm"
                class="calendar-config__input"
                type="number"
                min="0"
                max="100"
                :disabled="disabled"
              />
            </label>
            <label class="calendar-config__field">
              <span class="calendar-config__field-label">Quente a partir de</span>
              <input
                v-model.number="model.scoring.bands.hot"
                class="calendar-config__input"
                type="number"
                min="0"
                max="100"
                :disabled="disabled"
              />
            </label>
          </div>
        </section>

        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Comportamentos (um por linha)</span>
          <textarea
            v-model="behaviorsText"
            class="calendar-config__input calendar-config__textarea"
            :disabled="disabled"
          ></textarea>
        </label>

        <ConfigAiAgentPlaybookActions v-model="model.actions" :disabled="disabled" />

        <p v-if="problem" class="calendar-config__hint cfg-pb__warn">
          Livro de regras: {{ problem }}
        </p>

        <details class="cfg-pb__test">
          <summary class="calendar-config__field-label">Testar o livro (conversa simulada)</summary>
          <ConfigAiAgentPlaybookSimulator
            :agent-id="agentId"
            :version-id="versionId"
            :playbook="model"
            :disabled="disabled"
          />
        </details>
      </template>
    </div>
  </details>
</template>

<style scoped>
.cfg-pb {
  display: grid;
  gap: 0.75rem;
}

.cfg-pb__row,
.cfg-pb__item,
.cfg-pb__item-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
}

.cfg-pb__row,
.cfg-pb__item {
  justify-content: space-between;
}

.cfg-pb__block {
  display: grid;
  gap: 0.5rem;
}

.cfg-pb__list {
  display: grid;
  gap: 0.3rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.cfg-pb__item {
  padding: 0.35rem 0.55rem;
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2) / 0.5);
  font-size: 0.8rem;
}

.cfg-pb__scores {
  display: grid;
  gap: 0.3rem;
}

.cfg-pb__score {
  display: grid;
  grid-template-columns: 5rem 1fr;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.8rem;
}

.cfg-pb__test {
  display: grid;
  gap: 0.5rem;
}

.cfg-pb__test > summary {
  cursor: pointer;
}

.cfg-pb__warn {
  color: rgb(var(--warning));
}
</style>
