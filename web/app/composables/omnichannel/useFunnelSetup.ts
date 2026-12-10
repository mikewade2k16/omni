import { computed, ref } from 'vue'
import type { OmniAgent, OmniFunnelConfig } from '~/domain/omnichannel/config-types'
import { fetchAgent, fetchAgents, fetchAgentVersions } from '~/domain/omnichannel/config-api'
import { saveAgentConfiguration } from '~/domain/omnichannel/ai-configuration-api'
import { allFunnelFieldKeys, funnelConfigFromVersion } from '~/domain/omnichannel/funnel'
import { versionInputWithFunnel } from '~/domain/omnichannel/funnel-templates'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'

// Abre o editor do funil a partir do board e salva como nova versao do agente (copia da
// ativa, mudando so o funil). O Go valida o funil e a permissao omnichannel.agents.manage.
export function useFunnelSetup(onSaved: () => Promise<void> | void) {
  const auth = useAuthStore()
  const ui = useUiStore()
  const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)

  const canEdit = computed(() =>
    auth.effectivePermissionKeys.includes('omnichannel.agents.manage'),
  )
  const agents = ref<OmniAgent[]>([])
  const open = ref(false)
  const saving = ref(false)
  const agentId = ref('')
  const agentName = ref('')
  const config = ref<unknown>({})
  const savedKeys = ref<string[]>([])

  async function loadAgents(): Promise<void> {
    if (!canEdit.value) return
    try {
      agents.value = (await fetchAgents(api)).filter((agent) => agent.activeVersionId)
    } catch {
      agents.value = []
    }
  }

  async function activeVersion(id: string) {
    const agent = await fetchAgent(api, id)
    const versions = await fetchAgentVersions(api, id)
    const version = versions.find((item) => item.id === agent.activeVersionId)
    if (!version) throw new Error('Configure e salve o agente de IA antes de criar o funil.')
    return { agent, version, versions }
  }

  async function edit(id: string): Promise<void> {
    try {
      const { agent, version, versions } = await activeVersion(id)
      agentId.value = id
      agentName.value = agent.name
      config.value = version.funnelConfig || {}
      const keys = new Set<string>()
      for (const item of versions) {
        const cfg = funnelConfigFromVersion(item.funnelConfig)
        cfg.stages.forEach((stage) => keys.add(stage.key))
        allFunnelFieldKeys(cfg).forEach((key) => keys.add(key))
      }
      savedKeys.value = [...keys]
      open.value = true
    } catch (error) {
      ui.error(getApiErrorMessage(error, (error as Error)?.message || 'Não foi possível abrir o funil.'))
    }
  }

  async function save(cfg: OmniFunnelConfig): Promise<void> {
    if (!agentId.value || saving.value) return
    saving.value = true
    try {
      const { version } = await activeVersion(agentId.value)
      await saveAgentConfiguration(api, agentId.value, versionInputWithFunnel(version, cfg))
      open.value = false
      ui.success('Funil salvo. A IA já usa as novas etapas.')
      await onSaved()
    } catch (error) {
      ui.error(getApiErrorMessage(error, 'Não foi possível salvar o funil.'))
    } finally {
      saving.value = false
    }
  }

  return { canEdit, agents, open, saving, agentId, agentName, config, savedKeys, loadAgents, edit, save }
}
