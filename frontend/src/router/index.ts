import { createRouter, createWebHistory } from 'vue-router'

const ProjectsView = () => import('../views/ProjectsView.vue')
const NewProjectView = () => import('../views/NewProjectView.vue')
const ProjectDetailView = () => import('../views/ProjectDetailView.vue')
const IssuesView = () => import('../views/IssuesView.vue')
const RulesView = () => import('../views/RulesView.vue')
const NewRuleView = () => import('../views/NewRuleView.vue')
const ProfilesView = () => import('../views/ProfilesView.vue')
const NewProfileView = () => import('../views/NewProfileView.vue')
const QualityGatesView = () => import('../views/QualityGatesView.vue')
const NewQualityGateView = () => import('../views/NewQualityGateView.vue')
const PortfoliosView = () => import('../views/PortfoliosView.vue')
const NewPortfolioView = () => import('../views/NewPortfolioView.vue')
const AdminView = () => import('../views/AdminView.vue')
const AdminCreateView = () => import('../views/AdminCreateView.vue')
const OAuthProviderFormView = () => import('../views/OAuthProviderFormView.vue')

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/projects' },
    { path: '/projects', component: ProjectsView },
    { path: '/projects/new', component: NewProjectView },
    { path: '/project/:key/:tab?', component: ProjectDetailView },
    { path: '/issues', component: IssuesView },
    { path: '/rules', component: RulesView },
    { path: '/rules/new', component: NewRuleView },
    { path: '/profiles', component: ProfilesView },
    { path: '/profiles/new', component: NewProfileView },
    { path: '/quality-gates', component: QualityGatesView },
    { path: '/quality-gates/new', component: NewQualityGateView },
    { path: '/portfolios', component: PortfoliosView },
    { path: '/portfolios/new', component: NewPortfolioView },
    { path: '/admin/oauth/new', component: OAuthProviderFormView },
    { path: '/admin/oauth/:name/edit', component: OAuthProviderFormView },
    { path: '/admin/webhooks/new', component: AdminCreateView, meta: { kind: 'webhooks' } },
    { path: '/admin/scm/new', component: AdminCreateView, meta: { kind: 'scm' } },
    { path: '/admin/groups/new', component: AdminCreateView, meta: { kind: 'groups' } },
    { path: '/admin/permission-templates/new', component: AdminCreateView, meta: { kind: 'permission-templates' } },
    { path: '/admin/tokens/new', component: AdminCreateView, meta: { kind: 'tokens' } },
    { path: '/admin/users/new', component: AdminCreateView, meta: { kind: 'users' } },
    { path: '/admin/:tab?', component: AdminView },
  ],
})
