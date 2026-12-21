<script setup lang="ts">
import {
  OmniInputsOmniMoneyInput as OmniMoneyInput,
  InputsOmniSelectMenuInput as OmniSelectMenuInput,
} from '#components'
// Contas fixas da configuração Finance (cadastro, composição, vencimento e lembrete).
// Separado do FinanceConfigPanel; usa o mesmo editor injetado.
import { FINANCE_CONFIG_KEY } from '../../composables/useFinanceConfigEditor'
import { formatMoney, KIND_OPTIONS } from '../../utils/finance-helpers'

import FinanceFixedAccountDue from './FinanceFixedAccountDue.vue'
import FinanceReminderEmailsConfig from './FinanceReminderEmailsConfig.vue'

const {
  configDraft,
  editingFixedId,
  fixedEditDraft,
  newFixed,
  categoryConfigOptions,
  resolveCategoryNameById,
  queueConfigPersist,
  addFixedAccount,
  startEditFixed,
  finishEditFixed,
  cancelEditFixed,
  removeFixedAccount,
  addFixedMember,
  removeFixedMember,
  updateFixedAmountFromMembers,
} = inject(FINANCE_CONFIG_KEY)!
</script>

<template>
  <UCollapsible :default-open="false" class="finances-config__collapsible">
    <template #default="{ open }">
      <div class="finances-config__collapsible-trigger">
        <div class="min-w-0">
          <p class="text-sm font-semibold">Contas fixas</p>
          <p class="text-xs text-[rgb(var(--muted))]">
            Cadastre custos/receitas recorrentes e composicao detalhada.
          </p>
        </div>
        <div class="flex items-center gap-2">
          <UBadge class="finances-config__counter-badge" color="neutral" variant="soft">
            {{ configDraft.fixedAccounts.length }} itens
          </UBadge>
          <UIcon :name="open ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'" class="size-4" />
        </div>
      </div>
    </template>

    <template #content>
      <div class="finances-config__collapsible-content space-y-2">
        <FinanceReminderEmailsConfig />
        <div class="grid gap-2 md:grid-cols-[minmax(0,1fr)_130px_170px]">
          <UInput
            v-model="newFixed.name"
            class="finances-config__input finances-config__input--fixed-name"
            placeholder="Nome da conta fixa"
          />
          <OmniSelectMenuInput
            v-model="newFixed.kind"
            class="finances-config__input finances-config__input--fixed-kind"
            :items="KIND_OPTIONS"
            item-display-mode="text"
            :searchable="false"
            :creatable="false"
            :clear="false"
            :badge-mode="true"
            option-edit-mode="none"
            color="neutral"
            variant="none"
            :highlight="false"
          />
          <OmniSelectMenuInput
            v-model="newFixed.categoryId"
            :items="categoryConfigOptions"
            placeholder="Categoria"
            searchable
            clear
            item-display-mode="text"
            :badge-mode="true"
            option-edit-mode="color"
            color="neutral"
            variant="none"
            :highlight="false"
          />
        </div>
        <div class="grid gap-2 md:grid-cols-[180px_minmax(0,1fr)]">
          <OmniMoneyInput v-model="newFixed.defaultAmount" />
          <UInput
            v-model="newFixed.notes"
            class="finances-config__input finances-config__input--fixed-notes"
            placeholder="Observacao (opcional)"
          />
        </div>
        <div class="flex justify-end">
          <UButton
            class="finances-config__action finances-config__action--add-fixed"
            icon="i-lucide-plus"
            size="sm"
            @click="addFixedAccount"
          >
            Adicionar conta fixa
          </UButton>
        </div>
      </div>

      <div class="mt-3 space-y-3">
        <UCollapsible
          v-for="account in configDraft.fixedAccounts"
          :key="account.id"
          class="finances-config__fixed-collapsible"
          :default-open="false"
        >
          <template #default="{ open }">
            <div class="finances-config__collapsible-trigger">
              <div class="min-w-0">
                <p class="truncate text-sm font-semibold">{{ account.name }}</p>
                <p class="text-xs text-[rgb(var(--muted))]">
                  {{ formatMoney(account.defaultAmount) }}
                </p>
              </div>
              <div class="flex items-center gap-1">
                <UBadge
                  class="finances-config__fixed-badge finances-config__fixed-badge--count"
                  color="neutral"
                  variant="soft"
                  size="xs"
                >
                  {{ account.members.length }} itens
                </UBadge>
                <UBadge
                  class="finances-config__fixed-badge finances-config__fixed-badge--kind"
                  color="neutral"
                  variant="soft"
                  size="xs"
                >
                  {{ account.kind }}
                </UBadge>
                <UBadge
                  class="finances-config__fixed-badge finances-config__fixed-badge--category"
                  color="neutral"
                  variant="soft"
                  size="xs"
                >
                  {{ resolveCategoryNameById(account.categoryId) || 'Sem categoria' }}
                </UBadge>
                <UBadge
                  v-if="account.dueDay"
                  class="finances-config__fixed-badge finances-config__fixed-badge--due"
                  :color="account.remind ? 'info' : 'neutral'"
                  variant="soft"
                  size="xs"
                >
                  dia {{ account.dueDay }}
                </UBadge>
                <UButton
                  icon="i-lucide-pencil"
                  color="neutral"
                  variant="ghost"
                  size="xs"
                  class="finances-config__action finances-config__action--edit-fixed"
                  @click.stop="startEditFixed(account.id)"
                />
                <UButton
                  icon="i-lucide-trash-2"
                  color="error"
                  variant="ghost"
                  size="xs"
                  class="finances-config__action finances-config__action--remove-fixed"
                  @click.stop="removeFixedAccount(account.id)"
                />
                <UIcon
                  :name="open ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'"
                  class="size-4"
                />
              </div>
            </div>
          </template>

          <template #content>
            <div class="finances-config__collapsible-content space-y-2">
              <template v-if="editingFixedId === account.id">
                <div class="grid gap-2 md:grid-cols-[minmax(0,1fr)_130px_170px]">
                  <UInput
                    v-model="fixedEditDraft.name"
                    class="finances-config__input finances-config__input--fixed-edit-name"
                    placeholder="Nome da conta fixa"
                  />
                  <OmniSelectMenuInput
                    v-model="fixedEditDraft.kind"
                    class="finances-config__input finances-config__input--fixed-edit-kind"
                    :items="KIND_OPTIONS"
                    item-display-mode="text"
                    :searchable="false"
                    :creatable="false"
                    :clear="false"
                    :badge-mode="true"
                    option-edit-mode="none"
                    color="neutral"
                    variant="none"
                    :highlight="false"
                  />
                  <OmniSelectMenuInput
                    v-model="fixedEditDraft.categoryId"
                    :items="categoryConfigOptions"
                    placeholder="Categoria"
                    searchable
                    clear
                    item-display-mode="text"
                    :badge-mode="true"
                    option-edit-mode="color"
                    color="neutral"
                    variant="none"
                    :highlight="false"
                  />
                </div>
                <div class="flex justify-end gap-1">
                  <UButton
                    size="xs"
                    color="neutral"
                    variant="soft"
                    class="finances-config__action finances-config__action--save-fixed"
                    @click="finishEditFixed"
                  >
                    Salvar
                  </UButton>
                  <UButton
                    size="xs"
                    color="neutral"
                    variant="ghost"
                    class="finances-config__action finances-config__action--cancel-fixed"
                    @click="cancelEditFixed"
                  >
                    Cancelar
                  </UButton>
                </div>
              </template>

              <div class="grid gap-2 md:grid-cols-[180px_minmax(0,1fr)]">
                <OmniMoneyInput
                  v-model="account.defaultAmount"
                  @update:model-value="queueConfigPersist"
                />
                <UInput
                  v-model="account.notes"
                  class="finances-config__input finances-config__input--fixed-account-notes"
                  placeholder="Observacao da conta fixa"
                  @update:model-value="queueConfigPersist"
                />
              </div>
              <FinanceFixedAccountDue :account-id="account.id" />

              <div class="finances-config__details">
                <p class="finances-config__details-summary">Composicao (ex.: folha salarial)</p>
                <div class="space-y-2 pt-2">
                  <div
                    v-for="member in account.members"
                    :key="member.id"
                    class="grid gap-2 md:grid-cols-[minmax(0,1fr)_160px_auto]"
                  >
                    <UInput
                      v-model="member.name"
                      class="finances-config__input finances-config__input--fixed-member-name"
                      placeholder="Pessoa/item"
                      @update:model-value="queueConfigPersist"
                    />
                    <OmniMoneyInput
                      v-model="member.amount"
                      @update:model-value="
                        updateFixedAmountFromMembers(account, {
                          preserveWhenEmpty: true,
                          persist: true,
                        })
                      "
                    />
                    <UButton
                      icon="i-lucide-x"
                      color="error"
                      variant="ghost"
                      size="xs"
                      class="finances-config__action finances-config__action--remove-fixed-member"
                      @click="removeFixedMember(account, member.id)"
                    />
                  </div>
                  <div class="flex justify-start">
                    <UButton
                      icon="i-lucide-plus"
                      size="xs"
                      color="neutral"
                      variant="soft"
                      class="finances-config__action finances-config__action--add-fixed-member"
                      @click.stop="addFixedMember(account)"
                    >
                      Adicionar item
                    </UButton>
                  </div>
                </div>
              </div>
            </div>
          </template>
        </UCollapsible>
      </div>
    </template>
  </UCollapsible>
</template>
