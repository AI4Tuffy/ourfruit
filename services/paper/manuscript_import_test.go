// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportManuscript(t *testing.T) {
	const md = "## Method\n\n**Findings** [source](https://example.org)\n\n$x < y$\n\n```\nif x < y {}\n```\n"
	body, err := ImportManuscript("md", []byte("\ufeff---\r\ntitle: Old\r\n---\r\n\r\n"+md))
	require.NoError(t, err)
	assert.Equal(t, md, body)
	body, err = ImportManuscript("markdown", []byte("---\ntitle: First\n---\n---\ntitle: Second\n---\nBody"))
	require.NoError(t, err)
	assert.False(t, startsWithYAMLFrontmatter([]byte(body)))
	assert.Contains(t, body, "Body")
	const tex = "\\author{Ana \\and Bo}\r\n% note\r\n---\r\n\\section{Methods}\r\n"
	body, err = ImportManuscript("tex", []byte(tex))
	require.NoError(t, err)
	assert.Equal(t, tex, body)
	body, err = ImportManuscript("TXT", []byte("第一段\r\n\r\n第二段 <img src=x> ![x](image)"))
	require.NoError(t, err)
	assert.Equal(t, "第一段\n\n第二段 &lt;img src=x&gt; !\\[x](image)", body)
	body, err = ImportManuscript("txt", []byte("1. First\n- Second\n---\n\nLast"))
	require.NoError(t, err)
	html, err := markdown.RenderString(markup.NewTestRenderContext(), body)
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(html), "<br"))
	assert.Contains(t, string(html), "1. First")
	assert.Contains(t, string(html), "- Second")
	assert.Contains(t, string(html), "---")
	assert.NotContains(t, string(html), "<hr")
	assert.NotContains(t, string(html), "<li")

	for _, tc := range []struct {
		format string
		data   []byte
		err    error
	}{
		{"doc", []byte("legacy"), util.ErrInvalidArgument},
		{"docx", []byte("not an archive"), util.ErrInvalidArgument},
		{"txt", []byte{0xff, 0xfe, 0x20}, util.ErrInvalidArgument},
		{"md", []byte("Not\x00text"), util.ErrInvalidArgument},
		{"txt", []byte("\ufeff \t\r\n"), ErrManuscriptImportEmpty},
		{"md", []byte("---\ntitle: Only a title\n---\n"), ErrManuscriptImportEmpty},
		{"md", make([]byte, ManuscriptImportMaxSize+1), ErrManuscriptImportTooLarge},
		{"txt", bytes.Repeat([]byte("&"), manuscriptBodyMaxSize/4), ErrManuscriptImportTooLarge},
	} {
		body, err := ImportManuscript(tc.format, tc.data)
		require.ErrorIs(t, err, tc.err)
		assert.Empty(t, body)
	}
}

func TestImportWordManuscript(t *testing.T) {
	document := func(content string) []byte {
		t.Helper()
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		f, err := z.Create("word/document.xml")
		require.NoError(t, err)
		_, err = f.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + content + `</w:body></w:document>`))
		require.NoError(t, err)
		require.NoError(t, z.Close())
		return buf.Bytes()
	}
	body, err := ImportManuscript("docx", document(`
		<w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>结果</w:t></w:r></w:p>
		<w:p><w:r><w:t>Rate </w:t></w:r><w:hyperlink><w:r><w:t>90%</w:t></w:r></w:hyperlink></w:p>
		<w:tbl>
			<w:tr><w:tc><w:p><w:r><w:t>A|B</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>C</w:t></w:r></w:p></w:tc></w:tr>
			<w:tr><w:tc><w:p><w:r><w:t>18</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>20</w:t></w:r></w:p></w:tc></w:tr>
		</w:tbl>
		<w:p><w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:r><w:t>总结</w:t></w:r></w:p>
		<w:p><w:r><w:instrText>hidden</w:instrText><w:t>&lt;script&gt;</w:t></w:r></w:p>`))
	require.NoError(t, err)
	assert.Equal(t, "## 结果\n\nRate 90%\n\n| A\\|B | C |\n| --- | --- |\n| 18 | 20 |\n\n# 总结\n\n&lt;script&gt;", body)

	body, err = ImportManuscript("docx", document(`<w:p><w:r><w:t>1. First</w:t><w:br/><w:t>- Second</w:t></w:r></w:p><w:p><w:r><w:t>---</w:t></w:r></w:p>`))
	require.NoError(t, err)
	assert.Equal(t, "1\\. First  \n\\- Second\n\n\\---", body)

	_, err = ImportManuscript("docx", document("<w:p><w:drawing/></w:p>"))
	require.ErrorIs(t, err, ErrManuscriptImportEmpty)
	_, err = ImportManuscript("docx", document("<w:p><w:r><w:t>Partial</w:t>"))
	require.ErrorIs(t, err, util.ErrInvalidArgument)
	_, err = ImportManuscript("docx", document("<w:p><w:r><w:t>"+strings.Repeat("a", manuscriptBodyMaxSize+1)+"</w:t></w:r></w:p>"))
	require.ErrorIs(t, err, ErrManuscriptImportTooLarge)

	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	_, err = z.CreateRaw(&zip.FileHeader{Name: "word/document.xml", UncompressedSize64: documentXMLMaxSize + 1})
	require.NoError(t, err)
	require.NoError(t, z.Close())
	_, err = ImportManuscript("docx", buf.Bytes())
	require.ErrorIs(t, err, ErrManuscriptImportTooLarge)
}
