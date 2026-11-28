// Copyright 2024 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package internal

import (
	"bytes"
	"io"
)

type finalProcessor struct {
	renderInternal *RenderInternal

	output io.Writer
	buf    bytes.Buffer
}

func (p *finalProcessor) Write(data []byte) (int, error) {
	p.buf.Write(data)
	return len(data), nil
}

func (p *finalProcessor) Close() error {
	buf := p.buf.Bytes() // no streaming by design, the protected attributes may span writes
	buf = bytes.ReplaceAll(buf, []byte(` data-attr-class="`+p.renderInternal.secureIDPrefix), []byte(` class="`))
	_, err := p.output.Write(buf)
	return err
}
