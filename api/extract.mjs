// Writes openapi.json: the operations listed in operations.json, taken from
// Atlassian's two public, Apache-2.0 API descriptions. Descriptions, summaries
// and examples are left out, so none of Atlassian's text ends up in Gidora.
// Usage: node extract.mjs <platform.json> <software.json>
// CONTRIBUTING.md, "Changing the API contract", says where to get them.
import { readFileSync, writeFileSync } from 'node:fs'
import { STATUS_CODES } from 'node:http'

const here = (name) => new URL(name, import.meta.url)
const read = (file) => JSON.parse(readFileSync(file, 'utf8'))
const [platformFile, softwareFile] = process.argv.slice(2)
if (!softwareFile) throw new Error('usage: node extract.mjs <platform.json> <software.json>')

const wanted = read(here('operations.json'))
const overlay = read(here('overlay.json'))
const sources = {
  platform: { doc: read(platformFile), url: 'https://developer.atlassian.com/cloud/jira/platform/swagger-v3.v3.json' },
  software: { doc: read(softwareFile), url: 'https://developer.atlassian.com/cloud/jira/software/swagger.v3.json' },
}
for (const [name, { doc }] of Object.entries(sources)) {
  if (doc.info.license?.name !== 'Apache 2.0') throw new Error(`${name}: the licence is no longer Apache 2.0. Ask the maintainer.`)
}

// Objects whose keys are names chosen by the API. Their keys are never
// keywords, so a property called "description" stays.
const nameMaps = new Set(['properties', 'schemas', 'responses', 'content', 'headers', 'patternProperties'])
const prose = new Set(['description', 'summary', 'example', 'examples', 'title', 'externalDocs', 'xml', 'tags', 'security', 'deprecated'])

function strip(node, isNameMap = false) {
  if (Array.isArray(node)) return node.map((n) => strip(n))
  if (node === null || typeof node !== 'object') return node
  const out = {}
  for (const [key, value] of Object.entries(node)) {
    if (!isNameMap && (prose.has(key) || key.startsWith('x-'))) continue
    out[key] = strip(value, !isNameMap && nameMaps.has(key))
  }
  return out
}

const same = (a, b) => JSON.stringify(strip(a)) === JSON.stringify(strip(b))
const platformSchemas = sources.platform.doc.components.schemas
const softwareSchemas = sources.software.doc.components.schemas
// Both descriptions use some names for different things.
const rename = new Map(
  Object.keys(softwareSchemas)
    .filter((n) => platformSchemas[n] && !same(platformSchemas[n], softwareSchemas[n]))
    .map((n) => [n, `Software${n}`]),
)
const refPrefix = '#/components/schemas/'
function renameRefs(node) {
  if (Array.isArray(node)) return node.map(renameRefs)
  if (node === null || typeof node !== 'object') return node
  return Object.fromEntries(
    Object.entries(node).map(([k, v]) => {
      if (k !== '$ref' || typeof v !== 'string') return [k, renameRefs(v)]
      const name = v.slice(refPrefix.length)
      return [k, refPrefix + (rename.get(name) ?? name)]
    }),
  )
}

const schemas = { ...strip(platformSchemas, true) }
for (const [name, schema] of Object.entries(softwareSchemas)) schemas[rename.get(name) ?? name] = renameRefs(strip(schema))
for (const [name, schema] of Object.entries(overlay.schemas)) {
  if (schemas[name]) throw new Error(`overlay schema ${name} already exists upstream`)
  schemas[name] = schema
}
// The published member list is named members. Explicit null clears a choice.
schemas.SecuritySchemeMembersRequest.required = ['members']
schemas.AssociateSecuritySchemeWithProjectDetails.properties.schemeId.nullable = true
schemas.DefaultLevelValue.properties.defaultLevelId.nullable = true
schemas.OldToNewSecurityLevelMappingsBean.properties.newLevelId.nullable = true
// The lists of required properties name two that don't exist, and a value is a list or a document.
schemas.IssueBulkMovePayload.required = ['targetToSourcesMapping']
schemas.targetToSourcesMapping.required = ['issueIdsOrKeys']
schemas.MovedFieldValue = { type: 'object', required: ['value'], properties: { retain: { type: 'boolean', default: true, nullable: true }, type: { type: 'string', enum: ['adf', 'raw'] }, value: {} } }
schemas.targetMandatoryFields.properties.fields.additionalProperties = { $ref: refPrefix + 'MovedFieldValue' }
// The description has sentences in place of the column and row keys.
const position = schemas.DashboardGadgetPosition
position.properties = { column: { type: 'integer', format: 'int32' }, row: { type: 'integer', format: 'int32' } }
position.required = ['column', 'row']
Object.assign(schemas.SecurityScheme.properties, overlay.securitySchemeProperties)
Object.assign(schemas.NotificationScheme.properties, overlay.notificationSchemeProperties)
for (const name of overlay.issueFieldsIn) schemas[name].properties.fields = { $ref: `${refPrefix}IssueFields` }

