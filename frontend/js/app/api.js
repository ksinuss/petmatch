// Клиент REST API. Все запросы идут на /api (его проксирует nginx на бэкенд),
// поэтому адрес сервера нигде не зашит и CORS не нужен.
const BASE = '/api';
const KEY = 'petmatch.session';

export const session = {
  read() {
    try { return JSON.parse(localStorage.getItem(KEY)) || null; } catch { return null; }
  },
  get token() { return this.read()?.token || null; },
  get user() { return this.read()?.user || null; },
  save(token, user) {
    try { localStorage.setItem(KEY, JSON.stringify({ token, user })); } catch { /* приватный режим */ }
    memory = { token, user };
  },
  clear() {
    try { localStorage.removeItem(KEY); } catch { /* ignore */ }
    memory = null;
  },
};
// Запасной вариант, если localStorage недоступен: сессия живёт до перезагрузки.
let memory = null;
const origRead = session.read.bind(session);
session.read = () => origRead() || memory;

export class ApiError extends Error {
  constructor(message, status = 0, code = 'unknown') {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export async function request(method, path, body) {
  const headers = {};
  let payload;
  if (body instanceof FormData) {
    payload = body;
  } else if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    payload = JSON.stringify(body);
  }
  if (session.token) headers.Authorization = `Bearer ${session.token}`;

  let res;
  try {
    res = await fetch(BASE + path, { method, headers, body: payload });
  } catch {
    throw new ApiError('Нет связи с сервером. Проверьте подключение и попробуйте ещё раз.', 0, 'network');
  }

  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { /* не JSON */ }

  if (!res.ok) {
    if (res.status === 401 && session.token && !path.startsWith('/auth/')) {
      session.clear();
      window.dispatchEvent(new Event('pm:logout'));
    }
    const fallback = res.status >= 500
      ? 'Сервер временно недоступен. Попробуйте через минуту.'
      : 'Не удалось выполнить запрос.';
    throw new ApiError(data?.error || fallback, res.status, data?.code);
  }
  return data;
}

// Фото из локального хранилища лежат на бэкенде (/uploads), демо-фото — в статике фронта.
export function photoUrl(url) {
  if (!url) return '';
  return url.startsWith('/uploads/') ? BASE + url : url;
}

export const api = {
  demo: (role, owner) => request('POST', '/auth/demo', {role, owner}),
  health: () => request('GET', '/health'),
  login: (email, password) => request('POST', '/auth/login', { email, password }),
  register: (data) => request('POST', '/auth/register', data),
  user: id => request('GET','/users/'+id),
  userPets: id => request('GET','/users/'+id+'/pets'),
  userPhotos: id => request('GET','/users/'+id+'/photos'),
  uploadGalleryPhoto: file=>{const fd=new FormData();fd.append('photo',file);return request('POST','/me/photos',fd);},
  removeGalleryPhoto: id=>request('DELETE','/me/photos/'+id),
  uploadAvatar: file => {const fd=new FormData();fd.append('photo',file);return request('POST','/me/avatar',fd);},
  me: () => request('GET', '/me'),
  updateMe: (data) => request('PUT', '/me', data),
  pet: id => request('GET', '/pets/'+id),
  profileDetails: () => request('GET','/me/details'),
  updateProfileDetails: data => request('PUT','/me/details',data),
  petMode: (id,mode) => request('PUT','/pets/'+id+'/mode',{adoption_mode:mode}),
  feed: async () => {
    const results=[],seen=new Set(),limit=100;
    for(let offset=0;;offset+=limit){
      const page=await request('GET','/pets/feed?limit='+limit+'&offset='+offset);
      if(!Array.isArray(page))throw new ApiError('Некорректный ответ каталога');
      for(const pet of page)if(!seen.has(pet.id)){seen.add(pet.id);results.push(pet);}
      if(page.length<limit)break;
    }
    return results;
  },
  myPets: () => request('GET', '/my-pets'),
  createPet: (data) => request('POST', '/pets', data),
  updatePet: (id,data) => request('PUT','/pets/'+id,data),
  uploadPhoto: (petId, file) => {
    const fd = new FormData();
    fd.append('photo', file);
    return request('POST', `/pets/${petId}/photos`, fd);
  },
  swipe: (petId, isLike) => request('POST', '/swipes', { pet_id: petId, is_like: isLike }),
  matches: () => request('GET', '/matches'),
  setPreferences: (data) => request('POST', '/preferences', data),
  // The server ranks only eligible pets, returning one card plus the option lists.
  recommendations: async (filters = {}, restore) => {
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(filters)) {
      if (key !== 'sort' && value) params.set(key, value);
    }
    if (restore) params.set('restore', restore);
    const page = await request('GET', '/recommendations/next' + (params.size ? '?' + params : ''));
    if (!Array.isArray(page?.items) || page.items.length > 1 ||
        !Number.isSafeInteger(page.total) || page.total < 0 ||
        Boolean(page.total) !== Boolean(page.items.length) ||
        page.items.some(pet => !Number.isSafeInteger(pet?.id) || pet.id < 1)) {
      throw new ApiError('Некорректный ответ рекомендаций');
    }
    return page;
  },
  favorites: () => request('GET', '/favorites'),
  savePet: id => request('PUT', '/favorites/' + id, {}),
  removeSavedPet: id => request('DELETE', '/favorites/' + id),
  feedEvent: (kind, pet_id, reason) => request('POST', '/recommendations/event', {kind, pet_id, reason}),
  aiSession: () => request('GET', '/ai/session'),
  clearAiSession: revision => request('DELETE', '/ai/session?revision='+revision),
  aiChat: (messages,revision) => request('POST','/ai/chat',{messages,revision}),
  adoptionRequests: () => request('GET', '/adoption-requests'),
  requestChat: id => request('POST', '/adoption-requests/'+id+'/chat'),
  createAdoptionRequest: (petId, note='') => request('POST', '/adoption-requests', { pet_id: petId, note }),
  updateRequestStatus: (id, status) => request('PUT', `/adoption-requests/${id}/status`, { status }),
  shelterAnalytics: () => request('GET', '/shelter/analytics'),
  messages: (matchId) => request('GET', `/matches/${matchId}/messages`),
  send: (matchId, text) => request('POST', '/messages', { match_id: matchId, text }),
};
