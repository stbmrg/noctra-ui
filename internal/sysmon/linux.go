//go:build linux

package sysmon

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var physicalDisk = regexp.MustCompile(`^(sd[a-z]+|vd[a-z]+|xvd[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+)$`)

func collect(prev Snapshot) Snapshot {
	now := time.Now()
	s := Snapshot{
		Available: true,
		At:        now,
		Hostname:  hostname(),
		OS:        osName(),
		Kernel:    kernelRelease(),
		Arch:      runtime.GOARCH,
	}
	s.UptimeSeconds = uptimeSeconds()
	s.Uptime = formatDuration(s.UptimeSeconds)
	s.CPU, s.cpuTotal, s.cpuIdle, s.coreTotal, s.coreIdle = collectCPU(prev)
	s.Memory, s.Swap = collectMemory()
	s.Disk = collectDisk(prev)
	s.Network = collectNetwork(prev)
	s.Processes, s.procTicks = collectProcesses(prev, now)
	return s
}

func hostname() string {
	v, _ := os.Hostname()
	return strings.TrimSpace(v)
}

func osName() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
	}
	return runtime.GOOS
}

func kernelRelease() string {
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return runtime.GOOS
	}
	return strings.TrimSpace(string(b))
}

func formatDuration(seconds int64) string {
	if seconds <= 0 {
		return "—"
	}
	return (time.Duration(seconds) * time.Second).Round(time.Minute).String()
}

func uptimeSeconds() int64 {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil || v < 0 {
		return 0
	}
	return int64(v)
}

func collectCPU(prev Snapshot) (CPUStats, uint64, uint64, []uint64, []uint64) {
	total, idle, coreTotal, coreIdle, err := readCPUStat()
	if err != nil {
		return CPUStats{Cores: runtime.NumCPU()}, 0, 0, nil, nil
	}
	cpu := CPUStats{Cores: len(coreTotal), Model: cpuModel()}
	if cpu.Cores == 0 {
		cpu.Cores = runtime.NumCPU()
	}
	cpu.Percent = percentDelta(prev.cpuTotal, prev.cpuIdle, total, idle)
	if len(prev.coreTotal) == len(coreTotal) {
		for i := range coreTotal {
			cpu.PerCore = append(cpu.PerCore, percentDelta(prev.coreTotal[i], prev.coreIdle[i], coreTotal[i], coreIdle[i]))
		}
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 3 {
			cpu.Load1, _ = strconv.ParseFloat(f[0], 64)
			cpu.Load5, _ = strconv.ParseFloat(f[1], 64)
			cpu.Load15, _ = strconv.ParseFloat(f[2], 64)
		}
	}
	return cpu, total, idle, coreTotal, coreIdle
}

func percentDelta(prevTotal, prevIdle, total, idle uint64) float64 {
	if prevTotal == 0 || total <= prevTotal || idle < prevIdle {
		return 0
	}
	totalDelta := total - prevTotal
	idleDelta := idle - prevIdle
	if idleDelta >= totalDelta {
		return 0
	}
	return float64(totalDelta-idleDelta) * 100 / float64(totalDelta)
}

func readCPUStat() (total, idle uint64, coreTotal, coreIdle []uint64, err error) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, nil, nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.HasPrefix(f[0], "cpu") {
			continue
		}
		vals := make([]uint64, 0, 8)
		for _, field := range f[1:] {
			if len(vals) == 8 {
				break
			}
			v, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				v = 0
			}
			vals = append(vals, v)
		}
		for len(vals) < 8 {
			vals = append(vals, 0)
		}
		var t, i uint64
		for n, v := range vals {
			t += v
			if n == 3 || n == 4 { // idle + iowait
				i += v
			}
		}
		if f[0] == "cpu" {
			total, idle = t, i
		} else {
			coreTotal = append(coreTotal, t)
			coreIdle = append(coreIdle, i)
		}
	}
	return total, idle, coreTotal, coreIdle, nil
}

func cpuModel() string {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "model name") {
			_, value, ok := strings.Cut(line, ":")
			if ok {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func collectMemory() (MemoryStats, MemoryStats) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return MemoryStats{}, MemoryStats{}
	}
	values := map[string]uint64{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(f[1], 10, 64)
		values[strings.TrimSuffix(f[0], ":")] = v * 1024
	}
	mem := MemoryStats{
		Total:     values["MemTotal"],
		Available: values["MemAvailable"],
		Cached:    values["Cached"] + values["Buffers"],
	}
	if mem.Available == 0 {
		mem.Available = values["MemFree"] + mem.Cached
	}
	if mem.Total > mem.Available {
		mem.Used = mem.Total - mem.Available
	}
	mem.Percent = percent(mem.Used, mem.Total)
	swap := MemoryStats{
		Total:     values["SwapTotal"],
		Available: values["SwapFree"],
	}
	swap.Used = swap.Total - minU64(swap.Total, swap.Available)
	swap.Percent = percent(swap.Used, swap.Total)
	return mem, swap
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) * 100 / float64(total)
}

func minU64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}

func collectDisk(prev Snapshot) DiskStats {
	var d DiskStats
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err == nil {
		d.Total = stat.Blocks * uint64(stat.Bsize)
		d.Free = stat.Bavail * uint64(stat.Bsize)
		if d.Total > d.Free {
			d.Used = d.Total - d.Free
		}
		d.Percent = percent(d.Used, d.Total)
	}
	read, write := diskCounters()
	d.ReadBytes, d.WriteBytes = read, write
	if prev.Disk.ReadBytes > 0 && read >= prev.Disk.ReadBytes && write >= prev.Disk.WriteBytes && !prev.At.IsZero() {
		seconds := time.Since(prev.At).Seconds()
		if seconds > 0 {
			d.ReadRate = float64(read-prev.Disk.ReadBytes) / seconds
			d.WriteRate = float64(write-prev.Disk.WriteBytes) / seconds
		}
	}
	return d
}

