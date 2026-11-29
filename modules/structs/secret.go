// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package structs

import "time"

// Secret represents a secret
type Secret struct {
	// the secret's name
	Name string `json:"name"`
	// the secret's description
	Description string    `json:"description"`
	Created     time.Time `json:"created_at"`
}
