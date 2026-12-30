// Pictures, categories, recent projects, project types and the key and name
// checks (A16). The mock keeps uploads as they come: it can't decode pictures,
// so it only checks that they start as PNG, JPEG or GIF do.
import type { components } from '../src/api/schema'
import type { MockAvatar, MockCategory, MockProject, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { can, findProject, requireAccess } from './permissions.ts'
import { keyTaken } from './trash.ts'

type S = components['schemas']
type Operations = 'getAllSystemAvatars' | 'createIssueTypeAvatar' | 'getRecent' | 'getAllProjectTypes' | 'getAllAccessibleProjectTypes'
  | 'getProjectTypeByKey' | 'getAccessibleProjectTypeByKey' | 'updateProjectAvatar' | 'deleteProjectAvatar' | 'createProjectAvatar'
  | 'getAllProjectAvatars' | 'getAllProjectCategories' | 'createProjectCategory' | 'removeProjectCategory' | 'getProjectCategoryById'
  | 'updateProjectCategory' | 'validateProjectKey' | 'getValidProjectKey' | 'getValidProjectName' | 'getAvatars' | 'storeAvatar'
  | 'deleteAvatar' | 'getAvatarImageByType' | 'getAvatarImageByID' | 'getAvatarImageByOwner' | 'setOwnAvatar' | 'getPeoplesAvatars'

/** The fixed drawings by kind, as the server numbers them from 1. */
const drawings = ['task', 'bug', 'bookmark', 'star', 'flag', 'bolt', 'question', 'wrench', 'document', 'search', 'bulb', 'shield', 'subtask']
const drawingsOf = (kind: string) => kind === 'priority' ? [1, 2, 3, 4, 5, 6].map((n) => `priority${n}`) : drawings
const kinds = ['project', 'issuetype', 'priority', 'user']
export const firstUpload = 10000
const sizes: Record<string, number> = { xsmall: 16, small: 24, medium: 32, large: 48, xlarge: 128 }
const shown = ['xsmall', 'small', 'medium', 'large']
const recentLimit = 20

const originOf = (api: string) => api.replace(/\/rest\/api\/3$/, '')
/** Where a picture is shown, by its size in pixels, as the server says it. */
export const avatarLinks = (api: string, kind: string, id: number) => Object.fromEntries(shown.map((name) =>
  [`${sizes[name]}x${sizes[name]}`, `${originOf(api)}/rest/api/3/universal_avatar/view/type/${kind}/avatar/${id}?size=${name}`]))
/** Where an owner's picture is shown; the links stay right when it changes. */
export const ownerLinks = (api: string, kind: string, owner: string) => Object.fromEntries(shown.map((name) =>
  [`${sizes[name]}x${sizes[name]}`, `${originOf(api)}/rest/api/3/universal_avatar/view/type/${kind}/owner/${encodeURIComponent(owner)}?size=${name}`]))

export const categoryReply = (api: string, c: MockCategory): S['ProjectCategory'] => ({ self: `${api}/projectCategory/${c.id}`, id: c.id, name: c.name, description: c.description })

/** Whether id names a picture that the owner may show: a drawing of its kind or its own upload. */
export const mayShow = (state: State, kind: string, owner: string, id: number) =>
  id < firstUpload ? id >= 1 && id <= drawingsOf(kind).length : state.avatars.some((a) => a.id === id && a.kind === kind && a.owner === owner)

/** Records that the signed-in person opened a project in the web app. */
export function seen(state: State, project: string) {
  const list = [project, ...(state.recentProjects.get(state.me) ?? []).filter((p) => p !== project)].slice(0, recentLimit)
  state.recentProjects.set(state.me, list)
}

const software: S['ProjectType'] = { key: 'software', formattedKey: 'Software', descriptionI18nKey: 'jira.project.type.software.description', icon: '', color: '#0b5cad' }
const unknownKind = () => new ApiError(404, 'There are no avatars of this type.')
const adminsOnly = () => new ApiError(403, 'Only server administrators can add and delete these avatars.')
const missing = () => notFound('The avatar')

/** The owner that the path names, its key and the picture it shows. */
function ownerOf(state: State, kind: string, entity: string): { key: string; shows: number; set: (id: number) => void } {
  if (kind === 'project') {
    const p = findProject(state, entity)
    return { key: p.id, shows: p.avatarId ?? 1, set: (id) => { p.avatarId = id } }
  }
  if (kind === 'issuetype') {
    const t = state.types.find((x) => x.id === entity)
    if (!t) throw notFound('What the avatar belongs to')
    return { key: t.id, shows: t.icon, set: (id) => { t.icon = id } }
  }
  if (kind === 'priority') {
    const p = state.priorities.find((x) => x.id === entity)
    if (!p) throw notFound('What the avatar belongs to')
    return { key: p.id, shows: p.icon, set: (id) => { p.icon = id } }
  }
  if (kind === 'user' && state.users.some((u) => u.accountId === entity)) {
    return { key: entity, shows: state.userAvatars.get(entity) ?? 1, set: (id) => { state.userAvatars.set(entity, id) } }
  }
  throw notFound('What the avatar belongs to')
}

function list(state: State, api: string, kind: string, key: string, shows: number) {
  return {
    system: drawingsOf(kind).map((name, i) => ({ id: String(i + 1), isSystemAvatar: true, isSelected: i + 1 === shows, isDeletable: false, fileName: `${name}.svg`, urls: avatarLinks(api, kind, i + 1) })),
    custom: state.avatars.filter((a) => a.kind === kind && a.owner === key)
      .map((a) => ({ id: String(a.id), owner: key, isSystemAvatar: false, isSelected: a.id === shows, isDeletable: true, urls: avatarLinks(api, kind, a.id) })),
  }
}

/** Keeps an uploaded picture for an owner. */
function store(state: State, api: string, kind: string, key: string, files: { data: Uint8Array }[] | undefined): S['Avatar'] {
  const data = files?.[0]?.data ?? new Uint8Array()
  if (data.length > 2 << 20) throw new ApiError(413, 'Send a picture of at most 2 MB.')
  const start = (bytes: number[]) => bytes.every((b, i) => data[i] === b)
  const type = start([0x89, 0x50, 0x4e, 0x47]) ? 'image/png' : start([0xff, 0xd8, 0xff]) ? 'image/jpeg' : start([0x47, 0x49, 0x46, 0x38]) ? 'image/gif' : ''
  if (!type) throw new ApiError(400, 'Send a PNG, JPEG or GIF picture.')
  if (state.avatars.filter((a) => a.kind === kind && a.owner === key).length >= 20) throw new ApiError(400, 'There are 20 pictures already. Delete one first.')
  const id = state.nextAvatar++
  state.avatars.push({ id, kind, owner: key, type, data })
  return { id: String(id), owner: key, isSystemAvatar: false, isSelected: false, isDeletable: true, urls: avatarLinks(api, kind, id) }
}

/** Deletes an uploaded picture of an owner; an owner that showed it shows the first drawing again. */
function drop(state: State, kind: string, owner: ReturnType<typeof ownerOf>, idText: string) {
  const id = Number(idText)
  if (!Number.isInteger(id)) throw missing()
  if (id < firstUpload) throw new ApiError(400, 'The fixed avatars can’t be deleted.')
  const found = state.avatars.find((a) => a.id === id && a.kind === kind && a.owner === owner.key)
  if (!found) throw missing()
  state.avatars = state.avatars.filter((a) => a !== found)
  if (owner.shows === id) owner.set(1)
}

function picture(state: State, kind: string, id: number, query: URLSearchParams, visible: boolean): Response {
  const format = query.get('format')
  if (format && format !== 'png' && format !== 'svg') throw new ApiError(400, '', { format: 'Choose png or svg.' })
  const side = query.has('size') ? sizes[query.get('size')!] : 128
  if (!side) throw new ApiError(400, '', { size: 'Choose xsmall, small, medium, large or xlarge.' })
  const headers = { 'Content-Security-Policy': "default-src 'none'; frame-ancestors 'none'; sandbox", 'X-Content-Type-Options': 'nosniff' }
  if (id < firstUpload) {
    if (id < 1 || id > drawingsOf(kind).length) throw missing()
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${side}" height="${side}" viewBox="0 0 24 24"><rect width="24" height="24" rx="4" fill="#0b5cad"/></svg>`
    return new Response(svg, { headers: { ...headers, 'Content-Type': 'image/svg+xml' } })
  }
  const found = state.avatars.find((a) => a.id === id && a.kind === kind)
  if (!found || !visible) throw missing()
  return new Response(found.data as Uint8Array<ArrayBuffer>, { headers: { ...headers, 'Content-Type': 'image/png', 'Cache-Control': 'private, no-cache' } })
}

/** Whether the signed-in person sees the owner of an uploaded picture. */
function seesOwner(state: State, avatar: MockAvatar | undefined) {
  if (!avatar || !state.signedIn) return false
  try {
    ownerOf(state, avatar.kind, avatar.owner)
    return true
  } catch {
    return false
  }
}

function category(state: State, id: string) {
  const found = state.categories.find((c) => c.id === id)
  if (!found) throw notFound('The project category')
  return found
}

/** Checks what creating or changing a category sends, and trims the name. */
function categoryInput(state: State, body: { name?: unknown; description?: unknown }, create: boolean, except?: string) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can change project categories.')
  const errors: Record<string, string> = {}
  const name = typeof body.name === 'string' ? body.name.trim() : undefined
  if (name === undefined && create || name !== undefined && (!name || [...name].length > 255)) errors.name = 'Enter a name of up to 255 characters.'
  if (typeof body.description === 'string' && [...body.description].length > 1000) errors.description = 'Enter a description of up to 1000 characters.'
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  if (name && state.categories.some((c) => c.id !== except && c.name.toLowerCase() === name.toLowerCase())) throw new ApiError(409, 'Another project category has this name.')
  return { ...(name !== undefined && { name }), ...(typeof body.description === 'string' && { description: body.description }) }
}

