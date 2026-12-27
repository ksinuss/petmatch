import {api,session} from './api.js';

// One conversation per authenticated account. Keep only the in-flight UI in
// memory. The server owns the transcript and its version (including zero).
let active;
export function conversationForAccount() {
  if (active?.token !== session.token) active = new Conversation(session.token);
  return active;
}

const validRevision = n => Number.isSafeInteger(n) && n >= 0;
const usable = turn => typeof turn?.text === 'string' && typeof turn.result?.answer === 'string';
const list = value => Array.isArray(value) ? value : [];
export const petsOf = result => list(result?.pets).filter(p => Number.isSafeInteger(p?.id) && p.id > 0);

class Conversation {
  constructor(token) {
    this.token = token;
    this.turns = [];
    this.saved = new Set();
    this.applied = new Set();
    this.draft = '';
    this.pending = '';
    this.busy = '';
    this.error = '';
    this.needsSync = false;
    this.writing = false;
    this.version = undefined;
    this.show = 5;
    this.scroll = null;
  }

  get current() { return this.token === session.token; }
  get latest() { return this.turns.at(-1)?.result; }

  syncCards(data) {
    if (this.version !== undefined || data.saved_ids) this.saved = new Set(list(data.saved_ids));
    if (this.version !== undefined || data.applied_ids) this.applied = new Set(list(data.applied_ids));
  }

  async load() {
    if (this.busy || !this.current) return;
    this.busy = 'load';
    this.error = '';
    this.notify?.('start');
    try {
      const data = await api.aiSession();
      if (!validRevision(data?.revision) || !Array.isArray(data.turns) && data.turns != null) {
        throw new Error('Не удалось прочитать историю диалога.');
      }
      if (!this.current) return;
      if (this.version !== data.revision) this.scroll = null;
      this.turns = list(data.turns).filter(usable);
      this.version = data.revision;
      this.syncCards(data);
      this.needsSync = false;
    } catch (error) {
      // Only a missing endpoint on previous deployments supports legacy chat.
      this.needsSync = error.status !== 404 || this.version !== undefined;
      if (this.needsSync) this.error = error.message;
    } finally {
      this.busy = '';
      if (this.current) this.notify?.('load');
    }
  }

  async fail(error) {
    this.busy = '';
    // A changed revision or an interrupted write may have reached the API.
    // Reconcile first. Never resend a message automatically.
    if ([0,409].includes(error.status) && this.version !== undefined) {
      const previous = this.version;
      await this.load();
      if (!this.needsSync && this.version !== previous) {
        if (error.status === 0 && this.turns.at(-1)?.text === this.draft) {
          this.draft = '';
          return;
        }
        this.error = 'Диалог обновился. Проверьте последние сообщения перед отправкой.';
        return;
      }
    }
    this.error = error.message || 'Не удалось сохранить сообщение. Попробуйте ещё раз.';
  }

  async ask(text, keepDraft = false) {
    text = text.trim();
    if (!text || this.busy || this.needsSync || !this.current) return;
    const draft = this.draft;
    this.busy = 'ask';
    this.error = this.draft = '';
    this.pending = text;
    this.notify?.('ask');
    const messages = this.version === undefined ? this.turns.slice(-5).flatMap(turn=>[
      {role:'user', content:turn.text},
      {role:'assistant', content:turn.result.answer, pet_ids:petsOf(turn.result).map(p=>p.id).slice(0,4)}
    ]) : [];
    messages.push({role:'user',content:text});
    try {
      const result = await api.aiChat(messages, this.version);
      if (!this.current) return;
      if (!usable({text,result}) || this.version !== undefined && !validRevision(result.revision)) {
        this.needsSync = true;
        throw new Error('Не удалось прочитать ответ. Обновите диалог.');
      }
      if (validRevision(result.revision)) this.version = result.revision;
      this.syncCards(result);
      this.turns.push({text,result});
      this.turns = this.turns.slice(-12);
      this.scroll = null;
      if (keepDraft) this.draft = draft;
    } catch (error) {
      this.pending = '';
      this.draft = keepDraft ? draft : text;
      await this.fail(error);
    } finally {
      this.busy = this.pending = '';
      if (this.current) this.notify?.('answer');
    }
  }

  async reset() {
    if (this.busy || this.needsSync || !this.current) return;
    this.busy = 'reset';
    this.error = '';
    this.notify?.('start');
    try {
      if (this.version !== undefined) {
        const data = await api.clearAiSession(this.version);
        if (!validRevision(data?.revision)) {
          this.needsSync = true;
          throw new Error('Проверьте, обновился ли диалог.');
        }
        this.version = data.revision;
      }
      this.turns = [];
      this.show = 5;
      this.draft = '';
      this.scroll = null;
    } catch (error) {
      await this.fail(error);
    } finally {
      this.busy = '';
      if (this.current) this.notify?.('reset');
    }
  }
}
