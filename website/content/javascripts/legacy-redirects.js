/* Client-side redirect map for legacy single-page homepage hash fragments. */
(function () {
  var hash = window.location.hash;
  if (!hash) {
    return;
  }

  /* Only apply legacy fragment redirects when landing on the site root. */
  var path = window.location.pathname;
  var isRoot =
    path === "/" ||
    path === "/index.html" ||
    path === "/daemonitor" ||
    path === "/daemonitor/" ||
    path === "/daemonitor/index.html";

  if (!isRoot) {
    return;
  }

  var routes = {
    "#download": "getting-started/installation/",
    "#cli": "reference/cli-commands/",
    "#gradle-plugin": "integrations/gradle-plugin/",
    "#mcp": "integrations/mcp/",
    "#privacy": "reference/storage-retention-privacy/",
    "#features": "guides/desktop/",
    "#surfaces": "reference/interface-capabilities/",
    "#live-monitor": "guides/desktop/live-monitor/",
    "#visual": "guides/desktop/visual-timelines/",
    "#build-history": "guides/desktop/build-history/",
  };

  var target = routes[hash.toLowerCase()];
  if (target) {
    window.location.replace(target);
  }
})();
