import { api } from '../api/client'
import type { Pictures } from '../ui/PictureChoice.vue'

/** The first ID of an uploaded picture; lower IDs are the fixed drawings. */
export const firstUpload = 10000

/** Where an uploaded picture of an issue type or priority is shown. It is drawn 20 pixels
 * high; 48 keeps it sharp on dense screens. */
export function uploadedPicture(kind: 'issuetype' | 'priority', id?: number) {
  return id !== undefined && id >= firstUpload ? `/rest/api/3/universal_avatar/view/type/${kind}/avatar/${id}?size=large` : undefined
}

const file = (file: File) => ({
  // The picture goes as it is, not in a form: the generated type knows nothing of files.
  body: file as never, bodySerializer: (b: unknown) => b as Blob, headers: { 'Content-Type': file.type || 'application/octet-stream' },
})

/** The pictures uploaded to a project. */
export function projectPictures(projectIdOrKey: string): Pictures {
  const path = { projectIdOrKey }
  return {
    list: () => api.GET('/rest/api/3/project/{projectIdOrKey}/avatars', { params: { path } }),
    send: (f) => api.POST('/rest/api/3/project/{projectIdOrKey}/avatar2', { params: { path }, ...file(f) }),
    remove: (id) => api.DELETE('/rest/api/3/project/{projectIdOrKey}/avatar/{id}', { params: { path: { ...path, id } } }),
  }
}

/** The pictures uploaded to an issue type or priority. */
export function ownPictures(type: 'issuetype' | 'priority', entityId: string): Pictures {
  return {
    list: () => api.GET('/rest/api/3/universal_avatar/type/{type}/owner/{entityId}', { params: { path: { type, entityId } } }),
    send: (f) => api.POST('/rest/api/3/universal_avatar/type/{type}/owner/{entityId}', { params: { path: { type, entityId }, query: { size: 0 } }, ...file(f) }),
    remove: (id) => api.DELETE('/rest/api/3/universal_avatar/type/{type}/owner/{owningObjectId}/avatar/{id}', { params: { path: { type, owningObjectId: entityId, id } } }),
  }
}
