package probe

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

func readTicks() (ticks, error) {
	b, e := os.ReadFile("/proc/stat")
	if e != nil {
		return ticks{}, e
	}
	return parseTicks(string(b))
}
func sampler() (func() (Sample, error), error) {
	prev, err := readTicks()
	if err != nil {
		return nil, err
	}
	return func() (Sample, error) {
		var s Sample
		next, err := readTicks()
		if err != nil {
			return s, err
		}
		s.CPU, err = utilization(prev, next)
		prev = next
		if err != nil {
			return s, err
		}
		mem, err := os.ReadFile("/proc/meminfo")
		if err != nil {
			return s, err
		}
		s.MemoryUsed, s.MemoryTotal, err = memory(string(mem))
		if err != nil {
			return s, err
		}
		var fs syscall.Statfs_t
		if err = syscall.Statfs("/", &fs); err != nil {
			return s, err
		}
		s.DiskTotal = fs.Blocks * uint64(fs.Bsize)
		s.DiskUsed = (fs.Blocks - fs.Bfree) * uint64(fs.Bsize)
		uptime, err := os.ReadFile("/proc/uptime")
		if err != nil {
			return s, err
		}
		seconds, _, _ := strings.Cut(string(uptime), ".")
		s.Uptime, err = strconv.ParseInt(seconds, 10, 64)
		return s, err
	}, nil
}
