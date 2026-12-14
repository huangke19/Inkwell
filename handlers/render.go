package handlers

import (
	"bytes"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"

	"inkwell/freq"
)

// 分别编译页面，避免不同页面的 content 模板相互覆盖。
type Renderer struct {
	pages     map[string]*template.Template
	fragments *template.Template
}

func NewRenderer() *Renderer {
	base := template.New("layout.html").Funcs(template.FuncMap{
		"inc":      func(i int) int { return i + 1 },
		"wordForm": freq.Normalize,
		"levels":   func() []string { return levels },
		"primaryMeaning": func(aiMeaning string) string {
			var meaning struct {
				Primary string `json:"primary_meaning"`
			}
			if json.Unmarshal([]byte(aiMeaning), &meaning) != nil || meaning.Primary == "" {
				return "—"
			}
			return meaning.Primary
		},
	})
	template.Must(base.ParseFiles("templates/layout.html"))
	template.Must(base.ParseGlob("templates/partials/*.html"))
	r := &Renderer{fragments: base, pages: make(map[string]*template.Template)}
	for _, page := range []string{"index", "word_detail"} {
		t := template.Must(base.Clone())
		r.pages[page] = template.Must(t.ParseFiles("templates/" + page + ".html"))
	}
	return r
}

func (r *Renderer) Page(w http.ResponseWriter, page string, data any) {
	render(w, r.pages[page], "layout.html", data)
}

func (r *Renderer) Fragment(w http.ResponseWriter, name string, data any) {
	render(w, r.fragments, name, data)
}

func render(w http.ResponseWriter, t *template.Template, name string, data any) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		slog.Error("模板渲染失败", "name", name, "err", err)
		http.Error(w, "模板渲染失败", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}
