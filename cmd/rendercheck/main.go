// Serves the built frontend with a stubbed Wails bridge for render testing.
// The stub returns the real snapshot captured from the running backend, so the
// pages are verified against genuine values rather than invented fixtures.
//
// The snapshot contains one payload per interface language. The stub honours
// SetLanguage the way the real backend does, so a page can be rendered and
// checked in Persian without the desktop shell.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	root := os.Args[1]
	snapshotPath := os.Args[2]
	port := os.Args[3]

	snapshot, err := os.ReadFile(snapshotPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read snapshot:", err)
		os.Exit(1)
	}

	var values map[string]map[string]json.RawMessage
	if err := json.Unmarshal(snapshot, &values); err != nil {
		fmt.Fprintln(os.Stderr, "parse snapshot:", err)
		os.Exit(1)
	}

	stub := buildStub(values)

	mux := http.NewServeMux()
	mux.HandleFunc("/stub.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Write([]byte(stub))
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/")))
		if r.URL.Path == "/" {
			path = filepath.Join(root, "index.html")
		}

		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}

		if strings.HasSuffix(path, "index.html") {
			body, err := os.ReadFile(path)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			// The stub must run before the app module, so it is injected as a
			// plain script in the head.
			body = []byte(strings.Replace(string(body), "<head>",
				"<head>\n    <script src=\"/stub.js\"></script>", 1))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(body)
			return
		}

		if strings.HasSuffix(path, ".js") {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		}
		if strings.HasSuffix(path, ".css") {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		}
		http.ServeFile(w, r, path)
	})

	address := "127.0.0.1:" + port
	fmt.Println("listening on http://" + address)
	if err := http.ListenAndServe(address, mux); err != nil {
		fmt.Fprintln(os.Stderr, "serve:", err)
		os.Exit(1)
	}
}

