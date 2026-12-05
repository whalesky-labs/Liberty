package desktop

import (
	"embed"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
)

//go:embed game-bundle/*
var workGameFiles embed.FS

const workGameScheme = "liberty-work"
const workGameURL = workGameScheme + "://localhost/index.html"

var sceneUpdates = mygo.NewEvent[sceneState]("work-state-v1")

type workGameHost struct {
	w                     *Workspace
	view                  *mygo.WebView
	session               *workGameSession
	startup               *time.Timer
	failed, reduced, dark bool
	service               *application.Work
}

func attachWorkGame(w *Workspace, service *application.Work) *workGameHost {
	h := &workGameHost{w: w, service: service}
	if err := mygo.Protocol.HandleFunc(workGameScheme, h.serve); err != nil {
		h.failed = true
		return h
	}
	w.main.OnClosed(func() { h.close(); mygo.Protocol.Unhandle(workGameScheme) })
	pause := func() { h.pause(true) }
	resume := func() { h.pause(false) }
	w.main.OnHide(pause)
	w.main.OnMinimize(pause)
	w.main.OnShow(resume)
	w.main.OnRestore(resume)
	w.main.OnBlur(func() {
		if h.session != nil {
			if h.session.challenge != nil {
				h.session.challenge.Pause()
			}
			h.publish()
		}
	})
	return h
}

func (h *workGameHost) pause(value bool) {
	if s := h.session; s != nil && s.paused != value {
		s.advanceRound()
		if value {
			if s.challenge != nil {
				s.challenge.Pause()
			}
		}
		s.paused = value
		h.publish()
	}
}
func (h *workGameHost) close() {
	if h.startup != nil {
		h.startup.Stop()
		h.startup = nil
	}
	if h.session != nil && h.session.challenge != nil {
		h.session.challenge.Close()
	}
	h.session = nil
	if v := h.view; v != nil {
		h.view = nil
		v.Destroy()
	}
}
func (h *workGameHost) switchRoute(route string) {
	h.close()
	h.failed = false
	key := workSceneKey(route)
	if key == "" || key == "market" {
		return
	}
	h.openScene(key)
}

func (h *workGameHost) openScene(key string) {
	v, err := h.w.main.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true, DevTools: mygo.DevToolsDisabled}})
	if err != nil {
		h.failed = true
		return
	}
	h.view = v
	h.session = newWorkGameSession(key)
	if key != "market" {
		session := h.session
		session.challenge = client.NewChallengeController(h.service, key, mygo.RunOnMain, func() {
			if h.session == session {
				h.publish()
			}
		})
		session.challenge.Load()
		session.challenge.Pause()
	}
	p := v.Page()
	p.SetAudioMuted(true)
	p.OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
	fail := func() {
		if h.view == v {
			h.close()
			h.failed = true
			h.w.main.Invalidate()
		}
	}
	p.OnDidFailLoad(func(*mygo.LoadError) { fail() })
	p.OnRenderProcessGone(func(string) { fail() })
	h.startup = time.AfterFunc(15*time.Second, func() {
		mygo.RunOnMain(func() {
			if h.startup != nil {
				fail()
			}
		})
	})
	if err := p.LoadURL(workGameURL); err != nil {
		fail()
	}
}

func (h *workGameHost) toggle(c *ui.Context) {
	locale := h.w.view.Locale
	if h.view != nil && h.session.key != "market" && ui.Button(c, workText(locale, "Market", "牛马市场")).HandleInput(workIgnoreRepeat).Clicked() {
		h.w.navigate("/work-market")
		return
	}
	label := workText(locale, "Open 2.5D scene", "进入 2.5D 场景")
	if h.w.tab == "/work-market" {
		label = workText(locale, "Explore market map", "探索市场地图")
	}
	if h.failed {
		label = workText(locale, "Scene unavailable · Retry", "场景未能加载 · 重试")
	}
	if h.view != nil {
		label = workText(locale, "Basic view", "基础视图")
	}
	if ui.Button(c, label).HandleInput(workIgnoreRepeat).Clicked() {
		h.failed = false
		if h.view != nil {
			h.close()
		} else {
			h.openScene(workSceneKey(h.w.tab))
		}
		h.w.main.Invalidate()
	}
}

func (h *workGameHost) state() sceneState {
	v := h.session.snapshot(h.w.workClient, h.w.view.Locale)
	v.Dark = h.dark
	v.Reduced = h.reduced
	return v
}
func (h *workGameHost) publish() {
	if h.session != nil && h.view != nil {
		_ = sceneUpdates.EmitPage(h.view.Page(), h.state())
	}
}

func (h *workGameHost) show(c *ui.Context) {
	reduced, dark := c.Preferences().ReduceMotion, mygo.Theme.IsDark()
	if reduced != h.reduced || dark != h.dark {
		h.reduced, h.dark = reduced, dark
		h.publish()
	}
	ui.WebView(c, h.view).Fill().Label(workText(h.w.view.Locale, "Work game scene", "打工游戏场景"))
}

func (h *workGameHost) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Host != "localhost" {
		http.NotFound(w, r)
		return
	}
	page := mygo.CallerPage(r.Context())
	if page == nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	path := r.URL.Path
	if path != "/state" && path != "/command" && path != "/ready" {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var data []byte
		var err error
		if name, ok := strings.CutPrefix(path, "/art/"); ok {
			data, err = presentation.GameSprite(name)
		} else if !strings.Contains(strings.TrimPrefix(path, "/"), "/") {
			data, err = workGameFiles.ReadFile("game-bundle" + path)
		}
		if err != nil || data == nil {
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasSuffix(path, ".js"):
			w.Header().Set("Content-Type", "text/javascript")
		case strings.HasSuffix(path, ".css"):
			w.Header().Set("Content-Type", "text/css")
		case strings.HasSuffix(path, ".png"):
			w.Header().Set("Content-Type", "image/png")
		case strings.HasSuffix(path, ".webp"):
			w.Header().Set("Content-Type", "image/webp")
		case path == "/station-pieces.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
		case strings.HasSuffix(path, ".html"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		_, _ = w.Write(data)
		return
	}
	var q sceneCommand
	if path == "/command" {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || dec.Decode(&struct{}{}) != io.EOF {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	} else if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	code := http.StatusForbidden
	var state *sceneState
	mygo.RunOnMain(func() {
		if r.Context().Err() != nil || h.w.closed || h.view == nil || page != h.view.Page() || h.session == nil || workSceneKey(h.w.tab) != h.session.key {
			return
		}
		code = http.StatusOK
		if path == "/command" {
			code = h.session.command(h.w.workClient, h.w.view.Locale, q, h.w.navigate)
			return
		}
		if path == "/ready" && h.startup != nil {
			h.startup.Stop()
			h.startup = nil
		}
		s := h.state()
		state = &s
	})
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if state != nil {
		_ = json.NewEncoder(w).Encode(state)
	}
}
