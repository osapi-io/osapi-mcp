// Copyright (c) 2026 John Dewey

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:

// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.

// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package lab

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/osapi-io/osapi-mcp/internal/pattern"
)

// denialsScript prints the audit records of SELinux and AppArmor since the
// Unix time $1: the AVCs from auditd, when the VM has ausearch, and the
// kernel log, where a VM with no auditd has them. ausearch reads a start
// time in the format of the locale, which date prints with %x. It reads
// stdin when stdin is not a terminal, so it reads the logs and not the
// rest of this script.
const denialsScript = `set -u
since="$1"
if command -v ausearch >/dev/null 2>&1; then
  sudo -n ausearch --input-logs -m AVC,USER_AVC --raw -ts $(date -d "@$since" '+%x %T') </dev/null 2>/dev/null || true
fi
sudo -n journalctl -k --since "@$since" -o cat --no-pager </dev/null 2>/dev/null || true
`

var (
	// fieldPattern is one key=value or key="value" of an audit record.
	fieldPattern = pattern.New(`(\w+)=("[^"]*"|\S+)`)
	// serialPattern is the time and the serial number of an audit record,
	// which name it in auditd and in the kernel log.
	serialPattern = pattern.New(`audit\((\d+)\.(\d+):(\d+)\)`)
	// permsPattern is the permissions of an AVC of SELinux.
	permsPattern = pattern.New(`avc:\s+denied\s+\{\s*([^}]*?)\s*\}`)
)

// Denials reads the denials of SELinux and AppArmor on each VM since a
// time, grouped by source, target, class and permissions. With no vms, it
// reads each VM of the lab. A VM that it cannot read has an Error, and the
// other VMs keep their result.
func (l *Lab) Denials(
	ctx context.Context,
	vms []string,
	since time.Time,
) ([]VMDenials, error) {
	vms, err := l.pickVMs(vms)
	if err != nil {
		return nil, err
	}

	out := make([]VMDenials, len(vms))
	var wg sync.WaitGroup
	for i, vm := range vms {
		wg.Go(func() {
			out[i] = VMDenials{VM: vm, Denials: []Denial{}}
			res, err := l.ssh(ctx, vm, denialsScript, strconv.FormatInt(since.Unix(), 10))
			if err != nil {
				out[i].Error = err.Error()

				return
			}
			out[i].Denials = parseDenials(string(res.Stdout))
		})
	}
	wg.Wait()

	return out, nil
}

// parseDenials groups the denials in the audit records of a VM. A record
// that auditd and the kernel log both have counts one time.
func parseDenials(
	out string,
) []Denial {
	seen := map[string]bool{}
	groups := map[string]*Denial{}
	var order []string

	for line := range strings.Lines(out) {
		d, ok := parseDenial(line)
		if !ok {
			continue
		}
		if m := serialPattern.FindStringSubmatch(line); m != nil {
			// One event can have more than one record, such as an AVC for a
			// directory and one for a file. The key is the serial and the
			// text after it, which auditd and the kernel log write the same.
			key := line[strings.Index(line, m[0]):]
			if seen[key] {
				continue
			}
			seen[key] = true
			// The pattern has only digits here, which always parse.
			if sec, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				at := time.Unix(sec, 0).UTC()
				d.First, d.Last = &at, &at
			}
		}

		key := strings.Join([]string{d.Kind, d.Source, d.Target, d.Class, d.Permissions}, "\x00")
		g, ok := groups[key]
		if !ok {
			d.Count = 1
			groups[key] = &d
			order = append(order, key)

			continue
		}
		g.Count++
		g.Command, g.Name, g.Permissive = d.Command, d.Name, d.Permissive
		if d.First != nil && (g.First == nil || d.First.Before(*g.First)) {
			g.First = d.First
		}
		if d.Last != nil && (g.Last == nil || d.Last.After(*g.Last)) {
			g.Last = d.Last
		}
	}

	denials := make([]Denial, 0, len(order))
	for _, key := range order {
		denials = append(denials, *groups[key])
	}
	sort.SliceStable(denials, func(i, j int) bool { return denials[i].Count > denials[j].Count })

	return denials
}

// parseDenial reads one audit record of a denial. It returns false for each
// other line.
func parseDenial(
	line string,
) (Denial, bool) {
	fields := map[string]string{}
	for _, m := range fieldPattern.FindAllStringSubmatch(line, -1) {
		fields[m[1]] = strings.Trim(m[2], `"`)
	}

	if m := permsPattern.FindStringSubmatch(line); m != nil {
		return Denial{
			Kind:        "selinux",
			Source:      fields["scontext"],
			Target:      fields["tcontext"],
			Class:       fields["tclass"],
			Permissions: m[1],
			Command:     fields["comm"],
			Name:        fields["name"],
			Permissive:  fields["permissive"] == "1",
		}, true
	}
	if fields["apparmor"] == "DENIED" {
		return Denial{
			Kind:        "apparmor",
			Source:      fields["profile"],
			Target:      fields["name"],
			Class:       fields["operation"],
			Permissions: fields["denied_mask"],
			Command:     fields["comm"],
			Name:        fields["name"],
		}, true
	}

	return Denial{}, false
}
