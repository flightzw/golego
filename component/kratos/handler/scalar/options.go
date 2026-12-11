package scalar

import scalargo "github.com/bdpiprava/scalar-go"

func WithHideModelNames() func(*scalargo.Options) {
	return func(o *scalargo.Options) {
		o.Configurations["hideModelNames"] = true
	}
}
