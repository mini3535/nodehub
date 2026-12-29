//go:build !linux

package probe

import "errors"

func sampler() (func() (Sample, error), error) {
	return nil, errors.New("探针采集仅支持 Linux 主机，可在其他平台运行面板")
}
