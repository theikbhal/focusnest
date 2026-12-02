package main

import (
	_ "embed"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

//go:embed icon.ico
var iconICO []byte

const (
	addr          = "127.0.0.1:47070"
	defaultTarget = 70
	dayFmt        = "2006-01-02"
)

type Data struct {
	Target int            `json:"target"`
	Days   map[string]int `json:"days"`
}

type DayInfo struct {
	Date  string `json:"date"`
	Day   string `json:"day"`
	Count int    `json:"count"`
}

type State struct {
	Date   string    `json:"date"`
	Count  int       `json:"count"`
	Target int       `json:"target"`
	Streak int       `json:"streak"`
	Best   int       `json:"best"`
	Week   []DayInfo `json:"week"`
}

var (
	mu       sync.Mutex
	data     = Data{Target: defaultTarget, Days: map[string]int{}}
	dataPath string
	lastPing = time.Now()
	byeAt    time.Time
)

func load() {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	dir = filepath.Join(dir, "FocusNest")
	_ = os.MkdirAll(dir, 0o755)
	dataPath = filepath.Join(dir, "astaghfirullah.json")

	b, err := os.ReadFile(dataPath)
	if err != nil {
		return
	}
	var d Data
	if json.Unmarshal(b, &d) == nil {
		if d.Target <= 0 {
			d.Target = defaultTarget
		}
		if d.Days == nil {
			d.Days = map[string]int{}
		}
		data = d
	}
}

func save() {
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return
	}
	tmp := dataPath + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, dataPath)
	}
}

func today() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.Local)
}

// buildState: caller must hold mu.
func buildState() State {
	t := today()
	key := t.Format(dayFmt)
	s := State{Date: key, Count: data.Days[key], Target: data.Target}

	// current streak: consecutive completed days ending today
	// (if today is not complete yet, the streak counts up to yesterday)
	d := t
	if data.Days[key] < data.Target {
		d = d.AddDate(0, 0, -1)
	}
	for data.Days[d.Format(dayFmt)] >= data.Target {
		s.Streak++
		d = d.AddDate(0, 0, -1)
	}

	// best streak ever
	var keys []string
	for k, v := range data.Days {
		if v >= data.Target {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	run := 0
	var prev time.Time
	for i, k := range keys {
		cur, err := time.ParseInLocation(dayFmt, k, time.Local)
		if err != nil {
			continue
		}
		if i > 0 && prev.AddDate(0, 0, 1).Format(dayFmt) == k {
			run++
		} else {
			run = 1
		}
		prev = cur
		if run > s.Best {
			s.Best = run
		}
	}

	// last 7 days
	for i := 6; i >= 0; i-- {
		dd := t.AddDate(0, 0, -i)
		k := dd.Format(dayFmt)
		s.Week = append(s.Week, DayInfo{Date: k, Day: dd.Weekday().String()[:3], Count: data.Days[k]})
	}
	return s
}

func writeState(w http.ResponseWriter) {
	mu.Lock()
	s := buildState()
	mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}

func watch() {
	for {
		time.Sleep(time.Second)
		mu.Lock()
		idle := time.Since(lastPing)
		bye := !byeAt.IsZero() && byeAt.After(lastPing) && time.Since(byeAt) > 3*time.Second
		mu.Unlock()
		if idle > 2*time.Minute || bye {
			os.Exit(0)
		}
	}
}

func main() {
	load()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// already running: just open its window and exit
		openApp("http://" + addr)
		return
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("/icon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		_, _ = w.Write(iconICO)
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		writeState(w)
	})
	mux.HandleFunc("/api/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		mu.Lock()
		k := today().Format(dayFmt)
		c := data.Days[k] + n
		if c <= 0 {
			delete(data.Days, k)
		} else {
			data.Days[k] = c
		}
		save()
		mu.Unlock()
		writeState(w)
	})
	mux.HandleFunc("/api/reset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		mu.Lock()
		delete(data.Days, today().Format(dayFmt))
		save()
		mu.Unlock()
		writeState(w)
	})
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		lastPing = time.Now()
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/bye", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		byeAt = time.Now()
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})

	go watch()
	go func() {
		time.Sleep(300 * time.Millisecond)
		openApp("http://" + addr)
	}()
	_ = http.Serve(ln, mux)
}

