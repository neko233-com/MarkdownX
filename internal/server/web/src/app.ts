type Doc = { path: string; base: string; content: string };
type ApiError = Error & { status?: number; data?: any };

const state: {
  docs: { path: string }[];
  path: string;
  base: string;
  dirty: boolean;
  timer: number;
  events: EventSource | null;
} = { docs: [], path: '', base: '', dirty: false, timer: 0, events: null };

function $<T extends HTMLElement = HTMLElement>(id: string): T {
  return document.getElementById(id) as T;
}
const setStatus = (s: string): void => { $('status').textContent = s; };

async function api(path: string, opts: RequestInit = {}): Promise<any> {
  const res = await fetch(path, { credentials: 'same-origin', ...opts });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || res.statusText) as ApiError;
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

async function loadDocs(): Promise<void> {
  const { docs } = await api('/api/docs');
  state.docs = docs;
  const ul = $<HTMLUListElement>('docs');
  ul.innerHTML = '';
  if (!docs.length) {
    ul.innerHTML = '<li class="empty">这个工作区还没有 .md 文档</li>';
    return;
  }
  for (const d of docs) {
    const li = document.createElement('li');
    li.textContent = d.path;
    li.title = d.path;
    if (d.path === state.path) li.classList.add('active');
    li.onclick = () => openDoc(d.path);
    ul.appendChild(li);
  }
}

async function openDoc(path: string): Promise<void> {
  if (state.dirty && !confirm('有未保存的修改，仍要切换吗？')) return;
  const doc: Doc = await api('/api/doc?path=' + encodeURIComponent(path));
  state.path = doc.path;
  state.base = doc.base;
  state.dirty = false;
  $('name').textContent = doc.path;
  $<HTMLTextAreaElement>('editor').value = doc.content;
  $<HTMLButtonElement>('save').disabled = false;
  $<HTMLButtonElement>('reload').disabled = false;
  $('conflict').classList.remove('show');
  setStatus('已载入 ' + doc.path);
  loadDocs();
  loadHistory();
}

async function save(force: boolean): Promise<void> {
  if (!state.path) return;
  try {
    const doc: Doc = await api('/api/doc', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: state.path, content: $<HTMLTextAreaElement>('editor').value, base: force ? '' : state.base }),
    });
    state.base = doc.base;
    state.dirty = false;
    $('conflict').classList.remove('show');
    setStatus('已保存 · ' + new Date().toLocaleTimeString());
    loadHistory();
  } catch (e) {
    if (e.status === 409) {
      $('conflict').classList.add('show');
      setStatus('保存冲突：服务器上的版本更新');
    } else {
      setStatus('保存失败：' + e.message);
    }
  }
}

async function loadHistory(): Promise<void> {
  const ul = $<HTMLUListElement>('history');
  ul.innerHTML = '';
  if (!state.path) return;
  try {
    const { commits } = await api('/api/history?path=' + encodeURIComponent(state.path));
    if (!commits || !commits.length) { ul.innerHTML = '<li class="empty">还没有提交</li>'; return; }
    for (const c of commits) {
      const li = document.createElement('li');
      li.textContent = new Date(c.time).toLocaleString() + ' · ' + c.subject;
      li.title = c.hash;
      li.onclick = () => showDiff(c.hash);
      ul.appendChild(li);
    }
  } catch (e) {
    ul.innerHTML = '<li class="empty">历史不可用：' + e.message + '</li>';
  }
}

async function showDiff(hash: string): Promise<void> {
  const { diff } = await api('/api/diff?path=' + encodeURIComponent(state.path) + '&commit=' + hash);
  const pre = $('diff');
  pre.innerHTML = '';
  for (const line of diff.split('\n')) {
    const span = document.createElement('span');
    span.textContent = line + '\n';
    if (line.startsWith('+') && !line.startsWith('+++')) span.className = 'add';
    if (line.startsWith('-') && !line.startsWith('---')) span.className = 'del';
    pre.appendChild(span);
  }
  pre.classList.add('show');
  const btn = document.createElement('button');
  btn.textContent = '恢复到这一版';
  btn.onclick = async () => {
    const doc: Doc = await api('/api/restore', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: state.path, commit: hash }),
    });
    state.base = doc.base;
    $<HTMLTextAreaElement>('editor').value = doc.content;
    state.dirty = false;
    setStatus('已恢复');
    loadHistory();
  };
  $<HTMLUListElement>('history').prepend(btn);
}

function subscribe(): void {
  if (state.events) state.events.close();
  const es = new EventSource('/api/events');
  state.events = es;
  es.addEventListener('change', (ev) => {
    let data: any = {};
    try { data = JSON.parse((ev as MessageEvent).data); } catch {}
    if (!data.path) return;
    if (data.path === state.path) {
      if (data.base === state.base) return;
      if (state.dirty) {
        $('conflict').classList.add('show');
        setStatus('其他人保存了这个文档');
      } else {
        $<HTMLTextAreaElement>('editor').value = data.content || '';
        state.base = data.base;
        setStatus('已同步其他人的修改 · ' + new Date().toLocaleTimeString());
      }
    }
    loadDocs();
  });
  es.onerror = () => setStatus('实时连接已断开，正在重试…');
}

$<HTMLTextAreaElement>('editor').addEventListener('input', () => {
  state.dirty = true;
  clearTimeout(state.timer);
  state.timer = setTimeout(() => { if (state.dirty) save(false); }, 1500);
});
$<HTMLTextAreaElement>('editor').addEventListener('keydown', (ev) => {
  if ((ev.metaKey || ev.ctrlKey) && ev.key === 's') { ev.preventDefault(); save(false); }
});
$<HTMLButtonElement>('save').onclick = () => save(false);
$<HTMLButtonElement>('reload').onclick = () => openDoc(state.path);
$<HTMLButtonElement>('take').onclick = () => openDoc(state.path);
$<HTMLButtonElement>('overwrite').onclick = () => save(true);

loadDocs().catch((e) => setStatus('载入失败：' + e.message));
subscribe();
