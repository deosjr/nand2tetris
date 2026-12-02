package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
)

//go:embed templates/debugger.html
var templateFS embed.FS

//go:embed static/htmx.min.js
var staticFS embed.FS

var debuggerTemplates = template.Must(template.New("").Funcs(template.FuncMap{
	"hex3": func(v uint16) string { return fmt.Sprintf("%03X", v) },
	"hex4": func(v uint16) string { return fmt.Sprintf("%04X", v) },
	"hex1": func(v int) string { return fmt.Sprintf("%X", v) },
	"add1": func(v int) int { return v + 1 },
	// inputVals builds the hx-vals object for loading a case input. Going
	// through the JSON encoder keeps inputs with double quotes intact.
	"inputVals": func(input string) (string, error) {
		b, err := json.Marshal(map[string]string{"input": input})
		return string(b), err
	},
	"consumed": func(s string, n int) string {
		if n > len(s) {
			n = len(s)
		}
		return showInput(s[:n])
	},
	// The prelude is shown with its line breaks, unlike the one-line input.
	"preconsumed": func(s string, n int) string {
		if n > len(s) {
			n = len(s)
		}
		return s[:n]
	},
	"prerest": func(s string, n int) string {
		if n > len(s) {
			n = len(s)
		}
		return s[n:]
	},
	"rest": func(s string, n int) string {
		if n > len(s) {
			n = len(s)
		}
		return showInput(s[n:])
	},
}).ParseFS(templateFS, "templates/debugger.html"))

// serveDebugger runs the HTMX debugger for d on addr until the process exits.
func serveDebugger(d *debugger, addr string) error {
	mux := http.NewServeMux()
	mux.Handle("/static/", http.FileServer(http.FS(staticFS)))

	render := func(w http.ResponseWriter, name string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := debuggerTemplates.ExecuteTemplate(w, name, d.buildView()); err != nil {
			log.Println("render:", err)
		}
	}
	panel := func(w http.ResponseWriter) { render(w, "machine") }

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		render(w, "page")
	})
	mux.HandleFunc("/poll", func(w http.ResponseWriter, r *http.Request) {
		d.poll()
		panel(w)
	})
	commands := map[string]func(){
		"tick":       d.cmdTick,
		"step":       d.cmdStep,
		"word":       d.cmdWord,
		"entry":      d.cmdEntry,
		"prelude":    d.cmdPrelude,
		"run":        d.cmdRun,
		"pause":      d.cmdPause,
		"back":       d.cmdBack,
		"reset":      d.cmdReset,
		"reassemble": d.cmdReassemble,
	}
	for name, fn := range commands {
		fn := fn
		mux.HandleFunc("/cmd/"+name, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "POST only", http.StatusMethodNotAllowed)
				return
			}
			fn()
			panel(w)
		})
	}
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if err != nil {
			n = -1
		}
		d.cmdPage(n)
		panel(w)
	})
	mux.HandleFunc("/bp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		addr, err := strconv.ParseUint(r.FormValue("addr"), 16, 12)
		if err != nil {
			http.Error(w, "addr must be 12-bit hex", http.StatusBadRequest)
			return
		}
		d.cmdToggleBreakpoint(uint16(addr))
		panel(w)
	})
	mux.HandleFunc("/exercise", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		d.cmdExercise(r.FormValue("key"))
		panel(w)
	})
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		d.cmdCheck(r.FormValue("all") == "1")
		panel(w)
	})
	mux.HandleFunc("/input", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		d.cmdInput(parseInput(r.FormValue("input")))
		panel(w)
	})

	log.Printf("SAP3 debugger listening on http://%s", addr)
	return http.ListenAndServe(addr, mux)
}
