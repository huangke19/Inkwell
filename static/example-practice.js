/* 例句翻译自测：点例句 → 隐去英文 → 自己写 → 对照原文
 * 纯客户端，不写库、不调 AI。事件委托，HTMX 局部刷新后依然生效。
 */
(function () {
  'use strict';

  var STOP = {}; // 计分时忽略的高频虚词
  ('a an the of to in on at for and or but is are was were be been being it its this that these those ' +
   'i you he she they we me my your his her their as with by from not no do does did have has had ' +
   'so if then than there here what which who whom whose when where why how')
    .split(' ').forEach(function (w) { STOP[w] = 1; });

  // 极简词形归并：bonds→bond, researchers→researcher, developed→develop
  function stem(w) {
    if (w.length <= 3) return w;
    if (/ies$/.test(w)) return w.slice(0, -3) + 'y';
    if (/(ses|xes|ches|shes)$/.test(w)) return w.slice(0, -2);
    if (/s$/.test(w) && !/ss$/.test(w)) return w.slice(0, -1);
    if (/ing$/.test(w) && w.length > 5) return w.slice(0, -3);
    if (/ed$/.test(w) && w.length > 4) return w.slice(0, -2);
    return w;
  }

  function words(s) {
    return (s || '').toLowerCase().replace(/[^a-z0-9'\- ]/g, ' ').split(/\s+/)
      .filter(function (w) { return w && !STOP[w]; })
      .map(stem);
  }

  // 你的表达覆盖了原文多少实词
  function coverage(mine, original) {
    var m = {}; words(mine).forEach(function (w) { m[w] = 1; });
    var o = words(original);
    if (!o.length) return { pct: 0, hit: 0, total: 0 };
    var hit = 0;
    o.forEach(function (w) { if (m[w]) hit++; });
    return { pct: Math.round(hit / o.length * 100), hit: hit, total: o.length };
  }

  function make(tag, cls, text) {
    var el = document.createElement(tag);
    if (cls) el.className = cls;
    if (text != null) el.textContent = text;
    return el;
  }

  function enterPractice(en) {
    if (en.dataset.practicing === '1') return;
    en.dataset.practicing = '1';
    var original = en.textContent.trim();
    en.dataset.original = original;
    en.style.display = 'none';

    var box = make('div', 'ex-practice');
    var ta = make('textarea', 'ex-input');
    ta.rows = 2;
    ta.placeholder = '用英文表达这句中文的意思…';
    ta.setAttribute('spellcheck', 'true');

    var actions = make('div', 'ex-actions');
    var reveal = make('button', 'btn-primary btn-sm ex-reveal', '对照原文 ⌘↵');
    reveal.type = 'button';
    var cancel = make('button', 'btn-secondary btn-sm ex-cancel', '取消');
    cancel.type = 'button';
    actions.appendChild(reveal);
    actions.appendChild(cancel);

    box.appendChild(ta);
    box.appendChild(actions);
    en.parentNode.insertBefore(box, en.nextSibling);
    ta.focus();

    function close() {
      box.remove();
      en.style.display = '';
      delete en.dataset.practicing;
    }

    cancel.addEventListener('click', close);

    function showResult() {
      var mine = ta.value.trim();
      var cov = coverage(mine, original);
      var pct = cov.pct;
      var res = make('div', 'ex-result');

      var scoreEl = make('div', 'ex-score',
        '关键词覆盖 ' + pct + '%' + (cov.total ? '（' + cov.hit + '/' + cov.total + '）' : '') + (mine ? '' : '，你还没写'));
      scoreEl.title = '你的英文覆盖了原文多少实词（已忽略 the/a/of 这类虚词），仅供参考，不必逐字对应';
      res.appendChild(scoreEl);

      var yours = make('div', 'ex-row');
      yours.appendChild(make('span', 'ex-label', '你的表达'));
      yours.appendChild(make('span', 'ex-mine', mine || '（空）'));
      res.appendChild(yours);

      var orig = make('div', 'ex-row');
      orig.appendChild(make('span', 'ex-label', '原文'));
      orig.appendChild(make('span', 'ex-original', original));
      res.appendChild(orig);

      var again = make('button', 'btn-secondary btn-sm ex-again', '再练一次');
      again.type = 'button';
      again.addEventListener('click', function () {
        res.remove();
        ta.style.display = '';
        actions.style.display = '';
        ta.value = mine;
        ta.focus();
      });
      res.appendChild(again);

      box.appendChild(res);
      ta.style.display = 'none';
      actions.style.display = 'none';
    }

    reveal.addEventListener('click', showResult);
    ta.addEventListener('keydown', function (e) {
      if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
        e.preventDefault();
        showResult();
      }
      if (e.key === 'Escape') {
        e.preventDefault();
        close();
      }
    });
  }

  document.addEventListener('click', function (e) {
    var en = e.target.closest ? e.target.closest('.example-en') : null;
    if (!en) return;
    e.preventDefault();
    enterPractice(en);
  });

  // 让例句看起来可点
  function markClickable(root) {
    (root || document).querySelectorAll('.example-en').forEach(function (el) {
      if (!el.title) el.title = '点击练习翻译';
    });
  }
  markClickable();
  document.addEventListener('htmx:afterSwap', function (e) { markClickable(e.target); });
})();