func diskCounters() (read, write uint64) {
	b, err := os.ReadFile("/proc/diskstats")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || !physicalDisk.MatchString(f[2]) {
			continue
		}
		r, _ := strconv.ParseUint(f[5], 10, 64)
		w, _ := strconv.ParseUint(f[9], 10, 64)
		read += r * 512
		write += w * 512
	}
	return read, write
}

func collectNetwork(prev Snapshot) NetworkStats {
	interfaces := netDevCounters()
	iface := defaultInterface()
	if iface == "" {
		for _, name := range sortedInterfaceNames(interfaces) {
			if !virtualInterface(name) {
				iface = name
				break
			}
		}
	}
	if iface == "" {
		return NetworkStats{}
	}
	counters, ok := interfaces[iface]
	if !ok {
		return NetworkStats{}
	}
	n := NetworkStats{Interface: iface, Sent: counters.sent, Recv: counters.recv}
	if prev.Network.Interface == iface && !prev.At.IsZero() {
		seconds := time.Since(prev.At).Seconds()
		if seconds > 0 && counters.sent >= prev.Network.Sent && counters.recv >= prev.Network.Recv {
			n.Up = float64(counters.sent-prev.Network.Sent) / seconds
			n.Down = float64(counters.recv-prev.Network.Recv) / seconds
		}
	}
	n.TCP = countSockets("/proc/net/tcp") + countSockets("/proc/net/tcp6")
	n.UDP = countSockets("/proc/net/udp") + countSockets("/proc/net/udp6")
	return n
}

type netCounters struct {
	sent uint64
	recv uint64
}

func netDevCounters() map[string]netCounters {
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return nil
	}
	out := map[string]netCounters{}
	for _, line := range strings.Split(string(b), "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		sent, _ := strconv.ParseUint(f[8], 10, 64)
		recv, _ := strconv.ParseUint(f[0], 10, 64)
		out[name] = netCounters{sent: sent, recv: recv}
	}
	return out
}

func sortedInterfaceNames(in map[string]netCounters) []string {
	names := make([]string, 0, len(in))
	for name := range in {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func defaultInterface() string {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || f[1] != "00000000" {
			continue
		}
		flags, _ := strconv.ParseUint(f[3], 16, 64)
		if flags&1 != 0 && !virtualInterface(f[0]) {
			return f[0]
		}
	}
	return ""
}

func virtualInterface(name string) bool {
	for _, prefix := range []string{"lo", "docker", "veth", "br-", "virbr", "tun", "tap", "wg", "zt", "tailscale", "cni", "flannel"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func countSockets(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	count := 0
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	if count > 0 {
		count-- // header
	}
	return count
}

func collectProcesses(prev Snapshot, now time.Time) ([]Process, map[int]uint64) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, nil
	}
	prevTicks := prev.procTicks
	ticks := make(map[int]uint64)
	elapsed := now.Sub(prev.At).Seconds()
	if elapsed <= 0 {
		elapsed = 0
	}
	cores := runtime.NumCPU()
	if cores < 1 {
		cores = 1
	}
	var processes []Process
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		base := filepath.Join("/proc", entry.Name())
		name, rss := processStatus(base)
		if name == "" {
			continue
		}
		currentTicks := processTicks(base)
		if currentTicks > 0 {
			ticks[pid] = currentTicks
		}
		cpu := 0.0
		if elapsed > 0 && prevTicks != nil {
			if before, ok := prevTicks[pid]; ok && currentTicks >= before {
				cpu = float64(currentTicks-before) / 100 / elapsed * 100 / float64(cores)
			}
		}
		if cpu > 100 {
			cpu = 100
		}
		processes = append(processes, Process{PID: pid, Name: name, CPU: cpu, Memory: rss})
	}
	sort.Slice(processes, func(i, j int) bool {
		if processes[i].Memory == processes[j].Memory {
			return processes[i].CPU > processes[j].CPU
		}
		return processes[i].Memory > processes[j].Memory
	})
	if len(processes) > 8 {
		processes = processes[:8]
	}
	return processes, ticks
}

func processStatus(base string) (name string, rss uint64) {
	b, err := os.ReadFile(filepath.Join(base, "status"))
	if err != nil {
		return "", 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "Name:"):
			name = strings.TrimSpace(strings.TrimPrefix(line, "Name:"))
		case strings.HasPrefix(line, "VmRSS:"):
			f := strings.Fields(line)
			if len(f) >= 2 {
				v, _ := strconv.ParseUint(f[1], 10, 64)
				rss = v * 1024
			}
		}
	}
	return name, rss
}

func processTicks(base string) uint64 {
	b, err := os.ReadFile(filepath.Join(base, "stat"))
	if err != nil {
		return 0
	}
	line := string(b)
	end := strings.LastIndex(line, ")")
	if end < 0 || end+2 >= len(line) {
		return 0
	}
	f := strings.Fields(line[end+1:])
	if len(f) < 13 {
		return 0
	}
	utime, _ := strconv.ParseUint(f[11], 10, 64)
	stime, _ := strconv.ParseUint(f[12], 10, 64)
	return utime + stime
}