// buildStub generates a window.go.main.App object whose every method resolves to
// the matching snapshot value for the language currently selected.
func buildStub(values map[string]map[string]json.RawMessage) string {
	type method struct {
		name string
		key  string
	}

	methods := []method{
		{"GetOverview", "overview"},
		{"GetProcesses", "processes"},
		{"GetHardware", "hardware"},
		{"GetAppInfo", "appInfo"},
		{"GetDiagnosis", "diagnosis"},
		{"GetTimeline", "timeline"},
		{"GetTimelineStats", "timelineStats"},
		{"GetAppFingerprints", "fingerprints"},
		{"GetThermal", "thermal"},
		{"GetNetworkDetail", "networkDetail"},
		{"GetBottleneck", "bottleneck"},
		{"GetLeaks", "leaks"},
		{"SetLeakTracking", "leaks"},
		{"SetLeakThreshold", "leaks"},
		{"GetProfiles", "profiles"},
		{"ApplyProfile", "profiles"},
		{"RestoreProfile", "profiles"},
		{"GetHealth", "health"},
		{"GetStorageStats", "storageStats"},
		{"GetSelfUsage", "selfUsage"},
		{"ScanDisk", "diskScan"},
		{"GetDrivers", "drivers"},
		{"GetAutomation", "automation"},
		{"SaveAutomationRule", "automation"},
		{"DeleteAutomationRule", "automation"},
		{"ClearAutomationAlerts", "automation"},
	}

	var builder strings.Builder
	builder.WriteString("window.__stubUsed = true;\n")
	// Lets the render check exercise a theme and a language:
	// /?theme=light&lang=fa#/overview
	builder.WriteString("try{var q=new URLSearchParams(location.search);" +
		"var t=q.get('theme');if(t)localStorage.setItem('droidscope-theme',t);" +
		"var l=q.get('lang');if(l)localStorage.setItem('droidscope-lang',l);}catch(e){}\n")

	// ?autoscan=1&root=<path> drives the on-demand disk analyser: it fills the
	// root field the way a user would and presses Analyze once the page has
	// rendered. Only the harness needs this; the app itself stays click-driven.
	builder.WriteString(`
try {
  var qs = new URLSearchParams(location.search);
  if (qs.get('autoscan')) {
    setTimeout(function () {
      try {
        var input = document.querySelector('input.tool-input');
        var root = qs.get('root');
        if (input && root) {
          var setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
          setter.call(input, root);
          input.dispatchEvent(new Event('input', { bubbles: true }));
        }
        setTimeout(function () {
          var button = document.querySelector('.tool-scan-button');
          if (button) button.click();
        }, 300);
      } catch (e) {}
    }, 1800);
  }
} catch (e) {}
`)

	builder.WriteString("const LANGS = {\n")

	for _, lang := range []string{"en", "fa"} {
		builder.WriteString("  " + lang + ": {\n")
		for _, m := range methods {
			raw, ok := values[lang][m.key]
			if !ok {
				raw = json.RawMessage("null")
			}
			fmt.Fprintf(&builder, "    %s: %s,\n", m.name, raw)
		}
		builder.WriteString("  },\n")
	}
	builder.WriteString("};\n")

	// The frontend calls SetLanguage on mount and on every switch, exactly as it
	// would against the real backend.
	builder.WriteString(`
const EMPTY_METRICS = [];
let current = 'en';
window.__stubLang = () => current;
window.go = { main: { App: {
  SetLanguage: (lang) => { current = String(lang || '').indexOf('fa') === 0 ? 'fa' : 'en'; return Promise.resolve(); },
`)
	for _, m := range methods {
		fmt.Fprintf(&builder,
			"  %s: (...args) => Promise.resolve(LANGS[current].%s),\n", m.name, m.name)
	}
	builder.WriteString(`
  GetMetrics: () => Promise.resolve(EMPTY_METRICS),
  GetTraffic: () => Promise.resolve(EMPTY_METRICS),
  KillProcess: () => Promise.resolve(''),
  ClearHistory: () => Promise.resolve(''),
  DefaultReportPath: () => Promise.resolve('C:\\\\Users\\\\User\\\\Documents\\\\DroidScope Reports\\\\report.pdf'),
  GenerateReport: () => Promise.resolve({ ok: true, path: 'C:\\\\Users\\\\User\\\\Documents\\\\DroidScope Reports\\\\report.pdf', bytes: 19815, pages: 3, sections: 11, error: '', generated: 0 }),
  OpenReportFolder: () => Promise.resolve(''),
  OpenPath: () => Promise.resolve(''),
} } };

// Reports the values the browser actually resolved, so a styling problem can be
// measured instead of guessed at.
setTimeout(function () {
  try {
    var root = document.documentElement;
    var cs = getComputedStyle(root);
    var h2 = document.querySelector('.panel-heading h2');
    var h2c = h2 ? getComputedStyle(h2).color : 'none';
    var probe = document.createElement('div');
    probe.id = 'dsh-probe';
    probe.setAttribute('data-theme-attr', root.getAttribute('data-theme') || 'none');
    probe.setAttribute('data-var-text', cs.getPropertyValue('--text').trim());
    probe.setAttribute('data-var-muted', cs.getPropertyValue('--muted').trim());
    probe.setAttribute('data-h2-color', h2c);
    probe.setAttribute('data-lang', window.__stubLang());

    // Persian sentences are longer than their English originals, so the layout
    // is measured rather than eyeballed: a page must not scroll sideways, and no
    // element may stick out past the viewport.
    var root = document.documentElement;
    probe.setAttribute('data-overflow-x', String(root.scrollWidth - root.clientWidth));
    var wide = 0;
    var widest = 0;
    var firstWide = '';
    document.querySelectorAll('body *').forEach(function (el) {
      var r = el.getBoundingClientRect();
      if (r.width > 0 && (r.right > root.clientWidth + 1 || r.left < -1)) {
        wide++;
        if (r.width > widest) widest = Math.round(r.width);
        if (!firstWide) {
          firstWide = (el.tagName || '?') + '.' + String(el.className || '').split(' ')[0]
            + ' right=' + Math.round(r.right) + ' left=' + Math.round(r.left);
        }
      }
    });
    probe.setAttribute('data-wide-elements', String(wide));
    probe.setAttribute('data-widest', String(widest));
    probe.setAttribute('data-wide-first', firstWide);

    // Walk up from the heading so it is obvious which ancestor sets the colour.
    var chain = [];
    var node = h2;
    var depth = 0;
    while (node && node !== document.documentElement && depth < 12) {
      var st = getComputedStyle(node);
      chain.push((node.tagName || '?') + '.' + (node.className || '').toString().split(' ')[0]
        + ' color=' + st.color
        + ' varText=' + st.getPropertyValue('--text').trim());
      node = node.parentElement;
      depth++;
    }
    probe.setAttribute('data-chain', chain.join(' | '));
    document.body.appendChild(probe);
  } catch (e) {
    var probe = document.createElement('div');
    probe.id = 'dsh-probe';
    probe.setAttribute('data-error', String(e));
    document.body.appendChild(probe);
  }
}, 1200);
`)

	return builder.String()
}
