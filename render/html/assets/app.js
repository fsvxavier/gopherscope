// app.js filters the findings by severity and orders them. The page is complete without it (RFC-0010 R2).
(function () {
  var list = document.getElementById("gs-list");
  var filter = document.getElementById("gs-filter");
  var order = document.getElementById("gs-sort");
  if (!list || !filter || !order) { return; }
  var cards = Array.prototype.slice.call(list.querySelectorAll("article[data-severity]"));
  filter.addEventListener("change", function () {
    cards.forEach(function (c) {
      c.hidden = filter.value !== "all" && c.getAttribute("data-severity") !== filter.value;
    });
  });
  order.addEventListener("change", function () {
    var bySeverity = order.value === "severity";
    cards.slice().sort(function (a, b) {
      return bySeverity
        ? Number(b.getAttribute("data-rank")) - Number(a.getAttribute("data-rank"))
        : Number(a.getAttribute("data-index")) - Number(b.getAttribute("data-index"));
    }).forEach(function (c) { list.appendChild(c); });
  });
})();
