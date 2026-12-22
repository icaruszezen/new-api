/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { AxiosError, AxiosHeaders } from 'axios'
import {
  Children,
  isValidElement,
  type ReactElement,
  type ReactNode,
} from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import * as serverErrorModule from '@/lib/handle-server-error'

import * as odApi from '../api'
import { ODConfigPage } from '../index'

vi.mock('@tanstack/react-router', () => ({
  Link: ({
    children,
    to,
    params,
    search,
    ...rest
  }: {
    children?: React.ReactNode
    to?: string
    params?: Record<string, string>
    search?: Record<string, string>
  }) => {
    let href = to ?? ''
    if (params) {
      for (const [k, v] of Object.entries(params)) {
        href = href.replace(`$${k}`, v)
      }
    }
    if (search && Object.keys(search).length > 0) {
      const qs = new URLSearchParams(search).toString()
      href = `${href}?${qs}`
    }
    return (
      <a href={href} {...rest}>
        {children}
      </a>
    )
  },
}))

vi.mock('@/components/layout', () => {
  type SlotProps = { children?: ReactNode }
  const Title = (_props: SlotProps) => null
  const Actions = (_props: SlotProps) => null
  const Content = (_props: SlotProps) => null
  const SectionPageLayout = ({ children }: SlotProps) => {
    let title: ReactNode = null
    let actions: ReactNode = null
    let content: ReactNode = null
    Children.forEach(children, (node) => {
      if (!isValidElement(node)) return
      const child = node as ReactElement<SlotProps>
      if (child.type === Title) title = child.props.children
      else if (child.type === Actions) actions = child.props.children
      else if (child.type === Content) content = child.props.children
    })
    return (
      <div>
        <h1>{title}</h1>
        <div>{actions}</div>
        <div>{content}</div>
      </div>
    )
  }
  SectionPageLayout.Title = Title
  SectionPageLayout.Actions = Actions
  SectionPageLayout.Content = Content
  return { SectionPageLayout }
})

const mockConfig: odApi.ODConfigView = {
  enabled: true,
  base_url: 'https://amr-link.open-design.ai',
  key_count: 1,
  masked_keys: ['sk-amr-demo...1234'],
  proxy: '',
  managed_channel_id: 12,
  managed_channel_status: 1,
  channel_priority: 5,
  channel_weight: 0,
  drift_check_enabled: true,
  drift_check_interval_min: 360,
  drift_threshold_pct: 1.0,
  last_catalog_sync_at: 1734480000,
  last_drift_check_at: 1734480000,
  updated_at: 1734480000,
  enabled_model_count: 1,
  drifted_model_count: 1,
  drifted_models: ['kling-4.5-preview'],
}

const mockModelsData: odApi.ODModelsListData = {
  models: [
    {
      id: 1,
      upstream_model: 'kling-4.5-preview',
      public_model: 'kling-4.5-preview',
      display_name: 'Kling 4.5 Preview',
      media_kind: 'video',
      adapter_supported: true,
      enabled: true,
      groups: ['default', 'vip'],
      billing_mode: 'markup',
      markup_multiplier: 1.25,
      site_pricing: { '480p': 0.0588, '1080p': 0.2198 },
      upstream_pricing: {
        '480p': {
          spec_key: '480p',
          label: '480p',
          unit: 'second',
          usd: 0.0588,
          credits: 588,
          waiver_applied: false,
        },
        '1080p': {
          spec_key: '1080p',
          label: '1080p',
          unit: 'second',
          usd: 0.2198,
          credits: 2198,
          waiver_applied: false,
        },
      },
      capabilities: {
        resolutions: ['480p', '1080p'],
        min_duration: 3,
        max_duration: 45,
        max_input_images: 2,
        native_audio: true,
      },
      probe_specs: [
        { spec_key: '480p', label: '480p', unit: 'second', payload: {} },
        { spec_key: '1080p', label: '1080p', unit: 'second', payload: {} },
      ],
      base_price_spec_key: '1080p',
      has_price_drift: true,
      price_drift: {
        '1080p': { old: 0.2083, new: 0.2198, pct: 5.52 },
      },
      last_price_probe_at: 1734480000,
      updated_at: 1734480000,
    },
    {
      id: 2,
      upstream_model: 'seedream-5.5',
      public_model: 'seedream-5.5',
      display_name: 'Seedream 5.5',
      media_kind: 'image',
      adapter_supported: false,
      enabled: false,
      groups: ['default'],
      billing_mode: 'markup',
      markup_multiplier: 1.2,
      site_pricing: {},
      upstream_pricing: {},
      capabilities: {},
      has_price_drift: false,
      price_drift: {},
      last_price_probe_at: 0,
      updated_at: 1734480000,
    },
  ],
  available_groups: ['default', 'vip'],
  group_ratios: { default: 1, vip: 0.8 },
}

