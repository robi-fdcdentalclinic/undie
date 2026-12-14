import { createRouter, createWebHistory } from 'vue-router'
import ProjectsView from '../views/ProjectsView.vue'
import NewProjectView from '../views/NewProjectView.vue'
import ProjectDetailView from '../views/ProjectDetailView.vue'
import IssuesView from '../views/IssuesView.vue'
import RulesView from '../views/RulesView.vue'
import NewRuleView from '../views/NewRuleView.vue'
import ProfilesView from '../views/ProfilesView.vue'
import NewProfileView from '../views/NewProfileView.vue'
import QualityGatesView from '../views/QualityGatesView.vue'
import NewQualityGateView from '../views/NewQualityGateView.vue'
import PortfoliosView from '../views/PortfoliosView.vue'
import NewPortfolioView from '../views/NewPortfolioView.vue'
import AdminView from '../views/AdminView.vue'
import AdminCreateView from '../views/AdminCreateView.vue'
import OAuthProviderFormView from '../views/OAuthProviderFormView.vue'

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
