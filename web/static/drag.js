// Initialize SortableJS on ticket lists for drag-and-drop reordering.
(function () {
  function initSortable() {
    document.querySelectorAll(".ticket-list, .priority-list").forEach(function (list) {
      if (list._sortable) return;
      list._sortable = new Sortable(list, {
        handle: ".drag-handle",
        animation: 150,
        ghostClass: "drag-ghost",
        onEnd: function () {
          var ids = Array.from(list.children).map(function (li) {
            return li.dataset.id;
          });
          var meta = document.querySelector('meta[name="csrf-token"]');
          var csrfToken = meta ? meta.getAttribute("content") : "";
          fetch("/tickets/reorder", {
            method: "POST",
            headers: {
              "Content-Type": "application/json",
              "X-CSRF-Token": csrfToken,
            },
            body: JSON.stringify({ ids: ids }),
          });
        },
      });
    });
  }

  document.addEventListener("DOMContentLoaded", initSortable);
  document.body.addEventListener("htmx:afterSwap", initSortable);
})();