const paths = {}
const ids = new Set()
for (const [source, items] of Object.entries(wanted)) {
  const { doc, url } = sources[source]
  const byId = new Map()
  for (const [path, methods] of Object.entries(doc.paths)) {
    for (const [method, op] of Object.entries(methods)) if (op.operationId) byId.set(op.operationId, { path, method, op, shared: methods.parameters })
  }
  for (const [item, operationIds] of Object.entries(items)) {
    for (const id of operationIds) {
      const found = byId.get(id)
      if (!found) throw new Error(`${source}: no operation ${id}`)
      // A22 keeps the published audit wire format for existing clients.
      if (found.op.deprecated && id !== 'getAuditRecords') throw new Error(`${source}: ${id} is deprecated`)
      // The Agile board API already uses getConfiguration.
      const operationId = source === 'platform' && id === 'getConfiguration' ? 'getServerConfiguration' : id
      if (ids.has(operationId)) throw new Error(`${id} is listed twice`)
      ids.add(operationId)
      const op = renameRefsIf(source, strip(found.op))
      op.operationId = operationId
      // A18 and A23 switch in one transaction without a background task.
      if (['switchWorkflowSchemeForProject', 'associateSchemesToProjects', 'removeLevel'].includes(id)) {
        delete op.responses['303']
        op.responses['204'] = {}
      }
      const scopes = found.op['x-atlassian-oauth2-scopes']?.find((s) => s.state === 'Current')?.scopes
      if (scopes?.length) op['x-oauth-scopes'] = scopes
      if (id === 'getAuditRecords') {
        for (const name of ['actor', 'category']) op.parameters.push({ in: 'query', name, schema: { type: 'string' } })
        op.responses['400'] = {}
      }
      if (found.shared) op.parameters = [...strip(found.shared), ...(op.parameters ?? [])]
      for (const [status, response] of Object.entries(op.responses)) response.description = STATUS_CODES[status] ?? 'Any other status'
      ;(paths[found.path] ??= {})[found.method] = { ...op, 'x-source': `${url} (${id})`, 'x-gidora-item': item }
    }
  }
}
// Operations of our own, for what the published API doesn't cover.
for (const [path, methods] of Object.entries(overlay.paths)) {
  if (!path.startsWith('/rest/gidora/')) throw new Error(`${path}: our own operations go under /rest/gidora/`)
  for (const op of Object.values(methods)) {
    if (ids.has(op.operationId)) throw new Error(`${op.operationId} is listed twice`)
    ids.add(op.operationId)
    for (const [status, response] of Object.entries(op.responses)) response.description = STATUS_CODES[status]
  }
  paths[path] = methods
}
function renameRefsIf(source, op) {
  return source === 'software' ? renameRefs(op) : op
}

// Like shared filters, dashboards have a limited administrator search.
paths['/rest/api/3/dashboard/search'].get.parameters.push({ in: 'query', name: 'overrideSharePermissions', schema: { type: 'boolean' } })

// A25 fills the missing project responses and the empty report items.
const board = '/rest/agile/1.0/board/{boardId}'
for (const suffix of ['/project', '/project/full']) {
  paths[board + suffix].get.responses['200'].content = { 'application/json': { schema: { $ref: refPrefix + 'PageBeanProject' } } }
}
const reports = paths[board + '/reports'].get.responses['200'].content['application/json'].schema.properties.reports
reports.items.properties = { key: { type: 'string' }, url: { type: 'string' } }
paths[board + '/features'].put.responses['400'] = { description: STATUS_CODES[400] }
for (const methods of Object.values(paths)) {
  const op = methods.get
  if (['getIssuesForBoardJSIS', 'getIssuesForBacklogJSIS', 'getColumnIssues', 'getIssuesForSprintJSIS', 'getBoardIssuesForSprintJSIS', 'getApproximateIssueCountForBoard', 'getApproximateIssueCountForBacklog'].includes(op?.operationId)) {
    op.parameters.push({ in: 'query', name: 'quickFilterId', schema: { type: 'array', items: { type: 'integer', format: 'int64' } } })
    if (op.operationId === 'getIssuesForSprintJSIS') op.parameters.push({ in: 'query', name: 'boardId', schema: { type: 'integer', format: 'int64' } })
  }
}

// Keep only the schemas that the chosen operations reach.
const kept = {}
function keep(node) {
  if (Array.isArray(node)) node.forEach(keep)
  else if (node && typeof node === 'object') {
    for (const [k, v] of Object.entries(node)) {
      if (k === '$ref' && typeof v === 'string') {
        const name = v.slice(refPrefix.length)
        if (!schemas[name]) throw new Error(`unknown schema ${v}`)
        if (!kept[name]) keep((kept[name] = schemas[name]))
      } else keep(v)
    }
  }
}
keep(paths)

const sorted = (o) => Object.fromEntries(Object.entries(o).sort(([a], [b]) => (a < b ? -1 : 1)))
const contract = {
  openapi: '3.0.3',
  info: {
    title: 'Gidora API contract',
    version: '0.1.0',
    description: 'The operations Gidora plans for 0.1.0. Written by api/extract.mjs; do not edit. See NOTICE for its sources.',
    license: { name: 'Apache 2.0', url: 'http://www.apache.org/licenses/LICENSE-2.0.html' },
  },
  servers: [{ url: '/' }],
  security: [{ basicAuth: [] }],
  paths: sorted(paths),
  components: { securitySchemes: { basicAuth: { type: 'http', scheme: 'basic' } }, schemas: sorted(kept) },
}
writeFileSync(here('openapi.json'), JSON.stringify(contract, null, 2) + '\n')
console.log(`${ids.size} operations, ${Object.keys(kept).length} schemas, ${[...rename.values()].filter((n) => kept[n]).length} renamed`)
