package api

import (
	"fmt"
	"net/http"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/flags"
)

// handleHome renders the one page the course opens in a browser during the
// blue-green and canary labs. The flavour (a colour) is the visible difference
// between v1 and v2: it is injected at build time, so a canary is observable
// just by looking at the page.
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	colour := colourFor(s.version.Flavour)

	badge := ""
	if flags.ShowBetaBanner(r.Context()) {
		badge = `<span class="badge">BETA</span>`
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, homeHTML,
		colour,
		s.version.Flavour,
		badge,
		s.version.Version,
		s.version.Commit,
		s.version.BuildTime,
	)
}

func colourFor(flavour string) string {
	switch flavour {
	case "green":
		return "#16a34a"
	case "blue":
		return "#2563eb"
	default:
		return "#6b7280"
	}
}

const homeHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>DevOps App</title>
<style>
  body { font-family: system-ui, -apple-system, sans-serif; margin: 0; background: #f5f6f8; color: #111827; }
  .banner { background: %s; color: #fff; padding: 3rem 2rem; }
  .banner h1 { margin: 0; font-size: 2rem; }
  .banner .flavour { text-transform: capitalize; font-weight: 700; }
  .badge { display: inline-block; margin-left: 0.5rem; padding: 0.2rem 0.5rem; border-radius: 0.25rem; background: #f59e0b; color: #111; font-size: 0.8rem; vertical-align: middle; }
  .card { background: #fff; border-radius: 0.5rem; margin: 1.5rem 2rem; padding: 1.5rem; box-shadow: 0 1px 3px rgba(0,0,0,0.1); }
  .card h2 { margin-top: 0; }
  code { background: #eef0f3; padding: 0.15rem 0.35rem; border-radius: 0.25rem; }
  ul { line-height: 1.8; }
</style>
</head>
<body>
<div class="banner">
  <h1>DevOps App <span class="flavour">%s</span>%s</h1>
  <p>The colour of this banner tells you which version you are looking at.</p>
</div>
<div class="card">
  <h2>Version</h2>
  <ul>
    <li><code>version</code>: %s</li>
    <li><code>commit</code>: %s</li>
    <li><code>built_at</code>: %s</li>
  </ul>
</div>
<div class="card">
  <h2>Endpoints</h2>
  <ul>
    <li><code>GET /version</code> — build metadata as JSON</li>
    <li><code>GET /healthz</code> — liveness probe</li>
    <li><code>GET /readyz</code> — readiness probe</li>
    <li><code>GET /metrics</code> — Prometheus scrape endpoint</li>
    <li><code>POST /contacts</code> — create a contact (async greeting)</li>
    <li><code>GET /contacts</code> — list contacts</li>
  </ul>
</div>
</body>
</html>
`
