(() => {
  const root = document.documentElement;
  const isDark = () => root.dataset.theme === 'dark';
  function syncTheme() {
    document.querySelector('.theme-toggle').setAttribute('aria-pressed', isDark());
  }
  syncTheme();
  document.addEventListener('htmx:historyRestore', syncTheme);

  // 前进、后退会替换整个页面内容，事件绑定在 document 上。
  document.addEventListener('click', event => {
    const button = event.target.closest('button');
    if (!button) return;
    if (button.matches('.theme-toggle')) {
      root.dataset.theme = isDark() ? 'light' : 'dark';
      syncTheme();
      try { localStorage.setItem('inkwell-theme', root.dataset.theme); } catch {}
    }
    if (button.id === 'add-word') document.getElementById('add-dialog').showModal();
    if (button.matches('[data-close]')) button.closest('dialog').close();
  });
  document.addEventListener('input', event => {
    if (event.target.id === 'quick-word') document.getElementById('quick-add-feedback').replaceChildren();
  });
  // 重复词等校验提示随 422 响应返回。
  document.addEventListener('htmx:beforeSwap', event => {
    if (event.detail.target.id === 'quick-add-feedback' && event.detail.xhr.status === 422) {
      event.detail.shouldSwap = true;
      event.detail.isError = false;
    }
  });

  document.addEventListener('keydown', event => {
    if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey ||
        event.isComposing || event.target.closest('input, textarea, select, [contenteditable]') ||
        document.querySelector('dialog[open]')) return;
    const search = document.getElementById('search');
    if (search) {
      event.preventDefault();
      search.focus();
      search.select();
    }
  });

  // 重新获取当前页，让服务器补齐空位、更新分页和所有词库计数。
  function refreshList() {
    htmx.ajax('GET', location.pathname + location.search, '#word-list');
  }
  document.addEventListener('starRemoved', () => {
    if (document.querySelector('#word-list[data-star-view]')) refreshList();
  });
  document.addEventListener('wordDeleted', () => {
    const back = document.querySelector('.back-link');
    if (back) location.assign(back.href);
    else refreshList();
  });

  let timer;
  function notify(message) {
    const notice = document.getElementById('notice');
    notice.textContent = message;
    clearTimeout(timer);
    timer = setTimeout(() => notice.replaceChildren(), 3600);
  }
  document.addEventListener('htmx:responseError', () => notify('操作失败，请稍后重试'));
  document.addEventListener('htmx:sendError', () => notify('无法连接到 Inkwell，请检查网络'));
  document.addEventListener('speechUnavailable', () => notify('无法播放，请检查浏览器的英语语音设置'));
})();
