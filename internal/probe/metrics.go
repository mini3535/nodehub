package probe

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

type ticks struct{ total, idle uint64 }

func parseTicks(stat string) (ticks, error) {
	var x ticks
	row, _, _ := strings.Cut(stat, "\n")
	fields := strings.Fields(row)
	if len(fields) < 5 || fields[0] != "cpu" {
		return x, errors.New("无法读取 CPU 计数器")
	}
	// Linux already includes guest time in user/nice.
	for i, field := range fields[1:min(9, len(fields))] {
		v, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return x, err
		}
		x.total += v
		if i == 3 || i == 4 {
			x.idle += v
		}
	}
	return x, nil
}
func utilization(prev, next ticks) (float64, error) {
	if next.total <= prev.total || next.idle < prev.idle || next.idle-prev.idle > next.total-prev.total {
		return 0, errors.New("CPU 计数器已重置")
	}
	return math.Round(1000*(1-float64(next.idle-prev.idle)/float64(next.total-prev.total))) / 10, nil
}
func memory(meminfo string) (uint64, uint64, error) {
	values := map[string]uint64{}
	for line := range strings.SplitSeq(meminfo, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "kB" || (fields[0] != "MemTotal:" && fields[0] != "MemAvailable:") {
			continue
		}
		n, err := strconv.ParseUint(fields[1], 10, 50)
		if err != nil {
			return 0, 0, err
		}
		values[fields[0]] = n * 1024
	}
	total := values["MemTotal:"]
	free, ok := values["MemAvailable:"]
	if !ok || total == 0 || free > total {
		return 0, 0, errors.New("无法读取内存计数器")
	}
	return total - free, total, nil
}
