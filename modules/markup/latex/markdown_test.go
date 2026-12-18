// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package latex

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	setting.SetupGiteaTestEnv()
	m.Run()
}

func preview(t *testing.T, source string) string {
	t.Helper()
	html, err := markdown.RenderString(markup.NewTestRenderContext(), ToMarkdown(source))
	require.NoError(t, err)
	return string(html)
}

func TestInlineCitations(t *testing.T) {
	ctx := markup.NewTestRenderContext()
	ctx.RenderOptions.Citations = map[string]int{"smith": 2, "lee": 1}
	source := WithCitations(`\citep[p. 8]{smith+p3, lee, unknown}`, ctx.RenderOptions.Citations)
	html, err := markdown.RenderString(ctx, source)
	require.NoError(t, err)
	assert.Contains(t, string(html), `#user-content-paper-ref-2-p3" rel="nofollow">[2]</a>`)
	assert.Contains(t, string(html), `#user-content-paper-ref-1" rel="nofollow">[1]</a>`)
	assert.Contains(t, string(html), "[unknown]")
	assert.Contains(t, string(html), "p. 8")
}

func TestArticle(t *testing.T) {
	source := `\documentclass{article}
\usepackage{amsmath}
% \title{Wrong}
\title[Short]{研究 \textbf{A \& B} 对 $x$ 的影响}
\author{李明\thanks{Supported by X} \\ Example Institute \and Jane Doe\inst{1}}
\begin{document}
\maketitle
\begin{abstract}
The \emph{observed} change was 10\%.
\end{abstract}
\section{结果}
\label{sec:test}
We found \textbf{evidence} and \emph{support}. % private note
\subsection*{数据}
\begin{itemize}
  \item A
  \item B and \cite{smith2024}
\end{itemize}
\begin{enumerate}
  \item \ref{sec:test} above
  \item Two
\end{enumerate}
\begin{table}[h]
\caption{Measurements}
\begin{tabular}{lc}
\toprule
Group & Count \\
\midrule
A \& B & 12 \\
\bottomrule
\end{tabular}
\end{table}
\end{document}
ignored`
	title, authors, abstract := Details(source)
	assert.Equal(t, "研究 A & B 对 $x$ 的影响", title)
	assert.Equal(t, []string{"李明", "Jane Doe"}, authors)
	assert.Equal(t, "The observed change was 10%.", abstract)
	html := preview(t, source)
	for _, s := range []string{"<h2", "结果", "<h3", "数据", "<strong>evidence</strong>", "<em>support</em>", "<ul", "<ol", "[smith2024]", "[sec:test]", "<table", "Measurements", "A &amp; B", "12"} {
		assert.Contains(t, html, s)
	}
	for _, s := range []string{"article", "amsmath", "maketitle", "observed", "private note", "ignored", "tabular", "midrule"} {
		assert.NotContains(t, html, s)
	}
}

func TestMath(t *testing.T) {
	html := preview(t, `公式$x^2$与\(a < b\)，参见 \eqref{eq:rate}。
\[x + 1\]
$$y = \sqrt{2}$$
\begin{equation}
\frac{a}{b} = 0.8\label{eq:rate}
\end{equation}
\begin{align*}
y &= 3x \\
  &= 6
\end{align*}`)
	assert.Equal(t, 6, strings.Count(html, `class="language-math"`), html)
	assert.Equal(t, 4, strings.Count(html, "<pre"), html)
	for _, s := range []string{"x^2", "a &lt; b", "x + 1", `\sqrt{2}`, `\frac{a}{b}`, "[eq:rate]", `\begin{aligned}`, `\end{aligned}`} {
		assert.Contains(t, html, s)
	}
	assert.NotContains(t, html, `\label`)
}

func TestPreviewLiteral(t *testing.T) {
	src := `\section{No <script>alert(1)</script>}
\href{javascript:evil}{text} \includegraphics{https://example.org/img.png}
\unknown{still visible} \input{/file}
<img src=x onerror=x> ![remote](https://example.org/image)
[[https://example.org/image.png]]
\begin{equation}\includegraphics{photo}\end{equation}

# Fake heading
\textbf{<iframe src=x></iframe>}
\texttt{</code><img src=x>}
\texttt{one}\texttt{two}<img src="https://example.org/a.jpg">\texttt{three}
\texttt{x}\texttt{<img src="https://example.org/a.jpg">}\texttt{y}
\[x + <img src="https://example.org/a.jpg">\]
\begin{equation}x = 2
`
	html := preview(t, src)
	for _, s := range []string{"<script", "<img", "<iframe", "javascript:", "<h1", "language-math"} {
		assert.NotContains(t, html, s)
	}
	for _, s := range []string{"still visible", "photo", "/file", "x = 2"} {
		assert.Contains(t, html, s)
	}
}

func TestPreviewLimits(t *testing.T) {
	source := strings.Repeat(`\textbf{`, 10000) + "visible" + strings.Repeat("}", 10000)
	assert.Contains(t, ToMarkdown(source), "visible")
	out := ToMarkdown(strings.Repeat("中", MaxSourceSize/3+20))
	assert.True(t, utf8.ValidString(out))
	assert.LessOrEqual(t, len(out), MaxSourceSize+len("…"))
	assert.Contains(t, out, "…")
	assert.NotContains(t, ToMarkdown("$"+strings.Repeat("x", 11000)+"$"), "$`")
}