/** Checks the category that a project names; null clears it. */
export function chooseCategory(state: State, project: MockProject, value: unknown) {
  if (value === undefined) return
  if (value === null) {
    delete project.categoryId
    return
  }
  if (!state.categories.some((c) => c.id === String(value))) throw new ApiError(400, '', { categoryId: 'Choose a project category that exists.' })
  project.categoryId = String(value)
}

const keyPattern = /^[A-Z][A-Z0-9]{1,9}$/
/** The start of a valid key made from text: ABC without letters. */
function keyBase(text: string) {
  let base = ''
  for (const c of text.toUpperCase()) if (/[A-Z]/.test(c) || /[0-9]/.test(c) && base) base += c
  if (!base) return 'ABC'
  if (base.length === 1) base += 'X'
  return base.slice(0, 10)
}
/** base, then base with 2, 3 and so on at its end, cut to fit in limit. */
function numbered(base: string, sep: string, limit: number, count: number) {
  const out = [base]
  for (let n = 2; out.length < count; n++) {
    const end = sep + n
    out.push([...base].slice(0, Math.min([...base].length, limit - end.length)).join('').trimEnd() + end)
  }
  return out
}

export const projectDetailHandlers: Pick<Handlers, Operations> = {
  getAllSystemAvatars: ({ view, params }) => {
    if (!kinds.includes(params.type!)) throw new ApiError(400, '', { type: 'Choose project, issuetype, priority or user.' })
    return { system: list({ avatars: [] } as unknown as State, view.api, params.type!, '', 0).system }
  },
  getAvatars: ({ state, view, params }) => {
    if (!kinds.includes(params.type!)) throw unknownKind()
    const owner = ownerOf(state, params.type!, params.entityId!)
    return list(state, view.api, params.type!, owner.key, owner.shows)
  },
  storeAvatar: ({ state, view, params, files }) => {
    if (!['project', 'issuetype', 'priority'].includes(params.type!)) throw unknownKind()
    const owner = ownerOf(state, params.type!, params.entityId!)
    if (!can(state, 'ADMINISTER')) throw adminsOnly()
    return store(state, view.api, params.type!, owner.key, files)
  },
  deleteAvatar: ({ state, params }) => {
    if (!['project', 'issuetype', 'priority'].includes(params.type!)) throw unknownKind()
    const owner = ownerOf(state, params.type!, params.owningObjectId!)
    if (!can(state, 'ADMINISTER')) throw adminsOnly()
    drop(state, params.type!, owner, params.id!)
    return undefined
  },
  createIssueTypeAvatar: ({ state, view, params, files }) => {
    const owner = ownerOf(state, 'issuetype', params.id!)
    if (!can(state, 'ADMINISTER')) throw adminsOnly()
    return store(state, view.api, 'issuetype', owner.key, files)
  },
  getAllProjectAvatars: ({ state, view, params }) => {
    const p = findProject(state, params.projectIdOrKey)
    return list(state, view.api, 'project', p.id, p.avatarId ?? 1)
  },
  createProjectAvatar: ({ state, view, params, files }) => {
    const p = findProject(state, params.projectIdOrKey)
    requireAccess(state, p.id)
    return store(state, view.api, 'project', p.id, files)
  },
  updateProjectAvatar: ({ state, params, body }) => {
    const p = findProject(state, params.projectIdOrKey)
    requireAccess(state, p.id)
    const id = Number(body.id)
    if (!Number.isInteger(id)) throw new ApiError(400, '', { id: 'Send the ID of an avatar.' })
    if (!mayShow(state, 'project', p.id, id)) throw missing()
    p.avatarId = id
    return undefined
  },
  deleteProjectAvatar: ({ state, params }) => {
    const p = findProject(state, params.projectIdOrKey)
    requireAccess(state, p.id)
    drop(state, 'project', ownerOf(state, 'project', p.id), params.id!)
    return undefined
  },
  getAvatarImageByType: ({ params, query }) => {
    if (!kinds.includes(params.type!)) throw unknownKind()
    return picture({ avatars: [] } as unknown as State, params.type!, 1, query, false)
  },
  getAvatarImageByID: ({ state, params, query }) => {
    if (!kinds.includes(params.type!)) throw unknownKind()
    const id = Number(params.id)
    if (!Number.isInteger(id)) throw missing()
    return picture(state, params.type!, id, query, seesOwner(state, state.avatars.find((a) => a.id === id && a.kind === params.type)))
  },
  getAvatarImageByOwner: ({ state, params, query }) => {
    if (!kinds.includes(params.type!)) throw unknownKind()
    let shows: number
    try {
      shows = ownerOf(state, params.type!, params.entityId!).shows
    } catch {
      throw missing()
    }
    return picture(state, params.type!, shows, query, true)
  },
  setOwnAvatar: ({ state, body }) => {
    const id = Number((body as { id?: unknown }).id)
    if (!Number.isInteger(id) || id < 1 || id > drawings.length) throw new ApiError(400, '', { id: `Choose a drawing from 1 to ${drawings.length}.` })
    state.userAvatars.set(state.me, id)
    return undefined
  },
  getPeoplesAvatars: ({ state, query }) => {
    const ids = query.getAll('accountId')
    if (ids.length < 1 || ids.length > 100) throw new ApiError(400, '', { accountId: 'Name 1 to 100 people.' })
    return ids.map((accountId) => ({ accountId, avatarId: state.userAvatars.get(accountId) ?? 1 })).filter((a) => a.avatarId !== 1)
  },

  getAllProjectCategories: ({ state, view }) => [...state.categories]
    .sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || Number(a.id) - Number(b.id))
    .map((c) => categoryReply(view.api, c)),
  getProjectCategoryById: ({ state, view, params }) => categoryReply(view.api, category(state, params.id!)),
  createProjectCategory: ({ state, view, body }) => {
    const input = categoryInput(state, body, true)
    const created = { id: String(state.nextCategory++), name: input.name!, description: input.description ?? '' }
    state.categories.push(created)
    return categoryReply(view.api, created)
  },
  updateProjectCategory: ({ state, view, params, body }) => {
    const found = category(state, params.id!)
    Object.assign(found, categoryInput(state, body, false, found.id))
    return categoryReply(view.api, found)
  },
  removeProjectCategory: ({ state, params }) => {
    if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can change project categories.')
    const found = category(state, params.id!)
    state.categories = state.categories.filter((c) => c !== found)
    for (const p of state.projects) if (p.categoryId === found.id) delete p.categoryId
    return undefined
  },

  getRecent: ({ state, view }) => (state.recentProjects.get(state.me) ?? [])
    .map((id) => state.projects.find((p) => p.id === id))
    .filter((p): p is MockProject => !!p && can(state, 'BROWSE_PROJECTS', p.id))
    .map(view.project),
  getAllProjectTypes: () => [software],
  getAllAccessibleProjectTypes: () => [software],
  getProjectTypeByKey: ({ params }) => {
    if (params.projectTypeKey !== 'software') throw notFound('The project type')
    return software
  },
  getAccessibleProjectTypeByKey: ({ params }) => {
    if (params.projectTypeKey !== 'software') throw notFound('The project type')
    return software
  },

  validateProjectKey: ({ state, query }) => {
    const key = query.get('key') ?? ''
    const errors: Record<string, string> = {}
    if (!keyPattern.test(key)) errors.projectKey = 'Use 2 to 10 capital letters or digits, starting with a letter.'
    else if (keyTaken(state, key)) errors.projectKey = 'Another project uses this key.'
    return { errorMessages: [], errors }
  },
  getValidProjectKey: ({ state, query }) => {
    const key = query.get('key') ?? ''
    const candidates = [...(keyPattern.test(key) ? [key] : []), ...numbered(keyBase(key), '', 10, 1000)]
    const free = candidates.find((k) => !keyTaken(state, k))
    if (!free) throw new ApiError(404, 'No free key could be made from this one.')
    return free
  },
  getValidProjectName: ({ state, query }) => {
    const name = [...(query.get('name') ?? '').trim()].slice(0, 80).join('').trim()
    if (!name) throw new ApiError(404, 'No name could be made from this text.')
    const used = new Set(state.projects.filter((p) => can(state, 'BROWSE_PROJECTS', p.id)).map((p) => p.name.toLowerCase()))
    const free = numbered(name, ' ', 80, 100).find((n) => !used.has(n.toLowerCase()))
    if (!free) throw new ApiError(404, 'No free name could be made from this text.')
    return free
  },
}
