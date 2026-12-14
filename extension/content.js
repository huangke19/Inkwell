(() => {
  let bubble = null;
  let hideTimer = null;
  let baseUrl = 'http://204.44.87.100:9090';

  // 从 background 拿实际服务地址（可在 chrome.storage.local.inkwellBase 覆盖）
  try {
    chrome.runtime.sendMessage({ type: 'inkwell-base' }, res => {
      if (res && res.base) baseUrl = res.base;
    });
  } catch {}

  function getSourceMeta() {
    const canonical = document.querySelector('link[rel="canonical"]')?.href?.trim();
    return {
      sourceUrl: canonical || window.location.href,
      sourceTitle: document.title?.trim() || window.location.hostname,
    };
  }

  function getContext() {
    // 尝试抓取 Twitter 推文正文作为上下文
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0) return '';

    // 从选中位置向上找推文容器
    let node = sel.getRangeAt(0).commonAncestorContainer;
    while (node && node !== document.body) {
      // Twitter 推文文本容器的 data-testid
      if (node.dataset && (
        node.dataset.testid === 'tweetText' ||
        node.dataset.testid === 'tweet'
      )) {
        return node.innerText || node.textContent || '';
      }
      node = node.parentElement;
    }
    // 兜底：取选中词前后各 100 个字符
    const range = sel.getRangeAt(0);
    const container = range.commonAncestorContainer.textContent || '';
    const start = Math.max(0, range.startOffset - 100);
    const end = Math.min(container.length, range.endOffset + 100);
    return container.slice(start, end).trim();
  }

  function createBubble() {
    if (bubble) return bubble;
    bubble = document.createElement('div');
    bubble.id = 'inkwell-bubble';
    document.body.appendChild(bubble);

    bubble.addEventListener('mousedown', e => e.stopPropagation());
    return bubble;
  }

  function escapeHTML(s) {
    return String(s).replace(/[&<>"']/g, c => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[c]));
  }

  function showBubble(text, x, y, isPhrase = false) {
    clearTimeout(hideTimer);
    const b = createBubble();
    b.className = '';
    const label = isPhrase ? '查询短语' : '查询';
    b.innerHTML = `<span class="inkwell-icon">✏️</span><span class="inkwell-msg">${label}：<strong>${escapeHTML(text)}</strong></span>`;
    b.style.left = x + 'px';
    b.style.top = (y - 44) + 'px';

    b.onclick = () => addWord(text);
  }

  // 归一化选中文本：压缩空白、去掉首尾引号与标点
  function normalizeSelection(raw) {
    let t = String(raw || '').replace(/\s+/g, ' ').trim();
    t = t.replace(/^["'“”‘’(\[{<]+/, '');
    t = t.replace(/["'“”‘’)\]}>.,;:!?]+$/, '');
    return t.trim();
  }

  const SINGLE_WORD = /^[a-zA-Z][a-zA-Z'’-]*[a-zA-Z]$|^[a-zA-Z]$/;

  // 短语：2~6 个纯英文词，长度 ≤ 60
  function isPhrase(t) {
    if (!t || t.length > 60) return false;
    const words = t.split(' ');
    if (words.length < 2 || words.length > 6) return false;
    return words.every(w => /^[a-zA-Z][a-zA-Z'’-]*$/.test(w));
  }

  function hideBubble() {
    if (bubble) {
      bubble.remove();
      bubble = null;
    }
  }

  function save(payload) {
    return new Promise(resolve => {
      try {
        chrome.runtime.sendMessage({ type: 'inkwell-save', payload }, res => {
          if (chrome.runtime.lastError || !res) {
            resolve({ ok: false, error: String(chrome.runtime.lastError?.message || 'no response') });
            return;
          }
          resolve(res);
        });
      } catch (e) {
        resolve({ ok: false, error: String(e) });
      }
    });
  }

  async function addWord(word) {
    const context = getContext();
    const sourceMeta = getSourceMeta();
    const b = createBubble();
    b.innerHTML = `<span class="inkwell-icon">⏳</span> 查询中…`;
    b.onclick = null;

    const res = await save({ word, context, ...sourceMeta });

    if (res.ok) {
      const base = res.base || baseUrl;
      b.className = 'success';
      b.innerHTML = `<span class="inkwell-icon">✓</span> 打开 Inkwell…`;
      window.open(`${base}/words/${res.id}`, '_blank');
      hideTimer = setTimeout(hideBubble, 800);
    } else if (res.status) {
      b.className = 'error';
      b.innerHTML = `<span class="inkwell-icon">✕</span> 添加失败 (${res.status})`;
      hideTimer = setTimeout(hideBubble, 2000);
    } else {
      b.className = 'error wrap';
      const reason = res.error ? `（${escapeHTML(res.error)}）` : '';
      b.innerHTML = `<span class="inkwell-icon">✕</span><span class="inkwell-msg">无法连接 Inkwell${reason}</span>`;
      hideTimer = setTimeout(hideBubble, 3500);
    }
  }

  let downX = 0;
  let downY = 0;

  document.addEventListener('mouseup', e => {
    // 点在气泡上不处理
    if (bubble && bubble.contains(e.target)) return;

    const sel = window.getSelection();
    const raw = sel ? sel.toString() : '';
    const text = normalizeSelection(raw);

    // 位移 > 4px 视为拖选（双击/单击位移接近 0）
    const isDrag = Math.hypot(e.clientX - downX, e.clientY - downY) > 4;

    if (SINGLE_WORD.test(text)) {
      // 单词：双击即弹，行为不变
      showBubble(text.toLowerCase(), e.pageX, e.pageY, false);
    } else if (isDrag && isPhrase(text)) {
      // 短语：拖选 2~6 个词
      showBubble(text.toLowerCase(), e.pageX, e.pageY, true);
    } else {
      hideBubble();
    }
  });

  document.addEventListener('mousedown', e => {
    downX = e.clientX;
    downY = e.clientY;
    if (bubble && !bubble.contains(e.target)) {
      hideBubble();
    }
  });

  document.addEventListener('keydown', e => {
    if (e.key === 'Escape') hideBubble();
  });

  // 右键菜单触发（来自 background.js）
  chrome.runtime.onMessage.addListener((msg) => {
    if (msg.type !== 'inkwell-add') return;
    showToast(msg.text);
    addWordToast(msg.text);
  });

  // Toast：右键场景无法定位气泡，改为右下角固定提示
  let toast = null;
  let toastTimer = null;

  function showToast(text) {
    clearTimeout(toastTimer);
    if (!toast) {
      toast = document.createElement('div');
      toast.id = 'inkwell-toast';
      document.body.appendChild(toast);
    }
    toast.className = '';
    toast.innerHTML = `<span>⏳</span> 添加中：<strong>${text}</strong>`;
  }

  function hideToast() {
    if (toast) { toast.remove(); toast = null; }
  }

  async function addWordToast(text) {
    const context = getContext();
    const sourceMeta = getSourceMeta();

    const res = await save({ word: text, context, ...sourceMeta });

    if (res.ok) {
      const base = res.base || baseUrl;
      toast.className = 'success';
      toast.innerHTML = `<span>✓</span> 打开 Inkwell…`;
      window.open(`${base}/words/${res.id}`, '_blank');
      toastTimer = setTimeout(hideToast, 800);
    } else if (res.status) {
      toast.className = 'error';
      toast.innerHTML = `<span>✕</span> 添加失败 (${res.status})`;
      toastTimer = setTimeout(hideToast, 2500);
    } else {
      toast.className = 'error';
      const reason = res.error ? `（${escapeHTML(res.error)}）` : '';
      toast.innerHTML = `<span>✕</span> 无法连接 Inkwell${reason}`;
      toastTimer = setTimeout(hideToast, 3500);
    }
  }
})();
