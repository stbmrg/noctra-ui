package cli

import (
	"fmt"
	"strings"
)

type parsedArgs struct {
	pos    []string
	values map[string]string
	bools  map[string]bool
}

// parseArgs parses --name value / --name=value / --flag arguments in any
// position, preserving positional arguments in order.
func parseArgs(args []string, valueFlags, boolFlags map[string]bool) (*parsedArgs, error) {
	p := &parsedArgs{values: map[string]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			p.pos = append(p.pos, args[i+1:]...)
			break
		}
		if a == "-h" || a == "--help" {
			p.bools["help"] = true
			continue
		}
		if strings.HasPrefix(a, "--") {
			name := strings.TrimPrefix(a, "--")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				val := name[eq+1:]
				name = name[:eq]
				switch {
				case valueFlags[name]:
					p.values[name] = val
				case boolFlags[name]:
					p.bools[name] = val != "false" && val != "0"
				default:
					return nil, fmt.Errorf("unknown flag --%s", name)
				}
				continue
			}
			switch {
			case boolFlags[name]:
				p.bools[name] = true
			case valueFlags[name]:
				if i+1 >= len(args) {
					return nil, fmt.Errorf("flag --%s requires a value", name)
				}
				i++
				p.values[name] = args[i]
			default:
				return nil, fmt.Errorf("unknown flag --%s", name)
			}
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			return nil, fmt.Errorf("unknown flag %s", a)
		}
		p.pos = append(p.pos, a)
	}
	return p, nil
}

func (p *parsedArgs) value(name string) (string, bool) {
	v, ok := p.values[name]
	return v, ok
}
