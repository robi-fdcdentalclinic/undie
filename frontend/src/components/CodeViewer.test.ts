import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import CodeViewer from './CodeViewer.vue'

describe('CodeViewer', () => {
  it('renders complexity badge and duplicated block ranges', () => {
    const wrapper = mount(CodeViewer, {
      props: {
        filePath: 'internal/service.go',
        language: 'go',
        lines: ['package internal', 'func run() {}'],
        issues: [],
        complexity: 7,
        duplicatedLines: [1, 2],
        duplicatedBlocks: [
          {
            startLine: 1,
            endLine: 6,
            targetPath: 'internal/worker.go',
            targetStartLine: 10,
            targetEndLine: 15,
          },
        ],
      },
    })

    expect(wrapper.text()).toContain('Complexity 7')
    expect(wrapper.text()).toContain('Duplicated Blocks (1)')
    expect(wrapper.text()).toContain('L1–6 ↔ internal/worker.go:10–15')
  })
})
