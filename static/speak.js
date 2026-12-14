/* 单词发音：显式挑选高质量英语语音。
 * 背景：macOS 系统默认语音是中文（婷婷），且 en-US 列表里排在最前面的是
 * Albert / Bad News / Bells / Cellos 这类预览音与玩具音。
 * 如果只设 u.lang 不设 u.voice，Chrome 很容易挑到这些声音，听起来非常别扭。
 */
(function () {
  'use strict';

  var synth = window.speechSynthesis;
  var sequence = 0;
  var activeButton;
  function finish(failed) {
    if (activeButton) activeButton.classList.remove('playing');
    activeButton = null;
    if (failed) document.dispatchEvent(new Event('speechUnavailable'));
  }
  if (!synth) {
    document.addEventListener('click', function (e) {
      if (e.target.closest('.btn-speak')) finish(true);
    });
    return;
  }

  // 优先顺序：在线高质量 > 系统里最自然的本地语音
  var PREFERRED = [
    'Google US English',
    'Google UK English Female',
    'Samantha',
    'Alex',
    'Daniel',
    'Karen',
    'Moira',
    'Tessa'
  ];

  // macOS 的预览/玩具音，绝不能用来读单词
  var NOVELTY = /Bad News|Good News|Bells|Boing|Bubbles|Cellos|Jester|Organ|Superstar|Trinoids|Whisper|Wobble|Zarvox|Bahh|Albert|Fred|Junior|Ralph|Kathy|Grandma|Grandpa|Rocko|Sandy|Shelley|Reed|Eddy|Flo|Novelty/i;

  var voices = [];

  function load() {
    var v = synth.getVoices();
    if (v && v.length) voices = v;
    return voices.length;
  }

  function isEnglish(v) {
    return /^en([-_]|$)/i.test(v.lang || '');
  }

  function pickVoice() {
    if (!voices.length) load();
    var en = voices.filter(isEnglish);
    if (!en.length) return null;

    for (var i = 0; i < PREFERRED.length; i++) {
      for (var j = 0; j < en.length; j++) {
        if (en[j].name === PREFERRED[i]) return en[j];
      }
    }
    // 在线（非 localService）语音通常比本地压缩音质更自然
    for (var k = 0; k < en.length; k++) {
      if (!en[k].localService && !NOVELTY.test(en[k].name)) return en[k];
    }
    for (var m = 0; m < en.length; m++) {
      if (/^en[-_]US/i.test(en[m].lang) && !NOVELTY.test(en[m].name)) return en[m];
    }
    for (var n = 0; n < en.length; n++) {
      if (!NOVELTY.test(en[n].name)) return en[n];
    }
    return en[0];
  }

  // 本地语音兜底（联网语音被墙/加载失败时用）
  function pickLocalVoice() {
    var en = voices.filter(isEnglish);
    var prefer = ['Samantha', 'Alex', 'Daniel', 'Karen', 'Moira'];
    for (var i = 0; i < prefer.length; i++) {
      for (var j = 0; j < en.length; j++) {
        if (en[j].name === prefer[i]) return en[j];
      }
    }
    for (var k = 0; k < en.length; k++) {
      if (en[k].localService && !NOVELTY.test(en[k].name)) return en[k];
    }
    return null;
  }

  function utterWith(text, voice, allowFallback, id) {
    var u = new SpeechSynthesisUtterance(text);
    if (voice) {
      u.voice = voice;
      u.lang = voice.lang;
    } else {
      u.lang = 'en-US';
    }
    u.rate = 0.9;   // 单词朗读，略慢一点更清楚
    u.pitch = 1;
    u.volume = 1;

    var started = false;
    u.onstart = function () { started = true; };

    var retried = false;
    var retry = function () {
      if (id !== sequence || started || retried) return;
      retried = true;
      var local = pickLocalVoice();
      if (allowFallback && local && local !== voice) {
        synth.cancel();
        utterWith(text, local, false, id);
      } else {
        finish(true);
      }
    };
    u.onend = function () { if (id === sequence && !retried) finish(false); };
    u.onerror = function () {
      if (id !== sequence || retried) return;
      if (started) finish(true);
      else setTimeout(retry, 50);
    };
    synth.speak(u);
    setTimeout(retry, allowFallback ? 1200 : 4000);   // 联网语音无响应就直接换本地
  }

  function speak(text, button) {
    if (!text) return;
    var id = ++sequence;
    synth.cancel();
    finish(false);
    activeButton = button;
    if (button) button.classList.add('playing');
    // 等待异步语音列表。连续点击时，旧请求不能打断最新的发音。
    function start(tries) {
      if (id !== sequence) return;
      if (!load() && tries < 15) {
        setTimeout(function () { start(tries + 1); }, 100);
        return;
      }
      utterWith(text, pickVoice(), true, id);
    }
    start(0);
  }

  if (synth.addEventListener) {
    synth.addEventListener('voiceschanged', load);
  } else {
    synth.onvoiceschanged = load;
  }
  load();

  window.Speak = { speak: speak, pickVoice: pickVoice, voices: function () { return voices; } };

  // 事件委托：按钮上用 data-word 传词，避免内联 onclick 被撇号（如 o'clock）截断
  document.addEventListener('click', function (e) {
    var btn = e.target.closest ? e.target.closest('.btn-speak') : null;
    if (!btn) return;
    e.preventDefault();
    var text = btn.getAttribute('data-word') || btn.textContent.trim();
    speak(text, btn);
  });
})();
