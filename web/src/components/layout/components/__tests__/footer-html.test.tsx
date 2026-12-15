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
import { cleanup, render } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test } from 'vitest'

import { MinimalFooter } from '@/skins/next/home/components/minimal-footer'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { Footer } from '../footer'

function renderFooterWithHtml(footerHtml: string): void {
  useSystemConfigStore.getState().setConfig({ footerHtml })
  const queryClient = new QueryClient()
  queryClient.setQueryData(['status'], {})
  render(
    <QueryClientProvider client={queryClient}>
      <Footer />
    </QueryClientProvider>
  )
}

const originalIntersectionObserver = globalThis.IntersectionObserver

beforeEach(() => {
  if (!globalThis.IntersectionObserver) {
    Object.defineProperty(globalThis, 'IntersectionObserver', {
      configurable: true,
      writable: true,
      value: class IntersectionObserverMock {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      },
    })
  }
})

afterEach(() => {
  cleanup()
  useSystemConfigStore.getState().setConfig({ footerHtml: undefined })
  if (originalIntersectionObserver) {
    Object.defineProperty(globalThis, 'IntersectionObserver', {
      configurable: true,
      writable: true,
      value: originalIntersectionObserver,
    })
  } else {
    Reflect.deleteProperty(globalThis, 'IntersectionObserver')
  }
})

describe('custom footer HTML', () => {
  test('footer HTML with an inline event handler renders without the handler', () => {
    renderFooterWithHtml(
      '<a href="https://example.com">Support</a><img src="x" onerror="alert(1)">'
    )

    expect(document.querySelector('footer img')).not.toBeNull()
    expect(document.querySelector('footer [onerror]')).toBeNull()
  })

  test('footer link opening a new tab keeps target and gains noopener', () => {
    renderFooterWithHtml(
      '<a href="https://example.com/support" target="_blank">Support</a>'
    )

    const link = document.querySelector(
      'footer a[href="https://example.com/support"]'
    )

    expect(link).toHaveAttribute('target', '_blank')
    expect(link?.getAttribute('rel')?.split(' ')).toEqual(
      expect.arrayContaining(['noopener', 'noreferrer'])
    )
  })

  test('footer HTML renders in the page DOM so anchors and page styles reach it', () => {
    renderFooterWithHtml(
      '<p id="contact">Contact: <a href="https://example.com">example.com</a></p>'
    )

    expect(document.getElementById('contact')).toHaveTextContent(
      'Contact: example.com'
    )
  })

  test('next skin MinimalFooter sanitizes custom footer HTML and hardens new-tab links', () => {
    useSystemConfigStore.getState().setConfig({
      footerHtml:
        '<a href="https://example.com/next" target="_blank">Support</a><img src="x" onerror="alert(1)">',
    })
    const queryClient = new QueryClient()
    queryClient.setQueryData(['status'], {})
    render(
      <QueryClientProvider client={queryClient}>
        <MinimalFooter />
      </QueryClientProvider>
    )

    expect(document.querySelector('footer img')).not.toBeNull()
    expect(document.querySelector('footer [onerror]')).toBeNull()
    const link = document.querySelector(
      'footer a[href="https://example.com/next"]'
    )
    expect(link).toHaveAttribute('target', '_blank')
    expect(link?.getAttribute('rel')?.split(' ')).toEqual(
      expect.arrayContaining(['noopener', 'noreferrer'])
    )
  })
})
