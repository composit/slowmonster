// Collapse long ticket notes to a 5-line preview; clicking toggles the full text.
(function () {
  function initNotes() {
    document.querySelectorAll(".ticket-notes").forEach(function (notes) {
      var pre = notes.querySelector("pre");
      var toggle = notes.querySelector(".notes-toggle");
      if (!pre || !toggle || notes.dataset.notesInit) return;
      notes.dataset.notesInit = "true";
      pre.classList.add("collapsed");
      if (pre.scrollHeight > pre.clientHeight) {
        notes.classList.add("expandable");
        toggle.hidden = false;
      } else {
        pre.classList.remove("collapsed");
      }
    });
  }

  document.addEventListener("click", function (event) {
    var notes = event.target.closest(".ticket-notes.expandable");
    if (!notes) return;
    var pre = notes.querySelector("pre");
    var toggle = notes.querySelector(".notes-toggle");
    var collapsed = pre.classList.toggle("collapsed");
    toggle.textContent = collapsed ? "Show more ▾" : "Show less ▴";
  });

  document.addEventListener("DOMContentLoaded", initNotes);
  document.body.addEventListener("htmx:afterSwap", initNotes);
})();
