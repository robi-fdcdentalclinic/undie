const KEYWORDS = new Set([
  'package', 'import', 'func', 'return', 'if', 'else', 'for', 'range', 'switch', 'case', 'default',
  'type', 'struct', 'interface', 'var', 'const', 'defer', 'go', 'select', 'chan', 'map', 'nil',
  'true', 'false', 'err', 'error', 'string', 'int', 'bool', 'any',
  'export', 'from', 'let', 'async', 'await', 'function', 'class', 'extends', 'new', 'try', 'catch',
  'def', 'elif', 'None', 'True', 'False', 'with', 'as', 'in', 'not', 'and', 'or', 'pass', 'raise',
  'SELECT', 'FROM', 'WHERE', 'INSERT', 'INTO', 'VALUES', 'UPDATE', 'SET', 'DELETE', 'JOIN', 'LEFT',
  'ON', 'CREATE', 'TABLE', 'ALTER', 'DROP', 'ORDER', 'BY', 'LIMIT', 'GROUP', 'AND', 'OR', 'NOT', 'NULL',
])

function escapeHtml(s: string): string {
  return s
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
}

const tokenRe = /(\/\/.*$|#.*$|--.*$)|("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`[^`]*`)|\b(\d+(?:\.\d+)?)\b|\b([A-Za-z_][A-Za-z0-9_]*)\b/g

export function highlightLine(raw: string, language?: string): string {
  if (!raw) return ' '
  const lang = (language || '').toLowerCase()
  const allowHashComment = lang === 'py' || lang === 'yaml' || lang === 'shell'
  const allowDashComment = lang === 'sql'

  let out = ''
  let lastIdx = 0
  tokenRe.lastIndex = 0

  for (const m of raw.matchAll(tokenRe)) {
    const idx = m.index ?? 0
    if (idx > lastIdx) {
      out += escapeHtml(raw.slice(lastIdx, idx))
    }
    const [full, comment, str, num, word] = m
    if (comment) {
      const isHash = comment.startsWith('#')
      const isDash = comment.startsWith('--')
      if ((isHash && !allowHashComment) || (isDash && !allowDashComment)) {
        out += escapeHtml(full)
      } else {
        out += `<span class="text-slate-400 dark:text-slate-500 italic">${escapeHtml(full)}</span>`
      }
    } else if (str) {
      out += `<span class="text-emerald-700 dark:text-emerald-400">${escapeHtml(full)}</span>`
    } else if (num) {
      out += `<span class="text-amber-700 dark:text-amber-400">${escapeHtml(full)}</span>`
    } else if (word && KEYWORDS.has(word)) {
      out += `<span class="font-semibold text-indigo-700 dark:text-indigo-400">${escapeHtml(full)}</span>`
    } else {
      out += escapeHtml(full)
    }
    lastIdx = idx + full.length
  }

  if (lastIdx < raw.length) {
    out += escapeHtml(raw.slice(lastIdx))
  }
  return out || ' '
}
