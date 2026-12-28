import { createRouter, createWebHistory } from 'vue-router'
import Programs from './account/Programs.vue'
import AccountPage from './pages/AccountPage.vue'
import PasswordForm from './people/PasswordForm.vue'
import NotFoundPage from './pages/NotFoundPage.vue'
import SignInPage from './pages/SignInPage.vue'
import { useSessionStore } from './stores/session'

declare module 'vue-router' {
  interface RouteMeta {
    /** Message key of the page's name, for its heading and the browser tab. */
    title: string
    /** Can be opened without signing in. */
    public?: boolean
  }
}

/** Pages in the navigation, in order. */
export const navigation = [
  { path: '/', meta: { title: 'nav.home' }, component: () => import('./pages/HomePage.vue') },
  { path: '/projects', meta: { title: 'nav.projects' }, component: () => import('./projects/ProjectsPage.vue') },
  { path: '/dashboards', meta: { title: 'nav.dashboards' }, component: () => import('./dashboards/DashboardsPage.vue') },
  { path: '/board', meta: { title: 'nav.board' }, component: () => import('./boards/BoardPage.vue') },
  { path: '/backlog', meta: { title: 'nav.backlog' }, component: () => import('./boards/BoardPage.vue') },
  { path: '/search', meta: { title: 'nav.search' }, component: () => import('./search/SearchPage.vue') },
]

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...navigation,
    { path: '/people/roles', name: 'roles', meta: { title: 'roles.title' }, component: () => import('./people/RolesPage.vue') },
    { path: '/people/security/:id?', name: 'security', meta: { title: 'security.title' }, component: () => import('./permissions/SecurityPage.vue') },
    { path: '/people/permissions', name: 'schemes', meta: { title: 'schemes.title' }, component: () => import('./permissions/SchemesPage.vue') },
    { path: '/people/permissions/:id', name: 'scheme', meta: { title: 'schemes.one' }, component: () => import('./permissions/SchemePage.vue') },
    { path: '/people/notifications', name: 'notificationSchemes', meta: { title: 'told.title' }, component: () => import('./notifications/NotificationSchemesPage.vue') },
    { path: '/people/notifications/:id', name: 'notificationScheme', meta: { title: 'told.one' }, component: () => import('./notifications/NotificationSchemePage.vue') },
    { path: '/people/groups', name: 'groups', meta: { title: 'groups.title' }, component: () => import('./people/GroupsPage.vue') },
    { path: '/people/groups/:id', name: 'group', meta: { title: 'groups.group' }, component: () => import('./people/GroupPage.vue') },
    { path: '/people/sign-in', name: 'signInSettings', meta: { title: 'signIn.settings' }, component: () => import('./people/SignInSettings.vue') },
    { path: '/people/device-alerts', name: 'deviceSettings', meta: { title: 'device.title' }, component: () => import('./notifications/DeviceSettings.vue') },
    { path: '/people/email', name: 'emailSettings', meta: { title: 'email.title' }, component: () => import('./people/EmailSettings.vue') },
    { path: '/people/jira-import', name: 'jiraImport', meta: { title: 'jira.title' }, component: () => import('./people/JiraImport.vue') },
    { path: '/people/server', name: 'serverSettings', meta: { title: 'audit.settings' }, component: () => import('./people/ServerSettings.vue') },
    { path: '/people/audit', name: 'audit', meta: { title: 'audit.title' }, component: () => import('./people/AuditPage.vue') },
    { path: '/people/webhooks', name: 'webhooks', meta: { title: 'webhook.title' }, component: () => import('./webhooks/WebhooksPage.vue') },
    { path: '/people/webhooks/:id', name: 'webhook', meta: { title: 'webhook.one' }, component: () => import('./webhooks/WebhookPage.vue') },
    { path: '/email/stop/:token', meta: { title: 'email.stop', public: true }, component: () => import('./notifications/StopEmails.vue') },
    { path: '/people', name: 'people', meta: { title: 'people.title' }, component: () => import('./people/PeoplePage.vue') },
    { path: '/screens', name: 'screens', meta: { title: 'screens.title' }, component: () => import('./fields/ScreensPage.vue') },
    { path: '/issue-types', name: 'issueTypes', meta: { title: 'fields.types' }, component: () => import('./fields/IssueTypesPage.vue') },
    { path: '/priorities', name: 'priorities', meta: { title: 'fields.priorities' }, component: () => import('./fields/PrioritiesPage.vue') },
    { path: '/priority-schemes', name: 'prioritySchemes', meta: { title: 'priorities.schemes' }, component: () => import('./fields/PrioritySchemesPage.vue') },
    { path: '/resolutions', name: 'resolutions', meta: { title: 'resolution.title' }, component: () => import('./fields/ResolutionsPage.vue') },
    { path: '/link-types', name: 'linkTypes', meta: { title: 'linkTypes.title' }, component: () => import('./fields/LinkTypesPage.vue') },
    { path: '/fields', name: 'fields', meta: { title: 'fields.title' }, component: () => import('./fields/FieldsPage.vue') },
    { path: '/fields/projects', name: 'projectFields', meta: { title: 'fields.byProject' }, component: () => import('./fields/ProjectFields.vue') },
    { path: '/fields/:id', name: 'choices', meta: { title: 'fields.choices' }, component: () => import('./fields/ChoicesPage.vue') },
    { path: '/fields/:id/settings', name: 'fieldSettings', meta: { title: 'fields.settings' }, component: () => import('./fields/SettingsPage.vue') },
    { path: '/workflows/:id?/:draft(draft)?', meta: { title: 'workflow.title' }, component: () => import('./workflows/WorkflowsPage.vue') },
    { path: '/forgotten-password', meta: { title: 'signIn.forgotten', public: true }, component: () => import('./pages/ForgottenPasswordPage.vue') },
    { path: '/password', meta: { title: 'password.set', public: true }, component: PasswordForm, props: { reset: true } },
    { path: '/browse/:key', meta: { title: 'issue.title' }, component: () => import('./issues/IssuePage.vue') },
    { path: '/deleted-projects', name: 'deletedProjects', meta: { title: 'trash.title' }, component: () => import('./projects/DeletedProjectsPage.vue') },
    { path: '/projects/:key/boards', meta: { title: 'boards.title' }, component: () => import('./boards/BoardsPage.vue') },
    { path: '/file-limits', name: 'fileLimits', meta: { title: 'files.title' }, component: () => import('./projects/FileLimitsPage.vue') },
    { path: '/project-categories', name: 'projectCategories', meta: { title: 'category.title' }, component: () => import('./projects/CategoriesPage.vue') },
    { path: '/projects/:key/columns', meta: { title: 'columns.title' }, component: () => import('./boards/ColumnsPage.vue') },
    { path: '/projects/:key/estimates', meta: { title: 'estimate.title' }, component: () => import('./boards/EstimatesPage.vue') },
    { path: '/projects/:key/components', meta: { title: 'issue.components' }, component: () => import('./projects/ComponentsPage.vue') },
    { path: '/projects/:key/archived', meta: { title: 'archive.issues' }, component: () => import('./projects/ArchivedIssuesPage.vue') },
    { path: '/projects/:key/versions', meta: { title: 'version.title' }, component: () => import('./projects/VersionsPage.vue') },
    { path: '/projects/:key/rules', meta: { title: 'automation.title' }, component: () => import('./automation/RulesPage.vue') },
    { path: '/projects/:key/rules/:id', meta: { title: 'automation.one' }, component: () => import('./automation/RulePage.vue') },
    { path: '/projects/:key/sprints/:id(\\d+)', meta: { title: 'report.title' }, component: () => import('./boards/SprintReportPage.vue') },
    { path: '/projects/:key/reports', meta: { title: 'progress.title' }, component: () => import('./boards/ReportsPage.vue') },
    { path: '/projects/:key/sprints', meta: { title: 'sprint.closedTitle' }, component: () => import('./boards/ClosedSprintsPage.vue') },
    { path: '/projects/:key', meta: { title: 'issue.project' }, component: () => import('./projects/ProjectPage.vue') },
    { path: '/bulk/:id?', meta: { title: 'bulk.title' }, component: () => import('./search/BulkPage.vue') },
    { path: '/filters/:id(\\d+)/report', meta: { title: 'progress.createdAndFinished' }, component: () => import('./boards/FilterReportPage.vue') },
    { path: '/filters', meta: { title: 'filter.title' }, component: () => import('./search/FiltersPage.vue') },
    { path: '/dashboards/:id(\\d+)', meta: { title: 'dashboard.one' }, component: () => import('./dashboards/DashboardPage.vue') },
    { path: '/notifications', meta: { title: 'notification.title' }, component: () => import('./notifications/NotificationsPage.vue') },
    { path: '/oauth/authorize', meta: { title: 'oauth.consent' }, component: () => import('./account/Consent.vue') },
    { path: '/people/programs', name: 'programs', meta: { title: 'oauth.title' }, component: Programs },
    { path: '/account', meta: { title: 'account.title' }, component: AccountPage },
    { path: '/sign-in', meta: { title: 'signIn.title', public: true }, component: SignInPage },
    // For people building pages. Not in the navigation.
    { path: '/components', meta: { title: 'components.title', public: true }, component: () => import('./pages/ComponentsPage.vue') },
    { path: '/:path(.*)*', meta: { title: 'notFound.title' }, component: NotFoundPage },
  ],
  // Choosing something on a page, such as a view, doesn't move it.
  scrollBehavior: (to, from, saved) => saved ?? (to.path === from.path ? false : { top: 0 }),
})

/** The page to open after signing in: the `to` in the address, if it is one of ours. */
export const afterSignIn = (to: unknown) => (typeof to === 'string' && /^\/(?![/\\])/.test(to) ? to : '/')

// This only decides what to show. The server checks every request itself.
router.beforeEach(async (to) => {
  const session = useSessionStore()
  if (session.status === 'unknown') await session.load()
  if (['people', 'programs', 'audit', 'serverSettings', 'roles', 'groups', 'group', 'schemes', 'scheme', 'notificationSchemes', 'notificationScheme', 'security', 'signInSettings', 'emailSettings', 'deviceSettings', 'jiraImport', 'webhooks', 'webhook', 'fields', 'projectFields', 'screens', 'choices', 'issueTypes', 'priorities', 'prioritySchemes', 'resolutions', 'linkTypes', 'deletedProjects', 'fileLimits', 'projectCategories'].includes(String(to.name)) && session.status === 'signedIn' && !session.administrator) return '/'
  if (session.status === 'signedOut' && !to.meta.public) return { path: '/sign-in', query: to.fullPath === '/' ? {} : { to: to.fullPath } }
  if (session.status === 'signedIn' && to.path === '/sign-in') return afterSignIn(to.query.to)
})