function renderWithQueryClient(ui: React.ReactElement) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

describe('ODConfigPage', () => {
  beforeEach(() => {
    vi.spyOn(odApi, 'getODConfig').mockResolvedValue(mockConfig)
    vi.spyOn(odApi, 'listODModels').mockResolvedValue(mockModelsData)
    vi.spyOn(odApi, 'listODPriceSnapshots').mockResolvedValue([])
    vi.spyOn(odApi, 'simulateODPricing').mockResolvedValue({
      success: true,
      message: '',
      data: {
        upstream_model: 'kling-4.5-preview',
        public_model: 'kling-4.5-preview',
        resolution: '1080p',
        duration: 10,
        group: 'default',
        group_ratio: 1,
        base_price_usd: 0.2198,
        resolution_ratio: 1,
        upstream_unit_usd: 0.2198,
        upstream_cost_usd: 2.198,
        site_unit_usd: 0.2198,
        site_charge_quota: 1099000,
        site_charge_usd: 2.198,
        profit_usd: 0,
        profit_margin_pct: 0,
        quota_per_unit: 500000,
      },
    })
    vi.spyOn(odApi, 'getODOverview').mockResolvedValue({
      managed_channel_id: 12,
      start_timestamp: 1734000000,
      end_timestamp: 1734480000,
      total_tasks: 2,
      succeeded_tasks: 1,
      failed_tasks: 1,
      in_progress_tasks: 0,
      success_rate_pct: 50,
      total_revenue_quota: 500000,
      total_revenue_usd: 1.0,
      estimated_upstream_cost_usd: 0.588,
      estimated_profit_usd: 0.412,
      estimated_margin_pct: 41.2,
      month_estimated_cost_usd: 0.588,
      monthly_budget_reference_usd: 1200,
      breakdown: [],
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  test('renders masked keys, drift alert banner, and jumps to pricing tab on Review Pricing click', async () => {
    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    const reviewBtn = screen.getByRole('button', { name: /Review Pricing/i })
    fireEvent.click(reviewBtn)

    await waitFor(() => {
      expect(
        screen.getByRole('button', { name: /Fetch Live OD Pricing/i })
      ).toBeInTheDocument()
    })
  })

  test('disables toggle and configure button for unsupported Phase 2 models on Models tab', async () => {
    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Models & Groups/i }))

    await waitFor(() => {
      expect(
        screen.getByRole('switch', { name: /Toggle kling-4\.5-preview/i })
      ).toBeInTheDocument()
      expect(
        screen.getByRole('switch', { name: /Toggle seedream-5\.5/i })
      ).toBeInTheDocument()
    })

    const supportedToggle = screen.getByRole('switch', {
      name: /Toggle kling-4\.5-preview/i,
    })
    const unsupportedToggle = screen.getByRole('switch', {
      name: /Toggle seedream-5\.5/i,
    })
    expect(supportedToggle).not.toHaveAttribute('aria-disabled', 'true')
    expect(supportedToggle).not.toBeDisabled()
    expect(unsupportedToggle).toHaveAttribute('aria-disabled', 'true')
  })

  test('applies markup multiplier from live upstream costs on Pricing tab', async () => {
    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Live Pricing & Rates/i }))

    await waitFor(() => {
      expect(
        screen.getByRole('button', { name: /Apply from Live Cost/i })
      ).toBeInTheDocument()
    })

    const multInput = screen.getByLabelText(/Multiplier/i)
    fireEvent.change(multInput, { target: { value: '1.5' } })
    fireEvent.click(
      screen.getByRole('button', { name: /Apply from Live Cost/i })
    )

    const input480 = screen.getByLabelText(
      /480p Site Rate/i
    ) as HTMLInputElement
    const input1080 = screen.getByLabelText(
      /1080p Site Rate/i
    ) as HTMLInputElement
    // 0.0588 * 1.5 = 0.0882, 0.2198 * 1.5 = 0.3297
    expect(input480.value).toBe('0.0882')
    expect(input1080.value).toBe('0.3297')
  })

  test('renders retryable error alert instead of infinite skeleton when config request fails', async () => {
    vi.spyOn(odApi, 'getODConfig').mockRejectedValueOnce(
      new Error('backend unreachable')
    )

    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('backend unreachable')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Retry/i })).toBeInTheDocument()
    })
  })

  test('shows disabled-key recovery action when disabled_key_count > 0', async () => {
    vi.spyOn(odApi, 'getODConfig').mockResolvedValue({
      ...mockConfig,
      key_count: 2,
      disabled_key_count: 1,
      masked_keys: ['sk-amr-aaa...1111', 'sk-amr-bbb...2222'],
    })
    const updateSpy = vi.spyOn(odApi, 'updateODConfig').mockResolvedValue({
      success: true,
      message: '',
      data: {
        config: { ...mockConfig, disabled_key_count: 0 },
        sync: {
          managed_channel_id: 12,
          managed_channel_status: 1,
          enabled_model_count: 1,
          ability_count: 2,
          synced_prices: { 'kling-4.5-preview': 0.2198 },
        },
      },
    })

    renderWithQueryClient(<ODConfigPage />)

    const resetBtn = await screen.findByRole('button', {
      name: /Re-enable 1 disabled key/i,
    })
    fireEvent.click(resetBtn)

    await waitFor(() => {
      expect(updateSpy).toHaveBeenCalledWith({ reset_key_status: true })
    })
  })

  test('passes managed channel filter on View Task Logs link and toggles Custom Range inputs on Overview tab', async () => {
    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /OD Overview/i }))

    await waitFor(() => {
      const logsLink = screen.getByRole('link', {
        name: /View Task Logs/i,
      })
      expect(logsLink).toHaveAttribute('href', '/usage-logs/task?channel=12')
    })

    fireEvent.click(screen.getByRole('button', { name: /Custom Range/i }))
    expect(screen.getByLabelText(/Start Date/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/End Date/i)).toBeInTheDocument()
  })

  test('rejects zero or out-of-range markup multiplier locally instead of coercing or submitting', async () => {
    const updateSpy = vi.spyOn(odApi, 'updateODModel')

    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Live Pricing & Rates/i }))

    const multInput = await screen.findByLabelText(/Multiplier \(x\)/i)
    const saveBtn = screen.getByRole('button', {
      name: /Save Site Pricing & Sync/i,
    })

    fireEvent.change(multInput, { target: { value: '0' } })
    fireEvent.click(saveBtn)
    await waitFor(() => {
      expect(updateSpy).not.toHaveBeenCalled()
    })

    fireEvent.change(multInput, { target: { value: '1001' } })
    fireEvent.click(saveBtn)
    await waitFor(() => {
      expect(updateSpy).not.toHaveBeenCalled()
    })
  })

  test('preserves unsaved site pricing draft when live pricing probe refreshes updated_at', async () => {
    const refreshedModelsData: odApi.ODModelsListData = {
      ...mockModelsData,
      models: [
        {
          ...mockModelsData.models[0],
          updated_at: mockModelsData.models[0].updated_at + 100,
          last_price_probe_at:
            mockModelsData.models[0].last_price_probe_at + 100,
        },
        mockModelsData.models[1],
      ],
    }
    const listSpy = vi
      .spyOn(odApi, 'listODModels')
      .mockResolvedValueOnce(mockModelsData)
      .mockResolvedValueOnce(refreshedModelsData)
    vi.spyOn(odApi, 'probeODPricing').mockResolvedValueOnce({
      success: true,
      message: '',
      data: [],
    })

    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Live Pricing & Rates/i }))

    const input480 = (await screen.findByLabelText(
      /480p Site Rate/i
    )) as HTMLInputElement
    fireEvent.change(input480, { target: { value: '0.0999' } })
    expect(input480.value).toBe('0.0999')

    fireEvent.click(
      screen.getByRole('button', { name: /Fetch Live OD Pricing/i })
    )

    await waitFor(() => {
      expect(listSpy).toHaveBeenCalledTimes(2)
    })
    expect(input480.value).toBe('0.0999')
  })

  test('rejects site rate above 10000 and channel weight above 100000 locally', async () => {
    const updateModelSpy = vi.spyOn(odApi, 'updateODModel')
    const updateConfigSpy = vi.spyOn(odApi, 'updateODConfig')

    renderWithQueryClient(<ODConfigPage />)

    const weightInput = (await screen.findByLabelText(
      /Channel Weight/i
    )) as HTMLInputElement
    fireEvent.change(weightInput, { target: { value: '100001' } })
    fireEvent.click(
      screen.getByRole('button', { name: /Save & Sync Managed Channel/i })
    )
    await waitFor(() => {
      expect(updateConfigSpy).not.toHaveBeenCalled()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Live Pricing & Rates/i }))
    const input480 = (await screen.findByLabelText(
      /480p Site Rate/i
    )) as HTMLInputElement
    fireEvent.change(input480, { target: { value: '10001' } })
    fireEvent.click(
      screen.getByRole('button', { name: /Save Site Pricing & Sync/i })
    )
    await waitFor(() => {
      expect(updateModelSpy).not.toHaveBeenCalled()
    })
  })

  test('renders retryable error alerts instead of infinite skeletons when models or overview fail', async () => {
    vi.spyOn(odApi, 'listODModels').mockRejectedValueOnce(
      new Error('models query failed')
    )
    vi.spyOn(odApi, 'getODOverview').mockRejectedValueOnce(
      new Error('overview query failed')
    )

    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Models & Groups/i }))
    await waitFor(() => {
      expect(screen.getByText('models query failed')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /OD Overview/i }))
    await waitFor(() => {
      expect(screen.getByText('overview query failed')).toBeInTheDocument()
    })
  })

  test('exposes legacy assigned model group not in available_groups inside Configure sheet', async () => {
    vi.spyOn(odApi, 'listODModels').mockResolvedValueOnce({
      ...mockModelsData,
      models: [
        {
          ...mockModelsData.models[0],
          groups: ['default', 'legacy-vip'],
        },
      ],
      available_groups: ['default', 'vip'],
    })

    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Models & Groups/i }))
    const configureBtn = await screen.findByRole('button', {
      name: /Configure/i,
    })
    fireEvent.click(configureBtn)

    const legacyCheckbox = await screen.findByRole('checkbox', {
      name: /legacy-vip/i,
    })
    expect(legacyCheckbox).toBeInTheDocument()
    // Unchecking a legacy group must keep the checkbox visible so the user can re-check it before saving.
    fireEvent.click(legacyCheckbox)
    expect(
      screen.getByRole('checkbox', { name: /legacy-vip/i })
    ).toBeInTheDocument()
  })

  test('preserves unsaved ConnectionTab edits when background config refetch bumps updated_at', async () => {
    const getConfigSpy = vi
      .spyOn(odApi, 'getODConfig')
      .mockResolvedValueOnce(mockConfig)
      .mockResolvedValueOnce({
        ...mockConfig,
        updated_at: mockConfig.updated_at + 120,
        last_catalog_sync_at: mockConfig.last_catalog_sync_at + 120,
      })
    vi.spyOn(odApi, 'syncODManagedChannel').mockResolvedValueOnce({
      success: true,
      message: '',
      data: {
        managed_channel_id: 9,
        managed_channel_status: 1,
        enabled_model_count: 1,
        ability_count: 2,
        synced_prices: { 'kling-4.5-preview': 0.2638 },
      },
    })

    renderWithQueryClient(<ODConfigPage />)

    const proxyInput = (await screen.findByLabelText(
      /Proxy URL/i
    )) as HTMLInputElement
    fireEvent.change(proxyInput, { target: { value: 'http://127.0.0.1:7890' } })
    expect(proxyInput.value).toBe('http://127.0.0.1:7890')

    fireEvent.click(screen.getByRole('button', { name: /Force Resync/i }))
    await waitFor(() => {
      expect(getConfigSpy).toHaveBeenCalledTimes(2)
    })
    expect(proxyInput.value).toBe('http://127.0.0.1:7890')
  })

  test('normalizes reversed custom overview date range across full boundary days', async () => {
    const overviewSpy = vi.spyOn(odApi, 'getODOverview')

    renderWithQueryClient(<ODConfigPage />)
    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /OD Overview/i }))
    fireEvent.click(
      await screen.findByRole('button', { name: /Custom Range/i })
    )

    const startInput = screen.getByLabelText(/Start Date/i)
    const endInput = screen.getByLabelText(/End Date/i)
    fireEvent.change(startInput, { target: { value: '2026-04-10' } })
    fireEvent.change(endInput, { target: { value: '2026-04-05' } })

    const expectedStart = Math.floor(
      new Date('2026-04-05T00:00:00').getTime() / 1000
    )
    const expectedEnd = Math.floor(
      new Date('2026-04-10T23:59:59').getTime() / 1000
    )

    await waitFor(() => {
      expect(overviewSpy).toHaveBeenCalledWith(expectedStart, expectedEnd)
    })
  })

  test('rejects non-integer priority and check interval locally in ConnectionTab', async () => {
    const updateConfigSpy = vi.spyOn(odApi, 'updateODConfig')

    renderWithQueryClient(<ODConfigPage />)
    const priorityInput = (await screen.findByLabelText(
      /Channel Priority/i
    )) as HTMLInputElement
    fireEvent.change(priorityInput, { target: { value: '1.5' } })
    fireEvent.click(
      screen.getByRole('button', { name: /Save & Sync Managed Channel/i })
    )
    await waitFor(() => {
      expect(updateConfigSpy).not.toHaveBeenCalled()
    })

    fireEvent.change(priorityInput, { target: { value: '0' } })
    const intervalInput = screen.getByLabelText(
      /Check Interval/i
    ) as HTMLInputElement
    fireEvent.change(intervalInput, { target: { value: '30.5' } })
    fireEvent.click(
      screen.getByRole('button', { name: /Save & Sync Managed Channel/i })
    )
    await waitFor(() => {
      expect(updateConfigSpy).not.toHaveBeenCalled()
    })
  })

  test('routes AxiosError from Save buttons through handleServerError and rejects unsafe integer priority', async () => {
    const serverErr = new AxiosError(
      'Request failed with status code 403',
      'ERR_BAD_REQUEST',
      undefined,
      undefined,
      {
        status: 403,
        statusText: 'Forbidden',
        headers: new AxiosHeaders(),
        config: { headers: new AxiosHeaders() },
        data: { success: false, message: 'auth_insufficient_privilege' },
      }
    )
    const updateConfigSpy = vi
      .spyOn(odApi, 'updateODConfig')
      .mockRejectedValueOnce(serverErr)
    const updateModelSpy = vi
      .spyOn(odApi, 'updateODModel')
      .mockRejectedValueOnce(serverErr)
    const handleServerErrSpy = vi
      .spyOn(serverErrorModule, 'handleServerError')
      .mockImplementation(() => {})

    renderWithQueryClient(<ODConfigPage />)

    const priorityInput = (await screen.findByLabelText(
      /Channel Priority/i
    )) as HTMLInputElement
    fireEvent.change(priorityInput, {
      target: { value: '9007199254740993' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: /Save & Sync Managed Channel/i })
    )
    expect(updateConfigSpy).not.toHaveBeenCalled()

    // Valid priority triggers mutation; server AxiosError must reach handleServerError.
    fireEvent.change(priorityInput, { target: { value: '5' } })
    fireEvent.click(
      screen.getByRole('button', { name: /Save & Sync Managed Channel/i })
    )
    await waitFor(() => {
      expect(handleServerErrSpy).toHaveBeenCalledWith(
        serverErr,
        expect.anything(),
        undefined,
        expect.anything()
      )
    })

    // PricingTab Save must also route AxiosError through handleServerError.
    fireEvent.click(screen.getByRole('tab', { name: /Live Pricing & Rates/i }))
    fireEvent.click(
      await screen.findByRole('button', { name: /Save Site Pricing & Sync/i })
    )
    await waitFor(() => {
      expect(updateModelSpy).toHaveBeenCalledTimes(1)
      expect(handleServerErrSpy).toHaveBeenCalledTimes(2)
    })
  })

  test('displays $0.0000 rate, 0 credits, and 100.00% margin for plan-waived upstream specs', async () => {
    vi.spyOn(odApi, 'listODModels').mockResolvedValueOnce({
      ...mockModelsData,
      models: [
        {
          ...mockModelsData.models[0],
          upstream_pricing: {
            '480p': {
              spec_key: '480p',
              label: '480p',
              unit: 'second',
              usd: 0,
              credits: 0,
              waiver_applied: true,
            },
            '1080p': {
              spec_key: '1080p',
              label: '1080p',
              unit: 'second',
              usd: 0,
              credits: 0,
              waiver_applied: true,
            },
          },
        },
      ],
    })

    renderWithQueryClient(<ODConfigPage />)
    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Live Pricing & Rates/i }))

    await waitFor(() => {
      expect(screen.getAllByText('$0.0000')).toHaveLength(2)
      expect(screen.getAllByText('100.00%')).toHaveLength(2)
    })
  })

  test('renders Resolutions from object capabilities format and filters Audio models on Models tab', async () => {
    vi.spyOn(odApi, 'listODModels').mockResolvedValueOnce({
      ...mockModelsData,
      models: [
        {
          ...mockModelsData.models[0],
          capabilities: {
            ...mockModelsData.models[0].capabilities,
            resolutions: { default: '1080p', values: ['1080p', '480p'] },
          },
        },
        mockModelsData.models[1],
        {
          id: 3,
          upstream_model: 'elevenlabs-tts-v3',
          public_model: 'elevenlabs-tts-v3',
          display_name: 'ElevenLabs TTS v3',
          media_kind: 'audio',
          adapter_supported: false,
          enabled: false,
          groups: ['default'],
          billing_mode: 'markup',
          markup_multiplier: 1.2,
          site_pricing: {},
          upstream_pricing: {},
          capabilities: {},
          has_price_drift: false,
          price_drift: {},
          last_price_probe_at: 0,
          updated_at: 1734480000,
        },
      ],
    })

    renderWithQueryClient(<ODConfigPage />)
    await waitFor(() => {
      expect(screen.getByText('sk-amr-demo...1234')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('tab', { name: /Models & Groups/i }))

    await waitFor(() => {
      expect(screen.getByText('ElevenLabs TTS v3')).toBeInTheDocument()
      expect(screen.getByText('Seedream 5.5')).toBeInTheDocument()
    })

    // Audio media-kind filter isolates audio models cleanly.
    fireEvent.click(screen.getByRole('button', { name: /^Audio$/i }))
    await waitFor(() => {
      expect(screen.getByText('ElevenLabs TTS v3')).toBeInTheDocument()
      expect(screen.queryByText('Seedream 5.5')).not.toBeInTheDocument()
    })

    // Switch to Video and open Configure drawer for kling-4.5-preview; object-shaped resolutions must render.
    fireEvent.click(screen.getByRole('button', { name: /^Video$/i }))
    const configureBtn = await screen.findByRole('button', {
      name: /Configure/i,
    })
    fireEvent.click(configureBtn)

    await waitFor(() => {
      expect(screen.getByText(/1080p \/ 480p/)).toBeInTheDocument()
    })
  })

  test('renders video proxy SSRF pre-flight warning with link to SSRF settings in header and test results', async () => {
    vi.spyOn(odApi, 'getODConfig').mockResolvedValueOnce({
      ...mockConfig,
      video_proxy_warning: 'IP address 198.18.0.1 is not allowed',
    })
    vi.spyOn(odApi, 'testODConfig').mockResolvedValueOnce({
      success: true,
      message: '',
      data: {
        total: 1,
        ok: 1,
        failed: 0,
        results: [
          {
            index: 0,
            masked_key: 'sk-amr-demo...1234',
            ok: true,
            status_code: 200,
            latency_ms: 42,
            model_count: 1,
          },
        ],
        video_proxy_warning: 'IP address 127.0.0.1 is not allowed',
      },
    })

    renderWithQueryClient(<ODConfigPage />)

    await waitFor(() => {
      expect(
        screen.getByText(/IP address 198\.18\.0\.1 is not allowed/)
      ).toBeInTheDocument()
    })
    const headerLink = screen.getByRole('link', {
      name: /Open SSRF Settings/i,
    })
    expect(headerLink).toHaveAttribute('href', '/system-settings/security/ssrf')

    fireEvent.click(screen.getByRole('button', { name: /Test Keys/i }))

    await waitFor(() => {
      expect(
        screen.getByText(/IP address 127\.0\.0\.1 is not allowed/)
      ).toBeInTheDocument()
    })
    const ssrfLinks = screen.getAllByRole('link', {
      name: /Open SSRF Settings/i,
    })
    expect(ssrfLinks).toHaveLength(2)
    for (const link of ssrfLinks) {
      expect(link).toHaveAttribute('href', '/system-settings/security/ssrf')
    }
  })
})
