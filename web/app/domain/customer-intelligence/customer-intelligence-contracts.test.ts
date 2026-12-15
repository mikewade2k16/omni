import { describe, expect, it } from 'vitest'
import { getAllowedWorkspaces } from '~/domain/utils/permissions'
import { classifyCustomerApiError } from './api-error'

describe('customer data frontend contracts', () => {
  it('opens the customer data workspace with its permission family', () => {
    expect(getAllowedWorkspaces('custom_role', ['customer_data.subjects.view'], true)).toContain(
      'customer_intelligence',
    )
    expect(
      getAllowedWorkspaces('custom_role', ['customer_intelligence.profile.view'], true),
    ).not.toContain('customer_intelligence')
    expect(getAllowedWorkspaces('custom_role', ['calendar.view'], true)).not.toContain(
      'customer_intelligence',
    )
  })

  it('classifies capability, authorization and hidden-scope failures safely', () => {
    expect(
      classifyCustomerApiError({
        statusCode: 403,
        data: { error: { reasonCode: 'permission_required' } },
      }).kind,
    ).toBe('forbidden')
    expect(
      classifyCustomerApiError({
        statusCode: 404,
        data: { error: { reasonCode: 'relationship_not_found' } },
      }).kind,
    ).toBe('not_found')
    expect(
      classifyCustomerApiError({
        statusCode: 403,
        data: { error: { reasonCode: 'customer_intelligence_module_disabled' } },
      }).kind,
    ).toBe('capability_off')
  })
})
