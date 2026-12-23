package instance

import (
	"slices"
	"strings"
)

func (f Flavor) Specialization() string {
	var specialized []string
	for key, value := range f.ExtraSpecs {
		scope, name, _ := strings.Cut(strings.ToLower(key), ":")
		accelerator := strings.Contains(name, "gpu") || strings.Contains(name, "fpga")
		switch {
		case (key == "pci_passthrough:alias" || key == "accel:device_profile") && value != "":
			specialized = append(specialized, key)
		case key == "hw:cpu_policy" && (value == "dedicated" || value == "mixed"):
			specialized = append(specialized, key+"="+value)
		case strings.HasPrefix(scope, "resources") && accelerator && value != "0":
			specialized = append(specialized, key)
		case strings.HasPrefix(scope, "trait") && accelerator && value == "required":
			specialized = append(specialized, key)
		}
	}
	if len(specialized) > 0 {
		slices.Sort(specialized)
		return strings.Join(specialized, ", ")
	}
	name := strings.ToLower(f.Name)
	if strings.Contains(name, "gpu") || strings.Contains(name, "baremetal") || strings.Contains(name, "fpga") {
		return f.Name
	}
	return ""
}

func (f Flavor) SameExtraSpecs(other Flavor) bool {
	return matchingExtraSpecs(f.ExtraSpecs, other.ExtraSpecs) && matchingExtraSpecs(other.ExtraSpecs, f.ExtraSpecs)
}

func matchingExtraSpecs(from, to map[string]string) bool {
	for key, value := range from {
		other, found := to[key]
		if !found && key == "hw:cpu_policy" && value == "shared" {
			continue
		}
		if !found || value != other {
			return false
		}
	}
	return true
}
