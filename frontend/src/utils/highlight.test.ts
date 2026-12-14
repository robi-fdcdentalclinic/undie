import { describe, expect, it } from 'vitest'
import { highlightLine } from './highlight'

describe('highlightLine', () => {
  it('escapes HTML entities to prevent XSS', () => {
    const out = highlightLine('<script>alert("xss")</script>', 'ts')
    expect(out).not.toContain('<script>')
    expect(out).toContain('&lt;script&gt;')
    expect(out).toContain('&quot;xss&quot;')
  })

  it('highlights Go keywords, strings, numbers, and line comments', () => {
    const out = highlightLine('func add() int { return 42 // ok }', 'go')
    expect(out).toContain('>func</span>')
    expect(out).toContain('>return</span>')
    expect(out).toContain('>42</span>')
    expect(out).toContain('>// ok }</span>')
  })

  it('respects language-specific # and -- comment syntax', () => {
    expect(highlightLine('# py comment', 'py')).toContain('italic')
    expect(highlightLine('# not comment in go', 'go')).not.toContain('italic')
    expect(highlightLine('-- sql comment', 'sql')).toContain('italic')
    expect(highlightLine('-- not comment in ts', 'ts')).not.toContain('italic')
  })
})
