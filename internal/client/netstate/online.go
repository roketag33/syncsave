package netstate

import "net"

// Online reports whether an interface of this computer has an address that
// reaches beyond its own link: a Mac that wakes up, or whose network comes
// back. It asks nothing to the network, and is true when the interfaces
// cannot be listed: nothing then waits for it.
func Online() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return true
	}
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagRunning == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ip, ok := a.(*net.IPNet); ok && ip.IP.IsGlobalUnicast() {
				return true
			}
		}
	}
	return false
}
