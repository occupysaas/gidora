// @vitest-environment node
import { readFileSync } from 'node:fs'
import Ajv from 'ajv'
import addFormats from 'ajv-formats'
import { beforeEach, describe, expect, it } from 'vitest'
import contract from '../../api/openapi.json' with { type: 'json' }
import { operationList, type OperationId } from './contract.ts'
import { defaultFlow, doc } from './data.ts'
import { createMockServer } from './server.ts'

let handle: ReturnType<typeof createMockServer>
beforeEach(() => {
  handle = createMockServer()
})
async function call(method: string, path: string, body?: unknown) {
  const response = await handle(new Request(`http://localhost${path}`, { method, ...(/^\/rest\/(devinfo|deployments|builds)\//.test(path) && { headers: { Authorization: 'Bearer mock-development' } }), ...(path.endsWith('/card') && { headers: { Authorization: 'Bearer mock-program' } }), ...(body !== undefined && { body: body instanceof FormData || body instanceof Uint8Array ? body as BodyInit : JSON.stringify(body) }) }))
  const text = await response.text()
  const isJson = response.headers.get('Content-Type') === 'application/json'
  return { status: response.status, body: text ? (isJson ? JSON.parse(text) : text) : undefined }
}

// Turns OpenAPI's `nullable` into plain JSON Schema.
function plain(node: unknown): unknown {
  if (Array.isArray(node)) return node.map(plain)
  if (typeof node !== 'object' || node === null) return node
  const { nullable, ...rest } = node as Record<string, unknown>
  const out = Object.fromEntries(Object.entries(rest).map(([k, v]) => [k, plain(v)]))
  return nullable === true ? { anyOf: [out, { type: 'null' }] } : out
}
// The published patterns also use a name for digits that JavaScript doesn't know.
const regExp = Object.assign((pattern: string, flags: string) => new RegExp(pattern.replaceAll('\\p{Digit}', '\\d'), flags), { code: 'new RegExp' })
const ajv = new Ajv({ strict: false, allErrors: true, code: { regExp } })
addFormats(ajv)
ajv.addSchema(plain(contract) as object, 'contract')
const pointer = (...parts: string[]) => parts.map((p) => '/' + encodeURIComponent(p.replaceAll('~', '~0').replaceAll('/', '~1'))).join('')

const dashboards = '/rest/api/3/dashboard'
const dashboard = dashboards + '/51000'
const properties = dashboard + '/items/51001/properties'
const details = { name: 'Team', sharePermissions: [], editPermissions: [] }
const issue = '/rest/api/3/issue/DEMO-1'
const work = issue + '/worklog'
const tracking = '/rest/api/3/configuration/timetracking/options'
const remote = issue + '/remotelink'
const webLink = { globalId: 'doc', object: { title: 'Guide', url: 'https://example.org' } }
const board = '/rest/agile/1.0/board/1'
const boardIssues = '/rest/software/1.0/board/1'
const spare = '00000000-0000-4000-8000-000000000002'
const simple = { statuses: [{ statusReference: '1' }], transitions: [{ type: 'INITIAL', id: '0', name: 'Start', toStatusReference: '1' }] }
const field = '/rest/api/3/field'
const scheme = '/rest/api/3/permissionscheme/1'
const file = '/rest/api/3/attachment/58002'
const form = new FormData()
form.append('file', new File(['Hello'], 'hello.txt', { type: 'text/plain' }))
const lists = '/rest/api/3/config/fieldschemes'
const direct = { fields: [{ type: 'FIELD_ID', identifier: 'customfield_10001' }], associationContexts: [{ type: 'PROJECT_ID', identifier: 10000 }] }
const extra = field + '/customfield_10001'
const options = extra + '/context/10001/option'
const settings = '/rest/gidora/1/field/customfield_10001/context'
const definition = { name: 'Color', type: 'com.atlassian.jira.plugin.system.customfieldtypes:select' }
const sprint = '/rest/agile/1.0/sprint/60000'
const ownSprint = '/rest/gidora/1/sprint/60000'
const dates = { startDate: '2027-01-04T09:00:00.000Z', endDate: '2027-01-18T09:00:00.000Z' }
/** One working request for each operation. A new operation needs one here. */
const selected = { selectedIssueIdsOrKeys: ['DEMO-1'] }
const bulk = '/rest/api/3/bulk/issues/'
const pipeline = { id: 'shop', displayName: 'Shop', url: 'https://example.org/shop' }
const runData = { displayName: 'Release', url: pipeline.url, updateSequenceNumber: 1, state: 'successful', lastUpdated: dates.endDate, issueKeys: ['DEMO-1'] }
const deploymentPath = '/rest/deployments/0.1/pipelines/shop/environments/test/deployments/1'
const buildPath = '/rest/builds/0.1/pipelines/shop/builds/1'
/** The start of a PNG file, which is all that the mock looks at. */
const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
const universal = '/rest/api/3/universal_avatar'
const categories = '/rest/api/3/projectCategory'
const examples: Record<OperationId, [path: string, body?: unknown]> = {
  getAllSystemAvatars: ['/rest/api/3/avatar/project/system'],
  createIssueTypeAvatar: ['/rest/api/3/issuetype/1/avatar2?size=16', png],
  getRecent: ['/rest/api/3/project/recent'],
  getAllProjectTypes: ['/rest/api/3/project/type'],
  getAllAccessibleProjectTypes: ['/rest/api/3/project/type/accessible'],
  getProjectTypeByKey: ['/rest/api/3/project/type/software'],
  getAccessibleProjectTypeByKey: ['/rest/api/3/project/type/software/accessible'],
  updateProjectAvatar: ['/rest/api/3/project/DEMO/avatar', { id: '2' }],
  deleteProjectAvatar: ['/rest/api/3/project/DEMO/avatar/10000'],
  createProjectAvatar: ['/rest/api/3/project/DEMO/avatar2', png],
  getAllProjectAvatars: ['/rest/api/3/project/DEMO/avatars'],
  getAllProjectCategories: [categories],
  createProjectCategory: [categories, { name: 'Customers', description: 'Work for customers' }],
  removeProjectCategory: [categories + '/10000'],
  getProjectCategoryById: [categories + '/10000'],
  updateProjectCategory: [categories + '/10000', { name: 'Clients' }],
  validateProjectKey: ['/rest/api/3/projectvalidate/key?key=DEMO'],
  getValidProjectKey: ['/rest/api/3/projectvalidate/validProjectKey?key=DEMO'],
  getValidProjectName: ['/rest/api/3/projectvalidate/validProjectName?name=Demo'],
  getAvatars: [universal + '/type/priority/owner/1'],
  storeAvatar: [universal + '/type/priority/owner/1?size=16', png],
  deleteAvatar: [universal + '/type/priority/owner/1/avatar/10000'],
  getAvatarImageByType: [universal + '/view/type/project?size=small'],
  getAvatarImageByID: [universal + '/view/type/project/avatar/2'],
  getAvatarImageByOwner: [universal + '/view/type/user/owner/user-ada?size=large'],
  setOwnAvatar: ['/rest/gidora/1/avatar', { id: '3' }],
  getPeoplesAvatars: ['/rest/gidora/1/avatars?accountId=user-ada'],
  getCommentsByIds: ['/rest/api/3/comment/list', { ids: [1] }],
  getBulkChangelogs: ['/rest/api/3/changelog/bulkfetch', { issueIdsOrKeys: ['DEMO-1'] }],
  getChangeLogsByIds: [issue + '/changelog/list', { changelogIds: [1] }],
  getIssuePickerResource: ['/rest/api/3/issue/picker?query=DEMO'],
  matchIssues: ['/rest/api/3/jql/match', { issueIds: [20000], jqls: ['project = DEMO'] }],
  sanitiseJqlQueries: ['/rest/api/3/jql/sanitize', { queries: [{ query: 'project = DEMO', accountId: null }] }],
  getAutoCompletePost: ['/rest/api/3/jql/autocompletedata', {}],
  expandAttachmentForHumans: [file + '/expand/human'],
  expandAttachmentForMachines: [file + '/expand/raw'],
  getStatus: ['/rest/api/3/status/1'],
  getStatusCategory: ['/rest/api/3/statuscategory/new'],
  getStatusesByName: ['/rest/api/3/statuses/byNames?name=Done'],
  getProjectIssueTypeUsagesForStatus: ['/rest/api/3/statuses/1/project/10000/issueTypeUsages'],
  getProjectUsagesForStatus: ['/rest/api/3/statuses/1/projectUsages'],
  getWorkflowUsagesForStatus: ['/rest/api/3/statuses/1/workflowUsages'],
  getWorkflowProjectIssueTypeUsages: [`/rest/api/3/workflow/${defaultFlow}/project/10000/issueTypeUsages`],
  getProjectUsagesForWorkflow: [`/rest/api/3/workflow/${defaultFlow}/projectUsages`],
  getWorkflowSchemeUsagesForWorkflow: [`/rest/api/3/workflow/${defaultFlow}/workflowSchemes`],
  workflowCapabilities: ['/rest/api/3/workflows/capabilities?workflowId=' + defaultFlow],
  copyWorkflow: ['/rest/api/3/workflows/copy', { workflowId: defaultFlow, workflowName: 'Copy' }],
  readWorkflowPreviews: ['/rest/api/3/workflows/preview', { projectId: '10000', workflowIds: [defaultFlow] }],
  validateCreateWorkflows: ['/rest/api/3/workflows/create/validation', { payload: { workflows: [{ name: 'Small', ...simple }] } }],
  validateUpdateWorkflows: ['/rest/api/3/workflows/update/validation', { payload: { workflows: [{ id: defaultFlow, version: { versionNumber: 1 }, ...simple }] } }],
  listWorkflowHistory: ['/rest/api/3/workflow/history/list', { workflowId: defaultFlow }],
  readWorkflowFromHistory: ['/rest/api/3/workflow/history', { workflowId: defaultFlow, version: 2 }],
  getIssueCards: ['/rest/gidora/1/issue/DEMO-1/cards'],
  getIssueCard: ['/rest/gidora/1/issue/DEMO-1/card'],
  setIssueCard: ['/rest/gidora/1/issue/DEMO-1/card', { title: 'Invoice 4711', state: 'good', lines: [{ name: 'Amount', value: '120' }] }],
  deleteIssueCard: ['/rest/gidora/1/issue/DEMO-1/card'],
  getIssueDevelopment: ['/rest/gidora/1/issue/DEMO-1/development'],
  storeDevelopmentInformation: ['/rest/devinfo/0.10/bulk', { repositories: [{ id: 'app', name: 'App', url: pipeline.url, updateSequenceId: 1 }] }],
  getRepository: ['/rest/devinfo/0.10/repository/app'],
  deleteRepository: ['/rest/devinfo/0.10/repository/app'],
  deleteEntity: ['/rest/devinfo/0.10/repository/app/commit/hash'],
  existsByProperties: ['/rest/devinfo/0.10/existsByProperties?team=shop'],
  deleteByProperties: ['/rest/devinfo/0.10/bulkByProperties?team=shop'],
  submitDeployments: ['/rest/deployments/0.1/bulk', { deployments: [{ ...runData, deploymentSequenceNumber: 1, pipeline, description: 'Run', environment: { id: 'test', displayName: 'Test', type: 'testing' } }] }],
  getDeploymentByKey: [deploymentPath],
  getDeploymentGatingStatusByKey: [deploymentPath + '/gating-status'],
  deleteDeploymentByKey: [deploymentPath],
  deleteDeploymentsByProperty: ['/rest/deployments/0.1/bulkByProperties?team=shop'],
  submitBuilds: ['/rest/builds/0.1/bulk', { builds: [{ ...runData, pipelineId: 'shop', buildNumber: 1 }] }],
  getBuildByKey: [buildPath],
  deleteBuildByKey: [buildPath],
  deleteBuildsByProperty: ['/rest/builds/0.1/bulkByProperties?team=shop'],
  getAuditRecords: ['/rest/api/3/auditing/record'],
  getServerConfiguration: ['/rest/api/3/configuration'],
  getAnnouncement: ['/rest/gidora/1/announcement'],
  getBanner: ['/rest/api/3/announcementBanner'],
  setBanner: ['/rest/api/3/announcementBanner', { message: 'Welcome' }],
  getServerSettings: ['/rest/gidora/1/server-settings'],
  setServerSettings: ['/rest/gidora/1/server-settings', { days: 60 }],
  getSharedTimeTrackingConfiguration: [tracking],
  setSharedTimeTrackingConfiguration: [tracking, { workingHoursPerDay: 8, workingDaysPerWeek: 5, defaultUnit: 'minute', timeFormat: 'pretty' }],
  getIssueWorklog: [work],
  addWorklog: [work, { timeSpent: '1h' }],
  getWorklog: [work],
  deleteWorklog: [work],
  updateWorklog: [work, { timeSpent: '2h' }],
  getIdsOfWorklogsDeletedSince: ['/rest/api/3/worklog/deleted?since=0'],
  getIdsOfWorklogsModifiedSince: ['/rest/api/3/worklog/updated?since=0'],
  getWorklogsForIds: ['/rest/api/3/worklog/list', { ids: [1] }],
  getWorklogsByIssueIdAndWorklogId: ['/rest/internal/api/latest/worklog/bulk', { requests: [{ issueId: 20000, worklogId: 1 }] }],
  getFieldAssociationSchemes: [lists],
  createFieldAssociationScheme: [lists, { name: 'Small' }],
  updateFieldAssociationScheme: [lists + '/1', { name: 'Usual' }],
  deleteFieldAssociationScheme: [lists + '/1'],
  cloneFieldAssociationScheme: [lists + '/1/clone', { name: 'Copy' }],
  getFieldAssociationSchemeById: [lists + '/1'],
  searchFieldAssociationSchemeFields: [lists + '/1/fields'],
  getFieldAssociationSchemeItemParameters: [lists + '/1/fields/summary/parameters'],
  searchFieldAssociationSchemeProjects: [lists + '/1/projects'],
  getProjectsWithFieldSchemes: [lists + '/projects?projectId=10000'],
  associateProjectsToFieldAssociationSchemes: [lists + '/projects', { 1: { projectIds: [10000] } }],
  updateFieldsAssociatedWithSchemes: [lists + '/fields', { customfield_10001: [{ schemeIds: [1] }] }],
  removeFieldsAssociatedWithSchemes: [lists + '/fields', { customfield_10001: { schemeIds: [1] } }],
  updateFieldAssociationSchemeItemParameters: [lists + '/fields/parameters', { customfield_10001: [{ schemeIds: [1], parameters: { isRequired: true } }] }],
  removeFieldAssociationSchemeItemParameters: [lists + '/fields/parameters', { customfield_10001: [{ schemeId: 1, workTypeIds: [1], parameters: ['isRequired'] }] }],
  createAssociations: [field + '/association', direct],
  removeAssociations: [field + '/association', direct],
  getFieldProjectAssociations: [extra + '/association/project'],
  replaceCustomFieldOption: [options + '/10001/issue'],
  getProjectFields: ['/rest/api/3/projects/fields?projectId=10000&workTypeId=1'],
  getScreensForField: ['/rest/api/3/field/labels/screens'],
  getIssueTypeScreenSchemes: ['/rest/api/3/issuetypescreenscheme'],
  createIssueTypeScreenScheme: ['/rest/api/3/issuetypescreenscheme', {name: 'Types', issueTypeMappings: [{issueTypeId: 'default', screenSchemeId: '1'}]}],
  getIssueTypeScreenSchemeMappings: ['/rest/api/3/issuetypescreenscheme/mapping'],
  getIssueTypeScreenSchemeProjectAssociations: ['/rest/api/3/issuetypescreenscheme/project?projectId=10000'],
  assignIssueTypeScreenSchemeToProject: ['/rest/api/3/issuetypescreenscheme/project', {projectId: '10000', issueTypeScreenSchemeId: '1'}],
  deleteIssueTypeScreenScheme: ['/rest/api/3/issuetypescreenscheme/1'],
  updateIssueTypeScreenScheme: ['/rest/api/3/issuetypescreenscheme/1', {name: 'New name'}],
  appendMappingsForIssueTypeScreenScheme: ['/rest/api/3/issuetypescreenscheme/1/mapping', {issueTypeMappings: [{issueTypeId: '2', screenSchemeId: '1'}]}],
  updateDefaultScreenScheme: ['/rest/api/3/issuetypescreenscheme/1/mapping/default', {screenSchemeId: '1'}],
  removeMappingsFromIssueTypeScreenScheme: ['/rest/api/3/issuetypescreenscheme/1/mapping/remove', {issueTypeIds: ['2']}],
  getProjectsForIssueTypeScreenScheme: ['/rest/api/3/issuetypescreenscheme/1/project'],
  getScreens: ['/rest/api/3/screens'],
  createScreen: ['/rest/api/3/screens', {name: 'Short'}],
  addFieldToDefaultScreen: ['/rest/api/3/screens/addToDefault/comment'],
  getBulkScreenTabs: ['/rest/api/3/screens/tabs'],
  deleteScreen: ['/rest/api/3/screens/1'],
  updateScreen: ['/rest/api/3/screens/1', {name: 'Long'}],
  getAvailableScreenFields: ['/rest/api/3/screens/1/availableFields'],
  getAllScreenTabs: ['/rest/api/3/screens/1/tabs'],
  addScreenTab: ['/rest/api/3/screens/1/tabs', {name: 'More'}],
  deleteScreenTab: ['/rest/api/3/screens/1/tabs/1'],
  renameScreenTab: ['/rest/api/3/screens/1/tabs/1', {name: 'Text'}],
  getAllScreenTabFields: ['/rest/api/3/screens/1/tabs/1/fields'],
  addScreenTabField: ['/rest/api/3/screens/1/tabs/1/fields', {fieldId: 'comment'}],
  removeScreenTabField: ['/rest/api/3/screens/1/tabs/1/fields/labels'],
  moveScreenTabField: ['/rest/api/3/screens/1/tabs/1/fields/labels/move', {position: 'Last'}],
  moveScreenTab: ['/rest/api/3/screens/1/tabs/1/move/0'],
  getScreenSchemes: ['/rest/api/3/screenscheme'],
  createScreenScheme: ['/rest/api/3/screenscheme', {name: 'Small', screens: {default: 1}}],
  deleteScreenScheme: ['/rest/api/3/screenscheme/1'],
  updateScreenScheme: ['/rest/api/3/screenscheme/1', {name: 'Renamed'}],
  getScreenCatalogue: ['/rest/gidora/1/screens'],
  getHierarchy: ['/rest/api/3/project/10000/hierarchy'],
  getEpics: [`${board}/epic`],
  getEpic: ['/rest/agile/1.0/epic/DEMO-1'],
  getIssuesForEpicJSIS: ['/rest/software/1.0/epic/DEMO-1/issue'],
  moveIssuesToEpic: ['/rest/agile/1.0/epic/DEMO-1/issue', { issues: ['DEMO-2'] }],
  removeIssuesFromEpic: ['/rest/agile/1.0/epic/none/issue', { issues: ['DEMO-2'] }],
  changeScreens: ['/rest/gidora/1/screens', { version: 1, action: 'create', name: 'Short', fields: [] }],
  getNotifications: ['/rest/gidora/1/notifications'],
  getNotificationSettings: ['/rest/gidora/1/notification-settings'],
  setNotificationSettings: ['/rest/gidora/1/notification-settings', { status: 'app' }],
  getProjectNotificationSettings: ['/rest/gidora/1/notification-settings/project'],
  setProjectNotificationSettings: ['/rest/gidora/1/notification-settings/project/DEMO', { status: 'none', comment: 'general' }],
  getEmailSchedule: ['/rest/gidora/1/email-schedule'],
  setEmailSchedule: ['/rest/gidora/1/email-schedule', { timeZone: 'Europe/Berlin', daily: '08:00', quiet: { from: '20:00', to: '08:00', days: ['monday'] } }],
  getNotificationCount: ['/rest/gidora/1/notifications/count'],
  setNotificationRead: ['/rest/gidora/1/notifications/59001', { read: true }],
  readNotifications: ['/rest/gidora/1/notifications/read', { through: '59001' }],
  getNews: ['/rest/gidora/1/news'],
  getDevices: ['/rest/gidora/1/devices'],
  setDevice: ['/rest/gidora/1/devices', { endpoint: 'https://push.example.net/1', p256dh: 'key', auth: 'secret', name: 'Firefox, Linux' }],
  removeDevice: ['/rest/gidora/1/devices/60000'],
  listPrograms: ['/rest/gidora/1/oauth/apps'],
  registerProgram: ['/rest/gidora/1/oauth/apps', { name: 'Build', description: '', active: true, confidential: true, scopes: ['read:jira-work'], redirects: ['https://build.example.org/back'] }],
  editProgram: ['/rest/gidora/1/oauth/apps/reports', { name: 'Report', active: false, confidential: false, description: '', scopes: ['read:jira-work'], redirects: ['https://reports.example.org/back'] }],
  deleteProgram: ['/rest/gidora/1/oauth/apps/reports'],
  renewProgramSecret: ['/rest/gidora/1/oauth/apps/60000/secret'],
  getDynamicWebhooksForApp: ['/rest/api/3/webhook'],
  registerDynamicWebhooks: ['/rest/api/3/webhook', { url: 'https://reports.example.org/events', webhooks: [{ events: ['comment_created'], jqlFilter: '' }] }],
  deleteWebhookById: ['/rest/api/3/webhook', { webhookIds: [1] }],
  refreshWebhooks: ['/rest/api/3/webhook/refresh', { webhookIds: [1] }],
  getFailedWebhooks: ['/rest/api/3/webhook/failed'],
  listGrants: ['/rest/gidora/1/oauth/grants'],
  withdrawGrant: ['/rest/gidora/1/oauth/grants/reports'],
  programConsent: ['/rest/gidora/1/oauth/consent', { query: 'client_id=reports&redirect_uri=https://reports.example.org/back&response_type=code&scope=read:jira-work&code_challenge_method=S256&code_challenge=' + 'a'.repeat(43) }],
  getWebhooks: ['/rest/gidora/1/webhook'],
  createWebhook: ['/rest/gidora/1/webhook', { name: 'Chat', url: 'https://chat.example.com/hook', events: ['jira:issue_created'], jql: 'project = DEMO', secret: 'a secret of enough length' }],
  getWebhook: ['/rest/gidora/1/webhook/60000'],
  changeWebhook: ['/rest/gidora/1/webhook/60000', { active: false, takeOver: true }],
  deleteWebhook: ['/rest/gidora/1/webhook/60000'],
  testWebhook: ['/rest/gidora/1/webhook/60000/test'],
  getWebhookDeliveries: ['/rest/gidora/1/webhook/1/deliveries'],
  getAutomationRules: ['/rest/gidora/1/project/DEMO/rule'],
  getBulkJobs: ['/rest/gidora/1/bulk'],
  submitBulkWatch: [bulk + 'watch', selected],
  submitBulkArchive: ['/rest/gidora/1/bulk/archive', selected],
  archiveIssues: ['/rest/api/3/issue/archive', { issueIdsOrKeys: ['DEMO-1', 'DEMO-99'] }],
  unarchiveIssues: ['/rest/api/3/issue/unarchive', { issueIdsOrKeys: ['DEMO-1'] }],
  archiveIssuesAsync: ['/rest/api/3/issue/archive', { jql: 'project = DEMO' }],
  archiveProject: ['/rest/api/3/project/DEMO/archive'],
  getArchivedIssues: ['/rest/gidora/1/project/DEMO/archived-issues?query=basket'],
  submitBulkUnwatch: [bulk + 'unwatch', selected],
  submitBulkDelete: [bulk + 'delete', selected],
  submitBulkEdit: [bulk + 'fields', { ...selected, selectedActions: ['priority'], editedFieldsInput: { priority: { priorityId: '1' } } }],
  submitBulkMove: [bulk + 'move', { targetToSourcesMapping: { 'LANG,1': { issueIdsOrKeys: ['DEMO-1'], inferStatusDefaults: true } } }],
  submitBulkTransition: [bulk + 'transition', { bulkTransitionInputs: [{ ...selected, transitionId: '2' }] }],
  getBulkEditableFields: [bulk + 'fields?issueIdsOrKeys=DEMO-1'],
  getAvailableTransitions: [bulk + 'transition?issueIdsOrKeys=DEMO-1'],
  getBulkOperationProgress: ['/rest/api/3/bulk/queue/60000'],
  getTask: ['/rest/api/3/task/60000'],
  cancelTask: ['/rest/api/3/task/60000/cancel'],
  bulkFetchIssues: ['/rest/api/3/issue/bulkfetch', { issueIdsOrKeys: ['DEMO-1'] }],
  getIsWatchingIssueBulk: ['/rest/api/3/issue/watching', { issueIds: ['20000'] }],
  createIssues: ['/rest/api/3/issue/bulk', { issueUpdates: [{ fields: { project: { key: 'DEMO' }, issuetype: { name: 'Bug' }, summary: 'One' } }] }],
  getAutomationFields: ['/rest/gidora/1/project/DEMO/rule-fields'],
  createAutomationRule: ['/rest/gidora/1/project/DEMO/rule', { name: 'Label', event: 'moved', jql: 'project = DEMO', actions: [{ ruleKey: 'system:update-field', parameters: { field: 'labels', mode: 'append', value: 'moved' } }] }],
  getAutomationRule: ['/rest/gidora/1/project/DEMO/rule/1'],
  changeAutomationRule: ['/rest/gidora/1/project/DEMO/rule/1', { version: 1, active: false }],
  deleteAutomationRule: ['/rest/gidora/1/project/DEMO/rule/1'],
  getAutomationRuns: ['/rest/gidora/1/project/DEMO/rule/1/runs'],
  tryAutomationRule: ['/rest/gidora/1/project/DEMO/rule/1/try', { issue: 'DEMO-2' }],
  sendWebhookAgain: ['/rest/gidora/1/webhook/1/deliveries/15/send'],
  getDeviceSettings: ['/rest/gidora/1/device-settings'],
  setDeviceSettings: ['/rest/gidora/1/device-settings', { enabled: true }],
  getEmailSettings: ['/rest/gidora/1/email'],
  changeEmailSettings: ['/rest/gidora/1/email', { commentText: true }],
  testEmail: ['/rest/gidora/1/email/test'],
  emailPasswordLink: ['/rest/gidora/1/email/password-link', {}],
  emailInvitation: ['/rest/gidora/1/people/user-ada/invitation'],
  getEmailNotifications: ['/rest/gidora/1/email-notifications'],
  setEmailNotifications: ['/rest/gidora/1/email-notifications', false],
  stopEmails: ['/rest/gidora/1/email-stop/user-mei'],
  setLanguage: ['/rest/gidora/1/language', 'fr'],
  listPeople: ['/rest/gidora/1/people'],
  invitePerson: ['/rest/gidora/1/people', { name: 'Noam Levy', email: 'invite@example.com', administrator: false }],
  changeAccount: ['/rest/gidora/1/people/user-mei', { administrator: true }],
  passwordLink: ['/rest/gidora/1/people/user-mei/link'],
  changePassword: ['/rest/gidora/1/password', { current: 'any', password: crypto.randomUUID() }],
  resetPassword: ['/rest/gidora/1/password', { password: crypto.randomUUID() }],
  forgottenPassword: ['/rest/gidora/1/password/forgotten', { email: 'mei@example.com', language: 'de' }],
  getOidcLink: ['/rest/gidora/1/oidc/link'],
  linkOidc: ['/rest/gidora/1/oidc/link', { provider: 'main', current: 'any' }],
  unlinkOidc: ['/rest/gidora/1/oidc/link', { current: 'any' }],
  unlinkPersonOidc: ['/rest/gidora/1/people/user-mei/oidc-link'],
  getOidc: ['/rest/gidora/1/oidc'],
  getJiraRun: ['/rest/gidora/1/jira-import'],
  changeJiraRun: ['/rest/gidora/1/jira-import', { action: 'list', site: 'https://example.atlassian.net', email: 'ada@example.com', token: crypto.randomUUID() }],
  getSignInSettings: ['/rest/gidora/1/sign-in-settings'],
  changeSignInSettings: ['/rest/gidora/1/sign-in-settings', { passwords: true, accountDomains: [{ domain: 'example.com', provider: 'main' }], groups: [{ providerGroup: 'Team A', groupId: 'group-support' }], administratorGroups: ['Root'] }],
  getProvisioning: ['/rest/gidora/1/provisioning'],
  createProvisioningToken: ['/rest/gidora/1/provisioning/main/token', { keepOld: false }],
  removeProvisioning: ['/rest/gidora/1/provisioning/main'],
  releaseAccount: ['/rest/gidora/1/people/user-mei/provider'],
  startOidc: ['/rest/gidora/1/oidc/start'],
  finishOidc: ['/rest/gidora/1/oidc/callback'],
  finishSignOut: ['/rest/gidora/1/oidc/signed-out'],
  finishOidcAt: ['/rest/gidora/1/oidc/callback/partners'],
  getSession: ['/rest/gidora/1/session'],
  signIn: ['/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' }],
  signOut: ['/rest/gidora/1/session'],
  getApiTokens: ['/rest/gidora/1/tokens'],
  createApiToken: ['/rest/gidora/1/tokens', { name: 'Script' }],
  deleteApiToken: ['/rest/gidora/1/tokens/1'],
  getProjectMembers: ['/rest/gidora/1/project/DEMO/member'],
  addProjectMember: ['/rest/gidora/1/project/DEMO/member/user-former'],
  removeProjectMember: ['/rest/gidora/1/project/DEMO/member/user-mei'],
  getServerInfo: ['/rest/api/3/serverInfo'],
  getCurrentUser: ['/rest/api/3/myself'],
  searchProjects: ['/rest/api/3/project/search?query=demo'],
  createProject: ['/rest/api/3/project', { key: 'NEW', name: 'New project' }],
  getProject: ['/rest/api/3/project/DEMO'],
  updateProject: ['/rest/api/3/project/DEMO', { name: 'Renamed' }],
  deleteProject: ['/rest/api/3/project/DEMO'],
  restore: ['/rest/api/3/project/DEMO/restore'],
  restoreProject: ['/rest/gidora/1/project/10000/restore', { key: 'SHOP' }],
  createIssue: ['/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { name: 'Bug' }, summary: 'New' } }],
  getIssue: [issue],
  getVotes: [`${issue}/votes`],
  addVote: [`${issue}/votes`],
  removeVote: [`${issue}/votes`],
  getIssueWatchers: [`${issue}/watchers`],
  addWatcher: [`${issue}/watchers`, 'user-mei'],
  removeWatcher: [`${issue}/watchers?accountId=user-ada`],
  getAutoWatch: ['/rest/gidora/1/auto-watch'],
  setAutoWatch: ['/rest/gidora/1/auto-watch', false],
  editIssue: [issue, { fields: { summary: 'Changed' } }],
  deleteIssue: [issue],
  assignIssue: [`${issue}/assignee`, { accountId: 'user-mei' }],
  getEditIssueMeta: [`${issue}/editmeta`],
  getCreateIssueMetaIssueTypes: ['/rest/api/3/issue/createmeta/DEMO/issuetypes'],
  getCreateIssueMetaIssueTypeId: ['/rest/api/3/issue/createmeta/DEMO/issuetypes/1'],
  getComments: [`${issue}/comment`],
  addComment: [`${issue}/comment`, { body: doc('Hello') }],
  getComment: [`${issue}/comment/30000`],
  updateComment: [`${issue}/comment/30000`, { body: doc('Edited') }],
  deleteComment: [`${issue}/comment/30000`],
  getChangeLogs: [`${issue}/changelog`],
  getTransitions: [`${issue}/transitions`],
  doTransition: [`${issue}/transitions`, { transition: { id: '3' } }],
  // JqlQueryClause forbids all properties outside its anyOf. Check clauses separately below.
  parseJqlQueries: ['/rest/api/3/jql/parse?validation=strict', { queries: ['ORDER BY updated DESC'] }],
  getAutoComplete: ['/rest/api/3/jql/autocompletedata'],
  getFieldAutoCompleteForQueryString: ['/rest/api/3/jql/autocompletedata/suggestions?fieldName=project&fieldValue=demo'],
  searchAndReconsileIssuesUsingJql: ['/rest/api/3/search/jql?jql=project%20%3D%20DEMO&maxResults=3'],
  searchAndReconsileIssuesUsingJqlPost: ['/rest/api/3/search/jql', { jql: 'project = DEMO', fields: ['summary'] }],
  countIssues: ['/rest/api/3/search/approximate-count', { jql: 'project = DEMO' }],
  getAllDashboards: [dashboards],
  createDashboard: [dashboards, details],
  getDashboard: [dashboard],
  updateDashboard: [dashboard, details],
  copyDashboard: [dashboard + '/copy', details],
  deleteDashboard: [dashboard],
  getDashboardsPaginated: [dashboards + '/search'],
  bulkEditDashboards: [dashboards + '/bulk/edit', { action: 'changePermission', entityIds: [51000], permissionDetails: { sharePermissions: [], editPermissions: [] } }],
  setDashboardFavourite: ['/rest/gidora/1/dashboard/51000/favourite'],
  deleteDashboardFavourite: ['/rest/gidora/1/dashboard/51000/favourite'],
  getHomePage: ['/rest/gidora/1/home'],
  setHomeDashboard: ['/rest/gidora/1/dashboard/51000/home'],
  deleteHomeDashboard: ['/rest/gidora/1/dashboard/51000/home'],
  countIssuesByField: ['/rest/gidora/1/issue-counts', { filterId: '50000', field: 'status' }],
  getAllAvailableDashboardGadgets: [dashboards + '/gadgets'],
  getAllGadgets: [dashboard + '/gadget'],
  addGadget: [dashboard + '/gadget', { moduleKey: 'gidora:text' }],
  updateGadget: [dashboard + '/gadget/51001', { title: 'Notes' }],
  removeGadget: [dashboard + '/gadget/51001'],
  getDashboardItemPropertyKeys: [properties],
  setDashboardItemProperty: [properties + '/notes', { text: 'Hello' }],
  getDashboardItemProperty: [properties + '/config'],
  deleteDashboardItemProperty: [properties + '/config'],
  createFilter: ['/rest/api/3/filter', { name: 'New', jql: 'status = Done' }],
  getFilter: ['/rest/api/3/filter/50000'],
  updateFilter: ['/rest/api/3/filter/50000', { name: 'Renamed', jql: '' }],
  deleteFilter: ['/rest/api/3/filter/50000'],
  getColumns: ['/rest/api/3/filter/50001/columns'],
  setColumns: ['/rest/api/3/filter/50000/columns', { columns: ['duedate', 'summary'] }],
  resetColumns: ['/rest/api/3/filter/50001/columns'],
  getMyFilters: ['/rest/api/3/filter/my'],
  getFavouriteFilters: ['/rest/api/3/filter/favourite'],
  getFiltersPaginated: ['/rest/api/3/filter/search'],
  setFavouriteForFilter: ['/rest/api/3/filter/50001/favourite'],
  deleteFavouriteForFilter: ['/rest/api/3/filter/50000/favourite'],
  createCustomField: [field, definition],
  updateCustomField: [extra, { name: 'Colour' }],
  trashCustomField: [extra + '/trash'],
  restoreCustomField: [extra + '/restore'],
  deleteCustomField: [extra],
  getFieldUsage: ['/rest/gidora/1/field/customfield_10001/usage'],
  getTrashedFieldsPaginated: [field + '/search/trashed'],
  getFieldsPaginated: [field + '/search'],
  getContextsForField: [extra + '/context'],
  createCustomFieldContext: [extra + '/context', { name: 'Demo', projectIds: ['10000'], issueTypeIds: ['1'] }],
  updateCustomFieldContext: [extra + '/context/10001', { name: 'Usual' }],
  deleteCustomFieldContext: [extra + '/context/10002'],
  assignProjectsToCustomFieldContext: [extra + '/context/10001/project', { projectIds: ['10000'] }],
  removeCustomFieldContextFromProjects: [extra + '/context/10002/project/remove', { projectIds: ['10000'] }],
  addIssueTypesToContext: [extra + '/context/10001/issuetype', { issueTypeIds: ['1'] }],
  removeIssueTypesFromContext: [extra + '/context/10002/issuetype/remove', { issueTypeIds: ['1'] }],
  getProjectContextMapping: [extra + '/context/projectmapping'],
  getIssueTypeMappingsForContexts: [extra + '/context/issuetypemapping'],
  getCustomFieldContextsForProjectsAndIssueTypes: [extra + '/context/mapping', { mappings: [{ projectId: '10000', issueTypeId: '1' }] }],
  getContextDefaultValues: [extra + '/context/defaultValues'],
  setContextDefaultValues: [extra + '/context/defaultValues', { contexts: [{ contextId: 10001, defaultValues: [{ isAnyIssueType: true, value: { type: 'option.single', optionId: '10001' } }] }] }],
  getFieldSettings: [settings],
  addFieldSettings: [settings, { name: 'Demo', projectIds: ['10000'], issueTypeIds: [], defaultValue: '' }],
  changeFieldSettings: [settings + '/10001', { name: 'Color', projectIds: null, issueTypeIds: ['1'], defaultValue: '10001' }],
  getOptionsForContext: [options],
  createCustomFieldOption: [options, { options: [{ value: 'Blue' }] }],
  updateCustomFieldOption: [options, { options: [{ id: '10001', disabled: true }] }],
  reorderCustomFieldOptions: [options + '/move', { customFieldOptionIds: ['10001'], position: 'First' }],
  deleteCustomFieldOption: [options + '/10001'],
  getCustomFieldOption: ['/rest/api/3/customFieldOption/10001'],
  getFields: ['/rest/api/3/field'],
  getIssueAllTypes: ['/rest/api/3/issuetype'],
  searchPriorities: ['/rest/api/3/priority/search'],
  createPriority: ['/rest/api/3/priority', { name: 'Risk', statusColor: '#667085' }],
  getPriority: ['/rest/api/3/priority/2'],
  updatePriority: ['/rest/api/3/priority/2', { name: 'Defect', statusColor: '#175cd3', avatarId: 4 }],
  deletePriority: ['/rest/api/3/priority/'],
  movePriorities: ['/rest/api/3/priority/move', { ids: ['2'], position: 'First' }],
  setDefaultPriority: ['/rest/api/3/priority/default', { id: '2' }],
  getPriorityCatalogue: ['/rest/gidora/1/priorities'],
  getPrioritySchemes: ['/rest/api/3/priorityscheme'],
  createPriorityScheme: ['/rest/api/3/priorityscheme', { name: 'Support', priorityIds: [1, 2], defaultPriorityId: 1 }],
  updatePriorityScheme: ['/rest/api/3/priorityscheme/1', { name: 'Everything' }],
  deletePriorityScheme: ['/rest/api/3/priorityscheme/'],
  getPrioritiesByPriorityScheme: ['/rest/api/3/priorityscheme/1/priorities'],
  getProjectsByPriorityScheme: ['/rest/api/3/priorityscheme/1/projects'],
  getAvailablePrioritiesByPriorityScheme: ['/rest/api/3/priorityscheme/priorities/available?schemeId=1'],
  createIssueType: ['/rest/api/3/issuetype', { name: 'Incident', description: 'Something needs quick help.' }],
  getIssueType: ['/rest/api/3/issuetype/2'],
  updateIssueType: ['/rest/api/3/issuetype/2', { name: 'Defect', avatarId: 4 }],
  deleteIssueType: ['/rest/api/3/issuetype/2?alternativeIssueTypeId=1'],
  getAlternativeIssueTypes: ['/rest/api/3/issuetype/2/alternatives'],
  getIssueTypesForProject: ['/rest/api/3/issuetype/project?projectId=10000'],
  getIssueTypeCatalogue: ['/rest/gidora/1/issue-types'],
  getAllIssueTypeSchemes: ['/rest/api/3/issuetypescheme'],
  getIssueTypeSchemesMapping: ['/rest/api/3/issuetypescheme/mapping'],
  getIssueTypeSchemeForProjects: ['/rest/api/3/issuetypescheme/project?projectId=10000'],
  createIssueTypeScheme: ['/rest/api/3/issuetypescheme', { name: 'Support', issueTypeIds: ['2', '1'], defaultIssueTypeId: '1' }],
  updateIssueTypeScheme: ['/rest/api/3/issuetypescheme/1', { name: 'Everything', defaultIssueTypeId: '3' }],
  deleteIssueTypeScheme: ['/rest/api/3/issuetypescheme/'],
  addIssueTypesToIssueTypeScheme: ['/rest/api/3/issuetypescheme/1/issuetype', { issueTypeIds: [''] }],
  removeIssueTypeFromIssueTypeScheme: ['/rest/api/3/issuetypescheme/1/issuetype/'],
  reorderIssueTypesInIssueTypeScheme: ['/rest/api/3/issuetypescheme/1/issuetype/move', { issueTypeIds: ['3'], position: 'First' }],
  assignIssueTypeSchemeToProject: ['/rest/api/3/issuetypescheme/project', { projectId: '10000', issueTypeSchemeId: '1' }],
  searchResolutions: ['/rest/api/3/resolution/search'],
  getResolution: ['/rest/api/3/resolution/1'],
  createResolution: ['/rest/api/3/resolution', { name: 'Duplicate', description: 'Another issue has it.' }],
  updateResolution: ['/rest/api/3/resolution/2', { name: 'Declined' }],
  deleteResolution: ['/rest/api/3/resolution/2?replaceWith=1'],
  setDefaultResolution: ['/rest/api/3/resolution/default', { id: '2' }],
  moveResolutions: ['/rest/api/3/resolution/move', { ids: ['2'], position: 'First' }],
  findComponentsForProjects: ['/rest/api/3/component?projectIdsOrKeys=DEMO'],
  createComponent: ['/rest/api/3/component', { project: 'DEMO', name: 'Shop', description: 'What people see', leadAccountId: 'user-mei', assigneeType: 'COMPONENT_LEAD' }],
  getComponent: ['/rest/api/3/component/60000'],
  updateComponent: ['/rest/api/3/component/60000', { name: 'Web shop' }],
  deleteComponent: ['/rest/api/3/component/60000'],
  getComponentRelatedIssues: ['/rest/api/3/component/60000/relatedIssueCounts'],
  getProjectComponentsPaginated: ['/rest/api/3/project/DEMO/component?orderBy=-issueCount'],
  getProjectComponents: ['/rest/api/3/project/DEMO/components'],
  createVersion: ['/rest/api/3/version', { project: 'DEMO', name: '2.0', description: 'The big one', startDate: '2027-01-04', releaseDate: '2027-03-31' }],
  getVersion: ['/rest/api/3/version/60000?expand=issuesstatus'],
  updateVersion: ['/rest/api/3/version/60000', { name: '2.0.1', released: true }],
  moveVersion: ['/rest/api/3/version/60000/move', { position: 'First' }],
  mergeVersions: ['/rest/api/3/version/60000/mergeto/60001'],
  deleteAndReplaceVersion: ['/rest/api/3/version/60000/removeAndSwap', {}],
  getVersionRelatedIssues: ['/rest/api/3/version/60000/relatedIssueCounts'],
  getVersionUnresolvedIssues: ['/rest/api/3/version/60000/unresolvedIssueCount'],
  getProjectVersionsPaginated: ['/rest/api/3/project/DEMO/version?orderBy=-releaseDate'],
  getProjectVersions: ['/rest/api/3/project/DEMO/versions'],
  getAllVersions: [`${board}/version`],
  getRemoteIssueLinks: [remote],
  createOrUpdateRemoteIssueLink: [remote, webLink],
  deleteRemoteIssueLinkByGlobalId: [remote + '?globalId=doc'],
  getRemoteIssueLinkById: [remote + '/1'],
  updateRemoteIssueLink: [remote + '/1', webLink],
  deleteRemoteIssueLinkById: [remote + '/1'],
  linkIssues: ['/rest/api/3/issueLink', { type: { name: 'Blocks' }, inwardIssue: { key: 'DEMO-1' }, outwardIssue: { key: 'DEMO-2' } }],
  getIssueLink: ['/rest/api/3/issueLink/60000'],
  deleteIssueLink: ['/rest/api/3/issueLink/60000'],
  getIssueLinkTypes: ['/rest/api/3/issueLinkType'],
  getIssueLinkType: ['/rest/api/3/issueLinkType/1'],
  createIssueLinkType: ['/rest/api/3/issueLinkType', { name: 'Tests', inward: 'is tested by', outward: 'tests' }],
  updateIssueLinkType: ['/rest/api/3/issueLinkType/1', { name: 'Stops' }],
  deleteIssueLinkType: ['/rest/api/3/issueLinkType/4'],
  getIssueLinkTypesInUse: ['/rest/gidora/1/issue-link-types'],
  createStatuses: ['/rest/api/3/statuses', { scope: { type: 'GLOBAL' }, statuses: [{ name: 'Review', statusCategory: 'TODO' }] }],
  updateStatuses: ['/rest/api/3/statuses', { statuses: [{ id: '1', name: 'Open', statusCategory: 'TODO' }] }],
  saveStatuses: ['/rest/gidora/1/statuses', { statuses: [{ id: '1', name: 'Open', statusCategory: 'TODO', seen: { name: 'To Do', description: '', statusCategory: 'TODO' } }] }],
  renameWorkflow: ['/rest/gidora/1/workflow/00000000-0000-4000-8000-000000000001/name', { name: 'Usual', version: 1 }],
  deleteStatusesById: ['/rest/api/3/statuses?id=99'],
  getStatusesById: ['/rest/api/3/statuses?id=1'],
  search: ['/rest/api/3/statuses/search'],
  getAllWorkflowSchemes: ['/rest/api/3/workflowscheme'],
  createWorkflowScheme: ['/rest/api/3/workflowscheme', { name: 'Pair', issueTypeMappings: { '1': 'Default' } }],
  getWorkflowSchemeProjectAssociations: ['/rest/api/3/workflowscheme/project?projectId=10000'],
  assignSchemeToProject: ['/rest/api/3/workflowscheme/project', { projectId: '10000', workflowSchemeId: '1' }],
  switchWorkflowSchemeForProject: ['/rest/api/3/workflowscheme/project/switch', { projectId: '10000', targetSchemeId: '1' }],
  readWorkflowSchemes: ['/rest/api/3/workflowscheme/read', {}],
  updateSchemes: ['/rest/api/3/workflowscheme/update', { id: '2', name: 'Pair', description: '', version: { id: '2', versionNumber: 1 } }],
  getRequiredWorkflowSchemeMappings: ['/rest/api/3/workflowscheme/update/mappings', { id: '2', workflowsForIssueTypes: [] }],
  deleteWorkflowScheme: ['/rest/api/3/workflowscheme/2'],
  getWorkflowScheme: ['/rest/api/3/workflowscheme/2'],
  updateWorkflowScheme: ['/rest/api/3/workflowscheme/2', { name: 'Pair' }],
  deleteDefaultWorkflow: ['/rest/api/3/workflowscheme/2/default'],
  getDefaultWorkflow: ['/rest/api/3/workflowscheme/2/default'],
  updateDefaultWorkflow: ['/rest/api/3/workflowscheme/2/default', { workflow: 'Default' }],
  deleteWorkflowSchemeIssueType: ['/rest/api/3/workflowscheme/2/issuetype/1'],
  getWorkflowSchemeIssueType: ['/rest/api/3/workflowscheme/2/issuetype/1'],
  setWorkflowSchemeIssueType: ['/rest/api/3/workflowscheme/2/issuetype/1', { workflow: 'Default' }],
  deleteWorkflowMapping: ['/rest/api/3/workflowscheme/2/workflow?workflowName=Default'],
  getWorkflow: ['/rest/api/3/workflowscheme/2/workflow?workflowName=Default'],
  updateWorkflowMapping: ['/rest/api/3/workflowscheme/2/workflow?workflowName=Default', { workflow: 'Default' }],
  getProjectUsagesForWorkflowScheme: ['/rest/api/3/workflowscheme/2/projectUsages'],
  getWorkflowProjects: ['/rest/gidora/1/workflow-projects'],
  getWorkflowDrafts: ['/rest/gidora/1/workflow-drafts'],
  saveWorkflowDraft: [`/rest/gidora/1/workflow/${spare}/draft`, {}],
  discardWorkflowDraft: [`/rest/gidora/1/workflow/${spare}/draft`],
  publishWorkflowDraft: [`/rest/gidora/1/workflow/${spare}/draft/publish`, {}],
  searchWorkflows: ['/rest/api/3/workflows/search'],
  readWorkflows: ['/rest/api/3/workflows', { workflowNames: ['Default'] }],
  createWorkflows: ['/rest/api/3/workflows/create', { workflows: [{ name: 'New', ...simple }] }],
  updateWorkflows: ['/rest/api/3/workflows/update', { workflows: [{ id: spare, version: { versionNumber: 1 }, ...simple }] }],
  deleteInactiveWorkflow: ['/rest/api/3/workflow/' + spare],
  getUnavailableMoves: ['/rest/gidora/1/issue/DEMO-1/unavailable-moves'],
  getCommentVisibilityChoices: ['/rest/gidora/1/issue/DEMO-1/comment-visibility'],
  getProjectWorkflow: ['/rest/gidora/1/project/DEMO/workflow'],
  getBoardColumns: ['/rest/gidora/1/project/DEMO/board-columns'],
  getColumnIssues: ['/rest/gidora/1/project/DEMO/board-issues?status=1'],
  setBoardColumns: ['/rest/gidora/1/project/DEMO/board-columns', { columns: [{ name: 'Open', statuses: ['1', '2'] }] }],
  setProjectWorkflow: ['/rest/gidora/1/project/DEMO/workflow', { workflowId: '00000000-0000-4000-8000-000000000001' }],
  getStatuses: ['/rest/api/3/status'],
  getStatusCategories: ['/rest/api/3/statuscategory'],
  getAllStatuses: ['/rest/api/3/project/DEMO/statuses'],
  getAllLabels: ['/rest/api/3/label'],
  getUser: ['/rest/api/3/user?accountId=user-mei'],
  getAllUsersDefault: ['/rest/api/3/users'],
  findUsersForPicker: ['/rest/api/3/user/picker?query=Ada'],
  findUsersAndGroups: ['/rest/api/3/groupuserpicker?query=gidora'],
  findBulkAssignableUsers: ['/rest/api/3/user/assignable/multiProjectSearch?projectKeys=DEMO&query=Mei'],
  findUsersWithAllPermissions: ['/rest/api/3/user/permission/search?projectKey=DEMO&permissions=CREATE_ISSUES'],
  findUsersByQuery: ['/rest/api/3/user/search/query?query=is+reporter+of+DEMO'],
  getPermittedProjects: ['/rest/api/3/permissions/project', { permissions: ['CREATE_ISSUES'] }],
  getLocale: ['/rest/api/3/mypreferences/locale'],
  getPreference: ['/rest/api/3/mypreferences?key=autoWatch'],
  setPreference: ['/rest/api/3/mypreferences?key=autoWatch', 'false'],
  removePreference: ['/rest/api/3/mypreferences?key=autoWatch'],
  getProjectRoleDetails: ['/rest/api/3/project/DEMO/roledetails'],
  setActors: ['/rest/api/3/project/DEMO/role/2', { categorisedActors: { 'atlassian-user-role-actor': ['user-mei'] } }],
  getSecurityLevels: ['/rest/api/3/issuesecurityschemes/level'],
  searchSecuritySchemes: ['/rest/api/3/issuesecurityschemes/search'],
  searchProjectsUsingSecuritySchemes: ['/rest/api/3/issuesecurityschemes/project'],
  associateSchemesToProjects: ['/rest/api/3/issuesecurityschemes/project', { projectId: '10000', schemeId: '60000' }],
  setDefaultLevels: ['/rest/api/3/issuesecurityschemes/level/default', { defaultValues: [{ issueSecuritySchemeId: '60000', defaultLevelId: '60001' }] }],
  getIssueSecurityLevelMembers: ['/rest/api/3/issuesecurityschemes/60000/members'],
  updateIssueSecurityScheme: ['/rest/api/3/issuesecurityschemes/60000', { name: 'Team' }],
  addSecurityLevel: ['/rest/api/3/issuesecurityschemes/60000/level', { levels: [{ name: 'Team' }] }],
  updateSecurityLevel: ['/rest/api/3/issuesecurityschemes/60000/level/60001', { name: 'Team' }],
  removeLevel: ['/rest/api/3/issuesecurityschemes/60000/level/60001'],
  addSecurityLevelMembers: ['/rest/api/3/issuesecurityschemes/60000/level/60001/member', { members: [{ type: 'reporter' }] }],
  removeMemberFromSecurityLevel: ['/rest/api/3/issuesecurityschemes/60000/level/60001/member/60002'],
  findUsers: ['/rest/api/3/user/search?query=ada'],
  findUsersWithBrowsePermission: ['/rest/api/3/user/viewissue/search?projectKey=DEMO'],
  bulkGetUsers: ['/rest/api/3/user/bulk?accountId=ada'],
  findAssignableUsers: ['/rest/api/3/user/assignable/search?project=DEMO'],
  getAllUsers: ['/rest/api/3/users/search'],
  findGroups: ['/rest/api/3/groups/picker?query=users'],
  createGroup: ['/rest/api/3/group', { name: 'Designers' }],
  renameGroup: ['/rest/gidora/1/group/group-support', { name: 'Support' }],
  removeGroup: ['/rest/api/3/group?groupId=group-support'],
  addUserToGroup: ['/rest/api/3/group/user?groupId=group-support', { accountId: 'user-ada' }],
  removeUserFromGroup: ['/rest/api/3/group/user?groupId=group-support&accountId=user-mei'],
  getUserGroups: ['/rest/api/3/user/groups?accountId=user-ada'],
  getManagedGroups: ['/rest/gidora/1/group'],
  getProjectGroups: ['/rest/gidora/1/project/DEMO/group'],
  findGroupsToMention: ['/rest/gidora/1/group/mention/search?projectKey=DEMO'],
  addAttachment: [issue + '/attachments', form],
  getAttachment: [file],
  removeAttachment: [file],
  getAttachmentContent: ['/rest/api/3/attachment/content/58002'],
  getAttachmentThumbnail: ['/rest/api/3/attachment/thumbnail/58001'],
  getAttachmentMeta: ['/rest/api/3/attachment/meta'],
  getFileLimits: ['/rest/gidora/1/files'],
  setDefaultFileLimit: ['/rest/gidora/1/files', { limit: 100 << 20 }],
  getProjectFileUse: ['/rest/gidora/1/project/DEMO/files'],
  setProjectFileLimit: ['/rest/gidora/1/project/DEMO/files', { limit: null }],
  bulkGetGroups: ['/rest/api/3/group/bulk'],
  getUsersFromGroup: ['/rest/api/3/group/member?groupname=gidora-users'],
  getAllPermissions: ['/rest/api/3/permissions'],
  getBulkPermissions: ['/rest/api/3/permissions/check', { globalPermissions: ['USER_PICKER'], projectPermissions: [{ projects: [10000], issues: [20000], permissions: ['EDIT_ISSUES'] }] }],
  getMyPermissions: ['/rest/api/3/mypermissions?permissions=EDIT_ISSUES,BROWSE_PROJECTS'],
  createUser: ['/rest/api/3/user', { emailAddress: 'new@example.com', products: [] }],
  createProjectRole: ['/rest/api/3/role', { name: 'Review' }],
  getProjectRoleById: ['/rest/api/3/role/1'],
  partialUpdateProjectRole: ['/rest/api/3/role/2', { description: 'A team' }],
  fullyUpdateProjectRole: ['/rest/api/3/role/2', { name: 'Team' }],
  deleteProjectRole: ['/rest/api/3/role/3'],
  getRoleDetails: ['/rest/gidora/1/role/3'],
  setRoleDetails: ['/rest/gidora/1/role/3', { version: 1, default: true }],
  getIssueSecuritySchemes: ['/rest/api/3/issuesecurityschemes'],
  createIssueSecurityScheme: ['/rest/api/3/issuesecurityschemes', { name: 'Private', levels: [{ name: 'Secret' }] }],
  getIssueSecurityScheme: ['/rest/api/3/issuesecurityschemes/60000'],
  deleteSecurityScheme: ['/rest/api/3/issuesecurityschemes/60000'],
  getSecurityLevelMembers: ['/rest/api/3/issuesecurityschemes/level/member'],
  getProjectIssueSecurityScheme: ['/rest/api/3/project/DEMO/issuesecuritylevelscheme'],
  getSecurityLevelsForProject: ['/rest/api/3/project/DEMO/securitylevel'],
  getIssueSecurityLevel: ['/rest/api/3/securitylevel/60001'],
  saveIssueSecurity: ['/rest/gidora/1/security', { project: 'DEMO', version: 0, previous: 0, schemeId: 60000 }],
  getEvents: ['/rest/api/3/events'],
  notify: ['/rest/api/3/issue/DEMO-1/notify', { textBody: 'Please look', to: { users: [{ accountId: 'user-mei' }] } }],
  getNotificationSchemes: ['/rest/api/3/notificationscheme?expand=all'],
  createNotificationScheme: ['/rest/api/3/notificationscheme', { name: 'Quiet', notificationSchemeEvents: [{ event: { id: '1' }, notifications: [{ notificationType: 'Group', parameter: 'Customer support' }] }] }],
  getNotificationSchemeToProjectMappings: ['/rest/api/3/notificationscheme/project'],
  getNotificationScheme: ['/rest/api/3/notificationscheme/1?expand=all'],
  updateNotificationScheme: ['/rest/api/3/notificationscheme/1', { name: 'Usual', version: 1 }],
  addNotifications: ['/rest/api/3/notificationscheme/1/notification', { notificationSchemeEvents: [{ event: { id: '1' }, notifications: [{ notificationType: 'Reporter' }] }] }],
  deleteNotificationScheme: ['/rest/api/3/notificationscheme/2'],
  removeNotificationFromNotificationScheme: ['/rest/api/3/notificationscheme/1/notification/1'],
  getNotificationSchemeForProject: ['/rest/api/3/project/DEMO/notificationscheme'],
  setDefaultPermissionScheme: ['/rest/gidora/1/permissionscheme/1/default'],
  getAllPermissionSchemes: ['/rest/api/3/permissionscheme?expand=permissions'],
  createPermissionScheme: ['/rest/api/3/permissionscheme', { name: 'Open' }],
  getPermissionScheme: [scheme + '?expand=permissions'],
  updatePermissionScheme: [scheme, { name: 'Usual', version: 1 }],
  deletePermissionScheme: ['/rest/api/3/permissionscheme/60000'],
  getPermissionSchemeGrants: [scheme + '/permission'],
  createPermissionGrant: [scheme + '/permission', { permission: 'EDIT_ISSUES', holder: { type: 'reporter' } }],
  getPermissionSchemeGrant: [scheme + '/permission/1'],
  deletePermissionSchemeEntity: [scheme + '/permission/27'],
  getAssignedPermissionScheme: ['/rest/api/3/project/DEMO/permissionscheme'],
  assignPermissionScheme: ['/rest/api/3/project/DEMO/permissionscheme', { id: 1 }],
  getProjectAccess: ['/rest/gidora/1/project/DEMO/access?accountId=user-mei'],
  getAllProjectRoles: ['/rest/api/3/role'],
  getProjectRoles: ['/rest/api/3/project/DEMO/role'],
  getProjectRole: ['/rest/api/3/project/DEMO/role/2'],
  addActorUsers: ['/rest/api/3/project/DEMO/role/1', { user: ['user-mei'] }],
  deleteActor: ['/rest/api/3/project/DEMO/role/2?user=user-mei'],
  getAllBoards: ['/rest/agile/1.0/board?projectKeyOrId=DEMO'],
  getProjectBoards: ['/rest/gidora/1/project/DEMO/boards'],
  createProjectBoard: ['/rest/gidora/1/project/DEMO/boards', { name: 'Bugs', jql: 'type = Bug' }],
  updateBoard: ['/rest/gidora/1/board/1', { name: 'Everything', jql: '' }],
  getDefaultShareScope: ['/rest/api/3/filter/defaultShareScope'],
  setDefaultShareScope: ['/rest/api/3/filter/defaultShareScope', { scope: 'PRIVATE' }],
  changeFilterOwner: ['/rest/api/3/filter/50000/owner', { accountId: 'user-mei' }],
  getSharePermissions: ['/rest/api/3/filter/50000/permission'],
  addSharePermission: ['/rest/api/3/filter/50000/permission', { type: 'authenticated' }],
  getSharePermission: ['/rest/api/3/filter/50000/permission/60000'],
  deleteSharePermission: ['/rest/api/3/filter/50000/permission/60000'],
  getIssueNavigatorDefaultColumns: ['/rest/api/3/settings/columns'],
  setIssueNavigatorDefaultColumns: ['/rest/api/3/settings/columns', { columns: ['summary', 'duedate'] }],
  createBoard: ['/rest/agile/1.0/board', { name: 'Second', type: 'kanban', filterId: 50000, location: { type: 'project', projectKeyOrId: 'DEMO' } }],
  getBoard: [board],
  getBoardByFilterId: ['/rest/agile/1.0/board/filter/50000'],
  getProjects: [board + '/project'],
  getProjectsFull: [board + '/project/full'],
  getFeaturesForBoard: [board + '/features'],
  toggleFeatures: [board + '/features', { feature: 'BOARD', enabling: false }],
  getReportsForBoard: [board + '/reports'],
  getAllQuickFilters: [board + '/quickfilter'],
  getQuickFilter: [board + '/quickfilter/60000'],
  createQuickFilter: ['/rest/gidora/1/board/1/quickfilter', { name: 'Bugs', jql: 'type = Bug' }],
  updateQuickFilter: ['/rest/gidora/1/board/1/quickfilter/60000', { name: 'Tasks', jql: 'type = Task' }],
  deleteQuickFilter: ['/rest/gidora/1/board/1/quickfilter/60000'],
  getApproximateIssueCountForBacklog: [boardIssues + '/backlog/approximate-count'],
  getApproximateIssueCountForBoard: [boardIssues + '/issue/approximate-count'],
  getBoardIssuesForSprintJSIS: [boardIssues + '/sprint/60000/issue'],
  moveIssuesToBacklog: ['/rest/agile/1.0/backlog/issue', { issues: ['DEMO-2'] }],
  deleteBoard: [board],
  getConfiguration: [`${board}/configuration`],
  getIssuesForBoardJSIS: [`${boardIssues}/issue`],
  getIssuesForBacklogJSIS: [`${boardIssues}/backlog`],
  rankIssues: ['/rest/agile/1.0/issue/rank', { issues: ['DEMO-3'], rankBeforeIssue: 'DEMO-1' }],
  moveIssuesToBacklogForBoard: ['/rest/agile/1.0/backlog/1/issue', { issues: ['DEMO-2'] }],
  moveIssuesToBoard: [`${board}/issue`, { issues: ['DEMO-6'] }],
  getAllSprints: [`${board}/sprint?state=active,future`],
  createSprint: ['/rest/agile/1.0/sprint', { name: 'Week 1', originBoardId: 1 }],
  getSprint: [sprint],
  partiallyUpdateSprint: [sprint, { goal: 'Faster search' }],
  updateSprint: [sprint, { name: 'Week 2' }],
  deleteSprint: [sprint],
  getIssuesForSprintJSIS: ['/rest/software/1.0/sprint/60000/issue'],
  moveIssuesToSprintAndRank: [`${sprint}/issue`, { issues: ['DEMO-1'] }],
  getSprintCounts: [`${ownSprint}/counts`],
  getSprintReport: [`${ownSprint}/report?timeZone=UTC`],
  getVelocity: ['/rest/gidora/1/project/DEMO/velocity'],
  getStatusHistory: ['/rest/gidora/1/project/DEMO/status-history?from=2027-01-01&to=2027-01-31&timeZone=UTC'],
  getFilterProgress: ['/rest/gidora/1/filter/50001/progress?from=2027-01-01&to=2027-01-31&timeZone=UTC'],
  completeSprint: [`${ownSprint}/complete`, { finished: 0, unfinished: 0 }],
  swapSprint: [`${sprint}/swap`, { sprintToSwapWith: 60001 }],
  getClosedSprints: ['/rest/gidora/1/project/DEMO/closed-sprints'],
  getEstimation: ['/rest/gidora/1/project/DEMO/estimation'],
  setEstimation: ['/rest/gidora/1/project/DEMO/estimation', { fieldId: null }],
  getBacklogEstimates: ['/rest/gidora/1/project/DEMO/backlog-estimates'],
  getIssueEstimationForBoard: ['/rest/agile/1.0/issue/DEMO-1/estimation?boardId=1'],
  estimateIssueForBoard: ['/rest/agile/1.0/issue/DEMO-1/estimation?boardId=1', { value: '2.5' }],
  getBacklogSettings: ['/rest/gidora/1/project/DEMO/backlog-settings'],
  setBacklogSettings: ['/rest/gidora/1/project/DEMO/backlog-settings', { withoutFinished: true }],
  getIssuePropertyKeys: [`${issue}/properties`],
  getIssueProperty: [`${issue}/properties/example`],
  setIssueProperty: [`${issue}/properties/example`, { example: true }],
  deleteIssueProperty: [`${issue}/properties/example`],
  getCommentPropertyKeys: ['/rest/api/3/comment/30000/properties'],
  getCommentProperty: ['/rest/api/3/comment/30000/properties/example'],
  setCommentProperty: ['/rest/api/3/comment/30000/properties/example', { example: true }],
  deleteCommentProperty: ['/rest/api/3/comment/30000/properties/example'],
  getProjectPropertyKeys: ['/rest/api/3/project/DEMO/properties'],
  getProjectProperty: ['/rest/api/3/project/DEMO/properties/example'],
  setProjectProperty: ['/rest/api/3/project/DEMO/properties/example', { example: true }],
  deleteProjectProperty: ['/rest/api/3/project/DEMO/properties/example'],
  getUserPropertyKeys: ['/rest/api/3/user/properties'],
  getUserProperty: ['/rest/api/3/user/properties/example'],
  setUserProperty: ['/rest/api/3/user/properties/example', { example: true }],
  deleteUserProperty: ['/rest/api/3/user/properties/example'],
  getIssueTypePropertyKeys: ['/rest/api/3/issuetype/1/properties'],
  getIssueTypeProperty: ['/rest/api/3/issuetype/1/properties/example'],
  setIssueTypeProperty: ['/rest/api/3/issuetype/1/properties/example', { example: true }],
  deleteIssueTypeProperty: ['/rest/api/3/issuetype/1/properties/example'],
  getBoardPropertyKeys: [`${board}/properties`],
  getBoardProperty: [`${board}/properties/example`],
  setBoardProperty: [`${board}/properties/example`, { example: true }],
  deleteBoardProperty: [`${board}/properties/example`],
  getPropertiesKeys: [`${sprint}/properties`],
  getProperty: [`${sprint}/properties/example`],
  setProperty: [`${sprint}/properties/example`, { example: true }],
  deleteProperty: [`${sprint}/properties/example`],
  bulkSetIssuesPropertiesList: ['/rest/api/3/issue/properties', { entitiesIds: [20000], properties: { example: { ok: true } } }],
  bulkSetIssuePropertiesByIssue: ['/rest/api/3/issue/properties/multi', { issues: [{ issueID: 20000, properties: { example: { ok: true } } }] }],
  bulkDeleteIssueProperty: ['/rest/api/3/issue/properties/example', { entityIds: [20000] }],
  bulkSetIssueProperty: ['/rest/api/3/issue/properties/example', { filter: { entityIds: [20000] }, value: { ok: true } }],
}

/** Turns passwords off, which takes an administrator who came through the provider: Mei. */
async function withoutPasswords() {
  handle = createMockServer('Example')
  await call('PUT', '/rest/gidora/1/people/user-mei', { administrator: true })
  await call('GET', ...examples.startOidc)
  await call('PUT', '/rest/gidora/1/sign-in-settings', { passwords: false, accountDomains: [] })
}

describe('the contract', () => {
  it('has exactly the operations listed in operations.json and overlay.json', () => {
    const listed = JSON.parse(readFileSync('../api/operations.json', 'utf8')) as Record<string, Record<string, string[]>>
    const { paths } = JSON.parse(readFileSync('../api/overlay.json', 'utf8')) as { paths: Record<string, Record<string, { operationId: string }>> }
    const own = Object.values(paths).flatMap((methods) => Object.values(methods).map((o) => o.operationId))
    // Two published APIs have an operation of this name.
    const named = (source: string, id: string) => source === 'platform' && id === 'getConfiguration' ? 'getServerConfiguration' : id
    const ids = [...Object.entries(listed).flatMap(([source, items]) => Object.values(items).flat().map((id) => named(source, id))), ...own]
    expect(operationList.map((o) => o.id).sort()).toEqual(ids.sort())
  })

  // The stream of getNews has no end to wait for. It has a test of its own.
  it.each(operationList.filter((o) => o.id !== 'getNews'))('$id answers as the contract says', async ({ id, method, path, status }) => {
    if (path.includes('/workflow/history')) await call('PUT', ...examples.renameWorkflow)
    if (id === 'expandAttachmentForHumans' || id === 'expandAttachmentForMachines') {
      const data = new FormData()
      data.append('file', new File(['PK\x05\x06', new Uint8Array(18)], 'empty.zip', { type: 'application/zip' }))
      const added = await call('POST', issue + '/attachments', data)
      examples[id][0] = path.replace('{id}', added.body[0].id)
    }
    if (path.includes('/workflowscheme') && id !== 'createWorkflowScheme') await call('POST', ...examples.createWorkflowScheme)
    if (path.includes('/epic')) await call('PUT', issue, { fields: { issuetype: { id: '4' } } })
    if (path.includes('{taskId}')) await call('POST', ...examples.submitBulkWatch)
    if (id === 'deleteScreen' || id === 'deleteScreenScheme' || id === 'deleteIssueTypeScreenScheme') {
      const create = { deleteScreen: 'createScreen', deleteScreenScheme: 'createScreenScheme', deleteIssueTypeScreenScheme: 'createIssueTypeScreenScheme' } as const
      const { body } = await call('POST', ...examples[create[id]])
      examples[id][0] = examples[id][0].replace(/\d+$/, String(body.id))
    }
    if (id === 'deleteFieldAssociationScheme') examples[id][0] = lists + '/' + (await call('POST', ...examples.createFieldAssociationScheme)).body.id
    if (path.startsWith(lists + '/fields') || path === field + '/association') await call('POST', field, definition)
    if (id === 'deleteScreenTab') await call('POST', ...examples.addScreenTab)
    if (id === 'removeMappingsFromIssueTypeScreenScheme') await call('PUT', ...examples.appendMappingsForIssueTypeScreenScheme)
    if (id === 'removeVote') await call('POST', ...examples.addVote)
    if (id === 'linkOidc') handle = createMockServer('Example')
    if (id === 'unlinkOidc' || id === 'unlinkPersonOidc') {
      handle = createMockServer('Example')
      await call('GET', ...examples.startOidc)
      if (id === 'unlinkPersonOidc') await call('POST', '/rest/gidora/1/session', { email: 'ada@example.com', password: 'any' })
    }
    if (id === 'getProvisioning' || id === 'createProvisioningToken' || id === 'removeProvisioning' || id === 'releaseAccount') {
      handle = createMockServer('Example', [{ accountId: 'user-mei', provider: 'main', active: false }])
      if (id !== 'createProvisioningToken') await call('POST', ...examples.createProvisioningToken)
    }
    if (id === 'addIssueTypesToIssueTypeScheme' || id === 'removeIssueTypeFromIssueTypeScheme') {
      const { body } = await call('POST', ...examples.createIssueType)
      if (id === 'addIssueTypesToIssueTypeScheme') examples[id][1] = { issueTypeIds: [body.id] }
      else {
        await call('PUT', '/rest/api/3/issuetypescheme/1/issuetype', { issueTypeIds: [body.id] })
        examples[id][0] = '/rest/api/3/issuetypescheme/1/issuetype/' + body.id
      }
    }
    if (id === 'getWorklog' || id === 'deleteWorklog' || id === 'updateWorklog') examples[id][0] = work + '/' + (await call('POST', ...examples.addWorklog)).body.id
    if (id === 'deleteIssueTypeScheme') examples[id][0] = '/rest/api/3/issuetypescheme/' + (await call('POST', ...examples.createIssueTypeScheme)).body.issueTypeSchemeId
    if (id === 'deletePriority') examples[id][0] = '/rest/api/3/priority/' + (await call('POST', ...examples.createPriority)).body.id
    if (id === 'deletePriorityScheme') examples[id][0] = '/rest/api/3/priorityscheme/' + (await call('POST', ...examples.createPriorityScheme)).body.id
    if (id === 'deleteStatusesById') {
      const created = await call('POST', ...examples.createStatuses)
      examples[id][0] = '/rest/api/3/statuses?id=' + created.body[0].id
    }
    if (id === 'deleteInactiveWorkflow' || id === 'updateWorkflows') {
      const created = await call('POST', ...examples.createWorkflows)
      const flow = created.body.workflows[0]
      if (id === 'deleteInactiveWorkflow') examples[id][0] = '/rest/api/3/workflow/' + flow.id
      else examples[id][1] = { workflows: [{ id: flow.id, version: flow.version, ...simple }] }
    }
    if (id.endsWith('WorkflowDraft') || id === 'getWorkflowDrafts') {
      const flow = (await call('POST', ...examples.createWorkflows)).body.workflows[0]
      const seen = { name: 'To Do', description: '', statusCategory: 'TODO' }
      const body = { baseVersion: 1, transitions: flow.transitions, statuses: [{ statusReference: flow.statuses[0].statusReference, ...seen, seen }] }
      const draft = `/rest/gidora/1/workflow/${flow.id}/draft`
      if (id === 'saveWorkflowDraft') examples[id] = [draft, body]
      else {
        const { revision } = (await call('PUT', draft, body)).body
        if (id === 'discardWorkflowDraft') examples[id][0] = `${draft}?revision=${revision}`
        if (id === 'publishWorkflowDraft') examples[id] = [draft + '/publish', { revision }]
      }
    }
    if (examples[id][0].startsWith(extra) || examples[id][0].startsWith(settings) || id === 'getFieldUsage' || id === 'getCustomFieldOption') {
      await call('POST', field, definition)
      await call('POST', options, { options: [{ value: 'Red' }] })
      if (id === 'restoreCustomField' || id === 'deleteCustomField') await call('POST', extra + '/trash')
      if (['deleteCustomFieldContext', 'removeCustomFieldContextFromProjects', 'removeIssueTypesFromContext'].includes(id)) await call('POST', ...examples.createCustomFieldContext)
      // Two contexts can't both be for all projects.
      if (id === 'removeCustomFieldContextFromProjects') await call('DELETE', extra + '/context/10001')
    }
    if (['getSecurityLevels', 'searchSecuritySchemes', 'searchProjectsUsingSecuritySchemes', 'associateSchemesToProjects', 'setDefaultLevels', 'getIssueSecurityLevelMembers', 'updateIssueSecurityScheme', 'addSecurityLevel', 'updateSecurityLevel', 'removeLevel', 'addSecurityLevelMembers', 'removeMemberFromSecurityLevel', 'getIssueSecurityScheme', 'deleteSecurityScheme', 'getProjectIssueSecurityScheme', 'getIssueSecurityLevel', 'saveIssueSecurity'].includes(id)) await call('POST', ...examples.createIssueSecurityScheme)
    if (id === 'removeMemberFromSecurityLevel') await call('PUT', ...examples.addSecurityLevelMembers)
    if (id === 'getProjectIssueSecurityScheme') await call('PUT', ...examples.saveIssueSecurity)
    if (id === 'unarchiveIssues' || id === 'getArchivedIssues') await call('PUT', ...examples.archiveIssues)
    if (id === 'restore' || id === 'restoreProject') await call('DELETE', ...examples.deleteProject)
    if (id === 'getIssueCard' || id === 'deleteIssueCard') await call('PUT', ...examples.setIssueCard)
    if (id === 'getRepository') await call('POST', ...examples.storeDevelopmentInformation)
    if (id === 'getBuildByKey') await call('POST', ...examples.submitBuilds)
    if (id === 'getDeploymentByKey' || id === 'getDeploymentGatingStatusByKey') await call('POST', ...examples.submitDeployments)
    if (id === 'renewProgramSecret') await call('POST', ...examples.registerProgram)
    if (path.startsWith('/rest/gidora/1/webhook/')) await call('POST', ...examples.createWebhook)
    if (path.includes('/component') && id !== 'createComponent') await call('POST', ...examples.createComponent)
    if (id !== 'createVersion' && /\/version(s|\/|$)/.test(path)) await call('POST', ...examples.createVersion)
    if (id === 'mergeVersions') await call('POST', '/rest/api/3/version', { project: 'DEMO', name: '3.0' })
    if (path.includes('remotelink/{linkId}') || id === 'deleteRemoteIssueLinkByGlobalId') await call('POST', remote, webLink)
    else if (path.includes('{linkId}')) await call('POST', ...examples.linkIssues)
    if (id === 'setDevice' || id === 'removeDevice') await call('PUT', ...examples.setDeviceSettings)
    if (id === 'removeDevice') await call('PUT', ...examples.setDevice)
    if (id === 'getSharePermission' || id === 'deleteSharePermission') await call('POST', ...examples.addSharePermission)
    if (id === 'deleteNotificationScheme') examples[id][0] = '/rest/api/3/notificationscheme/' + (await call('POST', ...examples.createNotificationScheme)).body.id
    if (id === 'deletePermissionScheme') await call('POST', ...examples.createPermissionScheme)
    if (id === 'getIssueEstimationForBoard' || id === 'estimateIssueForBoard') {
      await call('POST', field, { ...definition, type: definition.type.replace('select', 'float') })
      await call('PUT', '/rest/gidora/1/project/DEMO/estimation', { fieldId: 'customfield_10001' })
    }
    // The last board of a project stays.
    if (id === 'deleteBoard') await call('POST', ...examples.createProjectBoard)
    if (id === 'toggleFeatures') return expect((await call(method, ...examples[id])).status).toBe(400)
    if (path.includes('{quickFilterId}')) await call('POST', ...examples.createQuickFilter)
    if (path.includes('{sprintId}')) await call('POST', ...examples.createSprint)
    if (id === 'swapSprint') await call('POST', ...examples.createSprint)
    if (id === 'getClosedSprints') {
      await call('POST', ...examples.createSprint)
      await call('POST', sprint, { state: 'active', ...dates })
      await call('POST', sprint, { state: 'closed' })
    }
    if (id === 'completeSprint') await call('POST', sprint, { state: 'active', ...dates })
    // The properties that get or delete one need it to exist first.
    const withProperty = new Set<OperationId>(['getIssueProperty', 'deleteIssueProperty', 'getCommentProperty', 'deleteCommentProperty',
      'getProjectProperty', 'deleteProjectProperty', 'getUserProperty', 'deleteUserProperty', 'getIssueTypeProperty', 'deleteIssueTypeProperty',
      'getBoardProperty', 'deleteBoardProperty', 'getProperty', 'deleteProperty'])
    if (withProperty.has(id)) await call('PUT', examples[id][0], { example: true })
    if (id === 'resetPassword' || id === 'emailPasswordLink') Object.assign(examples[id][1]!, (await call('POST', ...examples.passwordLink)).body)
    if (id === 'emailInvitation') await withoutPasswords()
    if (path.startsWith(categories + '/')) await call('POST', ...examples.createProjectCategory)
    if (id === 'deleteProjectAvatar') await call('POST', ...examples.createProjectAvatar)
    if (id === 'deleteAvatar') await call('POST', ...examples.storeAvatar)
    const reply = await call(method, ...examples[id])
    // The browser mock only has a session, never a delegated access token.
    if (path.startsWith('/rest/api/3/webhook')) return expect(reply.status).toBe(403)
    expect(reply.status, JSON.stringify(reply.body)).toBe(status)
    if (status === 204 || status === 302) return expect(reply.body).toBeUndefined()
    if (id === 'getAttachmentThumbnail') return expect(reply.body).toBeTruthy()
    if (id === 'getAttachmentContent') return expect(reply.body).toContain('fine until')
    if (id.startsWith('getAvatarImageBy')) return expect(reply.body).toContain('<svg')

    const { content } = (contract as { paths: Record<string, Record<string, { responses: Record<string, { content?: object }> }>> })
      .paths[path]![method.toLowerCase()]!.responses[String(status)]!
    if (!content) return expect(reply.body).toBeUndefined()
    const type = 'application/json'
    if (!(content as Record<string, { schema?: object }>)[type]?.schema) {
      if (id === 'getBulkScreenTabs') return expect(reply.body[0].tabs[0].id).toBe(1)
      if (path.endsWith('/estimation')) return expect(reply.body).toEqual({ fieldId: 'customfield_10001', value: method === 'PUT' ? '2.5' : null })
      if (path.includes('/epic')) return expect(reply.body.values?.[0] ?? reply.body).toMatchObject({ id: 20000, done: false })
      if (id === 'getAllVersions') return expect(reply.body.values).toMatchObject([{ name: '2.0', released: false }])
      // The agile specification gives the property answers no schema; the
      // platform ones name theirs, and the properties answer the same shapes.
      if (path.endsWith('/properties') || path.endsWith('/properties/{propertyKey}')) {
        const validate = ajv.compile({ $ref: path.endsWith('/properties') ? 'contract#/components/schemas/PropertyKeys' : 'contract#/components/schemas/EntityProperty' })
        validate(reply.body)
        return expect(validate.errors ?? []).toEqual([])
      }
      // The specification doesn't say what sprints look like. The overlay does.
      expect(path).toContain('sprint')
      for (const item of reply.body.values ?? [reply.body]) {
        const validate = ajv.compile({ $ref: 'contract#/components/schemas/Sprint' })
        validate(item)
        expect(validate.errors ?? []).toEqual([])
      }
      return
    }
    const at = pointer('paths', path, method.toLowerCase(), 'responses', String(status), 'content', type, 'schema')
    const validate = ajv.compile({ $ref: `contract#${at}` })
    validate(reply.body)
    expect(validate.errors ?? []).toEqual([])
  })
})

describe('the mock server', () => {
  it('tells open pages of news until someone signs out', async () => {
    const reply = await handle(new Request('http://localhost/rest/gidora/1/news'))
    expect(reply.headers.get('Content-Type')).toBe('text/event-stream')
    const reader = reply.body!.pipeThrough(new TextDecoderStream()).getReader()
    const news = { done: false, value: 'event: news\ndata: 1\n\n' }
    expect(await reader.read()).toEqual(news)
    await call('PUT', ...examples.setNotificationRead)
    expect(await reader.read()).toEqual(news)
    await call('DELETE', '/rest/gidora/1/session')
    expect((await reader.read()).done).toBe(true)
    expect((await handle(new Request('http://localhost/rest/gidora/1/news'))).status).toBe(401)
  })

  it('limits membersOf to administrators even without validation', async () => {
    const count = async (jql: string) => (await call('POST', '/rest/api/3/search/approximate-count', { jql })).body.count
    const jql = 'assignee in membersOf("gidora-administrators")'
    expect(await count(jql)).toBeGreaterThan(0)
    expect(await count(jql)).toBe(await count('assignee = currentUser()'))
    await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
    for (const group of ['Customer support', 'Missing']) {
      const queries = ['reporter in membersOf("' + group + '")']
      expect((await call('POST', '/rest/api/3/jql/parse?validation=none', { queries })).status).toBe(400)
    }
  })

  it('lets a provider manage accounts until an administrator takes them over', async () => {
    handle = createMockServer('Example', [{ accountId: 'user-mei', provider: 'main', active: false }, { accountId: 'user-noam', provider: 'main', active: true }])
    const [provisioning, mei] = ['/rest/gidora/1/provisioning', '/rest/gidora/1/people/user-mei']
    const settings = { passwords: true, accountDomains: [], groupsSource: 'scim' }
    expect((await call('PUT', '/rest/gidora/1/sign-in-settings', settings)).body.errors).toHaveProperty('groupsSource')
    await call('POST', provisioning + '/main/token', { keepOld: true })
    expect((await call('GET', provisioning)).body[0]).not.toHaveProperty('oldTokenUntil')
    await call('POST', provisioning + '/main/token', { keepOld: true })
    expect((await call('GET', provisioning)).body[0]).toHaveProperty('oldTokenUntil')
    expect((await call('PUT', '/rest/gidora/1/sign-in-settings', settings)).status).toBe(204)
    expect((await call('GET', '/rest/gidora/1/people?query=mei')).body[0]).toMatchObject({ managedBy: { name: 'Example' }, deactivatedByProvider: true })
    expect((await call('PUT', mei, { active: true })).status).toBe(409)
    expect((await call('DELETE', mei + '/provider')).status).toBe(204)
    expect((await call('PUT', mei, { active: true })).status).toBe(204)
    expect((await call('DELETE', provisioning + '/main')).status).toBe(204)
    expect((await call('GET', provisioning)).body).toMatchObject([{ id: 'main', accounts: 1 }])
    expect((await call('DELETE', provisioning + '/main?release=true')).status).toBe(204)
    expect((await call('DELETE', provisioning + '/main?release=true')).status).toBe(404)
  })

  const keys = (body: { issues: { key: string }[] }) => body.issues.map((i) => i.key)

  it('keeps deleted projects for server administrators', async () => {
    const list = '/rest/api/3/project/search?status=deleted'
    const restore = '/rest/gidora/1/project/10000/restore'
    await call('DELETE', '/rest/api/3/project/DEMO')
    expect((await call('GET', '/rest/api/3/issue/DEMO-1')).status).toBe(404)
    expect((await call('GET', '/rest/api/3/project/search')).body.total).toBe(1)
    expect((await call('GET', list)).body.values).toMatchObject([{ key: 'DEMO', deleted: true, deletedBy: { accountId: 'user-ada' } }])
    await call('POST', '/rest/api/3/project', { key: 'DEMO', name: 'Other' })
    expect((await call('POST', restore, {})).body.errors).toHaveProperty('projectKey')
    expect((await call('POST', restore, { key: 'SHOP' })).body).toMatchObject({ key: 'SHOP', lostKeys: ['DEMO'] })
    expect((await call('GET', '/rest/api/3/issue/SHOP-1')).status).toBe(200)
    await call('DELETE', '/rest/api/3/project/SHOP')
    await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
    expect((await call('GET', list)).body.total).toBe(0)
    expect((await call('POST', restore, {})).status).toBe(403)
    expect((await call('DELETE', '/rest/api/3/project/10000?enableUndo=false')).status).toBe(404)
    await call('POST', '/rest/gidora/1/session', { email: 'ada@example.com', password: 'any' })
    expect((await call('DELETE', '/rest/api/3/project/10000?enableUndo=false')).status).toBe(204)
    expect((await call('GET', list)).body.total).toBe(0)
  })

  it('checks membership separately from administration and skips missing IDs', async () => {
    const path = '/rest/api/3/permissions/check'
    const check = { accountId: 'user-mei', projectPermissions: [{ permissions: ['ASSIGNABLE_USER', 'ADMINISTER_PROJECTS'], projects: [10000, 99999], issues: [20000] }] }
    expect((await call('POST', path, check)).body.projectPermissions).toEqual([{ permission: 'ASSIGNABLE_USER', projects: [10000], issues: [20000] }])
    await call('PUT', '/rest/gidora/1/project/DEMO/member/user-mei?role=Viewer')
    expect((await call('POST', path, check)).body.projectPermissions).toEqual([])
    expect((await call('GET', '/rest/api/3/mypermissions?issueKey=DEMO-1&permissions=UNKNOWN')).status).toBe(400)
  })

  it('hides issues inside a visible project until the viewer joins the level', async () => {
    const { body } = await call('POST', ...examples.createIssueSecurityScheme)
    const schemeId = Number(body.id)
    const path = '/rest/api/3/issuesecurityschemes/' + body.id
    const level = (await call('GET', path)).body.levels[0]
    await call('PUT', '/rest/gidora/1/security', { project: 'DEMO', previous: 0, version: 0, schemeId })
    const issue = '/rest/api/3/issue/DEMO-1'
    await call('PUT', issue, { fields: { security: { id: level.id } } })
    const signIn = (email: string) => call('POST', '/rest/gidora/1/session', { email, password: 'any' })
    await signIn('mei@example.com')
    expect((await call('GET', '/rest/api/3/project/DEMO')).status).toBe(200)
    expect((await call('GET', issue)).status).toBe(404)
    expect((await call('POST', '/rest/api/3/search/jql', { jql: 'level = Secret' })).status).toBe(400)
    await signIn('ada@example.com')
    await call('PUT', '/rest/gidora/1/security', { schemeId, version: 1, levels: [{ id: level.id, members: [{ type: 'user', value: 'user-mei' }] }] })
    await signIn('mei@example.com')
    expect((await call('GET', issue)).body.fields.security.name).toBe('Secret')
    expect((await call('POST', '/rest/api/3/search/jql', { jql: 'level = Secret' })).body.issues).toHaveLength(1)
  })

  it('checks a people field on the issue before the edit', async () => {
    const custom = await call('POST', field, { name: 'Reviewers', type: 'com.atlassian.jira.plugin.system.customfieldtypes:multiuserpicker' })
    const parameter = custom.body.id
    const edit = { fields: { [parameter]: [{ accountId: 'user-mei' }] } }
    expect((await call('PUT', issue, edit)).status).toBe(204)
    const holder = { type: 'userCustomField', parameter }
    expect((await call('POST', scheme + '/permission', { permission: 'BROWSE_PROJECTS', holder })).status).toBe(400)
    const saved = await call('PUT', scheme, { name: 'Default', permissions: [
      { permission: 'BROWSE_PROJECTS', holder: { type: 'projectRole', value: '2' } },
      { permission: 'EDIT_ISSUES', holder },
    ] })
    expect(saved.status).toBe(200)
    expect((await call('GET', '/rest/gidora/1/field/' + parameter + '/usage')).body.schemes).toBe(1)
    await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
    expect((await call('PUT', issue, { fields: { [parameter]: [] } })).status).toBe(204)
    expect((await call('PUT', issue, edit)).status).toBe(403)
  })

  it('follows permission schemes as the server does', async () => {
    const grants = scheme + '/permission'
    const add = (permission: string, holder: object) => call('POST', grants, { permission, holder })
    const signIn = (email: string) => call('POST', '/rest/gidora/1/session', { email, password: 'any' })
    expect((await add('BROWSE_PROJECTS', { type: 'reporter' })).status).toBe(400)
    expect((await add('EDIT_ISSUES', { type: 'anyone' })).status).toBe(400)
    expect((await call('DELETE', grants + '/1')).status).toBe(400)
    const saved = await call('PUT', scheme + '?expand=permissions', { name: 'Default', version: 1, permissions: [
      { permission: 'BROWSE_PROJECTS', holder: { type: 'projectRole', value: '2' } },
      { permission: 'EDIT_ISSUES', holder: { type: 'assignee' } },
    ] })
    expect(saved.body.permissions).toHaveLength(28)
    expect((await call('PUT', scheme, { name: 'Default', version: 1 })).status).toBe(409)

    await signIn('mei@example.com')
    const assigned = (await call('POST', '/rest/api/3/search/jql', { jql: 'assignee = currentUser()', fields: ['summary'] })).body.issues[0].key
    const others = (await call('POST', '/rest/api/3/search/jql', { jql: 'assignee != currentUser()', fields: ['summary'] })).body.issues[0].key
    for (const [key, status] of [[assigned, 204], [others, 403]] as const) {
      expect((await call('PUT', '/rest/api/3/issue/' + key, { fields: { summary: 'New' } })).status).toBe(status)
      const mine = await call('GET', '/rest/api/3/mypermissions?permissions=EDIT_ISSUES&issueKey=' + key)
      expect(mine.body.permissions.EDIT_ISSUES.havePermission).toBe(status === 204)
    }
    expect((await call('GET', scheme)).status).toBe(404)
    expect((await call('GET', '/rest/api/3/project/DEMO/permissionscheme')).status).toBe(403)

    // Without the permission to browse, a role doesn't show the project.
    await signIn('ada@example.com')
    await call('PUT', scheme, { name: 'Default', permissions: [{ permission: 'EDIT_ISSUES', holder: { type: 'projectRole', value: '2' } }] })
    expect((await call('GET', '/rest/gidora/1/project/DEMO/access?accountId=user-mei')).body.permissions).toEqual([])
    await signIn('mei@example.com')
    expect((await call('GET', '/rest/api/3/project/DEMO')).status).toBe(404)
  })

  it('keeps what was created, edited and moved', async () => {
    const created = await call('POST', '/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { name: 'Task' }, summary: 'First' } })
    expect(created.body.key).toBe('DEMO-11')
    const path = '/rest/api/3/issue/DEMO-11'
    await call('PUT', path, { fields: { summary: 'Second', priority: { name: 'High' } } })
    await call('POST', `${path}/transitions`, { transition: { id: '2' } })

    const { fields } = (await call('GET', path)).body
    expect([fields.summary, fields.priority.name, fields.status.name]).toEqual(['Second', 'High', 'In Progress'])
    const history = (await call('GET', `${path}/changelog`)).body.values
    expect(history.map((h: { items: { field: string }[] }) => h.items.map((i) => i.field))).toEqual([['summary', 'priority'], ['status']])
  })

  it('lets only the author edit a comment, and refuses what it can’t store', async () => {
    const comments = '/rest/api/3/issue/DEMO-3/comment'
    expect((await call('PUT', `${comments}/30002`, { body: doc('Not mine') })).status).toBe(403)
    expect((await call('POST', comments, { body: doc(' ') })).body.errors.body).toBeTruthy()
    expect((await call('POST', comments, { body: doc('x'), visibility: { type: 'role', value: 'x' } })).body.errors.visibility).toBeTruthy()
    const added = await call('POST', comments, { body: doc('Mine') })
    const list = async (query = '') => (await call('GET', comments + query)).body.comments.map((c: { id: string }) => c.id)
    expect(await list()).toEqual(['30002', added.body.id])
    expect(await list('?orderBy=-created')).toEqual([added.body.id, '30002'])
  })

  it('moves issues between the board and the backlog, and ranks them', async () => {
    await call('POST', '/rest/agile/1.0/board/1/issue', { issues: ['DEMO-6'], rankBeforeIssue: 'DEMO-1' })
    expect(keys((await call('GET', `${boardIssues}/issue`)).body)[0]).toBe('DEMO-6')
    expect(keys((await call('GET', `${boardIssues}/backlog`)).body)).not.toContain('DEMO-6')
  })

  it('keeps every issue on one page while sprints start, end and are deleted', async () => {
    const at = async (path: string) => keys((await call('GET', `/rest/software/1.0/${path}?maxResults=100`)).body)
    const cards = await at('board/1/issue')
    const all = [...cards, ...await at('board/1/backlog')].sort()
    await call('POST', ...examples.createSprint)
    expect(await at('board/1/issue')).toEqual([])
    expect((await at('board/1/backlog')).sort()).toEqual(all)
    expect((await call('GET', board)).body.type).toBe('scrum')

    await call('POST', `${sprint}/issue`, { issues: ['DEMO-1', 'DEMO-2'] })
    expect((await call('POST', sprint, { state: 'active' })).body.errors.endDate).toBeTruthy()
    await call('POST', sprint, { state: 'active', ...dates })
    expect((await at('board/1/issue')).sort()).toEqual(['DEMO-1', 'DEMO-2'])
    await call('POST', '/rest/api/3/issue/DEMO-1/transitions', { transition: { id: '3' } })
    await call('POST', '/rest/api/3/issue/DEMO-2/transitions', { transition: { id: '2' } })
    expect((await call('POST', `${ownSprint}/complete`, { finished: 0, unfinished: 2 })).status).toBe(409)
    expect((await call('POST', `${ownSprint}/complete`, { finished: 1, unfinished: 1, moveTo: null })).status).toBe(204)
    expect((await at('board/1/backlog')).sort()).toEqual(all.filter((key) => key !== 'DEMO-1'))
    expect((await at('sprint/60000/issue')).sort()).toEqual(['DEMO-1', 'DEMO-2'])
    expect((await call('POST', `${sprint}/issue`, { issues: ['DEMO-3'] })).status).toBe(400)

    await call('POST', '/rest/api/3/issue/DEMO-1/transitions', { transition: { id: '1' } })
    expect((await at('board/1/backlog')).sort()).toEqual(all)
    await call('DELETE', sprint)
    expect((await call('GET', board)).body.type).toBe('kanban')
    expect([...await at('board/1/issue'), ...await at('board/1/backlog')].sort()).toEqual(all)
  })

  it('swaps future sprints and keeps the numbers of closed ones', async () => {
    for (const name of ['A', 'B', 'C']) await call('POST', '/rest/agile/1.0/sprint', { name, originBoardId: 1 })
    const order = async () => (await call('GET', `${board}/sprint`)).body.values.map((s: { name: string }) => s.name).join()
    expect((await call('POST', `${sprint}/swap`, { sprintToSwapWith: 60002 })).status).toBe(204)
    expect(await order()).toBe('C,B,A')
    expect((await call('POST', `${sprint}/swap`, { sprintToSwapWith: 1 })).status).toBe(404)

    await call('POST', `${sprint}/issue`, { issues: ['DEMO-1', 'DEMO-2'] })
    await call('POST', sprint, { state: 'active', ...dates })
    expect((await call('POST', `${sprint}/swap`, { sprintToSwapWith: 60001 })).status).toBe(400)
    await call('POST', '/rest/api/3/issue/DEMO-1/transitions', { transition: { id: '3' } })
    await call('POST', sprint, { state: 'closed' })
    await call('POST', '/rest/api/3/issue/DEMO-1/transitions', { transition: { id: '1' } })
    const { body } = await call('GET', ...examples.getClosedSprints)
    expect(body.values).toMatchObject([{ sprint: { name: 'A' }, counts: { finished: 1, unfinished: 1 } }])
  })

  it('reports on a sprint', async () => {
    await call('POST', '/rest/agile/1.0/sprint', { name: 'A', originBoardId: 1 })
    const report = async () => (await call('GET', ...examples.getSprintReport)).body
    expect(await report()).toMatchObject({ noBurndown: 'notStarted', days: [] })
    await call('POST', `${sprint}/issue`, { issues: ['DEMO-1', 'DEMO-2'] })
    const endDate = new Date(Date.now() + 2 * 864e5).toISOString()
    await call('POST', sprint, { state: 'active', startDate: new Date().toISOString(), endDate })
    await new Promise((done) => setTimeout(done, 5)) // Its clock has only milliseconds.
    await call('POST', `${sprint}/issue`, { issues: ['DEMO-3'] })
    await call('POST', '/rest/api/3/issue/DEMO-1/transitions', { transition: { id: '3' } })
    await call('POST', '/rest/agile/1.0/backlog/1/issue', { issues: ['DEMO-2'] })
    const active = await report()
    expect(active.atStart).toMatchObject({ open: { issues: 2 }, finished: { issues: 0 } })
    expect(active.days.findLast((d: { progress?: object }) => d.progress).progress).toMatchObject({ open: { issues: 1 }, finished: { issues: 1 } })
    expect(active.days.at(-1)).toEqual({ day: endDate.slice(0, 10) })
    expect(active.issues).toBeUndefined()
    await call('POST', sprint, { state: 'closed' })
    const { issues } = await report()
    expect(issues).toMatchObject([
      { key: 'DEMO-1', outcome: 'finished', added: false }, { key: 'DEMO-2', outcome: 'removed', added: false }, { key: 'DEMO-3', outcome: 'unfinished', added: true },
    ])
    expect((await call('GET', `${ownSprint}/report?timeZone=Mars`)).status).toBe(400)
  })

  it('reports on several sprints, statuses and a filter', async () => {
    await call('POST', '/rest/agile/1.0/sprint', { name: 'A', originBoardId: 1 })
    await call('POST', `${sprint}/issue`, { issues: ['DEMO-1', 'DEMO-2'] })
    await call('POST', sprint, { state: 'active', startDate: new Date().toISOString(), endDate: new Date(Date.now() + 2 * 864e5).toISOString() })
    await new Promise((done) => setTimeout(done, 5)) // Its clock has only milliseconds.
    const today = new Date().toISOString().slice(0, 10)
    const days = `from=${today}&to=${today}&timeZone=UTC`
    const history = async () => (await call('GET', `/rest/gidora/1/project/DEMO/status-history?${days}`)).body
    const before = await history()
    await call('POST', '/rest/api/3/issue/DEMO-1/transitions', { transition: { id: '3' } })
    const after = await history()
    expect(after.days).toEqual([today])
    expect(after.categories[2].counts[0]).toBe(before.categories[2].counts[0] + 1)
    await call('POST', sprint, { state: 'closed' })
    expect((await call('GET', ...examples.getVelocity)).body.sprints).toMatchObject([{ sprint: { name: 'A' }, planned: { issues: 2 }, finished: { issues: 1 } }])
    const { body: filter } = await call('POST', '/rest/api/3/filter', { name: 'One', jql: 'key = DEMO-1' })
    const progress = (query: string) => call('GET', `/rest/gidora/1/filter/${filter.id}/progress?${query}`)
    expect((await progress(days)).body).toMatchObject({ name: 'One', days: [{ day: today, finished: 1 }] })
    expect((await progress('from=2025-01-01&to=2026-02-05&timeZone=UTC')).status).toBe(400)
    await call('PUT', `/rest/api/3/filter/${filter.id}`, { name: 'One', jql: 'project = GONE' })
    expect((await progress(days)).body.errors).toHaveProperty('filter')
  })

  it('leaves finished issues out of the backlog when the project says so', async () => {
    await call('POST', '/rest/api/3/issue/DEMO-1/transitions', { transition: { id: '3' } })
    await call('PUT', ...examples.setBacklogSettings)
    const properties = async () => (await call('GET', issue)).body.properties
    expect(await properties()).toMatchObject({ inBacklog: false, listed: true })
    await call('POST', ...examples.createSprint)
    expect(await properties()).toMatchObject({ inBacklog: false, listed: false })
    expect(keys((await call('GET', `${boardIssues}/backlog?maxResults=100`)).body)).not.toContain('DEMO-1')
    await call('PUT', '/rest/gidora/1/project/DEMO/backlog-settings', { withoutFinished: false })
    expect(await properties()).toMatchObject({ inBacklog: true, listed: true })
  })

  it('shows a link only to people who see both issues', async () => {
    const link = (inward: string, outward: string, type = 'Blocks') => call('POST', '/rest/api/3/issueLink', { type: { name: type }, inwardIssue: { key: inward }, outwardIssue: { key: outward } })
    const links = async (key: string) => (await call('GET', '/rest/api/3/issue/' + key)).body.fields.issuelinks
      .map((l: { inwardIssue?: { key: string }; outwardIssue?: { key: string } }) => l.outwardIssue ? '> ' + l.outwardIssue.key : '< ' + l.inwardIssue!.key)
    const history = async (key: string) => (await call('GET', `/rest/api/3/issue/${key}/changelog`)).body.values.flatMap((x: { items: { toString: string }[] }) => x.items.map((i) => i.toString))
    const found = async (jql: string) => (await call('POST', '/rest/api/3/search/approximate-count', { jql })).body.count
    expect((await link('DEMO-1', 'DEMO-3')).status).toBe(201)
    expect((await link('DEMO-1', 'DEMO-3')).status).toBe(201)
    expect((await link('DEMO-1', 'LANG-1', 'Relates')).status).toBe(201)
    expect((await link('LANG-1', 'DEMO-1', 'relates')).status).toBe(201)
    expect((await link('DEMO-1', 'DEMO-1')).status).toBe(400)
    expect((await link('DEMO-1', 'DEMO-3', 'Nothing')).status).toBe(404)
    expect(await links('DEMO-1')).toEqual(['> DEMO-3', '> LANG-1'])
    expect(await links('DEMO-3')).toEqual(['< DEMO-1'])
    expect(await history('DEMO-1')).toEqual(expect.arrayContaining(['blocks DEMO-3', 'relates to LANG-1']))
    expect(await found('issue in linkedIssues(DEMO-1)')).toBe(2)
    expect(await found('issue in linkedIssues(DEMO-3, "is blocked by")')).toBe(1)
    expect((await call('POST', '/rest/api/3/search/approximate-count', { jql: 'issue in linkedIssues(DEMO-1, nothing)' })).status).toBe(400)

    // Mei leaves the project with the other issue.
    expect((await call('DELETE', '/rest/api/3/project/LANG/role/2?user=user-mei')).status).toBe(204)
    await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
    expect(await links('DEMO-1')).toEqual(['> DEMO-3'])
    expect(await history('DEMO-1')).not.toContain('relates to LANG-1')
    expect(await found('issue in linkedIssues(DEMO-1)')).toBe(1)
    expect((await call('GET', '/rest/gidora/1/issue-link-types')).status).toBe(403)
    expect((await call('DELETE', '/rest/api/3/issueLinkType/1')).status).toBe(404)
  })

  it('finds issues with and without files', async () => {
    const find = (jql: string) => call('POST', '/rest/api/3/search/jql', { jql, fields: ['summary'] })
    expect(keys((await find('attachments IS NOT EMPTY')).body)).toEqual(['DEMO-1'])
    expect(keys((await find('key IN (DEMO-1, DEMO-2) AND attachments IS EMPTY')).body)).toEqual(['DEMO-2'])
    for (const q of ['attachments = EMPTY', 'attachments IN (log)', 'ORDER BY attachments']) {
      expect((await find(q)).status).toBe(400)
    }
  })

  it('limits the files of a project and counts them in the trash too', async () => {
    const all = '/rest/gidora/1/files'
    const [one, files] = ['/rest/gidora/1/project/DEMO/files', issue + '/attachments']
    const { used } = (await call('GET', one)).body
    expect((await call('GET', one)).body).toEqual({ used, limit: null, own: false })
    for (const limit of [-1, 1.5, '5', undefined]) expect((await call('PUT', all, { limit })).status).toBe(400)
    expect((await call('PUT', all, { limit: used })).status).toBe(204)
    expect(await call('POST', files, form)).toMatchObject({ status: 413, body: { errors: { room: 'none' } } })
    expect((await call('PUT', one, { limit: used + 4 })).status).toBe(204)
    expect(await call('POST', files, form)).toMatchObject({ status: 413, body: { errors: { room: 'some' } } })
    expect((await call('PUT', one, { limit: used + 5 })).status).toBe(204)
    expect((await call('POST', files, form)).status).toBe(200)
    expect((await call('POST', files, form)).status).toBe(413)
    expect((await call('GET', one)).body).toEqual({ used: used + 5, limit: used + 5, own: true })
    await call('DELETE', '/rest/api/3/project/DEMO')
    expect((await call('GET', all)).body.projects).toContainEqual(expect.objectContaining({ key: 'DEMO', deleted: true, used: used + 5, limit: used + 5 }))
    await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
    for (const method of ['GET', 'PUT']) expect((await call(method, all, method === 'PUT' ? { limit: null } : undefined)).status).toBe(403)
  })

  it('finds issues by their sprint', async () => {
    const find = (jql: string) => call('POST', '/rest/api/3/search/jql', { jql, fields: ['summary'] })
    await call('POST', ...examples.createSprint)
    await call('POST', `${sprint}/issue`, { issues: ['DEMO-1'] })
    for (const jql of ['sprint = "week 1"', 'sprint = 60000', 'sprint in futureSprints()', 'sprint in (openSprints(), 60000)', 'sprint is not empty']) {
      expect(keys((await find(jql)).body), jql).toEqual(['DEMO-1'])
    }
    expect(keys((await find('sprint in openSprints()')).body)).toEqual([])
    expect((await find('sprint = Missing')).status).toBe(400)
    expect((await find('sprint = openSprints()')).status).toBe(400)
  })

  it('suggests only values that the viewer can see', async () => {
    const find = async (field: string, typed = '') => {
      const query = new URLSearchParams({ fieldName: field, fieldValue: typed })
      const { status, body } = await call('GET', '/rest/api/3/jql/autocompletedata/suggestions?' + query)
      expect(status, field).toBe(200)
      return body.results as { displayName: string; value: string }[]
    }
    expect(await find('project', 'demo')).toEqual([expect.objectContaining({ value: 'DEMO' })])
    expect((await find('assignee', 'mei@example')).map((x) => x.value)).toEqual(['Mei Tanaka'])
    await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
    expect(await find('assignee', 'ada@example')).toEqual([])
    await call('POST', '/rest/gidora/1/session', { email: 'ada@example.com', password: 'any' })
    await call('DELETE', '/rest/api/3/project/DEMO')
    for (const [field, typed] of [['project', 'demo'], ['key', 'DEMO-'], ['sprint', '']] as const) expect(await find(field, typed), field).toEqual([])
  })

  it('returns the query tree and reports a bad query with its position', async () => {
    const path = '/rest/api/3/jql/parse?validation=strict'
    const { body } = await call('POST', path, { queries: ['status = Done OR assignee IS EMPTY'] })
    expect(body.queries[0].structure.where).toEqual({ operator: 'or', clauses: [
      { field: { name: 'status' }, operator: '=', operand: { value: 'Done' } },
      { field: { name: 'assignee' }, operator: 'is', operand: { keyword: 'empty' } },
    ] })
    const bad = await call('POST', path, { queries: ['status ='] })
    expect(bad.status).toBe(400)
    expect(bad.body.errorMessages[0]).toContain('line 1, column 9')
  })

  it('refuses changes by hand to a group that the provider manages', async () => {
    const path = '/rest/api/3/group/user?groupId=group-support'
    expect((await call('PUT', ...examples.changeSignInSettings)).status).toBe(204)
    expect((await call('GET', '/rest/gidora/1/group')).body.map((g: { managed: boolean }) => g.managed)).toEqual([true, false, false])
    expect((await call('POST', path, { accountId: 'user-ada' })).status).toBe(400)
    expect((await call('DELETE', path + '&accountId=user-mei')).status).toBe(400)
    await call('PUT', '/rest/gidora/1/sign-in-settings', { passwords: true, accountDomains: [], groups: [] })
    expect((await call('POST', path, { accountId: 'user-ada' })).status).toBe(201)
  })

  it('lets only administrators choose whether emails have the text of comments', async () => {
    const path = '/rest/gidora/1/email'
    expect((await call('GET', path)).body.commentText).toBe(false)
    expect((await call('PUT', path, {})).status).toBe(400)
    expect((await call('PUT', path, { commentText: 'yes' })).status).toBe(400)
    expect((await call('PUT', path, { commentText: true })).status).toBe(204)
    expect((await call('GET', path)).body.commentText).toBe(true)
    await call('POST', ...examples.signIn)
    expect((await call('PUT', path, { commentText: false })).status).toBe(403)
  })

  it('invites by email only while passwords are off', async () => {
    const invite = (id: string) => call('POST', `/rest/gidora/1/people/${id}/invitation`)
    expect((await invite('user-mei')).status).toBe(409)
    await call('POST', ...examples.signIn)
    expect((await invite('user-ada')).status).toBe(403)
    await withoutPasswords()
    expect((await invite('user-ada')).status).toBe(204)
    // Nobody has the first of these, and the second is deactivated.
    for (const id of ['nobody', 'user-former']) expect((await invite(id)).status, id).toBe(404)
  })

  it('returns the groups that are asked for by ID or name', async () => {
    const names = async (query: string) => (await call('GET', '/rest/api/3/group/bulk' + query)).body.values.map((g: { name: string }) => g.name)
    expect(await names('?groupId=group-support&groupId=user-mei')).toEqual(['Customer support'])
    expect(await names('?groupId=group-support&groupName=gidora-users')).toEqual(['Customer support', 'gidora-users'])
    expect(await names('')).toHaveLength(3)
  })

  it('lists the groups that a text can mention, and says which are too large', async () => {
    const path = '/rest/gidora/1/group/mention/search'
    const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
    const join = async (n: number) => {
      const { accountId } = (await call('POST', '/rest/api/3/user', { emailAddress: `crowd${n}@example.com`, products: [] })).body
      expect((await call('POST', '/rest/api/3/group/user?groupId=group-support', { accountId })).status).toBe(201)
    }
    expect((await call('GET', path + '?projectKey=DEMO')).body).toEqual([])
    expect((await call('GET', path + '?query=support')).status).toBe(400)
    await call('DELETE', ...examples.removeProjectMember)
    await as('mei')
    for (const place of ['projectKey=DEMO', 'issueKey=DEMO-1']) expect((await call('GET', `${path}?${place}`)).status).toBe(404)
    await as('ada')

    // The group that everyone is in has a role as well, but can't be mentioned.
    expect((await call('POST', '/rest/api/3/project/DEMO/role/3', { groupId: ['group-support', 'group-everyone'] })).status).toBe(200)
    const support = { groupId: 'group-support', name: 'Customer support', tooLarge: false }
    await as('mei')
    expect((await call('GET', path + '?issueKey=DEMO-1&query=SUPP')).body).toEqual([support])
    await as('ada')
    expect((await call('GET', path + '?projectKey=DEMO&query=nothing')).body).toEqual([])

    // Mei and Noam are in it. A mention tells at most 50 people.
    for (let n = 2; n < 50; n++) await join(n)
    expect((await call('GET', path + '?projectKey=DEMO')).body).toEqual([support])
    await join(50)
    expect((await call('GET', path + '?issueKey=DEMO-1')).body).toEqual([{ ...support, tooLarge: true }])
  })

  it('keeps private filters separate across sign-ins', async () => {
    const path = '/rest/api/3/filter'
    expect((await call('POST', path, { name: 'MINE' })).status).toBe(400)
    expect((await call('POST', path, { name: 'Team', editPermissions: [] })).status).toBe(400)
    await call('POST', ...examples.signIn)
    expect((await call('GET', path + '/favourite')).body).toEqual([])
    expect((await call('GET', path + '/search')).body.total).toBe(0)
    expect((await call('DELETE', path + '/50000')).status).toBe(404)
    expect((await call('POST', path, { name: 'Mine' })).status).toBe(200)
  })

  it('shares a filter with everyone, a project, a role or a group', async () => {
    const path = '/rest/api/3/filter/50000'
    const [ada, mei] = ['ada', 'mei'].map((name) => () => call('POST', '/rest/gidora/1/session', { email: `${name}@example.com`, password: 'any' }))
    const { id } = (await call('GET', '/rest/api/3/project/DEMO')).body
    const share = (body: object) => call('POST', path + '/permission', body)
    const seen = async () => {
      await mei!()
      const { status } = await call('GET', path)
      await ada!()
      return status
    }
    expect(await seen()).toBe(404)
    for (const [entry, status] of [
      [{ type: 'project', projectId: id }, 200], [{ type: 'projectRole', projectId: id, projectRoleId: '1' }, 404],
      [{ type: 'projectRole', projectId: id, projectRoleId: '2' }, 200], [{ type: 'group', groupname: 'gidora-administrators' }, 404], [{ type: 'authenticated' }, 200],
    ] as const) {
      const { body } = await share(entry)
      expect(body).toHaveLength(1)
      expect(await seen()).toBe(status)
      expect((await call('DELETE', `${path}/permission/${body[0].id}`)).status).toBe(204)
    }
    for (const bad of [{ type: 'global' }, { type: 'user' }, { type: 'project', projectId: '0' }, { type: 'group', groupname: 'None' }]) expect((await share(bad)).status).toBe(400)

    // A query that names what its reader can't see is left out, and so are entries for hidden projects.
    await call('POST', '/rest/api/3/project', { key: 'HUSH', name: 'Hush' })
    const hush = (await call('GET', '/rest/api/3/project/HUSH')).body.id
    await call('PUT', path, { name: 'Open bugs', jql: 'project = HUSH' })
    await share({ type: 'project', projectId: hush })
    await share({ type: 'project', projectId: id })
    await mei!()
    const { body } = await call('GET', path)
    expect(body).not.toHaveProperty('jql')
    expect(body.sharePermissions).toHaveLength(1)
    expect((await call('PUT', path, { name: 'Mine' })).status).toBe(403)
    expect((await call('PUT', path + '/favourite')).body.favourite).toBe(true)
    expect((await call('GET', '/rest/api/3/filter/my?includeFavourites=true')).body).toHaveLength(1)
    expect((await call('PUT', path + '/owner', { accountId: 'user-mei' })).status).toBe(403)
    await ada!()
    expect((await call('PUT', path + '/owner', { accountId: 'user-mei' })).status).toBe(204)
    expect((await call('GET', '/rest/api/3/filter/search?overrideSharePermissions=true&id=50000')).body.values[0].owner.accountId).toBe('user-mei')
  })

  it('keeps the usual columns for everyone', async () => {
    const path = '/rest/api/3/settings/columns'
    expect((await call('GET', path)).body).toHaveLength(7)
    expect((await call('PUT', path, { columns: ['nothing'] })).status).toBe(404)
    expect((await call('PUT', path, { columns: ['duedate'] })).status).toBe(200)
    await call('POST', ...examples.signIn)
    expect((await call('GET', path)).body).toEqual([{ label: 'Due date', value: 'duedate' }])
    expect((await call('PUT', path, { columns: [] })).status).toBe(403)
  })

  it('keeps the columns of a filter and hides those in the trash', async () => {
    const path = '/rest/api/3/filter/50000/columns'
    const ids = async () => (await call('GET', path)).body.map((c: { value: string }) => c.value)
    expect((await call('GET', path)).status).toBe(404)
    await call('POST', field, definition)
    expect((await call('PUT', path, { columns: ['customfield_10001', 'issuekey'] })).status).toBe(200)
    expect(await ids()).toEqual(['customfield_10001', 'issuekey'])
    await call('POST', extra + '/trash')
    expect(await ids()).toEqual(['issuekey'])
    for (const columns of [['customfield_10001'], ['status', 'status'], ['nothing']]) expect((await call('PUT', path, { columns })).status).toBe(400)
    expect((await call('PUT', path, {})).status).toBe(200)
    expect(await ids()).toEqual([])
    expect((await call('DELETE', path)).status).toBe(204)
    expect((await call('GET', path)).status).toBe(404)
    await call('POST', ...examples.signIn)
    for (const method of ['GET', 'PUT', 'DELETE']) expect((await call(method, path, method === 'PUT' ? {} : undefined)).status).toBe(400)
  })

  it('validates backlog batches before moving and records both changes on a transition', async () => {
    const path = '/rest/agile/1.0/backlog/1/issue'
    const item = '/rest/api/3/issue/DEMO-2'
    for (const issues of [['DEMO-2', 'DEMO-1'], ['DEMO-2', 'LANG-1'], ['DEMO-2', 'demo-2']]) {
      expect((await call('POST', path, { issues })).status).toBe(400)
    }
    expect((await call('GET', item)).body.properties.inBacklog).toBe(false)
    const result = await call('POST', path, { issues: ['DEMO-2', 'NONE-1'], rankBeforeIssue: 'DEMO-6' })
    expect(result.status).toBe(207)
    expect(keys((await call('GET', `${boardIssues}/issue`)).body)).not.toContain('DEMO-2')
    const page = await call('GET', `${boardIssues}/backlog?maxResults=1`)
    expect(keys(page.body)).toEqual(['DEMO-2'])
    expect(page.body.nextPageToken).toMatch(/^\d+\.\d+$/)
    await call('POST', `${item}/transitions`, { transition: { id: '2' } })
    expect((await call('GET', item)).body.properties.inBacklog).toBe(false)
    const log = (await call('GET', `${item}/changelog`)).body.values
    expect(log[1].items[1]).toMatchObject({ field: 'location', fromString: 'Backlog', toString: 'Board' })
  })

  it('ranks a mixed batch and resumes after a deleted card', async () => {
    const rank = '/rest/agile/1.0/issue/rank'
    const cards = `${boardIssues}/issue`
    const batch = { issues: ['demo-3', 'NONE-1', 'DEMO-2'], rankBeforeIssue: 'DEMO-1' }
    expect((await call('PUT', rank, { ...batch, rankCustomFieldId: 1 })).status).toBe(400)
    expect((await call('PUT', rank, { ...batch, rankBeforeIssue: 'LANG-1' })).status).toBe(400)
    const result = await call('PUT', rank, batch)
    expect(result.status).toBe(207)
    expect(result.body.entries[1]).toEqual({ issue: 'NONE-1', status: 404 })
    const first = await call('GET', `${cards}?maxResults=1`)
    expect(keys(first.body)).toEqual(['DEMO-3'])
    await call('DELETE', '/rest/api/3/issue/DEMO-3')
    const rest = await call('GET', `${cards}?nextPageToken=${first.body.nextPageToken}`)
    expect(keys(rest.body).slice(0, 2)).toEqual(['DEMO-2', 'DEMO-1'])
  })

  it('rejects extra edits during a transition', async () => {
    const path = '/rest/api/3/issue/DEMO-1/transitions'
    const body = { transition: { id: '3' } }
    expect((await call('POST', path, { ...body, fields: { summary: 'x' } })).status).toBe(400)
    expect((await call('GET', path + '?transitionId=3')).body.transitions).toHaveLength(1)
    expect((await call('POST', path, body)).status).toBe(204)
    expect((await call('GET', path + '?transitionId=3')).body.transitions).toEqual([])
  })

  it('pages through a search without gaps or repeats', async () => {
    const seen: string[] = []
    let token = ''
    do {
      const { body } = await call('GET', `/rest/api/3/search/jql?jql=project%3DDEMO&fields=key&maxResults=4${token && `&nextPageToken=${token}`}`)
      seen.push(...keys(body))
      token = body.nextPageToken ?? ''
    } while (token)
    expect(seen).toHaveLength(10)
    expect(new Set(seen).size).toBe(10)
  })

  it('reports errors beside their fields', async () => {
    const empty = await call('POST', '/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { name: 'Task' }, summary: ' ' } })
    expect(empty.status).toBe(400)
    expect(empty.body.errors.summary).toBeTruthy()
  })

  it.each([
    ['GET', '/rest/api/3/issue/NONE-1', 404],
    ['GET', '/rest/api/3/nothing', 404],
    ['PATCH', '/rest/api/3/myself', 405],
    ['GET', '/rest/api/3/search/jql?jql=nonsense', 400],
  ])('%s %s gives %i in the error format', async (method, path, status) => {
    const reply = await call(method, path)
    expect(reply.status).toBe(status)
    expect(reply.body.errorMessages).toHaveLength(1)
  })
})

it('keeps the old workflow until every used status has a replacement', async () => {
  const path = '/rest/gidora/1/project/DEMO/workflow'
  const original = (await call('GET', path)).body
  const created = await call('POST', ...examples.createWorkflows)
  const workflowId = created.body.workflows[0].id
  expect((await call('PUT', path, { workflowId })).status).toBe(400)
  expect((await call('GET', path)).body).toEqual(original)
  const statusMappings = ['2', '3'].map((oldStatusReference) => ({ oldStatusReference, newStatusReference: '1' }))
  expect((await call('PUT', path, { workflowId, statusMappings })).status).toBe(204)
  expect((await call('GET', issue + '/transitions')).body.transitions).toEqual([])
  expect((await call('GET', board + '/configuration')).body.columnConfig.columns).toHaveLength(1)
  expect((await call('DELETE', '/rest/api/3/workflow/' + workflowId)).status).toBe(409)
})

it('has several boards for a project, each with its own filter and columns', async () => {
  const boards = '/rest/gidora/1/project/DEMO/boards'
  const { id } = (await call('POST', boards, { name: 'Bugs', jql: 'type = Bug' })).body
  const cards = async (n: number) => (await call('GET', `/rest/software/1.0/board/${n}/issue?maxResults=100`)).body.issues as { id: string; key: string; fields: { issuetype: { name: string } } }[]
  const bugs = await cards(id)
  expect(new Set(bugs.map((i) => i.fields.issuetype.name))).toEqual(new Set(['Bug']))
  const other = (await cards(1)).find((i) => i.fields.issuetype.name !== 'Bug')!
  const columns = '/rest/gidora/1/project/DEMO/board-columns'
  const filtered = (await call('GET', `${columns}?boardId=${id}`)).body
  expect(filtered.filter).toBe('works')
  expect(Object.values(filtered.counts as Record<string, number>).reduce((a, b) => a + b)).toBe(bugs.length)
  for (const [issueId, found] of [[bugs[0]!.id, 1], [other.id, 0]] as const) {
    expect((await call('GET', `/rest/gidora/1/project/DEMO/board-issues?status=1&status=2&status=3&boardId=${id}&issueId=${issueId}`)).body.issues).toHaveLength(found)
  }
  await call('PUT', `${columns}?boardId=${id}`, { columns: [{ name: 'All', statuses: ['1', '2', '3'] }] })
  expect((await call('GET', columns)).body.columns).toHaveLength(3)

  const { id: sprintId } = (await call('POST', '/rest/agile/1.0/sprint', { name: 'Week 1', originBoardId: id })).body
  for (const jql of ['type = Bug ORDER BY created', 'type =', 'type = Nothing']) {
    expect((await call('PUT', `/rest/gidora/1/board/${id}`, { jql })).body.errors.jql).toBeTruthy()
  }
  expect((await call('DELETE', `/rest/agile/1.0/board/${id}`)).status).toBe(204)
  expect((await call('GET', `/rest/agile/1.0/sprint/${sprintId}`)).body.originBoardId).toBe(1)
  expect((await call('DELETE', board)).status).toBe(403)
  expect((await call('GET', `${columns}?boardId=${id}`)).status).toBe(404)
})

it('refuses to overwrite what someone else changed meanwhile', async () => {
  const [columns, change] = examples.setBoardColumns as [string, object]
  const seen = (await call('GET', columns)).body
  for (const status of [204, 409]) {
    expect((await call('PUT', columns, { ...change, seen: { automatic: seen.automatic, columns: seen.columns } })).status).toBe(status)
    expect((await call('PUT', ...examples.saveStatuses)).status).toBe(status)
    expect((await call('PUT', ...examples.renameWorkflow)).status).toBe(status === 204 ? 200 : status)
  }
  expect((await call('PUT', columns, change)).status).toBe(204)
  const { workflowId } = (await call('GET', '/rest/gidora/1/project/DEMO/workflow')).body
  const other = (await call('POST', ...examples.createWorkflows)).body.workflows[0].id
  expect((await call('PUT', '/rest/gidora/1/project/DEMO/workflow', { workflowId, seenWorkflowId: other })).status).toBe(409)
  expect((await call('PUT', '/rest/gidora/1/project/DEMO/workflow', { workflowId, seenWorkflowId: workflowId })).status).toBe(204)
  const taken = await call('PUT', examples.renameWorkflow[0], { name: 'new', version: 2 })
  expect(taken.status).toBe(400)
  expect(taken.body.errors.name).toBeTruthy()
})

it('offers a move only to the people in its condition and protects their role', async () => {
  const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
  const moves = issue + '/transitions'
  const create = (parameters: object, ruleKey = 'system:restrict-issue-transition') => call('POST', '/rest/api/3/workflows/create', { workflows: [{
    name: 'Release', statuses: ['1', '2', '3'].map((statusReference) => ({ statusReference })),
    transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
      ...['1', '2', '3'].map((id) => ({ id, name: id, type: 'GLOBAL', toStatusReference: id, conditions: { operation: 'ANY', conditions: [{ ruleKey, parameters }] } })),
    ],
  }] })
  for (const parameters of [{}, { roleIds: '999' }, { groupIds: 'x' }, { accountIds: 'nobody' }, { permissionKeys: 'ADMINISTER' }]) expect((await create(parameters)).status).toBe(400)
  expect((await create({ roleIds: '3' }, 'system:other')).status).toBe(400)
  const workflowId = (await create({ roleIds: '3', accountIds: 'allow-assignee' })).body.workflows[0].id
  await call('PUT', '/rest/gidora/1/project/DEMO/workflow', { workflowId })

  await call('PUT', issue + '/assignee', { accountId: 'user-mei' })
  expect((await call('GET', moves)).body.transitions).toEqual([])
  expect((await call('POST', moves, { transition: { id: '3' } })).status).toBe(400)
  const refused = await call('DELETE', '/rest/api/3/role/3?swap=2')
  expect(refused.status).toBe(409)
  expect(refused.body.errorMessages[0]).toContain('Release')
  await as('mei')
  expect((await call('GET', moves)).body.transitions[0].isConditional).toBe(true)
  expect((await call('POST', moves, { transition: { id: '3' } })).status).toBe(204)
  await as('ada')
  await call('PUT', '/rest/gidora/1/project/DEMO/member/user-mei?role=Viewer')
  await as('mei')
  expect((await call('GET', moves)).body.transitions).toEqual([])
  expect((await call('POST', moves, { transition: { id: '1' } })).status).toBe(403)
})

it('combines rules for a move, explains them without naming people and protects groups', async () => {
  const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
  const rule = (parameters: object) => ({ ruleKey: 'system:restrict-issue-transition', parameters })
  const { groupId } = (await call('POST', '/rest/api/3/group', { name: 'Releases' })).body
  const create = (name: string, conditions: object) => call('POST', '/rest/api/3/workflows/create', { workflows: [{
    name, statuses: ['1', '2', '3'].map((statusReference) => ({ statusReference })),
    transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
      ...['1', '2', '3'].map((id) => ({ id, name: id, type: 'GLOBAL', toStatusReference: id, conditions })),
    ],
  }] })
  const deep = (levels: number): object => levels ? { operation: 'ALL', conditionGroups: [deep(levels - 1)] } : { operation: 'ANY', conditions: [rule({ roleIds: '1' })] }
  expect((await create('Deep', deep(2))).status).toBe(200)
  for (const bad of [deep(3), { operation: 'any', conditions: [rule({ roleIds: '1' })] }, { operation: 'ANY', conditionGroups: [{ operation: 'ANY' }] }]) {
    expect((await create('Bad', bad)).status).toBe(400)
  }
  const workflowId = (await create('Release', { operation: 'ALL', conditions: [rule({ groupIds: groupId })], conditionGroups: [
    { operation: 'ANY', conditions: [rule({ accountIds: 'user-noam,user-ada' }), rule({ permissionKeys: 'ADMINISTER_PROJECTS' })] },
  ] })).body.workflows[0].id
  await call('PUT', '/rest/gidora/1/project/DEMO/workflow', { workflowId })
  const refused = await call('DELETE', '/rest/api/3/group?groupId=' + groupId)
  expect(refused.status).toBe(409)
  expect(refused.body.errorMessages[0]).toContain('Release')

  const why = async () => (await call('GET', ...examples.getUnavailableMoves)).body.moves[0]?.needs
  const group = { anyOf: [{ type: 'group', id: groupId, name: 'Releases' }] }
  expect(await why()).toEqual([group])
  await call('PUT', '/rest/gidora/1/project/DEMO/member/user-mei')
  await as('mei')
  expect((await call('GET', issue + '/transitions')).body.transitions).toEqual([])
  expect(await why()).toEqual([group, { anyOf: [{ type: 'user' }, { type: 'permission', id: 'ADMINISTER_PROJECTS' }] }])
  await as('ada')
  await call('POST', '/rest/api/3/group/user?groupId=' + groupId, { accountId: 'user-ada' })
  expect(await why()).toBeUndefined()
  expect((await call('GET', issue + '/transitions')).body.transitions.length).toBeGreaterThan(0)
})

it('searches custom fields with the same names in filters, parse and results', async () => {
  const color = (await call('POST', field, definition)).body.id
  const amount = (await call('POST', field, { name: 'Unit cost', type: definition.type.replace(':select', ':float') })).body.id
  await call('POST', options, { options: [{ value: 'Red' }, { value: 'Blue' }] })
  await call('PUT', issue, { fields: { [color]: { value: 'Red' }, [amount]: 12 } })
  const jql = 'color NOT IN (blue) AND "Unit cost" < 12.0000000000000001 ORDER BY cf[10002]'
  expect((await call('POST', '/rest/api/3/filter', { name: 'Prices', jql })).status).toBe(200)
  const parsed = await call('POST', '/rest/api/3/jql/parse', { queries: [jql] })
  expect(parsed.body.queries[0].structure.where.clauses[0].field.name).toBe('cf[10001]')
  const search = (jql: string) => call('POST', '/rest/api/3/search/jql', { jql, fields: [amount] })
  expect((await search(jql)).body.issues).toMatchObject([{ key: 'DEMO-1', fields: { [amount]: 12 } }])
  expect((await search('Color != red')).body.issues).toHaveLength(0)
  await call('POST', field, definition)
  expect((await search(jql)).body.errorMessages[0]).toContain('cf[10001], cf[10003]')
  await call('POST', extra + '/trash')
  expect((await search('cf[10001] IS EMPTY')).status).toBe(400)
})

it('keeps a moment in UTC and compares it in searches', async () => {
  const id = (await call('POST', field, { name: 'Release', type: definition.type.replace(':select', ':datetime') })).body.id
  const save = (value: unknown) => call('PUT', issue, { fields: { [id]: value } })
  for (const bad of ['2027-01-31T09:00:00', '2027-02-29T09:00:00Z', '2027-01-31', 5]) expect((await save(bad)).body.errors[id]).toBeTruthy()
  expect((await save('2027-01-31T10:00:00.5+01:00')).status).toBe(204)
  expect((await call('GET', issue)).body.fields[id]).toBe('2027-01-31T09:00:00.500+0000')
  const entries = (await call('GET', issue + '/changelog')).body.values
  expect(entries.at(-1).items[0]).toMatchObject({ fieldId: id, to: '2027-01-31T09:00:00.500+0000', toString: '2027-01-31 09:00:00 UTC' })
  const count = async (jql: string) => (await call('POST', '/rest/api/3/search/jql', { jql })).body.issues.length
  expect(await count('Release > "2027-01-31 09:00" AND Release < "2027/01/31 09:01" ORDER BY Release')).toBe(1)
  expect(await count('Release = 2027-01-31')).toBe(0)
})

it('keeps custom values through trash and restore', async () => {
  const id = (await call('POST', field, definition)).body.id
  await call('POST', options, { options: [{ value: 'Red' }] })
  expect((await call('PUT', issue, { fields: { [id]: { value: 'Red' } } })).status).toBe(204)
  await call('POST', extra + '/trash')
  expect((await call('GET', issue)).body.fields).not.toHaveProperty(id)
  await call('POST', extra + '/restore')
  expect((await call('GET', issue + '?fields=' + id)).body.fields[id].value).toBe('Red')
})

it('keeps the name and choice text from a save and rolls back invalid edits', async () => {
  const id = (await call('POST', field, definition)).body.id
  await call('POST', options, { options: [{ value: 'Red' }] })
  await call('PUT', issue, { fields: { summary: 'Saved', [id]: { value: 'Red' } } })
  await call('PUT', extra, { name: 'Colour' })
  await call('PUT', options, { options: [{ id: '10001', value: 'Ruby' }] })
  const entries = (await call('GET', issue + '/changelog')).body.values
  expect(entries.at(-1).items[1]).toMatchObject({ field: 'Color', fieldId: id, toString: 'Red' })
  const bad = await call('PUT', issue, { fields: { summary: 'Lost', [id]: { value: 'Red' } } })
  expect(bad.body.errors[id]).toBeTruthy()
  expect((await call('GET', issue)).body.fields.summary).toBe('Saved')
})

it('keeps a stop after commenting and uses the same watchers in search', async () => {
  await call('DELETE', ...examples.removeWatcher)
  await call('POST', ...examples.addComment)
  expect((await call('GET', ...examples.getIssueWatchers)).body.isWatching).toBe(false)
  const search = () => call('POST', '/rest/api/3/search/jql', { jql: 'key = DEMO-1 AND watcher = currentUser()' })
  expect((await search()).body.issues).toHaveLength(0)
  await call('POST', `${issue}/watchers`, 'user-ada')
  expect((await search()).body.issues).toHaveLength(1)
})

describe('notifications', () => {
  const path = '/rest/gidora/1/notifications'
  it('checks access on delivery and again when reading', async () => {
    const member = '/rest/gidora/1/project/DEMO/member/user-mei'
    const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
    await call('PUT', issue + '/assignee', { accountId: 'user-mei' })
    const { id } = (await call('GET', issue + '/transitions')).body.transitions[0]
    await call('POST', issue + '/transitions', { transition: { id } })
    await call('DELETE', member)
    await call('POST', issue + '/comment', { body: doc('Hidden') })
    await as('mei')
    expect((await call('GET', path + '/count')).body.count).toBe(0)
    await as('ada')
    await call('PUT', member + '?role=Viewer')
    await as('mei')
    const { values } = (await call('GET', path)).body
    expect(values.map((n: { kind: string }) => n.kind)).toEqual(['status', 'assignment'])
    expect((await call('PUT', path + '/' + values[0].id, { read: true })).status).toBe(204)
    expect((await call('GET', path + '/count')).body.count).toBe(1)
  })

  it('tells people once that a comment mentions them', async () => {
    const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
    const mention = { type: 'doc', version: 1, content: [{ type: 'paragraph', content: [{ type: 'mention', attrs: { id: 'user-mei', text: '@Mei' } }] }] }
    await call('DELETE', issue + '/watchers?accountId=user-mei')
    const { id } = (await call('POST', issue + '/comment', { body: doc('Quiet') })).body
    for (const body of [mention, doc('Quiet'), mention]) await call('PUT', issue + '/comment/' + id, { body })
    await as('mei')
    const { values } = (await call('GET', path)).body
    expect(values.filter((n: { commentId?: string }) => n.commentId === id).map((n: { kind: string }) => n.kind)).toEqual(['mention'])
  })

  it('tells people that long text fields mention them, once for each change', async () => {
    const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
    const mention = { type: 'doc', version: 1, content: [{ type: 'paragraph', content: [{ type: 'mention', attrs: { id: 'user-mei', text: '@Mei' } }] }] }
    const long = { ...definition, type: definition.type.replace('select', 'textarea') }
    const [notes, more] = [(await call('POST', field, long)).body.id, (await call('POST', field, long)).body.id]
    for (const fields of [{ [notes]: mention, [more]: mention }, { [notes]: mention }, { [notes]: doc('Quiet') }, { description: mention, [notes]: mention }]) {
      expect((await call('PUT', issue, { fields })).status).toBe(204)
    }
    const made = await call('POST', '/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { name: 'Task' }, summary: 'New', [notes]: mention } })
    expect(made.status).toBe(201)
    await as('mei')
    const { values } = (await call('GET', path)).body
    expect(values.map((n: { kind: string }) => n.kind)).toEqual(['mention', 'mention', 'mention'])
  })

  it('tells the members of a mentioned group, as the server does', async () => {
    const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
    const mention = (...ids: string[]) => ({ type: 'doc', version: 1, content: [{ type: 'paragraph', content: ids.map((id) => ({ type: 'mention', attrs: { id, text: '@Someone' } })) }] })
    const kinds = async () => (await call('GET', path)).body.values.map((n: { kind: string }) => n.kind)
    const { groupId } = (await call('POST', '/rest/api/3/group', { name: 'Elsewhere' })).body
    await call('POST', '/rest/api/3/group/user?groupId=' + groupId, { accountId: 'user-lucia' })
    await call('POST', '/rest/api/3/project/DEMO/role/3', { groupId: ['group-support', 'group-everyone'] })

    // Mei and Noam are in the group. Everyone, a group without a role here and an unknown ID tell nobody.
    const write = async (description: object) => expect((await call('PUT', issue, { fields: { description } })).status).toBe(204)
    await write(mention('group-support', 'group-everyone', groupId, 'nobody'))
    // Neither of them can read a comment for administrators.
    const visibility = { type: 'role', value: 'Administrator' }
    expect((await call('POST', issue + '/comment', { body: mention('group-support'), visibility })).status).toBe(201)
    // By name and through the group is once, and only the name starts a watch.
    await write(doc('Quiet'))
    await write(mention('group-support', 'user-mei'))
    expect((await call('POST', issue + '/comment', { body: mention('group-support') })).status).toBe(201)
    const { watchers } = (await call('GET', issue + '/watchers')).body
    expect(watchers.map((w: { accountId: string }) => w.accountId).sort()).toEqual(['user-ada', 'user-mei'])
    await as('lucia')
    expect(await kinds()).toEqual([])
    for (const name of ['noam', 'mei']) {
      await as(name)
      expect(await kinds(), name).toEqual(['mention', 'mention', 'mention'])
    }

    // A group with more members than a mention tells is too large, and tells nobody.
    await as('ada')
    for (let n = 2; n <= 50; n++) {
      const { accountId } = (await call('POST', '/rest/api/3/user', { emailAddress: `crowd${n}@example.com`, products: [] })).body
      await call('POST', '/rest/api/3/group/user?groupId=group-support', { accountId })
    }
    expect((await call('POST', issue + '/comment', { body: mention('group-support') })).status).toBe(201)
    await as('noam')
    expect(await kinds()).toEqual(['mention', 'mention', 'mention'])
  })

  it('hides a limited comment and its message from others', async () => {
    const as = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })
    const mention = { type: 'doc', version: 1, content: [{ type: 'paragraph', content: [{ type: 'mention', attrs: { id: 'user-mei', text: '@Mei' } }] }] }
    const total = async () => (await call('GET', issue + '/comment')).body.total
    const before = { total: await total(), updated: (await call('GET', issue)).body.fields.updated }
    const role = { type: 'role', value: 'Administrator', identifier: 'Administrator' }
    expect((await call('POST', issue + '/comment', { body: mention, visibility: { type: 'group', value: 'Customer support' } })).status).toBe(400)
    const { status, body } = await call('POST', issue + '/comment', { body: mention, visibility: role })
    expect([status, body.visibility]).toEqual([201, role])
    expect((await call('GET', issue)).body.fields.updated).toBe(before.updated)
    const one = issue + '/comment/' + body.id
    await as('mei')
    expect(await total()).toBe(before.total)
    for (const [method, sent] of [['GET'], ['PUT', { body: doc('x') }], ['DELETE']] as const) expect((await call(method, one, sent)).status).toBe(404)
    const messages = async () => (await call('GET', path)).body.values.filter((n: { commentId?: string }) => n.commentId === body.id)
    expect(await messages()).toEqual([])
    await as('ada')
    expect((await call('PUT', one, { body: mention })).body.visibility).toEqual(role)
    expect((await call('PUT', one, { body: mention, visibility: null })).body.visibility).toBeUndefined()
    await as('mei')
    expect(await total()).toBe(before.total + 1)
    expect(await messages()).toEqual([])
  })

  it('keeps later arrivals unread and removes deleted comments', async () => {
    const page = (await call('GET', path + '?maxResults=1')).body
    const through = page.values[0].id
    await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
    expect((await call('PUT', path + '/' + through, { read: true })).status).toBe(404)
    const comment = (await call('POST', issue + '/comment', { body: doc('New') })).body
    await call('POST', '/rest/gidora/1/session', { email: 'ada@example.com', password: 'any' })
    expect((await call('POST', path + '/read', { through })).status).toBe(204)
    expect((await call('GET', path + '/count')).body.count).toBe(1)
    expect((await call('GET', path + '?unread=true')).body.values[0].commentId).toBe(comment.id)
    expect((await call('GET', path + '?cursor=' + page.nextCursor)).body.values).toHaveLength(2)
    await call('DELETE', issue + '/comment/' + comment.id)
    expect((await call('GET', path + '/count')).body.count).toBe(0)
  })
})

it('uses the screen for both metadata and writes', async () => {
  const path = '/rest/gidora/1/screens'
  const fields = [{ key: 'labels', create: true, edit: true, page: false, required: true }]
  const update = { action: 'update', version: 1, id: '1', fields }
  expect((await call('POST', path, update)).status).toBe(204)
  expect((await call('POST', path, update)).status).toBe(409)
  const meta = await call('GET', issue + '/editmeta')
  expect(Object.keys(meta.body.fields)).toEqual(['project', 'issuetype', 'summary', 'parent', 'labels'])
  expect(meta.body.fields.labels.required).toBe(true)
  expect((await call('PUT', issue, { fields: { labels: [] } })).status).toBe(400)
  expect((await call('PUT', issue, { fields: { duedate: null } })).status).toBe(400)
  expect((await call('PUT', issue, { fields: { labels: ['saved'] } })).status).toBe(204)
  expect((await call('GET', issue)).body.fields.labels).toEqual(['saved'])
})

it('checks the selected screen before changing status and fields together', async () => {
  const screens = '/rest/gidora/1/screens'
  const fields = [{ key: 'duedate', edit: true, create: false, page: false, required: true }]
  await call('POST', screens, { version: 1, action: 'create', name: 'Release', fields })
  const screenId = (await call('GET', screens)).body.screens[1].id
  const transitionScreen = { ruleKey: 'system:transition-screen', parameters: { screenId } }
  const flow = { name: 'Ship', statuses: ['1', '2', '3'].map(statusReference => ({ statusReference })), transitions: [
    { id: '0', name: 'Start', type: 'INITIAL', toStatusReference: '1' },
    ...['1', '2', '3'].map(id => ({ id, name: id, type: 'GLOBAL', toStatusReference: id, transitionScreen })),
  ] }
  const workflowId = (await call('POST', '/rest/api/3/workflows/create', { workflows: [flow] })).body.workflows[0].id
  await call('PUT', '/rest/gidora/1/project/DEMO/workflow', { workflowId })
  expect((await call('POST', screens, { version: 2, action: 'delete', id: screenId })).status).toBe(409)
  const path = issue + '/transitions'
  const move = (await call('GET', path + '?expand=transitions.fields')).body.transitions[0]
  expect(move.fields.duedate.required).toBe(true)
  const transition = { id: move.id }
  expect((await call('POST', path, { transition, fields: { duedate: null } })).status).toBe(400)
  expect((await call('POST', path, { transition, update: { duedate: [{ set: '2027-01-01' }] } })).status).toBe(204)
  expect((await call('GET', issue)).body.fields.duedate).toBe('2027-01-01')
})

it('adds up estimates without rounding errors and counts the missing ones', async () => {
  const setting = '/rest/gidora/1/project/DEMO/estimation'
  await call('POST', field, { ...definition, type: definition.type.replace('select', 'float') })
  await call('PUT', setting, { fieldId: 'customfield_10001' })
  const sums = async () => (await call('GET', '/rest/gidora/1/project/DEMO/board-columns')).body.estimates?.sums
  const [column, before] = Object.entries<{ sum: string; missing: number }>(await sums()).find(([, s]) => s.missing > 1)!
  expect(before.sum).toBe('0')
  const { columns } = (await call('GET', '/rest/gidora/1/project/DEMO/board-columns')).body
  const cards = (await call('GET', `${boardIssues}/issue?maxResults=100`)).body.issues as { key: string; fields: { status: { id: string } } }[]
  const [one, two] = cards.filter((c) => columns[Number(column)].statuses.includes(c.fields.status.id))
  for (const [card, value] of [[one, '0.1'], [two, '0.2']] as const) {
    expect((await call('PUT', `/rest/agile/1.0/issue/${card!.key}/estimation?boardId=1`, { value })).body.value).toBe(value)
  }
  expect((await sums())[column]).toEqual({ sum: '0.3', missing: before.missing - 2 })
  await call('POST', extra + '/trash')
  expect(await sums()).toBeUndefined()
})

it('saves a comment and a resolution with a move, or nothing', async () => {
  const screens = '/rest/gidora/1/screens'
  const field = (key: string, required: boolean) => ({ key, edit: true, create: false, page: false, required })
  await call('POST', screens, { version: 1, action: 'create', name: 'Close', fields: [field('resolution', true), field('comment', true)] })
  const screenId = (await call('GET', screens)).body.screens[1].id
  const transitionScreen = { ruleKey: 'system:transition-screen', parameters: { screenId } }
  const flow = { name: 'Close', statuses: ['1', '2', '3'].map(statusReference => ({ statusReference })), transitions: [
    { id: '0', name: 'Start', type: 'INITIAL', toStatusReference: '1' },
    { id: '11', name: 'Reopen', type: 'GLOBAL', toStatusReference: '1' },
    { id: '12', name: 'Begin', type: 'GLOBAL', toStatusReference: '2' },
    { id: '13', name: 'Close', type: 'GLOBAL', toStatusReference: '3', transitionScreen },
  ] }
  const workflowId = (await call('POST', '/rest/api/3/workflows/create', { workflows: [flow] })).body.workflows[0].id
  await call('PUT', '/rest/gidora/1/project/DEMO/workflow', { workflowId })
  const path = issue + '/transitions'
  await call('POST', path, { transition: { id: '11' } })
  const { fields } = (await call('GET', path + '?expand=transitions.fields&transitionId=13')).body.transitions[0]
  expect(Object.keys(fields)).toEqual(['resolution', 'comment'])

  const comments = async () => (await call('GET', issue + '/comment')).body.total
  const total = await comments()
  const comment = [{ add: { body: { type: 'doc', version: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Too late.' }] }] } } }]
  const transition = { id: '13' }
  for (const [body, errors] of [
    [{}, ['comment', 'resolution']],
    [{ fields: { resolution: { id: '99' } }, update: { comment } }, ['resolution']],
    [{ fields: { resolution: { id: '2' } }, update: { comment: [...comment, ...comment] } }, ['comment']],
  ] as const) {
    const reply = await call('POST', path, { transition, ...body })
    expect(reply.status).toBe(400)
    expect(Object.keys(reply.body.errors).sort()).toEqual(errors)
  }
  expect(await comments()).toBe(total)
  expect((await call('GET', issue)).body.fields.resolution).toBeNull()

  expect((await call('POST', path, { transition, fields: { resolution: { id: '2' } }, update: { comment } })).status).toBe(204)
  expect(await comments()).toBe(total + 1)
  expect((await call('GET', issue)).body.fields.resolution.id).toBe('2')
  expect((await call('DELETE', '/rest/api/3/resolution/2?replaceWith=1')).status).toBe(303)
  expect((await call('GET', issue)).body.fields.resolution.id).toBe('1')
  // Without a screen, a move still takes a comment.
  expect((await call('POST', path, { transition: { id: '11' }, update: { comment } })).status).toBe(204)
  expect(await comments()).toBe(total + 2)
  expect((await call('GET', issue)).body.fields.resolution).toBeNull()
})

it('offers the types of the project, and deletes one with a replacement', async () => {
  const types = '/rest/api/3/issuetype'
  const schemes = '/rest/api/3/issuetypescheme'
  const { id } = (await call('POST', types, { name: 'Incident' })).body
  expect((await call('POST', types, { name: 'incident' })).status).toBe(409)
  const project = (await call('GET', '/rest/api/3/project/DEMO')).body
  expect(project.issueTypes.map((x: { id: string }) => x.id)).toEqual(['1', '2', '3', '4', '5'])
  const incident = { fields: { project: { key: 'DEMO' }, issuetype: { id }, summary: 'Down' } }
  expect((await call('POST', '/rest/api/3/issue', incident)).status).toBe(400)

  const only = (await call('POST', schemes, { name: 'Support', issueTypeIds: [id] })).body.issueTypeSchemeId
  const refused = await call('PUT', schemes + '/project', { projectId: project.id, issueTypeSchemeId: only })
  expect([refused.status, Number(refused.body.errors.issues) > 0]).toEqual([400, true])
  expect((await call('PUT', schemes + '/1/issuetype', { issueTypeIds: [id] })).status).toBe(204)
  expect((await call('PUT', schemes + '/1', { defaultIssueTypeId: id })).status).toBe(204)
  expect((await call('GET', '/rest/api/3/issue/createmeta/DEMO/issuetypes')).body.defaultIssueTypeId).toBe(id)
  const made = (await call('POST', '/rest/api/3/issue', incident)).body.key

  expect((await call('DELETE', `${types}/${id}?alternativeIssueTypeId=2`)).body.errors).toEqual({ schemes: 'Support' })
  await call('DELETE', `${schemes}/${only}`)
  expect((await call('DELETE', `${types}/${id}`)).status).toBe(404)
  expect((await call('DELETE', `${types}/${id}?alternativeIssueTypeId=2`)).status).toBe(204)
  expect((await call('GET', '/rest/api/3/issue/' + made)).body.fields.issuetype.id).toBe('2')
  expect((await call('GET', '/rest/api/3/issue/createmeta/DEMO/issuetypes')).body.defaultIssueTypeId).toBe('2')
})

it('takes only pictures that are files of the issue', async () => {
  const text = (id: string, type = 'file') => ({ type: 'doc', version: 1, content: [{ type: 'mediaSingle', content: [{ type: 'media', attrs: { type, id, collection: '' } }] }] })
  const path = file.replace('58002', '58001')
  const save = async (id: string, type?: string) => (await call('PUT', issue, { fields: { description: text(id, type) } })).status
  for (const [id, type] of [['58002'], ['999999'], ['58001', 'external']] as const) {
    expect(await save(id, type)).toBe(400)
    expect((await call('POST', issue + '/comment', { body: text(id, type) })).status).toBe(400)
  }
  expect(await save('58001')).toBe(204)
  // The text can still be saved without the file, but not used elsewhere.
  expect((await call('DELETE', path)).status).toBe(204)
  expect(await save('58001')).toBe(204)
  expect((await call('POST', issue + '/comment', { body: text('58001') })).status).toBe(400)
})

it('hides values where a field doesn’t exist, and keeps them', async () => {
  await call('POST', field, definition)
  const [red] = (await call('POST', options, { options: [{ value: 'Red' }] })).body.options
  const value = async () => (await call('GET', issue)).body.fields.customfield_10001
  expect((await call('PUT', issue, { fields: { customfield_10001: red } })).status).toBe(204)
  const { project, issuetype } = (await call('GET', issue)).body.fields
  const own = { name: 'Own', projectIds: [project.id], issueTypeIds: [], defaultValue: '' }
  const { id } = (await call('POST', settings, own)).body
  expect((await call('POST', settings, { ...own, name: 'Other' })).status).toBe(400)
  const green = (await call('POST', `${extra}/context/${id}/option`, { options: [{ value: 'Green' }] })).body.options[0]
  expect(await value()).toMatchObject({ value: 'Red' })
  expect((await call('PUT', issue, { fields: { customfield_10001: red } })).status).toBe(204)
  const others = ['1', '2', '3'].filter((x) => x !== issuetype.id)
  expect((await call('PUT', `${settings}/${id}`, { ...own, issueTypeIds: others, defaultValue: green.id })).status).toBe(204)
  expect(await value()).toBeNull()
  expect((await call('PUT', issue, { fields: { customfield_10001: null } })).status).toBe(400)
  const made = await call('POST', '/rest/api/3/issue', { fields: { project: { id: project.id }, issuetype: { id: others[0] }, summary: 'New' } })
  expect((await call('GET', `/rest/api/3/issue/${made.body.key}`)).body.fields.customfield_10001).toMatchObject({ value: 'Green' })
  expect((await call('DELETE', `${extra}/context/${id}`)).status).toBe(204)
  expect(await value()).toMatchObject({ value: 'Red' })
})

describe('parents', () => {
  const create = async (type: string, parent?: string) => {
    const made = await call('POST', '/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { name: type }, summary: type, ...(parent && { parent: { key: parent } }) } })
    return (made.body.key ?? made.body.errors) as string
  }
  const fields = async (key: string) => (await call('GET', '/rest/api/3/issue/' + key)).body.fields
  const found = async (jql: string) => (await call('POST', '/rest/api/3/search/jql', { jql: jql + ' ORDER BY key', fields: ['summary'] })).body.issues?.map((i: { key: string }) => i.key)

  it('keeps the levels, and records both ends', async () => {
    const epic = await create('Epic'), story = await create('Story', epic), sub = await create('Sub-task', story)
    expect((await fields(story)).parent.key).toBe(epic)
    expect((await fields(story)).subtasks.map((i: { key: string }) => i.key)).toEqual([sub])
    expect(await create('Sub-task')).toHaveProperty('parent')
    expect(await create('Sub-task', epic)).toHaveProperty('parent')
    expect(await create('Epic', epic)).toHaveProperty('parent')
    expect((await call('PUT', '/rest/api/3/issue/' + story, { fields: { issuetype: { name: 'Epic' } } })).body.errors).toHaveProperty('issuetype')
    expect((await call('PUT', '/rest/api/3/issue/' + story, { fields: { parent: null } })).status).toBe(204)
    const log = await call('GET', `/rest/api/3/issue/${story}/changelog`)
    expect(log.body.values.at(-1).items).toEqual([expect.objectContaining({ fieldId: 'parent', fromString: epic })])
    expect((await call('DELETE', '/rest/api/3/issue/' + story)).body.errors).toEqual({ subtasks: '1' })
    expect((await call('DELETE', `/rest/api/3/issue/${story}?deleteSubtasks=true`)).status).toBe(204)
    expect((await call('GET', '/rest/api/3/issue/' + sub)).status).toBe(404)
  })

  it('finds children, and leaves sub-tasks out of the backlog', async () => {
    const epic = await create('Epic'), story = await create('Story', epic), sub = await create('Sub-task', story)
    expect(await found(`parent = ${epic}`)).toEqual([story])
    expect(await found('parent is not EMPTY')).toEqual([story, sub])
    expect(await found(`parent != ${epic}`)).toEqual([sub])
    expect(await found('parent = DEMO-999')).toBeUndefined()
    expect((await call('POST', '/rest/agile/1.0/backlog/1/issue', { issues: [sub] })).status).toBe(400)
    expect((await call('POST', '/rest/agile/1.0/backlog/1/issue', { issues: [story] })).status).toBe(204)
    const keys = async (list: string) => (await call('GET', `${boardIssues}/${list}?maxResults=100`)).body.issues.map((i: { key: string }) => i.key)
    expect(await keys('backlog')).toContain(story)
    expect(await keys('backlog')).not.toContain(sub)
    expect(await keys('issue')).not.toContain(sub)
  })
})

describe('components', () => {
  const api = '/rest/api/3'
  const add = async (name: string, more = {}) => (await call('POST', api + '/component', { project: 'DEMO', name, ...more })).body.id as string
  const create = (fields = {}) => call('POST', api + '/issue', { fields: { project: { key: 'DEMO' }, issuetype: { name: 'Task' }, summary: 'New', ...fields } })
  const fields = async (key: string) => (await call('GET', `${api}/issue/${key}`)).body.fields
  const names = async (key: string) => (await fields(key)).components.map((c: { name: string }) => c.name)
  const found = async (jql: string) => (await call('POST', api + '/search/jql', { jql: jql + ' ORDER BY key', fields: ['summary'] })).body.issues?.map((i: { key: string }) => i.key)
  const signIn = (name: string) => call('POST', '/rest/gidora/1/session', { email: `${name}@example.com`, password: 'any' })

  it('keeps names apart, and only lets those who manage the project change them', async () => {
    const shop = await add('Shop')
    expect((await call('POST', api + '/component', { project: 'DEMO', name: ' shop ' })).body.errors).toHaveProperty('name')
    expect((await call('POST', api + '/component', { project: 'DEMO', name: ' ' })).body.errors).toHaveProperty('name')
    expect((await call('POST', api + '/component', { project: 'DEMO', name: 'Cart', leadAccountId: 'user-former' })).body.errors).toHaveProperty('leadAccountId')
    expect((await call('POST', api + '/component', { project: 'LANG', name: 'Shop' })).status).toBe(201)
    await signIn('mei')
    expect((await call('GET', `${api}/component/${shop}`)).body.name).toBe('Shop')
    expect((await call('PUT', `${api}/component/${shop}`, { name: 'Mine' })).status).toBe(403)
    expect((await call('DELETE', `${api}/component/${shop}`)).status).toBe(403)
  })

  it('is a field of projects that have some', async () => {
    const listed = async () => Object.keys((await call('GET', issue + '/editmeta')).body.fields)
    expect(await listed()).not.toContain('components')
    const shop = await add('Shop'), cart = await add('Cart')
    expect(await listed()).toContain('components')
    expect((await call('PUT', issue, { fields: { components: [{ id: shop }, { name: 'cart' }] } })).status).toBe(204)
    expect(await names('DEMO-1')).toEqual(['Cart', 'Shop'])
    expect((await call('PUT', issue, { update: { components: [{ remove: { name: 'Shop' } }] } })).status).toBe(204)
    expect(await names('DEMO-1')).toEqual(['Cart'])
    expect((await call('PUT', issue, { fields: { components: [{ id: '1' }] } })).body.errors).toHaveProperty('components')
    const log = await call('GET', issue + '/changelog')
    expect(log.body.values.at(-1).items).toEqual([expect.objectContaining({ fieldId: 'components', from: shop, fromString: 'Shop' })])
    expect(await found(`component = ${cart}`)).toEqual(['DEMO-1'])
    expect(await found('component = Shop')).toEqual([])
    expect(await found('component is not EMPTY')).toEqual(['DEMO-1'])
    expect(await found('component = Nothing')).toBeUndefined()
    const { results } = (await call('GET', api + '/jql/autocompletedata/suggestions?fieldName=component')).body
    expect(results.map((r: { value: string }) => r.value)).toEqual(['Cart', 'Shop'])
  })

  it('gives new issues to someone, unless the request says who', async () => {
    const cart = await add('Cart'), shop = await add('Shop', { leadAccountId: 'user-mei', assigneeType: 'COMPONENT_LEAD' })
    const components = [{ id: cart }, { id: shop }]
    const assignee = async (more = {}) => (await fields((await create({ components, ...more })).body.key)).assignee?.accountId
    expect(await assignee()).toBe('user-mei')
    expect(await assignee({ assignee: { accountId: '-1' } })).toBe('user-mei')
    expect(await assignee({ assignee: null })).toBeUndefined()
    expect(await assignee({ assignee: { accountId: 'user-noam' } })).toBe('user-noam')
  })

  it('moves the issues of a deleted component, and survives the trash', async () => {
    const shop = await add('Shop'), cart = await add('Cart')
    await call('PUT', issue, { fields: { components: [{ id: shop }] } })
    expect((await call('DELETE', `${api}/component/${shop}?moveIssuesTo=${shop}`)).status).toBe(404)
    expect((await call('DELETE', `${api}/component/${shop}?moveIssuesTo=${cart}`)).status).toBe(204)
    expect(await names('DEMO-1')).toEqual(['Cart'])
    expect((await call('GET', `${api}/component/${cart}/relatedIssueCounts`)).body.issueCount).toBe(1)
    await call('DELETE', api + '/project/DEMO')
    expect((await call('GET', `${api}/component/${cart}`)).status).toBe(404)
    await call('POST', api + '/project/DEMO/restore')
    expect(await names('DEMO-1')).toEqual(['Cart'])
  })
})

describe('versions', () => {
  const api = '/rest/api/3'
  const add = async (name: string, more = {}) => (await call('POST', api + '/version', { project: 'DEMO', name, ...more })).body.id as string
  const fields = async (key: string) => (await call('GET', `${api}/issue/${key}`)).body.fields
  const names = async (key: string, field = 'fixVersions') => (await fields(key))[field].map((v: { name: string }) => v.name)
  const give = (key: string, fixVersions: string[], versions: string[] = []) => call('PUT', `${api}/issue/${key}`, { fields: { fixVersions: fixVersions.map((id) => ({ id })), versions: versions.map((id) => ({ id })) } })
  const found = async (jql: string) => (await call('POST', api + '/search/jql', { jql: jql + ' ORDER BY key', fields: ['summary'] })).body.issues?.map((i: { key: string }) => i.key)
  const order = async () => (await call('GET', api + '/project/DEMO/versions')).body.map((v: { name: string }) => v.name)
  const signIn = (name: string) => call('POST', '/rest/gidora/1/session', { email: `${name}@example.com`, password: 'any' })

  it('checks names and dates, and only lets those who manage the project change them', async () => {
    const id = await add('1.0', { startDate: '2027-01-04', releaseDate: '2027-02-01' })
    expect((await call('POST', api + '/version', { project: 'DEMO', name: ' 1.0 ' })).body.errors).toHaveProperty('name')
    expect((await call('POST', api + '/version', { project: 'DEMO', name: '2.0', startDate: '2027-02-30' })).body.errors).toHaveProperty('startDate')
    expect((await call('PUT', `${api}/version/${id}`, { releaseDate: '2027-01-01' })).body.errors).toHaveProperty('releaseDate')
    expect((await call('PUT', `${api}/version/${id}`, { releaseDate: '' })).body).not.toHaveProperty('releaseDate')
    await signIn('mei')
    expect((await call('GET', `${api}/version/${id}`)).body).toMatchObject({ name: '1.0', startDate: '2027-01-04', overdue: false })
    expect((await call('PUT', `${api}/version/${id}`, { name: 'Mine' })).status).toBe(403)
    expect((await call('POST', `${api}/version/${id}/removeAndSwap`, {})).status).toBe(403)
  })

  it('keeps an order', async () => {
    const [one, , three] = [await add('1'), await add('2'), await add('3')]
    const move = (id: string, body: object) => call('POST', `${api}/version/${id}/move`, body)
    await move(three, { position: 'Earlier' })
    expect(await order()).toEqual(['1', '3', '2'])
    await move(one, { after: `http://localhost${api}/version/${three}` })
    expect(await order()).toEqual(['3', '1', '2'])
    expect((await move(one, {})).status).toBe(400)
  })

  it('gives issues versions, but no archived ones', async () => {
    const listed = async () => Object.keys((await call('GET', issue + '/editmeta')).body.fields)
    expect(await listed()).not.toContain('fixVersions')
    const one = await add('1.0'), two = await add('2.0')
    expect(await listed()).toEqual(expect.arrayContaining(['versions', 'fixVersions']))
    expect((await give('DEMO-1', [two, one], [one])).status).toBe(204)
    expect(await names('DEMO-1')).toEqual(['1.0', '2.0'])
    await call('PUT', `${api}/version/${one}`, { archived: true })
    expect((await give('DEMO-1', [one])).status).toBe(204)
    expect((await give('DEMO-2', [one])).body.errors).toHaveProperty('fixVersions')
    const { items } = (await call('GET', issue + '/changelog')).body.values.at(-1)
    expect(items).toEqual([expect.objectContaining({ fieldId: 'versions', from: one, fromString: '1.0' }), expect.objectContaining({ fieldId: 'fixVersions', from: two, fromString: '2.0' })])
  })

  it('moves unfinished issues with a release, and all with a merge', async () => {
    const one = await add('1.0'), two = await add('2.0')
    const done = (await found('statusCategory = Done AND project = DEMO'))[0], open = (await found('statusCategory != Done AND project = DEMO'))[0]
    await give(done, [one], [one])
    await give(open, [one], [one])
    const to = (id: string) => `http://localhost${api}/version/${id}`
    expect((await call('PUT', `${api}/version/${one}`, { moveUnfixedIssuesTo: to(two) })).status).toBe(400)
    expect((await call('PUT', `${api}/version/${one}`, { released: true, moveUnfixedIssuesTo: to(one) })).status).toBe(400)
    expect((await call('PUT', `${api}/version/${one}`, { released: true, moveUnfixedIssuesTo: to(two) })).status).toBe(200)
    expect([await names(done), await names(open), await names(open, 'versions')]).toEqual([['1.0'], ['2.0'], ['1.0']])
    expect((await call('GET', `${api}/version/${two}/unresolvedIssueCount`)).body).toMatchObject({ issuesCount: 1, issuesUnresolvedCount: 1 })
    expect((await call('PUT', `${api}/version/${one}/mergeto/${one}`)).status).toBe(400)
    expect((await call('PUT', `${api}/version/${one}/mergeto/${two}`)).status).toBe(204)
    expect([await names(done), await names(open, 'versions')]).toEqual([['2.0'], ['2.0']])
    await call('DELETE', api + '/project/DEMO')
    expect((await call('GET', `${api}/version/${two}`)).status).toBe(404)
    await call('POST', api + '/project/DEMO/restore')
    expect(await names(done)).toEqual(['2.0'])
  })

  it('finds issues by version and by function', async () => {
    const one = await add('1.0', { released: true }), two = await add('2.0')
    await add('0.9', { released: true, archived: true })
    await give('DEMO-1', [one])
    await give('DEMO-2', [two], [one])
    expect(await found('fixVersion = 1.0')).toEqual(['DEMO-1'])
    expect(await found(`fixVersion != ${one}`)).toEqual(['DEMO-2'])
    expect(await found('affectedVersion is not EMPTY')).toEqual(['DEMO-2'])
    expect(await found('fixVersion in releasedVersions()')).toEqual(['DEMO-1'])
    expect(await found('fixVersion in unreleasedVersions(DEMO)')).toEqual(['DEMO-2'])
    expect(await found('fixVersion = latestReleasedVersion(DEMO)')).toEqual(['DEMO-1'])
    expect(await found('fixVersion in (earliestUnreleasedVersion(demo), 1.0)')).toEqual(['DEMO-1', 'DEMO-2'])
    expect(await found('fixVersion = latestReleasedVersion(LANG)')).toEqual([])
    for (const wrong of ['fixVersion = 3.0', 'fixVersion = releasedVersions()', 'fixVersion = latestReleasedVersion()', 'fixVersion in releasedVersions(NONE)', 'fixVersion > 1.0']) expect(await found(wrong), wrong).toBeUndefined()
    const { results } = (await call('GET', api + '/jql/autocompletedata/suggestions?fieldName=fixVersion')).body
    expect(results.map((r: { value: string }) => r.value)).toEqual(['2.0', '1.0', '0.9'])
  })
})

it('keeps copied dashboard settings private and independent', async () => {
  const shared = { ...details, sharePermissions: [{ type: 'loggedin' }] }
  expect((await call('PUT', dashboard, shared)).status).toBe(200)
  await call('POST', ...examples.signIn)
  expect((await call('DELETE', properties + '/config')).status).toBe(403)
  const copy = (await call('POST', dashboard + '/copy', details)).body
  expect(copy.sharePermissions).toEqual([])
  const path = dashboards + '/' + copy.id
  const item = (await call('GET', path + '/gadget')).body.gadgets[0].id
  expect(item).not.toBe(51001)
  const config = path + '/items/' + item + '/properties/config'
  expect((await call('PUT', config, { text: 'Mine' })).status).toBe(200)
  expect((await call('GET', properties + '/config')).body.value.text).toBe('Notes')
  await call('POST', '/rest/gidora/1/session', { email: 'ada@example.com', password: 'any' })
  expect((await call('GET', config)).status).toBe(404)
})

it('counts issues by the values of a field', async () => {
  const counts = async (body: object) => (await call('POST', '/rest/gidora/1/issue-counts', body)).body
  expect(await counts({ jql: 'project = LANG ORDER BY key', field: 'priority', maxValues: 1 })).toEqual({
    total: 4, jql: 'project = LANG', values: [{ name: 'Medium', count: 2, jql: 'priority = "3"' }], others: { count: 2, values: 2 },
  })
  const labels = await counts({ jql: 'project = DEMO', field: 'labels' })
  expect(labels.values[0]).toEqual({ name: 'checkout', count: 2, jql: 'labels = "checkout"' })
  expect(labels.empty).toEqual({ count: 3, jql: 'labels IS EMPTY' })
  expect((await call('POST', '/rest/gidora/1/issue-counts', { field: 'summary' })).body.errors).toHaveProperty('field')
  expect((await call('POST', '/rest/gidora/1/issue-counts', { filterId: '99', field: 'status' })).status).toBe(404)
})

it('keeps the home page only while its dashboard can be seen', async () => {
  const home = '/rest/gidora/1/home'
  expect((await call('PUT', dashboard, { ...details, sharePermissions: [{ type: 'loggedin' }] })).status).toBe(200)
  await call('POST', ...examples.signIn)
  expect((await call('PUT', '/rest/gidora/1/dashboard/51000/home')).status).toBe(204)
  expect((await call('GET', home)).body).toEqual({ dashboardId: '51000' })
  await call('POST', '/rest/gidora/1/session', { email: 'ada@example.com', password: 'any' })
  expect((await call('GET', home)).body).toEqual({})
  await call('PUT', dashboard, details)
  await call('POST', ...examples.signIn)
  expect((await call('GET', home)).body).toEqual({})
})

it('counts one vote per person in searches', async () => {
  expect((await call('POST', ...examples.addVote)).status).toBe(204)
  expect((await call('POST', ...examples.addVote)).status).toBe(400)
  const { body } = await call('POST', '/rest/api/3/search/jql', { jql: 'votes > 0 AND voter = currentUser()', fields: ['votes'] })
  expect(body.issues).toHaveLength(1)
  expect(body.issues[0].fields.votes).toMatchObject({ votes: 1, hasVoted: true })
  expect((await call('DELETE', ...examples.removeVote)).status).toBe(204)
  expect((await call('DELETE', ...examples.removeVote)).status).toBe(404)
})

it('limits work lists, totals, sync and search to the reader', async () => {
  const visibility = { type: 'role', value: 'Administrator' }
  const { body } = await call('POST', work, { timeSpent: '1h 20m', visibility })
  const entry = work + '/' + body.id
  expect((await call('PUT', entry, { timeSpent: '1d' })).body.visibility.value).toBe(visibility.value)
  expect((await call('GET', issue)).body.fields.timespent).toBe(28800)
  await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
  expect((await call('GET', entry)).status).toBe(404)
  expect((await call('GET', work)).body.total).toBe(0)
  expect((await call('GET', issue)).body.fields.timetracking.timeSpentSeconds).toBeUndefined()
  expect((await call('GET', '/rest/api/3/worklog/updated?since=0')).body.values).toEqual([])
  expect((await call('POST', '/rest/api/3/search/jql', { jql: 'timeSpent >= 1m' })).body.issues).toEqual([])
})

describe('the archive', () => {
  const [archived, list] = ['/rest/gidora/1/project/DEMO/archived-issues', '/rest/api/3/project/search']
  const count = async () => (await call('POST', '/rest/api/3/search/approximate-count', { jql: 'project = DEMO' })).body.count
  const signIn = (name: string) => call('POST', '/rest/gidora/1/session', { email: name + '@example.com', password: 'any' })

  it('takes an issue out of lists, keeps it as it is and brings it back', async () => {
    const before = await count()
    const { body } = await call('PUT', ...examples.archiveIssues)
    expect(body).toMatchObject({ numberOfIssuesUpdated: 1, errors: { issuesNotFound: { count: 1, issueIdsOrKeys: ['DEMO-99'] } } })
    expect(await count()).toBe(before - 1)
    expect((await call('GET', issue)).body.properties).toMatchObject({ listed: false, archive: { project: false, withParent: false, canRestore: true, by: { displayName: 'Ada Bello' } } })
    expect((await call('GET', archived)).body).toMatchObject({ total: 1, canRestore: true, values: [{ key: 'DEMO-1' }] })
    for (const reply of [
      await call('PUT', issue, { fields: { summary: 'No' } }), await call('DELETE', issue), await call('POST', issue + '/votes'), await call('POST', issue + '/watchers', 'user-ada'),
      await call('POST', issue + '/comment', { body: doc('No') }), await call('POST', '/rest/api/3/issueLink', { type: { name: 'Relates' }, inwardIssue: { key: 'DEMO-2' }, outwardIssue: { key: 'DEMO-1' } }),
      await call('PUT', '/rest/agile/1.0/issue/rank', { issues: ['DEMO-1'], rankAfterIssue: 'DEMO-2' }),
    ]) expect(reply.status).toBe(409)
    await signIn('mei')
    expect((await call('GET', issue)).body.properties.archive.canRestore).toBe(false)
    expect((await call('PUT', ...examples.unarchiveIssues)).status).toBe(403)
    await signIn('ada')
    expect((await call('PUT', ...examples.unarchiveIssues)).body).toEqual({ numberOfIssuesUpdated: 1, errors: {} })
    expect(await count()).toBe(before)
    const { values } = (await call('GET', issue + '/changelog')).body
    expect(values.slice(-2).map((x: { items: { field: string }[] }) => x.items.map((i) => i.field))).toEqual([['archived'], ['archived']])
  })

  it('says why a bulk change left issues out', async () => {
    await call('PUT', ...examples.archiveIssues)
    await call('POST', ...examples.submitBulkWatch)
    expect((await call('GET', '/rest/gidora/1/bulk')).body[0].failures).toEqual([{ key: 'DEMO-1', reason: 'archived' }])
  })

  it('moves issues to another project and keeps their old keys', async () => {
    await call('POST', '/rest/api/3/project', { key: 'SHOP', name: 'Shop' })
    const parent = (await call('GET', '/rest/api/3/issue/DEMO-1')).body
    const types = (await call('GET', '/rest/api/3/project/SHOP/statuses')).body as { id: string; subtask: boolean }[]
    const sub = (await call('POST', '/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { id: types.find(t => t.subtask)!.id }, parent: { key: 'DEMO-1' }, summary: 'Below' } })).body.key
    const move = async (place: string, id: string) => {
      expect((await call('POST', bulk + 'move', { targetToSourcesMapping: { [place]: { issueIdsOrKeys: [id], inferStatusDefaults: true } } })).status).toBe(201)
      return (await call('GET', '/rest/gidora/1/bulk')).body[0].failures
    }
    const type = parent.fields.issuetype.id
    expect(await move('SHOP,' + type, 'DEMO-1')).toEqual([])
    const moved = (await call('GET', '/rest/api/3/issue/DEMO-1')).body
    expect([moved.id, moved.key]).toEqual([parent.id, 'SHOP-1'])
    expect((await call('GET', '/rest/api/3/issue/' + sub)).body.fields.parent.key).toBe('SHOP-1')
    expect((await call('POST', '/rest/api/3/search/jql', { jql: 'key = DEMO-1', fields: ['summary'] })).body.issues).toHaveLength(1)
    // A type that can't have sub-tasks doesn't fit, and nothing changes.
    expect(await move('DEMO,' + types.find(t => t.subtask)!.id, 'SHOP-1')).toEqual([{ key: 'SHOP-1', reason: 'type' }])
    // It gets its old number back.
    expect(await move('DEMO,' + type, 'SHOP-1')).toEqual([])
    expect((await call('GET', '/rest/api/3/issue/SHOP-1')).body.key).toBe('DEMO-1')
  })

  it('keeps a project as it is, and out of the list', async () => {
    const keys = async (query = '') => (await call('GET', list + query)).body.values.map((p: { key: string }) => p.key)
    expect((await call('POST', ...examples.archiveProject)).status).toBe(204)
    expect(await keys()).toEqual(['LANG'])
    expect(await keys('?status=archived')).toEqual(['DEMO'])
    expect(await count()).toBe(0)
    expect((await call('GET', '/rest/api/3/project/DEMO')).body).toMatchObject({ archived: true, archivedBy: { displayName: 'Ada Bello' }, properties: { canRestore: true } })
    expect((await call('GET', issue)).body.properties.archive).toMatchObject({ project: true })
    const { permissions } = (await call('GET', '/rest/api/3/mypermissions?projectKey=DEMO')).body
    expect(Object.keys(permissions).filter((k) => permissions[k].havePermission && permissions[k].type === 'PROJECT')).toEqual(['BROWSE_PROJECTS'])
    for (const reply of [await call('PUT', '/rest/api/3/project/DEMO', { name: 'No' }), await call('PUT', issue, { fields: { summary: 'No' } }), await call('POST', ...examples.createComponent)]) expect(reply.status).toBe(409)
    expect((await call('PUT', ...examples.unarchiveIssues)).status).toBe(400)
    expect((await call('POST', '/rest/api/3/project/DEMO/restore')).body).not.toHaveProperty('archived')
    expect(await keys()).toEqual(['DEMO', 'LANG'])
  })
})

describe('moving issues', () => {
  it('gives no number twice', async () => {
    const make = async () => (await call('POST', '/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { id: '1' }, summary: 'New' } })).body.key
    const first = await make()
    await call('DELETE', '/rest/api/3/issue/' + first)
    expect(await make()).not.toBe(first)
  })
})
