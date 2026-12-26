package module

import (
	"bytes"
	"fmt"
	"os"

	"github.com/hashicorp/terraform-config-inspect/tfconfig"
	"github.com/leg100/otf/internal"
	"github.com/pkg/errors"
)

// TerraformModule is a module of terraform configuration
type TerraformModule struct {
	*tfconfig.Module

	readme []byte
}

func UnmarshalTerraformModule(tarball []byte) (*TerraformModule, error) {
	dir, err := os.MkdirTemp("", "")
	if err != nil {
		return nil, errors.Wrap(err, "creating temporary directory")
	}
	defer os.RemoveAll(dir)

	if err := internal.Unpack(bytes.NewReader(tarball), dir); err != nil {
		return nil, errors.Wrap(err, "extracting tarball")
	}

	// parse module to check that it is valid
	//
	// The module is untrusted, so only access its files via a root in order to
	// prevent its symlinks from exposing files elsewhere on the server.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.Wrap(err, "opening temporary directory")
	}
	defer root.Close()

	mod, diags := tfconfig.LoadModuleFromFilesystem(tfconfig.WrapFS(root.FS()), ".")
	if diags.HasErrors() {
		return nil, fmt.Errorf("parsing HCL: %s", diags.Error())
	}

	tfmod := &TerraformModule{Module: mod}

	// retrieve readme if there is one
	if readme, err := root.ReadFile("README.md"); err == nil {
		tfmod.readme = readme
	}

	// valid module
	return tfmod, nil
}

// GetReadme returns the module's readme content
func (t *TerraformModule) GetReadme() []byte {
	return t.readme
}
