// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package pkgspec

import (
	packages_model "github.com/AI4Tuffy/ourfruit/models/packages"
	packages_service "github.com/AI4Tuffy/ourfruit/services/packages"
	"github.com/AI4Tuffy/ourfruit/services/packages/alpine"
	"github.com/AI4Tuffy/ourfruit/services/packages/arch"
	"github.com/AI4Tuffy/ourfruit/services/packages/conan"
	"github.com/AI4Tuffy/ourfruit/services/packages/conda"
	"github.com/AI4Tuffy/ourfruit/services/packages/debian"
	"github.com/AI4Tuffy/ourfruit/services/packages/nuget"
	"github.com/AI4Tuffy/ourfruit/services/packages/rpm"
	"github.com/AI4Tuffy/ourfruit/services/packages/terraform"
	"github.com/AI4Tuffy/ourfruit/services/packages/vagrant"
)

func InitManager() error {
	mgr := packages_service.GetSpecManager()
	mgr.Add(packages_model.TypeAlpine, &alpine.Specialization{})
	mgr.Add(packages_model.TypeArch, &arch.Specialization{})
	mgr.Add(packages_model.TypeConan, &conan.Specialization{})
	mgr.Add(packages_model.TypeConda, &conda.Specialization{})
	mgr.Add(packages_model.TypeDebian, &debian.Specialization{})
	mgr.Add(packages_model.TypeNuGet, &nuget.Specialization{})
	mgr.Add(packages_model.TypeRpm, &rpm.Specialization{})
	mgr.Add(packages_model.TypeTerraformState, &terraform.Specialization{})
	mgr.Add(packages_model.TypeVagrant, &vagrant.Specialization{})
	// TODO: add more in the future, refactor the existing code to use this approach
	return nil
}
