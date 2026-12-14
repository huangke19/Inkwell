const DEFAULT_BASE = 'http://204.44.87.100:9090';

function setStatus(on, text) {
  document.getElementById('dot').className = on ? 'dot on' : 'dot';
  document.getElementById('status-text').textContent = text;
}

chrome.runtime.sendMessage({ type: 'inkwell-base' }, res => {
  const base = (res && res.base) || DEFAULT_BASE;
  document.getElementById('open-link').href = base;

  fetch(base + '/words', { cache: 'no-store' })
    .then(r => setStatus(r.ok, r.ok ? 'Inkwell 运行中' : `服务异常 (${r.status})`))
    .catch(() => setStatus(false, '未检测到 Inkwell 服务'));
});
