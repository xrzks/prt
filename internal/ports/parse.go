package ports

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type socket struct {
	localHost, remoteHost string
	localPort, remotePort int
	state                 string
	bytes                 uint64
	pid                   int
	id                    string
}

func (s socket) remoteLoopback() bool {
	return strings.HasPrefix(s.remoteHost, "127.") || s.remoteHost == "::1"
}

var (
	// A process line, name.pid, comes before the lines of its sockets. The
	// name can have any characters.
	nettopProcess = regexp.MustCompile(`\.(\d+),[^,]*,\d*,\d*,$`)
	// A socket line is: proto local<->remote,state,bytes in,bytes out,
	nettopSocket = regexp.MustCompile(`^tcp[46]\S* (\S+)<->(\S+),([^,]*),(\d*),(\d*),$`)
)

// parseNettop reads nettop -J state,bytes_in,bytes_out.
func parseNettop(out string) ([]socket, error) {
	var sockets []socket
	pid := 0
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if m := nettopSocket.FindStringSubmatch(line); m != nil && pid != 0 {
			s := socket{state: m[3], pid: pid, id: m[1] + "<->" + m[2]}
			s.localHost, s.localPort = splitAddress(m[1])
			s.remoteHost, s.remotePort = splitAddress(m[2])
			in, _ := strconv.ParseUint(m[4], 10, 64)
			out, _ := strconv.ParseUint(m[5], 10, 64)
			s.bytes = in + out
			sockets = append(sockets, s)
		} else if m := nettopProcess.FindStringSubmatch(line); m != nil {
			pid, _ = strconv.Atoi(m[1])
		}
	}
	// Some process always has a socket, so silence would hide a problem.
	if len(sockets) == 0 {
		return nil, errors.New("failed to list ports: nettop printed no sockets that portowner understands")
	}
	return sockets, nil
}

// splitAddress splits nettop's host:port for IPv4 and host.port for IPv6. The
// port is 0 for "*".
func splitAddress(s string) (string, int) {
	i := strings.LastIndexByte(s, '.')
	if j := strings.LastIndexByte(s, ':'); strings.Count(s, ":") == 1 && j > i {
		i = j
	}
	if i < 0 {
		return s, 0
	}
	port, _ := strconv.Atoi(s[i+1:])
	return s[:i], port
}

type process struct {
	parent  int
	user    string
	cpu     time.Duration
	started time.Time
	path    string
}

// psLine matches: pid ppid time lstart user comm.
var psLine = regexp.MustCompile(`^\s*(\d+)\s+(\d+)\s+(\S+)\s+(\S+\s+\S+\s+\d+\s+[\d:]+\s+\d{4})\s+(\S+)\s+(.+?)\s*$`)

func parsePS(out string) map[int]process {
	procs := map[int]process{}
	for line := range strings.Lines(out) {
		m := psLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		started, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(strings.Fields(m[4]), " "), time.Local)
		if err != nil {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		parent, _ := strconv.Atoi(m[2])
		procs[pid] = process{parent: parent, user: m[5], cpu: parseCPU(m[3]), started: started, path: m[6]}
	}
	return procs
}

// parseCPU reads [hours:]minutes:seconds, where minutes can exceed 59.
func parseCPU(s string) time.Duration {
	var total float64
	for part := range strings.SplitSeq(s, ":") {
		n, _ := strconv.ParseFloat(part, 64)
		total = total*60 + n
	}
	return time.Duration(total*100+0.5) * 10 * time.Millisecond
}

func parseArgs(out string) map[int]string {
	commands := map[int]string{}
	for line := range strings.Lines(out) {
		pid, args, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(pid); err == nil {
			commands[n] = strings.TrimSpace(args)
		}
	}
	return commands
}

// parseLsof reads the working directories from lsof -Fpn.
func parseLsof(out string) map[int]string {
	dirs := map[int]string{}
	pid := 0
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n/"):
			dirs[pid] = line[1:]
		}
	}
	return dirs
}
