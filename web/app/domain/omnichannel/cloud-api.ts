// I/O da API oficial do WhatsApp. Segredos so vao (nunca voltam): a resposta traz apenas
// credentialsSet e, quando o back gera, o verify token UMA vez.
import type { ApiRequest } from '~/domain/omnichannel/config-api'
import type {
  CloudNumberHealth,
  CloudProviderKey,
  CloudTemplate,
  ConversationChannelState,
  ConversationTemplate,
  MetaCloudConfig,
  MetaCloudConfigInput,
} from '~/domain/omnichannel/cloud'

const WA = '/v1/omnichannel/tenant/whatsapp/instances'
const CONV = '/v1/omnichannel/conversations'

const inst = (id: string) => `${WA}/${encodeURIComponent(id)}`

export function fetchMetaCloud(api: ApiRequest, instanceId: string): Promise<MetaCloudConfig> {
  return api(`${inst(instanceId)}/meta-cloud`, { dedupe: false }) as Promise<MetaCloudConfig>
}

export function saveMetaCloud(
  api: ApiRequest,
  instanceId: string,
  input: MetaCloudConfigInput,
): Promise<MetaCloudConfig> {
  return api(`${inst(instanceId)}/meta-cloud`, {
    method: 'PUT',
    body: input,
  }) as Promise<MetaCloudConfig>
}

export function checkMetaCloud(api: ApiRequest, instanceId: string): Promise<CloudNumberHealth> {
  return api(`${inst(instanceId)}/meta-cloud/check`, {
    method: 'POST',
  }) as Promise<CloudNumberHealth>
}

export function registerMetaCloud(api: ApiRequest, instanceId: string, pin: string): Promise<void> {
  return api(`${inst(instanceId)}/meta-cloud/register`, {
    method: 'POST',
    body: { pin },
  }) as Promise<void>
}

export function subscribeMetaCloud(
  api: ApiRequest,
  instanceId: string,
): Promise<{ subscribed: boolean; webhookUrl: string }> {
  return api(`${inst(instanceId)}/meta-cloud/subscribe`, { method: 'POST' }) as Promise<{
    subscribed: boolean
    webhookUrl: string
  }>
}

export function switchInstanceProvider(
  api: ApiRequest,
  instanceId: string,
  provider: CloudProviderKey,
  expectedProvider: string,
): Promise<MetaCloudConfig> {
  return api(`${inst(instanceId)}/provider`, {
    method: 'POST',
    body: { provider, expectedProvider },
  }) as Promise<MetaCloudConfig>
}

export async function fetchCloudTemplates(
  api: ApiRequest,
  instanceId: string,
): Promise<CloudTemplate[]> {
  const res = (await api(`${inst(instanceId)}/templates`, { dedupe: false })) as {
    items?: CloudTemplate[]
  }
  return res?.items || []
}

export async function syncCloudTemplates(
  api: ApiRequest,
  instanceId: string,
): Promise<CloudTemplate[]> {
  const res = (await api(`${inst(instanceId)}/templates/sync`, { method: 'POST' })) as {
    items?: CloudTemplate[]
  }
  return res?.items || []
}

export function fetchChannelState(
  api: ApiRequest,
  conversationId: string,
): Promise<ConversationChannelState> {
  return api(`${CONV}/${encodeURIComponent(conversationId)}/channel-state`, {
    dedupe: false,
  }) as Promise<ConversationChannelState>
}

export async function fetchConversationTemplates(
  api: ApiRequest,
  conversationId: string,
): Promise<ConversationTemplate[]> {
  const res = (await api(`${CONV}/${encodeURIComponent(conversationId)}/templates`, {
    dedupe: false,
  })) as { items?: ConversationTemplate[] }
  return res?.items || []
}

// Envio de modelo: content e o texto ja renderizado (o que aparece no inbox e o cliente le).
export function sendTemplateMessage(
  api: ApiRequest,
  conversationId: string,
  template: ConversationTemplate,
  parameters: string[],
  content: string,
): Promise<unknown> {
  return api(`${CONV}/${encodeURIComponent(conversationId)}/messages`, {
    method: 'POST',
    body: {
      type: 'TEMPLATE',
      templateName: template.name,
      templateLanguage: template.language,
      templateParameters: parameters.slice(0, template.parameters).map((v) => v.trim()),
      content,
    },
  })
}
