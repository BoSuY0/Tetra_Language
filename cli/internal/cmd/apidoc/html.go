package apidoc

import (
	"bytes"
	"html/template"
	"strings"
)

var searchPage = template.Must(template.New("api").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Tetra API Docs</title>
<style>
body { font: 1rem system-ui, sans-serif; max-width: 72rem; margin: 2rem auto; padding: 0 1rem; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; }
section { border-top: 1px solid #999; }
</style>
<h1>Tetra API Docs</h1>
<label>Search modules and symbols <input id="query" type="search" autocomplete="off"></label>
<p id="matches" role="status"></p>
<main>
{{range .}}<section><h2>{{.Title}}</h2><pre>{{.Body}}</pre></section>{{end}}
</main>
<script>
const query = document.querySelector('#query');
const list = Array.from(document.querySelectorAll('main > section'));
query.addEventListener('input', () => {
  const terms = query.value.toLowerCase().trim().split(/\s+/);
  let matches = 0;
  for (const section of list) {
    const text = section.textContent.toLowerCase();
    section.hidden = !terms.every(term => text.includes(term));
    if (!section.hidden) matches++;
  }
  document.querySelector('#matches').textContent = matches + ' matching modules';
});
</script>
</html>
`))

// HTML creates an offline, searchable view of the generated API Markdown.
func HTML(markdown []byte) ([]byte, error) {
	type section struct{ Title, Body string }
	var sections []section
	var body strings.Builder
	title := ""
	for _, line := range strings.Split(string(markdown), "\n") {
		if name, ok := strings.CutPrefix(line, "## "); ok {
			if title != "" {
				sections = append(sections, section{title, strings.TrimSpace(body.String())})
			}
			body.Reset()
			title = name
		} else if title != "" {
			body.WriteString(line + "\n")
		}
	}
	if title != "" {
		sections = append(sections, section{title, strings.TrimSpace(body.String())})
	}
	var dst bytes.Buffer
	err := searchPage.Execute(&dst, sections)
	return dst.Bytes(), err
}
