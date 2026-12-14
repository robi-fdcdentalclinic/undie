import { createMemoryHistory, createRouter } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { authState } from '../stores/auth'
import type { Issue } from '../types'
import IssuesView from './IssuesView.vue'

function makeIssue(id: string, message: string, line: number): Issue {
  return {
    id,
    projectId: 'proj-1',
    projectKey: 'undie',
    branchId: 'br-1',
    filePath: 'backend/main.go',
    ruleKey: 'golangci:errcheck',
    ruleName: 'Unchecked Error',
    issueType: 'CODE_SMELL',
    severity: 'CRITICAL',
    cleanCodeAttribute: 'LOGICAL',
    impacts: [{ softwareQuality: 'MAINTAINABILITY', severity: 'HIGH' }],
    status: 'OPEN',
    resolution: '',
    message,
    line,
    startCol: 1,
    endCol: 10,
    effortMinutes: 10,
    fingerprint: `fp-${id}`,
    createdAt: '2026-12-14T00:00:00Z',
    updatedAt: '2026-12-14T00:00:00Z',
  }
}

describe('IssuesView', () => {
  const issue1 = makeIssue('iss-1', 'Error return value not checked', 12)
  const issue2 = makeIssue('iss-2', 'Use tagged switch on status', 37)

  beforeEach(() => {
    authState.user = null
    authState.loginModalOpen = false
  })

  async function mountIssues(initialUrl: string) {
    const testRouter = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/issues', component: IssuesView }],
    })
    await testRouter.push(initialUrl)
    await testRouter.isReady()

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input)
      if (url.includes('/api/issues/search')) {
        return new Response(
          JSON.stringify({
            issues: [issue1, issue2],
            total: 2,
            facets: { types: { CODE_SMELL: 2 }, severities: { CRITICAL: 2 }, statuses: { OPEN: 2 } },
          }),
          { status: 200 },
        )
      }
      if (url.includes('/api/issues/show?issue=iss-2')) {
        return new Response(JSON.stringify({ issue: issue2, changelog: [], rule: null }), { status: 200 })
      }
      if (url.includes('/api/issues/show?issue=iss-1')) {
        return new Response(JSON.stringify({ issue: issue1, changelog: [], rule: null }), { status: 200 })
      }
      if (url.includes('/api/sources/show')) {
        return new Response(
          JSON.stringify({
            component: { id: 'c1', path: 'backend/main.go', language: 'go', coveredLines: [], uncoveredLines: [], duplicatedLines: [] },
            lines: ['package main', 'func main() {}'],
            issues: [issue1, issue2],
          }),
          { status: 200 },
        )
      }
      if (url.includes('/api/issues/do_transition')) {
        return new Response(JSON.stringify({ issue: { ...issue2, status: 'CONFIRMED' } }), { status: 200 })
      }
      return new Response('{}', { status: 404 })
    })

    const wrapper = mount(IssuesView, {
      global: { plugins: [testRouter] },
    })
    await flushPromises()
    return { wrapper, testRouter, fetchSpy }
  }

  it('restores selected issue from ?issue query and updates query on click', async () => {
    const { wrapper, testRouter } = await mountIssues('/issues?issue=iss-2')

    expect(wrapper.text()).toContain('All Issues (2)')
    expect(wrapper.find('h3').text()).toContain('Use tagged switch on status')
    expect(testRouter.currentRoute.value.query.issue).toBe('iss-2')

    const firstRow = wrapper.findAll('[class*="cursor-pointer"]').find((el) => el.text().includes('Error return value not checked'))
    expect(firstRow).toBeDefined()
    await firstRow!.trigger('click')
    await flushPromises()

    expect(wrapper.find('h3').text()).toContain('Error return value not checked')
    expect(testRouter.currentRoute.value.query.issue).toBe('iss-1')
  })

  it('requires authentication for transitions and calls do_transition when signed in', async () => {
    const { wrapper, fetchSpy } = await mountIssues('/issues?issue=iss-2')

    const confirmBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Confirm')
    expect(confirmBtn).toBeDefined()
    await confirmBtn!.trigger('click')
    expect(authState.loginModalOpen).toBe(true)

    authState.loginModalOpen = false
    authState.user = {
      id: 'u-1',
      login: 'admin',
      name: 'Admin',
      email: 'admin@localhost',
      role: 'admin',
      active: true,
      createdAt: '2026-12-14T00:00:00Z',
    }
    await confirmBtn!.trigger('click')
    await flushPromises()

    const transitionCall = fetchSpy.mock.calls.find(([url]) => String(url).includes('/api/issues/do_transition'))
    expect(transitionCall).toBeDefined()
  })
})