const page = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Astaghfirullah Counter</title>
<link rel="icon" href="/icon.ico">
<style>
:root{color-scheme:light dark;--bg:#f6f4ee;--fg:#1d2b24;--card:#ffffff;--accent:#2e7d5a;--mut:#6b776f}
@media (prefers-color-scheme:dark){:root{--bg:#121a16;--fg:#e8efe9;--card:#1b2620;--accent:#4cc38a;--mut:#93a39a}}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);font-family:system-ui,Segoe UI,sans-serif;display:flex;flex-direction:column;align-items:center;padding:18px;min-height:100vh;user-select:none}
.ar{font-size:2rem;margin:4px 0 0;font-family:"Segoe UI",Tahoma,serif}
.sub{color:var(--mut);margin:2px 0 14px;font-size:.9rem}
.ring{--p:0;width:230px;height:230px;border-radius:50%;background:conic-gradient(var(--accent) calc(var(--p)*1%),#8883 0);display:grid;place-items:center;cursor:pointer;border:0;padding:0}
.ring:active{transform:scale(.98)}
.in{width:188px;height:188px;border-radius:50%;background:var(--card);display:flex;flex-direction:column;align-items:center;justify-content:center}
#count{font-size:3.4rem;font-weight:700;line-height:1}
#target{color:var(--mut);font-size:.95rem;margin-top:4px}
#msg{margin:14px 0 8px;font-weight:600;color:var(--accent);min-height:1.4em;text-align:center}
.row{display:flex;gap:8px;margin:6px 0}
button.b{padding:8px 14px;font:inherit;border:1px solid #8886;border-radius:8px;background:var(--card);color:var(--fg);cursor:pointer}
button.b.main{background:var(--accent);color:#fff;border-color:transparent;font-weight:600;padding:10px 22px}
.stats{display:flex;gap:12px;margin:14px 0}
.card{background:var(--card);border-radius:12px;padding:10px 18px;text-align:center;min-width:120px}
.card b{display:block;font-size:1.6rem}
.card span{color:var(--mut);font-size:.8rem}
.week{display:flex;gap:6px;margin-top:6px}
.dot{width:40px;height:40px;border-radius:50%;display:grid;place-items:center;font-size:.7rem;background:#8883;color:var(--mut)}
.dot.part{background:#e0a83c55;color:var(--fg)}
.dot.done{background:var(--accent);color:#fff}
.hint{color:var(--mut);font-size:.75rem;margin-top:12px}
</style>
</head>
<body>
<div class="ar">أَسْتَغْفِرُ اللَّهَ</div>
<div class="sub">Astaghfirullah</div>

<button class="ring" id="ring" title="Click or press Space">
  <div class="in"><div id="count">0</div><div id="target"></div></div>
</button>
<div id="msg"></div>

<div class="row">
  <button class="b main" id="plus1">+1</button>
  <button class="b" id="plus10">+10</button>
  <button class="b" id="minus1">Undo</button>
</div>

<div class="stats">
  <div class="card"><b id="streak">0</b><span>day streak</span></div>
  <div class="card"><b id="best">0</b><span>best streak</span></div>
</div>

<div class="week" id="week"></div>
<div class="hint">Space or click to count &middot; <a href="#" id="reset" style="color:inherit">reset today</a></div>

<script>
var $ = function (i) { return document.getElementById(i); };
function api(p, m) {
  return fetch(p, { method: m || 'GET' }).then(function (r) { return r.json(); });
}
function render(s) {
  $('count').textContent = s.count;
  $('target').textContent = 'of ' + s.target;
  $('ring').style.setProperty('--p', Math.min(100, s.count / s.target * 100));
  $('streak').textContent = s.streak;
  $('best').textContent = s.best;
  $('msg').textContent = s.count >= s.target
    ? "MashaAllah! Today's goal is complete."
    : (s.target - s.count) + ' left today';
  var w = $('week');
  w.innerHTML = '';
  s.week.forEach(function (d) {
    var el = document.createElement('div');
    el.className = 'dot' + (d.count >= s.target ? ' done' : (d.count > 0 ? ' part' : ''));
    el.title = d.date + ': ' + d.count;
    el.textContent = d.day;
    w.appendChild(el);
  });
}
function add(n) { api('/api/add?n=' + n, 'POST').then(render); }

$('ring').onclick = function () { add(1); };
$('plus1').onclick = function () { add(1); };
$('plus10').onclick = function () { add(10); };
$('minus1').onclick = function () { add(-1); };
$('reset').onclick = function (e) {
  e.preventDefault();
  if (confirm("Reset today's count to 0?")) api('/api/reset', 'POST').then(render);
};
document.addEventListener('keydown', function (e) {
  if (e.target.tagName === 'BUTTON') return;
  if (e.code === 'Space' || e.key === 'Enter') { e.preventDefault(); add(1); }
});

api('/api/state').then(render);
setInterval(function () { fetch('/ping'); }, 5000);
setInterval(function () { api('/api/state').then(render); }, 60000);
fetch('/ping');
window.addEventListener('pagehide', function () { navigator.sendBeacon('/bye'); });
</script>
</body>
</html>`
