package linked

import "testing"

func TestRewriteNavigation(t *testing.T) {
	links := Bases{"https://docs.example": "https://staging.example/", "https://docs.example/book": "http://localhost:8479/docs/preview/"}
	const untouched = `<link rel="canonical" href="https://docs.example/"><a href="https://docs.example.other/">Other</a><script>const sample = '<a href="https://docs.example/">';</script><code>https://docs.example/</code><a href="/local">Local</a><img src="https://docs.example/sample.png">`
	const tail = `/guide/a%2Fb/?a=1&amp;b=2#my-heading">Read</a>`
	const input = untouched + `<a href="https://docs.example/book` + tail + `<a href="https://docs.example/booklet">Another</a>`
	const want = untouched + `<a href="http://localhost:8479/docs/preview` + tail + `<a href="https://staging.example/booklet">Another</a>`
	if got := string(links.Rewrite([]byte(input))); got != want {
		t.Errorf("got %s", got)
	}
}
