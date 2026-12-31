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
import { render } from '@testing-library/react'
import { describe, expect, test } from 'vitest'

import { Markdown } from '../ui/markdown'

describe('Markdown sanitization', () => {
  test('strips dangerous inline CSS declarations while preserving safe typography and KaTeX styles', () => {
    const content = [
      '$$\\frac{a}{b}$$',
      '<div id="probe" style="position:fixed;z-index:9999;background:url(https://evil.example/a.png);color:red;margin-top:4px">Hello</div>',
      '<span id="rel-probe" style="position:relative;top:2px;left:1em">Safe</span>',
      '<img src="x" onerror="window.__xss=1" />',
      '[bad](javascript:alert(1))',
    ].join('\n\n')

    const { container } = render(<Markdown>{content}</Markdown>)

    const probe = container.querySelector('#probe')
    expect(probe).not.toBeNull()
    const probeStyle = probe?.getAttribute('style') ?? ''
    expect(probeStyle).not.toContain('fixed')
    expect(probeStyle).not.toContain('z-index')
    expect(probeStyle).not.toContain('url(')
    expect(probeStyle).toContain('color:red')
    expect(probeStyle).toContain('margin-top:4px')

    const relProbe = container.querySelector('#rel-probe')
    expect(relProbe?.getAttribute('style')).toContain('position:relative')
    expect(relProbe?.getAttribute('style')).toContain('top:2px')

    // KaTeX math still renders with its layout inline styles intact
    const katexEl = container.querySelector('.katex')
    expect(katexEl).not.toBeNull()
    expect(container.querySelectorAll('script')).toHaveLength(0)
    expect(container.innerHTML).not.toContain('onerror')
    expect(container.innerHTML).not.toContain('javascript:')
  })
})
