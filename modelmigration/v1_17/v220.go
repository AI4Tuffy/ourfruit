// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1_17

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"

	"xorm.io/xorm/schemas"
)

const (
	propertyTypePackage = 2
	propertyRepository  = "container.repository"
	typeContainer       = "container"
)

func AddContainerRepositoryProperty(_ context.Context, x base.EngineMigration) (err error) {
	switch x.Dialect().URI().DBType {
	case schemas.SQLITE:
		_, err = x.Exec("INSERT INTO package_property (ref_type, ref_id, name, value) SELECT ?, p.id, ?, u.lower_name || '/' || p.lower_name FROM package p JOIN `user` u ON p.owner_id = u.id WHERE p.type = ?",
			propertyTypePackage, propertyRepository, typeContainer)
	case schemas.MSSQL:
		_, err = x.Exec("INSERT INTO package_property (ref_type, ref_id, name, value) SELECT ?, p.id, ?, u.lower_name + '/' + p.lower_name FROM package p JOIN `user` u ON p.owner_id = u.id WHERE p.type = ?",
			propertyTypePackage, propertyRepository, typeContainer)
	default:
		_, err = x.Exec("INSERT INTO package_property (ref_type, ref_id, name, value) SELECT ?, p.id, ?, CONCAT(u.lower_name, '/', p.lower_name) FROM package p JOIN `user` u ON p.owner_id = u.id WHERE p.type = ?",
			propertyTypePackage, propertyRepository, typeContainer)
	}
	return err
}
