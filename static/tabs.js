(function () {
  "use strict";

  // Tab switching
  var tabs = document.querySelectorAll(".os-tab");
  var panels = document.querySelectorAll(".os-panel");
  tabs.forEach(function (tab) {
    tab.addEventListener("click", function () {
      var os = tab.getAttribute("data-os");
      tabs.forEach(function (t) {
        var active = t.getAttribute("data-os") === os;
        t.classList.toggle("is-active", active);
        t.setAttribute("aria-selected", active ? "true" : "false");
      });
      panels.forEach(function (p) {
        var active = p.getAttribute("data-os") === os;
        p.hidden = !active;
        p.classList.toggle("is-active", active);
      });
    });
  });

  // Auto-select tab for the user's platform on first load
  var ua = navigator.userAgent;
  var pref = null;
  if (/Win/i.test(ua)) pref = "windows";
  else if (/Mac/i.test(ua)) {
    // Apple Silicon reports "MacIntel" too, so there's no reliable sniff.
    // Favor Apple Silicon since it's dominant on new machines; Intel users
    // can click the Intel tab.
    pref = "darwin-arm64";
  } else if (/Linux/i.test(ua) || /X11/i.test(ua)) {
    pref = /aarch64|arm64/i.test(ua) ? "linux-arm64" : "linux-amd64";
  }
  if (pref) {
    var targetTab = document.querySelector('.os-tab[data-os="' + pref + '"]');
    if (targetTab) targetTab.click();
  }

  // Copy buttons on codeblocks
  document.querySelectorAll(".copy-btn").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var pre = btn.closest(".codeblock");
      var code = pre ? pre.querySelector("code") : null;
      var text = code ? code.textContent : "";
      if (!text) return;
      var done = function () {
        btn.classList.add("is-copied");
        var original = btn.textContent;
        btn.textContent = "copiado";
        setTimeout(function () {
          btn.classList.remove("is-copied");
          btn.textContent = original;
        }, 1500);
      };
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(done).catch(fallback);
      } else {
        fallback();
      }
      function fallback() {
        var range = document.createRange();
        range.selectNodeContents(code);
        var sel = window.getSelection();
        sel.removeAllRanges();
        sel.addRange(range);
        try {
          if (document.execCommand("copy")) done();
        } catch (_) {}
        sel.removeAllRanges();
      }
    });
  });
})();
