import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'
import { router } from './index'

describe('app router', () => {
  it('contains all top-level, /new creation, and tabbed sub-routes', () => {
    const paths = router.getRoutes().map((r) => r.path)
    expect(paths).toContain('/projects')
    expect(paths).toContain('/projects/new')
    expect(paths).toContain('/project/:key/:tab?')
    expect(paths).toContain('/issues')
    expect(paths).toContain('/rules/new')
    expect(paths).toContain('/profiles/new')
    expect(paths).toContain('/quality-gates/new')
    expect(paths).toContain('/portfolios/new')
    expect(paths).toContain('/admin/oauth/new')
    expect(paths).toContain('/admin/oauth/:name/edit')
    expect(paths).toContain('/admin/:tab?')
  })

  it('resolves project tabs and admin creation routes', async () => {
    const testRouter = createRouter({
      history: createMemoryHistory(),
      routes: router.options.routes,
    })

    await testRouter.push('/project/demo-api/issues?issue=iss-9')
    expect(testRouter.currentRoute.value.params).toEqual({ key: 'demo-api', tab: 'issues' })
    expect(testRouter.currentRoute.value.query).toEqual({ issue: 'iss-9' })

    await testRouter.push('/admin/tokens/new')
    expect(testRouter.currentRoute.value.meta.kind).toBe('tokens')
  })
})
