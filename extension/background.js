const DEFAULT_BASE = 'http://204.44.87.100:9090';

async function getBase() {
  try {
    const { inkwellBase } = await chrome.storage.local.get('inkwellBase');
    return (inkwellBase || DEFAULT_BASE).replace(/\/+$/, '');
  } catch {
    return DEFAULT_BASE;
  }
}

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.create({
    id: 'inkwell-add',
    title: '加入 Inkwell：「%s」',
    contexts: ['selection'],
  });
});

chrome.contextMenus.onClicked.addListener((info, tab) => {
  if (info.menuItemId !== 'inkwell-add') return;
  const text = (info.selectionText || '').trim();
  if (!text) return;

  chrome.tabs.sendMessage(tab.id, { type: 'inkwell-add', text });
});

async function saveWord(payload) {
  const base = await getBase();
  try {
    const res = await fetch(base + '/words', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const data = await res.json().catch(() => ({}));
    if (res.status === 201 || res.status === 409) {
      return { ok: true, id: data.id, base };
    }
    return { ok: false, status: res.status, error: data.error || '', base };
  } catch (e) {
    return { ok: false, error: String(e), base };
  }
}

// 所有网络请求都在这里发：扩展上下文不受页面 CORS / mixed-content 限制
chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg || !msg.type) return;

  if (msg.type === 'inkwell-save') {
    saveWord(msg.payload).then(sendResponse);
    return true; // async response
  }

  if (msg.type === 'inkwell-base') {
    getBase().then(base => sendResponse({ base }));
    return true;
  }
});
