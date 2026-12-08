package shellread

import "strings"

type flagSet struct {
	short      string
	shortValue string
	long       string
	longValue  string
	digits     bool
	lenient    bool
}

type flag struct {
	name  string
	value string
}

type parsed struct {
	operands []string
	flags    []flag
}

func (p *parsed) has(names ...string) bool {
	for _, f := range p.flags {
		for _, n := range names {
			if f.name == n {
				return true
			}
		}
	}
	return false
}

func (p *parsed) values(names ...string) []string {
	var out []string
	for _, f := range p.flags {
		for _, n := range names {
			if f.name == n {
				out = append(out, f.value)
			}
		}
	}
	return out
}

func inList(list, name string) bool {
	return strings.Contains(" "+list+" ", " "+name+" ")
}

func parseArgs(args []string, fs flagSet) (*parsed, bool) {
	p := &parsed{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		var used int
		ok := true
		switch {
		case arg == "--":
			p.operands = append(p.operands, args[i+1:]...)
			return p, true
		case strings.HasPrefix(arg, "--"):
			used, ok = p.long(arg[2:], args[i+1:], fs)
		case len(arg) > 1 && arg[0] == '-':
			used, ok = p.short(arg[1:], args[i+1:], fs)
		default:
			p.operands = append(p.operands, arg)
		}
		if !ok {
			return nil, false
		}
		i += used
	}
	return p, true
}

func (p *parsed) long(body string, rest []string, fs flagSet) (int, bool) {
	name, val, hasVal := strings.Cut(body, "=")
	switch {
	case inList(fs.longValue, name) && hasVal:
		p.flags = append(p.flags, flag{name, val})
		return 0, true
	case inList(fs.longValue, name) && len(rest) > 0:
		p.flags = append(p.flags, flag{name, rest[0]})
		return 1, true
	case inList(fs.long, name):
		p.flags = append(p.flags, flag{name, val})
		return 0, true
	default:
		return 0, fs.lenient
	}
}

func (p *parsed) short(cluster string, rest []string, fs flagSet) (int, bool) {
	for j := range len(cluster) {
		c := cluster[j : j+1]
		switch {
		case strings.Contains(fs.shortValue, c):
			return p.shortValue(c, cluster[j+1:], rest)
		case strings.Contains(fs.short, c):
			p.flags = append(p.flags, flag{name: c})
		case fs.digits && c >= "0" && c <= "9":
			p.flags = append(p.flags, flag{name: "NUM"})
		case !fs.lenient:
			return 0, false
		}
	}
	return 0, true
}

func (p *parsed) shortValue(name, attached string, rest []string) (int, bool) {
	if attached != "" {
		p.flags = append(p.flags, flag{name, attached})
		return 0, true
	}
	if len(rest) == 0 {
		return 0, false
	}
	p.flags = append(p.flags, flag{name, rest[0]})
	return 1, true
}
