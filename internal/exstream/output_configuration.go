package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

type OutputConfiguration = designmodel.OutputConfiguration

// OutputConfiguration inspects one repository object, without changing existing
// describe output or treating the partial checks as package/Engine acceptance.
func (s Store) OutputConfiguration(ctx context.Context, name, mode string, queue bool) (*OutputConfiguration, error) {
	s = s.WithMode(mode)
	if s.readModel == nil {
		return nil, fmt.Errorf("output configuration reads require the shared read model")
	}
	var result *OutputConfiguration
	var err error
	kind := "output_device"
	if queue {
		kind = "output_queue"
		result, _, err = s.readModel.OutputQueueConfiguration(ctx, name, designmodel.VersionMode(mode))
	} else {
		result, _, err = s.readModel.OutputDeviceConfiguration(ctx, name, designmodel.VersionMode(mode))
	}
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, notFoundf("%s %q not found for mode %q", kind, name, mode)
	}
	return result, nil
}
