package monitor

func linkFor(target string) (string, int) {
	gw, dev := parseRoute(routeOutput([]string{"/sbin/route", "/usr/sbin/route"}, "-n", "get", target))
	return gw, macSignal(dev)
}
