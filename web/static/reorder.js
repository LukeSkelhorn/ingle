(function () {
  document.querySelectorAll("ul[data-reorder]").forEach(function (list) {
    var status = document.createElement("p");
    status.className = "visually-hidden";
    status.setAttribute("role", "status");
    list.after(status);

    function items() {
      return Array.prototype.filter.call(list.children, function (li) { return li.dataset.id; });
    }
    function button(li, dir) { return li.querySelector('[data-move="' + dir + '"]'); }
    function order() { return items().map(function (li) { return li.dataset.id; }).join(","); }

    function save(li) {
      var all = items();
      all.forEach(function (x, i) {
        button(x, "up").disabled = i === 0;
        button(x, "down").disabled = i === all.length - 1;
      });
      status.textContent = li.dataset.name + " moved to " + (all.indexOf(li) + 1) + " of " + all.length + ".";
      var body = new URLSearchParams();
      if (list.dataset.back) body.append("back", list.dataset.back);
      all.forEach(function (x) { body.append("id", x.dataset.id); });
      fetch(list.dataset.reorder, { method: "POST", body: body, credentials: "same-origin" })
        .then(function (res) { if (!res.ok) post(body); }, function () { post(body); });
    }

    // Let the server's page say why, such as changes being turned off.
    function post(body) {
      var f = document.createElement("form");
      f.method = "post";
      f.action = list.dataset.reorder;
      body.forEach(function (v, k) {
        var i = document.createElement("input");
        i.type = "hidden";
        i.name = k;
        i.value = v;
        f.appendChild(i);
      });
      document.body.appendChild(f);
      f.submit();
    }

    list.addEventListener("submit", function (e) {
      var b = e.submitter, li = e.target.closest("li");
      if (!b || !b.dataset.move || !li) return;
      e.preventDefault();
      var all = items(), i = all.indexOf(li), dir = b.dataset.move;
      if (dir === "up" && i > 0) list.insertBefore(li, all[i - 1]);
      else if (dir === "down" && i < all.length - 1) list.insertBefore(li, all[i + 1].nextSibling);
      else return;
      save(li);
      var again = button(li, dir);
      (again.disabled ? button(li, dir === "up" ? "down" : "up") : again).focus();
    });

    items().forEach(function (li) {
      var h = li.querySelector(".order__handle");
      if (h) h.hidden = false;
    });

    var drag = null;

    // Moving the row's node drops pointer capture, so the drag listens on the document instead.
    list.addEventListener("pointerdown", function (e) {
      var h = e.target.closest(".order__handle");
      if (!h || e.button !== 0 || drag) return;
      e.preventDefault();
      drag = { li: h.closest("li"), id: e.pointerId, before: order() };
      drag.li.classList.add("is-dragging");
      document.addEventListener("pointermove", move);
      document.addEventListener("pointerup", end);
      document.addEventListener("pointercancel", end);
    });

    function move(e) {
      if (!drag || e.pointerId !== drag.id) return;
      e.preventDefault();
      var over = document.elementFromPoint(e.clientX, e.clientY);
      var to = over && over.closest("li");
      if (!to || to === drag.li || to.parentNode !== list || !to.dataset.id) return;
      var r = to.getBoundingClientRect();
      list.insertBefore(drag.li, e.clientY < r.top + r.height / 2 ? to : to.nextSibling);
    }

    function end(e) {
      if (!drag || e.pointerId !== drag.id) return;
      document.removeEventListener("pointermove", move);
      document.removeEventListener("pointerup", end);
      document.removeEventListener("pointercancel", end);
      var d = drag;
      drag = null;
      d.li.classList.remove("is-dragging");
      if (order() !== d.before) save(d.li);
    }
  });
})();
